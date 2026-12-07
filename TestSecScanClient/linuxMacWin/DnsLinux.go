//go:build linux

package linuxMacWin

import (
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"os"
	"os/exec"
	"strings"
)

// resetSystemDNS 是 Linux 平台的 DNS 还原入口。
func resetSystemDNS() error {
	return platformResetDNS()
}

// platformSetDNS 是 Linux 平台的 DNS 设置入口。
//
// 尝试顺序：
//  1. resolvectl dns（systemd-resolved，Ubuntu 18.04+ / Fedora 等）
//  2. nmcli（NetworkManager，适用于桌面发行版）
//  3. 写 /etc/resolv.conf（通用兜底）
func platformSetDNS(servers []string) error {
	if err := setDNSResolvectl(servers); err == nil {
		return nil
	}
	if err := setDNSNmcli(servers); err == nil {
		return nil
	}
	return setDNSResolvConf(servers)
}

// setDNSResolvectl 通过 systemd-resolved 的 resolvectl 命令设置 DNS。
func setDNSResolvectl(servers []string) error {
	iface, err := defaultNetworkInterface()
	if err != nil {
		return fmt.Errorf("resolvectl: 获取默认网卡失败: %w", err)
	}
	args := append([]string{"dns", iface}, servers...)
	if out, err := exec.Command("resolvectl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("resolvectl 失败: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// setDNSNmcli 通过 NetworkManager 的 nmcli 命令设置 DNS。
func setDNSNmcli(servers []string) error {
	// 获取当前活跃连接名
	out, err := exec.Command("nmcli", "-t", "-f", "NAME,STATE", "con", "show", "--active").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nmcli 获取连接列表失败: %s", out)
	}
	dnsVal := strings.Join(servers, ",")
	var anyOK bool
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) < 2 || strings.TrimSpace(parts[1]) != "activated" {
			continue
		}
		connName := strings.TrimSpace(parts[0])
		if connName == "" {
			continue
		}
		setCmd := exec.Command("nmcli", "con", "mod", connName,
			"ipv4.dns", dnsVal,
			"ipv4.ignore-auto-dns", "yes")
		if out2, err2 := setCmd.CombinedOutput(); err2 != nil {
			_ = out2
			continue
		}
		// 重新应用连接
		_ = exec.Command("nmcli", "con", "up", connName).Run()
		anyOK = true
	}
	if !anyOK {
		return fmt.Errorf("nmcli: 未能成功设置任何活跃连接")
	}
	return nil
}

// defaultNetworkInterface 通过 `ip route` 获取当前默认路由的网卡名。
func defaultNetworkInterface() (string, error) {
	out, err := exec.Command("ip", "route", "show", "default").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ip route 失败: %w", err)
	}
	fields := strings.Fields(string(out))
	for i, f := range fields {
		if f == "dev" && i+1 < len(fields) {
			return fields[i+1], nil
		}
	}
	return "", fmt.Errorf("未能从 ip route 输出中识别网卡名")
}

func platformResetDNS() error {
	conf.LogDebug(conf.LogOption{LangKey: "scan.DnsLinux-01"}, "")

	// 1. 尝试使用 resolvectl revert (systemd-resolved)
	if err := resetDNSResolvectl(); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsLinux-02"}, "")
		return nil
	}

	// 2. 尝试使用 nmcli (NetworkManager)
	if err := resetDNSNmcli(); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsLinux-03"}, "")
		return nil
	}

	// 3. 兜底方案：清空 /etc/resolv.conf (由系统自动重新生成或保持为空)
	return resetDNSResolvConf()
}

// --- 方案 1: resolvectl revert ---
func resetDNSResolvectl() error {
	iface, err := defaultNetworkInterface()
	if err != nil {
		return err
	}

	// 'revert' 命令会撤销所有通过 resolvectl 设置的每接口(per-interface)配置
	// 并恢复到系统默认值（通常是 DHCP 分配的 DNS）
	cmd := exec.Command("resolvectl", "revert", iface)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("resolvectl revert 失败: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// --- 方案 2: nmcli 还原 ---
func resetDNSNmcli() error {
	// 获取当前活跃连接
	out, err := exec.Command("nmcli", "-t", "-f", "NAME,STATE", "con", "show", "--active").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nmcli 获取连接失败")
	}

	var anyOK bool
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) < 2 || strings.TrimSpace(parts[1]) != "activated" {
			continue
		}
		connName := strings.TrimSpace(parts[0])

		// 1. 清空手动设置的 DNS
		// 2. 将 ipv4.ignore-auto-dns 设为 no，重新允许从 DHCP 获取 DNS
		exec.Command("nmcli", "con", "mod", connName, "ipv4.dns", "").Run()
		cmd := exec.Command("nmcli", "con", "mod", connName, "ipv4.ignore-auto-dns", "no")

		if err := cmd.Run(); err == nil {
			// 重新拉起连接以生效
			_ = exec.Command("nmcli", "con", "up", connName).Run()
			anyOK = true
		}
	}

	if !anyOK {
		return fmt.Errorf("nmcli 未能成功还原任何活跃连接")
	}
	return nil
}

// --- 方案 3: 暴力清空 /etc/resolv.conf ---
func resetDNSResolvConf() error {
	// 在没有 resolved 或 NetworkManager 的老系统中
	// 清空文件通常会让解析器尝试使用默认网关或本地缓存
	// 或者等待系统服务(如 dhclient) 重新写入该文件
	err := os.WriteFile("/etc/resolv.conf", []byte("# DNS reset by tool\n"), 0644)
	if err != nil {
		return fmt.Errorf("无法清空 /etc/resolv.conf: %w", err)
	}
	return nil
}
