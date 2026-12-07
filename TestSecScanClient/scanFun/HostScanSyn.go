package scanFun

// ============================================================================
// HostScanSyn.go —— 纯 Go 实现的 TCP SYN 半开扫描（2026-10-24，替代 nmap 透传）
//
// 背景：SYN 扫描第一版经系统 nmap -sS 透传实现，但用户环境普遍没有安装 nmap，
// 现改为 **Go 原生原始套接字（raw socket）实现**，零外部依赖：
//   · 手写 IPv4 + TCP SYN 报文（含 IP 头校验和 / TCP 伪头校验和）；
//   · 同一 raw socket 发送（IP_HDRINCL）并接收回包，收到 SYN+ACK 即开放端口；
//     收到 RST 视为 closed（不进结果），超时无响应视为 filtered；
//   · 半开语义：内核会对 SYN+ACK 自动回 RST，我们从不完成三次握手。
//
// 平台能力（由 HostScanSyn_unix.go / HostScanSyn_windows.go 提供 openSynRawSocket 等）：
//   · Linux / macOS：AF_INET + SOCK_RAW + IPPROTO_TCP，需 root（CAP_NET_RAW）；
//   · Windows：系统自 XP SP2 起明确禁止 raw socket 发送 TCP 包，openSynRawSocket
//     直接返回错误 —— 上层（HostScan.go RunHostScan）自动回退 TCP Connect 并打任务日志。
//
// 第一版仅 IPv4（SYN raw 面向 v4；v6 走 TCP Connect 回退不影响可用性）。
// ============================================================================

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"net"
	"sort"
	"sync"
	"time"
)

// TCP 标志位（TCP 头第 14 字节）
const (
	synFlagFIN uint8 = 0x01
	synFlagSYN uint8 = 0x02
	synFlagRST uint8 = 0x04
	synFlagACK uint8 = 0x10
)

const (
	synIPHeaderLen  = 20 // 无选项 IPv4 头
	synTCPHeaderLen = 20 // 无选项 TCP 头
	synPacketLen    = synIPHeaderLen + synTCPHeaderLen
	synSendPacing   = 300 * time.Microsecond // 发送节流（SYN 极轻，仅防洪泛告警；有任务上下文时由限速器控制）
	synMaxWaitCap   = 5 * time.Minute        // 收包等待上限（防全端口扫描等待失控）
)

// ── 原始套接字能力探测（进程内一次，结果缓存）──
// openSynRawSocket 的平台实现在 HostScanSyn_unix.go / HostScanSyn_windows.go。
var (
	synSupportOnce sync.Once
	synSupportOK   bool
	synSupportErr  error
)

// GoSynSupported 本节点是否可用纯 Go raw socket SYN 扫描（探测一次缓存）。
func GoSynSupported() bool {
	synSupportOnce.Do(func() {
		fd, err := openSynRawSocket()
		if err != nil {
			synSupportErr = err
			return
		}
		synCloseSocket(fd)
		synSupportOK = true
	})
	return synSupportOK
}

// goSynUnavailableReason 能力探测失败原因（供任务日志；可用时为空）。
func goSynUnavailableReason() error {
	GoSynSupported()
	return synSupportErr
}

