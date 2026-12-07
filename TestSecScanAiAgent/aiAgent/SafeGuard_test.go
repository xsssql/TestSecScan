package aiAgent

import (
	"testing"
)

// TestIsURLAllowed 白名单匹配逻辑（精确命中/子域命中/越界拒绝/IP）
func TestIsURLAllowed(t *testing.T) {
	scope := []string{"api.example.com", "example.org", "192.168.1.10"}

	cases := []struct {
		name string
		url  string
		want bool
	}{
		{"精确域名", "http://api.example.com/login?id=1", true},
		{"白名单子域", "http://sub.example.org/a", true},
		{"白名单本身", "https://example.org/", true},
		{"带端口", "http://api.example.com:8080/x", true},
		{"IP精确", "http://192.168.1.10/admin", true},
		{"同域未授权子域拒绝", "http://evil--example.com/", false},
		{"其它域名拒绝", "http://attacker.net/", false},
		{"相似域名拒绝", "http://example.com.evil.net/", false},
		{"范围外内网拒绝", "http://127.0.0.1:8812/", false},
		{"无协议裸域名", "api.example.com/x", true},
	}
	for _, c := range cases {
		if got := IsURLAllowed(c.url, scope); got != c.want {
			t.Errorf("%s: IsURLAllowed(%q)=%v 期望 %v", c.name, c.url, got, c.want)
		}
	}
}

// TestIsURLAllowedEmptyScope 空白名单=不限制（防御性兜底）
func TestIsURLAllowedEmptyScope(t *testing.T) {
	if !IsURLAllowed("http://anything.net/", nil) {
		t.Errorf("空白名单应放行")
	}
}

// TestIsDangerousHTTPMethod HTTP 方法危险分级
func TestIsDangerousHTTPMethod(t *testing.T) {
	safe := []string{"", "GET", "get", "HEAD", "OPTIONS", " head "}
	for _, m := range safe {
		if isDangerousHTTPMethod(m) {
			t.Errorf("方法 %q 应判定为安全", m)
		}
	}
	danger := []string{"POST", "put", "DELETE", "PATCH", "CUSTOM"}
	for _, m := range danger {
		if !isDangerousHTTPMethod(m) {
			t.Errorf("方法 %q 应判定为危险", m)
		}
	}
}

// TestClassifyToolDanger 工具危险级别综合判定（静态+动态）
func TestClassifyToolDanger(t *testing.T) {
	registry := buildToolRegistry()

	// http_request 动态判定
	httpTool := getToolByName(registry, "http_request")
	if httpTool == nil {
		t.Fatal("http_request 工具未注册")
	}
	if classifyToolDanger(httpTool, map[string]any{"method": "GET"}) {
		t.Errorf("GET 请求应为安全")
	}
	if !classifyToolDanger(httpTool, map[string]any{"method": "POST"}) {
		t.Errorf("POST 请求应为危险")
	}
	if classifyToolDanger(httpTool, map[string]any{}) {
		t.Errorf("缺省 method 应按 GET 处理判定为安全") // 工具执行层缺省补 GET
	}

	// 静态危险工具
	for _, name := range []string{"browser_click", "browser_input", "browser_evaluate_js"} {
		tool := getToolByName(registry, name)
		if tool == nil {
			t.Fatalf("%s 工具未注册", name)
		}
		if !classifyToolDanger(tool, map[string]any{}) {
			t.Errorf("%s 应为危险动作", name)
		}
	}

	// 静态安全工具
	for _, name := range []string{"browser_navigate", "browser_screenshot", "browser_get_text", "extract_regex", "decode_text", "finish"} {
		tool := getToolByName(registry, name)
		if tool == nil {
			t.Fatalf("%s 工具未注册", name)
		}
		if classifyToolDanger(tool, map[string]any{}) {
			t.Errorf("%s 应为安全动作", name)
		}
	}

	// 未知工具按危险处理
	if !classifyToolDanger(nil, map[string]any{}) {
		t.Errorf("未知工具应按危险处理")
	}
}

// TestCheckURLAllowedMessage 白名单拒绝时返回带上下文的错误信息
func TestCheckURLAllowedMessage(t *testing.T) {
	err := CheckURLAllowed("http://evil.net/x", []string{"example.com"})
	if err == nil {
		t.Fatal("越界请求应返回错误")
	}
	if got := err.Error(); !contains(got, "evil.net") || !contains(got, "example.com") {
		t.Errorf("错误信息应包含越界目标与白名单,实际: %s", got)
	}
}

// contains strings.Contains 的简写（测试内使用）
func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

// indexOf 子串查找
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
