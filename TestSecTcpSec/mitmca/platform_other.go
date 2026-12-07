//go:build !windows && !darwin && !linux

package mitmca

// platformInstaller 其它 Unix（FreeBSD 等）：按 Linux 的目录约定尽力尝试。
//
// 这些平台不是官方部署目标，但保持"能编译、失败时给出可读提示"比编译不过更好。
func platformInstaller(certPath string) func() *InstallResult {
	return func() *InstallResult { return installLinux(certPath) }
}
