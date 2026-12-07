// Package sysnet provides cross-platform system DNS and hosts file management.
// Supported platforms: Windows, macOS (darwin), Linux.
//
// Each operation tries multiple strategies in order, falling back to the next
// if the previous one fails (e.g. missing tool, insufficient permissions).
package linuxMacWin

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ============================================================
// DNS 入口
// ============================================================

// windowsDNSLimit 是 Windows 每张网卡支持的最大 DNS 服务器数量。
const windowsDNSLimit = 2

// prepareDNSServers 根据平台规则处理 DNS 列表：
//   - Windows：最多保留前 2 个；若只有 1 个则主备设为同一个
//   - 其他平台：原样返回
func prepareDNSServers(servers []string) []string {
	// 非 Windows 直接返回（你原逻辑）
	if runtime.GOOS != "windows" {
		return cleanDNSServers(servers)
	}

	clean := cleanDNSServers(servers)

	switch len(clean) {
	case 0:
		return clean
	case 1:
		// 主备都设为同一个 IP
		return []string{clean[0], clean[0]}
	default:
		// 只取前两个
		if len(clean) > windowsDNSLimit {
			return clean[:windowsDNSLimit]
		}
		return clean
	}
}

// cleanDNSServers 去重、删除空格、ip地址校验
func cleanDNSServers(servers []string) []string {
	seen := make(map[string]struct{})
	var result []string

	for _, s := range servers {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}

		ip := net.ParseIP(s)
		if ip == nil {
			continue // 非法 IP 直接丢弃
		}

		normalized := ip.String() // 统一格式（IPv6 也会规范化）

		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}
		result = append(result, normalized)
	}

	return result
}

// SetDNSServers 修改系统 DNS 服务器。
//
// servers 为 DNS 服务器 IP 地址列表（仅 IP，不含端口）。
//
// Windows 注意事项：
//   - 只取前 2 个（Windows 每张网卡仅支持 2 个 DNS）
//   - 若只提供 1 个，主 DNS 与备用 DNS 均设为同一个 IP
//
// 每个平台依次尝试多个方案，前一个失败后自动回退到下一个。
func SetDNSServers(servers string) error {
	servers = strings.ReplaceAll(servers, "\r\n", "\n")
	servers = strings.ReplaceAll(servers, "\r", "")
	serversDnsArr := strings.Split(servers, "\n")

	if len(serversDnsArr) == 0 {
		return fmt.Errorf("servers 列表不能为空")
	}
	prepared := prepareDNSServers(serversDnsArr)
	err := platformSetDNS(prepared)
	flushDNS() //强制操作系统刷新 DNS 缓存
	return err
}

// flushDNS 强制操作系统刷新 DNS 缓存，确保修改立即生效。
func flushDNS() {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("ipconfig", "/flushdns").Run()
	case "darwin":
		_ = exec.Command("sudo", "killall", "-HUP", "mDNSResponder").Run()
	case "linux":
		// 尝试多种常见的 Linux DNS 缓存清理方式
		_ = exec.Command("resolvectl", "flush-caches").Run()
		_ = exec.Command("systemd-resolve", "--flush-caches").Run()
		_ = exec.Command("/etc/init.d/nscd", "restart").Run()
	}
}

// ClearDNSServers 清空DNS服务
func ClearDNSServers() error {
	err := resetSystemDNS()
	flushDNS() //强制操作系统刷新 DNS 缓存
	return err
}

// dnsClearSentinel 是「清空 DNS 服务器」的显式哨兵值（2026-10-14）。
//
// 「设置 > DNS 服务器」的语义从此与「设置 > Hosts」对齐：
//   - 留空（含纯空白）= 不做任何修改；
//   - 填 NULL（忽略大小写）= 清空 DNS（还原为自动获取/DHCP）；
//   - 其它 = 按行设置。
//
// 为什么需要哨兵：此前只有“非空才设置”一条规则，“留空”与“清空”无法区分，
// 用户想在界面上清掉 DNS 也无从表达；同时“留空被误当成清空”会把节点 DNS 打掉。
const dnsClearSentinel = "NULL"

