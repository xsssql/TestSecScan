package tcpsec

// enrollwindow_reg_test.go —— 「TestSecController -reg」启动即开免口令窗口（2026-11-10 新增）
//
// -reg 把"启动控制器"和"开窗"合成一条命令，风险点有两个，这里各钉一条：
//  ① 入口必须固定 10 分钟，并且要吊销残留的口令窗口令牌（否则"口令还能用 + 谁都能注册"双开）；
//  ② 白名单仍然要拦注册，而且日志必须直说"窗口不绕过白名单"——
//     用户看不到 403 响应体，只看得到"节点注册不上"，日志不说清就等于没有线索。

import (
	"context"
	"net"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// captureLogger 记录日志语言键，用于断言"哪一条日志被写了"。
type captureLogger struct{ keys []string }

func (c *captureLogger) Info(k string, _ ...any)  { c.keys = append(c.keys, k) }
func (c *captureLogger) Warn(k string, _ ...any)  { c.keys = append(c.keys, k) }
func (c *captureLogger) Error(k string, _ ...any) { c.keys = append(c.keys, k) }

func (c *captureLogger) last() string {
	if len(c.keys) == 0 {
		return ""
	}
	return c.keys[len(c.keys)-1]
}

func TestOpenPasswordlessEnrollWindowFixedTenMinutes(t *testing.T) {
	srv := newWindowTestServer(t)

	// 先留一个口令窗口令牌：-reg 启动同样要执行"重启即关窗"
	if _, err := srv.OpenEnrollWindow(time.Hour, "命令行开窗"); err != nil {
		t.Fatalf("打开口令窗口失败: %v", err)
	}
	if n := windowTokenCount(srv); n != 1 {
		t.Fatalf("前置条件：口令窗口应有 1 条令牌，实际 %d", n)
	}

	st, err := srv.OpenPasswordlessEnrollWindow("命令行 -reg 启动")
	if err != nil {
		t.Fatalf("打开 -reg 免口令窗口失败: %v", err)
	}
	if !st.Open || !st.Passwordless {
		t.Fatalf("窗口应处于免口令开放中，实际 %+v", st)
	}
	if st.Secret != "" {
		t.Fatalf("免口令窗口不应有口令明文，实际 %q", st.Secret)
	}
	if n := windowTokenCount(srv); n != 0 {
		t.Fatalf("-reg 开窗必须吊销残留的口令窗口令牌，实际仍有 %d 条", n)
	}
	// 固定 10 分钟：给 5s 调度余量，多一秒都不行（多出来的就是我们想禁掉的敞口）
	if d := time.Until(st.ExpiresAt); d > DefaultPasswordlessEnrollTTL+time.Second ||
		d < DefaultPasswordlessEnrollTTL-5*time.Second {
		t.Fatalf("-reg 窗口时长应为 %s，实际 %s", DefaultPasswordlessEnrollTTL, d)
	}
	if !srv.PasswordlessEnrollOpen() {
		t.Fatal("窗口开着时 PasswordlessEnrollOpen 应为真")
	}

	// 关窗后必须立刻停止放行（一次性，不能变成后门）
	if err := srv.CloseEnrollWindow("测试关闭"); err != nil {
		t.Fatalf("关闭窗口失败: %v", err)
	}
	if srv.PasswordlessEnrollOpen() {
		t.Fatal("-reg 窗口关闭后不得再放行无口令注册")
	}
}

func TestAllowlistRejectLogExplainsPasswordlessWindow(t *testing.T) {
	srv := newWindowTestServer(t)
	cl := &captureLogger{}
	srv.log = cl
	srv.allowIPs = []string{"10.0.0.1"}

	enrollReq := httptest.NewRequest("POST", PathEnroll, nil)
	enrollReq.RemoteAddr = "192.168.1.9:5555"

	// 窗口没开：通用白名单日志
	srv.logAllowlistReject(enrollReq)
	if got := cl.last(); got != "Ctl.TcpSec-64" {
		t.Fatalf("窗口未开时应记 Ctl.TcpSec-64，实际 %q", got)
	}

	// 免口令窗口期：必须记"窗口不绕过白名单"的那一条
	if _, err := srv.OpenPasswordlessEnrollWindow("测试"); err != nil {
		t.Fatal(err)
	}
	srv.logAllowlistReject(enrollReq)
	if got := cl.last(); got != "Ctl.TcpSec-116" {
		t.Fatalf("免口令窗口期的注册被拒应记 Ctl.TcpSec-116，实际 %q", got)
	}

	// 非注册路由即使窗口开着也用通用日志：这条专用日志只解释"注册为什么被挡"
	other := httptest.NewRequest("POST", PathControl, nil)
	other.RemoteAddr = "192.168.1.9:5555"
	srv.logAllowlistReject(other)
	if got := cl.last(); got != "Ctl.TcpSec-64" {
		t.Fatalf("非注册路由应记 Ctl.TcpSec-64，实际 %q", got)
	}
}

// startFullServerWithAllowlist 起一个带来源 IP 白名单的真实服务端（其余同 startFullServer）。
func startFullServerWithAllowlist(t *testing.T, allow []string) (*Server, string) {
	t.Helper()
	srv, err := NewServer(Config{
		ListenAddr:     "127.0.0.1:0",
		PKIDir:         filepath.Join(t.TempDir(), "pki"),
		AllowSourceIPs: allow,
	}, newTestDispatcher())
	if err != nil {
		t.Fatalf("构造服务端失败: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return srv, ln.Addr().String()
}

// TestPasswordlessEnrollStillHonoursAllowlist 钉住 -reg 最重要的一条安全前提：
//
//	免口令窗口**不会**绕过来源 IP 白名单。白名单非空时，不在表里的节点仍然拿到
//	403 ip_not_allowed（客户端据此给出"去白名单里加地址"的指引），而不是"窗口开了就能注册"。
func TestPasswordlessEnrollStillHonoursAllowlist(t *testing.T) {
	// 白名单里放一个不会匹配 127.0.0.1 的地址：本机注册必须被拦
	srv, addr := startFullServerWithAllowlist(t, []string{"10.255.255.1"})
	if _, err := srv.OpenPasswordlessEnrollWindow("测试 -reg"); err != nil {
		t.Fatalf("打开 -reg 免口令窗口失败: %v", err)
	}

	c := newTestClient(t, addr, RoleScan, "scan-reg-allow", "")
	err := c.EnsureCertificate(context.Background())
	if err == nil {
		t.Fatal("白名单非空时来自非白名单地址的免口令注册必须被拒绝")
	}
	key, _, ok := ErrKey(err)
	if !ok || key != "TcpSec.Client-17" {
		t.Fatalf("应返回白名单专属错误 TcpSec.Client-17（而非笼统 403），实际 key=%q err=%v", key, err)
	}
	if c.HasCertificate() {
		t.Fatal("被白名单拒绝的注册不得落盘任何证书")
	}
}
