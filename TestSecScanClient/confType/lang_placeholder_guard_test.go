package confType

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// lang_placeholder_guard_test.go —— 「代码默认串 ↔ 语言包」占位符一致性护栏（2026-10-04 新增）
//
// 与控制器 common 的同名护栏同源：既有护栏只比对 cn ↔ en 两包，不比对"代码默认串 ↔ 包"，
// 于是单侧改动（如崩溃兜底包值多了 `[CRASH][%s]`）能全绿通过，运行时却打出
// `%!s(int=…)` / `%!d(string=…)` / `%!s(MISSING)`。2026-10-04 真机联调在扫描节点上实测到这条
// （`scan.main-02`），同批还查出 `scan.Init-01`（致命路径打出"获取主机名错误"）、
// `scan.SaveHookScanPack-02/03`（包值串位）、`scan.sensitive-07`（一键两文案）。
//
// 口径：只比**占位符序列**（复用包内 verbRe，与 cn↔en 那条同口径），不比措辞。

// codeLangStrRE 匹配 LangStr("KEY", "默认串…")，默认串允许跨行与相邻字符串拼接。
var codeLangStrRE = regexp.MustCompile(`(?s)LangStr\(\s*"([^"]+)"\s*,\s*((?:"[^"]*")(?:\s*\+\s*(?:"[^"]*"))*)`)

// langStrUnquote 把 `"a" + "b"` 形式的表达式还原为字符串（处理常见转义）。
func langStrUnquote(expr string) string {
	var sb strings.Builder
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(expr, -1) {
		sb.WriteString(m[1])
	}
	s := sb.String()
	s = strings.ReplaceAll(s, `\\`, "\x00")
	s = strings.ReplaceAll(s, `\"`, `"`)
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, `\t`, "\t")
	return strings.ReplaceAll(s, "\x00", `\`)
}

// codeLangDefaults 扫描本包全部非测试 .go，返回 KEY → 首个默认串。
func codeLangDefaults(t *testing.T) map[string]string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	pkgDir := filepath.Dir(thisFile)
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		t.Fatalf("读取包目录失败: %v", err)
	}
	out := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(pkgDir, name))
		if rerr != nil {
			t.Fatalf("读取 %s 失败: %v", name, rerr)
		}
		for _, m := range codeLangStrRE.FindAllStringSubmatch(string(raw), -1) {
			key, dflt := m[1], langStrUnquote(m[2])
			if dflt == "" {
				continue
			}
			if _, seen := out[key]; !seen {
				out[key] = dflt
			}
		}
	}
	return out
}

// clipLangText 截断长文案，保证失败信息可读。
func clipLangText(s string) string {
	r := []rune(strings.ReplaceAll(s, "\n", `\n`))
	if len(r) > 110 {
		return string(r[:110]) + "…"
	}
	return string(r)
}

// TestScanLangPlaceholderMatchesCodeDefault 语言包占位符序列必须与代码默认串一致。
func TestScanLangPlaceholderMatchesCodeDefault(t *testing.T) {
	code := codeLangDefaults(t)
	cnPack, _ := flatScanPack(t, cnScanPackRel)
	enPack, _ := flatScanPack(t, enScanPackRel)
	packs := []struct {
		name string
		data map[string]string
	}{{"cn", cnPack}, {"en", enPack}}

	type mismatch struct{ key, codeSeq, packSeq, codeText, packText, packName string }
	var bads []mismatch
	for key, dflt := range code {
		want := strings.Join(verbRe.FindAllString(dflt, -1), " ")
		for _, p := range packs {
			got, ok := p.data[key]
			if !ok {
				continue // 缺键由"代码键覆盖"护栏负责
			}
			have := strings.Join(verbRe.FindAllString(got, -1), " ")
			if want == have {
				continue
			}
			bads = append(bads, mismatch{key, want, have, dflt, got, p.name})
		}
	}
	if len(bads) == 0 {
		return
	}
	sort.Slice(bads, func(i, j int) bool {
		if bads[i].key != bads[j].key {
			return bads[i].key < bads[j].key
		}
		return bads[i].packName < bads[j].packName
	})
	var sb strings.Builder
	for _, b := range bads {
		sb.WriteString("  [" + b.packName + "] " + b.key + "  代码=「" + b.codeSeq + "」 包=「" + b.packSeq + "」\n")
		sb.WriteString("        代码: " + clipLangText(b.codeText) + "\n")
		sb.WriteString("        包  : " + clipLangText(b.packText) + "\n")
	}
	t.Fatalf("有 %d 处「代码默认串 ↔ 语言包」占位符序列不一致（运行时会打出 %%!verb(...) / (MISSING)）:\n%s"+
		"修法：以调用点实参个数为准，同步三处（confType/SetDefaultLang.go 默认值、cn-scan.json、en-scan.json）；"+
		"若同一键确实承载两种文案，请拆键而不是让某一侧将就。",
		len(bads), sb.String())
}

// TestScanLangPackValueIsNotItsKey 语言包里的值不得等于它自己的点分路径。
//
// 这类条目是"为过键覆盖护栏而塞的占位"（值 = 键名），运行时会**把键名当文案打出来**：
// 实机日志 `[ERROR] (scan.GetAllVulnYaml-02)scan.GetAllVulnYaml-02 0` —— 排查时完全看不出在说什么，
// 而且它还把一条 INFO 级的信息（"初始化完成，共有 N 个"）记成了 ERROR（同批已修）。
// 判据用"值与**完整点分路径**相等"（不是与叶子名相等）：英文包里 `Legal.Close = "Close"` 这类
// "单词恰好等于叶子名"是**正常译文**，不能误报。
func TestScanLangPackValueIsNotItsKey(t *testing.T) {
	cnPack, _ := flatScanPack(t, cnScanPackRel)
	enPack, _ := flatScanPack(t, enScanPackRel)
	var bad []string
	for _, p := range []struct {
		name string
		data map[string]string
	}{{"cn", cnPack}, {"en", enPack}} {
		for k, v := range p.data {
			if strings.TrimSpace(v) == k {
				bad = append(bad, p.name+": "+k)
			}
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		t.Fatalf("有 %d 个语言包条目的值等于它自己的键（运行时会打印原始键名，等于没翻译）:\n  %s\n修法：写真实文案；若该键已不再被引用则删掉。",
			len(bad), strings.Join(bad, "\n  "))
	}
}
