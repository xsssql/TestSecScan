package aiAgent

import (
	"context"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/scanfilter"
)

// ============================================================================
// Agent —— ReAct 风格主循环
// ============================================================================
// 循环模型（思考→行动→观察，直至模型调用 finish 或触达限制）：
//   1. 组装消息（system + 任务上下文 + 历史）与工具定义，调用 LLM；
//   2. 返回纯文本  → 视为模型未按规范收尾，提示其调用 finish 后继续；
//   3. 返回 tool_calls → 逐个执行：
//        白名单校验（SafeGuard）→ 权限分级处理（warn 提示/无人值守策略/人工确认 AwaitConfirm）
//        → 执行 → 发送观察事件；
//   4. 调用了 finish → 解析结论，组装 AiTaskResult 上报，循环结束。
// 限制兜底：maxSteps 轮数 / 总超时（ctx）/ 用户终止（ctx）/ finish 前上下文裁剪。
// ============================================================================

// defaultAgentMaxSteps 引擎默认最大轮数（全局 maxSteps 未配置/非法时）
const defaultAgentMaxSteps = 25

// unlimitedAgentSteps 「不限制」哨兵值：审计会话可配 0=不限制，实际仍受会话总超时
// （TotalTimeoutSec）与单任务 token 预算（MaxTokensPerTask）约束，不会真正无限跑。
const unlimitedAgentSteps = 1 << 30

// effectiveMaxSteps 本会话生效的最大轮数（2026-09-14）。
// 审计相关会话（任务级且启用代码审计）优先用 AuditMaxSteps：
//   - 0 = 不限制（unlimitedAgentSteps）
//   - >0 = 该值
//   - <0/未配置 = 沿用全局 MaxSteps
//
// 普通渗透 / 漏洞验证会话仍用全局 MaxSteps（<=0 回退默认 25）。
// 依据：代码审计要对几十上百条发现逐条核验，25 轮远远不够（用户实测会话因此耗尽轮数失败）。
//
// 2026-09-15：轮数上限改读**实时配置**（liveConfig 优先、回落创建时快照），与 tokenBudget 同口径。
// 理由与此前修复的 token 预算问题同源：会话因"最大轮数"失败后，用户调大轮数再「启用继续对话」，
// 若仍按旧快照判定就会立刻再次失败（用户反馈"调了配置但对这个会话没用"）。
// 注意：常规（非人工续聊）会话仍严格受该上限约束 —— 只是取值的来源变为最新配置。
func (s *Session) effectiveMaxSteps() int {
	cfg := s.realtimeAgentConfig()
	steps := cfg.MaxSteps
	if steps <= 0 {
		steps = defaultAgentMaxSteps
	}
	if s.Task.AuditEnabled || s.Task.AuditOnly {
		switch {
		case cfg.AuditMaxSteps > 0:
			steps = cfg.AuditMaxSteps
		case cfg.AuditMaxSteps == 0:
			steps = unlimitedAgentSteps
		}
	}
	return steps
}

// realtimeAgentConfig 本会话生效的 Agent 运行限制：**实时配置优先**，不可用时回落创建时快照。
//
// 与 TokenBudget/EffectiveProvider 同一口径（见 Session.tokenBudget）；Browser / 审计等
// 其余配置段仍保持"创建时快照"语义（任务中途行为不变），这里只覆盖"用户会中途调、调完
// 期望立即生效"的几个运行限制（轮数 / token 预算 / 单会话超时 / 确认超时 / 沙盒与无人值守策略）。
//
// 2026-09-15 修正可用性判据：此前用"四个数值字段是否全为 0"判断实时配置是否可用，用户把
// MaxSteps / AuditMaxSteps / TotalTimeoutSec / MaxTokensPerTask **全部设为 0**（语义是
// "不限制/用默认"）时，整份实时配置被静默忽略——连带 DefaultSandbox / UnattendedPolicy /
// ConfirmTimeoutSec 这些同属实时口径的字段也退回快照（用户反馈"改了配置保存、运行中会话不生效"
// 的残余成因）。现以 liveConfigReady（控制器是否已下发过配置）为准，与配置内容无关；
// liveConfigReady 为 nil（单测直接注入 liveConfig）时按"已就绪"处理，保持既有行为。
func (s *Session) realtimeAgentConfig() conf.AiAgentRunConfig {
	if s.liveConfig != nil && (s.liveConfigReady == nil || s.liveConfigReady()) {
		return s.liveConfig().Agent
	}
	return s.Config.Agent
}

// effectiveDefaultSandbox 本会话生效的**全局默认**沙盒模式（实时配置优先）。
//
// 与 Agent.DefaultSandbox 的解析顺序配合：会话级覆盖（sandboxPerm）优先级更高，
// 调用方仅在会话未设置覆盖时使用本值；环境变量/legacy DangerConfirm 兜底留在调用方。
// 2026-09-15：此前直接读创建时快照，用户在设置页把默认沙盒从 safe 改成 full 后，
// 运行中会话的下一次危险动作仍要人工确认（"改了不生效"）。
func (s *Session) effectiveDefaultSandbox() string {
	return s.realtimeAgentConfig().DefaultSandbox
}

// effectiveDangerConfirm legacy 兜底开关（实时配置优先，2026-09-15）
func (s *Session) effectiveDangerConfirm() bool {
	return s.realtimeAgentConfig().DangerConfirm
}

// maxStepsText 轮数展示文本（不限制时显示「不限」，用于日志与进度事件）
func maxStepsText(n int) string {
	if n >= unlimitedAgentSteps {
		return "不限"
	}
	return fmt.Sprintf("%d", n)
}

