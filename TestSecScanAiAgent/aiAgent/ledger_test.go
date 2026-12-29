package aiAgent

import (
	"encoding/json"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 推理台账（2026-12-19）单测：覆盖每条写路径门禁
// ============================================================================

// newLedgerTestSession 带观察日志的测试会话
func newLedgerTestSession() *Session {
	return newSession(conf.AiPentestTask{}, conf.AiConfig{}, nil, "")
}

func obsVerifier(outputs ...string) evidenceVerifier {
	log := newObservationLog()
	for _, o := range outputs {
		log.record("http_request", `{"url":"http://a/"}`, o, "http://a/", true, 1)
	}
	return log.verify
}

// ---------- 事实与证据核验 ----------

func TestLedgerFactEvidenceVerified(t *testing.T) {
	l := newReasoningLedger()
	verify := obsVerifier("HTTP/1.1 200 OK\nuid=33(www-data) gid=33(www-data) groups=33(www-data)\n")
	f, _ := l.addFact(ledgerFact{
		Summary: "host 参数回显了命令执行结果", Outcome: factOutVerified,
		Evidence: []string{"uid=33(www-data) gid=33(www-data) groups=33(www-data)"},
	}, 1, verify)
	if !f.Verified || f.Confidence != factConfObserved {
		t.Fatalf("逐字命中的证据应核验通过并保持 observed，实际 verified=%v conf=%s note=%s", f.Verified, f.Confidence, f.Note)
	}
	if f.ID != "f-0001" {
		t.Fatalf("事实 ID 应为 f-0001，实际 %s", f.ID)
	}
}

func TestLedgerFactEvidenceNotFoundDowngrades(t *testing.T) {
	l := newReasoningLedger()
	verify := obsVerifier("HTTP/1.1 200 OK\nhello world\n")
	f, _ := l.addFact(ledgerFact{
		Summary: "拿到了数据库版本", Outcome: factOutVerified, Confidence: factConfObserved,
		Evidence: []string{"MySQL Version 5.7.42-log something"},
	}, 1, verify)
	if f.Verified {
		t.Fatal("工具输出里没有的证据不应通过核验")
	}
	if f.Confidence != factConfInferred || f.Source != factSrcInfer {
		t.Fatalf("核验失败应降级为 inferred/inference，实际 %s/%s", f.Confidence, f.Source)
	}
	if !strings.Contains(f.Note, "找不到") {
		t.Fatalf("回执应说明哪一行找不到，实际：%s", f.Note)
	}
}

func TestLedgerFactEchoIsNotObservation(t *testing.T) {
	// 模型把 payload 写进工具参数，目标并未回显——这段文本只出现在入参里
	log := newObservationLog()
	log.record("http_request", `{"url":"http://a/?q=<script>alert(1)</script>xxxxxxxxxx"}`, "HTTP/1.1 200 OK\nnothing reflected here\n", "http://a/", true, 1)
	l := newReasoningLedger()
	f, _ := l.addFact(ledgerFact{
		Summary: "XSS 已执行", Outcome: factOutVerified,
		Evidence: []string{"<script>alert(1)</script>xxxxxxxxxx"},
	}, 1, log.verify)
	if f.Verified {
		t.Fatal("只出现在工具入参里的文本属于回显，不应算观察")
	}
	if !strings.Contains(f.Note, "回显") {
		t.Fatalf("回执应指出是回显，实际：%s", f.Note)
	}
}

func TestLedgerFactWithoutEvidenceIsInferred(t *testing.T) {
	l := newReasoningLedger()
	f, _ := l.addFact(ledgerFact{Summary: "感觉这里有问题", Outcome: factOutNegative}, 1, nil)
	if f.Verified || f.Confidence != factConfInferred {
		t.Fatalf("无证据的事实必须按推断记录，实际 verified=%v conf=%s", f.Verified, f.Confidence)
	}
}

func TestLedgerEvidenceWhitespaceTolerant(t *testing.T) {
	// 大小写与空白差异不算改写
	verify := obsVerifier("HTTP/1.1 500 Internal Server Error\nYou have an error in your SQL syntax;\n")
	l := newReasoningLedger()
	f, _ := l.addFact(ledgerFact{Summary: "s", Evidence: []string{"you have an error   in your SQL syntax;"}}, 1, verify)
	if !f.Verified {
		t.Fatalf("大小写/空白差异应容忍，实际 note=%s", f.Note)
	}
}

// ---------- 假设生命周期 ----------

func TestLedgerHypothesisLifecycle(t *testing.T) {
	l := newReasoningLedger()
	id, _, ok := l.upsertHypothesis(ledgerHypothesis{Statement: "参数 host 可注入命令", Direction: "http://Target.com/ping.php"}, 1)
	if !ok || id != "h-0001" {
		t.Fatalf("新建假设失败：%s %v", id, ok)
	}
	if h, _ := l.hypByID(id); h.Direction != "target.com/ping.php" {
		t.Fatalf("direction 应归一化（去 scheme、小写），实际 %s", h.Direction)
	}
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed}, 2); ok {
		t.Fatal("关闭假设必须给 close_reason")
	}
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed, CloseReason: hypCloseRefuted}, 2); !ok {
		t.Fatal("带原因的关闭应成功")
	}
	// 重开契约：缺 reopen_reason
	if _, msg, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypOpen, NewEvidence: "发现 waf 只拦了一半"}, 3); ok {
		t.Fatal("重开已关闭假设必须同时给 new_evidence 与 reopen_reason")
	} else if !strings.Contains(msg, "reopen_reason") {
		t.Fatalf("拒绝文案应点名缺的字段，实际：%s", msg)
	}
	// 重开成功
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypOpen, NewEvidence: "换编码后绕过", ReopenReason: "之前的结论基于未编码 payload"}, 3); !ok {
		t.Fatal("字段齐全的重开应成功")
	}
	if h, _ := l.hypByID(id); h.Status != hypOpen || h.CloseReason != "" {
		t.Fatalf("重开后应为 open 且清空关闭原因，实际 %+v", h)
	}
}

