package scanVuln

// yamlSessionCookie_test.go —— yaml 模版的**会话 Cookie 连续性**护栏（2026-09-20 新增）
//
// 背景：Go/WASM POC 用 http.Client 的 cookiejar 自动维持会话，而 yaml 引擎此前**没有会话概念**
// ——每步只带被动流量的 Cookie 与模版里显式写的 Cookie 头。于是"先登录、再带会话访问受保护接口"
// 这类两步模版（原 200 个 Go 演示 POC 的 P3 模式）第二步必然未认证，模版永远不命中且不报错。
//
// 本次给引擎补上**趟次内会话**（TemplateContext.cookieJar）：响应里的 Set-Cookie 记入会话，
// 后续步骤自动携带。本文件把三条关键语义钉死：
//  1. 第一步登录拿到的 Set-Cookie，第二步要能自动带上（否则两步模版形同虚设）；
//  2. 模版里**显式**写的 Cookie 优先于会话同名值（作者意图不该被会话悄悄顶掉）；
//  3. 会话作用域是**单趟次**：payload 枚举时每趟从零开始，不跨趟泄漏
//     （否则上一趟的登录态会让下一趟"凭旧会话命中"，证据里的 payload 与实际生效的凭据对不上）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestYamlSessionCookieCarriedAcrossSteps 登录拿到的会话 Cookie 必须被第二步自动携带
func TestYamlSessionCookieCarriedAcrossSteps(t *testing.T) {
	var secondStepCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			// 登录成功：下发会话 Cookie
			http.SetCookie(w, &http.Cookie{Name: "SESSIONID", Value: "abc123"})
			_, _ = w.Write([]byte("login ok"))
		case "/admin":
			secondStepCookie = r.Header.Get("Cookie")
			if strings.Contains(secondStepCookie, "SESSIONID=abc123") {
				_, _ = w.Write([]byte("Manager App"))
				return
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "登录后会话访问受保护接口",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "POST",
				Url:      "/login",
				Headers:  "Content-Type: application/x-www-form-urlencoded",
				PostData: "user=admin&pass=admin",
				Remark:   "第一步：登录拿会话",
			},
			{
				Method: "GET",
				Url:    "/admin",
				Remark: "第二步：带会话访问受保护接口（不应显式写 Cookie）",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: 1, Target: "body", Condition: "contains", Content: "Manager App"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatalf("第二步未带上登录会话（第二步收到的 Cookie=%q），两步登录模版会永远不命中", secondStepCookie)
	}
}

// TestYamlExplicitCookieOverridesSession 模版显式写的 Cookie 优先于会话同名值
func TestYamlExplicitCookieOverridesSession(t *testing.T) {
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "role", Value: "guest"})
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "fromlogin"})
			_, _ = w.Write([]byte("ok"))
		case "/probe":
			gotCookie = r.Header.Get("Cookie")
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "显式 Cookie 优先",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/login", Remark: "建立会话（role=guest, sid=fromlogin）"},
			{
				Method:  "GET",
				Url:     "/probe",
				Headers: "Cookie: role=admin",
				Remark:  "显式声明 role=admin，应覆盖会话里的 role=guest",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: 1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !strings.Contains(gotCookie, "role=admin") {
		t.Fatalf("显式 Cookie 应覆盖会话同名值，实际收到 Cookie=%q", gotCookie)
	}
	if strings.Contains(gotCookie, "role=guest") {
		t.Fatalf("会话里的同名 Cookie 不应与显式值一起发出（会出现两个 role），实际 Cookie=%q", gotCookie)
	}
	if !strings.Contains(gotCookie, "sid=fromlogin") {
		t.Fatalf("会话里**额外**的 Cookie 应被追加携带，实际 Cookie=%q", gotCookie)
	}
}

// TestYamlSessionCookieNotSharedBetweenPayloadPasses 会话作用域是单趟次：
// payload 枚举时，后一趟不应继承前一趟建立的会话。
//
// 判据：服务端只在密码正确那一趟下发会话 Cookie，且各趟都要**重新登录**——
// 因此"带上了会话"的探测请求必须恰好 1 次（good 那趟）。若会话跨趟泄漏，
// good 之后的所有趟都会带着会话，计数会大于 1。
//
// 用 PayloadNoStop 让三趟都跑完（否则第一趟命中就停了，测不出泄漏）。
func TestYamlSessionCookieNotSharedBetweenPayloadPasses(t *testing.T) {
	var loginOK, withSession int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			// 只有 payload 为 good 时登录成功并下发会话
			if strings.Contains(r.URL.Query().Get("p"), "good") {
				http.SetCookie(w, &http.Cookie{Name: "SESSIONID", Value: "s1"})
				loginOK++
			}
			_, _ = w.Write([]byte("ok"))
		case "/probe":
			if strings.Contains(r.Header.Get("Cookie"), "SESSIONID=s1") {
				withSession++
			}
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "会话不跨 payload 趟次",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:        "GET",
				Url:           "/login?p=$payload",
				Payloads:      []string{"bad", "good", "worse"},
				PayloadNoStop: true, // 跑完所有趟，才能观察会话是否跨趟泄漏
				Remark:        "按 payload 枚举登录（每趟独立会话）",
			},
			{Method: "GET", Url: "/probe", Remark: "检查本趟是否带上了会话"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: 1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if loginOK != 1 {
		t.Fatalf("应只有 good 那一趟登录成功，实际成功 %d 次", loginOK)
	}
	if withSession != 1 {
		t.Fatalf("会话不应跨 payload 趟次泄漏：带会话的探测应为 1 次（good 那趟），实际 %d 次", withSession)
	}
}
