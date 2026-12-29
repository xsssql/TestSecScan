package scanVuln

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

func TestXSSPayloadFuncs(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	out, err := te.Render(`{{xss:script}}`, ctx)
	if err != nil {
		t.Fatalf("render xss:script: %v", err)
	}
	marker, _ := ctx.get("xssMarker")
	if marker == "" {
		t.Fatalf("xss 函数应写入 xssMarker")
	}
	if !strings.Contains(out, "<script>alert('"+marker+"')</script>") {
		t.Fatalf("payload 未包含唯一标记: %q (marker=%q)", out, marker)
	}
	if got, _ := te.Render(`{{xssMarker}}`, ctx); got != marker {
		t.Fatalf("xssMarker 渲染结果 %q != %q", got, marker)
	}

	// 每次调用都应生成新标记
	out2, err := te.Render(`{{xss:img}}`, ctx)
	if err != nil {
		t.Fatalf("render xss:img: %v", err)
	}
	marker2, _ := ctx.get("xssMarker")
	if marker2 == "" || marker2 == marker {
		t.Fatalf("每次 xss 调用应生成新的随机标记，got %q / %q", marker, marker2)
	}
	if !strings.Contains(out2, "onerror=alert('"+marker2+"')") {
		t.Fatalf("img payload 不符合预期: %q", out2)
	}

	// 具名函数
	out3, err := te.Render(`{{xssAttr}}`, ctx)
	if err != nil {
		t.Fatalf("render xssAttr: %v", err)
	}
	if !strings.HasPrefix(out3, `"><img src=x onerror=alert('`) {
		t.Fatalf("xssAttr payload 不符合预期: %q", out3)
	}

	// 裸函数 / 调用式写法（AdditionalParams 里 $xssPayload = xss("script")）
	out4, err := te.Render(`xss("img")`, ctx)
	if err != nil || !strings.Contains(out4, "onerror=alert('") {
		t.Fatalf("裸函数 xss(\"img\") 失败: out=%q err=%v", out4, err)
	}
	out5, err := te.Render(`{{xss("svg")}}`, ctx)
	if err != nil || !strings.Contains(out5, "<svg onload=alert('") {
		t.Fatalf("调用式 {{xss(\"svg\")}} 失败: out=%q err=%v", out5, err)
	}
	if err := te.ParseAdditionalParams(`$xssPayload = xss("script")`, ctx); err != nil {
		t.Fatalf("ParseAdditionalParams xss 失败: %v", err)
	}
	if v, _ := ctx.get("xssPayload"); !strings.Contains(v, "<script>alert('") {
		t.Fatalf("AdditionalParams xss 结果不符: %q", v)
	}

	// 未知类型报错
	if _, err := te.Render(`{{xss:unknown_type}}`, ctx); err == nil {
		t.Fatalf("未知 xss 类型应报错")
	}
}

func TestXSSJudgeEscapedNotHit(t *testing.T) {
	body := `<html><body><input value="&lt;script&gt;alert(&#39;xssmark123&#39;)&lt;/script&gt;">` +
		`<p>&lt;img src=x onerror=alert('xssmark123')&gt;</p></body></html>`
	if hit, _ := xssExecutableContext(body, []string{"xssmark123"}); hit {
		t.Fatalf("HTML 转义后的回显不应判定为 XSS")
	}
}

func TestXSSJudgeExecutableContexts(t *testing.T) {
	cases := []struct {
		name string
		body string
		hit  bool
	}{
		{"script 正文", `<html><body><script>alert('m123')</script></body></html>`, true},
		{"script 块内字符串逃逸", `<script>var a='';alert('m123');//'</script>`, true},
		{"事件属性 onerror", `<html><body><img src=x onerror=alert('m123')></body></html>`, true},
		{"事件属性 onmousemove", `<div onmousemove="alert('m123')">x</div>`, true},
		{"javascript URL", `<a href="javascript:alert('m123')">x</a>`, true},
		{"iframe srcdoc", `<iframe srcdoc="<script>alert('m123')</script>"></iframe>`, true},
		{"普通文本节点", `<html><body>alert('m123')</body></html>`, false},
		{"普通属性值", `<input value="alert('m123')">`, false},
		{"注释内", `<!-- <script>alert('m123')</script> -->`, false},
		{"textarea 内", `<textarea><script>alert('m123')</script></textarea>`, false},
		{"非 JS type 的 script", `<script type="application/json">alert('m123')</script>`, false},
		{"template 内", `<template><script>alert('m123')</script></template>`, false},
	}
	for _, c := range cases {
		hit, _ := xssExecutableContext(c.body, []string{"m123"})
		if hit != c.hit {
			t.Errorf("%s: got hit=%v want %v", c.name, hit, c.hit)
		}
	}
}

func TestMatchXSSRuleJSONGate(t *testing.T) {
	s := &Scanner{}
	resp := &T.HttpResponse{
		Headers: map[string][]string{"Content-Type": {"application/json"}},
		Body:    []byte(`{"html":"<script>alert('m123')</script>"}`),
	}
	rule := conf.MatchRule{MatchType: "xss", Condition: "xss", Target: "body", Content: "m123"}
	res := s.matchXSSRule(rule, "m123", resp, string(resp.Body))
	if res.Hit {
		t.Fatalf("JSON 响应不应判定为 XSS")
	}
}

func TestXSSMarkersFromContent(t *testing.T) {
	got := xssMarkersFromContent(`</script><script>alert(document.domain)</script>`)
	if len(got) != 1 || got[0] != "alert(document.domain)" {
		t.Fatalf("提取 alert 表达式失败: %#v", got)
	}
	got = xssMarkersFromContent("tss2701q\nxssmark999")
	if len(got) != 2 {
		t.Fatalf("多行标记提取失败: %#v", got)
	}
}

func TestXSSJudgeEndToEndEscapedVsExecutable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		escaped bool
		want    bool
	}{
		{"HTML 转义回显不命中", true, false},
		{"原样回显可执行命中", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query().Get("q")
				if tc.escaped {
					q = html.EscapeString(q)
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte("<html><body><div>" + q + "</div></body></html>"))
			}))
			defer srv.Close()
			form := &conf.VulnFormYaml{
				Name:    "xss judge e2e",
				Enabled: true,
				RequestConfigs: []conf.RequestConfig{
					{Method: "GET", Url: "/echo?q={{xss:script}}"},
				},
				MatchRules: []conf.MatchRule{
					{MatchType: "xss", ResponseIndex: 0, Target: "body", Condition: "xss", Content: "{{xssMarker}}"},
				},
			}
			sc := newLocalScanner(t, srv, form, 0)
			_, found, err := sc.Run()
			if err != nil {
				t.Fatalf("扫描出错: %v", err)
			}
			if found != tc.want {
				t.Fatalf("found=%v want %v", found, tc.want)
			}
		})
	}
}
