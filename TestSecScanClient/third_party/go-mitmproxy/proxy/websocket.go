package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
	"github.com/tjfoc/gmsm/gmtls"
)

// webSocketConn 一条仍在转发中的 WebSocket 连接（登记在 Proxy.webSocketConns）。
// 只保存客户端侧连接：关闭它会触发双向转发 goroutine 退出，服务端侧由 forwardMessages
// 的 defer 一并关闭，最终照常触发 WebSocketEnd 回调。
type webSocketConn struct {
	client *websocket.Conn
}

// registerWebSocketConn 登记在用的 WebSocket 连接（Flow.Id -> 连接）。
func (proxy *Proxy) registerWebSocketConn(flowID string, client *websocket.Conn) {
	if flowID == "" || client == nil {
		return
	}
	proxy.webSocketConns.Store(flowID, &webSocketConn{client: client})
}

// unregisterWebSocketConn 连接结束后注销。
func (proxy *Proxy) unregisterWebSocketConn(flowID string) {
	if flowID == "" {
		return
	}
	proxy.webSocketConns.Delete(flowID)
}

// CloseWebSocket 主动关闭指定 Flow 的 WebSocket 连接（GUI「扫描URL > WebSocket > 主动断开」）。
//
// 先发 Close(1000) 让客户端收到正常关闭帧（多数 App 会按"服务端主动断开"走重连逻辑），
// 再关闭底层连接；双向转发 goroutine 随即退出并触发 WebSocketEnd（GUI 会看到关闭记录）。
func (proxy *Proxy) CloseWebSocket(flowID string) error {
	flowID = strings.TrimSpace(flowID)
	if flowID == "" {
		return fmt.Errorf("websocket flow id is empty")
	}
	v, ok := proxy.webSocketConns.Load(flowID)
	if !ok {
		return fmt.Errorf("websocket connection %s not found (already closed)", flowID)
	}
	c := v.(*webSocketConn)
	if c.client == nil {
		return fmt.Errorf("websocket connection %s is nil", flowID)
	}
	_ = c.client.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(time.Second),
	)
	return c.client.Close()
}

var wsHandshakeHeaders = map[string]struct{}{
	"Upgrade":                  {},
	"Connection":               {},
	"Sec-Websocket-Key":        {},
	"Sec-Websocket-Version":    {},
	"Sec-Websocket-Extensions": {},
	"Sec-Websocket-Protocol":   {},
}

func cloneHeaderWithoutWSHandshake(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, vals := range h {
		if _, skip := wsHandshakeHeaders[http.CanonicalHeaderKey(k)]; skip {
			continue
		}
		if strings.EqualFold(k, "Host") {
			continue
		}
		cloned := make([]string, len(vals))
		copy(cloned, vals)
		out[k] = cloned
	}
	return out
}

type webSocketHandler struct {
	proxy *Proxy
}

func newWebSocketHandler(proxy *Proxy) *webSocketHandler {
	return &webSocketHandler{proxy: proxy}
}

// connResponseWriter 自定义 ResponseWriter，包装 net.Conn
// 用于让 websocket.Upgrader 能够升级连接
type connResponseWriter struct {
	conn        net.Conn
	header      http.Header
	statusCode  int
	wroteHeader bool
}

func newConnResponseWriter(conn net.Conn) *connResponseWriter {
	return &connResponseWriter{
		conn:   conn,
		header: make(http.Header),
	}
}

func (w *connResponseWriter) Header() http.Header {
	return w.header
}

func (w *connResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.conn.Write(data)
}

func (w *connResponseWriter) WriteHeader(statusCode int) {
	w.wroteHeader = true
	w.statusCode = statusCode
}

// Hijack 劫持连接，返回底层的 net.Conn 和 bufio.ReadWriter
// websocket.Upgrader.Upgrade() 需要调用这个方法
func (w *connResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	buf := bufio.NewReadWriter(bufio.NewReader(w.conn), bufio.NewWriter(w.conn))
	return w.conn, buf, nil
}

