package aiAgent

// audit_sca.go —— 代码审计·依赖成分分析（SCA）与审计流程的桥接（2026-09-14）
//
// 职责：把审计包目录里的依赖清单交给 codeaudit/sca 做「清单 → 精确版本 → OSV 漏洞库」分析，
// 产出与规则命中同构的 conf.AiAuditFinding，随其余审计发现一起回传控制器落 ca_finding。
//
// 为什么需要它：源码 SAST（AST/数据流）只能看"代码自己写得安不安全"，
// 看不出"引用的第三方组件某版本存在已知 CVE"——后者要靠依赖清单 + 漏洞库比对。
//
// 设计取舍：
//   - 只报**精确版本命中漏洞库**的结果，不做版本区间推断（区间推断是误报重灾区）；
//   - 联网失败/超时不产出任何发现（宁可不报，不能凭猜测报），原因写入日志与统计；
//   - 与规则命中共用 Confidence/Status/Poc* 通道：依赖漏洞同样可由 AI 二次验证、
//     甚至在自动构建 POC 环节做真实请求验证（仅当该 CVE 能映射到 Web 可达组件时才有意义）。

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/AiAgent/aiAgent/codeaudit/sca"
	conf "github.com/AiAgent/confType"
)

const (
	// scaRuleIdePrefix SCA 发现的规则号前缀（便于 GUI/落库按前缀识别"依赖漏洞"来源）
	scaRuleIdePrefix = "audit-rule-sca-"
	// scaRuleIdeRangePrefix **区间推导**候选的前缀（2026-09-14）：比 scaRuleIdePrefix 更长，
	// 便于下游区分"精确版本命中"与"区间下界推断"（后者降置信、不参与自动构建 POC）。
	scaRuleIdeRangePrefix = "audit-rule-sca-range-"
	// scaConfidenceMatched 版本精确命中漏洞库 → 高置信（不依赖数据流推断）
	scaConfidenceMatched = 95
	// scaConfidenceUnrated 漏洞库未给评级时仍报，但置信度略降并注明
	scaConfidenceUnrated = 80
	// scaConfidenceRangeDerived 区间推导候选（无锁文件，版本取区间下界）→ 低置信。
	// 语义上只能说明"声明范围内存在受影响版本"，实际安装版本可能已修复 →
	// 必须显著低于精确命中（95/80），让人工优先级排序把它排到后面。
	scaConfidenceRangeDerived = 45
	// scaDefaultMaxComponents 组件上限默认值（超大仓库兜底）
	scaDefaultMaxComponents = 500
	// scaDefaultTimeoutSec 整体时间预算默认秒数
	scaDefaultTimeoutSec = 20
)

// effectiveScaMaxComponents 组件上限语义：>0 取该值；<=0 取默认 500
func effectiveScaMaxComponents(v int) int {
	if v > 0 {
		return v
	}
	return scaDefaultMaxComponents
}

// effectiveScaTimeoutSec 超时语义：>0 取该值；<=0 取默认 20s
func effectiveScaTimeoutSec(v int) int {
	if v > 0 {
		return v
	}
	return scaDefaultTimeoutSec
}

// scaCachePath 返回漏洞详情缓存路径（运行目录下 AiConfig/sca_cache.json）。
// 提成变量便于单测替换为临时目录——否则测试会把缓存写进包目录。
var scaCachePath = func() string { return conf.GetDIr() + "AiConfig/sca_cache.json" }

// scaTaskRequested 任务级「SCA 组件漏洞扫描」请求判定（2026-10-25）。
// 任务 AiSettings.ScaEnabled 三态指针：true=任务显式请求 SCA；nil（老任务）/false=否。
// 只用于 runAuditScan/Manager 的「仅 SCA 扫描」执行条件；粗筛内的 SCA 挂钩由
// scaFindingsForSession 自行判定（含任务级关闭与全局总闸两层）。
func scaTaskRequested(task conf.AiPentestTask) bool {
	return task.ScaEnabled != nil && *task.ScaEnabled
}

