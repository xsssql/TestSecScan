//go:build darwin

package linuxMacWin

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var scutilNameserverRe = regexp.MustCompile(`nameserver\[\d+\]\s*:\s*([0-9a-fA-F.:]+)`)

// GetDNSServers 读取当前系统 DNS（macOS）：scutil --dns 的 resolver nameserver 行（去重）；
// scutil 不可用时兜底 /etc/resolv.conf（macOS 同样存在，但内容可能不含动态下发 DNS）。
func GetDNSServers() ([]string, error) {
	out, err := exec.Command("scutil", "--dns").Output()
	if err == nil {
		var ips []string
		for _, m := range scutilNameserverRe.FindAllStringSubmatch(string(out), -1) {
			ips = append(ips, m[1])
		}
		if len(ips) > 0 {
			return dedupLines(strings.Join(ips, "\n")), nil
		}
	}
	raw, rerr := os.ReadFile("/etc/resolv.conf")
	if rerr != nil {
		if err != nil {
			return nil, err
		}
		return nil, rerr
	}
	return parseResolvConfNameservers(string(raw)), nil
}
