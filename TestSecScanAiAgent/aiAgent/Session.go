package aiAgent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// Session —— 单个 AI 任务的会话状态
// ============================================================================
// 生命周期：Manager.RunTask 创建 → Agent 主循环消费 → 任务结束 release()。
// 职责：
//   - 持有任务负载、取消 context、消息历史、步骤轨迹；
//   - 过程事件发送（SendProgress：自动递增 Seq、附时间戳）；
//   - 危险动作确认等待（AwaitConfirm：注册等待 chan，Manager.ResolveConfirm 唤醒）；
//   - 上下文裁剪（TrimMessages：步数过多时压缩早期观察结果防 token 爆炸）。
// ============================================================================

// Session AI 任务会话
type Session struct {
	mu sync.Mutex // 保护 Messages/StepTrace/confirmWaiters

	Task    conf.AiPentestTask // 任务负载（含目标白名单/漏洞明细）
	Ctx     context.Context    // 取消链（超时/用户终止）
	Cancel  context.CancelFunc // 触发取消
	Browser *BrowserSession    // 任务专属浏览器会话（懒创建）
	// Config 任务开始时的配置快照。Browser / Agent（轮数、超时、预算）/ 审计等**非服务商**配置段
	// 在会话生命周期内保持不变——配置热更新只影响新任务（避免任务中途改变行为）。
	//
	// 例外（2026-09-15）：**服务商配置立即生效**。用户在 GUI「AI 设置」改了服务商后，
	// 运行中的会话必须在下一次 LLM 请求就用上新服务商（此前被快照锁死，用户改了不生效，
	// 只能重启任务）。默认 Provider 与可选服务商组改由 liveConfig 实时读取，
	// 见 EffectiveProvider() / SetModelOverride()。
	Config     conf.AiConfig
	Tools      []*Tool     // 可用工具注册表（按 Skill 过滤后）
	LLM        *llmClient  // LLM 客户端
	TokenUsage int         // 累计 token 消耗
	Finished   bool        // 是否已结束（防重复 finish/重复发结果）
	FinishMsg  chatMessage // finish 工具的入参（解析后的最终结论）

	Messages  []chatMessage    // 对话历史（含工具调用轮次）
	StepTrace []map[string]any // 步骤轨迹（写入 StepsJson，供 GUI 回放/审计）

	// HTTP 交互快照（报告重放联动，2026-08-29）：http_request 工具每次成功请求记录一条，
	// 随结果 HttpExchanges 上报 + StepsJson 包装对象冗余；上限 maxHttpExchanges 防滥用
	HttpExchanges []conf.AiHttpExchange

	// 代码审计粗筛发现（2026-08-29 五期）：Agent 循环前由 runAuditScan 产出，
	// AI 经 audit_findings 工具逐条回写 Status/AiNote，随结果上报
	AuditFindings []conf.AiAuditFinding

	confirmers map[string]chan bool // PendingActionId → 裁决结果 chan（true=允许）

	// ── 变更前确认（2026-12-27）──
	// planners PendingActionId → 方案选择结果 chan（-1=全部否决，>=0=选中方案下标）
	planners map[string]chan int
	// planGrants 用户选定方案后剩余的"变更类动作放行额度"（由 mu 保护）：
	// 选定一次方案放行 planGrantPerChoice 个变更类动作，用完或切换模式后清零。
	planGrants int
	// planRuleInjected 本轮已把「变更前确认」的行为规则注入过模型上下文（切走模式时重置）
	planRuleInjected bool

	// reportedVulnNames 本会话已成功上报（report_vuln）的漏洞名集合（2026-09-13，由 mu 保护）。
	// 用途：会话收尾对账时避免重复补报，并判断"发现过但没上报"的缺口。
	reportedVulnNames map[string]bool

	// reportedVulns 本会话已成功上报的漏洞**完整负载**（2026-09-16 新增，由 mu 保护）。
	//
	// 为什么单靠 reportedVulnNames 不够（用户实测反馈）：任务报告里"出现过 report_vuln，
	// 但报告里完全没有该漏洞的 HTTP 请求/响应数据"——名字集合只够做去重，
	// 报文（Request/Response）在 `oobSendRequest` 之后就被丢掉了，报告无从引用。
	// 现在把负载存下来，供报告生成**确定性附录**（含 ```http 代码块的可复现报文）。
	//
	// 上限 reportedVulnRecordMax 条：报告是给人读的，几十条报文已足够；
	// 超出只丢弃**最早**的记录（保留最近上报的，与"最后怎么验证成的"关注点一致），
	// 且被丢弃的条目在附录里会以计数说明，不静默丢失。
	reportedVulns []conf.AiFindingReport
	// reconcileDone 收尾对账是否已执行（2026-09-14，由 mu 保护）。
	// 对账可能由 finish 或失败/终止收尾路径触发，保证同一会话最多执行一次。
	reconcileDone bool

	// 推理台账 + 观察日志（2026-12-19 新增，见 ledger.go / ledger_observe.go；由 mu 懒加载保护，
	// 各自内部另有一把锁，读写不必持有 s.mu）。
	ledger       *reasoningLedger  // 假设 / 事实 / 覆盖，随 StepsJson 导出
	observations *observationLog   // 工具完整输出环形日志，证据核验的唯一事实来源
	curStep      int               // 主循环当前轮次（每轮刷新；台账与观察日志用它标记时间线）
	loops        *loopGuard        // 循环/停滞检测器（见 loopguard.go）
	ctxUsage     []map[string]any  // 每次 LLM 调用的上下文用量遥测（见 spill.go；随 StepsJson 导出）
	skillDocs    map[string]string // 技能索引模式下的技能全文（见 envelope.go；load_skill 取用）
	outcome      *outcomeCounter   // 结果卡计数器（见 telemetry.go；随 StepsJSON 的 outcome 键导出）
	// 二期增强：提示词 + 技能工具白名单（2026-08-28）
	PromptContent string   // 用户选择的提示词组正文（注入到 SystemMessage）
	SkillTools    []string // 技能工具白名单（空=全部工具可用）

	// 禁止技能检查器（2026-09-03 新增，aiFun.AiTaskReceiver 注入）：
	// workflow 任务由 AiTaskPayload.BannedSkills 驱动，pentest 任务传 nil。
	// 每次工具调用前先过此检查器，命中则拦截并告知 AI 换安全路径。
	ToolBlockChecker func(toolName, llmReason string) (blocked bool, reason string)

	// learnedWriteLinks 本会话从"看过的页面响应"里学到的写操作链接（2026-09-21 新增，由 mu 保护）。
	// key = scanfilter.NormalizeLink(链接)，value = 原始链接 + 命中规则（用于日志与提示词）。
	//
	// 用途：页面上的"清除/删除/编辑"按钮链接往往不在 AI 的请求里出现过，只靠 URL 规则发现不了；
	// 从响应 HTML 枚举出来记住后，后续对相似链接的请求一律拦下（见 ScanFilter.go 的
	// LearnWriteLinksFromBody / LearnedLinkBlocked）。
	learnedWriteLinks map[string]string

	// 流量拦截监控（2027-01-01，见 traffic_guard.go）：本会话请求流水（环形 trafficLogMax 条）、
	// 已批准的请求指纹（同会话相同请求不再重复问）、LLM 审查器结论缓存（同调用只审一次）。由 mu 保护。
	trafficLog      []trafficEntry
	trafficSeq      int
	trafficApproved map[string]bool
	judgeCache      map[string]llmJudgeVerdict
	browserReqSeq   map[string]int // 浏览器 CDP RequestID → 流水序号（回填状态码用）
	trafficBuf      []trafficEntry  // 待推送 GUI 的流水批次缓冲（2027-01-02，见 trafficEmitLocked）
	trafficTimer    *time.Timer     // 批量推送的延时器（nil = 没有待推的）

	// 会话沙盒权限（2026-09-05 新增，GUI 交互引导切换，运行时可变）：
	// full=完全访问（危险动作自动放行留痕）/ safe=安全模式（强制危险动作确认）/
	// readonly=只读模式（拒绝非只读工具）；空=未设置，跟随全局 Agent.DangerConfirm。
	// 由 mu 保护，经 Manager.SetSessionSandbox 运行时修改，下一个工具调用即生效。
	// 读写统一走 SandboxMode()/SetSandboxMode() 方法。
	sandboxPerm string

	// 会话级模型覆盖（2026-09-05 新增，GUI 交互引导切换，仅本会话生效）：
	// 由 ProviderGroups 组+模型组装；nil=使用默认 Provider。读写走 SetModelOverride/EffectiveProvider。
	// 2026-09-15：同时记下用户选中的 (组名, 模型名)，使覆盖能**按实时配置重新解析**——
	// 用户在「AI 设置」里把某个组的协议格式（format）或 baseUrl 改掉后，已切到该组的运行中会话
	// 下一次请求就用上新协议，而不是继续用切换那一刻克隆下来的旧副本（见 EffectiveProvider）。
	modelOverride    *conf.AiProviderConfig
	modelOverrideKey modelOverrideRef

	// liveConfig 读取"当前最新生效的 AI 配置"（2026-09-15 新增，由 Manager.RunTask 注入
	// Manager.GetConfig）。用途：默认 Provider 与可选服务商组**跟随配置热更新**立即生效，
	// 不被创建时的快照锁死（见 Config 字段注释）。nil = 只用快照（单测直接构造 Session 的场景）。
	// 约束：只读取，不落任何状态；实现方返回**副本**，不得在持有会话锁时调用（避免锁序反转）。
	liveConfig func() conf.AiConfig

	// liveConfigReady 报告"控制器是否已下发过 AI 配置"（2026-09-15 新增，由 Manager.RunTask 注入）。
	//
	// 为什么需要它：Manager.cfg 在首次 SetAiConfig 之前是**零值**，此时 liveConfig 返回的是
	// "字段全 0 的配置"。仅凭字段值无法区分两种情形——
	//   (a) 配置还没下发 → 应回落创建时快照；
	//   (b) 用户就是要把某个开关显式设成 0/false → 应采纳实时值。
	// 此前用"四个数值字段是否全 0"充当判据（见 realtimeAgentConfig），于是用户把运行限制四项
	// 全设为 0（语义是"不限制/用默认"）时**整份实时配置被静默忽略**——也包括同属实时口径的
	// DefaultSandbox / UnattendedPolicy 等字符串开关（用户反馈"改了配置保存，运行中会话不生效"
	// 的一个残余成因）。现在改以"是否下发过"为准，配置内容不再参与可用性判定。
	// nil = 视为已就绪（单测直接注入 liveConfig 的场景，保持既有行为）。
	liveConfigReady func() bool

	// LLM 连续失败计数（2026-09-15 新增，由 mu 保护）：服务商不可用 / 持续限流时，
	// 此前失败只进 AiAgent 控制台日志，GUI 上"一直没数据"而用户无从判断。
	// 达到 llmFailAbortStreak 即上报错误事件并终止会话（见 llm_failure.go）。
	llmFailStreak  int    // 连续失败次数（成功即清零）
	llmFailTotal   int    // 本会话累计失败次数（不清零，报告用）
	llmLastErrText string // 最近一次失败原因
	llmAbortMsg    string // 非空 = 已判定"服务商持续失败"，要求主循环/子阶段尽快收尾
	llmPhase       string // 当前阶段名（代码审计自动验证/AI 渗透验证…），供错误文案定位卡点

	// 流式输出推送开关（2026-09-05 新增，GUI 选中该任务才开）：
	// true=把 LLM 文本增量推 thought_delta 事件（实时打字机），false=静默（省 TCP 带宽）。
	// 任务结束随会话销毁自然停止。
	streamEnabled atomic.Bool

	// stopRequested 用户已请求停止（2026-09-16，优雅停止的第一阶段）。
	//
	// 为什么需要它：`Cancel()` 是**硬取消**——会把在途的 LLM/工具 HTTP 请求直接掐断，
	// 于是 chatLLM 返回 `context canceled`，被错误地归类成"LLM 调用失败"并附上
	// "请检查服务商配置"的误导提示（用户实测：点停止后报的就是这条）。
	// 现在第一次点停止只**置位本标志**，循环在**步骤边界**退出并如实上报 `stopped`；
	// 在途请求得以跑完（其响应/观测仍然保留）。再次点击才 `Cancel()` 强制中断。
	stopRequested atomic.Bool

	// reasoningEnabled 会话级「显示思考过程」开关（2026-09-16，GUI 发送按钮左侧的推理开关）。
	//
	// 语义：**只控制"思考增量要不要推到界面"**，不影响正式回答的推送与解析。
	// 关掉它的场景：用户只想看结论、不想被大段思考刷屏（也顺带省 TCP 带宽）。
	//
	// 默认**开启**（用户要求）。注意 atomic.Bool 的零值是 false，故必须在 newSession 里显式置 true，
	// 否则"默认开启"会变成"默认关闭"——这类"零值语义与产品默认相反"的字段最容易踩。
	reasoningEnabled atomic.Bool

	seq atomic.Int64 // 过程事件序号（会话内自增）

	// ── 会话续聊（2026-09-14 新增，GUI「历史任务」结束态继续对话）──
	// ManualMode 人工续聊模式：会话已被用户重新启用，本轮起**不受最大轮数限制**
	// （仍受会话总超时与 token 预算约束），且再次进入循环时不重放开场（系统提示/爬取/浏览器预热）。
	ManualMode bool
	// turnRunning 当前是否有一轮 Agent 循环在跑（由 mu 保护）：用于区分"已启用但空闲"与"运行中"，
	// 空闲时收到提示 → 启动新的一轮；运行中收到提示 → 入队由循环内注入。
	turnRunning bool
	// pendingHints 运行中收到的用户引导提示队列（循环每轮开始前注入为 user 消息）。
	pendingHints []string
	// tokenBase 续聊起点的已用 token 基数：人工续聊按"新预算"计算，
	// 避免上一轮已耗尽预算导致刚续聊就被熔断（见 Agent.go 的预算判定）。
	tokenBase int
	// armed 用户已点「启用继续对话」（2026-09-14，由 mu 保护）：
	// 结束态会话仅在 armed 后接收提示，未启用时给出明确提示而不是静默丢弃。
	armed bool
	// lastTurnMeltedOnBudget 上一轮是因"token 预算熔断"结束的（2026-09-15，由 mu 保护）。
	//
	// 用途：这种情况下本轮的预算窗口已彻底用尽，而 GrantFreshBudget 只在用户**显式**点
	// 「启用继续对话」时重置。若用户接着直接发消息（GUI 的 armed 状态仍是上一次的 true，
	// 不会再次点启用），会话每次都被同一个上限立刻熔断 → 表现为"启用了、发消息也没反应、
	// 会话一直不动"。故在"因预算熔断结束"后，下一次人工投递提示时重开一个预算窗口。
	// 只在熔断后触发一次（消费即清），不会演变成"每发一条提示白送一份预算"（见 GrantFreshBudget）。
	lastTurnMeltedOnBudget bool
}

