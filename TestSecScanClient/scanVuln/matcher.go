package scanVuln

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	T "github.com/xsssql/tools/tools"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	conf "github.com/TestSecScanClient/confType" // 替换为实际项目路径
)

// ============================================================
// 匹配规则评估器
// ============================================================

// matchTarget 响应报文的可匹配部位枚举
type matchTarget string

const (
	targetBody    matchTarget = "body"     // 响应体
	targetHeader  matchTarget = "header"   // 响应协议头（格式化文本）
	targetStatus  matchTarget = "status"   // HTTP 状态码（字符串形式）
	targetReqURL  matchTarget = "req_url"  // 请求 URL（从上下文取）
	targetAll     matchTarget = "all"      // 协议头+响应体全部内容
	targetCookie  matchTarget = "cookie"   // Set-Cookie 协议头
	targetTitle   matchTarget = "title"    // HTML 页面标题
	targetRawResp matchTarget = "raw_resp" // 原始响应（StatusLine + Headers + Body）
)

// responseIndex 特殊索引常量
const (
	respIndexAll  = -100 // 匹配所有数据包（任意一个命中即可）
	respIndexLast = -1   // 最后一个数据包
)

// htmlTitleRegex 提取 HTML 页面标题的正则
var htmlTitleRegex = regexp.MustCompile(`(?i)<title[^>]*>([^<]+)</title>`)

// evalMatchRules 对所有请求的响应进行匹配规则评估
//
// 规则链逻辑:
//  1. MatchRules 之间通过 MatchRule.Logic 字段串联（and / or）。
//  2. 第一条规则的 Logic 字段无效（视为规则链起点）。
//  3. Logic="and" 表示当前规则结果与前一结果取 AND；Logic="or" 表示取 OR。
//
// 返回 true 表示所有规则综合判定为"漏洞存在"。
//
// ── 「判据评估失败」的口径（2026-10-15 用户实机报障后收紧，见 CLAUDE.md 3.661）──────────
// 匹配阶段是**判据阶段**：一条规则求不出结果，唯一正确的语义是"这条规则不成立"，
// **不能**让整份 POC 的匹配中止、更不能算扫描错误。真实事故：用户任务日志里 22 条 ERROR 中
// 大部分来自这里 —— 一条 `{{...}}` 判据规则求值失败（响应不是 base64）或一条写坏的正则，
// 就把整份 POC 的匹配阶段打断，且每个**未命中**的目标都要刷 2 条 ERROR。
//
// 分级与处置：
//   - **静态正则编译失败**（MatchType=regex 的 Content 是模版自己写的常量，与响应数据无关）：
//     一定是模版缺陷 ⇒ **TaskError 响亮**，但**只把该规则计为不命中**，继续评估其余规则
//     （OR 链里别的规则仍可能命中；构建期护栏 TestBuiltinTemplateRegexRulesCompile 负责把这类
//     缺陷在内置库阶段拦住）。
//   - **其余评估失败**（AdditionalParams 求值、Content 渲染、expr 求值、取响应部位失败）：
//     无法区分"响应数据不匹配"与"模版写错"，而两种情况下都应当按不命中处理 ⇒ **TaskDebug**
//     （只进任务日志，不污染 GUI 与系统日志；模版缺陷由构建期护栏负责发现）。
//
// 两种情形都**继续评估后续规则**：此前是 `return false, err` 直接返回，一条坏规则会让
// 同一份模版里本来能命中的规则一起失效（实测 vuln-cve-2026-44576-3 就是这样永不命中的）。
func (s *Scanner) evalMatchRules(responses []*T.HttpResponse) (bool, error) {
	const fn = "Scanner.evalMatchRules"

	rules := s.opt.VulnForm.MatchRules
	if len(rules) == 0 {
		return false, nil
	}

	// ---- 判定留痕复位（2026-10-16）----
	// 每次评估重新采集：多趟（payload 枚举 / 目录层级）时"命中即停"，留痕取的就是命中那一趟的判定依据；
	// 未命中的趟次不留残渣（否则 GUI 会展示上一次评估的规则结果，张冠李戴）。
	s.matchEvidence = s.matchEvidence[:0]
	s.pocHitKeywords = s.pocHitKeywords[:0]
	s.pocHitText = ""

	// 构造匹配阶段的上下文（含响应数据快照，供 {{resp:N:*}} 引用）
	ctx := newTemplateContext()
	ctx.set("BaseURL", s.templateBaseURL())
	ctx.set("Host", s.baseHost)
	ctx.set("Scheme", s.baseScheme)
	// 沿用本趟请求期定义的变量（2026-11-21，见 Scanner.passVars）：
	// 请求步骤里 `$num=999999` 定义、匹配判据里 `{{md5(num)}}` 使用的写法（nuclei variables
	// 语料的转写形态）此前在匹配阶段永远求不出值。响应/请求引用（_resp_*、_req_*）不沿用，
	// 下方 storeResponseInContext 会按本趟响应重新落一遍。
	for k, v := range s.passVars {
		if strings.HasPrefix(k, "_resp_") || strings.HasPrefix(k, "_req_") {
			continue
		}
		ctx.set(k, v)
	}
	// 注入被动流量与请求快照，供 GetBody/GetJson/GetResp* 等函数在 Content 渲染时引用
	ctx.setFlow(s.opt.Flow)
	ctx.setSnapshots(s.lastSnapshots)
	// 模板级 OOB：把本次执行的反连变量注入匹配上下文——这样 MatchType=expr 的判据里
	// 也能引用 $oobDomain（例如把"域名出现在请求里"与"收到了回连"组合成一条判据）
	s.injectOobVars(ctx)

	// 将所有响应数据注入上下文，使 Content 表达式可以通过 {{resp:N:body}} 等引用
	for i, resp := range responses {
		s.storeResponseInContext(ctx, i, resp)
	}

	finalResult := false

	for i, rule := range rules {
		// 解析本规则的 AdditionalParams（可定义用于辅助判断的变量）
		if rule.AdditionalParams != "" {
			if err := s.tplEngine.ParseAdditionalParams(rule.AdditionalParams, ctx); err != nil {
				conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.evalMatchRules-01"}, fn,
					fmt.Errorf("第 %d 条规则解析 AdditionalParams 失败（按不命中处理）: %w", i+1, err))
				s.recordMatchEvidence(i, rule, "", ruleMatchResult{})
				s.mergeRuleResult(&finalResult, i, rule, false)
				continue
			}
		}

		// 渲染规则内容模版（支持在 Content 中使用模版函数/变量）
		renderedContent, err := s.tplEngine.Render(rule.Content, ctx)
		if err != nil {
			conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.evalMatchRules-02"}, fn,
				fmt.Errorf("第 %d 条规则渲染 Content 失败（按不命中处理）: %w", i+1, err))
			s.recordMatchEvidence(i, rule, "", ruleMatchResult{})
			s.mergeRuleResult(&finalResult, i, rule, false)
			continue
		}
		// XSS 判断：对比值留空时自动使用请求阶段 xss 函数写入上下文的随机标记
		if strings.TrimSpace(renderedContent) == "" &&
			(strings.EqualFold(strings.TrimSpace(rule.MatchType), "xss") ||
				strings.EqualFold(strings.TrimSpace(rule.Condition), "xss")) {
			if v, ok := ctx.get("_xss_marker"); ok && v != "" {
				renderedContent = v
			} else if v, ok := ctx.get("xssMarker"); ok && v != "" {
				renderedContent = v
			}
		}

		// 对指定响应包执行匹配
		res, matchErr := s.evalSingleRule(rule, renderedContent, responses)
		if matchErr != nil {
			// 只有"静态正则编译失败"是模版缺陷 → ERROR 响亮；其余（依赖响应数据求值失败）→ Debug
			if isStaticRegexCompileErr(matchErr) {
				_ = conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.evalMatchRules-03"}, fn,
					fmt.Errorf("第 %d 条规则执行匹配失败（模版正则写错，该规则按不命中处理）: %w", i+1, matchErr))
			} else {
				conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.Scanner.evalMatchRules-03"}, fn,
					fmt.Errorf("第 %d 条规则执行匹配失败（按不命中处理）: %w", i+1, matchErr))
			}
			s.recordMatchEvidence(i, rule, renderedContent, ruleMatchResult{})
			s.mergeRuleResult(&finalResult, i, rule, false)
			continue
		}

		s.recordMatchEvidence(i, rule, renderedContent, res)
		s.mergeRuleResult(&finalResult, i, rule, res.Hit)
	}
	return finalResult, nil
}

