package scanVuln

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 敏感信息匹配检测（vuln-000007，全局）
// ============================================================
// 敏感信息泄露检测：在**所有请求**的响应中匹配预设的"专项漏洞规则"（如账号/密码/邮箱/身份证号等），
// 若响应内容泄露敏感字段则上报漏洞。
//
// 规则格式（MatchRule.SpecialRules，键值对形式，字段可自定义）：
//   - match    匹配方式 keyword=关键字 / regular=正则（缺省 keyword）
//   - location 匹配位置：**body=响应体（缺省，也是主动检测唯一会使用的目标）**；
//     urlPath 为历史规则形态，**主动扫描不再按它匹配** —— 见下方「URL 匹配闸门」
//   - keyword  关键字/正则内容（多值用换行分隔，支持 0x 十六进制与 \r\n 转义）
//   - describe 规则描述（如 账号/密码/邮箱）
//   - isOpen   是否启用（false/0/no 表示停用）
//   - type     规则分类（2026-09-17 起参与判定）：以"白名单"开头的类型
//     （白名单域名 / 白名单路径 / 白名单URL后缀）是**过滤器**而非命中规则，见下；
//     其余（敏感内容 / 有价值信息 / 敏感路径 等）为命中规则
//   - isImportant / accuracy 仅作展示与人工判读，不参与判定
//
// URL 匹配闸门（2026-10-20）：`location: urlPath` 的规则**不参与主动扫描检测**。
// 主动扫描里的请求 URL 是**扫描器自己选的**（POC 模板本来就按设计直接请求
// /actuator、/swagger-ui.html、/graphiql 这类敏感接口），用这个 URL 去命中「敏感路径」规则
// 等于"我请求了它，所以它敏感"：POC 模板扫描下的命中率接近 100%，且命中值与响应内容无关，
// 全部是误报（用户报障："很多匹配出来的漏洞都匹配到请求的url了…本来很多接口就是请求的敏感接口，
// 导致那种请求的敏感接口也被匹配到，误报非常的高"）。
// 真正承载泄露信息的是**响应内容**：body 规则照常检测，只是不再把"我们请求的 URL"当证据。
//
// 白名单语义（2026-09-17 新增；**2026-10-14 起主动 POC 扫描路径不再套用，见下**）：
// 规则随 106 条敏感信息规则一并导入 vuln-000007 的 `MatchRules[].SpecialRules`。
//   - 命中白名单的请求**不做**敏感信息检测（避免把搜索引擎结果页、静态资源、带编码字符的
//     垃圾 URL 的响应内容当成泄露）；
//   - 判定对象**按规则子类型分开**：白名单域名只比主机名，白名单路径/URL后缀只比 URL 路径
//     （"任一关键字包含即命中"，比命中规则宽 —— 白名单应尽量宽）；
//     早期把"主机名+路径"拼接后统一比对，导致端口冒号命中路径规则 `:`、整站被跳过；
//   - 白名单规则**不得**进入命中循环：否则 URL 里出现 png/css 之类就会误报成"敏感信息泄露"。
//
// ⚠️ **2026-10-14 用户口径（CLAUDE.md 3.628）**：这类"URL 过滤"规则**只作用于 URL 采集阶段**
// （爬虫爬到的 URL、被动流量里用户勾选的 URL），**检测阶段不得因它静默跳过 POC**。
// 原因：关键字是对路径做**子串**包含（`ts`/`min`/`%` …），命中面极宽，实际等于对大部分目标
// 整站关闭敏感信息检测（用户报障，任务日志里成百上千条"命中白名单规则[…],跳过检测"）。
// 故 `checkSensitiveResponse`（主动 POC 路径）**已移除**该过滤；判定实现只为
// **实时被动流量匹配**（scanVuln/passiveSensitive.go）保留。
//
// 前端"专项漏洞规则"表格编辑器生成的输入格式：
//   {{match}}:{{keyword}},{{location}}:{{body}},{{keyword}}:{{pass\nemail}}
//
// 重要设计：
//   - **全局检测**：任意 POC 扫描（SQLi/XSS/目录浏览/yaml 模板等）的请求响应都会检查；
//   - **前置漏洞 Ide**：记录发现敏感信息时的前置 POC，复测时先运行前置 POC 再检测敏感信息；
//   - 与"不存在的页面(404)"基线区分，避免把404页当敏感信息泄露。

// sensitiveScan vuln-000007 敏感信息检测（独立扫描入口）
// 由于 checkSensitiveResponse 已在所有请求中全局检查并上报，此处仅对基础请求探测一次。
func (s *Scanner) sensitiveScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	s.ensureNotFoundBaseline(baseReq)
	// 发送基础请求，checkSensitiveResponse 会自动检查并上报敏感信息
	s.sqliRequest(baseReq)
	// 上报走 reportSensitiveInfo，不通过 onVulnFound（避免双重上报）
	return s.privReqNum, false
}

// ensureSpecialRules 确保专项漏洞规则已加载（懒加载，只执行一次）
// 规则来源：ScannerOption.SpecialRules（scanInit 从 vuln-000007 模板的 MatchRule.SpecialRules 提取），
// 兜底从当前模板的 MatchRules[].SpecialRules 读取。
func (s *Scanner) ensureSpecialRules() {
	if s.sensitiveRulesLoaded {
		return
	}
	s.sensitiveRulesLoaded = true
	if len(s.opt.SpecialRules) > 0 {
		return
	}
	// 兜底：从当前漏洞模板的 MatchRules[].SpecialRules 提取
	if s.opt.VulnForm != nil {
		var rules []conf.SpecialRule
		for _, mr := range s.opt.VulnForm.MatchRules {
			if len(mr.SpecialRules) > 0 {
				rules = append(rules, mr.SpecialRules...)
			}
		}
		s.opt.SpecialRules = rules
	}
}

