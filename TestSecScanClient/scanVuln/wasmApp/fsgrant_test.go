package wasmApp

import (
	"os"
	"path/filepath"
	"testing"
)

// newFsPlugin 构造带声明与授权的测试插件
func newFsPlugin(t *testing.T, entries []FsAccessEntry, grants map[string]string) *Plugin {
	t.Helper()
	return &Plugin{
		UUID:     "plugin-fs-0001",
		Dir:      t.TempDir(),
		FsAccess: &FsAccessFile{Version: 1, Entries: entries},
		FsGrants: grants,
	}
}

// TestReadWritePluginPathAuthorized 声明+授权齐全时读写放行（目录授权覆盖整棵子树）
func TestReadWritePluginPathAuthorized(t *testing.T) {
	base := t.TempDir()
	p := newFsPlugin(t, []FsAccessEntry{{ID: "cfg", Path: base, Mode: FsModeReadWrite}},
		map[string]string{"cfg": FsModeReadWrite})

	target := filepath.Join(base, "sub", "a.txt")
	if _, err := writePluginPath(p, target, []byte("hello")); err != nil {
		t.Fatalf("已授权写入失败: %v", err)
	}
	data, err := readPluginPath(p, target, 0)
	if err != nil {
		t.Fatalf("已授权读取失败: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("读取内容错误: %q", string(data))
	}
}

// TestPluginPathDeniedWhenNotDeclared 未声明的路径一律拒绝（授权表里有也不放行）
func TestPluginPathDeniedWhenNotDeclared(t *testing.T) {
	base := t.TempDir()
	p := newFsPlugin(t, []FsAccessEntry{{ID: "cfg", Path: filepath.Join(base, "allowed"), Mode: FsModeRead}},
		map[string]string{"cfg": FsModeRead, "other": FsModeReadWrite})
	if _, err := os.Stat(filepath.Join(base, "secret.txt")); err == nil {
		t.Skip("环境已有同名文件")
	}
	if _, err := readPluginPath(p, filepath.Join(base, "secret.txt"), 0); err == nil {
		t.Fatal("未在 fsaccess.json 声明的路径必须拒绝（授权表里有条目也不放行）")
	}
}

// TestPluginPathDeniedWhenNotGranted 声明了但管理员没开 → 拒绝（默认全关）
func TestPluginPathDeniedWhenNotGranted(t *testing.T) {
	base := t.TempDir()
	p := newFsPlugin(t, []FsAccessEntry{{ID: "cfg", Path: base, Mode: FsModeRead}}, nil)
	if _, err := readPluginPath(p, filepath.Join(base, "a.txt"), 0); err == nil {
		t.Fatal("声明了但未授权必须拒绝")
	}
}

// TestPluginPathDeniedWhenModeInsufficient 只授权 read 却要写 → 拒绝
func TestPluginPathDeniedWhenModeInsufficient(t *testing.T) {
	base := t.TempDir()
	p := newFsPlugin(t, []FsAccessEntry{{ID: "cfg", Path: base, Mode: FsModeRead}},
		map[string]string{"cfg": FsModeRead})
	if _, err := writePluginPath(p, filepath.Join(base, "a.txt"), []byte("x")); err == nil {
		t.Fatal("仅授权 read 时不得写入")
	}
}

// TestPluginPathEscapesRejected 越出授权子树的 ../ 请求必须拒绝（不能靠授权目录前缀蒙混）
func TestPluginPathEscapesRejected(t *testing.T) {
	base := t.TempDir()
	p := newFsPlugin(t, []FsAccessEntry{{ID: "cfg", Path: base, Mode: FsModeRead}},
		map[string]string{"cfg": FsModeRead})
	escape := filepath.Join(base, "..", "outside.txt")
	if _, err := readPluginPath(p, escape, 0); err == nil {
		t.Fatal("越出授权子树的请求必须拒绝")
	}
	// 声明为**文件**时不得放大成目录：同目录其他文件同样拒绝
	fileOnly := newFsPlugin(t, []FsAccessEntry{{ID: "one", Path: filepath.Join(base, "a.txt"), Mode: FsModeRead}},
		map[string]string{"one": FsModeRead})
	if _, err := readPluginPath(fileOnly, filepath.Join(base, "b.txt"), 0); err == nil {
		t.Fatal("声明为单个文件时不得放行同目录其他文件")
	}
}

// TestPluginPathRelativeStillSandboxed 相对路径行为不变：仍落在插件目录沙箱内
func TestPluginPathRelativeStillSandboxed(t *testing.T) {
	p := newFsPlugin(t, nil, nil)
	if _, err := writePluginPath(p, "local.txt", []byte("x")); err != nil {
		t.Fatalf("插件目录内写入失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "local.txt")); err != nil {
		t.Fatalf("相对路径应写入插件目录: %v", err)
	}
	data, err := readPluginPath(p, "local.txt", 0)
	if err != nil || string(data) != "x" {
		t.Fatalf("相对路径读取失败: data=%q err=%v", string(data), err)
	}
}

// TestReadPluginPathByLogicalKey 插件按逻辑键访问（system.hosts）也要能走通授权流程：
// 插件不必知道自己跑在 Windows 还是 Linux 上，宿主负责把逻辑键解析成真实路径。
func TestReadPluginPathByLogicalKey(t *testing.T) {
	p := newFsPlugin(t, []FsAccessEntry{{ID: "hosts", Logical: "system.hosts", Mode: FsModeRead}},
		map[string]string{"hosts": FsModeRead})
	data, err := readPluginPath(p, "system.hosts", 0)
	if err != nil {
		t.Fatalf("按逻辑键读取 system.hosts 失败: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("读取 system.hosts 内容为空（应读到本机 hosts 文件）")
	}
}

// TestFsGrantReplaceClearsStale 控制器重新下发后，已删除条目的授权不得残留
func TestFsGrantReplaceClearsStale(t *testing.T) {
	g := NewFsGrant(filepath.Join(t.TempDir(), "grant.json"))
	g.Replace("p1", []FsGrantEntry{
		{EntryID: "a", Mode: FsModeRead, Allowed: true},
		{EntryID: "b", Mode: FsModeWrite, Allowed: true},
	})
	snap := g.Snapshot("p1")
	if snap["a"] != FsModeRead || snap["b"] != FsModeWrite {
		t.Fatalf("授权快照错误: %v", snap)
	}
	g.Replace("p1", []FsGrantEntry{{EntryID: "c", Mode: FsModeRead, Allowed: true}})
	snap2 := g.Snapshot("p1")
	if len(snap2) != 1 || snap2["c"] != FsModeRead {
		t.Fatalf("替换后授权残留: %v（插件改版删掉条目后，旧授权必须同时失效）", snap2)
	}
	// 未开启的条目不得进入快照
	g.Replace("p1", []FsGrantEntry{{EntryID: "d", Mode: FsModeRead, Allowed: false}})
	if len(g.Snapshot("p1")) != 0 {
		t.Fatal("allowed=false 的条目不得视为已授权")
	}
}

// TestFsGrantPersists 授权表必须落盘，节点重启后仍生效（否则每次重启都要重新授权）
func TestFsGrantPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "grant.json")
	g := NewFsGrant(path)
	g.Replace("p1", []FsGrantEntry{{EntryID: "a", Mode: FsModeRead, Allowed: true}})
	reloaded := NewFsGrant(path)
	if reloaded.Snapshot("p1")["a"] != FsModeRead {
		t.Fatal("授权表未能持久化：重启后授权丢失")
	}
}

// TestIsFsExternalRequest 判定边界：相对路径留在沙箱，绝对路径/盘符/逻辑键走授权
func TestIsFsExternalRequest(t *testing.T) {
	cases := map[string]bool{
		"data/cache.txt": false, // 相对路径：留在插件沙箱，不查授权
		"./a.txt":        false,
		// 回归护栏（2026-10-12）：普通文件名也曾"含点且无分隔符"，被形态猜测误判成逻辑键
		// ⇒ 插件连自己目录内的文件都要走授权 ⇒ 未声明即拒绝 ⇒ 打断既有沙箱读写能力。
		"local.txt":    false,
		"data.json":    false,
		"cache.db":     false,
		"state.json":   false,
		"/etc/hosts":   true, // POSIX 绝对路径：走授权
		"C:/Windows":   true, // 盘符路径：走授权
		"system.hosts": true, // 已知逻辑键：走授权
	}
	for raw, want := range cases {
		if got := isFsExternalRequest(raw); got != want {
			t.Fatalf("isFsExternalRequest(%q)=%v want=%v", raw, got, want)
		}
	}
}
