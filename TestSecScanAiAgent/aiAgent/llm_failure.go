package aiAgent

// ============================================================================
// llm_failure.go —— LLM 连续失败的可观测与收尾（2026-09-15 新增）
// ============================================================================
// 背景（用户实测）：服务商持续限流（HTTP 429）时，审计自动 POC 这类**逐条处理**的阶段
// 会把每次 LLM 失败吞进 `failCnt` 与一行控制台日志后 `continue`，会话照常"跑完"并回一份
// 看起来正常的汇总。现象是：**GUI 上一直没有数据/报告，用户必须去翻 AiAgent 日志才知道
// 服务商挂了**。参考 Codex 等工具的做法，错误必须"带原因、带归属、带下一步"地冒到界面上，
// 而不是只在被扫侧的日志里。
//
// 本文件提供两件事：
//  1) 统一漏斗 `chatLLM`：所有"以会话身份发起"的 LLM 调用都走它，成功清零、失败累计；
//  2) 阈值熔断：连续失败达到 `llmFailAbortStreak` 立刻
//     ①向 GUI 推一条 error 事件（含原因与处置建议）②置 llmAbortMsg 要求主循环收尾成 failed
//     —— 控制器据此把 `ai_agent_task.Status=failed` + `ErrorMsg` 落库，GUI 历史会话即可见。
//
// 为什么是"连续"而不是"累计"：网络抖动/限流偶发失败是正常的（LLM.go 内部已退避重试），
// 只有**连续**失败才说明服务商真的不可用；成功一次即清零，避免长会话被历史失败误判。
// ============================================================================

import (
	"context"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// llmFailAbortStreak 连续失败多少次判定"服务商持续不可用"并终止会话。
// 取 10：小于常见"单条发现重试 + 数次 POC 轮次"的规模（不会误杀正常抖动），
// 又足够小到不让会话在服务商挂掉后空转几十分钟。
const llmFailAbortStreak = 10

// llmFailAbortStreakAuth 认证/配置类错误的连续失败阈值（远低于通用阈值）。
//
// 为什么单独一档：401(未认证)/403(无权限)/404(端点或模型不存在) 属**确定性错误**——
// Key 错就是错，重试与继续逐条打都毫无意义，只会把整个阶段拖满。
// 用户实测：审计自动验证 50 条候选 × 远端每次约 12 秒才回 401 ≈ **10 分钟界面静默、零提示**。
// 取 3 是折中（容忍一次代理抖动/Key 轮换窗口），但把 10 分钟压到约 40 秒。
const llmFailAbortStreakAuth = 3

// isNonRetryableLLMError 判断"重试无意义"的认证/配置类错误（不含 429 限流——那是可恢复的）。
func isNonRetryableLLMError(errText string) bool {
	t := strings.ToLower(errText)
	for _, code := range []string{"http 401", "http 403", "http 400", "http 404"} {
		if strings.Contains(t, code) {
			return true
		}
	}
	return strings.Contains(t, "unauthorized") || strings.Contains(t, "invalid api key") ||
		strings.Contains(t, "未认证") || strings.Contains(t, "登录已过期") ||
		// 本地配置类确定性错误（2026-09-16）：baseUrl/model 没配时，重试 10 次与重试 1 次
		// 结果完全一样，只会把阶段超时耗光。与鉴权错误同级（熔断阈值也一并收紧为 3）。
		strings.Contains(t, "配置不完整")
}

// llmFailStreakLimit 本次错误适用的熔断阈值。
func llmFailStreakLimit(errText string) int {
	if isNonRetryableLLMError(errText) {
		return llmFailAbortStreakAuth
	}
	return llmFailAbortStreak
}

// SetLLMPhase 标注当前所处阶段（供错误文案定位"卡在哪一步"）。空则用「AI 会话」。
func (s *Session) SetLLMPhase(phase string) {
	s.mu.Lock()
	s.llmPhase = phase
	s.mu.Unlock()
}

// llmPhaseName 当前阶段名（无则「AI 会话」）
func (s *Session) llmPhaseName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.llmPhase) == "" {
		return "AI 会话"
	}
	return s.llmPhase
}

