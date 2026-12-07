package scanFun

// MitmCertDownloadE2E_test.go —— 证书下载页的端到端验证（2026-09-23）
//
// 起一个真实的 ProxyAuthGateway（只做证书页那一段），用真实 TCP 连接分别验证：
//  1. **明文 http**：`GET / HTTP/1.1` 与 `Host: tss` / `Host: testsecscan` 都能拿到下载页；
//  2. **https（直接访问端口）**：客户端直接 TLS 握手到代理端口，也能拿到同一个页面；
//  3. **https（经代理访问 https://tss）**：`CONNECT tss:443` → 200 → TLS → 页面。
//
// 这三条路径都**必须**工作，因为用户拿到的入口说法是"访问 http://tss 或 http://testsecscan
// 可以直接下载根证书，最好同时兼容 https"——任一条不通，现场就会出现"按文档做却下不来证书"。

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/TestSecTcpSec/mitmca"
	"github.com/tjfoc/gmsm/gmtls"
)

// startCertPageGateway 起一个只处理"访问代理自身"的最小网关，返回监听地址与清理函数。
//
// 用真实 listener 而不是直接调函数：证书页面走的是**裸 TCP + 手写 HTTP 响应**，
// 只有真的连上去才能验证响应格式、TLS 握手与别名判定。
func startCertPageGateway(t *testing.T) (string, func()) {
	t.Helper()
	withTempCertDir(t) // 隔离证书目录，并注册 mitmca.Reset 清理

	bundle, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyRootCert(bundle); err != nil {
		t.Fatal(err)
	}

	// 国密根证书（2026-11-03）：下载页同时提供 GM 证书，GM 浏览器访问 https://tss 也走这里。
	t.Cleanup(mitmca.ResetGM)
	gmBundle, err := mitmca.GenerateGM()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyGMRootCert(gmBundle); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	gw := &ProxyAuthGateway{
		ListenAddr:  ln.Addr().String(),
		BackendAddr: "127.0.0.1:1", // 不会被用到：所有请求都命中"访问代理自身"
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go gw.handleConn(conn)
		}
	}()

	return ln.Addr().String(), func() { _ = ln.Close() }
}

// readHTTPBody 读一个 HTTP 响应，返回状态行与 body
func readHTTPBody(t *testing.T, r *bufio.Reader) (string, string) {
	t.Helper()
	status, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("读状态行失败: %v", err)
	}

	contentLength := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("读响应头失败: %v", err)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "content-length:") {
			fmt.Sscanf(strings.TrimSpace(trimmed[len("content-length:"):]), "%d", &contentLength)
		}
	}

	if contentLength < 0 {
		// Connection: close 时一直读到 EOF
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				sb.Write(buf[:n])
			}
			if err != nil {
				break
			}
		}
		return strings.TrimSpace(status), sb.String()
	}

	body := make([]byte, contentLength)
	if _, err := readFull(r, body); err != nil {
		t.Fatalf("读 body 失败: %v", err)
	}
	return strings.TrimSpace(status), string(body)
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func TestCertPagePlainHTTPWithAliasHosts(t *testing.T) {
	addr, stop := startCertPageGateway(t)
	defer stop()

	cases := []struct {
		name string
		req  string
	}{
		{"根路径", "GET / HTTP/1.1\r\nHost: " + addr + "\r\nConnection: close\r\n\r\n"},
		{"别名 tss", "GET / HTTP/1.1\r\nHost: tss\r\nConnection: close\r\n\r\n"},
		{"别名 testsecscan", "GET / HTTP/1.1\r\nHost: testsecscan\r\nConnection: close\r\n\r\n"},
		{"别名 TSS 大写", "GET / HTTP/1.1\r\nHost: TSS\r\nConnection: close\r\n\r\n"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			if _, err := conn.Write([]byte(c.req)); err != nil {
				t.Fatal(err)
			}
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

			status, body := readHTTPBody(t, bufio.NewReader(conn))
			if !strings.Contains(status, "200") {
				t.Fatalf("状态行应为 200，实际 %q", status)
			}
			if !strings.Contains(body, "root.cer") {
				t.Fatalf("%s 应返回证书下载页（含 root.cer），实际内容前 200 字: %.200s", c.name, body)
			}
		})
	}
}

