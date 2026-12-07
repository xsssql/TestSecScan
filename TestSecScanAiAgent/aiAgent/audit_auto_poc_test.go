package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

func af(id string, rank int, status string) conf.AiAuditFinding {
	return conf.AiAuditFinding{Id: id, RuleName: "R-" + id, RiskLevel: rank, Status: status}
}

// allIdx 构造"全部下标"候选集（模拟未去重的场景）
func allIdx(n int) []int {
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, i)
	}
	return out
}

// TestPickAuditAutoPocCandidates 候选筛选：跳过已判定、按等级过滤、严重优先、按上限截断（0=不限制）
func TestPickAuditAutoPocCandidates(t *testing.T) {
	findings := []conf.AiAuditFinding{
		af("a", 4, ""),                               // 达标（严重，待验证）→ 选
		af("b", 3, conf.AiAuditFindingPending),       // 达标（高危）→ 选
		af("c", 3, conf.AiAuditFindingConfirmed),     // 已确认 → 跳过
		af("d", 3, conf.AiAuditFindingFalsePositive), // 已误报 → 跳过
		af("e", 2, ""),                               // 低于 3 → 跳过
		af("f", 4, ""),                               // 达标 → 选
	}
	got := pickAuditAutoPocCandidates(findings, allIdx(len(findings)), 3, 10)
	// 等级降序：严重(a,f) 在前，高危(b) 在后
	want := []int{0, 5, 1}
	if len(got) != len(want) {
		t.Fatalf("候选数应为 %d, got %v", len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("候选下标应为 %v（严重优先）, got %v", want, got)
		}
	}

	// 上限截断：应保留等级最高的 N 条（严重优先），而非粗筛顺序
	got2 := pickAuditAutoPocCandidates(findings, allIdx(len(findings)), 3, 2)
	if len(got2) != 2 || got2[0] != 0 || got2[1] != 5 {
		t.Fatalf("上限 2 应取两条严重, got %v", got2)
	}

	// minRank=4 只选严重
	got3 := pickAuditAutoPocCandidates(findings, allIdx(len(findings)), 4, 10)
	if len(got3) != 2 || got3[0] != 0 || got3[1] != 5 {
		t.Fatalf("仅严重应选 a/f, got %v", got3)
	}

	// 上限 0 = 不限制（全部自动验证，2026-09-13 语义）
	gotAll := pickAuditAutoPocCandidates(findings, allIdx(len(findings)), 3, 0)
	if len(gotAll) != 3 {
		t.Fatalf("上限 0 应不限制（3 条候选）, got %v", gotAll)
	}

	// 候选集为空 / findings 为空
	if len(pickAuditAutoPocCandidates(nil, nil, 3, 10)) != 0 {
		t.Fatal("空集合应无候选")
	}
	if len(pickAuditAutoPocCandidates(findings, []int{99, -1}, 3, 10)) != 0 {
		t.Fatal("越界候选下标应被忽略")
	}
}

// TestApplyPocToAuditFinding 判定结论 → 审计发现的 POC 字段映射
func TestApplyPocToAuditFinding(t *testing.T) {
	// 未尝试 POC：只带原因，不置 attempted
	f := &conf.AiAuditFinding{}
	applyPocToAuditFinding(f, &conf.CaVerifyVerdict{PocAttempted: false, PocError: "无目标 URL"})
	if f.PocAttempted != 0 || f.PocError != "无目标 URL" {
		t.Fatalf("未尝试 POC 不应置 attempted, got %+v", f)
	}

	// 尝试且验证成功：全部字段回填
	f2 := &conf.AiAuditFinding{}
	applyPocToAuditFinding(f2, &conf.CaVerifyVerdict{
		PocAttempted: true, PocVerified: true, PocMethod: "GET", PocURL: "http://a/x",
		PocRequest: "REQ", PocResponse: "RESP", PocStatusCode: 200,
	})
	if f2.PocAttempted != 1 || f2.PocVerified != 1 || f2.PocUrl != "http://a/x" ||
		f2.PocRequest != "REQ" || f2.PocResponse != "RESP" || f2.PocStatusCode != 200 {
		t.Fatalf("POC 字段回填不完整: %+v", f2)
	}

	// 尝试但未成功：attempted=1、verified 保持 0
	f3 := &conf.AiAuditFinding{}
	applyPocToAuditFinding(f3, &conf.CaVerifyVerdict{PocAttempted: true, PocVerified: false, PocError: "连接超时"})
	if f3.PocAttempted != 1 || f3.PocVerified != 0 || f3.PocError != "连接超时" {
		t.Fatalf("未验证成功应 attempted=1 verified=0: %+v", f3)
	}

	// nil 安全
	applyPocToAuditFinding(&conf.AiAuditFinding{}, nil)
}

// TestEffectiveAuditAutoPocMax 「代码审计自动构建 POC 上限」语义（2026-09-14）：
// 0=无上限；正数原样（不再有 200 硬上限）；负数=默认 50。
func TestEffectiveAuditAutoPocMax(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 0},   // 无上限
		{-1, 50}, // 缺省/负数 → 默认 50
		{5, 5},
		{20, 20},
		{200, 200}, // 旧硬上限值现在只是普通配置值
		{500, 500}, // 不再被截断到 200（几百条发现的场景）
		{1000, 1000},
	}
	for _, c := range cases {
		if got := effectiveAuditAutoPocMax(c.in); got != c.want {
			t.Errorf("effectiveAuditAutoPocMax(%d)=%d want %d", c.in, got, c.want)
		}
	}
}
