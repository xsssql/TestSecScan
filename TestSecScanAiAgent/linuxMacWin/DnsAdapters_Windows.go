//go:build windows

package linuxMacWin

// DnsAdapters_Windows.go —— Windows 按网卡读写 DNS：
// 读（2026-09-28 重写）：GetAdaptersAddresses 原生 API（x/sys/windows，UTF-16 直转无
//     编码问题）枚举**所有活跃(Up)非回环网卡**（含 DNS 为空的——旧 PowerShell 口径
//     Where ServerAddresses.Count>0 会把自动获取外的网卡全部滤掉，多网卡机器只显示
//     少数几张）。Name 取网卡**描述**（InterfaceDescription，一般为英文，如
//     "Intel(R) I211 Gigabit Network Connection"；为空回退连接名 FriendlyName）。
//     此前的 PowerShell Get-DnsClientServerAddress 口径有三处硬伤，均已废弃：
//     ① ConvertTo-Json 输出编码跟随系统 ANSI 代码页（中文系统 GBK），Go 按 UTF-8
//       解码必乱码（"以太网" → "??̫??"）；② InterfaceAlias 是本地化连接名；
//     ③ 只返回已配置 DNS 的网卡；④ PowerShell 冷启动慢、偶发被策略/杀软干扰。
// 写：Set-DnsClientServerAddress —— 优先 -InterfaceIndex 定位（InterfaceAlias 可能
//     重名或含特殊字符），否则退回 -InterfaceAlias；清空时用 -ResetServerAddresses
//     还原为自动获取(DHCP)；写后 ipconfig /flushdns。

import (
	"os/exec"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GetDNSAdapters 枚举所有活跃网卡的当前生效 DNS（IPv4；含 DNS 为空的网卡=自动获取）。
func GetDNSAdapters() ([]DNSAdapter, error) {
	const initialSize = 16 * 1024
	size := uint32(initialSize)
	var buf []byte
	for tries := 0; ; tries++ {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_INET,
			windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST,
			0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW || tries >= 2 {
			return nil, err
		}
		// ERROR_BUFFER_OVERFLOW 时 size 已被更新为所需大小，重试
	}

	var out []DNSAdapter
	for aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); aa != nil; aa = aa.Next {
		if aa.OperStatus != windows.IfOperStatusUp || aa.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		name := windows.UTF16PtrToString(aa.Description)
		if name == "" {
			name = windows.UTF16PtrToString(aa.FriendlyName)
		}
		if name == "" {
			continue
		}
		var dns []string
		seen := map[string]bool{}
		for sa := aa.FirstDnsServerAddress; sa != nil; sa = sa.Next {
			if sa.Address.Sockaddr == nil {
				continue
			}
			ip := sa.Address.IP()
			if ip == nil {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				s := ip4.String()
				if !seen[s] {
					seen[s] = true
					dns = append(dns, s)
				}
			}
		}
		out = append(out, DNSAdapter{Name: name, Index: int(aa.IfIndex), Dns: dns})
	}
	return out, nil
}

// SetDNSAdapter 对指定网卡定向设置 DNS（servers 为空 = 还原自动获取）。
func SetDNSAdapter(a DNSAdapter, servers []string) error {
	// 全局兜底条目：退回既有"对当前有 DNS 的接口统一设置"逻辑
	if a.Name == DNSAdapterGlobalName {
		return SetDNSServers(strings.Join(servers, "\n"))
	}
	locator := "-InterfaceAlias"
	value := a.Name
	if a.Index > 0 {
		locator = "-InterfaceIndex"
		value = strconv.Itoa(a.Index)
	}
	var script string
	cleaned := make([]string, 0, len(servers))
	for _, s := range servers {
		if s = strings.TrimSpace(s); s != "" {
			cleaned = append(cleaned, `"`+strings.ReplaceAll(s, `"`, ``)+`"`)
		}
	}
	if len(cleaned) == 0 {
		script = "Set-DnsClientServerAddress " + locator + " " + value + " -ResetServerAddresses"
	} else {
		script = "Set-DnsClientServerAddress " + locator + " " + value + " -ServerAddresses @(" + strings.Join(cleaned, ",") + ")"
	}
	if err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).Run(); err != nil {
		return err
	}
	_ = exec.Command("ipconfig", "/flushdns").Run()
	return nil
}
