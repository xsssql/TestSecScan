package scanFun

// 回归（2026-11-02）：Burp 批量 HTTPS 只出现极少数请求、其余 CONNECT 后无请求。
//
// 根因：http.Server 解析 CONNECT 时可能把客户端紧随其后的 TLS ClientHello 预读进
// Hijack 返回的 bufio.Reader；go-mitmproxy 旧实现丢弃这批字节，内层 TLS 服务端等不到
// ClientHello、客户端等不到 ServerHello，握手超时后 RST。单请求不易命中，批量/高并发必现。
//
// 本用例把 CONNECT 与 ClientHello 放在同一次 Write 里，强制触发预读路径。

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"golang.org/x/net/http2"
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

// pipelinedConnectConn 首次 Write 时把 CONNECT 请求行与 TLS ClientHello 合并成一次写出；
// 首次 Read 时先消费代理返回的 "200 Connection Established" 响应头。
type pipelinedConnectConn struct {
	net.Conn
	connectLine string
	br          *bufio.Reader
	wrote       bool
	readStatus  bool
}

func (c *pipelinedConnectConn) Write(b []byte) (int, error) {
	if !c.wrote {
		c.wrote = true
		buf := make([]byte, 0, len(c.connectLine)+len(b))
		buf = append(buf, c.connectLine...)
		buf = append(buf, b...)
		if _, err := c.Conn.Write(buf); err != nil {
			return 0, err
		}
		return len(b), nil
	}
	return c.Conn.Write(b)
}

func (c *pipelinedConnectConn) Read(b []byte) (int, error) {
	if !c.readStatus {
		c.readStatus = true
		for {
			line, err := c.br.ReadString('\n')
			if err != nil {
				return 0, err
			}
			if line == "\r\n" || line == "\n" {
				break
			}
		}
	}
	return c.br.Read(b)
}