// llmPhaseRaw 当前阶段名原文（空 = 主循环；台账用，不套「AI 会话」默认文案）
func (s *Session) llmPhaseRaw() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.TrimSpace(s.llmPhase)
}

// chatLLM 以会话身份调用 LLM 并记账（所有会话内 LLM 调用的统一入口）。
// 调用方在 err != nil 时可用 s.LLMAbortReason() 判断是否已被判定"服务商持续失败"。
//
// 2026-09-16：接入**用户可配置重试**（默认 10 次、每次间隔 6 秒，见 llm_retry.go）。
// 三个关键性质：
//   - 每次尝试前重新解析服务商配置（`EffectiveProvider`）→ **重试期间切换模型立即生效**；
//   - 等待分片进行且检查 `StopRequested` → 用户点「停止」最多 250ms 内终止重试；
//   - 熔断按"逻辑调用"记账：重试全部用尽才算一次失败，否则 10 次重试会瞬间打满熔断阈值。
func (s *Session) chatLLM(ctx context.Context, provider conf.AiProviderConfig,
	messages []chatMessage, tools []llmToolDef, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	caller := s.newLLMCaller(provider)
	start := time.Now()
	msg, tokens, err := caller.Call(ctx, messages, tools, onDelta, onReasoning)
	// 估算计费（2026-12-20，见 llm_usage_estimate.go）：服务商不返回 / 明显少报用量时按请求体估算，
	// 否则 maxTokensPerTask 熔断对这类服务商形同虚设。只对成功调用生效——失败调用（网络断、限流）
	// 在服务商侧多半没有计费，重试期间按估算计会把预算白白烧光。
	estimated := false
	if err == nil {
		tokens, estimated = reconcileCallTokens(tokens, messages, tools, msg)
	}
	// 用量台账（2026-12-20，见 llm_usage_ledger.go）：每次调用一行，攒批上报控制器落库
	noteLLMUsageRow(s.Task.SessionId, s.Task.TaskIde, provider.Model, s.llmPhaseRaw(), tokens, estimated, time.Since(start), err)
	// 按模型记一次用量（第三轮 T7，见 telemetry.go）：失败也记，结果卡里能看到各模型的花销
	s.noteModelUsage(provider.Model, tokens, err != nil)
	if err != nil {
		s.noteLLMFailure(err)
		return msg, tokens, err
	}
	s.noteLLMSuccess()
	return msg, tokens, nil
}

// noteLLMSuccess 一次成功调用：连续失败清零（累计数保留，供报告统计）。
func (s *Session) noteLLMSuccess() {
	s.mu.Lock()
	s.llmFailStreak = 0
	s.mu.Unlock()
}

// noteLLMFailure 一次失败调用：累计连续失败次数与原因；达到阈值时返回 true（已熔断）。
// 熔断动作只执行一次（首次达阈值时向 GUI 发 error 事件并记录 llmAbortMsg）。
func (s *Session) noteLLMFailure(err error) bool {
	if err == nil {
		return false
	}
	text := strings.TrimSpace(err.Error())

	s.mu.Lock()
	s.llmFailStreak++
	s.llmFailTotal++
	s.llmLastErrText = text
	streak, total := s.llmFailStreak, s.llmFailTotal
	alreadyAborted := s.llmAbortMsg != ""
	limit := llmFailStreakLimit(text)
	abort := streak >= limit
	if abort && !alreadyAborted {
		s.llmAbortMsg = fmt.Sprintf("LLM 连续失败 %d 次：%s", streak, text)
	}
	s.mu.Unlock()

	if abort && !alreadyAborted {
		// 事件外发在锁外（SendProgress 会走 TCP，不能持会话锁）
		phase := s.llmPhaseName()
		s.LogInfo(conf.LogOption{LangKey: "ai.LlmFailure-01"}, "",
			streak, limit, s.Task.SessionId, phase, text)
		s.SendProgress(conf.AiEventError, buildLLMFailureNotice(phase, streak, total, text, limit),
			"", "", "", "", "")
	}
	return abort
}

