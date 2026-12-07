//go:build !windows

package scanFun

// SystemProxyWindows_stub.go —— 非 Windows 平台的空实现（2026-10-15）
//
// Linux/macOS 上系统代理通常就写在环境变量里（本模块的 DetectSystemProxy 第一条路径已覆盖），
// 无需读取注册表；这里提供一个恒不命中的桩，保证 `systemProxyWindows` 在所有平台可编译。

// systemProxyWindows 非 Windows 平台恒不命中。
func systemProxyWindows() (string, bool) { return "", false }
