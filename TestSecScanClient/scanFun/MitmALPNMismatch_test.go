package scanFun

// MitmALPNMismatch_test.go —— 「首开 502、刷新就好」的回归护栏（2026-12-14）
//
// 用户报障（内网统信 + Firefox，浏览器直连扫描节点网关端口）：
//   「第一次访问网页经常 502，刷新一下又能打开；打开另一个页面又 502，再刷新又正常。」
//
// 根因：内层 go-mitmproxy 的 h1/h2 分流**只看 ALPN**。浏览器协商出 h2 后，
// 首个请求却可能仍以 HTTP/1.1 形态发出（连接复用/代理层重发/预连接后降级），
// http2.Server 把它判为 `bogus greeting` 直接断开、不回任何响应 ⇒ 浏览器 502。
// 刷新后重新握手、真正发 h2 帧就正常。
//
// 本文件构造这条真实链路：CONNECT → 网关 200 → 客户端 TLS **声明 h2** →
// 却在连接上发 HTTP/1.1 请求。修复前必然失败（EOF/无响应），修复后必须 200。
// 同时反向验证：真正发 h2 帧（PRI preface）的连接仍走 h2，不被误降级。

import (
	"bufio"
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
)

// gatewayConn 建立到网关的 CONNECT 隧道并完成客户端 TLS 握手，返回 TLS 连接与 ALPN。
func gatewayConn(t *testing.T, gwPort int, targetHost string, offer []string) (*tls.Conn, string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+itoa(gwPort), 5*time.Second)
	if err != nil {
		t.Fatalf("连网关失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := io.WriteString(conn, "CONNECT "+targetHost+" HTTP/1.1\r\nHost: "+targetHost+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	st, err := br.ReadString('\n')
	if err != nil || !strings.Contains(st, "200") {
		t.Fatalf("CONNECT 失败: %q err=%v", st, err)
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil || strings.TrimSpace(l) == "" {
			break
		}
	}
	tc := tls.Client(&alpnTestConn{Conn: conn, r: br}, &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         strings.Split(targetHost, ":")[0],
		NextProtos:         offer,
	})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("客户端 TLS 握手失败: %v", err)
	}
	return tc, tc.ConnectionState().NegotiatedProtocol
}

type alpnTestConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *alpnTestConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// startGatewayForALPN 起一个带自签根证书的 MITM 实例，返回网关端口。
func startGatewayForALPN(t *testing.T, taskIde string) int {
	t.Helper()
	withMitmTestEnv(t)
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
	return gwPort
}

func TestGatewayHandlesHTTP1RequestOnH2ALPN(t *testing.T) {
	var hits int64
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><title>ok</title></html>"))
	}))
	t.Cleanup(target.Close)
	targetHost := strings.TrimPrefix(target.URL, "https://")

	gwPort := startGatewayForALPN(t, "task-alpn-mismatch")

	// 重复多轮：用户是"经常"出现，必须稳定
	for round := 1; round <= 5; round++ {
		tc, alpn := gatewayConn(t, gwPort, targetHost, []string{"h2", "http/1.1"})
		if alpn != "h2" {
			t.Fatalf("第 %d 轮：期望协商 h2（浏览器形态），实际 %q", round, alpn)
		}
		// 关键：ALPN 是 h2，但发 HTTP/1.1 请求（真实浏览器首请求就是这样）
		if _, err := io.WriteString(tc, "GET /p"+itoa(round)+" HTTP/1.1\r\nHost: "+targetHost+
			"\r\nAccept: */*\r\nConnection: close\r\n\r\n"); err != nil {
			t.Fatalf("第 %d 轮：写请求失败: %v", round, err)
		}
		br := bufio.NewReader(tc)
		_ = tc.SetReadDeadline(time.Now().Add(10 * time.Second))
		status, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("第 %d 轮：ALPN=h2 但发 HTTP/1.1 请求后没有响应（%v）——这正是浏览器看到 502 的场景", round, err)
		}
		if !strings.Contains(status, "200") {
			t.Fatalf("第 %d 轮：状态行 = %q（期望 200）", round, strings.TrimSpace(status))
		}
		_ = tc.Close()
	}
	if got := atomic.LoadInt64(&hits); got < 5 {
		t.Fatalf("目标只收到 %d 个请求（期望 5），说明部分请求没有真正转发到上游", got)
	}
}

func TestGatewayH2PrefaceStillUsesH2(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(target.Close)
	targetHost := strings.TrimPrefix(target.URL, "https://")

	gwPort := startGatewayForALPN(t, "task-alpn-h2keep")

	tc, alpn := gatewayConn(t, gwPort, targetHost, []string{"h2", "http/1.1"})
	if alpn != "h2" {
		t.Fatalf("期望协商 h2，实际 %q", alpn)
	}
	// 发真正的 h2 连接前言：内层必须仍然走 http2.Server（不能被误降级成 h1）
	if _, err := io.WriteString(tc, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"); err != nil {
		t.Fatalf("写 h2 preface 失败: %v", err)
	}
	br := bufio.NewReader(tc)
	_ = tc.SetReadDeadline(time.Now().Add(5 * time.Second))
	// h2 server 会回 SETTINGS 帧；若被误当 h1，会回 HTTP/1.1 400 或直接断开
	first, err := br.Peek(1)
	if err != nil {
		t.Fatalf("h2 preface 后没有收到任何数据（可能被误判为 h1）: %v", err)
	}
	if first[0] == 'H' {
		head, _ := br.Peek(64)
		t.Fatalf("h2 preface 被当成 HTTP/1.1 处理了（收到 %q）", string(head))
	}
}
