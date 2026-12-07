package scanVuln

// privilegeVulnUnauthorized_test.go 未授权访问检测（vuln-000003）状态码闸门护栏（2026-10-30）
//
// 用户口径：401 本身就是权限问题（服务端明确拒绝访问），必须过滤；判定只考虑状态码 200 的响应。
//
// 为什么必须专门钉住：
//   - 修复前的判定只看"认证 vs 无认证响应的相似度"，不看状态码。站点对未认证请求返回
//     统一的 401/403 提示页时（认证侧也可能拿到同一张提示页，例如认证信息已失效），
//     相似度等于 1.0，于是被误报为"未授权访问"——恰好把"鉴权生效"当成了"鉴权缺失"；
//   - 3xx（跳登录页）、空响应体（如 204）同样拿不到业务数据，不能作为命中依据
//     （空响应体的相似度恒为 1）。
//
// 覆盖：
//   A. 两侧同一张 401 / 403 提示页 → 不命中（本次修复目标）；
//   B. 无认证侧 302、但响应体与认证侧 200 相同 → 不命中（状态码闸门）；
//   C. 两侧 200 但响应体为空 → 不命中；
//   D. 两侧 200 且返回同一业务数据 → 仍命中（回归：修复不得破坏原有检出能力）。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ── 纯函数护栏 ─────────────────────────────────────────────────────────────

func TestUnauthorizedRespEligible(t *testing.T) {
	cases := []struct {
		name string
		resp *T.HttpResponse
		want bool
	}{
		{"200且有响应体", &T.HttpResponse{StatusCode: 200, Body: []byte("business data")}, true},
		{"200但响应体为空", &T.HttpResponse{StatusCode: 200}, false},
		{"204空响应", &T.HttpResponse{StatusCode: 204}, false},
		{"401有响应体", &T.HttpResponse{StatusCode: 401, Body: []byte("unauthorized page")}, false},
		{"403有响应体", &T.HttpResponse{StatusCode: 403, Body: []byte("forbidden page")}, false},
		{"302跳登录页", &T.HttpResponse{StatusCode: 302, Body: []byte("login page")}, false},
		{"404页面", &T.HttpResponse{StatusCode: 404, Body: []byte("not found")}, false},
		{"500错误页", &T.HttpResponse{StatusCode: 500, Body: []byte("internal error")}, false},
		{"nil响应", nil, false},
	}
	for _, c := range cases {
		if got := unauthorizedRespEligible(c.resp); got != c.want {
			t.Errorf("%s: unauthorizedRespEligible() = %v, 期望 %v", c.name, got, c.want)
		}
	}
}

// ── 端到端脚手架 ───────────────────────────────────────────────────────────

// unauthorizedTestHandler 测试服务：非业务路径返回独立 404 页（供 404 基线采样），
// 业务路径 /api/user 交给 check 决定响应。
func unauthorizedTestHandler(check func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<html><body>404 Not Found Page</body></html>"))
			return
		}
		check(w, r)
	}
}

// newUnauthorizedScanner 构造跑 vuln-000003 的本地扫描器。
// 数据包必须携带认证信息，否则检测器在"无可移除的认证信息"处直接跳过。
func newUnauthorizedScanner(t *testing.T, taskIde, targetURL string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde: "vuln-000003", Name: "未授权访问", Enabled: true, PrivilegeVuln: 1,
		},
		Flow: &conf.HttpCapturedFlow{
			URL:               targetURL,
			Method:            "GET",
			RequestHeadersRaw: []byte("User-Agent: tss-test\nCookie: sid=secret-session\nAuthorization: Bearer secret-token\n"),
		},
		TaskIde:          taskIde,
		UUID:             "uuid-" + taskIde,
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   false,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// ── 回归用例 ───────────────────────────────────────────────────────────────

// TestUnauthorizedScanRejects401And403 认证侧与无认证侧都拿到同一张 401/403 提示页 → 不命中。
// 修复前：两侧响应体完全相同 ⇒ 相似度 1.0 ⇒ 误报"未授权访问"。
func TestUnauthorizedScanRejects401And403(t *testing.T) {
	const hintPage = "<html><body>Access denied: authentication required, please sign in first</body></html>"
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprintf("status-%d", code), func(t *testing.T) {
			srv := httptest.NewServer(unauthorizedTestHandler(func(w http.ResponseWriter, r *http.Request) {
				// 关键：无论是否携带认证，都返回同一张拒绝页（认证失效站点常见行为）
				w.WriteHeader(code)
				_, _ = w.Write([]byte(hintPage))
			}))
			t.Cleanup(srv.Close)

			sc := newUnauthorizedScanner(t, fmt.Sprintf("unauth-status-%d", code), srv.URL+"/api/user")
			if _, found := sc.unauthorizedAccessScan(); found {
				t.Fatalf("状态码 %d 的提示页被误报为未授权访问：401/403 本身就是鉴权生效的证据，必须过滤", code)
			}
		})
	}
}

// TestUnauthorizedScanRejectsRedirect 无认证侧 302（跳登录页）、认证侧 200，且两者响应体相同 → 不命中。
// 3xx 不是"无认证即可访问业务数据"，响应体即使相同也不能作为命中依据。
func TestUnauthorizedScanRejectsRedirect(t *testing.T) {
	const body = "<html><body>stable-content-2026 same bytes on both sides</body></html>"
	srv := httptest.NewServer(unauthorizedTestHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" && r.Header.Get("Authorization") == "" {
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusFound)
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	sc := newUnauthorizedScanner(t, "unauth-status-302", srv.URL+"/api/user")
	if _, found := sc.unauthorizedAccessScan(); found {
		t.Fatal("无认证侧返回 302 却被判定为未授权访问：非 200 响应不得参与相似度判定")
	}
}

// TestUnauthorizedScanRejectsEmpty200 两侧都是 200 但响应体为空 → 不命中（空体相似度恒为 1）。
func TestUnauthorizedScanRejectsEmpty200(t *testing.T) {
	srv := httptest.NewServer(unauthorizedTestHandler(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	sc := newUnauthorizedScanner(t, "unauth-status-empty", srv.URL+"/api/user")
	if _, found := sc.unauthorizedAccessScan(); found {
		t.Fatal("两侧空响应体被判定为未授权访问：相似度恒为 1，必须按响应体非空闸门排除")
	}
}

// TestUnauthorizedScanStillHitsWhenBoth200 两侧 200 且返回同一业务数据 → 仍命中（回归）。
func TestUnauthorizedScanStillHitsWhenBoth200(t *testing.T) {
	const body = "<html><body>SECRET order list: order-1001 order-1002 order-1003 order-1004</body></html>"
	srv := httptest.NewServer(unauthorizedTestHandler(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	sc := newUnauthorizedScanner(t, "unauth-status-hit", srv.URL+"/api/user")
	if _, found := sc.unauthorizedAccessScan(); !found {
		t.Fatal("无认证即可拿到与认证相同的业务数据，应命中未授权访问（状态码闸门不得破坏原有检出能力）")
	}
}
