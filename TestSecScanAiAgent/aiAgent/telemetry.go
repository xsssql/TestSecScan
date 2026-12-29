package aiAgent

import (
	"sort"
	"strings"
)

// ============================================================================
// telemetry —— 上下文遥测细化 + 结果卡（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R5）
// ============================================================================
// 借鉴 ARTEX llmrec/context_telemetry.go 与结果卡（/api/tasks/{id}/outcome）：
//   - 每次 LLM 调用按**段**记录字节份额（系统提示 / 管理员提示词 / 工具结果 / 助手 / 用户），
//     事后能回答"输入 token 花在哪"。ARTEX 的 fixture 里工具结果占输入 46%——这正是阶段 3
//     "插入时溢出"的依据，这里把数据攒出来供 TestSecScan 自己核对；
//   - 会话结束时产出一张结果卡（outcome）：工具调用数、被拒调用及原因分类、溢出次数、
//     est_tokens 的 p50/p90/p99、最后一轮工具结果占比、台账里假设开闭与覆盖面结果。
// 只记长度与计数，不记内容。随 StepsJSON 导出（contextUsage 每轮一条、outcome 一张），
// 全部 omitempty；是阶段 10 评测的数据来源，GUI 暂不渲染。
// ============================================================================

// outcomeCounter 会话内的计数器（随会话存活，受 s.mu 保护）
type outcomeCounter struct {
	ToolCalls    int                    `json:"toolCalls"`
	DeniedBy     map[string]int         `json:"deniedBy,omitempty"` // 被拒工具调用的原因分类 → 次数
	SpillCount   int                    `json:"spillCount,omitempty"`
	SkillsLoaded []string               `json:"skillsLoaded,omitempty"`
	ByModel      map[string]*modelUsage `json:"byModel,omitempty"` // 按模型拆分的 LLM 用量（第三轮 T7，2026-12-19）
}

// modelUsage 单个模型的调用用量（借鉴 ARTEX db/llm_usage.go 的逐次记账：失败也记）
type modelUsage struct {
	Calls    int `json:"calls"`              // 调用次数（含失败）
	Failures int `json:"failures,omitempty"` // 其中失败次数
	Tokens   int `json:"tokens,omitempty"`   // 成功调用返回的 token 合计
}

func newOutcomeCounter() *outcomeCounter {
	return &outcomeCounter{DeniedBy: map[string]int{}, ByModel: map[string]*modelUsage{}}
}

// noteModelUsage 一次 LLM 调用结束：按模型累计调用数 / 失败数 / token（失败调用 token 为 0 也记一次）
func (s *Session) noteModelUsage(model string, tokens int, failed bool) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = "(unknown)"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outcome == nil {
		s.outcome = newOutcomeCounter()
	}
	if s.outcome.ByModel == nil {
		s.outcome.ByModel = map[string]*modelUsage{}
	}
	m := s.outcome.ByModel[model]
	if m == nil {
		m = &modelUsage{}
		s.outcome.ByModel[model] = m
	}
	m.Calls++
	if failed {
		m.Failures++
		return
	}
	m.Tokens += tokens
}

// noteToolCall 一次工具调用结束：计数并按输出分类拒绝原因
func (s *Session) noteToolCall(res ToolResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outcome == nil {
		s.outcome = newOutcomeCounter()
	}
	s.outcome.ToolCalls++
	if res.Success {
		return
	}
	if k := deniedKind(res.Output); k != "" {
		s.outcome.DeniedBy[k]++
	}
}

// noteSpill 工具结果在插入上下文时被溢出一次
func (s *Session) noteSpill() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outcome == nil {
		s.outcome = newOutcomeCounter()
	}
	s.outcome.SpillCount++
}

// noteSkillLoaded load_skill 取回过一个技能
func (s *Session) noteSkillLoaded(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outcome == nil {
		s.outcome = newOutcomeCounter()
	}
	for _, n := range s.outcome.SkillsLoaded {
		if n == name {
			return
		}
	}
	s.outcome.SkillsLoaded = append(s.outcome.SkillsLoaded, name)
}

// deniedKind 由失败的工具输出判断是不是"被拒绝"及原因（空串 = 普通失败，不算拒绝）
func deniedKind(output string) string {
	switch {
	case strings.Contains(output, "平台管控"), strings.Contains(output, "授权范围"), strings.Contains(output, "白名单拦截"):
		return "scope"
	case strings.Contains(output, "扫描过滤"):
		return "scan_filter"
	case strings.Contains(output, "内置安全基线"), strings.Contains(output, "破坏性"):
		return "destructive"
	case strings.Contains(output, "权限"), strings.Contains(output, "确认"):
		return "perm_or_confirm"
	case strings.Contains(output, "恒定"), strings.Contains(output, "重复"), strings.Contains(output, "停滞"):
		return "loop_guard"
	}
	return ""
}

