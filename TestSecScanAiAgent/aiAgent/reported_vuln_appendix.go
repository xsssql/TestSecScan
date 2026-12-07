package aiAgent

// reported_vuln_appendix.go —— 任务报告「AI 上报漏洞明细（含可复现报文）」附录（2026-09-16 新增）
//
// 背景（用户实测反馈）："任务报告自动生成的还是太简陋了……我在看 AI 测试的会话过程中出现过
// 上报漏洞 report_vuln，但是任务里面并没有上报漏洞相关的 HTTP 请求和响应数据；
// 另外会话过程里有提示「（POC 验证成功，已附可复现报文）」——既然 POC 验证成功，
// 那么一定是有发起 HTTP 请求的，这种也需要把 HTTP 请求和响应用代码框的形式展示到任务报告里面。"
//
// 根因：会话只把 `report_vuln` 的**漏洞名**记进 `reportedVulnNames`（用于去重），
// 完整负载（含 Request/Response）在 `oobSendRequest` 之后就丢了——报告无从引用。
// 而既有 `buildAuditFindingsAppendix` 只覆盖 `AuditFindings`（代码审计粗筛发现），
// **不含** `report_vuln` 上报的漏洞（AI 渗透新发现、收尾对账补报的审计发现都走这条通道）。
//
// 设计：与会话内上报**同源**的确定性附录——载荷在 `recordReportedVuln` 时就存了快照，
// 报告生成时直接渲染，不经 LLM 转述（LLM 会改写/截断报文，而报文是证据）。
//
// 体量控制：条目上限 + 报文按字节截断（截断处显式标注，便于读者知道"后面还有"）。

import (
	"fmt"
	"strings"

	conf "github.com/AiAgent/confType"
)

const (
	// reportedVulnAppendixMax 附录中展开的漏洞条数上限（其余只计数，避免报告膨胀）
	reportedVulnAppendixMax = 30
	// reportedVulnReqBytes / reportedVulnRespBytes 报文截断长度。
	// 比审计附录（900/1400）放宽：这类条目是"会话真实发现并上报的漏洞"，
	// 报文往往包含关键的 payload 与回显，截太短会让报告失去可复现价值。
	reportedVulnReqBytes  = 2500
	reportedVulnRespBytes = 6000
)

