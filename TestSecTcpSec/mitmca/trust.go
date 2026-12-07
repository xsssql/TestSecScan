package mitmca

// trust.go —— 把根证书安装进**系统级"受信任的根证书颁发机构"**（2026-09-23 新增）
//
// ============================================================================
// 为什么要装到系统信任库
// ============================================================================
// MITM 抓包的前提是浏览器/系统信任这张根证书。让用户照着网页一步步手动导入
// （Windows 六步、macOS 钥匙串、Linux 复制文件 + update-ca-certificates）既慢又容易漏，
// 而且**多节点部署时每台机器都要装一遍**。这里提供一次调用、三平台自动完成。
//
// ============================================================================
// 各平台做法与"为什么要提权"
// ============================================================================
//
//	Windows  证书必须进 **LocalMachine\Root**（本机级）才会被所有用户与所有浏览器识别。
//	         实现走 cryptoapi（CertOpenStore/CertAddEncodedCertificateToStore，见
//	         trust_windows.go），与图形界面的"导入证书向导"是同一个 API；
//	         普通用户对本机级 Root 无写权限，需要管理员，失败时回落到 certutil。
//	macOS    系统钥匙串 /Library/Keychains/System.keychain 需要 root（security 命令 + sudo）；
//	         取不到 root 时给出明确提示（不静默失败）。
//	Linux    发行版差异大，按顺序尝试（都是现成工具，不引第三方依赖）：
//	           Debian/Ubuntu : /usr/local/share/ca-certificates/ + update-ca-certificates
//	           RHEL/CentOS   : /etc/pki/ca-trust/source/anchors/ + update-ca-trust
//	           Arch          : /etc/ca-certificates/trust-source/anchors/ + trust extract-compat
//	         写这些目录需要 root，同样在无权限时返回明确错误。
//
// 注意：Firefox 自带独立信任库，系统级安装对**新版 Firefox 也生效**（自 Firefox 128 起
// 默认启用 enterprise roots），但更老的版本仍需在浏览器里单独导入——下载页保留了该指引。
//
// ============================================================================
// 幂等性
// ============================================================================
// 重复安装同一张证书不会报错也不会产生重复条目（Windows 按指纹判重、macOS 用 -k 覆盖、
// Linux 覆盖同名文件后 rehash）。因此"自动安装"按钮可以放心连点。

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// InstallResult 一次安装尝试的结果（无论成败都返回，便于回传给 GUI 展示）。
type InstallResult struct {
	// OK 是否安装成功
	OK bool `json:"OK"`
	// Platform 实际生效的平台（windows/darwin/linux）
	Platform string `json:"Platform"`
	// Method 实际生效的方式（如 "cryptoapi"、"certutil"、"system-keychain"）
	Method string `json:"Method"`
	// NeedRoot 失败原因是否为"权限不足"
	NeedRoot bool `json:"NeedRoot"`
	// Code 结果短代码（**语言无关**，GUI 按界面语言渲染文案；见下方 Code* 常量）
	//
	// 为什么需要它（2026-10-16）：Message 是中文明细文案，经节点→控制器原样透传到 GUI ——
	// 英文界面下会露出中文（四端语言包约定：界面文案必须按查看者语言渲染）。
	// 故结果带短代码，文案在 GUI 侧语言包里；Message 退居"技术细节/未知代码兜底"。
	Code string `json:"Code"`
	// Message 面向用户的说明（失败时是原因，成功时是落点）
	Message string `json:"Message"`
	// Tried 已尝试过的方式（失败时用于排查）
	Tried []string `json:"Tried,omitempty"`
}

// 安装结果短代码（GUI 侧 `js/utils/certInstallCode.ts` 按这些值映射语言键；
// ⚠️ 两端取值必须一致，GUI 测试 tests/certInstallCode.test.ts 会读本文件逐字校验）。
const (
	// CodeOK 装进系统级信任库（Windows 本机级 Root / macOS 系统钥匙串 / Linux 系统目录且已刷新）
	CodeOK = "ok"
	// CodeOKPartial 证书文件已就位但刷新信任库失败（Linux：文件放好了、刷新命令失败）
	CodeOKPartial = "ok-partial"
	// CodeOKUser 只装进当前用户范围（macOS 登录钥匙串；Windows 已不再走用户级，见 trust_windows.go）
	CodeOKUser = "ok-user"
	// CodeNeedRoot 权限不足（GUI 提示"请以管理员/root 运行"）
	CodeNeedRoot = "need-root"
	// CodeFailed 其它失败（写存储被拒、平台不支持等）
	CodeFailed = "failed"
	// CodeNoCert 本机没有可用根证书（未生成/生成失败/文件缺失）
	CodeNoCert = "no-cert"
)

// InstallSystemRoot 把 dir 下的 `root.cer` 安装进本机系统信任库。
//
// 返回的 InstallResult 无论成败都不为 nil —— 用户点"自动安装"必须得到明确反馈
// （用户明确要求：安装与否都要提示）。
func InstallSystemRoot(dir string) *InstallResult {
	res := &InstallResult{Platform: runtime.GOOS}

	p := DirPaths(dir)
	// 优先读 root.cer；历史目录里可能只有 TestSecscan.pem
	path := p.Cer
	if _, err := os.Stat(path); err != nil {
		if _, err2 := os.Stat(p.PEM); err2 == nil {
			path = p.PEM
		} else {
			res.Code = CodeNoCert
			res.Message = fmt.Sprintf("未找到根证书文件（应位于 %s 或 %s），请先启动一次被动流量监听以生成证书", p.Cer, p.PEM)
			return res
		}
	}

	impl := platformInstaller(path)
	out := impl()
	if out == nil {
		out = &InstallResult{}
	}
	out.Platform = runtime.GOOS
	if res.Message != "" {
		// 前置校验失败（文件不存在）已给出更贴切的说明，不要被平台层覆盖
		out.OK = false
		out.Message = res.Message
		out.Code = res.Code
	}
	if out.Code == "" {
		// 平台层没给代码时兜底（旧平台实现/新增分支忘了设）
		out.Code = codeFromFlags(out)
	}
	return out
}

// codeFromFlags 依 OK/NeedRoot 推导兜底短代码（平台实现未显式设置 Code 时使用）
func codeFromFlags(res *InstallResult) string {
	if res.OK {
		return CodeOK
	}
	if res.NeedRoot {
		return CodeNeedRoot
	}
	return CodeFailed
}

// ============================================================================
// 共用小工具
// ============================================================================

// runQuiet 执行命令并返回合并输出（不打印到控制台：证书安装的噪音不该混进节点日志）。
func runQuiet(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, text)
		}
		return text, fmt.Errorf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	return text, nil
}

// isPermissionErr 判断错误是否属于"权限不足"。
//
// 各平台文案不一（Windows 的英文 "Access is denied"、Linux 的 "Permission denied"、
// macOS 的 "authorization denied"），且中文系统上消息可能是本地化的，因此同时兜底
// os.IsPermission。用于把"需要管理员"这条**可操作**的提示与其它失败区分开。
func isPermissionErr(err error, output string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	low := strings.ToLower(output + " " + err.Error())
	for _, kw := range []string{
		"access is denied", "permission denied", "authorization denied",
		"requires elevation", "administrator", "root privileges",
		"拒绝访问", "权限不足", "需要管理员",
	} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// which 命令是否存在（用 LookPath，不引第三方库）
func which(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
