package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lqqyt2423/go-mitmproxy/cert"
	"github.com/lqqyt2423/go-mitmproxy/internal/helper"
	log "github.com/sirupsen/logrus"
	"github.com/tjfoc/gmsm/gmtls"
	"golang.org/x/net/http2"
)

type attackerListener struct {
	connChan chan net.Conn
}

func (l *attackerListener) accept(conn net.Conn) {
	l.connChan <- conn
}

func (l *attackerListener) Accept() (net.Conn, error) {
	c := <-l.connChan
	return c, nil
}
func (l *attackerListener) Close() error   { return nil }
func (l *attackerListener) Addr() net.Addr { return nil }

type attackerConn struct {
	net.Conn
	connCtx *ConnContext
}

// chooseClientALPN 决定 MITM 对客户端广告的 ALPN。
//
// Burp 2021.5 的 makeHttpRequest（Autorize 批量重放）ClientHello 同时提供 h2 与 http/1.1，
// 但如果服务器协商成 http/1.1，它会在握手完成后立刻关闭连接（真实现象：
// MitmDiag-17 protos=[h2 http/1.1] → 3ms 后断开，没有 MitmDiag-16/请求）。
// 因此只要客户端提供 h2 就协商 h2；浏览器/curl 同样走 h2 server + HTTP/1.1 上游
// （上游固定 h1，见 serverTlsHandshake）。只有完全不支持 h2 的客户端才走 h1。
func chooseClientALPN(protos []string) []string {
	for _, p := range protos {
		if p == "h2" {
			return []string{"h2"}
		}
	}
	return []string{"http/1.1"}
}

// 用于在 h1/h2 分流前偷看请求行而不消费它。
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// peekFirstLine 不消费数据地取首行（最多 max 字节）。
// 返回空串表示客户端在 TLS 握手后没有发送任何请求（或首行超长）。
//
// 2026-11-03：旧实现固定先 Peek(64)，请求头总长不足 64 字节时（例如只有
// `GET / HTTP/1.1` + Host + Connection 的极简客户端）会一直等不到 64 字节而卡住，
// 表现为"握手成功但请求不进来"。改为按当前已缓冲字节找换行，没有就再等 1 字节。
func peekFirstLine(br *bufio.Reader, max int) string {
	for {
		n := br.Buffered()
		if n > max {
			n = max
		}
		if n > 0 {
			b, err := br.Peek(n)
			if i := bytes.IndexByte(b, '\n'); i >= 0 {
				return strings.TrimRight(string(b[:i]), "\r")
			}
			if n == max || err != nil {
				return ""
			}
		}
		// 尚无完整首行：阻塞等待至少再到达 1 字节（受调用方设置的读超时保护）
		if _, err := br.Peek(n + 1); err != nil {
			return ""
		}
	}
}

type attacker struct {
	proxy    *Proxy
	ca       cert.CA
	server   *http.Server
	h2Server *http2.Server
	client   *http.Client
	listener *attackerListener
}

func newAttacker(proxy *Proxy) (*attacker, error) {
	ca, err := newCa(proxy.Opts)
	if err != nil {
		return nil, err
	}

	a := &attacker{
		proxy: proxy,
		ca:    ca,
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:              proxy.realUpstreamProxy(),
				ForceAttemptHTTP2:  true,
				DisableCompression: true, // To get the original response from the server, set Transport.DisableCompression to true.
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: proxy.Opts.SslInsecure,
					KeyLogWriter:       helper.GetTlsKeyLogWriter(),
				},
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				// 禁止自动重定向
				return http.ErrUseLastResponse
			},
		},
		listener: &attackerListener{
			connChan: make(chan net.Conn),
		},
	}

	a.server = &http.Server{
		Handler: a,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, connContextKey, c.(*attackerConn).connCtx)
		},
	}

	a.h2Server = &http2.Server{
		MaxConcurrentStreams: 100, // todo: wait for remote server setting
	}

	return a, nil
}

func newCa(opts *Options) (cert.CA, error) {
	newCaFunc := opts.NewCaFunc
	if newCaFunc != nil {
		return newCaFunc()
	}
	return cert.NewSelfSignCA(opts.CaRootPath)
}

func (a *attacker) start() error {
	return a.server.Serve(a.listener)
}

func (a *attacker) serveConn(clientTlsConn *tls.Conn, connCtx *ConnContext) {
	state := clientTlsConn.ConnectionState()
	a.serveConnWithProto(clientTlsConn, connCtx, state.NegotiatedProtocol)
}

// serveConnWithProto 在 TLS 握手完成后按 HTTP/1.1 或 h2 分流。
//
// clientConn 是完成握手的连接（普通 TLS 的 *tls.Conn，或国密的 *gmtls.Conn——
// 两者都实现 net.Conn）；negotiatedProto 是 ALPN 协商结果（国密通常为空或 http/1.1）。
//
// 2026-11-03：从 serveConn(*tls.Conn) 抽出，供国密路径复用同一套 HTTP 解析与
// WebSocket/SSE 处理逻辑，避免为 TLCP 再写一份请求分发。
func (a *attacker) serveConnWithProto(clientConn net.Conn, connCtx *ConnContext, negotiatedProto string) {
	connCtx.ClientConn.NegotiatedProtocol = negotiatedProto
	if a.proxy.Opts.OnClientTLSHandshakeOK != nil {
		a.proxy.Opts.OnClientTLSHandshakeOK(connCtx.targetHost, negotiatedProto)
	}

	// 2026-11-02：TLS 握手后先偷看首行，区分 HTTP/1.1 与 HTTP/2 preface。
	// Burp 2021.5 在 upstream proxy 的 CONNECT 隧道内可能直接发 `PRI * HTTP/2.0`
	// （h2 prior knowledge，不依赖 ALPN）；不分流时 Go 的 HTTP/1.1 server 会把它
	// 当普通请求转发给目标，目标返回标准 400 Bad Request（用户报障的现象）。
	_ = clientConn.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(clientConn, 16*1024)
	firstLine := peekFirstLine(br, 8*1024)
	_ = clientConn.SetReadDeadline(time.Time{})
	if firstLine == "" {
		// 握手后没有发任何请求（或首行超长）：关闭，避免空连接长期占用。
		_ = clientConn.Close()
		return
	}
	pc := &peekedConn{Conn: clientConn, r: br}

	// 分流判据（2026-12-14 修复「首开 502、刷新就好」）：
	//
	// 旧实现只看 ALPN 协商结果（`NegotiatedProtocol == "h2"`）就认定客户端会发 h2 帧，
	// 于是把连接交给 http2.Server。真实浏览器（Firefox/Chrome）虽然 ALPN 协商出 h2，
	// **首个请求却可能仍是 HTTP/1.1 形态**（连接被复用到新站点、代理层重发、预连接后降级等），
	// http2.Server 读到 `GET /...` 判为 bogus greeting，直接断开连接、不回任何响应
	// ⇒ 浏览器显示 502/连接重置；刷新后重新握手并真正发 h2 帧就正常了。
	// 这正是"第一次打不开、刷新就好"的真实现象。
	//
	// 现改为**以首个请求的实际字节形态为准**：
	//   · 首行是 `PRI * HTTP/2.0`（h2 连接前言）⇒ h2；
	//   · 首行是合法 HTTP/1.x 请求行 ⇒ h1（即使 ALPN 协商的是 h2，也要按字节走 h1）；
	//   · 拿不到可用首行（空/超长）时退回 ALPN 判断。
	isHTTP1 := looksLikeHTTP1RequestLine(firstLine)
	isH2 := false
	if isHTTP1 {
		isH2 = false
	} else if firstLine == "PRI * HTTP/2.0" {
		isH2 = true
	} else {
		isH2 = connCtx.ClientConn.NegotiatedProtocol == "h2"
	}
	if isHTTP1 && connCtx.ClientConn.NegotiatedProtocol == "h2" {
		// 诊断：ALPN 说是 h2、实际发的是 h1 —— 旧版本在这里直接断连（用户看到的 502）
		if a.proxy.Opts.OnAlpnProtoMismatch != nil {
			a.proxy.Opts.OnAlpnProtoMismatch(connCtx.targetHost, "h2", firstLine)
		}
		connCtx.ClientConn.NegotiatedProtocol = "http/1.1"
	}
	if isH2 {
		// 统一记录为 h2（prior knowledge 时 ALPN 为空）：下游关闭逻辑据此判断
		// "不能因为某条上游连接关闭就关掉客户端连接"（h2 一条客户端连接对应多条上游连接）。
		connCtx.ClientConn.NegotiatedProtocol = "h2"
		// 上游统一保持 HTTP/1.1（`ServerConn.client` 由 initHttpsDialFn 创建）。
		// 不在认证协商出 h2 时把上游切成 http2.Transport：上游 TLS 连接是按 HTTP/1.1
		// 建立的，目标也未必支持 h2；h2 前端 + h1 上游是代理的标准做法，兼容性最好。
		ctx := context.WithValue(context.Background(), connContextKey, connCtx)
		ctx, cancel := context.WithCancel(ctx)
		if wcc, ok := connCtx.ClientConn.Conn.(*wrapClientConn); ok {
			go func() {
				<-wcc.closeChan
				cancel()
			}()
		}
		go func() {
			a.h2Server.ServeConn(pc, &http2.ServeConnOpts{
				Context:    ctx,
				Handler:    a,
				BaseConfig: a.server,
			})
		}()
		return
	}

	a.listener.accept(&attackerConn{
		Conn:    pc,
		connCtx: connCtx,
	})
}

