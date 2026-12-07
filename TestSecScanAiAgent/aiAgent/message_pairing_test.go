package aiAgent

import "testing"

// TestSanitizeMessagesForLLMOrphanTool 孤儿 tool 消息（无前置 assistant.tool_calls）必须被过滤
// 回归：LiteLLM/部分网关对 "role=tool 必须是 tool_calls 的响应" 严格校验，违反直接 400。
func TestSanitizeMessagesForLLMOrphanTool(t *testing.T) {
	in := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "task"},
		{Role: "assistant", Content: "searching"},                 // 无 tool_calls
		{Role: "tool", ToolCallID: "call-1", Content: "result-1"}, // 孤儿 → 应删
		{Role: "assistant", Content: "final"},
	}
	out := sanitizeMessagesForLLM(in)
	for _, m := range out {
		if m.Role == "tool" {
			t.Fatalf("孤儿 tool 消息未被过滤: %+v", m)
		}
	}
	if len(out) != 4 {
		t.Fatalf("应保留 4 条(system/user/assistant/assistant), got %d: %+v", len(out), out)
	}
}

// TestSanitizeMessagesForLLMValidPair 合法的 assistant(tool_calls)+tool 对必须保留
func TestSanitizeMessagesForLLMValidPair(t *testing.T) {
	in := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "assistant", ToolCalls: []llmToolCall{{ID: "call-1", Type: "function", Function: llmToolFunction{Name: "http_request"}}}},
		{Role: "tool", ToolCallID: "call-1", Content: "result"},
	}
	out := sanitizeMessagesForLLM(in)
	if len(out) != 3 {
		t.Fatalf("合法配对应全部保留, got %d: %+v", len(out), out)
	}
	if out[1].Role != "assistant" || len(out[1].ToolCalls) != 1 || out[2].Role != "tool" {
		t.Fatalf("配对结构被破坏: %+v", out)
	}
}

// TestSanitizeMessagesForLLMStripUnansweredCall assistant 声明了 tool_calls 但无对应 tool 结果 → 应剥掉该调用
func TestSanitizeMessagesForLLMStripUnansweredCall(t *testing.T) {
	in := []chatMessage{
		{Role: "assistant", ToolCalls: []llmToolCall{
			{ID: "call-1", Type: "function", Function: llmToolFunction{Name: "a"}},
			{ID: "call-2", Type: "function", Function: llmToolFunction{Name: "b"}},
		}, Content: "think"},
		{Role: "tool", ToolCallID: "call-1", Content: "r1"},
	}
	out := sanitizeMessagesForLLM(in)
	if len(out) != 2 {
		t.Fatalf("应保留 assistant + 1 tool, got %d", len(out))
	}
	if len(out[0].ToolCalls) != 1 || out[0].ToolCalls[0].ID != "call-1" {
		t.Fatalf("未回答的 call-2 应被剥掉: %+v", out[0].ToolCalls)
	}
}

// TestSanitizeMessagesForLLMNoToolCallsPassthrough 正常对话（无 tool 消息）原样保留
func TestSanitizeMessagesForLLMNoToolCallsPassthrough(t *testing.T) {
	in := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "u"},
		{Role: "assistant", Content: "a"},
	}
	out := sanitizeMessagesForLLM(in)
	if len(out) != 3 {
		t.Fatalf("正常对话应原样保留, got %d", len(out))
	}
}

// TestTrimMessagesNoOrphanToolAtTail 上下文裁剪后 tail 首条不得是 role=tool（否则孤儿 tool 触发 400）
func TestTrimMessagesNoOrphanToolAtTail(t *testing.T) {
	s := &Session{}
	// system + 初始 user
	s.Messages = append(s.Messages, chatMessage{Role: "system", Content: "sys"})
	s.Messages = append(s.Messages, chatMessage{Role: "user", Content: "task"})
	// 反复 assistant(tool_calls) + tool 填充，超过 maxHistoryMessages
	for i := 0; i < maxHistoryMessages; i++ {
		id := "call-" + string(rune('a'+i%26)) + string(rune('0'+i/26%10))
		s.Messages = append(s.Messages, chatMessage{
			Role:      "assistant",
			ToolCalls: []llmToolCall{{ID: id, Type: "function", Function: llmToolFunction{Name: "http_request"}}},
		})
		s.Messages = append(s.Messages, chatMessage{Role: "tool", ToolCallID: id, Content: "r"})
	}
	s.TrimMessages()
	if len(s.Messages) == 0 {
		t.Fatal("裁剪后不应为空")
	}
	// 找到 tail 起点（head 2 + summary 1 之后）
	if len(s.Messages) > 3 && s.Messages[3].Role == "tool" {
		t.Fatalf("裁剪后 tail 首条不应是孤儿 tool 消息: %+v", s.Messages[3])
	}
	// 裁剪后的完整历史经 sanitize 后不应残留孤儿 tool
	for _, m := range sanitizeMessagesForLLM(s.Messages) {
		if m.Role == "tool" && m.ToolCallID == "" {
			t.Fatalf("存在无 tool_call_id 的 tool 消息: %+v", m)
		}
	}
}
