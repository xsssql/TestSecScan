package scanVuln

// ============================================================
// ICMP 反连通道（节点侧消费者）—— 2026-10-08 新增
// ============================================================
// 反连平台有两条 DNS 通道（根域不同、入库表不同、应答 IP 可分别配置）：
//   - DNSLog 通道：`<标记>.<DNSLog 根域>`（默认 dns.secscan.cn）→ 进 DNSLog 记录表；
//   - ICMP  通道：`<标记>.<ICMP 根域>`（默认 icmp.secscan.cn）→ 进 ICMP 记录表，
//     且 A 记录用「ICMP 应答 IP」（平台侧 dnslogIsIcmpName / effectiveIcmpAnswerIP）。
//
// 节点此前**只用 DNSLog 通道**（`IcmpUrl` / `IcmpRoot` 是死字段），但 payload 清单里确实存在
// ping 类载荷（GUI 默认自定义载荷就含 `${runtime.exec('ping TestSecScan')}`）：这类载荷让目标
// 执行的是 ICMP echo，落到 ICMP 通道才对得上平台侧语义（记录进 ICMP 列表、用 ICMP 应答 IP，
// 后台/ GUI 的「ICMP 反连」页才看得到）。
//
// 判定与回退（三条都必须成立才换通道，任一不成立就保持 DNSLog 通道）：
//  1. 该 payload 是 ping/icmp 类（其余载荷保持原通道，避免误分流）；
//  2. 拿得到 ICMP 模板：在线优先平台注册的 `IcmpUrl`（带 `*`，含归属前缀），
//     否则 `*.<IcmpRoot>`（控制器下发的内置/平台根域）；
//  3. 该根域**确实被反连平台服务**（icmpRootUsable 探测）——否则解析 NXDOMAIN，
//     换了通道反而整条 payload 漏检。
//
// 归属说明：平台按**首个标签**匹配注册前缀（与用哪个根域无关），因此在线模式下把同一前缀
// 挂到 ICMP 根域仍能被正确归属并推送回节点；离线模式走 oracle（同样只按首个标签记标记）。
// ============================================================

import (
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

const (
	// icmpRootProbeTTL ICMP 根域可用性探测结果的缓存时长（根域是配置项，很少变）。
	icmpRootProbeTTL = 10 * time.Minute
	// icmpRootProbeMinLen 探测名的随机部分长度（避免被 DNS 缓存伪造应答）。
	icmpRootProbeMinLen = 8
)

var (
	icmpRootProbeMu  sync.Mutex
	icmpRootProbeAt  time.Time
	icmpRootProbeOK  bool
	icmpRootProbeFor string // 上次探测的根域：配置变更时立即重探
)

// icmpRootDomainOf ICMP 反连根域：
//
//	① IcmpUrl（平台注册返回的 `<前缀>*.icmp.secscan.cn`，最精确——带归属前缀）
//	② IcmpRoot（控制器下发的内置/平台根域；纯内网唯一来源，见 CLAUDE.md 3.545）
func icmpRootDomainOf(cfg conf.DnsLogPluginConfig) string {
	if root := extractDnsLogRootFromPlatformUrl(cfg.IcmpUrl); root != "" {
		return root
	}
	return normalizeDnslogRootDomain(cfg.IcmpRoot)
}

// icmpStarFromRoot 由 ICMP 根域构造带 `*` 的反连模板（`*.<root>`）；无根域返回空串。
func icmpStarFromRoot(cfg conf.DnsLogPluginConfig) string {
	root := icmpRootDomainOf(cfg)
	if root == "" {
		return ""
	}
	return "*." + root
}

// icmpStarTemplateOf 取 ICMP 通道的反连模板（含 `*`）：
// 在线优先平台注册的 IcmpUrl（形态 `<前缀>*.icmp.secscan.cn`，已自带 `*`），
// 缺失时退到 `*.<IcmpRoot>`。
func icmpStarTemplateOf(cfg conf.DnsLogPluginConfig) string {
	if url := stripDnsLogScheme(cfg.IcmpUrl); strings.Contains(url, "*") {
		return url
	}
	return icmpStarFromRoot(cfg)
}

// isIcmpDnsLogPayload 该 payload 是否属于 ICMP/ping 类（据此决定走 ICMP 反连通道）。
//
// 只认 `ping` / `icmp` 两个关键字：payload 是用户自定义字符串，没有更结构化的信号；
// 命中率低（绝大多数 DNSLog payload 是 jndi/url 形态）正是我们想要的——**默认不换通道**。
func isIcmpDnsLogPayload(raw string) bool {
	s := strings.ToLower(raw)
	return strings.Contains(s, "ping") || strings.Contains(s, "icmp")
}

// icmpRootUsable ICMP 根域是否真被反连平台服务（结果缓存 icmpRootProbeTTL）。
//
// 探测名首标签以 `v` 开头 ⇒ 落到平台 oracle 的 **check 通道**：平台只读 marker 状态、
// 不入库、**也不登记 marker**（因此不会污染 oracle 判定），但能证明该根域被平台认领——
// 不认领时返回 NXDOMAIN，解析报错即判定不可用。
//
// 为什么必须探测：`IcmpRoot` 在内网/首启时是内置默认值（icmp.secscan.cn），
// 而平台后台的「ICMP 域名」可能没配（此时平台只认 DNSLog 根域）——不探就会把 ping 类
// payload 引到一个解析不了的域名上，检测能力反而从"能用"退化为"漏检"。
func icmpRootUsable(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	icmpRootProbeMu.Lock()
	if icmpRootProbeFor == root && !icmpRootProbeAt.IsZero() && time.Since(icmpRootProbeAt) < icmpRootProbeTTL {
		ok := icmpRootProbeOK
		icmpRootProbeMu.Unlock()
		return ok
	}
	icmpRootProbeMu.Unlock()

	probe := "v" + freshDnsLogRandom(icmpRootProbeMinLen) + "." + root
	_, err := dnsLogLookupIPFn(probe)
	ok := err == nil

	icmpRootProbeMu.Lock()
	icmpRootProbeFor, icmpRootProbeAt, icmpRootProbeOK = root, time.Now(), ok
	icmpRootProbeMu.Unlock()
	return ok
}

// dnslogHostForPayload 为一条 payload 选择"替换 TestSecScan 用的反连主机/模板"。
//
// dnsHost 是调用方算好的 **DNSLog 通道**替换值（形如 `asedfg*.dns.secscan.cn` 或 `*.<根域>`）；
// 只有「ping/icmp 类 payload + ICMP 模板可用 + ICMP 根域被平台服务」三条同时成立才返回 ICMP 模板。
func dnslogHostForPayload(raw, dnsHost string, cfg conf.DnsLogPluginConfig) string {
	if !isIcmpDnsLogPayload(raw) {
		return dnsHost
	}
	tpl := icmpStarTemplateOf(cfg)
	if tpl == "" {
		return dnsHost
	}
	if !icmpRootUsable(icmpRootDomainOf(cfg)) {
		return dnsHost
	}
	return tpl
}
