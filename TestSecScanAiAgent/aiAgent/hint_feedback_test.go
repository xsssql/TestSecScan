package aiAgent

// hint_feedback_test.go —— 用户引导提示的"可见反馈"与"熔断后可继续"（2026-09-15 新增）
//
// 由来（用户实测，原始描述）：
//  1「AI 渗透代理 → 设置」里改了协议格式或其它配置点保存，**正在运行的会话不生效**；
//  2 历史任务里会话因失败结束时（尤其是 token 预算上限 200000，其它失败场景同理），
//    用户重新设置 token 预算后点「启用会话」再发消息，**消息不显示到会话过程里，
//    整个会话也没有任何反应**。
//
// 探针实测（先量后改，方法论同 3.72/3.82/3.91）把 ② 拆成两个独立缺口：
//   - 运行中投递提示只有 AiAgent 控制台日志，**事件流零反馈** → 用户"发完消息什么都没显示"；
//   - 已熔断会话的预算窗口只在用户**再点一次**「启用继续对话」时重置；用户调大预算后直接发消息
//     （GUI 的 armed 仍是上次的 true，界面不会再提示点启用）会被同一上限反复熔断 → "毫无反应"。
//
// 本文件固化修复后的行为，并给"人工阶段预算约束不得形同虚设"留下反向保护。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// hintLLM 假 LLM：恒定返回 finish，记录收到的请求体（用于断言提示确实进了上下文）
type hintLLM struct {
	mu   sync.Mutex
	reqs []string
}

