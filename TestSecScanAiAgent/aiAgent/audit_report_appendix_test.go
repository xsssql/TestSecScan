package aiAgent

// audit_report_appendix_test.go —— 任务报告「代码审计发现明细」附录（2026-09-15 新增）
//
// 用户实测：任务报告"跟没有一样、非常简陋"——扫描结果里已有一批审计出来的漏洞（带请求/响应报文），
// 报告里却**看不到明细、完全没有报文**。
//
// 真机查因（会话 ais-f4221990 的 result.json，177 条发现就在结果结构里）：
// 失败报告走 LLM 生成，而喂给 LLM 的提示词把审计发现压成 `[状态] 规则名 文件:行` 一行、
// **待验证项还被 continue 跳过**，`AiNote`/`FixAdvice`/`Poc*`（请求与响应报文）一个都没进去；
// `HttpExchanges` 结构本身也没有响应体字段 → 报告只可能给出统计数字。
//
// 修复取向：**不靠 LLM 转述明细，改为确定性附录**（结构化数据 + 精确报文不该经 LLM 复述，
// 既可能丢条目也会夸大提示词）。本文件守住附录的：分档正确、报文必含、上限生效、
// 两条报告路径都追加。

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// mkFinding 构造一条审计发现
func mkFinding(name, file string, line, risk int, status string) conf.AiAuditFinding {
	return conf.AiAuditFinding{
		RuleIde: "rule-" + name, RuleName: name, CweId: "CWE-79",
		File: file, Line: line, RiskLevel: risk, Status: status,
		MatchText: "echo $_GET['x']", Snippet: "echo $_GET['x'];",
		AiNote: "参数未转义即输出，外部可控。", FixAdvice: "使用 htmlspecialchars 转义。",
	}
}

// TestAppendixEmptyWhenNoFindings 无审计发现时不产生空章节（报告不应多出一个空附录）。
func TestAppendixEmptyWhenNoFindings(t *testing.T) {
	if got := buildAuditFindingsAppendix(nil); got != "" {
		t.Errorf("无发现时应返回空串，实际 %d 字", len(got))
	}
	if got := buildAuditFindingsAppendix([]conf.AiAuditFinding{}); got != "" {
		t.Errorf("空切片时应返回空串，实际 %d 字", len(got))
	}
}

// TestAppendixIncludesVerifiedPackets 已验证发现必须带上位置、判定依据、修复建议与**真实报文**。
// 这是用户的核心诉求（"没有包含审计中发现上报的漏洞的请求和响应的数据包"）。
func TestAppendixIncludesVerifiedPackets(t *testing.T) {
	f := mkFinding("PHP 命令注入：shell_exec", "ping.php", 7, 4, conf.AiAuditFindingConfirmed)
	f.PocVerified = 1
	f.PocAttempted = 1
	f.PocMethod = "GET"
	f.PocUrl = "http://10.0.0.1:811/ping.php?host=127.0.0.1%26whoami"
	f.PocStatusCode = 200
	f.PocRequest = "GET /ping.php?host=127.0.0.1%26whoami HTTP/1.1\nHost: 10.0.0.1:811\n"
	f.PocResponse = "HTTP 200\nServer: Apache/2.4.39 (Win64)\n\nuid=33(www-data)"

	got := buildAuditFindingsAppendix([]conf.AiAuditFinding{f})
	for _, want := range []string{
		"## 附：代码审计发现明细",
		"### 一、已通过 POC 真实验证",
		"`ping.php:7`",                     // 位置
		"参数未转义即输出",                         // 判定依据
		"htmlspecialchars",                 // 修复建议
		"GET http://10.0.0.1:811/ping.php", // 验证请求
		"**请求报文**", "**响应报文**",
		"uid=33(www-data)",      // 响应证据
		"Apache/2.4.39 (Win64)", // 平台线索（也印证了平台适配的必要性）
	} {
		if !strings.Contains(got, want) {
			t.Errorf("附录应包含 %q", want)
		}
	}
}

