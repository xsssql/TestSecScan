package proxy

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"sync"

	"github.com/lqqyt2423/go-mitmproxy/internal/helper"
	log "github.com/sirupsen/logrus"
)

// wrap tcpListener for remote client
type wrapListener struct {
	net.Listener
	proxy *Proxy
}

func (l *wrapListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	proxy := l.proxy
	wc := newWrapClientConn(c, proxy)
	connCtx := newConnContext(wc, proxy)
	wc.connCtx = connCtx

	for _, addon := range proxy.Addons {
		addon.ClientConnected(connCtx.ClientConn)
	}

	return wc, nil
}

// wrap tcpConn for remote client
type wrapClientConn struct {
	net.Conn
	r       *bufio.Reader
	proxy   *Proxy
	connCtx *ConnContext

	closeMu   sync.Mutex
	closed    bool
	closeErr  error
	closeChan chan struct{}
}

func newWrapClientConn(c net.Conn, proxy *Proxy) *wrapClientConn {
	return &wrapClientConn{
		Conn:      c,
		r:         bufio.NewReader(c),
		proxy:     proxy,
		closeChan: make(chan struct{}),
	}
}

func (c *wrapClientConn) Peek(n int) ([]byte, error) {
	return c.r.Peek(n)
}

func (c *wrapClientConn) PeekBuffered() ([]byte, error) {
	return c.r.Peek(c.r.Buffered())
}

func (c *wrapClientConn) Read(data []byte) (int, error) {
	return c.r.Read(data)
}

// prepend 把 http.Server 在 Hijack 时已预读的客户端字节放回读取路径最前面。
//
// 只应在 Hijack 之后、其它 goroutine 读取该连接之前调用（establishConnection 内）。
// 用替换 bufio.Reader 的方式而不是维护独立前缀缓冲：Peek/PeekBuffered/Read 三个入口
// 都自动看到这批字节，语义与"从未被 http.Server 读走"完全一致。
func (c *wrapClientConn) prepend(b []byte) {
	if len(b) == 0 {
		return
	}
	prefix := append([]byte(nil), b...)
	old := c.r
	c.r = bufio.NewReader(io.MultiReader(bytes.NewReader(prefix), old))
}

func (c *wrapClientConn) Close() error {
	c.closeMu.Lock()
	if c.closed {
		c.closeMu.Unlock()
		return c.closeErr
	}
	log.Debugln("in wrapClientConn close", c.connCtx.ClientConn.Conn.RemoteAddr())

	c.closed = true
	c.closeErr = c.Conn.Close()
	c.closeMu.Unlock()
	close(c.closeChan)

	for _, addon := range c.proxy.Addons {
		addon.ClientDisconnected(c.connCtx.ClientConn)
	}

	if c.connCtx.ServerConn != nil && c.connCtx.ServerConn.Conn != nil {
		c.connCtx.ServerConn.Conn.Close()
	}

	return c.closeErr
}

// wrap tcpConn for remote server
type wrapServerConn struct {
	net.Conn
	proxy   *Proxy
	connCtx *ConnContext

	closeMu  sync.Mutex
	closed   bool
	closeErr error
}

func (c *wrapServerConn) Close() error {
	c.closeMu.Lock()
	if c.closed {
		c.closeMu.Unlock()
		return c.closeErr
	}
	log.Debugln("in wrapServerConn close", c.connCtx.ClientConn.Conn.RemoteAddr())

	c.closed = true
	c.closeErr = c.Conn.Close()
	c.closeMu.Unlock()

	for _, addon := range c.proxy.Addons {
		addon.ServerDisconnected(c.connCtx)
	}

	if !c.connCtx.ClientConn.Tls {
		c.connCtx.ClientConn.Conn.(*wrapClientConn).Conn.(*net.TCPConn).CloseRead()
	} else {
		// if keep-alive connection close
		//
		// h2（2026-11-11）：一条客户端连接对应多条上游连接（并发流各拨一条），
		// 任何一条上游连接的关闭（空闲超时 / 上游 Connection: close）都不能连带关闭
		// 客户端 h2 连接，否则会打断其它并发流（浏览器表现为资源 ERR_CONNECTION_CLOSED）。
		if c.connCtx.ClientConn.NegotiatedProtocol != "h2" && !c.connCtx.closeAfterResponse {
			c.connCtx.ClientConn.Conn.Close()
		}
	}

	return c.closeErr
}

