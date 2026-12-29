package aiAgent

// model_switch_test.go —— 会话中途切换模型的上下文一致性（2026-09-14 新增）
//
// 用户疑问：「用户在对话中途切换模型，会导致会话上下文丢失吗？若存在需修复」。
// 结论（本文件用测试固化）：**不会丢失**。原因：
//   1. 会话历史 `Session.Messages []chatMessage` 是**供应商无关的统一结构**，
//      每次请求才按 provider.Format 转成各家协议线格式（buildAnthropicBody / buildResponsesBody /
//      OpenAI Chat Completions 直接序列化）；
//   2. 切换模型只改 `Session.modelOverride`（EffectiveProvider 读取），**完全不触碰 Messages**；
//   3. 不存在 `previous_response_id` 之类的"供应商侧会话状态"依赖——同一份历史换任何供应商都能重放。
//
// 本文件的测试正是针对这三点做回归保护：若将来有人在切模型时重置历史、或引入供应商侧会话态，
// 这些测试会失败。

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// switchHistory 一段包含 system / user / assistant 工具调用 / tool 结果的完整历史
func switchHistory() []chatMessage {
	return []chatMessage{
		{Role: "system", Content: "你是渗透测试助手"},
		{Role: "user", Content: "测试 http://target/ 的注入"},
		{Role: "assistant", Content: "先看入口", ToolCalls: []llmToolCall{{
			ID: "call-1", Type: "function",
			Function: llmToolFunction{Name: "http_request", Arguments: `{"url":"http://target/?id=1"}`},
		}}},
		{Role: "tool", ToolCallID: "call-1", Content: "HTTP 200 ..."},
		{Role: "assistant", Content: "发现疑似注入点"},
	}
}

// TestModelSwitchKeepsMessages 切换会话级模型不得改动对话历史
func TestModelSwitchKeepsMessages(t *testing.T) {
	s := &Session{
		Config: conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: "http://default/v1", Model: "default-model", ApiKey: "k0"},
			ProviderGroups: []conf.AiProviderGroup{
				{Name: "组A", IsDefault: true, BaseUrl: "http://a/v1", ApiKey: "ka",
					Models: []conf.AiModelConfig{{Name: "model-a", IsDefault: true}}},
				{Name: "组B", BaseUrl: "http://b/v1", ApiKey: "kb", Format: "anthropic",
					Models: []conf.AiModelConfig{{Name: "claude-x", IsDefault: true}}},
			},
		},
		Messages: switchHistory(),
	}
	before := append([]chatMessage(nil), s.Messages...)

	if !s.SetModelOverride("组B", "claude-x") {
		t.Fatal("切换模型应成功")
	}
	// ① 历史逐条不变（内容、角色、工具调用、tool_call_id 全部保留）
	if len(s.Messages) != len(before) {
		t.Fatalf("切换模型后消息条数变化：%d → %d", len(before), len(s.Messages))
	}
	for i := range before {
		if s.Messages[i].Role != before[i].Role || s.Messages[i].Content != before[i].Content ||
			len(s.Messages[i].ToolCalls) != len(before[i].ToolCalls) ||
			s.Messages[i].ToolCallID != before[i].ToolCallID {
			t.Fatalf("第 %d 条消息被改动：%+v → %+v", i, before[i], s.Messages[i])
		}
	}
	// ② 生效 Provider 确实换了（且带上了组级协议格式）
	got := s.EffectiveProvider()
	if got.Model != "claude-x" || got.BaseUrl != "http://b/v1" || got.Format != "anthropic" {
		t.Fatalf("生效 Provider 未切换: %+v", got)
	}
	// ③ 恢复默认（GUI 文案「默认组 · 默认模型」= 默认**服务商组**的默认模型）：历史同样不变
	if !s.SetModelOverride("", "") {
		t.Fatal("恢复默认应成功")
	}
	if got := s.EffectiveProvider(); got.Model != "model-a" || got.BaseUrl != "http://a/v1" {
		t.Fatalf("恢复默认应回到默认组(组A)的默认模型 model-a，实际 %+v", got)
	}
	if len(s.Messages) != len(before) {
		t.Error("恢复默认不应改动历史")
	}
}

