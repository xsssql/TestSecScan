package aiAgent

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/linuxMacWin"
	"github.com/TestSecTcpSec/nodelog"
)

// ============================================================================
// Manager —— 引擎入口：会话生命周期管理与并发控制
// ============================================================================
// 职责：
//   - RunTask：接收控制器下发的任务（并发限流）→ 创建会话 → 启动 Agent 循环；
//   - ResolveConfirm：把 GUI 裁决转发给等待中的会话；
//   - StopTask：终止指定会话（取消 context，循环内自行退出）；
//   - OnConfigUpdated：配置热更新（只影响后续任务）。
// ============================================================================

// ManagerStruct 引擎管理器（单例 Manager）
type ManagerStruct struct {
	mu             sync.Mutex
	sessions       map[string]*Session // 活跃会话，索引 SessionId
	parked         map[string]*Session // 已结束但保留上下文的会话（2026-09-14：供「启用继续对话」续聊）
	parkedOrder    []string            // parked 的 LRU 顺序（先结束的先淘汰）
	sem            chan struct{}       // 并发限流信号量（容量 = maxConcurrency）
	semSize        int                 // 当前信号量容量（配置变更时重建）
	totalSessCount int                 // 累计会话数（自启动起；心跳 TotalTasks 字段使用）
	cfg            conf.AiConfig       // 最近一次配置（新建会话时取快照）
	cfgReceived    bool                // 是否已收到过 SetAiConfig（区分"未下发"与"用户显式设 0"，2026-09-15）
}

// maxParkedSessions 保留上下文的历史会话上限（LRU 淘汰）。
// 续聊要有意义就必须保留完整对话上下文（从库里重建成本高且信息不全），
// 故按"最近结束的 N 个会话"保留；更早的被淘汰后，GUI 续聊会收到明确失败提示。
const maxParkedSessions = 20

// Manager 引擎单例（aiFun/cmd 直接引用）
var Manager = &ManagerStruct{
	sessions: make(map[string]*Session),
	parked:   make(map[string]*Session),
	semSize:  2,
}

// currentToolChecker 当前生效的工具级检查器（2026-09-03 新增）：
// 由 aiFun.AiTaskReceiver 注入，实现禁止技能预检查。nil 表示无检查器。
var currentToolChecker func(toolName, llmReason string) (blocked bool, reason string)

// checkerMu 保护 currentToolChecker 的读写
var checkerMu sync.Mutex

// SetToolBlockChecker 注入工具级预检查器（2026-09-03 新增）
// 由 aiFun.AiTaskReceiver 在收到任务时调用；会话在 executeTask 前取快照保存到 Session.ToolBlockChecker。
// 多次调用以最后一次为准（同一节点同时只有一个 AiTaskReceiver）。
func SetToolBlockChecker(checker func(toolName, llmReason string) (blocked bool, reason string)) {
	checkerMu.Lock()
	currentToolChecker = checker
	checkerMu.Unlock()
}

// getToolBlockChecker 取出当前检查器（取时复制指针保持稳定）
func getToolBlockChecker() func(toolName, llmReason string) (blocked bool, reason string) {
	checkerMu.Lock()
	defer checkerMu.Unlock()
	return currentToolChecker
}

// Init 初始化引擎（main 启动时调用）
func (m *ManagerStruct) Init() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = make(map[string]*Session)
	m.semSize = 2
	m.sem = make(chan struct{}, m.semSize)
	conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-01"}, "")
}

// GetConfig 读取当前配置快照
func (m *ManagerStruct) GetConfig() conf.AiConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

// OnConfigUpdated 配置热更新（SetAiConfig 指令）
// 进行中任务使用创建时的配置快照不受影响；并发上限只增不减（避免运行中协程卡死）。
func (m *ManagerStruct) OnConfigUpdated(cfg conf.AiConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
	m.cfgReceived = true

	// 重建信号量：只扩大容量（缩小会阻塞已占用的任务）
	newSize := cfg.Agent.MaxConcurrency
	if newSize <= 0 {
		newSize = 2
	}
	if newSize > m.semSize {
		newSem := make(chan struct{}, newSize)
		// 已有信号量不迁移（旧容量任务完成后自然不再占用），后续任务用新信号量
		m.sem = newSem
		m.semSize = newSize
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-02"}, "",
		cfg.Provider.Model, cfg.Agent.MaxSteps, newSize)
}

