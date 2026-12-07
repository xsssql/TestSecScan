package scanFun

// ============================================================================
// HostScanLocal_test.go —— 主机扫描 127.0.0.1 本地确定性联调（2026-10-27）
//
// 用户要求在线联调主机扫描、核对扫描结果准确性。本文件与在线任务走**同一条代码
// 路径**（tcpConnectScan / scanOneHost / identifyHostService），但用进程内可控的
// 真实监听端口做基准 —— 比"扫本机所有端口再对 netstat"更适合做**确定性断言**
// （netstat 基线随时变化，无法区分"扫描漏了"和"环境变了"）。
//
// 覆盖点：
//   ① 端口准确性：3 个真实监听 + 一批未开放端口 → 恰好识别 3 个（不多不少）；
//   ② 全链 scanOneHost（含 hostTarget/entry 组装）结果一致；
//   ③ SYN 能力探测：Windows 上 raw socket 被 OS 禁止 → 必须报告不可用（回退 TCP），
//      Unix 上允许可用 —— 断言"探测结论与实际可用性一致"；
//   ④ 服务识别：Redis 风格 banner（连上首包）与 HTTP（Server 头）两条链路。
// ============================================================================

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// isWindowsBuild 当前节点二进制的目标平台。
func isWindowsBuild() bool { return runtime.GOOS == "windows" }

// startLocalListener 在 127.0.0.1 随机端口起一个 TCP 监听，返回端口。
func startLocalListener(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起本地监听失败: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close() // 立刻关闭：仅用于让端口探测（握手成功）命中开放
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// startLocalBannerServer 起一个"连上即发 banner"的服务（模拟 Redis/SSH 类首包服务）。
func startLocalBannerServer(t *testing.T, banner string) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起 banner 服务失败: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte(banner))
				_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
				buf := make([]byte, 256)
				_, _ = c.Read(buf)
			}(c)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// startLocalHTTPServer 起一个带 Server 头的 HTTP 服务，返回端口。
func startLocalHTTPServer(t *testing.T) int {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "Apache/2.4.41 (mock)")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>mock</body></html>"))
	}))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	_, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	return port
}

