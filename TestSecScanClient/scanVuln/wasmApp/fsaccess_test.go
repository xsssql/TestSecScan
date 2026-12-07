package wasmApp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestResolveFsAccessLogicalCrossPlatform 逻辑位置必须跨平台解析（插件不必知道自己跑在哪）
func TestResolveFsAccessLogicalCrossPlatform(t *testing.T) {
	e := FsAccessEntry{ID: "hosts", Logical: "system.hosts", Mode: FsModeRead}
	cases := map[string]string{
		"windows": "C:/Windows/System32/drivers/etc/hosts",
		"linux":   "/etc/hosts",
		"darwin":  "/etc/hosts",
	}
	for goos, want := range cases {
		got, err := resolveFsAccessPath(e, goos)
		if err != nil {
			t.Fatalf("平台 %s 解析失败: %v", goos, err)
		}
		if got != want {
			t.Fatalf("平台 %s 解析错误: got=%s want=%s", goos, got, want)
		}
	}
}

// TestResolveFsAccessLogicalUnsupportedOnWindows Windows 无 /etc/resolv.conf：
// 必须显式报错，绝不能静默返回空路径（空路径会被当成"放行到当前目录"）
func TestResolveFsAccessLogicalUnsupportedOnWindows(t *testing.T) {
	e := FsAccessEntry{ID: "dns", Logical: "system.resolv", Mode: FsModeRead}
	if _, err := resolveFsAccessPath(e, "windows"); err == nil {
		t.Fatal("system.resolv 在 Windows 上无对应文件，必须报错拒绝")
	}
	if _, err := resolveFsAccessPath(e, "linux"); err != nil {
		t.Fatalf("linux 应可解析 system.resolv: %v", err)
	}
}

// TestResolveFsAccessRejectsPlatformMismatch 平台标记与形态错配都要拒
func TestResolveFsAccessRejectsPlatformMismatch(t *testing.T) {
	withPlatforms := FsAccessEntry{ID: "wincfg", Path: "C:/ProgramData/Foo/cfg.ini", Mode: FsModeRead, Platforms: []string{"windows"}}
	if _, err := resolveFsAccessPath(withPlatforms, "linux"); err == nil {
		t.Fatal("声明 platforms=[windows] 却在 linux 上放行")
	}
	// 即便不标 platforms，盘符路径出现在非 Windows 也属错配
	noPlatforms := FsAccessEntry{ID: "wincfg2", Path: "C:/ProgramData/Foo/cfg.ini", Mode: FsModeRead}
	if _, err := resolveFsAccessPath(noPlatforms, "linux"); err == nil {
		t.Fatal("盘符路径在非 Windows 平台必须拒绝")
	}
	if _, err := resolveFsAccessPath(noPlatforms, "windows"); err != nil {
		t.Fatalf("windows 应可解析盘符路径: %v", err)
	}
}

// TestResolveFsAccessRejectsPosixPathOnWindows 反向：POSIX 路径不能出现在 Windows
func TestResolveFsAccessRejectsPosixPathOnWindows(t *testing.T) {
	e := FsAccessEntry{ID: "etc", Path: "/etc/foo.conf", Mode: FsModeRead}
	if _, err := resolveFsAccessPath(e, "windows"); err == nil {
		t.Fatal("POSIX 绝对路径在 Windows 上必须拒绝（作者应改声明 platforms 或改用逻辑位置）")
	}
}

// TestResolveFsAccessForbiddenBeatsDeclaration 硬拒绝优先：授权了也不放行的那部分
func TestResolveFsAccessForbiddenBeatsDeclaration(t *testing.T) {
	oldHome, oldNode := fsUserHomeDir, fsNodeDir
	defer func() { fsUserHomeDir, fsNodeDir = oldHome, oldNode }()
	fsUserHomeDir = func() string { return "/home/tester" }
	fsNodeDir = func() string { return "/opt/node" }

	cases := []struct{ id, path, goos string }{
		{"root", "/", "linux"},
		{"winroot", "C:/", "windows"},
		{"sshkey", "${USER_HOME}/.ssh/id_rsa", "linux"},
		{"sshdir", "${USER_HOME}/.ssh", "linux"},
		{"ctlcfg", "${NODE_DIR}/CtlConfig/xxx.yaml", "linux"},
		{"pem", "/etc/ssl/private/server.pem", "linux"},
		{"env", "/app/.env", "linux"},
	}
	for _, c := range cases {
		e := FsAccessEntry{ID: c.id, Path: c.path, Mode: FsModeReadWrite}
		if _, err := resolveFsAccessPath(e, c.goos); err == nil {
			t.Fatalf("危险路径 %s（平台 %s）必须拒绝：授权不能覆盖硬拒绝清单", c.path, c.goos)
		}
	}
}

