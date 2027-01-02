package aiAgent

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// navReadyBudget 导航后等待 DOM 就绪的**短预算**（2026-09-14）：
// 不再等页面完整 load，避免阻塞型/慢接口把单次浏览器操作拖到整体超时。
const navReadyBudget = 8 * time.Second

// ============================================================================
// tool_browser —— chromedp 浏览器自动化工具组
// ============================================================================
// 用途：需要真实浏览器环境的漏洞验证（反射 XSS 执行、DOM 渲染类漏洞、JS 挑战、
//       登录态操作、截图取证等）。
// 会话模型：每个 AI 任务（Session）独立一个浏览器标签页（BrowserSession），
//          任务结束统一释放；浏览器实例由 chromedp 按需自动拉起（无头/有头由 AI 配置决定）。
// 危险分级：navigate/screenshot/get_text 只读=安全；
//          click/input/evaluate_js 会改变页面状态或执行脚本=危险（dangerConfirm 开启时需人工确认）。
// ============================================================================

// browserTools 浏览器工具组
func browserTools() []*Tool {
	return []*Tool{
		{
			Name: "browser_navigate",
			Description: "打开浏览器访问指定 URL（在当前标签页加载；需要保留原页面/并行打开多个 URL 时先用 browser_new_tab 新开标签页）。\n" +
				"【何时优先用】任务开启「优先使用浏览器操控请求」时，**普通 GET / 只读探测应优先用本工具打开**，" +
				"而不是 http_request——用户需要直观看到 AI 在操控浏览器。也适合 JS 渲染、跳转登录、" +
				"验证 XSS payload 执行、点击劫持、DOM 型漏洞等场景。\n" +
				"【会话】每个 AI 任务独立一个浏览器实例，可多标签页（browser_new_tab/list_tabs/switch_tab/close_tab）；" +
				"任务结束统一释放；首次调用按 AI 配置自动拉起无头/有头 Chrome。\n" +
				"【Cookie/请求头】任务全局 Cookie 与自定义协议头会在首次导航生效。\n" +
				"【白名单】目标 URL 必须通过任务 TargetScope 校验。\n" +
				"【返回】页面标题 + 当前 URL + 页面可见文本（已截断 8KB）。\n\n" +
				"【调用示例】\n" +
				"  验证 XSS：`{\"url\":\"https://target.com/search?q=<script>alert(1)</script>\"}`（后续可用 browser_get_text 查 payload 是否渲染）\n" +
				"  打开登录页：`{\"url\":\"https://target.com/login\"}`（后续 browser_input 填用户名密码 → browser_click 提交）\n" +
				"  打开普通接口：`{\"url\":\"http://target.com/api/user/list\"}`（只读 GET 不必用 http_request）",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "完整 URL（省略 scheme 时自动补 http://）"},
				},
				"required": []string{"url"},
			},
			Danger:  false, // 只读导航
			Execute: executeBrowserNavigate,
		},
		{
			Name: "browser_screenshot",
			Description: "对当前浏览器页面截图（JPEG，质量 70，约几十 KB），截图会展示在 GUI 过程流中。\n" +
				"用于取证与让用户直观看到页面状态（XSS 弹窗、点击劫持遮罩、SSRF 跳转后的页面等）。\n" +
				"无需参数。\n\n" +
				"【调用示例】`{}` （截图当前页面）",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			Danger:  false,
			Execute: executeBrowserScreenshot,
		},
		{
			Name: "browser_get_text",
			Description: "读取当前浏览器页面的可见文本内容（已截断 8KB）。用于分析 JS 渲染后的页面内容（DOM 型 XSS 注入是否生效、SSRF 重定向到的内部页面内容等）。\n" +
				"无需参数。\n\n" +
				"【调用示例】`{}`（返回当前页面 body 可见文本）",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			Danger:  false,
			Execute: executeBrowserGetText,
		},
		{
			Name: "browser_click",
			Description: "在当前页面点击元素（CSS 选择器）。\n" +
				"【危险动作】会触发页面交互/表单提交/状态改变 = 完全用户确认级（开启人工确认时需用户批准）。\n" +
				"【白名单】目标 URL 已在白名单内。\n\n" +
				"【调用示例】\n" +
				"  提交登录表单：`{\"selector\":\"button[type=submit]\"}`（先用 browser_input 填好用户名密码）\n" +
				"  点击攻击者控制的链接：`{\"selector\":\"a.confirm-link\"}`\n" +
				"  点击 XSS 触发元素：`{\"selector\":\"#trigger\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS 选择器，如 `#submit` / `input[type=submit]` / `a.delete`；元素必须可见才会点击成功"},
				},
				"required": []string{"selector"},
			},
			Perm:    PermConfirm, // 会触发页面交互/表单提交：完全用户确认级
			Execute: executeBrowserClick,
		},
		{
			Name: "browser_input",
			Description: "向页面输入框（input/textarea/contenteditable）填写文本。\n" +
				"【危险动作】会修改页面状态 = 完全用户确认级（开启人工确认时需用户批准）。\n" +
				"【行为】SetValue = 先清空再写入（覆盖旧值）。\n\n" +
				"【调用示例】\n" +
				"  填用户名：`{\"selector\":\"#username\",\"text\":\"admin' OR 1=1--\"}`（SQL 注入测试）\n" +
				"  填密码：`{\"selector\":\"input[name=password]\",\"text\":\"{{random}}\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS 选择器（针对 input/textarea/contenteditable 元素）"},
					"text":     map[string]any{"type": "string", "description": "要输入的文本（会覆盖元素已有内容）"},
				},
				"required": []string{"selector", "text"},
			},
			Perm:    PermConfirm, // 修改页面状态：完全用户确认级
			Execute: executeBrowserInput,
		},
		{
			Name: "browser_evaluate_js",
			Description: "在当前页面执行 JavaScript 表达式并返回结果（JSON 序列化）。\n" +
				"【危险动作】任意脚本执行 = 完全用户确认级（开启人工确认时需用户批准）。\n" +
				"【沙箱】与浏览器同域（不是 Node.js 沙箱），能访问页面 DOM/Cookie/localStorage/同源 fetch 等。\n\n" +
				"【调用示例】\n" +
				"  读 Cookie：`{\"code\":\"document.cookie\"}`\n" +
				"  读 localStorage：`{\"code\":\"JSON.stringify(localStorage)\"}`\n" +
				"  跨域探测：`{\"code\":\"fetch('/api/users',{credentials:'include'}).then(r=>r.status)\"}`\n" +
				"  提取 DOM 节点：`{\"code\":\"document.querySelectorAll('a').length\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code": map[string]any{"type": "string", "description": "要执行的 JS 表达式（如 `document.cookie`），返回值经 JSON 序列化回传"},
				},
				"required": []string{"code"},
			},
			Perm:    PermConfirm, // 任意脚本执行：完全用户确认级
			Execute: executeBrowserEvaluate,
		},
		{
			Name: "browser_new_tab",
			Description: "新建一个浏览器标签页并切换为活跃页（多标签支持，2026-09-12 新增）。\n" +
				"用于需要同时对比多个页面/保持一个登录态页面再开新页面的场景；各标签页共享同一浏览器实例与登录态。\n" +
				"【返回】新标签页序号（后续 browser_switch_tab/browser_close_tab 使用）。\n" +
				"【调用示例】`{}`",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
			Danger:     false,
			Execute:    executeBrowserNewTab,
		},
		{
			Name: "browser_list_tabs",
			Description: "列出当前浏览器全部标签页（序号 / URL / 标题，► 标记活跃页）。\n" +
				"用于查看当前开了哪些页面，再用 browser_switch_tab 切换。\n" +
				"【调用示例】`{}`",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
			Danger:     false,
			Execute:    executeBrowserListTabs,
		},
		{
			Name: "browser_switch_tab",
			Description: "切换活跃标签页（按序号，序号从 browser_list_tabs 获取）。\n" +
				"【调用示例】`{\"idx\":2}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"idx": map[string]any{"type": "integer", "description": "目标标签页序号（browser_list_tabs 返回的 #N）"},
				},
				"required": []string{"idx"},
			},
			Danger:  false,
			Execute: executeBrowserSwitchTab,
		},
		{
			Name: "browser_close_tab",
			Description: "关闭指定标签页（不传 idx=关闭当前活跃页）；仅剩一个标签页时不允许关闭。\n" +
				"【调用示例】`{}`（关当前页）或 `{\"idx\":1}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"idx": map[string]any{"type": "integer", "description": "要关闭的标签页序号；不传=当前活跃页"},
				},
			},
			Danger:  false,
			Execute: executeBrowserCloseTab,
		},
		{
			Name: "browser_dialogs",
			Description: "查看本次会话**捕获到的全部浏览器 JS 弹窗**（alert / confirm / prompt / beforeunload）。\n" +
				"【为什么用它】浏览器弹窗未处理会**阻塞页面渲染**（页面内容不再更新、后续浏览器操作超时），" +
				"故本工具的浏览器会**自动点\"确定\"关闭**每个弹窗并记录其内容——不需要、也不能人工去点。\n" +
				"【XSS 验证要点】弹窗 message 中出现**你注入的 payload/表达式** ⇒ 浏览器真的执行了那段 JS，" +
				"这是反射型/DOM 型 XSS **验证成功的强证据**（比只看页面文本可靠：文本可能被转义/编码）。" +
				"与注入内容无关的弹窗（站点自带的 alert、登录提示）不能作为漏洞证据。\n" +
				"【何时用】browser_navigate / browser_click / browser_evaluate_js 之后确认 payload 是否真的执行了；" +
				"这些工具的结果里也会自动附带\"本次操作期间捕获的弹窗\"，本工具用于回看整场会话的全部弹窗。\n" +
				"无需参数。\n\n" +
				"【调用示例】`{}`（列出全部弹窗及判定提示）",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
			Danger:     false, // 只读查询
			Execute:    executeBrowserDialogs,
		},
	}
}

