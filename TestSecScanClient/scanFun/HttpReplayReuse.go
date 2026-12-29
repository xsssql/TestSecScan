package scanFun

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	xproxy "golang.org/x/net/proxy"
)

// ============================================================
// 复用连接批量重放（2026-12-22）
//
// 需求：数据包重放左侧右键「标记为复用连接」多个数据包后，按标记顺序在**同一个 TCP 连接**
// 上依次发送原始字节，每个响应仍回到各自数据包的响应内容里。典型场景是 HTTP 请求走私
// （CL.TE / TE.CL）验证：
//   - 必须把用户编辑好的原始字节**原样发出**（不能像单包重放那样先 ParseHTTPRequest 再用
//     net/http 重建：那会改行尾/重算 Content-Length/合并头，直接破坏走私载荷）；
//   - 多个请求连续写入同一连接（不等待第一个响应），再按 HTTP 响应分帧依次读回 N 个响应；
//   - 必须支持「全局出口代理」（控制器转发 httpReplay 时已把 ProxyUrl 权威覆写为保存值）：
//     http/https 代理走 CONNECT 隧道，socks5 代理走 SOCKS5 握手，隧道内仍原样发送字节。
// ============================================================

const (
	replayReuseDialTimeout  = 30 * time.Second
	replayReuseReadTimeout  = 30 * time.Second
	replayReuseDrainTimeout = 200 * time.Millisecond
	// 最后一个响应之后：先等这么久看有没有“多出来的响应”（请求走私场景下后端多处理的请求，
	// 其响应会排在正常响应之后），有则继续按 HTTP 分帧逐个读出（每个最多 extraTimeout）
	replayReuseExtraWait    = 600 * time.Millisecond
	replayReuseExtraTimeout = 3 * time.Second
)

var errReplayReadTimeout = errors.New("read timeout")

type replayReuseTarget struct {
	Host    string
	Port    int
	IsHttps bool
	Method  string
}

// httpReplayReuse 复用连接批量重放入口（由 httpReplay 在 ReuseItems 非空时调用）
func httpReplayReuse(tcpData conf.TcpDataType, replayHttp conf.HttpReplayData) {
	items := replayHttp.ReuseItems
	if len(items) == 0 {
		return
	}

	targets := make([]replayReuseTarget, len(items))
	for i, it := range items {
		t, err := parseReplayReuseTarget(it.TargetHost, it.RequestBytes, it.IsHttps)
		if err != nil {
			msg := fmt.Sprintf("数据包 %s 连接目标解析失败: %v", replayReuseItemLabel(it), err)
			sendReplayReuseAllErrors(tcpData, items, msg)
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-04"}, "", replayReuseItemLabel(it), err)
			return
		}
		targets[i] = t
	}

	// 同一个 TCP 连接：所有数据包连接目标必须一致（host + port + 协议）
	base := targets[0]
	for i := 1; i < len(targets); i++ {
		if targets[i].Host != base.Host || targets[i].Port != base.Port || targets[i].IsHttps != base.IsHttps {
			a := fmt.Sprintf("%s:%d", base.Host, base.Port)
			b := fmt.Sprintf("%s:%d", targets[i].Host, targets[i].Port)
			msg := fmt.Sprintf("复用连接数据包连接目标不一致: %s 与 %s", a, b)
			sendReplayReuseAllErrors(tcpData, items, msg)
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-01"}, "", replayReuseItemLabel(items[0]), a, b)
			return
		}
	}

	targetAddr := net.JoinHostPort(base.Host, strconv.Itoa(base.Port))
	conn, err := dialReplayReuseConn(replayHttp.ProxyUrl, base.Host, base.Port, base.IsHttps, replayReuseDialTimeout)
	if err != nil {
		sendReplayReuseAllErrors(tcpData, items, err.Error())
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-04"}, "", replayReuseItemLabel(items[0]), err)
		return
	}
	defer conn.Close()

	methods := make([]string, len(items))
	for i := range items {
		methods[i] = targets[i].Method
	}
	sent := replayReuseExchange(conn, items, methods, replayReuseReadTimeout, replayReuseDrainTimeout, func(i int, r replayReuseResult) {
		it := items[i]
		if len(r.Raw) > 0 {
			sendReplayReuseSuccess(tcpData, it, r.Raw, r.StatusLine, r.StatusText, r.Extra)
			if r.Err != nil {
				conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-04"}, "", replayReuseItemLabel(it), r.Err)
			}
			return
		}
		e := r.Err
		if e == nil {
			e = io.EOF
		}
		sendReplayReuseError(tcpData, it, e.Error())
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-04"}, "", replayReuseItemLabel(it), e)
	})

	if sent > 0 {
		conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-02"}, "", replayReuseItemLabel(items[0]), sent, targetAddr)
	}
}

