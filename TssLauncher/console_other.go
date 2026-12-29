//go:build !windows

// 非 Windows 平台：控制台输出按 UTF-8 原样通过。
package main

func decodeConsoleLine(b []byte) string { return string(b) }
