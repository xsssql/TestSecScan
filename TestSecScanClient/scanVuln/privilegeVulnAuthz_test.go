package scanVuln

// privilegeVulnAuthz_test.go 越权访问检测（vuln-000019）护栏（2026-10-16）
//
// 用户口径（原话摘要）：标记了高权限包 + 至少一个低权限包后，把低权限包的 Cookie/Token/Key 等
// 认证方式换到高权限包里请求一次，与高权限自身的响应对比，相似度 > 80% ⇒ 疑似越权；
// **但还要再清空认证请求一次**，若与"换认证"的响应相似度也 > 80% ⇒ 判为误报（无需认证即可访问）；
// 且要排除 js/css 等资源文件。
//
// 本用例钉住 6 件事：
//
//	A. 只由**高权限标记包**驱动：未标记/低权限标记包 → 零请求零命中（否则一个任务会把每对组合重复测 N 遍）；
//	B. 真能检出：低权限会话拿到与高权限相同内容、而清空认证被拒 ⇒ 命中（证据含 3 个数据包）；
//	C. **误报闸门**：无需认证也能拿到同一份内容 ⇒ 不命中（这是用户明确要求的第二条判据）；
//	D. 低权限被正确拦截（内容不同）⇒ 不命中，且**不再多发**清认证那次请求；
//	E. 排除静态资源（.js/.css…）与破坏性方法（DELETE）；
//	F. 阈值可配（模板专项规则 similarity）—— 同一对响应在阈值 99 下不命中、降到 90 命中。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ── 纯函数护栏 ─────────────────────────────────────────────────────────────

func TestAuthzIsStaticResourceURL(t *testing.T) {
	static := []string{
		"/static/app.js", "/a/b/style.CSS", "/img/logo.png?v=2", "/fonts/x.woff2",
		"http://h:8080/js/main.mjs", "/app.js.map", "/media/demo.mp4", "/favicon.ico",
	}
	for _, u := range static {
		if !authzIsStaticResourceURL(u) {
			t.Errorf("静态资源未被排除: %s（用户口径要求排除 js/css 等资源文件）", u)
		}
	}
	dynamic := []string{"/api/user/info", "/admin/list.php?id=1", "/index.html", "/v1/orders", "/jsonp.jsx"}
	for _, u := range dynamic {
		if authzIsStaticResourceURL(u) {
			t.Errorf("动态接口被误判为静态资源: %s", u)
		}
	}
}

func TestIsAuthCredentialHeader(t *testing.T) {
	want := map[string]bool{
		"Cookie": true, "Authorization": true, "X-Auth-Token": true, "X-Api-Key": true,
		"ApiKey": true, "X-Access-Token": true, "Session": true, "x-session-id": true,
		"JWT": true, "Auth": true, "TOKEN": true,
		"X-App-Key": true, "App_Key": true, "X-Custom-Auth-Info": true,
		"Content-Type": false, "Accept": false, "User-Agent": false, "Referer": false,
		"Sec-Fetch-Mode": false, "If-None-Match": false, "Host": false,
		// WebSocket 握手的一次性随机值不是凭据：清掉会让 WS 升级直接失败
		"Sec-WebSocket-Key": false,
	}
	for name, expect := range want {
		if got := isAuthCredentialHeader(name); got != expect {
			t.Errorf("isAuthCredentialHeader(%q) = %v，期望 %v", name, got, expect)
		}
	}
}

func TestAuthzSplitFlowAuth(t *testing.T) {
	flow := &conf.HttpCapturedFlow{RequestHeadersRaw: []byte(strings.Join([]string{
		"Host: t.example.com",
		"User-Agent: tss-test",
		"Cookie: SESSION=high-sess; theme=dark",
		"Authorization: Bearer high-token",
		"X-Trace-Id: abc",
		"",
	}, "\n"))}
	plain, auth, cookie, names := authzSplitFlowAuth(flow)
	if cookie != "SESSION=high-sess; theme=dark" {
		t.Fatalf("Cookie 未单独拆出: %q", cookie)
	}
	if !strings.Contains(auth, "Authorization: Bearer high-token") {
		t.Fatalf("认证头未进 auth 组: %q", auth)
	}
	if strings.Contains(plain, "Authorization") || strings.Contains(plain, "Cookie") {
		t.Fatalf("非认证头文本里混进了认证头: %q", plain)
	}
	if !strings.Contains(plain, "X-Trace-Id: abc") {
		t.Fatalf("非认证头被误删: %q", plain)
	}
	// 头名清单要能作为证据（含 Cookie 这个名字本身）
	if len(names) != 2 {
		t.Fatalf("认证头名清单应为 2 项（Cookie/Authorization），实际 %v", names)
	}
}

