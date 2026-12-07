package wasmApp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 每个用例结束后必须清空注册表状态：本包内 fsSandboxState 是**进程级全局**，
// 一个用例写入会让后续用例凭空变成"注册表非空"，从而走错分支（假绿/假红都可能出现）。
func resetFsSandbox(t *testing.T) {
	t.Helper()
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = FsSandboxConfig{}
	fsSandboxState.loaded = false
	fsSandboxState.mu.Unlock()
	t.Cleanup(func() {
		fsSandboxState.mu.Lock()
		fsSandboxState.cfg = FsSandboxConfig{}
		fsSandboxState.loaded = false
		fsSandboxState.mu.Unlock()
	})
}

func applySandbox(t *testing.T, cfg FsSandboxConfig) {
	t.Helper()
	resetFsSandbox(t)
	ApplyFsSandboxConfig(cfg)
}

// TestFsSandboxRegistryIsAuthoritative ★核心不变量★
// 注册表非空 = 管理员已接管 ⇒ **未登记一律拒绝**，不退回插件包内声明。
// 反向注入对照：把 fsgrant.go 里 `if fsSandboxHasEntries()` 整块删掉（始终走 fsaccess），
// 本例必红。
func TestFsSandboxRegistryIsAuthoritative(t *testing.T) {
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{
		{ID: "hosts-lin", Kind: "file", Path: "/etc/hosts", Platforms: []string{"linux", "darwin"},
			Perm: FsSandboxPerm{Read: true}},
		{ID: "hosts-win", Kind: "file", Path: "C:/Windows/System32/drivers/etc/hosts", Platforms: []string{"windows"},
			Perm: FsSandboxPerm{Read: true}},
	}})
	// 插件即便在包内声明了另一个路径，只要没进注册表就该被拒
	p := newFsPlugin(t, []FsAccessEntry{{ID: "other", Logical: "system.tmp", Mode: FsModeRead}},
		map[string]string{"other": FsModeRead})
	if _, err := readPluginPath(p, "/etc/shadow", 0); err == nil {
		t.Fatal("未登记路径不应被放行")
	} else if !strings.Contains(err.Error(), "插件目录沙箱") {
		t.Fatalf("报错应点名「插件目录沙箱」，实际: %v", err)
	}
}

// TestFsSandboxReadPermGrantsRead 已登记的只读条目可以读（正面用例，防止"全拒"假绿）
func TestFsSandboxReadPermGrantsRead(t *testing.T) {
	tmp := t.TempDir()
	old := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = old }()
	target := filepath.Join(tmp, "probe.txt")
	if err := os.WriteFile(target, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	posix := filepath.ToSlash(target)
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "probe", Kind: "file", Path: posix, Platforms: []string{"linux"},
		Perm: FsSandboxPerm{Read: true},
	}}})
	p := newFsPlugin(t, nil, nil)
	data, err := readPluginPath(p, posix, 0)
	if err != nil {
		t.Fatalf("已登记且开启读的条目应能读: %v", err)
	}
	if string(data) != "ok" {
		t.Fatalf("读到内容不对: %q", string(data))
	}
}

// TestFsSandboxWriteRequiresWritePerm 只读条目不得写入。
// 反向注入对照：把 fsSandboxPermAllows 的 "write" 分支改成 `return perm.Read || perm.Write`，即红。
func TestFsSandboxWriteRequiresWritePerm(t *testing.T) {
	// 平台必须显式设为 linux：本包 fsRuntimeGOOS 默认取 runtime.GOOS（本机是 windows），
	// 若沿用默认值，linux 路径的条目会被判"平台不适用"从而报"未登记"而非"权限不足"，
	// 那样这条断言测的就不是权限位了（假绿）。
	old := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = old }()
	posix := "/tmp/ro/only.txt"
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "ro", Kind: "dir", Path: "/tmp/ro", Platforms: []string{"linux"},
		Perm: FsSandboxPerm{Read: true}, // 只开读
	}}})
	p := newFsPlugin(t, nil, nil)
	if _, err := writePluginPath(p, posix, []byte("x")); err == nil {
		t.Fatal("只读条目不应允许写入")
	} else if !strings.Contains(err.Error(), "创建") && !strings.Contains(err.Error(), "写") {
		// 目标不存在 ⇒ 先撞「创建」权限；两者都不含说明报错口径跑偏了
		t.Fatalf("报错口径不对: %v", err)
	}
}

