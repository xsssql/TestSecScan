package tcpsec

// client_test.go —— v2 客户端测试（2026-09-19 新增）
//
// 重点覆盖"信任引导"这条最容易出漏洞的路径：
//   · 真控制器（持有令牌）→ 注册成功，且之后所有连接都用 CA 完整校验；
//   · **假控制器**（不知道令牌，拿不出正确证明）→ 客户端必须拒绝，且**不得**写入它给的 CA；
//   · 签发回来的证书公钥/身份与本机不符 → 拒绝（防证书替换）；
//   · 幂等性：已有可用证书时 EnsureCertificate 不应重复注册（不消耗令牌次数）；
//   · 到期阈值：临近过期才续签，续签不需要令牌。

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startFullServer 起一个完整 v2 服务端（含随机端口的真实 TLS）。
func startFullServer(t *testing.T) (*Server, *testDispatcher, string) {
	t.Helper()
	disp := newTestDispatcher()
	srv, err := NewServer(Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     filepath.Join(t.TempDir(), "pki"),
	}, disp)
	if err != nil {
		t.Fatalf("构造服务端失败: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return srv, disp, ln.Addr().String()
}

func newTestClient(t *testing.T, addr, role, uuid, token string) *Client {
	t.Helper()
	c, err := NewClient(ClientConfig{
		ControllerAddr: addr,
		Role:           role,
		UUID:           uuid,
		EnrollToken:    token,
		CertDir:        t.TempDir(),
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}
	return c
}

func TestClientEnrollAndConnect(t *testing.T) {
	srv, disp, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "扩容")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-c1", secret)

	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if !c.HasCertificate() {
		t.Fatal("注册后应有证书")
	}
	// 私钥必须落在本机，且证书公钥与私钥匹配
	if _, err := os.Stat(filepath.Join(c.cfg.CertDir, ClientKeyFile)); err != nil {
		t.Fatalf("私钥未落盘: %v", err)
	}
	if time.Until(c.CertificateNotAfter()) < 20*24*time.Hour {
		t.Fatalf("证书有效期异常: %v", c.CertificateNotAfter())
	}

	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("建立控制流失败: %v", err)
	}
	defer conn.Close()

	// 节点发一帧：控制器应按**证书身份**（scan-c1）戳记，而不是帧里自报的值
	if err := conn.(*clientStream).WritePlainFrame(buildFrame("scan-VICTIM", "scan", "regClient", "", "", "1", []byte(`{}`))); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	frame := disp.waitFrame(t)
	if got := string(strings.Split(string(frame), segmentSep)[0]); got != "scan-c1" {
		t.Fatalf("控制器收到的 UUID 应为证书身份 scan-c1，实际 %q", got)
	}

	// 控制器主动下发 → 节点能收到
	if err := writeFrame(disp.lastConn(t), buildFrame("ctl", "scan", "QueueTask", "scan-c1", "", "1", []byte(`{"t":1}`))); err != nil {
		t.Fatalf("控制器下发失败: %v", err)
	}
	got := readFrameFrom(t, conn)
	if !strings.Contains(string(got), "QueueTask") {
		t.Fatalf("节点未收到控制器主动下发的帧: %q", got)
	}
}

// TestClientRejectsRogueController 核心安全用例：假控制器拿不出令牌证明，客户端必须拒绝。
func TestClientRejectsRogueController(t *testing.T) {
	// 假控制器：返回一份"看起来正常"的证书与 CA，但证明是瞎编的
	rogueCA, err := LoadOrCreatePKI(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("构造假 CA 失败: %v", err)
	}
	rogue := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req enrollRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		csr, _ := base64.StdEncoding.DecodeString(req.CSR)
		certPEM, notAfter, ierr := rogueCA.IssueFromCSR(csr, req.Role, req.UUID, time.Hour)
		if ierr != nil {
			http.Error(w, "issue failed", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(enrollResponse{
			Cert: string(certPEM), CA: string(rogueCA.CACertPEM()),
			Proof:    base64.StdEncoding.EncodeToString(make([]byte, 32)), // 假的证明
			NotAfter: notAfter.Format(time.RFC3339), Role: req.Role, UUID: req.UUID,
		})
	}))
	defer rogue.Close()

	c, err := NewClient(ClientConfig{
		ControllerAddr: strings.TrimPrefix(rogue.URL, "https://"),
		Role:           RoleScan,
		UUID:           "scan-rogue1",
		EnrollToken:    TokenSecretPrefix + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		CertDir:        t.TempDir(),
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}
	err = c.EnsureCertificate(context.Background())
	if err == nil {
		t.Fatal("假控制器（无正确令牌证明）必须被拒绝")
	}
	if !strings.Contains(err.Error(), "证明") {
		t.Fatalf("错误信息应指出证明校验失败，实际: %v", err)
	}
	// 关键：**不得**写入它给的 CA/证书，否则之后所有连接都会信任攻击者
	if c.HasCertificate() {
		t.Fatal("被拒绝的控制器不得让客户端落盘证书")
	}
}

