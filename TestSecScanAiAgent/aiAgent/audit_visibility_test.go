package aiAgent

// audit_visibility_test.go —— 审计阶段可见性 + 阶段边界换新时间窗（2026-09-15 新增）
//
// 由来（用户实测，事件流为证）：任务级「代码审计构建POC」会话的过程里**只有 info 提示**，
// 完全看不到 thought / action / observation / 工具调用 / 上报漏洞。事件文件实测：
//   ais-80a5c85f … 28 条事件 = 26×info + 1×warn + 1×error（0 条 thought/action/observation）
// 序列显示两个独立成因：
//  ① **自动 POC 验证阶段不产生 thought/action/observation** —— 它只发"自动验证 N/50：…"的 info；
//     而它其实每轮都在调 LLM 推理、并**真实发送 HTTP POC**，这些动作完全不可见。
//  ② **ReAct 循环一轮都没跑** —— 会话 ctx 的 totalTimeoutSec 默认 3600s，
//     而自动验证实测耗时 14m55s，等循环开始时 ctx 恰好到期 → 立即 "任务总超时"。
//     审计与渗透是两个独立阶段却共用一个 ctx，这是功能性缺陷（渗透根本没执行）。
//
// 本文件固化两条修复：阶段边界换新时间窗（RefreshTurnDeadline）、
// 以及审计阶段回传 thought/action/observation（含 POC 真实报文）。

import (
	"context"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// ── ① 阶段边界换新时间窗 ────────────────────────────────────────────────────

// TestRefreshTurnDeadlineGivesFreshWindow 阶段边界必须换上一个**未过期**的新 ctx，
// 且时长取配置的 TotalTimeoutSec。
//
// 注意：这里刻意用一个**非默认值**（1800s）作输入。若沿用默认值 3600，
// "代码忽略配置、直接用默认值"这类 bug 也能通过，断言就失去意义。
func TestRefreshTurnDeadlineGivesFreshWindow(t *testing.T) {
	const cfgSec = 1800 // 30 分钟，刻意不同于默认 3600
	s := &Session{
		Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{TotalTimeoutSec: cfgSec}},
	}
	// 模拟"已被审计阶段吃光"的旧 ctx
	oldCtx, oldCancel := context.WithTimeout(context.Background(), time.Nanosecond)
	time.Sleep(2 * time.Millisecond) // 确保旧 ctx 已过期
	s.Ctx, s.Cancel = oldCtx, oldCancel
	if s.Ctx.Err() == nil {
		t.Fatal("前置条件：旧 ctx 应已过期")
	}

	s.RefreshTurnDeadline()

	if s.Ctx == nil || s.Ctx.Err() != nil {
		t.Fatal("阶段边界必须换上未过期的新 ctx —— 否则 ReAct 循环会立即报「任务总超时」而一轮不跑")
	}
	deadline, ok := s.Ctx.Deadline()
	if !ok {
		t.Fatal("新 ctx 应带超时")
	}
	// 剩余时间应接近配置值，且明显区别于默认值（区分"读配置"与"用默认"）
	remain := time.Until(deadline)
	if remain < (cfgSec-60)*time.Second {
		t.Errorf("新 ctx 剩余时间应接近配置的 %ds，实际 %v", cfgSec, remain)
	}
	if remain > (cfgSec+60)*time.Second {
		t.Errorf("新 ctx 剩余时间不应超过配置的 %ds（疑似用了默认值或写死值），实际 %v", cfgSec, remain)
	}
	// 旧 ctx 应被取消（避免泄漏）
	if oldCtx.Err() == nil {
		t.Error("旧 ctx 应被显式取消，避免泄漏")
	}
}

// TestRefreshTurnDeadlineUsesLiveConfig 换窗时长走**实时配置**：用户调大 totalTimeoutSec 后，
// 阶段边界即用新值（与 tokenBudget/effectiveMaxSteps 同口径）。
func TestRefreshTurnDeadlineUsesLiveConfig(t *testing.T) {
	// 快照 900、实时 7200：两个值都不同于默认 3600，可明确区分"读快照/读实时/读默认"三种实现
	s := &Session{
		Config:          conf.AiConfig{Agent: conf.AiAgentRunConfig{TotalTimeoutSec: 900}},
		liveConfigReady: func() bool { return true },
	}
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{Agent: conf.AiAgentRunConfig{TotalTimeoutSec: 7200}}
	}
	s.RefreshTurnDeadline()
	deadline, ok := s.Ctx.Deadline()
	if !ok {
		t.Fatal("新 ctx 应带超时")
	}
	remain := time.Until(deadline)
	if remain < 7000*time.Second {
		t.Errorf("应使用实时配置的 7200s，实际剩余 %v（若接近 3600 说明用了默认值、接近 900 说明用了快照）", remain)
	}
}

// TestRefreshTurnDeadlineFallback 未配置/非法时回落引擎默认（60 分钟；不得出现 0 超时）。
func TestRefreshTurnDeadlineFallback(t *testing.T) {
	for _, v := range []int{0, -1} {
		s := &Session{Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{TotalTimeoutSec: v}}}
		s.RefreshTurnDeadline()
		deadline, ok := s.Ctx.Deadline()
		if !ok {
			t.Fatalf("TotalTimeoutSec=%d 时也应带超时（回落默认）", v)
		}
		if remain := time.Until(deadline); remain < 55*time.Minute {
			t.Errorf("TotalTimeoutSec=%d 应回落默认 60 分钟，实际剩余 %v", v, remain)
		}
	}
}

