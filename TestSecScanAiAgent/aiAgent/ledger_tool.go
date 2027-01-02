package aiAgent

import (
	"context"
	"fmt"
	"strings"
)

// ============================================================================
// ledger_tool —— 推理台账工具（2026-12-19 新增）
// ============================================================================
// 单工具多动作（fact / hypothesis / coverage / exhausted / view），而不是四五个工具：
// 小模型面对更多工具名更容易选错，schema 体积也更小。
//
// 每个动作都是一条**写路径门禁**：不合规就拒绝，并告诉模型下一步怎么做（见 ledger.go）。
// ============================================================================

func ledgerTool() *Tool {
	return &Tool{
		Name: "ledger",
		Description: "推理台账：把你的假设、观察到的事实（含否定结果）、覆盖进度登记下来，系统会跨上下文裁剪保留，并在适当时机提醒你当前态势。" +
			"证据由服务端对照工具输出核验，核验不过的只能按「推断」记录。\n" +
			"【何时用】① 开始验证某个怀疑前：action=hypothesis 登记，防止后面重测已证伪的方向；" +
			"② 每得到一个关键观察（证实/证伪/被拦截）：action=fact 登记；" +
			"③ 对某端点某类风险得出结论：action=coverage 登记；④ 想声称「已穷尽」：先 action=exhausted。\n" +
			"【行动】\n" +
			"  fact：summary(必填) / outcome(verified|negative|blocked|incomplete，默认 incomplete) / " +
			"evidence(逐字复制工具输出，字符串或数组) / confidence(observed|inferred) / source / detail / hypothesis_id / " +
			"scope{host,path,method,actor,status_code,untested[]}。**否定结论必须在 scope.untested 写明没测的维度**" +
			"（如 [\"role=admin\",\"method=POST\"]），否则「匿名 GET 403」会被误当成整个端点没问题。\n" +
			"  hypothesis：statement(必填) / direction(host+路径，如 api.example.com/user/N) / id / status(open|closed) / " +
			"close_reason(confirmed|refuted|blocked|exhausted|abandoned) / new_evidence / reopen_reason。" +
			"新建不带 id；关闭带 id+status=closed+close_reason；重开已关闭的假设必须同时给 new_evidence 与 reopen_reason。\n" +
			"  coverage：surface(必填) / risk_class(必填：sqli/xss/cmdi/ssrf/traversal/upload/idor/authn/authz/info_leak/misconfig/business_logic 等) / " +
			"outcome(reported|no_issue_found|ruled_out|not_applicable|needs_follow_up) / evidence_ref / reason。" +
			"no_issue_found 与 ruled_out 必须用 evidence_ref 引用一条已登记的否定/已验证事实。\n" +
			"  exhausted：surface(必填) / hypothesis_id / artifact{wordlist,entries_tested,discovered,nested_paths,params_tested,method_matrix,static_review}。" +
			"五项至少满足三项才能以此关闭假设。\n" +
			"  view：回看台账（可选 filter=hypothesis|coverage|facts）。\n" +
			"【调用示例】\n" +
			"  {\"action\":\"hypothesis\",\"statement\":\"参数 host 可注入命令\",\"direction\":\"target.com/ping.php\"}\n" +
			"  {\"action\":\"fact\",\"summary\":\"host 参数回显了 whoami 的执行结果\",\"outcome\":\"verified\",\"hypothesis_id\":\"h-0001\"," +
			"\"evidence\":\"uid=33(www-data) gid=33(www-data) groups=33(www-data)\",\"confidence\":\"observed\"}\n" +
			"  {\"action\":\"hypothesis\",\"id\":\"h-0001\",\"status\":\"closed\",\"close_reason\":\"confirmed\"}\n" +
			"  {\"action\":\"fact\",\"summary\":\"匿名访问 /admin 返回 403\",\"outcome\":\"negative\",\"scope\":{\"host\":\"target.com\",\"path\":\"/admin\"," +
			"\"method\":\"GET\",\"actor\":\"anon\",\"status_code\":403,\"untested\":[\"role=user\",\"method=POST\"]}}",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action":     map[string]any{"type": "string", "enum": []string{"fact", "hypothesis", "coverage", "exhausted", "view"}, "description": "动作（必填）"},
				"summary":    map[string]any{"type": "string", "description": "fact：一句话事实（必填）"},
				"detail":     map[string]any{"type": "string", "description": "fact：补充说明"},
				"evidence":   map[string]any{"description": "fact：逐字证据，字符串（可多行）或字符串数组；服务端会核验"},
				"confidence": map[string]any{"type": "string", "enum": []string{"observed", "inferred"}, "description": "fact：置信度，默认 observed（证据核验不过会降为 inferred）"},
				"source":     map[string]any{"type": "string", "enum": []string{"target_response", "tool_output", "operator_input", "inference"}, "description": "fact：证据来源，默认 tool_output"},
				"outcome":    map[string]any{"type": "string", "enum": []string{"verified", "negative", "blocked", "incomplete"}, "description": "fact / coverage：结果"},
				"scope": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"host":        map[string]any{"type": "string"},
						"path":        map[string]any{"type": "string"},
						"method":      map[string]any{"type": "string"},
						"actor":       map[string]any{"type": "string", "description": "anon / user:<名> / admin"},
						"status_code": map[string]any{"type": "integer"},
						"untested":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "否定结论没测的维度"},
					},
				},
				"hypothesis_id": map[string]any{"type": "string", "description": "fact / exhausted：关联的假设 ID"},
				"statement":     map[string]any{"type": "string", "description": "hypothesis：一句话说明怀疑什么（新建必填）"},
				"direction":     map[string]any{"type": "string", "description": "hypothesis：host+路径（用于识别同方向变体）"},
				"id":            map[string]any{"type": "string", "description": "hypothesis：已有假设的 ID"},
				"status":        map[string]any{"type": "string", "enum": []string{"open", "closed"}, "description": "hypothesis：状态，默认 open"},
				"close_reason":  map[string]any{"type": "string", "enum": []string{"confirmed", "refuted", "blocked", "exhausted", "abandoned"}},
				"new_evidence":  map[string]any{"type": "string", "description": "hypothesis：重开时的新证据"},
				"reopen_reason": map[string]any{"type": "string", "description": "hypothesis：重开理由"},
				"surface":       map[string]any{"type": "string", "description": "coverage / exhausted：host+路径（必填）"},
				"risk_class":    map[string]any{"type": "string", "description": "coverage：风险类别（必填）"},
				"evidence_ref":  map[string]any{"type": "string", "description": "coverage：引用的事实 ID"},
				"reason":        map[string]any{"type": "string", "description": "coverage：结论理由"},
				"artifact": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"wordlist":       map[string]any{"type": "string"},
						"entries_tested": map[string]any{"type": "integer"},
						"discovered":     map[string]any{"type": "integer"},
						"nested_paths":   map[string]any{"type": "integer"},
						"params_tested":  map[string]any{"type": "integer"},
						"method_matrix":  map[string]any{"type": "boolean"},
						"static_review":  map[string]any{"type": "boolean", "description": "是否审阅过 JS/静态文档/swagger"},
					},
				},
				"filter": map[string]any{"type": "string", "enum": []string{"hypothesis", "coverage", "facts"}, "description": "view：只看某一部分"},
			},
			"required": []string{"action"},
		},
		// PermSafe：只写会话内台账，不触碰目标，必须无条件可执行
		Perm:    PermSafe,
		Execute: executeLedger,
	}
}