func TestClientEnrollWithoutTokenRejectedWhenWindowClosed(t *testing.T) {
	_, _, addr := startFullServer(t)
	c := newTestClient(t, addr, RoleScan, "scan-notoken", "")
	err := c.EnsureCertificate(context.Background())
	if err == nil {
		t.Fatal("没有令牌、控制器也没开免口令窗口时必须报错")
	}
	// 2026-11-10 起："没有令牌"不再在本端直接拒绝（会给一条"必须配令牌"的长指引），
	// 而是**真去问一次控制器**：控制器开了「免注册口令注册」就放行，没开就回 403。
	// 因此这里的错误必须是"被拒 + 教用户去打开那个开关"，而不是让用户以为只能填令牌。
	key, _, ok := ErrKey(err)
	if !ok {
		t.Fatalf("应返回语言键错误，实际: %v", err)
	}
	if key != "TcpSec.Client-22" {
		t.Fatalf("语言键应为 TcpSec.Client-22（被拒 + 开启免口令/填令牌的指引），实际 %q", key)
	}
	if c.HasCertificate() {
		t.Fatal("被拒绝的注册不得落盘任何证书")
	}
}

func TestClientEnrollPasswordlessWhenWindowOpen(t *testing.T) {
	srv, _, addr := startFullServer(t)
	// 控制器打开「免注册口令注册」窗口（默认 10 分钟）
	if _, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, Reason: "测试"}); err != nil {
		t.Fatalf("打开免口令窗口失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-pwdless", "")
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("免口令窗口开着时应能凭地址直接注册: %v", err)
	}
	if !c.HasCertificate() {
		t.Fatal("免口令注册成功后必须落盘证书")
	}
	// 窗口关掉后同样的客户端（无令牌）不能再注册：一次性放行，不能变成长期后门
	if err := srv.CloseEnrollWindow("测试关闭"); err != nil {
		t.Fatalf("关闭窗口失败: %v", err)
	}
	c2 := newTestClient(t, addr, RoleScan, "scan-pwdless2", "")
	if err := c2.EnsureCertificate(context.Background()); err == nil {
		t.Fatal("窗口关闭后无令牌注册必须被拒绝")
	}
}

func TestClientEnsureCertificateIsIdempotent(t *testing.T) {
	srv, _, addr := startFullServer(t)
	// 令牌限用 1 次：若第二次调用又去注册，就会因次数用尽而失败
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 1, "一次性")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-idem", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("首次注册失败: %v", err)
	}
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("已有可用证书时不应重新注册（令牌不应被再次消耗）: %v", err)
	}
}

func TestClientRenewsWithoutToken(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleAI, time.Hour, 1, "一次性")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleAI, "ai-ren1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("首次注册失败: %v", err)
	}
	beforeLeaf, err := c.loadLeaf()
	if err != nil {
		t.Fatalf("读取证书失败: %v", err)
	}

	// 把续签阈值设得比剩余有效期还大 → 下次 EnsureCertificate 必须走续签
	c.cfg.RenewBefore = 400 * 24 * time.Hour
	// 清空令牌：续签路径**不需要**令牌，若它误用令牌就会失败
	c.cfg.EnrollToken = ""
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("续签不应需要令牌: %v", err)
	}
	afterLeaf, err := c.loadLeaf()
	if err != nil {
		t.Fatalf("读取证书失败: %v", err)
	}
	// x509 时间只有秒级精度，同一秒内续签的 notAfter 可能相同，因此用序列号判定"确实换了新证书"
	if afterLeaf.SerialNumber.Cmp(beforeLeaf.SerialNumber) == 0 {
		t.Fatal("续签未发生（证书序列号未变）")
	}
}

