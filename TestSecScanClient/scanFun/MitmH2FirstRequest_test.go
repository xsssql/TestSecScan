package scanFun

// MitmH2FirstRequest_test.go —— Firefox（ALPN 协商 h2）经网关的**首次**请求（2026-12-14）
//
// 用户报障（内网统信 + Firefox）：
//   「端口确实启动成功，但第一次访问网页经常 502，刷新一下又正常；
//     再打开另一个页面又 502，再刷新又正常。」
//
// "第一次不行、刷新就好" 是典型的**连接/流级别初始化顺序**问题：刷新会新建连接、
// 让某些初始化先发生过。Firefox 对 HTTPS 站点默认走 h2（ALPN），而内层 go-mitmproxy
// 对 h2 走的是另一条分支（http2.Server.ServeConn，上下文来自 context.Background()）。
// 本文件用真实的 h2 客户端逐条路径验证：新连接上的**第一个**流必须成功。
//
// 覆盖：
//   ① 非透明代理（普通 CONNECT 抓包）：首个 GET 必须 200，且目标侧确实收到请求；
//   ② 连续两个新连接各自的首个请求都必须 200（模拟"打开一个页面 → 再打开另一个"）；
//   ③ 同一 h2 连接上的后续流也必须 200。

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"golang.org/x/net/http2"
)

// newH2ProxyClient 返回一个"经网关做 CONNECT + h2"的客户端。
// 每个 client 复用同一条 TCP-CONNECT-隧道；每次 Do 是一个新 h2 流。
func newH2ProxyClient(t *testing.T, gwPort int, targetHost string, keepH2 bool) (*http.Client, func()) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+itoa(gwPort), 5*time.Second)
	if err != nil {
		t.Fatalf("连网关失败: %v", err)
	}
	if _, err := io.WriteString(conn, "CONNECT "+targetHost+" HTTP/1.1\r\nHost: "+targetHost+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	br := newTestReader(conn)
	status := readLine(t, br)
	if !strings.Contains(status, "200") {
		t.Fatalf("CONNECT 失败: %q", status)
	}
	for {
		l := readLine(t, br)
		if strings.TrimSpace(l) == "" {
			break
		}
	}

	tlsConn := tls.Client(conn, &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         strings.Split(targetHost, ":")[0],
		NextProtos:         []string{"h2", "http/1.1"},
	})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	t.Logf("node gateway negotiated=%q", tlsConn.ConnectionState().NegotiatedProtocol)
	if p := tlsConn.ConnectionState().NegotiatedProtocol; p != "h2" {
		t.Fatalf("期望协商 h2（Firefox 默认），实际 %q", p)
	}

	tr := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			return tlsConn, nil
		},
	}
	if !keepH2 {
		tr.DisableCompression = true
	}
	c := &http.Client{Transport: tr, Timeout: 15 * time.Second}
	return c, func() { _ = tlsConn.Close() }
}

func TestGatewayH2FirstRequestSucceeds(t *testing.T) {
	withMitmTestEnv(t)

	var hits int64
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><title>ok</title></html>"))
	}))
	t.Cleanup(target.Close)
	targetHost := strings.TrimPrefix(target.URL, "https://")

	const taskIde = "task-h2-first"
	cleanupTask(t, taskIde)
	gwPort := testPort(t)
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     "127.0.0.1:" + itoa(gwPort),
		ControllerProxyListenPort: "8899",
	}
	if err := (&ScanFunClient{}).InitMITMProxy(cfg); err != nil {
		t.Fatalf("启动实例失败: %v", err)
	}

	do := func(pageNum int) {
		client, closeFn := newH2ProxyClient(t, gwPort, targetHost, true)
		defer closeFn()
		resp, err := client.Get("https://" + targetHost + "/page" + itoa(pageNum))
		if err != nil {
			t.Fatalf("第 %d 个页面首请求失败（浏览器表现为 502）: %v", pageNum, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("第 %d 个页面首请求状态码 = %d（期望 200），body=%q", pageNum, resp.StatusCode, string(body))
		}
	}

	// ①②：两个新连接，各自的首个请求（用户说的"打开一个页面，再打开另一个页面"）
	do(1)
	do(2)

	// ③：同一连接上的后续流
	client, closeFn := newH2ProxyClient(t, gwPort, targetHost, true)
	defer closeFn()
	for i := 3; i <= 5; i++ {
		resp, err := client.Get("https://" + targetHost + "/page" + itoa(i))
		if err != nil {
			t.Fatalf("同一 h2 连接上第 %d 个流失败: %v", i, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("同一 h2 连接上第 %d 个流状态码 = %d", i, resp.StatusCode)
		}
	}

	if got := atomic.LoadInt64(&hits); got < 5 {
		t.Fatalf("目标只收到 %d 个请求（期望 ≥5）：说明部分请求没有真正到达上游", got)
	}
}

// 并发复现（Firefox 打开一个页面的真实形态）：同一条 h2 连接上同时发起 N 个流。
// 首开 502 的典型成因是"多个流共享/竞争同一条上游连接"，单流串行永远测不出来。
func TestGatewayH2ConcurrentStreamsOnNewConn(t *testing.T) {
	withMitmTestEnv(t)

	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 稍微延迟，放大并发流对上游连接的竞争窗口
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><title>ok</title></html>"))
	}))
	t.Cleanup(target.Close)
	targetHost := strings.TrimPrefix(target.URL, "https://")

	const taskIde = "task-h2-conc"
	cleanupTask(t, taskIde)
	gwPort := testPort(t)
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     "127.0.0.1:" + itoa(gwPort),
		ControllerProxyListenPort: "8899",
	}
	if err := (&ScanFunClient{}).InitMITMProxy(cfg); err != nil {
		t.Fatalf("启动实例失败: %v", err)
	}

	for round := 1; round <= 3; round++ {
		client, closeFn := newH2ProxyClient(t, gwPort, targetHost, true)
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			go func(i int) {
				resp, err := client.Get("https://" + targetHost + "/c" + itoa(round) + "-" + itoa(i))
				if err != nil {
					errs <- err
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode != 200 {
					errs <- io.ErrUnexpectedEOF
				} else {
					errs <- nil
				}
			}(i)
		}
		for i := 0; i < 8; i++ {
			if err := <-errs; err != nil {
				closeFn()
				t.Fatalf("第 %d 轮并发流中有请求失败（浏览器表现为页面 502）: %v", round, err)
			}
		}
		closeFn()
	}
}

