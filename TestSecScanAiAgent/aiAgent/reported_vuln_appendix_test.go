package aiAgent

// reported_vuln_appendix_test.go —— 任务报告「AI 上报漏洞明细（含可复现报文）」附录（2026-09-16）
//
// 用户实测诉求（原文要点）：
//  ① "任务报告自动生成的还是太简陋了"；
//  ② "我在看 AI 测试的会话过程中出现过上报漏洞 report_vuln，但是任务里面并没有上报漏洞
//     相关的 HTTP 请求和响应数据"；
//  ③ "会话过程里有提示「（POC 验证成功，已附可复现报文）」——既然 POC 验证成功那么一定是有
//     发起 HTTP 请求的，这种也需要把 HTTP 请求和响应**使用代码框的形式**展示到任务报告里面"。
//
// 根因：会话只把 report_vuln 的**漏洞名**记进 `reportedVulnNames`（去重用途），
// 完整负载（含 Request/Response）在 `oobSendRequest` 之后即丢——报告无从引用。
//
// 本文件守住：
//   - 附录必然包含**请求与响应报文**，且以围栏代码块（```http / ```text）呈现；
//   - 无报文的条目如实说明（不伪造、不静默省略）；
//   - TCP/UDP 型发现用 text 围栏（用 http 高亮会误导）；
//   - `recordReportedVuln` 的同名覆盖与条数上限行为；
//   - 报告两条路径（done/failed）都追加该附录（源码级守卫）。

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func httpReport() conf.AiFindingReport {
	return conf.AiFindingReport{
		Name:      "SQL注入-联合注入",
		URL:       "http://10.10.10.192:811/ping.php?host=1",
		Method:    "GET",
		Rank:      "high",
		Protocol:  "http",
		Request:   "GET /ping.php?host=1%27%20UNION%20SELECT%20version()-- HTTP/1.1\r\nHost: 10.10.10.192:811\r\n\r\n",
		Response:  "HTTP/1.1 200 OK\r\n\r\n<div>5.7.26-MariaDB</div>",
		Evidence:  "payload 回显数据库版本",
		Parameter: "host",
	}
}

// ── ① 核心：报文必须以代码框出现 ────────────────────────────────────────────

func TestReportedVulnsAppendixCarriesPacketCodeBlocks(t *testing.T) {
	got := buildReportedVulnsAppendix([]conf.AiFindingReport{httpReport()})

	// 标题与统计
	if !strings.Contains(got, "AI 上报漏洞明细") {
		t.Error("附录应有标题")
	}
	if !strings.Contains(got, "本会话经 `report_vuln` 上报 **1** 条漏洞") {
		t.Errorf("附录应给出上报条数，实际：\n%s", got)
	}
	// 请求/响应报文都必须以 ```http 围栏出现（用户明确要求"用代码框的形式展示"）
	if !strings.Contains(got, "**请求报文**") || !strings.Contains(got, "**响应报文**") {
		t.Error("应分别给出请求报文与响应报文小节")
	}
	if !strings.Contains(got, "```http") {
		t.Errorf("报文应使用 ```http 围栏代码块，实际：\n%s", got)
	}
	// 报文原文必须完整出现在代码块内（不经 LLM 转述、不改写）
	if !strings.Contains(got, "UNION%20SELECT%20version()") {
		t.Error("请求报文原文应原样出现（这是可复现证据）")
	}
	if !strings.Contains(got, "5.7.26-MariaDB") {
		t.Error("响应报文原文应原样出现")
	}
	// 元信息
	for _, want := range []string{"高危（high）", "`GET http://10.10.10.192:811/ping.php?host=1`", "参数", "host", "证据"} {
		if !strings.Contains(got, want) {
			t.Errorf("附录应含 %q，实际：\n%s", want, got)
		}
	}
}

func TestReportedVulnsAppendixRawProtocolUsesTextFence(t *testing.T) {
	redis := conf.AiFindingReport{
		Name: "Redis 未授权访问", URL: "tcp://10.0.0.1:6379", Rank: "critical",
		Protocol: "tcp",
		Request:  "# 协议: TCP\n# 载荷(hex): 2a310d0a24340d0a50494e470d0a\n",
		Response: "# 响应(文本): +PONG\n",
	}
	got := buildReportedVulnsAppendix([]conf.AiFindingReport{redis})

	// TCP/UDP 用 text 围栏（用 http 高亮会误导读者以为那是 HTTP 报文）
	if !strings.Contains(got, "```text") {
		t.Errorf("tcp 报文应使用 text 围栏，实际：\n%s", got)
	}
	if strings.Contains(got, "```http") {
		t.Errorf("tcp 报文不应使用 http 围栏，实际：\n%s", got)
	}
	if !strings.Contains(got, "（TCP 协议）") {
		t.Errorf("目标行应标注协议，实际：\n%s", got)
	}
	if !strings.Contains(got, "2a310d0a24340d0a50494e470d0a") {
		t.Error("hex 载荷原文应出现")
	}
}

// ── ② 无报文时如实说明（不伪造、不静默）────────────────────────────────────

