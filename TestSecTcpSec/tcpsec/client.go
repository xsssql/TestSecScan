package tcpsec

// client.go —— v2 客户端：本地密钥对 + 自动注册/续签 + mTLS 常驻控制流（2026-09-19 新增）
//
// ============================================================================
// 节点侧要做的三件事
// ============================================================================
//  1. **本地生成密钥对**（`node.key`，私钥永不出机器），提交 CSR 换证书；
//  2. **自动注册/续签**（零接触扩容的关键）：没有证书 → 用注册令牌换；快到期 → 用已有证书续签
//     （续签**不需要令牌**）；已过期 → 回退到用令牌重新注册；
//  3. **建立常驻双向控制流**：`POST /tss/v2/control`，返回一个 `net.Conn`，
//     节点既有的读循环/发送代码可以直接用它（`WritePlainFrame` 让控制器的
//     `SendTcpDataUUID` 走明文帧分支）。
//
// ============================================================================
// 首次注册的信任引导（为什么不是盲 TOFU）
// ============================================================================
// 新节点首启时还没有 CA。若此时直接 `InsecureSkipVerify` 收下对方给的证书与 CA，
// 首连的中间人可以冒充控制器并让节点**永久**信任它。所以：
//   - 注册请求带随机 nonce，要求控制器返回 `HMAC(ProofKey, nonce)`；
//     节点用自己手里的令牌复算并比对（`VerifyProof`），一致才继续；
//   - 比对通过后才信任返回的 CA 与证书（此后所有连接都用该 CA 做完整校验，不再有例外）；
//   - 已经持有 CA 的节点走正常校验 + 同样的证明校验（纵深防御）。
//
// 换言之：**令牌是引导信任的凭据**，CA 指纹不需要运维另行分发——这是"零人工操作"能成立的前提。

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 客户端文件名（都在 CertDir 下）
const (
	ClientKeyFile  = "node.key"
	ClientCertFile = "node.crt"
	ClientCAFile   = "ca.crt"
)

// DefaultRenewBefore 证书剩余有效期低于该值时自动续签。
// 取 7 天：远小于 30 天有效期，又留足重试窗口（节点离线几天也能赶上）。
const DefaultRenewBefore = 7 * 24 * time.Hour

// ClientConfig 节点侧配置。
type ClientConfig struct {
	// ControllerAddr 控制器地址 host:port
	ControllerAddr string
	// Role gui | scan | ai
	Role string
	// UUID 本节点标识（写入证书 SAN）
	UUID string
	// EnrollToken 注册令牌（首次注册用；已有可用证书时可不填）
	EnrollToken string
	// CertDir 证书与私钥存放目录
	CertDir string
	// ServerName 校验证书用的名字；空则取 ControllerAddr 的 host
	ServerName string
	// RenewBefore 续签阈值，0 用 DefaultRenewBefore
	RenewBefore time.Duration
	// Log 日志注入点（传语言键），nil 用 no-op
	Log Logger
	// LocalAddr 绑定的本机出口地址（形如 "127.0.0.2" 或 "192.168.1.10"）。
	// 一般留空（由系统选路）；仅在需要指定来源地址的场景使用（如单机多网卡、测试）。
	LocalAddr string
}

// Client v2 客户端。
type Client struct {
	cfg ClientConfig
	log Logger

	mu   sync.Mutex
	key  ed25519.PrivateKey
	pool *x509.CertPool

	// 自动换身份（证书退役）的限次状态，见 identity_recover.go。
	// 只在本实例内计数：调用方按"地址/令牌变化"重建 Client 时会自然清零。
	recoverMu    sync.Mutex
	recoverCount int
	lastRecover  time.Time
}

