package scanVuln

// templateQuoteArgs_test.go —— 模版参数的"引号/括号"解析与"求不了值"口径护栏（2026-10-15）
//
// 两件事各有一半，都是用户实机报障后定下来的：
//
// 一、引号参数被截断（真事故）
//
//	regexExtract(GetRespBody(0), dt:'([^']+)', 1)            → 参数被截成 `dt:'([^']+` → "missing closing )"
//	regexExtract(GetRespBody(0), access_token":"([^"]+), 1)  → 同样被截断
//
// 命中的是 `vuln-cve-2022-36537` / `vuln-cve-2026-9198` 两份内置 modul —— 扫描日志里表现为
// "请求初始化失败: 解析 AdditionalParams 变量错误 … regexExtract 正则编译失败"，
// 而实际后果是该 POC 在**所有目标上都不再发出第二步请求**（静默不命中）。
// 根因见 execCondition.go 的 literalQuoteSpan：判定"引号字面量"时没有检查"这个引号是否真的配到了
// 一个后面跟分隔符的结束引号"，于是正则字符类 `[^']` / `[^"]` 里的引号被当成了结束引号。
//
// 二、"引擎不认识的写法"不再中断整步请求（口径调整）
//
//	{{password}} / {{cookiepre}} / {{VIEWSTATE}} / {{Cookie}}  → 变量占位符式写法，非本引擎语法
//	{{base64("../../x.jsp")}}                                 → 调用式写法（已支持：等价于裸调用）
//	{{base64(echo(system("whoami"));)}}                       → 目标侧模板引擎的注入语法，必须原样发
//	JSP 代码块里的 md5(...) / base64Decode(...)                → 别人的代码正文，必须原样发
//
// 旧口径下这些都是"渲染错误 → executeRequest 失败 → 整份 POC 静默失效 + 日志刷屏"。
// 现在的口径：引擎**不认识的写法**按字面量原样发出，并回调一次渲染诊断（扫描节点落成任务日志告警）；
// 引擎**认识的写法写错了**（`{{randInt:abc}}`、代码块之外的 `hexDecode(504b030)`）仍然响亮报错。

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ctxWithBody 造一个带"第 0 个响应 = body"的渲染上下文（GetRespBody(0) 就取它）
func ctxWithBody(body string) *TemplateContext {
	ctx := newTemplateContext()
	ctx.set("BaseURL", "http://target.example.com")
	ctx.setSnapshots([]RequestResponseSnapshot{
		{
			RequestMethod: "GET",
			RequestURL:    "http://target.example.com/",
			Response: &T.HttpResponse{
				StatusCode: 200,
				Body:       []byte(body),
				RawHeaders: "Content-Type: text/html\r\n",
				StatusLine: "HTTP/1.1 200 OK",
			},
		},
	})
	return ctx
}

// TestAdditionalParamsQuotedRegexNotTruncated 单引号包住的正则必须整段作为参数（vuln-cve-2022-36537）
func TestAdditionalParamsQuotedRegexNotTruncated(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody(`<script>zk.dt:'z_abc123'</script>`)

	// 模版原文（poc/yaml/cve/vuln-cve-2022-36537.yaml 第 2 步的 AdditionalParams）
	if err := te.ParseAdditionalParams(`$dt=regexExtract(GetRespBody(0), dt:'([^']+)', 1)`, ctx); err != nil {
		t.Fatalf("解析附加参数失败: %v", err)
	}
	got, _ := ctx.get("dt")
	if got != "z_abc123" {
		t.Fatalf("$dt 提取结果 = %q, 期望 z_abc123（正则参数被截断？）", got)
	}
}

// TestAdditionalParamsJsonQuotedRegexNotTruncated 双引号包住的正则同理（vuln-cve-2026-9198）
func TestAdditionalParamsJsonQuotedRegexNotTruncated(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody(`{"code":0,"access_token":"tok-abc-123","x":1}`)

	if err := te.ParseAdditionalParams(`$tok=regexExtract(GetRespBody(0), access_token":"([^"]+), 1)`, ctx); err != nil {
		t.Fatalf("解析附加参数失败: %v", err)
	}
	got, _ := ctx.get("tok")
	if got != "tok-abc-123" {
		t.Fatalf("$tok 提取结果 = %q, 期望 tok-abc-123（正则参数被截断？）", got)
	}
}

