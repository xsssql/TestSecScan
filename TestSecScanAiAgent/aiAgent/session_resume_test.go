package aiAgent

// session_resume_test.go —— 会话续聊（2026-09-14 新增）
//
// 覆盖用户需求：「任务结束后仍可继续对话（提供启用入口，人工对话不计入最大轮数）」，
// 以及一个顺带修复的真实缺陷：用户引导提示此前从未进入 AI 上下文。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// ── 会话级原语 ──────────────────────────────────────────────────────────────

// TestArmForResume 启用续聊：清 finished、进人工模式、换新 ctx、给出新 token 预算基数
func TestArmForResume(t *testing.T) {
	s := &Session{Messages: []chatMessage{{Role: "user", Content: "旧上下文"}}}
	s.Finished = true
	s.TokenUsage = 12345

	s.ArmForResume(time.Minute)

	if s.IsFinished() {
		t.Error("启用后 Finished 应被清除（否则无法再上报本轮结果）")
	}
	if !s.ManualModeOn() {
		t.Error("启用后应进入人工续聊模式")
	}
	if s.Ctx == nil || s.Ctx.Err() != nil {
		t.Error("应换上一个未取消的新 ctx（上一轮 release 会把旧 ctx 取消）")
	}
	if got := s.TokenUsedThisTurn(); got != 0 {
		t.Errorf("续聊起点 token 基数应等于已用量（本轮用量从 0 计），实际 %d", got)
	}
	// 上下文必须原样保留 —— 这正是"续聊"与"重跑任务"的区别
	if len(s.Messages) != 1 || s.Messages[0].Content != "旧上下文" {
		t.Errorf("续聊不得丢弃既有对话上下文: %+v", s.Messages)
	}
	// 重复 Arm 不应把 token 基数重置为 0（第二次续聊轮次仍累积在人工阶段内）
	s.TokenUsage = 13000
	s.ArmForResume(time.Minute)
	if got := s.TokenUsedThisTurn(); got != 655 {
		t.Errorf("重复启用不应重置 token 基数，实际本轮用量 %d", got)
	}
}

// TestPendingHintLifecycle 提示入队 → 取走清空；armed 标志读写
func TestPendingHintLifecycle(t *testing.T) {
	s := &Session{}
	s.EnqueueHint("第一条")
	s.EnqueueHint("第二条")
	got := s.TakePendingHints()
	if len(got) != 2 || got[0] != "第一条" || got[1] != "第二条" {
		t.Fatalf("提示队列应按 FIFO 返回，实际 %+v", got)
	}
	if again := s.TakePendingHints(); len(again) != 0 {
		t.Errorf("取走后应清空，实际 %+v", again)
	}
	s.EnqueueHint("") // 空提示忽略
	if len(s.TakePendingHints()) != 0 {
		t.Error("空提示不应入队")
	}
	if s.IsArmed() {
		t.Error("默认未启用")
	}
	s.SetArmed(true)
	if !s.IsArmed() {
		t.Error("SetArmed(true) 后应为已启用")
	}
}

// TestTryStartManualTurn 空闲→占用；占用中再调用应失败（提示应改为入队）
func TestTryStartManualTurn(t *testing.T) {
	s := &Session{Finished: true}
	if !s.TryStartManualTurn() {
		t.Fatal("空闲会话应能启动一轮")
	}
	if s.TryStartManualTurn() {
		t.Error("已在运行时应拒绝再次启动（防并发双循环）")
	}
	s.MarkTurnRunning(false)
	if !s.TryStartManualTurn() {
		t.Error("回合结束后应能再次启动")
	}
}

// ── 管理器侧：parked 保留 / 启用 / 提示投递 ─────────────────────────────────

func newTestManager() *ManagerStruct {
	m := &ManagerStruct{
		sessions: map[string]*Session{},
		parked:   map[string]*Session{},
		sem:      make(chan struct{}, 1),
		semSize:  1,
	}
	return m
}

