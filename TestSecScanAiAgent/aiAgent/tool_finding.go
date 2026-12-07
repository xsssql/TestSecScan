package aiAgent

// ============================================================================
// tool_finding —— AI 新发现漏洞上报扫描结果（2026-09-12 新增）
// ============================================================================
// 背景：AI 自动渗透/代码审计会话过程中**新发现**的漏洞此前只在 AI 面板报告里，
// 不写入当前任务的扫描结果树（用户实测：会话发现多个漏洞，扫描结果看不到）。
// 根因是缺少写入通道——get_vuln_list/get_vuln_detail 只读、request_vuln_verify 只派单、
// generate_poc 写全局 POC 模板库、finish 只提交结论，没有任何工具把新发现写进扫描结果。
//
// 本工具补上该通道：AI 实际验证确认一个**此前扫描结果里没有**的漏洞后，
// 用 report_vuln 上报控制器写入 scan_vuln_result（与扫描节点同一张表），
// 扫描结果树即出现该漏洞（URL 节点打「AI自动渗透 / AI代码审计POC」来源标签）。
//
// 与 generate_poc 的区别：
//   - report_vuln  → 写**本任务扫描结果**（漏洞记录，供本次/后续查看），是"发现"；
//   - generate_poc → 写**全局 POC 模板库**（供所有任务扫描用），是"沉淀检测能力"。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	conf "github.com/AiAgent/confType"
)

