package scanFun

// MitmStopIdempotent_test.go —— 被动代理「停止」的幂等 / 端口兜底 / 断线释放（2026-11-26）
//
// 用户报障（原话要点）：点「停止」偶发失败，提示
// 「停止MITM代理失败: 未找到任务[xxx]的被动代理实例（可能已停止）」；
// 之后再点停止、点启动都不行，只能重启 GUI。用户给的期望：
//   · 节点/GUI 的监听界面已下线时，对应监听应当被释放；
//   · 停止失败要有"是否存活"的检测，不该失败；
//   · 万一真停不掉，也必须能启动新端口。
//
// 根因（本文件逐条钉死）：
//   A. StopMITMByTaskIde 在"注册表里没有该任务"时 return error —— 但底层 stopMitmEngine
//      本来就是幂等的。于是"已经停了"被报成失败；
//   B. MitmStop 收到该 error 后立刻 return，跳过清 PassiveTraffic / TaskRun —— 留下僵尸表项；
//   C. GUI 停止失败分支不改 isListening ⇒ 按钮永远停在"停止监听"，点什么都发不出去；
//   D. 实例归属漂移/停止打错任务时，端口永远没人回收（没有按端口的兜底）。
//
// 跑法：cd TestSecScanClient && go test ./scanFun/ -run "TestMitmStop" -v

import (
	"fmt"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ---------- 1. 没有实例 = 已停止（幂等，不报错） ----------

func TestMitmStopWithoutInstanceIsSuccess(t *testing.T) {
	withMitmTestEnv(t)

	if err := StopMITMByTaskIde("t-nonexist"); err != nil {
		t.Fatalf("任务没有实例时必须按「已停止」返回 nil（旧实现返回 scan.MitmStop-07，导致 GUI 卡死）: %v", err)
	}
}

// ---------- 2. 重复停止同一任务不报错 ----------

func TestMitmStopTwiceIsIdempotent(t *testing.T) {
	withMitmTestEnv(t)

	port := freeTCPPort(t)
	if err := startEngine(t, "t-stopaaa", port); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	if !portListening(port) {
		t.Fatal("启动后端口应当可连")
	}

	if err := StopMITMByTaskIde("t-stopaaa"); err != nil {
		t.Fatalf("第一次停止失败: %v", err)
	}
	if portListening(port) {
		t.Fatalf("停止后网关端口 %d 仍可连（端口没释放）", port)
	}
	// 第二次：实例已不在表里 ⇒ 必须仍然返回 nil
	if err := StopMITMByTaskIde("t-stopaaa"); err != nil {
		t.Fatalf("重复停止必须幂等（用户会连点两次）: %v", err)
	}
}

// ---------- 3. 按任务查不到，但端口被占 ⇒ 端口兜底释放 ----------

func TestMitmStopFallsBackToPortRelease(t *testing.T) {
	withMitmTestEnv(t)

	port := freeTCPPort(t)
	// 实例挂在 t-ownerxx 任务上
	if err := startEngine(t, "t-ownerxx", port); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	if !portListening(port) {
		t.Fatal("启动后端口应当可连")
	}

	// 用户要停的是另一个任务号（停止指令打错任务 / 归属漂移），但带着同一个端口
	if err := stopMITMByTaskIdeWithPorts("t-othexxx", []int{port}); err != nil {
		t.Fatalf("端口兜底释放失败: %v", err)
	}
	if portListening(port) {
		t.Fatalf("端口兜底后端口 %d 仍可连：说明实例没被释放，用户依然起不了新端口", port)
	}
	if eng := mitmEngineByTaskIde("t-ownerxx"); eng != nil {
		t.Fatal("端口兜底释放后原任务实例仍留在注册表里")
	}
}

// ---------- 4. 端口兜底只在"按任务查不到"时启用，不能误伤别人 ----------

func TestMitmStopPortFallbackDoesNotTouchOtherTasks(t *testing.T) {
	withMitmTestEnv(t)

	portA := freeTCPPort(t)
	portB := freeTCPPort(t)
	if err := startEngine(t, "t-keepaaa", portA); err != nil {
		t.Fatalf("启动 A 失败: %v", err)
	}
	if err := startEngine(t, "t-keepbbb", portB); err != nil {
		t.Fatalf("启动 B 失败: %v", err)
	}

	// 正常路径（按任务能查到）：只停 A，绝不能因为端口列表里带了 B 的端口而把 B 也停掉
	if err := stopMITMByTaskIdeWithPorts("t-keepaaa", []int{portA, portB}); err != nil {
		t.Fatalf("停止 A 失败: %v", err)
	}
	if portListening(portA) {
		t.Fatal("A 的端口没释放")
	}
	if !portListening(portB) {
		t.Fatal("按任务命中时不得再走端口兜底：B 被误停了")
	}
	if eng := mitmEngineByTaskIde("t-keepbbb"); eng == nil {
		t.Fatal("B 的实例被误删")
	}
}

// ---------- 5. 存活自检：isRunning 布尔之外的真实判据 ----------

func TestMitmEngineAlive(t *testing.T) {
	withMitmTestEnv(t)

	port := freeTCPPort(t)
	if err := startEngine(t, "t-alivexx", port); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	eng := mitmEngineByTaskIde("t-alivexx")
	if eng == nil {
		t.Fatal("实例没进注册表")
	}
	if !mitmEngineAlive(eng) {
		t.Fatal("刚启动的实例应当判定为存活")
	}
	if mitmAliveEngines() != 1 {
		t.Fatalf("存活实例数应为 1，实际 %d", mitmAliveEngines())
	}

	if err := StopMITMByTaskIde("t-alivexx"); err != nil {
		t.Fatalf("停止失败: %v", err)
	}
	// 停止后网关 listener 已被置 nil ⇒ 无论如何都不能再判为存活
	if mitmEngineAlive(eng) {
		t.Fatal("已停止的实例不得再判定为存活（旧实现只看 isRunning，会把死实例当活的）")
	}
	if mitmAliveEngines() != 0 {
		t.Fatalf("停止后存活实例数应为 0，实际 %d", mitmAliveEngines())
	}
}

// ---------- 6. 停止指令里没带端口时只做幂等，不做端口兜底 ----------

func TestMitmStopFallbackPortsParsing(t *testing.T) {
	cases := []struct {
		name string
		cfg  conf.NewWebScanTaskConfig
		want []int
	}{
		{"空配置", conf.NewWebScanTaskConfig{}, nil},
		{"纯端口", conf.NewWebScanTaskConfig{ScanNodeMitmProxyPort: "8890"}, []int{8890}},
		{"带 host", conf.NewWebScanTaskConfig{ScanNodeMitmProxyPort: "0.0.0.0:8891"}, []int{8891}},
		{"旧字段", conf.NewWebScanTaskConfig{ScanNodeTcpProxyPortMapping: "8892"}, []int{8892}},
		{"两字段同端口去重", conf.NewWebScanTaskConfig{ScanNodeMitmProxyPort: "8893", ScanNodeTcpProxyPortMapping: "127.0.0.1:8893"}, []int{8893}},
		{"非法值忽略", conf.NewWebScanTaskConfig{ScanNodeMitmProxyPort: "not-a-port"}, nil},
	}
	for _, c := range cases {
		got := mitmStopFallbackPorts(c.cfg)
		if len(got) != len(c.want) {
			t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, got)
			}
		}
	}
}

