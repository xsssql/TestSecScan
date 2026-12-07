package aiFun

// PluginFsSandbox_test.go —— AiAgent 侧能力门禁护栏（2026-10-13）
//
// 与控制器 dispatch/PluginFsSandbox_test.go、节点 scanVuln/wasmApp/fssandbox_test.go
// 同一组不变量（三端同构，任一端写错就等于那一端的门禁失效）：
//   ① 登记 ≠ 放行（条目在、权限位没开 ⇒ 拒绝）；
//   ② 按来源端隔离（别的端登记的条目不得放行 aiagent）；
//   ③ 平台适用性；④ fail-closed。

import (
	"strings"
	"testing"
)

func capSetConfig(cfg FsSandboxConfig) {
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	fsSandboxState.mu.Unlock()
}

func capEntry(perm FsSandboxPerm, over func(*FsSandboxEntry)) FsSandboxEntry {
	e := FsSandboxEntry{
		ID: "aiagent-plugin-hostsdns-0001-hosts", Name: "etc/hosts", Kind: "file",
		Path: "/etc/hosts", Platforms: []string{"linux", "darwin"},
		Host: "aiagent", Plugin: "plugin-hostsdns-0001", Source: "plugin", Perm: perm,
	}
	if over != nil {
		over(&e)
	}
	return e
}

// ★登记 ≠ 放行
func TestFsCapabilityGateRegisteredButNotGranted(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capEntry(FsSandboxPerm{}, nil)}})
	reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get")
	if reason == "" {
		t.Fatal("权限位全关却放行 = 门禁失效（用户报障的正是这一条）")
	}
	if !strings.Contains(reason, "未开启") {
		t.Fatalf("拒绝原因应说明'已登记但未开启'，实际=%q", reason)
	}
}

// 已授权 ⇒ 放行；读/写分离
func TestFsCapabilityGateGranted(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capEntry(FsSandboxPerm{Read: true}, nil)}})
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason != "" {
		t.Fatalf("读权限已开却拒绝：%s", reason)
	}
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "set"); reason == "" {
		t.Fatal("写权限未开却放行 set")
	}
}

// ★按来源端隔离
func TestFsCapabilityGateIsolatedPerHost(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	for _, h := range []string{"gui", "controller", "scan", ""} {
		capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{
			capEntry(FsSandboxPerm{Read: true, Write: true}, func(e *FsSandboxEntry) { e.Host = h }),
		}})
		if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason == "" {
			t.Fatalf("来源端=%q 的条目放行了 aiagent 请求 = 跨端越权", h)
		}
	}
}

// 平台适用性 + fail-closed
func TestFsCapabilityGatePlatformAndFailClosed(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{
		capEntry(FsSandboxPerm{Read: true}, func(e *FsSandboxEntry) { e.Platforms = []string{"windows"} }),
	}})
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason == "" {
		t.Fatal("windows 条目放行了 linux 请求")
	}
	capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capEntry(FsSandboxPerm{Read: true, Write: true}, nil)}})
	if reason := FsCapabilityGate("", "x", "/etc/hosts", "get"); reason == "" {
		t.Fatal("缺插件标识却放行")
	}
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "x", "", "get"); reason == "" {
		t.Fatal("空路径却放行")
	}
}

// 注册表下发的两种载荷形态（整帧 / 内层 Data）+ 路径归一
func TestFsSandboxApplyConfigJSON(t *testing.T) {
	capSetConfig(FsSandboxConfig{})
	raw := []byte(`{"CommandA":"PluginFsSandbox","Data":{"master":{"read":false},"entries":[{"id":"x","path":"C:\\Windows\\System32\\drivers\\etc\\hosts","host":"aiagent","plugin":"p","kind":"file","perm":{"read":true}}]}}`)
	if err := ApplyFsSandboxConfigJSON(raw); err != nil {
		t.Fatalf("整帧形态应能解析：%v", err)
	}
	if got := len(CurrentFsSandbox().Entries); got != 1 {
		t.Fatalf("整帧形态应解析出 1 条，实际 %d", got)
	}
	plain := []byte(`{"master":{},"entries":[{"id":"y","path":"/etc/hosts","host":"aiagent","plugin":"p","kind":"file","perm":{"read":true}}]}`)
	if err := ApplyFsSandboxConfigJSON(plain); err != nil {
		t.Fatalf("内层 Data 形态应能解析：%v", err)
	}
	if got := len(CurrentFsSandbox().Entries); got != 1 {
		t.Fatalf("内层形态应解析出 1 条，实际 %d", got)
	}
	// 路径归一：反斜杠写法与正斜杠写法必须匹配同一条目
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "windows"
	defer func() { fsRuntimeGOOS = orig }()
	capSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{
		capEntry(FsSandboxPerm{Read: true}, func(e *FsSandboxEntry) {
			e.Path = `C:/Windows/System32/drivers/etc/hosts`
			e.Platforms = []string{"windows"}
		}),
	}})
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", `C:\Windows\System32\drivers\etc\hosts`, "get"); reason != "" {
		t.Fatalf("反斜杠写法未归一为同一条目：%s", reason)
	}
}