// handle 处理 WebSocket 连接
// serverConn: 与服务器的连接（已经建立 TCP 连接）
// clientConn: 与客户端的连接（已经完成 CONNECT，客户端发送了 WebSocket 握手请求）
func (h *webSocketHandler) handle(serverConn, clientConn net.Conn, f *Flow) error {
	// 步骤 1: 读取客户端握手请求
	buf := bufio.NewReader(clientConn)
	clientReq, err := http.ReadRequest(buf)
	if err != nil {
		log.Errorf("Failed to read client handshake: %v", err)
		return err
	}

	log.Debugf("Client WebSocket handshake: %s %s", clientReq.Method, clientReq.URL.Path)

	// 步骤 2: 使用 Dialer 连接到服务器
	// 2026-11-03：子协议必须原样带到上游，并在 101 里回显给客户端。
	// 旧实现把 Sec-WebSocket-Protocol 当握手头一并丢弃：App 请求 binary/json 等子协议时，
	// 上游收到的是"无子协议"握手，客户端收到的 101 也不含子协议；严格校验的客户端
	// （Java-WebSocket / 部分 OkHttp 封装）会在 101 后立即断开，表现为"WebSocket 连接已关闭"。
	dialer := &websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			return serverConn, nil
		},
		Subprotocols: websocket.Subprotocols(clientReq),
		// 使用已有的连接，不需要重新拨号
		HandshakeTimeout: 0,
	}

	serverURL := "ws://" + clientReq.Host + clientReq.URL.RequestURI()
	log.Debugf("Connecting to server: %s", serverURL)

	// Dialer 会自动添加所有必需的 WebSocket 握手头
	// 我们不传递 clientReq.Header，避免重复头的错误
	serverWS, _, err := dialer.Dial(serverURL, nil)
	if err != nil {
		log.Errorf("Failed to dial server: %v", err)
		return err
	}
	defer serverWS.Close()

	log.Debugf("Server WebSocket connected, subprotocol: %s", serverWS.Subprotocol())

	// 步骤 3: 使用 Upgrader 升级客户端连接
	respWriter := newConnResponseWriter(clientConn)

	upgrader := &websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return true // 代理模式下总是允许
		},
	}

	var respHeader http.Header
	if proto := serverWS.Subprotocol(); proto != "" {
		respHeader = http.Header{"Sec-Websocket-Protocol": {proto}}
	}
	clientWS, err := upgrader.Upgrade(respWriter, clientReq, respHeader)
	if err != nil {
		log.Errorf("Failed to upgrade client connection: %v", err)
		return err
	}
	defer clientWS.Close()

	log.Debugf("Client WebSocket upgraded successfully")

	wsData := newWebSocketData()
	f.WebSocket = wsData

	// 登记为可主动断开的连接（GUI「扫描URL > WebSocket > 主动断开」）
	flowID := f.Id.String()
	h.proxy.registerWebSocketConn(flowID, clientWS)
	defer h.proxy.unregisterWebSocketConn(flowID)

	for _, addon := range h.proxy.Addons {
		addon.WebSocketStart(f)
	}

	// 步骤 4: 双向转发消息
	return h.forwardMessages(clientWS, serverWS, f)
}

// forwardMessages 双向转发 WebSocket 消息
func (h *webSocketHandler) forwardMessages(clientWS, serverWS *websocket.Conn, f *Flow) error {
	defer func() {
		for _, addon := range h.proxy.Addons {
			addon.WebSocketEnd(f)
		}
	}()

	errChan := make(chan error, 2)

	// 客户端 -> 服务器
	go func() {
		defer func() {
			// 优雅关闭服务器连接
			serverWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			serverWS.Close()
		}()

		for {
			msgType, msg, err := clientWS.ReadMessage()
			if err != nil {
				// 判断是否是正常的关闭
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					errChan <- nil // 正常关闭，不返回错误
					return
				}
				errChan <- err
				return
			}

			f.WebSocket.addMessage(msgType, msg, true)
			for _, addon := range h.proxy.Addons {
				addon.WebSocketMessage(f)
			}

			if err := serverWS.WriteMessage(msgType, msg); err != nil {
				log.Errorf("Client -> Server: Write error: %v", err)
				errChan <- err
				return
			}
		}
	}()

	// 服务器 -> 客户端
	go func() {
		defer func() {
			// 优雅关闭客户端连接
			clientWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			clientWS.Close()
		}()

		for {
			msgType, msg, err := serverWS.ReadMessage()
			if err != nil {
				// 判断是否是正常的关闭
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					errChan <- nil // 正常关闭，不返回错误
					return
				}
				errChan <- err
				return
			}

			f.WebSocket.addMessage(msgType, msg, false)
			for _, addon := range h.proxy.Addons {
				addon.WebSocketMessage(f)
			}

			if err := clientWS.WriteMessage(msgType, msg); err != nil {
				log.Errorf("Server -> Client: Write error: %v", err)
				errChan <- err
				return
			}
		}
	}()

	// 等待任一方向出错或关闭
	err := <-errChan
	// 如果是正常关闭（nil），返回 nil
	return err
}