// ── 端到端脚手架 ───────────────────────────────────────────────────────────

// authzMarkedFlow 造一个"已标记"的数据包（含认证头）。
// url 对**高权限包**必须是绝对地址（httptest 的 srv.URL + path）——NewScanner 要据此确定扫描目标；
// 低权限包只提供认证头，用相对路径即可。
func authzMarkedFlow(ide, url, cookie, extraHeader string) conf.HttpCapturedFlow {
	headers := "Host: t\nUser-Agent: tss-test\n"
	if cookie != "" {
		headers += "Cookie: " + cookie + "\n"
	}
	if extraHeader != "" {
		headers += extraHeader + "\n"
	}
	return conf.HttpCapturedFlow{
		IdeTraffic:        ide,
		URL:               url,
		Domain:            "",
		Method:            "GET",
		RequestHeadersRaw: []byte(headers),
	}
}

// newAuthzScanner 构造跑 vuln-000019 的本地扫描器（与 builtinCveDetection_test.go 同款脚手架）。
// taskIde 必须每个用例唯一：检测器有任务级去重表（authzTestedHighs），复用任务号会互相干扰。
func newAuthzScanner(t *testing.T, taskIde string, high conf.HttpCapturedFlow, marks map[string]string, lows []conf.HttpCapturedFlow, special []conf.SpecialRule) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde: "vuln-000019", Name: "越权访问（高/低权限会话对比）", Enabled: true, PrivilegeVuln: 1,
			MatchRules: []conf.MatchRule{{SpecialRules: special}},
		},
		Flow:             &high,
		TaskIde:          taskIde,
		UUID:             "uuid-" + taskIde,
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   false,
		SilentReport:     true,
		AuthzMarks:       marks,
		AuthzLowFlows:    lows,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

const authzRichBody = "\n<html><body><h1>Admin Console</h1>" +
	"<table id=\"users\"><tr><td>alice</td><td>admin</td></tr><tr><td>bob</td><td>user</td></tr>" +
	"<tr><td>carol</td><td>auditor</td></tr></table>" +
	"<div class=\"billing\">invoice-2026-0001 total=199.00</div>" +
	"<div class=\"billing\">invoice-2026-0002 total=299.00</div></body></html>\n"

// ── B. 真能检出（低权限可访问 + 无认证被拒）─────────────────────────────────

func TestAuthzDetectsBrokenAccessControl(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		// 该接口**只要有会话**就返回同一份管理数据（不做权限区分）——典型的越权
		if r.Header.Get("Cookie") == "" && r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html><body>403 Forbidden - please login</body></html>"))
			return
		}
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-1", srv.URL+"/admin/console", "SESSION=high-sess", "Authorization: Bearer high-token")
	low := authzMarkedFlow("low-1", "/user/home", "SESSION=low-sess", "Authorization: Bearer low-token")
	sc := newAuthzScanner(t, "authz-hit", high,
		map[string]string{"high-1": "high", "low-1": "low"}, []conf.HttpCapturedFlow{low}, nil)

	packNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("低权限会话拿到与高权限相同内容、且无认证被拒 ⇒ 应判为疑似越权（用户口径第 ① 条）")
	}
	if packNum != 3 {
		t.Fatalf("三个请求（高权限基线 / 换认证 / 清认证）都应发出，实际 %d", packNum)
	}
	if requests != 3 {
		t.Fatalf("目标端应收到 3 个请求，实际 %d", requests)
	}
	d := sc.lastFoundDetail
	if d == nil {
		t.Fatal("命中但未构建漏洞明细")
	}
	if len(d.Requests) != 3 {
		t.Fatalf("命中证据应含 3 个数据包（高权限/换认证/清认证），实际 %d", len(d.Requests))
	}
	if !strings.Contains(d.SensitiveMatchRule, "高权限基线 vs 低权限认证替换") ||
		!strings.Contains(d.SensitiveMatchRule, "无认证") {
		t.Fatalf("判定依据未写明两步判据，实际:\n%s", d.SensitiveMatchRule)
	}
	if !strings.Contains(strings.Join(d.SensitiveKeywords, ","), "相似度") {
		t.Fatalf("命中关键字应包含相似度数值，实际 %v", d.SensitiveKeywords)
	}
	if !strings.Contains(d.SensitiveText, "越权访问") {
		t.Fatalf("命中内容摘要缺失，实际 %q", d.SensitiveText)
	}
}