func TestClientRejectsMismatchedIssuedCert(t *testing.T) {
	// 用另一个密钥对的公钥签一张证书塞回来 → 必须拒绝
	_, otherKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	myPub, myKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	_ = myPub
	p, err := LoadOrCreatePKI(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("构造 CA 失败: %v", err)
	}
	csrDER, err := createCSR(otherKey)
	if err != nil {
		t.Fatalf("生成 CSR 失败: %v", err)
	}
	certPEM, _, err := p.IssueFromCSR(csrDER, RoleScan, "scan-x", time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	if err := verifyIssuedCert(certPEM, myKey, RoleScan, "scan-x"); err == nil {
		t.Fatal("公钥不匹配的证书必须被拒绝")
	}
	// 身份不一致也要拒绝
	csrDER2, err := createCSR(myKey)
	if err != nil {
		t.Fatalf("生成 CSR 失败: %v", err)
	}
	certPEM2, _, err := p.IssueFromCSR(csrDER2, RoleScan, "scan-other", time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	if err := verifyIssuedCert(certPEM2, myKey, RoleScan, "scan-mine"); err == nil {
		t.Fatal("身份 URI 不一致的证书必须被拒绝")
	}
}

func TestVerifyProofRejectsWrongSecret(t *testing.T) {
	s, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatalf("创建令牌存储失败: %v", err)
	}
	secret, tok, err := s.Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	nonce := []byte("0123456789abcdef0123456789abcdef")
	proof := tok.Proof(nonce)
	if !VerifyProof(secret, nonce, proof) {
		t.Fatal("正确令牌的证明必须通过")
	}
	if VerifyProof(secret+"x", nonce, proof) {
		t.Fatal("错误令牌不得通过证明校验")
	}
	if VerifyProof(secret, []byte("another-nonce-0123456789abcdef"), proof) {
		t.Fatal("nonce 不匹配不得通过证明校验")
	}
	if VerifyProof(secret, nonce, nil) {
		t.Fatal("空证明不得通过")
	}
}

// TestClientConnIsNetConn 客户端流必须真的能当 net.Conn 用（业务层依赖这一点）。
func TestClientConnIsNetConn(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-nc1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()
	var _ net.Conn = conn // 编译期断言：必须满足 net.Conn
	if conn.RemoteAddr() == nil || conn.LocalAddr() == nil {
		t.Fatal("地址接口不应为 nil")
	}
	if err := conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("SetWriteDeadline 不应报错: %v", err)
	}
	// 超时语义：到点后写应失败（而不是永久挂起）
	if err := conn.SetWriteDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatalf("设置过去的时间不应报错: %v", err)
	}
	if _, err := conn.Write([]byte("x")); err == nil {
		t.Fatal("已过期的写超时必须让写失败")
	}
}

var _ = tls.Config{}
var _ = io.Discard

// TestEnrollWithRawPublicKey 覆盖 GUI/Node 的注册路径（Node 无法生成 PKCS#10 CSR）：
// 裸公钥 + 持有证明。缺少/伪造持有证明必须被拒（否则可以把别人的公钥塞进来换证书）。
func TestEnrollWithRawPublicKey(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleGUI, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("编码公钥失败: %v", err)
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("生成 nonce 失败: %v", err)
	}
	pop := ed25519.Sign(priv, append([]byte(PoPMessagePrefix), nonce...))

	post := func(req enrollRequest) *http.Response {
		body, _ := json.Marshal(req)
		tlsCfg := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}}
		cli := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true}}
		resp, err := cli.Post("https://"+addr+PathEnroll, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("请求失败: %v", err)
		}
		return resp
	}
	base := enrollRequest{
		Token: secret, Role: RoleGUI, UUID: "GUI-raw1",
		PubKey: base64.StdEncoding.EncodeToString(spki),
		Nonce:  base64.StdEncoding.EncodeToString(nonce),
	}

	// ① 无持有证明 → 拒
	r1 := post(enrollRequest{Token: base.Token, Role: base.Role, UUID: base.UUID, PubKey: base.PubKey, Nonce: base.Nonce})
	r1.Body.Close()
	if r1.StatusCode != http.StatusBadRequest {
		t.Fatalf("缺少持有证明必须 400，实际 %d", r1.StatusCode)
	}
	// ② 伪造持有证明（换一把私钥签） → 拒
	_, otherPriv, _ := ed25519.GenerateKey(nil)
	badPop := ed25519.Sign(otherPriv, append([]byte(PoPMessagePrefix), nonce...))
	r2 := post(enrollRequest{Token: base.Token, Role: base.Role, UUID: base.UUID, PubKey: base.PubKey,
		Nonce: base.Nonce, Pop: base64.StdEncoding.EncodeToString(badPop)})
	r2.Body.Close()
	if r2.StatusCode != http.StatusBadRequest {
		t.Fatalf("伪造持有证明必须 400，实际 %d", r2.StatusCode)
	}
	// ③ 正确持有证明 → 200，且证书公钥就是提交的那把
	r3 := post(enrollRequest{Token: base.Token, Role: base.Role, UUID: base.UUID, PubKey: base.PubKey,
		Nonce: base.Nonce, Pop: base64.StdEncoding.EncodeToString(pop)})
	defer r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("正确持有证明应 200，实际 %d", r3.StatusCode)
	}
	var out enrollResponse
	if err := json.NewDecoder(r3.Body).Decode(&out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	blk, _ := pem.Decode([]byte(out.Cert))
	if blk == nil {
		t.Fatal("证书不是 PEM")
	}
	leaf, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatalf("解析证书失败: %v", err)
	}
	gotPub, ok := leaf.PublicKey.(ed25519.PublicKey)
	if !ok || !gotPub.Equal(pub) {
		t.Fatal("签发证书的公钥与提交的公钥不一致")
	}
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != BuildURI(RoleGUI, "GUI-raw1") {
		t.Fatalf("身份 URI 不正确: %v", leaf.URIs)
	}
}

