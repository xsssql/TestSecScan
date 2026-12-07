package tcpsec

// pki.go —— 内建 CA 与证书签发/校验/吊销（2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 旧协议（v1）四端共用一把 TcpKey 做 AES-GCM，**没有节点身份、没有吊销、没有前向保密**：
// 密钥一旦泄露，攻击者可以冒充任意节点、冒充控制器、解密全部流量（见提案文档第一章）。
//
// v2 用「控制器内建 CA + 每节点独立证书 + TLS 1.3 双向认证」替代共享密钥：
//   - 控制器首次启动生成 CA（**ECDSA P-256**），根私钥只落在控制器上；
//   - 每个节点**本地生成密钥对**（Ed25519），只把 CSR 发上来换证书，**私钥永不出机器**；
//   - 证书 SAN = `spiffe://testsecscan/<role>/<uuid>`，身份既含角色又含实例；
//   - 证书有效期默认 30 天（短有效期让"偷走的证书"自然失效，不依赖 CRL 及时下发）；
//   - 吊销名单落盘，握手后额外校验（TLS 本身不管吊销）。
//
// 双向认证的两个方向都由本文件支撑：
//   - 控制器验节点：ClientCAs = CA + tls.VerifyClientCertIfGiven（见 server.go），
//     握手后再过 PeerIdentity（SAN 解析 + 吊销 + 有效期）；
//   - 节点验控制器：ServerCertificate() 签发的服务端证书（SAN 含控制器地址），
//     节点侧用 CA 做 RootCAs 完整校验（见各端客户端，**不得**用 InsecureSkipVerify）。
//
// ============================================================================
// 为什么 CA 与服务端证书用 ECDSA P-256，而节点证书仍用 Ed25519
// ============================================================================
// 这是被 GUI 的实际运行时**逼出来**的约束，不是偏好：
//
//   - GUI 跑在 Electron 里，TLS 栈是 BoringSSL。Electron 22 的 BoringSSL 在 ClientHello
//     的 signature_algorithms 里**只广告 9 个算法**（ECDSA P-256/P-384、RSA-PSS、RSA-PKCS1），
//     **不含 Ed25519**；
//   - Go 的 TLS 1.3 服务端会用客户端广告的算法去匹配**自己服务端证书**的签名算法
//     （crypto/tls/handshake_server_tls13.go 的 selectSignatureScheme），匹配不上就直接中断：
//     `tls: peer doesn't support any of the certificate's signature algorithms`，
//     客户端侧只看到 `SSLV3_ALERT_HANDSHAKE_FAILURE`（alert 40）——**连注册都进不去**，
//     因为 /enroll 也走同一个 TLS 握手。
//   - 证书链上每一环的签名算法都要被客户端支持，所以**CA 也必须是 ECDSA**：CA 若是 Ed25519，
//     它对服务端证书的签名是 Ed25519，同样不在 BoringSSL 的列表里。
//   - 节点证书（客户端证书）**可以继续用 Ed25519**：BoringSSL 用它签 CertificateVerify 没问题
//     （只是不广告而已），Go 侧验证 Ed25519 客户端证书与 Ed25519 签名也完全支持。
//     已实测：ECDSA CA + ECDSA 服务端证书 + Ed25519 客户端证书，在 Electron 22 下双向认证通过。
//
// 结论：CA 与服务端证书 = ECDSA P-256；节点身份证书 = Ed25519（不变）。
// 注意 Electron 22 报错里的 `..\..\third_party\boringssl\src\ssl\tls_record.cc` 是 BoringSSL
// 的特征路径；用 **Node 直跑**（OpenSSL 3）复现不出这个问题，所以回归测试必须在 Electron 下跑
// （见 TestSecScanGui/tests/tcpSecElectronTls.test.ts）。
//
// 私钥落盘保护：文件权限尽力设为 0600。Windows 下 POSIX 权限位不生效，需由安装包/运维
// 收紧 ACL（见提案文档「待决策点 5」）。

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 默认有效期。节点证书刻意取短：被窃取的证书最多活 30 天，且续签要经过已认证通道。
const (
	DefaultNodeCertTTL   = 30 * 24 * time.Hour
	DefaultCACertTTL     = 10 * 365 * 24 * time.Hour
	DefaultServerCertTTL = 5 * 365 * 24 * time.Hour
)

