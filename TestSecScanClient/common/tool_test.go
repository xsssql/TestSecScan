package common

// tool_test.go —— 节点侧 URL 归一不得把协议词当成主机（2026-10-22）。
//
// 被动流量抓包用 GetDomain(RequestURL) 生成 flow.Domain。旧实现把裸值 "http"
// 补成 "http://http"（Host="http"），随后扫描基址与健康探测都指向 http://http，
// 所有请求失败，节点日志出现「域名[http] … 任务被挂起」。

import "testing"

func TestGetDomainRejectsMalformed(t *testing.T) {
	for _, raw := range []string{
		"http", "https", "HTTP", "ws", "wss",
		"/index.php", "?a=1", "#frag",
		"http://http", "https://http", "http://http:8080/x",
		"http://", "https://",
		"ftp://1.2.3.4/x",
	} {
		if got := GetDomain(raw); got != "" {
			t.Errorf("GetDomain(%q) = %q，畸形输入必须返回空串", raw, got)
		}
	}
}

func TestGetDomainNormalCasesUnchanged(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"http://10.10.10.192:811/index.php?a=1", "http://10.10.10.192:811"},
		{"10.10.10.192:811/index.php", "http://10.10.10.192:811"},
		{"example.com/path", "http://example.com"},
		{"//example.com/x", "http://example.com"},
		{"ws://example.com/ws", "http://example.com"}, // 2026-12-27：握手按 http/https 记域名（与 Burp 一致，扫描才拼得出基址）
		{"https://example.com:8443/x", "https://example.com:8443"},
	}
	for _, c := range cases {
		if got := GetDomain(c.raw); got != c.want {
			t.Errorf("GetDomain(%q) = %q，期望 %q", c.raw, got, c.want)
		}
	}
}