// executeLedger ledger 工具执行
func executeLedger(ctx context.Context, args map[string]any, s *Session) ToolResult {
	if s == nil {
		return ToolResult{Success: false, Output: "会话不可用"}
	}
	if s.ledgerMode() == "off" {
		return ToolResult{Success: false, Output: "推理台账已被管理员关闭。"}
	}
	l := s.getLedger()
	step := s.currentStep()
	action := strings.ToLower(strings.TrimSpace(argsGetString(args, "action")))

	switch action {
	case "fact":
		return ledgerDoFact(l, args, step, s)

	case "hypothesis":
		h := ledgerHypothesis{
			ID:              strings.TrimSpace(argsGetString(args, "id")),
			Statement:       argsGetString(args, "statement"),
			Direction:       argsGetString(args, "direction"),
			Status:          argsGetString(args, "status"),
			CloseReason:     argsGetString(args, "close_reason"),
			NewEvidence:     argsGetString(args, "new_evidence"),
			ReopenReason:    argsGetString(args, "reopen_reason"),
			ExhaustArtifact: artifactFromArgs(args),
		}
		id, msg, ok := l.upsertHypothesis(h, step)
		s.addStep(map[string]any{
			"step": "ledger_hypothesis", "id": id, "status": h.Status,
			"statement": truncateRunes(h.Statement, 200), "close_reason": h.CloseReason, "ok": ok, "time": ledgerNow(),
		})
		return ToolResult{Success: ok, Output: msg}

	case "coverage":
		if msg := gateExhaustionClaim(argsGetString(args, "reason")); msg != "" {
			return ToolResult{Success: false, Output: msg}
		}
		msg, ok := l.recordCoverage(ledgerCoverage{
			Surface:     argsGetString(args, "surface"),
			RiskClass:   argsGetString(args, "risk_class"),
			Outcome:     argsGetString(args, "outcome"),
			EvidenceRef: argsGetString(args, "evidence_ref"),
			Reason:      argsGetString(args, "reason"),
		}, step)
		return ToolResult{Success: ok, Output: msg}

	case "exhausted":
		art := artifactFromArgs(args)
		surface := normalizeDirection(argsGetString(args, "surface"))
		if art == nil || surface == "" {
			return ToolResult{Success: false, Output: "action=exhausted 需要 surface 与 artifact{wordlist,entries_tested,discovered,nested_paths,params_tested,method_matrix,static_review}。"}
		}
		art.Surface = surface
		art.HypothesisID = strings.TrimSpace(argsGetString(args, "hypothesis_id"))
		miss := art.MissingChecks()
		if len(miss) > discoveryCheckCount-ledgerExhaustMinChecks {
			return ToolResult{Success: false, Output: "发现清单不完整，缺：" + strings.Join(miss, "、") +
				"。先补做这些检查（例如用 batch_request 跑字典、crawl_site 找嵌套路径、换方法重放），再声称穷尽。"}
		}
		// 登记一条系统可见的"发现清单"事实，并记入关联假设
		f := ledgerFact{
			Summary: fmt.Sprintf("%s 的发现清单：%s 跑了 %d 条，命中 %d；嵌套路径 %d、参数 %d；方法矩阵=%v；静态文档审阅=%v",
				surface, art.Wordlist, art.EntriesTested, art.Discovered, art.NestedPaths, art.ParamsTested, art.MethodMatrix, art.StaticDocsReview),
			Confidence: factConfObserved, Source: factSrcTool, Outcome: factOutVerified,
			HypothesisID: art.HypothesisID,
		}
		if art.HypothesisID != "" {
			if h, ok := l.hypByID(art.HypothesisID); ok {
				h.ExhaustArtifact = art
				l.setHypothesisArtifact(h)
			}
		}
		stored, _ := l.addFact(f, step, nil)
		return ToolResult{Success: true, Output: fmt.Sprintf("已登记发现清单（事实 %s）。现在可以用 action=hypothesis、id=%s、status=closed、close_reason=exhausted 关闭该方向的假设。",
			stored.ID, firstNonEmpty(art.HypothesisID, "<假设ID>"))}

	case "view":
		return ToolResult{Success: true, Output: renderLedgerView(l, argsGetString(args, "filter"))}
	}
	return ToolResult{Success: false, Output: "action 必须是 fact / hypothesis / coverage / exhausted / view 之一。"}
}

