package sca

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// ============================================================================
// 出网客户端（2026-09-14）
// ============================================================================
// OSV 是公网服务，内网/国内环境常需走代理，且内网镜像多用自签证书。
// 与 LLM 客户端（aiAgent/LLM.go buildLLMClient）保持同一策略：支持 http(s)/socks5 代理，
// 忽略自签证书。仅超时更短（漏洞查询是轻量 JSON 接口，不该拖住审计）。
// ============================================================================

// NewClient 构建带代理与超时的 OSV 客户端（apiBase 空=公共库；cachePath 空=不缓存）。
func NewClient(apiBase, proxyURL string, timeout time.Duration, cachePath string) *Client {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &Client{BaseURL: apiBase, Cache: cachePath, HTTP: newProxyClient(proxyURL, timeout)}
}

// newProxyClient 按代理配置构建 http.Client；proxyURL 空=直连。
func newProxyClient(proxyURL string, timeout time.Duration) *http.Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 10 * time.Second}
			return d.DialContext(ctx, network, addr)
		},
	}
	if p := strings.TrimSpace(proxyURL); p != "" {
		if strings.HasPrefix(strings.ToLower(p), "socks5://") {
			if dialer, err := xproxy.SOCKS5("tcp", strings.TrimPrefix(p, "socks5://"), nil, xproxy.Direct); err == nil {
				transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					if cd, ok := dialer.(xproxy.ContextDialer); ok {
						return cd.DialContext(ctx, network, addr)
					}
					return dialer.Dial(network, addr)
				}
			}
		} else if u, err := url.Parse(p); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
