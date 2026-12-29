package aiAgent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// LLM —— OpenAI 兼容 Chat Completions 客户端（function calling + 流式）
// ============================================================================
// 2026-09-05 起改为流式请求（stream=true，SSE 逐 chunk 解析）：
//   - 每次 LLM 回复的文本增量经 onDelta 回调交给 Session（按需推送 thought_delta 事件，
//     仅当 GUI 选中该会话并开启流推送时才有开销——未选中时 onDelta 内部直接丢弃）；
//   - 完整回复（Content + ToolCalls + usage）在 [DONE] 后返回，Agent 主循环语义不变。
// 出网：http/socks5 代理（provider.proxyUrl）+ 忽略自签证书 + 不跟随重定向 + 300s 超时。
// ============================================================================

// chatMessage 对话消息（role: system/user/assistant/tool）
type chatMessage struct {
	Role       string        `json:"role"`                   // system/user/assistant/tool
	Content    string        `json:"content,omitempty"`      // 文本内容
	ToolCalls  []llmToolCall `json:"tool_calls,omitempty"`   // assistant 发起的工具调用
	ToolCallID string        `json:"tool_call_id,omitempty"` // tool 角色消息对应的调用 ID
}

// llmToolCall assistant 消息中的单个工具调用
type llmToolCall struct {
	ID       string          `json:"id"`       // 调用唯一 ID（工具结果消息需回填）
	Type     string          `json:"type"`     // 固定 "function"
	Function llmToolFunction `json:"function"` // 函数名与参数
}

// llmToolFunction 工具调用的函数名与参数（Arguments 为 JSON 字符串，OpenAI 协议约定）
type llmToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// llmToolDef 下发给模型的工具定义（OpenAI tools 参数格式）
type llmToolDef struct {
	Type     string        `json:"type"` // 固定 "function"
	Function llmToolSchema `json:"function"`
}

// llmToolSchema 工具的名称/描述/JSON Schema 参数定义
type llmToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"` // JSON Schema（type/properties/required）
}

// llmChatRequest /v1/chat/completions 请求体
type llmChatRequest struct {
	Model       string        `json:"model"`                // 模型名
	Messages    []chatMessage `json:"messages"`             // 对话历史
	Tools       []llmToolDef  `json:"tools,omitempty"`      // 可用工具集
	Temperature float64       `json:"temperature"`          // 采样温度
	MaxTokens   int           `json:"max_tokens,omitempty"` // 0=服务商默认
	Stream      bool          `json:"stream"`               // 2026-09-05：固定 true（流式）
	// PromptCacheKey 提示词缓存亲和键（R9，仅故障转移开启时非空；见 llm_failover.go）
	PromptCacheKey string `json:"prompt_cache_key,omitempty"`
}

