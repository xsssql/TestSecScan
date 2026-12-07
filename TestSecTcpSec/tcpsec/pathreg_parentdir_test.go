package tcpsec

// pathreg_parentdir_test.go —— 注册表**父目录必须被创建**（2026-10-04 新增）
//
// ## 复现的实机 bug
//
// `RegistryPath` 正常返回 `<UserConfigDir>/TestSecScan/paths.json`（机器级共享），而
// `writeRegistryDoc` 原先只 `os.MkdirAll(安装根)`，注册表文件的父目录从不创建 →
// 全新机器 / headless（没有 GUI 先跑一遍去建目录）上写入以 ENOENT 失败，而调用方只记
// DEBUG 日志 → 三端静默不上报路径，控制器"预共享令牌零操作"失效，只能手工写令牌。
//
// 实机日志（2026-10-04 多机联调，Linux 节点）：
//
//	TcpSec.Client-22 open /root/.config/TestSecScan/paths.json.tmp: no such file or directory
//
// 本用例刻意**不设** TSS_REGISTRY（既有 pathreg_test.go 都设它把注册表指到已存在的临时目录，
// 正好绕过了这个 bug），改把 UserConfigDir 指到一个"存在但没有 TestSecScan 子目录"的位置。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegisterEndCreatesRegistryParentDir(t *testing.T) {
	base := t.TempDir()
	// 关掉 TSS_REGISTRY 覆盖，并让 os.UserConfigDir 落在 base 下（base 里刻意不建 TestSecScan）
	t.Setenv("TSS_REGISTRY", "")
	t.Setenv("AppData", base)         // Windows
	t.Setenv("XDG_CONFIG_HOME", base) // Linux
	t.Setenv("HOME", base)            // macOS（UserConfigDir 返回 $HOME/Library/Application Support）

	if _, err := os.UserConfigDir(); err != nil {
		t.Skipf("本机拿不到 UserConfigDir（%v），该用例不适用", err)
	}

	root := t.TempDir()
	endDir := filepath.Join(root, "ScanNode")
	if err := os.MkdirAll(filepath.Join(endDir, "ScanConfig"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg := RegistryPath(root)
	if _, err := os.Stat(filepath.Dir(reg)); err == nil {
		t.Fatalf("前置条件不成立：注册表父目录已存在（%s），本用例无法复现 bug", filepath.Dir(reg))
	}

	cfgPath := filepath.Join(endDir, "ScanConfig", "ScanConfig.yaml")
	if err := RegisterEnd(root, EndScanNode, endDir, cfgPath, "uuid-parentdir"); err != nil {
		t.Fatalf("RegisterEnd 失败: %v", err)
	}

	raw, err := os.ReadFile(reg)
	if err != nil {
		t.Fatalf("注册表应被写出到 %s，实际读取失败: %v（父目录没建 = 实机三端静默不上报路径）", reg, err)
	}
	if len(raw) == 0 {
		t.Fatalf("注册表内容为空: %s", reg)
	}
	entries := ReadRegistry(root)
	if len(entries) != 1 || entries[0].EndDir != endDir {
		t.Fatalf("应读到 1 条本端条目且 EndDir=%s，实际 %+v", endDir, entries)
	}
}
