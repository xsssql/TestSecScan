package aiAgent

// audit_report_appendix.go —— 任务报告「代码审计发现明细（含 POC 报文）」附录（2026-09-15 新增）
//
// 背景（用户实测）：任务报告"跟没有一样、非常简陋"——扫描结果里已有一批审计出来的漏洞
// （且带请求/响应报文），但报告里**看不到它们的明细，也完全没有报文**。
//
// 查因（真机会话 ais-f4221990 的 result.json）：
//   - `AuditFindings` 里 **177 条**发现（含 8 条 POC 已验证、36 条已确认）就在结果结构里；
//   - 但 `ReportMarkdown` 只有 3281 字：失败报告走 LLM 生成，而喂给 LLM 的提示词把审计发现
//     压成 `[状态] 规则名 文件:行` 一行，**待验证项还被显式 continue 跳过**，
//     `AiNote`（判定依据）/ `FixAdvice` / `Poc*`（请求与响应报文）**一个都没进去**；
//   - `HttpExchanges` 也只传 method/url/status/ms（该结构本就没有响应体字段）；
//   - 于是 LLM 只能写出"共 177 条：已确认 36 / 误报 35 / 待验证 106"这种统计，报文无从谈起。
//
// 设计选择：**不靠 LLM 转述明细，改为确定性附录**。
//   - 审计发现是**结构化数据 + 精确报文**，让 LLM 复述既可能丢条目、也可能改写报文，
//     而提示词一放大又会让报告生成调用超预算；
//   - 确定性附录保证"每条已验证/已确认发现及其可复现报文"必然出现在报告里，
//     与 LLM 叙述互补（叙述讲结论，附录给证据）；
//   - 同一条路径同时覆盖 done 与 failed（两者都要经过 finishResultFromArgs / buildFailResult）。
//
// 体量控制：已验证项带报文（上限 15 条、报文各截断），已确认项一行式（上限 60），
// 待验证项只列位置（上限 40）——避免报告膨胀到无法阅读。

import (
	"fmt"
	"sort"
	"strings"

	conf "github.com/AiAgent/confType"
)

const (
	auditAppendixMaxVerified  = 15 // 带完整报文的"已验证"条目上限
	auditAppendixMaxConfirmed = 60 // 一行式"已确认"条目上限
	auditAppendixMaxPending   = 40 // 仅列位置的"待验证"条目上限
	// 报文截断长度（2026-09-16 放宽）：原 900/1400 对真实响应偏紧——POC 回显常常在响应体
	// 中段（如报错注入的数据库错误、命令执行的回显），截太短会让"可复现证据"失去价值。
	// 用户实测反馈"报告太简陋、看不到请求响应"，故放宽到能容纳典型报文。
	auditAppendixReqBytes  = 2000
	auditAppendixRespBytes = 4000
	// auditAppendixPacketsPerFinding 单条发现最多展开的 POC 轮次数（多轮尝试时逐轮展示）
	auditAppendixPacketsPerFinding = 3
)

