package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
	"github.com/tjfoc/gmsm/gmtls"
)

// webSocketConn 一条仍在转发中的 WebSocket 连接（登记在 Proxy.webSocketConns）。
// 关闭它会触发双向转发 goroutine 退出，最终照常触发 WebSocketEnd 回调。
type webSocketConn struct {
	closeFn func()
}

// registerWebSocketConn 登记在用的 WebSocket 连接（Flow.Id -> 连接）。
func (proxy *Proxy) registerWebSocketConn(flowID string, closeFn func()) {
	if flowID == "" || closeFn == nil {
		return
	}
	proxy.webSocketConns.Store(flowID, &webSocketConn{closeFn: closeFn})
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
	if c.closeFn == nil {
		return fmt.Errorf("websocket connection %s is nil", flowID)
	}
	c.closeFn()
	return nil
}

// ── 升级请求识别 ───────────────────────────────────────────────────────────

// isWebSocketUpgrade 判断请求是否为 WebSocket 升级握手。
// Connection / Upgrade 是逗号分隔的 token 列表（RFC 9110 §7.6.1），
// `Connection: keep-alive, Upgrade` 这种写法用整串 EqualFold 会漏判。
func isWebSocketUpgrade(req *http.Request) bool {
	return headerValuesContainToken(req.Header.Values("Connection"), "upgrade") &&
		headerValuesContainToken(req.Header.Values("Upgrade"), "websocket")
}

func headerValuesContainToken(values []string, token string) bool {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// normalizeWebSocketScheme 把请求行里的 ws:// / wss:// 归一成 http:// / https://。
// 经 HTTP 代理发的 absolute-form 握手两种写法都有（浏览器写 ws://，OkHttp 写 http://）；
// 上游拨号与业务侧取域名都按 http 语义处理。
func normalizeWebSocketScheme(req *http.Request) {
	if req == nil || req.URL == nil {
		return
	}
	switch strings.ToLower(req.URL.Scheme) {
	case "ws":
		req.URL.Scheme = "http"
	case "wss":
		req.URL.Scheme = "https"
	}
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

// ── 握手：原始字节透传（明文代理入口 + CONNECT 隧道内握手共用）──────────────

// websocketHandshakeTimeout 等上游握手响应的上限；超时按失败处理，不让连接一直挂着。
const websocketHandshakeTimeout = 30 * time.Second

// handlePlain 处理**明文 HTTP 代理入口**（非 CONNECT 隧道）上的 WebSocket 升级请求。
//
// 2026-12-27：此前这类请求无条件走普通 attack()，由 Go Transport 转发——上游回 101 后
// Transport 把连接当响应体返回，读 body 永远不结束（行情推送类长连接尤其）⇒ 客户端拿不到
// 101、Response 钩子不触发，HTTP 列表与 WebSocket 页都没有这条记录，App 的连接也会超时断开。
// 现在与 CONNECT 隧道内的握手共用同一条透传路径。
func (h *webSocketHandler) handlePlain(res http.ResponseWriter, req *http.Request) error {
	proxy := h.proxy
	connCtx := req.Context().Value(connContextKey).(*ConnContext)
	normalizeWebSocketScheme(req)

	f := newFlow()
	f.Request = newRequest(req)
	f.ConnContext = connCtx
	f.ConnContext.FlowCount.Add(1)
	defer f.finish()

	for _, addon := range proxy.Addons {
		addon.Requestheaders(f)
		if f.Response != nil {
			replyToResponseWriter(res, f.Response)
			return nil
		}
	}
	// Request 钩子放在拨号**之前**：业务侧在这里建好请求记录，之后拨号 / 握手任何一步失败，
	// RequestError 都能把它作为"失败的请求"留在 HTTP 流量里（Burp 同样会显示失败的握手）。
	for _, addon := range proxy.Addons {
		addon.Request(f)
		if f.Response != nil {
			replyToResponseWriter(res, f.Response)
			return nil
		}
	}

	serverConn, err := proxy.getUpstreamConn(req.Context(), req)
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		httpError(res, "", http.StatusBadGateway)
		return err
	}
	defer serverConn.Close()

	clientConn, brw, err := res.(http.Hijacker).Hijack()
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		return err
	}
	defer clientConn.Close()
	prependHijacked(clientConn, brw)

	return h.handshakeAndRelay(f, serverConn, clientConn)
}

