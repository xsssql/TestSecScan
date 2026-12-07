package scanVuln

// templateNucleiAliases_test.go —— nuclei 兼容别名 + ctx 变量回退护栏（2026-11-19）
//
// 背景：全量模版库大量模版由 nuclei/第三方语料转写，用的是 nuclei 的函数名与变量占位符
//（{{Hostname}}、{{rand_text_alpha_lower(40)}}、{{interactsh-url}}、{{path}}…），
// 引擎不认识 → 片段按字面量原样发出 + scan.template-01 告警（用户实测选"全量模版"
// 新建 Web 任务时告警刷屏）。本地语料实测 72 份 POC 里 62 份在用 {{Hostname}}。
//
// 本轮两个机制（必须**双向**把关）：
//  1. registerNucleiAliases：语义能精确对应的 nuclei 写法注册为别名，渲染成真值；
//  2. render 3b lookupCtxVar：标识符形似的未知名字先查 ctx 变量（PayloadVar /
//     $var= 附加参数定义过才有值），查不到才回落"字面量+告警"。
//
// 纪律：别名生效后 **不得** 再报诊断；未定义变量、SSTI 载荷（{{7*7}}）必须保持
// 字面量+告警的旧口径；已注册函数名永远优先于同名 ctx 变量（函数赢）。

import (
	"strconv"
	"strings"
	"testing"
)

// aliasCtx 造一个带 Host / 反连变量的渲染上下文（别名测试共用）
func aliasCtx() *TemplateContext {
	ctx := ctxWithBody("x")
	ctx.set("Host", "target.example.com:8080")
	ctx.set("oobToken", "vabcdef")
	ctx.set("oobDomain", "vabcdef.oob.example.com")
	ctx.set("oobURL", "http://vabcdef.oob.example.com")
	return ctx
}

// noDiagTolerant 断言"渲染结果 == want 且没有诊断"（别名求值成功的正向口径）
func noDiagTolerant(t *testing.T, name, tpl, want string) {
	t.Helper()
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })

	got, err := te.Render(tpl, aliasCtx())
	if err != nil {
		t.Fatalf("[%s] 渲染失败: %v", name, err)
	}
	if got != want {
		t.Fatalf("[%s] 渲染结果 = %q, 期望 %q（别名没生效？）", name, got, want)
	}
	if len(diags) != 0 {
		t.Fatalf("[%s] 别名已注册，不应再报渲染诊断，实际 %d 条: %+v", name, len(diags), diags)
	}
}

// TestNucleiAliasHostname {{Hostname}}/{{hostname}} 必须取到 ctx 的 Host 值
//（本地语料 62/72 份 POC 在用；转写模版的 Host 头全靠它）
func TestNucleiAliasHostname(t *testing.T) {
	noDiagTolerant(t, "Hostname 大写", `Host: {{Hostname}}`, "Host: target.example.com:8080")
	noDiagTolerant(t, "hostname 小写", `Host: {{hostname}}`, "Host: target.example.com:8080")
}

