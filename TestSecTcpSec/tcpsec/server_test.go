package tcpsec

// server_test.go —— v2 传输的单元与端到端测试（2026-09-19 新增）
//
// 覆盖点（每条都对应一个真实威胁或需求）：
//   1. PKI：签发/校验/吊销；CSR 签名必须校验（防 CSR 投毒）
//   2. 令牌：哈希存储（磁盘无明文）、有效期、次数上限、角色绑定、吊销
//   3. 身份：SPIFFE URI 往返；**证书身份覆盖帧内自报 UUID**（防身份冒用）
//   4. 授权：角色通道白名单（GUI 角色发不了扫描通道）
//   5. 双向认证：无客户端证书被拒；**其他 CA 签发的证书握手就失败**
//   6. 控制器主动下发：节点建流后控制器可随时写（这是选 HTTP/2 的前提）
//   7. 帧：超长声明被拒且不按声明长度分配

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------- 测试脚手架 ----------------

// testDispatcher 记录收到的帧，并保留连接以便测试"控制器主动下发"。
type testDispatcher struct {
	mu       sync.Mutex
	frames   [][]byte
	conns    []net.Conn
	inited   int
	gone     int
	gotFrame chan []byte
}

func newTestDispatcher() *testDispatcher {
	return &testDispatcher{gotFrame: make(chan []byte, 16)}
}

func (d *testDispatcher) InitConn(conn net.Conn) {
	d.mu.Lock()
	d.inited++
	d.conns = append(d.conns, conn)
	d.mu.Unlock()
}

func (d *testDispatcher) HandleFrame(conn net.Conn, payload []byte) {
	d.mu.Lock()
	d.frames = append(d.frames, append([]byte(nil), payload...))
	d.mu.Unlock()
	select {
	case d.gotFrame <- payload:
	default:
	}
}

func (d *testDispatcher) OnDisconnect(net.Conn) {
	d.mu.Lock()
	d.gone++
	d.mu.Unlock()
}

func (d *testDispatcher) lastConn(t *testing.T) net.Conn {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		d.mu.Lock()
		if len(d.conns) > 0 {
			c := d.conns[len(d.conns)-1]
			d.mu.Unlock()
			return c
		}
		d.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等不到已注册的连接")
	return nil
}

func (d *testDispatcher) waitFrame(t *testing.T) []byte {
	t.Helper()
	select {
	case f := <-d.gotFrame:
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("等不到帧")
		return nil
	}
}

// startTestServer 起一个 v2 服务端（随机端口）。
func startTestServer(t *testing.T) (*Server, *testDispatcher, string) {
	t.Helper()
	dir := t.TempDir()
	disp := newTestDispatcher()
	srv, err := NewServer(Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     filepath.Join(dir, "pki"),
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

// newKeyAndCSR 生成节点密钥对与 CSR（节点侧私钥永不出机器）。
func newKeyAndCSR(t *testing.T) (ed25519.PrivateKey, []byte) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "node"},
	}, priv)
	if err != nil {
		t.Fatalf("生成 CSR 失败: %v", err)
	}
	return priv, der
}

