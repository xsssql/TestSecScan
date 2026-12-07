package aiAgent

// budget_live_test.go —— token 预算"调大后立即生效"（2026-09-15 新增）
//
// 由来（用户实测，日志与事件流为证）：会话因「单任务 token 预算上限(200000)」熔断结束后，
// 用户在「AI 渗透代理 → 设置」把预算调大、再点「启用继续对话」发送消息 —— 会话**毫无反应**：
//   - `Session.tokenBudget()` 读的是创建时的**配置快照**，调大的值根本没被看到；
//   - 而 `ArmForResume` 只在**首次**进入人工模式时重置 token 基数，第二次启用沿用了旧基数，
//     于是"调大预算 + 重新启用"之后仍按旧上限判定 → 刚续聊就再次熔断。
//
// 本文件固化两条语义：
//  1. 预算跟随**实时配置**（用户改完下一次判定即用新值）；
//  2. 「启用继续对话」这一**显式**动作才重置预算窗口（重置逻辑不能放进 ArmForResume，
//     否则每发一条提示都会白送一份预算，人工阶段的预算约束形同虚设）。

import (
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// TestTokenBudgetFollowsLiveConfig 配置热更新后预算立即变（旧快照 200000 → 实时 500000）
func TestTokenBudgetFollowsLiveConfig(t *testing.T) {
	s := &Session{
		Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 200000}},
	}
	if got := s.tokenBudget(); got != 200000 {
		t.Fatalf("无实时配置时应回落快照 200000，实际 %d", got)
	}
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 500000}}
	}
	if got := s.tokenBudget(); got != 500000 {
		t.Fatalf("预算应随实时配置变为 500000，实际 %d", got)
	}
}

// TestTokenBudgetLiveFallback 配置**尚未下发**时回落创建时快照，再回落引擎默认。
// 不能出现"实时配置读不到 → 预算变成 0 → 一轮就熔断"的退化。
//
// 2026-09-15 修正判据：此前用"实时值是否 >0"决定是否采纳，于是用户显式设置的值
// 反而被当成"读不到"而回落旧快照——用户"调完预算保存、运行中的会话不生效"的成因之一。
// 现改为看 liveConfigReady：配置没下发才回落快照；下发过就以实时值为准。
//
// 2026-09-16 语义修正（用户反馈"设 0 保存后变成 200000"）：**0 = 不限制**，
// 与同段 maxSteps/auditMaxSteps 的"0=不限制"约定统一。故：
//
//	下发后实时值 0   → 0（不限制），**不再**变成 defaultTokenBudget
//	下发后实时值 <0  → defaultTokenBudget
//	未下发 + 快照 0  → defaultTokenBudget（"配置缺失"不等于"用户选了不限制"）
func TestTokenBudgetLiveFallback(t *testing.T) {
	// ① 配置未下发（liveConfigReady=false）→ 回落创建时快照
	s := &Session{
		Config:          conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 300000}},
		liveConfig:      func() conf.AiConfig { return conf.AiConfig{} }, // 零值：尚未 SetAiConfig
		liveConfigReady: func() bool { return false },
	}
	if got := s.tokenBudget(); got != 300000 {
		t.Fatalf("配置未下发时应回落快照 300000，实际 %d", got)
	}

	// ② 配置已下发且用户显式设 0 → **0 = 不限制**（原样返回 0，不退回过期快照、也不当默认值）
	s.liveConfigReady = func() bool { return true }
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 0}}
	}
	if got := s.tokenBudget(); got != 0 {
		t.Fatalf("用户显式设 0 表示「不限制」，应原样返回 0，实际 %d", got)
	}

	// ③ 配置已下发且用户填负数 → 取引擎默认（"用默认"的显式表达）
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: -1}}
	}
	if got := s.tokenBudget(); got != defaultTokenBudget {
		t.Fatalf("填负数应取引擎默认 %d，实际 %d", defaultTokenBudget, got)
	}

	// ④ 配置**未下发**且快照为 0 → 引擎默认。
	// 刻意把"配置缺失"与"用户选了不限制"区分开：前者是链路异常，不该静默关掉成本闸门。
	s2 := &Session{
		Config:          conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 0}},
		liveConfigReady: func() bool { return false },
		liveConfig:      func() conf.AiConfig { return conf.AiConfig{} },
	}
	if got := s2.tokenBudget(); got != defaultTokenBudget {
		t.Fatalf("配置未下发且快照为 0 时应回落默认 %d（配置缺失≠用户选择不限制），实际 %d", defaultTokenBudget, got)
	}
}