// buildAuditFindingsAppendix 由审计发现生成报告附录（无发现时返回空串，不产生空章节）。
//
// 分三档呈现，按"证据强度"排序：
//  1. **已通过 POC 真实验证**（PocVerified=1）：完整给出判定依据、POC 请求与响应报文
//     —— 这部分是"可复现证据"，也是用户最关心的；
//  2. **已确认（源码判定）**：一行式列出 位置 + 判定依据摘要（含 POC 尝试失败原因）；
//  3. **待验证**：只列位置清单（不展开，避免淹没前两档）。
//
// 误报（false_positive）不展开，只在汇总行给数量——它们是"排除项"，展开对报告读者无益。
func buildAuditFindingsAppendix(findings []conf.AiAuditFinding) string {
	if len(findings) == 0 {
		return ""
	}
	var verified, dryRun, confirmed, pending, falsePos []conf.AiAuditFinding
	for _, f := range findings {
		switch {
		case f.PocVerified == 1:
			verified = append(verified, f)
		case f.PocDryRun == 1:
			// 危险操作「已构建但未发送」（2026-09-16）：POC 已按审计规则构建（具体可复现），
			// 但未向目标发送故无响应。**必须单独成组并展开报文**——此前会落进「待验证」
			// 只列一行位置，用户看不到 POC（真机验证发现的缺陷，正是用户反馈的现象）。
			dryRun = append(dryRun, f)
		case strings.EqualFold(strings.TrimSpace(f.Status), conf.AiAuditFindingFalsePositive):
			falsePos = append(falsePos, f)
		case strings.EqualFold(strings.TrimSpace(f.Status), conf.AiAuditFindingConfirmed):
			confirmed = append(confirmed, f)
		default:
			pending = append(pending, f)
		}
	}
	// 稳定排序：已验证按等级降序（严重优先），同等级按文件行号，保证报告可复现
	byRisk := func(list []conf.AiAuditFinding) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].RiskLevel != list[j].RiskLevel {
				return list[i].RiskLevel > list[j].RiskLevel
			}
			if list[i].File != list[j].File {
				return list[i].File < list[j].File
			}
			return list[i].Line < list[j].Line
		})
	}
	byRisk(verified)
	byRisk(dryRun)
	byRisk(confirmed)
	byRisk(pending)

	var sb strings.Builder
	sb.WriteString("\n\n---\n\n## 附：代码审计发现明细\n\n")
	sb.WriteString(fmt.Sprintf("> 本次审计共 **%d** 条发现：**已通过 POC 真实验证 %d** · 已构建 POC（危险操作·未发送）%d · "+
		"已确认（源码判定）%d · 误报 %d · 待验证 %d。\n",
		len(findings), len(verified), len(dryRun), len(confirmed), len(falsePos), len(pending)))
	if len(verified) > 0 {
		sb.WriteString(">\n> 下列「已验证」条目附**实际发送的请求与收到的响应**，可按报文复现。\n")
	}
	if len(dryRun) > 0 {
		sb.WriteString(">\n> 下列「已构建 POC（未发送）」条目为**危险操作**：POC 已按审计规则构建为具体可复现请求，" +
			"但**未向目标发送**（防数据脏写/大量文件写入），故无响应报文；请人工确认后手动发起。\n")
	}

	// ── 一、已通过 POC 真实验证（含报文）──
	if len(verified) > 0 {
		sb.WriteString("\n### 一、已通过 POC 真实验证（含可复现报文）\n\n")
		for i, f := range verified {
			if i >= auditAppendixMaxVerified {
				sb.WriteString(fmt.Sprintf("\n（另有 %d 条已验证发现未展开，可在「代码审计结果」面板查看）\n",
					len(verified)-auditAppendixMaxVerified))
				break
			}
			sb.WriteString(fmt.Sprintf("#### %d. %s\n\n", i+1, auditFindingTitle(f)))
			writePocFindingBody(&sb, f, false)
			sb.WriteString("\n")
		}
	}

	// ── 二、已构建 POC（危险操作·未发送，含可复现报文）──
	// 2026-09-16 新增：这类发现**有具体 POC 但没有响应**（危险操作不实测），
	// 此前会落进「待验证」只列一行位置 → 用户看不到 POC（正是用户反馈的现象）。
	if len(dryRun) > 0 {
		sb.WriteString("\n### 二、已构建 POC（危险操作·未发送，含可复现报文）\n\n")
		sb.WriteString("> 下列发现经源码判定存在且可达，AI 已构建**具体可复现的 POC 请求**；" +
			"因属危险操作（可能造成目标数据脏写或大量文件写入）**未向目标发送**，故无响应报文。\n" +
			"> 可复制报文人工确认后手动发起（也可在「代码审计结果」面板点「AI验证」重跑）。\n\n")
		for i, f := range dryRun {
			if i >= auditAppendixMaxVerified {
				sb.WriteString(fmt.Sprintf("\n（另有 %d 条已构建 POC 未展开，可在「代码审计结果」面板查看）\n",
					len(dryRun)-auditAppendixMaxVerified))
				break
			}
			sb.WriteString(fmt.Sprintf("#### %d. %s\n\n", i+1, auditFindingTitle(f)))
			writePocFindingBody(&sb, f, true)
			sb.WriteString("\n")
		}
	}

	// ── 三、已确认（源码判定，POC 未通过）──
	if len(confirmed) > 0 {
		sb.WriteString("\n### 三、已确认（源码判定，未取得可复现报文）\n\n")
		sb.WriteString("> 源码层面判定存在且可达，但未通过 POC 真实验证（多为载荷需按目标平台适配，或验证额度不足）。\n\n")
		for i, f := range confirmed {
			if i >= auditAppendixMaxConfirmed {
				sb.WriteString(fmt.Sprintf("- …（其余 %d 条省略，可在「代码审计结果」面板查看）\n", len(confirmed)-auditAppendixMaxConfirmed))
				break
			}
			sb.WriteString("- " + auditFindingTitle(f) + fmt.Sprintf("（`%s:%d`）", strings.TrimSpace(f.File), f.Line))
			if note := strings.TrimSpace(f.AiNote); note != "" {
				sb.WriteString(" —— " + caOneLine(note, 160))
			}
			if perr := strings.TrimSpace(f.PocError); perr != "" {
				sb.WriteString("｜POC 未通过：" + caOneLine(perr, 120))
			}
			sb.WriteString("\n")
		}
	}

	// ── 三、待验证（仅位置）──
	if len(pending) > 0 {
		sb.WriteString("\n### 四、待验证（仅列位置）\n\n")
		for i, f := range pending {
			if i >= auditAppendixMaxPending {
				sb.WriteString(fmt.Sprintf("- …（其余 %d 条省略）\n", len(pending)-auditAppendixMaxPending))
				break
			}
			sb.WriteString(fmt.Sprintf("- `%s:%d` %s\n", strings.TrimSpace(f.File), f.Line, auditFindingName(f)))
		}
	}
	return sb.String()
}

