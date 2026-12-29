package aiAgent

// manager_resume.go —— 会话续聊的管理器侧实现（2026-09-14 新增）
//
// 与 session_resume.go 的分工：本文件管**会话生命周期与调度**（parked 保留、启用续聊、提示投递、
// 并发限流、启动续聊轮），session_resume.go 管**会话内部状态**（ctx 重武装、提示队列、轮次标记）。
//
// 用户需求（原文）：任务结束后人工查看会话/报告发现还有继续对话的意义，但此前显示"任务已结束，
// 无法引导"，导致无法继续会话 —— 需改为可继续对话（提供「启用」入口），且**人工对话不计入最大轮数**。
//
// ── 状态模型 ──────────────────────────────────────────────────────────────
//   m.sessions：**有回合在跑**的会话（首次执行中 / 人工续聊轮中）
//   m.parked  ：已结束但**保留完整对话上下文**的会话（LRU 上限 maxParkedSessions）
//   Session.armed：用户已点「启用继续对话」（可接收提示；结束态未启用时会给出明确提示）
//
// 典型流程：任务结束 → 进入 parked（armed=false）→ GUI 点「启用继续对话」→ armed=true
// → 用户发送第一条提示 → 从 parked 提升到 sessions + 重武装 ctx → 跑一轮人工续聊（不限轮数）
// → 该轮结束后再次回到 parked（armed 保持 true，可继续追问）。

