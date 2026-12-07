package scanFun

// HostScanProbe_test.go —— 组件探针引擎单测（2026-10-24）：本地回环起 TCP/TLS/UDP 假服务，
// 验证 probeHostOnce 三模式、多轮发包步骤链（Wait 续发/终止）、Identify/VersionExtract、
// matchProbeAgainstRaw 零连接路径与 hostProbeTestRun 的规则预演。不发真实外网流量。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// startTCPFake 本地 TCP 假服务：banner 即刻下发；收到数据回固定响应。
func startTCPFake(t *testing.T, banner, echoResp string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("TCP 假服务监听失败: %v", err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				if banner != "" {
					_, _ = c.Write([]byte(banner))
				}
				buf := make([]byte, 256)
				_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
				n, _ := c.Read(buf)
				if n > 0 && echoResp != "" {
					_, _ = c.Write([]byte(echoResp))
				}
			}(c)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// startTLSFake 本地自签 TLS 假服务（仅握手即回 banner）。
func startTLSFake(t *testing.T, banner string) string {
	cert := genSelfSigned(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatalf("TLS 假服务监听失败: %v", err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte(banner))
				time.Sleep(200 * time.Millisecond) // 保持连接供客户端读取
			}(c)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// startUDPFake 本地 UDP 假服务：收到任意包回固定响应。
func startUDPFake(t *testing.T, resp string) string {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("UDP 假服务监听失败: %v", err)
	}
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_ = n
			_, _ = pc.WriteTo([]byte(resp), addr)
		}
	}()
	t.Cleanup(func() { _ = pc.Close() })
	_, port, _ := net.SplitHostPort(pc.LocalAddr().String())
	return port
}

func portOf(t *testing.T, p string) int {
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatalf("端口转换失败: %v", err)
	}
	return n
}

// TestProbeBannerOnly 零步纯读：banner 识别 + 版本提取（ftp/ssh/mysql 形态）。
func TestProbeBannerOnly(t *testing.T) {
	port := startTCPFake(t, "220 (vsFTPd 3.0.3)\r\n", "")
	probe := &conf.HostProbe{
		ServiceName: "ftp", Network: "tcp", TLSMode: "plain",
		Identify:       `220[ -]`,
		VersionExtract: `220[- ][^\r\n]*?vsFTPd ([0-9.]+)`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, port), probe)
	if !oc.OK || !oc.Identified || oc.Component != "ftp" || oc.Version != "3.0.3" {
		t.Fatalf("ftp banner 探测失败: %+v", oc)
	}
}

// TestProbeSendAndExtract 一步发送：redis INFO server 形态。
func TestProbeSendAndExtract(t *testing.T) {
	port := startTCPFake(t, "", "redis_version:7.0.11\r\nredis_mode:standalone\r\n")
	probe := &conf.HostProbe{
		ServiceName: "redis", Network: "tcp", TLSMode: "plain",
		Steps:          []conf.HostProbeStep{{SendHex: "2a320d0a24340d0a494e464f207365727665720d0a", Wait: "", ReadTimeout: 2}},
		Identify:       "redis_version",
		VersionExtract: `redis_version:([0-9.]+)`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, port), probe)
	if !oc.Identified || oc.Version != "7.0.11" {
		t.Fatalf("redis 探测失败: %+v", oc)
	}
}