// executeBrowserDialogs browser_dialogs 工具（2026-09-17）：
// 列出本会话捕获的全部弹窗（作为 XSS 证据；弹窗本身由标签页监听自动关闭，见 browser_dialog.go）。
func executeBrowserDialogs(ctx context.Context, _ map[string]any, s *Session) ToolResult {
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}
	return ToolResult{Success: true, Output: dialogSummary(bs.allDialogs()), URL: bs.ActiveURL()}
}

// executeBrowserNewTab browser_new_tab 工具
func executeBrowserNewTab(ctx context.Context, _ map[string]any, s *Session) (res ToolResult) {
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	idx := bs.NewTab()
	// 触发标签页创建（chromedp 懒启动，Run 空动作即建页）
	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()
	// 不再吞掉 chromedp 错误（2026-09-17）：浏览器上下文失效/超时时旧实现照样回"已新建标签页"，
	// AI 以为页签已就绪、后续操作全打在旧页上（现象是"点了没反应"且没有任何错误提示）。
	if err := chromedp.Run(opCtx); err != nil {
		return ToolResult{Success: false, Output: "新建标签页失败（浏览器可能已关闭或超时）: " + err.Error() +
			"\n当前标签页：\n" + bs.FormatTabs()}
	}
	return ToolResult{Success: true, Output: fmt.Sprintf("已新建标签页 #%d 并切换为活跃页。\n当前标签页：\n%s", idx, bs.FormatTabs())}
}

// executeBrowserListTabs browser_list_tabs 工具
func executeBrowserListTabs(_ context.Context, _ map[string]any, s *Session) ToolResult {
	if s.Browser == nil {
		return ToolResult{Success: true, Output: "（尚未打开浏览器；先调用 browser_navigate 打开页面）"}
	}
	return ToolResult{Success: true, Output: s.Browser.FormatTabs()}
}

// executeBrowserSwitchTab browser_switch_tab 工具
func executeBrowserSwitchTab(_ context.Context, args map[string]any, s *Session) ToolResult {
	if s.Browser == nil {
		return ToolResult{Success: false, Output: "错误: 尚未打开浏览器"}
	}
	idx := argsGetInt(args, "idx", 0)
	if idx <= 0 {
		return ToolResult{Success: false, Output: "错误: 缺少 idx 参数（目标标签页序号）"}
	}
	if err := s.Browser.SwitchTab(idx); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	return ToolResult{Success: true, Output: fmt.Sprintf("已切换到标签页 #%d。\n%s", idx, s.Browser.FormatTabs()), URL: s.Browser.ActiveURL()}
}

// executeBrowserCloseTab browser_close_tab 工具
func executeBrowserCloseTab(_ context.Context, args map[string]any, s *Session) ToolResult {
	if s.Browser == nil {
		return ToolResult{Success: false, Output: "错误: 尚未打开浏览器"}
	}
	idx := argsGetInt(args, "idx", 0)
	if err := s.Browser.CloseTab(idx); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	return ToolResult{Success: true, Output: "标签页已关闭。\n" + s.Browser.FormatTabs(), URL: s.Browser.ActiveURL()}
}

// browserTab 单个浏览器标签页（一个 chromedp 目标/target）
type browserTab struct {
	idx    int
	id     string // CDP target id：标签页的**稳定身份**（首次成功 Run 后回填，用于判断是否被外部关闭）
	ctx    context.Context
	cancel context.CancelFunc
	url    string
	title  string
	// readyMu/ready（2026-09-17）：target 是否已用**标签页长寿命 ctx** 附着完成。
	// 见 withBrowserTimeout 的修复说明——首次 Run 会把 target 事件循环绑在该 ctx 上，
	// 若那次 Run 用"单次操作超时"的子 ctx，工具一返回 target 就死了。
	readyMu sync.Mutex
	ready   bool
}