// enroll 走一次真实注册（server-auth TLS，不带客户端证书）。
func enroll(t *testing.T, addr, token, role, uuid string, csrDER []byte, caPEM []byte) (*http.Response, enrollResponse) {
	t.Helper()
	var pool *x509.CertPool
	if caPEM != nil {
		pool = x509.NewCertPool()
		pool.AppendCertsFromPEM(caPEM)
	} else {
		// 首次注册时节点还没有 CA，用服务端证书里的 CA 无法预置；
		// 生产实现里 CA 指纹随安装包提供。测试里用 InsecureSkipVerify 仅为拿到 CA 之外的场景。
		pool = nil
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}}
	if pool != nil {
		tlsCfg.RootCAs = pool
	} else {
		tlsCfg.InsecureSkipVerify = true // 仅测试：模拟"首次注册时还没有 CA"
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatalf("生成 nonce 失败: %v", err)
	}
	body, _ := json.Marshal(enrollRequest{
		Token: token, Role: role, UUID: uuid,
		CSR:   base64.StdEncoding.EncodeToString(csrDER),
		Nonce: base64.StdEncoding.EncodeToString(nonce),
	})
	cli := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   tlsCfg,
		ForceAttemptHTTP2: true,
	}}
	req, _ := http.NewRequest("POST", "https://"+addr+PathEnroll, bytes.NewReader(body))
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("注册请求失败: %v", err)
	}
	defer resp.Body.Close()
	var out enrollResponse
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("解析注册响应失败: %v", err)
		}
		// 与真实客户端一样校验令牌挑战-应答（防首连中间人冒充控制器）
		if token != "" {
			proof, derr := base64.StdEncoding.DecodeString(out.Proof)
			if derr != nil || !VerifyProof(token, nonce, proof) {
				t.Fatalf("控制器未能证明其持有令牌（proof=%q err=%v）", out.Proof, derr)
			}
		}
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}
	return resp, out
}

// nodeTLSConfig 节点侧 mTLS 配置：**完整校验服务端证书**（不用 InsecureSkipVerify）。
func nodeTLSConfig(t *testing.T, certPEM []byte, key ed25519.PrivateKey, caPEM []byte) *tls.Config {
	t.Helper()
	cert, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(key)}))
	if err != nil {
		t.Fatalf("装配客户端证书失败: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("CA 证书入池失败")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   "127.0.0.1", // 服务端证书 SAN 含 127.0.0.1
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{"h2"},
	}
}

// openControl 打开一条常驻双向控制流。
func openControl(t *testing.T, addr string, tlsCfg *tls.Config) (*http.Client, io.WriteCloser, *http.Response) {
	t.Helper()
	cli := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   tlsCfg,
		ForceAttemptHTTP2: true,
	}}
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", "https://"+addr+PathControl, pr)
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("建立控制流失败: %v", err)
	}
	return cli, pw, resp
}

// buildFrame 按 v1/v2 相同的 7 段明文格式造一帧。
func buildFrame(uuid, c1, c2, c3, c4, source string, data []byte) []byte {
	var b bytes.Buffer
	for _, s := range []string{uuid, c1, c2, c3, c4, source} {
		b.WriteString(s)
		b.WriteString(segmentSep)
	}
	b.Write(data)
	b.WriteString(segmentSep)
	return b.Bytes()
}

// writeFrame 把一帧写到流上（走与生产同一条编码路径：长度 + flags + 可选压缩）。
func writeFrame(w io.Writer, payload []byte) error {
	frame, err := EncodeFrame(payload)
	if err != nil {
		return err
	}
	_, err = w.Write(frame)
	return err
}

// readFrameFrom 从流上读一帧。
func readFrameFrom(t *testing.T, r io.Reader) []byte {
	t.Helper()
	payload, err := readFrame(r)
	if err != nil {
		t.Fatalf("读帧失败: %v", err)
	}
	return payload
}

// enrollScanNode 注册一个扫描节点并返回其 mTLS 配置与身份。
func enrollScanNode(t *testing.T, srv *Server, addr, uuid string) (*tls.Config, ed25519.PrivateKey, string) {
	t.Helper()
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "test")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	key, csr := newKeyAndCSR(t)
	resp, out := enroll(t, addr, secret, RoleScan, uuid, csr, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("注册应成功，实际 %d", resp.StatusCode)
	}
	return nodeTLSConfig(t, []byte(out.Cert), key, []byte(out.CA)), key, out.CA
}

// ---------------- ① PKI ----------------

