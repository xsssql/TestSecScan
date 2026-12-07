package aiAgent

// ============================================================================
// provider_live_test.go —— 服务商配置"立即生效"（2026-09-15 新增）
// ============================================================================
// 背景（用户实测）：在 GUI「AI 设置」把服务商改到 api.cpu.moe 后，AiAgent 日志显示
// 「AI 配置已更新 / 配置已热更新」都成功，但紧接着的请求仍是 `base=https://tokenrhythm.studio/v1`
// —— 运行中的会话把创建时的配置整体快照进了 Session.Config，服务商与"可选服务商组"
// 都从该快照解析，于是：①改了服务商不生效，只能重跑任务；②历史任务里手动切换模型也无效
// （GUI 下拉与控制器校验用最新配置，AiAgent 用旧快照 → 解析失败且静默）。
//
// 本文件固化三条语义，防止回归：
//   1. 默认 Provider **跟随实时配置**（下一次 LLM 请求即生效）；
//   2. 会话级 modelOverride 仍**优先**于实时默认值（用户显式选择不被配置刷新冲掉）；
//   3. 会话级切换的**解析源是实时配置**（新增/改名的组能立即切换），失败给出可展示的原因。
// ============================================================================

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// liveTestConfig 构造一份"实时配置"（用户在 GUI 改过之后的）
func liveTestConfig(baseURL, model string) conf.AiConfig {
	return conf.AiConfig{
		Provider: conf.AiProviderConfig{BaseUrl: baseURL, Model: model, ApiKey: "k-live"},
		ProviderGroups: []conf.AiProviderGroup{
			{Name: "默认服务商", IsDefault: true, BaseUrl: baseURL, ApiKey: "k-live",
				Models: []conf.AiModelConfig{{Name: model, IsDefault: true}}},
			{Name: "备用服务商", BaseUrl: "https://backup.example/v1", ApiKey: "k-backup",
				Models: []conf.AiModelConfig{{Name: "backup-model", IsDefault: true}}},
		},
	}
}

// snapshotTestConfig 构造"会话创建时"的旧配置
func snapshotTestConfig() conf.AiConfig {
	return conf.AiConfig{
		Provider: conf.AiProviderConfig{BaseUrl: "https://old.example/v1", Model: "old-model", ApiKey: "k-old"},
		ProviderGroups: []conf.AiProviderGroup{
			{Name: "默认服务商", IsDefault: true, BaseUrl: "https://old.example/v1", ApiKey: "k-old",
				Models: []conf.AiModelConfig{{Name: "old-model", IsDefault: true}}},
		},
	}
}

// TestEffectiveProviderFollowsLiveConfig 默认 Provider 跟随实时配置：
// 这正是用户报告的场景——会话已创建（快照是 old），配置热更新到 new 后，下一次请求必须用 new。
func TestEffectiveProviderFollowsLiveConfig(t *testing.T) {
	live := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-1", VulnHash: "h1"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return live },
	}

	got := s.EffectiveProvider()
	if got.BaseUrl != "https://api.cpu.moe" || got.Model != "deepseek-flash" {
		t.Fatalf("默认 Provider 应跟随实时配置，实际 base=%s model=%s", got.BaseUrl, got.Model)
	}
	if got.ApiKey != "k-live" {
		t.Fatalf("API Key 也应随实时配置更新（换 Key/换服务商场景），实际 %s", got.ApiKey)
	}
}

// TestModelOverrideWinsOverLiveConfig 会话级覆盖优先于实时默认值：
// 用户显式选了"备用服务商"，随后别人改了全局默认服务商，本会话仍应用用户的选择。
func TestModelOverrideWinsOverLiveConfig(t *testing.T) {
	live := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-2", VulnHash: "h2"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return live },
	}
	if !s.SetModelOverride("备用服务商", "backup-model") {
		t.Fatal("会话级切换应成功（组在实时配置里）")
	}
	got := s.EffectiveProvider()
	if got.BaseUrl != "https://backup.example/v1" || got.Model != "backup-model" {
		t.Fatalf("会话级覆盖应优先，实际 base=%s model=%s", got.BaseUrl, got.Model)
	}
}

