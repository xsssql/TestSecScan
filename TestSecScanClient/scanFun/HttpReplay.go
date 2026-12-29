package scanFun

import (
	"encoding/json"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"net"
	"strings"
)

// httpReplay http重放
func httpReplay(conn net.Conn, tcpData conf.TcpDataType) {
	var replayHttp conf.HttpReplayData
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &replayHttp)
	if err != nil {
		replayHttp.Status = "error"
		replayHttp.ResponseHeaderByte = []byte(err.Error())
		replayHttp.IdeTraffic = T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "IdeTraffic")
		replayHttp.ResponseBody = replayHttp.ResponseHeaderByte
		err = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", replayHttp)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-01"}, "", replayHttp.IdeTraffic, err)
		return
	}

	// 复用连接批量重放（2026-12-22）：多个数据包在同一个 TCP 连接上按序原样发送
	if len(replayHttp.ReuseItems) > 0 {
		httpReplayReuse(tcpData, replayHttp)
		return
	}

	httpReq, err := common.ParseHTTPRequest(replayHttp.RequestBytes)
	if err != nil {
		replayHttp.Status = "error"
		replayHttp.ResponseHeaderByte = []byte(err.Error())
		replayHttp.ResponseBody = replayHttp.ResponseHeaderByte
		replayHttp.IdeTraffic = T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "IdeTraffic")
		if httpReq != nil {
			replayHttp.ResponseRawHeaders = T.ToStr(httpReq.RequestHeaders)
		}

		err = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", replayHttp)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-02"}, "", replayHttp.IdeTraffic, err)
		return
	}

	// WebSocket 升级握手（2026-12-27）：不能交给 Go http.Client（101 之后读"响应体"永不结束），
	// 按原始字节发送、读到 101 头就回传，GUI 转入 WebSocket 会话。见 HttpReplayWs.go。
	if isWebSocketUpgradeRequest(T.ToStr(httpReq.RequestHeaders)) {
		httpReplayWebSocketHandshake(tcpData, replayHttp, replayHttp.RequestBytes)
		return
	}

	// 连接地址：GUI 下发的「真实连接地址」覆写（2026-12-03，TargetHost 非空 = Host 头篡改验证）
	// 优先于报文 Host 头 —— 报文 Host 原样放进请求头（下面 T.HttpUrl 传的是 httpReq.RequestHeaders），
	// TCP 连接目标换成 TargetHost；两者允许不同正是本功能的目的。空 = 旧行为（按 Host 头连接）。
	hostDomain := strings.TrimSpace(replayHttp.TargetHost)
	if hostDomain == "" {
		hostDomain = string(httpReq.Host)
	}
	scheme := "http://"
	if replayHttp.IsHttps == true {
		scheme = "https://"
	}

	// 请求行是绝对形式（GET http://host:port/path HTTP/1.1）时的 Burp 式处理（2026-12-26）：
	//   · 主机与 Host 头 / 连接目标一致 → 剔除 scheme://host:port 只留路径（源站一般不认绝对形式）；
	//   · 不一致 → 请求行原样（仍带绝对 URL）发给连接目标（顶部「真实连接地址」优先，其次 Host 头）。
	reqURL, matched, absolute := replayURLForTarget(hostDomain, T.ToStr(httpReq.URL), strings.TrimSpace(string(httpReq.Host)))
	if absolute && !matched {
		httpReplayAbsoluteForm(tcpData, replayHttp, strings.TrimSpace(string(httpReq.Host)), 60)
		return
	}

	hostDomain = scheme + hostDomain + reqURL

	// 2026-10-20：节点侧重放必须使用下发的代理（来自「设置 > 基础设置 > 全局出口代理」，
	// 2026-11-01 前叫安全测试代理地址；控制器转发 httpReplay 时已按保存值权威覆写 ProxyUrl）。
	// 此前这里写死空串 ⇒ 即使 GUI 传了 ProxyUrl，远程节点重放仍然直连，用户设置的代理不生效。
	err, Response := T.HttpUrl(hostDomain, T.ToStr(httpReq.Method), httpReq.RequestBody, "", T.ToStr(httpReq.RequestHeaders), false, replayHttp.ProxyUrl, 60, 0, true)

	reqHead := []byte(Response.StatusLine + Response.RawHeaders + "\r\n\r\n")
	replayHttp.ResponseHeaderByte = append(replayHttp.ResponseHeaderByte, reqHead...)
	replayHttp.ResponseHeaderByte = append(replayHttp.ResponseHeaderByte, Response.Body...)
	replayHttp.ResponseBody = Response.Body
	replayHttp.ResponseRawHeaders = Response.RawHeaders
	replayHttp.StatusLine = Response.StatusLine
	if err != nil {
		replayHttp.Status = "error"
		replayHttp.ResponseHeaderByte = []byte(err.Error())
		replayHttp.IdeTraffic = T.JsonGetByPathStr(tcpData.JsonCommandAndData.Data, "IdeTraffic")
		err = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-err", tcpData.Command4Str, "", "httpReplay-err", replayHttp)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-03"}, "", replayHttp.IdeTraffic, err)
		return
	}

	err = conf.Call.SendTcpDataJson(nil, "relayData", "httpReplay-suss", tcpData.Command4Str, "", "httpReplay-suss", replayHttp)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command3Str, LangKey: "scan.httpReplay-04"}, "", replayHttp.IdeTraffic, hostDomain)

}
