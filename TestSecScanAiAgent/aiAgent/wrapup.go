package aiAgent

import (
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// wrapup —— 两层收尾（2026-12-19 新增，借鉴 ARTEX 的 settlement / wrap-up）
// ============================================================================
// 此前：轮数耗尽 / token 预算熔断 → 会话直接 failed，已推理出的结论只能靠事后一次
// 独立 LLM 调用"看着轨迹猜"补写失败报告（fail_report_llm.go）。用户实测里最常见的
// 失败形态正是这个——"跑到 25 轮失败，报告里什么都没有"。
//
// ARTEX 的做法是预算耗尽前进入**强制收尾**：只允许写回类工具（上报/记录/结束），
// 写回类工具永不被预算拒绝。这里分两层：
//   1. 轮次收尾（轻量）：最后一轮注入"不要再发新请求，立即上报并 finish"；
//   2. 强制收尾回合（settlement）：循环因轮数/预算结束后，额外最多 3 次 LLM 调用，
//      工具表只保留 finish / report_vuln / ledger / audit_findings，直到 finish 成功。
// 收尾回合不计入 maxSteps；它沿用会话 token 计量但不触发预算熔断。
// 失败报告的 LLM 补写路径保留为收尾回合也没能 finish 时的兜底。
// ============================================================================

const settlementMaxRounds = 3

// settlementTools 收尾回合可用的工具（全部是写回类，不触碰目标）
var settlementTools = map[string]bool{
	"finish": true, "report_vuln": true, "ledger": true, "audit_findings": true,
}

// wrapupFinalTurnNudge 轮次收尾提醒（最后一轮注入）
const wrapupFinalTurnNudge = "【系统提醒·最后一轮】本轮是最后一次机会：**不要再发起新的探测请求**。" +
	"立即做三件事：① 已确认但未 report_vuln 的漏洞，现在上报；② 没验证完的，不要猜结论，" +
	"在报告里如实写「未完成验证」及卡在哪里；③ 调用 finish 提交结论与报告。零发现也是合法结果，如实说明即可。"

// stagnationNudge 停滞提醒正文（后面跟态势面板）
const stagnationNudge = "【系统提醒·停滞】你已连续多轮没有任何新进展（没有新事实、新端点或新上报）。" +
	"请**不要**再用同样的方法重复尝试；按下面的态势换一条路：换一个未测的攻击链/端点，" +
	"或对已登记的盲区（scope.untested）补测，或换一类漏洞假设；确实无可测的，关闭相关假设并 finish。"

// settlementPrompt 强制收尾回合的开场指令
const settlementPrompt = "【系统指令·强制收尾】本任务已达到轮数或预算上限，主循环结束。现在是**收尾回合**：" +
	"你只能调用 finish / report_vuln / ledger / audit_findings，不能再发任何探测请求。\n" +
	"请按顺序完成：\n" +
	"1. 回顾此前全部观察：凡有实际证据证明可利用、但尚未 report_vuln 的漏洞，**现在逐条上报**；\n" +
	"2. 用 ledger 把仍开放的假设关闭：有结论的写 confirmed/refuted/blocked，没做完的写 abandoned（不要写 exhausted）；\n" +
	"3. 调用 finish：conclusion 如实概括（验证了什么、确认了什么、哪些没验证完）；risk_confirmed 只在证据充分时为 true；" +
	"report 按规范写全四段，没验证完的部分明确标注「未完成验证」。\n" +
	"没有确认任何漏洞也是合法结果——如实写，不要为了「有产出」而夸大或编造。"

// runSettlement 执行强制收尾回合。返回 (结果, 是否以 finish 收尾)。
func (s *Session) runSettlement() (conf.AiTaskResult, bool) {
	if stop, _ := s.stopSignal(); stop {
		return conf.AiTaskResult{}, false
	}
	// 工具表临时收敛到写回类工具（保持原顺序），结束后恢复——
	// 不能让"收尾时只能上报"的状态泄漏到人工续聊。
	orig := s.Tools
	kept := make([]*Tool, 0, len(settlementTools))
	for _, t := range orig {
		if settlementTools[t.Name] {
			kept = append(kept, t)
		}
	}
	if getToolByName(kept, "finish") == nil {
		return conf.AiTaskResult{}, false // 连 finish 都没有：无从收尾
	}
	s.mu.Lock()
	s.Tools = kept
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.Tools = orig
		s.mu.Unlock()
	}()

	s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.Wrapup-01", "进入强制收尾回合：只允许上报/记录/结束，直到提交结论（最多 3 轮）"), "", "", "", "", "")
	s.appendUserMessage(settlementPrompt)

	toolDefs := make([]llmToolDef, 0, len(kept))
	for _, t := range kept {
		toolDefs = append(toolDefs, t.llmSchema())
	}

	for round := 1; round <= settlementMaxRounds; round++ {
		if stop, _ := s.stopSignal(); stop {
			return conf.AiTaskResult{}, false
		}
		reply, tokens, err := s.chatLLM(s.Ctx, s.EffectiveProvider(), s.snapshotMessages(), toolDefs, nil, nil)
		if err != nil {
			s.LogDebug(conf.LogOption{LangKey: "ai.Wrapup-02"}, "", round, err)
			return conf.AiTaskResult{}, false
		}
		s.addToken(tokens)

		calls := reply.ToolCalls
		if len(calls) == 0 {
			// 文本兜底：小模型常把 tool_call 写进正文
			names := make([]string, 0, len(kept))
			for _, t := range kept {
				names = append(names, t.Name)
			}
			calls = parseContentToolCalls(reply.Content, names)
		}
		if len(calls) == 0 {
			s.AppendAssistant(reply)
			s.appendUserMessage("（系统提示：收尾回合里你没有调用工具。请立即调用 finish 提交结论与报告。）")
			continue
		}
		s.AppendAssistant(reply)
		for _, call := range calls {
			result := s.executeToolCall(call)
			if call.Function.Name == "finish" && result.Success {
				args := parseFinishArgs(call.Function.Arguments)
				res := s.finishResultFromArgs(args, conf.AiTaskDone)
				res.Conclusion = truncateText(res.Conclusion, 2*1024)
				res.ReportMarkdown = truncateText(res.ReportMarkdown, 512*1024)
				// 如实标注：这份报告由强制收尾回合产出（主循环未能在上限内正常结束）
				res.ReportMarkdown = wrapupReportNote + res.ReportMarkdown
				if strings.TrimSpace(res.Conclusion) == "" {
					res.Conclusion = conf.LangStr("ai.Wrapup-03", "任务达到轮数/预算上限，已在强制收尾回合提交结论")
				}
				return res, true
			}
			s.AppendToolResult(call.ID, call.Function.Name, result.Output)
		}
	}
	return conf.AiTaskResult{}, false
}

