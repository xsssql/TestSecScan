//go:build windows

package scanFun

// SystemProxyWindows.go —— Windows 注册表「系统代理」读取（2026-10-15）
//
// 对应「控制面板 > Internet 选项 > 连接 > 局域网设置」里的代理配置：
//   HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings
//     ProxyEnable = 1        （是否启用）
//     ProxyServer = host:port 或 per-protocol（http=host:port;https=host:port）
//
// ⚠️ 只在 ProxyEnable=1 时才算"配了代理"；per-protocol 形态取 http 段。

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// systemProxyWindows 读 Windows 注册表系统代理。
// 返回 (原始代理串, 是否命中)。未启用 / 读不到时返回 ("", false)。
func systemProxyWindows() (string, bool) {
	const regPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

	k, err := registry.OpenKey(registry.CURRENT_USER, regPath, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()

	// ProxyEnable: DWORD，1 = 启用
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err != nil || v == 0 {
		return "", false
	}

	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return "", false
	}
	server = strings.TrimSpace(server)
	if server == "" {
		return "", false
	}

	// per-protocol 形态：`http=127.0.0.1:8080;https=127.0.0.1:8080` ⇒ 取 http 段
	if strings.Contains(server, "=") {
		for _, seg := range strings.Split(server, ";") {
			seg = strings.TrimSpace(seg)
			kv := strings.SplitN(seg, "=", 2)
			if len(kv) != 2 {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(kv[0]), "http") {
				if s := strings.TrimSpace(kv[1]); s != "" {
					return s, true
				}
			}
		}
		// per-protocol 但没有 http 段 ⇒ 取第一段兜底
		first := strings.Split(server, ";")[0]
		if kv := strings.SplitN(first, "=", 2); len(kv) == 2 {
			if s := strings.TrimSpace(kv[1]); s != "" {
				return s, true
			}
		}
		return "", false
	}

	return server, true
}