// ── C. 误报闸门：无需认证也能访问 ⇒ 不上报（用户口径第 ② 条）───────────────

func TestAuthzSuppressesWhenNoAuthAlsoWorks(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		// 完全不做鉴权：任何请求（含无 Cookie）都返回同一份内容
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-2", srv.URL+"/public/report", "SESSION=high-sess", "")
	low := authzMarkedFlow("low-2", "/public/report2", "SESSION=low-sess", "")
	sc := newAuthzScanner(t, "authz-fp", high,
		map[string]string{"high-2": "high", "low-2": "low"}, []conf.HttpCapturedFlow{low}, nil)

	packNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("无认证也能拿到同一份内容 ⇒ 该接口本就不需要权限，必须判为误报不上报（用户口径第 ② 条）")
	}
	if packNum != 3 {
		t.Fatalf("误报判定同样要跑完三步（否则无法证明「无需认证」），实际 %d", packNum)
	}
	if requests != 3 {
		t.Fatalf("目标端应收到 3 个请求，实际 %d", requests)
	}
}

// ── D. 低权限被正确拦截 ⇒ 不命中，且不多发清认证请求 ────────────────────────

func TestAuthzNoHitWhenLowPrivilegeIsBlocked(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if strings.Contains(r.Header.Get("Cookie"), "low-sess") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html><body>403 no permission</body></html>"))
			return
		}
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-3", srv.URL+"/admin/console", "SESSION=high-sess", "")
	low := authzMarkedFlow("low-3", "/user/home", "SESSION=low-sess", "")
	sc := newAuthzScanner(t, "authz-blocked", high,
		map[string]string{"high-3": "high", "low-3": "low"}, []conf.HttpCapturedFlow{low}, nil)

	packNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("低权限被 403 拒绝 ⇒ 不应命中")
	}
	if packNum != 2 {
		t.Fatalf("判定①就失败时不应再发清认证请求（应 2 个包），实际 %d", packNum)
	}
	if requests != 2 {
		t.Fatalf("目标端应收到 2 个请求，实际 %d", requests)
	}
}

// ── A. 只由高权限标记包驱动 ────────────────────────────────────────────────

func TestAuthzOnlyDrivenByHighPrivilegeMark(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	lows := []conf.HttpCapturedFlow{authzMarkedFlow("low-4", "/user/home", "SESSION=low-sess", "")}

	// ① 当前包**未标记**（任务里只标了别人）
	unmarked := authzMarkedFlow("unmarked-1", srv.URL+"/admin/console", "SESSION=x", "")
	sc := newAuthzScanner(t, "authz-unmarked", unmarked, map[string]string{"low-4": "low"}, lows, nil)
	if n, found, _ := sc.Run(); found || n != 0 {
		t.Fatalf("未标记的数据包不应发起任何请求/命中（n=%d found=%v）", n, found)
	}

	// ② 当前包被标为**低权限**（驱动方必须是高权限）
	lowSelf := authzMarkedFlow("low-4", srv.URL+"/user/home", "SESSION=low-sess", "")
	sc2 := newAuthzScanner(t, "authz-lowself", lowSelf,
		map[string]string{"low-4": "low", "high-x": "high"}, lows, nil)
	if n, found, _ := sc2.Run(); found || n != 0 {
		t.Fatalf("低权限标记包不应驱动越权对比（n=%d found=%v）", n, found)
	}

	// ③ 高权限标记包，但任务里**没有低权限包**
	high := authzMarkedFlow("high-4", srv.URL+"/admin/console", "SESSION=high-sess", "")
	sc3 := newAuthzScanner(t, "authz-nolow", high, map[string]string{"high-4": "high"}, nil, nil)
	if n, found, _ := sc3.Run(); found || n != 0 {
		t.Fatalf("没有低权限标记包时不应发起任何请求（n=%d found=%v）", n, found)
	}

	if requests != 0 {
		t.Fatalf("以上三种情形都不该向目标发包，实际收到 %d 个请求", requests)
	}
}

