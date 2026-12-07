package scanVuln

// builtinCveDetectionBatch4_test.go —— 第四批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 本批新增两类需要重点验证的形态：
//   · **多规则复合的组件指纹链**（ActiveMQ Jolokia CVE-2022-41678）：三步 AND ——
//     版本接口 200 + Jolokia 版本 JSON（agent/protocol）+ MBean 列表含 org.apache.activemq。
//     这条链的价值在于"确认目标是 ActiveMQ"这一步，否则任何暴露 Jolokia 的框架都会误报。
//   · **双分支版本区间**（CouchDB CVE-2017-12635）：受影响区间是 [2.0.0, 2.1.1) **或** [0, 1.7.0)，
//     用带括号的 expr 表达；护栏对两条分支各测一次命中，并测 2.1.1（已修复）不命中。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const batch4Passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

// TestBuiltinCveDetectionBatch4 第四批模版的"有漏洞特征必命中 / 已修复必不命中"
func TestBuiltinCveDetectionBatch4(t *testing.T) {
	cases := []struct {
		vulnIde      string
		desc         string
		vulnHandler  http.HandlerFunc
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2018-20062",
			desc:    "ThinkPHP：s 参数路由到 invokefunction，call_user_func_array 执行 print_r 回显标记",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.RawQuery
				if strings.Contains(q, "invokefunction") && strings.Contains(q, "call_user_func_array") {
					// 真实行为：print_r 把参数直接打印进响应体
					_, _ = w.Write([]byte(`<div>TSS-20062-MARKER</div>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"code":404,"message":"controller not exists"}`))
			},
		},
		{
			vulnIde: "vuln-cve-2019-9670",
			desc:    "Zimbra Autodiscover：外部实体把 /etc/passwd 展开进响应",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				s := string(body)
				if strings.Contains(s, "<!DOCTYPE") && strings.Contains(s, "file:///etc/passwd") {
					_, _ = w.Write([]byte(`<?xml version="1.0"?><Autodiscover><Response><EMailAddress>` +
						strings.ReplaceAll(batch4Passwd, "\n", " ") + `</EMailAddress></Response></Autodiscover>`))
					return
				}
				http.Error(w, "bad request", http.StatusBadRequest)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "external entities are disabled", http.StatusBadRequest)
			},
		},
		{
			vulnIde: "vuln-cve-2021-37580",
			desc:    "ShenYu admin：/dashboardUser 未认证返回管理员列表",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/dashboardUser") {
					_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"total":1,"list":[{"id":"1","userName":"admin"}]}}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"code":401,"message":"login required"}`))
			},
		},
		{
			vulnIde: "vuln-cve-2022-41678",
			desc:    "ActiveMQ Jolokia：版本接口 + MBean 列表确认未认证可达",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/api/jolokia/version"):
					_, _ = w.Write([]byte(`{"value":{"agent":"1.6.2","protocol":"7.2","config":{"agentId":"1.6.2"}}}`))
				case strings.HasSuffix(r.URL.Path, "/api/jolokia/list"):
					_, _ = w.Write([]byte(`{"value":{"org.apache.activemq":{"type":"Broker","op":{}},"java.lang":{"type":"Memory"}}}`))
				default:
					http.NotFound(w, r)
				}
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2020-7961",
			desc:    "Liferay：JSON Web Services 服务列表页未认证可访问",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/jsonws" {
					_, _ = w.Write([]byte(`<html><title>JSON Web Services</title><body>jsonws serviceContext</body></html>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			if found, _ := runBuiltinTemplate(t, c.vulnIde, c.vulnHandler); !found {
				t.Fatalf("[%s] 靶标表现出漏洞特征时应命中，实际未命中（%s）", c.vulnIde, c.desc)
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, c.fixedHandler); found {
				t.Fatalf("[%s] 靶标已修复/正常时不应命中（%s）—— 该模版会产生误报", c.vulnIde, c.desc)
			}
		})
	}
}