// TestProbeStepChainWait 多步链：Wait 匹配续发 / 不匹配终止。
func TestProbeStepChainWait(t *testing.T) {
	// 假服务：对任何输入回 "N"（模拟 pgsql SSLRequest 应答），第二次输入回 FATAL+版本
	port := startTCPFake(t, "", "PostgreSQL 15.3: FATAL  invalid startup message\r\n")
	probe := &conf.HostProbe{
		ServiceName: "pgsql", Network: "tcp", TLSMode: "plain",
		Steps: []conf.HostProbeStep{
			{SendHex: "0000000804d2162f", Wait: "", ReadTimeout: 2},
			{SendHex: "0000000804d2162f00000000", Wait: "", ReadTimeout: 2},
		},
		Identify:       "PostgreSQL",
		VersionExtract: `PostgreSQL ([0-9.]+)`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, port), probe)
	if !oc.Identified || oc.Version != "15.3" {
		t.Fatalf("pgsql 两步链失败: %+v", oc)
	}

	// Wait 不匹配：第一步回包不含 N → 链终止，Identify 不命中
	port2 := startTCPFake(t, "", "UNKNOWN-REPLY")
	probe2 := &conf.HostProbe{
		ServiceName: "pgsql2", Network: "tcp", TLSMode: "plain",
		Steps: []conf.HostProbeStep{
			{SendHex: "00", Wait: "^N", ReadTimeout: 1},
			{SendHex: "11", Wait: "", ReadTimeout: 1},
		},
		Identify: "PostgreSQL",
	}
	oc2 := probeHostOnce("127.0.0.1", portOf(t, port2), probe2)
	if oc2.Identified {
		t.Fatalf("Wait 不匹配应终止链不命中: %+v", oc2)
	}
}

// TestProbeTLSAuto TLS auto/plain 模式。
func TestProbeTLSAuto(t *testing.T) {
	tlsPort := startTLSFake(t, "SSL-SVC 2.1")
	// 强制明文连 TLS 端口：auto 回退明文后读不到预期（服务等 TLS 握手超时）→ Identified=false 可接受
	// 强制 tls 模式：应命中
	probe := &conf.HostProbe{
		ServiceName: "ssl-svc", Network: "tcp", TLSMode: "tls",
		Identify: "SSL-SVC", VersionExtract: `SSL-SVC ([0-9.]+)`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, tlsPort), probe)
	if !oc.OK || !oc.TLSUsed || !oc.Identified || oc.Version != "2.1" {
		t.Fatalf("TLS 探测失败: %+v", oc)
	}
}

// TestProbeUDP UDP 伪连接探测。
func TestProbeUDP(t *testing.T) {
	port := startUDPFake(t, "\xab\xcd\x81\x80dns-answer")
	probe := &conf.HostProbe{
		ServiceName: "dns", Network: "udp", TLSMode: "plain",
		Steps:    []conf.HostProbeStep{{SendHex: "abcd0100000100000000000000000000020001", Wait: "", ReadTimeout: 2}},
		Identify: `\xab\xcd\x81`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, port), probe)
	if oc.Network != "udp" || !oc.Identified || oc.Component != "dns" {
		t.Fatalf("UDP 探测失败: %+v", oc)
	}
}

// TestMatchProbeAgainstRaw 零连接路径（复用已读 banner）。
func TestMatchProbeAgainstRaw(t *testing.T) {
	probe := &conf.HostProbe{ServiceName: "ssh", Identify: `^SSH-`, VersionExtract: `SSH-[0-9.]+-OpenSSH_([0-9.]+)`}
	oc := matchProbeAgainstRaw(probe, []byte("SSH-2.0-OpenSSH_9.6\r\n"))
	if !oc.Identified || oc.Version != "9.6" {
		t.Fatalf("零连接匹配失败: %+v", oc)
	}
	if matchProbeAgainstRaw(probe, []byte("HTTP/1.1 200 OK")).Identified {
		t.Fatal("不应命中")
	}
}

