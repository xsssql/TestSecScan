package scanVuln

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// TestXSSReflectionExecutable 反射上下文可执行性判定（2026-09-10 降误报强化）
// 覆盖用户实测误报样例：<input value="<script>alert(78550249)</script>"> —— 引号属性值内的
// 反射是 inert 的，不应判定为 XSS。
func TestXSSReflectionExecutable(t *testing.T) {
	payloadScript := `<script>alert(78550249)</script>`
	payloadEscape := `"><script>alert(78550249)</script>`
	payloadEscapeSingle := `'><script>alert(78550249)</script>`

	cases := []struct {
		name    string
		body    string
		payload string
		want    bool // true=应判定可执行（XSS 命中）
	}{
		{
			name:    "用户实测误报：双引号属性值内的反射不执行",
			body:    `<input type="text" name="q" value="<script>alert(78550249)</script>" placeholder="输入关键词">`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "HTML 正文反射可执行",
			body:    `<div>搜索结果： <script>alert(78550249)</script> 共 0 条</div>`,
			payload: payloadScript,
			want:    true,
		},
		{
			name:    "属性逃逸 payload 命中（引号+> 逃逸后标签可执行）",
			body:    `<input type="text" name="q" value=""><script>alert(78550249)</script>" placeholder="输入关键词">`,
			payload: payloadEscape,
			want:    true,
		},
		{
			name:    "单引号逃逸 payload 落在双引号属性内：引号不匹配，inert",
			body:    `<input type="text" name="q" value="'><script>alert(78550249)</script>" placeholder="x">`,
			payload: payloadEscapeSingle,
			want:    false,
		},
		{
			name:    "未加引号属性值内的反射 inert",
			body:    `<input type=text name=q value=<script>alert(78550249)</script> placeholder=x>`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "textarea 纯文本容器内的反射 inert",
			body:    `<textarea><script>alert(78550249)</script></textarea>`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "HTML 注释内的反射 inert",
			body:    `<!-- <script>alert(78550249)</script> -->`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "多处反射：先 inert 后可执行，应取可执行位置",
			body:    `<input value="<script>alert(78550249)</script>"><div>结果 <script>alert(78550249)</script> 完成</div>`,
			payload: payloadScript,
			want:    true,
		},
		{
			name:    "多次 inert 反射均不可执行",
			body:    `<input value="<script>alert(78550249)</script>"><input value="<script>alert(78550249)</script>">`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "未反射",
			body:    `<div>正常页面内容</div>`,
			payload: payloadScript,
			want:    false,
		},
		{
			name:    "img onerror 正文反射可执行",
			body:    `<div><img src=x onerror=alert(78550249)></div>`,
			payload: `<img src=x onerror=alert(78550249)>`,
			want:    true,
		},
	}

	for _, tc := range cases {
		got := xssReflectionExecutable(tc.body, tc.payload) >= 0
		if got != tc.want {
			t.Errorf("[%s] 判定结果 %v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// TestXSSResponseIsJSON JSON 响应闸门（2026-10-29）：JSON 接口的 payload 回显不算 XSS
func TestXSSResponseIsJSON(t *testing.T) {
	respWith := func(ct string) *T.HttpResponse {
		raw := "HTTP/1.1 200 OK\r\n"
		if ct != "" {
			raw += "Content-Type: " + ct + "\r\n"
		}
		return &T.HttpResponse{StatusCode: 200, RawHeaders: raw + "\r\n"}
	}
	jsonBody := `{"code":0,"msg":"<script>alert(78550249)</script>"}`

	cases := []struct {
		name string
		ct   string
		body string
		want bool
	}{
		{"application/json", "application/json", jsonBody, true},
		{"application/json 带 charset", "application/json; charset=utf-8", jsonBody, true},
		{"大小写混合", "Application/JSON", jsonBody, true},
		{"text/json", "text/json", jsonBody, true},
		{"+json 后缀（problem+json）", "application/problem+json", jsonBody, true},
		{"+json 后缀（vnd.api+json）", "application/vnd.api+json; charset=utf-8", jsonBody, true},
		// Content-Type 明确是 text/html 时不拦截：畸形站点把 JSON 标成 HTML，浏览器会按 HTML
		// 解析，JSON 字符串里的 <script> 仍会执行，属于真实风险
		{"text/html + JSON body 不拦截", "text/html", jsonBody, false},
		{"text/plain 不拦截", "text/plain", jsonBody, false},
		{"无 CT：合法 JSON 对象兜底", "", jsonBody, true},
		{"无 CT：合法 JSON 数组兜底", "", `[{"q":"<img src=x onerror=alert(1)>"}]`, true},
		{"无 CT：BOM+JSON 兜底", "", "\ufeff{\"a\":1}", true},
		{"无 CT：HTML 页面不拦截", "", "<!DOCTYPE html><html><script>alert(1)</script></html>", false},
		{"无 CT：形似 JSON 但非法不拦截", "", `{"a":}`, false},
		{"无 CT：空 body 不拦截", "", "", false},
	}
	for _, tc := range cases {
		if got := xssResponseIsJSON(respWith(tc.ct), tc.body); got != tc.want {
			t.Errorf("[%s] xssResponseIsJSON=%v，期望 %v", tc.name, got, tc.want)
		}
	}
}

// newXSSTestScanner 构造一个最小可用的 Scanner（指向 httptest 服务，带 query 参数 q）
func newXSSTestScanner(serverURL string) *Scanner {
	s := &Scanner{
		opt: ScannerOption{
			TaskIde:   "task-xss-json-gate",
			UUID:      "uuid-xss-json-gate",
			ScanSeed:  1,
			VulnForm:  &conf.VulnFormYaml{VulnIde: "vuln-000013", PrivilegeVuln: 1},
			HookRules: &conf.HookRules{},
			Flow: &conf.HttpCapturedFlow{
				Method: "GET",
				Domain: serverURL,
				URL:    "/api?q=1",
			},
		},
		baseURL:  serverURL,
		baseHost: serverURL,
	}
	s.ctx = context.Background()
	return s
}

// TestXSSReflectedScanSkipsJSONResponse 端到端：JSON 接口原样回显 payload 时不上报 XSS，
// 且只发第一个 payload 的请求就结束该目标（不再逐个 payload 发包）。
func TestXSSReflectedScanSkipsJSONResponse(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		// 模拟 JSON 接口原样回显参数（payload 会完整出现在响应体里）
		fmt.Fprintf(w, `{"code":0,"q":%q}`, r.URL.Query().Get("q"))
	}))
	defer srv.Close()

	s := newXSSTestScanner(srv.URL)
	_, found := s.xssReflectedScan()
	if found {
		t.Fatal("JSON 响应中 payload 原样回显不应判定为反射型 XSS")
	}
	// 1(基线探测上限 3) + 1(首个 payload) —— 关键是远小于"全部 payload × 参数"的发包量
	if n := atomic.LoadInt32(&hits); n > 5 {
		t.Fatalf("JSON 闸门应在首个 payload 后结束检测，实际发出 %d 个请求", n)
	}
}

// TestXSSReflectedScanStillDetectsHTML 对照：HTML 响应中的可执行反射仍应命中，
// 证明 JSON 闸门没有误伤正常检测路径。
func TestXSSReflectedScanStillDetectsHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><body><div>结果: %s</div></body></html>`, r.URL.Query().Get("q"))
	}))
	defer srv.Close()

	s := newXSSTestScanner(srv.URL)
	if _, found := s.xssReflectedScan(); !found {
		t.Fatal("HTML 响应中的可执行反射应判定为 XSS")
	}
}

// TestExtractInlineScripts 内联脚本块提取（DOM 型 XSS 静态分析用）
func TestExtractInlineScripts(t *testing.T) {
	body := `<html><head><script>var a=1;</script></head><body>` +
		`<script src="ext.js"></script>` +
		`<script>document.write(location.hash)</script></body></html>`
	scripts := extractInlineScripts(body)
	if len(scripts) != 2 {
		t.Fatalf("应提取 2 个内联脚本块，实际 %d: %v", len(scripts), scripts)
	}
	if scripts[0] != "var a=1;" {
		t.Fatalf("第一块内容不符: %q", scripts[0])
	}
	if scripts[1] != "document.write(location.hash)" {
		t.Fatalf("第二块内容不符: %q", scripts[1])
	}
}

// TestXSSHasDOMSink 危险 sink 关键字匹配（大小写不敏感）
func TestXSSHasDOMSink(t *testing.T) {
	if !xssHasDOMSink(`var x = document.getElementById("a").innerHTML`) {
		t.Fatal("innerHTML 应命中 sink")
	}
	if !xssHasDOMSink(`EVAL(userInput)`) {
		t.Fatal("EVAL( 应命中 sink（大小写不敏感）")
	}
	if xssHasDOMSink(`var safe = "plain text"`) {
		t.Fatal("普通脚本不应命中 sink")
	}
}
