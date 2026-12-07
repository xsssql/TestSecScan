package aiAgent

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"sync"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/scanfilter"
)

// ============================================================================
// 全局扫描过滤规则（扫描前门禁）—— AiAgent 侧（2026-09-21 新增）
// ============================================================================
// AI 渗透代理会对目标真实发包，且会自主枚举路径与参数（一次任务可能发出成百上千个请求），
// 与扫描节点同属"大批量扫描"风险面。因此复用同一份规则做门禁：
// 命中写操作/文件上传/SQL 类规则的请求【不发送】。
//
// 规则由控制器下发（注册时全量 + 每次拉 AI 任务时按指纹比对补发），本地缓存到
// AiConfig/scan_filter_cache.json，进程重启后先按缓存恢复门禁。
//
// 落点：Session.executeToolCall —— ReAct 循环里所有工具调用的唯一编排入口，
// 与既有 ToolBlockChecker（禁止技能）同层、同样在权限分级之前。
//
// 【无规则即放行】规则为空/总开关关闭时 GateToolCall 一律返回 false，与历史行为一致。
//
// 【写链接学习（2026-09-21 增补）】AI 与扫描节点同构：只拦"本次要发的包"不够——页面上的
// 写按钮（清除/删除/编辑）其链接未必在 AI 的请求里出现过，但只要 AI **看过那个页面**，
// 响应 HTML 里就有它。因此工具返回后调用 LearnWriteLinksFromBody 把响应里的写链接
// 枚举出来记住，后续对"相似链接"的请求一律拦下（见 LearnedLinkBlocked）。
// ============================================================================

// scanFilterTools 需要过门禁的工具名集合（会对目标真实发包的工具）。
//
// 不含 run_temp_poc：它只是把临时 POC 派给扫描节点执行，由扫描节点侧门禁负责。
// 不含浏览器以外的本地工具（文件读写/正则提取等）。
var scanFilterTools = map[string]struct{}{
	"http_request":     {},
	"batch_request":    {},
	"crawl_site":       {},
	"tcp_request":      {},
	"udp_send":         {},
	"browser_navigate": {},
}

// scanFilterCacheFileName 本地缓存文件名（位于 AiConfig 目录）
const scanFilterCacheFileName = "scan_filter_cache.json"

var (
	scanFilterMu  sync.RWMutex
	scanFilterCfg scanfilter.Config
)

// ScanFilterHash 当前本地规则指纹（随 RequestAiTask 上报给控制器做 hash 比对）
func ScanFilterHash() string {
	scanFilterMu.RLock()
	cfg := scanFilterCfg
	scanFilterMu.RUnlock()
	return scanfilter.Fingerprint(cfg)
}

// ApplyScanFilterSync 应用控制器下发的规则集：规范化 → 写内存 → 指纹变化才落盘。
//
// 返回值 changed 表示规则是否发生了实际变化（指纹不同）。与 CaRulesStore 同构：
// 哈希一致直接短路，避免每次下发都写盘。
func ApplyScanFilterSync(cfg scanfilter.Config) (changed bool) {
	scanfilter.Normalize(&cfg)
	// 指纹以本端重算为准（不信任下发值），保证上报给控制器的 hash 与实际生效的规则一致
	cfg.RulesHash = scanfilter.Fingerprint(cfg)

	scanFilterMu.Lock()
	oldHash := scanfilter.Fingerprint(scanFilterCfg)
	scanFilterCfg = cfg
	scanFilterMu.Unlock()

	changed = oldHash != cfg.RulesHash
	if !changed {
		return false
	}
	writeScanFilterCache(cfg)
	return true
}

// LoadScanFilterCache 启动时读取本地缓存的规则（控制器随后会下发覆盖）。
// 文件不存在（首次启动）时保持空规则——即"未配置该功能"，门禁放行。
//
// 内置规则版本升级（2026-09-21 扩充）：控制器不可达时 AiAgent 只能吃本地缓存，
// 这里做一次 ReconcileBuiltin，保证"升级程序即拿到新关键词"。只在【本地缓存加载】时做，
// 控制器下发路径（ApplyScanFilterSync）不做，避免与控制器指纹不一致导致反复重传。
func LoadScanFilterCache() {
	data := readScanFilterCache()
	if len(data) == 0 {
		return
	}
	var cfg scanfilter.Config
	if json.Unmarshal(data, &cfg) != nil {
		return
	}
	scanfilter.Normalize(&cfg)
	if scanfilter.ReconcileBuiltin(&cfg) {
		writeScanFilterCache(cfg) // 就地升级本地缓存，下次启动不必再升级一遍
	}
	cfg.RulesHash = scanfilter.Fingerprint(cfg)
	scanFilterMu.Lock()
	scanFilterCfg = cfg
	scanFilterMu.Unlock()
}