// newSession 创建会话（ctx 带超时与取消链）
// availableTools：全量工具注册表（内部按任务 SkillToolNames 白名单二次过滤，finish 永远保留）
// promptContent：用户选择的提示词组正文（注入 SystemMessage；空=使用默认）
func newSession(task conf.AiPentestTask, cfg conf.AiConfig, availableTools []*Tool, promptContent string) *Session {
	timeout := time.Duration(cfg.Agent.TotalTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = defaultTurnTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)

	tools := availableTools
	if tools == nil {
		tools = buildToolRegistry() // 无传入时用全量
	}
	// 技能工具白名单过滤（2026-09-01 补齐）：任务下发了 SkillToolNames 时，
	// 注册表只保留白名单内的工具（finish 永远保留，保证任务能正常收尾）
	if len(task.SkillToolNames) > 0 {
		tools = filterToolsByWhitelist(tools, task.SkillToolNames)
	}
	// OOB 能力动态禁用（2026-09-17）：控制器端到端自检未通过（申请不到反连域名 / 解析不到自检域名 /
	// 读不回回连记录）时，任务里带 OobUnavailable 原因，这里把 oob_* 三件套**从注册表移除**——
	// 模型在工具表里看不到，也就不会调用它、更不会拿「未命中」当否定证据。
	// 为什么不止于"在提示词里声明不可用"：实测只声明时模型仍会尝试调用（浪费轮次），
	// 且"工具在表里但不可用"会诱导它把失败当查询问题、绕一圈又回到 OOB 上。
	if strings.TrimSpace(task.OobUnavailable) != "" {
		tools = removeOobTools(tools)
	}

	sess := &Session{
		Task:          task,
		Ctx:           ctx,
		Cancel:        cancel,
		Config:        cfg,
		Tools:         tools,
		LLM:           newLLMClientFor(task.TaskIde),
		PromptContent: promptContent,
		SkillTools:    extractSkillToolNames(tools),
		Messages:      make([]chatMessage, 0),
		StepTrace:     make([]map[string]any, 0),
		confirmers:    make(map[string]chan bool),
		planners:      make(map[string]chan int),
	}
	// 思考过程显示**默认开启**（用户要求）。atomic.Bool 零值是 false，
	// 必须在这里显式置 true——否则"默认开启"会静默变成"默认关闭"。
	// （streamEnabled 恰好相反：默认关，由 GUI 选中会话时才打开。）
	sess.reasoningEnabled.Store(true)
	// 任务级页面编码（2026-10-11）：会话建立即登记，必须早于**任何一次**工具调用 ——
	// 工具层的出站编码与入站解码都从这份登记里取（见 AiTaskCharset.go）。
	sess.registerTaskCharset()
	return sess
}

