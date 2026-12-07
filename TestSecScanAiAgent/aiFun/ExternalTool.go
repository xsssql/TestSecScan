package aiFun

import (
	"encoding/json"
	"net"

	"github.com/AiAgent/aiAgent"
	conf "github.com/AiAgent/confType"
)

// ============================================================================
// ExternalTool —— 外部工具指令处理（2026-09-19 新增）
// ============================================================================
// 控制器→AiAgent 的外部工具指令全部在这里落地，业务实现集中在 aiAgent/ExternalTool.go：
//   AiExternalToolInstall    安装/覆盖一个已签名工具包（解压 → 暂存区验签 → 原子改名）
//   AiExternalToolDelete     删除工具目录
//   AiExternalToolSetKey     同步控制器签名公钥（收到后重扫：换钥后旧签名工具立刻失效）
//   AiExternalToolSignGrant  用户口令授权后的补签名（三步校验后才落盘 sig.json）
//   AiExternalToolQuery      重扫并上报清单（GUI 未签名告警依赖）
// 每次处理完都上报一次清单，使控制器/GUI 的展示与节点实际状态保持一致。
// ============================================================================

// extToolSendAck 回传安装/删除结果给控制器（控制器转发 GUI 展示下发结果）
func extToolSendAck(toolDir string, success bool, signStatus string, errMsg string) {
	ack := conf.AiExtToolInstallAck{
		NodeUUID:   conf.GConf.UUID,
		ToolDir:    toolDir,
		Success:    success,
		SignStatus: signStatus,
		Error:      errMsg,
	}
	_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdExtToolInstallAck, "", "",
		conf.AiCmdExtToolInstallAck, ack)
}

// handleExtToolInstall 处理控制器下发的已签名外部工具包
func handleExtToolInstall(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.AiExtToolInstallReq
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] parse external tool install failed: %v", err)
		extToolSendAck(req.ToolDir, false, "", "解析安装载荷失败")
		return
	}
	if err := aiAgent.InstallExternalTool(req); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] install external tool [%s] failed: %v", req.ToolDir, err)
		extToolSendAck(req.ToolDir, false, "", err.Error())
		funReportExtToolInventory(conn) //失败也要上报：让 GUI 看到该工具的真实状态（多半是未签名/验签失败）
		return
	}
	conf.LogInfo(conf.LogOption{}, "[AiAgent] external tool [%s] installed", req.ToolDir)
	extToolSendAck(req.ToolDir, true, conf.ExtToolSignVerified, "")
	funReportExtToolInventory(conn)
}

// handleExtToolDelete 处理控制器下发的删除指令（幂等：目录不存在也回成功）
func handleExtToolDelete(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.AiExtToolDeleteReq
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] parse external tool delete failed: %v", err)
		return
	}
	if err := aiAgent.DeleteExternalTool(req.ToolDir); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] delete external tool [%s] failed: %v", req.ToolDir, err)
		extToolSendAck(req.ToolDir, false, "", err.Error())
		return
	}
	extToolSendAck(req.ToolDir, true, "", "")
	funReportExtToolInventory(conn)
}

// handleExtToolSetKey 处理控制器签名公钥同步。
// 收到后**必须重扫**：控制器换钥后，用旧密钥签发的工具要立刻被重判为 verify_failed，
// 否则"换钥"就只是个摆设——旧签名会一直被放行。
func handleExtToolSetKey(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.AiExtToolKeySync
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] parse external tool pubkey failed: %v", err)
		return
	}
	if err := aiAgent.ApplyExtToolKey(req.Pubkey); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] apply external tool pubkey failed: %v", err)
		return
	}
	conf.LogInfo(conf.LogOption{}, "[AiAgent] controller signing pubkey synced for external tools")
	funReportExtToolInventory(conn)
}

// handleExtToolSignGrant 处理用户口令授权后的补签名（三步校验在 aiAgent 层实现）
func handleExtToolSignGrant(conn net.Conn, tcpData conf.TcpDataType) {
	var grant conf.AiExtToolSignGrant
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &grant); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] parse external tool sign grant failed: %v", err)
		return
	}
	if err := aiAgent.ApplyExtToolSignGrant(grant); err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] apply sign grant [%s] failed: %v", grant.ToolDir, err)
		extToolSendAck(grant.ToolDir, false, "", err.Error())
		return
	}
	extToolSendAck(grant.ToolDir, true, conf.ExtToolSignVerified, "")
	funReportExtToolInventory(conn)
}

// handleExtToolQuery 控制器要求重扫并上报外部工具清单（注册后 / 安装后刷新用）
func handleExtToolQuery(conn net.Conn, tcpData conf.TcpDataType) {
	aiAgent.ReloadExternalTools()
	funReportExtToolInventory(conn)
}

// funReportExtToolInventory 上报外部工具清单（含未通过验签项，GUI 未签名告警依赖该清单）
func funReportExtToolInventory(conn net.Conn) {
	inv := aiAgent.ExternalToolInventory()
	if err := conf.Call.SendTcpDataJson(conn, conf.AiChannel, conf.AiCmdExtToolInventory, "", "",
		conf.AiCmdExtToolInventory, inv); err != nil {
		conf.LogDebug(conf.LogOption{}, "[AiAgent] report external tool inventory failed: %v", err)
	}
}

// reportExtToolInventory 注册后上报外部工具清单（与提示词组/工具目录上报同批）
func reportExtToolInventory(conn net.Conn) {
	funReportExtToolInventory(conn)
}
