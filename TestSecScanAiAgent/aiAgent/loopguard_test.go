package aiAgent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 反循环 / 恒定门 / 停滞 / 强制收尾（2026-12-19）单测
// ============================================================================

func call(g *loopGuard, tool string, args map[string]any, ok bool, output string) string {
	g.beforeCall(tool, args)
	return g.afterCall(tool, args, ToolResult{Success: ok, Output: output, URL: argsGetString(args, "url")})
}

// ---------- 重复调用 / 失败循环 ----------

func TestLoopGuardBlocksRepeatedIdenticalCall(t *testing.T) {
	g := newLoopGuard()
	args := map[string]any{"url": "http://a.com/x"}
	for i := 0; i < loopRepeatMax; i++ {
		if msg := g.beforeCall("http_request", args); msg != "" {
			t.Fatalf("第 %d 次相同调用不应提前拦截：%s", i+1, msg)
		}
		call(g, "http_request", args, true, "HTTP/1.1 200 OK\nsame page\n")
	}
	msg := g.beforeCall("http_request", args)
	if msg == "" || !strings.Contains(msg, "重复调用") {
		t.Fatalf("第 %d 次相同调用应被拦截为重复调用，实际：%q", loopRepeatMax+1, msg)
	}
}

func TestLoopGuardFailLoopMessage(t *testing.T) {
	g := newLoopGuard()
	args := map[string]any{"host": "a.com", "port": "80"}
	for i := 0; i < loopRepeatMax; i++ {
		call(g, "tcp_request", args, false, "dial tcp: i/o timeout")
	}
	msg := g.beforeCall("tcp_request", args)
	if !strings.Contains(msg, "失败循环") {
		t.Fatalf("连续失败的重复调用应提示失败循环，实际：%q", msg)
	}
}

func TestLoopGuardWriteToolsNeverBlocked(t *testing.T) {
	g := newLoopGuard()
	for _, tool := range []string{"finish", "report_vuln", "ledger", "audit_findings"} {
		for i := 0; i < 10; i++ {
			args := map[string]any{"action": "view"}
			g.beforeCall(tool, args)
			g.afterCall(tool, args, ToolResult{Success: true})
			if msg := g.beforeCall(tool, args); msg != "" {
				t.Fatalf("写回类工具 %s 永不拦截，实际：%s", tool, msg)
			}
		}
	}
}

func TestLoopGuardRepeatWindowSlides(t *testing.T) {
	// 相同调用之间隔了足够多别的调用 → 不算重复
	g := newLoopGuard()
	target := map[string]any{"url": "http://a.com/x"}
	for round := 0; round < 4; round++ {
		call(g, "http_request", target, true, "ok")
		for j := 0; j < loopRepeatWindow; j++ {
			other := map[string]any{"url": fmt.Sprintf("http://a.com/other%d", j)}
			g.beforeCall("http_request", other)
			g.afterCall("http_request", other, ToolResult{Success: true, Output: "x"})
		}
		if msg := g.beforeCall("http_request", target); msg != "" {
			t.Fatalf("窗口已滑走，不应再视为重复：%s", msg)
		}
	}
}

// ---------- 恒定门 ----------

// gateOut 恒定端点的响应：每次只有时间戳 / 请求 ID / token 的数字部分与计数不同
func gateOut(i int) string {
	return fmt.Sprintf("HTTP/1.1 200 OK\nDate: Mon, 01 Jan 2026 00:00:%02d GMT\nX-Request-Id: req-%08d\n<span class='csrf-token' value='abcdefghijklmnopqrstuvwxyz%d'></span>\n<html>No results found for your query, total 42 items</html>", i, i*7919, i)
}

func TestConstantGateWarnsThenBlocks(t *testing.T) {
	g := newLoopGuard()
	var nudge string
	for i := 1; i <= constantGateWarnAt; i++ {
		args := map[string]any{"url": fmt.Sprintf("http://a.com/search?q=payload%d", i)}
		if msg := g.beforeCall("http_request", args); msg != "" {
			t.Fatalf("第 %d 次不应拦截：%s", i, msg)
		}
		// 响应里有时间戳/请求 ID/随机数——这些不算"内容不同"
		nudge = call(g, "http_request", args, true, gateOut(i))
	}
	if nudge == "" || !strings.Contains(nudge, "恒定响应") {
		t.Fatalf("第 %d 次不同输入相同响应应触发提醒，实际：%q", constantGateWarnAt, nudge)
	}
	// 提醒只发一次
	args := map[string]any{"url": "http://a.com/search?q=payload6"}
	g.beforeCall("http_request", args)
	if again := call(g, "http_request", args, true, gateOut(6)); again != "" {
		t.Fatalf("恒定门提醒应只发一次，实际又收到：%q", again)
	}
	// 达到硬拦截阈值
	args7 := map[string]any{"url": "http://a.com/search?q=payload7"}
	g.beforeCall("http_request", args7)
	call(g, "http_request", args7, true, gateOut(7))
	args8 := map[string]any{"url": "http://a.com/search?q=payload8"}
	if msg := g.beforeCall("http_request", args8); msg == "" || !strings.Contains(msg, "恒定响应端点") {
		t.Fatalf("达到 %d 次后应拒绝该端点的后续请求，实际：%q", constantGateBlockAt, msg)
	}
	// 其它端点不受影响
	if msg := g.beforeCall("http_request", map[string]any{"url": "http://a.com/login"}); msg != "" {
		t.Fatalf("不应波及其它端点：%s", msg)
	}
}