// reportVulnTool 注册到 buildToolRegistry
func reportVulnTool() *Tool {
	return &Tool{
		Name: "report_vuln",
		Description: "把本次【新发现且已实际验证】的漏洞写入当前任务的扫描结果库，" +
			"使其出现在「扫描结果」树中（URL 节点会标注来源 = AI自动渗透/AI代码审计POC）。\n" +
			"【与 generate_poc 的区别】report_vuln 写**本任务扫描结果**（漏洞发现）；generate_poc 写**全局 POC 模板库**（检测能力沉淀）。\n" +
			"【何时使用】在渗透/审计过程中**新发现**了扫描结果里没有的漏洞，且已用 http_request/oob_check_hits/tcp_request/udp_send 等**实际发送请求验证可利用**，此时调用本工具上报；\n" +
			"  仅做单个原有漏洞的真伪判定（误报/成功）时**不要**调用——那由 finish 的 risk_confirmed 决定标签。\n" +
			"【硬性要求 · request 必填】扫描结果里的每条漏洞都必须是**可复现**的：必须附上**真实发送过**的请求报文。\n" +
			"  未实测/无法构造报文的发现**不允许**上报（控制器会拒绝），请先在「代码审计结果」走 AI 验证构建 POC，或先实际发送一次请求取得报文。\n" +
			"【权限】只写本任务漏洞记录（不改目标、不改漏洞等级），自动执行；发现以 AI 来源标记，供人工在扫描结果中复核。\n\n" +
			"【参数】\n" +
			"  name(必填): 漏洞名称（如：SQL注入-联合注入 / 未授权访问）\n" +
			"  url(必填): 受影响地址。HTTP 用完整 URL（含 http:// 或 https://）；\n" +
			"             TCP/UDP 用 host:port 或 tcp://host:port / udp://host:port 形式\n" +
			"  rank(必填): 等级 critical/high/medium/low（或 4/3/2/1）\n" +
			"  request(必填): 实际发送的请求报文。HTTP = 原始请求报文文本；TCP/UDP = hex 数据（如 73746174730d0a，可带 0x 前缀）\n" +
			"  protocol: 协议 http（默认）/ tcp / udp。tcp/udp 时 request/response 必须为 hex，GUI 会提示「TCP/UDP 对应 POC 数据（Hex）」\n" +
			"  method: HTTP 方法（默认 GET；tcp/udp 可忽略）\n" +
			"  response: 实际收到的响应（可选；TCP/UDP 同样用 hex）\n" +
			"  parameter: 受影响参数名\n" +
			"  description: 漏洞描述/原理\n" +
			"  evidence: 关键证据（响应片段、可复现步骤）\n" +
			"  recommendation: 修复建议\n" +
			"  cve_id: CVE 编号（可选）\n" +
			"【多语言上报（2026-09-27 新增，可选但推荐）】扫描结果的漏洞名称/描述/修复建议支持按查看者界面语言展示：\n" +
			"  nameEn / descriptionEn / recommendationEn：英文的名称/描述/修复建议（能翻译就一并给），\n" +
			"  英文界面的用户将直接看到英文文本；不提供则英文界面回落显示中文原文。\n" +
			"  注意：AI 发现不是模板库漏洞（不实时回库），上报文本即最终展示文本，务必准确完整。\n\n" +
			"【调用示例】\n" +
			"  HTTP：{\"name\":\"SQL注入-联合注入\",\"url\":\"http://10.10.10.192/ping.php?host=127.0.0.1\",\"rank\":\"high\",\"method\":\"GET\",\"parameter\":\"host\",\"request\":\"GET /ping.php?host=127.0.0.1' UNION SELECT ... HTTP/1.1\\r\\nHost: 10.10.10.192\\r\\n\\r\\n\",\"response\":\"HTTP/1.1 200 OK\\r\\n...\",\"evidence\":\"payload 返回数据库版本...\"}\n" +
			"  TCP：{\"name\":\"Redis 未授权访问\",\"url\":\"tcp://10.10.10.192:6379\",\"rank\":\"high\",\"protocol\":\"tcp\",\"request\":\"2a310d0a24340d0a50494e470d0a\",\"evidence\":\"PING 返回 +PONG，无需认证\"}",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":             map[string]any{"type": "string", "description": "漏洞名称（必填）"},
				"url":              map[string]any{"type": "string", "description": "受影响地址（必填）：HTTP 含 scheme 的完整 URL；TCP/UDP 用 host:port 或 tcp://host:port"},
				"rank":             map[string]any{"type": "string", "description": "等级：critical/high/medium/low（或 4/3/2/1）（必填）"},
				"request":          map[string]any{"type": "string", "description": "实际发送的请求报文（必填）：HTTP 为原始请求文本；TCP/UDP 为 hex 数据"},
				"protocol":         map[string]any{"type": "string", "description": "协议：http（默认）/ tcp / udp。tcp/udp 时 request/response 传 hex"},
				"method":           map[string]any{"type": "string", "description": "HTTP 方法（默认 GET）"},
				"response":         map[string]any{"type": "string", "description": "实际收到的响应数据包（可选；TCP/UDP 同样用 hex）"},
				"parameter":        map[string]any{"type": "string", "description": "受影响参数名（可选）"},
				"description":      map[string]any{"type": "string", "description": "漏洞描述/原理（可选）"},
				"evidence":         map[string]any{"type": "string", "description": "关键证据（可选）"},
				"recommendation":   map[string]any{"type": "string", "description": "修复建议（可选）"},
				"nameEn":           map[string]any{"type": "string", "description": "英文漏洞名称（可选，推荐）"},
				"descriptionEn":    map[string]any{"type": "string", "description": "英文漏洞描述（可选，推荐）"},
				"recommendationEn": map[string]any{"type": "string", "description": "英文修复建议（可选，推荐）"},
				"cve_id":           map[string]any{"type": "string", "description": "CVE 编号（可选）"},
			},
			"required": []string{"name", "url", "rank", "request"},
		},
		// PermSafe：只写本任务漏洞记录（不改目标），须无条件可执行——
		// 若标 PermConfirm，任务级自动渗透（Unattended + 默认 policy=deny）会被拦，
		// AI 发现永远进不了扫描结果（正是本次要修的问题）。
		Perm:    PermSafe,
		Execute: executeReportVuln,
	}
}