// BrowserSession 任务级浏览器会话：一个浏览器实例 + 多个标签页。
//
// 2026-09-12 修复「有头浏览器显示一下就消失」：
// 旧实现给标签页上下文叠加了 `context.WithTimeout(Browser.TimeoutSec)`（默认 60s）——
// 那是"单次操作超时"的配置，却被当成标签页**总寿命**：60s 一到 chromedp 关闭标签页，
// 单标签情况下整个浏览器窗口随之消失，AI 会话却还在跑（用户看不到后续过程）。
// 现标签页不再设固定超时，生命周期 = 整个 AI 会话（任务结束时 releaseBrowser 统一关闭）；
// 单次操作超时仍由 withBrowserTimeout 逐次施加（语义不变）。
type BrowserSession struct {
	mu         sync.Mutex
	inst       *browserInstance   // 所属共享浏览器实例（2026-09-13：由进程级池分配/复用；关闭时release）
	parentCtx  context.Context    // 浏览器实例上下文（ExecAllocator）——共享模式下由实例持有
	browserCtx context.Context    // 浏览器实例（标签页的父上下文）
	cancelAll  context.CancelFunc // 释放浏览器实例；共享模式下为 nil（实例由池统一关闭）
	tabs       []*browserTab      // 本会话的全部标签页（按创建顺序）
	active     *browserTab        // 当前操作的标签页
	nextIdx    int                // 标签页序号自增（从 1 开始）
	targetURL  string             // 活跃标签页 URL（兼容既有工具读取）
	// dialogs / onDialog（2026-09-17）：「浏览器 JS 弹窗」自动关闭与取证。
	// 弹窗不处理会**阻塞渲染进程**（页面内容不再更新、后续浏览器操作全部超时），故每个标签页
	// 注册 CDP 监听自动点掉，并把弹窗内容作为 XSS 证据回传（见 browser_dialog.go）。
	dialogs  *dialogRecorder
	onDialog func(BrowserDialog)
	// traffic（2027-01-01）：流量监控钩子（见 browser_traffic.go）；nil = 不监控
	traffic *browserTrafficHooks
}

// effectiveHeadless 计算本会话浏览器是否以无头运行（2026-09-13 重定义）。
// 策略：全局 AI 设置「无头模式」是**总开关**——勾选则任何会话都不弹窗口（含任务级浏览器操控模式）；
// 未勾选时允许出现可见窗口（任务级「优先使用浏览器操控请求」会在会话开始时主动拉起有头窗口）。
//
// 2026-09-15：改读**实时配置**——设置页改完保存即对运行中会话的下一次浏览器操作生效
// （此前锁在创建时快照，用户改了只对新任务有效）。注意对**已创建**的实例不追溯：
// 共享实例池按 key（含 headless）复用，已在跑的有头窗口不会被中途关掉，新启动的实例按新值决定。
func (s *Session) effectiveHeadless() bool {
	return s.realtimeBrowserConfig().Headless
}

// realtimeBrowserConfig 本会话生效的浏览器配置：**实时配置优先**，未下发时回落创建时快照。
// 判据与 realtimeAgentConfig 一致（liveConfigReady，不看字段值是否全 0），
// 使「设置页改了浏览器参数（无头/超时/UA/Chrome 路径）保存」对运行中会话即生效。
func (s *Session) realtimeBrowserConfig() conf.AiBrowserConfig {
	if s.liveConfig != nil && (s.liveConfigReady == nil || s.liveConfigReady()) {
		return s.liveConfig().Browser
	}
	return s.Config.Browser
}

// prewarmBrowser 会话预热浏览器（2026-09-13 重定义）：
// 仅当任务勾选「优先使用浏览器操控请求」（PreferBrowserControl）且全局未强制无头时，
// 在会话开始即拉起**有头**浏览器窗口——用户能直观看到 AI 在操控浏览器，AI 也会优先走 browser_* 工具。
// 未勾选该开关时以 http_request 为主，不主动弹窗（浏览器仍可按需惰性创建）。
// 尽力而为：Chrome 缺失/启动失败只记日志，不阻断任务（AI 会退回 http_request）。
func (s *Session) prewarmBrowser(ctx context.Context) {
	if !s.Task.TaskLevel || !s.Task.PreferBrowserControl || s.effectiveHeadless() {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-01"}, "", s.Task.SessionId, r)
		}
	}()
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-02"}, "", s.Task.SessionId, err)
		return
	}
	if err := chromedp.Run(bs.browserCtx); err != nil {
		conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-03"}, "", s.Task.SessionId, err)
		return
	}
	// 第一个标签页直接打开任务入口 URL（2026-09-13）：避免用户看到空白 about:blank；
	// 失败只记日志不阻断任务（AI 仍可自行 browser_navigate）。复用的是浏览器自带目标，
	// 因此不会额外产生一个空白标签页。
	if seed := firstSeedURL(s.Task.SeedUrls); seed != "" {
		tab := bs.activeTab()
		opCtx, cancel := context.WithTimeout(tab.ctx, time.Duration(s.browserTimeoutSec())*time.Second)
		if err := chromedp.Run(opCtx, chromedp.Navigate(seed), chromedp.Sleep(500*time.Millisecond)); err != nil {
			conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-04"}, "", s.Task.SessionId, seed, err)
		} else {
			bs.UpdateActiveURL(seed)
			conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-05"}, "", s.Task.SessionId, seed)
		}
		cancel()
	}
	conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-06"}, "", s.Task.SessionId)
}

// firstSeedURL 取任务种子 URL 列表中第一个非空项（无则返回空串）。
func firstSeedURL(seeds []string) string {
	for _, u := range seeds {
		if v := strings.TrimSpace(u); v != "" {
			return v
		}
	}
	return ""
}

// acquireBrowser 获取本会话的 BrowserSession（标签页管理器）。
//
// 2026-09-13：底层 Chrome 改为**进程级共享实例池**（browser_pool.go）——按
// (代理, UA, Chrome路径, 无头) 分组，同组会话共享一个 Chrome，各自只持有自己的标签页；
// 单实例共享会话数受 browser.maxSessionsPerInstance 限制（超出自动再起实例）。
// 标签页仍懒创建，不在此处建页。
func (s *Session) acquireBrowser(ctx context.Context) (*BrowserSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.Browser != nil {
		return s.Browser, nil
	}

	// 2026-09-15：浏览器参数（UA/Chrome 路径/无头）改读实时配置——设置页保存后，
	// 新启动的实例即按新参数组装 key（已在跑的同 key 实例继续复用，不会中途重建）。
	cfg := s.realtimeBrowserConfig()
	key := browserInstanceKeyOf(s.Task.TaskProxy, cfg.UserAgent, cfg.ChromePath, s.effectiveHeadless())

	conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-07"}, "",
		s.Task.SessionId, key.String(), cfg.TimeoutSec)

	inst, err := acquireBrowserInstance(ctx, key, browserMaxSessionsPerInstance())
	if err != nil {
		return nil, err
	}

	s.Browser = &BrowserSession{
		inst:       inst,
		parentCtx:  inst.allocCtx,
		browserCtx: inst.browserCtx,
		// cancelAll 留空：实例由池统一关闭（引用计数 + 空闲超时），会话结束不直接关 Chrome
		dialogs: newDialogRecorder(),
		// 弹窗被自动关闭时推一条 GUI observation：用户在「会话过程」里能看到
		// "浏览器弹窗已捕获并关闭"，AI 也能据此把弹窗当成 XSS 证据（见 browser_dialog.go）。
		// 注意：回调在 chromedp 事件协程里执行，不持会话锁；SendProgress 会走 TCP，故不做重活。
		onDialog: func(d BrowserDialog) {
			s.SendProgress(conf.AiEventObservation, formatDialogObservation(d), "", "", d.URL, "", "")
		},
	}
	// 流量拦截监控钩子（2027-01-01，browser_traffic.go）：页面自己发起的请求入流水 / 网络层阻断
	s.attachBrowserTraffic(s.Browser)
	return s.Browser, nil
}

