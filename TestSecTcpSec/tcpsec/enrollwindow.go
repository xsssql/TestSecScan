package tcpsec

// enrollwindow.go —— 「开放注册窗口」：设置页一个开关即可让新节点零配置注册（2026-09-19 新增）
//
// ============================================================================
// 它解决什么
// ============================================================================
// 原来的扩容流程是：读控制器日志里的引导令牌 → 逐台写进节点配置 → 重启节点。对"先 10 台、
// 过几天再加 10 台"来说摩擦很大。本文件把它变成**设置页一个开关**：
//
//	打开开关 → 生成一枚**短有效期（默认 2 小时）**的注册令牌，明文显示在设置页供复制；
//	关闭开关 / 到期 → 令牌自动失效，窗口关闭。
//
// 打开时机：① 运维手动开（要加节点时）；② **仅当节点台账为空（全新部署）**时控制器自动开一次
// ——升级后**不**自动开：节点证书 30 天且自动续签，升级后节点根本不需要重新注册，
// 自动开窗只有暴露面、没有收益。
//
// ============================================================================
// 两种模式（2026-11-10 增加免注册口令模式）
// ============================================================================
//   - **口令模式**（默认）：窗口内生成一枚短效令牌，节点拿口令注册，走挑战-应答，
//     节点能确认"对面确实持有该口令"（= 真控制器）。
//   - **免注册口令模式**：不生成令牌，节点只凭 IP+端口即可注册。代价是**节点无法验证
//     控制器身份**（首连本来就无 CA，没有口令就只剩盲信任），所以：窗口固定 10 分钟、
//     来源 IP 白名单非空时仍然拦截、每次放行都写 Warn 日志。适合"内网一次性扩容十几台、
//     不想逐台复制口令"的场景，不适合长期或跨网段开启。
//
// ============================================================================
// 安全上的取舍（必须知道）
// ============================================================================
//  1. **窗口 ≠ 凭据寿命**：2 小时只限制"什么时候能注册"，不限制"注册到手的东西能活多久"
//     （节点证书默认 30 天）。所以收敛手段不是"凭据短命"，而是**可发现 + 可快速吊销**：
//     台账可见（scan_node 表 + 节点列表）、吊销即断连（RevokeNode）。注册**不弹窗**——
//     用户明确要求不要频繁弹窗，改由节点列表体现。
//  2. **明文口令只在内存里保留窗口生命周期**（不落盘）：否则"自动开窗"产生的口令没人拿得到，
//     功能不可用；而落盘会把明文留在磁盘上。折中：仅内存、随窗口关闭清空、进程重启即失效。
//  3. **窗口期注册的节点证书 TTL 不缩短**（刻意）：压短证书会引入"节点频繁续签"，而续签
//     只要证书在有效期内就成功，会形成无限续签链、绕回原有效果；真要限制就得让续签也受批准
//     约束，复杂度陡增。故采用"通知 + 台账 + 一键吊销"（见 1）。
//  4. 配合 `Config.AllowSourceIPs` 使用效果最好：窗口期即便口令外泄，也能靠网段收住范围。

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// DefaultEnrollWindowTTL 开放注册窗口的默认时长。取 2 小时：足够把节点包分发到几台机器并启动，
// 又不至于让"忘了关"变成长期敞口。
const DefaultEnrollWindowTTL = 2 * time.Hour

// MaxEnrollWindowTTL 窗口时长上限（防止被设成"永久敞开"）。
const MaxEnrollWindowTTL = 24 * time.Hour

// 免注册口令（passwordless）窗口：默认与上限**都是 10 分钟**（2026-11-10 用户口径）。
//
// 为什么不给"更长"的选项：没有口令就没有挑战-应答，节点首连只能**盲信任**递证书的那一端
// （见 enroll.go 文件头「首次注册怎么确认对面是真控制器」）。窗口开着的每一秒都是
// "谁先连谁拿证书"的敞口，所以只提供 10 分钟一档 —— 要更久就再点一次，每次都得人显式操作。
const (
	DefaultPasswordlessEnrollTTL = 10 * time.Minute
	MaxPasswordlessEnrollTTL     = 10 * time.Minute
)

