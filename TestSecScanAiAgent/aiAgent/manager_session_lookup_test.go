package aiAgent

// ============================================================================
// manager_session_lookup_test.go —— 会话级模型切换的会话定位与回执（2026-09-15 新增）
// ============================================================================
// 背景：历史任务里给**已结束**的会话切换模型此前直接落进"会话不存在"分支静默失败
// （它已从 m.sessions 移入 m.parked 保留上下文），用户点了没反应也看不到原因。
// 本文件固化：定位要覆盖 parked，且成功/失败都要回执（回执内容可直接展示给用户）。
// ============================================================================

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// newLookupTestManager 造一个只含内存表的管理器（不启动信号量/协程）
func newLookupTestManager() *ManagerStruct {
	return &ManagerStruct{
		sessions: make(map[string]*Session),
		parked:   make(map[string]*Session),
	}
}

func lookupTestSession(id string) *Session {
	return &Session{
		Task:       conf.AiPentestTask{SessionId: id, VulnHash: "v-" + id},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return liveTestConfig("https://api.cpu.moe", "deepseek-flash") },
	}
}

// TestSessionByIDCoversRunningAndParked 定位覆盖"运行中"与"已结束保留上下文"两类会话
func TestSessionByIDCoversRunningAndParked(t *testing.T) {
	m := newLookupTestManager()
	m.sessions["aitask-run"] = lookupTestSession("aitask-run")
	m.parked["aitask-done"] = lookupTestSession("aitask-done")

	if _, ok := m.sessionByID("aitask-run"); !ok {
		t.Fatal("运行中的会话应能定位")
	}
	if _, ok := m.sessionByID("aitask-done"); !ok {
		t.Fatal("已结束但保留上下文的会话应能定位（历史任务里切模型的主场景）")
	}
	if _, ok := m.sessionByID("aitask-unknown"); ok {
		t.Fatal("不存在的会话不应定位成功")
	}
	if _, ok := m.sessionByID(""); ok {
		t.Fatal("空 SessionId 不应定位成功")
	}
}

// TestSetSessionModelOnParkedSession 对 parked 会话切模型应真的生效（不再静默失败）
func TestSetSessionModelOnParkedSession(t *testing.T) {
	m := newLookupTestManager()
	s := lookupTestSession("aitask-parked")
	m.parked["aitask-parked"] = s

	m.SetSessionModel("aitask-parked", "备用服务商", "backup-model")

	if got := s.EffectiveProvider(); got.Model != "backup-model" {
		t.Fatalf("parked 会话切模型应生效，实际 model=%s", got.Model)
	}
}

// TestSetSessionModelFailureKeepsProvider 切换失败时不得改动当前生效配置
// （失败必须"什么也没发生"+ 明确原因，而不是悄悄换到半个配置）
func TestSetSessionModelFailureKeepsProvider(t *testing.T) {
	m := newLookupTestManager()
	s := lookupTestSession("aitask-failswitch")
	m.sessions["aitask-failswitch"] = s

	m.SetSessionModel("aitask-failswitch", "并不存在的组", "x")

	got := s.EffectiveProvider()
	if got.BaseUrl != "https://api.cpu.moe" || got.Model != "deepseek-flash" {
		t.Fatalf("失败后应保持原服务商，实际 base=%s model=%s", got.BaseUrl, got.Model)
	}
	if s.modelOverride != nil {
		t.Fatal("失败不得写入 modelOverride")
	}
}

// TestSetSessionModelMissingSessionIsSafe 会话不存在时不得 panic（回执走 SendTcpDataJson 的空值守卫）
func TestSetSessionModelMissingSessionIsSafe(t *testing.T) {
	m := newLookupTestManager()
	m.SetSessionModel("aitask-not-exist", "", "") // 只要求不 panic
}