// releaseBrowser 释放任务浏览器资源（任务结束时调用）：关闭全部标签页 + 浏览器实例
func (s *Session) releaseBrowser() {
	s.mu.Lock()
	bs := s.Browser
	s.Browser = nil
	s.mu.Unlock()
	if bs != nil {
		bs.CloseAll()
		conf.LogDebug(conf.LogOption{LangKey: "ai.ToolBrowser-08"}, "", s.Task.SessionId)
	}
}

// addTabLocked 新建标签页并设为活跃（调用方需持 bs.mu）。
//
// 第一个标签页优先**复用浏览器启动时自带的目标**（实例的 about:blank）：否则 Chrome 会多出一个
// 永久空白的标签页（用户实测「第一个 tab 页面永远是空白」）。该目标在**实例级**只能被认领一次
// （browserInstance.claimPrimary）——多会话共享同一实例时，只有首个会话能认领，其它会话新建标签页，
// 从而既消除空白页、又保证会话之间不共用页面。复用页的 cancel 为 nil（不单独关闭）。
func (bs *BrowserSession) addTabLocked() *browserTab {
	var ctx context.Context
	var cancel context.CancelFunc

	if len(bs.tabs) == 0 {
		if bs.inst != nil {
			// 共享实例：认领浏览器自带目标（首个会话成功，后续会话拿不到 → 走新建）
			if p, ok := bs.inst.claimPrimary(); ok {
				ctx = p
			}
		} else if bs.browserCtx != nil {
			// 无实例（单元测试/独立用法）：首个标签页直接复用传入上下文
			ctx = bs.browserCtx
		}
	}
	if ctx == nil {
		ctx, cancel = chromedp.NewContext(bs.browserCtx)
	}

	bs.nextIdx++
	t := &browserTab{idx: bs.nextIdx, ctx: ctx, cancel: cancel}
	bs.tabs = append(bs.tabs, t)
	bs.active = t
	// 2026-09-17：本标签页接管 JS 弹窗（自动关闭 + 记录为 XSS 证据）。
	// 每个标签页一个监听：事件按 CDP session 分派，不会串到同实例的其它会话标签页。
	if bs.dialogs == nil {
		bs.dialogs = newDialogRecorder()
	}
	installDialogAutoDismiss(t.ctx, t.idx, bs.dialogs, bs.onDialog)
	// 2027-01-01：流量监控 +（开关开启时）网络层拦截，必须早于该标签页的首次导航
	installTrafficMonitor(t.ctx, t.idx, bs.traffic)
	return t
}

// activeTab 返回活跃标签页；无则懒创建第一个（保证所有既有工具可用）
func (bs *BrowserSession) activeTab() *browserTab {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.active == nil {
		return bs.addTabLocked()
	}
	return bs.active
}

// NewTab 新建标签页并设为活跃，返回序号
func (bs *BrowserSession) NewTab() int {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.addTabLocked().idx
}

// ActiveIndex 当前活跃标签页序号（0=尚无）
func (bs *BrowserSession) ActiveIndex() int {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.active == nil {
		return 0
	}
	return bs.active.idx
}

// SwitchTab 切换活跃标签页（按序号），序号不存在或被外部关闭返回错误。
// 切换前先用真实目标列表校正，避免切到用户已手动关闭的标签页。
func (bs *BrowserSession) SwitchTab(idx int) error {
	bs.syncTabs()
	bs.mu.Lock()
	defer bs.mu.Unlock()
	for _, t := range bs.tabs {
		if t.idx == idx {
			bs.active = t
			return nil
		}
	}
	return fmt.Errorf("标签页 #%d 不存在或已被关闭（用 browser_list_tabs 查看当前标签页）", idx)
}

// CloseTab 关闭指定标签页（idx<=0 表示当前活跃页）；最后一个标签页不允许关闭（返回错误提示）。
// 关闭前先用真实目标列表校正：用户已手动关闭的标签页会被剔除并给出明确提示，而不是误报"不存在"。
func (bs *BrowserSession) CloseTab(idx int) error {
	removed := bs.syncTabs()
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.tabs) <= 1 {
		return fmt.Errorf("仅剩一个标签页，不关闭（可用 browser_navigate 复用当前页）")
	}
	if idx <= 0 && bs.active != nil {
		idx = bs.active.idx
	}
	for i, t := range bs.tabs {
		if t.idx != idx {
			continue
		}
		if t.cancel == nil {
			// 首个标签页复用浏览器自带目标，无法单独关闭（关了会连带关闭整个浏览器实例）
			return fmt.Errorf("首个标签页不可关闭，请直接用 browser_navigate 复用它，或对其它标签页操作")
		}
		t.cancel() // 关闭该标签页
		bs.tabs = append(bs.tabs[:i], bs.tabs[i+1:]...)
		if bs.active == t {
			// 活跃页被关：切到剩余的第一个
			bs.active = bs.tabs[0]
		}
		return nil
	}
	if removed > 0 {
		return fmt.Errorf("标签页 #%d 已被关闭（可能由用户手动关闭，已自动从列表移除）；用 browser_list_tabs 查看当前标签页", idx)
	}
	return fmt.Errorf("标签页 #%d 不存在（用 browser_list_tabs 查看当前标签页）", idx)
}

