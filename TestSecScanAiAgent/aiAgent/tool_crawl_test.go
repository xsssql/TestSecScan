package aiAgent

import (
	"context"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestCrawlResolveURL 相对/绝对 URL 解析与协议过滤
func TestCrawlResolveURL(t *testing.T) {
	base := "http://10.0.0.1:8080/app/index.php"
	cases := []struct {
		ref  string
		want string
	}{
		{"/admin/list", "http://10.0.0.1:8080/admin/list"},
		{"detail.php?id=1", "http://10.0.0.1:8080/app/detail.php?id=1"},
		{"http://10.0.0.1:8080/api/v1/x", "http://10.0.0.1:8080/api/v1/x"},
		{"javascript:void(0)", ""},
		{"mailto:a@b.com", ""},
		{"#anchor", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := resolveCrawlURL(base, c.ref); got != c.want {
			t.Errorf("resolveCrawlURL(%q) = %q, want %q", c.ref, got, c.want)
		}
	}
}

// TestCrawlSameOrigin 同源判定
func TestCrawlSameOrigin(t *testing.T) {
	origin := "http://10.0.0.1:8080"
	if !isSameOrigin("http://10.0.0.1:8080/a/b", origin) {
		t.Error("同 host:port 应同源")
	}
	if isSameOrigin("http://10.0.0.1:9090/a", origin) {
		t.Error("端口不同不应同源")
	}
	if isSameOrigin("http://evil.com/a", origin) {
		t.Error("域名不同不应同源")
	}
}

// TestCrawlExtractHTMLEntities 链接/表单/script src 提取
func TestCrawlExtractHTMLEntities(t *testing.T) {
	page := "http://t.local/index.html"
	html := `<html><head><title> 测试 站点 </title>
	<link rel="stylesheet" href="/static/a.css">
	<script src="/js/app.js"></script></head>
	<body>
	<a href="/admin/list">管理</a>
	<a href="http://other.com/x">外链</a>
	<a href="javascript:void(0)">空</a>
	<form action="/login.php" method="post">
	  <input name="username"><input type="password" name="password"><textarea name="note"></textarea>
	</form>
	</body></html>`

	links, forms, scripts := extractHTMLEntities(html, page)
	if len(forms) != 1 {
		t.Fatalf("表单数应为 1，实际 %d", len(forms))
	}
	f := forms[0]
	if f.Method != "POST" {
		t.Errorf("表单方法应为 POST，实际 %s", f.Method)
	}
	if f.Action != "http://t.local/login.php" {
		t.Errorf("表单 action 解析错误: %s", f.Action)
	}
	if strings.Join(f.Params, ",") != "username,password,note" {
		t.Errorf("表单参数解析错误: %v", f.Params)
	}
	if len(scripts) != 1 || scripts[0] != "/js/app.js" {
		t.Errorf("script src 解析错误: %v", scripts)
	}
	hasAdmin := false
	for _, l := range links {
		if l == "/admin/list" {
			hasAdmin = true
		}
	}
	if !hasAdmin {
		t.Errorf("链接应含 /admin/list，实际 %v", links)
	}
	if got := extractHTMLTitle(html); got != "测试 站点" {
		t.Errorf("title 提取错误: %q", got)
	}
}

// TestCrawlExtractEndpoints 接口端点提取（fetch/axios/ajax/url:/通用路径 + 静态资源过滤）
func TestCrawlExtractEndpoints(t *testing.T) {
	base := "http://10.0.0.1:8080/app.js"
	js := `
	fetch("/api/user/list");
	axios.get('/v1/orders');
	$.ajax({ url: "/admin/export", type: "POST" });
	var img = "/static/logo.png";
	var css = "https://cdn.example.com/x.css";
	var ext = "http://10.0.0.1:8080/api/v2/status";
	var third = "https://google-analytics.com/collect";
	`
	eps := extractEndpoints(js, base)
	joined := strings.Join(eps, "\n")

	for _, want := range []string{
		"http://10.0.0.1:8080/api/user/list",
		"http://10.0.0.1:8080/v1/orders",
		"http://10.0.0.1:8080/admin/export",
		"http://10.0.0.1:8080/api/v2/status",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("应提取端点 %s，实际:\n%s", want, joined)
		}
	}
	for _, bad := range []string{"logo.png", "x.css", "google-analytics"} {
		if strings.Contains(joined, bad) {
			t.Errorf("不应提取静态/第三方资源 %s，实际:\n%s", bad, joined)
		}
	}
}

// TestCrawlToolRegisteredAndSurvivesWhitelist 工具注册 + 技能白名单强制保留（与 report_vuln 同款防回归）
func TestCrawlToolRegisteredAndSurvivesWhitelist(t *testing.T) {
	tool := getToolByName(buildToolRegistry(), "crawl_site")
	if tool == nil {
		t.Fatal("crawl_site 未注册")
	}
	if tool.Perm != PermSafe {
		t.Errorf("crawl_site 应为 PermSafe（只发 GET 只读）, got %v", tool.Perm)
	}

	// 模拟真实控制器技能白名单（不含 crawl_site）：必须被强制保留，否则任务级渗透退化为只能测手选流量包
	whitelist := []string{"http_request", "extract_regex", "oob_check_hits"}
	for _, n := range whitelist {
		if n == "crawl_site" {
			t.Fatal("测试前置错误：白名单不应包含 crawl_site")
		}
	}
	s := newSession(conf.AiPentestTask{SkillToolNames: whitelist}, conf.AiConfig{}, nil, "")
	if getToolByName(s.Tools, "crawl_site") == nil {
		t.Fatal("技能白名单非空时 crawl_site 被过滤：任务级入口发现不可用（回归）")
	}
}

// TestCrawlMissingURL 缺 url 应报错而非 panic
func TestCrawlMissingURL(t *testing.T) {
	s := &Session{}
	res := executeCrawlSite(nil, map[string]any{}, s)
	if res.Success {
		t.Error("缺 url 应失败")
	}
}

// TestCrawlFirstOpeningGuards 开场入口收集的前置条件（2026-09-13）：
// 仅任务级 + 有种子 URL 才执行；其余情况不执行、不注入消息、不触发浏览器/网络。
func TestCrawlFirstOpeningGuards(t *testing.T) {
	// 非任务级（漏洞验证）：不执行
	s1 := &Session{Task: conf.AiPentestTask{TaskLevel: false, SeedUrls: []string{"http://127.0.0.1/"}}}
	if s1.crawlFirstOpening(context.Background()) {
		t.Error("非任务级会话不应执行开场入口收集")
	}
	if len(s1.Messages) != 0 {
		t.Errorf("非任务级会话不应注入消息，实际 %d 条", len(s1.Messages))
	}
	// 任务级但无种子 URL：不执行
	s2 := &Session{Task: conf.AiPentestTask{TaskLevel: true}}
	if s2.crawlFirstOpening(context.Background()) {
		t.Error("无种子 URL 时不应执行开场入口收集")
	}
	if len(s2.Messages) != 0 {
		t.Errorf("无种子时不应注入消息，实际 %d 条", len(s2.Messages))
	}
	// 任务级但种子为空白串：不执行
	s3 := &Session{Task: conf.AiPentestTask{TaskLevel: true, SeedUrls: []string{"  ", ""}}}
	if s3.crawlFirstOpening(context.Background()) {
		t.Error("种子为空白时不应执行开场入口收集")
	}
}
