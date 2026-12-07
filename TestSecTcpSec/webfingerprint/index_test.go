package webfingerprint

// index_test.go —— 2026-10-23 扩容配套测试：
//   - AC 自动机与逐条 contains 的结果一致性（随机对照）；
//   - 正则预过滤不漏（prefilter 与直接求值等价）；
//   - AND 组 / response / md5 / not_contains / 新维度的匹配行为。

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// mustTestVocab / mustTestRules 测试专用：从内联 JSON 构建词表与规则集。
func mustTestVocab(t *testing.T) *Vocab {
	t.Helper()
	v, err := LoadVocabFromBytes([]byte(`{"version":2,"langs":[{"id":"php","nameCn":"PHP"}],"techs":[
		{"id":"safedog","category":"waf","nameCn":"安全狗"},
		{"id":"linux","category":"os","nameCn":"Linux"},
		{"id":"typecho","category":"app","nameCn":"Typecho"},
		{"id":"nginx","category":"server","nameCn":"Nginx"},
		{"id":"cloudflare","category":"cdn","nameCn":"Cloudflare"},
		{"id":"router","category":"device","nameCn":"路由器"},
		{"id":"wordpress","category":"app","implies":["php"],"nameCn":"WordPress","aliases":["wp"]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustTestRules(t *testing.T, raw string) *RuleSet {
	t.Helper()
	rs, err := LoadRuleSetFromBytes([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestACMatcherBasic(t *testing.T) {
	m := newACMatcher()
	pats := []string{"php", "wordpress", "wp-content", "thinkphp", "hp"}
	idxOf := map[string]int{}
	for _, p := range pats {
		idxOf[p] = m.add(p)
	}
	m.build()
	hits := map[int]bool{}
	m.find("the quick wordpress wp-content thunk hp", func(pi int) { hits[pi] = true })
	// wordpress / wp-content / hp 必命中；thinkphp 含子串 hp 但不含 thinkphp
	for _, want := range []string{"wordpress", "wp-content", "hp"} {
		if !hits[idxOf[want]] {
			t.Fatalf("AC 漏命中 %q", want)
		}
	}
	if hits[idxOf["thinkphp"]] {
		t.Fatalf("AC 误命中 thinkphp")
	}
	if hits[idxOf["php"]] {
		t.Fatalf("AC 误命中 php（文本无独立 php 子串）")
	}
}

func TestACMassiveConsistency(t *testing.T) {
	// 构造 3000 个模式，对照 strings.Contains 全量扫描
	m := newACMatcher()
	pats := make([]string, 0, 3000)
	for i := 0; i < 3000; i++ {
		p := fmt.Sprintf("/path/%d/feature%d", i, i%97)
		pats = append(pats, p)
		m.add(p)
	}
	m.build()
	text := strings.Repeat("xx /path/100/feature4 yy /path/2999/feature2 zz ", 50)
	want := map[int]bool{}
	for i, p := range pats {
		if strings.Contains(text, p) {
			want[i] = true
		}
	}
	got := map[int]bool{}
	m.find(text, func(pi int) { got[pi] = true })
	if len(want) != len(got) {
		t.Fatalf("AC 命中数不一致: want %d got %d", len(want), len(got))
	}
	for i := range want {
		if !got[i] {
			t.Fatalf("AC 漏命中模式 %d", i)
		}
	}
}

func TestRegexPrefilterNoFalseNegative(t *testing.T) {
	cases := []struct{ pattern, body string }{
		{"(?i)Apache.*Tomcat", "running Apache and Tomcat here"},
		{"(?i)<meta[^>]+name=[\"']generator[\"']", `<META NAME="generator" content="x">`},
		{`/wp-(?:includes|content)/`, "see /wp-includes/js here"},
		{"JBoss(AS)?-([^/^s]+)", "header JBoss-4.2 value"},
		{"^nginx", "nginx/1.18"},
		{`\.(php|phtml)(\?|$)`, "index.php?a=1"},
	}
	for _, c := range cases {
		pre := regexPrefilter(c.pattern)
		if pre != "" && !strings.Contains(strings.ToLower(c.body), pre) {
			t.Fatalf("预过滤漏报: pattern=%q pre=%q body=%q", c.pattern, pre, c.body)
		}
		// 有预过滤时 matchString 结果必须与无预过滤一致
		re, err := regexp.Compile(c.pattern)
		if err != nil {
			t.Fatalf("测试正则非法 %q: %v", c.pattern, err)
		}
		r1 := &MatchRule{Match: "regex", Value: c.pattern, re: re}
		r2 := &MatchRule{Match: "regex", Value: c.pattern, re: re, rePre: pre}
		if r1.matchString(c.body) != r2.matchString(c.body) {
			t.Fatalf("预过滤改变结果: pattern=%q", c.pattern)
		}
	}
}

func TestBuildProfileDimsAndGroup(t *testing.T) {
	vocab := mustTestVocab(t)
	rules := mustTestRules(t, `{"version":2,"rules":[
		{"id":"t1","dim":"waf","tech":"safedog","source":"header","header":"Server","match":"contains","value":"Safedog","weight":90},
		{"id":"t2","dim":"os","tech":"linux","source":"body","match":"regex","value":"(?i)centos linux","weight":90},
		{"id":"t3","dim":"app","tech":"typecho","source":"body","match":"contains","all":[
			{"source":"body","match":"contains","value":"typecho"},
			{"source":"body","match":"not_contains","value":"wordpress"}],"weight":85},
		{"id":"t4","dim":"server","tech":"nginx","source":"response","match":"contains","value":"Server: nginx","weight":90},
		{"id":"t5","dim":"cdn","tech":"cloudflare","source":"header","header":"X-Served-By","match":"contains","value":"cloudflare","weight":90},
		{"id":"t6","dim":"device","tech":"router","source":"body","match":"contains","value":"router-login","weight":90},
		{"id":"t7","dim":"app","tech":"wordpress","source":"body","match":"contains","value":"wp-content","weight":90}
	]}`)

	p := BuildProfile("http://a.com", []Sample{{
		URL:        "http://a.com/",
		StatusCode: 200,
		HeaderText: "HTTP/1.1 200 OK\r\nServer: Safedog/9.3\r\nX-Served-By: cloudflare\r\nSet-Cookie: x=1",
		Body:       []byte(`<html><title>T</title>wp-content centos linux router-login Server: nginx</html>`),
	}}, rules, vocab)

	if !p.Wafs["safedog"].Confirmed {
		t.Fatalf("waf 维度未识别: %+v", p.Wafs)
	}
	if !p.Oses["linux"].Confirmed {
		t.Fatalf("os 维度未识别: %+v", p.Oses)
	}
	if !p.Cdns["cloudflare"].Confirmed {
		t.Fatalf("cdn 维度未识别: %+v", p.Cdns)
	}
	if !p.Devices["router"].Confirmed {
		t.Fatalf("device 维度未识别: %+v", p.Devices)
	}
	// response 来源
	if !p.Servers["nginx"].Confirmed {
		t.Fatalf("response 来源未识别: %+v", p.Servers)
	}
	// AND 组：body 同时含 typecho 与 wordpress -> not_contains 不满足 -> 不命中
	if p.Apps["typecho"] != nil {
		t.Fatalf("AND 组 not_contains 应阻止命中: %+v", p.Apps["typecho"])
	}
	// wordpress 命中
	if p.Apps["wordpress"] == nil || !p.Apps["wordpress"].Confirmed {
		t.Fatalf("wordpress 未识别: %+v", p.Apps)
	}
}

func TestMD5RuleExcludedFromPassive(t *testing.T) {
	// md5 + Path 属主动探测规则，被动画像不参与（避免误计分）
	sum := md5.Sum([]byte("secret"))
	vocab := mustTestVocab(t)
	rules := mustTestRules(t, `{"version":2,"rules":[
		{"id":"m1","dim":"app","tech":"demoapp","source":"body","match":"md5","value":"`+hex.EncodeToString(sum[:])+`","path":"/a.txt","deep":true,"weight":95}
	]}`)
	p := BuildProfile("http://a.com", []Sample{{
		URL:  "http://a.com/",
		Body: []byte("secret"),
	}}, rules, vocab)
	if p.Apps["demoapp"] != nil {
		t.Fatalf("md5 探测规则不应参与被动匹配: %+v", p.Apps["demoapp"])
	}
}

func TestRegexPrefilterAlternation(t *testing.T) {
	// 交替分支的字面量不是必然出现——只能取交替帧之外的段
	cases := []struct{ pattern, body string }{
		{`\.(php|phtml)(\?|$)`, "index.phtml"},      // phtml 命中
		{`\.(php|phtml)(\?|$)`, "index.php?a=1"},     // php 命中
		{`(?:components/bitrix|(?:src|href)="/bitrix/)`, `href="/bitrix/js`},
		{"a(?:xx|yy)bcdef", "azzbcdef"},              // bcdef 是必然字面量
	}
	for _, c := range cases {
		re, err := regexp.Compile(c.pattern)
		if err != nil {
			t.Fatalf("测试正则非法 %q: %v", c.pattern, err)
		}
		pre := regexPrefilter(c.pattern)
		r1 := &MatchRule{Match: "regex", Value: c.pattern, re: re}
		r2 := &MatchRule{Match: "regex", Value: c.pattern, re: re, rePre: pre}
		if r1.matchString(c.body) != r2.matchString(c.body) {
			t.Fatalf("预过滤改变结果: pattern=%q pre=%q body=%q", c.pattern, pre, c.body)
		}
	}
	// 交替内分支不能作为预过滤
	if pre := regexPrefilter(`\.(php|phtml)(\?|$)`); pre == "php" || pre == "phtml" {
		t.Fatalf("交替分支字面量不能作预过滤: %q", pre)
	}
	// 交替帧之外的段可以
	if pre := regexPrefilter("a(?:xx|yy)bcdef"); pre != "bcdef" {
		t.Fatalf("交替外字面量提取错误: %q", pre)
	}
}

func TestACNotMatchCommon(t *testing.T) {
	// contains 规则候选机制：body 命中的才计分；其它来源文本互不串扰
	vocab := mustTestVocab(t)
	rules := mustTestRules(t, `{"version":2,"rules":[
		{"id":"u1","dim":"app","tech":"urlapp","source":"url","match":"contains","value":"/wp-admin","weight":90},
		{"id":"b1","dim":"app","tech":"bodyapp","source":"body","match":"contains","value":"/wp-admin","weight":90}
	]}`)
	p := BuildProfile("http://a.com/wp-admin/load.php", []Sample{{
		URL:  "http://a.com/wp-admin/load.php",
		Body: []byte("nothing special"),
	}}, rules, vocab)
	if p.Apps["urlapp"] == nil {
		t.Fatal("url 来源规则未命中")
	}
	if p.Apps["bodyapp"] != nil {
		t.Fatal("body 来源规则不应命中")
	}
}
