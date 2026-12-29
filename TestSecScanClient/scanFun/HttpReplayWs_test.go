package scanFun

// 数据包重放 WebSocket 升级握手回归（2026-12-27，见 HttpReplayWs.go）。

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// startReplayWsTarget 起一个目标：/quote 路径回 101（合法的 Sec-WebSocket-Accept），
// 其它路径回 403；记录收到的原始请求字节。
func startReplayWsTarget(t *testing.T) (addr string, received *[][]byte) {
	t.Helper()
	var mu sync.Mutex
	var got [][]byte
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
				br := bufio.NewReader(c)
				head := ""
				for {
					line, err := br.ReadString('\n')
					if err != nil {
						return
					}
					head += line
					if line == "\r\n" {
						break
					}
				}
				mu.Lock()
				got = append(got, []byte(head))
				mu.Unlock()
				if strings.HasPrefix(head, "GET /quote") && strings.Contains(head, "Upgrade: websocket") {
					key := ""
					for _, l := range strings.Split(head, "\r\n") {
						if strings.HasPrefix(strings.ToLower(l), "sec-websocket-key:") {
							key = strings.TrimSpace(l[len("Sec-WebSocket-Key:"):])
						}
					}
					h := sha1.New()
					h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
					accept := base64.StdEncoding.EncodeToString(h.Sum(nil))
					_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\nSec-WebSocket-Protocol: ncloud\r\n\r\n"))
				} else {
					_, _ = c.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 2\r\n\r\nno"))
				}
				// 保持连接一小会儿：握手路径上服务端不会关闭，旧实现会一直读"响应体"
				time.Sleep(2 * time.Second)
			}(c)
		}
	}()
	return ln.Addr().String(), &got
}

type replayWsReply struct {
	command string
	data    conf.HttpReplayData
}

func runReplayWs(t *testing.T, replayHttp conf.HttpReplayData) (replayWsReply, time.Duration) {
	t.Helper()
	orig := conf.Call.SendTcpDataJson
	var replies []replayWsReply
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, jc string, data any) error {
		replies = append(replies, replayWsReply{command: c2, data: data.(conf.HttpReplayData)})
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })

	raw, _ := json.Marshal(replayHttp)
	tcpData := conf.TcpDataType{Command3Str: "node-test", Command4Str: "gui-test"}
	tcpData.JsonCommandAndData.Data = raw
	start := time.Now()
	httpReplay(nil, tcpData)
	elapsed := time.Since(start)
	if len(replies) != 1 {
		t.Fatalf("应回执 1 条，实际 %d", len(replies))
	}
	return replies[0], elapsed
}

