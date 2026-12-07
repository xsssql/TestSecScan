package scanVuln

// builtinCveDetection_test.go —— 内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 与 builtinCveTemplates_test.go 的分工：
//   · 那个文件只保证"模版能被引擎求值"（语法/函数/正则不报错）；
//   · 本文件保证"模版的判定逻辑真的会命中"——用本地 httptest 服务**模拟漏洞靶标**，
//     把真实的模版文件交给真实的扫描引擎跑一遍，断言：
//       ① 靶标表现出漏洞特征时 → found=true；
//       ② 靶标表现正常（已修复）时 → found=false（防止"什么都命中"的误报模版）。
//
// 为什么必须做这一步：模版的 MatchRules 是一段"声明式配置"，写错了不会有任何编译错误——
// 典型写错方式（本文件就是为了拦住它们）：
//   · ResponseIndex 指到了错误的步骤（判定读的是别一步的响应）；
//   · Target/Condition 组合不对（如用 status 去比 body 的内容）；
//   · 多规则 Logic 串成 and 但本意是 or（或反之）；
//   · payload 被引擎二次编码/改写，靶标收到的不是预期内容（用 RequestURI 断言）。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// builtinTemplateIndex 按 VulnIde 索引内置模版库（文件名即 VulnIde.yaml，可位于顶层或任意深度子目录）
//
// 2026-09-20 目录调整后 CVE 模版在 `poc/cn/yaml/<CVE 编号>/` 下，这里用递归索引把
// "VulnIde → 文件路径"的查找集中一处；找不到时直接失败（而不是返回空模版），
// 否则目录一变动，所有用例都会"跑一个空模版"然后以奇怪的理由失败。
var builtinTemplateIndexOnce sync.Once
var builtinTemplateIndex map[string]string
var builtinTemplateIndexErr error

func builtinTemplatePath(vulnIde string) (string, error) {
	builtinTemplateIndexOnce.Do(func() {
		builtinTemplateIndex = make(map[string]string)
		builtinTemplateIndexErr = filepath.WalkDir(builtinYamlPocRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".yaml") {
				return nil
			}
			ide := strings.TrimSuffix(d.Name(), ".yaml")
			if prev, dup := builtinTemplateIndex[ide]; dup {
				return fmt.Errorf("VulnIde %s 在内置模版库中出现多次：%s / %s", ide, prev, path)
			}
			builtinTemplateIndex[ide] = path
			return nil
		})
	})
	if builtinTemplateIndexErr != nil {
		return "", builtinTemplateIndexErr
	}
	p, ok := builtinTemplateIndex[vulnIde]
	if !ok {
		return "", fmt.Errorf("内置模版库中找不到 %s.yaml", vulnIde)
	}
	return p, nil
}

// loadBuiltinTemplate 按 VulnIde 读取内置模版（文件名即 VulnIde.yaml，递归查找子目录）
func loadBuiltinTemplate(t *testing.T, vulnIde string) *conf.VulnFormYaml {
	t.Helper()
	path, err := builtinTemplatePath(vulnIde)
	if err != nil {
		t.Fatalf("定位模版 %s 失败: %v", vulnIde, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取模版 %s 失败: %v", vulnIde, err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("模版 %s 解析失败: %v", vulnIde, err)
	}
	return &form
}

// runBuiltinTemplate 把内置模版跑在模拟靶标上，返回是否命中
func runBuiltinTemplate(t *testing.T, vulnIde string, handler http.HandlerFunc) (bool, int64) {
	t.Helper()
	srv := httptest.NewServer(handler)
	defer srv.Close()
	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, vulnIde), 200)
	pkgNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("模版 %s 执行失败: %v", vulnIde, err)
	}
	return found, pkgNum
}

