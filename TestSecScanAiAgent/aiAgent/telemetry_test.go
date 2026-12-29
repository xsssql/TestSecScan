package aiAgent

import (
	"encoding/json"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// R5 上下文遥测细化 + 结果卡（2026-12-19）
func TestContextSectionsAndUsage(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "t5", PromptContent: "组"}, conf.AiConfig{}, nil, "")
	s.Messages = []chatMessage{
		{Role: "system", Content: strings.Repeat("a", 100)},
		{Role: "user", Content: strings.Repeat("u", 10)},
		{Role: "assistant", Content: "", ToolCalls: []llmToolCall{{Function: llmToolFunction{Arguments: strings.Repeat("x", 30)}}}},
		{Role: "tool", Content: strings.Repeat("r", 400)},
	}
	c := contextSectionsOf(s.Messages)
	if c.System != 100 || c.User != 10 || c.Assistant != 30 || c.ToolResult != 400 {
		t.Fatalf("分段字节错误：%+v", c)
	}
	s.recordContextUsage(1, 120, 4, 50, 300)
	if len(s.ctxUsage) != 1 {
		t.Fatal("应记录一条")
	}
	u := s.ctxUsage[0]
	for k, want := range map[string]int{"tool_result_bytes": 400, "system_bytes": 100, "prompt_bytes": len("组")} {
		if u[k] != want {
			t.Errorf("%s = %v，期望 %d", k, u[k], want)
		}
	}
}

func TestPercentiles(t *testing.T) {
	p50, p90, p99 := percentiles([]int{100, 200, 300, 400, 500, 600, 700, 800, 900, 1000})
	if p50 != 500 || p90 != 900 || p99 != 1000 {
		t.Fatalf("分位数错误：%d %d %d", p50, p90, p99)
	}
	if a, b, c := percentiles(nil); a != 0 || b != 0 || c != 0 {
		t.Fatal("空样本应为 0")
	}
}

func TestOutcomeSummary(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "t5b", TargetScope: []string{"a.com"}}, conf.AiConfig{}, nil, "")
	s.noteToolCall(ToolResult{Success: true})
	s.noteToolCall(ToolResult{Success: false, Output: "目标 b.com 不在授权范围内"})
	s.noteToolCall(ToolResult{Success: false, Output: "请求被白名单拦截"})
	s.noteToolCall(ToolResult{Success: false, Output: "错误: 超时"})
	s.noteSpill()
	ctx := []map[string]any{
		{"est_tokens": 100, "tool_result_bytes": 20, "system_bytes": 60, "prompt_bytes": 0, "assistant_bytes": 10, "user_bytes": 10},
		{"est_tokens": 400, "tool_result_bytes": 70, "system_bytes": 10, "prompt_bytes": 0, "assistant_bytes": 10, "user_bytes": 10},
	}
	out := s.outcomeSummary(ctx, nil)
	if out["toolCalls"] != 4 || out["deniedTotal"] != 2 || out["spillCount"] != 1 {
		t.Fatalf("计数错误：%v", out)
	}
	db := out["deniedBy"].(map[string]int)
	if db["scope"] != 2 || len(db) != 1 {
		t.Fatalf("拒绝分类错误（超时不算拒绝）：%v", db)
	}
	et := out["estTokens"].(map[string]int)
	if et["p50"] != 100 || et["p99"] != 400 || et["max"] != 400 || out["llmCalls"] != 2 {
		t.Fatalf("分位数错误：%v", out)
	}
	if out["lastToolResultSharePct"] != 70 { // 70 / (70+10+10+10)
		t.Fatalf("最后一轮工具结果占比错误：%v", out)
	}
	// 无任何数据 → nil（omitempty，不输出键）
	empty := newSession(conf.AiPentestTask{SessionId: "t5c"}, conf.AiConfig{}, nil, "")
	if empty.outcomeSummary(nil, nil) != nil {
		t.Fatal("无数据应为 nil")
	}
}

func TestStepsJSONCarriesOutcome(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "t5d"}, conf.AiConfig{}, nil, "")
	s.noteToolCall(ToolResult{Success: true})
	var export struct {
		Outcome map[string]any `json:"outcome"`
	}
	if err := json.Unmarshal([]byte(s.StepsJSON()), &export); err != nil {
		t.Fatal(err)
	}
	if export.Outcome["toolCalls"] != float64(1) {
		t.Fatalf("StepsJSON 应带结果卡：%v", export.Outcome)
	}
	empty := newSession(conf.AiPentestTask{SessionId: "t5e"}, conf.AiConfig{}, nil, "")
	if strings.Contains(empty.StepsJSON(), `"outcome"`) {
		t.Fatal("无数据时不应输出 outcome 键")
	}
}