// checkSensitiveResponse 检查单个请求响应是否泄露敏感信息（全局检测，vuln-000007）
// 命中后通过 reportSensitiveInfo 上报（自动去重，排除与404基线相似的页面）。
func (s *Scanner) checkSensitiveResponse(req *T.HttpRequest, resp *T.HttpResponse) {
	// 懒加载专项漏洞规则（一次）
	s.ensureSpecialRules()
	if !s.opt.EnableSensitiveCheck || s.opt.SensitiveVulnForm == nil || resp == nil || len(s.opt.SpecialRules) == 0 {
		return
	}
	// 白名单过滤已移除（2026-10-14，见 CLAUDE.md 3.628）：
	//
	// 原先这里按 vuln-000007 自带的「白名单域名/路径/URL后缀」规则跳过检测。问题在于那批关键字是
	// **对 URL 路径做子串包含**判定（`ts`/`min`/`vue`/`iso`/`%` …），命中面极宽 ——
	// `/assets`、`/admin`、任何含百分号编码的中文路径都会命中，等于对**大部分目标整站关闭**
	// 敏感信息检测，并在任务日志里刷出成百上千条「命中白名单规则[白名单URL后缀],跳过检测」
	// （用户报障：基于 POC 的扫描被这些规则过滤掉就毫无意义）。
	//
	// 用户明确的口径：**这类 URL 过滤规则只作用于 URL 采集阶段**（爬虫爬到的 URL、被动流量里
	// 用户勾选的 URL —— 那两处分别由 GUI 勾选过滤与任务级 `filterTaskFlowsByScanFilter` 负责），
	// **不得在检测阶段静默跳过 POC**。即：只要这个 URL 进了本次扫描范围，敏感信息检测就照常做。
	//
	// 白名单判定函数本身保留（`sensitiveWhitelistHit`）：实时被动流量匹配仍在用
	// （scanVuln/passiveSensitive.go），那是另一条链路，本轮不动。
	// 排除与该域名404基线高度相似的响应
	if s.isNotFoundBody(resp.Body) {
		return
	}
	// 状态码闸门（2026-09-22）：只检测**成功响应**（2xx）。
	//
	// 为什么必须加：4xx/5xx 是错误页 —— 它们既不承载业务数据，又**天然含大量通用词**
	// （HTML 里的 `id`/`name`/`status`、Apache 的 `Server:` 头、`user` 字样等），
	// 是"敏感信息泄露"误报的最大来源。实测用户某任务 530 条该漏洞里 **493 条**落在
	// 4xx/5xx（404 最多，421 条被「身份证」规则的 `Name/id/status` 通用词命中）。
	// 状态码未知（0）时不拦截，宁可多报也不漏报。
	//
	// 此处**不打日志**（2026-10-14，用户明确："非成功响应不做敏感信息检测 不需要打印"）：
	// 该跳过属设计内的正常路径，一次扫描里绝大多数请求都会走到它；逐条打印只会把任务日志刷爆，
	// 并把真正需要排查的信息淹掉。
	if resp.StatusCode > 0 && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		return
	}
	// 完整原始响应（状态行+协议头+Body）：正则匹配（数据模式）仍在这上面做
	raw := buildRawResponseText(resp)
	// 关键字匹配的目标另算（去 HTML 标签 + 只保留 Content-Type 头），见 sensitiveKeywordTarget。
	// 只算一次；非 HTML 响应零开销。
	var kwTarget string
	kwTargetReady := false
	for _, rule := range s.opt.SpecialRules {
		if !ruleOpen(rule) {
			continue
		}
		// 白名单规则是过滤器，不参与命中（否则 URL 含 png/css 等就会误报）
		if isSensitiveWhitelistRule(rule) {
			continue
		}
		// URL 匹配闸门（2026-10-20，见文件头「URL 匹配闸门」）：location=urlPath 的规则
		// 在主动扫描里**一律不做判定**。请求 URL 是我们自己挑的目标 —— POC 模板本来就大量
		// 直接请求 /actuator、/swagger/、/graphiql 这类敏感接口，拿它去命中「敏感路径」规则
		// 必然成立，与响应里有没有泄露毫无关系（用户报障的最大误报源）。
		if sensitiveRuleUsesRequestURL(rule) {
			continue
		}
		target := raw
		if rule["match"] != "regular" {
			// keyword 规则：去标签后的可见正文（+ Content-Type 护栏），避免被 HTML 属性/响应头命中
			if !kwTargetReady {
				// 任务级页面编码（2026-10-11）：敏感信息规则里大量中文关键字，
				// GBK 等站点的响应必须先解码为 UTF-8 才能命中。
				kwTarget = sensitiveKeywordTargetWith(resp, s.charset())
				kwTargetReady = true
			}
			target = kwTarget
		}
		res := matchSpecialRule(rule, target)
		if !res.matched {
			// 被值级闸门挡掉的无意义值（回环/未指定 IP 等）：只留一条 debug，便于调误报时看"为什么没报"
			if len(res.skipped) > 0 {
				conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sensitive-10"}, "",
					req.URL, rule["describe"], res.skipped)
			}
			continue
		}
		// 目标自身 IP 闸门（2026-10-20，用户口径："甚至这个 IP 地址就是扫描的 IP 地址"）：
		// 命中的 IP 就是被扫描目标自己的 IP（对端 IP / URL 里的 IP 字面量）时不算泄露 ——
		// 需要目标上下文，故在调用方做（匹配函数保持纯函数，便于护栏测试）。
		if sensitiveKeywordsAllSelfIPs(res.keywords, s.sensitiveSelfIPs()) {
			conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sensitive-11"}, "",
				req.URL, rule["describe"], res.keywords)
			continue
		}
		// 反射型误报（2026-09-22）：**正则**命中的"数据"若在请求里也出现过，说明响应只是
		// 把我们发出去的内容原样回显（典型：`?host=127.0.0.1;id` 被 ping 页面回显 ⇒
		// 「Internal IP Address」规则命中）。真实泄露的数据不可能来自我们自己发的请求。
		// 只对 regular 生效：keyword 命中的是**字段名**（如 `pwd`），字段名出现在请求里
		// 并不代表响应里的数据是假的。
		if rule["match"] == "regular" && sensitiveHitReflectedFromRequest(req, res.keywords) {
			conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sensitive-08"}, "",
				req.URL, rule["describe"])
			continue
		}
		// 去重两级（2026-11-22）：
		//   1) 任务级"域名+规则描述"包级去重（privilegeDedupMark）——同一任务同一域名
		//      同一敏感规则只上报一条，跨 POC/流量包生效。治理"所有探测路径返回同一
		//      404/调试页"目标（metabase 单任务 5022 条）的洪流。
		//   2) Scanner 实例内"URL|规则描述"去重保留。
		key := req.URL + "|" + rule["describe"]
		if s.reportedSensitive == nil {
			s.reportedSensitive = make(map[string]bool)
		}
		if s.reportedSensitive[key] {
			continue
		}
		s.reportedSensitive[key] = true
		if !privilegeDedupMark(s.opt.TaskIde, s.baseHost, "sensitive", rule["describe"]) {
			continue
		}
		s.reportSensitiveInfo(req, resp, rule, target, res)
	}
}

