package aiAgent

// ============================================================================
// tool_crawl —— 任务级入口发现：爬取 + 接口枚举（2026-09-12 新增）
// ============================================================================
// 背景：任务级 AI 渗透此前只能拿到「用户在任务里勾选的流量包」（上限 10 个）作为入口，
// 既不会主动爬取站点，也不会枚举接口——用户实测「勾选了 AI 渗透分析，却看不到 AI 去爬
// 目标、发现接口」。本工具补上任务级入口发现能力：
//   - 从种子 URL 广度优先爬取同源页面（默认同源、限页数/深度，避免爬成全网）；
//   - 从 HTML 提取：超链接、表单（action/method/参数名）、script src；
//   - 从内联脚本与同源外部 JS 中正则提取疑似接口端点（fetch/axios/ajax/url:/通用路径）；
//   - 汇总去重后返回「链接 / 表单 / 接口端点 / 参数名」四类清单，供 AI 逐个测试。
//
// 与浏览器工具的分工：
//   - crawl_site 走 HTTP 静态抓取（不依赖 Chrome，DMZ/无浏览器环境可用），负责"发现面"；
//   - browser_* 负责需要 JS 渲染/点击/截图的"验证面"。
//   两者互补：先用 crawl_site 枚举，再用 http_request/browser_* 逐个验证。
//
// 安全：只发 GET（只读）；每个 URL 都过 SafeGuard 白名单（CheckURLAllowed），越界即停；
//       全程遵循任务「安全测试代理/全局 Cookie/自定义协议头」。
// ============================================================================

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

const (
	crawlDefaultMaxPages = 20
	crawlHardMaxPages    = 120
	crawlDefaultMaxDepth = 2
	crawlHardMaxDepth    = 5
	crawlReqTimeoutSec   = 10
	crawlMaxRespBytes    = 2 * 1024 * 1024 // 单页最多读 2MB
	crawlMaxOutputBytes  = 7 * 1024        // 观察结果上限（留出头部空间，不超过 maxObservationBody）
)

// crawlTool 注册到 buildToolRegistry
func crawlTool() *Tool {
	return &Tool{
		Name: "crawl_site",
		Description: "从种子 URL 爬取站点并枚举接口入口（任务级 AI 渗透的「入口发现」工具）。\n" +
			"【做什么】广度优先爬同源页面，提取：超链接、表单（action/method/参数名）、\n" +
			"  内联脚本与同源 JS 中的疑似接口端点（fetch/axios/ajax/url:/通用路径），去重后返回四类清单。\n" +
			"【何时使用】任务级 AI 渗透开始时，先用本工具把目标的接口面摸清，再对发现的接口逐个验证；\n" +
			"  只有单个已知 URL 要验证时不要用（直接 http_request 更快）。\n" +
			"【权限】只发 GET（只读探测），自动执行。\n" +
			"【限制】默认同源、最多 20 页 / 深度 2（可用参数放大）；不执行 JS，渲染型 SPA 的接口\n" +
			"  需结合 browser_* 工具或从 JS 文件里提取。\n\n" +
			"【参数】\n" +
			"  url(必填): 种子 URL（含 scheme，如 http://10.0.0.1:8080/）\n" +
			"  max_pages: 最多爬取页面数（默认 20，上限 120）\n" +
			"  max_depth: 最大爬取深度（默认 2，上限 5）\n" +
			"  same_origin: 是否仅同源（默认 true）\n" +
			"  include_js: 是否抓取同源 JS 并提取接口（默认 true）\n\n" +
			"【调用示例】\n" +
			"  {\"url\":\"http://10.10.10.192:811/\",\"max_pages\":30,\"max_depth\":3}",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url":         map[string]any{"type": "string", "description": "种子 URL（必填，含 scheme）"},
				"max_pages":   map[string]any{"type": "integer", "description": "最多爬取页面数（默认 20，上限 120）"},
				"max_depth":   map[string]any{"type": "integer", "description": "最大爬取深度（默认 2，上限 5）"},
				"same_origin": map[string]any{"type": "boolean", "description": "是否仅同源（默认 true）"},
				"include_js":  map[string]any{"type": "boolean", "description": "是否抓取同源 JS 提取接口（默认 true）"},
			},
			"required": []string{"url"},
		},
		Perm:    PermSafe,
		Execute: executeCrawlSite,
	}
}