// turnModeText 本轮运行模式文本（人工续聊 / 常规任务），用于日志
func turnModeText(manual bool) string {
	if manual {
		return "人工续聊"
	}
	return "常规任务"
}

// executeTask 运行一次完整的 Agent 循环（由 Manager.RunTask 在独立协程调用）
func executeTask(s *Session) {
	maxSteps := s.effectiveMaxSteps()
	// 阶段名（2026-09-15）：LLM 失败文案里带上"卡在哪一步"，用户不必再翻日志猜测
	if s.Task.AuditOnly {
		s.SetLLMPhase("代码审计会话")
	} else {
		s.SetLLMPhase("AI 渗透验证")
	}
	// 人工续聊（2026-09-14）：结束时用户可「启用继续对话」继续会话。
	// 此时**不受最大轮数限制**（用户明确要求人工对话不算入轮数上限），
	// 仍受会话总超时与 token 预算约束；且**跳过开场**（系统提示词/首轮爬取/浏览器预热都已做过，
	// 重复执行会把上下文搞乱并浪费一次爬取）。
	manual := s.ManualModeOn()
	if manual {
		maxSteps = unlimitedAgentSteps
	}
	// 回合结束后回到"空闲"状态：人工续聊可继续追问（下一轮由 SendUserHint 触发）；
	// 对常规任务无副作用（其 turnRunning 本就是 false）。
	defer s.MarkTurnRunning(false)
	// 2026-09-12：任务生命周期日志（关键级，始终打印）——此前只有事件流，控制台看不到任务在跑什么
	s.LogInfo(conf.LogOption{LangKey: "ai.Agent-01"}, "",
		s.Task.SessionId, s.Task.VulnDetail.VulnName, s.Task.VulnDetail.URL,
		s.EffectiveProvider().Model, maxStepsText(maxSteps), turnModeText(manual))
	if manual {
		s.SendProgress(conf.AiEventInfo,
			fmt.Sprintf(conf.LangStr("ai.AgentEv-01", "会话已重新启用，继续人工对话（模型 %s，轮数不限；人工对话不计入最大轮数）"),
				s.EffectiveProvider().Model), "", "", "", "", "")
	}
	// 过程事件：任务开始（含技能/提示词来源标识）——仅首次执行时发，续聊的"已重新启用"见上
	if !manual {
		skillDesc := "全量工具"
		if len(s.SkillTools) > 0 {
			skillDesc = fmt.Sprintf("%d 个工具（技能限定）", len(s.SkillTools))
		}
		// 埋点（2026-09-17）：关键点——会话开始。工作流导图的**根节点**读这条载荷：
		// 会话名 + 目标域名（任务级审计会话的会话记录里没有 URL 字段，只能由埋点带过去）。
		s.SendMilestone(conf.AiEventInfo, conf.AiMsSession,
			fmt.Sprintf("任务开始: %s | %s（模型 %s，最大 %s 轮，技能: %s）",
				s.Task.VulnDetail.VulnName, s.Task.VulnDetail.URL, s.EffectiveProvider().Model, maxStepsText(maxSteps), skillDesc),
			"",
			map[string]any{
				"title":  s.Task.VulnDetail.VulnName,
				"target": auditFirstTarget(s),
				"model":  s.EffectiveProvider().Model,
				"skills": skillDesc,
			})
	}

	// 开场（仅首次执行）：初始消息 / 审计发现注入 / 首轮爬取 / 浏览器预热。
	// 人工续聊（manual）直接沿用既有 Messages 上下文，全部跳过——否则会把系统提示与开场
	// 指令重复插入，既浪费 token 又可能让模型认为"任务重启"而重头再来。
	if !manual {
		// 初始消息：系统提示词（优先用户选择的提示词） + 任务上下文
		systemMsg := buildSystemMessage(s.Task)
		if s.PromptContent != "" {
			// 用户选定的提示词组正文覆盖默认系统提示词
			systemMsg.Content = s.PromptContent
		}
		s.Messages = []chatMessage{systemMsg, buildTaskUserMessage(s.Task)}

		// 代码审计粗筛发现注入（五期，2026-08-29）：Agent 循环开始前若已有 findings，
		// 把概览以 user 消息插入作为第 3 条消息，引导 AI 用 audit_findings 工具逐条验证
		if findings := s.auditFindingsSnapshot(); len(findings) > 0 {
			s.AppendAssistant(chatMessage{Role: "assistant", Content: "（系统提示：代码审计粗筛已发现 " + fmt.Sprintf("%d", len(findings)) + " 条候选漏洞，请用 audit_findings 工具逐条验证。）"})
			s.Messages = append(s.Messages, chatMessage{Role: "user", Content: buildAuditFindingsPrompt(findings)})
		}

		// 任务级 AI 渗透开场（2026-09-13）：先按任务种子 URL 做一轮「入口收集 + 爬取」，
		// 把站点 URL / 接口 / 表单清单注入会话，要求 AI **先评估哪些 URL 最可能有问题**，再开始渗透。
		// 仅任务级会话且有种子 URL 时执行；爬取失败不阻断任务（AI 仍可用 crawl_site/http_request 自行探测）。
		s.crawlFirstOpening(s.Ctx)

		// 浏览器操控模式：开局再以一条 user 消息强化执行方式（2026-09-13）。
		// 系统提示词末尾已有锁定条款，这里再强化一次——实测模型默认倾向 http_request，双重约束更稳。
		if s.Task.TaskLevel && s.Task.PreferBrowserControl {
			s.Messages = append(s.Messages, chatMessage{Role: "user", Content: buildBrowserControlDirective()})
		}

		// 浏览器操控模式：勾选「优先使用浏览器操控请求」时拉起有头浏览器窗口，便于观察 AI 操作。
		// 非任务级/未勾选/全局无头为空操作；失败不阻断任务。
		s.prewarmBrowser(s.Ctx)
	}

	// 工具定义转 LLM 格式
	toolDefs := make([]llmToolDef, 0, len(s.Tools))
	for _, t := range s.Tools {
		toolDefs = append(toolDefs, t.llmSchema())
	}

	var finalResult conf.AiTaskResult
	var finalStatus string
	var finalErrMsg string

	// ── 主循环 ────────────────────────────────────────────────
loop:
	for step := 1; step <= maxSteps; step++ {
		// 取消/超时/用户请求停止检查
		// 2026-09-16：改用 stopSignal() —— 除 ctx 取消外还要识别"用户已请求停止"
		// （优雅停止第一阶段不取消 ctx，只置位标志，故必须单独判）。
		if stop, why := s.stopSignal(); stop {
			finalStatus = conf.AiTaskStopped
			finalErrMsg = why
			break loop
		}

		// 上下文裁剪（步数多时压缩早期观察）
		s.TrimMessages()

		// 用户引导提示注入（2026-09-14 修复）：GUI「交互引导」输入框发出的提示此前只进了一个
		// 没有任何真实消费者的队列（唯一消费者是遗留的占位工作流，且只是打日志），
		// 即**用户的引导语从未进入 AI 上下文**。现改为在每轮 LLM 调用前取走并作为 user 消息注入。
		//
		// 2026-09-15：注入时补发 info 事件（"已采纳"）——投递侧（SendUserHint）已经发过
		// user_hint 回显（用户原话）。此处**只发 info**：同一提示在两处都发 user_hint 会产生重复气泡。
		// 两条事件前后呼应：投递回显证明"收到了"，这条证明"已进入 AI 上下文"。
		for _, hint := range s.TakePendingHints() {
			s.Messages = append(s.Messages, chatMessage{Role: "user", Content: buildUserHintMessage(hint)})
			s.LogInfo(conf.LogOption{LangKey: "ai.Agent-02"}, "", s.Task.SessionId, len(hint))
			s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-02", "已采纳用户引导提示，本轮上下文已更新"), "", "", "", "", "")
		}

		// 发现即上报提醒（2026-09-14）：模型倾向"全部测完最后统一上报"，而会话可能因最大轮数/
		// 超时随时终止，延迟上报的发现会永久丢失。全程未上报时每 5 轮提醒一次，临近最大轮数再提醒，
		// 见 immediate_report.go。
		if shouldNudgeImmediateReport(step, maxSteps, s.reportedVulnCount()) {
			s.Messages = append(s.Messages, chatMessage{Role: "user", Content: immediateReportNudge})
			s.LogDebug(conf.LogOption{LangKey: "ai.Agent-03"}, "", step, maxSteps, s.reportedVulnCount())
		}

		// 思考：调用 LLM
		snapshot := s.snapshotMessages()
		s.LogDebug(conf.LogOption{LangKey: "ai.Agent-04"}, "", step, maxSteps, len(snapshot), len(toolDefs))
		llmStart := time.Now()
		reply, tokens, err := s.chatLLM(s.Ctx, s.EffectiveProvider(), snapshot, toolDefs, s.streamDeltaCB(), s.streamReasoningCB())
		if err != nil {
			// **先判"是不是用户/系统主动结束"（2026-09-16 修复）**：
			// 硬取消（强制停止）会掐断在途请求，此时 chatLLM 返回 `context canceled`。
			// 旧代码把它一律当"LLM 调用失败"并附上"请检查服务商配置与网络连通性"——
			// 既误判了性质（不是服务商故障），又给了错误指引（配置没问题）。
			// 现按"停止信号优先"归类：ctx 取消 / 已请求停止 → stopped + 如实原因，不带服务商提示。
			if stop, why := s.stopSignal(); stop {
				finalStatus = conf.AiTaskStopped
				finalErrMsg = why
				s.LogDebug(conf.LogOption{LangKey: "ai.Agent-05"}, "", step, time.Since(llmStart).Round(time.Millisecond), err)
				break loop
			}
			// 真正的 LLM 错误：网络/限流/Key 失效等，直接失败结束。
			// 文案带上"可操作的下一步"——该串会落库到 ai_agent_task.ErrorMsg，
			// GUI 历史会话直接展示，用户不必再去翻 AiAgent 日志（2026-09-15）。
			finalStatus = conf.AiTaskFailed
			finalErrMsg = "LLM 调用失败: " + err.Error() + "。" + llmRetryHintFor(err.Error())
			s.LogDebug(conf.LogOption{LangKey: "ai.Agent-06"}, "", step, time.Since(llmStart).Round(time.Millisecond), err)
			break loop
		}
		s.LogDebug(conf.LogOption{LangKey: "ai.Agent-07"}, "",
			step, time.Since(llmStart).Round(time.Millisecond), tokens, len(reply.Content), len(reply.ToolCalls))
		s.addToken(tokens)

		// Token 预算熔断：超出单任务预算强制结束（防 LLM 费用失控）。
		// 人工续聊按"本轮用量"判定（TokenUsedThisTurn 扣掉续聊起点的基数），
		// 否则上一轮已烧掉预算的会话刚续聊就会被立刻熔断。
		//
		// 判定收在 budgetExceeded 纯函数里（2026-09-16）：`budget > 0` 这道守卫**不能省**——
		// tokenBudget() 返回 0 = 用户显式「不限制」，少了守卫时 `used > 0` 第一轮就成立，
		// 设 0 反而**秒熔断**（与用户意图正好相反）。抽成函数后单测能直接打到生产判定，
		// 而不是"测试里照抄一遍条件"（那样改坏生产代码测试也不会红）。
		if budget := s.tokenBudget(); budgetExceeded(budget, s.TokenUsedThisTurn()) {
			// 标记"本轮因预算熔断结束"：本轮的窗口已用尽，而 GrantFreshBudget 只在用户显式
			// 点「启用继续对话」时重置。若用户接着直接发消息（GUI 的 armed 仍是上一次的 true，
			// 不会再次点启用），会话会被同一上限反复熔断 → "启用了、发消息也没反应"。
			// 置此标记后由下一次人工投递提示重开一个窗口（见 Manager.SendUserHint）。
			s.markBudgetMeltdown()
			finalStatus = conf.AiTaskFailed
			finalErrMsg = fmt.Sprintf("已达到单任务 token 预算上限(%d)，强制结束（当前已消耗 %d；可在「AI 渗透代理 → 设置 → 代理运行限制」调大「Token 预算/任务」，调大后直接在本会话继续对话即可，无需重跑任务）", budget, s.TokenUsedThisTurn())
			break loop
		}

		// 思考内容展示（模型可能同时给文本+工具调用）
		if strings.TrimSpace(reply.Content) != "" {
			s.SendProgress(conf.AiEventThought, truncateText(reply.Content, 4*1024), "", "", "", "", "")
		}

		// 无工具调用：先尝试 content 文本兜底解析（Ollama / 小模型常把 tool_call 写进 content）
		// 支持整段 hex/base64 编码 或 function_name({...}) 括号配对格式
		if len(reply.ToolCalls) == 0 {
			knownNames := make([]string, 0, len(s.Tools))
			for _, t := range s.Tools {
				knownNames = append(knownNames, t.Name)
			}
			fallbackCalls := parseContentToolCalls(reply.Content, knownNames)
			if len(fallbackCalls) > 0 {
				// content 已作为 thought 展示过；现在记录 assistant 消息并执行兜底调用。
				// 2026-09-12 关键修复：必须把解析出的 tool_calls 挂回 assistant 消息——
				// 否则历史是「无 tool_calls 的 assistant + role=tool 的结果」，违反 OpenAI 协议，
				// 服务商（LiteLLM 代理）会返回 400：Messages with role 'tool' must be a
				// response to a preceding message with 'tool_calls'。
				reply.ToolCalls = fallbackCalls
				s.AppendAssistant(reply)
				finished := false
				for _, call := range fallbackCalls {
					if stop, why := s.stopSignal(); stop {
						finalStatus = conf.AiTaskStopped
						finalErrMsg = why
						break loop
					}
					result := s.executeToolCall(call)
					if call.Function.Name == "finish" && result.Success {
						args := parseFinishArgs(call.Function.Arguments)
						finalResult = s.finishResultFromArgs(args, conf.AiTaskDone)
						finalResult.Conclusion = truncateText(finalResult.Conclusion, 2*1024)
						finalResult.ReportMarkdown = truncateText(finalResult.ReportMarkdown, 512*1024)
						s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-03", "任务完成: ")+finalResult.Conclusion, "", "", "", "", "")
						finished = true
						break
					}
					s.AppendToolResult(call.ID, call.Function.Name, result.Output)
				}
				if finished {
					finalStatus = conf.AiTaskDone
					break loop
				}
				continue
			}

			// 解析失败：走原提示路径
			s.AppendAssistant(reply)
			s.Messages = append(s.snapshotMessages(), chatMessage{
				Role:    "user",
				Content: "（系统提示：你没有调用任何工具。若已有结论请调用 finish 工具提交报告；否则请调用工具继续验证。）",
			})
			continue
		}

		// 有工具调用：先记录 assistant 消息（含 tool_calls），再逐个执行
		s.AppendAssistant(reply)

		finished := false
		for _, call := range reply.ToolCalls {
			// 每个工具执行前检查一次：优雅停止时会在当前工具跑完后于此处退出
			if stop, why := s.stopSignal(); stop {
				finalStatus = conf.AiTaskStopped
				finalErrMsg = why
				break loop
			}

			result := s.executeToolCall(call)

			// finish 工具：构建最终结果并退出
			if call.Function.Name == "finish" && result.Success {
				args := parseFinishArgs(call.Function.Arguments)
				status := conf.AiTaskDone
				finalResult = s.finishResultFromArgs(args, status)
				finalResult.Conclusion = truncateText(finalResult.Conclusion, 2*1024)
				finalResult.ReportMarkdown = truncateText(finalResult.ReportMarkdown, 512*1024)
				s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-03", "任务完成: ")+finalResult.Conclusion, "", "", "", "", "")
				finished = true
				break
			}

			// 普通工具：把观察结果回填历史，供模型下一步决策
			s.AppendToolResult(call.ID, call.Function.Name, result.Output)
		}
		if finished {
			finalStatus = conf.AiTaskDone
			break loop
		}
	}

	// 循环耗尽（未 finish）：用已有轨迹做降级总结
	if finalStatus == "" {
		finalStatus = conf.AiTaskFailed
		// 明确"受哪个轮数上限限制"，让用户在事件流/报告里直接看懂并知道去哪调
		limitName := "最大轮数"
		if s.Task.AuditEnabled || s.Task.AuditOnly {
			limitName = "代码审计最大对话轮数"
		}
		finalErrMsg = fmt.Sprintf("已达到%s(%s)仍未得出结论（可在「AI 渗透代理 → 设置 → 代理运行限制」调大，或填 0=不限制）",
			limitName, maxStepsText(maxSteps))
	}

	// 统一失败原因事件（2026-09-14）：所有非正常结束路径（最大轮数 / LLM 调用失败 / token 超预算 /
	// 总超时 / 用户终止）都在事件流末尾补一条 error 事件——GUI 据此在会话尾部渲染「失败原因」气泡。
	// 此前只有 LLM 失败与 token 超预算两条路径发事件，最大轮数耗尽/用户终止时事件流看不到原因，
	// 用户「根本不知道到底因为什么失败的」。
	if finalStatus != conf.AiTaskDone && finalErrMsg != "" {
		s.SendProgress(conf.AiEventError, finalErrMsg, "", "", "", "", "")
	}

	// 失败/终止收尾对账（2026-09-14）：正常 finish 的对账在 executeFinish 内完成；
	// 这里覆盖**未走到 finish** 的终止路径（达到最大轮数 / LLM 调用失败 / 总超时 / 用户终止），
	// 否则这些会话中"已确认但未上报"的发现会随会话失败永久丢失。
	// 用户实测：任务级会话确认了命令注入 RCE 却因最大轮数失败，扫描结果里完全没有该 RCE。
	if finalStatus != conf.AiTaskDone {
		if n, names := reconcileSessionFindings(s); n > 0 {
			s.SendProgress(conf.AiEventInfo,
				fmt.Sprintf(conf.LangStr("ai.AgentEv-04", "会话未正常结束，收尾对账：发现 %d 条已确认但未进入扫描结果的漏洞，已自动补报 → %s"), n, names),
				"", "", "", "", "")
			s.LogInfo(conf.LogOption{LangKey: "ai.Agent-08"}, "", s.Task.SessionId, finalStatus, n, names)
		}
	}

	// ── 结果上报 ──────────────────────────────────────────────
	if finalStatus != conf.AiTaskDone {
		finalResult = s.buildFailResult(finalStatus, finalErrMsg)
		// 失败报告：**优先用一次独立 LLM 调用补充生成**（不受会话轮数/Token 预算限制），
		// 生成失败才回退到 buildFailResult 的确定性汇总（并在报告里注明"未调用 LLM"）。
		// 目的：把 AI 已推理出但未 report_vuln 的"可疑漏洞"写进报告供人工确认（见 fail_report_llm.go）。
		s.enrichFailResultWithLLM(&finalResult)
	}

	// 标记结束（防重复）并发送结果
	if s.markFinished() {
		if conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdResult, finalResult)
		}
	}
	s.LogInfo(conf.LogOption{LangKey: "ai.Agent-09"}, "",
		s.Task.SessionId, finalStatus, s.TokenUsage, truncateText(finalResult.Conclusion, 200))

	// 释放资源（浏览器等）
	s.release()
}