// filterToolsByWhitelist 按任务 SkillToolNames 白名单过滤工具注册表
// finish 工具始终保留（白名单遗漏 finish 时任务将无法收尾）；审计工具仅在白名单点名时保留。
func filterToolsByWhitelist(tools []*Tool, whitelist []string) []*Tool {
	allowed := make(map[string]struct{}, len(whitelist))
	for _, n := range whitelist {
		if n = strings.TrimSpace(n); n != "" {
			allowed[n] = struct{}{}
		}
	}
	allowed["finish"] = struct{}{} // 收尾工具永远可用
	// traffic_log 是流量拦截监控的只读出口（2027-01-01）：模型回答"刚才发了哪些请求、哪些被拦"要用，
	// 内置技能库不含该工具名——不强制保留就会被白名单裁掉。只在 hardening.trafficGuard 开启时注册。
	allowed["traffic_log"] = struct{}{}
	// report_vuln 是「AI 新发现漏洞 → 本任务扫描结果库」的唯一写入通道，与 finish 同属任务收尾必需能力：
	// 技能白名单由各技能绑定的工具并集生成（控制器 aiCollectSkillTools），而内置技能均早于本工具存在、
	// 不含该工具名——若不强制保留，任何启用技能的任务都会把它过滤掉，AI 在工具表里看不到它，
	// 只能把新发现留在报告文本里（表现为「AI 验证时发现新漏洞，扫描结果里没有」，2026-09-12 根因修复）。
	allowed["report_vuln"] = struct{}{}
	// crawl_site 是任务级 AI 渗透的「入口发现」能力（爬取+接口枚举，只发 GET 只读），
	// 同样是通用收尾/入口能力，内置技能库不含该工具名——不强制保留就会被白名单裁掉，
	// 任务级渗透将退化为只能测用户手选的几个流量包（2026-09-12 与 report_vuln 同批修复）。
	allowed["crawl_site"] = struct{}{}
	// builtin_payloads / builtin_detect 是「调用扫描节点内置检测器」的入口（2026-09-17）：
	// 用户诉求是让 AI 遇到注入/XSS/DNSLog/目录扫描这类漏洞时**优先用节点的内置方法**测
	//（自带按 ScanSeed 分级的 payload 集与按参数位置 query/form/json/formjson 自动替换），
	// 而不是逐个手搓请求。与 report_vuln / crawl_site 同理：内置技能库不含这两个工具名，
	// 不强制保留就会被白名单裁掉 → AI 根本看不到（表现为"功能做了但用不上"）。
	// 刻意不做"seed 定点迁移"：强制保留对所有既有部署**立即生效**，不依赖用户技能库配置。
	allowed["builtin_payloads"] = struct{}{}
	allowed["builtin_detect"] = struct{}{}
	// run_temp_poc 是「AI 自定义 POC（yaml/go）派节点执行、不落库」的入口（2026-09-20）：
	// 同 builtin_* 的理由——内置技能库的工具绑定里不会有它，不强制保留就被白名单裁掉，
	// AI 看不到也就用不上（表现为"技能里写了怎么生成模板，实际调不到工具"）。
	allowed["run_temp_poc"] = struct{}{}
	// batch_request（批量请求，2026-09-17 新增）同理：用户要求"AI 需要多次不同 payload 请求时用这个工具"，
	// 而内置技能库的工具绑定里不会有它 —— 不强制保留就被白名单裁掉，模型看不到也就用不上。
	allowed["batch_request"] = struct{}{}
	// ledger（推理台账，2026-12-19）同理：内置技能库的工具绑定里不会有它，不强制保留就会被
	// 白名单裁掉；它是纯会话内记录（不触碰目标），与 report_vuln 同属收尾必需能力。
	allowed["ledger"] = struct{}{}
	// search_output（观察日志按需取回，2026-12-19）同理：纯会话内读取，不触碰目标。
	allowed["search_output"] = struct{}{}
	// load_skill（技能按需加载，2026-12-19）同理：纯会话内读取。
	allowed["load_skill"] = struct{}{}
	allowed["network_access"] = struct{}{}   // 范围申请（R4）：不发请求，同样强制保留
	allowed["knowledge_lookup"] = struct{}{} // 内嵌 CWE/WSTG 查询（第三轮 T4）：只读不联网
	for _, n := range []string{"traffic_surface", "traffic_identity_diff", "traffic_signals"} {
		allowed[n] = struct{}{} // 被动流量分析（R3）：只读不发请求
	}
	// 外部工具（2026-09-19 新增）一律保留：技能库是**出厂内置**的静态清单，不可能预知用户后来
	// 经 GUI 下发了哪些外部工具；按名字逐个放行等于"用户下发完发现 AI 用不了"。
	// 外部工具本身已通过控制器签名验证（无签名不加载），放开白名单不降低安全门槛。
	for _, t := range tools {
		if t.External {
			allowed[t.Name] = struct{}{}
		}
	}
	// 浏览器操控是一整套模式（3.41「优先使用浏览器操控请求」，提示词要求 AI 用
	// browser_navigate / browser_new_tab / browser_get_text / browser_screenshot 等协同完成任务）。
	// 各内置技能只绑定了其中一部分（多数不含 browser_new_tab / list_tabs / switch_tab / close_tab），
	// 按名称逐个强制保留极易漏项——实测 browser_new_tab 被裁掉后 AI 无法新建标签页，
	// 一旦某个页面加载卡死（如 ping 类接口执行长命令）就困在单个标签页里、后续浏览器调用
	// 全部超时（2026-09-13 用户实测「browser 总是失败」的诱因之一）。
	// 规则：白名单里出现任一 browser_* 工具，就保留**全部** browser_* 工具（含未来新增的）。
	hasBrowserTool := false
	for n := range allowed {
		if strings.HasPrefix(n, "browser_") {
			hasBrowserTool = true
			break
		}
	}
	if hasBrowserTool {
		for _, t := range tools {
			if strings.HasPrefix(t.Name, "browser_") {
				allowed[t.Name] = struct{}{}
			}
		}
	}

	out := make([]*Tool, 0, len(tools))
	for _, t := range tools {
		if _, ok := allowed[t.Name]; ok {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return tools // 白名单全部失效时退回全量（防御性兜底，避免空工具集死循环）
	}
	return out
}

// unattendedPolicy 无人值守策略（deny/allow/skip；配置异常或为空回退 deny 最保守）
//
// 2026-09-15：改走**实时配置**（与 MaxSteps / token 预算口径一致）。此前读创建时快照，
// 用户在「设置 → 代理运行限制」把无人值守策略从 deny 改成 allow 后，运行中的会话仍按旧值拒绝，
// 表现为"改了配置保存，这个会话不生效"。
func (s *Session) unattendedPolicy() string {
	switch strings.ToLower(strings.TrimSpace(s.realtimeAgentConfig().UnattendedPolicy)) {
	case "allow":
		return "allow"
	case "skip":
		return "skip"
	default:
		return "deny"
	}
}

// confirmWaitSeconds 人工确认等待超时秒数（配置 confirmTimeoutSec，默认/异常回退 120）
//
// 2026-09-15：同 unattendedPolicy 改为实时配置——用户调大确认超时后，运行中的会话下一次
// 危险动作确认弹窗即按新超时等待，不必重跑任务。
func (s *Session) confirmWaitSeconds() int {
	if v := s.realtimeAgentConfig().ConfirmTimeoutSec; v > 0 {
		return v
	}
	return confirmTimeoutSec
}

// extractSkillToolNames 从工具列表提取工具名集合（供 Agent 校验模型调的名称是否在白名单）
func extractSkillToolNames(tools []*Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

// currentConfig 读取会话配置快照
func (s *Session) currentConfig() conf.AiConfig {
	return s.Config
}

// defaultTurnTimeout 单阶段/单轮缺省超时（秒值 0/未配置时的回落）。
// 与控制器 ai.agent.totalTimeoutSec 的默认值（3600s = 60 分钟）保持一致：
// 此处**不再硬编码 15 分钟** —— 15 分钟曾被审计阶段（实测 14m55s）吃光，导致 ReAct 循环一轮不跑。
const defaultTurnTimeout = 60 * time.Minute

// RefreshTurnDeadline 在**阶段边界**为会话换一个新的 ctx 时间窗（时长取 TotalTimeoutSec，缺省 60 分钟）。
//
// 背景（真机实测的功能性缺陷）：**代码审计粗筛 + 自动 POC 验证**与随后的 **ReAct 渗透循环**
// 共用同一个会话 ctx，而 `totalTimeoutSec` 默认只有 3600s（60 分钟）。实测自动验证阶段耗时
// **14m55s**，等 ReAct 循环开始时 ctx 恰好到期 → 循环**一轮都没跑**就报"任务总超时"。
// 用户侧表现为：会话过程里**只有 info 提示，完全看不到 thought / action / observation /
// 工具调用 / report_vuln**（那些事件只由 ReAct 循环产生，而循环从未进入）。
//
// 为什么换新窗是对的：`TotalTimeoutSec` 的既有语义本就是"**单轮/单阶段**"预算
// ——见 `Manager.timeoutOf`（"会话单轮的 ctx 超时，沿用任务 TotalTimeoutSec"）与
// `ArmForResume`（每轮续聊都给一份新 ctx）。审计与渗透是两个独立阶段，各自应有一份预算。
//
// 与 ArmForResume 的区别：本方法**只换 ctx**，不触碰人工续聊状态（ManualMode / tokenBase / armed）。
// 旧 ctx 显式取消（与 ArmForResume 同一处理），避免泄漏。
func (s *Session) RefreshTurnDeadline() {
	timeout := time.Duration(s.realtimeAgentConfig().TotalTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = defaultTurnTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.mu.Lock()
	oldCancel := s.Cancel
	s.Ctx = ctx
	s.Cancel = cancel
	s.mu.Unlock()
	if oldCancel != nil {
		oldCancel()
	}
	s.LogInfo(conf.LogOption{LangKey: "ai.Session-01"}, "", timeout, s.Task.SessionId)
}

// addToken 累计 token 消耗
func (s *Session) addToken(n int) {
	s.mu.Lock()
	s.TokenUsage += n
	s.mu.Unlock()
}

// defaultTokenBudget 单任务 token 预算默认值（配置 maxTokensPerTask 未设置/为负时生效）。
//
// 2026-09-16 由 200000 提到 5000w（50000000）：用户实测反馈"200000 太小了"——
// 一轮带工具调用的渗透/审计很容易吃掉十几万 token，20 万会在正常任务中途就熔断。
const defaultTokenBudget = 50000000

// tokenUnlimited maxTokensPerTask == 0 的语义：**不限制**（不做 token 熔断）。
//
// 为什么 0 表示不限制（2026-09-16 语义修正）：
//   - 用户直觉与既有约定都指向"0 = 不限制"。同页的审计轮数等字段注释就写着
//     "0 = 不限制；>0 = 该值；<0 = 沿用"，用户按同一心智把 token 预算设为 0；
//   - 而旧实现把 0 当"用默认 200000" → 用户设 0 保存后界面又显示 200000，
//     现象即"设置为 0 过一会变成 200000"（用户反馈原文）。**语义与直觉相反且不可见**。
//
// 代价（有意接受，须知悉）：0 会关掉这道**成本闸门**。仍有的兜底是**单轮/单阶段超时**
// （TotalTimeoutSec，0 时回落 defaultTurnTimeout 60 分钟）——不会真正无限跑。
// 如需限制成本，请填明确数值（如 5000w）。
const tokenUnlimited = 0

// tokenBudget 本任务生效的 token 预算上限。
// 返回 0 = **不限制**（调用方必须先判 `budget > 0` 再比较，见 Agent.go 的熔断判定）。
//
// 取值语义（2026-09-16 修正，与同页其它运行限制统一）：
//
//	>0 = 该上限；0 = 不限制；<0 = 引擎默认 defaultTokenBudget
//
// 2026-09-15 修复（用户实测）：此前只读 `s.Config.Agent.MaxTokensPerTask`（会话创建时的**快照**），
// 于是会话因预算熔断后，用户在「AI 渗透代理 → 设置」把预算调大、重新启用会话继续对话，
// **仍会被同一个旧上限立刻再次熔断**（现象：启用后发消息没有任何进展、会话也不结束）。
// 现在改为**实时配置优先**（与 EffectiveProvider 的"非服务商配置也可热更新"口径一致，
// 见 manager_resume.go 的 liveConfig）：用户可以调大预算后直接续聊，无需重跑任务。
//
// 2026-09-15 收敛实现：统一经 realtimeAgentConfig 取值，不再自行读 liveConfig——后者会绕过
// liveConfigReady 判据（配置未下发时拿到零值），且与 realtimeAgentConfig 的取舍口径重复。
func (s *Session) tokenBudget() int {
	// ① 实时配置已下发：以用户显式设置为准（含 0=不限制）
	if s.liveConfig != nil && (s.liveConfigReady == nil || s.liveConfigReady()) {
		switch v := s.liveConfig().Agent.MaxTokensPerTask; {
		case v > 0:
			return v
		case v < 0:
			return defaultTokenBudget
		default:
			return tokenUnlimited
		}
	}
	// ② 配置尚未下发：回落创建时快照。
	// **刻意不把"配置缺失"解释成"不限制"**——那等于在配置下发链路出问题时静默关掉成本闸门，
	// 而这不是用户的显式选择（与 Manager 里"零值不覆盖快照"的取舍同源）。
	if v := s.Config.Agent.MaxTokensPerTask; v > 0 {
		return v
	}
	return defaultTokenBudget
}

// tokenBudgetText 预算的可读文本（事件流/日志用）：0 显示"不限制"而不是"0"。
// 否则用户会看到"本轮 token 预算 0"这种自相矛盾的提示。
func tokenBudgetText(budget int) string {
	if budget <= 0 {
		return "不限制"
	}
	return strconv.Itoa(budget)
}

// budgetExceeded token 预算是否已超限（是否该熔断本会话）。
//
// **独立成函数是为了让"0 = 不限制"这条语义可被单测直接打到生产判定**。
// 此前判定内联在 Agent.go 的循环里，测试只能自己照抄一遍 `budget > 0 && used > budget`
// ——那种"测试里复述逻辑"的写法，把生产代码改坏（例如去掉 budget > 0）测试照样绿，
// 本轮负向验证时就实测到了这一点（去掉守卫后测试仍通过）。
//
// 语义：budget <= 0 = 不限制（永不熔断）。这正是用户把「Token 预算/任务」填 0 的意图，
// 也是与同段 maxSteps/auditMaxSteps 的"0=不限制"约定统一的结果。
// 兜底说明：即使永不熔断，会话仍受单阶段超时（TotalTimeoutSec）约束，不会真正无限跑。
func budgetExceeded(budget, used int) bool {
	return budget > 0 && used > budget
}

// SendProgress 发送过程事件到控制器（自动递增 Seq 与填充时间）。
// 常用形态：**动作来源为空**（= AI 在 ReAct 循环里正常调用工具）。
//
// ⚠️ 本函数有 7 个**位置参数**且全是 string，极易漏填或错位——
// 「审计自动 POC 的动作没有工具名」这个真实缺陷正是因为某个调用点把 tool 传了 ""
// （见 audit_auto_poc.go，2026-09-16 修正）。新增调用点时请对照参数名逐个确认；
// 需要设定动作来源（Kind）时用 SendProgressKind。
func (s *Session) SendProgress(eventType, content, tool, args, url, screenshot, pendingId string) {
	s.SendProgressKind(eventType, content, tool, args, url, screenshot, pendingId, "")
}

// SendProgressKind 与 SendProgress 相同，但额外指定**动作来源**（AiProgressEvent.Kind）。
//
// 为什么单独一个方法而不是给 SendProgress 再加一个位置参数（2026-09-16）：
// 位置参数已经 7 个，再加一个只会让"错位/漏填"更难发现；单独具名方法让"这里有特殊来源"
// 在调用点一眼可见，也把常规路径（kind 为空）与特殊路径分开。
func (s *Session) SendProgressKind(eventType, content, tool, args, url, screenshot, pendingId, kind string) {
	s.sendEvent(conf.AiProgressEvent{
		Type:             eventType,
		Content:          content,
		Tool:             tool,
		Args:             args,
		Url:              url,
		ScreenshotBase64: screenshot,
		PendingActionId:  pendingId,
		Kind:             kind,
	})
}

// SendMilestone 发一条**里程碑埋点**（2026-09-17）——GUI「工作流日志」思维导图的数据源。
//
// 背景（用户诉求）："相当于是在关键的地方加上埋点，然后通过埋点自动构建这个思维图"。
// 此前导图由 GUI 正则解析事件的中文自由文本，文案一改就失效；且一条发现下还挂着
// "构建 POC N 个 → 每条 POC 明细"等中间节点，导图爆炸，而用户只要关键节点。
//
// 约定（常量见 confType/AiType.go 的 AiMs*）：
//   - eventType 事件级别（AiEventInfo / AiEventError——失败面大的汇总必须仍走 error 红色）；
//   - kind      里程碑名（AiMs*，**必须 ms. 前缀**，GUI 按前缀判定）；
//   - ref       关联身份（发现级 Id 如 f-0001；空 = 阶段/会话级埋点）；
//   - payload   埋点载荷（内部 json.Marshal；序列化失败退化为"只有 Content"，
//     绝不因为一条载荷而丢掉埋点本身）；
//   - content   仍要写**给人看的一句话**——会话过程页签展示的是它，不是载荷。
func (s *Session) SendMilestone(eventType, kind, content, ref string, payload map[string]any) {
	if !strings.HasPrefix(kind, conf.AiMsPrefix) {
		// 前缀写错只会让 GUI 认不出这条埋点（表现为导图缺分支，且不报错），故留一条日志。
		s.LogInfo(conf.LogOption{LangKey: "ai.Session-02"}, "", conf.AiMsPrefix, kind)
	}
	args := ""
	if len(payload) > 0 {
		if b, err := json.Marshal(payload); err == nil {
			args = string(b)
		} else {
			s.LogInfo(conf.LogOption{LangKey: "ai.Session-03"}, "", kind, err)
		}
	}
	s.sendEvent(conf.AiProgressEvent{
		Type:    eventType,
		Content: content,
		Kind:    kind,
		Ref:     ref,
		Args:    args,
	})
}

// sendEvent 填充会话级字段（SessionId/TaskIde/VulnHash/Seq/时间）并发出。
// 三个入口（SendProgressKind / SendProgressRef / SendMilestone）共用，
// 避免"某个入口忘了填 Seq 或 CreateTime"这类静默不一致。
func (s *Session) sendEvent(event conf.AiProgressEvent) {
	event.SessionId = s.Task.SessionId
	event.TaskIde = s.Task.TaskIde
	event.VulnHash = s.Task.VulnHash
	event.Seq = int(s.seq.Add(1))
	if event.CreateTime == "" {
		event.CreateTime = time.Now().Format("2006-01-02 15:04:05")
	}
	if conf.Call.SendTaskEventToController != nil {
		_ = conf.Call.SendTaskEventToController(conf.AiCmdProgress, event)
	}
}

// SendProgressRef 与 SendProgressKind 相同，但额外带上**关联身份**（Ref）。
//
// 存在意义（2026-09-17）：GUI 工作流思维导图按 Ref 把事件挂到对应漏洞分支下。
// 需要 Ref 的两类事件恰好都无法用既有两个入口：
//   - 审计 POC 的 action（要 Kind='audit_poc' **且** Ref）；
//   - POC 结果的 observation（它的 Args 被**完整响应报文**占满，无法再塞结构，只能靠 Ref）。
func (s *Session) SendProgressRef(eventType, content, tool, args, url, kind, ref string) {
	s.sendEvent(conf.AiProgressEvent{
		Type:    eventType,
		Content: content,
		Tool:    tool,
		Args:    args,
		Url:     url,
		Kind:    kind,
		Ref:     ref,
	})
}

// SendAiOutput 上报 AI 实时长文本输出（2026-09-04 新增，交互式聊天用）
// 与 SendProgress 的区别：本通道走 aiOutput 指令落到 ai_conversation 表供 GUI 轮询拉取，
// 而非 process 事件流（事件流有 Seq 限速，会丢历史）。用于"我想说一段话给用户看"等场景。
func (s *Session) SendAiOutput(message string) {
	if message == "" {
		return
	}
	// conf.Call 是结构体值（非指针），只能判字段；SendTcpDataJson 未注入说明 TCP 通道未就绪
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	payload := conf.AiOutputPayload{
		SessionId: s.Task.SessionId,
		Role:      "ai",
		Message:   message,
	}
	_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdAiOutput, "", "", conf.AiCmdAiOutput, payload)
}

// AppendAssistant 追加 assistant 消息进历史
// 2026-09-11 防御：Role 为空时补 "assistant"——空 role 消息进入历史会导致
// 下一轮 LLM 请求被服务商以「messages.N.role 取值无效」HTTP 400 拒绝
func (s *Session) AppendAssistant(msg chatMessage) {
	if msg.Role == "" {
		msg.Role = "assistant"
	}
	s.mu.Lock()
	s.Messages = append(s.Messages, msg)
	s.mu.Unlock()
}

// AppendToolResult 追加工具结果消息（tool 角色）进历史
func (s *Session) AppendToolResult(callID, name, output string) {
	s.mu.Lock()
	s.Messages = append(s.Messages, chatMessage{
		Role:       "tool",
		Content:    truncateText(output, maxObservationBody),
		ToolCallID: callID,
	})
	s.mu.Unlock()

	// 步骤轨迹记录
	s.addStep(map[string]any{
		"step":   "tool_result",
		"tool":   name,
		"call":   callID,
		"output": truncateText(output, 2048),
		"time":   time.Now().Format("15:04:05"),
	})
}

// addStep 追加步骤轨迹
func (s *Session) addStep(step map[string]any) {
	s.mu.Lock()
	s.StepTrace = append(s.StepTrace, step)
	s.mu.Unlock()
}

// StepsJSON 导出步骤轨迹 JSON（2026-08-29 起为包装对象 {"steps":[...],"httpExchanges":[...],"auditFindings":[...]}；
// 历史版本为纯数组，GUI 解析时兼容两种格式）
func (s *Session) StepsJSON() string {
	s.mu.Lock()
	steps := s.StepTrace
	exchanges := s.HttpExchanges
	findings := s.AuditFindings
	s.mu.Unlock()
	export := stepTraceExport{Steps: steps, HttpExchanges: exchanges, AuditFindings: findings}
	// 上下文用量遥测（2026-12-19）：单独成键，不混进步骤轨迹；为空不带（omitempty）。
	s.mu.Lock()
	export.ContextUsage = append(s.ctxUsage[:0:0], s.ctxUsage...)
	lg := s.ledger
	s.mu.Unlock()
	// 推理台账（2026-12-19）：随轨迹导出，GUI/人工可回放"AI 想过什么、试过什么、证据是否核验"。
	// 未启用或为空时不带该键（omitempty），旧解析方不受影响。
	if lg != nil {
		l := lg.snapshot()
		if l.FactCount > 0 || len(l.Hypotheses) > 0 || len(l.Coverage) > 0 {
			export.Ledger = &l
		}
	}
	// 结果卡（R5，2026-12-19）：工具调用 / 被拒分类 / 溢出 / est_tokens 分位数 / 台账开闭，一段汇总
	export.Outcome = s.outcomeSummary(export.ContextUsage, lg)
	jsonBytes, err := jsonMarshal(export)
	if err != nil {
		return "{}"
	}
	return string(jsonBytes)
}

// stepTraceExport StepsJson 列的包装结构（GUI 按此解析，历史纯数组格式向前兼容）
type stepTraceExport struct {
	Steps         []map[string]any      `json:"steps"`
	HttpExchanges []conf.AiHttpExchange `json:"httpExchanges,omitempty"`
	AuditFindings []conf.AiAuditFinding `json:"auditFindings,omitempty"`
	Ledger        *ledgerExport         `json:"ledger,omitempty"`       // 推理台账快照（2026-12-19）
	ContextUsage  []map[string]any      `json:"contextUsage,omitempty"` // 每次 LLM 调用的上下文用量遥测（2026-12-19）
	Outcome       map[string]any        `json:"outcome,omitempty"`      // 结果卡（R5，2026-12-19）：评测用汇总
}

// setAuditFindings 保存粗筛发现（Agent 循环前调用一次）
func (s *Session) setAuditFindings(fs []conf.AiAuditFinding) {
	s.mu.Lock()
	s.AuditFindings = fs
	s.mu.Unlock()
}

// auditFindingsSnapshot 取粗筛发现副本
func (s *Session) auditFindingsSnapshot() []conf.AiAuditFinding {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.AuditFindings) == 0 {
		return nil
	}
	out := make([]conf.AiAuditFinding, len(s.AuditFindings))
	copy(out, s.AuditFindings)
	return out
}

// markVulnReported 记录本会话已成功上报的漏洞名（收尾对账去重用，2026-09-13）
func (s *Session) markVulnReported(name string) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return
	}
	s.mu.Lock()
	if s.reportedVulnNames == nil {
		s.reportedVulnNames = make(map[string]bool)
	}
	s.reportedVulnNames[name] = true
	s.mu.Unlock()
}

