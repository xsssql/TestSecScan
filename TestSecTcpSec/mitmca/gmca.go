package mitmca

// gmca.go —— 国密（SM2/TLCP）MITM 根证书（2026-11-03 新增）
//
// ============================================================================
// 为什么单独一套
// ============================================================================
// 国密网站使用 TLCP（GB/T 38636-2020 / GM/T 0024-2014）：密钥交换与签名用 SM2，
// 摘要用 SM3，对称加密用 SM4。标准库 crypto/tls 与 crypto/x509 **完全不支持**这套
// 算法，因此国密站点既不能用现有的 RSA 根证书签发叶子证书，也不能用 crypto/tls
// 完成握手。
//
// 现在节点同时持有一套 RSA 根证书（root.cer，普通 HTTPS 用）与一套 SM2 根证书
// （GMroot.cer，国密站点用）。两套证书都由控制器生成、统一下发，节点按客户端
// ClientHello 自动选择：
//
//	记录层 0x16 + 握手版本 0x0101（TLCP） → SM2 根证书 + gmtls
//	其余 TLS ClientHello                     → RSA 根证书 + crypto/tls（原逻辑）
//
// 两套证书共用**同一个监听端口**，不额外开端口。
//
// ============================================================================
// 文件命名
// ============================================================================
// 沿用 RSA 那套的命名习惯（root.cer / TestSecscan.pem / TestSecscan.key），
// 国密一套加 GM 后缀：
//
//	GMroot.cer        —— 国密根证书（供国密浏览器信任库安装）
//	TestSecscan-GM.pem —— 国密根证书 PEM
//	TestSecscan-GM.key —— 国密根证书私钥（PKCS#8，仅节点本地持有）
//
// ============================================================================
// 叶子证书为什么是"双证书"
// ============================================================================
// TLCP 服务端必须下发**两张**证书：签名证书（digitalSignature）与加密证书
// （keyEncipherment/dataEncipherment）。国密浏览器会分别用它们验签与加密预主密钥。
// 因此 GMCA.Leaf 一次返回签名/加密两套密钥与证书，二者都由同一张根证书签发。

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"crypto/x509/pkix"

	"github.com/tjfoc/gmsm/sm2"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

// 国密根证书文件名（用户指定：与普通根证书同目录、同一套命名风格）
const (
	// GMCertFileCer 国密根证书文件（供信任库安装 / 浏览器下载）
	GMCertFileCer = "GMroot.cer"
	// GMCertFilePEM 国密根证书 PEM 文件
	GMCertFilePEM = "TestSecscan-GM.pem"
	// GMKeyFile 国密根证书私钥文件（PKCS#8 PEM，仅本机持有）
	GMKeyFile = "TestSecscan-GM.key"

	// gmCommonName 国密根证书主体名（与 RSA 根证书区分开，信任库里一眼能认出）
	gmCommonName = "TestSecScan GM"
)

// ErrNoGMBundle 本地没有国密根证书（尚未由控制器下发，也还没兜底自签）
var ErrNoGMBundle = errors.New("本地没有国密 MITM 根证书")

// ErrBadGMBundle 下发的国密证书内容非法（PEM 解析失败 / 私钥与证书不匹配）
var ErrBadGMBundle = errors.New("国密 MITM 根证书内容非法")

// GMBundle 一套国密根证书（证书 + 私钥，均为 PEM 字节）。
// 字段与 Bundle 同构，便于走同一套 TCP 下发通道（[]byte 会被编码成 base64）。
type GMBundle struct {
	CertPEM []byte `json:"CertPEM"`
	KeyPEM  []byte `json:"KeyPEM"`
}

// Fingerprint 证书指纹（证书 DER 的 sha256 前 16 字节 hex）。
func (b *GMBundle) Fingerprint() string {
	if b == nil || len(b.CertPEM) == 0 {
		return ""
	}
	block, _ := pem.Decode(b.CertPEM)
	if block == nil {
		return ""
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:16])
}

