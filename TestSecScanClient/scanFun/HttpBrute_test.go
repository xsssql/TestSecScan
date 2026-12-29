package scanFun

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// HttpBrute_test.go —— 爆破列表（httpBrute）纯逻辑单测（2026-10-05）
//
// 覆盖：行级差异与补丁编码/解码/应用（与 GUI 同一格式）、整包/补丁决策、组合展开（笛卡尔积/齐步）、
// 模板渲染（§变量§ + URL 编码 + CRLF）、Host 解析、重定向报文构造、重试条件、关键字匹配、
// 启动参数校验。真实发送（T.HttpUrl）不在这里测 —— 那需要网络。

func TestBruteDiffRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		base []string
		next []string
	}{
		{"单点差异", []string{"HTTP/1.1 200 OK", "Server: nginx", "", "abc"}, []string{"HTTP/1.1 200 OK", "Server: nginx", "", "abd"}},
		{"插入行", []string{"a", "c"}, []string{"a", "b", "c"}},
		{"删除行", []string{"a", "b", "c"}, []string{"a", "c"}},
		{"多点差异", []string{"h", "1", "m", "2", "m", "3", "t"}, []string{"h", "1x", "m", "2x", "m", "3x", "t"}},
		{"完全替换", []string{"1", "2", "3"}, []string{"x", "y"}},
		{"含空行与 CR", []string{"a\r", "", "b"}, []string{"a\r", "", "c"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ops := DiffBruteLines(c.base, c.next)
			patch := EncodeBrutePatch(ops, c.next)
			got := ApplyBrutePatch(c.base, patch)
			if strings.Join(got, "\n") != strings.Join(c.next, "\n") {
				t.Fatalf("补丁还原不一致\n got=%q\nwant=%q\npatch=%q", got, c.next, patch)
			}
		})
	}
}

func TestBruteDiffIdenticalIsEmptyPatch(t *testing.T) {
	lines := []string{"HTTP/1.1 200 OK", "Server: nginx", "", "same-body"}
	if ops := DiffBruteLines(lines, lines); len(ops) != 0 {
		t.Fatalf("完全一致应返回空操作，得到 %v", ops)
	}
	if p := EncodeBrutePatch(nil, lines); p != "" {
		t.Fatalf("完全一致应编码为空补丁，得到 %q", p)
	}
	if got := ApplyBrutePatch(lines, ""); strings.Join(got, "\n") != strings.Join(lines, "\n") {
		t.Fatalf("空补丁应原样返回基线")
	}
}

func TestEncodeBrutePacketDecision(t *testing.T) {
	// 首条（无基线）→ 整包
	full, fullText, patch, _ := EncodeBrutePacket("", "HTTP/1.1 200 OK\r\n\r\nhi", 65536)
	if !full || fullText == "" || patch != "" {
		t.Fatalf("无基线应整包：full=%v fullText=%q patch=%q", full, fullText, patch)
	}

	// 相似（只变一行）→ 补丁，且补丁远小于整包
	lines := make([]string, 0, 400)
	lines = append(lines, "HTTP/1.1 200 OK", "Content-Type: text/html", "")
	for i := 0; i < 300; i++ {
		lines = append(lines, "<div class=\"row\">item-"+string(rune('a'+i%26))+"</div>")
	}
	base := strings.Join(lines, "\r\n")
	next := strings.Replace(base, "item-a", "item-Z", 1)
	full2, fullText2, patch2, ratio := EncodeBrutePacket(base, next, 65536)
	if full2 {
		t.Fatalf("相似响应应走补丁：ratio=%v", ratio)
	}
	if len(patch2) >= len(base)/10 {
		t.Fatalf("补丁过大：patch=%d base=%d", len(patch2), len(base))
	}
	if got := strings.Join(ApplyBrutePatch(splitBruteLines(base), patch2), "\n"); got != next {
		t.Fatalf("补丁还原失败")
	}
	if fullText2 != "" {
		t.Fatalf("补丁模式不应回传整包文本")
	}

	// 差异过大 → 整包
	far := "HTTP/1.1 404 Not Found\r\n\r\n" + strings.Repeat("row\n", 300)
	full3, _, _, _ := EncodeBrutePacket(base, far, 65536)
	if !full3 {
		t.Fatalf("差异过大应整包")
	}

	// 单行超长（补丁不小于整包）→ 退回整包
	oneLine := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	oneLineNext := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	full4, _, _, _ := EncodeBrutePacket("X\r\n"+oneLine, "X\r\n"+oneLineNext, 65536)
	if !full4 {
		t.Fatalf("补丁不小于整包时应退回整包")
	}
}

