package wasmApp

// toolEnvDetect_test.go —— 外部工具环境自动探测 + 显式优先合并的护栏（2026-10-19）
//
// 语义（与 GUI「外部工具环境」两个输入框一致）：
//   - 用户填了 → 用用户填的；
//   - 留空/清空 → 用本机自动探测值，外部工具照样跑得起来，不需要用户手敲路径。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirHasExecutable(t *testing.T) {
	empty := t.TempDir()
	if dirHasExecutable(empty, javaExeNames) {
		t.Fatal("空目录不应判定为含 java")
	}

	// 只有同名**目录**不算命中（某些解压残留会留下同名目录，拿来当 java 目录会直接跑不起来）
	onlyDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(onlyDir, "java.exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if dirHasExecutable(onlyDir, javaExeNames) {
		t.Fatal("同名子目录不算可执行文件")
	}

	// 放一个真正的文件（内容无所谓，只看是否是普通文件）
	withExe := t.TempDir()
	if err := os.WriteFile(filepath.Join(withExe, "java.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !dirHasExecutable(withExe, javaExeNames) {
		t.Fatal("目录内有 java.exe 应判定命中")
	}
}

func TestEffectiveToolEnvExplicitWins(t *testing.T) {
	orig := Manager.ToolEnv()
	t.Cleanup(func() { Manager.SetToolEnv(orig) })

	// 显式配置了 python：必须原样生效（哪怕本机探测到别的）
	explicit := filepath.Join(t.TempDir(), "py")
	Manager.SetToolEnv(&ToolEnv{PythonPath: explicit})
	got := Manager.EffectiveToolEnv()
	if got.PythonPath != explicit {
		t.Fatalf("显式 python 路径应生效，期望 %q 实际 %q", explicit, got.PythonPath)
	}

	// 清空显式配置（用户把输入框清空并保存）：python 不再等于刚才那个值 ——
	// 要么回退到本机探测值，要么为空（本机未安装），但绝不能还留着旧值
	Manager.SetToolEnv(&ToolEnv{})
	after := Manager.EffectiveToolEnv()
	if after.PythonPath == got.PythonPath && after.PythonPath != "" {
		t.Fatalf("清空后不应继续沿用旧值 %q", after.PythonPath)
	}
	if after.PythonPath != DetectedToolEnv().PythonPath {
		t.Fatalf("清空后应回退到自动探测值 %q，实际 %q", DetectedToolEnv().PythonPath, after.PythonPath)
	}
}

func TestDetectedToolEnvIsStable(t *testing.T) {
	// 进程内只探测一次：同样的调用必须给出同样的结果（注册可能重复触发）
	a := DetectedToolEnv()
	b := DetectedToolEnv()
	if a != b {
		t.Fatalf("探测结果应缓存稳定: %+v vs %+v", a, b)
	}
	// 探测到的目录必须真的含可执行文件（不做"猜一个不存在的路径"）
	if a.JavaPath != "" && !dirHasExecutable(a.JavaPath, javaExeNames) {
		t.Fatalf("探测到的 java 目录 %q 里没有 java 可执行文件", a.JavaPath)
	}
	if a.PythonPath != "" && !dirHasExecutable(a.PythonPath, pythonExeNames) {
		t.Fatalf("探测到的 python 目录 %q 里没有 python 可执行文件", a.PythonPath)
	}
}