func TestPKIIssueAndVerify(t *testing.T) {
	dir := t.TempDir()
	p, err := LoadOrCreatePKI(dir, nil)
	if err != nil {
		t.Fatalf("创建 PKI 失败: %v", err)
	}
	_, csr := newKeyAndCSR(t)
	certPEM, notAfter, err := p.IssueFromCSR(csr, RoleScan, "scan-abc123", 0)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		t.Fatal("签发的证书不是 PEM")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("解析签发证书失败: %v", err)
	}
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != BuildURI(RoleScan, "scan-abc123") {
		t.Fatalf("SAN URI 不正确: %v", leaf.URIs)
	}
	if time.Until(notAfter) > DefaultNodeCertTTL+time.Hour {
		t.Fatalf("有效期超过预期: %v", notAfter)
	}
	// 链必须能被 CA 验通（这是节点侧/控制器侧校验的基础）
	_, err = leaf.Verify(x509.VerifyOptions{
		Roots:     p.CAPool(),
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	})
	if err != nil {
		t.Fatalf("证书链校验失败: %v", err)
	}
	// PeerIdentity 必须能取出身份
	role, uuid, err := p.PeerIdentity([]*x509.Certificate{leaf})
	if err != nil || role != RoleScan || uuid != "scan-abc123" {
		t.Fatalf("PeerIdentity 结果错误: role=%q uuid=%q err=%v", role, uuid, err)
	}
}

func TestPKIRejectsTamperedCSR(t *testing.T) {
	p, err := LoadOrCreatePKI(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("创建 PKI 失败: %v", err)
	}
	_, csr := newKeyAndCSR(t)
	// 篡改 CSR 尾部（模拟 CSR 投毒/损坏）
	bad := append([]byte(nil), csr...)
	bad[len(bad)-1] ^= 0xFF
	if _, _, err := p.IssueFromCSR(bad, RoleScan, "scan-x", 0); err == nil {
		t.Fatal("被篡改的 CSR 必须被拒绝")
	}
}

func TestPKIRevokeBlocksPeerIdentity(t *testing.T) {
	p, err := LoadOrCreatePKI(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("创建 PKI 失败: %v", err)
	}
	_, csr := newKeyAndCSR(t)
	certPEM, _, err := p.IssueFromCSR(csr, RoleAI, "ai-1", 0)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	block, _ := pem.Decode(certPEM)
	leaf, _ := x509.ParseCertificate(block.Bytes)

	if _, _, err := p.PeerIdentity([]*x509.Certificate{leaf}); err != nil {
		t.Fatalf("吊销前应通过: %v", err)
	}
	if err := p.Revoke("ai-1"); err != nil {
		t.Fatalf("吊销失败: %v", err)
	}
	if _, _, err := p.PeerIdentity([]*x509.Certificate{leaf}); err == nil {
		t.Fatal("吊销后必须被拒绝")
	}
	// 吊销名单必须落盘（重启后仍生效）
	p2, err := LoadOrCreatePKI(filepath.Dir(filepath.Join(p.dir, caKeyFile)), nil)
	if err != nil {
		t.Fatalf("重新加载 PKI 失败: %v", err)
	}
	if !p2.IsRevoked("ai-1") {
		t.Fatal("吊销名单未持久化")
	}
}

func TestPKIPartialStateRefusesToRebuild(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadOrCreatePKI(dir, nil); err != nil {
		t.Fatalf("首次创建失败: %v", err)
	}
	// 删掉 CA 证书只留私钥：必须报错而不是悄悄重建（重建会让所有已签发证书失效）
	if err := os.Remove(filepath.Join(dir, caCertFile)); err != nil {
		t.Fatalf("删除 CA 证书失败: %v", err)
	}
	if _, err := LoadOrCreatePKI(dir, nil); err == nil {
		t.Fatal("PKI 半成品状态必须报错，不能静默重建")
	}
}

// ---------------- ② 注册令牌 ----------------

