package gopoc

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// Go POC 执行器
// ============================================================

// GoPocRunOpts Go POC 执行选项
type GoPocRunOpts struct {
	TaskIde        string            // 任务标识（日志）
	TargetUUID     string            // 日志推送目标 UUID
	Config         map[string]string // 注入给脚本的任务配置
	Timeout        time.Duration     // 单次 POC 执行超时（默认 30s）
	Proxy          string            // HTTP 代理地址（留空则直连）
	IgnoreCertErrs bool              // 忽略证书错误
	AllowRedirects bool              // 允许重定向
	MaxBodySize    int64             // 响应体最大读取字节（默认 1MB）

	// 主机扫描目标（2026-10-31）：主机扫描任务执行 Go POC 时注入。
	// HostTarget 非空 = 主机目标模式：POC 经 scan.TargetHost()/scan.TargetPort() 取目标，
	// 用标准库 net 自行做原始 TCP（SMB/RDP 等协议级探测），scan.Flow.URL 形如 tcp://host:port。
	// Web 链路留空，既有行为完全不变。
	HostTarget string
	PortTarget int
}

// pocEnv 单次 POC 运行的运行时环境（状态收集 + 共享 Cookie 会话）
type pocEnv struct {
	flow   *conf.GoFlow
	config map[string]string
	opts   GoPocRunOpts

	hostTarget string // 主机目标模式的目标主机（空 = Web 流量模式）
	portTarget int    // 主机目标模式的目标端口

	client    *http.Client // 共享客户端：自动携带/存储 Cookie（支持两步"登录后再请求"模式）
	mu        sync.Mutex
	findings  []conf.GoVulnFinding
	logs      []string
	httpCount int
}

// log 输出调试日志（GUI 调试面板展示）
func (env *pocEnv) log(msg string) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.logs = append(env.logs, msg)
}

// report 上报漏洞
func (env *pocEnv) report(v conf.GoVulnFinding) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.findings = append(env.findings, v)
}

// http 发起 HTTP 请求（共享 Cookie 会话），返回字符串化响应
func (env *pocEnv) http(method, reqURL string, headers map[string]string, body string) conf.GoHTTPResponse {
	env.mu.Lock()
	env.httpCount++
	env.mu.Unlock()
	return env.doHTTP(method, reqURL, headers, body)
}

// RunGoPoc 执行一个 Go POC 源码，返回漏洞发现、调试日志与 HTTP 请求数
// source 为 .go 源码（含 package main + func main()，import "scan" 访问 API）
func RunGoPoc(source string, flow *conf.HttpCapturedFlow, opts GoPocRunOpts) ([]conf.GoVulnFinding, []string, int64, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.MaxBodySize <= 0 {
		opts.MaxBodySize = 1 << 20
	}

	// 1. 构建运行时环境（共享 HTTP 客户端，Cookie 会话自动持久化）
	env, err := newPocEnv(flow, opts)
	if err != nil {
		return nil, nil, 0, err
	}

	// 2. 创建 yaegi 解释器并注入全部 scan 符号
	interp, err := newInterpreter(scanSymbols(env))
	if err != nil {
		return nil, nil, 0, fmt.Errorf("创建 yaegi 解释器失败: %w", err)
	}

	// 3. 执行源码（超时保护；yaegi 无强制取消，超时后 goroutine 留后台结束）
	// yaegi 对含 func main() 的源码自动执行 main（无需显式调用 main.main()）
	done := make(chan error, 1)
	go func() {
		_, err := interp.Eval(source)
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			return env.findings, env.logs, int64(env.httpCount), fmt.Errorf("Go POC 执行错误: %w", err)
		}
		return env.findings, env.logs, int64(env.httpCount), nil
	case <-time.After(opts.Timeout):
		return env.findings, env.logs, int64(env.httpCount), fmt.Errorf("Go POC 执行超时（%s）", opts.Timeout)
	}
}

