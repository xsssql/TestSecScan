package aiAgent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ============================================================================
// traffic_passive —— 被动流量零请求分析工具（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R3）
// ============================================================================
// 借鉴 ARTEX traffic/surface.go、identity_diff.go、signals.go：先对**已录流量**做确定性分析再发包，
// 减少主动请求量与注入面。三个工具都只读、不发请求（PermSafe），数据源两处：
//   ① 任务带来的漏洞报文 Task.VulnDetail.Requests（请求/响应原文）；
//   ② 本会话观察日志（工具调用入参里的 url/method/headers 与工具输出）。
// 刻意**只给参数名不给值**：值是注入面也是敏感数据，模型要值时按 seq 用 search_output 取单条。
//
//   traffic_surface        按 host 的路由表（方法 + URL 模板 + 参数名 + 出现次数 + 状态码集合），上限 2000 行
//   traffic_identity_diff  对比两条流量的身份凭据：相同 / 不同 / 未观测——不返回任何值
//   traffic_signals        去重后的线索清单（令牌参数、调试参数、报错特征、管理路径、上传点、回调参数），上限 100 条
// ============================================================================

const (
	surfaceMaxRows   = 2000
	signalsMaxItems  = 100
	passiveBodyLimit = 64 * 1024 // 单条响应体参与特征匹配的上限
)

// ---------------------------------------------------------------------------
// 数据源归一化：把两处流量整理成统一的 passiveExchange
// ---------------------------------------------------------------------------

type passiveExchange struct {
	Ref      string // 引用：包序号 "#3" 或观察日志 "seq=12"
	Method   string
	URL      string
	Headers  string // 请求头原文
	Body     string // 请求体
	Response string
}

// passiveExchanges 收集本会话可见的全部已录流量（纯读取，不加锁以外的副作用）
func (s *Session) passiveExchanges() []passiveExchange {
	var out []passiveExchange
	// 漏洞报文里的请求行是相对路径：用漏洞 URL 的 scheme://host 补全，才能按 host 归并
	base := ""
	if u := absoluteURL(s.Task.VulnDetail.URL); u != nil {
		base = u.Scheme + "://" + u.Host
	}
	fix := func(u string) string {
		if base != "" && strings.HasPrefix(u, "/") {
			return base + u
		}
		return u
	}
	for i, r := range s.Task.VulnDetail.Requests {
		e := passiveExchange{Ref: "#" + itoaInt(i), Response: truncateBytes(r.ResponseData, passiveBodyLimit)}
		e.Method, e.URL = requestLineOf(r.RequestData)
		e.URL = fix(e.URL)
		h, b := splitRawRequest(r.RequestData)
		e.Headers, e.Body = h, b
		out = append(out, e)
	}
	for _, o := range s.getObservations().all() {
		if !strings.Contains(strings.ToLower(o.Tool), "http") && o.Tool != "crawl_site" {
			continue
		}
		e := passiveExchange{Ref: "seq=" + itoaInt64(o.Seq), Response: truncateBytes(o.Output, passiveBodyLimit), URL: o.URL}
		args := map[string]any{}
		_ = json.Unmarshal([]byte(o.Args), &args)
		if m := strings.ToUpper(argsGetString(args, "method")); m != "" {
			e.Method = m
		} else if e.Method == "" {
			e.Method = "GET"
		}
		if u := strings.TrimSpace(argsGetString(args, "url")); u != "" {
			e.URL = u
		}
		if raw := strings.TrimSpace(argsGetString(args, "raw_request")); raw != "" {
			if m, u := requestLineOf(raw); m != "" {
				e.Method, e.URL = m, u
			}
			e.Headers, e.Body = splitRawRequest(raw)
		} else {
			if h := argsGetString(args, "headers"); h != "" {
				e.Headers = h
			}
			e.Body = strings.TrimSpace(argsGetString(args, "body"))
		}
		out = append(out, e)
	}
	return out
}