// newSessionFor 创建会话并注入"最新配置读取器"（2026-09-15）。
//
// 为什么要单独注入：会话的 Browser/审计等配置段保持"创建时快照"语义（任务中途行为不变），
// 但**服务商配置与运行限制必须立即生效** —— 用户在 GUI「AI 设置」改了服务商、协议格式、
// 轮数、token 预算、确认超时、默认沙盒/无人值守策略后，运行中的会话要在下一次用到时就用上
// （此前被快照锁死，用户改了不生效只能重跑任务）。
// 见 Session.liveConfig / EffectiveProvider / realtimeAgentConfig / SetModelOverride。
func (m *ManagerStruct) newSessionFor(task conf.AiPentestTask) *Session {
	s := newSession(task, m.GetConfig(), nil, "")
	s.liveConfig = m.GetConfig
	// liveConfigReady：首次 SetAiConfig 之前的 m.cfg 是零值，此时不能拿"全 0 配置"当实时值
	// （否则会把快照里的轮数/预算/策略一并清 0）。以"是否下发过"为准，见 Session.liveConfigReady。
	s.liveConfigReady = m.ConfigReceived
	return s
}

// ConfigReceived 控制器是否已下发过 AI 配置（SetAiConfig）。
//
// 存在的意义：仅凭字段值无法区分"配置尚未下发（cfg 为 Go 零值）"与"用户就是把某字段设成 0/false"。
// 此前 realtimeAgentConfig 用"四个数值字段是否全 0"充当判据，用户把运行限制四项全设 0
// （语义"不限制/用默认"）时，整份实时配置被静默忽略——连 DefaultSandbox / UnattendedPolicy
// 这类字符串开关也退回快照（用户反馈"设置保存后运行中会话不生效"的残余成因之一）。
func (m *ManagerStruct) ConfigReceived() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfgReceived
}

