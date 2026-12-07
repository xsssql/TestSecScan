package scanFun

// 节点 MITM 网关的 HTTP 兼容性回归（2026-11-02）。
//
// 事故背景：用户用 Burp + Autorize 批量重放请求，GUI「扫描URL」只出现一两条，
// Burp 里大部分响应是 `HTTP/1.1 400 Bad Request`。真机复现确认 400 来自内部
// go-mitmproxy：它只接受 absolute-form 请求（`GET http://host/path`），
// 收到 origin-form（`GET /path`）会直接回 400「此为代理服务器，不能直接发起请求」，
// 且该分支在抓包 addon 之前返回，所以这些请求不会出现在扫描URL列表里。
//
// 本文件钉住修复后的口径：
//  1. origin-form 按 Host 补全为 absolute-form 后仍能被抓包/转发；
//  2. 真正访问代理下载页（Host 端口 == 网关端口）仍然返回证书页；
//  3. 通过代理访问回环上的其他端口不再被误判为"访问代理自身"；
//  4. absolute-form / keep-alive / 大请求头 + 代理认证 仍正常；
//  5. PassiveTraffic 为 nil 时启动实例，Response 回调不得 panic（否则响应不回浏览器）。

import (
	"bufio"
	"encoding/base64"
	"fmt"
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

// ---------- 辅助 ----------

func startGatewayWithCfg(t *testing.T, cfg conf.NewWebScanTaskConfig, gwPort int) {
	t.Helper()
	cfg.ScanNodeMitmProxyPort = fmt.Sprintf("127.0.0.1:%d", gwPort)
	if cfg.ControllerProxyListenPort == "" {
		cfg.ControllerProxyListenPort = "8899"
	}
	if err := (&ScanFunClient{}).InitMITMProxy(cfg); err != nil {
		t.Fatalf("启动 MITM 实例失败: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
}

func startProbeTarget(t *testing.T) (addr string, got *int64) {
	t.Helper()
	var n int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&n, 1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://"), &n
}

func dialGateway(t *testing.T, gwPort int) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	return conn
}

// readHTTPResponse 读一个响应（测试侧只处理 Content-Length，目标/网关都不发 chunked）。
func readHTTPResponse(t *testing.T, r *bufio.Reader) (status, body string) {
	t.Helper()
	status, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("读状态行失败: %v", err)
	}
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("读响应头失败: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "content-length:") {
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(low, "content-length:")), "%d", &length)
		}
	}
	if length >= 0 {
		buf := make([]byte, length)
		if _, err := io.ReadFull(r, buf); err != nil {
			t.Fatalf("读响应体失败: %v", err)
		}
		body = string(buf)
	} else {
		buf, _ := io.ReadAll(r)
		body = string(buf)
	}
	return strings.TrimSpace(status), body
}

func waitCapturedHTTP(t *testing.T, taskIde string) []*conf.HttpCapturedFlow {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		conf.L.Lock()
		var flows []*conf.HttpCapturedFlow
		if conf.GConf.PassiveTraffic != nil {
			flows = conf.GConf.PassiveTraffic[taskIde].AllHttpCap
		}
		conf.L.Unlock()
		if len(flows) > 0 || time.Now().After(deadline) {
			return flows
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ---------- 1. origin-form 补全 + 抓包 + nil map 回归 ----------

func TestProxyGatewayOriginFormRewrittenAndCaptured(t *testing.T) {
	withMitmTestEnv(t)
	// 回归 nil map：启动前显式置 nil，createMITMInstance 必须自己初始化。
	conf.GConf.PassiveTraffic = nil

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-orifo001"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	req := fmt.Sprintf("POST /a?x=1 HTTP/1.1\r\nHost: %s\r\nContent-Length: 5\r\nConnection: close\r\n\r\nhello", targetAddr)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))

	if status != "HTTP/1.1 200 OK" {
		t.Fatalf("origin-form 应被补全后转发，实际状态 %q body=%q", status, body)
	}
	if body != "ok" {
		t.Fatalf("响应体 = %q，期望 ok", body)
	}
	if n := atomic.LoadInt64(got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}

	flows := waitCapturedHTTP(t, taskIde)
	if len(flows) != 1 {
		t.Fatalf("抓包条数 = %d，期望 1", len(flows))
	}
	// cf.URL 是 GUI 列用的 path+query（common.GetUrlAdd），域名看 cf.Domain——
	// 两者都符合预期才说明 origin-form 已被补全成可扫描的绝对 URL 并完成抓包。
	wantDomain := "http://" + targetAddr
	if flows[0].Domain != wantDomain {
		t.Fatalf("抓包 Domain = %q，期望 %q（origin-form 必须按 Host 补全）", flows[0].Domain, wantDomain)
	}
	if flows[0].URL != "/a?x=1" {
		t.Fatalf("抓包 URL = %q，期望 /a?x=1", flows[0].URL)
	}
}

// ---------- 2. 真正访问代理下载页仍返回证书页 ----------

func TestProxyGatewayCertPageForSelfOriginForm(t *testing.T) {
	withMitmTestEnv(t)

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: "t-orifo002"}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	// Host 端口 == 网关端口：这是"直接访问代理端口"，必须继续返回证书页。
	req := fmt.Sprintf("GET / HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n\r\n", gwPort)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))

	if status != "HTTP/1.1 200 OK" {
		t.Fatalf("访问代理自身应返回证书页，实际 %q", status)
	}
	if !strings.Contains(body, "TestSecScan - Root Certificate") {
		t.Fatalf("响应不是证书下载页: %.120q", body)
	}
	if n := atomic.LoadInt64(got); n != 0 {
		t.Fatalf("证书页请求不应转发到目标，目标却收到 %d 个", n)
	}
	_ = targetAddr
}

