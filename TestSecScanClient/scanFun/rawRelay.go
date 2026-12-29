package scanFun

// 畸形 / 走私类 HTTP 请求的原样透传与整段录制（2026-12-27）。
//
// 背景：内层 go-mitmproxy 用 net/http 解析请求，畸形报文有两类去向，扫描URL 里都看不到
// 客户端真正发出的字节：
//   - 解析器直接拒绝：`Transfer-Encoding: xchunked` → 501、两个不一致的 Content-Length → 400。
//     这个响应在抓包钩子之前就返回了，列表里**没有**这条请求；
//   - 解析器接受但规范化：CL.TE / TE.CL 被重新序列化后转发（上游看到的是 Content-Length: 0
//     + chunked），抓到的"原始包"也不是客户端发的那份，走私特征被拆掉。
//
// 现在网关在读到每条连接的第一个请求头时先判断它是否属于这两类（rawRelayReason）；命中则
// 整条连接按**原始字节**隧道到目标——网关对内层代理发 CONNECT 把它当"到目标的哑隧道"
//（上游拨号、全局出口代理、断连重试仍由内层负责），自己只做双向搬运，并把两个方向的
// 字节整段录成一条被动流量（RawRelayed=true），走私验证需要的"请求原样 + 多出来的响应"
// 都能在这里看到。

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
)

const (
	// rawRelayIdle 已收到首个响应字节后，连接静默这么久就定稿记录（连接本身继续隧道，
	// 后续字节不再录）。走私验证的"附加响应"通常紧跟在首个响应之后，1.5s 足够把它们收齐。
	rawRelayIdle = 1500 * time.Millisecond

	// rawRelayMaxRecord 每个方向最多录制的字节数；超出部分照常转发、只是不进记录。
	rawRelayMaxRecord = 1 << 20

	// rawRelayConnectTimeout 等内层代理回应 CONNECT（含它向上游/出口代理建连）的上限。
	rawRelayConnectTimeout = 20 * time.Second
)

// rawRelayReason 返回"net/http 解析器会拒绝或改写这条请求"的原因；空串表示可以交给内层代理正常处理。
//
// 只看请求头（请求行 + 头字段），不看请求体：判断依据与 net/http 的解析口径一致——
//   - cl-te：同时带 Content-Length 与 Transfer-Encoding（解析器按 chunked 读体，再重新序列化）；
//   - transfer-encoding：值不是单个 `chunked`（`xchunked` / `chunked, identity` 等混淆写法 → 501）；
//   - content-length：多个值不一致，或不是纯数字（→ 400）；
//   - bare-lf：头里有裸 LF 行尾（解析器会改写成 CRLF 再转发）；
//   - obs-fold：头行以空格/Tab 开头的折行（→ 400）；
//   - header：头名含空白/非 token 字符、冒号前有空格，或头值含控制字符（→ 400）；
//   - request-line：请求行不是 `METHOD SP TARGET SP PROTO`。
func (h *proxyRequestHead) rawRelayReason() string {
	method, target, proto, ok := splitRequestLine(h.requestLine)
	if !ok || !isHTTPToken(method) || target == "" || !strings.HasPrefix(proto, "HTTP/") {
		return "request-line"
	}
	if h.bareLF {
		return "bare-lf"
	}

	var contentLengths, transferEncodings []string
	for _, line := range h.headerLines {
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			return "obs-fold"
		}
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			return "header"
		}
		name, value := line[:idx], line[idx+1:]
		if !isHTTPToken(name) {
			return "header"
		}
		if !validRawHeaderValue(value) {
			return "header"
		}
		switch strings.ToLower(name) {
		case "content-length":
			contentLengths = append(contentLengths, strings.TrimSpace(value))
		case "transfer-encoding":
			transferEncodings = append(transferEncodings, strings.TrimSpace(value))
		}
	}

	if len(transferEncodings) > 0 {
		if len(transferEncodings) > 1 || !strings.EqualFold(transferEncodings[0], "chunked") {
			return "transfer-encoding"
		}
	}
	if len(contentLengths) > 0 && len(transferEncodings) > 0 {
		return "cl-te"
	}
	for i, cl := range contentLengths {
		if !isDigits(cl) || (i > 0 && cl != contentLengths[0]) {
			return "content-length"
		}
	}
	return ""
}

func isHTTPToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	if s == "" || len(s) > 19 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// validRawHeaderValue 头值只允许 HTAB / SP / 可见字符 / Latin-1（与 net/http 的校验一致）。
func validRawHeaderValue(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c == '\t' || (c >= ' ' && c != 0x7f) {
			continue
		}
		return false
	}
	return true
}

// upstreamTarget 取 CONNECT 用的 host:port：absolute-form 看 URL，origin-form 看 Host 头；无端口按 80。
func (h *proxyRequestHead) upstreamTarget() string {
	_, target, _, ok := splitRequestLine(h.requestLine)
	if ok && isAbsoluteFormTarget(target) {
		if u, err := url.Parse(target); err == nil && u.Host != "" {
			return canonicalPlainTarget(u.Host)
		}
	}
	if host := h.header("Host"); validHostHeader(host) {
		return canonicalPlainTarget(host)
	}
	return ""
}

func canonicalPlainTarget(hostport string) string {
	if _, _, err := net.SplitHostPort(hostport); err == nil {
		return hostport
	}
	return net.JoinHostPort(strings.Trim(hostport, "[]"), "80")
}

// handleRawRelay 把一条"内层 net/http 会拒绝或改写"的请求连接按原始字节隧道到目标，
// 并把两个方向的字节录成一条被动流量。
//
// clientReader 是网关已经读过请求头的读入口（请求体与后续字节从这里继续）；
// forwardHead 是实际发往目标的请求头（已去掉 Proxy-Authorization、必要时补全了请求行）。
func (g *ProxyAuthGateway) handleRawRelay(clientConn net.Conn, clientReader *bufio.Reader, head *proxyRequestHead, forwardHead []byte, clientAddr, reason string) {
	target := head.upstreamTarget()
	if target == "" {
		_, _ = clientConn.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return
	}

	backendConn, err := net.Dial("tcp", g.BackendAddr)
	if err != nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-05"}, "", g.BackendAddr, err)
		_, _ = clientConn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
		return
	}
	defer backendConn.Close()

	// 对内层代理发 CONNECT：它只负责"到目标的一条哑管道"（上游拨号 / 全局出口代理 / 断连重试
	// 都沿用既有逻辑），隧道里不再解析 HTTP，畸形字节得以原样到达目标。
	br := bufio.NewReader(backendConn)
	tunnel := &bufferedConn{Conn: backendConn, r: br}
	if _, err := tunnel.Write([]byte("CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n")); err != nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-06"}, "", g.BackendAddr, err)
		return
	}
	_ = tunnel.SetReadDeadline(time.Now().Add(rawRelayConnectTimeout))
	resp, err := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
	_ = tunnel.SetReadDeadline(time.Time{})
	if err != nil || resp.StatusCode != http.StatusOK {
		// 内层连不上目标：把它的话原样带给客户端，不留一条空连接
		if err == nil {
			resp.Close = true
			_ = resp.Write(clientConn)
		} else {
			_, _ = clientConn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
		}
		return
	}
	if _, err := tunnel.Write(forwardHead); err != nil {
		return
	}

	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmRawRelay-01"}, "", clientAddr, reason, head.requestLine)

	rec := newRawRelayRecorder(forwardHead)
	closed := make(chan struct{})
	var closeOnce sync.Once
	shutdown := func() {
		closeOnce.Do(func() {
			_ = clientConn.Close()
			_ = tunnel.Close()
			close(closed)
		})
	}

	done := make(chan struct{}, 2)
	safeGo("raw-relay-client-to-target", func() {
		defer func() { done <- struct{}{} }()
		_, err := io.Copy(io.MultiWriter(tunnel, rec.requestSide()), clientReader)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-09"}, "", clientAddr+"/raw client->target", err)
	})
	safeGo("raw-relay-target-to-client", func() {
		defer func() { done <- struct{}{} }()
		_, err := io.Copy(io.MultiWriter(clientConn, rec.responseSide()), tunnel)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-09"}, "", clientAddr+"/raw target->client", err)
	})

	// 定稿一：连接结束（任一方向先结束就收掉整条隧道）
	go func() {
		<-done
		shutdown()
		rec.finalize(g.TaskIde, head, forwardHead)
	}()
	// 定稿二：连接保持（客户端没关、目标也没关）但已经收到响应且静默超过 rawRelayIdle。
	// 记录先落表，隧道继续工作——客户端在这条连接上再发请求时照常转发，只是不再录。
	safeGo("raw-relay-idle-watch", func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-closed:
				return
			case <-ticker.C:
				if rec.idleAfterResponse() {
					rec.finalize(g.TaskIde, head, forwardHead)
					return
				}
			}
		}
	})
	<-done
	shutdown()
	rec.finalize(g.TaskIde, head, forwardHead)
	<-done
}

