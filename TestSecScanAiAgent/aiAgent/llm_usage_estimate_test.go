package aiAgent

import "strings"
import "testing"

// 估算计费（2026-12-20）：服务商少报 → 按请求体估算；报量充足 → 采用服务商数字；关闭开关 → 原样。
func TestReconcileCallTokens(t *testing.T) {
	t.Setenv("TSS_AI_USAGE_ESTIMATE", "1")
	// 输入约 3000 字符 / 3 = 1000 token
	big := strings.Repeat("abcdefghij", 300)
	msgs := []chatMessage{{Role: "system", Content: big}, {Role: "user", Content: "看这个"}}
	tools := []llmToolDef{{Type: "function", Function: llmToolSchema{Name: "t", Parameters: map[string]any{"type": "object"}}}}
	reply := chatMessage{Role: "assistant", Content: strings.Repeat("x", 30)}

	// 服务商只报了 24（真实联调的形态）：远小于输入估算的一半 → 采用估算
	got, est := reconcileCallTokens(24, msgs, tools, reply)
	if !est || got < 900 || got > 1300 {
		t.Fatalf("少报时应采用估算: got=%d est=%v", got, est)
	}
	// 服务商报了足够的量（≥ 估算的一半）：原样采用
	if got, est = reconcileCallTokens(600, msgs, tools, reply); est || got != 600 {
		t.Fatalf("报量充足时应采用服务商数字: got=%d est=%v", got, est)
	}
	// 完全没有 usage
	if got, est = reconcileCallTokens(0, msgs, tools, reply); !est || got < 900 {
		t.Fatalf("无 usage 时应采用估算: got=%d est=%v", got, est)
	}
	// 关闭开关：原样返回
	t.Setenv("TSS_AI_USAGE_ESTIMATE", "0")
	if got, est = reconcileCallTokens(24, msgs, tools, reply); est || got != 24 {
		t.Fatalf("关闭时应原样返回: got=%d est=%v", got, est)
	}
}

// 输出里的工具调用参数也要计入
func TestEstimateOutputTokens(t *testing.T) {
	a := estimateOutputTokens(chatMessage{Content: strings.Repeat("a", 300)})
	b := estimateOutputTokens(chatMessage{Content: strings.Repeat("a", 300),
		ToolCalls: []llmToolCall{{Function: llmToolFunction{Arguments: strings.Repeat("b", 300)}}}})
	if a != 100 || b != 200 {
		t.Fatalf("a=%d b=%d", a, b)
	}
}
