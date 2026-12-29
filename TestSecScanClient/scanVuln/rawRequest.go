package scanVuln

// rawRequest.go —— 原始报文发送（2026-12-26）
//
// 为什么需要：yaml 引擎的请求一律经 T.ToHttpRequest → T.HttpUrlStruct 走标准 HTTP 客户端，
// Go 会规范化报文（补/改协议头、重排 Content-Length、拒绝畸形行），**发不出** HTTP 请求走私这类检测
// 所需的"畸形/粘包"请求。请求步骤声明 `Unsafe: true` 后改走这里：
//
//   - PostData 里写**完整请求原文**（请求行 + 协议头 + 空行 + 体），仍先走模板渲染
//    （{{BaseURL}}/{{Host}}/{{randAlpha:8}}/$变量 均可用），再按**字节原样**写入 TCP；
//   - `ReuseConn: "reuse"` 复用上一个原始报文步骤的连接（同一条 TCP 连接上连续写入），
//     "" / 其它值 = 本步骤新开一条连接。 smuggle 检测的经典两步（先发探测包、再发正常请求
//     看是否拿到"被走私请求"的响应）就靠它；
//   - 响应 = **同一连接上在等待窗口内收到的全部内容**（含被走私出来的后续响应），
//     原始字节放进 HttpResponse.Body，匹配规则用 regex/contains 判定（如统计状态行个数）；
//     解析出的**响应个数**写入模板上下文 `{{resp:N:count}}`。
//
// 代理：任务配置了下游代理（如 Burp）时经 HTTP 代理的 CONNECT 隧道转发，报文不变；
// HTTPS 目标在隧道内再做 TLS 握手。

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	T "github.com/xsssql/tools/tools"

	conf "github.com/TestSecScanClient/confType"
)

const (
	// rawReuse ReuseConn 取值：复用上一个原始报文步骤的连接
	rawReuse = "reuse"
	// rawDefaultReadWait 发完请求后持续读取响应的空闲窗口：超过这么久没有新数据就认为对方说完了
	rawDefaultReadWait = 3 * time.Second
	// rawMaxResponses 单次读取最多解析多少个响应（防止服务端刷响应把内存打满）
	rawMaxResponses = 32
	// rawMaxBuffer 单次读取的原始字节上限（4MB，走私检测的响应都很小）
	rawMaxBuffer = 4 << 20
)

// normalizeRawRequest 把请求原文里的裸 LF 统一成 CRLF（编辑器里手写的是 LF，HTTP/1.1 报文行必须是 CRLF，
// 否则部分服务端会把整个头当一行处理）。已是 CRLF 的行不动。
func normalizeRawRequest(raw string) string {
	return strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", "\r\n")
}

// splitRawRequest 把请求原文拆成 请求方法 / 请求目标 / 协议头文本 / 请求体，供全局过滤门禁、
// 流量 Hook 与证据快照使用（这些组件按"方法+URL+头+体"的字段形态工作，不看报文原文）。
func splitRawRequest(raw string) (method, target, headerText string, body []byte) {
	head := raw
	if i := strings.Index(raw, "\r\n\r\n"); i >= 0 {
		head, body = raw[:i], []byte(raw[i+4:])
	} else if i := strings.Index(raw, "\n\n"); i >= 0 {
		head, body = raw[:i], []byte(raw[i+2:])
	}
	lines := strings.Split(head, "\n")
	if len(lines) > 0 {
		parts := strings.Fields(strings.TrimSpace(lines[0]))
		if len(parts) >= 2 {
			method, target = parts[0], parts[1]
		}
		headerText = strings.Join(lines[1:], "\n")
	}
	if method == "" {
		method = "GET"
	}
	return method, target, strings.TrimSpace(headerText), body
}

// rawTarget 从扫描基址取 主机 / 端口 / 是否 TLS。
func (s *Scanner) rawTarget() (host, port, scheme string, err error) {
	u, perr := url.Parse(s.baseURL)
	if perr != nil || u.Host == "" {
		return "", "", "", fmt.Errorf("无法从扫描基址确定原始报文目标: %q", s.baseURL)
	}
	scheme = strings.ToLower(u.Scheme)
	host = u.Hostname()
	port = u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return host, port, scheme, nil
}