// TestAppendixTiersByStatus 三档归类：已验证 / 已确认 / 待验证；误报只计数不展开。
func TestAppendixTiersByStatus(t *testing.T) {
	verified := mkFinding("已验证规则", "a.php", 1, 4, conf.AiAuditFindingConfirmed)
	verified.PocVerified = 1
	verified.PocRequest, verified.PocResponse = "REQ", "RESP"
	confirmed := mkFinding("已确认规则", "b.php", 2, 3, conf.AiAuditFindingConfirmed)
	confirmed.PocError = "POC 已发送但未验证成功（已尝试 1 轮，LLM 调用额度用尽）"
	pending := mkFinding("待验证规则", "c.php", 3, 2, conf.AiAuditFindingPending)
	fp := mkFinding("误报规则", "d.php", 4, 1, conf.AiAuditFindingFalsePositive)

	got := buildAuditFindingsAppendix([]conf.AiAuditFinding{verified, confirmed, pending, fp})

	if !strings.Contains(got, "### 一、已通过 POC 真实验证") || !strings.Contains(got, "已验证规则") {
		t.Error("已验证项应进第一节")
	}
	if !strings.Contains(got, "### 三、已确认（源码判定，未取得可复现报文）") || !strings.Contains(got, "已确认规则") {
		t.Error("已确认项应进第三节")
	}
	if !strings.Contains(got, "### 四、待验证（仅列位置）") || !strings.Contains(got, "待验证规则") {
		t.Error("待验证项应进第四节")
	}
	// 危险操作「已构建但未发送」必须单独成档（2026-09-16）：这类发现**有具体 POC 但无响应**，
	// 此前会落进「待验证」只列一行位置 → 用户看不到 POC（真机验证发现，正是用户反馈的现象）。
	dry := mkFinding("上传型规则", "e.php", 5, 4, conf.AiAuditFindingConfirmed)
	dry.PocAttempted, dry.PocDryRun = 1, 1
	dry.PocMethod, dry.PocUrl = "POST", "http://t/upload.php"
	dry.PocRequest = "POST /upload.php HTTP/1.1\r\n\r\nname=1';INSERT INTO t VALUES(1)--"
	gotDry := buildAuditFindingsAppendix([]conf.AiAuditFinding{dry})
	if !strings.Contains(gotDry, "### 二、已构建 POC（危险操作·未发送") || !strings.Contains(gotDry, "上传型规则") {
		t.Errorf("dry-run 发现应进第二节并展开，实际：\n%s", gotDry)
	}
	if !strings.Contains(gotDry, "未发送") {
		t.Error("dry-run 条目必须说明未发送（否则读者以为漏抓了响应）")
	}
	if !strings.Contains(gotDry, "INSERT INTO t VALUES") {
		t.Error("dry-run 条目必须展示**具体**请求（用户诉求：给构建好的请求，不要占位符）")
	}
	if strings.Contains(gotDry, "<参数名>") || strings.Contains(gotDry, "<测试值>") {
		t.Error("dry-run 条目不得出现占位符")
	}
	// 误报不展开（只在汇总行计数）
	if strings.Contains(got, "误报规则") {
		t.Error("误报项不应展开明细（属排除项，展开无益）")
	}
	if !strings.Contains(got, "误报 1") {
		t.Error("汇总行应给出误报数量")
	}
	// 已确认项应带上 POC 未通过的原因（让报告读者知道为何没有报文）
	if !strings.Contains(got, "POC 未通过") {
		t.Error("已确认项应注明 POC 未通过的原因")
	}
}

// TestAppendixVerifiedFirstByRisk 排序：已验证优先、同级按风险降序（报告读者先看最严重的）。
func TestAppendixVerifiedFirstByRisk(t *testing.T) {
	low := mkFinding("低危已验证", "z.php", 9, 1, conf.AiAuditFindingConfirmed)
	low.PocVerified = 1
	low.PocRequest, low.PocResponse = "R", "S"
	high := mkFinding("严重已验证", "a.php", 1, 4, conf.AiAuditFindingConfirmed)
	high.PocVerified = 1
	high.PocRequest, high.PocResponse = "R", "S"

	got := buildAuditFindingsAppendix([]conf.AiAuditFinding{low, high})
	if strings.Index(got, "严重已验证") > strings.Index(got, "低危已验证") {
		t.Error("同档内应按风险降序（严重在前）")
	}
}

