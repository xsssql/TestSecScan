//go:build windows

package netdiag

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// enableUdpConnReset 在 Windows 上重新启用 SIO_UDP_CONNRESET（2026-09-06）。
// 背景：Go 默认对 UDP socket 关闭该选项（避免误报 WSAECONNRESET），副作用是
// ICMP Port Unreachable 不再投递到 socket——向关闭端口发包只能等超时，
// 误判为 open|filtered（nmap -sU 能准确判 closed 正是因为启用了它）。
// 启用后，向关闭端口发包会收到 WSAECONNREFUSED，可准确判定 closed。
func enableUdpConnReset(conn *net.UDPConn) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		enable := uint32(1)
		var bytesReturned uint32
		_ = windows.WSAIoctl(windows.Handle(fd), windows.SIO_UDP_CONNRESET,
			(*byte)(unsafe.Pointer(&enable)), uint32(unsafe.Sizeof(enable)),
			nil, 0, &bytesReturned, nil, 0)
	})
}