// RunTask 执行一个 AI 渗透任务（aiFun 收到 AiPentestTask 后在独立协程调用）
// 流程：并发限流等待 → 创建会话 → Agent 循环 → 清理会话登记。
func (m *ManagerStruct) RunTask(task conf.AiPentestTask) {
	// 任务校验
	if task.SessionId == "" || task.VulnHash == "" {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-03"}, "")
		return
	}

	// ── 任务日志（2026-09-22）：开始记录 + **无论成功/失败都上报一次** ──────────────────
	// 与系统日志不同：任务日志**只保留最新一次执行**（TaskRunBegin 清空上一次的内容），
	// 且**结束即上报**（没有"控制器主动收集"这一说）。
	// 用 defer 覆盖全部退出路径（正常结束、审计/渗透失败、panic）——用户明确"失败也要上报"。
	// 注意：排队超时/参数校验失败等"还没真正开始"的路径不算一次执行，故放在校验之后。
	conf.TaskRunBegin(task.TaskIde, task.ScanBatch)
	defer func() {
		if r := recover(); r != nil {
			conf.TaskRunFinish(task.TaskIde, nodelog.TaskResultFail, fmt.Sprintf("AI 任务 panic: %v", r))
			panic(r) // 保留原有 panic 语义（外层还有隔离与记录）
		}
		conf.TaskRunFinish(task.TaskIde, "", "") // 空 result = 按内部状态判定
	}()

	// 任务级 Hosts（2026-09-06）：与扫描节点一致，任务随行 HostsContent 应用系统 Hosts——
	// AiAgent 可能单独部署在另一台机器，任务目标域名必须按任务的 Hosts 配置解析
	// （跨 Windows/Linux/Mac，实现与 TestSecScanClient/linuxMacWin 镜像一致）
	if task.HostsContent != "" {
		if err := linuxMacWin.SetHosts(task.HostsContent); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-04"}, "", err)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-05"}, "")
		}
	}

	// 并发限流（排队等待；最多等 2 小时防永久堆积）
	m.mu.Lock()
	sem := m.sem
	m.mu.Unlock()
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-time.After(2 * time.Hour):
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-06"}, "", task.SessionId)
		return
	}

	// 任务级并发限流（2026-08-29 阶段4 P4-T3）：
	// 按 TaskIde 独立维护计数信号量，容量来自 task.AiThreads，缺省 2
	taskThreads := task.AiThreads
	if taskThreads < 1 {
		taskThreads = 2
	}
	releaseTL, err := globalTaskLimiter.Acquire(task.TaskIde, taskThreads)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-07"}, "", task.TaskIde, "session:", task.SessionId)
		// 排队超时：发 info 事件给发起 GUI（不写最终结果行，由后续 GUI 轮询 GetAiTaskDetail 拉状态）
		s := m.newSessionFor(task)
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.ManagerEv-01", "任务级并发排队超时（上限 ")+fmt.Sprint(taskThreads)+"）："+err.Error(), "", "", "", "", "")
		result := s.buildFailResult(conf.AiTaskFailed, err.Error())
		s.enrichFailResultWithLLM(&result) // 优先 LLM 补报告（无进展时内部自动跳过）
		if s.markFinished() && conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdResult, result)
		}
		return
	}
	defer releaseTL()

	// 创建会话（配置快照 + 取消链）
	s := m.newSessionFor(task)

	// 注入禁止技能检查器（2026-09-03 新增）：aiFun.AiTaskReceiver 已设置全局，
	// 取快照写入 Session，使 Agent 循环能在工具调用前预检查
	s.ToolBlockChecker = getToolBlockChecker()

	// 登记会话
	m.mu.Lock()
	m.sessions[task.SessionId] = s
	m.totalSessCount++
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.sessions, task.SessionId)
		m.mu.Unlock()
		// 会话结束后**移入 parked 保留上下文**（2026-09-14）：GUI「历史任务」里用户常需要
		// 在拿到报告后继续追问/继续深入测试，此前会话（含完整对话历史）在这里被直接丢弃，
		// 用户既无法继续也无法复用上下文。改为按 LRU 保留最近 maxParkedSessions 个。
		m.parkSession(task.SessionId, s)
	}()

	// 代码审计包落盘与解压（阶段3）：任务随行的 zip 字节写到本地并解压到 aiagent-audit/<TaskIde>/<Hash>/
	// 解析失败/解压失败/不存在的包不阻断任务（tool_audit 工具会给出友好提示）
	if len(task.AuditPackages) > 0 {
		if dirs, err := saveAndExtractAuditPackages(&task); err != nil {
			s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.ManagerEv-02", "代码审计包处理部分失败: ")+err.Error(), "", "", "", "", "")
			// 部分成功也以本机目录为准（否则失败的那些仍会退回到控制器路径）
			if len(dirs) > 0 {
				s.Task.AuditPackageDirs = dirs
			}
		} else {
			// **以本机解压目录为准**（2026-09-14）：
			// 1) 控制器下发的 AuditPackageDirs 是**控制器机器**的路径，AiAgent 单独部署（如 DMZ）时不存在；
			// 2) 控制器目录 + 本机目录同时保留会让同一审计包被两个路径重复扫描 → 重复发现。
			// 故本机解压成功时直接替换；只有在没有随行包时（dirs 为空）才沿用控制器下发的目录。
			if len(dirs) > 0 {
				s.Task.AuditPackageDirs = dirs
				s.SendProgress(conf.AiEventInfo, fmt.Sprintf(conf.LangStr("ai.ManagerEv-03", "已加载 %d 个代码审计包（共 %d 个目录）"), len(task.AuditPackages), len(dirs)), "", "", "", "", "")
			}
		}
	}

	// 代码审计粗筛（五期，2026-08-29）：Agent 循环前用 Semgrep 风格规则引擎对审计包源码做静态扫描
	// 产出候选 finding 存入 Session，Agent 循环时由 audit_findings 工具逐条回写结论。
	// 2026-10-25 扩展：任务级「SCA 组件漏洞扫描」显式开启（仅勾 SCA 不勾粗筛）时同样进入本块，
	// runAuditScan 内部走仅 SCA 分支（依赖清单 → 漏洞库比对，不跑源码规则匹配）。
	if (s.Task.AuditEnabled || scaTaskRequested(s.Task)) && len(s.Task.AuditPackageDirs) > 0 {
		findings := runAuditScan(s)
		// 自动构建 POC（2026-09-13）：对高等级候选做「源码判定 → 构建 POC → 真实发送抓包」，
		// 结论与报文写回 finding（无需用户手动点「AI 验证」）；PocVerified 者随结果自动进扫描结果。
		auditAutoVerify(s, findings)
		s.setAuditFindings(findings)
		// 粗筛完成即把发现推给控制器落库（2026-09-17）：否则结果面板要等整个会话结束才有数据
		// （会话里的 POC 逐条验证可能再耗几十分钟），会话失败/被停止时更是永远看不到结果。
		pushCaFindingsToController(s, findings, "screen")
		pending := 0
		for _, f := range findings {
			if f.Status == conf.AiAuditFindingPending {
				pending++
			}
		}
		// 埋点（2026-09-17）：关键点——代码审计粗筛完成。工作流导图需要"这个任务到底扫出多少条"这个数。
		// 注意此处**不再以 pending>0 为条件**：此前"候选全是抑制留痕"（pending==0）的任务
		// 在事件流里完全没有粗筛结论，导图上就整层缺失。
		// 2026-10-25：文案按扫描模式区分——仅 SCA（无源码规则匹配）与完整粗筛分开描述。
		var msText string
		if s.Task.AuditEnabled {
			msText = fmt.Sprintf(conf.LangStr("ai.ManagerEv-07", "代码审计粗筛完成：%d 条候选待验证（总 %d 条，含 %d 条内置抑制留痕）"),
				pending, len(findings), len(findings)-pending)
		} else {
			msText = fmt.Sprintf(conf.LangStr("ai.ManagerEv-08", "SCA 组件漏洞扫描完成：%d 条候选待验证（总 %d 条）"),
				pending, len(findings))
		}
		s.SendMilestone(conf.AiEventInfo, conf.AiMsAuditScan, msText, "",
			map[string]any{"candidates": pending, "total": len(findings)})
		// ── 阶段边界：为随后的 ReAct 渗透循环换新时间窗（2026-09-15）──
		//
		// 审计阶段（粗筛 + 自动 POC 逐条真实验证）可能耗时60分钟，而它与 ReAct 循环
		// **共用同一个会话 ctx**（totalTimeoutSec 默认 3600s）。真机实测自动验证耗时 14m55s，
		// 等循环开始时 ctx 已到期 → 循环**一轮都没跑**即"任务总超时"，
		// 表现为会话过程里只有 info 提示、完全没有 thought/action/observation/工具调用。
		// TotalTimeoutSec 的语义本就是"单阶段/单轮"预算（见 Manager.timeoutOf、ArmForResume），
		// 故在此明确划出阶段边界。
		s.RefreshTurnDeadline()
	}

	// 审计阶段因 LLM 连续失败熔断（服务商不可用）：不再进入 ReAct 循环空转，
	// 直接以失败收尾 —— 把原因落库到 ai_agent_task（GUI 历史会话可见 + 事件流已有 error 事件），
	// 避免用户看到"跑完了但没有任何结果"却无从判断（2026-09-15，见 llm_failure.go）。
	if reason := s.LLMAbortReason(); reason != "" {
		_, _, last := s.LLMFailStats()
		result := s.buildFailResult(conf.AiTaskFailed, llmFailAbortErrMsg(reason, last))
		s.enrichFailResultWithLLM(&result) // 优先 LLM 补报告（失败则内部自动跳过）
		if s.markFinished() && conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdResult, result)
		}
		s.release()
		return
	}

	// panic 兜底：任何引擎异常都不允许杀死整个 AiAgent 进程
	defer func() {
		if r := recover(); r != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-08"}, "", r)
			result := s.buildFailResult(conf.AiTaskFailed, fmt.Sprintf("引擎内部错误: %v", r))
			s.enrichFailResultWithLLM(&result) // 优先 LLM 补报告（无进展时内部自动跳过）
			if s.markFinished() && conf.Call.SendTaskEventToController != nil {
				_ = conf.Call.SendTaskEventToController(conf.AiCmdResult, result)
			}
			s.release()
		}
	}()

	// AuditOnly 模式（2026-08-30 第二期）：仅执行代码审计粗筛，粗筛完成即回传结果，
	// 不进入 ReAct 渗透验证循环（任务右键「代码审计扫描」入口使用）
	if task.AuditOnly {
		result := conf.AiTaskResult{
			SessionId:     task.SessionId,
			TaskIde:       task.TaskIde,
			VulnHash:      task.VulnHash,
			Status:        conf.AiTaskDone,
			Conclusion:    fmt.Sprintf("代码审计扫描完成，共 %d 条发现", len(s.AuditFindings)),
			AuditFindings: s.AuditFindings,
			FinishTime:    time.Now().Format("2006-01-02 15:04:05"),
		}
		if s.markFinished() && conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdResult, result)
		}
		s.release()
		return
	}

	// 运行 Agent 主循环（阻塞直至任务结束）
	executeTask(s)
}