// newPocEnv 创建运行时环境
func newPocEnv(flow *conf.HttpCapturedFlow, opts GoPocRunOpts) (*pocEnv, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("创建 Cookie 会话失败: %w", err)
	}

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: opts.IgnoreCertErrs},
	}
	if opts.Proxy != "" {
		if proxyURL, err := url.Parse(opts.Proxy); err == nil {
			tr.Proxy = http.ProxyURL(proxyURL)
		}
	}

	client := &http.Client{
		Transport: tr,
		Jar:       jar, // 自动管理 Cookie（两步 POC 关键）
		Timeout:   opts.Timeout,
	}
	if !opts.AllowRedirects {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	return &pocEnv{
		flow:       flowToGoFlow(flow, opts),
		config:     opts.Config,
		opts:       opts,
		hostTarget: opts.HostTarget,
		portTarget: opts.PortTarget,
		client:     client,
	}, nil
}

// doHTTP 执行单个 HTTP 请求
func (env *pocEnv) doHTTP(method, reqURL string, headers map[string]string, body string) conf.GoHTTPResponse {
	if method == "" {
		method = "GET"
	}

	var respData conf.GoHTTPResponse
	var reqBody io.Reader
	if body != "" {
		reqBody = strings.NewReader(body)
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), env.opts.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, method, reqURL, reqBody)
	if err != nil {
		respData.Error = err.Error()
		return respData
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := env.client.Do(req)
	respData.TimeMs = time.Since(start).Milliseconds()
	if err != nil {
		respData.Error = err.Error()
		return respData
	}
	defer resp.Body.Close()

	respData.StatusCode = resp.StatusCode
	respData.URL = resp.Request.URL.String()
	respData.RawHeaders = rawHeadersText(resp.Header)
	respData.Headers = make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			respData.Headers[strings.ToLower(k)] = v[0]
		}
	}
	for _, c := range resp.Cookies() {
		respData.Cookies = append(respData.Cookies, c.String())
	}

	limited := io.LimitReader(resp.Body, env.opts.MaxBodySize)
	b, err := io.ReadAll(limited)
	if err != nil {
		respData.Error = err.Error()
		return respData
	}
	respData.Body = string(b)
	return respData
}

// rawHeadersText 将响应头转为原始文本（多行）
func rawHeadersText(h http.Header) string {
	var sb strings.Builder
	for k, v := range h {
		for _, vv := range v {
			sb.WriteString(k)
			sb.WriteString(": ")
			sb.WriteString(vv)
			sb.WriteString("\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// FlowToGoFlow 将被动流量 HttpCapturedFlow 转换为 GoFlow（wasmScan 等包复用）
func FlowToGoFlow(f *conf.HttpCapturedFlow) *conf.GoFlow {
	return flowToGoFlow(f, GoPocRunOpts{})
}

// flowToGoFlow 将被动流量 HttpCapturedFlow 转换为 yaegi 友好的 GoFlow
func flowToGoFlow(f *conf.HttpCapturedFlow, opts GoPocRunOpts) *conf.GoFlow {
	if f == nil {
		// 主机目标模式（2026-10-31）：主机扫描链路传 nil flow 时构造 tcp:// 目标描述，
		// 保证 scan.Flow 恒有值（POC 里误调 HTTP API 会得到明确失败而非 nil panic）。
		if opts.HostTarget != "" {
			hostPort := net.JoinHostPort(opts.HostTarget, strconv.Itoa(opts.PortTarget))
			return &conf.GoFlow{
				URL:     "tcp://" + hostPort,
				Method:  "TCP",
				Host:    opts.HostTarget,
				Scheme:  "tcp",
				Headers: map[string]string{},
			}
		}
		return &conf.GoFlow{Headers: map[string]string{}}
	}
	gf := &conf.GoFlow{
		URL:        f.URL,
		Method:     f.Method,
		Host:       f.Domain,
		Scheme:     f.TLS,
		Body:       string(f.RequestBody),
		RawHeaders: string(f.RequestHeadersRaw),
		Headers:    parseRawHeaders(string(f.RequestHeadersRaw)),
	}
	if u, err := url.Parse(f.URL); err == nil {
		gf.Scheme = u.Scheme
		if gf.Host == "" {
			gf.Host = u.Hostname()
		}
		gf.Path = u.Path
		gf.Query = u.RawQuery
	}
	return gf
}

// parseRawHeaders 解析原始请求头文本为 map（key 小写）
func parseRawHeaders(raw string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			k := strings.ToLower(strings.TrimSpace(line[:idx]))
			m[k] = strings.TrimSpace(line[idx+1:])
		}
	}
	return m
}
