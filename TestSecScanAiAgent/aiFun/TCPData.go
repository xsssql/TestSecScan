package aiFun

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/AiAgent/aiAgent"
	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/linuxMacWin"
	"github.com/AiAgent/netdiag"
	"github.com/TestSecTcpSec/nodelog"
	"github.com/TestSecTcpSec/scanfilter"
	"github.com/TestSecTcpSec/selfpush"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// TCPData —— 收到控制器指令的业务分发
// ============================================================================
// 控制器→AiAgent 的指令集：
//   ToGuiVueData/GetSetConfig 控制器配置广播（MsgUpdateConfig 对所有节点推送）→ 同步 TCP 通讯密钥
//   SetAiConfig    整份覆盖本地 AI 配置（注册成功后/GUI 保存时下发）
//   SetCaRules     代码审计规则集全量同步（注册成功后/规则增删改后下发，含聚合哈希→本地 JSON 缓存）
//   SetAiToolCatalog 内置工具多语言目录同步（注册成功后下发，含聚合哈希→本地 JSON 缓存，2026-09-29）
//   AiPentestTask  下发 AI 渗透任务 → 交给 aiAgent.Manager 异步执行
//   AiAgentConfirm 用户对危险动作的允许/拒绝裁决 → 唤醒等待中的任务协程
//   AiStopTask     终止指定会话 → 取消任务 context
// ============================================================================