// NewClient 构造客户端（不联网）。
func NewClient(cfg ClientConfig) (*Client, error) {
	if strings.TrimSpace(cfg.ControllerAddr) == "" {
		return nil, errors.New("控制器地址不能为空")
	}
	if !ValidRole(cfg.Role) {
		return nil, fmt.Errorf("未知角色 %q", cfg.Role)
	}
	if strings.TrimSpace(cfg.UUID) == "" {
		return nil, errors.New("UUID 不能为空")
	}
	if strings.TrimSpace(cfg.CertDir) == "" {
		return nil, errors.New("证书目录不能为空")
	}
	if cfg.RenewBefore <= 0 {
		cfg.RenewBefore = DefaultRenewBefore
	}
	if cfg.ServerName == "" {
		host, _, err := net.SplitHostPort(cfg.ControllerAddr)
		if err != nil {
			host = cfg.ControllerAddr
		}
		cfg.ServerName = host
	}
	log := cfg.Log
	if log == nil {
		log = nopLogger{}
	}
	if err := os.MkdirAll(cfg.CertDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建证书目录失败: %w", err)
	}
	return &Client{cfg: cfg, log: log}, nil
}

// dialContext 返回带本地出口地址绑定的拨号函数（LocalAddr 为空时用系统默认）。
//
// 用途：单机多网卡/多地址时指定来源地址；测试里用它模拟"两台机器同一身份但来源 IP 不同"。
func (c *Client) dialContext() func(ctx context.Context, network, addr string) (net.Conn, error) {
	if strings.TrimSpace(c.cfg.LocalAddr) == "" {
		return nil
	}
	local := c.cfg.LocalAddr
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}}
		return d.DialContext(ctx, network, addr)
	}
}

func (c *Client) keyPath() string  { return filepath.Join(c.cfg.CertDir, ClientKeyFile) }
func (c *Client) certPath() string { return filepath.Join(c.cfg.CertDir, ClientCertFile) }
func (c *Client) caPath() string   { return filepath.Join(c.cfg.CertDir, ClientCAFile) }

// EnrollToken 当前客户端持有的注册令牌（供调用方判断"配置文件里的令牌是否已变化"）。
func (c *Client) EnrollToken() string { return strings.TrimSpace(c.cfg.EnrollToken) }

// ControllerAddr 当前配置的控制器地址。
func (c *Client) ControllerAddr() string { return c.cfg.ControllerAddr }

// HasCertificate 本地是否已有证书与 CA。
func (c *Client) HasCertificate() bool {
	return fileExists(c.certPath()) && fileExists(c.keyPath()) && fileExists(c.caPath())
}

// EnsureCertificate 确保本地有可用证书：按需注册或续签。可在每次重连前调用（幂等）。
func (c *Client) EnsureCertificate(ctx context.Context) error {
	key, err := c.loadOrCreateKey()
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.key = key
	c.mu.Unlock()

	if !c.HasCertificate() {
		return c.enroll(ctx, key)
	}
	leaf, err := c.loadLeaf()
	if err != nil {
		// 证书文件损坏：重新注册（需要令牌）
		c.log.Warn("TcpSec.Client-01", err)
		return c.enroll(ctx, key)
	}
	now := time.Now()
	switch {
	case now.After(leaf.NotAfter):
		c.log.Warn("TcpSec.Client-02", leaf.NotAfter.Format(time.RFC3339))
		return c.enroll(ctx, key)
	case time.Until(leaf.NotAfter) <= c.cfg.RenewBefore:
		if err := c.renew(ctx, key); err != nil {
			// 续签失败不致命：证书还在有效期内，先用着，下次重连再试
			c.log.Warn("TcpSec.Client-03", err)
		}
	}
	return nil
}

