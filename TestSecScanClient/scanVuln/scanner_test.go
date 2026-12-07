package scanVuln

import (
	"fmt"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 使用示例与单元测试
// ============================================================

// ExampleNewScanner_basic 基础用法示例：单步 GET 请求 + 文本匹配
func ExampleNewScanner_basic() {
	flow := &conf.HttpCapturedFlow{
		URL:    "https://example.com/admin/login",
		TLS:    "https",
		Domain: "example.com",
	}

	vuln := &conf.VulnFormYaml{
		Name:    "示例-管理后台路径探测",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:  "GET",
				Url:     "{{BaseURL}}/admin/",
				Headers: "User-Agent: Mozilla/5.0\nAccept: */*",
				Remark:  "探测管理后台是否暴露",
			},
		},
		MatchRules: []conf.MatchRule{
			{
				MatchType:     "text",
				ResponseIndex: -1, // 最后一个响应包
				Target:        "status",
				Condition:     "equals",
				Content:       "200",
				Logic:         "and",
			},
			{
				MatchType:     "text",
				ResponseIndex: -1,
				Target:        "body",
				Condition:     "contains",
				Content:       "admin",
				Logic:         "and",
			},
		},
	}

	scanner, err := NewScanner(ScannerOption{
		VulnForm:         vuln,
		Flow:             flow,
		TaskIde:          "task-001",
		UUID:             "uuid-target-001",
		Timeout:          15,
		MaxRetry:         2,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
	})
	if err != nil {
		fmt.Println("初始化失败:", err)
		return
	}

	packageNum, found, err := scanner.Run()
	fmt.Printf("请求数: %v, 漏洞命中: %v, 错误: %v\n", packageNum, found, err)
}

// ExampleNewScanner_template 模版函数用法示例
func ExampleNewScanner_template() {
	flow := &conf.HttpCapturedFlow{
		URL:    "http://target.com/api/v1/users",
		Domain: "target.com",
	}

	vuln := &conf.VulnFormYaml{
		Name:    "示例-API端点模版注入探测",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				// AdditionalParams 中定义的变量最先渲染
				AdditionalParams: "$token={{randAlphaNum16}}\n$nonce={{randNum8}}",
				Method:           "POST",
				// URL 中引用 $token 变量和内置函数
				Url: "{{BaseURL}}/api/v1/probe-{{randNum6}}",
				Headers: "Content-Type: application/json\n" +
					"X-Request-Id: {{uuid}}\n" +
					"X-Timestamp: {{timestamp}}",
				// PostData 中引用已定义的变量
				PostData: `{"token":"{{$token}}","nonce":"{{$nonce}}","payload":"{{base64:hello world}}"}`,
				Remark:   "携带随机 token 和 nonce 发起探测请求",
			},
		},
		MatchRules: []conf.MatchRule{
			{
				MatchType:     "regex",
				ResponseIndex: -1,
				Target:        "body",
				Condition:     "match",
				Content:       `"code"\s*:\s*0`,
				Logic:         "and",
			},
		},
	}

	scanner, err := NewScanner(ScannerOption{
		VulnForm:         vuln,
		Flow:             flow,
		TaskIde:          "task-002",
		UUID:             "uuid-target-002",
		Timeout:          10,
		MaxRetry:         1,
		IgnoreCertErrors: true,
	})
	if err != nil {
		fmt.Println("初始化失败:", err)
		return
	}
	_ = scanner
	fmt.Println("扫描器初始化成功")
	// Output: 扫描器初始化成功
}

