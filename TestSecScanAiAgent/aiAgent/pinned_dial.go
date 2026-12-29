package aiAgent

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"

	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// pinned_dial —— 拨号时锁定（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R4）
// ============================================================================
// 请求前的解析校验（safeguard_hardening.go）与真正连接之间有时间窗，秒级 DNS 重绑定能绕过。
// 这里通过共享库的拨号过滤器（xsssql/tools dialguard.go，v1.0.25 起）把裁决挪到**拨号时刻**：
// 域名在这里被解析、逐个 IP 过滤、**只拨放行的地址**——解析结果与连接目标必然一致，没有时间窗。
//
// 过滤口径（进程级，对所有会话、所有走共享库的工具生效）：
//   - 解析结果里落在硬拒绝清单（云元数据 / 链路本地及其嵌入写法）里的 IP 一律剔除；
//   - 剔除后为空 → 连接失败（ErrDialFiltered），http_request 把它翻译成平台拒绝文案；
//   - 例外：**有活跃会话的白名单逐字列出了该主机**（管理员确实要做元数据测试）→ 不过滤。
// 不做"必须落在白名单解析范围内"的收窄：白名单是 host 级，内网测试里域名解析到私网是常态。
// 局限：走 HTTP 代理时不生效（由代理解析并连接，本地拿不到最终地址）。
// 开关 TSS_AI_PIN_DIAL=0 关闭。
// ============================================================================

const envPinDial = "TSS_AI_PIN_DIAL" // =0 关闭拨号时锁定（默认开启）

var (
	dialScopesMu sync.RWMutex
	dialScopes   = map[int][]string{}
	dialScopeSeq int
	dialOnce     sync.Once
)

// installDialFilterOnce 向共享库安装过滤器（幂等）
func installDialFilterOnce() {
	dialOnce.Do(func() {
		T.SetDialFilter(func(ctx context.Context, network, addr string, ips []net.IP) ([]net.IP, error) {
			if !hardSwitch(envPinDial, "pinDial", true) {
				return ips, nil
			}
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return ips, nil
			}
			host = strings.ToLower(strings.Trim(host, "[]"))
			// 例外只对"本身就是被拒对象"的主机成立：元数据 IP 字面量 / 元数据主机名被逐字授权。
			// 普通域名即使在白名单里，解析到元数据地址也照样过滤——否则白名单里的任何一个域名
			// 都能借 DNS 重绑定免检。
			if isDeniedDialHost(host) && dialScopeLiterallyLists(host) {
				return ips, nil
			}
			allowed := make([]net.IP, 0, len(ips))
			for _, ip := range ips {
				if !isDeniedForDial(ip) {
					allowed = append(allowed, ip)
				}
			}
			if len(allowed) == 0 {
				return nil, ErrDialDenied
			}
			return allowed, nil
		})
	})
}

// ErrDialDenied 解析结果全部落在硬拒绝清单里
var ErrDialDenied = errors.New("目标解析到的地址是云元数据 / 链路本地地址，已在拨号时拒绝")

// deniedIPOverride 测试钩子：替换"是否拒绝该 IP"的判定（生产为 nil）
var deniedIPOverride func(ip net.IP) bool

// isDeniedDialHost host 本身是否为被拒对象（元数据 IP 字面量或元数据主机名）
func isDeniedDialHost(host string) bool {
	return metadataHostNames[host] || isDeniedIP(net.ParseIP(host))
}

func isDeniedForDial(ip net.IP) bool {
	if deniedIPOverride != nil {
		return deniedIPOverride(ip)
	}
	return isDeniedIP(ip)
}

// dialFilterForTest 取已安装的共享库过滤器（测试用；共享库没有该能力时返回 nil）
func dialFilterForTest() T.DialFilter {
	installDialFilterOnce()
	return T.GetDialFilter()
}

// registerDialScope 登记一个活跃会话的白名单，返回登记号
func registerDialScope(scope []string) int {
	installDialFilterOnce()
	dialScopesMu.Lock()
	defer dialScopesMu.Unlock()
	dialScopeSeq++
	dialScopes[dialScopeSeq] = append([]string(nil), scope...)
	return dialScopeSeq
}

func unregisterDialScope(id int) {
	dialScopesMu.Lock()
	delete(dialScopes, id)
	dialScopesMu.Unlock()
}

// dialScopeLiterallyLists 是否有活跃会话逐字列出了该主机
func dialScopeLiterallyLists(host string) bool {
	dialScopesMu.RLock()
	defer dialScopesMu.RUnlock()
	for _, scope := range dialScopes {
		if scopeLiterallyLists(host, scope) {
			return true
		}
	}
	return false
}

// isDialDeniedErr 共享库的拒绝（过滤器返回错误或空切片）是否为元数据拒绝
func isDialDeniedErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "dial filtered") || strings.Contains(msg, ErrDialDenied.Error())
}

// dialDeniedText 拨号拒绝给模型的文案
func dialDeniedText(rawURL string) string {
	return "[平台管控，不是目标防护] 目标 " + extractHost(rawURL) + " 在真正连接时解析到了云元数据 / 链路本地地址，连接已被拒绝" +
		"（请求前的校验通过但连接时解析结果变了——这正是 DNS 重绑定的形态）。" +
		"【下一步】不要换写法重试；验证 SSRF 请改用 OOB 反连（oob_generate_payload）证明可达性；" +
		"确需测试元数据接口的，请让管理员把该地址逐字加入任务目标白名单。"
}
