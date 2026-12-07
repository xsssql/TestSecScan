package scanVuln

// dnslogIntranetFix_test.go —— 内网（ConnectSuccess=false）vuln-000008 检测修复护栏（2026-11-18）
//
// 背景（用户实测：内网 SSRF/Log4j 类快速 DNS 回调检测不出来）：
//  1. oracle 反查固定查 `v{marker}.{root}`，同一名字轮询多次——上游路由/企业 resolver
//     无视 TTL=0 强制最小 TTL 缓存后，第一次"没见过"（127.0.0.1）应答被缓存，
//     后续反查全部命中缓存 → oracle 永远判否 → 内网根本报不出漏洞。
//  2. 反查等待窗口只有 5 秒，内网解析链路（目标 resolver → 上游路由 → 反连服务器）
//     经常超过 5 秒，过早反查得到"没见过"。
//  3. 首轮无延时的快速回调场景只对第一个注入点发探针就返回——其余参数根本没生成
//     临时域名（每参数一个全新子域是 DNS 缓存穿透的前提：解析过的域名不会再到
//     反连服务器查询）。
//
// 本文件钉住修复口径：
//   - dnsLogOracleWait 默认 15 秒（源码护栏）；
//   - oracle 反查域名每次带全新随机 nonce 第二标签（同一 marker 两次反查名字不同）；
//   - 离线扫描对**每个注入点**各发一个独立子域探针并登记反查；
//   - 端到端：假反连 DNS（真实 DNS 协议，probe 记录 / v 通道应答 10.10.10.2）
//     + ssrf.php 模拟目标 → 内网配置下 Scanner 必须报出 vuln-000008。

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"golang.org/x/net/dns/dnsmessage"
)

// TestDnsLogOracleWaitDefaultAtLeast15s 源码护栏：oracle 反查默认等待窗口必须 ≥15 秒
// （用户实测口径；变量允许单测调小，但源码默认值不得回退）。
func TestDnsLogOracleWaitDefaultAtLeast15s(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	src, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "dnslogOffline.go"))
	if err != nil {
		t.Fatalf("读取 dnslogOffline.go 失败: %v", err)
	}
	s := string(src)
	if !strings.Contains(s, "dnsLogOracleWait = 15 * time.Second") {
		t.Fatal("dnsLogOracleWait 默认值必须为 15 秒（内网解析链路 5 秒不够，见 dnslogIntranetFix_test.go 头注释）")
	}
	if strings.Contains(s, "dnsLogOracleWait = 5 * time.Second") {
		t.Fatal("dnsLogOracleWait 不得回退为 5 秒")
	}
}

// TestDnsLogOracleSeenNonceCacheBust 反查域名必须带全新随机 nonce 第二标签：
// 同一 marker 两次反查的查询名必须不同（防上游路由/resolver 对 TTL=0 应答做最小 TTL
// 缓存后 oracle 永远判否），且名字仍为 v{marker}.{nonce}.{root} 形态（服务端只取首标签）。
func TestDnsLogOracleSeenNonceCacheBust(t *testing.T) {
	var mu sync.Mutex
	var queried []string
	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		mu.Lock()
		queried = append(queried, domain)
		mu.Unlock()
		return []string{dnsLogOracleSeenIP}, nil
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	const marker, root = "oracleab", "d.test"
	if !dnsLogOracleSeen(marker, root) || !dnsLogOracleSeen(marker, root) {
		t.Fatal("应答 10.10.10.2 时 dnsLogOracleSeen 应返回 true")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queried) < 2 {
		t.Fatalf("应发起 2 次反查，实际 %d", len(queried))
	}
	for _, name := range queried {
		labels := strings.Split(name, ".")
		if len(labels) < 3 {
			t.Fatalf("反查名应至少 3 段（v{marker}.{nonce}.{root}），实际 %q", name)
		}
		if labels[0] != "v"+marker {
			t.Fatalf("首标签应为 v{marker}，实际 %q", labels[0])
		}
		if len(labels[1]) < 6 {
			t.Fatalf("nonce 标签应 ≥6 位随机字符，实际 %q", labels[1])
		}
		if !strings.HasSuffix(name, "."+root) {
			t.Fatalf("反查名应以根域结尾，实际 %q", name)
		}
	}
	if queried[0] == queried[1] {
		t.Fatalf("同一 marker 两次反查的查询名必须不同（nonce 缓存穿透），实际都是 %q", queried[0])
	}
}

