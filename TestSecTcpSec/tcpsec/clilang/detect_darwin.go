//go:build darwin

package clilang

// detect_darwin.go —— macOS 系统语言探测（2026-11-04 新增）
//
// 顺序：LC_ALL/LC_MESSAGES/LANG → AppleLocale → `defaults read -g AppleLocale`。
// launchd 拉起的进程常常没有 LANG，所以 AppleLocale/ defaults 兜底是必要的。
// 命令加 1 秒超时，避免异常环境把 CLI 启动卡住。

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

func detectSystemLocale() string {
	if v := firstEnvLocale(); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("AppleLocale")); v != "" {
		return v
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// SetupConsoleUTF8 非 Windows 平台无需处理控制台代码页。
func SetupConsoleUTF8() {}