func TestConstantGateNotTriggeredByVaryingResponses(t *testing.T) {
	g := newLoopGuard()
	for i := 1; i <= 10; i++ {
		args := map[string]any{"url": fmt.Sprintf("http://a.com/item/%d", i)}
		g.beforeCall("http_request", args)
		// 每个页面内容真的不同（非数字部分不同）
		out := fmt.Sprintf("HTTP/1.1 200 OK\n<title>Item page number %s</title><p>Description unique to this record: row number %d</p>", strings.Repeat("x", i), i)
		if nudge := g.afterCall("http_request", args, ToolResult{Success: true, Output: out}); nudge != "" {
			t.Fatalf("响应内容真的在变化时不应触发恒定门：%s", nudge)
		}
	}
}

func TestConstantGateIgnoresIdenticalInput(t *testing.T) {
	// 完全相同的调用由重复检测负责，不计入恒定门
	g := newLoopGuard()
	args := map[string]any{"url": "http://a.com/x"}
	for i := 0; i < loopRepeatMax; i++ {
		if nudge := call(g, "http_request", args, true, "same"); nudge != "" {
			t.Fatal("相同输入不应触发恒定门提醒")
		}
	}
}

func TestResponseHashFoldsVolatileContent(t *testing.T) {
	a := responseHash("HTTP/1.1 200 OK\nDate: Mon, 01 Jan 2026 10:00:00 GMT\nSet-Cookie: sid=abc123\n<p>Found 17 rows at 1700000000</p>")
	b := responseHash("HTTP/1.1 200 OK\nDate: Tue, 02 Feb 2026 11:22:33 GMT\nSet-Cookie: sid=zzz999\n<p>Found 99 rows at 1800000000</p>")
	if a != b {
		t.Fatal("时间/Cookie/数字差异不应改变响应指纹")
	}
	c := responseHash("HTTP/1.1 200 OK\n<p>Permission denied for this user</p>")
	if a == c {
		t.Fatal("内容不同应产生不同指纹")
	}
}

// ---------- 停滞 ----------

func TestStagnationDetector(t *testing.T) {
	g := newLoopGuard()
	for step := 1; step < stagnationAfterStep; step++ {
		if g.stalled(step) {
			t.Fatalf("第 %d 轮不应判停滞", step)
		}
	}
	if g.stalled(stagnationAfterStep) {
		t.Fatalf("从第 1 轮算起只过了 %d 轮，尚不足一个窗口", stagnationAfterStep-1)
	}
	if !g.stalled(stagnationAfterStep + 1) {
		t.Fatalf("连续 %d 轮无进展应判停滞", stagnationAfterStep)
	}
	// 提醒之后不会紧接着每轮再提醒
	if g.stalled(stagnationAfterStep + 2) {
		t.Fatal("停滞提醒之间应至少间隔一个窗口")
	}
	// 有进展 → 计时归零
	g.noteProgress(stagnationAfterStep + 3)
	for step := stagnationAfterStep + 4; step < stagnationAfterStep+9; step++ {
		if g.stalled(step) {
			t.Fatalf("有进展后 %d 轮内不应再判停滞", step-(stagnationAfterStep+3))
		}
	}
}

func TestNewEndpointCountsAsProgress(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{}}
	s.loops = newLoopGuard()
	g := s.loops
	g.stalled(1)
	s.setCurrentStep(stagnationAfterStep)
	args := map[string]any{"url": "http://a.com/brand-new"}
	if !g.progressOnNewEndpoint("http_request", args, stagnationAfterStep) {
		t.Fatal("首次访问的端点应算进展")
	}
	if g.progressOnNewEndpoint("http_request", args, stagnationAfterStep) {
		t.Fatal("同一端点第二次访问不算新进展")
	}
	if g.stalled(stagnationAfterStep + 1) {
		t.Fatal("访问新端点后停滞计时应归零")
	}
}

// ---------- 终止原因 / 是否收尾 ----------

