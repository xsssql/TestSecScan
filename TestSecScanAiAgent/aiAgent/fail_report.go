package aiAgent

// ============================================================================
// fail_report —— 会话未正常结束时的兜底报告（2026-09-14 新增）
// ============================================================================
// 背景：会话因 token 超预算 / 命中轮数上限 / LLM 调用失败 / 总超时 / 用户终止而结束时，
// 此前只落一个 ErrorMsg，Conclusion 与 ReportMarkdown 全为空 → 「任务报告」一片空白，
// 用户既不知道失败原因、也看不到会话已经做过的进展。
//
// 本文件在失败/终止时用**确定性方式（不额外调用 LLM）**汇总一份兜底报告：
//   失败原因横幅 + 执行概况 + 已上报漏洞 + 审计发现统计 + 最后动作 + 针对性建议，
// 保证「报告永不为空」，并明确标注"基于当前会话自动生成、可能不完整"。
//
// 与「每隔几轮生成报告」的方案取舍：定时生成报告需要额外的 LLM 调用（成本）且会随会话漂移；
// 这里选择**确定性汇总**（零额外成本、结果可预期），作为所有失败路径的强兜底。
// ============================================================================

import (
	"fmt"
	"sort"
	"strings"

	conf "github.com/AiAgent/confType"
)

// failReportInput 兜底报告输入（全部来自会话已有状态，不触发新请求）
type failReportInput struct {
	Status        string                // failed / stopped / refused
	ErrMsg        string                // 失败原因（原样展示）
	TokenUsage    int                   // 累计 token
	Steps         []map[string]any      // 步骤轨迹
	ReportedVulns []string              // 本会话已成功上报的漏洞名
	Findings      []conf.AiAuditFinding // 审计发现（非审计会话为空）
}

// agentStatusText 动作/会话状态中文（报告展示用）
func agentStatusText(status string) string {
	switch status {
	case conf.AiTaskFailed:
		return "失败"
	case conf.AiTaskStopped:
		return "已终止"
	case conf.AiTaskRefused:
		return "已拒绝"
	case conf.AiTaskDone:
		return "完成"
	default:
		if status == "" {
			return "未知"
		}
		return status
	}
}

// buildFailConclusion 失败会话的「一句话结论」（保证非空，且点明原因）
func buildFailConclusion(errMsg string) string {
	if strings.TrimSpace(errMsg) == "" {
		return "会话未正常结束；已根据本次会话过程自动生成兜底报告（分析可能不完整）。"
	}
	return "会话未正常结束：" + strings.TrimSpace(errMsg) + "。已根据本次会话过程自动生成兜底报告（分析可能不完整）。"
}

// buildFailSuggestion 依据失败原因给出可操作的下一步建议
func buildFailSuggestion(errMsg string) string {
	e := strings.ToLower(errMsg)
	switch {
	case strings.Contains(errMsg, "token 预算") || strings.Contains(e, "token"):
		return "调大「AI 渗透代理 → 设置 → Token 预算/任务」，或缩小任务/审计范围后重试。"
	case strings.Contains(errMsg, "最大轮数") || strings.Contains(e, "maxsteps"):
		return "调大「最大轮数」（普通会话）或「代码审计最大对话轮数」（审计会话）后重试。"
	case strings.Contains(errMsg, "总超时") || strings.Contains(e, "deadline exceeded") || strings.Contains(e, "timeout"):
		return "调大「总超时(秒)」；若目标响应慢，也可先缩小探测范围（减少接口数/并发）。"
	case strings.Contains(errMsg, "LLM 调用失败"):
		return "检查 LLM 服务商可用性、API Key、额度与网络/代理（可在「AI 设置」里点「配置自检」验证连通性）。"
	case strings.Contains(errMsg, "终止") || strings.Contains(e, "canceled"):
		return "会话被用户终止；如需完整结论请重新发起。"
	default:
		return "请结合「最后动作」定位卡点，适当调大轮数/超时/Token 预算后重试。"
	}
}

