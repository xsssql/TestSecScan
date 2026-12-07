package scanVuln

// gitlab97229_test.go —— GitLab CVE-2026-97229 模板端到端回归（2026-11-07）。
//
// 模板判定口径 = 版本指纹（完整利用需认证推送 payload 仓库 + 回连监听，纯模板不可达，
// 见种子模板描述）：/users/sign_in 识别 GitLab → /api/v4/version 提取版本 →
// expr 规则判 [19.2,19.2.8) ∪ [19.3,19.3.5) ∪ [19.4,19.4.2)。
// 本文件用真实 Scanner + mock GitLab 钉住四条行为：受影响版本命中（两个区间）、
// 修复版本不命中、匿名（版本 API 401 取不到版本）不命中。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

const gitlab97229SeedPath = "../../TestSecController/poc/yaml/cve/vuln-cve-2026-97229.yaml"

// newGitlab97229Scanner 加载种子模板并构造本地扫描器。
func newGitlab97229Scanner(t *testing.T, srv *httptest.Server, taskIde string) *Scanner {
	t.Helper()
	raw, err := os.ReadFile(gitlab97229SeedPath)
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

// newGitlabMockServer mock GitLab：version 即 /api/v4/version 返回的版本串（空串=匿名 401）。
func newGitlabMockServer(t *testing.T, version string) *httptest.Server {
	t.Helper()
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		switch r.URL.Path {
		case "/users/sign_in":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<html><body>GitLab Sign in · GitLab Community Edition</body></html>`))
		case "/api/v4/version":
			if version == "" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"401 Unauthorized"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"version":"` + version + `","revision":"abcd1234"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}
	}))
	t.Cleanup(func() { srv.Close() })
	return srv
}

func gitlab97229RunCase(t *testing.T, version string, wantFound bool) {
	t.Helper()
	srv := newGitlabMockServer(t, version)
	sc := newGitlab97229Scanner(t, srv, "task-gitlab-97229")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if found != wantFound {
		t.Fatalf("version=%q found=%v，期望 %v", version, found, wantFound)
	}
}

func TestGitlab97229_VulnerableRanges(t *testing.T) {
	ResetProbeCaches("task-gitlab-97229")
	gitlab97229RunCase(t, "19.4.1", true) // PoC 实测的受影响版本
	gitlab97229RunCase(t, "19.3.4", true) // 第二受影响区间
	gitlab97229RunCase(t, "19.2.0", true) // 区间下界（左闭）
}

func TestGitlab97229_FixedVersionsNotFlagged(t *testing.T) {
	gitlab97229RunCase(t, "19.4.2", false) // 修复版本（区间右开）
	gitlab97229RunCase(t, "19.5.0", false) // 后续支持线不受影响
}

func TestGitlab97229_AnonymousNoFalsePositive(t *testing.T) {
	// 匿名扫描：/api/v4/version 401 取不到版本 → expr 判 false → 不命中（宁可漏报）
	gitlab97229RunCase(t, "", false)
}
