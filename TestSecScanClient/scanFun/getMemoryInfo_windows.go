//go:build windows

package scanFun

import (
	"fmt"
	"syscall"
	"unsafe"
)

// getMemoryInfo 获取计算机内存（Windows 平台：kernel32 GlobalMemoryStatusEx）。
// 返回 "总内存 GB / 可用内存 GB" 文本，失败返回 "null"。
func getMemoryInfo() string {
	// 定义 MEMORYSTATUSEX 结构体
	type MEMORYSTATUSEX struct {
		Length               uint32
		MemoryLoad           uint32
		TotalPhys            uint64
		AvailPhys            uint64
		TotalPageFile        uint64
		AvailPageFile        uint64
		TotalVirtual         uint64
		AvailVirtual         uint64
		AvailExtendedVirtual uint64 // 保留字段
	}

	// 初始化结构体
	var memStatus MEMORYSTATUSEX
	memStatus.Length = uint32(unsafe.Sizeof(memStatus))

	// 加载 GlobalMemoryStatusEx 函数
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx := kernel32.NewProc("GlobalMemoryStatusEx")

	// 调用 Windows API 获取内存信息
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memStatus)))
	if ret == 0 {
		return "null"
	}

	// 转换为 GB，保留两位小数
	totalMemoryGB := float64(memStatus.TotalPhys) / (1024 * 1024 * 1024)
	availMemoryGB := float64(memStatus.AvailPhys) / (1024 * 1024 * 1024)

	// 返回总内存和可用内存，单位为 GB，保留 2 位小数
	return fmt.Sprintf("%.2f GB /%.2f GB", totalMemoryGB, availMemoryGB)
}