// Connect 建立 mTLS 常驻控制流，返回可当普通 net.Conn 使用的连接。
//
// 调用方负责在断开后重新调用（节点既有的重连循环直接复用）。
func (c *Client) Connect(ctx context.Context) (net.Conn, error) {
	if !c.HasCertificate() {
		return nil, errors.New("本地无可用证书，请先调用 EnsureCertificate")
	}
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		TLSClientConfig:   tlsCfg,
		ForceAttemptHTTP2: true,
		DialContext:       c.dialContext(),
	}
	cli := &http.Client{Transport: tr}
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.cfg.ControllerAddr+PathControl, pr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := cli.Do(req)
	if err != nil {
		pr.CloseWithError(err)
		// 证书身份类失败（服务端证书校验不过 / 服务端拒绝本机证书）单独标记：调用方据此
		// 判断"本地证书对这个控制器已经没用了"，可退役后重新注册（见 identity_recover.go）。
		// 注意：网络类失败（connection refused / no such host）不在此列——那种情况删证书没用。
		if isCertIdentityFailure(err) {
			return nil, &CertUnusableError{Err: err}
		}
		return nil, fmt.Errorf("建立控制流失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		pr.CloseWithError(errors.New("bad status"))
		if IsAllowlistReject(string(body)) {
			return nil, keyedErr("TcpSec.Client-17", LocalIPFor(c.cfg.ControllerAddr))
		}
		if IsDuplicateIdentity(string(body)) {
			// 同 UUID 多机器冲突：最可能是把另一台机器的整个目录拷过来了
			return nil, keyedErr("TcpSec.Client-18", c.cfg.UUID)
		}
		return nil, fmt.Errorf("控制流被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	// 惰性启动主动续签循环（幂等）：这样各端**不需要改代码**就能获得"不依赖重连的续签"。
	// 放在 Connect 成功之后，是因为此前还没有可用证书，续签无从谈起。
	c.StartAutoRenew(0)

	return newClientStream(pw, resp.Body, cli, tr, streamAddr{c.cfg.ControllerAddr}, streamAddr{""}, c), nil
}

// OpenProxy opens a bidirectional raw-byte HTTP/2 proxy stream.
// The request body and response body remain open until the returned connection closes.
func (c *Client) OpenProxy(ctx context.Context, taskIde, sessionID string) (net.Conn, error) {
	if !c.HasCertificate() {
		return nil, errors.New("本地无可用证书，请先调用 EnsureCertificate")
	}
	if taskIde == "" || sessionID == "" {
		return nil, errors.New("taskIde 和 sessionID 不能为空")
	}
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}
	cli := &http.Client{Transport: tr}
	pr, pw := io.Pipe()
	u := "https://" + c.cfg.ControllerAddr + PathProxy + url.PathEscape(taskIde) + "?sessionID=" + url.QueryEscape(sessionID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, pr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := cli.Do(req)
	if err != nil {
		_ = pr.CloseWithError(err)
		return nil, fmt.Errorf("建立代理流失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		_ = pr.CloseWithError(errors.New("bad status"))
		tr.CloseIdleConnections()
		return nil, fmt.Errorf("代理流被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return newClientStream(pw, resp.Body, cli, tr, streamAddr{c.cfg.ControllerAddr}, streamAddr{""}, nil), nil
}

// 返回的 net.Conn 只用于**读**（控制器→节点方向）。调用方应起一个 goroutine
// 循环 ReadFrame 并交给业务分发，连接断开后重开（见各端 TcpSecClient 的 downlink 循环）。
//
// 为什么必须由节点来开：HTTP/2 只允许客户端开流，控制器无法主动开一条流推大负载。
func (c *Client) OpenDownlink(ctx context.Context) (net.Conn, error) {
	if !c.HasCertificate() {
		return nil, errors.New("本地无可用证书，请先调用 EnsureCertificate")
	}
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}
	cli := &http.Client{Transport: tr}

	// 请求体保持打开（不 Close）：一旦关闭，控制器侧会读到 EOF 并判定下行流结束。
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.cfg.ControllerAddr+PathDownlink, pr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := cli.Do(req)
	if err != nil {
		pr.CloseWithError(err)
		return nil, fmt.Errorf("建立下行流失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		pr.CloseWithError(errors.New("bad status"))
		return nil, fmt.Errorf("下行流被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return &downlinkConn{body: resp.Body, pw: pw, tr: tr, cli: cli,
		remote: streamAddr{c.cfg.ControllerAddr}, local: streamAddr{""}}, nil
}

// downlinkConn 停泊下行流：只读（控制器→节点），Close 时同时关掉请求体让控制器收尾。
type downlinkConn struct {
	body   io.ReadCloser
	pw     *io.PipeWriter
	tr     *http.Transport
	cli    *http.Client
	remote net.Addr
	local  net.Addr

	mu       sync.Mutex
	closed   bool
	deadline time.Time
}

func (d *downlinkConn) Read(p []byte) (int, error) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return 0, net.ErrClosed
	}
	deadline := d.deadline
	d.mu.Unlock()
	if !deadline.IsZero() {
		d.mu.Lock()
		d.deadline = deadline // 保持
		d.mu.Unlock()
	}
	return d.body.Read(p)
}

func (d *downlinkConn) Write([]byte) (int, error) {
	return 0, errors.New("下行流是单向的（控制器→节点），不支持上行写入")
}

func (d *downlinkConn) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	d.mu.Unlock()
	_ = d.pw.Close()
	_ = d.body.Close()
	if d.tr != nil {
		d.tr.CloseIdleConnections()
	}
	return nil
}

func (d *downlinkConn) LocalAddr() net.Addr  { return d.local }
func (d *downlinkConn) RemoteAddr() net.Addr { return d.remote }

func (d *downlinkConn) SetDeadline(t time.Time) error {
	_ = d.SetReadDeadline(t)
	return nil
}

func (d *downlinkConn) SetReadDeadline(t time.Time) error {
	d.mu.Lock()
	d.deadline = t
	d.mu.Unlock()
	return nil
}

func (d *downlinkConn) SetWriteDeadline(time.Time) error { return nil }

// BulkThreshold 超过该长度的载荷走独立的大负载流（不再占控制流）。
// 取 1MB：控制流上的帧保持小而快，心跳与指令不会被大传输拖住。
const BulkThreshold = 1024 * 1024

// SendBulk 为**一次**大负载单独开一条流并写入（写完即关）。
//
// 客户端侧由 WritePlainFrame 按 BulkThreshold 自动选择，业务层无感。
func (c *Client) SendBulk(ctx context.Context, payload []byte) error {
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return err
	}
	tr := &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}
	defer tr.CloseIdleConnections()
	cli := &http.Client{Transport: tr}

	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.cfg.ControllerAddr+PathBulk, pr)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := cli.Do(req)
	if err != nil {
		pr.CloseWithError(err)
		return fmt.Errorf("建立大负载流失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		pr.CloseWithError(errors.New("bad status"))
		return fmt.Errorf("大负载流被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	frame, err := EncodeFrame(payload)
	if err != nil {
		pr.CloseWithError(err)
		resp.Body.Close()
		return err
	}
	if _, err := pw.Write(frame); err != nil {
		pr.CloseWithError(err)
		resp.Body.Close()
		return fmt.Errorf("写入大负载失败: %w", err)
	}
	// 写完即关请求体，让控制器知道本次传输结束
	_ = pw.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	return nil
}

// SendBlob 上传**原始字节**（请求体即文件内容）：控制器边收边落盘，两端都不需要把整包放进内存。
//
// 与 SendBulk 的差别：SendBulk 传的是一"帧"（仍有长度前缀与可选的压缩/解压），
// 适合"业务已经构造好的完整载荷"；SendBlob 传的是**流**，适合"从磁盘读大文件直接发出去"。
func (c *Client) SendBlob(ctx context.Context, meta BlobMeta, r io.Reader) error {
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return err
	}
	tr := &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}
	defer tr.CloseIdleConnections()
	cli := &http.Client{Transport: tr}

	q := url.Values{}
	q.Set("kind", meta.Kind)
	q.Set("task", meta.TaskIde)
	q.Set("name", meta.FileName)
	if meta.Description != "" {
		q.Set("desc", meta.Description)
	}
	u := "https://" + c.cfg.ControllerAddr + PathBlob + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("上传失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("上传被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// CertificateNotAfter 本地证书到期时间（无证书返回零值），供调用方决定续签时机。
func (c *Client) CertificateNotAfter() time.Time {
	leaf, err := c.loadLeaf()
	if err != nil {
		return time.Time{}
	}
	return leaf.NotAfter
}

// ---------------- 密钥与证书文件 ----------------

func (c *Client) loadOrCreateKey() (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(c.keyPath())
	if err == nil {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, errors.New("节点私钥不是合法 PEM")
		}
		return parseEd25519PrivateKey(block.Bytes)
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("读取节点私钥失败: %w", err)
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("生成节点密钥失败: %w", err)
	}
	if err := writeFile0600(c.keyPath(), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: mustPKCS8(priv)})); err != nil {
		return nil, fmt.Errorf("写入节点私钥失败: %w", err)
	}
	c.log.Info("TcpSec.Client-04", c.keyPath())
	return priv, nil
}