// contextSections 当前消息数组各段的字节量（不记内容）
type contextSections struct {
	System, Prompt, ToolResult, Assistant, User int
}

func contextSectionsOf(msgs []chatMessage) contextSections {
	var c contextSections
	for i := range msgs {
		n := len(msgs[i].Content)
		for _, tc := range msgs[i].ToolCalls {
			n += len(tc.Function.Arguments)
		}
		switch msgs[i].Role {
		case "system":
			c.System += n
		case "assistant":
			c.Assistant += n
		case "user":
			c.User += n
		default: // tool
			c.ToolResult += n
		}
	}
	return c
}

// percentiles 有序统计的 p50/p90/p99（样本少于 4 个时原样返回最大值，不外推）
func percentiles(vals []int) (p50, p90, p99 int) {
	if len(vals) == 0 {
		return 0, 0, 0
	}
	sorted := append([]int(nil), vals...)
	sort.Ints(sorted)
	at := func(q float64) int {
		i := int(q*float64(len(sorted)+1)) - 1
		if i < 0 {
			i = 0
		}
		if i >= len(sorted) {
			i = len(sorted) - 1
		}
		return sorted[i]
	}
	return at(0.50), at(0.90), at(0.99)
}

// outcomeSummary 结果卡：计数器 + 上下文分位数 + 台账开闭统计。没有任何数据时返回 nil
func (s *Session) outcomeSummary(ctxUsage []map[string]any, lg *reasoningLedger) map[string]any {
	s.mu.Lock()
	oc := s.outcome
	var lgSnap *ledgerExport
	if lg != nil {
		l := lg.snapshot()
		lgSnap = &l
	}
	s.mu.Unlock()
	if oc == nil && len(ctxUsage) == 0 && lgSnap == nil {
		return nil
	}
	out := map[string]any{}
	toolCalls, denied, spill := 0, map[string]int{}, 0
	if oc != nil {
		toolCalls, denied, spill = oc.ToolCalls, oc.DeniedBy, oc.SpillCount
		if len(oc.SkillsLoaded) > 0 {
			out["skillsLoaded"] = append([]string(nil), oc.SkillsLoaded...)
		}
	}
	out["toolCalls"] = toolCalls
	if len(denied) > 0 {
		out["deniedBy"] = denied
		deniedTotal := 0
		for _, n := range denied {
			deniedTotal += n
		}
		out["deniedTotal"] = deniedTotal
	}
	if spill > 0 {
		out["spillCount"] = spill
	}
	// 按模型拆分的用量（模型名排序，输出稳定）
	if oc != nil && len(oc.ByModel) > 0 {
		names := make([]string, 0, len(oc.ByModel))
		for name := range oc.ByModel {
			names = append(names, name)
		}
		sort.Strings(names)
		byModel := map[string]modelUsage{}
		for _, name := range names {
			byModel[name] = *oc.ByModel[name]
		}
		out["byModel"] = byModel
	}
	if len(ctxUsage) > 0 {
		est := make([]int, 0, len(ctxUsage))
		last := ctxUsage[len(ctxUsage)-1]
		for _, u := range ctxUsage {
			if v, ok := u["est_tokens"].(int); ok {
				est = append(est, v)
			}
		}
		p50, p90, p99 := percentiles(est)
		out["estTokens"] = map[string]int{"p50": p50, "p90": p90, "p99": p99, "max": est[len(est)-1]}
		out["llmCalls"] = len(ctxUsage)
		// 最后一轮工具结果占输入字节的比例（百分比）
		tr, _ := last["tool_result_bytes"].(int)
		total := 0
		for _, k := range []string{"system_bytes", "prompt_bytes", "tool_result_bytes", "assistant_bytes", "user_bytes"} {
			if v, ok := last[k].(int); ok {
				total += v
			}
		}
		if total > 0 {
			out["lastToolResultSharePct"] = tr * 100 / total
		}
	}
	if lgSnap != nil {
		open := 0
		for _, h := range lgSnap.Hypotheses {
			if h.Status == hypOpen {
				open++
			}
		}
		hs := map[string]int{"open": open, "closed": len(lgSnap.Hypotheses) - open}
		out["hypotheses"] = hs
		if len(lgSnap.Coverage) > 0 {
			cov := map[string]int{}
			for _, c := range lgSnap.Coverage {
				cov[c.Outcome]++
			}
			out["coverage"] = cov
		}
		out["facts"] = lgSnap.FactCount
		if lgSnap.Unverified > 0 {
			out["unverifiedFacts"] = lgSnap.Unverified
		}
	}
	return out
}
