package mitmca

// ca.go —— 被动流量（MITM）根证书的**统一出处**（2026-09-23 新增）
//
// ============================================================================
// 为什么要有这个包
// ============================================================================
// 此前 MITM 根证书由 go-mitmproxy 库自己生成（`cert.NewSelfSignCA`），文件名固定为
// `mitmproxy-ca.pem` / `mitmproxy-ca-cert.pem` / `mitmproxy-ca-cert.cer`，且**每台扫描节点
// 各自生成一套**。多节点部署时每台机器的根证书都不同，用户浏览器只装了其中一台的证书，
// 于是"有时候能抓包、有时候不能"（流量被调度到没装证书的那台节点就抓不到）。
//
// 现在改为：
//  1. **控制器生成、控制器下发**：控制器启动时在自己的证书目录生成一套 MITM 根证书，
//     每个扫描节点注册时下发一份，节点落盘后所有节点用**同一张**根证书签发叶子证书；
//  2. **文件名可指定**（用户明确要求）：
//     root.cer        —— 根证书（供浏览器/系统信任库安装）
//     TestSecscan.pem —— 根证书 PEM（同上，扩展名不同）
//     TestSecscan.key —— 根证书私钥（仅节点本地持有）
//
// 与 go-mitmproxy 的关系：本包**替代**库内 `cert.SelfSignCA`。扫描节点通过
// `proxy.Options.NewCaFunc` 注入本包实现（见 scanFun/mitmProxyCA.go），库自己那套
// 文件名因此不会再被创建。
//
// ============================================================================
// 纯 Go 约束
// ============================================================================
// 本包只依赖标准库（+ 各平台环境变量检查），无 CGO，可交叉编译——与 AiAgent 保持纯 Go
// 的工程约束一致。

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 证书文件名（用户指定；改这里即可改名，加载端与下载页都从这里取）
const (
	// CertFileCer 根证书文件（供信任库安装 / 浏览器下载）
	CertFileCer = "root.cer"
	// CertFilePEM 根证书 PEM 文件
	CertFilePEM = "TestSecscan.pem"
	// KeyFile 根证书私钥文件（PKCS#8 PEM，仅本机持有）
	KeyFile = "TestSecscan.key"

	// commonName 根证书主体名（叶子证书的颁发者；也是系统信任库里显示的名字）
	commonName = "TestSecScan"
	// organization 根证书组织（信任库里显示为"颁发者"）
	organization = "TestSecScan"
)

// ErrNoBundle 本地没有根证书（尚未由控制器下发，也还没兜底自签）
var ErrNoBundle = errors.New("本地没有 MITM 根证书")

// ErrBadBundle 下发的证书内容非法（PEM 解析失败 / 私钥与证书不匹配）
var ErrBadBundle = errors.New("MITM 根证书内容非法")

// Bundle 一套根证书（证书 + 私钥，均为 PEM 字节）。
//
// 它在控制器与扫描节点之间经 TCP 下发，因此字段设计成可直接 json.Marshal
// （[]byte 会被编码成 base64 字符串，两端都能原样解回）。
type Bundle struct {
	CertPEM []byte `json:"CertPEM"`
	KeyPEM  []byte `json:"KeyPEM"`
}

// Fingerprint 证书指纹（证书 DER 的 sha256 前 16 字节 hex）。
//
// 用途：控制器/节点两侧比对"我手上的根证书是不是同一张"。指纹只算**证书**不算私钥——
// 指纹相同即"浏览器装的那张证书仍然有效"，无需重装。
func (b *Bundle) Fingerprint() string {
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

// Generate 生成一套新的根证书（RSA 2048 / SHA256WithRSA，与 go-mitmproxy 的原实现同规格，
// 保证对老旧客户端的兼容性）。
func Generate() (*Bundle, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("生成根证书私钥失败: %w", err)
	}

	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{organization},
		},
		// 允许轻微时钟偏差，避免客户端机器时间稍慢就判"证书尚未生效"
		NotBefore:             time.Now().Add(-48 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
			x509.ExtKeyUsageClientAuth,
		},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("生成根证书失败: %w", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("编码根证书私钥失败: %w", err)
	}

	return &Bundle{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}, nil
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("生成证书序列号失败: %w", err)
	}
	return serial, nil
}

