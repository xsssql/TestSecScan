//go:build windows

package linuxMacWin

import (
	"bufio"
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

var (
	dnsapi                    = windows.NewLazySystemDLL("dnsapi.dll")
	procSetInterfaceDnsConfig = dnsapi.NewProc("SetInterfaceDnsSettings")
)

type DNS_INTERFACE_SETTINGS struct {
	Version    uint32
	Flags      uint32
	NameServer *uint16
	SearchList *uint16
}

// Flags
const (
	DNS_SETTING_NAMESERVER = 0x1
)

// resetSystemDNS 是对外公开的还原函数，将所有网卡设为“自动获取 DNS”
func resetSystemDNS() error {
	return platformResetDNS()
}

// platformSetDNS 是 Windows 平台的 设置 DNS 设置入口。
//
// 尝试顺序：
//  1. 通过windows api直接操作
//  2. netsh（最通用，Vista+）
//  3. WMI Win32_NetworkAdapterConfiguration（纯 Go，无外部工具依赖）
//  4. 注册表（reg.exe 命令行写入，兜底）
func platformSetDNS(servers []string) error {
	// 尝试顺序：API -> Netsh -> WMI -> Registry

	// 1. API 方式 (增加了 Find() 检查防止 Panic)
	if err := procSetInterfaceDnsConfig.Find(); err == nil {
		if err := setDNSWindowsAPI(servers); err == nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-01"}, "")
			return nil
		}
	}

	// 2. Netsh 方式 (最稳的命令行兜底)
	if err := setDNSWindowsNetsh(servers); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-02"}, "")
		return nil
	}

	// 3. WMI 方式
	if err := setDNSWindowsWMI(servers); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-03"}, "")
		return nil
	}

	// 4. 注册表
	return setDNSWindowsRegistry(servers)
}

// 方案 1：API实现
func setDNSWindowsAPI(servers []string) error {
	adapters, err := getActiveAdapterGUIDs()
	if err != nil {
		return err
	}

	dnsStr := strings.Join(servers, ",")
	ptr, _ := syscall.UTF16PtrFromString(dnsStr)

	settings := DNS_INTERFACE_SETTINGS{
		Version:    1,
		Flags:      DNS_SETTING_NAMESERVER,
		NameServer: ptr,
	}

	var successCount int
	for _, guid := range adapters {
		// 注意：不要直接 call，已经由外层 platformSetDNS 确认了 Find() 成功
		ret, _, _ := procSetInterfaceDnsConfig.Call(
			uintptr(unsafe.Pointer(&guid)),
			uintptr(unsafe.Pointer(&settings)),
		)
		if ret == 0 {
			successCount++
		}
	}

	if successCount == 0 {
		return fmt.Errorf("API 模式下没有网卡设置成功")
	}
	return nil
}

// 获取网卡 GUID 的稳健方法
func getActiveAdapterGUIDs() ([]windows.GUID, error) {
	var size uint32 = 15000
	for {
		buf := make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_INCLUDE_PREFIX, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			var result []windows.GUID
			for addr := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); addr != nil; addr = addr.Next {
				if addr.OperStatus != windows.IfOperStatusUp || addr.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
					continue
				}
				// AdapterName 在这里就是 GUID 字符串
				name := windows.BytePtrToString(addr.AdapterName)
				if guid, err := windows.GUIDFromString("{" + name + "}"); err == nil {
					result = append(result, guid)
				}
			}
			return result, nil
		}
		if err == syscall.ERROR_BUFFER_OVERFLOW {
			continue
		}
		return nil, err
	}
}

// ---------- 方案 2：netsh ----------
func setDNSWindowsNetsh(servers []string) error {
	ifaces, _ := getWindowsActiveInterfaces()
	if len(ifaces) == 0 {
		return fmt.Errorf("未找到活动的网络接口")
	}

	for _, iface := range ifaces {
		// 设置主 DNS
		cmd1 := exec.Command("netsh", "interface", "ip", "set", "dns", fmt.Sprintf("name=\"%s\"", iface), "static", servers[0], "primary")
		if err := cmd1.Run(); err != nil {
			continue
		}
		// 设置备 DNS
		cmd2 := exec.Command("netsh", "interface", "ip", "add", "dns", fmt.Sprintf("name=\"%s\"", iface), servers[1], "index=2")
		_ = cmd2.Run()
	}
	return nil
}

// getWindowsActiveInterfaces 返回当前已连接的网卡名列表。
func getWindowsActiveInterfaces() ([]string, error) {
	out, err := exec.Command("netsh", "interface", "show", "interface").CombinedOutput()
	if err != nil {
		return nil, err
	}
	var ifaces []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "Connected") {
			parts := strings.Fields(line)
			if len(parts) >= 4 {
				// 网卡名可能带空格，需要截取后面所有部分
				ifaces = append(ifaces, strings.Join(parts[3:], " "))
			}
		}
	}
	return ifaces, nil
}

