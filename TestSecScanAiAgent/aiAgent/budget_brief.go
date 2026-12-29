package aiAgent

import (
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// budget_brief —— 预算态势块（2026-12-19 新增，借鉴 ARTEX planner 的时间预算块）
// ============================================================================
// 此前模型不知道"还剩多少"：只有最后一轮的收尾提醒和临近上限的上报提醒，直到被叫停的
// 那一轮才知情，前期把步数花在广度探索与参数枚举上（真实模型实测，见 AI.md 5.108）。
//
// ARTEX 每个规划轮都输出 remaining_seconds，剩余低于预算 25% 时切"专注模式"：只做聚焦的
// 利用/验证，不再做广度探索。这里同构实现：
//   - 每轮 LLM 调用前注入一行（追加在消息尾部，不动前缀，不影响提示词缓存）；
//   - 剩余步数或剩余时间任一低于 25% → 追加专注语句；
//   - 剩余时间下限 1 秒（避免把 0 当成"不限"）；人工续聊轮数不限时只显示时间。
// 开关：TSS_AI_BUDGET_BRIEF=0 关闭（默认开）。
// ============================================================================

// budgetFocusRatio 剩余预算低于这个比例进入专注模式
const budgetFocusRatio = 0.25

// budgetBriefEnabled 是否注入预算态势块
func budgetBriefEnabled() bool {
	return hardSwitch("TSS_AI_BUDGET_BRIEF", "budgetBrief", true)
}

// budgetRemainder 剩余比例：步数与时间取较小者；两者都未知时返回 (1, false)
func budgetRemainder(step, maxSteps int, deadline time.Time, total time.Duration) (float64, bool) {
	ratio, known := 1.0, false
	if maxSteps > 0 && maxSteps < unlimitedAgentSteps {
		ratio, known = float64(maxSteps-step)/float64(maxSteps), true
	}
	if !deadline.IsZero() && total > 0 {
		tr := time.Until(deadline).Seconds() / total.Seconds()
		if tr < 0 {
			tr = 0
		}
		if !known || tr < ratio {
			ratio = tr
		}
		known = true
	}
	return ratio, known
}

// budgetBriefForStep 渲染本轮的预算态势块；关闭或无可展示内容时返回空串
func (s *Session) budgetBriefForStep(step, maxSteps int) string {
	if !budgetBriefEnabled() {
		return ""
	}
	var parts []string
	stepsKnown := maxSteps > 0 && maxSteps < unlimitedAgentSteps
	if stepsKnown {
		parts = append(parts, fmt.Sprintf(conf.LangStr("ai.BudgetBrief-03", "%d 轮"), maxSteps-step))
	}
	var deadline time.Time
	var total time.Duration
	if s.Ctx != nil {
		deadline, _ = s.Ctx.Deadline()
	}
	// 总时长口径与 RefreshTurnDeadline 一致：配置 0 时回落 defaultTurnTimeout
	total = defaultTurnTimeout
	if t := s.realtimeAgentConfig().TotalTimeoutSec; t > 0 {
		total = time.Duration(t) * time.Second
	}
	if !deadline.IsZero() {
		remain := time.Until(deadline)
		if remain < time.Second {
			remain = time.Second
		}
		parts = append(parts, fmt.Sprintf(conf.LangStr("ai.BudgetBrief-04", "%d 秒"), int(remain.Round(time.Second).Seconds())))
	}
	if len(parts) == 0 {
		return ""
	}

	head := fmt.Sprintf(conf.LangStr("ai.BudgetBrief-05", "第 %d 轮"), step)
	if stepsKnown {
		head = fmt.Sprintf(conf.LangStr("ai.BudgetBrief-01", "第 %d/%s 轮"), step, maxStepsText(maxSteps))
	}
	// 服务商不在流式响应里返回 usage 时累计值恒为 0（真实联调实测：15 次调用只记到 24 token），
	// 此时"累计消耗 0 token"对模型是误导——不显示 token 段。
	var line string
	if used := s.tokenUsage(); used > 0 {
		line = fmt.Sprintf(conf.LangStr("ai.BudgetBrief-02", "【预算态势】%s；剩余约 %s；累计消耗 %d token。"),
			head, strings.Join(parts, " / "), used)
	} else {
		line = fmt.Sprintf(conf.LangStr("ai.BudgetBrief-07", "【预算态势】%s；剩余约 %s。"), head, strings.Join(parts, " / "))
	}

	if ratio, known := budgetRemainder(step, maxSteps, deadline, total); known && ratio < budgetFocusRatio {
		line += conf.LangStr("ai.BudgetBrief-06", "剩余预算已不足四分之一：进入专注模式——停止广度探索与参数枚举，只做聚焦的验证与上报；未验证完的假设按 abandoned 关闭，确认的漏洞立即上报。")
	}
	return line
}

// tokenUsage 累计 token（加锁读）
func (s *Session) tokenUsage() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TokenUsage
}
