package scanFun

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ──────────────────────────────────────────────────────────────────────────────
// 请求行“绝对形式”兼容（对齐 Burp，2026-12-26）
//
// 代理抓到的包常见：`GET http://10.10.10.192:811/search.php HTTP/1.1`。Burp 的规则：
//   - 绝对 URL 的主机与 Host 头（或连接目标）一致 → 剔除 scheme://host:port，只发路径；
//   - 不一致                              → 请求行**原样**（仍带绝对 URL）发给 Host 头 / 连接目标。
//
// 连接目标始终以顶部「真实连接地址」标签（TargetHost）为准，标签为空才用 Host 头 ——
// Host 头篡改验证等场景依赖这一点（TCP 连的是标签地址，报文 Host 头原样发出）。
// ──────────────────────────────────────────────────────────────────────────────

// replayURLForTarget 返回：urlOut 请求行应使用的 URL；matched 主机是否一致；absolute 是否为绝对形式。
func replayURLForTarget(targetHost, urlStr, hostHeader string) (urlOut string, matched bool, absolute bool) {
	urlStr = strings.TrimSpace(urlStr)
	u, err := url.Parse(urlStr)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return urlStr, false, false // 普通 origin 形式（/path?x）或解析不了：原样
	}
	same := func(a, b string) bool {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	matched = same(u.Host, hostOnlyFromTarget(targetHost)) || (hostHeader != "" && same(u.Host, hostHeader))
	if matched {
		if out := u.RequestURI(); out != "" {
			return out, true, true
		}
		return "/", true, true
	}
	return urlStr, false, true
}

// replayURLPathOf 绝对 URL 的路径部分（解析失败返回原串）
func replayURLPathOf(urlStr string) (string, bool) {
	if u, err := url.Parse(strings.TrimSpace(urlStr)); err == nil && u.Scheme != "" && u.Host != "" {
		if out := u.RequestURI(); out != "" {
			return out, true
		}
		return "/", true
	}
	return urlStr, false
}

// hostOnlyFromTarget 去掉连接目标上的 scheme（历史数据里 Host 头可能带 http://），只留 host[:port]
func hostOnlyFromTarget(targetHost string) string {
	s := strings.TrimSpace(targetHost)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

// replayTargetOf 连接目标：真实连接地址标签优先，其次 Host 头
func replayTargetOf(targetHost, hostHeader string) string {
	if s := strings.TrimSpace(targetHost); s != "" {
		return s
	}
	return strings.TrimSpace(hostHeader)
}

var errReplayNoTarget = errors.New("无法确定连接目标（真实连接地址与 Host 头均为空）")

// absoluteFormRawRequest 把报文整理成可直接写入连接的字节：头块行尾统一成 CRLF（源站普遍不认纯 LF）、
// 末尾缺空行则补上；请求行（含绝对 URL）、Host 头、正文都不改。
func absoluteFormRawRequest(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	headEnd, sep := -1, ""
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		headEnd, sep = i, "\r\n"
	} else if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		headEnd, sep = i, "\n"
	}
	if headEnd < 0 {
		head := normalizeReplayHeadCRLF(bytes.TrimRight(raw, "\r\n"))
		return append(head, '\r', '\n', '\r', '\n')
	}
	head := normalizeReplayHeadCRLF(raw[:headEnd])
	out := make([]byte, 0, len(raw)+4)
	out = append(out, head...)
	out = append(out, '\r', '\n', '\r', '\n')
	out = append(out, raw[headEnd+2*len(sep):]...) // 正文原样（分隔符是两个 sep）
	return out
}

func normalizeReplayHeadCRLF(head []byte) []byte {
	head = append([]byte{}, head...)
	if bytes.Contains(head, []byte("\r\n")) {
		return head
	}
	return bytes.ReplaceAll(head, []byte("\n"), []byte("\r\n"))
}

