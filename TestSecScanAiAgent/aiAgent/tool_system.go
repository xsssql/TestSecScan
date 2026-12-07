package aiAgent

// ============================================================
// tool_system —— 系统融合工具组（2026-09-01 新增）
// ============================================================
// AI 通过本工具组与扫描节点/漏洞库/代码审计规则完全融合，避免「裸奔」发 HTTP：
//   - get_vuln_list       查任务关联漏洞列表（按 TaskIde 过滤）
//   - get_vuln_detail     查单条漏洞完整明细（含 Requests 数据包）
//   - list_scan_nodes     列在线扫描节点（NodeUUID/Name/IP/状态/CPU/内存）
//   - request_vuln_verify 派漏洞给扫描节点走 GoPocTest 验证（异步）
//   - list_audit_rules    读控制器端代码审计规则集
//
// 所有工具均调用 systemSendQuery（内部复用 oobSendRequest 挂起-应答），
// 由控制器侧 dispatch.AiSystemQuery 分发。全部为只读/派单操作——
// 派单只发送 GoPocTest 任务不写漏洞库，因此统一标 PermSafe。
// ============================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	conf "github.com/AiAgent/confType"
)

// systemTools 系统融合工具组
func systemTools() []*Tool {
	return []*Tool{
		{
			Name: "get_vuln_list",
			Description: "查询指定任务下所有漏洞的轻量元信息列表（TaskIde 必填）。" +
				"用于 AI 在渗透过程中需要查看同一任务下其他漏洞（如已确认的同类漏洞、关联漏洞）时使用，" +
				"返回每条漏洞的 VulnHash/VulnName/Rank/URL/HttpMethod/CveID/CvssScore/Confidence/VulnID，" +
				"不携带 Requests 完整数据包（要看具体报文用 get_vuln_detail）。" +
				"\n\n【权限】只读，自动执行。" +
				"\n\n【调用示例】" +
				"\n  全部漏洞：`{\"taskIde\":\"task-abc-001\",\"limit\":50}`" +
				"\n  仅高危及以上：`{\"taskIde\":\"task-abc-001\",\"minRank\":\"high\",\"limit\":20}`" +
				"\n  仅 SQL 注入类：`{\"taskIde\":\"task-abc-001\",\"vulnNameFilter\":\"SQL\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskIde":        map[string]any{"type": "string", "description": "任务 ID（必填），仅查该任务下的漏洞"},
					"minRank":        map[string]any{"type": "string", "description": "可选，最低等级过滤：critical/high/medium/low/info；空=全部"},
					"limit":          map[string]any{"type": "integer", "description": "可选，返回条数上限（默认 50，上限 500）"},
					"vulnNameFilter": map[string]any{"type": "string", "description": "可选，按漏洞名称子串过滤（不区分大小写）"},
				},
				"required": []string{"taskIde"},
			},
			Perm:    PermSafe,
			Execute: executeGetVulnList,
		},
		{
			Name: "get_vuln_detail",
			Description: "查询指定漏洞的完整明细（含所有 Requests 数据包原文）。" +
				"用于 AI 在已 get_vuln_list 拿到 VulnHash 后想直接看原始请求/响应（如复现攻击、构造 payload、对比修改前后的响应差异）。" +
				"\n\n【返回字段】与控制器 VulnerabilityDetail 同构：VulnHash/VulnName/Rank/URL/HttpMethod/CveID/" +
				"IssueDescription/FixRecommendation/Requests[{RequestID,RequestData,ResponseData,Index}] 等。" +
				"\n\n【权限】只读，自动执行。数据包内容可能较大（≤ 几 MB），请在确认需要看完整报文时调用。" +
				"\n\n【调用示例】" +
				"\n  查 SQL 注入漏洞：`{\"taskIde\":\"task-abc-001\",\"vulnHash\":\"abc123def456...\"}`" +
				"\n  查 XSS 漏洞：`{\"taskIde\":\"task-abc-001\",\"vulnHash\":\"xss789...\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskIde":  map[string]any{"type": "string", "description": "任务 ID（必填）"},
					"vulnHash": map[string]any{"type": "string", "description": "漏洞全局哈希（必填，从 get_vuln_list 返回的 items 拿）"},
				},
				"required": []string{"taskIde", "vulnHash"},
			},
			Perm:    PermSafe,
			Execute: executeGetVulnDetail,
		},
		{
			Name: "list_scan_nodes",
			Description: "列出当前在线的扫描节点（含 NodeUUID/Name/IP/状态/运行时 CPU/内存/最后心跳时间）。" +
				"用于 AI 在做大规模主动探测前选择最优节点派单、或者在确认 PoC 后想利用节点 GoPocTest 重新验证时使用。" +
				"\n\n【用途】" +
				"\n  - request_vuln_verify 前可先用本工具选择特定节点（指定 nodeUuid 参数）；" +
				"\n  - 排查节点负载/CPU 占用情况，避开高负载节点。" +
				"\n\n【权限】只读，自动执行。" +
				"\n\n【调用示例】`{}`（列全部在线节点）",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			Perm:    PermSafe,
			Execute: executeListScanNodes,
		},
		{
			Name: "request_vuln_verify",
			Description: "把指定漏洞派给在线扫描节点走 GoPocTest 验证（异步任务）。" +
				"用于 AI 已确认可复现漏洞后想用扫描节点重新跑一遍做客观确认、或者在交叉验证另一个 AI 节点结论时使用。" +
				"\n\n【异步行为】本工具立即返回派单回执（verdict=dispatched + nodeUuid），验证本身在节点上异步跑。" +
				"【怎么拿结果】用 get_vuln_detail 轮询该漏洞的最新状态（vuln 表会更新）——" +
				"**不要**指望 GUI 自动弹出验证结果（节点回信目前只更新库状态，GUI 实时通知是已知未修项）。" +
				"【节点必须在线】nodeUuid 请用 list_scan_nodes 的当前结果：离线/不存在的节点会被直接拒绝（不再给假回执）。" +
				"\n\n【权限】派单级，自动执行（不修改目标状态，只调度内部节点）。" +
				"\n\n【调用示例】" +
				"\n  自动选节点：`{\"taskIde\":\"task-abc-001\",\"vulnHash\":\"abc123...\"}`" +
				"\n  指定节点：`{\"taskIde\":\"task-abc-001\",\"vulnHash\":\"abc123...\",\"nodeUuid\":\"scan-node-uuid-xyz\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskIde":  map[string]any{"type": "string", "description": "任务 ID（必填）"},
					"vulnHash": map[string]any{"type": "string", "description": "漏洞全局哈希（必填）"},
					"nodeUuid": map[string]any{"type": "string", "description": "可选，指定扫描节点 UUID（空=按任务分配的最优节点自动选，可先用 list_scan_nodes 查看）"},
				},
				"required": []string{"taskIde", "vulnHash"},
			},
			Perm:    PermSafe,
			Execute: executeRequestVulnVerify,
		},
		{
			Name: "list_audit_rules",
			Description: "读取控制器端当前生效的代码审计规则集（叶子规则 + 类别节点 + 抑制规则），" +
				"用于 AI 在做代码审计时了解「哪些规则已经被配置为必查」/「哪些路径被排除」、" +
				"或者在确认某条 audit_findings 是误报时参考规则 Pattern/Keywords/PathInclude 自行验证。" +
				"\n\n【过滤】" +
				"\n  - language：按语言过滤（go/java/php/python/js-ts/c/cpp/csharp/other），空=全部；" +
				"\n  - ruleIds：逗号分隔的 RuleIde 列表，空=查全部启用规则。" +
				"\n\n【返回】每条规则含 RuleIde/Name/Language/RiskLevel/RuleType/MatchMode/Pattern/Keywords/PathInclude/PathExclude/Description/Solution。" +
				"\n\n【权限】只读，自动执行。" +
				"\n\n【调用示例】" +
				"\n  全部规则：`{\"taskIde\":\"task-abc-001\"}`" +
				"\n  只看 Java：`{\"taskIde\":\"task-abc-001\",\"language\":\"java\"}`" +
				"\n  指定规则：`{\"taskIde\":\"task-abc-001\",\"ruleIds\":\"rule-sql-001,rule-xss-002\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskIde":  map[string]any{"type": "string", "description": "任务 ID（必填）"},
					"language": map[string]any{"type": "string", "description": "可选，按语言过滤（go/java/php/python/js-ts/c/cpp/csharp/other）"},
					"ruleIds":  map[string]any{"type": "string", "description": "可选，逗号分隔的 RuleIde 列表；空=全部启用规则"},
				},
				"required": []string{"taskIde"},
			},
			Perm:    PermSafe,
			Execute: executeListAuditRules,
		},
	}
}

