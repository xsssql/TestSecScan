//go:build darwin

package linuxMacWin

import (
	"bufio"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"os"
	"os/exec"
	"strings"
)

// resetSystemDNS 是 macOS 平台的 DNS 还原入口。
func resetSystemDNS() error {
	return platformResetDNS()
}

// platformSetDNS 是 macOS 平台的 DNS 设置入口。
//
// 尝试顺序：
//  1. networksetup -setdnsservers（最标准，需 sudo）
//  2. 写 /etc/resolv.conf（部分场景生效，如未被 mDNSResponder 覆盖时）
func platformSetDNS(servers []string) error {
	if err := setDNSMacNetworksetup(servers); err == nil {
		return nil
	}
	return setDNSResolvConf(servers)
}

// setDNSMacNetworksetup 枚举所有网络服务并逐一设置 DNS。
func setDNSMacNetworksetup(servers []string) error {
	out, err := exec.Command("networksetup", "-listallnetworkservices").CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup -listallnetworkservices 失败: %s", out)
	}

	var anyOK bool
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		svc := strings.TrimSpace(scanner.Text())
		// 跳过空行和被禁用的服务（前缀 *）
		if svc == "" || strings.HasPrefix(svc, "*") {
			continue
		}
		// -setdnsservers <service> <ip1> [ip2 ...]
		args := append([]string{"-setdnsservers", svc}, servers...)
		if out2, err2 := exec.Command("networksetup", args...).CombinedOutput(); err2 != nil {
			// 单个服务失败不中断，继续设置其他服务
			_ = out2
			continue
		}
		anyOK = true
	}
	if !anyOK {
		return fmt.Errorf("networksetup: 所有网络服务均设置失败")
	}
	return nil
}

func platformResetDNS() error {
	conf.LogDebug(conf.LogOption{LangKey: "scan.DnsMac-01"}, "")

	// 1. 尝试使用 networksetup 还原所有服务
	if err := resetDNSMacNetworksetup(); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsMac-02"}, "")
		return nil
	}

	// 2. 兜底方案：清空 /etc/resolv.conf
	return resetDNSResolvConf()
}

// --- 方案 1: networksetup 还原 ---
func resetDNSMacNetworksetup() error {
	// 获取所有网络服务列表
	out, err := exec.Command("networksetup", "-listallnetworkservices").CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup -listallnetworkservices 失败: %s", out)
	}

	var anyOK bool
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		svc := strings.TrimSpace(scanner.Text())

		// 忽略空行、标题提示（含有 asterisk 的行通常是说明）以及被禁用的服务（前缀 *）
		if svc == "" || strings.HasPrefix(svc, "*") || strings.Contains(svc, "An asterisk") {
			continue
		}

		// 在 macOS 中，将 DNS 设置为 "Empty" 字符串会清除所有手动设置的 DNS
		// 并让该网卡重新遵循 DHCP 或 BootP 获取到的 DNS。
		cmd := exec.Command("networksetup", "-setdnsservers", svc, "Empty")
		if err := cmd.Run(); err == nil {
			anyOK = true
		}
	}

	if !anyOK {
		return fmt.Errorf("networksetup: 未能还原任何活跃的网络服务")
	}
	return nil
}

// --- 方案 2: 还原 /etc/resolv.conf ---
func resetDNSResolvConf() error {
	// macOS 的 /etc/resolv.conf 通常由 mDNSResponder 动态维护。
	// 如果之前手动覆盖了它，将其重置为初始注释状态，
	// 系统通常会在网络状态变化时重新生成它。
	content := "# DNS reset by tool\n"
	err := os.WriteFile("/etc/resolv.conf", []byte(content), 0644)
	if err != nil {
		return fmt.Errorf("无法清空 /etc/resolv.conf: %w", err)
	}
	return nil
}

// setDNSResolvConf 不在本文件声明：darwin 复用 ResolvConfUnix.go（//go:build linux || darwin）
// 的实现——它读取现有 resolv.conf 并保留非 nameserver 行，比本文件曾有的简陋整写版更安全。
// 此前两处重复声明 + 本文件漏 import "os" 导致 darwin 全架构编译失败（2026-10-03 修正，
// 见 CLAUDE.md 3.443/3.445；三端 linuxMacWin 包各有一份同样的坏文件）。