// crawlPage 已爬取页面的摘要（用于输出）
type crawlPage struct {
	URL   string
	Title string
	Depth int
}

// crawlForm 发现的表单
type crawlForm struct {
	Action string
	Method string
	Params []string
	Page   string
}

// executeCrawlSite crawl_site 工具执行
func executeCrawlSite(ctx context.Context, args map[string]any, s *Session) ToolResult {
	seed := strings.TrimSpace(argsGetString(args, "url"))
	if seed == "" {
		return ToolResult{Success: false, Output: "缺少 url 参数（种子 URL）"}
	}
	if !strings.HasPrefix(seed, "http://") && !strings.HasPrefix(seed, "https://") {
		seed = "http://" + seed
	}
	seedU, err := url.Parse(seed)
	if err != nil || seedU.Host == "" {
		return ToolResult{Success: false, Output: "url 解析失败: " + seed}
	}
	if err := CheckURLAllowed(seed, s.Task.TargetScope); err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}

	maxPages := argsGetInt(args, "max_pages", crawlDefaultMaxPages)
	if maxPages <= 0 {
		maxPages = crawlDefaultMaxPages
	}
	if maxPages > crawlHardMaxPages {
		maxPages = crawlHardMaxPages
	}
	maxDepth := argsGetInt(args, "max_depth", crawlDefaultMaxDepth)
	if maxDepth < 0 {
		maxDepth = 0
	}
	if maxDepth > crawlHardMaxDepth {
		maxDepth = crawlHardMaxDepth
	}
	sameOrigin := argsGetBool(args, "same_origin", true)
	includeJS := argsGetBool(args, "include_js", true)

	origin := seedU.Scheme + "://" + seedU.Host

	type queueItem struct {
		url   string
		depth int
	}
	queue := []queueItem{{url: seed, depth: 0}}
	visited := map[string]bool{}
	var pages []crawlPage
	var forms []crawlForm
	linkSet := map[string]bool{}
	endpointSet := map[string]bool{}
	paramSet := map[string]bool{}
	jsFetched := map[string]bool{}
	// 抓取失败计数（2026-09-17）：全部失败 → 明确报失败；部分失败 → 在结果顶部提示不完整
	fetchFailed := 0
	firstFetchErr := ""

	for len(queue) > 0 && len(pages) < maxPages {
		// 每步检查取消（爬取可能耗时较长）
		select {
		case <-ctx.Done():
			return ToolResult{Success: false, Output: "爬取被取消或超时，已发现入口见下（若有）"}
		default:
		}

		item := queue[0]
		queue = queue[1:]
		norm := normalizeCrawlURL(item.url)
		if norm == "" || visited[norm] {
			continue
		}
		visited[norm] = true
		if err := CheckURLAllowed(item.url, s.Task.TargetScope); err != nil {
			continue // 白名单外：静默跳过
		}

		bodyText, contentType, ok := crawlFetch(s, item.url)
		if !ok {
			// 抓取失败必须计数（2026-09-17）：旧实现静默 continue，于是"目标不可达/被拦"会
			// 被渲染成"爬取完成、0 个页面"，AI 把"访问不到"误读成"攻击面为空"而漏测。
			fetchFailed++
			if firstFetchErr == "" {
				firstFetchErr = item.url
			}
			continue
		}
		isHTML := strings.Contains(strings.ToLower(contentType), "html") ||
			strings.Contains(strings.ToLower(bodyText[:min(len(bodyText), 512)]), "<html") ||
			strings.Contains(strings.ToLower(bodyText[:min(len(bodyText), 512)]), "<!doctype")
		isJS := strings.Contains(strings.ToLower(contentType), "javascript") ||
			strings.HasSuffix(strings.ToLower(norm), ".js")

		if isHTML {
			pages = append(pages, crawlPage{URL: item.url, Title: extractHTMLTitle(bodyText), Depth: item.depth})
		}

		if isHTML || isJS {
			// 1) 超链接 + 表单 + script src
			hrefs, pageForms, scripts := extractHTMLEntities(bodyText, item.url)
			for _, f := range pageForms {
				forms = append(forms, crawlForm{
					Action: f.Action, Method: f.Method, Params: f.Params, Page: item.url,
				})
				for _, p := range f.Params {
					paramSet[p] = true
				}
			}

			// 2) 接口端点：内联脚本 + 同源 JS 文件
			for _, ep := range extractEndpoints(bodyText, item.url) {
				endpointSet[ep] = true
			}

			// 3) 站内链接入队
			for _, h := range hrefs {
				abs := resolveCrawlURL(item.url, h)
				if abs == "" {
					continue
				}
				if sameOrigin && !isSameOrigin(abs, origin) {
					continue
				}
				if err := CheckURLAllowed(abs, s.Task.TargetScope); err != nil {
					continue
				}
				linkSet[abs] = true
				if item.depth < maxDepth && !visited[normalizeCrawlURL(abs)] {
					queue = append(queue, queueItem{url: abs, depth: item.depth + 1})
				}
			}

			// 4) 同源 JS 文件：额外抓取一次并提取接口
			if includeJS {
				for _, jsURL := range scripts {
					abs := resolveCrawlURL(item.url, jsURL)
					if abs == "" || jsFetched[abs] {
						continue
					}
					if sameOrigin && !isSameOrigin(abs, origin) {
						continue
					}
					if err := CheckURLAllowed(abs, s.Task.TargetScope); err != nil {
						continue
					}
					jsFetched[abs] = true
					jsBody, jsCT, ok := crawlFetch(s, abs)
					if !ok || len(jsBody) == 0 {
						continue
					}
					if !strings.Contains(strings.ToLower(jsCT), "javascript") && !strings.HasSuffix(strings.ToLower(abs), ".js") {
						continue
					}
					for _, ep := range extractEndpoints(jsBody, abs) {
						endpointSet[ep] = true
					}
					for _, h := range extractScriptRelativePaths(jsBody) {
						abs2 := resolveCrawlURL(abs, h)
						if abs2 != "" && (!sameOrigin || isSameOrigin(abs2, origin)) {
							endpointSet[abs2] = true
						}
					}
				}
			}
		}
	}

	// 全部页面都抓不到 = 目标不可访问/被拦（不是"没有接口"）：明确失败，避免 AI 误判攻击面为空
	if len(pages) == 0 && fetchFailed > 0 {
		return ToolResult{
			Success: false,
			URL:     seed,
			Output: fmt.Sprintf("爬取失败：种子 %s 及后续 %d 个 URL 全部无法访问（首个失败：%s）。\n"+
				"这**不代表**目标没有接口——可能是目标不可达、代理/网络不通、被 WAF 拦截或需要认证。"+
				"请先用 http_request 直接请求入口 URL 确认可达性（并检查是否需要任务代理/Cookie），再决定是否继续。",
				seed, fetchFailed, firstFetchErr),
		}
	}

	out := formatCrawlOutput(seed, pages, forms, linkSet, endpointSet, paramSet, maxPages, maxDepth, sameOrigin)
	// 部分失败也要提示（避免 AI 把"只爬到 1 个页面"当成站点很小）
	if fetchFailed > 0 {
		out = fmt.Sprintf("⚠ 有 %d 个 URL 抓取失败（首个：%s）——结果可能不完整。\n%s", fetchFailed, firstFetchErr, out)
	}
	return ToolResult{
		Success: true,
		URL:     seed,
		Output:  out,
	}
}

