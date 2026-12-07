package mitmca

// holder.go —— 进程内的"当前 MITM 根证书"持有者（2026-09-23 新增）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 根证书有三个生命周期事件需要一个统一落点：
//  1. 控制器启动：本地没有就生成一套（并且**只生成一次**，重启不能换证书，否则
//     用户之前装进系统信任库的证书当场失效）；
//  2. 控制器把证书下发给节点；
//  3. 节点收到下发：换掉正在用的那套（必要时重启 MITM 实例，让新证书生效）。
//
// 这套状态必须是**进程级单例**，否则"注册时下发的"和"下载页读出来的"可能不是同一张，
// 用户装完证书仍然抓不到包——正是本需求要修的那类问题。

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"sync"
)

var (
	globalMu  sync.RWMutex
	globalCA  *CA
	globalDir string
)

// Set 设置进程当前使用的根证书并落盘到 dir。
//
// 落盘失败不改变内存状态吗？——不，**两者都改**：内存里这份才是代理实际签发的证书，
// 若只保留旧的而磁盘上已是新的，重启后行为会翻转（调试期最难查的那种不一致）。
// 因此落盘失败仅作为错误返回，调用方决定是否告警。
func Set(dir string, b *Bundle) (*CA, error) {
	ca, err := Parse(b)
	if err != nil {
		return nil, err
	}

	var saveErr error
	if dir != "" {
		saveErr = SaveDir(dir, b)
	}

	globalMu.Lock()
	globalCA = ca
	globalDir = dir
	globalMu.Unlock()

	if saveErr != nil {
		return ca, fmt.Errorf("根证书已载入内存，但落盘失败: %w", saveErr)
	}
	return ca, nil
}

// Current 当前的根证书（未初始化时为 nil）
func Current() *CA {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalCA
}

// CurrentFingerprint 当前根证书指纹（未初始化时为空串）
func CurrentFingerprint() string {
	return Current().Fingerprint()
}

// CurrentBundle 当前根证书的 PEM 包（用于下发给节点）
func CurrentBundle() *Bundle {
	ca := Current()
	if ca == nil {
		return nil
	}
	keyPEM := ca.keyPEM()
	if len(keyPEM) == 0 {
		return nil
	}
	return &Bundle{CertPEM: ca.RootPEM(), KeyPEM: keyPEM}
}

// Dir 当前根证书的落盘目录
func Dir() string {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalDir
}

// Ensure 确保进程有一套可用根证书：
//
//  1. 内存已有 → 直接返回（同进程内不重复读盘）；
//  2. 磁盘上有 → 载入并返回；
//  3. 都没有 → 生成一套、落盘、返回。generate=true 时才会走这一步，
//     节点侧传 false 表示"没有就等着控制器下发"，避免每台节点各自兜底自签
//     （那样多节点又回到"证书不一样"的老问题）。
//
// 返回的 bool 表示本次是否**新生成**了证书（调用方据此决定要不要上报/下发）。
func Ensure(dir string, generate bool) (*CA, bool, error) {
	if ca := Current(); ca != nil {
		return ca, false, nil
	}

	// 磁盘上已有：直接载入（优先于生成，保证重启不换证书）
	if dir != "" {
		if b, err := LoadDir(dir); err == nil {
			ca, err := Set(dir, b)
			return ca, false, err
		} else if err != ErrNoBundle {
			// 文件在但内容坏了：明确报错而不是静默重生成——
			// 静默换证书会让"用户已装好的信任"无声失效
			return nil, false, err
		}
	}

	if !generate {
		return nil, false, ErrNoBundle
	}

	b, err := Generate()
	if err != nil {
		return nil, false, err
	}
	ca, err := Set(dir, b)
	if err != nil {
		return ca, true, err
	}
	return ca, true, nil
}

// Reset 清空进程状态（仅供测试使用）
func Reset() {
	globalMu.Lock()
	globalCA = nil
	globalDir = ""
	globalMu.Unlock()
}

// keyPEM 导出私钥 PEM（PKCS#8）。私钥不缓存到 CA 上，按需编码——下发频率很低，
// 而多存一份私钥副本纯属增加泄漏面。
func (c *CA) keyPEM() []byte {
	if c == nil || c.key == nil {
		return nil
	}
	der, err := x509.MarshalPKCS8PrivateKey(c.key)
	if err != nil {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}
