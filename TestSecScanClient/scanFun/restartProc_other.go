//go:build !windows

package scanFun

import "os/exec"

// configDetachedProcess 非 Windows：子进程天然独立于父进程，无需特殊处理。
func configDetachedProcess(_ *exec.Cmd) {}

// configDetachedNoJob 非 Windows：同 configDetachedProcess，无需特殊处理。
func configDetachedNoJob(_ *exec.Cmd) {}