// isSensitiveWhitelistRule 判断是否为"白名单"类规则：type 以"白名单"开头
// （白名单域名 / 白名单路径 / 白名单URL后缀）——这类规则只用于跳过检测，不产生命中。
func isSensitiveWhitelistRule(rule conf.SpecialRule) bool {
	return strings.HasPrefix(strings.TrimSpace(rule["type"]), "白名单")
}

// sensitiveRuleUsesRequestURL 判断规则的匹配位置是否为 URL（location=urlPath）。
//
// 这类规则（模板里的「敏感路径」：/actuator、/swagger/、/graphql…）**不参与主动检测**：
// 主动扫描的请求 URL 由扫描器决定（POC 模板按设计就请求这些敏感接口），拿它当证据是
// 同义反复。被动流量链路里也只对响应内容做匹配，故两条链路都不再按 URL 判定。
func sensitiveRuleUsesRequestURL(rule conf.SpecialRule) bool {
	return strings.EqualFold(strings.TrimSpace(rule["location"]), "urlPath")
}

// sensitiveWhitelistHit 白名单判定（唯一的实现）。
//
// **现在只有"实时被动流量敏感匹配"在用**（scanFun 的 ForTraffic 调
// scanVuln.LoadPassiveSensitiveMatcher）：主动 POC 扫描路径已不再套用这批规则
// （2026-10-14 用户口径：URL 过滤规则只作用于采集阶段，检测阶段不得静默跳过 POC，
// 见 checkSensitiveResponse 的注释与 CLAUDE.md 3.628）。
//
// 比对对象**按规则类型分开**（2026-09-20 修复，原先是"主机名+路径"拼接后统一子串比对）：
//   - 白名单域名：关键字是域名（.baidu.com）→ 只比对**主机名**（Hostname()，不含端口）；
//     **带前导点的关键字同时命中裸域**（`.baidu.com` 命中 `www.baidu.com` 与 `baidu.com`
//     ——纯子串比对会漏掉裸域，搜索引擎/常见站点的裸域请求就漏过滤了）；
//   - 白名单路径 / 白名单URL后缀：关键字是路径片段或扩展名（.css / png / zh-CN / % / 空白）
//     → 只比对**URL 路径**；路径**同时按原始（未解码）与解码两种形态比对**：规则里既有 `%`
//     （编码态）也有"空白字符"（解码态），只比一种必漏一种；
//   - 未知的"白名单*"子类型：保守退回"主机名+路径"拼接比对（保持历史行为）。
//   - **任一关键字包含即命中**（与命中规则的">=2 个关键字"阈值不同：白名单要尽量宽，
//     否则静态资源/搜索引擎页面的响应会被当成敏感信息泄露）。
//
// 为什么必须按类型分开（2026-09-20 真实缺陷）：白名单路径规则里有一条关键字是 `:`，语义是
// "URL 路径含冒号 = 编码垃圾路径"。而拼接比对把**主机名里的端口冒号**也喂了进去，
// 于是 `http://10.10.10.192:811/任意路径` 全部命中白名单 → 敏感信息检测对**带端口的
// 目标整站关闭**（实测该任务 6 个目标全部打印"命中白名单规则[白名单路径],跳过检测"）。
// 同类泄漏还有 IPv6 字面量（`http://[::1]:811/` 的 Hostname() 仍含冒号）——分开比对后一并消除。
//
// 同理刻意**不把 query 纳入比对**（尽管规则里出现了 `=`/`&` 这类关键字）：一旦带上查询串，
// 任何 `?id=1` 的动态页面都会被白名单跳过，会漏掉真正的泄露——漏报比噪声更不可接受。
func sensitiveWhitelistHit(rules []conf.SpecialRule, rawURL string) (conf.SpecialRule, bool) {
	host := ""
	hostTargets := []string{strings.ToLower(rawURL)}
	pathTargets := []string{strings.ToLower(rawURL)}
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		// Hostname() 而非 Host：端口是传输层信息、不属于路径（见函数头说明）
		host = strings.ToLower(u.Hostname())
		hostTargets = []string{host}
		// 原始编码态 + 解码态两种路径形态都要比（规则里 `%` 与"空白字符"分别只命中一种）
		pathTargets = []string{
			strings.ToLower(u.EscapedPath()),
			strings.ToLower(u.Path),
		}
	}

	for _, rule := range rules {
		if !isSensitiveWhitelistRule(rule) || !ruleOpen(rule) {
			continue
		}
		// 按子类型选择比对对象；未知子类型退回拼接（历史行为）
		typ := strings.TrimSpace(rule["type"])
		var targets []string
		isDomainRule := typ == "白名单域名"
		switch typ {
		case "白名单域名":
			targets = hostTargets
		case "白名单路径", "白名单URL后缀":
			targets = pathTargets
		default:
			targets = make([]string, 0, len(hostTargets)+len(pathTargets))
			for _, h := range hostTargets {
				for _, p := range pathTargets {
					targets = append(targets, h+p)
				}
			}
		}

		for _, kw := range splitSpecialKeywords(rule["keyword"]) {
			if kw == "" {
				continue
			}
			lower := strings.ToLower(kw)
			for _, target := range targets {
				if strings.Contains(target, lower) {
					return rule, true
				}
			}
			// 域名类关键字（以 . 开头）：裸域等价命中
			// **只对域名类规则生效**：路径类规则里也有以点开头的关键字（`.css`），
			// 若一并做裸域等价，主机名恰好是 `css` 时会被误跳过。
			if isDomainRule && host != "" && strings.HasPrefix(lower, ".") {
				bare := strings.TrimPrefix(lower, ".")
				if host == bare {
					return rule, true
				}
			}
		}
	}
	return nil, false
}

