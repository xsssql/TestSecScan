package scanVuln

// rawRequest_test.go —— 原始报文步骤（RequestConfig.Unsafe / ReuseConn，2026-12-26）护栏。
//
// 用本地裸 TCP 服务端验证：
//  1. 畸形/粘包报文**按字节原样**送达（不被 HTTP 客户端规范化：并存的 CL+TE、手工写入的请求行）；
//  2. 同一连接上读回**全部**响应（被"走私"出来的第二个响应也能读到）；
//  3. ReuseConn=reuse 的步骤复用上一条连接（服务端只 Accept 到一条连接）；默认每步新开连接。

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// rawTestServer 裸 TCP 服务端：记录 Accept 次数与每条连接收到的原始字节，按 handle 回复。
type rawTestServer struct {
	addr    string
	mu      sync.Mutex
	accepts int
	data    []string // 每次 Read 到的原文
}

func (s *rawTestServer) acceptCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accepts
}

func (s *rawTestServer) received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.data...)
}

func (s *rawTestServer) url() string { return "http://" + s.addr }

// startRawTestServer 起服务端。handle 拿到本次读到的原文与写回函数。
func startRawTestServer(t *testing.T, handle func(data string, write func(string))) *rawTestServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &rawTestServer{addr: ln.Addr().String()}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.accepts++
			s.mu.Unlock()
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 65536)
				for {
					_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
					n, err := c.Read(buf)
					if n > 0 {
						s.mu.Lock()
						s.data = append(s.data, string(buf[:n]))
						s.mu.Unlock()
						handle(string(buf[:n]), func(resp string) { _, _ = c.Write([]byte(resp)) })
					}
					if err != nil {
						return
					}
				}
			}(c)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return s
}

func okResp(body string) string {
	return fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: %d\r\nConnection: keep-alive\r\n\r\n%s", len(body), body)
}

func notFoundResp(body string) string {
	return strings.Replace(okResp(body), "200 OK", "404 Not Found", 1)
}

func newRawScanner(t *testing.T, baseURL string, steps []conf.RequestConfig, rules []conf.MatchRule) *Scanner {
	t.Helper()
	form := &conf.VulnFormYaml{
		Name:           "raw-smuggle-test",
		VulnIde:        "raw-smuggle-test",
		Enabled:        true,
		Level:          "high",
		TestDepth:      "pack",
		RequestConfigs: steps,
		MatchRules:     rules,
	}
	sc, err := NewScanner(ScannerOption{
		VulnForm:     form,
		Flow:         &conf.HttpCapturedFlow{URL: baseURL + "/", Method: "GET"},
		TaskIde:      "raw-request-test",
		UUID:         "raw-request-uuid",
		Timeout:      5,
		SilentReport: true,
	})
	if err != nil {
		t.Fatalf("NewScanner: %v", err)
	}
	if sc.opt.HookRules == nil {
		sc.opt.HookRules = new(conf.HookRules)
		sc.opt.HookRules.Rules = make([]conf.HookList, 0)
	}
	return sc
}

// TestRawRequestSendsBytesVerbatimAndReadsAllResponses 粘包：一个写入里带"请求 + 走私前缀"，
// 服务端回两个响应，引擎必须都读到并命中，且请求原文逐字节送达。
func TestRawRequestSendsBytesVerbatimAndReadsAllResponses(t *testing.T) {
	attack := "POST / HTTP/1.1\r\nHost: {{Host}}\r\nContent-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n5c\r\nGPOST /smug-{{randAlpha:6}} HTTP/1.1\r\nHost: {{Host}}\r\nContent-Length: 0\r\n\r\n0\r\n\r\n"
	srv := startRawTestServer(t, func(data string, write func(string)) {
		// 服务端按 CL=4 读完前 4 字节后把剩余内容当作下一个请求 → 两个响应（CL 优先型后端的典型行为）
		if strings.Count(data, "HTTP/1.1") >= 2 {
			write(okResp("first") + notFoundResp("second"))
		} else {
			write(okResp("first"))
		}
	})
	sc := newRawScanner(t, srv.url(),
		[]conf.RequestConfig{{Method: "POST", Url: "/", Unsafe: true, PostData: attack}},
		[]conf.MatchRule{{MatchType: "regex", ResponseIndex: 0, Target: "body",
			Content: `HTTP/1\.1 200[\s\S]*HTTP/1\.1 404 Not Found[\s\S]*second`}})
	n, found, err := sc.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n != 1 {
		t.Errorf("应发出 1 个请求包，实际 %d", n)
	}
	if !found {
		t.Fatalf("粘包的两个响应应被读到并命中")
	}
	got := strings.Join(srv.received(), "")
	// 逐字节送达：引擎不得改动畸形头（并存的 CL+TE），LF 已规整为 CRLF，模板变量已渲染
	if !strings.Contains(got, "Content-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n5c\r\nGPOST /smug-") ||
		!strings.Contains(got, "\r\nHost: 127.0.0.1:") || strings.Contains(got, "{{") {
		t.Errorf("原始报文未按字节送达，服务端收到: %q", got)
	}
	body := string(sc.lastSnapshots[0].Response.Body)
	if !strings.Contains(body, "HTTP/1.1 404") || !strings.Contains(body, "first") {
		t.Errorf("响应体应为连接上读到的完整字节流（含第二个响应），实际: %q", body)
	}
	if ev := BuildRawRequestText(sc.lastSnapshots[0], srv.addr); !strings.HasPrefix(ev, "POST / HTTP/1.1\r\nHost: 127.0.0.1:") {
		t.Errorf("证据里的请求报文应原样返回，实际: %q", ev)
	}
}