func scanFilterCachePath() string {
	return conf.GetDIr() + "AiConfig/" + scanFilterCacheFileName
}

// readScanFilterCache 读本地规则缓存（文件不存在/读失败返回 nil，由调用方按"无规则"处理）
func readScanFilterCache() []byte {
	data, err := os.ReadFile(scanFilterCachePath())
	if err != nil {
		return nil
	}
	return data
}

// writeScanFilterCache 写本地规则缓存（失败只记日志：内存态已生效，不影响本轮扫描门禁）
func writeScanFilterCache(cfg scanfilter.Config) {
	_ = os.MkdirAll(conf.GetDIr()+"AiConfig", 0o755)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-03"}, "", err)
		return
	}
	if err := os.WriteFile(scanFilterCachePath(), data, 0o644); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-03"}, "", err)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.ScanFilter-04"}, "",
		len(cfg.Rules), cfg.Enabled, shortHash(cfg.RulesHash))
}

// GateToolCall 门禁判定：返回 (命中规则, true) 表示该工具调用必须被拒绝、不发送请求。
//
// 非网络工具、参数里取不到 URL 的调用一律放行；规则为空/总开关关闭一律放行。
func GateToolCall(toolName string, args map[string]any) (scanfilter.Rule, bool) {
	if _, ok := scanFilterTools[strings.ToLower(strings.TrimSpace(toolName))]; !ok {
		return scanfilter.Rule{}, false
	}
	scanFilterMu.RLock()
	cfg := scanFilterCfg
	scanFilterMu.RUnlock()
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return scanfilter.Rule{}, false
	}

	for _, ctx := range toolCallContexts(toolName, args) {
		if r, blocked := scanfilter.Blocked(cfg, ctx); blocked {
			return r, true
		}
	}
	return scanfilter.Rule{}, false
}

// toolCallContexts 从工具参数里抽出待判定请求（URL/方法/请求头/请求体）。
//
// 参数名与各工具实现保持一致（tool_http.go / tool_batch.go / tool_crawl.go / tool_net.go /
// tool_browser.go）：url、method、headers、body / body_hex / body_b64 / raw_request。
// batch_request 的 url 里可能带 {{payload}} 模板占位符——按模板原文匹配即可
// （写操作关键词通常在路径里，不受占位符影响）。
func toolCallContexts(toolName string, args map[string]any) []scanfilter.Ctx {
	if args == nil {
		return nil
	}
	rawURL := strings.TrimSpace(argsGetString(args, "url"))
	method := strings.ToUpper(strings.TrimSpace(argsGetString(args, "method")))
	headers := argsGetString(args, "headers")
	body := argsGetString(args, "body")

	// body 可能是 hex / base64 编码的二进制体（AI 传二进制时的约定），
	// 需要解码后参与关键词匹配，否则"上传包/SQL 语句"会被编码绕过门禁。
	if hexStr := strings.TrimSpace(argsGetString(args, "body_hex")); hexStr != "" && body == "" {
		if decoded, err := hex.DecodeString(hexStr); err == nil {
			body = string(decoded)
		}
	} else if b64Str := strings.TrimSpace(argsGetString(args, "body_b64")); b64Str != "" && body == "" {
		if decoded, err := base64.StdEncoding.DecodeString(b64Str); err == nil {
			body = string(decoded)
		}
	}

	// raw_request：Burp 风格原始报文（batch_request 支持），头和体都在里面，
	// 整体当作 body 参与匹配即可（含 Content-Type 与 multipart 特征）。
	if raw := strings.TrimSpace(argsGetString(args, "raw_request")); raw != "" {
		if rawURL == "" {
			if line := firstRequestLine(raw); line != "" {
				rawURL = line
			}
		}
		body = raw
	}

	if rawURL == "" && body == "" {
		return nil
	}
	if method == "" {
		method = "GET"
	}
	return []scanfilter.Ctx{{URL: rawURL, Method: method, Headers: headers, Body: body}}
}

// firstRequestLine 从 Burp 原始报文里取 "METHOD /path HTTP/1.1" 那一行的路径部分。
// 取不到时返回空串（门禁退化为只按 body 匹配）。
func firstRequestLine(raw string) string {
	line := raw
	if i := strings.IndexAny(raw, "\r\n"); i >= 0 {
		line = raw[:i]
	}
	fields := strings.Fields(line)
	if len(fields) >= 2 {
		return fields[1]
	}
	return ""
}

