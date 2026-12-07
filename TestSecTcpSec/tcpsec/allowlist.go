package tcpsec

// allowlist.go —— 来源 IP 白名单相关的客户端提示（2026-09-19 新增）
//
// 控制器对"来源 IP 不在白名单"的拒绝会返回 **403 + body `ip_not_allowed`**（见 server.go 的
// 中间件），客户端据此区分于"令牌无效"（同为 403），给出**可操作**的提示：
// 去控制器 GUI「设置 > 白名单ip设置」把本机地址加进去。
//
// 没有这条区分时，用户只看到 `HTTP 403: forbidden`，完全无法判断该改令牌还是改白名单
// ——这是真实用户反馈里最容易卡住的一步。

import (
	"net"
	"strings"
	"time"
)

// AllowlistRejectMarker 控制器因 IP 白名单拒绝时返回的响应体标记。
const AllowlistRejectMarker = "ip_not_allowed"

// IsAllowlistReject 判断响应体是否为白名单拒绝标记。
func IsAllowlistReject(body string) bool {
	return strings.Contains(strings.ToLower(body), AllowlistRejectMarker)
}

// LocalIPFor 探测"本机连到控制器时会使用的源地址"（供提示用户把它加进白名单）。
//
// 用 UDP "拨号"取本地出口地址：UDP 不握手，不会真的发包，也不需要控制器可达。
// 失败时返回空串（提示里就不带具体地址）。
func LocalIPFor(controllerAddr string) string {
	conn, err := net.DialTimeout("udp", controllerAddr, 2*time.Second)
	if err != nil {
		return ""
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr != nil {
		return addr.IP.String()
	}
	return ""
}
