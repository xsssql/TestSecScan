//go:build windows

package aiFun

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32Probe   = syscall.NewLazyDLL("user32.dll")
	kernel32Probe = syscall.NewLazyDLL("kernel32.dll")

	procGetThreadDesktop        = user32Probe.NewProc("GetThreadDesktop")
	procGetProcessWindowStation = user32Probe.NewProc("GetProcessWindowStation")
	procGetUserObjectInfo       = user32Probe.NewProc("GetUserObjectInformationW")
	procGetConsoleWindow        = kernel32Probe.NewProc("GetConsoleWindow")
	procSetConsoleOutputCP      = kernel32Probe.NewProc("SetConsoleOutputCP")
	procSetConsoleCP            = kernel32Probe.NewProc("SetConsoleCP")
)

// AttachConsoleOutput 若本进程拥有控制台窗口（重启子进程 CREATE_NEW_CONSOLE 场景），
// 把 stdout/stderr 重新挂载到该控制台，并把控制台代码页统一为 UTF-8。
// 背景（2026-09-06，与扫描节点一致）：
//  1. Go 的 exec.Cmd 会把未显式指定的标准流指向 NUL 设备——重启拉起的子进程虽有自己的
//     控制台窗口，但所有输出都进了 NUL（窗口空白）；这里用 CONOUT$ 重新打开控制台输出
//     句柄并替换 os.Stdout/os.Stderr；
//  2. Windows 新控制台默认使用系统 OEM 代码页（中文系统=GBK/936），UTF-8 中文/日文/韩文
//     日志会乱码——显式 SetConsoleOutputCP(65001)，与程序 UTF-8 字符串及日志文件一致。
func AttachConsoleOutput() {
	h, _, _ := procGetConsoleWindow.Call()
	if h == 0 {
		return // 无控制台（服务/分离场景），保持 exec.Cmd 的文件重定向
	}
	procSetConsoleOutputCP.Call(65001) // CP_UTF8：多语言（中/英/日/韩）日志在控制台正确显示
	procSetConsoleCP.Call(65001)
	name, err := windows.UTF16PtrFromString("CONOUT$")
	if err != nil {
		return
	}
	conout, err := windows.CreateFile(name, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil || conout == windows.InvalidHandle {
		return
	}
	os.Stdout = os.NewFile(uintptr(conout), "conout")
	os.Stderr = os.NewFile(uintptr(conout), "conerr")
}

// PrintWindowStationInfo 打印本进程的会话/窗口站/桌面（2026-09-06 新增，与扫描节点一致）。
// 用途：重启拉起的子进程若在任务管理器里不可见，此日志（stdout → AiConfig/restart-child.log）
// 可直接判定其所在窗口站/桌面——Task Manager 只枚举交互桌面（WinSta0\Default）上的进程。
func PrintWindowStationInfo() {
	pid := windows.GetCurrentProcessId()
	var sid uint32
	if err := windows.ProcessIdToSessionId(pid, &sid); err == nil {
		fmt.Printf("[AiAgent] pid=%d session=%d\n", pid, sid)
	} else {
		fmt.Printf("[AiAgent] pid=%d session=?\n", pid)
	}
	ws, _, _ := procGetProcessWindowStation.Call()
	desk, _, _ := procGetThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	fmt.Printf("[AiAgent] windowStation=%s desktop=%s\n", objName(ws), objName(desk))
}

// objName 读取窗口站/桌面对象的名称（UOI_NAME）
func objName(h uintptr) string {
	if h == 0 {
		return "?"
	}
	buf := make([]byte, 256)
	n := uint32(0)
	r, _, _ := procGetUserObjectInfo.Call(h, 2 /*UOI_NAME*/, uintptr(unsafe.Pointer(&buf[0])), 256, uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "?"
	}
	return string(buf[:n])
}
