// termproc_windows.go —— 终端 shell 的启动标志（仅 Windows）。
package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// setTermProcAttr hidden=true 时不给 shell 分配可见控制台窗口。
// ★不带任何标志启动时，控制台程序子进程会挤进启动器自己的控制台/新开窗口并抢焦点；
// 带标志若被安全软件拦截（Start 成功但进程秒退），startSession 会自动退回不带标志重试。
func setTermProcAttr(cmd *exec.Cmd, hidden bool) {
	if !hidden {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
}