// isVulnReported 本会话是否已上报过该名称的漏洞
func (s *Session) isVulnReported(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reportedVulnNames[name]
}

// reportedVulnCount 已上报漏洞数（日志/统计用）
func (s *Session) reportedVulnCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reportedVulnNames)
}

// markReconcileOnce 标记收尾对账开始执行：返回 true 表示本次应执行，已执行过返回 false。
// 用于让 finish 与失败/终止收尾路径共用同一份对账逻辑而不重复补报。
func (s *Session) markReconcileOnce() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconcileDone {
		return false
	}
	s.reconcileDone = true
	return true
}

// findAuditFinding 按 id 取单条审计发现副本（发现即上报用）
func (s *Session) findAuditFinding(id string) (conf.AiAuditFinding, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return conf.AiAuditFinding{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.AuditFindings {
		if s.AuditFindings[i].Id == id {
			return s.AuditFindings[i], true
		}
	}
	return conf.AiAuditFinding{}, false
}

// updateAuditFinding AI 回写单条验证结论（返回是否存在）
func (s *Session) updateAuditFinding(id, status, note string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.AuditFindings {
		if s.AuditFindings[i].Id == id {
			s.AuditFindings[i].Status = status
			if note != "" {
				s.AuditFindings[i].AiNote = note
			}
			return true
		}
	}
	return false
}

// setAuditFindingEvidence 把会话内 AI 自行实测的 POC 证据写回指定发现（2026-09-20）。
//
// 与 updateAuditFinding 分开而不是合并签名：两者是不同的事——前者改"结论"，后者追加
// "实测证据"。拆开后各自的调用点互不影响，`updateAuditFinding` 的既有调用方与单测也不必改。
// 详见 verify_common.go「会话内 AI 自行实测的 POC 证据回填」一节。
func (s *Session) setAuditFindingEvidence(id string, ev auditPocEvidence) bool {
	if !ev.given() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.AuditFindings {
		if s.AuditFindings[i].Id == id {
			applyAuditPocEvidence(&s.AuditFindings[i], ev)
			return true
		}
	}
	return false
}

// maxHttpExchanges 单会话记录的 HTTP 交互上限（防高频请求刷爆报告）
const maxHttpExchanges = 20

// recordHttpExchange 记录一次 HTTP 交互快照（超上限丢弃最早一条）
func (s *Session) recordHttpExchange(ex conf.AiHttpExchange) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.HttpExchanges) >= maxHttpExchanges {
		s.HttpExchanges = s.HttpExchanges[1:]
	}
	s.HttpExchanges = append(s.HttpExchanges, ex)
}

