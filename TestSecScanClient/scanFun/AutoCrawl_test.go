package scanFun

// AutoCrawl_test.go —— 自动化爬虫的纯逻辑单测（2026-09-20）
//
// 覆盖的都是"错了会静默造成事故"的部分（不是覆盖率凑数）：
//   - **同源判定**：带协议/端口的情况必须逐字区分（http://a.com ≠ https://a.com ≠ http://a.com:8080），
//     否则爬虫会越界爬到用户扫描域名之外的站点；
//   - **写操作接口过滤**：删除/新增/修改类地址必须丢弃，且**不能误杀** /address、/settings、
//     /block、/login 这类正常只读页面（误杀会让爬虫白干，漏杀会往目标库写脏数据）；
//   - **多参表单过滤**：表单字段 ≥2 个的 action 必须丢弃；
//   - **链接抽取**：只抽可导航引用（a/area/iframe/frame/form），静态资源不抽；
//   - **限定扫描范围**：通配符/域名/IP/CIDR 与控制器 common.MatchTarget 同语义。

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecTcpSec/scanfilter"
)

// ───────────────── ① 源归一化：协议与端口必须逐字区分 ─────────────────

func TestAutoCrawlNormalizeOrigin(t *testing.T) {
	cases := map[string]string{
		"http://a.com":            "http://a.com",
		"HTTP://A.COM":            "http://a.com",
		"http://a.com:80":         "http://a.com",  //默认端口归一化
		"https://a.com:443":       "https://a.com", //默认端口归一化
		"http://a.com:8080":       "http://a.com:8080",
		"https://a.com:8443":      "https://a.com:8443",
		"https://a.com":           "https://a.com", //与 http://a.com 不同源
		"http://a.com:8080/x/y?z": "http://a.com:8080",
		"":                        "",
	}
	for in, want := range cases {
		if got := autoCrawlNormalizeOrigin(in); got != want {
			t.Errorf("autoCrawlNormalizeOrigin(%q) = %q, 期望 %q", in, got, want)
		}
	}
	// 明确钉住"协议与端口不同即不同源"这条硬约束
	if autoCrawlNormalizeOrigin("http://a.com") == autoCrawlNormalizeOrigin("https://a.com") {
		t.Error("http://a.com 与 https://a.com 必须视为不同源（需求：注意考虑带 http:// 协议和端口的情况）")
	}
	if autoCrawlNormalizeOrigin("http://a.com") == autoCrawlNormalizeOrigin("http://a.com:8080") {
		t.Error("http://a.com 与 http://a.com:8080 必须视为不同源")
	}
}

// ───────────────── ② 写操作接口过滤 ─────────────────

func TestAutoCrawlIsDangerous_DiscardsWriteEndpoints(t *testing.T) {
	mustDiscard := []string{
		"http://a.com/user/delete?id=1",
		"http://a.com/user/delete",
		"http://a.com/api/insert",
		"http://a.com/api/addUser",
		"http://a.com/api/batchDelete",
		"http://a.com/item/update",
		"http://a.com/item/modify",
		"http://a.com/user/save",
		"http://a.com/upload",
		"http://a.com/user/remove",
		"http://a.com/logout",
		"http://a.com/api?action=delete&id=1",
		"http://a.com/api?op=remove",
		"http://a.com/api?cmd=exec",
		"http://a.com/admin/user/enable",
		"http://a.com/reset",
	}
	for _, raw := range mustDiscard {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("测试地址无法解析: %s", raw)
		}
		if !autoCrawlIsDangerous(u) {
			t.Errorf("应丢弃的写操作地址被放行: %s", raw)
		}
	}
}

func TestAutoCrawlIsDangerous_KeepsReadOnlyPages(t *testing.T) {
	// 这些是**值得扫描**的正常页面，必须放行（误杀 = 爬虫白干）
	mustKeep := []string{
		"http://a.com/address",
		"http://a.com/settings",
		"http://a.com/block/list",
		"http://a.com/login",
		"http://a.com/user/login",
		"http://a.com/search?q=abc",
		"http://a.com/list?page=2",
		"http://a.com/detail?id=9",
		"http://a.com/order/list",
		"http://a.com/index.html",
		"http://a.com/news/2026/09/20",
		"http://a.com/api/query?name=x",
		"http://a.com/register",
	}
	for _, raw := range mustKeep {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("测试地址无法解析: %s", raw)
		}
		if autoCrawlIsDangerous(u) {
			t.Errorf("正常只读页面被误杀: %s", raw)
		}
	}
}

