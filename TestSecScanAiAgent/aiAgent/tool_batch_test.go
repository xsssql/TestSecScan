package aiAgent

// tool_batch_test.go 批量请求工具（batch_request）护栏（2026-09-17）
//
// 用户诉求："增加一个批量请求 Payload 工具：AI 生成基准模版请求 → 替换(正则或文本)基准请求包 →
// 每次请求前用基准模版替换为指定 Payload → 请求完成后在批量请求里查找关键字(正则或文本) →
// 找到则返回「替换后的请求体(实际真实发起的请求)」和「实际返回的数据包」"，
// 并要求"更新提示词告诉 AI 如果需要多次不同 payload 请求建议使用这个工具"。
//
// 本文件覆盖：模板解析 / 替换语义 / 匹配语义 / 入参护栏（都要在**发出任何请求之前**报错）/
// 工具是否真的注册且不被技能白名单裁掉 / 提示词是否真的写了这条建议。

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

func TestParseBurpRawRequest(t *testing.T) {
	raw := "POST /api/login HTTP/1.1\r\nHost: target.com\r\nContent-Type: application/json\r\n\r\n{\"u\":\"{{PAYLOAD}}\"}"
	tpl, err := parseBurpRawRequest(raw, "")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if tpl.Method != "POST" {
		t.Fatalf("方法解析错: %s", tpl.Method)
	}
	if tpl.URL != "http://target.com/api/login" {
		t.Fatalf("URL 应由 Host + 路径拼出: %s", tpl.URL)
	}
	if !strings.Contains(tpl.Headers, "Content-Type: application/json") || !strings.Contains(strings.ToLower(tpl.Headers), "user-agent") {
		t.Fatalf("协议头应保留原文并补 UA: %q", tpl.Headers)
	}
	if tpl.Body != `{"u":"{{PAYLOAD}}"}` {
		t.Fatalf("body 解析错: %q", tpl.Body)
	}
	if !strings.Contains(tpl.Raw, "POST /api/login HTTP/1.1") {
		t.Fatalf("Raw 应保留原始请求行（回传「实际发出的请求」用）: %q", tpl.Raw)
	}

	// https 判定：Host 带 443 端口
	if got, err := parseBurpRawRequest("GET / HTTP/1.1\nHost: t.com:443\n\n", ""); err != nil || !strings.HasPrefix(got.URL, "https://") {
		t.Fatalf("Host 带 443 应判为 https: %v %v", got.URL, err)
	}
	// https 判定：X-Forwarded-Proto
	if got, _ := parseBurpRawRequest("GET / HTTP/1.1\nHost: t.com\nX-Forwarded-Proto: https\n\n", ""); !strings.HasPrefix(got.URL, "https://") {
		t.Fatalf("X-Forwarded-Proto: https 应判为 https: %v", got.URL)
	}
	// 绝对形式 URL
	if got, _ := parseBurpRawRequest("GET https://t.com/x HTTP/1.1\nHost: t.com\n\n", ""); got.URL != "https://t.com/x" {
		t.Fatalf("绝对形式 URL 应原样保留: %v", got.URL)
	}
	// 缺 Host → 明确报错（不能猜一个主机去发请求）
	if _, err := parseBurpRawRequest("GET /x HTTP/1.1\n\n", ""); err == nil {
		t.Fatal("缺 Host 必须报错")
	}
}

