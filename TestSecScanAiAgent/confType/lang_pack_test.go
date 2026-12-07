package confType

// lang_pack_test.go —— AiAgent 语言包护栏（2026-09-18）
//
// 背景：AiAgent 此前**没有任何语言包机制** —— 日志文案一律内联中文字面量，
// `GConf.Language` 字段已定义却从未被使用。补齐 `AiConfig/{cn,en}-ai.json` 之后，
// 真正的风险是它再次腐化。这里把三条约束钉成构建期硬要求：
//
//  1. **键集一致**：新增 `LangStr(key, "中文默认")` 只补了 Go 默认值与中文包时，
//     英文模式会拿到中文默认值，并被运行期 `getLang` **写进英文包刷盘**；
//  2. **占位符保序**：Go 按参数**位置**填充，`%s %v` 译成 `%v %s` 会让日志内容串位
//     （只数"占位符个数"抓不到，必须比**序列**）；
//  3. **代码用到的键必须在两个包里都有** —— 这条才是"后续加语言/加文案要考虑语言包"的
//     真正强制手段：仅比对两个 JSON 互查是不够的（两包同时缺键时互查照样通过）。
//
// 这三条都只在运行期、且只有切到非中文才暴露，构建与中文护栏都发现不了。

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
	cnAiPackRel = "../AiConfig/cn-ai.json"
	enAiPackRel = "../AiConfig/en-ai.json"
)

var (
	verbRe = regexp.MustCompile(`%[-+#0-9.\s]*[a-zA-Z%]`)
	cjkRe  = regexp.MustCompile(`[\x{4e00}-\x{9fff}\x{3400}-\x{4dbf}\x{3000}-\x{303f}\x{ff00}-\x{ffef}]`)
	// 语言键在源码里以两种形态出现：
	//   ① SetDefaultLang.go 的注册：`LangStr("ai.Agent-01", "…")`
	//   ② 日志调用点：`conf.LogOption{LangKey: "ai.Agent-01"}`
	// 两者都要算"代码在用"，否则调用点写了键而没登记就漏检。
	langKeyRe = regexp.MustCompile(`(?:LangStr\(\s*|LangKey:\s*)"([^"]+)"`)
)

func aiPkgFile(rel string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), filepath.FromSlash(rel))
}

// flatAiPack 读语言包并拍平成 "ai.Agent-01" → 文案（保持键序）
func flatAiPack(t *testing.T, rel string) (map[string]string, []string) {
	t.Helper()
	raw, err := os.ReadFile(aiPkgFile(rel))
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

// TestAiLangPackKeyParity 中英两包键集必须完全一致。
func TestAiLangPackKeyParity(t *testing.T) {
	cn, _ := flatAiPack(t, cnAiPackRel)
	en, _ := flatAiPack(t, enAiPackRel)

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
			len(missing), strings.Join(clipAi(missing), "\n"))
	}
	if len(extra) > 0 {
		t.Errorf("英文包多出 %d 个中文包没有的键（键名拼错？）:\n%s",
			len(extra), strings.Join(clipAi(extra), "\n"))
	}
	if len(cn) < 20 {
		t.Fatalf("中文包只解析出 %d 条文案，护栏可能未生效", len(cn))
	}
	t.Logf("语言包键集一致：cn=%d en=%d", len(cn), len(en))
}

// TestAiLangPackHasNoChinese 英文包不得残留中文/全角标点。
func TestAiLangPackHasNoChinese(t *testing.T) {
	en, _ := flatAiPack(t, enAiPackRel)
	var bad []string
	for _, k := range sortedAiKeys(en) {
		if cjkRe.MatchString(en[k]) {
			bad = append(bad, k+" = "+en[k])
		}
	}
	if len(bad) > 0 {
		t.Errorf("英文包有 %d 条仍含中文/全角标点:\n%s", len(bad), strings.Join(clipAi(bad), "\n"))
	}
}

// TestAiLangPackPlaceholdersMatchCn 两包 fmt 动词**序列**逐键一致。
func TestAiLangPackPlaceholdersMatchCn(t *testing.T) {
	cn, _ := flatAiPack(t, cnAiPackRel)
	en, _ := flatAiPack(t, enAiPackRel)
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
			len(bad), strings.Join(clipAi(bad), "\n"))
	}
	t.Logf("占位符序列一致：校验 %d 条", checked)
}

