package aiAgent

// ============================================================================
// llm_failure_test.go —— LLM 连续失败上报与熔断（2026-09-15 新增）
// ============================================================================
// 背景（用户实测）：服务商持续限流（HTTP 429）时，审计自动 POC 这类逐条处理的阶段把
// 每次失败吞进 failCnt 后 continue，会话照常"跑完"；GUI 上一直没数据也没错误，
// 用户必须去翻 AiAgent 日志才知道服务商挂了。参考 Codex 的做法：错误要带原因与处置
// 建议冒到界面上，并在持续失败时**明确终止**而不是无限空转。
//
// 本文件固化：
//   1. 连续失败达阈值 → 判定服务商不可用（返回 true）并只上报一次（幂等）；
//   2. 成功一次即清零（偶发 429 不算"持续失败"，避免误杀长会话）；
//   3. 错误文案带可操作建议（按状态码分流）；
//   4. chatLLM 统一漏斗真会记账。
// ============================================================================

import (
	"context"
	"errors"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func newFailTestSession() *Session {
	return &Session{
		Task:   conf.AiPentestTask{SessionId: "aitask-fail", VulnHash: "vf"},
		Config: snapshotTestConfig(),
		LLM:    newLLMClient(),
	}
}

// TestLLMFailStreakAbortsAtThreshold 连续失败到阈值才熔断，且熔断只"上报一次"（幂等）
func TestLLMFailStreakAbortsAtThreshold(t *testing.T) {
	s := newFailTestSession()
	err429 := errors.New(`LLM 返回 HTTP 429: {"code":"RATE_LIMITED","message":"请求过于频繁"}`)

	for i := 1; i < llmFailAbortStreak; i++ {
		if s.noteLLMFailure(err429) {
			t.Fatalf("第 %d 次失败不应熔断（阈值 %d）", i, llmFailAbortStreak)
		}
		if s.LLMAbortReason() != "" {
			t.Fatalf("第 %d 次失败不应记录熔断原因", i)
		}
	}
	// 达到阈值
	if !s.noteLLMFailure(err429) {
		t.Fatalf("第 %d 次连续失败应判定服务商不可用", llmFailAbortStreak)
	}
	reason := s.LLMAbortReason()
	if reason == "" {
		t.Fatal("熔断后应记录原因（落库 ErrorMsg 用）")
	}
	if !strings.Contains(reason, "429") {
		t.Fatalf("熔断原因应包含真实错误文本，实际 %q", reason)
	}
	// 幂等：再次失败仍返回 true，但原因不被覆盖（保证只上报一次的那条内容稳定）
	if !s.noteLLMFailure(errors.New("另一个错误")) {
		t.Fatal("已熔断后继续失败仍应返回 true")
	}
	if s.LLMAbortReason() != reason {
		t.Fatalf("熔断原因不应被后续错误覆盖：%q -> %q", reason, s.LLMAbortReason())
	}
}

// TestLLMSuccessResetsStreak 一次成功即清零连续计数（累计数保留供报告统计）
func TestLLMSuccessResetsStreak(t *testing.T) {
	s := newFailTestSession()
	for i := 0; i < llmFailAbortStreak-1; i++ {
		s.noteLLMFailure(errors.New("boom"))
	}
	s.noteLLMSuccess()
	// 清零后再失败，不应立刻熔断
	if s.noteLLMFailure(errors.New("boom")) {
		t.Fatal("成功一次后连续计数应清零，不应立刻熔断")
	}
	streak, total, last := s.LLMFailStats()
	if streak != 1 {
		t.Fatalf("连续失败应为 1，实际 %d", streak)
	}
	if total != llmFailAbortStreak { // 之前 9 次 + 本次 1 次
		t.Fatalf("累计失败应保留（报告用），实际 %d", total)
	}
	if last != "boom" {
		t.Fatalf("最近错误应被记录，实际 %q", last)
	}
}

// TestLLMFailureNoticeIsActionable GUI 上看到的错误文案必须能指导操作（不只是 HTTP 状态码）
func TestLLMFailureNoticeIsActionable(t *testing.T) {
	notice := buildLLMFailureNotice("代码审计自动验证", llmFailAbortStreak, 12, "LLM 返回 HTTP 429: RATE_LIMITED", llmFailAbortStreak)
	for _, want := range []string{"代码审计自动验证", "连续失败", "429", "AI 设置", "排查"} {
		if !strings.Contains(notice, want) {
			t.Fatalf("错误文案应包含 %q，实际：\n%s", want, notice)
		}
	}
	// 包含熔断次数与影响说明（用户要知道"任务为什么停了"）
	if !strings.Contains(notice, "已终止本会话") {
		t.Fatalf("应说明会话已被终止，实际：\n%s", notice)
	}
}

// TestLLMRetryHintByStatusCode 处置建议按错误类型分流
func TestLLMRetryHintByStatusCode(t *testing.T) {
	cases := []struct {
		err  string
		want string
	}{
		{"LLM 返回 HTTP 429", "限流"},
		{"LLM 返回 HTTP 401", "鉴权"},
		{"LLM 返回 HTTP 404", "baseUrl"},
		{"context deadline exceeded", "超时"},
		{"dial tcp 127.0.0.1:443: connect: connection refused", "网络不可达"},
		{"insufficient balance", "额度不足"},
		{"完全没见过的错误", "AI 设置"},
	}
	for _, c := range cases {
		if got := llmRetryHintFor(c.err); !strings.Contains(got, c.want) {
			t.Fatalf("错误 %q 的建议应包含 %q，实际 %q", c.err, c.want, got)
		}
	}
}

// TestChatLLMRecordsFailure chatLLM 是会话内 LLM 调用的统一漏斗，必须真的记账。
// 用"配置不完整"触发一次本地失败（不出网，离线可跑）。
func TestChatLLMRecordsFailure(t *testing.T) {
	s := newFailTestSession()
	// baseUrl/model 为空 → llmClient.Chat 立即返回错误，无需网络
	bad := conf.AiProviderConfig{}
	if _, _, err := s.chatLLM(context.Background(), bad, nil, nil, nil, nil); err == nil {
		t.Fatal("配置不完整应返回错误")
	}
	streak, total, last := s.LLMFailStats()
	if streak != 1 || total != 1 {
		t.Fatalf("失败应被记账：连续=%d 累计=%d", streak, total)
	}
	if last == "" {
		t.Fatal("应记录最近错误文本")
	}
}

// TestLLMFailAbortErrMsg 熔断原因落库文案：保证含原因与最后错误，且不重复拼接
func TestLLMFailAbortErrMsg(t *testing.T) {
	got := llmFailAbortErrMsg("LLM 连续失败 10 次：HTTP 429", "HTTP 429")
	if !strings.Contains(got, "LLM 连续失败 10 次") {
		t.Fatalf("应保留原因，实际 %q", got)
	}
	if strings.Count(got, "HTTP 429") != 1 {
		t.Fatalf("最后错误已在原因里时不应重复拼接，实际 %q", got)
	}
	// 原因为空时的兜底
	if got := llmFailAbortErrMsg("", "boom"); !strings.Contains(got, "boom") {
		t.Fatalf("应兜底拼上最后错误，实际 %q", got)
	}
}

// ── 2026-09-15 追加：认证类错误快速熔断 + 阶段名（用户实测"50 条全失败、10 分钟零提示"）──

// TestAuthErrorUsesTighterThreshold 认证/配置类错误（401 等）用更紧的阈值：
// 重试与继续逐条打都无意义，实测 50 条 × 每条约 12 秒 ≈ 10 分钟静默，必须尽早停。
func TestAuthErrorUsesTighterThreshold(t *testing.T) {
	s := newFailTestSession()
	err401 := errors.New(`LLM 调用失败: LLM 返回 HTTP 401: {"code":"UNAUTHORIZED","message":"未认证或登录已过期"}`)

	for i := 1; i < llmFailAbortStreakAuth; i++ {
		if s.noteLLMFailure(err401) {
			t.Fatalf("第 %d 次 401 不应熔断（阈值为 %d，不是通用的 %d）", i, llmFailAbortStreakAuth, llmFailAbortStreak)
		}
	}
	if !s.noteLLMFailure(err401) {
		t.Fatalf("第 %d 次 401 应立刻熔断", llmFailAbortStreakAuth)
	}
	if s.LLMAbortReason() == "" {
		t.Fatal("熔断后应有原因")
	}
}

// TestRateLimitStillUsesGeneralThreshold 429 是可恢复错误，**不得**被收紧
// （否则一次网络抖动就会误杀正在正常推进的会话）。
func TestRateLimitStillUsesGeneralThreshold(t *testing.T) {
	s := newFailTestSession()
	err429 := errors.New(`LLM 返回 HTTP 429: {"code":"RATE_LIMITED"}`)
	for i := 1; i < llmFailAbortStreak; i++ {
		if s.noteLLMFailure(err429) {
			t.Fatalf("第 %d 次 429 不应熔断（应走通用阈值 %d）", i, llmFailAbortStreak)
		}
	}
	if !s.noteLLMFailure(err429) {
		t.Fatalf("第 %d 次 429 应熔断", llmFailAbortStreak)
	}
}

// TestIsNonRetryableLLMError 分类：认证/配置类为真，限流/网络类为假
func TestIsNonRetryableLLMError(t *testing.T) {
	yes := []string{
		"LLM 返回 HTTP 401: UNAUTHORIZED",
		"LLM 返回 HTTP 403: Forbidden",
		"LLM 返回 HTTP 404: model not found",
		"LLM 返回 HTTP 400: invalid request",
		`{"code":"UNAUTHORIZED","message":"未认证或登录已过期"}`,
		"invalid api key",
	}
	no := []string{
		"LLM 返回 HTTP 429: RATE_LIMITED",
		"LLM 返回 HTTP 500: internal error",
		"LLM 返回 HTTP 503",
		"context deadline exceeded",
		"dial tcp 127.0.0.1:443: connect: connection refused",
		"LLM 请求网络错误: EOF",
	}
	for _, c := range yes {
		if !isNonRetryableLLMError(c) {
			t.Fatalf("应判为不可重试: %q", c)
		}
	}
	for _, c := range no {
		if isNonRetryableLLMError(c) {
			t.Fatalf("不应判为不可重试（属可恢复）: %q", c)
		}
	}
}

// TestNoticeShowsPhaseAndAuthHint 错误事件必须**显示阶段名**并给出针对性提示，
// 这样用户不必翻日志就知道"卡在哪一步、是不是 Key 的问题"。
func TestNoticeShowsPhaseAndAuthHint(t *testing.T) {
	s := newFailTestSession()
	s.SetLLMPhase("代码审计自动验证")
	if got := s.llmPhaseName(); got != "代码审计自动验证" {
		t.Fatalf("阶段名应为设置值，实际 %q", got)
	}
	notice := buildLLMFailureNotice("代码审计自动验证", llmFailAbortStreakAuth, 5,
		`LLM 返回 HTTP 401: UNAUTHORIZED`, llmFailAbortStreakAuth)
	for _, want := range []string{"代码审计自动验证", "阈值 3", "401", "认证/配置类确定性错误"} {
		if !strings.Contains(notice, want) {
			t.Fatalf("文案应包含 %q，实际：\n%s", want, notice)
		}
	}
	// 未设置阶段时的兜底名
	s2 := newFailTestSession()
	if got := s2.llmPhaseName(); got != "AI 会话" {
		t.Fatalf("未设阶段应兜底为「AI 会话」，实际 %q", got)
	}
}