// ---------- 方案 3：WMI（纯 Go syscall，无需 COM 库） ----------
//
// 通过 WMI 查询 Win32_NetworkAdapterConfiguration，
// 调用 SetDNSServerSearchOrder 方法完成设置。
// 使用 windows.CoInitializeEx + IDispatch 调用实现，
// 不依赖任何第三方 WMI 包，可交叉编译。

// wmiSetDNS 通过 PowerShell 调用 WMI，这样可以避免直接操作 COM 接口的复杂性，
// 同时仍然使用 WMI 底层，兼容 Windows 7+。
// 注意：这里使用 PowerShell 作为 WMI 调用的载体（不是独立方案），
// 若 PowerShell 不可用则返回错误由上层 registry 兜底。
func setDNSWindowsWMI(servers []string) error {
	dnsServers := fmt.Sprintf("'%s','%s'", servers[0], servers[1])
	script := fmt.Sprintf(`$adapters = Get-WmiObject Win32_NetworkAdapterConfiguration -Filter "IPEnabled = True"; foreach($a in $adapters){ $a.SetDNSServerSearchOrder(@(%s)) }`, dnsServers)
	return exec.Command("powershell", "-Command", script).Run()
}

// ---------- 方案 4：注册表（reg.exe） ----------
func setDNSWindowsRegistry(servers []string) error {
	keyPath := `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return err
	}
	defer k.Close()

	subKeys, _ := k.ReadSubKeyNames(-1)
	dnsVal := strings.Join(servers, ",")

	for _, sub := range subKeys {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath+`\`+sub, registry.SET_VALUE)
		if err != nil {
			continue
		}
		_ = sk.SetStringValue("NameServer", dnsVal)
		_ = sk.SetStringValue("DhcpNameServer", dnsVal)
		sk.Close()
	}
	return nil
}

func platformResetDNS() error {
	conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-04"}, "")

	// 1. API 方式 (Win 10 1809+)
	if err := procSetInterfaceDnsConfig.Find(); err == nil {
		if err := resetDNSWindowsAPI(); err == nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-05"}, "")
			return nil
		}
	}

	// 2. Netsh 方式 (最通用)
	if err := resetDNSWindowsNetsh(); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-06"}, "")
		return nil
	}

	// 3. WMI 方式
	if err := resetDNSWindowsWMI(); err == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.DnsWindows-07"}, "")
		return nil
	}

	// 4. 注册表方式
	return resetDNSWindowsRegistry()
}

// --- 方案 1: API 还原 ---
func resetDNSWindowsAPI() error {
	adapters, err := getActiveAdapterGUIDs()
	if err != nil {
		return err
	}

	// NameServer 传 nil 即代表清空静态设置，回归系统默认(DHCP)
	settings := DNS_INTERFACE_SETTINGS{
		Version:    1,
		Flags:      DNS_SETTING_NAMESERVER,
		NameServer: nil,
	}

	var successCount int
	for _, guid := range adapters {
		ret, _, _ := procSetInterfaceDnsConfig.Call(
			uintptr(unsafe.Pointer(&guid)),
			uintptr(unsafe.Pointer(&settings)),
		)
		if ret == 0 {
			successCount++
		}
	}

	if successCount == 0 {
		return fmt.Errorf("API 模式下没有网卡还原成功")
	}
	return nil
}

// --- 方案 2: Netsh 还原 ---
func resetDNSWindowsNetsh() error {
	ifaces, _ := getWindowsActiveInterfaces()
	if len(ifaces) == 0 {
		return fmt.Errorf("未找到活动的网络接口")
	}

	success := false
	for _, iface := range ifaces {
		// source=dhcp 会直接将该接口转为自动获取模式
		cmd := exec.Command("netsh", "interface", "ip", "set", "dns", fmt.Sprintf("name=\"%s\"", iface), "source=dhcp")
		if err := cmd.Run(); err == nil {
			success = true
		}
	}

	if !success {
		return fmt.Errorf("netsh 还原失败")
	}
	return nil
}

// --- 方案 3: WMI 还原 ---
func resetDNSWindowsWMI() error {
	// 在 WMI 中，不带参数调用 SetDNSServerSearchOrder() 或传 $null 即可清空并启用 DHCP DNS
	script := `$adapters = Get-WmiObject Win32_NetworkAdapterConfiguration -Filter "IPEnabled = True"; foreach($a in $adapters){ $a.SetDNSServerSearchOrder() }`
	return exec.Command("powershell", "-Command", script).Run()
}

// --- 方案 4: 注册表还原 ---
func resetDNSWindowsRegistry() error {
	keyPath := `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return err
	}
	defer k.Close()

	subKeys, _ := k.ReadSubKeyNames(-1)

	for _, sub := range subKeys {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath+`\`+sub, registry.SET_VALUE)
		if err != nil {
			continue
		}
		// 清空静态 DNS 字段
		_ = sk.SetStringValue("NameServer", "")
		_ = sk.DeleteValue("DhcpNameServer") // 移除覆盖值，让系统重新从 DHCP 获取
		sk.Close()
	}
	return nil
}