// ── E. 排除静态资源与破坏性方法 ────────────────────────────────────────────

func TestAuthzSkipsStaticResourceAndDelete(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	lows := []conf.HttpCapturedFlow{authzMarkedFlow("low-5", "/user/home", "SESSION=low-sess", "")}

	// ① 高权限包本身是静态资源（.js）
	jsHigh := authzMarkedFlow("high-5", srv.URL+"/static/admin.js", "SESSION=high-sess", "")
	sc := newAuthzScanner(t, "authz-static", jsHigh,
		map[string]string{"high-5": "high", "low-5": "low"}, lows, nil)
	if n, found, _ := sc.Run(); found || n != 0 {
		t.Fatalf("静态资源不得参与越权对比（n=%d found=%v）", n, found)
	}

	// ② DELETE 方法不重放（破坏性）
	del := authzMarkedFlow("high-6", srv.URL+"/admin/user/9", "SESSION=high-sess", "")
	del.Method = "DELETE"
	sc2 := newAuthzScanner(t, "authz-delete", del,
		map[string]string{"high-6": "high", "low-5": "low"}, lows, nil)
	if n, found, _ := sc2.Run(); found || n != 0 {
		t.Fatalf("DELETE 不应被重放（n=%d found=%v）", n, found)
	}

	if requests != 0 {
		t.Fatalf("以上两种情形都不该发包，实际收到 %d 个请求", requests)
	}
}

// ── F. 阈值可配（模板专项规则 similarity）＋ 任务级去重 ─────────────────────

func TestAuthzThresholdConfigurableAndTaskDedupe(t *testing.T) {
	// 目标：同一份内容 + 一个只有低权限会话才会多出来的小尾巴 ⇒ 相似度约 0.9（<99%）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("403"))
			return
		}
		body := authzRichBody
		if strings.Contains(r.Header.Get("Cookie"), "low-sess") {
			body += "<footer>fetched-by-low-session</footer>"
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-7", srv.URL+"/admin/console", "SESSION=high-sess", "")
	low := authzMarkedFlow("low-7", "/user/home", "SESSION=low-sess", "")

	// 阈值 90 ⇒ 实测相似度 0.843 不够，不命中
	strict := []conf.SpecialRule{{"similarity": "90"}}
	sc := newAuthzScanner(t, "authz-thr-strict", high,
		map[string]string{"high-7": "high", "low-7": "low"}, []conf.HttpCapturedFlow{low}, strict)
	if _, found, _ := sc.Run(); found {
		t.Fatal("阈值 90% 时 84% 的相似度不应命中（专项规则 similarity 未生效？）")
	}

	// 阈值 70 ⇒ 命中（两档都与默认 80 不同，证明读的是模板里的专项规则）
	loose := []conf.SpecialRule{{"similarity": "70"}}
	sc2 := newAuthzScanner(t, "authz-thr-loose", high,
		map[string]string{"high-7": "high", "low-7": "low"}, []conf.HttpCapturedFlow{low}, loose)
	if _, found, _ := sc2.Run(); !found {
		t.Fatal("阈值降到 70% 后应命中（专项规则 similarity 未生效？）")
	}

	// 任务级去重：同一任务里同一个高权限包再跑一次 → 零请求（补扫/重跑不重复发包）
	sc3 := newAuthzScanner(t, "authz-thr-loose", high,
		map[string]string{"high-7": "high", "low-7": "low"}, []conf.HttpCapturedFlow{low}, loose)
	if n, found, _ := sc3.Run(); found || n != 0 {
		t.Fatalf("同一任务里同一高权限包应只对比一次（n=%d found=%v）", n, found)
	}
}

// ── 低权限包无认证信息 ⇒ 跳过（换认证无从谈起）─────────────────────────────