// ExampleNewScanner_multiStep 多步骤请求示例（先获取 Token 再利用）
func ExampleNewScanner_multiStep() {
	flow := &conf.HttpCapturedFlow{
		URL:    "https://target.com/login",
		TLS:    "https",
		Domain: "target.com",
	}

	vuln := &conf.VulnFormYaml{
		Name:    "示例-多步骤认证绕过",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "POST",
				Url:      "{{BaseURL}}/api/auth/login",
				Headers:  "Content-Type: application/json",
				PostData: `{"username":"admin","password":"{{randAlphaNum8}}"}`,
				Remark:   "第一步: 尝试弱口令登录",
			},
			{
				Method:  "GET",
				Url:     "{{BaseURL}}/api/admin/dashboard",
				Headers: "Accept: application/json",
				Remark:  "第二步: 访问管理接口（测试是否因第一步获取 Session 而成功）",
			},
		},
		MatchRules: []conf.MatchRule{
			{
				// 第一条规则匹配第一步响应
				MatchType:     "text",
				ResponseIndex: 0,
				Target:        "status",
				Condition:     "equals",
				Content:       "200",
				Logic:         "and",
			},
			{
				// 第二条规则匹配第二步响应（and 逻辑）
				MatchType:     "text",
				ResponseIndex: 1,
				Target:        "body",
				Condition:     "contains",
				Content:       "dashboard",
				Logic:         "and",
			},
		},
	}

	scanner, err := NewScanner(ScannerOption{
		VulnForm:         vuln,
		Flow:             flow,
		TaskIde:          "task-003",
		UUID:             "uuid-target-003",
		Timeout:          20,
		MaxRetry:         0,
		IgnoreCertErrors: true,
	})
	if err != nil {
		fmt.Println("初始化失败:", err)
		return
	}
	_ = scanner
	fmt.Println("多步骤扫描器初始化成功")

	/*停止线程
	  manager := &BulkScanManager{scanners: make(map[string]*Scanner)}

	  	for _, sc := range scanners {
	  		manager.Register(sc.opt.UUID, sc)
	  	}

	  	// 在另一个 goroutine 或 HTTP handler 中
	  	go func() {
	  		time.Sleep(3 * time.Second)
	  		manager.CancelOne("某个UUID") // 精确停止单个任务
	  	}()

	  	RunBulkScan(BulkScanOption{Scanners: scanners, ...})
	  	found, err := scanner.Run()*/
	// Output: 多步骤扫描器初始化成功
}

// ============================================================
// 模版引擎单元测试
// ============================================================

func TestTemplateEngine_RandNum(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	result, err := te.Render("prefix-{{randNum6}}-suffix", ctx)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	// 验证格式: prefix-NNNNNN-suffix
	if len(result) != len("prefix-")+6+len("-suffix") {
		t.Errorf("渲染结果长度不匹配: got %d, want %d, result=%s", len(result), len("prefix-")+6+len("-suffix"), result)
	}
	t.Logf("randNum6 渲染结果: %s", result)
}

func TestTemplateEngine_AdditionalParams(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	params := "$token={{randAlphaNum8}}\n$suffix={{randNum4}}"
	err := te.ParseAdditionalParams(params, ctx)
	if err != nil {
		t.Fatalf("解析 AdditionalParams 失败: %v", err)
	}

	token, ok := ctx.get("token")
	if !ok {
		t.Fatal("$token 变量未设置")
	}
	if len(token) != 8 {
		t.Errorf("$token 长度不匹配: got %d, want 8", len(token))
	}

	suffix, ok := ctx.get("suffix")
	if !ok {
		t.Fatal("$suffix 变量未设置")
	}
	if len(suffix) != 4 {
		t.Errorf("$suffix 长度不匹配: got %d, want 4", len(suffix))
	}

	// 引用变量
	rendered, err := te.Render("/api/$token/$suffix", ctx)

	if err != nil {
		t.Fatalf("变量引用渲染失败: %v", err)
	}
	expected := "/api/" + token + "/" + suffix
	if rendered != expected {
		t.Errorf("变量引用渲染结果不匹配:\ngot:  %s\nwant: %s", rendered, expected)
	}
	t.Logf("变量引用渲染结果: %s", rendered)
}

func TestTemplateEngine_Base64(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	result, err := te.Render("{{base64:hello world}}", ctx)
	if err != nil {
		t.Fatalf("base64 渲染失败: %v", err)
	}
	if result != "aGVsbG8gd29ybGQ=" {
		t.Errorf("base64 结果不匹配: got %s, want aGVsbG8gd29ybGQ=", result)
	}
}

func TestTemplateEngine_UUID(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	result, err := te.Render("{{uuid}}", ctx)
	if err != nil {
		t.Fatalf("uuid 渲染失败: %v", err)
	}
	// UUID 格式: 8-4-4-4-12
	if len(result) != 36 {
		t.Errorf("uuid 长度不匹配: got %d, want 36, result=%s", len(result), result)
	}
	t.Logf("uuid 渲染结果: %s", result)
}

func TestTemplateEngine_Timestamp(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	result, err := te.Render("{{timestamp}}", ctx)
	if err != nil {
		t.Fatalf("timestamp 渲染失败: %v", err)
	}
	if len(result) < 10 {
		t.Errorf("timestamp 长度异常: got %s", result)
	}
	t.Logf("timestamp 渲染结果: %s", result)
}

func TestTemplateEngine_MD5(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	result, err := te.Render("{{md5:hello}}", ctx)
	if err != nil {
		t.Fatalf("md5 渲染失败: %v", err)
	}
	// echo -n "hello" | md5sum = 5d41402abc4b2a76b9719d911017c592
	if result != "5d41402abc4b2a76b9719d911017c592" {
		t.Errorf("md5 结果不匹配: got %s", result)
	}
}