// enrollWindow 窗口状态（**仅内存**，见文件头取舍 2）。
type enrollWindow struct {
	mu        sync.Mutex
	secret    string // 令牌明文（仅内存保留，供设置页显示/复制）；免口令模式下为空
	tokenID   string
	expiresAt time.Time
	reason    string
	// passwordless 窗口是否处于"免注册口令"模式（2026-11-10）。
	// 为真时**不创建任何令牌**：窗口内节点不带口令也能注册（凭 IP+端口，白名单仍生效）。
	passwordless bool
}

// activeLocked 窗口当前是否仍有效（调用方持有 s.win.mu）。
//
// 口令模式要求 secret 非空；免口令模式没有 secret，凭 expiresAt 判定。
func (w *enrollWindow) activeLocked(now time.Time) bool {
	if w.expiresAt.IsZero() || !now.Before(w.expiresAt) {
		return false
	}
	if w.passwordless {
		return true
	}
	return w.secret != ""
}

// resetLocked 清空窗口全部状态（调用方持有 s.win.mu）。
func (w *enrollWindow) resetLocked() {
	w.secret = ""
	w.tokenID = ""
	w.expiresAt = time.Time{}
	w.reason = ""
	w.passwordless = false
}

// EnrollWindowStatus 窗口状态（供设置页显示）。
type EnrollWindowStatus struct {
	Open      bool      `json:"open"`
	ExpiresAt time.Time `json:"expiresAt"`
	Secret    string    `json:"secret"` // 明文口令；窗口关闭后或免口令模式下为空
	Reason    string    `json:"reason"`
	// Passwordless 当前窗口是否为"免注册口令"模式。GUI 据此显示第二个开关与说明；
	// 为真时 Secret 恒为空（不需要口令，也就没有明文可显示）。
	Passwordless bool `json:"passwordless"`
}

// EnrollWindowOptions 打开窗口的参数（见 OpenEnrollWindowEx）。
type EnrollWindowOptions struct {
	// TTL 有效期；<=0 用该模式的默认值，超过该模式的上限会被夹到上限。
	TTL time.Duration
	// Reason 开启原因（写日志 + GUI 展示"是谁开的"）。
	Reason string
	// Passwordless 免注册口令模式：窗口内节点只需 IP+端口即可注册。
	Passwordless bool
	// Force 强制重建（GUI「重新生成口令」用）：即使已有同模式的可用窗口也重新签发。
	// 为什么需要：命令行 `enroll open` 开的窗口明文只在终端里，GUI 拿不到；重建是
	// **唯一**能让明文回到 GUI 的合法路径（磁盘只存哈希，永远读不回来）。
	Force bool
}

// OpenEnrollWindow 打开开放注册窗口（口令模式；幂等：已开则原样返回当前状态，不重复生成口令）。
//
// ttl <= 0 用 DefaultEnrollWindowTTL；超过 MaxEnrollWindowTTL 会被夹到上限。
func (s *Server) OpenEnrollWindow(ttl time.Duration, reason string) (EnrollWindowStatus, error) {
	return s.OpenEnrollWindowEx(EnrollWindowOptions{TTL: ttl, Reason: reason})
}

