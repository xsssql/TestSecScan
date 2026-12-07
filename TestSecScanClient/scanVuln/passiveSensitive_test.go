package scanVuln

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 被动流量实时敏感信息匹配单测（2026-10-09，CLAUDE.md 3.558）
// ============================================================
// 为什么必须钉住：被动匹配与主动扫描共用同一套规则函数，任何一侧口径漂移都**不会报错**，
// 只会表现为"网页上看得到敏感信息、扫描结果里没有"（漏报）或"静态资源页全是噪声"（误报）。

func TestPassiveSensitiveMatcher_KeywordAndRegex(t *testing.T) {
	m := &PassiveSensitiveMatcher{
		hits: []conf.SpecialRule{
			// 多关键字：>=2 个命中才算命中（与主动扫描同一阈值语义）
			{"match": "keyword", "location": "body", "keyword": "password\npasswd\npwd", "describe": "密码信息", "isOpen": "true"},
			// 单关键字：命中 1 个即命中
			{"match": "keyword", "location": "body", "keyword": "AKIA", "describe": "云密钥", "isOpen": "true"},
			// 正则
			{"match": "regular", "location": "body", "keyword": `[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`, "describe": "邮箱地址", "isOpen": "true"},
		},
	}

	// ① 多关键字只命中 1 个 ⇒ 不报（阈值保护，避免把普通页面当泄露）
	if got := m.Check("GET", "http://a.com/x", "the password field"); len(got) != 0 {
		t.Fatalf("只命中 1 个关键字不应上报，got=%+v", got)
	}
	// ② 命中 2 个 ⇒ 上报，且带回实际命中的关键字
	got := m.Check("GET", "http://a.com/x", "password=1&passwd=2")
	if len(got) != 1 || got[0].Describe != "密码信息" || len(got[0].Keywords) != 2 {
		t.Fatalf("多关键字命中口径不对: %+v", got)
	}
	// ③ 单关键字
	got = m.Check("GET", "http://a.com/x", "key=AKIAIOSFODNN7")
	if len(got) != 1 || got[0].Describe != "云密钥" || got[0].Keywords[0] != "AKIA" {
		t.Fatalf("单关键字命中口径不对: %+v", got)
	}
	// ④ 正则命中（关键字 = 实际命中的子串，供 GUI 高亮）。
	// 2026-11-21 换成真实域名做正例：占位邮箱闸门（sensitiveHitIsPlaceholderEmail）把
	// @example.com 这类 RFC 2606 保留域判为非泄露（Apache server-info 默认页误报的根因）。
	got = m.Check("GET", "http://a.com/x", "contact: admin@acme-corp.cn please")
	if len(got) != 1 || got[0].Describe != "邮箱地址" || !strings.Contains(got[0].Keywords[0], "@acme-corp.cn") {
		t.Fatalf("正则命中口径不对: %+v", got)
	}
	// ⑥ 规则文本要能落到明细（GUI 展示"匹配公式"）
	if !strings.Contains(got[0].RuleText, "邮箱地址") {
		t.Fatalf("RuleText 应包含规则描述: %q", got[0].RuleText)
	}

	// ⑦ 占位邮箱不构成泄露（2026-11-21）：@example.com 被占位邮箱闸门拦下
	//（Apache server-info 默认页的 ServerAdmin admin@example.com 误报即此类）
	got = m.Check("GET", "http://a.com/x", "contact: admin@example.com please")
	if len(got) != 0 {
		t.Fatalf("占位邮箱应被闸门跳过: %+v", got)
	}
}

func TestPassiveSensitiveMatcher_WhitelistAndEmpty(t *testing.T) {
	m := &PassiveSensitiveMatcher{
		hits: []conf.SpecialRule{
			{"match": "keyword", "keyword": "password\npasswd", "describe": "密码信息", "isOpen": "true"},
		},
		white: []conf.SpecialRule{
			{"type": "白名单路径", "keyword": ".css\n.js", "isOpen": "true"},
			{"type": "白名单域名", "keyword": ".baidu.com", "isOpen": "true"},
		},
	}
	content := "password=admin&passwd=admin"
	// 普通页面：命中
	if got := m.Check("GET", "http://a.com/login", content); len(got) != 1 {
		t.Fatalf("普通页面应命中: %+v", got)
	}
	// 静态资源（白名单路径）：即使内容命中也不报 —— 否则每个 CSS/JS 都会变成"敏感信息泄露"
	if got := m.Check("GET", "http://a.com/app.css", content); len(got) != 0 {
		t.Fatalf("白名单路径不应上报: %+v", got)
	}
	// 白名单域名：带前导点的关键字同时命中裸域（既有修复，被动侧也要继承）
	for _, u := range []string{"http://www.baidu.com/x", "http://baidu.com/x"} {
		if got := m.Check("GET", u, content); len(got) != 0 {
			t.Fatalf("白名单域名 %s 不应上报: %+v", u, got)
		}
	}
	// 空内容 / 空匹配器：不报（ForTraffic 是热路径，这里必须最省）
	if got := m.Check("GET", "http://a.com/x", "   "); len(got) != 0 {
		t.Fatalf("空内容不应上报: %+v", got)
	}
	var nilMatcher *PassiveSensitiveMatcher
	if !nilMatcher.Empty() {
		t.Fatal("nil 匹配器必须视为 Empty")
	}
	if got := nilMatcher.Check("GET", "http://a.com/x", content); got != nil {
		t.Fatalf("nil 匹配器不应命中: %+v", got)
	}
}

