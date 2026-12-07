package aiAgent

// ============================================================================
// llm_retry.go —— LLM 调用的「用户可配置重试」（2026-09-16 新增）
// ============================================================================
//
// 背景（用户实测）：会话直接失败，**看不到任何重试**：
//
//	LLM 调用失败: LLM 业务错误: 请求暂时未能完成，请稍后重试。
//
// 原因：已有的两层重试都在**传输层**，覆盖不到这一类错误——
//   - `sendWithRetry`：只在「发送/响应头」阶段重试网络错误与 429/5xx（最多 3 次）；
//   - `Chat` 内的 `maxChatAttempts`：只重试「流建立后卡死/中断」（`isRetryableStreamErr`）。
//
// 而**业务错误**（HTTP 200 + 响应体或 SSE 流里的 `error` 对象，服务商文案如"请求暂时未能完成，
// 请稍后重试"）不属于上述任何一类 → 直接冒到会话层 → 连续 10 次即熔断失败（见 llm_failure.go）。
// 这类错误恰恰是**最该重试**的：服务商自己在文案里就写着"请稍后重试"。
//
// 用户诉求（原话要点）："需要增加重试次数，默认 10 次，每次间隔 6 秒，
// 用户可以在重试的过程中切换模型，或者终止重试。"
//
// ============================================================================
// 设计要点（三条，对应上面两个诉求）
// ============================================================================
//  1. **重试放在会话层**（`Session.chatLLM`），不是传输层：只有会话层才知道
//     "用户是否已请求停止"与"会话级模型覆盖是否变了"——这正是"重试期间可切换模型 / 可终止"
//     能够成立的根据。传输层拿到的是一份 `AiProviderConfig` 值拷贝，改不了、也停不掉。
//  2. **每次尝试前重新解析服务商配置**（`Session.EffectiveProvider()`）：用户在重试过程中
//     切换模型/服务商，**下一次尝试立刻用新的**，不必等会话重启。同理，停止标志一置位，
//     等待中的重试立刻中断（等待是分片睡眠，不是一次性 Sleep 6 秒）。
//  3. **可重试判定**：只排除"确定性错误"（401/403/400/404、未认证、Key 无效等鉴权与配置类，
//     重试无意义且只会拖满阶段超时），其余（业务错误、429、5xx、超时、网络）一律重试。
//     另：`context.Canceled`（用户强制中断）/`DeadlineExceeded`（阶段超时）不重试。
//
// 与既有熔断（llm_failure.go）的关系：**熔断按"逻辑调用"计数**——重试全部用尽才算一次失败。
// 否则 10 次重试会把 `llmFailStreak` 瞬间打满（阈值就是 10），等于"重试了但立刻熔断"。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// 重试缺省与硬上限（与控制器 service.AiConfig.go 的 yaml 缺省一致：缺键即 10 次 / 6 秒）
const (
	llmRetryCountDefault       = 10
	llmRetryIntervalDefaultSec = 6
	llmRetryCountMax           = 50  // 再大就会把阶段超时（默认 3600s）吃光
	llmRetryIntervalMaxSec     = 120 // 超过 2 分钟的重试间隔不如让用户去改配置
)

// llmRetryWaitTick 分片睡眠粒度：等待期间以该粒度检查"是否已请求停止/上下文是否已取消"，
// 使用户点「停止」后**最多 250ms** 就中断重试，而不是傻等满一个重试间隔。
const llmRetryWaitTick = 250 * time.Millisecond

// llmRetryPolicy 一次调用的重试策略。
type llmRetryPolicy struct {
	Retries  int           // 失败后**额外**重试次数（0 = 只调用一次）
	Interval time.Duration // 每次重试前的等待
}

// llmRetryPolicyFrom 由运行配置得出策略（负数=引擎默认；上下限收敛）。
func llmRetryPolicyFrom(cfg conf.AiAgentRunConfig) llmRetryPolicy {
	retries := cfg.LlmRetryCount
	if retries < 0 {
		retries = llmRetryCountDefault
	}
	if retries > llmRetryCountMax {
		retries = llmRetryCountMax
	}
	sec := cfg.LlmRetryIntervalSec
	if sec < 0 {
		sec = llmRetryIntervalDefaultSec
	}
	if sec > llmRetryIntervalMaxSec {
		sec = llmRetryIntervalMaxSec
	}
	return llmRetryPolicy{Retries: retries, Interval: time.Duration(sec) * time.Second}
}

