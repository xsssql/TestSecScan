package scanVuln

// matcherTolerance_test.go —— 匹配阶段"判据求值失败"的口径护栏（2026-10-15）
//
// 用户实机报障（任务日志 t-edf324bb 里 22 条 ERROR 的一半）：
//
//	Func[scan.Scanner.evalMatchRules-03]-匹配规则评估失败(规则执行): 第 1 条规则执行匹配失败:
//	  正则表达式编译失败 [(]: error parsing regexp: missing closing ): `(`
//	Func[scan.Scanner.Run-03]-POC扫描匹配失败: 规则评估过程出现错误 正则表达式编译失败 …
//	Func[scan.Scanner.evalMatchRules-01]-匹配规则评估失败(参数解析): 第 2 条规则解析 AdditionalParams 失败:
//	  渲染附加参数 $d 失败: … base64Decode 失败: illegal base64 data at input byte 4
//
// 后果有两层，本文件把两层都钉死：
//  1. **判据求值失败不该算"扫描错误"**：目标没这个漏洞 ⇒ 响应不是 base64 / 正文不含特征，
//     都是**正常未命中**，不该给每个目标刷 2 条 ERROR（用户看到的"GUI 上很多失败日志"）；
//  2. **一条坏规则不该废掉整份 POC**：规则链有 or 语义，旧实现 `return false, err` 直接返回，
//     同模版里本来能命中的规则被一起废掉（vuln-cve-2026-44576-3 就是这样永不命中）。
//
// 同时保留：**模版自己写的静态正则编译失败仍要响亮报错**（TaskError），因为那是模版缺陷，
// 与响应数据无关（构建期另有 TestBuiltinTemplateRegexRulesCompile 把关）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestMatchRuleBrokenRegexDoesNotKillPoc OR 链里一条规则的正则写坏，其余规则仍能判定命中
func TestMatchRuleBrokenRegexDoesNotKillPoc(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello world"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "坏正则 + 好规则",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe"},
		},
		MatchRules: []conf.MatchRule{
			// 第 1 条：模版作者写坏的正则（`(` 未转义）—— 旧实现会让整个匹配阶段报错
			{MatchType: "regex", ResponseIndex: 0, Target: "body", Condition: "match", Content: "(", Logic: "or"},
			// 第 2 条：正常判据，or 链里它命中就算漏洞存在
			{MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "contains", Content: "hello", Logic: "or"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("单条规则的正则写坏不应让整份 POC 报错: %v", err)
	}
	if !found {
		t.Fatal("or 链里正常的第 2 条规则应当命中（坏规则只按不命中处理）")
	}
}

// TestMatchRuleDataDependentFailureNotHit 判据依赖的数据不匹配（响应不是 base64）⇒ 按不命中，且不报错
func TestMatchRuleDataDependentFailureNotHit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>404 not found</html>")) // 不是 base64
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "响应非 base64 的判据",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/iclock/file?SN=win&url=/../../win.ini"},
		},
		MatchRules: []conf.MatchRule{
			// vuln-cve-2023-38950 的真实形状：把响应体当 base64 解出来再找特征串
			{
				MatchType: "expr", ResponseIndex: 0, Target: "body", Condition: "contains", Content: "$hit == true",
				AdditionalParams: "$d=base64Decode(GetRespBody(0))\n$hit=contains($d, for 16-bit app support)",
			},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("响应不是 base64 时判据求值失败应按不命中处理，不应报错: %v", err)
	}
	if found {
		t.Fatal("响应不是 base64 时不该判定命中")
	}
}

// TestBase64DecodeToleratesWhitespace 响应体常见的折行/空白不应让 base64Decode 失败
func TestBase64DecodeToleratesWhitespace(t *testing.T) {
	te := newTemplateEngine()
	ctx := newTemplateContext()

	// "for 16-bit app support" 的 base64，按 MIME 每 16 字符折行（真实响应就是这种形态）
	const plain = "for 16-bit app support"
	wrapped := "Zm9yIDE2LWJpdCBh\r\ncHAgc3VwcG9ydA==\r\n"
	got, err := te.Render(`base64Decode("`+wrapped+`")`, ctx)
	if err != nil {
		t.Fatalf("带折行的 base64 应能解码: %v", err)
	}
	if got != plain {
		t.Fatalf("解码结果 = %q, 期望 %q", got, plain)
	}

	// 前后带空格/制表同理（注意：这里必须用真实制表符——反引号原始字符串里的 \t 是两个字符）
	tpl := "base64Decode(\"  Zm9yIDE2LWJpdCBhcHAgc3VwcG9ydA==\t\")"
	got, err = te.Render(tpl, ctx)
	if err != nil {
		t.Fatalf("带首尾空白的 base64 应能解码: %v", err)
	}
	if got != plain {
		t.Fatalf("解码结果 = %q, 期望 %q", got, plain)
	}

	// 真正非法的输入仍要报错（口径不变：写错了必须被发现）
	if _, err := te.Render(`base64Decode("@@@not base64@@@")`, ctx); err == nil {
		t.Fatal("非法 base64 仍应报错")
	}
	if err != nil && !strings.Contains(err.Error(), "base64Decode") {
		t.Fatalf("错误信息应指出 base64Decode，实际: %v", err)
	}
}
