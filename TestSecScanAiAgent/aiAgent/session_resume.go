package aiAgent

// session_resume.go —— 会话续聊（2026-09-14 新增）
//
// 背景（用户需求）：任务/会话结束后，人工查看事件流或报告时常常"还有继续对话的意义"，
// 但此前结束态直接禁用了引导输入框，且会话（连同完整对话上下文）在 Manager.RunTask 结束时
// 被 delete 丢弃 —— 用户既无法继续，也无法复用上下文。
//
// 本文件提供"续聊"所需的会话级原语：
//   - ArmForResume：把已结束的会话重新武装（清 finished、换新 ctx/超时、进入人工模式、重置 token 基数）；
//   - EnqueueHint / TakePendingHints：运行中引导提示的注入通道（此前提示只进了一个无人消费的队列，
//     真实会话从未读到，等于用户引导一直是失效的）；
//   - 轮次状态（turnRunning）：区分"已武装空闲"与"循环运行中"，据此决定提示是"启动新一轮"还是"入队注入"。
//
// 设计要点：人工续聊**不受最大轮数限制**（ManualMode 走高上限哨兵），但仍受会话总超时与
// token 预算约束，避免真正失控；再入循环时不重放开场（系统提示词/首轮爬取/浏览器预热），
// 直接沿用既有 Messages 上下文 —— 这正是"续聊"与"重跑"的区别。

import (
	"context"
	"time"
)

// ArmForResume 把已结束的会话重新武装为"可续聊"状态（不启动循环，等用户发第一条提示）。
// timeout<=0 时沿用默认 15 分钟。可重复调用（每次续聊轮都换新 ctx，避免上一轮 release 的取消链影响下一轮）。
func (s *Session) ArmForResume(timeout time.Duration) {
	if timeout <= 0 {
		timeout = defaultTurnTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.mu.Lock()
	oldCancel := s.Cancel
	s.Ctx = ctx
	s.Cancel = cancel
	s.Finished = false // 允许本轮再次 markFinished/上报结果
	if !s.ManualMode {
		// 首次进入人工阶段：给一份新的 token 预算（否则上一轮已烧完预算的会话刚续聊就被熔断）
		s.ManualMode = true
		s.tokenBase = s.TokenUsage
	}
	s.turnRunning = false
	s.mu.Unlock()
	if oldCancel != nil {
		oldCancel() // 释放上一轮 ctx（避免泄漏）
	}
}

// GrantFreshBudget 为人工续聊开一个**新的 token 预算窗口**（2026-09-15 新增）。
//
// 只由用户显式动作（GUI「启用继续对话」→ Manager.ResumeSession）调用，
// **不能**放进 ArmForResume：SendUserHint 在启动每一轮之前也会调 ArmForResume，
// 若在那里重置基数，人工阶段的预算就形同虚设（每发一条提示就白送一份预算）。
//
// 为什么需要：ArmForResume 只在**首次**进入人工模式时把 tokenBase 置为当前用量，
// 此后人工阶段共用同一份预算。会话因"token 预算上限"熔断后，用户在设置里把预算调大、
// 再点「启用继续对话」，基数却仍是旧的 → 刚续聊就被同一个上限再次熔断，表现为
// "启用了、发消息也没反应、会话一直不动"（用户实测）。显式启用时重置基数，
// 配合 Session.tokenBudget() 读取**实时配置**，用户调大预算后即可直接继续跑。
//
// 2026-09-15 补充：另有一条**非显式**路径也会重开窗口——上一轮因预算熔断结束、
// 用户未再点「启用」而是直接发消息（见 markBudgetMeltdown / ConsumeBudgetMeltdown）。
// 两条路径互斥，且都"消费即清"，不会演变成每发一条提示就白送预算。
func (s *Session) GrantFreshBudget() {
	s.mu.Lock()
	s.ManualMode = true
	s.tokenBase = s.TokenUsage
	s.lastTurnMeltedOnBudget = false
	s.mu.Unlock()
}

// markBudgetMeltdown 标记"本轮因 token 预算熔断结束"（由 Agent 主循环的熔断分支调用）。
func (s *Session) markBudgetMeltdown() {
	s.mu.Lock()
	s.lastTurnMeltedOnBudget = true
	s.mu.Unlock()
}

// ConsumeBudgetMeltdown 取走并清除"上一轮因预算熔断结束"的标记，返回是否曾熔断。
//
// 消费方是 Manager.SendUserHint 的人工投递路径：返回 true 表示为本次续聊轮
// 重开一个预算窗口（用户多半已在设置里把预算调大，但没再点「启用继续对话」——
// GUI 的 armed 仍是上一次的 true，界面不会提示再点一次）。
// "消费即清"是刻意设计：只在熔断后的第一次投递补偿，之后的人工轮共享同一份预算，
// 否则人工阶段的预算约束会退化（与 GrantFreshBudget 的注释是同一约束）。
func (s *Session) ConsumeBudgetMeltdown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastTurnMeltedOnBudget {
		return false
	}
	s.lastTurnMeltedOnBudget = false
	return true
}

// EnqueueHint 把一个用户引导提示放入会话队列（运行中由循环逐轮消费）
func (s *Session) EnqueueHint(hint string) {
	if hint == "" {
		return
	}
	s.mu.Lock()
	s.pendingHints = append(s.pendingHints, hint)
	s.mu.Unlock()
}

// TakePendingHints 取走并清空当前积压的引导提示（循环每轮开始前调用）
func (s *Session) TakePendingHints() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pendingHints) == 0 {
		return nil
	}
	out := s.pendingHints
	s.pendingHints = nil
	return out
}

// MarkTurnRunning 标记本轮 Agent 循环的开始/结束
func (s *Session) MarkTurnRunning(running bool) {
	s.mu.Lock()
	s.turnRunning = running
	s.mu.Unlock()
}

// TryStartManualTurn 尝试把会话从"已武装空闲"切换为"本轮运行中"。
// 返回 true 表示调用方应启动一轮人工续聊循环；false 表示已有循环在跑（提示应改为入队）。
func (s *Session) TryStartManualTurn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turnRunning {
		return false
	}
	s.turnRunning = true
	s.Finished = false
	return true
}

// ManualModeOn 是否处于人工续聊模式
func (s *Session) ManualModeOn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ManualMode
}

// TokenUsedThisTurn 本轮（人工续聊起点之后）消耗的 token，用于预算判定
func (s *Session) TokenUsedThisTurn() int {
	s.mu.Lock()
	base := s.tokenBase
	used := s.TokenUsage
	s.mu.Unlock()
	if used < base {
		return used
	}
	return used - base
}

// IsFinished 会话是否已结束（在 m.sessions 中仍被保留的会话可能已结束）
func (s *Session) IsFinished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Finished
}

// SetArmed 标记"用户已启用继续对话"
func (s *Session) SetArmed(v bool) {
	s.mu.Lock()
	s.armed = v
	s.mu.Unlock()
}

// IsArmed 是否已启用继续对话
func (s *Session) IsArmed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.armed
}