// executeReportVuln report_vuln 工具执行。
//
// 2026-09-16 收紧（用户实测反馈）：扫描结果树里出现「代码审计发现未包含 HTTP 报文」的条目，
// 用户无从判断是否误报。现要求**上报必须携带真实发送过的请求报文**——缺少 request 直接拒绝，
// 并引导 AI 先实际发送一次请求（或走「代码审计结果」的 AI 验证构建 POC）。
// TCP/UDP 型发现（AI 用 tcp_request/udp_send 探测所得）用 protocol=tcp/udp + hex 报文上报。
func executeReportVuln(ctx context.Context, args map[string]any, s *Session) ToolResult {
	name := strings.TrimSpace(argsGetString(args, "name"))
	rawURL := strings.TrimSpace(argsGetString(args, "url"))
	rankRaw := strings.TrimSpace(argsGetString(args, "rank"))
	if name == "" || rawURL == "" {
		return ToolResult{Success: false, Output: "缺少 name 或 url 参数"}
	}
	if rankRaw == "" {
		return ToolResult{Success: false, Output: "缺少 rank 参数（critical/high/medium/low 或 4/3/2/1）"}
	}

	// 协议归一：空 = http（兼容旧调用）；仅接受 http/tcp/udp
	protocol := strings.ToLower(strings.TrimSpace(argsGetString(args, "protocol")))
	if protocol == "" {
		protocol = "http"
	}
	if protocol != "http" && protocol != "tcp" && protocol != "udp" {
		return ToolResult{Success: false, Output: "protocol 参数无效（允许 http/tcp/udp，缺省为 http）"}
	}

	// 硬性门槛：必须有真实发送过的请求报文，否则该发现不可复现，不得进入扫描结果
	reqText := argsGetString(args, "request")
	if strings.TrimSpace(reqText) == "" {
		return ToolResult{Success: false, Output: "缺少 request 参数：上报扫描结果必须包含**实际发送过**的请求报文" +
			"（HTTP 为原始请求文本；TCP/UDP 为 hex）。请先用 http_request/tcp_request/udp_send 实际发送一次请求取得报文，" +
			"或对代码审计发现走「AI 验证」构建 POC；未实测、无法构造报文的发现不允许上报。"}
	}

	report := conf.AiFindingReport{
		SessionId:      s.Task.SessionId,
		Name:           name,
		URL:            rawURL,
		Rank:           rankRaw,
		Protocol:       protocol,
		Method:         strings.TrimSpace(argsGetString(args, "method")),
		Parameter:      strings.TrimSpace(argsGetString(args, "parameter")),
		Description:    strings.TrimSpace(argsGetString(args, "description")),
		Evidence:       strings.TrimSpace(argsGetString(args, "evidence")),
		Request:        reqText,
		Response:       argsGetString(args, "response"),
		Recommendation: strings.TrimSpace(argsGetString(args, "recommendation")),
		CveID:          strings.TrimSpace(argsGetString(args, "cve_id")),
		// 发现文本书写语言（2026-09-27 多语言标注）：系统提示词强制所有输出一律中文，
		// 故发现文本恒为 cn；将来提示词若改为按界面语言生成，这里同步取会话语言即可
		Language: "cn",
		// 英文翻译（2026-09-27 可选，用户要求同步漏洞上报方式）：AI 能翻译时一并上报，
		// 控制器合并进 Languages["en"]，英文界面直接显示英文（缺省回落中文原文）
		NameEn:           strings.TrimSpace(argsGetString(args, "nameEn")),
		DescriptionEn:    strings.TrimSpace(argsGetString(args, "descriptionEn")),
		RecommendationEn: strings.TrimSpace(argsGetString(args, "recommendationEn")),
	}

	// 经控制器 RPC 入库（复用 OOB 同款请求-应答挂起机制；reqID 经 command3/command4 闭环）
	data, err := oobSendRequest(conf.AiCmdReportFinding, report)
	if err != nil {
		return ToolResult{Success: false, Output: "上报漏洞失败: " + err.Error()}
	}
	var resp conf.AiFindingReportResult
	if err := json.Unmarshal(data, &resp); err != nil {
		return ToolResult{Success: false, Output: "控制器应答解析失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "写入扫描结果被拒绝: " + resp.Error}
	}
	// 记录已上报（会话收尾对账去重用，2026-09-13）
	s.markVulnReported(name)
	// 记录完整负载（2026-09-16）：报告附录要引用其 HTTP 请求/响应报文。
	// 放在"控制器确认入库成功之后"——否则报告会声称上报了、扫描结果里却没有。
	s.recordReportedVuln(report)
	return ToolResult{Success: true, Output: fmt.Sprintf("已上报漏洞「%s」到扫描结果（%s，哈希=%s，协议=%s，含请求报文 %d 字节）。",
		name, resp.Message, resp.VulnHash, protocol, len(reqText))}
}
