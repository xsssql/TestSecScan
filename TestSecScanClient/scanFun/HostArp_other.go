//go:build !windows && !linux && !darwin

package scanFun

// HostArp_other.go —— 其他平台的 ARP 存活探测占位（2026-10-28）。
// 发布构建只覆盖 windows/linux/darwin；其余平台明确返回不支持，上层回退 ping 结论。

import (
	"net"
	"time"
)

func arpProbePlatformSupported() error { return errArpUnsupported }

func arpProbeOnce(ip net.IP, wait time.Duration) (bool, error) { return false, errArpUnsupported }
