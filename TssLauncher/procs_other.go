//go:build !windows

// 非 Windows 平台：spawn 时 Setpgid 让子进程自成进程组，杀树 = kill(-pgid)。
package main

import (
	"os/exec"
	"syscall"
)

func setSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killTree(pid int) {
	// 进程已死时 kill 报 ESRCH，属正常路径，忽略
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

// messageBox 非 Windows 占位：本工具实际只在 Windows 使用。
func messageBox(title, text string) {}
