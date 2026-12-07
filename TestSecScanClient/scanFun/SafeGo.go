package scanFun

import (
	"fmt"
	"runtime/debug"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// safeGo 启动一个"单会话 / 单连接"级别的协程：协程内 panic 只结束该协程并记录日志，
// 不会带走整个扫描节点进程。
//
// 为什么必须这样：Go 里 goroutine 内未捕获的 panic 会直接终止整个进程。此前 shared 代理
// 的双向转发两个协程都 close 同一个 channel，第二个方向结束时 panic，节点整个退出
// （现场见 CLAUDE.md 3.243）。凡是我们自己为"一条连接 / 一个会话 / 一个数据流"起的协程，
// 都应该用 safeGo 而不是裸 `go func()`。
//
// label 是定位用的 ASCII 标签（哪个环节、哪个会话），不是面向用户的文案；
// 文案由语言键 scan.SafeGo-01 提供。
func safeGo(label string, fn func()) {
	go func() {
		defer recoverPanic(label)
		fn()
	}()
}

// safeGoLoop 用于**常驻循环**（任务调度、超时清理）：panic 后记录日志、隔一会自动重启该循环。
//
// 为什么不直接用 safeGo：常驻循环被隔离后如果只是"安静地退出"，节点会变成"活着但不再干活"
// 的僵尸（调度循环死了就再也拿不到任务，比直接崩更难发现）。这里与既有的 ClientCmdWorker
// 自我复活保持同一思路：记日志 + 间隔重启。
// fn 正常返回（循环按停止条件退出）时不再重启。
func safeGoLoop(label string, fn func()) {
	go func() {
		for {
			if !runOnce(label, fn) {
				return
			}
			time.Sleep(5 * time.Second)
		}
	}()
}

// runOnce 执行一次 fn，返回是否发生了 panic（已记录日志）。
func runOnce(label string, fn func()) (panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			logPanic(label, r)
		}
	}()
	fn()
	return false
}

// recoverPanic 供 defer 直接使用：捕获并记录 panic（含堆栈）。
//
// 它放在最外层 defer，因此调用方自己的 defer（关连接、通知等待者等）会先正常执行完，
// 保证 panic 之后资源照样释放、等待者照样被唤醒，不会留下卡死的会话。
func recoverPanic(label string) {
	if r := recover(); r != nil {
		logPanic(label, r)
	}
}

func logPanic(label string, r any) {
	_ = conf.LogError(conf.LogOption{LangKey: "scan.SafeGo-01"}, "",
		label, fmt.Sprintf("%v", r), string(debug.Stack()))
}
