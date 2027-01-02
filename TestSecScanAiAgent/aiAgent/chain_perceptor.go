package aiAgent

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// chain_perceptor —— 攻击链感知器（2027-01-01 新增，借鉴 ARTEX agent/chain_perceptor.go）
// ============================================================================
// "确认了文件读取之后该干什么"此前全靠模型自觉：弱模型确认一个中危就转去测别的，
// 不往配置文件 / 密钥 / 会话伪造的方向深挖。ARTEX 的做法（思想来源 CHECKMATE）：
// "前置条件 → 下一步"的推理放在模型之外，用固定规则从已登记的发现里确定性推导
// "已解锁的攻击链"，排序完全确定，零 LLM 成本。
//
// 这里同构实现，只读三样东西：本会话已上报的漏洞、台账事实与假设、访问过的端点。
// 去掉依赖凭据库 / 意图队列的两条规则，保留六条。输出只做**提醒**（进态势面板与
// 收尾区），不做 finish 拒绝——单会话没有 planner 兜底，拒绝 finish 会让弱模型卡死。
// 开关：TSS_AI_CHAIN_PERCEPTOR=0 关闭（默认开）。
// 方案：TestSecVulnService/md/AI-ARTEX融合设计方案-第四轮.md（F4）。
// ============================================================================

// unlockedChain 一条已具备前置条件的攻击链
type unlockedChain struct {
	RuleID       string `json:"rule_id"`
	Priority     int    `json:"priority"`
	Host         string `json:"host"`
	Precondition string `json:"precondition"`
	NextAction   string `json:"next_action"`
	Trigger      string `json:"trigger"` // 触发它的发现 ID（漏洞名 / 事实 ID）
}

const (
	chainPerceptorMax = 4 // 面板里最多列几条
	chainScanWindow   = 400
)

// chainPerceptorEnabled 是否启用攻击链感知器
func chainPerceptorEnabled() bool {
	return hardSwitch("TSS_AI_CHAIN_PERCEPTOR", "chainPerceptor", true)
}

// ---------------------------------------------------------------------------
// 漏洞类别判定（Name + Description + Parameter 的关键词归类；先判 RCE，防止"命令注入"落进 SQL 注入）
// ---------------------------------------------------------------------------

var chainClassRules = []struct {
	class string
	re    *regexp.Regexp
}{
	{"rce", regexp.MustCompile(`(?i)\brce\b|命令执行|命令注入|远程代码|代码执行|远程命令|反序列化|deserial|command (injection|execution)|os[- ]command|SSTI|模板注入|eval执行`)},
	{"file_read", regexp.MustCompile(`(?i)文件读取|任意文件|文件下载|文件包含|路径穿越|目录遍历|目录穿越|file ?read|path traversal|directory traversal|\blfi\b|/etc/passwd|文件泄露`)},
	{"ssrf", regexp.MustCompile(`(?i)\bssrf\b|服务端请求伪造|服务器端请求伪造`)},
	{"sqli", regexp.MustCompile(`(?i)sql ?注入|sql ?injection|\bsqli\b|联合注入|盲注|报错注入|堆叠注入`)},
	{"xss", regexp.MustCompile(`(?i)\bxss\b|跨站脚本`)},
	{"upload", regexp.MustCompile(`(?i)文件上传|任意上传|上传绕过|\bupload\b`)},
}

// classifyFindingText 把漏洞文本归到六类之一；归不进去返回空串（泛词如"注入 / 配置不当"不算类别）
func classifyFindingText(text string) string {
	for _, r := range chainClassRules {
		if r.re.MatchString(text) {
			return r.class
		}
	}
	return ""
}

// aiSurfaceRe AI 应用表面（聊天补全 / 向量 / MCP / 知识库）。刻意不含 "agent" "prompt" 这类泛词
var aiSurfaceRe = regexp.MustCompile(`(?i)/(v1/)?chat/completions|/v1/messages|/api/chat|/completions\b|/embeddings?\b|/mcp\b|\bmcp/|/rag\b|/llm\b|/knowledge[-_/]|/vector|-v1/chat|/openai|/anthropic|/model/invoke|/generate[-_]?content`)

