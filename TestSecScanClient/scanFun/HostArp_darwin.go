//go:build darwin

package scanFun

// HostArp_darwin.go —— ARP 存活探测的 macOS 实现（2026-10-28）。
//
// macOS 没有 AF_PACKET（BPF 设备需要额外驱动/权限，代码量与收益不成比例），
// 这里复用系统 arping 命令：`arping -c 1 -w <秒> <ip>`，退出码 0 = 收到 ARP 应答。
// 未安装 arping 时 arpProbePlatformSupported 返回错误，上层回退 ping 结论。

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"time"
)

func arpProbePlatformSupported() error {
	if _, err := exec.LookPath("arping"); err != nil {
		return fmt.Errorf("未找到 arping 命令（macOS 可用 brew 安装 iputils/arping）: %w", err)
	}
	return nil
}

func arpProbeOnce(ip net.IP, wait time.Duration) (bool, error) {
	bin, err := exec.LookPath("arping")
	if err != nil {
		return false, err
	}
	secs := int(wait / time.Second)
	if secs < 1 {
		secs = 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait+time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, bin, "-c", "1", "-w", strconv.Itoa(secs), ip.String()).Run(); err != nil {
		return false, nil // 无应答/命令非零退出：按本轮未响应处理
	}
	return true, nil
}
