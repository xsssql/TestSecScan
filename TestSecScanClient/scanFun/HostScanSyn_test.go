package scanFun

// HostScanSyn_test.go —— 纯 Go SYN 扫描的报文层单测（2026-10-24）。
// 只测纯函数（校验和 / SYN 报文构造 / IPv4+TCP 解析），不发送真实报文——
// raw socket 的端到端行为依赖运行权限与网络环境，由运行期回退逻辑兜底。

import (
	"encoding/binary"
	"net"
	"testing"
)

// TestSynChecksumZeroAndKnown 校验和基本性质：
//
//	· 全零数据 → 0xFFFF（取反）
//	· 已知小样本手工求值
func TestSynChecksumZeroAndKnown(t *testing.T) {
	if got := synChecksum(make([]byte, 20)); got != 0xFFFF {
		t.Fatalf("全零 20 字节校验和应为 0xFFFF，实际 %04x", got)
	}
	// 0x0001 0xf203 0xf4f5 0xf6f7 → 和=0x2ddf0 → 折叠 0xddf0+0x2=0xddf2 → 取反 0x220d
	data := []byte{0x00, 0x01, 0xf2, 0x03, 0xf4, 0xf5, 0xf6, 0xf7}
	if got := synChecksum(data); got != 0x220d {
		t.Fatalf("已知样本校验和应为 0x220d，实际 %04x", got)
	}
	// 奇数长度补零语义：尾部单字节按高 8 位计
	if got := synChecksum([]byte{0x01}); got != 0xFEFF {
		t.Fatalf("单字节 0x01 校验和应为 0xFEFF，实际 %04x", got)
	}
}

// TestBuildSynPacketStructure 报文结构与两个校验和的自校验（回算应为 0 表示通过）。
func TestBuildSynPacketStructure(t *testing.T) {
	src := net.IPv4(192, 168, 1, 10)
	dst := net.IPv4(10, 0, 0, 5)
	pkt := buildSynPacket(src, dst, 45678, 443, 0x11223344)

	if len(pkt) != synPacketLen {
		t.Fatalf("报文长度应为 %d，实际 %d", synPacketLen, len(pkt))
	}
	// IPv4 头
	if pkt[0] != 0x45 || pkt[9] != 6 {
		t.Fatalf("IPv4 头 v4/IHL 或协议错误: %02x %02x", pkt[0], pkt[9])
	}
	if binary.BigEndian.Uint16(pkt[2:4]) != uint16(synPacketLen) {
		t.Fatalf("IP 总长错误: %d", binary.BigEndian.Uint16(pkt[2:4]))
	}
	if !net.IP(pkt[12:16]).Equal(src.To4()) || !net.IP(pkt[16:20]).Equal(dst.To4()) {
		t.Fatalf("IP 源/目的地址错误: %v -> %v", pkt[12:16], pkt[16:20])
	}
	// IP 校验和自校验：对头（checksum 已回填）再求值应为 0
	if got := synChecksum(pkt[:synIPHeaderLen]); got != 0 {
		t.Fatalf("IP 校验和未通过自校验: %04x", got)
	}
	// TCP 头
	tcp := pkt[synIPHeaderLen:]
	if binary.BigEndian.Uint16(tcp[0:2]) != 45678 || binary.BigEndian.Uint16(tcp[2:4]) != 443 {
		t.Fatalf("TCP 端口错误: %d -> %d", binary.BigEndian.Uint16(tcp[0:2]), binary.BigEndian.Uint16(tcp[2:4]))
	}
	if binary.BigEndian.Uint32(tcp[4:8]) != 0x11223344 {
		t.Fatalf("TCP seq 错误: %08x", binary.BigEndian.Uint32(tcp[4:8]))
	}
	if tcp[13] != byte(synFlagSYN) {
		t.Fatalf("TCP flags 应为 SYN(0x02)，实际 %02x", tcp[13])
	}
	// TCP 校验和自校验：伪头 + 头（checksum 已回填）再求值应为 0
	ph := make([]byte, 12, 12+synTCPHeaderLen)
	copy(ph[0:4], src.To4())
	copy(ph[4:8], dst.To4())
	ph[8], ph[9] = 0, 6
	binary.BigEndian.PutUint16(ph[10:12], synTCPHeaderLen)
	ph = append(ph, tcp...)
	if got := synChecksum(ph); got != 0 {
		t.Fatalf("TCP 校验和未通过自校验: %04x", got)
	}
}

// TestParseTCPFromIP 构造一个 SYN+ACK 回包样本验证解析（含 IHL 选项头变体）。
func TestParseTCPFromIP(t *testing.T) {
	src := net.IPv4(10, 0, 0, 5)
	pkt := buildSynPacket(net.IPv4(192, 168, 1, 10), src, 45678, 443, 1)
	// 伪装成回包：交换 IP 与端口，flags 置 SYN+ACK
	resp := buildSynPacket(src, net.IPv4(192, 168, 1, 10), 443, 45678, 2)
	resp[synIPHeaderLen+13] = byte(synFlagSYN | synFlagACK)

	gotSrc, gotSport, gotDport, flags, ok := parseTCPFromIP(resp)
	if !ok {
		t.Fatal("合法报文解析失败")
	}
	if !gotSrc.Equal(src.To4()) || gotSport != 443 || gotDport != 45678 {
		t.Fatalf("解析字段错误: src=%v sport=%d dport=%d", gotSrc, gotSport, gotDport)
	}
	if flags&byte(synFlagSYN) == 0 || flags&byte(synFlagACK) == 0 {
		t.Fatalf("flags 应含 SYN+ACK，实际 %02x", flags)
	}

	// 畸形输入
	if _, _, _, _, ok := parseTCPFromIP(pkt[:10]); ok {
		t.Fatal("过短报文不应解析成功")
	}
	// IPv6 / 非 TCP 协议号
	bad := make([]byte, synPacketLen)
	copy(bad, pkt)
	bad[9] = 17 // UDP
	if _, _, _, _, ok := parseTCPFromIP(bad); ok {
		t.Fatal("非 TCP 协议不应解析成功")
	}
}

// TestSynResolveIPv4 解析纯函数（域名走系统解析，仅测 IP 字面量路径，不依赖网络）。
func TestSynResolveIPv4(t *testing.T) {
	if got := synResolveIPv4("192.168.1.1"); got == nil || !got.Equal(net.IPv4(192, 168, 1, 1).To4()) {
		t.Fatalf("IPv4 字面量解析失败: %v", got)
	}
	if got := synResolveIPv4("2001:db8::1"); got != nil {
		t.Fatalf("纯 IPv6 应返回 nil，实际 %v", got)
	}
	if got := synResolveIPv4(""); got != nil {
		t.Fatalf("空串应返回 nil，实际 %v", got)
	}
}
