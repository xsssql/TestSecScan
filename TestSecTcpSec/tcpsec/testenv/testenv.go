// Package testenv —— 三端单测的运行根隔离（2026-10-03 新增）。
//
// 为什么存在：三端 GetDIr 已切换为 tcpsec.ResolveRoot 统一解析（md/打包与路径方案.md 第三节）。
// 测试若不隔离，测试首次访问配置就会按"仓库标记"解析到真实模块目录，把默认值写进真实
// CtlConfig/ScanConfig/AiConfig（2026-09-19 真机事故：跑一次 go test 建出 140KB 配置副本）。
//
// 为什么用 TSS_ROOT 而不是 chdir：chdir 到临时目录会破坏测试里"相对包目录读 fixture"的
// 既有写法（go test 的 CWD 是包目录，大量测试依赖这一点）；TSS_ROOT 在解析链里优先级最高，
// 只决定 GetDIr 的落点，CWD 保持包目录不动，隔离与兼容兼得。临时目录在测试结束后删除。
//
// 用法（在包内任一 _test.go 中）：
//
//	func TestMain(m *testing.M) { testenv.Use(m) }
package testenv

import (
	"os"
	"testing"
)

// Use 供 TestMain 调用：把 TSS_ROOT 指向一次性临时目录并运行全部测试，结束后清理。
func Use(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) (code int) {
	dir, err := os.MkdirTemp("", "tss_test_root_")
	if err != nil {
		// 建不出临时目录：退回原行为让测试照常跑（此时配置会落到解析链的常规落点）
		return m.Run()
	}
	_ = os.Setenv("TSS_ROOT", dir)
	code = m.Run()
	_ = os.Unsetenv("TSS_ROOT")
	_ = os.RemoveAll(dir)
	return code
}
