package scanFun

// AutoCrawlBrowser_test.go —— 无头浏览器回退的纯逻辑单测（2026-10-24）
//
// 覆盖"错了会静默造成事故"的部分：
//   - **回退判定矩阵**：GET 失败/3xx/4xx/5xx/200 无链接 HTML 必须回退（反爬与 SPA 站
//     靠它才能爬到），200 有链接/非 HTML 不回退（别浪费渲染预算），浏览器不可用/
//     达上限恒不回退（本机没 Chrome 的节点行为必须与旧版纯 GET 完全一致）；
//   - **代理透传**：任务安全测试代理 → Chrome --proxy-server 取值（socks5h 归一），
//     传错代理等于绕过用户配置的出口，绝不能串；
//   - **合成响应**：状态码/Content-Type 的兜底口径（缺省 200/text/html）。

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newBrowserTestTask 构造带可用（假路径）浏览器引擎的爬取任务
func newBrowserTestTask() *autoCrawlTask {
	return &autoCrawlTask{
		TaskIde:  "t-browser",
		Origins:  map[string]bool{"http://a.com": true},
		knownURL: make(map[string]bool),
		browser:  &autoCrawlBrowser{chromePath: `C:\fake\chrome.exe`, timeout: 5 * time.Second},
	}
}

func TestAutoCrawlShouldFallbackToBrowser(t *testing.T) {
	ct := newBrowserTestTask()

	mustFallback := []struct {
		name      string
		getFailed bool
		status    int
		linkCount int
		isHTMLDoc bool
	}{
		{"GET 失败（反爬拒连/超时）", true, 0, 0, false},
		{"302 跳转链", false, 302, 0, false},
		{"403 反爬", false, 403, 0, false},
		{"404", false, 404, 0, false},
		{"500", false, 500, 0, false},
		{"200 但 HTML 抽不出链接（SPA/JS 渲染）", false, 200, 0, true},
	}
	for _, c := range mustFallback {
		if !ct.shouldFallbackToBrowser(c.getFailed, c.status, c.linkCount, c.isHTMLDoc) {
			t.Errorf("[%s] 应回退无头浏览器，判定为不回退", c.name)
		}
	}

	mustNot := []struct {
		name      string
		getFailed bool
		status    int
		linkCount int
		isHTMLDoc bool
	}{
		{"200 且有链接", false, 200, 5, true},
		{"200 非 HTML（JSON 等）", false, 200, 0, false},
		{"204 无内容且非 HTML", false, 204, 0, false},
	}
	for _, c := range mustNot {
		if ct.shouldFallbackToBrowser(c.getFailed, c.status, c.linkCount, c.isHTMLDoc) {
			t.Errorf("[%s] 不应回退（浪费渲染预算），判定为回退", c.name)
		}
	}
}

func TestAutoCrawlShouldFallback_BrowserUnavailable(t *testing.T) {
	//本机没有 Chrome：所有"该回退"的场景都必须静默按纯 GET 继续（与旧版行为一致）
	noChrome := &autoCrawlTask{
		browser: &autoCrawlBrowser{chromePath: "", timeout: 5 * time.Second},
	}
	if noChrome.shouldFallbackToBrowser(true, 0, 0, false) {
		t.Error("浏览器不可用时不得回退")
	}
	if noChrome.browser.available() {
		t.Error("chromePath 为空时 available() 必须为 false")
	}

	//启动失败被禁用后同样不回退
	disabled := &autoCrawlTask{
		browser: &autoCrawlBrowser{chromePath: `C:\x\chrome.exe`, disabled: true},
	}
	if disabled.shouldFallbackToBrowser(false, 403, 0, false) {
		t.Error("disabled 后不得回退")
	}
}