// GMLeaf 一个目标主机的一套国密叶子证书（签名 + 加密）。
//
// 只保留 DER 与私钥对象，避免调用方再次 PEM 往返；节点侧把它转换成
// gmtls.Certificate 即可。
type GMLeaf struct {
	// SignDER 签名证书 DER
	SignDER []byte
	// SignKey 签名证书私钥
	SignKey *sm2.PrivateKey
	// EncDER 加密证书 DER
	EncDER []byte
	// EncKey 加密证书私钥
	EncKey *sm2.PrivateKey
}

// GMCA 一套可直接签发国密叶子证书的根证书（并发安全）。
type GMCA struct {
	cert *gmx509.Certificate
	key  *sm2.PrivateKey

	mu    sync.Mutex
	cache map[string]*GMLeaf
}

// GenerateGM 生成一套新的国密根证书（SM2 / SM2WithSM3）。
func GenerateGM() (*GMBundle, error) {
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("生成国密根证书私钥失败: %w", err)
	}

	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}

	template := &gmx509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   gmCommonName,
			Organization: []string{organization},
		},
		NotBefore:             time.Now().Add(-48 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  true,
		KeyUsage:              gmx509.KeyUsageCertSign | gmx509.KeyUsageCRLSign | gmx509.KeyUsageDigitalSignature,
		ExtKeyUsage: []gmx509.ExtKeyUsage{
			gmx509.ExtKeyUsageServerAuth,
			gmx509.ExtKeyUsageClientAuth,
		},
		SignatureAlgorithm: gmx509.SM2WithSM3,
	}

	der, err := gmx509.CreateCertificate(template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("生成国密根证书失败: %w", err)
	}

	keyPEM, err := gmx509.WritePrivateKeyToPem(key, nil)
	if err != nil {
		return nil, fmt.Errorf("编码国密根证书私钥失败: %w", err)
	}

	return &GMBundle{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  keyPEM,
	}, nil
}

// ParseGM 校验并解析一套国密根证书。
func ParseGM(b *GMBundle) (*GMCA, error) {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return nil, ErrBadGMBundle
	}

	block, _ := pem.Decode(b.CertPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%w: 根证书不是 PEM CERTIFICATE", ErrBadGMBundle)
	}
	cert, err := gmx509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: 解析根证书失败: %v", ErrBadGMBundle, err)
	}
	if !cert.IsCA {
		return nil, fmt.Errorf("%w: 该证书不是 CA 证书", ErrBadGMBundle)
	}
	// gmsm 的 ParseCertificate 对 SM2 证书返回 *ecdsa.PublicKey（曲线为 SM2），
	// 这里显式确认曲线，避免误把普通 ECDSA 证书当成国密根证书。
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != sm2.P256Sm2() {
		return nil, fmt.Errorf("%w: 根证书不是 SM2 密钥", ErrBadGMBundle)
	}

	keyBlock, _ := pem.Decode(b.KeyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("%w: 私钥不是 PEM 格式", ErrBadGMBundle)
	}
	key, err := gmx509.ReadPrivateKeyFromPem(b.KeyPEM, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: 解析私钥失败: %v", ErrBadGMBundle, err)
	}
	if key.X.Cmp(pub.X) != 0 || key.Y.Cmp(pub.Y) != 0 {
		return nil, fmt.Errorf("%w: 证书与私钥不匹配", ErrBadGMBundle)
	}

	return &GMCA{
		cert:  cert,
		key:   key,
		cache: make(map[string]*GMLeaf),
	}, nil
}

// RootCertificate 国密根证书本体
func (c *GMCA) RootCertificate() *gmx509.Certificate {
	if c == nil {
		return nil
	}
	return c.cert
}

// RootPEM 国密根证书 PEM 字节（下载页 / 信任库安装用）
func (c *GMCA) RootPEM() []byte {
	if c == nil || c.cert == nil {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.cert.Raw})
}

// Fingerprint 本 CA 的指纹（同 GMBundle.Fingerprint）
func (c *GMCA) Fingerprint() string {
	if c == nil || c.cert == nil {
		return ""
	}
	sum := sha256.Sum256(c.cert.Raw)
	return hex.EncodeToString(sum[:16])
}

