package aiAgent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	T "github.com/xsssql/tools/tools"
)

// 在线联调发现的既有缺陷（2026-12-19）：共享库 HttpUrl 在裸 ";" 处截断 URL
func TestHTTPToolEncodeSemicolons(t *testing.T) {
	cases := map[string]string{
		"http://a.com/p?host=1;id":   "http://a.com/p?host=1%3Bid",
		"http://a.com/p?a=1;b=2#x;y": "http://a.com/p?a=1%3Bb=2#x%3By",
		"http://a.com/p?x=%3Bid":     "http://a.com/p?x=%3Bid", // 已编码不动（%3B 不含裸分号）
		"http://a.com/p;a/b?q=1":     "http://a.com/p;a/b?q=1", // 路径里的分号不动
		"http://a.com/p?q=1":         "http://a.com/p?q=1",
	}
	for in, want := range cases {
		if got := httpToolEncodeSemicolons(in); got != want {
			t.Errorf("%s → %s，期望 %s", in, got, want)
		}
	}
}

func TestHTTPToolSemicolonPayloadArrivesIntact(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("host")
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	_, _ = T.HttpUrl(httpToolEncodeSemicolons(srv.URL+"/ping?host=127.0.0.1;id"), "GET", nil, "", "", false, "", 5, 65536, true)
	if got != "127.0.0.1;id" {
		t.Fatalf("预编码后目标应收到完整值，实际 %q", got)
	}
	_, _ = T.HttpUrl(srv.URL+"/ping?host=127.0.0.1;id", "GET", nil, "", "", false, "", 5, 65536, true)
	if got == "127.0.0.1;id" {
		t.Skip("当前共享库版本已不截断分号——编码仍是无害的")
	}
}