// ───────────────── ③ 分词（误杀/漏杀的共同根因） ─────────────────

func TestCrawlTokenize(t *testing.T) {
	cases := map[string][]string{
		"/user/batchDelete": {"user", "batch", "delete"},
		"/address":          {"address"},
		"/block":            {"block"},
		"/settings":         {"settings"},
		"/a/b_c-d.e":        {"a", "b", "c", "d", "e"},
		"addUser":           {"add", "user"},
		"":                  {},
	}
	for in, want := range cases {
		got := crawlTokenize(in)
		if len(got) != len(want) {
			t.Errorf("crawlTokenize(%q) = %v, 期望 %v", in, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("crawlTokenize(%q) = %v, 期望 %v", in, got, want)
				break
			}
		}
	}
}

// ───────────────── ④ 链接抽取 ─────────────────

func TestAutoCrawlExtractLinks(t *testing.T) {
	html := `<html><head>
	<link rel="stylesheet" href="/static/a.css">
	<script src="/static/a.js"></script>
	</head><body>
	<a href="/page1">1</a>
	<a href='/page2'>2</a>
	<a href=/page3>3</a>
	<area href="/page4">
	<iframe src="/frame1"></iframe>
	<a href="javascript:void(0)">js</a>
	<a href="#anchor">anchor</a>
	<a href="mailto:a@b.com">mail</a>
	<img src="/img/a.png">
	<form action="/search" method="get"><input name="q"></form>
	<form action="/user/save" method="post"><input name="a"><input name="b"></form>
	<form action="/multi" method="get"><input name="a"><input name="b"></form>
	</body></html>`

	links := autoCrawlExtractLinks(html)
	got := make(map[string]bool, len(links))
	for _, l := range links {
		got[l] = true
	}

	// 必须抽到的可导航引用（GET 查询表单 2026-10-24 起构造带参地址；
	// 无 action 的 GET 表单 = 提交到当前页，产出纯 query 引用）
	for _, want := range []string{"/page1", "/page2", "/page3", "/page4", "/frame1", "/search?q=1", "/multi?a=1&b=1"} {
		if !got[want] {
			t.Errorf("应抽到链接 %q，实际 %v", want, links)
		}
	}
	// 必须丢掉的：静态资源、非 http 协议、锚点、POST 提交型表单（含裸 action）
	for _, bad := range []string{"/static/a.css", "/static/a.js", "/img/a.png",
		"javascript:void(0)", "#anchor", "mailto:a@b.com", "/user/save", "/search", "/multi"} {
		if got[bad] {
			t.Errorf("不应抽到 %q（静态资源/非http/锚点/POST表单/裸action），实际 %v", bad, links)
		}
	}
}

func TestAutoCrawlFormFields(t *testing.T) {
	cases := map[string][]autoCrawlFormField{
		`<input name="q">`:                                 {{"q", "1"}},
		`<input name="q" value="kw">`:                      {{"q", "kw"}}, //默认值优先
		`<input name="a"><input name="b">`:                 {{"a", "1"}, {"b", "1"}},
		`<input name="a"><input type="submit" value="go">`: {{"a", "1"}}, //提交按钮不计入
		`<input type="button" name="x">`:                   {},           //按钮不计入
		`<input>`:                                          {},           //无 name 不会被 GET 提交
		`<select name="s"><option>1</option></select>`:     {{"s", "1"}},
		`<textarea name="t"></textarea>`:                   {{"t", "1"}},
		`<input id="onlyId">`:                              {}, //只有 id 不构成 GET 参数（跳转型表单走事件提取）
	}
	for inner, want := range cases {
		html := "<form action=\"/x\">" + inner + "</form>"
		from := len("<form action=\"/x\">")
		got := autoCrawlFormFields(html, from)
		if len(got) != len(want) {
			t.Errorf("autoCrawlFormFields(%q) = %v, 期望 %v", inner, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("autoCrawlFormFields(%q)[%d] = %+v, 期望 %+v", inner, i, got[i], want[i])
			}
		}
	}
}

