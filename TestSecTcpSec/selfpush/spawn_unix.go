//go:build !windows

package selfpush

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// spawn_unix.go —— Linux/macOS 下把新进程"脱离"出去
//
// 与 Windows 的差别：这里只需要 Setsid（新会话 + 新进程组），
// 父进程退出（含被 systemd/终端收走 SIGHUP）时子进程不受影响。
//
// 为什么不用 `syscall.Exec`（直接替换进程镜像，看似更干净）：
// Exec 会**接管当前进程**，于是"改名自己 → 放新文件"这两步必须在 Exec 之前完成 ——
// 而那时新进程还没起来，一旦 Exec 失败（新二进制不可执行）服务就没了，
// 没有任何回滚机会。spawn + 退出保留了"起不来就回滚"的能力，与 Windows 路径也一致。
func SpawnDetached(exe string, args []string, logPath string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if logPath != "" {
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
			defer f.Close()
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法拉起新进程 %s: %w", exe, err)
	}
	return nil
}
