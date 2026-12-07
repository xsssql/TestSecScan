package scanFun

import (
	"fmt"
	"github.com/shirou/gopsutil/v3/cpu"
	"time"
)

// GetSystemCPUUsageText 获取整个系统CPU使用率（百分比文本）
// 成功: "23.45%"
// 失败: "null"
func GetSystemCPUUsageText() string {
	percentages, err := cpu.Percent(time.Second, false)
	if err != nil || len(percentages) == 0 {
		return "null"
	}
	return fmt.Sprintf("%.2f%%", percentages[0])
}
