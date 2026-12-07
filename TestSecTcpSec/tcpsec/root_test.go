package tcpsec

// root_test.go —— ResolveRoot 优先级链单测（2026-10-03 新增；2026-11-15 补开发态/打包态分链用例）
//
// 测试布局全部用 t.TempDir() 现搭现拆，不依赖仓库真实目录、不污染真实配置。
// 注意：go test 的 exe 在系统临时目录（go-buildXXX、.test 后缀）→ 天然走"开发态"分链；
// 打包态形态用 exePathHook/buildArtHook 注入模拟（单测无法伪造 os.Executable）。
// 可写性回退（withWritableFallback → os.UserConfigDir）会写真实用户目录，不做端到端断言，
// 仅验证 dirWritable 本身。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustMkdir(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatalf("建目录失败 %s: %v", p, err)
		}
	}
}

// unsetTssRoot 恢复型地清掉 TSS_ROOT（t.Setenv 只能设值不能清空）。
func unsetTssRoot(t *testing.T) {
	t.Helper()
	old, had := os.LookupEnv("TSS_ROOT")
	_ = os.Unsetenv("TSS_ROOT")
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("TSS_ROOT", old)
		} else {
			_ = os.Unsetenv("TSS_ROOT")
		}
	})
}

// 1) TSS_ROOT 显式覆盖：根下有 Controller/ → 本端目录 = <根>/Controller
func TestResolveRoot_TssRootRepoLayout(t *testing.T) {
	root := t.TempDir()
	end := filepath.Join(root, "Controller")
	mustMkdir(t, end, filepath.Join(end, "CtlConfig"))

	t.Setenv("TSS_ROOT", root)
	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != end {
		t.Fatalf("EndDir = %q, 期望 %q", info.EndDir, end)
	}
	if info.Root != root {
		t.Fatalf("Root = %q, 期望 %q", info.Root, root)
	}
	if !strings.Contains(info.How, "TSS_ROOT") {
		t.Fatalf("How 未体现判定依据: %q", info.How)
	}
}

// 2) TSS_ROOT 指向"光杆目录"（单端被单独拷走的合法布局）→ 该目录即本端目录
func TestResolveRoot_TssRootBareDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TSS_ROOT", root)

	info := ResolveRoot(EndScanNode, "ScanConfig")
	if info.EndDir != root {
		t.Fatalf("EndDir = %q, 期望 %q", info.EndDir, root)
	}
}

// 3) 打包态/模块态：本端配置目录与 CWD 同目录 → exe/CWD 所在目录即本端目录
func TestResolveRoot_ConfigBesideCwd(t *testing.T) {
	unsetTssRoot(t)
	end := filepath.Join(t.TempDir(), "Controller")
	mustMkdir(t, end, filepath.Join(end, "CtlConfig"))
	t.Chdir(end)

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != end {
		t.Fatalf("EndDir = %q, 期望 %q", info.EndDir, end)
	}
	if filepath.Dir(info.EndDir) != info.Root {
		t.Fatalf("Root = %q 应为 EndDir 的父目录", info.Root)
	}
}