func (h *webSocketHandler) handleWSS(res http.ResponseWriter, req *http.Request) error {
	// 修复 WebSocket URL，确保包含完整的 scheme 和 host
	serverURL := "wss://" + req.Host + req.URL.RequestURI()
	log.Debugf("Connecting to WSS server: %s", serverURL)
	if parsedURL, err := url.Parse(serverURL); err == nil {
		req.URL = parsedURL
	}

	connCtx := req.Context().Value(connContextKey).(*ConnContext)

	upstreamHeader := cloneHeaderWithoutWSHandshake(req.Header)

	// 步骤 1: 取得上游连接。
	//
	// 2026-11-03：优先复用 CONNECT 阶段已建立的上游 TLS 连接（见 reuseUpstreamTLSConn）。
	// 旧实现无条件重开一条：默认路径（httpsDialFirstAttack）在客户端 CONNECT 时已经向下游代理
	// CONNECT + TLS 到目标，这里又做一遍。用户现场下游代理到目标一次建连约 1.1s，两次合计
	// 约 2.2s；SDK 的建连看门狗是 3s（`JS_UI-szsi` 的 `setTimeout(...,3E3)`），余量已不足 1s。
	var serverWS *websocket.Conn
	var err error
	if reused := h.reuseUpstreamTLSConn(connCtx); reused != nil {
		dialer := &websocket.Dialer{
			NetDial: func(network, addr string) (net.Conn, error) {
				return reused, nil
			},
			Subprotocols: websocket.Subprotocols(req),
		}
		// 复用连接上已经是 TLS，直接按 ws:// 发握手（不能再套一层 TLS）。
		wsURL := "ws://" + req.Host + req.URL.RequestURI()
		log.Debugf("Reusing upstream TLS conn for WSS: %s", wsURL)
		serverWS, _, err = dialer.Dial(wsURL, upstreamHeader)
		if err != nil {
			log.Errorf("Failed to dial WSS server (reused conn): %v", err)
			// 借用的上游连接已被 gorilla 关闭，本客户端连接上的 HTTP Transport 也随之失效；
			// 明确让客户端复用不了这条连接（否则后续请求会打在已关闭的上游 conn 上）。
			res.Header().Set("Connection", "close")
			res.WriteHeader(http.StatusBadGateway)
			return err
		}
	} else {
		plainConn, derr := h.proxy.getUpstreamConn(req.Context(), req)
		if derr != nil {
			log.Errorf("Failed to get upstream connection: %v", derr)
			res.Header().Set("Connection", "close")
			res.WriteHeader(http.StatusBadGateway)
			return derr
		}

		// 步骤 2: 创建并初始化 ServerConn
		serverConn := newServerConn()
		serverConn.Address = req.Host
		serverConn.Conn = &wrapServerConn{
			Conn:    plainConn,
			proxy:   h.proxy,
			connCtx: connCtx,
		}
		connCtx.ServerConn = serverConn

		// 步骤 3: 调用 addon 的 ServerConnected 回调
		for _, addon := range connCtx.proxy.Addons {
			addon.ServerConnected(connCtx)
		}

		// 步骤 4: 创建 Dialer，使用自定义 NetDial
		// 2026-11-03：透传客户端请求的子协议（见 handle 里的同款说明）。
		dialer := &websocket.Dialer{
			NetDial: func(network, addr string) (net.Conn, error) {
				return serverConn.Conn, nil
			},
			Subprotocols: websocket.Subprotocols(req),
		}
		if connCtx.ClientConn.GM {
			// 国密站点的 WSS：gorilla 的 TLSClientConfig 只走 crypto/tls，
			// 这里用 NetDialTLSContext 换成 gmtls 的国密握手。
			dialer.NetDialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				gmConn := gmtls.Client(serverConn.Conn, h.proxy.attacker.gmUpstreamConfig(hostWithoutPort(req.Host)))
				_ = serverConn.Conn.SetDeadline(time.Now().Add(30 * time.Second))
				herr := gmConn.Handshake()
				_ = serverConn.Conn.SetDeadline(time.Time{})
				if herr != nil {
					return nil, herr
				}
				return gmConn, nil
			}
		} else {
			dialer.TLSClientConfig = &tls.Config{
				InsecureSkipVerify: h.proxy.Opts.SslInsecure,
			}
		}

		serverWS, _, err = dialer.Dial(serverURL, upstreamHeader)
		if err != nil {
			log.Errorf("Failed to dial WSS server: %v", err)
			res.WriteHeader(http.StatusBadGateway)
			return err
		}
	}
	defer serverWS.Close()

	upgrader := &websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return true // 代理模式下总是允许
		},
	}

	// 上游协商出的子协议必须回显到给客户端的 101 响应里，否则严格校验的客户端
	// 会在 101 后立即断开（现象：GUI WebSocket 页只看得到"WebSocket 连接已关闭"）。
	var respHeader http.Header
	if proto := serverWS.Subprotocol(); proto != "" {
		respHeader = http.Header{"Sec-Websocket-Protocol": {proto}}
		log.Debugf("WSS subprotocol negotiated: %s", proto)
	}
	clientWS, err := upgrader.Upgrade(res, req, respHeader)
	if err != nil {
		log.Errorf("Failed to upgrade client connection: %v", err)
		return err
	}
	defer clientWS.Close()

	log.Debugf("Client WSS upgraded successfully")

	wsData := newWebSocketData()
	f := newFlow()
	f.Request = newRequest(req)
	f.ConnContext = connCtx
	f.WebSocket = wsData
	defer f.finish()

	// 登记为可主动断开的连接（GUI「扫描URL > WebSocket > 主动断开」）
	flowID := f.Id.String()
	h.proxy.registerWebSocketConn(flowID, clientWS)
	defer h.proxy.unregisterWebSocketConn(flowID)

	for _, addon := range h.proxy.Addons {
		addon.WebSocketStart(f)
	}

	// 双向转发消息
	return h.forwardMessages(clientWS, serverWS, f)
}

