package confType

import "encoding/json"

// ============================================================================
// AiType —— AiAgent 协议消息结构体与 AI 配置定义
// ============================================================================
// 本文件与 TestSecController/config/AiAgent.go 是「协议镜像」：
// 控制器侧与 AiAgent 侧字段名/json 标签必须完全一致，修改任何一侧必须同步另一侧。
// ============================================================================

// 一级指令常量（与控制器 conf.AiChannel 等一致）
const (
	AiChannel    = "aiagent"      //AiAgent 专用一级指令通道
	ToGuiChannel = "ToGuiVueData" //控制器→GUI 回传通道（AiAgent 不发送，仅识别）
)

// 二级指令常量（与控制器 conf.AiCmdXxx 一致）
const (
	AiCmdRegClient   = "regClient"       //AiAgent→控制器 注册
	AiCmdPentestTask = "AiPentestTask"   //控制器→AiAgent 下发渗透任务
	AiCmdProgress    = "AiAgentProgress" //AiAgent→控制器 过程事件流
	AiCmdResult      = "AiAgentResult"   //AiAgent→控制器 最终结果
	AiCmdConfirm     = "AiAgentConfirm"  //控制器→AiAgent 用户对危险动作的裁决
	AiCmdStop        = "AiStopTask"      //控制器→AiAgent 终止任务
	AiCmdSetConfig   = "SetAiConfig"     //控制器→AiAgent 下发 AI 配置
	// AiCmdSetLogLevel 控制器→AiAgent 同步日志级别（2026-10-09 开发者模式）。
	// 镜像约束：TestSecController common.CmdSetLogLevel、TestSecScanClient scanFun/TCPData.go
	// 的 `case "SetLogLevel"` —— 三端**逐字一致**（控制器同一份载荷广播给两端）。
	AiCmdSetLogLevel = "SetLogLevel"
	// AiCmdDebugLog AiAgent→控制器 调试日志实时转发（开发者模式）。
	// 值必须与控制器 conf.AiCmdDebugLog、扫描节点/控制器的 pushGUI **逐字一致**
	// ——GUI 端按 CommandA 分流（MsgDebug → 只写日志面板，不点状态栏）。
	AiCmdDebugLog               = "MsgDebug"
	AiCmdHeartbeat              = "AiAgentHeartbeat"         //AiAgent→控制器 心跳上报（阶段4，10s 周期）
	AiCmdOobDomain              = "AiOobGetDomain"           //AiAgent→控制器 申请 AI 专用反连域名（OOB 集成）
	AiCmdOobDomainResult        = "AiOobGetDomainResult"     //控制器→AiAgent 反连域名应答
	AiCmdOobHits                = "AiOobCheckHits"           //AiAgent→控制器 按标签查询反连命中
	AiCmdOobHitsResult          = "AiOobCheckHitsResult"     //控制器→AiAgent 命中记录应答
	AiCmdNetworkAccess          = "AiNetworkAccess"          //AiAgent→控制器 范围申请（2026-12-19，R4：越界主机 in_scope/approval_pending/denied）
	AiCmdNetworkAccessResult    = "AiNetworkAccessResult"    //控制器→AiAgent 范围申请应答
	AiCmdTrafficIntercept       = "AiTrafficIntercept"       //AiAgent→控制器 流量拦截审批（2027-01-02，第五轮 T：规则命中的请求登记到控制器「范围申请」，等管理员批准；Action=cancel 撤回超时的申请）
	AiCmdTrafficInterceptResult = "AiTrafficInterceptResult" //控制器→AiAgent 流量拦截审批回执（批准 / 拒绝 / 永不放行）
	AiCmdSideQuestion           = "AiSideQuestion"           //控制器→AiAgent 支线提问（2026-12-19，R10：不打断主会话的一次无工具补全）
	AiCmdSideQuestionResult     = "AiSideQuestionResult"     //AiAgent→控制器 支线提问应答
	AiCmdLlmUsage               = "AiLlmUsage"               //AiAgent→控制器 LLM 用量台账批量上报（2026-12-20），Data: []AiLlmUsageRow
	AiCmdPocGenerate            = "AiGeneratePoc"            //AiAgent→控制器 提交 AI 生成的 Go POC 源码
	AiCmdPocGenerateResult      = "AiGeneratePocResult"      //控制器→AiAgent POC 入库应答
	AiCmdReportFinding          = "AiReportFinding"          //AiAgent→控制器 上报 AI 新发现的漏洞（写入扫描结果库）
	AiCmdReportFindingResult    = "AiReportFindingResult"    //控制器→AiAgent 发现入库应答
	AiCmdCaVerifyTask           = "CaVerifyTask"             // 控制器→AiAgent 发现 AI 验证任务（第二期）
	AiCmdCaVerifyResult         = "CaVerifyResult"           // AiAgent→控制器 验证结论回传
	AiCmdCaFixTask              = "CaFixTask"                // 控制器→AiAgent AI 修复代码生成任务（第二期）
	// AiCmdCaFindingsPush AiAgent→控制器 代码审计粗筛发现**增量落库**（2026-09-17）：
	// 粗筛一完成就推，让「查看代码审计结果」立即可见；此前只随会话终态结果推送，
	// 于是审计跑完（尤其 POC 逐条验证耗时数分钟）甚至会话中断期间，结果面板一直是空的。
	AiCmdCaFindingsPush  = "AiCaFindingsPush"
	AiCmdCaFixResult     = "CaFixResult"       // AiAgent→控制器 修复代码回传
	AiCmdRequestTask     = "RequestAiTask"     //AiAgent→控制器 空闲时主动拉取任务（2026-08-30 新增）
	AiCmdCaRules         = "SetCaRules"        //控制器→AiAgent 下发代码审计规则集（注册时+规则变更时，含聚合哈希）
	AiCmdPromptSyncCheck = "AiPromptSyncCheck" //AiAgent→控制器 提示词组哈希比对（注册后上报，不一致控制器全量同步）
	AiCmdAgentInfo       = "AiAgentInfoReport" //AiAgent→控制器 内置工具目录上报（注册后，供 GUI 技能库展示）
	// AiCmdSetToolCatalog 控制器→AiAgent 内置工具多语言目录同步（2026-09-29 新增，载荷 AiToolCatalogSync）。
	// 镜像约束：与控制器 conf.AiCmdSetToolCatalog 逐字一致。控制器在 AiAgent 注册时下发
	//（数据源 CtlConfig/aiTools/aiTools.json，CatalogHash=sha256(tools JSON)）；
	// AiAgent 比对本地缓存 AiConfig/ai_tools_cache.json，哈希变化才落盘；
	// 上报工具目录（AiCmdAgentInfo）时把多语言描述/示例入参合并进各条目供 GUI 按语言展示。
	AiCmdSetToolCatalog = "SetAiToolCatalog"
	// AiCmdSetHookRules 控制器→AiAgent AI 请求 Hook 规则同步（2026-09-20 新增，载荷 AiHookRules）。
	// 镜像约束：与控制器 conf.AiCmdSetHookRules 逐字一致；GUI 保存 Hook 规则后与 AiAgent 注册后各下发一次。
	AiCmdSetHookRules = "SetAiHookRules"
	// AiCmdHookPush AiAgent→控制器 AI 请求 Hook 报文上报（2026-09-20 新增，载荷 HookTableLogRecord）。
	// 镜像约束：与控制器 conf.AiCmdHookPush 逐字一致。报文走控制器既有的 Hook 聚合管线，
	// 与扫描节点的 SaveHookScanTaskList 落到同一份 log/hook/<TaskIde>.json。
	AiCmdHookPush = "AiHookPush"
	// AiCmdSetScanFilter 控制器→AiAgent 全局扫描过滤规则同步（2026-09-21 新增，载荷 scanfilter.Config）。
	// 镜像约束：二级指令名 "SaveScanFilterRules" 与控制器/扫描节点逐字一致；
	// 控制器在 AiAgent 注册时、以及每次拉 AI 任务（RequestAiTask）指纹比对不一致时各下发一次。
	// 命中规则的请求【不发送】——这是"扫描前门禁"，避免写操作/上传/SQL 包造成数据库脏数据。
	AiCmdSetScanFilter = "SaveScanFilterRules"

	// 系统融合指令（2026-09-01 新增）：AI 与扫描节点/漏洞库/代码审计规则完全融合
	// AiAgent→控制器发起系统查询，控制器经 TCP 调扫描节点或读库查询后回传
	// 一律走 oobSendRequest 挂起-应答模式：reqID 经 Command3 携带，Command4 回传唤醒
	AiCmdSystemQuery       = "AiSystemQuery"       //AiAgent→控制器 系统融合查询（系统级工具通用入口）
	AiCmdSystemQueryResult = "AiSystemQueryResult" //控制器→AiAgent 系统查询应答

	// SCA 离线库查询（2026-10-24 新增，内网兜底）：与控制器 conf.AiCmdScaQuery 逐字一致。
	// 走 scaSendRequest 挂起-应答模式（同 OobClient）：reqID 经 Command3 携带，Command4 回传唤醒。
	AiCmdScaQuery       = "AiScaQuery"       //AiAgent→控制器 按组件清单查 SCA 离线库（控制器同时沉淀组件名）
	AiCmdScaQueryResult = "AiScaQueryResult" //控制器→AiAgent SCA 离线库查询应答

	// 用户交互指令（2026-09-04 新增，交互式聊天用）
	AiCmdAiOutput = "aiOutput" //AiAgent→控制器 实时文本输出上报（落库 ai_conversation 表供 GUI 轮询）
)

// 系统融合查询类型常量（AiSystemQuery.Type 取值，2026-09-01 新增）
const (
	AiSysQryVulnList      = "vuln_list"      //查任务关联漏洞列表
	AiSysQryVulnDetail    = "vuln_detail"    //查单条漏洞明细（含完整 Requests 数据包）
	AiSysQryScanNodeList  = "scan_node_list" //查在线扫描节点列表
	AiSysQryRequestVerify = "request_verify" //派漏洞给扫描节点走 GoPocTest 验证（异步任务回执）
	AiSysQryAuditRules    = "audit_rules"    //读控制器端代码审计规则集（与 AiAgent 本地缓存哈希比对）
	// 内置漏洞检测（2026-09-17 新增，镜像控制器 config.AiAgent.go）：
	// 直接调用**扫描节点的内置检测器**（SQLi 四型/XSS 三型/DNSLog/目录浏览/未授权），
	// 而不是让 AI 逐个 payload 手搓请求——节点侧那套按 ScanSeed 分级 + 按参数位置
	// （query/form/json/formjson）自动替换的机制更快也更全。
	AiSysQryBuiltinPayloads = "builtin_payloads" //查内置检测类型与 payload 清单（告诉 AI 内置了哪些 payload）
	AiSysQryBuiltinDetect   = "builtin_detect"   //对给定请求跑一次内置检测（回传是否命中 + 证据 + 用了哪些 payload）
	// AI 用**自己写的 POC**（yaml 模板 或 go 源码）派扫描节点跑一次，**什么都不落库**（2026-09-20）。
	// 与 generate_poc 语义相反：那个写全局 POC 模板库（通用能力），这个只跑一次（临时验证）。
	// yaml 形态回传每一步的真实请求与响应（判定权在 AI）；go 形态回传 findings + logs。
	AiSysQryRunTempPoc = "run_temp_poc"
)

// 过程事件类型常量（AiProgressEvent.Type 取值）
const (
	AiEventThought      = "thought"       //AI 思考/推理文本
	AiEventThoughtDelta = "thought_delta" //AI 思考流式增量（2026-09-05：仅当 GUI 选中该会话并开启流推送时产生，
	//              不落盘历史文件，GUI 打字机渲染后随完整 thought 事件收起）
	AiEventAction      = "action"          //即将执行的工具调用
	AiEventObservation = "observation"     //工具执行观察结果
	AiEventScreenshot  = "screenshot"      //浏览器截图（Base64 JPEG）
	AiEventConfirmReq  = "confirm_request" //危险动作请求人工确认
	AiEventWarn        = "warn"            //高危动作提示（红色高亮展示，不阻塞执行，2026-09-01 权限分级新增）
	AiEventError       = "error"           //错误
	AiEventInfo        = "info"            //一般提示
	// AiEventUserHint 用户引导提示的**回显事件**（2026-09-15 新增）：AiAgent 收到并受理用户提示时
	// 原样回发一条，使"用户说过什么"出现在会话过程里、并随历史落盘可回放。此前用户消息在事件流中
	// 完全不可见（发完消息界面上什么都不显示，用户只能怀疑消息没发出去）。
	// 镜像约束：控制器 config/AiAgent.go 的同名常量必须逐字一致（GUI 同时按该值渲染用户气泡）。
	AiEventUserHint = "user_hint"

	// AiEventTraffic 请求流量流水事件（2027-01-02，traffic_guard.go）：Type=traffic 的过程事件带一批 AiTrafficEntry，
	// 控制器**只实时转发不落盘**（页面级请求量大，落盘会把 events.jsonl 刷爆），GUI「流量监控」tab 经总线接收。
	// 镜像：controller config.AiAgent.go 与 GUI aiTrafficBus.ts 必须一致。
	AiEventTraffic = "traffic"

	// AiEventKindAuditPoc 「动作来源」取值（AiProgressEvent.Kind，2026-09-16）：
	// 代码审计自动构建 POC 阶段真实外发的 HTTP 请求。**不是模型选的工具**，
	// 故与 ReAct 循环的工具调用在界面上区分展示（「构建 POC」vs「调用工具」）。
	// 镜像：controller config.AiAgent.go 与 GUI utils/aiEventStream.ts 必须一致。
	AiEventKindAuditPoc = "audit_poc"

	// ── 里程碑埋点（AiProgressEvent.Kind 取值，前缀 "ms."，2026-09-17）──────────
	//
	// 用途：GUI「AI 渗透代理 → 工作流日志」的思维导图**直接由埋点构建**。
	//
	// 背景（用户诉求）：此前导图由 GUI 正则解析事件的**中文自由文本**来猜流程
	//（如 "自动验证 3/8：… → 已确认（POC 验证成功…）"），于是：① 文案一改就解析失败；
	// ② 一条发现下还挂出"构建 POC N 个 → 每条 POC 明细"等中间节点，导图爆炸，
	// 而用户只要关键节点。故改为在**流水线关键点**主动发结构化埋点：
	//   - Kind = 里程碑名（本组常量；`ms.` 前缀便于 GUI 一眼区分于 audit_poc / 普通调用）；
	//   - Args = 埋点载荷 JSON（机器可读字段集合，如 {"ref":"f-0001","index":1,"total":50}）；
	//   - Ref  = 关联身份（**发现级** Id，如 f-0001）：GUI 据此把工具调用/POC 结果挂到
	//            对应的漏洞分支下，不再靠"事件在流里的位置区间"猜测归属；
	//   - Content 仍是**给人看的一句话**（会话过程页签照旧展示，不因埋点而变难读）。
	//
	// 镜像约束（三端逐字一致）：controller config.AiAgent.go 与 GUI utils/aiEventStream.ts。
	// GUI 按**前缀**判定里程碑（kind 以 "ms." 开头），故新增里程碑必须保持该前缀。
	AiMsPrefix      = "ms."             //里程碑 Kind 前缀（GUI 按它判定，勿改）
	AiMsSession     = "ms.session"      //会话开始（载荷含目标/阶段/模型 → 导图根节点的"域名"来源）
	AiMsAuditScan   = "ms.audit_scan"   //代码审计粗筛完成（载荷含候选/总条数）
	AiMsAuditDedup  = "ms.audit_dedup"  //审计发现去重完成（载荷含去重前/后条数）
	AiMsVerifyStart = "ms.verify_start" //开始对候选逐条构建 POC（载荷含待验证条数/目标）
	AiMsFindingDone = "ms.finding_done" //单条发现结论（Ref=发现 Id；载荷含判定与 POC 成败）
	AiMsVerifyDone  = "ms.verify_done"  //自动验证汇总（载荷含确认/误报/未完成/POC 成功条数）
)

