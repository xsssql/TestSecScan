package scanVuln

// payloadJudgeHint_test.go —— POC 判定提示（PayloadJudgeKind/Item/Hint）引擎链路护栏（2026-12-16）
//
// 用户口径："渲染的请求需要和请求URL里面的渲染值是一样的"——判定提示里展示的关键片段
// 必须与实际发出的请求出自**同一渲染上下文**（同 ctx、AdditionalParams 已解析、payload 变量已绑定）。
// 本文件用本地 httptest 服务把"服务端实际收到的 payload"与"明细里上报的判定片段渲染值"
// 逐字节对账，任何一端不一致（提示用了独立上下文/漏渲染变量）都会在这里变红。
//
// 同时钉死三条引擎语义：
//  1. JudgeItem 里未注册的 {{...}}（SSTI 类字面量）按字面量保留（复用 RenderPayload 兜底口径）；
//  2. 多步骤"最后一个非空"——后声明的步骤覆盖先声明的；
//  3. 模板未声明 ⇒ 明细三字段全空（兜底句式由 GUI 按 HitPayload 组装，引擎不越权编造）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestPayloadJudgeItemRendersLikeRequestURL 判定片段渲染值必须与服务端实际收到的 payload 逐字节一致
func TestPayloadJudgeItemRendersLikeRequestURL(t *testing.T) {
	var gotQuery string // 服务端实际收到的 q 参数（渲染一致性的"基准值"）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		if strings.Contains(gotQuery, "alert(") {
			_, _ = w.Write([]byte("echo:" + gotQuery))
			return
		}
		_, _ = w.Write([]byte("normal page"))
	}))
	defer srv.Close()

	xssPayload := `"><script>alert('xss-render-check')</script>`
	form := &conf.VulnFormYaml{
		Name: "判定提示渲染一致性", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method:           "GET",
			Url:              "/x?q=$payload",
			Payloads:         []string{"safe-1", xssPayload},
			PayloadJudgeKind: "xss",
			PayloadJudgeItem: `随机弹窗片段:$payload`,
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "alert('xss-render-check')", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("回显靶标应命中")
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中明细不应为空")
	}
	// ① 判定原理随明细上报
	if detail.PayloadJudgeKind != "xss" {
		t.Fatalf("PayloadJudgeKind 应为 xss，实际 %q", detail.PayloadJudgeKind)
	}
	// ② 渲染值与服务端实收逐字节一致（用户口径："和请求URL里的渲染值一样"）
	want := `随机弹窗片段:` + gotQuery
	if detail.PayloadJudgeItem != want {
		t.Fatalf("PayloadJudgeItem 渲染值应与服务端实收一致\n want=%q\n got =%q", want, detail.PayloadJudgeItem)
	}
	// ③ 命中趟的 payload 本体也在渲染值里（防"渲染值与命中趟脱节"）
	if !strings.Contains(detail.PayloadJudgeItem, xssPayload) {
		t.Fatalf("渲染值应包含命中的 payload 本体，实际 %q", detail.PayloadJudgeItem)
	}
	// ④ 未声明 Hint（非 custom）⇒ 保持为空，不编造
	if detail.PayloadJudgeHint != "" {
		t.Fatalf("非 custom 不应有 Hint，实际 %q", detail.PayloadJudgeHint)
	}
}

// TestPayloadJudgeCustomHintVarBinding custom 判定原理 + 变量绑定（AdditionalParams 定义的 $var 可引用）
func TestPayloadJudgeCustomHintVarBinding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("root:x:0:0:root:/root:/bin/bash"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "custom 判定提示变量绑定", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method:           "GET",
			Url:              "/etc/passwd",
			AdditionalParams: "$mk=任意文件读取回显",
			PayloadJudgeKind: "custom",
			PayloadJudgeHint: "自定义原理:$mk",
			PayloadJudgeItem: "关键片段:root:/bin/bash",
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "root:/bin/bash", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中且无错误: found=%v err=%v", found, err)
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中明细不应为空")
	}
	if detail.PayloadJudgeKind != "custom" {
		t.Fatalf("PayloadJudgeKind 应为 custom，实际 %q", detail.PayloadJudgeKind)
	}
	// $mk 变量绑定必须渲染出（与请求 URL 同一 ctx 口径）
	if detail.PayloadJudgeHint != "自定义原理:任意文件读取回显" {
		t.Fatalf("JudgeHint 变量绑定未渲染（应=自定义原理:任意文件读取回显），实际 %q", detail.PayloadJudgeHint)
	}
}

// TestPayloadJudgeItemSstiLiteralPreserved JudgeItem 里的未注册 {{...}} 按字面量保留（SSTI 类关键片段）
func TestPayloadJudgeItemSstiLiteralPreserved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("result: 49"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "SSTI 判定片段字面量", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method:           "GET",
			Url:              "/ssti?tpl={{7*7}}",
			PayloadJudgeKind: "rce",
			PayloadJudgeItem: "SSTI 探测 {{7*7}}，命中响应 result: 49",
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "result: 49", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中且无错误: found=%v err=%v", found, err)
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中明细不应为空")
	}
	// {{7*7}} 不是注册函数：普通 Render 会报错，必须退到字面量保留——不能整段丢失或报错中断
	if !strings.Contains(detail.PayloadJudgeItem, "{{7*7}}") {
		t.Fatalf("SSTI 字面量应按原样保留在判定片段里，实际 %q", detail.PayloadJudgeItem)
	}
	if !strings.HasPrefix(detail.PayloadJudgeItem, "SSTI 探测") {
		t.Fatalf("判定片段应完整保留前缀文本，实际 %q", detail.PayloadJudgeItem)
	}
}

// TestPayloadJudgeLastDeclaredStepWins 多步骤"最后一个非空"：后声明步骤覆盖先声明步骤
func TestPayloadJudgeLastDeclaredStepWins(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/trigger") {
			_, _ = w.Write([]byte("boom-marker"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "多步骤判定提示取最后声明", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/warmup", PayloadJudgeKind: "traversal", PayloadJudgeItem: "第一步铺垫"},
			{Method: "GET", Url: "/trigger", PayloadJudgeKind: "rce", PayloadJudgeItem: "第二步触发命令执行"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "boom-marker", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中且无错误: found=%v err=%v", found, err)
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中明细不应为空")
	}
	if detail.PayloadJudgeKind != "rce" || detail.PayloadJudgeItem != "第二步触发命令执行" {
		t.Fatalf("应取最后声明步骤的判定提示（kind=rce item=第二步触发命令执行），实际 kind=%q item=%q",
			detail.PayloadJudgeKind, detail.PayloadJudgeItem)
	}
}

// TestPayloadJudgeAbsentLeavesFieldsEmpty 模板未声明 ⇒ 三字段全空（兜底句式由 GUI 组装，引擎不编造）
func TestPayloadJudgeAbsentLeavesFieldsEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("vuln-evidence"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "未声明判定提示", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/legacy"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "vuln-evidence", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中且无错误: found=%v err=%v", found, err)
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatal("命中明细不应为空")
	}
	if detail.PayloadJudgeKind != "" || detail.PayloadJudgeItem != "" || detail.PayloadJudgeHint != "" {
		t.Fatalf("未声明时三字段应全空（GUI 兜底），实际 kind=%q item=%q hint=%q",
			detail.PayloadJudgeKind, detail.PayloadJudgeItem, detail.PayloadJudgeHint)
	}
	// 存量口径不回归：HitPayload 仍照常上报
	if detail.HitPayload != "" {
		t.Fatalf("单趟模式 HitPayload 应为空（存量口径），实际 %q", detail.HitPayload)
	}
}
