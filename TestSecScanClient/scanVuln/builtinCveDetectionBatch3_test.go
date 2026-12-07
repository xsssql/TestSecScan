package scanVuln

// builtinCveDetectionBatch3_test.go —— 第三批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 本批新增两类需要重点验证的形态：
//   · **两步带状态提取**（Bricks CVE-2024-25600）：第 1 步 GET 首页正则提取 REST nonce，
//     第 2 步把 nonce 代入 POST 载荷。这条链路最容易出错的地方是"nonce 没取到/取错"，
//     而失败表现是"模版静默不命中"，所以用模拟靶标断言 nonce 确实被代入并生效。
//   · **闭区间版本判定**（Really Simple Security CVE-2024-10924）：受影响区间两端都闭
//     （9.0.0 与 9.1.1.1 都受影响），故用 versionGte + versionLte。这里专门测边界三态：
//     区间内命中、区间外（更老/更新）都不命中。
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

const batch3Passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

// TestBuiltinCveDetectionBatch3 第三批模版的"有漏洞特征必命中 / 已修复必不命中"
func TestBuiltinCveDetectionBatch3(t *testing.T) {
	cases := []struct {
		vulnIde      string
		desc         string
		vulnHandler  http.HandlerFunc
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2021-42392",
			desc:    "H2 Console：控制台页面未认证可打开",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "h2-console") {
					_, _ = w.Write([]byte(`<html><head><title>H2 Console</title></head><body><form action="login.do">H2 Database Engine</form></body></html>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2021-36749",
			desc:    "Apache Druid：HTTP inputSource 接受 file:// 读取本地文件",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "file:///etc/passwd") {
					_, _ = w.Write([]byte(`{"data":[{"line":"` + strings.ReplaceAll(batch3Passwd, "\n", `"},{"line":"`) + `"}]}`))
					return
				}
				_, _ = w.Write([]byte(`{"error":"unsupported protocol"}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"error":"unsupported inputSource type"}`, http.StatusBadRequest)
			},
		},
		{
			vulnIde: "vuln-cve-2021-28164",
			desc:    "Jetty：%2e 规范化绕过返回 WEB-INF/web.xml",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, "%2e") {
					_, _ = w.Write([]byte(`<?xml version="1.0"?><web-app><servlet><servlet-name>x</servlet-name></servlet></web-app>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2021-22911",
			desc:    "Rocket.Chat：callAnon 未认证方法调用被接受",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "method.callAnon") {
					_, _ = w.Write([]byte(`{"message":"{\"msg\":\"result\",\"id\":\"1\",\"result\":[]}","success":true}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"success":false,"error":"unauthorized"}`))
			},
		},
		{
			vulnIde: "vuln-cve-2024-1709",
			desc:    "ScreenConnect：带斜杠路径绕过鉴权打开安装向导",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/SetupWizard.aspx") {
					_, _ = w.Write([]byte(`<html><title>Setup Wizard</title><body>ConnectWise ScreenConnect Setup</body></html>`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/Login", http.StatusFound)
			},
		},
		{
			vulnIde: "vuln-cve-2022-22963",
			desc:    "Spring Cloud Function：SpEL 被求值导致 waitFor 阻塞（时间盲注）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("spring.cloud.function.routing-expression"), "waitFor") {
					time.Sleep(6 * time.Second)
				}
				_, _ = w.Write([]byte(`{"error":"no function"}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"error":"no function"}`))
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

// TestBricksTemplateExtractsNonceFromHomepage Bricks 模版的"首页取 nonce → 代入 POST"链路。
//
// 断言重点：① 第二步提交的 JSON 里确实带上了第一步从首页提取的 nonce（不是空串、不是模板原文）；
// ② nonce 不匹配时（已修复靶标 / 取错）不命中 —— 避免"载荷照发、结果照报"的假阳性。
func TestBricksTemplateExtractsNonceFromHomepage(t *testing.T) {
	const nonce = "a1b2c3d4e5"

	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`<html><body><script>var bricksData = {"nonce":"` + nonce + `","postId":1};</script></body></html>`))
		case strings.Contains(r.URL.Path, "/wp-json/bricks/v1/render_element"):
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			if strings.Contains(gotBody, `"nonce":"`+nonce+`"`) && strings.Contains(gotBody, "TSS-25600-MARKER") {
				_, _ = w.Write([]byte(`{"data":{"html":"TSS-25600-MARKER"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":"invalid_nonce","message":"Invalid nonce"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2024-25600"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("应从首页提取 nonce 并命中，实际未命中（提交体=%s）", gotBody)
	}
	if !strings.Contains(gotBody, nonce) {
		t.Fatalf("第二步载荷未带上首页提取到的 nonce，实际提交体=%s", gotBody)
	}
	if strings.Contains(gotBody, "$n") || strings.Contains(gotBody, "{{") {
		t.Fatalf("载荷里残留未替换的模板变量，实际提交体=%s", gotBody)
	}

	// 首页不给 nonce（模拟已加固/缓存后的页面）→ 第二步带着空 nonce 只会被服务端拒绝，不得命中
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			_, _ = w.Write([]byte("<html><body>no bricks nonce here</body></html>"))
			return
		}
		// 真实行为：nonce 不合法时接口返回错误，不会回显我们注入的 PHP 输出
		_, _ = w.Write([]byte(`{"code":"invalid_nonce","message":"Invalid nonce"}`))
	}))
	defer srv2.Close()
	sc2 := newLocalScanner(t, srv2, loadBuiltinTemplate(t, "vuln-cve-2024-25600"), 200)
	if _, found, err := sc2.Run(); err != nil || found {
		t.Fatalf("首页取不到 nonce 时不应命中（found=%v err=%v）", found, err)
	}
}

// TestBuiltinCveVersionTemplatesBatch3 第三批版本区间模版的三态（含闭区间边界）
func TestBuiltinCveVersionTemplatesBatch3(t *testing.T) {
	cases := []struct {
		vulnIde string
		path    string
		body    func(version string) string
		// affected/fixed 各给一个版本；tooOld 可选（验证下界，为空则跳过该断言）
		affected string
		fixed    string
		tooOld   string
	}{
		{
			vulnIde: "vuln-cve-2024-27956", path: "/wp-content/plugins/wp-automatic/readme.txt",
			body:     func(v string) string { return "=== WP Automatic ===\nStable tag: " + v + "\n" },
			affected: "3.92.0", fixed: "3.92.1",
		},
		{
			vulnIde: "vuln-cve-2023-6553", path: "/wp-content/plugins/backup-migration/readme.txt",
			body:     func(v string) string { return "=== Backup Migration ===\nStable tag: " + v + "\n" },
			affected: "1.3.7", fixed: "1.3.8",
		},
		{
			vulnIde: "vuln-cve-2023-2732", path: "/wp-content/plugins/mstore-api/readme.txt",
			body:     func(v string) string { return "=== MStore API ===\nStable tag: " + v + "\n" },
			affected: "3.9.2", fixed: "3.9.3",
		},
		{
			// 闭区间：9.0.0 与 9.1.1.1 都受影响，9.1.1.2 起修复；下界之前的版本不受影响
			vulnIde: "vuln-cve-2024-10924", path: "/wp-content/plugins/really-simple-ssl/readme.txt",
			body:     func(v string) string { return "=== Really Simple Security ===\nStable tag: " + v + "\n" },
			affected: "9.1.1.1", fixed: "9.1.1.2", tooOld: "8.9.0",
		},
		{
			// Drupal 7：版本取自 CHANGELOG.txt 首行
			vulnIde: "vuln-cve-2014-3704", path: "/CHANGELOG.txt",
			body:     func(v string) string { return "Drupal " + v + ", 2014-08-06\n------------------------\n" },
			affected: "7.31", fixed: "7.32", tooOld: "6.38",
		},
		{
			// Joomla：版本取自核心清单文件
			vulnIde: "vuln-cve-2015-8562", path: "/administrator/manifests/files/joomla.xml",
			body: func(v string) string {
				return "<?xml version=\"1.0\"?><extension><name>files_joomla</name><version>" + v + "</version></extension>"
			},
			affected: "3.4.5", fixed: "3.4.6",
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
			if found, _ := runBuiltinTemplate(t, c.vulnIde, func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			}); found {
				t.Fatal("组件不存在时不应命中（版本取不到不能默认命中）")
			}
		})
	}
}

// TestBuiltinCve2024_24919CheckPoint Check Point 网关任意文件读取：
// 穿越写在**请求体**里（不是 URL），因此单独验证"请求体被原样送达且被服务端用于拼路径"。
func TestBuiltinCve2024_24919CheckPoint(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/clients/MyCRL" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		if strings.HasPrefix(gotBody, "aCSHELL/") && strings.Contains(gotBody, "etc/passwd") {
			_, _ = w.Write([]byte(batch3Passwd))
			return
		}
		_, _ = w.Write([]byte(""))
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2024-24919"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("应命中（请求体穿越读取 /etc/passwd），实际提交体=%q", gotBody)
	}
	if !strings.HasPrefix(gotBody, "aCSHELL/") {
		t.Fatalf("请求体应保留 aCSHELL/ 前缀（不能被改写），实际 %q", gotBody)
	}

	// 已修复：服务端不再把请求体当路径（返回空/错误）→ 不得命中
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(""))
	}))
	defer srv2.Close()
	sc2 := newLocalScanner(t, srv2, loadBuiltinTemplate(t, "vuln-cve-2024-24919"), 200)
	if _, found, err := sc2.Run(); err != nil || found {
		t.Fatalf("已修复目标不应命中（found=%v err=%v）", found, err)
	}
}
