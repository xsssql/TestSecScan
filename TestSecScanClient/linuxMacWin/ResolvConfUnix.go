//go:build linux || darwin

package linuxMacWin

import (
	"os"
	"strings"
)

// setDNSResolvConf 直接覆写 /etc/resolv.conf 中的 nameserver 行。
// 作为 Linux 和 macOS 的最终兜底方案。
//
// 注意：在 systemd-resolved 或 mDNSResponder 管理 resolv.conf 的系统上，
// 此修改可能在网络重连后被覆盖，但当次运行立即生效。
func setDNSResolvConf(servers []string) error {
	path := "/etc/resolv.conf"

	// 读取现有内容，保留所有非 nameserver 行（注释、search、domain 等）
	var retained []string
	if data, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "nameserver") {
				retained = append(retained, line)
			}
		}
	}

	// 新 nameserver 行插在文件最前
	var nsLines []string
	for _, s := range servers {
		nsLines = append(nsLines, "nameserver "+s)
	}

	content := strings.Join(nsLines, "\n") + "\n" + strings.Join(retained, "\n")
	content = strings.TrimRight(content, "\n") + "\n"
	return os.WriteFile(path, []byte(content), 0644)
}
