package scanfilter

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// ============================================================================
// 任务级过滤（被动流量整批过滤）—— 2026-09-21 新增
// ============================================================================
// 与逐请求门禁（Blocked，发包前拦一个包）不同，这里处理的是**一个任务的全量被动流量**：
// 在扫描节点 QueueTaskInit 把数据包补齐、爬虫跑完、准备 StartScanPoc 之前调用一次，
// 返回"哪些数据包不该扫"，调用方把它们从选中列表与内存流量表里剔除即可。
//
// 之所以要有这一层（用户明确提出的两个理由）：
//
//  1. **POC 本身的写风险**：有些 POC 天生是写操作（如 PUT 上传测试）。单个包可控，
//     但上传包一旦没被过滤，XSS/SQLi 等 POC 会对同一个上传点各发一遍 —— 一次任务可能
//     往目标上传几千个文件。逐请求门禁虽然也会拦，但"根本不出现在扫描目标里"更彻底，
//     也省掉了成千上万次无意义的判定与日志。
//
//  2. **只读页面上的写按钮**：被动流量的响应 HTML 里常有"清除/删除/编辑"按钮，
//     它们的链接未必出现在已抓到的流量里。只看请求 URL 的规则发现不了；必须先读**响应包**，
//     枚举链接、按锚文本判定危险，再在整个任务的链接表里找出相似链接一并剔除。
//
// 与逐请求门禁共用同一份规则集（Config），因此用户在 GUI 里加一条 URL 规则，
// 两个层次同时生效；写链接枚举规则（MatchType=link）只在任务级生效（见 ruleMatches）。
// ============================================================================

// FlowInput 一条待过滤的被动流量（扫描节点/AiAgent 把各自的结构体映射成它）。
//
// 请求/响应都传"尽力而为的原文"即可：二进制体传空或字符串化内容都行，
// 匹配只依赖特征子串与关键词，不做严格解析。
type FlowInput struct {
	Ide             string // 流量唯一标识（IdeTraffic），调用方据此剔除
	Kind            string // http / websocket / sse（仅用于日志与统计）
	URL             string
	Method          string
	RequestHeaders  string
	RequestBody     string
	ResponseHeaders string
	ResponseBody    string
}

// LinkHit 一条被判为"写操作链接"的枚举结果（用于日志说明，不参与剔除决策）。
type LinkHit struct {
	URL  string // 链接地址（已按响应所属页面解析成绝对地址）
	Text string // 锚文本（已去标签、截断）
	Rule string // 命中的规则 Id
}

// FlowFilterResult 任务级过滤结果。
type FlowFilterResult struct {
	Drop  map[string]string // IdeTraffic → 命中原因（规则描述或 "link: <危险链接>"）
	Links []LinkHit         // 枚举出的写操作链接（含由相似扩散命中的）
}

// Dropped 是否发生了剔除（便捷判断）。
func (r FlowFilterResult) Dropped() bool { return len(r.Drop) > 0 }

