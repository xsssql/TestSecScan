package confType

// lang_pack_test.go —— 扫描节点英文语言包护栏（2026-09-18）
//
// 背景：`ScanConfig/en-scan.json` 此前**只是中文包的副本**（109 键、108 条值是中文），
// 而 `cn-scan.json` 有 222 键 —— 即"英文模式"实际显示中文，且少 113 个键。
// 补齐之后真正的风险是它再次腐化，故这里把三条约束钉成构建期硬要求：
//
//  1. **键集一致**：新增 `LangStr(key, "中文默认")` 只补了 Go 默认值与中文包时，
//     英文模式会拿到中文默认值，并被运行期 `getLang` **写进英文包刷盘**；
//  2. **占位符保序**：Go 按参数**位置**填充，`%s %v` 译成 `%v %s` 会让日志内容串位
//     （只数"占位符个数"抓不到，必须比**序列**）；
//  3. **代码用到的键必须在两个包里都有** —— 这条才是"后续开发要考虑英文"的真正强制手段：
//     仅比对两个 JSON 互查是不够的（两包同时缺键时互查照样通过）。
//
// 这三条都只在运行期、且只有切到英文才暴露，构建与中文护栏都发现不了。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

const (
	cnScanPackRel = "../ScanConfig/cn-scan.json"
	enScanPackRel = "../ScanConfig/en-scan.json"
)

// verbRe 匹配 Go fmt 动词（含 `%+v`、`%-5s`、`%.2f`、`%%`）
var verbRe = regexp.MustCompile(`%[-+#0-9.\s]*[a-zA-Z%]`)

// cjkRe 中文与全角标点（全角括号/顿号/引号也算"没翻干净"）
var cjkRe = regexp.MustCompile(`[\x{4e00}-\x{9fff}\x{3400}-\x{4dbf}\x{3000}-\x{303f}\x{ff00}-\x{ffef}]`)

// langStrRe 源码里的语言键注册/引用
var langStrRe = regexp.MustCompile(`LangStr\(\s*"([^"]+)"`)

func scanPkgFile(rel string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), filepath.FromSlash(rel))
}