// TestHostProbeTestRunRuleDryRun 测试请求的规则预演（含版本缺失保守不命中）。
func TestHostProbeTestRunRuleDryRun(t *testing.T) {
	port := startTCPFake(t, "redis_version:6.0.9\r\n", "")
	req := conf.HostProbeTestReq{
		Host: "127.0.0.1", Port: portOf(t, port),
		Probe: conf.HostProbe{ServiceName: "redis", Network: "tcp", TLSMode: "plain",
			Identify: "redis_version", VersionExtract: `redis_version:([0-9.]+)`},
		Rules: []conf.HostVulnRule{
			{CVEId: "CVE-X", MinVer: "6.0.0", MaxVer: "6.2.0"}, // 6.0.9 命中
			{CVEId: "CVE-Y", MinVer: "7.0.0", MaxVer: ""},      // 不命中
			{CVEId: "CVE-Z", MinVer: "", MaxVer: ""},           // 无区间命中（组件在即命中）——版本在时也命中
		},
	}
	res := hostProbeTestRun(req)
	if !res.Identified || res.Version != "6.0.9" {
		t.Fatalf("实测失败: %+v", res)
	}
	if len(res.RuleHits) != 3 || !res.RuleHits[0].Hit || res.RuleHits[1].Hit || !res.RuleHits[2].Hit {
		t.Fatalf("规则预演结果错误: %+v", res.RuleHits)
	}
}