// errLegacyPKIFormat 磁盘上的 PKI 不是当前要求的算法（ECDSA P-256）。
//
// 旧版曾用 Ed25519 做 CA 与服务端证书，而 Electron 的 BoringSSL 不支持 Ed25519 签名算法，
// GUI 会卡在 TLS 握手（见文件头）。这种 PKI 无法"就地升级"——换算法必然换密钥，所有已签发
// 的节点证书都会失效。按本文件既有约定（**不静默重建 CA**），这里报错让人确认，而不是
// 悄悄重建把全集群证书作废。
var errLegacyPKIFormat = errors.New(
	"PKI 算法不受支持：CA 与服务端证书必须使用 ECDSA P-256（Ed25519 会让 GUI 的 BoringSSL 握手失败）。" +
		"修法：删除 PKI 目录（控制器为 ctl.TcpSec.PKIDir，默认 certs/tcpsec）后重启控制器以重建 CA；" +
		"重建会使已签发的节点证书全部失效，各端还需删除自己的证书目录（扫描节点 certs/scannode、" +
		"AiAgent certs/aiagent、GUI certs/gui）以便用注册令牌重新注册")

// 文件名（都在 PKI 目录下）
const (
	caKeyFile      = "ca.key"
	caCertFile     = "ca.crt"
	serverKeyFile  = "server.key"
	serverCertFile = "server.crt"
	revokedFile    = "revoked.json"
)

// PKI 控制器内建 CA。所有方法并发安全。
type PKI struct {
	dir string

	mu         sync.RWMutex
	caCert     *x509.Certificate
	caKey      crypto.Signer // ECDSA P-256（见文件头「为什么 CA 用 ECDSA」）
	caPEM      []byte
	serverCert *tls.Certificate
	revoked    map[string]bool // UUID → 已吊销
}

// revokedDoc revoked.json 的结构（单独一层便于以后加字段：吊销时间、操作人）。
type revokedDoc struct {
	Revoked []string `json:"revoked"`
}

// LoadOrCreatePKI 从 dir 加载 CA；不存在则生成。
//
// extraServerNames 追加到控制器服务端证书的 SAN（DNS 名或 IP）。控制器服务端证书的 SAN 必须
// 覆盖「节点实际连接用的地址」，否则节点的完整校验会失败——所以这里默认带上 localhost、
// 127.0.0.1 与本机所有非回环 IP，运营时若用域名/额外网卡地址连接，通过配置补充。
func LoadOrCreatePKI(dir string, extraServerNames []string) (*PKI, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("PKI 目录不能为空")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建 PKI 目录失败: %w", err)
	}
	p := &PKI{dir: dir, revoked: map[string]bool{}}

	caKeyPath := filepath.Join(dir, caKeyFile)
	caCertPath := filepath.Join(dir, caCertFile)

	keyExists := fileExists(caKeyPath)
	certExists := fileExists(caCertPath)
	switch {
	case keyExists && certExists:
		if err := p.loadCA(caKeyPath, caCertPath); err != nil {
			return nil, err
		}
	case keyExists != certExists:
		// 半成品状态：只有一半文件说明上次生成中断，或有人手工删了一个。
		// 直接报错而不是悄悄重建——重建会让所有已签发证书失效，必须由人确认。
		return nil, fmt.Errorf("PKI 目录不完整（%s=%v %s=%v）：请成对保留或成对删除后重启",
			caKeyFile, keyExists, caCertFile, certExists)
	default:
		if err := p.createCA(caKeyPath, caCertPath); err != nil {
			return nil, err
		}
	}

	if err := p.loadRevoked(filepath.Join(dir, revokedFile)); err != nil {
		return nil, err
	}
	if err := p.ensureServerCert(extraServerNames); err != nil {
		return nil, err
	}
	return p, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func (p *PKI) createCA(keyPath, certPath string) error {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("生成 CA 密钥失败: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "TestSecScan Controller CA", Organization: []string{"TestSecScan"}},
		NotBefore:             now.Add(-time.Hour), // 容忍轻微时钟偏差
		NotAfter:              now.Add(DefaultCACertTTL),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0, // 只签发叶子证书，不允许下级 CA
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return fmt.Errorf("自签 CA 证书失败: %w", err)
	}
	if err := writeFile0600(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(priv)})); err != nil {
		return fmt.Errorf("写入 CA 私钥失败: %w", err)
	}
	if err := writeFile0600(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return fmt.Errorf("写入 CA 证书失败: %w", err)
	}
	p.caKey = priv
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return fmt.Errorf("解析刚生成的 CA 证书失败: %w", err)
	}
	p.caCert = cert
	p.caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return nil
}

