package tcpsec

// identity_recover_test.go —— 证书"对本控制器不可用"的识别与自愈（2026-11-10 新增）
//
// 覆盖三件事，每一件都对应一条真机上踩过的坑：
//  1. 分类只认"证书身份类"失败：把 connection refused 之类也当成可自愈，会让节点
//     在没有令牌时反复删证书，越修越糟；
//  2. 退役必须同时移走 node.crt **和** ca.crt，且保留 node.key（身份连续）；
//  3. 同身份冲突要能被人看到（IdentityConflicts）并由人确认接管（TakeOverIdentity）。

import (
	"context"
	"crypto/x509"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestIsCertUnusableClassification 分类边界：证书身份失败=true，网络/409/白名单=false。
func TestIsCertUnusableClassification(t *testing.T) {
	hostErr := &url.Error{Op: "Post", URL: "https://1.2.3.4:8812/tss/v2/control",
		Err: x509.HostnameError{Certificate: &x509.Certificate{}, Host: "1.2.3.4"}}
	if !isCertIdentityFailure(hostErr) {
		t.Fatal("服务端证书主机名不匹配必须被识别为证书身份失败")
	}
	// 包装后仍可用 errors.As 穿透（调用方只认 IsCertUnusable）
	if !IsCertUnusable(&CertUnusableError{Err: hostErr}) {
		t.Fatal("CertUnusableError 必须能被 IsCertUnusable 识别")
	}

	bad := []error{
		errors.New("dial tcp 1.2.3.4:8812: connect: connection refused"),
		errors.New("dial tcp: lookup ctl.example.com: no such host"),
		errors.New("控制流被拒绝（HTTP 409）: duplicate_identity"),
		errors.New("控制流被拒绝（HTTP 403）: ip_not_allowed"),
		errors.New("context deadline exceeded"),
	}
	for _, err := range bad {
		if isCertIdentityFailure(err) {
			t.Fatalf("不应判为证书身份失败: %v", err)
		}
		if IsCertUnusable(err) {
			t.Fatalf("裸错误不应被判为 CertUnusable: %v", err)
		}
	}
	if IsCertUnusable(nil) {
		t.Fatal("nil 不能判为证书不可用")
	}
}

// TestRecoverIdentityBacksUpAndKeepsKey 退役语义：crt/ca 备份并移走，key 保留，限次与冷却生效。
func TestRecoverIdentityBacksUpAndKeepsKey(t *testing.T) {
	dir := t.TempDir()
	c, err := NewClient(ClientConfig{
		ControllerAddr: "127.0.0.1:1", Role: RoleScan, UUID: "scan-recover", CertDir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(ClientKeyFile, "KEY-MATERIAL")
	write(ClientCertFile, "CERT-MATERIAL")
	write(ClientCAFile, "CA-MATERIAL")

	if !c.HasCertificate() {
		t.Fatal("三件套齐全时 HasCertificate 应为 true")
	}
	attempt, ok, reason := c.RecoverIdentity()
	if !ok || reason != "" || attempt != 1 {
		t.Fatalf("第一次退役应成功，实际 attempt=%d ok=%v reason=%q", attempt, ok, reason)
	}
	// 私钥必须保留：换掉私钥等于换一个身份，控制器台账会多出一条，与"迁移机器"语义不符
	if _, err := os.Stat(filepath.Join(dir, ClientKeyFile)); err != nil {
		t.Fatalf("node.key 必须保留: %v", err)
	}
	for _, name := range []string{ClientCertFile, ClientCAFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s 必须被移走（否则 EnsureCertificate 会继续用旧证书）: %v", name, err)
		}
		bak := filepath.Join(dir, name+identityBackupSuffix)
		body, err := os.ReadFile(bak)
		if err != nil {
			t.Fatalf("备份文件缺失 %s: %v", bak, err)
		}
		if len(body) == 0 {
			t.Fatalf("备份内容为空: %s", bak)
		}
	}
	if c.HasCertificate() {
		t.Fatal("退役后 HasCertificate 必须为 false（下一轮才会重新注册）")
	}

	// 立刻再来一次 → 冷却中，不做事（否则令牌是错的时会每轮删一次证书）
	write(ClientCertFile, "CERT-MATERIAL")
	write(ClientCAFile, "CA-MATERIAL")
	if _, ok, reason := c.RecoverIdentity(); ok || reason != "TcpSec.Client-25" {
		t.Fatalf("冷却期内应跳过（reason=TcpSec.Client-25），实际 ok=%v reason=%q", ok, reason)
	}

	// 把冷却拨回去，把次数打满（第一次已用掉 1 次，这里再补 MaxIdentityRecover-1 次）
	c.recoverMu.Lock()
	c.lastRecover = time.Now().Add(-2 * MinRecoverInterval)
	c.recoverMu.Unlock()
	for i := 0; i < MaxIdentityRecover-1; i++ {
		write(ClientCertFile, "CERT-MATERIAL")
		write(ClientCAFile, "CA-MATERIAL")
		if _, ok, _ := c.RecoverIdentity(); !ok {
			t.Fatalf("第 %d 次退役应成功（上限 %d）", i+2, MaxIdentityRecover)
		}
		c.recoverMu.Lock()
		c.lastRecover = time.Now().Add(-2 * MinRecoverInterval) // 绕过冷却，专测上限
		c.recoverMu.Unlock()
	}
	write(ClientCertFile, "CERT-MATERIAL")
	write(ClientCAFile, "CA-MATERIAL")
	if _, ok, reason := c.RecoverIdentity(); ok || reason != "TcpSec.Client-24" {
		t.Fatalf("超过上限后应返回 TcpSec.Client-24，实际 ok=%v reason=%q", ok, reason)
	}
}

// TestIdentityConflictRecordAndTakeOver 冲突登记 → 人工接管 → 旧连接断开、记录清空。
func TestIdentityConflictRecordAndTakeOver(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c1 := newTestClient(t, addr, RoleScan, "scan-takeover", secret)
	if err := c1.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn1, err := c1.Connect(context.Background())
	if err != nil {
		t.Fatalf("第一台连接失败: %v", err)
	}
	defer conn1.Close()
	waitActive(t, srv)

	// 第二台：同一份证书目录 + 不同来源 IP（模拟整目录拷贝到另一台机器）
	c2, err := NewClient(ClientConfig{
		ControllerAddr: addr, Role: RoleScan, UUID: "scan-takeover",
		CertDir:   c1.cfg.CertDir,
		LocalAddr: "127.0.0.2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c2.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("第二台（同一份证书）应无需再注册: %v", err)
	}
	if _, cerr := c2.Connect(context.Background()); cerr == nil {
		t.Fatal("同 UUID 不同来源 IP 必须被拒绝")
	} else if key, _, ok := ErrKey(cerr); !ok || key != "TcpSec.Client-18" {
		t.Fatalf("应返回 TcpSec.Client-18，实际: %v", cerr)
	}

	// 控制器必须把这次拒绝记录下来，供 GUI 展示「允许切换」
	conf := srv.IdentityConflicts()
	if len(conf) != 1 {
		t.Fatalf("应记录 1 条待确认冲突，实际 %d 条: %+v", len(conf), conf)
	}
	if conf[0].UUID != "scan-takeover" || conf[0].Role != RoleScan {
		t.Fatalf("冲突记录的身份字段不对: %+v", conf[0])
	}
	if conf[0].OldAddr == "" || conf[0].NewAddr == "" || conf[0].OldAddr == conf[0].NewAddr {
		t.Fatalf("冲突记录应同时给出旧/新来源地址且不同: %+v", conf[0])
	}
	if conf[0].Count < 1 {
		t.Fatalf("冲突计数应 >=1: %+v", conf[0])
	}

	// 人工确认接管：踢掉旧连接，清空记录
	if !srv.TakeOverIdentity("scan-takeover") {
		t.Fatal("接管应踢掉一条在线旧连接")
	}
	if got := srv.IdentityConflicts(); len(got) != 0 {
		t.Fatalf("接管后冲突记录必须清空，实际: %+v", got)
	}

	// 旧连接被踢后，新的一轮连接应成功（此时不再有冲突）
	conn1b, err := c1.Connect(context.Background())
	if err != nil {
		t.Fatalf("接管后重新连接应成功: %v", err)
	}
	_ = conn1b.Close()
}
