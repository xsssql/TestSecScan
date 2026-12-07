package scanVuln

// matcherSimilarity_test.go —— 相似度比对（MatchType="similarity"）护栏（2026-10-22）
//
// 用户诉求（vuln-go-1811 场景）：同一个接口配两个请求包——正常访问（不带绕过协议头）
// 与绕过访问（带 XFF / X-Client-IP 等头）——对比两个响应包的相似度，要求"相似度小于 30%"
// 才判定绕过生效。此前匹配器只有 text/regex/hex/status/expr/time/oob，做不到两包互比。
//
// 断言重点：
//  1. 阈值写法兼容 "30" / "30%" / "0.3"；非法值不判定（绝不拿 0 当阈值恒命中）；
//  2. 除长度差异很大时走快速排除，相似度必须落在 0~100；
//  3. 端到端：403 页 vs 业务页 ⇒ similarity_lt 命中；两包同一页 ⇒ similarity_gt 命中、
//     similarity_lt 不命中；判定留痕带上"包序号 + 实测相似度 + 阈值"。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestSimilarityThresholdPct(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"30", 30, true},
		{"30%", 30, true},
		{" 30 % ", 30, true},
		{"0.3", 30, true}, // 带小数点且 ≤1：按比例解释
		{"0", 0, true},    // 0% 合法（"必须完全相同"）
		{"100", 100, true},
		{"100%", 100, true},
		{"1", 1, true}, // 无小数点：按百分比 1%（不是 100%）
		{"", 0, false},
		{"abc", 0, false},
		{"-1", 0, false},
		{"101", 0, false},
		{"nan", 0, false},
		{"inf", 0, false},
	}
	for _, c := range cases {
		got, ok := similarityThresholdPct(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Fatalf("similarityThresholdPct(%q) = (%v,%v)，期望 (%v,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestSimilarityPct(t *testing.T) {
	if got := similarityPct([]byte("same-page"), []byte("same-page")); got != 100 {
		t.Fatalf("完全相同的响应应得 100%%，实际 %.1f", got)
	}
	if got := similarityPct(nil, nil); got != 100 {
		t.Fatalf("两个空响应应视为相同（100%%），实际 %.1f", got)
	}
	if got := similarityPct(nil, []byte("non-empty")); got != 0 {
		t.Fatalf("空 vs 非空应为 0%%，实际 %.1f", got)
	}

	// 长度悬殊（403 小页 vs 业务大页）：快速排除分支必须给出低相似度
	small := []byte(`<html><body>403 Forbidden</body></html>`)
	large := []byte(`<html><body>` + strings.Repeat(`<div class="admin-row">user</div>`, 200) + `</body></html>`)
	if got := similarityPct(small, large); got >= 30 {
		t.Fatalf("403 小页 vs 业务大页的相似度应远低于 30%%，实际 %.1f", got)
	}

	// 同一模板、仅动态 token 不同：相似度应仍然很高
	a := []byte(`<html><body><h1>后台</h1><input name="csrf" value="aaaaaaaa">` + strings.Repeat("<p>menu item</p>", 50) + `</body></html>`)
	b := []byte(`<html><body><h1>后台</h1><input name="csrf" value="bbbbbbbb">` + strings.Repeat("<p>menu item</p>", 50) + `</body></html>`)
	if got := similarityPct(a, b); got <= 80 {
		t.Fatalf("同模板仅 token 不同的页面相似度应 >80%%，实际 %.1f", got)
	}
}

// similarityTestServer 正常请求返回 403 小页，带 XFF 的绕过请求返回业务大页。
func similarityTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") == "127.0.0.1" {
			w.WriteHeader(http.StatusOK)
			// 1KB 业务页：与 403 小页长度悬殊，且内容完全不同
			_, _ = w.Write([]byte(`<html><head><title>Admin Console</title></head><body>` +
				strings.Repeat(`<div class="admin-menu"><a href="/admin/user">用户管理</a></div>`, 20) +
				`</body></html>`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<html><head><title>403 Forbidden</title></head><body><h1>Forbidden</h1></body></html>`))
	}))
}

func similarityTestForm(condition, threshold string) *conf.VulnFormYaml {
	return &conf.VulnFormYaml{
		Name:    "相似度比对",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/admin", Remark: "正常访问（基线包）"},
			{Method: "GET", Url: "/admin", Headers: "X-Forwarded-For: 127.0.0.1", Remark: "伪造 XFF 绕过"},
		},
		MatchRules: []conf.MatchRule{
			{
				MatchType:     "similarity",
				ResponseIndex: 1, // 判定包：绕过请求
				BaselineIndex: 0, // 基线包：正常请求
				Target:        "body",
				Condition:     condition,
				Content:       threshold,
			},
		},
	}
}

func TestSimilarityRuleHitWhenResponsesDiffer(t *testing.T) {
	srv := similarityTestServer(t)
	defer srv.Close()

	sc := newLocalScanner(t, srv, similarityTestForm("similarity_lt", "30"), 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found {
		t.Fatal("403 页 vs 业务页相似度应 <30%，similarity_lt 应命中")
	}
	if len(sc.matchEvidence) != 1 {
		t.Fatalf("应有 1 条判定留痕，实际 %d", len(sc.matchEvidence))
	}
	ev := sc.matchEvidence[0]
	if !ev.Hit || ev.MatchType != "similarity" || ev.Condition != "similarity_lt" {
		t.Fatalf("留痕字段不对: %+v", ev)
	}
	if ev.HitResponseIndex != 1 {
		t.Fatalf("判定包应是第 2 个包（索引 1），实际 %d", ev.HitResponseIndex)
	}
	if !strings.Contains(ev.Evidence, "% <") || !strings.Contains(ev.Evidence, "#2 vs #1") {
		t.Fatalf("证据应包含包序号与\"实测 < 阈值\"，实际 %q", ev.Evidence)
	}
}

func TestSimilarityRuleDirection(t *testing.T) {
	srv := similarityTestServer(t)
	defer srv.Close()

	// 两包差异很大时，similarity_gt 30 不应命中
	sc := newLocalScanner(t, srv, similarityTestForm("similarity_gt", "30"), 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if found {
		t.Fatal("两包差异很大时 similarity_gt 30 不应命中")
	}
}

func TestSimilarityRuleSamePage(t *testing.T) {
	// 两个请求返回同一页：访问控制压根没生效 ⇒ 相似度接近 100%
	const page = `<html><head><title>Welcome</title></head><body><h1>Home</h1></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, similarityTestForm("similarity_lt", "30"), 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if found {
		t.Fatal("两包同一页（相似度≈100%）时 similarity_lt 30 不应命中，否则会把\"没做访问控制\"误报成绕过")
	}

	sc2 := newLocalScanner(t, srv, similarityTestForm("similarity_gt", "30"), 0)
	_, found2, err := sc2.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found2 {
		t.Fatal("两包同一页时 similarity_gt 30 应命中")
	}
}

func TestSimilarityRuleInvalidThresholdNoHit(t *testing.T) {
	srv := similarityTestServer(t)
	defer srv.Close()

	// 阈值空/非数字 ⇒ 不判定（不能把 0 当阈值导致"相似度<0"恒不命中或反向恒命中）
	for _, bad := range []string{"", "abc", "-5", "101"} {
		sc := newLocalScanner(t, srv, similarityTestForm("similarity_lt", bad), 0)
		_, found, err := sc.Run()
		if err != nil {
			t.Fatalf("扫描出错: %v", err)
		}
		if found {
			t.Fatalf("阈值 %q 非法时不应命中", bad)
		}
	}
}

// TestSimilarityEvidenceMirror 证据格式固定（GUI 直接展示，不经语言包翻译）
func TestSimilarityEvidenceMirror(t *testing.T) {
	res := ruleMatchResult{
		Hit:              true,
		Evidence:         fmt.Sprintf("#%d vs #%d: %.1f%% %s %.1f%%", 2, 1, 12.3, "<", 30.0),
		HitResponseIndex: 1,
	}
	if res.Evidence != "#2 vs #1: 12.3% < 30.0%" {
		t.Fatalf("证据格式变化会影响 GUI 可读性: %q", res.Evidence)
	}
}