func TestCertPageDirectHTTPS(t *testing.T) {
	addr, stop := startCertPageGateway(t)
	defer stop()

	// 用户要求"最好同时兼容 https"：直接 https://<代理地址>/ 必须能出页面。
	// 证书是自签根证书，客户端这里 InsecureSkipVerify（用户浏览器会提示不受信任，
	// 但那正是他来下载证书的原因）。
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", addr, &tls.Config{
		InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatalf("直连 TLS 握手失败: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: " + addr + "\r\nConnection: close\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	status, body := readHTTPBody(t, bufio.NewReader(conn))
	if !strings.Contains(status, "200") {
		t.Fatalf("状态行应为 200，实际 %q", status)
	}
	if !strings.Contains(body, "root.cer") {
		t.Fatalf("https 直连应返回证书下载页，实际前 200 字: %.200s", body)
	}
}

func TestCertPageViaConnectAlias(t *testing.T) {
	addr, stop := startCertPageGateway(t)
	defer stop()

	// 浏览器配了代理后访问 https://tss，会先发 CONNECT tss:443
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

	if _, err := conn.Write([]byte("CONNECT tss:443 HTTP/1.1\r\nHost: tss:443\r\n\r\n")); err != nil {
		t.Fatal(err)
	}

	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if !strings.Contains(status, "200") {
		t.Fatalf("CONNECT 应回 200 Connection Established，实际 %q", status)
	}
	// 吃掉剩余的响应头
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应头失败: %v", err)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}

	// 隧道建立后做 TLS，再发一个 GET
	tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, ServerName: "tss"})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("CONNECT 隧道内 TLS 握手失败: %v", err)
	}

	if _, err := tlsConn.Write([]byte("GET / HTTP/1.1\r\nHost: tss\r\nConnection: close\r\n\r\n")); err != nil {
		t.Fatal(err)
	}

	pageStatus, body := readHTTPBody(t, bufio.NewReader(tlsConn))
	if !strings.Contains(pageStatus, "200") {
		t.Fatalf("页面状态行应为 200，实际 %q", pageStatus)
	}
	if !strings.Contains(body, "root.cer") {
		t.Fatalf("CONNECT 别名路径应返回证书下载页，实际前 200 字: %.200s", body)
	}
}

func TestConnectToRealHostNotHijacked(t *testing.T) {
	// 反向守卫：正常 CONNECT 外部站点**不能**被当成"访问代理自身"而劫持成证书页。
	// 否则用户一配代理，所有 HTTPS 访问都会变成证书下载页。
	gw := &ProxyAuthGateway{ListenAddr: "127.0.0.1:8891"}

	if gw.isConnectToProxyAlias("CONNECT example.com:443 HTTP/1.1") {
		t.Fatal("CONNECT 外部站点被误判为代理别名")
	}
	if gw.isConnectToProxyAlias("CONNECT tss:443 HTTP/1.1") == false {
		t.Fatal("CONNECT tss 应被识别为代理别名")
	}
	if gw.isConnectToProxyAlias("CONNECT testsecscan:443 HTTP/1.1") == false {
		t.Fatal("CONNECT testsecscan 应被识别为代理别名")
	}
	if gw.isConnectToProxyAlias("garbage") {
		t.Fatal("畸形 CONNECT 行不应被识别为别名")
	}
}

// TestCertPageDirectHTTPSGM 国密浏览器直接访问代理端口（https://<代理地址>/）也能拿到下载页。
func TestCertPageDirectHTTPSGM(t *testing.T) {
	addr, stop := startCertPageGateway(t)
	defer stop()

	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	gmConn := gmtls.Client(conn, &gmtls.Config{
		GMSupport:          gmtls.NewGMSupport(),
		InsecureSkipVerify: true,
		ServerName:         "tss",
	})
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err := gmConn.Handshake(); err != nil {
		t.Fatalf("国密直连握手失败: %v", err)
	}
	_ = conn.SetDeadline(time.Time{})

	if _, err := gmConn.Write([]byte("GET / HTTP/1.1\r\nHost: " + addr + "\r\nConnection: close\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = gmConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	status, body := readHTTPBody(t, bufio.NewReader(gmConn))
	if !strings.Contains(status, "200") {
		t.Fatalf("状态行应为 200，实际 %q", status)
	}
	for _, want := range []string{"root.cer", "GMroot.cer", "TestSecscan-GM.pem"} {
		if !strings.Contains(body, want) {
			t.Fatalf("国密下载页应包含 %s，实际前 300 字: %.300s", want, body)
		}
	}
}

// TestCertPageViaConnectAliasGM 国密浏览器经代理访问 https://tss（CONNECT + TLCP）也能拿到下载页。
func TestCertPageViaConnectAliasGM(t *testing.T) {
	addr, stop := startCertPageGateway(t)
	defer stop()

	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

	if _, err := conn.Write([]byte("CONNECT tss:443 HTTP/1.1\r\nHost: tss:443\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if !strings.Contains(status, "200") {
		t.Fatalf("CONNECT 应回 200，实际 %q", status)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应头失败: %v", err)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}

	gmConn := gmtls.Client(conn, &gmtls.Config{
		GMSupport:          gmtls.NewGMSupport(),
		InsecureSkipVerify: true,
		ServerName:         "tss",
	})
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err := gmConn.Handshake(); err != nil {
		t.Fatalf("CONNECT 隧道内国密握手失败: %v", err)
	}
	_ = conn.SetDeadline(time.Time{})

	if _, err := gmConn.Write([]byte("GET / HTTP/1.1\r\nHost: tss\r\nConnection: close\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = gmConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	pageStatus, body := readHTTPBody(t, bufio.NewReader(gmConn))
	if !strings.Contains(pageStatus, "200") {
		t.Fatalf("页面状态行应为 200，实际 %q", pageStatus)
	}
	if !strings.Contains(body, "GMroot.cer") {
		t.Fatalf("CONNECT 别名（国密）应返回国密证书下载页，实际前 300 字: %.300s", body)
	}
}
