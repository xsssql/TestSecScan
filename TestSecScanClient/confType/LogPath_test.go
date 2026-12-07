package confType

// LogPath_test.go —— 日志文件名必须带组件标识（2026-09-21 新增）
//
// 背景：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个运行目录**下。本端与 AiAgent 的
// 系统日志历史上**完全同名**（log/system/system-<日期>.log），同目录时两个进程互相追加到
// 同一个文件，崩溃兜底（fd 2 重定向）也指向同一文件 → 日志混杂且无法判断来源。
//
// 本用例把"本端日志名必须带 scan- 前缀"钉死，防止后续重构静默退回无标识命名。
// 同时覆盖两处**必须同源**的路径：业务系统日志（writeSys）与崩溃兜底（CrashLog 的
// fd 2 重定向）都走 SysLogPath。

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSysLogPathCarriesComponentTag 系统日志落点：log/system/scan-system-<日期>.log
func TestSysLogPathCarriesComponentTag(t *testing.T) {
	path := SysLogPath()
	want := "scan-system-" + time.Now().Format("2006-01-02") + ".log"
	if got := filepath.Base(path); got != want {
		t.Fatalf("系统日志文件名应带组件标识，期望 %s，实际 %s", want, got)
	}
	if dir := filepath.Base(filepath.Dir(path)); dir != "system" {
		t.Fatalf("系统日志应落在 log/system/ 下，实际 %s", dir)
	}
}

// TestTaskLogPathCarriesComponentTag 任务日志落点（2026-09-23 目录化改版）：
//
//	log/task/<安全化 TaskID>/scan-task-<安全化 TaskID>[-<批次>].log
//
// 批次段来自 TaskRunBegin 的登记（未登记时不带后缀，兼容旧控制器）；
// 任务号按不可信输入处理，`/`、`\`、空格等必须被安全化，纯 `..` 兜底为 unknown，
// 任何输入都不得逃出 log/task/ 之外。
func TestTaskLogPathCarriesComponentTag(t *testing.T) {
	// ① 未登记批次：log/task/t-abc123/scan-task-t-abc123.log
	path := TaskLogPath("t-abc123")
	if got, want := filepath.Base(path), "scan-task-t-abc123.log"; got != want {
		t.Fatalf("任务日志文件名应带组件标识，期望 %s，实际 %s", want, got)
	}
	if dir := filepath.Base(filepath.Dir(path)); dir != "t-abc123" {
		t.Fatalf("任务日志应落在以任务号命名的目录下（log/task/<TaskID>/），实际 %s", dir)
	}
	if parent := filepath.Base(filepath.Dir(filepath.Dir(path))); parent != "task" {
		t.Fatalf("任务日志目录应位于 log/task/ 之下，实际 %s", parent)
	}

	// ② 登记批次后：文件名追加批次段，目录不变
	registerTaskBatch("t-batchcase", "20260923-150405-AbC123")
	path = TaskLogPath("t-batchcase")
	if got, want := filepath.Base(path), "scan-task-t-batchcase-20260923-150405-AbC123.log"; got != want {
		t.Fatalf("登记批次后文件名应带批次段，期望 %s，实际 %s", want, got)
	}
	if dir := filepath.Base(filepath.Dir(path)); dir != "t-batchcase" {
		t.Fatalf("带批次时任务日志目录应保持 log/task/<TaskID>/，实际 %s", dir)
	}

	// ③ 任务号按不可信输入安全化：`/`、空格变 `_`，纯 `..` 兜底为 unknown
	if dir := filepath.Base(filepath.Dir(TaskLogPath("../evil id"))); dir != ".._evil_id" {
		t.Fatalf("含非法字符的任务号应被安全化，期望 .._evil_id，实际 %s", dir)
	}
	if dir := filepath.Base(filepath.Dir(TaskLogPath(".."))); dir != "unknown" {
		t.Fatalf("纯点号任务号应兜底为 unknown，实际 %s", dir)
	}
	for _, id := range []string{"../../etc", "a/b/c", `..\..\x`, ".."} {
		if p := TaskLogPath(id); !strings.Contains(filepath.ToSlash(p), "/log/task/") {
			t.Fatalf("任务日志路径必须始终位于 log/task/ 之下（输入 %q），实际 %s", id, p)
		}
	}
}

// TestRestartChildLogPathCarriesComponentTag 自重启子进程日志落点：log/scan-restart-child.log
func TestRestartChildLogPathCarriesComponentTag(t *testing.T) {
	path := RestartChildLogPath()
	if got, want := filepath.Base(path), "scan-restart-child.log"; got != want {
		t.Fatalf("子进程日志文件名应带组件标识，期望 %s，实际 %s", want, got)
	}
}

// TestPocRootDirCarriesComponentTag POC 根目录必须与控制器 poc/ 分离。
//
// 为什么单独钉这一条：本端与控制器的 POC 子树结构完全同名（poc/cn/yaml/、poc/wasm/、
// poc/pathScanTemplate/…）。同目录部署时本端的删除类操作（DelPathScanDir）会连带删掉
// 控制器的内置目录扫描字典，故本端一律落在 scan-poc/ 下。
func TestPocRootDirCarriesComponentTag(t *testing.T) {
	root := PocRootDir()
	if got, want := filepath.Base(root), "scan-poc"; got != want {
		t.Fatalf("POC 根目录应带组件标识，期望 %s，实际 %s", want, got)
	}
	// yaml POC 目录必须在新的根之下（防止有人只改了 PocRootDir 而漏改 PocYamlDir）
	yamlDir := PocYamlDir()
	if !strings.HasPrefix(filepath.ToSlash(yamlDir), filepath.ToSlash(root)+"/") {
		t.Fatalf("yaml POC 目录 %s 必须位于 %s 之下", yamlDir, root)
	}
}