// ResolveConfirm 转发用户裁决到对应会话
func (m *ManagerStruct) ResolveConfirm(confirm conf.AiTaskConfirm) {
	m.mu.Lock()
	s := m.sessions[confirm.SessionId]
	m.mu.Unlock()
	if s == nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-09"}, "", confirm.SessionId)
		return
	}
	// 方案选择（2026-12-27）：IsPlan=true 走方案通道（-1 = 全部否决）
	if confirm.IsPlan {
		choice := -1
		if confirm.Approved {
			choice = confirm.Choice
		}
		if !s.ResolvePlan(confirm.PendingActionId, choice) {
			conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-10"}, "", confirm.PendingActionId)
		}
		return
	}
	if !s.ResolveConfirm(confirm.PendingActionId, confirm.Approved) {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-10"}, "", confirm.PendingActionId)
	}
}

// StopTask 终止指定会话（**两阶段停止**，2026-09-16 改造）。
//
// 旧行为：直接 `Cancel()` —— 会把在途的 LLM/工具 HTTP 请求掐断，于是 chatLLM 返回
// `context canceled`，被归类成"LLM 调用失败：请检查服务商配置与网络连通性"（用户实测报的就是这条）。
// 实际既不是服务商故障、也不是配置问题，而是用户自己点的停止。
//
// 新行为（对应用户要求"点击停止需要等待已发送的请求继续完成"）：
//   - **第一次**点停止：只置位 stopRequested，**不取消 ctx** → 在途请求跑完（响应/观测保留），
//     循环在下一个步骤边界退出并如实上报 `stopped`；
//   - **再次**点停止：强制 `Cancel()` 立刻中断（用户不想等了）。
//
// 同一会话重复点停止即"升级为强制"，故 GUI 无需改协议——它本来就每次都发 AiStopTask。
func (m *ManagerStruct) StopTask(sessionId, reason string) {
	m.mu.Lock()
	s := m.sessions[sessionId]
	m.mu.Unlock()
	if s == nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-11"}, "", sessionId)
		return
	}
	if s.RequestStop() {
		// 第二次（或更多次）：升级为强制中断
		s.SendProgress(conf.AiEventInfo,
			conf.LangStr("ai.ManagerEv-04", "已强制终止（放弃在途请求）: ")+reason, "", "", "", "", "")
		s.Cancel()
		return
	}
	// 第一次：优雅停止——等在途请求跑完再收尾。
	// 文案明确告知"还可再点一次强制"，否则用户会以为按钮失灵（尤其请求很慢时）。
	s.SendProgress(conf.AiEventInfo,
		conf.LangStr("ai.ManagerEv-05", "任务被终止: ")+reason+"（正在等待当前在途请求完成；再次点击「终止」可立即强制停止）",
		"", "", "", "", "")
}