// AI 任务状态常量（与控制器 conf.AiTaskStatus 一致）
const (
	AiTaskRunning = "running" //执行中
	AiTaskDone    = "done"    //正常完成
	AiTaskFailed  = "failed"  //执行失败
	AiTaskStopped = "stopped" //用户终止
	AiTaskRefused = "refused" //用户拒绝危险动作导致无法继续
)

// AiConfig AI 渗透代理全局配置（控制器持久化于 CtlConfig.yaml ai: 段，整份下发）
type AiConfig struct {
	Provider     AiProviderConfig `json:"provider" yaml:"provider"`                             //LLM 服务商连接配置
	Browser      AiBrowserConfig  `json:"browser" yaml:"browser"`                               //浏览器自动化配置
	Agent        AiAgentRunConfig `json:"agent" yaml:"agent"`                                   //Agent 运行限制
	Trigger      AiTriggerConfig  `json:"trigger" yaml:"trigger"`                               //自动触发条件（控制器侧使用，AiAgent 不判定但保留结构）
	Log          AiLogConfig      `json:"log" yaml:"log"`                                       //日志详细度（2026-09-12 新增）
	PromptGroups []AiPromptGroup  `json:"promptGroups,omitempty" yaml:"promptGroups,omitempty"` //提示词组（阶段2，AiAgent 仅保留结构）
	Skills       []AiSkill        `json:"skills,omitempty" yaml:"skills,omitempty"`             //技能库（阶段2，AiAgent 仅保留结构）
	//内置场景提示词库（2026-09-05，镜像控制器）：GUI 展示/编辑用，AiAgent 不消费
	BuiltinPromptGroups []AiPromptGroup `json:"builtinPromptGroups,omitempty" yaml:"-"`
	//LLM 服务商组（2026-09-05，镜像控制器）：会话级模型切换用；Provider 为默认组+默认模型合成值
	ProviderGroups []AiProviderGroup `json:"providerGroups,omitempty" yaml:"-"`
}