func TestTemplateEngine_RandInt(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	for i := 0; i < 100; i++ {
		result, err := te.Render("{{randInt:10:20}}", ctx)
		if err != nil {
			t.Fatalf("randInt 渲染失败: %v", err)
		}
		var n int
		fmt.Sscanf(result, "%d", &n)
		if n < 10 || n >= 20 {
			t.Errorf("randInt 范围超出: got %d, want [10, 20)", n)
		}
	}
}

// ============================================================
// 裸函数调用语法测试（编程语言风格 func(args)，替换 {{func:args}}）
// ============================================================

// TestTemplateEngine_BareCalls 验证模板引擎支持裸函数调用（无 {{}} 包裹）
func TestTemplateEngine_BareCalls(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	// 单参数：randNum(6) 生成 6 位数字
	result, err := te.Render("code=randNum(6)", ctx)
	if err != nil {
		t.Fatalf("裸调用 randNum(6) 渲染失败: %v", err)
	}
	if len(result) != len("code=")+6 {
		t.Errorf("randNum(6) 结果异常: %s", result)
	}
	if !strings.HasPrefix(result, "code=") {
		t.Errorf("randNum(6) 结果缺少前缀: %s", result)
	}

	// 引号字符串参数：base64("hello world")
	result, err = te.Render("base64(\"hello world\")", ctx)
	if err != nil {
		t.Fatalf("裸调用 base64 渲染失败: %v", err)
	}
	if result != "aGVsbG8gd29ybGQ=" {
		t.Errorf("base64(\"hello world\") 结果不匹配: got %s", result)
	}

	// 多层嵌套：md5(toLower("Hello")) → md5(hello)
	result, err = te.Render("md5(toLower(\"Hello\"))", ctx)
	if err != nil {
		t.Fatalf("嵌套裸调用渲染失败: %v", err)
	}
	if result != "5d41402abc4b2a76b9719d911017c592" {
		t.Errorf("md5(toLower(Hello)) 结果不匹配: got %s", result)
	}

	// 混合文本：URL 中嵌入裸调用
	result, err = te.Render("/api/randNum(4)", ctx)
	if err != nil {
		t.Fatalf("混合文本裸调用渲染失败: %v", err)
	}
	if !strings.HasPrefix(result, "/api/") || len(result) != len("/api/")+4 {
		t.Errorf("混合文本裸调用结果异常: %s", result)
	}

	// $var 作为参数：裸调用参数中的 $var 通过上下文解析
	ctx.set("tok", "hello")
	result, err = te.Render("base64($tok)", ctx)
	if err != nil {
		t.Fatalf("裸调用 $var 参数渲染失败: %v", err)
	}
	if result != "aGVsbG8=" {
		t.Errorf("base64($tok) 结果不匹配: got %s, want aGVsbG8=", result)
	}

	// 引号保护正则量词：matchRegex("admin12", "admin\d{1,3}")（{} 内逗号不被切分）
	result, err = te.Render("matchRegex(\"admin12\", \"admin\\d{1,3}\")", ctx)
	if err != nil {
		t.Fatalf("裸调用正则量词渲染失败: %v", err)
	}
	if result != "true" {
		t.Errorf("matchRegex 正则量词结果不匹配: got %s, want true", result)
	}
}

// TestTemplateEngine_BareCallAdditionalParams 验证 AdditionalParams 支持裸函数调用语法
func TestTemplateEngine_BareCallAdditionalParams(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	params := "$username = randAlphaNum(8)\n$code = randNum(4)"
	if err := te.ParseAdditionalParams(params, ctx); err != nil {
		t.Fatalf("裸调用 AdditionalParams 解析失败: %v", err)
	}
	username, ok := ctx.get("username")
	if !ok {
		t.Fatal("$username 变量未设置")
	}
	if len(username) != 8 {
		t.Errorf("$username 长度不匹配: got %d, want 8", len(username))
	}
	code, ok := ctx.get("code")
	if !ok {
		t.Fatal("$code 变量未设置")
	}
	if len(code) != 4 {
		t.Errorf("$code 长度不匹配: got %d, want 4", len(code))
	}

	// 引用变量（$var 在裸调用之外，由 Render 第二步替换）
	rendered, err := te.Render("u=$username&c=$code", ctx)
	if err != nil {
		t.Fatalf("变量引用渲染失败: %v", err)
	}
	if rendered != "u="+username+"&c="+code {
		t.Errorf("变量引用渲染结果不匹配: got %s", rendered)
	}
}

