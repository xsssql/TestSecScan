//go:build !windows

package scanFun

import (
	"fmt"

	"github.com/shirou/gopsutil/v3/mem"
)

// getMemoryInfo 获取计算机内存（非 Windows 平台：gopsutil/mem 跨平台实现）。
// 返回 "总内存 GB / 可用内存 GB" 文本，失败返回 "null"。
func getMemoryInfo() string {
	v, err := mem.VirtualMemory()
	if err != nil || v == nil {
		return "null"
	}
	totalMemoryGB := float64(v.Total) / (1024 * 1024 * 1024)
	availMemoryGB := float64(v.Available) / (1024 * 1024 * 1024)
	return fmt.Sprintf("%.2f GB /%.2f GB", totalMemoryGB, availMemoryGB)
}