// AiModelConfig 服务商组内单个模型（2026-09-05，镜像控制器 config.AiModelConfig）
type AiModelConfig struct {
	Name        string  `json:"name"`
	IsDefault   bool    `json:"isDefault"`
	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"maxTokens,omitempty"`
}

// AiProviderGroup LLM 服务商组（2026-09-05，镜像控制器 config.AiProviderGroup）
type AiProviderGroup struct {
	Name        string  `json:"name"`
	IsDefault   bool    `json:"isDefault"`
	BaseUrl     string  `json:"baseUrl"`
	ApiKey      string  `json:"apiKey"`
	ProxyUrl    string  `json:"proxyUrl"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"maxTokens"`
	// Format 组级 API 协议格式（2026-09-12 新增），见 AiProviderConfig.Format
	Format string          `json:"format,omitempty"`
	Models []AiModelConfig `json:"models,omitempty"`
}

// AiLogConfig 日志详细度配置（2026-09-12 新增）
// Level="" 或 "verbose"（默认）打印收指令/拉取/LLM/工具/浏览器等过程日志；
// "quiet"/"key" 仅打印任务开始/结束/失败等关键日志。
// 用字符串而非 bool：yaml/json 缺该字段时不覆盖默认（保持详细），避免整份配置下发后静默降级。
// 可用环境变量 AIAGENT_VERBOSE=0/1 临时覆盖。
type AiLogConfig struct {
	Level string `json:"level,omitempty" yaml:"level,omitempty"`
}

// AiProviderConfig LLM 服务商连接配置（OpenAI 兼容 /v1/chat/completions）
type AiProviderConfig struct {
	BaseUrl     string  `json:"baseUrl" yaml:"baseUrl"`         //API 根地址（不含 /chat/completions）
	ApiKey      string  `json:"apiKey" yaml:"apiKey"`           //API Key
	Model       string  `json:"model" yaml:"model"`             //模型名
	Temperature float64 `json:"temperature" yaml:"temperature"` //采样温度
	MaxTokens   int     `json:"maxTokens" yaml:"maxTokens"`     //单次回复最大 token，0=默认
	ProxyUrl    string  `json:"proxyUrl" yaml:"proxyUrl"`       //LLM API 出网代理（http/socks5://host:port），空=直连（LLM 与目标站代理分离）
	// Format API 协议格式（2026-09-12 新增，镜像控制器 config.AiProviderConfig.Format）：
	// 空/openai=OpenAI Chat Completions；openai-responses=OpenAI Responses API；anthropic=Anthropic Messages API
	Format string `json:"format" yaml:"format"`
	// Fallbacks 备用模型（R9，2026-12-19，最多 2 个）：主模型熔断/鉴权失败/内容拒绝时依次切换。
	// 需环境变量 TSS_AI_LLM_FAILOVER=1 开启，默认不生效。
	Fallbacks []AiProviderConfig `json:"fallbacks,omitempty" yaml:"fallbacks,omitempty"`
}

// AiSideQuestionRequest 支线提问请求（控制器→AiAgent，R10）
type AiSideQuestionRequest struct {
	SessionId string `json:"SessionId"` // 目标会话
	Question  string `json:"Question"`  // 操作员的问题
	ReqId     string `json:"ReqId"`     // 请求 ID（应答原样带回）
}

// AiSideQuestionResult 支线提问应答（AiAgent→控制器，R10）
type AiSideQuestionResult struct {
	SessionId string `json:"SessionId"`
	ReqId     string `json:"ReqId"`
	Answer    string `json:"Answer"`
	Error     string `json:"Error,omitempty"`
}

// AiBrowserConfig 浏览器自动化配置（chromedp）
type AiBrowserConfig struct {
	Headless   bool   `json:"headless" yaml:"headless"`     //true=无头 false=有头(本机可见浏览器窗口)
	ChromePath string `json:"chromePath" yaml:"chromePath"` //Chrome/Edge 路径，空=自动探测
	TimeoutSec int    `json:"timeoutSec" yaml:"timeoutSec"` //单次浏览器操作超时（秒）
	UserAgent  string `json:"userAgent" yaml:"userAgent"`   //自定义 UA，空=浏览器默认
	// 2026-09-13 共享浏览器实例池（镜像约束：与控制器 config.AiBrowserConfig 逐字一致）：
	// 同 (代理,UA,Chrome路径,无头) 的会话共享一个 Chrome 实例，各自持有自己的标签页。
	MaxSessionsPerInstance int `json:"maxSessionsPerInstance" yaml:"maxSessionsPerInstance"` //同一 Chrome 实例最多共享的会话数（默认 4，超出自动再起实例）
	IdleCloseSec           int `json:"idleCloseSec" yaml:"idleCloseSec"`                     //引用归零后延迟关闭实例的秒数（默认 120，期间新任务复用同一窗口）
}

// AiHardeningConfig 加固与运维开关（2026-12-19，R8–R10 + 拨号锁定）。
// AiAgent 可能远程批量部署、改不了环境变量，所以这些开关随 AiConfig.agent.hardening 由控制器下发
// （GUI「AI 渗透测试代理」设置页的「安全加固」tab）。值为字符串：空=默认；"1"=开；"0"=关。
// 代理侧优先级：环境变量 > 本配置 > 默认值（环境变量留给单机调试）。
type AiHardeningConfig struct {
	// PinDial 拨号时锁定：只拨已校验过的 IP（防 DNS 重绑定绕过内网拦截）。默认开
	PinDial string `json:"pinDial,omitempty" yaml:"pinDial,omitempty"`
	// ResolveCheck 解析后校验：域名解析出的 IP 落在内网/元数据地址即拒。默认开
	ResolveCheck string `json:"resolveCheck,omitempty" yaml:"resolveCheck,omitempty"`
	// EgressMode 出站节流：off（默认）/ quiet / balanced / aggressive
	EgressMode string `json:"egressMode,omitempty" yaml:"egressMode,omitempty"`
	// AssessUa 评估 UA：请求头标 TestSecScan-Assessment/<ver> (engagement=<任务ID>)，便于 SOC 归因授权测试。默认关
	AssessUa string `json:"assessUa,omitempty" yaml:"assessUa,omitempty"`
	// LlmFailover 主模型熔断/鉴权失败/内容拒绝时切换备用模型（ai.provider.fallbacks）。默认关
	LlmFailover string `json:"llmFailover,omitempty" yaml:"llmFailover,omitempty"`
	// SideQuestion 允许对内置代理会话做支线提问（GUI 支线提问栏 / MCP ai.side_question）。默认开（"0" 关）
	SideQuestion string `json:"sideQuestion,omitempty" yaml:"sideQuestion,omitempty"`
	// RiskScore 危险动作确认弹窗显示风险分与命中理由。默认开（"0" 关）
	RiskScore string `json:"riskScore,omitempty" yaml:"riskScore,omitempty"`
	// LlmJudge LLM 安全审查器：发包/改状态类工具调用执行前由模型做 DENY / ALLOW / ASK 判定。默认关
	LlmJudge string `json:"llmJudge,omitempty" yaml:"llmJudge,omitempty"`
	// TrafficGuard 流量拦截监控：全部请求入流水；规则命中改为"拦截待审批"；浏览器页面级请求网络层阻断。默认关
	TrafficGuard string `json:"trafficGuard,omitempty" yaml:"trafficGuard,omitempty"`
	// TrafficAudit 流量审计：开启后**全部**请求流水（含放行的）实时推送到 GUI「流量监控」tab；关闭时只推拦截/审批相关的条目。默认关
	TrafficAudit string `json:"trafficAudit,omitempty" yaml:"trafficAudit,omitempty"`
}

// AiAgentRunConfig Agent 运行限制（防失控兜底）
type AiAgentRunConfig struct {
	MaxSteps        int  `json:"maxSteps" yaml:"maxSteps"`               //单任务最大轮数
	TotalTimeoutSec int  `json:"totalTimeoutSec" yaml:"totalTimeoutSec"` //单阶段总超时（秒），默认 3600；审计/渗透各享一份（控制器 config.AiAgent.go 逐字镜像）
	DangerConfirm   bool `json:"dangerConfirm" yaml:"dangerConfirm"`     //legacy：危险动作是否需 GUI 人工确认（2026-09-05 起由 DefaultSandbox 取代）
	MaxConcurrency  int  `json:"maxConcurrency" yaml:"maxConcurrency"`   //同时执行任务数上限
	//MaxTokensPerTask 单任务 token 预算上限，超出强制熔断结束（镜像控制器 config.AiAgent.go，逐字一致）。
	//语义（2026-09-16 修正，与同段其它字段统一）：0 = **不限制**；<0 = 引擎默认（5000w）；>0 = 该值。
	MaxTokensPerTask int `json:"maxTokensPerTask" yaml:"maxTokensPerTask"`
	// ConfirmTimeoutSec 人工确认等待超时（秒），默认 120；超时按拒绝处理（2026-09-01）
	ConfirmTimeoutSec int `json:"confirmTimeoutSec" yaml:"confirmTimeoutSec"`
	// DefaultSandbox 全局默认沙盒模式（2026-09-05，镜像控制器）：
	// safe=安全模式 / full=完全访问 / unattended=无人值守默认；会话级覆盖优先级更高
	DefaultSandbox string `json:"defaultSandbox" yaml:"defaultSandbox"`
	// UnattendedPolicy 无人值守策略（仅 DefaultSandbox=unattended 且任务无人值守时生效）：
	// deny=拒绝执行 confirm 级工具并告知 AI 换安全路径（默认）；allow=自动放行（留痕）；skip=跳过该工具
	UnattendedPolicy string `json:"unattendedPolicy" yaml:"unattendedPolicy"`
	// AuditVerifyMaxCalls 代码审计单条发现最大 LLM 调用次数（2026-09-13，镜像控制器；
	// 2026-09-23 去掉 15 硬上限）。
	// **语义（2026-09-23 修正）**：0/负数 = 不限制（用户诉求"这个不要设置上限"）；
	// >0 = 该调用次数上限。构成：1 次源码判定 + confirmed 后每轮 POC 尝试 2 次（构造+判定）。
	//
	// 现在界面**不再暴露本项**，用户填的是「单缺陷分析轮数」AuditPerFindingTurns，
	// 调用次数由 effectiveAuditCallBudget 推导（1 + 2×轮数）。本字段保留用于
	// ① 兼容旧配置/旧 GUI；② 手改 yaml 精确控制成本的高级用法（>0 时优先于轮数换算）。
	AuditVerifyMaxCalls int `json:"auditVerifyMaxCalls" yaml:"auditVerifyMaxCalls"`
	// AuditMaxSteps 代码审计会话最大「思考→行动」轮数（2026-09-14，镜像控制器）：
	// 仅对**审计相关会话**（任务级且启用代码审计）生效；普通渗透/漏洞验证会话仍用 MaxSteps。
	// 语义：0 = 不限制（仅受 TotalTimeoutSec 与 MaxTokensPerTask 约束）；>0 = 该值；<0 = 沿用 MaxSteps。
	AuditMaxSteps int `json:"auditMaxSteps" yaml:"auditMaxSteps"`
	// AuditPerFindingTurns 单个缺陷的代码审计分析轮数上限（2026-09-14，镜像控制器）：
	// 每轮 = 构造 POC + 判定（共 2 次 LLM 调用），源码级判定不计入轮数。
	// 语义：0 = 不限制（仅受硬上限约束）；>0 = 最多几轮（默认 2）；负数 = 默认 2。
	// 这是**用户在界面上直接填写的轮数**（2026-09-23 起 GUI 不再暴露 auditVerifyMaxCalls 的
	// "1+2N" 换算——"3=1轮/5=2轮"的映射用户无法理解）。
	// 生效轮数 = min(本值（0 视为硬上限）, caPocMaxRounds=5)。
	AuditPerFindingTurns int `json:"auditPerFindingTurns" yaml:"auditPerFindingTurns"`
	// ── LLM 调用重试（2026-09-16，镜像控制器 config.AiAgent.go，逐字一致）──
	//
	// 背景（用户实测）：服务商返回**业务错误**（HTTP 200 + 响应体/SSE 里的 error 对象，形如
	// "请求暂时未能完成，请稍后重试"）时此前不重试——传输层的 sendWithRetry 只覆盖网络错误与
	// 429/5xx，Chat 内的 maxChatAttempts 只覆盖"流建立后卡死"。业务错误直接冒到会话层，
	// 连续 10 次即熔断，用户既看不到重试也无法干预。
	//
	// 语义（yaml 缺键由控制器 service.AiConfig.go 的 getAiYamlInt 兜底为默认值）：
	//   0  = 不重试（只调用一次）；>0 = 最多再重试多少次（默认 10）；<0 = 引擎默认（10）
	LlmRetryCount int `json:"llmRetryCount" yaml:"llmRetryCount"`
	// LlmRetryIntervalSec 每次重试前的等待秒数：
	//   0 = 不等待（立即重试）；>0 = 该秒数（默认 6）；<0 = 引擎默认（6）
	// 重试期间用户可切换模型（下一次重试立即用新模型）或点「停止」终止重试。
	LlmRetryIntervalSec int `json:"llmRetryIntervalSec" yaml:"llmRetryIntervalSec"`
	// ── 任务级审计自动构建 POC（2026-09-13，镜像控制器）──
	// AuditAutoPoc：任务级审计粗筛后，对"高等级候选发现"自动做源码判定 + 构建 POC 真实验证，
	// 无需用户手动点「AI 验证」；PocVerified 的发现随结果自动进扫描结果（带可复现报文）。
	AuditAutoPoc bool `json:"auditAutoPoc" yaml:"auditAutoPoc"`
	// AuditAutoPocMax 每轮审计最多自动验证多少条（默认 20，收敛 1~200）：控制 LLM 开销与耗时。
	AuditAutoPocMax int `json:"auditAutoPocMax" yaml:"auditAutoPocMax"`
	// AuditPocBuildMax 「一键构建 POC」单次上限（2026-09-16，镜像控制器 config.AiAgent.go，逐字一致）。
	// 默认 300；**0 = 无限制**。上限由控制器侧强制截断（GUI 只做预告）。
	AuditPocBuildMax int `json:"auditPocBuildMax" yaml:"auditPocBuildMax"`
	// AuditAutoPocMinRank 自动验证的最低等级（默认 3=高危及以上；4=仅严重）。
	AuditAutoPocMinRank int `json:"auditAutoPocMinRank" yaml:"auditAutoPocMinRank"`
	// AuditRegexFallback 代码审计污点分析引擎回退开关（2026-09-14）：
	//   默认 false = 使用 tree-sitter AST + 过程间字段敏感数据流（codeaudit 引擎）计算命中
	//                置信度与污点路径（真实跨文件/多路径可达）；
	//   true        = 强制回退旧的"正则 + 行级近似"引擎（taintflow.go），用于排障/对比。
	// 无论该值如何：AST 运行时不可用、解析失败或分析异常时都会**自动回退**旧引擎，保证审计始终出结果。
	AuditRegexFallback bool `json:"auditRegexFallback" yaml:"auditRegexFallback"`
	// ── SCA 依赖成分分析（2026-09-14，镜像控制器 config.AiAgentRunConfig）──
	// AuditScaEnabled：代码审计时是否分析依赖清单（go.mod/package-lock.json/composer.lock/
	// requirements.txt/Gemfile.lock/pom.xml/NuGet），比对 OSV 漏洞库识别"引用的组件版本有已知漏洞"。
	// 只匹配**精确版本**，不做版本区间推断；联网失败/超时不产出发现（宁可不报不猜）。
	AuditScaEnabled bool `json:"auditScaEnabled" yaml:"auditScaEnabled"`
	// AuditScaApiBase：漏洞库地址（空=OSV 公共库 https://api.osv.dev；内网可填自建镜像）。
	AuditScaApiBase string `json:"auditScaApiBase" yaml:"auditScaApiBase"`
	// AuditScaTimeoutSec：SCA 整体时间预算（秒），默认 20；超时中止且不产出发现。
	AuditScaTimeoutSec int `json:"auditScaTimeoutSec" yaml:"auditScaTimeoutSec"`
	// AuditScaMaxComponents：最多分析多少个组件（默认 500），超出部分计入"跳过"。
	AuditScaMaxComponents int `json:"auditScaMaxComponents" yaml:"auditScaMaxComponents"`
	// AuditScaOfflineCache 离线 SCA 库开关（2026-10-24，镜像控制器 config.AiAgentRunConfig）：
	//   true  = SCA 查询先经控制器查其本地离线库（CtlConfig/sca），未命中组件再在线兜底——
	//           本机无法直连 OSV 的内网部署也能做依赖漏洞分析；
	//   false = 直连漏洞库（原行为）。
	AuditScaOfflineCache bool `json:"auditScaOfflineCache" yaml:"auditScaOfflineCache"`
	// Hardening 加固与运维开关（2026-12-19）：由控制器下发，见 AiHardeningConfig
	Hardening AiHardeningConfig `json:"hardening,omitempty" yaml:"hardening,omitempty"`
}

// AiTriggerConfig 自动触发条件（控制器侧判定用）
type AiTriggerConfig struct {
	AutoEnabled       bool   `json:"autoEnabled" yaml:"autoEnabled"`
	MinRank           string `json:"minRank" yaml:"minRank"`
	VulnNameWhitelist string `json:"vulnNameWhitelist" yaml:"vulnNameWhitelist"`
}

// RequestData 漏洞关联的单个 HTTP 请求/响应数据包组
// 与控制器 config.RequestData 字段一致（AiAgent 主要消费 RequestData/ResponseData 文本）。
type RequestData struct {
	RequestID    string `json:"RequestID"`
	Index        int    `json:"Index"`
	RequestData  string `json:"RequestData"`
	ResponseData string `json:"ResponseData"`
}

// VulnLangText 单个语言的展示文本块（多语言 POC 的"语言块"，2026-09-27 单文件多语言改造）
// ⚠️ 与 TestSecController/config/VulnListType.go、TestSecScanClient/confType/VulnListType.go 逐字镜像。
type VulnLangText struct {
	Name             string `json:"Name" yaml:"Name"`                         // 漏洞名称
	Description      string `json:"Description" yaml:"Description"`           // 漏洞详细描述
	Solution         string `json:"Solution" yaml:"Solution"`                 // 修复建议/解决方案
	AffectedProducts string `json:"AffectedProducts" yaml:"AffectedProducts"` // 受影响产品/版本列表
}

// IsEmpty 语言块是否全部为空
func (t VulnLangText) IsEmpty() bool {
	return t.Name == "" && t.Description == "" && t.Solution == "" && t.AffectedProducts == ""
}

// VulnerabilityDetail 漏洞明细（镜像控制器 config.VulnerabilityDetail，任务下发负载内嵌）
type VulnerabilityDetail struct {
	VulnIde           string        `json:"VulnIde"`
	TaskIde           string        `json:"TaskIde"`
	ScanNodeUUID      string        `json:"ScanNodeUUID,omitempty"`
	VulnHash          string        `json:"VulnHash"`
	DomainID          string        `json:"DomainID"`
	DomainName        string        `json:"DomainName"`
	VulnID            string        `json:"VulnID"`
	VulnName          string        `json:"VulnName"`
	Rank              string        `json:"Rank"`
	CurrentRank       string        `json:"CurrentRank"`
	PreVulnIde        string        `json:"PreVulnIde"`
	Confidence        int           `json:"Confidence"`
	URL               string        `json:"URL"`
	HttpMethod        string        `json:"HttpMethod"`
	CveID             string        `json:"CveID"`
	CvssScore         string        `json:"CvssScore"`
	AffectedProduct   string        `json:"AffectedProduct"`
	IssueDescription  string        `json:"IssueDescription"`
	FixRecommendation string        `json:"FixRecommendation"`
	Requests          []RequestData `json:"Requests"`

	// 多语言文本快照（2026-09-27 单文件多语言改造，与控制器/扫描节点镜像）：
	// 命中时随明细携带 POC 全语言文本，平面字段为基准语言文本；AI 侧解析后按需取用
	DefaultLanguage string                  `json:"DefaultLanguage,omitempty"` // 基准语言（空=cn）
	Languages       map[string]VulnLangText `json:"Languages,omitempty"`       // 全语言文本快照（键=语言码）
	HitPayload      string                  `json:"HitPayload,omitempty"`      // 命中的 payload 原文（语言无关）
	// ── POC 判定提示（2026-12-16，取命中步骤 RequestConfig.PayloadJudge* 的**渲染值**）──
	// PayloadJudgeKind 判定原理：rce/traversal/xss/ssrf/sqli/file-read/upload/dnslog/oob/deserialize/redirect/custom；
	// PayloadJudgeItem 判定关键片段渲染值（与命中请求 URL 同一渲染上下文，变量替换口径一致）；
	// PayloadJudgeHint 自定义判定原理名称渲染值（仅 Kind=custom 生效）。
	// 三者全空 = 模板未声明，GUI 按 HitPayload 自动兜底组装提示。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanClient/confType/ScanResult.go 逐字镜像。
	PayloadJudgeKind string `json:"PayloadJudgeKind,omitempty"`
	PayloadJudgeItem string `json:"PayloadJudgeItem,omitempty"`
	// Unsafe / ReuseConn 原始报文 + 复用连接（2026-12-26，与扫描节点 confType/VulnListType.go 的
	// RequestConfig 逐字镜像）：Unsafe=true 时 PostData 为完整请求原文按字节直发；
	// ReuseConn="reuse" 复用上一个原始报文步骤的连接，""=新开连接。
	Unsafe    bool   `json:"Unsafe,omitempty"`
	ReuseConn string `json:"ReuseConn,omitempty"`

	PayloadJudgeHint string `json:"PayloadJudgeHint,omitempty"`
	// DetectMethod 检测方式（2026-11-01）：real-poc=真实 POC 探测 / version-fingerprint=版本指纹检测。
	// AI 渗透分析据此调整验证策略（版本指纹发现优先做实弹验证）。与控制器/扫描节点逐字镜像。
	DetectMethod string `json:"DetectMethod,omitempty"`
	// IsRequestModified 请求报文被用户手工编辑过（2026-11-07，见 CLAUDE.md 3.1001）：
	// 用户在「漏洞详情 > 请求」修改第一个数据包报文（如过期 Cookie/Token 换新）后保存置 true；
	// 「验证漏洞」重建目标流量包读取 Requests[0]，自动使用修改后的报文。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanClient/confType/ScanResult.go、
	//    TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	IsRequestModified bool `json:"IsRequestModified,omitempty"`
	// FixVersion 推荐修复版本（2026-10-31 主机扫描误报根修配套，">=X"/">X"）。
	// AiAgent 不产出主机漏洞，仅协议镜像字段。与控制器/扫描节点逐字镜像。
	FixVersion string `json:"FixVersion,omitempty"`
	// ScaComponent SCA 依赖漏洞的组件身份（2026-11-08，镜像控制器 config.ScanResult.go）：
	// 「验证漏洞」控制器本地复检的定位键；与控制器/扫描节点逐字镜像。
	ScaComponent ScaComponent `json:"ScaComponent,omitempty"`
	// ScaCves SCA 依赖漏洞的逐 CVE 明细（2026-11-08，镜像控制器）：GUI 详情卡片渲染用。
	// 与控制器/扫描节点逐字镜像。
	ScaCves []ScaCveItem `json:"ScaCves,omitempty"`
	// TextsSource 文本来源标记（2026-09-27）：POC 模板命中填 "template"（展示时实时回库取最新）；
	// AI 发现等无模板来源为空（使用上报快照）。与控制器/扫描节点逐字镜像。
	TextsSource string `json:"TextsSource,omitempty"`

	// --- 耗时对比复验元数据（2026-10-22，与控制器/扫描节点逐字镜像）---
	TimeReconfirm           bool   `json:"TimeReconfirm,omitempty"`
	TimeReconfirmState      string `json:"TimeReconfirmState,omitempty"`
	TimeReconfirmHitAt      int64  `json:"TimeReconfirmHitAt,omitempty"`
	TimeReconfirmStep       int    `json:"TimeReconfirmStep,omitempty"`
	TimeReconfirmPayload    string `json:"TimeReconfirmPayload,omitempty"`
	TimeReconfirmPayloadVar string `json:"TimeReconfirmPayloadVar,omitempty"`
	TimeReconfirmDir        string `json:"TimeReconfirmDir,omitempty"`
	TimeReconfirmURL        string `json:"TimeReconfirmURL,omitempty"`
	TimeReconfirmMethod     string `json:"TimeReconfirmMethod,omitempty"`
	TimeReconfirmDomain     string `json:"TimeReconfirmDomain,omitempty"`
	TimeReconfirmTLS        string `json:"TimeReconfirmTLS,omitempty"`
	TimeReconfirmHeaders    string `json:"TimeReconfirmHeaders,omitempty"`
	TimeReconfirmBody       []byte `json:"TimeReconfirmBody,omitempty"`
}

// AiPentestTask 控制器下发的渗透任务负载（Command2="AiPentestTask" 的 Data）
type AiPentestTask struct {
	SessionId string `json:"SessionId"` //会话唯一标识
	TaskIde   string `json:"TaskIde"`   //漏洞所属任务 ID
	// ScanBatch 本次扫描批次号（**与控制器 config.AiPentestTask.ScanBatch 镜像**，2026-09-22）：
	// 与扫描节点拿到的是同一个值（控制器在任务配置里写入），任务日志按它归并成一条。
	ScanBatch    string              `json:"ScanBatch,omitempty"`
	VulnHash     string              `json:"VulnHash"`               //漏洞全局哈希
	Question     string              `json:"Question"`               //用户附加指令（空=默认指令）
	TargetScope  []string            `json:"TargetScope"`            //目标白名单（域名/IP），工具执行层强制校验
	ConfirmMode  bool                `json:"ConfirmMode"`            //危险动作是否需人工确认
	VulnDetail   VulnerabilityDetail `json:"VulnDetail"`             //漏洞完整明细（含数据包）
	AiConfigJson string              `json:"AiConfigJson,omitempty"` //整份 AI 配置 JSON（随任务同步，防时序问题）

	// 任务网络遵循（2026-08-29）：AI 访问目标必须走任务里配置的代理/Cookie/协议头
	TaskProxy   string `json:"TaskProxy,omitempty"   yaml:"TaskProxy,omitempty"`   //任务「安全测试代理」SecTestProxyAddress（http/socks5://host:port）
	TaskCookies string `json:"TaskCookies,omitempty" yaml:"TaskCookies,omitempty"` //任务全局 Cookie（GlobalCookies 原样透传）
	TaskHeaders string `json:"TaskHeaders,omitempty" yaml:"TaskHeaders,omitempty"` //任务自定义协议头（DefaultCustomProtocolHeader 原样透传，多行 "Name: value"）
	// 任务级 Hosts（2026-09-06）：与扫描节点一致，任务随行 HostsContent，任务启动时应用系统 Hosts
	HostsContent string `json:"HostsContent,omitempty" yaml:"HostsContent,omitempty"` //任务「自定义Hosts配置」（NewWebScanTaskConfig.HostsContent 原样透传）
	// 任务级页面编码（2026-10-11，**与控制器 config.AiPentestTask.PageEncoding 逐字镜像**）：
	// 来自「新建 Web 任务 > 高级设置 > 页面编码」。AI 对目标站点收发的数据在**边界**按该编码
	// 转换（内部一律 UTF-8），Auto = 探测一次后任务内固定，兜底 UTF-8。
	// 为什么 AI 也要遵守：POC/验证请求里的中文 payload、以及过滤规则/关键字里的中文，
	// 在 GBK 站点上不转换就是乱码 ⇒ 提交与匹配双双失效。
	PageEncoding string `json:"PageEncoding,omitempty" yaml:"PageEncoding,omitempty"`

	// 二期增强（2026-08-28）
	PromptContent    string   `json:"PromptContent,omitempty"`    //用户选定的提示词组正文（注入到 SystemMessage；空=使用默认）
	SkillToolNames   []string `json:"SkillToolNames,omitempty"`   //技能工具白名单（空=全量工具可用）
	AuditPackageDirs []string `json:"AuditPackageDirs,omitempty"` //本任务关联的代码审计包本地路径（AiAgent 启动时已从控制器拉取）
	// Unattended 无人值守任务（2026-09-01）：定时/自动触发下发的任务为 true，
	// confirm 级工具不弹窗等待，按 Agent.UnattendedPolicy（deny/allow/skip）处理
	Unattended bool `json:"Unattended,omitempty"`

	// 三期增强（2026-08-29）：代码审计包随任务下发，AiAgent 落盘+解压后填入 AuditPackageDirs
	// 控制器在 startAiTask 时读取已就绪（status=done）的所有包，按 Hash 判重后 base64 编码填入
	AuditPackages []AiAuditPackageFile `json:"AuditPackages,omitempty"`
	// 四期增强（2026-08-29）：任务级并发上限（来自 AiSettings.Threads，缺省 2）
	AiThreads int `json:"AiThreads,omitempty"`

	// 五期增强（2026-08-29）：代码审计粗筛规则集（startAiTask 快照组装；AiAgent 解压审计包后先粗筛再 AI 验证）
	AuditEnabled bool            `json:"AuditEnabled,omitempty"`
	AuditRuleSet *AiAuditRuleSet `json:"AuditRuleSet,omitempty"`
	AuditOnly    bool            `json:"AuditOnly,omitempty"` // 仅审计模式（第二期）：粗筛完成即回传结果，跳过 ReAct 循环

	// ScaEnabled 任务级「SCA 组件漏洞扫描」快照（2026-10-25，**与控制器 config.AiPentestTask.ScaEnabled 逐字镜像**；
	// 来自任务 AiSettings.ScaEnabled 三态指针）：
	//   nil = 任务未显式设置（老任务）→ 跟随全局 ai.agent.auditScaEnabled 总闸；
	//   true = 本任务跑 SCA（仍受全局总闸）；false = 本任务不跑 SCA。
	// AuditEnabled=false 且本字段 true（仅勾 SCA 不勾粗筛）→ runAuditScan 走「仅 SCA 扫描」分支，
	// 只解析依赖清单查漏洞库，不跑源码规则匹配。
	ScaEnabled *bool `json:"ScaEnabled,omitempty"`

	// AdhocMode 自由会话模式（2026-09-12 新增）：用户在历史任务右键「新建会话」创建，
	// 不依赖扫描任务/漏洞明细。空=常规任务（漏洞验证/自动渗透/审计），按原系统提示词。
	AdhocMode string `json:"AdhocMode,omitempty"`

	// ── 任务级入口发现 + 浏览器策略（2026-09-12，镜像控制器 config.AiPentestTask）──
	// TaskLevel 任务级会话：true=任务级 AI 渗透/审计（默认有头浏览器 + 先用 crawl_site 枚举接口）；
	// false=漏洞验证（走内置 HTTP 请求函数）。两类会话相互独立、互不冲突。
	TaskLevel bool `json:"TaskLevel,omitempty"`
	// PreferBrowserControl 任务级「优先使用浏览器操控请求」（来自任务 AiSettings.PreferBrowserControl）：
	// 仅 TaskLevel=true 时生效，true=AiAgent 拉起有头浏览器并要求 AI 优先用 browser_* 工具操控请求。
	PreferBrowserControl bool `json:"PreferBrowserControl,omitempty"`
	// OobUnavailable 反连（OOB）能力不可用原因（2026-09-17）：非空=控制器当前申请不到 AI 反连域名
	// （反连平台未连/未注册/网络不通）。AiAgent 会在系统提示词里显式声明"OOB 不可用"，
	// 避免 AI 反复调用 oob_* 工具、更避免把"查不到回连"误判成"漏洞不存在"。
	OobUnavailable string `json:"OobUnavailable,omitempty"`
	// SeedUrls 任务级入口种子 URL：AI 用 crawl_site 作为爬取起点。
	SeedUrls []string `json:"SeedUrls,omitempty"`
}

// 自由会话模式取值（2026-09-12）
const (
	AdhocModeChat    = "chat"    // 自由聊天：与 AI 对话/问答，无需目标
	AdhocModePentest = "pentest" // URL 渗透测试：用户直接给出目标 URL，AI 做授权渗透
	AdhocModeConfig  = "config"  // 配置自检：验证 AI 设置（模型连通/工具/浏览器）是否可用
)

// AiAuditPackageFile 任务随行的代码审计包（zip/rar/7z 任一），AiAgent 落盘后由 archive/zip 等解压
type AiAuditPackageFile struct {
	Hash      string `json:"hash"`      //SHA-256（与 controller 端 code_audit_package.FileHash 一致，用于幂等存储）
	Name      string `json:"name"`      //原始文件名（保留扩展名以识别格式）
	Size      int64  `json:"size"`      //原始字节数
	Base64    string `json:"base64"`    //原始字节的 base64 编码（标准库 + padding）
	Extracted bool   `json:"extracted"` //true=本包已由控制器在 CtlConfig/audit/<TaskIde>/<Hash>/ 提前解压，AiAgent 直接用 AuditPackageDirs；false=AiAgent 自己解压
}

// AiProgressEvent AiAgent→控制器→GUI 过程事件（Command2="AiAgentProgress" 的 Data）
type AiProgressEvent struct {
	SessionId string `json:"SessionId"`
	TaskIde   string `json:"TaskIde"`
	VulnHash  string `json:"VulnHash"`
	Seq       int    `json:"Seq"`               //会话内自增序号
	Type      string `json:"Type"`              //thought/action/observation/screenshot/confirm_request/error/info
	Content   string `json:"Content,omitempty"` //文本内容
	Tool      string `json:"Tool,omitempty"`    //工具名
	// Kind 动作来源/种类（2026-09-16）。空 = AI 在 ReAct 循环里正常调用工具；
	// AiEventKindAuditPoc = 代码审计自动构建 POC 阶段的外发动作（不是模型选的工具）。
	// 用途：GUI 据此把这类动作与普通工具调用**在视觉上区分开**（渲染成「构建 POC」而非「调用工具」），
	// 同时 Tool 仍填**真实动词**（http_request——它确实用任务网络配置发了一次真实 HTTP 请求），
	// 使图标/命名与 ReAct 侧一致。
	Kind string `json:"Kind,omitempty"`
	// Ref 关联身份（2026-09-17）：本事件**针对哪个对象**发生，取值如审计发现 Id（f-0001）。
	// 用途：GUI 工作流思维导图按 Ref 归组——把某条发现的工具调用/POC 结果挂到该漏洞分支下，
	// 取代此前"按事件在流里的位置区间"推断归属的做法（多条发现交错时必然错配）。
	// 空 = 会话级/阶段级事件，与具体发现无关。
	// 镜像约束：controller config.AiAgent.go 的 AiProgressEvent 必须与本结构逐字一致。
	Ref string `json:"Ref,omitempty"`

	Args             string `json:"Args,omitempty"`             //工具参数 JSON
	Url              string `json:"Url,omitempty"`              //涉及目标 URL
	ScreenshotBase64 string `json:"ScreenshotBase64,omitempty"` //截图 Base64 JPEG
	PendingActionId  string `json:"PendingActionId,omitempty"`  //待确认动作 ID
	// RiskScore / RiskReasons（2026-12-20）：confirm_request 事件的确定性风险分与命中理由（见 risk_score.go），
	// 供 GUI 确认弹窗结构化展示。评分未开启或为 0 时不带。镜像约束：两端逐字一致。
	RiskScore   int      `json:"RiskScore,omitempty"`
	RiskReasons []string `json:"RiskReasons,omitempty"`
	// Options 方案候选（2026-12-27）：confirm_request 事件带它时表示"请用户在方案中选择"（propose_plan 工具）
	Options []AiPlanOption `json:"Options,omitempty"`
	// Traffic 流量流水批次（2027-01-02）：仅 Type=AiEventTraffic 时带，最多 trafficEmitBatch 条。镜像约束：两端逐字一致。
	Traffic    []AiTrafficEntry `json:"Traffic,omitempty"`
	CreateTime string           `json:"CreateTime,omitempty"` //事件时间
}

// AiTrafficEntry 一条请求流量记录（2027-01-02，traffic_guard.go 的 trafficEntry 出线形态；键名小写——它是嵌套的数据行，
// 与 GUI aiTrafficBus.ts 的 TrafficRow 字段逐字对应）。镜像约束：controller config.AiAgent.go 必须与本结构逐字一致。
type AiTrafficEntry struct {
	Seq     int    `json:"seq"`            //会话内自增序号（同一请求的"待审批 → 已批准/已拒绝"回填同一条：Seq 不变）
	Time    string `json:"time"`           //HH:MM:SS
	Source  string `json:"source"`         //tool | browser
	Tool    string `json:"tool,omitempty"` //发起请求的工具（source=tool）
	Method  string `json:"method,omitempty"`
	URL     string `json:"url"`
	Status  string `json:"status,omitempty"` //HTTP 状态码 / 阻断说明
	Bytes   int    `json:"bytes,omitempty"`
	Verdict string `json:"verdict"`           //passed / allowed / approved / rejected / blocked / denied / asked / failed / pending
	Rule    string `json:"rule,omitempty"`    //命中的规则
	Comment string `json:"comment,omitempty"` //备注（LLM 审查器意见等）
}

// AiLlmUsageRow LLM 用量台账一行（2026-12-20；两端镜像，json 标签一致）。
// 一次 LLM 调用一行：会话 / 模型 / 阶段 / 计费 token / 是否估算 / 耗时 / 成败。
// Tokens 是**计费口径**：服务商如实上报则是它的数字，未上报或明显少报则是按请求体的估算（Estimated=true）。
// 不拆输入 / 输出：协议层目前只向外给出总量（拆分需改调用器签名，留作后续）。
type AiLlmUsageRow struct {
	SessionId string `json:"SessionId"`
	TaskIde   string `json:"TaskIde"`
	Model     string `json:"Model"`
	Phase     string `json:"Phase"`     // 所处阶段（空=主循环）
	Tokens    int    `json:"Tokens"`    // 计费 token
	Estimated bool   `json:"Estimated"` // 按估算计费（服务商未如实上报）
	LatencyMs int64  `json:"LatencyMs"` // 本次调用耗时（含重试）
	Success   bool   `json:"Success"`
	ErrorText string `json:"ErrorText,omitempty"` // 失败原因（截断）
	At        string `json:"At"`                  // 调用结束时间 2006-01-02 15:04:05
}

// AiTaskConfirm 用户危险动作裁决（GUI→控制器→AiAgent）
type AiTaskConfirm struct {
	SessionId       string `json:"SessionId"`
	PendingActionId string `json:"PendingActionId"`
	Approved        bool   `json:"Approved"`
	// IsPlan / Choice 方案选择（2026-12-27）：IsPlan=true 时按方案选择处理，Choice = 选中方案的下标
	// （Approved=false 表示全部否决，Choice 无意义）。普通危险动作确认不带这两个字段。
	IsPlan bool `json:"IsPlan,omitempty"`
	Choice int  `json:"Choice,omitempty"`
}

// AiPlanOption 方案选择里的一个候选方案（2026-12-27「变更前确认」）。与控制器 / AiAgent 逐字镜像。
type AiPlanOption struct {
	Title       string `json:"Title"`                 // 方案名（一句话）
	Detail      string `json:"Detail,omitempty"`      // 做法、影响范围
	Risk        string `json:"Risk,omitempty"`        // 风险与可回滚性
	Recommended bool   `json:"Recommended,omitempty"` // 推荐方案（GUI 默认选中；模型应把它排在第一位）
}

// AiStopTask 终止任务指令（GUI→控制器→AiAgent）
type AiStopTask struct {
	SessionId string `json:"SessionId"`
	Reason    string `json:"Reason"`
}

// AiHeartbeatReport 心跳上报（2026-08-29 阶段4，Command2="AiAgentHeartbeat"）
// 与 TestSecController/config/AiAgent.go 同名字段镜像；json 标签逐字一致。
type AiHeartbeatReport struct {
	NodeUUID     string  `json:"NodeUUID"`
	NodeName     string  `json:"NodeName"`
	CpuPercent   float64 `json:"CpuPercent"`
	MemPercent   float64 `json:"MemPercent"`
	MemUsedMB    int64   `json:"MemUsedMB"`
	MemTotalMB   int64   `json:"MemTotalMB"`
	RunningTasks int     `json:"RunningTasks"`
	TotalTasks   int     `json:"TotalTasks"`
	Goroutines   int     `json:"Goroutines"`
	SentAt       int64   `json:"SentAt"`
	AgentVersion string  `json:"AgentVersion"`
}

// AiHttpExchange AI 会话期间 http_request 工具发起的请求快照（报告重放联动，2026-08-29）
// GUI 在报告视图把它转成原始报文一键发送到重放模块；仅记录请求侧（响应在事件流里）
type AiHttpExchange struct {
	Method      string `json:"Method"`               //HTTP 方法
	URL         string `json:"URL"`                  //完整 URL（含最终重定向地址）
	Host        string `json:"Host"`                 //目标主机（含端口）
	HeadersText string `json:"HeadersText"`          //实际发送的请求头（每行 "Name: value"，含任务头底座与默认补齐头）
	Body        string `json:"Body,omitempty"`       //请求体原文（空=无 body）
	StatusCode  int    `json:"StatusCode,omitempty"` //最终响应状态码（0=未获得响应）
	TimeMs      int64  `json:"TimeMs,omitempty"`     //请求耗时毫秒（2026-09-11，时间型漏洞判定依据；控制器镜像字段）
}

// AiTaskResult AiAgent→控制器 最终结果（Command2="AiAgentResult" 的 Data）
type AiTaskResult struct {
	SessionId      string           `json:"SessionId"`
	TaskIde        string           `json:"TaskIde"`
	VulnHash       string           `json:"VulnHash"`
	AgentUUID      string           `json:"AgentUUID"`
	SessionTitle   string           `json:"SessionTitle,omitempty"`  //AI 总结的会话名（2026-09-11 finish 工具 session_title；空=控制器按回退规则生成）
	Status         string           `json:"Status"`                  //done/failed/stopped/refused
	Conclusion     string           `json:"Conclusion"`              //一句话结论
	RiskConfirmed  bool             `json:"RiskConfirmed"`           //是否确认漏洞真实可利用
	Evidence       string           `json:"Evidence,omitempty"`      //关键证据
	ReportMarkdown string           `json:"ReportMarkdown"`          //完整报告（Markdown）
	StepsJson      string           `json:"StepsJson,omitempty"`     //步骤轨迹 JSON（{"steps":[...],"httpExchanges":[...]} 包装对象）
	HttpExchanges  []AiHttpExchange `json:"HttpExchanges,omitempty"` //HTTP 交互快照（报告重放联动，2026-08-29）
	AuditFindings  []AiAuditFinding `json:"AuditFindings,omitempty"` // 代码审计粗筛发现（含 AI 验证结论）
	TokenUsage     int              `json:"TokenUsage"`              //token 消耗
	ErrorMsg       string           `json:"ErrorMsg,omitempty"`      //失败原因
	FinishTime     string           `json:"FinishTime,omitempty"`    //结束时间

	// 结构化结论（2026-12-19，finish 工具的可选字段；全部 omitempty，旧会话不带）。
	// verdict 四档：confirmed=已证实 / presumed=推定成立 / rejected=已证伪 / unreachable=受阻未能验证 /
	// inconclusive=无法判断；poe 证据强度：live=目标实测 / lab=实验环境 / static=仅静态分析 / none=无。
	Verdict         string `json:"Verdict,omitempty"`
	Poe             string `json:"Poe,omitempty"`
	MeasuredImpact  string `json:"MeasuredImpact,omitempty"`  //带分母的实测影响（如"100 个对象里 37 个可越权读"）
	Counterevidence string `json:"Counterevidence,omitempty"` //反证与不确定性
	NegativeControl string `json:"NegativeControl,omitempty"` //否定对照（基线请求的结果）
}

// AiPromptMatchRule 提示词组匹配规则（控制器侧消费，AiAgent 镜像保留结构）
type AiPromptMatchRule struct {
	Type  string `json:"type" yaml:"type"`
	Value string `json:"value" yaml:"value"`
}

// AiPromptGroup 提示词组（控制器匹配拼装后经 PromptContent 下发，AiAgent 不直接消费本结构）
// 【协议镜像】与 TestSecController/config/AiAgent.go 的同名结构体字段/标签必须一致。
// 2026-09-28 多语言：组名/描述/规则/正文唯一事实源在 Languages[语言码]（cn/en/...），
// 平面字段为控制器归一化后的基准语言文本；AiAgent 仅保留结构不消费。
type AiPromptGroup struct {
	Name            string                      `json:"name" yaml:"name"`
	Description     string                      `json:"description" yaml:"description"`
	Enabled         bool                        `json:"enabled" yaml:"enabled"`
	Sort            int                         `json:"sort" yaml:"sort"`
	MatchRules      []AiPromptMatchRule         `json:"matchRules" yaml:"matchRules"`
	Content         string                      `json:"content" yaml:"content"`
	DefaultLanguage string                      `json:"defaultLanguage,omitempty" yaml:"defaultLanguage,omitempty"`
	Languages       map[string]AiPromptLangText `json:"languages,omitempty" yaml:"languages,omitempty"`
}

// AiPromptLangText 提示词组多语言文本块（与控制器 config.AiPromptLangText 镜像；
// 字段级回退/规则并集由控制器完成，AiAgent 不做计算）
type AiPromptLangText struct {
	Name        string              `json:"name,omitempty" yaml:"name,omitempty"`
	Description string              `json:"description,omitempty" yaml:"description,omitempty"`
	MatchRules  []AiPromptMatchRule `json:"matchRules,omitempty" yaml:"matchRules,omitempty"`
	Content     string              `json:"content,omitempty" yaml:"content,omitempty"`
}

// AiSkill 技能（2026-09-01 升级双属性=提示词正文+工具绑定；2026-09-28 镜像控制器多语言字段；
// 控制器拼装正文经 PromptContent、工具并集经 SkillToolNames 下发，AiAgent 不直接消费本结构）
// 【协议镜像】与 TestSecController/config/AiAgent.go 的同名结构体字段/标签必须一致。
type AiSkill struct {
	Name        string   `json:"name" yaml:"name"`                       //运行时解析字段=DefaultLanguage 语言的技能名（控制器归一化后下发）
	Description string   `json:"description" yaml:"description"`         //运行时解析字段=DefaultLanguage 语言的描述
	Enabled     bool     `json:"enabled" yaml:"enabled"`                 //是否启用
	Tools       []string `json:"tools,omitempty" yaml:"tools,omitempty"` //绑定的工具名列表（空=纯提示词技能）
	Content     string   `json:"content" yaml:"content"`                 //运行时解析字段=DefaultLanguage 语言的提示词正文
	//多语言文本块（2026-09-28，镜像控制器）：唯一事实源在 Languages[语言码]（cn/en/...），
	//AiAgent 仅保留结构不消费（技能文本由控制器按当前语言拼进 PromptContent）
	DefaultLanguage string                     `json:"defaultLanguage,omitempty" yaml:"defaultLanguage,omitempty"`
	Languages       map[string]AiSkillLangText `json:"languages,omitempty" yaml:"languages,omitempty"`
}

// AiSkillLangText 技能多语言文本块（与控制器 config.AiSkillLangText 镜像；字段级回退
// 由控制器 LangText 完成，AiAgent 不做回退计算）
type AiSkillLangText struct {
	Name        string `json:"name,omitempty" yaml:"name,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Content     string `json:"content,omitempty" yaml:"content,omitempty"`
}