// 事件属性里的 JS 跳转提取（"按钮对应的 URL"：参数名只在 JS 字符串里）
func TestAutoCrawlEventLinks(t *testing.T) {
	js := `location.href='xss_dom.php?user='+encodeURIComponent(document.getElementById('u').value); return false;`
	got := autoCrawlEventLinks(js)
	if len(got) != 1 || got[0] != "xss_dom.php?user=" {
		t.Errorf("应从 onsubmit 提取 xss_dom.php?user= ，实际 %v", got)
	}
	got = autoCrawlEventLinks(`window.open('/report/detail?id=9', '_blank')`)
	if len(got) != 1 || got[0] != "/report/detail?id=9" {
		t.Errorf("应提取 window.open 的地址，实际 %v", got)
	}
	if out := autoCrawlEventLinks(`alert('x'); return true`); len(out) != 0 {
		t.Errorf("无跳转的事件不应产出，实际 %v", out)
	}
}

// 构造出的带参查询地址必须能通过 allow()（危险参数名仍被拦截）
func TestAutoCrawlFormLinkAllowChain(t *testing.T) {
	ct := &autoCrawlTask{
		Origins:  map[string]bool{"http://a.com": true},
		knownURL: make(map[string]bool),
	}
	// 靶场真实形态：单字段 GET 表单（ping.php?host=1 / view.php?file=1）
	for _, raw := range []string{
		"http://a.com/ping.php?host=1",
		"http://a.com/view.php?file=1",
		"http://a.com/search.php?q=1",
		"http://a.com/fetch.php?url=1",
		"http://a.com/xss_dom.php?user=",
	} {
		if !ct.allow(raw) {
			t.Errorf("查询型带参地址应放行: %s", raw)
		}
	}
	// 危险参数名（GET 也可能写库的接口）必须被 allow 拦下
	for _, raw := range []string{
		"http://a.com/user/del?id=1",
		"http://a.com/api?op=remove&x=1",
	} {
		if ct.allow(raw) {
			t.Errorf("危险参数地址应被丢弃: %s", raw)
		}
	}
}

// ───────────────── ⑤ 静态资源与 HTML 判定 ─────────────────

func TestAutoCrawlIsStaticResource(t *testing.T) {
	static := []string{"http://a.com/a.js", "http://a.com/a.css?v=1", "http://a.com/img/a.png",
		"http://a.com/a.woff2", "http://a.com/a.zip", "http://a.com/download/a.pdf"}
	for _, raw := range static {
		if !autoCrawlIsStaticResource(raw) {
			t.Errorf("应判为静态资源: %s", raw)
		}
	}
	pages := []string{"http://a.com/", "http://a.com/index.html", "http://a.com/api/list",
		"http://a.com/a.b/c", "http://a.com/phpinfo.php"}
	for _, raw := range pages {
		if autoCrawlIsStaticResource(raw) {
			t.Errorf("不应判为静态资源: %s", raw)
		}
	}
}

func TestAutoCrawlIsHTML(t *testing.T) {
	for _, ct := range []string{"text/html", "text/html; charset=utf-8", "application/xhtml+xml"} {
		if !autoCrawlIsHTML(ct) {
			t.Errorf("应判为 HTML: %s", ct)
		}
	}
	for _, ct := range []string{"application/json", "text/plain", "image/png", ""} {
		if autoCrawlIsHTML(ct) {
			t.Errorf("不应判为 HTML: %s", ct)
		}
	}
}

// ───────────────── ⑥ 限定扫描范围（与控制器 common.MatchTarget 同语义） ─────────────────

