package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 发现质量门禁（2026-12-19）单测
// ============================================================================

func newGateSession() *Session {
	return newSession(conf.AiPentestTask{SessionId: "gate-1", VulnHash: "v1"}, conf.AiConfig{}, nil, "")
}

// 模拟一次真实发出的 http_request（入参进观察日志）
func sendObs(s *Session, args, output string) {
	s.getObservations().record("http_request", args, output, "http://a.com/x", true, s.currentStep())
}

// ---------- 报文溯源 ----------

func TestFindingRequestTokensHTTP(t *testing.T) {
	tok := findingRequestTokens("http", "GET /search?q=<script>alert(1)</script>xxxxxxxx HTTP/1.1\r\nHost: a.com\r\n\r\n")
	if len(tok) != 1 || tok[0] != "/search" {
		t.Fatalf("GET 请求应只提取路径（不含 query），实际 %v", tok)
	}
}
func TestFindingRequestTokensEmpty(t *testing.T) {
	if tok := findingRequestTokens("http", ""); len(tok) != 0 {
		t.Fatalf("空报文应无片段，实际 %v", tok)
	}
}

func TestFindingRequestTokensPostBody(t *testing.T) {
	tok := findingRequestTokens("http", "POST /api/login HTTP/1.1\r\nHost: a.com\r\nContent-Type: application/x-www-form-urlencoded\r\n\r\nusername=admin&password=123456")
	if len(tok) != 2 || tok[0] != "/api/login" || tok[1] != "username=admin&password=123456" {
		t.Fatalf("应提取路径与请求体，实际 %v", tok)
	}
}

func TestFindingRequestTokensTCPHex(t *testing.T) {
	tok := findingRequestTokens("tcp", "0x2a310d0a")
	if len(tok) != 1 || tok[0] != "2a310d0a" {
		t.Fatalf("TCP 应提取 hex 串，实际 %v", tok)
	}
	if tok := findingRequestTokens("tcp", "ab"); len(tok) != 0 {
		t.Fatalf("过短的 hex 不应产生片段，实际 %v", tok)
	}
}

func TestVerifyFindingRequestSent(t *testing.T) {
	s := newGateSession()
	sendObs(s, `{"url":"http://a.com/ping.php?host=127.0.0.1;id","method":"GET"}`, "HTTP/1.1 200 OK\nuid=33(www-data)\n")
	ok, _ := verifyFindingRequest(s.getObservations(), "http", "GET /ping.php?host=127.0.0.1;id HTTP/1.1\r\nHost: a.com\r\n\r\n")
	if !ok {
		t.Fatal("路径能对上实际发送的调用时应判定已发送")
	}
	// 换了个没发过的路径
	ok, note := verifyFindingRequest(s.getObservations(), "http", "GET /never-sent.php HTTP/1.1\r\nHost: a.com\r\n\r\n")
	if ok || !strings.Contains(note, "找不到") {
		t.Fatalf("没发过的路径不应判定已发送，实际 ok=%v note=%s", ok, note)
	}
}

func TestVerifyFindingRequestPostBodyMustMatch(t *testing.T) {
	s := newGateSession()
	sendObs(s, `{"url":"http://a.com/api/login","method":"POST","body":"username=admin&password=123456"}`, "HTTP/1.1 200 OK\n")
	ok, _ := verifyFindingRequest(s.getObservations(), "http", "POST /api/login HTTP/1.1\r\nHost: a.com\r\n\r\nusername=admin&password=123456")
	if !ok {
		t.Fatal("路径与请求体都对上时应判定已发送")
	}
	ok, _ = verifyFindingRequest(s.getObservations(), "http", "POST /api/login HTTP/1.1\r\nHost: a.com\r\n\r\nusername=admin&password=WRONGPW")
	if ok {
		t.Fatal("请求体与实际发送的不一致时不应判定已发送")
	}
}

// ---------- 结论凭据门 ----------

