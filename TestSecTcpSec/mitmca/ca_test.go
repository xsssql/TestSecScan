package mitmca

// ca_test.go —— 根证书生成/落盘/解析/签发叶子证书的单测（2026-09-23）
//
// 重点覆盖三类"错了会静默出问题"的情形：
//  1. **证书与私钥必须成对**：不成对的组合若被接受，代理启动不报错、握手全部失败；
//  2. **落地文件名固定**：root.cer / TestSecscan.pem / TestSecscan.key 是用户指定的，
//     改名会同时影响下载页与信任库安装（有回归价值）；
//  3. **重启不换证书**：Ensure 第二次调用必须复用磁盘上那套——换了等于用户已装的信任失效。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGenerateAndParse(t *testing.T) {
	b, err := Generate()
	if err != nil {
		t.Fatalf("生成根证书失败: %v", err)
	}
	if b.Fingerprint() == "" {
		t.Fatal("生成后指纹为空")
	}

	ca, err := Parse(b)
	if err != nil {
		t.Fatalf("解析自生成证书失败: %v", err)
	}
	if !ca.RootCertificate().IsCA {
		t.Fatal("生成的证书 IsCA=false")
	}
	if ca.Fingerprint() != b.Fingerprint() {
		t.Fatalf("CA 指纹与 Bundle 指纹不一致: %s vs %s", ca.Fingerprint(), b.Fingerprint())
	}
}

func TestParseRejectsMismatchedKey(t *testing.T) {
	a, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	// 证书取 a、私钥取 other：必须被拒绝
	if _, err := Parse(&Bundle{CertPEM: a.CertPEM, KeyPEM: other.KeyPEM}); err == nil {
		t.Fatal("证书与私钥不匹配时 Parse 未报错")
	}
	// 缺字段同样要拒
	if _, err := Parse(&Bundle{CertPEM: a.CertPEM}); err == nil {
		t.Fatal("缺少私钥时 Parse 未报错")
	}
	if _, err := Parse(&Bundle{CertPEM: []byte("not a pem"), KeyPEM: a.KeyPEM}); err == nil {
		t.Fatal("非法证书内容 Parse 未报错")
	}
}

func TestSaveLoadDirRoundTrip(t *testing.T) {
	dir := t.TempDir()

	b, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveDir(dir, b); err != nil {
		t.Fatalf("落盘失败: %v", err)
	}

	// 文件名是用户指定的三者，改这里会破坏下载页与信任库安装
	for _, name := range []string{CertFileCer, CertFilePEM, KeyFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("落盘后应存在 %s: %v", name, err)
		}
	}

	loaded, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !EqualBundle(b, loaded) {
		t.Fatalf("落盘/读取后指纹变化: %s -> %s", b.Fingerprint(), loaded.Fingerprint())
	}

	_, err = LoadCA(dir)
	if err != nil {
		t.Fatalf("LoadCA 失败: %v", err)
	}
}

