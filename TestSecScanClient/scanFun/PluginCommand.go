package scanFun

// PluginCommand.go —— 插件自定义指令在扫描节点侧的执行入口（2026-10-22）
//
// 链路：
//
//	GUI 插件页 tss.plugin.command({command, nodeUuid?, payload?})
//	→ 控制器 dispatch.PluginCommand：按 nodeUuid 精确投递（或广播全部在线节点）
//	→ 本文件：解析 {pluginId, command, requestId, payload, guiUuid}
//	→ wasmApp.PluginManager.PluginCommandHook → 插件导出「应用_OnPluginCommand」
//	→ 回传 PluginCommandResult（Command4Str=guiUuid），控制器转发给发起 GUI。
//
// 设计取舍：
//   - **纯路由**：本文件不解释 command（stop/restart/reload-config…全部由插件自己定义），
//     也不限制 payload 结构；平台只负责把请求送到插件、把插件的 [RESP] 原样带回。
//   - **异步执行**：插件命令可能耗时（例如等待外部服务就绪），不能在 TCP 收包 goroutine
//     里阻塞，否则节点会停止处理其它指令；结果通过 TCP 回传。
//   - 插件正在处理数据包钩子时 invoke 会直接跳过（防重入），这里做短暂重试；
//     仍拿不到结果就明确回报"插件正忙"，由用户再点一次。

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	T "github.com/xsssql/tools/tools"
)

// pluginCommandRetry 插件执行中（防重入跳过）时的重试次数与间隔：
// 20 × 300ms = 6 秒，覆盖一次数据包钩子提交 + 少量收割的常见耗时。
const (
	pluginCommandRetryTimes    = 20
	pluginCommandRetryInterval = 300 * time.Millisecond
)

// PluginCommand 执行控制器转发的插件自定义指令。
func (fun *ScanFunClient) PluginCommand(conn net.Conn, tcpData conf.TcpDataType) {
	var req struct {
		PluginId  string          `json:"pluginId"`
		Command   string          `json:"command"`
		RequestId string          `json:"requestId"`
		GuiUuid   string          `json:"guiUuid"`
		Payload   json.RawMessage `json:"payload"`
	}
	raw := string(tcpData.Data)
	// 兼容两种载荷：控制器标准包装 {CommandA,Data} 与旧式裸对象
	if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
		raw = inner
	}
	_ = json.Unmarshal([]byte(raw), &req)
	req.PluginId = strings.TrimSpace(req.PluginId)
	req.Command = strings.TrimSpace(req.Command)

	if req.PluginId == "" || req.Command == "" {
		sendPluginCommandResult(req.GuiUuid, map[string]any{
			"pluginId": req.PluginId, "command": req.Command, "requestId": req.RequestId,
			"success": false, "message": "pluginId/command 不能为空",
		})
		return
	}
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.PluginCommand-01"},
		"", req.PluginId, req.Command, req.GuiUuid)

	go func() {
		var resp map[string]any
		var err error
		for i := 0; i < pluginCommandRetryTimes; i++ {
			resp, err = wasmApp.Manager.PluginCommandHook(req.PluginId, req.Command, req.Payload)
			if err != nil || resp != nil {
				break
			}
			time.Sleep(pluginCommandRetryInterval)
		}
		if err == nil && resp == nil {
			err = fmt.Errorf("插件当前正忙（正在处理扫描数据包），请稍后重试")
		}

		// 平台只补三个路由字段；插件返回的 success/message/任意业务字段原样透传。
		result := map[string]any{
			"pluginId": req.PluginId, "nodeUuid": conf.GConf.UUID,
			"command": req.Command, "requestId": req.RequestId,
		}
		if resp != nil {
			for k, v := range resp {
				result[k] = v
			}
		}
		if err != nil {
			result["success"] = false
			result["message"] = err.Error()
		} else if _, ok := result["success"]; !ok {
			// 插件没有显式 success 时按"执行完成"处理（命令语义由插件定义）
			result["success"] = true
		}
		if success, _ := result["success"].(bool); success {
			msg, _ := result["message"].(string)
			conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.PluginCommand-03"},
				"", req.PluginId, req.Command, msg)
		} else {
			msg, _ := result["message"].(string)
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.PluginCommand-02"},
				"", req.PluginId, req.Command, msg)
		}
		sendPluginCommandResult(req.GuiUuid, result)
	}()
}

// sendPluginCommandResult 把指令结果回传控制器（Command4Str=发起 GUI 的 UUID，控制器据此转发）。
func sendPluginCommandResult(guiUuid string, result map[string]any) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "PluginCommandResult", "", guiUuid, "PluginCommandResult", result)
}
