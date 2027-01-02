package aiAgent

import (
	"fmt"
	"sort"
	"strings"
)

// ============================================================================
// ledger_brief —— 态势面板（2026-12-19 新增，借鉴 ARTEX planner 的 situational block）
// ============================================================================
// 台账本身只是存储；要让模型"看见自己想过什么、漏了什么"，需要在合适的时机把台账压成
// 一小段文字放回上下文。ARTEX 每个规划轮都注入态势；这里为了不炸缓存前缀，只在
// ① 上下文被裁剪后 ② 每 K 轮 ③ 收尾区（临近最大轮数）注入，且台账为空时不注入。
// ============================================================================

const (
	ledgerBriefMaxRunes   = 2500 // 面板总长上限
	ledgerBriefMaxOpen    = 8    // 开放假设最多列几条
	ledgerBriefMaxBlind   = 5    // 观察盲区最多列几条
	ledgerBriefMaxSurface = 6    // 未登记覆盖的端点最多列几条
	// hypothesisStaleSteps 开放超过多少轮未关闭视为"悬而未决"
	hypothesisStaleSteps = 6
)

// ledgerBriefForStep 判断本轮是否需要注入面板，需要则返回面板文本。
// force=true（裁剪后 / 停滞提醒）忽略周期与收尾区判断。
func (s *Session) ledgerBriefForStep(step, maxSteps int, force bool) string {
	if s.ledgerMode() != "on" {
		return ""
	}
	inWrapup := maxSteps > 8 && maxSteps < unlimitedAgentSteps && step >= maxSteps-2
	due := step > 1 && (step%ledgerBriefEveryStep == 0 || inWrapup)
	if !force && !due {
		return ""
	}
	return s.renderLedgerBrief(step)
}

// renderLedgerBrief 渲染态势面板；台账为空且无访问过却未登记覆盖的端点时返回空串
func (s *Session) renderLedgerBrief(step int) string {
	l := s.getLedger()
	snap := l.snapshot()

	var open []ledgerHypothesis
	for _, h := range snap.Hypotheses {
		if h.Status == hypOpen {
			open = append(open, h)
		}
	}
	// 盲点按演化语义算（2027-01-01，见 ledger_blindspot.go）：同作用域已有新结论的旧盲点不再列出，
	// 没写作用域的否定事实单列——它们同样不能被当成「没问题」。
	blindView := collectBlindSpots(snap.Facts, ledgerBriefMaxBlind)
	unverified := 0
	for _, f := range snap.Facts {
		if len(f.Evidence) > 0 && !f.Verified {
			unverified++
		}
	}
	uncovered := s.ledgerUncoveredSurfaces(snap.Coverage)
	chains := s.perceiveChainsForBrief()

	if len(open) == 0 && len(blindView.StillOpen) == 0 && len(blindView.Unscoped) == 0 && unverified == 0 && len(uncovered) == 0 && len(chains) == 0 && snap.FactCount == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("【推理台账·当前态势】（系统根据你用 ledger 登记的内容生成，第 ")
	fmt.Fprintf(&sb, "%d 轮）\n", step)

	if len(open) > 0 {
		sb.WriteString("- 开放假设（验证完请带 id 关闭并写 close_reason）：\n")
		for i, h := range open {
			if i >= ledgerBriefMaxOpen {
				fmt.Fprintf(&sb, "  - …另有 %d 条\n", len(open)-ledgerBriefMaxOpen)
				break
			}
			sb.WriteString("  - " + h.ID + " " + truncateRunes(h.Statement, 80))
			if age := step - h.StepOpened; age >= hypothesisStaleSteps {
				fmt.Fprintf(&sb, "（已开放 %d 轮未关闭：要么给出结论，要么按 abandoned 关闭）", age)
			}
			sb.WriteString("\n")
		}
	}
	if lines := renderBlindSpotLines(blindView); lines != "" {
		sb.WriteString(lines)
	}
	if len(uncovered) > 0 {
		sb.WriteString("- 访问过但尚未登记任何覆盖结论的端点（测完请用 ledger action=coverage 登记）：\n")
		for _, u := range uncovered {
			sb.WriteString("  - " + u + "\n")
		}
	}
	if lines := renderChainLines(chains); lines != "" {
		sb.WriteString(lines)
	}
	if unverified > 0 {
		fmt.Fprintf(&sb, "- 有 %d 条事实的证据未能通过服务端核验（已按推断记录）；证据请逐字复制工具输出。\n", unverified)
	}
	if n := s.reportedVulnCount(); n > 0 {
		fmt.Fprintf(&sb, "- 已上报漏洞：%d 条。\n", n)
	}
	if snap.FactCount > 0 {
		fmt.Fprintf(&sb, "- 台账累计：事实 %d、假设 %d、覆盖格 %d。\n", snap.FactCount, len(snap.Hypotheses), len(snap.Coverage))
	}
	return truncateRunes(sb.String(), ledgerBriefMaxRunes)
}