import (
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// parkSession 把结束的会话移入 parked（保留上下文）；超出上限时按 LRU 淘汰最旧的。
// 同一 SessionId 重复 park 会覆盖且不重复入队；armed 标志保留（已启用的会话可继续追问）。
func (m *ManagerStruct) parkSession(sessionId string, s *Session) {
	if sessionId == "" || s == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.parked == nil {
		m.parked = make(map[string]*Session)
	}
	if _, exists := m.parked[sessionId]; !exists {
		m.parkedOrder = append(m.parkedOrder, sessionId)
	}
	m.parked[sessionId] = s
	for len(m.parkedOrder) > maxParkedSessions {
		oldest := m.parkedOrder[0]
		if oldest == sessionId {
			break // 刚放入的是最旧（极端情况）也不淘汰它
		}
		m.parkedOrder = m.parkedOrder[1:]
		delete(m.parked, oldest)
		conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-01"}, "", maxParkedSessions, oldest)
	}
}

// SendUserHint 投递用户引导提示（GUI 交互引导输入框 / 续聊后的继续追问）。
//
// 三种情形：
//  1. 会话有回合在跑 → 入队，由循环每轮开始前注入为 user 消息（**2026-09-14 修复**：
//     此前提示只进了一个没有真实消费者的遗留队列，用户的引导语实际从未进入 AI 上下文）；
//  2. 会话已结束且**已启用续聊** → 从 parked 提升并立即启动一轮人工续聊（不受最大轮数限制）；
//  3. 会话未启用 / 上下文已释放 → 返回错误，上层据此提示用户（"请先启用继续对话" / "上下文已释放"）。
//
// contextHint（可选，2026-12-27）：带附件时，用户气泡回显用 hint（文字 + 附件名），而真正注入模型的
// 用 contextHint（文字 + 各附件提取出的文本）。不传则两者相同。
func (m *ManagerStruct) SendUserHint(sessionId, hint string, contextHint ...string) error {
	ctx := hint
	if len(contextHint) > 0 && strings.TrimSpace(contextHint[0]) != "" {
		ctx = contextHint[0]
	}
	if sessionId == "" || strings.TrimSpace(ctx) == "" {
		return fmt.Errorf("会话或提示为空")
	}
	m.mu.Lock()
	active := m.sessions[sessionId]
	parked := m.parked[sessionId]
	m.mu.Unlock()

	// 情形 1：有回合在跑 → 入队
	if active != nil && !active.IsFinished() {
		active.EnqueueHint(ctx)
		// 回显用户消息 + 受理状态（2026-09-15）：此前这里只写 AiAgent 控制台日志，
		// GUI 事件流里没有任何痕迹——用户"发完消息界面上什么都不显示"，只能怀疑消息没发出去。
		// 现在发两条：user_hint（用户原话，随历史落盘可回放）+ info（受理结果），
		// 用户既能看到自己说了什么，也能确认已受理、正等待下一轮注入。
		active.SendProgress(conf.AiEventUserHint, hint, "", "", "", "", "")
		active.SendProgress(conf.AiEventInfo, conf.LangStr("ai.manager_resumeEv-01", "当前回合运行中，该提示将在下一轮注入 AI 上下文"), "", "", "", "", "")
		conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-02"}, "", sessionId)
		return nil
	}

	s := active
	if s == nil {
		s = parked
	}
	if s == nil {
		return fmt.Errorf("会话上下文已释放（节点重启或超出保留上限 %d），无法继续", maxParkedSessions)
	}
	if !s.IsArmed() {
		return fmt.Errorf("会话已结束：请先点击「启用继续对话」再发送")
	}
	// 情形 2：已启用 → 提升为活跃 + 重武装 ctx + 以该提示启动一轮
	m.mu.Lock()
	delete(m.parked, sessionId)
	m.removeParkedOrder(sessionId)
	s2 := m.sessions[sessionId]
	if s2 == nil {
		s2 = s
		m.sessions[sessionId] = s2
	}
	m.mu.Unlock()

	s2.ArmForResume(m.timeoutOf(s2))
	// 预算熔断后的补偿窗口（2026-09-15）：上一轮因 token 预算熔断结束时，本轮的窗口已用尽。
	// 用户把预算调大后往往**直接发消息**（GUI 的 armed 仍是上次的 true，不会再点一次「启用」），
	// 若仍按旧基数判定就会再次被同一上限立刻熔断 → "启用了、发消息也没反应、会话一直不动"。
	// 这里消费熔断标记并重开窗口；只补偿一次（消费即清），不放松人工阶段的预算约束。
	if s2.ConsumeBudgetMeltdown() {
		s2.GrantFreshBudget()
		// 用 tokenBudgetText：预算为 0（用户设"不限制"）时打印"不限制"而不是"0"
		conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-03"}, "",
			sessionId, tokenBudgetText(s2.tokenBudget()))
	}
	if !s2.TryStartManualTurn() {
		// 竞态：刚好已有另一回合在跑 → 退化为入队
		s2.EnqueueHint(ctx)
		s2.SendProgress(conf.AiEventUserHint, hint, "", "", "", "", "")
		s2.SendProgress(conf.AiEventInfo, conf.LangStr("ai.manager_resumeEv-01", "当前回合运行中，该提示将在下一轮注入 AI 上下文"), "", "", "", "", "")
		return nil
	}
	s2.EnqueueHint(ctx)
	// 受理即回显（2026-09-15）：user_hint 只在此处发一次，是"用户说过什么"的唯一来源。
	// 不能放到 Agent 循环注入处发——续聊轮要先抢并发信号量（可能排队），回显会被推迟，
	// 用户又回到"发完消息界面上什么都不显示"的状态；而两处都发会产生重复气泡。
	s2.SendProgress(conf.AiEventUserHint, hint, "", "", "", "", "")
	go m.runResumeTurn(sessionId, s2)
	return nil
}

// ResumeSession 启用续聊（GUI「启用继续对话」按钮）：标记会话可续聊并给出可见反馈。
// 不立即启动循环——等用户发送第一条提示（避免用户还没想好问什么时 AI 自己乱跑）。
func (m *ManagerStruct) ResumeSession(sessionId string) error {
	if sessionId == "" {
		return fmt.Errorf("会话为空")
	}
	m.mu.Lock()
	s := m.sessions[sessionId]
	if s == nil {
		s = m.parked[sessionId]
	}
	m.mu.Unlock()
	if s == nil {
		err := fmt.Errorf("会话上下文已释放（节点重启或超出保留上限 %d），无法继续", maxParkedSessions)
		// 回执失败：控制器已把状态置回 running，需由本回执纠正回终态（否则列表长期显示"执行中"）
		sendResumeAck(sessionId, false, err.Error())
		return err
	}
	s.SetArmed(true)
	wasFinished := s.IsFinished()
	// 进入人工模式并换新 ctx（清 Finished、重置 token 基数）——启用后会话即处于"随时可对话"状态；
	// 若用户迟迟不发提示导致该 ctx 超时，SendUserHint 启动回合前会再次 ArmForResume 换新 ctx。
	s.ArmForResume(m.timeoutOf(s))
	// 2026-09-15：用户**显式**点「启用继续对话」= 再给一份 token 预算窗口。
	// 此前只有首次进入人工模式才记基数，会话因预算熔断后即使调大了预算、再点启用，
	// 仍按旧基数判定 → 刚续聊就又被同一个上限熔断（用户实测"启用了也没反应"）。
	// 只在此显式路径重置（不能放进 ArmForResume，否则每发一条提示都会白送预算）。
	s.GrantFreshBudget()
	budget := s.tokenBudget()
	// 已结束的会话收拢到 parked（活跃表只保留"有回合在跑"的会话）
	if wasFinished {
		m.mu.Lock()
		if m.sessions[sessionId] == s {
			delete(m.sessions, sessionId)
		}
		m.mu.Unlock()
		m.parkSession(sessionId, s)
	}
	s.SendProgress(conf.AiEventInfo,
		fmt.Sprintf(conf.LangStr("ai.manager_resumeEv-02", "会话已启用继续对话：可继续向 AI 追问或引导（人工对话不计入最大轮数；本轮 token 预算 %s；发送第一条提示后开始）"),
			tokenBudgetText(budget)),
		"", "", "", "", "")
	sendResumeAck(sessionId, true, "")
	conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-04"}, "", sessionId)
	return nil
}