func (a *attacker) ServeHTTP(res http.ResponseWriter, req *http.Request) {
	if req.URL.Scheme == "" {
		req.URL.Scheme = "https"
	}
	if req.URL.Host == "" {
		req.URL.Host = req.Host
	}

	// 按 token 列表判断（`Connection: keep-alive, Upgrade` 也是升级握手），见 isWebSocketUpgrade
	if isWebSocketUpgrade(req) {
		f := newFlow()
		f.Request = newRequest(req)
		f.ConnContext = req.Context().Value(connContextKey).(*ConnContext)
		f.ConnContext.FlowCount.Add(1)

		for _, addon := range a.proxy.Addons {
			addon.Requestheaders(f)
			if f.Response != nil {
				if f.Response.Header != nil {
					for key, vals := range f.Response.Header {
						for _, v := range vals {
							res.Header().Add(key, v)
						}
					}
				}
				res.WriteHeader(f.Response.StatusCode)
				if len(f.Response.Body) > 0 {
					_, _ = res.Write(f.Response.Body)
				}
				f.finish()
				return
			}
		}
		f.finish()

		if err := a.proxy.webSocketHandler.handleWSS(res, req); err != nil {
			log.Errorf("handleWSS error: %v", err)
		}
		return
	}

	a.attack(res, req)
}

func (a *attacker) initHttpDialFn(req *http.Request) {
	connCtx := req.Context().Value(connContextKey).(*ConnContext)
	connCtx.dialFn = func(ctx context.Context) error {
		addr := helper.CanonicalAddr(req.URL)
		c, err := a.proxy.getUpstreamConn(ctx, req)
		if err != nil {
			return err
		}
		proxy := a.proxy
		cw := &wrapServerConn{
			Conn:    c,
			proxy:   proxy,
			connCtx: connCtx,
		}

		serverConn := newServerConn()
		serverConn.Conn = cw
		serverConn.Address = addr
		serverConn.client = &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					return cw, nil
				},
				ForceAttemptHTTP2:  false, // disable http2
				DisableCompression: true,  // To get the original response from the server, set Transport.DisableCompression to true.
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				// 禁止自动重定向
				return http.ErrUseLastResponse
			},
		}

		connCtx.ServerConn = serverConn
		for _, addon := range proxy.Addons {
			addon.ServerConnected(connCtx)
		}

		return nil
	}
}

