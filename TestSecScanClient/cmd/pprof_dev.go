//go:build pprof

package main

import (
	_ "net/http/pprof"
)

// 仅开发构建启用（`go build -tags pprof`）。
// 本文件只导入 pprof（注册处理器）并置开关；监听在 main 文件的 startPprof 中，
// 保证“单文件 go build”也能编译。发布构建不编译本文件，6061 不会监听。
func init() {
	pprofEnabled = true
}