// crawlFetch 发一次 GET 取文本（遵循任务代理/ Cookie / 协议头），返回 文本/Content-Type/是否成功
//
// 任务级页面编码（2026-10-11）：抓到的页面按任务站点编码**解码成 UTF-8** 再交给解析与展示 ——
// 否则 GBK 站点爬出来的标题/表单/链接文本是乱码，提取结果和给模型看的列表都不可用。
// 恒等时与 `string(resp.Body)` 逐字节一致。
func crawlFetch(s *Session, rawURL string) (string, string, bool) {
	headersText := strings.TrimSpace(s.Task.TaskHeaders)
	if !strings.Contains(strings.ToLower(headersText), "user-agent") {
		headersText = strings.TrimSpace(headersText + "\nUser-Agent: " + s.taskUserAgent())
	}
	if !strings.Contains(strings.ToLower(headersText), "accept:") {
		headersText = strings.TrimSpace(headersText + "\nAccept: */*")
	}
	release := s.egressAcquire(rawURL) // R8：出站节流（默认 off，零改动）
	err, resp := T.HttpUrl(rawURL, "GET", nil, strings.TrimSpace(s.Task.TaskCookies), headersText,
		false, s.Task.TaskProxy, crawlReqTimeoutSec, crawlMaxRespBytes, true)
	if release != nil {
		release()
	}
	if resp != nil {
		s.egressObserve(rawURL, resp.StatusCode, resp.Headers)
	}
	if err != nil || resp == nil {
		return "", "", false
	}
	ct := ""
	if vs, ok := resp.Headers["Content-Type"]; ok && len(vs) > 0 {
		ct = vs[0]
	}
	return s.decodedBody(resp), ct, true
}