// ApplyDNSSetting 按上面的语义应用一个「设置页 DNS 服务器」配置值。
// 空值返回 nil 且**不触碰** DNS；NULL 走 ClearDNSServers；其余走 SetDNSServers。
func ApplyDNSSetting(value string) error {
	clear, servers := parseDNSSetting(value)
	if clear {
		return ClearDNSServers()
	}
	if servers == "" {
		return nil
	}
	return SetDNSServers(servers)
}

// parseDNSSetting 解析配置值，纯函数便于单测（不触发任何系统调用）。
func parseDNSSetting(value string) (clear bool, servers string) {
	v := strings.TrimSpace(value)
	if v == "" {
		return false, ""
	}
	if strings.EqualFold(v, dnsClearSentinel) {
		return true, ""
	}
	return false, v
}

// ============================================================
// Hosts 文件操作
// ============================================================

// hostsPath 返回当前系统的 hosts 文件完整路径。
func hostsPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// HostsPath 导出本机 hosts 路径（2026-10-13）：插件目录沙箱的「能力门禁」要用它
// 做条目匹配 —— 插件在哪个端访问哪个文件，必须与环境对得上。与 hostsPath 同一实现。
func HostsPath() string { return hostsPath() }

// parseHostsLine 将一行 hosts 内容解析并规范化。
//
// 返回值：
//   - ip, domain：解析结果（小写）
//   - normalized：统一为 "ip\tdomain" 格式的字符串，作为去重 key 及最终写入内容
//   - isData：true 表示是有效数据行；false 表示是注释/空行，调用方应原样保留
func parseHostsLine(line string) (ip, domain, normalized string, isData bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", "", false
	}
	// 去掉行内注释部分
	if idx := strings.Index(trimmed, "#"); idx != -1 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	// 用 Fields 同时兼容空格和 tab 分隔
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return "", "", "", false
	}
	ip = strings.ToLower(fields[0])
	domain = strings.ToLower(fields[1])
	normalized = ip + "\t" + domain
	return ip, domain, normalized, true
}

// mergeHosts 将新条目与已有 hosts 文件内容合并，返回最终文件内容字符串。
//
// 合并规则（2026-10-14 修订）：
//  1. 去重键 = "ip\tdomain"（小写）；新条目本身先去重，并**规范化**为 tab 分隔格式；
//  2. 新条目插在**开头连续注释/空行块（header）之后、所有原有数据行之前**
//     —— 即"添加到 hosts 的最前面"；文件中已存在的同键条目被移除后由新条目取代
//     （等价于"已存在一模一样的条目则把它移到最前面"）；
//  3. ★原有数据行**保留原始文本**（别名、行内注释、原始分隔原样不动）。早前会把
//     每一行重写成 "ip\tdomain"，于是 `::1 localhost ip6-localhost ip6-loopback`
//     这类行里的别名被静默删掉 —— 这是"每次应用 hosts 都悄悄改坏用户文件"的
//     另一个来源，一并修掉；
//  4. 原有注释/空行原样保留；只要 existing 非空，返回结果就不会是空串
//     （避免"合并完把文件清空"）。
func mergeHosts(existing, newEntries string) string {
	// ---- 解析并去重新条目 ----
	seen := make(map[string]bool) // key = "ip\tdomain"
	var newFormatted []string

	for _, line := range splitLines(newEntries) {
		_, _, norm, ok := parseHostsLine(line)
		if !ok {
			continue // 新条目中的注释行忽略（不写入文件）
		}
		if seen[norm] {
			continue
		}
		seen[norm] = true
		newFormatted = append(newFormatted, norm)
	}

	// ---- 解析已有文件 ----
	existingLines := splitLines(existing)

	// 找出开头注释块（header）的结束位置：
	// 连续的空行或注释行构成 header，遇到第一个数据行即停止。
	headerEndIdx := 0
	for i, line := range existingLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			headerEndIdx = i + 1
		} else {
			break
		}
	}

	// 收集 header 之后的原有内容，跳过被新条目覆盖的数据行
	var existingBody []string
	for _, line := range existingLines[headerEndIdx:] {
		_, _, norm, ok := parseHostsLine(line)
		if !ok {
			// 注释行或空行：原样保留
			existingBody = append(existingBody, line)
			continue
		}
		if seen[norm] {
			continue // 新条目已包含，去重（旧行被新条目取代）
		}
		seen[norm] = true
		existingBody = append(existingBody, line) // ★保留原始行文本，不丢别名/行内注释
	}

	// ---- 拼装最终内容（丢弃全空片段，避免出现前导空行）----
	var segs []string
	if headerEndIdx > 0 {
		if h := strings.Join(existingLines[:headerEndIdx], "\n"); strings.TrimSpace(h) != "" {
			segs = append(segs, h)
		}
	}
	if len(newFormatted) > 0 {
		segs = append(segs, strings.Join(newFormatted, "\n"))
	}
	if len(existingBody) > 0 {
		if b := strings.Join(existingBody, "\n"); strings.TrimSpace(b) != "" {
			segs = append(segs, b)
		}
	}
	if len(segs) == 0 {
		return ""
	}
	return strings.TrimRight(strings.Join(segs, "\n"), "\n") + "\n"
}