// ============================================================================
// 注册后同步（2026-09-01）：提示词组哈希比对 + 内置工具目录上报
// 与 TestSecController/config/AiAgent.go 的同名结构体互为协议镜像，字段/标签必须一致
// ============================================================================

// PromptSyncCheck AiAgent→控制器 提示词组哈希比对载荷（AiCmdPromptSyncCheck）
// PromptGroupsHash = sha256(json.Marshal(本地提示词组)) 十六进制；控制器比对自身 yaml 后
// 不一致则回发 SetAiConfig 全量同步（多机部署协同作战时由控制器统一收敛提示词）。
type PromptSyncCheck struct {
	PromptGroupsHash string `json:"PromptGroupsHash"` //本地提示词组聚合哈希（空=本地无提示词组，同样触发同步）
}

// AiToolInfo AiAgent 工具目录条目（AiCmdAgentInfo 载荷元素）
// Perm 与 aiAgent 包 PermLevel 一致：0=完全访问(自动执行) 1=高危提示 2=完全用户确认
//
// 2026-09-19 扩展外部工具字段（External/ToolDir/SignStatus/Runtime/Usage）：
// 内置工具这些字段保持零值（omitempty 不序列化），因此与老版本控制器互通不受影响；
// GUI「内置工具」页右侧的「外部工具调用」区块据此区分并展示签名状态。
type AiToolInfo struct {
	Name        string `json:"name"`                 //工具名（与任务 SkillToolNames 白名单一致）
	Description string `json:"description"`          //工具用途一句话描述（基准语言=本端源码内嵌文本）
	Perm        int    `json:"perm"`                 //权限等级 0/1/2
	External    bool   `json:"external,omitempty"`   //true=外部工具（用户投放），false=内置工具
	ToolDir     string `json:"toolDir,omitempty"`    //外部工具目录名（内置工具为空）
	SignStatus  string `json:"signStatus,omitempty"` //外部工具签名状态 verified/verify_failed/unsigned
	Runtime     string `json:"runtime,omitempty"`    //外部工具运行时 exec/wasm
	Usage       string `json:"usage,omitempty"`      //外部工具使用方法
	// ExampleArgs 示例入参（语言无关，2026-09-29）：最典型的一次调用 JSON（字符串原样展示）。
	// 事实源 = 控制器 CtlConfig/aiTools/aiTools.json（SetAiToolCatalog 下发后缓存在内存表），
	// ToolCatalog 上报时合并；未拿到下发的条目该字段为空，GUI 显示"未提供"而不是 '{}'。
	ExampleArgs string `json:"exampleArgs,omitempty"`
	// Languages 各语言描述块（2026-09-29，键=语言码 cn/en/...）：英文界面 GUI 取
	// Languages["en"].Description，缺块回退平面 Description；LLM 侧工具描述不受影响。
	Languages map[string]AiToolLangText `json:"languages,omitempty"`
}

