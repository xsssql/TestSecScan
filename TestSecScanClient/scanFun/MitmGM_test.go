package scanFun

// MitmGM_test.go —— 国密（TLCP / SM2）MITM 回归测试（2026-11-03）
//
// 覆盖三条真实链路：
//  1. 国密浏览器 → MITM（同端口识别 TLCP）→ 国密站点；
//  2. 普通浏览器 → MITM → 只支持国密的站点（普通 TLS 失败后自动改走 SM2）；
//  3. 国密浏览器 → MITM → 普通 HTTPS 站点（国密握手失败后自动回退标准 TLS）。
//
// 三条都要求"同一个监听端口"，不额外开端口。

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TestSecTcpSec/mitmca"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	"github.com/tjfoc/gmsm/gmtls"
)

// initTestGMCA 初始化一套国密根证书（进程级持有者）。
func initTestGMCA(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	b, err := mitmca.GenerateGM()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mitmca.SetGM(dir, b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mitmca.ResetGM)
	return dir
}

// gmTestCertPair 用测试国密 CA 为 host 签一套签名/加密证书。
func gmTestCertPair(t *testing.T, ca *mitmca.GMCA, host string) (gmtls.Certificate, gmtls.Certificate) {
	t.Helper()
	sign, enc, err := gmLeafCertificates(ca, host)
	if err != nil {
		t.Fatal(err)
	}
	return *sign, *enc
}

// startTestGMServer 起一个"只支持国密"的站点（GMSSLOnly + 静态双证书）。
func startTestGMServer(t *testing.T, ca *mitmca.GMCA, host string, body string) int {
	t.Helper()
	sign, enc := gmTestCertPair(t, ca, host)
	cfg := &gmtls.Config{
		GMSupport:    gmtls.NewGMSupport(), // GMSSLOnly
		Certificates: []gmtls.Certificate{sign, enc},
		NextProtos:   []string{"http/1.1"},
	}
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
			safeGo("mitm-gm-test-conn", func() {
				defer c.Close()
				tc := gmtls.Server(c, cfg)
				if err := tc.Handshake(); err != nil {
					return
				}
				br := bufio.NewReader(tc)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				_ = req.Body.Close()
				resp := fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
				_, _ = tc.Write([]byte(resp))
			})
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

type gmTestProxy struct {
	addr        string
	mu          sync.Mutex
	gmFallbacks []string
}

func (p *gmTestProxy) fallbackSnapshot() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.gmFallbacks...)
}

// startTestProxyWithGM 起一个同时支持普通/国密证书的 MITM 实例。
func startTestProxyWithGM(t *testing.T, caDir, gmDir string) *gmTestProxy {
	t.Helper()
	port, err := GetAvailablePort(52000, 59000)
	if err != nil {
		t.Fatal(err)
	}
	tp := &gmTestProxy{addr: fmt.Sprintf("127.0.0.1:%d", port)}
	p, err := proxy.NewProxy(&proxy.Options{
		Addr:        tp.addr,
		SslInsecure: true,
		CaRootPath:  caDir,
		NewCaFunc:   newCAFunc(caDir),
		GMCert:      newGMCertSource(gmDir),
		OnGMUpstreamFallback: func(host string, firstErr error) {
			tp.mu.Lock()
			tp.gmFallbacks = append(tp.gmFallbacks, host)
			tp.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.Start() }()
	time.Sleep(800 * time.Millisecond)
	t.Cleanup(func() { _ = p.Close() })
	return tp
}

// gmProxyGet 用国密客户端经代理访问 hostPort（全程 TLCP）。
func gmProxyGet(t *testing.T, proxyAddr, hostPort string) (string, error) {
	t.Helper()
	host := hostOnly(hostPort)
	pu, _ := url.Parse("http://" + proxyAddr)
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.Dial("tcp", pu.Host)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", hostPort, hostPort); err != nil {
		return "", err
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("CONNECT 返回 %d", resp.StatusCode)
	}
	_ = conn.SetReadDeadline(time.Time{})

	gmConn := gmtls.Client(conn, &gmtls.Config{
		GMSupport:          gmtls.NewGMSupport(),
		InsecureSkipVerify: true,
		ServerName:         host,
	})
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err := gmConn.Handshake(); err != nil {
		return "", err
	}
	_ = conn.SetDeadline(time.Time{})

	req := fmt.Sprintf("GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", hostPort)
	if _, err := gmConn.Write([]byte(req)); err != nil {
		return "", err
	}
	_ = gmConn.SetReadDeadline(time.Now().Add(8 * time.Second))
	resp2, err := http.ReadResponse(bufio.NewReader(gmConn), nil)
	if err != nil {
		return "", err
	}
	defer resp2.Body.Close()
	b, _ := io.ReadAll(resp2.Body)
	return string(b), nil
}

// 1. 国密浏览器 → MITM（同端口识别 TLCP）→ 国密站点。
func TestMITMGMTarget(t *testing.T) {
	caDir := initTestCA(t)
	gmDir := initTestGMCA(t)
	gmCA := mitmca.CurrentGM()
	port := startTestGMServer(t, gmCA, "localhost", "ok")
	tp := startTestProxyWithGM(t, caDir, gmDir)

	body, err := gmProxyGet(t, tp.addr, fmt.Sprintf("localhost:%d", port))
	if err != nil {
		t.Fatalf("国密站点经代理访问失败: %v", err)
	}
	if body != "ok" {
		t.Fatalf("响应异常: %q", body)
	}
}

// 2. 普通浏览器（标准 TLS 前端）→ MITM → 只支持国密的站点。
func TestMITMStandardClientToGMTarget(t *testing.T) {
	caDir := initTestCA(t)
	gmDir := initTestGMCA(t)
	gmCA := mitmca.CurrentGM()
	port := startTestGMServer(t, gmCA, "localhost", "ok")
	tp := startTestProxyWithGM(t, caDir, gmDir)

	target := fmt.Sprintf("https://localhost:%d/", port)
	if err := proxyGet(t, tp.addr, target, nil); err != nil {
		t.Fatalf("普通浏览器访问国密站点失败: %v", err)
	}
	if got := tp.fallbackSnapshot(); len(got) == 0 || got[0] != "localhost" {
		t.Fatalf("期望触发国密回退回调，实际 %v", got)
	}
}

// 3. 国密浏览器 → MITM → 普通 HTTPS 站点（国密握手失败后回退标准 TLS）。
func TestMITMGMClientToStandardTarget(t *testing.T) {
	caDir := initTestCA(t)
	gmDir := initTestGMCA(t)
	cert := testTLSCert(t, []string{"localhost"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	tp := startTestProxyWithGM(t, caDir, gmDir)

	body, err := gmProxyGet(t, tp.addr, fmt.Sprintf("localhost:%d", port))
	if err != nil {
		t.Fatalf("国密浏览器访问普通站点失败: %v", err)
	}
	if !strings.Contains(body, "ok") {
		t.Fatalf("响应异常: %q", body)
	}
}