// TestHistoryCarriedAcrossFormats 同一份统一历史在三种协议格式下都必须被完整携带
// （这正是"中途换模型不丢上下文"的底层保证）。
func TestHistoryCarriedAcrossFormats(t *testing.T) {
	hist := switchHistory()

	// ① OpenAI Chat Completions：直接序列化，逐字段核对
	raw, err := buildLLMRequest(newTestCtx(t), "openai",
		conf.AiProviderConfig{BaseUrl: "http://x/v1", Model: "m"}, hist, nil, "")
	if err != nil {
		t.Fatalf("构建 openai 请求失败: %v", err)
	}
	body := readRequestBody(t, raw)
	var oa struct {
		Messages []chatMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &oa); err != nil {
		t.Fatalf("解析 openai 请求体失败: %v", err)
	}
	if len(oa.Messages) != len(hist) {
		t.Fatalf("openai 应携带 %d 条历史，实际 %d", len(hist), len(oa.Messages))
	}
	if len(oa.Messages[2].ToolCalls) != 1 || oa.Messages[2].ToolCalls[0].Function.Name != "http_request" {
		t.Errorf("openai 历史里的工具调用丢失: %+v", oa.Messages[2])
	}
	if oa.Messages[3].ToolCallID != "call-1" {
		t.Errorf("openai 历史里的 tool_call_id 丢失: %+v", oa.Messages[3])
	}

	// ② Anthropic：系统提示提到顶层 system，工具调用转为 tool_use、结果转为 tool_result
	raw, err = buildLLMRequest(newTestCtx(t), "anthropic",
		conf.AiProviderConfig{BaseUrl: "http://x", Model: "claude"}, hist, nil, "")
	if err != nil {
		t.Fatalf("构建 anthropic 请求失败: %v", err)
	}
	body = readRequestBody(t, raw)
	var an struct {
		System   string `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content []any  `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &an); err != nil {
		t.Fatalf("解析 anthropic 请求体失败: %v", err)
	}
	if an.System != "你是渗透测试助手" {
		t.Errorf("anthropic 应把 system 提到顶层，实际 %q", an.System)
	}
	s := string(body)
	for _, want := range []string{"http_request", "call-1", "tool_use", "tool_result", "发现疑似注入点"} {
		if !strings.Contains(s, want) {
			t.Errorf("anthropic 请求体缺少历史要素 %q: %s", want, truncateForLog(s, 400))
		}
	}

	// ③ OpenAI Responses：input 数组里保留同一条历史
	raw, err = buildLLMRequest(newTestCtx(t), "openai-responses",
		conf.AiProviderConfig{BaseUrl: "http://x/v1", Model: "o4"}, hist, nil, "")
	if err != nil {
		t.Fatalf("构建 responses 请求失败: %v", err)
	}
	body = readRequestBody(t, raw)
	s = string(body)
	for _, want := range []string{"你是渗透测试助手", "http_request", "call-1", "发现疑似注入点"} {
		if !strings.Contains(s, want) {
			t.Errorf("responses 请求体缺少历史要素 %q: %s", want, truncateForLog(s, 400))
		}
	}
}

// TestSwitchFormatMidConversationKeepsContext 端到端：先用 OpenAI 格式跑一轮，
// 切到 Anthropic 组再跑一轮 —— 第二轮的请求必须仍带第一轮的完整历史。
func TestSwitchFormatMidConversationKeepsContext(t *testing.T) {
	hist := switchHistory()
	s := &Session{
		Config: conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: "http://x/v1", Model: "m", ApiKey: "k"},
			ProviderGroups: []conf.AiProviderGroup{
				{Name: "A", IsDefault: true, BaseUrl: "http://a/v1",
					Models: []conf.AiModelConfig{{Name: "ma", IsDefault: true}}},
				{Name: "B", BaseUrl: "http://b", Format: "anthropic",
					Models: []conf.AiModelConfig{{Name: "mb", IsDefault: true}}},
			},
		},
		Messages: hist,
	}
	// 第一轮：默认（OpenAI 格式）
	first := s.EffectiveProvider()
	if r, err := buildLLMRequest(newTestCtx(t), normalizeLLMFormat(first.Format), first, s.Messages, nil, ""); err != nil {
		t.Fatalf("第一轮请求构建失败: %v", err)
	} else if b := readRequestBody(t, r); !strings.Contains(string(b), "发现疑似注入点") {
		t.Fatal("第一轮请求应带完整历史")
	}
	// 中途换模型（含换协议格式）
	if !s.SetModelOverride("B", "mb") {
		t.Fatal("切换模型应成功")
	}
	second := s.EffectiveProvider()
	if normalizeLLMFormat(second.Format) != "anthropic" {
		t.Fatalf("第二轮应使用 anthropic 格式，实际 %q", second.Format)
	}
	r, err := buildLLMRequest(newTestCtx(t), normalizeLLMFormat(second.Format), second, s.Messages, nil, "")
	if err != nil {
		t.Fatalf("第二轮请求构建失败: %v", err)
	}
	b := readRequestBody(t, r)
	// 历史要素必须仍在（含第一轮 assistant 的结论与工具调用）
	for _, want := range []string{"发现疑似注入点", "http_request", "call-1", "你是渗透测试助手"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("换模型/换协议后第二轮请求丢失历史要素 %q", want)
		}
	}
}

// ── 测试辅助 ────────────────────────────────────────────────────────────────

// newTestCtx 返回一个带取消的测试 ctx（buildLLMRequest 需要 ctx）
func newTestCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// readRequestBody 读取构建好的请求体字节
func readRequestBody(t *testing.T, req *http.Request) []byte {
	t.Helper()
	if req == nil || req.Body == nil {
		t.Fatal("请求或请求体为空")
	}
	b, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("读取请求体失败: %v", err)
	}
	return b
}
