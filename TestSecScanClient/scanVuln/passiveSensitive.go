package scanVuln

import (
	"net/url"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 被动流量「实时敏感信息匹配」（2026-10-09 新增）
// ============================================================
// 场景：任务高级设置里打开「实时匹配敏感信息」后，**被动流量**（MITM 抓到的 HTTP 响应 /
// WebSocket 帧 / SSE 事件）也要按 vuln-000007 的敏感信息规则匹配，命中即上报漏洞。
//
// 为什么要单独一个文件（而不是塞进 privilegeVulnSensitive.go）：
//   - 主动扫描那条链路（sensitiveScan/checkSensitiveResponse）依赖 Scanner / Flow / 请求响应快照，
//     而被动流量只有"一段文本 + URL"，且**必须能在 MITM 之外调用**（见下）；
//   - 但**判定口径必须完全一致**（白名单过滤 + matchSpecialRule 的阈值/正则/exclude 语义），
//     所以这里只做"取规则 + 遍历"，真正的匹配一律复用同包既有函数，绝不复制一份规则逻辑。
//
// 为什么调用方是 scanFun 的 ForTraffic（而非 MitmAddon.Response）：
//   Response(f *proxy.Flow) 在代理的同步回调里，用户浏览器正等它返回；在那里跑上百条正则
//   会直接拖慢用户访问。ForTraffic 由后台协程每 500ms 批量跑一次，把匹配放这里，
//   即使慢几毫秒也只影响"被动流量推给 GUI"的节奏，不影响网页本身（用户明确要求）。

// PassiveSensitiveHit 一次命中（一个规则命中一条流量）
type PassiveSensitiveHit struct {
	// Describe 规则描述（rule["describe"]，如"密码信息"/"邮箱地址"）
	Describe string
	// RuleText 匹配公式（describe + match + keyword，与主动扫描同一口径）
	RuleText string
	// Keywords 实际命中的关键字/正则子串（GUI 高亮用）
	Keywords []string
}

// PassiveSensitiveMatcher 被动流量敏感信息匹配器（按任务加载一次，可复用）
type PassiveSensitiveMatcher struct {
	hits  []conf.SpecialRule // 命中规则（type 不以"白名单"开头）
	white []conf.SpecialRule // 白名单规则（静态资源/搜索引擎等，命中即跳过检测）
	form  *conf.VulnFormYaml // vuln-000007 表单（漏洞名称/等级/多语言文本/修复建议）
}

// LoadPassiveSensitiveMatcher 按任务配置加载匹配器。
// 返回的 matcher 可能为 nil（未找到模板 / 敏感信息检测未启用 / 没有任何命中规则），
// 调用方用 Empty() 判断即可，不必区分原因。
func LoadPassiveSensitiveMatcher(taskConf conf.NewWebScanTaskConfig) *PassiveSensitiveMatcher {
	// 复用主动扫描的取配置口径：getSensitiveCheckConfig 负责"这个任务是否要检测敏感信息 + 取模板"
	enable, form := getSensitiveCheckConfig(taskConf)
	if !enable || form == nil {
		return nil
	}
	m := &PassiveSensitiveMatcher{form: form}
	for _, rule := range loadSpecialRules(form) {
		if !ruleOpen(rule) {
			continue
		}
		if isSensitiveWhitelistRule(rule) {
			m.white = append(m.white, rule)
			continue
		}
		m.hits = append(m.hits, rule)
	}
	if len(m.hits) == 0 {
		return nil
	}
	return m
}

// Form 返回 vuln-000007 表单（上报漏洞明细要用它的名称/等级/多语言文本）
func (m *PassiveSensitiveMatcher) Form() *conf.VulnFormYaml {
	if m == nil {
		return nil
	}
	return m.form
}

// Empty 是否没有可用的命中规则
func (m *PassiveSensitiveMatcher) Empty() bool {
	return m == nil || len(m.hits) == 0
}

// Check 对一段被动流量内容做匹配。
//
//	method  请求方法（参与 VulnHash 计算，保证与主动扫描同一条漏洞能合并）
//	rawURL  完整 URL（白名单按主机名/路径过滤；同时作为漏洞明细的 URL）
//	target  要匹配的文本（HTTP 响应体 / WebSocket 帧内容 / SSE 事件 data）
//
// 白名单命中 ⇒ 直接返回 nil（与主动扫描一致：静态资源、搜索引擎页面不报）。
func (m *PassiveSensitiveMatcher) Check(method, rawURL, target string) []PassiveSensitiveHit {
	if m.Empty() || strings.TrimSpace(target) == "" {
		return nil
	}
	// 白名单口径与主动扫描**同一个函数**（2026-10-09 从 sensitiveWhitelisted 提取）
	if rule, hit := sensitiveWhitelistHit(m.white, rawURL); hit {
		_ = rule
		return nil
	}
	var out []PassiveSensitiveHit
	for _, rule := range m.hits {
		// URL 匹配闸门（2026-10-20，与主动扫描同一口径，见 privilegeVulnSensitive.go 文件头）：
		// location=urlPath 的规则描述的是 URL 路径，本函数的 target 是**响应内容**，
		// 拿它去比只会把"正文里恰好出现 /actuator 字样的页面"误报成敏感信息泄露。
		if sensitiveRuleUsesRequestURL(rule) {
			continue
		}
		res := matchSpecialRule(rule, target)
		if !res.matched {
			continue
		}
		describe := rule["describe"]
		if describe == "" {
			describe = "敏感信息"
		}
		out = append(out, PassiveSensitiveHit{
			Describe: describe,
			RuleText: res.ruleText,
			Keywords: res.keywords,
		})
	}
	return out
}

// BuildPassiveSensitiveDetail 组装被动流量的漏洞明细（复用主动扫描同一套字段口径）。
//
// 说明：VulnHash 用同包的 buildVulnHash（vulnIde+method+URL+请求体）计算 ⇒ 同一接口的同一
// 敏感信息在主动扫描与被动匹配之间哈希一致，控制器按 (TaskIde, VulnHash) 去重合并，不会双份入库。
func (m *PassiveSensitiveMatcher) BuildPassiveSensitiveDetail(taskConf conf.NewWebScanTaskConfig,
	method, rawURL, target string, hit PassiveSensitiveHit, ip string,
	ideTraffic string, reqRaw, respRaw []byte) conf.VulnerabilityDetail {
	form := m.form
	name := "敏感信息泄露"
	rank := "3"
	desc := ""
	fix := ""
	defaultLang := ""
	var languages map[string]conf.VulnLangText
	if form != nil {
		if form.Name != "" {
			name = form.Name
		}
		if form.Level != "" {
			rank = levelToRank(form.Level)
		}
		desc = form.Description
		fix = form.Solution
		defaultLang = form.DefaultLanguage
		languages = form.Languages
	}
	// DomainName 取主机名（不含端口）：与主动扫描的归属口径一致
	domain := rawURL
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		domain = u.Hostname()
	}
	detail := conf.VulnerabilityDetail{
		VulnIde:  "vuln-000007",
		TaskIde:  taskConf.TaskIde,
		VulnHash: buildVulnHash("vuln-000007", method, rawURL, nil, nil),
		// DomainID = 触发本次命中的被动流量包标识（capHttp- 等）。GUI 漏洞详情「原始包」
		// 按它回控制器取 MITM 原始请求/响应；为空时控制器还会按 URL 目录回溯（2026-10-21）。
		DomainID:          ideTraffic,
		DomainName:        domain,
		VulnID:            "vuln-000007",
		VulnName:          name,
		Rank:              rank,
		CurrentRank:       rank,
		Confidence:        80,
		URL:               rawURL,
		HttpMethod:        method,
		IssueDescription:  "被动流量中检测到敏感信息泄露【" + hit.Describe + "】。\n" + desc,
		FixRecommendation: fix,
		DefaultLanguage:   defaultLang,
		Languages:         languages,
		// 敏感信息高亮三件套（GUI 纯文本查看器按关键字高亮）
		SensitiveKeywords:  hit.Keywords,
		SensitiveMatchRule: hit.RuleText,
		SensitiveText:      sensitiveWindow(target, hit.Keywords, 200),
	}
	// 原始报文（2026-10-21）：临时结果同样要有「原始包」可看。HTTP 用 MITM 抓包快照，
	// WS/SSE 用握手请求 + 触发命中那一帧，口径与主动扫描的 Requests 一致。
	if len(reqRaw) > 0 || len(respRaw) > 0 {
		detail.Requests = []conf.RequestData{{
			RequestID:    conf.UUID("req-"),
			Index:        0,
			RequestData:  string(reqRaw),
			ResponseData: string(respRaw),
			SourceTag:    "poc",
		}}
	}
	return detail
}