// Leaf 按目标主机名签发（或复用缓存）一套签名 + 加密叶子证书。
func (c *GMCA) Leaf(host string) (*GMLeaf, error) {
	if c == nil || c.cert == nil {
		return nil, ErrNoGMBundle
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("签发国密叶子证书失败: 目标主机名为空")
	}

	c.mu.Lock()
	if leaf, ok := c.cache[host]; ok {
		c.mu.Unlock()
		return leaf, nil
	}
	c.mu.Unlock()

	leaf, err := c.signLeaf(host)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if existed, ok := c.cache[host]; ok {
		c.mu.Unlock()
		return existed, nil
	}
	c.cache[host] = leaf
	c.mu.Unlock()
	return leaf, nil
}

func (c *GMCA) signLeaf(host string) (*GMLeaf, error) {
	// 签名证书：只做数字签名
	signKey, signDER, err := c.issueLeaf(host, gmx509.KeyUsageDigitalSignature)
	if err != nil {
		return nil, err
	}
	// 加密证书：用于密钥交换（SM2 解密预主密钥）
	encKey, encDER, err := c.issueLeaf(host,
		gmx509.KeyUsageKeyEncipherment|gmx509.KeyUsageDataEncipherment|gmx509.KeyUsageKeyAgreement)
	if err != nil {
		return nil, err
	}
	return &GMLeaf{
		SignDER: signDER,
		SignKey: signKey,
		EncDER:  encDER,
		EncKey:  encKey,
	}, nil
}

func (c *GMCA) issueLeaf(host string, usage gmx509.KeyUsage) (*sm2.PrivateKey, []byte, error) {
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("生成国密叶子证书私钥失败: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}

	template := &gmx509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   host,
			Organization: []string{organization},
		},
		NotBefore:          time.Now().Add(-48 * time.Hour),
		NotAfter:           time.Now().Add(365 * 24 * time.Hour),
		SignatureAlgorithm: gmx509.SM2WithSM3,
		KeyUsage:           usage,
		ExtKeyUsage:        []gmx509.ExtKeyUsage{gmx509.ExtKeyUsageServerAuth},
	}

	// SNI 既可能是域名也可能是 IP 字面量，两者要放进不同的 SAN 字段
	if ip := net.ParseIP(host); ip != nil {
		template.IPAddresses = []net.IP{ip}
	} else {
		template.DNSNames = []string{host}
	}

	der, err := gmx509.CreateCertificate(template, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, nil, fmt.Errorf("签发 %s 的国密证书失败: %w", host, err)
	}
	return key, der, nil
}

// ============================================================================
// 落盘 / 读取
// ============================================================================

// GMPaths 一套国密证书在某个目录下的三个文件路径
type GMPaths struct {
	Dir string
	Cer string
	PEM string
	Key string
}

// GMDirPaths 返回目录下三个国密证书文件的标准路径
func GMDirPaths(dir string) GMPaths {
	return GMPaths{
		Dir: dir,
		Cer: filepath.Join(dir, GMCertFileCer),
		PEM: filepath.Join(dir, GMCertFilePEM),
		Key: filepath.Join(dir, GMKeyFile),
	}
}

// SaveGMDir 把一套国密根证书写到 dir（三个文件名都是固定的）。
func SaveGMDir(dir string, b *GMBundle) error {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return ErrBadGMBundle
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建国密证书目录 %s 失败: %w", dir, err)
	}
	p := GMDirPaths(dir)
	if err := os.WriteFile(p.Cer, b.CertPEM, 0o644); err != nil {
		return fmt.Errorf("写出 %s 失败: %w", p.Cer, err)
	}
	if err := os.WriteFile(p.PEM, b.CertPEM, 0o644); err != nil {
		return fmt.Errorf("写出 %s 失败: %w", p.PEM, err)
	}
	if err := os.WriteFile(p.Key, b.KeyPEM, 0o600); err != nil {
		return fmt.Errorf("写出 %s 失败: %w", p.Key, err)
	}
	return nil
}

// LoadGMDir 从 dir 读取一套国密根证书。
func LoadGMDir(dir string) (*GMBundle, error) {
	p := GMDirPaths(dir)

	certPEM, err := os.ReadFile(p.Cer)
	if err != nil || len(certPEM) == 0 {
		certPEM, err = os.ReadFile(p.PEM)
		if err != nil || len(certPEM) == 0 {
			return nil, ErrNoGMBundle
		}
	}
	keyPEM, err := os.ReadFile(p.Key)
	if err != nil || len(keyPEM) == 0 {
		return nil, ErrNoGMBundle
	}
	return &GMBundle{CertPEM: certPEM, KeyPEM: keyPEM}, nil
}

