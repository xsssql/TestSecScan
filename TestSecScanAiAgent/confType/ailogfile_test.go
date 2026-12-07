package confType

// ============================================================================
// ailogfile_test.go —— AiAgent 文件日志（2026-09-15 新增）
// ============================================================================
// 覆盖三层：
//   1. 纯函数（文件名安全化 / 行格式）—— 与文件系统无关，确定性断言；
//   2. 落盘端到端 —— 临时目录真实初始化、真实写文件，验证
//      aiagent-system-<日期>.log 与 aiagent-task-<TaskID>.log 的**落点与隔离**（这是本次需求的核心）；
//   3. 关闭后的安全性 —— 未初始化/已关闭时写日志必须 no-op 而不是 panic 或丢进程。
//
// 注意：**不接管 stdout**（stdStreamTeeEnabled=false），否则会替换整个测试进程的标准输出。
// ============================================================================

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSanitizeTaskIde 任务号做文件名安全化：路径分隔符/上行目录必须被消除。
// 任务号来自控制器下发（非用户输入），但仍按不可信处理——一旦能写出 `log/` 就是目录穿越。
func TestSanitizeTaskIde(t *testing.T) {
	cases := []struct{ in, want string }{
		{"task-abc123", "task-abc123"},
		{"aitask-fce08037-b8d0-4187", "aitask-fce08037-b8d0-4187"},
		{"../../etc/passwd", ".._.._etc_passwd"},
		{"a/b\\c", "a_b_c"},
		{"a b:c*d", "a_b_c_d"},
		{"..", "unknown"},
		{".", "unknown"},
		{"", "unknown"},
	}
	for _, c := range cases {
		if got := sanitizeTaskIde(c.in); got != c.want {
			t.Fatalf("sanitizeTaskIde(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

// TestFormatLogLine 行格式：前缀 [时间戳] + 文本 + 恰好一个换行（不缺不重）
func TestFormatLogLine(t *testing.T) {
	ts := time.Date(2026, 9, 15, 10, 20, 30, 400*int(time.Millisecond), time.Local)
	got := formatLogLine(logEvent{text: "hello\n", ts: ts})
	want := "[2026-09-15 10:20:30.400] hello\n"
	if got != want {
		t.Fatalf("formatLogLine = %q，期望 %q", got, want)
	}
	// 缺换行的文本应被补上（否则两条日志会连成一行）
	if got := formatLogLine(logEvent{text: "no-newline", ts: ts}); !strings.HasSuffix(got, "\n") || strings.Count(got, "\n") != 1 {
		t.Fatalf("缺换行的文本应补一个换行，实际 %q", got)
	}
}

// TestFileLogSinkWritesSystemAndTask 落盘端到端：
// 系统日志走 aiagent-system-<日期>.log、任务日志走 aiagent-task-<TaskID>.log，且**互不串味**。
func TestFileLogSinkWritesSystemAndTask(t *testing.T) {
	tmp := t.TempDir()
	origBase := logBaseDir
	logBaseDir = func() string { return tmp }
	defer func() { logBaseDir = origBase }()

	origTee := stdStreamTeeEnabled
	stdStreamTeeEnabled = false // 关键：不接管测试进程的 stdout
	defer func() { stdStreamTeeEnabled = origTee }()

	resetLogFilesForTest()
	defer resetLogFilesForTest()
	InitLogFiles()
	if !logFileReady.Load() {
		t.Fatal("文件日志应已就绪")
	}

	// 写三类内容：系统行、任务 A 行、任务 A 的关键行、任务 B 行
	sysLogText("[AiAgent] 系统行-注册\n")
	AiTaskLogf("task-A", "任务A-详细行")
	AiTaskLogKeyf("task-A", "任务A-关键行")
	AiTaskLogKeyf("task-B", "任务B-关键行")

	sysPath := filepath.Join(tmp, "system", "aiagent-system-"+time.Now().Format("2006-01-02")+".log")
	sysTxt := waitFileContains(t, sysPath, "系统行-注册")
	if !strings.Contains(sysTxt, "系统行-注册") {
		t.Fatalf("系统日志缺内容:\n%s", sysTxt)
	}
	// 系统日志应带时间戳前缀（与另外两端的行格式对齐）
	if !strings.Contains(sysTxt, "] [AiAgent] 系统行-注册") {
		t.Fatalf("系统日志行格式应为 `[时间] 文本`:\n%s", sysTxt)
	}

	taskA := waitFileContains(t, filepath.Join(tmp, "task", "task-A", "aiagent-task-task-A.log"), "任务A-关键行")
	if !strings.Contains(taskA, "任务A-详细行") {
		t.Fatalf("任务 A 日志应含详细行:\n%s", taskA)
	}
	if strings.Contains(taskA, "任务B") {
		t.Fatalf("任务日志必须按 TaskID 隔离，A 的文件里出现了 B 的内容:\n%s", taskA)
	}

	taskB := waitFileContains(t, filepath.Join(tmp, "task", "task-B", "aiagent-task-task-B.log"), "任务B-关键行")
	if strings.Contains(taskB, "任务A") {
		t.Fatalf("任务日志必须按 TaskID 隔离，B 的文件里出现了 A 的内容:\n%s", taskB)
	}
}

// TestTaskLogWithoutTaskIdeFallsBackToSystem 无任务号时退化为系统日志（不丢内容）
func TestTaskLogWithoutTaskIdeFallsBackToSystem(t *testing.T) {
	tmp := t.TempDir()
	origBase := logBaseDir
	logBaseDir = func() string { return tmp }
	defer func() { logBaseDir = origBase }()
	origTee := stdStreamTeeEnabled
	stdStreamTeeEnabled = false
	defer func() { stdStreamTeeEnabled = origTee }()

	InitLogFiles()
	defer ShutdownLogFiles()

	taskLogText("", "无任务号的日志\n")

	sysPath := filepath.Join(tmp, "system", "aiagent-system-"+time.Now().Format("2006-01-02")+".log")
	if !strings.Contains(waitFileContains(t, sysPath, "无任务号的日志"), "无任务号的日志") {
		t.Fatal("无任务号应退化写入系统日志")
	}
	// 不应产生 aiagent-task-unknown.log 之类的怪文件（空任务号安全化为 unknown，
	// 2026-09-23 目录化后其落点在 task/unknown/ 下）
	if _, err := os.Stat(filepath.Join(tmp, "task", "unknown", "aiagent-task-unknown.log")); err == nil {
		t.Fatal("不应创建 task/unknown/aiagent-task-unknown.log")
	}
}

// TestFileLogWritesAreSafeWhenNotInitialized 未初始化时写入必须安全（no-op，不 panic）。
// 早启动阶段（InitLogFiles 之前）与单测直接调用都会走到这里。
func TestFileLogWritesAreSafeWhenNotInitialized(t *testing.T) {
	if logFileReady.Load() {
		t.Skip("本用例要求文件日志未就绪（同进程内已被其它用例初始化）")
	}
	if got := sysLogText("x\n"); got != "x\n" {
		t.Fatalf("未初始化时 sysLogText 应原样返回，实际 %q", got)
	}
	taskLogText("task-x", "y\n") // 不得 panic
}

// TestLogFileNamesCarryComponentTag 回归：日志文件名必须带组件标识（2026-09-21）。
//
// 为什么单独立一条：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个运行目录**下，三端历史上
// 都用 system-<日期>.log（AiAgent 与扫描节点更是完全同名），同目录时两个进程互相追加到同一个
// 文件，崩溃兜底的 fd 2 重定向也指向同一文件 → 日志混杂且无法判断来源。本用例把"名字里必须有
// aiagent- 前缀"钉死，防止后续重构静默退回无标识命名。
func TestLogFileNamesCarryComponentTag(t *testing.T) {
	tmp := t.TempDir()
	origBase := logBaseDir
	logBaseDir = func() string { return tmp }
	defer func() { logBaseDir = origBase }()

	sysPath := SystemLogPath()
	wantSys := "aiagent-system-" + time.Now().Format("2006-01-02") + ".log"
	if filepath.Base(sysPath) != wantSys {
		t.Fatalf("系统日志文件名应带组件标识，期望 %s，实际 %s", wantSys, filepath.Base(sysPath))
	}
	if dir := filepath.Base(filepath.Dir(sysPath)); dir != "system" {
		t.Fatalf("系统日志应落在 log/system/ 下，实际 %s", dir)
	}

	path := taskLogFilePath("task-A")
	if got := filepath.Base(path); got != "aiagent-task-task-A.log" {
		t.Fatalf("任务日志文件名应带组件标识，期望 aiagent-task-task-A.log，实际 %s", got)
	}
	// 2026-09-23 目录化：必须落在 task/<TaskID>/ 下（以任务号建目录、按批次分文件）
	if dir := filepath.Base(filepath.Dir(path)); dir != "task-A" {
		t.Fatalf("任务日志应落在以任务号命名的目录下（task/<TaskID>/），实际 %s", dir)
	}
	if parent := filepath.Base(filepath.Dir(filepath.Dir(path))); parent != "task" {
		t.Fatalf("任务日志目录应位于 task/ 之下，实际 %s", parent)
	}
	// 登记批次后：文件名追加批次段（未登记时不带后缀，兼容旧控制器）
	registerTaskBatch("task-batchcase", "20260923-150405-AbC123")
	if got := filepath.Base(taskLogFilePath("task-batchcase")); got != "aiagent-task-task-batchcase-20260923-150405-AbC123.log" {
		t.Fatalf("登记批次后文件名应带批次段，期望 aiagent-task-task-batchcase-20260923-150405-AbC123.log，实际 %s", got)
	}
	// 安全化仍在生效：任务号里的路径分隔符不得进入文件名
	if got := filepath.Base(taskLogFilePath("../../etc/passwd")); strings.ContainsAny(got, `/\`) {
		t.Fatalf("任务日志文件名不得含路径分隔符，实际 %s", got)
	}
}

// waitFileContains 轮询等待文件出现并包含关键字（writer 是异步 goroutine，需要等待落盘）。
func waitFileContains(t *testing.T, path, want string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(b), want) {
			return string(b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("等待文件 %s 超时（读取失败: %v）", path, err)
	}
	t.Fatalf("等待文件 %s 出现内容 %q 超时，实际内容:\n%s", path, want, string(b))
	return ""
}
