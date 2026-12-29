package aiAgent

// ============================================================================
// LLM 多协议适配（2026-09-12 新增）
// ============================================================================
// 原实现只支持 OpenAI 兼容 Chat Completions。现按 provider.Format 支持三种 API 格式：
//   - openai（默认）：POST {base}/chat/completions，Authorization: Bearer
//   - anthropic     ：POST {base}/v1/messages，x-api-key + anthropic-version
//   - openai-responses：POST {base}/responses，Authorization: Bearer
// 三者共用 Agent 的聊天/工具语义与重试策略，仅「请求体构造 / 鉴权头 / 流式事件解析」不同。
// 统一输出 chatMessage（含 ToolCalls），Agent 主循环无需感知协议差异。
// ============================================================================

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	llmFormatOpenAI    = "openai"           // OpenAI 兼容 /chat/completions（默认）
	llmFormatAnthropic = "anthropic"        // Anthropic Messages API
	llmFormatResponses = "openai-responses" // OpenAI Responses API
)

// normalizeLLMFormat 归一协议格式标识（空/未知 → openai）
func normalizeLLMFormat(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "anthropic", "claude", "anthropic-messages":
		return llmFormatAnthropic
	case "openai-responses", "responses", "response":
		return llmFormatResponses
	default:
		return llmFormatOpenAI
	}
}

// llmEndpoint 按格式拼接请求端点（base 不含端点后缀）
func llmEndpoint(format, base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	switch format {
	case llmFormatAnthropic:
		if strings.HasSuffix(base, "/v1") {
			return base + "/messages"
		}
		return base + "/v1/messages"
	case llmFormatResponses:
		return base + "/responses"
	default:
		return base + "/chat/completions"
	}
}

// buildLLMHeadersByFormat 按格式构造协议头（鉴权方式不同）
func buildLLMHeadersByFormat(cfg conf.AiProviderConfig, format string) string {
	if format == llmFormatAnthropic {
		headers := "Content-Type: application/json"
		if cfg.ApiKey != "" {
			headers += "\nx-api-key: " + cfg.ApiKey
		}
		headers += "\nanthropic-version: 2023-06-01"
		return headers
	}
	return buildLLMHeaders(cfg) // openai / responses 同为 Bearer
}

// sendLLMWithRetry 发送请求并在 429/5xx/网络错误时退避重试（最多 3 次尝试）。
// 重试都在「响应头阶段」，此时尚未读取流，onDelta 未发增量，不会造成打字机内容重复。
//
// 2026-09-15：改为 *llmClient 的方法，使重试日志能按客户端携带的任务上下文落到
// log/aiagent-task-<TaskID>.log —— 用户排查"某个任务为什么不动"时最先要看的就是这几行。
func (c *llmClient) sendWithRetry(ctx context.Context, cfg conf.AiProviderConfig, build func() (*http.Request, error)) (*http.Response, error) {
	var resp *http.Response
	backoff := 1 * time.Second
	for attempt := 0; ; attempt++ {
		req, rErr := build()
		if rErr != nil {
			return nil, fmt.Errorf("LLM 请求构造失败: %w", rErr)
		}
		var err error
		resp, err = buildLLMClient(cfg.ProxyUrl).Do(req)
		if err != nil {
			if attempt < 2 && ctx.Err() == nil {
				c.llmLogf("LLM 请求网络错误（第 %d 次）：%v，%v 后重试", attempt+1, err, backoff)
				time.Sleep(backoff)
				backoff *= 2
				continue
			}
			return nil, fmt.Errorf("LLM 请求失败: %w", &llmNetError{err: err})
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		statusErr := &llmStatusError{Code: resp.StatusCode, Body: string(body)}
		if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && attempt < 2 && ctx.Err() == nil {
			wait := backoff
			if resp.StatusCode == http.StatusTooManyRequests {
				if sec := parseRetryAfterSeconds(string(body)); sec > 0 {
					wait = time.Duration(sec) * time.Second
				}
			}
			if wait > 30*time.Second {
				wait = 30 * time.Second
			}
			c.llmLogf("LLM 返回 HTTP %d（第 %d 次），%v 后重试", resp.StatusCode, attempt+1, wait)
			time.Sleep(wait)
			if resp.StatusCode != http.StatusTooManyRequests {
				backoff *= 2
			}
			continue
		}
		return nil, statusErr
	}
}

// buildLLMRequest 按协议格式构造一次性请求（含鉴权头与 Accept）
func buildLLMRequest(ctx context.Context, format string, cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef, promptCacheKey string) (*http.Request, error) {
	url := llmEndpoint(format, cfg.BaseUrl)
	var bodyBytes []byte
	var err error
	switch format {
	case llmFormatAnthropic:
		bodyBytes, err = buildAnthropicBody(cfg, messages, tools)
	case llmFormatResponses:
		bodyBytes, err = buildResponsesBody(cfg, messages, tools)
	default:
		bodyBytes, err = json.Marshal(llmChatRequest{
			Model: cfg.Model, Messages: messages, Tools: tools,
			Temperature: cfg.Temperature, MaxTokens: cfg.MaxTokens, Stream: true,
			PromptCacheKey: promptCacheKey,
		})
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(buildLLMHeadersByFormat(cfg, format), "\n") {
		if idx := strings.Index(line, ":"); idx > 0 {
			req.Header.Set(strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]))
		}
	}
	req.Header.Set("Accept", "text/event-stream")
	return req, nil
}