// formEntity 解析出的表单
type formEntity struct {
	Action string
	Method string
	Params []string
}

var (
	crawlReTitle      = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	crawlReBaseHref   = regexp.MustCompile(`(?is)<base[^>]+href\s*=\s*["']([^"']+)["']`)
	crawlReAHref      = regexp.MustCompile(`(?is)<a\b[^>]*?href\s*=\s*["']([^"']+)["']`)
	crawlReLinkHref   = regexp.MustCompile(`(?is)<link\b[^>]*?href\s*=\s*["']([^"']+)["']`)
	crawlReScriptSrc  = regexp.MustCompile(`(?is)<script\b[^>]*?src\s*=\s*["']([^"']+)["']`)
	crawlReForm       = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	crawlReAttrAction = regexp.MustCompile(`(?is)\baction\s*=\s*["']([^"']*)["']`)
	crawlReAttrMethod = regexp.MustCompile(`(?is)\bmethod\s*=\s*["']([^"']*)["']`)
	crawlReInputName  = regexp.MustCompile(`(?is)<(?:input|select|textarea)\b[^>]*?\bname\s*=\s*["']([^"']+)["']`)

	// 接口端点提取（内联脚本 / JS 文件）
	crawlReAbsURL  = regexp.MustCompile(`(?i)https?://[a-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)
	crawlReFetch   = regexp.MustCompile("(?i)fetch\\(\\s*[\"'`]([^\"'`\\s]+)[\"'`]")
	crawlReAxios   = regexp.MustCompile("(?i)(?:axios|http|client)\\.(?:get|post|put|delete|patch|head|options)\\(\\s*[\"'`]([^\"'`\\s]+)[\"'`]")
	crawlReAjax    = regexp.MustCompile("(?i)\\$\\.(?:ajax|get|post)\\(\\s*[\"'`]([^\"'`\\s]+)[\"'`]")
	crawlReURLProp = regexp.MustCompile("(?i)\\burl\\s*:\\s*[\"'`]([^\"'`\\s]+)[\"'`]")
	crawlReAPIPath = regexp.MustCompile("[\"'`](/[A-Za-z0-9_][A-Za-z0-9_\\-]{1,30}(?:/[A-Za-z0-9_\\-{}$:.]{1,40}){1,8})(?:\\?[^\"'`\\s]*)?[\"'`]")
)

// extractHTMLTitle 提取 <title>
func extractHTMLTitle(htmlText string) string {
	if m := crawlReTitle.FindStringSubmatch(htmlText); len(m) > 1 {
		return strings.TrimSpace(collapseWhitespace(m[1]))
	}
	return ""
}

// extractHTMLEntities 从 HTML 提取 链接 / 表单 / script src
func extractHTMLEntities(htmlText, pageURL string) ([]string, []formEntity, []string) {
	links := make([]string, 0)
	for _, re := range []*regexp.Regexp{crawlReAHref, crawlReLinkHref} {
		for _, m := range re.FindAllStringSubmatch(htmlText, -1) {
			if len(m) > 1 {
				links = append(links, strings.TrimSpace(m[1]))
			}
		}
	}

	scripts := make([]string, 0)
	for _, m := range crawlReScriptSrc.FindAllStringSubmatch(htmlText, -1) {
		if len(m) > 1 {
			scripts = append(scripts, strings.TrimSpace(m[1]))
		}
	}

	forms := make([]formEntity, 0)
	for _, m := range crawlReForm.FindAllStringSubmatch(htmlText, -1) {
		if len(m) < 3 {
			continue
		}
		attrs, inner := m[1], m[2]
		f := formEntity{Method: "GET"}
		if am := crawlReAttrAction.FindStringSubmatch(attrs); len(am) > 1 {
			f.Action = resolveCrawlURL(pageURL, strings.TrimSpace(am[1]))
		}
		if f.Action == "" {
			f.Action = pageURL
		}
		if mm := crawlReAttrMethod.FindStringSubmatch(attrs); len(mm) > 1 {
			if v := strings.ToUpper(strings.TrimSpace(mm[1])); v != "" {
				f.Method = v
			}
		}
		for _, im := range crawlReInputName.FindAllStringSubmatch(inner, -1) {
			if len(im) > 1 {
				if n := strings.TrimSpace(im[1]); n != "" {
					f.Params = append(f.Params, n)
				}
			}
		}
		forms = append(forms, f)
	}
	return links, forms, scripts
}

// extractEndpoints 从文本（HTML 内联脚本或 JS 文件）提取疑似接口端点，返回归一化后的绝对 URL
func extractEndpoints(text, baseURL string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	out := map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimSpace(strings.TrimRight(raw, `\,;)"'`+"`"))
		if raw == "" {
			return
		}
		low := strings.ToLower(raw)
		for _, skip := range []string{"javascript:", "mailto:", "tel:", "data:", "#", "blob:", "about:"} {
			if strings.HasPrefix(low, skip) {
				return
			}
		}
		abs := resolveCrawlURL(baseURL, raw)
		if abs == "" {
			return
		}
		// 过滤明显静态资源（图片/字体/样式）与常见埋点
		lowAbs := strings.ToLower(abs)
		for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp",
			".css", ".woff", ".woff2", ".ttf", ".eot", ".mp4", ".mp3"} {
			if strings.Contains(lowAbs, ext) {
				return
			}
		}
		for _, noise := range []string{"google-analytics", "googletagmanager", "doubleclick", "sentry.io", "w3.org"} {
			if strings.Contains(lowAbs, noise) {
				return
			}
		}
		out[abs] = true
	}

	for _, m := range crawlReFetch.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range crawlReAxios.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range crawlReAjax.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range crawlReURLProp.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range crawlReAPIPath.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	// 绝对 URL（仅保留与基准同源的，避免把第三方 CDN 当接口）
	for _, m := range crawlReAbsURL.FindAllString(text, -1) {
		if isSameOrigin(m, originOf(baseURL)) {
			add(m)
		}
	}

	res := make([]string, 0, len(out))
	for u := range out {
		res = append(res, u)
	}
	sort.Strings(res)
	return res
}

