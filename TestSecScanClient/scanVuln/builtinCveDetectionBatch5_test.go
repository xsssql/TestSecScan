package scanVuln

// builtinCveDetectionBatch5_test.go —— 第五批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 本批的模版都经过 NVD（services.nvd.nist.gov）逐条核对后才写（受影响区间/CVSS/CWE 以 NVD 为准），
// 因此这里重点验证两类判定：
//   · **版本区间**：4 份 WordPress 插件模版（WP Fastest Cache / Tatsu / WP GDPR / WP Statistics），
//     含一个"取等号上界"（WP Statistics ≤ 14.5，用 versionLte）。
//   · **时间盲注 + payload 枚举**（D-Link NAS CVE-2024-10914）：模版对**同一注入点枚举 5 种 shell 写法**
//     （分号/引号/$()/管道/&&），每种各跑一整趟"基线 + 注入"序列。这里断言"只有真正会阻塞的写法才命中"，
//     且"完全不阻塞的靶标不命中"——避免把"发了一堆请求"当成命中。
//   · **PHP 配置注入**（Juniper J-Web CVE-2023-36845）：断言请求串必须带 PHPRC=/dev/fd/0 且请求体带
//     auto_prepend_file，靶标才会回显本地文件。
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

const batch5Passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

// TestBuiltinCveVersionTemplatesBatch5 第五批版本区间模版的三态
func TestBuiltinCveVersionTemplatesBatch5(t *testing.T) {
	cases := []struct {
		vulnIde  string
		readme   string
		affected string
		fixed    string
	}{
		{vulnIde: "vuln-cve-2023-6063", readme: "/wp-content/plugins/wp-fastest-cache/readme.txt", affected: "1.2.1", fixed: "1.2.2"},
		{vulnIde: "vuln-cve-2021-25094", readme: "/wp-content/plugins/tatsu/readme.txt", affected: "3.3.11", fixed: "3.3.12"},
		{vulnIde: "vuln-cve-2018-19207", readme: "/wp-content/plugins/wp-gdpr-compliance/readme.txt", affected: "1.4.2", fixed: "1.4.3"},
		// 取等号上界：14.5 本身受影响，14.6 不受影响
		{vulnIde: "vuln-cve-2024-2194", readme: "/wp-content/plugins/wp-statistics/readme.txt", affected: "14.5", fixed: "14.6"},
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

// TestBuiltinCve2024_10914TimeBasedPayloadEnumeration D-Link NAS 命令注入：
// 只有"真正让服务端阻塞"的注入写法才命中；完全不阻塞的靶标不得命中。
func TestBuiltinCve2024_10914TimeBasedPayloadEnumeration(t *testing.T) {
	newSrv := func(blocking bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := r.URL.Query().Get("name") // Query() 返回已解码的值
			if blocking && strings.Contains(name, "sleep") {
				time.Sleep(6 * time.Second)
			}
			_, _ = w.Write([]byte("OK"))
		}))
	}

	// 靶标存在命令注入（会把 name 拼进 shell 执行）→ 命中
	vulnSrv := newSrv(true)
	defer vulnSrv.Close()
	sc := newLocalScanner(t, vulnSrv, loadBuiltinTemplate(t, "vuln-cve-2024-10914"), 200)
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("存在命令注入的靶标应命中（found=%v err=%v）", found, err)
	}

	// 靶标不做命令拼接（已修复/非该型号）→ 不命中
	fixedSrv := newSrv(false)
	defer fixedSrv.Close()
	sc2 := newLocalScanner(t, fixedSrv, loadBuiltinTemplate(t, "vuln-cve-2024-10914"), 200)
	if _, found, err := sc2.Run(); err != nil || found {
		t.Fatalf("不阻塞的靶标不应命中（found=%v err=%v）", found, err)
	}
}

// TestBuiltinCve2023_36845PhprcInjection Juniper J-Web：请求必须同时带 PHPRC 与 auto_prepend_file。
func TestBuiltinCve2023_36845PhprcInjection(t *testing.T) {
	newSrv := func(echoFile bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			phprc := strings.Contains(r.URL.RawQuery, "PHPRC=/dev/fd/0")
			prepend := strings.Contains(string(body), "auto_prepend_file")
			if echoFile && phprc && prepend {
				// 模拟 J-Web 把 /etc/passwd 当预置文件回显（无 PHP 标签 → 原样打印）。
				// 页面带品牌串 "Juniper"：在役模版（`poc/yaml/cve/` 的权威版）的判据是
				// 「200 + 正文含 root:.*:0:0: + 正文含 Juniper」三条同时成立，真实 J-Web 页面
				// 本来就带品牌串，这里照实模拟。
				// 2026-10-15：本用例此前跑的是**已停读的旧库** `poc/cn/yaml` 里的同名模版
				//（只判 root:x:0:0:）。模版库校验根目录改指在役库后，这里改用权威版判据。
				_, _ = w.Write([]byte("<html><head><title>Juniper Web Device Manager</title></head><body>" +
					batch5Passwd + "</body></html>"))
				return
			}
			_, _ = w.Write([]byte("<html><body>Juniper J-Web</body></html>"))
		}))
	}

	// 存在 PHPRC 注入 → 命中
	vulnSrv := newSrv(true)
	defer vulnSrv.Close()
	sc := newLocalScanner(t, vulnSrv, loadBuiltinTemplate(t, "vuln-cve-2023-36845"), 200)
	if _, found, err := sc.Run(); err != nil || !found {
		t.Fatalf("存在 PHPRC 注入的靶标应命中（found=%v err=%v）", found, err)
	}

	// 已修复：PHP 环境不可注入 → 不命中
	fixedSrv := newSrv(false)
	defer fixedSrv.Close()
	sc2 := newLocalScanner(t, fixedSrv, loadBuiltinTemplate(t, "vuln-cve-2023-36845"), 200)
	if _, found, err := sc2.Run(); err != nil || found {
		t.Fatalf("已修复靶标不应命中（found=%v err=%v）", found, err)
	}
}