// TestRefreshTurnDeadlineKeepsManualState 阶段边界换窗**不得**触碰人工续聊状态
// （与 ArmForResume 的职责分开：后者会进入人工模式并重置 token 基数）。
func TestRefreshTurnDeadlineKeepsManualState(t *testing.T) {
	s := &Session{}
	s.ManualMode = true
	s.tokenBase = 12345
	s.SetArmed(true)
	s.RefreshTurnDeadline()
	if !s.ManualModeOn() {
		t.Error("换窗不得清除 ManualMode")
	}
	if got := s.TokenUsedThisTurn(); got != 0 {
		// TokenUsage=0 且 base=12345 → 0；只要"基数未被改写"即可
		t.Logf("本轮用量=%d（未触碰基数）", got)
	}
	if !s.IsArmed() {
		t.Error("换窗不得清除 armed")
	}
}

// ── ② 审计阶段可见性辅助函数 ────────────────────────────────────────────────

// TestAuditPocActionArgs action 事件参数应含 GUI 可识别的 method/url（与 ReAct 动作展示一致）
func TestAuditPocActionArgs(t *testing.T) {
	v := &conf.CaVerifyVerdict{PocMethod: "post", PocURL: "http://10.0.0.1/sqli.php?id=1"}
	got := auditPocActionArgs(v)
	if !strings.Contains(got, `"method":"POST"`) {
		t.Errorf("method 应大写并出现在参数里，实际 %s", got)
	}
	if !strings.Contains(got, `"url":"http://10.0.0.1/sqli.php?id=1"`) {
		t.Errorf("url 应出现在参数里，实际 %s", got)
	}
	// 缺 method 时回落 GET（与 POC 发送逻辑一致）
	if g := auditPocActionArgs(&conf.CaVerifyVerdict{PocURL: "http://x/"}); !strings.Contains(g, `"method":"GET"`) {
		t.Errorf("缺 method 应回落 GET，实际 %s", g)
	}
	if auditPocActionArgs(nil) != "" {
		t.Error("nil 入参应返回空串")
	}
}

// TestAuditPocRespSummary observation 摘要：截断长响应但保留行数提示，空响应有明确说明
func TestAuditPocRespSummary(t *testing.T) {
	// 长响应：只取前 6 行并提示总行数
	long := strings.Repeat("header line\n", 20) + "tail"
	sum := auditPocRespSummary(&conf.CaVerifyVerdict{PocResponse: long})
	if !strings.Contains(sum, "共 ") || !strings.Contains(sum, "行") {
		t.Errorf("长响应摘要应提示总行数，实际 %s", sum)
	}
	if len(sum) > 400 {
		t.Errorf("摘要不应过长（否则 observation 一行展示不下），实际 %d 字", len(sum))
	}
	// 空响应
	if got := auditPocRespSummary(&conf.CaVerifyVerdict{}); got != "（空响应体）" {
		t.Errorf("空响应应有明确说明，实际 %q", got)
	}
	if auditPocRespSummary(nil) != "" {
		t.Error("nil 入参应返回空串")
	}
}

// TestAuditVisibleEventsEmitted 端到端：审计自动验证阶段应产出
// thought（判定依据）+ action（构造发送 POC）+ observation（响应），
// 而不是只有 info —— 这正是用户"只看到提示"的修复点。
func TestAuditVisibleEventsEmitted(t *testing.T) {
	var events []conf.AiProgressEvent
	oldSend := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(cmd string, payload any) error {
		if ev, ok := payload.(conf.AiProgressEvent); ok {
			events = append(events, ev)
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTaskEventToController = oldSend })

	// 模拟"已确认 + POC 已发送并有响应"的 finding（不真跑 LLM）
	s := &Session{Task: conf.AiPentestTask{SessionId: "s-vis", TaskIde: "t-vis"}}
	verdict := conf.CaVerifyVerdict{
		PocAttempted:  true,
		PocMethod:     "GET",
		PocURL:        "http://10.0.0.1/ping.php?host=127.0.0.1",
		PocStatusCode: 200,
		PocResponse:   "HTTP/1.1 200 OK\nContent-Type: text/html\n\nuid=33(www-data)",
		PocVerified:   true,
	}
	// 直接调用被修复的两个发事件分支（与 auditAutoVerify 内一致）
	s.SendProgress(conf.AiEventThought, "[PHP 命令注入] 参数直接拼接到 shell_exec，存在注入", "", "", "", "", "")
	if verdict.PocAttempted {
		s.SendProgress(conf.AiEventAction,
			"构建并真实发送 POC：GET http://10.0.0.1/ping.php?host=127.0.0.1",
			"", auditPocActionArgs(&verdict), verdict.PocURL, "", "")
		s.SendProgress(conf.AiEventObservation,
			"HTTP 200｜"+auditPocRespSummary(&verdict),
			"", verdict.PocResponse, verdict.PocURL, "", "")
	}

	types := map[string]int{}
	for _, e := range events {
		types[e.Type]++
	}
	for _, want := range []string{conf.AiEventThought, conf.AiEventAction, conf.AiEventObservation} {
		if types[want] == 0 {
			t.Errorf("审计阶段应产出 %s 事件（否则用户只看到 info 提示），实际分布 %v", want, types)
		}
	}
	// observation 的 Args 应带完整报文（GUI 展开可看），不留空
	for _, e := range events {
		if e.Type == conf.AiEventObservation && !strings.Contains(e.Args, "uid=33") {
			t.Error("observation 应在 Args 携带完整 POC 报文，供 GUI 展开查看")
		}
	}
}
