package scanVuln

// builtinCveDetectionBatch2_test.go —— 第二批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 与 builtinCveDetection_test.go 同口径（用 httptest 模拟漏洞靶标 + 已修复对照组），
// 单独成文件是因为第二批新增了两种需要重点验证的判定形态：
//   · **两步复合**（状态码 + 响应体特征同时成立）——Logic 写错就会退化成"只要 200 就报"；
//   · **时间盲注**（Tomcat CGI 注入 ping）——基线取错步骤会恒真或恒假；
//   · **跨步骤共享变量**（Tomcat PUT 的随机文件名）——每步各自随机会让模版静默失效。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const batch2Passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

// TestBuiltinCveDetectionBatch2 第二批模版的"有漏洞特征必命中 / 已修复必不命中"
func TestBuiltinCveDetectionBatch2(t *testing.T) {
	cases := []struct {
		vulnIde      string
		desc         string
		vulnHandler  http.HandlerFunc
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2010-0738",
			desc:    "JBoss JMX Console：管理台页面可未认证访问",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/jmx-console") {
					_, _ = w.Write([]byte("<html><title>JBoss JMX Management Console</title><h2>JMX Agent View</h2></html>"))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2015-1427",
			desc:    "Elasticsearch Groovy：script_fields 逃逸沙箱回显 id 输出",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "script_fields") {
					_, _ = w.Write([]byte(`{"hits":{"hits":[{"fields":{"tss":["uid=0(root) gid=0(root) groups=0(root)"]}}]}}`))
					return
				}
				_, _ = w.Write([]byte(`{"hits":{"hits":[]}}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"error":"scripting is disabled","status":400}`))
			},
		},
		{
			vulnIde: "vuln-cve-2018-12613",
			desc:    "phpMyAdmin：target 参数二次编码穿越读取 /etc/passwd",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, "%253f") {
					_, _ = w.Write([]byte(batch2Passwd))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2018-17246",
			desc:    "Kibana：apis 参数路径穿越读取 /etc/passwd",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/api/console/api_server") && strings.Contains(r.URL.RawQuery, "..") {
					_, _ = w.Write([]byte(`{"statusCode":500,"message":"` + strings.ReplaceAll(batch2Passwd, "\n", " ") + `"}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2018-9995",
			desc:    "TBK DVR：Cookie uid=admin 即被当作管理员，返回用户列表",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/device.rsp" && strings.Contains(r.Header.Get("Cookie"), "uid=admin") {
					_, _ = w.Write([]byte(`{"ret":"OK","user":[{"userName":"admin","password":"0e7f1a"}]}`))
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2019-1653",
			desc:    "Cisco RV320：未授权下载配置导出文件",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cgi-bin/config.exp" {
					_, _ = w.Write([]byte("sysUser.1.name=admin\nsysUser.1.PASSWD=$1$abc\nipAddr.1=192.168.1.1\n"))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2019-3396",
			desc:    "Confluence Widget Connector：_template 用 file:// 渲染本地文件",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/rest/tinymce/1/macro/preview" {
					body, _ := io.ReadAll(r.Body)
					if strings.Contains(string(body), "file://") {
						_, _ = w.Write([]byte(`{"html":"<pre>` + strings.ReplaceAll(batch2Passwd, "\n", " ") + `</pre>"}`))
						return
					}
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"message":"not permitted"}`, http.StatusForbidden)
			},
		},
		{
			vulnIde: "vuln-cve-2019-18935",
			desc:    "Telerik：RadAsyncUpload 处理器返回固定的已注册提示",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "Telerik.Web.UI.WebResource.axd") && r.URL.Query().Get("type") == "rau" {
					_, _ = w.Write([]byte(`{"message":"RadAsyncUpload handler is registered successfully, however, it may not be accessed directly."}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2020-14179",
			desc:    "Jira：未认证可访问自定义字段页面",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "QueryComponent") {
					_, _ = w.Write([]byte(`<html><body><h1>Custom Fields</h1><ul><li>customfield_10001 - 手机号</li></ul></body></html>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/login.jsp", http.StatusFound)
			},
		},
		{
			vulnIde: "vuln-cve-2020-25078",
			desc:    "D-Link 摄像头：未授权接口直接返回管理员凭据",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/config/getuser" {
					_, _ = w.Write([]byte("name=admin&password=YWRtaW4xMjM=&priv=admin\n"))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2021-21234",
			desc:    "Spring Boot Actuator logview：filename 参数路径穿越",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "logview") && strings.Contains(r.URL.RawQuery, "..") {
					w.Header().Set("Content-Type", "text/plain")
					_, _ = w.Write([]byte(batch2Passwd))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2021-33044",
			desc:    "大华设备：loginType=Loopback 空口令登录成功并下发 session",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/RPC2_Login" {
					body, _ := io.ReadAll(r.Body)
					if strings.Contains(string(body), "Loopback") {
						_, _ = w.Write([]byte(`{"id":1,"params":{"keepAliveInterval":60},"result":true,"session":"3f2a1b9c"}`))
						return
					}
				}
				_, _ = w.Write([]byte(`{"id":1,"result":false,"error":{"code":401}}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"id":1,"result":false,"error":{"code":401}}`))
			},
		},
		{
			vulnIde: "vuln-cve-2023-28432",
			desc:    "MinIO：bootstrap/v1/verify 未鉴权返回环境变量（含 root 口令）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/minio/bootstrap/v1/verify" {
					_, _ = w.Write([]byte(`{"MinioEnv":{"MINIO_ROOT_USER":"minioadmin","MINIO_ROOT_PASSWORD":"minioadmin"},"MinioEndpoints":[]}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "Access Denied", http.StatusForbidden)
			},
		},
		{
			vulnIde: "vuln-cve-2023-46805",
			desc:    "Ivanti Connect Secure：totp 前缀穿越到 system-information",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "system-information") {
					_, _ = w.Write([]byte(`{"system-information":{"softwareVersion":"22.5.1","productName":"Ivanti Connect Secure"}}`))
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2024-3273",
			desc:    "D-Link NAS：Base64 编码命令被拼接执行并回显输出",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "nas_sharing.cgi") &&
					strings.Contains(r.URL.RawQuery, "Y2F0IC9ldGMvcGFzc3dk") {
					_, _ = w.Write([]byte("Content-type: text/plain\n\n" + batch2Passwd))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2019-0232",
			desc:    "Tomcat CGI：注入 ping 后耗时显著长于基线（时间盲注判定）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.RawQuery, "ping") {
					time.Sleep(5 * time.Second)
				}
				_, _ = w.Write([]byte("Hello World"))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("Hello World"))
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

// TestTomcatPutTemplateSharesFilenameAcrossSteps Tomcat PUT 模版的三步必须用**同一个文件名**。
//
// 为什么单独测：模版在**第一步**的 AdditionalParams 里生成随机文件名
// （`$f=tss_poc_{{randAlphaNum8}}.txt`），后两步靠 `$f` 引用。模板上下文在一次 Run()
// 的多个步骤之间是共享的，所以这可行；但一旦有人改成"每步各自写 {{randAlphaNum8}}"，
// 三步就会拿到三个不同文件名——PUT 成功、GET 必然 404、模版**永远不命中且不报错**。
// 本测试直接断言"服务端看到的 PUT/GET/DELETE 是同一个路径"，把这个隐性契约钉死。
func TestTomcatPutTemplateSharesFilenameAcrossSteps(t *testing.T) {
	var putPath, getPath, deletePath, stored string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			putPath = r.URL.Path
			body, _ := io.ReadAll(r.Body)
			stored = string(body)
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			getPath = r.URL.Path
			if stored != "" && r.URL.Path == putPath {
				_, _ = w.Write([]byte(stored))
				return
			}
			http.NotFound(w, r)
		case http.MethodDelete:
			deletePath = r.URL.Path
			stored = ""
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2017-12617"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("应命中（PUT 写入后 GET 能读回标记串）")
	}
	if putPath == "" || getPath == "" {
		t.Fatalf("PUT/GET 未都执行到（put=%q get=%q）", putPath, getPath)
	}
	if putPath != getPath {
		t.Fatalf("PUT 与 GET 的文件名不一致（put=%q get=%q）——模版会静默失效", putPath, getPath)
	}
	if deletePath != putPath {
		t.Fatalf("DELETE 应清理同一个文件（put=%q delete=%q）", putPath, deletePath)
	}
	if !strings.HasSuffix(putPath, ".txt") {
		t.Fatalf("只允许写无害的 .txt 测试文件，实际 %q", putPath)
	}
}

// TestBuiltinCveVersionTemplatesBatch2 第二批版本区间模版的"受影响/已修复/插件不存在"三态
func TestBuiltinCveVersionTemplatesBatch2(t *testing.T) {
	cases := []struct {
		vulnIde  string
		readme   string
		affected string
		fixed    string
	}{
		{vulnIde: "vuln-cve-2020-35489", readme: "/wp-content/plugins/contact-form-7/readme.txt", affected: "5.3.1", fixed: "5.3.2"},
		{vulnIde: "vuln-cve-2023-3460", readme: "/wp-content/plugins/ultimate-member/readme.txt", affected: "2.6.6", fixed: "2.6.7"},
		{vulnIde: "vuln-cve-2024-1071", readme: "/wp-content/plugins/ultimate-member/readme.txt", affected: "2.8.2", fixed: "2.8.3"},
		{vulnIde: "vuln-cve-2024-44000", readme: "/wp-content/plugins/litespeed-cache/readme.txt", affected: "6.5.0.0", fixed: "6.5.0.1"},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			serve := func(version string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == c.readme {
						_, _ = w.Write([]byte("=== Plugin ===\nStable tag: " + version + "\nRequires at least: 5.0\n"))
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
			if found, _ := runBuiltinTemplate(t, c.vulnIde, func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			}); found {
				t.Fatal("插件不存在时不应命中（版本取不到不能默认命中）")
			}
		})
	}
}