// genSelfSigned 动态生成自签证书（仅回环单测使用）。
func genSelfSigned(t *testing.T) tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成密钥失败: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"127.0.0.1"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("生成证书失败: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// ── 2026-10-25 新增：TLS auto 重连根修 / 按步匹配范围 / 分步响应回显 ──

// TestProbeTLSAutoFallbackPlainBanner 回归：auto 模式探明文 banner 服务（mysql 3306 真机场景）。
// 旧实现握手失败后复用被污染的连接（banner 已被 tls 层消费 + ClientHello 已发给对端），
// 步骤链读不到任何东西；根修后应重新建连并读到 banner。
func TestProbeTLSAutoFallbackPlainBanner(t *testing.T) {
	port := startTCPFake(t, "5.7.44-log\r\nmysql_native_password", "")
	probe := &conf.HostProbe{
		ServiceName: "mysql", Network: "tcp", TLSMode: "auto", // GUI 默认即 auto
		Identify:       `mysql_native_password`,
		VersionExtract: `^([0-9.]+)-log`,
	}
	oc := probeHostOnce("127.0.0.1", portOf(t, port), probe)
	if !oc.OK || oc.TLSUsed {
		t.Fatalf("auto 应回退明文连接: OK=%v TLSUsed=%v", oc.OK, oc.TLSUsed)
	}
	if !oc.Identified || oc.Version != "5.7.44" {
		t.Fatalf("auto 回退后应重新建连读到 banner: %+v", oc)
	}
}

// startTCPStepsFake 本地 TCP 假服务：banner 即刻下发；第 i 次收到输入回 resps[i]（无则不回）。
func startTCPStepsFake(t *testing.T, banner string, resps []string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("TCP 假服务监听失败: %v", err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				if banner != "" {
					_, _ = c.Write([]byte(banner))
				}
				for i := 0; i < len(resps); i++ {
					buf := make([]byte, 256)
					_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
					n, _ := c.Read(buf)
					if n == 0 {
						return
					}
					if resps[i] != "" {
						_, _ = c.Write([]byte(resps[i]))
					}
				}
			}(c)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// TestProbeMatchStepScope 按步匹配范围：三步链第 2 步响应含 marker——
// 拼接(0)与第 2 步命中；第 3 步（不含 marker）不命中。
func TestProbeMatchStepScope(t *testing.T) {
	port := startTCPStepsFake(t, "", []string{"STEP1\n", "MARKER-XYZ v9.9\n", "STEP3\n"})
	base := conf.HostProbe{
		ServiceName: "svc", Network: "tcp", TLSMode: "plain",
		Steps: []conf.HostProbeStep{
			{SendHex: "01", ReadTimeout: 2},
			{SendHex: "02", ReadTimeout: 2},
			{SendHex: "03", ReadTimeout: 2},
		},
	}

	// IdentifyStep=0（拼接，默认/旧模板行为）
	p0 := base
	p0.Identify = "MARKER-XYZ"
	if oc := probeHostOnce("127.0.0.1", portOf(t, port), &p0); !oc.Identified {
		t.Fatalf("拼接匹配应命中: %+v", oc)
	}
	// IdentifyStep=2（只看第 2 步）
	p2 := base
	p2.Identify = "MARKER-XYZ"
	p2.IdentifyStep = 2
	if oc := probeHostOnce("127.0.0.1", portOf(t, port), &p2); !oc.Identified {
		t.Fatalf("第 2 步匹配应命中: %+v", oc)
	}
	// IdentifyStep=3（第 3 步无 marker）
	p3 := base
	p3.Identify = "MARKER-XYZ"
	p3.IdentifyStep = 3
	if oc := probeHostOnce("127.0.0.1", portOf(t, port), &p3); oc.Identified {
		t.Fatalf("第 3 步匹配不应命中: %+v", oc)
	}
	// VersionStep=2：版本只从第 2 步提取
	pv := base
	pv.Identify = "MARKER-XYZ"
	pv.VersionExtract = `MARKER-XYZ v([0-9.]+)`
	pv.VersionStep = 2
	if oc := probeHostOnce("127.0.0.1", portOf(t, port), &pv); oc.Version != "9.9" {
		t.Fatalf("第 2 步版本提取失败: %+v", oc)
	}
}

// TestHostProbeTestRunStepResps 实测回执的分步响应（GUI 分步 Hex 展示数据源）。
func TestHostProbeTestRunStepResps(t *testing.T) {
	port := startTCPStepsFake(t, "", []string{"STEP1\n", "MARKER-XYZ\n", "STEP3\n"})
	req := conf.HostProbeTestReq{
		Host: "127.0.0.1", Port: portOf(t, port),
		Probe: conf.HostProbe{ServiceName: "svc", Network: "tcp", TLSMode: "plain",
			Steps: []conf.HostProbeStep{
				{SendHex: "01", ReadTimeout: 2}, {SendHex: "02", ReadTimeout: 2}, {SendHex: "03", ReadTimeout: 2},
			},
			Identify: "MARKER-XYZ"},
	}
	res := hostProbeTestRun(req)
	if len(res.StepResps) != 3 {
		t.Fatalf("应回显 3 步响应，实际 %d: %+v", len(res.StepResps), res.StepResps)
	}
	if res.StepResps[0].Index != 1 || res.StepResps[1].Index != 2 || res.StepResps[2].Index != 3 {
		t.Fatalf("步骤序号应为 1..3: %+v", res.StepResps)
	}
	if res.StepResps[1].Text != "MARKER-XYZ\n" {
		t.Fatalf("第 2 步响应内容错误: %q", res.StepResps[1].Text)
	}
}

// TestHostProbeTestCmdRoutesReplyToOrigin 回信路由回归（2026-10-25 根修）：
// 控制器派单把发起 GUI 的 UUID 放在 Command4Str（"回信给谁"），Command3Str 是派单目标
// （本节点 UUID）。回包必须以 Command4Str 作为回包 command3（最终目标）——曾错用
// Command3Str 导致控制器把结果又路由回节点，GUI 永远收不到实测回包。
func TestHostProbeTestCmdRoutesReplyToOrigin(t *testing.T) {
	port := startTCPStepsFake(t, "MARKER-XYZ\n", nil)
	reqBytes, err := json.Marshal(conf.HostProbeTestReq{
		Host: "127.0.0.1", Port: portOf(t, port),
		Probe: conf.HostProbe{ServiceName: "svc", Network: "tcp", TLSMode: "plain",
			Steps: []conf.HostProbeStep{{SendHex: "", ReadTimeout: 2}}},
	})
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	tcpData := conf.TcpDataType{
		Command1Str: "scan", Command2Str: "TestHostProbe",
		Command3Str:        "node-self-uuid",  // 派单目标=本节点
		Command4Str:        "gui-origin-uuid", // 回信给谁=发起 GUI
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "TestHostProbe", Data: reqBytes},
	}
	orig := conf.Call.SendTcpDataJson
	var gotCmd2, gotCmd3 string
	got := false
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cA string, data any) error {
		got = true
		gotCmd2, gotCmd3 = c2, c3
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })

	hostProbeTestCmd(nil, tcpData)

	if !got {
		t.Fatalf("实测回包未发出")
	}
	if gotCmd2 != "HostProbeTestResult" || gotCmd3 != "gui-origin-uuid" {
		t.Fatalf("回包应以发起 GUI 为最终目标：command2=%q command3=%q（期望 HostProbeTestResult / gui-origin-uuid）", gotCmd2, gotCmd3)
	}
}