// isRetryableLLMCallError 该错误是否值得重试。
//
// 不可重试的三类：
//   - 鉴权/配置类确定性错误（401/403/400/404、Key 无效…）——复用 llm_failure.go 的既有分类，
//     与"熔断阈值收紧为 3"是同一套判据，避免两处口径漂移；
//   - 用户/上层主动取消（`context.Canceled`）——重试等于违抗用户；
//   - 阶段总超时（`context.DeadlineExceeded`）——再试也没有时间了。
func isRetryableLLMCallError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return !isNonRetryableLLMError(err.Error())
}

// llmCallHooks 重试循环与外部世界交互的三个口子（都可为 nil，便于单测与无会话链路复用）。
type llmCallHooks struct {
	// Provider 固定服务商配置（ResolveProvider 为 nil 时使用）
	Provider conf.AiProviderConfig
	// ResolveProvider 每次尝试前调用：返回"此刻应使用的"服务商配置。
	// 会话传 `Session.EffectiveProvider` —— 这就是"重试期间切换模型立即生效"的实现点。
	ResolveProvider func() conf.AiProviderConfig
	// StopRequested 本次调用是否应中止（用户点了停止）；返回 true 立即结束重试
	StopRequested func() bool
	// OnRetry 每次即将重试前回调（retry 从 1 开始；total = 总重试次数；wait = 本次等待）
	OnRetry func(retry, total int, wait time.Duration, err error)
	// Logf 可选日志
	Logf func(format string, args ...any)
}

// logKey 语言键版本的日志回调（2026-09-18）：保持 Logf 的注入签名不变，
// 文案由 LangKey 从语言包取（缺键回落键本身，便于排查）。
// 重试这几行是排查"AI 为什么慢/失败"时最先要看的，必须跟随界面语言。
func (h llmCallHooks) logKey(key string, args ...any) {
	if h.Logf == nil {
		return
	}
	h.Logf(conf.LangStr(key, key), args...)
}

// llmCallFunc 一次实际调用（由调用方包住具体的 Chat 调用，便于单测注入）。
type llmCallFunc func(ctx context.Context, provider conf.AiProviderConfig) (chatMessage, int, error)

// llmCallWithRetry 重试主循环：直到成功、重试用尽、不可重试、或用户中止。
//
// 返回最后一次错误（调用方据此记账：**一次逻辑调用只计一次失败**）。
func llmCallWithRetry(ctx context.Context, policy llmRetryPolicy, hooks llmCallHooks, call llmCallFunc) (chatMessage, int, error) {
	total := policy.Retries
	var lastErr error
	for attempt := 1; ; attempt++ {
		provider := hooks.Provider
		if hooks.ResolveProvider != nil {
			provider = hooks.ResolveProvider()
		}
		msg, tokens, err := call(ctx, provider)
		if err == nil {
			return msg, tokens, nil
		}
		lastErr = err
		// 还能再试吗？依次检查：可重试、次数未用尽、未被中止
		if !isRetryableLLMCallError(err) || attempt > total || ctx.Err() != nil {
			return chatMessage{}, 0, lastErr
		}
		if hooks.StopRequested != nil && hooks.StopRequested() {
			hooks.logKey("ai.LlmRetry-01", attempt, total, err)
			return chatMessage{}, 0, lastErr
		}
		if hooks.OnRetry != nil {
			hooks.OnRetry(attempt, total, policy.Interval, err)
		}
		hooks.logKey("ai.LlmRetry-02", policy.Interval, attempt, total, err)
		if !sleepRetryWait(ctx, policy.Interval, hooks.StopRequested) {
			hooks.logKey("ai.LlmRetry-03")
			return chatMessage{}, 0, lastErr
		}
	}
}

// sleepRetryWait 分片睡眠：等待期间可被"上下文取消"或"用户停止"打断。
// 返回 false = 被打断（调用方应结束重试）。
func sleepRetryWait(ctx context.Context, d time.Duration, stopRequested func() bool) bool {
	if d <= 0 {
		// 间隔为 0：不等待，但仍要给上下文/停止一个响应机会
		if ctx.Err() != nil || (stopRequested != nil && stopRequested()) {
			return false
		}
		return true
	}
	deadline := time.Now().Add(d)
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return true
		}
		step := llmRetryWaitTick
		if remain < step {
			step = remain
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(step):
		}
		if stopRequested != nil && stopRequested() {
			return false
		}
	}
}

// llmCaller 把「客户端 + 重试策略 + 交互口子」打包，供非会话链路（代码审计 AI 验证、AI 修复等）复用同一套重试。
// 会话链路直接用 `Session.chatLLM`（它额外做熔断记账与阶段文案）。
type llmCaller struct {
	LLM    *llmClient
	Policy llmRetryPolicy
	Hooks  llmCallHooks
}

