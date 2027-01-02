package aiAgent

import (
	"strconv"
	"strings"
)

// ============================================================================
// ledger_blindspot —— 盲点演化（2027-01-01 新增，借鉴 ARTEX observation_blindspots.go）
// ============================================================================
// 盲点 = 带作用域、且 scope.untested 非空的否定事实（"这个端点在这些维度上还没测"）。
// 此前面板把所有盲点逐条静态列出：模型后来在同一作用域补测并登记了有范围的结论，
// 旧盲点仍被列出来，模型被提醒去重测已经测过的地方。
//
// ARTEX 的语义：按 newest-first 扫描，去重键 = host§path§method§actor；
//   - 一条更新的**有结论**观察（verified，或自带范围的 negative）会覆盖同作用域的旧盲点；
//   - blocked / incomplete **不得**抹掉盲点（受阻不是结论）；
//   - 作用域不可比（host 与 path 都空）的盲点永不消除。
// 另：否定事实不带作用域时静默接受（工具描述写了"必须"但不拦）——ARTEX 会附加
// unscoped_negative 警告，这里同构：回执里警告一句，面板里单列。
// 方案：TestSecVulnService/md/AI-ARTEX融合设计方案-第四轮.md（F3）。
// ============================================================================

// blindSpotLimit 面板里最多列几条盲点（超出只计数）
const blindSpotLimit = ledgerBriefMaxBlind

// blindSpotView 面板用的盲点视图：StillOpen = 仍有效的盲点；Unscoped = 没写作用域的否定事实
type blindSpotView struct {
	StillOpen []ledgerFact
	Unscoped  []ledgerFact
	Omitted   int
}

// scopeComparable 作用域是否可去重（host 与 path 都空时不可比）
func scopeComparable(sc *factScope) bool {
	return sc != nil && (strings.TrimSpace(sc.Host) != "" || strings.TrimSpace(sc.Path) != "")
}

// scopeKey 去重键 = 表面 § 方法。**不含 actor**：与 ARTEX 的差异是有意的——
// "匿名访问 /admin，其它角色未测"这条盲点，应当在模型以 admin 身份补测并登记了
// 无遗留维度的结论之后消除；actor 进键的话它永远消不掉，模型会被提醒去重测已测过的角色。
// 模型常把整段 URL 放进 host 而留空 path，这里把 host 与 path 拼成一个表面串再归一。
func scopeKey(sc *factScope) string {
	surface := strings.TrimSpace(sc.Host)
	if p := strings.TrimSpace(sc.Path); p != "" && !strings.Contains(surface, p) {
		surface = strings.TrimSuffix(surface, "/") + p
	}
	return normalizeDirection(surface) + "\x00" + strings.ToUpper(strings.TrimSpace(sc.Method))
}

// scopeConclusive 这条事实对其作用域是否"有结论"（能消除同作用域的旧盲点）
func scopeConclusive(f ledgerFact) bool {
	return f.Outcome == factOutVerified || f.Outcome == factOutNegative
}

// unscopedNegativeWarning 否定事实的作用域不完整时返回一句警告（空串 = 完整）。
// 缺整个 scope，或缺 actor / method：没写的维度在该端点上仍是未测，不能被当成"没问题"。
func unscopedNegativeWarning(f ledgerFact) string {
	if f.Outcome != factOutNegative {
		return ""
	}
	var missing []string
	if !scopeComparable(f.Scope) {
		missing = append(missing, "host/path", "method", "actor")
	} else {
		if strings.TrimSpace(f.Scope.Method) == "" {
			missing = append(missing, "method")
		}
		if strings.TrimSpace(f.Scope.Actor) == "" {
			missing = append(missing, "actor")
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "注意：这是一条否定结论，但作用域没写全（缺 " + strings.Join(missing, "、") +
		"）。它只排除你实际测过的那一格；没写的身份 / 方法在这个端点上仍是未测，不要据此把整个端点当成「没问题」。"
}

// collectBlindSpots 纯函数：按 ARTEX 语义从台账事实里算出仍有效的盲点与无作用域的否定事实。
// facts 为台账存储顺序（旧 → 新）。
func collectBlindSpots(facts []ledgerFact, limit int) blindSpotView {
	view := blindSpotView{StillOpen: []ledgerFact{}, Unscoped: []ledgerFact{}}
	seen := map[string]bool{}
	unscopedSeen := map[string]bool{}
	for i := len(facts) - 1; i >= 0; i-- {
		f := facts[i]
		if f.Outcome != factOutNegative && f.Outcome != factOutVerified {
			continue
		}
		comparable := scopeComparable(f.Scope)
		key := ""
		if comparable {
			key = scopeKey(f.Scope)
		}
		hasBlind := isBlindSpot(f)
		switch {
		case hasBlind:
			// 更新的同作用域结论已经登记 → 这条旧盲点被覆盖
			if comparable && seen[key] {
				continue
			}
			if comparable && scopeConclusive(f) {
				seen[key] = true
			}
			if len(view.StillOpen) < limit {
				view.StillOpen = append(view.StillOpen, f)
			} else {
				view.Omitted++
			}
		default:
			if comparable && scopeConclusive(f) {
				seen[key] = true
			}
			if unscopedNegativeWarning(f) != "" && !unscopedSeen[key] {
				unscopedSeen[key] = true
				if len(view.Unscoped) < limit {
					view.Unscoped = append(view.Unscoped, f)
				}
			}
		}
	}
	return view
}

// renderBlindSpotLines 面板"盲区"段；没有盲点时返回空串
func renderBlindSpotLines(view blindSpotView) string {
	var sb strings.Builder
	if n := len(view.StillOpen) + len(view.Unscoped); n == 0 {
		return ""
	}
	sb.WriteString("- 否定结论的盲区（这些维度还没测，不要当成「没问题」；同作用域已有新结论的旧盲点已自动消除）：\n")
	for _, f := range view.StillOpen {
		sb.WriteString("  - " + f.ID + " " + truncateRunes(f.Summary, 60) + " → 未测：" + strings.Join(f.Scope.Untested, "、") + "\n")
	}
	for _, f := range view.Unscoped {
		sb.WriteString("  - " + f.ID + " " + truncateRunes(f.Summary, 60) + " → 未写作用域（身份 / 方法未知，视为未测）\n")
	}
	if view.Omitted > 0 {
		sb.WriteString("  - …另有 " + strconv.Itoa(view.Omitted) + " 条更早的盲点未列出\n")
	}
	return sb.String()
}
