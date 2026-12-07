package aiAgent

// ============================================================================
// llm_reasoning_stream_test.go —— 推理型模型的思考过程流式（2026-09-16 新增）
// ============================================================================
// 用户反馈（原文要点）："现在的那种打字效果有时候会有，打几个字然后就没有了，有时候没有，
// 我期待的打字效果是那种实时的思考过程，但是每个步骤思考过程完了之后那个思考过程就不显示
// 到会话里面了，相当于实时思考过程过来之后是在一个临时的气泡里面显示"。
//
// 根因：流式解析**只取 `content`**。而 GLM / DeepSeek-R1 等推理模型把整段思考走
// `reasoning_content`，`content` 只在思考结束后才出现（且往往很短）——
// 于是打字机在漫长的思考阶段**零输出**，只在最后蹦几个字。
//
// 本文件固化两条契约（三个协议各一份）：
//  1. 推理增量必须转发给 onDelta（实时打字机的数据来源）；
//  2. 推理增量**不得并入 msg.Content**（content 是最终回答，要落进 thought 气泡与助手历史；
//     思考只做实时展示，不进历史——正是用户要的"临时气泡"语义）。
// ============================================================================

import (
	"strings"
	"testing"
)

// ── ChatCompletions（reasoning_content） ─────────────────────────────────────

func TestParseChatCompletionsReasoningDelta(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"choices":[{"delta":{"reasoning_content":"让我先"}}]}`,
		``,
		`data: {"choices":[{"delta":{"reasoning_content":"分析参数"}}]}`,
		``,
		`data: {"choices":[{"delta":{"content":"结论：存在注入"}}]}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")
	var contents, reasons []string
	msg, _, err := parseChatCompletionsSSE(strings.NewReader(sse),
		func(d string) { contents = append(contents, d) },
		func(d string) { reasons = append(reasons, d) })
	if err != nil {
		t.Fatalf("parseChatCompletionsSSE: %v", err)
	}
	reasonJoined := strings.Join(reasons, "")
	if !strings.Contains(reasonJoined, "让我先") || !strings.Contains(reasonJoined, "分析参数") {
		t.Errorf("思考增量必须转发给 onReasoning（否则打字机在思考阶段零输出），实际 reasons=%q", reasonJoined)
	}
	contentJoined := strings.Join(contents, "")
	if !strings.Contains(contentJoined, "结论：存在注入") {
		t.Errorf("正式回答增量应走 onDelta，实际 contents=%q", contentJoined)
	}
	if strings.Contains(contentJoined, "让我先") {
		t.Error("思考不得混入 onDelta —— 二者门控条件不同（思考可被单独关闭）")
	}
	// 关键：思考不得混入 content（否则思考会被当成"回答"落进 thought 气泡与助手历史）
	if msg.Content != "结论：存在注入" {
		t.Errorf("msg.Content 只应含正式回答，实际 %q（思考被误并入）", msg.Content)
	}
	if strings.Contains(msg.Content, "让我先") {
		t.Error("思考内容不得并入 msg.Content —— 它只应出现在临时气泡里")
	}
}

func TestParseChatCompletionsReasoningOnlyKeepsContentEmpty(t *testing.T) {
	// 纯思考轮（模型随后直接给 tool_calls，没有 content）：
	// content 必须为空——否则会把思考当回答写进历史，污染下一轮上下文。
	sse := strings.Join([]string{
		`data: {"choices":[{"delta":{"reasoning_content":"先查一下接口"}}]}`,
		``,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"http_request","arguments":"{}"}}]}}]}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")
	var contents, reasons []string
	msg, _, err := parseChatCompletionsSSE(strings.NewReader(sse),
		func(d string) { contents = append(contents, d) },
		func(d string) { reasons = append(reasons, d) })
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if msg.Content != "" {
		t.Errorf("纯思考轮 content 应为空，实际 %q", msg.Content)
	}
	if strings.Join(reasons, "") != "先查一下接口" {
		t.Errorf("思考仍须转发给打字机（onReasoning），实际 %q", strings.Join(reasons, ""))
	}
	if len(contents) != 0 {
		t.Errorf("纯思考轮不应有任何 onDelta 回调，实际 %v", contents)
	}
	if len(msg.ToolCalls) != 1 {
		t.Fatalf("tool_calls 应照常解析，实际 %d 个", len(msg.ToolCalls))
	}
}

func TestParseChatCompletionsReasoningNilCallback(t *testing.T) {
	// onDelta 为 nil 且只有思考增量时不得 panic（未选中会话时该回调可能为空）
	sse := `data: {"choices":[{"delta":{"reasoning_content":"思考"}}]}` + "\n"
	if _, _, err := parseChatCompletionsSSE(strings.NewReader(sse), nil, nil); err != nil {
		t.Fatalf("nil 回调不应报错: %v", err)
	}
	// 只给 onDelta、不给 onReasoning 时也不得 panic（调用方可能只关心正文）
	if _, _, err := parseChatCompletionsSSE(strings.NewReader(sse), func(string) {}, nil); err != nil {
		t.Fatalf("onReasoning 为 nil 不应报错: %v", err)
	}
}

// ── Anthropic（thinking_delta） ──────────────────────────────────────────────

func TestParseAnthropicThinkingDelta(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}`,
		``,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"推理中…"}}`,
		``,
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"答案"}}`,
		``,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")
	var contents, reasons string
	msg, _, err := parseAnthropicSSE(strings.NewReader(sse),
		func(d string) { contents += d }, func(d string) { reasons += d })
	if err != nil {
		t.Fatalf("parseAnthropicSSE: %v", err)
	}
	if !strings.Contains(reasons, "推理中…") {
		t.Errorf("thinking_delta 必须转发给 onReasoning，实际 reasons=%q", reasons)
	}
	if strings.Contains(contents, "推理中…") {
		t.Error("思考不得混入正文回调")
	}
	if msg.Content != "答案" {
		t.Errorf("content 只应含正式回答，实际 %q（思考被误并入）", msg.Content)
	}
}

// ── Responses API（reasoning_summary_text.delta） ───────────────────────────

func TestParseResponsesReasoningSummaryDelta(t *testing.T) {
	sse := strings.Join([]string{
		`data: {"type":"response.reasoning_summary_text.delta","delta":"摘要思考"}`,
		``,
		`data: {"type":"response.output_text.delta","delta":"最终回答"}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")
	var contents, reasons string
	msg, _, err := parseResponsesSSE(strings.NewReader(sse),
		func(d string) { contents += d }, func(d string) { reasons += d })
	if err != nil {
		t.Fatalf("parseResponsesSSE: %v", err)
	}
	if !strings.Contains(reasons, "摘要思考") {
		t.Errorf("思考摘要增量必须转发给 onReasoning，实际 reasons=%q", reasons)
	}
	if strings.Contains(contents, "摘要思考") {
		t.Error("思考不得混入正文回调")
	}
	if msg.Content != "最终回答" {
		t.Errorf("content 只应含正式回答，实际 %q", msg.Content)
	}
}
