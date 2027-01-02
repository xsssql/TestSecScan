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
	"strconv"
	"strings"

	conf "github.com/AiAgent/confType"
)

// reportVulnTool 注册到 buildToolRegistry
// normalizeCweID 把模型给的 CWE 标注规整为「CWE-89,CWE-2006」：大小写不敏感、纯数字补前缀、
// 多个可用逗号/竖线/分号/空白分隔、去重；不合规的片段丢弃（全空则返回空串）。
func normalizeCweID(raw string) string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '|' || r == ';' || r == ' ' || r == '\t' || r == '，' || r == '、' || r == '；'
	}) {
		p := strings.ToUpper(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "CWE-") {
			p = strings.TrimPrefix(p, "CWE-")
		}
		if p == "" {
			continue
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				p = ""
				break
			}
		}
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, "CWE-"+p)
	}
	return strings.Join(out, ",")
}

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
			"【权限】只写本任务漏洞记录（不改目标、不改漏洞等级），自动执行；发现以 AI 来源标记，供人工在扫描结果中复核。\n" +
			"【什么不该上报】账号/用户枚举、账号存在性判断、响应耗时差异这类低影响判据，以及宽松 CORS 这类低产出配置问题，" +
			"只有能直接串进账号接管/认证绕过/批量数据泄露时才作为漏洞上报（description 写清串起来的那一步）；" +
			"入口不同、参数不同、攻击者权限等级不同就是不同的漏洞，不要合并成一条。\n\n" +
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
			"  cwe_id: CWE 弱点分类（推荐）：如 CWE-89；多个用逗号分隔。只标与实测证据对应的类别，拿不准就留空，不要猜\n" +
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
				"cwe_id":           map[string]any{"type": "string", "description": "CWE 弱点分类（推荐）：如 CWE-89，多个用逗号分隔；拿不准留空"},
				"not_tested":       map[string]any{"type": "boolean", "description": "源码/静态分析已确认但被禁止技能或无害化要求拦下、未能实测时为 true；此时必须写 blocked_reason，request 里放构建好的 POC"},
				"blocked_reason":   map[string]any{"type": "string", "description": "未实测原因（not_tested=true 时必填）"},
				"force":            map[string]any{"type": "boolean", "description": "同一发现补充新证据、覆盖本会话此前的上报时为 true"},
				"evidence_refs": map[string]any{"type": "array", "description": "流量证据绑定：引用工具返回值里的 seq，形如 [{\"seq\":12,\"role\":\"baseline\"},{\"seq\":13,\"role\":\"proof\",\"note\":\"id 回显\"}]。" +
					"role 取 baseline（基线）/ proof（证明）/ verification（复验）/ supporting（佐证）。只能引用本会话工具实际返回过的 seq；建议至少绑一条 baseline 和一条 proof"},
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

	// 未实测标记（2026-12-19 补齐）：系统提示词要求「源码确认但被禁止技能/无害化要求拦下、未能实测」
	// 的发现用 not_tested=true + blocked_reason 上报，扫描结果打「禁止AI测试项」标签供人工复核——
	// 但工具入口此前并未解析这两个参数（结构体与报告附录早就支持），提示词与工具不一致。
	notTested := argsGetBool(args, "not_tested", false)
	blockedReason := strings.TrimSpace(argsGetString(args, "blocked_reason"))
	if notTested && blockedReason == "" {
		return ToolResult{Success: false, Output: "not_tested=true 时必须写 blocked_reason（被什么拦下：禁止技能 / 无害化要求 / 会被破坏的数据等）。"}
	}

	// 会话内发现指纹（2026-12-19，见 finding_gate.go）：同一漏洞换着名字重复上报 → 拦下。
	// 控制器按 (name, method, url) 去重，改个名字就能重复入库；这里按 归一化名称×host×路径 判。
	if prev, dup := sessionFindingExists(s, findingFingerprint(name, rawURL)); dup && !argsGetBool(args, "force", false) {
		return ToolResult{Success: false, Output: "本会话已上报过同一条发现（「" + prev + "」）。同一漏洞不要重复上报；" +
			"如果是补充新证据，请带 force=true 重新上报覆盖，并在 evidence 里写清楚新增了什么。"}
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
		CweID:          normalizeCweID(argsGetString(args, "cwe_id")),
		// 发现文本书写语言（2026-09-27 多语言标注）：系统提示词强制所有输出一律中文，
		// 故发现文本恒为 cn；将来提示词若改为按界面语言生成，这里同步取会话语言即可
		Language: "cn",
		// 英文翻译（2026-09-27 可选，用户要求同步漏洞上报方式）：AI 能翻译时一并上报，
		// 控制器合并进 Languages["en"]，英文界面直接显示英文（缺省回落中文原文）
		NameEn:           strings.TrimSpace(argsGetString(args, "nameEn")),
		DescriptionEn:    strings.TrimSpace(argsGetString(args, "descriptionEn")),
		RecommendationEn: strings.TrimSpace(argsGetString(args, "recommendationEn")),
		NotTested:        notTested,
		BlockedReason:    blockedReason,
	}

	// 报文溯源 + 证据核验（2026-12-19，见 finding_gate.go）：把上报的请求片段与 evidence 对照本会话
	// 观察日志（实际发送过的调用与工具输出）。对不上**不拒绝入库**，但带 EvidenceVerified=false——
	// 误报的判断权留给人工，同时让"编出来的证据"无处藏身。未实测发现不做溯源（本来就没发过）。
	verification := ""
	if !notTested {
		if ok, note := verifyFindingRequest(s.getObservations(), protocol, reqText); ok {
			report.EvidenceVerified = true
		} else {
			report.EvidenceNote = "请求报文未能与实际发送记录对上：" + note
			verification = "\n⚠ " + report.EvidenceNote
		}
		if evLines := ledgerEvidenceLines(argsGetString(args, "evidence")); len(evLines) > 0 {
			if ok, note := s.getObservations().verify(ledgerCleanEvidence(evLines)); !ok {
				if report.EvidenceNote != "" {
					report.EvidenceNote += "；"
				}
				report.EvidenceNote += "evidence 未逐字命中工具输出：" + note
				verification += "\n⚠ evidence 里有内容不是工具输出的原文（" + firstLine(note) + "）。"
			}
		}
	}

	// cwe_id 真实性校验（第三轮 T4，2026-12-19）：对照内置 CWE 库，查不到的编号**保留但提示**。
	// 不丢弃：内置库只含 CWE 视图 1000 的 956 条，不是全集（我方示例里的 CWE-2006、内置 POC 的
	// CWE-142748 都不在其中），丢弃会把合法编号静默删掉。提示只为拦住"随手编的编号"。
	if report.CweID != "" {
		if _, unknown := filterKnownCwe(report.CweID); len(unknown) > 0 {
			note := "cwe_id 未能通过内置 CWE 库核对（库里没有这些编号，确认是否写对）：" + strings.Join(unknown, ",")
			verification += "\n⚠ " + note + "。可用 knowledge_lookup 查询；确实正确则无需修改。"
			if report.EvidenceNote == "" {
				report.EvidenceNote = note
			}
		}
	}

	// 流量证据绑定（R2，2026-12-19，见 evidence_refs.go）：引用观察日志里的真实交互；引用不存在的 seq 整个上报被拒
	refs, refErr := parseEvidenceRefs(s, args)
	if refErr != nil {
		return ToolResult{Success: false, Output: "evidence_refs 无效：" + refErr.Error()}
	}
	if len(refs) == 0 && !notTested {
		// 模型没给 evidence_refs：按上报报文自动绑定（见 autoBindEvidenceRefs）
		if auto := autoBindEvidenceRefs(s, protocol, reqText); len(auto) > 0 {
			refs = auto
			report.EvidenceRefs = refs
			report.EvidenceNote = "evidence_refs 未提供，系统已按上报报文自动绑定 " + strconv.Itoa(len(auto)) + " 条真实交互"
			verification += "\nℹ 未提供 evidence_refs，系统已自动绑定 " + strconv.Itoa(len(auto)) + " 条实际交互（下次请显式传 evidence_refs 并带 cwe_id）。"
		}
	}
	report.EvidenceRefs = refs
	if rn := evidenceRoleNote(refs); rn != "" {
		if report.EvidenceNote != "" {
			report.EvidenceNote += "；"
		}
		report.EvidenceNote += rn
		verification += "\n⚠ " + rn + "。"
	}

	// 经控制器 RPC 入库（复用 OOB 同款请求-应答挂起机制；reqID 经 command3/command4 闭环）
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
		name, resp.Message, resp.VulnHash, protocol, len(reqText)) + verification}
}
