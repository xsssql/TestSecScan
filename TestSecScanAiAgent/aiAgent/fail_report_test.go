package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestBuildFailReport 失败兜底报告（2026-09-14）：报告永不为空，且包含原因/进展/建议。
func TestBuildFailReport(t *testing.T) {
	steps := []map[string]any{
		{"step": "action", "tool": "browser_navigate", "url": "http://t/", "success": true, "time": "10:00:01"},
		{"step": "action", "tool": "http_request", "url": "http://t/ping.php?host=1", "success": true, "time": "10:00:05"},
		{"step": "action", "tool": "http_request", "url": "http://t/admin.php", "success": false, "time": "10:00:09"},
	}
	findings := []conf.AiAuditFinding{
		{Id: "f1", Status: "confirmed"}, {Id: "f2", Status: "pending"},
		{Id: "f3", Status: "false_positive"}, {Id: "f4", Status: ""},
	}

	// 1) token 超预算
	out := buildFailReport(failReportInput{
		Status: conf.AiTaskFailed, ErrMsg: "已达到单任务 token 预算上限(200000)，强制结束（当前已消耗 200123）",
		TokenUsage: 200123, Steps: steps, ReportedVulns: []string{"SQL注入-联合注入", "命令注入"}, Findings: findings,
	})
	for _, want := range []string{
		"会话未正常完成", "失败原因", "token 预算上限",
		"SQL注入-联合注入", "命令注入",
		"候选合计 4 条 · 已确认 1 · 误报 1 · 待验证 2",
		"http_request（成功）", "http_request（失败）",
		"Token 预算/任务", // 建议
	} {
		if !strings.Contains(out, want) {
			t.Errorf("报告缺少 %q\n---\n%s", want, out)
		}
	}

	// 2) 轮数上限（建议应指向轮数）
	out2 := buildFailReport(failReportInput{Status: conf.AiTaskFailed, ErrMsg: "已达到最大轮数(100)仍未得出结论"})
	if !strings.Contains(out2, "最大轮数") || !strings.Contains(out2, "代码审计最大对话轮数") {
		t.Errorf("轮数失败建议不正确:\n%s", out2)
	}
	// 3) LLM 失败
	out3 := buildFailReport(failReportInput{Status: conf.AiTaskFailed, ErrMsg: "LLM 调用失败: connection reset"})
	if !strings.Contains(out3, "服务商可用性") {
		t.Errorf("LLM 失败建议不正确:\n%s", out3)
	}
	// 4) 空输入不 panic，报告仍非空且提示未上报
	out4 := buildFailReport(failReportInput{Status: conf.AiTaskStopped})
	if !strings.Contains(out4, "本次会话未上报漏洞") || !strings.Contains(out4, "已终止") {
		t.Errorf("空输入报告异常:\n%s", out4)
	}
	// 5) Conclusion 非空且含原因
	if c := buildFailConclusion("已达到最大轮数(25)仍未得出结论"); !strings.Contains(c, "最大轮数") {
		t.Errorf("失败结论应含原因, got %q", c)
	}
	if buildFailConclusion("") == "" {
		t.Error("空原因也应给出非空结论")
	}
}

// TestContextDigest 上下文压缩摘要：保留已上报漏洞 / 审计统计 / 近期 URL，且不调用 LLM。
func TestContextDigest(t *testing.T) {
	s := &Session{
		reportedVulnNames: map[string]bool{"xss": true, "命令注入": true},
		AuditFindings: []conf.AiAuditFinding{
			{Id: "f1", Status: "confirmed"}, {Id: "f2", Status: "pending"},
		},
		StepTrace: []map[string]any{
			{"step": "action", "tool": "http_request", "url": "http://t/a.php"},
			{"step": "action", "tool": "http_request", "url": "http://t/b.php"},
			{"step": "action", "tool": "http_request", "url": "http://t/a.php"}, // 去重
		},
	}
	d := s.contextDigestLocked()
	for _, want := range []string{"已上报漏洞", "命令注入", "xss", "代码审计发现", "候选 2", "http://t/a.php", "http://t/b.php"} {
		if !strings.Contains(d, want) {
			t.Errorf("摘要缺少 %q\n%s", want, d)
		}
	}
	// 去重：a.php 只出现一次
	if strings.Count(d, "http://t/a.php") != 1 {
		t.Errorf("URL 未去重: %s", d)
	}
	// 空会话返回空串
	if (&Session{}).contextDigestLocked() != "" {
		t.Error("空会话摘要应为空串")
	}
}
