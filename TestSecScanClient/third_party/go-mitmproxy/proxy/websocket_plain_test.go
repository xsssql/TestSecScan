package proxy

// 明文 HTTP 代理入口上的 WebSocket 升级回归（2026-12-27，见 websocket.go handlePlain）。
//
// 旧实现把明文 Upgrade 请求交给普通 attack()：Go Transport 收到 101 后把连接当响应体
// 返回，读 body 永远不结束 ⇒ 客户端拿不到 101、握手进不了抓包、消息帧也不转发。

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// wsRecAddon 把业务侧收到的握手/消息/关闭事件按顺序记下来。
type wsRecAddon struct {
	BaseAddon
	mu     sync.Mutex
	events []string
}

func (a *wsRecAddon) ev(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, s)
}

func (a *wsRecAddon) snapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.events...)
}

func (a *wsRecAddon) Request(f *Flow)                 { a.ev("request " + f.Request.URL.String()) }
func (a *wsRecAddon) Response(f *Flow)                { a.ev("response " + itoa(f.Response.StatusCode)) }
func (a *wsRecAddon) RequestError(f *Flow, err error) { a.ev("requesterror") }
func (a *wsRecAddon) WebSocketStart(f *Flow)          { a.ev("wsstart " + itoa(f.Response.StatusCode)) }
func (a *wsRecAddon) WebSocketMessage(f *Flow) {
	last := f.WebSocket.Messages[len(f.WebSocket.Messages)-1]
	dir := "recv"
	if last.FromClient {
		dir = "sent"
	}
	a.ev("wsmessage " + dir + " " + string(last.Content))
}
func (a *wsRecAddon) WebSocketEnd(*Flow) { a.ev("wsend") }

func itoa(i int) string {
	if i == 101 {
		return "101"
	}
	if i == 0 {
		return "0"
	}
	return "?"
}

// startPlainEchoWSServer 起明文 ws:// 回显服务，返回地址与"服务端看到的握手头"。
func startPlainEchoWSServer(t *testing.T) (addr string, gotHeader *http.Header) {
	t.Helper()
	got := &http.Header{}
	up := websocket.Upgrader{
		CheckOrigin:  func(*http.Request) bool { return true },
		Subprotocols: []string{"ncloud"}, // 与客户端请求一致，101 里回显子协议
	}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*got = r.Header.Clone()
		mu.Unlock()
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
	return strings.TrimPrefix(srv.URL, "http://"), got
}

func startBareProxy(t *testing.T, addons ...Addon) (*Proxy, string) {
	t.Helper()
	p, err := NewProxy(&Options{Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addons {
		p.AddAddon(a)
	}
	addrCh := make(chan string, 1)
	p.Opts.OnListening = func(addr string) { addrCh <- addr }
	go func() { _ = p.Start() }()
	t.Cleanup(func() { _ = p.Close() })
	select {
	case a := <-addrCh:
		return p, a
	case <-time.After(5 * time.Second):
		t.Fatal("代理没有起来")
		return nil, ""
	}
}

// wsMaskedFrame 组一个带掩码的客户端帧（RFC 6455 §5.3）；fin 控制是否为消息末帧。
func wsMaskedFrame(fin bool, opcode byte, payload []byte) []byte {
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	b := []byte{opcode, byte(0x80)}
	if fin {
		b[0] |= 0x80
	}
	switch n := len(payload); {
	case n < 126:
		b[1] |= byte(n)
	case n <= 0xffff:
		b[1] |= 126
		b = append(b, byte(n>>8), byte(n))
	default:
		b[1] |= 127
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		b = append(b, ext[:]...)
	}
	b = append(b, mask...)
	for i := range payload {
		b = append(b, payload[i]^mask[i%4])
	}
	return b
}

// readServerTextFrame 读一个服务端文本帧（回显服务不分片、不掩码）。
func readServerTextFrame(t *testing.T, r *bufio.Reader) []byte {
	t.Helper()
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		t.Fatalf("读帧头失败: %v", err)
	}
	if head[0]&0x0f != websocket.TextMessage {
		t.Fatalf("帧类型 = %d，期望文本帧", head[0]&0x0f)
	}
	var n int
	switch head[1] & 0x7f {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(r, ext); err != nil {
			t.Fatal(err)
		}
		n = int(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(r, ext); err != nil {
			t.Fatal(err)
		}
		n = int(binary.BigEndian.Uint64(ext))
	default:
		n = int(head[1] & 0x7f)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatalf("读帧体失败: %v", err)
	}
	return body
}

// plainWSHandshake 经代理对 target 发起握手，返回已升级的连接与读缓冲。
func plainWSHandshake(t *testing.T, proxyAddr, target, connectionHdr string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := "GET http://" + target + "/quote HTTP/1.1\r\n" +
		"Host: " + target + "\r\n" +
		"Connection: " + connectionHdr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Origin: null\r\n" +
		"Cookie: sid=abc123\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Protocol: ncloud\r\n" +
		"\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatalf("读握手响应失败: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("握手状态 = %d，期望 101", resp.StatusCode)
	}
	if got := resp.Header.Get("Sec-Websocket-Protocol"); got != "ncloud" {
		t.Fatalf("101 没有带回上游协商的子协议: %q", got)
	}
	return conn, br
}

// TestPlainWebSocketUpgrade 明文 Upgrade 请求经代理：101 回到客户端、消息双向到达、
// 握手头原样透传，业务侧按 request → response(101) → wsstart → 消息 → wsend 的顺序收到事件。
func TestPlainWebSocketUpgrade(t *testing.T) {
	target, gotHeader := startPlainEchoWSServer(t)
	rec := &wsRecAddon{}
	_, proxyAddr := startBareProxy(t, rec)

	conn, br := plainWSHandshake(t, proxyAddr, target, "keep-alive, Upgrade")

	if _, err := conn.Write(wsMaskedFrame(true, websocket.TextMessage, []byte("hi"))); err != nil {
		t.Fatal(err)
	}
	if got := readServerTextFrame(t, br); string(got) != "echo:hi" {
		t.Fatalf("回显 = %q，期望 echo:hi", got)
	}
	// 客户端主动 Close：两端各自完成关闭握手，转发随之结束
	_, _ = conn.Write(wsMaskedFrame(true, websocket.CloseMessage, nil))
	deadline := time.Now().Add(3 * time.Second)
	for {
		if ev := rec.snapshot(); len(ev) >= 6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("业务侧事件不完整: %v", rec.snapshot())
		}
		time.Sleep(20 * time.Millisecond)
	}
	want := []string{
		"request http://" + target + "/quote",
		"response 101",
		"wsstart 101",
		"wsmessage sent hi",
		"wsmessage recv echo:hi",
		"wsend",
	}
	got := rec.snapshot()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("事件序列 = %v，期望 %v", got, want)
	}

	if (*gotHeader).Get("Origin") != "null" || (*gotHeader).Get("Cookie") != "sid=abc123" ||
		(*gotHeader).Get("Sec-Websocket-Protocol") != "ncloud" {
		t.Fatalf("握手头没有原样透传到上游: %v", *gotHeader)
	}
}

