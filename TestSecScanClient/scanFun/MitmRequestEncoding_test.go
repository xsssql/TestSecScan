package scanFun

// MitmRequestEncoding_test.go —— 网关 → 内层代理的请求体编码一致性（2026-12-14）
//
// 用户报障（内网统信 + Firefox）：
//   「点启动后端口确实起来了，但第一次访问网页经常 502，刷新一下又正常；
//     再打开另一个页面又 502，再刷新又正常。」
//
// 根因（本文件复现）：`MitmAddon.Request` 里先把请求体按 Content-Encoding 解压并写回
// `f.Request.Body`，但 **Content-Encoding 头没有清理**（清理逻辑被包在
// `if err == nil && edit == true` 里，而 edit 只在匹配替换规则/插件命中时才为真）。
// 内层 go-mitmproxy 随后按"未压缩"的字节 + `Content-Encoding: gzip` 头转发给目标：
//   · 目标按 gzip 解压明文 → 解压失败 ⇒ 目标返回 400/502（表现为"这个页面打不开"）；
//   · 刷新后同一请求可能走了不同分支（keep-alive 复用 / 目标侧容忍），于是"刷新又好了"。
// 另外 Content-Length 仍是压缩后的长度、与新 body 不一致，同样会导致上游/浏览器解析失败。
//
// 约定：只要 body 被解压过，就必须**同时**删掉 Content-Encoding 与 Content-Length，
// 与是否命中替换规则无关。

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("解析 URL 失败: %v", err)
	}
	return u
}

func newTestReader(c net.Conn) *bufio.Reader { return bufio.NewReader(c) }

func readLine(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("读响应行失败: %v", err)
	}
	return line
}

func tlsClient(t *testing.T, c net.Conn, serverName string) *tls.Conn {
	t.Helper()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, ServerName: serverName})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("客户端 TLS 握手失败: %v", err)
	}
	return tc
}

func gzipBytes(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	return buf.Bytes()
}

// 直接验证 Request 钩子的产物：解压后必须删头（否则内层代理会把明文当压缩数据发出去）。
func TestMitmRequestDecompressClearsEncodingHeaders(t *testing.T) {
	withMitmTestEnv(t)
	const taskIde = "task-enc-01"
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	task := conf.EnsurePassiveTrafficLocked(taskIde)
	task.TaskConfig = conf.NewWebScanTaskConfig{TaskIde: taskIde}
	conf.GConf.PassiveTraffic[taskIde] = task
	conf.L.Unlock()
	t.Cleanup(func() {
		conf.L.Lock()
		delete(conf.GConf.PassiveTraffic, taskIde)
		conf.L.Unlock()
	})

	addon := &MitmAddon{}
	body := gzipBytes(t, `{"user":"admin"}`)
	f := &proxy.Flow{}
	f.Request = &proxy.Request{
		Method: "POST",
		URL:    mustURL(t, "http://example.com/api"),
		Proto:  "HTTP/1.1",
		Header: http.Header{
			"Host":             {"example.com"},
			"Content-Encoding": {"gzip"},
			"Content-Length":   {itoa(len(body))},
			"Content-Type":     {"application/json"},
		},
		Body: body,
	}
	// flow.Id 需要可用（storeCapturedFlow 用 string）
	addon.Request(f)

	if enc := f.Request.Header.Get("Content-Encoding"); enc != "" {
		t.Fatalf("解压后必须删除 Content-Encoding（当前=%q）——否则上游按 gzip 解压明文失败，表现为 502/400", enc)
	}
	if cl := f.Request.Header.Get("Content-Length"); cl != "" {
		t.Fatalf("解压后必须删除 Content-Length（当前=%q）——长度与实际 body 不一致会被上游拒绝", cl)
	}
	if string(f.Request.Body) != `{"user":"admin"}` {
		t.Fatalf("请求体应已解压，实际 %q", f.Request.Body)
	}
}

// 端到端：浏览器带 gzip 请求体访问 HTTPS 站点，目标侧必须拿到合法明文。
func TestGatewayForwardsDecompressedRequestBodyE2E(t *testing.T) {
	withMitmTestEnv(t)

	var gotBody string
	var gotEncoding string
	var gotCL string
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEncoding = r.Header.Get("Content-Encoding")
		gotCL = r.Header.Get("Content-Length")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(target.Close)

	const taskIde = "task-enc-e2e"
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

	// 直接连网关，像浏览器那样发 CONNECT，然后做 TLS 并向目标 POST gzip 报文
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+itoa(gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连网关失败: %v", err)
	}
	defer conn.Close()
	host := strings.TrimPrefix(target.URL, "https://")
	if _, err := conn.Write([]byte("CONNECT " + host + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	br := newTestReader(conn)
	line := readLine(t, br)
	if !strings.Contains(line, "200") {
		t.Fatalf("CONNECT 应成功: %q", line)
	}
	for {
		l := readLine(t, br)
		if strings.TrimSpace(l) == "" {
			break
		}
	}

	// MITM 用自己的根证书与客户端握手：这里客户端不校验（等价于已装根证书）
	tlsConn := tlsClient(t, conn, strings.Split(host, ":")[0])
	body := gzipBytes(t, `{"user":"admin"}`)
	req := "POST /api HTTP/1.1\r\nHost: " + host + "\r\nContent-Type: application/json\r\n" +
		"Content-Encoding: gzip\r\nContent-Length: " + itoa(len(body)) + "\r\nConnection: close\r\n\r\n"
	if _, err := tlsConn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	if _, err := tlsConn.Write(body); err != nil {
		t.Fatal(err)
	}

	tbr := newTestReader(tlsConn)
	status := readLine(t, tbr)
	if !strings.Contains(status, "200") {
		t.Fatalf("目标应返回 200，实际 %q（502 表示上游按 gzip 解压明文失败）", status)
	}
	if gotEncoding != "" {
		t.Fatalf("目标收到了 Content-Encoding=%q，但 body 已是明文", gotEncoding)
	}
	if gotBody != `{"user":"admin"}` {
		t.Fatalf("目标收到的 body 不对: %q", gotBody)
	}
	_ = gotCL
}