// llmStreamChunk 流式响应 chunk（只解析用到的字段）
type llmStreamChunk struct {
	Choices []struct {
		Delta        llmStreamDelta `json:"delta"`
		FinishReason string         `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// llmStreamDelta 流式增量（正式回答 + 工具调用 + **各厂商自定义的思考字段**）。
type llmStreamDelta struct {
	Content string `json:"content"`
	// ReasoningContent 思考过程增量。**这是"覆盖面最广"的那个字段名**（DeepSeek/GLM/Qwen/
	// Kimi/豆包/MiniMax/百川/混元/Grok…），故作为快路径直接解析；
	// 其余厂商/网关的别名走 Raw 扫描（见 reasoningTextOf 与 llm_reasoning_fields.go）。
	ReasoningContent string `json:"reasoning_content"`
	ToolCalls        []struct {
		Index    int             `json:"index"`
		ID       string          `json:"id"`
		Function llmToolFunction `json:"function"` // name 先到，arguments 增量追加
	} `json:"tool_calls"`

	// Raw delta 的原始键值对，用于识别**未知厂商的思考字段名**。
	//
	// 为什么不把 8 个别名都写成结构体字段：那样每遇到一个新厂商就要改结构体 + 发版；
	// 保留原始 map 配合别名表，扩展只是往表里加一行字符串。
	// `json:"-"` 表示不参与默认编解码，仅由下面的 UnmarshalJSON 填充。
	Raw map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON 自定义解码：一次解析同时得到**结构化字段**与**原始键值**。
//
// 为什么需要：思考字段名各家不一（reasoning_content / reasoning / thinking / thought /
// analysis / cot / reasoning_details …），只有拿到原始 map 才能按别名表探测。
// 代价是 delta 被解析两次（结构体 + map），但 chunk 很小且整条链路受网络 I/O 主导，可忽略。
func (d *llmStreamDelta) UnmarshalJSON(b []byte) error {
	// 用别名类型避免递归调用自身
	type plain llmStreamDelta
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = llmStreamDelta(p)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err == nil {
		d.Raw = raw
	}
	return nil
}

// reasoningText 本段增量里的思考文本（无则空串）。
func (d *llmStreamDelta) reasoningText() string {
	// 快路径：最常见的字段名
	if s := strings.TrimSpace(d.ReasoningContent); s != "" {
		return d.ReasoningContent
	}
	return reasoningTextOf(d.Raw)
}

// llmClient LLM 客户端（无状态，每次 Chat 新建连接）。
// taskIde（2026-09-15 新增）：仅用于日志归属——把"LLM 请求/失败"这类排查时最关键的行
// 写进对应任务的 log/aiagent-task-<TaskID>.log；空值表示无任务上下文（如漏洞验证/修复等独立任务），
// 此时日志只进系统日志。
type llmClient struct {
	taskIde string
}

// newLLMClient 创建客户端（无任务上下文）
func newLLMClient() *llmClient {
	return &llmClient{}
}

// newLLMClientFor 创建带任务上下文的客户端（会话内使用，日志按任务隔离）
func newLLMClientFor(taskIde string) *llmClient {
	return &llmClient{taskIde: taskIde}
}

// llmLogf LLM 详细日志（受详细度开关控制），按任务上下文决定落点
func (c *llmClient) llmLogf(format string, args ...any) {
	if c.taskIde != "" {
		conf.AiTaskLogf(c.taskIde, format, args...)
		return
	}
	conf.AiLogf(format, args...)
}

// llmLogKeyf LLM 关键日志（始终打印），按任务上下文决定落点
func (c *llmClient) llmLogKeyf(format string, args ...any) {
	if c.taskIde != "" {
		conf.AiTaskLogKeyf(c.taskIde, format, args...)
		return
	}
	conf.AiLogKeyf(format, args...)
}

// llmLogDebug / llmLogInfo 语言键版本（2026-09-18）：与上面两个同职责，
// 但文案经 LangKey 从语言包取 —— 切英文时这两行日志同步变英文。
func (c *llmClient) llmLogDebug(opt conf.LogOption, msg string, args ...any) {
	opt.TaskIde = c.taskIde
	conf.LogDebug(opt, msg, args...)
}

func (c *llmClient) llmLogInfo(opt conf.LogOption, msg string, args ...any) {
	opt.TaskIde = c.taskIde
	conf.LogInfo(opt, msg, args...)
}

// buildLLMHeaders LLM 请求协议头（Content-Type 必带，ApiKey 非空时带 Bearer 认证）
func buildLLMHeaders(cfg conf.AiProviderConfig) string {
	headers := "Content-Type: application/json"
	if cfg.ApiKey != "" {
		headers += "\nAuthorization: Bearer " + cfg.ApiKey
	}
	return headers
}

// buildLLMClient 按代理配置构建 http.Client（http/https/socks5；无代理直连）
// 忽略自签证书（内网中转站常见）、不跟随重定向。
func buildLLMClient(proxyUrl string) *http.Client {
	transport := &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DisableKeepAlives: false,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 15 * time.Second}
			return d.DialContext(ctx, network, addr)
		},
	}
	if p := strings.TrimSpace(proxyUrl); p != "" {
		lower := strings.ToLower(p)
		if strings.HasPrefix(lower, "socks5://") {
			// socks5 经 x/net/proxy 拨号器
			if dialer, err := xproxy.SOCKS5("tcp", strings.TrimPrefix(p, "socks5://"), nil, xproxy.Direct); err == nil {
				transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					if cd, ok := dialer.(xproxy.ContextDialer); ok {
						return cd.DialContext(ctx, network, addr)
					}
					return dialer.Dial(network, addr)
				}
			}
		} else {
			if u, err := url.Parse(p); err == nil {
				transport.Proxy = http.ProxyURL(u)
			}
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   300 * time.Second, // 长上下文推理较慢，单请求上限 300s
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // 不跟随重定向
		},
	}
}

// Chat 调用一次对话补全（流式），返回完整 assistant 消息与本次消耗 token 数。
// onDelta 在每段文本增量到达时回调（可为 nil）；onDelta 内部自行决定是否推送
// （Session.streamDeltaCB 仅在 GUI 开启该会话流推送时发 thought_delta 事件）。
//
// 2026-09-11 两项修复：
//  1. 返回消息补 Role="assistant"——此前流式还原的 chatMessage 不带 Role，
//     AppendAssistant 原样入历史后下一轮请求出现 role="" 的消息，
//     服务商报「messages.2.role 取值无效」HTTP 400（每个会话必现）；
//  2. HTTP 429（限流，解析响应体 data.retryAfterSeconds）与 5xx/网络错误自动重试
//     （指数退避，最多 3 次）——多会话并发时限流是瞬态错误，直接判失败会造成
//     会话大面积误失败（此前现象：几十个会话齐刷刷 RATE_LIMITED 失败）。
//
// onDelta / onReasoning 两条回调（2026-09-16 拆分）：
//
//	onDelta     —— **正式回答**增量（content）
//	onReasoning —— **思考过程**增量（reasoning_content 及各厂商别名）
//
// 分成两条是因为**门控条件不同**：思考多一个"用户是否想看"的会话级开关（aiReasoningMode），
// 合并一条会导致"关掉思考"把正文打字机也一起关掉。
// Chat 单次会话补全入口：按 R9 故障转移在「主模型 + 备用模型」之间选择并切换（见 llm_failover.go）。
// 参数与返回语义不变；未开启故障转移（默认）时等价于直接调用 chatSingle。
func (c *llmClient) Chat(ctx context.Context, cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	return c.chatWithFailover(ctx, cfg, messages, tools, onDelta, onReasoning)
}

// chatSingle 对单个模型端点的一次完整补全（发送重试 + 流式读取，最多 3 次尝试）
func (c *llmClient) chatSingle(ctx context.Context, cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	if cfg.BaseUrl == "" || cfg.Model == "" {
		return chatMessage{}, 0, fmt.Errorf("AI 配置不完整: baseUrl/model 为空，请先在 GUI「AI 设置」中配置")
	}
	format := normalizeLLMFormat(cfg.Format)
	c.llmLogDebug(conf.LogOption{LangKey: "ai.LLM-02"}, "",
		format, cfg.BaseUrl, cfg.Model, len(messages), len(tools), onDelta != nil)

	// 构造请求（含鉴权头/端点/请求体，按协议格式）并带重试发送
	// 2026-09-14：整个「发送 + 流式读取」包一层重试——发送重试仍在 sendWithRetry 内，
	// 这里额外覆盖**流建立后卡死**的情况（SSE 长时间无数据），避免一次卡死拖垮整条会话
	// （用户实测 14 分钟无数据 → 会话总超时报废）。仅当"本次尝试没有任何可用输出"时才重试，
	// 避免重复已推送的流式增量/工具调用。
	const maxChatAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxChatAttempts; attempt++ {
		if ctx.Err() != nil { // 会话被终止/总超时：不再重试
			return chatMessage{}, 0, ctx.Err()
		}
		resp, err := c.sendWithRetry(ctx, cfg, func() (*http.Request, error) {
			return buildLLMRequest(ctx, format, cfg, messages, tools, llmPromptCacheKey(c.taskIde))
		})
		if err != nil {
			return chatMessage{}, 0, err // 发送类错误已在 sendWithRetry 内重试过
		}

		// 流式读取加空闲保护：长时间无数据即主动断开（见 llm_stream_guard.go）
		guard := newIdleGuardReader(resp.Body, time.Duration(streamIdleDefaultSec)*time.Second)
		var msg chatMessage
		var toks int
		var perr error
		switch format {
		case llmFormatAnthropic:
			msg, toks, perr = parseAnthropicSSE(guard, onDelta, onReasoning)
		case llmFormatResponses:
			msg, toks, perr = parseResponsesSSE(guard, onDelta, onReasoning)
		default:
			msg, toks, perr = parseChatCompletionsSSE(guard, onDelta, onReasoning)
		}
		guard.Stop()
		_ = resp.Body.Close()

		if perr == nil {
			return msg, toks, nil
		}
		lastErr = perr
		// 已有可用输出（部分文本/工具调用）→ 不再重试，避免重复
		if msg.Content != "" || len(msg.ToolCalls) > 0 || !isRetryableStreamErr(perr) || ctx.Err() != nil {
			return msg, toks, perr
		}
		c.llmLogInfo(conf.LogOption{LangKey: "ai.LLM-03"}, "", attempt, maxChatAttempts, perr)
		select {
		case <-time.After(time.Duration(attempt) * 2 * time.Second):
		case <-ctx.Done():
			return chatMessage{}, 0, ctx.Err()
		}
	}
	return chatMessage{}, 0, lastErr
}

// parseRetryAfterSeconds 从 429 错误响应体解析建议重试等待秒数
// （OpenAI 兼容服务商常见格式 {"code":"RATE_LIMITED","data":{"retryAfterSeconds":5}}；
// 兼容顶层 {"retryAfterSeconds":N}；解析失败返回 0）
func parseRetryAfterSeconds(body string) int {
	var wrapper struct {
		RetryAfterSeconds int `json:"retryAfterSeconds"`
		Data              struct {
			RetryAfterSeconds int `json:"retryAfterSeconds"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &wrapper); err != nil {
		return 0
	}
	if wrapper.Data.RetryAfterSeconds > 0 {
		return wrapper.Data.RetryAfterSeconds
	}
	return wrapper.RetryAfterSeconds
}