// TcpData 指令分发入口（收包线程内同步调用；耗时业务内部自行开协程）
func (fun *AiFunClient) TcpData(conn net.Conn, tcpData conf.TcpDataType) {
	// 2026-09-12：逐条打印收到的指令（此前完全无日志，用户无法知道 AiAgent 收到了什么）。
	// 摘要而非全量 Data（可能很大），关键指令在各自 handler 内再打印明细。
	if conf.AiLogEnabled() {
		conf.LogDebug(conf.LogOption{LangKey: "aiFun.TcpData-01"}, "",
			tcpData.Command1Str, tcpData.Command2Str, tcpData.JsonCommandAndData.CommandA,
			tcpData.Command3Str, tcpData.Command4Str, len(tcpData.Data), truncateForLog(string(tcpData.Data), 300))
	}

	// 插件消息投递（2026-10-13）：把消息转给所有订阅命中的 AiAgent 插件（订阅式，与控制器同构）。
	// **异步**执行 —— 插件是 wasm，执行可能耗时（默认 60s 超时），绝不能阻塞收包线程
	// （本函数在收包 goroutine 内同步调用）。
	DispatchToPlugins(tcpData)

	// 心跳回显：记录控制器回显的随机串供 HeartbeatLoop 比对
	if tcpData.Command1Str == "HeartBeat" {
		LTcp.Lock()
		conf.GConf.HeartServerData = string(tcpData.Data)
		LTcp.Unlock()
		return
	}

	// 控制器配置广播（Command1="ToGuiVueData"）：MsgUpdateConfig 对所有节点统一推送，
	// 其中 Data.TcpKey 是控制器当前 TCP 通信密钥——GUI 保存设置/密钥轮换后都会到达。
	// 必须在此更新内存并持久化，否则控制器换钥后 AiAgent 解密失败陷入断连循环。
	if tcpData.Command1Str == "ToGuiVueData" && tcpData.Command2Str == "GetSetConfig" {
		handleGetSetConfig(tcpData)
		return
	}

	// 常用功能网络诊断（Command1="relayData"，2026-09-06 新增）：
	// GUI「设置 > 高级设置 > 常用功能」选择本节点后下发 excCommand——
	// 与扫描节点 CheckNetwork 完全一致（ping/telnet/udp/nmap/curl/nslookup/traceroute/route/netstat），
	// 结果按同样格式回传 GUI（实现见 netdiag 包，与 TestSecScanClient/scanFun/excPingTelnet.go 镜像一致）。
	if tcpData.Command1Str == "relayData" && tcpData.Command2Str == "excCommand" {
		handleExcCommand(conn, tcpData)
		return
	}

	// 仅处理 aiagent 通道指令，其余忽略（控制器不会向 AiAgent 发其它业务指令）
	if tcpData.Command1Str != conf.AiChannel {
		return
	}

	switch tcpData.JsonCommandAndData.CommandA {
	case "AddPluginPackage": //插件包接收（2026-09-26 插件化改造）：解压 Plugin/aiagent/<uuid> 子树到 AiConfig/plugins
		AddPluginPackage(conn, tcpData)
	case "HostsDnsOp": //Hosts/DNS 管理工具：读取/设置本机（2026-09-28 补挂分发——handler 2026-09-27 已实现但漏挂在本 switch，
		//导致 GUI 选 AiAgent 目标读取/保存 Hosts/DNS 永远收不到回包，30 秒超时报错）
		//2026-10-13：handler 内加插件目录沙箱能力门禁（按注册表 host=aiagent 判定）
		handleHostsDnsOp(conn, tcpData)
	case "PluginFsSandbox": //控制器下发「插件目录沙箱」注册表（2026-10-13）：本端能力门禁的判定依据
		rawFs := string(tcpData.Data)
		if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
			rawFs = inner
		}
		if err := ApplyFsSandboxConfigJSON([]byte(rawFs)); err != nil {
			conf.LogWarn(conf.LogOption{LangKey: "ai.PluginFsSandbox-01"},
				"应用插件目录沙箱注册表失败：%v", err)
		}
	case "DeletePluginPackage": //插件删除（2026-09-27）：删 AiConfig/plugins/<uuid>（控制器删除广播 / 注册补发对账）
		DeletePluginPackage(conn, tcpData)
	case nodelog.CmdNodeLogList: //日志收集：控制器要本机日志清单（2026-09-22）
		NodeLogList(conn, tcpData)
	case nodelog.CmdNodeLogRead: //日志收集：控制器要日志内容（当天文件占用中也能读）
		NodeLogRead(conn, tcpData)
	case nodelog.CmdNodeLogDelete: //日志收集：控制器通知删除已收走的日志（**哈希一致才删**）
		NodeLogDelete(conn, tcpData)
	case nodelog.CmdTaskLogPull: //任务日志主动拉取（任务可能还在跑）：读出内容回控制器临时存储（2026-09-22）
		conf.TaskLogPull(conn, tcpData)
	case "ctrlPrepareV2Upgrade": //控制器要求升级到 v2：写入令牌与开关，重连时自动切换
		var up struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &up)
		if err := HandlePrepareV2Upgrade(up.Token); err != nil {
			_ = conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-20"}, "", err)
		}
	case conf.AiCmdSetConfig:
		handleSetAiConfig(tcpData)
	case conf.AiCmdSetLogLevel: //控制器下发日志级别（开发者模式：debug 日志实时推送 GUI，2026-10-09）
		handleSetLogLevel(tcpData)
	case CmdSetPassiveDays: //控制器下发被动流量保留天数（2026-10-09，本端不落盘，仅记录）
		SetPassiveDaysCommand(tcpData)
	case CmdCleanPassiveTraffic: //控制器要求释放本端内存缓存的被动流量批次（2026-10-09）
		CleanPassiveTrafficCommand(tcpData)
	case conf.AiCmdCaRules: //代码审计规则集全量同步（注册时+规则变更时，含聚合哈希）
		aiAgent.ApplyCaRulesSync(tcpData.JsonCommandAndData.Data)
	case conf.AiCmdSetToolCatalog: //内置工具多语言目录同步（注册时下发，含聚合哈希，2026-09-29）
		aiAgent.ApplyToolCatalogSync(tcpData.JsonCommandAndData.Data)
		// 目录更新后立即重报工具目录：GUI「内置工具」页不必等下次注册就能拿到
		// 多语言描述/示例入参（reportToolCatalog 内 ToolCatalog() 会合并刚更新的内存表）
		fun.reportToolCatalog(conn)
	case conf.AiCmdSetHookRules: //AI 请求 Hook 规则同步（2026-09-20）：哪些内置工具发出的请求要被捕获
		aiAgent.ApplyAiHookRulesSync(tcpData.JsonCommandAndData.Data)
	case conf.AiCmdSetScanFilter: //全局扫描过滤规则同步（2026-09-21）：发包前门禁，命中即跳过请求
		handleSetScanFilter(tcpData)
	case conf.AiCmdCaVerifyTask: //代码审计发现 AI 验证任务（第二期）
		handleCaVerifyTask(tcpData)
	case conf.AiCmdCaFixTask: //AI 修复代码生成任务（第二期）
		handleCaFixTask(tcpData)
	case selfpush.CmdGetSelfHash, selfpush.CmdPushChunk: //自推送（2026-09-25）：上报自身哈希 / 接收 GUI 推送的更新包
		fun.HandleSelfPushCommand(conn, tcpData)
	case conf.AiCmdPentestTask:
		handlePentestTask(tcpData)
	case conf.AiCmdConfirm:
		handleTaskConfirm(tcpData)
	case conf.AiCmdStop:
		handleTaskStop(tcpData)
	case conf.AiCmdSendUserHint: //用户引导提示（2026-09-04 新增）
		handleSendUserHint(tcpData)
	case conf.AiCmdResumeTask: //启用会话续聊（2026-09-14 新增：会话结束后继续对话）
		handleResumeTask(tcpData)
	case conf.AiCmdGetSessionStats: //请求会话统计快照（2026-09-14 新增：GUI 统计弹层）
		handleGetSessionStats(tcpData)
	case conf.AiCmdSandboxMode: //会话沙盒权限切换（2026-09-05 新增）
		handleSandboxMode(tcpData)
	case conf.AiCmdReasoningMode: //会话「显示思考过程」切换（2026-09-16 新增）
		handleReasoningMode(tcpData)
	case conf.AiCmdSetModel: //会话级模型切换（2026-09-05 新增）
		handleSetModel(tcpData)
	case conf.AiCmdStreamCtrl: //会话流式输出推送开关（2026-09-05 新增，GUI 选中才开）
		handleStreamCtrl(tcpData)
	case conf.AiCmdDeleteTaskClean: //控制器永久删除任务：终止该任务运行中会话 + 删除本地审计包目录（2026-09-10）
		handleDeleteTaskClean(tcpData)
	case conf.AiCmdChangeLanguage: //界面/日志语言切换（2026-09-18 新增）：热切换语言包，日志立即变语言
		handleChangeLanguage(tcpData)
	case conf.AiCmdLanguageInfo: //控制器回报当前语言：与本端保存的不一致就对齐（2026-09-22，见 CLAUDE.md 3.266）
		handleLanguageInfo(tcpData)
	case conf.AiCmdExtToolInstall: //外部工具安装/覆盖（2026-09-19）：解压 → 暂存区验签 → 原子改名
		handleExtToolInstall(conn, tcpData)
	case conf.AiCmdExtToolDelete: //外部工具删除（2026-09-19）：幂等（目录不存在也回成功）
		handleExtToolDelete(conn, tcpData)
	case conf.AiCmdExtToolSetKey: //外部工具签名公钥同步（2026-09-19）：收到后重扫，旧密钥签发的工具立刻失效
		handleExtToolSetKey(conn, tcpData)
	case conf.AiCmdExtToolSignGrant: //外部工具补签名授权（2026-09-19）：三步校验全过才落盘 sig.json
		handleExtToolSignGrant(conn, tcpData)
	case conf.AiCmdExtToolQuery: //外部工具清单重扫上报（2026-09-19）
		handleExtToolQuery(conn, tcpData)
	case "ctrlSetAvailable": //控制器停用/恢复节点（2026-09-05 引擎节点管理）
		handleCtrlSetAvailable(tcpData)
	case "ctrlRestartNode": //控制器软重启（2026-09-05）：断开 TCP 自动重连重注册
		handleCtrlRestartNode(tcpData)
	case "ctrlExitNode": //控制器退出进程（2026-09-06 引擎节点管理右键「退出进程」）：进程直接退出，需手动重启
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-01"}, "")
		os.Exit(0)
	case conf.AiCmdOobDomainResult: //OOB 反连域名应答 → 唤醒挂起的工具请求（reqID 经 Command4Str 回传）
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdOobHitsResult: //OOB 反连命中应答 → 唤醒挂起的工具请求
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdNetworkAccessResult: //范围申请应答（2026-12-19）→ 唤醒挂起的 network_access 工具
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdTrafficInterceptResult: //流量拦截审批回执（2027-01-02）→ 唤醒挂起的被拦截工具调用
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdSideQuestion: //支线提问（2026-12-19，R10）：对当前对话做深拷贝，用一次无工具补全回答，不打断主会话
		var sq conf.AiSideQuestionRequest
		if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &sq); err == nil {
			aiAgent.Manager.AnswerSideQuestion(sq.SessionId, sq.Question, sq.ReqId)
		}
	case conf.AiCmdPocGenerateResult: //AI 生成 POC 入库应答 → 唤醒挂起的工具请求
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdReportFindingResult: //AI 发现漏洞入库应答（2026-09-12）→ 唤醒挂起的工具请求
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdSystemQueryResult: //系统融合查询应答（2026-09-01 新增）→ 走 OobClient 唤醒
		aiAgent.ResolveOobResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	case conf.AiCmdScaQueryResult: //SCA 离线库查询应答（2026-10-24 内网兜底）→ 唤醒挂起的 SCA 查询
		aiAgent.ResolveScaResponse(tcpData.Command4Str, tcpData.JsonCommandAndData.Data)
	default:
		conf.LogDebug(conf.LogOption{LangKey: "aiFun.TcpData-02"}, "", tcpData.Command2Str, tcpData.JsonCommandAndData.CommandA)
	}
}