// pocFence POC 报文代码块的围栏语言：HTTP 用 http 高亮；TCP/UDP 的 hex 报文用 text
// （用 http 高亮会误导读者以为那是 HTTP 报文）。
func pocFence(proto string) string {
	if proto == "http" {
		return "http"
	}
	return "text"
}

// writePocPacketsBlock 逐轮渲染 POC 报文（多轮尝试时每轮一节），返回是否有内容写出。
//
// 返回 false 时调用方回退到单值字段：老数据 `PocPackets` 为空（该字段 2026-09-16 才落库），
// 只有 PocRequest/PocResponse（=最后一轮）。两条路径都能出报文，不出现"有报文但报告空"。
func writePocPacketsBlock(sb *strings.Builder, f conf.AiAuditFinding, proto string) bool {
	if len(f.PocPackets) == 0 {
		return false
	}
	fence := pocFence(proto)
	written := 0
	for _, p := range f.PocPackets {
		if written >= auditAppendixPacketsPerFinding {
			sb.WriteString(fmt.Sprintf("\n（另有 %d 轮尝试未展开）\n", len(f.PocPackets)-written))
			break
		}
		req := strings.TrimSpace(p.Request)
		resp := strings.TrimSpace(p.Response)
		if req == "" && resp == "" {
			continue // 空报文轮次不占篇幅（理论上不会出现）
		}
		written++
		round := p.Round
		if round <= 0 {
			round = written
		}
		sb.WriteString(fmt.Sprintf("\n**第 %d 轮**\n", round))
		if p.DryRun {
			sb.WriteString("\n> **未发送（危险操作）**：已构建但未向目标发送，故无响应；请人工确认后手动发起。\n")
		}
		if p.Error != "" {
			sb.WriteString("\n> " + caOneLine(p.Error, 300) + "\n")
		}
		if req != "" {
			sb.WriteString("\n```" + fence + "\n" + truncStr(req, auditAppendixReqBytes) + "\n```\n")
		}
		if resp != "" {
			sb.WriteString("\n```" + fence + "\n" + truncStr(resp, auditAppendixRespBytes) + "\n```\n")
		}
	}
	return written > 0
}

// auditFindingTitle 报告条目标题：规则名 +（可选）CWE
func auditFindingTitle(f conf.AiAuditFinding) string {
	name := auditFindingName(f)
	if name == "" {
		name = "未命名发现"
	}
	return name
}

// auditFindingPromptRank 报告提示词里的排序权重：POC 已验证 > 已确认 > 误报/待验证。
// 用于保证 40 条截断时"最有价值的发现"不会被大量同规则命中挤出列表。
func auditFindingPromptRank(f conf.AiAuditFinding) int {
	if f.PocVerified == 1 {
		return 3
	}
	switch strings.ToLower(strings.TrimSpace(f.Status)) {
	case conf.AiAuditFindingConfirmed:
		return 2
	case conf.AiAuditFindingFalsePositive:
		return 1
	}
	return 0
}

