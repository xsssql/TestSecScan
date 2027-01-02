package scanVuln

// 应用程序错误检测（vuln-000006）精度优化单测（2026-09-08）：
// 强特征单次命中即判定；弱特征需确认条件（≥2个不同弱特征 / 同一弱特征≥3次 / 状态码≥500）；
// PHP 错误标记格式按强特征；危险子串 "tp-" 已移除；URL 尾斜杠归一化。

import (
	"strings"
	"testing"
)

// TestMatchAppError_StrongSignature 强特征单次命中即判定
func TestMatchAppError_StrongSignature(t *testing.T) {
	body := "<html><body>Fatal error: Uncaught Exception in /var/www/index.php</body></html>"
	sig, matched, ctx := matchAppError(body, 200)
	if sig == "" {
		t.Fatal("强特征应命中")
	}
	// matched 为实际命中的强特征文本（大小写保留），且必须是 body 的子串
	if matched == "" || !strings.Contains(strings.ToLower(body), strings.ToLower(matched)) {
		t.Fatalf("matched 应为 body 中的命中文本: %q", matched)
	}
	if !strings.Contains(ctx, matched) {
		t.Fatalf("context 应包含命中文本: ctx=%q matched=%q", ctx, matched)
	}
}

// TestMatchAppError_WeakSingleRejected 单个弱特征 + 200 状态码：不判定（旧版误报场景）
func TestMatchAppError_WeakSingleRejected(t *testing.T) {
	body := "<html><head><title>首页</title></head><body>本站部署于 nginx，如遇 internal server error 请联系我们</body></html>"
	if sig, _, _ := matchAppError(body, 200); sig != "" {
		t.Fatalf("单个弱特征不应判定（误报防护）, got %q", sig)
	}
}

// TestMatchAppError_WeakTwoDistinct 命中 ≥2 个不同弱特征 → 判定
func TestMatchAppError_WeakTwoDistinct(t *testing.T) {
	body := "error report: warning: config missing, see notice: section"
	if sig, _, _ := matchAppError(body, 200); sig == "" {
		t.Fatal("两个不同弱特征应判定")
	}
}

// TestMatchAppError_WeakRepeated 同一弱特征出现 ≥3 次 → 判定
func TestMatchAppError_WeakRepeated(t *testing.T) {
	body := "warning: a warning: b warning: c"
	if sig, _, _ := matchAppError(body, 200); sig == "" {
		t.Fatal("同一弱特征出现 3 次应判定")
	}
}

// TestMatchAppError_ServerErrorStatus 500 状态码 + 单个弱特征 → 判定
func TestMatchAppError_ServerErrorStatus(t *testing.T) {
	// 2026-11-21 换用 "undefined variable"：弱词表已删除 "internal server error"（它就是
	// Apache/Nginx 默认 500 页的自带文案，叠加 ≥500 确认条件后必然误报——见签名表注释）。
	body := "oops, something triggered an undefined variable condition"
	if sig, _, _ := matchAppError(body, 500); sig == "" {
		t.Fatal("500 状态码下单个弱特征应判定")
	}
	if sig, _, _ := matchAppError(body, 200); sig != "" {
		t.Fatalf("200 状态码下单个弱特征不应判定, got %q", sig)
	}
}

// TestMatchAppError_PhpMarkup PHP 错误标记格式（<b>Warning</b> ... on line N）按强特征判定
func TestMatchAppError_PhpMarkup(t *testing.T) {
	body := "<br />\\n<b>Warning</b>:  Undefined variable $x in <b>/var/www/a.php</b> on line <b>12</b><br />"
	sig, matched, _ := matchAppError(body, 200)
	if sig == "" || !strings.Contains(sig, "PHP错误标记") {
		t.Fatalf("PHP 错误标记格式应判定, got %q", sig)
	}
	if !strings.Contains(strings.ToLower(matched), "warning") {
		t.Fatalf("matched 应为命中文本: %q", matched)
	}
}