// TestParkKeepsContextAndLRU 会话结束后保留上下文，超出上限按 LRU 淘汰
func TestParkKeepsContextAndLRU(t *testing.T) {
	m := newTestManager()
	for i := 0; i < maxParkedSessions+5; i++ {
		id := "s-" + string(rune('a'+i))
		s := &Session{Messages: []chatMessage{{Role: "user", Content: id}}}
		s.Finished = true
		m.parkSession(id, s)
	}
	m.mu.Lock()
	n := len(m.parked)
	m.mu.Unlock()
	if n != maxParkedSessions {
		t.Errorf("parked 应受上限 %d 约束，实际 %d", maxParkedSessions, n)
	}
	// 最早的应被淘汰，最近的应保留
	m.mu.Lock()
	_, oldestKept := m.parked["s-a"]
	newest := m.parked["s-"+string(rune('a'+maxParkedSessions+4))]
	m.mu.Unlock()
	if oldestKept {
		t.Error("最旧的会话应被 LRU 淘汰")
	}
	if newest == nil {
		t.Fatal("最新结束的会话应保留")
	}
	if len(newest.Messages) != 1 {
		t.Errorf("保留的会话上下文应完整，实际 %+v", newest.Messages)
	}
}

// TestResumeSessionArmsWithoutStarting 启用只是"武装"，不启动循环（等用户第一条提示）
func TestResumeSessionArmsWithoutStarting(t *testing.T) {
	m := newTestManager()
	s := &Session{Messages: []chatMessage{{Role: "user", Content: "历史"}}}
	s.Finished = true
	m.parkSession("s1", s)

	if err := m.ResumeSession("s1"); err != nil {
		t.Fatalf("启用续聊失败: %v", err)
	}
	if !s.IsArmed() {
		t.Error("启用后应标记 armed")
	}
	if s.IsFinished() {
		t.Error("启用后 Finished 应清除")
	}
	m.mu.Lock()
	inActive := m.sessions["s1"] != nil
	m.mu.Unlock()
	if inActive {
		t.Error("启用不应把会话放入活跃表（活跃表只保留有回合在跑的会话）")
	}
	if s.ManualModeOn() == false {
		// ArmForResume 在启用时调用，ManualMode 应为真
		t.Error("启用后应处于人工模式")
	}
}

// TestResumeSessionUnknown 上下文已释放（未 park / 被淘汰 / 节点重启）时给出明确错误
func TestResumeSessionUnknown(t *testing.T) {
	m := newTestManager()
	err := m.ResumeSession("not-exist")
	if err == nil || !strings.Contains(err.Error(), "上下文已释放") {
		t.Errorf("应明确提示上下文已释放，实际 %v", err)
	}
}

// TestSendUserHintGating 提示投递的三种情形：运行中入队 / 未启用报错 / 上下文释放报错
func TestSendUserHintGating(t *testing.T) {
	m := newTestManager()

	// ① 运行中（未结束）→ 入队，不启动新回合
	running := &Session{}
	m.mu.Lock()
	m.sessions["run"] = running
	m.mu.Unlock()
	if err := m.SendUserHint("run", "继续测认证"); err != nil {
		t.Fatalf("运行中投递提示应成功: %v", err)
	}
	if got := running.TakePendingHints(); len(got) != 1 || got[0] != "继续测认证" {
		t.Errorf("提示应入队等待循环注入，实际 %+v", got)
	}

	// ② 已结束但未启用 → 明确要求先启用（不再静默丢弃）
	finished := &Session{}
	finished.Finished = true
	m.parkSession("done", finished)
	err := m.SendUserHint("done", "再验证一次")
	if err == nil || !strings.Contains(err.Error(), "启用继续对话") {
		t.Errorf("未启用应提示先启用，实际 %v", err)
	}

	// ③ 未启用但已 armed → 应启动一轮（此处只校验状态迁移，不等 LLM）
	finished.SetArmed(true)
	if err := m.SendUserHint("done", "再验证一次"); err != nil {
		t.Fatalf("已启用投递应成功: %v", err)
	}
	m.mu.Lock()
	_, inActive := m.sessions["done"]
	m.mu.Unlock()
	if !inActive {
		t.Error("已启用的会话应被提升为活跃会话")
	}

	// ④ 不存在的会话 → 上下文已释放
	if err := m.SendUserHint("ghost", "hi"); err == nil || !strings.Contains(err.Error(), "上下文已释放") {
		t.Errorf("未知会话应提示上下文已释放，实际 %v", err)
	}
}

