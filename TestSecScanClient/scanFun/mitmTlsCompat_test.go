package scanFun

// mitmTlsCompat_test.go —— 被动流量 MITM 的 TLS 兼容性回归测试（2026-10-22）
//
// 覆盖三个真实故障场景：
//  1. 目标为 IP 字面量：浏览器不发 SNI，修复前签发叶子证书失败，
//     浏览器报 SSL_ERROR_INTERNAL_ERROR_ALERT（internal_error 告警）；
//  2. 老设备只支持 TLS1.2 + RSA 密钥交换：修复前 MITM 对浏览器侧不镜像
//     客户端套件，握手直接失败；
//  3. 浏览器不提供历史套件、但上游只支持历史套件：修复前上游握手失败，
//     修复后自动用"放宽配置 + 新连接"重试一次。
//
// 另外断言上游握手彻底失败时错误回调会被触发（节点可据此把真实原因写进日志，
// 而不是让用户只看到浏览器给的一句 internal_error）。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/TestSecTcpSec/mitmca"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

// testTLSCert 生成一张自签服务端证书（模拟内网设备的证书）。
func testTLSCert(t *testing.T, hosts []string, rsaKey bool) tls.Certificate {
	t.Helper()
	var priv any
	var pub any
	if rsaKey {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		priv, pub = k, &k.PublicKey
	} else {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		priv, pub = k, &k.PublicKey
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: hosts[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else {
			tpl.DNSNames = append(tpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

// startTestTLSServer 起一个固定的 HTTPS 服务端（模拟目标站点）。
func startTestTLSServer(t *testing.T, cfg *tls.Config) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			safeGo("mitm-tls-test-conn", func() {
				defer c.Close()
				tc := tls.Server(c, cfg)
				if err := tc.Handshake(); err != nil {
					return
				}
				buf := make([]byte, 4096)
				_, _ = tc.Read(buf)
				_, _ = tc.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok"))
			})
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

type testProxy struct {
	addr     string
	mu       sync.Mutex
	retries  []string
	failures []string
}

func (p *testProxy) retrySnapshot() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.retries...)
}

func (p *testProxy) failureSnapshot() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.failures...)
}

func startTestProxy(t *testing.T, caDir string) *testProxy {
	t.Helper()
	port, err := GetAvailablePort(52000, 59000)
	if err != nil {
		t.Fatal(err)
	}
	tp := &testProxy{addr: fmt.Sprintf("127.0.0.1:%d", port)}
	p, err := proxy.NewProxy(&proxy.Options{
		Addr:        tp.addr,
		SslInsecure: true,
		CaRootPath:  caDir,
		NewCaFunc:   newCAFunc(caDir),
		OnTLSHandshakeRetry: func(host string, firstErr error) {
			tp.mu.Lock()
			tp.retries = append(tp.retries, host)
			tp.mu.Unlock()
		},
		OnTLSHandshakeError: func(host string, err error) {
			tp.mu.Lock()
			tp.failures = append(tp.failures, host)
			tp.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.Start() }()
	time.Sleep(800 * time.Millisecond)
	t.Cleanup(func() { _ = p.Close() })
	return tp
}

func initTestCA(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	b, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mitmca.Set(dir, b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mitmca.Reset)
	return dir
}

func proxyGet(t *testing.T, proxyAddr, target string, tlsCfg *tls.Config) error {
	t.Helper()
	pu, _ := url.Parse("http://" + proxyAddr)
	if tlsCfg == nil {
		tlsCfg = &tls.Config{InsecureSkipVerify: true}
	}
	c := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(pu), TLSClientConfig: tlsCfg},
		Timeout:   8 * time.Second,
	}
	resp, err := c.Get(target)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("响应异常: status=%d body=%q", resp.StatusCode, string(body))
	}
	return nil
}

