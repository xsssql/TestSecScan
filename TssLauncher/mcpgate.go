// mcpgate.go —— MCP 访问闸门：启动器的 HTTP 面本来只面向本机浏览器，MCP 把它开放给了
// 外部 AI 工具，所以需要一个开关和一把 Key。规则（与 mcp.go 的桥、mcphttp.go、README「MCP」一节镜像）：
//
//   - 两种接入方式共用同一套「开关 + Key」：
//     1) stdio 桥：TssLauncherConsole.exe mcp，它发出的每个请求都带 `X-Tss-Client: mcp`；
//     2) HTTP 直连：POST /mcp（mcphttp.go），由端点自己做同样的校验。
//   - Key 走 `Authorization: Bearer <key>`；兼容 `X-API-Key` 与 `TSSLAUNCHER_API_KEY` 两个头
//     （后者即 stdio 桥用的环境变量名）。
//   - 浏览器界面自己的请求不带 MCP 标记，行为与从前完全一致——设了 Key 也不会把界面锁在外面。
//   - 未启用 ⇒ 403；设了 Key 且不匹配 ⇒ 401（常量时间比较）。
//   - 带 MCP 标记的请求访问 /api/settings 一律 403：外部 AI 不能读到 Key，也不能自己打开开关。
package main

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	mcpClientHeader = "X-Tss-Client"
	mcpClientID     = "mcp"
)

// isMCPRequest 判断请求是否来自 MCP 桥。
func isMCPRequest(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get(mcpClientHeader), mcpClientID)
}

// presentedAPIKey 取出客户端出示的 Key（没有则返回空串）。依次看：Authorization（Bearer 或裸 Key）、
// X-API-Key、TSSLAUNCHER_API_KEY（与 stdio 桥的环境变量同名——有的客户端配 HTTP 接入时会把环境变量名当头名）。
func presentedAPIKey(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		if len(h) >= 7 && strings.EqualFold(h[:7], "bearer ") {
			return strings.TrimSpace(h[7:])
		}
		return strings.TrimSpace(h)
	}
	if k := strings.TrimSpace(r.Header.Get("X-API-Key")); k != "" {
		return k
	}
	return strings.TrimSpace(r.Header.Get(mcpKeyEnv))
}

// mcpAuth 校验 MCP 开关与 Key。放行返回 nil，拒绝返回 (状态码, 原因)。
// 闸门（桥）与 HTTP 端点（/mcp）都走这里，两种接入方式的规则完全一致。
func (a *WebApp) mcpAuth(r *http.Request) (int, string) {
	s := a.pm.GetSettings(a.port)
	if !s.Mcp.Enabled {
		return http.StatusForbidden, "MCP 服务未启用：请在启动器界面的「设置 → MCP 服务」里打开"
	}
	if s.Mcp.ApiKey != "" {
		got := presentedAPIKey(r)
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.Mcp.ApiKey)) != 1 {
			return http.StatusUnauthorized, "API Key 不正确：请用启动器「设置 → MCP 服务」里的 Key 重新配置客户端"
		}
	}
	return 0, ""
}

// mcpGate 包在全部 /api/* 路由外面。放行返回 nil，拒绝返回 (状态码, 原因)。
func (a *WebApp) mcpGate(r *http.Request) (int, string) {
	if !isMCPRequest(r) {
		return 0, ""
	}
	if r.URL.Path == "/api/settings" {
		return http.StatusForbidden, "MCP 客户端不能读写启动器设置（请在启动器界面的「设置 → MCP 服务」里操作）"
	}
	return a.mcpAuth(r)
}
