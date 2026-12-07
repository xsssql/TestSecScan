//go:build windows

package selfpush

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// spawn_windows.go —— Windows 下把新进程"脱离"出去
//
// 关键：父进程马上就要 os.Exit(0)，子进程必须能独立存活。三堆 flag 的含义：
//
//	DETACHED_PROCESS        (0x8)        不继承父进程控制台（否则父进程的控制台一关子进程就收到 CTRL_CLOSE）
//	CREATE_NEW_PROCESS_GROUP(0x200)      独立进程组，避免父进程组的 Ctrl+C 波及
//	CREATE_BREAKAWAY_FROM_JOB(0x1000000) 脱离父进程所在作业对象（Job Object）
//	CREATE_NO_WINDOW        (0x8000000)  不要新开黑窗（服务化部署时尤其重要）
//
// 为什么**先试"脱离作业对象"再降级**：当父进程处在一个不允许 breakaway 的作业对象里
// （GoLand/IDE 启动、部分任务计划配置）时，带 CREATE_BREAKAWAY_FROM_JOB 的 CreateProcess
// 会直接失败。这个降级顺序与既有实现一致（本工作区 scanFun/restartProc_windows.go 踩过）。
const (
	flagDetachedProcess  = 0x00000008
	flagNewProcessGroup  = 0x00000200
	flagNoWindow         = 0x08000000
	flagBreakawayFromJob = 0x01000000
)

// SpawnDetached 拉起 exe 并把 stdio 重定向到 logPath（打开失败则丢弃输出）。
func SpawnDetached(exe string, args []string, logPath string) error {
	attempts := []uint32{
		flagDetachedProcess | flagNewProcessGroup | flagNoWindow | flagBreakawayFromJob,
		flagDetachedProcess | flagNewProcessGroup | flagNoWindow,
	}
	var lastErr error
	for _, flags := range attempts {
		cmd := exec.Command(exe, args...)
		cmd.Dir = filepath.Dir(exe)
		if logPath != "" {
			if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
				cmd.Stdout, cmd.Stderr = f, f
				// f 不在这里 Close：Start 之后子进程持有自己的副本，
				// 但父进程这份句柄要等本进程退出才释放 —— 显式关闭会更快（父进程马上就走，影响很小）
				defer f.Close()
			}
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := cmd.Start(); err == nil {
			// 不 Wait：子进程要独立存活，Wait 会把它绑在本进程的生命周期上
			return nil
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("无法拉起新进程 %s: %w", exe, lastErr)
}