// ---------- 3. 回环上的其他端口不再被误判为代理自身 ----------

func TestProxyGatewayLoopbackTargetIsNotCertPage(t *testing.T) {
	withMitmTestEnv(t)

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: "t-orifo003"}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	// absolute-form 访问 127.0.0.1:<目标端口>：旧实现只看主机名不看端口，会返回证书页。
	req := fmt.Sprintf("GET http://%s/x HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", targetAddr, targetAddr)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))

	if status != "HTTP/1.1 200 OK" || body != "ok" {
		t.Fatalf("回环目标应正常转发，实际 %q body=%q", status, body)
	}
	if n := atomic.LoadInt64(got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}

// ---------- 4. absolute-form / keep-alive 仍正常 ----------

func TestProxyGatewayAbsoluteFormKeepAlive(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: "t-orifo004"}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	r := bufio.NewReader(conn)
	for i := 0; i < 3; i++ {
		req := fmt.Sprintf("POST http://%s/ka%d HTTP/1.1\r\nHost: %s\r\nContent-Length: 5\r\n\r\nhello", targetAddr, i, targetAddr)
		if _, err := conn.Write([]byte(req)); err != nil {
			t.Fatalf("第 %d 个请求写入失败: %v", i, err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
		status, body := readHTTPResponse(t, r)
		if status != "HTTP/1.1 200 OK" || body != "ok" {
			t.Fatalf("keep-alive 第 %d 个请求异常: %q body=%q", i, status, body)
		}
	}
	if n := atomic.LoadInt64(got); n != 3 {
		t.Fatalf("目标收到 %d 个请求，期望 3", n)
	}
}

// ---------- 5. 大请求头 + 代理认证（旧实现 8KB 截断会破坏认证/请求头） ----------

func TestProxyGatewayBigHeadWithAuth(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:           "t-orifo005",
		MitmProxyAuthUser: "user",
		MitmProxyAuthPass: "pass",
	}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	auth := base64.StdEncoding.EncodeToString([]byte("user:pass"))
	// Cookie 故意超过 8KB，且 Proxy-Authorization 放在它后面（旧实现第一次 Read 读不到认证头）。
	bigCookie := "Cookie: " + strings.Repeat("a", 9000)
	req := fmt.Sprintf("POST /big HTTP/1.1\r\nHost: %s\r\n%s\r\nProxy-Authorization: Basic %s\r\nContent-Length: 5\r\nConnection: close\r\n\r\nhello",
		targetAddr, bigCookie, auth)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))

	if status != "HTTP/1.1 200 OK" || body != "ok" {
		t.Fatalf("大请求头 + 认证应正常转发，实际 %q body=%q", status, body)
	}
	if n := atomic.LoadInt64(got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}

// ---------- 6. 407 后同一连接重发（reader 复用正确性） ----------

func TestProxyGatewayAuthRetrySameConn(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, got := startProbeTarget(t)
	gwPort := freeTCPPort(t)
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:           "t-orifo006",
		MitmProxyAuthUser: "user",
		MitmProxyAuthPass: "pass",
	}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	r := bufio.NewReader(conn)

	// 第一次不带认证：应 407，且连接保持。
	req1 := fmt.Sprintf("GET http://%s/retry HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	if _, err := conn.Write([]byte(req1)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, _ := readHTTPResponse(t, r)
	if !strings.Contains(status, "407") {
		t.Fatalf("未认证请求应返回 407，实际 %q", status)
	}
	if n := atomic.LoadInt64(got); n != 0 {
		t.Fatalf("未认证请求不应到达目标，目标却收到 %d 个", n)
	}

	// 同一连接重发，带认证头：应 200。
	auth := base64.StdEncoding.EncodeToString([]byte("user:pass"))
	req2 := fmt.Sprintf("GET http://%s/retry HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\nConnection: close\r\n\r\n", targetAddr, targetAddr, auth)
	if _, err := conn.Write([]byte(req2)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, r)
	if status != "HTTP/1.1 200 OK" || body != "ok" {
		t.Fatalf("认证重试应成功，实际 %q body=%q", status, body)
	}
	if n := atomic.LoadInt64(got); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}
}
