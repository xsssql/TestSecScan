package scanFun

// ============================================================================
// BuiltinDetect.go —— 「AI 派发内置漏洞检测」的 TCP 指令处理（2026-09-17 新增）
// ============================================================================
// 两条指令（控制器 → 扫描节点）：
//   - `AiBuiltinPayloads`：查内置检测类型与 payload 清单（**告诉 AI 内置了哪些 payload**，
//     让 AI 判断"够不够用"）；
//   - `AiBuiltinDetect`  ：对给定请求跑一次内置检测，回传"是否存在漏洞 + 证据 + 用了哪些 payload"。
//
// 任务网络配置（用户硬性要求）：请求里的 Proxy/Cookies/Headers 由**控制器按任务配置注入**；
// 节点侧再按 TaskIde 从本地任务缓存兜底取一次（防控制器漏填），最终交给
// ScannerOption.Proxy / 请求头。**绝不"代理为空就直连"当作默认**——
// 目标只有经代理可达时，直连的失败会被误读成"没有漏洞"（最坏的一种错）。
//
// 结果回传用**载荷内的 ReqId**做关联，不复用 TCP 层的 Command4 回信 UUID：
// 后者为空时会被自动填成控制器自身 UUID，导致结果被静默丢弃（`VerifyVuln` 的既有缺陷）。

import (
	"encoding/json"
	"net"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
)

// taskSecTestProxy 按任务取"安全测试代理地址"（节点本地缓存的任务配置，QueueTaskInit 落库）。
//
// 兜底用途：控制器已按任务注入 Proxy 字段；这里再查一次是因为历史/异常路径可能漏填，
// 而"漏填 = 直连"在只经代理可达的目标上会静默失败。
func taskSecTestProxy(taskIde string) string {
	if strings.TrimSpace(taskIde) == "" {
		return ""
	}
	conf.LTask.Lock()
	defer conf.LTask.Unlock()
	if info, ok := conf.GConf.TaskRun[taskIde]; ok {
		return strings.TrimSpace(info.Config.SecTestProxyAddress)
	}
	return ""
}

// AiBuiltinPayloads 处理"查询内置 payload 清单"（Command2="AiBuiltinPayloads"）
func AiBuiltinPayloads(conn net.Conn, tcpData conf.TcpDataType) {
	const fn = "AiBuiltinPayloads"
	var req conf.BuiltinPayloadsRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		sendBuiltinPayloads(conn, tcpData, conf.BuiltinPayloadsResult{
			Error: "请求解析失败: " + err.Error(),
		})
		return
	}
	types, err := scanVuln.BuiltinPayloadReport(req.VulnType, req.ScanSeed, nil)
	res := conf.BuiltinPayloadsResult{ReqId: req.ReqId, Types: types}
	if err != nil {
		res.Error = err.Error()
	}
	conf.TaskInfo(req.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.BuiltinDetect-01"}, "",
		fn, req.VulnType, len(types))
	sendBuiltinPayloads(conn, tcpData, res)
}

// AiBuiltinDetect 处理"跑一次内置检测"（Command2="AiBuiltinDetect"）
func AiBuiltinDetect(conn net.Conn, tcpData conf.TcpDataType) {
	const fn = "AiBuiltinDetect"
	var req conf.BuiltinDetectRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		sendBuiltinDetectResult(conn, tcpData, conf.BuiltinDetectResult{
			Error: "请求解析失败: " + err.Error(),
		})
		return
	}
	// 任务代理兜底（控制器已注入时以注入值为准）
	if strings.TrimSpace(req.Proxy) == "" {
		req.Proxy = taskSecTestProxy(req.TaskIde)
	}

	res := scanVuln.RunBuiltinDetect(req)

	conf.TaskInfo(req.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.BuiltinDetect-02"}, "",
		fn, req.VulnType, res.Found, res.HttpCount, req.Proxy != "")
	sendBuiltinDetectResult(conn, tcpData, res)
}

// sendBuiltinDetectResult 回传检测结果（控4=发起方 UUID，控制器据此把结果对回等待中的请求）
func sendBuiltinDetectResult(conn net.Conn, tcpData conf.TcpDataType, result conf.BuiltinDetectResult) {
	err := conf.Call.SendTcpDataJson(conn, "scan", "AiBuiltinDetectResult", "", tcpData.Command4Str,
		"AiBuiltinDetectResult", result)
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.BuiltinDetect-03"}, "",
			err, result.ReqId)
	}
}

// sendBuiltinPayloads 回传 payload 清单
func sendBuiltinPayloads(conn net.Conn, tcpData conf.TcpDataType, result conf.BuiltinPayloadsResult) {
	err := conf.Call.SendTcpDataJson(conn, "scan", "AiBuiltinPayloadsResult", "", tcpData.Command4Str,
		"AiBuiltinPayloadsResult", result)
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.BuiltinDetect-04"}, "",
			err, result.ReqId)
	}
}