// truncateForLog 把日志文本截断到 max 字符（附省略号），避免超长 Data 刷屏。
func truncateForLog(s string, max int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(截断)"
}

// handleExcCommand 处理 GUI「常用功能」下发的网络诊断指令（2026-09-06 新增）
// 与扫描节点 handleCommand2 的 excCommand 分支完全一致：解析 type/ipUrl →
// netdiag.CheckNetwork 执行 → 按 relayData/excCommand 原路回传发起 GUI。
func handleExcCommand(conn net.Conn, tcpData conf.TcpDataType) {
	typeStr, _ := T.JsonGetByPath(tcpData.Data, "Data.type", false)
	ipUrl, _ := T.JsonGetByPath(tcpData.Data, "Data.ipUrl", false)
	cmdType := strings.ToLower(T.ToStr(typeStr))
	cmdArgs := T.ToStr(ipUrl)
	// 2026-09-06：与扫描节点一致的常用功能执行详细日志（含回传 GUI 的指令）
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-02"}, "", cmdType, cmdArgs, tcpData.Command4Str)
	cmdStart := time.Now()
	result := netdiag.CheckNetwork(cmdType, cmdArgs)
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-03"}, "", cmdType, time.Since(cmdStart).Round(time.Millisecond), result)
	// 2026-09-22：回传走**本端自己的 aiagent 通道**，不再用 "relayData" ——
	// relayData 是节点身份通道，v2 白名单里 ai 角色**只放行 aiagent**，发在 relayData 上会被
	// 传输层静默丢弃（GUI 选 AiAgent 节点做 ping/telnet 时永远收不到结果，一直"请耐心等待"）。
	// 与 GuiRelay 的取向一致：不给 ai 放开 relayData（那等于允许 AiAgent 伪造节点协议帧），
	// 而是由控制器在 aiagent 分支把结果转发给发起 GUI。
	err := tcpClient.SendTcpDataJson(conn, conf.AiChannel, "excCommand", tcpData.Command4Str, "", "excCommand", result)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-04"}, "", tcpData.Command4Str, err)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-05"}, "", tcpData.Command4Str)
}

