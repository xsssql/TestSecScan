package scanfilter

import (
	"strings"
	"testing"
)

// ── 链接抽取 ──────────────────────────────────────────────────────────────

// TestExtractLinksBasic 从 HTML 里抽出 <a href> 与 <form action>，解析相对地址、还原锚文本。
func TestExtractLinksBasic(t *testing.T) {
	html := `<html><body>
	<a href="/admin/clearCache">清除缓存</a>
	<a class="btn" href='/admin/delUser?id=1'>删 除</a>
	<a href="https://other.com/x">外部</a>
	<a href="javascript:void(0)">脚本</a>
	<a href="#top">锚点</a>
	<form action="/admin/doImport" method="post"><input type="submit" value="导入"></form>
	<a href=""><span>空</span></a>
	</body></html>`

	links := ExtractLinks(html, "http://a.com/admin/index")
	got := map[string]string{}
	for _, l := range links {
		got[l.URL] = l.Text
	}
	want := map[string]string{
		"http://a.com/admin/clearCache":   "清除缓存",
		"http://a.com/admin/delUser?id=1": "删 除",
		"https://other.com/x":             "外部",
		"http://a.com/admin/doImport":     "",
	}
	for url, text := range want {
		if _, ok := got[url]; !ok {
			t.Errorf("应抽出链接 %s，实际抽出: %v", url, got)
			continue
		}
		if text != "" && got[url] != text {
			t.Errorf("链接 %s 的锚文本应为 %q，实际 %q", url, text, got[url])
		}
	}
	// javascript: / #锚点 / 空 href 都不应被当成链接
	for _, bad := range []string{"javascript:void(0)", "#top", ""} {
		for url := range got {
			if strings.Contains(url, bad) && bad != "" {
				t.Errorf("不应抽出 %s（来自 %q）", url, bad)
			}
		}
	}
}

// TestExtractLinksCleanText 锚文本要清干净：去标签、规整空白并截断。
//
// 关键改进（2026-09-21 换真 HTML 解析后）：`<b>清</b>除` 会拼成连续的"清除"，
// 于是"清除"这个关键词能命中——旧的正则实现把标签替换成空格，得到"清 除"，反而漏判。
func TestExtractLinksCleanText(t *testing.T) {
	html := `<a href="/a"><b>清</b>除&nbsp;缓存   <script>x()</script></a>`
	links := ExtractLinks(html, "http://a.com/")
	if len(links) != 1 {
		t.Fatalf("应抽出 1 条链接，实际 %d 条", len(links))
	}
	if links[0].Text != "清除 缓存" {
		t.Fatalf("锚文本清洗结果异常: %q", links[0].Text)
	}
	if !strings.Contains(links[0].Text, "清除") {
		t.Fatalf("跨标签的锚文本应拼成连续词以便关键词命中: %q", links[0].Text)
	}
	long := `<a href="/b">` + strings.Repeat("字", 300) + `</a>`
	if l := ExtractLinks(long, "http://a.com/"); len(l) != 1 || len(l[0].Text) > 130 {
		t.Fatalf("超长锚文本应被截断，实际长度 %d", len(l[0].Text))
	}
}

// TestExtractLinksMoreTagSources 真 HTML 解析要覆盖"会把浏览器带到接口上"的全部标签源。
func TestExtractLinksMoreTagSources(t *testing.T) {
	html := `<html><head><base href="/app/"></head><body>
	  <area href="hotArea" alt="热区">
	  <iframe src="/embed/inner"></iframe>
	  <form action="submitForm" method="post">
	    <button type="submit" formaction="btnAction">清除缓存</button>
	    <input type="submit" formaction="inputAction" value="导入数据">
	  </form>
	</body></html>`
	links := ExtractLinks(html, "http://a.com/admin/index")
	got := map[string]string{}
	for _, l := range links {
		got[l.URL] = l.Text
	}
	// <base href="/app/"> 生效：相对路径按 /app/ 解析。
	// form 的文本取表单内全部文字（含按钮文案）——这正是关键词"清除"要能命中的地方。
	want := map[string]string{
		"http://a.com/app/hotArea":     "热区",
		"http://a.com/embed/inner":     "",
		"http://a.com/app/submitForm":  "清除缓存",
		"http://a.com/app/btnAction":   "清除缓存",
		"http://a.com/app/inputAction": "导入数据",
	}
	for url, text := range want {
		gotText, ok := got[url]
		if !ok {
			t.Errorf("应抽出 %s（<base> 已生效），实际: %v", url, got)
			continue
		}
		if !strings.Contains(gotText, text) {
			t.Errorf("%s 的文本应包含 %q，实际 %q", url, text, gotText)
		}
	}
}

