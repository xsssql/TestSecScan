package ScanTask

// setLogLevel_test.go —— 节点侧日志级别指令的护栏（2026-10-09）
//
// 需求：控制器按 GUI「开发者模式」开关下发 `SetLogLevel`；节点据此打开/关闭
// "debug 级日志实时推 GUI"。
//
// 关键约束：**只动推送开关，不动 minLevel**。本端 InitLog 的 minLevel 就是 LevelDebug
// （所有级别都落文件），若关闭时把 minLevel 抬到 LevelInfo，会把文件里的 debug 行一起抹掉 ——
// 那是"关掉实时推送"，不是"降低日志级别"，两者不是一回事。
//
// 运行：cd TestSecScanClient && go test ./ScanTask/ -run SetLogLevel

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestSetLogLevelTogglesDebugPushOnly(t *testing.T) {
	origMin := conf.MinLevel()
	defer func() {
		conf.SetDebugToGui(false)
		conf.SetLevel(origMin)
	}()

	// debug → 打开推送
	SetLogLevel(conf.TcpDataType{Data: []byte(`{"CommandA":"SetLogLevel","Data":{"Level":"debug"}}`)})
	if !conf.DebugToGuiEnabled() {
		t.Error("Level=debug 应打开 debug → GUI 推送")
	}

	// info → 关闭推送
	SetLogLevel(conf.TcpDataType{Data: []byte(`{"CommandA":"SetLogLevel","Data":{"Level":"info"}}`)})
	if conf.DebugToGuiEnabled() {
		t.Error("Level=info 应关闭 debug → GUI 推送")
	}

	// ★ 报文里没有 Level / 报文不合法时按"关闭推送"处理（保守），且不得 panic
	SetLogLevel(conf.TcpDataType{Data: []byte(`{}`)})
	if conf.DebugToGuiEnabled() {
		t.Error("缺失 Level 时应关闭推送")
	}

	// ★ minLevel 全程不变（节点始终把全部级别写进文件）
	if got := conf.MinLevel(); got != origMin {
		t.Errorf("SetLogLevel 不得改动 minLevel（改跳闸门才是本意），实际 %v → %v", origMin, got)
	}
}