// replayReuseResult 单个数据包的复用连接重放结果（Raw 非空表示拿到了响应字节，Err 可能同时非空）
type replayReuseResult struct {
	Raw        []byte
	StatusLine string
	StatusText string
	Err        error
	// Extra：同连接上排在正常 N 个响应之后“多出来”的响应（仅最后一个包携带），
	// 请求走私（CL.TE / TE.CL）验证的关键证据——后端多处理了一个请求才会多出一个响应。
	Extra []conf.HttpReplayExtraResponse
}

// collectReplayExtraResponses 读取最后一个正常响应之后的附加响应：
// 能按 HTTP 分帧的逐个收集；分不出帧的残留字节原样作为一条附加记录（不丢证据）。
func collectReplayExtraResponses(stream *replayRespStream, method string) []conf.HttpReplayExtraResponse {
	var out []conf.HttpReplayExtraResponse
	for n := 0; n < 16; n++ {
		timeout := replayReuseExtraTimeout
		if n == 0 {
			timeout = replayReuseExtraWait
		}
		raw, statusLine, statusText, _, err := parseNextReplayHTTPResponse(stream, method, timeout)
		if len(raw) == 0 {
			break
		}
		if statusLine == "" {
			statusLine, statusText = parseReplayRawResponseStatus(raw)
		}
		if statusText == "" {
			statusText = "Unknown"
		}
		out = append(out, conf.HttpReplayExtraResponse{
			Index:      len(out) + 1,
			StatusLine: statusLine,
			StatusText: statusText,
			Raw:        append([]byte{}, raw...),
		})
		if err != nil {
			break
		}
	}
	if trailing := drainReplayRespStream(stream, 50*time.Millisecond); len(trailing) > 0 {
		out = append(out, conf.HttpReplayExtraResponse{
			Index:      len(out) + 1,
			StatusText: "Raw",
			Raw:        trailing,
		})
	}
	return out
}

// replayReuseExchange 在给定连接上按序原样写入 items，并按 HTTP 响应分帧逐个回调结果。
// 每个 item 恰好回调一次（成功带 Raw；失败带 Err）。返回成功拿到响应的包数。
func replayReuseExchange(conn net.Conn, items []conf.HttpReplayReuseItem, methods []string,
	timeout, drainWait time.Duration, onResult func(i int, r replayReuseResult)) int {
	_ = drainWait // 保留参数兼容既有调用/测试：附加响应改由 collectReplayExtraResponses 负责
	if len(items) == 0 {
		return 0
	}
	stream := &replayRespStream{conn: conn}

	// 并发写入：按数组顺序逐个写入原始请求字节（不等待响应，不修改任何字节）
	writeDone := make(chan error, 1)
	go func() {
		for _, it := range items {
			if len(it.RequestBytes) == 0 {
				_ = conn.Close()
				writeDone <- fmt.Errorf("请求包为空")
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(replayReuseDialTimeout))
			if _, werr := conn.Write(it.RequestBytes); werr != nil {
				// 关闭连接让读循环立刻退出，避免干等到读超时
				_ = conn.Close()
				writeDone <- werr
				return
			}
		}
		_ = conn.SetWriteDeadline(time.Time{})
		writeDone <- nil
	}()

	methodAt := func(i int) string {
		if i < len(methods) && strings.TrimSpace(methods[i]) != "" {
			return methods[i]
		}
		return "GET"
	}

	sent := 0
	for i := range items {
		raw, statusLine, statusText, _, perr := parseNextReplayHTTPResponse(stream, methodAt(i), timeout)
		var extra []conf.HttpReplayExtraResponse
		if i == len(items)-1 && perr == nil {
			// 最后一个响应读完后看同连接上有没有“多出来的响应”（请求走私证据）：
			// 单独成条回传给 GUI 展示，不再混进最后一个包的响应里。
			extra = collectReplayExtraResponses(stream, methodAt(i))
		}
		if len(raw) > 0 {
			if statusLine == "" {
				statusLine, statusText = parseReplayRawResponseStatus(raw)
			}
			if statusText == "" {
				statusText = "Unknown"
			}
			onResult(i, replayReuseResult{Raw: raw, StatusLine: statusLine, StatusText: statusText, Err: perr, Extra: extra})
			sent++
			if perr != nil {
				// 已有部分响应：本包保留原始字节，剩余包统一报错（连接/分帧已不可信）
				for j := i + 1; j < len(items); j++ {
					onResult(j, replayReuseResult{Err: perr})
				}
				break
			}
			continue
		}

		if perr == nil {
			perr = io.EOF
		}
		// 优先采用写阶段的错误（写失败比“读超时/连接关闭”更贴近根因）
		select {
		case werr := <-writeDone:
			if werr != nil {
				perr = fmt.Errorf("%v (写入请求失败: %v)", perr, werr)
			}
		default:
		}
		onResult(i, replayReuseResult{Err: perr})
		for j := i + 1; j < len(items); j++ {
			onResult(j, replayReuseResult{Err: perr})
		}
		break
	}

	// 避免写协程阻塞泄漏（连接关闭后它会自行退出；缓冲 channel 保证不会卡住）
	select {
	case <-writeDone:
	default:
	}
	return sent
}

