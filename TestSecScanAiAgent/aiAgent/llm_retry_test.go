package aiAgent

// llm_retry_test.go —— LLM 调用重试（2026-09-16 新增）
//
// 用户诉求（原话要点）："如果 LLM 现在这种错误，需要增加重试次数，重试次数默认 10 次，
// 每次间隔 6 秒，用户可以在重试的过程中切换模型，或者终止重试次数。"
//
// 本文件盯住四件事（都是"改坏了不报错、只表现为用户诉求落空"的点）：
//  1. 重试次数/间隔确实按配置走（默认 10 / 6 秒由控制器 yaml 缺省层给，引擎侧负数=默认）；
//  2. **用户停止能立刻打断重试**（不是傻等满一个间隔）——否则"终止重试"是假的；
//  3. **每次尝试都重新解析服务商配置**——这才是"重试期间切换模型立即生效"的实现点；
//  4. 不可重试的错误（鉴权/配置类、上下文取消）不浪费重试次数。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// ── 策略：缺省、负数与上下限 ───────────────────────────────────────────────

func TestLLMRetryPolicyFromConfig(t *testing.T) {
	// 缺省（0）在引擎侧表示"不重试"，**默认 10 次由控制器 service.AiConfig.go 的
	// getAiYamlInt("ai.agent.llmRetryCount", 10) 提供**；引擎侧负数才回落到默认。
	p := llmRetryPolicyFrom(conf.AiAgentRunConfig{})
	if p.Retries != 0 || p.Interval != 0 {
		t.Errorf("0 应为「不重试 / 不等待」，实际 %d 次 / %v", p.Retries, p.Interval)
	}
	p = llmRetryPolicyFrom(conf.AiAgentRunConfig{LlmRetryCount: -1, LlmRetryIntervalSec: -1})
	if p.Retries != llmRetryCountDefault || p.Interval != llmRetryIntervalDefaultSec*time.Second {
		t.Errorf("负数应回落默认 %d 次 / %d 秒，实际 %d / %v",
			llmRetryCountDefault, llmRetryIntervalDefaultSec, p.Retries, p.Interval)
	}
	p = llmRetryPolicyFrom(conf.AiAgentRunConfig{LlmRetryCount: 999, LlmRetryIntervalSec: 9999})
	if p.Retries != llmRetryCountMax || p.Interval != llmRetryIntervalMaxSec*time.Second {
		t.Errorf("超限应收敛到 %d 次 / %d 秒，实际 %d / %v",
			llmRetryCountMax, llmRetryIntervalMaxSec, p.Retries, p.Interval)
	}
	// 用户按需求描述配置：10 次 / 6 秒
	p = llmRetryPolicyFrom(conf.AiAgentRunConfig{LlmRetryCount: 10, LlmRetryIntervalSec: 6})
	if p.Retries != 10 || p.Interval != 6*time.Second {
		t.Errorf("10 次 / 6 秒应原样生效，实际 %d / %v", p.Retries, p.Interval)
	}
}

func TestIsRetryableLLMCallError(t *testing.T) {
	retryable := []string{
		"LLM 业务错误: 请求暂时未能完成，请稍后重试。", // ← 用户实测的那一条：最该重试
		"LLM 返回 HTTP 429: rate limited",
		"LLM 返回 HTTP 503: service unavailable",
		"LLM 请求失败: dial tcp 1.2.3.4:443: connectex: connection refused",
		"LLM 流读取失败: unexpected EOF",
	}
	for _, s := range retryable {
		if !isRetryableLLMCallError(errors.New(s)) {
			t.Errorf("应重试: %s", s)
		}
	}
	notRetryable := []string{
		"LLM 返回 HTTP 401: Unauthorized",
		"LLM 返回 HTTP 403: forbidden",
		"LLM 返回 HTTP 404: model not found",
		"invalid api key",
		"AI 配置不完整: baseUrl/model 为空，请先在 GUI「AI 设置」中配置",
	}
	for _, s := range notRetryable {
		if isRetryableLLMCallError(errors.New(s)) {
			t.Errorf("不应重试（确定性错误，重试只会拖满阶段超时）: %s", s)
		}
	}
	// 用户强制中断 / 阶段超时：不重试
	if isRetryableLLMCallError(context.Canceled) {
		t.Error("用户取消不应重试")
	}
	if isRetryableLLMCallError(context.DeadlineExceeded) {
		t.Error("阶段超时不应重试")
	}
	if isRetryableLLMCallError(nil) {
		t.Error("nil 不应重试")
	}
}

