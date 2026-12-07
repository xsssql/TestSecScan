//go:build windows

package linuxMacWin

import (
	"os/exec"
)

// GetDNSServers 读取当前系统 DNS 服务器（Windows）：PowerShell Get-DnsClientServerAddress
// 结构化输出——netsh 的 show dns 是本地化文本（中文/英文系统列名不同），不可解析。
// 返回去重后的 IP 列表（保持出现顺序，跨接口合并）。
func GetDNSServers() ([]string, error) {
	const script = "Get-DnsClientServerAddress -AddressFamily IPv4 | " +
		"Where-Object { $_.ServerAddresses.Count -gt 0 } | " +
		"ForEach-Object { $_.ServerAddresses }"
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		return nil, err
	}
	return dedupLines(string(out)), nil
}