func TestTruncateBrutePacketUTF8Safe(t *testing.T) {
	s := strings.Repeat("中", 100)
	got := truncateBrutePacket(s, 61) // 每个汉字 3 字节 → 60 字节是合法边界
	if len(got) > 61 {
		t.Fatalf("截断超长: %d", len(got))
	}
	if !strings.HasPrefix(s, got) {
		t.Fatalf("截断后不是原串前缀")
	}
	if strings.ContainsRune(got, '\uFFFD') {
		t.Fatalf("截断切坏了 UTF-8")
	}
}

func TestBruteCombination(t *testing.T) {
	task := &bruteTask{
		sizes:    []int{2, 3},
		cfg:      conf.HttpBruteData{AttackMode: "clusterBomb"},
		payloads: [][]string{{"a1", "a2"}, {"b1", "b2", "b3"}},
	}
	want := [][]int32{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {1, 2}}
	for i, w := range want {
		got := task.combination(i)
		if got[0] != w[0] || got[1] != w[1] {
			t.Fatalf("笛卡尔积第 %d 项 = %v，期望 %v", i, got, w)
		}
	}

	task.cfg.AttackMode = "pitchfork"
	task.sizes = []int{3, 2}
	if got := task.combination(0); got[0] != 0 || got[1] != 0 {
		t.Fatalf("齐步第 0 项 = %v", got)
	}
	if got := task.combination(2); got[0] != 2 || got[1] != 1 {
		t.Fatalf("齐步第 2 项 = %v（短集合应用末值补齐）", got)
	}
}

func TestBruteRender(t *testing.T) {
	task := &bruteTask{
		names:    []string{"user"},
		payloads: [][]string{{"admin", "a b"}},
		cfg:      conf.HttpBruteData{RequestTemplate: "POST /login HTTP/1.1\nHost: h\n\nusername=§user§"},
	}
	got := task.render([]int32{0})
	if !strings.Contains(got, "username=admin") {
		t.Fatalf("变量未替换: %q", got)
	}
	if !strings.Contains(got, "\r\n") || strings.Contains(got, "\n\n") {
		t.Fatalf("换行未统一为 CRLF: %q", got)
	}

	task.cfg.UrlEncodePayload = true
	if got := task.render([]int32{1}); !strings.Contains(got, "username=a%20b") {
		t.Fatalf("URL 编码未生效: %q", got)
	}
}

func TestUrlEncodePayloadMatchesJS(t *testing.T) {
	// 与 JS encodeURIComponent 对齐的保留集
	cases := map[string]string{
		"admin123":  "admin123",
		"a b":       "a%20b",
		"a/b&c=d":   "a%2Fb%26c%3Dd",
		"-_.!~*'()": "-_.!~*'()",
		"中文":        "%E4%B8%AD%E6%96%87",
		"a+b":       "a%2Bb",
	}
	for in, want := range cases {
		if got := urlEncodePayload(in); got != want {
			t.Fatalf("urlEncodePayload(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestNewBruteTaskValidation(t *testing.T) {
	base := func() *conf.HttpBruteData {
		return &conf.HttpBruteData{
			ID:              "t1",
			RequestTemplate: "POST /login HTTP/1.1\r\nHost: h.test\r\nContent-Length: 11\r\n\r\nusername=§u§",
			Vars:            []conf.HttpBruteVarData{{Name: "u", Format: "lines", Payloads: "admin\nroot"}},
		}
	}

	if _, err := newBruteTask(base(), "node", "gui"); err != nil {
		t.Fatalf("合法参数被拒: %v", err)
	}

	bad := base()
	bad.ID = ""
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("空 ID 应被拒")
	}

	bad = base()
	bad.RequestTemplate = ""
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("空模板应被拒")
	}

	bad = base()
	bad.Vars = nil
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("无变量应被拒")
	}

	bad = base()
	bad.Vars[0].Name = "nope"
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("变量不在模板里应被拒")
	}

	bad = base()
	bad.RequestTemplate = "POST /login HTTP/1.1\r\n\r\nusername=§u§" // 没有 Host
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("缺 Host 应被拒")
	}

	// 组合数超上限
	bad = base()
	bad.MaxResults = 3
	bad.Vars = []conf.HttpBruteVarData{
		{Name: "u", Format: "lines", Payloads: "a\nb"},
		{Name: "p", Format: "lines", Payloads: "1\n2"},
	}
	bad.RequestTemplate = "POST /x HTTP/1.1\r\nHost: h\r\n\r\n§u§§p§"
	if _, err := newBruteTask(bad, "n", "g"); err == nil {
		t.Fatalf("组合超上限应被拒")
	}
}