// TestDnsLogScanOfflineProbesEveryTargetOnce 关键回归：快速回调（无延时）场景下，
// 离线扫描也必须对**每个注入点**各发一个独立子域探针并登记 oracle 反查——
// 每参数全新域名，而不是只探第一个参数就返回。
func TestDnsLogScanOfflineProbesEveryTargetOnce(t *testing.T) {
	dnsLogProbeStore.Lock()
	dnsLogProbeStore.items = nil
	dnsLogProbeStore.Unlock()

	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform:       "DNSLog",
		ConnectSuccess: false,
		DnslogRoot:     "d.test",
		Payloads:       []string{"http://TestSecScan/x"},
	})()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok")) // 快速响应：延时判定不成立
	}))
	defer srv.Close()

	oldWait := dnsLogOracleWait
	dnsLogOracleWait = 100 * time.Millisecond
	defer func() { dnsLogOracleWait = oldWait }()

	oldLookup := dnsLogLookupIPFn
	var mu sync.Mutex
	var queried []string
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		mu.Lock()
		queried = append(queried, domain)
		mu.Unlock()
		return []string{dnsLogOracleNotSeenIP}, nil // 未命中，不触发确认
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	form := &conf.VulnFormYaml{
		VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high",
	}
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         form,
		// 注意：url 参数值必须 URL 编码——buildRequestFromFlow 的防线是"完整地址恰好
		// 一个 ://"，参数值里的裸 http:// 会让整包退化成域名根路径（真实抓包同样编码）
		Flow:             &conf.HttpCapturedFlow{URL: srv.URL + "/?id=1&url=http%3A%2F%2F127.0.0.1%3A1%2F", Method: "GET"},
		TaskIde:          "task-offline-everytarget",
		UUID:             "uuid-offline-everytarget",
		Timeout:          10,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	defer sc.Close()

	if _, found := sc.dnsLogScanOffline(); found {
		t.Fatal("无延时、oracle 未命中时不应认定漏洞")
	}

	// 等两个注入点的 oracle 反查都被登记执行
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(queried)
		mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("两个注入点都应登记 oracle 反查（≥2 次），实际 %d", n)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 探针存储：每个注入点一条，marker/DnsLogDomain 全部不同（DNS 缓存穿透前提）
	dnsLogProbeStore.Lock()
	markers := make(map[string]bool, 0)
	domains := make(map[string]bool, 0)
	count := 0
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].TaskIde != "task-offline-everytarget" {
			continue
		}
		count++
		markers[dnsLogProbeStore.items[i].Marker] = true
		domains[dnsLogProbeStore.items[i].DnsLogDomain] = true
		if len(dnsLogProbeStore.items[i].Marker) < 6 {
			t.Fatalf("临时子域应 ≥6 位，实际 %q", dnsLogProbeStore.items[i].Marker)
		}
	}
	dnsLogProbeStore.Unlock()
	if count < 2 {
		t.Fatalf("应发出 ≥2 个探针（每参数一个），实际 %d", count)
	}
	if len(markers) != count || len(domains) != count {
		t.Fatalf("每个参数的临时域名必须全新不同：marker 去重 %d/%d，域名去重 %d/%d",
			len(markers), count, len(domains), count)
	}

	mu.Lock()
	defer mu.Unlock()
	seen := map[string]bool{}
	for _, name := range queried {
		if seen[name] {
			t.Fatalf("oracle 反查查询名必须各不相同（nonce 缓存穿透），重复 %q", name)
		}
		seen[name] = true
	}
}

// ── 端到端：真实 DNS 协议 + ssrf.php 模拟目标 ─────────────────────────────────

// fakeDnslogServer 模拟反连平台 DNS 服务器（与 TestSecVulnService/buildservice/dnslog.go
// 同一套 oracle 语义）：
//   - probe 通道（首标签不以 v 开头）：记录 marker（内存 map）+ 正常应答；
//   - check 通道（首标签 = v{marker}）：只读——2 分钟内见过该 marker → 应答 10.10.10.2，
//     没见过 → 127.0.0.1（测试窗口用 5 分钟足够，不做过期清理）。
type fakeDnslogServer struct {
	mu   sync.Mutex
	seen map[string]time.Time
	conn *net.UDPConn
	addr string
}

func startFakeDnslogServer(t *testing.T) *fakeDnslogServer {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动假反连 DNS 失败: %v", err)
	}
	s := &fakeDnslogServer{seen: map[string]time.Time{}, conn: pc.(*net.UDPConn), addr: pc.LocalAddr().String()}
	go s.serve()
	t.Cleanup(func() { _ = s.conn.Close() })
	return s
}

