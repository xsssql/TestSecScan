package aiAgent

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// ledger —— 推理台账（2026-12-19 新增，借鉴 ARTEX「探索图」的事实/假设/覆盖模型）
// ============================================================================
// 背景：此前的 ReAct 循环里，模型"在想什么、试过什么、为什么放弃"只存在于对话历史中——
// 上下文一裁剪、模型一切换就全丢；负结果（"这个参数不可注入"）没有落点，模型反复重测
// 同一个点；"路由空间已穷尽"这类结论随口就说，没有任何凭据。
//
// 本台账把三样东西变成会话内可校验、可导出、裁剪不丢的结构（纯内存，随 StepsJson 导出）：
//   - 事实 Fact：观察到的肯定/否定/受阻/未完成结果，证据由**服务端**对照观察日志校验；
//   - 假设 Hypothesis：开 → 关（带原因），重开必须给新证据；
//   - 覆盖 Coverage：surface × 风险类别 一格，结论必须引用事实。
//
// 设计原则（ARTEX 的核心启示）：**检查进写路径，不进提示词**——校验在工具执行器里做，
// 拒绝文案永远告诉模型下一步怎么做。
// 方案全文：TestSecVulnService/md/AI-ARTEX融合设计方案.md（阶段 1）。
// ============================================================================

// 台账各集合上限与阈值（防失控；超出丢弃最早的）
const (
	ledgerMaxFacts       = 200
	ledgerMaxHypotheses  = 60
	ledgerMaxCoverage    = 300
	ledgerEvidenceMinRun = 10 // 证据行最短字符数（再短起不到"逐字引用"的约束作用）
	ledgerEvidenceMaxLin = 20
	ledgerBriefEveryStep = 8 // 态势面板每隔多少轮注入一次
	// ledgerExhaustMinChecks 穷尽声明至少要满足的检查项数（五项里至少三项）
	ledgerExhaustMinChecks = 3
)

// 事实置信度 / 来源 / 结果 取值
const (
	factConfObserved = "observed"
	factConfInferred = "inferred"

	factSrcTarget   = "target_response"
	factSrcTool     = "tool_output"
	factSrcOperator = "operator_input"
	factSrcInfer    = "inference"

	factOutVerified   = "verified"
	factOutNegative   = "negative"
	factOutBlocked    = "blocked"
	factOutIncomplete = "incomplete"

	hypOpen   = "open"
	hypClosed = "closed"

	hypCloseConfirmed = "confirmed"
	hypCloseRefuted   = "refuted"
	hypCloseBlocked   = "blocked"
	hypCloseExhausted = "exhausted"
	hypCloseAbandoned = "abandoned"

	covReported      = "reported"
	covNoIssue       = "no_issue_found"
	covRuledOut      = "ruled_out"
	covNotApplicable = "not_applicable"
	covNeedsFollowUp = "needs_follow_up"
)

// factScope 否定结论的作用域——防止"匿名 GET 403"把 admin 角色和 POST 方法一起关掉
type factScope struct {
	Host       string   `json:"host,omitempty"`
	Path       string   `json:"path,omitempty"`
	Method     string   `json:"method,omitempty"`
	Actor      string   `json:"actor,omitempty"`
	StatusCode int      `json:"status_code,omitempty"`
	Untested   []string `json:"untested,omitempty"`
}

// ledgerFact 观察事实
type ledgerFact struct {
	ID           string     `json:"id"`
	Summary      string     `json:"summary"`
	Detail       string     `json:"detail,omitempty"`
	Evidence     []string   `json:"evidence,omitempty"`
	Confidence   string     `json:"confidence"`
	Source       string     `json:"source"`
	Outcome      string     `json:"outcome"`
	Scope        *factScope `json:"scope,omitempty"`
	HypothesisID string     `json:"hypothesis_id,omitempty"`
	Step         int        `json:"step"`
	// Verified 服务端判定：全部证据行都在本会话观察日志的工具输出里逐字找到。
	// 为 false 时 Confidence/Source 已被强制降级为 inferred/inference。
	Verified bool   `json:"verified"`
	Note     string `json:"note,omitempty"` // 校验说明（哪一行没找到 / 是否只是回显）
	At       string `json:"at"`
}