func TestNewBruteTaskPayloadFormats(t *testing.T) {
	req := &conf.HttpBruteData{
		ID:              "t2",
		RequestTemplate: "GET /?q=§q§ HTTP/1.1\r\nHost: h\r\n\r\n",
		Vars: []conf.HttpBruteVarData{
			{Name: "q", Format: "lines", Payloads: "a\nb\nc"},
		},
	}
	task, err := newBruteTask(req, "n", "g")
	if err != nil {
		t.Fatalf("lines 格式解析失败: %v", err)
	}
	if task.total != 3 || len(task.payloads[0]) != 3 {
		t.Fatalf("lines 载荷解析错误: total=%d payloads=%v", task.total, task.payloads)
	}

	// 含换行的载荷走 json 兜底
	req.Vars[0] = conf.HttpBruteVarData{Name: "q", Format: "json", Payloads: "[\"a\\nb\",\"c\"]"}
	task2, err := newBruteTask(req, "n", "g")
	if err != nil {
		t.Fatalf("json 格式解析失败: %v", err)
	}
	if task2.payloads[0][0] != "a\nb" {
		t.Fatalf("json 载荷解析错误: %q", task2.payloads[0][0])
	}

	// 默认（未填 Format）按 lines 处理
	req.Vars[0] = conf.HttpBruteVarData{Name: "q", Payloads: "x"}
	task3, err := newBruteTask(req, "n", "g")
	if err != nil || task3.total != 1 {
		t.Fatalf("默认格式解析失败: %v", err)
	}
}

func TestBruteTemplateHostAndRedirect(t *testing.T) {
	if h := bruteTemplateHost("GET / HTTP/1.1\r\nHost: example.com:8080\r\n\r\n"); h != "example.com:8080" {
		t.Fatalf("Host 解析错误: %q", h)
	}
	if h := bruteTemplateHost("GET / HTTP/1.1\r\nHost: §h§\r\n\r\n"); h != "§h§" {
		t.Fatalf("带变量的 Host 也应能被识别: %q", h)
	}
	if h := bruteTemplateHost("GET http://abs.test/p HTTP/1.1\r\nHost: abs.test\r\n\r\n"); h != "abs.test" {
		t.Fatalf("绝对 URL 请求行解析错误: %q", h)
	}
	if h := bruteTemplateHost("GET / HTTP/1.1\r\n\r\n"); h != "" {
		t.Fatalf("无 Host 应返回空: %q", h)
	}

	orig := "POST /login HTTP/1.1\r\nHost: h.test\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 11\r\n\r\nusername=ad"
	// 303 → GET、丢 body、Host 换新
	got, ok := buildBruteRedirect(orig, "http://other.test/welcome", 303)
	if !ok {
		t.Fatalf("重定向报文构造失败")
	}
	if !strings.HasPrefix(got, "GET /welcome HTTP/1.1\r\n") {
		t.Fatalf("303 应降级为 GET 且换路径: %q", got)
	}
	if !strings.Contains(got, "Host: other.test\r\n") {
		t.Fatalf("Host 未替换: %q", got)
	}
	if strings.Contains(strings.ToLower(got), "content-length") || strings.Contains(got, "username=ad") {
		t.Fatalf("降级 GET 应丢弃 body 与 Content-Length: %q", got)
	}

	// 307 → 保留方法与 body
	got2, _ := buildBruteRedirect(orig, "/next", 307)
	if !strings.HasPrefix(got2, "POST /next HTTP/1.1\r\n") {
		t.Fatalf("307 应保留方法: %q", got2)
	}
	if !strings.Contains(got2, "username=ad") || !strings.Contains(got2, "Host: h.test") {
		t.Fatalf("307 应保留 body 与原 Host: %q", got2)
	}
}