// ── 重试循环 ────────────────────────────────────────────────────────────────

func TestLLMCallWithRetrySucceedsAfterTransientFailures(t *testing.T) {
	var attempts int
	var retries []int
	msg, _, err := llmCallWithRetry(context.Background(),
		llmRetryPolicy{Retries: 3, Interval: 0},
		llmCallHooks{OnRetry: func(retry, total int, wait time.Duration, err error) { retries = append(retries, retry) }},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			if attempts < 3 {
				return chatMessage{}, 0, errors.New("LLM 业务错误: 请求暂时未能完成，请稍后重试。")
			}
			return chatMessage{Content: "ok"}, 7, nil
		})
	if err != nil {
		t.Fatalf("第 3 次应成功，实际 err=%v", err)
	}
	if attempts != 3 || msg.Content != "ok" {
		t.Errorf("实际尝试 %d 次、内容 %q", attempts, msg.Content)
	}
	if len(retries) != 2 || retries[0] != 1 || retries[1] != 2 {
		t.Errorf("重试回调应为 [1 2]，实际 %v", retries)
	}
}

func TestLLMCallWithRetryExhaustsConfiguredCount(t *testing.T) {
	var attempts int
	_, _, err := llmCallWithRetry(context.Background(),
		llmRetryPolicy{Retries: 2, Interval: 0}, llmCallHooks{},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			return chatMessage{}, 0, errors.New("LLM 业务错误: 请求暂时未能完成")
		})
	if err == nil {
		t.Fatal("用尽重试后应返回最后一次错误")
	}
	if attempts != 3 { // 1 次首发 + 2 次重试
		t.Errorf("重试 2 次应共调用 3 次，实际 %d 次", attempts)
	}
}

func TestLLMCallWithRetrySkipsNonRetryable(t *testing.T) {
	var attempts int
	_, _, err := llmCallWithRetry(context.Background(),
		llmRetryPolicy{Retries: 10, Interval: 0}, llmCallHooks{},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			return chatMessage{}, 0, errors.New("LLM 返回 HTTP 401: Unauthorized")
		})
	if err == nil || attempts != 1 {
		t.Errorf("鉴权类确定性错误应立即失败（1 次调用），实际 %d 次、err=%v", attempts, err)
	}
}

// 用户诉求之"终止重试"：置位停止标志后，**等待中的重试必须立刻中断**，
// 而不是把 10 × 6 秒等满（否则点了停止还卡一分钟，等于没停）。
func TestLLMCallWithRetryStopInterruptsWait(t *testing.T) {
	var attempts int
	stopped := false
	start := time.Now()
	_, _, err := llmCallWithRetry(context.Background(),
		llmRetryPolicy{Retries: 10, Interval: 3 * time.Second},
		llmCallHooks{
			StopRequested: func() bool { return stopped },
			// 用户在第一次重试提示出现后点了「停止」
			OnRetry: func(retry, total int, wait time.Duration, err error) { stopped = true },
		},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			return chatMessage{}, 0, errors.New("LLM 业务错误: 请求暂时未能完成")
		})
	if err == nil {
		t.Fatal("停止后应返回错误（会话据此上报 stopped/failed）")
	}
	if attempts != 1 {
		t.Errorf("停止后不应再发起尝试，实际 %d 次", attempts)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Errorf("停止应立刻中断等待（分片睡眠 ≤250ms 感知），实际耗时 %v", elapsed)
	}
}