// StopTaskByTaskIde 终止某扫描任务下的全部运行中会话（控制器永久删除任务后清理，2026-09-10）。
// 返回终止的会话数；会话 ctx 取消后 Agent 循环按 stopped 收尾。
func (m *ManagerStruct) StopTaskByTaskIde(taskIde string) int {
	m.mu.Lock()
	targets := make([]*Session, 0)
	for sid, s := range m.sessions {
		if s != nil && s.Task.TaskIde == taskIde {
			targets = append(targets, s)
			conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-12"}, "", sid)
		}
	}
	m.mu.Unlock()

	for _, s := range targets {
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.ManagerEv-06", "任务已被控制器永久删除，本会话自动终止"), "", "", "", "", "")
		s.Cancel()
	}
	return len(targets)
}

// SetSessionSandbox 设置会话沙盒权限（2026-09-05 新增，GUI 交互引导切换）
// GUI → 控制器 →（AiCmdSandboxMode）→ 本方法 → Session 运行时生效。
// mode: full=完全访问 / safe=安全模式 / readonly=只读模式 / unattended=无人值守默认 /
// confirm=变更前确认（2026-12-27）；其余值拒绝。
//
// 2026-09-15：改为覆盖 active ∪ parked（复用 sessionByID）——否则「启用继续对话」后
// 在历史任务里切换沙盒权限会被当成"会话不存在"忽略，续聊轮次仍按切换前的权限执行。
func (m *ManagerStruct) SetSessionSandbox(sessionId, mode string) {
	switch mode {
	case "full", "safe", "readonly", "unattended", "confirm":
	default:
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-13"}, "", mode)
		return
	}
	s, ok := m.sessionByID(sessionId)
	if !ok {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-14"}, "", sessionId)
		return
	}
	s.SetSandboxMode(mode)
}