// 对比实验：让中间网关像控制器那样"新拨一条 TCP + 重写 CONNECT 头"，再原样透传。
// 若这里 ALPN 退化成 http/1.1，说明控制器那一跳的转发方式本身有问题。
func TestGatewayViaRewritingRelayKeepsALPN(t *testing.T) {
	withMitmTestEnv(t)

	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(target.Close)
	targetHost := strings.TrimPrefix(target.URL, "https://")

	const taskIde = "task-h2-relay"
	cleanupTask(t, taskIde)
	gwPort := testPort(t)
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     "127.0.0.1:" + itoa(gwPort),
		ControllerProxyListenPort: "8899",
	}
	if err := (&ScanFunClient{}).InitMITMProxy(cfg); err != nil {
		t.Fatalf("启动实例失败: %v", err)
	}

	// 前置：浏览器连到一个"转发层"，该层对每个 CONNECT 新拨网关并重写 CONNECT 头
	relayLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = relayLn.Close() })
	go func() {
		for {
			c, err := relayLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := newTestReader(c)
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				for {
					l, err := br.ReadString('\n')
					if err != nil {
						return
					}
					if strings.TrimSpace(l) == "" {
						break
					}
				}
				// 与控制器一致：新拨一条 TCP，重写 CONNECT 头
				up, err := net.DialTimeout("tcp", "127.0.0.1:"+itoa(gwPort), 5*time.Second)
				if err != nil {
					return
				}
				defer up.Close()
				if _, err := io.WriteString(up, "CONNECT "+strings.SplitN(strings.TrimSpace(line), " ", 3)[1]+" HTTP/1.1\nHost: "+strings.SplitN(strings.TrimSpace(line), " ", 3)[1]+"\n\n"); err != nil {
					return
				}
				ubr := newTestReader(up)
				st, err := ubr.ReadString('\n')
				if err != nil || !strings.Contains(st, "200") {
					return
				}
				for {
					l, err := ubr.ReadString('\n')
					if err != nil || strings.TrimSpace(l) == "" {
						break
					}
				}
				if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\n\n"); err != nil {
					return
				}
				go func() { _, _ = io.Copy(up, br) }()
				_, _ = io.Copy(c, ubr)
			}(c)
		}
	}()

	var gotProtos []string
	mitmTestOnClientHello = func(host string, protos []string) { gotProtos = protos }
	t.Cleanup(func() { mitmTestOnClientHello = nil })

	relayAddr := relayLn.Addr().String()
	conn, err := net.DialTimeout("tcp", relayAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, "CONNECT "+targetHost+" HTTP/1.1\nHost: "+targetHost+"\n\n"); err != nil {
		t.Fatal(err)
	}
	br := newTestReader(conn)
	st := readLine(t, br)
	if !strings.Contains(st, "200") {
		t.Fatalf("relay CONNECT 失败: %q", st)
	}
	for {
		l := readLine(t, br)
		if strings.TrimSpace(l) == "" {
			break
		}
	}
	tc := tls.Client(&relayConn{Conn: conn, r: br}, &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         strings.Split(targetHost, ":")[0],
		NextProtos:         []string{"h2", "http/1.1"},
	})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	t.Logf("gateway saw client ALPN: %v", gotProtos)
	if got := tc.ConnectionState().NegotiatedProtocol; got != "h2" {
		t.Fatalf("经转发层后 ALPN=%q（期望 h2）——控制器那一跳的转发方式会让 Firefox 退化成 http/1.1", got)
	}
}

type relayConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *relayConn) Read(p []byte) (int, error) { return c.r.Read(p) }
