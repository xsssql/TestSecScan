package mitmca

// gmca_test.go —— 国密（SM2/TLCP）根证书的单元回归（2026-11-03）

import (
	"crypto/ecdsa"
	"testing"

	"github.com/tjfoc/gmsm/sm2"
	gmx509 "github.com/tjfoc/gmsm/x509"
)

// TestGenerateGMParseAndLeaf 覆盖控制器/节点最常用的路径：
// 生成 → 解析 → 按域名/IP 签双证书 → 落盘 → 重新加载 → 指纹一致。
func TestGenerateGMParseAndLeaf(t *testing.T) {
	b, err := GenerateGM()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.CertPEM) == 0 || len(b.KeyPEM) == 0 {
		t.Fatal("生成结果为空")
	}
	if b.Fingerprint() == "" {
		t.Fatal("指纹为空")
	}

	ca, err := ParseGM(b)
	if err != nil {
		t.Fatal(err)
	}
	if !ca.RootCertificate().IsCA {
		t.Fatal("根证书必须是 CA")
	}
	pub, ok := ca.RootCertificate().PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != sm2.P256Sm2() {
		t.Fatal("根证书必须是 SM2 公钥")
	}

	for _, host := range []string{"example.com", "127.0.0.1"} {
		leaf, err := ca.Leaf(host)
		if err != nil {
			t.Fatalf("签发 %s 失败: %v", host, err)
		}
		if len(leaf.SignDER) == 0 || len(leaf.EncDER) == 0 || leaf.SignKey == nil || leaf.EncKey == nil {
			t.Fatalf("%s 的双证书不完整", host)
		}
		sign, err := gmx509.ParseCertificate(leaf.SignDER)
		if err != nil {
			t.Fatalf("解析签名证书失败: %v", err)
		}
		enc, err := gmx509.ParseCertificate(leaf.EncDER)
		if err != nil {
			t.Fatalf("解析加密证书失败: %v", err)
		}
		if sign.SerialNumber.Cmp(enc.SerialNumber) == 0 {
			t.Fatal("签名证书与加密证书不应是同一张")
		}
		if err := sign.CheckSignatureFrom(ca.RootCertificate()); err != nil {
			t.Fatalf("%s 签名证书链校验失败: %v", host, err)
		}
		if err := enc.CheckSignatureFrom(ca.RootCertificate()); err != nil {
			t.Fatalf("%s 加密证书链校验失败: %v", host, err)
		}
	}

	// 缓存：同一主机重复签发必须返回同一套
	l1, _ := ca.Leaf("cache.example")
	l2, _ := ca.Leaf("cache.example")
	if string(l1.SignDER) != string(l2.SignDER) {
		t.Fatal("同一主机的叶子证书未命中缓存")
	}

	dir := t.TempDir()
	if err := SaveGMDir(dir, b); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadGMCA(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Fingerprint() != ca.Fingerprint() {
		t.Fatalf("落盘后指纹不一致: %s != %s", loaded.Fingerprint(), ca.Fingerprint())
	}
	name, err := GMAndroidCertFileName(b.CertPEM)
	if err != nil {
		t.Fatal(err)
	}
	if len(name) < 3 || name[len(name)-2:] != ".0" {
		t.Fatalf("Android 证书文件名非法: %s", name)
	}
}

// TestParseGMRejectsBadBundle 坏证书/不匹配私钥必须拒绝（否则节点会落盘一套
// "能装但签不出叶子证书"的证书，现场表现为装成功后全部握手失败）。
func TestParseGMRejectsBadBundle(t *testing.T) {
	a, err := GenerateGM()
	if err != nil {
		t.Fatal(err)
	}
	other, err := GenerateGM()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ParseGM(nil); err == nil {
		t.Fatal("nil bundle 应被拒绝")
	}
	if _, err := ParseGM(&GMBundle{CertPEM: a.CertPEM, KeyPEM: other.KeyPEM}); err == nil {
		t.Fatal("证书与私钥不匹配应被拒绝")
	}
	if _, err := LoadGMDir(t.TempDir()); err != ErrNoGMBundle {
		t.Fatalf("空目录应返回 ErrNoGMBundle，实际 %v", err)
	}
}

// TestEnsureGMHolder 进程级持有者：生成一次后 Ensure 不再生成，Reset 后可重建。
func TestEnsureGMHolder(t *testing.T) {
	ResetGM()
	t.Cleanup(ResetGM)

	dir := t.TempDir()
	ca1, generated, err := EnsureGM(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if !generated || ca1 == nil {
		t.Fatal("首次 Ensure 应生成证书")
	}
	ca2, generated, err := EnsureGM(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if generated || ca2 != ca1 {
		t.Fatal("已有证书时 Ensure 不应重新生成")
	}
	if CurrentGMBundle() == nil {
		t.Fatal("CurrentGMBundle 应可导出")
	}
}