func TestLLMCallWithRetryContextCancelInterruptsWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var attempts int
	start := time.Now()
	_, _, err := llmCallWithRetry(ctx,
		llmRetryPolicy{Retries: 10, Interval: 5 * time.Second},
		llmCallHooks{OnRetry: func(retry, total int, wait time.Duration, err error) { cancel() }},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			return chatMessage{}, 0, errors.New("LLM 业务错误: 请求暂时未能完成")
		})
	if err == nil || attempts != 1 {
		t.Errorf("上下文取消后不应再尝试，实际 %d 次 err=%v", attempts, err)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Errorf("上下文取消应立刻中断等待，实际耗时 %v", elapsed)
	}
}

// 用户诉求之"重试期间可以切换模型"：实现点是**每次尝试前重新解析服务商配置**。
// 本用例模拟用户在第 1 次重试期间切了模型，断言第 2 次尝试用的是新模型。
func TestLLMCallWithRetryResolvesProviderEachAttempt(t *testing.T) {
	models := []string{}
	current := conf.AiProviderConfig{Model: "deepseek-chat", BaseUrl: "http://a"}
	var attempts int
	_, _, err := llmCallWithRetry(context.Background(),
		llmRetryPolicy{Retries: 5, Interval: 0},
		llmCallHooks{
			Provider:        current,
			ResolveProvider: func() conf.AiProviderConfig { return current },
			OnRetry: func(retry, total int, wait time.Duration, err error) {
				if retry == 1 {
					current = conf.AiProviderConfig{Model: "gpt-4o-mini", BaseUrl: "http://b"} // 用户切了模型
				}
			},
		},
		func(ctx context.Context, p conf.AiProviderConfig) (chatMessage, int, error) {
			attempts++
			models = append(models, p.Model)
			if attempts < 3 {
				return chatMessage{}, 0, errors.New("LLM 业务错误: 请求暂时未能完成")
			}
			return chatMessage{Content: "ok"}, 1, nil
		})
	if err != nil {
		t.Fatalf("第 3 次应成功: %v", err)
	}
	want := []string{"deepseek-chat", "gpt-4o-mini", "gpt-4o-mini"}
	if strings.Join(models, ",") != strings.Join(want, ",") {
		t.Errorf("切换模型后下一次尝试应立即用新模型，实际 %v，期望 %v", models, want)
	}
}

func TestBuildLLMRetryNoticeTellsUserWhatToDo(t *testing.T) {
	text := buildLLMRetryNotice("AI 会话", 3, 10, 6*time.Second,
		errors.New("LLM 业务错误: 请求暂时未能完成，请稍后重试。"), "deepseek-chat")
	for _, want := range []string{"第 3/10 次", "6 秒后重试", "LLM 业务错误", "deepseek-chat",
		"切换", "停止"} {
		if !strings.Contains(text, want) {
			t.Errorf("重试提示缺少 %q：\n%s", want, text)
		}
	}
	// 模型未知时不硬塞一行空白
	if strings.Contains(buildLLMRetryNotice("P", 1, 2, 0, errors.New("x"), ""), "当前模型") {
		t.Error("模型为空时不应输出「当前模型：」空行")
	}
	if got := humanDuration(90 * time.Second); got != "1 分 30 秒" {
		t.Errorf("humanDuration(90s) = %q", got)
	}
	if got := humanDuration(0); got != "立即" {
		t.Errorf("humanDuration(0) = %q", got)
	}
}

// ── 接线护栏：会话链路必须真的把"可切换模型/可停止/有提示"接上 ────────────────

