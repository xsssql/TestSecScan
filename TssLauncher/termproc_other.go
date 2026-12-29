// termproc_other.go —— 非 Windows 平台：终端 shell 不需要特殊启动标志。
//go:build !windows

package main

import "os/exec"

func setTermProcAttr(_ *exec.Cmd, _ bool) {}