// handleGetSetConfig 处理控制器配置广播（MsgUpdateConfig 对所有节点推送 GetSetConfig）
// 关键作用：同步 TCP 通信密钥 + 应用系统 Hosts/DNS（2026-09-06 起与扫描节点
// jsonSetTcpKeyConfig 一致）——AiAgent 可能单独部署在另一台机器（DMZ/用户机），
// 必须像扫描节点一样自动按控制器配置设置系统 Hosts 与 DNS（跨 Windows/Linux/Mac，
// 逻辑见 linuxMacWin 包，与 TestSecScanClient/linuxMacWin 镜像一致）。
//  1. 应用 Data.UUIDConf.HostsContent → linuxMacWin.SetHosts（非空才应用）；
//  2. 应用 Data.UUIDConf.SetDNS → linuxMacWin.SetDNSServers（非空才应用）；
//  3. 更新内存 conf.GConf.TCPKey（当前连接立即用新密钥收发，无需断连）并持久化到
//     AiAgent.yaml 的 ai.TcpKey（下次启动直接可用，不依赖控制器首次会话）。
func handleGetSetConfig(tcpData conf.TcpDataType) {
	// ── 1. Hosts / DNS 应用（与扫描节点 jsonSetTcpKeyConfig 一致，密钥未变也执行）──
	hostsContent := T.JsonGetByPathStr(tcpData.Data, "Data.UUIDConf.HostsContent")
	if hostsContent != "" {
		if err := linuxMacWin.SetHosts(hostsContent); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-06"}, "", err)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-07"}, "")
		}
	}
	setDNS := T.JsonGetByPathStr(tcpData.Data, "Data.UUIDConf.SetDNS")
	// 2026-10-14：留空 = 不改动；填 NULL = 清空/还原为自动获取（判定收敛进 ApplyDNSSetting）
	if setDNS != "" {
		if err := linuxMacWin.ApplyDNSSetting(setDNS); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-08"}, "", err)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-09"}, "")
		}
	}

	// ── 2. TCP 通讯密钥同步 ──
	newKey, err := T.JsonGetByPath(tcpData.Data, "Data.TcpKey", false)
	if err != nil || T.ToStr(newKey) == "" {
		return // 无密钥字段（异常/旧版控制器），忽略
	}
	key := T.ToStr(newKey)

	LTcp.Lock()
	oldKey := conf.GConf.TCPKey
	if oldKey == key { // 密钥没变，跳过
		LTcp.Unlock()
		return
	}
	conf.GConf.TCPKey = key
	LTcp.Unlock()

	if err := conf.SetYaml("ai.TcpKey", key); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-10"}, "", err)
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-11"}, "")
}

