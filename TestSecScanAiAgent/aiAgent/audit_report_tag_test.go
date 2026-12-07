package aiAgent

// audit_report_tag_test.go —— 审计发现上报的「报文门槛 / 标签 / 实测口径」（2026-09-16）
//
// 口径演进（本文件守住**当前**口径，历史背景保留在注释里）：
//
//	①2026-09-16 早先版本：从未实测的发现也会打「禁止AI测试项」并**合成一份"建议验证请求"**
//	  （明写"未发送"）塞进 Request —— 用户实测反馈：扫描结果树里的这类条目
//	  "连请求包都没有 / 有包也无法判断是否误报"，完全没有价值。
//	②当前版本（本文件守住）：**上报扫描结果必须有真实发送并抓取到的请求报文**。
//	  无报文的发现一律不上报，只留在「代码审计结果」面板（可先跑 AI 验证构建 POC 再推送）。
//
// 守住的三条不变量：
//   - `auditFindingHasPacket` 判定口径：PocAttempted==1 且 PocRequest 非空（响应可空）；
//   - `pickUnreportedFindings` 必须过滤掉无报文的发现（自动补报不产生无报文条目）；
//   - `buildAuditFindingReport` **不再合成**任何"未发送"的占位请求，只带真实报文。

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// testReportSession 构造带目标种子 URL 的会话（报告基址来自它）
func testReportSession() *Session {
	return &Session{Task: conf.AiPentestTask{
		SessionId: "s-tag", TaskIde: "t-tag",
		SeedUrls: []string{"http://10.10.10.192:811/"},
	}}
}

// cmdInjectFinding 复刻真机那条命令注入发现（ping.php:7 / $_GET['host']）
func cmdInjectFinding() conf.AiAuditFinding {
	return conf.AiAuditFinding{
		RuleIde: "audit-rule-php-cmd", RuleName: "PHP 命令注入：shell_exec（直接调用）",
		File: "ping.php", Line: 7, RiskLevel: 4, Status: conf.AiAuditFindingConfirmed,
		MatchText: "shell_exec($cmd)", Snippet: "$cmd = $_GET['host']; shell_exec($cmd);",
		AiNote: "用户输入 $_GET['host'] 直接拼接到 shell_exec，无净化。",
	}
}

// ── 报文门槛：有报文才算"可复现的漏洞" ──────────────────────────────────────

// TestAuditFindingHasPacket 报文门槛判定：必须 PocAttempted==1 且 PocRequest 非空。
func TestAuditFindingHasPacket(t *testing.T) {
	// 从未尝试 POC → 无报文
	if auditFindingHasPacket(cmdInjectFinding()) {
		t.Error("PocAttempted=0 不应判定为有报文")
	}
	// 尝试过但请求为空（异常落库形态）→ 无报文
	f := cmdInjectFinding()
	f.PocAttempted = 1
	if auditFindingHasPacket(f) {
		t.Error("PocAttempted=1 但 PocRequest 为空不应判定为有报文")
	}
	// 有请求报文（响应可空）→ 有报文
	f.PocRequest = "GET /ping.php?host=x HTTP/1.1"
	if !auditFindingHasPacket(f) {
		t.Error("有 PocRequest 应判定为有报文")
	}
	// 空白字符不算内容
	f.PocRequest = "   \n\t "
	if auditFindingHasPacket(f) {
		t.Error("纯空白 PocRequest 不应判定为有报文")
	}
}

// TestPickUnreportedFindingsRequiresPacket 自动补报候选必须带真实报文。
func TestPickUnreportedFindingsRequiresPacket(t *testing.T) {
	noPacket := cmdInjectFinding() // PocAttempted=0
	withPacket := cmdInjectFinding()
	withPacket.RuleName, withPacket.RuleIde = "有报文的发现", "rule-with-packet"
	withPacket.PocAttempted = 1
	withPacket.PocRequest = "GET /ping.php?host=x HTTP/1.1"

	got := pickUnreportedFindings(
		[]conf.AiAuditFinding{noPacket, withPacket},
		map[string]bool{}, nil,
	)
	if len(got) != 1 {
		t.Fatalf("应只保留带报文的发现，实际 %d 条", len(got))
	}
	if got[0].RuleName != "有报文的发现" {
		t.Errorf("保留的应是有报文的发现，实际 %q", got[0].RuleName)
	}
}