func (h *hintLLM) start(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := json.Marshal(body["messages"])
		h.mu.Lock()
		h.reqs = append(h.reqs, string(raw))
		h.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte("data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"finish","arguments":"{\"conclusion\":\"ok\"}"}}]}}],"usage":{"total_tokens":5}}` + "\n\n"))
		fl.Flush()
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		fl.Flush()
	}))
	t.Cleanup(ts.Close)
	return ts
}

func (h *hintLLM) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.reqs)
}

func (h *hintLLM) saw(sub string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.reqs {
		if strings.Contains(r, sub) {
			return true
		}
	}
	return false
}

// captureEvents 捕获会话发出的过程事件（返回指针以便读取累积结果）
func captureEvents(t *testing.T) *[]conf.AiProgressEvent {
	t.Helper()
	var events []conf.AiProgressEvent
	oldSend := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(cmd string, payload any) error {
		if ev, ok := payload.(conf.AiProgressEvent); ok {
			events = append(events, ev)
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTaskEventToController = oldSend })
	return &events
}

// countType 统计某类事件条数
func countType(events []conf.AiProgressEvent, typ string) int {
	n := 0
	for _, e := range events {
		if e.Type == typ {
			n++
		}
	}
	return n
}

// waitTurnDone 等待会话离开活跃表且至少调用过一次 LLM（人工续聊轮在独立协程跑）
func waitTurnDone(t *testing.T, m *ManagerStruct, sessionId string, srv *hintLLM) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		_, active := m.sessions[sessionId]
		m.mu.Unlock()
		if !active && srv.count() > 0 {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// hintTestSession 构造一个带假 LLM 的可续聊会话
func hintTestSession(baseURL string) *Session {
	return &Session{
		Task: conf.AiPentestTask{
			SessionId: "s-hint", TaskIde: "t-hint", VulnHash: "v-hint",
			VulnDetail: conf.VulnerabilityDetail{VulnName: "x", URL: "http://t/"},
		},
		Config: conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: baseURL, Model: "mock", ApiKey: "k"},
			Agent:    conf.AiAgentRunConfig{MaxSteps: 25, TotalTimeoutSec: 60, MaxTokensPerTask: 200000},
		},
		Tools:      buildToolRegistry(),
		LLM:        newLLMClient(),
		Messages:   []chatMessage{{Role: "system", Content: "sys"}, {Role: "user", Content: "task"}},
		confirmers: map[string]chan bool{},
	}
}

// ── ① 运行中投递提示：必须产生可见反馈 ──────────────────────────────────────

// TestHintWhileRunningIsVisible 会话有回合在跑时投递提示：
// 事件流里必须出现 user_hint（用户原话）与 info（受理说明）——此前两者都没有，
// 用户"发完消息界面上什么都不显示"，只能怀疑消息没发出去。
func TestHintWhileRunningIsVisible(t *testing.T) {
	events := captureEvents(t)
	m := newTestManager()
	s := hintTestSession("http://127.0.0.1:1") // 不真调用 LLM
	m.mu.Lock()
	m.sessions["s-hint"] = s
	m.mu.Unlock()

	if err := m.SendUserHint("s-hint", "换个思路验证"); err != nil {
		t.Fatalf("运行中投递应成功: %v", err)
	}
	if got := countType(*events, conf.AiEventUserHint); got != 1 {
		t.Errorf("应恰好回显 1 条 user_hint 用户消息，实际 %d 条", got)
	}
	if got := countType(*events, conf.AiEventInfo); got != 1 {
		t.Errorf("应恰好给出 1 条 info 受理说明，实际 %d 条", got)
	}
	// 用户原话必须原样出现（GUI 用户气泡的文本来源）
	found := false
	for _, e := range *events {
		if e.Type == conf.AiEventUserHint && e.Content == "换个思路验证" {
			found = true
		}
	}
	if !found {
		t.Errorf("user_hint 事件应携带用户原话，实际 %+v", *events)
	}
	// 提示仍应入队等待循环注入（反馈不能替代投递本身）
	if got := s.TakePendingHints(); len(got) != 1 {
		t.Errorf("提示应同时入队，实际 %+v", got)
	}
}

// TestHintInjectionEmitsInfoOnly 注入到上下文时**只**补 info，不得再发一条 user_hint——
// 两处都发会让 GUI 出现两条重复的用户气泡（探针实测确认过该重复）。
func TestHintInjectionEmitsInfoOnly(t *testing.T) {
	srv := &hintLLM{}
	ts := srv.start(t)
	events := captureEvents(t)

	s := hintTestSession(ts.URL)
	s.ArmForResume(time.Minute)
	s.SetArmed(true)
	s.EnqueueHint("再验证一次注入")

	executeTask(s)

	if !srv.saw("再验证一次注入") {
		t.Fatal("提示应进入发给 LLM 的上下文")
	}
	if got := countType(*events, conf.AiEventUserHint); got != 0 {
		t.Errorf("注入处不得再发 user_hint（会与投递回显重复），实际 %d 条", got)
	}
	if got := countType(*events, conf.AiEventInfo); got == 0 {
		t.Error("注入处应发 info 说明「已采纳」")
	}
}

// ── ② 预算熔断后直接发消息（未再点启用）→ 必须能继续 ────────────────────────

// TestResumeAfterMeltdownWithoutRearming 会话因 token 预算熔断结束、用户把预算调大后
// **直接发消息**（不再点「启用继续对话」，因为 GUI 的 armed 仍是上次的 true）。
// 修复前：挨着旧基数判定，被同一上限立刻再次熔断 → "启用了、发消息也没反应、会话一直不动"。
func TestResumeAfterMeltdownWithoutRearming(t *testing.T) {
	srv := &hintLLM{}
	ts := srv.start(t)
	events := captureEvents(t)

	m := newTestManager()
	s := hintTestSession(ts.URL)
	// 模拟"用户此前已启用过续聊"（armed=true、人工模式已开、基数停留在旧值）
	s.SetArmed(true)
	s.ArmForResume(time.Minute)
	s.TokenUsage = 260000
	s.tokenBase = 100000 // 旧窗口：已用量 260000 - 100000 = 160000
	s.Finished = true
	s.markBudgetMeltdown() // 上一轮因预算熔断结束
	m.parkSession("s-hint", s)

	// 用户在设置页把预算调大（实时配置）
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: ts.URL, Model: "mock", ApiKey: "k"},
			Agent:    conf.AiAgentRunConfig{MaxSteps: 25, TotalTimeoutSec: 60, MaxTokensPerTask: 800000},
		}
	}

	if err := m.SendUserHint("s-hint", "继续验证"); err != nil {
		t.Fatalf("熔断后投递提示应成功: %v", err)
	}
	waitTurnDone(t, m, "s-hint", srv)

	if srv.count() == 0 {
		t.Fatal("会话未跑起来（无任何 LLM 调用）——用户看到的就是「没有任何反应」")
	}
	if !srv.saw("继续验证") {
		t.Error("用户提示应进入 LLM 请求")
	}
	if s.TokenUsedThisTurn() > s.tokenBudget() {
		t.Errorf("重开窗口后本轮用量 %d 不应超过预算 %d", s.TokenUsedThisTurn(), s.tokenBudget())
	}
	if got := countType(*events, conf.AiEventUserHint); got != 1 {
		t.Errorf("续聊轮应回显 1 条 user_hint，实际 %d 条", got)
	}
}

// TestBudgetMeltdownCompensationOnlyOnce 反向保护：补偿窗口**只在熔断后的第一次投递**给，
// 消费即清。否则用户每发一条提示就白送一份预算，人工阶段的预算约束形同虚设
// （与 TestArmForResumeDoesNotResetBudgetRepeatedly 是同一约束的另一面）。
func TestBudgetMeltdownCompensationOnlyOnce(t *testing.T) {
	s := &Session{}
	s.TokenUsage = 1000
	s.markBudgetMeltdown()

	if !s.ConsumeBudgetMeltdown() {
		t.Fatal("熔断标记应可被消费一次")
	}
	if s.ConsumeBudgetMeltdown() {
		t.Error("熔断标记不得被重复消费（否则每次投递都白送预算）")
	}
	// GrantFreshBudget 也应清掉标记（显式启用路径与补偿路径互斥）
	s.markBudgetMeltdown()
	s.GrantFreshBudget()
	if s.ConsumeBudgetMeltdown() {
		t.Error("GrantFreshBudget 后不应再有待消费的熔断标记")
	}
}

// TestNonMeltdownFailureKeepsBudgetWindow 反向保护：会话因**其它原因**（轮数/超时/LLM 失败）
// 结束时不得触发预算补偿——那会变成"任何失败后的第一条提示都白送预算"。
func TestNonMeltdownFailureKeepsBudgetWindow(t *testing.T) {
	s := &Session{}
	s.TokenUsage = 1000
	if s.ConsumeBudgetMeltdown() {
		t.Error("未熔断的会话不应有补偿窗口")
	}
}

// ── ③ 运行限制/沙盒策略等设置保存后对运行中会话生效 ─────────────────────────

// TestPolicyAndSandboxFollowLiveConfig 无人值守策略、确认超时、默认沙盒、浏览器无头
// 都必须跟随实时配置。此前它们读创建时快照，用户"改了设置保存、运行中的会话不生效"。
func TestPolicyAndSandboxFollowLiveConfig(t *testing.T) {
	s := &Session{
		Config: conf.AiConfig{
			Agent:   conf.AiAgentRunConfig{ConfirmTimeoutSec: 120, DefaultSandbox: "safe", UnattendedPolicy: "deny"},
			Browser: conf.AiBrowserConfig{Headless: true},
		},
	}
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: "https://x/v1", Model: "m"},
			Agent:    conf.AiAgentRunConfig{ConfirmTimeoutSec: 300, DefaultSandbox: "full", UnattendedPolicy: "allow"},
			Browser:  conf.AiBrowserConfig{Headless: false},
		}
	}

	if got := s.unattendedPolicy(); got != "allow" {
		t.Errorf("无人值守策略应跟随实时配置为 allow，实际 %s", got)
	}
	if got := s.confirmWaitSeconds(); got != 300 {
		t.Errorf("确认超时应跟随实时配置为 300，实际 %d", got)
	}
	if got := s.effectiveDefaultSandbox(); got != "full" {
		t.Errorf("默认沙盒应跟随实时配置为 full，实际 %s", got)
	}
	if s.effectiveHeadless() {
		t.Error("无头开关应跟随实时配置为 false")
	}
}

// TestAllZeroLiveConfigNotIgnored 用户把运行限制四项**全部设为 0**（语义"不限制/用默认"）时，
// 实时配置不得被整体忽略——其中 DefaultSandbox / UnattendedPolicy 等字符串开关必须照样生效。
//
// 这正是本轮修掉的判据缺陷：此前 realtimeAgentConfig 用"四个数值字段是否全 0"判断可用性，
// 于是这种配置下整份实时配置退回过期快照，连沙盒策略都改不动。
func TestAllZeroLiveConfigNotIgnored(t *testing.T) {
	s := &Session{
		Config: conf.AiConfig{
			Agent: conf.AiAgentRunConfig{
				MaxSteps: 25, TotalTimeoutSec: 900, MaxTokensPerTask: 200000,
				DefaultSandbox: "safe", UnattendedPolicy: "deny", ConfirmTimeoutSec: 120,
			},
		},
		liveConfigReady: func() bool { return true },
	}
	s.liveConfig = func() conf.AiConfig {
		return conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: "https://x/v1", Model: "m"},
			Agent: conf.AiAgentRunConfig{
				// 运行限制四项全 0（=不限制/用默认），但沙盒与策略是用户显式改成的新值
				MaxSteps: 0, AuditMaxSteps: 0, TotalTimeoutSec: 0, MaxTokensPerTask: 0,
				DefaultSandbox: "full", UnattendedPolicy: "allow", ConfirmTimeoutSec: 300,
			},
		}
	}

	if got := s.effectiveDefaultSandbox(); got != "full" {
		t.Errorf("全 0 运行限制下沙盒仍应用实时值 full，实际 %s（实时配置被整体忽略）", got)
	}
	if got := s.unattendedPolicy(); got != "allow" {
		t.Errorf("全 0 运行限制下策略仍应用实时值 allow，实际 %s", got)
	}
	if got := s.confirmWaitSeconds(); got != 300 {
		t.Errorf("全 0 运行限制下确认超时仍应用实时值 300，实际 %d", got)
	}
	// 数值语义：0 = 不限制（2026-09-16 统一）。
	// 注意与轮数的差异：MaxSteps=0 是"用默认轮数"，而 token 预算 0 是"**不限制**"
	// （用户明确要求，见 TestTokenBudgetZeroMeansUnlimited）——两者都取 0，语义不同。
	// 关键是**不能**出现"预算 0 → 立刻熔断"（熔断判定有 `budget > 0` 守卫）。
	if got := s.tokenBudget(); got != 0 {
		t.Errorf("预算设为 0 应表示「不限制」（返回 0），实际 %d", got)
	}
	if got := s.effectiveMaxSteps(); got != defaultAgentMaxSteps {
		t.Errorf("轮数设为 0 应按默认 %d 解释，实际 %d", defaultAgentMaxSteps, got)
	}
}

// TestConfigNotPushedFallsBackToSnapshot 配置**尚未下发**（控制器还没发 SetAiConfig）时
// 必须回落创建时快照，不能拿零值配置把轮数/预算/策略一并清 0。
func TestConfigNotPushedFallsBackToSnapshot(t *testing.T) {
	s := &Session{
		Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{
			MaxSteps: 40, MaxTokensPerTask: 500000, DefaultSandbox: "safe", UnattendedPolicy: "deny",
		}},
		liveConfig:      func() conf.AiConfig { return conf.AiConfig{} }, // 零值
		liveConfigReady: func() bool { return false },
	}
	if got := s.effectiveMaxSteps(); got != 40 {
		t.Errorf("配置未下发时应回落快照轮数 40，实际 %d", got)
	}
	if got := s.tokenBudget(); got != 500000 {
		t.Errorf("配置未下发时应回落快照预算 500000，实际 %d", got)
	}
	if got := s.effectiveDefaultSandbox(); got != "safe" {
		t.Errorf("配置未下发时应回落快照沙盒 safe，实际 %s", got)
	}
}
