//go:build !windows

package main

// 非 Windows：始终认为进程存活（当前项目仅 Windows）。
func isProcessAlive(pid int) bool { return true }