func TestLedgerClosedDirectionBlocksSilentVariant(t *testing.T) {
	l := newReasoningLedger()
	id, _, _ := l.upsertHypothesis(ledgerHypothesis{Statement: "a", Direction: "a.com/user/12"}, 1)
	l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed, CloseReason: hypCloseRefuted}, 2)
	// 数字折叠后同方向的"新"假设（/user/99）不得静默新建
	_, msg, ok := l.upsertHypothesis(ledgerHypothesis{Statement: "b", Direction: "a.com/user/99"}, 3)
	if ok {
		t.Fatal("已关闭假设的同方向变体必须被拦截")
	}
	if !strings.Contains(msg, id) || !strings.Contains(msg, "new_evidence") {
		t.Fatalf("拒绝文案应指向已关闭的假设并说明如何重开，实际：%s", msg)
	}
	// 不同方向不受影响
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{Statement: "c", Direction: "a.com/order/N"}, 3); !ok {
		t.Fatal("不同方向的假设应可新建")
	}
}

// ---------- 穷尽声明门禁 ----------

func TestLedgerExhaustedCloseNeedsArtifact(t *testing.T) {
	l := newReasoningLedger()
	id, _, _ := l.upsertHypothesis(ledgerHypothesis{Statement: "a"}, 1)
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed, CloseReason: hypCloseExhausted}, 2); ok {
		t.Fatal("没有发现清单不得以 exhausted 关闭")
	}
	// 只满足两项 → 仍拒绝
	bad := &discoveryArtifact{Wordlist: "common.txt", EntriesTested: 100, ParamsTested: 3}
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed, CloseReason: hypCloseExhausted, ExhaustArtifact: bad}, 2); ok {
		t.Fatal("五项只满足两项时不允许声称穷尽")
	}
	// 满足三项 → 放行
	good := &discoveryArtifact{Wordlist: "common.txt", EntriesTested: 100, ParamsTested: 3, MethodMatrix: true}
	if _, _, ok := l.upsertHypothesis(ledgerHypothesis{ID: id, Status: hypClosed, CloseReason: hypCloseExhausted, ExhaustArtifact: good}, 2); !ok {
		t.Fatal("五项满足三项应允许关闭")
	}
}

