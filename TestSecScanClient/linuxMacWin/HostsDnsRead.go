package linuxMacWin

// HostsDnsRead.go —— Hosts/DNS 读取与整文覆盖（2026-09-27，HostsDnsOp 指令链路）：
// 此前本包只有"写"（SetHosts 合并 / SetDNSServers），没有"读"——Hosts/DNS 管理工具插件
// 需要先读出目标节点当前值再编辑保存。GetDNSServers 按平台分文件实现（DnsRead_*.go）。

import (
	"os"
	"strings"
)

// GetHosts 读取当前系统 hosts 文件全文。
func GetHosts() (string, error) {
	raw, err := os.ReadFile(hostsPath())
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// WriteHostsContent 用给定内容**整文覆盖** hosts（与 SetHosts 的合并语义不同：
// 插件编辑保存=所见即所写，用户删掉的条目才会真正消失）。
//
// 2026-10-14 加固：
//   - 空/纯空白内容 = no-op（"hosts 变空"永远不是合法状态；插件侧保存前已判空，
//     这里再加一道，任何调用方漏判都不会把系统 hosts 写空）；
//   - 写前取 hostsMu（与 SetHosts 互斥，避免与合并写并发时互相截断）；
//   - 走 writeHostsAtomic（临时文件 + fsync + rename，保留原文件权限）。
func WriteHostsContent(content string) error {
	return writeHostsContentAt(hostsPath(), content)
}

// writeHostsContentAt 是 WriteHostsContent 的实现体（path 可注入，便于单测）。
func writeHostsContentAt(path, content string) error {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	hostsMu.Lock()
	defer hostsMu.Unlock()
	if err := writeHostsAtomic(path, content); err != nil {
		return err
	}
	// 临时 Hosts 叠层窗口内的整文覆盖：记录后在窗口结束时回放（整文覆盖语义 = 以它为准）。
	recordHostsOp(hostsOpWhole, content)
	return nil
}

// dedupLines 按行去重（去空行/首尾空白），保持出现顺序。
func dedupLines(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}

// parseResolvConfNameservers 从 resolv.conf 文本取 nameserver 列表（Linux 直读；macOS 兜底）。
func parseResolvConfNameservers(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[0] == "nameserver" {
			out = append(out, fields[1])
		}
	}
	return dedupLines(strings.Join(out, "\n"))
}
