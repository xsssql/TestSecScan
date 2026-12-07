package scanVuln

// builtinCveDetectionBatch8_test.go —— 第八批内置 CVE 模版（反连 OOB 类）的判定护栏（2026-09-20）
//
// 本批是 OOB 能力落地后的第一批"必须靠回连才能判定"的模版：
// Jira SSRF ×2、Solr ReplicationHandler SSRF、Apache mod_proxy SSRF、
// WebLogic XMLDecoder ×1（wls9-async/wls-wsat 双入口）、WebLogic 控制台绕过、Unomi 表达式注入。
// 它们没有回显、也没有延时信号 —— 判定的唯一依据就是"目标是否真的回连"。
//
// 测试策略：模拟靶标在收到请求后**解析请求里出现的反连域名**（等价于"服务端发起了外连"），
// 把命中写回全局记录；断言 ① 反连域名确实被注入到请求的正确位置（域名取不到就写不出命中）；
// ② 命中被判定为漏洞；③ 靶标不回连时不误报。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"net/http"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// 测试用反连配置：前缀固定为 j4t9k，便于从请求里定位域名
const (
	oobTestDnsLogUrl = "j4t9k*.dns.test.local"
	oobTestPrefix    = "j4t9k"
	oobTestSuffix    = ".dns.test.local"
)

// extractOobDomain 从任意字符串里取出本次执行的反连域名
func extractOobDomain(s string) string {
	i := strings.Index(s, oobTestPrefix)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], oobTestSuffix)
	if j < 0 {
		return ""
	}
	return s[i : i+j+len(oobTestSuffix)]
}

// TestBuiltinCveOobTemplatesBatch8 反连类模版：注入域名 + 回连即命中 + 不回连不误报
func TestBuiltinCveOobTemplatesBatch8(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: true, DnsLogUrl: oobTestDnsLogUrl,
	})()

	cases := []struct {
		vulnIde string
		desc    string
		// callbackHandler 模拟"存在漏洞：目标按我们的载荷去解析了反连域名"
		callbackHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2017-9506",
			desc:    "Jira OAuth IconUriServlet：consumerUri 参数被服务端取回",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				if d := extractOobDomain(r.URL.Query().Get("consumerUri")); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.1")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2019-8451",
			desc:    "Jira makeRequest：url 参数被服务端取回",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				if d := extractOobDomain(r.URL.Query().Get("url")); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.2")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2021-27905",
			desc:    "Solr ReplicationHandler：先用 admin/cores 取 core 名，再用 masterUrl 触发拉取",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/admin/cores") {
					_, _ = w.Write([]byte(`{"responseHeader":{"status":0},"status":{"tsscore":{"name":"tsscore","instanceDir":"/opt/solr/tsscore"}}}`))
					return
				}
				if strings.Contains(r.URL.Path, "/replication") {
					// 关键：core 名必须来自第 1 步的响应，否则路径对不上
					if !strings.Contains(r.URL.Path, "/solr/tsscore/replication") {
						http.NotFound(w, r)
						return
					}
					if d := extractOobDomain(r.URL.Query().Get("masterUrl")); d != "" {
						addDnsLogTestHit(d, "dns", "10.1.1.3")
					}
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2021-40438",
			desc:    "Apache mod_proxy：超长 unix: 前缀把请求转发到指定源站",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				// 载荷形如 /?unix:AAAA...(8000)|http://<反连域名>/
				if !strings.Contains(r.URL.RawQuery, "unix:") || len(r.URL.RawQuery) < 8000 {
					http.NotFound(w, r)
					return
				}
				if d := extractOobDomain(r.URL.RawQuery); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.4")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2019-2725",
			desc:    "WebLogic XMLDecoder：payload 里的 ping / getByName 触发域名解析",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := readAllBody(r)
				if d := extractOobDomain(string(body)); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.5")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2020-14882",
			desc:    "WebLogic 控制台绕过：handle 指定 FileSystemXmlApplicationContext 去加载我们的地址",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				if d := extractOobDomain(r.URL.RawQuery); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.6")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2020-13942",
			desc:    "Unomi /context.json：OGNL/MVEL 表达式解析反连域名",
			callbackHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := readAllBody(r)
				if d := extractOobDomain(string(body)); d != "" {
					addDnsLogTestHit(d, "dns", "10.1.1.7")
				}
				_, _ = w.Write([]byte("ok"))
			},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			// ① 目标回连 → 命中（反连域名必须被正确注入到请求里，否则靶标写不出命中）
			if found, _ := runBuiltinTemplate(t, c.vulnIde, c.callbackHandler); !found {
				t.Fatalf("[%s] 目标发起了回连应命中（%s）—— 反连域名可能没被注入到正确位置", c.vulnIde, c.desc)
			}
			// ② 目标不回连（已修复/非该产品）→ 不误报。
			//    这里把等待窗口压到 300ms：负向用例的结论与窗口无关（本来就没有回连可等），
			//    但按模版原值（8~10 秒）等满会让整个测试套件多跑一分多钟。
			fixedForm := loadBuiltinTemplate(t, c.vulnIde)
			for i := range fixedForm.MatchRules {
				if strings.EqualFold(strings.TrimSpace(fixedForm.MatchRules[i].MatchType), "oob") {
					fixedForm.MatchRules[i].OobWaitMs = 300
				}
			}
			srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("ok"))
			})
			defer srv.Close()
			sc := newLocalScanner(t, srv, fixedForm, 200)
			if _, found, err := sc.Run(); err != nil || found {
				t.Fatalf("[%s] 目标没有回连时不应命中（%s）found=%v err=%v", c.vulnIde, c.desc, found, err)
			}
		})
	}
}

// TestBuiltinCveOobTemplatesNoPlatform 未配置反连平台：反连类模版一律不得命中（零配置不误报）
//
// 语义：没有平台就没有回连证据，OOB 类判定必须判否 —— 这也是"未配置时宁可漏报不误报"的取舍。
func TestBuiltinCveOobTemplatesNoPlatform(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{})()

	// 靶标"什么都配合"（回显 ok、甚至模拟解析），但没有平台可查命中
	for _, ide := range []string{
		"vuln-cve-2017-9506", "vuln-cve-2019-8451", "vuln-cve-2021-27905",
		"vuln-cve-2021-40438", "vuln-cve-2019-2725", "vuln-cve-2020-14882", "vuln-cve-2020-13942",
	} {
		ide := ide
		t.Run(ide, func(t *testing.T) {
			if found, _ := runBuiltinTemplate(t, ide, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("ok"))
			}); found {
				t.Fatalf("[%s] 未配置反连平台时不得命中", ide)
			}
		})
	}
}

// readAllBody 读取请求体（测试辅助；读完即弃）
func readAllBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	defer func() { _ = r.Body.Close() }()
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			return buf, nil
		}
	}
}