func TestFinishProofGateRejectsUnsupportedConfirmation(t *testing.T) {
	s := newGateSession()
	msg := finishProofGate(s, map[string]any{"risk_confirmed": true, "evidence": "POST /api/login 返回 200 + admin token"})
	if msg == "" || !strings.Contains(msg, "结论凭据不足") {
		t.Fatalf("声称确认却无凭据应被拒绝，实际：%q", msg)
	}
}

func TestFinishProofGatePassesOnVerbatimEvidence(t *testing.T) {
	s := newGateSession()
	sendObs(s, `{"url":"http://a.com/ping.php?host=127.0.0.1;id"}`, "HTTP/1.1 200 OK\nuid=33(www-data) gid=33(www-data) groups=33(www-data)\n")
	if msg := finishProofGate(s, map[string]any{"risk_confirmed": true, "evidence": "uid=33(www-data) gid=33(www-data) groups=33(www-data)"}); msg != "" {
		t.Fatalf("证据逐字命中工具输出应放行，实际：%s", msg)
	}
}

func TestFinishProofGatePassesWhenFindingReported(t *testing.T) {
	s := newGateSession()
	s.markVulnReported("SQL注入-联合注入")
	if msg := finishProofGate(s, map[string]any{"risk_confirmed": true}); msg != "" {
		t.Fatalf("已有上报发现时应放行，实际：%s", msg)
	}
}

func TestFinishProofGateSkipsAuditSessions(t *testing.T) {
	s := newGateSession()
	s.Task.AuditOnly = true
	if msg := finishProofGate(s, map[string]any{"risk_confirmed": true}); msg != "" {
		t.Fatalf("代码审计会话的证据是源码位置，不受此门约束，实际：%s", msg)
	}
}

func TestExecuteFinishAppliesProofGate(t *testing.T) {
	prev := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(_ string, _ any) error { return nil }
	t.Cleanup(func() { conf.Call.SendTaskEventToController = prev })
	s := newGateSession()
	res := executeFinish(nil, map[string]any{"risk_confirmed": true, "conclusion": "x"}, s)
	if res.Success || !strings.Contains(res.Output, "结论凭据不足") {
		t.Fatalf("executeFinish 应执行结论凭据门，实际 success=%v output=%s", res.Success, res.Output)
	}
}

func TestFinishProofGatePassesOnLedgerVerifiedFact(t *testing.T) {
	s := newGateSession()
	s.getLedger().addFact(ledgerFact{Summary: "回显了命令执行结果", Outcome: factOutVerified}, 1, nil)
	if msg := finishProofGate(s, map[string]any{"risk_confirmed": true}); msg != "" {
		t.Fatalf("台账里有已验证事实时应放行，实际：%s", msg)
	}
}

// ---------- 结构化结论 ----------

func TestNormalizeVerdict(t *testing.T) {
	v, p := normalizeVerdict(" CONFIRMED ", "Live")
	if v != verdictConfirmed || p != poeLive {
		t.Fatalf("应归一大小写，实际 %s/%s", v, p)
	}
	v, p = normalizeVerdict("probably", "strong")
	if v != "" || p != "" {
		t.Fatalf("非法值应归空，实际 %s/%s", v, p)
	}
}

func TestFinishResultCarriesStructuredVerdict(t *testing.T) {
	s := newGateSession()
	res := s.finishResultFromArgs(finishToolArgs{
		Conclusion: "c", RiskConfirmed: true, Report: "## 漏洞描述\nx",
		Verdict: "confirmed", Poe: "live", MeasuredImpact: " 37/100 可越权读 ",
		Counterevidence: "仅测了一个角色", NegativeControl: "id=1 自己的账号返回 200",
	}, conf.AiTaskDone)
	if res.Verdict != verdictConfirmed || res.Poe != poeLive || res.MeasuredImpact != "37/100 可越权读" {
		t.Fatalf("结果应带结构化字段，实际 %+v", res)
	}
	for _, want := range []string{"## 结论口径", "已证实", "目标实测", "37/100 可越权读", "仅测了一个角色", "否定对照"} {
		if !strings.Contains(res.ReportMarkdown, want) {
			t.Errorf("报告应包含 %q", want)
		}
	}
}

