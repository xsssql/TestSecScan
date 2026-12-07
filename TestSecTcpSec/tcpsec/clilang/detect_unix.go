//go:build !windows && !darwin

package clilang

// detect_unix.go —— Linux/BSD 系统语言探测（2026-11-04 新增）
//
// 先看 LC_ALL/LC_MESSAGES/LANG；都没有时读 /etc/locale.conf（systemd）与
// /etc/default/locale（Debian/Ubuntu）。容器里三个都为空时返回 ""，由 Detect 回落 en。

import (
	"os"
	"strings"
)

func detectSystemLocale() string {
	if v := firstEnvLocale(); v != "" {
		return v
	}
	for _, path := range []string{"/etc/locale.conf", "/etc/default/locale"} {
		if v := langFromLocaleFile(path); v != "" {
			return v
		}
	}
	return ""
}

// langFromLocaleFile 从 KEY=VALUE 形式的环境文件里取 LANG（去掉引号）。
func langFromLocaleFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "LANG" {
			continue
		}
		val = strings.Trim(strings.TrimSpace(val), "\"'")
		if Normalize(val) != "" {
			return val
		}
	}
	return ""
}

// SetupConsoleUTF8 非 Windows 平台无需处理控制台代码页。
func SetupConsoleUTF8() {}