// TestMatchAppError_TpSubstringRemoved 危险子串 "tp-" 已移除：含 "http-" 的普通文本不再误报
func TestMatchAppError_TpSubstringRemoved(t *testing.T) {
	body := "download from http-files.example.com or use the http-proxy list"
	if sig, _, _ := matchAppError(body, 200); sig != "" {
		t.Fatalf("含 http- 的普通文本不应命中（tp- 子串已移除）, got %q", sig)
	}
}

// TestMatchAppError_CleanHomepage 干净首页（无错误词）不命中
func TestMatchAppError_CleanHomepage(t *testing.T) {
	body := "<!DOCTYPE html><html><head><title>POC 测试站</title></head><body><h1>欢迎</h1><p>内容</p></body></html>"
	if sig, _, _ := matchAppError(body, 200); sig != "" {
		t.Fatalf("干净首页不应命中, got %q", sig)
	}
}

// TestMatchAppError_404PathEchoRejected 404 页回显请求路径不得判为应用错误（t-37d08cac 实测三类误报，2027-01-02）
func TestMatchAppError_404PathEchoRejected(t *testing.T) {
	paths := []string{
		"/data/mysqli_error_trace.php",
		"/thinkphp5-x远程命令执行漏洞分析/",
		"/smarttimeplus/|99F97D9159E5E5154B6415791EF65C43|com.novachron.smarttimeplus.client.DBConn|addProject|java.lang.String/2004016611|java.lang.String/2004016611|java.lang.String/2004016611|java.lang.String/2004016611|x|0|x|password",
	}
	for _, p := range paths {
		body := "<title>404 · 页面不存在</title><style>:root{--bg:#f3f6fc}</style><code class=\"path\">" + p + "</code><div class=\"brand\">TestSecScan</div>"
		if sig, _, _ := matchAppError(body, 404); sig != "" {
			t.Fatalf("404 回显路径不应判定 [%s]: sig=%q", p, sig)
		}
	}
	// 真实报错形态仍须命中
	real := []struct{ body, want string }{
		{"Fatal error: Uncaught mysqli_error(): Couldn't fetch mysqli in /app/db.php on line 3", "mysqli_error("},
		{"ThinkPHP V5.0.24 { 十年磨一剑-为API开发设计的高性能框架 }", "thinkphp v"},
		{"root cause: Caused by: java.lang.IllegalStateException: bad state", "caused by: java"},
	}
	for _, c := range real {
		sig, _, _ := matchAppError(c.body, 500)
		if !strings.EqualFold(sig, c.want) {
			t.Fatalf("真实报错应命中 %q, got %q", c.want, sig)
		}
	}
}

// TestNormalizeVulnURL URL 尾斜杠归一化
func TestNormalizeVulnURL(t *testing.T) {
	cases := map[string]string{
		"https://poc.xsssql.com/":   "https://poc.xsssql.com",
		"https://poc.xsssql.com":    "https://poc.xsssql.com",
		"https://a.com/path/":       "https://a.com/path",
		"https://a.com/path///":     "https://a.com/path",
		"  https://a.com/path/    ": "https://a.com/path",
	}
	for in, want := range cases {
		if got := normalizeVulnURL(in); got != want {
			t.Fatalf("normalizeVulnURL(%q)=%q, want %q", in, got, want)
		}
	}
}

// TestBuildVulnHash_TrailingSlash 尾斜杠不同的两个 URL 的漏洞哈希必须一致（去重合并）
func TestBuildVulnHash_TrailingSlash(t *testing.T) {
	h1 := buildVulnHash("vuln-000006", "GET", "https://poc.xsssql.com", nil, nil)
	h2 := buildVulnHash("vuln-000006", "GET", "https://poc.xsssql.com/", nil, nil)
	if h1 != h2 {
		t.Fatalf("尾斜杠归一化后哈希应一致: %s vs %s", h1, h2)
	}
	// 不同路径仍是不同哈希
	h3 := buildVulnHash("vuln-000006", "GET", "https://poc.xsssql.com/login", nil, nil)
	if h3 == h1 {
		t.Fatal("不同路径的哈希不应相同")
	}
}
