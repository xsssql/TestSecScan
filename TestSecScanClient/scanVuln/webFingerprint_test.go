package scanVuln

import (
	"strings"
	"testing"

	"github.com/TestSecScanClient/confType"
)

func TestBuildWebFingerprintProfilesFromFlows(t *testing.T) {
	flows := []confType.HttpCapturedFlow{
		{
			IdeTraffic:         "capHttp-1",
			Domain:             "http://example.com",
			URL:                "http://example.com/index.php",
			StatusCode:         200,
			ResMIME:            "text/html",
			Title:              "Home",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Powered-By: PHP/8.1\r\nSet-Cookie: PHPSESSID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<meta name="generator" content="WordPress 6.4"><link href="/wp-content/x.css">`),
		},
		{
			IdeTraffic:         "capHttp-2",
			Domain:             "http://other.example.com",
			URL:                "http://other.example.com/login",
			StatusCode:         200,
			ResMIME:            "text/html",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: Apache-Coyote/1.1\r\nSet-Cookie: JSESSIONID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<h1>Whitelabel Error Page</h1>`),
		},
	}

	samples := collectWebFingerprintSamples(confType.NewWebScanTaskConfig{}, flows)
	profiles := buildWebFingerprintProfilesFromSamples(samples, nil, nil)
	if len(profiles) != 2 {
		t.Fatalf("期望 2 个域名画像，实际 %d", len(profiles))
	}
	php := profiles["http://example.com"]
	if php == nil || !php.ConfirmedLangs()["php"] || !php.ConfirmedApps()["wordpress"] {
		t.Fatalf("PHP/WordPress 画像错误: %+v", php)
	}
	java := profiles["http://other.example.com"]
	// 2026-10-24：库扩容后基线 spring 与 Wappalyzer "Spring Framework" 归一合并，
	// 规范 ID 为 spring-framework（旧 ID "spring" 保留为别名，POC 标签两端兼容）
	if java == nil || !java.ConfirmedLangs()["java"] || !java.ConfirmedApps()["spring-framework"] {
		t.Fatalf("Java/Spring 画像错误: %+v", java)
	}

	tags := webFingerprintTagsOf(confType.VulnFormYaml{
		Lang: []string{"php"}, Tech: []string{"wordpress"}, TagStatus: "manual",
	})
	if len(tags.Lang) != 1 || tags.Lang[0] != "php" || tags.Status != "manual" {
		t.Fatalf("POC 标签适配错误: %+v", tags)
	}
}

func TestBuildWebFingerprintPackPlanSkipsPerDomain(t *testing.T) {
	packs := []confType.HttpCapturedFlow{
		{
			IdeTraffic: "capHttp-1", Domain: "http://php.example", URL: "http://php.example/",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			RequestHeadersRaw: []byte("Host: php.example\r\n"),
		},
		{
			IdeTraffic: "capHttp-2", Domain: "http://java.example", URL: "http://java.example/",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			RequestHeadersRaw: []byte("Host: java.example\r\n"),
		},
	}
	normalPocs := []confType.VulnFormYaml{
		{VulnIde: "poc-php", Lang: []string{"php"}, TestDepth: "single-domain"},
		{VulnIde: "poc-java", Lang: []string{"java"}, TestDepth: "single-domain"},
		{VulnIde: "poc-all", Lang: []string{"all"}, TestDepth: "single-domain"},
	}
	plan := &webFingerprintPlan{
		ApplicableByDomain: map[string]map[string]bool{
			"http://php.example":  {"poc-java": false},
			"http://java.example": {"poc-php": false},
		},
	}
	weights := map[string]int64{"poc-php": 2, "poc-java": 3, "poc-all": 1}
	totals, work := buildWebFingerprintPackPlan(packs, normalPocs, nil, map[string]bool{}, weights, plan)
	if len(totals) != 2 {
		t.Fatalf("期望 2 个目标包，实际 %d: %v", len(totals), totals)
	}
	for hash, n := range totals {
		if n != 2 {
			t.Fatalf("目标包 %s 应各有 2 个适用 POC，实际 %d", hash, n)
		}
	}
	if work != 2+1+3+1 {
		t.Fatalf("适用工作量错误: %d", work)
	}
	if !plan.allows("http://unknown.example", "poc-php") {
		t.Fatal("未知域名应默认适用")
	}
	if plan.allows("http://php.example", "poc-java") {
		t.Fatal("php 域名的 java POC 应被跳过")
	}
	if got := plan.packTotal("not-exist", 9); got != 9 {
		t.Fatalf("未知包应回退 fallback，实际 %d", got)
	}
}

