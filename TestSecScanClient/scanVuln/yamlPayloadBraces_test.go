package scanVuln

// yamlPayloadBraces_test.go —— payload 里的 `{{...}}` 必须按**字面量**发出（2026-09-20 新增）
//
// 背景（真实踩坑）：模板渲染的最后一步是"替换 {{函数}}"，而 payload 是先替换进 Url/PostData、
// 再整体过这一步的。于是 SSTI 的标准探测串 `{{7*7}}` 会被当成模板函数求值 →
// "未知的模版函数: 7*7" → **整步请求失败**（模版在所有目标上静默不命中）。
// 实测就是 `vuln-go-1505`（SSTI 模板注入）在迁移时被渲染护栏拦下的原因。
//
// 修法（两层，缺一不可）：
//  1. `protectBraces`：变量**替换进来**的值里的 `{{`/`}}` 做哨兵转义，渲染完再还原——
//     变量值是数据，里面的花括号是内容而不是模板语法；
//  2. `RenderPayload`：payload 里未注册的函数名按字面量保留（已注册的仍求值，见第 3 个用例）。
//
// 本文件把这三条语义钉死。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestYamlSstiPayloadSentLiterally SSTI payload 必须原样到达服务端，且整步不能失败
func TestYamlSstiPayloadSentLiterally(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		// 模拟 SSTI 靶标：把 {{7*7}} 求值后回显 49
		if strings.Contains(r.URL.RawQuery, "%7B%7B7*7%7D%7D") || strings.Contains(r.URL.RawQuery, "{{7*7}}") {
			_, _ = w.Write([]byte("result: 49"))
			return
		}
		_, _ = w.Write([]byte("result: {{7*7}}"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "SSTI 模板注入",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "GET",
				Url:      "/greet?name=$payload",
				Payloads: []string{"{{7*7}}", "{{7*'7'}}", "${7*7}"},
				Remark:   "枚举 SSTI 探测串（含字面量花括号）",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: -1, Target: "body", Condition: "contains", Content: "result: 49"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败（payload 里的 {{...}} 被当模板函数求值了？）: %v", err)
	}
	if !found {
		t.Fatalf("SSTI payload 未被原样发出，服务端收到 query=%q", gotQuery)
	}
	if !strings.Contains(gotQuery, "%7B%7B7*7%7D%7D") && !strings.Contains(gotQuery, "{{7*7}}") {
		t.Fatalf("服务端收到的 payload 不是字面量 {{7*7}}：%q", gotQuery)
	}
}

// TestYamlPayloadRegisteredFuncStillEvaluated payload 里**已注册**的模板函数仍要求值
// （那是用户主动使用模板能力的写法，不能因为保护字面量而一起禁掉）
func TestYamlPayloadRegisteredFuncStillEvaluated(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "payload 里的模板函数",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "GET",
				Url:      "/x?id=$payload",
				Payloads: []string{"{{randAlphaNum8}}"},
				Remark:   "payload 使用已注册函数，应当被求值成随机串",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: -1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if strings.Contains(gotQuery, "%7B%7B") || strings.Contains(gotQuery, "{{") {
		t.Fatalf("payload 里已注册的模板函数没有被求值，服务端收到：%q", gotQuery)
	}
	if !strings.Contains(gotQuery, "id=") || len(gotQuery) < len("id=")+8 {
		t.Fatalf("payload 未按预期替换：%q", gotQuery)
	}
}

// TestYamlVarValueWithBracesNotRendered 通过 AdditionalParams 提取到的值（可能含 {{...}}）
// 替换进请求后同样不得被当模板函数求值——这是 protectBraces 存在的直接理由。
func TestYamlVarValueWithBracesNotRendered(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			// 页面里嵌了带花括号的内容，会被正则提取出来
			_, _ = w.Write([]byte(`<input name="tpl" value="{{7*7}}">`))
		case "/use":
			gotQuery = r.URL.RawQuery
			_, _ = w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "提取值含花括号",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/page", Remark: "第一步：提取页面里含花括号的值"},
			{
				Method: "GET",
				Url:    "/use?v=$tpl",
				// 第三个参数 1 = 取第 1 个捕获组（否则会把 `value="` 前缀一起带出来，
				// 引号进查询串会让 URL 非法、请求直接失败——那是测试写法问题，不是引擎问题）
				AdditionalParams: "$tpl=regexExtract(GetRespBody(0), value=\"([^\"]+)\", 1)",
				Remark:           "第二步：把提取值放进查询串（值里含 {{...}}）",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: 1, Condition: "equals", Content: "200"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("执行失败（提取到的值被当模板函数求值了？）: %v", err)
	}
	if !strings.Contains(gotQuery, "%7B%7B7*7%7D%7D") && !strings.Contains(gotQuery, "{{7*7}}") {
		t.Fatalf("提取到的字面量未被原样发出，服务端收到：%q", gotQuery)
	}
}
