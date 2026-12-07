package scanVuln

// yamlPayload_test.go —— yaml 模板「payload 枚举」与「耗时基线」护栏（2026-09-20）
//
// 背景（用户诉求）："AI 生成 yaml 模板来实现批量验证……多请求、变量，但需要提供一个基础数据包"，
// 并要求"让 AI 给出可能出现的关键字或延时请求时间应该大于多少为判断漏洞"。
// 这两项能力本轮补进 yaml 引擎：
//   1. RequestConfig.Payloads：某步按每条 payload 各跑**一整趟序列**，逐 payload 判定；
//   2. MatchRule{MatchType:"time", BaselineIndex, DeltaMs}：用未注入请求的实测耗时当基线判时间盲注。
//
// 为什么必须用**本地 httptest 服务**而不是打真实目标：这两项都依赖"响应内容/耗时可控"，
// 本地服务能精确制造"某条 payload 才命中""某条 payload 才慢"的场景，断言才有意义。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// newLocalScanner 构造一个指向本地测试服务的 Scanner（只读探测，静默不落库）
func newLocalScanner(t *testing.T, srv *httptest.Server, form *conf.VulnFormYaml, maxPayloads int) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         form,
		Flow:             &conf.HttpCapturedFlow{URL: srv.URL + "/", Method: "GET"},
		TaskIde:          "payload-test",
		UUID:             "uuid-payload-test",
		Timeout:          10,
		MaxRetry:         0,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
		MaxPayloads:      maxPayloads,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// TestPayloadEnumerationHitsOnlyMatchingPayload 枚举多条 payload，只有指定那条才命中
//
// 断言重点：① 命中的是"正确的 payload"；② 命中后即停（不把剩余 payload 也跑完）；
// ③ 请求数 = 已跑的 payload 趟数 × 步骤数。
func TestPayloadEnumerationHitsOnlyMatchingPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("id")
		if strings.Contains(q, "MAGIC") {
			_, _ = w.Write([]byte("SQL syntax error near MAGIC"))
			return
		}
		_, _ = w.Write([]byte("normal page"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "payload 枚举测试",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method:   "GET",
				Url:      "{{BaseURL}}/item?id=$payload",
				Payloads: []string{"safe-1", "safe-2", "MAGIC", "safe-4"},
				Remark:   "枚举注入 payload",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "SQL syntax", ResponseIndex: -1},
		},
	}

	sc := newLocalScanner(t, srv, form, 200)
	pkgNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("应命中（MAGIC 触发 SQL syntax）")
	}
	if got := sc.HitPayload(); got != "MAGIC" {
		t.Fatalf("命中的 payload 应为 MAGIC，实际 %q", got)
	}
	// 命中即停：跑到第 3 条就停，共 3 个请求（不是 4）
	if pkgNum != 3 {
		t.Fatalf("命中即停应只发 3 个请求（前 3 条 payload），实际 %d", pkgNum)
	}
	// 命中证据要随明细上报（2026-09-27 多语言改造：payload 记入独立 HitPayload 字段，
	// 不再拼进描述文本——描述按查看者语言渲染，证据行由 GUI 按界面语言拼接）
	detail := sc.LastFoundDetail()
	if detail == nil || detail.HitPayload != "MAGIC" {
		t.Fatalf("命中明细应携带 HitPayload=MAGIC，实际 %+v", detail)
	}
}

// TestPayloadEnumerationNoStop 声明 PayloadNoStop 时命中后仍跑完
func TestPayloadEnumerationNoStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("id"), "MAGIC") {
			_, _ = w.Write([]byte("SQL syntax error"))
			return
		}
		_, _ = w.Write([]byte("normal"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "payload 枚举不停止", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method: "GET", Url: "{{BaseURL}}/item?id=$payload",
			Payloads:      []string{"MAGIC", "safe-2", "safe-3"},
			PayloadNoStop: true,
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "SQL syntax", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	pkgNum, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("应命中且无错误: found=%v err=%v", found, err)
	}
	if pkgNum != 3 {
		t.Fatalf("PayloadNoStop=true 应跑完 3 条 payload，实际 %d 个请求", pkgNum)
	}
}

// TestPayloadVarCustomName 自定义 PayloadVar（模板里用别的变量名）
func TestPayloadVarCustomName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "pwn" {
			_, _ = w.Write([]byte("vulnerable"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "自定义 payload 变量名", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method: "GET", Url: "{{BaseURL}}/x?q=$pl",
			Payloads:   []string{"no", "pwn"},
			PayloadVar: "pl",
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "vulnerable", ResponseIndex: -1},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil || !found {
		t.Fatalf("自定义变量名应可替换：found=%v err=%v", found, err)
	}
	if sc.HitPayload() != "pwn" {
		t.Fatalf("命中 payload 应为 pwn，实际 %q", sc.HitPayload())
	}
}

// TestPayloadEnumerationUpperLimit 超过 MaxPayloads 必须拒绝（防"payload × 步骤数"打爆目标）
func TestPayloadEnumerationUpperLimit(t *testing.T) {
	form := &conf.VulnFormYaml{
		Name: "payload 超限", Enabled: true,
		RequestConfigs: []conf.RequestConfig{{
			Method: "GET", Url: "{{BaseURL}}/x?a=$payload",
			Payloads: []string{"1", "2", "3", "4", "5"},
		}},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "x", ResponseIndex: -1},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, form, 3) // 上限 3，声明了 5 条
	_, found, err := sc.Run()
	if err == nil {
		t.Fatalf("超过上限应报错，实际 found=%v", found)
	}
	if !strings.Contains(err.Error(), "上限") {
		t.Fatalf("报错应说明上限，实际 %v", err)
	}
}

