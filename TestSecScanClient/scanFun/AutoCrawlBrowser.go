package scanFun

// AutoCrawlBrowser.go —— 自动化爬虫的无头浏览器引擎（2026-10-24）
//
// ============================================================================
// 定位（用户需求）
// ============================================================================
// 有些站点「直接用 URL 访问」拿不到内容（反爬指纹校验、JS 挑战、SPA 前端渲染、
// 首页 302 链等），必须用真实浏览器访问才能看到链接。爬虫在直接 GET 失败/无产出时
// **智能化回退**到本引擎：用 chromedp 拉起无头 Chrome/Edge 渲染页面，取渲染后的
// DOM 抽链接，产出与直接 GET 同格式的 HttpCapturedFlow（AutoCrawl.go 主引擎复用）。
//
// 2026-11-06 插件接管模式：插件经 wasmApp/app_crawler_takeover 登记接管配置后，
// 本引擎升级为**主引擎**（AutoCrawl.go 每页先渲染、GET 兜底），并新增：
//   - 显式浏览器路径（插件配置 > 环境变量 > 系统候选清单，跨 Win/Linux/macOS）；
//   - 有头/无头切换（chromedp.Flag("headless")，有头需桌面会话，失败自动回退）；
//   - 非 GET 种子「原方法+请求体」页内 fetch 重放（renderWithMethod，被动 MITM
//     勾选的 POST/PUT 端点不再退化成 GET——登录态与会话语义原样保留）。
//
// ============================================================================
// 硬约束
// ============================================================================
//  1. **代理**：任务「安全测试代理设置」（SecTestProxyAddress）通过
//     `--proxy-server` 传给浏览器内核——无论直接 GET 还是浏览器渲染，出网都必须走
//     同一个代理出口（与 AiAgent 浏览器池同款做法，见 aiAgent/browser_pool.go）。
//  2. **找不到 Chrome/Edge 时优雅降级**：本机没有浏览器 → 浏览器路径整体禁用，
//     爬虫退回纯 HTTP GET（与旧版行为完全一致），只在日志里说明一次。
//  3. **渲染成本远高于 GET**：单页 2~5 秒，因此只对「直接 GET 失败/无产出」的页面
//     回退，渲染页数不封顶（2026-10-24 取消，3.797），仅受用户停止信号约束。
//  4. **同源/范围/过滤规则不变**：浏览器渲染拿到的最终地址（含重定向落点）同样要过
//     autoCrawlTask.allow()，渲染页里抽出的每条链接也要过——浏览器不是越界的借口。
//
// ============================================================================
// 生命周期
// ============================================================================
// autoCrawlTask 持有本引擎；首次需要渲染时懒启动浏览器（探测路径 → 拉起实例 →
// about:blank 试探），本轮爬取结束统一 close。每页一个独立 tab，用完即关。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
)

const (
	// autoCrawlBrowserRenderWait DOM 就绪后额外等待 JS 渲染的时间：SPA 首屏脚本
	// 通常在 load 前后几百毫秒内产出链接，1.2 秒覆盖绝大多数站点且不拖慢整体节奏。
	autoCrawlBrowserRenderWait = 1200 * time.Millisecond
	// autoCrawlBrowserBootTimeout 浏览器进程启动 + about:blank 试探的预算。
	autoCrawlBrowserBootTimeout = 15 * time.Second
	// autoCrawlSeedReplayBodyMax 非 GET 种子「原方法+请求体重放」的请求体上限：
	// 超过按普通 GET 渲染（大体积多为文件上传，既无渲染价值又被全局过滤规则重点盯防）。
	autoCrawlSeedReplayBodyMax = 512 << 10
	// 2026-10-24（3.797）取消浏览器渲染页数上限（autoCrawlBrowserMaxPages 已删）：
	// 大站几万个 URL 都可能需要渲染，页数不再封顶；pages 计数保留供完成日志统计。
)

// autoCrawlTakeoverOpts 插件接管配置在爬虫侧的快照（2026-11-06）。
// 取值来源：wasmApp.ActiveCrawlerTakeover()（插件经宿主函数 app_crawler_takeover 登记，
// 平台不解释语义，这里的字段就是内置爬虫消费的全部内容）。Active=false 时爬虫行为
// 与未装插件完全一致（HTTP GET 为主、浏览器智能回退）。
type autoCrawlTakeoverOpts struct {
	Active      bool   //是否接管
	PluginUUID  string //登记方插件（日志归属）
	BrowserPath string //显式浏览器路径；空=自动探测
	Headless    bool   //true=无头（缺省）；false=有头窗口
	ReplayBody  bool   //true=非GET种子按原方法+请求体重放渲染
}

