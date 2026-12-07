package aiAgent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestNormalizeLLMFormat 协议格式归一
func TestNormalizeLLMFormat(t *testing.T) {
	cases := map[string]string{
		"":                 llmFormatOpenAI,
		"openai":           llmFormatOpenAI,
		"OPENAI":           llmFormatOpenAI,
		"anthropic":        llmFormatAnthropic,
		"claude":           llmFormatAnthropic,
		"openai-responses": llmFormatResponses,
		"responses":        llmFormatResponses,
		"unknown-format":   llmFormatOpenAI,
	}
	for in, want := range cases {
		if got := normalizeLLMFormat(in); got != want {
			t.Errorf("normalizeLLMFormat(%q)=%q want %q", in, got, want)
		}
	}
}

// TestLLMEndpoint 端点拼接
func TestLLMEndpoint(t *testing.T) {
	cases := []struct{ format, base, want string }{
		{llmFormatOpenAI, "https://api.deepseek.com/v1", "https://api.deepseek.com/v1/chat/completions"},
		{llmFormatResponses, "https://api.openai.com/v1", "https://api.openai.com/v1/responses"},
		{llmFormatAnthropic, "https://api.anthropic.com", "https://api.anthropic.com/v1/messages"},
		{llmFormatAnthropic, "https://api.anthropic.com/v1", "https://api.anthropic.com/v1/messages"},
	}
	for _, c := range cases {
		if got := llmEndpoint(c.format, c.base); got != c.want {
			t.Errorf("llmEndpoint(%s,%s)=%q want %q", c.format, c.base, got, c.want)
		}
	}
}

