package scanFun

// MitmInterceptModified_test.go —— 拦截面板改包后的「修改前/修改后」标记（2026-12-14）
//
// 用户报障原话：
//   「我在拦截数据包这个里面如果修改了请求或响应数据包的时候，在扫描URL列表里面点击刚刚修改的请求，
//     此时通过 请求内容、响应内容 的时候根本看不到修改前和修改后的数据包，这种修改过的数据包
//     默认应该显示修改后的数据包，并且在请求内容、响应内容里面可以切换修改前和修改后的数据包」
//
// 根因（三条并存，本文件逐个钉住）：
//   1. `NewCapturedFlowFromRequest` / `FillResponseIntoCapturedFlow` 判断"是否修改"写成了
//      `bytes.Equal(...)`（**相等**才 true）—— 标记整个是反的；
//   2. `MitmHTTP.Request/Response` 的 `edit` 只看匹配替换规则与插件，**不看拦截面板的编辑**，
//      于是用户改过的包 `IsRequestModified/IsResponseModified` 仍是 false，GUI 不显示下拉框；
//   3. `ForTraffic` 的请求/响应长度与标题按错误的标记取数（改过的包反而显示"原始"长度）。
//
// 本文件只测纯函数（构造 flow + 快照 → 断言标记与两个报文），不依赖网络与 GUI。

import (
	"bytes"
	"net/http"
	"net/url"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

func newTestFlow(t *testing.T, method, rawURL, body string) *proxy.Flow {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("解析 URL 失败: %v", err)
	}
	f := &proxy.Flow{}
	f.Request = &proxy.Request{
		Method: method,
		URL:    u,
		Proto:  "HTTP/1.1",
		Header: http.Header{"Host": {u.Host}, "Accept": {"*/*"}},
		Body:   []byte(body),
	}
	return f
}

func TestCapturedFlowRequestModifiedFlagNotInverted(t *testing.T) {
	const rawURL = "http://example.com/a"
	origHeader := http.Header{"Host": {"example.com"}, "Accept": {"*/*"}}
	origBody := []byte("a=1")

	// 情况 1：完全没改 → 标记必须为 false
	f1 := newTestFlow(t, "POST", rawURL, "a=1")
	cf1 := NewCapturedFlowFromRequest(f1, "task-mod", "POST", rawURL, "HTTP/1.1", origHeader, origBody)
	if cf1.IsRequestModified {
		t.Fatal("未修改的请求被标记成 IsRequestModified=true（标记反了）")
	}
	if !bytes.Equal(cf1.RawRequestOriginal, cf1.RawRequestModified) {
		t.Fatalf("未修改时前后报文应相同:\n原=%q\n后=%q", cf1.RawRequestOriginal, cf1.RawRequestModified)
	}

	// 情况 2：用户在拦截面板改了请求体 → 标记必须为 true，且两个报文都要保留
	f2 := newTestFlow(t, "POST", rawURL, "a=1' OR '1'='1")
	cf2 := NewCapturedFlowFromRequest(f2, "task-mod", "POST", rawURL, "HTTP/1.1", origHeader, origBody)
	if !cf2.IsRequestModified {
		t.Fatal("改过的请求没有被标记为 IsRequestModified=true（GUI 不会出现「修改后/原始」下拉框）")
	}
	if !bytes.Contains(cf2.RawRequestModified, []byte("1'='1")) {
		t.Fatalf("修改后报文里没有用户的改动: %q", cf2.RawRequestModified)
	}
	if !bytes.Contains(cf2.RawRequestOriginal, []byte("a=1\r\n")) &&
		!bytes.HasSuffix(cf2.RawRequestOriginal, []byte("a=1")) {
		t.Fatalf("修改前报文被覆盖了（必须保留原始快照）: %q", cf2.RawRequestOriginal)
	}
}

func TestCapturedFlowResponseModifiedFlagNotInverted(t *testing.T) {
	const rawURL = "http://example.com/b"
	origHeader := http.Header{"Content-Type": {"text/plain"}}
	origBody := []byte("hello")

	build := func(body string) *proxy.Flow {
		f := newTestFlow(t, "GET", rawURL, "")
		f.Response = &proxy.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       []byte(body),
		}
		return f
	}

	// 没改 → false
	cf1 := &conf.HttpCapturedFlow{Proto: "HTTP/1.1", RequestAt: 1}
	FillResponseIntoCapturedFlow(cf1, build("hello"), 200, origHeader, origBody)
	if cf1.IsResponseModified {
		t.Fatal("未修改的响应被标记成 IsResponseModified=true（标记反了）")
	}

	// 改了 → true，且两个报文都在
	cf2 := &conf.HttpCapturedFlow{Proto: "HTTP/1.1", RequestAt: 1}
	FillResponseIntoCapturedFlow(cf2, build("hello, injected"), 200, origHeader, origBody)
	if !cf2.IsResponseModified {
		t.Fatal("改过的响应没有被标记为 IsResponseModified=true")
	}
	if !bytes.Contains(cf2.RawResponseModified, []byte("injected")) {
		t.Fatalf("修改后响应报文里没有用户的改动: %q", cf2.RawResponseModified)
	}
	if !bytes.HasSuffix(cf2.RawResponseOriginal, []byte("hello")) {
		t.Fatalf("修改前响应报文被覆盖了（必须保留原始快照）: %q", cf2.RawResponseOriginal)
	}
}

func TestApplyInterceptedRequestWritesBack(t *testing.T) {
	// GUI 的 RawRequest 原样写回 flow：改过的字节必须进入 f.Request，
	// 这样后续 NewCapturedFlowFromRequest 才能拍出"修改后"报文。
	f := newTestFlow(t, "GET", "http://example.com/c?x=1", "")
	raw := []byte("GET /c?x=1%27%20OR%201%3D1 HTTP/1.1\r\nHost: example.com\r\nX-Test: 1\r\n\r\n")
	if err := applyInterceptedRequest(f, raw); err != nil {
		t.Fatalf("写回失败: %v", err)
	}
	if f.Request.URL.RawQuery != "x=1%27%20OR%201%3D1" {
		t.Fatalf("query 未按原始（未解码）形式写回: %q", f.Request.URL.RawQuery)
	}
	if f.Request.Header.Get("X-Test") != "1" {
		t.Fatal("自定义头未写回")
	}
	// Content-Length 必须被删掉（长度可能变化，由传输层按实际长度写）
	if _, ok := f.Request.Header["Content-Length"]; ok {
		t.Fatal("写回后必须删除 Content-Length")
	}
}