// FilterFlows 任务级过滤：逐包判定（请求包 + 响应包）→ 写链接枚举 → 相似链接扩散。
//
// 返回的 Drop 里，值是可读的命中原因，直接进任务日志。
// 规则为空 / 总开关关闭 → 一律不剔除（与"未配置该功能"的历史行为一致）。
func FilterFlows(cfg Config, flows []FlowInput) FlowFilterResult {
	res := FlowFilterResult{Drop: map[string]string{}}
	if !cfg.Enabled || len(cfg.Rules) == 0 || len(flows) == 0 {
		return res
	}

	// ── ① 逐包判定：请求（URL/方法/头/体）+ 响应（响应头/响应体）──────────
	for _, f := range flows {
		if f.Ide == "" {
			continue
		}
		ctx := Ctx{
			URL: f.URL, Method: f.Method, Headers: f.RequestHeaders, Body: f.RequestBody,
			ResponseHeaders: f.ResponseHeaders, ResponseBody: f.ResponseBody,
		}
		if r, ok := Blocked(cfg, ctx); ok {
			res.Drop[f.Ide] = Describe(r)
		}
	}

	// ── ② 写链接枚举 + 相似链接扩散 ─────────────────────────────────────
	linkRules := linkRulesOf(cfg)
	if len(linkRules) == 0 {
		return res
	}

	// 任务内的"全部链接"：既包括已抓到的流量 URL，也包括响应包里抽出来的链接。
	// 用户要求的是"枚举出这个清除按钮的链接，然后在**整个任务**的链接里找相似链接"，
	// 所以两边都要进集合，且不受"是否已被抓包"限制。
	allLinks := make([]string, 0, len(flows))
	for _, f := range flows {
		if f.URL != "" {
			allLinks = append(allLinks, NormalizeLink(f.URL))
		}
	}

	type dangerous struct {
		url  string
		text string
		rule string
	}
	var dangerousLinks []dangerous
	seenDangerous := map[string]bool{}

	// consider 统一处理一条候选链接：进"任务链接全集"，命中链接规则则记为危险链接。
	consider := func(l Link) {
		norm := NormalizeLink(l.URL)
		if norm == "" {
			return
		}
		allLinks = append(allLinks, norm)
		rule, ok := matchLinkRule(linkRules, l)
		if !ok || seenDangerous[norm] {
			return
		}
		seenDangerous[norm] = true
		dangerousLinks = append(dangerousLinks, dangerous{url: l.URL, text: l.Text, rule: rule.Id})
		res.Links = append(res.Links, LinkHit{URL: l.URL, Text: l.Text, Rule: rule.Id})
	}

	for _, f := range flows {
		body := f.ResponseBody
		if body == "" {
			continue
		}
		// ① JS 响应（被动流量里抓到的 .js / text/javascript）：只做脚本字面量抽取。
		//    为什么值得做：SPA 的接口路径几乎只出现在 JS 里（路由表、i18n 字典、模板），
		//    HTML 里一条链接都没有；这些路径一旦命中关键词，就能作为"危险链接种子"
		//    参与相似扩散（见下文），把任务里同族的接口一并剔出扫描目标。
		if IsScriptResponse(f.URL, f.ResponseHeaders) {
			for _, l := range ExtractScriptLinks(body, f.URL) {
				consider(l)
			}
			continue
		}
		// ② HTML 响应：真 HTML 解析抽链接（<a>/<area>/<form>/<iframe>/<button formaction>），
		//    外加内联 <script> 里的接口路径（onclick="fetch('/api/x')" 这类）。
		if !mayContainLinks(body) {
			continue
		}
		for _, l := range ExtractLinks(body, f.URL) {
			consider(l)
		}
	}
	if len(dangerousLinks) == 0 {
		return res
	}

	// 相似链接扩散：任务内任意链接，只要与某个危险链接"相似"，就一并判危险。
	allLinks = dedupStrings(allLinks)
	similar := map[string]string{} // 归一化链接 → 触发的危险链接
	for _, link := range allLinks {
		for _, d := range dangerousLinks {
			if SimilarLink(link, d.url) {
				similar[link] = d.url
				break
			}
		}
	}
	for _, d := range dangerousLinks {
		similar[NormalizeLink(d.url)] = d.url
	}

	// 把落在危险链接上的流量包剔出去（已有的逐包判定结果不覆盖，保留更早的原因）
	for _, f := range flows {
		if f.Ide == "" || f.URL == "" {
			continue
		}
		if _, done := res.Drop[f.Ide]; done {
			continue
		}
		if src, ok := similar[NormalizeLink(f.URL)]; ok {
			res.Drop[f.Ide] = "link: " + src
		}
	}
	// 枚举出来的危险链接也回填进结果，供调用方打日志（按 URL 去重）
	sort.SliceStable(res.Links, func(i, j int) bool { return res.Links[i].URL < res.Links[j].URL })
	return res
}

// linkRulesOf 取出启用中的写链接枚举规则。
func linkRulesOf(cfg Config) []Rule {
	out := make([]Rule, 0, 2)
	for _, r := range cfg.Rules {
		if r.Enabled && r.MatchType == MatchLink {
			out = append(out, r)
		}
	}
	return out
}

// matchLinkRule 判断一条链接是否命中任一写链接枚举规则。
//
// 匹配对象是**锚文本 + href**：锚文本是主要信号（"清除缓存"），但 href 也要看——
// 有些页面锚文本是图标/空文本，动作只体现在 href（/admin/clearCache）里。
func matchLinkRule(rules []Rule, l Link) (Rule, bool) {
	hay := l.Text + "\n" + l.URL
	for _, r := range rules {
		for _, p := range splitPatterns(r.Pattern) {
			if re, ok := compile(p); ok && re.MatchString(hay) {
				return r, true
			}
		}
	}
	return Rule{}, false
}

// ── 链接抽取与相似判定 ────────────────────────────────────────────────────