func TestLedgerDiscoveryArtifactMissingChecks(t *testing.T) {
	var nilArt *discoveryArtifact
	if len(nilArt.MissingChecks()) != discoveryCheckCount {
		t.Fatal("nil 清单应缺全部五项")
	}
	// 字典条目不足 50 不算跑过字典
	a := &discoveryArtifact{Wordlist: "x", EntriesTested: 10}
	if miss := a.MissingChecks(); len(miss) != 5 {
		t.Fatalf("条目不足 50 应仍缺 wordlist_run，实际缺 %d 项", len(miss))
	}
}

func TestLedgerExhaustionClaimGatedOnWrite(t *testing.T) {
	s := newLedgerTestSession()
	res := executeLedger(nil, map[string]any{
		"action": "fact", "summary": "该站点路由空间已穷尽，没有更多接口可测", "outcome": "negative",
	}, s)
	if res.Success {
		t.Fatalf("无凭据的穷尽声明应被拒绝，实际：%s", res.Output)
	}
	if !strings.Contains(res.Output, "action=exhausted") {
		t.Fatalf("拒绝文案应告诉模型下一步怎么做，实际：%s", res.Output)
	}
	// 正常描述不受影响
	res = executeLedger(nil, map[string]any{"action": "fact", "summary": "对 id 参数试了 5 个 payload 均被过滤", "outcome": "negative"}, s)
	if !res.Success {
		t.Fatalf("普通否定事实应放行，实际：%s", res.Output)
	}
}

func TestLedgerExhaustedActionRegistersArtifact(t *testing.T) {
	s := newLedgerTestSession()
	l := s.getLedger()
	hid, _, _ := l.upsertHypothesis(ledgerHypothesis{Statement: "a"}, 1)
	res := executeLedger(nil, map[string]any{
		"action": "exhausted", "surface": "a.com/api/N", "hypothesis_id": hid,
		"artifact": map[string]any{"wordlist": "api.txt", "entries_tested": 120.0, "params_tested": 4.0, "static_review": true},
	}, s)
	if !res.Success {
		t.Fatalf("发现清单登记失败：%s", res.Output)
	}
	// 清单已挂到假设上：随后以 exhausted 关闭不必再传 artifact
	res = executeLedger(nil, map[string]any{"action": "hypothesis", "id": hid, "status": "closed", "close_reason": "exhausted"}, s)
	if !res.Success {
		t.Fatalf("登记清单后应可按 exhausted 关闭，实际：%s", res.Output)
	}
}

// ---------- 覆盖 ----------