// handleDeleteTaskClean 控制器永久删除任务后的节点级清理（2026-09-10）：
// 1) 终止该任务仍在运行的 AI 会话（Manager.StopTaskByTaskIde）；
// 2) 删除本机已落盘/解压的代码审计包目录 aiagent-audit/<TaskIde>/。
// handleChangeLanguage 处理控制器转发的语言切换（2026-09-18 新增）。
//
// 链路：GUI 菜单「软件语言」→ 控制器 ProcessedTraffic/ChangeLanguage → 控制器转发到各端
// → 本函数。载荷形如 {"CommandA":"ProcessedTraffic","Data":"en"}。
//
// 为什么要有它：AiAgent 的日志文案此前全是内联中文，切英文界面时日志仍中文；
// 现在文案统一在 AiConfig/<code>-ai.json，这里热切换（原子替换语言表，不打断在途会话）。
// 非法代码由 conf.SetLanguage 回落默认语言，避免拼路径穿越（语言代码参与拼文件名）。
func handleChangeLanguage(tcpData conf.TcpDataType) {
	code := T.JsonGetByPathStr(tcpData.Data, "Data")
	file, err := conf.SetLanguage(code)
	if err != nil {
		conf.LogError(conf.LogOption{}, "[AiAgent] switch language pack failed [%s]: %v", code, err)
		return
	}
	conf.LogInfo(conf.LogOption{}, "[AiAgent] language pack switched to [%s] (%s); new logs take effect immediately",
		conf.GConf.Language, file)
}

// handleLanguageInfo 收到控制器回报的当前语言后**对齐本端**（CommandA="LanguageInfo"，2026-09-22）。
//
// 只在不一致时才切：切换会重新加载语言包，一致时什么都不做（注册后每次连接都会查一次，
// 不比较的话每次重连都白做一次加载）。
func handleLanguageInfo(tcpData conf.TcpDataType) {
	code := T.JsonGetByPathStr(tcpData.Data, "Data")
	if code == "" || !conf.IsSafeLangCode(code) {
		return
	}
	if conf.GConf.Language == code {
		conf.LogDebug(conf.LogOption{LangKey: "ai.LanguageSync-02"}, "", code)
		return
	}
	conf.LogInfo(conf.LogOption{LangKey: "ai.LanguageSync-01"}, "", conf.GConf.Language, code)
	handleChangeLanguage(tcpData)
}

func handleDeleteTaskClean(tcpData conf.TcpDataType) {
	var req struct {
		TaskIde string `json:"TaskIde"`
	}
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || req.TaskIde == "" {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-12"}, "")
		return
	}

	aiAgent.Manager.StopTaskByTaskIde(req.TaskIde)

	if err := aiAgent.DeleteTaskAuditDirs(req.TaskIde); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-13"}, "", err)
	}

	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-14"}, "", req.TaskIde)
}

// handleSetAiConfig 处理控制器下发的 AI 配置（整份覆盖内存配置）
func handleSetAiConfig(tcpData conf.TcpDataType) {
	var cfg conf.AiConfig
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &cfg); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-15"}, "", err)
		return
	}

	LTcp.Lock()
	conf.GConf.AiConfig = cfg
	LTcp.Unlock()

	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-16"}, "",
		cfg.Provider.Model, cfg.Provider.BaseUrl, cfg.Browser.Headless, cfg.Agent.DangerConfirm, cfg.Agent.MaxSteps)
	// 2026-09-12：应用日志详细度开关（配置可降级为精简；环境变量 AIAGENT_VERBOSE 可临时覆盖）
	conf.ApplyLogConfig()

	// 配置热更新：通知引擎（浏览器参数/并发上限等在下一个任务生效，进行中任务不受影响）
	aiAgent.Manager.OnConfigUpdated(cfg)
}

// handleSetLogLevel 应用控制器下发的日志级别（`SetLogLevel`，2026-10-09 开发者模式）。
//
// 载荷与扫描节点**同一份**（控制器一个函数广播给两端）：{"CommandA":"SetLogLevel","Data":{"Level":"debug"}}
// 应用逻辑在 confType.SetLogLevel（debug → 详细模式 + debug 级日志实时推 GUI）。
func handleSetLogLevel(tcpData conf.TcpDataType) {
	level := T.JsonGetByPathStr(tcpData.Data, "Data.Level")
	conf.SetLogLevel(level)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.LogLevel-01"}, "", level)
}