// autoCrawlBrowser 一轮爬取共用的无头浏览器引擎（单实例、顺序渲染、懒启动）。
type autoCrawlBrowser struct {
	proxyAddr string //任务安全测试代理（--proxy-server 原样透传，socks5h:// 归一为 socks5://）
	userAgent string //实例级 UA（起点数据包自带，缺省让 Chrome 用自己的）
	timeout   time.Duration

	chromePath string //解析后的浏览器可执行文件；空 = 本机没有可用浏览器
	disabled   bool   //Chrome 缺失或启动失败：本轮爬取禁用浏览器路径（不再重试）
	pages      int    //已渲染页数（2026-10-24 取消上限，仅完成日志统计用）

	// ── 插件接管配置（2026-11-06）：由 wasmApp.ActiveCrawlerTakeover 快照注入 ──
	headless   bool   //true=无头；false=有头窗口（需桌面会话，启动失败自动回退 HTTP）。仅插件接管时可配，未接管恒无头
	replayBody bool   //true=非GET种子按原方法+请求体经浏览器 fetch 重放渲染
	explicit   string //插件显式指定的浏览器路径；空=自动探测（wasmApp.DetectBrowserPath）

	allocCtx      context.Context
	allocCancel   context.CancelFunc
	browserCtx    context.Context
	browserCancel context.CancelFunc
	bootMu        sync.Mutex
}

// newAutoCrawlBrowser 构造爬虫浏览器引擎（不立即启动；首次 render 才拉起进程）。
func newAutoCrawlBrowser(proxyAddr, userAgent string, timeout time.Duration) *autoCrawlBrowser {
	return newAutoCrawlBrowserOpts(proxyAddr, userAgent, timeout, autoCrawlTakeoverOpts{})
}

// newAutoCrawlBrowserOpts 带插件接管配置的构造入口（2026-11-06）。
// 浏览器路径优先级：插件显式配置 > 环境变量 TSS_AUTO_CRAWL_CHROME > 系统候选清单
// （wasmApp.DetectBrowserPath 统一收口，Windows/Linux/macOS 同一套逻辑）。
func newAutoCrawlBrowserOpts(proxyAddr, userAgent string, timeout time.Duration, to autoCrawlTakeoverOpts) *autoCrawlBrowser {
	path := wasmApp.DetectBrowserPath(to.BrowserPath)
	//有头窗口只属于「插件显式接管」：未接管（Active=false）时 Headless 是零值 false，
	//若原样采用，内置「智能回退」一触发就会在节点桌面上弹出可见浏览器（用户实测：
	// 任务未勾选「优先使用浏览器操控请求」仍弹窗）。故未接管一律无头。
	headless := to.Headless || !to.Active
	return &autoCrawlBrowser{
		proxyAddr:  autoCrawlBrowserProxyFlag(proxyAddr),
		userAgent:  strings.TrimSpace(userAgent),
		timeout:    timeout,
		chromePath: path,
		headless:   headless,
		replayBody: to.ReplayBody,
		explicit:   strings.TrimSpace(to.BrowserPath),
	}
}

// available 浏览器路径是否可用（有浏览器且未被禁用）。
func (b *autoCrawlBrowser) available() bool {
	return b != nil && !b.disabled && b.chromePath != ""
}