// handle 处理 CONNECT 隧道内（无 TLS）的 WebSocket 握手：
// serverConn 是隧道上游连接，clientConn 是已 Hijack 的客户端连接，握手请求尚未读取。
func (h *webSocketHandler) handle(serverConn, clientConn net.Conn, f *Flow) error {
	clientReq, err := http.ReadRequest(bufio.NewReader(clientConn))
	if err != nil {
		log.Errorf("Failed to read client handshake: %v", err)
		return err
	}
	// origin-form 的握手请求没有 scheme/host，按 Host 头补成绝对 URL（业务侧取域名用）
	if !clientReq.URL.IsAbs() && clientReq.Host != "" {
		if u, perr := url.Parse("http://" + clientReq.Host + clientReq.URL.RequestURI()); perr == nil {
			clientReq.URL = u
		}
	}
	log.Debugf("Client WebSocket handshake: %s %s", clientReq.Method, clientReq.URL.Path)

	// f 原本是 CONNECT 隧道那个 flow；进入握手后 Request 指向握手请求
	f.Request = newRequest(clientReq)
	for _, addon := range h.proxy.Addons {
		addon.Request(f)
		if f.Response != nil {
			writeResponseToConn(clientConn, f.Response)
			return nil
		}
	}
	return h.handshakeAndRelay(f, serverConn, clientConn)
}

// prependHijacked 把 http.Server 在 Hijack 时已预读的客户端字节放回读取路径最前面
// （握手请求与首批帧可能落在同一个读缓冲里）。
func prependHijacked(clientConn net.Conn, brw *bufio.ReadWriter) {
	wcc, ok := clientConn.(*wrapClientConn)
	if !ok || brw == nil {
		return
	}
	if n := brw.Reader.Buffered(); n > 0 {
		if b, perr := brw.Reader.Peek(n); perr == nil {
			wcc.prepend(b)
		}
	}
}

// handshakeAndRelay 在上下游连接都已建立、业务侧 Request 钩子已触发（见 handlePlain / handle）
// 的前提下完成一次 WebSocket 握手：
//   - 握手请求（按钩子改写后的版本）写给上游；
//   - 上游响应原样回给客户端：101 时把响应头交给业务侧 Response 钩子（与 Burp 一致，
//     握手以 101 出现在 HTTP 流量里），随后转入帧转发；非 101 时按普通 HTTP 响应处理
//     （整体读出、触发 Response 钩子、原样回给客户端）。
//
// 握手请求/响应的各头都按原值透传（Origin / Cookie / User-Agent / Sec-WebSocket-Key /
// 子协议 / Set-Cookie…）——服务端常按 Origin、Cookie 鉴权。握手请求的原始头顺序拿不到
// （net/http 解析后是 map），Host 固定排第一、其余按名称排序。
func (h *webSocketHandler) handshakeAndRelay(f *Flow, serverConn, clientConn net.Conn) error {
	proxy := h.proxy

	if err := writeRequestToConn(serverConn, f.Request); err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		writeRawStatus(clientConn, http.StatusBadGateway)
		return err
	}

	// 响应头之后可能紧跟首批帧，后续必须从同一个 bufio.Reader 继续
	serverR := bufio.NewReader(serverConn)
	_ = serverConn.SetReadDeadline(time.Now().Add(websocketHandshakeTimeout))
	resp, err := http.ReadResponse(serverR, &http.Request{Method: f.Request.Method})
	_ = serverConn.SetReadDeadline(time.Time{})
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		writeRawStatus(clientConn, http.StatusBadGateway)
		return err
	}

	f.Response = &Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		close:      resp.Close,
	}

	for _, addon := range proxy.Addons {
		addon.Responseheaders(f)
		if f.Response.Body != nil {
			writeResponseToConn(clientConn, f.Response)
			return nil
		}
	}

	if resp.StatusCode != http.StatusSwitchingProtocols {
		return h.replyRejectedUpgrade(f, resp, clientConn)
	}

	// 101：握手响应头交给业务侧 Response 钩子（握手以 101 进 HTTP 流量）后原样回给客户端（没有响应体）
	for _, addon := range proxy.Addons {
		addon.Response(f)
	}
	if err := writeResponseToConn(clientConn, f.Response); err != nil {
		return err
	}

	return h.relayMessages(f, serverR, serverConn, clientConn)
}