// ── 端到端：人工续聊轮（不重放开场 / 上下文保留 / 提示注入 / 不限轮数）──────

// finishLLMServer 假 LLM：每轮返回一次 finish 工具调用，并记录收到的请求体
type finishLLMServer struct {
	mu       sync.Mutex
	requests []map[string]any
	rounds   int // 期望在第几轮返回 finish（>=1）
}

func (f *finishLLMServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.requests = append(f.requests, body)
		n := len(f.requests)
		f.mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		// 前 n-1 轮：普通文本回复（不含工具调用）→ 循环继续；第 n 轮：finish 收尾
		var chunks []string
		if n < f.rounds {
			chunks = []string{`{"choices":[{"delta":{"content":"继续中"}}]}`}
		} else {
			chunks = []string{`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"finish","arguments":"{\"conclusion\":\"已继续完成\"}"}}]}}],"usage":{"total_tokens":7}}`}
		}
		for _, c := range chunks {
			_, _ = w.Write([]byte("data: " + c + "\n\n"))
			fl.Flush()
		}
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		fl.Flush()
	}))
	t.Cleanup(ts.Close)
	return ts
}

// TestManualResumeTurnEndToEnd 人工续聊一轮的端到端行为：
//   - 不重放开场（消息数与既有上下文一致地"只增不减地追加"，不重复插入 system 提示）
//   - 用户提示被注入为 user 消息并出现在发给 LLM 的请求里
//   - **不受最大轮数限制**（MaxSteps=1 时仍能跑满多轮直到 finish）
func TestManualResumeTurnEndToEnd(t *testing.T) {
	srv := &finishLLMServer{rounds: 3} // 需要 3 轮才会 finish
	ts := srv.start(t)

	var events []conf.AiProgressEvent
	oldSend := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(cmd string, payload any) error {
		if ev, ok := payload.(conf.AiProgressEvent); ok {
			events = append(events, ev)
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTaskEventToController = oldSend })

	// 模拟"已结束的会话"：既有上下文（system + 任务 + 若干轮历史）
	s := &Session{
		Task: conf.AiPentestTask{
			SessionId: "sess-1", TaskIde: "task-1", VulnHash: "v-1",
			VulnDetail: conf.VulnerabilityDetail{VulnName: "测试漏洞", URL: "http://t/"},
		},
		Config: conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: ts.URL, Model: "mock", ApiKey: "k"},
			Agent:    conf.AiAgentRunConfig{MaxSteps: 1, TotalTimeoutSec: 60}, // 常规模式只允许 1 轮
		},
		Tools: buildToolRegistry(),
		LLM:   newLLMClient(),
		Messages: []chatMessage{
			{Role: "system", Content: "原始系统提示"},
			{Role: "user", Content: "原始任务上下文"},
			{Role: "assistant", Content: "第一轮历史结论"},
		},
		confirmers: map[string]chan bool{},
	}
	ctxBefore := len(s.Messages)

	// 用户：启用继续对话 → 发一条提示
	s.ArmForResume(time.Minute)
	s.SetArmed(true)
	s.EnqueueHint("刚才的注入再验证一次")

	// 直接跑一轮人工续聊（等价于 Manager.runResumeTurn 的核心调用）
	executeTask(s)

	// ① 上下文保留且未被重放开场重置：原有 3 条消息仍在最前面
	if len(s.Messages) < ctxBefore {
		t.Fatalf("上下文被丢弃：执行前 %d 条，执行后 %d 条", ctxBefore, len(s.Messages))
	}
	if s.Messages[0].Content != "原始系统提示" {
		t.Errorf("不得重放开场覆盖既有系统提示，实际首条: %q", s.Messages[0].Content)
	}
	if strings.Contains(s.Messages[1].Content, "任务信息") && ctxBefore == 3 {
		// 原始任务上下文应保持原样（未被重新生成的 task 消息替换）
		if s.Messages[1].Content != "原始任务上下文" {
			t.Errorf("不得重放任务上下文，实际: %q", s.Messages[1].Content)
		}
	}

	// ② 用户提示被注入为 user 消息，并确实出现在发给 LLM 的第三轮请求里
	injected := false
	for _, m := range s.Messages {
		if m.Role == "user" && strings.Contains(m.Content, "刚才的注入再验证一次") {
			injected = true
		}
	}
	if !injected {
		t.Fatalf("用户提示未注入会话上下文: %+v", s.Messages)
	}
	srv.mu.Lock()
	reqs := srv.requests
	srv.mu.Unlock()
	if len(reqs) < 3 {
		t.Fatalf("应调用 LLM 3 轮（MaxSteps=1 不应限制人工续聊），实际 %d 轮", len(reqs))
	}
	found := false
	for _, r := range reqs {
		raw, _ := json.Marshal(r["messages"])
		if strings.Contains(string(raw), "刚才的注入再验证一次") {
			found = true
		}
	}
	if !found {
		t.Error("发给 LLM 的请求里应包含用户提示")
	}

	// ③ 事件流里应看到"已重新启用/继续人工对话"，且含"轮数不限"说明
	hasResumeInfo := false
	for _, e := range events {
		if e.Type == conf.AiEventInfo && strings.Contains(e.Content, "继续人工对话") {
			hasResumeInfo = true
		}
	}
	if !hasResumeInfo {
		t.Error("续聊开始时应发一条 info 事件说明已重新启用")
	}
	// ④ 本轮结束：会话回到可再次续聊的状态
	if !s.IsFinished() {
		t.Error("finish 后会话应标记结束")
	}
}