// handleSetScanFilter 处理控制器下发的全局扫描过滤规则（发包前门禁，2026-09-21）
//
// 载荷为共享模块 scanfilter.Config（与控制器/扫描节点同一份结构体）；
// 应用逻辑（规范化 + 指纹短路 + 落盘缓存）在 aiAgent.ApplyScanFilterSync。
func handleSetScanFilter(tcpData conf.TcpDataType) {
	var cfg scanfilter.Config
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &cfg); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-01"}, "", err)
		return
	}
	changed := aiAgent.ApplyScanFilterSync(cfg)
	//接收全局扫描过滤规则成功:共%d条规则,总开关%v,指纹%s,规则是否变化%v
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.ScanFilter-02"}, "",
		len(cfg.Rules), cfg.Enabled, cfg.RulesHash, changed)
}

// handlePentestTask 处理控制器下发的渗透任务
// 任务可能包含任务随行的最新配置（AiConfigJson），先应用再交给引擎执行。
func handlePentestTask(tcpData conf.TcpDataType) {
	var task conf.AiPentestTask
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &task); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-17"}, "", err)
		return
	}

	// 任务随行配置优先应用（防止注册时下发的配置已过期）
	if task.AiConfigJson != "" {
		var cfg conf.AiConfig
		if err := json.Unmarshal([]byte(task.AiConfigJson), &cfg); err == nil {
			LTcp.Lock()
			conf.GConf.AiConfig = cfg
			LTcp.Unlock()
			conf.ApplyLogConfig()
			// 2026-09-15 修复：此前只更新了全局 GConf，**没有通知引擎**，而会话快照取自
			// Manager 自己的 m.cfg（两者是不同变量）——于是这条"随行配置兜底"对会话实际不生效：
			// 节点若错过了注册时的 SetAiConfig 广播，任务包里即使带了最新服务商，
			// 会话仍会用旧配置。补上热更新，让兜底真正兜住。
			aiAgent.Manager.OnConfigUpdated(cfg)
		}
	}

	// 2026-09-12：任务明细日志（会话/漏洞/目标/白名单/无人值守/提示词长度），便于核对下发了什么
	conf.LogInfo(conf.LogOption{LangKey: "aiFun.TcpData-03"}, "",
		task.SessionId, task.VulnDetail.VulnName, task.VulnDetail.URL, task.Unattended,
		len(task.TargetScope), len(task.PromptContent), len(task.AuditPackages))

	// 异步执行：Agent 循环耗时可达数分钟，绝不能阻塞收包线程
	go aiAgent.Manager.RunTask(task)
}

// handleTaskConfirm 处理用户对危险动作的裁决（允许/拒绝）
func handleTaskConfirm(tcpData conf.TcpDataType) {
	var confirm conf.AiTaskConfirm
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &confirm); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-18"}, "", err)
		return
	}
	aiAgent.Manager.ResolveConfirm(confirm)
}

// handleTaskStop 处理终止任务指令
func handleTaskStop(tcpData conf.TcpDataType) {
	var stop conf.AiStopTask
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &stop); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-19"}, "", err)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-20"}, "", stop.SessionId, "原因:", stop.Reason)
	aiAgent.Manager.StopTask(stop.SessionId, stop.Reason)
}

// handleCaVerifyTask 处理控制器下发的审计发现验证任务（解析后转 aiAgent 执行）
func handleCaVerifyTask(tcpData conf.TcpDataType) {
	var vt conf.CaVerifyTask
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &vt); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-21"}, "", err)
		return
	}
	if vt.SessionId == "" || len(vt.Findings) == 0 {
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.caVerify-01"}, "", vt.SessionId, "条数=", len(vt.Findings))
	go aiAgent.RunCaVerify(vt)
}

// handleCaFixTask 处理 AI 修复代码生成任务（解析后转 aiAgent 执行）
func handleCaFixTask(tcpData conf.TcpDataType) {
	var ft conf.CaFixTask
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &ft); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-22"}, "", err)
		return
	}
	if ft.FindingId == "" {
		return
	}
	aiAgent.RunCaFix(ft)
}