// extractScriptRelativePaths 从 JS 文本里提取带常见接口前缀的相对路径（补充 crawlReAPIPath 的漏网）
func extractScriptRelativePaths(jsText string) []string {
	re := regexp.MustCompile(`(?i)["'\x60]((?:/|\.\./|\./)[A-Za-z0-9_\-./{}$:]{2,80})["'\x60]`)
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, m := range re.FindAllStringSubmatch(jsText, -1) {
		if len(m) < 2 {
			continue
		}
		p := m[1]
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) >= 200 {
			break
		}
	}
	return out
}

// crawlFirstOpening 任务级 AI 渗透的「开场入口收集」（2026-09-13）：
// 会话开始即按任务种子 URL 打开首个地址并爬取站点（复用 crawl_site 的解析能力），
// 把 URL/接口/表单清单作为一条 user 消息注入会话，要求 AI **先初步判断哪些 URL 最可能存在漏洞**，
// 再按优先级开始渗透测试。返回是否成功注入发现结果。
//
// 设计取舍：这是一次「系统代跑」的爬取（不占 AI 的步数），让模型一上来就拿到攻击面全貌，
// 避免先花几轮试探；失败只记进度与日志，不阻断任务。
func (s *Session) crawlFirstOpening(ctx context.Context) bool {
	if !s.Task.TaskLevel || len(s.Task.SeedUrls) == 0 {
		return false
	}
	seed := ""
	for _, u := range s.Task.SeedUrls {
		if strings.TrimSpace(u) != "" {
			seed = strings.TrimSpace(u)
			break
		}
	}
	if seed == "" {
		return false
	}

	s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.tool_crawlEv-01", "入口收集：正在打开 ")+seed+" 并爬取站点 URL…", "", "", seed, "", "")
	res := executeCrawlSite(ctx, map[string]any{
		"url":       seed,
		"max_pages": 30,
		"max_depth": 2,
	}, s)
	if !res.Success || strings.TrimSpace(res.Output) == "" {
		s.SendProgress(conf.AiEventWarn,
			conf.LangStr("ai.tool_crawlEv-02", "入口收集未成功（不影响继续渗透）: ")+truncateText(strings.TrimSpace(res.Output), 200), "", "", seed, "", "")
		return false
	}

	msg := "【系统：入口收集已完成】\n已对任务目标做了一轮初步访问与爬取，结果如下：\n\n" +
		strings.TrimSpace(res.Output) +
		"\n\n【任务涉及的种子 URL（可继续用 crawl_site 深入其它入口）】\n" +
		strings.Join(s.Task.SeedUrls, "\n") +
		"\n\n请先基于以上信息**初步判断哪些 URL / 接口最可能存在漏洞（按可能性排序并说明判断理由）**，" +
		"再按该优先级开始渗透测试；需要 JS 渲染/登录交互的页面用 browser_* 工具操作，" +
		"确认可利用的漏洞用 report_vuln 上报。"
	if s.Task.PreferBrowserControl {
		msg += "\n（本任务已开启「优先使用浏览器操控请求」：对清单里的 URL 请优先用 browser_navigate/新标签页打开并观察，详见随后的执行方式要求。）"
	}
	s.Messages = append(s.Messages, chatMessage{Role: "user", Content: msg})
	s.SendProgress(conf.AiEventInfo,
		fmt.Sprintf(conf.LangStr("ai.tool_crawlEv-03", "入口收集完成：已汇总站点 URL/接口清单（任务种子 %d 个），请 AI 先评估高风险 URL 再渗透"), len(s.Task.SeedUrls)),
		"", "", seed, "", "")
	return true
}