func TestApplyBatchPayload(t *testing.T) {
	raw := "GET /item.php?id={{PAYLOAD}} HTTP/1.1\nHost: t.com\n\n"
	tpl, _ := parseBurpRawRequest(raw, "")

	// text 替换（默认 all）：URL/正文都要跟着变，回传的"实际请求"也应是替换后的原文
	got, err := applyBatchPayload(tpl, "1'-- -", "{{PAYLOAD}}", "text", nil, "all")
	if err != nil {
		t.Fatalf("替换失败: %v", err)
	}
	// URL 里的空格必须编码后发送（否则底层 HTTP 客户端直接拒收整条请求）；
	// 回传的「实际发出的请求」必须与实际一致（含 %20）
	if !strings.Contains(got.URL, "id=1'--%20-") {
		t.Fatalf("URL 未替换/未编码: %s", got.URL)
	}
	if !strings.Contains(got.rawText(), "id=1'--%20-") {
		t.Fatalf("实际发出的请求原文应与实际发送一致: %q", got.rawText())
	}
	// `#` 是 SQL 注入最常见注释符：不编码会被当 fragment 截断 →
	// 发出去的 payload 与回传的请求不一致（静默错发，比报错更危险）
	gotHash, _ := applyBatchPayload(tpl, "1'#", "{{PAYLOAD}}", "text", nil, "all")
	if strings.Contains(gotHash.URL, "'#") || !strings.Contains(gotHash.URL, "%23") {
		t.Fatalf("URL 里的 # 必须编码为 %%23，实际 %s", gotHash.URL)
	}

	// regex 替换（带分组引用场景：把整个参数值换掉）
	tpl2, _ := parseBurpRawRequest("GET /d?file=test.txt HTTP/1.1\nHost: t.com\n\n", "")
	re := mustRe(t, `file=[^& ]*`)
	got2, err := applyBatchPayload(tpl2, "file=../../../../etc/passwd", `file=[^& ]*`, "regex", re, "all")
	if err != nil {
		t.Fatalf("正则替换失败: %v", err)
	}
	if !strings.Contains(got2.URL, "file=../../../../etc/passwd") {
		t.Fatalf("正则替换未生效: %s", got2.URL)
	}
	// 原始模板不得被改写（每一条都要从模板重新替换）
	if strings.Contains(tpl2.URL, "etc/passwd") {
		t.Fatal("替换改写了模板本身")
	}

	// replace_in=body：只动 body
	tpl3 := batchTemplate{Method: "POST", URL: "http://t.com/x", Headers: "Host: t.com", Body: "a={{PAYLOAD}}", Raw: "POST /x HTTP/1.1\nHost: t.com\n\na={{PAYLOAD}}"}
	got3, err := applyBatchPayload(tpl3, "PAY", "{{PAYLOAD}}", "text", nil, "body")
	if err != nil || got3.Body != "a=PAY" {
		t.Fatalf("body 替换失败: %+v %v", got3, err)
	}

	// payload 里塞进换行/新请求行：不得把请求改发到别的 Host（换行会被编码，主机仍是模板里的 Host）
	bad, _ := applyBatchPayload(tpl, "1'\n\nGET /evil HTTP/1.1\nHost: evil.com", "{{PAYLOAD}}", "text", nil, "all")
	if h := requestHost(bad.URL); h != "t.com" {
		t.Fatalf("payload 不得改变目标主机（白名单之外的主机会被静默发走）: %s", bad.URL)
	}
	if strings.Contains(bad.URL, "\n") {
		t.Fatalf("URL 里不得残留换行: %q", bad.URL)
	}

	// 非法 replace_in
	if _, err := applyBatchPayload(tpl, "x", "{{PAYLOAD}}", "text", nil, "cookie"); err == nil {
		t.Fatal("非法 replace_in 应报错")
	}
}

func TestDetectPlaceholder(t *testing.T) {
	for _, m := range []string{"{{PAYLOAD}}", "FUZZ"} {
		tpl := batchTemplate{Raw: "GET /x?a=" + m + " HTTP/1.1\n"}
		if got := detectPlaceholder(tpl); got != m {
			t.Fatalf("占位标记识别失败: 期望 %s 实际 %q", m, got)
		}
	}
	if got := detectPlaceholder(batchTemplate{Raw: "GET /x HTTP/1.1\n"}); got != "" {
		t.Fatalf("无占位标记应返回空: %q", got)
	}
}

