//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// Unix（Linux / macOS）：只用标准库。进程存活判定走 kill(pid, 0)，
// 这是 POSIX 上最轻量的探活方式（信号 0 不做任何事，仅执行权限检查）。

// processAlive 判断进程是否仍在运行。
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	// EPERM 说明进程存在但当前用户无权操作 → 仍算存活
	return errors.Is(err, syscall.EPERM)
}

// killProcess 强制结束进程。
func killProcess(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		return fmt.Errorf("kill %d 失败：%w", pid, err)
	}
	return nil
}

// stopProcess 按进程名停止（同机部署的 Go 三端）。
func stopProcess(name string) error {
	out, err := exec.Command("pkill", "-f", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("pkill -f %s 失败：%v（%s）", name, err, string(out))
	}
	return nil
}

// startDetached 以分离方式启动程序（更新器退出后子进程继续存活）。
// Setsid 让新进程脱离当前会话，避免父进程退出时被连带终止。
func startDetached(exe, dir string, args []string) error {
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("可执行文件不存在：%s", exe)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}
