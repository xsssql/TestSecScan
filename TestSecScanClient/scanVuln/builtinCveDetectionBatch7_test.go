package scanVuln

// builtinCveDetectionBatch7_test.go —— 第七批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 本批 3 份都是"未认证 + 端点/机制由 NVD 描述"的模版（XWiki 的端点与参数由 NVD 明确给出；
// OFBiz 与 Jira 的机制由 NVD 描述、具体请求形态按公开 PoC/NVD 路径构造）。这里验证判定链路：
//   · XWiki：`text` 参数里注入 {{async}}{{groovy}} 宏 → Groovy 执行并回显标记；
//     护栏同时断言"请求里不能出现未编码的 {{ }} 字面量"（否则会被扫描节点自身模板引擎吞掉）。
//   · OFBiz：groovyProgram 抛异常把 id 输出带进错误页。
//   · Jira：/WEB-INF/web.xml 可读（含编码点变体）。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBuiltinCveDetectionBatch7 第七批模版的"有漏洞特征必命中 / 已修复必不命中"
func TestBuiltinCveDetectionBatch7(t *testing.T) {
	cases := []struct {
		vulnIde      string
		desc         string
		vulnHandler  http.HandlerFunc
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2025-24893",
			desc:    "XWiki SolrSearch：text 参数注入 async+groovy 宏，Groovy 回显标记",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				text := r.URL.Query().Get("text")
				if strings.Contains(r.URL.Path, "/xwiki/bin/get/Main/SolrSearch") &&
					strings.Contains(text, "groovy") && strings.Contains(text, "TSS-24893-MARKER") {
					// 模拟模板被求值：println 的输出进入 RSS 响应
					_, _ = w.Write([]byte(`<rss><channel><item><description>TSS-24893-MARKER</description></item></channel></rss>`))
					return
				}
				_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`<rss><channel><item><title>Search results</title></item></channel></rss>`))
			},
		},
		{
			vulnIde: "vuln-cve-2024-38856",
			desc:    "Apache OFBiz：ProgramExport 屏幕执行 Groovy，抛异常带出 id 输出",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(r.URL.Path, "ProgramExport") &&
					strings.Contains(string(body), "groovyProgram") && strings.Contains(string(body), "execute") {
					// 模拟：Groovy 抛出的异常被渲染进错误页，堆栈里含命令输出
					_, _ = w.Write([]byte(`<html><body><h1>Error</h1><pre>java.lang.Exception: uid=0(root) gid=0(root) groups=0(root)
	at org.apache.ofbiz.webapp.event.EventHandlerException</pre></body></html>`))
					return
				}
				http.Error(w, "Forbidden", http.StatusForbidden)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "Forbidden", http.StatusForbidden)
			},
		},
		{
			vulnIde: "vuln-cve-2021-26086",
			desc:    "Jira：/WEB-INF/web.xml 可未认证读取",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "WEB-INF/web.xml") {
					_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><web-app><servlet><servlet-name>Seraph</servlet-name></servlet></web-app>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "not found", http.StatusNotFound)
			},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			if found, _ := runBuiltinTemplate(t, c.vulnIde, c.vulnHandler); !found {
				t.Fatalf("[%s] 靶标表现出漏洞特征时应命中，实际未命中（%s）", c.vulnIde, c.desc)
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, c.fixedHandler); found {
				t.Fatalf("[%s] 靶标已修复/正常时不应命中（%s）—— 该模版会产生误报", c.vulnIde, c.desc)
			}
		})
	}
}

// TestXWikiTemplateKeepsBracesEncoded XWiki 模版的 {{ }} 必须以 %7B%7D 形式出现在 URL 里。
//
// 为什么单独测：扫描节点自己的模板引擎会把 **未编码** 的 {{...}} 当变量渲染（{{groovy}} 会被
// 当成未知函数或直接吃掉），一旦有人"好心"把 %7B%7D 改回 {{ }} 以便阅读，模版就会静默失效。
// 这里直接断言服务端收到的原始查询串里没有裸 {{ 或 }}，但解码后确实含 {{async}}/{{groovy}}。
func TestXWikiTemplateKeepsBracesEncoded(t *testing.T) {
	var rawQuery, decodedText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawQuery = r.URL.RawQuery
		decodedText = r.URL.Query().Get("text")
		_, _ = w.Write([]byte("TSS-24893-MARKER"))
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2025-24893"), 200)
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("应命中（靶标无条件回显标记），found=%v err=%v", found, err)
	}
	if strings.Contains(rawQuery, "{{") || strings.Contains(rawQuery, "}}") {
		t.Fatalf("原始查询串里出现了未编码的 {{ }}，会被扫描节点模板引擎吞掉：%s", rawQuery)
	}
	if !strings.Contains(decodedText, "{{async") || !strings.Contains(decodedText, "{{groovy") {
		t.Fatalf("解码后应含 {{async}}/{{groovy}} 宏，实际 %q", decodedText)
	}
}
