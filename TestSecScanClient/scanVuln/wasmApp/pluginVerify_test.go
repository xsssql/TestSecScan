package wasmApp

// pluginVerify_test.go —— 插件产出漏洞「重新验证」护栏（2026-11-07，见 CLAUDE.md 3.999）
//
// 覆盖三件事：
//   ① 观察器：验证窗口内 SaveScanVuln 再命中目标 VulnHash 记 found；窗口过期/非目标通道忽略；
//   ② VulnID ↔ 插件映射约定（"plugin-"+VulnID）与签名/能力闸门；
//   ③ 源码级护栏：观察点必须挂在 hostSendTcpJson（插件上报唯一宿主通道）。

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPluginVerifyWatchHitAndMiss(t *testing.T) {
	// 命中：窗口内目标 VulnHash 的 SaveScanVuln 上报
	StartPluginVerifyWatch("hash-abc", 2*time.Second)
	ObservePluginReport("SaveScanVuln", map[string]any{"VulnHash": "hash-abc", "VulnName": "x"})
	if !PluginVerifyPeek() {
		t.Fatalf("窗口内目标 VulnHash 上报应记命中")
	}
	if !PluginVerifyTakeResult() {
		t.Fatalf("TakeResult 应返回命中")
	}
	// TakeResult 幂等清零
	if PluginVerifyPeek() {
		t.Fatalf("TakeResult 后观察器应清零")
	}

	// 非目标通道忽略
	StartPluginVerifyWatch("hash-xyz", 2*time.Second)
	ObservePluginReport("GetSetConfig", map[string]any{"VulnHash": "hash-xyz"})
	if PluginVerifyPeek() {
		t.Fatalf("非 SaveScanVuln 通道不应记命中")
	}
	PluginVerifyTakeResult()

	// 非目标 VulnHash 忽略
	StartPluginVerifyWatch("hash-1", 2*time.Second)
	ObservePluginReport("SaveScanVuln", map[string]any{"VulnHash": "hash-2"})
	if PluginVerifyPeek() {
		t.Fatalf("非目标 VulnHash 不应记命中")
	}
	PluginVerifyTakeResult()

	// 窗口过期忽略
	StartPluginVerifyWatch("hash-late", 30*time.Millisecond)
	time.Sleep(60 * time.Millisecond)
	ObservePluginReport("SaveScanVuln", map[string]any{"VulnHash": "hash-late"})
	if PluginVerifyPeek() {
		t.Fatalf("窗口过期后的上报不应记命中")
	}
	PluginVerifyTakeResult()

	// 并发安全冒烟：观察/读取并发跑不炸（-race 兜）
	StartPluginVerifyWatch("hash-race", time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); ObservePluginReport("SaveScanVuln", map[string]any{"VulnHash": "hash-other"}) }()
	}
	wg.Wait()
	PluginVerifyTakeResult()
}

func TestFindPluginByVulnID(t *testing.T) {
	m := &PluginManager{enabled: true}
	// 匹配约定："plugin-" + VulnID
	matching := &Plugin{UUID: "plugin-sqlmap", SignStatus: SignVerified, Capabilities: map[string]bool{HookTaskPacket: true}, Declared: map[string]bool{HookTaskPacket: true}}
	// 签名未通过 → 不可验证
	unsigned := &Plugin{UUID: "plugin-sqlmap", SignStatus: "unsigned", Capabilities: map[string]bool{HookTaskPacket: true}, Declared: map[string]bool{HookTaskPacket: true}}
	// 无 OnTaskPacket 能力 → 不可验证
	noHook := &Plugin{UUID: "plugin-sqlmap", SignStatus: SignVerified, Capabilities: map[string]bool{}, Declared: map[string]bool{}}
	other := &Plugin{UUID: "plugin-exttools", SignStatus: SignVerified, Capabilities: map[string]bool{HookTaskPacket: true}, Declared: map[string]bool{HookTaskPacket: true}}

	m.mu.Lock()
	m.plugins = map[string]*Plugin{
		"plugin-sqlmap":   matching,
		"plugin-exttools": other,
	}
	// 签名未通过 / 无 OnTaskPacket 能力的同名插件：加载表里**后注册者胜**，
	// 这里直接构造"坏插件占位"验证闸门——用两个额外 UUID 模拟更直观，另用
	// replaceMap 验证同 UUID 覆盖场景。
	m.mu.Unlock()

	if p := m.FindPluginByVulnID("sqlmap"); p != matching {
		t.Fatalf("应匹配到已签名且有 OnTaskPacket 能力的 plugin-sqlmap")
	}
	if p := m.FindPluginByVulnID("exttools"); p != other {
		t.Fatalf("应匹配到 plugin-exttools")
	}
	if p := m.FindPluginByVulnID("nosuch"); p != nil {
		t.Fatalf("不存在的 VulnID 不应匹配到插件")
	}
	if p := m.FindPluginByVulnID(""); p != nil {
		t.Fatalf("空 VulnID 不应匹配到插件")
	}

	// 闸门：同 UUID 但签名未通过 / 无 OnTaskPacket 能力 → 不可验证
	m.mu.Lock()
	m.plugins["plugin-sqlmap"] = unsigned
	m.mu.Unlock()
	if p := m.FindPluginByVulnID("sqlmap"); p != nil {
		t.Fatalf("签名未通过的插件不应参与验证")
	}
	m.mu.Lock()
	m.plugins["plugin-sqlmap"] = noHook
	m.mu.Unlock()
	if p := m.FindPluginByVulnID("sqlmap"); p != nil {
		t.Fatalf("无 OnTaskPacket 能力的插件不应参与验证")
	}
}

// TestObserverWiredIntoHostSendTcpJson 源码级护栏：观察点必须挂在插件上报唯一宿主通道
// （app_send_tcp_json → hostSendTcpJson），漏挂 = 验证永远等不到再命中。
func TestObserverWiredIntoHostSendTcpJson(t *testing.T) {
	src, err := readFileLocal("host.go")
	if err != nil {
		t.Fatalf("读 host.go 失败: %v", err)
	}
	idx := strings.Index(src, "func hostSendTcpJson")
	if idx < 0 {
		t.Fatalf("找不到 hostSendTcpJson")
	}
	body := src[idx:]
	if end := strings.Index(body, "\nfunc "); end > 0 {
		body = body[:end]
	}
	if !strings.Contains(body, "ObservePluginReport(commandA, data)") {
		t.Fatalf("hostSendTcpJson 未挂 ObservePluginReport 观察点——插件验证将永远等不到再命中")
	}
}

func readFileLocal(name string) (string, error) {
	data, err := os.ReadFile(name)
	return string(data), err
}
