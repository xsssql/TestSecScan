package gopoc

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestScanAPI_StringHelpers 验证字符串/编解码/哈希/正则/JSON 内置函数可用
func TestScanAPI_StringHelpers(t *testing.T) {
	src := `package main

import "scan"

func main() {
	// 字符串
	if scan.ToUpper("ab") != "AB" { scan.Report(scan.VulnFinding{Name:"ToUpper fail", Level:"low"}); return }
	if !scan.Contains("hello world", "world") { scan.Report(scan.VulnFinding{Name:"Contains fail", Level:"low"}); return }
	if scan.Replace("a-b-c", "-", "_") != "a_b_c" { scan.Report(scan.VulnFinding{Name:"Replace fail", Level:"low"}); return }
	parts := scan.Split("a,b,c", ",")
	if len(parts) != 3 || parts[2] != "c" { scan.Report(scan.VulnFinding{Name:"Split fail", Level:"low"}); return }
	if scan.Join(scan.Split("x:y", ":"), "-") != "x-y" { scan.Report(scan.VulnFinding{Name:"Join fail", Level:"low"}); return }
	// 编解码 / 哈希
	if scan.Base64Encode("hello") != "aGVsbG8=" { scan.Report(scan.VulnFinding{Name:"B64 fail", Level:"low"}); return }
	if scan.MD5("hello") != "5d41402abc4b2a76b9719d911017c592" { scan.Report(scan.VulnFinding{Name:"MD5 fail", Level:"low"}); return }
	if scan.HexEncode("AB") != "4142" { scan.Report(scan.VulnFinding{Name:"Hex fail", Level:"low"}); return }
	// 正则
	if !scan.RegexMatch("token=abc123", "token=(\\w+)") { scan.Report(scan.VulnFinding{Name:"RegexMatch fail", Level:"low"}); return }
	if scan.RegexExtract("id=42&name=x", "id=(\\d+)") != "42" { scan.Report(scan.VulnFinding{Name:"RegexExtract fail", Level:"low"}); return }
	// JSON
	if scan.JSONGet("{\"user\":{\"id\":7,\"name\":\"admin\"}}", "user.name") != "admin" { scan.Report(scan.VulnFinding{Name:"JSONGet fail", Level:"low"}); return }
	if !scan.JSONValid("{\"a\":1}") { scan.Report(scan.VulnFinding{Name:"JSONValid fail", Level:"low"}); return }
	// 随机
	n := scan.RandInt(1, 100)
	if n < 1 || n >= 100 { scan.Report(scan.VulnFinding{Name:"RandInt fail", Level:"low"}); return }
	// 全部通过
	scan.Report(scan.VulnFinding{Name: "ALL_OK", Level: "low", Detail: "rand=" + scan.RandString(8)})
}`
	findings, _, _, err := RunGoPoc(src, &conf.HttpCapturedFlow{URL: "https://x.com/"}, GoPocRunOpts{})
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if len(findings) != 1 || findings[0].Name != "ALL_OK" {
		t.Errorf("应只上报 ALL_OK, got %+v", findings)
	}
}

// TestScanAPI_CookieSession 验证两步请求的 Cookie 会话持久化（登录后携带 Cookie 访问）
func TestScanAPI_CookieSession(t *testing.T) {
	// 本地测试服务器：/login 设置 Cookie，/admin 校验 Cookie 是否被自动携带
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "secret123", Path: "/"})
			fmt.Fprint(w, `{"ok":true}`)
		case "/admin":
			c, err := r.Cookie("sid")
			if err != nil || c.Value != "secret123" {
				fmt.Fprint(w, "NO_COOKIE")
				return
			}
			fmt.Fprint(w, "WELCOME_ADMIN")
		default:
			fmt.Fprint(w, "404")
		}
	}))
	defer srv.Close()

	src := `package main

import "scan"

func main() {
	// 第一步：登录，获取会话 Cookie（HTTP 自动存储到会话）
	r1 := scan.HTTP("POST", scan.Config["base"]+"/login", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, "user=admin&pass=admin")
	scan.Log("login status=" + string(rune(r1.StatusCode)))

	// 第二步：携带 Cookie 访问受保护接口
	r2 := scan.HTTP("GET", scan.Config["base"]+"/admin", nil, "")
	if scan.Contains(r2.Body, "WELCOME_ADMIN") {
		scan.Report(scan.VulnFinding{
			Name:   "未授权访问(带Cookie)",
			Detail: "Cookie 会话持久化成功，可访问 admin",
			Level:  "high",
			URL:    scan.Flow.URL,
		})
	}
}`
	findings, _, _, err := RunGoPoc(src, &conf.HttpCapturedFlow{URL: srv.URL + "/login"},
		GoPocRunOpts{Config: map[string]string{"base": srv.URL}, Timeout: 5e9})
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if len(findings) != 1 || findings[0].Name != "未授权访问(带Cookie)" {
		t.Errorf("Cookie 会话未生效, findings=%+v", findings)
	}
}
