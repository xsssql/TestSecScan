package scanFun

// ============================================================================
// HostArp.go —— ARP 存活探测（2026-10-28）
//
// 需求（GUI 主机扫描模板配置）：ARP 存活探测开关——目标禁 ICMP/防火墙拦 ping 时，
// 通过**广播 ARP 请求**判定同网段主机是否存活。
//
// 语义边界（如实标注）：
//   · **只发送标准 ARP 请求（oper=1），从不发送 ARP 应答/免费 ARP**，请求里的源 IP/MAC
//     就是本机该网卡的真实地址 —— 因此不会篡改网关或其他主机的 ARP 缓存，不存在 ARP
//     劫持/中间人风险；对方主机至多按 RFC 826 把"本机真实 IP→本机真实 MAC"记入邻居表，
//     这与它收到本机任何一帧普通以太网流量时的行为完全一致；
//   · 流量规模受节点/任务两级限速、每主机最多 1+MaxRetries 个 ARP 请求约束，且只对同网段
//     目标触发（逐主机判定，不按端口放大），不会形成广播风暴；
//   · ARP 只在**同一广播域**内有效：目标必须落在本机某个 IPv4 网段内；跨网段/公网目标
//     ARP 请求不可达，此时 applicable=false，调用方按 ping 结论处理（绝不能把"ARP 不适用"
//     误判成"主机不存活"）；
//   · 平台实现：Windows 用 iphlpapi!SendARP（系统代发 ARP，无需驱动/管理员）；
//     Linux 用 AF_PACKET 原始套接字（需 root/CAP_NET_RAW）；macOS 用 arping 命令；
//     其他平台返回不支持（节点打一条告警后按 ping 结论执行）；
//   · 单主机 ARP 判定总窗口 = min(ProbeTimeout, 3 秒)，再按 MaxRetries 均分到每次请求
//     （同网段 ARP 响应通常在毫秒级，按 15 秒死等纯属浪费）。
// ============================================================================

import (
	"errors"
	"net"
	"time"
)

// ARP 探测总窗口上限：同网段 ARP 响应通常 <1s，单主机最多等 3 秒（ProbeTimeout 超过它时按此封顶）。
const hostScanArpWaitCap = 3 * time.Second

var (
	errArpNotLocal    = errors.New("目标不在本机任一 IPv4 网段（ARP 广播无法到达）")
	errArpUnsupported = errors.New("当前平台不支持 ARP 存活探测")
)

// arpProbeSupported 平台能力探测（任务开始时调用一次，失败只打一条任务日志）。
func arpProbeSupported() error { return arpProbePlatformSupported() }

// hostArpAlive 对目标做 ARP 存活判定。
// 返回值 applicable=false 表示"ARP 不适用于该目标（跨网段/平台不支持/权限不足）"，
// 调用方必须回退到 ping 结论或直接扫描，不能据此判定主机死亡。
func hostArpAlive(host string, opts *hostScanPacketOpts) (alive bool, applicable bool) {
	ip := synResolveIPv4(host)
	if ip == nil {
		return false, false
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return false, false
	}
	if !arpTargetInLocalSubnet(ip) {
		return false, false
	}
	// 单主机 ARP 总窗口：取 ProbeTimeout 且不超过 3 秒，再按重试次数均分到每次请求。
	totalWait := hostScanArpWaitCap
	retries := 0
	acquire := func() bool { return true }
	if opts != nil {
		if opts.timeout > 0 {
			totalWait = opts.timeout
			if totalWait > hostScanArpWaitCap {
				totalWait = hostScanArpWaitCap
			}
		}
		retries = opts.retries
		if opts.acquire != nil {
			acquire = opts.acquire
		}
	}
	attemptWait := totalWait / time.Duration(retries+1)
	if attemptWait < 300*time.Millisecond {
		attemptWait = 300 * time.Millisecond
	}
	for attempt := 0; attempt <= retries; attempt++ {
		if !acquire() {
			return false, true // 任务已停止：按"不存活"提前结束该主机（上层会检查停止标志）
		}
		ok, err := arpProbeOnce(ip, attemptWait)
		if err != nil {
			// 平台/权限/接口问题 → ARP 判定不适用，把决定权交回 ping 路径
			return false, false
		}
		if ok {
			return true, true
		}
	}
	return false, true
}

// arpTargetInLocalSubnet 目标是否落在本机任一 IPv4 接口网段内（ARP 广播域判定）。
func arpTargetInLocalSubnet(ip net.IP) bool {
	return arpLocalIPv4(ip) != nil
}

// arpLocalIPv4 返回与目标同网段的本机 IPv4 源地址（无则 nil）。
func arpLocalIPv4(dst net.IP) net.IP {
	v4 := dst.To4()
	if v4 == nil {
		return nil
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		local := ipnet.IP.To4()
		if local == nil {
			continue
		}
		if ipnet.Contains(v4) {
			return local
		}
	}
	return nil
}