// 4) 开发态兜底：向上找 go.work → 仓库布局（IDE/go run 场景，exe 在临时目录找不到配置）
func TestResolveRoot_RepoMarker(t *testing.T) {
	unsetTssRoot(t)
	repo := t.TempDir()
	mod := filepath.Join(repo, "TestSecController")
	mustMkdir(t, mod, filepath.Join(mod, "CtlConfig"), filepath.Join(mod, "dispatch"))
	if err := os.WriteFile(filepath.Join(repo, "go.work"), []byte("go 1.26.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(mod, "dispatch"))

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != mod {
		t.Fatalf("EndDir = %q, 期望 %q", info.EndDir, mod)
	}
	if !strings.Contains(info.How, "go.work") {
		t.Fatalf("How 未体现仓库标记依据: %q", info.How)
	}
}

// 5) 最终兜底：什么标记都找不到 → CWD（旧行为）
func TestResolveRoot_CwdFallback(t *testing.T) {
	unsetTssRoot(t)
	cwd := t.TempDir()
	t.Chdir(cwd)

	info := ResolveRoot(EndAiAgent, "AiConfig")

	if info.EndDir != cwd {
		t.Fatalf("EndDir = %q, 期望 %q", info.EndDir, cwd)
	}
	if !strings.Contains(info.How, "当前工作目录") {
		t.Fatalf("How 未体现 CWD 兜底依据: %q", info.How)
	}
}

// 6) EndDirIn：在给定根下找**另一端**的目录（分布式部署时另一端可能不在本机）
func TestEndDirIn(t *testing.T) {
	root := t.TempDir()
	scan := filepath.Join(root, "ScanNode")
	mustMkdir(t, scan)

	if got := EndDirIn(root, EndScanNode); got != scan {
		t.Fatalf("EndDirIn(ScanNode) = %q, 期望 %q", got, scan)
	}
	if got := EndDirIn(root, EndController); got != "" {
		t.Fatalf("不存在的端应返回空串, 得到 %q", got)
	}
}

// 7) dirWritable：临时目录可写；不存在的路径不可写
func TestDirWritable(t *testing.T) {
	if !dirWritable(t.TempDir()) {
		t.Fatal("临时目录应可写")
	}
	if dirWritable(filepath.Join(t.TempDir(), "not-exist")) {
		t.Fatal("不存在的路径应判定为不可写")
	}
}

// hookExe 注入伪造的 exe 路径与产物判定，测试结束后恢复。
// isArtifact=false 模拟"打包态 exe"，true 模拟"IDE/Go 工具链构建产物"。
func hookExe(t *testing.T, exePath string, isArtifact bool) {
	t.Helper()
	exePathHook = func() string { return exePath }
	buildArtHook = func(string) bool { return isArtifact }
	t.Cleanup(func() { exePathHook = nil; buildArtHook = nil })
}

// 8) 【2026-11-15 事故回归】开发态：exe 旁边残留历史运行生成的空白 CtlConfig，
//    工作目录是正确的本端目录 → 必须用工作目录，绝不被残留锁死。
//    （旧逻辑"exe 目录优先"曾把每次 GoLand 运行锁进临时目录的空白配置：
//    数据库回落空 SQLite、全局 POC 0 个 ⇒ GUI 模版/SCA/CVE 列表全空）
func TestResolveRoot_DevArtifactIgnoresResidueBesideExe(t *testing.T) {
	unsetTssRoot(t)
	tmpExeDir := t.TempDir() // 模拟 GoLand 临时目录（exe 同目录残留配置）
	mustMkdir(t, filepath.Join(tmpExeDir, "CtlConfig"))
	end := filepath.Join(t.TempDir(), "TestSecController") // 模拟真实模块目录
	mustMkdir(t, end, filepath.Join(end, "CtlConfig"))
	hookExe(t, filepath.Join(tmpExeDir, "___1go_build_TestSecController.exe"), true)
	t.Chdir(end)

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != end {
		t.Fatalf("EndDir = %q, 期望工作目录 %q（exe 目录残留不得接管）", info.EndDir, end)
	}
	if !strings.Contains(info.How, "开发态") {
		t.Fatalf("How 未体现开发态依据: %q", info.How)
	}
}

// 9) 开发态：工作目录=仓库根（无配置目录）+ exe 目录有残留 → 走仓库布局
func TestResolveRoot_DevArtifactRepoCwdWithResidue(t *testing.T) {
	unsetTssRoot(t)
	tmpExeDir := t.TempDir()
	mustMkdir(t, filepath.Join(tmpExeDir, "CtlConfig"))
	repo := t.TempDir()
	mod := filepath.Join(repo, "TestSecController")
	mustMkdir(t, mod, filepath.Join(mod, "CtlConfig"))
	if err := os.WriteFile(filepath.Join(repo, "go.work"), []byte("go 1.26.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hookExe(t, filepath.Join(tmpExeDir, "___2scan.exe"), true)
	t.Chdir(repo)

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != mod {
		t.Fatalf("EndDir = %q, 期望仓库布局 %q", info.EndDir, mod)
	}
}

// 10) 打包态：从别处启动 exe（CWD 无配置、无仓库标记）→ 用 exe 所在目录
func TestResolveRoot_PackagedFallsToExeDir(t *testing.T) {
	unsetTssRoot(t)
	cwd := t.TempDir()                          // 启动目录（无配置）
	deploy := filepath.Join(t.TempDir(), "Controller")
	mustMkdir(t, deploy, filepath.Join(deploy, "CtlConfig"))
	hookExe(t, filepath.Join(deploy, "TestSecController.exe"), false)
	t.Chdir(cwd)

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != deploy {
		t.Fatalf("EndDir = %q, 期望 exe 所在目录 %q", info.EndDir, deploy)
	}
}

// 11) 打包态歧义场景：CWD 与 exe 目录旁都有配置目录 → 按用户口径工作目录优先
func TestResolveRoot_PackagedCwdWinsOverExeDir(t *testing.T) {
	unsetTssRoot(t)
	cwdDeploy := filepath.Join(t.TempDir(), "Controller")
	mustMkdir(t, cwdDeploy, filepath.Join(cwdDeploy, "CtlConfig"))
	exeDeploy := filepath.Join(t.TempDir(), "Controller")
	mustMkdir(t, exeDeploy, filepath.Join(exeDeploy, "CtlConfig"))
	hookExe(t, filepath.Join(exeDeploy, "TestSecController.exe"), false)
	t.Chdir(cwdDeploy)

	info := ResolveRoot(EndController, "CtlConfig")

	if info.EndDir != cwdDeploy {
		t.Fatalf("EndDir = %q, 期望工作目录 %q", info.EndDir, cwdDeploy)
	}
}
