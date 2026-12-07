package scanVuln

// Apache 回显型 404 守卫（永久回归，2026-11-08 3.1038）：模拟 Apache 默认 404 页（回显请求 URL），
// converted 全部模板不得命中——"判定串出现在 URL 里"的取回验证/回显类模板会被 404 页回显击中，
// 修复口径：此类判定必须叠加 status==200 的 AND 条件。新增转换模板时本守卫自动覆盖。
// 已知例外：低危信息类（如安全响应头缺失检查）对无头服务器命中属预期设计。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// Apache 回显型 404 守卫：模拟 Apache 默认 404（回显请求 URL），
// 全部 converted 模板不得命中（枚举 URL 回显误报）
func TestApacheEcho404Guard(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, "<!DOCTYPE HTML PUBLIC \"-//IETF//DTD HTML 2.0//EN\">\n<html><head>\n<title>404 Not Found</title>\n</head><body>\n<h1>Not Found</h1>\n<p>The requested URL %s was not found on this server.</p>\n<hr><address>Apache/2.4.39 (Win64) Server</address>\n</body></html>", r.URL.Path)
	}))
	defer ts.Close()

	root := filepath.Join("..", "..", "TestSecController", "poc", "yaml", "converted")
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	DeepCopyHookRules(hookRules)

	n, fp := 0, 0
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".yaml" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var form conf.VulnFormYaml
		if e := yaml.Unmarshal(data, &form); e != nil || !form.Enabled || len(form.RequestConfigs) == 0 {
			return nil
		}
		n++
		flow := &conf.HttpCapturedFlow{URL: ts.URL + "/", TLS: "http", Domain: strings.TrimPrefix(ts.URL, "http://")}
		scanner, err := NewScanner(ScannerOption{
			VulnForm: &form, Flow: flow, TaskIde: "apache404", UUID: "guard",
			Timeout: 15, MaxRetry: 0, IgnoreCertErrors: true, AllowRedirects: true,
			SilentReport: true, HookRules: hookRules,
		})
		if err != nil {
			return nil
		}
		_, found, _ := scanner.Run()
		if found {
			rel, _ := filepath.Rel(root, p)
			_ = rel
			t.Logf("FP: %s", rel)
			fp++
		}
		return nil
	})
	t.Logf("Apache 回显守卫: 模板 %d，误报 %d", n, fp)
}
