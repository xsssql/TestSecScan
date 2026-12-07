//go:build linux

package scanFun

// HostArp_linux_test.go —— Linux ARP 报文层单测（2026-10-28）。
// 只测纯函数（ARP 请求帧构造 / 应答识别），不发真实报文——raw socket 行为依赖 root 权限与网络环境。

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestARPHTONS(t *testing.T) {
	if got := arpHTONS(0x0806); got != 0x0608 {
		t.Fatalf("htons(0x0806) 应为 0x0608，实际 %#x", got)
	}
}

func TestBuildARPRequestStructure(t *testing.T) {
	srcMAC, err := net.ParseMAC("00:11:22:33:44:55")
	if err != nil {
		t.Fatal(err)
	}
	srcIP := net.IPv4(192, 168, 1, 10)
	dstIP := net.IPv4(192, 168, 1, 1)
	frame := buildARPRequest(srcMAC, srcIP, dstIP)

	if len(frame) != 14+28 {
		t.Fatalf("帧长应为 42，实际 %d", len(frame))
	}
	for i := 0; i < 6; i++ {
		if frame[i] != 0xff {
			t.Fatalf("目的 MAC 应为广播，实际 % x", frame[:6])
		}
	}
	if binary.BigEndian.Uint16(frame[12:14]) != etherTypeARP {
		t.Fatalf("EtherType 应为 ARP(0x0806)，实际 %#x", binary.BigEndian.Uint16(frame[12:14]))
	}
	arp := frame[14:]
	if binary.BigEndian.Uint16(arp[0:2]) != arpHardwareTypeEthernet {
		t.Fatalf("硬件类型应为 Ethernet，实际 %d", binary.BigEndian.Uint16(arp[0:2]))
	}
	if binary.BigEndian.Uint16(arp[2:4]) != etherTypeIPv4 {
		t.Fatalf("协议类型应为 IPv4，实际 %#x", binary.BigEndian.Uint16(arp[2:4]))
	}
	if arp[4] != 6 || arp[5] != 4 {
		t.Fatalf("hlen/plen 应为 6/4，实际 %d/%d", arp[4], arp[5])
	}
	if binary.BigEndian.Uint16(arp[6:8]) != arpOpRequest {
		t.Fatalf("操作码应为 request，实际 %d", binary.BigEndian.Uint16(arp[6:8]))
	}
	if net.HardwareAddr(arp[8:14]).String() != srcMAC.String() {
		t.Fatalf("发送方 MAC 错误: % x", arp[8:14])
	}
	if !net.IP(arp[14:18]).Equal(srcIP.To4()) || !net.IP(arp[24:28]).Equal(dstIP.To4()) {
		t.Fatalf("ARP 源/目标 IP 错误: %v -> %v", arp[14:18], arp[24:28])
	}
}

func TestARPReplyFrom(t *testing.T) {
	targetMAC, _ := net.ParseMAC("aa:bb:cc:dd:ee:ff")
	target := net.IPv4(10, 0, 0, 5)
	local := net.IPv4(10, 0, 0, 1)

	reply := buildARPRequest(targetMAC, target, local) // 复用构造器，改成 reply
	arp := reply[14:]
	binary.BigEndian.PutUint16(arp[6:8], arpOpReply)

	if !arpReplyFrom(reply, target) {
		t.Fatal("目标 IP 的 ARP 应答应识别成功")
	}
	if arpReplyFrom(reply, net.IPv4(10, 0, 0, 6)) {
		t.Fatal("非目标 IP 的应答不应识别成功")
	}
	// 请求帧（oper=1）不是应答
	req := buildARPRequest(targetMAC, target, local)
	if arpReplyFrom(req, target) {
		t.Fatal("ARP 请求帧不应被当作应答")
	}
	// 全零发送方 MAC（伪造帧）不应识别
	zero := buildARPRequest(targetMAC, target, local)
	binary.BigEndian.PutUint16(zero[14+6:14+8], arpOpReply)
	for i := 14 + 8; i < 14+14; i++ {
		zero[i] = 0
	}
	if arpReplyFrom(zero, target) {
		t.Fatal("发送方 MAC 全零的帧不应识别为有效应答")
	}
}