func (p *PKI) loadCA(keyPath, certPath string) error {
	keyRaw, err := os.ReadFile(keyPath)
	if err != nil {
		return fmt.Errorf("读取 CA 私钥失败: %w", err)
	}
	keyBlock, _ := pem.Decode(keyRaw)
	if keyBlock == nil {
		return errors.New("CA 私钥不是合法 PEM")
	}
	key, err := parseECDSAPrivateKey(keyBlock.Bytes)
	if err != nil {
		return err
	}
	certRaw, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("读取 CA 证书失败: %w", err)
	}
	certBlock, _ := pem.Decode(certRaw)
	if certBlock == nil {
		return errors.New("CA 证书不是合法 PEM")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return fmt.Errorf("解析 CA 证书失败: %w", err)
	}
	if !cert.IsCA {
		return errors.New("CA 证书的 IsCA 为 false，拒绝作为 CA 使用")
	}
	// CA 证书公钥与私钥必须同为 ECDSA：证书是 Ed25519 而私钥是 ECDSA（或反之）说明 PKI 目录
	// 被混搭过，签出来的链在 Electron 侧会握手失败（见文件头），必须让人处理而不是继续跑。
	if _, ok := cert.PublicKey.(*ecdsa.PublicKey); !ok {
		return fmt.Errorf("%w（CA 证书公钥类型为 %T）", errLegacyPKIFormat, cert.PublicKey)
	}
	if time.Now().After(cert.NotAfter) {
		return fmt.Errorf("CA 证书已于 %s 过期，需重新生成 PKI", cert.NotAfter.Format(time.RFC3339))
	}
	p.caKey, p.caCert, p.caPEM = key, cert, certRaw
	return nil
}

func (p *PKI) loadRevoked(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // 还没有吊销记录
		}
		return fmt.Errorf("读取吊销名单失败: %w", err)
	}
	var doc revokedDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("解析吊销名单失败: %w", err)
	}
	for _, u := range doc.Revoked {
		if u != "" {
			p.revoked[u] = true
		}
	}
	return nil
}

// CACertPEM 返回 CA 证书 PEM（供节点侧做 RootCAs 校验控制器证书）。
func (p *PKI) CACertPEM() []byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]byte(nil), p.caPEM...)
}

// CAPool 返回只含本 CA 的证书池（用作 tls.ClientCAs / RootCAs）。
func (p *PKI) CAPool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(p.caCert)
	return pool
}

// ServerCertificate 返回控制器监听用的服务端证书（由内建 CA 签发）。
func (p *PKI) ServerCertificate() tls.Certificate {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.serverCert == nil {
		return tls.Certificate{}
	}
	return *p.serverCert
}

// EnsureServerNames 追加/刷新服务端证书 SAN（运行期自动学习节点连接地址用）。
//
// 与启动时 LoadOrCreatePKI 走同一套 ensureServerCert：只换服务端证书、不动 CA，
// 已签发节点证书不受影响。返回后 pki.ServerCertificate() 立即返回新证书。
func (p *PKI) EnsureServerNames(extra []string) error {
	return p.ensureServerCert(extra)
}

// ensureServerCert 确保控制器服务端证书存在且 SAN 覆盖给定名字；不覆盖则重新签发。
func (p *PKI) ensureServerCert(extraNames []string) error {
	// 运行期会因自动学习连接地址而重签；与 ServerCertificate 的 RLock 保护同一个字段。
	p.mu.Lock()
	defer p.mu.Unlock()

	keyPath := filepath.Join(p.dir, serverKeyFile)
	certPath := filepath.Join(p.dir, serverCertFile)

	want := collectServerNames(extraNames)

	if fileExists(keyPath) && fileExists(certPath) {
		cert, err := loadTLSCert(keyPath, certPath)
		// 复用条件必须含**公钥类型**：旧的 Ed25519 服务端证书即使 SAN 齐全、没过期也不能用，
		// 否则 Electron 侧握手依旧被 Go 服务端拒绝（见文件头）。
		if err == nil && certKeyIsECDSA(cert) && certHasNames(cert, want) && !certExpiringSoon(cert, 30*24*time.Hour) {
			p.serverCert = cert
			return nil
		}
		// SAN 不覆盖 / 即将过期 / 算法是旧的 Ed25519 → 重新签发。
		// 重签只换服务端证书本身，**不动 CA**，因此不会让已签发的节点证书失效。
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("生成控制器服务端密钥失败: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "TestSecScan Controller", Organization: []string{"TestSecScan"}},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(DefaultServerCertTTL),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, n := range want {
		if ip := net.ParseIP(n); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, p.caCert, &priv.PublicKey, p.caKey)
	if err != nil {
		return fmt.Errorf("签发控制器服务端证书失败: %w", err)
	}
	if err := writeFile0600(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(priv)})); err != nil {
		return fmt.Errorf("写入控制器服务端私钥失败: %w", err)
	}
	if err := writeFile0600(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return fmt.Errorf("写入控制器服务端证书失败: %w", err)
	}
	cert, err := loadTLSCert(keyPath, certPath)
	if err != nil {
		return err
	}
	p.serverCert = cert
	return nil
}