func TestSensitiveWhitelistHit_口径与主动扫描一致(t *testing.T) {
	// 路径类规则里的 `:` 语义是"URL 路径含冒号 = 编码垃圾路径" ⇒ **不得**被主机端口触发
	// （这是 2026-09-20 的真实事故修复，被动侧复用同一函数，这里当回归护栏）
	rules := []conf.SpecialRule{
		{"type": "白名单路径", "keyword": ":", "isOpen": "true"},
		{"type": "白名单域名", "keyword": ".internal.corp", "isOpen": "true"},
	}
	if _, hit := sensitiveWhitelistHit(rules, "http://10.10.10.192:811/任意路径"); hit {
		t.Fatal("带端口的主机不应命中白名单路径规则（端口冒号不是路径的一部分）")
	}
	if _, hit := sensitiveWhitelistHit(rules, "http://a.internal.corp/api"); !hit {
		t.Fatal("白名单域名应命中子域")
	}
	// 停用规则（isOpen=false）不生效
	if _, hit := sensitiveWhitelistHit([]conf.SpecialRule{{"type": "白名单域名", "keyword": ".x.com", "isOpen": "false"}}, "http://a.x.com/"); hit {
		t.Fatal("已停用的白名单规则不应生效")
	}
}

func TestBuildPassiveSensitiveDetail(t *testing.T) {
	m := &PassiveSensitiveMatcher{
		form: &conf.VulnFormYaml{
			VulnIde:         "vuln-000007",
			Name:            "敏感信息泄露",
			Level:           "high",
			Description:     "页面泄露了敏感信息",
			Solution:        "移除敏感信息",
			DefaultLanguage: "cn",
		},
	}
	hit := PassiveSensitiveHit{Describe: "密码信息", RuleText: "密码信息[keyword]", Keywords: []string{"password", "passwd"}}
	d := m.BuildPassiveSensitiveDetail(
		conf.NewWebScanTaskConfig{TaskIde: "task-1"}, "GET",
		"http://a.com/login?id=1", "password=admin&passwd=admin", hit, "",
		"capHttp-abc", []byte("GET /login?id=1 HTTP/1.1\r\nHost: a.com\r\n\r\n"),
		[]byte("HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\npassword=admin"))

	if d.VulnIde != "vuln-000007" || d.TaskIde != "task-1" {
		t.Fatalf("归属字段不对: %+v", d)
	}
	if d.VulnHash == "" {
		t.Fatal("VulnHash 不能为空（主动/被动同一条漏洞要靠它去重对齐）")
	}
	if d.Rank != "3" {
		t.Fatalf("level=high 应映射为高危(3)，got=%q", d.Rank)
	}
	if d.DomainName != "a.com" {
		t.Fatalf("DomainName 应为主机名（不含端口/路径），got=%q", d.DomainName)
	}
	if len(d.SensitiveKeywords) != 2 || d.SensitiveMatchRule == "" || d.SensitiveText == "" {
		t.Fatalf("敏感信息高亮三件套缺失: %+v", d)
	}
	if !strings.Contains(d.IssueDescription, "密码信息") {
		t.Fatalf("描述应包含规则描述: %q", d.IssueDescription)
	}
	// 原始包回溯（2026-10-21）：DomainID 必须随明细上报，原始请求/响应也要带上
	if d.DomainID != "capHttp-abc" {
		t.Fatalf("DomainID 应为触发命中的被动流量包标识, got=%q", d.DomainID)
	}
	if len(d.Requests) != 1 || !strings.Contains(d.Requests[0].RequestData, "GET /login") ||
		!strings.Contains(d.Requests[0].ResponseData, "password=admin") {
		t.Fatalf("原始请求/响应报文缺失: %+v", d.Requests)
	}
	// 同样 URL + 同样模板 ⇒ 哈希稳定（否则每次进 ForTraffic 都会当成新漏洞）
	d2 := m.BuildPassiveSensitiveDetail(
		conf.NewWebScanTaskConfig{TaskIde: "task-1"}, "GET",
		"http://a.com/login?id=1", "password=admin&passwd=admin", hit, "",
		"capHttp-abc", nil, nil)
	if d2.VulnHash != d.VulnHash {
		t.Fatalf("同一流量的 VulnHash 必须稳定: %q vs %q", d.VulnHash, d2.VulnHash)
	}
}