type entry struct {
	proxy  *Proxy
	server *http.Server
}

func newEntry(proxy *Proxy) *entry {
	e := &entry{proxy: proxy}
	e.server = &http.Server{
		Addr:    proxy.Opts.Addr,
		Handler: e,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, connContextKey, c.(*wrapClientConn).connCtx)
		},
	}
	return e
}

func (e *entry) start() error {
	addr := e.server.Addr
	if addr == "" {
		addr = ":http"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	log.Infof("Proxy start listen at %v\n", e.server.Addr)
	if e.proxy.Opts != nil && e.proxy.Opts.OnListening != nil {
		// 监听已建立：通知业务侧"可以开始收流量了"（见 Options.OnListening 说明）
		e.proxy.Opts.OnListening(ln.Addr().String())
	}
	pln := &wrapListener{
		Listener: ln,
		proxy:    e.proxy,
	}
	return e.server.Serve(pln)
}

func (e *entry) close() error {
	return e.server.Close()
}

func (e *entry) shutdown(ctx context.Context) error {
	return e.server.Shutdown(ctx)
}

func (e *entry) ServeHTTP(res http.ResponseWriter, req *http.Request) {
	proxy := e.proxy

	log := log.WithFields(log.Fields{
		"in":   "Proxy.entry.ServeHTTP",
		"host": req.Host,
	})
	// Add entry proxy authentication
	if e.proxy.authProxy != nil {
		b, err := e.proxy.authProxy(res, req)
		if !b {
			log.Errorf("Proxy authentication failed: %s", err.Error())
			httpError(res, "", http.StatusProxyAuthRequired)
			return
		}
	}
	// proxy via connect tunnel
	if req.Method == "CONNECT" {
		e.handleConnect(res, req)
		return
	}

	if !req.URL.IsAbs() || req.URL.Host == "" {
		res = helper.NewResponseCheck(res)
		for _, addon := range proxy.Addons {
			addon.AccessProxyServer(req, res)
		}
		if res, ok := res.(*helper.ResponseCheck); ok {
			if !res.Wrote {
				res.WriteHeader(400)
				io.WriteString(res, "此为代理服务器，不能直接发起请求")
			}
		}
		return
	}

	// WebSocket 升级握手（明文 ws://）：必须走透传通道，不能交给 attack()——
	// Go Transport 收到 101 后把连接当响应体返回，读 body 永远不结束
	//（2026-12-27，见 websocket.go handlePlain）
	if isWebSocketUpgrade(req) {
		if err := proxy.webSocketHandler.handlePlain(res, req); err != nil {
			log.Errorf("WebSocket handle error: %v", err)
		}
		return
	}

	// http proxy
	proxy.attacker.initHttpDialFn(req)
	proxy.attacker.attack(res, req)
}

func (e *entry) handleConnect(res http.ResponseWriter, req *http.Request) {
	proxy := e.proxy

	log := log.WithFields(log.Fields{
		"in":   "Proxy.entry.handleConnect",
		"host": req.Host,
	})

	shouldIntercept := proxy.shouldIntercept == nil || proxy.shouldIntercept(req)
	f := newFlow()
	f.Request = newRequest(req)
	f.ConnContext = req.Context().Value(connContextKey).(*ConnContext)
	f.ConnContext.Intercept = shouldIntercept
	// 记录 CONNECT 目标主机：客户端是 IP 字面量时不会发 SNI，届时用它签发叶子证书。
	f.ConnContext.targetHost = hostWithoutPort(req.Host)
	defer f.finish()

	// trigger addon event Requestheaders
	for _, addon := range proxy.Addons {
		addon.Requestheaders(f)
	}

	if !shouldIntercept {
		log.Debugf("begin transpond %v", req.Host)
		e.directTransfer(res, req, f)
		return
	}

	if f.ConnContext.ClientConn.UpstreamCert {
		e.httpsDialFirstAttack(res, req, f)
		return
	}

	log.Debugf("begin intercept %v", req.Host)
	e.httpsDialLazyAttack(res, req, f)
}

func (e *entry) establishConnection(res http.ResponseWriter, f *Flow) (net.Conn, error) {
	cconn, brw, err := res.(http.Hijacker).Hijack()
	if err != nil {
		for _, addon := range e.proxy.Addons {
			addon.HTTPConnectError(f, err)
		}
		res.WriteHeader(502)
		return nil, err
	}
	_, err = io.WriteString(cconn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	if err != nil {
		cconn.Close()
		for _, addon := range e.proxy.Addons {
			addon.HTTPConnectError(f, err)
		}
		return nil, err
	}

	// 关键修复（2026-11-02）：Hijack 返回的 brw.Reader 里可能已经有客户端预读字节
	// （典型：CONNECT 之后紧跟的 TLS ClientHello）。旧实现把它丢掉，内层 TLS 服务端
	// 永远等不到 ClientHello、客户端等不到 ServerHello，握手超时后主动 RST——
	// 表现为 CONNECT 都拿到 200 Connection Established，但没有一个 HTTP 请求进入抓包。
	// 高并发时客户端数据更容易与 CONNECT 落在同一读缓冲里，因此批量重放必现、单请求正常。
	if wcc, ok := cconn.(*wrapClientConn); ok {
		if n := brw.Reader.Buffered(); n > 0 {
			if b, perr := brw.Reader.Peek(n); perr == nil {
				wcc.prepend(b)
			}
		}
	}

	f.Response = &Response{
		StatusCode: 200,
		Header:     make(http.Header),
	}

	// trigger addon event Responseheaders
	for _, addon := range e.proxy.Addons {
		addon.Responseheaders(f)
	}

	return cconn, nil
}

func (e *entry) directTransfer(res http.ResponseWriter, req *http.Request, f *Flow) {
	proxy := e.proxy
	log := log.WithFields(log.Fields{
		"in":   "Proxy.entry.directTransfer",
		"host": req.Host,
	})

	conn, err := proxy.getUpstreamConn(req.Context(), req)
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.HTTPConnectError(f, err)
		}
		res.WriteHeader(502)
		return
	}
	defer conn.Close()

	cconn, err := e.establishConnection(res, f)
	if err != nil {
		return
	}
	defer cconn.Close()

	transfer(log, conn, cconn)
}

