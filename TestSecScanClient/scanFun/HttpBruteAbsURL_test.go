package scanFun

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 爆破：请求行是绝对形式（GET http://host:port/path）时对齐 Burp ——
// 主机与 Host 头一致 → 源站收到路径形式；不一致 → 请求行原样（仍带绝对 URL）发给 Host 头目标。
func TestBruteSendStripsMatchingAbsoluteURL(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Host+" "+r.Method+" "+r.RequestURI)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	cases := []struct{ url, want string }{
		{"http://" + host + "/brute.php?id=1", host + " GET /brute.php?id=1"}, // 与 Host 头一致 → 剔除
		{"/plain.php?id=2", host + " GET /plain.php?id=2"},                    // 普通形式不变
	}
	for i, c := range cases {
		req := "GET " + c.url + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n"
		err, _ := bruteSend(req, false, 5, "", "", "")
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if got[len(got)-1] != c.want {
			t.Fatalf("case %d: 源站收到 %q，want %q", i, got[len(got)-1], c.want)
		}
	}

	// 主机与 Host 头不一致（Burp 行为）：请求行原样发给 Host 头目标，并且仍能解析出响应
	err, resp := bruteSend("GET http://other.example:9/x HTTP/1.1\r\nHost: "+host+"\r\n\r\n", false, 5, "", "", "")
	if err != nil {
		t.Fatalf("mismatch case: %v", err)
	}
	// 源站收到的是绝对形式请求行；Go 的测试服务器遇到绝对形式会把 r.Host 报成 URL 里的主机，
	// 所以这里断言 RequestURI 原样、以及请求确实到达了本机这个只有 Host 头目标才知道的服务。
	last := got[len(got)-1]
	if last != "other.example:9 GET http://other.example:9/x" {
		t.Fatalf("应原样发送绝对形式并连到 Host 头目标，源站收到 %q", last)
	}
	if resp == nil || resp.StatusCode == 0 {
		t.Fatalf("应返回解析后的响应，got %+v", resp)
	}
}

// 连接目标标签与报文 Host 头不同（Host 头篡改验证）：TCP 连标签地址，报文 Host 头原样发出
func TestBruteSendConnectsToRealConnectTag(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, "local-server-saw Host="+r.Host+" "+r.RequestURI)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	tag := strings.TrimPrefix(srv.URL, "http://")

	// 绝对 URL 与 Host 头一致 → 剔除；连接目标 = 标签地址
	err, resp := bruteSend("GET http://victim.example/x HTTP/1.1\r\nHost: victim.example\r\n\r\n", false, 5, "", "", tag)
	if err != nil || resp == nil || resp.StatusCode != 200 {
		t.Fatalf("应连到标签地址并成功: err=%v resp=%+v", err, resp)
	}
	if seen[len(seen)-1] != "local-server-saw Host=victim.example /x" {
		t.Fatalf("源站应收到 Host 头原样 + 路径形式，got %q", seen[len(seen)-1])
	}
}
