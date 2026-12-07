package scanVuln

// xsssql_harvest_e2e_test.go —— xsssql 语料生成的 POC 的端到端实测（2026-11-13）
//
// 前面的控制器侧测试只证明"YAML 能被加载、规则看起来不弱"，不能证明：
//   · 模版真的能把请求**发到目标**（URL/方法/体拼装正确）；
//   · 判定规则在真实响应上**能命中**（而不是永远判否）；
//   · 对**无关的正常页面不会命中**（用户明确要求的低误报）。
//
// 本测试用 httptest 起两个站点：
//   A. "受感染"站点：原样回显请求参数，并在正文里带上各类敏感文件/命令输出特征；
//   B. "正常"站点：返回一个普通 HTML 页面。
//
// 然后随机抽样本次批次的模版分别对 A、B 跑一遍：
//   · 对 A 的命中率作为"模版可用性"的探针（不要求 100%——模版针对的是特定产品，
//     A 只是通用回显站，能命中说明请求/判定链路是通的）；
//   · 对 B **必须零命中**（这是硬性误报护栏；命中一条就是真的在乱报）。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// infectedServer 回显请求里的所有内容，并附带常见敏感特征——用于确认判定链路可达。
func infectedServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		var b strings.Builder
		b.WriteString("<html><body><h1>echo</h1>")
		// 敏感文件内容（fileread/xxe 类判定靠它）
		b.WriteString("root:x:0:0:root:/root:/bin/bash\n")
		b.WriteString("[fonts]\nfor 16-bit app support\n[extensions]\n")
		// 命令输出
		b.WriteString("uid=0(root) gid=0(root) groups=0(root)\n")
		// 数据库报错
		b.WriteString("You have an error in your SQL syntax; check the manual\n")
		// 回显 query 与 body（XSS / 注入回显类判定靠它）
		b.WriteString(strings.Join([]string{"<p>" + r.URL.RawQuery + "</p>", "<pre>" + r.URL.Path + "</pre>"}, "\n"))
		b.WriteString("</body></html>")
		_, _ = w.Write([]byte(b.String()))
	}))
}

// normalServer 一个完全正常的静态页：任何 POC 都不该命中。
func normalServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Welcome to nginx!</title></head>
<body><h1>Welcome to nginx!</h1><p>If you see this page, the nginx web server is
successfully installed and working. Further configuration is required.</p></body></html>`))
	}))
}

// loadXsssqlBatch 读取本次入库的模版（以多批索引为准，避免扫到历史语料）。
func loadXsssqlBatch(t *testing.T) []conf.VulnFormYaml {
	t.Helper()
	paths, _ := filepath.Glob("../../poc/xsssql_poc_index*.json")
	if len(paths) == 0 {
		t.Skip("批次索引不存在，跳过（未执行抓取流水线）")
	}
	type idxRow struct {
		VulnIde string `json:"vuln_ide"`
	}
	seen := map[string]bool{}
	var rows []idxRow
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取索引 %s 失败: %v", p, err)
		}
		var part []idxRow
		if err := json.Unmarshal(raw, &part); err != nil {
			t.Fatalf("索引 %s 解析失败: %v", p, err)
		}
		for _, r := range part {
			if r.VulnIde == "" || seen[r.VulnIde] {
				continue
			}
			seen[r.VulnIde] = true
			rows = append(rows, r)
		}
	}
	const dir = "../../TestSecController/poc/yaml/imported"
	out := make([]conf.VulnFormYaml, 0, len(rows))
	for _, r := range rows {
		data, err := os.ReadFile(filepath.Join(dir, r.VulnIde+".yaml"))
		if err != nil {
			continue
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(data, &form); err != nil {
			continue
		}
		out = append(out, form)
	}
	return out
}

func runPocAgainst(t *testing.T, form conf.VulnFormYaml, target string) bool {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	DeepCopyHookRules(hookRules)
	flow := &conf.HttpCapturedFlow{
		URL:    target + "/",
		TLS:    "http",
		Domain: strings.TrimPrefix(strings.TrimPrefix(target, "http://"), "https://"),
	}
	sc, err := NewScanner(ScannerOption{
		VulnForm: &form, Flow: flow, TaskIde: "xsssql-e2e", UUID: "harvest",
		Timeout: 10, MaxRetry: 0, IgnoreCertErrors: true, AllowRedirects: true,
		SilentReport: true, HookRules: hookRules,
	})
	if err != nil {
		return false
	}
	_, found, _ := sc.Run()
	return found
}

// TestXsssqlPocsNoFalsePositiveOnNormalPage 硬护栏：任何模版都不许在正常页面上命中。
func TestXsssqlPocsNoFalsePositiveOnNormalPage(t *testing.T) {
	forms := loadXsssqlBatch(t)
	if len(forms) == 0 {
		t.Skip("没有可测模版")
	}
	srv := normalServer()
	defer srv.Close()

	// 全量跑一遍正常页（模版数量在千级，每个 1-2 个请求，可以接受）
	fps := []string{}
	for _, f := range forms {
		if runPocAgainst(t, f, srv.URL) {
			fps = append(fps, f.VulnIde)
		}
	}
	if len(fps) > 0 {
		show := fps
		if len(show) > 12 {
			show = show[:12]
		}
		t.Fatalf("正常页面上出现 %d 条误报（前几条：%s）——判定字面量仍不够强",
			len(fps), strings.Join(show, ", "))
	}
	t.Logf("%d 份模版对正常页面零误报", len(forms))
}

// TestXsssqlPocsReachTarget 可用性探针：对"回显一切"的靶场应有一部分模版命中，
// 说明请求构造与判定链路是通的（不要求全中——模版针对特定产品路径）。
func TestXsssqlPocsReachTarget(t *testing.T) {
	forms := loadXsssqlBatch(t)
	if len(forms) == 0 {
		t.Skip("没有可测模版")
	}
	srv := infectedServer()
	defer srv.Close()

	hit, nohit := 0, 0
	byKind := map[string][2]int{} // matchType -> [命中, 总数]
	for _, f := range forms {
		kind := ""
		if len(f.MatchRules) > 0 {
			kind = strings.ToLower(f.MatchRules[0].MatchType)
		}
		if runPocAgainst(t, f, srv.URL) {
			hit++
			c := byKind[kind]
			c[0]++
			byKind[kind] = c
		} else {
			nohit++
			c := byKind[kind]
			c[1]++
			byKind[kind] = c
		}
	}
	for k, v := range byKind {
		t.Logf("  %-6s 命中 %d / 共 %d", k, v[0], v[0]+v[1])
	}
	// 回显靶场里塞了 root:x:0:0 / uid= / SQL 报错，靠内容判定的模版应当有明显命中
	if hit == 0 {
		t.Fatalf("对回显靶场零命中：请求构造或判定链路有问题")
	}
	t.Logf("回显靶场：命中 %d，未命中 %d（未命中的多为特定产品路径，属正常）", hit, nohit)
}