// TestPayloadOnlyOneStepAllowed 两步同时声明 Payloads 必须拒绝（组合语义含糊）
func TestPayloadOnlyOneStepAllowed(t *testing.T) {
	form := &conf.VulnFormYaml{
		Name: "两步都枚举", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "{{BaseURL}}/a?x=$payload", Payloads: []string{"1"}},
			{Method: "GET", Url: "{{BaseURL}}/b?y=$payload", Payloads: []string{"2"}},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", Target: "body", Condition: "contains", Content: "x", ResponseIndex: -1},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer srv.Close()

	sc := newLocalScanner(t, srv, form, 200)
	if _, _, err := sc.Run(); err == nil {
		t.Fatal("两步都声明 Payloads 应报错")
	} else if !strings.Contains(err.Error(), "只允许一个") {
		t.Fatalf("报错应说明只允许一个步骤声明 Payloads，实际 %v", err)
	}
}

// TestTimeBaselineHitsSlowInjection 时间盲注：基线快、注入慢 ⇒ 命中
//
// 这是本轮新增的耗时基线判据的核心用例：绝对阈值无法自适应，基线可以。
// 用"静态慢路径"隔离该能力（不掺 payload 替换），慢/快完全由服务端控制。
func TestTimeBaselineHitsSlowInjection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/slow") {
			time.Sleep(250 * time.Millisecond) // 模拟注入后的数据库延时
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "时间盲注-基线比对", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "{{BaseURL}}/fast", Remark: "基线：未注入的正常请求"},
			{Method: "GET", Url: "{{BaseURL}}/slow", Remark: "注入后变慢的请求"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "time", ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 100},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if !found {
		t.Fatal("注入请求（250ms）比基线（~0ms）慢 100ms 以上，应命中")
	}
}

// TestTimeBaselineNotHitWhenFast 时间盲注反例：注入没有变慢 ⇒ 不命中
func TestTimeBaselineNotHitWhenFast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok")) // 两条都快
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "时间盲注-不应命中", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "{{BaseURL}}/fast"},
			{Method: "GET", Url: "{{BaseURL}}/also-fast"},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "time", ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 3000},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if found {
		t.Fatal("两条请求都快，耗时差远小于 3000ms 阈值，不应命中（否则时间盲注必然误报）")
	}
}

// TestTimeBaselineMissingSnapshot 快照缺失（步骤未执行到）时不判命中——宁可不报，也不用不可靠数据下结论
func TestTimeBaselineMissingSnapshot(t *testing.T) {
	sc := &Scanner{}
	// 完全没有快照
	if sc.matchTimeThreshold(conf.MatchRule{ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 1}, "") {
		t.Fatal("无快照时不得判命中")
	}
	// 基线索引越界（只有 1 个快照）
	sc.lastSnapshots = []RequestResponseSnapshot{{ElapsedMs: 100}}
	if sc.matchTimeThreshold(conf.MatchRule{ResponseIndex: 0, BaselineIndex: 5, DeltaMs: 1}, "") {
		t.Fatal("基线索引越界时不得判命中")
	}
	// Response=nil（请求失败）时不得判命中
	sc.lastSnapshots = []RequestResponseSnapshot{{ElapsedMs: 100}, {Response: nil}}
	if sc.matchTimeThreshold(conf.MatchRule{ResponseIndex: 1, BaselineIndex: 0, DeltaMs: 1}, "") {
		t.Fatal("目标步骤无响应时不得判命中")
	}
}

// TestPayloadPassesPerPassFreshState 每趟之间状态必须重置（否则 payload 相互污染）
//
// 用"第 1 步引用第 0 步响应"的模板验证：若第 2 趟复用了上一趟的响应快照/上下文，
// 第 0 步的 {{GetRespStatus:0}} 就会指向上一次的结果 —— 断言在这里能抓到。
// 刻意设 PayloadNoStop=true：否则第 1 趟命中即停，看不出"是否每趟都重跑序列"。
func TestPayloadPassesPerPassFreshState(t *testing.T) {
	var firstHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 第 0 步（/first）返回 200；第 1 步（/second）返回 500
		if strings.Contains(r.URL.Path, "/second") {
			w.WriteHeader(500)
			_, _ = w.Write([]byte("second-500"))
			return
		}
		firstHits++
		w.WriteHeader(200)
		_, _ = w.Write([]byte("first-200"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name: "跨趟状态隔离", Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "{{BaseURL}}/first"},
			{Method: "GET", Url: "{{BaseURL}}/second?p=$payload", Payloads: []string{"a", "b"}, PayloadNoStop: true},
		},
		MatchRules: []conf.MatchRule{
			// 断言"第 0 步状态码是 200"：两趟都必须成立（说明每趟都重新取了 /first）
			{MatchType: "expr", Content: "{{GetRespStatus:0}}==200"},
		},
	}
	sc := newLocalScanner(t, srv, form, 200)
	pkgNum, found, err := sc.Run()
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	// 2 条 payload × 2 步 = 4 个请求（说明每趟都完整重跑了序列，而非复用上一趟）
	if pkgNum != 4 {
		t.Fatalf("每趟应重跑整个序列（2 条 payload × 2 步 = 4），实际 %d", pkgNum)
	}
	if firstHits != 2 {
		t.Fatalf("第 0 步应在每趟各请求一次（共 2 次），实际 %d 次——状态未按趟重置", firstHits)
	}
	if !found {
		t.Fatal("每趟第 0 步都应是 200，表达式判据应成立")
	}
}
