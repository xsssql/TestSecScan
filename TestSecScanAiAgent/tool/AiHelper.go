package tool

import (
	"os"
)

// ============================================================================
// tool —— AiAgent 辅助工具函数（2026-09-03 新增）
// ============================================================================
// 为 aiFun.AiTaskReceiver 提供发送 TCP 帧与读取节点 UUID 的便捷调用，
// 封装全局状态访问，便于单元测试替换桩实现。
// ============================================================================

// TcpData 极简 TCP 帧载荷描述（AiTaskReceiver 任务相关指令的轻量表示）
// 真实帧封装见 aiFun.TcpClient.SendTcpDataUUID，这里仅作为入参类型
type TcpData struct {
	Command1 string // 一级指令（固定 "aiagent"）
	Command2 string // 二级指令（requestAiTask/fetchTrafficBatch/submitAiResult/updateAiTaskProgress）
	Data     []byte // 第7段 Data（JSON 字符串 {"CommandA","Data"} 或裸 JSON）
}

// SendTcpFrameFunc 全局发送函数（由 AiFunClient 注入；测试可注入桩）
var SendTcpFrameFunc func(data *TcpData)

// SendTcpFrame 发送一个完整的 TCP 帧到控制器
// 真实实现由 AiFunClient 在 Init 时注入；未注入时静默丢弃
func SendTcpFrame(data *TcpData) {
	if data == nil {
		return
	}
	if SendTcpFrameFunc != nil {
		SendTcpFrameFunc(data)
	}
}

// GetAgentUUID 读取本节点 UUID（优先环境变量 AI_AGENT_UUID，否则用 COMPUTERNAME 兜底）
func GetAgentUUID() string {
	uuid := os.Getenv("AI_AGENT_UUID")
	if uuid != "" {
		return uuid
	}
	host := os.Getenv("COMPUTERNAME")
	if host == "" {
		host = "aiagent-unknown"
	}
	return "aiagent-" + host
}