// ── 判定留痕（2026-10-16）───────────────────────────────────────────────────────
//
// 用户诉求：漏洞详情里要能看到"扫描器凭什么判定这是漏洞"——POC 模板里的哪条匹配规则、
// 匹配什么部位、匹配到什么内容。规则定义来自模板（可回查），**实际匹配到什么内容只有命中
// 那一刻才知道**，所以在这里落成 MatchEvidence 随漏洞明细上报，GUI「判定规则」区块直接展示。

// matchEvidenceTextLimit 单条留痕文本的截断上限（rune）。证据/期望内容是给人看的，
// 正则 `.*` 这类可以匹配整页响应；不截断会把明细 JsonText 撑大（且 GUI 也显示不下）。
const matchEvidenceTextLimit = 300

// ruleMatchResult 单条规则的一次匹配结果（命中与否 + 判定留痕数据）
type ruleMatchResult struct {
	Hit      bool     // 是否命中
	Evidence string   // 展示用证据：命中到的原文（否定/长度类判据为空或实测值）
	Keywords []string // 命中原文里可用于高亮的片段（GUI 在请求/响应原文中金黄高亮）
	// HitResponseIndex 实际命中的响应包索引（0 基）；-1=未命中/无响应包/expr·time·oob。
	// 只由 evalSingleRule 在遍历响应包时回填，供 MatchEvidence 标记"判定包"。
	HitResponseIndex int
}

// recordMatchEvidence 记录一条匹配规则的求值留痕（index 为 0 基序号，落库从 1 开始）
func (s *Scanner) recordMatchEvidence(index int, rule conf.MatchRule, renderedContent string, res ruleMatchResult) {
	mt := strings.ToLower(strings.TrimSpace(rule.MatchType))
	// 只有"靠响应文本/状态码成立"的判据才有判定包；time/oob/expr 的成立依据不是某个响应包。
	hitRespIdx := -1
	if res.Hit && mt != "time" && mt != "oob" && mt != "expr" {
		hitRespIdx = res.HitResponseIndex
	}
	s.matchEvidence = append(s.matchEvidence, conf.MatchEvidence{
		Index:            index + 1,
		MatchType:        mt,
		Target:           strings.ToLower(strings.TrimSpace(rule.Target)),
		Condition:        strings.ToLower(strings.TrimSpace(rule.Condition)),
		Content:          clipRunes(renderedContent, matchEvidenceTextLimit),
		Logic:            strings.ToLower(strings.TrimSpace(rule.Logic)),
		ResponseIndex:    rule.ResponseIndex,
		HitResponseIndex: hitRespIdx,
		Hit:              res.Hit,
		Evidence:         clipRunes(res.Evidence, matchEvidenceTextLimit),
	})
}

// clipRunes 按 rune 截断（不能按字节切：会切碎 UTF-8，GUI 显示乱码）
func clipRunes(s string, limit int) string {
	if limit <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}