// ===== 工具执行函数 =====

func executeGetVulnList(_ context.Context, args map[string]any, _ *Session) ToolResult {
	taskIde := strings.TrimSpace(argsGetString(args, "taskIde"))
	if taskIde == "" {
		return ToolResult{Success: false, Output: "错误: taskIde 参数必填"}
	}
	params := map[string]any{"taskIde": taskIde}
	if v := strings.TrimSpace(argsGetString(args, "minRank")); v != "" {
		params["minRank"] = v
	}
	if v, ok := args["limit"]; ok {
		params["limit"] = v
	}
	// vulnNameFilter 客户端二次过滤（控制器层不直接支持，AI 友好：少 1 个控制器改动）
	resp, err := systemSendQuery(conf.AiSysQryVulnList, params)
	if err != nil {
		return ToolResult{Success: false, Output: "系统查询失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "控制器返回失败: " + resp.Error}
	}
	// Result.taskIde/total/limit/items
	items := systemResultSlice(resp.Result, "items")
	if vulnFilter := strings.TrimSpace(argsGetString(args, "vulnNameFilter")); vulnFilter != "" {
		items = systemFilterVulnName(items, vulnFilter)
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("任务 %s 下共 %d 条漏洞（已应用过滤）\n", taskIde, len(items)))
	for i, it := range items {
		if m, ok := it.(map[string]any); ok {
			sb.WriteString(fmt.Sprintf("[%d] %s | %s | %s %s | vulnHash=%s",
				i+1,
				fmtStr(m, "vulnName"),
				fmtStr(m, "rank"),
				fmtStr(m, "httpMethod"),
				fmtStr(m, "url"),
				fmtStr(m, "vulnHash"),
			))
			if cve := fmtStr(m, "cveId"); cve != "" {
				sb.WriteString(" | CVE=" + cve)
			}
			if score := fmtStr(m, "cvssScore"); score != "" {
				sb.WriteString(" | CVSS=" + score)
			}
			sb.WriteString("\n")
		}
	}
	return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody)}
}