// dialRawConn 为原始报文建立到目标的连接（直连或经 HTTP 代理 CONNECT 隧道），HTTPS 目标完成 TLS 握手。
func (s *Scanner) dialRawConn(host, port, scheme string) (net.Conn, error) {
	addr := net.JoinHostPort(host, port)
	timeout := time.Duration(s.opt.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	var conn net.Conn
	var err error
	if proxy := strings.TrimSpace(s.opt.Proxy); proxy != "" {
		conn, err = dialRawViaProxy(proxy, addr, timeout)
	} else {
		conn, err = net.DialTimeout("tcp", addr, timeout)
	}
	if err != nil {
		return nil, err
	}
	if scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, InsecureSkipVerify: s.opt.IgnoreCertErrors})
		_ = conn.SetDeadline(time.Now().Add(timeout))
		if err := tlsConn.Handshake(); err != nil {
			_ = conn.Close()
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		return tlsConn, nil
	}
	return conn, nil
}

// dialRawViaProxy 经 HTTP 代理建立到 addr 的 CONNECT 隧道（http:// 与带认证的代理都支持）。
func dialRawViaProxy(proxy, addr string, timeout time.Duration) (net.Conn, error) {
	pu, err := url.Parse(proxy)
	if err != nil {
		return nil, fmt.Errorf("代理地址无效: %w", err)
	}
	proxyAddr := pu.Host
	if !strings.Contains(proxyAddr, ":") && pu.Port() == "" && pu.Hostname() != "" {
		proxyAddr = net.JoinHostPort(pu.Hostname(), "8080")
	}
	conn, err := net.DialTimeout("tcp", proxyAddr, timeout)
	if err != nil {
		return nil, fmt.Errorf("连接代理失败: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()

	var sb strings.Builder
	sb.WriteString("CONNECT " + addr + " HTTP/1.1\r\nHost: " + addr + "\r\nProxy-Connection: keep-alive\r\n")
	if pu.User != nil {
		pw, _ := pu.User.Password()
		sb.WriteString("Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(pu.User.Username()+":"+pw)) + "\r\n")
	}
	sb.WriteString("\r\n")
	if _, err := conn.Write([]byte(sb.String())); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("向代理发送 CONNECT 失败: %w", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "CONNECT"})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("读取代理 CONNECT 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = conn.Close()
		return nil, fmt.Errorf("代理拒绝 CONNECT %s: %s", addr, resp.Status)
	}
	return conn, nil
}

// readRawResponses 在等待窗口内把连接上能读到的数据全部读完（对端关闭 / 出错 / 空闲超时都视为读完），
// 返回原始字节流。首个数据包到达前的等待上限取任务超时，之后每两个数据包之间最多空闲 rawDefaultReadWait。
func readRawResponses(conn net.Conn, firstWait, idleWait time.Duration) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 8192)
	wait := firstWait
	for int64(buf.Len()) < rawMaxBuffer {
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		n, err := conn.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
			wait = idleWait
		}
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return buf.Bytes(), nil // 空闲超时：对方说完了
			}
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrUnexpectedEOF) {
				return buf.Bytes(), nil // 对端关闭：读完
			}
			// 连接被重置等：已有数据就按"读完"处理，一个字节都没有才算失败
			if buf.Len() > 0 {
				return buf.Bytes(), nil
			}
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// parseRawResponses 逐个解析原始字节流里的 HTTP 响应。
//
// 返回：
//   - 首个响应（供状态码/协议头类规则使用，Body 为**完整原始字节流**，匹配规则据此判定）；
//   - 解析出的响应个数；
//   - 每个响应的原文切片（按到达顺序；请求走私检测里"一次写入读回多个响应"时，
//     漏洞详情据此把多出来的响应作为独立条目展示，见 buildDetailForSnapshots）。
//
// 一个合法响应都没有时返回状态码 0 的空响应，切片只有一段（全部原始字节）。
func parseRawResponses(raw []byte) (*T.HttpResponse, int, []string) {
	resp := &T.HttpResponse{Body: raw, StatusLine: ""}
	src := bytes.NewReader(raw)
	br := bufio.NewReader(src)
	// consumed：底层 reader 剩余 + bufio 预读缓冲 之外的字节就是已解析的部分
	consumed := func() int { return len(raw) - src.Len() - br.Buffered() }
	count := 0
	start := 0
	var parts []string
	var first *http.Response
	for count < rawMaxResponses {
		hr, err := http.ReadResponse(br, nil)
		if err != nil {
			break
		}
		// ReadResponse 返回时响应体还没读：不排空的话下一次读会撞上第一个响应的 body 字节
		_, _ = io.Copy(io.Discard, hr.Body)
		_ = hr.Body.Close()
		parts = append(parts, string(raw[start:consumed()]))
		start = consumed()
		count++
		if first == nil {
			first = hr
		}
	}
	if start < len(raw) {
		// 末尾解析不出完整响应的残留字节（半截响应 / 非 HTTP 数据）单独成段，不丢弃
		parts = append(parts, string(raw[start:]))
	}
	if len(parts) == 0 {
		parts = []string{""}
	}
	if first != nil {
		resp.StatusCode = first.StatusCode
		resp.Proto = first.Proto
		resp.Status = first.Status
		resp.StatusLine = responseStatusLine(&T.HttpResponse{StatusCode: first.StatusCode, Proto: first.Proto, Status: first.Status})
		resp.Headers = first.Header
		resp.HeadersMap = make(map[string]string, len(first.Header))
		var hb strings.Builder
		for k, vs := range first.Header {
			for _, v := range vs {
				resp.HeadersMap[k] = v
				hb.WriteString(k + ": " + v + "\r\n")
			}
		}
		resp.RawHeaders = strings.TrimRight(hb.String(), "\r\n")
	}
	return resp, count, parts
}