func TestBruteRetryConditions(t *testing.T) {
	if !bruteStatusNeedsRetry(500, "500|502") || bruteStatusNeedsRetry(503, "500|502") {
		t.Fatalf("状态码重试条件判定错误")
	}
	if !bruteStatusNeedsRetry(404, "4xx") || bruteStatusNeedsRetry(200, "4xx") {
		t.Fatalf("4xx 区间判定错误")
	}
	if bruteStatusNeedsRetry(500, "") {
		t.Fatalf("空列表不应命中")
	}
	if !bruteBodyNeedsRetry("please retry later", "retry|nope") || bruteBodyNeedsRetry("ok", "retry") {
		t.Fatalf("响应字符重试条件判定错误")
	}
}

func TestBruteMatchKeywords(t *testing.T) {
	// 下标口径：**过滤后**的关键字列表（空行与 # 注释行不计入），
	// GUI 侧用同一口径（splitKeywordLines）把下标映射回关键字文本
	kws := "success\n#注释\nadmin"
	hits := bruteMatchKeywords("login success for admin", kws, false, false)
	if len(hits) != 2 || hits[0] != 0 || hits[1] != 1 {
		t.Fatalf("关键字命中下标错误: %v", hits)
	}
	if hits := bruteMatchKeywords("nothing", kws, false, false); len(hits) != 0 {
		t.Fatalf("未命中不应返回下标: %v", hits)
	}
	// 正则
	if hits := bruteMatchKeywords("id=12345", `id=\d+`, true, false); len(hits) != 1 {
		t.Fatalf("正则命中失败: %v", hits)
	}
	// 非法正则回退字面量
	if hits := bruteMatchKeywords("a[b", "[", true, false); len(hits) != 1 {
		t.Fatalf("非法正则应回退字面量: %v", hits)
	}
	// 忽略大小写（3.503）：文本与正则都生效，且默认区分大小写
	if hits := bruteMatchKeywords("Login OK", "login", false, true); len(hits) != 1 {
		t.Fatalf("忽略大小写文本匹配失败: %v", hits)
	}
	if hits := bruteMatchKeywords("Login OK", "login", false, false); len(hits) != 0 {
		t.Fatalf("默认应区分大小写: %v", hits)
	}
	if hits := bruteMatchKeywords("Login OK", "^login", true, true); len(hits) != 1 {
		t.Fatalf("忽略大小写正则失败: %v", hits)
	}
}

// TestBruteMatchKeywordItems 每关键字一行独立选项（3.519）：Enabled 占下标但跳过、
// 每行各自的 UseRegex/ExcludeHeaders/CaseInsensitive（与 GUI matchKeywordItems 同口径）。
func TestBruteMatchKeywordItems(t *testing.T) {
	whole := "HTTP/1.1 200 OK\r\nServer: nginx\r\n\r\nlogin success for admin"
	body := "login success for admin"
	items := []conf.HttpBruteKeywordData{
		{Text: "success", Enabled: true},
		{Text: "disabled-keyword", Enabled: false},            //占下标 1 但不参与
		{Text: "admin", Enabled: true, ExcludeHeaders: true},  //只在 body 找
		{Text: "Server: nginx", Enabled: true},                //协议头内容：排除协议头=false 才命中
		{Text: "LOGIN", Enabled: true, CaseInsensitive: true}, //忽略大小写文本
		{Text: `for\s+\w+`, Enabled: true, UseRegex: true},    //行内正则
		{Text: "nginx", Enabled: true, ExcludeHeaders: true},  //协议头内容：排除协议头=true 不命中
	}
	hits := bruteMatchKeywordItems(whole, body, items)
	//期望命中下标：0(success) 2(admin) 3(Server: nginx) 4(LOGIN 忽略大小写) 5(for admin 正则)；1 跳过；6 不命中
	want := []int32{0, 2, 3, 4, 5}
	if len(hits) != len(want) {
		t.Fatalf("逐行选项命中下标错误: %v", hits)
	}
	for i := range want {
		if hits[i] != want[i] {
			t.Fatalf("逐行选项命中下标错误: %v, 期望 %v", hits, want)
		}
	}
}

