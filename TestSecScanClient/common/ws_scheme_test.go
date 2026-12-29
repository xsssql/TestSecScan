package common

import "testing"

// ws:// / wss:// 归一成 http/https（2026-12-27）：WebSocket 握手在 HTTP 语义上就是普通请求，
// Domain / 扫描基址 / 重放目标都按 http/https 处理。
func TestNormalizeWSScheme(t *testing.T) {
	cases := map[string]string{
		"wss://a.example.com:8443/x?y=1": "https://a.example.com:8443/x?y=1",
		"ws://a.example.com":             "http://a.example.com",
		"WSS://A.example.com":            "https://A.example.com",
		"  ws://sp.example.com":          "http://sp.example.com",
		"https://a.example.com":          "https://a.example.com",
		"a.example.com":                  "a.example.com",
		"":                               "",
		"wsexample.com":                  "wsexample.com",
	}
	for in, want := range cases {
		if got := NormalizeWSScheme(in); got != want {
			t.Errorf("NormalizeWSScheme(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestGetDomainNormalizesWSScheme(t *testing.T) {
	if got := GetDomain("wss://quotesdk.mktdata.cn/quote"); got != "https://quotesdk.mktdata.cn" {
		t.Fatalf("GetDomain(wss://…) = %q，期望 https://quotesdk.mktdata.cn（与 Burp 一致）", got)
	}
}
