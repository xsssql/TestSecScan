package aiFun

import (
	"net"
	"os"
	"runtime"

	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// Register —— AiAgent 节点注册
// ============================================================================
// 注册指令：Command1="aiagent"（控制器 TcpData.go 的 case "aiagent"）
//          Command2="regClient"，Data={"CommandA":"regClient","Data":RegAgentInfo}
// 控制器收到后把本连接标记 Source=3 存入全局 TCP 表，并回推 SetAiConfig 配置。
// ============================================================================

// AgentVersion AiAgent 节点版本号（2026-09-06 引擎节点管理列表展示；修改后随注册信息上报）
//
// 2026-09-25 起改为**引用 confType.Version**（唯一来源，见 confType/Version.go 顶部说明）：
// 此前这里硬编码 "1.0.0"、而心跳上报另写 "0.1.0-p4"，同一进程报出两个矛盾版本 ——
// 这会让"是否需要升级"的判断直接失真。保留本常量名是为了不打断既有调用点。
var AgentVersion = conf.Version

// RegisterAgent 向控制器注册本 AiAgent 节点
// 注册信息复用扫描节点 RegScanInfo 的字段结构（控制器侧 ScanNodeArr 承载），
// 使 GUI 的在线节点列表能统一展示 名称/主机名/IP/资源占用/版本号。
func (fun *AiFunClient) RegisterAgent(conn net.Conn) {
	var info conf.RegAgentInfo

	// 基本资源信息（与扫描节点注册字段对齐，便于 GUI 统一展示）
	info.NodeMem = getMemoryInfoText()
	info.NodeCPU = T.ToStr(runtime.NumCPU())
	info.CpusAge = "-" // AI 代理无需实时 CPU 使用率，保留字段
	info.NodeStatus = "online"
	info.Version = AgentVersion        //节点版本号
	info.HostApi = conf.HostApiVersion //插件宿主能力版本（控制器强制校验 minAgentHostApi）
	// 本地已装插件**目录内容指纹**（控制器差集补装 + 陈旧副本覆盖，2026-09-28 改口径）：
	// 旧口径只上报 uuid 清单，插件目录内容被改/损坏时控制器看不出来；Plugins 字段同时保留
	// （老控制器只认清单），两者取自同一份扫描结果，不会自相矛盾。
	pluginHashes := listLocalPluginHashes()
	info.PluginHashes = pluginHashes
	info.Plugins = listLocalPluginUUIDsFromHashes(pluginHashes)
	info.NodeName = conf.GetYaml("ai.NodeName", "")
	if info.NodeName == "" {
		hostname, err := os.Hostname()
		if err != nil || hostname == "" {
			hostname = "-"
		}
		info.NodeName = "AiAgent@" + hostname // 默认名称：AiAgent@主机名
	}
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "-"
	}
	info.Hostname = hostname

	LTcp.Lock()
	info.NodeUUID = conf.GConf.UUID
	LTcp.Unlock()

	if conn == nil {
		conn = fun.GetTcpConn()
	}
	if conn == nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Register-01"}, "")
		return
	}

	// 发送注册指令（一级指令 aiagent / 二级指令 regClient）
	err = fun.SendTcpDataJson(conn, conf.AiChannel, conf.AiCmdRegClient, "", "", conf.AiCmdRegClient, info)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Register-02"}, "", err)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.Register-03"}, "", info.NodeUUID, info.NodeName)

	// 注册成功后立即同步上报：提示词组哈希比对 + 内置工具目录（2026-09-01）
	// 与 regClient 同连接有序到达，控制器先完成注册再处理这两条消息
	fun.reportPostRegSync(conn)
}

// getMemoryInfoText 获取内存信息文本（跨平台简单实现：读取总内存或返回占位）
func getMemoryInfoText() string {
	// 轻量实现：不引入 gopsutil 等重依赖，仅展示主机名维度信息即可
	// （内存字段在 AI 面板仅作展示，非关键功能）
	hostname, err := os.Hostname()
	if err != nil {
		return "-"
	}
	return "host:" + hostname
}
