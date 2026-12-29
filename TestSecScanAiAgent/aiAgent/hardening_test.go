package aiAgent

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// 加固开关：环境变量 > 下发配置 > 默认值
func TestHardSwitchPrecedence(t *testing.T) {
	t.Setenv("TSS_AI_PIN_DIAL", "")
	t.Setenv("TSS_AI_RISK_SCORE", "")
	t.Setenv("TSS_AI_LLM_FAILOVER", "")
	Manager.OnConfigUpdatedForTest(conf.AiHardeningConfig{PinDial: "0", RiskScore: "1", EgressMode: "balanced"})
	t.Cleanup(func() { Manager.OnConfigUpdatedForTest(conf.AiHardeningConfig{}) }) // 不污染其它测试
	if hardSwitch(envPinDial, "pinDial", true) {
		t.Error("配置 pinDial=0 应关闭")
	}
	if !hardSwitch(envRiskScore, "riskScore", true) {
		t.Error("配置 riskScore=1 应开启")
	}
	if hardSwitch(envLLMFailover, "llmFailover", false) {
		t.Error("未配置时应取默认关")
	}
	if hardString(envEgressMode, "egressMode") != "balanced" {
		t.Error("字符串开关应取配置")
	}
	// 环境变量优先于配置
	t.Setenv("TSS_AI_PIN_DIAL", "1")
	if !hardSwitch(envPinDial, "pinDial", true) {
		t.Error("环境变量应覆盖配置")
	}
	t.Setenv("TSS_AI_EGRESS_MODE", "quiet")
	if hardString(envEgressMode, "egressMode") != "quiet" {
		t.Error("环境变量应覆盖字符串配置")
	}
}