// autoCrawlMatchTargetCases 规则匹配用例表。
//
// ⚠️ 这张表与控制器 `common/MatchTarget_test.go` 的 `matchTargetCases` **逐字同源**：
// 节点侧是控制器 `common.MatchTarget` 的镜像实现，任何一侧改了语义，另一侧必须同步，
// 否则两端对"限定扫描范围/跳过扫描目标"的判断会打架（表现为"爬了却不扫"或"该扫的没扫"）。
//
// 语义要点（用户约定：每行末尾自动补 `*`）：
//   - `a.com` 覆盖本域 + 子域 + 任意协议/端口/路径；
//   - `http://a.com` 覆盖 http 下该域的所有 URL（含 `:8080` 这种带端口的写法）；
//   - `http://a.com/admin` 覆盖 `http://a.com/admin/...`（路径部分就是前缀）；
//   - 主机部分**卡边界**：`http://a.com` 不覆盖 `http://a.com.evil.com/x`。
var autoCrawlMatchTargetCases = []struct {
	name   string
	target string
	rules  string
	want   bool
}{
	// ── 用户明确给出的三条约定 ──
	{"只写域名覆盖该域全部路径", "http://a.com/x.php", "a.com", true},
	{"写协议+域名覆盖该域全部路径", "http://a.com/x.php", "http://a.com", true},
	{"写协议+目录覆盖该目录下全部", "http://a.com/admin/12.php", "http://a.com/admin", true},

	// ── 域名规则：本域 + 子域 + 任意协议/端口 ──
	{"域名规则覆盖子域", "http://sub.a.com/x", "a.com", true},
	{"域名规则覆盖多层子域", "http://x.y.a.com/x", "a.com", true},
	{"域名规则不限协议", "https://a.com/x", "a.com", true},
	{"域名规则不限端口", "http://a.com:8080/x", "a.com", true},
	{"域名规则不越界到形似域名", "http://a.com.evil.com/x", "a.com", false},
	{"域名规则不命中别的域", "http://b.com/x", "a.com", false},

	// ── 带协议：写了协议就要求一致 ──
	{"写http只覆盖http", "https://a.com/x", "http://a.com", false},
	{"写http覆盖同域https之外", "http://a.com/x", "http://a.com", true},
	{"写协议后主机仍卡边界", "http://a.com.evil.com/x", "http://a.com", false},
	{"写协议后可覆盖子域", "http://sub.a.com/x", "http://a.com", true},
	{"写协议可匹配带端口的目标", "http://a.com:8080/x", "http://a.com", true},

	// ── 带路径：路径部分就是前缀 ──
	{"路径前缀命中", "http://a.com/admin/12.php", "a.com/admin", true},
	{"路径前缀命中同段更长路径", "http://a.com/administrator", "http://a.com/admin", true},
	{"路径前缀不命中别的目录", "http://a.com/other/x", "http://a.com/admin", false},
	{"路径通配命中", "http://a.com/admin/x", "http://a.com/admin/*", true},
	{"路径通配不命中同段前缀", "http://a.com/adminx", "http://a.com/admin/*", false},
	{"路径匹配带查询串", "http://a.com/admin?id=1", "http://a.com/admin", true},

	// ── 显式端口：写了端口就要求端口一致 ──
	{"显式端口命中", "http://a.com:8080/x", "http://a.com:8080", true},
	{"显式端口不命中其它端口", "http://a.com:9090/x", "http://a.com:8080", false},

	// ── 通配符（保留旧语义：*.test.com 不含 test.com 本身）──
	{"通配只命中子域", "http://a.test.com/x", "*.test.com", true},
	{"通配不命中本域", "http://test.com/x", "*.test.com", false},
	{"通配+路径", "http://a.test.com/x", "http://a.test.com/*", true},
	{"通配不越界到形似域名", "http://x.test.com.evil.com/y", "*.test.com", false},

	// ── IP / CIDR（保持原语义）──
	{"CIDR命中", "http://192.168.1.5/x", "192.168.1.0/24", true},
	{"CIDR不命中", "http://192.168.2.5/x", "192.168.1.0/24", false},
	{"单IP精确命中", "http://192.168.1.5/x", "192.168.1.5", true},
	{"域名规则不命中IP目标", "http://a.test.com/x", "192.168.1.1", false},

	// ── 多行 / 空行 / 未配置 ──
	{"空规则=不限", "http://a.test.com/x", "", true},
	{"多行含空行与空白行", "http://a.test.com/x", "\n  \n*.test.com\n", true},
	{"多行任一命中即可", "http://a.com/admin/x", "b.com\nc.com\na.com/admin", true},
	{"多行都不命中", "http://a.com/admin/x", "b.com\nc.com", false},
	{"目标为空", "", "a.com", false},
}

func TestAutoCrawlMatchTarget(t *testing.T) {
	for _, c := range autoCrawlMatchTargetCases {
		if got := autoCrawlMatchTarget(c.target, c.rules); got != c.want {
			t.Errorf("[%s] autoCrawlMatchTarget(%q, %q) = %v, 期望 %v", c.name, c.target, c.rules, got, c.want)
		}
	}
}