// TestBuiltinCveDetectionHitAndMiss 一张表覆盖各类判定形态的"命中 / 不命中"
func TestBuiltinCveDetectionHitAndMiss(t *testing.T) {
	const passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

	cases := []struct {
		vulnIde string
		desc    string
		// vulnHandler 模拟"存在漏洞"的目标
		vulnHandler http.HandlerFunc
		// fixedHandler 模拟"已修复/正常"的目标（期望不命中）
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2021-41773",
			desc:    "Apache 2.4.49 路径穿越：按原始 URI（含 .%2e）回显 /etc/passwd",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, ".%2e") && strings.HasSuffix(r.URL.Path, "/etc/passwd") {
					_, _ = w.Write([]byte(passwd))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2021-42013",
			desc:    "Apache 2.4.50 双层编码穿越：%252e 必须原样出现在请求行里",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, "%252e") {
					_, _ = w.Write([]byte(passwd))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2017-9841",
			desc:    "PHPUnit eval-stdin：回显请求体里的 PHP 代码执行结果",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/eval-stdin.php") {
					body, _ := io.ReadAll(r.Body)
					// 模拟 eval('?>' . body)：把 echo 的字符串原样输出
					if strings.Contains(string(body), "TSS-9841-MARKER") {
						_, _ = w.Write([]byte("TSS-9841-MARKER"))
					}
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2019-16759",
			desc:    "vBulletin widget_php：回显 code 里的标记串",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/ajax/render/widget_php" {
					body, _ := io.ReadAll(r.Body)
					if strings.Contains(string(body), "TSS-16759-MARKER") {
						_, _ = w.Write([]byte(`{"template":"<div>TSS-16759-MARKER</div>"}`))
					}
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2018-13379",
			desc:    "Fortinet SSL VPN：sslvpn_websession 以 var fgt_lang 开头",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/remote/fgt_lang" {
					_, _ = w.Write([]byte("var fgt_lang = {\n\"en\":\"English\"\n};\n"))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2021-3129",
			desc:    "Laravel Ignition：health-check 回显 can_execute_commands",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/_ignition/health-check" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"can_execute_commands":true}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			},
		},
		{
			vulnIde: "vuln-cve-2016-4437",
			desc:    "Shiro rememberMe：非法 cookie 触发 rememberMe=deleteMe 回写",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("Cookie"), "rememberMe=") {
					http.SetCookie(w, &http.Cookie{Name: "rememberMe", Value: "deleteMe"})
				}
				_, _ = w.Write([]byte("ok"))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("ok"))
			},
		},
		{
			vulnIde: "vuln-cve-2022-26134",
			desc:    "Confluence OGNL：命令输出写在 X-Cmd-Response 响应头里",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, "%24%7B") {
					w.Header().Set("X-Cmd-Response", "uid=0(root) gid=0(root) groups=0(root)")
					_, _ = w.Write([]byte(""))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		},
		{
			vulnIde: "vuln-cve-2020-5902",
			desc:    "F5 TMUI：fileRead 命中即算（两条规则是 or 关系，tmshCmd 那步失败也不影响）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "fileRead.jsp") {
					_, _ = w.Write([]byte(passwd))
					return
				}
				http.Error(w, "denied", http.StatusForbidden)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "denied", http.StatusForbidden)
			},
		},
		{
			vulnIde: "vuln-cve-2023-42793",
			desc:    "TeamCity：未认证创建 RPC2 令牌返回令牌 XML",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && r.URL.Path == "/app/rest/users/id:1/tokens/RPC2" {
					_, _ = w.Write([]byte(`<token name="RPC2" creationTime="20230920" value="1234567890"/>`))
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2024-27198",
			desc:    "TeamCity 2023.11.3：/p?jsp= 绕过鉴权后返回 <server 信息",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.RequestURI, "jsp=/app/rest/server") {
					_, _ = w.Write([]byte(`<server version="2023.11.1" versionMajor="2023" versionMinor="11"/>`))
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2022-40684",
			desc:    "Fortinet：伪造 Forwarded 头后到达 CLI 层（500 + http_status）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("Forwarded"), "127.0.0.1") {
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`{"http_status":500,"cli_error":"unknown action 0"}`))
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2023-28121",
			desc:    "WooCommerce Payments：带伪造头即被当作管理员，返回用户列表",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-WCPAY-PLATFORM-CHECKOUT-USER") != "" {
					_, _ = w.Write([]byte(`[{"id":1,"name":"admin","slug":"admin"}]`))
					return
				}
				http.Error(w, `{"code":"rest_cannot_access"}`, http.StatusUnauthorized)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"code":"rest_cannot_access"}`, http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2023-23752",
			desc:    "Joomla：未授权读取配置，返回含 dbtype 的 JSON",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/api/index.php/v1/config/application") {
					_, _ = w.Write([]byte(`{"data":[{"type":"application","attributes":{"sitename":"x","dbtype":"mysqli","host":"db"}}]}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"errors":[{"title":"Forbidden"}]}`, http.StatusForbidden)
			},
		},
		{
			vulnIde: "vuln-cve-2018-7600",
			desc:    "Drupalgeddon2：printf 回调把 #markup 渲染进响应",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "#post_render") {
					_, _ = w.Write([]byte(`[{"command":"insert","data":"TSS-7600-MARKER"}]`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "not acceptable", http.StatusNotAcceptable)
			},
		},
		{
			vulnIde: "vuln-cve-2019-10758",
			desc:    "Mongo Express：checkValid 回显 execSync 的输出",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/checkValid" {
					_, _ = w.Write([]byte(`{"ok":true,"output":"uid=0(root) gid=0(root) groups=0(root)\n"}`))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2021-34473",
			desc:    "Exchange ProxyShell：X-OWA-Version 指纹 + autodiscover SSRF 返回 200",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-OWA-Version", "15.1.2308.8")
				if strings.Contains(r.URL.Path, "/autodiscover/autodiscover.json") {
					_, _ = w.Write([]byte(`{"error":"nspi"}`))
					return
				}
				_, _ = w.Write([]byte("<html>logon</html>"))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-OWA-Version", "15.1.2308.8")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
		},
		{
			vulnIde: "vuln-cve-2022-30525",
			desc:    "Zyxel 命令注入：注入 sleep 后耗时显著长于基线（时间盲注判定）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "sleep") {
					time.Sleep(6 * time.Second)
				}
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"status":"ok"}`))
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