func TestMatchBatchResponse(t *testing.T) {
	raw := "HTTP 200 OK\nServer: nginx\n\n<html>You have an error in your SQL syntax; check the manual</html>"
	// text（忽略大小写），返回响应原文里的实际片段（用于高亮）
	hits := matchBatchResponse(raw, batchMatchRule{Mode: "text", Patterns: []string{"sql syntax", "not-exist"}})
	if len(hits) != 1 || !strings.Contains(strings.ToLower(hits[0]), "sql syntax") {
		t.Fatalf("文本匹配失败: %v", hits)
	}
	// 协议头也能命中（状态行/协议头/响应体是同一个匹配面）
	if hits := matchBatchResponse(raw, batchMatchRule{Mode: "text", Patterns: []string{"nginx"}}); len(hits) != 1 {
		t.Fatalf("响应头应可命中: %v", hits)
	}
	// regex
	if hits := matchBatchResponse(raw, batchMatchRule{Mode: "regex", Patterns: []string{`error in your \w+ syntax`}}); len(hits) != 1 {
		t.Fatalf("正则匹配失败: %v", hits)
	}
	// 去重：同一命中只回一条
	if hits := matchBatchResponse("aaa", batchMatchRule{Mode: "text", Patterns: []string{"a", "a"}}); len(hits) != 1 {
		t.Fatalf("重复模式应去重: %v", hits)
	}
	if hits := matchBatchResponse(raw, batchMatchRule{Mode: "text", Patterns: []string{}}); len(hits) != 0 {
		t.Fatalf("无模式应返回空: %v", hits)
	}
}

func TestParseBatchMatchRule(t *testing.T) {
	if _, err := parseBatchMatchRule(map[string]any{}); err == nil {
		t.Fatal("缺少 match_patterns 必须报错（否则等于把全部响应回传，失去工具意义）")
	}
	if _, err := parseBatchMatchRule(map[string]any{"match_patterns": []any{"a"}, "match_mode": "bad"}); err == nil {
		t.Fatal("非法 match_mode 应报错")
	}
	if _, err := parseBatchMatchRule(map[string]any{"match_patterns": []any{"("}, "match_mode": "regex"}); err == nil {
		t.Fatal("非法正则应在发请求前报错")
	}
	rule, err := parseBatchMatchRule(map[string]any{"match_pattern": "single"})
	if err != nil || len(rule.Patterns) != 1 || rule.Mode != "text" {
		t.Fatalf("单值写法应兼容且默认 text: %+v %v", rule, err)
	}
}

// TestExecuteBatchRequestGuards 入参护栏：全部必须在**发出任何请求之前**返回错误
func TestExecuteBatchRequestGuards(t *testing.T) {
	s := &Session{}
	s.Task.TargetScope = []string{"target.com"}
	base := map[string]any{
		"url":            "http://target.com/x?a=1",
		"payloads":       []any{"1", "2", "3"},
		"match_patterns": []any{"error"},
	}

	// ① payloads 为空
	args := copyArgs(base)
	delete(args, "payloads")
	if r := executeBatchRequest(t.Context(), args, s); r.Success {
		t.Fatal("payloads 为空应报错")
	}
	// ② payloads 超上限（200）
	args = copyArgs(base)
	big := make([]any, batchMaxPayloads+1)
	for i := range big {
		big[i] = "p"
	}
	args["payloads"] = big
	if r := executeBatchRequest(t.Context(), args, s); r.Success || !strings.Contains(r.Output, "上限") {
		t.Fatalf("超上限应拒绝并说明上限: %s", r.Output)
	}
	// ③ 缺少匹配规则（否则等于回传全部响应）
	args = copyArgs(base)
	delete(args, "match_patterns")
	if r := executeBatchRequest(t.Context(), args, s); r.Success {
		t.Fatal("缺少 match_patterns 应报错")
	}
	// ④ 无占位标记且未指定 replace_pattern
	args = copyArgs(base)
	if r := executeBatchRequest(t.Context(), args, s); r.Success || !strings.Contains(r.Output, "占位") {
		t.Fatalf("无替换规则应提示加占位标记: %s", r.Output)
	}
	// ⑤ 白名单外的 URL 必须被拦（不发出请求）
	args = copyArgs(base)
	args["url"] = "http://evil.com/x?a={{PAYLOAD}}"
	args["replace_pattern"] = "{{PAYLOAD}}"
	if r := executeBatchRequest(t.Context(), args, s); r.Success {
		t.Fatal("白名单外目标应被拦截")
	}
}