// render 用无头浏览器渲染一个页面。
//
// 返回：主文档状态码、响应头、最终地址（重定向落点）、渲染后 HTML、是否成功。
// 失败（启动失败/导航超时/拿不到 DOM）返回 ok=false，调用方按直接 GET 的结果继续。
func (b *autoCrawlBrowser) render(pageURL string, headers http.Header) (int, http.Header, string, []byte, bool) {
	if !b.available() { //2026-10-24 取消渲染页数上限（3.797）
		return 0, nil, "", nil, false
	}
	if err := b.ensureStarted(); err != nil {
		b.disabled = true //启动失败：本轮不再尝试（进程环境问题不会因重试变好）
		//自动化爬虫：无头浏览器启动失败，本轮禁用浏览器回退: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-09"}, "", err)
		return 0, nil, "", nil, false
	}

	tabCtx, tabCancel := chromedp.NewContext(b.browserCtx)
	defer tabCancel()

	//主文档响应捕获：状态码/响应头取自 CDP network 事件（比合成一个 200 可信）
	var docMu sync.Mutex
	docStatus := 0
	docHeader := http.Header{}
	chromedp.ListenTarget(tabCtx, func(ev interface{}) {
		if re, ok := ev.(*network.EventResponseReceived); ok && re.Response != nil &&
			re.Type == network.ResourceTypeDocument {
			docMu.Lock()
			docStatus = int(re.Response.Status)
			for k, v := range re.Response.Headers {
				docHeader.Set(k, fmt.Sprint(v))
			}
			docMu.Unlock()
		}
	})

	//整页预算 = 单请求超时 + 渲染等待 + 事件余量；DOM 就绪单独占前 2/3
	total := b.timeout + autoCrawlBrowserRenderWait + 3*time.Second
	runCtx, runCancel := context.WithTimeout(tabCtx, total)
	defer runCancel()

	if err := chromedp.Run(runCtx, network.Enable()); err != nil {
		//自动化爬虫：无头浏览器启用网络域失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-12"}, "", err)
		return 0, nil, "", nil, false
	}
	//导航与头注入都必须经 chromedp.Run 执行：cdproto 命令的 .Do(ctx) 只认 chromedp
	//包装过的 session context，在裸 context 上直接调会报 "invalid context"。
	if err := chromedp.Run(runCtx, chromedp.ActionFunc(autoCrawlBrowserPrepareAction(pageURL, headers))); err != nil {
		//自动化爬虫：无头浏览器注入协议头失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-13"}, "", err)
		return 0, nil, "", nil, false
	}

	//导航不等待 load（阻塞型页面/慢接口不该拖垮整轮预算，见 AiAgent navigateNoWait 同款教训）
	if err := chromedp.Run(runCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, _, _, _, err := page.Navigate(pageURL).Do(ctx)
		return err
	})); err != nil {
		//自动化爬虫：无头浏览器导航 %s 失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-14"}, "", pageURL, err)
		return 0, nil, "", nil, false
	}

	readyCtx, readyCancel := context.WithTimeout(runCtx, b.timeout)
	//readyErr 只表达"页面没在预算内加载完"（慢接口常见），只要 DOM 拿到了就照常产出
	_ = chromedp.Run(readyCtx, chromedp.WaitReady("body", chromedp.ByQuery))

	finalURL := ""
	var dom string
	_ = chromedp.Run(runCtx,
		chromedp.Sleep(autoCrawlBrowserRenderWait),
		chromedp.Location(&finalURL),
	)
	htmlErr := chromedp.Run(runCtx, chromedp.OuterHTML("html", &dom, chromedp.ByQuery))
	readyCancel()

	if htmlErr != nil || strings.TrimSpace(dom) == "" {
		//自动化爬虫：无头浏览器读取 %s 渲染后 DOM 失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-11"}, "", pageURL, htmlErr)
		return 0, nil, "", nil, false
	}
	if finalURL == "" {
		finalURL = pageURL
	}

	b.pages++
	body := []byte(dom)
	if len(body) > autoCrawlMaxBodyByte {
		body = body[:autoCrawlMaxBodyByte]
	}

	docMu.Lock()
	status := docStatus
	header := docHeader
	docMu.Unlock()
	if status == 0 {
		status = http.StatusOK //个别站点主文档事件缺失：DOM 已拿到，按 200 产出
	}
	return status, header, finalURL, body, true
}

