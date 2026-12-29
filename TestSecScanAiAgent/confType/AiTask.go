package confType

// ============================================================================
// AiTask.go AiAgent 任务接收器相关类型（2026-09-03 新增）
// ============================================================================
// 与 TestSecController/config/AiAgent.go 的同名结构体互为协议镜像，
// 字段名/json 标签必须完全一致，修改任何一侧必须同步另一侧。
//
// 方案 A（独立维护）：AiAgent 侧复制控制器侧定义，避免跨项目 import。
// ============================================================================

// TrafficPair 被动流量的请求响应对（2026-09-03 新增）
// 完整保留 HTTP 请求与响应的原始内容，供 AI 分析页面特征、表单结构、登录逻辑
type TrafficPair struct {
	Url         string            `json:"url"`
	Method      string            `json:"method"`
	Request     string            `json:"request"`
	Response    string            `json:"response"`
	StatusCode  int               `json:"statusCode"`
	ContentType string            `json:"contentType"`
	Timestamp   int64             `json:"timestamp"`
	Headers     map[string]string `json:"headers"`
	BodyHash    string            `json:"bodyHash"`
}

// AiBannedSkill 场景禁止技能（2026-09-03 新增）
// 在指定场景下禁止使用的技能/工具集
type AiBannedSkill struct {
	Name        string   `yaml:"name" json:"name"`
	SkillNames  []string `yaml:"skillNames" json:"skillNames"`
	Description string   `yaml:"description" json:"description"`
	Scope       string   `yaml:"scope" json:"scope"`
}

// AiScenarioRule 场景识别规则（2026-09-03 新增）
// 根据被动流量特征自动匹配工作流类型。每条规则独立评估，命中多条时取优先级最高者
type AiScenarioRule struct {
	ScenarioType    string   `yaml:"scenarioType" json:"scenarioType"`
	UrlPatterns     []string `yaml:"urlPatterns" json:"urlPatterns"`
	HeaderPatterns  []string `yaml:"headerPatterns" json:"headerPatterns"`
	BodyPatterns    []string `yaml:"bodyPatterns" json:"bodyPatterns"`
	MinUrls         int      `yaml:"minUrls" json:"minUrls"`
	PromptGroupName string   `yaml:"promptGroupName" json:"promptGroupName"`
	BannedSkills    []string `yaml:"bannedSkills" json:"bannedSkills"`
	Priority        int      `yaml:"priority" json:"priority"`
}

// AiTaskPayload AiAgent 拉取任务时控制器返回的完整负载（2026-09-03 新增）
// 包含任务元信息、工作流类型、首批被动流量、相关提示词组与禁止技能
type AiTaskPayload struct {
	SessionId            string           `json:"sessionId"`
	TaskIde              string           `json:"taskIde"`
	TaskName             string           `json:"taskName"`
	WorkflowType         string           `json:"workflowType"`
	TargetUrls           []string         `json:"targetUrls"`
	TargetScope          []string         `json:"targetScope"`
	HostsContent         string           `json:"hostsContent,omitempty"` //任务 Hosts 配置（2026-09-06，与手动任务 AiPentestTask.HostsContent 一致）
	PassiveTrafficTotal  int              `json:"passiveTrafficTotal"`
	TrafficBatchSeq      int              `json:"trafficBatchSeq"`
	TrafficBatchData     []TrafficPair    `json:"trafficBatchData"`
	TimeWindowCron       string           `json:"timeWindowCron"`
	TimeWindowStart      string           `json:"timeWindowStart"`
	TimeWindowEnd        string           `json:"timeWindowEnd"`
	WorkflowPromptGroups []AiPromptGroup  `json:"workflowPromptGroups"`
	BannedSkills         []AiBannedSkill  `json:"bannedSkills"`
	ScenarioRules        []AiScenarioRule `json:"scenarioRules"`
}

// EndpointInfo 自动发现的 API 端点信息
type EndpointInfo struct {
	Url          string   `json:"url"`
	Method       string   `json:"method"`
	Params       []string `json:"params"`
	AuthRequired bool     `json:"authRequired"`
}

// KeyFinding 工作流分析的关键发现
type KeyFinding struct {
	Category    string `json:"category"`
	Severity    string `json:"severity"`
	Description string `json:"description"`
	Evidence    string `json:"evidence"`
}

