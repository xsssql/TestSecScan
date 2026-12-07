package scanFun

// WebSocket 主动断开（2026-11-03）
//
// GUI「新建Web任务 > 扫描URL > WebSocket」右键「主动断开」→
// MainGui/wsCloseConnection → 控制器（dispatch.GuiRelay 转发）→ relayData/wsCloseConnection → 本文件。
//
// 连接在用登记表在 fork 的 proxy/websocket.go（registerWebSocketConn，键 = Flow.Id）；
// 关闭会先发 Close(1000) 再断底层连接，双向转发退出后照常产生一条 StatusType=3 的关闭记录。

import (
	"encoding/json"
	"net"

	conf "github.com/TestSecScanClient/confType"
)

// WsCloseRequest GUI 主动断开请求（字段名与 GUI 下发的 JSON 一致）。
type WsCloseRequest struct {
	TaskIde string `json:"TaskIde"`
	FlowId  string `json:"FlowId"` // WebSocketTraffic.Id（= go-mitmproxy Flow.Id）
}

// WsCloseResult 主动断开回执（CommandA = wsCloseConnectionResult）。
// 文案由 GUI 本地化，这里只回是否成功与定位字段。
type WsCloseResult struct {
	TaskIde string `json:"TaskIde"`
	FlowId  string `json:"FlowId"`
	OK      bool   `json:"OK"`
}

// HandleWsCloseConnection 关闭指定任务下仍在转发的 WebSocket 连接。
func HandleWsCloseConnection(conn net.Conn, tcpData conf.TcpDataType) {
	var req WsCloseRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || req.TaskIde == "" || req.FlowId == "" {
		conf.TaskError("", conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmWsClose-02"}, "", string(tcpData.JsonCommandAndData.Data), err)
		replyWsClose(tcpData, WsCloseResult{TaskIde: req.TaskIde, FlowId: req.FlowId, OK: false})
		return
	}

	engine := mitmEngineByTaskIde(req.TaskIde)
	if engine == nil || engine.proxy == nil {
		conf.TaskWarn(req.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmWsClose-04"}, "", req.TaskIde)
		replyWsClose(tcpData, WsCloseResult{TaskIde: req.TaskIde, FlowId: req.FlowId, OK: false})
		return
	}

	if err := engine.proxy.CloseWebSocket(req.FlowId); err != nil {
		conf.TaskError(req.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmWsClose-03"}, "", req.TaskIde, req.FlowId, err)
		replyWsClose(tcpData, WsCloseResult{TaskIde: req.TaskIde, FlowId: req.FlowId, OK: false})
		return
	}

	conf.TaskInfo(req.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmWsClose-01"}, "", req.TaskIde, req.FlowId)
	replyWsClose(tcpData, WsCloseResult{TaskIde: req.TaskIde, FlowId: req.FlowId, OK: true})
}

// replyWsClose 回执发起 GUI（relayData 通道，控制器按 Command4 路由回 GUI）。
func replyWsClose(tcpData conf.TcpDataType, res WsCloseResult) {
	sendData, err := conf.ToJson("wsCloseConnectionResult", res.TaskIde, res)
	if err != nil {
		return
	}
	_ = conf.Call.SendTcpData(nil, "relayData", "wsCloseConnectionResult", tcpData.Command4Str, "", sendData)
}