// notePocHit 采集通用 POC 的"命中内容高亮"数据（2026-10-16）
//
// 只在**正向命中且有原文**时调用：否定类判据（not_contains/not_equals）与长度类判据的成立依据
// 是"没有出现/长度符合"，本就没有命中原文，硬凑片段会给人工核实帮倒忙。
// 窗口取**首个**命中处前后各 200 字符（与敏感信息检测/特权检测同款 sensitiveWindow），
// 供 GUI「命中内容高亮」区块与请求/响应原文金黄高亮复用。
func (s *Scanner) notePocHit(res ruleMatchResult, target string) {
	if !res.Hit || len(res.Keywords) == 0 {
		return
	}
	for _, kw := range res.Keywords {
		if strings.TrimSpace(kw) == "" {
			continue
		}
		s.pocHitKeywords = appendUniqueStr(s.pocHitKeywords, kw)
		if s.pocHitText == "" && target != "" {
			s.pocHitText = sensitiveWindow(target, []string{kw}, 200)
		}
	}
}

// mergeRuleResult 按规则链语义合并一条规则的评估结果（第一条件为起点，其余按 Logic and/or）
func (s *Scanner) mergeRuleResult(finalResult *bool, index int, rule conf.MatchRule, ruleResult bool) {
	if index == 0 {
		*finalResult = ruleResult
		return
	}
	switch strings.ToLower(strings.TrimSpace(rule.Logic)) {
	case "or":
		*finalResult = *finalResult || ruleResult
	default: // "and" 或其他均默认 and
		*finalResult = *finalResult && ruleResult
	}
}

// staticRegexCompileErr 静态正则编译失败错误（MatchType=regex 的 Content 是模版常量，与响应数据无关）
type staticRegexCompileErr struct{ err error }

func (e staticRegexCompileErr) Error() string { return e.err.Error() }
func (e staticRegexCompileErr) Unwrap() error { return e.err }

// isStaticRegexCompileErr 判断匹配错误是否为"模版自己写的正则编译失败"
func isStaticRegexCompileErr(err error) bool {
	var target staticRegexCompileErr
	return errors.As(err, &target)
}

// evalSingleRule 对单条 MatchRule 执行匹配，返回匹配结果（含判定留痕数据）
func (s *Scanner) evalSingleRule(rule conf.MatchRule, content string, responses []*T.HttpResponse) (ruleMatchResult, error) {
	matchType := strings.ToLower(strings.TrimSpace(rule.MatchType))

	// expr 类型：直接对渲染后的 content 进行表达式求值，不需要取响应内容
	if matchType == "expr" {
		return ruleMatchResult{Hit: EvalExpr(content)}, nil
	}

	// time 类型：耗时比对（时间盲注），不看响应内容，只用各步骤实测耗时；
	// 阈值来自渲染后的对比值（Content，毫秒），见 matchTimeThreshold
	if matchType == "time" {
		return s.matchTimeEvidence(rule, content), nil
	}

	// oob 类型：反连（OOB）判定——看本次模版执行的 token 是否收到回连，
	// 同样不看响应内容（无回显漏洞靠的就是"目标主动连出来"这个信号）。
	// 判定顺序与内网/离线形态见 oobTemplate.go 文件头。
	if matchType == "oob" {
		hit, domain := s.matchOob(rule, content)
		return ruleMatchResult{Hit: hit, Evidence: domain}, nil
	}

	// similarity 类型：相似度比对（响应包 × 响应包）——用于"两个请求包的响应差异"类判据，
	// 例如正常请求 vs 加绕过头请求：响应差异大 ⇒ 绕过生效。判定口径与 time 同构：
	// 目标包(ResponseIndex) / 基线包(BaselineIndex) 都取自本轮实测快照，阈值来自 Content。
	if matchType == "similarity" {
		return s.matchSimilarityEvidence(rule, content), nil
	}

	targets := s.selectResponseIndexes(rule.ResponseIndex, len(responses))
	if len(targets) == 0 {
		return ruleMatchResult{HitResponseIndex: -1}, nil
	}

	for _, idx := range targets {
		resp := responses[idx]
		if resp == nil {
			continue
		}
		// 返回包类型要求（2026-10-29）：不满足的包不参与匹配。
		// 只指定了一个包时直接判否；ResponseIndex=-100（任意一个包）时继续试下一个包。
		if !responseTypeMatches(rule.ResponseType, resp) {
			if rule.ResponseIndex != respIndexAll {
				return ruleMatchResult{HitResponseIndex: -1}, nil
			}
			continue
		}
		res, err := s.matchResponse(rule, content, resp)
		if err != nil {
			return ruleMatchResult{}, err
		}
		if res.Hit {
			// 记录**实际**命中的包索引：ResponseIndex=-100（任意包）时 GUI 靠它标"判定包"。
			res.HitResponseIndex = idx
			return res, nil
		}
		if rule.ResponseIndex != respIndexAll {
			return ruleMatchResult{HitResponseIndex: -1}, nil
		}
	}
	return ruleMatchResult{HitResponseIndex: -1}, nil
}

// matchTimeEvidence 耗时比对（MatchType="time"）+ 判定留痕。
//
// 证据写成"实测值 vs 阈值/基线的算式"（与 matchTimeThreshold 的判定式同形）——
// 时间盲注的证据不在响应文本里，人工复核要看的就是这几个耗时数值。
func (s *Scanner) matchTimeEvidence(rule conf.MatchRule, content string) ruleMatchResult {
	hit := s.matchTimeThreshold(rule, content)
	targetMs, okT := s.snapshotElapsed(rule.ResponseIndex)
	if !okT {
		return ruleMatchResult{Hit: hit}
	}
	condition := strings.ToLower(strings.TrimSpace(rule.Condition))
	switch condition {
	case "gt_ms", "lt_ms":
		// 绝对阈值：没有基线参与，只报"实测 vs 阈值"
		limit, ok := timeMsValue(content, rule.DeltaMs)
		if !ok {
			return ruleMatchResult{Hit: hit}
		}
		if condition == "lt_ms" {
			return ruleMatchResult{Hit: hit, Evidence: fmt.Sprintf("%dms <= %dms", targetMs, limit)}
		}
		return ruleMatchResult{Hit: hit, Evidence: fmt.Sprintf("%dms >= %dms", targetMs, limit)}
	}
	baselineMs, okB := s.snapshotElapsed(rule.BaselineIndex)
	if !okB {
		return ruleMatchResult{Hit: hit}
	}
	delta := timeDeltaMs(content, rule.DeltaMs)
	if condition == "lt_baseline" {
		return ruleMatchResult{Hit: hit, Evidence: fmt.Sprintf("%dms + %dms <= %dms", targetMs, delta, baselineMs)}
	}
	return ruleMatchResult{Hit: hit, Evidence: fmt.Sprintf("%dms >= %dms + %dms", targetMs, baselineMs, delta)}
}