func TestBruteLocationAndFlags(t *testing.T) {
	if loc := bruteLocationOf("Server: nginx\r\nLocation: /login\r\n"); loc != "/login" {
		t.Fatalf("Location 解析错误: %q", loc)
	}
	if loc := bruteLocationOf("Server: nginx\r\n"); loc != "" {
		t.Fatalf("无 Location 应返回空: %q", loc)
	}
	if !bruteIsRedirect(302) || bruteIsRedirect(200) {
		t.Fatalf("重定向状态码判定错误")
	}
}

func TestBruteQuickHashStable(t *testing.T) {
	if BruteQuickHash("abc") != BruteQuickHash("abc") {
		t.Fatalf("同内容哈希应一致")
	}
	if BruteQuickHash("abc") == BruteQuickHash("abd") {
		t.Fatalf("不同内容哈希不应一致")
	}
}

// TestBrutePatchWireFormat 钉住补丁文本的**线格式**（与 GUI bruteDiff.ts 逐字镜像）。
// 这条用例同时是「跨语言格式契约」：GUI 侧 renderResponse 就是按这个格式还原响应报文的
// （已实测：Go 生成的补丁交给 GUI 的 applyPatchText，还原结果逐字节一致）。
func TestBrutePatchWireFormat(t *testing.T) {
	ops := []BruteDiffOp{
		{Kind: 'k', Count: 1}, {Kind: 'd', Count: 1}, {Kind: 'a', Count: 1},
		{Kind: 'k', Count: 8}, {Kind: 'd', Count: 1}, {Kind: 'a', Count: 1},
		{Kind: 'k', Count: 42},
	}
	cr := string([]byte{13})
	lf := string([]byte{10})
	rs := string([]byte{0x1e})

	// 注意：真实路径里行是「按换行符切 CRLF 文本」得到的，除最后一行外都带尾随 CR。
	// 这里同样给第 2 行补上 cr，否则期望值会与实际输入不符。
	next := []string{"HTTP/1.1 200 OK", "Server: apache" + cr, "Content-Length: 999"}
	for i := 0; i < 50; i++ {
		next = append(next, "<div>row-"+string(rune('0'+i%10))+"</div>")
	}
	next[10] = "<div>row-7-XX</div>" + cr

	got := EncodeBrutePatch(ops, next)
	want := "k1;d1;a1;k8;d1;a1;k42" + rs + "Server: apache" + cr + lf + "<div>row-7-XX</div>" + cr
	if got != want {
		t.Fatalf("补丁线格式变了（GUI 侧会还原不出来）\n got=%q\nwant=%q", got, want)
	}

	// 解码回读：操作序列与新增行都要一模一样
	back, added := DecodeBrutePatch(got)
	if len(back) != len(ops) {
		t.Fatalf("操作数不一致: %v", back)
	}
	for i := range ops {
		if back[i] != ops[i] {
			t.Fatalf("第 %d 个操作不一致: %v != %v", i, back[i], ops[i])
		}
	}
	if len(added) != 2 || added[0] != "Server: apache"+cr {
		t.Fatalf("新增行解码不一致: %q", added)
	}
	// 空补丁 = 与基线完全一致（GUI 侧按空串判定，存的是"引用基线"）
	if p := EncodeBrutePatch(nil, nil); p != "" {
		t.Fatalf("空操作应编码为空串，得到 %q", p)
	}
}

// 负载均衡重试的**下限**（2026-10-05 在线联调修复）：
// 「网络错误重试次数」默认 0，若负载均衡（命中状态码/响应字符）直接共用该预算，
// 就成了"配了 500 就重试却一次也不重试"——功能从界面上看像坏的。
func TestBruteBalanceRetryLimit(t *testing.T) {
	cases := map[int]int{-1: 1, 0: 1, 1: 1, 2: 2, 10: 10}
	for in, want := range cases {
		if got := bruteBalanceRetryLimit(in); got != want {
			t.Fatalf("bruteBalanceRetryLimit(%d) = %d，期望 %d", in, got, want)
		}
	}
}