// httpExchangesSnapshot 取交互快照副本（结果组装时调用）
func (s *Session) httpExchangesSnapshot() []conf.AiHttpExchange {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.HttpExchanges) == 0 {
		return nil
	}
	out := make([]conf.AiHttpExchange, len(s.HttpExchanges))
	copy(out, s.HttpExchanges)
	return out
}

// reportedVulnRecordMax 会话内保留的上报漏洞负载条数上限（见 reportedVulns 字段注释）。
const reportedVulnRecordMax = 50

// recordReportedVuln 记录一条已成功上报的漏洞负载（含报文），供报告附录使用（2026-09-16）。
//
// 调用点必须是在**控制器确认入库成功之后**（`oobSendRequest` 返回成功）——
// 否则会把"上报失败"的条目也写进报告，与扫描结果不一致（报告说上报了、扫描结果里没有）。
//
// 去重：同名只保留**最新一条**（同名重复上报时后者的报文通常更完整/更新），
// 与 `reportedVulnNames` 的命名口径一致（大小写不敏感、去首尾空白）。
func (s *Session) recordReportedVuln(rep conf.AiFindingReport) {
	name := strings.TrimSpace(rep.Name)
	if name == "" || s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// 同名覆盖：先移除旧记录，再追加新记录（保持"最近一次上报"的报文）
	low := strings.ToLower(name)
	for i := range s.reportedVulns {
		if strings.ToLower(strings.TrimSpace(s.reportedVulns[i].Name)) == low {
			s.reportedVulns = append(s.reportedVulns[:i], s.reportedVulns[i+1:]...)
			break
		}
	}
	s.reportedVulns = append(s.reportedVulns, rep)
	if len(s.reportedVulns) > reportedVulnRecordMax {
		s.reportedVulns = s.reportedVulns[len(s.reportedVulns)-reportedVulnRecordMax:]
	}
}

// reportedVulnsSnapshot 取上报漏洞负载快照（副本，供报告生成）
func (s *Session) reportedVulnsSnapshot() []conf.AiFindingReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.reportedVulns) == 0 {
		return nil
	}
	out := make([]conf.AiFindingReport, len(s.reportedVulns))
	copy(out, s.reportedVulns)
	return out
}

// AwaitConfirm 危险动作确认等待：注册等待 chan，等待 GUI 裁决或超时
// 返回 true=允许执行；false=拒绝或超时。
func (s *Session) AwaitConfirm(pendingId string) bool {
	ch := make(chan bool, 1)
	s.mu.Lock()
	if s.confirmers == nil {
		s.confirmers = make(map[string]chan bool) // 单测 / 直接构造的 Session 没走 NewSession
	}
	s.confirmers[pendingId] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.confirmers, pendingId)
		s.mu.Unlock()
	}()

	select {
	case approved := <-ch:
		return approved
	case <-time.After(time.Duration(s.confirmWaitSeconds()) * time.Second):
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.SessionEv-01", "等待人工确认超时，按拒绝处理"), "", "", "", "", "")
		return false
	case <-s.Ctx.Done():
		return false
	}
}

// ResolveConfirm 唤醒等待中的确认（Manager 转发 GUI 裁决时调用）
func (s *Session) ResolveConfirm(pendingId string, approved bool) bool {
	s.mu.Lock()
	ch, ok := s.confirmers[pendingId]
	s.mu.Unlock()
	if !ok {
		return false
	}
	ch <- approved // chan 容量 1，不会阻塞
	return true
}

