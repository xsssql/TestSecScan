package scanVuln

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"gopkg.in/yaml.v3"
)

// ============================================================================
// 「敏感信息泄露」误报抑制护栏 —— 2026-09-22
// ============================================================================
//
// 背景：用户任务 t-a56c7c1a 的 530 条"敏感信息泄露"全部是误报，逐条读库 + 磁盘响应文件
// 取证后确认三类成因（本文件把证据固化成用例）：
//   1. **非 2xx 错误页**：493/530 落在 404/403/400/500 —— 错误页不承载业务数据，
//      却天然含大量通用词（`<meta name=...status-bar...>`、`Server: ... mod_fcgid ...`）；
//   2. **HTML 标签/属性**：`id`/`name`/`status` 命中的是标签属性名，不是页面内容；
//   3. **反射**：`?host=127.0.0.1;id` 被响应原样回显 ⇒「Internal IP Address」正则命中。
// 另有规则本身过宽（`Idcard/Name/id/status/address`、`server/pwd/database/user`），
// 已在 vuln-000007.yaml 里收紧（本文件用例按收紧后的关键字构造）。

// 真实证据 1：Apache 404 页（含 `<meta name="...status-bar-style">`、`Server: ... mod_fcgid ...`）
const realNotFoundPage = "HTTP/1.1 404 Not Found\r\n" +
	"Date: Tue, 22 Sep 2026 00:25:25 GMT\r\n" +
	"Server: Apache/2.4.39 (Win64) OpenSSL/1.1.1b mod_fcgid/2.3.9a mod_log_rotate/1.02\r\n" +
	"Content-Type: text/html\r\n\r\n" +
	"<html><head><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" +
	"<meta name=\"apple-mobile-web-app-status-bar-style\" content=\"black\">" +
	"<title>404 Not Found</title></head><body><h1>Not Found</h1></body></html>"

// 真实证据 2：PHP 报错页（200，可见文本里有 server/user）
const realPhpErrorPage = "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n" +
	"<html><body>Warning: Undefined variable $server in C:\\www\\index.php on line 12" +
	"<br>Notice: user authentication failed</body></html>"

// 真实证据 3：反射型 —— 响应把请求参数 host=127.0.0.1 原样回显
const realReflectedPage = "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n" +
	"<html><body>ping 127.0.0.1 result: 64 bytes from 127.0.0.1</body></html>"

// 真实泄露（应报）：JSON 接口返回身份证相关数据
const realIdCardLeak = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n" +
	`{"code":0,"data":[{"Idcard":"110101199003078888","idCardNo":"110101199003078888"}]}`

// 真实泄露（应报）：配置接口返回数据库口令
const realCredLeak = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n" +
	`{"database":"app","pwd":"P@ssw0rd123","passwd":"P@ssw0rd123"}`

// 收紧后的规则（与 vuln-000007.yaml 一致）
func narrowedRules() []conf.SpecialRule {
	return []conf.SpecialRule{
		{"match": "keyword", "location": "body", "describe": "身份证", "requireValue": "true",
			"keyword": "Idcard\nidCardNo\nContent-Type: application/json"},
		{"match": "keyword", "location": "body", "describe": "账号, 密码, IP", "requireValue": "true",
			"keyword": "pwd\npasswd\ndatabase\nContent-Type: application/json"},
		{"match": "regular", "location": "body", "describe": "Internal IP Address",
			"keyword": "[^0-9]((127\\.0\\.0\\.1)|(10\\.\\d{1,3}\\.\\d{1,3}\\.\\d{1,3}))"},
	}
}