func TestAutoCrawlInScope(t *testing.T) {
	// 限定扫描范围为空 → 只看跳过名单
	if !autoCrawlInScope("http://a.com/x", "", "") {
		t.Error("范围为空时不应被拦")
	}
	// 命中跳过名单 → 拒绝（带路径的通配规则必须写全 URL，与控制器 MatchTarget 同语义）
	if autoCrawlInScope("http://a.com/admin/x", "", "http://a.com/admin/*") {
		t.Error("命中跳过扫描目标的地址应被拒绝")
	}
	// 域名通配规则（GUI「限定扫描范围」默认写法）同样生效
	if !autoCrawlInScope("http://a.test.com/x", "*.test.com", "") {
		t.Error("域名通配规则应能命中")
	}
	if autoCrawlInScope("http://a.test.com/x", "", "*.test.com") {
		t.Error("跳过名单里的域名通配规则应拦住该地址")
	}
	// 不在限定范围内 → 拒绝
	if autoCrawlInScope("http://b.com/x", "a.com", "") {
		t.Error("不在限定扫描范围内的地址应被拒绝")
	}
	if !autoCrawlInScope("http://a.com/x", "a.com", "") {
		t.Error("在限定扫描范围内的地址应放行")
	}
}

// ───────────────── ⑦ URL 解析与拼接 ─────────────────

func TestAutoCrawlResolve(t *testing.T) {
	cases := []struct {
		base, ref, want string
	}{
		{"http://a.com/dir/page", "/abs", "http://a.com/abs"},
		{"http://a.com/dir/page", "rel", "http://a.com/dir/rel"},
		{"http://a.com/dir/page", "../up", "http://a.com/up"},
		{"http://a.com/dir/page", "http://b.com/x", "http://b.com/x"},
		{"http://a.com/dir/page", "page#frag", "http://a.com/dir/page"},
		{"http://a.com/dir/page", "javascript:x", ""},
		{"http://a.com/dir/page", "mailto:a@b.com", ""},
		{"http://a.com/dir/page", "#anchor", ""},
		{"http://a.com/dir/page", "", ""},
	}
	for _, c := range cases {
		if got := autoCrawlResolve(c.base, c.ref); got != c.want {
			t.Errorf("autoCrawlResolve(%q, %q) = %q, 期望 %q", c.base, c.ref, got, c.want)
		}
	}
}

func TestAutoCrawlJoinURL(t *testing.T) {
	cases := []struct {
		domain, flowURL, want string
	}{
		{"https://a.com", "/x?y=1", "https://a.com/x?y=1"},
		{"https://a.com/", "/x", "https://a.com/x"},
		{"https://a.com", "https://a.com/full", "https://a.com/full"},
		{"https://a.com", "x", "https://a.com/x"},
		{"", "/x", "/x"},
		{"https://a.com", "", "https://a.com"},
	}
	for _, c := range cases {
		if got := autoCrawlJoinURL(c.domain, c.flowURL); got != c.want {
			t.Errorf("autoCrawlJoinURL(%q, %q) = %q, 期望 %q", c.domain, c.flowURL, got, c.want)
		}
	}
}

// ───────────────── ⑧ 协议头搬运（需求：爬取要带勾选数据包的协议头） ─────────────────

func TestAutoCrawlHeadersFromRaw(t *testing.T) {
	raw := []byte("GET /x HTTP/1.1\r\n" +
		"Host: a.com\r\n" +
		"Cookie: sessionid=abc123; token=xyz\r\n" +
		"User-Agent: CustomAgent/1.0\r\n" +
		"Content-Length: 12\r\n" +
		"Content-Type: application/x-www-form-urlencoded\r\n" +
		"Accept-Encoding: gzip\r\n" +
		"\r\n")

	h := autoCrawlHeadersFromRaw(raw, "https://a.com")
	if got := h.Get("Cookie"); got != "sessionid=abc123; token=xyz" {
		t.Errorf("Cookie 必须原样带上（被动流量大多带会话），实际 %q", got)
	}
	if got := h.Get("User-Agent"); got != "CustomAgent/1.0" {
		t.Errorf("User-Agent 应沿用数据包原值，实际 %q", got)
	}
	if got := h.Get("Host"); got != "a.com" {
		t.Errorf("Host 应为 a.com，实际 %q", got)
	}
	// 描述原始请求体的头会破坏 GET 语义，必须丢掉
	for _, bad := range []string{"Content-Length", "Content-Type", "Accept-Encoding"} {
		if h.Get(bad) != "" {
			t.Errorf("GET 请求不应带 %s，实际 %q", bad, h.Get(bad))
		}
	}

	// 缺 Host / UA / Accept 时补默认值
	h2 := autoCrawlHeadersFromRaw(nil, "http://b.com:8080")
	if h2.Get("Host") != "b.com:8080" {
		t.Errorf("缺 Host 时应按目标源补上，实际 %q", h2.Get("Host"))
	}
	if h2.Get("User-Agent") == "" || h2.Get("Accept") == "" {
		t.Error("缺 User-Agent/Accept 时应补默认值（否则部分站点直接拒绝）")
	}
}

