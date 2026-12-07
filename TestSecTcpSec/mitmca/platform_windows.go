//go:build windows

package mitmca

// platformInstaller 返回 Windows 平台的安装实现（见 trust_windows.go）
func platformInstaller(certPath string) func() *InstallResult {
	return func() *InstallResult { return installWindows(certPath) }
}