// TestTokenBudgetZeroMeansUnlimited 固化"0 = 不限制"的语义与**不必熔断**的行为。
//
// 这条来自用户实测反馈：他在界面把「Token 预算/任务」设为 0（以为是"无限"），
// 保存后界面又变成 200000。修复分两半：
//   - Agent 侧：tokenBudget() 返回 0，且熔断判定必须带 `budget > 0` 守卫
//     （缺守卫时 `used > 0` 第一轮就成立 → 设 0 反而秒熔断，与意图正好相反）；
//   - GUI 侧：0 不再被改写（见 tests/tokenBudget.test.ts）。
//
// 此处只断言 Agent 侧：0 时预算返回 0，且任意用量都不触发"超预算"。
func TestTokenBudgetZeroMeansUnlimited(t *testing.T) {
	s := &Session{
		Config:          conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 0}},
		liveConfig:      func() conf.AiConfig { return conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 0}} },
		liveConfigReady: func() bool { return true },
	}
	if got := s.tokenBudget(); got != 0 {
		t.Fatalf("0 应表示不限制（返回 0），实际 %d", got)
	}
	// 打**生产判定函数** budgetExceeded（Agent.go 的熔断判定就是调它）：
	// 预算 0 时无论用多少都不熔断。这里刻意不自己照抄条件——照抄的写法
	// 在生产代码被改坏时依然会绿（负向验证实测过）。
	budget := s.tokenBudget()
	for _, used := range []int{0, 1, 100000, 50000000, 1 << 30} {
		if budgetExceeded(budget, used) {
			t.Fatalf("预算 0（不限制）不应触发熔断，used=%d", used)
		}
	}
}

// TestBudgetExceeded 熔断判定的边界（生产函数，非测试内复述逻辑）
func TestBudgetExceeded(t *testing.T) {
	cases := []struct {
		budget, used int
		want         bool
		desc         string
	}{
		{0, 0, false, "0=不限制：用 0 也不熔断"},
		{0, 1, false, "0=不限制：用了 1 也不熔断"},
		{0, 1 << 30, false, "0=不限制：用满 10 亿也不熔断"},
		{-1, 1 << 30, false, "负数同样按不限制处理（调用方已解析成默认值，此为兜底）"},
		{50000000, 49999999, false, "未超上限"},
		{50000000, 50000000, false, "恰好等于上限不算超（沿用既有 > 而非 >= 语义，避免边界抖动）"},
		{50000000, 50000001, true, "超出上限 1 即熔断"},
		{1, 2, true, "极小上限也能正常熔断"},
	}
	for _, c := range cases {
		if got := budgetExceeded(c.budget, c.used); got != c.want {
			t.Errorf("budgetExceeded(%d, %d) = %v，期望 %v（%s）", c.budget, c.used, got, c.want, c.desc)
		}
	}
}

// TestTokenBudgetDefaultIsFiftyMillion 默认预算为 5000w（用户要求：原 200000 太小）。
func TestTokenBudgetDefaultIsFiftyMillion(t *testing.T) {
	if defaultTokenBudget != 50000000 {
		t.Fatalf("引擎默认预算应为 5000w=50000000（原 200000 会在正常任务中途熔断），实际 %d", defaultTokenBudget)
	}
}