// send clientHello to server, server handshake
func (a *attacker) serverTlsHandshake(ctx context.Context, connCtx *ConnContext) error {
	proxy := a.proxy

	// 国密客户端（TLCP ClientHello）：上游优先用国密握手；目标只是普通 HTTPS 站点时
	// serverGMTlsHandshake 内部会自动回退到标准 TLS。
	if connCtx.ClientConn.GM {
		return a.serverGMTlsHandshake(ctx, connCtx)
	}

	clientHello := connCtx.ClientConn.clientHello
	serverConn := connCtx.ServerConn

	serverName := clientHello.ServerName
	if serverName == "" {
		// IP 字面量目标没有 SNI：把 CONNECT 目标填进 ServerName。
		// Go 对 IP 字面量不会把它写进 SNI（与浏览器一致），只用于证书校验兜底。
		serverName = connCtx.targetHost
	}

	serverTlsConfig := &tls.Config{
		InsecureSkipVerify: proxy.Opts.SslInsecure,
		KeyLogWriter:       helper.GetTlsKeyLogWriter(),
		ServerName:         serverName,
		// 上游固定 HTTP/1.1（2026-11-02）：客户端侧可以协商 h2（Burp 批量只支持 h2），
		// 但上游目标未必支持 h2；把客户端 ALPN 原样镜像给上游会让只支持 h1 的目标
		// 返回 `no application protocol`，上游握手直接失败。h2 前端 + h1 上游是标准做法。
		NextProtos: []string{"http/1.1"},
		// CurvePreferences:   clientHello.SupportedCurves, // todo: 如果打开会出错
		CipherSuites: clientHello.CipherSuites,
	}
	if minV, maxV, ok := tlsVersionRange(clientHello.SupportedVersions); ok {
		serverTlsConfig.MinVersion = minV
		serverTlsConfig.MaxVersion = maxV
	}

	serverTlsConn := tls.Client(serverConn.Conn, serverTlsConfig)
	if err := serverTlsConn.HandshakeContext(ctx); err != nil {
		// 第一次（完全镜像客户端）失败：老设备可能只支持 Go 默认已禁用的历史套件
		// （RSA 密钥交换 / 3DES / CBC-SHA256）。换一条新 TCP 连接、放宽到
		// TLS1.0~1.3 + Go 仍实现的全部历史套件再试一次。
		// 必须换连接：第一次握手的 ClientHello 已经写进旧连接了。
		firstErr := err
		if connCtx.req == nil {
			return a.reportTLSHandshakeError(serverName, firstErr)
		}

		old := serverConn.Conn
		if wc, ok := old.(*wrapServerConn); ok {
			// 不能调 wc.Close()：它会顺带关掉浏览器侧连接。
			_ = wc.Conn.Close()
			for _, addon := range proxy.Addons {
				addon.ServerDisconnected(connCtx)
			}
		} else if old != nil {
			_ = old.Close()
		}

		plainConn, dialErr := proxy.getUpstreamConn(ctx, connCtx.req)
		if dialErr != nil {
			return a.reportTLSHandshakeError(serverName,
				fmt.Errorf("%v（重试拨号失败: %v）", firstErr, dialErr))
		}
		serverConn.Conn = &wrapServerConn{Conn: plainConn, proxy: proxy, connCtx: connCtx}
		for _, addon := range proxy.Addons {
			addon.ServerConnected(connCtx)
		}

		retryConfig := &tls.Config{
			InsecureSkipVerify: proxy.Opts.SslInsecure,
			KeyLogWriter:       helper.GetTlsKeyLogWriter(),
			ServerName:         serverName,
			NextProtos:         []string{"http/1.1"}, // 上游固定 h1（同首次握手）
			CipherSuites:       legacyCipherSuites,
			MinVersion:         tls.VersionTLS10,
			MaxVersion:         tls.VersionTLS13,
		}
		serverTlsConn = tls.Client(serverConn.Conn, retryConfig)
		if retryErr := serverTlsConn.HandshakeContext(ctx); retryErr != nil {
			// 第三次尝试（2026-11-03）：站点可能只支持国密 TLCP。普通浏览器经 MITM
			// 访问国密站点时走这里——前端仍是标准 RSA 证书（浏览器无需国密支持），
			// 后端改用 SM2 握手，从而"普通浏览器也能扫描国密站点"。
			if proxy.Opts.GMCert != nil {
				gmErr := a.tryGMUpstreamFallback(ctx, connCtx)
				if gmErr == nil {
					if proxy.Opts.OnGMUpstreamFallback != nil {
						func() {
							defer func() { _ = recover() }()
							proxy.Opts.OnGMUpstreamFallback(serverName, retryErr)
						}()
					}
					return nil
				}
				return a.reportTLSHandshakeError(serverName,
					fmt.Errorf("普通 TLS 握手失败: %v；国密 TLS 握手也失败: %v", retryErr, gmErr))
			}
			return a.reportTLSHandshakeError(serverName, retryErr)
		}
		if proxy.Opts.OnTLSHandshakeRetry != nil {
			func() {
				defer func() { _ = recover() }()
				proxy.Opts.OnTLSHandshakeRetry(serverName, firstErr)
			}()
		}
	}
	a.installStdTLSUpstream(connCtx, serverTlsConn)

	return nil
}

// reportTLSHandshakeError 把上游 TLS 握手的最终失败原因交给调用方配置的回调，
// 避免只在库内部打一条 stderr 日志、界面上只剩浏览器的 internal_error 告警。
func (a *attacker) reportTLSHandshakeError(host string, err error) error {
	if a.proxy.Opts.OnTLSHandshakeError != nil {
		func() {
			defer func() { _ = recover() }()
			a.proxy.Opts.OnTLSHandshakeError(host, err)
		}()
	}
	return err
}

// isUpstreamConnReset 判断上游错误是否为"连接被对端关闭/重置"一类可重试的网络错误。
// 业务错误（4xx/5xx 响应）不走这里。
func isUpstreamConnReset(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	for _, kw := range []string{
		"use of closed network connection",
		"connection reset by peer",
		"broken pipe",
		"EOF",
		"unexpected EOF",
	} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// dropUpstreamConn 丢弃当前上游连接，供断连重试时重建。
// 注意：只关闭 wrapServerConn 的底层连接，不调用它的 Close——
// 那会连带关闭客户端连接并触发 ServerDisconnected 回调。
func (a *attacker) dropUpstreamConn(f *Flow) {
	if f == nil || f.ConnContext == nil {
		return
	}
	a.dropUpstreamConnCtx(f.ConnContext)
}

// resetReplayBody 把已消费的请求体重置，供断连重试时重新发送。
func resetReplayBody(req *http.Request, f *Flow) {
	if req == nil || len(f.Request.Body) == 0 {
		return
	}
	req.Body = io.NopCloser(bytes.NewReader(f.Request.Body))
	req.ContentLength = int64(len(f.Request.Body))
}

func (a *attacker) initHttpsDialFn(req *http.Request) {
	connCtx := req.Context().Value(connContextKey).(*ConnContext)
	connCtx.req = req

	connCtx.dialFn = func(ctx context.Context) error {
		_, err := a.httpsDial(ctx, req)
		if err != nil {
			return err
		}
		if err := a.serverTlsHandshake(ctx, connCtx); err != nil {
			return err
		}
		return nil
	}
}

func (a *attacker) httpsDial(ctx context.Context, req *http.Request) (net.Conn, error) {
	proxy := a.proxy
	connCtx := req.Context().Value(connContextKey).(*ConnContext)
	// 保留请求对象：上游握手失败时要用它重新拨号（换新 TCP 连接再试一次）。
	connCtx.req = req

	plainConn, err := proxy.getUpstreamConn(ctx, req)
	if err != nil {
		return nil, err
	}

	serverConn := newServerConn()
	serverConn.Address = req.Host
	serverConn.Conn = &wrapServerConn{
		Conn:    plainConn,
		proxy:   proxy,
		connCtx: connCtx,
	}
	connCtx.ServerConn = serverConn
	for _, addon := range connCtx.proxy.Addons {
		addon.ServerConnected(connCtx)
	}

	return serverConn.Conn, nil
}

func (a *attacker) httpsTlsDial(ctx context.Context, cconn net.Conn, conn net.Conn) {
	connCtx := cconn.(*wrapClientConn).connCtx
	log := log.WithFields(log.Fields{
		"in":   "Proxy.attacker.httpsTlsDial",
		"host": connCtx.ClientConn.Conn.RemoteAddr().String(),
	})

	var clientHello *tls.ClientHelloInfo
	clientHelloChan := make(chan *tls.ClientHelloInfo)
	serverTlsStateChan := make(chan *tls.ConnectionState)
	errChan1 := make(chan error, 1)
	errChan2 := make(chan error, 1)
	clientHandshakeDoneChan := make(chan struct{})

	clientTlsConn := tls.Server(cconn, &tls.Config{
		SessionTicketsDisabled: true, // 设置此值为 true ，确保每次都会调用下面的 GetConfigForClient 方法
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			clientHelloChan <- chi
			// wait server handshake finish
			select {
			case err := <-errChan2:
				return nil, err
			case <-serverTlsStateChan:
			}

			// 证书名优先 SNI；目标为 IP 字面量时浏览器不发 SNI（RFC 6066），
			// 退回 CONNECT 里的主机名，否则 GetCert("") 会失败，
			// 浏览器只能收到 internal_error 告警（Firefox: SSL_ERROR_INTERNAL_ERROR_ALERT）。
			certName := chi.ServerName
			if certName == "" {
				certName = connCtx.targetHost
			}
			c, err := a.ca.GetCert(certName)
			if err != nil {
				return nil, err
			}
			clientTlsConfig := &tls.Config{
				SessionTicketsDisabled: true,
				Certificates:           []tls.Certificate{*c},
				// 客户端侧按它自己的 ALPN 动态协商（Burp 只提供 h2 时必须回 h2）。
				NextProtos: chooseClientALPN(chi.SupportedProtos),
				// 镜像客户端提供的套件与版本范围（与上游握手同口径）：
				// 只提供历史套件（RSA kex / 3DES / CBC）的客户端也能完成本侧握手。
				CipherSuites: chi.CipherSuites,
			}
			if a.proxy.Opts.OnClientHello != nil {
				a.proxy.Opts.OnClientHello(connCtx.targetHost, chi.SupportedProtos)
			}
			if minV, maxV, ok := tlsVersionRange(chi.SupportedVersions); ok {
				clientTlsConfig.MinVersion = minV
				clientTlsConfig.MaxVersion = maxV
			}
			return clientTlsConfig, nil

		},
	})
	go func() {
		if err := clientTlsConn.HandshakeContext(ctx); err != nil {
			errChan1 <- err
			return
		}
		close(clientHandshakeDoneChan)
	}()

	// get clientHello from client
	select {
	case err := <-errChan1:
		cconn.Close()
		conn.Close()
		log.Error(err)
		if a.proxy.Opts.OnClientTLSHandshakeError != nil {
			a.proxy.Opts.OnClientTLSHandshakeError(connCtx.targetHost, err)
		}
		return
	case clientHello = <-clientHelloChan:
	}
	connCtx.ClientConn.clientHello = clientHello

	if err := a.serverTlsHandshake(ctx, connCtx); err != nil {
		cconn.Close()
		conn.Close()
		errChan2 <- err
		log.Error(err)
		return
	}
	serverTlsStateChan <- connCtx.ServerConn.tlsState

	// wait client handshake finish
	select {
	case err := <-errChan1:
		cconn.Close()
		conn.Close()
		log.Error(err)
		if a.proxy.Opts.OnClientTLSHandshakeError != nil {
			a.proxy.Opts.OnClientTLSHandshakeError(connCtx.targetHost, err)
		}
		return
	case <-clientHandshakeDoneChan:
	}

	// 断连重试（attack 里的 dropUpstreamConn → sendUpstream）需要能重建上游连接。
	// 默认路径（UpstreamCert）原先没有 dialFn，连接被 drop 后 sendUpstream 读到 nil
	// （h2 多流下实测直接 panic）。补上后重试可真正重建，而不是整条流 502。
	if connCtx.req != nil {
		a.initHttpsDialFn(connCtx.req)
	}

	// will go to attacker.ServeHTTP
	a.serveConn(clientTlsConn, connCtx)
}