// Parse 校验并解析一套根证书（证书可解析、私钥可解析、且二者匹配）。
//
// 下发的证书必须过这一关才落盘：否则节点会把一张坏证书写进信任库，
// 表现为"装成功了但抓不到包"，比直接拒绝更难排查。
func Parse(b *Bundle) (*CA, error) {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return nil, ErrBadBundle
	}

	block, _ := pem.Decode(b.CertPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%w: 根证书不是 PEM CERTIFICATE", ErrBadBundle)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: 解析根证书失败: %v", ErrBadBundle, err)
	}
	if !cert.IsCA {
		return nil, fmt.Errorf("%w: 该证书不是 CA 证书", ErrBadBundle)
	}

	keyBlock, _ := pem.Decode(b.KeyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("%w: 私钥不是 PEM 格式", ErrBadBundle)
	}
	signer, err := parsePrivateKey(keyBlock)
	if err != nil {
		return nil, fmt.Errorf("%w: 解析私钥失败: %v", ErrBadBundle, err)
	}

	// 证书与私钥必须成对：不成对的后果是"能装证书但签不了叶子证书"，握手全部失败
	pub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return nil, fmt.Errorf("%w: 读取私钥公钥失败: %v", ErrBadBundle, err)
	}
	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取证书公钥失败: %v", ErrBadBundle, err)
	}
	if !strings.EqualFold(hex.EncodeToString(pub), hex.EncodeToString(certPub)) {
		return nil, fmt.Errorf("%w: 证书与私钥不匹配", ErrBadBundle)
	}

	return &CA{
		cert:  cert,
		key:   signer,
		cache: make(map[string]*tls.Certificate),
	}, nil
}

// parsePrivateKey 兼容 PKCS#8 与 RSA PKCS#1 两种私钥编码（外部工具生成的证书常见后者）。
func parsePrivateKey(block *pem.Block) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("私钥不是 RSA 类型")
		}
		return rsaKey, nil
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

// CA 一套可直接签发叶子证书的根证书（并发安全）。
//
// 调用方持有 CA 指针，CA 自身不感知"控制器又下发了一套新的"——换证书由 Holder 换指针完成，
// 这样正在跑的代理不会读到半新半旧的状态。
type CA struct {
	cert *x509.Certificate
	key  *rsa.PrivateKey

	mu    sync.Mutex
	cache map[string]*tls.Certificate
}

// RootCertificate 根证书本体
func (c *CA) RootCertificate() *x509.Certificate {
	if c == nil {
		return nil
	}
	return c.cert
}

// RootPEM 根证书 PEM 字节（下载页 / 信任库安装用）
func (c *CA) RootPEM() []byte {
	if c == nil || c.cert == nil {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.cert.Raw})
}

// Fingerprint 本 CA 的指纹（同 Bundle.Fingerprint，方便调用方只拿到 CA 时也能比指纹）
func (c *CA) Fingerprint() string {
	if c == nil || c.cert == nil {
		return ""
	}
	sum := sha256.Sum256(c.cert.Raw)
	return hex.EncodeToString(sum[:16])
}

// Leaf 按目标主机名签发（或复用缓存）一张叶子证书。
//
// 对应 go-mitmproxy 的 `cert.CA.GetCert` 语义：同一域名重复握手不应重复做 RSA 私钥运算，
// 因此按 CN 缓存；缓存随 CA 对象生命周期结束而失效（换根证书 = 换 CA 对象）。
func (c *CA) Leaf(host string) (*tls.Certificate, error) {
	if c == nil || c.cert == nil {
		return nil, ErrNoBundle
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("签发叶子证书失败: 目标主机名为空")
	}

	c.mu.Lock()
	if cert, ok := c.cache[host]; ok {
		c.mu.Unlock()
		return cert, nil
	}
	c.mu.Unlock()

	cert, err := c.signLeaf(host)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	// 同一域名可能被并发签发：后到的直接复用先到的，避免缓存里两把不同的私钥
	if existed, ok := c.cache[host]; ok {
		c.mu.Unlock()
		return existed, nil
	}
	c.cache[host] = cert
	c.mu.Unlock()
	return cert, nil
}

func (c *CA) signLeaf(host string) (*tls.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("生成叶子证书私钥失败: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   host,
			Organization: []string{organization},
		},
		NotBefore:          time.Now().Add(-48 * time.Hour),
		NotAfter:           time.Now().Add(365 * 24 * time.Hour),
		SignatureAlgorithm: x509.SHA256WithRSA,
		KeyUsage:           x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:        []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}

	// SNI 既可能是域名也可能是 IP 字面量，两者要放进不同的 SAN 字段，
	// 放错会被现代浏览器判为"证书名称不匹配"（Chrome 已不再回退看 CN）
	if ip := net.ParseIP(host); ip != nil {
		template.IPAddresses = []net.IP{ip}
	} else {
		template.DNSNames = []string{host}
	}

	der, err := x509.CreateCertificate(rand.Reader, template, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, fmt.Errorf("签发 %s 的证书失败: %w", host, err)
	}

	return &tls.Certificate{
		Certificate: [][]byte{der, c.cert.Raw}, // 带上根证书，部分客户端要求完整链
		PrivateKey:  key,
	}, nil
}

