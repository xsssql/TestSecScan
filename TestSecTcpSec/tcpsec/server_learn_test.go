package tcpsec

// server_learn_test.go —— 服务端证书自动学习节点连接地址（2026-11-04 新增）
//
// 背景：公网/NAT IP 不在控制器网卡上，默认 SAN 收集不到；要求用户手工配置
// ctl.TcpSec.ServerNames 不可靠。现在首次注册（令牌证明 + 跳过服务端证书校验）时，
// 服务端从注册请求的 Host 自动学习实际连接地址并重签服务端证书。

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeLearnedServerName(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"203.0.113.10:8812", "203.0.113.10", true},
		{"203.0.113.10", "203.0.113.10", true},
		{"[2001:db8::1]:8812", "2001:db8::1", true},
		{"Example.COM.", "example.com", true},
		{"scan.example.com:8812", "scan.example.com", true},
		{"localhost", "", false},
		{"localhost:8812", "", false},
		{"127.0.0.1", "", false},
		{"[::1]:8812", "", false},
		{"0.0.0.0", "", false},
		{"[::]", "", false},
		{"*.example.com", "", false},
		{"https://example.com", "", false},
		{"bad_host", "", false},
		{"-bad.example.com", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := normalizeLearnedServerName(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("normalizeLearnedServerName(%q) = (%q,%v), want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestHandleEnrollLearnsServerName(t *testing.T) {
	srv, err := NewServer(Config{ListenAddr: "127.0.0.1:0", PKIDir: filepath.Join(t.TempDir(), "pki")}, nopDispatcher{})
	if err != nil {
		t.Fatal(err)
	}
	var learned []string
	srv.onServerNameLearned = func(host string) { learned = append(learned, host) }

	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "test")
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	pop := ed25519.Sign(priv, append([]byte(PoPMessagePrefix), nonce...))
	body, err := json.Marshal(enrollRequest{
		Token:  secret,
		Role:   RoleScan,
		UUID:   "scan-12345678",
		PubKey: base64.StdEncoding.EncodeToString(der),
		Pop:    base64.StdEncoding.EncodeToString(pop),
		Nonce:  base64.StdEncoding.EncodeToString(nonce),
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, PathEnroll, bytes.NewReader(body))
	req.Host = "203.0.113.10:8812" // 模拟节点通过公网/NAT IP 连接
	rec := httptest.NewRecorder()
	srv.handleEnroll(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enroll 失败: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if len(learned) != 1 || learned[0] != "203.0.113.10" {
		t.Fatalf("自动学习回调 = %v, want [203.0.113.10]", learned)
	}

	cert := srv.pki.ServerCertificate()
	if len(cert.Certificate) == 0 {
		t.Fatal("服务端证书为空")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ip := range leaf.IPAddresses {
		if ip.String() == "203.0.113.10" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("重签后的服务端证书 SAN 不含 203.0.113.10: %v", leaf.IPAddresses)
	}

	// TLS 握手路径（GetCertificate）必须立即拿到重签后的证书，而不是启动时的快照
	live, err := srv.tlsConfig().GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatal(err)
	}
	liveLeaf, err := x509.ParseCertificate(live.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	liveFound := false
	for _, ip := range liveLeaf.IPAddresses {
		if ip.String() == "203.0.113.10" {
			liveFound = true
			break
		}
	}
	if !liveFound {
		t.Fatal("GetCertificate 返回的还是旧证书（未热更新）")
	}

	// 已存在的地址不应重复回调/重复重签
	if added, err := srv.AddServerName("203.0.113.10"); err != nil || added {
		t.Fatalf("重复 AddServerName = (%v,%v), want (false,nil)", added, err)
	}
	if len(learned) != 1 {
		t.Fatalf("重复地址不应再次回调，实际 %v", learned)
	}
}
