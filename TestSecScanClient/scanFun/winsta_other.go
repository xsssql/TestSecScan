//go:build !windows

package scanFun

// AttachConsoleOutput 非 Windows 平台无需处理（无 exec.Cmd NUL 重定向问题）。
func AttachConsoleOutput() {}

// PrintWindowStationInfo 非 Windows 平台无窗口站/桌面概念，空实现。
func PrintWindowStationInfo() {}
