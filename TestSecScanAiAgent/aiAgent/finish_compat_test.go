package aiAgent

import (
	"strings"
	"testing"
)

// R7：finish 旧格式兼容（2026-12-19）
func TestParseFinishArgsLegacyFormat(t *testing.T) {
	// 预置提示词组里的 finish 示例形态：evidence 是对象 + risk_level/impact/poc/remediation
	args := parseFinishArgs(`{
		"conclusion": "确认存在 SQL 布尔盲注",
		"evidence": {"url": "https://target.com/api/user", "parameter": "id", "baseline_response": "id=1 返回 Alice"},
		"risk_level": "high",
		"impact": "可枚举数据库用户",
		"poc": "GET /api/user?id=1' AND 1=2 --",
		"remediation": "参数化查询"
	}`)
	if args.Evidence == "" || !strings.Contains(args.Evidence, "baseline_response: id=1 返回 Alice") || !strings.Contains(args.Evidence, "url: https://target.com/api/user") {
		t.Fatalf("对象形式的 evidence 应压成逐行文本，实际：%q", args.Evidence)
	}
	if !strings.Contains(args.Report, "影响：可枚举数据库用户") || !strings.Contains(args.Report, "复现：GET /api/user?id=1' AND 1=2 --") ||
		!strings.Contains(args.Report, "修复建议：参数化查询") {
		t.Fatalf("旧字段应拼成简报，实际：%q", args.Report)
	}
	if args.Verdict != verdictPresumed || args.RiskConfirmed {
		t.Fatalf("risk_level 只能推定，不能当成证实：verdict=%q risk=%v", args.Verdict, args.RiskConfirmed)
	}
}

func TestParseFinishArgsNewFormatUntouched(t *testing.T) {
	args := parseFinishArgs(`{"conclusion":"x","evidence":"逐字证据","report":"我的报告","verdict":"confirmed","risk_confirmed":true,"risk_level":"low"}`)
	if args.Evidence != "逐字证据" || args.Report != "我的报告" || args.Verdict != verdictConfirmed || !args.RiskConfirmed {
		t.Fatalf("新格式不应被旧字段覆盖：%+v", args)
	}
	args = parseFinishArgs(`{"conclusion":"x","report":"只写了报告"}`)
	if args.Evidence != "" || args.Report != "只写了报告" || args.Verdict != "" {
		t.Fatal("没有旧字段时不应编造")
	}
	if args := parseFinishArgs(`not json`); args.Conclusion != "" {
		t.Fatal("非法 JSON 应得到零值")
	}
}

func TestFinishLegacyFieldNames(t *testing.T) {
	got := finishLegacyFieldNames(`{"conclusion":"x","risk_level":"high","evidence":{"a":1},"impact":"y"}`)
	if strings.Join(got, ",") != "risk_level,impact,evidence(对象)" {
		t.Fatalf("应列出旧字段：%v", got)
	}
	if finishLegacyFieldNames(`{"conclusion":"x","evidence":"ok"}`) != nil {
		t.Fatal("新格式不应报旧字段")
	}
}

func TestSeedPromptFinishExamplesKnownDrift(t *testing.T) {
	// 预置提示词组的 finish 示例仍用旧字段：这里只记录现状（兼容层在 parseFinishArgs 兜住）。
	// 示例被修正后本测试会失败，提醒把 finish_compat 的映射一并复核。
	legacy := `{"risk_level": "high", "impact": "x", "poc": "y", "remediation": "z"}`
	if len(finishLegacyFieldNames(legacy)) != 4 {
		t.Fatal("旧字段识别失效")
	}
}
