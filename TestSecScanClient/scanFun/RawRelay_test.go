package scanFun

// 畸形 / 走私类 HTTP 请求原样透传回归（2026-12-27，见 rawRelay.go）。
//
// 旧实现把请求交给内层 net/http 解析：`Transfer-Encoding: xchunked` → 501、两个不一致的
// Content-Length → 400，这两个响应在抓包钩子之前就返回了，「扫描URL」里**没有**这条请求；
// CL.TE / TE.CL 虽然进了列表，但被规范化后重新序列化转发，抓到的不是客户端发出的字节。
// 现在这类连接按原始字节隧道到目标并整段录制（RawRelayed=true）。

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// rawEchoTarget 起一个"把收到的请求字节原样放进响应体回显"的目标，用于断言到达目标的字节。
func rawEchoTarget(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
				got, _ := io.ReadAll(c)
				body := got
				_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: " +
					strconv.Itoa(len(body)) + "\r\nX-Echo: 1\r\n\r\n"))
				_, _ = c.Write(body)
			}(c)
		}
	}()
	return ln.Addr().String()
}

// sendRawAndWait 经网关发一段原始字节，读完响应后关连接；返回响应与响应体。
// 返回前等到任务的抓包条数超过 before（记录已落表）。
func sendRawAndWait(t *testing.T, gwPort int, taskIde, raw string, before int) (*http.Response, []byte) {
	t.Helper()
	conn := dialGateway(t, gwPort)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if _, err := conn.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "POST"})
	if err != nil {
		t.Fatalf("读响应失败: %v", err)
	}
	echo, _ := io.ReadAll(resp.Body)
	_ = conn.Close()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if len(capturedHTTP(t, taskIde)) > before || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return resp, echo
}

// rawBody 取原始报文里空行之后的体（兼容 CRLF 与裸 LF）。
func rawBody(raw string) string {
	if i := strings.Index(raw, "\r\n\r\n"); i >= 0 {
		return raw[i+4:]
	}
	if i := strings.Index(raw, "\n\n"); i >= 0 {
		return raw[i+2:]
	}
	return ""
}

func capturedHTTP(t *testing.T, taskIde string) []*conf.HttpCapturedFlow {
	t.Helper()
	conf.L.Lock()
	defer conf.L.Unlock()
	if conf.GConf.PassiveTraffic == nil {
		return nil
	}
	return append([]*conf.HttpCapturedFlow(nil), conf.GConf.PassiveTraffic[taskIde].AllHttpCap...)
}

// TestRawRelaySmuggleVariants 各类走私 / 畸形写法：目标收到**逐字节相同**的请求，
// 扫描URL 出现一条 RawRelayed 记录，原始包就是客户端发出的那份。
func TestRawRelaySmuggleVariants(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	target := rawEchoTarget(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-rawrelay1"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	cases := []struct{ name, reason, raw string }{
		{"CL.TE", "cl-te", "POST /smug HTTP/1.1\r\nHost: " + target + "\r\nContent-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nGET /smuggled HTTP/1.1\r\nHost: " + target + "\r\n\r\n"},
		{"TE.CL", "cl-te", "POST /smug HTTP/1.1\r\nHost: " + target + "\r\nContent-Length: 6\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nA\r\n0\r\n\r\n"},
		{"TE.obfuscated", "transfer-encoding", "POST /smug HTTP/1.1\r\nHost: " + target + "\r\nTransfer-Encoding: xchunked\r\nContent-Length: 4\r\n\r\nabcd"},
		{"dupCL", "content-length", "POST /smug HTTP/1.1\r\nHost: " + target + "\r\nContent-Length: 5\r\nContent-Length: 4\r\n\r\nabcd"},
		{"bareLF", "bare-lf", "POST /smug HTTP/1.1\nHost: " + target + "\nContent-Length: 4\n\nabcd"},
		{"obs-fold", "obs-fold", "POST /smug HTTP/1.1\r\nHost: " + target + "\r\nX-Long: a\r\n b\r\nContent-Length: 4\r\n\r\nabcd"},
	}
	for i, c := range cases {
		before := len(capturedHTTP(t, taskIde))
		raw := strings.Replace(c.raw, "POST /smug", "POST /smug"+strconv.Itoa(i), 1)
		resp, echo := sendRawAndWait(t, gwPort, taskIde, raw, before)

		// 目标回显的是它收到的字节：必须与客户端发出的完全一致
		//（网关只把 origin-form 请求行补全为 absolute-form）
		if resp.Header.Get("X-Echo") != "1" {
			t.Fatalf("[%s] 目标没有回显（status=%d）", c.name, resp.StatusCode)
		}
		want := strings.Replace(raw, "POST /smug"+strconv.Itoa(i)+" ", "POST http://"+target+"/smug"+strconv.Itoa(i)+" ", 1)
		if string(echo) != want {
			t.Fatalf("[%s] 目标收到的字节与客户端发出的不一致: got=%q want=%q", c.name, echo, want)
		}

		flows := capturedHTTP(t, taskIde)
		if len(flows) != before+1 {
			t.Fatalf("[%s] 扫描URL 条数 %d → %d，期望 +1", c.name, before, len(flows))
		}
		cf := flows[len(flows)-1]
		if !cf.RawRelayed || cf.RawRelayReason != c.reason {
			t.Fatalf("[%s] RawRelayed=%v reason=%q，期望 true/%q", c.name, cf.RawRelayed, cf.RawRelayReason, c.reason)
		}
		if cf.StatusCode != 200 || !cf.IsRequestSuccess {
			t.Fatalf("[%s] 记录状态 = %d success=%v", c.name, cf.StatusCode, cf.IsRequestSuccess)
		}
		if string(cf.RawRequestOriginal) != want {
			t.Fatalf("[%s] 原始请求包记录不符: %q", c.name, cf.RawRequestOriginal)
		}
		if wantBody := rawBody(want); string(cf.RequestBody) != wantBody {
			t.Fatalf("[%s] 请求体记录 = %q，期望 %q", c.name, cf.RequestBody, wantBody)
		}
		if !strings.HasPrefix(string(cf.RawResponseOriginal), "HTTP/1.1 200 OK\r\n") || string(cf.ResponseBody) != want {
			t.Fatalf("[%s] 响应记录不符: %.200q", c.name, cf.RawResponseOriginal)
		}
		if cf.Method != "POST" || cf.Domain != "http://"+target || cf.TLS != "HTTP" {
			t.Fatalf("[%s] Method/Domain/TLS = %q %q %q", c.name, cf.Method, cf.Domain, cf.TLS)
		}
	}
}