func (e *entry) httpsDialFirstAttack(res http.ResponseWriter, req *http.Request, f *Flow) {
	proxy := e.proxy
	log := log.WithFields(log.Fields{
		"in":   "Proxy.entry.httpsDialFirstAttack",
		"host": req.Host,
	})

	conn, err := proxy.attacker.httpsDial(req.Context(), req)
	if err != nil {
		// 下游代理/上游在批量并发下主动断连（2026-11-02，用户实测
		// `read tcp ...->129.204.154.127:7777: use of closed network connection`）：
		// 重建连接重试一次，而不是直接 502（旧实现无重试，整批请求失败）。
		if isUpstreamConnReset(err) {
			if proxy.Opts.OnUpstreamRetry != nil {
				proxy.Opts.OnUpstreamRetry(req.Host, err)
			}
			conn, err = proxy.attacker.httpsDial(req.Context(), req)
		}
	}
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.HTTPConnectError(f, err)
		}
		res.WriteHeader(502)
		return
	}

	cconn, err := e.establishConnection(res, f)
	if err != nil {
		conn.Close()
		return
	}

	isTLS, isGM, err := detectTLSKind(cconn.(*wrapClientConn))
	if err != nil {
		cconn.Close()
		conn.Close()
		log.Error(err)
		return
	}

	if isTLS {
		f.ConnContext.ClientConn.Tls = true
		f.ConnContext.ClientConn.GM = isGM
		if isGM {
			// 国密 TLCP：与普通 TLS 共用同一监听端口，按 ClientHello 自动分流
			proxy.attacker.httpsGMTlsDial(req.Context(), cconn, conn)
		} else {
			proxy.attacker.httpsTlsDial(req.Context(), cconn, conn)
		}
		return
	}

	wsPeek, err := cconn.(*wrapClientConn).PeekBuffered()
	if err == io.EOF {
		err = nil
	}
	if err != nil {
		cconn.Close()
		conn.Close()
		log.Error(err)
		return
	}

	if helper.IsWebSocket(wsPeek) {
		err = proxy.webSocketHandler.handle(conn, cconn, f)
		if err != nil {
			log.Errorf("WebSocket handle error: %v", err)
			cconn.Close()
			conn.Close()
		}
		return
	}

	transfer(log, conn, cconn)
	cconn.Close()
	conn.Close()
}

