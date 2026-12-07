//go:build windows

package scanFun

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// configDetachedProcess Windows：让子进程脱离父进程的作业对象，并拥有自己独立的控制台窗口。
// CREATE_NEW_CONSOLE（2026-09-06 由 DETACHED_PROCESS 改为）：子进程获得独立可见的控制台窗口，
// 任务管理器/任务栏可见（此前 DETACHED 无窗口导致重启后进程在任务管理器里不可见、难以排查）；
// 标准流仍重定向到 restart-child.log，与控制台互不影响。CREATE_BREAKAWAY_FROM_JOB 在父进程
// 所在作业不允许脱离时会使 Start 失败（调用方会降级为 configDetachedNoJob 不脱离重试）；
// 成功脱离后，父进程退出（GoLand 等启动器结束运行会话/回收控制台管道）不影响子进程运行。
func configDetachedProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NEW_CONSOLE | windows.CREATE_BREAKAWAY_FROM_JOB,
	}
}

// configDetachedNoJob Windows：不脱离作业对象的重启（作业不允许脱离时的降级方案）——
// 仍使用 CREATE_NEW_CONSOLE + 新进程组（子进程有自己独立的控制台窗口，不继承父进程控制台）；
// 若作业带 KILL_ON_JOB_CLOSE，父进程退出时子进程会被作业回收，此时表现为「重启后节点下线」，
// 需改用正式部署的 exe（非 GoLand 临时构建）才能获得真正独立的重启。
func configDetachedNoJob(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NEW_CONSOLE,
	}
}