// flatScanPack 读语言包并拍平成 "scan.Xxx-01" → 文案（保持键序）
func flatScanPack(t *testing.T, rel string) (map[string]string, []string) {
	t.Helper()
	raw, err := os.ReadFile(scanPkgFile(rel))
	if err != nil {
		t.Fatalf("读取语言包失败 %s: %v", rel, err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("语言包 %s 解析失败: %v", rel, err)
	}
	out := map[string]string{}
	var order []string
	var walk func(prefix string, v interface{})
	walk = func(prefix string, v interface{}) {
		switch vv := v.(type) {
		case map[string]interface{}:
			for k, sub := range vv {
				p := k
				if prefix != "" {
					p = prefix + "." + k
				}
				walk(p, sub)
			}
		case string:
			out[prefix] = vv
			order = append(order, prefix)
		}
	}
	walk("", doc)
	return out, order
}

// TestScanLangPackKeyParity 中英两包键集必须完全一致。
func TestScanLangPackKeyParity(t *testing.T) {
	cn, _ := flatScanPack(t, cnScanPackRel)
	en, _ := flatScanPack(t, enScanPackRel)

	var missing, extra []string
	for k := range cn {
		if _, ok := en[k]; !ok {
			missing = append(missing, k)
		}
	}
	for k := range en {
		if _, ok := cn[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("英文包缺 %d 个键（英文模式下会显示 Go 内置的中文默认值）:\n%s",
			len(missing), strings.Join(clip(missing), "\n"))
	}
	if len(extra) > 0 {
		t.Errorf("英文包多出 %d 个中文包没有的键（键名拼错？）:\n%s",
			len(extra), strings.Join(clip(extra), "\n"))
	}
	if len(cn) < 100 {
		t.Fatalf("中文包只解析出 %d 条文案，护栏可能未生效", len(cn))
	}
	t.Logf("语言包键集一致：cn=%d en=%d", len(cn), len(en))
}

// TestScanLangPackHasNoChinese 英文包不得残留中文/全角标点。
func TestScanLangPackHasNoChinese(t *testing.T) {
	en, _ := flatScanPack(t, enScanPackRel)
	var bad []string
	for _, k := range sortedScanKeys(en) {
		if cjkRe.MatchString(en[k]) {
			bad = append(bad, k+" = "+en[k])
		}
	}
	if len(bad) > 0 {
		t.Errorf("英文包有 %d 条仍含中文/全角标点:\n%s", len(bad), strings.Join(clip(bad), "\n"))
	}
}

// TestScanLangPackPlaceholdersMatchCn 两包 fmt 动词**序列**逐键一致。
func TestScanLangPackPlaceholdersMatchCn(t *testing.T) {
	cn, _ := flatScanPack(t, cnScanPackRel)
	en, _ := flatScanPack(t, enScanPackRel)
	var bad []string
	checked := 0
	for k, cnVal := range cn {
		enVal, ok := en[k]
		if !ok {
			continue
		}
		want := strings.Join(verbRe.FindAllString(cnVal, -1), " ")
		got := strings.Join(verbRe.FindAllString(enVal, -1), " ")
		if want != got {
			bad = append(bad, k+"\n     中文动词=["+want+"]\n     英文动词=["+got+"]")
		}
		checked++
	}
	if len(bad) > 0 {
		t.Errorf("两包占位符序列不一致（Go 按位置传参，串位会让日志内容错乱）共 %d 条:\n%s",
			len(bad), strings.Join(clip(bad), "\n"))
	}
	t.Logf("占位符序列一致：校验 %d 条", checked)
}

// argsForVerbs 按格式串里的动词序列生成**类型正确**的哑参数，用于真正走通 Sprintf。
//
// 为什么不能用固定的 `"x"`/`"y"`：`%d` 收到 string 会产出 `%!d(string=x)` ——
// 那是"哑参数类型不对"，不是文案有问题，属测试假阳性。
// 反过来说只有传对类型，`%!` 才真正意味着**文案自身占位符写错**（如 `%!s(MISSING)`）。
//
// 2026-09-18 修正：本用例原先传字符串哑参，且**没有先加载语言包** ——
// `resolveMsg` 里 `LangStr(key, key)` 在语言表为空时返回**键本身**，键里没有 `%`，
// 于是走了"追加参数"分支，**从未真正格式化过语言包文案**，属假通过。现两处都修。
func argsForVerbs(format string) []any {
	var out []any
	for _, v := range verbRe.FindAllString(format, -1) {
		if v == "%%" {
			continue
		}
		switch v[len(v)-1] {
		case 'd', 'b', 'o', 'x', 'X', 'c', 'U':
			out = append(out, 1)
		case 'f', 'e', 'E', 'g', 'G':
			out = append(out, 1.5)
		case 't':
			out = append(out, true)
		default:
			out = append(out, "x")
		}
	}
	return out
}

// TestScanLangPackFormattingIsClean 两个语言包用真实日志格式化链路
// （resolveMsg）配**类型正确**的参数格式化后不得出现 `%!` 噪声。
func TestScanLangPackFormattingIsClean(t *testing.T) {
	root := scanPkgFile("..") + string(filepath.Separator)
	t.Cleanup(func() { _, _ = LoadLangByCode(root, LangDefaultCode()) })

	for _, rel := range []string{cnScanPackRel, enScanPackRel} {
		code := strings.TrimSuffix(filepath.Base(rel), "-scan.json")
		if _, err := LoadLangByCode(root, code); err != nil {
			t.Fatalf("加载语言包 %s 失败: %v", code, err)
		}
		pack, _ := flatScanPack(t, rel)
		checked := 0
		for _, k := range sortedScanKeys(pack) {
			// 先确认取到的是**包里的文案**而不是裸键（否则下面的格式化毫无意义）
			if got := resolveMsg(LogOption{LangKey: k}, ""); got != "Func["+k+"]-"+pack[k] {
				t.Fatalf("%s 的键 %s 未被语言包命中（拿到 %q）", rel, k, got)
			}
			out := resolveMsg(LogOption{LangKey: k}, "", argsForVerbs(pack[k])...)
			if strings.Contains(out, "%!") {
				t.Errorf("%s 的键 %s 占位符自相矛盾: %q", rel, k, out)
			}
			checked++
		}
		if checked < 100 {
			t.Fatalf("%s 只解析出 %d 条文案，护栏可能未生效", rel, checked)
		}
		t.Logf("%s 格式化护栏通过：%d 条文案", rel, checked)
	}
}

// TestScanLangPackCoversCodeKeys **代码里用到的语言键必须同时存在于两个语言包**。
//
// 这是"后续开发必须考虑英文包"的强制手段。只比对两个 JSON 互查是不够的：
// 若某个键在 Go 里新注册、而两个包都没补，互查照样通过 —— 但英文模式下运行期
// `getLang` 会查不到该键，于是**把 Go 里的中文默认值写进英文包并刷盘**，
// 英文日志里从此混进中文，且文件被永久污染。
func TestScanLangPackCoversCodeKeys(t *testing.T) {
	cn, _ := flatScanPack(t, cnScanPackRel)
	en, _ := flatScanPack(t, enScanPackRel)

	// 扫描本模块全部 .go 源码里的语言键注册点。
	// 跳过 `_test.go`：语言键只由生产代码注册，且测试文件的注释/正则里会出现
	// 形如 LangStr( + "键名" 的字面样本，会把自己扫成"缺失的键"。
	root := scanPkgFile("..")
	codeKeys := map[string]string{} // key → 首个出现的文件（便于报错定位）
	walkErr := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		for _, m := range langStrRe.FindAllStringSubmatch(string(raw), -1) {
			rel, _ := filepath.Rel(root, p)
			if _, seen := codeKeys[m[1]]; !seen {
				codeKeys[m[1]] = filepath.ToSlash(rel)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("遍历源码失败: %v", walkErr)
	}
	if len(codeKeys) < 100 {
		t.Fatalf("只扫到 %d 个语言键，护栏可能未生效", len(codeKeys))
	}

	var missCn, missEn []string
	for k, f := range codeKeys {
		if _, ok := cn[k]; !ok {
			missCn = append(missCn, k+"  ("+f+")")
		}
		if _, ok := en[k]; !ok {
			missEn = append(missEn, k+"  ("+f+")")
		}
	}
	sort.Strings(missCn)
	sort.Strings(missEn)
	if len(missCn) > 0 {
		t.Errorf("有 %d 个键在代码里注册/使用、但 cn-scan.json 没有:\n%s\n"+
			"新增文案请同时补 ScanConfig/cn-scan.json 与 ScanConfig/en-scan.json。",
			len(missCn), strings.Join(clip(missCn), "\n"))
	}
	if len(missEn) > 0 {
		t.Errorf("有 %d 个键在代码里注册/使用、但 en-scan.json 没有（英文模式会显示中文默认值并污染英文包）:\n%s\n"+
			"新增文案请同时补 ScanConfig/cn-scan.json 与 ScanConfig/en-scan.json。",
			len(missEn), strings.Join(clip(missEn), "\n"))
	}
	t.Logf("代码语言键覆盖检查：源码 %d 个键，两包各 %d / %d 条", len(codeKeys), len(cn), len(en))
}

// clip 截断长列表，避免一次刷满测试输出
func clip(ss []string) []string {
	if len(ss) > 25 {
		return append(ss[:25:25], "...(其余省略)")
	}
	return ss
}

func sortedScanKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