func (e *entry) httpsDialLazyAttack(res http.ResponseWriter, req *http.Request, f *Flow) {
	proxy := e.proxy
	log := log.WithFields(log.Fields{
		"in":   "Proxy.entry.httpsDialLazyAttack",
		"host": req.Host,
	})

	cconn, err := e.establishConnection(res, f)
	if err != nil {
		log.Error(err)
		return
	}

	isTLS, isGM, err := detectTLSKind(cconn.(*wrapClientConn))
	if err != nil {
		cconn.Close()
		log.Error(err)
		return
	}

	if isTLS {
		f.ConnContext.ClientConn.Tls = true
		f.ConnContext.ClientConn.GM = isGM
		if isGM {
			proxy.attacker.httpsLazyGMAttack(req.Context(), cconn, req)
		} else {
			proxy.attacker.httpsLazyAttack(req.Context(), cconn, req)
		}
		return
	}

	wsPeek, err := cconn.(*wrapClientConn).PeekBuffered()
	if err == io.EOF {
		err = nil
	}
	if err != nil {
		cconn.Close()
		log.Error(err)
		return
	}

	if helper.IsWebSocket(wsPeek) {
		conn, err := proxy.attacker.httpsDial(req.Context(), req)
		if err != nil {
			cconn.Close()
			log.Error(err)
			return
		}
		err = proxy.webSocketHandler.handle(conn, cconn, f)
		if err != nil {
			log.Errorf("WebSocket handle error: %v", err)
			cconn.Close()
			conn.Close()
		}
		return
	}

	conn, err := proxy.attacker.httpsDial(req.Context(), req)
	if err != nil {
		cconn.Close()
		log.Error(err)
		return
	}
	transfer(log, conn, cconn)
	conn.Close()
	cconn.Close()
}

// detectTLSKind 判断 CONNECT 隧道内客户端首个记录是普通 TLS 还是国密 TLCP。
//
// 两者记录类型都是 0x16；区别在 ClientHello.client_version（记录头后第 10、11 字节）：
// 普通 TLS 是 0x0301~0x0303，国密 TLCP 是 0x0101（GM/T 0024-2014）。
// helper.IsTls 只接受记录层版本 0x03，因此国密必须在这里单独识别。
func detectTLSKind(cconn *wrapClientConn) (isTLS, isGM bool, err error) {
	head, err := cconn.Peek(3)
	if err != nil {
		return false, false, err
	}
	if head[0] != 0x16 {
		return false, false, nil
	}

	// TLS 记录头 5 + 握手头 4 + client_version 2 = 11 字节，ClientHello 必然不少于这个长度
	if full, ferr := cconn.Peek(11); ferr == nil && isGMTLSClientHello(full) {
		return true, true, nil
	}
	if helper.IsTls(head) {
		return true, false, nil
	}
	return false, false, nil
}
