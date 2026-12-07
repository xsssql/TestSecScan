package aiAgent

// browser_dialog_e2e_test.go —— 真实 Chrome 下的「XSS 弹窗自动接管」端到端验证（2026-09-17）
//
// 复现用户场景：目标页面执行 alert()（XSS 最典型的成功标志）。若不接管弹窗，
// Chromium 会**阻塞渲染进程**：页面 DOM/文本停止更新，后续 CDP 命令逐条挂到超时
// （用户实测"内容不更新"）。本用例断言接管后的四项行为：
//
//	① 弹窗被自动关闭（页面继续跑）；
//	② 弹窗内容被记录（type/message/url）——这就是 XSS 证据；
//	③ 工具输出里附带了该证据（AI 据此能判定 XSS 成立）；
//	④ **弹窗之后页面仍可正常读写**（不接管的话这一步会超时）。
//
// 需要本机有 Chrome/Edge：没有则 Skip（CI 环境无浏览器也能全绿）。
// 这是本项目里唯一会真的拉起浏览器的用例——它验证的正是"不接管就必卡死"的 CDP 约束，
// 用桩无法替代（桩不会阻塞渲染进程）。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// xssAlertPage 一个"被注入 payload 的页面"：加载即执行 alert（等价于反射/存储型 XSS 触发）。
const xssAlertPage = `<!DOCTYPE html><html><head><meta charset="utf-8"><title>XSS Demo</title></head>
<body><h1>hello</h1>
<script>alert("xss-marker-12345");</script>
<div id="after">dialog-after-content</div>
</body></html>`

func newBrowserTestSession(t *testing.T, allowedURL string) *Session {
	t.Helper()
	cfg := snapshotTestConfig()
	// 强制无头：测试不弹窗口给用户
	cfg.Browser = conf.AiBrowserConfig{Headless: true, TimeoutSec: 30}
	s := &Session{
		Task: conf.AiPentestTask{
			SessionId: "aitask-dlg",
			VulnHash:  "v-dlg",
			// 白名单口径是**域名/IP**（不是完整 URL）：httptest 给的是 http://127.0.0.1:PORT
			TargetScope: []string{extractHost(allowedURL)},
			TaskLevel:   true,
			SeedUrls:    []string{allowedURL},
			SkillToolNames: []string{
				"browser_navigate", "browser_get_text", "browser_dialogs", "finish",
			},
		},
		Config: cfg,
		LLM:    newLLMClient(),
	}
	s.Ctx = context.Background()
	return s
}

func TestBrowserDialogAutoDismissEndToEnd(t *testing.T) {
	if detectChromePath() == "" {
		t.Skip("本机未检测到 Chrome/Edge，跳过真实浏览器用例")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(xssAlertPage))
	}))
	defer srv.Close()

	s := newBrowserTestSession(t, srv.URL)
	defer s.releaseBrowser()

	ctx := context.Background()

	// ① 导航到"被注入 payload 的页面"：加载即弹 alert
	nav := executeBrowserNavigate(ctx, map[string]any{"url": srv.URL + "/search?q=<script>alert(1)</script>"}, s)
	if !nav.Success {
		t.Fatalf("导航失败: %s", nav.Output)
	}
	// ② 工具输出必须带上弹窗证据（AI 据此判定 XSS 成立）
	if !strings.Contains(nav.Output, "浏览器弹窗") {
		t.Errorf("导航结果未附带弹窗证据（AI 无从知道 payload 已执行）：\n%s", nav.Output)
	}
	if !strings.Contains(nav.Output, "xss-marker-12345") {
		t.Errorf("弹窗证据未包含 popup 正文（这正是 XSS 证据本体）：\n%s", nav.Output)
	}
	if !strings.Contains(nav.Output, "type=alert") {
		t.Errorf("弹窗证据应标明类型：\n%s", nav.Output)
	}

	// ③ 弹窗被自动关闭 ⇒ **页面仍然可读**（不接管的话这一步会因渲染进程阻塞而超时）
	text := executeBrowserGetText(ctx, map[string]any{}, s)
	if !text.Success {
		t.Fatalf("弹窗后读取页面失败（说明弹窗没被自动关闭，页面仍被阻塞）: %s", text.Output)
	}
	if !strings.Contains(text.Output, "dialog-after-content") {
		t.Errorf("弹窗后页面内容不完整（渲染可能仍被阻塞）：\n%s", text.Output)
	}

	// ④ browser_dialogs 能给 AI 完整的弹窗清单与判定提示
	dlgs := executeBrowserDialogs(ctx, map[string]any{}, s)
	if !dlgs.Success {
		t.Fatalf("browser_dialogs 调用失败: %s", dlgs.Output)
	}
	for _, want := range []string{"xss-marker-12345", "type=alert", "accepted=true", "url=", "XSS 成立"} {
		if !strings.Contains(dlgs.Output, want) {
			t.Errorf("browser_dialogs 输出缺少 %q：\n%s", want, dlgs.Output)
		}
	}

	// ⑤ 记录是"会话级累积"的：后续工具调用不会再重复报同一次弹窗（只报本次新增）
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		t.Fatalf("取浏览器会话失败: %v", err)
	}
	if n := len(bs.allDialogs()); n == 0 {
		t.Fatal("会话应至少记录到 1 个弹窗")
	}
	before := bs.dialogSeq()
	if extra := bs.dialogsSince(before); len(extra) != 0 {
		t.Errorf("当前序号之后不应有新增弹窗，实际 %d 条", len(extra))
	}
	// 会话已被自动关闭的弹窗全部标记为"按确定关闭"
	for _, d := range bs.allDialogs() {
		if !d.Accepted {
			t.Errorf("本实现一律按「确定」关闭，实际 accepted=false：%+v", d)
		}
		if d.TabIdx <= 0 {
			t.Errorf("弹窗应记录所属标签页序号：%+v", d)
		}
	}
}

