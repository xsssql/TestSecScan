package scanFun

// MitmInstanceRegistry_test.go —— 被动代理（MITM）实例生命周期的回归测试（2026-10-20）
//
// 事故背景（用户报障）：GUI「新建Web任务 > 任务设置 > 被动流量端口监听设置」点「启动」，
// 浏览器代理指到扫描节点端口后，「扫描URL」列表**恒空**；点多少次「启动」、换成别的端口都一样。
//
// 真机复现出来的链条（本文件第 1、2、3 个用例分别钉住其中一环）：
//  1. 上一个任务的实例内部 go-mitmproxy 监听在"网关端口+1"上；用户把节点端口改成 8890+1=8891 时，
//     新实例的网关绑定失败（Windows: WSAEADDRINUSE）—— 而浏览器代理正好指向 8891；
//  2. 那个失败的启动把内部代理留在现场（未登记、关不掉），浏览器连上它也能上网、也在抓包，
//     但抓到的包归属旧任务/取不到配置（旧实现还直接空指针 panic）⇒ GUI 按 TaskIde 整条丢弃；
//  3. 注册表按"控制器端口"键控，多任务共用 8899 时后启动的实例覆盖前者，前者成野实例，
//     端口永远不释放 ⇒ 故障"换端口也一样、重启 N 次也一样"。
//
// 断言口径：注册表键=TaskIde；同任务重复启动=重启；失败启动不留任何监听；配置只认本实例。

import (
	"fmt"
	"net"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/mitmca"
)

// ---------- 辅助 ----------

// withMitmTestEnv 证书环境 + 测试结束后的实例/注册表清场
func withMitmTestEnv(t *testing.T) {
	t.Helper()
	withTempCertDir(t)

	bundle, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyRootCert(bundle); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = StopMITMByTaskIde("all")
		mitmEnginesLock.Lock()
		mitmEngines = make(map[string]*MITMProxyEngine)
		mitmEnginesLock.Unlock()
	})
}

