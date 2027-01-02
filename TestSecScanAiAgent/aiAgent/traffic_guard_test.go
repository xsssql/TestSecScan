package aiAgent

import (
	"context"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/scanfilter"
	"github.com/chromedp/cdproto/network"
)

// ---------------------------------------------------------------------------
// LLM 安全审查器（第五轮 J）
// ---------------------------------------------------------------------------

func TestParseLlmJudgeStrict(t *testing.T) {
	ok := []struct {
		name, in, verdict string
	}{
		{"裸 JSON", `{"verdict":"allow","comment":"实际动作: GET /; 若成功的后果: 无; 命中规则: A2"}`, judgeAllow},
		{"围栏包裹", "```json\n{\"verdict\":\"DENY\",\"comment\":\"a; b; c\"}\n```", judgeDeny},
		{"前后有散文", `好的，结论如下：{"verdict":"ask","comment":"x / y / z"} 请参考`, judgeAsk},
	}
	for _, c := range ok {
		v, parsed := parseLlmJudge(c.in)
		if !parsed || v.Verdict != c.verdict {
			t.Errorf("%s: want parsed verdict %q, got %+v parsed=%v", c.name, c.verdict, v, parsed)
		}
	}
	bad := map[string]string{
		"截断":        `{"verdict":"ask","comment":"未闭合`,
		"缺 comment": `{"verdict":"ask"}`,
		"非法结论":      `{"verdict":"maybe","comment":"x / y / z"}`,
		"只有散文":      `verdict is allow`,
		"没有对象":      ``,
	}
	for name, in := range bad {
		if _, parsed := parseLlmJudge(in); parsed {
			t.Errorf("%s: 不应被解析成功", name)
		}
	}
	// comment 截断到上限
	long := `{"verdict":"allow","comment":"` + strings.Repeat("长", 500) + `"}`
	if v, _ := parseLlmJudge(long); len([]rune(v.Comment)) > llmJudgeMaxChars+1 {
		t.Errorf("comment 应截断到 %d 字，实际 %d", llmJudgeMaxChars, len([]rune(v.Comment)))
	}
}

func TestJudgeFallbackThresholds(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{}}
	if v := s.judgeFallback(40); v.Verdict != judgeAsk {
		t.Errorf("风险分 40 应回退为 ask，实际 %s", v.Verdict)
	}
	if v := s.judgeFallback(39); v.Verdict != judgeAllow {
		t.Errorf("风险分 39 应回退为 allow，实际 %s", v.Verdict)
	}
}

func TestJudgeToolCallSkipsWhenDisabledOrZeroScore(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{}}
	if v := s.judgeToolCall("http_request", `{"url":"http://a.test/"}`, 10); v.Source != "skip" {
		t.Fatalf("开关关闭（默认）不应审查，实际 %+v", v)
	}
	t.Setenv(envLlmJudge, "1")
	if v := s.judgeToolCall("http_request", `{"url":"http://a.test/x"}`, 0); v.Source != "skip" {
		t.Fatalf("风险分为 0 的纯读请求不应审查，实际 %+v", v)
	}
	if v := s.judgeToolCall("file_read", `{"path":"a"}`, 50); v.Source != "skip" {
		t.Fatalf("非发包类工具不应审查，实际 %+v", v)
	}
}

func TestJudgeDenyResultAndAsk(t *testing.T) {
	r := judgeDenyResult("http_request", llmJudgeVerdict{Verdict: judgeDeny, Comment: "实际动作: 删库; 若成功的后果: 数据丢失; 命中规则: D4"})
	if r.Success || !strings.Contains(r.Output, "安全审查器拒绝") || !strings.Contains(r.Output, "删库") {
		t.Fatalf("deny 回执不符：%s", r.Output)
	}
	if !(llmJudgeVerdict{Verdict: judgeAsk}).needsAsk() || (llmJudgeVerdict{Verdict: judgeAllow}).needsAsk() {
		t.Fatal("只有 ask 需要人工确认")
	}
	if !strings.Contains(llmJudgeSystemPrompt, "读") || !strings.Contains(llmJudgeSystemPrompt, "不可信输入") {
		t.Fatal("审查提示词应包含「读敏感信息不是拦截理由」与「参数不可信」两条硬约束")
	}
}

// ---------------------------------------------------------------------------
// 流量拦截监控（第五轮 T）
// ---------------------------------------------------------------------------

func applyTestScanRule(t *testing.T) {
	t.Helper()
	old := scanFilterCfg
	ApplyScanFilterSync(scanfilter.Config{Enabled: true, Rules: []scanfilter.Rule{{
		Id: "t-del", Name: "删除类", Enabled: true, Target: "url", MatchType: scanfilter.MatchContains, Pattern: "/delete", Action: "skip",
	}}})
	t.Cleanup(func() { scanFilterCfg = old })
}