// splitLines 统一处理 \r\n 和 \n 换行符后按行分割。
func splitLines(s string) []string {
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// hostsMu 串行化 hosts 的「读 → 改 → 写」整段。
//
// 为什么必须有：并发调用 SetHosts 时（Linux 节点上"任务启动 / 每次重新请求 /
// 配置广播"三条链路会同时应用 hosts），早先用的是 os.WriteFile —— 它**先截断再写入**，
// 另一个协程恰好在这个窗口里读文件就会读到空内容，于是按"空文件"合并 ⇒
// 用户原有条目被整片丢掉（表现为"hosts 被清空"，Linux 上最明显）。
// 加锁 + 换成"临时文件 + rename"的原子写后，读写双方都不可能看到中间态。
var hostsMu sync.Mutex

// readHostsStrict 严格读取 hosts 文件内容。
//
// 返回 existed=false 仅在**文件确实不存在**时（此时按空文件处理是安全的）；
// 其余任何读取错误（权限不足、被占用、路径异常…）一律返回 error。
//
// ★ 这里刻意不提供"读失败退化为空串"的语义：早前的 readFileOrEmpty 把读失败静默
// 转成 ""，随后 mergeHosts("", newEntries) 得到"只剩新条目"的内容并整文覆盖，
// 用户原有 hosts 被无声抹掉 —— 这正是本次要修的"hosts 被清空"根因之一。
func readHostsStrict(path string) (content string, existed bool, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return string(raw), true, nil
}

// writeHostsAtomic 原子写 hosts：同目录临时文件（沿用原文件权限）→ fsync → rename。
//
// rename 失败时（跨设备、或容器把 /etc/hosts 挂成 bind mount 会返回 EBUSY）
// 退回就地覆盖写 —— 此时调用方已持 hostsMu，进程内不会出现读半截的并发读者。
func writeHostsAtomic(path, content string) error {
	perm := os.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".hosts-tmp-*")
	if err != nil {
		// 目标目录不可写（如只读挂载）：退回原地覆盖，至少语义正确
		return os.WriteFile(path, []byte(content), perm)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	if _, err = tmp.WriteString(content); err != nil {
		return fmt.Errorf("写临时文件失败: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("同步临时文件失败: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	_ = os.Chmod(tmpPath, perm) // 保持与原 hosts 一致（os.CreateTemp 默认 0600）
	if err = os.Rename(tmpPath, path); err != nil {
		return os.WriteFile(path, []byte(content), perm)
	}
	return nil
}

// setHostsAt 是 SetHosts 的实现体（path 可注入，便于单测）。
func setHostsAt(path, newEntries string) error {
	// ★ 空值 = 不做任何修改。这条护栏放在最底层：无论哪个调用方（设置页 /
	// 任务级 / 配置广播 / 插件）漏判了空值，都不可能把 hosts 写空。
	if strings.TrimSpace(newEntries) == "" {
		return nil
	}

	hostsMu.Lock()
	defer hostsMu.Unlock()

	existing, _, err := readHostsStrict(path)
	if err != nil {
		// ★ 读失败时**绝不**按"空文件"合并写回：那会用新条目覆盖掉用户原有 hosts。
		return fmt.Errorf("读取 hosts 失败，已放弃写入以避免覆盖原有内容: %w", err)
	}

	content := mergeHosts(existing, newEntries)
	if strings.TrimSpace(content) == "" {
		// 合并结果为空（新条目无有效数据行、且原文件也为空）⇒ 不落地
		return fmt.Errorf("hosts 合并结果为空，已放弃写入以避免清空")
	}
	if err = writeHostsAtomic(path, content); err != nil {
		return err
	}
	// 若当前正处在「临时 Hosts 叠层」窗口内，记录本次写入：窗口结束时按记录回放，
	// 保证这次写入的条目不会随叠层一起被还原掉（见 HostsTemp.go）。
	recordHostsOp(hostsOpSet, newEntries)
	return nil
}

// SetHosts 将 newEntries（每行一条 hosts 记录）**合并**写入系统 hosts 文件。
//
// newEntries 中的条目：
//   - 支持空格或 tab 分隔 IP 与域名；
//   - 空/纯空白 ⇒ 直接返回 nil，不对 hosts 做任何修改；
//   - 自动去重（与已有条目一起去重，新条目优先），且写在新条目区的最前面；
//   - 写在原有文件头部注释之后。
//
// 安全性（2026-10-14 加固）：进程内互斥 + 严格读（读失败即放弃）+ 原子写。
func SetHosts(newEntries string) error {
	return setHostsAt(hostsPath(), newEntries)
}

// ClearHosts 清空系统 hosts 文件中的所有数据条目，但保留头部的注释、空行与回环条目。
// 写入策略与 SetHosts 一致（互斥 + 严格读 + 原子写）。
func ClearHosts() error {
	path := hostsPath()

	hostsMu.Lock()
	defer hostsMu.Unlock()

	existingContent, _, err := readHostsStrict(path)
	if err != nil {
		return fmt.Errorf("读取 hosts 失败，已放弃清空: %w", err)
	}
	if err = writeHostsAtomic(path, clearHostsContent(existingContent)); err != nil {
		return err
	}
	recordHostsOp(hostsOpClear, "")
	return nil
}

// clearHostsContent 过滤掉普通数据行，但保留注释、空行以及 localhost 回环条目。
func clearHostsContent(existing string) string {
	lines := splitLines(existing)
	var keptLines []string

	// 定义需要保护的本地回环白名单
	isLoopback := func(ip, domain string) bool {
		// 统一转小写（parseHostsLine 已经处理过小写，这里是双重保险）
		ip = strings.TrimSpace(strings.ToLower(ip))
		domain = strings.TrimSpace(strings.ToLower(domain))

		// 保护 IPv4 和 IPv6 的 localhost
		if domain == "localhost" {
			if ip == "127.0.0.1" || ip == "::1" || ip == "fe80::1%lo0" {
				return true
			}
		}
		return false
	}

	for _, line := range lines {
		ip, domain, norm, isData := parseHostsLine(line)

		if !isData {
			// 1. 保留注释和空行
			keptLines = append(keptLines, line)
		} else if isLoopback(ip, domain) {
			// 2. 保留白名单中的 localhost 条目（并规范化格式）
			keptLines = append(keptLines, norm)
		}
		// 其他普通的数据条目直接被“忽略”，从而达到清空效果
	}

	result := strings.Join(keptLines, "\n")
	if result != "" && !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	return result
}