// AiToolLangText 内置工具多语言文本块（AiToolInfo.Languages 的值，2026-09-29）
// 镜像约束：与控制器 config.AiToolLangText 字段/标签逐字一致。
type AiToolLangText struct {
	Description string `json:"description,omitempty"` //该语言的工具描述
}

// AiToolCatalogSync 控制器→AiAgent 内置工具多语言目录同步载荷（AiCmdSetToolCatalog，2026-09-29）
// 镜像约束：与控制器 config.AiToolCatalogSync 字段/标签逐字一致。
type AiToolCatalogSync struct {
	CatalogHash string       `json:"catalogHash"` //工具目录内容哈希（sha256）
	Tools       []AiToolInfo `json:"tools"`       //内置工具多语言目录（External=false 条目）
}

// AiAgentInfo AiAgent→控制器 内置工具目录上报载荷（AiCmdAgentInfo）
type AiAgentInfo struct {
	NodeUUID string       `json:"NodeUUID"` //上报节点 UUID
	Tools    []AiToolInfo `json:"Tools"`    //工具注册表全量（含外部工具，External=true 标记）
}

// ============================================================================
// 外部工具调用协议（2026-09-19 新增，与控制器 config/AiAgent.go 互为镜像）
// ============================================================================
// 外部工具 = 用户自行投放的扩展技能（一个工具一个目录）。只有**控制器签名验证通过**的工具
// 才会被注册进工具注册表，未签名/被篡改的目录一律不加载、AI 也无法调用。
// 签名对象是「整包摘要」（目录内所有文件除 sig.json 外，按相对路径升序参与 SHA-256），
// 因此多 DLL 工具里任何一个文件被替换都会导致验签失败。
//
// 指令流：
//   AiExternalToolInstall    控制器→本节点 安装/覆盖一个已签名工具包（zip + manifest + sig + 控制器公钥）
//   AiExternalToolDelete     控制器→本节点 删除工具目录
//   AiExternalToolSetKey     控制器→本节点 同步控制器签名公钥（注册时 + 换钥时）
//   AiExternalToolSignGrant  控制器→本节点 用户口令授权后对指定包摘要补签名（带绑定授权令牌）
//   AiExternalToolQuery      控制器→本节点 要求重扫并上报清单
//   AiExternalToolInventory  本节点→控制器 上报清单与签名状态（GUI 未签名告警依赖）
//   AiExternalToolInstallAck 本节点→控制器 安装回执
// ============================================================================