// buildReportedVulnsAppendix 由会话内已上报的漏洞负载生成报告附录（无记录时返回空串）。
//
// 每条给出：等级 / 目标 / 协议 / 参数 / 描述 / 证据 / 修复建议 + **请求与响应报文代码块**。
// 报文用 ```http 围栏（GUI 的 Markdown 渲染器把围栏块渲染为 <pre class="md-code">）；
// TCP/UDP 型发现（报文为 hex）改用 ```text 并标注协议，避免被误读为 HTTP 报文。
func buildReportedVulnsAppendix(reports []conf.AiFindingReport) string {
	if len(reports) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n\n---\n\n## 附：AI 上报漏洞明细（含可复现报文）\n\n")
	sb.WriteString(fmt.Sprintf("> 本会话经 `report_vuln` 上报 **%d** 条漏洞到任务扫描结果；"+
		"下列报文为**实际发送的请求与收到的响应**，可据此复现。\n", len(reports)))

	shown := len(reports)
	if shown > reportedVulnAppendixMax {
		shown = reportedVulnAppendixMax
	}
	for i := 0; i < shown; i++ {
		rep := reports[i]
		sb.WriteString(fmt.Sprintf("\n### %d. %s\n\n", i+1, strings.TrimSpace(rep.Name)))
		if lv := aiReportRankText(rep.Rank); lv != "" {
			sb.WriteString(fmt.Sprintf("- **等级**：%s\n", lv))
		}
		proto := normalizeReportProtocol(rep.Protocol)
		method := strings.ToUpper(strings.TrimSpace(rep.Method))
		target := strings.TrimSpace(rep.URL)
		switch {
		case proto == "http" && method != "":
			sb.WriteString(fmt.Sprintf("- **目标**：`%s %s`\n", method, target))
		case proto == "http":
			sb.WriteString(fmt.Sprintf("- **目标**：`%s`\n", target))
		default:
			// 非 HTTP：URL 已是 tcp://host:port 形式，方法无意义
			sb.WriteString(fmt.Sprintf("- **目标**：`%s`（%s 协议）\n", target, strings.ToUpper(proto)))
		}
		if p := strings.TrimSpace(rep.Parameter); p != "" {
			sb.WriteString(fmt.Sprintf("- **参数**：`%s`\n", p))
		}
		if cve := strings.TrimSpace(rep.CveID); cve != "" {
			sb.WriteString(fmt.Sprintf("- **CVE**：%s\n", cve))
		}
		if d := strings.TrimSpace(rep.Description); d != "" {
			sb.WriteString("- **描述**：" + caOneLine(d, 600) + "\n")
		}
		if ev := strings.TrimSpace(rep.Evidence); ev != "" {
			sb.WriteString("- **证据**：" + caOneLine(ev, 600) + "\n")
		}
		if rc := strings.TrimSpace(rep.Recommendation); rc != "" {
			sb.WriteString("- **修复建议**：" + caOneLine(rc, 400) + "\n")
		}
		if rep.NotTested {
			// 兼容旧版 AiAgent 的历史记录（新链路已强制要求真实报文）
			reason := strings.TrimSpace(rep.BlockedReason)
			if reason == "" {
				reason = "受策略限制未实测"
			}
			sb.WriteString("- **未实测**：" + caOneLine(reason, 200) + "\n")
		}

		// 报文：代码块（用户明确要求"用代码框的形式展示"）
		fence := "http"
		if proto != "http" {
			fence = "text"
		}
		if req := strings.TrimSpace(rep.Request); req != "" {
			sb.WriteString("\n**请求报文**\n\n```" + fence + "\n" + truncStr(req, reportedVulnReqBytes) + "\n```\n")
		} else {
			sb.WriteString("\n> 该条目未附请求报文（历史数据或上报时未携带）。\n")
		}
		if resp := strings.TrimSpace(rep.Response); resp != "" {
			sb.WriteString("\n**响应报文**\n\n```" + fence + "\n" + truncStr(resp, reportedVulnRespBytes) + "\n```\n")
		} else if rep.NotTested {
			// 危险操作未发送（2026-09-16）：说明"为什么没有响应"（否则读者以为漏抓了）
			reason := strings.TrimSpace(rep.BlockedReason)
			if reason == "" {
				reason = "受策略限制未实测"
			}
			sb.WriteString("\n> **未发送**：" + caOneLine(reason, 300) + "\n")
		} else {
			sb.WriteString("\n> 该条目未附响应报文（可能未取得响应，或在`证据`中说明了判定依据）。\n")
		}
	}
	if len(reports) > shown {
		sb.WriteString(fmt.Sprintf("\n（另有 %d 条上报漏洞未展开，可在「扫描结果」树中查看）\n",
			len(reports)-shown))
	}
	return sb.String()
}

// normalizeReportProtocol 上报负载的协议归一（空/"https"/未知 → http），与
// `normalizePocProtocolName`、控制器 `normalizePocProtocol` 同口径。
func normalizeReportProtocol(raw string) string {
	switch p := strings.ToLower(strings.TrimSpace(raw)); p {
	case "tcp", "udp":
		return p
	default:
		return "http"
	}
}

// aiReportRankText 上报等级的可读文案（critical/high/medium/low 或 4/3/2/1 或中文别名都认）。
// 识别不到时原样返回（不编造等级）。
func aiReportRankText(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "严重", "4":
		return "严重（critical）"
	case "high", "高危", "3":
		return "高危（high）"
	case "medium", "中危", "2":
		return "中危（medium）"
	case "low", "低危", "1":
		return "低危（low）"
	}
	return strings.TrimSpace(raw)
}
