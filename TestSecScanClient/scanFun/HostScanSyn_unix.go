//go:build linux || darwin

package scanFun

// HostScanSyn_unix.go —— SYN raw socket 的 Unix 实现（Linux/macOS，2026-10-24）。
// AF_INET + SOCK_RAW + IPPROTO_TCP + IP_HDRINCL（自带 IP 头发送）；
// 需要 root / CAP_NET_RAW，权限不足时 openSynRawSocket 返回错误由上层回退 TCP。
// raw socket 收到的数据包含完整 IP 头（man 7 raw），与 parseTCPFromIP 的口径一致。

import (
	"syscall"

	"net"
)

// openSynRawSocket 创建带 IP_HDRINCL 的 TCP raw socket。
func openSynRawSocket() (int, error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW, syscall.IPPROTO_TCP)
	if err != nil {
		return 0, err
	}
	if err := syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_HDRINCL, 1); err != nil {
		_ = syscall.Close(fd)
		return 0, err
	}
	return fd, nil
}

// synSendTo 发送自带 IP 头的报文到目标。
func synSendTo(fd int, packet []byte, ip net.IP, port int) error {
	addr := &syscall.SockaddrInet4{Port: port}
	copy(addr.Addr[:], ip.To4())
	return syscall.Sendto(fd, packet, 0, addr)
}

// synRecvFrom 阻塞收一个包（fd 被关闭时返回错误，接收协程据此退出）。
func synRecvFrom(fd int, buf []byte) (int, error) {
	n, _, err := syscall.Recvfrom(fd, buf, 0)
	return n, err
}

// synCloseSocket 关闭 socket（幂等容忍二次关闭报错被忽略）。
func synCloseSocket(fd int) {
	_ = syscall.Close(fd)
}
