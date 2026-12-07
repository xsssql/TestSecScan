package confType

// debug_push_test.go —— 扫描节点：debug 级日志实时推 GUI 的护栏（2026-10-09）
//
// 需求：GUI「运行配置 > 开发者模式」打开时，节点的 debug 级日志要实时进 GUI「日志 > 日志信息」。
//
// 两条容易改坏、且**不会编译报错**的约束：
//  ① 默认（未开开发者模式）**不得**推送 —— 否则节点会把调试日志常年灌进 GUI（用户会以为界面坏了）；
//  ② debug 必须走 **MsgDebug** 通道，而 Info/Error 仍走原来的 Msg2/Important ——
//     把 debug 混进 Msg2 会让 GUI 把它写进底部状态栏，把重要提示冲掉。
//
// 运行：cd TestSecScanClient && go test ./confType/ -run "DebugPush|SetDebugToGui"

import (
	"net"
	"testing"
)

type pushedFrame struct {
	c1, c2, c3, c4, cA string
	data               any
}

// capturePush 把 Call.SendTcpDataJson 换成"只记录不发送"，返回记录切片与还原函数。
func capturePush(t *testing.T) (*[]pushedFrame, func()) {
	t.Helper()
	var got []pushedFrame
	orig := Call.SendTcpDataJson
	Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cA string, data any) error {
		got = append(got, pushedFrame{c1, c2, c3, c4, cA, data})
		return nil
	}
	return &got, func() {
		Call.SendTcpDataJson = orig
		SetDebugToGui(false)
	}
}

func TestDebugPushGatedByDeveloperMode(t *testing.T) {
	got, restore := capturePush(t)
	defer restore()

	// ① 默认关闭：Debug 一条都不推
	SetDebugToGui(false)
	gLog.pushGUI(logEntry{level: LevelDebug, msg: "[Node-x] probe", target: "gui"})
	if len(*got) != 0 {
		t.Fatalf("未开开发者模式时不得推送 debug 日志，实际推了 %d 条", len(*got))
	}

	// ② 打开：走 MsgDebug，且目标沿用 entry.target（guid 广播）
	SetDebugToGui(true)
	gLog.pushGUI(logEntry{level: LevelDebug, msg: "[Node-x] probe", target: "gui"})
	if len(*got) != 1 {
		t.Fatalf("开发者模式下应推 1 条，实际 %d 条", len(*got))
	}
	f := (*got)[0]
	if f.c1 != "relayData" || f.c2 != "MsgDebug" || f.cA != "MsgDebug" {
		t.Errorf("debug 应走 relayData/MsgDebug 通道，实际 c1=%q c2=%q cA=%q", f.c1, f.c2, f.cA)
	}
	if f.c3 != "gui" {
		t.Errorf("debug 推送目标应为 gui，实际 %q", f.c3)
	}
}

// TestInfoAndErrorChannelsUnchanged debug 开关不得影响既有两级通道。
func TestInfoAndErrorChannelsUnchanged(t *testing.T) {
	got, restore := capturePush(t)
	defer restore()
	SetDebugToGui(true) // 开着也不应改变 Info/Error 的走法

	gLog.pushGUI(logEntry{level: LevelInfo, msg: "info", target: "gui"})
	gLog.pushGUI(logEntry{level: LevelError, msg: "err", target: "gui"})

	if len(*got) != 2 {
		t.Fatalf("Info/Error 各应推 1 条，实际 %d 条", len(*got))
	}
	if (*got)[0].c2 != "Msg2" || (*got)[0].cA != "Msg1" {
		t.Errorf("Info 应仍走 Msg2/Msg1，实际 c2=%q cA=%q", (*got)[0].c2, (*got)[0].cA)
	}
	if (*got)[1].c2 != "Important" {
		t.Errorf("Error 应仍走 Important，实际 c2=%q", (*got)[1].c2)
	}
}
