package proxy

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"sync/atomic"

	uuid "github.com/google/uuid"
	"github.com/tjfoc/gmsm/gmtls"
)

// client connection
type ClientConn struct {
	Id                 uuid.UUID
	Conn               net.Conn
	Tls                bool
	NegotiatedProtocol string
	UpstreamCert       bool // Connect to upstream server to look up certificate details. Default: True
	clientHello        *tls.ClientHelloInfo
	// GM 表示本连接协商的是国密 TLCP（GB/T 38636-2020 / GM/T 0024-2014）。
	// 国密握手的 ClientHello 结构由 gmtls 解析，无法塞进标准库的 *tls.ClientHelloInfo，
	// 因此另存一份。
	GM            bool
	gmClientHello *gmtls.ClientHelloInfo
}

func newClientConn(c net.Conn) *ClientConn {
	return &ClientConn{
		Id:           uuid.New(),
		Conn:         c,
		Tls:          false,
		UpstreamCert: true,
	}
}

func (c *ClientConn) MarshalJSON() ([]byte, error) {
	m := make(map[string]interface{})
	m["id"] = c.Id
	m["tls"] = c.Tls
	m["address"] = c.Conn.RemoteAddr().String()
	return json.Marshal(m)
}

// server connection
type ServerConn struct {
	Id      uuid.UUID
	Address string
	Conn    net.Conn

	client    *http.Client
	tlsConn   *tls.Conn
	gmTlsConn *gmtls.Conn
	tlsState  *tls.ConnectionState
}

// upstreamTLSConn 返回上游已建立的 TLS 连接（普通 TLS 或国密 TLCP）。
// 两者互斥：一次 CONNECT 只会走其中一条握手路径。
func (c *ServerConn) upstreamTLSConn() net.Conn {
	if c == nil {
		return nil
	}
	if c.gmTlsConn != nil {
		return c.gmTlsConn
	}
	if c.tlsConn != nil {
		return c.tlsConn
	}
	return nil
}

func newServerConn() *ServerConn {
	return &ServerConn{
		Id: uuid.New(),
	}
}

func (c *ServerConn) MarshalJSON() ([]byte, error) {
	m := make(map[string]interface{})
	m["id"] = c.Id
	m["address"] = c.Address
	peername := ""
	if c.Conn != nil {
		peername = c.Conn.RemoteAddr().String()
	}
	m["peername"] = peername
	return json.Marshal(m)
}

func (c *ServerConn) TlsState() *tls.ConnectionState {
	return c.tlsState
}

// connection context ctx key
var connContextKey = new(struct{})

// connection context
type ConnContext struct {
	ClientConn *ClientConn   `json:"clientConn"`
	ServerConn *ServerConn   `json:"serverConn"`
	Intercept  bool          `json:"intercept"` // Indicates whether to parse HTTPS
	FlowCount  atomic.Uint32 `json:"-"`         // Number of HTTP requests made on the same connection

	proxy              *Proxy
	closeAfterResponse bool                        // after http response, http server will close the connection
	dialFn             func(context.Context) error // when begin request, if there no ServerConn, use this func to dial

	// dialMu 串行化"上游连接重建"。h2 会在同一客户端连接上并发处理多条流，
	// 上游断连后多条流可能同时发现 ServerConn 为空并各自触发 dialFn（会互相覆盖
	// ServerConn、重复握手）。见 2026-11-11 的 MitmH2Concurrency 回归。
	dialMu sync.Mutex

	// targetHost 是本次 CONNECT 的目标主机（去掉端口）。
	//
	// 用途：浏览器访问 **IP 字面量** 时不会发送 SNI（RFC 6066 禁止在 server_name
	// 里放 IP），GetConfigForClient 拿到的 ServerName 为空，若直接用它签发叶子证书
	// 会失败，浏览器只能看到 internal_error 告警（Firefox: SSL_ERROR_INTERNAL_ERROR_ALERT）。
	// 这里保留 CONNECT 里的原始主机名，作为 SNI 为空时的签发依据。
	targetHost string

	// req 保留本次 CONNECT 的请求对象，供上游 TLS 握手失败后重新拨号使用
	// （重试必须新建 TCP 连接：第一次握手的字节已经发出去了）。
	req *http.Request
}

func newConnContext(c net.Conn, proxy *Proxy) *ConnContext {
	clientConn := newClientConn(c)
	return &ConnContext{
		ClientConn: clientConn,
		proxy:      proxy,
	}
}

func (connCtx *ConnContext) Id() uuid.UUID {
	return connCtx.ClientConn.Id
}