// formatCrawlOutput 组装可读的爬取结果（受 crawlMaxOutputBytes 限制）
func formatCrawlOutput(seed string, pages []crawlPage, forms []crawlForm,
	links, endpoints, params map[string]bool, maxPages, maxDepth int, sameOrigin bool) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("爬取完成：种子 %s | 已爬页面 %d（上限 %d，深度 %d，%s）\n",
		seed, len(pages), maxPages, maxDepth, map[bool]string{true: "仅同源", false: "可跨源"}[sameOrigin]))

	sb.WriteString(fmt.Sprintf("\n--- 已爬页面（%d）---\n", len(pages)))
	for i, p := range pages {
		if i >= 40 {
			sb.WriteString(fmt.Sprintf("  ...(其余 %d 个省略)\n", len(pages)-40))
			break
		}
		title := p.Title
		if title == "" {
			title = "-"
		}
		sb.WriteString(fmt.Sprintf("  [d%d] %s  (%s)\n", p.Depth, p.URL, title))
	}

	if len(forms) > 0 {
		sb.WriteString(fmt.Sprintf("\n--- 表单（%d）---\n", len(forms)))
		for i, f := range forms {
			if i >= 30 {
				sb.WriteString(fmt.Sprintf("  ...(其余 %d 个省略)\n", len(forms)-30))
				break
			}
			paramStr := "-"
			if len(f.Params) > 0 {
				paramStr = strings.Join(f.Params, ",")
			}
			sb.WriteString(fmt.Sprintf("  %s %s  参数[%s]\n", f.Method, f.Action, paramStr))
		}
	}

	eps := sortedKeys(endpoints)
	sb.WriteString(fmt.Sprintf("\n--- 疑似接口端点（%d）---\n", len(eps)))
	for i, e := range eps {
		if i >= 60 {
			sb.WriteString(fmt.Sprintf("  ...(其余 %d 个省略)\n", len(eps)-60))
			break
		}
		sb.WriteString("  " + e + "\n")
	}

	ls := sortedKeys(links)
	if len(ls) > 0 {
		sb.WriteString(fmt.Sprintf("\n--- 站内链接（%d）---\n", len(ls)))
		for i, l := range ls {
			if i >= 40 {
				sb.WriteString(fmt.Sprintf("  ...(其余 %d 个省略)\n", len(ls)-40))
				break
			}
			sb.WriteString("  " + l + "\n")
		}
	}

	ps := sortedKeys(params)
	if len(ps) > 0 {
		sb.WriteString(fmt.Sprintf("\n--- 表单参数名（%d）---\n  %s\n", len(ps), strings.Join(ps, ", ")))
	}

	sb.WriteString("\n【下一步建议】对上面「疑似接口端点」逐个用 http_request 验证（带参数/不同方法），" +
		"重点看未授权访问、参数注入、越权；渲染型页面可用 browser_navigate 配合。")

	out := sb.String()
	if len(out) > crawlMaxOutputBytes {
		cut := out[:crawlMaxOutputBytes]
		for len(cut) > 0 && !utf8.ValidString(cut) {
			cut = cut[:len(cut)-1]
		}
		out = cut + "\n...(爬取结果过长已截断，可缩小 max_pages/max_depth 后分批爬取)"
	}
	return out
}

// sortedKeys map → 排序后的 key 列表
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// resolveCrawlURL 把相对地址按基准解析为绝对 URL；无法解析/非 http(s) 返回空串
func resolveCrawlURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	low := strings.ToLower(ref)
	for _, skip := range []string{"javascript:", "mailto:", "tel:", "data:", "blob:", "about:", "#"} {
		if strings.HasPrefix(low, skip) {
			return ""
		}
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	abs := b.ResolveReference(r)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return ""
	}
	if abs.Host == "" {
		return ""
	}
	// 去掉 fragment（同一页面的锚点无意义）
	abs.Fragment = ""
	return abs.String()
}

// normalizeCrawlURL 去重用的归一化 key（去 fragment、去末尾 /）
func normalizeCrawlURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	s := u.String()
	if len(s) > 1 && strings.HasSuffix(s, "/") {
		s = strings.TrimSuffix(s, "/")
	}
	return s
}

// isSameOrigin 判断 rawURL 是否与 origin（scheme://host）同源
func isSameOrigin(rawURL, origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Scheme+"://"+u.Host == origin
}

// originOf 取 URL 的 origin（scheme://host）
func originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// collapseWhitespace 折叠连续空白为单个空格
func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