func (s *fakeDnslogServer) serve() {
	buf := make([]byte, 512)
	for {
		n, addr, err := s.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		s.handle(buf[:n], addr)
	}
}

func (s *fakeDnslogServer) handle(msg []byte, addr net.Addr) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil {
		return
	}
	q, err := p.Question()
	if err != nil {
		return
	}
	name := strings.TrimSuffix(strings.ToLower(q.Name.String()), ".")
	first := strings.SplitN(name, ".", 2)[0]

	ip := "127.0.0.2" // probe 通道正常应答（节点只查 check 通道，该值不影响判定）
	s.mu.Lock()
	if strings.HasPrefix(first, "v") && len(first) > 1 {
		marker := first[len("v"):]
		if _, ok := s.seen[marker]; ok {
			ip = "10.10.10.2" // check 应答：见过该 marker
		} else {
			ip = "127.0.0.1" // check 应答：没见过
		}
	} else {
		s.seen[first] = time.Now() // probe 通道登记 marker
	}
	s.mu.Unlock()

	resp := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: h.ID, Response: true, Authoritative: true},
		Questions: []dnsmessage.Question{q},
	}
	if q.Type == dnsmessage.TypeA {
		a4 := net.ParseIP(ip).To4()
		var arr [4]byte
		copy(arr[:], a4)
		resp.Answers = []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 0},
			Body:   &dnsmessage.AResource{A: arr},
		}}
	}
	out, err := resp.Pack()
	if err != nil {
		return
	}
	_, _ = s.conn.WriteTo(out, addr)
}

// probeMarkerCount 已登记的 probe marker 数（探针 + 确认轮都会解析全新域名）
func (s *fakeDnslogServer) probeMarkerCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

// resolverThroughFake 指向假反连 DNS 的解析器（真实 DNS 协议，不经系统 resolver）
func resolverThroughFake(addr string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "udp", addr)
		},
	}
}