func TestFinishResultFlagsVerdictContradiction(t *testing.T) {
	s := newGateSession()
	res := s.finishResultFromArgs(finishToolArgs{
		RiskConfirmed: false, Verdict: "confirmed", Poe: "live",
	}, conf.AiTaskDone)
	if !strings.Contains(res.ReportMarkdown, "口径不一致") {
		t.Fatal("verdict 与 risk_confirmed 矛盾应在报告里点名")
	}
	s2 := newGateSession()
	// presumed + risk_confirmed=false：口径一致，不应点名
	res = s2.finishResultFromArgs(finishToolArgs{RiskConfirmed: false, Verdict: "presumed", Poe: "none"}, conf.AiTaskDone)
	if strings.Contains(res.ReportMarkdown, "口径不一致") || strings.Contains(res.ReportMarkdown, "口径矛盾") {
		t.Fatalf("口径一致的结论不应被点名：%s", res.ReportMarkdown)
	}
	// 结论已证实但证据强度为无 → 单独点名
	s3 := newGateSession()
	res = s3.finishResultFromArgs(finishToolArgs{RiskConfirmed: true, Verdict: "confirmed", Poe: "none"}, conf.AiTaskDone)
	if !strings.Contains(res.ReportMarkdown, "口径矛盾") {
		t.Fatal("结论已证实但证据为无应被点名")
	}
}

func TestLegacyFinishWithoutVerdictIsUnchanged(t *testing.T) {
	s := newGateSession()
	res := s.finishResultFromArgs(finishToolArgs{Conclusion: "c", RiskConfirmed: false, Report: "## 漏洞描述\nx"}, conf.AiTaskDone)
	if res.Verdict != "" || strings.Contains(res.ReportMarkdown, "结论口径") {
		t.Fatal("不填结构化字段时报告与结果不应多出任何内容（向后兼容）")
	}
}

// ---------- 会话内发现指纹 / 未实测标记 ----------

func TestFindingFingerprintThreeAxis(t *testing.T) {
	a := findingFingerprint("SQL注入-联合注入", "http://a.com/x.php?id=1")
	b := findingFingerprint("sql注入-联合注入", "https://A.com/x.php?id=2")
	if a == "" || a != b {
		t.Fatalf("名称大小写、scheme、query 不同应判同一发现：%s vs %s", a, b)
	}
	if findingFingerprint("SQL注入-联合注入", "http://a.com/y.php") == a {
		t.Fatal("路径不同应判不同发现")
	}
	if findingFingerprint("", "http://a.com/x.php") != "" || findingFingerprint("x", "") != "" {
		t.Fatal("任一轴为空不应产生指纹（宁可不判重也不制造假碰撞）")
	}
}

func TestReportVulnRejectsDuplicateFinding(t *testing.T) {
	s := newGateSession()
	s.recordReportedVuln(conf.AiFindingReport{Name: "SQL注入-联合注入", URL: "http://a.com/x.php?id=1"})
	// 同一发现换个大小写与 query 再报 → 命中指纹 → 在走到控制器 RPC 之前被拦下
	res := executeReportVuln(nil, map[string]any{
		"name": "sql注入-联合注入", "url": "https://a.com/x.php?id=2", "rank": "high", "request": "GET /x.php HTTP/1.1\r\n\r\n",
	}, s)
	if res.Success || !strings.Contains(res.Output, "已上报过同一条发现") {
		t.Fatalf("重复上报应被拦下，实际 success=%v output=%s", res.Success, res.Output)
	}
}

func TestReportVulnNotTestedRequiresReason(t *testing.T) {
	s := newGateSession()
	res := executeReportVuln(nil, map[string]any{
		"name": "存储型XSS", "url": "http://a.com/cmt", "rank": "high",
		"request": "POST /cmt HTTP/1.1\r\n\r\ncontent=<script>alert(1)</script>", "not_tested": true,
	}, s)
	if res.Success || !strings.Contains(res.Output, "blocked_reason") {
		t.Fatalf("not_tested=true 缺原因应被拒绝，实际 success=%v output=%s", res.Success, res.Output)
	}
}
