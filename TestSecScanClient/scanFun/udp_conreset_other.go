//go:build !windows

package scanFun

import "net"

// enableUdpConnReset 非 Windows：Linux/macOS 的已连接 UDP socket 默认即投递
// ICMP Port Unreachable（读返回 ECONNREFUSED），无需处理。
func enableUdpConnReset(_ *net.UDPConn) {}
