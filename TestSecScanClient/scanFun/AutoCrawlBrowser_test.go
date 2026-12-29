package scanFun

// AutoCrawlBrowser_test.go —— 无头浏览器回退的纯逻辑单测（2026-10-24）
//
// 覆盖"错了会静默造成事故"的部分：
//   - **回退判定矩阵**（2026-12-26 收紧）：GET 失败 / 带已知 JS·访问挑战特征 /
//     多个地址落到高度相似页面 / 200 无链接 HTML 必须回退（反爬与 SPA 站靠它才能爬到），
//     200 有链接 / 非 HTML / 零散的 3xx·404·5xx 不回退（别浪费渲染预算），
//     浏览器不可用恒不回退（本机没 Chrome 的节点行为必须与旧版纯 GET 完全一致）；
//   - **有头/无头缺省**：未接管时回退浏览器必须无头（弹可见窗口 = 用户实测的事故）；
//   - **代理透传**：任务安全测试代理 → Chrome --proxy-server 取值（socks5h 归一），
//     传错代理等于绕过用户配置的出口，绝不能串；
//   - **合成响应**：状态码/Content-Type 的兜底口径（缺省 200/text/html）。

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	//每条用例独立的任务：回退判定带跨页状态（guardSeen），用例之间不能串
	type fbCase struct {
		getFailed bool
		status    int
		linkCount int
		isHTMLDoc bool
		header    http.Header
		body      string
	}
	plain404 := "<html><body><h1>Not Found</h1><p>The page you requested was not found.</p></body></html>"

	mustFallback := []struct {
		name string
		c    fbCase
	}{
		{"GET 失败（反爬拒连/超时）", fbCase{getFailed: true}},
		{"403 且正文带 Cloudflare 挑战特征（首个响应即回退）", fbCase{status: 403,
			body: `<html><head><title>Just a moment...</title></head><body><script>window._cf_chl_opt={cvId:'x'}</script></body></html>`}},
		{"503 且正文带加速乐特征", fbCase{status: 503,
			body: `<script>var x="_jsl_clearance=abc";</script>`}},
		{"403 且正文是「种 Cookie 再跳转」的通用挑战脚本", fbCase{status: 403,
			body: `<html><script>document.cookie="tok=1;path=/";location.href=location.href;</script></html>`}},
		{"200 但 HTML 抽不出链接（SPA/JS 渲染）", fbCase{status: 200, isHTMLDoc: true,
			body: `<html><body><div id="app"></div><script src="/app.js"></script></body></html>`}},
	}
	for _, tc := range mustFallback {
		ct := newBrowserTestTask()
		if !ct.shouldFallbackToBrowser(tc.c.getFailed, tc.c.status, tc.c.linkCount, tc.c.isHTMLDoc, tc.c.header, []byte(tc.c.body)) {
			t.Errorf("[%s] 应回退无头浏览器，判定为不回退", tc.name)
		}
	}

	mustNot := []struct {
		name string
		c    fbCase
	}{
		{"200 且有链接", fbCase{status: 200, linkCount: 5, isHTMLDoc: true}},
		{"200 非 HTML（JSON 等）", fbCase{status: 200}},
		{"204 无内容且非 HTML", fbCase{status: 204}},
		//2026-12-26 收紧：零散的 3xx/4xx/5xx 用浏览器重取结果一样，不再回退
		{"孤立的 302（未构成多页同落点形态）", fbCase{status: 302,
			header: http.Header{"Location": []string{"https://a.com/login?next=/orders"}}, body: "<a href=/login>Moved</a>"}},
		{"孤立的 403（无挑战特征）", fbCase{status: 403, body: "<html><body>Forbidden: insufficient role</body></html>"}},
		{"孤立的 500", fbCase{status: 500, body: "<html><body>nil pointer at handler.go:12</body></html>"}},
		{"404", fbCase{status: 404, body: plain404}},
		//document.cookie + location 但正文是正常业务页（远超挑战页体量）
		{"403 且正文很长的正常业务页（不按通用挑战脚本误判）", fbCase{status: 403,
			body: "<script>document.cookie='a';location.reload()</script>" + strings.Repeat("<p>account profile order history invoice settings</p>", 600)}},
	}
	for _, tc := range mustNot {
		ct := newBrowserTestTask()
		if ct.shouldFallbackToBrowser(tc.c.getFailed, tc.c.status, tc.c.linkCount, tc.c.isHTMLDoc, tc.c.header, []byte(tc.c.body)) {
			t.Errorf("[%s] 不应回退（浪费渲染预算），判定为回退", tc.name)
		}
	}
}

// guardBody 挑战页样式的高相似正文：只在 ray id 上不同，其余词完全一致
func guardBody(ray string) string {
	return `<html><head><title>Access denied</title></head><body>
	<div class="guard-wrapper"><h1>请完成安全验证</h1><p>检测到异常访问，正在校验您的浏览器环境，请稍后重试。</p>
	<span class="ray">` + ray + `</span><ul><li>错误码 403</li><li>站点防护</li></ul>
	<a href="/help">帮助中心</a><a href="/contact">联系我们</a></div></body></html>`
}