// ---------- 7. 断线释放：与控制器断开时清掉全部实例 ----------

func TestReleaseMitmOnControllerDisconnect(t *testing.T) {
	withMitmTestEnv(t)

	portA := freeTCPPort(t)
	portB := freeTCPPort(t)
	if err := startEngine(t, "t-disaaaa", portA); err != nil {
		t.Fatalf("启动 A 失败: %v", err)
	}
	if err := startEngine(t, "t-disbbbb", portB); err != nil {
		t.Fatalf("启动 B 失败: %v", err)
	}

	releaseMitmOnControllerDisconnect()

	if portListening(portA) || portListening(portB) {
		t.Fatal("与控制器断开后必须释放本节点全部被动代理端口")
	}
	if n := mitmEngineCount(); n != 0 {
		t.Fatalf("断线释放后不应残留实例，实际 %d", n)
	}
	// 幂等：再调一次不能 panic / 报错
	releaseMitmOnControllerDisconnect()
}

// ---------- 8. 用户场景复刻：停止偶发失败后仍能启动新端口 ----------

func TestMitmStopFailureDoesNotBlockNewPort(t *testing.T) {
	withMitmTestEnv(t)

	port := freeTCPPort(t)
	if err := startEngine(t, "t-stuckaa", port); err != nil {
		t.Fatalf("启动失败: %v", err)
	}

	// 模拟"停止打到了错误的任务号"：按任务查不到 → 用端口兜底释放（等价于 GUI 只带了端口）
	if err := stopMITMByTaskIdeWithPorts("t-wrongid", []int{port}); err != nil {
		t.Fatalf("兜底释放失败: %v", err)
	}
	// 用户按 GUI 复位后的正常操作：同一端口重新启动
	if err := startEngine(t, "t-stuckaa", port); err != nil {
		t.Fatalf("停止后必须能在原端口重新启动（用户的直接诉求）: %v", err)
	}
	if !portListening(port) {
		t.Fatal("重新启动后端口应当可连")
	}
	fmt.Printf("ok: 端口 %d 在兜底释放后可重新启动\n", port)
}