func (c *Client) loadLeaf() (*x509.Certificate, error) {
	raw, err := os.ReadFile(c.certPath())
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("节点证书不是合法 PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

// createCSR 生成 CSR（只含公钥，私钥不出机器）。
func createCSR(key ed25519.PrivateKey) ([]byte, error) {
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "TestSecScan Node"},
	}, key)
	if err != nil {
		return nil, fmt.Errorf("生成 CSR 失败: %w", err)
	}
	return der, nil
}

// ---------------- 注册 / 续签 ----------------

// enroll 用注册令牌换证书。**这是唯一使用 InsecureSkipVerify 的路径**，且必须通过
// 令牌挑战-应答（VerifyProof）才继续——见文件头说明。
//
// 2026-11-10：没有令牌时**不再直接报错**，而是走"免注册口令"路径——控制器
// 「设置 > 高级设置 > 开放注册」打开免口令开关（默认 10 分钟）后，窗口内的节点
// 只凭 IP+端口即可注册。代价是这条路径**没有挑战-应答**（节点手里没有口令，算不出
// ProofKey），只能盲信任递证书的那一端：所以控制器侧固定 10 分钟、白名单非空仍拦截、
// 每次放行都写告警；本端也写一条告警，便于事后追查。
func (c *Client) enroll(ctx context.Context, key ed25519.PrivateKey) error {
	token := strings.TrimSpace(c.cfg.EnrollToken)
	// passwordless = "我没有令牌"，是否放行完全由控制器判定（窗口没开就会被 403 拒）。
	passwordless := token == ""
	csrDER, err := createCSR(key)
	if err != nil {
		return err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("生成挑战随机数失败: %w", err)
	}
	reqBody, err := json.Marshal(enrollRequest{
		Token: token,
		Role:  c.cfg.Role,
		UUID:  c.cfg.UUID,
		CSR:   base64.StdEncoding.EncodeToString(csrDER),
		Nonce: base64.StdEncoding.EncodeToString(nonce),
	})
	if err != nil {
		return err
	}

	// 已有 CA 就用正常校验；首次注册（无 CA）才跳过服务端证书校验，
	// 且必须由下面的证明校验兜住。
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}}
	if pool, perr := c.loadCA(); perr == nil {
		tlsCfg.RootCAs = pool
		tlsCfg.ServerName = c.cfg.ServerName
	} else {
		tlsCfg.InsecureSkipVerify = true
	}
	cli := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.cfg.ControllerAddr+PathEnroll, bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("注册请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if IsAllowlistReject(string(body)) {
			// IP 白名单拒绝：给"去白名单里加地址"的可操作指引（而不是笼统 403）
			return keyedErr("TcpSec.Client-17", LocalIPFor(c.cfg.ControllerAddr))
		}
		if passwordless {
			// 没填令牌又没开免口令窗口：这条提示必须直接可操作，否则用户只知道"被拒绝"
			return keyedErr("TcpSec.Client-22", strings.TrimSpace(string(body)))
		}
		return fmt.Errorf("注册被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out enrollResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return fmt.Errorf("解析注册响应失败: %w", err)
	}

	// ① 凭据模式必须与请求一致：发过令牌却收到"免口令放行" = 有人在拆掉证明链，一律拒绝。
	if out.Passwordless != passwordless {
		return errors.New("注册响应的凭据模式与请求不一致，已拒绝该控制器（可能是中间人）")
	}
	if passwordless {
		c.log.Warn("TcpSec.Client-21", c.cfg.Role, c.cfg.UUID)
	} else {
		// ② 令牌挑战-应答：确认对面确实持有该令牌（= 真控制器），否则拒绝信任它给的任何东西。
		proof, err := base64.StdEncoding.DecodeString(out.Proof)
		if err != nil {
			return fmt.Errorf("注册响应证明格式非法: %w", err)
		}
		if !VerifyProof(token, nonce, proof) {
			return errors.New("注册响应未能证明其持有注册令牌，已拒绝该控制器（可能是中间人）")
		}
	}
	// ③ 校验返回的证书确实是本机公钥、且角色/UUID 与请求一致
	if err := verifyIssuedCert([]byte(out.Cert), key, c.cfg.Role, c.cfg.UUID); err != nil {
		return err
	}
	if err := c.saveCertAndCA([]byte(out.Cert), []byte(out.CA)); err != nil {
		return err
	}
	c.log.Info("TcpSec.Client-05", c.cfg.Role, c.cfg.UUID, out.NotAfter)
	return nil
}