// TestRawRequestReuseConnWritesOnSameConnection 复用同一连接：第二步 ReuseConn=reuse，
// 服务端只 Accept 一条连接，且两步的请求都到达。
func TestRawRequestReuseConnWritesOnSameConnection(t *testing.T) {
	srv := startRawTestServer(t, func(data string, write func(string)) {
		if strings.HasPrefix(data, "GET /follow") {
			write(okResp("follow"))
		} else {
			write(okResp("attack"))
		}
	})
	base := "GET %s HTTP/1.1\r\nHost: {{Host}}\r\n\r\n"
	sc := newRawScanner(t, srv.url(),
		[]conf.RequestConfig{
			{Method: "GET", Url: "/attack", Unsafe: true, PostData: fmt.Sprintf(base, "/attack")},
			{Method: "GET", Url: "/follow", Unsafe: true, ReuseConn: "reuse", PostData: fmt.Sprintf(base, "/follow")},
		},
		[]conf.MatchRule{{MatchType: "status", ResponseIndex: 1, Condition: "equals", Content: "200"}})
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("Run: found=%v err=%v（第二步复用连接应拿到 200）", found, err)
	}
	if got := srv.acceptCount(); got != 1 {
		t.Errorf("ReuseConn=reuse 应复用上一条连接（Accept 1 次），实际 Accept %d 次", got)
	}
	data := srv.received()
	if len(data) != 2 || !strings.HasPrefix(data[0], "GET /attack HTTP/1.1") || !strings.HasPrefix(data[1], "GET /follow HTTP/1.1") {
		t.Errorf("两步应先后到达同一连接，实际收到: %q", data)
	}
}

// TestRawRequestNewConnPerStep 默认不复用：两个 Unsafe 步骤各开一条连接。
func TestRawRequestNewConnPerStep(t *testing.T) {
	srv := startRawTestServer(t, func(_ string, write func(string)) { write(okResp("ok")) })
	base := "GET /p HTTP/1.1\r\nHost: {{Host}}\r\n\r\n"
	sc := newRawScanner(t, srv.url(),
		[]conf.RequestConfig{
			{Method: "GET", Unsafe: true, PostData: base},
			{Method: "GET", Unsafe: true, PostData: base},
		},
		[]conf.MatchRule{{MatchType: "status", ResponseIndex: -1, Condition: "equals", Content: "200"}})
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("Run: found=%v err=%v", found, err)
	}
	if got := srv.acceptCount(); got != 2 {
		t.Errorf("默认每步新开连接（Accept 2 次），实际 %d", got)
	}
}

// TestNormalizeRawRequest 编辑器里手写的 LF 规整为 CRLF；已是 CRLF 的不动（幂等）。
func TestNormalizeRawRequest(t *testing.T) {
	got := normalizeRawRequest("GET / HTTP/1.1\nHost: a\n\nbody\n")
	if got != "GET / HTTP/1.1\r\nHost: a\r\n\r\nbody\r\n" {
		t.Errorf("got %q", got)
	}
	if again := normalizeRawRequest(got); again != got {
		t.Errorf("CRLF 规整应幂等，got %q", again)
	}
	m, target, headers, body := splitRawRequest("POST /x HTTP/1.1\r\nHost: a\r\nContent-Length: 1\r\n\r\nZ\r\n")
	if m != "POST" || target != "/x" || headers != "Host: a\r\nContent-Length: 1" || string(body) != "Z\r\n" {
		t.Errorf("splitRawRequest = %q %q %q %q", m, target, headers, body)
	}
}