// matchTimeThreshold 耗时比对（MatchType="time"）的判定入口，支持两类判据：
//
//   - 基线比对（gt_baseline 默认 / lt_baseline）：目标步骤(ResponseIndex) 与基线步骤(BaselineIndex)
//     的**实测耗时**相比，阈值由对比值（Content，毫秒）决定：
//     gt_baseline → targetMs ≥ baselineMs + 对比值；lt_baseline → targetMs + 对比值 ≤ baselineMs。
//   - 绝对阈值（gt_ms / lt_ms，2026-10-16 新增）：目标步骤耗时与**固定毫秒数**（对比值）相比，
//     gt_ms → targetMs ≥ 对比值；lt_ms → targetMs ≤ 对比值。用于"目标本身就有稳定慢接口"
//     或单步 POC（没有可当基线的正常请求）的场景。
//
// 用基线的理由：绝对阈值在慢网络上必然误报、在快网络上又容易漏报，而目标性能/网络路径/节点负载
// 都会影响单次耗时；用**同一次扫描里"未注入的正常请求"**的实测耗时作基线可自动适应这些差异。
// 模板写法：第 0 步发正常请求当基线、第 1 步注入 sleep payload，然后
// MatchRule{MatchType:"time", ResponseIndex:1, BaselineIndex:0, Content:"3000"}。
//
// 快照缺失（该步未执行/请求失败）时**不判命中**——宁可不报，也不用不可靠数据下结论。
func (s *Scanner) matchTimeThreshold(rule conf.MatchRule, content string) bool {
	targetMs, ok := s.snapshotElapsed(rule.ResponseIndex)
	if !ok {
		return false
	}
	condition := strings.ToLower(strings.TrimSpace(rule.Condition))

	// 绝对阈值：对比值就是阈值本身；没有可用数值时不判定（不拿 0 当阈值，那等于恒命中）
	if condition == "gt_ms" || condition == "lt_ms" {
		limit, okLimit := timeMsValue(content, rule.DeltaMs)
		if !okLimit {
			return false
		}
		if condition == "lt_ms" {
			return targetMs <= limit
		}
		return targetMs >= limit
	}

	baselineMs, ok := s.snapshotElapsed(rule.BaselineIndex)
	if !ok {
		return false
	}
	delta := timeDeltaMs(content, rule.DeltaMs)
	if condition == "lt_baseline" {
		return targetMs+delta <= baselineMs
	}
	// gt_baseline 及未知条件均按"目标耗时 ≥ 基线 + 对比值"处理（保持既有兜底语义）
	return targetMs >= baselineMs+delta
}

// timeDeltaMs 基线比对里的"允许额外耗时"（毫秒）：优先取对比值（Content，GUI 里就叫对比值），
// 解析不出数字时回退 DeltaMs（存量模板把阈值写在 DeltaMs 里），负值按 0 处理。
func timeDeltaMs(content string, deltaMs int) int64 {
	n, ok := timeMsValue(content, deltaMs)
	if !ok || n < 0 {
		return 0
	}
	return n
}

// timeMsValue 从耗时判据的对比值里解析毫秒数，用于"对比值驱动阈值"（2026-10-16）。
//
// 为什么让对比值参与：GUI 的耗时规则只暴露"对比值"一个数值输入框（基线包另选），
// 阈值写在 Content 里与其它匹配类型一致，用户不必知道 DeltaMs 这个内部字段；
// 同时 Content 会先经模版渲染，所以 `$delay`、`{{...}}` 这类变量/函数也能作为阈值来源。
// 兼容性：Content 为空或非数字（存量模板普遍写 Content: ” + DeltaMs: 4000）时回退 DeltaMs。
func timeMsValue(content string, deltaMs int) (int64, bool) {
	s := strings.TrimSpace(content)
	if s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, true
		}
		// 容忍手写单位："3000ms" / "3000MS"
		low := strings.ToLower(s)
		if strings.HasSuffix(low, "ms") {
			if n, err := strconv.ParseInt(strings.TrimSpace(low[:len(low)-2]), 10, 64); err == nil {
				return n, true
			}
		}
	}
	if deltaMs != 0 {
		return int64(deltaMs), true
	}
	return 0, false
}

// snapshotElapsed 取某步骤的实测耗时（毫秒）。索引语义与 ResponseIndex 一致
// （负数/越界=最后一步；respIndexAll 对耗时比对无意义，直接判为缺失）。
func (s *Scanner) snapshotElapsed(index int) (int64, bool) {
	n := len(s.lastSnapshots)
	if n == 0 || index == respIndexAll {
		return 0, false
	}
	if index < 0 || index >= n {
		index = n - 1
	}
	snap := s.lastSnapshots[index]
	if snap.Response == nil {
		return 0, false
	}
	return snap.ElapsedMs, true
}