// TestExtractLinksInlineScript HTML 内联脚本里的接口路径也要抽（SPA 按钮的 onclick 写法）。
func TestExtractLinksInlineScript(t *testing.T) {
	html := `<html><body>
	  <button onclick="doClear()">清除缓存</button>
	  <script>
	    function doClear(){ fetch('/sys/doTask?id=9', {method:'POST'}) }
	    function goEdit(){ location.href = '/user/edit?id=3' }
	  </script>
	</body></html>`
	links := ExtractLinks(html, "http://a.com/admin/index")
	got := map[string]bool{}
	for _, l := range links {
		got[l.URL] = true
	}
	for _, want := range []string{"http://a.com/sys/doTask?id=9", "http://a.com/user/edit?id=3"} {
		if !got[want] {
			t.Errorf("内联脚本里的接口路径应被抽出: %s（实际 %v）", want, got)
		}
	}
}

// TestExtractScriptLinks 纯 JS 文本里的接口路径抽取（含标签上下文与 method 标注）。
func TestExtractScriptLinks(t *testing.T) {
	js := `
	  var routes = {label:"清除缓存", url:"/sys/doTask"};
	  fetch('/api/avatar', {method:'POST'});
	  axios.get('/api/user/list');
	  xhr.open('DELETE', '/api/order/9');
	  window.open('/help/index.html');
	  location.replace('/login?next=%2F');
	`
	links := ExtractScriptLinks(js, "http://a.com/js/app.js")
	got := map[string]Link{}
	for _, l := range links {
		got[l.URL] = l
	}
	for _, want := range []string{
		"http://a.com/sys/doTask", "http://a.com/api/avatar", "http://a.com/api/user/list",
		"http://a.com/api/order/9", "http://a.com/help/index.html", "http://a.com/login?next=%2F",
	} {
		if _, ok := got[want]; !ok {
			t.Errorf("应抽出 %s，实际 %v", want, keysOf(got))
		}
	}
	// 标签上下文：url 紧邻的 label 文案要带进来，关键词才有机会命中
	if l, ok := got["http://a.com/sys/doTask"]; ok {
		if !strings.Contains(l.Text, "清除缓存") {
			t.Errorf("URL 紧邻的标签文案应作为上下文文本: %q", l.Text)
		}
	}
	// method 标注（仅日志用）：fetch 的 method 在 URL 之后，XHR 的写方法在前面
	if l, ok := got["http://a.com/api/avatar"]; ok && l.Method != "POST" {
		t.Errorf("fetch 的 method 应被标注为 POST，实际 %q", l.Method)
	}
}

// TestIsScriptResponse 判断一条响应是不是 JS（决定走脚本抽取器还是 HTML 解析器）。
func TestIsScriptResponse(t *testing.T) {
	cases := []struct {
		url, headers string
		want         bool
	}{
		{"http://a.com/js/app.js", "", true},
		{"http://a.com/js/app.mjs?v=1", "", true},
		{"http://a.com/x", "Content-Type: application/javascript; charset=utf-8", true},
		{"http://a.com/x", "Content-Type: text/ecmascript", true},
		{"http://a.com/index.html", "Content-Type: text/html", false},
		{"http://a.com/api/list", "Content-Type: application/json", false},
	}
	for _, c := range cases {
		if got := IsScriptResponse(c.url, c.headers); got != c.want {
			t.Errorf("IsScriptResponse(%q,%q) = %v，期望 %v", c.url, c.headers, got, c.want)
		}
	}
}

// TestFilterFlowsScriptBundleAsLinkSource 被动流量里抓到的 JS 文件也要当"链接来源"。
//
// 场景：SPA 的接口路径几乎只出现在 JS bundle 里（HTML 一条链接都没有）。bundle 里
// `{label:"清除缓存", url:"/sys/doTask"}` 这种写法一旦被抽出来，就能把任务里同族的
// 接口一并剔出扫描目标。
func TestFilterFlowsScriptBundleAsLinkSource(t *testing.T) {
	cfg := Default()
	bundle := `var m={label:"清除缓存",url:"/sys/doTask"};function a(){fetch('/api/gw?op=1')}`
	flows := []FlowInput{
		{Ide: "js", Kind: "http", URL: "http://a.com/js/app.js", Method: "GET",
			ResponseHeaders: "HTTP/1.1 200 OK\r\nContent-Type: application/javascript\r\n", ResponseBody: bundle},
		{Ide: "t", Kind: "http", URL: "http://a.com/sys/doTask?id=9", Method: "GET"},
		{Ide: "keep", Kind: "http", URL: "http://a.com/api/list", Method: "GET"},
	}
	res := FilterFlows(cfg, flows)
	if _, ok := res.Drop["t"]; !ok {
		t.Fatalf("JS bundle 里枚举出的写链接目标应被剔除，实际: %v", res.Drop)
	}
	if _, ok := res.Drop["keep"]; ok {
		t.Errorf("无关链接不应被剔除，原因: %s", res.Drop["keep"])
	}
}