func ledgerDoFact(l *reasoningLedger, args map[string]any, step int, s *Session) ToolResult {
	summary := argsGetString(args, "summary")
	// 穷尽声明门禁：没有发现清单却说"都试过了"
	if msg := gateExhaustionClaim(summary + " " + argsGetString(args, "detail")); msg != "" {
		return ToolResult{Success: false, Output: msg}
	}
	if strings.TrimSpace(summary) == "" {
		return ToolResult{Success: false, Output: "action=fact 需要 summary（一句话事实）。"}
	}
	f := ledgerFact{
		Summary:      summary,
		Detail:       argsGetString(args, "detail"),
		Evidence:     ledgerEvidenceLines(args["evidence"]),
		Confidence:   argsGetString(args, "confidence"),
		Source:       argsGetString(args, "source"),
		Outcome:      argsGetString(args, "outcome"),
		HypothesisID: strings.TrimSpace(argsGetString(args, "hypothesis_id")),
	}
	if raw, ok := args["scope"].(map[string]any); ok && len(raw) > 0 {
		sc := &factScope{
			Host:       normalizeDirection(argsGetString(raw, "host")),
			Method:     strings.ToUpper(strings.TrimSpace(argsGetString(raw, "method"))),
			Actor:      strings.TrimSpace(argsGetString(raw, "actor")),
			StatusCode: argsGetInt(raw, "status_code", 0),
			Untested:   ledgerStringList(raw["untested"]),
		}
		// path 可与 host 合并给出（host 含路径时拆开），容忍模型把整段 URL 放进 host
		if p := strings.TrimSpace(argsGetString(raw, "path")); p != "" {
			sc.Path = normalizeDirection(p)
		}
		f.Scope = sc
	}
	stored, msg := l.addFact(f, step, s.ledgerVerifier())
	// 否定结论作用域不完整时追加警告（2027-01-01，见 ledger_blindspot.go）：不拒绝，但明确告诉模型缺什么
	msg += unscopedNegativeWarning(stored)
	s.addStep(map[string]any{
		"step": "ledger_fact", "id": stored.ID, "outcome": stored.Outcome,
		"verified": stored.Verified, "summary": truncateRunes(stored.Summary, 200), "hypothesis_id": stored.HypothesisID, "time": ledgerNow(),
	})
	return ToolResult{Success: true, Output: msg}
}