func TestMatchText(t *testing.T) {
	s := &Scanner{}

	cases := []struct {
		src, pattern, condition string
		want                    bool
	}{
		{"hello world", "world", "contains", true},
		{"hello world", "xyz", "contains", false},
		{"hello world", "xyz", "not_contains", true},
		{"hello", "hello", "equals", true},
		{"hello", "world", "equals", false},
		{"hello world", "hello", "starts_with", true},
		{"hello world", "world", "ends_with", true},
		{"abc\ndef\nghi", "abc\nghi", "contains_all", true},
		{"abc\ndef\nghi", "abc\nxyz", "contains_all", false},
		{"abc\ndef", "xyz\nabc", "contains_any", true},
		{"abc\ndef", "xyz\nzzz", "contains_any", false},
	}

	for _, c := range cases {
		got := s.matchText(c.src, c.pattern, c.condition)
		if got.Hit != c.want {
			t.Errorf("matchText(%q, %q, %q) = %v, want %v", c.src, c.pattern, c.condition, got.Hit, c.want)
		}
	}
}

func TestMatchRegex(t *testing.T) {
	s := &Scanner{}

	hit, err := s.matchRegex(`{"code":0,"msg":"ok"}`, `"code"\s*:\s*0`, "match")
	if err != nil {
		t.Fatalf("matchRegex 错误: %v", err)
	}
	if !hit.Hit {
		t.Error("matchRegex 应该命中但未命中")
	}
	if hit.Evidence != `"code":0` {
		t.Errorf("命中证据应为正则实际匹配到的子串，实际 %q", hit.Evidence)
	}

	miss, err := s.matchRegex(`{"code":1}`, `"code"\s*:\s*0`, "match")
	if err != nil {
		t.Fatalf("matchRegex 错误: %v", err)
	}
	if miss.Hit {
		t.Error("matchRegex 不应命中但命中了")
	}
	if miss.Evidence != "" {
		t.Errorf("未命中时不应有证据，实际 %q", miss.Evidence)
	}
}

func TestContainsBytes(t *testing.T) {
	cases := []struct {
		haystack, needle []byte
		want             bool
	}{
		{[]byte("hello world"), []byte("world"), true},
		{[]byte("hello world"), []byte("xyz"), false},
		{[]byte("hello"), []byte{}, true},
		{[]byte("ab"), []byte("abc"), false},
	}
	for _, c := range cases {
		got := containsBytes(c.haystack, c.needle)
		if got != c.want {
			t.Errorf("containsBytes(%q, %q) = %v, want %v", c.haystack, c.needle, got, c.want)
		}
	}
}

func TestMergeHeaders(t *testing.T) {
	flow := &conf.HttpCapturedFlow{
		RequestHeadersRaw: []byte("User-Agent: FlowAgent\nX-Custom: from-flow\nCookie: session=abc"),
	}
	s := &Scanner{
		opt: ScannerOption{Flow: flow},
	}

	pocHeaders := "User-Agent: PocAgent\nX-Poc-Header: poc-value"
	merged := s.mergeHeaders(pocHeaders)

	// POC 的 User-Agent 应覆盖 Flow 的
	if ua, ok := merged["User-Agent"]; !ok || ua != "PocAgent" {
		t.Errorf("User-Agent 应为 PocAgent, got %q", ua)
	}
	// Flow 独有的头部应保留
	if v, ok := merged["X-Custom"]; !ok || v != "from-flow" {
		t.Errorf("X-Custom 应为 from-flow, got %q", v)
	}
	// POC 独有的头部应存在
	if v, ok := merged["X-Poc-Header"]; !ok || v != "poc-value" {
		t.Errorf("X-Poc-Header 应为 poc-value, got %q", v)
	}
}

func TestParseRawHeaders(t *testing.T) {
	raw := "Content-Type: application/json\r\nX-Token: abc123\nCookie: a=1; b=2"
	parsed := parseRawHeaders(raw)

	if parsed["Content-Type"] != "application/json" {
		t.Errorf("Content-Type 解析错误: %q", parsed["Content-Type"])
	}
	if parsed["X-Token"] != "abc123" {
		t.Errorf("X-Token 解析错误: %q", parsed["X-Token"])
	}
	if parsed["Cookie"] != "a=1; b=2" {
		t.Errorf("Cookie 解析错误: %q", parsed["Cookie"])
	}
}

// newTemplateEngine / newTemplateContext 仅在测试中可访问（包内函数）
// 通过 internal test（同包测试）调用，此文件使用 package pocscanner_test 需调整
// 实际测试文件应为 package pocscanner（去掉 _test 后缀）以访问包内函数