// replyRejectedUpgrade 上游没有接受升级（非 101）：按普通 HTTP 响应收尾——读出响应体、
// 触发业务侧 Response 钩子、把（可能被改写的）响应写回客户端，连接交还给客户端。
func (h *webSocketHandler) replyRejectedUpgrade(f *Flow, resp *http.Response, clientConn net.Conn) error {
	proxy := h.proxy
	resBuf, streamR, err := helperReaderToBufferCapped(resp.Body, proxy.Opts.ResponseCaptureLimit)
	if err != nil {
		for _, addon := range proxy.Addons {
			addon.RequestError(f, err)
		}
		writeRawStatus(clientConn, http.StatusBadGateway)
		return err
	}
	f.Response.Body = resBuf
	f.Response.BodyCaptureOnly = streamR != nil
	for _, addon := range proxy.Addons {
		addon.Response(f)
	}

	// 帧格式交给 net/http 重建：上游 chunked 就继续 chunked，定长响应按改写后的体长重算
	resp.StatusCode = f.Response.StatusCode
	resp.Header = f.Response.Header
	resp.Close = f.Response.close
	var body io.Reader = bytes.NewReader(f.Response.Body)
	switch {
	case streamR != nil:
		body = streamR
	case len(resp.TransferEncoding) > 0:
		resp.ContentLength = -1
	default:
		resp.ContentLength = int64(len(f.Response.Body))
	}
	resp.Body = io.NopCloser(body)
	return resp.Write(clientConn)
}

// helperReaderToBufferCapped 读到上限为止；达到上限时第二个返回值是"前缀 + 剩余流"。
func helperReaderToBufferCapped(r io.Reader, limit int64) ([]byte, io.Reader, error) {
	buf := bytes.NewBuffer(make([]byte, 0))
	if _, err := io.Copy(buf, io.LimitReader(r, limit)); err != nil {
		return nil, nil, err
	}
	if limit > 0 && int64(buf.Len()) == limit {
		return buf.Bytes(), io.MultiReader(bytes.NewReader(buf.Bytes()), r), nil
	}
	return buf.Bytes(), nil, nil
}

