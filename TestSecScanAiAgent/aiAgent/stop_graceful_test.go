package aiAgent

// ============================================================================
// stop_graceful_test.go —— 两阶段停止（优雅停止 / 强制停止）（2026-09-16）
// ============================================================================
// 用户反馈：点「停止」后直接报
//   "会话失败：LLM 调用失败: ... context canceled。请检查「AI 设置」中的服务商配置与网络连通性后重试"
// 并要求："点击停止需要等待已发送的请求继续完成"。
//
// 根因：旧 StopTask 直接 `Cancel()`，掐断在途 LLM 请求 → chatLLM 返回 `context canceled`
// → 被 LLM 错误分支一律归类为 **AiTaskFailed** 并附上"请检查服务商配置"的误导提示。
// 既误判性质（不是服务商故障），又给错指引（配置没问题）。
//
// 本文件固化新语义：
//   1. 首次停止 = **优雅**：只置位、不取消 ctx（在途请求跑完），循环在步骤边界出 stopped；
//   2. 再次停止 = **强制**：Cancel() 立刻中断；
//   3. 分类：ctx 取消/已请求停止 → stopped + 如实原因，**不带服务商提示**。
// ============================================================================

import (
	"context"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// newTestSession 造一个可判定的最小会话（带可取消 ctx）
func newTestSession() (*Session, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{Ctx: ctx, Cancel: cancel, Task: conf.AiPentestTask{SessionId: "s1"}}, cancel
}

// TestRequestStopTwoPhase RequestStop：首次返回 false（尚未请求过），再次返回 true（已请求过）
//
// 这个返回值就是"优雅 → 强制"的升级开关：Manager.StopTask 靠它区分两次点击。
func TestRequestStopTwoPhase(t *testing.T) {
	s, cancel := newTestSession()
	defer cancel()

	if s.RequestStop() {
		t.Fatal("首次请求停止应返回 false（由调用方走优雅路径）")
	}
	if !s.StopRequested() {
		t.Fatal("请求后 StopRequested 应为 true")
	}
	if !s.RequestStop() {
		t.Fatal("第二次请求停止应返回 true（升级为强制）")
	}
}

// TestStopSignalCoversBothReasons stopSignal 必须同时覆盖"用户请求停止"与"ctx 取消"
func TestStopSignalCoversBothReasons(t *testing.T) {
	// ① 都没有 → 不停
	s, cancel := newTestSession()
	defer cancel()
	if stop, _ := s.stopSignal(); stop {
		t.Error("未请求停止且 ctx 正常时不应停止")
	}

	// ② 仅"请求停止"（**不取消 ctx**，优雅停止的核心）→ 必须停
	s.RequestStop()
	stop, why := s.stopSignal()
	if !stop {
		t.Fatal("已请求停止时必须停止 —— 优雅停止不取消 ctx，只判 ctx 会漏掉")
	}
	if !strings.Contains(why, "用户终止") {
		t.Errorf("原因文案应说明是用户终止，实际 %q", why)
	}

	// ③ 仅 ctx 取消 → 也必须停
	s2, cancel2 := newTestSession()
	cancel2()
	stop2, why2 := s2.stopSignal()
	if !stop2 {
		t.Fatal("ctx 取消时必须停止")
	}
	if strings.TrimSpace(why2) == "" {
		t.Error("ctx 取消应给出原因文案")
	}
}

// TestStopSignalReasonIsNotProviderHint 停止原因不得附着"检查服务商配置"这类误导提示。
//
// 这是用户报的那条错误的核心问题：性质判断错了、指引也就跟着错。
func TestStopSignalReasonIsNotProviderHint(t *testing.T) {
	s, cancel := newTestSession()
	defer cancel()
	s.RequestStop()
	_, why := s.stopSignal()
	for _, bad := range []string{"服务商", "配置", "网络连通性", "请检查"} {
		if strings.Contains(why, bad) {
			t.Errorf("停止原因不应含 %q（用户主动停止不是服务商故障），实际 %q", bad, why)
		}
	}
}

// TestManagerStopTaskIsGracefulFirst Manager.StopTask 首次必须**不取消 ctx**（等在途请求跑完）
func TestManagerStopTaskIsGracefulFirst(t *testing.T) {
	m := &ManagerStruct{sessions: make(map[string]*Session), parked: make(map[string]*Session)}
	s, _ := newTestSession()
	defer s.Cancel()
	m.sessions["s1"] = s

	m.StopTask("s1", "用户主动终止")
	if s.Ctx.Err() != nil {
		t.Fatal("首次停止不应取消 ctx —— 否则会掐断在途请求（用户要求等它跑完）")
	}
	if !s.StopRequested() {
		t.Fatal("首次停止应置位 stopRequested")
	}
}

// TestManagerStopTaskSecondTimeForces 第二次调用必须强制取消（用户不想等了）
func TestManagerStopTaskSecondTimeForces(t *testing.T) {
	m := &ManagerStruct{sessions: make(map[string]*Session), parked: make(map[string]*Session)}
	s, cancel := newTestSession()
	defer cancel()
	m.sessions["s1"] = s

	m.StopTask("s1", "用户主动终止") // 优雅
	m.StopTask("s1", "用户主动终止") // 强制
	if s.Ctx.Err() == nil {
		t.Fatal("第二次停止必须强制取消 ctx（否则用户点了停止却一直不停）")
	}
}

// TestManagerStopTaskUnknownSessionNoPanic 会话不存在时静默返回（GUI 可能对已结束会话发停止）
func TestManagerStopTaskUnknownSessionNoPanic(t *testing.T) {
	m := &ManagerStruct{sessions: make(map[string]*Session), parked: make(map[string]*Session)}
	m.StopTask("nope", "x") // 不应 panic
}

// TestStopCheckComesBeforeLLMFailure LLM 错误分支必须**先判停止信号**再判失败。
//
// 为什么用源码形态断言：模拟"在途请求被取消"需要真实 HTTP 栈，成本高；
// 而本缺陷的形态极其具体（错误分支无条件判 Failed），对形态断言即可锁住回归。
func TestStopCheckComesBeforeLLMFailure(t *testing.T) {
	src := string(readSource(t, "Agent.go"))
	idx := strings.Index(src, "reply, tokens, err := s.chatLLM(")
	if idx < 0 {
		t.Fatal("找不到主循环的 chatLLM 调用")
	}
	br := src[idx:]
	if end := strings.Index(br, "\n\t\ts.addToken("); end > 0 {
		br = br[:end]
	}
	stopPos := strings.Index(br, "s.stopSignal()")
	failPos := strings.Index(br, "finalStatus = conf.AiTaskFailed")
	if stopPos < 0 {
		t.Fatal("LLM 错误分支缺少停止信号判断 —— 用户停止会被误报成 LLM 调用失败")
	}
	if failPos < 0 {
		t.Fatal("找不到失败赋值")
	}
	if stopPos > failPos {
		t.Error("停止信号判断必须在「判定为失败」**之前**，否则停止仍会被归为失败")
	}
}

// TestAuditPhaseAlsoChecksStop 审计自动 POC 阶段同样要处理停止（该阶段最耗时）
func TestAuditPhaseAlsoChecksStop(t *testing.T) {
	src := string(readSource(t, "audit_auto_poc.go"))
	if n := strings.Count(src, "s.stopSignal()"); n < 2 {
		t.Errorf("审计阶段应有 ≥2 处停止检查（循环边界 + LLM 错误分支），实际 %d 处", n)
	}
}
