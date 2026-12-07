package webfingerprint

import (
	"strings"
	"testing"
)

// BenchmarkBuildProfileBigLib 大库（2.7 万规则）下单样本画像构建性能。
// 正文用重复填充模拟真实页面体积（约 30KB）。
func BenchmarkBuildProfileBigLib(b *testing.B) {
	rules := MustRules()
	vocab := MustVocab()
	filler := strings.Repeat(`<div class="row"><a href="/article/123">内容</a><p>段落文本，用于填充页面体积。</p></div>`, 300)
	body := `<meta name="generator" content="WordPress 6.4"><link href="/wp-content/themes/a.css"><script src="/wp-includes/js/jquery.min.js"></script>` + filler
	samples := []Sample{{
		URL:         "http://example.com/",
		StatusCode:  200,
		HeaderText:  "HTTP/1.1 200 OK\r\nServer: nginx/1.24\r\nX-Powered-By: PHP/8.2\r\nSet-Cookie: PHPSESSID=abc;wordpress_logged_in_1=x\r\nContent-Type: text/html\r\n",
		ContentType: "text/html; charset=utf-8",
		Title:       "首页 - WordPress",
		Body:        []byte(body),
	}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := BuildProfile("http://example.com", samples, rules, vocab)
		if len(p.Apps) == 0 {
			b.Fatal("未识别出任何应用")
		}
	}
}