// AiWorkflowResult 工作流最终结果（2026-09-03 新增）
// AiAgent 完成工作流后回传给控制器，结果持久化到 ai_workflow_result 表
type AiWorkflowResult struct {
	Id                  int64          `json:"id"`
	SessionId           string         `json:"sessionId"`
	DetectedScenario    string         `json:"detectedScenario"`
	ScenarioConfidence  float64        `json:"scenarioConfidence"`
	DiscoveredEndpoints []EndpointInfo `json:"discoveredEndpoints"`
	LoginPageFound      bool           `json:"loginPageFound"`
	CaptchaDetected     bool           `json:"captchaDetected"`
	CrawlStrategy       string         `json:"crawlStrategy"`
	WorkflowReport      string         `json:"workflowReport"`
	ExecutiveSummary    string         `json:"executiveSummary"`
	KeyFindings         []KeyFinding   `json:"keyFindings"`
	Recommendations     []string       `json:"recommendations"`
	BannedSkillsReport  string         `json:"bannedSkillsReport"` // 本次任务禁止技能策略与拦截记录（2026-09-03）
	CreateTime          string         `json:"createTime"`
}

// AiFlowSnapshot 工作流阶段快照（2026-09-03 新增）
// 持久化当前工作流状态到 ai_task_flow 表，支持断点续传（时间窗口跨越、Agent 重启）
type AiFlowSnapshot struct {
	SessionId          string         `json:"sessionId"`
	FlowStep           int            `json:"flowStep"`
	FlowName           string         `json:"flowName"`
	FlowStatus         string         `json:"flowStatus"`
	PromptGroupId      string         `json:"promptGroupId"`
	PromptGroupName    string         `json:"promptGroupName"`
	TrafficBatchOffset int            `json:"trafficBatchOffset"`
	BatchState         map[string]any `json:"batchState"`
	ResultData         string         `json:"resultData"`
	UpdateTime         string         `json:"updateTime"`
}

// AiWorkflowStep 工作流步骤定义（2026-09-03 新增）
// 描述工作流中每个阶段的能力与依赖关系
type AiWorkflowStep struct {
	StepId       int    `json:"stepId"`
	StepName     string `json:"stepName"`
	PromptGroup  string `json:"promptGroup"`
	MinBatchSeq  int    `json:"minBatchSeq"`
	Dependencies []int  `json:"dependencies"`
	TimeoutSec   int    `json:"timeoutSec"`
}

