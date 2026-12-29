package aiAgent

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// safeguard_hardening —— 白名单加固：云元数据 / 链路本地地址硬拒绝（2026-12-19 新增）
// ============================================================================
// 背景：任务白名单由控制器从漏洞 URL 提取并做父域扩展（api.example.com → example.com），
// 所以"白名单内有某个域"的同时也意味着该域下**任何**主机名都被放行。当目标是云上资产时，
// SSRF / 路径穿越类验证最容易让模型去碰云元数据服务（169.254.169.254 / fd00:ec2::254），
// 那里是凭据金库——拿到的是云账号的临时密钥，影响远超单个目标。
//
// 口径（刻意保守，因为 TestSecScan 的主场景是内网测试，私网地址往往就是目标本身）：
//   - **不**默认拒绝 RFC1918 / 环回——那会直接打断内网测试；
//   - 只硬拒绝 云元数据 + 链路本地（169.254.0.0/16、fe80::/10、fd00:ec2::254、100.100.100.200）
//     及其嵌入写法（NAT64 前缀 64:ff9b::/96、6to4 前缀 2002::/16）+ 常见元数据主机名；
//   - 例外：任务白名单**逐字**列出了该地址（用户确实要做云元数据测试）→ 放行。
// 与 MCP 路径的 McpQueueGuard（已拒绝 169.254.169.254 / fd00:ec2::254）口径对齐并略宽。
//
// 解析后校验（第二轮 R4，2026-12-19）：域名形式的 URL 在放行前解析一次，**任何一个**解析结果
// 落在拒绝清单里就拒绝——白名单做父域扩展后，attacker.example.com 这类子域的解析记录
// 完全可以指向元数据地址。结果缓存 60 秒。
// **已知缺口**：这不是"拨号时锁定"——出站 HTTP 由共享库 github.com/xsssql/tools 发出，
// 拨号器在库内部，这里挂不上钩子，所以校验与真正连接之间存在时间窗，秒级快速重绑定挡不住。
// 要补上需要在 xsssql/tools 暴露一个拨号钩子（Transport.DialContext），再由这里提供
// "只拨已校验过的 IP" 的实现。开关 TSS_AI_RESOLVE_CHECK=0 关闭。
// ============================================================================

const envResolveCheck = "TSS_AI_RESOLVE_CHECK" // =0 关闭解析后校验（默认开启）

// metadataHostNames 常见云元数据服务的主机名（不分大小写）
var metadataHostNames = map[string]bool{
	"metadata": true, "metadata.google.internal": true, "metadata.goog": true,
	"instance-data": true, "instance-data.ec2.internal": true,
}

// isMetadataOrLinkLocal host 是否为云元数据 / 链路本地地址或元数据主机名
func isMetadataOrLinkLocal(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if metadataHostNames[host] {
		return true
	}
	return isDeniedIP(net.ParseIP(host))
}

// isDeniedIP ip 是否属于硬拒绝的地址段（含 IPv4 / IPv6 嵌入写法）
func isDeniedIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		return isDeniedIPv4(v4)
	}
	if ip.IsLinkLocalUnicast() || ip.Equal(net.ParseIP("fd00:ec2::254")) {
		return true
	}
	// NAT64（64:ff9b::/96）与 6to4（2002::/16）里嵌着 IPv4：把嵌入的 4 字节取出来按 IPv4 判
	if v4 := embeddedIPv4(ip); v4 != nil {
		return isDeniedIPv4(v4)
	}
	return false
}

func isDeniedIPv4(v4 net.IP) bool {
	if v4[0] == 169 && v4[1] == 254 {
		return true // 链路本地（含 169.254.169.254 元数据）
	}
	return v4[0] == 100 && v4[1] == 100 && v4[2] == 100 && v4[3] == 200 // 阿里云元数据
}

// embeddedIPv4 取 NAT64 / 6to4 地址里嵌入的 IPv4（不是这两种前缀返回 nil）
func embeddedIPv4(ip net.IP) net.IP {
	ip = ip.To16()
	if ip == nil {
		return nil
	}
	if ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b && ip[4] == 0 && ip[5] == 0 {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15]).To4() // 64:ff9b::/96
	}
	if ip[0] == 0x20 && ip[1] == 0x02 {
		return net.IPv4(ip[2], ip[3], ip[4], ip[5]).To4() // 2002:V4ADDR::/48
	}
	return nil
}