// newLLMCaller 由运行配置构造调用器；resolve/stop 可为 nil。
func newLLMCaller(llm *llmClient, cfg conf.AiAgentRunConfig, provider conf.AiProviderConfig,
	resolve func() conf.AiProviderConfig, stop func() bool, onRetry func(int, int, time.Duration, error)) *llmCaller {
	return &llmCaller{
		LLM:    llm,
		Policy: llmRetryPolicyFrom(cfg),
		Hooks: llmCallHooks{
			Provider:        provider,
			ResolveProvider: resolve,
			StopRequested:   stop,
			OnRetry:         onRetry,
		},
	}
}

// Call 带头重试地调用 LLM（带工具）。
func (c *llmCaller) Call(ctx context.Context, messages []chatMessage, tools []llmToolDef,
	onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	if c == nil || c.LLM == nil {
		return chatMessage{}, 0, fmt.Errorf("LLM 调用器未初始化")
	}
	hooks := c.Hooks
	if hooks.Logf == nil {
		hooks.Logf = func(format string, args ...any) { c.LLM.llmLogKeyf(format, args...) }
	}
	return llmCallWithRetry(ctx, c.Policy, hooks, func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
		return c.LLM.Chat(ctx, p, messages, tools, onDelta, onReasoning)
	})
}

// CallNoTools 无工具的便捷封装（审计判定/修复这类纯文本调用）。
func (c *llmCaller) CallNoTools(ctx context.Context, messages []chatMessage,
	onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	return c.Call(ctx, messages, nil, onDelta, onReasoning)
}

// newLLMCaller 构造**会话级**调用器：重试策略取会话配置快照，交互口子全接会话——
// 每次尝试重解析服务商（切换模型立即生效）、用户停止即中断重试、每次重试推 GUI 事件。
//
// 为什么要有这个方法：会话内不止 `chatLLM` 一处调用 LLM，代码审计的源码判定/POC 构建/判定
// 也都以会话身份发起（`audit_auto_poc.go` → `verifyFindingWithPoc`）。它们必须与主循环
// **共用同一套重试与交互口子**，否则"审计阶段失败就整会话失败、而主循环会重试"仍然成立。
func (s *Session) newLLMCaller(provider conf.AiProviderConfig) *llmCaller {
	return &llmCaller{
		LLM:    s.LLM,
		Policy: llmRetryPolicyFrom(s.Config.Agent),
		Hooks: llmCallHooks{
			Provider:        provider,
			ResolveProvider: s.EffectiveProvider,
			StopRequested:   s.StopRequested,
			OnRetry: func(retry, total int, wait time.Duration, err error) {
				// 事件外发（SendProgress 会走 TCP）不可持会话锁；本回调在调用点无锁执行
				phase := s.llmPhaseName()
				model := ""
				if p := s.EffectiveProvider(); strings.TrimSpace(p.Model) != "" {
					model = p.Model
				}
				s.SendProgress(conf.AiEventWarn,
					buildLLMRetryNotice(phase, retry, total, wait, err, model), "", "", "", "", "")
			},
			Logf: func(format string, args ...any) { s.LogKeyf(format, args...) },
		},
	}
}

// buildLLMRetryNotice 组装给 GUI 的重试提示（会话过程里可见）。
//
// 必须把**用户能做的两件事**写清楚（这正是本次需求的第二半）：
// 现在用的是哪个模型、怎么换个模型立刻生效、怎么终止重试。
func buildLLMRetryNotice(phase string, retry, total int, wait time.Duration, err error, model string) string {
	var b strings.Builder
	waitText := "立即重试"
	if wait > 0 {
		waitText = humanDuration(wait) + "后重试"
	}
	fmt.Fprintf(&b, conf.LangStr("ai.llm_retry-01", "【%s】LLM 调用失败，正在重试（第 %d/%d 次，%s）"), phase, retry, total, waitText)
	fmt.Fprintf(&b, conf.LangStr("ai.llm_retry-02", "错误：%s"), truncateText(strings.TrimSpace(errTextOf(err)), 300))
	if strings.TrimSpace(model) != "" {
		fmt.Fprintf(&b, conf.LangStr("ai.llm_retry-03", "当前模型：%s"), model)
	}
	b.WriteString("可在「AI 渗透代理 → AI 设置」或会话里**切换到其它模型**（切换后下一次重试立即生效），")
	b.WriteString("也可点会话上的「停止」终止重试。")
	return b.String()
}

// errTextOf 取错误文本（nil 安全）
func errTextOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// humanDuration 把等待时长写成"6 秒 / 1 分 30 秒"。
func humanDuration(d time.Duration) string {
	if d < time.Second {
		return "立即"
	}
	sec := int(d.Seconds())
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	if sec%60 == 0 {
		return fmt.Sprintf("%d 分钟", sec/60)
	}
	return fmt.Sprintf("%d 分 %d 秒", sec/60, sec%60)
}