// TestReportAuditFindingNowRejectsWithoutPacket 无报文的发现直接拒绝上报（不发网络请求）。
func TestReportAuditFindingNowRejectsWithoutPacket(t *testing.T) {
	ok, info := reportAuditFindingNow(testReportSession(), cmdInjectFinding(), "x")
	if ok {
		t.Error("无报文的发现不应上报成功")
	}
	if !strings.Contains(info, "无真实 POC 请求报文") {
		t.Errorf("拒绝原因应说明缺少报文，实际 %q", info)
	}
}

// ── 上报组装：只带真实报文，不再合成占位请求 ────────────────────────────────

// TestCommandInjectionNotTaggedWhenPocVerified 已 POC 实测成功的命令注入**不得**打禁测标签。
// 这正是用户问"命令执行可以测，为什么标成禁止测试"的直接答案。
func TestCommandInjectionNotTaggedWhenPocVerified(t *testing.T) {
	f := cmdInjectFinding()
	f.PocAttempted, f.PocVerified = 1, 1
	f.PocMethod, f.PocUrl, f.PocStatusCode = "GET", "http://10.10.10.192:811/ping.php?host=127.0.0.1%26whoami", 200
	f.PocRequest = "GET /ping.php?host=127.0.0.1%26whoami HTTP/1.1\nHost: 10.10.10.192:811\n"
	f.PocResponse = "HTTP 200\n\nuid=33(www-data)"

	rep := buildAuditFindingReport(testReportSession(), f, "会话收尾自动补报")
	if rep.NotTested {
		t.Error("已 POC 实测成功不应打「禁止AI测试项」（命令执行是可测的）")
	}
	if rep.BlockedReason != "" {
		t.Errorf("不打标签时不应带未实测原因，实际 %q", rep.BlockedReason)
	}
	if !strings.Contains(rep.Request, "whoami") || !strings.Contains(rep.Response, "uid=33") {
		t.Error("已验证条目应附真实请求与响应报文")
	}
	if !strings.Contains(rep.Evidence, "[实测]") || !strings.Contains(rep.Evidence, "验证成功") {
		t.Errorf("证据应标明已实测且验证成功，实际 %q", rep.Evidence)
	}
}

// TestTestedButNotVerifiedKeepsEvidence POC 尝试过但未成功 → 也不该说"未做实测"（确实发过请求）。
func TestTestedButNotVerifiedKeepsEvidence(t *testing.T) {
	f := cmdInjectFinding()
	f.PocAttempted, f.PocVerified = 1, 0
	f.PocRequest = "GET /ping.php?host=x HTTP/1.1"
	f.PocResponse = "HTTP 200"
	f.PocError = "POC 已发送但未验证成功（已尝试 1 轮，LLM 调用额度用尽）"

	rep := buildAuditFindingReport(testReportSession(), f, "收尾补报")
	if rep.NotTested {
		t.Error("尝试过 POC（PocAttempted=1）不应打「禁止AI测试项」——它确实实测过")
	}
	if !strings.Contains(rep.Evidence, "但未验证成功") || !strings.Contains(rep.Evidence, "额度用尽") {
		t.Errorf("证据应说明实测未成功及原因，实际 %q", rep.Evidence)
	}
	if rep.Request == "" || rep.Response == "" {
		t.Error("应附上已发送的真实报文")
	}
}

