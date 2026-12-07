package tcpsec

// server.go —— v2 传输服务端：TLS 1.3 双向认证 + HTTP/2（2026-09-19 新增）
//
// ============================================================================
// 三条路由
// ============================================================================
//	POST /tss/v2/enroll   用注册令牌换证书（**不带**客户端证书，仅服务端认证 TLS）
//	POST /tss/v2/renew    用已有证书续签（带客户端证书，走双向认证）
//	POST /tss/v2/control  节点常驻双向控制流（带客户端证书，走双向认证）
//
// ============================================================================
// 双向认证的两个方向
// ============================================================================
//  1. 控制器验节点：TLS 层用内建 CA 校验客户端证书（ClientCAs），握手后再过
//     PKI.PeerIdentity（SAN 解析 + 吊销 + 有效期）。
//  2. 节点验控制器：服务端证书由同一 CA 签发（PKI.ServerCertificate），节点侧用 CA 做
//     RootCAs 完整校验（**不得** InsecureSkipVerify）——否则攻击者可冒充控制器。
//
// 为什么用 VerifyClientCertIfGiven 而不是 RequireAndVerifyClientCert：
//   /enroll 必须能被「还没有证书」的新节点访问，而 /control 与 /renew 必须要求证书。
//   一个监听端口下按路由区分，比开两个端口更简单；**per-route 强制**在 identity() 里做，
//   那里没有证书就直接 403。
//
// 为什么控制流走 HTTP/2 双向流而不是"服务端主动开流"：
//   HTTP/2 只允许客户端开流（服务端推送 PUSH_PROMISE 已被主流实现废弃）。所以采用
//   **节点开一条常驻双向流**（POST /control），控制器随时在这条流上写即可实现主动下发。
//   已实测验证（Go 服务端 ↔ Go/Node 客户端）：控制器主动推送可达、同流双向可用、
//   大流进行中控制流往返仍在毫秒级（无队头阻塞）。

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 路由
const (
	PathEnroll  = "/tss/v2/enroll"
	PathRenew   = "/tss/v2/renew"
	PathControl = "/tss/v2/control"
	// PathBulk 大负载专用流：客户端为**一次**大传输单独开一条流，写完即关。
	//
	// 为什么要独立流：控制流上一个大帧（如 200MB 审计包）会把心跳与指令一起堵住整段传输时间
	// （HTTP/2 是同一个 TCP 连接，帧虽然交错但接收侧要按序读完大帧才能拿到后面的控制消息——
	// 更关键的是应用层的写锁与读循环）。挪到独立流后，控制流完全不受影响。
	PathBulk = "/tss/v2/bulk"
	// PathDownlink 停泊下行流：节点连上后预开一条并**一直停在那里**，控制器用它推送大负载。
	//
	// 为什么需要"停泊"：HTTP/2 **只允许客户端开流**（服务端推送 PUSH_PROMISE 已被主流实现废弃），
	// 所以控制器无法主动为一次大下发开流。让节点预开一条等着，控制器随时往上写即可。
	// 帧自带长度前缀，因此一条下行流可承载**多次**传输，不需要每次重开。
	PathDownlink = "/tss/v2/downlink"
	// PathBlob 原始字节上传：请求体就是文件内容本身（**不分帧、不 base64、不 JSON 包装**），
	// 控制器边收边落盘。用于审计包这类大文件——原来走 JSON 里的 base64 字段，
	// 200MB 的包会让 GUI 与控制器各驻留数百 MB（base64 还多 33%）。
	PathBlob = "/tss/v2/blob"
	// PathProxy 双向原始字节代理流：路径携带 TaskIde，会话由 query sessionID 携带。
	PathProxy = "/tss/v2/proxy/"
)

// 分隔符：与 v1 保持一致的 7 段明文格式，业务层解析代码不用改。
const segmentSep = "<!|!>"

// uuidPattern 节点自报 UUID 的字符集约束。
// UUID 会进证书 SAN、内存表键、日志；不约束会引入注入类问题（换行/分隔符/超长）。
var uuidPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// enrollRateLimit 注册尝试频率上限（每分钟），用于钝化令牌爆破与 CSR 解析型 DoS。
// 令牌本身是 256 位随机，爆破不可行；这一层是纵深防御。
const enrollRateLimit = 60

// Logger 日志注入点。默认 no-op，便于单测不依赖控制器日志设施。
// langKey 一律传语言键（四端语言包同步要求，见 AGENTS.md），不内联展示文案。
type Logger interface {
	Info(langKey string, args ...any)
	Warn(langKey string, args ...any)
	Error(langKey string, args ...any)
}

type nopLogger struct{}

