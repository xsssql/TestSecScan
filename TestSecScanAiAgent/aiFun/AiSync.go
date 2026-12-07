package aiFun

import (
	"net"

	"github.com/AiAgent/aiAgent"
	conf "github.com/AiAgent/confType"
)

// ============================================================================
// AiSync —— 注册成功后的同步上报（2026-09-01）
// ============================================================================
// 提示词组默认存放在控制器：本节点注册成功后立即上报提示词组聚合哈希，控制器比对
// 不一致才全量下发 SetAiConfig（多机部署协同作战时由控制器统一收敛提示词）；
// 同时上报内置工具目录，GUI 技能库配置页展示 AiAgent 实际拥有的工具。
// 两个上报紧跟 regClient 同连接发送，TCP 顺序保证控制器先完成注册再处理本消息。
// ============================================================================

// reportPromptSync 注册后上报本地提示词组聚合哈希（AiCmdPromptSyncCheck）
func (fun *AiFunClient) reportPromptSync(conn net.Conn) {
	LTcp.Lock()
	groups := conf.GConf.AiConfig.PromptGroups
	LTcp.Unlock()
	payload := conf.PromptSyncCheck{PromptGroupsHash: conf.ComputePromptGroupsHash(groups)}
	if err := fun.SendTcpDataJson(conn, conf.AiChannel, conf.AiCmdPromptSyncCheck, "", "", conf.AiCmdPromptSyncCheck, payload); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.AiSync-01"}, "", err)
	}
}

// reportToolCatalog 注册后上报内置工具目录（AiCmdAgentInfo）
func (fun *AiFunClient) reportToolCatalog(conn net.Conn) {
	LTcp.Lock()
	uuid := conf.GConf.UUID
	LTcp.Unlock()
	payload := conf.AiAgentInfo{NodeUUID: uuid, Tools: aiAgent.ToolCatalog()}
	if err := fun.SendTcpDataJson(conn, conf.AiChannel, conf.AiCmdAgentInfo, "", "", conf.AiCmdAgentInfo, payload); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.AiSync-02"}, "", err)
	}
}

// reportPostRegSync 注册后同步上报总入口（提示词组哈希 + 内置工具目录 + 外部工具清单 + 语言对齐）
func (fun *AiFunClient) reportPostRegSync(conn net.Conn) {
	fun.reportPromptSync(conn)
	fun.reportToolCatalog(conn)
	// 外部工具清单（2026-09-19）：控制器缓存后透传 GUI。用户私自拷贝进 externaltools 目录的
	// 未签名工具会在这里被上报，GUI 据此提示"可能是恶意工具"并询问是否授权自动签名。
	reportExtToolInventory(conn)
	// 语言对齐（2026-09-22，见 CLAUDE.md 3.266）：本端可能比 GUI 后连上来，那时"用户切语言"的广播
	// 已经过去，只能自己在注册后查一次控制器当前语言，不一致时由 handleLanguageInfo 对齐。
	fun.askControllerLanguage(conn)
}

// askControllerLanguage 注册成功后向控制器查询"当前语言"（CommandA=GetLanguage）。
// 控制器用 LanguageInfo 原路回给本连接（不是广播）。
func (fun *AiFunClient) askControllerLanguage(conn net.Conn) {
	if err := fun.SendTcpDataJson(conn, conf.AiChannel, conf.AiCmdGetLanguage, "", "",
		conf.AiCmdGetLanguage, conf.GConf.Language); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.LanguageSync-03"}, "", err)
	}
}