// rawExchangeOnce 在一条新连接上原样写入请求并读回**一个** HTTP 响应。
// proxy 为空 = 直连；否则 http(s):// 走 CONNECT、socks5:// 走 SOCKS5（与复用连接同一套拨号）。
// 读超时/连接被关闭时若已拿到部分字节，照样返回（partial=true），不丢证据。
func rawExchangeOnce(targetHost string, isHttps bool, proxy string, raw []byte, timeout time.Duration) (resp []byte, statusLine, statusText string, partial bool, err error) {
	host := strings.Trim(hostOnlyFromTarget(targetHost), "[]")
	if host == "" {
		return nil, "", "", false, errReplayNoTarget
	}
	h, p, splitErr := net.SplitHostPort(host)
	if splitErr != nil {
		h = host
	}
	port := 0
	if splitErr == nil {
		port, _ = strconv.Atoi(p)
	}
	if port == 0 {
		if isHttps {
			port = 443
		} else {
			port = 80
		}
	}
	conn, err := dialReplayReuseConn(proxy, h, port, isHttps, replayReuseDialTimeout)
	if err != nil {
		return nil, "", "", false, err
	}
	defer conn.Close()
	items := []conf.HttpReplayReuseItem{{RequestBytes: absoluteFormRawRequest(raw)}}
	replayReuseExchange(conn, items, []string{extractReplayMethod(raw)}, timeout, 0, func(i int, r replayReuseResult) {
		if len(r.Raw) > 0 {
			resp, statusLine, statusText, partial = r.Raw, r.StatusLine, r.StatusText, r.Err != nil
		}
	})
	if len(resp) == 0 {
		return nil, "", "", false, errReplayNoResponse
	}
	return resp, statusLine, statusText, partial, nil
}

var errReplayNoResponse = errors.New("未收到响应（连接被关闭或读取超时）")

// ──────────────────────────────────────────────────────────────────────────────
// 单包重放：绝对形式 + 主机不一致 → 请求行原样发给连接目标，原始响应字节回传（GUI 原样展示）
// ──────────────────────────────────────────────────────────────────────────────

func httpReplayAbsoluteForm(tcpData conf.TcpDataType, replayHttp conf.HttpReplayData, hostHeader string, timeoutSec int) {
	target := replayTargetOf(replayHttp.TargetHost, hostHeader)
	timeout := time.Duration(timeoutSec) * time.Second
	if timeout <= 0 {
		timeout = replayReuseReadTimeout
	}
	rawResp, statusLine, statusText, _, err := rawExchangeOnce(target, replayHttp.IsHttps, replayHttp.ProxyUrl, replayHttp.RequestBytes, timeout)
	if err != nil {
		replayHttp.Status = "error"
		replayHttp.ResponseBody = []byte(err.Error())
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", replayHttp)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-03"}, "", replayHttp.IdeTraffic, err)
		return
	}
	replayHttp.Status = statusText
	replayHttp.RawResponse = rawResp
	replayHttp.ResponseBody = rawResp
	replayHttp.StatusLine = statusLine
	replayHttp.ResponseHeaderByte = rawResp
	_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-suss", tcpData.Command4Str, "", "httpReplay-suss", replayHttp)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-04"}, "", replayHttp.IdeTraffic,
		target+"（请求行为绝对形式且主机与 Host 头不一致，已按 Burp 行为原样发送）")
}

// ──────────────────────────────────────────────────────────────────────────────
// 爆破：绝对形式 + 主机不一致 → 同样原样发送，再把原始响应拆成 T.HttpResponse（爆破引擎按原有字段判定）
// ──────────────────────────────────────────────────────────────────────────────

func bruteSendRawAbsolute(reqText string, isHttps bool, timeoutSec int, proxy string, targetHost string, hostHeader string) (error, *T.HttpResponse) {
	target := replayTargetOf(targetHost, hostHeader)
	if strings.TrimSpace(target) == "" {
		return errReplayNoTarget, nil
	}
	timeout := time.Duration(timeoutSec) * time.Second
	if timeout <= 0 {
		timeout = replayReuseReadTimeout
	}
	start := time.Now()
	rawResp, statusLine, statusText, _, err := rawExchangeOnce(target, isHttps, proxy, []byte(reqText), timeout)
	if err != nil {
		return err, nil
	}
	return nil, httpResponseFromRaw(rawResp, statusLine, statusText, time.Since(start))
}