// TestHttpReplayWebSocketHandshake101 origin-form 握手：目标收到原样请求，101 响应头立即回传，
// 带 IsWebSocket=true 与 ws:// 地址（不等连接关闭）。
func TestHttpReplayWebSocketHandshake101(t *testing.T) {
	addr, received := startReplayWsTarget(t)
	host, port, _ := net.SplitHostPort(addr)
	raw := "GET /quote HTTP/1.1\r\nHost: " + addr + "\r\nConnection: keep-alive, Upgrade\r\nUpgrade: websocket\r\n" +
		"Origin: null\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: MDEyMzQ1Njc4OWFiY2RlZg==\r\nSec-WebSocket-Protocol: ncloud\r\n\r\n"

	reply, elapsed := runReplayWs(t, conf.HttpReplayData{
		IdeTraffic: "t-wsreplay1", IsHttps: false, TargetHost: addr, RequestBytes: []byte(raw),
	})
	if reply.command != "httpReplay-suss" || reply.data.Status != "success" {
		t.Fatalf("回执 = %s / %s: %+v", reply.command, reply.data.Status, reply.data)
	}
	if elapsed > time.Second {
		t.Fatalf("握手用了 %v：101 之后不应再等连接关闭", elapsed)
	}
	if !reply.data.IsWebSocket || reply.data.WsUrl != "ws://"+host+":"+port+"/quote" {
		t.Fatalf("IsWebSocket=%v WsUrl=%q", reply.data.IsWebSocket, reply.data.WsUrl)
	}
	if reply.data.StatusLine != "HTTP/1.1 101 Switching Protocols" ||
		!strings.Contains(strings.ToLower(reply.data.ResponseRawHeaders), "sec-websocket-accept:") ||
		!strings.Contains(reply.data.ResponseRawHeaders, "Sec-WebSocket-Protocol: ncloud") {
		t.Fatalf("101 响应头不符: %q / %q", reply.data.StatusLine, reply.data.ResponseRawHeaders)
	}
	h := sha1.New()
	h.Write([]byte("MDEyMzQ1Njc4OWFiY2RlZg==258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	wantResp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(h.Sum(nil)) + "\r\nSec-WebSocket-Protocol: ncloud\r\n\r\n"
	if string(reply.data.RawResponse) != wantResp {
		t.Fatalf("原始响应不符: got=%q want=%q", reply.data.RawResponse, wantResp)
	}
	if len(*received) == 0 || string((*received)[0]) != raw {
		t.Fatalf("目标收到的握手与发送的不一致: %q", *received)
	}
}

// TestHttpReplayWebSocketAbsoluteFormWsScheme absolute-form + ws:// 请求行：剔除 scheme://host，
// IsHttps 由 ws/wss 推断，WsUrl 默认端口省略。
func TestHttpReplayWebSocketAbsoluteFormWsScheme(t *testing.T) {
	addr, received := startReplayWsTarget(t)
	raw := "GET ws://" + addr + "/quote?x=1 HTTP/1.1\r\nHost: " + addr + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: MDEyMzQ1Njc4OWFiY2RlZg==\r\n\r\n"
	reply, _ := runReplayWs(t, conf.HttpReplayData{IdeTraffic: "t-wsreplay2", RequestBytes: []byte(raw)})
	if !reply.data.IsWebSocket || reply.data.WsUrl != "ws://"+addr+"/quote?x=1" {
		t.Fatalf("IsWebSocket=%v WsUrl=%q", reply.data.IsWebSocket, reply.data.WsUrl)
	}
	if len(*received) == 0 || !strings.HasPrefix(string((*received)[0]), "GET /quote?x=1 HTTP/1.1\r\nHost: "+addr+"\r\n") {
		t.Fatalf("absolute-form 应剔除 scheme://host 后发出: %q", *received)
	}
}

// TestHttpReplayWebSocketRejected 服务端拒绝升级（非 101）：按普通响应回传，IsWebSocket=false。
func TestHttpReplayWebSocketRejected(t *testing.T) {
	addr, _ := startReplayWsTarget(t)
	raw := "GET /nope HTTP/1.1\r\nHost: " + addr + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: MDEyMzQ1Njc4OWFiY2RlZg==\r\n\r\n"
	reply, _ := runReplayWs(t, conf.HttpReplayData{IdeTraffic: "t-wsreplay3", RequestBytes: []byte(raw)})
	if reply.command != "httpReplay-suss" || reply.data.IsWebSocket || reply.data.WsUrl != "" {
		t.Fatalf("拒绝升级不应标记 WebSocket: %+v", reply.data)
	}
	if reply.data.StatusLine != "HTTP/1.1 403 Forbidden" || string(reply.data.RawResponse) != "HTTP/1.1 403 Forbidden\r\nContent-Length: 2\r\n\r\nno" {
		t.Fatalf("403 原样不符: %q", reply.data.RawResponse)
	}
}

// TestHttpReplayWebSocketDialFailed 拨号失败走 httpReplay-err，不挂起。
func TestHttpReplayWebSocketDialFailed(t *testing.T) {
	dead := freeTCPPort(t)
	raw := "GET /quote HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: AA==\r\n\r\n"
	done := make(chan replayWsReply, 1)
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, jc string, data any) error {
		done <- replayWsReply{command: c2}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })
	j, _ := json.Marshal(conf.HttpReplayData{IdeTraffic: "t-wsreplay4", TargetHost: "127.0.0.1:" + strconv.Itoa(dead), RequestBytes: []byte(raw)})
	tcpData := conf.TcpDataType{Command3Str: "node", Command4Str: "gui"}
	tcpData.JsonCommandAndData.Data = j
	httpReplay(nil, tcpData)
	select {
	case r := <-done:
		if r.command != "httpReplay-err" {
			t.Fatalf("应回 httpReplay-err，实际 %s", r.command)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("拨号失败没有回执")
	}
}

func TestIsWebSocketUpgradeRequest(t *testing.T) {
	if !isWebSocketUpgradeRequest("Host: a\r\nConnection: keep-alive, Upgrade\r\nUpgrade: WebSocket\r\n") {
		t.Fatal("token 列表写法应识别为升级握手")
	}
	if isWebSocketUpgradeRequest("Host: a\r\nConnection: keep-alive\r\nUpgrade: h2c\r\n") {
		t.Fatal("h2c 不是 WebSocket")
	}
}
