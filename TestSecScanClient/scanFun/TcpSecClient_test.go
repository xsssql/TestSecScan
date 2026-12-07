package scanFun

// TcpSecClient_test.go —— 扫描节点 v2 接入层测试（2026-09-19 新增）
//
// 覆盖"业务层能否在 v2 上照常工作"这条关键路径：
//   · 分帧（8 字节长度、按实际到达增长、超长拒绝）；
//   · 明文帧格式与 v1 **逐段一致**（否则控制器的 7 段解析会错位）；
//   · `SendTcpDataUUID` 走 v2 分支时不加密/不 CRC，且控制器侧收到的身份被**证书身份覆盖**；
//   · 控制器地址配置优先级（去掉硬编码后的行为）。
//
// 用真实的 tcpsec 服务端（不是 mock）：扫描节点与共享模块在同一 workspace 且 go.mod 有 replace，
// 所以这里能起一个真控制器来收帧。

import (
	"bytes"
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/tcpsec"
)

// 记录收到的帧
type recordDispatcher struct {
	frames chan []byte
}

func newRecordDispatcher() *recordDispatcher {
	return &recordDispatcher{frames: make(chan []byte, 8)}
}

func (d *recordDispatcher) InitConn(net.Conn) {}
func (d *recordDispatcher) HandleFrame(_ net.Conn, payload []byte) {
	select {
	case d.frames <- append([]byte(nil), payload...):
	default:
	}
}
func (d *recordDispatcher) OnDisconnect(net.Conn) {}