// synChecksum 16 位反码求和校验和（RFC1071；入参含伪头/头本体，checksum 字段须已置 0）。
func synChecksum(data []byte) uint16 {
	var sum uint32
	n := len(data)
	i := 0
	for ; i+1 < n; i += 2 {
		sum += uint32(data[i])<<8 | uint32(data[i+1])
	}
	if i < n {
		sum += uint32(data[i]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

// buildSynPacket 构造完整 IPv4+TCP SYN 报文（40 字节，含两个校验和）。
// srcIP/dstIP 必须是 IPv4；seq 为本次序列号（逐端口递增由调用方控制）。
func buildSynPacket(srcIP, dstIP net.IP, srcPort, dstPort int, seq uint32) []byte {
	pkt := make([]byte, synPacketLen)

	// ── IPv4 头（20B）──
	pkt[0] = 0x45 // v4 / IHL=5
	binary.BigEndian.PutUint16(pkt[2:4], synPacketLen)
	binary.BigEndian.PutUint16(pkt[4:6], uint16(seq)) // 标识（任意）
	pkt[8] = 64                                       // TTL
	pkt[9] = 6                                        // IPPROTO_TCP
	copy(pkt[12:16], srcIP.To4())
	copy(pkt[16:20], dstIP.To4())
	binary.BigEndian.PutUint16(pkt[10:12], synChecksum(pkt[:synIPHeaderLen]))

	// ── TCP 头（20B）──
	tcp := pkt[synIPHeaderLen:]
	binary.BigEndian.PutUint16(tcp[0:2], uint16(srcPort))
	binary.BigEndian.PutUint16(tcp[2:4], uint16(dstPort))
	binary.BigEndian.PutUint32(tcp[4:8], seq)
	// ack=0（偏移 8）
	tcp[12] = 5 << 4 // DataOffset=5（20B，无选项）
	tcp[13] = synFlagSYN
	binary.BigEndian.PutUint16(tcp[14:16], 1024) // window
	// urgent=0；checksum 先保持 0 再回填

	// TCP 校验和：伪头（srcIP + dstIP + 0 + proto=6 + TCP 长）+ TCP 头
	ph := make([]byte, 12, 12+synTCPHeaderLen)
	copy(ph[0:4], srcIP.To4())
	copy(ph[4:8], dstIP.To4())
	ph[8] = 0
	ph[9] = 6
	binary.BigEndian.PutUint16(ph[10:12], synTCPHeaderLen)
	ph = append(ph, tcp...)
	binary.BigEndian.PutUint16(tcp[16:18], synChecksum(ph))

	return pkt
}

// parseTCPFromIP 解析 raw socket 收到的 IPv4 包（Linux/BSD 的 IPPROTO_TCP raw
// socket 收到的数据含完整 IP 头）：返回 源IP / 源端口 / 目的端口 / TCP flags。
func parseTCPFromIP(pkt []byte) (net.IP, int, int, uint8, bool) {
	if len(pkt) < synPacketLen {
		return nil, 0, 0, 0, false
	}
	if pkt[0]>>4 != 4 || pkt[9] != 6 {
		return nil, 0, 0, 0, false
	}
	ihl := int(pkt[0]&0x0f) * 4
	if ihl < synIPHeaderLen || len(pkt) < ihl+synTCPHeaderLen {
		return nil, 0, 0, 0, false
	}
	src := net.IPv4(pkt[12], pkt[13], pkt[14], pkt[15])
	tcp := pkt[ihl:]
	sport := int(tcp[0])<<8 | int(tcp[1])
	dport := int(tcp[2])<<8 | int(tcp[3])
	return src, sport, dport, tcp[13], true
}

// goSynScan 单主机 SYN 半开扫描（纯 Go raw socket；失败返回 error 由调用方回退 TCP）。
// 流程：解析目标 IPv4 → 开 raw socket → 取出口源 IP → 接收协程聚合 SYN+ACK/RST →
// 逐端口发送 SYN（限速）→ 等待收包窗口 → 对未响应端口重发（MaxRetries）→ 关 socket。
//
// 2026-10-28：probe 携带单主机探测总窗口（含重试轮次）、最大重试次数与两级发包限速；
// 已响应端口（SYN+ACK=开放 / RST=关闭）不再重发，避免无效流量。
func goSynScan(host string, ports []int, probe *hostScanPacketOpts) ([]int, error) {
	if len(ports) == 0 {
		return nil, nil
	}
	timeout := hostScanDefaultProbeTimeout
	retries := 0
	acquire := func() bool { return true }
	if probe != nil {
		if probe.timeout > 0 {
			timeout = probe.timeout
		}
		if probe.retries > 0 {
			retries = probe.retries
		}
		if probe.acquire != nil {
			acquire = probe.acquire
		}
	}
	if timeout > synMaxWaitCap {
		timeout = synMaxWaitCap
	}

	// ── 目标 IPv4（第一版 SYN 仅 v4；无 v4 地址直接报错回退 TCP）──
	dstIP := synResolveIPv4(host)
	if dstIP == nil {
		return nil, fmt.Errorf("目标 %s 无可用 IPv4 地址（SYN 第一版仅支持 IPv4）", host)
	}

	fd, err := openSynRawSocket()
	if err != nil {
		return nil, err
	}
	defer synCloseSocket(fd)

	// ── 出口源 IP：UDP dial 探测路由（不发包），拿本机出口地址 ──
	srcIP := synEgressIPv4(dstIP)
	if srcIP == nil {
		return nil, fmt.Errorf("无法确定到 %s 的本机出口 IPv4 地址", dstIP)
	}

	srcPort := 44000 + rand.Intn(20000) // 唯一源端口：回包按 (源IP,源端口) 归属本次扫描

	// ── 接收协程：聚合 SYN+ACK（开放）与 RST（关闭）；超时=filtered ──
	// 缓冲 2 倍端口数（多轮重发会产生重复响应，写满时丢弃重复项——已有记录不受影响）。
	respCap := len(ports) * 2
	if respCap < 1024 {
		respCap = 1024
	}
	if respCap > 262144 {
		respCap = 262144
	}
	type synResp struct {
		port int
		open bool
	}
	respCh := make(chan synResp, respCap)
	recvDone := make(chan struct{})
	go func() {
		defer close(recvDone)
		buf := make([]byte, 1500)
		for {
			n, rerr := synRecvFrom(fd, buf)
			if rerr != nil {
				return // fd 已关闭（主流程结束）或 socket 出错
			}
			src, sport, dport, flags, ok := parseTCPFromIP(buf[:n])
			if !ok || dport != srcPort {
				continue
			}
			if !src.Equal(dstIP) {
				continue
			}
			switch {
			case flags&synFlagSYN != 0 && flags&synFlagACK != 0:
				select {
				case respCh <- synResp{port: sport, open: true}:
				default:
				}
			case flags&synFlagRST != 0:
				select {
				case respCh <- synResp{port: sport}:
				default:
				}
			}
		}
	}()

	responded := make(map[int]bool, len(ports)) // 已明确响应（开放或关闭）
	openSet := make(map[int]bool, len(ports))
	pending := make([]int, len(ports))
	copy(pending, ports)
	seq := rand.Uint32()

	send := func(list []int) bool {
		for _, pt := range list {
			if !acquire() {
				return false // 任务停止
			}
			pkt := buildSynPacket(srcIP, dstIP, srcPort, pt, seq)
			_ = synSendTo(fd, pkt, dstIP, pt)
			seq++
			if probe == nil {
				time.Sleep(synSendPacing) // 无任务上下文时保留旧节流；正常任务由限速器控制
			}
		}
		return true
	}

	// drain 在 deadline 前收集响应；收齐全端口/任务停止/超出等待上限时提前返回。
	drain := func(deadline time.Time, waitStart time.Time) {
		for len(responded) < len(ports) {
			if probe != nil && probe.stopped != nil && probe.stopped() {
				return // 任务停止：不再等剩余回包
			}
			remain := time.Until(deadline)
			if remain <= 0 {
				return
			}
			if time.Since(waitStart) > synMaxWaitCap {
				return
			}
			slice := remain
			if slice > 100*time.Millisecond {
				slice = 100 * time.Millisecond
			}
			select {
			case r := <-respCh:
				responded[r.port] = true
				if r.open {
					openSet[r.port] = true
				}
			case <-time.After(slice):
			}
		}
	}
	minTime := func(a, b time.Time) time.Time {
		if a.Before(b) {
			return a
		}
		return b
	}

	// 第一轮：全量发送。发送耗时由限速器/端口数决定，**不计入** ProbeTimeout
	// （否则大端口表 + 低速率时，发送完就超时，回包还没来得及收 —— 会漏报开放端口）。
	if !send(pending) {
		synCloseSocket(fd)
		<-recvDone
		return nil, fmt.Errorf("任务已停止")
	}

	// ProbeTimeout 从发送完成起算：单主机探测总窗口（含重试与收包）。
	waitStart := time.Now()
	overallDeadline := waitStart.Add(timeout)
	if overallDeadline.Sub(waitStart) > synMaxWaitCap {
		overallDeadline = waitStart.Add(synMaxWaitCap)
	}
	// 每轮等待窗口：总窗口按轮次均分，保证重试有机会在超时时间之内执行
	roundWindow := timeout / time.Duration(retries+1)
	if roundWindow < 200*time.Millisecond {
		roundWindow = 200 * time.Millisecond
	}

	drain(minTime(time.Now().Add(roundWindow), overallDeadline), waitStart)

	// 重试轮：仅重发未响应端口，总耗时不超过 ProbeTimeout
	for i := 0; i < retries; i++ {
		if probe != nil && probe.stopped != nil && probe.stopped() {
			break
		}
		if len(responded) >= len(ports) || !time.Now().Before(overallDeadline) {
			break
		}
		pending = pending[:0]
		for _, pt := range ports {
			if !responded[pt] {
				pending = append(pending, pt)
			}
		}
		if len(pending) == 0 {
			break
		}
		if !send(pending) {
			break
		}
		drain(minTime(time.Now().Add(roundWindow), overallDeadline), waitStart)
	}
	// 剩余窗口：把总窗口用满（收齐全端口会提前返回）
	drain(overallDeadline, waitStart)

	synCloseSocket(fd) // 显式先关：接收协程随 Recvfrom 报错退出（defer 会再 close 一次，无害——fd 复用风险极低且 Unix close(已关 fd) 仅返回 EBADF）
	<-recvDone

	out := make([]int, 0, len(openSet))
	for p := range openSet {
		out = append(out, p)
	}
	sort.Ints(out)
	return out, nil
}

// synResolveIPv4 域名/IP → 首个 IPv4（无则 nil）。
func synResolveIPv4(host string) net.IP {
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4
		}
		return nil // 纯 IPv6
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return nil
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4
		}
	}
	return nil
}

// synEgressIPv4 到目标的出口 IPv4（UDP dial 不发包，仅让内核选路由）。
func synEgressIPv4(dst net.IP) net.IP {
	conn, err := net.Dial("udp", net.JoinHostPort(dst.String(), "53"))
	if err != nil {
		return nil
	}
	defer conn.Close()
	ua, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || ua.IP == nil {
		return nil
	}
	return ua.IP.To4()
}