// ============================================================================
// 国密（TLCP）MITM
// ============================================================================

// gmCertHost 选择签发叶子证书用的主机名：优先 ClientHello 的 SNI（国密浏览器通常不发，
// gmtls 客户端就不发），为空时退回 CONNECT 目标。
func gmCertHost(sni, targetHost string) string {
	if h := strings.TrimSpace(sni); h != "" {
		return h
	}
	return strings.TrimSpace(targetHost)
}

// gmClientHandshake 与客户端完成国密 TLCP 握手（MITM 作为服务端）。
//
// 必须用 AutoSwitch 模式：GMSSLOnly 模式只从 Config.Certificates（静态证书列表）取证书，
// 无法按 SNI 动态签发；AutoSwitch 模式的 `processClientHelloGM` 会调用
// GetCertificate / GetKECertificate，这里用它返回目标主机的签名/加密双证书。
func (a *attacker) gmClientHandshake(cconn net.Conn, connCtx *ConnContext) (*gmtls.Conn, error) {
	src := a.proxy.Opts.GMCert
	if src == nil {
		return nil, errors.New("国密 MITM 未配置国密根证书")
	}
	targetHost := connCtx.targetHost

	gs := gmtls.NewGMSupport()
	gs.EnableMixMode()
	cfg := &gmtls.Config{
		GMSupport:              gs,
		SessionTicketsDisabled: true,
		NextProtos:             []string{"http/1.1"},
		GetCertificate: func(chi *gmtls.ClientHelloInfo) (*gmtls.Certificate, error) {
			connCtx.ClientConn.gmClientHello = chi
			if cb := a.proxy.Opts.OnClientHello; cb != nil {
				func() {
					defer func() { _ = recover() }()
					cb(targetHost, chi.SupportedProtos)
				}()
			}
			sign, _, err := src.GetGMLeaf(gmCertHost(chi.ServerName, targetHost))
			return sign, err
		},
		GetKECertificate: func(chi *gmtls.ClientHelloInfo) (*gmtls.Certificate, error) {
			_, enc, err := src.GetGMLeaf(gmCertHost(chi.ServerName, targetHost))
			return enc, err
		},
	}

	clientTlsConn := gmtls.Server(cconn, cfg)
	_ = cconn.SetDeadline(time.Now().Add(30 * time.Second))
	err := clientTlsConn.Handshake()
	_ = cconn.SetDeadline(time.Time{})
	if err != nil {
		return nil, err
	}
	return clientTlsConn, nil
}

// httpsGMTlsDial 是国密版 httpsTlsDial（CONNECT 默认路径：上游 TCP 已建好）。
func (a *attacker) httpsGMTlsDial(ctx context.Context, cconn net.Conn, conn net.Conn) {
	connCtx := cconn.(*wrapClientConn).connCtx

	clientTlsConn, err := a.gmClientHandshake(cconn, connCtx)
	if err != nil {
		_ = cconn.Close()
		_ = conn.Close()
		log.Error(err)
		if cb := a.proxy.Opts.OnClientTLSHandshakeError; cb != nil {
			func() {
				defer func() { _ = recover() }()
				cb(connCtx.targetHost, err)
			}()
		}
		return
	}

	connCtx.ClientConn.GM = true
	state := clientTlsConn.ConnectionState()
	connCtx.ClientConn.NegotiatedProtocol = state.NegotiatedProtocol

	if err := a.serverTlsHandshake(ctx, connCtx); err != nil {
		_ = cconn.Close()
		_ = conn.Close()
		log.Error(err)
		return
	}

	a.serveConnWithProto(clientTlsConn, connCtx, state.NegotiatedProtocol)
}