func TestTokenLifecycle(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatalf("创建令牌存储失败: %v", err)
	}
	secret, tok, err := s.Create(RoleScan, time.Hour, 2, "扩容批次")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	if !strings.HasPrefix(secret, TokenSecretPrefix) {
		t.Fatalf("令牌明文前缀不正确: %q", secret)
	}
	if _, err := s.Validate(secret, RoleScan); err != nil {
		t.Fatalf("正确令牌应通过: %v", err)
	}
	if _, err := s.Validate(secret, RoleAI); err == nil {
		t.Fatal("角色不匹配必须被拒绝")
	}
	if _, err := s.Validate(secret+"x", RoleScan); err == nil {
		t.Fatal("错误令牌必须被拒绝")
	}
	// 次数上限
	if err := s.Consume(tok.ID); err != nil {
		t.Fatalf("计数失败: %v", err)
	}
	if err := s.Consume(tok.ID); err != nil {
		t.Fatalf("计数失败: %v", err)
	}
	if _, err := s.Validate(secret, RoleScan); err == nil {
		t.Fatal("达到次数上限后必须被拒绝")
	}
}

func TestTokenExpiryAndRevoke(t *testing.T) {
	s, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatalf("创建令牌存储失败: %v", err)
	}
	secret, tok, err := s.Create(RoleGUI, time.Millisecond, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	time.Sleep(10 * time.Millisecond) // 等它过期（TTL 1ms）
	if _, err := s.Validate(secret, RoleGUI); err == nil {
		t.Fatal("过期令牌必须被拒绝")
	}
	secret2, tok2, err := s.Create(RoleGUI, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	if err := s.Revoke(tok2.ID); err != nil {
		t.Fatalf("吊销失败: %v", err)
	}
	if _, err := s.Validate(secret2, RoleGUI); err == nil {
		t.Fatal("已吊销令牌必须被拒绝")
	}
	_ = tok
}

func TestTokenFileHasNoPlaintext(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatalf("创建令牌存储失败: %v", err)
	}
	secret, _, err := s.Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, enrollStoreFile))
	if err != nil {
		t.Fatalf("读取令牌文件失败: %v", err)
	}
	if bytes.Contains(raw, []byte(secret)) {
		t.Fatal("令牌明文不得落盘（磁盘只允许存哈希）")
	}
	if !bytes.Contains(raw, []byte(hashSecret(secret))) {
		t.Fatal("令牌哈希应落盘")
	}
}

// ---------------- ③④ 身份与授权 ----------------

func TestIdentityURIRoundTrip(t *testing.T) {
	for _, role := range []string{RoleGUI, RoleScan, RoleAI} {
		uri := BuildURI(role, "node-1")
		gotRole, gotUUID, err := ParseURI(uri)
		if err != nil || gotRole != role || gotUUID != "node-1" {
			t.Fatalf("往返失败: uri=%s role=%s uuid=%s err=%v", uri, gotRole, gotUUID, err)
		}
	}
	for _, bad := range []string{"", "spiffe://other/x/y", "spiffe://testsecscan/scan", "spiffe://testsecscan/bad/u"} {
		if _, _, err := ParseURI(bad); err == nil {
			t.Fatalf("非法 URI 必须被拒绝: %q", bad)
		}
	}
}

func TestChannelAuthorization(t *testing.T) {
	cases := []struct {
		role, channel string
		want          bool
	}{
		{RoleGUI, "MainGui", true},
		{RoleGUI, "scan", false},    // GUI 不得走扫描通道
		{RoleGUI, "aiagent", false}, // GUI 不得走 AI 通道
		{RoleScan, "scan", true},
		{RoleScan, "MainGui", false}, // 扫描节点不得发管理指令
		{RoleScan, "aiagent", false},
		{RoleAI, "aiagent", true},
		{RoleAI, "MainGui", false},
		{RoleAI, "scan", false},
		{RoleScan, HeartbeatChannel, true},
		{RoleGUI, HeartbeatChannel, true},
		{RoleAI, HeartbeatChannel, true},
		{RoleScan, "不存在的通道", false},
	}
	for _, c := range cases {
		if got := ChannelAllowed(c.role, c.channel); got != c.want {
			t.Errorf("ChannelAllowed(%s, %s) = %v, 期望 %v", c.role, c.channel, got, c.want)
		}
	}
}

