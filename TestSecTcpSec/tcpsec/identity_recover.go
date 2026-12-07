package tcpsec

// identity_recover.go —— 本地证书"对该控制器已失效"的识别与自愈（2026-11-10 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 用户把节点目录（含 `certs/`）整份拷到另一台机器，或改了控制器的对外地址后，
// 常常出现"必须重新用口令注册一次才能上线"。原因不是绑机器（证书只绑密钥对），
// 而是两件事叠加：
//
//  1. `EnsureCertificate` 只在"无证书 / 损坏 / 过期 / 快到期"时才注册。拷过去的证书
//     还在有效期内 ⇒ 它**跳过注册**直接 `Connect`，用户填的新口令压根没被用到。
//  2. `Connect` 用"当前访问地址"校验**控制器服务端证书**（`ServerName` 未配置时取
//     ControllerAddr 的 host）。而服务端证书的 SAN 只含 localhost/回环/网卡 IP +
//     "注册时学到的地址"，且**回环地址被 normalizeLearnedServerName 明确拒绝**——
//     单机模式下所有注册都走 127.0.0.1，这个地址永远学不进去。换成公网 IP/域名访问
//     （云主机 NAT 尤其典型）就必然 `x509: certificate is valid for ..., not for ...`。
//
// 于是形成"第一次必须用口令注册一次（顺带把新地址学进 SAN），之后才能连"的现状。
//
// 本文件补上闭环：**把"证书对本控制器不可用"这类失败识别出来，退役本地证书后重新注册**。
// 重新注册本身仍需凭据（配置里的令牌，或控制器「免注册口令注册」窗口），这一点没有放宽。
//
// ============================================================================
// 边界（刻意不做的事）
// ============================================================================
//   - **409 duplicate_identity 不触发自愈**：那不是"证书不可用"，而是"另一台同身份机器
//     正在线"。自动换证书只会再造一份身份、两台机器互顶。该由人在控制器侧确认接管。
//   - **网络类失败不触发**（connection refused / no such host / 超时）：删证书解决不了，
//     只会让用户丢掉本来还能用的身份。
//   - **限次**：同一实例最多 MaxIdentityRecover 次，两次之间至少 MinRecoverInterval。
//     否则"令牌本身就是错的"会让每轮重连都删一次证书，日志刷爆且让人无从判断。

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	// MaxIdentityRecover 单个 Client 实例最多自动退役证书的次数。
	// 取 3：足够覆盖"换机器 + 中间失败一次"的正常场景，又不至于被错误令牌拖成无限循环。
	MaxIdentityRecover = 3
	// MinRecoverInterval 两次自动退役之间的最小间隔。
	MinRecoverInterval = 3 * time.Minute
	// identityBackupSuffix 退役时的备份后缀（覆盖写，只保留最近一份）。
	identityBackupSuffix = ".bak"
)

// CertUnusableError 表示"本地证书无法用于该控制器"：服务端证书校验失败，或服务端
// 拒绝本机证书。调用方用 IsCertUnusable 判断，不要按错误文本匹配。
type CertUnusableError struct {
	Err error
}

func (e *CertUnusableError) Error() string { return e.Err.Error() }

// Unwrap 让原始的 tls/x509 错误仍可被 errors.Is/As 检索（排障时能看到具体是哪一条）。
func (e *CertUnusableError) Unwrap() error { return e.Err }

// IsCertUnusable 判断 Connect 失败是否属于"本地证书对该控制器已失效"。
func IsCertUnusable(err error) bool {
	var cu *CertUnusableError
	return errors.As(err, &cu)
}

