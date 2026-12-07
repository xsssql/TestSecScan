//go:build linux

package scanFun

// HostArp_linux.go —— ARP 存活探测的 Linux 实现（2026-10-28）。
//
// AF_PACKET + SOCK_RAW 手写以太网 ARP 请求（广播），监听同网卡上的 ARP 应答。
// 需要 root / CAP_NET_RAW；权限不足时 arpProbePlatformSupported 返回错误，上层回退 ping。
// 只处理 Ethernet + IPv4（ARP 的常规形态）；目标必须在出口网卡的同网段（上层已判定）。

import (
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

const (
	arpHardwareTypeEthernet = 1
	arpOpRequest            = 1
	arpOpReply              = 2
	etherTypeIPv4           = 0x0800
	etherTypeARP            = 0x0806
)

func arpHTONS(v uint16) uint16 { return v<<8 | v>>8 }

func arpProbePlatformSupported() error {
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW, int(arpHTONS(etherTypeARP)))
	if err != nil {
		return fmt.Errorf("创建 AF_PACKET 套接字失败（ARP 探测需 root/CAP_NET_RAW）: %w", err)
	}
	_ = unix.Close(fd)
	return nil
}

// arpProbeOnce 发一次广播 ARP 请求并等待目标应答；wait 为收包窗口。
func arpProbeOnce(ip net.IP, wait time.Duration) (bool, error) {
	v4 := ip.To4()
	if v4 == nil {
		return false, errArpNotLocal
	}
	iface, srcIP := arpEgressIface(v4)
	if iface == nil || len(iface.HardwareAddr) < 6 {
		return false, errArpNotLocal
	}

	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW, int(arpHTONS(etherTypeARP)))
	if err != nil {
		return false, err
	}
	defer func() { _ = unix.Close(fd) }()

	bind := &unix.SockaddrLinklayer{Protocol: arpHTONS(etherTypeARP), Ifindex: iface.Index}
	if err := unix.Bind(fd, bind); err != nil {
		return false, err
	}
	tv := unix.NsecToTimeval(int64(wait))
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv)

	frame := buildARPRequest(iface.HardwareAddr, srcIP, v4)
	dst := &unix.SockaddrLinklayer{
		Protocol: arpHTONS(etherTypeARP),
		Ifindex:  iface.Index,
		Halen:    6,
		Addr:     [8]uint8{0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	}
	if err := unix.Sendto(fd, frame, 0, dst); err != nil {
		return false, err
	}

	deadline := time.Now().Add(wait)
	buf := make([]byte, 2048)
	for {
		n, _, err := unix.Recvfrom(fd, buf, 0)
		if err != nil {
			if err == unix.EAGAIN || err == unix.EWOULDBLOCK || err == unix.EINTR {
				if time.Now().After(deadline) {
					return false, nil
				}
				continue
			}
			return false, err
		}
		if arpReplyFrom(buf[:n], v4) {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
	}
}

// arpEgressIface 找与目标同网段的已启用物理网卡及其 IPv4 源地址。
func arpEgressIface(dst net.IP) (*net.Interface, net.IP) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	for i := range ifaces {
		ifi := ifaces[i]
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		if len(ifi.HardwareAddr) < 6 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipnet.IP.To4()
			if v4 == nil {
				continue
			}
			if ipnet.Contains(dst) {
				ifc := ifi // 拷贝，避免返回循环变量地址
				return &ifc, v4
			}
		}
	}
	return nil, nil
}

// buildARPRequest 构造以太网广播帧（14B Ethernet + 28B ARP）。
func buildARPRequest(srcMAC net.HardwareAddr, srcIP, dstIP net.IP) []byte {
	frame := make([]byte, 14+28)
	for i := 0; i < 6; i++ {
		frame[i] = 0xff // 目的 MAC = 广播
	}
	copy(frame[6:12], srcMAC)
	binary.BigEndian.PutUint16(frame[12:14], etherTypeARP)

	arp := frame[14:]
	binary.BigEndian.PutUint16(arp[0:2], arpHardwareTypeEthernet)
	binary.BigEndian.PutUint16(arp[2:4], etherTypeIPv4)
	arp[4] = 6 // hlen
	arp[5] = 4 // plen
	binary.BigEndian.PutUint16(arp[6:8], arpOpRequest)
	copy(arp[8:14], srcMAC) // sha
	copy(arp[14:18], srcIP) // spa
	// tha（18:24）留零：未知目标 MAC
	copy(arp[24:28], dstIP) // tpa
	return frame
}

// arpReplyFrom 判断帧是否为来自目标（或声明目标为被询问方）的 ARP 应答。
func arpReplyFrom(frame []byte, target net.IP) bool {
	if len(frame) < 14+28 {
		return false
	}
	if binary.BigEndian.Uint16(frame[12:14]) != etherTypeARP {
		return false
	}
	arp := frame[14:]
	if binary.BigEndian.Uint16(arp[6:8]) != arpOpReply {
		return false
	}
	for _, b := range arp[8:14] { // 发送方 MAC 非全零
		if b != 0 {
			return net.IP(arp[14:18]).Equal(target) || net.IP(arp[24:28]).Equal(target)
		}
	}
	return false
}