// TestAdditionalParamsEqQuotedRegexStillWorks 2026-09-20 修过的写法（name="token" value="(\w+)"）不能回归
func TestAdditionalParamsEqQuotedRegexStillWorks(t *testing.T) {
	te := newTemplateEngine()

	// 不带组号 → 取整个匹配（含 name=... 前缀）
	ctx := ctxWithBody(`<input name="token" value="a1b2c3">`)
	if err := te.ParseAdditionalParams(`$whole=regexExtract(GetRespBody(0), name="token" value="(\w+)")`, ctx); err != nil {
		t.Fatalf("解析附加参数失败: %v", err)
	}
	if got, _ := ctx.get("whole"); got != `name="token" value="a1b2c3"` {
		t.Fatalf("$whole = %q, 期望整个匹配 name=\"token\" value=\"a1b2c3\"（正则被截断？）", got)
	}

	// 带组号 1 → 取括号里的值
	ctx = ctxWithBody(`<input name="token" value="a1b2c3">`)
	if err := te.ParseAdditionalParams(`$token=regexExtract(GetRespBody(0), name="token" value="(\w+)", 1)`, ctx); err != nil {
		t.Fatalf("解析附加参数失败: %v", err)
	}
	if got, _ := ctx.get("token"); got != "a1b2c3" {
		t.Fatalf("$token = %q, 期望 a1b2c3", got)
	}
}

// TestQuotedArgWithSeparatorInside 引号里的分隔符不当分隔符（括号/逗号/冒号）
func TestQuotedArgWithSeparatorInside(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody("hello (a,b) world")

	out, err := te.Render(`contains(GetRespBody(0), "(a,b)")`, ctx)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if out != "true" {
		t.Fatalf("contains 结果 = %q, 期望 true（引号内的逗号被当成参数分隔符了？）", out)
	}
}

// TestUnknownBraceTagSentLiterally 未注册的花括号写法按字面量发出并通报诊断，且**不报错**
func TestUnknownBraceTagSentLiterally(t *testing.T) {
	cases := []struct{ name, tpl, want string }{
		{"变量占位符 password", `{"loginid":"sysadmin","password":"{{password}}"}`, `{"loginid":"sysadmin","password":"{{password}}"}`},
		{"变量占位符 cookiepre", `Cookie: {{cookiepre}}auth=1`, `Cookie: {{cookiepre}}auth=1`},
	}
	for _, c := range cases {
		te := newTemplateEngine()
		var diags []TemplateDiag
		te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })

		got, err := te.Render(c.tpl, ctxWithBody("x"))
		if err != nil {
			t.Fatalf("[%s] 渲染不应报错（旧口径会中断整步请求）: %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("[%s] 渲染结果 = %q, 期望按字面量原样 %q", c.name, got, c.want)
		}
		if len(diags) != 1 {
			t.Fatalf("[%s] 期望通报 1 条渲染诊断，实际 %d 条", c.name, len(diags))
		}
		if !strings.Contains(diags[0].Reason, "未知的模版函数") {
			t.Fatalf("[%s] 诊断原因 = %q, 期望含'未知的模版函数'", c.name, diags[0].Reason)
		}
	}

	// 已注册函数 + 目标侧代码形态参数（{{base64(echo(system("whoami"));)}}）：
	// 2026-11-22 3c 口径收紧后按字面量原样发出且**静默**（不再发"未求值"告警刷任务日志，
	// vuln-Tss-2719 实测；本文件 TestTargetSideSSTISyntaxSilent 锁死同一语义）——
	// 原本把这一例放在上面的诊断表里是收紧前的旧口径，两处自相矛盾，按新口径单独钉死。
	{
		te := newTemplateEngine()
		var diags []TemplateDiag
		te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })
		tpl := `rick={{base64(echo(system("whoami"));)}}`
		got, err := te.Render(tpl, ctxWithBody("x"))
		if err != nil {
			t.Fatalf("[目标侧模板注入语法] 渲染不应报错: %v", err)
		}
		if got != tpl {
			t.Fatalf("[目标侧模板注入语法] 渲染结果 = %q, 期望按字面量原样 %q", got, tpl)
		}
		if len(diags) != 0 {
			t.Fatalf("[目标侧模板注入语法] 应静默（3c 口径），实际 %d 条诊断: %+v", len(diags), diags)
		}
	}
}