// TestEffectiveProviderFallsBackToSnapshot 实时配置缺失/不完整时回落创建时快照，
// 不能出现"配置读不到 → baseUrl 为空 → 直接报配置不完整"的退化。
func TestEffectiveProviderFallsBackToSnapshot(t *testing.T) {
	cases := []struct {
		name string
		live func() conf.AiConfig
	}{
		{"未注入 liveConfig（单测直接构造 Session）", nil},
		{"实时配置的 Provider 为空", func() conf.AiConfig {
			return conf.AiConfig{} // 例如 yaml 被清空
		}},
		{"实时配置只有 baseUrl 没有模型", func() conf.AiConfig {
			return conf.AiConfig{Provider: conf.AiProviderConfig{BaseUrl: "https://x/v1"}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &Session{
				Task:       conf.AiPentestTask{SessionId: "aitask-3", VulnHash: "h3"},
				Config:     snapshotTestConfig(),
				LLM:        newLLMClient(),
				liveConfig: c.live,
			}
			got := s.EffectiveProvider()
			if got.BaseUrl != "https://old.example/v1" || got.Model != "old-model" {
				t.Fatalf("应回落快照，实际 base=%s model=%s", got.BaseUrl, got.Model)
			}
		})
	}
}

// TestSetModelOverrideResolvesAgainstLiveConfig 会话级切换按**实时配置**解析：
// 用户在 AI 设置里新增的服务商组（快照里没有）必须能立即切换 —— 这是修复前失败的主场景。
func TestSetModelOverrideResolvesAgainstLiveConfig(t *testing.T) {
	live := liveTestConfig("https://api.cpu.moe", "deepseek-flash") // 含"备用服务商"，快照里没有
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-4", VulnHash: "h4"},
		Config:     snapshotTestConfig(), // 快照里只有"默认服务商"
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return live },
	}

	groupName, reason := s.applyModelOverride("备用服务商", "backup-model")
	if groupName != "备用服务商" || reason != "" {
		t.Fatalf("新增组应能在实时配置里解析成功，实际 group=%q reason=%q", groupName, reason)
	}
	if got := s.EffectiveProvider(); got.Model != "backup-model" {
		t.Fatalf("切换后应生效，实际 model=%s", got.Model)
	}
}

// TestSetModelOverrideFailureReason 解析失败必须给出**可展示给用户**的原因
// （GUI 会把这段文案提示出来并回滚下拉显示，不能再静默）。
func TestSetModelOverrideFailureReason(t *testing.T) {
	live := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-5", VulnHash: "h5"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return live },
	}

	// ① 组不存在
	if gn, reason := s.applyModelOverride("不存在的组", "x"); gn != "" || reason == "" {
		t.Fatalf("组不存在应失败并给出原因，实际 group=%q reason=%q", gn, reason)
	}
	// ② 组存在但模型不存在
	if gn, reason := s.applyModelOverride("备用服务商", "不存在的模型"); gn != "" || reason == "" {
		t.Fatalf("模型不存在应失败并给出原因，实际 group=%q reason=%q", gn, reason)
	}
	// ③ 失败不得改动当前生效 Provider
	if got := s.EffectiveProvider(); got.BaseUrl != "https://api.cpu.moe" {
		t.Fatalf("切换失败不应影响当前配置，实际 base=%s", got.BaseUrl)
	}
}