// TestDnsLogIntranetSSRFEndToEnd 端到端复现用户内网场景：
// ssrf.php（/?url= 参数）+ 反连 DNS 不可达控制器（ConnectSuccess=false，未申请
// DNSLog 记录/ICMP 临时域名，只有控制器下发的内置根域 DnslogRoot）——
// Scanner 必须能通过"每参数独立子域探针 + 15 秒窗口反查 v 通道"报出 vuln-000008。
func TestDnsLogIntranetSSRFEndToEnd(t *testing.T) {
	dnsSrv := startFakeDnslogServer(t)
	resolver := resolverThroughFake(dnsSrv.addr)

	// 节点侧 oracle 反查走真实 DNS 协议打到假反连 DNS
	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return resolver.LookupHost(ctx, domain)
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	// 等待窗口调小保证测试速度（默认 15 秒由 TestDnsLogOracleWaitDefaultAtLeast15s 钉住）
	oldWait := dnsLogOracleWait
	dnsLogOracleWait = 500 * time.Millisecond
	defer func() { dnsLogOracleWait = oldWait }()

	// ssrf.php 模拟目标：解析 url 参数指定的域名（模拟服务端请求伪造触发 DNS 回连），
	// 指向假反连 DNS——解析动作即"目标发起了 DNS 查询"。
	var ssrfHits atomic.Int64
	ssrf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("url")
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			_, _ = w.Write([]byte("bad url"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = resolver.LookupHost(ctx, u.Hostname()) // SSRF → DNS 回连
		ssrfHits.Add(1)
		_, _ = w.Write([]byte("fetched"))
	}))
	defer ssrf.Close()

	dnsLogProbeStore.Lock()
	dnsLogProbeStore.items = nil
	dnsLogProbeStore.Unlock()

	// 内网形态配置：未申请到 DNSLog 记录（DnsLogUrl/PlatformUrl/IcmpUrl 全空），
	// 只有控制器下发的内置根域；Payloads 为反连插件配置的载荷
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform:       "DNSLog",
		ConnectSuccess: false,
		DnslogRoot:     "d.test",
		Payloads:       []string{"http://TestSecScan/x"},
	})()

	// 漏洞模板登记（离线确认/上报按 VulnIde 现查）
	conf.LTask.Lock()
	oldForm, hadOldForm := conf.GConf.POC.GoPoc["vuln-000008"]
	form := conf.VulnFormYaml{VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high"}
	if conf.GConf.POC.GoPoc == nil {
		conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
	}
	conf.GConf.POC.GoPoc["vuln-000008"] = form
	conf.LTask.Unlock()
	defer func() {
		conf.LTask.Lock()
		if hadOldForm {
			conf.GConf.POC.GoPoc["vuln-000008"] = oldForm
		} else {
			delete(conf.GConf.POC.GoPoc, "vuln-000008")
		}
		conf.LTask.Unlock()
	}()

	// 上报捕获（内网无控制器连接：桩掉 SendTcpDataJson）
	var reported atomic.Int32
	var reportDetail atomic.Pointer[conf.VulnerabilityDetail]
	oldSend := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
		if jc == "SaveScanVuln" {
			if d, ok := data.(*conf.VulnerabilityDetail); ok {
				reportDetail.Store(d)
			}
			reported.Add(1)
		}
		return nil
	}
	defer func() {
		conf.Call.SendTcpDataJson = oldSend
	}()

	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &conf.HttpCapturedFlow{URL: ssrf.URL + "/ssrf.php?url=http%3A%2F%2F127.0.0.1%3A1%2F", Method: "GET"},
		TaskIde:          "task-intranet-ssrf",
		UUID:             "uuid-intranet-ssrf",
		Timeout:          10,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	defer sc.Close()

	// 内网入口：ConnectSuccess=false → dnsLogScanOffline（每参数独立子域 + oracle 反查）
	if _, found := sc.dnsLogScan(); found {
		t.Fatal("oracle 反查是异步的，同步返回不应立即认定漏洞")
	}

	// 等待异步链路：反查命中 → 3 轮全新域名确认 → 上报
	deadline := time.Now().Add(15 * time.Second)
	for reported.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("内网场景应报出 vuln-000008（反连平台侧 marker 数=%d，SSRF 触发解析次数=%d）",
				dnsSrv.probeMarkerCount(), ssrfHits.Load())
		}
		time.Sleep(50 * time.Millisecond)
	}

	if d := reportDetail.Load(); d == nil || d.VulnID != "vuln-000008" {
		t.Fatalf("上报明细错误: VulnID=%q VulnIde=%q", reportDetail.Load().VulnID, reportDetail.Load().VulnIde)
	}
	// 确认轮每轮都用全新域名再触发一次 DNS 回连：探针 1 次 + 确认 ≥3 次
	if got := dnsSrv.probeMarkerCount(); got < 4 {
		t.Fatalf("确认轮必须用全新域名重新触发回连（探针+确认 ≥4 个 marker），实际 %d", got)
	}
	if ssrfHits.Load() < 4 {
		t.Fatalf("目标应完成 ≥4 次 DNS 回连解析，实际 %d", ssrfHits.Load())
	}
}

// TestDnsLogVerifyModeOfflineSync GUI 测试验证（VerifyVuln）离线同步判定回归（2026-11-19）：
// VerifyVuln 同步消费 Run() 的 found，而离线 oracle 命中原本是异步链路（15 秒反查+确认）
// ⇒ 同步返回恒 false ⇒ 内网 GUI 测试验证永远判"未命中"。修复后验证模式必须：
//  1. dnsLogScan() 同步返回 found=true（先等 15 秒窗口再反查，验证窗口可单测调小）；
//  2. SilentReport 生效：SaveScanVuln 零调用，lastFoundDetail 携带 vuln-000008 明细。
func TestDnsLogVerifyModeOfflineSync(t *testing.T) {
	dnsSrv := startFakeDnslogServer(t)
	resolver := resolverThroughFake(dnsSrv.addr)

	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return resolver.LookupHost(ctx, domain)
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	oldWait := dnsLogOracleWait
	dnsLogOracleWait = 300 * time.Millisecond
	defer func() { dnsLogOracleWait = oldWait }()

	// ssrf 目标：解析 url 参数域名（模拟目标 DNS 回连，打到假反连 DNS）
	ssrf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := url.Parse(r.URL.Query().Get("url"))
		if err != nil || u.Hostname() == "" {
			_, _ = w.Write([]byte("bad url"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = resolver.LookupHost(ctx, u.Hostname())
		_, _ = w.Write([]byte("fetched"))
	}))
	defer ssrf.Close()

	dnsLogProbeStore.Lock()
	dnsLogProbeStore.items = nil
	dnsLogProbeStore.Unlock()

	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform:       "DNSLog",
		ConnectSuccess: false,
		DnslogRoot:     "d.test",
		Payloads:       []string{"http://TestSecScan/x"},
	})()

	// 验证模式命中绝不能上报 SaveScanVuln（SilentReport 静默闸门）
	var saveCalls atomic.Int32
	oldSend := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
		if jc == "SaveScanVuln" {
			saveCalls.Add(1)
		}
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = oldSend }()

	form := &conf.VulnFormYaml{
		VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high",
		PrivilegeVuln: 1, // Run() 分发到 runPrivilegeVulnScan 的条件
	}
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         form,
		Flow:             &conf.HttpCapturedFlow{URL: ssrf.URL + "/ssrf.php?url=http%3A%2F%2F127.0.0.1%3A1%2F", Method: "GET"},
		TaskIde:          "task-verify-offline",
		UUID:             "uuid-verify-offline",
		Timeout:          10,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		VerifyMode:       true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建验证扫描器失败: %v", err)
	}
	defer sc.Close()

	_, found, runErr := sc.Run()
	if runErr != nil {
		t.Fatalf("验证扫描执行错误: %v", runErr)
	}
	if !found {
		t.Fatalf("验证模式离线 oracle 命中后 Run() 必须同步返回 found=true（反连侧 marker 数=%d）",
			dnsSrv.probeMarkerCount())
	}

	if saveCalls.Load() != 0 {
		t.Fatalf("验证模式（SilentReport）不得调用 SaveScanVuln，实际 %d 次", saveCalls.Load())
	}
	d := sc.LastFoundDetail()
	if d == nil || d.VulnID != "vuln-000008" {
		t.Fatalf("lastFoundDetail 应携带 vuln-000008 明细，实际: %+v", d)
	}
}