func replayReuseItemLabel(it conf.HttpReplayReuseItem) string {
	if strings.TrimSpace(it.IdeTraffic) != "" {
		return it.IdeTraffic
	}
	return it.Name
}

func sendReplayReuseSuccess(tcpData conf.TcpDataType, it conf.HttpReplayReuseItem, raw []byte, statusLine, statusText string, extra []conf.HttpReplayExtraResponse) {
	res := conf.HttpReplayData{
		ID:             it.IdeTraffic,
		Name:           it.Name,
		IdeTraffic:     it.IdeTraffic,
		PacketType:     "http",
		IsHttps:        it.IsHttps,
		TargetHost:     it.TargetHost,
		RequestBytes:   it.RequestBytes,
		Status:         statusText,
		StatusLine:     statusLine,
		RawResponse:    raw,
		ExtraResponses: extra,
	}
	if err := conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-suss", tcpData.Command4Str, "", "httpReplay-suss", res); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-03"}, "", err)
	}
}

func sendReplayReuseError(tcpData conf.TcpDataType, it conf.HttpReplayReuseItem, msg string) {
	res := conf.HttpReplayData{
		ID:           it.IdeTraffic,
		Name:         it.Name,
		IdeTraffic:   it.IdeTraffic,
		PacketType:   "http",
		IsHttps:      it.IsHttps,
		TargetHost:   it.TargetHost,
		RequestBytes: it.RequestBytes,
		Status:       "Error",
		ResponseBody: []byte(msg),
	}
	if err := conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", res); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplayReuse-03"}, "", err)
	}
}

func sendReplayReuseAllErrors(tcpData conf.TcpDataType, items []conf.HttpReplayReuseItem, msg string) {
	for _, it := range items {
		sendReplayReuseError(tcpData, it, msg)
	}
}

// ─────────────────────────────────────────────
// 目标解析
// ─────────────────────────────────────────────

func parseReplayReuseTarget(targetHost string, raw []byte, isHttps bool) (replayReuseTarget, error) {
	t := replayReuseTarget{IsHttps: isHttps, Method: extractReplayMethod(raw)}
	s := strings.TrimSpace(targetHost)
	if s == "" {
		// 请求行是绝对 URL 时以它为准
		fields := strings.Fields(replayFirstLine(raw))
		if len(fields) >= 2 {
			low := strings.ToLower(fields[1])
			if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
				if u, err := url.Parse(fields[1]); err == nil && u.Host != "" {
					s = u.Host
					t.IsHttps = strings.EqualFold(u.Scheme, "https")
				}
			}
		}
	}
	if s == "" {
		s = extractReplayHostHeader(raw)
	}
	if s == "" {
		return t, fmt.Errorf("无法确定连接目标（TargetHost 与 Host 头均为空）")
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			if u.Host != "" {
				s = u.Host
			}
			if u.Scheme != "" {
				t.IsHttps = strings.EqualFold(u.Scheme, "https")
			}
		}
	}
	s = strings.SplitN(s, "/", 2)[0]
	if at := strings.LastIndex(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	host := ""
	port := 0
	if h, p, err := net.SplitHostPort(s); err == nil {
		host = h
		if pv, perr := strconv.Atoi(p); perr == nil && pv > 0 && pv <= 65535 {
			port = pv
		}
	} else {
		host = strings.Trim(s, "[]")
	}
	if host == "" {
		return t, fmt.Errorf("无法解析连接目标: %s", s)
	}
	if port == 0 {
		if t.IsHttps {
			port = 443
		} else {
			port = 80
		}
	}
	// 主机名大小写不敏感（GUI 侧 hostKey 已 toLowerCase 比较）：解析时统一小写，
	// 避免两个包仅 Host 大小写不同（如 Bas.X.com 与 bas.x.com）就被误报"目标不一致"。
	t.Host = strings.ToLower(host)
	t.Port = port
	return t, nil
}