// scaOnlyScan 仅 SCA 扫描（2026-10-25）：任务只勾「SCA 组件漏洞扫描」不勾「代码审计粗筛」
// （AuditEnabled=false 且 ScaEnabled=true）时 runAuditScan 的入口——不跑源码规则匹配与
// AST 数据流，只做「依赖清单 → 漏洞库比对」，产出与粗筛同构的 conf.AiAuditFinding。
func scaOnlyScan(s *Session) []conf.AiAuditFinding {
	fid := 0
	s.LogInfo(conf.LogOption{LangKey: "ai.AuditSca-06"}, "", s.Task.SessionId, len(s.Task.AuditPackageDirs))
	findings := scaFindingsForSession(s, &fid)
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].RiskLevel > findings[j].RiskLevel })
	return findings
}

// scaFindingsForSession 执行 SCA 并转换为审计发现；未开启/无审计包/联网失败时返回 nil。
// fid 与规则命中共用同一自增序号，保证发现 Id（f-0001…）全局唯一有序。
func scaFindingsForSession(s *Session, fid *int) []conf.AiAuditFinding {
	cfg := s.currentConfig()
	// 任务级开关（2026-10-25）：任务显式关闭（AiSettings.ScaEnabled=false）时不做依赖分析，
	// 粗筛开着也只跑源码规则匹配。nil（老任务缺省）/true 不在此拦截，统一受下方全局总闸约束。
	if s.Task.ScaEnabled != nil && !*s.Task.ScaEnabled {
		conf.TaskInfo(s.Task.TaskIde, conf.LogOption{LangKey: "ai.AuditSca-05"}, "")
		return nil
	}
	if !cfg.Agent.AuditScaEnabled {
		// 可观测性（2026-10-24 真机联调）：此前静默跳过，用户"为什么没扫出依赖漏洞"无从判断
		// ——事件流里明确写出跳过原因（真机实测：AiAgent 侧配置从未同步，开关恒为 false）
		conf.TaskInfo(s.Task.TaskIde, conf.LogOption{LangKey: "ai.AuditSca-03"}, "")
		return nil
	}
	if len(s.Task.AuditPackageDirs) == 0 {
		conf.TaskInfo(s.Task.TaskIde, conf.LogOption{LangKey: "ai.AuditSca-04"}, "")
		return nil
	}
	opt := sca.Options{
		MaxComponents: effectiveScaMaxComponents(cfg.Agent.AuditScaMaxComponents),
		Timeout:       time.Duration(effectiveScaTimeoutSec(cfg.Agent.AuditScaTimeoutSec)) * time.Second,
		ApiBase:       cfg.Agent.AuditScaApiBase,
		CachePath:     scaCachePath(),
		ProxyURL:      cfg.Provider.ProxyUrl, // 与 LLM 同一出网代理（内网/国内环境常需）
		Logf:          func(format string, args ...any) { s.Logf(format, args...) },
	}
	// 离线库开关（2026-10-24）：打开后漏洞查询先经控制器查 CtlConfig/sca 离线库，
	// 未命中组件仍在线兜底——内网部署（本机无法直连 OSV）也能产出依赖漏洞发现。
	if cfg.Agent.AuditScaOfflineCache {
		opt.Resolver = newScaOfflineResolver()
	}
	findings, st := sca.Scan(context.Background(), s.Task.AuditPackageDirs, opt)
	groups := groupScaFindings(findings)
	// 日志里的"发现"按**组件结果数**统计（用户看到的就是这个数）；原始组件×漏洞条数
	// 只留在 st.Findings 供排查，不再直接展示，避免"日志 2 条、结果 1 条"的误解。
	logScaStats(s.Task.TaskIde, st, len(groups))
	if len(groups) == 0 {
		return nil
	}
	out := make([]conf.AiAuditFinding, 0, len(groups))
	for _, g := range groups {
		*fid++
		out = append(out, scaGroupToConf(g, fmt.Sprintf("f-%04d", *fid)))
	}
	return out
}

// logScaStats 输出 SCA 统计（含"为什么没有依赖发现"的一眼可读原因）。
// 带 taskIde 以便落任务日志（该函数在 scaFindingsForSession 之外，拿不到 Session）。
func logScaStats(taskIde string, st sca.Stats, resultCount int) {
	conf.TaskInfo(taskIde, conf.LogOption{LangKey: "ai.AuditSca-01"}, "",
		st.Manifests, st.Components, st.Filtered, st.WithVulns, st.Vulns, resultCount)
	if st.RangeDerived > 0 || st.RangeAbsorbed > 0 {
		conf.TaskInfo(taskIde, conf.LogOption{LangKey: "ai.AuditSca-02"}, "", st.RangeDerived, st.RangeAbsorbed)
	}
	if st.Err != "" {
		// 这里不取语言键：%s 是底层错误原文，属"数据"而非文案
		conf.TaskError(taskIde, conf.LogOption{}, "[SCA] %s", st.Err)
	}
}