// TestModelSwitchKeepsMessagesAfterLiveChange 实时配置变化不影响对话历史
// （切供应商/切模型都只改 Provider 解析，不动 Messages —— 与 model_switch_test.go 同一约束）。
func TestModelSwitchKeepsMessagesAfterLiveChange(t *testing.T) {
	live := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-6", VulnHash: "h6"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		Messages:   switchHistory(),
		liveConfig: func() conf.AiConfig { return live },
	}
	before := len(s.Messages)
	if !s.SetModelOverride("备用服务商", "backup-model") {
		t.Fatal("切换应成功")
	}
	if len(s.Messages) != before {
		t.Fatalf("切换不得改动对话历史：%d -> %d", before, len(s.Messages))
	}
}

// TestOverrideFollowsLiveFormatChange 会话级覆盖必须按**实时配置**重解析，
// 使「改协议格式 / BaseURL / Key 后保存」对已切到该组的运行中会话立即生效。
//
// 由来（用户反馈）：在「AI 渗透代理 → 设置」把服务商的**协议格式**改了并保存，
// 运行中的会话不生效 —— 因为会话级覆盖返回的是"切换那一刻克隆的配置副本"，
// 里面冻着旧的 format/baseUrl。现改为按记录的 (组名, 模型名) 在实时配置里重新解析。
func TestOverrideFollowsLiveFormatChange(t *testing.T) {
	cfg := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	live := func() conf.AiConfig { return cfg }
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-7", VulnHash: "h7"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		Messages:   switchHistory(),
		liveConfig: live,
	}
	// 切到"备用服务商"（此时是 OpenAI Chat Completions，Format 为空）
	if !s.SetModelOverride("备用服务商", "backup-model") {
		t.Fatal("切换应成功")
	}
	if got := s.EffectiveProvider(); got.Format != "" || got.BaseUrl != "https://backup.example/v1" {
		t.Fatalf("切换后应为备用服务商(openai)，实际 base=%s format=%q", got.BaseUrl, got.Format)
	}

	// 用户在设置页把该组改成 Anthropic 协议 + 换 BaseURL/Key，保存（= 实时配置更新）
	cfg.ProviderGroups[1].Format = "anthropic"
	cfg.ProviderGroups[1].BaseUrl = "https://backup.example/anthropic"
	cfg.ProviderGroups[1].ApiKey = "k-backup-v2"

	got := s.EffectiveProvider()
	if got.Format != "anthropic" {
		t.Errorf("协议格式应跟随实时配置变为 anthropic，实际 %q（运行中会话改了格式不生效）", got.Format)
	}
	if got.BaseUrl != "https://backup.example/anthropic" {
		t.Errorf("BaseURL 应跟随实时配置，实际 %s", got.BaseUrl)
	}
	if got.ApiKey != "k-backup-v2" {
		t.Errorf("API Key 应跟随实时配置，实际 %s", got.ApiKey)
	}
	if len(s.Messages) != len(switchHistory()) {
		t.Error("重解析覆盖不得改动对话历史")
	}
}

// TestOverrideFallsBackWhenGroupDeleted 实时配置里该组被删除时，回落切换时的副本
// （不让用户的显式选择被悄悄丢掉、也不让会话突然换到别的服务商）。
func TestOverrideFallsBackWhenGroupDeleted(t *testing.T) {
	cfg := liveTestConfig("https://api.cpu.moe", "deepseek-flash")
	s := &Session{
		Task:       conf.AiPentestTask{SessionId: "aitask-8", VulnHash: "h8"},
		Config:     snapshotTestConfig(),
		LLM:        newLLMClient(),
		liveConfig: func() conf.AiConfig { return cfg },
	}
	if !s.SetModelOverride("备用服务商", "backup-model") {
		t.Fatal("切换应成功")
	}
	// 用户把"备用服务商"整组删掉
	cfg.ProviderGroups = cfg.ProviderGroups[:1]

	got := s.EffectiveProvider()
	if got.BaseUrl != "https://backup.example/v1" || got.Model != "backup-model" {
		t.Fatalf("组被删除后应沿用切换时副本，实际 base=%s model=%s", got.BaseUrl, got.Model)
	}
}