// ledgerEvidenceLines evidence 参数归一为行数组（字符串按换行拆；数组逐项）
func ledgerEvidenceLines(v any) []string {
	switch t := v.(type) {
	case string:
		return strings.Split(t, "\n")
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, it := range t {
			if s, ok := it.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func ledgerStringList(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, it := range t {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

// setHypothesisArtifact 把发现清单挂到假设上（随后以 exhausted 关闭时不必再传）
func (l *reasoningLedger) setHypothesisArtifact(h ledgerHypothesis) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.hyps {
		if l.hyps[i].ID == h.ID {
			l.hyps[i].ExhaustArtifact = h.ExhaustArtifact
		}
	}
}

func (l *reasoningLedger) hypByID(id string) (ledgerHypothesis, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, h := range l.hyps {
		if h.ID == id {
			return h, true
		}
	}
	return ledgerHypothesis{}, false
}

// renderLedgerView 台账全文视图（模型主动回看）
func renderLedgerView(l *reasoningLedger, filter string) string {
	var sb strings.Builder
	sb.WriteString("【推理台账】\n")
	if filter == "" || filter == "hypothesis" {
		for _, h := range l.snapshot().Hypotheses {
			sb.WriteString(fmt.Sprintf("- %s [%s] %s", h.ID, h.Status, h.Statement))
			if h.CloseReason != "" {
				sb.WriteString("（" + h.CloseReason + "）")
			}
			sb.WriteString("\n")
		}
	}
	if filter == "" || filter == "facts" {
		for _, f := range l.snapshot().Facts {
			sb.WriteString(fmt.Sprintf("- %s [%s/%s/%s] %s\n", f.ID, f.Outcome, f.Confidence, ledgerVerifiedMark(f), f.Summary))
		}
	}
	if filter == "" || filter == "coverage" {
		for _, c := range l.coverageList() {
			sb.WriteString(fmt.Sprintf("- %s × %s = %s\n", c.Surface, c.RiskClass, c.Outcome))
		}
	}
	return truncateRunes(sb.String(), 6000)
}

func ledgerVerifiedMark(f ledgerFact) string {
	if f.Verified {
		return "已核验"
	}
	return "未核验"
}