const (
	AiCmdExtToolInstall    = "AiExternalToolInstall"    //控制器→AiAgent 下发（或覆盖）一个已签名外部工具包
	AiCmdExtToolDelete     = "AiExternalToolDelete"     //控制器→AiAgent 删除一个外部工具目录
	AiCmdExtToolSetKey     = "AiExternalToolSetKey"     //控制器→AiAgent 下发当前外部工具签名公钥
	AiCmdExtToolSignGrant  = "AiExternalToolSignGrant"  //控制器→AiAgent 授权对指定包摘要补签名（口令闸门之后）
	AiCmdExtToolQuery      = "AiExternalToolQuery"      //控制器→AiAgent 要求重扫并上报外部工具清单
	AiCmdExtToolInventory  = "AiExternalToolInventory"  //AiAgent→控制器 上报外部工具清单与签名状态
	AiCmdExtToolInstallAck = "AiExternalToolInstallAck" //AiAgent→控制器 安装结果回执（供 GUI 展示下发结果）
)

// 外部工具签名状态（与控制器 config.ExtToolSignXxx 取值一致）
const (
	ExtToolSignVerified = "verified"      //签名验证通过（可注册给 AI 调用）
	ExtToolSignFailed   = "verify_failed" //签名验证不通过（被篡改/非本机控制器密钥签发，禁止加载）
	ExtToolSignUnsigned = "unsigned"      //无签名（私自拷贝，禁止加载，需用户在 GUI 授权后自动签名）
)

// 外部工具签名来源
const (
	ExtToolSourceController = "controller"
	ExtToolSourceManual     = "manual"
)

// 外部工具运行时类型
const (
	ExtToolRuntimeExec = "exec" //原生可执行文件（多 DLL 工具用此类型：入口 exe + 同目录 DLL）
	ExtToolRuntimeWasm = "wasm" //WASI 命令模块（wazero 纯 Go 执行，无 CGo）
)

// ExtToolManifest 外部工具清单（tool.json）
// 与控制器 config.ExtToolManifest 互为协议镜像，字段名/json 标签必须完全一致。
type ExtToolManifest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Usage       string         `json:"usage,omitempty"`
	Entry       string         `json:"entry"`
	Runtime     string         `json:"runtime"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	Perm        int            `json:"perm"`
	TimeoutSec  int            `json:"timeoutSec,omitempty"`
	Version     string         `json:"version,omitempty"`
	Author      string         `json:"author,omitempty"`
	Args        []string       `json:"args,omitempty"`
	AddTime     string         `json:"addTime,omitempty"`
}

// ExtToolSigInfo 外部工具签名信息（sig.json）
// 与控制器 config.ExtToolSigInfo 互为协议镜像。UserSignature 是对**包摘要原始字节**的签名。
type ExtToolSigInfo struct {
	ToolName      string `json:"toolName"`
	PackageHash   string `json:"packageHash"`
	UserPubkey    string `json:"userPubkey"`
	UserSignature string `json:"userSignature"`
	SignStatus    string `json:"signStatus"`
	SignSource    string `json:"signSource"`
	FileCount     int    `json:"fileCount"`
	SignTime      string `json:"signTime,omitempty"`
	SignNote      string `json:"signNote,omitempty"`
	SignPassState string `json:"signPassState,omitempty"`
}

// AiExtToolItem 单个外部工具的清单条目（本节点→控制器 上报元素）
type AiExtToolItem struct {
	ToolDir     string `json:"toolDir"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       string `json:"usage,omitempty"`
	Entry       string `json:"entry"`
	Runtime     string `json:"runtime"`
	Version     string `json:"version,omitempty"`
	Perm        int    `json:"perm"`
	TimeoutSec  int    `json:"timeoutSec"`
	PackageHash string `json:"packageHash"`
	FileCount   int    `json:"fileCount"`
	SignStatus  string `json:"signStatus"`
	SignSource  string `json:"signSource,omitempty"`
	SignNote    string `json:"signNote,omitempty"`
	Error       string `json:"error,omitempty"`
}

// AiExtToolInventory 本节点→控制器 外部工具清单上报载荷（AiCmdExtToolInventory）
// KeyPub = 本节点持有的控制器签名公钥（为空说明从未收到控制器下发，此时所有工具都会判为未签名）
type AiExtToolInventory struct {
	NodeUUID string          `json:"NodeUUID"`
	KeyPub   string          `json:"KeyPub"`
	RootDir  string          `json:"RootDir"`
	Tools    []AiExtToolItem `json:"Tools"`
}

// AiExtToolInstallReq 控制器→本节点 外部工具安装载荷（AiCmdExtToolInstall）
// ZipBase64 顶层直接是工具内文件，**不含 sig.json**（签名单独携带，避免先落旧签名的中间态）
type AiExtToolInstallReq struct {
	ToolDir   string           `json:"toolDir"`
	Manifest  *ExtToolManifest `json:"manifest"`
	Sig       *ExtToolSigInfo  `json:"sig"`
	Pubkey    string           `json:"pubkey"`
	ZipBase64 string           `json:"zipBase64"`
}

// AiExtToolDeleteReq 控制器→本节点 删除载荷（AiCmdExtToolDelete）
type AiExtToolDeleteReq struct {
	ToolDir string `json:"toolDir"`
}

// AiExtToolKeySync 控制器→本节点 签名公钥同步载荷（AiCmdExtToolSetKey）
type AiExtToolKeySync struct {
	Pubkey string `json:"pubkey"`
}

// AiExtToolSignGrant 控制器→本节点 补签名授权载荷（AiCmdExtToolSignGrant）
// 接收端必须三步全过才落盘 sig.json：
//  1. 校验 Auth（控制器确实为"这个工具 + 这个摘要"授权，且未过期）；
//  2. 本地重算包摘要并与 PackageHash 比对（防授权后文件被替换）；
//  3. 校验 Signature 对摘要有效。
type AiExtToolSignGrant struct {
	ToolDir     string `json:"toolDir"`
	PackageHash string `json:"packageHash"`
	Signature   string `json:"signature"`
	Auth        string `json:"auth"`
	Expire      int64  `json:"expire"`
	SignNote    string `json:"signNote,omitempty"`
}