// TestRevokeNodeKicksLiveConnection 吊销必须**立即生效**：只在校验连接时查吊销是不够的，
// 被吊销的节点只要不断线就能一直用下去。
func TestRevokeNodeKicksLiveConnection(t *testing.T) {
	srv, disp, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-kick1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()

	// 等控制器登记该连接
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.ActiveNodes()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(srv.ActiveNodes()) == 0 {
		t.Fatal("控制器未登记在线节点")
	}

	if err := srv.RevokeNode("scan-kick1"); err != nil {
		t.Fatalf("吊销失败: %v", err)
	}
	// 连接必须被断开：读会返回错误/EOF
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, FrameHeaderSize)
	if _, rerr := io.ReadFull(conn, buf); rerr == nil {
		t.Fatal("被吊销节点的连接应被断开，却仍可读")
	}
	// 且不得重连成功
	if _, err := c.Connect(context.Background()); err == nil {
		t.Fatal("被吊销节点不得重新建立控制流")
	}
	_ = disp
}

// TestReloadRevokedKicksLiveConnection 运维在**另一个进程**里吊销节点时，
// 运行中的控制器必须能把变更拉进来并踢掉在线连接（否则"已吊销"只是一行记录）。
func TestReloadRevokedKicksLiveConnection(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-watch1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()
	waitActive(t, srv)

	// 模拟"另一个进程"：直接用同一份文件写吊销（绕开内存实例，走文件路径）
	other, err := LoadOrCreatePKI(filepath.Join(srv.cfg.PKIDir), nil)
	if err != nil {
		t.Fatalf("重新加载 PKI 失败: %v", err)
	}
	if err := other.Revoke("scan-watch1"); err != nil {
		t.Fatalf("写吊销名单失败: %v", err)
	}

	// 控制器重载并踢人
	added, err := srv.PKI().ReloadRevoked()
	if err != nil {
		t.Fatalf("重载吊销名单失败: %v", err)
	}
	if len(added) != 1 || added[0] != "scan-watch1" {
		t.Fatalf("应新增 1 条吊销记录，实际 %v", added)
	}
	if !srv.DisconnectNode("scan-watch1") {
		t.Fatal("应断开被吊销节点的在线连接")
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, rerr := io.ReadFull(conn, make([]byte, FrameHeaderSize)); rerr == nil {
		t.Fatal("被吊销节点的连接应被断开")
	}
}

func waitActive(t *testing.T, srv *Server) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.ActiveNodes()) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("控制器未登记在线节点")
}

// TestTokenStoreReloadsExternalChanges 运维在**另一个进程**里创建/吊销令牌后，
// 运行中的控制器必须能感知（否则命令行创建的令牌对运行中的控制器无效——
// 实测踩到：节点拿新令牌注册被回 403 invalid token）。
func TestTokenStoreReloadsExternalChanges(t *testing.T) {
	dir := t.TempDir()
	live, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	// 模拟"另一个进程"：另开一个 store 写文件
	other, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	secret, _, err := other.Create(RoleScan, time.Hour, 0, "外部创建")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	// 运行中的实例必须能用这枚令牌（靠重载）
	if _, err := live.Validate(secret, RoleScan); err != nil {
		t.Fatalf("运行中的实例应感知外部创建的令牌: %v", err)
	}
	if len(live.List()) != 1 {
		t.Fatalf("列表应包含外部创建的令牌，实际 %d 条", len(live.List()))
	}
	// 外部吊销也要能感知
	toks := other.List()
	if err := other.Revoke(toks[0].ID); err != nil {
		t.Fatalf("吊销失败: %v", err)
	}
	if _, err := live.Validate(secret, RoleScan); err == nil {
		t.Fatal("运行中的实例应感知外部吊销")
	}
}