// LLMAbortReason 会话是否已因"服务商持续失败"被要求终止；空=正常。
func (s *Session) LLMAbortReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.llmAbortMsg
}

// LLMFailStats 返回 (当前连续失败次数, 累计失败次数, 最近错误文本)，供报告/日志使用。
func (s *Session) LLMFailStats() (int, int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.llmFailStreak, s.llmFailTotal, s.llmLastErrText
}

// buildLLMFailureNotice 组装给 GUI 的错误事件文案：
// 一句话说明**在哪个阶段、发生了什么、影响、怎么处置**（避免用户只看到一串 HTTP 状态码）。
func buildLLMFailureNotice(phase string, streak, total int, lastErr string, limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, conf.LangStr("ai.llm_failure-01", "【%s】LLM 连续失败 %d 次（阈值 %d，本会话累计 %d 次），判断为服务商不可用/限流，已终止本会话以免继续空转。"),
		phase, streak, limit, total)
	fmt.Fprintf(&b, conf.LangStr("ai.llm_failure-02", "\\n最后错误：%s"), truncateText(lastErr, 300))
	b.WriteString("\n请依次检查：①「AI 渗透代理 → AI 设置」的服务商 baseUrl / API Key / 模型名是否正确；")
	b.WriteString("②该服务商是否限流（429）或余额不足；③网络与代理（内网需配出网代理）。")
	b.WriteString("排查后重跑任务，或在任务历史里对运行中的会话切换服务商。")
	if isNonRetryableLLMError(lastErr) {
		b.WriteString("\n提示：这是**认证/配置类确定性错误**（重试无用），阈值已自动收紧为 3 次。")
	}
	return b.String()
}

// llmFailAbortErrMsg 熔断时写进结果 ErrorMsg 的一句话（落库 `ai_agent_task.ErrorMsg`，
// GUI 历史会话直接展示这一行）。
func llmFailAbortErrMsg(reason, lastErr string) string {
	msg := strings.TrimSpace(reason)
	if msg == "" {
		msg = "LLM 连续失败，会话已终止"
	}
	if t := strings.TrimSpace(lastErr); t != "" && !strings.Contains(msg, t) {
		msg += "；最后错误：" + t
	}
	return msg
}

// llmRetryHintFor 依据错误文本给出可操作提示（失败报告/事件文案复用）。
// 只做关键词匹配，不引入额外依赖。
func llmRetryHintFor(errText string) string {
	t := strings.ToLower(errText)
	switch {
	case strings.Contains(t, "429") || strings.Contains(t, "rate_limit") || strings.Contains(t, "rate limited"):
		return "服务商限流（HTTP 429）：降低并发或稍后重试，也可在「AI 设置」切换到其它服务商组。"
	case strings.Contains(t, "401") || strings.Contains(t, "403") || strings.Contains(t, "unauthorized") || strings.Contains(t, "invalid api key"):
		return "鉴权失败（HTTP 401/403）：请核对 API Key 是否有效、是否与 baseUrl 匹配。"
	case strings.Contains(t, "404"):
		return "接口不存在（HTTP 404）：请核对 baseUrl（通常应包含 /v1）与模型名。"
	case strings.Contains(t, "timeout") || strings.Contains(t, "deadline exceeded") || strings.Contains(t, "context deadline"):
		return "请求超时：检查网络/代理连通性，或调大浏览器与 LLM 相关超时配置。"
	case strings.Contains(t, "no such host") || strings.Contains(t, "connection refused") || strings.Contains(t, "dial tcp"):
		return "网络不可达：检查 DNS/端口/防火墙，内网环境需在「AI 设置」配置出网代理。"
	case strings.Contains(t, "余额") || strings.Contains(t, "insufficient") || strings.Contains(t, "quota"):
		return "额度不足：请为该服务商充值或更换 API Key。"
	default:
		return "请检查「AI 设置」中的服务商配置与网络连通性后重试。"
	}
}

// llmNow 便于测试注入时间（当前仅用于日志时间戳）
var llmNow = time.Now
