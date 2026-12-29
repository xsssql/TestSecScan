package scanFun

import (
	"bytes"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestParseNextReplayHTTPResponseFraming(t *testing.T) {
	payload := "HTTP/1.1 100 Continue\r\n\r\n" +
		"HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\nabc" +
		"HTTP/1.1 201 Created\r\nTransfer-Encoding: chunked\r\n\r\n4;ext=1\r\nwxyz\r\n0\r\n\r\nTAIL"

	client, server := net.Pipe()
	defer client.Close()
	go func() {
		_, _ = io.WriteString(server, payload)
		_ = server.Close()
	}()

	stream := &replayRespStream{conn: client}
	raw1, sl1, st1, code1, err := parseNextReplayHTTPResponse(stream, "GET", 2*time.Second)
	if err != nil {
		t.Fatalf("第一个响应解析失败: %v", err)
	}
	want1 := "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\nabc"
	if string(raw1) != want1 {
		t.Fatalf("第一个响应字节不符\n got: %q\nwant: %q", string(raw1), want1)
	}
	if code1 != 200 || sl1 != "HTTP/1.1 200 OK" || st1 != "200 OK" {
		t.Fatalf("第一个响应状态不符: code=%d line=%q text=%q", code1, sl1, st1)
	}

	raw2, sl2, st2, code2, err := parseNextReplayHTTPResponse(stream, "GET", 2*time.Second)
	if err != nil {
		t.Fatalf("第二个响应解析失败: %v", err)
	}
	want2 := "HTTP/1.1 201 Created\r\nTransfer-Encoding: chunked\r\n\r\n4;ext=1\r\nwxyz\r\n0\r\n\r\n"
	if string(raw2) != want2 {
		t.Fatalf("第二个响应字节不符\n got: %q\nwant: %q", string(raw2), want2)
	}
	if code2 != 201 || sl2 != "HTTP/1.1 201 Created" || st2 != "201 Created" {
		t.Fatalf("第二个响应状态不符: code=%d line=%q text=%q", code2, sl2, st2)
	}
	if string(stream.buf) != "TAIL" {
		t.Fatalf("额外滞留字节应保留在缓冲区，got %q", string(stream.buf))
	}
}

func TestReplayReuseExchangeRawPreservedAndMapped(t *testing.T) {
	raw1 := []byte("POST /a HTTP/1.1\r\nHost: victim\r\nContent-Length: 4\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nGET /smuggled HTTP/1.1\r\nHost: victim\r\n\r\n")
	raw2 := []byte("GET /b HTTP/1.1\r\nHost: victim\r\nX-Test: 1\r\n\r\n")
	resp1 := []byte("HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nAAAAA")
	resp2 := []byte("HTTP/1.1 202 Accepted\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nBBB\r\n0\r\n\r\n")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var acceptCount int
	var mu sync.Mutex
	var received []byte
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		mu.Lock()
		acceptCount++
		mu.Unlock()
		defer conn.Close()
		expected := len(raw1) + len(raw2)
		buf := make([]byte, expected)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, rerr := io.ReadFull(conn, buf); rerr != nil {
			return
		}
		mu.Lock()
		received = append([]byte{}, buf...)
		mu.Unlock()
		_, _ = conn.Write(resp1)
		_, _ = conn.Write(resp2)
		// 保持一小会儿再关闭，模拟 keep-alive 服务端
		time.Sleep(50 * time.Millisecond)
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	items := []conf.HttpReplayReuseItem{
		{IdeTraffic: "p1", RequestBytes: raw1},
		{IdeTraffic: "p2", RequestBytes: raw2},
	}
	results := make([]replayReuseResult, len(items))
	got := make([]bool, len(items))
	sent := replayReuseExchange(conn, items, []string{"POST", "GET"}, 2*time.Second, 50*time.Millisecond,
		func(i int, r replayReuseResult) {
			results[i] = r
			got[i] = true
		})
	if sent != 2 {
		t.Fatalf("成功响应数应为 2，got %d", sent)
	}
	for i := range items {
		if !got[i] {
			t.Fatalf("数据包 %d 未回调", i)
		}
		if results[i].Err != nil {
			t.Fatalf("数据包 %d 错误: %v", i, results[i].Err)
		}
	}
	if string(results[0].Raw) != string(resp1) {
		t.Fatalf("包1响应不符: got %q", string(results[0].Raw))
	}
	if string(results[1].Raw) != string(resp2) {
		t.Fatalf("包2响应不符: got %q", string(results[1].Raw))
	}
	if results[0].StatusText != "200 OK" || results[1].StatusText != "202 Accepted" {
		t.Fatalf("状态文本不符: %q / %q", results[0].StatusText, results[1].StatusText)
	}

	<-done
	mu.Lock()
	defer mu.Unlock()
	if acceptCount != 1 {
		t.Fatalf("多个数据包必须复用同一个 TCP 连接，accept=%d", acceptCount)
	}
	if !bytes.Equal(received, append(append([]byte{}, raw1...), raw2...)) {
		t.Fatalf("服务端收到的原始字节必须与标记顺序完全一致（不允许改写）\n got: %q\nwant: %q",
			string(received), string(append(append([]byte{}, raw1...), raw2...)))
	}
}

func TestDialReplayReuseConnViaHTTPProxy(t *testing.T) {
	rawReq := []byte("GET /via-proxy HTTP/1.1\r\nHost: target.example\r\n\r\n")
	resp := []byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nOK")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var mu sync.Mutex
	var connectLine string
	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		conn, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		// 读 CONNECT 请求头
		var headBuf []byte
		tmp := make([]byte, 1)
		for {
			if _, rerr := conn.Read(tmp); rerr != nil {
				return
			}
			headBuf = append(headBuf, tmp[0])
			if bytes.HasSuffix(headBuf, []byte("\r\n\r\n")) {
				break
			}
		}
		mu.Lock()
		connectLine = strings.SplitN(string(headBuf), "\r\n", 2)[0]
		mu.Unlock()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		// 隧道内读取原始请求并回响应
		buf := make([]byte, len(rawReq))
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, rerr := io.ReadFull(conn, buf); rerr != nil {
			return
		}
		_, _ = conn.Write(resp)
		time.Sleep(30 * time.Millisecond)
	}()

	conn, err := dialReplayReuseConn("http://"+ln.Addr().String(), "target.example", 8080, false, 2*time.Second)
	if err != nil {
		t.Fatalf("经 HTTP 代理建连失败: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write(rawReq); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	got := make([]byte, len(resp))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("读响应失败: %v", err)
	}
	if string(got) != string(resp) {
		t.Fatalf("响应不符: %q", string(got))
	}
	<-proxyDone
	mu.Lock()
	defer mu.Unlock()
	if connectLine != "CONNECT target.example:8080 HTTP/1.1" {
		t.Fatalf("代理应收到 CONNECT target.example:8080，got %q", connectLine)
	}
}

// 请求走私场景：2 个请求 → 同连接上出现 3 个响应。前两个按序回填给两个包，
// 第 3 个作为“附加响应”单独挂在最后一个包上，不得混进包 2 的响应。
func TestReplayReuseExchangeCollectsExtraResponses(t *testing.T) {
	raw1 := []byte("POST /a HTTP/1.1\r\nHost: v\r\nContent-Length: 6\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nGET /s HTTP/1.1\r\nHost: v\r\nX: 1\r\n\r\n")
	raw2 := []byte("GET /b HTTP/1.1\r\nHost: v\r\n\r\n")
	resp1 := []byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nA1")
	resp2 := []byte("HTTP/1.1 404 Not Found\r\nContent-Length: 2\r\n\r\nA2")
	resp3 := []byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 2\r\n\r\nA3")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, len(raw1)+len(raw2))
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, rerr := io.ReadFull(conn, buf); rerr != nil {
			return
		}
		_, _ = conn.Write(resp1)
		_, _ = conn.Write(resp2)
		time.Sleep(150 * time.Millisecond) // 第 3 个响应稍后才到
		_, _ = conn.Write(resp3)
		time.Sleep(300 * time.Millisecond)
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	items := []conf.HttpReplayReuseItem{
		{IdeTraffic: "p1", RequestBytes: raw1},
		{IdeTraffic: "p2", RequestBytes: raw2},
	}
	results := make([]replayReuseResult, len(items))
	sent := replayReuseExchange(conn, items, []string{"POST", "GET"}, 2*time.Second, 50*time.Millisecond,
		func(i int, r replayReuseResult) { results[i] = r })
	if sent != 2 {
		t.Fatalf("成功响应数应为 2，got %d", sent)
	}
	if string(results[1].Raw) != string(resp2) {
		t.Fatalf("包2响应必须是第 2 个响应，不得混入附加响应: %q", string(results[1].Raw))
	}
	if len(results[0].Extra) != 0 {
		t.Fatalf("附加响应只应挂在最后一个包上")
	}
	if len(results[1].Extra) != 1 {
		t.Fatalf("应收集到 1 个附加响应，got %d", len(results[1].Extra))
	}
	ex := results[1].Extra[0]
	if ex.Index != 1 || ex.StatusLine != "HTTP/1.1 403 Forbidden" || string(ex.Raw) != string(resp3) {
		t.Fatalf("附加响应内容不符: %+v %q", ex.Index, string(ex.Raw))
	}
}

func TestParseReplayReuseTargetHostCaseInsensitive(t *testing.T) {
	// 2026-12-28：Host 大小写不敏感（对齐 GUI hostKey toLowerCase），
	// 两个包仅 Host 大小写不同（Bas.X.com 与 bas.x.com）不得被判"目标不一致"。
	a, err := parseReplayReuseTarget("Bas.Cninfo.com.cn:443", []byte("GET / HTTP/1.1\r\nHost: Bas.Cninfo.com.cn\r\n\r\n"), true)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	b, err := parseReplayReuseTarget("bas.cninfo.com.cn:443", []byte("GET / HTTP/1.1\r\nHost: bas.cninfo.com.cn\r\n\r\n"), true)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if a.Host != b.Host {
		t.Fatalf("Host 应统一小写后比较一致: %q vs %q", a.Host, b.Host)
	}
	if a.Host != "bas.cninfo.com.cn" {
		t.Fatalf("Host 应小写化，got %q", a.Host)
	}
	if a.Port != 443 || a.IsHttps != true {
		t.Fatalf("端口/协议不符: %+v", a)
	}
}