// AiConversationMessage 用户消息结构体（2026-09-04 新增）
type AiConversationMessage struct {
	SessionId string `json:"sessionId"`
	Role      string `json:"role"` // user / ai
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// AiUserHintRequest 用户提示请求（Controller → Agent，2026-09-04 新增）
type AiUserHintRequest struct {
	SessionId string `json:"sessionId"`
	Hint      string `json:"hint"`
	// Attachments 附件（可单独发送不带文字）
	Attachments []AiHintAttachment `json:"attachments,omitempty"`
}

// AiHintAttachment 用户提示随行的附件（2026-12-27）：GUI「历史任务」聊天框里选择的文件 / 目录里的文件。
// 三端可能部署在不同机器，所以文件内容由 GUI 读取后以 base64 随提示传输，控制器只转发不落盘，
// AiAgent 收到后存到本机会话目录并提取文本注入上下文。
// 镜像约束：控制器 config / AiAgent confType / GUI InlineChatBox 的字段名必须一致。
type AiHintAttachment struct {
	Name   string `json:"Name"`   // 相对路径（目录选择时保留子目录结构，如 docs/a.md）
	Size   int64  `json:"Size"`   // 原始字节数
	Base64 string `json:"Base64"` // 文件内容 base64
}

// AiResumeTaskRequest 启用会话续聊（2026-09-14 新增）
// GUI「AI 渗透代理 → 历史任务」在会话结束后点「启用继续对话」→ 控制器转发到执行该会话的 AiAgent。
// 语义：标记该会话可继续对话（保留上下文的会话从 parked 取回）；随后用户发送的提示会启动一轮
// 人工续聊（**不计入最大轮数**）；未启用时发送提示会被拒绝并明确提示"请先启用"。
// 镜像约束：控制器 config.AiResumeTaskRequest 必须逐字一致。
type AiResumeTaskRequest struct {
	SessionId string `json:"sessionId"`
}

// AiResumeAckPayload 启用续聊回执（Agent → Controller，2026-09-14 新增）
// Ok=false 时 Reason 说明失败原因；PrevStatus 为控制器应恢复的原状态（终态）。
// 镜像约束：控制器 config.AiResumeAckPayload 必须逐字一致。
type AiResumeAckPayload struct {
	SessionId  string `json:"sessionId"`
	Ok         bool   `json:"ok"`
	Reason     string `json:"reason,omitempty"`
	PrevStatus string `json:"prevStatus,omitempty"`
}

// AiOutputPayload AI 实时文本输出（Agent → Controller，2026-09-04 新增）
// 走 aiOutput 指令上报，控制器落库 ai_conversation 表供 GUI 轮询
type AiOutputPayload struct {
	SessionId string `json:"sessionId"`
	Role      string `json:"role"` // 固定 "ai"
	Message   string `json:"message"`
}

// 二级指令常量（与控制器侧 AiCmdXxx 保持一致；2026-09-03 新增）
const (
	AiCmdRequestAiTask        = "requestAiTask"        //AiAgent→控制器 拉取任务
	AiCmdFetchTrafficBatch    = "fetchTrafficBatch"    //AiAgent→控制器 拉取下一批被动流量
	AiCmdSubmitAiResult       = "submitAiResult"       //AiAgent→控制器 提交工作流结果
	AiCmdUpdateAiTaskProgress = "updateAiTaskProgress" //AiAgent→控制器 上报工作流进度
)

// 用户交互指令（2026-09-04 新增）
const (
	AiCmdSendUserHint = "sendUserHint" // Controller → Agent：用户发送引导提示
	// AiCmdGetSessionStats Controller → Agent：请求会话统计快照（2026-09-14）
	// GUI 历史任务聊天框的统计按钮 → 控制器转发 → AiAgent 计算并回 AiCmdSessionStats。
	// 活跃会话与"已结束但保留上下文"的会话都能出统计（任务结束后仍可查看）。
	AiCmdGetSessionStats = "getAiSessionStats"
	// AiCmdSessionStats Agent → Controller → GUI：会话统计快照（2026-09-14）
	AiCmdSessionStats = "aiSessionStats"
	// AiCmdResumeAck Agent → Controller：启用续聊的结果回执（2026-09-14）
	// 控制器在"启用续聊"时会把会话状态置回 running；若 AiAgent 侧上下文已释放（节点重启/
	// 超出保留上限）则启用其实失败，必须由本回执把状态纠正回原终态，避免任务列表长期显示"执行中"。
	AiCmdResumeAck = "resumeAiTaskAck"
	// AiCmdResumeTask Controller → Agent：启用会话续聊（2026-09-14）
	// 会话结束后 GUI 点「启用继续对话」→ 控制器转发 → AiAgent 把保留上下文的会话标记为可续聊
	// （同时把会话状态置回 running，GUI 可继续输入）。
	AiCmdResumeTask = "resumeAiTask"
)

// 用户交互指令（2026-09-05 新增）
const (
	AiCmdSandboxMode = "aiSandboxMode" // Controller → Agent：切换会话沙盒权限
	// AiCmdReasoningMode Controller → Agent：切换会话「显示思考过程」（2026-09-16 新增）。
	// 只影响**界面是否推送思考增量**，不改模型推理行为与正式回答推送。
	AiCmdReasoningMode = "aiReasoningMode"
	AiCmdSetModel      = "aiSetModel"   // Controller → Agent：切换会话服务商组/模型
	AiCmdStreamCtrl    = "aiStreamCtrl" // Controller → Agent：开关会话流式输出推送（GUI 选中该任务才开，省 TCP 带宽）
	// AiCmdChangeLanguage Controller → Agent：切换界面/日志语言（2026-09-18 新增）。
	// 载荷与控制器/扫描节点一致：`{CommandA:"ProcessedTraffic", Data:"<语言代码>"}`，
	// 语言代码即 GUI 下发的 cn / en（后续语言放 AiConfig/<code>-ai.json 即生效）。
	AiCmdChangeLanguage = "ChangeLanguage"
	// AiCmdGetLanguage Agent → Controller：注册成功后查询控制器当前语言（2026-09-22 新增，见 CLAUDE.md 3.266）。
	// 为什么需要：本端可能比 GUI 后连上来（或控制器重启后才连上），那时"用户切语言"的广播已经过去，
	// 只能自己在注册后查一次，避免日志语言与界面/控制器长期不一致。
	AiCmdGetLanguage = "GetLanguage"
	// AiCmdLanguageInfo Controller → Agent：回报控制器当前语言（本端只在与本地保存的不一致时才切换）
	AiCmdLanguageInfo = "LanguageInfo"
)

// 模型切换回执（2026-09-15 新增，Agent → Controller → GUI）
//
// 为什么需要：此前 aiSetModel 由控制器**同步**回 `model_switch_sent`（只表示"已转发"），
// AiAgent 侧真正的解析结果（组/模型是否存在、是否装配成功）只打在 AiAgent 控制台，
// **GUI 永远显示成功**。用户切换后以为生效，实际会话仍在用旧服务商，只能翻 AiAgent 日志排查。
// 现在 AiAgent 把真实结果回执上来，控制器转发给发起 GUI，GUI 失败时提示并回滚下拉显示。
const AiCmdSetModelAck = "aiSetModelAck"

// AiModelSwitchAck 模型切换结果回执
// 与控制器 config.AiModelSwitchAck 镜像逐字一致。
type AiModelSwitchAck struct {
	SessionId    string `json:"sessionId"`
	Ok           bool   `json:"ok"`
	ProviderName string `json:"providerName,omitempty"` // 实际生效的服务商组名（Ok=true 时）
	ModelName    string `json:"modelName,omitempty"`    // 实际生效的模型名（Ok=true 时）
	Reason       string `json:"reason,omitempty"`       // 失败原因（Ok=false 时，面向用户的中文）
}

// 任务清理指令（2026-09-10 新增，与控制器 config.AiCmdDeleteTaskClean 镜像逐字一致）
const (
	AiCmdDeleteTaskClean = "DeleteTaskClean" // Controller → Agent：任务已被永久删除（载荷 {TaskIde}）
)

// AiStreamCtrlRequest 会话流式输出开关（GUI → Controller → Agent，2026-09-05 新增）
// 与控制器 config.AiStreamCtrlRequest 镜像逐字一致。
// GUI 选中某历史任务时 Enabled=true（AiAgent 开始把 LLM 增量推给该会话）；
// 切换/关闭时 Enabled=false（停止推送）；任务结束会话销毁自然停止。
type AiStreamCtrlRequest struct {
	SessionId string `json:"sessionId"`
	Enabled   bool   `json:"enabled"`
}

// AiSandboxModeRequest 会话沙盒权限切换请求（GUI → Controller → Agent，2026-09-05 新增）
// 与控制器 config.AiSandboxModeRequest 镜像逐字一致。
// Mode 取值：full=完全访问（危险动作自动放行留痕）/ safe=安全模式（强制危险动作确认）/
// readonly=只读模式（拒绝非只读工具）。
type AiSandboxModeRequest struct {
	SessionId string `json:"sessionId"`
	Mode      string `json:"mode"`
}

// AiReasoningModeRequest 会话「显示思考过程」切换请求（GUI → Controller → Agent，2026-09-16）。
// Command2 = AiCmdReasoningMode；与控制器 config.AiReasoningModeRequest 镜像逐字一致。
//
// Enabled 语义：true=推送思考增量到界面（默认）；false=不推送（用户只想看结论、不想被大段思考刷屏）。
// 用指针是为了区分"未传"与"显式 false"——省略该字段时按"保持当前"处理，避免误关。
type AiReasoningModeRequest struct {
	SessionId string `json:"sessionId"` // 目标会话
	Enabled   *bool  `json:"enabled"`   // nil=不改（保持现状）；true/false=显式设置
}

// AiModelSwitchRequest 会话级模型切换请求（GUI → Controller → Agent，2026-09-05 新增）
// 与控制器 config.AiModelSwitchRequest 镜像逐字一致。仅影响指定会话。
type AiModelSwitchRequest struct {
	SessionId    string `json:"sessionId"`
	ProviderName string `json:"providerName"`
	ModelName    string `json:"modelName"`
}
