//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Windows 上不引第三方依赖（本工程刻意只用标准库），进程存活/结束都走系统自带的
// tasklist / taskkill —— 它们随 Windows 一起提供，行为稳定且无需管理员权限做查询。

// processAlive 判断进程是否仍在运行。
func processAlive(pid int) bool {
	out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV").Output()
	if err != nil {
		// 查询失败时按"已退出"处理：宁可继续升级，也不要因为查不到而卡死
		return false
	}
	return tasklistHasPID(string(out), pid)
}

// tasklistHasPID 解析 tasklist CSV 输出，判断其中是否出现该 PID（独立函数便于单测）。
func tasklistHasPID(output string, pid int) bool {
	want := `"` + strconv.Itoa(pid) + `"`
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "INFO:") {
			continue
		}
		// CSV 形如 "进程名","PID","会话名","序号","内存"
		for _, field := range strings.Split(line, ",") {
			if strings.TrimSpace(field) == want {
				return true
			}
		}
	}
	return false
}

// killProcess 强制结束进程。
func killProcess(pid int) error {
	out, err := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/F").CombinedOutput()
	if err != nil {
		return fmt.Errorf("taskkill 失败：%v（%s）", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// stopProcess 按进程名停止（同机部署的 Go 三端）。
func stopProcess(name string) error {
	out, err := exec.Command("taskkill", "/IM", name, "/F").CombinedOutput()
	if err != nil {
		return fmt.Errorf("taskkill /IM %s 失败：%v（%s）", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// startDetached 以分离方式启动程序（更新器退出后子进程继续存活）。
//
// 用 `cmd /c start "" "<exe>"` 而不是直接 exec：start 会把新进程从当前控制台/进程组里摘出去，
// 配合 DETACHED_PROCESS + HideWindow 可以避免出现一个一闪而过的黑窗口。
func startDetached(exe, dir string, args []string) error {
	cmdArgs := append([]string{"/c", "start", "", exe}, args...)
	cmd := exec.Command("cmd", cmdArgs...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x00000008, // DETACHED_PROCESS
	}
	return cmd.Start()
}