// ───────────────── ⑨ 起点构造与越界拦截 ─────────────────

func TestBuildAutoCrawlSeeds_OriginScopedAndFiltered(t *testing.T) {
	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   "t-test0001",
		AutoCrawlDepth:            3,
		ScanningRange:             "", //不限
		EnableAutoCrawl:           true,
		HttpSelectedScanUrlRowIde: nil,
	}
	// 直接构造内存流量表（不经控制器），验证起点构造的过滤规则
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	conf.GConf.PassiveTraffic["t-test0001"] = conf.CapMap{AllHttpCap: []*conf.HttpCapturedFlow{
		{IdeTraffic: "capHttp-1", Domain: "https://a.com", URL: "https://a.com/index.html",
			Method: "GET", RequestHeadersRaw: []byte("Cookie: s=1\r\n")},
		{IdeTraffic: "capHttp-2", Domain: "http://a.com:8080", URL: "http://a.com:8080/app",
			Method: "GET", RequestHeadersRaw: []byte("Cookie: s=2\r\n")},
		{IdeTraffic: "capHttp-3", Domain: "https://a.com", URL: "https://a.com/static/a.js",
			Method: "GET"}, //静态资源不作起点
	}}
	conf.L.Unlock()
	defer func() {
		conf.L.Lock()
		delete(conf.GConf.PassiveTraffic, "t-test0001")
		conf.L.Unlock()
	}()

	task.HttpSelectedScanUrlRowIde = []string{"capHttp-1", "capHttp-2", "capHttp-3"}
	seeds := buildAutoCrawlSeeds(task)

	if len(seeds) != 2 {
		t.Fatalf("应有 2 个起点（静态资源被排除），实际 %d: %+v", len(seeds), seeds)
	}
	origins := map[string]bool{}
	for _, s := range seeds {
		origins[s.Origin] = true
	}
	if !origins["https://a.com"] || !origins["http://a.com:8080"] {
		t.Errorf("起点源应为 https://a.com 与 http://a.com:8080（协议/端口不同即不同源），实际 %v", origins)
	}
	// 起点必须带上各自的 Cookie
	for _, s := range seeds {
		if s.Headers.Get("Cookie") == "" {
			t.Errorf("起点 %s 未带上勾选数据包的 Cookie", s.URL)
		}
	}
}

// TestAutoCrawlTaskAllow_RejectsForeignOrigin 钉住"绝不越界"这条硬约束
func TestAutoCrawlTaskAllow_RejectsForeignOrigin(t *testing.T) {
	ct := &autoCrawlTask{
		Origins: map[string]bool{"https://a.com": true},
		Range:   "",
		Skip:    "",
	}
	allowed := []string{
		"https://a.com/x",
		"https://a.com/x?y=1",
	}
	for _, raw := range allowed {
		if !ct.allow(raw) {
			t.Errorf("同源地址应放行: %s", raw)
		}
	}
	rejected := []string{
		"https://b.com/x",                //别的域名
		"http://a.com/x",                 //协议不同
		"https://a.com:8443/x",           //端口不同
		"https://evil.com/a.com/x",       //域名里带 a.com 也不行
		"https://a.com/user/delete?id=1", //同源但属写操作接口
	}
	for _, raw := range rejected {
		if ct.allow(raw) {
			t.Errorf("越界/写操作地址被放行: %s", raw)
		}
	}
}

// ───────────────── ⑩ 用户停止/暂停要能打断爬虫 ─────────────────

func TestAutoCrawlTaskStop_UserStopped(t *testing.T) {
	scanVuln.ClearTaskStopped("t-stoptest")
	defer scanVuln.ClearTaskStopped("t-stoptest")

	ct := &autoCrawlTask{
		TaskIde: "t-stoptest",
		Origins: map[string]bool{"https://a.com": true},
		//2026-10-24 上限已取消（3.797）：无 deadline 字段，停止只看用户信号
	}
	if ct.stop() {
		t.Fatal("任务未被停止时不应中断")
	}

	// 用户点"停止"：爬虫必须在下一次检查时收手（对着真实目标站，不能把上限跑满）
	scanVuln.MarkTaskStopped("t-stoptest")
	if !ct.stop() {
		t.Error("任务已停止，爬虫应立即结束")
	}
	if !ct.userStopped || !ct.truncated {
		t.Errorf("应标记 userStopped/truncated，实际 userStopped=%v truncated=%v", ct.userStopped, ct.truncated)
	}

	// 任务重新下发要清掉标记，否则下一次爬取会被上一轮的停止信号误杀
	scanVuln.ClearTaskStopped("t-stoptest")
	if scanVuln.IsTaskStopped("t-stoptest") {
		t.Error("ClearTaskStopped 后不应仍为已停止")
	}
}