// ledgerHypothesis 假设
type ledgerHypothesis struct {
	ID           string   `json:"id"`
	Statement    string   `json:"statement"`
	Direction    string   `json:"direction,omitempty"` // 归一化端点模式，用于"已关闭假设的变体"匹配
	Status       string   `json:"status"`
	CloseReason  string   `json:"close_reason,omitempty"`
	ReopenReason string   `json:"reopen_reason,omitempty"`
	NewEvidence  string   `json:"new_evidence,omitempty"`
	FactIDs      []string `json:"fact_ids,omitempty"`
	// ExhaustArtifact 以"穷尽"为由关闭时必须附的发现清单（见 ledger_gate.go）
	ExhaustArtifact *discoveryArtifact `json:"exhaust_artifact,omitempty"`
	StepOpened      int                `json:"step_opened"`
	StepClosed      int                `json:"step_closed,omitempty"`
}

// ledgerCoverage 覆盖格
type ledgerCoverage struct {
	Surface     string `json:"surface"`
	RiskClass   string `json:"risk_class"`
	Outcome     string `json:"outcome"`
	EvidenceRef string `json:"evidence_ref,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Step        int    `json:"step"`
}

// ledgerExport StepsJson 里的台账快照（GUI 回放 / 人工审计用）
type ledgerExport struct {
	Facts      []ledgerFact       `json:"facts"`
	Hypotheses []ledgerHypothesis `json:"hypotheses"`
	Coverage   []ledgerCoverage   `json:"coverage"`
	FactCount  int                `json:"fact_count"`
	Unverified int                `json:"unverified_facts"`
	BlindSpots int                `json:"blind_spots"`
}

// evidenceVerifier 证据校验回调：lines 为清洗后的证据行，返回是否全部在观察日志中找到及说明。
// 生产实现见 ledger_observe.go；单测可替换。
type evidenceVerifier func(lines []string) (ok bool, note string)

// reasoningLedger 会话推理台账（自带锁；不依赖 Session.mu，避免锁序问题）
type reasoningLedger struct {
	mu          sync.Mutex
	facts       []ledgerFact
	hyps        []ledgerHypothesis
	coverage    map[string]ledgerCoverage // key = surface‡riskClass
	covOrder    []string
	seqFact     int
	seqHyp      int
	lastChanged int // 最近一次有新增事实/覆盖/假设的轮次（阶段 2 停滞检测用）
}

func newReasoningLedger() *reasoningLedger {
	return &reasoningLedger{coverage: make(map[string]ledgerCoverage)}
}

func ledgerNow() string { return time.Now().Format("15:04:05") }

// ledgerMode 台账模式接线点：on=记录+注入面板；shadow=只记录不注入；off=不启用。
// 当前固定 on（台账为空时面板不注入，无额外 token 开销）；后续接入 AiAgentRunConfig。
func (s *Session) ledgerMode() string {
	return "on"
}

// getLedger 懒加载台账（单测直接构造 Session 时也能用）
func (s *Session) getLedger() *reasoningLedger {
	s.mu.Lock()
	if s.ledger == nil {
		s.ledger = newReasoningLedger()
	}
	l := s.ledger
	s.mu.Unlock()
	return l
}

// ---------------------------------------------------------------------------
// 事实
// ---------------------------------------------------------------------------

// addFact 记录事实并做服务端证据校验。verify 为 nil 时不校验（视为通过）。
func (l *reasoningLedger) addFact(f ledgerFact, step int, verify evidenceVerifier) (ledgerFact, string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.seqFact++
	f.ID = fmt.Sprintf("f-%04d", l.seqFact)
	f.Step = step
	f.At = ledgerNow()
	f.Summary = strings.TrimSpace(f.Summary)
	f.Detail = strings.TrimSpace(f.Detail)
	f.Confidence = ledgerEnum(f.Confidence, factConfObserved, factConfInferred)
	f.Source = ledgerEnum(f.Source, factSrcTool, factSrcTarget, factSrcOperator, factSrcInfer)
	f.Outcome = ledgerEnum(f.Outcome, factOutIncomplete, factOutVerified, factOutNegative, factOutBlocked)
	f.Evidence = ledgerCleanEvidence(f.Evidence)
	f.Note = ""

	switch {
	case len(f.Evidence) == 0:
		// 没给证据：不能声称"观察到"，一律按推断处理
		f.Verified = false
		f.Confidence, f.Source = factConfInferred, factSrcInfer
		f.Note = "未提供逐字证据，已按推断（inferred）记录"
	case verify != nil:
		f.Verified, f.Note = verify(f.Evidence)
		if !f.Verified {
			f.Confidence, f.Source = factConfInferred, factSrcInfer
		}
	default:
		f.Verified = true
	}

	if hid := strings.TrimSpace(f.HypothesisID); hid != "" {
		f.HypothesisID = hid
		for i := range l.hyps {
			if l.hyps[i].ID == hid {
				l.hyps[i].FactIDs = append(l.hyps[i].FactIDs, f.ID)
			}
		}
	}
	l.facts = append(l.facts, f)
	if len(l.facts) > ledgerMaxFacts {
		l.facts = l.facts[len(l.facts)-ledgerMaxFacts:]
	}
	l.lastChanged = step
	return f, factReceipt(f)
}

// addSystemFact 系统自动写入的事实（恒定门等确定性检测器用），不经证据校验
func (l *reasoningLedger) addSystemFact(summary, detail string, step int) string {
	f, _ := l.addFact(ledgerFact{
		Summary: summary, Detail: detail,
		Confidence: factConfObserved, Source: factSrcTool, Outcome: factOutVerified,
		Evidence: []string{"system-detector:" + summary},
	}, step, nil)
	return f.ID
}

// factReceipt 给模型的回执
func factReceipt(f ledgerFact) string {
	if len(f.Evidence) == 0 {
		return fmt.Sprintf("已记录事实 %s（%s；%s）。", f.ID, f.Outcome, f.Note)
	}
	if f.Verified {
		return fmt.Sprintf("已记录事实 %s（%s，证据已经服务端核验：%s）。", f.ID, f.Outcome, f.Confidence)
	}
	return fmt.Sprintf("已记录事实 %s（%s）。注意：%s。证据必须**逐字**复制自工具输出（不要改写/概括），否则只能按推断记录。", f.ID, f.Outcome, f.Note)
}

func (l *reasoningLedger) factByID(id string) (ledgerFact, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, f := range l.facts {
		if f.ID == id {
			return f, true
		}
	}
	return ledgerFact{}, false
}

func isBlindSpot(f ledgerFact) bool {
	return f.Outcome == factOutNegative && f.Scope != nil && len(f.Scope.Untested) > 0
}

// ---------------------------------------------------------------------------
// 假设
// ---------------------------------------------------------------------------

// upsertHypothesis 新建 / 更新 / 关闭 / 重开假设。返回 (假设 ID, 给模型的回执, 是否成功)
func (l *reasoningLedger) upsertHypothesis(h ledgerHypothesis, step int) (string, string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	h.Statement = strings.TrimSpace(h.Statement)
	h.Direction = normalizeDirection(h.Direction)
	h.CloseReason = ledgerEnum(h.CloseReason, "", hypCloseConfirmed, hypCloseRefuted, hypCloseBlocked, hypCloseExhausted, hypCloseAbandoned)
	h.NewEvidence = strings.TrimSpace(h.NewEvidence)
	h.ReopenReason = strings.TrimSpace(h.ReopenReason)
	h.Status = ledgerEnum(h.Status, hypOpen, hypOpen, hypClosed)
	h.ID = strings.TrimSpace(h.ID)

	if h.ID != "" {
		idx := -1
		for i := range l.hyps {
			if l.hyps[i].ID == h.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return "", "假设 " + h.ID + " 不存在。新建假设请不要带 id。", false
		}
		cur := l.hyps[idx]

		switch {
		case cur.Status == hypClosed && h.Status == hypOpen:
			// 重开契约：必须同时给出新证据与重开理由
			if h.NewEvidence == "" || h.ReopenReason == "" {
				return cur.ID, "假设 " + cur.ID + " 已关闭（原因：" + cur.CloseReason + "）。要重开必须同时提供 new_evidence（新观察到的证据）与 reopen_reason（为什么之前关闭的理由不再成立）；" +
					"还缺：" + ledgerMissingNames(map[string]bool{"new_evidence": h.NewEvidence == "", "reopen_reason": h.ReopenReason == ""}) +
					"。没有新证据就换一条机制不同的新假设，或调用 finish。", false
			}
			cur.Status = hypOpen
			cur.CloseReason, cur.ExhaustArtifact = "", nil
			cur.StepClosed = 0
			cur.ReopenReason, cur.NewEvidence = h.ReopenReason, h.NewEvidence
			l.hyps[idx] = cur
			l.lastChanged = step
			return cur.ID, fmt.Sprintf("已重开假设 %s（%s）。理由：%s", cur.ID, cur.Statement, h.ReopenReason), true

		case cur.Status == hypClosed && h.Status == hypClosed:
			return cur.ID, "假设 " + cur.ID + " 已经是关闭状态，无需重复关闭。", true

		case h.Status == hypClosed:
			if h.CloseReason == "" {
				return cur.ID, "关闭假设必须给 close_reason（confirmed=证实/refuted=证伪/blocked=受阻/exhausted=已穷尽/abandoned=主动放弃）。", false
			}
			if h.CloseReason == hypCloseExhausted {
				// 发现清单可以随本次调用传入，也可以此前经 action=exhausted 挂到假设上
				art := h.ExhaustArtifact
				if art == nil {
					art = cur.ExhaustArtifact
				}
				if art == nil {
					return cur.ID, "以「exhausted（已穷尽）」关闭假设前，必须先用 action=exhausted 登记发现清单" +
						"（字典运行≥50 条、嵌套路径、参数、方法矩阵、静态文档审阅，五项至少满足三项）。没做过这些就改用 abandoned 或 refuted，不要声称穷尽。", false
				}
				if miss := art.MissingChecks(); len(miss) > discoveryCheckCount-ledgerExhaustMinChecks {
					return cur.ID, "发现清单不完整，缺：" + strings.Join(miss, "、") + "。补做这些检查后再声称穷尽，或改用 close_reason=abandoned。", false
				}
				cur.ExhaustArtifact = art
			} else {
				cur.ExhaustArtifact = nil
			}
			cur.Status = hypClosed
			cur.CloseReason = h.CloseReason
			cur.StepClosed = step
			l.hyps[idx] = cur
			l.lastChanged = step
			return cur.ID, fmt.Sprintf("已关闭假设 %s（原因：%s）。", cur.ID, cur.CloseReason), true

		default:
			cur.Statement = firstNonEmpty(h.Statement, cur.Statement)
			cur.Direction = firstNonEmpty(h.Direction, cur.Direction)
			l.hyps[idx] = cur
			return cur.ID, "已更新假设 " + cur.ID, true
		}
	}

	// ── 新建 ──
	if h.Statement == "" {
		return "", "新建假设必须给 statement（一句话说明你怀疑什么、准备怎么验证）。", false
	}
	if h.Direction != "" {
		for _, cur := range l.hyps {
			if cur.Status == hypClosed && cur.Direction == h.Direction {
				return cur.ID, "同方向（" + cur.Direction + "）的假设 " + cur.ID + " 已关闭（原因：" + cur.CloseReason + "）。" +
					"若你有**新证据**，请带 id=" + cur.ID + "、status=open、new_evidence、reopen_reason 重开它；否则换一条机制不同的方向。", false
			}
		}
	}
	if h.Status == hypClosed {
		return "", "新建的假设不能直接是 closed；请先 open，验证后再关闭。", false
	}
	l.seqHyp++
	h.ID = fmt.Sprintf("h-%04d", l.seqHyp)
	h.Status = hypOpen
	h.StepOpened = step
	h.ExhaustArtifact = nil
	l.hyps = append(l.hyps, h)
	if len(l.hyps) > ledgerMaxHypotheses {
		l.hyps = l.hyps[len(l.hyps)-ledgerMaxHypotheses:]
	}
	l.lastChanged = step
	return h.ID, fmt.Sprintf("已记录假设 %s（%s）。验证后请带 id 关闭它并写 close_reason。", h.ID, h.Statement), true
}

func (l *reasoningLedger) openHypotheses() []ledgerHypothesis {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]ledgerHypothesis, 0, len(l.hyps))
	for _, h := range l.hyps {
		if h.Status == hypOpen {
			out = append(out, h)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// 覆盖
// ---------------------------------------------------------------------------

func covKey(surface, risk string) string { return surface + "‡" + risk }

// recordCoverage 写覆盖格。no_issue_found 必须引用已存在的否定/已验证事实
func (l *reasoningLedger) recordCoverage(c ledgerCoverage, step int) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	c.Surface = normalizeDirection(c.Surface)
	c.RiskClass = strings.ToLower(strings.TrimSpace(c.RiskClass))
	c.Outcome = ledgerEnum(c.Outcome, "", covReported, covNoIssue, covRuledOut, covNotApplicable, covNeedsFollowUp)
	c.EvidenceRef = strings.TrimSpace(c.EvidenceRef)
	c.Reason = strings.TrimSpace(c.Reason)
	c.Step = step
	if c.Surface == "" || c.RiskClass == "" {
		return "覆盖记录必须给 surface（host+路径）与 risk_class（如 sqli/xss/cmdi/ssrf/traversal/upload/idor/authn/authz/info_leak/misconfig/business_logic）。", false
	}
	if c.Outcome == "" {
		return "覆盖记录必须给 outcome（reported/no_issue_found/ruled_out/not_applicable/needs_follow_up）。", false
	}
	if c.Outcome == covNoIssue || c.Outcome == covRuledOut {
		if c.EvidenceRef == "" {
			return "outcome=" + c.Outcome + " 必须带 evidence_ref 指向一条已记录的**否定或已验证**事实——" +
				"先用 action=fact 记录你测了什么、结果如何（outcome=negative，并在 scope.untested 写明没测的维度），再引用它。", false
		}
		idx := -1
		for i := range l.facts {
			if l.facts[i].ID == c.EvidenceRef {
				idx = i
				break
			}
		}
		if idx < 0 {
			return "evidence_ref 指向的事实 " + c.EvidenceRef + " 不存在。", false
		}
		if f := l.facts[idx]; f.Outcome != factOutNegative && f.Outcome != factOutVerified {
			return "evidence_ref 指向的事实 " + c.EvidenceRef + " 的 outcome 是 " + f.Outcome + "，不能支撑「没发现问题」的结论。", false
		}
	}
	key := covKey(c.Surface, c.RiskClass)
	if _, ok := l.coverage[key]; !ok {
		l.covOrder = append(l.covOrder, key)
	}
	l.coverage[key] = c
	if len(l.covOrder) > ledgerMaxCoverage {
		delete(l.coverage, l.covOrder[0])
		l.covOrder = l.covOrder[1:]
	}
	l.lastChanged = step
	return fmt.Sprintf("已记录覆盖：%s × %s = %s", c.Surface, c.RiskClass, c.Outcome), true
}

func (l *reasoningLedger) coverageList() []ledgerCoverage {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]ledgerCoverage, 0, len(l.covOrder))
	for _, k := range l.covOrder {
		out = append(out, l.coverage[k])
	}
	return out
}

// ---------------------------------------------------------------------------
// 快照与工具函数
// ---------------------------------------------------------------------------

// snapshot 导出快照
func (l *reasoningLedger) snapshot() ledgerExport {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := ledgerExport{
		Facts:      append([]ledgerFact(nil), l.facts...),
		Hypotheses: append([]ledgerHypothesis(nil), l.hyps...),
	}
	for _, k := range l.covOrder {
		out.Coverage = append(out.Coverage, l.coverage[k])
	}
	for _, f := range l.facts {
		out.FactCount++
		if !f.Verified {
			out.Unverified++
		}
		if isBlindSpot(f) {
			out.BlindSpots++
		}
	}
	return out
}

// lastChangedStep 最近一次有新增的轮次（停滞检测用）
func (l *reasoningLedger) lastChangedStep() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lastChanged
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func ledgerMissingNames(m map[string]bool) string {
	names := make([]string, 0, len(m))
	for k, missing := range m {
		if missing {
			names = append(names, k)
		}
	}
	if len(names) == 0 {
		return "无"
	}
	sort.Strings(names)
	return strings.Join(names, "、")
}

// ledgerEnum 取值归一（空值/非法值回退 def；def 为空时非法值也归空）
func ledgerEnum(v, def string, allowed ...string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return def
	}
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

// ledgerCleanEvidence 证据行清洗：去首尾空白、丢弃过短与重复行、限行数
func ledgerCleanEvidence(lines []string) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]bool{}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if len([]rune(line)) < ledgerEvidenceMinRun || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
		if len(out) >= ledgerEvidenceMaxLin {
			break
		}
	}
	return out
}

// normalizeDirection 端点方向归一：去 scheme、小写、去 query/fragment、数字串折叠为 N
func normalizeDirection(in string) string {
	s := strings.ToLower(strings.TrimSpace(in))
	if s == "" {
		return ""
	}
	for _, p := range []string{"https://", "http://"} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimPrefix(s, p)
		}
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	var sb strings.Builder
	inNum := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			if !inNum {
				sb.WriteByte('N')
			}
			inNum = true
			continue
		}
		inNum = false
		sb.WriteRune(r)
	}
	return strings.TrimSuffix(sb.String(), "/")
}