// TestReportCarriesRealPacketOnly 上报结构只携带真实报文，不产生任何"建议/未发送"占位内容。
//
// 这是本次口径变更的核心守卫：旧实现会在未实测时调用 buildSuggestedAuditRequest 合成
// 一份 `# 建议验证请求（**未发送**…）` 文本塞进 Request，导致扫描结果里出现无法复现的条目。
func TestReportCarriesRealPacketOnly(t *testing.T) {
	f := cmdInjectFinding()
	f.PocAttempted = 1
	f.PocRequest = "GET /ping.php?host=127.0.0.1 HTTP/1.1\nHost: 10.10.10.192:811\n"
	f.PocResponse = "HTTP/1.1 200 OK\n\n"

	rep := buildAuditFindingReport(testReportSession(), f, "x")
	// 必须等于真实报文本身（仅去除首尾空白，不做任何包装/合成）
	if rep.Request != strings.TrimSpace(f.PocRequest) {
		t.Errorf("Request 应原样等于真实 PocRequest，实际 %q", rep.Request)
	}
	if rep.Response != strings.TrimSpace(f.PocResponse) {
		t.Errorf("Response 应原样等于真实 PocResponse，实际 %q", rep.Response)
	}
	// 不得出现旧合成的占位标记
	for _, banned := range []string{"建议验证请求", "未发送", "<参数名>", "<测试值>", "<目标主机>"} {
		if strings.Contains(rep.Request, banned) {
			t.Errorf("Request 不得再包含占位内容 %q，实际：\n%s", banned, rep.Request)
		}
	}
	// 描述里也不应再出现"已附建议验证请求"的说明
	if strings.Contains(rep.Description, "建议验证请求") {
		t.Errorf("描述不应再提建议验证请求，实际 %q", rep.Description)
	}
	// 真实 POC 目标优先于源码级伪 URL（便于人工复现）
	if !strings.HasPrefix(rep.URL, "http://10.10.10.192") {
		t.Errorf("有 PocUrl 时应优先用真实目标，实际 %q", rep.URL)
	}
}

// TestReportFallsBackToPseudoURLWhenNoPocUrl 无 POC URL 时才回退到源码级伪 URL 或种子 URL。
func TestReportFallsBackToPseudoURLWhenNoPocUrl(t *testing.T) {
	f := cmdInjectFinding()
	f.PocAttempted = 1
	f.PocRequest = "GET /ping.php HTTP/1.1"

	// 会话有种子 URL → 用种子 URL
	rep := buildAuditFindingReport(testReportSession(), f, "x")
	if rep.URL != "http://10.10.10.192:811/" {
		t.Errorf("无 PocUrl 时应回退到任务种子 URL，实际 %q", rep.URL)
	}
	// 会话无种子 URL → 回退源码级伪 URL
	s := &Session{Task: conf.AiPentestTask{SessionId: "s", TaskIde: "t"}}
	rep2 := buildAuditFindingReport(s, f, "x")
	if !strings.HasPrefix(rep2.URL, "代码审计://ping.php:7") {
		t.Errorf("无任何目标时应回退源码级伪 URL，实际 %q", rep2.URL)
	}
}

// TestNoSuggestedRequestBuilder 源码级守卫：合成建议请求的函数已彻底移除。
// 若将来有人把它加回来，本测试会失败（避免无报文条目再次流入扫描结果）。
func TestNoSuggestedRequestBuilder(t *testing.T) {
	raw, err := os.ReadFile("reconcile.go")
	if err != nil {
		t.Skipf("源码不可读，跳过：%v", err)
	}
	src := string(raw)
	if strings.Contains(src, "func buildSuggestedAuditRequest(") {
		t.Error("buildSuggestedAuditRequest 已废弃（合成未发送的占位报文），不得再加回来")
	}
	if strings.Contains(src, "func auditFindingInputParam(") {
		t.Error("auditFindingInputParam 仅供已废弃的建议请求使用，不得再加回来")
	}
}

// ── AI验证详情：会话绑定由控制器补齐（跨模块源码守卫） ────────────────────

// TestAiFindingBindsVerifySession 控制器在 AiReportFinding 入库时必须绑定 AiVerifySessionId，
// 否则「AI验证详情」对这些条目恒为空。
func TestAiFindingBindsVerifySession(t *testing.T) {
	p := "../../TestSecController/dispatch/AiFinding.go"
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("控制器源码不可读（跨模块），跳过：%v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "detail.AiVerifySessionId = rec.SessionId") {
		t.Error("AiReportFinding 应把产出该发现的会话绑定到 AiVerifySessionId（AI验证详情数据来源）")
	}
	// 必须**不**写 AiVerifyTag：它是 ai-confirmed/ai-false/ai-failed 短代码，
	// 由 applyAiVerifyTagToVuln 权威回写；塞来源标签会被 GUI 当文案直接显示。
	if strings.Contains(src, "detail.AiVerifyTag = aiFindingSourceTag(") {
		t.Error("不得用来源标签填 AiVerifyTag（该字段是验证结论短代码，GUI 直接当文案显示）")
	}
}