// TestFsSandboxCreateIsSeparateFromWrite ★用户要求的"创建"独立维度★
// 只开 write 不开 create 时：改**已存在**的文件要放行，新建文件要拒绝。
func TestFsSandboxCreateIsSeparateFromWrite(t *testing.T) {
	tmp := t.TempDir()
	old := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = old }()
	root := filepath.ToSlash(tmp)
	existing := root + "/exists.txt"
	if err := os.WriteFile(filepath.FromSlash(existing), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "dir", Kind: "dir", Path: root, Platforms: []string{"linux"},
		Perm: FsSandboxPerm{Write: true}, // 开写，不开创建
	}}})
	p := newFsPlugin(t, nil, nil)
	// ① 改已存在文件：放行
	if _, err := writePluginPath(p, existing, []byte("new")); err != nil {
		t.Fatalf("已存在文件应允许改写: %v", err)
	}
	// ② 新建文件：拒绝（缺 create）
	if _, err := writePluginPath(p, root+"/brand-new.txt", []byte("x")); err == nil {
		t.Fatal("未开「创建」时不应允许新建文件")
	} else if !strings.Contains(err.Error(), "创建") {
		t.Fatalf("报错应点名「创建」权限，实际: %v", err)
	}
	// ③ 打开 create 后新建放行
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "dir", Kind: "dir", Path: root, Platforms: []string{"linux"},
		Perm: FsSandboxPerm{Write: true, Create: true},
	}}})
	if _, err := writePluginPath(p, root+"/brand-new.txt", []byte("x")); err != nil {
		t.Fatalf("开启创建后应允许新建: %v", err)
	}
}

// TestFsSandboxPlatformMismatchDenied 条目未登记当前平台 ⇒ 该平台不适用。
// 跨平台的核心要求：Windows 专用路径不能在 Linux 节点上放行（反之亦然）。
func TestFsSandboxPlatformMismatchDenied(t *testing.T) {
	old := fsRuntimeGOOS
	defer func() { fsRuntimeGOOS = old }()
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "win-only", Kind: "dir", Path: "C:/only", Platforms: []string{"windows"},
		Perm: FsSandboxPerm{Read: true, Write: true, Create: true},
	}}})
	p := newFsPlugin(t, nil, nil)
	// Linux 节点：只登记了 windows 的条目 ⇒ 不适用
	fsRuntimeGOOS = "linux"
	if _, err := readPluginPath(p, "C:/only", 0); err == nil {
		t.Fatal("仅登记 windows 的条目不应在 linux 节点放行")
	}
	// Windows 节点：同一份配置应放行
	fsRuntimeGOOS = "windows"
	if _, _, ok, _ := fsSandboxAllows("C:/only", "read", fsRuntimeGOOS); !ok {
		t.Fatal("在 windows 平台上应命中该条目")
	}
}

// TestFsSandboxFileKindNotWholeSubtree 声明为 file 的条目不得放行同目录其它文件
func TestFsSandboxFileKindNotWholeSubtree(t *testing.T) {
	old := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = old }()
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "one", Kind: "file", Path: "/etc/hosts", Platforms: []string{"linux"},
		Perm: FsSandboxPerm{Read: true},
	}}})
	if _, _, ok, _ := fsSandboxAllows("/etc/hosts", "read", fsRuntimeGOOS); !ok {
		t.Fatal("自身应被放行")
	}
	if _, _, ok, _ := fsSandboxAllows("/etc/passwd", "read", fsRuntimeGOOS); ok {
		t.Fatal("kind=file 的条目不应放行同目录其它文件")
	}
}