// privilegedSurfaceRe 已认证 / 管理功能表面（XSS 要有可劫持的特权动作才有意义）
var privilegedSurfaceRe = regexp.MustCompile(`(?i)/(admin|manage|manager|console|dashboard|system|backend|staff|ops)([/?_-]|$)|/(user|users|account|profile|member|password|passwd|pwd|email|phone|role|roles|permission|perms|token|session|login|logout|reset)([/?_-]|$)|修改密码|change.?password|reset.?password`)

// 各链的抑制关键词：台账 / 发现文本里已有这些词，说明这一步已经在做或已做完
var chainSuppress = map[string]*regexp.Regexp{
	"lfi_to_secret":     regexp.MustCompile(`(?i)\.env|secret|config|配置文件|密钥|签名|environ|session.?forg|会话伪造|\brce\b|命令执行`),
	"ssrf_to_internal":  regexp.MustCompile(`(?i)内网|内部服务|metadata|元数据|169\.254|127\.0\.0\.1:|localhost:|本地管理|redis| Consul|etcd`),
	"sqli_to_auth":      regexp.MustCompile(`(?i)认证绕过|auth.?bypass|login.?bypass|提取|dump|拖库|哈希|hash|提权|--sql-query|read file|load_file|os-shell`),
	"xss_to_privileged": regexp.MustCompile(`(?i)账号接管|account.?takeover|会话劫持|session.?hijack|cookie.?steal|窃取|csrf.?token`),
	"upload_to_exec":    regexp.MustCompile(`(?i)webshell|木马|polyglot|解析漏洞|getshell|一句话|服务端执行|svg|存储型`),
	"ai_surface_chain":  regexp.MustCompile(`(?i)提示词注入|prompt.?injection|越狱|jailbreak|跨租户|cross.?tenant|\bmcp\b|工具链授权|tool.?abuse`),
}

// perceiveUnlockedChains 纯函数：按规则推导已解锁的攻击链（已排序、已截断）。
// findings = 本会话已上报漏洞；facts / hyps = 台账快照；surfaces = 访问过的端点。
func perceiveUnlockedChains(findings []conf.AiFindingReport, facts []ledgerFact, hyps []ledgerHypothesis, surfaces []string, oobOK bool) []unlockedChain {
	// 已上报漏洞的类别索引（按 host）
	type cls struct {
		host, name string
	}
	byClass := map[string][]cls{}
	for _, f := range findings {
		text := f.Name + "\n" + f.Description + "\n" + f.Parameter
		if c := classifyFindingText(text); c != "" {
			byClass[c] = append(byClass[c], cls{host: chainHostOf(f.URL), name: f.Name})
		}
	}
	// 已登记文本（用于抑制判定）：全部事实 + 假设 + 发现正文
	var corpus strings.Builder
	for _, f := range facts {
		if f.Outcome == factOutBlocked || f.Outcome == factOutIncomplete {
			continue
		}
		corpus.WriteString(f.Summary + "\n" + f.Detail + "\n")
	}
	for _, h := range hyps {
		corpus.WriteString(h.Statement + "\n" + h.Direction + "\n" + h.CloseReason + "\n")
	}
	for _, f := range findings {
		corpus.WriteString(f.Name + "\n" + f.Description + "\n")
	}
	recorded := corpus.String()
	hasRCE := len(byClass["rce"]) > 0

	suppressed := func(rule string) bool { return chainSuppress[rule].MatchString(recorded) }

	var out []unlockedChain
	add := func(c unlockedChain) {
		out = append(out, c)
	}
	pre := func(key, host string) string {
		return conf.LangStr(key, "") + " @" + host
	}
	// 同一类别多个 host 时只取前 2 个，避免面板被一条规则刷屏
	pick := func(class string) []cls {
		v := byClass[class]
		if len(v) > 2 {
			v = v[:2]
		}
		return v
	}

	if !hasRCE && !suppressed("lfi_to_secret") {
		for _, c := range pick("file_read") {
			add(unlockedChain{"lfi_to_secret", 90, c.host, pre("ai.Chain-21", c.host), conf.LangStr("ai.Chain-11", ""), c.name})
		}
	}
	if !suppressed("ssrf_to_internal") {
		for _, c := range pick("ssrf") {
			add(unlockedChain{"ssrf_to_internal", 88, c.host, pre("ai.Chain-22", c.host), conf.LangStr("ai.Chain-12", ""), c.name})
		}
	}
	if !suppressed("sqli_to_auth") {
		for _, c := range pick("sqli") {
			add(unlockedChain{"sqli_to_auth", 86, c.host, pre("ai.Chain-23", c.host), conf.LangStr("ai.Chain-13", ""), c.name})
		}
	}
	if !suppressed("xss_to_privileged") {
		var surface string
		for _, u := range surfaces {
			if privilegedSurfaceRe.MatchString(u) {
				surface = u
				break
			}
		}
		if surface != "" || privilegedSurfaceRe.MatchString(recorded) {
			for _, c := range pick("xss") {
				add(unlockedChain{"xss_to_privileged", 80, c.host, pre("ai.Chain-24", c.host), conf.LangStr("ai.Chain-14", ""), c.name})
			}
		}
	}
	if !suppressed("upload_to_exec") {
		for _, c := range pick("upload") {
			add(unlockedChain{"upload_to_exec", 78, c.host, pre("ai.Chain-25", c.host), conf.LangStr("ai.Chain-15", ""), c.name})
		}
	}
	if !suppressed("ai_surface_chain") {
		aiHost := ""
		for _, u := range surfaces {
			if aiSurfaceRe.MatchString(u) {
				aiHost = chainHostOf(u)
				break
			}
		}
		if aiHost == "" {
			for _, f := range facts {
				if f.Outcome == factOutVerified && aiSurfaceRe.MatchString(f.Summary+" "+f.Detail) {
					aiHost = chainHostOf(f.Scope.GetHost())
					break
				}
			}
		}
		if aiHost != "" {
			action := conf.LangStr("ai.Chain-16", "")
			if !oobOK {
				action = conf.LangStr("ai.Chain-17", "")
			}
			add(unlockedChain{"ai_surface_chain", 75, aiHost, pre("ai.Chain-26", aiHost), action, aiHost})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		if out[i].RuleID != out[j].RuleID {
			return out[i].RuleID < out[j].RuleID
		}
		return out[i].Host < out[j].Host
	})
	if len(out) > chainPerceptorMax {
		out = out[:chainPerceptorMax]
	}
	return out
}

