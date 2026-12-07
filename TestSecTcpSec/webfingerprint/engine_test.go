package webfingerprint

import (
	"strings"
	"testing"
)

func testSample(url, headers, body string) Sample {
	return Sample{
		URL:         url,
		StatusCode:  200,
		HeaderText:  headers,
		ContentType: "text/html; charset=utf-8",
		Body:        []byte(body),
	}
}

func TestDefaultVocabAndRulesLoad(t *testing.T) {
	v := MustVocab()
	if v.Version == 0 {
		t.Fatal("vocab version 未加载")
	}
	for _, id := range []string{"php", "java", "aspx", "wordpress", "thinkphp", "spring", "nginx", "tomcat"} {
		if !v.IsLang(id) && !v.IsTech(id) {
			t.Fatalf("词表缺少 %s", id)
		}
	}
	if !v.IsLang("php") || v.IsTech("php") {
		t.Fatal("php 应只作为语言")
	}
	if got := v.NormalizeTech("WordPress"); got != "wordpress" {
		t.Fatalf("别名归一失败: %s", got)
	}
	if got := v.NormalizeTech("Atlassian Confluence"); got != "confluence" {
		t.Fatalf("别名归一失败: %s", got)
	}
	if got := v.TechByCategory([]string{"wordpress", "nginx"}, "app"); len(got) != 1 || got[0] != "wordpress" {
		t.Fatalf("TechByCategory app 错误: %v", got)
	}
	if got := v.TechByCategory([]string{"wordpress", "nginx"}, "server"); len(got) != 1 || got[0] != "nginx" {
		t.Fatalf("TechByCategory server 错误: %v", got)
	}
	rs := MustRules()
	if len(rs.Rules) < 50 {
		t.Fatalf("内置规则过少: %d", len(rs.Rules))
	}
}

func TestBuildProfilePHPWordPress(t *testing.T) {
	s := testSample("http://example.com/index.php",
		"HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Powered-By: PHP/8.1\r\nSet-Cookie: PHPSESSID=abc; wordpress_logged_in_1=x\r\nContent-Type: text/html\r\n",
		`<meta name="generator" content="WordPress 6.4"><link rel="stylesheet" href="/wp-content/themes/a.css">`)
	p := BuildProfile("http://example.com", []Sample{s}, MustRules(), MustVocab())
	if !p.ConfirmedLangs()["php"] {
		t.Fatalf("未识别 PHP: %s", p.Summary())
	}
	if !p.ConfirmedApps()["wordpress"] {
		t.Fatalf("未识别 WordPress: %s", p.Summary())
	}
	if !p.ConfirmedServers()["nginx"] {
		t.Fatalf("未识别 nginx: %s", p.Summary())
	}
}

func TestBuildProfileJavaSpring(t *testing.T) {
	s := testSample("http://example.com/login",
		"HTTP/1.1 500 Internal Server Error\r\nServer: Apache-Coyote/1.1\r\nSet-Cookie: JSESSIONID=abc\r\nContent-Type: text/html\r\n",
		`<html><body><h1>Whitelabel Error Page</h1><p>org.springframework</p></body></html>`)
	p := BuildProfile("http://example.com", []Sample{s}, MustRules(), MustVocab())
	if !p.ConfirmedLangs()["java"] {
		t.Fatalf("未识别 Java: %s", p.Summary())
	}
	if !p.ConfirmedApps()["spring-framework"] {
		// 2026-10-23 库扩容后，基线 spring 与 Wappalyzer "Spring Framework" 归一合并，
		// 规范 ID 为 spring-framework（旧 ID "spring" 保留为别名，POC 标签两端都兼容）
		t.Fatalf("未识别 Spring: %s", p.Summary())
	}
	if !p.ConfirmedServers()["tomcat"] {
		t.Fatalf("未识别 Tomcat: %s", p.Summary())
	}
}

func TestBuildProfileASPX(t *testing.T) {
	s := testSample("http://example.com/login.aspx",
		"HTTP/1.1 200 OK\r\nServer: Microsoft-IIS/10.0\r\nX-AspNet-Version: 4.0.30319\r\nSet-Cookie: ASP.NET_SessionId=abc\r\nContent-Type: text/html\r\n",
		`<input type="hidden" name="__VIEWSTATE" value="abc" />`)
	p := BuildProfile("http://example.com", []Sample{s}, MustRules(), MustVocab())
	if !p.ConfirmedLangs()["aspx"] {
		t.Fatalf("未识别 ASPX: %s", p.Summary())
	}
	if !p.ConfirmedServers()["microsoft-iis"] {
		// 同上：基线 iis 与 Wappalyzer "Microsoft IIS" 归一合并，规范 ID 为 microsoft-iis
		t.Fatalf("未识别 IIS: %s", p.Summary())
	}
}

func TestImplicationsWordPressPHP(t *testing.T) {
	s := testSample("http://example.com/", "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n",
		`<meta name="generator" content="WordPress 6.4"><link href="/wp-content/x.css">`)
	p := BuildProfile("http://example.com", []Sample{s}, MustRules(), MustVocab())
	if !p.ConfirmedLangs()["php"] {
		t.Fatalf("WordPress 应隐含 PHP: %s", p.Summary())
	}
}

func TestHeaderParseToleratesStatusLine(t *testing.T) {
	h := parseHeaderText("HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Test: a\r\n\tb\r\n")
	if got := h["server"]; len(got) != 1 || got[0] != "nginx" {
		t.Fatalf("server 解析错误: %v", h)
	}
	if got := h["x-test"]; len(got) != 1 || !strings.Contains(got[0], "b") {
		t.Fatalf("折行解析错误: %v", h)
	}
}