// TestBatchRequestRegisteredAndKept 工具必须注册、并在技能白名单裁剪后仍然存在
// （内置技能库的工具绑定里没有 batch_request，不强制保留就会被裁掉 → 模型看不到）
func TestBatchRequestRegisteredAndKept(t *testing.T) {
	var found *Tool
	for _, tl := range buildToolRegistry() {
		if tl.Name == "batch_request" {
			found = tl
		}
	}
	if found == nil {
		t.Fatal("工具表里没有 batch_request")
	}
	if found.Execute == nil || found.Danger {
		t.Fatal("batch_request 应可执行且非危险级（只发 HTTP 请求，白名单已逐条校验）")
	}
	for _, kw := range []string{"payloads", "match_patterns", "raw_request", "replace_pattern", "{{PAYLOAD}}", "批量"} {
		if !strings.Contains(found.Description, kw) {
			t.Fatalf("工具描述缺少关键词 %q（模型据此才能用对）", kw)
		}
	}
	// 白名单裁剪：只给 http_request 的窄技能，batch_request 仍必须在
	kept := filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"})
	names := map[string]bool{}
	for _, tl := range kept {
		names[tl.Name] = true
	}
	if !names["batch_request"] {
		t.Fatal("batch_request 被技能白名单裁掉了 —— 内置技能库不含该工具名，必须强制保留")
	}
}

// TestPromptMentionsBatchRequest 提示词必须建议"需要多次不同 payload 请求时用这个工具"
func TestPromptMentionsBatchRequest(t *testing.T) {
	for _, task := range []conf.AiPentestTask{
		{TargetScope: []string{"a.com"}},
		{TargetScope: []string{"a.com"}, TaskLevel: true},
	} {
		msg := buildSystemMessage(task).Content
		if !strings.Contains(msg, "batch_request") {
			t.Fatalf("系统提示词未提到 batch_request（TaskLevel=%v）", task.TaskLevel)
		}
		if !strings.Contains(msg, "多个不同 payload") && !strings.Contains(msg, "多个") {
			t.Fatal("提示词未说明「何时该用」（多次不同 payload 请求时）")
		}
	}
}

func mustRe(t *testing.T, pattern string) *regexp.Regexp {
	t.Helper()
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatalf("正则编译失败: %v", err)
	}
	return re
}

// ───────────────── 2026-09-20 扩展：越界 panic / 多变量 / 耗时判据 ─────────────────

// TestMatchBatchResponseInvalidUTF8NoPanic 响应含**非法 UTF-8** 时不得 panic。
//
// 真实事故（2026-09-20 用户实测）：中文 PHP 站点（Windows + Apache + PHP）的响应体是 GBK 字节，
// 旧实现用 `strings.Index(strings.ToLower(raw), p)` 的下标去切 `raw`；`ToLower` 把每个非法字节
// 换成 U+FFFD（3 字节）→ lower 比 raw **更长** → 切片越界 panic，`batch_request` 只回一句
// 「工具执行异常: panic 已捕获」，模型于是放弃该工具、退回几十次单发 http_request。
func TestMatchBatchResponseInvalidUTF8NoPanic(t *testing.T) {
	// GBK 的「中文测试」= 8 个非法 UTF-8 字节：ToLower 后会膨胀到 20 字节
	gbk := string([]byte{0xD6, 0xD0, 0xCE, 0xC4, 0xB2, 0xE2, 0xCA, 0xD4})
	if len(strings.ToLower(gbk)) <= len(gbk) {
		t.Fatalf("前置条件不成立：本例要求 ToLower 使长度膨胀（%d→%d）",
			len(gbk), len(strings.ToLower(gbk)))
	}
	raw := gbk + " admin login ok"

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("含非法 UTF-8 的响应让 matchBatchResponse panic: %v", r)
		}
	}()
	hits := matchBatchResponse(raw, batchMatchRule{Mode: "text", Patterns: []string{"admin", "ADMIN"}})
	if len(hits) != 1 {
		t.Fatalf("非法 UTF-8 响应仍应能正常匹配（忽略大小写），实际 %v", hits)
	}
	if hits[0] != "admin" {
		t.Fatalf("命中的片段应是响应原文里的实际字节（不能是 lower 后的副本）: %q", hits[0])
	}
	// 命中片段必须能安全截取/拼接（若下标来自 lower，会切出损坏字节）
	if !strings.Contains(raw, hits[0]) {
		t.Fatalf("命中片段必须取自响应原文: %q", hits[0])
	}
}