// scopeLiterallyLists 白名单是否逐字列出该 host（不做子域/后缀匹配——元数据地址不允许"顺带"放行）
func scopeLiterallyLists(host string, scope []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, item := range scope {
		if strings.ToLower(strings.TrimSpace(item)) == host {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 解析后校验
// ---------------------------------------------------------------------------

// lookupHostIPs 可替换的解析函数（测试注入；生产用系统解析器，1.5 秒超时）
var lookupHostIPs = func(ctx context.Context, host string) ([]net.IPAddr, error) {
	c, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	return net.DefaultResolver.LookupIPAddr(c, host)
}

const resolveCacheTTL = 60 * time.Second

type resolveCacheEntry struct {
	ips []net.IP
	at  time.Time
}

var (
	resolveMu    sync.Mutex
	resolveCache = map[string]resolveCacheEntry{}
)

func resolveCheckOn() bool { return hardSwitch(envResolveCheck, "resolveCheck", true) }

func cachedLookupHostIPs(host string) []net.IPAddr {
	resolveMu.Lock()
	if e, ok := resolveCache[host]; ok && time.Since(e.at) < resolveCacheTTL {
		resolveMu.Unlock()
		out := make([]net.IPAddr, len(e.ips))
		for i, ip := range e.ips {
			out[i] = net.IPAddr{IP: ip}
		}
		return out
	}
	resolveMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ips, err := lookupHostIPs(ctx, host)
	if err != nil {
		ips = nil // 解析失败不拦截：让请求自然失败，不给模型一个误导性的"被拒绝"
	}
	cached := make([]net.IP, len(ips))
	for i, a := range ips {
		cached[i] = a.IP
	}
	resolveMu.Lock()
	resolveCache[host] = resolveCacheEntry{ips: cached, at: time.Now()}
	if len(resolveCache) > 2000 {
		resolveCache = map[string]resolveCacheEntry{host: resolveCache[host]}
	}
	resolveMu.Unlock()
	return ips
}

// resolvedDeniedIP 域名解析结果里第一个被拒绝的 IP（没有则 nil）。
// IP 字面量不走这里（已在 isMetadataOrLinkLocal 判过）。
func resolvedDeniedIP(host string) net.IP {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || net.ParseIP(host) != nil {
		return nil
	}
	for _, a := range cachedLookupHostIPs(host) {
		if isDeniedIP(a.IP) {
			return a.IP
		}
	}
	return nil
}

func resetResolveCache() {
	resolveMu.Lock()
	resolveCache = map[string]resolveCacheEntry{}
	resolveMu.Unlock()
}

// deniedHostReason 若 host 被硬拒绝，返回给模型的原因（空串 = 不拒绝）。
// 文案三段式（借鉴 ARTEX guard/guard.go 的 systemBlockMessage）：先说明这是平台管控不是目标防护——
// 否则渗透代理会把拒绝当成 WAF 去绕；再说原因；最后给下一步。
func deniedHostReason(host string, scope []string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	// 字面量 / 元数据主机名先判；白名单逐字列出时连解析也不做
	if isMetadataOrLinkLocal(host) {
		if scopeLiterallyLists(host, scope) {
			return ""
		}
		return platformDeny(host, host)
	}
	if resolveCheckOn() {
		if ip := resolvedDeniedIP(host); ip != nil {
			return platformDeny(host, ip.String())
		}
	}
	return ""
}

// platformDeny 三段式拒绝文案
func platformDeny(host, addr string) string {
	return "[平台管控，不是目标防护] 目标 " + host + "（地址 " + addr + "）是云元数据 / 链路本地地址" +
		"（云厂商凭据与实例配置所在），不在本任务授权范围内，禁止请求。" +
		"【下一步】验证 SSRF 请改用 OOB 反连（oob_generate_payload）证明请求能被发起即可，不要读取元数据内容；" +
		"确需测试元数据接口的，请让管理员把它加入任务目标白名单。" +
		"不要换协议、换 IP 写法或换工具重试——那只会得到同样的拒绝。"
}