// handleSendUserHint 处理用户发送的引导提示（2026-09-04 新增；2026-09-14 修复投递）
//
// 2026-09-14 修复：此前只投给 taskReceiver 的提示队列，而**真实会话（Manager/Session）从不读该队列**
// （唯一消费者是遗留的占位工作流 executeWorkflow，且其 processUserHint 只是打日志的 TODO）——
// 即用户在 GUI 里输入的引导语从未进入 AI 上下文。现优先投给真实会话：
//   - 会话有回合在跑 → 入队，循环下一轮注入为 user 消息；
//   - 会话已结束且已启用续聊 → 立即启动一轮人工续聊（不计入最大轮数）；
//   - 会话不存在/未启用 → 通过错误事件明确告知用户（"请先启用继续对话" / "上下文已释放"）。
//
// 仅当 Manager 里没有该会话时，才回退到遗留队列（保持占位工作流路径可用）。
func handleSendUserHint(tcpData conf.TcpDataType) {
	var req conf.AiUserHintRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-23"}, "", err)
		return
	}
	display, contextHint := req.Hint, req.Hint
	if len(req.Attachments) > 0 {
		// 附件（2026-12-27）：先落盘再投递。投递失败时文件留在会话目录里无害（下次成功投递会覆盖同名批次之外的新批次）。
		saved, failed, dir := aiAgent.SaveHintAttachments(req.SessionId, req.Attachments)
		names := make([]string, 0, len(saved)+len(failed))
		for _, f := range saved {
			names = append(names, f.Rel)
		}
		attachLine := "[附件] " + strings.Join(names, ", ")
		if len(failed) > 0 {
			attachLine += "（未收到：" + strings.Join(failed, "；") + "）"
		}
		if len(attachLine) > 600 {
			attachLine = attachLine[:600] + "…"
		}
		display = strings.TrimSpace(req.Hint)
		if display == "" {
			display = attachLine
		} else {
			display += "\n" + attachLine
		}
		contextHint = strings.TrimSpace(req.Hint)
		if contextHint == "" {
			// 只发附件没打字：给模型一句明确的说明，避免空 user 消息
			contextHint = "用户提供了以下文件，请结合此前的任务目标阅读并分析。"
		}
		contextHint += aiAgent.BuildHintAttachmentContext(saved, failed, dir)
		conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-02"}, "", req.SessionId, len(saved), len(failed))
	}
	if err := aiAgent.Manager.SendUserHint(req.SessionId, display, contextHint); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-24"}, "", err)
		// 明确回报用户：GUI 会在事件流里看到失败原因（此前是静默丢弃，用户以为提示生效了）
		aiAgent.Manager.NotifySessionError(req.SessionId, err.Error())
		// 回退遗留队列（占位工作流路径）
		if taskReceiver != nil {
			_ = taskReceiver.HandleSendUserHint(tcpData.JsonCommandAndData.Data)
		}
	}
}

// handleGetSessionStats 处理"请求会话统计快照"（2026-09-14 新增）
// GUI 历史任务聊天框的统计按钮 → 控制器转发 → 本方法计算并回 AiCmdSessionStats。
// 会话不存在（未保留/已释放）时也回一份"空统计"，避免 GUI 一直转圈。
func handleGetSessionStats(tcpData conf.TcpDataType) {
	var req conf.AiResumeTaskRequest // 复用 {sessionId} 形态的请求体
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-25"}, "", err)
		return
	}
	if req.SessionId == "" {
		return
	}
	aiAgent.Manager.SendSessionStats(req.SessionId)
}

// handleResumeTask 处理「启用继续对话」（2026-09-14 新增）
// GUI 历史任务 → 控制器 → 本方法：把保留上下文的会话标记为可续聊，并回一条 info 事件；
// 用户随后发送的提示会触发一轮人工续聊（不计入最大轮数）。
func handleResumeTask(tcpData conf.TcpDataType) {
	var req conf.AiResumeTaskRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-26"}, "", err)
		return
	}
	if err := aiAgent.Manager.ResumeSession(req.SessionId); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-27"}, "", err)
		aiAgent.Manager.NotifySessionError(req.SessionId, "启用继续对话失败："+err.Error())
	}
}

// handleSandboxMode 处理会话沙盒权限切换（2026-09-05 新增）
// GUI 交互引导 → 控制器转发（AiCmdSandboxMode）→ 运行中会话立即生效（Agent.go 工具确认链路读取）。
func handleSandboxMode(tcpData conf.TcpDataType) {
	var req conf.AiSandboxModeRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-28"}, "", err)
		return
	}
	aiAgent.Manager.SetSessionSandbox(req.SessionId, req.Mode)
}

// handleReasoningMode 处理会话「显示思考过程」切换（2026-09-16 新增）。
// GUI → 控制器 →（AiCmdReasoningMode）→ 运行中/已 parked 会话立即生效。
// Enabled 为指针：nil 表示"未传"→ 不动（避免省略字段被当成关闭）。
func handleReasoningMode(tcpData conf.TcpDataType) {
	var req conf.AiReasoningModeRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-29"}, "", err)
		return
	}
	if req.SessionId == "" || req.Enabled == nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-30"}, "")
		return
	}
	aiAgent.Manager.SetSessionReasoning(req.SessionId, *req.Enabled)
}

