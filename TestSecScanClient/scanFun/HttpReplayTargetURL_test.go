package scanFun

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"testing"
	"time"
)

// 绝对形式请求行（对齐 Burp）：主机与 Host 头 / 连接目标一致 → 只留路径；不一致 → 原样保留绝对 URL
func TestReplayURLForTargetStripsMatchingAbsoluteURL(t *testing.T) {
	cases := []struct {
		target, urlIn, host, want string
		matched, absolute         bool
	}{
		{"10.10.10.192:811", "http://10.10.10.192:811/search.php?q=%3Cscript%3E", "10.10.10.192:811", "/search.php?q=%3Cscript%3E", true, true},
		{"10.10.10.192:811", "http://10.10.10.192:811/", "10.10.10.192:811", "/", true, true},
		{"http://10.10.10.192:811", "http://10.10.10.192:811/x", "10.10.10.192:811", "/x", true, true}, // 历史数据 Host 带 scheme
		// 连接目标标签与报文 Host 头不同（Host 头篡改验证）：URL 与 Host 头一致即剔除
		{"other.target:80", "http://10.10.10.192:811/x", "10.10.10.192:811", "/x", true, true},
		// 主机不一致：原样保留绝对 URL（Burp 行为，交给原样发送）
		{"10.10.10.192:811", "http://other.host:811/x", "10.10.10.192:811", "http://other.host:811/x", false, true},
		{"10.10.10.192:811", "/plain/path?x=1", "10.10.10.192:811", "/plain/path?x=1", false, false}, // 普通 origin 形式
	}
	for i, c := range cases {
		got, matched, absolute := replayURLForTarget(c.target, c.urlIn, c.host)
		if got != c.want || matched != c.matched || absolute != c.absolute {
			t.Fatalf("case %d: got %q,%v,%v want %q,%v,%v", i, got, matched, absolute, c.want, c.matched, c.absolute)
		}
	}
}

// 连接目标：始终以「真实连接地址」标签为准，标签为空才用 Host 头
func TestReplayTargetOfPrefersRealConnectTag(t *testing.T) {
	if got := replayTargetOf("10.10.10.192:811", "victim.example.com"); got != "10.10.10.192:811" {
		t.Fatalf("连接目标应以真实连接地址标签为准，got %q", got)
	}
	if got := replayTargetOf("", "victim.example.com"); got != "victim.example.com" {
		t.Fatalf("标签为空时才用 Host 头，got %q", got)
	}
	if got := replayTargetOf("   ", "victim.example.com"); got != "victim.example.com" {
		t.Fatalf("空白标签等同为空，got %q", got)
	}
}

// 原样发送前的整理：头块行尾统一 CRLF、缺终止空行补上；请求行 / Host / 正文不改
func TestAbsoluteFormRawRequestNormalizesHeadOnly(t *testing.T) {
	raw := []byte("GET http://other.host:9/x HTTP/1.1\nHost: 10.10.10.192:811\nContent-Length: 3\n\nabc")
	got := string(absoluteFormRawRequest(raw))
	want := "GET http://other.host:9/x HTTP/1.1\r\nHost: 10.10.10.192:811\r\nContent-Length: 3\r\n\r\nabc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	noBlank := []byte("GET http://a.b/x HTTP/1.1\r\nHost: a.b\r\n")
	if got := string(absoluteFormRawRequest(noBlank)); got != "GET http://a.b/x HTTP/1.1\r\nHost: a.b\r\n\r\n" {
		t.Fatalf("缺终止空行应补上，got %q", got)
	}
}

// 原始响应 → T.HttpResponse：chunked 解帧 + gzip 解压 + Set-Cookie
func TestHttpResponseFromRawDecodes(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte("<h1>hello</h1>"))
	_ = zw.Close()
	var body bytes.Buffer
	for _, b := range buf.Bytes() {
		body.WriteString(fmt.Sprintf("%x\r\n", 1))
		body.WriteByte(b)
		body.WriteString("\r\n")
	}
	body.WriteString("0\r\n\r\n")
	raw := []byte("HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nTransfer-Encoding: chunked\r\nContent-Encoding: gzip\r\n" +
		"Set-Cookie: a=1; Path=/\r\nSet-Cookie: b=2; HttpOnly\r\n\r\n" + body.String())
	resp := httpResponseFromRaw(raw, "HTTP/1.1 200 OK", "200 OK", 7*time.Millisecond)
	if resp.StatusCode != 200 || resp.Proto != "HTTP/1.1" || resp.CostTime != 7 {
		t.Fatalf("状态/协议/耗时不符: %+v", resp)
	}
	if string(resp.Body) != "<h1>hello</h1>" {
		t.Fatalf("chunked+gzip 解码失败: %q", resp.Body)
	}
	if resp.Cookie != "a=1; b=2" || resp.HeadersMap["Content-Type"] != "text/html" || len(resp.Headers["Set-Cookie"]) != 2 {
		t.Fatalf("头解析不符: cookie=%q map=%v setcookie=%v", resp.Cookie, resp.HeadersMap, resp.Headers)
	}
	if resp.RawHeaders != "Content-Type: text/html\nTransfer-Encoding: chunked\nContent-Encoding: gzip\nSet-Cookie: a=1; Path=/\nSet-Cookie: b=2; HttpOnly" {
		t.Fatalf("RawHeaders 不符: %q", resp.RawHeaders)
	}
}
