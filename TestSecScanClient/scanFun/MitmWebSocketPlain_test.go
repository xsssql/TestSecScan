package scanFun

// 明文 WebSocket（ws://，经 HTTP 代理、不经过 CONNECT 隧道）被动抓包回归（2026-12-27）。
//
// 用户报障：MuMu 模拟器里的 test App 用 Burp 能看到 3 个请求，本工具只有 2 个，少的是
// `GET /quote HTTP/1.1` + `Upgrade: websocket`（quotesdk.mktdata.cn，子协议 ncloud）。
// 根因：明文 Upgrade 请求进内层 go-mitmproxy 后无条件走普通 attack()，没有 WebSocket 分流；
// 上游 101 之后 Go Transport 把连接当响应体返回，读.body 永远不结束 ⇒ 客户端拿不到 101，
// Response 钩子不触发，HTTP 列表与 WebSocket 页都没有这条记录。

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	conf "github.com/TestSecScanClient/confType"
)

// startPlainWSEchoServer 起一个明文 ws:// 回显服务，记录握手请求里透传上来的头。
func startPlainWSEchoServer(t *testing.T) (addr string, origin, cookie *string) {
	t.Helper()
	var gotOrigin, gotCookie string
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrigin = r.Header.Get("Origin")
		gotCookie = r.Header.Get("Cookie")
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if err := conn.WriteMessage(mt, append([]byte("echo:"), msg...)); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://"), &gotOrigin, &gotCookie
}

// wsClientFrame 组一个带掩码的客户端文本帧（RFC 6455 §5.3）。
func wsClientFrame(payload string) []byte {
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	frame := []byte{0x80 | websocket.TextMessage, 0x80 | byte(len(payload))} // FIN + 文本帧；掩码位置 1
	frame = append(frame, mask...)
	for i := 0; i < len(payload); i++ {
		frame = append(frame, payload[i]^mask[i%4]) // 载荷紧跟掩码键，逐字节异或
	}
	return frame
}

// readWSFrame 从客户端视角读一个服务端文本帧（行情推送很短，不做分片）。
func readWSFrame(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		t.Fatalf("读帧头失败: %v", err)
	}
	if head[0]&0x0f != websocket.TextMessage {
		t.Fatalf("帧类型 = %d，期望文本帧", head[0]&0x0f)
	}
	n := int(head[1] & 0x7f)
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatalf("读帧体失败: %v", err)
	}
	return string(body)
}