func replayFirstLine(raw []byte) string {
	s := string(raw)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, "\r")
}

func extractReplayMethod(raw []byte) string {
	fields := strings.Fields(replayFirstLine(raw))
	if len(fields) > 0 {
		return strings.ToUpper(fields[0])
	}
	return "GET"
}

func extractReplayHostHeader(raw []byte) string {
	text := string(raw)
	if i := strings.Index(text, "\r\n\r\n"); i >= 0 {
		text = text[:i]
	} else if i := strings.Index(text, "\n\n"); i >= 0 {
		text = text[:i]
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		ln := lines[i]
		if strings.TrimSpace(ln) == "" {
			break
		}
		if idx := strings.IndexByte(ln, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(ln[:idx]), "host") {
				return strings.TrimSpace(ln[idx+1:])
			}
		}
	}
	return ""
}

// ─────────────────────────────────────────────
// 连接与代理（直连 / HTTP(S) CONNECT / SOCKS5）
// ─────────────────────────────────────────────

type replayBufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *replayBufferedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

func wrapReplayTLS(conn net.Conn, serverName string, timeout time.Duration) (net.Conn, error) {
	cfg := &tls.Config{InsecureSkipVerify: true}
	if serverName != "" && net.ParseIP(serverName) == nil {
		cfg.ServerName = serverName
	}
	tc := tls.Client(conn, cfg)
	_ = tc.SetDeadline(time.Now().Add(timeout))
	if err := tc.Handshake(); err != nil {
		return nil, err
	}
	_ = tc.SetDeadline(time.Time{})
	return tc, nil
}

func dialReplayReuseConn(proxyUrl, host string, port int, isHttps bool, timeout time.Duration) (net.Conn, error) {
	var conn net.Conn
	var err error
	p := strings.TrimSpace(proxyUrl)
	if p == "" {
		conn, err = (&net.Dialer{Timeout: timeout}).Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	} else {
		if !strings.Contains(p, "://") {
			p = "http://" + p
		}
		u, perr := url.Parse(p)
		if perr != nil || u.Host == "" {
			return nil, fmt.Errorf("代理地址格式错误: %s", proxyUrl)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			conn, err = dialReplayHTTPProxy(u, host, port, timeout)
		case "socks5", "socks5h":
			conn, err = dialReplaySOCKS5(u, host, port, timeout)
		default:
			return nil, fmt.Errorf("不支持的代理协议: %s", u.Scheme)
		}
	}
	if err != nil {
		return nil, err
	}
	if isHttps {
		tlsConn, terr := wrapReplayTLS(conn, host, timeout)
		if terr != nil {
			_ = conn.Close()
			return nil, terr
		}
		conn = tlsConn
	}
	return conn, nil
}