// scaComponentGroup 同一组件（生态+包名+版本）的全部依赖漏洞。
// 用户要求（2026-10-29）：同一组件的多个 CVE 合成**一条**扫描结果，并给出组件级推荐版本。
type scaComponentGroup struct {
	Component       sca.Component
	Findings        []sca.Finding // 已按风险降序、漏洞号升序排序
	Risk            int           // 组内最高等级
	Confidence      int           // 组内最低置信度（有区间推断则 45）
	MaxFixed        string        // 全部 CVE fixed 版本中的最大值
	MaxLastAffected string        // 全部 CVE last_affected 中的最大值（无 fixed 时用）
	RecommendOp     string        // 推荐版本运算符：≥（有 fixed）/>（只有 last_affected）
	RecommendVer    string        // 推荐版本
	AllFixed        bool          // 是否每个 CVE 都给出了 fixed 版本
	AllKnown        bool          // 是否每个 CVE 都至少给出 fixed 或 last_affected
	Cwe             string        // 最高风险 CVE 的首个 CWE
}

// groupScaFindings 按组件聚合并计算推荐版本。
// 组件身份用 Component.Key()（含 version 与 rangeDerived），同一组件不同版本分开；
// 推荐版本取该组件全部 CVE 的 fixed 最大值（多区间取 MaxFixed），即"高于所有受影响区间上界"。
func groupScaFindings(findings []sca.Finding) []scaComponentGroup {
	byKey := make(map[string]*scaComponentGroup, len(findings))
	order := make([]string, 0, len(findings))
	for _, fd := range findings {
		key := fd.Component.Key()
		g := byKey[key]
		if g == nil {
			g = &scaComponentGroup{
				Component:  fd.Component,
				Confidence: scaConfidenceMatched,
				AllFixed:   true,
				AllKnown:   true,
			}
			byKey[key] = g
			order = append(order, key)
		}
		g.Findings = append(g.Findings, fd)
		if rank, _ := fd.Severity.Rank(); rank > g.Risk {
			g.Risk = rank
		}
		if _, rated := fd.Severity.Rank(); !rated && g.Confidence > scaConfidenceUnrated {
			g.Confidence = scaConfidenceUnrated
		}
		if fd.Component.RangeDerived {
			g.Confidence = scaConfidenceRangeDerived // 区间推断整体降置信
		}
		fixed := strings.TrimSpace(fd.MaxFixed)
		if fixed == "" {
			fixed = strings.TrimSpace(fd.Fixed)
		}
		last := strings.TrimSpace(fd.MaxLastAffected)
		if fixed == "" {
			g.AllFixed = false
		} else if g.MaxFixed == "" || sca.CompareVersions(fixed, g.MaxFixed) > 0 {
			g.MaxFixed = fixed
		}
		if last != "" {
			if g.MaxLastAffected == "" || sca.CompareVersions(last, g.MaxLastAffected) > 0 {
				g.MaxLastAffected = last
			}
		} else if fixed == "" {
			g.AllKnown = false
		}
	}

	out := make([]scaComponentGroup, 0, len(order))
	for _, key := range order {
		g := byKey[key]
		// 组内排序：风险高在前，其次漏洞号（输出稳定、注记里的 CVE 列表可读）
		sort.SliceStable(g.Findings, func(i, j int) bool {
			ri, _ := g.Findings[i].Severity.Rank()
			rj, _ := g.Findings[j].Severity.Rank()
			if ri != rj {
				return ri > rj
			}
			return g.Findings[i].DisplayId() < g.Findings[j].DisplayId()
		})
		for _, fd := range g.Findings {
			if len(fd.CweIds) > 0 && fd.CweIds[0] != "" {
				g.Cwe = fd.CweIds[0]
				break
			}
		}
		if g.Risk == 0 {
			g.Risk = 2
		}
		// 推荐版本：fixed 版本是安全版本（>=）；只有 last_affected 时必须"高于它"（>）。
		// 若 last_affected 比最高 fixed 还高（该 CVE 没给 fixed），必须取 >last_affected，
		// 否则会推荐一个仍受该 CVE 影响的版本。
		switch {
		case g.MaxFixed != "" && (g.MaxLastAffected == "" || sca.CompareVersions(g.MaxFixed, g.MaxLastAffected) > 0):
			g.RecommendOp, g.RecommendVer = "≥", g.MaxFixed
		case g.MaxLastAffected != "":
			g.RecommendOp, g.RecommendVer = ">", g.MaxLastAffected
		}
		out = append(out, *g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Risk != out[j].Risk {
			return out[i].Risk > out[j].Risk
		}
		if out[i].Component.Name != out[j].Component.Name {
			return out[i].Component.Name < out[j].Component.Name
		}
		return out[i].Component.Version < out[j].Component.Version
	})
	return out
}