// httpsLazyGMAttack 是国密版 httpsLazyAttack（先与客户端握手，发出请求时再拨上游）。
func (a *attacker) httpsLazyGMAttack(ctx context.Context, cconn net.Conn, req *http.Request) {
	connCtx := cconn.(*wrapClientConn).connCtx

	clientTlsConn, err := a.gmClientHandshake(cconn, connCtx)
	if err != nil {
		_ = cconn.Close()
		log.Error(err)
		if cb := a.proxy.Opts.OnClientTLSHandshakeError; cb != nil {
			func() {
				defer func() { _ = recover() }()
				cb(connCtx.targetHost, err)
			}()
		}
		return
	}

	connCtx.ClientConn.GM = true
	state := clientTlsConn.ConnectionState()
	connCtx.ClientConn.NegotiatedProtocol = state.NegotiatedProtocol

	a.initHttpsDialFn(req)
	a.serveConnWithProto(clientTlsConn, connCtx, state.NegotiatedProtocol)
}

// gmUpstreamConfig 上游国密握手配置（MITM 作为客户端）。
func (a *attacker) gmUpstreamConfig(serverName string) *gmtls.Config {
	return &gmtls.Config{
		GMSupport:          gmtls.NewGMSupport(),
		InsecureSkipVerify: a.proxy.Opts.SslInsecure,
		ServerName:         serverName,
		NextProtos:         []string{"http/1.1"},
	}
}

// serverGMTlsHandshake 上游使用国密 TLCP 握手。
//
// 国密浏览器也可能访问普通 HTTPS 站点，因此国密握手失败时会换一条新 TCP 连接、
// 用标准 TLS 再试一次（镜像配置失败后的最终兜底）。
func (a *attacker) serverGMTlsHandshake(ctx context.Context, connCtx *ConnContext) error {
	proxy := a.proxy
	serverName := connCtx.targetHost
	if ch := connCtx.ClientConn.gmClientHello; ch != nil && strings.TrimSpace(ch.ServerName) != "" {
		serverName = ch.ServerName
	}

	serverConn := connCtx.ServerConn
	if serverConn == nil || serverConn.Conn == nil {
		return a.reportTLSHandshakeError(serverName, errors.New("上游连接不存在"))
	}

	gmConn := gmtls.Client(serverConn.Conn, a.gmUpstreamConfig(serverName))
	_ = serverConn.Conn.SetDeadline(time.Now().Add(30 * time.Second))
	err := gmConn.Handshake()
	_ = serverConn.Conn.SetDeadline(time.Time{})
	if err == nil {
		a.installGMUpstream(connCtx, gmConn)
		return nil
	}
	firstErr := err

	if connCtx.req == nil {
		return a.reportTLSHandshakeError(serverName, firstErr)
	}
	if redialErr := a.redialUpstream(ctx, connCtx); redialErr != nil {
		return a.reportTLSHandshakeError(serverName,
			fmt.Errorf("国密 TLS 握手失败: %v（回退普通 TLS 拨号也失败: %v）", firstErr, redialErr))
	}

	serverConn = connCtx.ServerConn
	serverTlsConn := tls.Client(serverConn.Conn, &tls.Config{
		InsecureSkipVerify: proxy.Opts.SslInsecure,
		KeyLogWriter:       helper.GetTlsKeyLogWriter(),
		ServerName:         serverName,
		NextProtos:         []string{"http/1.1"},
		CipherSuites:       legacyCipherSuites,
		MinVersion:         tls.VersionTLS10,
		MaxVersion:         tls.VersionTLS13,
	})
	_ = serverConn.Conn.SetDeadline(time.Now().Add(30 * time.Second))
	retryErr := serverTlsConn.HandshakeContext(ctx)
	_ = serverConn.Conn.SetDeadline(time.Time{})
	if retryErr != nil {
		return a.reportTLSHandshakeError(serverName,
			fmt.Errorf("国密 TLS 握手失败: %v；普通 TLS 握手也失败: %v", firstErr, retryErr))
	}
	a.installStdTLSUpstream(connCtx, serverTlsConn)
	return nil
}

// tryGMUpstreamFallback 在普通 TLS 两次握手都失败后，换新连接尝试国密握手。
// 成功返回 nil 并安装上游客户端；失败返回国密握手错误。
func (a *attacker) tryGMUpstreamFallback(ctx context.Context, connCtx *ConnContext) error {
	serverName := connCtx.targetHost
	if ch := connCtx.ClientConn.clientHello; ch != nil && strings.TrimSpace(ch.ServerName) != "" {
		serverName = ch.ServerName
	}
	if err := a.redialUpstream(ctx, connCtx); err != nil {
		return err
	}
	serverConn := connCtx.ServerConn
	gmConn := gmtls.Client(serverConn.Conn, a.gmUpstreamConfig(serverName))
	_ = serverConn.Conn.SetDeadline(time.Now().Add(30 * time.Second))
	err := gmConn.Handshake()
	_ = serverConn.Conn.SetDeadline(time.Time{})
	if err != nil {
		return err
	}
	a.installGMUpstream(connCtx, gmConn)
	return nil
}