// sortedToolCalls 把 index→call 映射按 index 升序还原为调用列表（流增量共用）
func sortedToolCalls(blocks map[int]*llmToolCall) []llmToolCall {
	idx := make([]int, 0, len(blocks))
	for i := range blocks {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	calls := make([]llmToolCall, 0, len(idx))
	for _, i := range idx {
		c := *blocks[i]
		if c.Type == "" {
			c.Type = "function"
		}
		calls = append(calls, c)
	}
	return calls
}

// ============================================================================
// OpenAI Chat Completions（默认格式的流解析；从原 Chat 内联解析拆出，行为不变）
// ============================================================================

func parseChatCompletionsSSE(r io.Reader, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	var (
		content   strings.Builder
		toolCalls = make(map[int]*llmToolCall)
		totalTok  int
	)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk llmStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return chatMessage{}, 0, fmt.Errorf("LLM 业务错误: %s", chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		// 思考过程增量优先转发（2026-09-16）：推理模型在 `content` 为空期间把整段思考
		// 走独立的思考字段，不转发则打字机在该阶段**零输出**
		//（用户反馈"打几个字就没了/有时完全没有"的直接原因）。
		// 字段名**各家不一**，统一由 delta.reasoningText() 按别名表识别（见 llm_reasoning_fields.go）。
		//
		// **不写入 content**：content 是最终回答，要落进 thought 气泡与助手历史；
		// 思考只做实时展示（临时气泡），不进历史——与用户期望一致。
		// 走 onReasoning（而非 onDelta）：思考可被会话级开关单独关闭，正文始终推送。
		if reason := delta.reasoningText(); reason != "" && onReasoning != nil {
			onReasoning(reason)
		}
		if delta.Content != "" {
			content.WriteString(delta.Content)
			if onDelta != nil {
				onDelta(delta.Content)
			}
		}
		for _, tc := range delta.ToolCalls {
			cur := toolCalls[tc.Index]
			if cur == nil {
				cur = &llmToolCall{Type: "function"}
				toolCalls[tc.Index] = cur
			}
			if tc.ID != "" {
				cur.ID = tc.ID
			}
			if tc.Function.Name != "" {
				cur.Function.Name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				cur.Function.Arguments += tc.Function.Arguments
			}
		}
		if chunk.Usage.TotalTokens > 0 {
			totalTok = chunk.Usage.TotalTokens
		}
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		return chatMessage{}, 0, fmt.Errorf("LLM 流读取失败: %w", err)
	}
	if totalTok <= 0 {
		totalTok = len(content.String()) / 4
	}
	return chatMessage{Role: "assistant", Content: content.String(), ToolCalls: sortedToolCalls(toolCalls)}, totalTok, nil
}

// ============================================================================
// Anthropic Messages API
// ============================================================================

type anthropicTextBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthropicToolUseBlock struct {
	Type  string `json:"type"` // tool_use
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input any    `json:"input"`
}

type anthropicToolResultBlock struct {
	Type      string `json:"type"` // tool_result
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content []any  `json:"content"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

type anthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
	Temperature float64            `json:"temperature,omitempty"`
	Stream      bool               `json:"stream"`
}

// buildAnthropicBody 把统一 chatMessage 历史转换为 Anthropic Messages 请求体
func buildAnthropicBody(cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef) ([]byte, error) {
	req := anthropicRequest{Model: cfg.Model, Temperature: cfg.Temperature, Stream: true}
	req.MaxTokens = cfg.MaxTokens
	if req.MaxTokens <= 0 {
		req.MaxTokens = 4096 // Anthropic max_tokens 必填，给保守默认
	}
	var systems []string
	for _, m := range messages {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				systems = append(systems, m.Content)
			}
		case "user":
			req.Messages = append(req.Messages, anthropicMessage{
				Role: "user", Content: []any{anthropicTextBlock{Type: "text", Text: m.Content}},
			})
		case "assistant":
			blocks := make([]any, 0, 1+len(m.ToolCalls))
			if strings.TrimSpace(m.Content) != "" {
				blocks = append(blocks, anthropicTextBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				var input any = map[string]any{}
				if strings.TrimSpace(tc.Function.Arguments) != "" {
					_ = json.Unmarshal([]byte(tc.Function.Arguments), &input)
				}
				blocks = append(blocks, anthropicToolUseBlock{Type: "tool_use", ID: tc.ID, Name: tc.Function.Name, Input: input})
			}
			if len(blocks) > 0 {
				req.Messages = append(req.Messages, anthropicMessage{Role: "assistant", Content: blocks})
			}
		case "tool":
			// Anthropic：工具结果作为 user 消息的 tool_result 块；连续结果合并到同一 user 消息
			block := anthropicToolResultBlock{Type: "tool_result", ToolUseID: m.ToolCallID, Content: m.Content}
			if n := len(req.Messages); n > 0 && req.Messages[n-1].Role == "user" && isToolResultOnly(req.Messages[n-1].Content) {
				req.Messages[n-1].Content = append(req.Messages[n-1].Content, block)
			} else {
				req.Messages = append(req.Messages, anthropicMessage{Role: "user", Content: []any{block}})
			}
		}
	}
	req.System = strings.Join(systems, "\n\n")
	for _, t := range tools {
		schema := t.Function.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		req.Tools = append(req.Tools, anthropicTool{Name: t.Function.Name, Description: t.Function.Description, InputSchema: schema})
	}
	return json.Marshal(req)
}

// isToolResultOnly 判断 content 块是否全部为 tool_result（用于合并连续工具结果）
func isToolResultOnly(blocks []any) bool {
	if len(blocks) == 0 {
		return false
	}
	for _, b := range blocks {
		if _, ok := b.(anthropicToolResultBlock); !ok {
			return false
		}
	}
	return true
}

// anthropicStreamEvent Anthropic SSE 事件（只解析用到的字段）
type anthropicStreamEvent struct {
	Type         string `json:"type"`
	Index        int    `json:"index"`
	ContentBlock *struct {
		Type string `json:"type"`
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta *struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		// Thinking 扩展思考增量的文本（2026-09-16）：Anthropic 的
		// `thinking_delta` 事件（extended thinking）把思考放在 thinking 字段。
		Thinking string `json:"thinking"`
	} `json:"delta"`
	Message *struct {
		Usage struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
	} `json:"message"`
	Usage *struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// parseAnthropicSSE 解析 Anthropic 流式事件 → 统一 chatMessage
func parseAnthropicSSE(r io.Reader, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	var (
		content strings.Builder
		blocks  = map[int]*llmToolCall{}
		inTok   int
		outTok  int
	)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var ev anthropicStreamEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			continue
		}
		if ev.Error != nil && ev.Error.Message != "" {
			return chatMessage{}, 0, fmt.Errorf("LLM 业务错误: %s", ev.Error.Message)
		}
		switch ev.Type {
		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				blocks[ev.Index] = &llmToolCall{
					ID: ev.ContentBlock.ID, Type: "function",
					Function: llmToolFunction{Name: ev.ContentBlock.Name},
				}
			}
		case "content_block_delta":
			if ev.Delta == nil {
				continue
			}
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				content.WriteString(ev.Delta.Text)
				if onDelta != nil {
					onDelta(ev.Delta.Text)
				}
			} else if ev.Delta.Type == "thinking_delta" || ev.Delta.Type == "redacted_thinking" {
				// 扩展思考增量（2026-09-16）：只做实时展示，不并入 content
				// （理由同 ChatCompletions 分支的注释）。走 onReasoning 以便单独关闭。
				// redacted_thinking 是部分模型加密后的思考块，其 data 非明文，此处不展示。
				if ev.Delta.Type == "thinking_delta" && ev.Delta.Thinking != "" && onReasoning != nil {
					onReasoning(ev.Delta.Thinking)
				}
			} else if ev.Delta.Type == "input_json_delta" {
				if b := blocks[ev.Index]; b != nil {
					b.Function.Arguments += ev.Delta.PartialJSON
				}
			}
		case "message_start":
			if ev.Message != nil {
				inTok = ev.Message.Usage.InputTokens
			}
		case "message_delta":
			if ev.Usage != nil {
				if ev.Usage.OutputTokens > 0 {
					outTok = ev.Usage.OutputTokens
				}
				if ev.Usage.InputTokens > 0 {
					inTok = ev.Usage.InputTokens
				}
			}
		}
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		return chatMessage{}, 0, fmt.Errorf("LLM 流读取失败: %w", err)
	}
	total := inTok + outTok
	if total <= 0 {
		total = len(content.String()) / 4
	}
	return chatMessage{Role: "assistant", Content: content.String(), ToolCalls: sortedToolCalls(blocks)}, total, nil
}

// ============================================================================
// OpenAI Responses API
// ============================================================================

type responsesRequest struct {
	Model           string  `json:"model"`
	Input           []any   `json:"input"`
	Tools           []any   `json:"tools,omitempty"`
	Temperature     float64 `json:"temperature,omitempty"`
	MaxOutputTokens int     `json:"max_output_tokens,omitempty"`
	Stream          bool    `json:"stream"`
}

// buildResponsesBody 把统一 chatMessage 历史转换为 Responses API 请求体
func buildResponsesBody(cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef) ([]byte, error) {
	req := responsesRequest{Model: cfg.Model, Temperature: cfg.Temperature, MaxOutputTokens: cfg.MaxTokens, Stream: true}
	input := make([]any, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "system":
			input = append(input, map[string]any{
				"role":    "system",
				"content": []any{map[string]any{"type": "input_text", "text": m.Content}},
			})
		case "user":
			input = append(input, map[string]any{
				"role":    "user",
				"content": []any{map[string]any{"type": "input_text", "text": m.Content}},
			})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" {
				input = append(input, map[string]any{
					"type": "message", "role": "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": m.Content}},
				})
			}
			for _, tc := range m.ToolCalls {
				input = append(input, map[string]any{
					"type": "function_call", "call_id": tc.ID,
					"name": tc.Function.Name, "arguments": tc.Function.Arguments,
				})
			}
		case "tool":
			input = append(input, map[string]any{
				"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content,
			})
		}
	}
	req.Input = input
	for _, t := range tools {
		schema := t.Function.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		req.Tools = append(req.Tools, map[string]any{
			"type": "function", "name": t.Function.Name,
			"description": t.Function.Description, "parameters": schema,
		})
	}
	return json.Marshal(req)
}

// responsesStreamEvent Responses SSE 事件（只解析用到的字段）
type responsesStreamEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
	Item  *struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		CallID    string `json:"call_id"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"item"`
	Response *struct {
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
	} `json:"response"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// parseResponsesSSE 解析 Responses 流式事件 → 统一 chatMessage
func parseResponsesSSE(r io.Reader, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	var (
		content strings.Builder
		calls   []llmToolCall
		total   int
	)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var ev responsesStreamEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			continue
		}
		if ev.Error != nil && ev.Error.Message != "" {
			return chatMessage{}, 0, fmt.Errorf("LLM 业务错误: %s", ev.Error.Message)
		}
		switch ev.Type {
		case "response.output_text.delta":
			if ev.Delta != "" {
				content.WriteString(ev.Delta)
				if onDelta != nil {
					onDelta(ev.Delta)
				}
			}
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			// 推理摘要/正文增量（2026-09-16）：Responses API 用这两类事件流式输出思考。
			// 只做实时展示，不并入 content；走 onReasoning 以便单独关闭。
			if ev.Delta != "" && onReasoning != nil {
				onReasoning(ev.Delta)
			}
		case "response.output_item.done":
			// function_call 项在 done 时携带完整 name/arguments/call_id
			if ev.Item != nil && ev.Item.Type == "function_call" {
				id := ev.Item.CallID
				if id == "" {
					id = ev.Item.ID
				}
				calls = append(calls, llmToolCall{
					ID: id, Type: "function",
					Function: llmToolFunction{Name: ev.Item.Name, Arguments: ev.Item.Arguments},
				})
			}
		case "response.completed":
			if ev.Response != nil {
				u := ev.Response.Usage
				if u.TotalTokens > 0 {
					total = u.TotalTokens
				} else {
					total = u.InputTokens + u.OutputTokens
				}
			}
		}
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		return chatMessage{}, 0, fmt.Errorf("LLM 流读取失败: %w", err)
	}
	if total <= 0 {
		total = len(content.String()) / 4
	}
	return chatMessage{Role: "assistant", Content: content.String(), ToolCalls: calls}, total, nil
}
