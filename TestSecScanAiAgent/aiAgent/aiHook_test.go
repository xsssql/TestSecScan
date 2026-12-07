package aiAgent

// aiHook_test.go —— AI 请求 Hook（2026-09-20）
//
// 用户诉求（原文要点）："这个 Hook 可以支持 AI 请求的技能对应的工具吗，特别是网络请求的地方……
// 只要是这个任务发起的请求都支持 hook，将数据包和 hook 漏洞那种方式存到磁盘里面。"
//
// 本文件钉住三件事：
//  1. 规则同步：控制器下发的工具名进内存，**关掉的规则立刻停止捕获**（没有哈希短路）；
//  2. 捕获内容：命中工具才上报，记录带 HookSource="ai"、HookMatchKeyword=工具名、
//     报文内联（RawRequest/RawResponse），TaskIde 缺失时不冒充上报；
//  3. 浏览器导航的"模拟报文"：**不得伪造 `HTTP/1.1 200 OK`** 这类不存在的事实
//     （用户接受近似，但不能接受假证据）。

import (
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// resetAiHookRules 清空规则（避免用例之间互相污染）
func resetAiHookRules(t *testing.T) {
	t.Helper()
	aiHookMu.Lock()
	aiHookTools = nil
	aiHookMu.Unlock()
}

func TestApplyAiHookRulesSync(t *testing.T) {
	resetAiHookRules(t)
	defer resetAiHookRules(t)

	ApplyAiHookRulesSync([]byte(`{"Tools":["http_request","browser_navigate"," http_request "]}`))
	if !AiHookEnabled("http_request") {
		t.Error("http_request 应在捕获清单里")
	}
	if !AiHookEnabled("browser_navigate") {
		t.Error("browser_navigate 应在捕获清单里")
	}
	if AiHookEnabled("browser_click") {
		t.Error("未配置的工具不得命中（否则用户会以为配了就全抓）")
	}
	if AiHookEnabled("") {
		t.Error("空工具名永远不命中")
	}
	// 去重后应为 2 个（" http_request " 与 "http_request" 是同一个）
	if got := aiHookSnapshot(); len(got) != 2 {
		t.Errorf("去重后应有 2 个工具，实际 %v", got)
	}

	// 用户关掉规则 → 控制器下发不含该工具的新清单 → 必须**立刻**停止捕获
	ApplyAiHookRulesSync([]byte(`{"Tools":["browser_navigate"]}`))
	if AiHookEnabled("http_request") {
		t.Error("规则已移除的工具必须立刻停止捕获（关闭要立刻生效）")
	}
	if !AiHookEnabled("browser_navigate") {
		t.Error("仍在清单里的工具不应受影响")
	}

	// 空清单 = 清空（用户删掉全部 AI Hook 规则后不得继续抓）
	ApplyAiHookRulesSync([]byte(`{"Tools":[]}`))
	if len(aiHookSnapshot()) != 0 {
		t.Error("空清单应清空捕获规则")
	}
	// 非法载荷不得 panic，也不得清掉既有规则之外的东西
	ApplyAiHookRulesSync([]byte(`{不是 json`))
}

// TestCaptureAiHookPushesInlinePacket 命中规则 → 上报记录（含内联报文）
func TestCaptureAiHookPushesInlinePacket(t *testing.T) {
	resetAiHookRules(t)
	defer resetAiHookRules(t)

	saved := conf.Call.SendTcpDataJson
	var gotCmd string
	var gotPayload any
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, cmd string, _ string, _ string, _ string, data any) error {
		gotCmd, gotPayload = cmd, data
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{}
	s.Task.TaskIde = "t-abc123"
	s.Task.SessionId = "ais-xyz"
	req := []byte("GET /a.php?id=1 HTTP/1.1\r\nHost: 10.0.0.1\r\n\r\n")
	res := []byte("HTTP/1.1 200 OK\r\n\r\nhello")

	// 未配置该工具 → 零上报（连 TCP 都不碰）
	s.captureAiHook("http_request", req, res, aiHookMeta{Method: "GET", URL: "http://10.0.0.1/a.php?id=1"})
	if gotCmd != "" {
		t.Fatal("未命中规则时不得上报")
	}

	ApplyAiHookRulesSync([]byte(`{"Tools":["http_request"]}`))
	s.captureAiHook("http_request", req, res, aiHookMeta{
		Method: "get", URL: "http://10.0.0.1/a.php?id=1", StatusCode: 200, DurationMs: 42, MIME: "text/html",
	})
	if gotCmd != conf.AiCmdHookPush {
		t.Fatalf("上报命令应为 %s，实际 %q", conf.AiCmdHookPush, gotCmd)
	}
	rec, ok := gotPayload.(conf.HookTableLogRecord)
	if !ok {
		t.Fatalf("载荷类型应为 HookTableLogRecord，实际 %T", gotPayload)
	}
	if rec.HookSource != conf.HookSourceAi {
		t.Errorf("来源必须是 ai（GUI 据此用内联报文而不是回节点拉取），实际 %q", rec.HookSource)
	}
	if rec.HookMatchKeyword != "http_request" {
		t.Errorf("命中关键字必须是工具名（控制器列表按它过滤回本规则），实际 %q", rec.HookMatchKeyword)
	}
	if rec.TaskIde != "t-abc123" {
		t.Errorf("任务标识错误：%q", rec.TaskIde)
	}
	if rec.RequestMethod != "GET" {
		t.Errorf("方法应归一为大写，实际 %q", rec.RequestMethod)
	}
	if rec.Domain != "10.0.0.1" {
		t.Errorf("域名应为 10.0.0.1，实际 %q", rec.Domain)
	}
	if string(rec.RawRequest) != string(req) || string(rec.RawResponse) != string(res) {
		t.Errorf("报文必须内联且逐字保留：req=%q resp=%q", rec.RawRequest, rec.RawResponse)
	}
	if rec.StatusCode != 200 || rec.RequestDuration != 42 || rec.ReqMIME != "text/html" {
		t.Errorf("状态码/耗时/MIME 应带上：%+v", rec)
	}
	if rec.PackIde == "" || rec.PackIde[:7] != "aihook-" {
		t.Errorf("包标识应带 aihook- 前缀（便于与节点记录区分），实际 %q", rec.PackIde)
	}
	if !rec.Selected {
		t.Error("AI 记录默认勾选态为 true（与节点链路一致）")
	}
}

// TestCaptureAiHookWithoutTaskIdeSkips 没有任务标识 → 不上报（不落进 "" 这个聚合键）
func TestCaptureAiHookWithoutTaskIdeSkips(t *testing.T) {
	resetAiHookRules(t)
	defer resetAiHookRules(t)
	ApplyAiHookRulesSync([]byte(`{"Tools":["http_request"]}`))

	saved := conf.Call.SendTcpDataJson
	called := false
	conf.Call.SendTcpDataJson = func(net.Conn, string, string, string, string, string, any) error {
		called = true
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{} // Task.TaskIde 为空
	s.captureAiHook("http_request", []byte("GET / HTTP/1.1\r\n"), nil, aiHookMeta{Method: "GET", URL: "http://t/"})
	if called {
		t.Error("缺 TaskIde 时不得上报（控制器按 TaskIde 聚合，空值会污染空键）")
	}
}

// TestCaptureAiHookPushFailureDoesNotPanic 上报失败只记日志，不影响调用方
func TestCaptureAiHookPushFailureDoesNotPanic(t *testing.T) {
	resetAiHookRules(t)
	defer resetAiHookRules(t)
	ApplyAiHookRulesSync([]byte(`{"Tools":["http_request"]}`))

	saved := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(net.Conn, string, string, string, string, string, any) error {
		return errTestHookPush
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{}
	s.Task.TaskIde = "t-1"
	s.captureAiHook("http_request", []byte("GET / HTTP/1.1\r\n"), nil, aiHookMeta{Method: "GET", URL: "http://t/"})
	// 走到这里即证明没有 panic（Hook 是旁路观测，不能反噬工具主流程）
}

// TestBuildBrowserNavigatePackets 浏览器导航的模拟报文：保留可复现要素，但不伪造状态行
func TestBuildBrowserNavigatePackets(t *testing.T) {
	req := string(buildBrowserNavigateRequest("https://t.example.com:8443/admin/list?p=2"))
	if !strings.Contains(req, "GET /admin/list?p=2 HTTP/1.1\r\n") {
		t.Errorf("请求行应为最终 URL 的 path+query，实际：%s", req)
	}
	if !strings.Contains(req, "Host: t.example.com:8443\r\n") {
		t.Errorf("必须带 Host（含端口，重放要靠它选目标），实际：%s", req)
	}
	if !strings.Contains(req, "X-Hook-Note:") {
		t.Errorf("模拟报文必须自带来源说明，避免被当成内核原始抓包，实际：%s", req)
	}

	res := string(buildBrowserNavigateResponse(true, "标题: 首页\n正文摘要: hi"))
	if strings.Contains(res, "HTTP/1.1 200") || strings.Contains(res, "200 OK") {
		t.Errorf("浏览器只回报导航结果，**不得伪造 HTTP 状态行**（假证据比没有更糟），实际：%s", res)
	}
	if !strings.Contains(res, "导航成功") || !strings.Contains(res, "首页") {
		t.Errorf("应保留可得的导航结果与标题，实际：%s", res)
	}
	fail := string(buildBrowserNavigateResponse(false, ""))
	if !strings.Contains(fail, "导航失败") || !strings.Contains(fail, "（浏览器未回报正文）") {
		t.Errorf("失败/无正文时的兜底文案缺失：%s", fail)
	}
	// 无 scheme 的裸 URL 也要能合成（不 panic、不产生空请求行）
	raw := string(buildBrowserNavigateRequest("t.example.com/x"))
	if !strings.Contains(raw, "GET ") {
		t.Errorf("裸 URL 也应产出请求行：%s", raw)
	}
}

// errTestHookPush 用于模拟上报失败
var errTestHookPush = &testHookErr{}

type testHookErr struct{}

func (e *testHookErr) Error() string { return "模拟上报失败" }

// TestAiHookNoResponseNote 未取得响应时的响应侧占位：说明原因，且**不伪造状态行**
func TestAiHookNoResponseNote(t *testing.T) {
	note := string(aiHookNoResponseNote(errTestHookPush))
	if strings.Contains(note, "HTTP/1.1") || strings.Contains(note, "200 OK") {
		t.Errorf("未取得响应时不得伪造状态行（假证据比没有更糟）：%s", note)
	}
	if !strings.Contains(note, "未取得响应报文") {
		t.Errorf("必须说清「请求已发出但没有响应」，否则与「抓包缺失」无法区分：%s", note)
	}
	if !strings.Contains(note, "模拟上报失败") {
		t.Errorf("应带上真实原因：%s", note)
	}
	// 换行/超长必须被规整（备注行不能破坏报文可读性）
	multi := string(aiHookNoResponseNote(&testHookErr{}))
	if strings.Count(multi, "\n") != 2 {
		t.Errorf("备注应为固定两行（首行说明 + 一行原因）：%q", multi)
	}
	// err 为 nil（resp == nil 但无错误）也要有可读原因
	if got := string(aiHookNoResponseNote(nil)); !strings.Contains(got, "目标无响应") {
		t.Errorf("无错误对象时应写「目标无响应」：%s", got)
	}
}

// TestAiHookBatchRequestCovered batch_request 也在可 Hook 工具范围内（用户："任何请求都支持 hook"）
func TestAiHookBatchRequestCovered(t *testing.T) {
	resetAiHookRules(t)
	defer resetAiHookRules(t)
	ApplyAiHookRulesSync([]byte(`{"Tools":["batch_request"]}`))
	if !AiHookEnabled("batch_request") {
		t.Fatal("batch_request 必须可被 Hook（它是 payload 枚举的批量请求工具）")
	}

	saved := conf.Call.SendTcpDataJson
	var payloads []conf.HookTableLogRecord
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, _ string, _ string, _ string, _ string, data any) error {
		if rec, ok := data.(conf.HookTableLogRecord); ok {
			payloads = append(payloads, rec)
		}
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{}
	s.Task.TaskIde = "t-batch"
	// 逐条捕获：每次调用产生一条独立记录（与批量请求一一对应）
	for i := 0; i < 3; i++ {
		s.captureAiHook("batch_request", []byte("GET /p.php?q=x HTTP/1.1\nHost: t\n\n"),
			[]byte("HTTP/1.1 200 OK\n\nok"), aiHookMeta{Method: "GET", URL: "http://t/p.php?q=x", StatusCode: 200})
	}
	if len(payloads) != 3 {
		t.Fatalf("逐条捕获应产生 3 条记录，实际 %d 条", len(payloads))
	}
	if payloads[0].HookMatchKeyword != "batch_request" {
		t.Errorf("命中关键字应为工具名 batch_request，实际 %q", payloads[0].HookMatchKeyword)
	}
	if payloads[0].PackIde == payloads[1].PackIde {
		t.Error("每条请求的包标识必须唯一（否则列表里去重/定位会串）")
	}
	if string(payloads[0].RawRequest) == "" || string(payloads[0].RawResponse) == "" {
		t.Error("批量请求也要带内联报文")
	}
	if aiHookMaxPerCall <= 0 {
		t.Error("必须有单次调用上限（批量请求防爆）")
	}
}
