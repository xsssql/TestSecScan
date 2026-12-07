package confType

import (
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"github.com/TestSecTcpSec/tcpsec"
)

// 崩溃兜底（2026-09-21 新增）
//
// AiAgent 本来就有 stdout/stderr 的**管道分流**（installStdStreamTee → 控制台 + 系统日志），
// 但那条路是"管道 + 队列"：进程因 panic 退出时，分流协程与日志写盘协程都可能来不及跑完，
// 崩溃现场仍有丢的可能。这里再补一层**直接把 fd 2 指向日志文件**的兜底：
// Go 运行时打印未捕获 panic（含全部 goroutine 栈）时是直接写 fd 2 的，指到文件就一定落盘。
// 分流器保持不动（控制台照旧能看到实时输出）。
//
// 日志里以 [CRASH][AI] 开头，便于与控制器（CTL）、扫描节点（NODE）区分。
const crashTag = "AI"

// SetupCrashLog 安装崩溃兜底，必须在 main 早期、InitLogFiles 之后调用。
func SetupCrashLog() {
	path := CrashLogPath()
	if err := tcpsec.RedirectStderrToFile(path); err != nil {
		LogWarn(LogOption{LangKey: "ai.crash-03"}, "", crashTag, path, err)
		return
	}
	// 同步直写 stderr（此刻 fd 2 已指向该日志文件）：这条标记必须**立刻落盘**——
	// 走日志队列的话，崩溃发生在队列刷盘之前就看不到它了，而那正是本兜底要解决的问题
	// 同步写日志文件句柄：这条标记必须**立刻落盘**（走日志队列的话，崩溃发生在刷盘之前就看不到它）。
	// 注意 Windows：dup2/SetStdHandle 改的是操作系统层 fd 2，Go 的 os.Stderr 仍是原控制台句柄，
	// 所以这里不能写 os.Stderr，必须写 tcpsec 持有的文件句柄。
	_ = tcpsec.WriteToCrashLog(fmt.Sprintf("%s [CRASH][%s] %s\n",
		time.Now().Format("2006-01-02 15:04:05.000"), crashTag,
		fmt.Sprintf(LangStr("ai.crash-02", "崩溃兜底已就绪：stderr 已重定向到 system 日志（pid=%d path=%s）"), os.Getpid(), path)))
}

// RecoverCrash 供 main 里 `defer RecoverCrash()` 使用。
func RecoverCrash() {
	r := recover()
	if r == nil {
		return
	}
	_ = LogError(LogOption{LangKey: "ai.crash-01"}, "",
		crashTag, fmt.Sprintf("%v", r), string(debug.Stack()))
	ShutdownLogFiles() // 崩溃前尽量把队列里的日志刷盘
	os.Exit(2)         // 非 0：区别于正常退出
}