// ledgerUncoveredSurfaces 访问过（工具结果 URL / 步骤轨迹 URL）但没有任何覆盖格的端点
func (s *Session) ledgerUncoveredSurfaces(cov []ledgerCoverage) []string {
	covered := make(map[string]bool, len(cov))
	for _, c := range cov {
		covered[c.Surface] = true
	}
	seen := map[string]bool{}
	var out []string
	s.mu.Lock()
	for i := len(s.StepTrace) - 1; i >= 0 && len(out) < ledgerBriefMaxSurface && i >= len(s.StepTrace)-300; i-- {
		if k, _ := s.StepTrace[i]["step"].(string); k != "action" {
			continue
		}
		u, _ := s.StepTrace[i]["url"].(string)
		d := normalizeDirection(u)
		if d == "" || seen[d] || covered[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	s.mu.Unlock()
	sort.Strings(out)
	return out
}

// ledgerDigestLocked 裁剪摘要里的台账部分（调用方须持 s.mu；只读台账自身的锁，不再取 s.mu）。
// 与态势面板的区别：面板是"提醒你该做什么"，这里是"别忘了你做过什么"——以事实为主。
func (s *Session) ledgerDigestLocked() string {
	if s.ledger == nil {
		return ""
	}
	snap := s.ledger.snapshot()
	if snap.FactCount == 0 && len(snap.Hypotheses) == 0 && len(snap.Coverage) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("推理台账摘要：")
	var open []string
	for _, h := range snap.Hypotheses {
		if h.Status == hypOpen {
			open = append(open, h.ID+" "+truncateRunes(h.Statement, 50))
		}
	}
	if len(open) > 0 {
		sb.WriteString("开放假设〔" + strings.Join(open, "；") + "〕；")
	}
	// 最近 6 条事实（正序），否定结论带上盲区——"测过没问题"的结论最容易被忘掉而重测
	var facts []string
	start := len(snap.Facts) - 6
	if start < 0 {
		start = 0
	}
	for _, f := range snap.Facts[start:] {
		item := f.ID + "[" + f.Outcome + "] " + truncateRunes(f.Summary, 50)
		if isBlindSpot(f) {
			item += "（未测：" + strings.Join(f.Scope.Untested, "、") + "）"
		}
		facts = append(facts, item)
	}
	if len(facts) > 0 {
		sb.WriteString("最近事实〔" + strings.Join(facts, "；") + "〕；")
	}
	if len(snap.Coverage) > 0 {
		noIssue := 0
		for _, c := range snap.Coverage {
			if c.Outcome == covNoIssue {
				noIssue++
			}
		}
		sb.WriteString(fmt.Sprintf("覆盖格 %d（其中未发现问题 %d）；", len(snap.Coverage), noIssue))
	}
	return strings.TrimSuffix(sb.String(), "；")
}
