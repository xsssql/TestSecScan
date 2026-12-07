package scanVuln

import (
	"testing"
	"time"

	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 根页面响应缓存护栏（2026-10-20，见 rootResponseCache.go）
// ============================================================
//
// 用户报障：大量模板第一个请求是 `Url: /`，同一域名首页被重复请求上千次。
// 缓存必须只命中"GET 根路径、无 query、无 body"，且按 Cookie/Authorization 隔离；
// 带 payload 的注入请求、非根路径、非 2xx/3xx 都不得进缓存（否则会把错误固化）。

func TestRootRequestKey(t *testing.T) {
	cases := []struct {
		name string
		req  *T.HttpRequest
		want bool
	}{
		{"根路径无斜杠", &T.HttpRequest{Method: "GET", URL: "http://a.com"}, true},
		{"根路径带斜杠", &T.HttpRequest{Method: "GET", URL: "http://a.com/"}, true},
		{"根路径带 query 不缓存", &T.HttpRequest{Method: "GET", URL: "http://a.com/?id=1"}, false},
		{"子路径不缓存", &T.HttpRequest{Method: "GET", URL: "http://a.com/login"}, false},
		{"POST 根路径不缓存", &T.HttpRequest{Method: "POST", URL: "http://a.com/"}, false},
		{"带 body 不缓存", &T.HttpRequest{Method: "GET", URL: "http://a.com/", PostData: []byte("x")}, false},
		{"相对路径不缓存", &T.HttpRequest{Method: "GET", URL: "/"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := rootRequestKey(c.req); ok != c.want {
				t.Fatalf("rootRequestKey=%v，期望 %v", ok, c.want)
			}
		})
	}
	// 不同认证态必须分键
	k1, _ := rootRequestKey(&T.HttpRequest{Method: "GET", URL: "http://a.com/", Cookie: "a=1"})
	k2, _ := rootRequestKey(&T.HttpRequest{Method: "GET", URL: "http://a.com/", Cookie: "a=2"})
	k3, _ := rootRequestKey(&T.HttpRequest{Method: "GET", URL: "http://a.com/", Headers: "Authorization: Bearer x\r\n"})
	if k1 == k2 || k1 == k3 {
		t.Fatal("Cookie/Authorization 不同的首页必须使用不同缓存键")
	}
}

func TestRootResponseCachePutGet(t *testing.T) {
	const task = "t-root-cache"
	ClearRootResponseCache(task)
	defer ClearRootResponseCache(task)
	req := &T.HttpRequest{Method: "GET", URL: "http://a.com/"}
	resp := &T.HttpResponse{StatusCode: 200, Body: []byte("hello")}
	putRootCachedResponse(task, req, resp, 12*time.Millisecond)

	got, elapsed, ok := getRootCachedResponse(task, req)
	if !ok || got == nil || string(got.Body) != "hello" || elapsed != 12*time.Millisecond {
		t.Fatalf("缓存命中失败: ok=%v resp=%+v elapsed=%v", ok, got, elapsed)
	}
	// 不同任务隔离
	if _, _, ok := getRootCachedResponse("t-other", req); ok {
		t.Fatal("缓存必须按任务隔离")
	}
	// 404 不入缓存（避免固化临时错误）
	req2 := &T.HttpRequest{Method: "GET", URL: "http://b.com/"}
	putRootCachedResponse(task, req2, &T.HttpResponse{StatusCode: 404}, 0)
	if _, _, ok := getRootCachedResponse(task, req2); ok {
		t.Fatal("4xx 不应进入根页面缓存")
	}
	// 带 query 的请求不命中根缓存
	if _, _, ok := getRootCachedResponse(task, &T.HttpRequest{Method: "GET", URL: "http://a.com/?id=1"}); ok {
		t.Fatal("带 query 的请求不应命中根页面缓存")
	}
}