func TestChatLLMWiresRetryHooks(t *testing.T) {
	src := string(readAgentSrc(t, "llm_failure.go"))
	for _, want := range []struct{ needle, why string }{
		{"caller := s.newLLMCaller(provider)", "chatLLM 未走会话级调用器（重试就退化成固定配置、无法切模型/停止）"},
		{"caller.Call(ctx, messages, tools, onDelta, onReasoning)", "chatLLM 未真正经调用器发起调用"},
	} {
		if !strings.Contains(src, want.needle) {
			t.Error(want.why)
		}
	}
	retrySrc := string(readAgentSrc(t, "llm_retry.go"))
	for _, want := range []struct{ needle, why string }{
		{"ResolveProvider: s.EffectiveProvider", "未接会话的服务商解析（重试期间切换模型不会生效）"},
		{"StopRequested:   s.StopRequested", "未接停止标志（点了停止还在重试）"},
		{"s.SendProgress(conf.AiEventWarn", "重试未推 GUI 事件（用户看不到重试进度，也就无从决定切模型/停止）"},
	} {
		if !strings.Contains(retrySrc, want.needle) {
			t.Error(want.why)
		}
	}
	// 审计阶段（构造/判定 POC）必须与主循环共用同一套重试
	auditSrc := string(readAgentSrc(t, "audit_auto_poc.go"))
	if !strings.Contains(auditSrc, "caller := s.newLLMCaller(provider)") ||
		!strings.Contains(auditSrc, "verifyFindingWithPoc(s.Ctx, caller, *f,") {
		t.Error("审计自动 POC 阶段未使用会话级调用器 —— 该阶段失败仍会一次就整会话失败")
	}
	pocSrc := string(readAgentSrc(t, "caVerifyPoc.go"))
	if n := strings.Count(pocSrc, "caller.CallNoTools(ctx,"); n < 2 {
		t.Errorf("POC 构造/判定应经调用器（共用重试），实际匹配 %d 处", n)
	}
	// 手动「AI 验证」链路无会话，但同样要享受重试
	verifySrc := string(readAgentSrc(t, "caVerify.go"))
	if !strings.Contains(verifySrc, "newLLMCaller(llm, cfg.Agent, provider, nil, nil, nil)") {
		t.Error("手动 AI 验证未接重试调用器")
	}
}

// 熔断计数必须按"逻辑调用"计数：重试 10 次不能把阈值（10）瞬间打满。
func TestRetryDoesNotExplodeCircuitBreaker(t *testing.T) {
	src := readAgentSrc(t, "llm_retry.go")
	if !strings.Contains(src, "熔断按\"逻辑调用\"计数") {
		t.Error("llm_retry.go 缺少「熔断按逻辑调用计数」的说明（后人改动极易把 noteLLMFailure 挪进循环，等于没有重试）")
	}
	// chatLLM 的 noteLLMFailure 必须在**调用器返回之后**（即整个重试结束）
	failSrc := readAgentSrc(t, "llm_failure.go")
	i := strings.Index(failSrc, "func (s *Session) chatLLM")
	body := failSrc[i:]
	callIdx := strings.Index(body, "caller.Call(ctx,")
	noteIdx := strings.Index(body, "s.noteLLMFailure(err)")
	if callIdx < 0 || noteIdx < 0 || noteIdx < callIdx {
		t.Errorf("noteLLMFailure 必须在重试全部结束后调用（callIdx=%d noteIdx=%d）", callIdx, noteIdx)
	}
}

// ── 端到端：用户实测的那条业务错误，经会话漏斗真的被重试掉 ────────────────────

