package confType

// debug_push_test.go —— AiAgent：debug 级日志实时推 GUI 的护栏（2026-10-09）
//
// 需求：GUI「运行配置 > 开发者模式」打开时，AiAgent 的 debug 级日志实时进 GUI「日志 > 日志信息」。
//
// 与扫描节点不同的一点：AiAgent 在 v2 通道白名单里**只能发 `aiagent` 通道**，没有直接给 GUI
// 推帧的能力 —— 因此这里推的是"交给控制器转发"的帧（控制器 dispatch.AiDebugLogPush 再转 ToGuiVueData）。
// 通道名写错不会编译报错，只会表现为"AiAgent 的日志在界面上永远不出现"。
//
// 运行：cd TestSecScanAiAgent && go test ./confType/ -run "SetLogLevel|DebugPush"

import (
	"net"
	"testing"
)

func TestSetLogLevelTogglesDebugPushAndVerbose(t *testing.T) {
	origSend := Call.SendTcpDataJson
	origVerbose := aiVerboseEnabled()
	defer func() {
		Call.SendTcpDataJson = origSend
		SetDebugToGui(false)
		SetVerbose(origVerbose)
	}()

	var frames []string
	Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cA string, data any) error {
		frames = append(frames, c1+"|"+c2+"|"+c3+"|"+cA)
		return nil
	}

	// ── debug：打开推送 + 详细模式 ──
	SetLogLevel("debug")
	if !DebugToGuiEnabled() {
		t.Fatal("Level=debug 应打开 debug → GUI 推送")
	}
	if !aiVerboseEnabled() {
		t.Error("Level=debug 应同时打开详细模式")
	}
	frames = nil
	LogDebug(LogOption{}, "probe")
	want := AiChannel + "|" + AiCmdDebugLog + "|gui|" + AiCmdDebugLog
	if len(frames) != 1 || frames[0] != want {
		t.Fatalf("debug 日志应推一帧 %q，实际 %v", want, frames)
	}

	// ── 大小写/空格容错 ──
	SetLogLevel(" DEBUG ")
	if !DebugToGuiEnabled() {
		t.Error("Level 应做大小写/空格容错")
	}

	// ── info：关掉推送（详细度不还原：那是 AiConfig.Log.Level 的职责）──
	SetLogLevel("info")
	if DebugToGuiEnabled() {
		t.Fatal("Level=info 应关闭 debug → GUI 推送")
	}
	frames = nil
	LogDebug(LogOption{}, "probe")
	if len(frames) != 0 {
		t.Fatalf("关闭后不得推送 debug 日志，实际 %v", frames)
	}

	// ── Info 级不受开关影响（它本来就有自己的下行路径）──
	SetLogLevel("debug")
	frames = nil
	LogInfo(LogOption{}, "info-probe")
	if len(frames) != 0 {
		t.Fatalf("Info 级不应走 debug 推送通道，实际 %v", frames)
	}
}