func dialReplayHTTPProxy(u *url.URL, targetHost string, targetPort int, timeout time.Duration) (net.Conn, error) {
	proxyHost := u.Hostname()
	proxyPort := u.Port()
	if proxyPort == "" {
		if strings.EqualFold(u.Scheme, "https") {
			proxyPort = "443"
		} else {
			proxyPort = "8080"
		}
	}
	proxyAddr := net.JoinHostPort(proxyHost, proxyPort)
	conn, err := (&net.Dialer{Timeout: timeout}).Dial("tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(u.Scheme, "https") {
		tlsConn, terr := wrapReplayTLS(conn, proxyHost, timeout)
		if terr != nil {
			_ = conn.Close()
			return nil, terr
		}
		conn = tlsConn
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	target := net.JoinHostPort(targetHost, strconv.Itoa(targetPort))
	var req strings.Builder
	req.WriteString("CONNECT " + target + " HTTP/1.1\r\n")
	req.WriteString("Host: " + target + "\r\n")
	if u.User != nil {
		user := u.User.Username()
		pass, _ := u.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
		req.WriteString("Proxy-Authorization: Basic " + token + "\r\n")
	}
	req.WriteString("\r\n")
	if _, werr := io.WriteString(conn, req.String()); werr != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("发送代理 CONNECT 失败: %v", werr)
	}
	br := bufio.NewReader(conn)
	statusLine, rerr := br.ReadString('\n')
	if rerr != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("读取代理 CONNECT 响应失败: %v", rerr)
	}
	for {
		line, herr := br.ReadString('\n')
		if herr != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("读取代理 CONNECT 响应头失败: %v", herr)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	fields := strings.Fields(statusLine)
	code := 0
	if len(fields) >= 2 {
		code, _ = strconv.Atoi(fields[1])
	}
	if code < 200 || code >= 300 {
		_ = conn.Close()
		return nil, fmt.Errorf("HTTP 代理拒绝连接: %s", strings.TrimSpace(statusLine))
	}
	_ = conn.SetDeadline(time.Time{})
	return &replayBufferedConn{Conn: conn, r: br}, nil
}

func dialReplaySOCKS5(u *url.URL, targetHost string, targetPort int, timeout time.Duration) (net.Conn, error) {
	proxyHost := u.Hostname()
	proxyPort := u.Port()
	if proxyPort == "" {
		proxyPort = "1080"
	}
	proxyAddr := net.JoinHostPort(proxyHost, proxyPort)
	var auth *xproxy.Auth
	if u.User != nil {
		pass, _ := u.User.Password()
		auth = &xproxy.Auth{User: u.User.Username(), Password: pass}
	}
	dialer, err := xproxy.SOCKS5("tcp", proxyAddr, auth, &net.Dialer{Timeout: timeout})
	if err != nil {
		return nil, err
	}
	conn, err := dialer.Dial("tcp", net.JoinHostPort(targetHost, strconv.Itoa(targetPort)))
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// ─────────────────────────────────────────────
// HTTP 响应流分帧
// ─────────────────────────────────────────────

type replayRespStream struct {
	conn    net.Conn
	buf     []byte
	eof     bool
	readErr error
}

func (s *replayRespStream) fill(deadline time.Time) error {
	if s.eof {
		return io.EOF
	}
	if s.readErr != nil {
		return s.readErr
	}
	if s.conn != nil {
		_ = s.conn.SetReadDeadline(deadline)
	}
	tmp := make([]byte, 64*1024)
	n, err := s.conn.Read(tmp)
	if n > 0 {
		s.buf = append(s.buf, tmp[:n]...)
	}
	if err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return errReplayReadTimeout
		}
		if errors.Is(err, io.EOF) {
			s.eof = true
			return io.EOF
		}
		s.eof = true
		s.readErr = err
		return err
	}
	return nil
}

func drainReplayRespStream(s *replayRespStream, wait time.Duration) []byte {
	if len(s.buf) > 0 {
		out := append([]byte{}, s.buf...)
		s.buf = nil
		return out
	}
	if s.eof || s.readErr != nil {
		return nil
	}
	deadline := time.Now().Add(wait)
	var out []byte
	tmp := make([]byte, 64*1024)
	for {
		if s.conn != nil {
			_ = s.conn.SetReadDeadline(deadline)
		}
		n, err := s.conn.Read(tmp)
		if n > 0 {
			out = append(out, tmp[:n]...)
			continue
		}
		if err != nil {
			break
		}
		if time.Now().After(deadline) {
			break
		}
	}
	return out
}

func findReplayHeaderEnd(buf []byte) (int, int) {
	i1 := bytes.Index(buf, []byte("\r\n\r\n"))
	i2 := bytes.Index(buf, []byte("\n\n"))
	if i1 >= 0 && (i2 < 0 || i1 <= i2) {
		return i1, 4
	}
	if i2 >= 0 {
		return i2, 2
	}
	return -1, 0
}