func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Warn(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

// nopDispatcher 空分发器（仅在"先建后注入"的测试场景下短暂使用）。
type nopDispatcher struct{}

func (nopDispatcher) InitConn(net.Conn)            {}
func (nopDispatcher) HandleFrame(net.Conn, []byte) {}
func (nopDispatcher) OnDisconnect(net.Conn)        {}

// Dispatcher 由控制器 tcp 层实现，把 v2 帧接进**既有业务分发**（不改业务代码）。
type Dispatcher interface {
	// InitConn 连接建立时的登记（v1 里是 TcpNet[conn] 的初始化）
	InitConn(conn net.Conn)
	// HandleFrame 处理一帧（v1 里是 TcpServerReceivedData）
	HandleFrame(conn net.Conn, payload []byte)
	// OnDisconnect 连接结束清理（v1 里是 OnClientDisconnect）
	OnDisconnect(conn net.Conn)
}

// BlobMeta 原始字节上传的元信息（放在 query 参数里，请求体只放文件字节）。
type BlobMeta struct {
	Role        string // 上传方角色（证书身份）
	UUID        string // 上传方 UUID
	Kind        string // 业务类型，如 codeaudit
	TaskIde     string
	FileName    string
	Description string
}

// BlobHandler 原始字节上传的业务处理（由控制器注入）：**必须流式消费 r**，
// 不得 io.ReadAll——否则又变成"整包进内存"，这条路由就白做了。
type BlobHandler func(meta BlobMeta, r io.Reader) error

// ProxyMeta 描述一条双向原始字节代理流。
type ProxyMeta struct {
	Role      string
	UUID      string
	TaskIde   string
	SessionID string
}

// ProxyHandler 接收一条已通过 mTLS 身份校验的双向原始字节流。
type ProxyHandler func(meta ProxyMeta, conn net.Conn)

// Hooks 传输层事件回调（可选）。共享模块因此不必知道控制器把节点记到哪张表。
type Hooks interface {
	// OnEnroll 注册成功（证书已签发）
	OnEnroll(uuid, role, pubKeyFP, certSerial, certNotAfter, remoteAddr, version string)
	// OnConnect 控制流建立
	OnConnect(uuid, role string)
	// OnDisconnect 控制流断开
	OnDisconnect(uuid, role string)
	// OnRevoke 节点被吊销
	OnRevoke(uuid string)
}

type nopHooks struct{}

func (nopHooks) OnEnroll(string, string, string, string, string, string, string) {}
func (nopHooks) OnConnect(string, string)                                        {}
func (nopHooks) OnDisconnect(string, string)                                     {}
func (nopHooks) OnRevoke(string)                                                 {}

// Config v2 服务端配置。
type Config struct {
	// ListenAddr 监听地址，如 "0.0.0.0:8813"
	ListenAddr string
	// PKIDir CA/服务端证书/吊销名单/注册令牌的存放目录（建议 CtlConfig/pki）
	PKIDir string
	// ServerNames 预置到控制器服务端证书 SAN 的地址（DNS 名或 IP）。
	//
	// **通常留空即可**：节点/GUI 首次注册时走"令牌证明 + InsecureSkipVerify"，
	// 服务端能从注册请求的 Host 得知客户端实际连接用的地址（公网/NAT IP、域名），
	// 校验令牌通过后自动把该地址加入 SAN 并重签服务端证书（CA 不变，已签发节点证书
	// 不受影响）。这里只用于**预置**（例如希望证书在首个节点注册前就覆盖某域名）或
	// 运维手工修正；自动学习到的地址也会回写到这里以便重启后保持。
	ServerNames []string
	// OnServerNameLearned 自动学习到新的服务端证书 SAN 时回调（控制器持久化到
	// CtlConfig.yaml 的 ctl.TcpSec.ServerNames）。nil=只更新内存证书，不持久化。
	OnServerNameLearned func(host string)
	// NodeCertTTL 节点证书有效期，0 用 DefaultNodeCertTTL
	NodeCertTTL time.Duration
	// Log 日志注入点，nil 用 no-op
	Log Logger
	// Hooks 传输层事件回调，nil 用 no-op
	Hooks Hooks
	// OnBlob 原始字节上传处理；nil 时该路由返回 501（未启用）
	OnBlob BlobHandler
	// OnProxy 在 mTLS 身份校验后接收双向原始代理流。
	OnProxy ProxyHandler

	// AllowSourceIPs 来源 IP 白名单（精确 IP 或 CIDR）。**空 = 放行所有**（与 v1 语义一致）。
	//
	// 为什么 v2 必须有这道闸：v1 在 Accept 后就校验（`tcp/TcpServer.go` 的 `IsIPAllowed`），
	// 而 v2 最初只有 mTLS —— 等于从 v1 迁到 v2 在"网络层限制"上是**退步**。
	// 开放注册窗口尤其需要它：窗口期即便口令外泄，也要能靠网段把范围收住。
	AllowSourceIPs []string
}

// Server v2 传输服务端。
type Server struct {
	cfg    Config
	pki    *PKI
	tokens *TokenStore
	disp   Dispatcher
	log    Logger
	hooks  Hooks

	// nameMu 串行化"自动学习服务端证书 SAN"：并发注册可能同时发现新地址，
	// 每次都要基于最新列表重签，否则后一次会覆盖前一次刚学到的名字。
	nameMu              sync.Mutex
	onServerNameLearned func(host string)

	srv *http.Server
	ln  net.Listener

	rlMu     sync.Mutex
	rlWindow time.Time
	rlCount  int

	// 活跃控制流登记：UUID → 连接。用于**吊销后立即踢下线**——
	// 只在连接建立时校验吊销是不够的：被吊销的节点只要不断线就能一直用下去。
	connMu sync.Mutex
	conns  map[string]net.Conn

	// 同身份冲突（同 UUID 从不同来源 IP 接入被拒）的待确认记录，见 identity_conflict.go。
	// 供 GUI 展示"该身份正从新地址尝试接入"并由人确认接管。
	conflictMu sync.Mutex
	conflicts  map[string]IdentityConflict

	// 原始字节上传处理（控制器注入）
	onBlob BlobHandler

	// 来源 IP 白名单（空 = 放行所有；见 Config.AllowSourceIPs）
	allowIPs []string

	// 开放注册窗口状态（仅内存，见 enrollwindow.go）
	win enrollWindow

	// 停泊下行流登记：UUID → 下行连接（节点预开、长期挂着）
	dlMu      sync.Mutex
	downlinks map[string]net.Conn

	// 双向原始代理流：UUID → sessionID → 连接；与控制流完全隔离。
	proxyMu sync.Mutex
	proxies map[string]map[string]net.Conn
}

// NewServer 初始化 PKI 与令牌存储并构造服务端（不监听）。
func NewServer(cfg Config, disp Dispatcher) (*Server, error) {
	if strings.TrimSpace(cfg.ListenAddr) == "" {
		return nil, errors.New("v2 监听地址不能为空")
	}
	if disp == nil {
		// 允许先建服务端、再用 SetDispatcher 注入（测试辅助程序需要它来查停泊下行流）；
		// 生产路径始终直接传入分发器。
		disp = nopDispatcher{}
	}
	log := cfg.Log
	if log == nil {
		log = nopLogger{}
	}
	pki, err := LoadOrCreatePKI(cfg.PKIDir, cfg.ServerNames)
	if err != nil {
		return nil, err
	}
	tokens, err := LoadOrCreateTokenStore(cfg.PKIDir)
	if err != nil {
		return nil, err
	}
	if cfg.NodeCertTTL <= 0 {
		cfg.NodeCertTTL = DefaultNodeCertTTL
	}
	hooks := cfg.Hooks
	if hooks == nil {
		hooks = nopHooks{}
	}
	return &Server{cfg: cfg, pki: pki, tokens: tokens, disp: disp, log: log, hooks: hooks, onBlob: cfg.OnBlob,
		onServerNameLearned: cfg.OnServerNameLearned,
		conns:               map[string]net.Conn{}, downlinks: map[string]net.Conn{}, proxies: map[string]map[string]net.Conn{},
		conflicts: map[string]IdentityConflict{},
		allowIPs:  cfg.AllowSourceIPs}, nil
}

// SetDispatcher 替换分发器（仅供测试辅助程序"先建服务端、再注入依赖"使用）。
func (s *Server) SetDispatcher(d Dispatcher) {
	if d != nil {
		s.disp = d
	}
}

// PKI 暴露给调用方（GUI 侧展示 CA 指纹、吊销节点等）。
func (s *Server) PKI() *PKI { return s.pki }

// Tokens 暴露注册令牌存储（GUI 侧创建/查看/吊销令牌）。
func (s *Server) Tokens() *TokenStore { return s.tokens }

// Addr 实际监听地址（Start 之后可用，端口传 0 时用于取随机端口）。
func (s *Server) Addr() string {
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// tlsConfig 构造监听用的 TLS 配置。
func (s *Server) tlsConfig() *tls.Config {
	return &tls.Config{
		// 用 GetCertificate 而不是固定 Certificates：首次注册会自动学习节点的连接地址
		// 并重签服务端证书，后续握手必须立即拿到新证书（旧连接不受影响）。
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			cert := s.pki.ServerCertificate()
			if len(cert.Certificate) == 0 {
				return nil, errors.New("控制器服务端证书尚未就绪")
			}
			return &cert, nil
		},
		// 客户端**给了**证书就必须能验通（否则握手直接失败）；
		// 没给证书也允许握手，由各路由自行决定是否接受（只有 /enroll 接受）。
		ClientAuth: tls.VerifyClientCertIfGiven,
		ClientCAs:  s.pki.CAPool(),
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{"h2"},
	}
}

// Start 开始监听并阻塞服务。
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		s.log.Error("Ctl.TcpSec-01", s.cfg.ListenAddr, err)
		return err
	}
	return s.Serve(ln)
}