// ruleOpen 判断规则是否启用：isOpen 为 false/0/no 时停用
func ruleOpen(rule conf.SpecialRule) bool {
	open := strings.ToLower(strings.TrimSpace(rule["isOpen"]))
	if open == "" {
		return true // 未设置默认启用
	}
	return open != "false" && open != "0" && open != "no" && open != "n"
}

// sensitiveMatchResult 一条敏感信息规则的命中结果
type sensitiveMatchResult struct {
	matched  bool     // 是否命中
	keywords []string // 实际命中的关键字（keyword 模式）/ 正则命中的子串（regular 模式），GUI 高亮用
	ruleText string   // 实际匹配公式描述（describe + 匹配方式 + 关键字）
	// skipped 被**值级闸门**挡掉的命中值（2026-10-20）：回环/未指定地址等无意义值。
	// 保留下来只是为了让调用方（带任务上下文）能按需打一条 debug 日志，便于调误报时看"为什么没报"。
	skipped []string
}

// sensitiveRegexCache 已编译正则缓存（键 = 规则里的原始正则文本，值为编译结果，含 (?i) 前缀）
//
// 由来（2026-09-17）：敏感信息检测是**全局**的——每个请求响应都要跑一遍全部规则。
// 导入 106 条规则后其中 20 条是正则，而 matchSpecialRule 原先每次调用都 regexp.Compile：
// 小响应（几十~几 KB，实际最常见）里几乎全部开销都是重复编译。
// 实测（60 字节响应 / 106 条规则）：每次编译 388µs → 缓存后 93µs（**4.2×**）；
// 大响应（54KB）匹配本身占主导，缓存收益不明显（31.7ms → 30.9ms），但无任何副作用。
// 规则集在运行期基本不变（改规则会重载模板），故用无上限的 sync.Map 即可。
var sensitiveRegexCache sync.Map

// compileSensitiveRegex 编译（并缓存）敏感信息规则用的正则；编译失败返回 nil（同时缓存失败结果，
// 避免每个响应都重复尝试同一个坏正则），调用方按"跳过该正则"处理。
func compileSensitiveRegex(pattern string) *regexp.Regexp {
	if v, ok := sensitiveRegexCache.Load(pattern); ok {
		re, _ := v.(*regexp.Regexp)
		return re
	}
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		re = nil
	}
	sensitiveRegexCache.Store(pattern, re)
	if re == nil {
		// 规则里的正则编译不过 = 该条规则永远不命中，必须留痕（否则只能靠人肉发现）
		TaskWarnSensitiveRegex(pattern, err)
	}
	return re
}

// TaskWarnSensitiveRegex 正则编译失败告警（独立函数便于测试替换/观察；只在缓存未命中时触发一次）
var TaskWarnSensitiveRegex = func(pattern string, err error) {
	// 这里不依赖 Scanner/TaskIde（编译缓存是包级、可能先于任务创建），故用系统级日志
	conf.LogWarn(conf.LogOption{TargetUUID: "", LangKey: "scan.sensitive-07"}, "", pattern, err)
}