// CloseAll 结束本会话的浏览器使用：关闭本会话的全部标签页，并把共享实例交还实例池。
//
// 共享模式下**不直接关闭 Chrome**——归零由池按空闲超时处理（前后紧邻的任务可复用同一窗口）；
// 未接池的独立实例（测试/旧用法）仍由 cancelAll 关闭。
// 首个标签页若复用了浏览器自带目标（cancel==nil），此处不关闭，也不做处理：它属于实例，
// 由实例销毁时统一释放；下次请求浏览器会自动新建标签页。
func (bs *BrowserSession) CloseAll() {
	bs.mu.Lock()
	tabs := bs.tabs
	bs.tabs = nil
	bs.active = nil
	bs.targetURL = ""
	cancelAll := bs.cancelAll
	inst := bs.inst
	bs.mu.Unlock()

	for _, t := range tabs {
		if t.cancel != nil {
			t.cancel()
		}
	}
	if inst != nil {
		releaseBrowserInstance(inst) // 引用计数 -1（归零后延迟关闭）
		return
	}
	if cancelAll != nil {
		cancelAll()
	}
}

// UpdateActiveURL 更新活跃标签页的 URL/标题（navigate 后调用）
func (bs *BrowserSession) UpdateActiveURL(u string) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.targetURL = u
	if bs.active != nil {
		bs.active.url = u
	}
}

// UpdateActiveTitle 记录活跃标签页标题（navigate 后调用，供 browser_list_tabs 展示）
func (bs *BrowserSession) UpdateActiveTitle(t string) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.active != nil {
		bs.active.title = t
	}
}

// ActiveURL 活跃标签页 URL（无则回退记录值）
func (bs *BrowserSession) ActiveURL() string {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.active != nil && bs.active.url != "" {
		return bs.active.url
	}
	return bs.targetURL
}

// FormatTabs 标签页清单文本（供 browser_list_tabs）
// FormatTabs 标签页清单文本（供 browser_list_tabs / 各操作回显）。
//
// 展示前先用真实目标列表校正：用户在有头窗口里手动关闭的标签页会被自动剔除，
// 因此清单始终与实际打开的标签页一致。序号（#N）一经分配即稳定、不重排——
// 关闭 #1 后剩余仍显示 #2/#3，AI 按序号引用不会错位。
func (bs *BrowserSession) FormatTabs() string {
	bs.syncTabs()
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.tabs) == 0 {
		return "（尚未打开任何标签页）"
	}
	var sb strings.Builder
	for _, t := range bs.tabs {
		mark := "  "
		if bs.active == t {
			mark = "► "
		}
		u := t.url
		if u == "" {
			u = "(空白页)"
		}
		ti := t.title
		if ti != "" {
			ti = " 标题=" + ti
		}
		sb.WriteString(fmt.Sprintf("%s#%d %s%s\n", mark, t.idx, u, ti))
	}
	return strings.TrimRight(sb.String(), "\n")
}

// withBrowserTimeout 为单次浏览器操作设置超时（基于**活跃标签页**上下文派生；
// 标签页本身无固定超时，生命周期为整个任务）。
//
// 2026-09-17 关键修复：派生超时前先 `ensureTargetAttached(tab)`。
// 背景（真实浏览器用例暴露）：chromedp 在**第一次 Run** 时创建/附着 target，并把 target 的事件循环
// 绑在那个 ctx 上（`go c.Target.run(ctx)`，ctx 一取消循环就 return）。而工具层传入的第一次 Run
// 用的是**单次操作超时**的子 ctx（本函数返回的那个），于是"工具一返回 → defer cancel() → target
// 事件循环退出 → 后续所有命令都收不到响应，直到各自的 ctx 超时"——表现为**第一次调用正常、
// 之后每次都是 context canceled**（现象与"浏览器内容不更新/总是失败"一致，且会周期性触发
// ResetTabs 自愈后又坏一轮）。修法：先用**标签页长寿命 ctx** 做一次空 Run 把 target 附着好，
// 让 target 的寿命 = 标签页寿命；单次操作超时仍由本函数派生，语义不变。
func (bs *BrowserSession) withBrowserTimeout(sec int) (context.Context, context.CancelFunc) {
	tab := bs.activeTab()
	bs.ensureTargetAttached(tab)
	if sec <= 0 {
		sec = 60
	}
	return context.WithTimeout(tab.ctx, time.Duration(sec)*time.Second)
}

// ensureTargetAttached 用标签页长寿命上下文完成一次空 Run，使 chromedp target 的事件循环
// 绑定在长寿命 ctx 上（见 withBrowserTimeout 注释）。一次性、幂等；失败不缓存（下次重试）。
func (bs *BrowserSession) ensureTargetAttached(tab *browserTab) {
	if tab == nil {
		return
	}
	tab.readyMu.Lock()
	defer tab.readyMu.Unlock()
	if tab.ready {
		return
	}
	// 首次 Run 会拉起浏览器（若未启动）+ 附着 target + 使能各 CDP 域，耗时可能上百毫秒，
	// 这一步刻意**不设超时**：它必须在标签页自己的 ctx 上完成（设超时就把 target 绑死在短命 ctx 上）。
	if err := chromedp.Run(tab.ctx, chromedp.ActionFunc(func(context.Context) error { return nil })); err != nil {
		conf.LogInfo(conf.LogOption{LangKey: "ai.ToolBrowser-09"}, "", tab.idx, err)
		return
	}
	tab.ready = true
}