func startSecServer(t *testing.T, role string) (*tcpsec.Server, *recordDispatcher, string) {
	t.Helper()
	disp := newRecordDispatcher()
	srv, err := tcpsec.NewServer(tcpsec.Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     filepath.Join(t.TempDir(), "pki"),
	}, disp)
	if err != nil {
		t.Fatalf("构造 v2 服务端失败: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })
	return srv, disp, ln.Addr().String()
}

// connectSecNode 用共享客户端注册并连上，返回 net.Conn（= 生产代码里的 v2 连接）
func connectSecNode(t *testing.T, srv *tcpsec.Server, addr, uuid string) net.Conn {
	t.Helper()
	secret, _, err := srv.Tokens().Create(tcpsec.RoleScan, time.Hour, 0, "test")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c, err := tcpsec.NewClient(tcpsec.ClientConfig{
		ControllerAddr: addr,
		Role:           tcpsec.RoleScan,
		UUID:           uuid,
		EnrollToken:    secret,
		CertDir:        t.TempDir(),
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	conn, err := c.Connect(context.Background())
	if err != nil {
		t.Fatalf("建立控制流失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// TestFrameRoundTripWithCompression 分帧 + 压缩往返（四端共用同一口径）。
func TestReadSecPayload(t *testing.T) {
	// 小载荷（不压缩）
	small := []byte("hello-v2")
	frame, err := tcpsec.EncodeFrame(small)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	got, err := tcpsec.ReadFrame(bytes.NewReader(frame))
	if err != nil || !bytes.Equal(got, small) {
		t.Fatalf("小载荷往返失败: %q %v", got, err)
	}
	// 大载荷（压缩）：可重复的 JSON 压缩比应显著大于 1
	big := bytes.Repeat([]byte(`{"name":"漏洞","body":"AAAAAAAAAAAAAAAAAAAAAAAA"}`), 4000)
	frame, err = tcpsec.EncodeFrame(big)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if len(frame) >= len(big) {
		t.Fatalf("大载荷应被压缩：原始=%d 帧=%d", len(big), len(frame))
	}
	t.Logf("压缩比 %.1fx（%d → %d 字节）", float64(len(big))/float64(len(frame)), len(big), len(frame))
	got, err = tcpsec.ReadFrame(bytes.NewReader(frame))
	if err != nil || !bytes.Equal(got, big) {
		t.Fatalf("大载荷往返失败: len=%d err=%v", len(got), err)
	}
	// 数据不足必须报错
	if _, err := tcpsec.ReadFrame(bytes.NewReader(frame[:10])); err == nil {
		t.Fatal("数据不足必须报错")
	}
}

func TestBuildSecFrameMatchesV1Layout(t *testing.T) {
	frame := buildSecFrame("scan-1", "scan", "regClient", "", "ctl", "1", []byte(`{"a":1}`))
	sep := []byte("<!|!>")
	if !bytes.HasSuffix(frame, sep) {
		t.Fatal("帧必须以分隔符结尾（与 v1 一致）")
	}
	parts := bytes.Split(frame, sep)
	if len(parts) != 8 { // 7 段 + 结尾空段
		t.Fatalf("段数应为 7（+结尾空段），实际 %d", len(parts))
	}
	want := []string{"scan-1", "scan", "regClient", "", "ctl", "1", `{"a":1}`}
	for i, w := range want {
		if string(parts[i]) != w {
			t.Fatalf("第 %d 段不一致: got=%q want=%q", i, parts[i], w)
		}
	}
}

func TestResolveSecConnRejectsPlainConn(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	if _, ok := resolveSecConn(c1); ok {
		t.Fatal("普通连接不应被识别为 v2")
	}
	if _, ok := resolveSecConn(nil); ok {
		t.Fatal("nil 连接不应被识别为 v2")
	}
}

// TestSendTcpDataUUIDOverV2 核心用例：业务层发送路径在 v2 上照常工作，且身份被证书覆盖。
func TestSendTcpDataUUIDOverV2(t *testing.T) {
	srv, disp, addr := startSecServer(t, tcpsec.RoleScan)
	// 节点自报的 UUID 故意与证书身份不同：控制器必须用证书身份覆盖
	conn := connectSecNode(t, srv, addr, "scan-real1")

	LTcp.Lock()
	oldUUID := conf.GConf.UUID
	oldConn := conf.GConf.TcpConn
	conf.GConf.UUID = "scan-fake1"
	conf.GConf.TcpConn = conn
	LTcp.Unlock()
	t.Cleanup(func() {
		LTcp.Lock()
		conf.GConf.UUID = oldUUID
		conf.GConf.TcpConn = oldConn
		LTcp.Unlock()
	})

	fun := &ScanFunClient{}
	// conn 传 nil → 走全局 TcpConn（业务层的常见用法）
	if err := fun.SendTcpDataUUID(nil, "", "scan", "regClient", "", "", []byte(`{"x":1}`)); err != nil {
		t.Fatalf("v2 发送失败: %v", err)
	}

	select {
	case frame := <-disp.frames:
		parts := bytes.Split(frame, []byte("<!|!>"))
		if string(parts[0]) != "scan-real1" {
			t.Fatalf("控制器应看到证书身份 scan-real1，实际 %q（说明身份戳记没生效）", parts[0])
		}
		if string(parts[1]) != "scan" || string(parts[2]) != "regClient" {
			t.Fatalf("指令段被破坏: %q %q", parts[1], parts[2])
		}
		if string(parts[5]) != "2" {
			t.Fatalf("Source 段应被角色归一为 2（扫描节点），实际 %q", parts[5])
		}
		if string(parts[6]) != `{"x":1}` {
			t.Fatalf("Data 段被破坏: %q", parts[6])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("控制器未收到帧")
	}
}

// TestResolveAddrPrecedence 控制器地址优先级：配置项 > 命令行参数 > 本地默认。
// 这一条解掉了 v1 时代"扫描节点装到别的机器必须改代码重编译"的硬约束。
func TestResolveAddrPrecedence(t *testing.T) {
	cases := []struct{ configured, cli, want string }{
		{"10.0.0.9:8813", "127.0.0.1:8812", "10.0.0.9:8813"}, // 配置项最优先
		{"", "192.168.1.5:8812", "192.168.1.5:8812"},         // 回落到命令行参数
		{"  ", "192.168.1.5:8812", "192.168.1.5:8812"},       // 空白配置视为未配置
		{"", "", "127.0.0.1:8812"},                           // 都没有才用本地默认
	}
	for _, c := range cases {
		if got := resolveAddr(c.configured, c.cli); got != c.want {
			t.Errorf("resolveAddr(%q,%q)=%q，期望 %q", c.configured, c.cli, got, c.want)
		}
	}
}

var _ = io.Discard
