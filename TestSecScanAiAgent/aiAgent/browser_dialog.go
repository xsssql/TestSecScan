package aiAgent

// ============================================================================
// browser_dialog.go —— 浏览器 JS 弹窗的自动接管 + 作为 XSS 证据回传（2026-09-17 新增）
// ============================================================================
//
// 背景（用户实测）："AiAgent 调用浏览器时，特别是测试 XSS 的时候会弹窗。如果用户一直不点这个弹窗，
// 就会导致浏览器里面的内容不更新。是不是可以增加一个技能，检测浏览器是否真的弹出 XSS，
// 如果弹出来就自动关闭并告诉 AI？"
//
// 这**不是"用户手慢"的问题**，而是 CDP 的硬约束：页面执行 alert/confirm/prompt 时会阻塞渲染进程，
// 直到弹窗被处理——CDP 文档原文（`page.EventJavascriptDialogOpening.HasBrowserHandler` 注释）：
//
//	"When browser has no dialog handler for given target, calling alert while Page domain is
//	 engaged will stall the page execution. Execution can be resumed via calling
//	 Page.handleJavaScriptDialog."
//
// 于是连锁反应是：页面 DOM/文本/截图全部停住（用户看到"内容不更新"）→ 后续 chromedp 命令逐条挂到超时
// （表现为工具"无缘无故失败"）→ 有头模式必须人工点掉才能继续、无头模式永久卡死。而 XSS 验证恰恰
// **以弹窗为成功标志**，所以这是最容易踩到、后果最重的一条路径。
//
// ============================================================================
// 方案：会话内自动接管弹窗（而不是把它留给用户）
// ============================================================================
//  1. **自动关闭**：每个标签页注册 `EventJavascriptDialogOpening` 监听 → 记下弹窗内容 + 立刻
//     `HandleJavaScriptDialog(accept)` 关闭，渲染进程立即恢复（页面继续跑，工具不再超时）。
//  2. **作为证据回传**：弹窗内容（type/message/url）写进"本次操作期间出现的弹窗"附在工具结果后，
//     并新增 `browser_dialogs` 工具随时查询——**弹窗 message 里出现注入的 payload ⇒ 浏览器真的
//     执行了那段 JS**，这是反射型/DOM 型 XSS 最强的证据之一（比只看页面文本可靠：文本可能被转义）。
//  3. **可观测**：每次自动关闭都推一条 GUI observation 事件，用户能在会话过程里看到"弹窗已被捕获"。
//
// 为什么 accept=true（点"确定"）而不是 dismiss：
//   - confirm/beforeunload 下"取消"会让页面停在原状态（beforeunload 取消 = 不离开页面，导航被吞掉），
//     AI 的后续操作会看到与预期不符的页面；
//   - prompt 下"确定"返回默认值（DefaultPrompt），"取消"返回 null——前者更接近真实用户行为。
//   确认语义可预期，故一律 accept。

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	conf "github.com/AiAgent/confType"
)

// dialogHandleTimeout 关闭弹窗这一步自身的超时（很短的兜底：目标已关闭/已被人工处理时会失败）。
const dialogHandleTimeout = 5 * time.Second

// dialogMessageMax 弹窗内容写入证据时的截断长度（弹窗可能塞进整段 HTML）。
const dialogMessageMax = 600

// BrowserDialog 一次被捕获（并自动关闭）的浏览器弹窗。
type BrowserDialog struct {
	Seq      int    // 会话内自增序号（工具结果按序号取"本次操作期间"新增的弹窗）
	TabIdx   int    // 标签页序号（browser_list_tabs 的 #N）
	Type     string // alert / confirm / prompt / beforeunload
	Message  string // 弹窗正文（XSS 证据的关键字段）
	URL      string // 触发弹窗的页面 URL
	Accepted bool   // 是否按"确定"关闭
	Time     time.Time
}

// dialogRecorder 弹窗记录器（会话级共享）。
//
// 独立互斥锁而不是复用 BrowserSession.mu：CDP 事件回调跑在 chromedp 的事件分派协程上，
// 而工具执行路径会持 bs.mu 做标签页增删；共用一把锁会让"事件回调等工具、工具等事件"互相拖住。
type dialogRecorder struct {
	mu   sync.Mutex
	seq  int
	list []BrowserDialog
}

func newDialogRecorder() *dialogRecorder { return &dialogRecorder{} }