// TestStripHTMLTagsRemovesAttributes 去标签后：属性名（误报来源）消失，可见文本保留
func TestStripHTMLTagsRemovesAttributes(t *testing.T) {
	got := stripHTMLTags("<html><head><meta name=\"apple-mobile-web-app-status-bar-style\" content=\"black\">" +
		"<title>404 Not Found</title></head><body><h1>身份证号 110101199003078888</h1></body></html>")
	if strings.Contains(got, "status-bar-style") || strings.Contains(got, "name=") {
		t.Fatalf("标签属性必须被去掉（否则 name/id/status 通用词必然误报）: %q", got)
	}
	if !strings.Contains(got, "404 Not Found") || !strings.Contains(got, "110101199003078888") {
		t.Fatalf("可见文本必须保留（否则会漏报真实泄露）: %q", got)
	}
	// 非 HTML（JSON）原样返回
	js := `{"Idcard":"110101199003078888"}`
	if stripHTMLTags(js) != js {
		t.Fatal("非 HTML 响应必须原样返回（零开销、不改语义）")
	}
	// script 正文刻意保留（真实密钥常写在脚本里）
	withScript := "<script>var apiKey=\"AKIA1234567890\";</script>"
	if !strings.Contains(stripHTMLTags(withScript), "apiKey") {
		t.Fatal("script 正文必须保留，否则会漏掉写在脚本里的密钥泄露")
	}
}

// TestKeywordTargetKeepsContentTypeHeader 关键字目标只保留 Content-Type 头（JSON 护栏依赖它）
func TestKeywordTargetKeepsContentTypeHeader(t *testing.T) {
	resp := &T.HttpResponse{
		StatusCode: 200,
		HeadersMap: map[string]string{"Content-Type": "application/json", "Server": "Apache mod_fcgid"},
		Body:       []byte(`{"Idcard":"110101199003078888"}`),
	}
	got := sensitiveKeywordTarget(resp)
	if !strings.Contains(got, "Content-Type: application/json") {
		t.Fatal("必须保留 Content-Type（多条规则用它当「仅 JSON 响应」的护栏）")
	}
	if strings.Contains(got, "mod_fcgid") {
		t.Fatal("其它响应头必须剔除 —— Server 头里的 mod_fcgid 含 `id`，是实测误报来源之一")
	}
}

// TestNarrowedRulesDoNotFireOnRealFalsePositives 收紧后的规则在真实误报样本上必须**不命中**
func TestNarrowedRulesDoNotFireOnRealFalsePositives(t *testing.T) {
	rules := narrowedRules()
	cases := []struct {
		name string
		raw  string
	}{
		{"Apache 404 页（标签属性 + mod_fcgid）", realNotFoundPage},
		{"PHP 报错页（可见文本含 server/user）", realPhpErrorPage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 走真实的"去标签 + 只留 Content-Type"目标
			resp := &T.HttpResponse{StatusCode: 200, HeadersMap: map[string]string{"Content-Type": "text/html"},
				Body: []byte(c.raw)}
			target := sensitiveKeywordTarget(resp)
			for _, rule := range rules {
				if rule["match"] == "regular" {
					continue // 正则规则在原文上匹配，单独由反射护栏处理
				}
				if res := matchSpecialRule(rule, target); res.matched {
					t.Fatalf("误报样本被规则[%s]命中，命中词=%v", rule["describe"], res.keywords)
				}
			}
		})
	}
}

// TestNarrowedRulesStillCatchRealLeaks 收紧后仍必须抓到真实泄露（不能因收紧而漏报）
func TestNarrowedRulesStillCatchRealLeaks(t *testing.T) {
	rules := narrowedRules()
	for _, c := range []struct{ name, raw string }{
		{"JSON 身份证接口", realIdCardLeak},
		{"JSON 数据库口令", realCredLeak},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := &T.HttpResponse{StatusCode: 200,
				HeadersMap: map[string]string{"Content-Type": "application/json"}, Body: []byte(c.raw)}
			target := sensitiveKeywordTarget(resp)
			hit := false
			for _, rule := range rules {
				if rule["match"] == "regular" {
					continue
				}
				if res := matchSpecialRule(rule, target); res.matched {
					hit = true
					break
				}
			}
			if !hit {
				t.Fatal("真实泄露必须仍然命中（收紧只针对通用词，不能把真漏洞一起关掉）")
			}
		})
	}
}