func TestAutoCrawlTaskStop_Limits(t *testing.T) {
	// 2026-10-24（3.797）取消数量/时长上限后：stop() 只认用户停止/暂停信号——
	// 产出体积、累计页数、总时长都不再触发停止（回传体积改由分批切帧约束）。
	ct := &autoCrawlTask{TaskIde: "t-limits-nocap", producedBytes: 1 << 30, producedTotal: 999999}
	if ct.stop() {
		t.Error("无用户停止信号时不得停止（上限已取消）")
	}
	if ct.userStopped {
		t.Error("未停止时不应标记 userStopped")
	}

	scanVuln.MarkTaskStopped("t-limits-stop")
	defer scanVuln.ClearTaskStopped("t-limits-stop")
	ct2 := &autoCrawlTask{TaskIde: "t-limits-stop"}
	if !ct2.stop() || !ct2.userStopped || !ct2.truncated {
		t.Error("用户停止信号必须立即停止爬取并标记 userStopped/truncated")
	}
}

// TestAutoCrawlTaskAllow_ScanFilterDropsDangerousURL 钉住 2026-10-23 的新增门禁：
// 爬虫产出阶段必须遵循「全局扫描过滤规则」——skip 类规则命中的地址不产出、不继续爬。
// （用户要求：爬到的 URL 与勾选的 URL 受同一份规则约束，避免扫描到危险的接口。）
func TestAutoCrawlTaskAllow_ScanFilterDropsDangerousURL(t *testing.T) {
	ct := &autoCrawlTask{
		Origins: map[string]bool{"https://a.com": true},
		Range:   "",
		Skip:    "",
		Filter: scanfilter.Config{
			Enabled: true,
			Rules: []scanfilter.Rule{
				{Id: "bf-test-upload", Category: "upload", Enabled: true, Target: scanfilter.TargetURL,
					MatchType: scanfilter.MatchContains, Pattern: "dangerflag", Action: scanfilter.ActionSkip},
			},
		},
	}

	if ct.allow("https://a.com/file/dangerflag") {
		t.Error("命中全局扫描过滤规则 skip 的地址不应允许爬取/产出")
	}
	if ct.filterDropped != 1 {
		t.Errorf("丢弃计数应累加，实际 %d", ct.filterDropped)
	}
	if !ct.allow("https://a.com/file/list") {
		t.Error("未命中规则的普通地址不应被误拒")
	}

	// 总开关关闭：门禁放行（与"未配置该功能"的历史行为一致）
	ctOff := &autoCrawlTask{
		Origins: map[string]bool{"https://a.com": true},
		Filter:  scanfilter.Config{Enabled: false, Rules: ct.Filter.Rules},
	}
	if !ctOff.allow("https://a.com/file/dangerflag") {
		t.Error("总开关关闭时不应拦截")
	}
}

// 无 action 的 GET 表单（HTML 语义=提交到当前页）：产出纯 query 引用，
// 由 autoCrawlResolve 合成"当前页 + 参数"（真机靶场形态）
func TestAutoCrawlFormNoActionCurrentPage(t *testing.T) {
	html := `<form method="get"><input type="text" name="host"><input type="submit" value="检测"></form>`
	links := autoCrawlExtractLinks(html)
	if len(links) != 1 || links[0] != "?host=1" {
		t.Fatalf("无 action 表单应产出纯 query 引用 ?host=1，实际 %v", links)
	}
	if got := autoCrawlResolve("http://a.com/ping.php", links[0]); got != "http://a.com/ping.php?host=1" {
		t.Fatalf("resolve 应合成当前页+参数，实际 %q", got)
	}
	//带路径参数的当前页：query 引用替换 base 的 query（RFC 3986）
	if got := autoCrawlResolve("http://a.com/x.php?old=9", "?host=1"); got != "http://a.com/x.php?host=1" {
		t.Fatalf("纯 query 引用应替换 base 的 query，实际 %q", got)
	}
}

