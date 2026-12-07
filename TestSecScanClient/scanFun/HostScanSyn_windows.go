//go:build windows

package scanFun

// HostScanSyn_windows.go —— SYN raw socket 的 Windows 实现（2026-10-24）。
//
// Windows 自 XP SP2 起在系统层**禁止 raw socket 发送 TCP 报文**（即使以管理员运行，
// sendto 也会被拒或静默丢弃），纯 Go 且无 Npcap/驱动的前提下无法发 SYN。
// 因此 openSynRawSocket 直接返回明确错误；上层 RunHostScan 检测到不可用后
// 自动回退 TCP Connect 全连接扫描并在任务日志说明原因 —— 不依赖任何外部工具。

import (
	"errors"
	"net"
)

var errSynUnsupportedWindows = errors.New("Windows 系统限制：raw socket 禁止发送 TCP 报文（XP SP2 起），纯 Go SYN 扫描不可用")

// openSynRawSocket Windows 下不可用（系统级限制，非权限问题）。
func openSynRawSocket() (int, error) {
	return 0, errSynUnsupportedWindows
}

// synSendTo / synRecvFrom / synCloseSocket 仅为满足平台接口编译；Windows 路径
// 在 openSynRawSocket 即失败，以下函数不会被调用。

func synSendTo(fd int, packet []byte, ip net.IP, port int) error {
	return errSynUnsupportedWindows
}

func synRecvFrom(fd int, buf []byte) (int, error) {
	return 0, errSynUnsupportedWindows
}

func synCloseSocket(fd int) {}
