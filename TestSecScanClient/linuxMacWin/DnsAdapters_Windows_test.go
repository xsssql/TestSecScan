//go:build windows

package linuxMacWin

// DnsAdapters_Windows_test.go —— Windows 读取按网卡 DNS 的实机测试（2026-09-28）：
// 中文 Windows 上旧 PowerShell 口径会把网卡连接名以 GBK→UTF-8 解码成乱码
// （"以太网" → "??̫??"），且只返回已配置 DNS 的网卡。改原生 GetAdaptersAddresses
// 后用本测试锁定三个不变量：非空、网卡名无替换字符（无编码乱码）、Index 有效。

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGetDNSAdaptersWindows(t *testing.T) {
	list, err := GetDNSAdapters()
	if err != nil {
		t.Fatalf("GetDNSAdapters: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("期望枚举到活跃网卡（Up 且非回环），实际为空")
	}
	for _, a := range list {
		if a.Name == "" {
			t.Fatalf("网卡 Name 为空: %+v", a)
		}
		if !utf8.ValidString(a.Name) || strings.ContainsRune(a.Name, utf8.RuneError) {
			t.Errorf("网卡名含无效/替换字符（编码乱码）: %q", a.Name)
		}
		if a.Index <= 0 {
			t.Errorf("网卡 %q 的 Index 应 > 0，实际 %d", a.Name, a.Index)
		}
	}
	t.Logf("枚举到 %d 张活跃网卡：", len(list))
	for _, a := range list {
		t.Logf("  #%-3d %-58s dns=%v", a.Index, a.Name, a.Dns)
	}
}
