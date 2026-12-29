package aiAgent

// ============================================================================
// propose_plan —— 多方案选择工具（2026-12-27，「变更前确认」模式的配套）
// ============================================================================
// 用户诉求：变更前不要只给一个"同意 / 拒绝"，而是让 AI 先给出多个方案（推荐的排第一），
// 由用户挑选。本工具把候选方案以 confirm_request 事件（带 Options）推到 GUI 弹窗，
// 阻塞等待用户选择，把"选了哪个"作为工具结果交还给模型。
//
// 任何模式下模型都可主动调用（比如拿不准破坏性大小时）；
// 「变更前确认」模式下是**强制**的：变更类动作（PermConfirm）在用户选定方案前会被拦下
//（见 Agent.go 的沙盒裁决），模型必须先走本工具。

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	planMinOptions = 2
	planMaxOptions = 4
	planMaxField   = 600 // 单个方案的 detail / risk 文本上限
)

func proposePlanTool() *Tool {
	return &Tool{
		Name: "propose_plan",
		Description: "向用户提供多个可选方案并等待其选择（弹窗里逐个列出，推荐方案排在第一位并默认选中）。\n" +
			"【何时用】接下来的动作会改变目标或环境状态（写入、上传、利用、删除、创建账号等），" +
			"或存在破坏性大小不同的多种做法时。会话处于「变更前确认」模式时**必须**先调用本工具，" +
			"否则变更类动作会被拒绝。\n" +
			"【怎么写】给 2~4 个真正不同的方案（不是同一做法换措辞），每个写清做法、影响范围、风险与能否回滚；" +
			"把最稳妥且能达到目的的那个标为 recommended。用户选定后按该方案执行。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"goal": map[string]any{"type": "string", "description": "这次要达成什么（一句话）"},
				"options": map[string]any{
					"type":        "array",
					"minItems":    planMinOptions,
					"maxItems":    planMaxOptions,
					"description": "候选方案，2~4 个；推荐的排第一并标 recommended=true",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"title":       map[string]any{"type": "string", "description": "方案名（一句话）"},
							"detail":      map[string]any{"type": "string", "description": "做法与影响范围"},
							"risk":        map[string]any{"type": "string", "description": "风险与可回滚性"},
							"recommended": map[string]any{"type": "boolean", "description": "是否推荐方案"},
						},
						"required": []string{"title"},
					},
				},
			},
			"required": []string{"goal", "options"},
		},
		Perm:    PermSafe, // 只是询问用户，不产生任何副作用
		Execute: executeProposePlan,
	}
}

// planArgs propose_plan 的入参
type planArgs struct {
	Goal    string `json:"goal"`
	Options []struct {
		Title       string `json:"title"`
		Detail      string `json:"detail"`
		Risk        string `json:"risk"`
		Recommended bool   `json:"recommended"`
	} `json:"options"`
}

// normalizePlanOptions 清洗候选方案：去空、截断、推荐的排第一且只保留一个推荐标记
func normalizePlanOptions(raw []struct {
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	Risk        string `json:"risk"`
	Recommended bool   `json:"recommended"`
}) []conf.AiPlanOption {
	out := make([]conf.AiPlanOption, 0, len(raw))
	for _, o := range raw {
		title := strings.TrimSpace(o.Title)
		if title == "" {
			continue
		}
		out = append(out, conf.AiPlanOption{
			Title:       truncateRunes(title, 120),
			Detail:      truncateRunes(strings.TrimSpace(o.Detail), planMaxField),
			Risk:        truncateRunes(strings.TrimSpace(o.Risk), planMaxField),
			Recommended: o.Recommended,
		})
		if len(out) == planMaxOptions {
			break
		}
	}
	// 推荐的排第一；稳定排序保留模型给出的相对顺序。多个都标了推荐 → 只认第一个
	recommendedAt := -1
	for i := range out {
		if out[i].Recommended && recommendedAt < 0 {
			recommendedAt = i
			continue
		}
		out[i].Recommended = false
	}
	if recommendedAt < 0 && len(out) > 0 {
		recommendedAt = 0 // 模型没标：第一个视为推荐
		out[0].Recommended = true
	}
	if recommendedAt > 0 {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Recommended && !out[j].Recommended })
	}
	return out
}