// bufferedConn 让 bufio.Reader 里预读到的字节优先于底层连接被读到。
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// rawRelayRecorder 录制原样透传连接上两个方向的字节（线程安全；各方向超过 rawRelayMaxRecord 的部分丢弃）。
type rawRelayRecorder struct {
	start time.Time

	mu            sync.Mutex
	requestBytes  []byte // 实际发往目标的请求头 + 客户端后续字节
	responseBytes []byte // 目标回来的全部字节

	reqLast  atomic.Int64 // 两个方向最近一次有字节进来的时间（UnixNano）
	respLast atomic.Int64
	final    sync.Once
}

func newRawRelayRecorder(forwardHead []byte) *rawRelayRecorder {
	r := &rawRelayRecorder{start: time.Now()}
	r.requestBytes = append(r.requestBytes, forwardHead...)
	return r
}

type rawRelaySide struct {
	r      *rawRelayRecorder
	client bool
}

func (r *rawRelayRecorder) requestSide() io.Writer  { return rawRelaySide{r: r, client: true} }
func (r *rawRelayRecorder) responseSide() io.Writer { return rawRelaySide{r: r} }

func (s rawRelaySide) Write(p []byte) (int, error) {
	r := s.r
	now := time.Now().UnixNano()
	r.mu.Lock()
	if s.client {
		r.requestBytes = appendCapped(r.requestBytes, p)
	} else {
		r.responseBytes = appendCapped(r.responseBytes, p)
	}
	r.mu.Unlock()
	if s.client {
		r.reqLast.Store(now)
	} else {
		r.respLast.Store(now)
	}
	return len(p), nil
}

func appendCapped(buf, p []byte) []byte {
	if room := rawRelayMaxRecord - len(buf); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		buf = append(buf, p...)
	}
	return buf
}

// idleAfterResponse 已收到响应，且两个方向都静默超过 rawRelayIdle。
func (r *rawRelayRecorder) idleAfterResponse() bool {
	lastResp := r.respLast.Load()
	if lastResp == 0 {
		return false
	}
	last := lastResp
	if lastReq := r.reqLast.Load(); lastReq > last {
		last = lastReq
	}
	return time.Since(time.Unix(0, last)) > rawRelayIdle
}

