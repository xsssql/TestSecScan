package linuxMacWin

// DnsAdapters.go —— 按网卡（接口/网络服务）读写 DNS（2026-09-28，Hosts/DNS 管理工具
// 「按网卡 DNS」扩展）：多网卡机器上"所有网卡统一一个 DNS"不够用，读取返回各网卡
// 当前的 DNS 列表、写入按网卡定向设置。平台实现在 DnsAdapters_Windows/Linux/Mac.go；
// GUI 宿主（electron/eleMain/hostsDnsIpc.ts）按同一口径实现本机（GUI 目标）版本。
//
// 协议约定（HostsDnsOp）：get 响应带 DnsAdapters（本类型数组，JSON 键 Name/Index/Dns），
// set 请求带 DnsAdapters（同一结构的 JSON 字符串）；set 时 DnsAdapters 非空则逐网卡
// 定向设置并忽略全局 Dns 字段，为空则退回旧的"全局统一设置"（SetDNSServers）。

import "strings"

// DNSAdapterGlobalName 表示"全局 DNS"条目（Linux resolv.conf 兜底 / macOS networksetup
// 不可用兜底）。网卡名不会与该保留值冲突；GUI 前端识别后显示本地化名称。
const DNSAdapterGlobalName = "__global__"

// DNSAdapter 单个网卡的 DNS 配置
//   - Name：Windows InterfaceAlias / Linux 链路名（resolvectl）/ macOS 网络服务名；
//     兜底全局条目时为 DNSAdapterGlobalName。
//   - Index：Windows InterfaceIndex（写入时优先用它定位，InterfaceAlias 可能重名/含特殊
//     字符）；其余平台为 0，写入时忽略。
//   - Dns：该网卡当前 DNS 列表；空 = 该网卡未配置静态 DNS（跟随 DHCP/自动获取）。
type DNSAdapter struct {
	Name  string   `json:"Name"`
	Index int      `json:"Index,omitempty"`
	Dns   []string `json:"Dns"`
}

// AggregateAdapterDns 把按网卡的 DNS 列表聚合成去重后的扁平列表（保持出现顺序），
// 作为 HostsDnsOp get 响应里旧字段 Dns 的值（向后兼容老插件/老前端）。
func AggregateAdapterDns(list []DNSAdapter) []string {
	var flat []string
	for _, a := range list {
		flat = append(flat, a.Dns...)
	}
	return dedupLines(strings.Join(flat, "\n"))
}
