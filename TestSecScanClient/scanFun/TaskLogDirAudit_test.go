package scanFun

import (
	"os"
	"path/filepath"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestTaskLogDirNamesAndRemove 任务日志目录清单与删除（2026-11-12）：
// ① 只列 log/task 下的一级**目录**（文件/过短名字不列），升序；
// ② RemoveTaskLogDir 删除指定任务目录、其它目录不动、重复调用幂等。
//
// 目录隔离：与 MitmRootCert_test 同款——chdir 到临时目录（开发态 GetDIr 走仓库布局时
// 也以工作目录为根），用完恢复。
func TestTaskLogDirNamesAndRemove(t *testing.T) {
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	taskRoot := filepath.Join(root, "log", "task")
	for _, id := range []string{"t-aaaa1111", "t-bbbb2222"} {
		if err := os.MkdirAll(filepath.Join(taskRoot, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(taskRoot, id, "scan-task-x.log"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 干扰项：文件（不是目录）、名字过短
	if err := os.WriteFile(filepath.Join(taskRoot, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(taskRoot, "abc"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := conf.TaskLogDirNames()
	want := []string{"t-aaaa1111", "t-bbbb2222"}
	if len(got) != len(want) {
		t.Fatalf("应只列 2 个任务目录，实际 %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("应升序且过滤干扰项，实际 %v", got)
		}
	}

	if err := conf.RemoveTaskLogDir("t-aaaa1111"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(taskRoot, "t-aaaa1111")); !os.IsNotExist(err) {
		t.Fatal("目标目录应已删除")
	}
	if _, err := os.Stat(filepath.Join(taskRoot, "t-bbbb2222")); err != nil {
		t.Fatal("其它任务目录不得被误删")
	}
	// 幂等 + 空值安全
	if err := conf.RemoveTaskLogDir("t-aaaa1111"); err != nil {
		t.Fatalf("重复删除应幂等: %v", err)
	}
	if err := conf.RemoveTaskLogDir(""); err != nil {
		t.Fatalf("空 TaskIde 应直接返回 nil: %v", err)
	}
}