// browserOpTimedOut 判断浏览器操作是否因超时/取消失败（页面加载卡死的典型表现）。
func browserOpTimedOut(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// ResetTabs 重建全部标签页（浏览器操作超时后的**自愈**）。
//
// 背景（2026-09-13 用户实测「browser 总是失败」）：`chromedp.Navigate` 会等待页面 load 事件；
// 当目标页面服务端长时间不返回（例如把命令注入到 ping/诊断类接口，服务端命令阻塞）时导航超时，
// 而该标签页仍处于 loading 状态——后续所有 chromedp.Run 都会继续等待同一加载中的页面而超时，
// 连锁表现为「导航失败/截图失败 context deadline exceeded」反复出现。重建标签页即可立即恢复。
func (bs *BrowserSession) ResetTabs() {
	bs.mu.Lock()
	tabs := bs.tabs
	bs.tabs = nil
	bs.active = nil
	bs.nextIdx = 0
	bs.targetURL = ""
	bs.mu.Unlock()
	for _, t := range tabs {
		if t.cancel != nil {
			t.cancel()
			continue
		}
		// 首个标签页复用浏览器自带目标，不能 cancel（会关闭整个浏览器实例）：
		// 用一次带短超时的 about:blank 导航打断卡住的加载，下次 browser_navigate 复用它。
		rctx, rcancel := context.WithTimeout(bs.browserCtx, 5*time.Second)
		_ = chromedp.Run(rctx, chromedp.Navigate("about:blank"))
		rcancel()
	}
}

// browserOpFailed 统一处理浏览器操作失败：超时 → 重置**当前**标签页；目标被外部关闭 → 丢弃死标签页。
// 返回 true 表示已做自愈（调用方可追加提示）。
//
// 2026-09-14 收窄：超时不再 ResetTabs（清空全部标签页）——那会把之前正常打开的页面一起丢掉，
// 之后 browser_screenshot 只能在空白页上截图（用户实测截图纯白）。改为只重置当前标签页。
func (bs *BrowserSession) browserOpFailed(err error) bool {
	if browserOpTimedOut(err) {
		bs.ResetActiveTab()
		return true
	}
	if isTargetGoneErr(err) {
		bs.dropDeadTabs()
		return true
	}
	return false
}

// ResetActiveTab 只重建**当前活跃标签页**（超时自愈用）。
//   - 非首个标签页：直接 cancel 并从列表移除，活跃页置空（下次操作自动新建）；
//   - 首个标签页复用了浏览器自带目标（cancel==nil，不能关闭）：用 about:blank 打断卡住的加载。
func (bs *BrowserSession) ResetActiveTab() {
	bs.mu.Lock()
	t := bs.active
	bs.mu.Unlock()
	if t == nil {
		return
	}
	if t.cancel != nil {
		t.cancel()
		bs.mu.Lock()
		for i, x := range bs.tabs {
			if x == t {
				bs.tabs = append(bs.tabs[:i], bs.tabs[i+1:]...)
				break
			}
		}
		bs.active = nil
		bs.mu.Unlock()
		return
	}
	rctx, rcancel := context.WithTimeout(bs.browserCtx, 5*time.Second)
	_ = chromedp.Run(rctx, chromedp.Navigate("about:blank"))
	rcancel()
	bs.UpdateActiveURL("")
}

// isTargetGoneErr 判断错误是否为「标签页目标已不存在」——用户在有头窗口里手动关闭了标签页、
// 页面崩溃、或 CDP 会话分离。这类错误不应被当作"浏览器坏了"，而应把该标签页从列表剔除。
func isTargetGoneErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, k := range []string{
		"target closed", "target crashed", "no such target", "target not found",
		"detached", "session closed", "inspector.detached",
	} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// livePageTargets 查询共享浏览器当前所有 page 目标 id。
//
// 注意（共享实例）：返回值会**包含其它会话的标签页**——本函数只用于判断「本会话自己的标签页
// 是否还活着」，绝不据此认领他人标签页，避免会话之间互相干扰。查询失败返回 nil（跳过本轮校正）。
func (bs *BrowserSession) livePageTargets() map[string]bool {
	if bs.browserCtx == nil {
		return nil
	}
	if chromedp.FromContext(bs.browserCtx) == nil {
		// 非 chromedp 上下文（单元测试/异常状态）：不做校正，避免误剔除
		return nil
	}
	infos, err := chromedp.Targets(bs.browserCtx)
	if err != nil {
		return nil
	}
	m := make(map[string]bool, len(infos))
	for _, in := range infos {
		if string(in.Type) == "page" {
			m[string(in.TargetID)] = true
		}
	}
	return m
}

// tabIDLocked 取标签页的 CDP target id（首次成功 Run 后由 chromedp 绑定；未绑定返回空串）。
func (bs *BrowserSession) tabIDLocked(t *browserTab) string {
	if t == nil {
		return ""
	}
	if t.id != "" {
		return t.id
	}
	if c := chromedp.FromContext(t.ctx); c != nil && c.Target != nil {
		t.id = string(c.Target.TargetID)
	}
	return t.id
}

// reconcileLocked 用真实目标列表校正本会话标签页（调用方须持 bs.mu）：
// 丢弃已被用户手动关闭（目标消失）的标签页；活跃页丢失则置空，交由 activeTab 下次重建。
// 返回被丢弃数量。
func (bs *BrowserSession) reconcileLocked(live map[string]bool) int {
	if live == nil {
		return 0
	}
	kept := make([]*browserTab, 0, len(bs.tabs))
	removed := 0
	lostActive := false
	for _, t := range bs.tabs {
		id := bs.tabIDLocked(t)
		// id 为空 = 尚未产生真实目标（从未成功 Run），无法核对 → 保留
		if id != "" && !live[id] {
			if bs.active == t {
				lostActive = true
			}
			removed++
			continue
		}
		kept = append(kept, t)
	}
	bs.tabs = kept
	if lostActive {
		bs.active = nil
	}
	return removed
}

// syncTabs 校正本会话标签页列表（管理/展示类操作前调用：列表、切换、关闭）。
func (bs *BrowserSession) syncTabs() int {
	live := bs.livePageTargets()
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.reconcileLocked(live)
}

// dropDeadTabs 目标消失后的自愈入口（操作报「目标已关闭」时调用）。
func (bs *BrowserSession) dropDeadTabs() int {
	return bs.syncTabs()
}

// executeBrowserNavigate browser_navigate 工具
func executeBrowserNavigate(ctx context.Context, args map[string]any, s *Session) (res ToolResult) {
	rawURL := strings.TrimSpace(argsGetString(args, "url"))
	if rawURL == "" {
		return ToolResult{Success: false, Output: "错误: url 参数为空"}
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "http://" + rawURL
	}
	if err := CheckURLAllowed(rawURL, s.Task.TargetScope); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}

	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	var title string
	var currentURL string
	// 任务全局 Cookie + 自定义协议头注入（2026-08-29）：必须在首次导航请求发出前生效
	var preActions []chromedp.Action
	if hdrs := parseHeaderLinesToMap(parseHeaderLines(s.Task.TaskHeaders)); len(hdrs) > 0 {
		preActions = append(preActions, chromedp.ActionFunc(func(ctx context.Context) error {
			// chromedp v0.13 无 chromedp.Headers，改用 CDP Network.setExtraHTTPHeaders
			h := make(network.Headers, len(hdrs))
			for k, v := range hdrs {
				h[k] = v
			}
			return network.SetExtraHTTPHeaders(h).Do(ctx)
		}))
	}
	if ck := parseCookieString(s.Task.TaskCookies); len(ck) > 0 {
		preActions = append(preActions, setBrowserCookies(ck, rawURL))
	}

	actions := append(preActions, navigateNoWait(rawURL))
	if err := chromedp.Run(opCtx, actions...); err != nil {
		msg := "错误: 导航失败 " + err.Error()
		if bs.browserOpFailed(err) {
			msg += "（导航无法完成，已重置当前标签页；该 URL 可能服务端长时间不返回——如 ping/诊断类接口执行阻塞命令，建议改用 http_request 或稍后重试）"
		}
		return ToolResult{Success: false, Output: msg, URL: rawURL}
	}

	// 有界等待 DOM 就绪 + 读取：**不等完整 load**，加载不完也返回当前可用内容，
	// 这样阻塞型页面最多花 navReadyBudget（8s）而不是整体超时（默认 60s），也不触发标签页重置。
	readyCtx, readyCancel := context.WithTimeout(opCtx, navReadyBudget)
	readyErr := chromedp.Run(readyCtx, chromedp.WaitReady("body", chromedp.ByQuery))
	text := bs.getText(readyCtx)
	_ = chromedp.Run(readyCtx,
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Title(&title),
		chromedp.Location(&currentURL),
	)
	// 真实渲染后的 DOM 学习（2026-09-21）：SPA 的写按钮链接只有把页面真正跑起来才拿得到。
	// 必须用 readyCtx（还没 cancel）读 outerHTML；工具结果里只有 innerText，没有 href。
	if currentURL == "" {
		currentURL = rawURL
	}
	s.learnWriteLinksFromRenderedDOM(readyCtx, currentURL)
	readyCancel()

	if currentURL == "" {
		currentURL = rawURL
	}
	bs.UpdateActiveURL(currentURL)
	bs.UpdateActiveTitle(title)

	note := ""
	if readyErr != nil {
		note = fmt.Sprintf("\n（注意：页面未在 %d 秒内完成加载，可能是阻塞型/慢接口；已返回当前可用内容。请改用 http_request，或稍后用 browser_get_text/browser_screenshot 重试；不要反复 browser_navigate 同一 URL）",
			int(navReadyBudget/time.Second))
	}

	// AI 请求 Hook（2026-09-20）：命中规则时把这次导航作为一条 AI 请求记录回传控制器。
	// 报文是**模拟构建**的——浏览器导航由内核发起，AiAgent 拿不到其原始报文，
	// 而用户在诉求里明确接受这种近似（"浏览器请求那种，只要模拟构建请求的数据包其实就可以了"）：
	// 请求侧按最终 URL 合成 GET（含 Host/UA），响应侧只写"导航结果 + 标题/正文摘要"，
	// **不伪造 `HTTP/1.1 200 OK`** 这类不存在的事实。捕获失败不影响导航结果（旁路观测）。
	navDetail := fmt.Sprintf("标题: %s\n正文摘要: %s", title, truncateText(text, 500))
	if readyErr != nil {
		navDetail += "\n（页面未在预算内完成加载，返回的是当前可用内容）"
	}
	s.captureAiHook("browser_navigate",
		buildBrowserNavigateRequest(currentURL),
		buildBrowserNavigateResponse(true, navDetail),
		aiHookMeta{Method: "GET", URL: currentURL})

	return ToolResult{Success: true, Output: fmt.Sprintf("页面标题: %s\n当前 URL: %s\n页面文本:\n%s%s", title, currentURL, text, note), URL: currentURL}
}