func TestLoadDirOnlyPEMFallback(t *testing.T) {
	dir := t.TempDir()
	b, _ := Generate()
	if err := SaveDir(dir, b); err != nil {
		t.Fatal(err)
	}
	// 删掉 root.cer：只剩 TestSecscan.pem 时仍应能读出来（历史目录兼容）
	if err := os.Remove(filepath.Join(dir, CertFileCer)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDir(dir); err != nil {
		t.Fatalf("只剩 PEM 时读取失败: %v", err)
	}
}

func TestLoadDirMissingKeyIsNoBundle(t *testing.T) {
	dir := t.TempDir()
	b, _ := Generate()
	if err := SaveDir(dir, b); err != nil {
		t.Fatal(err)
	}
	// 只有证书没私钥：必须报 ErrNoBundle（当成"没有"），而不是"有证书"
	if err := os.Remove(filepath.Join(dir, KeyFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDir(dir); err != ErrNoBundle {
		t.Fatalf("缺私钥时应返回 ErrNoBundle，实际: %v", err)
	}
}

func TestEnsureReusesExisting(t *testing.T) {
	Reset()
	defer Reset()

	dir := t.TempDir()
	b, _ := Generate()
	if err := SaveDir(dir, b); err != nil {
		t.Fatal(err)
	}

	ca, generated, err := Ensure(dir, true)
	if err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	if generated {
		t.Fatal("磁盘已有证书时不应重新生成（重启换证书会让用户已安装的信任失效）")
	}
	if ca.Fingerprint() != b.Fingerprint() {
		t.Fatalf("Ensure 载入的证书与磁盘上的不一致: %s vs %s", ca.Fingerprint(), b.Fingerprint())
	}

	// 第二次调用应命中内存缓存
	ca2, generated2, err := Ensure(dir, true)
	if err != nil || generated2 || ca2 != ca {
		t.Fatalf("第二次 Ensure 应复用内存中的 CA，实际 generated=%v err=%v", generated2, err)
	}
}

func TestEnsureGenerateWhenAbsent(t *testing.T) {
	Reset()
	defer Reset()

	dir := t.TempDir()
	ca, generated, err := Ensure(dir, true)
	if err != nil {
		t.Fatalf("Ensure(generate=true) 失败: %v", err)
	}
	if !generated {
		t.Fatal("目录为空且 generate=true 时应新生成")
	}
	if ca.Fingerprint() == "" {
		t.Fatal("新生成的 CA 指纹为空")
	}
	// 应已落盘
	if _, err := LoadDir(dir); err != nil {
		t.Fatalf("新生成的证书应已落盘: %v", err)
	}
}

func TestEnsureNoGenerateWithoutFile(t *testing.T) {
	Reset()
	defer Reset()

	if _, _, err := Ensure(t.TempDir(), false); err != ErrNoBundle {
		t.Fatalf("generate=false 且无证书时应返回 ErrNoBundle，实际: %v", err)
	}
}

func TestLeafCertificate(t *testing.T) {
	Reset()
	defer Reset()

	ca, _, err := Ensure(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}

	// 域名
	leaf, err := ca.Leaf("example.com")
	if err != nil {
		t.Fatalf("签发域名叶子证书失败: %v", err)
	}
	if len(leaf.Certificate) < 2 {
		t.Fatal("叶子证书应带上根证书构成完整链")
	}
	// 缓存：同一域名两次应拿到同一对象
	leaf2, err := ca.Leaf("example.com")
	if err != nil {
		t.Fatal(err)
	}
	if leaf2 != leaf {
		t.Fatal("同一域名应命中缓存（避免重复 RSA 运算）")
	}

	// IP 字面量走 SAN.IPAddresses（放错字段浏览器会判名称不匹配）
	if _, err := ca.Leaf("192.0.2.10"); err != nil {
		t.Fatalf("签发 IP 叶子证书失败: %v", err)
	}

	if _, err := ca.Leaf(""); err == nil {
		t.Fatal("空主机名应报错")
	}
}

func TestCurrentBundleRoundTrip(t *testing.T) {
	Reset()
	defer Reset()

	dir := t.TempDir()
	orig, _ := Generate()
	if _, err := Set(dir, orig); err != nil {
		t.Fatalf("Set 失败: %v", err)
	}

	out := CurrentBundle()
	if out == nil {
		t.Fatal("CurrentBundle 为 nil")
	}
	if !EqualBundle(orig, out) {
		t.Fatal("CurrentBundle 导出的证书与填入的不一致")
	}
	// 导出的包必须能再解析（控制器发给节点的正是这个形态）
	if _, err := Parse(out); err != nil {
		t.Fatalf("导出的 Bundle 无法解析: %v", err)
	}
	if Dir() != dir {
		t.Fatalf("Dir() 应为 %s，实际 %s", dir, Dir())
	}
}

func TestParseRejectsNonCA(t *testing.T) {
	// 用叶子证书冒充根证书：必须拒绝，否则节点会把一张无法签发的证书装进信任库
	Reset()
	defer Reset()
	ca, _, err := Ensure(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := ca.Leaf("example.com")
	if err != nil {
		t.Fatal(err)
	}
	leafPEM := pemEncodeCert(leaf.Certificate[0])
	if _, err := Parse(&Bundle{CertPEM: leafPEM, KeyPEM: CurrentBundle().KeyPEM}); err == nil {
		t.Fatal("非 CA 证书应被 Parse 拒绝")
	}
}

// ============================================================================
// Android 系统证书文件名（subject_hash_old）
// ============================================================================

// opensslSubjectHashOldGoldenPEM 是用户现场的真实证书，其
// `openssl x509 -subject_hash_old -in root.cer` 输出为 8cf42ea8。
//
// 这就是"Go 实现与 OpenSSL 一致"的黄金基准：算法写错不会报错，只会让证书
// 推到 Android 系统库后不被识别（表现为"装了证书但抓不到 HTTPS"），
// 现场很难定位，因此必须用真实向量钉死。
const opensslSubjectHashOldGoldenPEM = `-----BEGIN CERTIFICATE-----
MIIDQzCCAiugAwIBAgIQEn0gBq9V3uwtjyHfAXDUnTANBgkqhkiG9w0BAQsFADAs
MRQwEgYDVQQKEwtUZXN0U2VjU2NhbjEUMBIGA1UEAxMLVGVzdFNlY1NjYW4wHhcN
MjYxMDI2MDcxMjM4WhcNMzYxMDI1MDcxMjM4WjAsMRQwEgYDVQQKEwtUZXN0U2Vj
U2NhbjEUMBIGA1UEAxMLVGVzdFNlY1NjYW4wggEiMA0GCSqGSIb3DQEBAQUAA4IB
DwAwggEKAoIBAQDlJsNgHT962YAOL9QA3OgG5Bhyc563BJ0GuUuqQX3Fvgh89/QS
PKGd+8gBOJRgO1nXZJpV+cocYKjAfFxjdeS1IdRsP2iAfpHB1vVDwo+LMVTN76eU
mN9udIU10XGD3Nc2lzDVFzjpdbsd2hiPcXHkHEygrI8LlQNguD4pc1QMkuqUUWgm
cRobRVx5hnpnzwEvc0tfRS1m1tFuvckgE8m3vl80cCu5b0g2OFS9jN0FW8V2+Abi
oIZwjOiGKmHo4/e/yWj7Xq8nQFwf/dgFXoeh+Gu/fUL6sovWcrqoXSA94dVNKspH
km20oz6Qka5wPnnrcPoD/3Hza0llxrFh0YF/AgMBAAGjYTBfMA4GA1UdDwEB/wQE
AwIBhjAdBgNVHSUEFjAUBggrBgEFBQcDAQYIKwYBBQUHAwIwDwYDVR0TAQH/BAUw
AwEB/zAdBgNVHQ4EFgQU4xOop7Vm8vdHBwZSalj9YFdv0iowDQYJKoZIhvcNAQEL
BQADggEBAKM+iv86mrwQolLoNyVL/JSlnxaPAE3gRVaZ2UHmNwC6OF88S5QtmJk4
bbV45Az427EYlwZRMH2aqNAsg2eBuZd/8jLfa4q1LJDfJOacAmlmTla5OnC7kkwN
bWURU0Zq03J2QhSNE1UpdL1NzgVUhUWWP4fvA8i7tNeTdIDn1XJ3yn0/LM5XXOSA
8M1rBOF0zweeK6q9vLCc6LwnNB0uonfHL3TF4eZsmoi8WS7LVLC2EbXsamneoyi+
W7NRzSbsujitvrzLywEGO8NwBdny/K91wBM4WyOFJXhaqd9Kaa3elQVQndnv4PBz
VSW+aHHrYTNAgFLDWzbgCVTqcBmKBuI=
-----END CERTIFICATE-----`

func TestSubjectHashOldMatchesOpenSSL(t *testing.T) {
	got, err := SubjectHashOld([]byte(opensslSubjectHashOldGoldenPEM))
	if err != nil {
		t.Fatalf("计算 subject_hash_old 失败: %v", err)
	}
	if got != "8cf42ea8" {
		t.Fatalf("subject_hash_old 应为 OpenSSL 的输出 8cf42ea8，实际 %s", got)
	}

	name, err := AndroidCertFileName([]byte(opensslSubjectHashOldGoldenPEM))
	if err != nil {
		t.Fatalf("AndroidCertFileName 失败: %v", err)
	}
	if name != "8cf42ea8.0" {
		t.Fatalf("Android 证书文件名应为 8cf42ea8.0，实际 %s", name)
	}

	// 裸 DER 入参（部分客户端下载到的是 DER）必须得到同一个值
	block, _ := pem.Decode([]byte(opensslSubjectHashOldGoldenPEM))
	if block == nil {
		t.Fatal("基准证书 PEM 解析失败")
	}
	if derHash, err := SubjectHashOld(block.Bytes); err != nil || derHash != got {
		t.Fatalf("DER 入参结果应为 %s，实际 %s（err=%v）", got, derHash, err)
	}

	// 本系统生成的证书 Subject 与基准证书相同（CN=TestSecScan, O=TestSecScan），
	// 因此 hash 也必须是同一个值——这也解释了"各机器生成的证书结果一样"。
	b, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if genHash, err := SubjectHashOld(b.CertPEM); err != nil || genHash != got {
		t.Fatalf("自生成证书 subject_hash_old 应为 %s，实际 %s（err=%v）", got, genHash, err)
	}
}

func TestSubjectHashOldDependsOnlyOnSubject(t *testing.T) {
	// subject_hash_old 只对 Subject DN 求哈希：序列号/公钥不同不影响结果，
	// Subject 不同则必须变化（否则每台机器都会算出一个假的固定值）。
	a, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	ha, _ := SubjectHashOld(a.CertPEM)
	hb, _ := SubjectHashOld(b.CertPEM)
	if ha != hb {
		t.Fatalf("Subject 相同的两张证书应得到同一个 hash：%s vs %s", ha, hb)
	}
	if len(ha) != 8 {
		t.Fatalf("hash 应为 8 位十六进制，实际 %q", ha)
	}

	other := makeSelfSignedPEM(t, "AnotherCA")
	ho, err := SubjectHashOld(other)
	if err != nil {
		t.Fatal(err)
	}
	if ho == ha {
		t.Fatalf("Subject 变化后 hash 必须不同，实际仍为 %s", ho)
	}
}

// makeSelfSignedPEM 生成一张指定 CN 的自签证书（仅用于验证 hash 随 Subject 变化）。
func makeSelfSignedPEM(t *testing.T, cn string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn, Organization: []string{organization}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