func TestProxyGatewayCONNECTPipelinedClientHello(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var got int64
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&got, 1)
		_, _ = w.Write([]byte("ok"))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	gwPort := freeTCPPort(t)
	const taskIde = "t-pipel001"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))

	pc := &pipelinedConnectConn{
		Conn:        raw,
		connectLine: "CONNECT " + targetAddr + " HTTP/1.1\r\n\r\n",
		br:          bufio.NewReader(raw),
	}
	tlsConn := tls.Client(pc, &tls.Config{InsecureSkipVerify: true}) // 测试客户端不校验证书
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败（CONNECT 预读的 ClientHello 丢失）: %v", err)
	}

	req := fmt.Sprintf("GET /pipelined HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", targetAddr)
	if _, err := io.WriteString(tlsConn, req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tlsConn), nil)
	if err != nil {
		t.Fatalf("读响应失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("响应 = %d %q，期望 200 ok", resp.StatusCode, body)
	}
	if n := atomic.LoadInt64(&got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}

// TestProxyGatewayCONNECTHTTP2PriorKnowledge 覆盖 Burp 2021.5 的 h2 prior knowledge：
// CONNECT 隧道内 TLS 握手后直接发 `PRI * HTTP/2.0`（不依赖 ALPN），旧实现会把它当
// HTTP/1.1 请求转发给目标，目标返回标准 400 Bad Request。
func TestProxyGatewayCONNECTHTTP2PriorKnowledge(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var got int64
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&got, 1)
		_, _ = w.Write([]byte("ok"))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	gwPort := freeTCPPort(t)
	const taskIde = "t-h2pri001"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))

	if _, err := raw.Write([]byte("CONNECT " + targetAddr + " HTTP/1.1\r\nHost: " + targetAddr + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(raw)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应失败: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	tlsConn := tls.Client(&bufConn{Conn: raw, r: br}, &tls.Config{InsecureSkipVerify: true})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}

	// http2.Transport 在已握手的连接上直接发 h2 preface（prior knowledge），不依赖 ALPN。
	tr := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			return tlsConn, nil
		},
		DisableCompression: true,
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	resp, err := client.Get("https://" + targetAddr + "/h2-prior")
	if err != nil {
		t.Fatalf("h2 prior knowledge 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("响应 = %d %q，期望 200 ok（h2 preface 被当 HTTP/1.1 转发会得到 400）", resp.StatusCode, body)
	}
	if n := atomic.LoadInt64(&got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}

type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// TestProxyGatewayCONNECTALPNH2 覆盖 Burp/Autorize 批量重放只提供 ALPN h2 的情况：
// 旧实现 lazy 路径只广告 http/1.1，协商结果为空，Burp 在 TLS 握手成功后直接关闭连接。
func TestProxyGatewayCONNECTALPNH2(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var got int64
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&got, 1)
		_, _ = w.Write([]byte("ok"))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	gwPort := freeTCPPort(t)
	const taskIde = "t-alpn001"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))

	if _, err := raw.Write([]byte("CONNECT " + targetAddr + " HTTP/1.1\r\nHost: " + targetAddr + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(raw)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应失败: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	tlsConn := tls.Client(&bufConn{Conn: raw, r: br}, &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	if gotProto := tlsConn.ConnectionState().NegotiatedProtocol; gotProto != "h2" {
		t.Fatalf("ALPN 协商 = %q，期望 h2（只广告 http/1.1 会让 Burp 放弃连接）", gotProto)
	}

	tr := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			return tlsConn, nil
		},
		DisableCompression: true,
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	resp, err := client.Get("https://" + targetAddr + "/alpn-h2")
	if err != nil {
		t.Fatalf("h2 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("响应 = %d %q，期望 200 ok", resp.StatusCode, body)
	}
	if n := atomic.LoadInt64(&got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}

// TestProxyGatewayCONNECTALPNPreferH2 覆盖 Burp/Autorize 的真实 ALPN 列表：
// ClientHello 同时提供 h2 和 http/1.1，但 Burp 实际要求 h2；服务器若协商 h1，
// 它会在握手后立刻断开。必须优先 h2，并确认 h2 请求能被抓包入库。
func TestProxyGatewayCONNECTALPNPreferH2(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var got int64
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&got, 1)
		_, _ = w.Write([]byte("ok"))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	gwPort := freeTCPPort(t)
	const taskIde = "t-alpn002"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))

	if _, err := raw.Write([]byte("CONNECT " + targetAddr + " HTTP/1.1\r\nHost: " + targetAddr + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(raw)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应失败: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	// Burp 批量重放的实际 ALPN 列表：h2 + http/1.1。
	tlsConn := tls.Client(&bufConn{Conn: raw, r: br}, &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	if gotProto := tlsConn.ConnectionState().NegotiatedProtocol; gotProto != "h2" {
		t.Fatalf("ALPN 协商 = %q，期望 h2（Burp 在协商 h1 后会直接断开）", gotProto)
	}

	tr := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			return tlsConn, nil
		},
		DisableCompression: true,
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	resp, err := client.Get("https://" + targetAddr + "/alpn-prefer-h2")
	if err != nil {
		t.Fatalf("h2 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("响应 = %d %q，期望 200 ok", resp.StatusCode, body)
	}
	if n := atomic.LoadInt64(&got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
	if flows := waitCapturedHTTP(t, taskIde); len(flows) < 1 {
		t.Fatalf("h2 请求未进入被动流量表（GUI 扫描URL 会看不到）")
	}
}

// startFlakyDownstreamProxy 起一个"第一次 CONNECT 直接断开、之后正常"的下游代理，
// 模拟用户实测的 `read tcp ...->129.204.154.127:7777: use of closed network connection`。
func startFlakyDownstreamProxy(t *testing.T, targetAddr string) (string, *int32) {
	t.Helper()
	var count int32
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				var req strings.Builder
				for {
					line, err := br.ReadString('\n')
					if err != nil {
						return
					}
					req.WriteString(line)
					if line == "\r\n" || line == "\n" {
						break
					}
				}
				if !strings.HasPrefix(req.String(), "CONNECT") {
					return
				}
				if atomic.AddInt32(&count, 1) == 1 {
					return // 第一次：读完 CONNECT 后直接断开
				}
				if _, err := c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
					return
				}
				backend, err := net.DialTimeout("tcp", targetAddr, 3*time.Second)
				if err != nil {
					return
				}
				defer backend.Close()
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(backend, c); done <- struct{}{} }()
				go func() { _, _ = io.Copy(c, backend); done <- struct{}{} }()
				<-done
			}(conn)
		}
	}()
	return ln.Addr().String(), &count
}

// TestProxyGatewayDownstreamProxyRetry 覆盖"下游代理在批量并发下断连"必须自动重试的场景：
// 第一次 CONNECT 被下游代理断开，代理侧应重建上游连接重放请求，而不是 RequestError 502。
func TestProxyGatewayDownstreamProxyRetry(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var got int64
	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&got, 1)
		_, _ = w.Write([]byte("ok"))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	downAddr, downConns := startFlakyDownstreamProxy(t, targetAddr)

	gwPort := freeTCPPort(t)
	const taskIde = "t-dsretry01"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:                 taskIde,
		CaptureDownProxyAddress: "http://" + downAddr,
	}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))

	if _, err := raw.Write([]byte("CONNECT " + targetAddr + " HTTP/1.1\r\nHost: " + targetAddr + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(raw)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 响应失败: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	tlsConn := tls.Client(&bufConn{Conn: raw, r: br}, &tls.Config{InsecureSkipVerify: true})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	req := fmt.Sprintf("GET /downstream-retry HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", targetAddr)
	if _, err := io.WriteString(tlsConn, req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tlsConn), nil)
	if err != nil {
		t.Fatalf("读响应失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("响应 = %d %q，期望 200 ok（下游代理断连未被重试）", resp.StatusCode, body)
	}
	if n := atomic.LoadInt32(downConns); n != 2 {
		t.Fatalf("下游代理连接数 = %d，期望 2（第一次断连 + 重试）", n)
	}
	if n := atomic.LoadInt64(&got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}
