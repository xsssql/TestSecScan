package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestShouldNudgeImmediateReport 「发现即上报」提醒触发时机（2026-09-14）。
// 场景来源：任务级会话确认命令注入 RCE 后一路继续测试到最大轮数失败、全程未上报 —— 需要在
// 「开局若干轮仍无上报」与「临近最大轮数」两个节点把模型拉回来。
func TestShouldNudgeImmediateReport(t *testing.T) {
	cases := []struct {
		name     string
		step     int
		maxSteps int
		reported int
		want     bool
	}{
		{"未上报第5轮→提醒", 5, 25, 0, true},
		{"未上报第10轮→提醒", 10, 25, 0, true},
		{"未上报第15轮→提醒", 15, 25, 0, true},
		{"未上报非5倍数轮→不提醒", 7, 25, 0, false},
		{"已上报且非临近上限→不提醒", 10, 25, 2, false},
		{"已上报临近上限→仍提醒防漏报", 23, 25, 3, true},
		{"未上报临近上限→提醒", 23, 25, 0, true},
		{"第 0 轮/非法轮次→不提醒", 0, 25, 0, false},
		{"maxSteps=0 按默认 25 处理", 5, 0, 0, true},
		{"预算过小(5)时不提醒（无位置）", 5, 5, 0, false},
		{"预算刚好 8：仅未上报周期提醒", 5, 8, 0, true},
		{"预算 10 临近上限提醒", 8, 10, 0, true},
	}
	for _, c := range cases {
		if got := shouldNudgeImmediateReport(c.step, c.maxSteps, c.reported); got != c.want {
			t.Errorf("%s: shouldNudgeImmediateReport(%d,%d,%d)=%v want %v",
				c.name, c.step, c.maxSteps, c.reported, got, c.want)
		}
	}
}

// TestBuildAuditFindingReport 审计发现 → 上报结构映射（名称回退、等级收敛、来源标记、URL 回退）。
//
// 2026-09-16 口径变更：不再产出 NotTested / 建议请求——本函数只负责把**真实 POC 报文**
// 与实测状态组装成上报结构，无报文的发现由 `reportAuditFindingNow`/`pickUnreportedFindings`
// 在更外层拦下（见 audit_report_tag_test.go）。
func TestBuildAuditFindingReport(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{
		SessionId: "ais-test",
		TaskIde:   "task-1",
		SeedUrls:  []string{"http://10.0.0.1:811/index.php"},
	}}

	// 1) 规则名优先、等级保留、URL 取种子、报文原样携带（响应可空）
	f := conf.AiAuditFinding{
		Id: "f1", RuleName: "命令注入", RiskLevel: 4, File: "ping.php", Line: 7, MatchText: "shell_exec",
		PocAttempted: 1, PocMethod: "GET",
		PocRequest: "GET /ping.php?host=127.0.0.1 HTTP/1.1\nHost: 10.0.0.1:811\n",
	}
	r := buildAuditFindingReport(s, f, "事务补报")
	if r.Name != "命令注入" || r.Rank != "4" || r.URL != "http://10.0.0.1:811/index.php" {
		t.Fatalf("基本映射错误: %+v", r)
	}
	// 不再打禁测标签（有报文即视为已实测）
	if r.NotTested || r.BlockedReason != "" {
		t.Errorf("新口径下不得再打 not_tested / blocked_reason: %+v", r)
	}
	// 报文必须原样携带（trim 首尾空白后）
	if r.Request != strings.TrimSpace(f.PocRequest) {
		t.Errorf("应原样携带真实请求报文，实际 %q", r.Request)
	}
	if !strings.Contains(r.Evidence, "[实测]") {
		t.Errorf("证据应标明已实测，实际 %q", r.Evidence)
	}
	if r.SessionId != "ais-test" || r.Method != "GET" {
		t.Errorf("会话/方法字段错误: %+v", r)
	}

	// 2) 有 PocUrl 时优先用真实目标（而非源码级伪 URL），方法取 POC 方法
	f1 := f
	f1.PocUrl = "http://10.0.0.1:811/real.php"
	f1.PocMethod = "POST"
	r1 := buildAuditFindingReport(s, f1, "x")
	if r1.URL != "http://10.0.0.1:811/real.php" || r1.Method != "POST" {
		t.Errorf("有 PocUrl/PocMethod 时应优先使用，实际 URL=%q Method=%q", r1.URL, r1.Method)
	}

	// 3) 无规则名时回退 RuleIde；等级越界收敛为中危(2)；无种子/无漏洞URL时用代码审计伪地址
	s2 := &Session{Task: conf.AiPentestTask{SessionId: "ais-2", TaskIde: "task-2"}}
	f2 := conf.AiAuditFinding{Id: "f2", RuleIde: "php/sql-injection", RiskLevel: 0, File: "a.php", Line: 3}
	r2 := buildAuditFindingReport(s2, f2, "x")
	if r2.Name != "php/sql-injection" {
		t.Errorf("应回退 RuleIde，实际 %q", r2.Name)
	}
	if r2.Rank != "2" {
		t.Errorf("等级越界应收敛为中危(2)，实际 %q", r2.Rank)
	}
	if r2.URL != "代码审计://a.php:3" {
		t.Errorf("无目标 URL 应用代码审计伪地址，实际 %q", r2.URL)
	}
	// 无 PocMethod 时方法回退 GET（HTTP 报文默认）
	if r2.Method != "GET" {
		t.Errorf("无 PocMethod 应回退 GET，实际 %q", r2.Method)
	}
}

// TestAuditFindingName 名称回退（规则名 → 规则 Ide → 空）
func TestAuditFindingName(t *testing.T) {
	if got := auditFindingName(conf.AiAuditFinding{RuleName: " XSS "}); got != "XSS" {
		t.Errorf("规则名应被 trim，实际 %q", got)
	}
	if got := auditFindingName(conf.AiAuditFinding{RuleIde: "rule/ide"}); got != "rule/ide" {
		t.Errorf("应回退 RuleIde，实际 %q", got)
	}
	if got := auditFindingName(conf.AiAuditFinding{}); got != "" {
		t.Errorf("都没有时应为空，实际 %q", got)
	}
}

// TestReconcileOnceGuard 收尾对账幂等：finish 与失败收尾路径共用，最多执行一次。
func TestReconcileOnceGuard(t *testing.T) {
	s := &Session{}
	if !s.markReconcileOnce() {
		t.Fatal("首次应允许对账")
	}
	if s.markReconcileOnce() {
		t.Error("第二次不应再对账（幂等保护失效）")
	}
}