// TestBuildAnthropicBody 历史转 Anthropic Messages（system 抽离、tool_use/tool_result 配对与合并）
func TestBuildAnthropicBody(t *testing.T) {
	msgs := []chatMessage{
		{Role: "system", Content: "你是渗透助手"},
		{Role: "user", Content: "验证"},
		{Role: "assistant", ToolCalls: []llmToolCall{{ID: "call-1", Type: "function", Function: llmToolFunction{Name: "http_request", Arguments: `{"url":"http://a"}`}}}},
		{Role: "tool", ToolCallID: "call-1", Content: "resp1"},
		{Role: "tool", ToolCallID: "call-2", Content: "resp2"},
	}
	b, err := buildAnthropicBody(conf.AiProviderConfig{Model: "claude-x", MaxTokens: 100}, msgs, []llmToolDef{{Type: "function", Function: llmToolSchema{Name: "http_request", Description: "d", Parameters: map[string]any{"type": "object"}}}})
	if err != nil {
		t.Fatalf("buildAnthropicBody: %v", err)
	}
	var req anthropicRequest
	if err := json.Unmarshal(b, &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.System != "你是渗透助手" {
		t.Errorf("system 应抽离到顶层, got %q", req.System)
	}
	if req.MaxTokens != 100 || req.Model != "claude-x" || !req.Stream {
		t.Errorf("基础字段错误: %+v", req)
	}
	// user(验证) + assistant(tool_use) + user(tool_result×2 合并)
	if len(req.Messages) != 3 {
		t.Fatalf("消息段数应为 3, got %d: %+v", len(req.Messages), req.Messages)
	}
	if req.Messages[1].Role != "assistant" {
		t.Errorf("第2段应为 assistant, got %s", req.Messages[1].Role)
	}
	// 连续 tool 结果合并到同一 user 消息
	last := req.Messages[2]
	if last.Role != "user" || len(last.Content) != 2 {
		t.Fatalf("连续 tool_result 应合并为一条 user 消息(2 块), got role=%s blocks=%d", last.Role, len(last.Content))
	}
	// tool_use 的 input 应为解析后的对象（非字符串）
	if _, ok := req.Messages[1].Content[0].(map[string]any); !ok {
		t.Errorf("tool_use input 应为对象, got %T", req.Messages[1].Content[0])
	}
	if len(req.Tools) != 1 || req.Tools[0].InputSchema == nil {
		t.Errorf("工具定义错误: %+v", req.Tools)
	}
}

// TestParseAnthropicSSE Anthropic 流解析：文本增量 + tool_use（input_json_delta 拼装）+ usage
func TestParseAnthropicSSE(t *testing.T) {
	sse := strings.Join([]string{
		`event: message_start`,
		`data: {"type":"message_start","message":{"usage":{"input_tokens":10}}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"思考"}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"http_request"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"url\":"}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"http://a\"}"}}`,
		``,
		`event: message_delta`,
		`data: {"type":"message_delta","usage":{"output_tokens":5}}`,
		``,
		`event: message_stop`,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")
	var deltas string
	msg, tok, err := parseAnthropicSSE(strings.NewReader(sse), func(d string) { deltas += d }, nil)
	if err != nil {
		t.Fatalf("parseAnthropicSSE: %v", err)
	}
	if msg.Content != "思考" || deltas != "思考" {
		t.Errorf("文本解析错误: content=%q deltas=%q", msg.Content, deltas)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "http_request" || msg.ToolCalls[0].ID != "toolu_1" {
		t.Fatalf("tool_use 解析错误: %+v", msg.ToolCalls)
	}
	if msg.ToolCalls[0].Function.Arguments != `{"url":"http://a"}` {
		t.Errorf("arguments 拼装错误: %q", msg.ToolCalls[0].Function.Arguments)
	}
	if tok != 15 {
		t.Errorf("token 应为 10+5=15, got %d", tok)
	}
	if msg.Role != "assistant" {
		t.Errorf("Role 应为 assistant, got %q", msg.Role)
	}
}

// TestBuildResponsesBody 历史转 Responses API（function_call / function_call_output 项）
func TestBuildResponsesBody(t *testing.T) {
	msgs := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "assistant", Content: "想", ToolCalls: []llmToolCall{{ID: "c1", Function: llmToolFunction{Name: "http_request", Arguments: `{"url":"http://a"}`}}}},
		{Role: "tool", ToolCallID: "c1", Content: "resp"},
	}
	b, err := buildResponsesBody(conf.AiProviderConfig{Model: "gpt-5", MaxTokens: 200}, msgs, nil)
	if err != nil {
		t.Fatalf("buildResponsesBody: %v", err)
	}
	var req responsesRequest
	if err := json.Unmarshal(b, &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.Model != "gpt-5" || req.MaxOutputTokens != 200 || !req.Stream {
		t.Errorf("基础字段错误: %+v", req)
	}
	types := make([]string, 0, len(req.Input))
	for _, it := range req.Input {
		m := it.(map[string]any)
		if t2, ok := m["type"].(string); ok {
			types = append(types, t2)
		}
	}
	// 期望出现 function_call 与 function_call_output
	joined := strings.Join(types, ",")
	if !strings.Contains(joined, "function_call") || !strings.Contains(joined, "function_call_output") {
		t.Errorf("input 项类型缺失: %v", types)
	}
}

// TestParseResponsesSSE Responses 流解析：文本增量 + function_call item + usage
func TestParseResponsesSSE(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"response.output_text.delta","delta":"结果"}`,
		``,
		`data: {"type":"response.output_item.done","item":{"type":"function_call","call_id":"call_x","name":"http_request","arguments":"{\"url\":\"http://a\"}"}}`,
		``,
		`data: {"type":"response.completed","response":{"usage":{"total_tokens":33}}}`,
		``,
	}, "\n")
	var deltas string
	msg, tok, err := parseResponsesSSE(strings.NewReader(sse), func(d string) { deltas += d }, nil)
	if err != nil {
		t.Fatalf("parseResponsesSSE: %v", err)
	}
	if msg.Content != "结果" || deltas != "结果" {
		t.Errorf("文本解析错误: content=%q", msg.Content)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_x" || msg.ToolCalls[0].Function.Name != "http_request" {
		t.Fatalf("function_call 解析错误: %+v", msg.ToolCalls)
	}
	if tok != 33 {
		t.Errorf("token 应为 33, got %d", tok)
	}
}

// TestChatAnthropicViaMockServer 端到端：Chat 按 format=anthropic 走 /v1/messages + x-api-key
func TestChatAnthropicViaMockServer(t *testing.T) {
	var gotPath, gotKey, gotVer string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVer = r.Header.Get("anthropic-version")
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, c := range []string{
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"claude-ok"}}`,
			`{"type":"message_stop"}`,
		} {
			_, _ = w.Write([]byte("data: " + c + "\n\n"))
			fl.Flush()
		}
	}))
	defer ts.Close()

	c := newLLMClient()
	msg, _, err := c.Chat(context.Background(),
		conf.AiProviderConfig{BaseUrl: ts.URL, Model: "claude-x", ApiKey: "ak-1", Format: "anthropic"},
		[]chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil {
		t.Fatalf("Anthropic Chat 失败: %v", err)
	}
	if msg.Content != "claude-ok" {
		t.Fatalf("内容错误: %q", msg.Content)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("端点应为 /v1/messages, got %s", gotPath)
	}
	if gotKey != "ak-1" || gotVer != "2023-06-01" {
		t.Errorf("鉴权头错误: x-api-key=%q version=%q", gotKey, gotVer)
	}
}

// TestChatResponsesViaMockServer 端到端：Chat 按 format=openai-responses 走 /responses
func TestChatResponsesViaMockServer(t *testing.T) {
	var gotPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"resp-ok\"}\n\n"))
		fl.Flush()
	}))
	defer ts.Close()

	c := newLLMClient()
	msg, _, err := c.Chat(context.Background(),
		conf.AiProviderConfig{BaseUrl: ts.URL, Model: "gpt-5", Format: "openai-responses"},
		[]chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil {
		t.Fatalf("Responses Chat 失败: %v", err)
	}
	if msg.Content != "resp-ok" || gotPath != "/responses" {
		t.Fatalf("内容=%q path=%q", msg.Content, gotPath)
	}
}