func TestStampIdentityOverwritesSelfReported(t *testing.T) {
	// 节点自报成别人的 UUID、Source 也乱填
	payload := buildFrame("scan-VICTIM", "scan", "regClient", "", "", "1", []byte("{}"))
	out, err := stampIdentity(payload, RoleScan, "scan-real")
	if err != nil {
		t.Fatalf("戳记失败: %v", err)
	}
	parts := bytes.Split(out, []byte(segmentSep))
	if string(parts[0]) != "scan-real" {
		t.Fatalf("UUID 未被证书身份覆盖: %q", parts[0])
	}
	if string(parts[5]) != "2" {
		t.Fatalf("Source 未被角色覆盖: %q", parts[5])
	}
	if string(parts[6]) != "{}" {
		t.Fatalf("Data 段被破坏: %q", parts[6])
	}
	if _, err := stampIdentity([]byte("段数不够"), RoleScan, "x"); err == nil {
		t.Fatal("段数不足必须报错")
	}
}

// ---------------- ⑦ 帧边界 ----------------

func TestReadFrameRejectsOversize(t *testing.T) {
	hdr := make([]byte, FrameHeaderSize)
	binary.BigEndian.PutUint64(hdr[:8], uint64(MaxFrameSize)+100)
	if _, err := readFrame(bytes.NewReader(hdr)); err == nil {
		t.Fatal("超长声明必须被拒绝")
	}
	// 声明 300MB 但只给 10 字节：必须按实际数据增长，不能预先分配 300MB
	binary.BigEndian.PutUint64(hdr[:8], uint64(MaxFrameSize))
	if _, err := readFrame(bytes.NewReader(append(hdr, make([]byte, 10)...))); err == nil {
		t.Fatal("数据不足必须报错")
	}
	if _, err := readFrame(bytes.NewReader(make([]byte, FrameHeaderSize))); err == nil {
		t.Fatal("空帧必须被拒绝")
	}
}

func TestStreamConnFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	c := newStreamConn(&buf, nil, io.NopCloser(bytes.NewReader(nil)), streamAddr{"r"}, streamAddr{"l"})
	payload := buildFrame("u", "scan", "c2", "", "", "2", []byte("hello"))
	if err := c.WritePlainFrame(payload); err != nil {
		t.Fatalf("写帧失败: %v", err)
	}
	got, err := readFrame(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("读帧失败: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("帧内容不一致: %q", got)
	}
}

// ---------------- 端到端 ----------------