// TestDnsLogOnlineFallbackOracle 在线路径命中兜底回归（2026-11-19，用户内网实测根因）：
// ConnectSuccess=true 但 DnsLogUrl 为空（GUI 未申请到 DNSLog 记录）——探针域名是根域
// 兜底形态（marker 形如 {前缀}x12y1），平台收到 DNS 查询也无从归属（ownerID 空）
// **永远不会推送命中** ⇒ 在线 WS 命中判定永远落空，内网检测不出。
// 修复后：任务模式探针登记 15 秒后异步 oracle 反查 → 命中 → 确认 → SaveScanVuln；
// 验证模式 WS 判否后同步转 oracle 判定 → Run() 返回 found=true 且 SilentReport 生效。
func TestDnsLogOnlineFallbackOracle(t *testing.T) {
	dnsSrv := startFakeDnslogServer(t)
	resolver := resolverThroughFake(dnsSrv.addr)

	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return resolver.LookupHost(ctx, domain)
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	oldWait := dnsLogOracleWait
	dnsLogOracleWait = 300 * time.Millisecond
	defer func() { dnsLogOracleWait = oldWait }()

	ssrf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := url.Parse(r.URL.Query().Get("url"))
		if err != nil || u.Hostname() == "" {
			_, _ = w.Write([]byte("bad url"))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = resolver.LookupHost(ctx, u.Hostname())
		_, _ = w.Write([]byte("fetched"))
	}))
	defer ssrf.Close()

	// 漏洞模板登记（异步确认 newScannerFromDnsLogRecord 按 VulnIde 现查）
	conf.LTask.Lock()
	oldForm, hadOldForm := conf.GConf.POC.GoPoc["vuln-000008"]
	form := conf.VulnFormYaml{VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high"}
	if conf.GConf.POC.GoPoc == nil {
		conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
	}
	conf.GConf.POC.GoPoc["vuln-000008"] = form
	conf.LTask.Unlock()
	defer func() {
		conf.LTask.Lock()
		if hadOldForm {
			conf.GConf.POC.GoPoc["vuln-000008"] = oldForm
		} else {
			delete(conf.GConf.POC.GoPoc, "vuln-000008")
		}
		conf.LTask.Unlock()
	}()

	// ── 子测试 1：任务模式——异步 oracle 兜底上报 ──────────────────────────────
	t.Run("task-async-oracle-report", func(t *testing.T) {
		dnsLogProbeStore.Lock()
		dnsLogProbeStore.items = nil
		dnsLogProbeStore.Unlock()

		defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
			Platform:       "DNSLog",
			ConnectSuccess: true, // 关键：在线状态，但 DnsLogUrl 为空（未申请记录）
			DnslogRoot:     "d.test",
			Payloads:       []string{"http://TestSecScan/x"},
		})()

		var reported atomic.Int32
		var reportDetail atomic.Pointer[conf.VulnerabilityDetail]
		oldSend := conf.Call.SendTcpDataJson
		conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
			if jc == "SaveScanVuln" {
				if d, ok := data.(*conf.VulnerabilityDetail); ok {
					reportDetail.Store(d)
				}
				reported.Add(1)
			}
			return nil
		}
		defer func() { conf.Call.SendTcpDataJson = oldSend }()

		hookRules := new(conf.HookRules)
		hookRules.Rules = make([]conf.HookList, 0)
		sc, err := NewScanner(ScannerOption{
			VulnForm:         &form,
			Flow:             &conf.HttpCapturedFlow{URL: ssrf.URL + "/ssrf.php?url=http%3A%2F%2F127.0.0.1%3A1%2F", Method: "GET"},
			TaskIde:          "task-online-fallback",
			UUID:             "uuid-online-fallback",
			Timeout:          10,
			HookRules:        hookRules,
			IgnoreCertErrors: true,
			AllowRedirects:   true,
		})
		if err != nil {
			t.Fatalf("创建扫描器失败: %v", err)
		}
		defer sc.Close()

		// 在线路径同步返回 false（WS 命中永远等不到），异步 oracle 兜底负责上报
		if _, found := sc.dnsLogScan(); found {
			t.Log("同步返回已认定漏洞")
		}
		deadline := time.Now().Add(15 * time.Second)
		for reported.Load() == 0 {
			if time.Now().After(deadline) {
				t.Fatalf("在线兜底 oracle 应在异步链路命中并上报（反连侧 marker 数=%d）",
					dnsSrv.probeMarkerCount())
			}
			time.Sleep(50 * time.Millisecond)
		}
		if d := reportDetail.Load(); d == nil || d.VulnID != "vuln-000008" {
			t.Fatalf("上报明细错误: VulnID=%q", reportDetail.Load().VulnID)
		}
	})

	// ── 子测试 2：验证模式——WS 判否后同步转 oracle，found=true ───────────────────
	t.Run("verify-sync-oracle", func(t *testing.T) {
		dnsLogProbeStore.Lock()
		dnsLogProbeStore.items = nil
		dnsLogProbeStore.Unlock()

		defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
			Platform:       "DNSLog",
			ConnectSuccess: true,
			DnslogRoot:     "d.test",
			Payloads:       []string{"http://TestSecScan/x"},
		})()

		var saveCalls atomic.Int32
		oldSend := conf.Call.SendTcpDataJson
		conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
			if jc == "SaveScanVuln" {
				saveCalls.Add(1)
			}
			return nil
		}
		defer func() { conf.Call.SendTcpDataJson = oldSend }()

		verifyForm := &conf.VulnFormYaml{
			VulnIde: "vuln-000008", Name: "DNSLog反连检测", Enabled: true, Level: "high",
			PrivilegeVuln: 1, // Run() 分发到 runPrivilegeVulnScan 的条件
		}
		hookRules := new(conf.HookRules)
		hookRules.Rules = make([]conf.HookList, 0)
		sc, err := NewScanner(ScannerOption{
			VulnForm:         verifyForm,
			Flow:             &conf.HttpCapturedFlow{URL: ssrf.URL + "/ssrf.php?url=http%3A%2F%2F127.0.0.1%3A1%2F", Method: "GET"},
			TaskIde:          "task-online-fallback-verify",
			UUID:             "uuid-online-fallback-verify",
			Timeout:          10,
			HookRules:        hookRules,
			IgnoreCertErrors: true,
			AllowRedirects:   true,
			VerifyMode:       true,
			SilentReport:     true,
		})
		if err != nil {
			t.Fatalf("创建验证扫描器失败: %v", err)
		}
		defer sc.Close()

		_, found, runErr := sc.Run()
		if runErr != nil {
			t.Fatalf("验证扫描执行错误: %v", runErr)
		}
		if !found {
			t.Fatalf("在线未申请记录场景验证模式必须经 oracle 同步判 found=true（marker 数=%d）",
				dnsSrv.probeMarkerCount())
		}
		if saveCalls.Load() != 0 {
			t.Fatalf("验证模式（SilentReport）不得调用 SaveScanVuln，实际 %d 次", saveCalls.Load())
		}
		if d := sc.LastFoundDetail(); d == nil || d.VulnID != "vuln-000008" {
			t.Fatalf("lastFoundDetail 应携带 vuln-000008 明细，实际: %+v", d)
		}
	})
}
