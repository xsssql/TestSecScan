//go:build linux

package linuxMacWin

// DnsAdapters_Linux.go —— Linux 按网卡读写 DNS（2026-09-28）：
// 读：resolvectl dns 的 per-link 输出优先（systemd-resolved 系统的真实生效值）；
//     resolvectl 不可用/无输出时兜底 /etc/resolv.conf 全局条目（Name=__global__）。
// 写：resolvectl dns <link> <servers...>（清空 = resolvectl revert <link> 还原 DHCP）；
//     全局条目或 resolvectl 写失败时退回既有全局策略（SetDNSServers）。
// 注意：NetworkManager 桌面系统（无 systemd-resolved）读写都落到全局兜底，
// nmcli 的连接名与网卡名不一一对应，不做按连接定向设置。

import (
	"fmt"
	"os/exec"
	"strings"
)

// GetDNSAdapters 读取各链路的当前 DNS（per-link；含 DNS 为空的活跃链路一并返回）。
func GetDNSAdapters() ([]DNSAdapter, error) {
	if out, err := exec.Command("resolvectl", "dns").Output(); err == nil {
		if list := parseResolvectlLinks(string(out)); len(list) > 0 {
			return list, nil
		}
	}
	// 兜底：全局 resolv.conf（systemd-resolved 系统通常是 127.0.0.53 stub，如实返回）
	dns, err := GetDNSServers()
	if err != nil {
		return nil, err
	}
	return []DNSAdapter{{Name: DNSAdapterGlobalName, Dns: dns}}, nil
}

// parseResolvectlLinks 解析 `resolvectl dns` 输出：
//
//	Global: 10.0.0.1                      ← 跳过（全局段）
//	Link 2 (eth0): 8.8.8.8 8.8.4.4
//	Link 3 (wlan0):                       ← DNS 为空也保留（显示"自动获取"）
func parseResolvectlLinks(text string) []DNSAdapter {
	var out []DNSAdapter
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Link ") {
			continue
		}
		open := strings.Index(line, "(")
		close_ := strings.Index(line, ")")
		if open < 0 || close_ < open {
			continue
		}
		name := strings.TrimSpace(line[open+1 : close_])
		if name == "" {
			continue
		}
		rest := ""
		if colon := strings.Index(line, "):"); colon >= 0 {
			rest = strings.TrimSpace(line[colon+2:])
		}
		var dns []string
		for _, f := range strings.Fields(rest) {
			dns = append(dns, f)
		}
		out = append(out, DNSAdapter{Name: name, Dns: dns})
	}
	return out
}

// SetDNSAdapter 对指定链路定向设置 DNS。
func SetDNSAdapter(a DNSAdapter, servers []string) error {
	if a.Name == DNSAdapterGlobalName {
		return SetDNSServers(strings.Join(servers, "\n"))
	}
	if len(servers) == 0 {
		if out, err := exec.Command("resolvectl", "revert", a.Name).CombinedOutput(); err != nil {
			return fmt.Errorf("resolvectl revert %s 失败: %s", a.Name, strings.TrimSpace(string(out)))
		}
		return nil
	}
	args := append([]string{"dns", a.Name}, servers...)
	if out, err := exec.Command("resolvectl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("resolvectl dns %s 失败: %s", a.Name, strings.TrimSpace(string(out)))
	}
	return nil
}