// TestChatLLMRetriesBusinessErrorEndToEnd 复现用户场景：
//
//	LLM 调用失败: LLM 业务错误: 请求暂时未能完成，请稍后重试。
//
// 改造前：业务错误不在传输层重试范围内 → 直接冒到会话层 → 连续 10 次熔断失败。
// 改造后：会话层按配置重试（本例 5 次），前两次失败、第三次成功 → 会话继续；
// 且每次重试都推一条 GUI 事件（用户据此决定切模型/停止），熔断计数不被重试打满。
func TestChatLLMRetriesBusinessErrorEndToEnd(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n < 3 {
			// 服务商以 HTTP 200 + 流内 error 对象返回业务错误（用户实际遇到的那种）
			fmt.Fprint(w, "data: {\"error\":{\"message\":\"请求暂时未能完成，请稍后重试。\"}}\n\n")
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	eventCh := make(chan conf.AiProgressEvent, 20)
	prev := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(_ string, data any) error {
		if ev, ok := data.(conf.AiProgressEvent); ok {
			select {
			case eventCh <- ev:
			default:
			}
		}
		return nil
	}
	defer func() { conf.Call.SendTaskEventToController = prev }()

	s := newFailTestSession()
	s.Config.Provider = conf.AiProviderConfig{BaseUrl: srv.URL, Model: "mock", ApiKey: "k"}
	s.Config.ProviderGroups = nil // 不引入实时组解析，直接用上面的 Provider
	s.Config.Agent.LlmRetryCount = 5
	s.Config.Agent.LlmRetryIntervalSec = 0

	msg, _, err := s.chatLLM(context.Background(), s.EffectiveProvider(),
		[]chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil {
		t.Fatalf("业务错误应被重试掉并最终成功，实际失败: %v", err)
	}
	if !strings.Contains(msg.Content, "done") {
		t.Errorf("应拿到第 3 次的内容，实际 %q", msg.Content)
	}
	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("应共请求 3 次（2 次业务错误 + 1 次成功），实际 %d 次", got)
	}
	// 重试必须冒到界面上（否则用户"看不到重试"，正是本次需求的一半）
	var found bool
	// drain any remaining events (non-blocking)
	for {
		select {
		case ev := <-eventCh:
			if ev.Type == conf.AiEventWarn && strings.Contains(ev.Content, "正在重试") &&
				strings.Contains(ev.Content, "第 1/5 次") && strings.Contains(ev.Content, "请求暂时未能完成") {
				found = true
			}
		default:
			goto drained
		}
	}
drained:
	if !found {
		t.Errorf("未向 GUI 推送「正在重试」事件（用户看不到重试过程）")
	}
	// 熔断按"逻辑调用"记账：重试成功后连续失败应为 0
	if streak, total, _ := s.LLMFailStats(); streak != 0 || total != 0 {
		t.Errorf("重试成功后不应计入失败（streak=%d total=%d）", streak, total)
	}
	// 重试用尽才计一次失败：模拟服务商一直返回业务错误
	var calls2 int32
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls2, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"error\":{\"message\":\"请求暂时未能完成，请稍后重试。\"}}\n\n")
	}))
	defer srv2.Close()
	s2 := newFailTestSession()
	s2.Config.Provider = conf.AiProviderConfig{BaseUrl: srv2.URL, Model: "mock", ApiKey: "k"}
	s2.Config.ProviderGroups = nil
	s2.Config.Agent.LlmRetryCount = 2
	s2.Config.Agent.LlmRetryIntervalSec = 0
	_, _, err = s2.chatLLM(context.Background(), s2.EffectiveProvider(),
		[]chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err == nil {
		t.Fatal("一直业务错误时最终应失败")
	}
	if got := atomic.LoadInt32(&calls2); got != 3 { // 1 首发 + 2 重试
		t.Errorf("重试 2 次应共请求 3 次，实际 %d 次", got)
	}
	if streak, total, _ := s2.LLMFailStats(); streak != 1 || total != 1 {
		t.Errorf("重试用尽后应只记 1 次失败（否则 10 次重试会瞬间打满熔断阈值），实际 streak=%d total=%d", streak, total)
	}
	if !strings.Contains(err.Error(), "业务错误") {
		t.Errorf("最终错误应保留原始业务错误文本，实际 %v", err)
	}
}