// TestEndToEndEnrollControlPushAuthz 一次跑完：注册 → 控制流 → 身份戳记 → 越权拦截 → 主动下发。
func TestEndToEndEnrollControlPushAuthz(t *testing.T) {
	srv, disp, addr := startTestServer(t)
	tlsCfg, _, _ := enrollScanNode(t, srv, addr, "scan-0001")

	cli, up, resp := openControl(t, addr, tlsCfg)
	defer cli.Transport.(*http.Transport).CloseIdleConnections()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("控制流应 200，实际 %d", resp.StatusCode)
	}
	defer resp.Body.Close()

	// ① 节点自报成另一个 UUID + 错误 Source，控制器必须按证书身份覆盖
	if err := writeFrame(up, buildFrame("scan-VICTIM", "scan", "regClient", "", "", "1", []byte(`{"a":1}`))); err != nil {
		t.Fatalf("发送帧失败: %v", err)
	}
	frame := disp.waitFrame(t)
	parts := bytes.Split(frame, []byte(segmentSep))
	if string(parts[0]) != "scan-0001" {
		t.Fatalf("身份冒用未被拦住：控制器收到的 UUID 是 %q", parts[0])
	}
	if string(parts[5]) != "2" {
		t.Fatalf("Source 未按角色归一: %q", parts[5])
	}

	// ② 越权通道（扫描节点发管理指令）必须被丢弃
	if err := writeFrame(up, buildFrame("scan-0001", "MainGui", "GetDefConfig", "", "", "2", []byte(`{}`))); err != nil {
		t.Fatalf("发送帧失败: %v", err)
	}
	select {
	case bad := <-disp.gotFrame:
		t.Fatalf("越权帧不应被投递，却收到: %q", channelOf(bad))
	case <-time.After(300 * time.Millisecond):
		// 期望：被静默丢弃（已告警）
	}

	// ③ 控制器主动下发：节点建流后控制器随时可写（这是选 HTTP/2 的前提）
	conn := disp.lastConn(t)
	down := buildFrame(srv.PKI().caCert.Subject.CommonName, "scan", "QueueTask", "scan-0001", "", "1", []byte(`{"t":1}`))
	if err := writeFrame(conn, down); err != nil {
		t.Fatalf("控制器下发失败: %v", err)
	}
	got := readFrameFrom(t, resp.Body)
	if !bytes.Contains(got, []byte("QueueTask")) {
		t.Fatalf("节点未收到控制器主动下发的帧: %q", got)
	}

	// ④ 心跳通道对所有角色放行（独立于业务队列）
	if err := writeFrame(up, buildFrame("scan-0001", HeartbeatChannel, "Response", "", "", "2", []byte(""))); err != nil {
		t.Fatalf("发送心跳失败: %v", err)
	}
	hb := disp.waitFrame(t)
	if channelOf(hb) != HeartbeatChannel {
		t.Fatalf("心跳未被放行: %q", channelOf(hb))
	}

	// ⑤ 断开后必须触发清理
	_ = up.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		disp.mu.Lock()
		gone := disp.gone
		disp.mu.Unlock()
		if gone > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("连接结束后未调用 OnDisconnect")
}

func TestControlRequiresClientCert(t *testing.T) {
	_, _, addr := startTestServer(t)
	// 不带客户端证书（只验服务端）
	pool := x509.NewCertPool()
	// 拿不到 CA 时用 InsecureSkipVerify 仅验证"没有证书 → 403"这一条
	cli := &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}},
		ForceAttemptHTTP2: true,
	}}
	_ = pool
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", "https://"+addr+PathControl, pr)
	go pw.Close()
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("无客户端证书必须 403，实际 %d", resp.StatusCode)
	}
}

// TestControlRejectsForeignCA 双向认证的"验客户端"方向：别的 CA 签的证书握手就该失败。
func TestControlRejectsForeignCA(t *testing.T) {
	_, _, addr := startTestServer(t)

	// 另起一套 PKI，用它给"攻击者"签一张 scan 证书
	otherDir := t.TempDir()
	other, err := LoadOrCreatePKI(otherDir, nil)
	if err != nil {
		t.Fatalf("创建攻击者 PKI 失败: %v", err)
	}
	key, csr := newKeyAndCSR(t)
	certPEM, _, err := other.IssueFromCSR(csr, RoleScan, "scan-evil", 0)
	if err != nil {
		t.Fatalf("签发攻击者证书失败: %v", err)
	}
	cert, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(key)}))
	if err != nil {
		t.Fatalf("装配攻击者证书失败: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(other.CACertPEM())
	cli := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			RootCAs:      pool,
			ServerName:   "127.0.0.1",
			MinVersion:   tls.VersionTLS13,
			NextProtos:   []string{"h2"},
		},
		ForceAttemptHTTP2: true,
	}}
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", "https://"+addr+PathControl, pr)
	go pw.Close()
	if resp, err := cli.Do(req); err == nil {
		defer resp.Body.Close()
		t.Fatalf("非本 CA 的客户端证书必须导致握手失败，却拿到 HTTP %d", resp.StatusCode)
	}
}