// OpenEnrollWindowEx 打开窗口（口令模式 / 免注册口令模式）。
//
// 两种模式共用同一个窗口槽位（同一时刻只有一种）：切模式会**吊销旧窗口令牌**，
// 避免"免口令开着、旧口令还可用"的双开敞口。
func (s *Server) OpenEnrollWindowEx(opt EnrollWindowOptions) (EnrollWindowStatus, error) {
	ttl := opt.TTL
	if opt.Passwordless {
		if ttl <= 0 {
			ttl = DefaultPasswordlessEnrollTTL
		}
		if ttl > MaxPasswordlessEnrollTTL {
			ttl = MaxPasswordlessEnrollTTL
		}
	} else {
		if ttl <= 0 {
			ttl = DefaultEnrollWindowTTL
		}
		if ttl > MaxEnrollWindowTTL {
			ttl = MaxEnrollWindowTTL
		}
	}

	s.win.mu.Lock()
	defer s.win.mu.Unlock()

	now := time.Now()
	// 已开、模式相同、未过期 → 直接返回（幂等，避免重复点开关产生一堆令牌）
	if !opt.Force && s.win.activeLocked(now) && s.win.passwordless == opt.Passwordless {
		return s.statusLocked(), nil
	}

	// 先清掉可能残留的旧窗口令牌（例如进程内状态丢了但磁盘上还在，或刚从口令模式切过来）
	if n := s.tokens.RevokeAllOfKind(TokenKindWindow); n > 0 {
		s.log.Info("Ctl.TcpSec-65", n)
	}
	s.win.resetLocked()

	if opt.Passwordless {
		// 免口令模式不创建令牌：窗口本身就是凭据（有效期 + 来源 IP 白名单）。
		s.win.passwordless = true
		s.win.reason = opt.Reason
		s.win.expiresAt = now.Add(ttl)
		s.log.Warn("Ctl.TcpSec-108", ttl.String(), opt.Reason, s.win.expiresAt.Format(time.RFC3339))
		return s.statusLocked(), nil
	}

	secret, tok, err := s.tokens.CreateWithKind("", ttl, 0, "开放注册窗口", TokenKindWindow)
	if err != nil {
		return EnrollWindowStatus{}, fmt.Errorf("创建开放注册令牌失败: %w", err)
	}
	s.win.secret = secret
	s.win.tokenID = tok.ID
	s.win.expiresAt = tok.ExpiresAt
	s.win.reason = opt.Reason
	s.log.Warn("Ctl.TcpSec-66", ttl.String(), opt.Reason, tok.ExpiresAt.Format(time.RFC3339))
	return s.statusLocked(), nil
}

// OpenPasswordlessEnrollWindow 以**固定 10 分钟**开启免注册口令窗口。
//
// 这是"控制器启动即敞开注册"（TestSecController -reg）的唯一入口，因此刻意**不接受 TTL**：
// 命令行/配置文件都没有任何参数能把它开得更久，也不会因为传错值变成"永久敞开"。
// Force=true：启动时务必给出完整的 10 分钟，而不是沿用一轮残窗口的剩余时间。
func (s *Server) OpenPasswordlessEnrollWindow(reason string) (EnrollWindowStatus, error) {
	return s.OpenEnrollWindowEx(EnrollWindowOptions{
		TTL:          DefaultPasswordlessEnrollTTL,
		Reason:       reason,
		Passwordless: true,
		Force:        true,
	})
}

// statusLocked 组装当前窗口状态（调用方持有 s.win.mu）。
func (s *Server) statusLocked() EnrollWindowStatus {
	return EnrollWindowStatus{
		Open:         true,
		ExpiresAt:    s.win.expiresAt,
		Secret:       s.win.secret,
		Reason:       s.win.reason,
		Passwordless: s.win.passwordless,
	}
}

// PasswordlessEnrollOpen 免注册口令窗口当前是否可用（供 handleEnroll 放行无口令注册）。
//
// 这里**不查令牌台账**：免口令模式本来就没有令牌，判据只有"窗口未到期 + 模式=免口令"。
func (s *Server) PasswordlessEnrollOpen() bool {
	s.win.mu.Lock()
	defer s.win.mu.Unlock()
	return s.win.activeLocked(time.Now()) && s.win.passwordless
}

