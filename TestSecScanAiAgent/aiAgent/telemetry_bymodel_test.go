package aiAgent

import "testing"

// 按模型拆分的 LLM 用量（第三轮 T7）：成功/失败都记一次，token 只累计成功调用，结果卡里输出。
func TestOutcomeByModel(t *testing.T) {
	s := &Session{}
	s.noteModelUsage("model-a", 100, false)
	s.noteModelUsage("model-a", 50, false)
	s.noteModelUsage("model-b", 0, true)
	s.noteModelUsage("", 7, false) // 模型名缺失归入 (unknown)

	out := s.outcomeSummary(nil, nil)
	by, _ := out["byModel"].(map[string]modelUsage)
	if len(by) != 3 {
		t.Fatalf("byModel=%v", by)
	}
	if by["model-a"] != (modelUsage{Calls: 2, Tokens: 150}) {
		t.Fatalf("model-a=%+v", by["model-a"])
	}
	if by["model-b"] != (modelUsage{Calls: 1, Failures: 1}) {
		t.Fatalf("model-b=%+v", by["model-b"])
	}
	if by["(unknown)"] != (modelUsage{Calls: 1, Tokens: 7}) {
		t.Fatalf("unknown=%+v", by["(unknown)"])
	}
	// 没有任何 LLM 调用时不输出 byModel
	if o := (&Session{}).outcomeSummary(nil, nil); o != nil {
		t.Fatalf("无数据时应返回 nil: %v", o)
	}
}