// executeToolCall 执行单个工具调用（含白名单校验与危险确认），返回结果
// 该函数只负责执行编排，具体能力在各 tool_*.go 的 Execute 内实现。
func (s *Session) executeToolCall(call llmToolCall) ToolResult {
	toolName := call.Function.Name
	args, _ := parseToolArgs(call.Function.Arguments)

	tool := getToolByName(s.Tools, toolName)
	if tool == nil {
		// 工具名不在 Skill 白名单：直接拒绝（避免 AI 调用被禁用的工具）
		msg := "错误: 工具 " + toolName + " 不在当前技能白名单内（可用: " + s.toolNameList() + "）。请调整思路或调用 finish 总结。"
		s.SendProgress(conf.AiEventError, msg, toolName, "", "", "", "")
		return ToolResult{Success: false, Output: msg}
	}

	// 动作事件（GUI 展示 AI 想做什么）
	argsJson := truncateText(argsToString(args), 2*1024)
	// 带 Ref（2026-09-17）：AI 针对某条审计发现调工具（如 audit_findings 的 detail/update，
	// 参数里带 id=f-0001）时，工作流导图把这次调用挂到**该漏洞分支**下，而不是按位置猜。
	s.SendProgressRef(conf.AiEventAction, conf.LangStr("ai.AgentEv-05", "调用工具 ")+toolName, toolName, argsJson,
		argsGetString(args, "url"), "", auditRefFromToolArgs(args))
	// 工具调用开始：记录**起始时刻**，结束行才能带上真实耗时。
	// （用户反馈"AI 调用工具的日志太简陋"——原先只有"执行工具 X 参数=Y"与
	//  "工具 X 结果: success=…"，看不出这一步花了多久、输出多大、被哪一档权限放行。）
	toolStart := time.Now()
	s.LogDebug(conf.LogOption{LangKey: "ai.Agent-10"}, "", toolName, truncateForLog(argsJson, 300))

	// ── 禁止技能预检查（2026-09-03 新增，aiFun.AiTaskReceiver 注入检查器）──
	// 在白名单与权限分级之前生效：禁止技能是任务级硬约束，比 PermConfirm 更优先
	if s.ToolBlockChecker != nil {
		if blocked, reason := s.ToolBlockChecker(toolName, argsJson); blocked {
			msg := "工具 [" + toolName + "] 被任务级禁止技能策略拦截。原因：" + reason +
				"。请换用其它思路继续验证，或调用 finish 总结已有发现。"
			s.SendProgress(conf.AiEventWarn, conf.LangStr("ai.AgentEv-06", "禁止技能拦截: ")+toolName+" - "+reason, toolName, argsJson, "", "", "")
			s.addStep(map[string]any{
				"step": "banned_skill_block", "tool": toolName, "args": argsJson,
				"reason": reason, "time": time.Now().Format("15:04:05"),
			})
			return ToolResult{Success: false, Output: msg}
		}
	}

	// ── 全局扫描过滤规则门禁（2026-09-21）───────────────────
	// 与"禁止技能"同层、同样在权限分级之前：命中写操作/文件上传/SQL 类规则的请求【不发送】。
	// 这是用户要求的"扫描前门禁"在 AI 侧的同构落点——AI 会自主枚举路径与参数，
	// 一次任务可能发出成百上千个请求，风险面与扫描节点一致。
	if rule, blocked := GateToolCall(toolName, args); blocked {
		desc := scanfilter.Describe(rule)
		msg := "工具 [" + toolName + "] 被全局扫描过滤规则拦截（规则：" + desc +
			"）。该请求可能导致目标数据被写入/删除/导入/修改，已跳过未发送。" +
			"请改用只读方式验证，或调用 finish 总结已有发现。"
		s.SendProgress(conf.AiEventWarn,
			conf.LangStr("ai.ScanFilter-05", "全局扫描过滤规则拦截: ")+toolName+" - "+desc,
			toolName, argsJson, argsGetString(args, "url"), "", "")
		s.addStep(map[string]any{
			"step": "scan_filter_block", "tool": toolName, "args": argsJson,
			"rule": desc, "time": time.Now().Format("15:04:05"),
		})
		return ToolResult{Success: false, Output: msg}
	}

	// ── 已学到的写链接门禁（2026-09-21 增补）───────────────
	// 与上一条同层：规则只覆盖"本次请求的 URL/体"，而页面上的写按钮链接往往还没被请求过。
	// 这里检查本次要访问的地址是否命中（或**相似于**）之前从响应页面里枚举出的写链接，
	// 命中即拦下——这就是"枚举写链接 → 在整个任务里找相似链接 → 剔除"在 AI 侧的同构实现。
	for _, ctx := range toolCallContexts(toolName, args) {
		src, blocked := s.LearnedLinkBlocked(ctx.URL)
		if !blocked {
			continue
		}
		msg := "工具 [" + toolName + "] 被全局扫描过滤规则拦截：目标地址 " + ctx.URL +
			" 与此前从页面里枚举出的写操作链接相似（来源：" + src + "）。" +
			"访问它可能改动/清空目标数据，已跳过未发送。请改用只读方式验证，或调用 finish 总结已有发现。"
		s.SendProgress(conf.AiEventWarn,
			conf.LangStr("ai.ScanFilter-06", "全局扫描过滤规则拦截(相似写链接): ")+toolName+" - "+ctx.URL,
			toolName, argsJson, ctx.URL, "", "")
		s.addStep(map[string]any{
			"step": "scan_filter_link_block", "tool": toolName, "args": argsJson,
			"url": ctx.URL, "source": src, "time": time.Now().Format("15:04:05"),
		})
		return ToolResult{Success: false, Output: msg}
	}

	// ── 沙盒权限分级处理（2026-09-01 三档）───────────────────
	perm := classifyToolPerm(tool, args)
	// 权限裁决留痕（2026-09-18）：把"这一档是多少、当时沙盒是什么模式"写进日志。
	// 排查"AI 声称执行了、目标却没收到请求"时，先看这一行就知道是不是被权限挡了 ——
	// 这是原先最缺的一环（只有拒绝时才有提示，放行时无痕迹）。
	s.LogDebug(conf.LogOption{LangKey: "ai.Agent-13"}, "", toolName, int(perm), s.SandboxMode())

	// ── 会话沙盒权限（2026-09-05 新增，GUI 交互引导左下角切换，运行时生效）──
	// readonly=只读模式：非只读工具（PermWarn/PermConfirm）直接拒绝
	sandbox := s.SandboxMode()
	if sandbox == "readonly" && perm != PermSafe {
		msg := "当前会话为只读模式（沙盒权限），工具 [" + toolName + "] 非只读操作已被拒绝。" +
			"请改用 GET 请求/文件读取/正则提取等只读方式继续，或调用 finish 总结已有发现。"
		s.SendProgress(conf.AiEventWarn, conf.LangStr("ai.AgentEv-07", "只读模式拦截: ")+toolName, toolName, argsJson, "", "", "")
		s.addStep(map[string]any{
			"step": "sandbox_readonly_block", "tool": toolName, "args": argsJson,
			"time": time.Now().Format("15:04:05"),
		})
		return ToolResult{Success: false, Output: msg}
	}

	// 高危提示级（PermWarn）：发 warn 红色高亮事件告知 GUI，但不阻塞、直接放行执行
	if perm == PermWarn {
		s.SendProgress(conf.AiEventWarn,
			fmt.Sprintf(conf.LangStr("ai.AgentEv-08", "高危动作提示: 工具 [%s] 将产生外发网络行为，已按策略自动放行"), toolName),
			toolName, argsJson, argsGetString(args, "url"), "", "")
	}

	// 完全用户确认级（PermConfirm）：危险写操作
	// 2026-09-05 起受「有效沙盒模式」调制，解析顺序：会话覆盖（交互引导切换）>
	// 全局默认 Agent.DefaultSandbox（设置页：full/safe/unattended）> legacy DangerConfirm。
	//   full=自动放行（留痕，不进确认）
	//   safe=强制确认；无人值守时直接拒绝（无人在 GUI 前，最安全）
	//   unattended=有人值守确认；无人值守按 UnattendedPolicy（deny/allow/skip）处理
	// 2026-09-15：全局默认与 legacy 兜底都改读**实时配置**——用户在设置页改默认沙盒/无人值守策略
	// 后，运行中会话的下一次危险动作即按新策略处理（此前锁在创建时快照，改了不生效）。
	if perm == PermConfirm {
		effective := sandbox
		if effective == "" {
			effective = s.effectiveDefaultSandbox()
			if effective == "" {
				if s.effectiveDangerConfirm() {
					effective = "safe"
				} else {
					effective = "full"
				}
			}
		}
		if effective == "full" {
			s.SendProgress(conf.AiEventWarn,
				fmt.Sprintf(conf.LangStr("ai.AgentEv-09", "完全访问模式：危险工具 [%s] 已自动放行（留痕）"), toolName),
				toolName, argsJson, argsGetString(args, "url"), "", "")
			s.addStep(map[string]any{
				"step": "sandbox_full_allow", "tool": toolName, "args": argsJson,
				"time": time.Now().Format("15:04:05"),
			})
		} else if effective == "safe" || effective == "unattended" {
			if s.Task.Unattended {
				if effective == "safe" {
					// 安全模式 + 无人值守：直接拒绝（无人在 GUI 前，最安全兜底）
					msg := "安全模式禁止无人值守执行危险工具。请调整思路：换用只读方式（GET 请求/文件读取/正则提取）继续验证，或调用 finish 总结已有发现。"
					s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-10", "安全模式拒绝危险动作: ")+toolName, toolName, "", "", "", "")
					s.addStep(map[string]any{"step": "unattended_deny", "tool": toolName, "args": argsJson, "time": time.Now().Format("15:04:05")})
					return ToolResult{Success: false, Output: msg}
				}
				// 无人值守默认：按 Agent.UnattendedPolicy（deny/allow/skip）处理
				switch s.unattendedPolicy() {
				case "allow":
					// 自动放行但留痕：步骤轨迹记录 unattended_allow 便于事后审计
					s.SendProgress(conf.AiEventWarn,
						fmt.Sprintf(conf.LangStr("ai.AgentEv-11", "无人值守模式：危险工具 [%s] 已按策略自动放行（留痕）"), toolName),
						toolName, argsJson, argsGetString(args, "url"), "", "")
					s.addStep(map[string]any{"step": "unattended_allow", "tool": toolName, "args": argsJson, "time": time.Now().Format("15:04:05")})
				case "skip":
					msg := "无人值守模式已跳过该危险工具（unattendedPolicy=skip）。请换用只读方式继续，或调用 finish 总结已有发现。"
					s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-12", "无人值守跳过危险动作: ")+toolName, toolName, "", "", "", "")
					s.addStep(map[string]any{"step": "unattended_skip", "tool": toolName, "args": argsJson, "time": time.Now().Format("15:04:05")})
					return ToolResult{Success: false, Output: msg}
				default: // deny（默认）：拒绝并引导 AI 换安全路径
					msg := "无人值守模式禁止执行危险工具（unattendedPolicy=deny）。请调整思路：换用只读方式（GET 请求/文件读取/正则提取）继续验证，或调用 finish 总结已有发现。"
					s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-13", "无人值守拒绝危险动作: ")+toolName, toolName, "", "", "", "")
					s.addStep(map[string]any{"step": "unattended_deny", "tool": toolName, "args": argsJson, "time": time.Now().Format("15:04:05")})
					return ToolResult{Success: false, Output: msg}
				}
			} else {
				// 有人值守：弹窗等待 GUI 人工确认（超时按拒绝处理，见 AwaitConfirm）
				pendingId := fmt.Sprintf("%s-%s", s.Task.SessionId, call.ID)
				s.SendProgress(conf.AiEventConfirmReq,
					fmt.Sprintf(conf.LangStr("ai.AgentEv-14", "AI 请求执行危险动作 [%s]，等待人工确认"), toolName),
					toolName, argsJson, argsGetString(args, "url"), "", pendingId)

				approved := s.AwaitConfirm(pendingId)
				if !approved {
					msg := "用户拒绝了本次危险动作（或确认等待超时）。请调整思路：换用只读方式继续验证，或调用 finish 总结已有发现。"
					s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-15", "用户拒绝危险动作: ")+toolName, toolName, "", "", "", "")
					s.addStep(map[string]any{"step": "confirm_rejected", "tool": toolName, "args": argsJson, "time": time.Now().Format("15:04:05")})
					return ToolResult{Success: false, Output: msg}
				}
				s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-16", "用户已批准危险动作: ")+toolName, toolName, "", "", "", "")
			}
		}
	}

	// ── 执行工具 ─────────────────────────────────────────────
	// 统一取消传播包装：工具内部阻塞（HTTP 等不支持 context）时，
	// ctx 取消/超时也能立刻返回，不拖住 Agent 主循环
	result := runToolWithCtx(s.Ctx, func() ToolResult {
		return tool.Execute(s.Ctx, args, s)
	})

	// 观察结果事件（含截图则单独发一条，保证 GUI 能内联展示）
	s.SendProgress(conf.AiEventObservation, result.Output, toolName, "", result.URL, "", "")

	// ── 写链接学习（2026-09-21 增补）────────────────────────
	// 从本次工具返回的页面内容里枚举写操作链接并记住，后续对相似链接的请求会被拦下。
	// 位置放在观察事件之后、结果入上下文之前：即使工具"失败"（如 404 页面）也照样学习——
	// 报错页里同样可能有后台导航链接。学习是纯内存操作，失败不影响主流程。
	if n := s.LearnWriteLinksFromBody(result.URL, result.Output); n > 0 {
		s.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-07"}, "",
			toolName, result.URL, n, s.LearnedWriteLinkCount())
	}

	// 工具调用结束：带**耗时 + 输出字节数**（排查"卡在哪一步/为什么慢"时最先要看的两项）
	s.LogDebug(conf.LogOption{LangKey: "ai.Agent-11"}, "",
		toolName, result.Success, len(result.Output), time.Since(toolStart))
	if result.Screenshot != "" {
		shot := result.Screenshot
		if len(shot) > maxScreenshotBytes {
			s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.AgentEv-17", "截图过大未展示"), toolName, "", result.URL, "", "")
		} else {
			s.SendProgress(conf.AiEventScreenshot, conf.LangStr("ai.AgentEv-18", "浏览器截图"), toolName, "", result.URL, shot, "")
		}
	}
	s.addStep(map[string]any{
		"step": "action", "tool": toolName, "args": argsJson,
		"success": result.Success, "url": result.URL, "time": time.Now().Format("15:04:05"),
	})

	return result
}