// TestFsSandboxDeriveIDMatchesController 与控制器派生算法必须逐字一致。
// 两端不一致 ⇒ 插件每次启动自动登记都会堆一条新条目，且宿主回给插件的 id 与控制器
// 注册表里的 id 对不上（黄金值，改动需两端同步）。
//
// 2026-10-12 三修：控制器把**登记来源端**并进了 id（`id = host+plugin+name+path`），
// 本侧此前仍是 3 参版 ⇒ 两端派生结果必然不同。现在同样是 4 参，节点恒传 "scan"。
func TestFsSandboxDeriveIDMatchesController(t *testing.T) {
	cases := map[string][4]string{
		// 带来源端（节点侧常态）
		"scan-plugin-hostsdns-0001-hosts-etc-hosts": {"plugin-hostsdns-0001", "hosts", "/etc/hosts", "scan"},
		// 无 plugin 时前缀是 `manual`，且它是**整段的最前面**（manual-scan-… 而不是 scan-manual-…）
		"manual-scan-tmp-tmp-x": {"", "tmp", "/tmp/x", "scan"},
		"scan-plugin-a-tmp-x":                       {"plugin-a", "", "/tmp/x", "scan"},
		// 无来源端（历史条目 / 未标注）：不得带 host 前缀
		"plugin-hostsdns-0001-hosts-etc-hosts": {"plugin-hostsdns-0001", "hosts", "/etc/hosts", ""},
		"manual-tmp-tmp-x":                     {"", "tmp", "/tmp/x", ""},
	}
	for want, in := range cases {
		if got := fsSandboxDeriveID(in[0], in[1], in[2], in[3]); got != want {
			t.Fatalf("fsSandboxDeriveID(%q,%q,%q,%q)=%q want=%q", in[0], in[1], in[2], in[3], got, want)
		}
	}
	// 路径写法不同但归一后相同 ⇒ 必须同一 id（与控制器同口径）
	if fsSandboxDeriveID("p", "n", `C:\a\b`, "scan") != fsSandboxDeriveID("p", "n", "C:/a//b", "scan") {
		t.Fatal("Windows 分隔符写法不同却派生出不同 id")
	}
	// 来源端参与派生 ⇒ 同一插件同一路径在两端必须是两条不同 id（否则互相顶掉）
	if fsSandboxDeriveID("p", "n", "/etc/hosts", "scan") == fsSandboxDeriveID("p", "n", "/etc/hosts", "gui") {
		t.Fatal("不同来源端不应共用 id")
	}
}

// TestFsSandboxNormalizePathWindowsVariants ★Windows 四种分隔符写法归一★
// 反向注入对照：去掉 fsSandboxNormalizePath 里的反斜杠替换，本例必红。
func TestFsSandboxNormalizePathWindowsVariants(t *testing.T) {
	want := "C:/Windows/System32/drivers/etc/hosts"
	for _, in := range []string{
		`C:\Windows\System32\drivers\etc\hosts`,
		`C:\\Windows\\System32\\drivers\\etc\hosts`,
		"C:/Windows/System32/drivers/etc/hosts",
		"C://Windows//System32/drivers/etc/hosts",
		`C:\Windows/System32\drivers\etc\hosts`,
	} {
		got, plats := fsSandboxNormalizePath(in)
		if got != want {
			t.Fatalf("归一失败 %q → %q，want %q", in, got, want)
		}
		if len(plats) != 1 || plats[0] != "windows" {
			t.Fatalf("%q 应推断 windows，实际 %v", in, plats)
		}
	}
	if got, plats := fsSandboxNormalizePath(`\\srv\share\d`); got != "//srv/share/d" || len(plats) != 1 {
		t.Fatalf("UNC 归一失败：%q %v", got, plats)
	}
	if got, plats := fsSandboxNormalizePath("/etc//hosts"); got != "/etc/hosts" || len(plats) != 2 {
		t.Fatalf("POSIX 归一失败：%q %v", got, plats)
	}
}

// TestFsSandboxRequestMatchesRegisteredSeparator 插件请求用反斜杠、管理员登记用正斜杠
// 也要能匹配上（用户实际会遇到的坑：界面开了开关却读不了）
func TestFsSandboxRequestMatchesRegisteredSeparator(t *testing.T) {
	old := fsRuntimeGOOS
	fsRuntimeGOOS = "windows"
	defer func() { fsRuntimeGOOS = old }()
	applySandbox(t, FsSandboxConfig{Entries: []FsSandboxEntry{{
		ID: "win", Kind: "file", Path: "C:/Windows/System32/drivers/etc/hosts", Platforms: []string{"windows"},
		Perm: FsSandboxPerm{Read: true},
	}}})
	for _, req := range []string{
		`C:\Windows\System32\drivers\etc\hosts`,
		`C:\\Windows\\System32\\drivers\\etc\\hosts`,
		"C://Windows//System32/drivers/etc/hosts",
	} {
		if _, _, ok, reason := fsSandboxAllows(req, "read", fsRuntimeGOOS); !ok {
			t.Fatalf("请求 %q 应命中登记条目（%s）", req, reason)
		}
	}
}