// TestFsModeAllows 模式判定：read 不得写、write 不得读
func TestFsModeAllows(t *testing.T) {
	cases := []struct {
		mode, op string
		want     bool
	}{
		{FsModeRead, "read", true},
		{FsModeRead, "write", false},
		{FsModeWrite, "read", false},
		{FsModeWrite, "write", true},
		{FsModeReadWrite, "read", true},
		{FsModeReadWrite, "write", true},
	}
	for _, c := range cases {
		if got := fsModeAllows(c.mode, c.op); got != c.want {
			t.Fatalf("fsModeAllows(%s,%s)=%v want=%v", c.mode, c.op, got, c.want)
		}
	}
}

// TestResolveFsAccessRejectsBothLogicalAndPath logical 与 path 混用必须拒（两条路纠缠，审核说不清）
func TestResolveFsAccessRejectsBothLogicalAndPath(t *testing.T) {
	e := FsAccessEntry{ID: "mix", Logical: "system.hosts", Path: "/etc/hosts", Mode: FsModeRead}
	if _, err := resolveFsAccessPath(e, "linux"); err == nil {
		t.Fatal("logical 与 path 同时出现必须拒绝")
	}
}

// TestExpandFsVars 变量展开：未定义变量必须报错，不能静默留空
func TestExpandFsVars(t *testing.T) {
	oldHome := fsUserHomeDir
	defer func() { fsUserHomeDir = oldHome }()
	fsUserHomeDir = func() string { return "/home/tester" }

	got, err := expandFsVars("${USER_HOME}/.config/foo.ini", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/home/tester/.config/foo.ini" {
		t.Fatalf("变量展开错误: %s", got)
	}
	if _, err := expandFsVars("${NOT_DEFINED}/x", "linux"); err == nil {
		t.Fatal("未定义变量必须报错（静默留空会变成相对路径，绕过绝对路径校验）")
	}
	if _, err := expandFsVars("${USER_HOME", "linux"); err == nil {
		t.Fatal("未闭合变量必须报错")
	}
}

// TestLoadFsAccessRejectsDuplicateID id 是授权主键，重复会让授权产生歧义
func TestLoadFsAccessRejectsDuplicateID(t *testing.T) {
	dir := t.TempDir()
	data := `{"version":1,"entries":[{"id":"a","logical":"system.hosts","mode":"read"},{"id":"a","path":"/etc/b","mode":"read"}]}`
	if err := os.WriteFile(filepath.Join(dir, FsAccessFileName), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadFsAccess(dir); err == nil {
		t.Fatal("重复 id 必须报错")
	}
}

// TestLoadFsAccessMissingIsEmpty 无声明文件 = 无声明（不是错误，也不是"放行一切"）
func TestLoadFsAccessMissingIsEmpty(t *testing.T) {
	f, err := loadFsAccess(t.TempDir())
	if err != nil {
		t.Fatalf("缺省 fsaccess.json 不应报错: %v", err)
	}
	if len(f.Entries) != 0 {
		t.Fatalf("无声明文件应视为空声明，实际: %v", f.Entries)
	}
}

// TestLoadFsAccessRejectsIllegalMode 非法 mode 必须在加载期就挡住
func TestLoadFsAccessRejectsIllegalMode(t *testing.T) {
	e := FsAccessEntry{ID: "x", Logical: "system.hosts", Mode: "all"}
	if _, err := resolveFsAccessPath(e, "linux"); err == nil {
		t.Fatal("非法 mode 必须拒绝")
	}
}
