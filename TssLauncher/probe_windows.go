//go:build windows

package main

import (
	"os/exec"
	"strconv"
	"strings"
)

// isProcessAlive 判断 pid 进程是否仍存活。
// 用 tasklist /FI "PID eq N" 查，匹配到该行即存活；找不到即已退出。
// 相比 OpenProcess(GetExitCodeProcess)，tasklist 更稳：进程句柄可能被占用/权限拒绝时
// OpenProcess 会误判，而 tasklist 只按名称+PID 查，普通权限即可。
func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	out, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH").Output()
	if err != nil {
		// tasklist 找不到进程时也可能返回非零？此处按输出判空兜底
		s := string(out)
		return strings.Contains(s, strconv.Itoa(pid)) && !strings.Contains(s, "INFO:")
	}
	s := string(out)
	// 正常输出形如 "cmd.exe 1234 ..."；找不到时是 "INFO: 没有运行的任务匹配指定标准。"
	return strings.Contains(s, strconv.Itoa(pid)) && !strings.Contains(s, "INFO:")
}