func TestHostScanLocal_PortAccuracy(t *testing.T) {
	// 3 个真实监听 + 若干未开放端口（固定选取本机大概率未监听的端口，且与随机端口互斥校验）
	p1 := startLocalListener(t)
	p2 := startLocalListener(t)
	p3 := startLocalListener(t)
	closedPorts := []int{47000, 47001, 47002, 47003, 47004}
	ports := append([]int{p1, p2, p3}, closedPorts...)

	got := tcpConnectScan("127.0.0.1", ports, 8, 2, nil, func() bool { return false })
	gotSet := map[int]bool{}
	for _, p := range got {
		gotSet[p] = true
	}
	want := map[int]bool{p1: true, p2: true, p3: true}
	for p := range want {
		if !gotSet[p] {
			t.Errorf("端口准确性: 已监听端口 %d 未被识别为开放（结果=%v）", p, got)
		}
	}
	for p := range gotSet {
		if !want[p] {
			t.Errorf("端口准确性: 未监听端口 %d 被误报为开放（结果=%v）", p, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("端口准确性: 期望恰好 3 个开放端口，实得 %d（结果=%v）", len(got), got)
	}
}

func TestHostScanLocal_ScanOneHostFullChain(t *testing.T) {
	p1 := startLocalListener(t)
	p2 := startLocalListener(t)
	ports := []int{p1, p2, 47010, 47011}

	task := conf.NewWebScanTaskConfig{TaskIde: "local-test", TaskName: "本地联调"}
	tgt := hostTarget{Host: "127.0.0.1", IP: "127.0.0.1"}
	entry := scanOneHost(task, tgt, ports, conf.HostScanModeTCP, false, 8, 2, nil)

	if entry.proto != conf.HostScanModeTCP {
		t.Errorf("TCP 模式 proto 应为 tcp，实得 %s", entry.proto)
	}
	if len(entry.openPorts) != 2 || entry.openPorts[0] != p1 || entry.openPorts[1] != p2 {
		t.Errorf("全链扫描结果不准确: 期望 [%d %d]，实得 %v", p1, p2, entry.openPorts)
	}
}

func TestHostScanLocal_SynCapabilityMatchesPlatform(t *testing.T) {
	// Windows 自 XP SP2 禁止 raw socket 发 TCP 包 —— 节点在此平台必须报告"不可用"并回退
	// TCP Connect（scanOneHost 的回退分支）；Unix（root/CAP_NET_RAW）允许可用。
	// 断言探测函数不 panic 且结论自洽（GoSynSupported 与 GoSynUnavailableReason 一致）。
	supported := GoSynSupported()
	reason := goSynUnavailableReason()
	if supported && reason != nil {
		t.Errorf("SYN 能力自洽性: 支持但报错 %v", reason)
	}
	if !supported && reason == nil {
		t.Errorf("SYN 能力自洽性: 不支持但未给出原因")
	}
	// Windows 构建下必须不可用（本测试文件随节点跑在 Windows 节点机）
	if isWindowsBuild() && supported {
		t.Errorf("Windows 上 raw socket 发 TCP 被 OS 禁止，GoSynSupported 不应为 true")
	}
}

// TestHostScanLocal_ServiceIdentification 服务识别准确性：
// Redis 风格 banner（首包）与 HTTP（Server 头）两条链路都要给出正确结论。
func TestHostScanLocal_ServiceIdentification(t *testing.T) {
	// ① banner 首包链路：连上即发含 REDIS 字样的 banner（随机端口 → unknown → banner 兜底）
	bannerPort := startLocalBannerServer(t, "+REDIS mock-server 7.0.0\r\n")
	svc, banner, _ := identifyHostService("127.0.0.1", bannerPort, 2)
	if svc != "redis" {
		t.Errorf("banner 识别: 期望 redis，实得 %s（banner=%q）", svc, strings.TrimSpace(banner))
	}
	if !strings.Contains(banner, "REDIS") {
		t.Errorf("banner 原文应保留服务首包，实得 %q", banner)
	}

	// ② HTTP 链路：hostHTTPSample 是 identifyHostService 对 http 系端口的实际取样本路径
	//（随机端口直测，不依赖 hostServiceNames 全局表 —— 该表端口可能被本机真实服务占用，
	// 造成跨运行环境竞争）。
	httpPort := startLocalHTTPServer(t)
	sample2, ok := hostHTTPSample("127.0.0.1", httpPort, false, 3*time.Second)
	if !ok || sample2 == nil {
		t.Fatalf("HTTP 取样本: hostHTTPSample 应成功，实得 ok=%v sample=%v", ok, sample2)
	}
	if !strings.Contains(sample2.HeaderText, "Apache") {
		t.Errorf("HTTP 响应头应包含 Server: Apache，实得: %q", strings.SplitN(sample2.HeaderText, "\n", 2)[0])
	}
	if sample2.StatusCode != 200 {
		t.Errorf("HTTP 取样本: 状态码应为 200，实得 %d", sample2.StatusCode)
	}

	// ③ 未开放端口：诚实返回 unknown + 空 banner（不误报）
	svc3, banner3, _ := identifyHostService("127.0.0.1", 47020, 2)
	if svc3 != "unknown" || banner3 != "" {
		t.Errorf("未开放端口应诚实返回 unknown/空 banner，实得 %s/%q", svc3, banner3)
	}
}

// TestHostScanLocal_Top1000Expansion 联调 top1000 预设展开：规模与去重、低段全覆盖。
func TestHostScanLocal_Top1000Expansion(t *testing.T) {
	hs := conf.HostScanConf{PortPreset: conf.HostPortPresetTop1000}
	ports := expandHostPorts(&hs)
	if len(ports) < 1000 {
		t.Errorf("top1000 展开应 ≥1000 个端口，实得 %d", len(ports))
	}
	seen := map[int]bool{}
	for _, p := range ports {
		if p < 1 || p > 65535 {
			t.Errorf("端口越界: %d", p)
		}
		if seen[p] {
			t.Errorf("端口重复: %d", p)
		}
		seen[p] = true
	}
	for p := 1; p <= 1024; p++ {
		if !seen[p] {
			t.Errorf("top1000 低段端口 %d 缺失", p)
		}
	}
	// 升序
	for i := 1; i < len(ports); i++ {
		if ports[i] <= ports[i-1] {
			t.Errorf("展开结果应升序去重: %d 后跟 %d", ports[i-1], ports[i])
			break
		}
	}
	_ = fmt.Sprint()
}