// add 追加一条记录（自动补序号与时间），返回落库后的完整记录。
func (r *dialogRecorder) add(d BrowserDialog) BrowserDialog {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	d.Seq = r.seq
	if d.Time.IsZero() {
		d.Time = time.Now()
	}
	r.list = append(r.list, d)
	// 上限保护：一次会话最多保留最近 dialogRecordMax 条（长会话里页面可能反复弹窗，
	// 无上限会让证据块越来越长、最终把工具结果撑爆）
	if len(r.list) > dialogRecordMax {
		r.list = r.list[len(r.list)-dialogRecordMax:]
	}
	return d
}

// seqNow 当前序号（工具执行前取一次，执行后 since 即为"本次操作期间"新增）
func (r *dialogRecorder) seqNow() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seq
}

// since 取序号大于 seq 的记录（保持时间顺序）
func (r *dialogRecorder) since(seq int) []BrowserDialog {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]BrowserDialog, 0, len(r.list))
	for _, d := range r.list {
		if d.Seq > seq {
			out = append(out, d)
		}
	}
	return out
}

// all 全部记录（browser_dialogs 工具用）
func (r *dialogRecorder) all() []BrowserDialog {
	return r.since(0)
}

// dialogRecordMax 会话内保留的弹窗条数上限（超出丢最早的）。
const dialogRecordMax = 50

// installDialogAutoDismiss 给一个标签页上下文注册"弹窗自动关闭 + 记录"。
//
// 两个实现要点：
//  1. 关闭动作必须 **go 出去**执行：监听回调跑在 chromedp 的事件分派协程上，
//     在该协程里同步 chromedp.Run 会与之互等（死锁）。
//  2. 关闭用 `context.WithoutCancel(ctx)`：标签页上下文若因别的原因被取消（如工具超时后重置标签页），
//     仍应把弹窗关掉，否则渲染进程会一直卡着。
func installDialogAutoDismiss(ctx context.Context, tabIdx int, rec *dialogRecorder, onDialog func(BrowserDialog)) {
	if rec == nil {
		return
	}
	// 必须是 chromedp 上下文：`chromedp.ListenTarget` 对普通 context **直接 panic**（ErrInvalidContext）。
	// 单测里有用普通 context 构造 BrowserSession、只测标签页管理的用例，这里必须挡住，
	// 否则"加了弹窗接管"会让那些用例集体 panic。
	if chromedp.FromContext(ctx) == nil {
		return
	}
	chromedp.ListenTarget(ctx, func(ev interface{}) {
		opening, ok := ev.(*page.EventJavascriptDialogOpening)
		if !ok || opening == nil {
			return
		}
		d := rec.add(BrowserDialog{
			TabIdx:   tabIdx,
			Type:     string(opening.Type),
			Message:  opening.Message,
			URL:      opening.URL,
			Accepted: true, // 一律"确定"：见文件头"为什么 accept=true"
		})
		go func() {
			if err := chromedp.Run(ctx, page.HandleJavaScriptDialog(true)); err != nil {
				// 失败不代表没弹过：可能是用户已手动点掉、或目标已关闭。记录仍然有效（内容已经拿到）。
				conf.LogInfo(conf.LogOption{LangKey: "ai.BrowserDialog-01"}, "",
					d.TabIdx, d.Type, truncateText(d.Message, 120), err)
				return
			}
			conf.LogInfo(conf.LogOption{LangKey: "ai.BrowserDialog-02"}, "",
				d.TabIdx, d.Type, truncateText(d.Message, 200), d.URL)
			if onDialog != nil {
				onDialog(d)
			}
		}()
	})
}

// dialogsOrNew 取本会话的弹窗记录器（懒建，兼容单测直接构造 BrowserSession 的场景）
func (bs *BrowserSession) dialogsOrNew() *dialogRecorder {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.dialogs == nil {
		bs.dialogs = newDialogRecorder()
	}
	return bs.dialogs
}

// dialogSeq 当前弹窗序号（工具执行前取；配对 dialogsSince 得到"本次操作期间"的弹窗）
func (bs *BrowserSession) dialogSeq() int { return bs.dialogsOrNew().seqNow() }

// dialogsSince 取自 seq 之后新增的弹窗
func (bs *BrowserSession) dialogsSince(seq int) []BrowserDialog {
	return bs.dialogsOrNew().since(seq)
}

