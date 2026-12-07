package aiFun

// TcpSecClient_test.go —— AiAgent v2 接入层测试（2026-09-19 新增）
//
// 与扫描节点的 `scanFun/TcpSecClient_test.go` 同构：验证分帧、明文帧格式（来源段为 "3"）、
// 以及**业务层发送路径在 v2 上照常工作且身份被证书覆盖**。
// 用真实 tcpsec 服务端收帧（不是 mock）。

import (
	"bytes"
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/tcpsec"
)

type recordDispatcher struct {
	frames chan []byte
	conns  chan net.Conn
	gone   chan net.Conn
}

func newRecordDispatcher() *recordDispatcher {
	return &recordDispatcher{
		frames: make(chan []byte, 8),
		conns:  make(chan net.Conn, 8),
		gone:   make(chan net.Conn, 8),
	}
}

func (d *recordDispatcher) InitConn(conn net.Conn) {
	select {
	case d.conns <- conn:
	default:
	}
}
func (d *recordDispatcher) HandleFrame(_ net.Conn, payload []byte) {
	select {
	case d.frames <- append([]byte(nil), payload...):
	default:
	}
}
func (d *recordDispatcher) OnDisconnect(conn net.Conn) {
	select {
	case d.gone <- conn:
	default:
	}
}

func startSecServerWithConfig(t *testing.T, cfg tcpsec.Config) (*tcpsec.Server, *recordDispatcher, string) {
	t.Helper()
	disp := newRecordDispatcher()
	cfg.ListenAddr = "127.0.0.1:0"
	cfg.PKIDir = filepath.Join(t.TempDir(), "pki")
	srv, err := tcpsec.NewServer(cfg, disp)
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

func startSecServer(t *testing.T) (*tcpsec.Server, *recordDispatcher, string) {
	return startSecServerWithConfig(t, tcpsec.Config{})
}

func connectSecAgent(t *testing.T, srv *tcpsec.Server, addr, uuid string) net.Conn {
	t.Helper()
	secret, _, err := srv.Tokens().Create(tcpsec.RoleAI, time.Hour, 0, "test")
	if err != nil {
		t.Fatalf("创建令牌失败: %v", err)
	}
	c, err := tcpsec.NewClient(tcpsec.ClientConfig{
		ControllerAddr: addr,
		Role:           tcpsec.RoleAI,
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
func TestReadSecPayloadAgent(t *testing.T) {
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

func TestBuildSecFrameAgentSourceIsThree(t *testing.T) {
	frame := buildSecFrame("ai-1", "aiagent", "regClient", "", "ctl", "3", []byte(`{"a":1}`))
	sep := []byte("<!|!>")
	parts := bytes.Split(frame, sep)
	if len(parts) != 8 {
		t.Fatalf("段数应为 7（+结尾空段），实际 %d", len(parts))
	}
	want := []string{"ai-1", "aiagent", "regClient", "", "ctl", "3", `{"a":1}`}
	for i, w := range want {
		if string(parts[i]) != w {
			t.Fatalf("第 %d 段不一致: got=%q want=%q", i, parts[i], w)
		}
	}
}

func TestResolveSecConnAgentRejectsPlainConn(t *testing.T) {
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

// TestSendTcpDataUUIDOverV2Agent 业务层发送路径在 v2 上工作，且身份被证书覆盖。
func TestSendTcpDataUUIDOverV2Agent(t *testing.T) {
	srv, disp, addr := startSecServer(t)
	conn := connectSecAgent(t, srv, addr, "ai-real1")

	LTcp.Lock()
	oldUUID := conf.GConf.UUID
	oldConn := conf.GConf.TcpConn
	conf.GConf.UUID = "ai-fake1"
	conf.GConf.TcpConn = conn
	LTcp.Unlock()
	t.Cleanup(func() {
		LTcp.Lock()
		conf.GConf.UUID = oldUUID
		conf.GConf.TcpConn = oldConn
		LTcp.Unlock()
	})

	fun := &AiFunClient{}
	if err := fun.SendTcpDataUUID(nil, "", "aiagent", "AiAgentProgress", "", "", []byte(`{"p":1}`)); err != nil {
		t.Fatalf("v2 发送失败: %v", err)
	}

	select {
	case frame := <-disp.frames:
		parts := bytes.Split(frame, []byte("<!|!>"))
		if string(parts[0]) != "ai-real1" {
			t.Fatalf("控制器应看到证书身份 ai-real1，实际 %q", parts[0])
		}
		if string(parts[1]) != "aiagent" || string(parts[2]) != "AiAgentProgress" {
			t.Fatalf("指令段被破坏: %q %q", parts[1], parts[2])
		}
		if string(parts[5]) != "3" {
			t.Fatalf("Source 段应被角色归一为 3（AiAgent），实际 %q", parts[5])
		}
		if string(parts[6]) != `{"p":1}` {
			t.Fatalf("Data 段被破坏: %q", parts[6])
		}
	}
}

func TestAiV2AllowSourceIPsAndReconnect(t *testing.T) {
	srv, disp, addr := startSecServerWithConfig(t, tcpsec.Config{AllowSourceIPs: []string{"127.0.0.1/32"}})
	secret, _, err := srv.Tokens().Create(tcpsec.RoleAI, time.Hour, 0, "allowlist")
	if err != nil {
		t.Fatal(err)
	}
	client, err := tcpsec.NewClient(tcpsec.ClientConfig{ControllerAddr: addr, Role: tcpsec.RoleAI, UUID: "ai-lifecycle", EnrollToken: secret, CertDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EnsureCertificate(context.Background()); err != nil {
		t.Fatalf("allowed source should enroll: %v", err)
	}
	first, err := client.Connect(context.Background())
	if err != nil {
		t.Fatalf("allowed source should connect: %v", err)
	}
	serverFirst := <-disp.conns
	if !srv.DisconnectNode("ai-lifecycle") {
		t.Fatal("DisconnectNode should close active control stream")
	}
	select {
	case <-disp.gone:
	case <-time.After(3 * time.Second):
		t.Fatal("control disconnect did not reach dispatcher cleanup")
	}
	_ = first.Close()
	second, err := client.Connect(context.Background())
	if err != nil {
		t.Fatalf("client should reconnect: %v", err)
	}
	defer second.Close()
	if <-disp.conns == serverFirst {
		t.Fatal("reconnect should establish a new control stream")
	}
}

func TestAiV2AllowSourceIPsRejectsEnrollment(t *testing.T) {
	srv, _, addr := startSecServerWithConfig(t, tcpsec.Config{AllowSourceIPs: []string{"192.0.2.1"}})
	secret, _, err := srv.Tokens().Create(tcpsec.RoleAI, time.Hour, 0, "denylist")
	if err != nil {
		t.Fatal(err)
	}
	client, err := tcpsec.NewClient(tcpsec.ClientConfig{ControllerAddr: addr, Role: tcpsec.RoleAI, UUID: "ai-denied", EnrollToken: secret, CertDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EnsureCertificate(context.Background()); err == nil {
		t.Fatal("source outside AllowSourceIPs must be rejected")
	} else if key, _, ok := tcpsec.ErrKey(err); !ok || key != "TcpSec.Client-17" {
		t.Fatalf("expected keyed allowlist rejection, got %v", err)
	}
}