// navigateNoWait 发起导航但**不等待 load 事件**（2026-09-14 根因修复）。
//
// chromedp.Navigate 会阻塞到页面 load 完成：目标若是阻塞型/慢接口（命令执行、ping/诊断、
// 下载、长轮询、SSE），导航会一直等到单次操作超时（默认 60s），超时又触发标签页重置 →
// 后续操作在空白页上继续失败（用户实测「导航失败 context deadline exceeded」反复出现、
// 且截图纯白）。改用 cdproto 的 Page.navigate 立即返回，由调用方做短预算的 DOM 就绪等待。
func navigateNoWait(rawURL string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		_, _, _, _, err := page.Navigate(rawURL).Do(ctx)
		return err
	})
}

// isBlankBrowserPage 判断标签页是否没有真实页面（空 / 未导航 / about:blank / 内部页）。
func isBlankBrowserPage(u string) bool {
	s := strings.ToLower(strings.TrimSpace(u))
	if s == "" {
		return true
	}
	for _, p := range []string{"about:", "chrome://", "edge://", "devtools://"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// blankPageHint 当前标签页为空页时返回给用户的提示（空串=有真实页面可操作）。
// 用于在 get_text/click/input/evaluate_js/screenshot 前拦下"在空白页上操作"——
// 旧行为是每次都等到单次操作超时（60s）才失败，浪费轮次与时间。
func (bs *BrowserSession) blankPageHint() string {
	if isBlankBrowserPage(bs.ActiveURL()) {
		return "错误: 当前标签页未打开任何页面（多为上次导航失败/超时后被重置的空白页）。请先用 browser_navigate 打开目标 URL，再执行本操作。"
	}
	return ""
}

// executeBrowserScreenshot browser_screenshot 工具（JPEG 压缩，质量 70，约几十 KB）
func executeBrowserScreenshot(ctx context.Context, _ map[string]any, s *Session) (res ToolResult) {
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	if h := bs.blankPageHint(); h != "" {
		return ToolResult{Success: false, Output: h}
	}

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	var buf []byte
	err = chromedp.Run(opCtx, chromedp.FullScreenshot(&buf, 60))
	if err != nil {
		msg := "错误: 截图失败 " + err.Error()
		if bs.browserOpFailed(err) {
			msg += "（页面卡死，已重置当前标签页；请重新 browser_navigate 后再截图）"
		}
		return ToolResult{Success: false, Output: msg}
	}

	return ToolResult{
		Success:    true,
		Output:     fmt.Sprintf("截图成功（%d 字节），已随本条消息展示在 GUI", len(buf)),
		Screenshot: base64.StdEncoding.EncodeToString(buf),
		URL:        bs.ActiveURL(),
	}
}

// executeBrowserGetText browser_get_text 工具
func executeBrowserGetText(ctx context.Context, _ map[string]any, s *Session) (res ToolResult) {
	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	if h := bs.blankPageHint(); h != "" {
		return ToolResult{Success: false, Output: h}
	}

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	text := bs.getText(opCtx)
	return ToolResult{Success: true, Output: text, URL: bs.ActiveURL()}
}

// getText 内部读取页面可见文本（截断 maxObservationBody）
func (bs *BrowserSession) getText(opCtx context.Context) string {
	var text string
	err := chromedp.Run(opCtx, chromedp.Text(`body`, &text, chromedp.NodeVisible, chromedp.ByQuery))
	if err != nil {
		return "(读取页面文本失败: " + err.Error() + ")"
	}
	if text == "" {
		text = "(页面可见文本为空，可能是纯 JS 应用，可用 browser_evaluate_js 读取 DOM)"
	}
	return truncateText(text, maxObservationBody)
}

// executeBrowserClick browser_click 工具
func executeBrowserClick(ctx context.Context, args map[string]any, s *Session) (res ToolResult) {
	selector := argsGetString(args, "selector")
	if selector == "" {
		return ToolResult{Success: false, Output: "错误: selector 参数为空"}
	}

	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	if h := bs.blankPageHint(); h != "" {
		return ToolResult{Success: false, Output: h}
	}

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	err = chromedp.Run(opCtx, chromedp.Click(selector, chromedp.NodeVisible, chromedp.ByQuery))
	if err != nil {
		bs.browserOpFailed(err)
		return ToolResult{Success: false, Output: "错误: 点击失败 " + err.Error() + "（确认选择器存在且元素可见）"}
	}
	// 点击常常就是 SPA 的路由跳转/展开菜单——渲染后的 DOM 变了，重新学一遍写链接
	s.learnWriteLinksFromRenderedDOM(opCtx, bs.ActiveURL())
	return ToolResult{Success: true, Output: "已点击元素: " + selector + "，可用 browser_get_text / browser_screenshot 查看结果", URL: bs.ActiveURL()}
}

// learnWriteLinksFromRenderedDOM 在**真实渲染后的 DOM** 上抽一遍写操作链接（2026-09-21）。
//
// 为什么必须在浏览器里做：SPA 的链接与按钮由 JS 生成/改写，静态 HTML 里根本没有
// （响应常常只是个空壳 `<div id="app"></div>`）。HTML 解析 + JS 字面量抽取能覆盖一部分，
// 但拼出来的 URL（`'/api/'+id`）、组件库动态渲染的菜单都抽不到——只有把页面真正跑起来、
// 读渲染后的 outerHTML 才拿得到。这就是"JS 渲染"这一环在可行位置的落地：
// 扫描节点侧要对全量被动流量跑（几千个页面逐个渲染不可接受），而 AI 只渲染它真正打开的页面，
// 成本天然可控。
//
// 成本控制：只在启用了写链接枚举规则时才取 DOM；失败静默跳过（学习是旁路，不影响导航/点击结果）。
func (s *Session) learnWriteLinksFromRenderedDOM(ctx context.Context, pageURL string) {
	if s == nil || pageURL == "" {
		return
	}
	scanFilterMu.RLock()
	cfg := scanFilterCfg
	scanFilterMu.RUnlock()
	if !scanFilterHasLinkRules(cfg) {
		return
	}
	var dom string
	if err := chromedp.Run(ctx, chromedp.OuterHTML("html", &dom, chromedp.ByQuery)); err != nil {
		return
	}
	if n := s.LearnWriteLinksFromBody(pageURL, dom); n > 0 {
		//[AiAgent] 从渲染后的 DOM 学到写链接: 页面=%s 本次新增 %d 条(累计 %d 条)
		s.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-08"}, "", pageURL, n, s.LearnedWriteLinkCount())
	}
}

// executeBrowserInput browser_input 工具
func executeBrowserInput(ctx context.Context, args map[string]any, s *Session) (res ToolResult) {
	selector := argsGetString(args, "selector")
	text := argsGetString(args, "text")
	if selector == "" {
		return ToolResult{Success: false, Output: "错误: selector 参数为空"}
	}

	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	if h := bs.blankPageHint(); h != "" {
		return ToolResult{Success: false, Output: h}
	}

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	err = chromedp.Run(opCtx,
		chromedp.SetValue(selector, text, chromedp.ByQuery), // SetValue = 清空后写入（对 input/textarea 生效）
	)
	if err != nil {
		bs.browserOpFailed(err)
		return ToolResult{Success: false, Output: "错误: 输入失败 " + err.Error()}
	}
	return ToolResult{Success: true, Output: fmt.Sprintf("已向 %s 输入 %d 字符", selector, len(text)), URL: bs.ActiveURL()}
}

// executeBrowserEvaluate browser_evaluate_js 工具
func executeBrowserEvaluate(ctx context.Context, args map[string]any, s *Session) (res ToolResult) {
	code := argsGetString(args, "code")
	if code == "" {
		return ToolResult{Success: false, Output: "错误: code 参数为空"}
	}

	bs, err := s.acquireBrowser(ctx)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 启动浏览器失败 " + err.Error()}
	}

	// 2026-09-17：记下弹窗序号，本次操作结束时把"期间捕获并自动关闭的 JS 弹窗"附到结果里
	// （弹窗不处理会阻塞渲染进程 → 页面内容不再更新、后续操作超时；弹窗内容含注入 payload ⇒ XSS 证据）
	dlgSeq := bs.dialogSeq()
	defer func() { res.Output = bs.withDialogEvidence(dlgSeq, res.Output) }()
	if h := bs.blankPageHint(); h != "" {
		return ToolResult{Success: false, Output: h}
	}

	opCtx, cancel := bs.withBrowserTimeout(s.browserTimeoutSec())
	defer cancel()

	var result any
	err = chromedp.Run(opCtx, chromedp.Evaluate(code, &result))
	if err != nil {
		bs.browserOpFailed(err)
		return ToolResult{Success: false, Output: "错误: JS 执行失败 " + err.Error()}
	}
	jsonBytes, _ := jsonMarshal(result)
	return ToolResult{Success: true, Output: "JS 执行结果: " + truncateText(string(jsonBytes), maxObservationBody), URL: bs.ActiveURL()}
}

// browserTimeoutSec 当前配置的单次浏览器操作超时秒数（2026-09-15 起读实时配置）
func (s *Session) browserTimeoutSec() int {
	return s.realtimeBrowserConfig().TimeoutSec
}

// detectChromePath 按常见安装路径自动探测 Chrome/Edge（Windows/macOS/Linux）
func detectChromePath() string {
	// 用户显式配置优先
	cfg := currentGlobalConfig()
	if cfg.Browser.ChromePath != "" {
		return cfg.Browser.ChromePath
	}

	candidates := make([]string, 0)
	if isWindows() {
		programFiles := os.Getenv("ProgramFiles")
		programFilesX86 := os.Getenv("ProgramFiles(x86)")
		localAppData := os.Getenv("LocalAppData")
		if programFiles != "" {
			candidates = append(candidates,
				programFiles+`\Google\Chrome\Application\chrome.exe`,
				programFiles+`\Microsoft\Edge\Application\msedge.exe`,
			)
		}
		if programFilesX86 != "" {
			candidates = append(candidates,
				programFilesX86+`\Google\Chrome\Application\chrome.exe`,
				programFilesX86+`\Microsoft\Edge\Application\msedge.exe`,
			)
		}
		if localAppData != "" {
			candidates = append(candidates, localAppData+`\Google\Chrome\Application\chrome.exe`)
		}
	} else {
		// Linux/macOS 依赖 PATH 查找
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
			if path, err := exec.LookPath(name); err == nil {
				return path
			}
		}
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		)
	}

	for _, p := range candidates {
		if p != "" && fileExists(p) {
			return p
		}
	}
	return "" // 未找到时 chromedp 会使用自身默认探测逻辑
}

// fileExists 判断文件是否存在
func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// currentGlobalConfig 读取当前全局 AI 配置（快照）
func currentGlobalConfig() conf.AiConfig {
	return Manager.GetConfig()
}

// isWindows 判断是否 Windows 平台
func isWindows() bool {
	return os.PathSeparator == '\\'
}

// setBrowserCookies 构造 CDP 批量设置 Cookie 的 Action（域名取目标 URL host，路径 /）
// 在首次导航前执行，使任务全局 Cookie 对首个请求即生效
func setBrowserCookies(cookies []HeaderPair, rawURL string) chromedp.Action {
	domain := ""
	if u, err := url.Parse(rawURL); err == nil {
		domain = u.Hostname()
	}
	return chromedp.ActionFunc(func(ctx context.Context) error {
		if domain == "" {
			return nil
		}
		for _, c := range cookies {
			if err := network.SetCookie(c.Name, c.Value).WithDomain(domain).WithPath("/").Do(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