// matchSpecialRule 判断目标内容是否命中专项规则（读取规则中的 match/keyword 键），并返回命中详情
//   - match=regular：任意一个正则（keyword 键按换行分隔）命中即匹配，命中的正则子串作为高亮关键字；
//   - match=keyword：关键字命中 >=2 个即匹配（仅1个关键字时命中即匹配），实际命中的关键字作为高亮关键字。
//
// exclude（可选，2026-09-17 新增）：对 **regular 模式命中的子串**做排除，
// 换行分隔多个排除正则，命中任一即忽略本次命中（继续尝试下一个 keyword 正则）。
// 由来：导入的敏感信息规则里"邮箱"那条用了负向前瞻 `(?!js|css|png…)` 来排除扩展名，
// 而 Go 的 regexp 是 RE2（**不支持前瞻/后顾/反向引用**），该正则直接编译失败 →
// 整条规则静默失效。改为"宽匹配 + exclude 排除"后语义等价且 RE2 可编译。
// 注：keyword 模式不做 exclude（多关键字阈值语义下"排除某个词"没有明确含义）。
func matchSpecialRule(rule conf.SpecialRule, target string) sensitiveMatchResult {
	res := sensitiveMatchResult{ruleText: buildSensitiveRuleText(rule)}
	keywords := splitSpecialKeywords(rule["keyword"])
	if len(keywords) == 0 {
		return res
	}
	if rule["match"] == "regular" {
		excludes := splitSpecialKeywords(rule["exclude"])
		for _, pattern := range keywords {
			re := compileSensitiveRegex(pattern)
			if re == nil {
				continue
			}
			found := false
			// 逐个**出现位置**判定（2026-10-20）：原来只看第一个匹配位置，一旦它被 exclude 排除
			// 或属无意义值（如回环 IP），整条规则就白判了 —— 同一条正则往往还有别的有效出现位置。
			for _, loc := range re.FindAllStringIndex(target, -1) {
				hit := target[loc[0]:loc[1]]
				// 命中但落在排除形态（如 x@y.png）→ 试下一个出现位置
				if matchedExclude(excludes, hit) {
					continue
				}
				// 无意义值闸门（2026-10-20，用户报障"IP 泄露里很多是 127.0.0.1"）：
				// 回环/未指定地址不构成泄露。目标自身 IP 的判定需要目标上下文，在调用方做
				// （见 checkSensitiveResponse 的 sensitiveKeywordsAllSelfIPs）。
				if sensitiveHitIsMeaninglessIP(hit) {
					res.skipped = append(res.skipped, hit)
					continue
				}
				// 占位邮箱闸门（2026-11-21，用户实测误报：Apache mod_info 的 server-info
				// 默认页里 ServerAdmin admin@example.com 被邮箱规则命中）。RFC 2606 保留域
				// 与常见占位邮箱不是真实人员邮箱，不构成"邮箱泄露"。
				if sensitiveHitIsPlaceholderEmail(hit) {
					res.skipped = append(res.skipped, hit)
					continue
				}
				found = true
				if hit != "" {
					res.keywords = append(res.keywords, hit)
				}
				break
			}
			if found {
				res.matched = true
				break // 一个正则命中即匹配
			}
		}
		return res
	}
	// keyword 匹配
	lower := strings.ToLower(target)
	matched := 0
	// requireValue 闸门（2026-10-20，用户报障"很多只命中一个 password / 账号 / 密码 这类**字段名**，
	// 实际并没有真实的账号密码信息"）：规则声明 `requireValue: 'true'` 时，关键字必须**带着取值**出现
	// （`password: abc123` / `"password":"abc123"` / `password=abc123`）才算命中，取值还不能是占位符。
	// 为什么做成规则属性而不是写死：哪些规则该开闸门由**规则**（用户可编辑）决定，
	// 以后调误报不必再改扫描节点代码 —— 与用户"规则在专项漏洞里、要能自己优化"的诉求一致。
	requireValue := strings.EqualFold(strings.TrimSpace(rule["requireValue"]), "true")
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		if requireValue {
			if !sensitiveKeywordHasValue(target, kw) {
				continue
			}
		} else if !strings.Contains(lower, strings.ToLower(kw)) {
			continue
		}
		matched++
		res.keywords = append(res.keywords, kw)
	}
	if len(keywords) == 1 {
		res.matched = matched >= 1
	} else {
		res.matched = matched >= 2
	}
	return res
}

// ── 值级闸门（2026-10-20，见 CLAUDE.md 3.694）─────────────────────────────────
//
// 两个闸门都作用于**命中的值**而不是规则本身，因此对内置规则与用户自建规则同时生效：
//  1. sensitiveKeywordHasValue —— 关键字必须带着"取值形状"，把"只出现字段名"的命中挡掉；
//  2. sensitiveHitIsMeaninglessValue —— 命中的 IP 若是回环/未指定/目标自身 IP，不算泄露。

// sensitivePlaceholderValues 明显是占位符/类型名而不是真实取值的字符串（小写比较）。
// 刻意**不**收录 `123456` / `admin` / `test` 这类弱口令弱账号 —— 那正是要报的。
var sensitivePlaceholderValues = map[string]bool{
	"null": true, "nil": true, "none": true, "undefined": true, "empty": true,
	"true": true, "false": true, "n/a": true, "na": true, "unknown": true,
	// 取值就是字段名本身（`password: password`）
	"password": true, "passwd": true, "pwd": true,
	"string": true, "int": true, "int64": true, "bool": true, "object": true, "array": true,
	"username": true, "user": true, "account": true, "email": true, "phone": true, "name": true,
}

// sensitivePlaceholderValue 取值是否属"占位符/无意义"：太短、占位符词表、模板变量，
// 或全由占位字符组成（`****` / `xxxx` / `----` / `000`）。
func sensitivePlaceholderValue(v string) bool {
	v = strings.TrimSpace(v)
	if len([]rune(v)) < 3 {
		return true
	}
	if sensitivePlaceholderValues[strings.ToLower(v)] {
		return true
	}
	if strings.HasPrefix(v, "{{") || strings.HasPrefix(v, "${") || strings.HasPrefix(v, "<%") || strings.HasPrefix(v, "%{") {
		return true
	}
	for _, r := range v {
		switch r {
		case '*', 'x', 'X', '-', '_', '.', '#', '?', '0':
		default:
			return false
		}
	}
	return true
}

// sensitiveValueAfterKeyword 从"关键字之后的原文"里取出紧邻的取值（`password: abc` 的 `abc`）。
//
// 支持的分隔形态（其余一律视为"没有取值"）：`password: abc`（JSON/YAML/properties）、
// `"password": "abc"`、`password=abc`（query/ini）、`password => abc`（PHP var_dump）。
// 刻意**不**支持"关键字后直接跟值"（无分隔符）：那会把正文里 `password` 后随便跟一个词都判成泄露，
// 正是本次要消除的误报来源。
func sensitiveValueAfterKeyword(rest string) (string, bool) {
	s := strings.TrimLeft(rest, " \t\r\n\"'")
	if s == "" {
		return "", false
	}
	switch {
	case strings.HasPrefix(s, "=>"):
		s = s[2:]
	case strings.HasPrefix(s, ":"), strings.HasPrefix(s, "="):
		s = s[1:]
	default:
		return "", false
	}
	s = strings.TrimLeft(s, " \t\r\n\"'")
	end := 0
	for end < len(s) {
		switch s[end] {
		case ' ', '\t', '\r', '\n', '"', '\'', ',', ';', '&', '<', '>', '}', ']', ')', '(':
			goto done
		}
		end++
	}
done:
	if end == 0 {
		return "", false
	}
	return s[:end], true
}