// ============================================================================
// Android 系统证书文件名（subject_hash_old）
// ============================================================================

// SubjectHashOld 计算 `openssl x509 -subject_hash_old` 的值，即 Android 系统证书库
// 要求的 `.0` 文件名前缀。
//
// 等价命令：openssl x509 -subject_hash_old -in root.cer  →  8cf42ea8
//
// 算法（与 OpenSSL X509_NAME_hash_old 逐字节一致）：
//  1. 取证书 Subject 的 DER 编码（x509.Certificate.RawSubject，即证书内原始字节）；
//  2. 对其做 MD5，取**前 4 字节**按**小端**拼成 uint32；
//  3. 输出 8 位小写十六进制。
//
// 纯标准库实现，用户机器上没有 openssl 也能算。此处的 MD5 仅用于复刻该命名规则，
// 不承担任何安全职责（改名规则是 Android 定死的，换算法反而不被识别）。
//
// 入参可以是 PEM 或裸 DER。
func SubjectHashOld(cert []byte) (string, error) {
	der := cert
	if block, _ := pem.Decode(cert); block != nil {
		der = block.Bytes
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return "", fmt.Errorf("解析根证书失败: %w", err)
	}
	return SubjectHashOldDER(parsed.RawSubject), nil
}

// SubjectHashOldDER 对 Subject 的 DER 编码计算 subject_hash_old（8 位小写 hex）。
func SubjectHashOldDER(rawSubject []byte) string {
	sum := md5.Sum(rawSubject)
	v := uint32(sum[0]) | uint32(sum[1])<<8 | uint32(sum[2])<<16 | uint32(sum[3])<<24
	return fmt.Sprintf("%08x", v)
}

// AndroidCertFileName Android 系统证书库（/system/etc/security/cacerts/）要求的文件名：
// `<subject_hash_old>.0`。每台机器生成的证书不同，文件名也不同——这里按当前证书自动算。
func AndroidCertFileName(cert []byte) (string, error) {
	h, err := SubjectHashOld(cert)
	if err != nil {
		return "", err
	}
	return h + ".0", nil
}

// ============================================================================
// 落盘 / 读取
// ============================================================================

// Paths 一套证书在某个目录下的三个文件路径
type Paths struct {
	Dir string
	Cer string
	PEM string
	Key string
}

// DirPaths 返回目录下三个证书文件的标准路径
func DirPaths(dir string) Paths {
	return Paths{
		Dir: dir,
		Cer: filepath.Join(dir, CertFileCer),
		PEM: filepath.Join(dir, CertFilePEM),
		Key: filepath.Join(dir, KeyFile),
	}
}

// SaveDir 把一套根证书写到 dir（三个文件名都是固定的，见包注释）。
//
// 私钥权限收紧到 0600：同机其他用户拿走私钥即可签发任意域名证书，等于可以对本机做中间人。
func SaveDir(dir string, b *Bundle) error {
	if b == nil || len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		return ErrBadBundle
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建证书目录 %s 失败: %w", dir, err)
	}
	p := DirPaths(dir)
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

// LoadDir 从 dir 读取一套根证书。
//
// 三个文件任一缺失都返回 ErrNoBundle（调用方据此决定"兜底自签"还是"等控制器下发"）：
// 只有证书没有私钥是**不可能**签发叶子证书的，当成"有证书"会让代理启动后全部握手失败。
func LoadDir(dir string) (*Bundle, error) {
	p := DirPaths(dir)

	// 证书优先读 root.cer；历史部署可能只有 TestSecscan.pem
	certPEM, err := os.ReadFile(p.Cer)
	if err != nil || len(certPEM) == 0 {
		certPEM, err = os.ReadFile(p.PEM)
		if err != nil || len(certPEM) == 0 {
			return nil, ErrNoBundle
		}
	}
	keyPEM, err := os.ReadFile(p.Key)
	if err != nil || len(keyPEM) == 0 {
		return nil, ErrNoBundle
	}
	return &Bundle{CertPEM: certPEM, KeyPEM: keyPEM}, nil
}

// LoadCA 从 dir 读取并解析出可用的 CA（不存在/非法都返回错误）。
func LoadCA(dir string) (*CA, error) {
	b, err := LoadDir(dir)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// EqualBundle 两套证书是否为同一张（指纹相同即视为相同，不看私钥编码差异）。
func EqualBundle(a, b *Bundle) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Fingerprint() != "" && a.Fingerprint() == b.Fingerprint()
}

// pemEncodeCert 把 DER 编码成 PEM CERTIFICATE（测试与内部复用）
func pemEncodeCert(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