// SetSessionReasoning 设置会话「显示思考过程」开关（2026-09-16 新增）。
// GUI → 控制器 →（AiCmdReasoningMode）→ 本方法 → Session 运行时立即生效。
//
// 与 SetSessionSandbox 同口径**覆盖 active ∪ parked**（复用 sessionByID）：
// 否则「启用继续对话」后在历史任务里切换该开关会被当成"会话不存在"静默忽略。
func (m *ManagerStruct) SetSessionReasoning(sessionId string, enabled bool) {
	s, ok := m.sessionByID(sessionId)
	if !ok {
		conf.LogDebug(conf.LogOption{LangKey: "ai.Manager-15"}, "", sessionId)
		return
	}
	s.SetReasoningEnabled(enabled)
}

// SetSessionModel 设置会话级模型覆盖（2026-09-05 新增，GUI 交互引导切换，仅本会话生效）
// GUI → 控制器 →（AiCmdSetModel）→ 本方法 → Session 运行时生效；其它会话不受影响。
//
// 2026-09-15 两项修复：
//  1. **覆盖 parked（已结束但保留上下文）会话**——历史任务里给已结束会话切模型，此前直接落进
//     "会话不存在"分支静默失败（必须先点「启用继续对话」把它提升回 sessions 才有反应）；
//  2. **结果回执给 GUI**——成功/失败都回 `aiSetModelAck`，控制器扇出给观看者。
//     此前失败只打在 AiAgent 控制台，GUI 永远显示成功（用户以为切了、实际没切）。
func (m *ManagerStruct) SetSessionModel(sessionId, providerName, modelName string) {
	s, ok := m.sessionByID(sessionId)
	if !ok {
		conf.LogInfo(conf.LogOption{LangKey: "ai.Manager-16"}, "", sessionId)
		m.sendModelSwitchAck(conf.AiModelSwitchAck{
			SessionId: sessionId, Ok: false,
			Reason: "会话不存在或上下文已释放（节点可能重启过）：请重新发起任务；" +
				"若该会话已结束，先在历史任务里点「启用继续对话」再切换模型",
		})
		return
	}
	groupName, reason := s.applyModelOverride(providerName, modelName)
	if groupName == "" {
		m.sendModelSwitchAck(conf.AiModelSwitchAck{SessionId: sessionId, Ok: false, Reason: reason})
		return
	}
	provider := s.EffectiveProvider()
	s.LogInfo(conf.LogOption{LangKey: "ai.Manager-17"}, "",
		sessionId, groupName, provider.Model, provider.BaseUrl)
	m.sendModelSwitchAck(conf.AiModelSwitchAck{
		SessionId: sessionId, Ok: true, ProviderName: groupName, ModelName: provider.Model,
	})
}

