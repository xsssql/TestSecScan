package scanVuln

// oobTemplate_test.go —— 模板级 OOB（反连）判定护栏（2026-09-20）
//
// 背景：引擎此前无法判定"无回显"漏洞（Log4Shell 无回显、盲命令注入、SSRF、XXE 外带）。
// 本轮把仓库既有的反连链路（vuln-000008 用的那套）开放给 yaml 模板，三种形态都要能工作：
//   ① 平台可达 → 按本次执行的 token 查全局命中记录（控制器 WS 实时推送）；
//   ② 内网/离线（连不上平台 443/WS）→ v{token}.{root} 的 **oracle 校验**（应答 10.10.10.2 = 服务端见过）；
//   ③ 两者都不成立 → 由模板里 MatchType="time" 的**延时**规则兜底（Logic: or 串联）。
//
// 测试策略：
//   - 平台命中用"模拟靶标在收到请求后把命中记录写回全局 Hits"来验证 —— 顺带证明
//     **token 确实出现在请求里**（否则靶标根本不知道 token，也就写不出命中）；
//   - oracle 路径替换 dnsLogLookupIPFn（真实 DNS 解析在 CI/离线环境不可用），
//     断言查询的域名确实是 **v 前缀**（v 前缀是 oracle 通道保留前缀，探测域名不能占用）；
//   - 延时兜底用"靶标对注入请求 sleep"验证 oob 判否后 time 规则能接手。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// setDnsLogTestConfig 在测试期间替换全局反连配置，返回还原函数
func setDnsLogTestConfig(t *testing.T, cfg conf.DnsLogPluginConfig) func() {
	t.Helper()
	conf.LTask.Lock()
	old := conf.GConf.POC.DnsLogPluginConfig
	conf.GConf.POC.DnsLogPluginConfig = cfg
	conf.LTask.Unlock()
	return func() {
		conf.LTask.Lock()
		conf.GConf.POC.DnsLogPluginConfig = old
		conf.LTask.Unlock()
	}
}

// addDnsLogTestHit 往全局命中记录里追加一条（模拟控制器广播过来的命中）
func addDnsLogTestHit(qname, payload, srcIP string) {
	conf.LTask.Lock()
	conf.GConf.POC.DnsLogPluginConfig.Hits = append([]conf.DnsLogHit{{
		Kind: "dnslog", QName: qname, Payload: payload, SourceIP: srcIP,
		CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
	}}, conf.GConf.POC.DnsLogPluginConfig.Hits...)
	conf.LTask.Unlock()
}

// oobTestForm 构造一份"载荷里带反连域名、用 oob 规则判定"的最小模板
func oobTestForm(oobWaitMs int) *conf.VulnFormYaml {
	return &conf.VulnFormYaml{
		Name: "OOB 反连判定测试", Enabled: true, Level: "critical",
		TestDepth: "single-domain",
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe?cb=$oobDomain", Remark: "把反连域名注入参数"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "oob", ResponseIndex: 0, OobWaitMs: oobWaitMs, Content: "", Logic: "and"},
		},
	}
}

// TestOobMatcherPlatformHit 平台可达：靶标收到带反连域名的请求后写入命中 → 命中并带证据
func TestOobMatcherPlatformHit(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: true, DnsLogUrl: "abc123*.dns.test.local",
	})()

	var sawDomain string
	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 靶标侧模拟"解析了这个域名"：从请求里取出反连域名，把命中写回全局记录
		sawDomain = r.URL.Query().Get("cb")
		if sawDomain != "" {
			addDnsLogTestHit(sawDomain, "payload", "10.1.2.3")
		}
		_, _ = w.Write([]byte("ok"))
	})

	sc := newLocalScanner(t, srv, oobTestForm(3000), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("平台命中应判定为漏洞；靶标收到的反连域名=%q", sawDomain)
	}
	// 域名必须带本次执行的 token，且 token 不以 v 开头（v 是 oracle 通道保留前缀）
	if !strings.HasSuffix(sawDomain, ".dns.test.local") {
		t.Fatalf("反连域名应由平台配置拼出，实际 %q", sawDomain)
	}
	token := strings.TrimSuffix(strings.TrimPrefix(sawDomain, "abc123"), ".dns.test.local")
	if token == "" || strings.HasPrefix(token, "v") {
		t.Fatalf("token 应为非 v 开头的随机串，实际 %q（域名 %q）", token, sawDomain)
	}
	// 证据要写进漏洞明细（域名/token 可回溯到本次模版执行）
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中应产出漏洞明细")
	}
	if !strings.Contains(detail.SensitiveText, sawDomain) || !strings.Contains(detail.SensitiveText, token) {
		t.Fatalf("漏洞明细应包含反连证据（域名与 token），实际 %q", detail.SensitiveText)
	}
}