func TestLedgerCoverageNeedsNegativeFact(t *testing.T) {
	l := newReasoningLedger()
	if _, ok := l.recordCoverage(ledgerCoverage{Surface: "a.com/x", RiskClass: "sqli", Outcome: covNoIssue}, 1); ok {
		t.Fatal("no_issue_found 没有 evidence_ref 必须拒绝")
	}
	if _, ok := l.recordCoverage(ledgerCoverage{Surface: "a.com/x", RiskClass: "sqli", Outcome: covNoIssue, EvidenceRef: "f-0009"}, 1); ok {
		t.Fatal("evidence_ref 指向不存在的事实必须拒绝")
	}
	// blocked 的事实不能支撑"没问题"
	blocked, _ := l.addFact(ledgerFact{Summary: "请求被 WAF 拦截", Outcome: factOutBlocked}, 1, nil)
	if _, ok := l.recordCoverage(ledgerCoverage{Surface: "a.com/x", RiskClass: "sqli", Outcome: covNoIssue, EvidenceRef: blocked.ID}, 1); ok {
		t.Fatal("受阻的事实不能支撑 no_issue_found")
	}
	neg, _ := l.addFact(ledgerFact{Summary: "5 个 payload 均无差异", Outcome: factOutNegative}, 1, nil)
	if msg, ok := l.recordCoverage(ledgerCoverage{Surface: "a.com/x", RiskClass: "sqli", Outcome: covNoIssue, EvidenceRef: neg.ID}, 1); !ok {
		t.Fatalf("引用否定事实应成功：%s", msg)
	}
	// 同格覆盖更新而非重复
	l.recordCoverage(ledgerCoverage{Surface: "a.com/x", RiskClass: "sqli", Outcome: covReported, EvidenceRef: neg.ID}, 2)
	if n := len(l.coverageList()); n != 1 {
		t.Fatalf("同 surface×risk_class 应只有一格，实际 %d", n)
	}
}

// ---------- 工具接入 ----------

func TestLedgerToolRegisteredAndKeptInWhitelist(t *testing.T) {
	if getToolByName(buildToolRegistry(), "ledger") == nil {
		t.Fatal("ledger 工具应注册到工具表")
	}
	// 技能白名单不含它时也必须保留（否则任何启用技能的任务都看不到）
	kept := filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"})
	if getToolByName(kept, "ledger") == nil {
		t.Fatal("ledger 应像 report_vuln 一样被白名单强制保留")
	}
	// 技能白名单包含 ledger 的会话，工具表里应可见
	s := newSession(conf.AiPentestTask{SkillToolNames: []string{"ledger"}}, conf.AiConfig{}, nil, "")
	if getToolByName(s.Tools, "ledger") == nil {
		t.Fatal("白名单点名 ledger 时应可见")
	}
}

func TestLedgerFactViaToolRecordsStepAndScope(t *testing.T) {
	s := newLedgerTestSession()
	s.getObservations().record("http_request", "{}", "HTTP/1.1 403 Forbidden\naccess denied to this resource\n", "http://a/admin", false, 1)
	s.setCurrentStep(4)
	res := executeLedger(nil, map[string]any{
		"action": "fact", "summary": "匿名访问 /admin 返回 403", "outcome": "negative",
		"evidence": "access denied to this resource",
		"scope": map[string]any{"host": "a.com", "path": "/admin", "method": "get", "status_code": 403.0,
			"untested": []any{"role=admin", "method=POST"}},
	}, s)
	if !res.Success {
		t.Fatalf("fact 登记失败：%s", res.Output)
	}
	snap := s.getLedger().snapshot()
	if len(snap.Facts) != 1 {
		t.Fatalf("应有 1 条事实，实际 %d", len(snap.Facts))
	}
	f := snap.Facts[0]
	if f.Step != 4 || !f.Verified {
		t.Fatalf("应记录当前轮次并核验通过，实际 step=%d verified=%v", f.Step, f.Verified)
	}
	if f.Scope == nil || f.Scope.Method != "GET" || len(f.Scope.Untested) != 2 {
		t.Fatalf("scope 应解析并归一化，实际 %+v", f.Scope)
	}
	if snap.BlindSpots != 1 {
		t.Fatalf("带 untested 的否定事实应计入盲区，实际 %d", snap.BlindSpots)
	}
}

