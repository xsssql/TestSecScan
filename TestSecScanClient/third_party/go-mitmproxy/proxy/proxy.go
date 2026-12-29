package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/lqqyt2423/go-mitmproxy/cert"
	"github.com/lqqyt2423/go-mitmproxy/internal/helper"
	log "github.com/sirupsen/logrus"
)

type Options struct {
	Debug             int
	Addr              string
	StreamLargeBodies int64 // 当请求或响应体大于此字节时，转为 stream 模式
	// ResponseCaptureLimit 响应侧捕获缓冲上限（2026-11-12，见 PATCH.md #9）：
	// 响应体超过该字节时立即转流式转发（浏览器马上开始接收下载），已读前缀经
	// OnResponseStreamed 回调交给业务侧做截断捕获。0 = 默认 1MB。
	// 与请求侧 StreamLargeBodies 解耦：文件下载走响应方向，缓冲太久会被用户当成卡死。
	ResponseCaptureLimit int64
	SslInsecure          bool
	CaRootPath           string
	NewCaFunc            func() (cert.CA, error) //创建 Ca 的函数
	Upstream             string
	LogFilePath          string // Path to write logs to file

	// OnListening 内部监听建立成功（Accept 即将开始）时回调一次（2026-12-14，PATCH.md #10）。
	// 业务侧用它确认"实例真的可连了"——`Start()` 是阻塞式 Serve，正常运行时永不返回、
	// 被 Close 时才返回 http.ErrServerClosed，返回值无法区分"起来了"与"启动即失败"。
	OnListening func(addr string)

	// OnAlpnProtoMismatch 客户端 ALPN 协商为 h2、但握手后的首个请求实际是 HTTP/1.x 时回调
	// （2026-12-14，PATCH.md #11）。旧实现此时把连接交给 http2.Server，后者判为
	// bogus greeting 直接断开 ⇒ 浏览器侧"首次访问 502/连接重置、刷新就好"。
	OnAlpnProtoMismatch func(host, negotiated, firstLine string)

	// OnResponseStreamed 响应体超过 ResponseCaptureLimit、转入流式转发时回调一次
	//（转发开始前触发，prefix 是已读出的捕获前缀；此后 Addon.Response 不再触发——
	// 流式 body 无法整体修改）。业务侧用它建「截断捕获」的被动流量记录。
	OnResponseStreamed func(f *Flow, prefix []byte)

	// OnTLSHandshakeError 上游 TLS 握手最终失败（镜像配置 + 放宽配置两次都失败）时回调。
	// host 是目标主机，err 是最后一次失败原因。用于把真实原因写进业务日志——
	// 否则只有库内部的 stderr 日志，界面上只剩浏览器的 internal_error 告警，无法排查。
	OnTLSHandshakeError func(host string, err error)

	// OnClientTLSHandshakeError 客户端（浏览器/Burp）在 CONNECT 隧道内与 MITM 的 TLS 握手失败时回调。
	// 与 OnTLSHandshakeError（上游握手失败）区分：客户端不信任自签根证书时只会走这里，
	// 旧实现仅 log.Error 到 stderr，节点业务日志里什么都看不到（2026-11-02 诊断补丁）。
	OnClientTLSHandshakeError func(host string, err error)

	// OnClientTLSHandshakeOK 客户端与 MITM 的 TLS 握手成功时回调（诊断：区分"握手失败"与
	// "握手成功但客户端没发请求"）。proto 是 ALPN 协商结果（http/1.1、h2 或空）。
	OnClientTLSHandshakeOK func(host, proto string)

	// OnClientHello 客户端 TLS ClientHello 的 ALPN 列表回调（诊断：区分浏览器 h2,http/1.1
	// 与 Burp 只提供 h2 的情况）。在 GetConfigForClient 阶段触发。
	OnClientHello func(host string, protos []string)

	// OnUpstreamRetry 上游/下游代理断连后重建连接重试时回调（诊断：url 与原始错误）。
	// 2026-11-02：用户实测下游代理在批量并发下主动断连（use of closed network connection），
	// 旧实现直接 RequestError，请求全部失败。
	OnUpstreamRetry func(url string, err error)

	// OnTLSHandshakeRetry 镜像配置握手失败、但放宽配置重试成功时回调（firstErr 是第一次的失败原因）。
	// 命中的通常是不支持现代套件/版本的老旧设备，日志据此提示"已自动降级为兼容握手"。
	OnTLSHandshakeRetry func(host string, firstErr error)

	// GMCert 国密（TLCP / SM2）证书来源。nil 表示不启用国密 MITM：
	// 即使客户端发来国密 ClientHello 也会按普通 TLS 处理并握手失败。
	// 非 nil 时同一端口自动识别 TLCP ClientHello 并走 gmtls 双证书握手。
	GMCert GMCertSource

	// OnGMUpstreamFallback 普通 TLS 客户端访问"只支持国密"的站点时，
	// 普通 TLS 握手失败后自动改用国密握手并成功，回调通知（firstErr 为普通 TLS 失败原因）。
	OnGMUpstreamFallback func(host string, firstErr error)
}

