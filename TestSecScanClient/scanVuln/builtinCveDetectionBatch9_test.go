package scanVuln

// builtinCveDetectionBatch9_test.go —— 第九批内置 CVE 模版（主流 CMS）判定护栏（2026-09-20）
//
// 本批聚焦主流 CMS：
//   · Magento CosmicSting（CVE-2024-34102）：**两步 + OOB** —— 先未认证创建游客购物车拿 cartId，
//     再把带外部实体的 XML 塞进 estimate-shipping-methods，让服务端请求我们的地址。
//     这里断言 cartId 确实来自第 1 步的响应（路径对不上靶标就不回连），
//     以及"不回连则不误报"。
//   · 6 份 WordPress 插件模版（Booster / Ocean Extra / wpForo / MEC Lite / CF7 拖拽上传 / WP-Recall）：
//     全部为版本指纹判定，测"受影响命中 / 已修复不命中 / 插件不存在不命中"三态。
//
// ⚠️ 模版文件在包目录之外，改模版后请加 -count=1 重跑。

import (
	"net/http"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestMagentoCosmicStingOobChain Magento XXE：cartId 取自第 1 步响应，XXE 载荷带反连域名
func TestMagentoCosmicStingOobChain(t *testing.T) {
	defer setDnsLogTestConfig(t, conf.DnsLogPluginConfig{
		Platform: "DNSLog", ConnectSuccess: true, DnsLogUrl: oobTestDnsLogUrl,
	})()

	const cartId = "tss9CartId12345"
	var sawPath, sawBody string

	srv := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/rest/V1/guest-carts":
			// Magento 未认证创建游客购物车：返回带引号的 cartId 字符串
			_, _ = w.Write([]byte(`"` + cartId + `"`))
		case strings.Contains(r.URL.Path, "estimate-shipping-methods"):
			sawPath = r.URL.Path
			body, _ := readAllBody(r)
			sawBody = string(body)
			// 关键：路径里的 cartId 必须来自第 1 步；XXE 实体必须指向反连域名
			if !strings.Contains(sawPath, cartId) {
				http.NotFound(w, r)
				return
			}
			if d := extractOobDomain(sawBody); d != "" {
				addDnsLogTestHit(d, "dns", "10.2.2.2")
			}
			_, _ = w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()

	sc := newLocalScanner(t, srv, loadBuiltinTemplate(t, "vuln-cve-2024-34102"), 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("靶标解析了外部实体并回连应命中；路径=%q 载荷含域名=%v", sawPath, strings.Contains(sawBody, "dns.test.local"))
	}
	if !strings.Contains(sawBody, "<!ENTITY") || !strings.Contains(sawBody, "SYSTEM") {
		t.Fatalf("XXE 载荷应含 DOCTYPE/ENTITY/SYSTEM，实际 %q", sawBody)
	}
	if !strings.Contains(sawBody, "dns.test.local") {
		t.Fatalf("XXE 实体应指向本次执行的反连域名，实际 %q", sawBody)
	}

	// 已修复：接口不再解析 XML（不回连）→ 不误报
	srv2 := newOobMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/rest/V1/guest-carts" {
			_, _ = w.Write([]byte(`"` + cartId + `"`))
			return
		}
		_, _ = w.Write([]byte(`{"message":"Invalid request"}`))
	})
	defer srv2.Close()
	form := loadBuiltinTemplate(t, "vuln-cve-2024-34102")
	for i := range form.MatchRules {
		if strings.EqualFold(strings.TrimSpace(form.MatchRules[i].MatchType), "oob") {
			form.MatchRules[i].OobWaitMs = 300 // 负向用例不必等满窗口
		}
	}
	sc2 := newLocalScanner(t, srv2, form, 200)
	if _, found, err := sc2.Run(); err != nil || found {
		t.Fatalf("已修复目标不应命中（found=%v err=%v）", found, err)
	}
}

// TestBuiltinCveVersionTemplatesBatch9 第九批 WordPress 插件模版的三态（含区间下界）
func TestBuiltinCveVersionTemplatesBatch9(t *testing.T) {
	cases := []struct {
		vulnIde  string
		readme   string
		affected string
		fixed    string
		tooOld   string
	}{
		{vulnIde: "vuln-cve-2024-13744", readme: "/wp-content/plugins/woocommerce-jetpack/readme.txt", affected: "7.2.4", fixed: "7.2.5", tooOld: "4.0.0"},
		{vulnIde: "vuln-cve-2025-3472", readme: "/wp-content/plugins/ocean-extra/readme.txt", affected: "2.4.6", fixed: "2.4.7"},
		{vulnIde: "vuln-cve-2026-28562", readme: "/wp-content/plugins/wpforo/readme.txt", affected: "2.4.14", fixed: "2.4.15", tooOld: "2.3.9"},
		{vulnIde: "vuln-cve-2021-4458", readme: "/wp-content/plugins/modern-events-calendar-lite/readme.txt", affected: "6.3.0", fixed: "6.4.0"},
		{vulnIde: "vuln-cve-2025-3515", readme: "/wp-content/plugins/drag-and-drop-multiple-file-upload-contact-form-7/readme.txt", affected: "1.3.8.9", fixed: "1.3.9.0"},
		{vulnIde: "vuln-cve-2025-1323", readme: "/wp-content/plugins/wp-recall/readme.txt", affected: "16.26.10", fixed: "16.26.12"},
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
			if c.tooOld != "" {
				if found, _ := runBuiltinTemplate(t, c.vulnIde, serve(c.tooOld)); found {
					t.Fatalf("低于受影响下界的版本 %s 不应命中", c.tooOld)
				}
			}
			if found, _ := runBuiltinTemplate(t, c.vulnIde, func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			}); found {
				t.Fatal("插件不存在时不应命中（版本取不到不能默认命中）")
			}
		})
	}
}