// TestTokenBudgetTextRendersUnlimited 预算文本：0 显示「不限制」而不是「0」，
// 否则事件流/日志会出现"本轮 token 预算 0"这种自相矛盾的提示。
func TestTokenBudgetTextRendersUnlimited(t *testing.T) {
	if got := tokenBudgetText(0); got != "不限制" {
		t.Errorf("预算 0 应显示「不限制」，实际 %q", got)
	}
	if got := tokenBudgetText(-1); got != "不限制" {
		t.Errorf("负值（按默认解析后不会出现）也应显示「不限制」，实际 %q", got)
	}
	if got := tokenBudgetText(50000000); got != "50000000" {
		t.Errorf("正数应显示原值，实际 %q", got)
	}
}

// TestGrantFreshBudgetOnResume 显式「启用继续对话」后本轮用量从 0 起算：
// 这正是"调大预算 + 重新启用"能继续跑的关键（不再拿上一轮已耗尽的基数判定）。
func TestGrantFreshBudgetOnResume(t *testing.T) {
	s := &Session{}
	s.TokenUsage = 226166 // 已完成的一轮（已超旧预算）
	s.GrantFreshBudget()
	if got := s.TokenUsedThisTurn(); got != 0 {
		t.Fatalf("重新启用后本轮用量应从 0 起算，实际 %d", got)
	}
	if !s.ManualModeOn() {
		t.Error("重新启用应处于人工续聊模式")
	}
	// 接着消耗一些 token：仍只按新增部分计
	s.TokenUsage = 226166 + 1234
	if got := s.TokenUsedThisTurn(); got != 1234 {
		t.Fatalf("本轮用量应为新增的 1234，实际 %d", got)
	}
}

// TestArmForResumeDoesNotResetBudgetRepeatedly 关键约束：ArmForResume（发每条提示都会调）
// **不得**重置预算窗口，否则人工阶段的预算约束形同虚设。
func TestArmForResumeDoesNotResetBudgetRepeatedly(t *testing.T) {
	s := &Session{}
	s.TokenUsage = 100000
	s.ArmForResume(time.Minute) // 首次进人工：给新预算窗口（基数=100000）
	s.TokenUsage = 130000       // 人工阶段消耗 30000
	s.ArmForResume(time.Minute) // 再发一条提示 → 不应重置
	if got := s.TokenUsedThisTurn(); got != 30000 {
		t.Fatalf("重复 ArmForResume 不得重置预算窗口，本轮用量应为 30000，实际 %d", got)
	}
}

// TestResumeSessionGrantsFreshBudget 管理器入口：ResumeSession 应重置预算窗口，
// 使"会话因预算熔断 → 调大预算 → 点启用 → 继续对话"整条链路可用。
func TestResumeSessionGrantsFreshBudget(t *testing.T) {
	m := newTestManager()
	s := &Session{Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 200000}}}
	s.Finished = true
	s.TokenUsage = 260000 // 已超预算（模拟被熔断的会话）
	m.parkSession("s-budget", s)

	// 用户在设置里把预算调大（实时配置）
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxTokensPerTask: 800000}}
	}
	if err := m.ResumeSession("s-budget"); err != nil {
		t.Fatalf("启用续聊失败: %v", err)
	}
	if got := s.TokenUsedThisTurn(); got != 0 {
		t.Fatalf("启用后应获得新的预算窗口（本轮用量 0），实际 %d", got)
	}
	if got := s.tokenBudget(); got != 800000 {
		t.Fatalf("生效预算应为实时配置的 800000，实际 %d", got)
	}
	// 反证：若仍按旧口径（快照 200000 且基数未重置），此刻 260000 早已"超预算"
	if s.TokenUsedThisTurn() > s.tokenBudget() {
		t.Fatal("刚启用就被判定超预算 —— 预算窗口与实时配置未生效")
	}
}