// collectServerNames 汇总服务端证书应覆盖的名字：localhost + 回环 + 本机网卡 IP + 配置追加。
func collectServerNames(extra []string) []string {
	set := map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP != nil {
					set[ipnet.IP.String()] = true
				}
			}
		}
	}
	for _, n := range extra {
		n = strings.TrimSpace(n)
		if n != "" {
			set[n] = true
		}
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	return out
}

// certKeyIsECDSA 服务端证书的公钥是否为 ECDSA（当前唯一被 Electron/BoringSSL 接受的算法，
// 见文件头）。旧版 Ed25519 服务端证书必须走重签路径，不能被复用。
func certKeyIsECDSA(cert *tls.Certificate) bool {
	if cert == nil || len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	_, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	return ok
}

func certHasNames(cert *tls.Certificate, want []string) bool {
	if len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	have := map[string]bool{}
	for _, d := range leaf.DNSNames {
		have[d] = true
	}
	for _, ip := range leaf.IPAddresses {
		have[ip.String()] = true
	}
	for _, n := range want {
		if !have[n] {
			return false
		}
	}
	return true
}

func certExpiringSoon(cert *tls.Certificate, within time.Duration) bool {
	if len(cert.Certificate) == 0 {
		return true
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return true
	}
	return time.Now().Add(within).After(leaf.NotAfter)
}

func loadTLSCert(keyPath, certPath string) (*tls.Certificate, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("加载证书对失败: %w", err)
	}
	return &cert, nil
}

// IssueFromCSR 用节点提交的 CSR 签发证书。
//
// 私钥由节点本地生成（CSR 里只有公钥），控制器无法也不需要接触节点私钥——这是
// 「一台被攻陷不等于全部失守」的前提。
func (p *PKI) IssueFromCSR(csrDER []byte, role, uuid string, ttl time.Duration) (certPEM []byte, notAfter time.Time, err error) {
	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("解析 CSR 失败: %w", err)
	}
	// CheckSignature 必须调用：不校验的话任何人都能提交一份「公钥是别人的」CSR，
	// 从而拿到一张绑定他人公钥的证书（经典 CSR 投毒）。
	if err := csr.CheckSignature(); err != nil {
		return nil, time.Time{}, fmt.Errorf("CSR 签名校验失败: %w", err)
	}
	return p.IssueForPublicKey(csr.PublicKey, role, uuid, ttl)
}

// IssueForPublicKey 用**已校验过的**公钥签发证书（CSR 路径与"裸公钥+持有证明"路径共用）。
func (p *PKI) IssueForPublicKey(pub crypto.PublicKey, role, uuid string, ttl time.Duration) (certPEM []byte, notAfter time.Time, err error) {
	if !ValidRole(role) {
		return nil, time.Time{}, fmt.Errorf("未知角色 %q", role)
	}
	if strings.TrimSpace(uuid) == "" {
		return nil, time.Time{}, errors.New("UUID 不能为空")
	}
	if ttl <= 0 {
		ttl = DefaultNodeCertTTL
	}
	uri := BuildURI(role, uuid)
	parsedURI, err := parseURISAN(uri)
	if err != nil {
		return nil, time.Time{}, err
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, time.Time{}, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: uuid, Organization: []string{"TestSecScan"}},
		NotBefore:    now.Add(-time.Hour), // 容忍节点与控制器之间的轻微时钟偏差
		NotAfter:     now.Add(ttl),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:         []*url.URL{parsedURI},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, p.caCert, pub, p.caKey)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("签发节点证书失败: %w", err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("解析刚签发的节点证书失败: %w", err)
	}
	return certPEM, leaf.NotAfter, nil
}

