package scanVuln

// ============================================================================
// builtin_detect_test.go —— 「AI 派发内置检测」对外入口的契约（2026-09-17）
// ============================================================================
// 由来（用户诉求）：让 AI 直接调用扫描节点的内置检测器（注入/XSS/DNSLog/目录扫描），
// 并在调用前告诉 AI"内置了哪些 payload"，由 AI 决定是否追加 payload。
//
// 本文件盯住三类**会给出错误结论且不报错**的失效：
//  1. 清单里写的 VulnIde 在内置检测器的分发 switch 里**没有对应分支** ——
//     Scanner.Run() 会走"未实现"分支只记 warn、返回未命中，AI 拿到的是**假"无漏洞"**；
//  2. 清单里的 payload 与实际跑的 payload 不一致（分级函数被改坏）——AI 据此误判"够不够用"；
//  3. 请求还原（burp 报文 → 流量包）解析错 → 检测打在错误的 URL/参数上。
// ============================================================================

import (
	"os"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestBuiltinCatalogMatchesDetectors 清单里的每个 VulnIde 都必须在内置检测器分发里有分支。
//
// 这是本功能最关键的一条护栏：runPrivilegeVulnScan 对未实现的 VulnIde 只记一条 warn 后
// 返回未命中——AI 会把它当成"目标不存在该类漏洞"（最坏的一种错：静默漏报）。
func TestBuiltinCatalogMatchesDetectors(t *testing.T) {
	raw, err := os.ReadFile("privilegeVuln.go")
	if err != nil {
		t.Fatalf("读取 privilegeVuln.go: %v", err)
	}
	src := string(raw)
	cat := BuiltinVulnCatalog()
	if len(cat) == 0 {
		t.Fatal("内置检测类型清单为空 —— AI 会以为没有任何内置能力")
	}
	seen := map[string]bool{}
	for _, tp := range cat {
		if tp.Key == "" || tp.Name == "" || tp.VulnIde == "" {
			t.Errorf("类型定义不完整：%+v", tp)
		}
		if seen[tp.Key] {
			t.Errorf("类型 key 重复：%s（AI 按 key 调用，重复会让其中一类不可达）", tp.Key)
		}
		seen[tp.Key] = true
		if !strings.Contains(src, `"`+tp.VulnIde+`"`) && !strings.Contains(src, "case "+tp.VulnIde) {
			t.Errorf("类型 %s 的 VulnIde=%s 在 privilegeVuln.go 的分发里找不到 —— "+
				"内置检测会走「未实现」分支并返回未命中，AI 会拿到假结论", tp.Key, tp.VulnIde)
		}
	}
	// 反向：清单要覆盖用户点名的四类（注入/XSS/DNSLog/目录扫描）
	// dir_scan（vuln-000016 目录扫描探测）与 dir_browse 同族，按编号绑定内置全量模版；
	// file_read（vuln-000017 任意文件读取）：payload = 模板专项规则里的文件清单 + AI 临时增删
	for _, want := range []string{"sqli_error", "sqli_bool", "sqli_union", "sqli_time", "xss_reflected", "xss_stored", "xss_dom", "dnslog", "dir_browse", "dir_scan", "file_read"} {
		if !seen[want] {
			t.Errorf("清单缺少类型 %s（用户明确点名要覆盖：注入/XSS/DNSLog/目录扫描）", want)
		}
	}
}

// TestBuiltinVulnTypeOf 按 key 查类型：未知 key 必须 ok=false（调用方据此拒绝，而不是猜一个类型跑）
func TestBuiltinVulnTypeOf(t *testing.T) {
	tp, ok := BuiltinVulnTypeOf("sqli_error")
	if !ok || tp.VulnIde != "vuln-000009" {
		t.Errorf("sqli_error 应映射到 vuln-000009，实际 ok=%v %+v", ok, tp)
	}
	if tp, ok := BuiltinVulnTypeOf("  xss_reflected  "); !ok || tp.Key != "xss_reflected" {
		t.Errorf("两侧空白应被容忍，实际 ok=%v %+v", ok, tp)
	}
	for _, bad := range []string{"", "nope", "sqli", "SQLI_ERROR"} {
		if _, ok := BuiltinVulnTypeOf(bad); ok {
			t.Errorf("未知 key %q 不应被识别 —— 否则 AI 会以为随便写也能跑", bad)
		}
	}
}

// TestBuiltinPayloadSeedGrading payload 分级必须与检测器实际使用的清单一致
func TestBuiltinPayloadSeedGrading(t *testing.T) {
	sqli := map[int64]int{1: 4, 2: 4, 3: 8, 4: 8, 5: 17}
	for seed, want := range sqli {
		if got := len(sqliErrorPayloadsForSeed(seed)); got != want {
			t.Errorf("SQLi 报错 payload 数 seed=%d 应为 %d，实际 %d", seed, want, got)
		}
	}
	xss := map[int64]int{1: 3, 2: 3, 3: 7, 4: 7, 5: 11}
	for seed, want := range xss {
		if got := len(xssBuiltinPayloadsForSeed(seed)); got != want {
			t.Errorf("XSS payload 数 seed=%d 应为 %d，实际 %d", seed, want, got)
		}
	}
	if sqliBoolRoundsForSeed(5) != 3 || sqliBoolRoundsForSeed(2) != 2 {
		t.Error("布尔盲注轮数分级变了（seed>=5 应为 3 轮）")
	}
	// 关键 payload 必须在清单里（AI 据此判断"够不够用"，缺了会误判）
	for _, want := range []string{"'", "\"", "' OR '1'='1"} {
		found := false
		for _, p := range sqliErrorPayloadsForSeed(3) {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Errorf("SQLi 中等档 payload 缺少 %q", want)
		}
	}
	if !strings.Contains(strings.Join(xssBuiltinPayloadsForSeed(3), "|"), "<script>alert(%s)</script>") {
		t.Error("XSS payload 缺基础 <script> 用例")
	}
}

// TestBuiltinPayloadsAppendsExtra AI 追加的 payload 必须并入清单（去重、内置在前）
func TestBuiltinPayloadsAppendsExtra(t *testing.T) {
	tp, _ := BuiltinVulnTypeOf("sqli_error")
	got := BuiltinPayloads(tp, 2, []string{"'/**/OR/**/1=1-- -", "'"})
	if len(got) != 5 { // 4 内置 + 1 新增，重复的 "'" 被去重
		t.Errorf("应为 4 内置 + 1 新增 = 5，实际 %d：%v", len(got), got)
	}
	if got[len(got)-1] != "'/**/OR/**/1=1-- -" {
		t.Errorf("追加 payload 应在末尾（内置在前）：%v", got)
	}
	// 动态类型（布尔/联合/时间盲注、目录浏览、未授权）没有固定清单 → nil，由 DynamicNote 说明
	for _, key := range []string{"sqli_bool", "sqli_union", "sqli_time", "xss_dom", "dir_browse", "unauthorized"} {
		tp, _ := BuiltinVulnTypeOf(key)
		if got := BuiltinPayloads(tp, 3, nil); len(got) != 0 {
			t.Errorf("%s 应为动态类型（无固定清单），实际返回 %d 条", key, len(got))
		}
		if strings.TrimSpace(tp.DynamicNote) == "" {
			t.Errorf("%s 是动态类型但没有 DynamicNote 说明 —— AI 会以为它没有 payload", key)
		}
	}
}

// TestBuiltinPayloadReport 清单报告：单类型/全量/未知类型
func TestBuiltinPayloadReport(t *testing.T) {
	all, err := BuiltinPayloadReport("", 2, nil)
	if err != nil || len(all) != len(BuiltinVulnCatalog()) {
		t.Fatalf("全量清单应有 %d 项，实际 %d（err=%v）", len(BuiltinVulnCatalog()), len(all), err)
	}
	one, err := BuiltinPayloadReport("dnslog", 3, nil)
	if err != nil || len(one) != 1 || one[0].Key != "dnslog" {
		t.Fatalf("单类型查询失败：%+v err=%v", one, err)
	}
	if _, err := BuiltinPayloadReport("nope", 2, nil); err == nil {
		t.Error("未知类型应报错（否则 AI 以为查到了清单）")
	}
	// 每项都要有 Description（AI 据此判断"未命中是否可信"）
	for _, it := range all {
		if strings.TrimSpace(it.Description) == "" {
			t.Errorf("%s 缺 Description：AI 无法判断局限，会把未命中当成不存在", it.Key)
		}
	}
}

// TestFlowFromDetectRequest burp 报文/URL → 流量包 的还原
func TestFlowFromDetectRequest(t *testing.T) {
	// ① 完整 burp 报文（绝对 URL 形式）
	f, err := flowFromDetectRequest(conf.BuiltinDetectRequest{
		RawRequest: "POST /api/user?id=1 HTTP/1.1\r\nHost: t.example.com\r\nCookie: sid=1\r\n\r\n{\"name\":\"x\"}",
		URL:        "https://t.example.com/api/user?id=1",
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if f.URL != "https://t.example.com/api/user?id=1" || f.Method != "POST" || f.TLS != "HTTPS" {
		t.Errorf("方法/URL/TLS 还原错误：%+v", f)
	}
	if !strings.Contains(string(f.RequestHeadersRaw), "Cookie: sid=1") {
		t.Errorf("协议头未还原：%q", string(f.RequestHeadersRaw))
	}
	if string(f.RequestBody) != `{"name":"x"}` {
		t.Errorf("Body 未还原：%q", string(f.RequestBody))
	}
	// ② 只有相对路径：用 Host 头补全（AI 常直接贴 burp 报文）
	f2, err := flowFromDetectRequest(conf.BuiltinDetectRequest{
		RawRequest: "GET /admin HTTP/1.1\nHost: t2.example.com\n\n",
	})
	if err != nil {
		t.Fatalf("相对路径解析失败: %v", err)
	}
	if f2.URL != "http://t2.example.com/admin" || f2.Method != "GET" {
		t.Errorf("Host 补全失败：%+v", f2)
	}
	// ③ 只给 URL
	f3, err := flowFromDetectRequest(conf.BuiltinDetectRequest{URL: "http://a/b", Method: "get"})
	if err != nil || f3.Method != "GET" || f3.TLS != "HTTP" {
		t.Errorf("URL-only 解析失败：%+v err=%v", f3, err)
	}
	// ④ 两者都缺 → 明确报错（不要静默用空 URL 去扫）
	if _, err := flowFromDetectRequest(conf.BuiltinDetectRequest{}); err == nil {
		t.Error("缺目标应报错")
	}
}

// TestRunBuiltinDetectRejectsUnknownType 未知类型必须**在发请求前**就拒绝（零请求）
func TestRunBuiltinDetectRejectsUnknownType(t *testing.T) {
	res := RunBuiltinDetect(conf.BuiltinDetectRequest{ReqId: "t1", VulnType: "nope", URL: "http://127.0.0.1:1/"})
	if res.Success || res.Found {
		t.Errorf("未知类型不应判定为 Success/Found：%+v", res)
	}
	if !strings.Contains(res.Error, "未知的内置检测类型") {
		t.Errorf("错误文案应说明类型未知（AI 据此去查清单）：%q", res.Error)
	}
	if res.ReqId != "t1" {
		t.Errorf("ReqId 必须原样回传（控制器靠它把结果对回请求）：%q", res.ReqId)
	}
	if res.HttpCount != 0 {
		t.Errorf("未知类型不得发出任何请求，实际 HttpCount=%d", res.HttpCount)
	}
}

// TestCompactForAI 证据摘要压平与截断（塞进 observation，不能把上下文撑爆）
func TestCompactForAI(t *testing.T) {
	if got := compactForAI("a\r\n\r\nb\n\nc", 0); got != "a b c" {
		t.Errorf("换行应压平为单空格，实际 %q", got)
	}
	long := strings.Repeat("x", 700)
	got := compactForAI(long, 600)
	if len([]rune(got)) != 601 || !strings.HasSuffix(got, "…") {
		t.Errorf("超长应截断到 600 + 省略号，实际长度 %d", len([]rune(got)))
	}
	if compactForAI("", 100) != "" {
		t.Error("空输入应返回空串")
	}
}

// TestBuiltinScannerVulnFormCarriesDirScanBinding dir_scan 必须带上模板里配置的目录扫描模版编号
//
// 由来：vuln-000016（目录扫描探测）的模版是"按编号绑定"的（专项规则 PathScanTplId，
// GUI 里可改成自建模版编号）。AI 调 builtin_detect(vuln_type=dir_scan) 时若不带这份规则，
// 节点会回落到内置全量模版 —— 表现为"用户在 GUI 改了绑定，AI 却还用内置全量模版"的静默不一致。
func TestBuiltinScannerVulnFormCarriesDirScanBinding(t *testing.T) {
	tp, ok := BuiltinVulnTypeOf("dir_scan")
	if !ok {
		t.Fatal("清单里缺少 dir_scan")
	}
	if tp.VulnIde != "vuln-000016" {
		t.Fatalf("dir_scan 应映射到 vuln-000016，实际 %s", tp.VulnIde)
	}

	// ① 本机没有该模板：仍然可用（不带专项规则 → 节点回落内置全量模版）
	conf.LTask.Lock()
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
	conf.LTask.Unlock()
	form := builtinScannerVulnForm(tp)
	if form == nil || form.PrivilegeVuln != 1 || len(form.MatchRules) != 0 {
		t.Fatalf("无本机模板时应给一份带 PrivilegeVuln=1 的合成模板，实际 %+v", form)
	}

	// ② 本机有该模板（用户在 GUI 里把绑定改成了自建模版编号 7）：专项规则必须带过去
	conf.LTask.Lock()
	conf.GConf.POC.GoPoc[tp.VulnIde] = conf.VulnFormYaml{
		VulnIde: tp.VulnIde,
		MatchRules: []conf.MatchRule{{SpecialRules: []conf.SpecialRule{
			{"match": "pathscan", "PathScanTplId": "7"},
		}}},
	}
	conf.LTask.Unlock()

	form = builtinScannerVulnForm(tp)
	if len(form.MatchRules) != 1 || len(form.MatchRules[0].SpecialRules) != 1 {
		t.Fatalf("应把本机模板的专项规则带给内置检测，实际 %+v", form.MatchRules)
	}
	if got := form.MatchRules[0].SpecialRules[0]["PathScanTplId"]; got != "7" {
		t.Fatalf("目录扫描模版编号未随模板传递：%q（AI 调用会与 GUI 配置不一致）", got)
	}

	// ③ 其它类型不带（避免把无关模板的规则注进 SQLi/XSS 等检测）
	sqli, _ := BuiltinVulnTypeOf("sqli_error")
	if got := builtinScannerVulnForm(sqli); len(got.MatchRules) != 0 {
		t.Fatalf("非 dir_scan 类型不应携带专项规则，实际 %+v", got.MatchRules)
	}

	// 清理：其它用例依赖空表
	conf.LTask.Lock()
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{}
	conf.LTask.Unlock()
}
