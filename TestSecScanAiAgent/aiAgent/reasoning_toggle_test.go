package aiAgent

// ============================================================================
// reasoning_toggle_test.go —— 会话「显示思考过程」开关（2026-09-16）
// ============================================================================
// 需求：GUI 发送按钮左侧的推理开关，"点击之后支持开启和关闭推理模型，默认为开启状态"。
//
// 语义边界（本文件固化）：
//   1. **默认开启**（atomic.Bool 零值是 false，必须在 newSession 显式置位）；
//   2. 只控制"思考增量要不要推到界面"，**不影响正式回答**（两条回调门控条件不同）；
//   3. 重复设置同一状态不发事件（避免反复点击刷事件流）；
//   4. Manager 侧覆盖 active ∪ parked（续聊会话切换也要生效）。
// ============================================================================

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestNewSessionReasoningDefaultsOn **行为级**验证新会话默认开启。
//
// 为什么这条重要：atomic.Bool 零值是 false，若忘了在 newSession 里 Store(true)，
// "默认开启"会静默变成"默认关闭"——界面上按钮显示开启而实际不推思考，用户无从察觉。
// 直接用 newSession 构造真实会话（它不依赖网络/配置，只组装结构体）。
func TestNewSessionReasoningDefaultsOn(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "sess-test"}, conf.AiConfig{}, nil, "")
	if s == nil {
		t.Fatal("newSession 返回 nil")
	}
	if !s.ReasoningEnabled() {
		t.Fatal("新会话的思考显示必须**默认开启**（用户要求）—— 检查 newSession 是否显式置位")
	}
	// 对照：流推送开关的默认恰好相反（由 GUI 选中会话时才打开）
	if s.StreamEnabled() {
		t.Error("streamEnabled 应默认为关（GUI 选中会话时才开），与 reasoningEnabled 的默认相反")
	}
}

// TestSetReasoningEnabledToggles 开关可来回切换
func TestSetReasoningEnabledToggles(t *testing.T) {
	s := &Session{}
	s.reasoningEnabled.Store(true)
	s.SetReasoningEnabled(false)
	if s.ReasoningEnabled() {
		t.Error("应已关闭")
	}
	s.SetReasoningEnabled(true)
	if !s.ReasoningEnabled() {
		t.Error("应已开启")
	}
}

// TestSetReasoningEnabledNoEventOnSameValue 重复设置同一状态不发事件（防点击刷屏）。
//
// 实现用 Swap 比较旧值：只有"值真的变了"才发 info。未注入发送通道时不应 panic。
func TestSetReasoningEnabledNoEventOnSameValue(t *testing.T) {
	src := string(readSource(t, "Session.go"))
	idx := strings.Index(src, "func (s *Session) SetReasoningEnabled(")
	if idx < 0 {
		t.Fatal("Session 缺少 SetReasoningEnabled")
	}
	body := src[idx:]
	if end := strings.Index(body, "\n// "); end > 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "Swap(enabled) == enabled") {
		t.Error("SetReasoningEnabled 应比较旧值，相同则提前返回（否则反复点击会刷事件流）")
	}
	// 行为级：同值设置不 panic 且状态不变
	s := &Session{}
	s.reasoningEnabled.Store(true)
	s.SetReasoningEnabled(true)
	if !s.ReasoningEnabled() {
		t.Error("值应保持开启")
	}
}

// TestStreamReasoningCBDoubleGated 思考回调受**双重门控**：streamEnabled && reasoningEnabled。
//
// 关掉思考显示时思考增量必须被丢弃（这是本开关的全部作用）；
// 而正文回调只受 streamEnabled 控制——两者不能混，否则关思考会把正文打字机一起停掉。
func TestStreamReasoningCBDoubleGated(t *testing.T) {
	src := string(readSource(t, "Session.go"))
	if !strings.Contains(src, "delta == \"\" || !s.streamEnabled.Load() || !s.reasoningEnabled.Load()") {
		t.Error("streamReasoningCB 未做双重门控 —— 关掉思考显示后仍会推送（开关失效）")
	}
	// 正文回调不得受 reasoningEnabled 影响
	idx := strings.Index(src, "func (s *Session) streamDeltaCB()")
	if idx < 0 {
		t.Fatal("缺少 streamDeltaCB")
	}
	body := src[idx:]
	if end := strings.Index(body, "\n// "); end > 0 {
		body = body[:end]
	}
	if strings.Contains(body, "reasoningEnabled") {
		t.Error("streamDeltaCB 不应受 reasoningEnabled 影响 —— 关思考会连正文打字机一起停")
	}
}

// TestManagerSetSessionReasoningCoversParked Manager 覆盖 active ∪ parked。
//
// 复用 sessionByID：否则「启用继续对话」后在历史任务里切换该开关会被当成
// "会话不存在"静默忽略（与 aiSandboxMode 的既有修复同口径）。
func TestManagerSetSessionReasoningCoversParked(t *testing.T) {
	src := string(readSource(t, "Manager.go"))
	idx := strings.Index(src, "func (m *ManagerStruct) SetSessionReasoning(")
	if idx < 0 {
		t.Fatal("Manager 缺少 SetSessionReasoning")
	}
	body := src[idx:]
	if end := strings.Index(body, "\n// "); end > 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "m.sessionByID(sessionId)") {
		t.Error("SetSessionReasoning 应复用 sessionByID（覆盖 active ∪ parked）")
	}
	if !strings.Contains(body, "s.SetReasoningEnabled(enabled)") {
		t.Error("SetSessionReasoning 未调到 Session.SetReasoningEnabled")
	}
}
