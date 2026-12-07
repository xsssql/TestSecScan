package aiAgent

// browser_dialog_test.go —— 浏览器 JS 弹窗自动接管与 XSS 取证（2026-09-17 新增）
//
// 用户实测诉求："AiAgent 调用浏览器（特别是测 XSS）时页面会弹窗；用户一直不点，浏览器里的内容就
// 不再更新。能不能检测是否真的弹出 XSS，弹出来就自动关闭并告诉 AI？"
//
// 根因是 CDP 约束（弹窗未处理会阻塞渲染进程），故本文件盯住三件事：
//  1. 弹窗内容被**完整记录**（type/message/url），并能按序号取"本次操作期间新增的弹窗"；
//  2. 记录会作为证据写进工具输出，且**判定提示不越界**（不相关的弹窗不能当成漏洞证据）；
//  3. 事件处理链路真的把"打开弹窗"接到"自动关闭 + 通知会话"上（源码级护栏，防止后人摘掉监听）。

import (
	"strings"
	"testing"
	"time"
)

func TestDialogRecorderSeqAndSince(t *testing.T) {
	r := newDialogRecorder()
	base := r.seqNow()

	d1 := r.add(BrowserDialog{TabIdx: 1, Type: "alert", Message: "xss-<svg/onload=alert(1)>", URL: "http://t/x"})
	if d1.Seq != base+1 {
		t.Errorf("序号应自增：base=%d got=%d", base, d1.Seq)
	}
	if d1.Time.IsZero() {
		t.Error("应自动补时间戳")
	}
	r.add(BrowserDialog{TabIdx: 2, Type: "confirm", Message: "second", URL: "http://t/y"})

	got := r.since(base)
	if len(got) != 2 || got[0].Message != "xss-<svg/onload=alert(1)>" || got[1].TabIdx != 2 {
		t.Fatalf("since(base) 应取到本次两条：%+v", got)
	}
	// 取"本次操作期间"：以第二条的序号为界 → 只剩后来新增的
	mid := r.seqNow()
	if len(r.since(mid)) != 0 {
		t.Error("序号等于当前值时不应返回记录（本次操作期间无新弹窗）")
	}
	r.add(BrowserDialog{TabIdx: 1, Type: "prompt", Message: "third"})
	if only := r.since(mid); len(only) != 1 || only[0].Type != "prompt" {
		t.Errorf("应只返回新弹窗：%+v", only)
	}
	if all := r.all(); len(all) != 3 {
		t.Errorf("all() 应返回 3 条，实际 %d", len(all))
	}
	// nil 记录器不 panic（单测直接构造 BrowserSession 的场景）
	var nilRec *dialogRecorder
	if nilRec.seqNow() != 0 || nilRec.since(0) != nil || nilRec.all() != nil {
		t.Error("nil 记录器应安全返回零值")
	}
}

func TestDialogRecorderBounded(t *testing.T) {
	r := newDialogRecorder()
	for i := 0; i < dialogRecordMax+20; i++ {
		r.add(BrowserDialog{Type: "alert", Message: "m"})
	}
	all := r.all()
	if len(all) != dialogRecordMax {
		t.Errorf("记录条数应被限制在 %d，实际 %d（长会话里弹窗无上限会把工具输出撑爆）", dialogRecordMax, len(all))
	}
	// 保留的是**最近的**（末尾序号最大）
	if all[len(all)-1].Seq < dialogRecordMax {
		t.Error("应丢弃最早的、保留最近的")
	}
}

func TestFormatDialogEvidenceWording(t *testing.T) {
	if got := formatDialogEvidence(nil); got != "" {
		t.Errorf("无弹窗应返回空串（否则每条工具输出都会拖一段废话），实际 %q", got)
	}
	d := []BrowserDialog{{Seq: 3, TabIdx: 1, Type: "alert", Message: "alert-xss-marker", URL: "http://t/x"}}
	got := formatDialogEvidence(d)
	for _, want := range []string{"浏览器弹窗", "type=alert", "alert-xss-marker", "http://t/x"} {
		if !strings.Contains(got, want) {
			t.Errorf("证据块缺少 %q：\n%s", want, got)
		}
	}
	// 三条硬性口径：说明为何自动关闭 / 说明这也是强证据 / 明确不能乱判定
	for _, want := range []string{"阻塞", "强证据", "不能据此判定", "browser_dialogs"} {
		if !strings.Contains(got, want) {
			t.Errorf("判定提示缺少 %q（要求「说清是什么、意味着什么、不能据此判什么」）：\n%s", want, got)
		}
	}
	// 超长弹窗内容要被截断（弹窗可能塞进整段 HTML）
	long := strings.Repeat("A", dialogMessageMax+200)
	got2 := formatDialogEvidence([]BrowserDialog{{Type: "alert", Message: long}})
	if len(got2) > dialogMessageMax+2000 {
		t.Errorf("超长弹窗内容未截断，输出长度 %d", len(got2))
	}
}