// freeTCPPort 要一个当前空闲的回环端口（监听完立刻释放，交给被测代码去绑）
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func portListening(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// startEngine 按给定任务/端口起一个真实实例
func startEngine(t *testing.T, taskIde string, gatewayPort int) error {
	t.Helper()
	cfg := conf.NewWebScanTaskConfig{
		TaskIde:                   taskIde,
		ScanNodeMitmProxyPort:     fmt.Sprintf("127.0.0.1:%d", gatewayPort),
		ControllerProxyListenPort: "8899",
	}
	return (&ScanFunClient{}).InitMITMProxy(cfg)
}

// ---------- 1. 换端口不再撞上"上一个实例的内部端口" ----------

func TestMitmStartBOnPreviousInternalPortStillWorks(t *testing.T) {
	withMitmTestEnv(t)

	portA := freeTCPPort(t)
	if err := startEngine(t, "t-regaaaa", portA); err != nil {
		t.Fatalf("任务A启动失败: %v", err)
	}

	engA := mitmEngineByTaskIde("t-regaaaa")
	if engA == nil {
		t.Fatal("任务A的实例没进注册表")
	}
	// 新口径：内部端口来自专用端口池，天然避开用户端口；这正是"用户把端口从 X 改成 X+1"不再踩雷的前提
	if engA.mitmListenPort == portA+1 {
		t.Fatalf("内部端口不应再取「网关端口+1」（会让用户改端口时撞上内部代理）: %d", engA.mitmListenPort)
	}
	if engA.mitmListenPort == portA {
		t.Fatal("内部端口不能等于对外网关端口")
	}
	if !portListening(portA) {
		t.Fatal("任务A的网关端口没起来")
	}

	// 用户操作：新任务把"扫描节点代理端口"改成 portA+1（历史上这里必失败）
	if err := startEngine(t, "t-regbbbb", portA+1); err != nil {
		t.Fatalf("任务B在 portA+1 上启动失败（用户实测的正是这个场景）: %v", err)
	}

	engB := mitmEngineByTaskIde("t-regbbbb")
	if engB == nil {
		t.Fatal("任务B的实例没进注册表")
	}
	if engB.gatewayPort != portA+1 {
		t.Fatalf("任务B对外端口 = %d，期望 %d", engB.gatewayPort, portA+1)
	}
	if !portListening(portA + 1) {
		t.Fatal("任务B的网关端口没起来")
	}
	// 两个任务各占各的：A 不能被 B 顶掉
	if mitmEngineByTaskIde("t-regaaaa") != engA || !portListening(portA) {
		t.Fatal("任务B启动后任务A被顶掉了（历史缺陷：注册表按控制器端口键控会互相覆盖）")
	}
	// 内部端口之间、内部与对外之间都不能重合
	if engB.mitmListenPort == engA.mitmListenPort || engB.mitmListenPort == portA || engB.mitmListenPort == portA+1 {
		t.Fatalf("任务B内部端口 %d 与在用端口冲突（A内部=%d, A网关=%d, B网关=%d）",
			engB.mitmListenPort, engA.mitmListenPort, portA, portA+1)
	}
}

// ---------- 2. 同任务重复启动 = 重启（不留野实例、旧端口立即释放） ----------

func TestMitmStartSameTaskRestartsAndReleasesOldPort(t *testing.T) {
	withMitmTestEnv(t)

	oldPort := freeTCPPort(t)
	if err := startEngine(t, "t-regcccc", oldPort); err != nil {
		t.Fatalf("首次启动失败: %v", err)
	}
	if !portListening(oldPort) {
		t.Fatal("首次启动的网关端口没起来")
	}

	newPort := freeTCPPort(t)
	if err := startEngine(t, "t-regcccc", newPort); err != nil {
		t.Fatalf("同任务再次启动（改端口）失败: %v", err)
	}

	eng := mitmEngineByTaskIde("t-regcccc")
	if eng == nil {
		t.Fatal("重启后实例不在注册表里")
	}
	if eng.gatewayPort != newPort {
		t.Fatalf("重启后对外端口 = %d，期望 %d", eng.gatewayPort, newPort)
	}
	if !portListening(newPort) {
		t.Fatal("重启后的新端口没起来")
	}
	// 旧端口必须释放：否则它会成为"占着端口又停不掉"的野实例（用户点多少次启动都没用）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && portListening(oldPort) {
		time.Sleep(100 * time.Millisecond)
	}
	if portListening(oldPort) {
		t.Fatalf("旧端口 %d 仍被占用（野实例未关闭）", oldPort)
	}
	if n := mitmEngineCount(); n != 1 {
		t.Fatalf("同任务重复启动后实例数 = %d，期望 1", n)
	}
}

// ---------- 3. 启动失败必须清场：不留内部代理 ----------

func TestMitmStartFailureLeavesNoListenerAndNoRegistryEntry(t *testing.T) {
	withMitmTestEnv(t)

	// 固定内部端口，便于断言"失败后它必须被关掉"
	fixedInternal := freeTCPPort(t)
	saved := mitmPickInternalPort
	mitmPickInternalPort = func(map[int]bool) (int, error) { return fixedInternal, nil }
	t.Cleanup(func() { mitmPickInternalPort = saved })

	// 用一个外部监听占住目标网关端口，制造必然失败
	gwPort := freeTCPPort(t)
	blocker, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", gwPort))
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()

	err = startEngine(t, "t-regdddd", gwPort)
	if err == nil {
		t.Fatal("网关端口被占时应当启动失败")
	}

	if mitmEngineByTaskIde("t-regdddd") != nil {
		t.Fatal("启动失败的任务不应进入注册表")
	}
	if portListening(fixedInternal) {
		t.Fatalf("启动失败后内部代理端口 %d 仍在监听（野实例：关不掉、还会把浏览器流量抓走却不归属本任务）", fixedInternal)
	}
	if n := mitmEngineCount(); n != 0 {
		t.Fatalf("启动失败后实例数 = %d，期望 0", n)
	}

	// 端口释放后重试必须能成功（用户"点 N 次启动"的路径要能自愈）
	_ = blocker.Close()
	time.Sleep(200 * time.Millisecond)
	if err := startEngine(t, "t-regdddd", gwPort); err != nil {
		t.Fatalf("占用解除后重试仍失败: %v", err)
	}
	if mitmEngineByTaskIde("t-regdddd") == nil {
		t.Fatal("重试成功后实例应进注册表")
	}
}

