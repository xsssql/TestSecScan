package webfingerprint

import "testing"

func profileFor(t *testing.T, samples ...Sample) *Profile {
	t.Helper()
	return BuildProfile("http://example.com", samples, MustRules(), MustVocab())
}

func phpWPProfile(t *testing.T) *Profile {
	t.Helper()
	return profileFor(t, testSample("http://example.com/index.php",
		"HTTP/1.1 200 OK\r\nServer: nginx\r\nX-Powered-By: PHP/8.1\r\nSet-Cookie: PHPSESSID=abc\r\nContent-Type: text/html\r\n",
		`<meta name="generator" content="WordPress 6.4"><link href="/wp-content/x.css">`))
}

func javaSpringProfile(t *testing.T) *Profile {
	t.Helper()
	return profileFor(t, testSample("http://example.com/login",
		"HTTP/1.1 500 Internal Server Error\r\nServer: Apache-Coyote/1.1\r\nSet-Cookie: JSESSIONID=abc\r\nContent-Type: text/html\r\n",
		`<h1>Whitelabel Error Page</h1>`))
}

func TestDecideTable(t *testing.T) {
	v := MustVocab()
	policy := DefaultPolicy()
	policy.DryRun = false

	cases := []struct {
		name   string
		p      *Profile
		tags   Tags
		want   Verdict
		reason string
	}{
		{"未标注照跑", phpWPProfile(t), Tags{}, VerdictRunUntagged, "untagged"},
		{"通用语言", phpWPProfile(t), Tags{Lang: []string{"all"}}, VerdictRun, "universal"},
		{"PHP 匹配", phpWPProfile(t), Tags{Lang: []string{"php"}}, VerdictRun, "lang-match"},
		{"PHP 站跑 Java POC", phpWPProfile(t), Tags{Lang: []string{"java"}}, VerdictSkip, "lang-mismatch"},
		{"WordPress 匹配", phpWPProfile(t), Tags{Tech: []string{"wordpress"}}, VerdictRun, "tech-match:app"},
		{"WordPress 站跑 DedeCMS", phpWPProfile(t), Tags{Tech: []string{"dedecms"}}, VerdictSkip, "tech-mismatch"},
		{"WordPress 站跑 WooCommerce 插件", phpWPProfile(t), Tags{Tech: []string{"woocommerce"}}, VerdictRun, "lang-match"},
		{"Java 站跑 Spring", javaSpringProfile(t), Tags{Tech: []string{"spring"}}, VerdictRun, "tech-match:app"},
		{"Java 站跑 ThinkPHP", javaSpringProfile(t), Tags{Tech: []string{"thinkphp"}}, VerdictSkip, "tech-mismatch"},
		{"Java 站跑 Java POC", javaSpringProfile(t), Tags{Lang: []string{"java"}}, VerdictRun, "lang-match"},
		{"Java 站跑 PHP POC", javaSpringProfile(t), Tags{Lang: []string{"php"}}, VerdictSkip, "lang-mismatch"},
		{"只有 nginx 时跑 WordPress", profileFor(t, testSample("http://example.com/", "HTTP/1.1 200 OK\r\nServer: nginx\r\nContent-Type: text/html\r\n", "<html></html>")), Tags{Tech: []string{"wordpress"}}, VerdictRun, "unknown-fallback"},
		{"nginx 匹配", phpWPProfile(t), Tags{Tech: []string{"nginx"}}, VerdictRun, "tech-match:server"},
		{"WordPress 站跑 Apache", phpWPProfile(t), Tags{Tech: []string{"apache"}}, VerdictSkip, "tech-mismatch"},
		{"空 profile 照跑", nil, Tags{Lang: []string{"php"}}, VerdictRun, "no-profile"},
	}
	for _, c := range cases {
		got := Decide(v, c.tags, c.p, policy)
		if got.Verdict != c.want || got.Reason != c.reason {
			t.Errorf("%s: got verdict=%s reason=%s detail=%s, want verdict=%s reason=%s",
				c.name, got.Verdict, got.Reason, got.Detail, c.want, c.reason)
		}
	}
}

func TestDecideRelatedTechAndStandardPolicy(t *testing.T) {
	v := MustVocab()
	wp := phpWPProfile(t)
	policy := DefaultPolicy()

	// 子技术（插件）不应被父框架已确认误杀。
	if got := Decide(v, Tags{Tech: []string{"woocommerce"}}, wp, policy); got.Verdict == VerdictSkip {
		t.Fatalf("WooCommerce 插件不应被跳过: %+v", got)
	}
	// 标准策略：框架未知时跳过框架类 POC。
	policy.SkipFrameworkUnknown = true
	nginxOnly := profileFor(t, testSample("http://example.com/", "HTTP/1.1 200 OK\r\nServer: nginx\r\nContent-Type: text/html\r\n", "<html></html>"))
	if got := Decide(v, Tags{Tech: []string{"wordpress"}}, nginxOnly, policy); got.Verdict != VerdictSkip || got.Reason != "tech-unknown" {
		t.Fatalf("标准策略应跳过未知框架 POC: %+v", got)
	}
}

func TestDecideAggressiveNegative(t *testing.T) {
	v := MustVocab()
	// 只有静态 HTML 和 nginx：没有 PHP/ASPX 证据，但也没有其他语言证据。
	p := profileFor(t, testSample("http://example.com/", "HTTP/1.1 200 OK\r\nServer: nginx\r\nContent-Type: text/html\r\n", "<html><body>hello</body></html>"))
	policy := DefaultPolicy()
	if got := Decide(v, Tags{Lang: []string{"php"}}, p, policy); got.Verdict != VerdictRun {
		t.Fatalf("保守策略不应跳过未知语言: %+v", got)
	}
	policy.Negative = NegativeAggressive
	if got := Decide(v, Tags{Lang: []string{"php"}}, p, policy); got.Verdict != VerdictSkip || got.Reason != "lang-excluded" {
		t.Fatalf("激进策略应跳过无 PHP 证据的站点: %+v", got)
	}
}
