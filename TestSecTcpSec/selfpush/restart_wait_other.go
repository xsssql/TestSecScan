//go:build !windows

package selfpush

import (
	"errors"
	"syscall"
	"time"
)

// waitProcessExit 轮询等待进程退出（kill(pid,0) 探活，EPERM 视为仍存活）。
func waitProcessExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAliveUnix(pid) {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func processAliveUnix(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}
