package scanVuln

// builtinUnauthEcho_test.go —— 未授权模版"请求 URL 回显"误报回归（2026-10-21）
//
// 用户实机报障：目标对任意路径都返回 200，并把**请求 URL 原样回显**在响应体里。
// 这类页面上，只要模板的关键字是探测路径的子串（domain / clusters / silences /
// applications / metrics.k8s.io …），`status==200 AND contains_*` 就必然成立，
// 于是一份模版在所有站点上都报"未授权访问"。
//
// 本测试不依赖真实目标：把每份 unauth 模版的所有探测路径拼成一个"回显页"，
// 再用**真实匹配函数**（matchText / matchRegex）跑一遍，任何正向规则命中都算失败。
// 这样既能守住静态关键字检查，也能守住 regex 分支。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

func TestUnauthTemplatesDoNotHitOnRequestURLEcho(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(builtinYamlPocRoot, "unauth", "*.yaml"))
	if err != nil {
		t.Fatalf("枚举未授权模版失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有找到 unauth 模版——目录结构变化后本测试会静默空跑")
	}

	s := &Scanner{}
	checked := 0
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", path, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("%s 解析失败: %v", path, err)
		}

		// 构造"每一条探测路径都被回显"的响应体：原始路径 + 绝对 URL 两种形态都覆盖。
		var echo strings.Builder
		for _, rc := range form.RequestConfigs {
			u := strings.TrimSpace(rc.Url)
			if u == "" {
				continue
			}
			echo.WriteString("Requested URL: ")
			echo.WriteString(u)
			echo.WriteString("\n")
			echo.WriteString("Requested URL: http://example.com")
			echo.WriteString(u)
			echo.WriteString("\n")
		}
		body := echo.String()

		for i, r := range form.MatchRules {
			mt := strings.ToLower(strings.TrimSpace(r.MatchType))
			if mt != "" && mt != "text" && mt != "regex" {
				continue
			}
			cond := strings.ToLower(strings.TrimSpace(r.Condition))
			if cond == "not_contains" || cond == "not_equals" || cond == "not_match" {
				continue
			}
			checked++

			hit := false
			switch mt {
			case "regex":
				res, err := s.matchRegex(body, r.Content, r.Condition)
				if err != nil {
					t.Errorf("%s rule%d: 正则编译/执行失败: %v", filepath.Base(path), i+1, err)
					continue
				}
				hit = res.Hit
			default:
				hit = s.matchText(body, r.Content, r.Condition).Hit
			}
			if hit {
				t.Errorf("%s rule%d: 仅回显请求 URL 的 200 页面就能命中（Content=%q）——"+
					"判据必须使用响应里才有的产品特征，且至少两个特征同时命中",
					filepath.Base(path), i+1, r.Content)
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有校验到任何正向文本/正则规则")
	}
	t.Logf("已校验 %d 份未授权模版，共 %d 条正向判据在 URL 回显页面上均不命中", len(files), checked)
}

// TestUnauthTemplatesPositiveSamples 抽查代表性模版：真实产品响应仍必须命中。
//
// 回显回归只证明"不会误报"，不能证明"该报的还能报"。这里用公开接口的真实响应形状
// 覆盖本轮改造的三种判据形态：多关键字 contains_all、结构化 regex、响应头匹配。
func TestUnauthTemplatesPositiveSamples(t *testing.T) {
	cases := []struct {
		file   string
		body   string
		header string
	}{
		{"vuln-unauth-193.yaml", `<html><head><title>GlassFish Server 4.1</title></head><body>Administration Console</body></html>`, ""},
		{"vuln-unauth-181.yaml", `{"cluster":{"name":"am","peers":[]},"versionInfo":{"version":"0.26.0"},"config":{}}`, ""},
		{"vuln-unauth-186.yaml", `{"kind":"NodeMetricsList","apiVersion":"metrics.k8s.io/v1beta1","items":[{"metadata":{"name":"n1"}}]}`, ""},
		{"vuln-unauth-145.yaml", `{"servers":[{"id":"1","name":"srv","flavor":{"id":"1"},"status":"ACTIVE"}]}`, ""},
		{"vuln-unauth-040.yaml", `{"swagger":"2.0","info":{"title":"x"},"paths":{"/a":{}}}`, ""},
		{"vuln-unauth-005.yaml", "", "HTTP/1.1 200 OK\r\nDocker-Distribution-Api-Version: registry/2.0\r\n"},
		{"vuln-unauth-088.yaml", "", "HTTP/1.1 200 OK\r\nX-JFrog-Version: 7.77.5\r\nX-Artifactory-Id: abc\r\n"},
		{"vuln-unauth-100.yaml", `{"total":1,"list":[{"key":"/apisix/routes/1","value":{"create_time":1700000000,"update_time":1700000001}}]}`, ""},
		{"vuln-unauth-102.yaml", `<html><title>HBase Master: h1</title><h2>Region Servers</h2></html>`, ""},
		{"vuln-unauth-037.yaml", `<html><title>MinIO Console</title><script>console.log('login')</script></html>`, ""},
		{"vuln-unauth-047.yaml", `[{"id":1,"host":"broker1","port":9092,"version":3}]`, ""},
		{"vuln-unauth-119.yaml", `{"server":"arango","license":"community","version":"3.11"}`, ""},
		{"vuln-unauth-046.yaml", `{"processGroupFlow":{"id":"root","breadcrumb":{"breadcrumbs":[]}}}`, ""},
		{"vuln-unauth-080.yaml", `{"data":{"__typename":"Query"}}`, ""},
		{"vuln-unauth-084.yaml", `{"results":[{"id":1,"query_hash":"abc","latest_query_data":{"id":2}}]}`, ""},
	}

	s := &Scanner{}
	for _, c := range cases {
		raw, err := os.ReadFile(filepath.Join(builtinYamlPocRoot, "unauth", c.file))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", c.file, err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("%s 解析失败: %v", c.file, err)
		}
		var rule *conf.MatchRule
		for i := range form.MatchRules {
			if strings.ToLower(strings.TrimSpace(form.MatchRules[i].MatchType)) != "status" {
				rule = &form.MatchRules[i]
				break
			}
		}
		if rule == nil {
			t.Fatalf("%s: 没有非状态码判据", c.file)
		}
		src := c.body
		if strings.EqualFold(strings.TrimSpace(rule.Target), "header") {
			src = c.header
		}
		var hit bool
		if strings.EqualFold(strings.TrimSpace(rule.MatchType), "regex") {
			res, err := s.matchRegex(src, rule.Content, rule.Condition)
			if err != nil {
				t.Errorf("%s: 正则执行失败: %v", c.file, err)
				continue
			}
			hit = res.Hit
		} else {
			hit = s.matchText(src, rule.Content, rule.Condition).Hit
		}
		if !hit {
			t.Errorf("%s: 真实响应样本应命中但未命中（Content=%q）", c.file, rule.Content)
		}
	}
}