// TestCallInBracesEvaluated 调用式写法 {{func(args)}} 照常求值（vuln-Tss-2315 / vuln-Tss-2404 依赖它）
func TestCallInBracesEvaluated(t *testing.T) {
	te := newTemplateEngine()
	got, err := te.Render(`HTMLNAME={{base64("../../public/edit/x.jsp")}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	want := "HTMLNAME=" + base64.StdEncoding.EncodeToString([]byte("../../public/edit/x.jsp"))
	if got != want {
		t.Fatalf("渲染结果 = %q, 期望 %q", got, want)
	}

	// 嵌套的已注册调用同样算"模板值"
	got, err = te.Render(`b={{base64(GetRespBody(0))}}`, ctxWithBody("hello"))
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if want := "b=" + base64.StdEncoding.EncodeToString([]byte("hello")); got != want {
		t.Fatalf("嵌套调用渲染结果 = %q, 期望 %q", got, want)
	}
}

// TestJspCodeBlockUntouched JSP/PHP 代码块整体原样保留（vuln-Tss-0951：木马正文里有同名方法调用）
func TestJspCodeBlockUntouched(t *testing.T) {
	jsp := `<% public static byte[] base64Decode(String bs) throws Exception { String md5=md5(pass+xc); } %>`
	te := newTemplateEngine()
	var diags []TemplateDiag
	te.SetDiagnoseHook(func(d TemplateDiag) { diags = append(diags, d) })

	got, err := te.Render(jsp, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("渲染不应报错: %v", err)
	}
	if got != jsp {
		t.Fatalf("JSP 代码块被改写了:\n got=%q\nwant=%q", got, jsp)
	}
	if len(diags) != 0 {
		t.Fatalf("代码块内的调用不应通报诊断，实际 %d 条: %+v", len(diags), diags)
	}

	// PHP 短标记同理
	php := `<?php $x = md5($a.$b); echo base64_encode($x); ?>`
	got, err = te.Render(php, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("渲染不应报错: %v", err)
	}
	if got != php {
		t.Fatalf("PHP 代码块被改写了: got=%q", got)
	}
}

// TestBareCallEvalFailureStillLoud 代码块**之外**的裸调用写错仍然报错（不许静默发出去）
//
// 这是 2026-09-20 定下的既有口径，由 yamlBinaryBody_test.go 的 `hexDecode(504b030)` 用例把守：
// 「显式写的引擎调用写错了」必须被发现。2026-10-15 的"字面量兜底"只针对**引擎不认识的写法**
// （未注册花括号、别人的模板语法、代码块正文），两类判据不能混。
func TestBareCallEvalFailureStillLoud(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody("x")
	// 参数必须**真的**不是合法 base64：`base64Decode` 现在会先洗掉空白字符（响应体折行是常态），
	// 所以 `String bs` 这种"带空格的标识符"现在会被当成可解码文本，不再报错。
	err := te.ParseAdditionalParams(`$v=base64Decode(String!bs)`, ctx)
	if err == nil {
		t.Fatal("代码块之外的裸调用求值失败应当报错（否则模版错误会被静默吞掉）")
	}
	if !strings.Contains(err.Error(), "base64Decode") {
		t.Fatalf("错误信息应指出出错的调用，实际: %v", err)
	}
}

// TestDiagnoseOncePerTag 同一片段只通报一次（一个 POC 会被 payload 枚举放大成成千上万次渲染）
func TestDiagnoseOncePerTag(t *testing.T) {
	te := newTemplateEngine()
	n := 0
	te.SetDiagnoseHook(func(TemplateDiag) { n++ })

	for i := 0; i < 50; i++ {
		if _, err := te.Render(`p={{password}}`, ctxWithBody("x")); err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
	}
	if n != 1 {
		t.Fatalf("同一片段通报次数 = %d, 期望 1", n)
	}
}

// TestPayloadUnregisteredBraceStaysSilent payload 里的 {{...}} 是数据：按字面量保留且**不通报**
func TestPayloadUnregisteredBraceStaysSilent(t *testing.T) {
	te := newTemplateEngine()
	n := 0
	te.SetDiagnoseHook(func(TemplateDiag) { n++ })

	got, err := te.RenderPayload(`{{7*7}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("payload 渲染不应报错: %v", err)
	}
	if got != "{{7*7}}" {
		t.Fatalf("payload 渲染结果 = %q, 期望按字面量 {{7*7}}", got)
	}
	if n != 0 {
		t.Fatalf("payload 里的未注册花括号不应通报诊断（SSTI 探测串是常态），实际 %d 条", n)
	}

	// payload 里**已注册**的函数仍照常求值（用户显式使用的模板能力）
	got, err = te.RenderPayload(`{{base64("x")}}`, ctxWithBody("x"))
	if err != nil {
		t.Fatalf("payload 渲染不应报错: %v", err)
	}
	if got != `{{base64("x")}}` {
		t.Fatalf("payload 里未注册的调用式写法应原样保留，实际 %q", got)
	}
}

// TestScannerUnknownBraceTagEndToEnd 端到端：模版里的 `{{password}}` 按字面量发出、整趟扫描不报错
//
// 这是用户实机场景的最小复现（`poc/yaml/imported/vuln-Tss-2352.yaml` 的 JSON 登录体），
// 同时覆盖 NewScanner 里"渲染诊断 → TaskWarn(scan.template-01)"那条接线的可运行性。
func TestScannerUnknownBraceTagEndToEnd(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "变量占位符模版",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "POST",
				Url:      "/login",
				Headers:  "Content-Type: application/json",
				PostData: `{"loginid":"sysadmin","password":"{{password}}"}`,
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: -1, Target: "body", Condition: "contains", Content: "ok"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("未知花括号写法不应让整步请求失败: %v", err)
	}
	if !found {
		t.Fatalf("请求应照常发出并命中，实际未命中（服务端收到 body=%q）", gotBody)
	}
	if gotBody != `{"loginid":"sysadmin","password":"{{password}}"}` {
		t.Fatalf("请求体 = %q，期望按字面量原样发出", gotBody)
	}
}