func TestRunWebFingerprintFilterOnMode(t *testing.T) {
	oldMode := confType.GConf.Conf.WebFingerprintMode
	oldProbe := confType.GConf.Conf.WebFingerprintActiveProbe
	confType.GConf.Conf.WebFingerprintMode = "on"
	confType.GConf.Conf.WebFingerprintActiveProbe = false
	defer func() {
		confType.GConf.Conf.WebFingerprintMode = oldMode
		confType.GConf.Conf.WebFingerprintActiveProbe = oldProbe
	}()

	flows := []confType.HttpCapturedFlow{
		{
			IdeTraffic: "capHttp-1", Domain: "http://example.com", URL: "http://example.com/",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Powered-By: PHP/8.1\r\nSet-Cookie: PHPSESSID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<meta name="generator" content="WordPress 6.4"><link href="/wp-content/x.css">`),
		},
		{
			IdeTraffic: "capHttp-2", Domain: "http://other.example.com", URL: "http://other.example.com/",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: Apache-Coyote/1.1\r\nSet-Cookie: JSESSIONID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<h1>Whitelabel Error Page</h1>`),
		},
	}
	pocs := []confType.VulnFormYaml{
		{VulnIde: "poc-php", Lang: []string{"php"}, TestDepth: "single-domain"},
		{VulnIde: "poc-java", Lang: []string{"java"}, TestDepth: "single-domain"},
		{VulnIde: "poc-all", Lang: []string{"all"}, TestDepth: "single-domain"},
	}
	weights := map[string]int64{"poc-php": 2, "poc-java": 3, "poc-all": 1}
	task := confType.NewWebScanTaskConfig{TaskIde: "test-fp", TaskName: "test", SourceUUID: "test-node"}
	plan := runWebFingerprintFilter(task, flows, pocs, pocs, nil, map[string]bool{}, weights)
	if plan == nil || !plan.On {
		t.Fatalf("on 模式应返回计划: %+v", plan)
	}
	if plan.allows("http://example.com", "poc-java") {
		t.Fatal("PHP 域名不应允许 Java POC")
	}
	if plan.allows("http://other.example.com", "poc-php") {
		t.Fatal("Java 域名不应允许 PHP POC")
	}
	if plan.Stats.Skip != 2 || plan.Stats.Run != 4 {
		t.Fatalf("统计错误: %+v", plan.Stats)
	}
	if len(plan.SkippedPocIDs) != 0 {
		t.Fatalf("每个 POC 都在某个域名上适用，不应进入全局跳过清单: %v", plan.SkippedPocIDs)
	}
	if len(plan.PackTotalByHash) != 2 {
		t.Fatalf("应有 2 个目标包: %v", plan.PackTotalByHash)
	}
	for h, n := range plan.PackTotalByHash {
		if n != 2 {
			t.Fatalf("目标包 %s 应有 2 个适用 POC，实际 %d", h, n)
		}
	}
	if plan.ApplicableWork != 7 {
		t.Fatalf("适用工作量应为 7，实际 %d", plan.ApplicableWork)
	}
}

func TestWebFingerprintTaskOverrides(t *testing.T) {
	oldMode := confType.GConf.Conf.WebFingerprintMode
	oldProbe := confType.GConf.Conf.WebFingerprintActiveProbe
	confType.GConf.Conf.WebFingerprintMode = "dry-run"
	confType.GConf.Conf.WebFingerprintActiveProbe = true
	defer func() {
		confType.GConf.Conf.WebFingerprintMode = oldMode
		confType.GConf.Conf.WebFingerprintActiveProbe = oldProbe
	}()

	task := confType.NewWebScanTaskConfig{FingerprintFilterMode: "on"}
	if got := webFingerprintModeForTask(&task); got != "on" {
		t.Fatalf("任务级 on 未生效: %s", got)
	}
	task.FingerprintFilterMode = ""
	if got := webFingerprintModeForTask(&task); got != "dry-run" {
		t.Fatalf("空模式应跟随节点配置: %s", got)
	}
	yes := true
	no := false
	task.FingerprintActiveProbe = &yes
	if !webFingerprintActiveProbeForTask(&task) {
		t.Fatal("任务级主动探测 true 未生效")
	}
	task.FingerprintActiveProbe = &no
	if webFingerprintActiveProbeForTask(&task) {
		t.Fatal("任务级主动探测 false 未生效")
	}
}

