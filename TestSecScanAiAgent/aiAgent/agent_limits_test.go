package aiAgent

import (
	"fmt"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestEffectiveMaxSteps 审计会话轮数选择（2026-09-14）。
// 场景来源：代码审计要逐条核验几十上百条发现，全局 25 轮不够（用户实测会话因此耗尽轮数失败）。
func TestEffectiveMaxSteps(t *testing.T) {
	mk := func(auditEnabled bool, globalSteps, auditSteps int) *Session {
		return &Session{
			Task:   conf.AiPentestTask{AuditEnabled: auditEnabled},
			Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxSteps: globalSteps, AuditMaxSteps: auditSteps}},
		}
	}

	// 审计会话：AuditMaxSteps=0 → 不限制
	if got := mk(true, 25, 0).effectiveMaxSteps(); got != unlimitedAgentSteps {
		t.Errorf("审计会话 0 应为不限制，实际 %d", got)
	}
	// 审计会话：AuditMaxSteps>0 → 该值（不受全局 25 限制）
	if got := mk(true, 25, 80).effectiveMaxSteps(); got != 80 {
		t.Errorf("审计会话应取 AuditMaxSteps=80，实际 %d", got)
	}
	// 审计会话：AuditMaxSteps<0 → 沿用全局
	if got := mk(true, 25, -1).effectiveMaxSteps(); got != 25 {
		t.Errorf("AuditMaxSteps<0 应沿用全局 25，实际 %d", got)
	}
	// 非审计会话：忽略 AuditMaxSteps，用全局
	if got := mk(false, 25, 0).effectiveMaxSteps(); got != 25 {
		t.Errorf("非审计会话应用全局 25，实际 %d", got)
	}
	if got := mk(false, 25, 80).effectiveMaxSteps(); got != 25 {
		t.Errorf("非审计会话不应受 AuditMaxSteps 影响，实际 %d", got)
	}
	// 全局非法（<=0）→ 回退默认 25
	if got := mk(false, 0, 0).effectiveMaxSteps(); got != defaultAgentMaxSteps {
		t.Errorf("全局 maxSteps 非法应回退默认 %d，实际 %d", defaultAgentMaxSteps, got)
	}
	// AuditOnly（仅审计）同样走审计分支
	s := &Session{Task: conf.AiPentestTask{AuditOnly: true}, Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{MaxSteps: 25, AuditMaxSteps: 90}}}
	if got := s.effectiveMaxSteps(); got != 90 {
		t.Errorf("AuditOnly 会话应取 AuditMaxSteps=90，实际 %d", got)
	}
	// maxStepsText
	if maxStepsText(unlimitedAgentSteps) != "不限" || maxStepsText(25) != "25" {
		t.Errorf("maxStepsText 异常: %q %q", maxStepsText(unlimitedAgentSteps), maxStepsText(25))
	}
}

// TestPocRoundLimit 单缺陷 POC 尝试轮数上限（2026-09-14）。
func TestPocRoundLimit(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, caPocMaxRounds},  // 0=不限制 → 硬上限
		{-3, caPocMaxRounds}, // 负数=不限制 → 硬上限
		{1, 1},
		{2, 2},
		{5, caPocMaxRounds},  // 等于硬上限
		{99, caPocMaxRounds}, // 超上限收敛
	}
	for _, c := range cases {
		if got := pocRoundLimit(c.in); got != c.want {
			t.Errorf("pocRoundLimit(%d)=%d want %d", c.in, got, c.want)
		}
	}
}

// TestBuildAuditFindingsPromptCompact 审计发现提示的"紧凑化"（2026-09-14）：
// 只逐条列出前 N 条（等级降序），其余给条数与提示，避免数百条全量注入占用上下文。
func TestBuildAuditFindingsPromptCompact(t *testing.T) {
	findings := make([]conf.AiAuditFinding, 0, 100)
	for i := 0; i < 100; i++ {
		lv := 1
		if i < 3 {
			lv = 4 // 前 3 条严重，验证排序生效
		}
		findings = append(findings, conf.AiAuditFinding{
			Id: fmt.Sprintf("f-%03d", i), RuleName: "rule", RiskLevel: lv,
			File: "a.php", Line: i + 1, Snippet: strings.Repeat("x", 500),
		})
	}
	out := buildAuditFindingsPrompt(findings)
	listed := strings.Count(out, "\n- [")
	if listed != auditFindingsPromptMaxList {
		t.Errorf("应逐条列出 %d 条，实际 %d", auditFindingsPromptMaxList, listed)
	}
	if !strings.Contains(out, "另有 40 条未逐条列出") {
		t.Errorf("应提示未列出的条数，实际输出片段: %s", tailStr(out, 200))
	}
	// 等级降序：第一条应是严重
	if !strings.HasPrefix(strings.TrimSpace(out[strings.Index(out, "\n- ["):]), "- [严重]") {
		t.Errorf("首条应为严重（等级降序），实际输出片段: %s", out[strings.Index(out, "\n- ["):][:40])
	}
	// 单条 Snippet 已截断（<500）
	if strings.Contains(out, strings.Repeat("x", 200)) {
		t.Error("Snippet 未按紧凑规则截断")
	}
	if buildAuditFindingsPrompt(nil) != "" {
		t.Error("空发现应返回空串")
	}
}

func tailStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