// Serve 在给定监听器上服务（单测传随机端口用）。
func (s *Server) Serve(ln net.Listener) error {
	s.ln = ln
	mux := http.NewServeMux()
	mux.HandleFunc(PathEnroll, s.handleEnroll)
	mux.HandleFunc(PathRenew, s.handleRenew)
	mux.HandleFunc(PathControl, s.handleControl)
	mux.HandleFunc(PathBulk, s.handleBulk)
	mux.HandleFunc(PathDownlink, s.handleDownlink)
	mux.HandleFunc(PathBlob, s.handleBlob)
	mux.HandleFunc(PathProxy, s.handleProxy)

	// 来源 IP 白名单做成**中间件**（而不是每个 handler 各写一次）：
	// 一处覆盖全部现有与将来新增的路由，也不会出现"新加路由忘了校验"的漏洞。
	// 语义与 v1 的 `tcp.IsIPAllowed` 一致（空列表放行所有）。
	var handler http.Handler = mux
	if len(s.allowIPs) > 0 {
		inner := mux
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isIPAllowed(r.RemoteAddr, s.allowIPs) {
				s.logAllowlistReject(r)
				// **可区分的拒绝**：返回带标记的 403，客户端据此给出"去白名单里加地址"的指引，
				// 而不是笼统的 403（用户看到 403 根本不知道是 IP 问题还是令牌问题）。
				http.Error(w, "ip_not_allowed", http.StatusForbidden)
				return
			}
			inner.ServeHTTP(w, r)
		})
	}

	s.srv = &http.Server{
		Handler:   handler,
		TLSConfig: s.tlsConfig(),
		// 只设头部读超时：控制流是**长连接且长期空闲**，
		// 一旦设 ReadTimeout/WriteTimeout，空闲的心跳间隔会把健康连接掐断。
		ReadHeaderTimeout: 10 * time.Second,
		// 握手失败（伪造证书、非本 CA 的客户端证书、探测）交给统一日志，
		// 而不是默认 logger 直写 stderr —— 后者绕过语言包，且运维看不到。
		ErrorLog: log.New(&handshakeLogWriter{s: s}, "", 0),
	}
	s.log.Info("Ctl.TcpSec-02", ln.Addr().String())
	return s.srv.ServeTLS(ln, "", "")
}

// maxLearnedServerNames 自动学习的 SAN 上限（防止异常 Host 把证书撑爆）。
const maxLearnedServerNames = 64

// AddServerName 把节点实际连接用的 Host 追加到服务端证书 SAN 并立即重签。
//
// 只在**注册令牌校验通过且证书签发成功**后调用（见 handleEnroll），因此 Host 来自
// 合法注册方；仍做严格语法校验并限制数量，避免证书被任意字符串污染。
// 返回 added=true 表示确实是新地址（调用方据此持久化与记日志）。
func (s *Server) AddServerName(host string) (added bool, err error) {
	name, ok := normalizeLearnedServerName(host)
	if !ok {
		return false, nil
	}
	s.nameMu.Lock()
	defer s.nameMu.Unlock()
	for _, n := range s.cfg.ServerNames {
		if strings.EqualFold(strings.TrimSpace(n), name) {
			return false, nil
		}
	}
	if len(s.cfg.ServerNames) >= maxLearnedServerNames {
		return false, fmt.Errorf("服务端证书 SAN 已达上限 %d，忽略新地址 %s", maxLearnedServerNames, name)
	}
	merged := append(append([]string(nil), s.cfg.ServerNames...), name)
	if err := s.pki.EnsureServerNames(merged); err != nil {
		return false, err
	}
	s.cfg.ServerNames = merged
	return true, nil
}

// normalizeLearnedServerName 校验并规范化注册请求里的 Host。
//
// 接受 IP（去端口/方括号）与合法 DNS 名（小写、去尾点、仅字母数字连字符）；
// 拒绝空值、localhost、回环、通配符、URL/路径字符、超长/非法标签。
func normalizeLearnedServerName(host string) (string, bool) {
	host = strings.TrimSpace(host)
	if host == "" || strings.Contains(host, "://") || strings.ContainsAny(host, "/\\?#") {
		return "", false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() {
			return "", false
		}
		return ip.String(), true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || host == "localhost" || len(host) > 253 {
		return "", false
	}
	if strings.ContainsAny(host, " /\\@:#?*,") {
		return "", false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return "", false
		}
	}
	return host, true
}

// Shutdown 优雅关闭。
func (s *Server) Shutdown() error {
	if s.srv == nil {
		return nil
	}
	// 关闭所有代理流，确保 Shutdown 也能解除业务侧阻塞。
	s.CloseAllProxies()
	return s.srv.Close()
}

// CloseAllProxies closes every registered proxy stream.
func (s *Server) CloseAllProxies() int {
	s.proxyMu.Lock()
	all := make([]net.Conn, 0)
	for uuid, m := range s.proxies {
		for session, conn := range m {
			all = append(all, conn)
			delete(m, session)
		}
		delete(s.proxies, uuid)
	}
	s.proxyMu.Unlock()
	for _, conn := range all {
		_ = conn.Close()
	}
	return len(all)
}

