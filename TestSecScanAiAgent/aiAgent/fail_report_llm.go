package aiAgent

// ============================================================================
// fail_report_llm —— 失败报告的「AI 优先生成 + 确定性兜底」（2026-09-14 新增）
// ============================================================================
// 需求：会话失败/终止时，**优先调用一次 LLM 生成报告**，且该次调用**不受会话轮数上限、
// 不受 token 预算限制**（否则"因预算耗尽而失败"的会话永远无法产出报告）；只有这次调用
// 真的失败时，才回退到 fail_report.go 的确定性汇总，并在报告里注明"未调用 LLM"。
//
// 为什么值得多花一次 LLM 调用：有些会话里 AI 已经"推理出/怀疑"了漏洞但**没有调用 report_vuln**
// （例如受禁止技能限制、或轮数/预算耗尽），这些内容只存在于 AI 的思路里——由 AI 在收尾时补一份
// 报告，把它作为「AI 推测但未上报的漏洞（待人工确认）」写出来，人工才能据此复核。
//
// 独立性：该调用使用**全新的 context（不继承已取消/超时的会话 ctx）**与固定超时，
// 因此会话超时/终止后仍能执行；token 消耗计入会话展示值，但不参与预算门控。
// ============================================================================

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// failReportLLMTimeoutSec 失败报告 LLM 调用的独立超时（秒）
const failReportLLMTimeoutSec = 120

// failReportSysPrompt 失败报告生成的系统提示词
const failReportSysPrompt = `你是渗透测试/代码审计的**报告撰写助手**。会话因故提前结束，请你根据提供的"会话过程与证据"补写一份**中文 Markdown 报告**。
要求：
1. 报告必须包含以下章节（无内容也要保留标题并写明"无"）：
   ## 一、已确认 / 已写入扫描结果的漏洞
   ## 二、AI 推测但未上报的漏洞（待人工确认）   ← **重点**：把会话中"观察到异常但未上报/未完成验证"的可疑点全部列出，逐条给出：可疑点、依据（请求/响应/代码位置）、你的判断与置信度、建议的人工验证方式
   ## 三、测试过程与覆盖范围
   ## 四、失败原因与后续建议
2. **严禁编造**：只能基于给定证据与已发生的动作；推测项必须显著标注"推测/未验证"，不得写成已确认漏洞。
3. **"已确认"的判定口径**（2026-09-15 更正）：既包含会话内 report_vuln 上报的，也包含**代码审计链路自动写入扫描结果**的
   （任务级审计的 confirmed / POC 已验证发现由系统自动入库，**不经过 report_vuln**，此前提示词只说前者，
   导致审计发现被误归入"未上报"）。凡证据里标注为 confirmed 或 POC 已验证的审计发现，都属"已确认"，**不要**写进"推测"章节。
4. **不要自行转录漏洞明细与报文**：系统会在你的报告之后**自动追加**一节「附：代码审计发现明细」，
   其中包含每条已验证/已确认发现的位置、判定依据与**真实请求/响应报文**。你只需写清楚结论、过程与建议，
   可在正文里按「文件名:行号」引用具体发现，但**无需重复粘贴报文**（避免与附录重复、也避免截断失真）。
5. 只输出 JSON（不要多余文字、不要代码围栏）：{"conclusion":"一句话结论","report":"# 完整 Markdown 报告"}`