// TestNucleiAliasRandTextAlpha 蛇形随机函数：调用式与冒号式都要能走通
func TestNucleiAliasRandTextAlpha(t *testing.T) {
	// 调用式 {{rand_text_alpha_lower(40)}}（本地语料实际出现的写法）
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err := te.Render(`u={{rand_text_alpha_lower(8)}}`, aliasCtx())
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if len(diags) != 0 {
		t.Fatalf("别名已注册，不应报诊断: %+v", diags)
	}
	if !strings.HasPrefix(got, "u=") || len(got) != len("u=")+8 {
		t.Fatalf("渲染结果 = %q, 期望 u= 加 8 个字符", got)
	}
	for _, c := range got[2:] {
		if c < 'a' || c > 'z' {
			t.Fatalf("rand_text_alpha_lower 产出 %q 含非小写字母 %c（nuclei 语义是小写字母表）", got, c)
		}
	}

	// 冒号式 {{rand_text_alphanumeric:10}}
	got, err = te.Render(`t={{rand_text_alphanumeric:10}}`, aliasCtx())
	if err != nil {
		t.Fatalf("冒号式渲染失败: %v", err)
	}
	if len(got) != len("t=")+10 {
		t.Fatalf("rand_text_alphanumeric 冒号式结果 = %q, 期望 t= 加 10 个字符", got)
	}

	// 大写变体（本引擎字母表只有小写，大写是独立处理器——查它真的产出大写）
	got, err = te.Render(`t={{rand_text_alpha_upper(6)}}`, aliasCtx())
	if err != nil {
		t.Fatalf("大写变体渲染失败: %v", err)
	}
	for _, c := range got[2:] {
		if c < 'A' || c > 'Z' {
			t.Fatalf("rand_text_alpha_upper 产出 %q 含非大写字母 %c", got, c)
		}
	}

	// rand_int：范围 [5,10)
	got, err = te.Render(`n={{rand_int(5,10)}}`, aliasCtx())
	if err != nil {
		t.Fatalf("rand_int 渲染失败: %v", err)
	}
	v, err := strconv.Atoi(strings.TrimPrefix(got, "n="))
	if err != nil {
		t.Fatalf("rand_int 结果不是整数: %q", got)
	}
	if v < 5 || v >= 10 {
		t.Fatalf("rand_int(5,10) 结果 = %d, 越界", v)
	}

	// rand_char：单个小写字母
	got, err = te.Render(`c={{rand_char}}`, aliasCtx())
	if err != nil {
		t.Fatalf("rand_char 渲染失败: %v", err)
	}
	if len(got) != len("c=")+1 || got[2] < 'a' || got[2] > 'z' {
		t.Fatalf("rand_char 结果 = %q, 期望单个小写字母", got)
	}
}

// TestNucleiAliasInteractshURL {{interactsh-url}} 等价 {{oobURL}}
func TestNucleiAliasInteractshURL(t *testing.T) {
	noDiagTolerant(t, "interactsh-url", `ping={{interactsh-url}}/x`,
		"ping=http://vabcdef.oob.example.com/x")
}

// TestNucleiAliasSnakeEncoders 蛇形编解码别名（url_encode / to_lower / replace_regex / hex_encode）
func TestNucleiAliasSnakeEncoders(t *testing.T) {
	noDiagTolerant(t, "url_encode", `u={{url_encode("a b")}}`, "u=a+b")
	noDiagTolerant(t, "url_decode", `u={{url_decode("a+b")}}`, "u=a b")
	noDiagTolerant(t, "to_lower", `s={{to_lower("ABC")}}`, "s=abc")
	noDiagTolerant(t, "to_upper", `s={{to_upper("abc")}}`, "s=ABC")
	noDiagTolerant(t, "hex_encode", `h={{hex_encode("AB")}}`, "h=4142")
	// replace_regex 的 pattern 参数是正则（非"模板值"），调用式 {{...}} 会被
	// callInBracesArgsAreValues 闸门拦下（防误改载荷的既有口径）→ 走裸调用形式
	noDiagTolerant(t, "replace_regex", `r=replace_regex("a1b2", \d+, X)`, "r=aXbX")
}

