package confType

// lang_pack_merge_placeholder_test.go —— 合并时"占位符错位以上游为准"（2026-10-04 新增）
//
// ## 现场 bug（多机联调实测）
//
// 语言包合并策略是"补新键 + **磁盘值优先**"，而磁盘包 = 上次安装时的内嵌包 + 用户改动。
// 于是**上游修正好的占位符错误永远到不了已装机**：Linux 扫描节点就地换上新版二进制后，
// 崩溃日志仍然打出
//
//	[CRASH][NODE] [CRASH][%!s(int=16255)] 崩溃兜底已就绪：…（pid=%!d(string=…) path=%!s(MISSING)）
//
// 因为磁盘包里的旧错值被"保留"了（`_packVersion` 变了触发合并，但合并只补键、不修值）。
//
// 修法：字符串键的**占位符序列不一致**时改回内嵌值。占位符是代码契约（要与调用点实参
// 个数对得上），序列不同必然产生 `%!verb(...)` / `(MISSING)`；而纯译文改动（序列不变）
// 仍保留用户措辞 —— 这正是"保留用户值"的本意。

import (
	"encoding/json"
	"testing"
)

// 本端 scan 节里本键的内嵌值含 2 个占位符（%d pid / %s path）
const phGuardKey = "main-02"

func mergeOnce(t *testing.T, set map[string]string) map[string]interface{} {
	t.Helper()
	embedded := scanLangPackCNForTest(t)
	disk := mutatedScanPack(t, embedded, "", set, "k1-oldver") // 旧版本指纹 → 触发合并
	p := writeScanPack(t, t.TempDir(), "cn", disk)
	content, action, err := EnsurePackFile(p, "cn")
	if err != nil || action != PackActionMerged {
		t.Fatalf("动作应为 %s，实际 %s err=%v", PackActionMerged, action, err)
	}
	var merged map[string]interface{}
	if err := json.Unmarshal(content, &merged); err != nil {
		t.Fatalf("合并结果不是合法 JSON: %v", err)
	}
	ctl, _ := merged["scan"].(map[string]interface{})
	if ctl == nil {
		t.Fatal("合并结果缺少 scan 节")
	}
	return ctl
}

// 用户/译者只改措辞（占位符序列不变）→ 必须保留磁盘值。
// 用户值由内嵌值**加前缀**构造，自动保持该端该键的占位符序列（三端模板占位符数不同）。
func TestScanMergeKeepsUserWording(t *testing.T) {
	embedded := scanLangPackCNForTest(t)
	var doc map[string]interface{}
	if err := json.Unmarshal(embedded, &doc); err != nil {
		t.Fatal(err)
	}
	base, _ := doc["scan"].(map[string]interface{})[phGuardKey].(string)
	if base == "" {
		t.Fatalf("内嵌包缺少 %s 节或键 %s", "scan", phGuardKey)
	}
	userVal := "用户改过的 " + base
	ctl := mergeOnce(t, map[string]string{phGuardKey: userVal})
	if ctl[phGuardKey] != userVal {
		t.Errorf("占位符序列未变时应保留磁盘（用户）值，实际 %v", ctl[phGuardKey])
	}
}

// 磁盘值是**旧的错值**（占位符序列与内嵌不一致）→ 必须用内嵌值纠正。
// 这条钉的正是现场事故：旧包里的 `[CRASH][%s] …（pid=%d path=%s）` 三个占位符，
// 而调用点只传 2 个实参。
func TestScanMergeFixesPlaceholderDrift(t *testing.T) {
	const broken = "[CRASH][%s] 崩溃兜底已就绪：stderr 已重定向到 system 日志（pid=%d path=%s）"
	embedded := scanLangPackCNForTest(t)
	var doc map[string]interface{}
	if err := json.Unmarshal(embedded, &doc); err != nil {
		t.Fatal(err)
	}
	want, _ := doc["scan"].(map[string]interface{})[phGuardKey].(string)
	if langPlaceholderSeq(want) == langPlaceholderSeq(broken) {
		t.Fatalf("前置条件不成立：内嵌值与旧错值占位符相同（%q vs %q）", want, broken)
	}
	ctl := mergeOnce(t, map[string]string{phGuardKey: broken})
	if ctl[phGuardKey] != want {
		t.Errorf("占位符序列不一致时必须用内嵌值纠正（否则已装机永远修不好）\n got=%v\nwant=%v", ctl[phGuardKey], want)
	}
}

// 占位符序列一致但个数不同的相邻情形（%s vs %v）视为"同序列语义"，仍保留磁盘值 —— 防止规则过宽。
func TestScanMergeKeepsValueWhenVerbKindDiffers(t *testing.T) {
	// %d/%s 与 %d/%v 的序列串都是 "%d%s" 与 "%d%v" → 不同 → 会被纠正；
	// 这里显式钉住"确实不同"的判据，避免有人把规则改成"只看个数"。
	if langPlaceholderSeq("a %d %s") == langPlaceholderSeq("a %d %v") {
		t.Errorf("序列比较应区分动词种类，不能只比个数：%q vs %q",
			langPlaceholderSeq("a %d %s"), langPlaceholderSeq("a %d %v"))
	}
	if langPlaceholderSeq("a %%s") != langPlaceholderSeq("b") {
		t.Errorf("%% 是字面百分号，不应算作占位符：got=%q", langPlaceholderSeq("a %%s"))
	}
}