func TestAutoCrawlShouldFallback_PageCap(t *testing.T) {
	// 2026-10-24（3.797）取消渲染页数上限：browserPages 只作统计，
	// 任意累计页数下都按同一规则回退（GET 失败/≥300/空 HTML 无链接）。
	ct := newBrowserTestTask()
	ct.browserPages = 999999
	if !ct.shouldFallbackToBrowser(true, 0, 0, false) {
		t.Error("取消页数上限后，GET 失败仍必须回退浏览器")
	}
	if !ct.shouldFallbackToBrowser(false, 502, 0, false) {
		t.Error("取消页数上限后，5xx 仍必须回退浏览器")
	}
}

func TestAutoCrawlBrowserProxyFlag(t *testing.T) {
	cases := map[string]string{
		"":                        "",
		"  ":                      "",
		"http://127.0.0.1:8080":   "http://127.0.0.1:8080",
		"socks5://127.0.0.1:1080": "socks5://127.0.0.1:1080",
		//Chrome 不认 socks5h://（远程解析后缀），必须归一为 socks5://
		"socks5h://127.0.0.1:1080": "socks5://127.0.0.1:1080",
		"SOCKS5H://10.0.0.1:1080":  "socks5://10.0.0.1:1080",
	}
	for in, want := range cases {
		if got := autoCrawlBrowserProxyFlag(in); got != want {
			t.Errorf("autoCrawlBrowserProxyFlag(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestAutoCrawlDetectChromePath_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "chrome.exe")
	if err := os.WriteFile(fake, []byte("fake"), 0o644); err != nil {
		t.Fatalf("构造假 chrome 失败: %v", err)
	}
	t.Setenv("TSS_AUTO_CRAWL_CHROME", fake)
	if got := autoCrawlDetectChromePath(); got != fake {
		t.Errorf("环境变量指定的浏览器路径应原样生效, got %q want %q", got, fake)
	}

	//路径不存在：回退自动探测（结果取决于本机，只验证不等于坏路径）
	t.Setenv("TSS_AUTO_CRAWL_CHROME", filepath.Join(dir, "not-exist.exe"))
	if got := autoCrawlDetectChromePath(); got == filepath.Join(dir, "not-exist.exe") {
		t.Error("不存在的路径不得被采用")
	}
}

func TestAutoCrawlSynthResponse(t *testing.T) {
	ct := newBrowserTestTask()

	//状态 0（CDP 事件缺失）兜底 200，Content-Type 缺省 text/html
	resp := ct.synthResponse("http://a.com/x", 0, nil)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("状态 0 应兜底 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/html" {
		t.Errorf("Content-Type 缺省应补 text/html, got %q", ct)
	}

	//真实状态/头原样保留；补 Content-Type 时不得污染调用方传入的 Header
	h := http.Header{}
	h.Set("Server", "nginx")
	resp = ct.synthResponse("http://a.com/x", 403, h)
	if resp.StatusCode != 403 || resp.Header.Get("Server") != "nginx" {
		t.Errorf("真实状态与响应头必须原样保留, got %d %v", resp.StatusCode, resp.Header)
	}
	if h.Get("Content-Type") != "" {
		t.Error("补 Content-Type 必须在副本上补，不得改调用方的 Header")
	}
}

func TestAutoCrawlExtractPageLinks_NonHTMLSkipped(t *testing.T) {
	ct := newBrowserTestTask()
	ct.Origins["http://a.com"] = true
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	links, isHTML := ct.extractPageLinks("http://a.com/api", h, []byte(`{"a":1}`))
	if isHTML || len(links) != 0 {
		t.Errorf("非 HTML 不得解析链接, isHTML=%v links=%v", isHTML, links)
	}

	h.Set("Content-Type", "text/html")
	links, isHTML = ct.extractPageLinks("http://a.com/", h,
		[]byte(`<html><a href="/x.php">x</a><a href="http://evil.com/y">y</a></html>`))
	if !isHTML || len(links) != 1 || links[0] != "http://a.com/x.php" {
		t.Errorf("同源链接应保留、跨源丢弃, got %v", links)
	}
}