func TestWebFingerprintPathLevelProfiles(t *testing.T) {
	oldMode := confType.GConf.Conf.WebFingerprintMode
	oldProbe := confType.GConf.Conf.WebFingerprintActiveProbe
	confType.GConf.Conf.WebFingerprintMode = "on"
	confType.GConf.Conf.WebFingerprintActiveProbe = false
	defer func() {
		confType.GConf.Conf.WebFingerprintMode = oldMode
		confType.GConf.Conf.WebFingerprintActiveProbe = oldProbe
	}()

	flows := []confType.HttpCapturedFlow{
		{
			IdeTraffic: "capHttp-root", Domain: "http://mixed.example", URL: "http://mixed.example/",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: Apache-Coyote/1.1\r\nSet-Cookie: JSESSIONID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<h1>Whitelabel Error Page</h1>`),
		},
		{
			IdeTraffic: "capHttp-blog", Domain: "http://mixed.example", URL: "http://mixed.example/blog/index.php",
			Method: "GET", ResMIME: "text/html", RootPath: "/",
			ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Powered-By: PHP/8.1\r\nSet-Cookie: PHPSESSID=abc\r\nContent-Type: text/html\r\n",
			ResponseBody:       []byte(`<meta name="generator" content="WordPress 6.4"><link href="/wp-content/x.css">`),
		},
	}
	pocs := []confType.VulnFormYaml{
		{VulnIde: "poc-php", Lang: []string{"php"}, TestDepth: "pack"},
		{VulnIde: "poc-java", Lang: []string{"java"}, TestDepth: "pack"},
	}
	task := confType.NewWebScanTaskConfig{TaskIde: "test-path", TaskName: "test", SourceUUID: "node"}
	plan := runWebFingerprintFilter(task, flows, pocs, pocs, nil, map[string]bool{}, map[string]int64{"poc-php": 1, "poc-java": 1})
	if plan == nil || !plan.On {
		t.Fatalf("path plan 为空: %+v", plan)
	}
	// 根路径：域名级画像同时含 Java+PHP，两个 POC 都允许（保守）。
	if !plan.allowsURL("http://mixed.example", "http://mixed.example/", "poc-php") ||
		!plan.allowsURL("http://mixed.example", "http://mixed.example/", "poc-java") {
		t.Fatal("根路径应回退域名画像，两个 POC 都允许")
	}
	// /blog/：路径级画像只有 PHP/WordPress，Java POC 应被跳过。
	if !plan.allowsURL("http://mixed.example", "http://mixed.example/blog/index.php", "poc-php") {
		t.Fatal("PHP POC 在 /blog/ 应允许")
	}
	if plan.allowsURL("http://mixed.example", "http://mixed.example/blog/index.php", "poc-java") {
		t.Fatal("Java POC 在 /blog/ 应被跳过")
	}
}

func TestWebFingerprintProbeHelpers(t *testing.T) {
	if got := webFingerprintRootURL("http://example.com:8080", "/pass/"); got != "http://example.com:8080/pass/" {
		t.Fatalf("根 URL 错误: %s", got)
	}
	flow := confType.HttpCapturedFlow{
		RequestHeadersRaw: []byte("GET / HTTP/1.1\r\nHost: example.com\r\nCookie: a=1; b=2\r\nAuthorization: Bearer x\r\nContent-Length: 0\r\nUser-Agent: test\r\n"),
	}
	headers, cookie := webFingerprintProbeHeaders(flow)
	if cookie != "a=1; b=2" {
		t.Fatalf("Cookie 提取错误: %q", cookie)
	}
	if strings.Contains(strings.ToLower(headers), "host:") ||
		strings.Contains(strings.ToLower(headers), "content-length:") ||
		strings.Contains(strings.ToLower(headers), "cookie:") {
		t.Fatalf("探测头未剔除干扰项: %s", headers)
	}
	if !strings.Contains(headers, "Authorization: Bearer x") || !strings.Contains(headers, "User-Agent: test") {
		t.Fatalf("探测头丢失认证/UA: %s", headers)
	}
}