// scanFilterHasLinkRules 是否启用了写链接枚举规则（没启用就不必抽链接/DOM，省 CPU）。
func scanFilterHasLinkRules(cfg scanfilter.Config) bool {
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return false
	}
	for _, r := range cfg.Rules {
		if r.Enabled && r.MatchType == scanfilter.MatchLink {
			return true
		}
	}
	return false
}

// ============================================================================
// 写链接学习：从工具返回内容里枚举写操作链接，后续拦截相似链接
// ============================================================================
// 场景（用户提出）：AI 用 browser_navigate / http_request 拿到一个页面，页面 HTML 里有个
// "清除缓存"按钮。这个按钮的链接可能永远不出现在 AI 的请求里，只靠 URL 规则发现不了。
// 做法：读完页面后把响应里的链接枚举出来，锚文本/href 命中写链接规则的判为危险链接记住；
// 之后 AI 只要请求"与它相似"的链接（同路径、同末段、同路径段序列），一律拦下。
//
// 与扫描节点的任务级过滤（scanfilter.FilterFlows）共用同一套链接抽取与相似判定，
// 差异只在"链接全集"的范围：节点看得到整个任务的流量，AI 只能看自己访问过的页面。
// ============================================================================

// learnedLinkMax 单会话记住的危险链接上限。
//
// AI 一次任务可能读几十上百个页面，每个页面几十条链接；上限防止长任务把内存吃满。
// 满了之后**不再新增**（不是淘汰旧的）：已经学到的写链接最需要保留，淘汰会让保护变弱。
const learnedLinkMax = 4096

// LearnWriteLinksFromBody 从一次工具返回内容里学习写操作链接。
//
// pageURL 传该内容对应的页面地址（用于把相对 href 解析成绝对地址）；body 传工具输出原文
// （HTML/JSON/文本都行，不是 HTML 时会抽不到链接，直接返回 0）。
//
// 返回本次新学到的危险链接数量（0 表示没有新发现）。已学过的重复链接不重复计数。
func (s *Session) LearnWriteLinksFromBody(pageURL, body string) int {
	if s == nil || body == "" {
		return 0
	}
	scanFilterMu.RLock()
	cfg := scanFilterCfg
	scanFilterMu.RUnlock()
	if !scanFilterHasLinkRules(cfg) {
		return 0
	}

	links := scanfilter.ExtractLinks(body, pageURL)
	if len(links) == 0 {
		return 0
	}
	// 复用任务级过滤引擎做判定：把"这一页"当成一个只有 1 条流量的任务，
	// 于是危险链接枚举、相似链接扩散的语义与扫描节点完全一致（不会两处漂移）。
	flows := []scanfilter.FlowInput{{Ide: "ai-page", URL: pageURL, Method: "GET", ResponseBody: body}}
	res := scanfilter.FilterFlows(cfg, flows)
	if len(res.Links) == 0 {
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.learnedWriteLinks == nil {
		s.learnedWriteLinks = make(map[string]string, 16)
	}
	added := 0
	for _, hit := range res.Links {
		key := scanfilter.NormalizeLink(hit.URL)
		if key == "" {
			continue
		}
		if _, ok := s.learnedWriteLinks[key]; ok {
			continue
		}
		if len(s.learnedWriteLinks) >= learnedLinkMax {
			break
		}
		s.learnedWriteLinks[key] = hit.URL + " [" + hit.Rule + "]"
		added++
	}
	return added
}

// LearnedLinkBlocked 判断本次请求 URL 是否命中"已学到的写链接"或与其相似。
//
// 返回 (命中说明, true) 表示必须拦下。无学习记录 / 规则被关闭时一律放行。
func (s *Session) LearnedLinkBlocked(rawURL string) (string, bool) {
	if s == nil || strings.TrimSpace(rawURL) == "" {
		return "", false
	}
	scanFilterMu.RLock()
	cfg := scanFilterCfg
	scanFilterMu.RUnlock()
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return "", false
	}
	key := scanfilter.NormalizeLink(rawURL)
	if key == "" {
		return "", false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.learnedWriteLinks) == 0 {
		return "", false
	}
	// ① 完全命中
	if src, ok := s.learnedWriteLinks[key]; ok {
		return src, true
	}
	// ② 相似命中（同路径 / 同末段 / 同路径段序列）——即"枚举出的写链接在其它链接里找相似"
	for learned, src := range s.learnedWriteLinks {
		if scanfilter.SimilarLink(key, learned) {
			return src, true
		}
	}
	return "", false
}

// LearnedWriteLinkCount 当前会话已学到的危险链接数（供日志/测试观察）。
func (s *Session) LearnedWriteLinkCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.learnedWriteLinks)
}