// TestBatchRequestInvalidUTF8ResponseEndToEnd 端到端：非 UTF-8 响应不得让工具失败。
func TestBatchRequestInvalidUTF8ResponseEndToEnd(t *testing.T) {
	gbkBody := append([]byte{0xD6, 0xD0, 0xCE, 0xC4}, []byte(" administrator")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(gbkBody)
	}))
	defer srv.Close()

	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"127.0.0.1"}}}
	res := executeBatchRequest(t.Context(), map[string]any{
		"url":            srv.URL + "/x?a={$v}",
		"variables":      map[string]any{"v": []any{"1"}},
		"match_patterns": []any{"administrator"},
	}, s)
	if !res.Success {
		t.Fatalf("非 UTF-8 响应不应让工具失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "命中") {
		t.Fatalf("应报到 1 条命中: %s", res.Output)
	}
}

// TestDetectTemplateVars 模板变量识别：{$名} 主推、${名} 容错；按首次出现顺序去重
func TestDetectTemplateVars(t *testing.T) {
	tpl := batchTemplate{
		URL:     "http://t.com/x?a={$id}&b={$user}",
		Headers: "X-Token: {$tok}",
		Body:    "pwd=${pwd}&again={$id}",
		Raw:     "GET /x HTTP/1.1\n",
	}
	got := detectTemplateVars(tpl)
	want := []string{"id", "user", "tok", "pwd"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("变量识别/顺序错: got %v want %v", got, want)
	}
	if vars := detectTemplateVars(batchTemplate{URL: "http://t.com/x?a=1"}); len(vars) != 0 {
		t.Fatalf("无变量应返回空: %v", vars)
	}
}

// TestApplyBatchVars URL/协议头/Body 三处都要替换；URL 里的空格要编码；回传原文与实际一致
func TestApplyBatchVars(t *testing.T) {
	tpl := batchTemplate{
		Method: "POST", URL: "http://t.com/x?id={$id}",
		Headers: "Host: t.com\nX-Token: {$tok}", Body: "pwd={$pwd}",
	}
	out := applyBatchVars(tpl, map[string]string{"id": "1 2", "tok": "abc", "pwd": "123"})
	if !strings.Contains(out.URL, "id=1%202") {
		t.Fatalf("URL 变量未替换/未编码: %s", out.URL)
	}
	if !strings.Contains(out.Headers, "X-Token: abc") {
		t.Fatalf("协议头变量未替换: %q", out.Headers)
	}
	if out.Body != "pwd=123" {
		t.Fatalf("Body 变量未替换: %q", out.Body)
	}
	// 回传的"实际发出的请求"必须与实际发送的字段一致（否则模型复现会对不上）
	if !strings.Contains(out.rawText(), "id=1%202") || !strings.Contains(out.rawText(), "X-Token: abc") {
		t.Fatalf("实际请求原文应与最终字段一致: %q", out.rawText())
	}
	// 模板本身不得被改写（每条都要从模板重新替换）
	if strings.Contains(tpl.URL, "abc") || tpl.Body != "pwd={$pwd}" {
		t.Fatal("替换改写了模板本身")
	}
	// 取值里含 `$1`/`%s` 这类字符时不得被当成分组引用或格式符
	weird := applyBatchVars(tpl, map[string]string{"id": "$1%s", "tok": "$2", "pwd": "%d"})
	if !strings.Contains(weird.URL, "%241%s") && !strings.Contains(weird.URL, "$1%s") {
		t.Fatalf("含 $ 的取值应原样落入: %s", weird.URL)
	}
	if weird.Body != "pwd=%d" {
		t.Fatalf("含 %% 的取值应原样落入: %q", weird.Body)
	}
}

// TestBuildBatchCombosZip 一对一：admin↔123、root↔456（**不能**被排序打乱）
func TestBuildBatchCombosZip(t *testing.T) {
	specs := []batchVarSpec{
		{Name: "user", Values: []string{"admin", "root"}},
		{Name: "pwd", Values: []string{"123", "456"}},
	}
	combos, err := buildBatchCombos(specs, "zip", batchMaxPayloads)
	if err != nil {
		t.Fatalf("zip 组合失败: %v", err)
	}
	want := []string{"user=admin pwd=123", "user=root pwd=456"}
	if len(combos) != 2 {
		t.Fatalf("zip 应产生 2 组: %v", combos)
	}
	for i, c := range combos {
		got := "user=" + c["user"] + " pwd=" + c["pwd"]
		if got != want[i] {
			t.Fatalf("zip 第 %d 组配对错: got %s want %s", i+1, got, want[i])
		}
	}
}