// TestBulkStreamKeepsControlResponsive 大负载走独立流：一个 >1MB 的载荷不应占用控制流，
// 且控制流在此期间仍能正常往返（这正是"大帧堵住心跳"问题的修法）。
func TestBulkStreamKeepsControlResponsive(t *testing.T) {
	srv, disp, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-bulk1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer conn.Close()

	// 构造一个大载荷（> BulkThreshold）
	big := buildFrame("scan-bulk1", "scan", "SaveScanVuln", "", "", "2",
		[]byte(`{"rows":"`+strings.Repeat("A", BulkThreshold+1000)+`"}`))
	if len(big) <= BulkThreshold {
		t.Fatalf("测试载荷应超过阈值: %d", len(big))
	}
	if err := conn.(*clientStream).WritePlainFrame(big); err != nil {
		t.Fatalf("大负载发送失败: %v", err)
	}
	// 控制器应通过大负载流收到它（身份同样被证书覆盖）
	got := disp.waitFrame(t)
	if len(got) != len(big) {
		t.Fatalf("大负载长度不一致: got=%d want=%d", len(got), len(big))
	}
	parts := bytes.Split(got, []byte(segmentSep))
	if string(parts[0]) != "scan-bulk1" || string(parts[2]) != "SaveScanVuln" {
		t.Fatalf("大负载流的身份戳记/指令不正确: %q %q", parts[0], parts[2])
	}

	// 控制流仍可用（没有被大负载堵住）
	small := buildFrame("scan-bulk1", "scan", "HeartBeat", "", "", "2", nil)
	if err := conn.(*clientStream).WritePlainFrame(small); err != nil {
		t.Fatalf("控制流小帧发送失败: %v", err)
	}
	smallGot := disp.waitFrame(t)
	if channelOf(smallGot) != "scan" {
		t.Fatalf("控制流小帧未送达: %q", channelOf(smallGot))
	}
}

// TestParkedDownlinkCarriesServerBulk 停泊下行流：控制器主动推大负载时走它，
// 控制流在此期间仍可正常往返（HTTP/2 只允许客户端开流，所以必须由节点预开）。
func TestParkedDownlinkCarriesServerBulk(t *testing.T) {
	srv, disp, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-dl1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	ctrl, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	defer ctrl.Close()
	waitActive(t, srv)

	// 节点预开停泊下行流
	dl, err := c.OpenDownlink(context.Background())
	if err != nil {
		t.Fatalf("开下行流失败: %v", err)
	}
	defer dl.Close()

	// 注意：DownlinkFor 要的是**服务端侧**的控制连接（生产代码里 SendTcpDataUUID 收到的那个），
	// 不是客户端侧对象——两者不相等，传错了会永远查不到。
	srvCtrl := disp.lastConn(t)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if srv.DownlinkFor(srvCtrl) != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if srv.DownlinkFor(srvCtrl) == nil {
		t.Fatal("控制器未登记停泊下行流")
	}
	if !srv.HasDownlink("scan-dl1") {
		t.Fatal("HasDownlink 应为 true")
	}

	// 控制器推一个大帧：应走下行流
	big := buildFrame("controller", "scan", "AddPluginPackage", "scan-dl1", "", "1",
		[]byte(`{"pkg":"`+strings.Repeat("Z", 2*1024*1024)+`"}`))
	if len(big) <= BulkThreshold {
		t.Fatalf("测试载荷应超过阈值: %d", len(big))
	}
	if err := srv.DownlinkFor(srvCtrl).(interface{ WritePlainFrame([]byte) error }).WritePlainFrame(big); err != nil {
		t.Fatalf("下行流写入失败: %v", err)
	}
	got, err := ReadFrame(dl)
	if err != nil {
		t.Fatalf("节点读下行流失败: %v", err)
	}
	if len(got) != len(big) {
		t.Fatalf("大负载长度不一致: got=%d want=%d", len(got), len(big))
	}
	if !bytes.Contains(got, []byte("AddPluginPackage")) {
		t.Fatal("下行帧内容不正确")
	}

	// 控制流仍可用（没有被下行大负载堵住）
	if err := ctrl.(*clientStream).WritePlainFrame(buildFrame("scan-dl1", "scan", "HeartBeat", "", "", "2", nil)); err != nil {
		t.Fatalf("控制流发送失败: %v", err)
	}
	if channelOf(disp.waitFrame(t)) != "scan" {
		t.Fatal("控制流未送达")
	}
}