// Link 响应包里抽出来的一条链接。
type Link struct {
	URL    string // 绝对地址（相对 href 已按页面 URL 解析）
	Text   string // 锚文本 / 周边标签文本（去标签、压缩空白，最长 120 字符）
	Method string // 若来源能看出方法（JS 的 fetch/XHR 调用），记录之（仅用于日志，不参与判定）
}

// linkTextSize 锚文本保留长度上限（够放一个按钮文案，又不会把整段正文带进日志）
const linkTextSize = 120

// attrNames 各标签里"代表链接目标"的属性。
//
// 除最常见的 <a href> 外，这些同样会把浏览器带到某个接口上，漏掉就漏保护：
//
//	area href          图片热区
//	form action        表单提交地址（写接口高发区）
//	button formaction  HTML5 表单按钮可以覆盖提交地址
//	input formaction   同上
//	iframe/frame src   内嵌页面（后台系统常见）
var captureTags = map[string]string{
	"a":      "href",
	"area":   "href",
	"form":   "action",
	"button": "formaction",
	"input":  "formaction",
	"iframe": "src",
	"frame":  "src",
}

// mayContainLinks 快速预筛：疑似 HTML / JS 才值得进解析器。
//
// 被动流量一次任务可能上万个包，直接对每个响应体跑 HTML 分词器太贵；这几个子串判断
// 能在解析之前把绝大多数非 HTML 响应（JSON/图片/二进制）挡掉。
// 注意：这里**只做粗筛**，真正的判定交给解析器——宁可偶尔多解析一个包，也不要漏页面。
func mayContainLinks(body string) bool {
	if len(body) < 16 {
		return false
	}
	low := strings.ToLower(body)
	for _, needle := range []string{"<a ", "<a\n", "<a\t", "<form", "href=", "action=",
		"<script", "<area", "<iframe", "<button", "location.href", "location.assign",
		"window.open", "fetch(", "xmlhttprequest", "axios."} {
		if strings.Contains(low, needle) {
			return true
		}
	}
	return false
}