// renew 用已有证书续签（不需要令牌）。
func (c *Client) renew(ctx context.Context, key ed25519.PrivateKey) error {
	csrDER, err := createCSR(key)
	if err != nil {
		return err
	}
	tlsCfg, err := c.tlsConfig()
	if err != nil {
		return err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("生成挑战随机数失败: %w", err)
	}
	body, err := json.Marshal(renewRequest{
		CSR:   base64.StdEncoding.EncodeToString(csrDER),
		Nonce: base64.StdEncoding.EncodeToString(nonce),
	})
	if err != nil {
		return err
	}
	cli := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: true, DialContext: c.dialContext()}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.cfg.ControllerAddr+PathRenew, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("续签请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("续签被拒绝（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out enrollResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return fmt.Errorf("解析续签响应失败: %w", err)
	}
	if err := verifyIssuedCert([]byte(out.Cert), key, c.cfg.Role, c.cfg.UUID); err != nil {
		return err
	}
	// 续签时 CA 未变，但服务端会一并返回，按最新写入
	if err := c.saveCertAndCA([]byte(out.Cert), []byte(out.CA)); err != nil {
		return err
	}
	c.log.Info("TcpSec.Client-06", out.NotAfter)
	return nil
}

// verifyIssuedCert 校验签发回来的证书：公钥必须是本机的、SAN 必须与请求一致。
// 防止（被攻陷的或中间人的）服务端塞回一张绑定他人公钥或别的身份的证书。
func verifyIssuedCert(certPEM []byte, key ed25519.PrivateKey, role, uuid string) error {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return errors.New("签发返回的证书不是合法 PEM")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("解析签发证书失败: %w", err)
	}
	pub, ok := leaf.PublicKey.(ed25519.PublicKey)
	if !ok {
		return errors.New("签发证书的公钥类型不是 Ed25519")
	}
	if !pub.Equal(key.Public()) {
		return errors.New("签发证书的公钥与本机私钥不匹配（证书被替换）")
	}
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != BuildURI(role, uuid) {
		return fmt.Errorf("签发证书的身份 URI 与请求不一致: %v", leaf.URIs)
	}
	return nil
}