// logAllowlistReject 记录"来源 IP 不在白名单"的拒绝。
//
// 免口令窗口期的**注册**请求单独记一条（2026-11-10）：这时用户最容易误解——
// "我已经开了 -reg / 免口令窗口，怎么还注册不上？"必须在日志里直接说"窗口不绕过白名单"，
// 否则他只能看到节点侧一句注册失败，根本不知道问题出在白名单上。
func (s *Server) logAllowlistReject(r *http.Request) {
	if r.URL.Path == PathEnroll && s.PasswordlessEnrollOpen() {
		s.log.Warn("Ctl.TcpSec-116", r.RemoteAddr, len(s.allowIPs))
		return
	}
	s.log.Warn("Ctl.TcpSec-64", r.RemoteAddr)
}

// isIPAllowed 来源 IP 白名单校验（语义与 v1 的 `tcp.IsIPAllowed` 完全一致：
// 空列表放行所有、支持精确 IP 与 CIDR、解析失败即拒绝）。
func isIPAllowed(remoteAddr string, allowIPs []string) bool {
	if len(allowIPs) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, allow := range allowIPs {
		allow = strings.TrimSpace(allow)
		if allow == "" {
			continue
		}
		if strings.Contains(allow, "/") {
			if _, cidr, cerr := net.ParseCIDR(allow); cerr == nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		if net.ParseIP(allow).Equal(ip) {
			return true
		}
	}
	return false
}

// ---------------- 路由：注册 ----------------

type enrollRequest struct {
	Token string `json:"token"`
	Role  string `json:"role"`
	UUID  string `json:"uuid"`
	CSR   string `json:"csr"`   // base64(StdEncoding) 的 PKCS#10 DER（Go 客户端）
	Nonce string `json:"nonce"` // base64 的节点随机数：令牌挑战-应答用（防首连中间人冒充控制器）
	// PubKey/Pop 是**给无法生成 CSR 的客户端**（GUI/Node：Node 的 crypto 不支持 PKCS#10）准备的等价路径：
	// PubKey = base64 SPKI DER，Pop = base64(Ed25519 签名("tss-pop-v1" || nonce))，
	// 用私钥对 nonce 签名即"持有证明"，作用等同于 CSR 的 CheckSignature（防止把别人的公钥塞进来）。
	PubKey string `json:"pubKey"`
	Pop    string `json:"pop"`
	// Version 节点版本，仅记录
	Version string `json:"version"`
}

type enrollResponse struct {
	Cert     string `json:"cert"`  // PEM
	CA       string `json:"ca"`    // PEM，供节点做 RootCAs
	Proof    string `json:"proof"` // base64(HMAC(ProofKey, nonce))：向节点证明本机持有该令牌
	NotAfter string `json:"notAfter"`
	Role     string `json:"role"`
	UUID     string `json:"uuid"`
	// Passwordless 本次为"免注册口令"放行（窗口期、无令牌参与）：Proof 必然为空。
	// 客户端据此跳过挑战-应答校验，但**必须**比对它与自己是否一致（防止被降级）。
	Passwordless bool `json:"passwordless,omitempty"`
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.allowEnrollAttempt() {
		s.log.Warn("Ctl.TcpSec-03", r.RemoteAddr)
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	var req enrollRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		s.log.Warn("Ctl.TcpSec-04", r.RemoteAddr, err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !ValidRole(req.Role) {
		s.log.Warn("Ctl.TcpSec-05", r.RemoteAddr, req.Role)
		http.Error(w, "invalid role", http.StatusForbidden)
		return
	}
	if !uuidPattern.MatchString(req.UUID) {
		s.log.Warn("Ctl.TcpSec-06", r.RemoteAddr, req.UUID)
		http.Error(w, "invalid uuid", http.StatusForbidden)
		return
	}
	// 已吊销的节点不得凭令牌"重新注册"回来，否则吊销形同虚设。
	if s.pki.IsRevoked(req.UUID) {
		s.log.Warn("Ctl.TcpSec-07", req.UUID)
		http.Error(w, "revoked", http.StatusForbidden)
		return
	}
	tok, err := s.tokens.Validate(req.Token, req.Role)
	// 免注册口令放行（2026-11-10）：只有"口令校验失败 **且** 窗口正处于免口令模式"才走到这里。
	// 注意这里没有挑战-应答的余地——节点手里没有口令，就没有 ProofKey 可复算，只能盲信任
	// 递证书的这端。所以窗口固定 10 分钟、白名单非空时仍由中间件拦截、并且每次都告警。
	passwordless := false
	if err != nil {
		if s.PasswordlessEnrollOpen() {
			passwordless = true
			s.log.Warn("Ctl.TcpSec-110", req.Role, req.UUID, r.RemoteAddr)
		} else {
			s.log.Warn("Ctl.TcpSec-08", r.RemoteAddr, req.UUID, err)
			http.Error(w, "invalid token", http.StatusForbidden)
			return
		}
	}
	// 挑战-应答：节点首启还没有 CA，靠这条证明确认"对面确实持有该令牌"（= 真控制器），
	// 否则首连中间人可以塞给它一张自己的证书与 CA，让节点永久信任攻击者。
	nonce, err := base64.StdEncoding.DecodeString(req.Nonce)
	if err != nil || len(nonce) < 16 {
		s.log.Warn("Ctl.TcpSec-23", r.RemoteAddr, req.UUID)
		http.Error(w, "invalid nonce", http.StatusBadRequest)
		return
	}
	var proof []byte
	if !passwordless {
		proof = tok.Proof(nonce)
		if len(proof) == 0 {
			s.log.Error("Ctl.TcpSec-24", tok.ID)
			http.Error(w, "token has no proof key", http.StatusInternalServerError)
			return
		}
	}
	// 两条等价路径：CSR（Go 客户端）或 裸公钥 + 持有证明（Node/GUI）
	pub, err := parseEnrollPublicKey(req, nonce)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-09", r.RemoteAddr, err)
		http.Error(w, "bad csr or public key", http.StatusBadRequest)
		return
	}
	certPEM, notAfter, err := s.pki.IssueForPublicKey(pub, req.Role, req.UUID, s.cfg.NodeCertTTL)
	if err != nil {
		s.log.Error("Ctl.TcpSec-10", req.UUID, err)
		http.Error(w, "issue failed", http.StatusInternalServerError)
		return
	}
	// 自动学习节点实际连接用的地址（2026-11-04）：首次注册用"令牌证明 + 跳过服务端证书
	// 校验"到达这里，r.Host 就是节点/GUI 真实连接的 IP:端口或域名。令牌已校验通过且证书
	// 已签发，此时把该 Host 加入服务端证书 SAN 并立即重签；节点**下一次**正式连接
	// （完整 mTLS 校验）就能通过主机名校验，运维无需手工配置 ctl.TcpSec.ServerNames。
	if name, ok := normalizeLearnedServerName(r.Host); ok {
		if added, lerr := s.AddServerName(name); lerr != nil {
			s.log.Warn("Ctl.TcpSec-104", name, lerr)
		} else if added {
			s.log.Info("Ctl.TcpSec-105", name)
			if s.onServerNameLearned != nil {
				s.onServerNameLearned(name)
			}
		}
	}
	tokenID := ""
	if tok != nil {
		tokenID = tok.ID
	}
	if passwordless {
		// 免口令注册没有令牌可计数
		tokenID = "免口令窗口"
	} else if err := s.tokens.Consume(tok.ID); err != nil {
		// 签发已成功、计数落盘失败：不影响节点使用，但必须记录（否则次数上限会失准）
		s.log.Error("Ctl.TcpSec-11", tok.ID, err)
	}
	s.hooks.OnEnroll(req.UUID, req.Role, certFingerprint(certPEM), certSerialOf(certPEM),
		notAfter.Format(time.RFC3339), r.RemoteAddr, req.Version)
	s.log.Info("Ctl.TcpSec-12", req.Role, req.UUID, r.RemoteAddr, tokenID)
	writeJSON(w, enrollResponse{
		Cert:     string(certPEM),
		CA:       string(s.pki.CACertPEM()),
		Proof:    base64.StdEncoding.EncodeToString(proof),
		NotAfter: notAfter.Format(time.RFC3339),
		Role:     req.Role,
		UUID:     req.UUID,
		// Passwordless 告诉客户端"这次没有令牌参与，别等证明"。
		// 客户端必须校验它是否与自己的期望一致（发过令牌却收到 true = 有人在降级，直接拒绝）。
		Passwordless: passwordless,
	})
}

// ---------------- 路由：续签 ----------------

type renewRequest struct {
	CSR    string `json:"csr"`    // Go 客户端
	PubKey string `json:"pubKey"` // Node/GUI 客户端（无 PKCS#10 能力）
	Pop    string `json:"pop"`
	Nonce  string `json:"nonce"`
}

func (s *Server) handleRenew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// 续签走双向认证：身份完全来自现有证书，**不需要**令牌。
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-13", r.RemoteAddr, err)
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	var req renewRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	nonce, err := base64.StdEncoding.DecodeString(req.Nonce)
	if err != nil || len(nonce) < 16 {
		http.Error(w, "invalid nonce", http.StatusBadRequest)
		return
	}
	pub, err := parseEnrollPublicKey(enrollRequest{CSR: req.CSR, PubKey: req.PubKey, Pop: req.Pop}, nonce)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-14", uuid, err)
		http.Error(w, "bad csr or public key", http.StatusBadRequest)
		return
	}
	certPEM, notAfter, err := s.pki.IssueForPublicKey(pub, role, uuid, s.cfg.NodeCertTTL)
	if err != nil {
		s.log.Error("Ctl.TcpSec-14", uuid, err)
		http.Error(w, "issue failed", http.StatusInternalServerError)
		return
	}
	s.log.Info("Ctl.TcpSec-15", role, uuid, notAfter.Format(time.RFC3339))
	writeJSON(w, enrollResponse{
		Cert:     string(certPEM),
		CA:       string(s.pki.CACertPEM()),
		NotAfter: notAfter.Format(time.RFC3339),
		Role:     role,
		UUID:     uuid,
	})
}

