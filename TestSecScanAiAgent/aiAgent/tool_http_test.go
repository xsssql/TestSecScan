package aiAgent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// echoHeaders 回显请求头，用于断言任务 Cookie/协议头/代理参数被正确携带
func echoHeaders() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "Cookie=%s|X-Tss=%s|Path=%s", r.Header.Get("Cookie"), r.Header.Get("X-Tss"), r.URL.Path)
	}))
}

func TestExecuteHTTPRequestCarriesTaskCookiesAndHeaders(t *testing.T) {
	ts := echoHeaders()
	defer ts.Close()

	s := &Session{Task: conf.AiPentestTask{
		TargetScope: []string{"127.0.0.1"},
		TaskCookies: "sid=abc",
		TaskHeaders: "X-Tss: 1",
	}}
	args := map[string]any{"url": ts.URL}
	res := executeHTTPRequest(context.Background(), args, s)
	if !res.Success {
		t.Fatalf("请求失败: %s", res.Output)
	}
	for _, want := range []string{"Cookie=sid=abc", "X-Tss=1"} {
		if !strings.Contains(res.Output, want) {
			t.Fatalf("输出缺少 %s: %s", want, res.Output)
		}
	}
}

func TestExecuteHTTPRequestWhitelistReject(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"example.com"}}}
	res := executeHTTPRequest(context.Background(), map[string]any{"url": "http://127.0.0.1:1/"}, s)
	if res.Success {
		t.Fatalf("白名单外请求不应成功")
	}
}

func TestExecuteHTTPRequestFollowsRedirectInScope(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/r" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		fmt.Fprintf(w, "final-here")
	}))
	defer ts.Close()

	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"127.0.0.1"}}}
	res := executeHTTPRequest(context.Background(), map[string]any{"url": ts.URL + "/r"}, s)
	if !res.Success || !strings.Contains(res.Output, "final-here") {
		t.Fatalf("重定向未跟随: %+v", res)
	}
}

func TestExecuteHTTPRequestRedirectOutOfScopeBlocked(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example.com/x", http.StatusFound)
	}))
	defer ts.Close()

	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"127.0.0.1"}}}
	res := executeHTTPRequest(context.Background(), map[string]any{"url": ts.URL + "/r"}, s)
	if res.Success || !strings.Contains(res.Output, "白名单") {
		t.Fatalf("白名单外重定向应被拦截: %+v", res)
	}
}

func TestResolveRedirectURL(t *testing.T) {
	cases := []struct{ base, loc, want string }{
		{"http://a.com/x", "http://b.com/y", "http://b.com/y"},
		{"http://a.com/x", "/y", "http://a.com/y"},
		{"http://a.com/x/y", "z", "http://a.com/x/z"},
	}
	for _, c := range cases {
		if got := resolveRedirectURL(c.base, c.loc); got != c.want {
			t.Fatalf("resolveRedirectURL(%q,%q) = %q, want %q", c.base, c.loc, got, c.want)
		}
	}
}
