package aiAgent

// session_stats_test.go —— 会话统计快照（2026-09-14 新增）
//
// 覆盖 GUI 统计弹层所依赖的全部数字：计数必须与真实会话数据一致，
// 容量估算必须标明来源（不可把估算当精确值）。

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

func statsTestSession() *Session {
	return &Session{
		Task:       conf.AiPentestTask{SessionId: "s-1"},
		Config:     conf.AiConfig{Provider: conf.AiProviderConfig{Model: "deepseek-chat"}},
		Tools:      []*Tool{{Name: "finish"}, {Name: "http_request"}},
		SkillTools: []string{"finish", "http_request"},
		Messages: []chatMessage{
			{Role: "system", Content: "系统提示词占位"}, // 系统提示
			{Role: "user", Content: "原始任务上下文"},   // user
			{Role: "assistant", Content: "先看入口", ToolCalls: []llmToolCall{{ // assistant + 工具调用
				ID: "c1", Type: "function",
				Function: llmToolFunction{Name: "http_request", Arguments: `{"url":"http://t"}`},
			}}},
			{Role: "tool", ToolCallID: "c1", Content: "HTTP 200"}, // tool 返回
			{Role: "assistant", Content: "确认存在注入"},                // assistant
			{Role: "user", Content: userHintMarker + "再验证一次"},     // 人工提示
		},
		StepTrace: []map[string]any{
			{"step": "thought"}, {"step": "action", "tool": "http_request"}, {"step": "tool_result"},
			{"step": "thought"}, {"step": "action", "tool": "finish"}, {"step": "sandbox_full_allow"},
		},
		TokenUsage:        12345,
		tokenBase:         10000,
		reportedVulnNames: map[string]bool{"SQL注入": true, "命令注入": true},
	}
}

func TestStatsSnapshotCounts(t *testing.T) {
	s := statsTestSession()
	st := s.StatsSnapshot()

	if st.SessionId != "s-1" || st.Model != "deepseek-chat" {
		t.Errorf("会话与模型应如实带出: %+v", st)
	}
	if st.Messages != 6 || st.UserMessages != 2 || st.AssistantMessages != 2 || st.ToolResults != 1 {
		t.Errorf("消息计数错误: total=%d user=%d assistant=%d tool=%d",
			st.Messages, st.UserMessages, st.AssistantMessages, st.ToolResults)
	}
	if st.ToolCalls != 2 {
		t.Errorf("工具调用次数应为 action 步骤数 2，实际 %d", st.ToolCalls)
	}
	if st.Rounds != 2 {
		t.Errorf("轮数应为 thought 步骤数 2，实际 %d", st.Rounds)
	}
	if st.UserHints != 1 {
		t.Errorf("人工提示数应为 1，实际 %d", st.UserHints)
	}
	if st.ReportedVulns != 2 {
		t.Errorf("已上报漏洞数应为 2，实际 %d", st.ReportedVulns)
	}
	if st.ToolCount != 2 || len(st.Skills) != 2 {
		t.Errorf("工具与技能数错误: tool=%d skills=%v", st.ToolCount, st.Skills)
	}
	if st.SystemPromptChars == 0 || st.SkillDefsChars == 0 || st.HistoryChars == 0 {
		t.Errorf("占用构成不应为 0: sys=%d skill=%d hist=%d",
			st.SystemPromptChars, st.SkillDefsChars, st.HistoryChars)
	}
	// 本轮用量 = 累计 - 续聊起点基数（人工续聊的预算判定同源）
	if st.TokensUsed != 12345 || st.TokensThisTurn != 2345 {
		t.Errorf("token 计数错误: used=%d thisTurn=%d", st.TokensUsed, st.TokensThisTurn)
	}
	// 容量来源必须标明是按模型匹配的（deepseek-chat 在表内）
	if st.ContextLimit != 65536 || st.ContextLimitSource != "model" {
		t.Errorf("容器容量应命中模型表: %d/%s", st.ContextLimit, st.ContextLimitSource)
	}
}

func TestContextLimitForModel(t *testing.T) {
	cases := []struct {
		model string
		want  int
		src   string
	}{
		{"deepseek-chat", 65536, "model"},
		{"deepseek-reasoner", 65536, "model"},
		{"claude-3-5-sonnet-latest", 200000, "model"},
		{"gpt-4o-mini", 128000, "model"},
		{"qwen-plus", 131072, "model"},
		{"", defaultContextLimit, "default"},
		{"some-unknown-model", defaultContextLimit, "default"},
	}
	for _, c := range cases {
		got, src := contextLimitForModel(c.model)
		if got != c.want || src != c.src {
			t.Errorf("contextLimitForModel(%q) = (%d,%s)，期望 (%d,%s)", c.model, got, src, c.want, c.src)
		}
	}
	// 更具体的键优先：gpt-4.1（1M）不能被 gpt-4o 之外的前缀误匹配为 128k
	if got, _ := contextLimitForModel("gpt-4.1-mini"); got != 1000000 {
		t.Errorf("gpt-4.1 应命中 1M 上下文，实际 %d", got)
	}
}

func TestEstimatedTokens(t *testing.T) {
	if EstimatedTokens(0) != 0 || EstimatedTokens(30) != 10 {
		t.Errorf("字符→token 估算错误: %d %d", EstimatedTokens(0), EstimatedTokens(30))
	}
}

// TestManagerSessionStatsCoversParked 已结束（parked）的会话也必须能取到统计——
// 这正是"任务结束后仍可查看统计"的前提。
func TestManagerSessionStatsCoversParked(t *testing.T) {
	m := newTestManager()
	s := statsTestSession()
	s.Finished = true
	m.parkSession("s-1", s)

	st, ok := m.SessionStats("s-1")
	if !ok {
		t.Fatal("parked 会话应能取到统计")
	}
	if st.Messages != 6 {
		t.Errorf("parked 会话统计应与活跃时一致，实际消息 %d 条", st.Messages)
	}
	if _, ok := m.SessionStats("ghost"); ok {
		t.Error("未知会话不应返回统计")
	}
}