// ── 方案选择（2026-12-27「变更前确认」）────────────────────────────────────────

// planGrantPerChoice 用户选定一次方案后，放行多少个变更类动作
const planGrantPerChoice = 5

// planWaiter 先登记等待者再发事件（与 AwaitConfirm 的"先发后等"相反）：
// GUI 弹窗出现到用户点击之间哪怕极快，裁决也不会因为等待者还没注册而丢失。
func (s *Session) planWaiter(pendingId string) chan int {
	ch := make(chan int, 1)
	s.mu.Lock()
	s.planners[pendingId] = ch
	s.mu.Unlock()
	return ch
}

// AwaitPlan 等待用户在方案中做出选择：返回 (选中下标, true)；全部否决 / 超时 / 取消返回 (-1, false)
func (s *Session) AwaitPlan(pendingId string, ch chan int) (int, bool) {
	defer func() {
		s.mu.Lock()
		delete(s.planners, pendingId)
		s.mu.Unlock()
	}()
	select {
	case idx := <-ch:
		return idx, idx >= 0
	case <-time.After(time.Duration(s.confirmWaitSeconds()) * time.Second):
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.SessionEv-01", "等待人工确认超时，按拒绝处理"), "", "", "", "", "")
		return -1, false
	case <-s.Ctx.Done():
		return -1, false
	}
}

// ResolvePlan 用户在方案弹窗里做出选择（Manager 转发 GUI 裁决时调用）
func (s *Session) ResolvePlan(pendingId string, choice int) bool {
	s.mu.Lock()
	ch, ok := s.planners[pendingId]
	s.mu.Unlock()
	if !ok {
		return false
	}
	ch <- choice
	return true
}

// GrantPlan 用户选定方案：发放变更类动作的放行额度
func (s *Session) GrantPlan() {
	s.mu.Lock()
	s.planGrants = planGrantPerChoice
	s.mu.Unlock()
}

// TakePlanGrant 取走一个放行额度；返回是否还有额度
func (s *Session) TakePlanGrant() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.planGrants <= 0 {
		return false
	}
	s.planGrants--
	return true
}

// ResetPlanGrants 清空放行额度（切换沙盒模式时调用，避免旧方案的额度沿用到新模式）
func (s *Session) ResetPlanGrants() {
	s.mu.Lock()
	s.planGrants = 0
	s.planRuleInjected = false
	s.mu.Unlock()
}

// maxHistoryMessages 对话历史消息数上限（超出触发裁剪）
const maxHistoryMessages = 60

// TrimMessages 上下文裁剪：消息过多时压缩中间的工具观察结果
// 策略：保留 system(0) + 首条 user(1) + 最近 keepRecent 条，中间每条压缩为摘要行，
// 防止长任务的工具响应把上下文撑爆。
func (s *Session) TrimMessages() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.Messages) <= maxHistoryMessages {
		return
	}

	// 最近 20 条保留全文
	s.trimMessagesKeeping(maxHistoryMessages / 3)
}

// trimMessagesKeeping 把对话裁成「首 2 条 + 关键状态摘要 + 最近 keepRecent 条」，
// 尾部不以 role=tool 开头（其 assistant(tool_calls) 可能落在被裁剪的部分里，
// 留下孤儿 tool 消息违反 OpenAI 协议，部分服务商直接返回 400）。
// 按条数（TrimMessages）与按 token（TrimMessagesForTokens，2026-12-19）两种触发共用本函数。
func (s *Session) trimMessagesKeeping(keepRecent int) {
	if len(s.Messages) <= 2+keepRecent {
		return
	}
	head := s.Messages[:2] // system + 初始 user 任务上下文
	tail := s.Messages[len(s.Messages)-keepRecent:]
	// 2026-09-12：tail 不得以 role=tool 开头——其 assistant(tool_calls) 可能落在被裁剪的 middle 里，
	// 留下孤儿 tool 消息违反 OpenAI 协议（role=tool 必须有前置 tool_calls），部分服务商直接返回 400。
	for len(tail) > 0 && tail[0].Role == "tool" {
		tail = tail[1:]
	}
	middle := s.Messages[2 : len(s.Messages)-keepRecent]

	// 上下文压缩（2026-09-14）：被裁剪的早期交互用「关键状态摘要」替代——除了通用说明，
	// 还把**已上报漏洞 / 审计发现统计 / 近期访问 URL** 确定性带上，避免长会话裁剪后
	// 模型"忘了自己已经报过什么、去过哪里"，从而重复劳动或漏判。
	summary := chatMessage{
		Role: "user",
		Content: fmt.Sprintf("（系统提示：为控制上下文长度，早期 %d 条工具交互已被省略摘要。之前你已完成了上述步骤的工具调用与观察，请基于最近步骤继续，或调用 finish 结束。）", len(middle)) +
			s.contextDigestLocked() +
			"\n（以上关键状态由系统维护，不会因摘要丢失。）",
	}

	trimmed := make([]chatMessage, 0, len(head)+1+len(tail))
	trimmed = append(trimmed, head...)
	trimmed = append(trimmed, summary)
	trimmed = append(trimmed, tail...)
	s.Messages = trimmed
}

// contextDigestLocked 生成「关键状态摘要」（调用方须持 s.mu）。
// 内容：已上报漏洞名、审计发现统计、近期访问过的 URL——全部从会话状态确定性提取，不调用 LLM。
// 用于上下文裁剪后仍保留关键进展（对应"压缩上下文"诉求，零额外 token 成本）。
func (s *Session) contextDigestLocked() string {
	var parts []string
	if len(s.reportedVulnNames) > 0 {
		names := make([]string, 0, len(s.reportedVulnNames))
		for n := range s.reportedVulnNames {
			names = append(names, n)
		}
		sort.Strings(names)
		parts = append(parts, "已上报漏洞（report_vuln）："+strings.Join(names, "、"))
	}
	if len(s.AuditFindings) > 0 {
		total, confirmed, fp, pending := auditFindingStats(s.AuditFindings)
		parts = append(parts, fmt.Sprintf("代码审计发现：候选 %d、已确认 %d、误报 %d、待验证 %d", total, confirmed, fp, pending))
	}
	// 近期访问过的 URL（去重，取最后 8 个，正序展示）
	seen := map[string]bool{}
	urls := make([]string, 0, 8)
	scanned := 0
	for i := len(s.StepTrace) - 1; i >= 0 && len(urls) < 8 && scanned < 300; i-- {
		scanned++
		if k, _ := s.StepTrace[i]["step"].(string); k != "action" {
			continue
		}
		if u, _ := s.StepTrace[i]["url"].(string); strings.TrimSpace(u) != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, strings.TrimSpace(u))
		}
	}
	if len(urls) > 0 {
		for i, j := 0, len(urls)-1; i < j; i, j = i+1, j-1 {
			urls[i], urls[j] = urls[j], urls[i]
		}
		parts = append(parts, "近期访问目标："+strings.Join(urls, "、"))
	}
	// 推理台账摘要（2026-12-19）：开放假设 / 最近事实（含否定结论与盲区）/ 覆盖进度。
	// 这些是模型"想过什么、试过什么"的唯一持久记录——不带上的话，裁剪后它会重测已证伪的方向。
	if d := s.ledgerDigestLocked(); d != "" {
		parts = append(parts, d)
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n【已保留的关键状态】\n- " + strings.Join(parts, "\n- ")
}

// SetSandboxMode 设置会话沙盒权限（2026-09-05 新增，GUI 交互引导切换，经 Manager 转发）
// full=完全访问 / safe=安全模式 / readonly=只读模式；切换后发 info 事件留痕（事件流对用户可见）
func (s *Session) SetSandboxMode(mode string) {
	s.mu.Lock()
	s.sandboxPerm = mode
	s.mu.Unlock()
	s.ResetPlanGrants()
	s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.SessionEv-02", "沙盒权限已切换为 ")+sandboxModeText(mode), "", "", "", "", "")
}

// SandboxMode 读取当前会话沙盒权限（并发安全；空=未设置，跟随全局 Agent.DangerConfirm）
func (s *Session) SandboxMode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sandboxPerm
}

// sandboxModeText 沙盒权限中文名（事件留痕/日志用）
func sandboxModeText(mode string) string {
	switch mode {
	case "full":
		return "完全访问"
	case "safe":
		return "安全模式"
	case "readonly":
		return "只读模式"
	case "unattended":
		return "无人值守默认"
	case "confirm":
		return "变更前确认"
	default:
		return mode
	}
}

// SetStreamEnabled 开关会话流式输出推送（2026-09-05 新增，GUI 选中该任务才开）
// enabled=true：后续 LLM 文本增量会推 thought_delta 事件；false：静默（省 TCP 带宽）。
func (s *Session) SetStreamEnabled(enabled bool) {
	s.streamEnabled.Store(enabled)
}

// StreamEnabled 当前是否推送流式增量
func (s *Session) StreamEnabled() bool {
	return s.streamEnabled.Load()
}

// SetReasoningEnabled 设置会话级「显示思考过程」开关（2026-09-16，GUI 交互切换）。
// GUI → 控制器 →（AiCmdReasoningMode）→ Manager → 本方法 → 运行中会话立即生效。
//
// 仅在**值真的变化**时发一条 info 事件留痕：重复点同一个状态不该刷事件流。
func (s *Session) SetReasoningEnabled(enabled bool) {
	if s.reasoningEnabled.Swap(enabled) == enabled {
		return // 状态未变：不发事件（避免反复点击刷屏）
	}
	text := "已关闭"
	if enabled {
		text = "已开启"
	}
	s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.SessionEv-03", "思考过程显示")+text+"（仅影响界面展示，不影响模型推理）", "", "", "", "", "")
}