// TestBuiltinCveVersionTemplatesHitAndMiss 版本区间类模版（WordPress 插件等）的端到端判定：
// 受影响版本命中、已修复版本不命中、插件不存在不命中（防止"取不到版本就默认命中"）。
func TestBuiltinCveVersionTemplatesHitAndMiss(t *testing.T) {
	cases := []struct {
		vulnIde  string
		readme   string // readme.txt 的请求路径
		affected string // 受影响版本
		fixed    string // 已修复版本
	}{
		{vulnIde: "vuln-cve-2020-11738", readme: "/wp-content/plugins/duplicator/readme.txt", affected: "1.3.27", fixed: "1.3.28"},
		{vulnIde: "vuln-cve-2023-5360", readme: "/wp-content/plugins/royal-elementor-addons/readme.txt", affected: "1.3.78", fixed: "1.3.79"},
		{vulnIde: "vuln-cve-2023-32243", readme: "/wp-content/plugins/essential-addons-for-elementor-lite/readme.txt", affected: "5.7.1", fixed: "5.7.2"},
		{vulnIde: "vuln-cve-2023-6000", readme: "/wp-content/plugins/popup-builder/readme.txt", affected: "4.2.2", fixed: "4.2.3"},
		{vulnIde: "vuln-cve-2014-9734", readme: "/wp-content/plugins/revslider/readme.txt", affected: "4.1.4", fixed: "4.2"},
		{vulnIde: "vuln-cve-2024-28890", readme: "/wp-content/plugins/forminator/readme.txt", affected: "1.28.0", fixed: "1.29.0"},
	}

	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			serve := func(version string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == c.readme {
						_, _ = w.Write([]byte("=== Plugin ===\nContributors: someone\nStable tag: " + version + "\nRequires at least: 5.0\n"))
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
			// 插件不存在（readme.txt 404）→ 必须不命中
			if found, _ := runBuiltinTemplate(t, c.vulnIde, func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			}); found {
				t.Fatal("插件不存在时不应命中（版本取不到不能默认命中）")
			}
		})
	}
}

// TestBuiltinCve2020_11022JQuery 版本区间类模版的多路径形态：
// 两个步骤各自独立判定版本（第一个路径不存在时，第二个路径仍要能命中）。
func TestBuiltinCve2020_11022JQuery(t *testing.T) {
	serve := func(wpPath string, version string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == wpPath {
				_, _ = w.Write([]byte("/*! jQuery v" + version + " | (c) JS Foundation and other contributors | jquery.org/license */\n!function(e,t){...}"))
				return
			}
			http.NotFound(w, r)
		}
	}

	// 通用路径命中
	if found, _ := runBuiltinTemplate(t, "vuln-cve-2020-11022", serve("/js/jquery.min.js", "3.4.1")); !found {
		t.Fatal("通用路径上的 jQuery 3.4.1 应命中")
	}
	// 通用路径不存在、WordPress 路径命中（验证第二步的 or 规则生效）
	if found, _ := runBuiltinTemplate(t, "vuln-cve-2020-11022", serve("/wp-includes/js/jquery/jquery.min.js", "1.12.4")); !found {
		t.Fatal("WordPress 路径上的 jQuery 1.12.4 应命中（第二条规则是 or）")
	}
	// 已修复版本不命中
	if found, _ := runBuiltinTemplate(t, "vuln-cve-2020-11022", serve("/js/jquery.min.js", "3.6.0")); found {
		t.Fatal("jQuery 3.6.0 不应命中")
	}
	// 页面里没有 jQuery 版本信息 → 不命中
	if found, _ := runBuiltinTemplate(t, "vuln-cve-2020-11022", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>no jquery here</body></html>"))
	}); found {
		t.Fatal("取不到 jQuery 版本时不应命中")
	}
}