// sensitiveKeywordHasValue 判断某关键字是否**带着真实取值**出现过（requireValue 闸门的实现）：
// 逐次扫描它的所有出现位置，任意一处满足"分隔符 + 非占位符取值"即通过。
func sensitiveKeywordHasValue(target, kw string) bool {
	lower := strings.ToLower(target)
	lkw := strings.ToLower(strings.TrimSpace(kw))
	if lkw == "" {
		return false
	}
	from := 0
	for from < len(lower) {
		i := strings.Index(lower[from:], lkw)
		if i < 0 {
			return false
		}
		i += from
		after := i + len(lkw)
		// 关键字必须是"词的开头"（前一个字符不是字母/数字/下划线）：避免 `mypassword` 命中 `password`
		if i > 0 {
			if c := lower[i-1]; (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
				from = after
				continue
			}
		}
		if sensitiveKeywordIsCodeDeclaration(lower, i) {
			from = after
			continue
		}
		v, ok := sensitiveValueAfterKeyword(lower[after:])
		if ok && !sensitivePlaceholderValue(v) && !sensitiveValueIsCode(v) {
			return true
		}
		from = after
	}
	return false
}

// sensitiveKeywordIsCodeDeclaration 关键字前面紧挨 JS 变量声明符（const/var/let）时，这是**代码**而不是
// 键值对（登录页常见 `const password = document.getElementById('login-password').value;`，
// t-37d08cac 实测被 requireValue 规则判成"账号密码泄露"）。
func sensitiveKeywordIsCodeDeclaration(lower string, kwIdx int) bool {
	head := lower[max(0, kwIdx-6):kwIdx]
	for _, decl := range []string{"const ", "var ", "let "} {
		if strings.HasSuffix(head, decl) {
			return true
		}
	}
	return false
}

// sensitiveCodeValuePrefixes 取值若是 DOM/JS 访问表达式的开头，说明是代码而非凭据。
var sensitiveCodeValuePrefixes = []string{
	"document.", "window.", "this.", "event.", "e.target", "jquery.", "$(", "$.", "ref.", "form.", "event",
}

func sensitiveValueIsCode(v string) bool {
	lv := strings.ToLower(strings.TrimSpace(v))
	for _, p := range sensitiveCodeValuePrefixes {
		if strings.HasPrefix(lv, p) {
			return true
		}
	}
	return false
}

// sensitiveIPv4Re 从命中文本里抽出 IPv4（规则正则常带前后缀，如 `[^0-9](192\.168\.1\.1)`）
var sensitiveIPv4Re = regexp.MustCompile(`\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}`)

// sensitiveSelfIPs 目标自身 IP 集合：被动流量的对端 IP + URL 主机（当它是 IP 字面量）。
//
// 用途：命中值与目标自身 IP 相同时不算"泄露"（用户口径：这个 IP 就是被扫描的 IP）。
func (s *Scanner) sensitiveSelfIPs() map[string]bool {
	self := make(map[string]bool, 2)
	if s.opt.Flow != nil {
		if ip := strings.TrimSpace(s.opt.Flow.RemoteIp); ip != "" {
			self[ip] = true
		}
	}
	host := strings.TrimSpace(s.baseHost)
	if host != "" {
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if net.ParseIP(host) != nil {
			self[host] = true
		}
	}
	return self
}

// sensitiveHitIsMeaninglessIP 命中值里若含"无意义 IP"（回环/未指定/广播/本网络地址），该次命中判为无效。
//
// 用户口径（2026-10-20）："检测出来的 IP 地址泄露很多是 127.0.0.1 这种无意义的 IP"——
// 这类地址任何站点都可能打印（本机调试配置、容器内 127.0.0.1、默认配置模板…），不构成泄露。
// 只对"命中值里确实含 IPv4"的情况生效，其它值一律放行（不做通用值过滤）。
func sensitiveHitIsMeaninglessIP(hit string) bool {
	ips := sensitiveIPv4Re.FindAllString(hit, -1)
	if len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if isMeaninglessIPv4(ip) {
			return true
		}
	}
	return false
}

// sensitiveHitIsPlaceholderEmail 占位邮箱闸门（2026-11-21，用户实测误报）：
// Apache mod_info 的 server-info 默认页里 ServerAdmin admin@example.com 被邮箱规则命中。
// RFC 2606 保留域与常见占位邮箱是文档/默认配置里的示例值，不是真实人员邮箱，
// 不构成"邮箱泄露"。只对"命中值是邮箱形态"（含 @）的情况生效，其它值一律放行。
func sensitiveHitIsPlaceholderEmail(hit string) bool {
	h := strings.ToLower(strings.TrimSpace(hit))
	at := strings.LastIndexByte(h, '@')
	if at < 0 {
		return false
	}
	switch h[at+1:] {
	case "example.com", "example.org", "example.net", "example.edu", "example.cn",
		"localhost", "test.com", "test.org", "test.cn", "test.local",
		"domain.com", "yourdomain.com", "yourcompany.com", "sample.com",
		"foo.com", "bar.com", "baz.com", "mail.com", "email.com":
		return true
	}
	return false
}