// TestBuildBatchCombosCross 交叉：2×2=4 组，含四种组合
func TestBuildBatchCombosCross(t *testing.T) {
	specs := []batchVarSpec{
		{Name: "user", Values: []string{"admin", "root"}},
		{Name: "pwd", Values: []string{"123", "456"}},
	}
	combos, err := buildBatchCombos(specs, "cross", batchMaxPayloads)
	if err != nil {
		t.Fatalf("cross 组合失败: %v", err)
	}
	if len(combos) != 4 {
		t.Fatalf("cross 应产生 4 组: %v", combos)
	}
	seen := map[string]bool{}
	for _, c := range combos {
		seen[c["user"]+"|"+c["pwd"]] = true
	}
	for _, want := range []string{"admin|123", "admin|456", "root|123", "root|456"} {
		if !seen[want] {
			t.Fatalf("cross 缺少组合 %s（实际 %v）", want, seen)
		}
	}
}

// TestBuildBatchCombosLimit cross 超过上限要拒绝并说明；zip 个数不一致要拒绝
func TestBuildBatchCombosLimit(t *testing.T) {
	specs := []batchVarSpec{
		{Name: "a", Values: []string{"1", "2", "3"}},
		{Name: "b", Values: []string{"1", "2", "3"}},
	}
	if _, err := buildBatchCombos(specs, "cross", 5); err == nil {
		t.Fatal("cross 超上限应报错")
	}
	if _, err := buildBatchCombos(specs, "zip", batchMaxPayloads); err != nil {
		t.Fatalf("3×3 的 zip 是合法的（各变量个数一致）: %v", err)
	}
	// 个数不一致要由 buildVariablePlan 拒绝（组合层按 specs[0] 个数取，不做校验）
	if _, err := buildVariablePlan(map[string]any{}, batchTemplate{URL: "http://t.com/?a={$a}&b={$b}"},
		map[string][]string{"a": {"1", "2"}, "b": {"1"}}); err == nil {
		t.Fatal("zip 各变量取值个数不一致应报错")
	}
}

// TestBuildVariablePlanMismatch 模板变量与 variables 必须一一对应（多/少都要拒绝）
func TestBuildVariablePlanMismatch(t *testing.T) {
	tpl := batchTemplate{URL: "http://t.com/?a={$a}&b={$b}"}
	// 模板有 a/b，只给了 a → 拒绝（否则 b 会原样 `{$b}` 发出去，扫描结果没有意义）
	if _, err := buildVariablePlan(map[string]any{}, tpl, map[string][]string{"a": {"1"}}); err == nil {
		t.Fatal("variables 少于模板变量应报错")
	}
	// 模板有 a/b，给了 a/b/c → 拒绝（c 不会被替换，属 AI 写错名字）
	if _, err := buildVariablePlan(map[string]any{}, tpl,
		map[string][]string{"a": {"1"}, "b": {"2"}, "c": {"3"}}); err == nil {
		t.Fatal("variables 多于模板变量应报错")
	}
	// 一一对应 → 通过
	if _, err := buildVariablePlan(map[string]any{}, tpl,
		map[string][]string{"a": {"1"}, "b": {"2"}}); err != nil {
		t.Fatalf("一一对应应通过: %v", err)
	}
}

// TestBatchPlanVariablePreferred over variables 与 payloads 同时给时以 variables 为准
func TestBatchPlanVariablePreferred(t *testing.T) {
	tpl := batchTemplate{URL: "http://t.com/?a={$a}"}
	plan, err := buildBatchPlan(map[string]any{
		"variables": map[string]any{"a": []any{"1", "2"}},
		"payloads":  []any{"x"},
	}, tpl)
	if err != nil {
		t.Fatalf("构建计划失败: %v", err)
	}
	if plan.Kind != "variable" || len(plan.Jobs) != 2 {
		t.Fatalf("应走变量模式且 2 组: kind=%s jobs=%d", plan.Kind, len(plan.Jobs))
	}
}