// snapshotMessages 消息历史快照（LLM 调用需稳定副本），并做角色配对完整性修复
func (s *Session) snapshotMessages() []chatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := make([]chatMessage, len(s.Messages))
	copy(snapshot, s.Messages)
	return sanitizeMessagesForLLM(snapshot)
}

// sanitizeMessagesForLLM 修复对话历史的「role=tool 配对」完整性（2026-09-12 新增）。
//
// OpenAI 兼容协议要求：role="tool" 的消息必须紧跟在一个声明了对应 tool_call_id 的
// assistant(tool_calls) 消息之后。历史可能因两类原因出现孤儿 tool 消息：
//  1. content 文本兜底解析路径曾漏挂 tool_calls（已在 Agent 主循环修正）；
//  2. 上下文裁剪 TrimMessages 丢弃了早期的 assistant 消息、只留下尾部的 tool 结果。
//
// 部分服务商（如 LiteLLM 代理、部分国内网关）对此**严格校验并直接返回 400**：
//
//	Messages with role 'tool' must be a response to a preceding message with 'tool_calls'
//
// 本函数：① 过滤没有前置声明的孤儿 tool 消息；② assistant 的 tool_calls 只保留有对应
// tool 结果的（避免"声明了但没回答"被拒）；③ 去掉 tool_calls 后内容为空的 assistant 消息丢弃。
func sanitizeMessagesForLLM(msgs []chatMessage) []chatMessage {
	if len(msgs) == 0 {
		return msgs
	}
	// 先统计存在对应 tool 结果的调用 ID
	hasResp := make(map[string]bool)
	for _, m := range msgs {
		if m.Role == "tool" && m.ToolCallID != "" {
			hasResp[m.ToolCallID] = true
		}
	}
	declared := make(map[string]bool)
	out := make([]chatMessage, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case "assistant":
			if len(m.ToolCalls) > 0 {
				kept := make([]llmToolCall, 0, len(m.ToolCalls))
				for _, tc := range m.ToolCalls {
					if tc.ID != "" && hasResp[tc.ID] {
						kept = append(kept, tc)
						declared[tc.ID] = true
					}
				}
				m.ToolCalls = kept
			}
			// 去掉 tool_calls 后既无内容也无调用的 assistant 消息无意义，丢弃
			if len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) == "" {
				continue
			}
			out = append(out, m)
		case "tool":
			// 只保留有前置声明的 tool 结果；孤儿 tool 消息丢弃
			if m.ToolCallID != "" && declared[m.ToolCallID] {
				out = append(out, m)
			}
		default:
			out = append(out, m)
		}
	}
	return out
}