// buildFailReportPrompt 组装失败报告生成提示（会话目标 + 过程与证据摘要）
func buildFailReportPrompt(s *Session, status, errMsg string) string {
	var sb strings.Builder
	t := s.Task
	sb.WriteString("## 会话目标\n")
	if t.TaskLevel {
		sb.WriteString("- 类型：任务级 AI 渗透/代码审计（目标为摸清目标面并发现漏洞）\n")
	} else {
		sb.WriteString("- 类型：单条漏洞验证\n")
	}
	if t.VulnDetail.VulnName != "" {
		sb.WriteString("- 漏洞名称：" + t.VulnDetail.VulnName + "\n")
	}
	if t.VulnDetail.URL != "" {
		sb.WriteString("- 目标 URL：" + t.VulnDetail.URL + "\n")
	}
	if q := strings.TrimSpace(t.Question); q != "" {
		sb.WriteString("- 用户特别指令：" + truncateText(q, 500) + "\n")
	}
	if len(t.SeedUrls) > 0 {
		sb.WriteString("- 入口种子（最多 20）：\n")
		for i, u := range t.SeedUrls {
			if i >= 20 {
				break
			}
			sb.WriteString("  - " + u + "\n")
		}
	}

	sb.WriteString("\n## 结束状态\n")
	sb.WriteString("- 状态：" + agentStatusText(status) + "\n")
	sb.WriteString("- 原因：" + strings.TrimSpace(errMsg) + "\n")
	sb.WriteString(fmt.Sprintf("- 消耗：token %d · 步骤 %d\n", s.TokenUsage, len(s.StepTrace)))

	// 已上报漏洞
	s.mu.Lock()
	reported := make([]string, 0, len(s.reportedVulnNames))
	for n := range s.reportedVulnNames {
		reported = append(reported, n)
	}
	findings := append([]conf.AiAuditFinding(nil), s.AuditFindings...)
	steps := append([]map[string]any(nil), s.StepTrace...)
	exchanges := append([]conf.AiHttpExchange(nil), s.HttpExchanges...)
	s.mu.Unlock()

	sb.WriteString("\n## 本次会话已写入扫描结果的漏洞\n")
	sb.WriteString("> 来源有二：① 会话内 report_vuln 上报；② **代码审计链路自动入库**（confirmed / POC 已验证的审计发现，\n")
	sb.WriteString("> 由系统自动写入扫描结果，不经过 report_vuln）。两者都属「已确认」，不要归入推测章节。\n")
	if len(reported) == 0 {
		sb.WriteString("- （无）\n")
	} else {
		for _, n := range reported {
			sb.WriteString("- " + n + "\n")
		}
	}

	if len(findings) > 0 {
		total, confirmed, fp, pending := auditFindingStats(findings)
		sb.WriteString(fmt.Sprintf("\n## 代码审计发现（共 %d：已确认 %d / 误报 %d / 待验证 %d）\n", total, confirmed, fp, pending))
		// 排序（2026-09-15）：**先 POC 已验证、再已确认、最后其它，同级按风险降序**。
		// 此前按原始顺序截断 40 条，重要条目可能被大量同规则命中挤出列表——
		// 于是报告正文只反映出"低价值的那部分"。明细与报文由附录兜底，此处只保证正文口径正确。
		sorted := append([]conf.AiAuditFinding(nil), findings...)
		sort.SliceStable(sorted, func(i, j int) bool {
			ri, rj := auditFindingPromptRank(sorted[i]), auditFindingPromptRank(sorted[j])
			if ri != rj {
				return ri > rj
			}
			return sorted[i].RiskLevel > sorted[j].RiskLevel
		})
		shown := 0
		for _, f := range sorted {
			if shown >= 40 {
				sb.WriteString(fmt.Sprintf("- …（其余 %d 条省略；完整明细见报告末尾「附：代码审计发现明细」）\n", len(sorted)-40))
				break
			}
			if strings.EqualFold(strings.TrimSpace(f.Status), conf.AiAuditFindingPending) {
				continue // 待验证项由附录第三节列出，正文不展开
			}
			tag := f.Status
			if f.PocVerified == 1 {
				tag = "POC已验证"
			}
			sb.WriteString(fmt.Sprintf("- [%s] %s %s:%d", tag, f.RuleName, f.File, f.Line))
			if note := strings.TrimSpace(f.AiNote); note != "" {
				sb.WriteString(" —— " + truncateText(caOneLine(note, 200), 200))
			}
			sb.WriteString("\n")
			shown++
		}
	}

	_, urls, last := collectFailActions(steps)
	if len(urls) > 0 {
		sb.WriteString("\n## 测试过/访问过的目标\n")
		for _, u := range urls {
			sb.WriteString("- " + u + "\n")
		}
	}
	if len(last) > 0 {
		sb.WriteString("\n## 最近的动作（最后 12 条）\n")
		if len(last) > 12 {
			last = last[len(last)-12:]
		}
		for _, l := range last {
			sb.WriteString("- " + l + "\n")
		}
	}
	if len(exchanges) > 0 {
		sb.WriteString("\n## 实际发出的 HTTP 请求（含状态码，最多 25 条）\n")
		for i, ex := range exchanges {
			if i >= 25 {
				break
			}
			sb.WriteString(fmt.Sprintf("- %s %s → %d（%dms）\n", ex.Method, ex.URL, ex.StatusCode, ex.TimeMs))
		}
	}

	sb.WriteString("\n请据此输出 JSON：{\"conclusion\":\"一句话结论\",\"report\":\"# 完整 Markdown 报告\"}。\n")
	sb.WriteString("（提醒：漏洞明细与请求/响应报文会由系统在报告后**自动追加**「附：代码审计发现明细」，你无需转录。）\n")
	return sb.String()
}

// parseFailReportJSON 解析失败报告 JSON（容忍 ``` 围栏与前后杂文本）；
// 解析不出时把整段文本当作 report，结论取首个非空行。
func parseFailReportJSON(content string) (report, conclusion string) {
	s := strings.TrimSpace(content)
	// 去代码围栏
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		var out struct {
			Conclusion string `json:"conclusion"`
			Report     string `json:"report"`
		}
		if jsonUnmarshal(strings.TrimSpace(s[i:j+1]), &out) == nil {
			report = strings.TrimSpace(out.Report)
			conclusion = strings.TrimSpace(out.Conclusion)
			if report != "" {
				return report, conclusion
			}
		}
	}
	// 兜底：整段当报告
	report = strings.TrimSpace(content)
	for _, line := range strings.Split(report, "\n") {
		if l := strings.TrimSpace(strings.TrimLeft(line, "#> -*")); l != "" {
			conclusion = truncateText(l, 200)
			break
		}
	}
	return report, conclusion
}