// keysOf 取 map 的键（仅用于测试报错信息，顺序无关）。
func keysOf(m map[string]Link) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestNormalizeAndSimilarLink 归一化与"相似链接"判定规则。
func TestNormalizeAndSimilarLink(t *testing.T) {
	norm := []struct{ in, want string }{
		{"http://A.com/admin/clearCache/?x=1#f", "http://a.com/admin/clearCache"},
		{"https://a.com//admin///x/", "https://a.com/admin/x"},
		{"http://a.com", "http://a.com/"},
		{"javascript:void(0)", ""},
		{"not a url", ""},
	}
	for _, c := range norm {
		if got := NormalizeLink(c.in); got != c.want {
			t.Errorf("NormalizeLink(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}

	similar := [][2]string{
		{"http://a.com/admin/clearCache", "http://a.com/admin/clearCache?x=1"}, // 同路径
		{"http://a.com/admin/clearCache", "http://b.com/admin/clearCache"},     // 跨 host 同路径
		{"http://a.com/admin/clearCache", "http://a.com/api/v2/clearCache"},    // 同末段
		{"http://a.com/admin/clear", "http://a.com/admin/clear/all"},           // 路径段连续子序列
		{"http://a.com/admin/clear/all", "http://a.com/admin/clear"},           // 反向同样成立
	}
	for _, c := range similar {
		if !SimilarLink(c[0], c[1]) {
			t.Errorf("%q 与 %q 应判为相似", c[0], c[1])
		}
	}
	notSimilar := [][2]string{
		{"http://a.com/admin/userList", "http://a.com/admin/clearCache"},
		{"http://a.com/admin/list", "http://a.com/admin/listAll"}, // 末段不同（list vs listall）
		{"http://a.com/a/b", "http://a.com/c/d"},
	}
	for _, c := range notSimilar {
		if SimilarLink(c[0], c[1]) {
			t.Errorf("%q 与 %q 不应判为相似", c[0], c[1])
		}
	}
}

// ── 任务级过滤 ────────────────────────────────────────────────────────────

// TestFilterFlowsPerFlowMatch 逐包判定：请求 URL 命中写关键词的包被剔除。
func TestFilterFlowsPerFlowMatch(t *testing.T) {
	cfg := Default()
	flows := []FlowInput{
		{Ide: "f1", Kind: "http", URL: "http://a.com/api/deleteUser", Method: "POST"},
		{Ide: "f2", Kind: "http", URL: "http://a.com/api/userList", Method: "GET"},
	}
	res := FilterFlows(cfg, flows)
	if _, ok := res.Drop["f1"]; !ok {
		t.Fatal("写操作 URL 的包应被剔除")
	}
	if _, ok := res.Drop["f2"]; ok {
		t.Fatalf("只读 URL 不应被剔除，原因: %s", res.Drop["f2"])
	}
}

// TestFilterFlowsDropsUploadPocTarget 上传类目标必须整批剔除。
//
// 这正是用户提出的核心场景：上传点若留在扫描目标里，XSS/SQLi 等每个 POC 都会往它上传一遍，
// 一次任务可能上传几千个文件——必须"根本不出现在扫描目标里"，而不是发包时逐个拦。
func TestFilterFlowsDropsUploadPocTarget(t *testing.T) {
	cfg := Default()
	flows := []FlowInput{
		{
			Ide: "up1", Kind: "http", URL: "http://a.com/api/profile/avatar", Method: "POST",
			RequestHeaders: "Content-Type: multipart/form-data; boundary=----x",
			RequestBody:    "------x\r\nContent-Disposition: form-data; name=\"f\"; filename=\"a.txt\"\r\n\r\ndata\r\n------x--",
		},
		{Ide: "up2", Kind: "http", URL: "http://a.com/api/fileUpload", Method: "POST"},
		{Ide: "up3", Kind: "http", URL: "http://a.com/api/user/info", Method: "GET"},
	}
	res := FilterFlows(cfg, flows)
	for _, ide := range []string{"up1", "up2"} {
		if _, ok := res.Drop[ide]; !ok {
			t.Errorf("%s 是上传包，应被剔除", ide)
		}
	}
	if _, ok := res.Drop["up3"]; ok {
		t.Error("只读包不应被剔除")
	}
}

// TestFilterFlowsResponseTarget 规则可以只看响应包（响应体/响应头），供用户自建规则使用。
func TestFilterFlowsResponseTarget(t *testing.T) {
	cfg := Config{Enabled: true, Rules: []Rule{
		{Id: "r-body", Enabled: true, Target: TargetResponse, MatchType: MatchRegex,
			Pattern: `(?i)internal server error`, Action: ActionSkip},
		{Id: "r-head", Enabled: true, Target: TargetResponseHeader, MatchType: MatchContains,
			Pattern: "X-Powered-By: Struts", Action: ActionSkip},
	}}
	flows := []FlowInput{
		{Ide: "a", URL: "http://a.com/x", ResponseBody: "Oops: Internal Server Error"},
		{Ide: "b", URL: "http://a.com/y", ResponseHeaders: "Server: nginx\r\nX-Powered-By: Struts2\r\n"},
		{Ide: "c", URL: "http://a.com/z", ResponseBody: "all good"},
	}
	res := FilterFlows(cfg, flows)
	if len(res.Drop) != 2 {
		t.Fatalf("应剔除 2 个包，实际 %d: %v", len(res.Drop), res.Drop)
	}
	if _, ok := res.Drop["c"]; ok {
		t.Error("正常响应不应被剔除")
	}
}

// TestFilterFlowsLinkEnumeration 写链接枚举 + 相似链接扩散（用户点名的核心场景）。
//
// 场景：被动流量里有一个后台首页，HTML 上有个"清除缓存"按钮，它的 href 里没有任何
// 写关键词（/sys/doTask?id=9）。只看请求 URL 的规则发现不了；必须读响应包、按锚文本
// 判定危险，再把整个任务里与它相似的链接一起剔出。
func TestFilterFlowsLinkEnumeration(t *testing.T) {
	cfg := Default()
	page := `<html><body>
	  <a href="/admin/userList">用户列表</a>
	  <a href="/sys/doTask?id=9" class="btn">清除缓存</a>
	</body></html>`
	flows := []FlowInput{
		{Ide: "page", Kind: "http", URL: "http://a.com/admin/index", Method: "GET",
			ResponseHeaders: "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n", ResponseBody: page},
		{Ide: "hit-exact", Kind: "http", URL: "http://a.com/sys/doTask?id=9", Method: "GET"},
		{Ide: "hit-similar", Kind: "http", URL: "http://a.com/sys/doTask/now", Method: "GET"},
		{Ide: "keep", Kind: "http", URL: "http://a.com/admin/userList", Method: "GET"},
	}
	res := FilterFlows(cfg, flows)

	if _, ok := res.Drop["page"]; ok {
		t.Errorf("含按钮的页面本身是只读页面，不该被剔除（原因 %s）", res.Drop["page"])
	}
	for _, ide := range []string{"hit-exact", "hit-similar"} {
		if _, ok := res.Drop[ide]; !ok {
			t.Errorf("%s 与枚举出的写链接相似，应被剔除", ide)
		} else if !strings.HasPrefix(res.Drop[ide], "link: ") {
			t.Errorf("%s 的剔除原因应来自链接枚举，实际 %q", ide, res.Drop[ide])
		}
	}
	if _, ok := res.Drop["keep"]; ok {
		t.Errorf("不相干的链接不应被剔除，原因: %s", res.Drop["keep"])
	}
	// 枚举结果要留痕，便于用户排查"为什么这个地址没被扫"
	if len(res.Links) == 0 || !strings.Contains(res.Links[0].URL, "/sys/doTask") {
		t.Fatalf("应记录枚举到的写链接，实际: %+v", res.Links)
	}
	if res.Links[0].Rule == "" || res.Links[0].Text == "" {
		t.Fatalf("枚举结果应带规则 Id 与锚文本: %+v", res.Links[0])
	}
}

// TestFilterFlowsEnglishLinkEnumeration 英文界面同样要能枚举（锚文本 Delete / Clear Cache）。
func TestFilterFlowsEnglishLinkEnumeration(t *testing.T) {
	cfg := Default()
	page := `<html><body><a href="/x/task?a=1">Clear Cache</a></body></html>`
	flows := []FlowInput{
		{Ide: "page", URL: "http://a.com/home", ResponseBody: page},
		{Ide: "target", URL: "http://a.com/x/task?a=1"},
	}
	res := FilterFlows(cfg, flows)
	if _, ok := res.Drop["target"]; !ok {
		t.Fatal("英文锚文本枚举出的写链接目标应被剔除")
	}
}

// TestFilterFlowsNoRulesPassThrough 无规则（总开关关闭 / 规则为空）时一律不剔除。
func TestFilterFlowsNoRulesPassThrough(t *testing.T) {
	flows := []FlowInput{
		{Ide: "a", URL: "http://a.com/delete", ResponseBody: `<a href="/clear">清除</a>`},
	}
	for _, cfg := range []Config{{}, Empty(), {Enabled: false, Rules: DefaultRules()}} {
		if res := FilterFlows(cfg, flows); res.Dropped() {
			t.Fatalf("无规则时必须放行，实际剔除: %v", res.Drop)
		}
	}
}

// TestFilterFlowsLinkRuleOnlyTaskLevel 写链接枚举规则只在任务级生效，不参与逐请求门禁。
//
// 逐请求门禁没有响应包、也没有"整个任务的链接表"，让它命中会造成语义漂移
// （例如 /clear 被 URL 规则拦是合理的，但被"链接枚举"规则拦就莫名其妙）。
func TestFilterFlowsLinkRuleOnlyTaskLevel(t *testing.T) {
	cfg := Config{Enabled: true, Rules: []Rule{{
		Id: "l1", Enabled: true, Target: TargetResponse, MatchType: MatchLink,
		Pattern: "clear", Action: ActionSkip,
	}}}
	if _, blocked := Blocked(cfg, Ctx{URL: "http://a.com/clear"}); blocked {
		t.Fatal("写链接枚举规则不得参与逐请求门禁")
	}
	// 任务级仍然生效
	res := FilterFlows(cfg, []FlowInput{
		{Ide: "p", URL: "http://a.com/home", ResponseBody: `<a href="/clear">清除</a>`},
		{Ide: "t", URL: "http://a.com/clear"},
	})
	if _, ok := res.Drop["t"]; !ok {
		t.Fatal("任务级过滤里写链接枚举必须生效")
	}
}

// TestNormalizeKeepsResponseTargetAndLink 规范化不得把新目标/新匹配方式折叠掉。
func TestNormalizeKeepsResponseTargetAndLink(t *testing.T) {
	c := Config{Enabled: true, Rules: []Rule{
		{Id: "a", Target: TargetResponse, MatchType: MatchRegex, Pattern: "x", Action: ActionSkip},
		{Id: "b", Target: TargetResponseHeader, MatchType: MatchContains, Pattern: "y", Action: ActionSkip},
		{Id: "c", Target: TargetResponse, MatchType: MatchLink, Pattern: "clear|删除", Action: ActionSkip},
	}}
	Normalize(&c)
	if len(c.Rules) != 3 {
		t.Fatalf("三条规则都应保留，实际 %d 条: %+v", len(c.Rules), c.Rules)
	}
	byId := map[string]Rule{}
	for _, r := range c.Rules {
		byId[r.Id] = r
	}
	if byId["a"].Target != TargetResponse || byId["b"].Target != TargetResponseHeader {
		t.Fatalf("响应类目标被折叠: %+v", byId)
	}
	if byId["c"].MatchType != MatchLink {
		t.Fatalf("写链接枚举匹配方式被折叠: %+v", byId["c"])
	}
	// 非法正则的链接规则应被丢弃
	bad := Config{Enabled: true, Rules: []Rule{
		{Id: "d", Target: TargetResponse, MatchType: MatchLink, Pattern: "([unclosed", Action: ActionSkip},
	}}
	Normalize(&bad)
	if len(bad.Rules) != 0 {
		t.Fatalf("非法正则的链接规则应被丢弃，实际 %+v", bad.Rules)
	}
}

// TestDefaultRulesHaveLinkRules 内置规则里必须带写链接枚举（中英各一条），否则该能力默认不可用。
func TestDefaultRulesHaveLinkRules(t *testing.T) {
	ids := map[string]bool{}
	for _, r := range DefaultRules() {
		if r.MatchType == MatchLink {
			ids[r.Id] = true
			if r.Pattern == "" {
				t.Errorf("链接枚举规则 %s 必须有 Pattern", r.Id)
			}
		}
	}
	for _, want := range []string{"bf-link-write-cn", "bf-link-write-en"} {
		if !ids[want] {
			t.Errorf("内置规则缺少写链接枚举: %s", want)
		}
	}
}
