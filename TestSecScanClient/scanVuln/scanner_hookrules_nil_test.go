package scanVuln

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// HookRules 空值兜底回归：外部直调 ScannerOption 不传 HookRules 时不得 panic（2026-11-08）
func TestNewScannerNilHookRulesNoPanic(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404 page not found"))
	}))
	defer ts.Close()

	vuln := &conf.VulnFormYaml{
		VulnIde: "test-nil-hookrules",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "{{BaseURL}}/admin/"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: -1, Target: "body", Condition: "contains", Content: "admin-panel"},
		},
	}
	flow := &conf.HttpCapturedFlow{
		URL:    ts.URL + "/",
		TLS:    "http",
		Domain: strings.TrimPrefix(ts.URL, "http://"),
	}

	// HookRules 显式为 nil：修复前此处 panic（CheckMatchHookRules → DeepCopyHookRules 空指针）
	scanner, err := NewScanner(ScannerOption{
		VulnForm:         vuln,
		Flow:             flow,
		TaskIde:          "qa-nil-hookrules",
		UUID:             "qa",
		Timeout:          10,
		MaxRetry:         0,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
		HookRules:        nil,
	})
	if err != nil {
		t.Fatalf("NewScanner 失败: %v", err)
	}
	if _, found, runErr := scanner.Run(); runErr != nil {
		t.Fatalf("Run 失败: %v", runErr)
	} else if found {
		t.Fatalf("无关响应不应命中")
	}
}