// reuseUpstreamTLSConn 返回本次 WebSocket 握手可以借用的上游 TLS 连接。
//
// 默认路径 httpsDialFirstAttack 在客户端发 CONNECT 时就已经向下游代理 CONNECT 并完成
// 与目标的 TLS 握手（serverConn.tlsConn）。WebSocket 是这条客户端连接上的第一个请求时，
// 该连接尚未被 http.Transport 使用，可以直接用来发 Upgrade 请求，省掉一次
// CONNECT+TCP+TLS（现场约 1.1s，SDK 的 3s 建连看门狗只剩不到 1s 余量）。
//
// 约束：
//   - tlsConn / tlsState 必须都已建立（lazy 路径此时还没建连，走原来的新拨号分支）；
//   - FlowCount==1：ServeHTTP 已为当前 WebSocket 请求 +1，说明此前没有 HTTP 请求，
//     Transport 没有接管这条连接；有历史请求时保守地重新拨号；
//   - CONNECT 目标与本次请求 Host 一致。
func (h *webSocketHandler) reuseUpstreamTLSConn(connCtx *ConnContext) net.Conn {
	if connCtx == nil || connCtx.ServerConn == nil {
		return nil
	}
	sc := connCtx.ServerConn
	if sc.upstreamTLSConn() == nil || sc.TlsState() == nil {
		return nil
	}
	if connCtx.FlowCount.Load() != 1 {
		return nil
	}
	if !strings.EqualFold(hostWithoutPort(sc.Address), hostWithoutPort(connCtx.targetHost)) {
		return nil
	}
	return &reusedUpstreamTLSConn{
		Conn:    sc.upstreamTLSConn(),
		proxy:   h.proxy,
		connCtx: connCtx,
	}
}

// reusedUpstreamTLSConn 包装借用的上游 TLS 连接：关闭时只关上游，并补发
// ServerDisconnected（与 wrapServerConn.Close 的语义对齐，但不关闭客户端连接，
// 这样握手失败时还能给客户端回 502）。
type reusedUpstreamTLSConn struct {
	net.Conn
	proxy   *Proxy
	connCtx *ConnContext
	once    sync.Once
}

func (c *reusedUpstreamTLSConn) Close() error {
	var err error
	c.once.Do(func() {
		err = c.Conn.Close()
		if c.proxy != nil {
			for _, addon := range c.proxy.Addons {
				addon.ServerDisconnected(c.connCtx)
			}
		}
	})
	return err
}