// installGMUpstream 把国密握手完成的上游连接装进 ServerConn（HTTP 请求走 h1）。
func (a *attacker) installGMUpstream(connCtx *ConnContext, gmConn *gmtls.Conn) {
	proxy := a.proxy
	serverConn := connCtx.ServerConn
	serverConn.gmTlsConn = gmConn
	state := gmConn.ConnectionState()
	serverConn.tlsState = gmStateToTLSState(state)

	for _, addon := range proxy.Addons {
		addon.TlsEstablishedServer(connCtx)
	}

	serverName := upstreamServerName(connCtx)
	var usedPrimary atomic.Bool
	serverConn.client = &http.Client{
		Transport: &http.Transport{
			DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if usedPrimary.CompareAndSwap(false, true) {
					return gmConn, nil
				}
				// 与标准 TLS 同理：并发流各拨一条，避免共用同一条 h1 国密连接。
				req := &http.Request{URL: &url.URL{Scheme: "https", Host: addr}}
				return a.dialUpstreamStreamGM(ctx, req, serverName)
			},
			ForceAttemptHTTP2:   false, // TLCP 无 h2，固定 HTTP/1.1
			DisableCompression:  true,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// installStdTLSUpstream 把标准 TLS 握手完成的上游连接装进 ServerConn。
//
// 注意 DialTLSContext 不能"永远返回同一条连接"（2026-11-11 修复）：客户端侧协商 h2 后，
// http2.Server 会并发处理同一浏览器连接上的多条流，每条流都会调用 ServerConn.client.Do；
// Transport 会为每条流各建一个 persistConn，若底层都是同一个 socket，就会出现请求字节交错、
// 响应被错误的 persistConn 读取 —— CSS/JS 拿到别的资源内容（页面错位）、其余请求
// "use of closed network connection"（浏览器 ERR_CONNECTION_CLOSED）。
//
// 修复口径：首条请求仍复用 CONNECT 阶段握手好的连接（h1 行为完全不变）；并发流需要新连接时，
// 各自拨一条独立的上游 TLS 连接，交给 Transport 连接池复用（顺序请求仍走 keep-alive）。
func (a *attacker) installStdTLSUpstream(connCtx *ConnContext, serverTlsConn *tls.Conn) {
	proxy := a.proxy
	serverConn := connCtx.ServerConn
	serverConn.tlsConn = serverTlsConn
	serverTlsState := serverTlsConn.ConnectionState()
	serverConn.tlsState = &serverTlsState

	for _, addon := range proxy.Addons {
		addon.TlsEstablishedServer(connCtx)
	}

	var usedPrimary atomic.Bool
	serverConn.client = &http.Client{
		Transport: &http.Transport{
			DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if usedPrimary.CompareAndSwap(false, true) {
					return serverTlsConn, nil
				}
				return a.dialUpstreamStreamTLS(ctx, connCtx, addr)
			},
			ForceAttemptHTTP2:   true,
			DisableCompression:  true, // To get the original response from the server, set Transport.DisableCompression to true.
			MaxIdleConnsPerHost: 16,   // h2 并发流可能同时占用多条上游连接
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// 禁止自动重定向
			return http.ErrUseLastResponse
		},
	}
}

// upstreamServerName 选择上游握手用的主机名：优先客户端 ClientHello 的 SNI（国密客户端无 SNI，
// 退到 gmtls 的 ClientHello），都没有时用 CONNECT 目标。
func upstreamServerName(connCtx *ConnContext) string {
	if ch := connCtx.ClientConn.clientHello; ch != nil && strings.TrimSpace(ch.ServerName) != "" {
		return ch.ServerName
	}
	if gh := connCtx.ClientConn.gmClientHello; gh != nil && strings.TrimSpace(gh.ServerName) != "" {
		return gh.ServerName
	}
	return connCtx.targetHost
}

// stdUpstreamTLSConfig 构造与首条上游连接同口径的 TLS 配置（镜像客户端套件与版本范围）。
func (a *attacker) stdUpstreamTLSConfig(connCtx *ConnContext) *tls.Config {
	cfg := &tls.Config{
		InsecureSkipVerify: a.proxy.Opts.SslInsecure,
		KeyLogWriter:       helper.GetTlsKeyLogWriter(),
		ServerName:         upstreamServerName(connCtx),
		NextProtos:         []string{"http/1.1"}, // 上游固定 h1（同首条连接）
	}
	if ch := connCtx.ClientConn.clientHello; ch != nil {
		cfg.CipherSuites = ch.CipherSuites
		if minV, maxV, ok := tlsVersionRange(ch.SupportedVersions); ok {
			cfg.MinVersion = minV
			cfg.MaxVersion = maxV
		}
	}
	return cfg
}

// dialUpstreamStreamTLS 为 h2 的并发流新拨一条独立上游连接（标准 TLS）。
// 握手策略与 serverTlsHandshake 保持一致：先镜像客户端配置，失败后换新连接放宽到历史套件重试，
// 仍失败且配置了国密证书源时再尝试 SM2。
func (a *attacker) dialUpstreamStreamTLS(ctx context.Context, connCtx *ConnContext, addr string) (net.Conn, error) {
	proxy := a.proxy
	// Transport 的 DialTLSContext 只给 host:port，用等价 URL 复用同一套拨号/下游代理逻辑。
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: addr}}

	cfg := a.stdUpstreamTLSConfig(connCtx)
	plainConn, err := proxy.getUpstreamConn(ctx, req)
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(plainConn, cfg)
	_ = plainConn.SetDeadline(time.Now().Add(30 * time.Second))
	err = tlsConn.HandshakeContext(ctx)
	_ = plainConn.SetDeadline(time.Time{})
	if err == nil {
		return tlsConn, nil
	}
	firstErr := err
	_ = plainConn.Close()

	// 换新连接再试：第一次握手的 ClientHello 已经写进旧连接，不能复用。
	plainConn, dialErr := proxy.getUpstreamConn(ctx, req)
	if dialErr != nil {
		return nil, fmt.Errorf("%v（重试拨号失败: %v）", firstErr, dialErr)
	}
	retryCfg := &tls.Config{
		InsecureSkipVerify: proxy.Opts.SslInsecure,
		KeyLogWriter:       helper.GetTlsKeyLogWriter(),
		ServerName:         cfg.ServerName,
		NextProtos:         []string{"http/1.1"},
		CipherSuites:       legacyCipherSuites,
		MinVersion:         tls.VersionTLS10,
		MaxVersion:         tls.VersionTLS13,
	}
	tlsConn = tls.Client(plainConn, retryCfg)
	_ = plainConn.SetDeadline(time.Now().Add(30 * time.Second))
	retryErr := tlsConn.HandshakeContext(ctx)
	_ = plainConn.SetDeadline(time.Time{})
	if retryErr == nil {
		if proxy.Opts.OnTLSHandshakeRetry != nil {
			func() {
				defer func() { _ = recover() }()
				proxy.Opts.OnTLSHandshakeRetry(cfg.ServerName, firstErr)
			}()
		}
		return tlsConn, nil
	}
	_ = plainConn.Close()

	// 普通客户端访问"只支持国密"的站点：首条连接已走 SM2，后续并发流也要能走。
	if proxy.Opts.GMCert != nil {
		if gmConn, gmErr := a.dialUpstreamStreamGM(ctx, req, cfg.ServerName); gmErr == nil {
			if proxy.Opts.OnGMUpstreamFallback != nil {
				func() {
					defer func() { _ = recover() }()
					proxy.Opts.OnGMUpstreamFallback(cfg.ServerName, retryErr)
				}()
			}
			return gmConn, nil
		}
	}
	return nil, a.reportTLSHandshakeError(cfg.ServerName,
		fmt.Errorf("TLS 握手失败: %v；降级重试也失败: %v", firstErr, retryErr))
}

// dialUpstreamStreamGM 为 h2 并发流新拨一条国密（TLCP）上游连接。
func (a *attacker) dialUpstreamStreamGM(ctx context.Context, req *http.Request, serverName string) (net.Conn, error) {
	plainConn, err := a.proxy.getUpstreamConn(ctx, req)
	if err != nil {
		return nil, err
	}
	gmConn := gmtls.Client(plainConn, a.gmUpstreamConfig(serverName))
	_ = plainConn.SetDeadline(time.Now().Add(30 * time.Second))
	err = gmConn.Handshake()
	_ = plainConn.SetDeadline(time.Time{})
	if err != nil {
		_ = plainConn.Close()
		return nil, err
	}
	return gmConn, nil
}

// doWithFreshUpstream 用一条独立的上游连接重放一次请求（断连重试用）。
//
// 不复用 ServerConn.client：h2 的其它并发流可能正在用共享连接读响应，关闭/替换它
// 会连带打断那些流（用户侧仍是 ERR_CONNECTION_CLOSED）。独立连接只影响当前请求，
// 成功后响应体读完即随连接关闭（DisableKeepAlives）。
func (a *attacker) doWithFreshUpstream(ctx context.Context, connCtx *ConnContext, proxyReq *http.Request) (*http.Response, error) {
	gm := connCtx.ServerConn != nil && connCtx.ServerConn.gmTlsConn != nil
	serverName := upstreamServerName(connCtx)

	tr := &http.Transport{
		DialTLSContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			req := &http.Request{URL: &url.URL{Scheme: "https", Host: addr}}
			if gm {
				return a.dialUpstreamStreamGM(dctx, req, serverName)
			}
			return a.dialUpstreamStreamTLS(dctx, connCtx, addr)
		},
		ForceAttemptHTTP2:  false,
		DisableCompression: true,
		DisableKeepAlives:  true,
	}
	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client.Do(proxyReq)
}