// TestReflectedRegularHitIsSuppressed 反射型：正则命中的文本来自请求 ⇒ 视为回显、不报
func TestReflectedRegularHitIsSuppressed(t *testing.T) {
	rule := narrowedRules()[2] // Internal IP Address
	// 刻意用**非回环** IP：回环地址现在会被值级闸门提前挡掉（见 TestMeaninglessIPFilter），
	// 那就测不到反射这条链路了。这里要验的是"响应里的 IP 来自我们发的请求参数 ⇒ 判为回显"。
	const reflectedBody = "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n" +
		"<html><body>ping 10.20.30.40 result: 64 bytes from 10.20.30.40</body></html>"
	resp := &T.HttpResponse{StatusCode: 200, HeadersMap: map[string]string{"Content-Type": "text/html"},
		Body: []byte(reflectedBody)}
	target := sensitiveKeywordTarget(resp)
	res := matchSpecialRule(rule, target)
	if !res.matched {
		t.Fatal("前提：该正则在响应里确实会命中（命中的是请求回显的 IP）")
	}
	req := &T.HttpRequest{URL: "http://10.10.10.192:811/ping.php?host=10.20.30.40;id"}
	if !sensitiveHitReflectedFromRequest(req, res.keywords) {
		t.Fatalf("命中文本来自请求参数，必须判定为反射: %v", res.keywords)
	}

	// 反向：响应里的 IP 与请求无关（真实的内部地址泄露）→ 不得判为反射
	leak := &T.HttpResponse{StatusCode: 200, HeadersMap: map[string]string{"Content-Type": "application/json"},
		Body: []byte(`{"internalIp":"10.20.30.40","dbHost":"10.20.30.41"}`)}
	res2 := matchSpecialRule(rule, sensitiveKeywordTarget(leak))
	req2 := &T.HttpRequest{URL: "http://target.com/api/config"}
	if !res2.matched {
		t.Fatal("前提：真实内部 IP 泄露应命中")
	}
	if sensitiveHitReflectedFromRequest(req2, res2.keywords) {
		t.Fatal("请求里没有这些 IP，不能判为反射（否则会漏报真实泄露）")
	}
}

// ============================================================================
// 第二轮误报收敛：requireValue（关键字必须带取值）+ 无意义 IP 过滤 —— 2026-10-20
// ============================================================================
//
// 用户报障（原文）：
//  ① "检测出来的 IP 地址泄露很多是 127.0.0.1 这种无意义的 IP 地址，甚至这个 IP 地址就是扫描的 IP 地址"；
//  ② "很多检测出来的比如说只有一个 password、账号、密码 的关键字，实际上并没有真实的账号、密码的信息"。
//
// 两类误报的失效方式都是静默的（多报不报错、少报也不报错），故全部钉在这里。

// TestRequireValueGateKeywordWithoutValueMustNotFire 只出现字段名（没有取值）不算泄露
func TestRequireValueGateKeywordWithoutValueMustNotFire(t *testing.T) {
	// 单关键字规则：命中阈值本身就是 1，闸门语义不会被"多关键字需 ≥2 命中"掩盖
	rule := conf.SpecialRule{"match": "keyword", "location": "body", "describe": "密码信息",
		"requireValue": "true", "keyword": "password"}

	fpTargets := []struct{ name, body string }{
		{"登录页文案只有字段名（中文）", "账号 密码 请填写 password 后登录"},
		{"表单标签 password / pwd 同时出现（旧规则 ≥2 即报）", "<form>password</form> <label>pwd</label>"},
		{"文档说明 pwd 用法", "usage: pwd --help  (passwd)"},
	}
	for _, c := range fpTargets {
		if res := matchSpecialRule(rule, c.body); res.matched {
			t.Errorf("%s：只出现字段名不该命中，命中词=%v", c.name, res.keywords)
		}
	}

	leakTargets := []struct{ name, body string }{
		{"JSON 带取值", `{"password":"P@ssw0rd123"}`},
		{"键值对带取值", "password: abcdef123"},
		{"query/ini 形态带取值", "password=Sup3rSecret1"},
		{"YAML 形态带取值", "password: s3cr3t-value"},
	}
	for _, c := range leakTargets {
		if res := matchSpecialRule(rule, c.body); !res.matched {
			t.Errorf("%s：带真实取值必须命中（不能把真泄露一起关掉）", c.name)
		}
	}
}