func itoaInt(n int) string     { return itoaInt64(int64(n)) }
func itoaInt64(n int64) string { return strconv.FormatInt(n, 10) }

// requestLineOf 从 Burp 式原始报文取 (方法, 完整 URL 或路径)
func requestLineOf(raw string) (method, target string) {
	m, p := firstRequestLineParts(raw)
	return m, p
}

// firstRequestLineParts 取原始报文首行的 (方法, 路径)
func firstRequestLineParts(raw string) (method, path string) {
	line := raw
	if i := strings.IndexAny(raw, "\r\n"); i >= 0 {
		line = raw[:i]
	}
	f := strings.Fields(strings.TrimSpace(line))
	if len(f) < 2 || !strings.HasPrefix(f[2], "HTTP/") {
		return "", ""
	}
	return strings.ToUpper(f[0]), f[1]
}

// splitRawRequest 把原始报文拆成（请求头原文, 请求体）
func splitRawRequest(raw string) (headers, body string) {
	i := strings.Index(raw, "\r\n\r\n")
	if i >= 0 {
		return raw[:i], raw[i+4:]
	}
	i = strings.Index(raw, "\n\n")
	if i >= 0 {
		return raw[:i], raw[i+2:]
	}
	return raw, ""
}

// absoluteURL 把路径补成可解析的 URL（相对路径拼一个占位 host）
func absoluteURL(u string) *url.URL {
	u = strings.TrimSpace(u)
	if u == "" {
		return nil
	}
	if !strings.Contains(u, "://") && strings.HasPrefix(u, "/") {
		u = "http://placeholder.invalid" + u
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return nil
	}
	return parsed
}

func hostOfURL(u string) string {
	p := absoluteURL(u)
	if p == nil {
		return ""
	}
	return strings.ToLower(p.Hostname())
}

// ---------------------------------------------------------------------------
// traffic_surface
// ---------------------------------------------------------------------------