func TestTerminalReasonAndShouldSettle(t *testing.T) {
	cases := []struct {
		status, errMsg string
		settled        bool
		reason         string
		settle         bool
	}{
		{conf.AiTaskDone, "", false, "done", false},
		{conf.AiTaskFailed, "已达到最大轮数(25)仍未得出结论（…）", false, "max_steps", true},
		{conf.AiTaskFailed, "已达到单任务 token 预算上限(100)，强制结束", false, "token_budget", true},
		{conf.AiTaskFailed, "LLM 调用失败: 500", false, "llm_error", false},
		{conf.AiTaskStopped, "任务已被用户终止", false, "stop", false},
		{conf.AiTaskFailed, "任务总超时", false, "timeout", false},
		{conf.AiTaskDone, "", true, "settled", false},
	}
	for _, c := range cases {
		if got := terminalReason(c.status, c.errMsg, c.settled); got != c.reason {
			t.Errorf("terminalReason(%q)=%q，期望 %q", c.errMsg, got, c.reason)
		}
		if got := shouldSettle(c.status, c.errMsg); got != c.settle {
			t.Errorf("shouldSettle(%q)=%v，期望 %v", c.errMsg, got, c.settle)
		}
	}
}

// ---------- 强制收尾回合 ----------

// sseToolCall 构造一段返回单个 tool_call 的 SSE 响应
func sseToolCall(id, name, argsJSON string) string {
	return "data: " + fmt.Sprintf(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]}}],"usage":{"total_tokens":7}}`, id, name, argsJSON) + "\n\n" +
		"data: [DONE]\n\n"
}

func newSettleTestSession(t *testing.T, handler http.HandlerFunc) *Session {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	prev := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(_ string, _ any) error { return nil }
	t.Cleanup(func() { conf.Call.SendTaskEventToController = prev })
	s := newSession(conf.AiPentestTask{SessionId: "settle-1"}, conf.AiConfig{}, nil, "")
	s.Config.Provider = conf.AiProviderConfig{BaseUrl: srv.URL, Model: "mock", ApiKey: "k"}
	s.Config.ProviderGroups = nil
	return s
}

func TestSettlementFinishesWithOnlyWriteTools(t *testing.T) {
	// 假 LLM 固定回报 7 token/次；这里验证的是收尾回合的用量累加口径，关掉估算计费
	// （2026-12-20：服务商少报时 chatLLM 会按请求体估算，见 llm_usage_estimate.go）
	t.Setenv("TSS_AI_USAGE_ESTIMATE", "0")
	var calls int32
	s := newSettleTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		switch n {
		case 1:
			// 模型先试图探测（应被拒：工具表已收敛），再被引导到 finish
			fmt.Fprint(w, sseToolCall("c1", "http_request", `{"url":"http://a.com/x"}`))
		default:
			fmt.Fprint(w, sseToolCall("c2", "finish", `{"conclusion":"收尾结论","risk_confirmed":false,"session_title":"强制收尾","report":"## 漏洞描述\nx"}`))
		}
	})
	s.setCurrentStep(25)
	origTools := len(s.Tools)
	res, ok := s.runSettlement()
	if !ok {
		t.Fatal("收尾回合应以 finish 结束")
	}
	if res.Status != conf.AiTaskDone || !strings.Contains(res.ReportMarkdown, wrapupReportNote) {
		t.Fatalf("收尾结果应为 done 且报告带强制收尾抬头，实际 status=%s", res.Status)
	}
	if !strings.Contains(res.Conclusion, "收尾结论") || res.TokenUsage != 14 {
		t.Fatalf("结论/用量不符：%q tokens=%d", res.Conclusion, res.TokenUsage)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("应共 2 次 LLM 调用，实际 %d", got)
	}
	// 工具表已恢复
	if len(s.Tools) != origTools {
		t.Fatalf("收尾后工具表应恢复，实际 %d/%d", len(s.Tools), origTools)
	}
	// 探测请求在收尾回合里确实没有被执行（轨迹里没有它的 action 步骤）
	for _, st := range s.StepTrace {
		if st["step"] == "action" && st["tool"] == "http_request" {
			t.Fatal("收尾回合不应执行探测工具")
		}
	}
}

func TestSettlementGivesUpAfterRounds(t *testing.T) {
	var calls int32
	s := newSettleTestSession(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "text/event-stream")
		// 模型一直只输出文字、不调用工具
		fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"content":"我觉得还可以再试试"}}]}`+"\n\n"+"data: [DONE]\n\n")
	})
	_, ok := s.runSettlement()
	if ok {
		t.Fatal("模型始终不调用 finish 时收尾应放弃（交回原失败路径）")
	}
	if got := atomic.LoadInt32(&calls); got != settlementMaxRounds {
		t.Fatalf("应收在 %d 轮，实际调用 %d 次", settlementMaxRounds, got)
	}
	if len(s.Tools) == 0 {
		t.Fatal("放弃后工具表也应恢复")
	}
}