// TestBatchPlanVarInPayloadModeError 模板里是 {$名} 却只给 payloads 时，报错要**点出变量名**
// （否则模型只看到"没有占位标记"，会反复换 payload 而想不到改用 variables）
func TestBatchPlanVarInPayloadModeError(t *testing.T) {
	tpl := batchTemplate{URL: "http://t.com/?a={$uid}", Raw: "GET /?a={$uid} HTTP/1.1\n"}
	_, err := buildBatchPlan(map[string]any{"payloads": []any{"1"}}, tpl)
	if err == nil {
		t.Fatal("模板含 {$名} 而只给 payloads 应报错")
	}
	if !strings.Contains(err.Error(), "uid") || !strings.Contains(err.Error(), "variables") {
		t.Fatalf("报错应点出变量名并指向 variables: %v", err)
	}
}

// TestParseBatchMatchRuleTimeThreshold 耗时判据：单独用可过；两者都不给要拒绝
func TestParseBatchMatchRuleTimeThreshold(t *testing.T) {
	rule, err := parseBatchMatchRule(map[string]any{"time_threshold_ms": float64(3000)})
	if err != nil {
		t.Fatalf("只给耗时阈值应通过: %v", err)
	}
	if rule.ThresholdMs != 3000 || len(rule.Patterns) != 0 {
		t.Fatalf("耗时阈值解析错: %+v", rule)
	}
	if !rule.hitEnabled() {
		t.Fatal("有阈值时应视为已配置判据")
	}
	// 别名 delay_threshold_ms
	rule2, err := parseBatchMatchRule(map[string]any{"delay_threshold_ms": float64(1500)})
	if err != nil || rule2.ThresholdMs != 1500 {
		t.Fatalf("别名解析错: %+v %v", rule2, err)
	}
	// 两者都不给 → 拒绝（否则等于回传全部响应）
	if _, err := parseBatchMatchRule(map[string]any{}); err == nil {
		t.Fatal("无任何判据必须报错")
	}
	// 关键字 + 阈值可同时用
	both, err := parseBatchMatchRule(map[string]any{
		"match_patterns": []any{"SQL syntax"}, "time_threshold_ms": float64(2000),
	})
	if err != nil || len(both.Patterns) != 1 || both.ThresholdMs != 2000 {
		t.Fatalf("两类判据应可并存: %+v %v", both, err)
	}
}

// TestBatchTimeThresholdHit 端到端：慢响应（≥阈值）即使关键字没命中也要算命中
func TestBatchTimeThresholdHit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(120 * time.Millisecond)
		_, _ = w.Write([]byte("normal page"))
	}))
	defer srv.Close()

	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"127.0.0.1"}}}
	res := executeBatchRequest(t.Context(), map[string]any{
		"url":               srv.URL + "/x?id={$id}",
		"variables":         map[string]any{"id": []any{"1' AND SLEEP(5)-- -"}},
		"time_threshold_ms": float64(50), // 50ms < 实际 ~120ms → 应命中
		"match_patterns":    []any{"never-appears"},
		"timeout_seconds":   float64(15),
	}, s)
	if !res.Success {
		t.Fatalf("执行失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "耗时") {
		t.Fatalf("应在命中原因里说明耗时超过阈值: %s", res.Output)
	}
}

// TestBatchIncludeAll 未命中响应在 include_all 时也要回传
func TestBatchIncludeAll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("nothing interesting"))
	}))
	defer srv.Close()

	s := &Session{Task: conf.AiPentestTask{TargetScope: []string{"127.0.0.1"}}}
	args := map[string]any{
		"url":            srv.URL + "/x?a={$v}",
		"variables":      map[string]any{"v": []any{"1", "2"}},
		"match_patterns": []any{"never-appears"},
	}
	// 默认（不含未命中）→ 只报未命中计数
	res := executeBatchRequest(t.Context(), args, s)
	if res.Success && strings.Contains(res.Output, "未命中响应") {
		t.Fatalf("默认不应展开未命中响应: %s", res.Output)
	}
	// include_all=true → 未命中的响应也要列出
	args["include_all"] = true
	res2 := executeBatchRequest(t.Context(), args, s)
	if !strings.Contains(res2.Output, "未命中响应") {
		t.Fatalf("include_all=true 应列出未命中响应: %s", res2.Output)
	}
}