// chainHostOf 从 URL / host:port 文本里取 host（失败时原样返回截断后的输入）
func chainHostOf(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Host
	}
	if i := strings.IndexAny(s, "/?"); i > 0 {
		s = s[:i]
	}
	return truncateRunes(s, 80)
}

// GetHost 作用域 host 的访问器（factScope 可能为 nil）
func (sc *factScope) GetHost() string {
	if sc == nil {
		return ""
	}
	return sc.Host
}

// visitedSurfaces 本会话访问过的端点（归一化 URL，最近 chainScanWindow 条动作里）
func (s *Session) visitedSurfaces() []string {
	seen := map[string]bool{}
	var out []string
	s.mu.Lock()
	for i := len(s.StepTrace) - 1; i >= 0 && i >= len(s.StepTrace)-chainScanWindow; i-- {
		if k, _ := s.StepTrace[i]["step"].(string); k != "action" {
			continue
		}
		u, _ := s.StepTrace[i]["url"].(string)
		d := normalizeDirection(u)
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	s.mu.Unlock()
	return out
}

// perceiveChainsForBrief 面板用的攻击链视图；关闭或没有前置条件时返回空
func (s *Session) perceiveChainsForBrief() []unlockedChain {
	if !chainPerceptorEnabled() {
		return nil
	}
	l := s.getLedger()
	snap := l.snapshot()
	return perceiveUnlockedChains(s.reportedVulnsSnapshot(), snap.Facts, snap.Hypotheses, s.visitedSurfaces(), strings.TrimSpace(s.Task.OobUnavailable) == "")
}

// renderChainLines 面板"已解锁的攻击链"段
func renderChainLines(chains []unlockedChain) string {
	if len(chains) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(conf.LangStr("ai.Chain-01", ""))
	for _, c := range chains {
		sb.WriteString(fmt.Sprintf(conf.LangStr("ai.Chain-02", ""), c.RuleID, c.Precondition, c.NextAction))
	}
	return sb.String()
}

// chainWrapupNote 收尾区提示：有已解锁但未尝试的链时，要求报告里如实列为未完成
func (s *Session) chainWrapupNote() string {
	chains := s.perceiveChainsForBrief()
	if len(chains) == 0 {
		return ""
	}
	var items []string
	for _, c := range chains {
		items = append(items, c.RuleID+" → "+c.NextAction)
	}
	return fmt.Sprintf(conf.LangStr("ai.Chain-03", ""), strings.Join(items, "；"))
}
