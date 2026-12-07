package tcpsec

// pki_algo_test.go —— PKI 算法选择的回归测试（2026-09-19 新增）
//
// 为什么需要它：GUI 跑在 Electron（BoringSSL）里，其 ClientHello 的 signature_algorithms
// **不含 Ed25519**；Go 的 TLS 1.3 服务端会用客户端广告的算法匹配**自己服务端证书**的签名
// 算法，匹配不上就直接中断握手。曾经用 Ed25519 做 CA/服务端证书时，GUI 的表现是
// `SSLV3_ALERT_HANDSHAKE_FAILURE`，而**用 Node 直跑同一个客户端却完全正常**（Node 用 OpenSSL 3，
// 认 Ed25519），所以这个坑在纯 Go 测试和纯 Node 测试里都看不出来。
//
// 本文件守住两条底线：
//  1. 新建 PKI 的 CA 与服务端证书必须是 ECDSA P-256（否则 GUI 连不上）；
//  2. 磁盘上已有的 Ed25519 PKI **必须报错**而不是被静默重建（重建会让全集群证书作废）。
//
// 跨运行时的真实握手验证在 GUI 侧：TestSecScanGui/tests/tcpSecElectronTls.test.ts
// （用 ELECTRON_RUN_AS_NODE 起 Electron 的 BoringSSL 去连真实 Go 服务端）。

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPKIUsesECDSAP256 CA 与服务端证书必须是 ECDSA P-256。
func TestPKIUsesECDSAP256(t *testing.T) {
	dir := t.TempDir()
	p, err := LoadOrCreatePKI(dir, nil)
	if err != nil {
		t.Fatalf("LoadOrCreatePKI 失败: %v", err)
	}

	// ① CA
	ca := p.CACert()
	if ca == nil {
		t.Fatal("CACert 为 nil")
	}
	caPub, ok := ca.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		t.Fatalf("CA 公钥必须是 ECDSA，实际 %T（Ed25519 会让 GUI 的 BoringSSL 握手失败）", ca.PublicKey)
	}
	if caPub.Curve.Params().Name != "P-256" {
		t.Fatalf("CA 曲线必须是 P-256，实际 %s", caPub.Curve.Params().Name)
	}
	if ca.SignatureAlgorithm != x509.ECDSAWithSHA256 {
		t.Fatalf("CA 签名算法必须是 ECDSA-SHA256，实际 %v", ca.SignatureAlgorithm)
	}

	// ② 服务端证书
	srv := p.ServerCertificate()
	if len(srv.Certificate) == 0 {
		t.Fatal("ServerCertificate 为空")
	}
	leaf, err := x509.ParseCertificate(srv.Certificate[0])
	if err != nil {
		t.Fatalf("解析服务端证书失败: %v", err)
	}
	srvPub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		t.Fatalf("服务端证书公钥必须是 ECDSA，实际 %T（Ed25519 会让 GUI 的 BoringSSL 握手失败）", leaf.PublicKey)
	}
	if srvPub.Curve.Params().Name != "P-256" {
		t.Fatalf("服务端证书曲线必须是 P-256，实际 %s", srvPub.Curve.Params().Name)
	}
	// 链上每一环的签名算法都要被 BoringSSL 支持，所以叶子由 CA 签出来的也必须是 ECDSA
	if leaf.SignatureAlgorithm != x509.ECDSAWithSHA256 {
		t.Fatalf("服务端证书签名算法必须是 ECDSA-SHA256，实际 %v", leaf.SignatureAlgorithm)
	}
}

// TestPKIRejectsLegacyEd25519CA 磁盘上的 Ed25519 CA 必须报错，不得静默重建。
func TestPKIRejectsLegacyEd25519CA(t *testing.T) {
	dir := t.TempDir()
	writeLegacyEd25519CA(t, dir)

	_, err := LoadOrCreatePKI(dir, nil)
	if err == nil {
		t.Fatal("Ed25519 CA 应当被拒绝，却成功加载了（会把全集群证书作废或让 GUI 连不上）")
	}
	if !errors.Is(err, errLegacyPKIFormat) {
		t.Fatalf("错误应当是 errLegacyPKIFormat，实际: %v", err)
	}
	// 报错而非重建：文件必须原样保留，等人确认
	if _, statErr := os.Stat(filepath.Join(dir, caKeyFile)); statErr != nil {
		t.Fatalf("报错时不得改动磁盘上的 CA 私钥: %v", statErr)
	}
}

// TestServerCertReissuedWhenKeyIsNotECDSA 旧的 Ed25519 服务端证书必须被重签（CA 不动）。
func TestServerCertReissuedWhenKeyIsNotECDSA(t *testing.T) {
	dir := t.TempDir()
	p, err := LoadOrCreatePKI(dir, nil)
	if err != nil {
		t.Fatalf("LoadOrCreatePKI 失败: %v", err)
	}
	// 把服务端证书替换成 Ed25519 的（模拟旧版遗留），CA 保持不变
	writeLegacyEd25519ServerCert(t, dir, p)

	p2, err := LoadOrCreatePKI(dir, nil)
	if err != nil {
		t.Fatalf("重新加载失败: %v", err)
	}
	leaf, err := x509.ParseCertificate(p2.ServerCertificate().Certificate[0])
	if err != nil {
		t.Fatalf("解析服务端证书失败: %v", err)
	}
	if _, ok := leaf.PublicKey.(*ecdsa.PublicKey); !ok {
		t.Fatalf("旧的 Ed25519 服务端证书必须被重签为 ECDSA，实际 %T", leaf.PublicKey)
	}
	// 重签只换服务端证书，CA 必须原样保留（否则已签发的节点证书全废）
	if p2.CACert().SerialNumber.Cmp(p.CACert().SerialNumber) != 0 {
		t.Fatal("重签服务端证书不应改动 CA")
	}
}

// ---------------- 测试辅助：伪造旧版 Ed25519 产物 ----------------

func legacyEd25519CA(t *testing.T, dir string) (*x509.Certificate, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 Ed25519 密钥失败: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "TestSecScan Controller CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatalf("自签 Ed25519 CA 失败: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("解析 Ed25519 CA 失败: %v", err)
	}
	return cert, priv
}

func writeLegacyEd25519CA(t *testing.T, dir string) {
	t.Helper()
	cert, priv := legacyEd25519CA(t, dir)
	if err := os.WriteFile(filepath.Join(dir, caKeyFile),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(priv)}), 0o600); err != nil {
		t.Fatalf("写旧版 CA 私钥失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, caCertFile),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatalf("写旧版 CA 证书失败: %v", err)
	}
}

// writeLegacyEd25519ServerCert 用**当前 CA** 给一个 Ed25519 公钥签一张服务端证书并落盘，
// 模拟「CA 已经是 ECDSA、但服务端证书还是旧版 Ed25519」的中间状态。
func writeLegacyEd25519ServerCert(t *testing.T, dir string, p *PKI) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成 Ed25519 密钥失败: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "TestSecScan Controller"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     collectServerNames(nil),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, p.caCert, pub, p.caKey)
	if err != nil {
		t.Fatalf("用当前 CA 签发 Ed25519 服务端证书失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, serverKeyFile),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(priv)}), 0o600); err != nil {
		t.Fatalf("写旧版服务端私钥失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, serverCertFile),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("写旧版服务端证书失败: %v", err)
	}
}