// TestIPAllowlist 来源 IP 白名单：v1 有这道闸而 v2 最初没有（等于迁到 v2 是网络层退步），
// 这里钉住它的语义与 v1 一致：空列表放行所有、支持精确 IP 与 CIDR、不匹配即拒绝。
func TestIPAllowlist(t *testing.T) {
	// 空 = 放行所有
	if !isIPAllowed("10.1.2.3:5000", nil) || !isIPAllowed("10.1.2.3:5000", []string{}) {
		t.Fatal("空白名单应放行所有")
	}
	// 精确 IP
	if !isIPAllowed("10.1.2.3:5000", []string{"10.1.2.3"}) {
		t.Fatal("精确 IP 应放行")
	}
	if isIPAllowed("10.1.2.4:5000", []string{"10.1.2.3"}) {
		t.Fatal("不在白名单的 IP 必须拒绝")
	}
	// CIDR
	if !isIPAllowed("10.1.2.3:5000", []string{"10.1.0.0/16"}) {
		t.Fatal("CIDR 命中应放行")
	}
	if isIPAllowed("10.2.0.1:5000", []string{"10.1.0.0/16"}) {
		t.Fatal("CIDR 未命中必须拒绝")
	}
	// 多个条目 + 空白/非法条目不应误放行
	if !isIPAllowed("192.168.1.9:1", []string{" ", "bad-ip", "192.168.1.9"}) {
		t.Fatal("应跳过非法条目并命中精确 IP")
	}
	if isIPAllowed("192.168.1.9:1", []string{" ", "bad-ip"}) {
		t.Fatal("全部非法条目时必须拒绝")
	}
	// 无端口形式（裸 IP）
	if !isIPAllowed("127.0.0.1", []string{"127.0.0.1"}) {
		t.Fatal("裸 IP 形式应可匹配")
	}
}

// TestEnrollWindow 开放注册窗口：开→可用→关→失效；重复开是幂等的；重启清理残留窗口令牌。
func TestEnrollWindow(t *testing.T) {
	srv, _, addr := startFullServer(t)

	st := srv.EnrollWindowStatus()
	if st.Open {
		t.Fatal("初始应关闭")
	}

	// 打开窗口
	st, err := srv.OpenEnrollWindow(0, "test")
	if err != nil {
		t.Fatalf("开窗失败: %v", err)
	}
	if !st.Open || st.Secret == "" || !strings.HasPrefix(st.Secret, TokenSecretPrefix) {
		t.Fatalf("开窗后应有明文口令: %+v", st)
	}
	secret := st.Secret
	if time.Until(st.ExpiresAt) > DefaultEnrollWindowTTL+time.Minute {
		t.Fatalf("默认时长应为 2 小时，实际 %v", time.Until(st.ExpiresAt))
	}

	// 窗口期内：该口令可注册（真跑一次注册）
	c := newTestClient(t, addr, RoleScan, "scan-win1", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("窗口期内应可注册: %v", err)
	}

	// 幂等：重复开不产生新口令
	st2, err := srv.OpenEnrollWindow(0, "test-again")
	if err != nil || st2.Secret != secret {
		t.Fatalf("重复开窗应幂等（同一口令），实际 %q err=%v", st2.Secret, err)
	}

	// 关窗后：该口令失效
	if err := srv.CloseEnrollWindow("test-close"); err != nil {
		t.Fatalf("关窗失败: %v", err)
	}
	if srv.EnrollWindowStatus().Open {
		t.Fatal("关窗后状态应为关闭")
	}
	c2 := newTestClient(t, addr, RoleScan, "scan-win2", secret)
	if err := c2.EnsureCertificate(context.Background()); err == nil {
		t.Fatal("关窗后同一口令必须失效")
	}
	if srv.WindowTokenUsable(secret) {
		t.Fatal("关窗后口令不应再被视为可用")
	}
}

// TestEnrollWindowTTLClamped 窗口时长上限：不允许被设成"永久敞开"。
func TestEnrollWindowTTLClamped(t *testing.T) {
	srv, _, _ := startFullServer(t)
	st, err := srv.OpenEnrollWindow(1000*time.Hour, "too-long")
	if err != nil {
		t.Fatalf("开窗失败: %v", err)
	}
	if time.Until(st.ExpiresAt) > MaxEnrollWindowTTL+time.Minute {
		t.Fatalf("应被夹到上限 %v，实际 %v", MaxEnrollWindowTTL, time.Until(st.ExpiresAt))
	}
}