// scaGroupToConf 把组件级聚合结果映射为一条审计发现（复用既有字段，无需改协议/表结构）。
func scaGroupToConf(g scaComponentGroup, id string) conf.AiAuditFinding {
	comp := g.Component
	display := comp.Display()
	version := comp.Version
	matchVersion := version
	if comp.RangeDerived && strings.TrimSpace(comp.VersionRange) != "" {
		matchVersion = comp.VersionRange
	}

	// 漏洞清单（注记里逐条列出，GUI 详情可直接读）。
	// 2026-11-08 增强（用户需求）：逐 CVE 补齐 CVSS 分、摘要与受影响范围说明；同时构建
	// 结构化 ScaCveItem 列表（ScaCvesJson 随发现回传，控制器写入漏洞详情供 GUI 卡片渲染）。
	// 编号口径：DisplayId 已实现"CVE 优先、无 CVE 用漏洞库 ID"。
	items := make([]string, 0, len(g.Findings))
	cveItems := make([]conf.ScaCveItem, 0, len(g.Findings))
	for _, fd := range g.Findings {
		fixed := strings.TrimSpace(fd.MaxFixed)
		if fixed == "" {
			fixed = strings.TrimSpace(fd.Fixed)
		}
		last := strings.TrimSpace(fd.MaxLastAffected)
		level := scaSeverityLabel(fd.Severity)
		var item string
		switch {
		case fixed != "":
			item = fmt.Sprintf("%s（%s，修复版本 %s）", fd.DisplayId(), level, fixed)
		case last != "":
			item = fmt.Sprintf("%s（%s，受影响至 %s，需更高版本）", fd.DisplayId(), level, last)
		default:
			item = fmt.Sprintf("%s（%s，未给出修复版本）", fd.DisplayId(), level)
		}
		if fd.Severity.Cvss > 0 {
			item = fmt.Sprintf("%s，CVSS %.1f）", strings.TrimSuffix(item, "）"), fd.Severity.Cvss)
		}
		if sum := scaTruncateSummary(fd.Summary); sum != "" {
			item += "：" + sum
		}
		items = append(items, item)
		cveItems = append(cveItems, conf.ScaCveItem{
			VulnId:       fd.VulnId,
			CveId:        fd.CveId,
			Aliases:      fd.Aliases,
			Severity:     level,
			Cvss:         fd.Severity.Cvss,
			Summary:      scaTruncateSummary(fd.Summary),
			Fixed:        fixed,
			LastAffected: last,
			Ref:          scaFirstRef(fd.Refs),
		})
	}
	note := fmt.Sprintf("依赖漏洞（漏洞库来源 OSV）：%s@%s，共 %d 个漏洞。%s",
		display, version, len(g.Findings), strings.Join(items, "；"))
	if comp.RangeDerived {
		note += fmt.Sprintf("。【区间推断·需人工确认】清单只声明了版本范围 %s，本结果按**下界版本 %s** 查库，"+
			"实际安装版本可能已修复（若锁文件存在请以锁文件为准）", comp.VersionRange, comp.Version)
	}
	note += fmt.Sprintf("。受影响组件：%s@%s（清单 %s）", comp.Name, comp.Version, comp.Manifest)
	if g.RecommendVer != "" {
		if g.RecommendOp == ">" {
			note += fmt.Sprintf("；推荐版本：> %s（漏洞库只给出最后受影响版本，需升级到更高版本）", g.RecommendVer)
		} else {
			note += fmt.Sprintf("；推荐版本：>= %s（高于本组件全部受影响区间上界）", g.RecommendVer)
		}
		if !g.AllFixed && g.AllKnown {
			note += "；部分漏洞未给出 fixed 版本，推荐版本按受影响上界推导，请核对公告"
		}
		if !g.AllKnown {
			note += "；部分漏洞既无 fixed 也无受影响上界，请核对公告"
		}
	} else {
		note += "；漏洞库未给出修复版本或受影响上界，无法确定安全版本，请查阅公告"
	}
	if len(g.Findings) > 0 && len(g.Findings[0].Refs) > 0 {
		note += "；参考：" + g.Findings[0].Refs[0]
	}

	fix := ""
	if g.RecommendVer != "" {
		// 逐 CVE 区间对比（2026-11-08 用户需求）：说明"为什么是这个版本"——把每个 CVE 的
		// 修复/受影响上界都摊开，明确推荐版本是**全部 CVE 修复版本的最大值**，避免用户
		// 只按某一个 CVE 的修复版本升级、升级后仍受另一个 CVE 影响（重复升级问题）。
		ranges := make([]string, 0, len(g.Findings))
		for _, it := range cveItems {
			id := it.CveId
			if id == "" {
				id = it.VulnId
			}
			switch {
			case it.Fixed != "":
				ranges = append(ranges, fmt.Sprintf("%s 修复于 %s", id, it.Fixed))
			case it.LastAffected != "":
				ranges = append(ranges, fmt.Sprintf("%s 受影响至 %s", id, it.LastAffected))
			default:
				ranges = append(ranges, fmt.Sprintf("%s 未给出修复版本", id))
			}
		}
		var agg string
		if g.RecommendOp == ">" {
			agg = fmt.Sprintf("漏洞库只给出最后受影响版本，各漏洞受影响上界最高为 %s，需升级到**高于 %s** 的版本", g.RecommendVer, g.RecommendVer)
		} else {
			agg = fmt.Sprintf("推荐版本 %s 取自各漏洞修复版本的最大值——只升级到其中某一个 CVE 的修复版本仍可能受其它 CVE 影响，请一次升到位", g.RecommendVer)
		}
		if g.RecommendOp == ">" {
			fix = fmt.Sprintf("将 %s 升级到高于 %s 的版本（%s），同时覆盖本组件全部 %d 个已知漏洞：%s",
				display, g.RecommendVer, agg, len(g.Findings), strings.Join(ranges, "、"))
		} else {
			fix = fmt.Sprintf("将 %s 升级到 %s 或更高版本（%s），同时覆盖本组件全部 %d 个已知漏洞：%s；升级后回归验证相关功能",
				display, g.RecommendVer, agg, len(g.Findings), strings.Join(ranges, "、"))
		}
		if !g.AllFixed && g.AllKnown {
			fix += "；部分漏洞未给出 fixed 版本，请同时核对公告"
		}
		if !g.AllKnown {
			fix += "；部分漏洞既无 fixed 也无受影响上界，请同时核对公告"
		}
	} else {
		fix = fmt.Sprintf("查阅该组件全部漏洞公告确认安全版本，将 %s 升级到不受影响的版本", display)
	}
	if comp.RangeDerived {
		fix += "（区间推断：实际安装版本未知，请先确认锁文件/运行版本）"
	}

	// 规则号按组件（生态+包名+版本）生成：GUI 左侧树按 RuleIde 聚合，同一组件的多个 CVE
	// 因此落在同一个「扫描结果」节点下；规则名直接带推荐版本。
	ruleBase := sanitizeRuleIde(comp.Ecosystem + "-" + comp.Name + "-" + comp.Version)
	ruleIde := scaRuleIdePrefix + ruleBase
	// 命中文本同时承载"组件@版本 + 每个 CVE 一行 + 推荐版本"：GUI 详情的「匹配文本」是
	// pre-wrap 区块，一个组件结果里能直接看到全部 CVE；AI 验证/修复提示词也能拿到完整清单。
	matchText := display + "@" + matchVersion
	for _, it := range items {
		matchText += "\n" + it
	}
	if g.RecommendVer != "" {
		matchText += fmt.Sprintf("\n推荐版本：%s %s", g.RecommendOp, g.RecommendVer)
	} else {
		matchText += "\n推荐版本：未知（请查阅公告）"
	}
	ruleName := fmt.Sprintf("依赖漏洞：%s@%s", display, version)
	if comp.RangeDerived {
		ruleName = fmt.Sprintf("依赖漏洞：%s@%s（区间推断）", display, matchVersion)
	}
	if g.RecommendVer != "" {
		ruleName += fmt.Sprintf(" → 推荐 %s%s", g.RecommendOp, g.RecommendVer)
	}
	ruleName += fmt.Sprintf("（%d 个漏洞）", len(g.Findings))
	if comp.RangeDerived {
		ruleIde = scaRuleIdeRangePrefix + ruleBase
	}

	// 逐 CVE 结构化明细（2026-11-08）：随发现回传控制器 → VulnerabilityDetail.ScaComponent/
	// ScaCves/FixVersion，GUI 漏洞详情按卡片渲染全部 CVE 编号与详情，「验证漏洞」用组件身份
	// 做控制器本地复检；序列化失败不阻断发现产出（文本里仍有全量信息）。
	scaCvesJson := ""
	if len(cveItems) > 0 {
		payload := conf.ScaCvesPayload{
			Component: conf.ScaComponent{
				Ecosystem: comp.Ecosystem,
				Name:      comp.Name,
				Version:   comp.Version,
			},
			Cves:         cveItems,
			RecommendOp:  g.RecommendOp,
			RecommendVer: g.RecommendVer,
		}
		if b, err := json.Marshal(payload); err == nil {
			scaCvesJson = string(b)
		}
	}

	return conf.AiAuditFinding{
		Id:          id,
		RuleIde:     ruleIde,
		RuleName:    ruleName,
		RiskLevel:   g.Risk,
		CweId:       g.Cwe,
		Language:    "other", // 依赖清单非源码语言，沿用通用口径
		File:        comp.Manifest,
		Line:        comp.Line,
		MatchText:   matchText,
		Confidence:  g.Confidence,
		Status:      conf.AiAuditFindingPending,
		AiNote:      note,
		FixAdvice:   fix,
		ScaCvesJson: scaCvesJson,
	}
}

