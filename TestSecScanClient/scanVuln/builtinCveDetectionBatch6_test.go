package scanVuln

// builtinCveDetectionBatch6_test.go —— 第六批内置 CVE 模版的"判定行为"端到端护栏（2026-09-20）
//
// 本批模版同样先查 NVD 再写；其中 3 份是"机制由 NVD 确认、具体端点/载荷按公开 PoC 重建"的
// 低置信度模版（Serv-U / Telesquare / TP-Link），Description 里都写了"未命中不代表不存在"。
// 这里验证它们的判定链路确实按设计工作（命中/不命中两侧都测）：
//   · Serv-U：InternalDir/InternalFile 穿越读文件（两种斜杠写法任一命中）；
//   · Telesquare：Cmd 参数命令输出回显；
//   · TP-Link：country 参数枚举 4 种 shell 写法的时间盲注。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

const batch6Passwd = "root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"

// TestBuiltinCveDetectionBatch6 第六批模版的"有漏洞特征必命中 / 已修复必不命中"
func TestBuiltinCveDetectionBatch6(t *testing.T) {
	cases := []struct {
		vulnIde      string
		desc         string
		vulnHandler  http.HandlerFunc
		fixedHandler http.HandlerFunc
	}{
		{
			vulnIde: "vuln-cve-2024-28995",
			desc:    "SolarWinds Serv-U：InternalDir/InternalFile 穿越读 /etc/passwd",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("InternalDir") != "" && q.Get("InternalFile") != "" &&
					strings.Contains(q.Get("InternalDir"), "..") {
					_, _ = w.Write([]byte(batch6Passwd))
					return
				}
				_, _ = w.Write([]byte("<html>Serv-U</html>"))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("<html>Serv-U</html>"))
			},
		},
		{
			vulnIde: "vuln-cve-2024-29269",
			desc:    "Telesquare：Cmd 参数被拼进系统命令，输出回显",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "admin.cgi") && r.URL.Query().Get("Cmd") != "" {
					_, _ = w.Write([]byte("uid=0(root) gid=0(root) groups=0(root)\n"))
					return
				}
				http.NotFound(w, r)
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("<html>login required</html>"))
			},
		},
		{
			vulnIde: "vuln-cve-2023-1389",
			desc:    "TP-Link Archer：country 被拼进 popen()，注入 sleep 后耗时变长（时间盲注）",
			vulnHandler: func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if strings.Contains(r.PostFormValue("country"), "sleep") {
					time.Sleep(6 * time.Second)
				}
				_, _ = w.Write([]byte(`{"success":true}`))
			},
			fixedHandler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"success":true}`))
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

// TestBuiltinCveVersionTemplatesBatch6 第六批版本区间模版的三态（取等号上界）
func TestBuiltinCveVersionTemplatesBatch6(t *testing.T) {
	cases := []struct {
		vulnIde  string
		readme   string
		affected string
		fixed    string
	}{
		// Booster for WooCommerce：受影响 ≤ 5.4.3（NVD 未给修复版本），故用 versionLte
		{vulnIde: "vuln-cve-2021-34646", readme: "/wp-content/plugins/woocommerce-jetpack/readme.txt", affected: "5.4.3", fixed: "5.4.4"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.vulnIde, func(t *testing.T) {
			serve := func(version string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == c.readme {
						_, _ = w.Write([]byte("=== Booster ===\nStable tag: " + version + "\n"))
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