// ---------- 4. 配置只认本实例（跨任务不再串号、缺键不再 panic） ----------

func TestMitmAddonConfigComesFromOwnInstance(t *testing.T) {
	saved := mitmEngines
	mitmEngines = make(map[string]*MITMProxyEngine)
	t.Cleanup(func() {
		mitmEnginesLock.Lock()
		mitmEngines = saved
		mitmEnginesLock.Unlock()
	})

	engA := &MITMProxyEngine{taskIde: "task-a", controllerPort: "0.0.0.0:8899", taskConfig: conf.NewWebScanTaskConfig{TaskIde: "task-a"}}
	engB := &MITMProxyEngine{taskIde: "task-b", controllerPort: "0.0.0.0:8899", taskConfig: conf.NewWebScanTaskConfig{TaskIde: "task-b"}}
	mitmEnginesLock.Lock()
	mitmEngines["task-a"] = engA
	mitmEngines["task-b"] = engB
	mitmEnginesLock.Unlock()

	if got := (&MitmAddon{engine: engA, ControllerPort: "0.0.0.0:8899"}).currentTaskConfig().TaskIde; got != "task-a" {
		t.Fatalf("实例A取到的任务 = %q，期望 task-a", got)
	}
	if got := (&MitmAddon{engine: engB, ControllerPort: "0.0.0.0:8899"}).currentTaskConfig().TaskIde; got != "task-b" {
		t.Fatalf("实例B取到的任务 = %q，期望 task-b", got)
	}
	// 换了新配置（重启）之后，实例必须读到新配置
	engA.setTaskConfig(conf.NewWebScanTaskConfig{TaskIde: "task-a", MitmProxyAuthUser: "u2"})
	if got := (&MitmAddon{engine: engA, ControllerPort: "0.0.0.0:8899"}).currentTaskConfig().MitmProxyAuthUser; got != "u2" {
		t.Fatalf("重启后未读到新配置: %q", got)
	}
}

func TestGetNewWebScanTaskConfigMissingKeyIsSafe(t *testing.T) {
	saved := mitmEngines
	mitmEngines = make(map[string]*MITMProxyEngine)
	t.Cleanup(func() {
		mitmEnginesLock.Lock()
		mitmEngines = saved
		mitmEnginesLock.Unlock()
	})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("缺键查询不得 panic（旧实现空指针崩溃，被 recoverPanic 吞掉后表现为抓包静默消失）: %v", r)
		}
	}()
	if got := GetNewWebScanTaskConfig("0.0.0.0:8899"); got.TaskIde != "" {
		t.Fatalf("缺键应返回空配置，得到 TaskIde=%q", got.TaskIde)
	}
	if engine := GetMITMEngine("0.0.0.0:8899"); engine != nil {
		t.Fatal("缺键按端口查询应返回 nil")
	}
}

// ---------- 5. 内部端口分配：避让在用端口 ----------

func TestPickInternalPortAvoidsBusyPorts(t *testing.T) {
	busyPort := freeTCPPort(t)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", busyPort))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	avoid := map[int]bool{busyPort: true}
	for i := 0; i < 20; i++ {
		port, err := mitmPickInternalPort(avoid)
		if err != nil {
			t.Fatalf("挑内部端口失败: %v", err)
		}
		if avoid[port] {
			t.Fatalf("挑到的端口 %d 在避让表里", port)
		}
	}
}