// scaTruncateSummary 摘要截断（注入注记/结构化明细前统一瘦身，避免单条 CVE 详情撑爆发现文本）。
func scaTruncateSummary(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 500 {
		s = strings.TrimSpace(s[:500]) + "…"
	}
	return s
}

// scaFirstRef 取第一条参考链接（展示/结构化明细统一口径）。
func scaFirstRef(refs []string) string {
	if len(refs) > 0 {
		return strings.TrimSpace(refs[0])
	}
	return ""
}

// scaSeverityLabel 严重度中文标签（注记展示用；未评级单独标注）。
func scaSeverityLabel(sev sca.Severity) string {
	rank, rated := sev.Rank()
	if !rated {
		return "未评级"
	}
	switch rank {
	case 4:
		return "严重"
	case 3:
		return "高危"
	case 2:
		return "中危"
	default:
		return "低危"
	}
}

// sanitizeRuleIde 规则号只保留 [a-z0-9-]（漏洞号 GHSA-xxxx / CVE-xxxx 里含大写与点）
func sanitizeRuleIde(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// isScaFinding 判断发现是否来自 SCA（依赖漏洞）：用于自动构建 POC 的候选优先序
// （依赖漏洞一般无法用对目标发 HTTP POC 验证，不应挤占源码发现的验证预算）。
func isScaFinding(f conf.AiAuditFinding) bool {
	return strings.HasPrefix(f.RuleIde, scaRuleIdePrefix)
}

// isScaRangeDerivedFinding 判断是否为**区间推断**的依赖候选（2026-09-14）：
// 版本是区间下界、实际安装版本未知 → 只能作为线索，**不参与自动构建 POC**——
// 拿"可能受影响"的版本去对目标发 POC 既无依据也浪费预算（人工确认后再验证才有意义）。
func isScaRangeDerivedFinding(f conf.AiAuditFinding) bool {
	return strings.HasPrefix(f.RuleIde, scaRuleIdeRangePrefix)
}