// isCertIdentityFailure 判断底层错误是否为证书身份类失败（而不是网络/协议失败）。
//
// 覆盖的形态：
//   - 服务端证书主机名不匹配 → x509.HostnameError / "certificate is valid for"
//   - 服务端证书不是本机 CA 签发（控制器换过 CA / 拷了别家的 ca.crt）→ x509.UnknownAuthorityError
//   - 服务端证书过期/用途不符 → x509.CertificateInvalidError
//   - 服务端拒绝本机证书（旧 CA 签的 / 已吊销 / 已换密钥）→ tls.AlertError
//     （"remote error: tls: bad certificate" / "unknown certificate authority"）
func isCertIdentityFailure(err error) bool {
	if err == nil {
		return false
	}
	var he x509.HostnameError
	var ua x509.UnknownAuthorityError
	var ci x509.CertificateInvalidError
	var ae tls.AlertError
	var cve *tls.CertificateVerificationError
	if errors.As(err, &he) || errors.As(err, &ua) || errors.As(err, &ci) ||
		errors.As(err, &ae) || errors.As(err, &cve) {
		return true
	}
	// 兜底：某些路径的 TLS 错误被压成字符串（例如经 http2 传输层包装），
	// 类型断言落空但文本仍可区分。只认明确的几条，避免把网络错误误判。
	s := strings.ToLower(err.Error())
	for _, k := range []string{
		"certificate is valid for",
		"x509: certificate signed by unknown authority",
		"x509: certificate has expired",
		"x509: certificate is not valid",
		"tls: bad certificate",
		"tls: unknown certificate authority",
		"tls: certificate required",
		"tls: certificate expired",
	} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// RecoverIdentity 退役本地证书与 CA，使下一次 EnsureCertificate 重新注册。
//
// 返回：
//   - attempt：本次是第几次自动退役（ok=true 时有效，供日志展示"第 N/3 次"）；
//   - ok：是否真的做了退役；
//   - reason：ok=false 时说明原因（语言键，由调用端渲染）：
//     "TcpSec.Client-24" = 已达次数上限，"TcpSec.Client-25" = 距上次太近。
//
// **保留 node.key**：私钥不换，重新注册只为同一公钥换一张（新 CA 签发的）证书，
// 身份连续，控制器台账不会因此多出一条记录。真正的"换机器"若与在线节点撞 UUID，
// 会在控制流阶段被 409 拦下，由人工确认接管——不在这里悄悄换 UUID。
func (c *Client) RecoverIdentity() (attempt int, ok bool, reason string) {
	c.recoverMu.Lock()
	defer c.recoverMu.Unlock()

	if c.recoverCount >= MaxIdentityRecover {
		return c.recoverCount, false, "TcpSec.Client-24"
	}
	if c.recoverCount > 0 && time.Since(c.lastRecover) < MinRecoverInterval {
		return c.recoverCount, false, "TcpSec.Client-25"
	}
	// 三个文件里 cert/ca 必须一起退役：enroll 时只要 ca.crt 还在，就会用它校验服务端
	// 证书（见 enroll 的 loadCA 分支）。只删 node.crt 会退化成"用旧 CA 校验新控制器"，
	// 依旧失败——这是最容易踩错的一步。
	if err := c.retireFiles(); err != nil {
		return c.recoverCount, false, ""
	}
	c.recoverCount++
	c.lastRecover = time.Now()
	// 内存里的 CA 池也一并丢掉，避免后续某条路径复用旧池。
	c.mu.Lock()
	c.pool = nil
	c.mu.Unlock()
	return c.recoverCount, true, ""
}

// retireFiles 把 node.crt / ca.crt 备份为 *.bak 后移除（覆盖旧备份，只留最近一份）。
func (c *Client) retireFiles() error {
	for _, p := range []string{c.certPath(), c.caPath()} {
		if !fileExists(p) {
			continue
		}
		bak := p + identityBackupSuffix
		// Windows 上 os.Rename 覆盖已存在目标是可行的（MoveFileEx + REPLACE_EXISTING），
		// 但先删一次更稳妥，也避免 .bak 被别的进程占用时报错。
		if fileExists(bak) {
			if err := os.Remove(bak); err != nil {
				return fmt.Errorf("清理旧备份失败 %s: %w", bak, err)
			}
		}
		if err := os.Rename(p, bak); err != nil {
			return fmt.Errorf("备份 %s 失败: %w", p, err)
		}
	}
	return nil
}