// TestRevokeAllOfKindClearsWindowTokens 控制器重启时清理残留窗口令牌（重启即关窗）。
func TestRevokeAllOfKindClearsWindowTokens(t *testing.T) {
	s, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	winSecret, _, err := s.CreateWithKind("", time.Hour, 0, "window", TokenKindWindow)
	if err != nil {
		t.Fatalf("创建窗口令牌失败: %v", err)
	}
	manualSecret, _, err := s.Create("scan", time.Hour, 0, "manual")
	if err != nil {
		t.Fatalf("创建手工令牌失败: %v", err)
	}
	if n := s.RevokeAllOfKind(TokenKindWindow); n != 1 {
		t.Fatalf("应吊销 1 条窗口令牌，实际 %d", n)
	}
	if _, err := s.Validate(winSecret, RoleScan); err == nil {
		t.Fatal("窗口令牌应已失效")
	}
	if _, err := s.Validate(manualSecret, RoleScan); err != nil {
		t.Fatalf("手工令牌不应受影响: %v", err)
	}
}

// TestAutoRenewRenewsWithoutReconnect 主动续签：不依赖重连，剩余有效期低于阈值时自行续签。
//
// 这是为了消除一个偶发故障：节点连续在线 30 天不断线 → 证书静默过期 → 下次重连需要令牌。
func TestAutoRenewRenewsWithoutReconnect(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-autorenew", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	before, err := c.loadLeaf()
	if err != nil {
		t.Fatalf("读取证书失败: %v", err)
	}

	// 把阈值设得比剩余有效期还大 → 下一轮检查必须触发续签
	c.cfg.RenewBefore = 400 * 24 * time.Hour
	// 清空令牌：续签**不需要**令牌，若误走注册路径就会失败
	c.cfg.EnrollToken = ""

	if started := c.StartAutoRenew(50 * time.Millisecond); !started {
		t.Fatal("首次启动续签循环应返回 true")
	}
	if startedAgain := c.StartAutoRenew(50 * time.Millisecond); startedAgain {
		t.Fatal("重复启动应幂等（返回 false）")
	}
	defer c.StopAutoRenew()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		leaf, lerr := c.loadLeaf()
		if lerr == nil && leaf.SerialNumber.Cmp(before.SerialNumber) != 0 {
			return // 已换新证书
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("主动续签未发生（证书序列号未变）")
}

// TestAutoRenewSkipsWhenNotNeeded 未到阈值时不应续签（避免无谓的证书轮换）。
func TestAutoRenewSkipsWhenNotNeeded(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c := newTestClient(t, addr, RoleScan, "scan-norenew", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	before, _ := c.loadLeaf()
	// 阈值取默认（7 天），而证书有效期 30 天 → 不该续签
	c.renewIfNeeded()
	after, _ := c.loadLeaf()
	if after.SerialNumber.Cmp(before.SerialNumber) != 0 {
		t.Fatal("未到阈值不应续签")
	}
}

// TestDuplicateIdentityRejected 同 UUID 不同来源 IP → 拒绝新连接（整份目录拷贝的典型后果）。
//
// 原行为是"后连上的静默覆盖前一个"，两台机器互顶、任务乱派且无人报错；现在必须明确拒绝。
func TestDuplicateIdentityRejected(t *testing.T) {
	srv, _, addr := startFullServer(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	// 第一台：用默认回环地址
	c1 := newTestClient(t, addr, RoleScan, "scan-dup1", secret)
	if err := c1.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("第一台注册失败: %v", err)
	}
	conn1, err := c1.Connect(context.Background())
	if err != nil {
		t.Fatalf("第一台连接失败: %v", err)
	}
	defer conn1.Close()
	waitActive(t, srv)

	// 第二台：同一份证书（模拟目录拷贝），但从**不同来源 IP**（127.0.0.2）连
	c2, err := NewClient(ClientConfig{
		ControllerAddr: addr, Role: RoleScan, UUID: "scan-dup1",
		CertDir:   c1.cfg.CertDir, // 复用第一台的证书目录 = 拷贝整份目录
		LocalAddr: "127.0.0.2",    // 不同来源 IP
	})
	if err != nil {
		t.Fatalf("构造第二台失败: %v", err)
	}
	if err := c2.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("第二台（同一份证书）应无需再注册: %v", err)
	}
	_, cerr := c2.Connect(context.Background())
	if cerr == nil {
		t.Fatal("同 UUID 不同来源 IP 必须被拒绝，却连上了")
	}
	key, _, ok := ErrKey(cerr)
	if !ok || key != "TcpSec.Client-18" {
		t.Fatalf("应返回同 UUID 冲突的语言键错误，实际: %v", cerr)
	}
	// 第一台必须仍然在线（不能因为第二台来连就被顶掉）
	if len(srv.ActiveNodes()) == 0 {
		t.Fatal("原有节点不应因重复身份的新连接而掉线")
	}
}

// TestResolveRoot 根目录解析优先级链（这是"从非预期目录启动 → 空白配置"的根治点）。
func TestResolveRoot(t *testing.T) {
	base := t.TempDir()
	// 造一个打包布局：<root>/SecScan/{Controller,ScanNode}/...（用 Controller 作为被测端）
	root := filepath.Join(base, "SecScan")
	for _, d := range []string{filepath.Join(root, "Controller", "CtlConfig"), filepath.Join(root, "ScanNode", "ScanConfig")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
	}

	// ① 显式覆盖：TSS_ROOT 指向部署根
	t.Setenv("TSS_ROOT", root)
	info := ResolveRoot(EndController, "CtlConfig")
	if info.EndDir != filepath.Join(root, "Controller") {
		t.Fatalf("TSS_ROOT 应解析到 Controller 目录，实际 %q", info.EndDir)
	}
	if !strings.Contains(info.How, "TSS_ROOT") {
		t.Fatalf("How 应说明判定依据，实际 %q", info.How)
	}

	// ② 能取到兄弟端目录（控制器写三端配置、GUI 找控制器配置都靠它）
	if got := EndDirIn(root, EndScanNode); got != filepath.Join(root, "ScanNode") {
		t.Fatalf("EndDirIn(scan) 应命中 ScanNode，实际 %q", got)
	}
	if got := EndDirIn(root, EndAiAgent); got != "" {
		t.Fatalf("不存在的端应返回空串，实际 %q", got)
	}

	// ③ 无 TSS_ROOT 时：CWD 命中"程序旁边就是配置目录"（打包态特征）
	t.Setenv("TSS_ROOT", "")
	old, _ := os.Getwd()
	defer func() { _ = os.Chdir(old) }()
	if err := os.Chdir(filepath.Join(root, "Controller")); err != nil {
		t.Fatalf("chdir 失败: %v", err)
	}
	info = ResolveRoot(EndController, "CtlConfig")
	if info.EndDir != filepath.Join(root, "Controller") {
		t.Fatalf("应识别为打包态并取 CWD，实际 %q（依据 %s）", info.EndDir, info.How)
	}

	// ④ 开发态：向上找 go.work → 用仓库布局
	repo := filepath.Join(base, "repo")
	devEnd := filepath.Join(repo, "TestSecController")
	if err := os.MkdirAll(filepath.Join(devEnd, "CtlConfig"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "go.work"), []byte("go 1.26\n"), 0o644); err != nil {
		t.Fatalf("写 go.work 失败: %v", err)
	}
	deep := filepath.Join(devEnd, "dispatch")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.Chdir(deep); err != nil { // 模拟 go test：CWD 是包目录
		t.Fatalf("chdir 失败: %v", err)
	}
	info = ResolveRoot(EndController, "CtlConfig")
	if info.EndDir != devEnd {
		t.Fatalf("开发态应由 go.work 判定到 %q，实际 %q（依据 %s）", devEnd, info.EndDir, info.How)
	}
}

// TestResolveRootWritableFallback 安装目录不可写时改用系统用户配置目录（跨系统关键）。
//
// 为什么必须有：macOS 的 .app 包内、Windows 的 Program Files、Linux 的 /opt、只读介质
// 都**不可写**——配置/证书/日志不能放那儿。这里用只读目录模拟。
func TestResolveRootWritableFallback(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("以 root 运行时目录权限探测不适用")
	}
	base := t.TempDir()
	readonly := filepath.Join(base, "readonly")
	if err := os.MkdirAll(filepath.Join(readonly, "CtlConfig"), 0o555); err != nil {
		t.Fatalf("建只读目录失败: %v", err)
	}
	defer func() { _ = os.Chmod(readonly, 0o755) }() // 让 TempDir 能清理

	t.Setenv("TSS_ROOT", "")
	old, _ := os.Getwd()
	defer func() { _ = os.Chdir(old) }()
	if err := os.Chdir(readonly); err != nil {
		t.Fatalf("chdir 失败: %v", err)
	}
	info := ResolveRoot(EndController, "CtlConfig")
	if dirWritable(readonly) {
		t.Skip("该平台下只读位无效（如 Windows），跳过")
	}
	if info.EndDir == readonly {
		t.Fatalf("不可写目录不应被采用，实际 %q（依据 %s）", info.EndDir, info.How)
	}
	if !strings.Contains(info.How, "用户配置目录") {
		t.Fatalf("应说明回退到用户配置目录，实际依据 %q", info.How)
	}
	if !dirWritable(info.EndDir) {
		t.Fatalf("回退后的目录必须可写: %q", info.EndDir)
	}
}
