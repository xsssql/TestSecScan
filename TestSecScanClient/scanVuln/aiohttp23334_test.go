package scanVuln

// aiohttp23334_test.go —— aiohttp CVE-2024-23334 模板端到端回归（2026-11-21）。
//
// 靶场说明：vulhub/python/CVE-2024-23334 的镜像只发布了 linux/arm64（x86 服务器上
// exec format error 起不来），因此本模板的阳性/阴性判定改用 mock aiohttp 钉住行为：
//   漏洞实例（follow_symlinks=True）：/static/../../etc/passwd → 200 + /etc/passwd 内容
//   修复实例（3.9.2+ / 未开 follow_symlinks）：一律 404（aiohttp 会拒绝越出静态目录的路径）
// 真实靶场联调证据见 out/poclab/PROGRESS.md（openfire/rails 同批次实测通过）。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

const aiohttp23334SeedPath = "../../TestSecController/poc/yaml/cve/vuln-cve-2024-23334.yaml"

// newAiohttp23334Scanner 加载种子模板并构造本地扫描器。
func newAiohttp23334Scanner(t *testing.T, srv *httptest.Server, taskIde string) *Scanner {
	t.Helper()
	raw, err := os.ReadFile(aiohttp23334SeedPath)
	if err != nil {
		t.Fatalf("种子模板读取失败: %v", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("种子模板解析失败: %v", err)
	}
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &conf.HttpCapturedFlow{URL: srv.URL + "/", Method: "GET"},
		HookRules:        hookRules,
		TaskIde:          taskIde,
		UUID:             "uuid-" + taskIde,
		Timeout:          10,
		MaxRetry:         0,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// newAiohttpMockServer mock aiohttp 静态路由行为。
// vulnerable=true 模拟 follow_symlinks=True 的缺陷行为：路径含 ../ 即回显 passwd 内容；
// vulnerable=false 模拟修复行为：404。
func newAiohttpMockServer(t *testing.T, vulnerable bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if vulnerable && r.URL.Path == "/static/../../etc/passwd" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404: Not Found"))
	}))
	t.Cleanup(func() { srv.Close() })
	return srv
}

func aiohttp23334RunCase(t *testing.T, vulnerable bool, wantFound bool) {
	t.Helper()
	srv := newAiohttpMockServer(t, vulnerable)
	sc := newAiohttp23334Scanner(t, srv, "task-aiohttp-23334")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if found != wantFound {
		t.Fatalf("vulnerable=%v found=%v，期望 %v", vulnerable, found, wantFound)
	}
}

func TestAiohttp23334_VulnerableMatches(t *testing.T) {
	aiohttp23334RunCase(t, true, true)
}

func TestAiohttp23334_FixedVersionNoFalsePositive(t *testing.T) {
	aiohttp23334RunCase(t, false, false)
}