// ============================================================
// 相似度比对（MatchType="similarity"，2026-10-22 新增）
// ============================================================
//
// 用户诉求（vuln-go-1811 场景）：同一个接口发两个请求包——一个"不带绕过头的正常访问"，
// 一个"带 XFF / X-Client-IP 等绕过头的访问"——对比两个**响应包**的相似度。
// 正常请求被 403/登录页挡住、绕过请求返回真实业务页时，两者相似度很低；
// 若目标压根没有做访问控制（两个请求返回同一页），相似度接近 100%，不应误报。
//
// 模板写法：
//
//	- MatchType: similarity
//	  ResponseIndex: 1        # 判定包（通常是绕过请求）
//	  BaselineIndex: 0        # 基线包（通常是不带绕过头的正常请求）
//	  Target: body            # 比哪一块（body/header/all/...，默认 body）
//	  Condition: similarity_lt
//	  Content: '30'           # 相似度阈值（百分比；'30' 与 '30%' 等价）
//
// Condition 取值：
//   - similarity_lt（默认）：目标包与基线包的相似度 **小于** 阈值 ⇒ 命中（"差异足够大"）
//   - similarity_gt        ：相似度 **大于** 阈值 ⇒ 命中（"两包基本一致"，用于反向判据）
//
// 阈值解析：Content 是百分比 0~100；也接受 "30%" 写法；"0.3"（带小数点且 0<v≤1）
// 按比例解释为 30%，方便从 difflib 等工具直接抄数值。解析不出数字/超范围 ⇒ 不判定（绝不拿 0 当阈值恒命中）。
//
// 相似度算法复用误报抑制的 `bodySimilarity` 同款口径（长度比 + 4-gram Jaccard，0~1），
// 对时间戳 / session / 随机串等动态内容鲁棒。比较内容单侧最多取 64KB：n-gram 集合是
// 按字节建 map，整页几 MB 时会把内存撑大；64KB 足够表征页面结构，长度差异仍按**完整长度**算。

// similarityCompareCap 相似度比对单侧最多读取的字节数（防止大页面把 4-gram 集合撑爆）
const similarityCompareCap = 64 * 1024