// ---------------- 路由：控制流 ----------------

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-16", r.RemoteAddr, err)
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	// 立刻回 200 并 flush：让节点知道控制流已就绪（否则它只能等第一个下行帧）
	// 同 UUID 多机器冲突检测（2026-09-19）：整份目录拷贝会让两台机器持有同一身份，
	// 原来的"后连上的静默覆盖前一个"会导致两台机器互顶、任务乱派且无人报错。
	// **必须在写状态码之前**判定——否则 200 已经发出去，再 http.Error 就无效了
	// （真机测试踩到：客户端会以为自己连上了）。见 identity_conflict.go。
	if oldAddr, rejected := s.registerConnStrict(uuid, r.RemoteAddr, nil); rejected {
		s.log.Warn("Ctl.TcpSec-75", role, uuid, r.RemoteAddr, oldAddr)
		// 记下这次冲突：GUI 上显示"该身份正从新地址尝试接入"，由人点「允许切换」
		// 踢掉旧连接（换机器是合法场景，但不该由控制器静默替用户决定）。
		s.noteIdentityConflict(role, uuid, oldAddr, r.RemoteAddr)
		s.log.Warn("Ctl.TcpSec-111", role, uuid, oldAddr, r.RemoteAddr)
		http.Error(w, DuplicateIdentityMarker, http.StatusConflict)
		return
	}
	// 登记成功说明冲突已自行消解（旧连接释放了）→ 清掉待确认记录，避免 GUI 上残留一条
	// "正在等待"却是假警报。
	s.ClearIdentityConflict(uuid)

	// 立刻回 200 并 flush：让节点知道控制流已就绪（否则它只能等第一个下行帧）
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	remote := parseAddr(r.RemoteAddr)
	local := parseAddr(r.Host)
	conn := newStreamConn(w, flusher, r.Body, remote, local)
	// 补上真实连接对象（判定时还没有 conn，先按 uuid 占位登记，避免并发新连接绕过判定）
	s.connMu.Lock()
	s.conns[uuid] = conn
	s.connMu.Unlock()

	s.disp.InitConn(conn)
	s.hooks.OnConnect(uuid, role)
	s.log.Info("Ctl.TcpSec-17", role, uuid, r.RemoteAddr)
	defer func() {
		conn.Close()
		s.untrackConn(uuid, conn)
		s.disp.OnDisconnect(conn)
		s.hooks.OnDisconnect(uuid, role)
		s.log.Info("Ctl.TcpSec-18", role, uuid)
	}()

	for {
		payload, err := readFrame(conn)
		if err != nil {
			if !isBenignStreamEnd(err) {
				s.log.Warn("Ctl.TcpSec-19", uuid, err)
			}
			return
		}
		// ① 用证书身份覆盖帧内自报的 UUID/Source（v1 完全采信自报值，是身份冒用的根源）
		stamped, err := stampIdentity(payload, role, uuid)
		if err != nil {
			s.log.Warn("Ctl.TcpSec-20", uuid, err)
			continue
		}
		// ② 通道级授权：证书只回答"你是谁"，这里回答"你能发什么"
		channel := channelOf(stamped)
		if !ChannelAllowed(role, channel) {
			s.log.Warn("Ctl.TcpSec-21", role, uuid, channel, command2Of(stamped))
			continue
		}
		s.disp.HandleFrame(conn, stamped)
	}
}