func executeProposePlan(_ context.Context, args map[string]any, s *Session) ToolResult {
	if s == nil {
		return ToolResult{Success: false, Output: "会话不可用"}
	}
	var p planArgs
	rawArgs, _ := json.Marshal(args)
	if err := json.Unmarshal(rawArgs, &p); err != nil {
		return ToolResult{Success: false, Output: "错误: 参数格式不正确（需要 goal 与 options 数组）"}
	}
	goal := truncateRunes(strings.TrimSpace(p.Goal), 300)
	opts := normalizePlanOptions(p.Options)
	if goal == "" || len(opts) < planMinOptions {
		return ToolResult{Success: false, Output: fmt.Sprintf(
			"错误: 需要 goal（一句话目标）与 %d~%d 个各有 title 的方案；请给出真正不同的多种做法，推荐的排第一。",
			planMinOptions, planMaxOptions)}
	}

	pendingId := fmt.Sprintf("%s-plan-%d", s.Task.SessionId, time.Now().UnixNano())
	// 先登记等待者再发事件（见 planWaiter）
	ch := s.planWaiter(pendingId)
	s.sendEvent(conf.AiProgressEvent{
		Type: conf.AiEventConfirmReq, Tool: "propose_plan",
		Content: conf.LangStr("ai.AgentEv-18", "AI 提供了多个方案，等待用户选择") + "：" + goal,
		Args:    argsJsonOfPlan(goal, opts), Url: "",
		PendingActionId: pendingId, Options: opts,
	})

	idx, ok := s.AwaitPlan(pendingId, ch)
	if !ok {
		s.addStep(map[string]any{"step": "plan_rejected", "tool": "propose_plan", "goal": goal, "time": time.Now().Format("15:04:05")})
		return ToolResult{Success: true, Output: "用户否决了全部方案（或确认等待超时）。请换思路：先用只读方式补充信息、给出不同的方案，或调用 finish 总结已有发现。不要执行任何变更。"}
	}
	s.GrantPlan()
	chosen := opts[idx]
	s.addStep(map[string]any{"step": "plan_chosen", "tool": "propose_plan", "goal": goal,
		"choice": idx, "title": chosen.Title, "time": time.Now().Format("15:04:05")})
	return ToolResult{Success: true, Output: fmt.Sprintf(
		"用户选择了方案 %d：%s\n做法：%s\n风险：%s\n请严格按该方案执行，不要改用其它方案；本次选择授权 %d 个变更类动作，超出或需要偏离方案时请再次征求用户。",
		idx+1, chosen.Title, firstNonEmpty(chosen.Detail, "（未说明）"), firstNonEmpty(chosen.Risk, "（未说明）"), planGrantPerChoice)}
}

// jsonQuote 字符串转 JSON 字面量（带引号）
func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func argsJsonOfPlan(goal string, opts []conf.AiPlanOption) string {
	var b strings.Builder
	b.WriteString("{\"goal\":")
	b.WriteString(jsonQuote(goal))
	b.WriteString(",\"options\":[")
	for i, o := range opts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("{\"title\":")
		b.WriteString(jsonQuote(o.Title))
		if o.Detail != "" {
			b.WriteString(",\"detail\":")
			b.WriteString(jsonQuote(o.Detail))
		}
		if o.Risk != "" {
			b.WriteString(",\"risk\":")
			b.WriteString(jsonQuote(o.Risk))
		}
		if o.Recommended {
			b.WriteString(",\"recommended\":true")
		}
		b.WriteByte('}')
	}
	b.WriteString("]}")
	return b.String()
}
