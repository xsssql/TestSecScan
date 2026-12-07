package scanVuln

// versionCompare_test.go —— 版本号比较模版函数护栏（2026-09-20）
//
// 背景：内置 CVE 模版库里有一批"版本区间"判定模版（WordPress 插件 readme.txt 的
// Stable tag、Jenkins 的 X-Jenkins 头、Solr 的 solr-spec-version 等）。它们要判的是
// "目标版本是否落在受影响区间"，而引擎原有的 gt/lt 走 ParseFloat，只能比单个数字：
//   · "1.2.3" 直接解析失败 → 永远 false（漏报）
//   · "1.10.0" 与 "1.9.0" 若按字符串比 → 结论相反（误报）
// 故新增 versionLt/Lte/Gt/Gte/Eq/Compare/InRange 一组函数，本测试锁住三件事：
//   1. 解析：能从带噪声的文本里取出多段版本号（Apache/2.4.49、12.2.1.4.0、Stable tag: 5.7.2）；
//   2. 比较：纯数字逐段比（1.10 > 1.9）、缺段按 0 补齐（2.4 == 2.4.0）；
//   3. 安全取向：版本取不到（空串/纯文本）必须判 false —— 否则每个探测都成误报。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestParseVersionParts 版本号解析：多段、带噪声、段内字母、无版本可解析
func TestParseVersionParts(t *testing.T) {
	cases := []struct {
		in   string
		want []int
		ok   bool
	}{
		{"1.2.3", []int{1, 2, 3}, true},
		{"Apache/2.4.49", []int{2, 4, 49}, true},
		{"nginx/1.21.6 (Ubuntu)", []int{1, 21, 6}, true},
		{"v2.4.49", []int{2, 4, 49}, true},
		{"Stable tag: 5.7.2", []int{5, 7, 2}, true},
		{"12.2.1.4.0", []int{12, 2, 1, 4, 0}, true},
		{"Version 1.2b", []int{1, 2}, true},
		{"2", []int{2}, true},
		{"", nil, false},
		{"no-version-here", nil, false},
	}
	for _, c := range cases {
		got, ok := parseVersionParts(c.in)
		if ok != c.ok {
			t.Fatalf("parseVersionParts(%q) ok=%v，期望 %v", c.in, ok, c.ok)
		}
		if !ok {
			continue
		}
		if len(got) != len(c.want) {
			t.Fatalf("parseVersionParts(%q)=%v，期望 %v", c.in, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("parseVersionParts(%q)=%v，期望 %v", c.in, got, c.want)
			}
		}
	}
}

// TestCompareVersionParts 逐段数字比较 + 缺段补 0
func TestCompareVersionParts(t *testing.T) {
	cmp := func(a, b string) int {
		pa, _ := parseVersionParts(a)
		pb, _ := parseVersionParts(b)
		return compareVersionParts(pa, pb)
	}

	if cmp("1.10.0", "1.9.0") != 1 {
		t.Fatal("1.10.0 应大于 1.9.0（字符串比会得出相反结论，这正是本函数存在的理由）")
	}
	if cmp("2.4", "2.4.0") != 0 {
		t.Fatal("2.4 与 2.4.0 应相等（缺段补 0）")
	}
	if cmp("2.4.48", "2.4.49") != -1 {
		t.Fatal("2.4.48 应小于 2.4.49")
	}
	if cmp("12.2.1.4.0", "12.2.1.3.0") != 1 {
		t.Fatal("12.2.1.4.0 应大于 12.2.1.3.0（WebLogic 风格四段版本）")
	}
	if cmp("1.3.24", "1.3.26") != -1 {
		t.Fatal("1.3.24 应小于 1.3.26")
	}
}