// PeerIdentity 从**已完成 TLS 校验**的证书链里取出节点身份。
//
// 前置条件：调用方必须已经让 TLS 用 CA 校验过客户端证书（server.go 的
// ClientAuth=VerifyClientCertIfGiven + ClientCAs=CAPool），本函数只做
// 「SAN 解析 + 吊销 + 有效期」这三件 TLS 不做的事。
func (p *PKI) PeerIdentity(certs []*x509.Certificate) (role, uuid string, err error) {
	if len(certs) == 0 {
		return "", "", errors.New("对端未提供客户端证书")
	}
	leaf := certs[0]

	p.mu.RLock()
	revoked := p.revoked
	p.mu.RUnlock()

	now := time.Now()
	if now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return "", "", fmt.Errorf("客户端证书不在有效期内（%s ~ %s）",
			leaf.NotBefore.Format(time.RFC3339), leaf.NotAfter.Format(time.RFC3339))
	}

	// 只认 URI SAN，且必须**恰好一条**本系统的身份 URI：避免签发出多身份证书后被
	// 「取第一条」的宽松逻辑绕过（例如同时塞入 gui 与 scan 两条 URI）。
	var found []string
	for _, u := range leaf.URIs {
		if u == nil {
			continue
		}
		if strings.HasPrefix(u.String(), uriPrefix) {
			found = append(found, u.String())
		}
	}
	if len(found) != 1 {
		return "", "", fmt.Errorf("客户端证书必须且只能包含一条 %s 身份 URI（实际 %d 条）", uriPrefix, len(found))
	}
	role, uuid, err = ParseURI(found[0])
	if err != nil {
		return "", "", err
	}
	if revoked[uuid] {
		return "", "", fmt.Errorf("节点 %s 已被吊销", uuid)
	}
	return role, uuid, nil
}

// Revoke 把节点加入吊销名单并落盘。已建立的连接不会立刻断开（调用方可另行断开），
// 但该节点的**续签与重连**会被拒绝。
func (p *PKI) Revoke(uuid string) error {
	if strings.TrimSpace(uuid) == "" {
		return errors.New("UUID 不能为空")
	}
	p.mu.Lock()
	p.revoked[uuid] = true
	list := make([]string, 0, len(p.revoked))
	for u := range p.revoked {
		list = append(list, u)
	}
	p.mu.Unlock()

	doc := revokedDoc{Revoked: list}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化吊销名单失败: %w", err)
	}
	if err := writeFile0600(filepath.Join(p.dir, revokedFile), raw); err != nil {
		return fmt.Errorf("写入吊销名单失败: %w", err)
	}
	return nil
}

// CACert 返回 CA 证书对象（供指纹核对等只读用途）。
func (p *PKI) CACert() *x509.Certificate {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.caCert
}

// ReloadRevoked 重新读取吊销名单文件，返回**本次新增**的吊销 UUID。
//
// 为什么需要：命令行运维工具（`TestSecController tcpsec node revoke`）是**独立进程**，
// 它写 revoked.json 时，正在运行的控制器内存里还是旧名单——若不重载，
// 被吊销的节点仍能重连、已建立的连接也不会断。控制器因此需要一个周期性重载。
func (p *PKI) ReloadRevoked() ([]string, error) {
	path := filepath.Join(p.dir, revokedFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取吊销名单失败: %w", err)
	}
	var doc revokedDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析吊销名单失败: %w", err)
	}
	var added []string
	p.mu.Lock()
	for _, u := range doc.Revoked {
		if u == "" || p.revoked[u] {
			continue
		}
		p.revoked[u] = true
		added = append(added, u)
	}
	p.mu.Unlock()
	return added, nil
}

// IsRevoked 该 UUID 是否已被吊销。
func (p *PKI) IsRevoked(uuid string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.revoked[uuid]
}

// ---------- 内部工具 ----------

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("生成证书序列号失败: %w", err)
	}
	return n, nil
}

// Fingerprint 证书公钥指纹（sha256 前 8 字节 hex），用于节点台账与人工核对。
func Fingerprint(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return hex.EncodeToString(sum[:8])
}
