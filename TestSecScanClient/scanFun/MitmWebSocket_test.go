package scanFun

// WebSocket 被动流量回归（2026-11-03）。
//
// 用户报障：App 经被动监听抓 WebSocket，GUI「WebSocket」页只显示"WebSocket 连接已关闭"；
// 同样的 App/下游代理换成 Burp 却正常。节点日志显示 WebSocketStart 与 WebSocketEnd
// 相差仅几毫秒、零消息，说明 101 握手成功后被对端立即关闭。
//
// 两个真实缺陷（本文件的用例逐条钉住）：
//  1. 子协议丢失：handle/handleWSS 把 Sec-WebSocket-Protocol 当握手头丢弃，上游收到的是
//     "无子协议"握手，回给客户端的 101 也不含 Sec-WebSocket-Protocol；严格校验的客户端
//     （Java-WebSocket / 部分 OkHttp 封装 / 自研 NSDK）会在 101 后立即断开。
//  2. 重复建上游连接：CONNECT 阶段（httpsDialFirstAttack）已经向下游代理 CONNECT + TLS 到
//     目标，handleWSS 又重开一条。现场下游代理到目标一次建连约 1.1s，两次合计约 2.2s；
//     SDK（`JS_UI-szsi` 的 `setTimeout(...,3E3)`）建连看门狗是 3s，余量不足 1s。

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	conf "github.com/TestSecScanClient/confType"
)

// startWSConnectProxy 起一个标准 HTTP CONNECT 隧道代理（本地）。
// 返回值里的计数用于断言 WebSocket 没有重复建上游连接（复用 CONNECT 阶段那条 TLS 连接）。
func startWSConnectProxy(t *testing.T) (string, *int32) {
	t.Helper()
	var connects int32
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
				var head strings.Builder
				for {
					line, err := br.ReadString('\n')
					if err != nil {
						return
					}
					head.WriteString(line)
					if line == "\r\n" || line == "\n" {
						break
					}
				}
				if !strings.HasPrefix(head.String(), "CONNECT ") {
					return
				}
				atomic.AddInt32(&connects, 1)
				target := strings.Fields(strings.SplitN(head.String(), "\r\n", 2)[0])[1]
				backend, err := net.DialTimeout("tcp", target, 5*time.Second)
				if err != nil {
					_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
					return
				}
				defer backend.Close()
				if _, err := c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
					return
				}
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(backend, br); done <- struct{}{} }()
				go func() { _, _ = io.Copy(c, backend); done <- struct{}{} }()
				<-done
			}(conn)
		}
	}()
	return ln.Addr().String(), &connects
}

// startWSStreamUpgradeServer 起一个 WSS 回显服务；subprotocols 为空表示不协商子协议。
func startWSStreamUpgradeServer(t *testing.T, subprotocols []string) string {
	t.Helper()
	up := websocket.Upgrader{
		CheckOrigin:  func(*http.Request) bool { return true },
		Subprotocols: subprotocols,
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

// dialWSViaGateway 按 App 的方式经网关 CONNECT + TLS，返回已加密的连接。
func dialWSViaGateway(t *testing.T, gwPort int, hostPort, serverName string) *tls.Conn {
	t.Helper()
	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 5*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	_ = raw.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := raw.Write([]byte("CONNECT " + hostPort + " HTTP/1.1\r\nHost: " + hostPort + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(raw)
	resp, err := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
	if err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("CONNECT 状态 = %d，期望 200", resp.StatusCode)
	}
	conn := tls.Client(&bufConn{Conn: raw, r: br}, &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         serverName,
		// 与安卓 App 一致：不提供 ALPN
	})
	if err := conn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	return conn
}

// TestMitmWebSocketSubprotocol 客户端请求子协议 binary，MITM 必须原样带上游并回显到 101。
func TestMitmWebSocketSubprotocol(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr := startWSStreamUpgradeServer(t, []string{"binary"})
	downAddr, downConns := startWSConnectProxy(t)

	gwPort := freeTCPPort(t)
	const taskIde = "t-wsproto01"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:                 taskIde,
		CaptureDownProxyAddress: "http://" + downAddr,
	}, gwPort)

	conn := dialWSViaGateway(t, gwPort, targetAddr, "localhost")
	defer conn.Close()

	u, _ := url.Parse("ws://" + targetAddr + "/quote")
	ws, resp, err := websocket.NewClient(conn, u, http.Header{
		"Sec-WebSocket-Protocol": []string{"binary"},
	}, 1024, 1024)
	if err != nil {
		t.Fatalf("WebSocket 握手失败: %v", err)
	}
	defer ws.Close()

	got := ""
	if resp != nil {
		got = resp.Header.Get("Sec-WebSocket-Protocol")
	}
	if ws.Subprotocol() != "binary" && got != "binary" {
		t.Fatalf("客户端请求子协议 binary，但 MITM 的 101 响应未回显（subprotocol=%q header=%q）", ws.Subprotocol(), got)
	}

	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := ws.WriteMessage(websocket.TextMessage, []byte("hi")); err != nil {
		t.Fatalf("写消息失败: %v", err)
	}
	if _, msg, err := ws.ReadMessage(); err != nil || string(msg) != "echo:hi" {
		t.Fatalf("消息回显失败: msg=%q err=%v", msg, err)
	}

	// 下游代理只应看到 CONNECT 阶段那一次建连（WebSocket 复用该上游 TLS 连接）。
	if n := atomic.LoadInt32(downConns); n != 1 {
		t.Fatalf("下游代理 CONNECT 次数 = %d，期望 1（CONNECT 已建好的上游 TLS 连接应被 WebSocket 复用）", n)
	}
}