// IsScriptResponse 判断一条被动流量响应是不是 JavaScript。
//
// 判据（任一成立）：响应头 Content-Type 含 javascript/ecmascript；
// 或 URL 路径以 .js/.mjs/.cjs 结尾。用于把"JS 文件"交给脚本抽取器而不是 HTML 解析器。
func IsScriptResponse(rawURL, responseHeaders string) bool {
	low := strings.ToLower(responseHeaders)
	if strings.Contains(low, "javascript") || strings.Contains(low, "ecmascript") {
		return true
	}
	path := strings.ToLower(linkPath(rawURL))
	for _, ext := range []string{".js", ".mjs", ".cjs"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// voidTags HTML 的空元素（没有结束标签，必须就地结算，否则会把后面的标签都当成它的子节点）。
var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "param": true,
	"source": true, "track": true, "wbr": true, "frame": true,
}

// linkFrame 一个正在收集文本的标签（<a href>…</a> 里的锚文本要跟到结束标签）。
type linkFrame struct {
	tag  string
	href string
	text strings.Builder
}

// ExtractLinks 从 HTML 响应体里抽链接。
//
// 2026-09-21 起改用 `golang.org/x/net/html` 的分词器做**真正的 HTML 解析**（此前是正则）：
//
//   - 覆盖 <a href> / <area href> / <form action> / <button|input formaction> / <iframe|frame src>；
//   - 锚文本按 DOM 结构收集（含 <b>/<span> 等嵌套标签里的文字，不再靠"标签之间的裸文本"）；
//   - 支持 <base href>（后台系统常见，影响相对路径解析）；
//   - 内联 <script> 里的接口路径一并抽取（见 ExtractScriptLinks）——SPA 的按钮多是
//     onclick="fetch('/api/x')"，光看标签属性发现不了。
//
// baseURL 传该响应对应的页面 URL（用于解析相对路径与补全 host）。
func ExtractLinks(body, baseURL string) []Link {
	if body == "" {
		return nil
	}
	base := parseBaseURL(baseURL)
	out := make([]Link, 0, 16)
	seen := map[string]bool{}

	add := func(raw, text string) {
		abs := resolveLink(base, raw)
		if abs == "" || seen[abs] {
			return
		}
		seen[abs] = true
		out = append(out, Link{URL: abs, Text: cleanText(text)})
	}

	z := html.NewTokenizer(strings.NewReader(body))
	var stack []*linkFrame

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		switch tt {
		case html.TextToken:
			if len(stack) == 0 {
				continue
			}
			t := string(z.Text())
			for _, fr := range stack {
				if fr.text.Len() < linkTextSize*2 { // 上限：别把整页正文攒进内存
					fr.text.WriteString(t)
				}
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			tag := strings.ToLower(string(name))
			// 一次性把属性读完（TagAttr 是顺序迭代器，读一半就走会丢掉后面的属性——
			// 例如 <area href=.. alt=..> 只取 href 就再也拿不到 alt）
			attrs := collectAttrs(z, hasAttr)

			// <base href>：影响其后所有相对链接的解析基准
			if tag == "base" {
				if v := attrs["href"]; v != "" {
					if b := resolveLink(base, v); b != "" {
						base = parseBaseURL(b)
					}
				}
				continue
			}
			// 内联 <script>：抽其中的接口路径（外部 <script src> 交给"抓到的 JS 响应"那条路径）
			if tag == "script" {
				if attrs["src"] != "" {
					continue
				}
				pageURL := baseURL
				if base != nil {
					pageURL = base.String()
				}
				for _, l := range ExtractScriptLinks(readScriptBody(z), pageURL) {
					add(l.URL, l.Text)
				}
				continue
			}

			attrName, ok := captureTags[tag]
			if !ok {
				continue
			}
			href := attrs[attrName]
			fr := &linkFrame{tag: tag, href: href}
			// 文本来源：input 用 value（按钮上的字）；空元素（area/img 等）没有子文本，
			// 用 alt/title 兜底——"清除缓存"这类关键词常常只出现在这两个属性里。
			for _, textAttr := range []string{"value", "alt", "title"} {
				if v := attrs[textAttr]; v != "" {
					fr.text.WriteString(v)
					fr.text.WriteString(" ")
				}
			}
			// 自闭合标签与空元素没有子文本，直接结算（漏了 voidTags 会让后面的
			// </form> 等结束标签匹配不上，整条链接被吞掉——`<form><input></form>` 是常规写法）
			if tt == html.SelfClosingTagToken || voidTags[tag] {
				add(href, fr.text.String())
				continue
			}
			stack = append(stack, fr)

		case html.EndTagToken:
			name, _ := z.TagName()
			tag := strings.ToLower(string(name))
			// 从栈顶往下找同名 frame：找不到就忽略（HTML 里 </p> 之类常有多余）。
			// 中间未闭合的 frame 一并结算——它们不可能再收到自己的结束标签了。
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].tag != tag {
					continue
				}
				for j := len(stack) - 1; j >= i; j-- {
					add(stack[j].href, stack[j].text.String())
				}
				stack = stack[:i]
				break
			}
		}
	}
}

// readScriptBody 读一个内联 <script> 的脚本体（到 </script> 为止），带上限防止超大脚本。
func readScriptBody(z *html.Tokenizer) string {
	const maxScriptBytes = 512 * 1024
	var b strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if b.Len() < maxScriptBytes {
				b.Write(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if strings.ToLower(string(name)) == "script" {
				return b.String()
			}
		}
	}
}

// collectAttrs 把当前 token 的全部属性读进小 map（键统一小写）。
//
// 必须一次读完：TagAttr 是顺序迭代器，只读到一半就返回，后面的属性再也取不到。
func collectAttrs(z *html.Tokenizer, hasAttr bool) map[string]string {
	if !hasAttr {
		return nil
	}
	attrs := make(map[string]string, 4)
	for hasAttr {
		var k, v []byte
		k, v, hasAttr = z.TagAttr()
		attrs[strings.ToLower(string(k))] = string(v)
	}
	return attrs
}

// ── 脚本（JS）里的接口路径抽取 ──────────────────────────────────────────────

