package confType

import "testing"

// TestAiLogLevelIsQuiet 日志级别解析：空/verbose=详细，quiet/key 等=精简
func TestAiLogLevelIsQuiet(t *testing.T) {
	cases := map[string]bool{
		"":        false, // 空=详细（默认）
		"verbose": false,
		"VERBOSE": false,
		"quiet":   true,
		"key":     true,
		"off":     true,
		"unknown": false,
	}
	for in, want := range cases {
		if got := aiLogLevelIsQuiet(in); got != want {
			t.Errorf("aiLogLevelIsQuiet(%q)=%v, want %v", in, got, want)
		}
	}
}

// TestApplyLogConfigDefaultVerbose 默认配置（无线程/无环境变量）应为详细日志
func TestApplyLogConfigDefaultVerbose(t *testing.T) {
	GConf.AiConfig.Log.Level = ""
	ApplyLogConfig()
	if !AiLogEnabled() {
		t.Fatal("默认（Log.Level 为空）应为详细日志")
	}
	GConf.AiConfig.Log.Level = "quiet"
	ApplyLogConfig()
	if AiLogEnabled() {
		t.Fatal("Log.Level=quiet 应为精简日志")
	}
	GConf.AiConfig.Log.Level = ""
}