// TestFirstRunStillHonorsMaxSteps 回归保护：常规（非续聊）会话仍受 MaxSteps 限制，
// 保证"人工对话不计入轮数"没有把普通任务的防护一起放开。
func TestFirstRunStillHonorsMaxSteps(t *testing.T) {
	srv := &finishLLMServer{rounds: 99} // 永远不 finish
	ts := srv.start(t)

	oldSend := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(cmd string, payload any) error { return nil }
	t.Cleanup(func() { conf.Call.SendTaskEventToController = oldSend })

	s := &Session{
		Task: conf.AiPentestTask{
			SessionId: "sess-2", VulnHash: "v-2",
			VulnDetail: conf.VulnerabilityDetail{VulnName: "x", URL: "http://t/"},
		},
		Config: conf.AiConfig{
			Provider: conf.AiProviderConfig{BaseUrl: ts.URL, Model: "mock", ApiKey: "k"},
			Agent:    conf.AiAgentRunConfig{MaxSteps: 2, TotalTimeoutSec: 60},
		},
		Tools:      buildToolRegistry(),
		LLM:        newLLMClient(),
		confirmers: map[string]chan bool{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s.Ctx, s.Cancel = ctx, cancel // 常规执行也必须有 ctx（executeTask 首轮即检查取消/超时）

	executeTask(s)
	srv.mu.Lock()
	n := len(srv.requests)
	srv.mu.Unlock()
	// 2026-12-19 起主循环耗尽后会进入「强制收尾回合」（见 wrapup.go）：工具表只留写回类工具、
	// 最多再 settlementMaxRounds 轮。该假模型永远不 finish，所以收尾回合用满即放弃。
	// 主循环本身仍严格受 MaxSteps=2 限制——这一点由「总次数 = 2 + 收尾上限」共同保证。
	if want := 2 + settlementMaxRounds; n != want {
		t.Errorf("常规会话应为 MaxSteps=2 轮主循环 + 至多 %d 轮收尾，实际调用 %d 轮", settlementMaxRounds, n)
	}
}