func TestAutoCrawlShouldFallback_GuardRepeated(t *testing.T) {
	//未知防护（无特征串）：多个不同地址落到高度相似页面，第 3 个（含当前）起回退
	ct := newBrowserTestTask()
	for i := 1; i < autoCrawlGuardRepeat; i++ {
		if ct.shouldFallbackToBrowser(false, 403, 0, false, nil, []byte(guardBody(fmt.Sprintf("ray-%d", i)))) {
			t.Fatalf("相似页仅出现 %d 次（< %d），不得回退", i, autoCrawlGuardRepeat)
		}
	}
	if !ct.shouldFallbackToBrowser(false, 403, 0, false, nil, []byte(guardBody("ray-final"))) {
		t.Errorf("相似页已出现 %d 次，应回退无头浏览器", autoCrawlGuardRepeat)
	}
	//并入既有指纹后继续累加（不是每次都新建桶）
	if n := len(ct.guardSeen); n != 1 {
		t.Errorf("高度相似的页面应并入同一指纹，实际 %d 个", n)
	}

	//彼此无关的错误页不算「多页同落点」
	ct = newBrowserTestTask()
	variants := []string{
		"<html><body>order service unavailable: redis connection refused</body></html>",
		"<html><body>payment gateway timeout waiting for upstream soap</body></html>",
		"<html><body>inventory database deadlock detected in mysql</body></html>",
	}
	for _, b := range variants {
		if ct.shouldFallbackToBrowser(false, 503, 0, false, nil, []byte(b)) {
			t.Error("内容各不相同的 503 不构成防护形态，不得回退")
		}
	}

	//软 404：多个地址落到同一张 404 页也不回退（浏览器重取仍是 404）
	ct = newBrowserTestTask()
	for i := 0; i < autoCrawlGuardRepeat+1; i++ {
		if ct.shouldFallbackToBrowser(false, 404, 0, false, nil, []byte(guardBody(fmt.Sprintf("n-%d", i)))) {
			t.Error("404/410 即使重复出现也不得回退")
		}
	}
	if len(ct.guardSeen) != 0 {
		t.Error("404 不应登记防护页指纹")
	}

	//3xx：信息量在 Location 路径里；查询参数每请求都变，不能因此判为不相似
	ct = newBrowserTestTask()
	for i := 1; i < autoCrawlGuardRepeat; i++ {
		h := http.Header{"Location": []string{fmt.Sprintf("https://a.com/waf/challenge?token=t%d", i)}}
		if ct.shouldFallbackToBrowser(false, 302, 0, false, h, []byte("<a href=/waf/challenge>Moved</a>")) {
			t.Fatalf("同落点 302 仅出现 %d 次，不得回退", i)
		}
	}
	h := http.Header{"Location": []string{"https://a.com/waf/challenge?token=t99"}}
	if !ct.shouldFallbackToBrowser(false, 302, 0, false, h, []byte("<a href=/waf/challenge>Moved</a>")) {
		t.Error("多个地址都跳到同一挑战落点，应回退无头浏览器")
	}
}

func TestAutoCrawlShouldFallback_BrowserUnavailable(t *testing.T) {
	//本机没有 Chrome：所有"该回退"的场景都必须静默按纯 GET 继续（与旧版行为一致）
	noChrome := &autoCrawlTask{
		browser: &autoCrawlBrowser{chromePath: "", timeout: 5 * time.Second},
	}
	if noChrome.shouldFallbackToBrowser(true, 0, 0, false, nil, nil) {
		t.Error("浏览器不可用时不得回退")
	}
	if noChrome.browser.available() {
		t.Error("chromePath 为空时 available() 必须为 false")
	}

	//启动失败被禁用后同样不回退
	disabled := &autoCrawlTask{
		browser: &autoCrawlBrowser{chromePath: `C:\x\chrome.exe`, disabled: true},
	}
	if disabled.shouldFallbackToBrowser(false, 403, 0, false, nil, []byte(`<script>cf_chl_opt={}</script>`)) {
		t.Error("disabled 后不得回退")
	}
}

func TestAutoCrawlShouldFallback_PageCap(t *testing.T) {
	// 2026-10-24（3.797）取消渲染页数上限：browserPages 只作统计，
	// 任意累计页数下都按同一规则回退（GET 失败/挑战特征/空 HTML 无链接）。
	ct := newBrowserTestTask()
	ct.browserPages = 999999
	if !ct.shouldFallbackToBrowser(true, 0, 0, false, nil, nil) {
		t.Error("取消页数上限后，GET 失败仍必须回退浏览器")
	}
	if !ct.shouldFallbackToBrowser(false, 503, 0, false, nil, []byte(`<script src="/cdn-cgi/challenge-platform/h/b/orchestrate/jsch/v1"></script>`)) {
		t.Error("取消页数上限后，带挑战特征的 5xx 仍必须回退浏览器")
	}
}

// TestAutoCrawlBrowserHeadlessDefault 回退浏览器不得弹可见窗口（2026-12-26）：
// 有头窗口只属于「插件显式接管」，未接管时即使传入零值配置也必须是无头。
func TestAutoCrawlBrowserHeadlessDefault(t *testing.T) {
	if b := newAutoCrawlBrowserOpts("", "", 5*time.Second, autoCrawlTakeoverOpts{}); !b.headless {
		t.Error("未接管（Active=false）时回退浏览器必须无头")
	}
	//接管且 Headless=false：这是插件面板里的**显式**有头选择（缺省无头由插件侧
	//cfgBool("Headless", true) 负责），到了这一层原样尊重
	if b := newAutoCrawlBrowserOpts("", "", 5*time.Second, autoCrawlTakeoverOpts{Active: true, Headless: false}); b.headless {
		t.Error("插件接管显式要求有头窗口时应保持有头")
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