// sessionByID 按 SessionId 取会话：优先运行中（m.sessions），其次已结束但保留上下文的（m.parked）。
func (m *ManagerStruct) sessionByID(sessionId string) (*Session, bool) {
	if sessionId == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[sessionId]; ok && s != nil {
		return s, true
	}
	if s, ok := m.parked[sessionId]; ok && s != nil {
		return s, true
	}
	return nil, false
}

// sendModelSwitchAck 把模型切换结果回执给控制器（控制器再扇出给观看该会话的 GUI）。
// 控制器按 Command2="aiSetModelAck" 路由，GUI 据此提示成功/失败并回滚下拉显示。
func (m *ManagerStruct) sendModelSwitchAck(ack conf.AiModelSwitchAck) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdSetModelAck,
		"controller", ack.SessionId, conf.AiCmdSetModelAck, ack)
}

// SetSessionStream 开关会话流式输出推送（2026-09-05 新增，GUI 选中该任务才开）
// GUI → 控制器 →（AiCmdStreamCtrl）→ 本方法 → Session.streamEnabled。
// enabled=false 时 LLM 增量静默丢弃（省 AiAgent→控制器→GUI 的 TCP 带宽）。
//
// 2026-09-15：改为覆盖 active ∪ parked（复用 sessionByID）。此前只看 m.sessions，
// 而「启用继续对话」后会话位于 parked —— GUI 选中会话时发的 streamEnabled=true 被静默丢弃，
// 续聊轮次的流式打字机不生效（用户返回查看历史会话时"看着像没在跑"）。
func (m *ManagerStruct) SetSessionStream(sessionId string, enabled bool) {
	s, ok := m.sessionByID(sessionId)
	if !ok {
		// 会话不存在/已释放：静默忽略（GUI 可能对已淘汰的会话发关闭指令）
		return
	}
	s.SetStreamEnabled(enabled)
}

// RunningSessions 当前活跃会话数（调试/展示用）
func (m *ManagerStruct) RunningSessions() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// TotalSessions 累计会话数（自启动起；心跳 TotalTasks 字段使用）
func (m *ManagerStruct) TotalSessions() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.totalSessCount
}

// ============================================================================
// jsonUnmarshal 内部别名（便于统一替换序列化实现）
// ============================================================================

// jsonUnmarshal JSON 反序列化
func jsonUnmarshal(data string, v any) error {
	return json.Unmarshal([]byte(data), v)
}

// agentUUID 当前节点 UUID（结果上报时填充，从全局状态读取）
func agentUUID() string {
	conf.LTcp.Lock()
	defer conf.LTcp.Unlock()
	return conf.GConf.UUID
}

// OnConfigUpdatedForTest 仅测试：直接替换当前配置（生产配置只经 OnConfigUpdated 热更新）
func (m *ManagerStruct) OnConfigUpdatedForTest(h conf.AiHardeningConfig) {
	m.mu.Lock()
	m.cfg.Agent.Hardening = h
	m.mu.Unlock()
}