// TestRequireValueGateRejectsJsCode 登录页内联 JS 的变量声明/DOM 取值表达式不算泄露（t-37d08cac 实测，2027-01-02）
func TestRequireValueGateRejectsJsCode(t *testing.T) {
	rule := conf.SpecialRule{"match": "keyword", "location": "body", "describe": "账号, 密码, IP",
		"requireValue": "true", "keyword": "username\npassword\njdbc:"}
	js := `<script>
        function handleLogin(event) {
            const username = document.getElementById('login-username').value;
            const cap_code = document.getElementById('login-captcha-input').value;
            const password = document.getElementById('login-password').value;
            let remember = window.localStorage.getItem('remember');
        }</script>`
	if res := matchSpecialRule(rule, js); res.matched {
		t.Fatalf("JS 变量声明/DOM 取值不该判为账号密码泄露，命中词=%v", res.keywords)
	}
	if sensitiveKeywordHasValue("var password = document.getElementById('pwd').value;", "password") {
		t.Fatal("var 声明 + DOM 取值应视为代码")
	}
	if sensitiveKeywordHasValue("pwd = window.form.password.value", "pwd") {
		t.Fatal("取值为 window./DOM 表达式应视为代码")
	}
	// 真实泄露不受影响（单关键字规则，阈值 1）
	leakRule := conf.SpecialRule{"match": "keyword", "location": "body", "describe": "密码信息",
		"requireValue": "true", "keyword": "password"}
	for _, body := range []string{`{"username":"zhangsan","password":"P@ssw0rd123"}`, "password=Sup3rSecret1"} {
		if res := matchSpecialRule(leakRule, body); !res.matched {
			t.Fatalf("真实取值必须仍命中: %s", body)
		}
	}
}

// TestRequireValueGateRejectsPlaceholders 取值是占位符/类型名时不算泄露
func TestRequireValueGateRejectsPlaceholders(t *testing.T) {
	rule := conf.SpecialRule{"match": "keyword", "location": "body", "describe": "密码信息",
		"requireValue": "true", "keyword": "password"}
	for _, body := range []string{
		`{"password":null}`, `{"password":"null"}`, `password: undefined`,
		`password: ******`, `password: xxxxxx`, `password: ---`,
		`password: "{{password}}"`, `password: ${DB_PWD}`,
		`{"password":"password"}`, `{"password":""}`, `password: 1`,
	} {
		if res := matchSpecialRule(rule, body); res.matched {
			t.Errorf("占位符取值不该命中：%q（命中词=%v）", body, res.keywords)
		}
	}
	// 反向：弱口令/弱账号**仍要报**（那是真实风险，不是占位符）
	for _, body := range []string{`{"password":"admin"}`, `password=12345678`, `password = 1234567`} {
		if res := matchSpecialRule(rule, body); !res.matched {
			t.Errorf("弱口令必须仍然上报：%q", body)
		}
	}
}

// TestRequireValueGateNotAppliedWithoutFlag 没声明 requireValue 的规则不受影响（值形状不作为要求）
func TestRequireValueGateNotAppliedWithoutFlag(t *testing.T) {
	rule := conf.SpecialRule{"match": "keyword", "location": "body", "describe": "私钥/云密钥",
		"keyword": "AKIA"}
	if res := matchSpecialRule(rule, "注释里提到 AKIA 前缀"); !res.matched {
		t.Error("未声明 requireValue 的规则应按原语义命中（不能把所有规则一刀切）")
	}
}

