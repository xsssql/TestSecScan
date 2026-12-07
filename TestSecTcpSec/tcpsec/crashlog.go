package tcpsec

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ============================================================================
// 崩溃兜底：把进程 stderr 重定向到日志文件（2026-09-21 新增）
// ============================================================================
// 为什么必须动 fd 2：Go 里**任意协程**未捕获的 panic 会由运行时直接把崩溃现场
// （panic 值 + 全部 goroutine 栈）写到 stderr（fd 2），然后退出进程。
// 这种崩溃**绕过了业务日志设施**（日志是队列+缓冲写的，崩溃时排队的日志可能永远不落盘），
// 于是"程序崩溃了但日志里什么都没有"。
//
// 把 fd 2 指向当天的 system 日志文件后：
//   - 运行时打印的崩溃现场会直接落进该文件（这是唯一可靠、且与业务日志同一处的兜底）；
//   - 本函数用 O_APPEND 打开，与业务日志的写入句柄可以共存（OS 保证追加不互相覆盖）。
//
// 各端只需在 main 启动早期调用一次，并**保留返回的 file**（句柄被 GC 关闭就失效了）。
// ============================================================================

var (
	stderrFileMu sync.Mutex
	stderrFile   *os.File // 保持句柄存活，进程生命周期内不关闭
)

// WriteToCrashLog 同步写入崩溃兜底日志文件（不走任何队列/缓冲）。
//
// 用途：写入"兜底已就绪""进程启动"这类**必须立刻落盘**的标记。
// 注意 Windows 与 Unix 的差别：dup2/SetStdHandle 改的是**操作系统层**的 fd 2，
// 而 Go 的 os.Stderr 是启动时缓存的句柄——在 Windows 上它仍指向原控制台，
// 所以这类标记不能写 os.Stderr，必须写这里返回的文件句柄。
func WriteToCrashLog(line string) error {
	stderrFileMu.Lock()
	defer stderrFileMu.Unlock()
	if stderrFile == nil {
		return fmt.Errorf("crash log not installed")
	}
	_, err := stderrFile.WriteString(line)
	return err
}

// RedirectStderrToFile 把本进程 stderr 重定向到 path（追加创建，父目录自动建）。
//
// 返回的 error 非 nil 时调用方应继续运行（只是失去崩溃兜底），不要因此退出。
func RedirectStderrToFile(path string) error {
	if path == "" {
		return fmt.Errorf("crash log path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if err := redirectStderr(f); err != nil {
		_ = f.Close()
		return err
	}
	stderrFileMu.Lock()
	old := stderrFile
	stderrFile = f // 句柄必须留着：被回收关闭后 fd 2 就失效了
	stderrFileMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	return nil
}