// writePocFindingBody 写出一条发现的详情（位置/类型/判定依据/修复建议 + 验证请求 + 报文）。
//
// 抽出来的原因（2026-09-16）：「已验证」与「已构建 POC·未发送」两档的条目结构完全一致，
// 只差"未发送"的说明口径。原先内联在 verified 循环里，新增一档就得复制一遍——
// 复制出来的两份必然漂移（例如一边修了协议感知、另一边没修）。
//
// dryRun=true 时额外说明"为什么没有响应"：危险操作按策略未发送（用户诉求：
// 这类 POC 不实测但要把构建好的具体请求给出来，交人工确认后手动发起）。
func writePocFindingBody(sb *strings.Builder, f conf.AiAuditFinding, dryRun bool) {
	sb.WriteString(fmt.Sprintf("- **位置**：`%s:%d`\n", strings.TrimSpace(f.File), f.Line))
	if cwe := strings.TrimSpace(f.CweId); cwe != "" {
		sb.WriteString(fmt.Sprintf("- **类型**：%s\n", cwe))
	}
	if note := strings.TrimSpace(f.AiNote); note != "" {
		sb.WriteString("- **判定依据**：" + caOneLine(note, 500) + "\n")
	}
	if adv := strings.TrimSpace(f.FixAdvice); adv != "" {
		sb.WriteString("- **修复建议**：" + caOneLine(adv, 400) + "\n")
	}
	if dryRun {
		sb.WriteString("- **发送状态**：⚠ **未发送**（危险操作，防数据脏写/大量文件写入）——报文供人工确认后手动发起\n")
	}
	method := strings.ToUpper(strings.TrimSpace(f.PocMethod))
	if method == "" {
		method = "GET"
	}
	// 协议感知的验证摘要行（2026-09-16）：TCP/UDP 无 HTTP 状态码语义，
	// 强行写 "→ HTTP 0" 会误导读者；dry-run 无状态码同样不该写 "→ HTTP 0"。
	pocProto := normalizeReportProtocol(f.PocProtocol)
	switch {
	case pocProto != "http":
		sb.WriteString(fmt.Sprintf("- **验证请求**：`%s`（%s 协议，报文为 hex）\n",
			strings.TrimSpace(f.PocUrl), strings.ToUpper(pocProto)))
	case dryRun:
		sb.WriteString(fmt.Sprintf("- **验证请求**：`%s %s`（未发送，无状态码）\n", method, strings.TrimSpace(f.PocUrl)))
	default:
		sb.WriteString(fmt.Sprintf("- **验证请求**：`%s %s` → HTTP %d\n", method, strings.TrimSpace(f.PocUrl), f.PocStatusCode))
	}
	// 报文：优先逐轮（PocPackets，多轮尝试时每轮一条），否则回退单值字段（=最后一轮）。
	// 2026-09-16：此前只渲染单值字段，多轮尝试时前面几轮"试了什么"在报告里完全看不到。
	if !writePocPacketsBlock(sb, f, pocProto) {
		if req := strings.TrimSpace(f.PocRequest); req != "" {
			sb.WriteString("\n**请求报文**\n\n```" + pocFence(pocProto) + "\n" + truncStr(req, auditAppendixReqBytes) + "\n```\n")
		}
		if resp := strings.TrimSpace(f.PocResponse); resp != "" {
			sb.WriteString("\n**响应报文**\n\n```" + pocFence(pocProto) + "\n" + truncStr(resp, auditAppendixRespBytes) + "\n```\n")
		} else if dryRun || f.PocDryRun == 1 {
			// 危险操作未发送（2026-09-16）：明确"为什么没有响应"，否则读者以为漏抓了
			sb.WriteString("\n> **未发送（危险操作）**：该 POC 已按审计规则构建但未向目标发送" +
				"（防止数据脏写/大量文件写入），故无响应报文；请人工确认后手动发起。\n")
		} else if perr := strings.TrimSpace(f.PocError); perr != "" {
			sb.WriteString("\n> 未保留响应报文：" + caOneLine(perr, 300) + "\n")
		}
	}
}