// TestBrowserDialogRecordsNoDialogCase 反向用例：页面不弹窗时不应凭空造证据。
func TestBrowserDialogRecordsNoDialogCase(t *testing.T) {
	if detectChromePath() == "" {
		t.Skip("本机未检测到 Chrome/Edge，跳过真实浏览器用例")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><body><p id="ok">no-dialog-here</p></body></html>`))
	}))
	defer srv.Close()

	s := newBrowserTestSession(t, srv.URL)
	defer s.releaseBrowser()
	ctx := context.Background()

	nav := executeBrowserNavigate(ctx, map[string]any{"url": srv.URL + "/plain"}, s)
	if !nav.Success {
		t.Fatalf("导航失败: %s", nav.Output)
	}
	if strings.Contains(nav.Output, "浏览器弹窗") {
		t.Errorf("页面没有弹窗，不应附带弹窗证据（否则 AI 会把噪声当漏洞证据）：\n%s", nav.Output)
	}
	// 回归护栏（2026-09-17 真实浏览器用例暴露的缺陷）：**同一会话内连续多次浏览器操作都必须成功**。
	//
	// 缺陷原貌：chromedp 在第一次 Run 时把 target 的事件循环绑在"单次操作超时"的子 ctx 上，
	// 工具一返回 defer cancel() 就退出该循环 → 第二次调用起全部 `context canceled`
	// （现象是"浏览器时好时坏/内容不更新"，并周期性触发 ResetTabs 自愈后又坏）。
	// 修法见 withBrowserTimeout → ensureTargetAttached。此处盯住"连续两次都成功"这一现象。
	txt2 := executeBrowserGetText(ctx, map[string]any{}, s)
	if !txt2.Success || strings.Contains(txt2.Output, "读取页面文本失败") {
		t.Fatalf("同一会话内第二次浏览器操作失败 —— target 可能又被绑在短命 ctx 上：%s", txt2.Output)
	}
	if !strings.Contains(txt2.Output, "no-dialog-here") {
		t.Errorf("第二次读取内容不对：%s", txt2.Output)
	}
	bs2, _ := s.acquireBrowser(ctx)
	if bs2 != nil {
		if err := bs2.activeTab().ctx.Err(); err != nil {
			t.Errorf("标签页上下文在操作后不应被取消（target 寿命=标签页寿命），实际 %v", err)
		}
	}

	dlgs := executeBrowserDialogs(ctx, map[string]any{}, s)
	if !strings.Contains(dlgs.Output, "尚未捕获") {
		t.Errorf("无弹窗时 browser_dialogs 应如实说明，并提示 payload 可能未执行：\n%s", dlgs.Output)
	}
}
