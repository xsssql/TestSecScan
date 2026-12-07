//go:build linux

package linuxMacWin

import (
	"os"
)

// GetDNSServers 读取当前系统 DNS（Linux）：/etc/resolv.conf 的 nameserver 行。
// 使用 systemd-resolved 的系统该文件通常是 127.0.0.53 stub——如实返回（与 resolvectl 查询的
// 全局 DNS 可能不同，属系统形态差异，界面提示里说明）。
func GetDNSServers() ([]string, error) {
	raw, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	return parseResolvConfNameservers(string(raw)), nil
}
