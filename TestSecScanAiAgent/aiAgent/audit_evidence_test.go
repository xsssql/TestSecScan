package aiAgent

// ============================================================================
// audit_evidence_test.go —— 审计进度行的「可核对性」（2026-09-16）
// ============================================================================
// 用户反馈三点（本文件覆盖 AiAgent 侧的两点）：
//   ② "POC 验证成功"只有一个 LLM 生成的标签、没有"凭什么说成功"——
//      判定依据其实一直在 AiNote 里（"[POC 验证 第N轮] …"），只是没展示到事件流；
//   ③ 批量脚本产生的会话"信息量天生偏少"——进度行只有规则名，同一规则几十条时
//      一长串**一模一样**的行，既看不出进度也对不到代码。
//
// 修复：进度行补「判定依据」与「文件:行」。本文件锁住这两条。
// ============================================================================

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestPocEvidenceOfExtractsJudgeReason 从 AiNote 提取判定依据
func TestPocEvidenceOfExtractsJudgeReason(t *testing.T) {
	note := "参数未过滤，存在注入风险\n[POC 验证 第1轮] 响应出现 SQL 语法错误，证明注入生效"
	got := pocEvidenceOf(note)
	if got != "响应出现 SQL 语法错误，证明注入生效" {
		t.Errorf("应提取判定依据正文，实际 %q", got)
	}
}

// TestPocEvidenceOfTakesLastRound 多轮时取**最后一轮**（成功判定必然来自最后一轮）
func TestPocEvidenceOfTakesLastRound(t *testing.T) {
	note := "[POC 验证 第1轮] 只返回 404，未通过\n[POC 验证 第2轮] 读到 win.ini 内容，验证成功"
	got := pocEvidenceOf(note)
	if !strings.Contains(got, "win.ini") {
		t.Errorf("多轮应取最后一轮依据，实际 %q", got)
	}
	if strings.Contains(got, "404") {
		t.Errorf("不应取第一轮（未通过）的依据，实际 %q", got)
	}
}

// TestPocEvidenceOfEmptyWhenNoMarker 无标记时返回空（老数据/非 POC 判定）
func TestPocEvidenceOfEmptyWhenNoMarker(t *testing.T) {
	for _, s := range []string{"", "只有源码级判定结论", "[POC 验证] 缺轮次标记"} {
		if got := pocEvidenceOf(s); got != "" {
			t.Errorf("%q 不应提取出依据，实际 %q", s, got)
		}
	}
}

// TestAuditPocSuffixCarriesEvidence 验证成功的后缀必须带判定依据
func TestAuditPocSuffixCarriesEvidence(t *testing.T) {
	f := &conf.AiAuditFinding{
		PocVerified: 1,
		AiNote:      "[POC 验证 第2轮] 响应回显了 whoami 输出，命令注入确认",
	}
	got := auditPocSuffix(f)
	if !strings.Contains(got, "判定依据") {
		t.Errorf("应附判定依据（用户要求「凭什么说成功」），实际 %q", got)
	}
	if !strings.Contains(got, "whoami") {
		t.Errorf("应含依据正文，实际 %q", got)
	}
}

// TestAuditPocSuffixNoMarkerStillWorks 有验证成功但无依据时仍给基础后缀（不产生半截文案）
func TestAuditPocSuffixNoMarkerStillWorks(t *testing.T) {
	f := &conf.AiAuditFinding{PocVerified: 1, AiNote: "（旧数据无轮次标记）"}
	got := auditPocSuffix(f)
	if !strings.Contains(got, "POC 验证成功") {
		t.Errorf("仍应报验证成功，实际 %q", got)
	}
	if strings.Contains(got, "判定依据：）") || strings.HasSuffix(got, "判定依据：") {
		t.Errorf("无依据时不应产生半截文案，实际 %q", got)
	}
}

// TestAuditPocSuffixUnverifiedUnchanged 未验证成功/未尝试的后缀保持原样
func TestAuditPocSuffixUnverifiedUnchanged(t *testing.T) {
	if got := auditPocSuffix(&conf.AiAuditFinding{PocAttempted: 1}); got != "（POC 未验证成功）" {
		t.Errorf("未验证成功后缀变了: %q", got)
	}
	if got := auditPocSuffix(&conf.AiAuditFinding{}); got != "" {
		t.Errorf("未尝试不应有后缀: %q", got)
	}
}

// TestAuditFindingPos 进度行定位格式与收尾对账一致（file:line）
func TestAuditFindingPos(t *testing.T) {
	cases := []struct {
		f    *conf.AiAuditFinding
		want string
	}{
		{&conf.AiAuditFinding{File: "a/b.php", Line: 31}, "a/b.php:31"},
		{&conf.AiAuditFinding{File: "a/b.php"}, "a/b.php"},
		{&conf.AiAuditFinding{Line: 7}, "L7"},
		{&conf.AiAuditFinding{}, ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := auditFindingPos(c.f); got != c.want {
			t.Errorf("auditFindingPos(%+v)=%q want %q", c.f, got, c.want)
		}
	}
}

// TestAuditProgressLineHasPosition 进度行必须带定位（否则同规则几十条无法区分）
func TestAuditProgressLineHasPosition(t *testing.T) {
	src := string(readSource(t, "audit_auto_poc.go"))
	idx := strings.Index(src, `fmt.Sprintf("自动验证 %d/%d：`)
	if idx < 0 {
		t.Fatal("找不到自动验证进度行")
	}
	line := src[idx:]
	if end := strings.Index(line, "\n"); end > 0 {
		line = line[:end]
	}
	// 断言"定位确实被拼进文案"。初版我在这里找 auditFindingPos(，而它其实在**别处**计算
	//（pos := auditFindingPos(f)）——断言要盯数据有没有进文案，不是某个函数名有没有出现。
	// 2026-09-17：进度行的构造点移到了 sendAuditFindingDone（同时把它升级成 finding_done 埋点，
	// 工作流导图据此画出该发现的分支），故参数落在下一行——核对整个调用点，而不是只看一行。
	call := src[idx:]
	if end := strings.Index(call, ")"); end > 0 {
		call = call[:end]
	}
	if !strings.Contains(call, "f.RuleName, pos") {
		t.Error("进度行未把定位拼进文案 —— 同一规则的多条发现会打印成一模一样的行（用户反馈「信息量偏少」）")
	}
	if !strings.Contains(src, "pos := auditFindingPos(f)") {
		t.Error("进度行缺少定位计算 auditFindingPos")
	}
}

// TestParseFailureIsNotSilent 源码判定"输出无法解析"不得静默跳过（要有事件说明）
func TestParseFailureIsNotSilent(t *testing.T) {
	src := string(readSource(t, "audit_auto_poc.go"))
	idx := strings.Index(src, "LLM 输出无法解析")
	if idx < 0 {
		t.Fatal("找不到解析失败分支")
	}
	// 该分支内必须有事件（而非直接 continue）。2026-09-17：该事件由 sendAuditFindingDone 发出
	//（finding_done 埋点，文案仍如实说明原因），故两种发射形态都算通过。
	seg := src[idx:]
	if end := strings.Index(seg, "\n\t\t}\n"); end > 0 {
		seg = seg[:end]
	}
	if !strings.Contains(seg, "sendAuditFindingDone(") && !strings.Contains(seg, "conf.AiEventObservation") {
		t.Error("解析失败应补一条事件说明，否则该条在事件流里只体现为「进度少了一条」")
	}
}