// ReasoningEnabled 本会话当前是否显示思考过程
func (s *Session) ReasoningEnabled() bool {
	return s.reasoningEnabled.Load()
}

// RequestStop 请求停止（优雅停止第一阶段）。返回 **此前是否已请求过**。
//
// 语义（两阶段停止，2026-09-16）：
//   - 首次调用 → 置位并返回 false：调用方只写事件、**不取消 ctx**，
//     让在途请求跑完，循环在下一个步骤边界自行退出（状态 stopped）；
//   - 再次调用 → 返回 true：调用方执行 `Cancel()` 强制中断（用户等不及了）。
//
// 这样"点一次=等当前请求跑完"、"点两次=立刻停"，与用户期望一致。
func (s *Session) RequestStop() bool {
	return s.stopRequested.Swap(true)
}

// StopRequested 是否已请求停止（循环边界据此退出）
func (s *Session) StopRequested() bool {
	return s.stopRequested.Load()
}

// stopSignal 检查"是否该停止"：用户请求停止 **或** ctx 已取消/超时。
// 返回 (是否停止, 原因文案)。统一入口便于循环各处边界调用，避免漏判其中一种。
func (s *Session) stopSignal() (bool, string) {
	if err := s.Ctx.Err(); err != nil {
		return true, classifyCtxError(err)
	}
	if s.stopRequested.Load() {
		return true, "任务已被用户终止"
	}
	return false, ""
}

// streamDeltaCB 生成 **正式回答** 的流式增量回调（传给 llmClient.Chat 的 onDelta）：
// 仅当 GUI 开启本会话流推送时发 thought_delta 事件（不落历史文件、轻量短小）
//
// 2026-09-16 拆分说明：思考增量改走 streamReasoningCB —— 二者的**门控条件不同**
// （思考多一个"用户是否想看"的开关）。合并成一条回调会导致关掉思考时连正文打字机一起停掉。
func (s *Session) streamDeltaCB() func(string) {
	return func(delta string) {
		if delta == "" || !s.streamEnabled.Load() {
			return
		}
		s.SendProgress(conf.AiEventThoughtDelta, delta, "", "", "", "", "")
	}
}

// streamReasoningCB 生成 **思考过程** 的流式增量回调（传给 llmClient.Chat 的 onReasoning）。
//
// **双重门控**：① GUI 正在观看本会话（streamEnabled）；② 用户没有关掉思考显示（reasoningEnabled）。
// 事件类型与正文相同（thought_delta）——界面上二者都进同一个"实时思考"临时气泡，
// 区别只在"能不能被单独关掉"。
func (s *Session) streamReasoningCB() func(string) {
	return func(delta string) {
		if delta == "" || !s.streamEnabled.Load() || !s.reasoningEnabled.Load() {
			return
		}
		s.SendProgress(conf.AiEventThoughtDelta, delta, "", "", "", "", "")
	}
}

// modelOverrideRef 会话级模型覆盖的"用户选择标识"（组名 + 模型名）。
// 保留它而不是只留克隆好的 AiProviderConfig 副本，是为了让覆盖能按**实时配置**重新解析：
// 用户在「AI 设置」里改了该组的协议格式/BaseURL/Key 后，已切到该组的会话下一次请求即用新值。
type modelOverrideRef struct {
	group string
	model string
}

// SetModelOverride 设置会话级模型覆盖（兼容入口，返回是否成功）。
// 需要失败原因（回执 GUI）时用 applyModelOverride。
func (s *Session) SetModelOverride(providerName, modelName string) bool {
	groupName, _ := s.applyModelOverride(providerName, modelName)
	return groupName != ""
}

// applyModelOverride 解析并落地会话级模型覆盖（2026-09-15）。
// 返回 (生效组名, 失败原因)：成功时组名非空、原因为空；失败时组名为空、原因非空。
//
// 2026-09-15 修复（解析源）：由"会话创建时的 ProviderGroups 快照"改为 **实时配置**
// （liveProviderGroups()，回落快照）。此前 GUI 下拉与控制器校验都用**最新配置**，
// 而这里用**旧快照** —— 用户在 AI 设置里新增/改名的服务商组出现在下拉里、也能通过控制器校验，
// 到 AiAgent 却因旧快照里没有该组而解析失败（且静默返回 false，GUI 仍显示成功）。
func (s *Session) applyModelOverride(providerName, modelName string) (string, string) {
	cfg, groupName, reason := s.resolveModelOverride(providerName, modelName)
	if cfg == nil {
		conf.LogInfo(conf.LogOption{LangKey: "ai.Session-04"}, "", s.Task.SessionId, reason)
		return "", reason
	}
	s.mu.Lock()
	s.modelOverride = cfg
	// 记下用户选中的组/模型：EffectiveProvider 据此按实时配置重解析（拾取协议格式/BaseURL 的热更新）
	s.modelOverrideKey = modelOverrideRef{group: groupName, model: strings.TrimSpace(modelName)}
	s.mu.Unlock()
	s.SendProgress(conf.AiEventInfo,
		conf.LangStr("ai.SessionEv-04", "模型已切换为 ")+groupName+"/"+cfg.Model+"（仅本会话生效）", "", "", "", "", "")
	return groupName, ""
}

// resolveModelOverride 解析会话级模型覆盖（不落状态，便于回执与单测）。
// 返回 (cfg, 组名, "") 成功；返回 (nil, "", 面向用户的中文原因) 失败。
func (s *Session) resolveModelOverride(providerName, modelName string) (*conf.AiProviderConfig, string, string) {
	groups := s.liveProviderGroups()
	if len(groups) == 0 {
		return nil, "", "当前配置里没有任何服务商组（请在 GUI「AI 设置」里配置服务商）"
	}
	group, model := findProviderModel(groups, providerName, modelName)
	if group == nil {
		if strings.TrimSpace(providerName) == "" {
			return nil, "", "默认服务商组不存在（请在 GUI「AI 设置」里检查服务商组）"
		}
		return nil, "", fmt.Sprintf("服务商组 %q 不存在（请确认已在 GUI「AI 设置」里保存，且该组已同步到本节点）", providerName)
	}
	if model == nil {
		if strings.TrimSpace(modelName) == "" {
			return nil, "", fmt.Sprintf("服务商组 %q 里没有配置任何模型", group.Name)
		}
		return nil, "", fmt.Sprintf("服务商组 %q 里没有名为 %q 的模型", group.Name, modelName)
	}
	cfg := providerConfigFromGroup(group, model)
	if cfg.BaseUrl == "" || cfg.Model == "" {
		return nil, "", fmt.Sprintf("服务商组 %q 的 baseUrl 或模型名为空，无法切换", group.Name)
	}
	return &cfg, group.Name, ""
}

// liveProviderGroups 会话级模型切换的可选服务商组：**实时配置优先**，不可用时回落创建时快照。
func (s *Session) liveProviderGroups() []conf.AiProviderGroup {
	if s.liveConfig != nil {
		if g := s.liveConfig().ProviderGroups; len(g) > 0 {
			return g
		}
	}
	return s.Config.ProviderGroups
}

// liveDefaultProvider 实时默认服务商；实时配置不可用（未注入 / Provider 为空）时回落快照。
// 判定"可用"的口径与 llmClient.Chat 的前置校验一致（baseUrl 与 model 都必须非空）。
func (s *Session) liveDefaultProvider() (conf.AiProviderConfig, bool) {
	if s.liveConfig == nil {
		return conf.AiProviderConfig{}, false
	}
	p := s.liveConfig().Provider
	if strings.TrimSpace(p.BaseUrl) == "" || strings.TrimSpace(p.Model) == "" {
		return conf.AiProviderConfig{}, false
	}
	return p, true
}

// EffectiveProvider 当前会话实际使用的 Provider 配置。
// 优先级：会话级覆盖 > **实时配置的默认 Provider**（配置热更新立即生效）> 创建时快照。
//
// 2026-09-15（协议格式热更新）：会话级覆盖此前返回"切换那一刻克隆的配置副本"，于是用户在
// 「AI 设置」里改掉该组的**协议格式**（openai ↔ anthropic ↔ openai-responses）或 BaseURL/Key 后，
// 已切到该组的运行中会话仍用旧副本里的旧格式发送 —— 现象就是"改了协议格式保存，运行中的会话不生效"
// （用户反馈）。现按记录的 (组名, 模型名) 在**实时配置**里重新解析，使这类改动下一次请求即生效；
// 若实时配置里该组/模型已不存在（被删除/改名），回落保底用切换时的副本，避免"用户显式选择被悄悄丢掉"。
func (s *Session) EffectiveProvider() conf.AiProviderConfig {
	s.mu.Lock()
	ov := s.modelOverride
	key := s.modelOverrideKey
	s.mu.Unlock()
	if ov != nil {
		if cfg, _, reason := s.resolveModelOverride(key.group, key.model); cfg != nil {
			return *cfg
		} else if reason != "" {
			// 组/模型已从配置里消失：沿用切换时的副本，不让会话突然换到别的服务商
			s.LogDebug(conf.LogOption{LangKey: "ai.Session-05"}, "", reason)
		}
		return *ov
	}
	if p, ok := s.liveDefaultProvider(); ok {
		return p
	}
	return s.Config.Provider
}