// redialUpstream 丢弃当前上游连接并重新拨一条（换协议重试时必须换连接：
// 上一次握手的字节已经写进旧连接了）。
func (a *attacker) redialUpstream(ctx context.Context, connCtx *ConnContext) error {
	req := connCtx.req
	if req == nil {
		return errors.New("没有可重试的请求")
	}
	a.dropUpstreamConnCtx(connCtx)

	plainConn, err := a.proxy.getUpstreamConn(ctx, req)
	if err != nil {
		return err
	}
	serverConn := newServerConn()
	serverConn.Address = req.Host
	serverConn.Conn = &wrapServerConn{Conn: plainConn, proxy: a.proxy, connCtx: connCtx}
	connCtx.ServerConn = serverConn
	for _, addon := range a.proxy.Addons {
		addon.ServerConnected(connCtx)
	}
	return nil
}

// dropUpstreamConnCtx 关闭上游底层连接并清空 ServerConn（不触发客户端侧回调）。
func (a *attacker) dropUpstreamConnCtx(connCtx *ConnContext) {
	if connCtx == nil {
		return
	}
	sc := connCtx.ServerConn
	if sc == nil {
		return
	}
	if wsc, ok := sc.Conn.(*wrapServerConn); ok {
		if wsc.Conn != nil {
			_ = wsc.Conn.Close()
		}
		for _, addon := range a.proxy.Addons {
			addon.ServerDisconnected(connCtx)
		}
	} else if sc.Conn != nil {
		_ = sc.Conn.Close()
	}
	connCtx.ServerConn = nil
}

func (a *attacker) httpsLazyAttack(ctx context.Context, cconn net.Conn, req *http.Request) {
	connCtx := cconn.(*wrapClientConn).connCtx
	log := log.WithFields(log.Fields{
		"in":   "Proxy.attacker.httpsLazyAttack",
		"host": connCtx.ClientConn.Conn.RemoteAddr().String(),
	})

	clientTlsConn := tls.Server(cconn, &tls.Config{
		SessionTicketsDisabled: true, // 设置此值为 true ，确保每次都会调用下面的 GetConfigForClient 方法
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
			connCtx.ClientConn.clientHello = chi
			certName := chi.ServerName
			if certName == "" {
				certName = connCtx.targetHost
			}
			c, err := a.ca.GetCert(certName)
			if err != nil {
				return nil, err
			}
			clientTlsConfig := &tls.Config{
				SessionTicketsDisabled: true,
				Certificates:           []tls.Certificate{*c},
				// 2026-11-02：客户端侧优先 h2（Burp 批量连接在协商 h1 后会直接断开）；
				// 只有完全不支持 h2 的客户端才回 http/1.1。
				NextProtos:   chooseClientALPN(chi.SupportedProtos),
				CipherSuites: chi.CipherSuites, // 镜像客户端套件（兼容历史套件）
			}
			if a.proxy.Opts.OnClientHello != nil {
				a.proxy.Opts.OnClientHello(connCtx.targetHost, chi.SupportedProtos)
			}
			if minV, maxV, ok := tlsVersionRange(chi.SupportedVersions); ok {
				clientTlsConfig.MinVersion = minV
				clientTlsConfig.MaxVersion = maxV
			}
			return clientTlsConfig, nil
		},
	})
	if err := clientTlsConn.HandshakeContext(ctx); err != nil {
		cconn.Close()
		log.Error(err)
		if a.proxy.Opts.OnClientTLSHandshakeError != nil {
			a.proxy.Opts.OnClientTLSHandshakeError(connCtx.targetHost, err)
		}
		return
	}

	// will go to attacker.ServeHTTP
	a.initHttpsDialFn(req)
	a.serveConn(clientTlsConn, connCtx)
}