// TestBase64SnakeAliasesLayeredGuard base64_encode/base64_decode 的分层护栏（2026-11-22 联调修订）：
// 2026-11-19 曾"刻意不注册"（裸文本 PHP 代码 base64_decode($_GET['cmd']) 被求值失败导致
// 整步失败，5 份模版踩中）。2026-11-22 改为分层护栏后恢复注册：
//   1. **裸文本**路径由 targetCodeFuncNames 否决——base64_decode(...) 原样保留、不报错、不改写；
//   2. **{{...}} 调用式**走 evalCallInBraces"参数必须是模板值"护栏——引号字面量真解码
//      （反序列化上传类 POC 的 {{base64_decode("Qk22...")}} 载荷此前一直被按字面量发出），
//      PHP 代码形态参数不通过护栏 → 片段按字面量保留，不再整步失败。
func TestBase64SnakeAliasesLayeredGuard(t *testing.T) {
	registerNucleiAliases()
	h1, ok1 := builtinFuncs["base64_encode"]
	h2, ok2 := builtinFuncs["base64_decode"]
	if !ok1 || !ok2 {
		t.Fatalf("base64_encode/base64_decode 应已注册（分层护栏取代整体不注册）: %v %v", ok1, ok2)
	}
	if h1 == nil || h2 == nil {
		t.Fatalf("注册的处理器不应为 nil")
	}

	// 1. 裸文本：目标侧 PHP 代码必须原样保留（不报错、不改写）
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err := te.Render(`x=base64_decode($_GET['cmd'])`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("裸调用 base64_decode 不应中断渲染: %v", err)
	}
	if got != "x=base64_decode($_GET['cmd'])" {
		t.Fatalf("目标侧 PHP 代码被改写: %q", got)
	}
	if len(diags) != 0 {
		t.Fatalf("裸文本路径的 base64_decode 不应报诊断: %+v", diags)
	}

	// 2. {{}} 调用式 + 引号字面量：真解码（2026-11-22 联调修复的核心场景）
	te2 := newTemplateEngine()
	var diags2 []TemplateDiag
	te2.SetDiagnoseHook(func(d TemplateDiag) { diags2 = append(diags2, d) })
	got, err = te2.Render(`p={{base64_decode("aGVsbG8=")}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("{{base64_decode(\"...\")}} 渲染失败: %v", err)
	}
	if got != "p=hello" {
		t.Fatalf("引号字面量应被解码，实际 %q", got)
	}
	got, err = te2.Render(`e={{base64_encode("hi")}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("{{base64_encode(\"...\")}} 渲染失败: %v", err)
	}
	if got != "e=aGk=" {
		t.Fatalf("base64_encode 结果错误: %q", got)
	}
	if len(diags2) != 0 {
		t.Fatalf("引号字面量调用不应报诊断: %+v", diags2)
	}

	// 3. {{}} 调用式 + PHP 代码形态参数：护栏拦截 → 片段按字面量保留（不整步失败）
	te3 := newTemplateEngine()
	var diags3 []TemplateDiag
	te3.SetDiagnoseHook(func(d TemplateDiag) { diags3 = append(diags3, d) })
	got, err = te3.Render(`q={{base64_decode($_GET['cmd'])}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("护栏应让片段按字面量保留而不是整步失败: %v", err)
	}
	if got != "q={{base64_decode($_GET['cmd'])}}" {
		t.Fatalf("PHP 代码形态参数应按字面量保留，实际 %q", got)
	}
}

// TestCtxVarFallbackForUnknownIdent render 3b：标识符形似的未知名字，ctx 里有同名变量才替换
func TestCtxVarFallbackForUnknownIdent(t *testing.T) {
	// 有定义（PayloadVar=path 场景）→ 取变量值，数据语义（{{...}} 值里的花括号不二次求值）
	te := newTemplateEngine()
	ctx := ctxWithBody("x")
	ctx.set("path", "/admin")
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err := te.Render(`GET {{BaseURL}}{{path}} HTTP/1.1`, ctx)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got != "GET http://target.example.com/admin HTTP/1.1" {
		t.Fatalf("渲染结果 = %q, 期望变量 path 被替换", got)
	}
	if len(diags) != 0 {
		t.Fatalf("ctx 变量命中不应报诊断: %+v", diags)
	}

	// 变量值里的 {{...}} 是数据不是语法（哨兵转义口径）——值含 {{7*7}} 时必须原样保留
	te = newTemplateEngine()
	ctx = ctxWithBody("x")
	ctx.set("path", `/x?tpl={{7*7}}`)
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err = te.Render(`GET {{BaseURL}}{{path}} HTTP/1.1`, ctx)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got != `GET http://target.example.com/x?tpl={{7*7}} HTTP/1.1` {
		t.Fatalf("变量值里的花括号被二次求值/丢失: %q", got)
	}
	if len(diags) != 0 {
		t.Fatalf("变量值是数据，不应触发模版诊断: %+v", diags)
	}

	// 没定义 → 保持旧口径：字面量 + 1 条告警
	te = newTemplateEngine()
	diags = nil
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err = te.Render(`GET {{undefined_var_x}} HTTP/1.1`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("渲染不应报错: %v", err)
	}
	if got != "GET {{undefined_var_x}} HTTP/1.1" {
		t.Fatalf("未定义变量应按字面量保留, 实际 = %q", got)
	}
	if len(diags) != 1 || !strings.Contains(diags[0].Reason, "未知的模版函数") {
		t.Fatalf("未定义变量应报 1 条'未知的模版函数'诊断, 实际 %+v", diags)
	}
}

// TestRegisteredFuncWinsOverCtxVar 已注册函数名永远优先于同名 ctx 变量（函数赢）
func TestRegisteredFuncWinsOverCtxVar(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody("x")
	ctx.set("len", "i-am-a-variable")
	got, err := te.Render(`{{len}}`, ctx)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	// len 函数对空参数求值 → "0"；若错误地走了 ctx 变量会得到 "i-am-a-variable"
	if got != "0" {
		t.Fatalf("{{len}} 结果 = %q, 期望函数优先求值为 0", got)
	}
}

// TestSstiPayloadStillLiteral 负向护栏：SSTI 载荷 {{7*7}} 在 payload 路径保持字面量且**不**报诊断
func TestSstiPayloadStillLiteral(t *testing.T) {
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
	got, err := te.RenderPayload(`id={{7*7}}`, aliasCtx())
	if err != nil {
		t.Fatalf("payload 渲染不应报错: %v", err)
	}
	if got != "id={{7*7}}" {
		t.Fatalf("SSTI 载荷被改坏: %q", got)
	}
	if len(diags) != 0 {
		t.Fatalf("payload 里的未知花括号不应报诊断（会刷屏）: %+v", diags)
	}
}

// TestAliasRegistrationCompleteness 护栏：别名注册表与 canonical 处理器双向闭合——
// 别名映射里每个 canonical 必须真的已注册（谁改名/删函数，这里先红）。
func TestAliasRegistrationCompleteness(t *testing.T) {
	registerNucleiAliases()
	for alias, handler := range builtinFuncs {
		_ = handler
		if strings.HasSuffix(alias, "-url") && !strings.HasPrefix(alias, "interactsh") {
			t.Fatalf("意外的 *-url 别名 %s（interactsh-url 系列之外的带连字符别名需要显式确认）", alias)
		}
	}
	for _, alias := range []string{
		"Hostname", "hostname", "RootURL",
		"rand_text_alpha", "rand_text_alpha_lower", "rand_text_alpha_upper", "rand_text_alphanumeric",
		"rand_int", "rand_char",
		"url_encode", "url_decode", "hex_encode", "hex_decode",
		"html_encode", "html_decode", "hex_encode", "to_lower", "to_upper", "replace_regex",
		"interactsh-url", "interactsh-url1", "interactsh-url2", "interactsh-url3",
	} {
		if _, ok := builtinFuncs[alias]; !ok {
			t.Fatalf("nuclei 别名 %s 未注册（registerNucleiAliases 漏了或被删）", alias)
		}
	}
	for _, canonical := range []string{"Host", "BaseURL", "randAlpha", "randAlphaNum", "randInt", "oobURL", "regexReplace", "hexDecode"} {
		if _, ok := builtinFuncs[canonical]; !ok {
			t.Fatalf("别名依赖的 canonical 函数 %s 不存在", canonical)
		}
	}
}
