package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestPickUnreportedFindings 收尾对账候选筛选（2026-09-13，2026-09-16 加报文门槛）。
// 场景来源：用户实测「报告里有 存储型XSS+SQLi(comment.php, medium, 源码确认)，但扫描结果里没有」——
// 该条属于 confirmed 但未上报，必须在收尾时被挑出来补报；同时不能重复补报已有/已上报的条目。
//
// 2026-09-16 起**必须有真实 POC 报文**（PocAttempted==1 且 PocRequest 非空）：
// 扫描结果只收录可复现的漏洞，无报文的发现留在「代码审计结果」面板（见 f9 用例）。
func TestPickUnreportedFindings(t *testing.T) {
	withPacket := func(f conf.AiAuditFinding) conf.AiAuditFinding {
		f.PocAttempted = 1
		f.PocRequest = "GET /" + f.File + " HTTP/1.1\nHost: 10.0.0.1\n"
		return f
	}
	findings := []conf.AiAuditFinding{
		withPacket(conf.AiAuditFinding{Id: "f1", RuleName: "存储型XSS+SQLi", File: "comment.php", Line: 10, RiskLevel: 2, Status: "confirmed"}),
		withPacket(conf.AiAuditFinding{Id: "f2", RuleName: "命令注入", File: "ping.php", Line: 3, RiskLevel: 4, Status: "confirmed"}),
		{Id: "f3", RuleName: "误报项", File: "a.php", Line: 1, RiskLevel: 1, Status: "false_positive"},
		{Id: "f4", RuleName: "待验证项", File: "b.php", Line: 2, RiskLevel: 3, Status: "pending"},
		{Id: "f5", RuleName: "已被忽略", File: "c.php", Line: 5, RiskLevel: 3, Status: "ignored"},
		{Id: "f6", RuleName: "", RuleIde: "", File: "d.php", Line: 9, Status: "confirmed"},                         // 无名称 → 跳过
		withPacket(conf.AiAuditFinding{Id: "f7", RuleName: "扫描结果已有", File: "e.php", Line: 7, Status: "confirmed"}), // 已在扫描结果 → 跳过
		withPacket(conf.AiAuditFinding{Id: "f8", RuleName: "本会话已上报", File: "f.php", Line: 8, Status: "confirmed"}), // 已 report_vuln → 跳过
		// f9：confirmed 但**从未跑 POC**（无报文）→ 新口径下必须被过滤（不进扫描结果）
		{Id: "f9", RuleName: "无报文源码确认项", File: "g.php", Line: 11, RiskLevel: 4, Status: "confirmed"},
	}
	existing := map[string]bool{"扫描结果已有": true}
	reported := map[string]bool{"本会话已上报": true}
	isReported := func(name string) bool { return reported[name] }

	got := pickUnreportedFindings(findings, existing, isReported)
	if len(got) != 2 {
		t.Fatalf("应挑出 2 条待补报（存储型XSS+SQLi / 命令注入），实际 %d: %+v", len(got), got)
	}
	names := map[string]bool{}
	for _, f := range got {
		names[f.RuleName] = true
	}
	if !names["存储型XSS+SQLi"] || !names["命令注入"] {
		t.Errorf("补报候选错误: %+v", got)
	}
	// 报文门槛：无报文的 confirmed 发现不得进入候选（f9）
	for _, f := range got {
		if f.RuleName == "无报文源码确认项" {
			t.Error("无 POC 报文的发现不得进入补报候选（扫描结果只收录可复现漏洞）")
		}
		if !auditFindingHasPacket(f) {
			t.Errorf("补报候选必须带真实报文，实际 %q 无报文", f.RuleName)
		}
	}
	// 大小写不敏感的去重（控制器漏洞名大小写可能不同）：existing 用小写命中同名发现
	existing2 := map[string]bool{"存储型xss+sqli": true}
	got2 := pickUnreportedFindings(findings, existing2, nil)
	for _, f := range got2 {
		if f.RuleName == "存储型XSS+SQLi" {
			t.Errorf("大小写不敏感去重失败，仍挑出了 %q", f.RuleName)
		}
	}
	// existing2 只排除 f1 → 余下 命令注入 / 扫描结果已有 / 本会话已上报（isReported=nil 不去重）= 3
	if len(got2) != 3 {
		t.Errorf("existing 小写命中时应剩 3 条，实际 %d", len(got2))
	}
	// isReported 为 nil 时不应 panic，且不做会话级去重 → 4 条（f1/f2/f7/f8；f9 被报文门槛拦下）
	if n := len(pickUnreportedFindings(findings, map[string]bool{}, nil)); n != 4 {
		t.Errorf("nil isReported 时应挑出 4 条，实际 %d", n)
	}
}

// TestSessionReportedVulnTracking 会话级"已上报"记录（收尾对账去重的基础）
func TestSessionReportedVulnTracking(t *testing.T) {
	s := &Session{}
	if s.isVulnReported("XSS") {
		t.Error("初始不应视为已上报")
	}
	s.markVulnReported(" 存储型XSS+SQLi ")
	if !s.isVulnReported("存储型xss+sqli") {
		t.Error("记录后应大小写不敏感地判定为已上报")
	}
	if s.reportedVulnCount() != 1 {
		t.Errorf("已上报数应为 1，实际 %d", s.reportedVulnCount())
	}
	s.markVulnReported("") // 空名不应计数
	if s.reportedVulnCount() != 1 {
		t.Errorf("空名不应计入，实际 %d", s.reportedVulnCount())
	}
}