// wrapupReportNote 强制收尾报告的抬头说明
const wrapupReportNote = "> 说明：本任务在达到轮数/预算上限前未能正常结束，以下内容由强制收尾回合基于已有观察生成；" +
	"标注「未完成验证」的部分尚未得出结论。\n\n"

// terminalReason 终止原因归类（供日志与 GUI 展示；与 AiTaskResult.ErrorMsg 并存）
func terminalReason(status, errMsg string, settled bool) string {
	switch {
	case settled:
		return "settled"
	case status == conf.AiTaskDone:
		return "done"
	case status == conf.AiTaskStopped:
		return "stop"
	case errMsg == "":
		return "unknown"
	case strings.Contains(errMsg, "token 预算上限"):
		return "token_budget"
	case strings.Contains(errMsg, "LLM 调用失败"):
		return "llm_error"
	case strings.Contains(errMsg, "仍未得出结论"):
		return "max_steps"
	default:
		return "timeout"
	}
}

// settlementDone 是否应进入强制收尾（只有"跑满了/预算到了"才值得；用户主动停止与 LLM 故障不进）
func shouldSettle(status, errMsg string) bool {
	if status == conf.AiTaskStopped {
		return false
	}
	return strings.Contains(errMsg, "仍未得出结论") || strings.Contains(errMsg, "token 预算上限")
}