// toolNameList 可用工具名列表（错误提示用）
func (s *Session) toolNameList() string {
	names := make([]string, 0, len(s.Tools))
	for _, t := range s.Tools {
		names = append(names, t.Name)
	}
	return strings.Join(names, ", ")
}

// parseToolArgs 解析模型给的工具参数 JSON（失败返回空 map）
func parseToolArgs(argsJSON string) (map[string]any, error) {
	args := make(map[string]any)
	if strings.TrimSpace(argsJSON) == "" {
		return args, nil
	}
	err := jsonUnmarshal(argsJSON, &args)
	if err != nil {
		return args, err
	}
	return args, nil
}

// classifyCtxError 把 context 错误转成可读文本
func classifyCtxError(err error) string {
	switch {
	case err == context.Canceled:
		return "任务已被用户终止"
	case err == context.DeadlineExceeded:
		return "任务总超时"
	default:
		return err.Error()
	}
}

// executeFinish finish 工具的执行函数
// 注意：finish 的真实处理在 Agent 主循环（executeTask）内特殊分支完成——
// 循环检测到 finish 调用后直接解析参数构建最终结果并结束任务，不会走到通用工具执行路径。
// 这里保留一个最小实现仅为满足工具注册表签名（若循环层漏判则兜底返回成功文本）。
func executeFinish(_ context.Context, args map[string]any, s *Session) ToolResult {
	out := "结论已提交（finish）"
	// 会话收尾对账（2026-09-13）：把本会话"已确认但未进入扫描结果"的发现自动补报，
	// 杜绝"报告里有漏洞、扫描结果里没有"的静默丢失（见 reconcile.go）。
	if s != nil {
		if n, names := reconcileSessionFindings(s); n > 0 {
			s.SendProgress(conf.AiEventInfo,
				fmt.Sprintf(conf.LangStr("ai.AgentEv-19", "收尾对账：发现 %d 条已确认但未进入扫描结果的漏洞，已自动补报 → %s"), n, names),
				"", "", "", "", "")
			s.LogInfo(conf.LogOption{LangKey: "ai.Agent-12"}, "", s.Task.SessionId, n, names)
			out = fmt.Sprintf("结论已提交（finish）；收尾对账已自动补报 %d 条未上报漏洞到扫描结果", n)
		}
	}
	return ToolResult{Success: true, Output: out}
}