// TestVersionFuncsSafeOnEmpty 版本取不到时必须判 false（不能默认命中）
func TestVersionFuncsSafeOnEmpty(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	// $v 未定义：resolveArg 会原样返回 "$v"，解析不出数字段 → 全部 false
	for _, expr := range []string{
		"{{versionLt:$v:2.4.1}}",
		"{{versionLte:$v:2.4.1}}",
		"{{versionGt:$v:2.4.1}}",
		"{{versionGte:$v:2.4.1}}",
		"{{versionEq:$v:2.4.1}}",
		"{{versionInRange:$v:1.0.0:2.4.1}}",
	} {
		out, err := te.Render(expr, ctx)
		if err != nil {
			t.Fatalf("渲染 %s 失败: %v", expr, err)
		}
		if out != "false" {
			t.Fatalf("%s 在版本缺失时应为 false，实际 %q", expr, out)
		}
	}

	// 空串显式绑定
	ctx.set("v", "")
	if out, _ := te.Render("{{versionLt:$v:2.4.1}}", ctx); out != "false" {
		t.Fatalf("空版本应为 false，实际 %q", out)
	}

	// 正常取值
	ctx.set("v", "2.4.49")
	if out, _ := te.Render("{{versionLt:$v:2.4.1}}", ctx); out != "false" {
		t.Fatalf("2.4.49 不应小于 2.4.1，实际 %q", out)
	}
	if out, _ := te.Render("{{versionGt:$v:2.4.1}}", ctx); out != "true" {
		t.Fatalf("2.4.49 应大于 2.4.1，实际 %q", out)
	}
	if out, _ := te.Render("{{versionInRange:$v:2.4.0:2.4.50}}", ctx); out != "true" {
		t.Fatalf("2.4.49 应落在 [2.4.0, 2.4.50) 内，实际 %q", out)
	}
	if out, _ := te.Render("{{versionCompare:$v:2.4.49}}", ctx); out != "0" {
		t.Fatalf("2.4.49 与自身比较应为 0，实际 %q", out)
	}
}

// TestVersionRangeTemplateEndToEnd 端到端：版本区间模版对"受影响版本"命中、对"已修复版本"不命中
//
// 用本地 httptest 服务模拟插件 readme.txt（Stable tag），复刻内置 CVE 模版库里
// WordPress 插件类模版的判定结构：regex 先确认组件存在，再用 versionLt 判版本区间。
func TestVersionRangeTemplateEndToEnd(t *testing.T) {
	newSrv := func(stableTag string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/wp-content/plugins/duplicator/readme.txt" {
				_, _ = w.Write([]byte("=== Duplicator ===\nContributors: x\nStable tag: " + stableTag + "\n"))
				return
			}
			http.NotFound(w, r)
		}))
	}

	newForm := func() *conf.VulnFormYaml {
		return &conf.VulnFormYaml{
			Name: "Duplicator 路径穿越（版本区间判定）", Enabled: true, Level: "high",
			TestDepth: "single-domain",
			RequestConfigs: []conf.RequestConfig{{
				Method: "GET", Url: "/wp-content/plugins/duplicator/readme.txt",
				Remark: "读取插件 readme.txt 的 Stable tag",
			}},
			MatchRules: []conf.MatchRule{
				{
					MatchType: "regex", ResponseIndex: 0, Target: "body",
					Condition: "match", Content: "(?i)stable tag",
				},
				{
					MatchType: "expr", ResponseIndex: 0, Logic: "and",
					AdditionalParams: "$b={{GetRespBody:0}}\n$v={{regexExtract:$b:(?i)stable tag[^0-9]*([0-9][0-9.]*):1}}",
					Content:          "{{versionLt:$v:1.3.26}} == true",
				},
			},
		}
	}

	// 受影响版本 1.3.24 < 1.3.26 → 命中
	vulnSrv := newSrv("1.3.24")
	defer vulnSrv.Close()
	sc := newLocalScanner(t, vulnSrv, newForm(), 200)
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("受影响版本 1.3.24 应命中（found=%v err=%v）", found, err)
	}

	// 已修复版本 1.3.26 → 不命中
	fixedSrv := newSrv("1.3.26")
	defer fixedSrv.Close()
	sc = newLocalScanner(t, fixedSrv, newForm(), 200)
	if _, found, err := sc.Run(); err != nil || found {
		t.Fatalf("已修复版本 1.3.26 不应命中（found=%v err=%v）", found, err)
	}

	// 插件不存在（404）→ 不命中（避免把"没有这个插件"报成漏洞）
	missingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer missingSrv.Close()
	sc = newLocalScanner(t, missingSrv, newForm(), 200)
	if _, found, err := sc.Run(); err != nil || found {
		t.Fatalf("插件不存在时不应命中（found=%v err=%v）", found, err)
	}
}