func findReplayLine(data []byte, pos int) (lineEnd int, nextPos int, line string, ok bool) {
	if pos >= len(data) {
		return 0, 0, "", false
	}
	idx := bytes.IndexByte(data[pos:], '\n')
	if idx < 0 {
		return 0, 0, "", false
	}
	lineEnd = pos + idx
	nextPos = lineEnd + 1
	end := lineEnd
	if end > pos && data[end-1] == '\r' {
		end--
	}
	return lineEnd, nextPos, string(data[pos:end]), true
}

func parseReplayStatusLine(header []byte) (statusLine string, statusCode int, statusText string, ok bool) {
	text := strings.ReplaceAll(string(header), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for _, ln := range lines {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		fields := strings.Fields(s)
		if len(fields) < 2 || !strings.HasPrefix(strings.ToUpper(fields[0]), "HTTP/") {
			return "", 0, "", false
		}
		code, err := strconv.Atoi(fields[1])
		if err != nil || code < 100 || code > 999 {
			return "", 0, "", false
		}
		return s, code, strings.TrimSpace(strings.Join(fields[1:], " ")), true
	}
	return "", 0, "", false
}

func parseReplayHeaderMap(header []byte) map[string][]string {
	out := make(map[string][]string)
	lines := strings.Split(strings.ReplaceAll(string(header), "\r\n", "\n"), "\n")
	started := false
	for _, ln := range lines {
		if !started {
			if strings.TrimSpace(ln) != "" {
				started = true
			}
			continue
		}
		if strings.TrimSpace(ln) == "" {
			break
		}
		colon := strings.IndexByte(ln, ':')
		if colon <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(ln[:colon]))
		v := strings.TrimSpace(ln[colon+1:])
		out[k] = append(out[k], v)
	}
	return out
}

