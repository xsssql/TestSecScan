package scanFun

// 回归（2026-11-11）：浏览器经被动代理访问 HTTPS 站点时页面错位 / 部分资源
// ERR_CONNECTION_CLOSED。
//
// 根因：MITM 对客户端协商 HTTP/2（chooseClientALPN 优先 h2），但上游固定 HTTP/1.1，
// 且 ServerConn.client 的 DialTLSContext 永远返回**同一条**上游连接。
// h2 的多条流由 http2.Server 并发处理，每条流各走一次 Transport.Do ⇒ Transport 用同一
// 条底层连接建了多个 persistConn ⇒ 请求字节交错写在一条 h1 连接上、响应按错误的
// persistConn 配对。表现：CSS/JS 拿到别的资源内容（页面错位），或某条流直接
// "use of closed network connection"（浏览器显示 ERR_CONNECTION_CLOSED）。
//
// 本用例在一条 h2 隧道上并发请求多个不同资源，且响应体带路径，串包即可判定失败。

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"

	conf "github.com/TestSecScanClient/confType"
)

func TestProxyGatewayCONNECTALPNH2ConcurrentStreams(t *testing.T) {
	withMitmTestEnv(t)
	conf.GConf.PassiveTraffic = nil

	target := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 延迟让多条流在时间上真正重叠；否则串行也可能"碰巧全对"。
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("body:" + r.URL.Path))
	}))
	target.StartTLS()
	defer target.Close()
	targetAddr := target.Listener.Addr().String()

	gwPort := freeTCPPort(t)
	const taskIde = "t-h2conc01"
	startGatewayWithCfg(t, conf.NewWebScanTaskConfig{TaskIde: taskIde}, gwPort)

	raw, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort), 3*time.Second)
	if err != nil {
		t.Fatalf("连接网关失败: %v", err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(20 * time.Second))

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
		NextProtos:         []string{"h2", "http/1.1"},
	})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	if got := tlsConn.ConnectionState().NegotiatedProtocol; got != "h2" {
		t.Fatalf("ALPN 协商 = %q，期望 h2", got)
	}

	tr := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			return tlsConn, nil
		},
		DisableCompression: true,
	}
	client := &http.Client{Transport: tr, Timeout: 15 * time.Second}

	const total = 8
	var wg sync.WaitGroup
	errCh := make(chan string, total)
	for i := 0; i < total; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			path := fmt.Sprintf("/res%d.css", i)
			resp, err := client.Get("https://" + targetAddr + path)
			if err != nil {
				errCh <- fmt.Sprintf("%s 请求失败: %v", path, err)
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if string(body) != "body:"+path {
				errCh <- fmt.Sprintf("%s 收到别的响应体: %q（上游同一条 h1 连接被并发写坏）", path, body)
			}
		}()
	}
	wg.Wait()
	close(errCh)

	failed := 0
	for e := range errCh {
		failed++
		t.Error(e)
	}
	if failed > 0 {
		t.Fatalf("h2 并发 %d 条流中有 %d 条失败/串包", total, failed)
	}
}