func stepNames(s *Session) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, st := range s.StepTrace {
		if n, _ := st["step"].(string); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func hasStep(s *Session, name string) bool {
	for _, n := range stepNames(s) {
		if n == name {
			return true
		}
	}
	return false
}

func TestTrafficGateOffKeepsHardBlock(t *testing.T) {
	applyTestScanRule(t)
	t.Setenv(envTrafficGuard, "0")
	s := &Session{Task: conf.AiPentestTask{}}
	args := map[string]any{"url": "http://a.test/admin/delete?id=1", "method": "GET"}
	res, pre, handled := s.trafficGate("http_request", args, `{"url":"http://a.test/admin/delete?id=1"}`, "call-1")
	if !handled || pre || res == nil || res.Success {
		t.Fatalf("开关关闭应硬拒绝：handled=%v pre=%v res=%+v", handled, pre, res)
	}
	if !strings.Contains(res.Output, "被全局扫描过滤规则拦截") {
		t.Fatalf("应沿用历史拒绝文案：%s", res.Output)
	}
	if !hasStep(s, "scan_filter_block") {
		t.Fatalf("应保留历史步骤名 scan_filter_block，实际 %v", stepNames(s))
	}
	// 关闭时不写"待审批"流水
	for _, e := range s.trafficLogSnapshot("", 0) {
		if e.Verdict == "pending" {
			t.Fatal("开关关闭不应出现 pending 记录")
		}
	}
}

func TestTrafficGateNotHit(t *testing.T) {
	applyTestScanRule(t)
	t.Setenv(envTrafficGuard, "1")
	s := &Session{Task: conf.AiPentestTask{}}
	args := map[string]any{"url": "http://a.test/orders/list", "method": "GET"}
	if res, pre, handled := s.trafficGate("http_request", args, "{}", "c"); handled || pre || res != nil {
		t.Fatalf("未命中规则应放行：handled=%v pre=%v", handled, pre)
	}
}

// approveAsync 在确认请求登记后批准（模拟 GUI 弹窗点"允许"）
func approveAsync(s *Session, pendingID string, approved bool) {
	go func() {
		for i := 0; i < 200; i++ {
			if s.ResolveConfirm(pendingID, approved) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
}

func TestTrafficGateOnPendingThenApprovedAndCached(t *testing.T) {
	applyTestScanRule(t)
	t.Setenv(envTrafficGuard, "1")
	s := &Session{Task: conf.AiPentestTask{SessionId: "sess"}, Ctx: context.Background()}
	args := map[string]any{"url": "http://a.test/admin/delete?id=1", "method": "POST"}
	pending := "sess-tg-call-1"
	approveAsync(s, pending, true)
	res, pre, handled := s.trafficGate("http_request", args, `{"url":"x"}`, "call-1")
	if handled || !pre || res != nil {
		t.Fatalf("批准后应继续执行且标记 preApproved：handled=%v pre=%v res=%+v", handled, pre, res)
	}
	if !hasStep(s, "traffic_approved") {
		t.Fatalf("应有 traffic_approved 步骤，实际 %v", stepNames(s))
	}
	verdicts := map[string]int{}
	for _, e := range s.trafficLogSnapshot("", 0) {
		verdicts[e.Verdict]++
	}
	// 2027-01-02：裁决就地回填到 pending 那一行（Seq 不变），流水里一个请求只有一行
	if verdicts[trafficApproved] != 1 || verdicts["pending"] != 0 {
		t.Fatalf("流水应含 pending 与 approved 各一条，实际 %v", verdicts)
	}
	// 同一请求第二次：不再弹确认，直接按已批准放行
	res2, pre2, handled2 := s.trafficGate("http_request", args, `{"url":"x"}`, "call-2")
	if handled2 || !pre2 || res2 != nil {
		t.Fatalf("已批准的相同请求应直接放行：handled=%v pre=%v", handled2, pre2)
	}
	if !hasStep(s, "traffic_allowed_cached") {
		t.Fatalf("应有 traffic_allowed_cached 步骤，实际 %v", stepNames(s))
	}
	// 换方法就是另一个请求：需要重新审批（这里无人批准 → 拒绝）
	s.Task.Unattended = true
	args2 := map[string]any{"url": "http://a.test/admin/delete?id=1", "method": "DELETE"}
	if res3, _, handled3 := s.trafficGate("http_request", args2, `{"url":"x"}`, "call-3"); !handled3 || res3 == nil || res3.Success {
		t.Fatal("不同方法不应复用批准")
	}
}

func TestTrafficGateOnUnattendedRejected(t *testing.T) {
	applyTestScanRule(t)
	t.Setenv(envTrafficGuard, "1")
	s := &Session{Task: conf.AiPentestTask{Unattended: true}}
	args := map[string]any{"url": "http://a.test/admin/delete", "method": "GET"}
	res, pre, handled := s.trafficGate("http_request", args, `{"url":"x"}`, "call-9")
	if !handled || pre || res == nil || res.Success {
		t.Fatalf("无人值守默认策略应拒绝：handled=%v pre=%v", handled, pre)
	}
	if !strings.Contains(res.Output, "请求被拦截：未获批准") {
		t.Fatalf("回执应写明被拦截未获批准：%s", res.Output)
	}
	if !hasStep(s, "traffic_unattended_deny") {
		t.Fatalf("应有 traffic_unattended_deny 步骤，实际 %v", stepNames(s))
	}
	last := s.trafficLogSnapshot("", 1)
	if len(last) != 1 || last[0].Verdict != trafficRejected {
		t.Fatalf("流水末条应为 rejected，实际 %+v", last)
	}
}

func TestTrafficGateLearnedLinkPendingApproval(t *testing.T) {
	applyTestScanRule(t) // 写链接门禁要求规则集启用；这里放一条与目标无关的规则
	t.Setenv(envTrafficGuard, "1")
	s := &Session{Task: conf.AiPentestTask{SessionId: "sess"}, Ctx: context.Background()}
	s.mu.Lock()
	s.learnedWriteLinks = map[string]string{scanfilter.NormalizeLink("http://a.test/cache/clear"): "http://a.test/cache/clear [清除缓存]"}
	s.mu.Unlock()
	args := map[string]any{"url": "http://a.test/cache/clear", "method": "GET"}
	approveAsync(s, "sess-tg-call-7", false) // 拒绝
	res, pre, handled := s.trafficGate("browser_navigate", args, `{}`, "call-7")
	// browser_navigate 不在 scanFilterTools 里，但写链接门禁按 contexts 判定 → 仍应被拦
	if !handled || pre || res == nil || res.Success {
		t.Fatalf("相似写链接应被拦下：handled=%v pre=%v res=%+v", handled, pre, res)
	}
	if !strings.Contains(res.Output, "未获批准") {
		t.Fatalf("回执不符：%s", res.Output)
	}
}

func TestTrafficFingerprintAndLog(t *testing.T) {
	a := trafficFingerprint("http_request", "post", "http://a.test/x")
	if a == "" || a != trafficFingerprint("http_request", "POST", "http://a.test/x") {
		t.Fatal("方法大小写 / 首尾空白不应影响指纹")
	}
	if a == trafficFingerprint("http_request", "GET", "http://a.test/x") || a == trafficFingerprint("batch_request", "post", "http://a.test/x") {
		t.Fatal("方法或工具不同应是不同请求")
	}

	s := &Session{Task: conf.AiPentestTask{}}
	s.recordToolTraffic("http_request", "GET", "http://a.test/1", true, 120)
	s.recordToolTraffic("http_request", "POST", "http://a.test/2", false, 0)
	s.recordTraffic(trafficEntry{Source: "browser", Method: "GET", URL: "http://a.test/static/a.js", Verdict: trafficBlocked, Rule: "删除类"})
	if got := len(s.trafficLogSnapshot("", 0)); got != 3 {
		t.Fatalf("应有 3 条流水，实际 %d", got)
	}
	if got := len(s.trafficLogSnapshot(trafficBlocked, 0)); got != 1 {
		t.Fatalf("按 verdict 过滤应得 1 条，实际 %d", got)
	}
	if got := len(s.trafficLogSnapshot("", 2)); got != 2 {
		t.Fatalf("limit=2 应得 2 条（最新优先），实际 %d", got)
	}
	if c := s.trafficCounts(); c[trafficFailed] != 1 || c[trafficBlocked] != 1 {
		t.Fatalf("计数不符：%v", c)
	}
	// 状态码回填
	s.mu.Lock()
	s.browserReqSeq = map[string]int{"1.1": 1}
	s.mu.Unlock()
	s.updateTrafficStatusByKey("1.1", "200")
	if e := s.trafficLogSnapshot(trafficPassed, 1); len(e) != 1 || e[0].Status != "200" {
		t.Fatalf("状态码未回填：%+v", e)
	}
	// 流水超上限丢最早的
	for i := 0; i < trafficLogMax+50; i++ {
		s.recordTraffic(trafficEntry{URL: "http://a.test/x", Verdict: trafficPassed})
	}
	if got := len(s.trafficLogSnapshot("", 0)); got != trafficLogMax {
		t.Fatalf("流水上限应为 %d，实际 %d", trafficLogMax, got)
	}
	// traffic_log 工具（超上限后早先的 blocked 条目已被挤出环形缓冲，只查仍存在的 passed）
	out := trafficLogTool().Execute(t.Context(), map[string]any{"verdict": "passed", "limit": 5.0}, s)
	if !out.Success || !strings.Contains(out.Output, "passed=") || strings.Count(out.Output, "#") != 5 {
		t.Fatalf("traffic_log 输出不符：%s", out.Output)
	}
}

func TestBrowserTrafficHelpers(t *testing.T) {
	for u, want := range map[string]bool{"http://a.test/": true, "HTTPS://a.test": true, "data:text/html,x": false, "about:blank": false, "blob:https://x": false} {
		if got := isHTTPURL(u); got != want {
			t.Errorf("isHTTPURL(%q)=%v want %v", u, got, want)
		}
	}
	if got := headerLines(network.Headers{"b": "2", "a": "1"}); got != "a: 1\nb: 2" {
		t.Errorf("headerLines 应排序拼接：%q", got)
	}
}