// collectFailActions 从步骤轨迹提取动作摘要：工具计数、去重访问 URL、最后 N 个动作
func collectFailActions(steps []map[string]any) (toolCount int, urls []string, last []string) {
	seen := map[string]bool{}
	for _, st := range steps {
		kind, _ := st["step"].(string)
		if kind != "action" {
			continue
		}
		toolCount++
		tool, _ := st["tool"].(string)
		u, _ := st["url"].(string)
		ok, _ := st["success"].(bool)
		tm, _ := st["time"].(string)
		if s := strings.TrimSpace(u); s != "" && !seen[s] {
			seen[s] = true
			if len(urls) < 15 {
				urls = append(urls, s)
			}
		}
		flag := "失败"
		if ok {
			flag = "成功"
		}
		last = append(last, fmt.Sprintf("%s %s（%s）%s", tm, tool, flag, truncateForLog(u, 120)))
	}
	if len(last) > 8 {
		last = last[len(last)-8:]
	}
	return toolCount, urls, last
}

// auditFindingStats 审计发现统计（总数/已确认/误报/待验证）
func auditFindingStats(findings []conf.AiAuditFinding) (total, confirmed, fp, pending int) {
	total = len(findings)
	for _, f := range findings {
		switch strings.ToLower(strings.TrimSpace(f.Status)) {
		case "confirmed":
			confirmed++
		case "false_positive":
			fp++
		default:
			pending++
		}
	}
	return
}

// buildFailReport 组装兜底报告 Markdown（确定性，不调用 LLM）
func buildFailReport(in failReportInput) string {
	var sb strings.Builder
	sb.WriteString("# AI 渗透报告（会话未正常完成）\n\n")
	sb.WriteString("> **失败原因**：" + strings.TrimSpace(in.ErrMsg) + "\n")
	if strings.TrimSpace(in.ErrMsg) == "" {
		sb.WriteString("> **失败原因**：未记录具体原因（会话未正常结束）\n")
	}
	sb.WriteString(">\n")
	sb.WriteString("> 本报告基于本次会话已产生的过程与证据**自动汇总生成**；因会话提前结束，分析可能不完整。\n")
	sb.WriteString("> 如需完整报告，请按下方建议调整限制后重新发起会话。\n\n")

	toolCount, urls, last := collectFailActions(in.Steps)
	sb.WriteString("## 一、执行概况\n")
	sb.WriteString(fmt.Sprintf("- 会话状态：%s\n", agentStatusText(in.Status)))
	sb.WriteString(fmt.Sprintf("- 消耗：token %d · 步骤 %d · 工具调用 %d\n", in.TokenUsage, len(in.Steps), toolCount))
	if len(urls) > 0 {
		sb.WriteString("- 访问过的目标（去重，最多 15）：\n")
		for _, u := range urls {
			sb.WriteString("  - " + u + "\n")
		}
	}

	sb.WriteString("\n## 二、已上报的漏洞（report_vuln）\n")
	if len(in.ReportedVulns) == 0 {
		sb.WriteString("- 本次会话未上报漏洞（可能尚未确认，或会话在确认前结束）\n")
	} else {
		names := append([]string(nil), in.ReportedVulns...)
		sort.Strings(names)
		for _, n := range names {
			sb.WriteString("- " + n + "\n")
		}
	}

	if len(in.Findings) > 0 {
		total, confirmed, fp, pending := auditFindingStats(in.Findings)
		sb.WriteString("\n## 三、代码审计发现\n")
		sb.WriteString(fmt.Sprintf("- 候选合计 %d 条 · 已确认 %d · 误报 %d · 待验证 %d\n", total, confirmed, fp, pending))
	}

	sb.WriteString("\n## 四、最后动作（定位卡点）\n")
	if len(last) == 0 {
		sb.WriteString("- （无工具调用记录）\n")
	} else {
		for _, l := range last {
			sb.WriteString("- " + l + "\n")
		}
	}

	sb.WriteString("\n## 五、建议\n")
	sb.WriteString("- " + buildFailSuggestion(in.ErrMsg) + "\n")
	return sb.String()
}