// jsRefPatterns JS 里"会把请求打到某个地址"的常见写法。
//
// 覆盖：location 跳转、window.open、fetch/axios/jQuery、XHR.open、配置对象里的 url:。
// 都是**字面量**匹配——拼出来的 URL（`'/api/'+id`）抽不到，这是静态分析的固有边界，
// 这类页面靠 AiAgent 侧的真实渲染（见 aiAgent 的 browser_navigate 学习）补。
var (
	jsLocRe    = regexp.MustCompile(`(?i)location\s*\.\s*(?:href\s*=\s*|assign\s*\(\s*|replace\s*\(\s*)['"]([^'"\s]{1,300})['"]`)
	jsOpenRe   = regexp.MustCompile(`(?i)window\s*\.\s*open\s*\(\s*['"]([^'"\s]{1,300})['"]`)
	jsCallRe   = regexp.MustCompile(`(?i)(?:fetch|axios\s*\.\s*(?:get|post|put|delete|patch|head|options)|jQuery\s*\.\s*(?:get|post|ajax)|\$\.(?:get|post|ajax))\s*\(\s*['"]([^'"\s]{1,300})['"]`)
	jsXhrRe    = regexp.MustCompile(`(?i)\.\s*open\s*\(\s*['"](?:GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)['"]\s*,\s*['"]([^'"\s]{1,300})['"]`)
	jsURLKeyRe = regexp.MustCompile(`(?i)\burl\s*:\s*['"]([^'"\s]{1,300})['"]`)
	// fetch(`/api/x`) 这类模板串写法（无插值时等价于普通字符串）
	jsTplRe = regexp.MustCompile("(?i)(?:fetch|axios\\s*\\.\\s*(?:get|post|put|delete|patch))\\s*\\(\\s*`([^`\\s]{1,300})`")
	// 方法声明（跟在 url 附近的 method:'POST'），仅用于日志标注
	jsMethodRe = regexp.MustCompile(`(?i)method\s*:\s*['"](GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)['"]`)
)

// jsContextWindow 取匹配点之前的一段文本作为"标签上下文"。
//
// 为什么这么做：JS 里接口路径与它的按钮文案经常挨在一起，例如
//
//	{label:"清除缓存", url:"/sys/doTask"}
//
// 只看 URL 完全看不出这是写操作；把紧邻的 120 字节当锚文本一起交给链接规则，
// 就能用上"清除"这个关键词。这是静态 JS 抽取里性价比最高的一招。
const jsContextWindow = 120

// ExtractScriptLinks 从 JS 文本（.js 文件内容或内联 <script> 正文）里抽接口路径。
func ExtractScriptLinks(js, baseURL string) []Link {
	if js == "" {
		return nil
	}
	base := parseBaseURL(baseURL)
	out := make([]Link, 0, 8)
	seen := map[string]bool{}

	add := func(raw string, idx int) {
		abs := resolveLink(base, raw)
		if abs == "" || seen[abs] {
			return
		}
		seen[abs] = true
		out = append(out, Link{URL: abs, Text: jsContext(js, idx), Method: jsMethodNear(js, idx)})
	}

	for _, m := range jsLocRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	for _, m := range jsOpenRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	for _, m := range jsCallRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	for _, m := range jsXhrRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	for _, m := range jsURLKeyRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	for _, m := range jsTplRe.FindAllStringSubmatchIndex(js, -1) {
		add(submatch(js, m, 1), m[0])
	}
	return out
}

// submatch 取第 n 个捕获组（n 从 1 开始；FindAllStringSubmatchIndex 的下标是 2n / 2n+1）。
func submatch(s string, idx []int, n int) string {
	if len(idx) < 2*n+2 || idx[2*n] < 0 {
		return ""
	}
	return s[idx[2*n]:idx[2*n+1]]
}

// jsContext 取匹配点之前的 jsContextWindow 字节作为标签上下文，清成纯文本。
func jsContext(js string, at int) string {
	if at <= 0 {
		return ""
	}
	start := at - jsContextWindow
	if start < 0 {
		start = 0
	}
	return cleanText(js[start:at])
}

// jsMethodNear 在匹配点之后的一小段里找 method:'POST' 之类的声明（仅用于日志标注）。
func jsMethodNear(js string, at int) string {
	end := at + 300
	if end > len(js) {
		end = len(js)
	}
	if m := jsMethodRe.FindStringSubmatch(js[at:end]); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	return ""
}

// cleanText 把一段文本清成纯文本：去标签/脚本、还原/规整空白、截断。
//
// 注意 x/net/html 的分词器**已经**把实体还原成了字符（`&nbsp;` → U+00A0），
// 而 Go 正则的 `\s` 只认 ASCII 空白，所以这里要先把不换行空格之类的 Unicode 空白
// 归一成普通空格，否则"清&nbsp;除"会清洗成含 U+00A0 的串、关键词"清除"匹配不上。
func cleanText(text string) string {
	if text == "" {
		return ""
	}
	text = scriptRe.ReplaceAllString(text, " ")
	text = styleRe.ReplaceAllString(text, " ")
	text = htmlTagRe.ReplaceAllString(text, " ")
	text = unicodeSpaceReplacer.Replace(text) // 未还原的实体 + Unicode 空白
	text = spaceRunRe.ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)
	if len(text) > linkTextSize {
		text = text[len(text)-linkTextSize:] // 取尾部：标签上下文里"紧挨链接"的部分更有信息量
	}
	return text
}