func (c *Client) saveCertAndCA(certPEM, caPEM []byte) error {
	if err := writeFile0600(c.certPath(), certPEM); err != nil {
		return fmt.Errorf("写入节点证书失败: %w", err)
	}
	if len(caPEM) > 0 {
		if err := writeFile0600(c.caPath(), caPEM); err != nil {
			return fmt.Errorf("写入 CA 证书失败: %w", err)
		}
	}
	return nil
}

func (c *Client) loadCA() (*x509.CertPool, error) {
	raw, err := os.ReadFile(c.caPath())
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil, errors.New("CA 证书入池失败")
	}
	return pool, nil
}

// tlsConfig 节点侧 mTLS 配置：**完整校验服务端证书**（不用 InsecureSkipVerify）。
func (c *Client) tlsConfig() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(c.certPath(), c.keyPath())
	if err != nil {
		return nil, fmt.Errorf("加载节点证书失败: %w", err)
	}
	pool, err := c.loadCA()
	if err != nil {
		return nil, fmt.Errorf("加载 CA 失败: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   c.cfg.ServerName,
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{"h2"},
	}, nil
}

// ---------------- 客户端侧流连接 ----------------

// clientStream 把「HTTP/2 请求体（上行）+ 响应体（下行）」包装成 net.Conn。
//
// 与控制器侧 streamConn 同构（写串行化、超时语义一致），差别只是上行写到管道而非 ResponseWriter。
type clientStream struct {
	pw      *io.PipeWriter
	body    io.ReadCloser
	cli     *http.Client
	tr      *http.Transport
	remote  net.Addr
	local   net.Addr
	bulk    *Client // 超阈值的载荷走独立大负载流（见 WritePlainFrame）
	writeMu sync.Mutex

	mu            sync.Mutex
	closed        bool
	closeErr      error
	readDeadline  time.Time
	writeDeadline time.Time
}