// similarityThresholdPct 解析相似度阈值（百分比 0~100）。
//
// 兼容三种写法："30" / "30%" / "0.3"（比例）。"30" 与 "0.3" 都可能被理解成 30%，
// 这里按是否带小数点区分：带小数点且 ≤1 视为比例，其余一律按百分比。
func similarityThresholdPct(content string) (float64, bool) {
	s := strings.TrimSpace(content)
	if s == "" {
		return 0, false
	}
	hasPct := strings.HasSuffix(s, "%")
	if hasPct {
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if !hasPct && v > 0 && v <= 1 && strings.Contains(s, ".") {
		v *= 100
	}
	if v < 0 || v > 100 {
		return 0, false
	}
	return v, true
}

// similarityPct 计算两个字节序列的相似度（0~100）。
//
// 长度差异 >40% 时直接用长度比压到 0~30（与 bodySimilarity 的快速排除口径一致）：
// 403 错误页 vs 完整业务页通常长度悬殊，这条分支既省算力又避免 n-gram 在小样本上的偶然重叠。
func similarityPct(a, b []byte) float64 {
	la, lb := len(a), len(b)
	if la == 0 || lb == 0 {
		if la == lb {
			return 100
		}
		return 0
	}
	ratio := float64(sqlMin(la, lb)) / float64(sqlMax(la, lb))
	if ratio < 0.6 {
		return ratio * 0.5 * 100
	}
	if len(a) > similarityCompareCap {
		a = a[:similarityCompareCap]
	}
	if len(b) > similarityCompareCap {
		b = b[:similarityCompareCap]
	}
	return ngramSimilarity(a, b) * 100
}

// snapshotResponse 取某步骤的响应对象。索引语义与 ResponseIndex 一致
// （负数/越界=最后一步；respIndexAll 对相似度比对无意义，直接判为缺失）。
func (s *Scanner) snapshotResponse(index int) (*T.HttpResponse, int, bool) {
	n := len(s.lastSnapshots)
	if n == 0 || index == respIndexAll {
		return nil, 0, false
	}
	if index < 0 || index >= n {
		index = n - 1
	}
	resp := s.lastSnapshots[index].Response
	if resp == nil {
		return nil, 0, false
	}
	return resp, index, true
}

// matchSimilarityEvidence 相似度比对 + 判定留痕。
//
// 证据写成"第几包 vs 第几包：实测相似度 vs 阈值"（与 matchTimeEvidence 同风格）——
// 相似度判据的依据不是某个关键字，而是两个数字，人工复核看的就是它。
func (s *Scanner) matchSimilarityEvidence(rule conf.MatchRule, content string) ruleMatchResult {
	threshold, ok := similarityThresholdPct(content)
	if !ok {
		return ruleMatchResult{HitResponseIndex: -1}
	}
	targetResp, targetIdx, okT := s.snapshotResponse(rule.ResponseIndex)
	if !okT {
		return ruleMatchResult{HitResponseIndex: -1}
	}
	baseResp, baseIdx, okB := s.snapshotResponse(rule.BaselineIndex)
	if !okB {
		return ruleMatchResult{HitResponseIndex: -1}
	}

	sim := similarityPct(
		s.extractTargetBytes(rule.Target, targetResp),
		s.extractTargetBytes(rule.Target, baseResp),
	)

	condition := strings.ToLower(strings.TrimSpace(rule.Condition))
	hit := false
	op := "<"
	switch condition {
	case "similarity_gt", "gt", "greater_than":
		op = ">"
		hit = sim > threshold
	case "similarity_lt", "lt", "less_than", "":
		// 默认与 GUI 的默认条件一致：相似度低于阈值即命中
		hit = sim < threshold
	default:
		// 未知条件按默认（similarity_lt）处理，保持与 time 的兜底语义一致
		hit = sim < threshold
	}

	hitIdx := -1
	if hit {
		hitIdx = targetIdx
	}
	return ruleMatchResult{
		Hit:              hit,
		Evidence:         fmt.Sprintf("#%d vs #%d: %.1f%% %s %.1f%%", targetIdx+1, baseIdx+1, sim, op, threshold),
		HitResponseIndex: hitIdx,
	}
}

// selectResponses 根据 ResponseIndex 筛选需要匹配的响应包列表
func (s *Scanner) selectResponses(index int, responses []*T.HttpResponse) []*T.HttpResponse {
	if len(responses) == 0 {
		return nil
	}
	switch index {
	case respIndexAll:
		return responses
	case respIndexLast:
		return []*T.HttpResponse{responses[len(responses)-1]}
	default:
		if index >= 0 && index < len(responses) {
			return []*T.HttpResponse{responses[index]}
		}
		return []*T.HttpResponse{responses[len(responses)-1]}
	}
}

// selectResponseIndexes 与 selectResponses 同语义，但返回**索引**而不是响应对象。
// evalSingleRule 需要知道"到底是第几个包命中"（MatchEvidence.HitResponseIndex），
// 对象指针无法直接反推索引（同一响应对象可能被复用），故单独提供索引口径。
func (s *Scanner) selectResponseIndexes(index int, n int) []int {
	if n <= 0 {
		return nil
	}
	switch index {
	case respIndexAll:
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out
	case respIndexLast:
		return []int{n - 1}
	default:
		if index >= 0 && index < n {
			return []int{index}
		}
		return []int{n - 1}
	}
}

// matchResponse 对单个响应包执行具体的匹配逻辑（返回匹配结果 + 判定留痕）
func (s *Scanner) matchResponse(rule conf.MatchRule, content string, resp *T.HttpResponse) (ruleMatchResult, error) {
	targetStr := s.extractTarget(rule.Target, resp)
	matchType := strings.ToLower(strings.TrimSpace(rule.MatchType))
	condition := strings.ToLower(strings.TrimSpace(rule.Condition))

	// XSS 判断（MatchType=xss 或 Condition=xss）：HTML DOM 可执行上下文判定
	if matchType == "xss" || condition == "xss" {
		res := s.matchXSSRule(rule, content, resp, targetStr)
		s.notePocHit(res, targetStr)
		return res, nil
	}

	switch matchType {
	case "text":
		res := s.matchTextCase(targetStr, content, condition, rule.CaseSensitive)
		s.notePocHit(res, targetStr)
		return res, nil
	case "regex":
		res, err := s.matchRegex(targetStr, content, condition)
		if err != nil {
			return ruleMatchResult{}, err
		}
		s.notePocHit(res, targetStr)
		return res, nil
	case "hex":
		// hex 必须作用在**原始字节**上（pattern 是字节序列的十六进制表示）：
		// 用解码后的文本既可能丢字节、又会按 UTF-8 重编码而改变长度 ⇒ 走原始字节视图。
		res, err := s.matchHex(s.extractTargetBytes(rule.Target, resp), content, condition)
		if err != nil {
			return ruleMatchResult{}, err
		}
		// 高亮窗口用**解码文本**（GUI 展示的是文本视图）；命中原文由 matchHex 自己渲染
		s.notePocHit(res, targetStr)
		return res, nil
	case "status":
		return s.matchText(strconv.Itoa(resp.StatusCode), content, condition), nil
	case "expr":
		// expr 在 evalSingleRule 层面已处理，此处为兜底
		return ruleMatchResult{Hit: EvalExpr(content)}, nil
	default:
		res := s.matchText(targetStr, content, condition)
		s.notePocHit(res, targetStr)
		return res, nil
	}
}

// extractTarget 从响应包中提取指定部位的**文本**（UTF-8）。
//
// 任务级页面编码（2026-10-11）：body 相关部位一律走 `respBodyText`（按站点编码解码），
// 这样 POC 规则里的**中文关键字/正则**才能在 GBK 等站点上匹配上 ——
// 原先 `string(resp.Body)` 是字节视图，GBK 字节与 UTF-8 的中文期望串永远不相等。
func (s *Scanner) extractTarget(target string, resp *T.HttpResponse) string {
	t := matchTarget(strings.ToLower(strings.TrimSpace(target)))
	switch t {
	case targetBody:
		return s.respBodyText(resp)
	case targetHeader:
		return resp.RawHeaders
	case targetStatus:
		return strconv.Itoa(resp.StatusCode)
	case targetCookie:
		return resp.Cookie
	case targetAll:
		return resp.RawHeaders + "\r\n" + s.respBodyText(resp)
	case targetTitle:
		m := htmlTitleRegex.FindSubmatch(resp.Body)
		if len(m) > 1 {
			// 标题可能是 GBK 字节：先解码再交给匹配器
			return strings.TrimSpace(s.charset().Decode(m[1]))
		}
		return ""
	case targetRawResp:
		return responseStatusLine(resp) + "\r\n" + resp.RawHeaders + "\r\n" + s.respBodyText(resp)
	default:
		return s.respBodyText(resp)
	}
}

// extractTargetBytes 同 extractTarget，但返回**原始字节视图**（供 hex 匹配用）。
//
// hex 的语义是"响应里出现了这串字节"，必须拿服务器真正发来的字节来判，
// 不能用解码后的 UTF-8 文本回编（那会在非法字节处失真）。
func (s *Scanner) extractTargetBytes(target string, resp *T.HttpResponse) []byte {
	t := matchTarget(strings.ToLower(strings.TrimSpace(target)))
	switch t {
	case targetBody:
		return resp.Body
	case targetHeader:
		return []byte(resp.RawHeaders)
	case targetStatus:
		return []byte(strconv.Itoa(resp.StatusCode))
	case targetCookie:
		return []byte(resp.Cookie)
	case targetAll:
		out := make([]byte, 0, len(resp.RawHeaders)+2+len(resp.Body))
		out = append(out, resp.RawHeaders...)
		out = append(out, '\r', '\n')
		return append(out, resp.Body...)
	case targetTitle:
		m := htmlTitleRegex.FindSubmatch(resp.Body)
		if len(m) > 1 {
			return bytes.TrimSpace(m[1])
		}
		return nil
	case targetRawResp:
		out := make([]byte, 0, len(resp.StatusLine)+len(resp.RawHeaders)+len(resp.Body)+4)
		out = append(out, responseStatusLine(resp)...)
		out = append(out, '\r', '\n')
		out = append(out, resp.RawHeaders...)
		out = append(out, '\r', '\n')
		return append(out, resp.Body...)
	default:
		return resp.Body
	}
}

// -------- 具体匹配函数 --------

// matchText 文本匹配（默认**不区分大小写**，2026-10-29 起的默认口径）。
// 需要区分大小写时走 matchTextCase(..., true)（GUI「区分大小写」开关 / CaseSensitive=true）。
func (s *Scanner) matchText(src, pattern, condition string) ruleMatchResult {
	return s.matchTextCase(src, pattern, condition, false)
}

// matchTextCase 文本匹配，支持多种判定条件（返回匹配结果 + 判定留痕）
//
// 条件说明:
//   - contains:       src 包含 pattern
//   - not_contains:   src 不包含 pattern
//   - equals:         src 与 pattern 完全相同
//   - not_equals:     src 与 pattern 不同
//   - starts_with:    src 以 pattern 开头
//   - ends_with:      src 以 pattern 结尾
//   - contains_all:   pattern 按 \n 分割，src 必须包含所有子串
//   - contains_any:   pattern 按 \n 分割，src 包含任意一个即命中
//   - length_gt:      len(src) > int(pattern)
//   - length_lt:      len(src) < int(pattern)
//   - length_gte:     len(src) >= int(pattern)
//   - length_lte:     len(src) <= int(pattern)
//
// 大小写口径（2026-10-29）：caseSensitive=false（默认）时比较两侧都转小写，
// 长度类判据不受影响；证据/高亮仍用用户写的原始 pattern（展示口径不变）。
//
// 证据口径（2026-10-16 判定留痕）：正向条件命中时给"匹配到的原文"（GUI 展示 + 原文高亮）；
// 否定条件（not_contains/not_equals）的成立依据就是"没有出现"，故不带原文证据，避免误导；
// 长度条件给实测长度（判据依据就是这个数值）。
func (s *Scanner) matchTextCase(src, pattern, condition string, caseSensitive bool) ruleMatchResult {
	hay, needle := src, pattern
	if !caseSensitive {
		hay, needle = strings.ToLower(src), strings.ToLower(pattern)
	}
	switch condition {
	case "contains":
		if strings.Contains(hay, needle) {
			return ruleMatchResult{Hit: true, Evidence: pattern, Keywords: []string{pattern}}
		}
		return ruleMatchResult{}
	case "not_contains":
		return ruleMatchResult{Hit: !strings.Contains(hay, needle)}
	case "equals":
		if caseSensitive && src == pattern || !caseSensitive && strings.EqualFold(src, pattern) {
			return ruleMatchResult{Hit: true, Evidence: src, Keywords: []string{src}}
		}
		return ruleMatchResult{}
	case "not_equals":
		if caseSensitive {
			return ruleMatchResult{Hit: src != pattern}
		}
		return ruleMatchResult{Hit: !strings.EqualFold(src, pattern)}
	case "starts_with":
		if strings.HasPrefix(hay, needle) {
			return ruleMatchResult{Hit: true, Evidence: pattern, Keywords: []string{pattern}}
		}
		return ruleMatchResult{}
	case "ends_with":
		if strings.HasSuffix(hay, needle) {
			return ruleMatchResult{Hit: true, Evidence: pattern, Keywords: []string{pattern}}
		}
		return ruleMatchResult{}
	case "contains_all":
		parts := strings.Split(needle, "\n")
		display := strings.Split(pattern, "\n")
		found := make([]string, 0, len(parts))
		for i, p := range parts {
			p = strings.TrimRight(p, "\r")
			if p == "" {
				continue
			}
			if !strings.Contains(hay, p) {
				return ruleMatchResult{}
			}
			if i < len(display) {
				found = append(found, strings.TrimRight(display[i], "\r"))
			}
		}
		return ruleMatchResult{Hit: true, Evidence: strings.Join(found, "\n"), Keywords: found}
	case "contains_any":
		parts := strings.Split(needle, "\n")
		display := strings.Split(pattern, "\n")
		found := make([]string, 0, len(parts))
		for i, p := range parts {
			p = strings.TrimRight(p, "\r")
			if p == "" {
				continue
			}
			if strings.Contains(hay, p) {
				if i < len(display) {
					found = append(found, strings.TrimRight(display[i], "\r"))
				}
			}
		}
		if len(found) == 0 {
			return ruleMatchResult{}
		}
		return ruleMatchResult{Hit: true, Evidence: strings.Join(found, "\n"), Keywords: found}
	case "length_gt", "length_lt", "length_gte", "length_lte":
		n, err := strconv.Atoi(strings.TrimSpace(pattern))
		if err != nil {
			return ruleMatchResult{}
		}
		var hit bool
		switch condition {
		case "length_gt":
			hit = len(src) > n
		case "length_lt":
			hit = len(src) < n
		case "length_gte":
			hit = len(src) >= n
		default:
			hit = len(src) <= n
		}
		if !hit {
			return ruleMatchResult{}
		}
		return ruleMatchResult{Hit: true, Evidence: strconv.Itoa(len(src))}
	default:
		if strings.Contains(hay, needle) {
			return ruleMatchResult{Hit: true, Evidence: pattern, Keywords: []string{pattern}}
		}
		return ruleMatchResult{}
	}
}

// ── 返回包类型要求（2026-10-29）──────────────────────────────────────────────
//
// ResponseType：""=不判断；json=必须是 JSON；html=必须是 HTML；binary=必须是二进制数据。
// 判定顺序：Content-Type 明确时以它为准（避免 text/plain 的 JSON 误判）；
// Content-Type 缺失时才嗅探响应体。只对依赖响应包的判据生效
// （text/regex/hex/status/默认），time/oob/expr/similarity 在 evalSingleRule 更早的分支返回，不会到这里。

// responseTypeMatches 响应包是否满足规则要求的类型。
func responseTypeMatches(want string, resp *T.HttpResponse) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" || resp == nil {
		return true
	}
	ctype := responseContentType(resp)
	switch want {
	case "json":
		if ctype != "" {
			return strings.Contains(ctype, "json")
		}
		return looksLikeJSON(resp.Body)
	case "html":
		if ctype != "" {
			return strings.Contains(ctype, "html")
		}
		return looksLikeHTML(resp.Body)
	case "binary":
		if ctype != "" {
			return !isTextualContentType(ctype)
		}
		return looksLikeBinary(resp.Body)
	}
	return true // 未知要求不做限制（向前兼容）
}