func TestEnrollRejectsBadTokensAndRoles(t *testing.T) {
	srv, _, addr := startTestServer(t)
	_, csr := newKeyAndCSR(t)

	// 无令牌
	if resp, _ := enroll(t, addr, "", RoleScan, "scan-x1", csr, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("空令牌必须 403，实际 %d", resp.StatusCode)
	}
	// 令牌角色不匹配（令牌只给 scan，却拿来注册 gui）
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	if resp, _ := enroll(t, addr, secret, RoleGUI, "GUI-x1", csr, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("角色不匹配必须 403，实际 %d", resp.StatusCode)
	}
	// 非法角色
	if resp, _ := enroll(t, addr, secret, "root", "x", csr, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("非法角色必须 403，实际 %d", resp.StatusCode)
	}
	// 非法 UUID（会进证书 SAN 与 map 键）
	if resp, _ := enroll(t, addr, secret, RoleScan, "bad uuid\n/x", csr, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("非法 UUID 必须 403，实际 %d", resp.StatusCode)
	}
	// 正常注册应成功
	if resp, _ := enroll(t, addr, secret, RoleScan, "scan-ok1", csr, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("正常注册应 200，实际 %d", resp.StatusCode)
	}
}

// TestEnrollRevokedNodeCannotRejoin 吊销必须能挡住"拿令牌重新注册回来"。
func TestEnrollRevokedNodeCannotRejoin(t *testing.T) {
	srv, _, addr := startTestServer(t)
	_, csr := newKeyAndCSR(t)
	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	if resp, _ := enroll(t, addr, secret, RoleScan, "scan-r1", csr, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("首次注册应 200，实际 %d", resp.StatusCode)
	}
	if err := srv.PKI().Revoke("scan-r1"); err != nil {
		t.Fatalf("吊销失败: %v", err)
	}
	if resp, _ := enroll(t, addr, secret, RoleScan, "scan-r1", csr, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("已吊销节点不得重新注册，实际 %d", resp.StatusCode)
	}
}

func TestRenewUsesCertIdentityWithoutToken(t *testing.T) {
	srv, _, addr := startTestServer(t)
	tlsCfg, key, caPEM := enrollScanNode(t, srv, addr, "scan-ren1")

	// 用已有证书续签（不需要令牌）
	_, newCSR := newKeyAndCSR(t)
	_ = key
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(caPEM))
	// 注意：tls.Config 内含互斥锁，不能整体拷贝（go vet 会拦），这里按字段重建
	renewCfg := &tls.Config{
		Certificates: tlsCfg.Certificates,
		RootCAs:      pool,
		ServerName:   "127.0.0.1",
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{"h2"},
	}
	cli := &http.Client{Transport: &http.Transport{TLSClientConfig: renewCfg, ForceAttemptHTTP2: true}}
	renewNonce := make([]byte, 32)
	if _, err := rand.Read(renewNonce); err != nil {
		t.Fatalf("生成 nonce 失败: %v", err)
	}
	body, _ := json.Marshal(renewRequest{
		CSR:   base64.StdEncoding.EncodeToString(newCSR),
		Nonce: base64.StdEncoding.EncodeToString(renewNonce),
	})
	resp, err := cli.Post("https://"+addr+PathRenew, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("续签请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("续签应 200，实际 %d", resp.StatusCode)
	}
	var out enrollResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("解析续签响应失败: %v", err)
	}
	if out.Role != RoleScan || out.UUID != "scan-ren1" {
		t.Fatalf("续签身份必须沿用证书身份: role=%q uuid=%q", out.Role, out.UUID)
	}
}

// TestServerCertCoversLocalhost 服务端证书必须覆盖节点会连接的地址，否则节点的完整校验会失败。
func TestServerCertCoversLocalhost(t *testing.T) {
	srv, _, addr := startTestServer(t)
	cert := srv.PKI().ServerCertificate()
	if len(cert.Certificate) == 0 {
		t.Fatal("服务端证书为空")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatalf("解析服务端证书失败: %v", err)
	}
	host, _, _ := net.SplitHostPort(addr)
	pool := x509.NewCertPool()
	pool.AddCert(srv.PKI().caCert)
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:     pool,
		DNSName:   host,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		t.Fatalf("服务端证书未能覆盖 %s: %v", host, err)
	}
}
