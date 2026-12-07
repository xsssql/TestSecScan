//go:build darwin

package linuxMacWin

// DnsAdapters_Mac.go —— macOS 按网卡读写 DNS（2026-09-28）：
// 读：networksetup -listallnetworkservices 逐网络服务 -getdnsservers（手动配置值；
//     "There aren't any DNS Servers set" 即未配置 → 空列表）。networksetup 不可用时
//     兜底全局条目（resolv.conf）。
// 写：networksetup -setdnsservers <service> <servers...>（清空 = "Empty" 还原自动获取）；
//     全局条目退回既有全局策略（SetDNSServers → networksetup 全服务/ resolv.conf）。
// 注意：与 Windows/Linux 读"实际生效值"不同，这里读到的是手动配置值（DHCP 下发的
//     DNS 不在其中，显示为空=自动），保存即写入系统配置。

import (
	"bufio"
	"fmt"
	"os/exec"
	"strings"
)

// GetDNSAdapters 读取各网络服务的手动 DNS 配置。
func GetDNSAdapters() ([]DNSAdapter, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		// 兜底：全局 resolv.conf
		dns, derr := GetDNSServers()
		if derr != nil {
			return nil, err
		}
		return []DNSAdapter{{Name: DNSAdapterGlobalName, Dns: dns}}, nil
	}
	var list []DNSAdapter
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		svc := strings.TrimSpace(scanner.Text())
		if svc == "" || strings.HasPrefix(svc, "*") || strings.Contains(svc, "An asterisk") {
			continue
		}
		gout, gerr := exec.Command("networksetup", "-getdnsservers", svc).Output()
		if gerr != nil {
			// 未配置手动 DNS 时 networksetup 也会非零退出并输出说明文本——视为空列表
			list = append(list, DNSAdapter{Name: svc})
			continue
		}
		var dns []string
		for _, line := range strings.Split(string(gout), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.Contains(line, "There aren't any DNS Servers set") {
				continue
			}
			dns = append(dns, line)
		}
		list = append(list, DNSAdapter{Name: svc, Dns: dns})
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("networksetup: 未枚举到任何网络服务")
	}
	return list, nil
}

// SetDNSAdapter 对指定网络服务定向设置 DNS。
func SetDNSAdapter(a DNSAdapter, servers []string) error {
	if a.Name == DNSAdapterGlobalName {
		return SetDNSServers(strings.Join(servers, "\n"))
	}
	cleaned := make([]string, 0, len(servers))
	for _, s := range servers {
		if s = strings.TrimSpace(s); s != "" {
			cleaned = append(cleaned, s)
		}
	}
	args := []string{"-setdnsservers", a.Name}
	if len(cleaned) == 0 {
		args = append(args, "Empty") // 清空手动 DNS，还原自动获取
	} else {
		args = append(args, cleaned...)
	}
	if out, err := exec.Command("networksetup", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("networksetup -setdnsservers %s 失败: %s", a.Name, strings.TrimSpace(string(out)))
	}
	return nil
}