// finalize 把录到的字节整理成一条被动流量放进待发队列（幂等）。
func (r *rawRelayRecorder) finalize(taskIde string, head *proxyRequestHead, forwardHead []byte) {
	r.final.Do(func() {
		r.mu.Lock()
		reqBytes, respBytes := append([]byte(nil), r.requestBytes...), append([]byte(nil), r.responseBytes...)
		r.mu.Unlock()
		if len(reqBytes) == 0 || taskIde == "" {
			return
		}
		cf := buildRawRelayFlow(taskIde, head, forwardHead, reqBytes, respBytes)
		cf.RequestAt = r.start.UnixMilli()
		if len(respBytes) > 0 {
			cf.ResponseAt = time.Now().UnixMilli()
			cf.ElapsedMs = cf.ResponseAt - cf.RequestAt
		}

		conf.L.Lock()
		passiveeTra := conf.EnsurePassiveTrafficLocked(taskIde)
		cf.SendSuss = false
		passiveeTra.AllHttpCap = append(passiveeTra.AllHttpCap, cf)
		conf.GConf.PassiveTraffic[taskIde] = passiveeTra
		conf.L.Unlock()
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-23"}, "", cf.Method, cf.URL)
	})
}

// buildRawRelayFlow 把整段录制的字节拆成请求 / 响应两部分（宽容解析：按裸 LF 也认）。
func buildRawRelayFlow(taskIde string, head *proxyRequestHead, forwardHead, reqBytes, respBytes []byte) *conf.HttpCapturedFlow {
	method, target, proto, _ := splitRequestLine(head.requestLine)
	domain, urlAdd := "", target
	if isAbsoluteFormTarget(target) {
		domain, urlAdd = common.GetDomain(target), common.GetUrlAdd(target)
	} else if host := head.header("Host"); host != "" {
		domain, urlAdd = "http://"+host, target
	}

	cf := &conf.HttpCapturedFlow{
		FlowID:             conf.UUID("capHttp-"),
		TaskIde:            taskIde,
		Method:             method,
		URL:                urlAdd,
		Domain:             domain,
		Proto:              proto,
		TLS:                "HTTP",
		RequestHeadersRaw:  []byte(rawHeaderLines(head.headerLines)),
		RawRequestOriginal: reqBytes,
		RawRequestModified: reqBytes,
		IsRequestSuccess:   false,
		RawRelayed:         true,
		RawRelayReason:     head.rawRelayReason(),
	}
	cf.IdeTraffic = cf.FlowID
	// 请求体 = 请求头之后的全部客户端字节
	if len(forwardHead) <= len(reqBytes) {
		cf.RequestBody = reqBytes[len(forwardHead):]
	}

	if len(respBytes) > 0 {
		rawRespHead, body := splitRawMessageHead(respBytes)
		cf.ResponseBody = body
		cf.RawResponseOriginal = respBytes
		cf.RawResponseModified = respBytes
		if statusLine, rest := cutRawLine(rawRespHead); statusLine != "" {
			cf.ResponseHeadersRaw = string(rest)
			if f := strings.Fields(statusLine); len(f) >= 2 {
				if code, err := strconv.Atoi(f[1]); err == nil {
					cf.StatusCode = code
				}
			}
		}
		cf.IsRequestSuccess = cf.StatusCode > 0
	}
	return cf
}

// rawHeaderLines 把请求头字段（不含请求行）拼成 `Name: value\r\n` 文本。
func rawHeaderLines(lines []string) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(line)
		b.WriteString("\r\n")
	}
	return b.String()
}

// splitRawMessageHead 把报文拆成"头部（含状态/请求行与结尾空行）"和"体"；兼容 CRLF 与裸 LF。
func splitRawMessageHead(raw []byte) (head, body []byte) {
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		return raw[:i+4], raw[i+4:]
	}
	if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		return raw[:i+2], raw[i+2:]
	}
	return raw, nil
}

// cutRawLine 切出第一行（不含行尾），返回剩余字节。
func cutRawLine(raw []byte) (line string, rest []byte) {
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		return strings.TrimRight(string(raw[:i]), "\r"), raw[i+1:]
	}
	return strings.TrimRight(string(raw), "\r"), nil
}
