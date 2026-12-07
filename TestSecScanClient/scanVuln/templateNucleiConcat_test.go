package scanVuln

// templateNucleiConcat_test.go —— nuclei 语料兼容的两条引擎能力护栏（2026-11-21 新增）
//
// 背景（实测扫描日志 scan.template-01 告警 1390 条 / 538 份模版）：
//
//	{{base64(username + ':' + password)}}   → 调用式参数里的 **+ 拼接**此前不是"模板值"
//	                                          → 求值被跳过 → 函数名被当成未知 → 原样发送
//	{{md5(num)}} / {{base64(username)}}     → 调用式参数里的 **裸标识符**此前同样不是"模板值"
//	                                          → 同上（nuclei variables / payloads 的转写形态）
//	{{md5({{num}})}}                        → **嵌套花括号**单趟正则只能命中最内层，
//	                                          外层静默残留（既不生效也不告警）
//	{{rand_base(10)}} / {{unix_time}} / {{timestrp}} / {{date_time("%Y%M")}} / {{BaseDNS}}
//	                                        → 语料函数/占位符引擎没有注册
//
// 本文件把修复后的语义钉死，同时钉死两条不能回归的护栏：
//
//  1. 拼接只吃"模板值"操作数——普通参数文本里恰好含 + 的（正则字符类 `[^']+`、
//     转义串 `\d+\w`）必须原样传给函数，不能被切碎（templateQuoteArgs_test.go /
//     yamlBinaryBody_test.go 已有同款护栏，这里从拼接入口再各钉一条）；
//  2. payload 路径（RenderPayload）不做调用式求值、不做多趟——载荷里的 {{...}} 是数据。

import (
	"strings"
	"testing"
)

// TestCallStyleConcatArgs nuclei 的 + 拼接参数（调用式与裸调用两条路径都要通）
func TestCallStyleConcatArgs(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()
	ctx.set("username", "admin")
	ctx.set("password", "P@ss")

	// {{base64(username + ':' + password)}} → base64("admin:P@ss")
	got, err := te.Render(`Basic {{base64(username + ':' + password)}}`, ctx)
	if err != nil {
		t.Fatalf("拼接参数渲染失败: %v", err)
	}
	want := "Basic YWRtaW46UEBzcw==" // base64("admin:P@ss")
	if !strings.Contains(got, want) {
		t.Fatalf("拼接求值不符:\n  got:  %q\n  want: %q", got, want)
	}

	// 裸调用路径等价可用
	got2, err := te.Render(`Basic base64(username + ':' + password)`, ctx)
	if err != nil {
		t.Fatalf("裸调用拼接渲染失败: %v", err)
	}
	if !strings.Contains(got2, want) {
		t.Fatalf("裸调用拼接求值不符:\n  got:  %q\n  want: %q", got2, want)
	}

	// 未定义变量按字面量文本拼接（确定性，不再整段原样发送）
	got3, err := te.Render(`{{base64(user + ':' + pass)}}`, ctx)
	if err != nil {
		t.Fatalf("未定义变量拼接渲染失败: %v", err)
	}
	if !strings.Contains(got3, "dXNlcjpwYXNz") { // base64("user:pass")
		t.Fatalf("未定义变量应按字面量文本拼接:\n  got:  %q", got3)
	}
}

// TestCallStyleIdentArgs 裸标识符参数：定义过的上下文变量取值，未定义按字面量文本
func TestCallStyleIdentArgs(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()
	ctx.set("num", "999999")

	got, err := te.Render(`{{md5(num)}}`, ctx)
	if err != nil {
		t.Fatalf("标识符参数渲染失败: %v", err)
	}
	if got != "52c69e3a57331081823331c4e69d3f2e" { // md5("999999")
		t.Fatalf("md5(num) 求值不符: %q", got)
	}

	// 未定义的标识符按字面量文本处理（md5("tsconv4")）——不再发整段 {{md5(xxx)}}
	got2, err := te.Render(`{{md5(tsconv4)}}`, newTemplateContext())
	if err != nil {
		t.Fatalf("未定义标识符渲染失败: %v", err)
	}
	if got2 != "0ceef2ef85203f310438b048553d4371" { // md5("tsconv4")
		t.Fatalf("未定义标识符应按字面量文本哈希: %q", got2)
	}

	// 裸调用参数内嵌 {{...}}（2026-11-21 在线联调发现）：md5({{num}}) 的作者意图是
	// md5(999999)，内层必须先展开——不展开会把字面量 "{{num}}" 哈希掉（70300d50...）
	ctx2 := newTemplateContext()
	ctx2.set("num", "999999")
	got3, err := te.Render(`select md5({{num}})`, ctx2)
	if err != nil {
		t.Fatalf("裸调用内嵌花括号渲染失败: %v", err)
	}
	if got3 != "select 52c69e3a57331081823331c4e69d3f2e" { // md5("999999")
		t.Fatalf("md5({{num}}) 应先展开内层再求值: %q", got3)
	}
}