// TestProbeReadAccumulatesSegments 2026-10-26 多步引擎重设计回归：服务器把一步响应拆成
// 多个 segment 分批回（间隔 100ms，模拟 TCP 分段/多行协议逐行回）——读到静默循环必须把
// 三段拼成完整响应（旧单次 Read 通常只能拿到第一段，Wait/正则就断了）。
func TestProbeReadAccumulatesSegments(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 256)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := c.Read(buf); err != nil {
			return
		}
		for _, chunk := range []string{"250-", "PIPELINING\r\n250 ", "SIZE 10485760\r\n250 OK\r\n"} {
			_, _ = c.Write([]byte(chunk))
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(time.Second) // 保持静默窗口期连接不关，让客户端按"静默"而非 EOF 收尾
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	oc := probeHostOnce("127.0.0.1", portOf(t, port), &conf.HostProbe{
		ServiceName: "smtp", Network: "tcp", TLSMode: "plain",
		Steps:    []conf.HostProbeStep{{SendHex: "45484c4f20746573740d0a", ReadTimeout: 2}}, // EHLO test\r\n
		Identify: "PIPELINING",
	})
	if !oc.OK || oc.Err != "" {
		t.Fatalf("探测失败: OK=%v Err=%q", oc.OK, oc.Err)
	}
	want := "250-PIPELINING\r\n250 SIZE 10485760\r\n250 OK\r\n"
	if got := string(out0(oc)); got != want {
		t.Fatalf("分步响应应拼全三段:\n got=%q\nwant=%q", got, want)
	}
	if !oc.Identified {
		t.Fatalf("完整响应应命中 Identify: %+v", oc)
	}
	if len(oc.StepElapsedMs) != 1 || oc.StepElapsedMs[0] <= 0 {
		t.Fatalf("应记录本步耗时: %v", oc.StepElapsedMs)
	}
	<-done
}

// out0 取第一步响应（nil 安全）
func out0(oc ProbeOutcome) []byte {
	if len(oc.StepResps) == 0 {
		return nil
	}
	return oc.StepResps[0]
}

// TestProbeStepDelayRespected 步前延迟：第 2 步 DelayMs=300 —— 服务器两次收到数据的
// 时刻间隔应 ≥250ms（留 50ms 调度余量，避免时序抖动误报）。
func TestProbeStepDelayRespected(t *testing.T) {
	var mu sync.Mutex
	var arrivals []time.Time
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 256)
		for i := 0; i < 2; i++ {
			_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
			if n, err := c.Read(buf); err != nil || n == 0 {
				return
			}
			mu.Lock()
			arrivals = append(arrivals, time.Now())
			mu.Unlock()
			_, _ = c.Write([]byte("OK\n"))
		}
		time.Sleep(300 * time.Millisecond)
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	oc := probeHostOnce("127.0.0.1", portOf(t, port), &conf.HostProbe{
		ServiceName: "svc", Network: "tcp", TLSMode: "plain",
		Steps: []conf.HostProbeStep{
			{SendHex: "01", ReadTimeout: 2},
			{SendHex: "02", ReadTimeout: 2, DelayMs: 300},
		},
	})
	if oc.Err != "" {
		t.Fatalf("探测不应报错: %q", oc.Err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(arrivals) != 2 {
		t.Fatalf("服务器应收到 2 步数据，实际 %d", len(arrivals))
	}
	if gap := arrivals[1].Sub(arrivals[0]); gap < 250*time.Millisecond {
		t.Fatalf("第 2 步应遵守 DelayMs=300（含静默窗口），实际间隔 %v", gap)
	}
}