// TestMeaninglessIPFilter 回环/未指定/广播地址不算 IP 泄露
func TestMeaninglessIPFilter(t *testing.T) {
	rule := conf.SpecialRule{"match": "regular", "location": "body", "describe": "Internal IP Address",
		"keyword": `[^0-9]((127\.0\.0\.1)|(10\.\d{1,3}\.\d{1,3}\.\d{1,3})|(192\.168\.\d{1,3}\.\d{1,3}))`}

	fp := []string{
		`{"dbHost":"127.0.0.1"}`, // 容器/本机调试配置，任何站点都可能出现
		`<a href="http://0.0.0.0:8080/">0.0.0.0</a>`,
		`host: 127.1.2.3`, // 整个 127.0.0.0/8 都是回环
	}
	for _, body := range fp {
		if res := matchSpecialRule(rule, body); res.matched {
			t.Errorf("无意义地址不该命中：%q（命中词=%v）", body, res.keywords)
		}
	}
	// 真实内网地址必须仍然命中
	leak := `{"internalIp":"10.20.30.40","other":"192.168.5.5"}`
	if res := matchSpecialRule(rule, leak); !res.matched {
		t.Error("真实内网 IP 泄露必须仍然上报")
	}
}

// TestMeaninglessIPFilterSkipsOnlyThatOccurrence 同一正则的"无意义出现位置"不该让整条规则失效
//
// 原实现只看第一个匹配位置：第一个是 127.0.0.1 时整条规则就白判了（真实内网 IP 会被漏掉）。
func TestMeaninglessIPFilterSkipsOnlyThatOccurrence(t *testing.T) {
	rule := conf.SpecialRule{"match": "regular", "location": "body", "describe": "Internal IP Address",
		"keyword": `[^0-9](127\.0\.0\.1|10\.\d{1,3}\.\d{1,3}\.\d{1,3})`}
	body := `{"health":"127.0.0.1","dbHost":"10.20.30.40"}` // 第一个是回环，第二个是真实内网
	res := matchSpecialRule(rule, body)
	if !res.matched {
		t.Fatal("回环命中不该让整条规则失效（后续还有真实内网 IP）")
	}
	if len(res.skipped) == 0 {
		t.Error("被闸门挡掉的值应记录在 skipped 里（供调用方打 debug 日志）")
	}
}

// TestSelfIPFilter 命中值就是被扫描目标自己的 IP 时不算泄露（用户口径）
func TestSelfIPFilter(t *testing.T) {
	self := map[string]bool{"10.10.10.192": true}
	// 全部命中值都是目标自身 IP → 过滤
	if !sensitiveKeywordsAllSelfIPs([]string{"/10.10.10.192"}, self) {
		t.Error("命中就是目标自身 IP，应判为无意义")
	}
	// 混有别的 IP → 仍需上报
	if sensitiveKeywordsAllSelfIPs([]string{"/10.10.10.192", "/10.20.30.40"}, self) {
		t.Error("同时命中了别的 IP，应照常上报")
	}
	// 命中值不是 IP（同一规则里别的形态）→ 不当作自身 IP
	if sensitiveKeywordsAllSelfIPs([]string{"admin@example.com"}, self) {
		t.Error("非 IP 命中值不该被判为自身 IP")
	}
	// 空集合/空关键字：不做过滤（宁可多报不误杀）
	if sensitiveKeywordsAllSelfIPs([]string{"/10.10.10.192"}, nil) {
		t.Error("没有目标自身 IP 信息时不得过滤")
	}
}