// TestBuiltinCve2022_41678NeedsActiveMqMarker Jolokia 模版必须**同时**看到 ActiveMQ 的 MBean 域。
//
// 为什么单独测：如果只判 "Jolokia 可达"，那么任何集成 Jolokia 的框架（Spring Boot 应用等）
// 都会被报成 ActiveMQ 漏洞。这里用"Jolokia 可达但不是 ActiveMQ"的靶标断言不命中，
// 把这个防误报的关键规则钉死。
func TestBuiltinCve2022_41678NeedsActiveMqMarker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/jolokia/version"):
			_, _ = w.Write([]byte(`{"value":{"agent":"1.6.2","protocol":"7.2"}}`))
		case strings.HasSuffix(r.URL.Path, "/api/jolokia/list"):
			// 有 Jolokia，但没有 ActiveMQ 的 MBean 域
			_, _ = w.Write([]byte(`{"value":{"org.springframework.boot":{"type":"Endpoint"},"java.lang":{"type":"Memory"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2022-41678"), 200)
	if _, found, err := sc.Run(); err != nil || found {
		t.Fatalf("Jolokia 可达但不是 ActiveMQ 时不应命中（found=%v err=%v）", found, err)
	}
}

// TestBuiltinCveVersionTemplatesBatch4 第四批版本区间模版的三态（含双分支区间）
func TestBuiltinCveVersionTemplatesBatch4(t *testing.T) {
	cases := []struct {
		vulnIde  string
		path     string
		body     func(version string) string
		affected string
		fixed    string
		tooOld   string
		// 双分支区间的第二条分支（CouchDB 1.x 线）
		altAffected string
	}{
		{
			// Elasticsearch：GET / 返回 {"version":{"number":"1.1.2"}}
			vulnIde: "vuln-cve-2014-3120", path: "/",
			body:     func(v string) string { return `{"status":200,"name":"n1","version":{"number":"` + v + `"}}` },
			affected: "1.1.2", fixed: "1.2.0",
		},
		{
			// Zabbix：apiinfo.version 未认证返回精确版本
			vulnIde: "vuln-cve-2022-23131", path: "/api_jsonrpc.php",
			body:     func(v string) string { return `{"jsonrpc":"2.0","result":"` + v + `","id":1}` },
			affected: "5.4.8", fixed: "5.4.9", tooOld: "5.2.0",
		},
		{
			// CouchDB：双分支区间 [2.0.0, 2.1.1) 或 [0, 1.7.0)
			vulnIde: "vuln-cve-2017-12635", path: "/",
			body: func(v string) string {
				return `{"couchdb":"Welcome","version":"` + v + `","vendor":{"name":"The Apache Software Foundation"}}`
			},
			affected: "2.1.0", fixed: "2.1.1", altAffected: "1.6.1",
		},
		{
			// Harbor：systeminfo 的 harbor_version 形如 v2.5.3-abc123
			vulnIde: "vuln-cve-2022-46463", path: "/api/v2.0/systeminfo",
			body:     func(v string) string { return `{"harbor_version":"v` + v + `-1a2b3c","auth_mode":"db"}` },
			affected: "2.5.3", fixed: "2.5.4",
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			serve := func(version string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == c.path {
						_, _ = w.Write([]byte(c.body(version)))
						return
					}
					http.NotFound(w, r)
				}
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, serve(c.affected)); !found {
				t.Fatalf("受影响版本 %s 应命中", c.affected)
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, serve(c.fixed)); found {
				t.Fatalf("已修复版本 %s 不应命中", c.fixed)
			}
			if c.tooOld != "" {
				if found, _ := runBuiltinTemplate(t, c.vulnIde, serve(c.tooOld)); found {
					t.Fatalf("低于受影响下界的版本 %s 不应命中", c.tooOld)
				}
			}
			if c.altAffected != "" {
				if found, _ := runBuiltinTemplate(t, c.vulnIde, serve(c.altAffected)); !found {
					t.Fatalf("另一条受影响分支上的版本 %s 应命中", c.altAffected)
				}
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			}); found {
				t.Fatal("组件不存在时不应命中（版本取不到不能默认命中）")
			}
		})
	}
}