func TestStepsJSONExportsLedger(t *testing.T) {
	s := newLedgerTestSession()
	// 台账为空：不带该键（兼容旧解析方）
	var empty map[string]any
	_ = json.Unmarshal([]byte(s.StepsJSON()), &empty)
	if _, has := empty["ledger"]; has {
		t.Fatal("台账为空时不应导出 ledger 键")
	}
	s.getLedger().upsertHypothesis(ledgerHypothesis{Statement: "a"}, 1)
	var exported stepTraceExport
	if err := json.Unmarshal([]byte(s.StepsJSON()), &exported); err != nil {
		t.Fatalf("StepsJson 应为合法 JSON: %v", err)
	}
	if exported.Ledger == nil || len(exported.Ledger.Hypotheses) != 1 {
		t.Fatalf("台账应随 StepsJson 导出，实际 %+v", exported.Ledger)
	}
}

// ---------- 态势面板 ----------

func TestLedgerBriefEmptyWhenNothingTracked(t *testing.T) {
	s := newLedgerTestSession()
	if b := s.renderLedgerBrief(5); b != "" {
		t.Fatalf("空台账不应产生面板，实际：%s", b)
	}
}

func TestLedgerBriefShowsOpenHypothesisAndBlindSpot(t *testing.T) {
	s := newLedgerTestSession()
	l := s.getLedger()
	hid, _, _ := l.upsertHypothesis(ledgerHypothesis{Statement: "host 参数命令注入"}, 1)
	l.addFact(ledgerFact{Summary: "匿名 GET 403", Outcome: factOutNegative, HypothesisID: hid,
		Scope: &factScope{Untested: []string{"role=admin"}}}, 2, nil)
	b := s.renderLedgerBrief(8)
	for _, want := range []string{"h-0001", "host 参数命令注入", "role=admin", "未关闭"} {
		if !strings.Contains(b, want) {
			t.Fatalf("面板应包含 %q，实际：\n%s", want, b)
		}
	}
}

func TestLedgerBriefInjectionSchedule(t *testing.T) {
	s := newLedgerTestSession()
	l := s.getLedger()
	// 一条开放假设 → 台账非空，到点即注入
	l.upsertHypothesis(ledgerHypothesis{Statement: "a"}, 1)
	cases := []struct {
		step, max int
		force     bool
		want      bool
	}{
		{1, 25, false, false}, // 第 1 轮不注入
		{3, 25, false, false}, // 未到周期、不在收尾区
		{3, 25, true, true},   // 裁剪后强制注入
		{8, 25, false, true},  // 每 8 轮
		{23, 25, false, true}, // 收尾区（maxSteps-2）
	}
	for _, c := range cases {
		if got := s.ledgerBriefForStep(c.step, c.max, c.force) != ""; got != c.want {
			t.Fatalf("step=%d max=%d force=%v：期望注入=%v，实际=%v", c.step, c.max, c.force, c.want, got)
		}
	}
}

func TestLedgerBriefListsUncoveredSurfaces(t *testing.T) {
	s := newLedgerTestSession()
	s.addStep(map[string]any{"step": "action", "tool": "http_request", "url": "http://a.com/login?x=1"})
	s.addStep(map[string]any{"step": "action", "tool": "http_request", "url": "http://a.com/users"})
	s.getLedger().recordCoverage(ledgerCoverage{Surface: "a.com/users", RiskClass: "idor", Outcome: covReported}, 1)
	got := s.ledgerUncoveredSurfaces(s.getLedger().snapshot().Coverage)
	if len(got) != 1 || got[0] != "a.com/login" {
		t.Fatalf("应只列出未登记覆盖的端点 a.com/login，实际 %v", got)
	}
}

// ---------- 归一化 ----------

func TestNormalizeDirection(t *testing.T) {
	cases := map[string]string{
		"HTTPS://Api.Example.com/User/12/?x=1": "api.example.com/user/N",
		"http://a.com/":                        "a.com",
		"":                                     "",
		"a.com/orders/2024/items":              "a.com/orders/N/items",
	}
	for in, want := range cases {
		if got := normalizeDirection(in); got != want {
			t.Errorf("normalizeDirection(%q)=%q，期望 %q", in, got, want)
		}
	}
}