// TestMitmWebSocketPlainUpgradeCaptured 明文 ws:// 升级：客户端拿到 101 并收发消息，
// 握手进 HTTP 列表（101）与 WebSocket 页；握手头（Origin/Cookie/子协议）透传到上游。
func TestMitmWebSocketPlainUpgradeCaptured(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, gotOrigin, gotCookie := startPlainWSEchoServer(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-wsplain1"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := "GET /quote HTTP/1.1\r\n" +
		"Host: " + targetAddr + "\r\n" +
		"Connection: Upgrade\r\n" +
		"Pragma: no-cache\r\n" +
		"Cache-Control: no-cache\r\n" +
		"User-Agent: Mozilla/5.0 (Linux; Android 12; wv)\r\n" +
		"Upgrade: websocket\r\n" +
		"Origin: null\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Accept-Language: zh-CN,zh;q=0.9\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Cookie: sid=abc123\r\n" +
		"Sec-WebSocket-Protocol: ncloud\r\n" +
		"\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatalf("读握手响应失败（客户端没有拿到 101）: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("握手状态 = %d，期望 101（Upgrade 请求被当普通 HTTP 转发了）", resp.StatusCode)
	}
	if _, err := conn.Write(wsClientFrame("hi")); err != nil {
		t.Fatal(err)
	}
	if got := readWSFrame(t, r); got != "echo:hi" {
		t.Fatalf("消息回显失败: %q", got)
	}
	_, _ = conn.Write([]byte{0x88, 0x00}) // close

	// 握手头必须透传到上游（服务端常按 Origin/Cookie 做鉴权）。
	deadline := time.Now().Add(3 * time.Second)
	for *gotOrigin == "" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if *gotOrigin != "null" || *gotCookie != "sid=abc123" {
		t.Fatalf("握手头未透传上游: Origin=%q Cookie=%q", *gotOrigin, *gotCookie)
	}

	// WebSocket 页：建连 + 发送 + 接收 + 关闭。
	deadline = time.Now().Add(3 * time.Second)
	for {
		var hasStart, hasSend, hasRecv bool
		for _, c := range wsCapturedFlows(taskIde) {
			switch c.StatusType {
			case 0:
				hasStart = true
			case 1:
				hasSend = true
			case 2:
				hasRecv = true
			}
		}
		if hasStart && hasSend && hasRecv {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("WebSocket 页缺少记录: start=%v send=%v recv=%v", hasStart, hasSend, hasRecv)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// HTTP 列表：与 Burp 一致，握手请求以 101 显示在「扫描URL」里。
	var flows []*conf.HttpCapturedFlow
	deadline = time.Now().Add(3 * time.Second)
	for {
		if flows = waitCapturedHTTP(t, taskIde); len(flows) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(flows) != 1 {
		t.Fatalf("HTTP 列表握手条数 = %d，期望 1", len(flows))
	}
	cf := flows[0]
	if cf.StatusCode != 101 || cf.Method != "GET" || !strings.HasSuffix(cf.URL, "/quote") {
		t.Fatalf("握手记录不符: %s %s → %d", cf.Method, cf.URL, cf.StatusCode)
	}
	if !strings.Contains(string(cf.RequestHeadersRaw), "Upgrade: websocket") ||
		!strings.Contains(string(cf.RequestHeadersRaw), "Sec-Websocket-Key: "+key) { // net/http 把头名规范化成 Sec-Websocket-Key
		t.Fatalf("握手请求头不完整: %q", cf.RequestHeadersRaw)
	}
	if !strings.Contains(cf.ResponseHeadersRaw, "Sec-Websocket-Accept") { // net/http 把头名规范化成 Sec-Websocket-*
		t.Fatalf("握手响应头缺少 Sec-WebSocket-Accept: %q", cf.ResponseHeadersRaw)
	}
}

// TestMitmWebSocketPlainAbsoluteForm 浏览器/OkHttp 经代理发的 absolute-form 握手
// （`GET http://host/quote` 与 `GET ws://host/quote` 两种写法）同样要升级成功。
func TestMitmWebSocketPlainAbsoluteForm(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, _, _ := startPlainWSEchoServer(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-wsplain2"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	for i, scheme := range []string{"http", "ws"} {
		conn := dialGateway(t, gwPort)
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
		req := fmt.Sprintf("GET %s://%s/quote?q=%d HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n",
			scheme, targetAddr, i, targetAddr, key)
		if _, err := conn.Write([]byte(req)); err != nil {
			t.Fatal(err)
		}
		r := bufio.NewReader(conn)
		resp, err := http.ReadResponse(r, &http.Request{Method: "GET"})
		if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
			conn.Close()
			t.Fatalf("[%s] 握手状态 = %v / %d，期望 101", scheme, err, resp.StatusCode)
		}
		_, _ = conn.Write(wsClientFrame("p" + scheme))
		if got := readWSFrame(t, r); got != "echo:p"+scheme {
			conn.Close()
			t.Fatalf("[%s] 消息回显失败: %q", scheme, got)
		}
		_ = conn.Close()
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		n := 0
		for _, c := range wsCapturedFlows(taskIde) {
			if c.StatusType == 0 {
				n++
			}
		}
		if n == 2 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("WebSocket 页建连记录 = %d，期望 2", n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestMitmWebSocketPlainUpgradeRejected 上游拒绝升级（非 101）：按普通 HTTP 响应原样回给
// 客户端并进 HTTP 列表，不能卡住连接。
func TestMitmWebSocketPlainUpgradeRejected(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	var hits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("X-Reject", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("no"))
	}))
	t.Cleanup(target.Close)
	targetAddr := strings.TrimPrefix(target.URL, "http://")

	gwPort := freeTCPPort(t)
	const taskIde = "t-wsplain3"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := fmt.Sprintf("GET http://%s/quote HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", targetAddr, targetAddr, key)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, body := readHTTPResponse(t, bufio.NewReader(conn))
	if status != "HTTP/1.1 403 Forbidden" || body != "no" {
		t.Fatalf("上游拒绝升级时应原样返回，实际 %q body=%q", status, body)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("目标收到 %d 个请求，期望 1", n)
	}

	var flows []*conf.HttpCapturedFlow
	deadline := time.Now().Add(3 * time.Second)
	for {
		if flows = waitCapturedHTTP(t, taskIde); len(flows) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(flows) != 1 || flows[0].StatusCode != 403 {
		t.Fatalf("拒绝升级的握手应进 HTTP 列表且状态 403，实际 %d 条 %+v", len(flows), flows)
	}
}

// TestMitmWebSocketPlainKeepAliveHTTPFirst 同一客户端连接先发一个普通请求再发 Upgrade：
// 前一个请求的响应不受影响，Upgrade 仍能升级。
func TestMitmWebSocketPlainKeepAliveHTTPFirst(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr, _, _ := startPlainWSEchoServer(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-wsplain4"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	// 先发一个普通 GET（不带 Upgrade 头），服务端回 400（gorilla 对非升级请求的应答），响应完整即可。
	// 两个请求都用 absolute-form：网关只改写每条连接上的**第一个**请求行，后续请求原样转给
	// 内层代理（内层只认 absolute-form，这是网关既有口径，不在本次修复范围）。
	plain := fmt.Sprintf("GET http://%s/info HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	if _, err := conn.Write([]byte(plain)); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	first, err := http.ReadResponse(r, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatalf("读普通响应失败: %v", err)
	}
	// 读完响应体，读指针才停在下一个响应的开头
	_, _ = io.Copy(io.Discard, first.Body)

	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	up := fmt.Sprintf("GET http://%s/quote HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", targetAddr, targetAddr, key)
	if _, err := conn.Write([]byte(up)); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(r, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatalf("同一连接上的握手响应读取失败: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		t.Fatalf("握手状态 = %d，期望 101；响应头 %v；体 %q", resp.StatusCode, resp.Header, body)
	}
	_, _ = conn.Write(wsClientFrame("ka"))
	if got := readWSFrame(t, r); got != "echo:ka" {
		t.Fatalf("消息回显失败: %q", got)
	}
}

// TestMitmWebSocketPlainDialFailed 握手拨号失败（目标端口没人听）：客户端收到 502，
// 这条请求作为"失败的请求"进 HTTP 列表（与 Burp 一致；旧实现拨号失败时记录会被丢掉）。
func TestMitmWebSocketPlainDialFailed(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	deadAddr := fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t))
	gwPort := freeTCPPort(t)
	const taskIde = "t-wsplain5"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	conn := dialGateway(t, gwPort)
	defer conn.Close()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := fmt.Sprintf("GET http://%s/quote HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", deadAddr, deadAddr, key)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	status, _ := readHTTPResponse(t, bufio.NewReader(conn))
	if !strings.Contains(status, "502") {
		t.Fatalf("拨号失败应回 502，实际 %q", status)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		flows := waitCapturedHTTP(t, taskIde)
		if len(flows) > 0 {
			cf := flows[0]
			if cf.IsRequestSuccess || cf.Method != "GET" || cf.StatusCode != 0 ||
				!strings.Contains(cf.Domain, deadAddr) {
				t.Fatalf("失败的握手记录不符: %+v", cf)
			}
			if !strings.Contains(string(cf.RawRequestOriginal), "Upgrade: websocket") {
				t.Fatalf("失败记录应保留原始握手请求: %q", cf.RawRequestOriginal)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("拨号失败的握手没有进 HTTP 列表")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
