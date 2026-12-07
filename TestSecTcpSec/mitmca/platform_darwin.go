//go:build darwin

package mitmca

// platformInstaller 返回 macOS 平台的安装实现（见 trust_unix.go）
func platformInstaller(certPath string) func() *InstallResult {
	return func() *InstallResult { return installDarwin(certPath) }
}