// AiExtToolInstallAck 本节点→控制器 安装回执（AiCmdExtToolInstallAck）
type AiExtToolInstallAck struct {
	NodeUUID   string `json:"NodeUUID"`
	ToolDir    string `json:"toolDir"`
	Success    bool   `json:"success"`
	SignStatus string `json:"signStatus,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ============================================================================
// 代码审计粗筛（2026-08-29）：规则集随任务快照下发，AiAgent 先粗筛后 AI 验证
// ============================================================================

// AiAuditFinding 状态常量（AiAuditFinding.Status 取值，三端镜像）
const (
	AiAuditFindingPending       = "pending"        // 粗筛命中，待 AI 验证
	AiAuditFindingConfirmed     = "confirmed"      // AI 确认真实
	AiAuditFindingFalsePositive = "false_positive" // 误报（抑制规则命中或 AI 判误报）
	AiAuditFindingUncertain     = "uncertain"      // 存疑
)

// AiAuditRuleSet 任务随行的代码审计规则集快照（startAiTask 组装；运行中改规则不影响已跑任务）
type AiAuditRuleSet struct {
	Rules    []AiAuditRule     `json:"Rules"`              // 扁平列表（含类别节点，按 ParentIde 组树）
	Suppress []AiAuditSuppress `json:"Suppress,omitempty"` // 全部启用的抑制（误报）规则
}

// CaRulesSync 控制器→AiAgent 代码审计规则集全量同步（AiCmdCaRules="SetCaRules"）
// 控制器在 AiAgent 注册时与规则增/删/改后下发；RulesHash 为规则集规范化 JSON 的 SHA-256，
// AiAgent 比对本地缓存哈希：一致=规则没变直接读缓存，不一致=全量落盘新缓存。
type CaRulesSync struct {
	RulesHash string          `json:"RulesHash"`         // 规则集聚合哈希（空=控制器组装失败，忽略本次同步）
	RuleSet   *AiAuditRuleSet `json:"RuleSet,omitempty"` // 规则集快照（与任务 AuditRuleSet 同构）
}

// AiAuditRule 审计规则快照（叶子规则执行匹配；类别节点仅归组展示，不携带 Pattern）
type AiAuditRule struct {
	RuleIde        string   `json:"RuleIde"`
	ParentIde      string   `json:"ParentIde,omitempty"`
	Name           string   `json:"Name"`
	Language       string   `json:"Language,omitempty"`  // go/java/php/python/js-ts/c/cpp/csharp/other（other/空=通用，作用于所有文本文件）
	RiskLevel      int      `json:"RiskLevel,omitempty"` // 4严重 3高 2中 1低
	CweId          string   `json:"CweId,omitempty"`
	IsCategory     bool     `json:"IsCategory,omitempty"`
	RuleType       string   `json:"RuleType,omitempty"`       // pattern（缺省）/ combine=关联规则
	RelatedRules   []string `json:"RelatedRules,omitempty"`   // combine：全部命中同一文件才算命中，Position 取首条关联命中
	MatchMode      string   `json:"MatchMode,omitempty"`      // regex（缺省）/ keywords（多关键字）
	Keywords       []string `json:"Keywords,omitempty"`       // keywords 模式：关键字列表（引擎按小写包含匹配）
	KeywordScope   string   `json:"KeywordScope,omitempty"`   // file（同一文件，缺省）/ line（同一行）
	KeywordLogic   string   `json:"KeywordLogic,omitempty"`   // all（全部，缺省）/ any（任一）
	PathInclude    string   `json:"PathInclude,omitempty"`    // 文件路径过滤 glob（如 src/**/*.java），空=不限
	PathExclude    string   `json:"PathExclude,omitempty"`    // 排除路径 glob，换行分隔多条
	Confidence     int      `json:"Confidence,omitempty"`     // 置信度 0-100
	TaintSource    string   `json:"TaintSource,omitempty"`    // 污染源正则（换行分隔）：文件内命中任一才报
	TaintSanitizer string   `json:"TaintSanitizer,omitempty"` // 净化函数正则：命中行命中则降置信
	I18n           string   `json:"I18n,omitempty"`           // 多语言 JSON（name/description/solution 的 en 等）
	Pattern        string   `json:"Pattern,omitempty"`        // 主模式（正则；$VAR 为 metavariable 占位）
	PatternNot     string   `json:"PatternNot,omitempty"`     // 排除模式（命中行/命中文本命中则不报）
	PatternContext string   `json:"PatternContext,omitempty"` // 文件级前置条件（全文正则预判）
	// AstSinks 危险点的**AST 原生声明**（2026-09-14）：换行分隔的"被调路径"清单，
	// 由 AST 引擎按 CalleePath **精确**匹配（`normPath` 去掉嵌套调用的 `()`，
	// 故声明 `Runtime.getRuntime.exec` 即可匹配 `Runtime.getRuntime().exec(x)`）。
	// 与正则**并集**使用：正则仍负责变量接收者/复杂模式，本字段补上正则表达不出、
	// 或正则写法与实际被调路径不一致的形态（如显示名 `Runtime.exec` 而实际路径更长）。
	// **镜像约束**：与 TestSecController/config/AiAgent.go 的同名字段逐字一致。
	AstSinks    string `json:"AstSinks,omitempty"`
	Description string `json:"Description,omitempty"`
	Solution    string `json:"Solution,omitempty"`
}

// AiAuditSuppress 抑制（误报）规则快照
type AiAuditSuppress struct {
	RuleIde   string `json:"RuleIde,omitempty"`  // 空=全局；非空=仅对该规则生效
	MatchType string `json:"MatchType"`          // path/fileGlob/function/lineContent/contentHash
	Pattern   string `json:"Pattern"`            // contentHash 时为规范化内容 SHA-256 hex
	FileName  string `json:"FileName,omitempty"` // contentHash 时记录原始文件名（展示参考，不参与匹配，改名不受影响）
	Reason    string `json:"Reason,omitempty"`
}

// AiAuditFinding 粗筛发现（控制器/AiAgent/GUI 三端镜像）
// AiCaFindingsPush 代码审计粗筛发现增量落库载荷（AiAgent→控制器，2026-09-17）
// 与控制器 conf.AiCaFindingsPush 逐字镜像。
type AiCaFindingsPush struct {
	SessionId   string           `json:"SessionId"`
	TaskIde     string           `json:"TaskIde"`
	PackVersion string           `json:"PackVersion,omitempty"`
	Findings    []AiAuditFinding `json:"Findings"`
	Phase       string           `json:"Phase,omitempty"` // screen=粗筛完成 / final=会话终态
}

type AiAuditFinding struct {
	Id         string      `json:"Id"` // 会话内序号 f-0001
	RuleIde    string      `json:"RuleIde"`
	RuleName   string      `json:"RuleName"`
	RiskLevel  int         `json:"RiskLevel"`
	CweId      string      `json:"CweId,omitempty"`
	Language   string      `json:"Language,omitempty"`
	File       string      `json:"File"` // 审计包内相对路径（正斜杠）
	Line       int         `json:"Line"`
	EndLine    int         `json:"EndLine,omitempty"`
	Snippet    string      `json:"Snippet,omitempty"` // 命中行代码片段（≤500 字节）
	MatchText  string      `json:"MatchText,omitempty"`
	Confidence int         `json:"Confidence,omitempty"` // 命中置信度（净化函数命中时降半） // 命中文本
	Status     string      `json:"Status"`               // pending/confirmed/false_positive/uncertain
	AiNote     string      `json:"AiNote,omitempty"`
	FixAdvice  string      `json:"FixAdvice,omitempty"` // AI 修复建议（验证队列回填，第二期）
	TaintPath  []TaintStep `json:"TaintPath,omitempty"` // 污点路径（source→sink 最长线性链，第三期可视化）
	// TaintGraph 污点路径图（2026-09-14）：多路径可达的完整 source→sink 有向图，
	// 供结果面板「污点路径分析」绘制思维图。与 TaintPath（单条最长链）并存：
	// TaintPath 供旧面板线性链路降级展示，TaintGraph 供新面板多路径可视化。
	// 镜像约束：控制器 config.AiAuditFinding 必须逐字一致。
	TaintGraph *TaintGraph `json:"TaintGraph,omitempty"`

	// ── AI 自动验证（任务级审计自动构建 POC，2026-09-13）──
	// 任务级审计会话在粗筛后对"高等级候选"自动做源码判定 + 构建 POC 真实验证，
	// 结果随发现回传控制器落库（ca_finding 的 Poc* 列），PocVerified 者自动进扫描结果。
	PocAttempted  int    `json:"PocAttempted,omitempty"`
	PocVerified   int    `json:"PocVerified,omitempty"`
	PocMethod     string `json:"PocMethod,omitempty"`
	PocUrl        string `json:"PocUrl,omitempty"`
	PocRequest    string `json:"PocRequest,omitempty"`
	PocResponse   string `json:"PocResponse,omitempty"`
	PocStatusCode int    `json:"PocStatusCode,omitempty"`
	PocError      string `json:"PocError,omitempty"`
	// PocProtocol POC 报文协议（2026-09-16，镜像控制器 config.AiAuditFinding）：
	// 空/"http" = HTTP 报文（兼容旧数据）；"tcp"/"udp" = 原始协议，此时 PocRequest/PocResponse
	// 为 **hex 字符串**、PocUrl 为 tcp://host:port / udp://host:port。
	PocProtocol string `json:"PocProtocol,omitempty"`
	// PocDryRun 「危险操作·已构建但未发送」（2026-09-16）：1 = POC 已构建但按安全策略未发送
	// （无响应），需人工确认后手动发起。落库 ca_finding.PocDryRun，推送扫描结果时打
	// 「禁止AI测试项」标签并附原因。
	PocDryRun int `json:"PocDryRun,omitempty"`

	// PocPackets 逐轮 POC 报文（2026-09-16）：多轮尝试时每轮一条；上面那组单值字段保留为最后一轮。
	PocPackets []CaPocPacket `json:"PocPackets,omitempty"`

	// ScaCvesJson SCA 依赖漏洞的结构化明细（2026-11-08）：ScaCvesPayload JSON 字符串
	// （组件身份 + 逐 CVE 列表 + 组件级推荐版本）。仅 scaGroupToConf 产出（非 SCA 发现为空）。
	// 用字符串承载结构化列表，避免三端结构体镜像维护成本；控制器解析后写入
	// VulnerabilityDetail.ScaComponent/ScaCves/FixVersion（随 JsonText 持久化），
	// GUI 漏洞详情按卡片渲染全部 CVE 编号与详情，「验证漏洞」用组件身份做本地复检。
	// 镜像约束：控制器 config.AiAuditFinding 必须逐字一致。
	ScaCvesJson string `json:"ScaCvesJson,omitempty"`
}

// ScaComponent SCA 依赖漏洞的组件身份三元组（2026-11-08）。
// 镜像约束（**两端逐字一致**）：控制器 `config/ScanResult.go` ↔ 扫描节点 `confType/ScanResult.go`
// ↔ AiAgent `confType/AiType.go`（VulnerabilityDetail.ScaComponent 的承载类型）。
type ScaComponent struct {
	Ecosystem string `json:"ecosystem,omitempty"` // 依赖生态（npm/go/pypi/maven…）
	Name      string `json:"name,omitempty"`      // 组件名
	Version   string `json:"version,omitempty"`   // 清单中的精确版本
}

// ScaCveItem SCA 依赖漏洞的逐 CVE 明细（2026-11-08，AiAgent → 控制器 → GUI 链路承载）。
// 编号口径：CveId 为空时前端展示 VulnId（漏洞库主 ID，OSV/GHSA）——与 sca.Finding.DisplayId() 同语义。
type ScaCveItem struct {
	VulnId       string   `json:"vulnId"`                 // 漏洞库主 ID（OSV/GHSA）
	CveId        string   `json:"cveId,omitempty"`        // CVE 编号（可能为空）
	Aliases      []string `json:"aliases,omitempty"`      // 全部别名
	Severity     string   `json:"severity,omitempty"`     // 严重/高危/中危/低危/未评级
	Cvss         float64  `json:"cvss,omitempty"`         // CVSS 基础分（0=未提供）
	Summary      string   `json:"summary,omitempty"`      // 漏洞摘要（OSV 原文，超长截断）
	Fixed        string   `json:"fixed,omitempty"`        // 修复版本（空=漏洞库未给出）
	LastAffected string   `json:"lastAffected,omitempty"` // 最后受影响版本（无 fixed 时的受影响上界）
	Ref          string   `json:"ref,omitempty"`          // 参考链接（第一条）
}

// ScaCvesPayload ScaCvesJson 的承载结构（2026-11-08）。
// 镜像约束（**两端逐字一致**）：控制器 `config/AiAgent.go` ↔ AiAgent `confType/AiType.go`。
type ScaCvesPayload struct {
	Component    ScaComponent `json:"component"`              // 组件身份（验证复检的定位键）
	Cves         []ScaCveItem `json:"cves"`                   // 逐 CVE 明细（按风险降序）
	RecommendOp  string       `json:"recommendOp,omitempty"`  // 推荐运算符：">="（有 fixed）/">"（只有 last_affected）
	RecommendVer string       `json:"recommendVer,omitempty"` // 组件级推荐版本（多 CVE 汇聚结果）
}

// CaPocPacket 单条 POC 报文（2026-09-16 新增）。
//
// 镜像约束（**两端逐字一致**）：AiAgent `confType/AiType.go` ↔ 控制器 `config/AiAgent.go`；
// GUI `CodeAuditResultPanel.vue` 的 `PocPacket` 接口按同名字段解析（见 `pocPackets` computed）。
//
// 存在的意义：一轮发现的 POC 验证可能**尝试多轮**（换载荷/参数重试），而原先
// `PocRequest`/`PocResponse`/`PocMethod`/`PocUrl`/`PocStatusCode` 是**单值字段**——
// 每轮都覆盖前一轮，最终只留最后一轮。用户在结果面板里"只能看到 1 个数据包"，
// 想看第二、三轮试了什么、目标怎么回应都拿不到。本轮把逐轮报文累积成数组回传。
//
// Round：第几轮尝试（1 起）。0 = 未标注轮次（如手动「AI 验证」的单轮路径）。
type CaPocPacket struct {
	Round      int    `json:"Round,omitempty"`
	Method     string `json:"Method,omitempty"`
	URL        string `json:"URL,omitempty"`
	Request    string `json:"Request,omitempty"`
	Response   string `json:"Response,omitempty"`
	StatusCode int    `json:"StatusCode,omitempty"`
	Error      string `json:"Error,omitempty"`
	// Protocol 该轮报文协议（2026-09-16，镜像控制器 config.CaPocPacket）：
	// 空/"http" = HTTP；"tcp"/"udp" = 原始协议（Request/Response 为 hex、URL 为伪协议、Method 为空）。
	Protocol string `json:"Protocol,omitempty"`
	// DryRun 该轮是否为「危险操作·已构建但未发送」（2026-09-16）：
	// 此时 Response 必然为空（没发出去），Request 是 AI 构建的**具体可复现请求**。
	// 供结果面板/报告标注"需人工确认后手动发起"，与扫描结果的「禁止AI测试项」标签同义。
	DryRun bool `json:"DryRun,omitempty"`
}

// ============================================================================
// 代码审计发现 AI 验证队列（2026-08-30 第二期）
// ============================================================================

// CaVerifyTask 控制器→AiAgent：批量验证审计发现（随行审计包，Agent 侧读码核验）
type CaVerifyTask struct {
	SessionId     string               `json:"SessionId"`
	TaskIde       string               `json:"TaskIde"`
	Findings      []AiAuditFinding     `json:"Findings"`
	AuditPackages []AiAuditPackageFile `json:"AuditPackages,omitempty"`

	// ── AI 执行 POC 所需上下文（2026-09-13，镜像控制器 config.CaVerifyTask）──
	TargetURLs  []string `json:"TargetURLs,omitempty"`
	TaskProxy   string   `json:"TaskProxy,omitempty"`
	TaskCookies string   `json:"TaskCookies,omitempty"`
	TaskHeaders string   `json:"TaskHeaders,omitempty"`

	// TargetHostPorts 可用 host:port 目标池（2026-09-16，镜像控制器 config.CaVerifyTask）。
	// 背景：`TargetURLs` 结构上**只有 http(s)**（由 `aiBuildSeedUrls` 生成，显式丢弃非 http 前缀），
	// 因此 TCP/UDP 类发现（Redis/Memcached/SNMP 等）的 POC **没有目标可打**。
	// 此处由控制器从任务种子 URL 提取 host（+ 常见服务端口候选），供 LLM 结合源码线索
	// （如 `new Redis("127.0.0.1", 6379)`、配置常量）选定 `tcp://host:port`。
	TargetHostPorts []string `json:"TargetHostPorts,omitempty"`

	// PageEncoding 任务级页面编码（2026-10-11，**与控制器 config.CaVerifyTask.PageEncoding
	// 逐字镜像**）：来自 NewWebScanTaskConfig.PageEncoding，原样透传不做任何加工。
	//
	// 为什么这条独立链路也要带：本指令是**控制器独立派发**的（GUI 右键「AI构建POC」），
	// 本端 `RunCaVerify` **可能没有**同 TaskIde 的会话 ⇒ 没有会话注册表可用。
	// 不带这个字段，AI 构建的含中文 POC 会对 GBK 站点按 UTF-8 发出、响应也按 UTF-8 硬读，
	// 同一份 POC 在"会话里跑"与"独立派发跑"下结果不一致 —— 这种不一致极难排查。
	PageEncoding string `json:"PageEncoding,omitempty"`

	// ── 「直接构建 POC」模式（2026-09-16，镜像控制器 config.CaVerifyTask）──
	// DirectPoc=true：跳过源码级判定，直接「构建 POC → 真实发送 → 抓包 → 判定」。
	// 由 GUI 右键「AI构建POC」/「未验证一键AI构建POC」触发（针对从未验证过的发现）。
	DirectPoc bool `json:"DirectPoc,omitempty"`

	// PocPrompt 本批次「构建 POC」的系统提示词（控制器从提示词组配置 resolve 后下发）。
	// 为空时用本工程兜底常量（兼容未升级的旧控制器）。
	PocPrompt string `json:"PocPrompt,omitempty"`
}

// CaVerifyVerdict 单条发现的验证结论
type CaVerifyVerdict struct {
	FindingId string `json:"FindingId"`
	Status    string `json:"Status"`    // confirmed / false_positive / pending(未判定)
	AiNote    string `json:"AiNote"`    // 验证说明
	FixAdvice string `json:"FixAdvice"` // AI 修复建议

	// ── AI 构建并执行的 POC 证据（2026-09-13，镜像控制器）──
	PocAttempted  bool   `json:"PocAttempted,omitempty"`
	PocVerified   bool   `json:"PocVerified,omitempty"`
	PocMethod     string `json:"PocMethod,omitempty"`
	PocURL        string `json:"PocURL,omitempty"`
	PocRequest    string `json:"PocRequest,omitempty"`
	PocResponse   string `json:"PocResponse,omitempty"`
	PocStatusCode int    `json:"PocStatusCode,omitempty"`
	PocError      string `json:"PocError,omitempty"`
	// PocProtocol POC 报文协议（2026-09-16）：空/"http" / "tcp" / "udp"（两端镜像）。
	PocProtocol string `json:"PocProtocol,omitempty"`
	// PocDryRun 「危险操作·已构建但未发送」（2026-09-16）：POC 已构建但按安全策略未发送
	// （避免目标数据脏写/大量文件写入），需人工确认后手动发起。
	// 置位时 `reconcile` 会以「禁止AI测试项」口径上报（NotTested），GUI 据此打标签。
	PocDryRun bool `json:"PocDryRun,omitempty"`

	// PocPackets 逐轮 POC 报文（2026-09-16）：多轮尝试时**每轮一条**；
	// 上面那组单值字段保留为"最后一轮"（兼容既有展示与落库）。两端镜像。
	PocPackets []CaPocPacket `json:"PocPackets,omitempty"`
}