// TestOobMatcherOfflineOracle 内网/离线：平台未连接时走 v{token}.{root} 的 oracle 校验
func TestOobMatcherOfflineOracle(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: false, DnsLogUrl: "abc123*.dns.test.local",
	})()

	// 替换真实 DNS 解析：记录被查询的域名，并对 v 前缀查询应答"见过"
	var queried []string
	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		queried = append(queried, domain)
		if strings.HasPrefix(domain, "v") {
			return []string{dnsLogOracleSeenIP}, nil // 10.10.10.2 = 服务端见过
		}
		return []string{dnsLogOracleNotSeenIP}, nil
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok")) // 平台不可用，靶标不写命中记录
	})

	sc := newLocalScanner(t, srv, oobTestForm(1200), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("内网 oracle 校验命中应判定为漏洞")
	}
	if len(queried) == 0 {
		t.Fatal("离线形态应发起 v 前缀 oracle 查询")
	}
	for _, q := range queried {
		if !strings.HasPrefix(q, "v") || !strings.HasSuffix(q, ".dns.test.local") {
			t.Fatalf("oracle 查询应为 v{token}.{root} 形态，实际 %q", q)
		}
	}
}

// TestOobMatcherNoHitThenTimeFallback 内网且拿不到回连：oob 判否 → time 规则（延时）接手
//
// 这正是"内网使用延时 + v 前缀验证"两条路并存的语义：
// oob 负责平台/内网 oracle 两条回连证据，拿不到时由延时判定兜底，二者用 Logic: or 串联。
func TestOobMatcherNoHitThenTimeFallback(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: false, DnsLogUrl: "abc123*.dns.test.local",
	})()

	// oracle 一律"没见过" → oob 判否
	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		return []string{dnsLogOracleNotSeenIP}, nil
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 延时兜底：注入请求（带反连域名）比基线慢 6 秒
		if r.URL.Query().Get("cb") != "" {
			time.Sleep(6 * time.Second)
		}
		_, _ = w.Write([]byte("ok"))
	})

	form := &conf.VulnFormYaml{
		Name: "OOB+延时双路", Enabled: true, Level: "critical", TestDepth: "single-domain",
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/baseline", Remark: "基线：不带载荷"},
			{Method: "GET", Url: "/probe?cb=$oobDomain", Remark: "注入：带反连域名（同时用于延时兜底）"},
		},
		MatchRules: []conf.MatchRule{
			// 第 1 条：oob（拿不到回连时判否）
			{MatchType: "oob", ResponseIndex: 1, OobWaitMs: 1200, Logic: "and"},
			// 第 2 条：延时兜底，与 oob 是 or 关系 → 任一成立即命中
			{MatchType: "time", ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 5000, Condition: "gt_baseline", Logic: "or"},
		},
	}

	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("oob 判否后应由延时规则（time）兜底命中")
	}
}

// TestOobMatcherNoFalsePositive 两条路都没证据时不得误报
func TestOobMatcherNoFalsePositive(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: true, DnsLogUrl: "abc123*.dns.test.local",
	})()

	oldLookup := dnsLogLookupIPFn
	dnsLogLookupIPFn = func(domain string) ([]string, error) {
		return []string{dnsLogOracleNotSeenIP}, nil
	}
	defer func() { dnsLogLookupIPFn = oldLookup }()

	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok")) // 靶标不发起任何回连
	})

	sc := newLocalScanner(t, srv, oobTestForm(1000), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("没有任何回连证据时不得判定为漏洞（OOB 判否即未命中）")
	}
}