// TestAppendixCapsEnforced 上限生效：避免 177 条 + 报文把报告撑爆。
func TestAppendixCapsEnforced(t *testing.T) {
	var fs []conf.AiAuditFinding
	for i := 0; i < auditAppendixMaxVerified+3; i++ {
		f := mkFinding("V", "v.php", i+1, 4, conf.AiAuditFindingConfirmed)
		f.PocVerified = 1
		f.PocRequest, f.PocResponse = "REQ", "RESP"
		fs = append(fs, f)
	}
	for i := 0; i < auditAppendixMaxConfirmed+5; i++ {
		fs = append(fs, mkFinding("C", "c.php", i+1, 3, conf.AiAuditFindingConfirmed))
	}
	for i := 0; i < auditAppendixMaxPending+5; i++ {
		fs = append(fs, mkFinding("P", "p.php", i+1, 2, conf.AiAuditFindingPending))
	}
	got := buildAuditFindingsAppendix(fs)

	if n := strings.Count(got, "**请求报文**"); n > auditAppendixMaxVerified {
		t.Errorf("带报文的条目不得超过 %d，实际 %d", auditAppendixMaxVerified, n)
	}
	if !strings.Contains(got, "未展开") && !strings.Contains(got, "其余") {
		t.Error("超出上限时应给出省略说明（告知读者去哪里看全量）")
	}
}

// TestPromptRankOrdering 提示词排序权重：POC 已验证 > 已确认 > 误报 > 待验证。
func TestPromptRankOrdering(t *testing.T) {
	v := mkFinding("v", "a", 1, 1, conf.AiAuditFindingConfirmed)
	v.PocVerified = 1
	c := mkFinding("c", "a", 1, 4, conf.AiAuditFindingConfirmed)
	fp := mkFinding("f", "a", 1, 4, conf.AiAuditFindingFalsePositive)
	p := mkFinding("p", "a", 1, 4, conf.AiAuditFindingPending)

	if !(auditFindingPromptRank(v) > auditFindingPromptRank(c) &&
		auditFindingPromptRank(c) > auditFindingPromptRank(fp) &&
		auditFindingPromptRank(fp) > auditFindingPromptRank(p)) {
		t.Errorf("排序权重应为 已验证>已确认>误报>待验证，实际 %d/%d/%d/%d",
			auditFindingPromptRank(v), auditFindingPromptRank(c), auditFindingPromptRank(fp), auditFindingPromptRank(p))
	}
}

// TestBothReportPathsAppendAppendix 两条报告路径（失败兜底 / 正常 finish）都必须追加附录，
// 否则用户看到"报告里没有审计内容"的问题会在另一条路径上复现。
func TestBothReportPathsAppendAppendix(t *testing.T) {
	raw, err := os.ReadFile("Session.go")
	if err != nil {
		t.Fatalf("读取 Session.go 失败: %v", err)
	}
	src := string(raw)
	if n := strings.Count(src, "buildAuditFindingsAppendix("); n < 2 {
		t.Errorf("buildFailResult 与 finishResultFromArgs 都应追加附录，实际只出现 %d 次", n)
	}
	if !strings.Contains(src, "report += buildAuditFindingsAppendix(findings)") {
		t.Error("失败路径（buildFailResult）应追加附录")
	}
	if !strings.Contains(src, "report += buildAuditFindingsAppendix(s.auditFindingsSnapshot())") {
		t.Error("完成路径（finishResultFromArgs）应追加附录")
	}
}

// TestReportPromptTellsModelAboutAppendix 报告提示词应告知"明细与报文由系统自动追加"，
// 并要求不要把它转述成推测——否则正文会与附录口径冲突。
func TestReportPromptTellsModelAboutAppendix(t *testing.T) {
	raw, err := os.ReadFile("fail_report_llm.go")
	if err != nil {
		t.Fatalf("读取 fail_report_llm.go 失败: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "自动追加") || !strings.Contains(src, "代码审计发现明细") {
		t.Error("提示词应告知模型：明细与报文会由系统自动追加（避免重复转录与截断失真）")
	}
	if !strings.Contains(src, "不经过 report_vuln") {
		t.Error("提示词应说明「审计链路自动入库不经过 report_vuln」，否则模型会把审计发现误归入'推测/未上报'章节")
	}
}