// TestParseRawResponsesCountsStatusLines 一个字节流里的多个响应要逐个解析并按原文切开，
// 首响应的状态码/头可用；切出来的各段原文供漏洞详情逐条展示（发 2 个请求收回 3 个响应的场景）。
func TestParseRawResponsesCountsStatusLines(t *testing.T) {
	raw := okResp("a") + notFoundResp("b") + strings.Replace(okResp("c"), "200 OK", "500 X", 1)
	resp, n, parts := parseRawResponses([]byte(raw))
	if n != 3 {
		t.Errorf("应解析出 3 个响应，实际 %d", n)
	}
	if resp.StatusCode != 200 || string(resp.Body) != raw {
		t.Errorf("首响应状态码=%d，Body 应为完整原始字节流", resp.StatusCode)
	}
	if resp.HeadersMap["Content-Type"] != "text/html" {
		t.Errorf("首响应头应可用，got %v", resp.HeadersMap)
	}
	if len(parts) != 3 || parts[0] != okResp("a") || parts[1] != notFoundResp("b") {
		t.Errorf("应按响应逐个切出原文，实际 %d 段: %q", len(parts), parts)
	}
	if strings.Join(parts, "") != raw {
		t.Errorf("各段拼回去应等于原始字节流")
	}
	if _, n0, p0 := parseRawResponses(nil); n0 != 0 || len(p0) != 1 {
		t.Errorf("空输入应解析出 0 个响应、1 个空段，实际 n=%d parts=%q", n0, p0)
	}
}

// TestRawRequestEvidenceSplitsExtraResponses 证据展示：发 2 个请求（第 1 步走私探测、第 2 步复用连接）、
// 收回 3 个响应时，漏洞详情应是 3 个条目——[请求1｜响应1]、[空请求｜响应2（被走私请求的响应）]、[请求2｜响应3]，
// 且第 1 条的响应只含它自己的首个响应（不把后面的响应夹带进去）。
func TestRawRequestEvidenceSplitsExtraResponses(t *testing.T) {
	srv := startRawTestServer(t, func(data string, write func(string)) {
		if strings.Contains(data, "/attack") {
			write(okResp("first") + notFoundResp("smuggled"))
		} else {
			write(okResp("follow"))
		}
	})
	base := "GET %s HTTP/1.1\r\nHost: {{Host}}\r\n\r\n"
	sc := newRawScanner(t, srv.url(),
		[]conf.RequestConfig{
			{Method: "GET", Url: "/attack", Unsafe: true, PostData: fmt.Sprintf(base, "/attack")},
			{Method: "GET", Url: "/follow", Unsafe: true, ReuseConn: "reuse", PostData: fmt.Sprintf(base, "/follow")},
		},
		[]conf.MatchRule{{MatchType: "status", ResponseIndex: -1, Condition: "equals", Content: "200"}})
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("Run: found=%v err=%v", found, err)
	}
	form := sc.opt.VulnForm
	flow := sc.opt.Flow
	detail := sc.buildDetailForSnapshots(form, flow, sc.lastSnapshots)
	if detail == nil {
		t.Fatal("应能构建漏洞明细")
	}
	reqs := detail.Requests
	if len(reqs) != 3 {
		t.Fatalf("发 2 个请求收回 3 个响应应展示为 3 个条目，实际 %d", len(reqs))
	}
	for i, r := range reqs {
		if r.Index != i {
			t.Errorf("条目序号应连续：第 %d 条 Index=%d", i, r.Index)
		}
	}
	if !strings.HasPrefix(reqs[0].RequestData, "GET /attack HTTP/1.1") || reqs[0].ResponseData != okResp("first") {
		t.Errorf("第 1 条 = 请求1｜它自己的首个响应，实际 req=%q resp=%q", reqs[0].RequestData, reqs[0].ResponseData)
	}
	if reqs[1].RequestData != "" || reqs[1].ResponseData != notFoundResp("smuggled") {
		t.Errorf("第 2 条 = 空请求｜被走私请求的响应，实际 req=%q resp=%q", reqs[1].RequestData, reqs[1].ResponseData)
	}
	if !strings.HasPrefix(reqs[2].RequestData, "GET /follow HTTP/1.1") || reqs[2].ResponseData != okResp("follow") {
		t.Errorf("第 3 条 = 请求2｜响应3，实际 req=%q resp=%q", reqs[2].RequestData, reqs[2].ResponseData)
	}
	if len(detail.Flows) != 3 || detail.Flows[1].RawResponseOriginal == nil || len(detail.Flows[1].RawResponseOriginal) == 0 {
		t.Errorf("流量包列表应同样包含被走私请求的响应：len=%d", len(detail.Flows))
	}
}
