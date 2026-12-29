package scanFun

// 数据包重放：WebSocket 升级握手（2026-12-27）。
//
// 背景：「扫描URL」里的握手包（`GET /quote` + `Upgrade: websocket`）发送到重放模块后根本重放
// 不成功——旧实现用 Go http.Client 发请求，上游回 101 后把连接当"响应体"一直读（WebSocket
// 长连接永远读不到头），最终超时/报错。
//
// 现在：握手报文按**原始字节**发送（复用连接重放同一套拨号：全局出口代理 / 真实连接地址 /
// HTTPS），读到 101 的响应头就立即定稿回传，并带上 IsWebSocket=true 与 ws(s):// 地址——
// GUI 据此转入 WebSocket 会话（ReplayWebSocket 用同一地址 + 握手头建立连接收发消息）。
// 非 101（服务端拒绝升级）按普通响应原样回传。

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// replayWsHandshakeTimeout 等握手响应的上限（正常几十毫秒；出口代理链路可能较慢）。
const replayWsHandshakeTimeout = 30 * time.Second

// isWebSocketUpgradeRequest 判断重放报文是否为 WebSocket 升级握手
// （Connection / Upgrade 按逗号分隔的 token 列表比较）。headers 是逐行的请求头文本。
func isWebSocketUpgradeRequest(headers string) bool {
	var connection, upgrade []string
	for _, line := range strings.Split(headers, "\n") {
		line = strings.TrimRight(line, "\r")
		i := strings.IndexByte(line, ':')
		if i <= 0 {
			continue
		}
		name, value := strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
		switch strings.ToLower(name) {
		case "connection":
			connection = append(connection, value)
		case "upgrade":
			upgrade = append(upgrade, value)
		}
	}
	return headerListHasToken(connection, "upgrade") && headerListHasToken(upgrade, "websocket")
}

func headerListHasToken(values []string, token string) bool {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// replayRequestTarget 取请求行的请求目标（origin-form / absolute-form 原样）。
func replayRequestTarget(raw []byte) string {
	first := raw
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		first = raw[:i]
	}
	fields := strings.Fields(strings.TrimRight(string(first), "\r"))
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
}

// replayWSPath 取握手请求行里的路径 + 查询（absolute-form 剔除 scheme://host[:port]）。
func replayWSPath(target string) string {
	if i := strings.Index(target, "://"); i >= 0 {
		rest := target[i+3:]
		if j := strings.IndexAny(rest, "/?"); j >= 0 {
			return rest[j:]
		}
		return "/"
	}
	if !strings.HasPrefix(target, "/") {
		return "/" + target
	}
	return target
}

// stripReplayAbsoluteForm 请求行是 absolute-form 时剔除 scheme://host[:port] 只留路径
// （源站一般不认绝对形式；行尾沿用原请求行的）。origin-form 原样返回。
func stripReplayAbsoluteForm(raw []byte) []byte {
	lineEnd := bytes.IndexByte(raw, '\n')
	if lineEnd < 0 {
		return raw
	}
	lineBytes := raw[:lineEnd]
	ending := "\n"
	if bytes.HasSuffix(lineBytes, []byte("\r")) {
		ending = "\r\n"
	}
	fields := strings.Fields(string(lineBytes))
	if len(fields) < 3 || !strings.Contains(fields[1], "://") {
		return raw
	}
	first := []byte(fields[0] + " " + replayWSPath(fields[1]) + " " + fields[2] + ending)
	return append(first, raw[lineEnd+1:]...)
}

// httpReplayWebSocketHandshake 原始发送握手报文并把响应头回传。
func httpReplayWebSocketHandshake(tcpData conf.TcpDataType, replayHttp conf.HttpReplayData, raw []byte) {
	fail := func(err error) {
		replayHttp.Status = "error"
		replayHttp.ResponseHeaderByte = []byte(err.Error())
		replayHttp.ResponseBody = replayHttp.ResponseHeaderByte
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", replayHttp)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-03"}, "", replayHttp.IdeTraffic, err)
	}

	wsPath := replayWSPath(replayRequestTarget(raw))
	target, err := parseReplayReuseTarget(replayHttp.TargetHost, raw, replayHttp.IsHttps)
	if err != nil {
		fail(err)
		return
	}
	conn, err := dialReplayReuseConn(replayHttp.ProxyUrl, target.Host, target.Port, target.IsHttps, 15*time.Second)
	if err != nil {
		fail(err)
		return
	}
	defer conn.Close()

	if _, err := conn.Write(stripReplayAbsoluteForm(raw)); err != nil {
		fail(err)
		return
	}

	stream := &replayRespStream{conn: conn}
	out, statusLine, _, code, err := parseNextReplayHTTPResponse(stream, "GET", replayWsHandshakeTimeout)
	if err != nil {
		fail(err)
		return
	}

	// ResponseRawHeaders：不含状态行的协议头（与普通重放同口径）
	rawHeaders := ""
	if i := bytes.IndexByte(out, '\n'); i >= 0 {
		rawHeaders = string(out[i+1:])
	}
	replayHttp.Status = "success"
	replayHttp.StatusLine = statusLine
	replayHttp.ResponseRawHeaders = T.ToStr(rawHeaders)
	replayHttp.ResponseHeaderByte = out
	replayHttp.ResponseBody = nil
	replayHttp.RawResponse = out
	replayHttp.IsWebSocket = code == http.StatusSwitchingProtocols
	if replayHttp.IsWebSocket {
		wsScheme := "ws"
		if target.IsHttps {
			wsScheme = "wss"
		}
		// 默认端口省略（ws→80 / wss→443）
		authority := target.Host
		if !(wsScheme == "ws" && target.Port == 80) && !(wsScheme == "wss" && target.Port == 443) {
			authority = target.Host + ":" + strconv.Itoa(target.Port)
		}
		replayHttp.WsUrl = wsScheme + "://" + authority + wsPath
	}
	_ = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-suss", tcpData.Command4Str, "", "httpReplay-suss", replayHttp)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-04"}, "", replayHttp.IdeTraffic, replayHttp.WsUrl)
}