func parseReplayContentLength(values []string) (int, bool) {
	for _, v := range values {
		first := strings.TrimSpace(strings.SplitN(v, ",", 2)[0])
		n, err := strconv.Atoi(first)
		if err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

func analyzeReplayChunked(data []byte, bodyStart int) (end int, needMore bool, bad bool) {
	pos := bodyStart
	for {
		_, nextPos, line, ok := findReplayLine(data, pos)
		if !ok {
			return 0, true, false
		}
		sizePart := strings.TrimSpace(strings.SplitN(line, ";", 2)[0])
		if sizePart == "" {
			return 0, false, true
		}
		size, err := strconv.ParseInt(sizePart, 16, 64)
		if err != nil || size < 0 {
			return 0, false, true
		}
		pos = nextPos
		if size == 0 {
			for {
				_, np, tl, ok := findReplayLine(data, pos)
				if !ok {
					return 0, true, false
				}
				pos = np
				if tl == "" {
					return pos, false, false
				}
			}
		}
		if size > int64(len(data)) || int64(len(data)-pos) < size {
			return 0, true, false
		}
		pos += int(size)
		if pos >= len(data) {
			return 0, true, false
		}
		if data[pos] == '\r' {
			if pos+1 >= len(data) {
				return 0, true, false
			}
			if data[pos+1] != '\n' {
				return 0, false, true
			}
			pos += 2
		} else if data[pos] == '\n' {
			pos++
		} else {
			return 0, false, true
		}
	}
}

// parseNextReplayHTTPResponse 从共享连接流中解析一个完整 HTTP 响应（含 1xx 中间响应前缀）。
// 返回 raw 为本次消费的原始字节（可能包含 1xx + 最终响应）；出错时若已收到部分字节也会一并返回。
func parseNextReplayHTTPResponse(s *replayRespStream, method string, timeout time.Duration) (raw []byte, statusLine, statusText string, statusCode int, err error) {
	deadline := time.Now().Add(timeout)
	var prefix []byte

	failPartial := func(e error) ([]byte, string, string, int, error) {
		out := append(append([]byte{}, prefix...), s.buf...)
		s.buf = nil
		return out, statusLine, statusText, statusCode, e
	}

	for {
		// 跳过响应前导空行（部分服务器会先发一个 CRLF）
		if len(prefix) == 0 {
			for len(s.buf) > 0 && (s.buf[0] == '\r' || s.buf[0] == '\n') {
				s.buf = s.buf[1:]
			}
		}
		hdrEnd, sepLen := findReplayHeaderEnd(s.buf)
		if hdrEnd < 0 {
			if s.eof || s.readErr != nil {
				if len(s.buf) > 0 || len(prefix) > 0 {
					return failPartial(io.ErrUnexpectedEOF)
				}
				if s.readErr != nil {
					return nil, "", "", 0, s.readErr
				}
				return nil, "", "", 0, io.EOF
			}
			if ferr := s.fill(deadline); ferr != nil {
				if errors.Is(ferr, errReplayReadTimeout) {
					if len(s.buf) > 0 || len(prefix) > 0 {
						return failPartial(errReplayReadTimeout)
					}
					return nil, "", "", 0, errReplayReadTimeout
				}
				if len(s.buf) > 0 || len(prefix) > 0 {
					return failPartial(ferr)
				}
				return nil, "", "", 0, ferr
			}
			continue
		}

		headerBytes := s.buf[:hdrEnd]
		sl, code, st, ok := parseReplayStatusLine(headerBytes)
		if !ok {
			out := append(append([]byte{}, prefix...), s.buf...)
			s.buf = nil
			return out, "", "Unknown", 0, fmt.Errorf("响应状态行解析失败")
		}
		statusLine, statusCode, statusText = sl, code, st

		// 1xx 中间响应（100 Continue 等）：不消耗一个请求配额，拼到本包响应前缀后继续解析最终响应
		if code >= 100 && code < 200 && code != 101 {
			prefix = append(prefix, s.buf[:hdrEnd+sepLen]...)
			s.buf = s.buf[hdrEnd+sepLen:]
			continue
		}

		headers := parseReplayHeaderMap(headerBytes)
		bodyStart := hdrEnd + sepLen
		noBody := strings.EqualFold(method, "HEAD") || code == 204 || code == 304 || code == 205 || code == 101
		if noBody {
			out := append(append([]byte{}, prefix...), s.buf[:bodyStart]...)
			s.buf = s.buf[bodyStart:]
			return out, statusLine, statusText, statusCode, nil
		}

		chunked := false
		for _, v := range headers["transfer-encoding"] {
			if strings.Contains(strings.ToLower(v), "chunked") {
				chunked = true
				break
			}
		}
		if chunked {
			for {
				end, needMore, bad := analyzeReplayChunked(s.buf, bodyStart)
				if bad {
					out := append(append([]byte{}, prefix...), s.buf...)
					s.buf = nil
					return out, statusLine, statusText, statusCode, fmt.Errorf("响应 chunked 编码解析失败")
				}
				if !needMore {
					out := append(append([]byte{}, prefix...), s.buf[:end]...)
					s.buf = s.buf[end:]
					return out, statusLine, statusText, statusCode, nil
				}
				if s.eof || s.readErr != nil {
					e := io.ErrUnexpectedEOF
					if s.readErr != nil {
						e = s.readErr
					}
					return failPartial(e)
				}
				if ferr := s.fill(deadline); ferr != nil {
					return failPartial(ferr)
				}
			}
		}

		if cl, ok := parseReplayContentLength(headers["content-length"]); ok {
			end := bodyStart + cl
			for len(s.buf) < end {
				if s.eof || s.readErr != nil {
					e := io.ErrUnexpectedEOF
					if s.readErr != nil {
						e = s.readErr
					}
					return failPartial(e)
				}
				if ferr := s.fill(deadline); ferr != nil {
					return failPartial(ferr)
				}
			}
			out := append(append([]byte{}, prefix...), s.buf[:end]...)
			s.buf = s.buf[end:]
			return out, statusLine, statusText, statusCode, nil
		}

		// 无 Content-Length 且非 chunked：close-delimited（读到服务器关闭或超时）
		for {
			if s.eof || s.readErr != nil {
				break
			}
			if ferr := s.fill(deadline); ferr != nil {
				break
			}
		}
		out := append(append([]byte{}, prefix...), s.buf...)
		s.buf = nil
		return out, statusLine, statusText, statusCode, nil
	}
}

func parseReplayRawResponseStatus(raw []byte) (statusLine, statusText string) {
	text := strings.TrimLeft(string(raw), "\r\n")
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	line := strings.TrimSpace(strings.TrimRight(text, "\r"))
	if line == "" {
		return "", "Unknown"
	}
	fields := strings.Fields(line)
	if len(fields) >= 2 && strings.HasPrefix(strings.ToUpper(fields[0]), "HTTP/") {
		return line, strings.TrimSpace(strings.Join(fields[1:], " "))
	}
	return line, "Unknown"
}