// parseBaseURL 解析基准 URL（失败返回 nil，此时相对链接一律丢弃）。
func parseBaseURL(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	return u
}

// 文本清洗用的正则与替换器（锚文本 / JS 上下文）。
var (
	htmlTagRe  = regexp.MustCompile(`(?s)<[^>]*>`)
	scriptRe   = regexp.MustCompile(`(?is)<script\b.*?</script\s*>`)
	styleRe    = regexp.MustCompile(`(?is)<style\b.*?</style\s*>`)
	spaceRunRe = regexp.MustCompile(`\s+`)
	// unicodeSpaceReplacer 把"未还原的实体"与 Unicode 空白统一成普通空格：
	// U+00A0 不换行空格、U+3000 全角空格、U+200B 零宽空格（直接删）。
	unicodeSpaceReplacer = strings.NewReplacer(
		"&nbsp;", " ", "&#160;", " ", "&#xA0;", " ",
		"&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&apos;", "'",
		"\u00a0", " ", "\u3000", " ", "\u200b", "", "\ufeff", "",
	)
)

// resolveLink 把 href 解析成绝对地址；不认识的协议（javascript:/mailto:/data:/#锚点）返回空。
func resolveLink(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return ""
	}
	low := strings.ToLower(raw)
	for _, bad := range []string{"javascript:", "mailto:", "tel:", "data:", "about:"} {
		if strings.HasPrefix(low, bad) {
			return ""
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

// NormalizeLink 归一化链接用于比较与去重：小写 scheme://host/path，去掉 query/fragment/
// 末尾斜杠、折叠重复斜杠；无法解析时返回空串。
func NormalizeLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	path := cleanPath(u.EscapedPath())
	return scheme + "://" + strings.ToLower(u.Host) + path
}

// cleanPath 折叠重复斜杠、去末尾斜杠（根路径保留 "/"）。
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	if p == "" {
		return "/"
	}
	return p
}

// linkPath 取归一化链接的路径部分（比较相似度时忽略 host 与协议）。
func linkPath(raw string) string {
	n := NormalizeLink(raw)
	if n == "" {
		return ""
	}
	if i := strings.Index(n, "://"); i >= 0 {
		rest := n[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			return cleanPath(rest[j:])
		}
		return "/"
	}
	return ""
}

// SimilarLink 判断两个链接是否"相似"（用于把写操作链接扩散到同任务的其它链接）。
//
// 判定顺序（任一成立即相似）：
//
//	① 归一化后完全相同；
//	② 路径的**末段**相同且长度 ≥3 —— /admin/clearCache 与 /api/v2/clearCache 视为同一动作；
//	③ 一方的路径段序列是另一方的**连续子序列** —— /admin/clear 与 /admin/clear/all
//	   视为同一动作族（多一层子路径）。
//
// 刻意忽略 host：一个任务可能覆盖多个域名/子域，同一个后台系统常以不同 host 出现；
// 而"相似"只在**已经被判定为写操作**的链接上才扩散，误伤面可控。
func SimilarLink(a, b string) bool {
	pa, pb := linkPath(a), linkPath(b)
	if pa == "" || pb == "" {
		return false
	}
	if pa == pb {
		return true
	}
	sa, sb := pathSegments(pa), pathSegments(pb)
	if len(sa) == 0 || len(sb) == 0 {
		return false
	}
	la, lb := sa[len(sa)-1], sb[len(sb)-1]
	if la == lb && len(la) >= 3 {
		return true
	}
	return isSegSubsequence(sa, sb) || isSegSubsequence(sb, sa)
}

// pathSegments 把路径拆成非空段。
func pathSegments(p string) []string {
	raw := strings.Split(p, "/")
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		if s != "" {
			out = append(out, strings.ToLower(s))
		}
	}
	return out
}

// isSegSubsequence 判断 sub 是否为 whole 的连续子序列（按段比较，且 sub 至少 1 段）。
//
// 例：["admin","clear"] 是 ["admin","clear","all"] 的连续子序列 → true。
func isSegSubsequence(sub, whole []string) bool {
	if len(sub) == 0 || len(sub) > len(whole) {
		return false
	}
	for i := 0; i+len(sub) <= len(whole); i++ {
		ok := true
		for j := range sub {
			if whole[i+j] != sub[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// dedupStrings 去重（保持首次出现顺序）。
func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