// CloseEnrollWindow 关闭窗口（吊销窗口令牌并清空内存里的明文）。已关时是空操作。
func (s *Server) CloseEnrollWindow(reason string) error {
	s.win.mu.Lock()
	tokenID := s.win.tokenID
	wasOpen := s.win.activeLocked(time.Now())
	wasPasswordless := s.win.passwordless
	s.win.resetLocked()
	s.win.mu.Unlock()

	if tokenID == "" {
		// 免口令窗口没有令牌可吊销，但"关闭"这件事必须落日志（谁在什么时候关的）
		if wasOpen && wasPasswordless {
			s.log.Warn("Ctl.TcpSec-67", reason)
		}
		return nil
	}
	if err := s.tokens.Revoke(tokenID); err != nil {
		return fmt.Errorf("吊销开放注册令牌失败: %w", err)
	}
	s.log.Warn("Ctl.TcpSec-67", reason)
	return nil
}

// EnrollWindowStatus 查询窗口状态（到期后自动视为关闭并清理内存明文）。
func (s *Server) EnrollWindowStatus() EnrollWindowStatus {
	s.win.mu.Lock()
	defer s.win.mu.Unlock()
	now := time.Now()
	if s.win.activeLocked(now) {
		// 命令行 `tcpsec window close` 吊销的是**磁盘上的窗口令牌**，内存里的 s.win 不知道；
		// 这里顺带核对令牌台账，避免 GUI 面板在窗口已被命令行关闭后仍显示"开放中"。
		// 读取顺序与 OpenEnrollWindow 一致（win → tokens），不会反向加锁。
		if s.win.tokenID != "" {
			for _, tk := range s.tokens.List() {
				if tk.ID != s.win.tokenID {
					continue
				}
				if tk.Revoked || now.After(tk.ExpiresAt) {
					s.win.resetLocked()
					return EnrollWindowStatus{Open: false}
				}
				break
			}
		}
		return s.statusLocked()
	}
	// 到期：清掉内存状态（口令模式下令牌本身靠 TTL 自然失效，无需再吊销）
	if !s.win.expiresAt.IsZero() {
		if s.win.passwordless {
			s.log.Info("Ctl.TcpSec-109")
		} else {
			s.log.Info("Ctl.TcpSec-68")
		}
	}
	s.win.resetLocked()
	// 2026-11-04：命令行 `enroll open` 在**另一个进程**里创建窗口令牌时，
	// 本进程的 s.win 是空的（明文只存在于 CLI 终端）。但磁盘上确实有一枚可用
	// 窗口令牌，GUI 不应显示"已关闭"——这里回退查一次磁盘令牌库。
	// 明文拿不到（设计如此），只回 Open/到期时间/备注，供面板提示"命令行已开窗"。
	if st, ok := s.diskWindowStatusLocked(); ok {
		return st
	}
	return EnrollWindowStatus{Open: false}
}

// diskWindowStatusLocked 查磁盘令牌库里是否有可用的 window 令牌（调用方持有 s.win.mu）。
//
// 只返回状态，不把 tokenID/expiresAt 写进 s.win：明文不在本进程，写进去会让
// CloseEnrollWindow 误以为可以按 tokenID 吊销（其实能吊销，但 s.win.secret 仍为空，
// 状态会更混乱）。保持"内存窗口"与"外部窗口"两条路径互不污染。
func (s *Server) diskWindowStatusLocked() (EnrollWindowStatus, bool) {
	now := time.Now()
	var best *EnrollToken
	for _, tk := range s.tokens.List() {
		if tk.Kind != TokenKindWindow || tk.Usable(now) != nil {
			continue
		}
		if best == nil || tk.ExpiresAt.After(best.ExpiresAt) {
			t := tk
			best = &t
		}
	}
	if best == nil {
		return EnrollWindowStatus{}, false
	}
	reason := strings.TrimSpace(best.Note)
	if reason == "" {
		reason = "命令行开放注册"
	}
	return EnrollWindowStatus{Open: true, ExpiresAt: best.ExpiresAt, Secret: "", Reason: reason}, true
}

// WindowTokenUsable 该令牌是否为"当前有效窗口"的令牌（供诊断/日志用）。
func (s *Server) WindowTokenUsable(secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false
	}
	s.win.mu.Lock()
	defer s.win.mu.Unlock()
	return s.win.secret != "" && s.win.secret == secret && time.Now().Before(s.win.expiresAt)
}