// Unicode 特例回归（2026-10-24 真机事故）：İ(U+0130) 经 strings.ToLower 会变长，
// 与原文混用索引曾致 autoCrawlExtractLinks 切片越界 panic
func TestAutoCrawlExtractLinksUnicodeSafe(t *testing.T) {
	html := `<html><body>İstanbul <a href="/link1">x</a> TİTLE` +
		`<form method="get"><input name="host"></form></body></html>`
	if got := len(autoCrawlASCIILower(html)); got != len(html) {
		t.Fatalf("ASCII 小写化必须字节等长: %d -> %d", len(html), got)
	}
	links := autoCrawlExtractLinks(html)
	found := map[string]bool{}
	for _, l := range links {
		found[l] = true
	}
	if !found["/link1"] || !found["?host=1"] {
		t.Errorf("含 Unicode 大写字母的页面应正常抽链接, 实际 %v", links)
	}
}

// ───────────────── ⑪ 静态页面智能过滤（2026-10-24，3.797） ─────────────────
//
// 取消总量上限后新增两道产出门禁：Content-Type 门禁（图片/媒体/二进制流不是扫描
// 目标）与字节级内容去重（同一份响应只产出一次）。本用例用真实 HTTP 环形链路钉住。

func TestAutoCrawlSmartFilter_E2E(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/file": //动态 URL 下发的附件：扩展名门禁拦不住（无扩展名），Content-Type 门禁必须拦住
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.7 fake"))
		case "/page":
			_, _ = w.Write([]byte("<html><body>page-content</body></html>"))
		case "/dup1", "/dup2": //两路径同一份字节级内容：/dup2 必须被内容去重拦下
			_, _ = w.Write([]byte("<html><body>same-content</body></html>"))
		default:
			_, _ = w.Write([]byte(`<html><body><a href='/page'>页</a><a href='/dup1'>重1</a><a href='/dup2'>重2</a><a href='/file'>附件</a></body></html>`))
		}
	}))
	defer srv.Close()

	taskIde := "t-smartfilter"
	seedIde := "capHttp-smartfilter1"
	conf.L.Lock()
	conf.GConf.PassiveTraffic = map[string]conf.CapMap{}
	capMap := conf.CapMap{}
	capMap.AllHttpCap = append(capMap.AllHttpCap, &conf.HttpCapturedFlow{
		TaskIde: taskIde, IdeTraffic: seedIde, Method: "GET", URL: srv.URL + "/", Domain: srv.URL, TLS: "HTTP",
	})
	conf.GConf.PassiveTraffic[taskIde] = capMap
	conf.L.Unlock()

	task := &conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		EnableAutoCrawl:           true,
		AutoCrawlRun:              true,
		AutoCrawlDepth:            2, //深度1只抓起点层，抽到的链接不会跟进
		HttpSelectedScanUrlRowIde: []string{seedIde},
	}
	flows, _, err := RunAutoCrawl(task)
	if err != nil {
		t.Fatalf("爬取失败: %v", err)
	}
	got := map[string]bool{}
	for _, f := range flows {
		got[f.URL] = true
	}
	if !got[srv.URL+"/"] || !got[srv.URL+"/page"] || !got[srv.URL+"/dup1"] {
		t.Fatalf("文档页必须产出: %v", got)
	}
	if got[srv.URL+"/file"] {
		t.Error("application/pdf 附件不得产出（Content-Type 门禁）")
	}
	if got[srv.URL+"/dup2"] {
		t.Error("与 /dup1 字节级相同的 /dup2 不得产出（内容去重）")
	}
}

// autoCrawlScannableContent 类型门禁的纯函数表测（保守拒绝清单）
func TestAutoCrawlScannableContent(t *testing.T) {
	allowed := []string{
		"", "text/html; charset=utf-8", "application/json", "application/xml",
		"text/plain", "application/xhtml+xml", "application/unknown-custom",
	}
	rejected := []string{
		"image/png", "image/jpeg", "video/mp4", "audio/mpeg", "font/woff2",
		"application/octet-stream", "application/pdf", "application/zip",
		"application/javascript", "text/css", "application/wasm",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	}
	for _, mt := range allowed {
		if !autoCrawlScannableContent(mt) {
			t.Errorf("%q 应放行（文档类/未知类型）", mt)
		}
	}
	for _, mt := range rejected {
		if autoCrawlScannableContent(mt) {
			t.Errorf("%q 应拒绝（明确扫不动的类型）", mt)
		}
	}
}