// TestMitmWebSocketCaptured 无子协议场景：握手/消息都要进入被动流量表（GUI WebSocket 页数据源）。
func TestMitmWebSocketCaptured(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr := startWSStreamUpgradeServer(t, nil)
	downAddr, _ := startWSConnectProxy(t)

	gwPort := freeTCPPort(t)
	const taskIde = "t-wscap001"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:                 taskIde,
		CaptureDownProxyAddress: "http://" + downAddr,
	}, gwPort)

	conn := dialWSViaGateway(t, gwPort, targetAddr, "localhost")
	defer conn.Close()

	u, _ := url.Parse("ws://" + targetAddr + "/quote")
	ws, _, err := websocket.NewClient(conn, u, http.Header{}, 1024, 1024)
	if err != nil {
		t.Fatalf("WebSocket 握手失败: %v", err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := ws.WriteMessage(websocket.TextMessage, []byte("hi")); err != nil {
		t.Fatalf("写消息失败: %v", err)
	}
	if _, msg, err := ws.ReadMessage(); err != nil || string(msg) != "echo:hi" {
		t.Fatalf("消息回显失败: msg=%q err=%v", msg, err)
	}
	_ = ws.Close()

	deadline := time.Now().Add(3 * time.Second)
	for {
		conf.L.Lock()
		caps := append([]*conf.WebSocketTraffic(nil), conf.GConf.PassiveTraffic[taskIde].AllWebsocketCap...)
		conf.L.Unlock()
		var hasStart, hasSend, hasRecv bool
		for _, c := range caps {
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
			// 2026-12-27：WSS 握手以 101 进 HTTP 列表，Domain 记 https://（与 Burp 一致），
			// 不能是 wss://（扫描基址会拼成 http://wss://host）。
			conf.L.Lock()
			httpFlows := append([]*conf.HttpCapturedFlow(nil), conf.GConf.PassiveTraffic[taskIde].AllHttpCap...)
			conf.L.Unlock()
			if len(httpFlows) != 1 {
				t.Fatalf("HTTP 列表握手条数 = %d，期望 1", len(httpFlows))
			}
			if hf := httpFlows[0]; hf.Domain != "https://"+targetAddr || hf.StatusCode != 101 ||
				!strings.Contains(hf.ResponseHeadersRaw, "Sec-Websocket-Accept") {
				t.Fatalf("WSS 握手的 HTTP 记录不符: Domain=%q StatusCode=%d headers=%q", hf.Domain, hf.StatusCode, hf.ResponseHeadersRaw)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("被动流量表缺少 WebSocket 记录: start=%v send=%v recv=%v 条数=%d", hasStart, hasSend, hasRecv, len(caps))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// wsCapturedFlows 取任务当前的 WebSocket 被动流量快照（调用方不要在持锁时断言）。
func wsCapturedFlows(taskIde string) []*conf.WebSocketTraffic {
	conf.L.Lock()
	defer conf.L.Unlock()
	return append([]*conf.WebSocketTraffic(nil), conf.GConf.PassiveTraffic[taskIde].AllWebsocketCap...)
}

// TestMitmWebSocketActiveClose GUI 右键「主动断开」的后端闭环：
// 按 Flow.Id 关闭在用连接 → 客户端收到关闭 → 被动流量表出现 StatusType=3。
func TestMitmWebSocketActiveClose(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	targetAddr := startWSStreamUpgradeServer(t, nil)
	downAddr, _ := startWSConnectProxy(t)
	gwPort := freeTCPPort(t)
	const taskIde = "t-wsclose01"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{
		TaskIde:                 taskIde,
		CaptureDownProxyAddress: "http://" + downAddr,
	}, gwPort)

	conn := dialWSViaGateway(t, gwPort, targetAddr, "localhost")
	defer conn.Close()

	u, _ := url.Parse("ws://" + targetAddr + "/quote")
	ws, _, err := websocket.NewClient(conn, u, http.Header{}, 1024, 1024)
	if err != nil {
		t.Fatalf("WebSocket 握手失败: %v", err)
	}
	defer ws.Close()

	// 等 WebSocketStart 入表，拿 Flow.Id（与 GUI 收到行的 Id 同源）
	var flowID string
	deadline := time.Now().Add(3 * time.Second)
	for flowID == "" {
		for _, c := range wsCapturedFlows(taskIde) {
			if c.StatusType == 0 && c.Id != "" {
				flowID = c.Id
				break
			}
		}
		if flowID == "" && time.Now().After(deadline) {
			t.Fatal("未等到 WebSocketStart 记录（拿不到 Flow.Id）")
		}
		if flowID == "" {
			time.Sleep(50 * time.Millisecond)
		}
	}

	// 走节点指令入口（GUI → 控制器 → relayData/wsCloseConnection），同时校验回执。
	origSend := conf.Call.SendTcpData
	var replies []struct {
		c1, c2, c3, c4 string
		data           []byte
	}
	conf.Call.SendTcpData = func(_ net.Conn, c1, c2, c3, c4 string, data []byte) error {
		replies = append(replies, struct {
			c1, c2, c3, c4 string
			data           []byte
		}{c1, c2, c3, c4, data})
		return nil
	}
	defer func() { conf.Call.SendTcpData = origSend }()

	rawReq, _ := json.Marshal(WsCloseRequest{TaskIde: taskIde, FlowId: flowID})
	HandleWsCloseConnection(nil, conf.TcpDataType{
		Command4Str:        "GUI-test",
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "wsCloseConnection", Data: rawReq},
	})

	if len(replies) != 1 {
		t.Fatalf("主动断开应回执 1 条，实际 %d 条", len(replies))
	}
	rp := replies[0]
	if rp.c1 != "relayData" || rp.c2 != "wsCloseConnectionResult" || rp.c3 != "GUI-test" {
		t.Fatalf("回执路由错误: %s/%s/%s", rp.c1, rp.c2, rp.c3)
	}
	var envelope struct {
		CommandA string
		Data     WsCloseResult
	}
	if err := json.Unmarshal(rp.data, &envelope); err != nil {
		t.Fatalf("回执不是合法 JSON: %v (%s)", err, rp.data)
	}
	if envelope.CommandA != "wsCloseConnectionResult" || !envelope.Data.OK || envelope.Data.FlowId != flowID {
		t.Fatalf("回执内容错误: %+v", envelope)
	}

	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := ws.ReadMessage(); err == nil {
		t.Fatal("主动断开后客户端仍能读到消息（连接未被关闭）")
	}

	deadline = time.Now().Add(3 * time.Second)
	for {
		var closed bool
		for _, c := range wsCapturedFlows(taskIde) {
			if c.StatusType == 3 {
				closed = true
				break
			}
		}
		if closed {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("主动断开后被动流量表未出现关闭记录（StatusType=3）")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