// allDialogs 本会话全部弹窗（browser_dialogs 工具用）
func (bs *BrowserSession) allDialogs() []BrowserDialog { return bs.dialogsOrNew().all() }

// withDialogEvidence 给工具输出追加"本次操作期间捕获的弹窗"证据（2026-09-17）。
// 工具函数用 `defer func(){ res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()` 调用，
// 成功与失败/超时两条路径都会带上——**超时恰恰是弹窗阻塞的典型表现**，那条路径更需要证据。
func (bs *BrowserSession) withDialogEvidence(seq int, out string) string {
	return out + formatDialogEvidence(bs.dialogsSince(seq))
}

// formatDialogEvidence 把"本次操作期间捕获的弹窗"写成附在工具结果后的证据块（无弹窗返回空串）。
//
// 文案要求（对齐既有工具输出的口径：**说清是什么、意味着什么、不能据此判什么**）：
//   - 弹窗为什么被自动关闭（不关会阻塞页面渲染 → 页面内容不更新、后续操作超时）；
//   - 弹窗 message 含注入 payload ⇒ JS 真被执行 ⇒ XSS 验证成功的强证据；
//   - 但若弹窗与注入内容无关（站点自带），不得据此判定——避免 AI 把任意弹窗当成漏洞证据。
func formatDialogEvidence(dialogs []BrowserDialog) string {
	if len(dialogs) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, conf.LangStr("ai.browser_dialog-01", "\\n\\n【浏览器弹窗】本次操作期间捕获 %d 个 JavaScript 弹窗（已自动点\\\"确定\\\"关闭"), len(dialogs))
	b.WriteString("：弹窗未处理会阻塞渲染进程，页面 DOM/文本/截图都会停止更新、后续浏览器操作也会超时）：")
	for _, d := range dialogs {
		fmt.Fprintf(&b, "\n- #%d tab=#%d type=%s message=%q url=%s",
			d.Seq, d.TabIdx, d.Type, truncateText(d.Message, dialogMessageMax), d.URL)
	}
	b.WriteString("\n判定提示：弹窗 message 中若出现**你注入的 payload/表达式**（脚本、函数名、你的标记串），" +
		"说明浏览器真的执行了那段 JS —— 这是反射型/DOM 型 XSS **验证成功的强证据**（比只看页面文本更可靠，文本可能被转义）。" +
		"若弹窗与你注入的内容无关（站点自带 alert/登录提示），不能据此判定漏洞，请继续用 browser_evaluate_js 或浏览器外证据确认。" +
		"可用 browser_dialogs 查看本次会话全部弹窗。")
	return b.String()
}

// formatDialogObservation 弹窗被自动关闭时推给 GUI 的一行事件文案。
func formatDialogObservation(d BrowserDialog) string {
	return fmt.Sprintf("【浏览器弹窗】已捕获并自动关闭 %s（tab=#%d）：%s\nURL: %s\n（若弹窗内容是注入的 payload，说明 JS 已被执行——XSS 验证的重要证据；不关闭会阻塞页面渲染导致内容不更新）",
		d.Type, d.TabIdx, truncateText(d.Message, 300), d.URL)
}

// dialogSummary 给 browser_dialogs 工具的输出：清单 + 判定提示。
func dialogSummary(dialogs []BrowserDialog) string {
	if len(dialogs) == 0 {
		return "本次会话尚未捕获到任何浏览器弹窗（alert/confirm/prompt/beforeunload）。\n" +
			"说明：若你在验证反射型/DOM 型 XSS，页面**没有弹窗**可能意味着 payload 未执行或被过滤/转义；" +
			"可再用 browser_evaluate_js 检查 DOM 是否落地、或用 OOB 反连确认。"
	}
	var b strings.Builder
	fmt.Fprintf(&b, conf.LangStr("ai.browser_dialog-02", "本次会话共捕获 %d 个浏览器弹窗（均已自动关闭）："), len(dialogs))
	for _, d := range dialogs {
		fmt.Fprintf(&b, "\n- #%d tab=#%d type=%s accepted=%v time=%s\n  message=%q\n  url=%s",
			d.Seq, d.TabIdx, d.Type, d.Accepted, d.Time.Format("15:04:05"), d.Message, d.URL)
	}
	b.WriteString("\n判定：message 含你注入的 payload ⇒ JS 已执行（XSS 成立）；" +
		"与注入内容无关的弹窗（站点自带）不能作为漏洞证据。")
	return b.String()
}