// ---------------- 路由：大负载流 ----------------

// handleBulk 处理**一次**大负载传输：客户端为一个大帧单独开一条流，写完即关。
//
// 与 /control 的差别：
//   - 不登记为节点的控制连接（它是短命的）；
//   - 业务分发时仍用**该节点的控制连接**作为 conn（业务层把 conn 当身份句柄，回包也要走控制流）；
//   - 读到的每一帧都走与 /control 相同的「身份戳记 + 通道授权」。
func (s *Server) handleBulk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-16", r.RemoteAddr, err)
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	conn := newStreamConn(w, flusher, r.Body, parseAddr(r.RemoteAddr), parseAddr(r.Host))
	defer conn.Close()

	// 业务层把 conn 当身份句柄与回包目标：大负载流上收到的帧要用**控制连接**分派，
	// 否则回包会写进这条一次性流（客户端根本不读它）。
	dispatchConn := s.controlConnOf(uuid)
	if dispatchConn == nil {
		s.log.Warn("Ctl.TcpSec-52", uuid)
		dispatchConn = conn
	}

	for {
		payload, err := readFrame(conn)
		if err != nil {
			if !isBenignStreamEnd(err) {
				s.log.Warn("Ctl.TcpSec-19", uuid, err)
			}
			return
		}
		stamped, err := stampIdentity(payload, role, uuid)
		if err != nil {
			s.log.Warn("Ctl.TcpSec-20", uuid, err)
			continue
		}
		channel := channelOf(stamped)
		if !ChannelAllowed(role, channel) {
			s.log.Warn("Ctl.TcpSec-21", role, uuid, channel, command2Of(stamped))
			continue
		}
		s.log.Info("Ctl.TcpSec-53", role, uuid, channel, len(payload))
		s.disp.HandleFrame(dispatchConn, stamped)
	}
}