// httpResponseFromRaw 把原始响应拆成 T.HttpResponse：chunked 解帧、gzip/deflate 解压（与 net/http 客户端默认行为一致）
func httpResponseFromRaw(raw []byte, statusLine, statusText string, cost time.Duration) *T.HttpResponse {
	resp := &T.HttpResponse{
		Headers:    map[string][]string{},
		HeadersMap: map[string]string{},
		StatusLine: statusLine,
		Status:     statusText,
		Proto:      "HTTP/1.1",
		CostTime:   cost.Milliseconds(),
	}
	head, body := splitReplayRawResponse(raw)
	if _, code, st, ok := parseReplayStatusLine(head); ok {
		resp.StatusCode = code
		if resp.Status == "" {
			resp.Status = st
		}
	}
	if resp.Status == "" {
		resp.Status = "Unknown"
	}
	lines := strings.Split(strings.ReplaceAll(string(head), "\r\n", "\n"), "\n")
	if len(lines) > 0 {
		if i := strings.IndexByte(lines[0], ' '); i > 0 {
			resp.Proto = lines[0][:i]
		}
		resp.RawHeaders = strings.TrimSuffix(strings.Join(lines[1:], "\n"), "\n")
	}
	var cookies []string
	for _, ln := range lines[1:] {
		colon := strings.IndexByte(ln, ':')
		if strings.TrimSpace(ln) == "" || colon <= 0 {
			continue
		}
		k, v := strings.TrimSpace(ln[:colon]), strings.TrimSpace(ln[colon+1:])
		resp.Headers[k] = append(resp.Headers[k], v)
		resp.HeadersMap[k] = v
		if strings.EqualFold(k, "Set-Cookie") {
			cookies = append(cookies, strings.TrimSpace(strings.SplitN(v, ";", 2)[0]))
		}
	}
	resp.Cookie = strings.Join(cookies, "; ")

	if strings.Contains(strings.ToLower(resp.HeadersMap["Transfer-Encoding"]), "chunked") {
		body = dechunkReplayBody(body)
	}
	switch strings.ToLower(strings.TrimSpace(resp.HeadersMap["Content-Encoding"])) {
	case "gzip":
		if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
			if d, err := io.ReadAll(zr); err == nil {
				body = d
			}
		}
	case "deflate":
		if fr := flate.NewReader(bytes.NewReader(body)); fr != nil {
			if d, err := io.ReadAll(fr); err == nil {
				body = d
			}
		}
	}
	resp.Body = body
	return resp
}

func splitReplayRawResponse(raw []byte) (head, body []byte) {
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		return raw[:i], raw[i+4:]
	}
	if i := bytes.Index(raw, []byte("\n\n")); i >= 0 {
		return raw[:i], raw[i+2:]
	}
	return raw, nil
}

// dechunkReplayBody 解 chunked 编码（忽略扩展名，丢弃 trailer）
func dechunkReplayBody(body []byte) []byte {
	var out []byte
	pos := 0
	for pos < len(body) {
		nl := bytes.IndexByte(body[pos:], '\n')
		if nl < 0 {
			break
		}
		sizePart := strings.TrimSpace(strings.SplitN(string(body[pos:pos+nl]), ";", 2)[0])
		size, err := strconv.ParseInt(sizePart, 16, 64)
		pos += nl + 1
		if err != nil || size == 0 {
			break
		}
		end := pos + int(size)
		if end > len(body) {
			out = append(out, body[pos:]...)
			break
		}
		out = append(out, body[pos:end]...)
		pos = end
		if pos < len(body) && body[pos] == '\r' {
			pos++
		}
		if pos < len(body) && body[pos] == '\n' {
			pos++
		}
	}
	return out
}