// TestNestedBracesMultiPass 嵌套花括号 {{md5({{num}})}} 必须逐层求值（模版字段路径）
func TestNestedBracesMultiPass(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()
	ctx.set("num", "999999")

	got, err := te.Render(`{{md5({{num}})}}`, ctx)
	if err != nil {
		t.Fatalf("嵌套花括号渲染失败: %v", err)
	}
	if got != "52c69e3a57331081823331c4e69d3f2e" { // md5("999999")
		t.Fatalf("嵌套花括号应逐层求值:\n  got:  %q", got)
	}

	// 求不了的片段不因多趟被重复改写：{{7*7}} 保持字面量
	got2, err := te.Render(`x{{7*7}}y`, newTemplateContext())
	if err != nil {
		t.Fatalf("未知片段渲染失败: %v", err)
	}
	if got2 != "x{{7*7}}y" {
		t.Fatalf("SSTI 载荷形态必须保持字面量: %q", got2)
	}
}

// TestConcatOnlyEatsTemplateValues 拼接绝不能吞掉"参数文本里恰好含 +"的普通内容
func TestConcatOnlyEatsTemplateValues(t *testing.T) {
	te := newTemplateEngine()
	ctx := ctxWithBody(`<script>zk.dt:'z_abc123'</script>`)

	// 正则字符类里的 +（引号配对歧义场景）
	if err := te.ParseAdditionalParams(`$dt=regexExtract(GetRespBody(0), dt:'([^']+)', 1)`, ctx); err != nil {
		t.Fatalf("解析附加参数失败: %v", err)
	}
	if v, _ := ctx.get("dt"); v != "z_abc123" {
		t.Fatalf("正则参数被拼接切碎: %q", v)
	}

	// 转义串里的 +（unquote 的认不出转义原样保留）
	got, err := te.Render(`unquote(\d+\w)`, newTemplateContext())
	if err != nil {
		t.Fatalf("unquote 渲染失败: %v", err)
	}
	if got != `\d+\w` {
		t.Fatalf("unquote 参数被拼接切碎: %q", got)
	}
}

// TestPayloadPathNoMultiPass payload 路径：调用式不求值、嵌套花括号不做多趟（载荷是数据）
func TestPayloadPathNoMultiPass(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()
	ctx.set("num", "999999")

	got, err := te.RenderPayload(`{{md5({{num}})}}`, ctx)
	if err != nil {
		t.Fatalf("payload 渲染失败: %v", err)
	}
	// 内层 {{num}} 照常插值（3b 上下文变量），但外层不得当函数求值
	if got != `{{md5(999999)}}` {
		t.Fatalf("payload 里的外层花括号必须保留:\n  got:  %q", got)
	}
}

// TestNewNucleiFuncs rand_base / unix_time 家族 / timestrp / date_time / 反连别名
func TestNewNucleiFuncs(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	// rand_base(n)：缺省字母+数字、长度正确
	got, err := te.Render(`{{rand_base(10)}}`, ctx)
	if err != nil {
		t.Fatalf("rand_base 渲染失败: %v", err)
	}
	if len(got) != 10 {
		t.Fatalf("rand_base(10) 长度应为 10: %q", got)
	}
	// rand_base(n, chars)：指定字符集
	got2, err := te.Render(`{{rand_base(6, "ab")}}`, ctx)
	if err != nil {
		t.Fatalf("rand_base 带字符集渲染失败: %v", err)
	}
	if len(got2) != 6 || strings.Trim(got2, "ab") != "" {
		t.Fatalf("rand_base(6, ab) 应只含 ab: %q", got2)
	}

	// unix_time 家族 = timestamp 家族
	for _, name := range []string{"unix_time", "unix_time_millis", "unix_time_nanos", "unix_time_micros"} {
		v, err := te.Render(`{{`+name+`}}`, ctx)
		if err != nil {
			t.Fatalf("%s 渲染失败: %v", name, err)
		}
		if v == "" || v == "{{"+name+"}}" {
			t.Fatalf("%s 未求值: %q", name, v)
		}
	}

	// timestrp：毫秒时间戳（13 位量级）
	v, err := te.Render(`{{timestrp}}`, ctx)
	if err != nil || len(v) < 12 {
		t.Fatalf("timestrp 应为毫秒时间戳: %q (err=%v)", v, err)
	}

	// date_time("%Y%m")：strftime 风格日期路径段（%Y=年 %m=月；%M=分钟）
	v2, err := te.Render(`{{date_time("%Y%m")}}`, ctx)
	if err != nil {
		t.Fatalf("date_time 渲染失败: %v", err)
	}
	if len(v2) != 6 || !isNumericLiteral(v2) {
		t.Fatalf(`date_time("%%Y%%m") 应为 4 位年+2 位月: %q`, v2)
	}

	// baseDNS / BaseDNS / oast 别名到反连基域名
	oob, err := te.Render(`{{oobDomain}}`, ctx)
	if err != nil {
		t.Fatalf("oobDomain 渲染失败: %v", err)
	}
	if oob == "{{oobDomain}}" {
		t.Skip("本环境未配置反连域名，跳过别名比对")
	}
	for _, name := range []string{"baseDNS", "BaseDNS", "oast"} {
		v3, err := te.Render(`{{` + name + `}}`, ctx)
		if err != nil {
			t.Fatalf("%s 渲染失败: %v", name, err)
		}
		if v3 != oob {
			t.Fatalf("%s 应与 oobDomain 同义:\n  %s: %q\n  oobDomain: %q", name, name, v3, oob)
		}
	}
}