// newOobMockServer 起一个本地模拟靶标（统一 200，行为由 handler 决定）
func newOobMockServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(handler)
}

// TestOobDomainEmptyWhenPlatformNotConfigured 平台未配置时 $oobDomain 为空，且 oob 规则判否
//
// 语义：没有反连平台就不该"猜"域名——模板此时应靠 ExecuteCondition 跳过步骤，
// 或靠延时规则兜底；oob 规则必须判否（不能因为"域名空"就命中）。
func TestOobDomainEmptyWhenPlatformNotConfigured(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{})()

	var sawCb string
	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		sawCb = r.URL.Query().Get("cb")
		_, _ = w.Write([]byte("ok"))
	})

	sc := newLocalScanner(t, srv, oobTestForm(800), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("平台未配置时 oob 规则必须判否")
	}
	if sawCb != "" {
		t.Fatalf("平台未配置时 $oobDomain 应为空串，实际 %q", sawCb)
	}
}

// TestLog4ShellTemplateOobPath 端到端：真实 Log4Shell 模板的 OOB 路径。
//
// 靶标故意**不回显任何 javax.naming 异常**（让报错回显规则必然判否），只在收到带反连域名的
// 请求头时"解析域名"（把命中写回全局记录）——因此命中只可能来自 oob 规则，
// 用来证明"模板 → 反连域名注入 → 命中回连 → 关联回本次模版执行"这条链路是通的。
func TestLog4ShellTemplateOobPath(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: true, DnsLogUrl: "j4t9k*.dns.test.local",
	})()

	var injectedHeader string
	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 模拟"Log4j 求值了请求头里的 JNDI 表达式"：JNDI 会先解析域名 → 平台留下 DNS 命中
		for _, h := range []string{"X-Api-Version", "User-Agent", "Referer", "X-Forwarded-For"} {
			v := r.Header.Get(h)
			if strings.Contains(v, ".dns.test.local") {
				injectedHeader = v
				// 从 ${jndi:ldap://<domain>/a} 里取出域名
				if i := strings.Index(v, "//"); i >= 0 {
					rest := v[i+2:]
					if j := strings.IndexByte(rest, '/'); j > 0 {
						addDnsLogTestHit(rest[:j], "payload", "10.9.9.9")
					}
				}
			}
		}
		_, _ = w.Write([]byte("<html><body>plain page, no jndi exception here</body></html>"))
	})

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2021-44228"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("靶标发起了回连应命中（注入的请求头=%q）", injectedHeader)
	}
	if !strings.Contains(injectedHeader, "dns.test.local") {
		t.Fatalf("模板应把 $oobDomain 注入请求头，实际 %q", injectedHeader)
	}
	detail := sc.LastFoundDetail()
	if detail == nil || !strings.Contains(detail.SensitiveText, "OOB") {
		t.Fatalf("漏洞明细应带 OOB 证据，实际 %+v", detail)
	}
	if !strings.Contains(detail.SensitiveText, "j4t9k") {
		t.Fatalf("证据里应包含反连域名（可回溯到本次执行），实际 %q", detail.SensitiveText)
	}
}

// TestLog4ShellTemplateStillHitsByErrorFallback 回归：未配置反连平台时，报错回显路径仍要能命中。
//
// 这条回归专门守住"加了 OOB 之后没有把原有判定搞坏"：反连平台未配置 → $oobDomain 为空 →
// oob 规则判否（且不等待）→ 由报错回显规则决定结果。
func TestLog4ShellTemplateStillHitsByErrorFallback(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{})()

	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 模拟"应用把日志异常回显了"
		_, _ = w.Write([]byte("javax.naming.CommunicationException: 127.0.0.1:1 [Root exception is java.net.ConnectException]"))
	})

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2021-44228"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("未配置反连平台时应由报错回显规则命中")
	}
}