// TestPlainWebSocketFrames 大帧（16 位扩展长度）、分片消息、穿插 ping：
// 帧字节原样转发；分片拼成一条消息，控制帧不进消息列表。
func TestPlainWebSocketFrames(t *testing.T) {
	target, _ := startPlainEchoWSServer(t)
	rec := &wsRecAddon{}
	_, proxyAddr := startBareProxy(t, rec)
	conn, br := plainWSHandshake(t, proxyAddr, target, "Upgrade")

	// 1) 70000 字节的大帧（16 位扩展长度装不下 → 64 位长度）
	big := []byte(strings.Repeat("x", 70000))
	if _, err := conn.Write(wsMaskedFrame(true, websocket.TextMessage, big)); err != nil {
		t.Fatal(err)
	}
	if got := readServerTextFrame(t, br); len(got) != 70005 {
		t.Fatalf("大帧回显长度 = %d，期望 70005", len(got))
	}

	// 2) 分片消息：hello(FIN=0) + ping + world(FIN=0, 续帧) + !(FIN=1)
	for _, f := range [][]byte{
		wsMaskedFrame(false, websocket.TextMessage, []byte("hello")),
		wsMaskedFrame(true, websocket.PingMessage, []byte("p")),
		wsMaskedFrame(false, wsOpcodeContinuation, []byte(" world")),
		wsMaskedFrame(true, wsOpcodeContinuation, []byte("!")),
	} {
		if _, err := conn.Write(f); err != nil {
			t.Fatal(err)
		}
	}
	// gorilla 在分片消息凑齐之前就先应答了 ping：先收到 pong，再收到整条消息的回显
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil || head[0]&0x0f != websocket.PongMessage {
		t.Fatalf("没有读到服务端对 ping 的 pong: %v %x", err, head)
	}
	if n := int(head[1] & 0x7f); n > 0 {
		pong := make([]byte, n)
		if _, err := io.ReadFull(br, pong); err != nil || string(pong) != "p" {
			t.Fatalf("pong 载荷 = %q (%v)，期望 p（应原样转发）", pong, err)
		}
	}
	if got := readServerTextFrame(t, br); string(got) != "echo:hello world!" {
		t.Fatalf("分片消息回显 = %q，期望 echo:hello world!", got)
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		if ev := rec.snapshot(); len(ev) >= 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("业务侧事件不完整: %v", rec.snapshot())
		}
		time.Sleep(20 * time.Millisecond)
	}
	// 消息按"方向 + 长度"比较（70000 字节的正文不进失败日志）
	var msgs []string
	for _, e := range rec.snapshot() {
		if strings.HasPrefix(e, "wsmessage") {
			msgs = append(msgs, fmt.Sprintf("%s(%d)", strings.Fields(e)[0]+" "+strings.Fields(e)[1], len(e)-len("wsmessage sent ")))
		}
	}
	want := []string{"wsmessage sent(70000)", "wsmessage recv(70005)", "wsmessage sent(12)", "wsmessage recv(17)"}
	if strings.Join(msgs, "|") != strings.Join(want, "|") {
		t.Fatalf("消息捕获 = %v，期望 %v（分片应拼成一条、ping 不进列表）", msgs, want)
	}
}

// TestPlainWebSocketRejectedUpgrade 上游拒绝升级：响应原样回给客户端，业务侧按普通 HTTP 收尾。
func TestPlainWebSocketRejectedUpgrade(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Reject", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("no upgrade"))
	}))
	t.Cleanup(target.Close)
	targetAddr := strings.TrimPrefix(target.URL, "http://")
	rec := &wsRecAddon{}
	_, proxyAddr := startBareProxy(t, rec)

	conn, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	req := "GET http://" + targetAddr + "/quote HTTP/1.1\r\nHost: " + targetAddr + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: " + key + "\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil || resp.StatusCode != http.StatusForbidden || resp.Header.Get("X-Reject") != "1" {
		t.Fatalf("拒绝升级的响应应原样返回: %v / %+v", err, resp)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "no upgrade" {
		t.Fatalf("响应体 = %q", body)
	}
	ev := rec.snapshot()
	if len(ev) != 2 || ev[0] != "request http://"+targetAddr+"/quote" || ev[1] != "response ?" {
		t.Fatalf("业务侧事件 = %v，期望 request + response", ev)
	}
}