// writeRequestToConn 把代理请求对象写成发往上游的原始请求（origin-form）。
func writeRequestToConn(w io.Writer, r *Request) error {
	if r == nil || r.URL == nil {
		return fmt.Errorf("websocket handshake request is nil")
	}
	host := r.Header.Get("Host")
	if host == "" {
		host = r.URL.Host
	}
	requestURI := r.URL.RequestURI()
	if requestURI == "" {
		requestURI = "/"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s\r\n", r.Method, requestURI, r.Proto)
	if host != "" {
		fmt.Fprintf(&b, "Host: %s\r\n", host)
	}
	keys := make([]string, 0, len(r.Header))
	for k := range r.Header {
		if !strings.EqualFold(k, "Host") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range r.Header[k] {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	if len(r.Body) > 0 {
		b.Write(r.Body)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// writeResponseToConn 把代理响应写到已 Hijack 的客户端连接。
// BodyCaptureOnly=true（体超过捕获上限）时只写头，真实字节由调用方流式转发。
func writeResponseToConn(clientConn net.Conn, resp *Response) error {
	if resp == nil {
		return nil
	}
	if _, err := io.WriteString(clientConn, buildRawResponseHead(resp, "HTTP/1.1")); err != nil {
		return err
	}
	if resp.BodyCaptureOnly || len(resp.Body) == 0 {
		return nil
	}
	_, err := clientConn.Write(resp.Body)
	return err
}

// buildRawResponseHead 拼状态行 + 响应头 + 空行（不写 Body）。
func buildRawResponseHead(resp *Response, proto string) string {
	if proto == "" {
		proto = "HTTP/1.1"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %03d %s\r\n", proto, resp.StatusCode, http.StatusText(resp.StatusCode))
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		if resp.close && strings.EqualFold(k, "Connection") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range resp.Header[k] {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	if resp.close {
		b.WriteString("Connection: close\r\n")
	}
	b.WriteString("\r\n")
	return b.String()
}

// replyToResponseWriter 把业务侧短路响应写回 http.ResponseWriter（尚未 Hijack）。
func replyToResponseWriter(res http.ResponseWriter, resp *Response) {
	if resp == nil || res == nil {
		return
	}
	if resp.Header != nil {
		for key, value := range resp.Header {
			for _, v := range value {
				res.Header().Add(key, v)
			}
		}
	}
	if resp.close {
		res.Header().Set("Connection", "close")
	}
	res.WriteHeader(resp.StatusCode)
	if len(resp.Body) > 0 {
		_, _ = res.Write(resp.Body)
	}
}

// writeRawStatus 在已 Hijack 的连接上回一个只有状态行的响应。
func writeRawStatus(clientConn net.Conn, code int) {
	_, _ = fmt.Fprintf(clientConn, "HTTP/1.1 %03d %s\r\nConnection: close\r\nContent-Length: 0\r\n\r\n",
		code, http.StatusText(code))
}

// ── 帧转发：原始字节透传 + 旁路解析 ─────────────────────────────────────────

// RFC 6455 帧类型
const (
	wsOpcodeContinuation = 0x0
	wsOpcodeText         = 0x1
	wsOpcodeBinary       = 0x2
)

// wsMaxCaptureFrame 单帧参与捕获的载荷上限（字节）。超过时帧仍原样转发，
// 但这条消息不进 WebSocket 页（避免超大帧把节点内存拖垮）。
const wsMaxCaptureFrame = 8 << 20

// wsFrame 一次读出的帧；载荷已原样转发给对端。
type wsFrame struct {
	fin     bool
	opcode  byte
	payload []byte // 已解掩码的载荷；超大帧未捕获时为 nil
}

// readWSFrame 从 src 读一个帧：帧头与载荷**原样**写给 dst（不改掩码、不重排、保留 RSV
// 扩展位），返回解掩码后的载荷供旁路捕获。
func readWSFrame(src *bufio.Reader, dst io.Writer) (wsFrame, error) {
	var head [14]byte
	if _, err := io.ReadFull(src, head[:2]); err != nil {
		return wsFrame{}, err
	}
	fr := wsFrame{fin: head[0]&0x80 != 0, opcode: head[0] & 0x0f}
	masked := head[1]&0x80 != 0
	length := uint64(head[1] & 0x7f)
	headerLen := 2
	switch length {
	case 126:
		if _, err := io.ReadFull(src, head[2:4]); err != nil {
			return wsFrame{}, err
		}
		length = uint64(binary.BigEndian.Uint16(head[2:4]))
		headerLen = 4
	case 127:
		if _, err := io.ReadFull(src, head[2:10]); err != nil {
			return wsFrame{}, err
		}
		length = binary.BigEndian.Uint64(head[2:10])
		headerLen = 10
	}
	var maskKey []byte
	if masked {
		if _, err := io.ReadFull(src, head[headerLen:headerLen+4]); err != nil {
			return wsFrame{}, err
		}
		maskKey = append([]byte(nil), head[headerLen:headerLen+4]...)
		headerLen += 4
	}
	if length > 1<<40 {
		return wsFrame{}, fmt.Errorf("websocket frame length too large: %d", length)
	}
	if _, err := dst.Write(head[:headerLen]); err != nil {
		return wsFrame{}, err
	}

	if length > wsMaxCaptureFrame {
		// 超大帧：分块流式转发，不缓冲
		if _, err := io.CopyN(dst, src, int64(length)); err != nil {
			return wsFrame{}, err
		}
		return fr, nil
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(src, payload); err != nil {
		return wsFrame{}, err
	}
	if _, err := dst.Write(payload); err != nil {
		return wsFrame{}, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i&3]
		}
	}
	fr.payload = payload
	return fr, nil
}

// relayMessages 在客户端与上游之间双向转发 WebSocket 帧。
//
// 帧字节原样转发，只在转发的同时旁路解析数据帧：拼成完整消息（含分片）后触发
// Addon.WebSocketMessage；控制帧（ping/pong/close）只转发不进消息列表，由两端自行应答。
// 任一方向读结束即关闭两侧连接，另一方向随之退出，最后触发 WebSocketEnd。
func (h *webSocketHandler) relayMessages(f *Flow, serverR *bufio.Reader, serverConn, clientConn net.Conn) error {
	f.WebSocket = newWebSocketData()

	shutdown := sync.OnceFunc(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	flowID := f.Id.String()
	h.proxy.registerWebSocketConn(flowID, sync.OnceFunc(func() {
		// GUI「主动断开」：先给客户端一个 Close(1000)，再关连接
		_, _ = clientConn.Write([]byte{0x88, 0x00})
		shutdown()
	}))
	defer h.proxy.unregisterWebSocketConn(flowID)

	defer func() {
		shutdown()
		for _, addon := range h.proxy.Addons {
			addon.WebSocketEnd(f)
		}
	}()

	for _, addon := range h.proxy.Addons {
		addon.WebSocketStart(f)
	}

	errCh := make(chan error, 2)
	go func() { errCh <- relayWSFrames(serverR, clientConn, false, h.proxy.Addons, f) }()
	go func() { errCh <- relayWSFrames(bufio.NewReader(clientConn), serverConn, true, h.proxy.Addons, f) }()
	err := <-errCh
	shutdown()
	<-errCh
	return err
}

// relayWSFrames 把 src 的帧逐个原样写给 dst，并把完整的数据消息交给业务侧。
func relayWSFrames(src *bufio.Reader, dst io.Writer, fromClient bool, addons []Addon, f *Flow) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("websocket relay panic: %v", r)
		}
	}()
	var pending []byte // 分片消息已累积的载荷；nil 表示当前消息不参与捕获
	var msgType byte
	for {
		fr, ferr := readWSFrame(src, dst)
		if ferr != nil {
			return ferr
		}
		switch fr.opcode {
		case wsOpcodeContinuation:
			if msgType == 0 {
				continue // 没有起始帧的续帧：只转发
			}
			if pending != nil && fr.payload != nil {
				pending = append(pending, fr.payload...)
			} else {
				pending = nil // 其中一片过大未捕获：整条消息不进列表
			}
		case wsOpcodeText, wsOpcodeBinary:
			// 上一条消息没收到 FIN 就来了新消息（协议违规）：丢弃残片，重新开始
			msgType, pending = fr.opcode, fr.payload
		default:
			continue // 控制帧（ping / pong / close）
		}
		if !fr.fin || msgType == 0 || pending == nil {
			continue
		}
		emitWSMessage(f, addons, int(msgType), pending, fromClient)
		pending, msgType = nil, 0
	}
}

// emitWSMessage 把一条完整消息交给业务侧。两个转发方向可能同时到达消息，而业务侧钩子
// （Addon.WebSocketMessage 只收 Flow）通常读"最后一条消息"——这里用同一把锁把"入列 + 触发
// 钩子"包成临界区，保证每个钩子看到的都是自己那条（否则会出现两条 recv、零条 sent）。
func emitWSMessage(f *Flow, addons []Addon, msgType int, content []byte, fromClient bool) {
	f.WebSocket.emitMu.Lock()
	defer f.WebSocket.emitMu.Unlock()
	f.WebSocket.addMessage(msgType, content, fromClient)
	for _, addon := range addons {
		addon.WebSocketMessage(f)
	}
}

// ── WSS（CONNECT 隧道内 TLS，经 net/http 解密后的握手）────────────────────────

// handleWSS 处理 TLS 隧道内解密出来的 WebSocket 握手。
//
// 2026-11-03：优先复用 CONNECT 阶段已建立的上游 TLS 连接（见 reuseUpstreamTLSConn），
// 子协议原样带到上游并在 101 里回显给客户端。
// 2026-12-27：与明文握手同口径——握手请求/响应交给业务侧 Request / Response 钩子
// （握手以 101 进 HTTP 流量），并把上游真实的握手响应头记入 flow 供 WebSocketStart 取用。
func (h *webSocketHandler) handleWSS(res http.ResponseWriter, req *http.Request) error {
	proxy := h.proxy
	normalizeWebSocketScheme(req)
	// 上游拨号用的 ws:// 地址单独拼，**不改写 req.URL**：req.URL 是业务侧取域名的地方，
	// 保持 https://（与 Burp 一致，扫描节点也按 https 目标处理）；此前改成 wss:// 会让
	// HTTP 流量的 Domain 变成 wss://，扫描基址拼成 http://wss://host（2026-12-27）。
	serverURL := "wss://" + req.Host + req.URL.RequestURI()
	log.Debugf("Connecting to WSS server: %s", serverURL)

	connCtx := req.Context().Value(connContextKey).(*ConnContext)

	f := newFlow()
	f.Request = newRequest(req)
	f.ConnContext = connCtx
	defer f.finish()

	for _, addon := range proxy.Addons {
		addon.Request(f)
		if f.Response != nil {
			replyToResponseWriter(res, f.Response)
			return nil
		}
	}

	upstreamHeader := cloneHeaderWithoutWSHandshake(req.Header)

	// 步骤 1: 取得上游连接。
	//
	// 2026-11-03：优先复用 CONNECT 阶段已建立的上游 TLS 连接（见 reuseUpstreamTLSConn）。
	// 旧实现无条件重开一条：默认路径（httpsDialFirstAttack）在客户端 CONNECT 时已经向下游代理
	// CONNECT + TLS 到目标，这里又做一遍。用户现场下游代理到目标一次建连约 1.1s，两次合计
	// 约 2.2s；SDK 的建连看门狗是 3s（`JS_UI-szsi` 的 `setTimeout(...,3E3)`），余量已不足 1s。
	var serverWS *websocket.Conn
	var dialResp *http.Response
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
		serverWS, dialResp, err = dialer.Dial(wsURL, upstreamHeader)
		if err != nil {
			log.Errorf("Failed to dial WSS server (reused conn): %v", err)
			for _, addon := range proxy.Addons {
				addon.RequestError(f, err)
			}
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
			for _, addon := range proxy.Addons {
				addon.RequestError(f, derr)
			}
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
		// 2026-11-03：透传客户端请求的子协议。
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

		serverWS, dialResp, err = dialer.Dial(serverURL, upstreamHeader)
		if err != nil {
			log.Errorf("Failed to dial WSS server: %v", err)
			for _, addon := range proxy.Addons {
				addon.RequestError(f, err)
			}
			res.Header().Set("Connection", "close")
			res.WriteHeader(http.StatusBadGateway)
			return err
		}
	}
	defer serverWS.Close()

	// 上游握手响应交给业务侧（101 进 HTTP 流量；改写后的头不回客户端——下面由 Upgrader 生成 101）
	if dialResp != nil {
		f.Response = &Response{StatusCode: dialResp.StatusCode, Header: dialResp.Header}
		for _, addon := range proxy.Addons {
			addon.Responseheaders(f)
		}
		for _, addon := range proxy.Addons {
			addon.Response(f)
		}
	}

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

	return h.forwardMessages(clientWS, serverWS, f)
}

// forwardMessages 用 gorilla 连接双向转发 WSS 消息（见 handleWSS）。
func (h *webSocketHandler) forwardMessages(clientWS, serverWS *websocket.Conn, f *Flow) error {
	wsData := newWebSocketData()
	f.WebSocket = wsData

	// 登记为可主动断开的连接（GUI「扫描URL > WebSocket > 主动断开」）
	flowID := f.Id.String()
	h.proxy.registerWebSocketConn(flowID, sync.OnceFunc(func() {
		_ = clientWS.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(time.Second),
		)
		_ = clientWS.Close()
	}))
	defer h.proxy.unregisterWebSocketConn(flowID)

	for _, addon := range h.proxy.Addons {
		addon.WebSocketStart(f)
	}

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

			emitWSMessage(f, h.proxy.Addons, msgType, msg, true)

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

			emitWSMessage(f, h.proxy.Addons, msgType, msg, false)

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
