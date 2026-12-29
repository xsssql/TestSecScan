package scanFun

// MitmSelfHeal_test.go —— 被动代理实例健康检查与按需自愈（2026-12-14）
//
// 用户报障：
//   · 点「启动」后浏览器偶发 502，反复「停止 → 启动」几次又正常；
//   · 点完启动过夜，第二天面板显示「停止监听」（=正在监听），但浏览器实际不可用。
//
// 本文件钉住节点侧的两个关键约定：
//   1. `mitmEngineAlive` 必须能识别"注册表里还在、端口已经不可达"的失活实例
//      （旧实现只看 isRunning/listener 句柄，机器休眠后仍报"活着"）；
//   2. 实例失活时 `checkAndHealMitmInstance` 必须按任务配置**原地重建**并回到可用状态，
//      且重建后的网关端口沿用原端口（浏览器上配的代理地址不需要改）；
//   3. 重建冷却期内不重复重建（避免"每 30 秒重建一次、每 30 秒失败一次"的日志风暴）。

import (
	"fmt"
	"net"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func cleanupTask(t *testing.T, taskIde string) {
	t.Helper()
	t.Cleanup(func() {
		_ = stopMITMByTaskIdeWithPorts(taskIde, nil)
		delete(lastMitmRepairAt, taskIde)
	})
}

// testPort 取一个**真正能绑定**的回环端口。
//
// 为什么不能直接用一个随机端口：Windows（Hyper-V/WinNAT/HNS）会随机保留端口段，
// 落在保留区里的端口 dial/listen 都失败（WSAEACCES），表现为用例偶发失败
// （本仓库其它用例用的是同一个 freeTCPPort，也会偶发踩到）。
// 这里在 MITM 内部端口池里挑，并用 listenTCPWithRetry 的同一判定确认可绑定。
func testPort(t *testing.T) int {
	t.Helper()
	for i := 0; i < 100; i++ {
		p := freeTCPPort(t)
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			_ = ln.Close()
			return p
		}
	}
	t.Fatal("找不到可绑定的回环端口（系统保留端口过多）")
	return 0
}

func TestMitmHealthHealsMissingInstance(t *testing.T) {
	const taskIde = "task-health-heal-01"
	withMitmTestEnv(t) // 临时证书目录 + 自签根证书（节点启动实例的前置条件）
	cleanupTask(t, taskIde)

	port := testPort(t)
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     fmt.Sprintf("127.0.0.1:%d", port),
		ControllerProxyListenPort: "8899",
	}

	// 先算出"缺失实例"的判定
	if engine := mitmEngineByTaskIde(taskIde); engine != nil {
		t.Fatalf("前置条件不成立：任务 %s 已有实例", taskIde)
	}

	res := checkAndHealMitmInstance(&ScanFunClient{}, cfg)
	if !res.Repaired {
		t.Fatalf("实例缺失时应执行重建，实际结果: %+v", res)
	}
	if !res.Healthy {
		t.Fatalf("重建后实例应可用，实际结果: %+v", res)
	}
	if res.GatewayPort != port {
		t.Fatalf("重建应沿用原网关端口 %d，实际 %d", port, res.GatewayPort)
	}
	engine := mitmEngineByTaskIde(taskIde)
	if engine == nil || !mitmEngineAlive(engine) {
		t.Fatal("重建后注册表里必须有存活实例")
	}

	// 冷却期内不重复重建：Healthy 仍为真、Repaired 必须为 false
	res2 := checkAndHealMitmInstance(&ScanFunClient{}, cfg)
	if !res2.Healthy {
		t.Fatalf("健康实例的核验结果应为 Healthy: %+v", res2)
	}
	if res2.Repaired {
		t.Fatal("健康实例不应触发重建")
	}
}

func TestMitmEngineAliveDetectsDeadGateway(t *testing.T) {
	const taskIde = "task-health-dead-02"
	withMitmTestEnv(t)
	cleanupTask(t, taskIde)

	port := testPort(t)
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     fmt.Sprintf("127.0.0.1:%d", port),
		ControllerProxyListenPort: "8899",
	}
	if res := checkAndHealMitmInstance(&ScanFunClient{}, cfg); !res.Healthy {
		t.Fatalf("准备实例失败: %+v", res)
	}
	// "准备实例"这一步不能吃掉自愈冷却：否则紧接着的失活检测会被冷却挡住
	mitmRepairMu.Lock()
	delete(lastMitmRepairAt, taskIde)
	mitmRepairMu.Unlock()

	engine := mitmEngineByTaskIde(taskIde)
	if engine == nil {
		t.Fatal("找不到实例")
	}
	// 模拟"端口已死"：直接关掉网关 listener，但保留注册表与 isRunning=true
	//（机器休眠/网络重置后的典型状态，旧实现会误判为活着）
	if err := engine.gatewayListener.Close(); err != nil {
		t.Fatalf("关闭网关监听失败: %v", err)
	}
	if mitmEngineAlive(engine) {
		t.Fatal("网关已关闭、端口不可达时 mitmEngineAlive 仍返回 true（跨夜失真的根因）")
	}

	// 健康检查必须发现并修复
	deadline := time.Now().Add(3 * time.Second)
	var res mitmHealthResult
	for time.Now().Before(deadline) {
		res = checkAndHealMitmInstance(&ScanFunClient{}, cfg)
		if res.Healthy {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !res.Healthy {
		t.Fatalf("失活实例未被自愈: %+v", res)
	}
}

func TestMitmRepairCooldown(t *testing.T) {
	const taskIde = "task-health-cooldown-03"
	t.Cleanup(func() { delete(lastMitmRepairAt, taskIde) })

	if !mitmRepairAllowed(taskIde) {
		t.Fatal("从未重建过的任务应允许重建")
	}
	markMitmRepair(taskIde)
	if mitmRepairAllowed(taskIde) {
		t.Fatal("冷却期内不允许重复重建（防止日志风暴）")
	}
	mitmRepairMu.Lock()
	lastMitmRepairAt[taskIde] = time.Now().Add(-mitmHealthRepairCooldown - time.Second)
	mitmRepairMu.Unlock()
	if !mitmRepairAllowed(taskIde) {
		t.Fatal("冷却结束后应允许重建")
	}
}