// closeRawConn 关闭并清空当前持有的原始报文连接（每趟开头、扫描器关闭时调用）。
func (s *Scanner) closeRawConn() {
	if s.rawConn != nil {
		_ = s.rawConn.Close()
		s.rawConn = nil
	}
}

// executeRawRequest 执行一个 `Unsafe: true` 的请求步骤：模板渲染 → 按字节直发 → 读全部响应。
func (s *Scanner) executeRawRequest(idx int, cfg conf.RequestConfig, ctx *TemplateContext, vuln *conf.VulnFormYaml, hookRules *conf.HookRules, packageNum *int64) (*T.HttpResponse, error) {
	const fn = "Scanner.executeRawRequest"

	ctx.setSnapshots(s.lastSnapshots)
	if cfg.AdditionalParams != "" {
		if err := s.tplEngine.ParseAdditionalParams(cfg.AdditionalParams, ctx); err != nil {
			_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-01"}, fn, err)
			return nil, err
		}
	}
	rendered, err := s.tplEngine.Render(cfg.PostData, ctx)
	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.executeRequest-04"}, fn, err)
		return nil, err
	}
	raw := normalizeRawRequest(rendered)
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("原始报文步骤的请求原文为空")
	}
	method, target, headerText, body := splitRawRequest(raw)

	// 任务级页面编码：与普通请求的 Body 同口径（UTF-8 站点恒等返回）
	raw = string(s.charset().Encode(raw))

	// 全局扫描过滤门禁 + 流量 Hook + 证据：按"方法+URL+头+体"的字段形态喂给既有组件
	reqParameter := T.HttpRequest{
		URL:              s.baseURL + target,
		Method:           method,
		PostData:         body,
		Headers:          headerText,
		Cookie:           ctx.cookiesHeader(),
		AllowRedirects:   false,
		Proxy:            s.opt.Proxy,
		Timeout:          s.opt.Timeout,
		MaxResponseSize:  s.opt.MaxResponseSize,
		IgnoreCertErrors: s.opt.IgnoreCertErrors,
	}
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.RawRequest-01"}, "",
		method, target, s.vulnRefOf(), s.opt.Proxy)
	if !gateAllowRequest(s.opt.TaskIde, s.opt.UUID, s.vulnRefOf(), &reqParameter) {
		return nil, errScanFilterBlocked
	}
	if strings.TrimSpace(cfg.PayloadJudgeKind) != "" {
		s.judgeKind = strings.ToLower(cfg.PayloadJudgeKind)
	}
	if strings.TrimSpace(cfg.PayloadJudgeItem) != "" {
		s.judgeItem = s.renderJudgeText(cfg.PayloadJudgeItem, ctx)
	}
	if strings.TrimSpace(cfg.PayloadJudgeHint) != "" {
		s.judgeHint = s.renderJudgeText(cfg.PayloadJudgeHint, ctx)
	}
	s.storeRequestInContext(ctx, idx, method, target)
	s.markOobSent(target, headerText, string(body))

	select {
	case <-s.ctx.Done():
		return nil, fmt.Errorf("任务已被取消")
	default:
	}
	if !taskHealthWait(s.opt.TaskIde, s.ctx) {
		return nil, fmt.Errorf("任务已停止或取消")
	}

	host, port, scheme, err := s.rawTarget()
	if err != nil {
		_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.RawRequest-03"}, fn, err)
		return nil, err
	}

	// 连接：reuse = 复用上一个原始报文步骤的连接；否则新开（并关掉上一条）
	reuse := strings.EqualFold(strings.TrimSpace(cfg.ReuseConn), rawReuse)
	if reuse && s.rawConn == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.RawRequest-04"}, "", idx+1)
		reuse = false
	}
	if !reuse {
		s.closeRawConn()
		conn, derr := s.dialRawConn(host, port, scheme)
		if derr != nil {
			_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.RawRequest-02"}, fn, derr)
			return nil, derr
		}
		s.rawConn = conn
	}

	*packageNum = *packageNum + 1
	start := time.Now()
	timeout := time.Duration(s.opt.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	var rawResp []byte
	connBroken := false
	_ = s.rawConn.SetWriteDeadline(time.Now().Add(timeout))
	if _, werr := s.rawConn.Write([]byte(raw)); werr != nil {
		// 复用连接时对端可能已在上一步后关闭（服务端拒绝走私前缀的典型表现）：按"无响应"处理，
		// 不是扫描错误——匹配规则靠状态码 0 / 空响应判负。
		connBroken = true
		rawResp = nil
	} else {
		var rerr error
		rawResp, rerr = readRawResponses(s.rawConn, timeout, rawDefaultReadWait)
		if rerr != nil {
			connBroken = true
		}
	}
	elapsed := time.Since(start)
	if connBroken {
		// 连接已不可用：关掉，后续 reuse 步骤退化为新建连接
		s.closeRawConn()
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.RawRequest-05"}, "", idx+1, target)
	}

	resp, count, parts := parseRawResponses(rawResp)
	resp.CostTime = elapsed.Milliseconds()
	s.rawRespIdx, s.rawRespBytes = idx, rawResp
	ctx.set(fmt.Sprintf("_resp_%d_count", idx), strconv.Itoa(count))
	taskHealthObserve(s.opt.TaskIde, target, nil, resp.StatusCode, elapsed)
	AutoHookHttpRequest(&reqParameter, resp, *vuln, hookRules, s.opt.TaskIde)

	snap := RequestResponseSnapshot{
		RequestMethod:  method,
		RequestURL:     target,
		RequestHeaders: headerText,
		RequestBody:    body,
		Cookie:         "",
		Response:       resp,
		ReqAt:          time.Now().UnixMilli(),
		ElapsedMs:      elapsed.Milliseconds(),
		RawText:        raw,
		Responses:      parts,
	}
	s.lastSnapshots = append(s.lastSnapshots, snap)
	if s.opt.SilentReport {
		s.allSnapshots = append(s.allSnapshots, snap)
	}
	return resp, nil
}
