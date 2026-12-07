//go:build windows

package selfpush

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// waitProcessExit 轮询等待进程退出；查询失败按“已退出”处理（避免卡死 helper）。
func waitProcessExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAliveWindows(pid) {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func processAliveWindows(pid int) bool {
	out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV").Output()
	if err != nil {
		return false
	}
	want := `"` + strconv.Itoa(pid) + `"`
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}