func TestDialogSummaryEmptyAndNonEmpty(t *testing.T) {
	empty := dialogSummary(nil)
	if !strings.Contains(empty, "尚未捕获") || !strings.Contains(empty, "没有弹窗") {
		t.Errorf("空结果应给出「没弹窗」的含义（payload 可能未执行）：\n%s", empty)
	}
	s := dialogSummary([]BrowserDialog{{Seq: 1, TabIdx: 1, Type: "alert", Message: "m", Accepted: true, Time: time.Now()}})
	for _, want := range []string{"共捕获 1 个", "type=alert", "message=", "accepted=true", "XSS 成立"} {
		if !strings.Contains(s, want) {
			t.Errorf("弹窗清单缺少 %q：\n%s", want, s)
		}
	}
}

func TestFormatDialogObservationTellsWhy(t *testing.T) {
	got := formatDialogObservation(BrowserDialog{TabIdx: 2, Type: "alert", Message: "x", URL: "http://t/x"})
	for _, want := range []string{"已捕获并自动关闭", "tab=#2", "http://t/x", "内容不更新"} {
		if !strings.Contains(got, want) {
			t.Errorf("GUI 事件文案缺少 %q：\n%s", want, got)
		}
	}
}

// 事件链路护栏：注册的监听必须把"弹窗打开"接到"自动关闭 + 记录 + 通知会话"三步上。
func TestDialogListenerWiring(t *testing.T) {
	src := string(readAgentSrc(t, "browser_dialog.go"))
	for _, want := range []struct{ needle, why string }{
		{"chromedp.ListenTarget(", "未注册 CDP 弹窗监听 —— 弹窗没人处理，页面会一直卡住（用户实测的「内容不更新」）"},
		{"page.EventJavascriptDialogOpening", "未监听弹窗打开事件"},
		{"page.HandleJavaScriptDialog(true)", "未自动关闭弹窗（accept=true：确认语义可预期）"},
		{"go func() {", "关闭动作必须 go 出去（监听回调跑在 chromedp 事件协程，同步 Run 会死锁）"},
		{"context.WithoutCancel(ctx)", "关闭弹窗不应受标签页上下文取消影响（否则弹窗永远挂着）"},
		{"rec.add(BrowserDialog{", "未记录弹窗内容（记录是 XSS 证据的来源）"},
		{"onDialog(d)", "未通知会话（GUI 事件 / AI 证据都依赖它）"},
	} {
		if !strings.Contains(src, want.needle) {
			t.Error(want.why)
		}
	}
	// 标签页创建处必须安装监听；否则新标签页（含 browser_new_tab）不受保护
	tb := string(readAgentSrc(t, "tool_browser.go"))
	if !strings.Contains(tb, "installDialogAutoDismiss(t.ctx, t.idx, bs.dialogs, bs.onDialog)") {
		t.Error("addTabLocked 未安装弹窗监听 —— 新开标签页里的 XSS 弹窗仍会卡住页面")
	}
	if !strings.Contains(tb, "s.SendProgress(conf.AiEventObservation, formatDialogObservation(d)") {
		t.Error("会话未把「弹窗已自动关闭」推给 GUI（用户看不到捕获过程）")
	}
	// 工具结果必须附带"本次操作期间"的弹窗证据
	if n := strings.Count(tb, "res.Output = bs.withDialogEvidence(dlgSeq, res.Output)"); n < 6 {
		t.Errorf("应有 ≥6 个浏览器工具附带弹窗证据，实际 %d 处", n)
	}
	if !strings.Contains(tb, "browser_dialogs") {
		t.Error("缺少 browser_dialogs 工具（AI 无法回看整场会话的弹窗）")
	}
}