// sendResumeAck 回执"启用续聊"结果给控制器（Agent → Controller）
func sendResumeAck(sessionId string, ok bool, reason string) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	payload := conf.AiResumeAckPayload{SessionId: sessionId, Ok: ok, Reason: reason}
	_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdResumeAck,
		"controller", sessionId, conf.AiCmdResumeAck, payload)
}

// removeParkedOrder 从 LRU 顺序里摘除（调用方需持有 m.mu）
func (m *ManagerStruct) removeParkedOrder(sessionId string) {
	for i, id := range m.parkedOrder {
		if id == sessionId {
			m.parkedOrder = append(m.parkedOrder[:i], m.parkedOrder[i+1:]...)
			return
		}
	}
}

// runResumeTurn 跑一轮人工续聊（含并发限流：续聊同样占用 AiAgent 并发额度）；
// 结束后把会话收回 parked（armed 保留，便于继续追问）。
func (m *ManagerStruct) runResumeTurn(sessionId string, s *Session) {
	m.mu.Lock()
	sem := m.sem
	m.mu.Unlock()
	if sem != nil {
		sem <- struct{}{}
		defer func() { <-sem }()
	}
	conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-05"}, "", sessionId)
	executeTask(s)
	m.mu.Lock()
	delete(m.sessions, sessionId)
	m.mu.Unlock()
	m.parkSession(sessionId, s)
	conf.LogInfo(conf.LogOption{LangKey: "ai.ManagerResume-06"}, "", sessionId)
}

// timeoutOf 会话单轮的 ctx 超时（沿用任务 TotalTimeoutSec，缺省 60 分钟）。
// 2026-09-15：与轮数/token 预算同口径改为**实时配置优先**——会话因总超时失败后，
// 用户调大超时再「启用继续对话」，续聊轮应立即用上新的超时值。
func (m *ManagerStruct) timeoutOf(s *Session) time.Duration {
	t := time.Duration(s.realtimeAgentConfig().TotalTimeoutSec) * time.Second
	if t <= 0 {
		t = defaultTurnTimeout
	}
	return t
}

// NotifySessionError 向指定会话发送一条 error 事件（2026-09-14 新增）。
// 用途：会话不存在/未启用/上下文已释放等"没有可用的 Session 对象"的场景，
// 也要让 GUI 事件流看到明确原因——此前这类情况静默丢弃，用户以为提示已生效。
// 事件带 sessionId，控制器会转发给该会话的 GUI（不存在则仅落库/忽略）。
func (m *ManagerStruct) NotifySessionError(sessionId, msg string) {
	if sessionId == "" || msg == "" {
		return
	}
	if conf.Call.SendTaskEventToController == nil {
		return
	}
	event := conf.AiProgressEvent{
		SessionId:  sessionId,
		Seq:        0, // 无会话上下文，序号交由控制器按会话补齐
		Type:       conf.AiEventError,
		Content:    msg,
		CreateTime: time.Now().Format("2006-01-02 15:04:05"),
	}
	_ = conf.Call.SendTaskEventToController(conf.AiCmdProgress, event)
}