func TestReportedVulnsAppendixNoPacketDisclosed(t *testing.T) {
	noPkt := conf.AiFindingReport{Name: "未附报文的发现", URL: "http://t/x", Rank: "medium"}
	got := buildReportedVulnsAppendix([]conf.AiFindingReport{noPkt})
	if !strings.Contains(got, "未附请求报文") {
		t.Errorf("无请求报文时应如实说明，实际：\n%s", got)
	}
	if !strings.Contains(got, "未附响应报文") {
		t.Errorf("无响应报文时应如实说明，实际：\n%s", got)
	}
	// 不能出现空代码块（```http 后面直接跟 ``` ）
	if strings.Contains(got, "```http\n\n```") {
		t.Error("不应产生空代码块")
	}
}

func TestReportedVulnsAppendixEmpty(t *testing.T) {
	if got := buildReportedVulnsAppendix(nil); got != "" {
		t.Error("无上报记录时不应产生空章节")
	}
	if got := buildReportedVulnsAppendix([]conf.AiFindingReport{}); got != "" {
		t.Error("空切片同样不应产生章节")
	}
}

// ── ③ 条数上限与截断 ───────────────────────────────────────────────────────

func TestReportedVulnsAppendixCap(t *testing.T) {
	list := make([]conf.AiFindingReport, 0, reportedVulnAppendixMax+5)
	for i := 0; i < reportedVulnAppendixMax+5; i++ {
		list = append(list, conf.AiFindingReport{
			Name: "漏洞" + string(rune('A'+i%26)), URL: "http://t/x", Rank: "low",
			Request: "GET / HTTP/1.1",
		})
	}
	got := buildReportedVulnsAppendix(list)
	if !strings.Contains(got, "另有 5 条上报漏洞未展开") {
		t.Errorf("超出上限应显式计数说明（不静默丢失），实际含：%s",
			got[len(got)-120:])
	}
}

func TestReportedVulnsAppendixTruncatesLongPacket(t *testing.T) {
	long := conf.AiFindingReport{
		Name: "超长响应", URL: "http://t/x", Rank: "low",
		Request:  "GET / HTTP/1.1",
		Response: strings.Repeat("A", reportedVulnRespBytes+5000),
	}
	got := buildReportedVulnsAppendix([]conf.AiFindingReport{long})
	if len(got) > reportedVulnRespBytes+3000 {
		t.Errorf("超长响应应被截断（否则报告无法阅读），实际长度 %d", len(got))
	}
	if !strings.Contains(got, "…") {
		t.Error("截断处应显式标注省略号")
	}
}

// ── ④ 会话级记录：同名覆盖 + 上限 ──────────────────────────────────────────

func TestRecordReportedVulnOverwritesSameName(t *testing.T) {
	s := &Session{}
	s.recordReportedVuln(conf.AiFindingReport{Name: "XSS", Request: "旧请求"})
	s.recordReportedVuln(conf.AiFindingReport{Name: " xss ", Request: "新请求"}) // 大小写/空白不敏感
	snapshot := s.reportedVulnsSnapshot()
	if len(snapshot) != 1 {
		t.Fatalf("同名上报应只保留一条（后者的报文更完整），实际 %d 条", len(snapshot))
	}
	if snapshot[0].Request != "新请求" {
		t.Errorf("应保留最新一次的报文，实际 %q", snapshot[0].Request)
	}
}

func TestRecordReportedVulnCap(t *testing.T) {
	s := &Session{}
	for i := 0; i < reportedVulnRecordMax+10; i++ {
		s.recordReportedVuln(conf.AiFindingReport{Name: "vuln-" + string(rune('a'+i%26)) + string(rune('0'+i/26)), Request: "R"})
	}
	if n := len(s.reportedVulnsSnapshot()); n > reportedVulnRecordMax {
		t.Errorf("记录数不应超过上限 %d，实际 %d", reportedVulnRecordMax, n)
	}
	// 空名不记录（无法在报告里标识）
	s2 := &Session{}
	s2.recordReportedVuln(conf.AiFindingReport{Name: "   "})
	if n := len(s2.reportedVulnsSnapshot()); n != 0 {
		t.Errorf("空名不应记录，实际 %d", n)
	}
}

// ── ⑤ 报告两条路径都追加该附录（源码级守卫）────────────────────────────────

// TestReportPathsAppendReportedVulns 守住 done 与 failed 两条报告路径都追加附录。
// 只改一条路径的表现是"失败会话的报告里看不到报文"（很难发现，因为失败会话本就少看）。
func TestReportPathsAppendReportedVulns(t *testing.T) {
	raw, err := os.ReadFile("Session.go")
	if err != nil {
		t.Skipf("源码不可读，跳过：%v", err)
	}
	src := string(raw)
	if n := strings.Count(src, "buildReportedVulnsAppendix(s.reportedVulnsSnapshot())"); n < 2 {
		t.Errorf("done 与 failed 两条报告路径都应追加上报漏洞附录，实际出现 %d 次", n)
	}
}

// TestRecordedAtBothReportPoints 两处上报点（工具 + 收尾对账）都要记录负载。
func TestRecordedAtBothReportPoints(t *testing.T) {
	for _, f := range []string{"tool_finding.go", "reconcile.go"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Skipf("%s 不可读，跳过：%v", f, err)
		}
		if !strings.Contains(string(raw), "recordReportedVuln(") {
			t.Errorf("%s 应在上报成功后调用 recordReportedVuln（否则报告里没有该漏洞的报文）", f)
		}
	}
}