// TestFsSandboxEmptyRegistryFallsBackToDeclaration 注册表为空（控制器尚未下发）时
// 退回插件包内声明 —— 保证既有插件不因本次升级而失效。
func TestFsSandboxEmptyRegistryFallsBackToDeclaration(t *testing.T) {
	resetFsSandbox(t)
	if fsSandboxHasEntries() {
		t.Fatal("前置条件失败：注册表应为空")
	}
	// 用 Path 声明（而非逻辑键）：逻辑键只能精确匹配到目录本身，读目录会失败，
	// 那样测的就不是"是否退回声明"了。这里声明父目录 + 读其中文件，走子树匹配。
	base := t.TempDir()
	target := filepath.Join(base, "p.txt")
	if err := os.WriteFile(target, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newFsPlugin(t, []FsAccessEntry{{ID: "declared", Path: base, Mode: FsModeRead}},
		map[string]string{"declared": FsModeRead})
	data, err := readPluginPath(p, target, 0)
	if err != nil {
		t.Fatalf("注册表为空时应退回插件声明: %v", err)
	}
	if string(data) != "ok" {
		t.Fatalf("读取内容不对: %q", string(data))
	}
}

// ============================================================
// 能力门禁（2026-10-13）
//
// 背景：Hosts/DNS 走宿主原生能力（本机 hosts），此前不看注册表 ⇒ 权限位一个没开也能读。
// 与控制器同名测试同一组不变量；★ 额外钉住"来源端过滤" —— 节点侧此前**连 Host 字段
// 都没有**（控制器下发了、本端结构体没这个字段 ⇒ json 静默丢弃），GUI 批的条目会被
// 当成节点也获准访问。
// ============================================================

func capTestSetConfig(cfg FsSandboxConfig) {
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	fsSandboxState.mu.Unlock()
}

func capTestEntry(perm FsSandboxPerm, over func(*FsSandboxEntry)) FsSandboxEntry {
	e := FsSandboxEntry{
		ID: "scan-plugin-hostsdns-0001-hosts", Name: "etc/hosts", Kind: "file",
		Path: "/etc/hosts", Platforms: []string{"linux", "darwin"},
		Host: "scan", Plugin: "plugin-hostsdns-0001", Source: "plugin", Perm: perm,
	}
	if over != nil {
		over(&e)
	}
	return e
}

// ★登记 ≠ 放行：条目在、权限位没开 ⇒ 拒绝且点名条目
func TestFsCapabilityGateRegisteredButNotGranted(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capTestSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capTestEntry(FsSandboxPerm{}, nil)}})
	reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get")
	if reason == "" {
		t.Fatal("权限位全关却放行 = 门禁失效")
	}
	if !strings.Contains(reason, "未开启") {
		t.Fatalf("拒绝原因应说明'已登记但未开启'，实际=%q", reason)
	}
}

// 权限位已开 ⇒ 放行（空串）
func TestFsCapabilityGateGranted(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capTestSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capTestEntry(FsSandboxPerm{Read: true}, nil)}})
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason != "" {
		t.Fatalf("读权限已开却拒绝：%s", reason)
	}
	// 写未开 ⇒ set 必须被拒
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "set"); reason == "" {
		t.Fatal("写权限未开却放行 set")
	}
}

// ★按来源端隔离：gui/controller/aiagent 登记的条目不得放行 scan
func TestFsCapabilityGateIsolatedPerHost(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	for _, h := range []string{"gui", "controller", "aiagent", ""} {
		capTestSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{
			capTestEntry(FsSandboxPerm{Read: true, Write: true}, func(e *FsSandboxEntry) { e.Host = h }),
		}})
		if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason == "" {
			t.Fatalf("来源端=%q 的条目放行了 scan 请求 = 跨端越权", h)
		}
	}
}

// 平台不适用 ⇒ 不放行（windows 条目不得放行 linux 访问）
func TestFsCapabilityGatePlatformApplies(t *testing.T) {
	orig := fsRuntimeGOOS
	fsRuntimeGOOS = "linux"
	defer func() { fsRuntimeGOOS = orig }()
	capTestSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{
		capTestEntry(FsSandboxPerm{Read: true}, func(e *FsSandboxEntry) { e.Platforms = []string{"windows"} }),
	}})
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "Hosts/DNS", "/etc/hosts", "get"); reason == "" {
		t.Fatal("windows 条目放行了 linux 请求")
	}
}

// fail-closed：缺插件标识 / 空路径 ⇒ 拒绝
func TestFsCapabilityGateFailClosed(t *testing.T) {
	capTestSetConfig(FsSandboxConfig{Entries: []FsSandboxEntry{capTestEntry(FsSandboxPerm{Read: true, Write: true}, nil)}})
	if reason := FsCapabilityGate("", "x", "/etc/hosts", "get"); reason == "" {
		t.Fatal("缺插件标识却放行")
	}
	if reason := FsCapabilityGate("plugin-hostsdns-0001", "x", "", "get"); reason == "" {
		t.Fatal("空路径却放行")
	}
}