func (a *attacker) attack(res http.ResponseWriter, req *http.Request) {
	proxy := a.proxy

	log := log.WithFields(log.Fields{
		"in":     "Proxy.attacker.attack",
		"url":    req.URL,
		"method": req.Method,
	})

	reply := func(response *Response, body io.Reader) {
		if response.Header != nil {
			for key, value := range response.Header {
				for _, v := range value {
					res.Header().Add(key, v)
				}
			}
		}
		if response.close {
			res.Header().Set("Connection", "close")
		}
		res.WriteHeader(response.StatusCode)

		flusher, _ := res.(http.Flusher)

		copyStream := func(r io.Reader) error {
			if r == nil {
				return nil
			}

			buf := make([]byte, 32*1024)
			for {
				n, err := r.Read(buf)
				if n > 0 {
					if _, werr := res.Write(buf[:n]); werr != nil {
						return werr
					}
					flusher.Flush()
				}
				if err != nil {
					if err == io.EOF {
						return nil
					}
					return err
				}
			}
		}

		if body != nil {
			err := copyStream(body)
			if err != nil {
				logErr(log, err)
			}
		}
		if response.BodyReader != nil {
			err := copyStream(response.BodyReader)
			if err != nil {
				logErr(log, err)
			}
		}
		// BodyCaptureOnly：Body 是截断捕获前缀，真实字节已随 body 流式写出，不能重复写
		if !response.BodyCaptureOnly && len(response.Body) > 0 {
			_, err := res.Write(response.Body)
			if err != nil {
				logErr(log, err)
			}
		}
	}

	// when addons panic
	defer func() {
		if err := recover(); err != nil {
			log.Warnf("Recovered: %v\n", err)
		}
	}()

	f := newFlow()
	f.Request = newRequest(req)
	f.ConnContext = req.Context().Value(connContextKey).(*ConnContext)
	defer f.finish()

	f.ConnContext.FlowCount.Add(1)

	rawReqUrlHost := f.Request.URL.Host
	rawReqUrlScheme := f.Request.URL.Scheme

	// trigger addon event Requestheaders
	for _, addon := range proxy.Addons {
		addon.Requestheaders(f)
		if f.Response != nil {
			reply(f.Response, nil)
			return
		}
	}

	// Read request body
	var reqBody io.Reader = req.Body
	if !f.Stream {
		reqBuf, r, err := helper.ReaderToBuffer(req.Body, proxy.Opts.StreamLargeBodies)
		reqBody = r
		if err != nil {
			for _, addon := range proxy.Addons {
				addon.RequestError(f, err)
			}
			res.WriteHeader(502)
			return
		}

		if reqBuf == nil {
			log.Warnf("request body size >= %v\n", proxy.Opts.StreamLargeBodies)
			f.Stream = true
		} else {
			f.Request.Body = reqBuf

			// trigger addon event Request
			for _, addon := range proxy.Addons {
				addon.Request(f)
				if f.Response != nil {
					reply(f.Response, nil)
					return
				}
			}
			reqBody = bytes.NewReader(f.Request.Body)
		}
	}

	for _, addon := range proxy.Addons {
		reqBody = addon.StreamRequestModifier(f, reqBody)
	}

	proxyReqCtx := context.WithValue(req.Context(), proxyReqCtxKey, req)
	proxyReq, err := http.NewRequestWithContext(proxyReqCtx, f.Request.Method, f.Request.URL.String(), reqBody)
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		res.WriteHeader(502)
		return
	}

	for key, value := range f.Request.Header {
		for _, v := range value {
			proxyReq.Header.Add(key, v)
		}
	}

	useSeparateClient := f.UseSeparateClient
	if !useSeparateClient {
		if rawReqUrlHost != f.Request.URL.Host || rawReqUrlScheme != f.Request.URL.Scheme {
			useSeparateClient = true
		}
	}

	// sendUpstream 建立上游连接（必要时）并发送请求。
	//
	// 注意：ServerConn 可能在并发流里被别的请求的"断连重试"置空（dropUpstreamConn），
	// 直接解引用会 panic（h2 多流场景实测）。这里统一做 nil 检查，拿不到连接就返回
	// 明确错误（502），不再触发 recover。
	sendUpstream := func() (*http.Response, error) {
		if useSeparateClient {
			return a.client.Do(proxyReq)
		}
		if sc := f.ConnContext.ServerConn; sc != nil && sc.client != nil {
			return sc.client.Do(proxyReq)
		}
		if f.ConnContext.dialFn != nil {
			f.ConnContext.dialMu.Lock()
			// 等锁期间别的流可能已重建成功，先复查。
			if sc := f.ConnContext.ServerConn; sc != nil && sc.client != nil {
				f.ConnContext.dialMu.Unlock()
				return sc.client.Do(proxyReq)
			}
			derr := f.ConnContext.dialFn(req.Context())
			f.ConnContext.dialMu.Unlock()
			if derr != nil {
				return nil, derr
			}
			if sc := f.ConnContext.ServerConn; sc != nil && sc.client != nil {
				return sc.client.Do(proxyReq)
			}
		}
		return nil, errors.New("上游连接未建立")
	}

	var proxyRes *http.Response
	proxyRes, err = sendUpstream()
	if err != nil && !f.Stream && isUpstreamConnReset(err) {
		// 下游代理/上游在并发下主动断连（2026-11-02，用户实测：
		// `read tcp ...->129.204.154.127:7777: use of closed network connection`）。
		// 重建上游连接并把已缓冲的请求体重放一次；流式 body（无法重放）不重试。
		//
		// 2026-11-11：重放改用**独立连接**（doWithFreshUpstream），不再 drop 共享的
		// ServerConn —— h2 的其它流可能正在用那条连接读响应，drop 会把它们一起打断。
		resetReplayBody(proxyReq, f)
		if a.proxy.Opts.OnUpstreamRetry != nil {
			a.proxy.Opts.OnUpstreamRetry(f.Request.URL.String(), err)
		}
		proxyRes, err = a.doWithFreshUpstream(req.Context(), f.ConnContext, proxyReq)
	}
	if err != nil {
		logErr(log, err)
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		if strings.Contains(err.Error(), "Proxy Authentication Required") {
			httpError(res, "", http.StatusProxyAuthRequired)
			return
		}
		res.WriteHeader(502)
		return
	}

	// 只在 h1 下把"上游关闭"映射到"客户端连接也关闭"；h2 的一条客户端连接
	// 对应多条上游连接，单条流的 Connection: close 不影响整条客户端连接。
	if proxyRes.Close && f.ConnContext.ClientConn.NegotiatedProtocol != "h2" {
		f.ConnContext.closeAfterResponse = true
	}

	defer proxyRes.Body.Close()

	f.Response = &Response{
		StatusCode: proxyRes.StatusCode,
		Header:     proxyRes.Header,
		close:      proxyRes.Close,
	}

	// trigger addon event Responseheaders
	for _, addon := range proxy.Addons {
		addon.Responseheaders(f)
		if f.Response.Body != nil {
			reply(f.Response, nil)
			return
		}
	}

	// 检测是否为 SSE 响应，如果是则强制使用流式模式
	isSSE := strings.Contains(f.Response.Header.Get("Content-Type"), "text/event-stream")
	if isSSE {
		f.Stream = true
		f.SSE = newSSEData()

		// 触发 SSEStart hook
		for _, addon := range proxy.Addons {
			addon.SSEStart(f)
		}

		log.Debugf("SSE stream detected for %s", f.Request.URL.String())
	}

	// Read response body
	// 2026-11-12（PATCH.md #9）：响应侧捕获缓冲上限与请求侧 StreamLargeBodies 解耦——
	// 浏览器文件下载走响应方向，旧实现沿用 5MB 阈值：浏览器要等前 5MB 从上游到达才有
	// 任何字节，慢链路上"点了下载没反应"像卡死。现在超过 ResponseCaptureLimit（默认 1MB）
	// 立即转流式转发（浏览器马上开始接收），已读前缀经 OnResponseStreamed 交给业务侧做
	// 「截断捕获」；流式响应不触发 Addon.Response（流式 body 无法整体修改/拦截）。
	var resBody io.Reader = proxyRes.Body
	if !f.Stream {
		resBuf, streamR, err := helper.ReaderToBufferCapped(proxyRes.Body, proxy.Opts.ResponseCaptureLimit)
		if err != nil {
			for _, addon := range proxy.Addons {
				addon.RequestError(f, err)
			}
			res.WriteHeader(502)
			return
		}
		if streamR != nil {
			// 超过响应捕获上限：流式转发。前缀保留在 f.Response.Body 仅供捕获
			//（BodyCaptureOnly=true：reply 只转发 streamR，不再写 Body，避免前缀重复输出）
			log.Warnf("response body size >= %v, streaming to client\n", proxy.Opts.ResponseCaptureLimit)
			f.Stream = true
			f.Response.Body = resBuf
			f.Response.BodyCaptureOnly = true
			resBody = streamR
			if proxy.Opts.OnResponseStreamed != nil {
				proxy.Opts.OnResponseStreamed(f, resBuf)
			}
		} else {
			f.Response.Body = resBuf

			// trigger addon event Response
			for _, addon := range proxy.Addons {
				addon.Response(f)
			}
			resBody = nil // 全量缓冲：reply 写 response.Body（不重复走流式拷贝）
		}
	}

	// 如果是 SSE，包装 reader 以实时解析事件
	if isSSE {
		resBody = newSSEReader(f, resBody)
	}

	for _, addon := range proxy.Addons {
		resBody = addon.StreamResponseModifier(f, resBody)
	}

	reply(f.Response, resBody)
}

// looksLikeHTTP1RequestLine 判断首行是否是合法的 HTTP/1.x 请求行：
// `METHOD SP TARGET SP HTTP/1.0|1.1`（METHOD 只含可见 ASCII 字母）。
func looksLikeHTTP1RequestLine(line string) bool {
	if line == "" {
		return false
	}
	parts := strings.SplitN(line, " ", 3)
	if len(parts) != 3 {
		return false
	}
	if !strings.HasPrefix(parts[2], "HTTP/1.") {
		return false
	}
	if parts[1] == "" {
		return false
	}
	for _, r := range parts[0] {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