// llmFailReportBanner AI 生成报告的顶部横幅（说明来源与"需人工确认"）
func llmFailReportBanner(errMsg string) string {
	var sb strings.Builder
	sb.WriteString("> **失败原因**：" + strings.TrimSpace(errMsg) + "\n")
	sb.WriteString(">\n")
	sb.WriteString("> 本报告由 AI 在会话结束后**补充生成**（该次生成**不受会话轮数 / Token 预算限制**，使用独立超时）；\n")
	sb.WriteString("> 其中「AI 推测但未上报的漏洞」为 AI 基于会话过程的推断，**仅供参考、需人工确认**。\n\n")
	return sb.String()
}

// annotateDeterministicFallback 在确定性兜底报告上标注"AI 生成失败"（用户要求的提示）
func annotateDeterministicFallback(deterministicReport, llmErr string) string {
	note := "> 本报告为**确定性自动汇总（未调用 LLM）**：AI 补充生成报告失败"
	if strings.TrimSpace(llmErr) != "" {
		note += "（" + truncateText(strings.TrimSpace(llmErr), 200) + "）"
	}
	note += "。\n\n"
	// 插到标题之后（横幅之前），保证用户第一眼看到
	if i := strings.Index(deterministicReport, "\n"); i >= 0 {
		return deterministicReport[:i+1] + "\n" + note + deterministicReport[i+1:]
	}
	return note + deterministicReport
}

// enrichFailResultWithLLM 失败结果增强：优先用一次独立 LLM 调用生成报告，
// 失败则保留 buildFailResult 已生成的确定性报告并标注原因。无任何进展时跳过 LLM（没有可写的内容）。
func (s *Session) enrichFailResultWithLLM(res *conf.AiTaskResult) {
	if s == nil || res == nil || res.Status == conf.AiTaskDone {
		return
	}
	s.mu.Lock()
	hasWork := len(s.StepTrace) > 0 || len(s.AuditFindings) > 0 || len(s.reportedVulnNames) > 0
	s.mu.Unlock()
	if !hasWork {
		return
	}
	report, conclusion, err := s.generateFailReportWithLLM(res.Status, res.ErrorMsg)
	if err != nil {
		s.LogInfo(conf.LogOption{LangKey: "ai.FailReport-01"}, "", s.Task.SessionId, err)
		res.ReportMarkdown = annotateDeterministicFallback(res.ReportMarkdown, err.Error())
		return
	}
	res.ReportMarkdown = llmFailReportBanner(res.ErrorMsg) + report
	if strings.TrimSpace(conclusion) != "" {
		res.Conclusion = conclusion
	}
	s.LogInfo(conf.LogOption{LangKey: "ai.FailReport-02"}, "", s.Task.SessionId, len(report))
}

// generateFailReportWithLLM 独立 LLM 调用生成失败报告（不受会话轮数/预算限制）。
// 返回 (report, conclusion, err)；err != nil 表示生成失败，调用方应回退确定性汇总。
func (s *Session) generateFailReportWithLLM(status, errMsg string) (string, string, error) {
	if s.LLM == nil {
		return "", "", fmt.Errorf("LLM 客户端未初始化")
	}
	provider := s.EffectiveProvider()
	if strings.TrimSpace(provider.BaseUrl) == "" || strings.TrimSpace(provider.Model) == "" {
		return "", "", fmt.Errorf("LLM 配置不完整（baseUrl/model 为空）")
	}
	// 独立 context：不继承会话 ctx（会话此时可能已超时/被取消），固定超时
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(failReportLLMTimeoutSec)*time.Second)
	defer cancel()

	// 走会话统一漏斗（2026-09-15）：与主循环共用"连续失败"记账；此处已到会话收尾，
	// 即使失败也不会再触发熔断（计数器层面记一笔，便于报告与日志呈现真实失败规模）。
	msg, tokens, err := s.chatLLM(ctx, provider, []chatMessage{
		{Role: "system", Content: failReportSysPrompt},
		{Role: "user", Content: buildFailReportPrompt(s, status, errMsg)},
	}, nil, nil, nil)
	if err != nil {
		return "", "", err
	}
	report, conclusion := parseFailReportJSON(msg.Content)
	if strings.TrimSpace(report) == "" {
		return "", "", fmt.Errorf("LLM 返回内容为空")
	}
	// 计入展示消耗（该调用不受预算门控，循环已结束，不会触发熔断）
	if tokens > 0 {
		s.addToken(tokens)
	}
	return report, conclusion, nil
}