func TestAuthzSkipsLowFlowWithoutCredentials(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-8", srv.URL+"/admin/console", "SESSION=high-sess", "")
	lowNoAuth := authzMarkedFlow("low-8", "/user/home", "", "")
	sc := newAuthzScanner(t, "authz-low-noauth", high,
		map[string]string{"high-8": "high", "low-8": "low"}, []conf.HttpCapturedFlow{lowNoAuth}, nil)
	if n, found, _ := sc.Run(); found || n != 0 {
		t.Fatalf("低权限包没有任何认证信息时应跳过（n=%d found=%v）", n, found)
	}
	if requests != 0 {
		t.Fatalf("不该发包，实际收到 %d 个请求", requests)
	}
}

// ── G. 同 URL 去重（用户口径：高低权限 URL 一致 ⇒ 这一对不做越权测试）─────────

func TestAuthzURLKey(t *testing.T) {
	cases := []struct{ domain, url, want string }{
		{"http://h:8080", "/api/user?id=1", "h:8080/api/user?id=1"},
		{"HTTP://H:8080/", "/api/user?id=1", "h:8080/api/user?id=1"},     // scheme/主机大小写与结尾斜杠归一
		{"http://h:8080", "/api/user?id=1#frag", "h:8080/api/user?id=1"}, // fragment 不参与比较
		{"", "http://h/api/user", "h/api/user"},                          // 脏数据：URL 本身是绝对地址
		{"http://h", "/api/user?id=2", "h/api/user?id=2"},                // query 不同 ⇒ 不同键（保留 query 的口径）
		{"", "", ""}, // 两者皆空 ⇒ 空键（调用方按不可比较处理）
	}
	for _, c := range cases {
		if got := authzURLKeyOf(c.domain, c.url); got != c.want {
			t.Errorf("authzURLKeyOf(%q,%q)=%q，期望 %q", c.domain, c.url, got, c.want)
		}
	}
}

// TestAuthzSkipsSameURLLowPacket 同 URL 的低权限包必须被剔除；剩下的不同 URL 低权限包照常对比。
func TestAuthzSkipsSameURLLowPacket(t *testing.T) {
	reqs := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs[r.URL.Path]++
		if r.Header.Get("Cookie") == "" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("403"))
			return
		}
		_, _ = w.Write([]byte(authzRichBody))
	}))
	defer srv.Close()

	high := authzMarkedFlow("high-9", srv.URL+"/admin/console", "SESSION=high-sess", "")

	// ① 只有"同 URL"的低权限包 ⇒ 全部被剔除 ⇒ 零请求（连基线都不发）
	sameURL := authzMarkedFlow("low-9", srv.URL+"/admin/console", "SESSION=low-sess", "")
	sc := newAuthzScanner(t, "authz-sameurl-only", high,
		map[string]string{"high-9": "high", "low-9": "low"}, []conf.HttpCapturedFlow{sameURL}, nil)
	if n, found, _ := sc.Run(); found || n != 0 {
		t.Fatalf("同 URL 的低权限包应被剔除、不发起任何请求（n=%d found=%v）", n, found)
	}
	if len(reqs) != 0 {
		t.Fatalf("目标端不该收到任何请求，实际 %v", reqs)
	}

	// ② 一"同 URL"+一"不同 URL" ⇒ 只对比不同 URL 的那个（3 个包：基线/换认证/清认证）
	other := authzMarkedFlow("low-10", srv.URL+"/user/home", "SESSION=low-sess", "")
	sc2 := newAuthzScanner(t, "authz-sameurl-mixed", high,
		map[string]string{"high-9": "high", "low-9": "low", "low-10": "low"},
		[]conf.HttpCapturedFlow{sameURL, other}, nil)
	n, found, err := sc2.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("不同 URL 的低权限包仍应参与对比并命中")
	}
	if n != 3 {
		t.Fatalf("只应对「不同 URL」那个低权限包跑三步，实际 %d 个包", n)
	}
	// 三个包全部打在**高权限那个 URL** 上（基线/换认证/清认证）；若同 URL 的低权限包没被剔除，
	// 会多出一对（r1+r2）= 5 个包 —— 故这里的总次数就是"同 URL 去重生效"的证据。
	if reqs["/admin/console"] != 3 {
		t.Fatalf("同 URL 的低权限包应被剔除（应只有 3 个包打高权限 URL），实际 %d 次", reqs["/admin/console"])
	}
	if reqs["/user/home"] != 0 {
		t.Fatalf("低权限包的 URL 本身不该被请求（只借用它的认证头），实际 %d 次", reqs["/user/home"])
	}
}