// renderWithMethod 按指定 HTTP 方法渲染一个页面（2026-11-06，插件接管模式专用）。
//
// GET（或空方法）走既有 render（Page.navigate）；非 GET（被动 MITM 勾选的 POST/PUT
// 种子）先 GET 导航建立**同源上下文**，再用页内 fetch 以原方法+请求体重放，把响应
// 写入当前文档后抽 DOM —— about:blank 的不透明源发 fetch 会被 CORS 拦截，必须先落
// 在同源文档上。会话身份（Cookie/自定义头）与 GET 渲染同一套注入，代理同样生效。
//
// 返回与 render 一致；任何失败返回 ok=false，调用方按直接 GET 的结果继续。
func (b *autoCrawlBrowser) renderWithMethod(pageURL string, headers http.Header, method string, body []byte) (int, http.Header, string, []byte, bool) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" || method == http.MethodGet || len(body) == 0 {
		return b.render(pageURL, headers) //GET 与无请求体：普通导航渲染
	}
	if !b.available() {
		return 0, nil, "", nil, false
	}
	if err := b.ensureStarted(); err != nil {
		b.disabled = true
		//自动化爬虫：无头浏览器启动失败，本轮禁用浏览器回退: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-09"}, "", err)
		return 0, nil, "", nil, false
	}

	tabCtx, tabCancel := chromedp.NewContext(b.browserCtx)
	defer tabCancel()

	total := b.timeout + autoCrawlBrowserRenderWait + 3*time.Second
	runCtx, runCancel := context.WithTimeout(tabCtx, total)
	defer runCancel()

	if err := chromedp.Run(runCtx, network.Enable()); err != nil {
		//自动化爬虫：无头浏览器启用网络域失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-12"}, "", err)
		return 0, nil, "", nil, false
	}
	//Cookie 入 CDP Cookie 存储、其余头入 extra headers（与 GET 渲染同一套注入）
	if err := chromedp.Run(runCtx, chromedp.ActionFunc(autoCrawlBrowserPrepareAction(pageURL, headers))); err != nil {
		//自动化爬虫：无头浏览器注入协议头失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-13"}, "", err)
		return 0, nil, "", nil, false
	}

	//① 先 GET 导航到种子 URL 建立同源文档（不透明源发 fetch 会撞 CORS；
	//   这一步同时完成会话预热，导航失败不阻塞——只要文档存在 fetch 就能发）
	navCtx, navCancel := context.WithTimeout(runCtx, b.timeout)
	_ = chromedp.Run(navCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		_, _, _, _, err := page.Navigate(pageURL).Do(ctx)
		return err
	}))
	_ = chromedp.Run(navCtx, chromedp.WaitReady("body", chromedp.ByQuery))
	navCancel()

	//② 同源 fetch：原方法 + 原请求体（base64 解码成字节，兼容表单/JSON/二进制），
	//   响应文本 document.write 进当前文档供 OuterHTML 抽取
	cfg := map[string]any{
		"url":     pageURL,
		"method":  method,
		"headers": autoCrawlBrowserFetchHeaders(headers),
		"bodyB64": base64.StdEncoding.EncodeToString(body),
	}
	cfgJSON, _ := json.Marshal(cfg)
	cfgLit, _ := json.Marshal(string(cfgJSON)) //二次编码成 JS 字符串字面量，杜绝注入
	script := `(async () => {` +
		` const cfg = JSON.parse(` + string(cfgLit) + `);` +
		` try {` +
		`  const h = {}; for (const k in cfg.headers) { h[k] = cfg.headers[k]; }` +
		`  let body = null;` +
		`  if (cfg.bodyB64) { const bin = atob(cfg.bodyB64); const u8 = new Uint8Array(bin.length);` +
		`   for (let i = 0; i < bin.length; i++) { u8[i] = bin.charCodeAt(i); } body = u8; }` +
		`  const resp = await fetch(cfg.url, { method: cfg.method, headers: h, body: body, credentials: 'include', redirect: 'follow' });` +
		`  const text = await resp.text();` +
		`  document.open(); document.write(text); document.close();` +
		`  return JSON.stringify({ status: resp.status, finalUrl: resp.url, contentType: resp.headers.get('content-type') || '', error: '' });` +
		` } catch (e) { return JSON.stringify({ status: 0, finalUrl: '', contentType: '', error: String(e) }); }` +
		`})()`
	var resStr string
	if err := chromedp.Run(runCtx, chromedp.Evaluate(script, &resStr, chromedp.EvalAsValue, evalAwaitPromise())); err != nil {
		//自动化爬虫：无头浏览器重放 %s（%s）失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-16"}, "", pageURL, method, err)
		return 0, nil, "", nil, false
	}
	var fr struct {
		Status      int    `json:"status"`
		FinalURL    string `json:"finalUrl"`
		ContentType string `json:"contentType"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal([]byte(resStr), &fr); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-16"}, "", pageURL, method, err)
		return 0, nil, "", nil, false
	}
	if fr.Error != "" || fr.Status == 0 {
		//自动化爬虫：无头浏览器重放 %s（%s）失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-16"}, "", pageURL, method, fr.Error)
		return 0, nil, "", nil, false
	}

	var dom string
	if htmlErr := chromedp.Run(runCtx, chromedp.Sleep(autoCrawlBrowserRenderWait), chromedp.OuterHTML("html", &dom, chromedp.ByQuery)); htmlErr != nil || strings.TrimSpace(dom) == "" {
		//自动化爬虫：无头浏览器读取 %s 渲染后 DOM 失败: %v
		conf.LogDebug(conf.LogOption{LangKey: "scan.AutoCrawl-11"}, "", pageURL, htmlErr)
		return 0, nil, "", nil, false
	}

	b.pages++
	respHeader := http.Header{}
	if fr.ContentType != "" {
		respHeader.Set("Content-Type", fr.ContentType)
	}
	finalURL := fr.FinalURL
	if finalURL == "" {
		finalURL = pageURL
	}
	body2 := []byte(dom)
	if len(body2) > autoCrawlMaxBodyByte {
		body2 = body2[:autoCrawlMaxBodyByte]
	}
	return fr.Status, respHeader, finalURL, body2, true
}

// autoCrawlBrowserFetchHeaders 非 GET 页内 fetch 用的请求头（http.Header → JSON 对象）。
// 与导航注入的丢弃清单基本一致，但**保留 Content-Type**（POST 的表单/JSON 语义全靠它）；
// Cookie 不进来（已在 CDP Cookie 存储，重复带会被服务端看到两份）。
func autoCrawlBrowserFetchHeaders(headers http.Header) map[string]string {
	out := make(map[string]string, len(headers))
	for k, vs := range headers {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "host", "content-length", "transfer-encoding", "connection",
			"proxy-connection", "accept-encoding", "upgrade", "te", "trailer", "cookie":
			continue
		}
		if len(vs) > 0 && strings.TrimSpace(vs[0]) != "" {
			out[strings.TrimSpace(k)] = strings.TrimSpace(vs[0])
		}
	}
	return out
}

// evalAwaitPromise chromedp v0.16 的 Evaluate 没有内置 AwaitPromise 选项，这里按
// EvaluateOption 的真实类型（func(*runtime.EvaluateParams)）补一个，供页内 async
// fetch 脚本等待 Promise 决议后再取值。
func evalAwaitPromise() chromedp.EvaluateOption {
	return func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	}
}

// close 关闭浏览器进程（本轮爬取结束时调用；未启动过则无操作）。
func (b *autoCrawlBrowser) close() {
	if b == nil {
		return
	}
	if b.browserCancel != nil {
		b.browserCancel()
	}
	if b.allocCancel != nil {
		b.allocCancel()
	}
}

// ensureStarted 懒启动浏览器实例（含 about:blank 试探，启动失败返回错误）。
func (b *autoCrawlBrowser) ensureStarted() error {
	b.bootMu.Lock()
	defer b.bootMu.Unlock()
	if b.browserCtx != nil {
		return nil //已启动
	}
	if b.chromePath == "" {
		return fmt.Errorf("本机未找到 Chrome/Edge")
	}

	opts := make([]chromedp.ExecAllocatorOption, 0, 16)
	opts = append(opts, chromedp.DefaultExecAllocatorOptions[:10]...)
	opts = append(opts,
		//无头/有头由插件接管配置决定（2026-11-06）：缺省无头；有头需要节点桌面会话，
		//无桌面的 Linux 服务器上启动会失败 → 本轮自动回退 HTTP GET（既有降级路径）
		chromedp.Flag("headless", b.headless),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("window-size", "1366,900"),
		//爬虫 HTTP 客户端 InsecureSkipVerify 的对应物：内网自签证书站点照常渲染
		chromedp.Flag("ignore-certificate-errors", true),
	)
	opts = append(opts, chromedp.ExecPath(b.chromePath))
	if b.userAgent != "" {
		opts = append(opts, chromedp.UserAgent(b.userAgent))
	}
	//任务「安全测试代理」：浏览器出网与直接 GET 走同一代理出口（需求硬约束）
	if b.proxyAddr != "" {
		opts = append(opts, chromedp.Flag("proxy-server", b.proxyAddr))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	browserCtx, browserCancel := chromedp.NewContext(allocCtx)

	//试探必须走**独立 tab**：chromedp 会把 session 绑定到 Run 所在 context 链上最近的
	//Context 结构——若直接在 browserCtx（或其子 context）上 Run，cancel 后整个
	//browserCtx 被污染，后续 NewContext 建的新 tab 全部 "context canceled"
	//（AiAgent 浏览器池同款模式：browserCtx 从不直接 Run，见 browser_pool.go）。
	probeCtx, probeCancel := chromedp.NewContext(browserCtx)
	bootCtx, bootCancel := context.WithTimeout(probeCtx, autoCrawlBrowserBootTimeout)
	err := chromedp.Run(bootCtx, chromedp.Navigate("about:blank"))
	bootCancel()
	probeCancel()
	if err != nil {
		browserCancel()
		allocCancel()
		return fmt.Errorf("浏览器进程启动失败: %v", err)
	}

	b.allocCtx, b.allocCancel = allocCtx, allocCancel
	b.browserCtx, b.browserCancel = browserCtx, browserCancel
	return nil
}

// autoCrawlBrowserPrepareAction 导航前注入起点数据包自带的协议头与 Cookie（2026-10-24）：
// 被动流量大多带会话，浏览器渲染也必须带着同一身份，否则拿到的是未登录页面。
// 以 ActionFunc 形式提供（须由 chromedp.Run 执行，cdproto 命令只认 session context）。
func autoCrawlBrowserPrepareAction(pageURL string, headers http.Header) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		u, err := url.Parse(pageURL)
		if err != nil || u.Host == "" {
			return err
		}

		//Cookie 单独走 CDP cookie 存储（extra headers 里的 Cookie 对导航请求不可靠）
		if cookie := headers.Get("Cookie"); cookie != "" {
			for _, pair := range strings.Split(cookie, ";") {
				kv := strings.SplitN(strings.TrimSpace(pair), "=", 2)
				if len(kv) != 2 || kv[0] == "" {
					continue
				}
				if err := network.SetCookie(kv[0], kv[1]).
					WithDomain(u.Hostname()).WithPath("/").Do(ctx); err != nil {
					return err
				}
			}
		}

		//其余头作为 extra headers 随全部请求发出（Authorization / Accept-Language / UA 等）；
		//丢掉描述请求体与连接管理的头（浏览器内核自管），Host 也丢（按目标地址自动生成）
		extra := make(network.Headers)
		for k, vs := range headers {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "host", "content-length", "content-type", "transfer-encoding", "connection",
				"proxy-connection", "accept-encoding", "upgrade", "te", "trailer", "cookie":
				continue
			}
			if len(vs) > 0 && strings.TrimSpace(vs[0]) != "" {
				extra[strings.TrimSpace(k)] = strings.TrimSpace(vs[0])
			}
		}
		if len(extra) > 0 {
			if err := network.SetExtraHTTPHeaders(extra).Do(ctx); err != nil {
				return err
			}
		}
		return nil
	}
}

// autoCrawlBrowserProxyFlag 任务安全测试代理地址 → Chrome --proxy-server 取值。
// Chrome 认 http:// / https:// / socks4:// / socks5://（不认 socks5h://，归一为 socks5://）。
func autoCrawlBrowserProxyFlag(proxyAddr string) string {
	proxyAddr = strings.TrimSpace(proxyAddr)
	if proxyAddr == "" {
		return ""
	}
	lower := strings.ToLower(proxyAddr)
	if strings.HasPrefix(lower, "socks5h://") {
		return "socks5://" + proxyAddr[len("socks5h://"):]
	}
	return proxyAddr
}

// autoCrawlDetectChromePath 探测本机 Chrome/Edge/Chromium。
// 2026-11-06 收口到 wasmApp.DetectBrowserPath（跨 Windows/Linux/macOS 候选清单 +
// 环境变量 TSS_AUTO_CRAWL_CHROME，与插件「浏览器路径」配置共用同一套优先级：
// 显式配置 > 环境变量 > 系统候选），保留本包装是为了既有测试与日志语境。
func autoCrawlDetectChromePath() string {
	return wasmApp.DetectBrowserPath("")
}

// autoCrawlFileExists 判断文件存在且不是目录
func autoCrawlFileExists(path string) bool {
	return wasmApp.DetectBrowserPath(path) == path
}