// 达到 Content-Type 头的值（小写）。Headers 是 map[string][]string（key 大小写不确定），
// HeadersMap 是快速索引（key 同样不保证小写），两处都查。
func responseContentType(resp *T.HttpResponse) string {
	for k, vs := range resp.Headers {
		if strings.EqualFold(k, "Content-Type") && len(vs) > 0 {
			return strings.ToLower(strings.TrimSpace(vs[0]))
		}
	}
	for k, v := range resp.HeadersMap {
		if strings.EqualFold(k, "Content-Type") {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

// 文本型 Content-Type：二进制要求下这些不算 binary。
func isTextualContentType(ctype string) bool {
	for _, k := range []string{"text/", "json", "xml", "javascript", "ecmascript", "x-www-form-urlencoded", "html"} {
		if strings.Contains(ctype, k) {
			return true
		}
	}
	return false
}

func looksLikeJSON(body []byte) bool {
	b := bytes.TrimSpace(body)
	return len(b) > 0 && (b[0] == '{' || b[0] == '[') && json.Valid(b)
}

// 只看前 2KB：大型页面不需要整体扫描，<html/<!doctype 一定出现在开头区域。
func looksLikeHTML(body []byte) bool {
	head := body
	if len(head) > 2048 {
		head = head[:2048]
	}
	lower := bytes.ToLower(head)
	return bytes.Contains(lower, []byte("<html")) || bytes.Contains(lower, []byte("<!doctype html"))
}

// 无 Content-Type 时的二进制嗅探：含 NUL 或不是合法 UTF-8。
func looksLikeBinary(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	return bytes.IndexByte(body, 0) >= 0 || !utf8.Valid(body)
}

// matchRegex 正则匹配。
//
// 编译失败包成 staticRegexCompileErr：调用方（evalMatchRules）据此区分"模版自己写的正则写错了"
// （响亮报错）与"依赖响应数据的求值失败"（按不命中、只记 Debug）——两边都用 ERROR 会把
// "目标没这个漏洞"刷成一片红色失败日志（用户实测）。
//
// 判定留痕：命中时证据取**正则实际匹配到的子串**（不是正则本身）——"规则匹配到什么内容"问的就是它。
func (s *Scanner) matchRegex(src, pattern, condition string) (ruleMatchResult, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ruleMatchResult{}, staticRegexCompileErr{err: fmt.Errorf("正则表达式编译失败 [%s]: %w", pattern, err)}
	}
	matched := re.MatchString(src)
	switch condition {
	case "not_match", "not_contains":
		return ruleMatchResult{Hit: !matched}, nil
	}
	if !matched {
		return ruleMatchResult{}, nil
	}
	ev := re.FindString(src)
	var kws []string
	if strings.TrimSpace(ev) != "" {
		kws = []string{ev}
	}
	return ruleMatchResult{Hit: true, Evidence: ev, Keywords: kws}, nil
}

// matchHex 十六进制字节匹配（pattern 为十六进制字符串，如 "deadbeef"）
//
// 判定留痕：证据把命中字节渲染成可读文本（全为可打印文本时），否则回退 hex 串；
// 只有可读文本才同时作为"高亮关键字"（hex 串在响应文本里搜不到，拿去高亮没有意义）。
func (s *Scanner) matchHex(srcBytes []byte, pattern, condition string) (ruleMatchResult, error) {
	cleanPattern := strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "").Replace(pattern)
	patBytes, err := hex.DecodeString(cleanPattern)
	if err != nil {
		return ruleMatchResult{}, fmt.Errorf("十六进制解码失败 [%s]: %w", pattern, err)
	}
	found := containsBytes(srcBytes, patBytes)
	switch condition {
	case "not_contains":
		return ruleMatchResult{Hit: !found}, nil
	}
	if !found {
		return ruleMatchResult{}, nil
	}
	ev := renderBytesEvidence(patBytes)
	var kws []string
	if utf8.Valid(patBytes) && isPrintableText(patBytes) {
		kws = []string{ev}
	}
	return ruleMatchResult{Hit: true, Evidence: ev, Keywords: kws}, nil
}

// renderBytesEvidence 把命中的字节序列渲染成可读证据
func renderBytesEvidence(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) && isPrintableText(b) {
		return string(b)
	}
	return hex.EncodeToString(b)
}

// isPrintableText 是否全为可打印文本（含中文等宽字符；制表/换行按可打印处理）
func isPrintableText(b []byte) bool {
	for _, r := range string(b) {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// containsBytes 判断 haystack 中是否包含 needle 字节序列
func containsBytes(haystack, needle []byte) bool {
	if len(needle) == 0 {
		return true
	}
	if len(needle) > len(haystack) {
		return false
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		if string(haystack[i:i+len(needle)]) == string(needle) {
			return true
		}
	}
	return false
}