// handleProxy 提供独立的双向原始字节流，不使用帧或 JSON 包装。
func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.cfg.OnProxy == nil {
		http.Error(w, "proxy disabled", http.StatusNotImplemented)
		return
	}
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	taskIde, ok := strings.CutPrefix(r.URL.Path, PathProxy)
	if !ok || taskIde == "" || len(taskIde) > 128 {
		http.Error(w, "invalid task", http.StatusBadRequest)
		return
	}
	sessionID := r.URL.Query().Get("sessionID")
	if sessionID == "" || len(sessionID) > 128 {
		http.Error(w, "invalid session", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	conn := newStreamConn(w, flusher, r.Body, parseAddr(r.RemoteAddr), parseAddr(r.Host))
	if !s.registerProxy(uuid, sessionID, conn) {
		conn.Close()
		http.Error(w, "proxy session already exists", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	defer func() {
		s.untrackProxy(uuid, sessionID, conn)
		_ = conn.Close()
	}()
	go s.cfg.OnProxy(ProxyMeta{Role: role, UUID: uuid, TaskIde: taskIde, SessionID: sessionID}, conn)
	<-r.Context().Done()
}

func (s *Server) registerProxy(uuid, session string, conn net.Conn) bool {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if s.proxies[uuid] == nil {
		s.proxies[uuid] = map[string]net.Conn{}
	}
	if _, exists := s.proxies[uuid][session]; exists {
		return false
	}
	s.proxies[uuid][session] = conn
	return true
}

func (s *Server) untrackProxy(uuid, session string, conn net.Conn) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if m := s.proxies[uuid]; m != nil && m[session] == conn {
		delete(m, session)
		if len(m) == 0 {
			delete(s.proxies, uuid)
		}
	}
}

// CloseProxy closes one registered proxy stream. It is idempotent.
func (s *Server) CloseProxy(uuid, sessionID string) bool {
	s.proxyMu.Lock()
	m := s.proxies[uuid]
	conn, ok := m[sessionID]
	if ok {
		delete(m, sessionID)
		if len(m) == 0 {
			delete(s.proxies, uuid)
		}
	}
	s.proxyMu.Unlock()
	if ok {
		_ = conn.Close()
	}
	return ok
}

// CloseProxiesForUUID closes all proxy streams owned by uuid.
func (s *Server) CloseProxiesForUUID(uuid string) int {
	s.proxyMu.Lock()
	m := s.proxies[uuid]
	delete(s.proxies, uuid)
	conns := make([]net.Conn, 0, len(m))
	for _, conn := range m {
		conns = append(conns, conn)
	}
	s.proxyMu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
	return len(conns)
}

// handleBlob 接收原始文件字节（请求体即文件内容）并交给注入的处理函数流式落盘。
//
// 与其它路由的差别：**没有帧格式**——请求体就是裸字节，因此也不做身份戳记与通道授权；
// 授权按角色做（默认只允许 GUI 上传），并限制 Kind（避免这条路由被当成通用写盘入口）。
func (s *Server) handleBlob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.onBlob == nil {
		http.Error(w, "blob upload disabled", http.StatusNotImplemented)
		return
	}
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-16", r.RemoteAddr, err)
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	// 只允许 GUI 角色：这条路由是"写盘入口"，权限面必须收窄
	if role != RoleGUI {
		s.log.Warn("Ctl.TcpSec-60", role, uuid)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	meta := BlobMeta{
		Role:        role,
		UUID:        uuid,
		Kind:        q.Get("kind"),
		TaskIde:     q.Get("task"),
		FileName:    q.Get("name"),
		Description: q.Get("desc"),
	}
	if meta.Kind != BlobKindCodeAudit {
		s.log.Warn("Ctl.TcpSec-61", uuid, meta.Kind)
		http.Error(w, "unsupported kind", http.StatusBadRequest)
		return
	}
	if err := s.onBlob(meta, r.Body); err != nil {
		s.log.Warn("Ctl.TcpSec-62", uuid, meta.FileName, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.log.Info("Ctl.TcpSec-63", uuid, meta.TaskIde, meta.FileName)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// BlobKindCodeAudit 代码审计包（当前唯一支持的原始上传类型）。
const BlobKindCodeAudit = "codeaudit"

// ---------------- 路由：停泊下行流 ----------------

// handleDownlink 节点预开的下行流：登记后**一直挂着**，等控制器往上写大负载。
//
// 与 /control 的差别：这条流是**单向（控制器→节点）**的，节点不往上发业务数据；
// 它也不参与身份分派（帧的接收方是节点，不是控制器）。
func (s *Server) handleDownlink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	role, uuid, err := s.peerIdentity(r)
	if err != nil {
		s.log.Warn("Ctl.TcpSec-16", r.RemoteAddr, err)
		http.Error(w, "unauthorized", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	conn := newStreamConn(w, flusher, r.Body, parseAddr(r.RemoteAddr), parseAddr(r.Host))
	s.trackDownlink(uuid, conn)
	s.log.Info("Ctl.TcpSec-54", role, uuid)
	defer func() {
		s.untrackDownlink(uuid, conn)
		conn.Close()
		s.log.Info("Ctl.TcpSec-55", role, uuid)
	}()

	// 挂住不返回：handler 一旦返回，这条流就被关闭，控制器就没法再往下写了。
	// 节点侧关闭请求体（或断开）时 r.Body 读到 EOF，据此退出。
	_, _ = io.Copy(io.Discard, r.Body)
}

func (s *Server) trackDownlink(uuid string, conn net.Conn) {
	s.dlMu.Lock()
	s.downlinks[uuid] = conn
	s.dlMu.Unlock()
}

func (s *Server) untrackDownlink(uuid string, conn net.Conn) {
	s.dlMu.Lock()
	if cur, ok := s.downlinks[uuid]; ok && cur == conn {
		delete(s.downlinks, uuid)
	}
	s.dlMu.Unlock()
}

// DownlinkFor 取该**控制连接**对应节点的停泊下行流；没有则返回 nil（调用方回落到控制流）。
func (s *Server) DownlinkFor(controlConn net.Conn) net.Conn {
	uuid := s.uuidOfControl(controlConn)
	if uuid == "" {
		return nil
	}
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	return s.downlinks[uuid]
}

func (s *Server) uuidOfControl(controlConn net.Conn) string {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	for uuid, c := range s.conns {
		if c == controlConn {
			return uuid
		}
	}
	return ""
}

// HasDownlink 该节点是否已开停泊下行流（供调用方判断能力）。
func (s *Server) HasDownlink(uuid string) bool {
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	_, ok := s.downlinks[uuid]
	return ok
}

// controlConnOf 取该节点的控制连接（大负载流的帧要借它做身份与回包目标）。
func (s *Server) controlConnOf(uuid string) net.Conn {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	return s.conns[uuid]
}

// ---------------- 内部工具 ----------------

// readFrame 读一帧（含解压）——实现收拢在 frame.go，四端共用同一口径。
func readFrame(r io.Reader) ([]byte, error) { return ReadFrame(r) }

// peerIdentity 取出并校验客户端身份。没有客户端证书、或证书不合规一律拒绝。
func (s *Server) peerIdentity(r *http.Request) (role, uuid string, err error) {
	if r.TLS == nil {
		return "", "", errors.New("非 TLS 连接")
	}
	// VerifiedChains 非空 = TLS 层已用内建 CA 验通客户端证书。
	// 用 VerifiedChains 而不是 PeerCertificates，是为了避免"拿到未经验证的证书"。
	if len(r.TLS.VerifiedChains) == 0 || len(r.TLS.VerifiedChains[0]) == 0 {
		return "", "", errors.New("客户端未提供有效证书（双向认证失败）")
	}
	return s.pki.PeerIdentity(r.TLS.VerifiedChains[0])
}

func (s *Server) allowEnrollAttempt() bool {
	now := time.Now()
	s.rlMu.Lock()
	defer s.rlMu.Unlock()
	if now.Sub(s.rlWindow) > time.Minute {
		s.rlWindow = now
		s.rlCount = 0
	}
	s.rlCount++
	return s.rlCount <= enrollRateLimit
}

// stampIdentity 用证书身份覆盖帧内自报的 UUID（第 0 段）与 Source（第 5 段）。
//
// 这是 v2 的核心安全改进之一：v1 下扫描节点自报 Source="1"（错的），
// 且任何人都能自报成别人的 UUID；v2 一律以证书为准。
func stampIdentity(payload []byte, role, uuid string) ([]byte, error) {
	parts := bytes.Split(payload, []byte(segmentSep))
	if len(parts) < 7 {
		return nil, fmt.Errorf("帧段数不足（%d < 7）", len(parts))
	}
	source, ok := sourceOfRole(role)
	if !ok {
		return nil, fmt.Errorf("角色 %q 无对应 Source 取值", role)
	}
	out := make([][]byte, len(parts))
	copy(out, parts)
	out[0] = []byte(uuid)
	out[5] = []byte(source)
	return bytes.Join(out, []byte(segmentSep)), nil
}

// channelOf 取一级通道（Command1Str，第 1 段）。
func channelOf(payload []byte) string {
	parts := bytes.Split(payload, []byte(segmentSep))
	if len(parts) < 2 {
		return ""
	}
	return string(parts[1])
}

// command2Of 取二级指令（Command2Str，第 2 段）。
//
// 为什么要它：通道越权被拦时只报"通道"不足以定位问题 —— 同一通道下有几十个指令，
// 运维看到 `通道=ProcessedTraffic` 根本不知道被拦的是哪个功能（2026-09-22 实际踩到：
// 排查"点了没反应"时日志里只有通道名，只能靠翻代码猜）。带上二级指令就能一眼定位。
func command2Of(payload []byte) string {
	parts := bytes.Split(payload, []byte(segmentSep))
	if len(parts) < 3 {
		return ""
	}
	return string(parts[2])
}

func parseAddr(s string) net.Addr {
	if s == "" {
		return streamAddr{s: ""}
	}
	return streamAddr{s: s}
}

// isBenignStreamEnd 判断错误是否属于"对端正常收流"（不必按异常告警）。
func isBenignStreamEnd(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	if errors.Is(err, errDeadline) {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "stream closed") || strings.Contains(msg, "client disconnected") ||
		strings.Contains(msg, "http2: stream closed") || strings.Contains(msg, "context canceled")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// 响应已开始写出，无法再改状态码，只能记录
		_ = err
	}
}

// handshakeLogWriter 把 net/http 的握手失败日志接进统一日志（语言键 + 落盘）。
// 握手失败是**安全信号**（伪造证书/非本 CA 客户端/端口探测），不能丢。
type handshakeLogWriter struct{ s *Server }

func (h *handshakeLogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	// 裸 TCP 探测（GUI supervisor 的 probePort：connect 后立即断开，从不发 ClientHello）
	// 会以 ": EOF" 结束——那不是握手失败，也没有任何安全信息量，却会在每次 GUI 启动 /
	// 控制器重启时打一条，让人误以为 TLS 有问题（2026-10-04 真机联调实测）。
	// 真正的握手失败（伪造证书 / 非本 CA / 协议错误）仍然 WARN，安全信号不丢。
	if strings.HasSuffix(msg, ": EOF") {
		return len(p), nil
	}
	h.s.log.Warn("Ctl.TcpSec-22", msg)
	return len(p), nil
}

// 确保 x509 包被使用（PeerIdentity 的入参类型来自它）——同时给调用方一个显式依赖提示。
var _ = x509.Certificate{}

// parseEnrollPublicKey 从注册请求里取出公钥，并**校验持有证明**。
//
// 两条路径二选一：
//   - CSR：`csr.CheckSignature()`（在 PKI.IssueFromCSR 里做）
//   - 裸公钥：必须带 Pop = Ed25519 签名("tss-pop-v1" || nonce)，否则谁都能把**别人的**公钥
//     塞进来换一张证书（虽然拿不到私钥也用不了，但会造成拒绝服务与台账污染）
func parseEnrollPublicKey(req enrollRequest, nonce []byte) (crypto.PublicKey, error) {
	if strings.TrimSpace(req.CSR) != "" {
		der, err := base64.StdEncoding.DecodeString(req.CSR)
		if err != nil {
			return nil, fmt.Errorf("CSR base64 解码失败: %w", err)
		}
		csr, err := x509.ParseCertificateRequest(der)
		if err != nil {
			return nil, fmt.Errorf("解析 CSR 失败: %w", err)
		}
		if err := csr.CheckSignature(); err != nil {
			return nil, fmt.Errorf("CSR 签名校验失败: %w", err)
		}
		return csr.PublicKey, nil
	}
	if strings.TrimSpace(req.PubKey) == "" {
		return nil, errors.New("请求既没有 CSR 也没有公钥")
	}
	der, err := base64.StdEncoding.DecodeString(req.PubKey)
	if err != nil {
		return nil, fmt.Errorf("公钥 base64 解码失败: %w", err)
	}
	pubAny, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("解析公钥失败: %w", err)
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("只接受 Ed25519 公钥")
	}
	sig, err := base64.StdEncoding.DecodeString(req.Pop)
	if err != nil {
		return nil, fmt.Errorf("持有证明 base64 解码失败: %w", err)
	}
	msg := append([]byte(PoPMessagePrefix), nonce...)
	if !ed25519.Verify(pub, msg, sig) {
		return nil, errors.New("持有证明校验失败（公钥与私钥不匹配）")
	}
	return pub, nil
}

// PoPMessagePrefix 持有证明签名的域分隔前缀（避免与其它签名用途混淆）。
const PoPMessagePrefix = "tss-pop-v1"

// ---------------- 吊销与踢下线 ----------------

// untrackConn 只删除"仍是自己"的那条记录：同 UUID 新连接接管时不能把新连接删掉。
func (s *Server) untrackConn(uuid string, conn net.Conn) {
	s.connMu.Lock()
	if cur, ok := s.conns[uuid]; ok && cur == conn {
		delete(s.conns, uuid)
	}
	s.connMu.Unlock()
}

// DisconnectNode 断开某节点的当前控制流（节点会自行重连，重连时吊销检查会拒绝它）。
func (s *Server) DisconnectNode(uuid string) bool {
	s.connMu.Lock()
	conn, ok := s.conns[uuid]
	if ok {
		delete(s.conns, uuid)
	}
	s.connMu.Unlock()
	if ok && conn != nil {
		_ = conn.Close()
	}
	return ok
}

// ActiveNodes 当前在线节点的 UUID 列表（供运维查看）。
func (s *Server) ActiveNodes() []string {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	out := make([]string, 0, len(s.conns))
	for u := range s.conns {
		out = append(out, u)
	}
	return out
}

// RevokeNode 吊销节点证书**并立即断开它的在线连接**。
//
// 两步都不可少：吊销只影响"下一次握手"（含续签与重连），若只吊销不断开，
// 一个已建立的连接可以继续用到天荒地老——安全事件响应时这是致命的。
func (s *Server) RevokeNode(uuid string) error {
	if err := s.pki.Revoke(uuid); err != nil {
		return err
	}
	s.DisconnectNode(uuid)
	s.hooks.OnRevoke(uuid)
	return nil
}

// RegisterBootstrapToken 把控制器配置里的引导令牌登记为可用注册令牌（幂等）。
//
// 令牌明文由控制器自己生成并持久化（`ctl.TcpSec.BootstrapToken`），本函数只把它登记进令牌存储，
// 使其可用于注册；已被吊销过的不复活（吊销优先）。
func (s *Server) RegisterBootstrapToken(secret string) error {
	created, err := s.tokens.EnsureSecret(secret, "", "预共享引导令牌", TokenKindBootstrap, 0)
	if err != nil {
		return err
	}
	if created {
		s.log.Info("Ctl.TcpSec-90")
	}
	return nil
}

// StartRevocationWatch 周期性重载吊销名单，并把**新吊销**的节点立即踢下线。
//
// 场景：运维在另一个进程里执行 `TestSecController tcpsec node revoke <uuid>` 做应急吊销。
// 那个进程只能改文件，运行中的控制器必须自己把变更拉进来并断开在线连接——
// 否则"已吊销"只是一行记录，被吊销的节点仍可继续使用已建立的连接。
// interval <= 0 时用默认 30 秒。
func (s *Server) StartRevocationWatch(interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			added, err := s.pki.ReloadRevoked()
			if err != nil {
				s.log.Warn("Ctl.TcpSec-50", err)
				continue
			}
			for _, uuid := range added {
				kicked := s.DisconnectNode(uuid)
				s.hooks.OnRevoke(uuid)
				s.log.Warn("Ctl.TcpSec-51", uuid, kicked)
			}
		}
	}()
}

// certFingerprint / certSerialOf 从签发的证书 PEM 里取公钥指纹与序列号（供台账记录）。
func certFingerprint(certPEM []byte) string {
	if leaf := leafOfPEM(certPEM); leaf != nil {
		return Fingerprint(leaf)
	}
	return ""
}

func certSerialOf(certPEM []byte) string {
	if leaf := leafOfPEM(certPEM); leaf != nil {
		return leaf.SerialNumber.Text(16)
	}
	return ""
}

func leafOfPEM(certPEM []byte) *x509.Certificate {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	return leaf
}