// TestBruteMatchKeywordTarget 匹配域（2026-10-30 压测并入爆破列表）：Target='status' 只在
// 状态行找、'headers' 只在协议头区找（含状态行）、”/缺省 = 响应体旧口径不变
// （与 GUI 侧 keywordHaystackOf(bruteTemplate.ts) 同口径）。
func TestBruteMatchKeywordTarget(t *testing.T) {
	whole := "HTTP/1.1 403 Forbidden\r\nServer: Secret-Edge\r\nX-Err: DENIED\r\n\r\nwelcome to body"
	body := "welcome to body"
	mk := func(text, target string) conf.HttpBruteKeywordData {
		return conf.HttpBruteKeywordData{Text: text, Enabled: true, Target: target}
	}
	// status 域：状态行里的 403 命中；协议头里的 DENIED / body 里的 welcome 不命中
	if hits := bruteMatchKeywordItems(whole, body, []conf.HttpBruteKeywordData{mk("403", "status")}); len(hits) != 1 || hits[0] != 0 {
		t.Fatalf("status 域应命中状态行: %v", hits)
	}
	if hits := bruteMatchKeywordItems(whole, body, []conf.HttpBruteKeywordData{mk("DENIED", "status"), mk("welcome", "status")}); len(hits) != 0 {
		t.Fatalf("status 域不应命中协议头/响应体: %v", hits)
	}
	// headers 域：协议头区（含状态行）命中；响应体不命中
	if hits := bruteMatchKeywordItems(whole, body, []conf.HttpBruteKeywordData{mk("Secret-Edge", "headers"), mk("403", "headers")}); len(hits) != 2 {
		t.Fatalf("headers 域应命中协议头区: %v", hits)
	}
	if hits := bruteMatchKeywordItems(whole, body, []conf.HttpBruteKeywordData{mk("welcome", "headers")}); len(hits) != 0 {
		t.Fatalf("headers 域不应命中响应体: %v", hits)
	}
	// ''/缺省：旧口径不变
	if hits := bruteMatchKeywordItems(whole, body, []conf.HttpBruteKeywordData{mk("welcome", ""), {Text: "welcome", Enabled: true}}); len(hits) != 2 {
		t.Fatalf("缺省域应保持旧口径: %v", hits)
	}
}

// 2026-12-29：自动计算 Content-Length（载荷替换后按实际 body 长度重算）
func TestFixBruteContentLength(t *testing.T) {
	// body 6 字节，CL 写错成 99 → 重算为 6
	in := "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 99\r\nX: y\r\n\r\nHELLO!"
	got := fixBruteContentLength(in)
	want := "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 6\r\nX: y\r\n\r\nHELLO!"
	if got != want {
		t.Fatalf("重算失败: got %q", got)
	}
	// CL 已正确 → 原样返回
	ok := "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 6\r\n\r\nHELLO!"
	if got := fixBruteContentLength(ok); got != ok {
		t.Fatalf("已正确时不得改动: %q", got)
	}
	// 无 Content-Length 头 → 原样
	noCL := "GET / HTTP/1.1\r\nHost: a\r\n\r\n"
	if got := fixBruteContentLength(noCL); got != noCL {
		t.Fatalf("无 CL 头不得改动: %q", got)
	}
	// 无头块结束符 → 原样
	noSep := "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 99"
	if got := fixBruteContentLength(noSep); got != noSep {
		t.Fatalf("无头块结束符不得改动: %q", got)
	}
	// 大小写 + 前导空白 + 载荷替换后长度变化（§变量§ 被替换成更长/更短的值）
	tpl := tpl_CLTE_ForCLTest()
	got2 := fixBruteContentLength(tpl)
	// body = "0\r\n\r\nGET /x HTTP/1.1\r\nHost: a\r\n\r\n" 长度
	body := "0\r\n\r\nGET /x HTTP/1.1\r\nHost: a\r\n\r\n"
	want2 := "POST / HTTP/1.1\r\nHost: a\r\n  content-length:   " + itoa(len(body)) + "\r\nTransfer-Encoding: chunked\r\n\r\n" + body
	if got2 != want2 {
		t.Fatalf("大小写/前导空白场景不符:\ngot  %q\nwant %q", got2, want2)
	}
}

func tpl_CLTE_ForCLTest() string {
	body := "0\r\n\r\nGET /x HTTP/1.1\r\nHost: a\r\n\r\n"
	return "POST / HTTP/1.1\r\nHost: a\r\n  content-length:   5\r\nTransfer-Encoding: chunked\r\n\r\n" + body
}