// sensitiveKeywordsAllSelfIPs 判断某次命中的**全部**命中值是否都是"目标自身 IP"
// （用户口径：这个 IP 就是被扫描的 IP，不算泄露）。
//
// 语义取"全部"：一条规则若同时命中了目标自身 IP 与别的 IP，仍应上报（真的有别的 IP 泄露）。
func sensitiveKeywordsAllSelfIPs(keywords []string, selfIPs map[string]bool) bool {
	if len(selfIPs) == 0 || len(keywords) == 0 {
		return false
	}
	seen := false
	for _, kw := range keywords {
		ips := sensitiveIPv4Re.FindAllString(kw, -1)
		if len(ips) == 0 {
			return false // 命中值不是 IP（例如同一规则里还命中了别的形态）→ 不当作"自身 IP"
		}
		for _, ip := range ips {
			if !selfIPs[ip] {
				return false
			}
			seen = true
		}
	}
	return seen
}

// isMeaninglessIPv4 回环 / 未指定 / 广播 / 本网络地址（0.x.x.x）
func isMeaninglessIPv4(ip string) bool {
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	if p.IsLoopback() || p.IsUnspecified() {
		return true
	}
	if ip == "255.255.255.255" {
		return true
	}
	return strings.HasPrefix(ip, "0.")
}

// matchedExclude 判断命中子串是否落在排除列表里（排除项按正则编译，编译失败则退化为子串包含）
func matchedExclude(excludes []string, hit string) bool {
	if len(excludes) == 0 || hit == "" {
		return false
	}
	for _, e := range excludes {
		if e == "" {
			continue
		}
		if re := compileSensitiveRegex(e); re != nil {
			if re.MatchString(hit) {
				return true
			}
			continue
		}
		if strings.Contains(strings.ToLower(hit), strings.ToLower(e)) {
			return true
		}
	}
	return false
}

// buildSensitiveRuleText 构造规则描述文本（describe + 匹配方式 + 关键字），供 GUI 展示实际匹配公式
func buildSensitiveRuleText(rule conf.SpecialRule) string {
	describe := strings.TrimSpace(rule["describe"])
	if describe == "" {
		describe = "敏感信息"
	}
	match := rule["match"]
	if match == "" {
		match = "keyword"
	}
	keyword := strings.ReplaceAll(strings.TrimSpace(rule["keyword"]), "\n", " / ")
	text := describe + " | 匹配方式=" + match + " | 关键字=" + keyword
	if ex := strings.TrimSpace(rule["exclude"]); ex != "" {
		text += " | 排除=" + strings.ReplaceAll(ex, "\n", " / ")
	}
	return text
}

// sensitiveWindow 提取包含全部命中关键字的原始文本片段（命中内容前后各 margin 字符，默认 200）
func sensitiveWindow(target string, keywords []string, margin int) string {
	if margin <= 0 {
		margin = 200
	}
	start, end := -1, -1
	lower := strings.ToLower(target)
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		idx := strings.Index(lower, strings.ToLower(kw))
		if idx < 0 {
			continue
		}
		ks, ke := idx, idx+len(kw)
		if start < 0 || ks < start {
			start = ks
		}
		if ke > end {
			end = ke
		}
	}
	if start < 0 {
		return ""
	}
	s := start - margin
	if s < 0 {
		s = 0
	}
	e := end + margin
	if e > len(target) {
		e = len(target)
	}
	return target[s:e]
}

// splitSpecialKeywords 将规则中 keyword 字段的值按换行拆分为关键字/正则列表
// 值中的 \n 表示换行（多个关键字），支持 0x 十六进制字节（已由前端编码为 \n 分隔文本）。
//
// 2026-09-17：**纯空白行按原样保留为一个关键字**（如单个空格）——导入 vuln-000007 的规则里
// 有一类"路径里含空白字符就跳过"的白名单关键字，若沿用 TrimSpace
// 丢弃空行，该关键字会静默消失；其余行仍做 TrimSpace（历史规则常用行尾空格分隔，不能改变其语义）。
func splitSpecialKeywords(val string) []string {
	if strings.TrimSpace(val) == "" && !strings.Contains(val, "\n") {
		return nil
	}
	// 值中的字面 "\n"（两个字符）在存储时已经是真实换行，直接按换行拆分
	lines := strings.Split(val, "\n")
	var out []string
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		if strings.TrimSpace(line) == "" {
			// 纯空白行：保留原文（白名单里的"空白字符"关键字）
			out = append(out, line)
			continue
		}
		out = append(out, strings.TrimSpace(line))
	}
	return out
}

// reportSensitiveInfo 上报一条"敏感信息泄露"漏洞（vuln-000007）到控制器
// 记录前置漏洞 Ide：该敏感信息是在扫描哪个 POC 时顺带发现的。
func (s *Scanner) reportSensitiveInfo(req *T.HttpRequest, resp *T.HttpResponse, rule conf.SpecialRule, target string, res sensitiveMatchResult) {
	vulnForm := s.opt.SensitiveVulnForm
	if vulnForm == nil || s.opt.Flow == nil {
		return
	}

	// 用本次请求/响应构建单一证明快照
	snap := RequestResponseSnapshot{
		RequestMethod:  req.Method,
		RequestURL:     req.URL,
		RequestHeaders: req.Headers,
		RequestBody:    req.PostData,
		Cookie:         req.Cookie,
		Response:       resp,
		ReqAt:          time.Now().UnixMilli(),
	}
	detail := s.buildDetailForSnapshots(vulnForm, s.opt.Flow, []RequestResponseSnapshot{snap})
	if detail == nil {
		return
	}
	// 记录前置漏洞 Ide（当前正在扫描的 POC，用于漏洞复测：先跑前置 POC 再检测敏感信息）
	if s.opt.VulnForm != nil {
		detail.PreVulnIde = s.opt.VulnForm.VulnIde
	}
	// 补充敏感信息详情
	describe := rule["describe"]
	if describe == "" {
		describe = "敏感信息"
	}
	detail.IssueDescription = "检测到敏感信息泄露【" + describe + "】，匹配方式[" + rule["match"] +
		"]，位置[" + rule["location"] + "]。\n" + vulnForm.Description
	// 敏感信息高亮数据（GUI 纯文本查看器按关键字高亮）：
	// 原始文本片段 = 命中内容前后各 200 字符；高亮关键字 = 实际命中的关键字/正则子串；匹配公式 = 规则描述
	detail.SensitiveKeywords = res.keywords
	detail.SensitiveMatchRule = res.ruleText
	detail.SensitiveText = sensitiveWindow(target, res.keywords, 200)

	//2026-09-25：任务级 404 基线误报闸门——响应页与任务基线相似度超阈值 ⇒ 判定误报不上报
	if sim, hasBaseline, suppress := suppressByTaskBaselines(s.opt.TaskIde, s.baseHost, resp.Body); hasBaseline && suppress {
		//漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-03"}, "",
			detail.VulnName, sim, fpBaselineSimilarity, req.URL)
		return
	}

	// 发送到控制器
	err := conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	if err != nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sensitive-04"}, "",
			req.URL, describe, err)
		return
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sensitive-05"}, "",
		req.URL, describe)
}

