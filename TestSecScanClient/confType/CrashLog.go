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
// 分两层，缺一不可：
//  1. SetupCrashLog：把进程 stderr（fd 2）重定向到当天的 system 日志文件。
//     Go 运行时对**任意协程**里未捕获的 panic 都是直接写 fd 2 再退出——这条输出绕过了
//     业务日志的队列/缓冲，不重定向就会"程序崩了但日志里什么都没有"。
//  2. RecoverCrash：main 协程的兜底 recover，把 panic 值 + 堆栈按统一格式写进日志、
//     刷盘后再以非 0 退出码结束（让守护/运维能看出这是崩溃退出，而不是正常结束）。
//
// 日志里以 [CRASH][NODE] 开头，便于与控制器（CTL）、AiAgent（AI）区分。
const crashTag = "NODE"

// SetupCrashLog 安装崩溃兜底，必须在 main 早期调用（日志目录会自动创建）。
// 落点：独立的崩溃日志文件（confType.CrashLogPath，`scan-crash-<日期>.log`，2026-09-25 起
// 不再与业务系统日志共用文件——崩溃现场与运行日志分离，且可随日志收集单独下发）。
func SetupCrashLog() {
	path := CrashLogPath()
	if err := tcpsec.RedirectStderrToFile(path); err != nil {
		// 兜底失败不影响主流程，但要留下痕迹
		LogWarn(LogOption{LangKey: "scan.main-03"}, "", crashTag, path, err)
		return
	}
	// 同步直写 stderr（此刻 fd 2 已指向该日志文件）：这条标记必须**立刻落盘**——
	// 走日志队列的话，崩溃发生在队列刷盘之前就看不到它了，而那正是本兜底要解决的问题
	// 同步写日志文件句柄：这条标记必须**立刻落盘**（走日志队列的话，崩溃发生在刷盘之前就看不到它）。
	// 注意 Windows：dup2/SetStdHandle 改的是操作系统层 fd 2，Go 的 os.Stderr 仍是原控制台句柄，
	// 所以这里不能写 os.Stderr，必须写 tcpsec 持有的文件句柄。
	_ = tcpsec.WriteToCrashLog(fmt.Sprintf("%s [CRASH][%s] %s\n",
		time.Now().Format("2006-01-02 15:04:05.000"), crashTag,
		fmt.Sprintf(LangStr("scan.main-02", "崩溃兜底已就绪：stderr 已重定向到崩溃日志（pid=%d path=%s）"), os.Getpid(), path)))
}

// RecoverCrash 供 main 里 `defer RecoverCrash()` 使用。
func RecoverCrash() {
	r := recover()
	if r == nil {
		return
	}
	_ = LogError(LogOption{LangKey: "scan.main-01"}, "",
		crashTag, fmt.Sprintf("%v", r), string(debug.Stack()))
	ShutdownLog() // 崩溃前尽量把队列里的日志刷盘
	os.Exit(2)    // 非 0：区别于正常退出
}