// TestScannerSelfIPsFromFlowAndHost 自身 IP 来源：被动流量对端 IP + URL 里的 IP 字面量
func TestScannerSelfIPsFromFlowAndHost(t *testing.T) {
	s := &Scanner{opt: ScannerOption{Flow: &conf.HttpCapturedFlow{RemoteIp: "10.10.10.192"}}, baseHost: "10.10.10.192"}
	self := s.sensitiveSelfIPs()
	if !self["10.10.10.192"] {
		t.Fatalf("对端 IP 必须计入自身 IP: %v", self)
	}
	// 域名目标 + 无对端 IP：集合为空（不做过滤）
	s2 := &Scanner{opt: ScannerOption{}, baseHost: "example.com"}
	if len(s2.sensitiveSelfIPs()) != 0 {
		t.Errorf("域名目标且无对端 IP 时不该臆造自身 IP: %v", s2.sensitiveSelfIPs())
	}
	// 带端口的主机名要能剥端口
	s3 := &Scanner{opt: ScannerOption{}, baseHost: "10.1.2.3:8443"}
	if !s3.sensitiveSelfIPs()["10.1.2.3"] {
		t.Errorf("host 带端口时应剥掉端口: %v", s3.sensitiveSelfIPs())
	}
}

// TestRequireValueGateFromRealTemplate 用**控制器侧真实模板**（vuln-000007.yaml）验证闸门端到端生效。
//
// 为什么单独加：上面几条用例用的是手写规则，只能证明"引擎支持 requireValue"；
// 而用户报障的对象是**模板里的规则**——模板属性写错/被导入流程丢掉，引擎再对也没用。
// 这里直接读仓库里的模板文件，保证"模板里确实写了、解析后确实还在、行为确实变了"。
func TestRequireValueGateFromRealTemplate(t *testing.T) {
	// 控制器侧模板是**明文 yaml**（节点侧 YamlPocRead 读的是本机 AES 密文副本，不能用），
	// 故与白名单护栏同款：os.ReadFile + yaml.Unmarshal。
	path := filepath.Join("..", "..", "TestSecController", "poc", "yaml", "vuln-000007.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取敏感信息模板失败（路径变了就同步本用例）: %v", err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(raw, &form); err != nil {
		t.Fatalf("解析敏感信息模板失败: %v", err)
	}
	form.NormalizeMultiLang()

	var pwdRule *conf.SpecialRule
	regularRules := 0
	gated := 0
	for i := range form.MatchRules {
		for _, r := range form.MatchRules[i].SpecialRules {
			if strings.EqualFold(strings.TrimSpace(r["match"]), "keyword") &&
				strings.EqualFold(strings.TrimSpace(r["requireValue"]), "true") {
				gated++
			}
			if strings.TrimSpace(r["describe"]) == "密码信息" && pwdRule == nil {
				rc := r
				pwdRule = &rc
			}
			if strings.EqualFold(strings.TrimSpace(r["match"]), "regular") {
				regularRules++
			}
		}
	}
	if pwdRule == nil {
		t.Fatal("模板里找不到「密码信息」规则（被改名/删除？同步本用例）")
	}
	if gated < 40 {
		t.Errorf("模板里只有 %d 条关键字规则带 requireValue，期望 ≥40 条（误报收敛的关键，别被导入流程抹掉）", gated)
	}
	if regularRules == 0 {
		t.Error("模板里应该还有 regular 规则（IP/邮箱/身份证等值形态），不见了说明读错文件了")
	}

	// 同一份规则：只有字段名不报，带取值要报
	if res := matchSpecialRule(*pwdRule, "请填写 password 后登录"); res.matched {
		t.Errorf("真实模板规则在「只有字段名」时不该命中，命中词=%v", res.keywords)
	}
	// 注意该规则的命中阈值：它有 4 个关键字 ⇒ 需要 **2 个**满足闸门的关键字（这是原语义，未改动）。
	// 真实泄露样本（两个带值的口令字段）必须命中：
	if res := matchSpecialRule(*pwdRule, `{"password":"P@ssw0rd123","pwd":"P@ssw0rd123"}`); !res.matched {
		t.Error("真实模板规则在「字段名带真实取值」时必须命中（不能把真泄露一起关掉）")
	}
}