// handleSetModel 处理会话级模型切换（2026-09-05 新增）
// GUI 交互引导 → 控制器转发（AiCmdSetModel）→ 仅本会话生效（Session.EffectiveProvider 读取），
// 其它会话继续使用默认组+默认模型。
func handleSetModel(tcpData conf.TcpDataType) {
	var req conf.AiModelSwitchRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-31"}, "", err)
		return
	}
	aiAgent.Manager.SetSessionModel(req.SessionId, req.ProviderName, req.ModelName)
}

// handleStreamCtrl 处理会话流式输出推送开关（2026-09-05 新增）
// GUI 选中任务才发 Enabled=true；切换/关闭发 false——LLM 增量只在开启时推 thought_delta 事件。
func handleStreamCtrl(tcpData conf.TcpDataType) {
	var req conf.AiStreamCtrlRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-32"}, "", err)
		return
	}
	aiAgent.Manager.SetSessionStream(req.SessionId, req.Enabled)
}

// handleCtrlSetAvailable 处理控制器停用/恢复指令（2026-09-05 引擎节点管理）
// Available=false：AiAgentRequestTaskLoop 与 AiTaskReceiver 拉取循环停止请求任务，
// 直到控制器下发恢复（Available=true）。
func handleCtrlSetAvailable(tcpData conf.TcpDataType) {
	var req struct {
		Available bool `json:"Available"`
	}
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-33"}, "", err)
		return
	}
	conf.GConf.Available.Store(req.Available)
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-34"}, "", req.Available)
}

// handleCtrlRestartNode 处理控制器重启指令（2026-09-05 引擎节点管理，2026-09-06 改真进程重启）
// 真进程重启：spawn 新进程（自身可执行文件 + 原参数）后退出旧进程——程序真正重启；
// spawn 失败回退为软重启（断开 TCP，由 StartTcp 自动重连重注册）。
func handleCtrlRestartNode(tcpData conf.TcpDataType) {
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-35"}, "")
	if restartSelfProcess() {
		return // 新进程已启动，旧进程即将退出
	}
	// 软重启回退
	restartRequested.Store(true)
	if tcpClient != nil {
		if conn := tcpClient.GetTcpConn(); conn != nil {
			_ = conn.Close()
		}
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-36"}, "")
}

// restartSelfProcess 启动自身可执行文件的新进程（成功后旧进程立即退出）
// 2026-09-06 加固：Windows 下子进程脱离父进程控制台与作业对象，stdio 重定向到日志文件。
// 2026-09-07 再加固（多级降级，与扫描节点一致）：作业不允许脱离（GoLand 等启动器）时
// 降级为不脱离作业 spawn；候选 exe 路径失效时换 os.Args[0] 重试；全部失败回退软重启。
func restartSelfProcess() bool {
	// 候选可执行文件路径：GoLand 临时构建目录被重建后 os.Executable() 可能已失效
	exeCandidates := make([]string, 0, 2)
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeCandidates = append(exeCandidates, exe)
	}
	if len(os.Args) > 0 && os.Args[0] != "" {
		exeCandidates = append(exeCandidates, os.Args[0])
	}

	// 子进程标准流重定向到**系统日志**（2026-09-15 改）：
	// 此前写 AiConfig/restart-child.log —— 实测长期 0 字节（脱离父进程控制台后拿不到内容），
	// 排查"重启后进程起没起来"时形同虚设。现直接续写当天的 log/system/aiagent-system-<日期>.log，
	// 新进程的启动输出与主日志落在同一文件（O_APPEND 追加，不覆盖已有内容）。
	childLog := conf.SystemLogPath()
	_ = os.MkdirAll(filepath.Dir(childLog), 0755)

	var lastErr error
	for _, exe := range exeCandidates {
		// 先尝试脱离作业对象（最干净）；作业不允许脱离时降级为不脱离重试
		for _, detachJob := range []bool{true, false} {
			cmd := buildRestartCmd(exe, childLog, detachJob)
			err := cmd.Start()
			if err == nil {
				conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-37"}, "", cmd.Process.Pid, childLog)
				os.Exit(0)
				return true
			}
			lastErr = err
		}
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.TCPData-38"}, "", lastErr, exeCandidates)
	return false
}

// buildRestartCmd 组装重启子进程命令：stdio 重定向到 childLog（打开失败则不设置，子进程
// 输出进 null 设备），detachJob=true 时尝试脱离父进程作业对象（见 configDetachedProcess）。
func buildRestartCmd(exe, childLog string, detachJob bool) *exec.Cmd {
	cmd := exec.Command(exe, os.Args[1:]...)
	if detachJob {
		configDetachedProcess(cmd)
	} else {
		configDetachedNoJob(cmd)
	}
	if outFile, err := os.OpenFile(childLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644); err == nil {
		cmd.Stdout = outFile
		cmd.Stderr = outFile
	}
	cmd.Stdin = nil
	return cmd
}