// LoadGMCA 从 dir 读取并解析出可用的国密 CA。
func LoadGMCA(dir string) (*GMCA, error) {
	b, err := LoadGMDir(dir)
	if err != nil {
		return nil, err
	}
	return ParseGM(b)
}

// EqualGMBundle 两套国密证书是否为同一张（指纹相同即视为相同）。
func EqualGMBundle(a, b *GMBundle) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Fingerprint() != "" && a.Fingerprint() == b.Fingerprint()
}

// GMAndroidCertFileName Android 系统证书库要求的文件名（国密证书同样适用）。
func GMAndroidCertFileName(cert []byte) (string, error) {
	der := cert
	if block, _ := pem.Decode(cert); block != nil {
		der = block.Bytes
	}
	parsed, err := gmx509.ParseCertificate(der)
	if err != nil {
		return "", fmt.Errorf("解析国密根证书失败: %w", err)
	}
	return SubjectHashOldDER(parsed.RawSubject) + ".0", nil
}

// ============================================================================
// 进程级持有者（与 RSA 那套相互独立）
// ============================================================================

var (
	gmMu        sync.RWMutex
	globalGM    *GMCA
	globalGMDir string
)

// SetGM 设置进程当前使用的国密根证书并落盘到 dir。
func SetGM(dir string, b *GMBundle) (*GMCA, error) {
	ca, err := ParseGM(b)
	if err != nil {
		return nil, err
	}

	var saveErr error
	if dir != "" {
		saveErr = SaveGMDir(dir, b)
	}

	gmMu.Lock()
	globalGM = ca
	globalGMDir = dir
	gmMu.Unlock()

	if saveErr != nil {
		return ca, fmt.Errorf("国密根证书已载入内存，但落盘失败: %w", saveErr)
	}
	return ca, nil
}

// CurrentGM 当前使用的国密根证书（未初始化时为 nil）
func CurrentGM() *GMCA {
	gmMu.RLock()
	defer gmMu.RUnlock()
	return globalGM
}

// CurrentGMBundle 当前国密根证书的 PEM 包（用于下发给节点）
func CurrentGMBundle() *GMBundle {
	ca := CurrentGM()
	if ca == nil {
		return nil
	}
	keyPEM := ca.keyPEM()
	if len(keyPEM) == 0 {
		return nil
	}
	return &GMBundle{CertPEM: ca.RootPEM(), KeyPEM: keyPEM}
}

// GMDir 当前国密根证书的落盘目录
func GMDir() string {
	gmMu.RLock()
	defer gmMu.RUnlock()
	return globalGMDir
}

// EnsureGM 确保进程有一套可用的国密根证书（语义同 Ensure）。
func EnsureGM(dir string, generate bool) (*GMCA, bool, error) {
	if ca := CurrentGM(); ca != nil {
		return ca, false, nil
	}

	if dir != "" {
		if b, err := LoadGMDir(dir); err == nil {
			ca, err := SetGM(dir, b)
			return ca, false, err
		} else if err != ErrNoGMBundle {
			return nil, false, err
		}
	}

	if !generate {
		return nil, false, ErrNoGMBundle
	}

	b, err := GenerateGM()
	if err != nil {
		return nil, false, err
	}
	ca, err := SetGM(dir, b)
	if err != nil {
		return ca, true, err
	}
	return ca, true, nil
}

// ResetGM 清空进程状态（仅供测试使用）
func ResetGM() {
	gmMu.Lock()
	globalGM = nil
	globalGMDir = ""
	gmMu.Unlock()
}

// keyPEM 导出国密私钥 PEM（PKCS#8）。按需编码，理由同 CA.keyPEM。
func (c *GMCA) keyPEM() []byte {
	if c == nil || c.key == nil {
		return nil
	}
	der, err := gmx509.WritePrivateKeyToPem(c.key, nil)
	if err != nil {
		return nil
	}
	return der
}