// TestBatchGuardsVariables 变量模式入参护栏：全部在发请求前报错
func TestBatchGuardsVariables(t *testing.T) {
	s := &Session{}
	s.Task.TargetScope = []string{"target.com"}
	// 非法 combine
	if _, err := buildBatchPlan(map[string]any{
		"variables": map[string]any{"a": []any{"1"}}, "combine": "zipzip",
	}, batchTemplate{URL: "http://target.com/?a={$a}"}); err == nil {
		t.Fatal("非法 combine 应报错")
	}
	// variables 类型错（字符串不是合法 JSON 对象）
	if _, err := buildBatchPlan(map[string]any{"variables": "not-json"},
		batchTemplate{URL: "http://target.com/?a={$a}"}); err == nil {
		t.Fatal("variables 非对象应报错")
	}
	// 变量取值列表为空
	if _, err := buildBatchPlan(map[string]any{"variables": map[string]any{"a": []any{}}},
		batchTemplate{URL: "http://target.com/?a={$a}"}); err == nil {
		t.Fatal("变量取值列表为空应报错")
	}
	// 模板没有变量却给了 variables → 落到 payload 模式并提示缺 payloads
	if _, err := buildBatchPlan(map[string]any{"variables": map[string]any{"a": []any{"1"}}},
		batchTemplate{URL: "http://target.com/?a=1"}); err == nil {
		t.Fatal("模板无变量时应报错（变量必须一一对应）")
	}
}

// TestBatchPlaceholderStrippedForWhitelist 模板含占位时白名单判定不得被占位字符干扰
func TestBatchPlaceholderStrippedForWhitelist(t *testing.T) {
	s := &Session{}
	s.Task.TargetScope = []string{"target.com"}
	tpl, err := parseBatchTemplate(map[string]any{"url": "http://target.com/x?a={$id}&b={{PAYLOAD}}"}, s)
	if err != nil {
		t.Fatalf("含占位的模板应能通过白名单校验: %v", err)
	}
	if !strings.Contains(tpl.URL, "{$id}") {
		t.Fatalf("模板应保留占位（替换时才用）: %s", tpl.URL)
	}
	// 白名单外仍要拦
	if _, err := parseBatchTemplate(map[string]any{"url": "http://evil.com/x?a={$id}"}, s); err == nil {
		t.Fatal("白名单外目标必须被拦")
	}
}

// TestBatchToolDescriptionTeachesNewModes 描述必须教到变量模式、配对方式与耗时判据
// （模型只能靠描述学会用法；漏教就会退回"一条一条 http_request"）
func TestBatchToolDescriptionTeachesNewModes(t *testing.T) {
	desc := batchRequestTool().Description
	for _, kw := range []string{
		"{$", "variables", "zip", "cross", "time_threshold_ms", "include_all",
		"combine", "耗时", "match_patterns",
	} {
		if !strings.Contains(desc, kw) {
			t.Fatalf("工具描述缺少关键词 %q（模型据此才能用对）", kw)
		}
	}
	// 必须提醒 delay_ms 与 time_threshold_ms 的区别（两参数名字相近，最易混）
	if !strings.Contains(desc, "delay_ms") || !strings.Contains(desc, "不是") {
		t.Fatal("描述应说明 delay_ms（节流间隔）不是判定阈值，避免与 time_threshold_ms 混用")
	}
}

// TestPromptTeachesBatchVariables 提示词要教变量模式与耗时判据
func TestPromptTeachesBatchVariables(t *testing.T) {
	for _, task := range []conf.AiPentestTask{
		{TargetScope: []string{"a.com"}},
		{TargetScope: []string{"a.com"}, TaskLevel: true},
	} {
		msg := buildSystemMessage(task).Content
		for _, kw := range []string{"batch_request", "{$", "variables", "zip", "cross", "time_threshold_ms"} {
			if !strings.Contains(msg, kw) {
				t.Fatalf("系统提示词缺少 %q（TaskLevel=%v）", kw, task.TaskLevel)
			}
		}
	}
}

func copyArgs(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