// CaVerifyResult AiAgent→控制器：验证结论回传（控制器更新 ca_finding 并转发 GUI）
type CaVerifyResult struct {
	SessionId string            `json:"SessionId"`
	OkCnt     int               `json:"OkCnt"`
	FailCnt   int               `json:"FailCnt"`
	Verdicts  []CaVerifyVerdict `json:"Verdicts"`
}

// TaintStep 污点路径步骤（source→propagate→sink，供结果面板可视化）
//
// File/Func（2026-09-13 新增）：步骤所在文件与所属函数，供结果面板在代码块内做
// 「跨文件」污点胶囊标注（跨文件步骤显示 文件名 › 函数名）。镜像约束：控制器
// config.TaintStep 必须逐字一致。老记录无这两个字段 → GUI 端按缺失降级展示。
type TaintStep struct {
	Line int    `json:"Line"`
	Kind string `json:"Kind"`           // source / propagate / sink
	Desc string `json:"Desc"`           // 人类可读描述（面板 tooltip）
	File string `json:"File,omitempty"` // 步骤所在文件（相对审计包路径）；跨文件摘要步骤为定义文件
	Func string `json:"Func,omitempty"` // 步骤所属函数名（跨文件步骤为被调/定义函数名）
}

// TaintGraph 污点路径图（2026-09-14 新增，多路径可达）
//
// 定位：代码审计粗筛阶段由确定性数据流分析（taintflow.go）产出，**不经过 LLM**。
// 与 TaintPath（单条最长线性链）的区别：同一 sink 可由多条路径到达（多个入口/多次赋值/
// 跨文件调用），本结构用 节点 + 有向边 表达，共享前缀节点只出现一次，天然支持多路径合并。
//
// 方向约定：Edge.From → Edge.To 即 source → propagate → sink 的正向数据流方向
// （面板以 source 为根、sink 为叶绘制思维图）。
//
// 镜像约束：控制器 config.TaintGraph 必须逐字一致。
type TaintGraph struct {
	Nodes []TaintNode `json:"Nodes,omitempty"`
	Edges []TaintEdge `json:"Edges,omitempty"`
}

// TaintNode 污点路径图节点（一个污染事实：某文件的某行上的源/传播/sink）
type TaintNode struct {
	Id    int    `json:"Id"`             // 图内唯一自增下标（Edges 引用它）
	Kind  string `json:"Kind"`           // source / propagate / sink
	Label string `json:"Label"`          // 短标签（变量名 / 被调函数 / sink 名）
	Desc  string `json:"Desc,omitempty"` // 人类可读描述（面板 tooltip）
	File  string `json:"File,omitempty"` // 节点所在文件（相对审计包路径）
	Func  string `json:"Func,omitempty"` // 节点所在/所属函数名
	Line  int    `json:"Line"`           // 行号（1-based；≤0 表示未知）
	// Symbol 限定符号（2026-09-14）：如 App/Http/Controllers/Api::run 或 os.system，
	// 供 GUI 展示“这一步在哪个类的哪个函数/哪个库调用”；跨文件节点尤其实用。
	Symbol string `json:"Symbol,omitempty"`
}

// TaintEdge 污点路径图有向边（From → To 为数据流方向）
type TaintEdge struct {
	From int `json:"From"`
	To   int `json:"To"`
}

// CaFixTask 控制器→AiAgent：AI 修复代码生成（控制器已读取源码上下文随行）
type CaFixTask struct {
	SessionId       string `json:"SessionId"`
	FindingId       string `json:"FindingId"`
	TaskIde         string `json:"TaskIde"`
	RuleName        string `json:"RuleName"`
	CweId           string `json:"CweId"`
	Language        string `json:"Language"`
	File            string `json:"File"`
	Line            int    `json:"Line"`
	MatchText       string `json:"MatchText"`
	CodeContext     string `json:"CodeContext"`
	RuleDescription string `json:"RuleDescription"`
	RuleSolution    string `json:"RuleSolution"`
}

// CaFixResult AiAgent→控制器：修复代码回传
type CaFixResult struct {
	SessionId string `json:"SessionId"`
	FindingId string `json:"FindingId"`
	FixAdvice string `json:"FixAdvice"`
	FixCode   string `json:"FixCode"`
	Ok        bool   `json:"Ok"`
}

// ============================================================================
// 系统融合（2026-09-01 新增）：AI 与扫描节点/漏洞库/代码审计规则完全融合
// ============================================================================
//
// 设计要点：
//   1. 单一指令通道：所有系统查询走 AiCmdSystemQuery（Command2）+ 应答走 AiCmdSystemQueryResult，
//      与 OOB/POC 复用同一挂起-应答模式（oobSendRequest），避免每个查询都新增一条 Command2。
//   2. Type 字段区分查询类型（AiSysQryXxx 常量），Params 字段按类型填 JSON。
//   3. 应答 Result 字段用 map[string]any 承载，控制器按 Type 序列化对应子结构。
//   4. 与 TestSecController/config/AiAgent.go 的同名结构体互为协议镜像。
//
// 调用时序：
//   ① AiAgent.systemSendQuery(Type, Params) → 注册 reqID 挂起 chan
//   ② conf.Call.SendTcpDataJson(aiagent, AiCmdSystemQuery, reqID, "", AiCmdSystemQuery, payload)
//   ③ 控制器 dispatch.AiSystemQuery() 解析后调对应实现 → 回传 AiSystemQueryResult(agentUUID, reqID, ...)
//   ④ aiFun.TCPData 收到 AiCmdSystemQueryResult → ResolveSystemResponse(reqID, data) 唤醒挂起 chan

// AiSystemQuery AiAgent→控制器 系统融合查询载荷（Command2="AiSystemQuery"）
// Type 决定控制器走哪个实现；Params 仅在部分 Type 必填
type AiSystemQuery struct {
	Type    string         `json:"Type"`              //查询类型（AiSysQryXxx 常量）
	Params  map[string]any `json:"Params,omitempty"`  //查询参数（按 Type 约定字段）
	ReqHint string         `json:"ReqHint,omitempty"` //可选，请求来源提示（agentUUID/任务ID），仅日志
}

// AiSystemQueryResult 控制器→AiAgent 系统查询应答
// Success=false 时 Error 字段非空；Success=true 时 Result 按 Type 约定
type AiSystemQueryResult struct {
	Success bool           `json:"Success"`
	Error   string         `json:"Error,omitempty"`
	Result  map[string]any `json:"Result,omitempty"`
}

// ============================================================================
// AI 发现漏洞上报（2026-09-12 新增，镜像控制器 config.AiFindingReport）
// ============================================================================
// AI 自动渗透/审计新发现的漏洞经 report_vuln 工具上报控制器写入扫描结果库。
// AiEvidenceRef 发现引用的一条流量证据（2026-12-19，R2；两端镜像，json 标签一致）。
// 代理侧填满（含截断后的工具输出）；控制器存快照后在漏洞记录里只留哈希。
type AiEvidenceRef struct {
	Seq     int64  `json:"seq"`
	Role    string `json:"role"` // baseline / proof / verification / supporting
	Note    string `json:"note,omitempty"`
	Tool    string `json:"tool,omitempty"`
	URL     string `json:"url,omitempty"`
	Success bool   `json:"success,omitempty"`
	Output  string `json:"output,omitempty"` // 仅上报方向携带；落库记录里为空
	Hash    string `json:"hash,omitempty"`   // 仅控制器回填：快照文件的内容哈希
}
type AiFindingReport struct {
	SessionId      string `json:"sessionId"`
	Name           string `json:"name"`
	URL            string `json:"url"`
	Method         string `json:"method,omitempty"`
	Rank           string `json:"rank"`
	Description    string `json:"description,omitempty"`
	Evidence       string `json:"evidence,omitempty"`
	Request        string `json:"request,omitempty"`
	Response       string `json:"response,omitempty"`
	Parameter      string `json:"parameter,omitempty"`
	Recommendation string `json:"recommendation,omitempty"`
	CveID          string `json:"cveId,omitempty"`
	CweID          string `json:"cweId,omitempty"` // CWE 弱点分类（R7，2026-12-19，推荐）：「CWE-89,CWE-2006」

	// Language 发现文本的语言码（2026-09-27 单文件多语言改造，镜像控制器）：
	// AI 上报的 Name/Description/Recommendation 用什么语言写的；控制器据此构建
	// VulnerabilityDetail.Languages 单语言条目，GUI 按查看者语言回退渲染。
	Language string `json:"language,omitempty"`

	// 英文翻译（2026-09-27 可选，镜像控制器）：report_vuln 的 nameEn/descriptionEn/recommendationEn，
	// 控制器合并进 VulnerabilityDetail.Languages["en"]（英文界面不再回落中文）。全部可空。
	NameEn           string `json:"nameEn,omitempty"`
	DescriptionEn    string `json:"descriptionEn,omitempty"`
	RecommendationEn string `json:"recommendationEn,omitempty"`

	// Protocol 报文协议（2026-09-16 新增，镜像控制器 config.AiFindingReport）：
	// "http"（默认，兼容空值）/ "tcp" / "udp"。为 tcp/udp 时 Request/Response 为 **hex 字符串**，
	// URL 用 tcp://host:port 与 udp://host:port 伪协议；GUI 在请求报文底部提示「TCP/UDP 对应 POC 数据（Hex）」。
	Protocol string `json:"protocol,omitempty"`

	// NotTested 未实测标记（2026-09-13，镜像控制器）：AI 受「禁止技能/无害化」策略限制未发送实测请求，
	// 但已构建 POC 并上报 → 控制器在扫描结果打「禁止AI测试项」标签。
	//
	// 2026-09-16 起本字段在新链路不再产生：上报扫描结果已强制要求真实发送过的报文，
	// 未实测的发现不上报（保留字段仅为兼容旧版本控制器/历史数据回放）。
	NotTested bool `json:"notTested,omitempty"`
	// BlockedReason 未实测原因（如"写入类操作被禁止技能策略拦截"）
	BlockedReason string          `json:"blockedReason,omitempty"`
	EvidenceRefs  []AiEvidenceRef `json:"evidenceRefs,omitempty"` // 流量证据绑定（R2，2026-12-19）

	// EvidenceVerified 证据是否经服务端核验（2026-12-19，借鉴 ARTEX 的 finding proof）：
	// AiAgent 把上报的 request 报文片段与 evidence 对照本会话观察日志（实际发送过的调用与工具输出），
	// 全部对上为 true；对不上为 false 并在 EvidenceNote 里说明缺什么。
	// 发现照常入库（不拒绝），由人工据标签复核——控制器/GUI 侧的标签渲染为后续工作。
	EvidenceVerified bool   `json:"evidenceVerified,omitempty"`
	EvidenceNote     string `json:"evidenceNote,omitempty"`
}

// AiFindingReportResult 控制器→AiAgent 的入库应答
type AiFindingReportResult struct {
	Success  bool   `json:"success"`
	Error    string `json:"error,omitempty"`
	VulnHash string `json:"vulnHash,omitempty"`
	IsNew    bool   `json:"isNew,omitempty"`
	Message  string `json:"message,omitempty"`
}

// PocTestExchange 一次请求步骤的请求/响应原文（2026-09-20 新增，镜像控制器
// config/AiYamlPocTest.go 与扫描节点 confType.GoPocType.go）。
// 用途：AI 用 run_temp_poc 让扫描节点跑自定义 POC 后，需要看到每一步的**真实报文**
// 才能自行判断漏洞是否成立（节点只负责执行与取证）。
type PocTestExchange struct {
	Index    int    `json:"Index"`    // 请求步骤索引（从 0 起）
	URL      string `json:"URL"`      // 实际请求 URL
	Method   string `json:"Method"`   // 请求方法
	TimeMs   int64  `json:"TimeMs"`   // 请求耗时（毫秒）——时间盲注判定依据
	Request  string `json:"Request"`  // 原始请求报文（截断）
	Response string `json:"Response"` // 原始响应报文（截断）
}

// ============================================================================
// AiScaQuery —— AiAgent↔控制器 SCA 离线库查询协议（2026-10-24）
// 与 TestSecController/config/AiAgent.go 的同名结构互为协议镜像，
// 字段/标签必须一致（改动需两侧同改并同步 md 文档）。语义详见控制器侧注释。
// ============================================================================

// AiScaQueryComp 参与离线库查询的单个依赖组件。
type AiScaQueryComp struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

// AiScaQueryReq AiAgent→控制器 查询请求（控制器 AntiDoS 限额 2MB）。
type AiScaQueryReq struct {
	Components []AiScaQueryComp `json:"components"`
}

// AiScaQueryHit 单个组件的本地库命中（Vulns 为**裁剪后**的 OSV 详情原文）。
type AiScaQueryHit struct {
	Idx   int               `json:"idx"`
	Vulns []json.RawMessage `json:"vulns"`
}

// AiScaQueryResp 控制器→AiAgent 查询应答（Hits 未覆盖的下标 = 库未命中，在线兜底）。
type AiScaQueryResp struct {
	Success   bool            `json:"success"`
	Error     string          `json:"error,omitempty"`
	Hits      []AiScaQueryHit `json:"hits"`
	Truncated bool            `json:"truncated"`
	LibMeta   AiScaLibStatus  `json:"libMeta"`
}

// AiScaLibStatus 离线库状态快照（与控制器 config.ScaOfflineLibStatus 镜像；应答元信息）
type AiScaLibStatus struct {
	Enabled    bool   `json:"enabled"`
	Syncing    bool   `json:"syncing"`
	CompCount  int    `json:"compCount"`
	VulnCount  int    `json:"vulnCount"`
	LastSyncAt string `json:"lastSyncAt"`
	LastError  string `json:"lastError"`
	Dir        string `json:"dir"`
}