// 目标为 IP 字面量（浏览器不发 SNI）时，MITM 必须按 CONNECT 目标签发带 IP SAN 的叶子证书。
// 本用例**不跳过证书校验**：用当前根证书验证叶子证书，证明 IP SAN 确实写对了。
func TestMITMIPTargetWithoutSNI(t *testing.T) {
	caDir := initTestCA(t)
	cert := testTLSCert(t, []string{"127.0.0.1"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	tp := startTestProxy(t, caDir)
	target := fmt.Sprintf("https://127.0.0.1:%d/", port)

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(mitmca.Current().RootPEM()) {
		t.Fatal("加载测试根证书失败")
	}
	if err := proxyGet(t, tp.addr, target, &tls.Config{RootCAs: pool}); err != nil {
		t.Fatalf("IP 目标经代理访问失败（含证书校验）: %v", err)
	}
}

// 基线：域名（有 SNI）+ 自签证书，应当正常抓包。
func TestMITMDomainSelfSigned(t *testing.T) {
	caDir := initTestCA(t)
	cert := testTLSCert(t, []string{"localhost"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	tp := startTestProxy(t, caDir)
	target := fmt.Sprintf("https://localhost:%d/", port)
	if err := proxyGet(t, tp.addr, target, nil); err != nil {
		t.Fatalf("域名目标经代理访问失败: %v", err)
	}
}

// 浏览器与上游都只支持 TLS1.2 + RSA 密钥交换：两侧都要镜像历史套件。
func TestMITMLegacyCipherMirror(t *testing.T) {
	caDir := initTestCA(t)
	cert := testTLSCert(t, []string{"localhost"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_256_CBC_SHA},
	})
	tp := startTestProxy(t, caDir)
	target := fmt.Sprintf("https://localhost:%d/", port)
	legacyClient := &tls.Config{
		InsecureSkipVerify: true, // 只验证协议兼容性，证书链另有用例覆盖
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS12,
		CipherSuites:       []uint16{tls.TLS_RSA_WITH_AES_256_CBC_SHA},
	}
	if err := proxyGet(t, tp.addr, target, legacyClient); err != nil {
		t.Fatalf("历史套件站点经代理访问失败: %v", err)
	}
}

// 浏览器只提供现代套件、上游只支持 RSA 密钥交换：镜像握手必失败，
// 必须自动换新连接用放宽配置重试成功。
func TestMITMUpstreamLegacyFallback(t *testing.T) {
	caDir := initTestCA(t)
	cert := testTLSCert(t, []string{"localhost"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_256_CBC_SHA},
	})
	tp := startTestProxy(t, caDir)
	target := fmt.Sprintf("https://localhost:%d/", port)
	if err := proxyGet(t, tp.addr, target, nil); err != nil {
		t.Fatalf("现代套件客户端访问历史套件站点失败: %v", err)
	}
	if got := tp.retrySnapshot(); len(got) == 0 || got[0] != "localhost" {
		t.Fatalf("期望触发一次上游降级重试，实际 retries=%v", got)
	}
}

// 上游要求客户端证书、MITM 无法提供：两次握手都失败时必须触发错误回调，
// 让节点能把真实原因写进日志（浏览器侧仍会是 internal_error 告警）。
func TestMITMUpstreamHandshakeErrorReported(t *testing.T) {
	caDir := initTestCA(t)
	cert := testTLSCert(t, []string{"localhost"}, true)
	port := startTestTLSServer(t, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   tls.VersionTLS12, // TLS1.3 下"要求客户端证书"的失败发生在握手完成之后
		ClientAuth:   tls.RequireAnyClientCert,
	})
	tp := startTestProxy(t, caDir)
	target := fmt.Sprintf("https://localhost:%d/", port)
	if err := proxyGet(t, tp.addr, target, nil); err == nil {
		t.Fatal("期望握手失败，但请求成功了")
	}
	// 回调可能在响应返回后极短时间内触发，稍等
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(tp.failureSnapshot()) == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if got := tp.failureSnapshot(); len(got) == 0 || got[0] != "localhost" {
		t.Fatalf("期望上游握手失败回调被触发，实际 failures=%v", got)
	}
}