type Proxy struct {
	Opts    *Options
	Version string
	Addons  []Addon

	entry            *entry
	attacker         *attacker
	webSocketHandler *webSocketHandler
	shouldIntercept  func(req *http.Request) bool              // req is received by proxy.server
	upstreamProxy    func(req *http.Request) (*url.URL, error) // req is received by proxy.server, not client request
	authProxy        func(res http.ResponseWriter, req *http.Request) (bool, error)

	// webSocketConns 登记仍在转发中的 WebSocket 连接：Flow.Id -> *webSocketConn。
	// 扫描节点按 GUI「主动断开」指令调用 CloseWebSocket(id) 即可正常关闭该连接
	// （见 websocket.go；连接结束/路由结束时自动注销）。
	webSocketConns sync.Map
}

// proxy.server req context key
var proxyReqCtxKey = new(struct{})

func NewProxy(opts *Options) (*Proxy, error) {
	if opts.StreamLargeBodies <= 0 {
		opts.StreamLargeBodies = 1024 * 1024 * 5 // default: 5mb
	}
	if opts.ResponseCaptureLimit <= 0 {
		opts.ResponseCaptureLimit = 1024 * 1024 // default: 1mb（响应侧流式阈值，见 Options 注释）
	}

	proxy := &Proxy{
		Opts:    opts,
		Version: "1.9.3",
		Addons:  make([]Addon, 0),
	}

	proxy.entry = newEntry(proxy)

	attacker, err := newAttacker(proxy)
	if err != nil {
		return nil, err
	}
	proxy.attacker = attacker

	proxy.webSocketHandler = newWebSocketHandler(proxy)

	return proxy, nil
}

func (proxy *Proxy) AddAddon(addon Addon) {
	proxy.Addons = append(proxy.Addons, addon)
}

func (proxy *Proxy) Start() error {
	go func() {
		if err := proxy.attacker.start(); err != nil {
			log.Error(err)
		}
	}()
	return proxy.entry.start()
}

func (proxy *Proxy) Close() error {
	return proxy.entry.close()
}

func (proxy *Proxy) Shutdown(ctx context.Context) error {
	return proxy.entry.shutdown(ctx)
}

func (proxy *Proxy) GetCertificate() x509.Certificate {
	return *proxy.attacker.ca.GetRootCA()
}

func (proxy *Proxy) GetCertificateByCN(commonName string) (*tls.Certificate, error) {
	return proxy.attacker.ca.GetCert(commonName)
}

func (proxy *Proxy) SetShouldInterceptRule(rule func(req *http.Request) bool) {
	proxy.shouldIntercept = rule
}

func (proxy *Proxy) SetUpstreamProxy(fn func(req *http.Request) (*url.URL, error)) {
	proxy.upstreamProxy = fn
}

func (proxy *Proxy) realUpstreamProxy() func(*http.Request) (*url.URL, error) {
	return func(cReq *http.Request) (*url.URL, error) {
		req := cReq.Context().Value(proxyReqCtxKey).(*http.Request)
		return proxy.getUpstreamProxyUrl(req)
	}
}

func (proxy *Proxy) getUpstreamProxyUrl(req *http.Request) (*url.URL, error) {
	if proxy.upstreamProxy != nil {
		return proxy.upstreamProxy(req)
	}
	if len(proxy.Opts.Upstream) > 0 {
		return url.Parse(proxy.Opts.Upstream)
	}
	cReq := &http.Request{URL: &url.URL{Scheme: "https", Host: req.Host}}
	return http.ProxyFromEnvironment(cReq)
}

func (proxy *Proxy) getUpstreamConn(ctx context.Context, req *http.Request) (net.Conn, error) {
	proxyUrl, err := proxy.getUpstreamProxyUrl(req)
	if err != nil {
		return nil, err
	}
	var conn net.Conn
	address := helper.CanonicalAddr(req.URL)
	if proxyUrl != nil {
		conn, err = helper.GetProxyConn(ctx, proxyUrl, address, proxy.Opts.SslInsecure)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	return conn, err
}

func (proxy *Proxy) SetAuthProxy(fn func(res http.ResponseWriter, req *http.Request) (bool, error)) {
	proxy.authProxy = fn
}