// TestRawRelayAbsoluteFormAndAuth absolute-form 畸形请求 + 代理认证：Proxy-Authorization 不发给目标。
func TestRawRelayAbsoluteFormAndAuth(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	target := rawEchoTarget(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-rawrelay2"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:           taskIde,
		MitmProxyAuthUser: "user",
		MitmProxyAuthPass: "pass",
	}, gwPort)

	raw := "POST http://" + target + "/smug HTTP/1.1\r\nHost: " + target +
		"\r\nProxy-Authorization: Basic dXNlcjpwYXNz\r\nContent-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n"
	conn := dialGateway(t, gwPort)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if _, err := conn.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "POST"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode == http.StatusProxyAuthRequired {
		// 未认证被拒：同一连接重发带认证（网关在同一连接上等重试）
		_, _ = io.Copy(io.Discard, resp.Body)
		if _, err := conn.Write([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		resp, err = http.ReadResponse(br, &http.Request{Method: "POST"})
		if err != nil {
			t.Fatal(err)
		}
	}
	echo, _ := io.ReadAll(resp.Body)
	_ = conn.Close()
	if resp.StatusCode != 200 || string(echo) != strings.Replace(raw, "Proxy-Authorization: Basic dXNlcjpwYXNz\r\n", "", 1) {
		t.Fatalf("目标应收到去掉认证头的原始请求: status=%d got=%q", resp.StatusCode, echo)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		flows := capturedHTTP(t, taskIde)
		if len(flows) > 0 {
			cf := flows[len(flows)-1]
			if !cf.RawRelayed || cf.URL != "/smug" {
				t.Fatalf("记录不符: RawRelayed=%v URL=%q", cf.RawRelayed, cf.URL)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("扫描URL 没有出现原样透传记录")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestRawRelayNotTriggeredForNormalRequest 合法请求不走原样透传（仍由内层解析、抓包、匹配替换）。
func TestRawRelayNotTriggeredForNormalRequest(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-rawrelay3"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	req := "POST http://" + targetAddr + "/ok HTTP/1.1\r\nHost: " + targetAddr +
		"\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))
	if status != "HTTP/1.1 200 OK" || body != "ok" {
		t.Fatalf("合法 chunked 请求应正常转发: %q body=%q", status, body)
	}
	flows := waitCapturedHTTP(t, taskIde)
	if len(flows) != 1 || flows[0].RawRelayed {
		t.Fatalf("合法请求不应标记原样透传: %d 条 RawRelayed=%v", len(flows), len(flows) > 0 && flows[0].RawRelayed)
	}
	_ = got
}

// TestRawRelayIdleFinalizeKeepAlive 客户端保持连接不关：收到响应并静默后记录照样落表，
// 隧道继续可用（后续请求仍能到达目标）。
func TestRawRelayIdleFinalizeKeepAlive(t *testing.T) {
	// 回显目标每条连接只读 800ms：第一条连接上的两次请求会被合并回显，这里只断言"隧道没断"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	hits := 0
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					req, err := http.ReadRequest(br)
					if err != nil {
						return
					}
					_, _ = io.Copy(io.Discard, req.Body)
					mu.Lock()
					hits++
					mu.Unlock()
					_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok"))
				}
			}(c)
		}
	}()
	target := ln.Addr().String()

	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil
	gwPort := freeTCPPort(t)
	const taskIde = "t-rawrelay4"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	for i := 0; i < 2; i++ {
		// 裸 LF 行尾：net/http 的 ReadRequest 也接受，目标才能在同一连接上继续服务
		raw := "POST http://" + target + "/smug HTTP/1.1\nHost: " + target + "\nContent-Length: 4\n\nabcd"
		if _, err := conn.Write([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			// 第一次之后保持连接静默，等"已有响应 + 静默"定稿
			resp, err := http.ReadResponse(br, &http.Request{Method: "POST"})
			if err != nil || resp.StatusCode != 200 {
				t.Fatalf("第一次请求失败: %v / %v", err, resp)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			deadline := time.Now().Add(5 * time.Second)
			for len(capturedHTTP(t, taskIde)) == 0 {
				if time.Now().After(deadline) {
					t.Fatal("连接未关闭时记录没有按静默定稿")
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
	}
	// 第二次请求（隧道继续）：目标能收到
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := hits
		mu.Unlock()
		if n >= 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("定稿后隧道断了：目标没收到第二个请求")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