// sensitiveHitReflectedFromRequest 判断正则命中的文本是否只是"响应回显了请求里的内容"。
//
// 背景（2026-09-22 实测）：`/ping.php?host=127.0.0.1;id` 的响应把 host 参数原样回显，
// 于是「Internal IP Address」正则命中 `127.0.0.1` 并报"敏感信息泄露"——**命中词来自我们
// 自己发出去的请求**，不是泄露。这类"反射型误报"对 regular 规则普遍存在。
//
// 判定：把命中文本去掉两侧的边界符号（正则常把前导引号/斜杠一起吃掉）后，
// 若它是请求 URL 或请求正文的**子串**，即视为回显。
func sensitiveHitReflectedFromRequest(req *T.HttpRequest, hits []string) bool {
	if req == nil || len(hits) == 0 {
		return false
	}
	haystack := req.URL + "\n" + string(req.PostData)
	for _, h := range hits {
		// 去掉正则匹配到的边界字符（引号/斜杠/反斜杠/空白），保留数据本体
		core := strings.Trim(h, "\"'/\\ \t\r\n")
		if len(core) < 4 { // 太短（如 "1"）容易误判为"请求里也有"
			continue
		}
		if strings.Contains(haystack, core) {
			return true
		}
	}
	return false
}

// sensitiveKeywordTarget 关键字匹配的目标文本（2026-09-22 新增）。
//
// 组成 = `Content-Type: <值>` + **去掉 HTML 标签与注释后的正文**。
//
// 为什么这么设计（用户 2026-09-22 提出"涉及用户名/id 这些是不是要先对网页的 html 标签去除"，
// 实测证据完全支持）：
//  1. 通用词 `id`/`name`/`status`/`class` **几乎必然**出现在任何网页的**标签与属性**里
//     —— 实测命中点：`<meta name="apple-mobile-web-app-status-bar-style">`；
//  2. **响应头里也有**：`Server: ... mod_fcgid ...` 中的 `id`（`mod_fcgid`）被 `id` 关键字命中。
//
// 而 keyword 规则的判定是"任意 2 个关键字命中即算"，于是普通页面上**全部误报**
// （实测某任务 530 条"敏感信息泄露"里 449 条被 `Name`+`id`/`status` 命中）。
//
// 所以只保留 **Content-Type** 头：全库 105 个关键字里，只有它被当作"仅 JSON 响应"的护栏
// （如 `name / sfzh / Content-Type: application/json`，HTML 页面因 Content-Type 不符而只命中 1 个）。
//
// **刻意保留 `<script>`/`<style>` 的正文**：真实泄露（apiKey/secret 等）常写在脚本里，
// 连内容一起删会漏报；标签本身已删，`var id=` 这类赋值仍可能命中，那属于**规则收紧**的范畴
// （本轮已同步收紧几条通用词过多的规则）。
func sensitiveKeywordTarget(resp *T.HttpResponse) string {
	return sensitiveKeywordTargetWith(resp, nil)
}

// sensitiveKeywordTargetWith 同 sensitiveKeywordTarget，但按**任务站点编码**把响应体
// 解码成 UTF-8 再做关键字匹配（cs 为 nil 时退化为"UTF-8 视角"，与旧行为一致）。
//
// 保留无 charset 的旧入口是为了单测（sensitiveFpTuning_test.go 直接构造响应断言规则命中），
// 它们的语义就是"响应字符串本身"，不该被任务编码影响。
func sensitiveKeywordTargetWith(resp *T.HttpResponse, cs *taskcharset.Set) string {
	if resp == nil {
		return ""
	}
	ct := ""
	for k, v := range resp.HeadersMap {
		if strings.EqualFold(k, "Content-Type") {
			ct = v
			break
		}
	}
	body := string(resp.Body)
	if cs != nil {
		body = cs.DecodeDetect(ct, resp.Body)
	}
	return "Content-Type: " + ct + "\n" + stripHTMLTags(body)
}

// stripHTMLTags 去掉 HTML 标签与注释，保留标签之间的文本（含 script/style 的正文）。
// 非 HTML（不含 `<`）时原样返回，零开销。
func stripHTMLTags(s string) string {
	if s == "" || !strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] != '<' {
			b.WriteByte(s[i])
			i++
			continue
		}
		// HTML 注释：整段丢弃
		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i:], "-->")
			if end < 0 {
				break
			}
			i += end + 3
			continue
		}
		// 标签：丢弃到 '>'（含属性，属性名正是误报来源）
		end := strings.IndexByte(s[i:], '>')
		if end < 0 {
			break // 未闭合的 '<'：其余内容无法可靠判定为文本，保守丢弃
		}
		i += end + 1
		b.WriteByte(' ') // 用空格分隔，避免相邻文本粘连成新词
	}
	return b.String()
}
