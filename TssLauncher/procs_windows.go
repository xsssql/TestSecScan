//go:build windows

// Windows 进程控制：杀进程树用 taskkill /T /F（exec.Process.Kill 只杀父进程，
// Electron / cmd /c 链上的孙进程会全部漏掉变孤儿）。
//
// ★2026-12-19 实测（本机）：给子进程加 SysProcAttr{HideWindow:true,
// CreationFlags:CREATE_NO_WINDOW} 会被 EDR 拦截——exec.Start 本身成功，
// 但子进程立刻以退出码 5（ACCESS_DENIED）死掉；去掉这两个标志一切正常。
// 因此这里刻意不加任何 CreationFlags，代价是 cmd 转发类组件可能闪一下黑框，
// 属可接受的取舍：能跑 > 不闪框。
package main

import (
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

func setSysProcAttr(_ *exec.Cmd) {}

func killTree(pid int) {
	_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run() // 进程已死时 taskkill 报错，属正常路径
}

// messageBox 系统级弹窗：windowsgui 无控制台，致命错误必须可见（logFatal 调用）。
func messageBox(title, text string) {
	u32 := syscall.NewLazyDLL("user32.dll")
	mb := u32.NewProc("MessageBoxW")
	tp, _ := syscall.UTF16PtrFromString(title)
	tx, _ := syscall.UTF16PtrFromString(text)
	mb.Call(0, uintptr(unsafe.Pointer(tx)), uintptr(unsafe.Pointer(tp)), 0x10) // MB_ICONERROR
}