// findProviderModel 按组名/模型名在 ProviderGroups 中查找（镜像 service.AiFindProviderModel）
// 组名空=默认组（无默认取第一个）；模型名空=组内默认模型（无默认取第一个）
func findProviderModel(groups []conf.AiProviderGroup, providerName, modelName string) (*conf.AiProviderGroup, *conf.AiModelConfig) {
	if len(groups) == 0 {
		return nil, nil
	}
	var group *conf.AiProviderGroup
	name := strings.TrimSpace(providerName)
	if name == "" {
		group = &groups[0]
		for i := range groups {
			if groups[i].IsDefault {
				group = &groups[i]
				break
			}
		}
	} else {
		for i := range groups {
			if strings.EqualFold(strings.TrimSpace(groups[i].Name), name) {
				group = &groups[i]
				break
			}
		}
	}
	if group == nil {
		return nil, nil
	}
	var model *conf.AiModelConfig
	mname := strings.TrimSpace(modelName)
	if mname == "" {
		if len(group.Models) > 0 {
			model = &group.Models[0]
			for i := range group.Models {
				if group.Models[i].IsDefault {
					model = &group.Models[i]
					break
				}
			}
		}
	} else {
		for i := range group.Models {
			if strings.EqualFold(strings.TrimSpace(group.Models[i].Name), mname) {
				model = &group.Models[i]
				break
			}
		}
	}
	return group, model
}

// providerConfigFromGroup 由组+模型组装 AiProviderConfig（镜像 service.AiProviderConfigFromGroup）
func providerConfigFromGroup(group *conf.AiProviderGroup, model *conf.AiModelConfig) conf.AiProviderConfig {
	cfg := conf.AiProviderConfig{
		BaseUrl:  strings.TrimRight(strings.TrimSpace(group.BaseUrl), "/"),
		ApiKey:   group.ApiKey,
		ProxyUrl: group.ProxyUrl,
		Format:   strings.TrimSpace(group.Format), // 协议格式随组（空=OpenAI Chat Completions）
	}
	if model != nil {
		cfg.Model = strings.TrimSpace(model.Name)
		if model.Temperature > 0 {
			cfg.Temperature = model.Temperature
		} else {
			cfg.Temperature = group.Temperature
		}
		if model.MaxTokens > 0 {
			cfg.MaxTokens = model.MaxTokens
		} else {
			cfg.MaxTokens = group.MaxTokens
		}
	} else {
		cfg.Model = ""
		cfg.Temperature = group.Temperature
		cfg.MaxTokens = group.MaxTokens
	}
	return cfg
}

// release 释放会话资源（浏览器等）
func (s *Session) release() {
	s.releaseBrowser()
	s.Cancel()
}

// markFinished 标记会话已结束（返回之前的值，防止重复发结果）
func (s *Session) markFinished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Finished {
		return false
	}
	s.Finished = true
	return true
}

// buildFailResult 构建失败/终止的结果（统一字段填充）。
//
// 2026-09-14：除 ErrorMsg 外，额外生成 **Conclusion + 兜底报告 ReportMarkdown**——
// 会话因 token 超预算 / 轮数上限 / LLM 失败 / 超时 / 终止结束时，此前报告全空，
// 用户既不知道原因也看不到已完成的进展（见 fail_report.go）。
func (s *Session) buildFailResult(status, errMsg string) conf.AiTaskResult {
	s.mu.Lock()
	token := s.TokenUsage
	steps := append([]map[string]any(nil), s.StepTrace...)
	findings := append([]conf.AiAuditFinding(nil), s.AuditFindings...)
	reported := make([]string, 0, len(s.reportedVulnNames))
	for n := range s.reportedVulnNames {
		reported = append(reported, n)
	}
	s.mu.Unlock()

	report := buildFailReport(failReportInput{
		Status:        status,
		ErrMsg:        errMsg,
		TokenUsage:    token,
		Steps:         steps,
		ReportedVulns: reported,
		Findings:      findings,
	})
	// 追加**确定性的**审计发现明细附录（2026-09-15）。
	// 起因：报告本体（含 LLM 生成的）只可能给出统计，而 `AuditFindings` 里那些
	// "位置 + 判定依据 + 真实请求/响应报文" 从不会进入 ReportMarkdown
	//（喂给 LLM 的提示词把发现压成一行且跳过待验证项，HttpExchanges 也没有响应体字段）。
	// 附录保证「每条已验证/已确认发现及其可复现报文」必然出现在报告里（用户实测诉求）。
	report += buildAuditFindingsAppendix(findings)
	// 追加 **report_vuln 上报漏洞明细**附录（2026-09-16）。
	// 起因（用户实测）：会话里出现过 report_vuln，但报告里完全没有该漏洞的 HTTP 请求/响应——
	// `reportedVulnNames` 只存名字，负载在发送后即丢。现在由 `recordReportedVuln` 存快照，
	// 报告直接渲染其报文代码块（不经 LLM 转述，保证报文不变形）。
	report += buildReportedVulnsAppendix(s.reportedVulnsSnapshot())
	return conf.AiTaskResult{
		SessionId:      s.Task.SessionId,
		TaskIde:        s.Task.TaskIde,
		VulnHash:       s.Task.VulnHash,
		AgentUUID:      agentUUID(),
		Status:         status,
		Conclusion:     buildFailConclusion(errMsg),
		ErrorMsg:       errMsg,
		ReportMarkdown: report,
		StepsJson:      s.StepsJSON(),
		HttpExchanges:  s.httpExchangesSnapshot(),
		AuditFindings:  s.auditFindingsSnapshot(),
		TokenUsage:     token,
		FinishTime:     time.Now().Format("2006-01-02 15:04:05"),
	}
}

// finishToolArgs finish 工具入参结构（从模型 JSON 参数解析）
type finishToolArgs struct {
	Conclusion    string `json:"conclusion"`
	RiskConfirmed bool   `json:"risk_confirmed"`
	SessionTitle  string `json:"session_title"` // 2026-09-11 AI 总结会话名（GUI 历史任务列表展示）
	Evidence      string `json:"evidence"`
	Report        string `json:"report"`
	// 结构化结论（2026-12-19，全部可选）：四档 verdict / 证据强度 / 实测影响 / 反证 / 否定对照。
	// risk_confirmed 仍保留且优先按模型给出的值；verdict 非空时两者不一致会在报告里被点名。
	Verdict         string `json:"verdict"`
	Poe             string `json:"poe"`
	MeasuredImpact  string `json:"measured_impact"`
	Counterevidence string `json:"counterevidence"`
	NegativeControl string `json:"negative_control"`
}

// parseFinishArgs 从工具调用 JSON 参数解析 finish 入参
func parseFinishArgs(argsJSON string) finishToolArgs {
	var args finishToolArgs
	_ = json.Unmarshal([]byte(argsJSON), &args)
	normalizeLegacyFinishArgs(argsJSON, &args) // 旧格式兼容（见 finish_compat.go）
	return args
}

// sanitizeReportText 清理报告文本（去掉可能的控制字符）
func sanitizeReportText(s string) string {
	return strings.TrimSpace(s)
}

// truncateSessionTitle 会话名清洗（2026-09-11）：去首尾空白与换行、按 rune 截断 64 字符
// （过长截断防撑爆列表；空值原样返回——控制器按 触发类型+URL 回退规则生成）
func truncateSessionTitle(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", " "))
	r := []rune(s)
	if len(r) > 64 {
		return string(r[:64])
	}
	return s
}

// finishResultFromArgs 由 finish 入参构建最终结果
func (s *Session) finishResultFromArgs(args finishToolArgs, status string) conf.AiTaskResult {
	s.mu.Lock()
	token := s.TokenUsage
	s.mu.Unlock()

	report := sanitizeReportText(args.Report)
	if report == "" {
		report = buildDefaultReportHeader(s.Task) + "\n" + sanitizeReportText(args.Conclusion)
	}
	// 追加确定性的审计发现明细附录（2026-09-15）：正常结束（done）的报告由 AI 在 finish 里自撰，
	// 同样不会带上 AuditFindings 的位置/判定依据/POC 报文。附录与叙述互补：
	// 叙述讲结论，附录给可复现证据（与 buildFailResult 走同一函数，两条路径口径一致）。
	report += buildAuditFindingsAppendix(s.auditFindingsSnapshot())
	// 追加 report_vuln 上报漏洞明细附录（2026-09-16，与 buildFailResult 同口径）：
	// AI 在 finish 里自撰的报告同样不会带上这些报文的原文。
	report += buildReportedVulnsAppendix(s.reportedVulnsSnapshot())
	// 结构化结论段（2026-12-19，见 finding_gate.go）：口径由系统按字段生成，模型改不了措辞
	verdict, poe := normalizeVerdict(args.Verdict, args.Poe)
	if verdict != "" && (verdict == verdictConfirmed) != args.RiskConfirmed {
		report += "\n\n> ⚠ 口径不一致：verdict=" + verdict + " 与 risk_confirmed=" + fmt.Sprint(args.RiskConfirmed) +
			" 相互矛盾，请人工以证据为准复核。\n"
	}
	report += buildVerdictSection(verdict, poe, args.MeasuredImpact, args.Counterevidence, args.NegativeControl)

	return conf.AiTaskResult{
		SessionId:       s.Task.SessionId,
		TaskIde:         s.Task.TaskIde,
		VulnHash:        s.Task.VulnHash,
		AgentUUID:       agentUUID(),
		Status:          status,
		SessionTitle:    truncateSessionTitle(args.SessionTitle), // 2026-09-11 AI 总结会话名（空=控制器回退规则）
		Conclusion:      sanitizeReportText(args.Conclusion),
		RiskConfirmed:   args.RiskConfirmed,
		Evidence:        sanitizeReportText(args.Evidence),
		ReportMarkdown:  report,
		StepsJson:       s.StepsJSON(),
		HttpExchanges:   s.httpExchangesSnapshot(),
		AuditFindings:   s.auditFindingsSnapshot(),
		TokenUsage:      token,
		FinishTime:      time.Now().Format("2006-01-02 15:04:05"),
		Verdict:         verdict,
		Poe:             poe,
		MeasuredImpact:  strings.TrimSpace(args.MeasuredImpact),
		Counterevidence: strings.TrimSpace(args.Counterevidence),
		NegativeControl: strings.TrimSpace(args.NegativeControl),
	}
}
