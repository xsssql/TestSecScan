//go:build !windows

package mitmca

// trust_unix.go —— macOS / Linux 信任库安装（2026-09-23 新增）
//
// 两条路线：
//   - macOS：`security add-trusted-cert` 写入**系统钥匙串**（-d 表示系统级，
//     对应 /Library/Keychains/System.keychain），需要 root，因此先直接跑、
//     被拒后再试 `sudo -n`（非交互 sudo；没配免密就立刻失败，不会卡住等密码）。
//   - Linux：按发行版挑目录 + 刷新命令，全部用系统自带工具，不引第三方依赖。

import (
	"fmt"
	"os"
	"path/filepath"
)

func installDarwin(certPath string) *InstallResult {
	res := &InstallResult{Method: "security"}

	// 1) 直接写系统钥匙串（当前已是 root 时可行）
	out, err := runQuiet("security", "add-trusted-cert", "-d", "-r", "trustRoot",
		"-k", "/Library/Keychains/System.keychain", certPath)
	if err == nil {
		res.OK = true
		res.Code = CodeOK
		res.Message = "已安装到系统钥匙串（所有用户与所有浏览器均生效）"
		return res
	}
	res.Tried = append(res.Tried, "security add-trusted-cert: "+out)

	// 2) 非交互 sudo（配了免密 sudo 的运维机器可直接装上）
	if which("sudo") {
		sudoOut, sudoErr := runQuiet("sudo", "-n", "security", "add-trusted-cert",
			"-d", "-r", "trustRoot", "-k", "/Library/Keychains/System.keychain", certPath)
		if sudoErr == nil {
			res.OK = true
			res.Code = CodeOK
			res.Method = "security+sudo"
			res.Message = "已通过 sudo 安装到系统钥匙串（所有用户与所有浏览器均生效）"
			return res
		}
		res.Tried = append(res.Tried, "sudo -n security: "+sudoOut)
	}

	// 3) 退到当前用户登录钥匙串：无需 root，Safari/Chrome 生效（Firefox 需单独导入）
	userKeychain := userLoginKeychain()
	if userKeychain != "" {
		if userOut, userErr := runQuiet("security", "add-trusted-cert", "-r", "trustRoot",
			"-k", userKeychain, certPath); userErr == nil {
			res.OK = true
			res.Code = CodeOKUser
			res.Method = "security+login-keychain"
			res.Message = "已安装到当前用户登录钥匙串。注意：仅对当前用户生效，" +
				"如需系统级生效请用 sudo 重试，Firefox 需在浏览器内单独导入"
			return res
		} else {
			res.Tried = append(res.Tried, "security login-keychain: "+userOut)
		}
	}

	// 三种提权路径都不通：给出可操作的结论（GUI 侧按 Code 渲染本地化文案）
	res.NeedRoot = true
	res.Code = CodeNeedRoot
	res.Message = "安装失败：写入系统钥匙串需要管理员（root）权限。" +
		"请以管理员/root 权限运行扫描节点程序（sudo 运行或配置免密 sudo）后重试，" +
		"或在下载页按 macOS 指引手动安装（双击证书 → 钥匙串访问 → 始终信任）"
	return res
}

// userLoginKeychain 当前用户的登录钥匙串路径（取不到时返回空串）
func userLoginKeychain() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	p := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	// 老版本 macOS 的名字
	legacy := filepath.Join(home, "Library", "Keychains", "login.keychain")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return ""
}

// linuxTrustTarget 一个发行版的"证书放进哪个目录 + 用什么命令刷新"
type linuxTrustTarget struct {
	// Dir 锚点证书目录（写需要 root）
	Dir string
	// Refresh 刷新系统信任库的命令
	Refresh []string
	// Name 展示用名称
	Name string
}

// linuxTrustTargets 按发行版优先级排列的候选
func linuxTrustTargets() []linuxTrustTarget {
	return []linuxTrustTarget{
		// Debian / Ubuntu
		{Dir: "/usr/local/share/ca-certificates", Refresh: []string{"update-ca-certificates"}, Name: "Debian/Ubuntu"},
		// RHEL / CentOS / Fedora / 统信 UOS / 麒麟
		{Dir: "/etc/pki/ca-trust/source/anchors", Refresh: []string{"update-ca-trust"}, Name: "RHEL/Fedora"},
		// Arch
		{Dir: "/etc/ca-certificates/trust-source/anchors", Refresh: []string{"trust", "extract-compat"}, Name: "Arch"},
		// openSUSE
		{Dir: "/etc/pki/trust/anchors", Refresh: []string{"update-ca-certificates"}, Name: "openSUSE"},
	}
}

func installLinux(certPath string) *InstallResult {
	res := &InstallResult{Method: "ca-certificates"}

	raw, err := os.ReadFile(certPath)
	if err != nil {
		res.Message = fmt.Sprintf("读取根证书失败: %v", err)
		return res
	}

	permDenied := false
	for _, t := range linuxTrustTargets() {
		if !dirExists(t.Dir) && !dirExists(filepath.Dir(t.Dir)) {
			continue // 本发行版没有这个目录，跳过
		}

		dst := filepath.Join(t.Dir, CertFilePEM)
		if err := os.MkdirAll(t.Dir, 0o755); err != nil {
			res.Tried = append(res.Tried, fmt.Sprintf("%s: 创建目录失败 %v", t.Name, err))
			permDenied = permDenied || isPermissionErr(err, err.Error())
			continue
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			res.Tried = append(res.Tried, fmt.Sprintf("%s: 写入 %s 失败 %v", t.Name, dst, err))
			permDenied = permDenied || isPermissionErr(err, err.Error())
			continue
		}

		// 刷新信任库（部分精简镜像没有这些命令，此时"文件已就位"仍是有效进度，
		// 因此命令缺失只记入 Tried，不算失败）
		refreshOK := true
		refreshMsg := ""
		for _, cmd := range t.Refresh {
			if !which(cmd) {
				refreshOK = false
				refreshMsg = cmd + " 不存在"
				break
			}
		}
		if refreshOK {
			if out, err := runQuiet(t.Refresh[0], t.Refresh[1:]...); err != nil {
				res.Tried = append(res.Tried, fmt.Sprintf("%s: %s 失败: %s", t.Name, t.Refresh[0], out))
				// 刷新失败但文件已就位：视为部分成功，明确告知
				res.OK = true
				res.Code = CodeOKPartial
				res.Method = "ca-certificates(" + t.Name + ")"
				res.Message = fmt.Sprintf("证书已放入 %s，但刷新命令 %s 执行失败（%s），可能需要手动执行或重启相关服务",
					t.Dir, t.Refresh[0], err)
				return res
			}
		} else {
			res.Tried = append(res.Tried, fmt.Sprintf("%s: %s", t.Name, refreshMsg))
		}

		res.OK = true
		res.Code = CodeOK
		res.Method = "ca-certificates(" + t.Name + ")"
		res.Message = fmt.Sprintf("已安装到 %s 并刷新系统信任库（%s）", t.Dir, t.Name)
		return res
	}

	if permDenied {
		res.NeedRoot = true
		res.Code = CodeNeedRoot
		res.Message = "安装失败：写入系统证书目录需要管理员（root）权限。请以管理员/root 权限运行扫描节点程序后重试，" +
			"或在下载页按 Linux 指引手动安装（sudo cp + update-ca-certificates）"
		return res
	}

	res.Code = CodeFailed
	res.Message = "安装失败：未找到可用的系统证书目录。" +
		"请在下载页按 Linux 指引手动安装（把证书复制到 /usr/local/share/ca-certificates/ 后执行 update-ca-certificates）"
	return res
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