// argsForVerbs 按格式串里的动词序列生成**类型正确**的哑参数，用于真正走通 Sprintf。
//
// 为什么不能用固定的 `"x"`/`"y"`：`%d` 收到 string 会产出 `%!d(string=x)` ——
// 那是"哑参数类型不对"，不是文案有问题，属于测试假阳性。
// 反过来说，只有传对类型，`%!` 才真正意味着**文案自身占位符写错**（如 `%!s(MISSING)`）。
// 注：扫描节点 `confType/lang_pack_test.go` 的同名用例当时传的是字符串哑参，
// 而 `LangStr` 在语言表为空时返回键本身（键里没有 `%`）→ 走了"追加参数"分支，
// 于是**从未真正格式化过语言包文案**，属于假通过；这里一并按同一思路修正。
func argsForVerbs(format string) []any {
	var out []any
	for _, v := range verbRe.FindAllString(format, -1) {
		if v == "%%" {
			continue // 字面量百分号，不消耗参数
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

// TestAiLangPackFormattingIsClean 两包经真实日志解析链路（resolveLogText）
// 用**类型正确**的参数格式化后不得出现 `%!` 噪声。
//
// ⚠️ 必须**先真的加载该语言包**：`resolveLogText` 走 `LangStr(key, key)`，
// 语言表为空时它会返回**键本身**，于是"格式化键"必然产出 `%!(EXTRA ...)` ——
// 那是测试自己的假阳性（第一版就踩了），与文案无关。
func TestAiLangPackFormattingIsClean(t *testing.T) {
	root := aiPkgFile("..") + string(filepath.Separator)
	t.Cleanup(func() { _, _ = LoadLangByCode(root, LangDefaultCode()) })

	for _, c := range []struct{ code, rel string }{{"cn", cnAiPackRel}, {"en", enAiPackRel}} {
		if _, err := LoadLangByCode(root, c.code); err != nil {
			t.Fatalf("加载语言包 %s 失败: %v", c.code, err)
		}
		pack, _ := flatAiPack(t, c.rel)
		checked := 0
		for _, k := range sortedAiKeys(pack) {
			// 先确认取到的是**包里的文案**而不是裸键（否则下面的格式化毫无意义）
			if got := resolveLogText(LogOption{LangKey: k}, ""); got != pack[k] {
				t.Fatalf("%s 的键 %s 未被语言包命中（拿到 %q，说明包不完整）", c.rel, k, got)
			}
			// ① 类型正确 → 不得出现任何 `%!`
			out := resolveLogText(LogOption{LangKey: k}, "", argsForVerbs(pack[k])...)
			if strings.Contains(out, "%!") {
				t.Errorf("%s 的键 %s 占位符自相矛盾: %q", c.rel, k, out)
			}
			// ② 参数不足时不得 panic（日志层对"占位符多于参数"应静默降级）
			_ = resolveLogText(LogOption{LangKey: k}, "")
			checked++
		}
		if checked < 20 {
			t.Fatalf("%s 只解析出 %d 条文案，护栏可能未生效", c.rel, checked)
		}
		t.Logf("%s 格式化护栏通过：%d 条文案", c.rel, checked)
	}
}

// TestAiLangPackCoversCodeKeys **代码里用到的语言键必须同时存在于两个语言包**。
//
// 这是"后续开发必须考虑语言包"的强制手段。只比对两个 JSON 互查是不够的：
// 若某个键在源码里新用、而两个包都没补，互查照样通过 —— 但运行期 `getLang` 查不到该键，
// 于是**把键本身（或中文默认值）写进英文包并刷盘**，英文日志里从此混进中文/裸键。
func TestAiLangPackCoversCodeKeys(t *testing.T) {
	cn, _ := flatAiPack(t, cnAiPackRel)
	en, _ := flatAiPack(t, enAiPackRel)

	// 跳过 `_test.go`：语言键只由生产代码使用，且测试文件的注释/正则里会出现
	// 形如 LangKey: + "键名" 的字面样本，会把自己扫成"缺失的键"。
	root := aiPkgFile("..")
	codeKeys := map[string]string{}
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
		for _, m := range langKeyRe.FindAllStringSubmatch(string(raw), -1) {
			if !strings.HasPrefix(m[1], "ai.") {
				continue // 只关心 AiAgent 自己的键命名空间
			}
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
	if len(codeKeys) < 20 {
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
		t.Errorf("有 %d 个键在代码里使用、但 cn-ai.json 没有:\n%s\n"+
			"新增文案请同时补 confType/SetDefaultLang.go、AiConfig/cn-ai.json、AiConfig/en-ai.json。",
			len(missCn), strings.Join(clipAi(missCn), "\n"))
	}
	if len(missEn) > 0 {
		t.Errorf("有 %d 个键在代码里使用、但 en-ai.json 没有（非中文模式下会显示中文默认值并污染英文包）:\n%s\n"+
			"新增文案请同时补 confType/SetDefaultLang.go、AiConfig/cn-ai.json、AiConfig/en-ai.json。",
			len(missEn), strings.Join(clipAi(missEn), "\n"))
	}
	t.Logf("代码语言键覆盖检查：源码 %d 个键，两包各 %d / %d 条", len(codeKeys), len(cn), len(en))
}

// TestAiLangPackFileResolution 语言代码 → 语言包文件名的解析与防穿越。
// AiAgent 没有历史遗留文件名，直接用 `<code>-ai.json`（不像控制器要保留 zh_CN 别名）。
func TestAiLangPackFileResolution(t *testing.T) {
	cases := []struct{ code, want string }{
		{"cn", "cn-ai.json"},
		{"en", "en-ai.json"},
		{"ja", "ja-ai.json"},
		{"zh_TW", "zh_TW-ai.json"}, // 带地区后缀保留大小写（与 GUI 的 zh-TW.json 口径一致）
		{"pt-BR", "pt-BR-ai.json"},
	}
	for _, c := range cases {
		if got := LangPackFile(c.code); got != c.want {
			t.Errorf("LangPackFile(%q) = %q，期望 %q", c.code, got, c.want)
		}
	}
	if LangPackFile("") != "" {
		t.Errorf("空代码应返回空串（调用方据此回落默认语言）")
	}
	// 语言代码来自 TCP 报文且参与拼路径 → 必须挡住 `../`
	for _, bad := range []string{"", " ", "../etc/passwd", "..\\..\\win", "cn/../en", "a/b", "en.json", strings.Repeat("a", 17)} {
		if IsSafeLangCode(bad) {
			t.Errorf("IsSafeLangCode(%q) 应为 false（防路径穿越）", bad)
		}
	}
	if p := LangPackPath("/root/", "../evil"); !strings.HasPrefix(p, "/root/AiConfig/") {
		t.Errorf("非法代码拼出了越界路径: %q", p)
	}
}

// TestLoadLangByCodeFallsBackWhenPackMissing 目标语言包缺失时必须回落默认语言，
// **而不是造一个空包**：空包随后会被 GetDefaultLang() 写入全部中文默认值并刷盘，
// 等于把英文包变成中文包。
func TestLoadLangByCodeFallsBackWhenPackMissing(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "AiConfig")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "cn-ai.json"), []byte("{\"Probe\":\"中文\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)

	got, err := LoadLangByCode(dir+sep, "ja") // 不存在的语言包
	if err != nil {
		t.Fatalf("LoadLangByCode 失败: %v", err)
	}
	if got != "cn-ai.json" {
		t.Errorf("缺失语言包应回落默认语言，实际加载 %q", got)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "ja-ai.json")); err == nil {
		t.Errorf("缺失语言包**不应**被创建成空包（空包会被中文默认值污染）")
	}
	if got, err := LoadLangByCode(dir+sep, "cn"); err != nil || got != "cn-ai.json" {
		t.Errorf("加载 cn 应得到 cn-ai.json，实际 %q err=%v", got, err)
	}
	if got, err := LoadLangByCode(dir+sep, "../evil"); err != nil || got != "cn-ai.json" {
		t.Errorf("非法代码应回落默认语言，实际 %q err=%v", got, err)
	}
}

// TestLoadLangByCodeEndToEndRealPacks 用仓库里真实的两个语言包跑一遍完整链路：
// 语言代码 → 文件名 → 读取 JSON → 装进全局 map → 日志文案解析。
// 这是"切英文后 AiAgent 日志真的是英文"的最终证据。
// 会改写全局语言表，故用 Cleanup 还原中文包，避免影响同包其它用例。
func TestLoadLangByCodeEndToEndRealPacks(t *testing.T) {
	root := aiPkgFile("..") + string(filepath.Separator)
	t.Cleanup(func() { _, _ = LoadLangByCode(root, LangDefaultCode()) })

	file, err := LoadLangByCode(root, "en")
	if err != nil {
		t.Fatalf("加载英文包失败: %v", err)
	}
	if file != "en-ai.json" {
		t.Fatalf("en 应解析到 en-ai.json，实际 %q", file)
	}
	if got := CurrentLangFile(); got != "en-ai.json" {
		t.Errorf("CurrentLangFile() = %q，期望 en-ai.json", got)
	}
	// 取一条已知文案：必须非中文、非裸键
	got := resolveLogText(LogOption{LangKey: "ai.Agent-10"}, "", "http_request", "{url}")
	if got == "ai.Agent-10" || got == "" {
		t.Fatalf("英文包未命中 ai.Agent-10（键缺失或包没加载）: %q", got)
	}
	if cjkRe.MatchString(got) {
		t.Errorf("英文模式下 ai.Agent-10 仍含中文: %q", got)
	}
	if !strings.Contains(got, "http_request") || !strings.Contains(got, "{url}") {
		t.Errorf("参数未被填充: %q", got)
	}

	// 切回中文：同一条键应为中文
	if _, err := LoadLangByCode(root, "cn"); err != nil {
		t.Fatalf("加载中文包失败: %v", err)
	}
	if got := resolveLogText(LogOption{LangKey: "ai.Agent-10"}, "", "http_request", "{url}"); !cjkRe.MatchString(got) {
		t.Errorf("切回中文后 ai.Agent-10 应为中文，实际 %q", got)
	}
}

func clipAi(ss []string) []string {
	if len(ss) > 25 {
		return append(ss[:25:25], "...(其余省略)")
	}
	return ss
}

func sortedAiKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