var (
	idSegmentRe  = regexp.MustCompile(`^[0-9a-fA-F]{8,}$|^\d+$|^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	statusLineRe = regexp.MustCompile(`(?m)^HTTP/[0-9.]+ (\d{3})`)
)

// pathTemplate 把路径里的数字 / 哈希 / UUID 段归一成 {id}
func pathTemplate(path string) string {
	p := absoluteURL(path)
	if p == nil {
		return path
	}
	segs := strings.Split(p.Path, "/")
	for i, sg := range segs {
		if sg != "" && idSegmentRe.MatchString(sg) {
			segs[i] = "{id}"
		}
	}
	return strings.Join(segs, "/")
}

type surfaceRow struct {
	Host    string
	Method  string
	Path    string
	Params  []string
	Count   int
	Status  map[string]int
	Samples []string // 最多 2 个引用
}

// buildSurface 生成路由表（纯函数）
func buildSurface(exs []passiveExchange) []surfaceRow {
	idx := map[string]*surfaceRow{}
	var order []string
	for _, e := range exs {
		if e.URL == "" {
			continue
		}
		u := absoluteURL(e.URL)
		if u == nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		method := strings.ToUpper(strings.TrimSpace(e.Method))
		if method == "" {
			method = "GET"
		}
		tpl := pathTemplate(e.URL)
		key := host + " " + method + " " + tpl
		row := idx[key]
		if row == nil {
			row = &surfaceRow{Host: host, Method: method, Path: tpl, Status: map[string]int{}}
			idx[key] = row
			order = append(order, key)
		}
		row.Count++
		for name := range u.Query() {
			if !containsString(row.Params, name) {
				row.Params = append(row.Params, name)
			}
		}
		if m := statusLineRe.FindStringSubmatch(e.Response); m != nil {
			row.Status[m[1]]++
		}
		if len(row.Samples) < 2 && !containsString(row.Samples, e.Ref) {
			row.Samples = append(row.Samples, e.Ref)
		}
	}
	sort.Strings(order)
	out := make([]surfaceRow, 0, len(order))
	for _, k := range order {
		r := idx[k]
		sort.Strings(r.Params)
		out = append(out, *r)
	}
	if len(out) > surfaceMaxRows {
		out = out[:surfaceMaxRows]
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func surfaceTool() *Tool {
	return &Tool{
		Name: "traffic_surface",
		Description: "根据已录流量（任务带来的报文 + 本会话发过的请求）列出目标的接口清单：host、方法、URL 模板、参数名、出现次数、状态码。" +
			"【不发请求】。参数只给名字不给值（要值用 search_output 按 seq 取）。【何时用】动手前先看有哪些接口、哪些参数，再决定测什么。",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Perm: PermSafe,
		Execute: func(_ context.Context, _ map[string]any, s *Session) ToolResult {
			if s == nil {
				return ToolResult{Success: false, Output: "会话不可用"}
			}
			rows := buildSurface(s.passiveExchanges())
			if len(rows) == 0 {
				return ToolResult{Success: true, Output: "还没有已录流量：任务没有附带报文，本会话也还没发过 HTTP 请求。"}
			}
			var sb strings.Builder
			sb.WriteString("接口清单（" + itoaInt(len(rows)) + " 行；来源 " + itoaInt(len(s.passiveExchanges())) + " 条流量；未发任何请求）\n")
			sb.WriteString("host | 方法 | 路径模板 | 参数名 | 次数 | 状态码 | 样本\n")
			for _, r := range rows {
				codes := make([]string, 0, len(r.Status))
				for c := range r.Status {
					codes = append(codes, c+"×"+itoaInt(r.Status[c]))
				}
				sort.Strings(codes)
				sb.WriteString(r.Host + " | " + r.Method + " | " + r.Path + " | " + strings.Join(r.Params, ",") + " | " +
					itoaInt(r.Count) + " | " + strings.Join(codes, ",") + " | " + strings.Join(r.Samples, ",") + "\n")
			}
			if len(rows) == surfaceMaxRows {
				sb.WriteString("…已达上限，结果已截断\n")
			}
			return ToolResult{Success: true, Output: sb.String()}
		},
	}
}

// ---------------------------------------------------------------------------
// traffic_identity_diff
// ---------------------------------------------------------------------------

var credentialHeaders = []string{"cookie", "authorization", "x-api-key", "x-auth-token", "x-token", "api-key", "proxy-authorization"}

// identityFingerprints 取一条流量里的凭据指纹：头名 → sha256(值)（不保留明文）
func identityFingerprints(e passiveExchange) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(e.Headers, "\n") {
		line = strings.TrimRight(line, "\r")
		i := strings.Index(line, ":")
		if i <= 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		if val == "" || !containsString(credentialHeaders, name) {
			continue
		}
		sum := sha256.Sum256([]byte(name + ":" + val))
		out[name] = hex.EncodeToString(sum[:8])
	}
	return out
}

// topJSONKeys 解析请求体顶层 JSON 的键集合（解析失败返回 nil）
func topJSONKeys(body string) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(strings.TrimSpace(body)), &m) != nil {
		return nil
	}
	return m
}

func identityDiffTool() *Tool {
	return &Tool{
		Name: "traffic_identity_diff",
		Description: "对比两条已录流量的身份凭据是否相同（Cookie / Authorization / API Key 等，按哈希比对，不返回任何值），" +
			"并列出请求体顶层 JSON 里取值不同的字段名。【不发请求】。【何时用】判断手里有没有两种身份的流量可做越权对比——" +
			"凭据不同才有做 IDOR/BOLA 的前提；凭据相同就先去弄第二个身份。ref 填 traffic_surface 样本列的值。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"ref_a": map[string]any{"type": "string", "description": "第一条流量的引用（如 seq=12 或 #0）"},
				"ref_b": map[string]any{"type": "string", "description": "第二条流量的引用"},
			},
			"required": []string{"ref_a", "ref_b"},
		},
		Perm: PermSafe,
		Execute: func(_ context.Context, args map[string]any, s *Session) ToolResult {
			if s == nil {
				return ToolResult{Success: false, Output: "会话不可用"}
			}
			exs := s.passiveExchanges()
			a, b := findExchange(exs, argsGetString(args, "ref_a")), findExchange(exs, argsGetString(args, "ref_b"))
			if a == nil || b == nil {
				return ToolResult{Success: true, Output: "找不到引用的流量（ref 应取 traffic_surface 样本列的值，如 seq=12 或 #0）。"}
			}
			return ToolResult{Success: true, Output: identityDiffText(*a, *b)}
		},
	}
}

func findExchange(exs []passiveExchange, ref string) *passiveExchange {
	ref = strings.TrimSpace(ref)
	for i := range exs {
		if exs[i].Ref == ref {
			return &exs[i]
		}
	}
	return nil
}

// identityDiffText 两条流量的身份差异（纯函数，不输出任何凭据值）
func identityDiffText(a, b passiveExchange) string {
	fa, fb := identityFingerprints(a), identityFingerprints(b)
	var sb strings.Builder
	sb.WriteString("身份对比 " + a.Ref + " vs " + b.Ref + "（按哈希比对，不返回凭据值）\n")
	names := map[string]bool{}
	for n := range fa {
		names[n] = true
	}
	for n := range fb {
		names[n] = true
	}
	if len(names) == 0 {
		sb.WriteString("凭据：两条流量都未观测到（没有 Cookie / Authorization / API Key 类请求头）\n")
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		va, oka := fa[n]
		vb, okb := fb[n]
		switch {
		case oka && okb && va == vb:
			sb.WriteString(n + "：相同\n")
		case oka && okb:
			sb.WriteString(n + "：不同\n")
		case oka:
			sb.WriteString(n + "：仅 " + a.Ref + " 有\n")
		default:
			sb.WriteString(n + "：仅 " + b.Ref + " 有\n")
		}
	}
	ka, kb := topJSONKeys(a.Body), topJSONKeys(b.Body)
	if ka != nil && kb != nil {
		var changed []string
		for k := range ka {
			if vb, ok := kb[k]; ok && string(vb) != string(ka[k]) {
				changed = append(changed, k)
			}
		}
		sort.Strings(changed)
		if len(changed) > 20 {
			changed = changed[:20]
		}
		if len(changed) == 0 {
			sb.WriteString("请求体顶层 JSON：无取值不同的字段\n")
		} else {
			sb.WriteString("请求体顶层 JSON 取值不同的字段：" + strings.Join(changed, ", ") + "\n")
		}
	} else {
		sb.WriteString("请求体：不是两条都是顶层 JSON 对象，未做字段对比\n")
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// traffic_signals
// ---------------------------------------------------------------------------

type signalRule struct {
	Kind string
	Re   *regexp.Regexp
}

var paramNameRules = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"令牌参数", regexp.MustCompile(`(?i)^(access_?token|token|auth|auth_?token|api_?key|apikey|sig|signature|jwt|session|sid|key|secret)$`)},
	{"调试参数", regexp.MustCompile(`(?i)^(debug|test|dev|develop|trace|verbose|admin|dry_?run)$`)},
	{"回调参数(SSRF线索)", regexp.MustCompile(`(?i)^(url|uri|link|redirect|redirect_?url|next|return|returnurl|callback|cb|target|dest|destination|feed|fetch|proxy|path|file)$`)},
}

var responseRules = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"报错特征", regexp.MustCompile(`(?i)(stack trace|exception in|java\.lang\.|sql syntax|mysql_fetch|ora-\d{5}|unclosed quotation|warning: .* on line|traceback \(most recent)`)},
	{"调试信息泄露", regexp.MustCompile(`(?i)(x-debug|debug_?token|phpinfo\(|SERVER_SOFTWARE|DOCUMENT_ROOT)`)},
}

var locationRe = regexp.MustCompile(`(?im)^Location:[ 	]*(\S+)`)

var pathRules = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"管理路径", regexp.MustCompile(`(?i)/(admin|manager|console|dashboard|sys|system|backend|phpmyadmin|actuator)(/|$|\?|:|\.)`)},
	{"上传点", regexp.MustCompile(`(?i)/(upload|import|attach|file|avatar|logo|image)(s)?(/|$|\?|:|\.)`)},
	{"调试接口", regexp.MustCompile(`(?i)/(debug|dev|test|trace|actuator|swagger|api-docs|v2/api-docs|openapi)`)},
}

type signalItem struct {
	Kind    string
	Detail  string
	Samples []string
}

// buildSignals 扫描全部流量产出线索（纯函数）
func buildSignals(exs []passiveExchange) []signalItem {
	idx := map[string]*signalItem{}
	var order []string
	add := func(kind, detail, ref string) {
		key := kind + "|" + detail
		it := idx[key]
		if it == nil {
			it = &signalItem{Kind: kind, Detail: detail}
			idx[key] = it
			order = append(order, key)
		}
		if len(it.Samples) < 3 && !containsString(it.Samples, ref) {
			it.Samples = append(it.Samples, ref)
		}
	}
	for _, e := range exs {
		u := absoluteURL(e.URL)
		if u == nil {
			continue
		}
		full := u.Scheme + "://" + u.Host + u.Path
		for name := range u.Query() {
			for _, r := range paramNameRules {
				if r.re.MatchString(name) {
					add(r.kind, name+" @"+strings.ToLower(u.Hostname())+pathTemplate(u.Path), e.Ref)
				}
			}
		}
		for _, r := range responseRules {
			if m := r.re.FindString(e.Response); m != "" {
				add(r.kind, strings.Join(strings.Fields(m), " ")+" @"+strings.ToLower(u.Hostname()), e.Ref)
			}
		}
		for _, r := range pathRules {
			if r.re.MatchString(full) {
				add(r.kind, strings.ToLower(u.Hostname())+pathTemplate(u.Path), e.Ref)
			}
		}
		// 响应的 Location 头：跳转目标也是线索（比如登录后跳 /admin/index）
		for _, m := range locationRe.FindAllStringSubmatch(e.Response, 4) {
			loc := m[1]
			if lu := absoluteURL(loc); lu != nil {
				lfull := loc
				if lu.Host == "" {
					lfull = u.Scheme + "://" + u.Host + loc
				}
				for _, r := range pathRules {
					if r.re.MatchString(lfull) {
						add(r.kind, strings.ToLower(u.Hostname())+pathTemplate(lu.Path)+"（跳转目标）", e.Ref)
					}
				}
			}
		}
	}
	sort.Strings(order)
	out := make([]signalItem, 0, len(order))
	for _, k := range order {
		out = append(out, *idx[k])
		if len(out) >= signalsMaxItems {
			break
		}
	}
	return out
}

func signalsTool() *Tool {
	return &Tool{
		Name: "traffic_signals",
		Description: "从已录流量里提取值得优先看的线索：令牌类参数、调试参数、回调类参数（SSRF 线索）、报错特征、调试信息泄露、管理路径、上传点、调试接口。" +
			"【不发请求】每条带样本引用。【何时用】动手前扫一眼，决定先验证什么；清单为空说明流量里没有明显线索，按常规思路测。",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Perm: PermSafe,
		Execute: func(_ context.Context, _ map[string]any, s *Session) ToolResult {
			if s == nil {
				return ToolResult{Success: false, Output: "会话不可用"}
			}
			items := buildSignals(s.passiveExchanges())
			if len(items) == 0 {
				return ToolResult{Success: true, Output: "已录流量里没有命中线索特征。"}
			}
			var sb strings.Builder
			sb.WriteString("线索清单（" + itoaInt(len(items)) + " 条；未发任何请求）\n")
			for _, it := range items {
				sb.WriteString("- [" + it.Kind + "] " + it.Detail + "  样本 " + strings.Join(it.Samples, ",") + "\n")
			}
			return ToolResult{Success: true, Output: sb.String()}
		},
	}
}