func newClientStream(pw *io.PipeWriter, body io.ReadCloser, cli *http.Client, tr *http.Transport, remote, local net.Addr, bulk *Client) *clientStream {
	return &clientStream{pw: pw, body: body, cli: cli, tr: tr, remote: remote, local: local, bulk: bulk}
}

// WritePlainFrame 写一帧（满足 tcp.PlainFrameWriter）。
//
// **按大小自动分流**：超过 BulkThreshold 的载荷为**一次**传输单独开一条流
// （`POST /tss/v2/bulk`），不再占用控制流——否则一个 200MB 的帧会把心跳与指令
// 一起堵住整段传输时间。业务调用点完全无感（它们仍然只是"发一帧"）。
func (c *clientStream) WritePlainFrame(payload []byte) error {
	if c.bulk != nil && len(payload) > BulkThreshold {
		return c.bulk.SendBulk(context.Background(), payload)
	}
	frame, err := EncodeFrame(payload)
	if err != nil {
		return err
	}
	_, err = c.Write(frame)
	return err
}

func (c *clientStream) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	c.mu.Lock()
	if c.closed {
		err := c.closeErr
		c.mu.Unlock()
		if err == nil {
			err = net.ErrClosed
		}
		return 0, err
	}
	deadline := c.writeDeadline
	c.mu.Unlock()

	stop := c.armTimer(deadline)
	defer stop()
	n, err := c.pw.Write(p)
	if err != nil {
		if c.timedOut() {
			return n, errDeadline
		}
		return n, err
	}
	return n, nil
}

func (c *clientStream) Read(p []byte) (int, error) {
	c.mu.Lock()
	if c.closed {
		err := c.closeErr
		c.mu.Unlock()
		if err == nil {
			err = net.ErrClosed
		}
		return 0, err
	}
	deadline := c.readDeadline
	c.mu.Unlock()

	stop := c.armTimer(deadline)
	defer stop()
	n, err := c.body.Read(p)
	if err != nil {
		if c.timedOut() {
			return n, errDeadline
		}
		return n, err
	}
	return n, nil
}

func (c *clientStream) armTimer(deadline time.Time) func() {
	if deadline.IsZero() {
		return func() {}
	}
	d := time.Until(deadline)
	if d <= 0 {
		c.closeWith(errDeadline)
		return func() {}
	}
	t := time.AfterFunc(d, func() { c.closeWith(errDeadline) })
	return func() { t.Stop() }
}

func (c *clientStream) timedOut() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeErr == errDeadline
}

func (c *clientStream) Close() error {
	c.closeWith(net.ErrClosed)
	return nil
}

func (c *clientStream) closeWith(err error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.closeErr = err
	c.mu.Unlock()

	// 关闭管道让 HTTP/2 结束请求体，从而复位整条流；再关响应体与空闲连接。
	_ = c.pw.CloseWithError(err)
	_ = c.body.Close()
	if c.tr != nil {
		c.tr.CloseIdleConnections()
	}
}

func (c *clientStream) LocalAddr() net.Addr  { return c.local }
func (c *clientStream) RemoteAddr() net.Addr { return c.remote }

func (c *clientStream) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

func (c *clientStream) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.mu.Unlock()
	return nil
}

func (c *clientStream) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.writeDeadline = t
	c.mu.Unlock()
	return nil
}