func executeGetVulnDetail(_ context.Context, args map[string]any, _ *Session) ToolResult {
	taskIde := strings.TrimSpace(argsGetString(args, "taskIde"))
	vulnHash := strings.TrimSpace(argsGetString(args, "vulnHash"))
	if taskIde == "" || vulnHash == "" {
		return ToolResult{Success: false, Output: "错误: taskIde 与 vulnHash 参数必填"}
	}
	resp, err := systemSendQuery(conf.AiSysQryVulnDetail, map[string]any{
		"taskIde":  taskIde,
		"vulnHash": vulnHash,
	})
	if err != nil {
		return ToolResult{Success: false, Output: "系统查询失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "控制器返回失败: " + resp.Error}
	}
	// Result 是完整 VulnerabilityDetail map
	pretty, _ := json.MarshalIndent(resp.Result, "", "  ")
	out := fmt.Sprintf("漏洞明细（taskIde=%s, vulnHash=%s）：\n%s",
		taskIde, vulnHash, string(pretty))
	return ToolResult{Success: true, Output: truncateText(out, maxObservationBody)}
}

func executeListScanNodes(_ context.Context, _ map[string]any, _ *Session) ToolResult {
	resp, err := systemSendQuery(conf.AiSysQryScanNodeList, nil)
	if err != nil {
		return ToolResult{Success: false, Output: "系统查询失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "控制器返回失败: " + resp.Error}
	}
	items := systemResultSlice(resp.Result, "items")
	if len(items) == 0 {
		return ToolResult{Success: true, Output: "当前无在线扫描节点（请检查扫描节点是否已连接控制器）"}
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("在线扫描节点共 %d 个：\n", len(items)))
	for i, it := range items {
		if m, ok := it.(map[string]any); ok {
			sb.WriteString(fmt.Sprintf("[%d] %s | UUID=%s | IP=%s | 状态=%s",
				i+1,
				fmtStr(m, "nodeName"),
				fmtStr(m, "nodeUuid"),
				fmtStr(m, "nodeIp"),
				fmtStr(m, "nodeStatus"),
			))
			if host := fmtStr(m, "hostname"); host != "" {
				sb.WriteString(" | 主机=" + host)
			}
			if cpu, ok := m["cpuPercent"].(float64); ok && cpu > 0 {
				sb.WriteString(fmt.Sprintf(" | CPU=%.1f%%", cpu))
			}
			if mem, ok := m["memPercent"].(float64); ok && mem > 0 {
				sb.WriteString(fmt.Sprintf(" | 内存=%.1f%%", mem))
			}
			sb.WriteString("\n")
		}
	}
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
}

func executeRequestVulnVerify(_ context.Context, args map[string]any, _ *Session) ToolResult {
	taskIde := strings.TrimSpace(argsGetString(args, "taskIde"))
	vulnHash := strings.TrimSpace(argsGetString(args, "vulnHash"))
	if taskIde == "" || vulnHash == "" {
		return ToolResult{Success: false, Output: "错误: taskIde 与 vulnHash 参数必填"}
	}
	params := map[string]any{
		"taskIde":  taskIde,
		"vulnHash": vulnHash,
	}
	if nodeUuid := strings.TrimSpace(argsGetString(args, "nodeUuid")); nodeUuid != "" {
		params["nodeUuid"] = nodeUuid
	}
	resp, err := systemSendQuery(conf.AiSysQryRequestVerify, params)
	if err != nil {
		return ToolResult{Success: false, Output: "派单失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "控制器返回失败: " + resp.Error}
	}
	node := fmtStr(resp.Result, "nodeUuid")
	verdict := fmtStr(resp.Result, "verdict")
	msg := fmtStr(resp.Result, "message")
	out := fmt.Sprintf("派单成功！\n目标节点: %s\n回执: %s\n%s\n", node, verdict, msg)
	return ToolResult{Success: true, Output: out}
}

func executeListAuditRules(_ context.Context, args map[string]any, _ *Session) ToolResult {
	taskIde := strings.TrimSpace(argsGetString(args, "taskIde"))
	if taskIde == "" {
		return ToolResult{Success: false, Output: "错误: taskIde 参数必填"}
	}
	params := map[string]any{"taskIde": taskIde}
	if v := strings.TrimSpace(argsGetString(args, "language")); v != "" {
		params["language"] = v
	}
	if v := strings.TrimSpace(argsGetString(args, "ruleIds")); v != "" {
		params["ruleIds"] = v
	}
	resp, err := systemSendQuery(conf.AiSysQryAuditRules, params)
	if err != nil {
		return ToolResult{Success: false, Output: "系统查询失败: " + err.Error()}
	}
	if !resp.Success {
		return ToolResult{Success: false, Output: "控制器返回失败: " + resp.Error}
	}
	// Result.ruleSet.Rules 数组（叶子+类别）
	ruleSet, _ := resp.Result["ruleSet"].(map[string]any)
	if ruleSet == nil {
		return ToolResult{Success: true, Output: fmt.Sprintf("任务 %s 下未配置代码审计规则", taskIde)}
	}
	rules, _ := ruleSet["Rules"].([]any)
	hash, _ := resp.Result["rulesHash"].(string)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("任务 %s 审计规则集（hash=%s，共 %d 条）：\n",
		taskIde, hash[:min(16, len(hash))], len(rules)))
	for i, r := range rules {
		if m, ok := r.(map[string]any); ok {
			isCat, _ := m["IsCategory"].(bool)
			kind := "叶子"
			if isCat {
				kind = "类别"
			}
			level := fmtStr(m, "RiskLevel")
			if level == "" {
				level = "-"
			}
			sb.WriteString(fmt.Sprintf("[%d] %s | 等级=%s | 语言=%s | %s\n",
				i+1,
				fmtStr(m, "Name"),
				level,
				fmtStr(m, "Language"),
				kind,
			))
		}
	}
	return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody)}
}

// ===== 辅助函数 =====

// systemResultSlice 从 map 中按 key 取 []any 切片
func systemResultSlice(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok {
		return nil
	}
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

// systemFilterVulnName 按 vulnName 子串过滤（不区分大小写）
func systemFilterVulnName(items []any, filter string) []any {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return items
	}
	out := make([]any, 0, len(items))
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			if strings.Contains(strings.ToLower(fmtStr(m, "vulnName")), filter) {
				out = append(out, it)
			}
		}
	}
	return out
}

// fmtStr 从 map 中安全取字符串
func fmtStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
