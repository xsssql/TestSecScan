package aiAgent

// ============================================================================
// tool_poc —— AI 生成 Go POC 闭环（2026-08-29 新增）
// ============================================================================
// AI 渗透确认可复现漏洞后，可用 generate_poc 把利用路径固化为 .go 热加载 POC
// （scan API 源码 + @meta 注释头），提交控制器走与 GUI 完全一致的 AddVuln 流程。
// 安全约束（控制器侧强制，AI 无法绕过）：
//   - 入库即停用（Enabled=false），需用户在 GUI 漏洞列表人工复核后启用；
//   - Author 追加「AI渗透代理」标记；
//   - VulnHash 全局去重：与既有 POC 重复时控制器拒绝。
// 工具本身标 PermConfirm（完全用户确认级）：dangerConfirm 开启时提交前需 GUI 人工确认。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	conf "github.com/AiAgent/confType"
)

// goPocLevelAlias 等级别名归一（允许 AI 用 4/3/2/1 或中文名）
var goPocLevelAlias = map[string]string{
	"critical": "critical", "严重": "critical", "4": "critical",
	"high": "high", "高危": "high", "3": "high",
	"medium": "medium", "中危": "medium", "2": "medium",
	"low": "low", "低危": "low", "1": "low",
}

// aiWriteMetaLine 写一条 @meta 注释（多行值用 Key+= 续行语法）
func aiWriteMetaLine(sb *strings.Builder, key, val string) {
	val = strings.TrimSpace(val)
	if val == "" {
		return
	}
	parts := strings.Split(val, "\n")
	sb.WriteString("// @meta:" + key + "=" + strings.TrimSpace(parts[0]) + "\n")
	for _, p := range parts[1:] {
		sb.WriteString("// @meta:" + key + "+=" + strings.TrimSpace(p) + "\n")
	}
}

// aiComposeGoPocSource 组装完整 .go POC 源码：
// 首行 //go:build ignore → @meta 注释头 → AI 编写的源码正文（package main ...）。
// 若正文已带 @meta 头则去重（以参数为准重新生成头部）。
func aiComposeGoPocSource(body, name, level, cveID, description, solution, references string) string {
	body = strings.TrimSpace(body)
	//剥掉 AI 自己写的 build 标签与 meta 头（统一由这里重新生成，避免重复/格式漂移）
	for {
		trimmed := strings.TrimSpace(body)
		if strings.HasPrefix(trimmed, "//go:build") || strings.HasPrefix(trimmed, "// @meta:") {
			if idx := strings.Index(trimmed, "\n"); idx >= 0 {
				body = trimmed[idx+1:]
				continue
			}
		}
		break
	}
	body = strings.TrimSpace(body)

	var sb strings.Builder
	sb.WriteString("//go:build ignore\n\n")
	aiWriteMetaLine(&sb, "Name", name)
	aiWriteMetaLine(&sb, "Level", level)
	aiWriteMetaLine(&sb, "CVEId", cveID)
	aiWriteMetaLine(&sb, "Description", description)
	aiWriteMetaLine(&sb, "Solution", solution)
	aiWriteMetaLine(&sb, "References", references)
	sb.WriteString("\n")
	sb.WriteString(body)
	if !strings.HasSuffix(sb.String(), "\n") {
		sb.WriteString("\n")
	}
	return sb.String()
}

// generatePocTool 注册到 buildToolRegistry
func generatePocTool() *Tool {
	return &Tool{
		Name: "generate_poc",
		Description: "把本次确认可复现的漏洞固化为 POC 模板，写入【全局 POC 模板库】。\n" +
			"【两种模板形态，二选一（**批量验证优先用 yaml**）】\n" +
			"  A) **yaml 模板**（推荐用于注入/越权/批量类）：传 `vulnForm`（结构化对象，推荐）或 `formYaml`（文本）。\n" +
			"     模板结构见 run_temp_poc 工具说明（RequestConfigs 请求步骤 + MatchRules 判定规则）；\n" +
			"     支持多步骤、payload 枚举（步骤上写 Payloads + 模板里用 $payload）、耗时基线（MatchType: time）。\n" +
			"     适合沉淀成可被扫描任务直接选用的检测能力；GUI 里也能直接编辑它。\n" +
			"     多语言（沉淀通用模板时推荐）：把 Name/Description/Solution/AffectedProducts 写进 Languages 语言块" +
			"（如 \"Languages\":{\"cn\":{\"Name\":\"...\"},\"en\":{\"Name\":\"...\"}}，并填 DefaultLanguage:\"cn\"），" +
			"至少提供基准语言（cn）文本；也可直接给平面 Name/Description（按当前界面语言归档）。\n" +
			"  B) **Go POC**（适合需要复杂逻辑/自定义解析的场景）：传 `source`/`source_hex`/`source_b64`。\n" +
			"     scan API 速览见下（**必须按签名写，不要按 Go 惯用法猜**）。\n" +
			"  C) **不支持 wasm**：wasm 模板需远程构建服务编译 + 控制器签名 + **安装到节点并通过签名校验后才能执行**" +
			"（节点只从本地已加载的 verified wasm POC 取二进制），且编译要等 5~120s——属较重的制品，" +
			"临时验证请用 go/yaml。\n" +
			"【重要·用途边界】全局 POC 模板库供**所有扫描任务**选择使用（不是本任务的验证脚本，也不等同于本任务扫描结果）。\n" +
			"  - 【临时 vs 通用｜先想清楚】只对**本次任务/当前目标**有效的验证脚本请用 run_temp_poc（只跑不存）；\n" +
			"    只有**通用的、可复用**的检测能力才用本工具沉淀进 POC 模板库；\n" +
			"  - 【硬编码目标会被拒绝】模板里写死绝对 URL（如 http://10.0.0.1/api）会被控制器拒绝：\n" +
			"    全局 POC 会被所有任务选用，写死主机等于让别的任务去请求它。yaml 请用 {{BaseURL}}、go 请用 scan.Flow；\n" +
			"    确属漏洞常量（如 SSRF 的云元数据 169.254.169.254）时才显式传 allow_hardcoded_target=true；\n" +
			"  - 仅在【任务级渗透/代码审计】且确需沉淀一个通用、可复用的检测模板时使用；\n" +
			"  - **漏洞验证类任务禁止使用本工具**：验证任务的产物是「真伪结论」，请直接用 finish 提交结论\n" +
			"    （系统据结论给扫描结果打 AI 验证标签），不要为单个任务/单个 URL 生成 POC 模板；\n" +
			"  - 用户明确要求「生成/沉淀 POC 模板」时才调用。\n" +
			"【安全约束】入库即停用（需用户在 GUI「POC 模板列表」人工复核后启用），Author 追加「AI渗透代理」标记，VulnHash 全局去重（重复时控制器拒绝）。\n" +
			"【危险动作】写全局 POC 模板库 = 完全用户确认级（dangerConfirm 开启时 GUI 弹窗确认）。\n" +
			"【仅在已实际验证漏洞可利用时使用】——必须先有 http_request/oob_check_hits/run_temp_poc 的成功证据。\n\n" +
			"【yaml 模板最小示例（vulnForm）】\n" +
			"  {\"vulnForm\":{\"Name\":\"XX 接口 SQL 注入\",\"Level\":\"high\",\"RequestConfigs\":[{\"Method\":\"GET\"," +
			"\"Url\":\"/api/item?id=$payload\",\"Payloads\":[\"'\",\"1' AND 1=1-- -\",\"1' AND SLEEP(5)-- -\"]}]," +
			"\"MatchRules\":[{\"MatchType\":\"text\",\"Target\":\"body\",\"Condition\":\"contains\"," +
			"\"Content\":\"SQL syntax\",\"ResponseIndex\":-1}]},\"level\":\"high\"}\n\n" +
			"【scan API 速览（仅 Go POC 形态需要）】\n" +
			"  - `scan.HTTPGet(url string) HTTPResponse` —— **只返回 1 个值，没有 error**！\n" +
			"    `scan.HTTPPost(url, body string) HTTPResponse`、`scan.HTTPJSONPost(url, body string) HTTPResponse`、\n" +
			"    `scan.HTTP(method, url, body string) HTTPResponse` 同样是**单返回值**。\n" +
			"    ⚠️ **不要写 `resp, err := scan.HTTPGet(url)`** —— 这是编译错误\n" +
			"    （`assignment mismatch: 2 variables but scan.HTTPGet returns 1 values`），会让整份 POC 跑不起来。\n" +
			"    正确写法：`resp := scan.HTTPGet(url)`，再用 `if resp.Error != \"\" { return }` 判失败。\n" +
			"  - `HTTPResponse` 字段：`StatusCode int` / `Body string` / `Headers map[string]string` /\n" +
			"    `Cookies []string` / `URL string` / `TimeMs int64` / **`Error string`**（失败原因，成功时为空串）。\n" +
			"  - **本 SDK 没有 `scan.Contains` / `scan.RegexMatch`**（写了同样编译不过）。判断响应请用标准库\n" +
			"    `strings.Contains(resp.Body, \"…\")` / `regexp`，或本 SDK 的 `scan.LeftOf/RightOf/MiddleOf/TextBetween`。\n" +
			"  - `scan.Report(scan.VulnFinding{Name,Detail,Evidence,Level,URL,CVEId,Request,Response})`：上报漏洞\n" +
			"    （Level 取 critical/high/medium/low；Evidence 写可复现的请求/回显片段）。\n" +
			"  - `scan.Log(msg)` / `scan.Logf(format, args...)`：输出调试日志。\n" +
			"  - `scan.Flow`（`URL/Method/Host/Scheme/Path/Query/Headers/Body/RawHeaders`）：当前流量；\n" +
			"    **用前必须先 `scan.LoadFlow()`**，否则字段为空。\n\n" +
			"【source 格式（仅 Go POC）】支持三种模式（优先级：source_hex > source_b64 > source）：\n" +
			"  1) source_hex='0x...' / source_hex='hex:...' : 十六进制字节编码（推荐，零转义问题）\n" +
			"  2) source_b64='base64:...' : base64 编码（中文字符友好）\n" +
			"  3) source : 普通 Go 源码（可含 \\n \\t \\\" 等转义）\n\n" +
			"【调用示例】\n" +
			"  提交 yaml 模板（**推荐**，不用处理转义）：\n" +
			"  {\"vulnForm\":{\"Name\":\"...\",\"Level\":\"high\",\"RequestConfigs\":[...],\"MatchRules\":[...]}}\n" +
			"  提交 Go POC（hex 编码避免转义）：\n" +
			"  {\"name\":\"User Login SQL Injection\",\"level\":\"high\",\"source_hex\":\"0x7061636b616765206d61696e...\"}" +
			ContentToolCallFallbackHint,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "漏洞名称（如：XX 接口 SQL 注入）"},
				"level":       map[string]any{"type": "string", "description": "漏洞等级：critical（严重）/ high（高危）/ medium（中危）/ low（低危）；数字 4/3/2/1 与中文别名亦可"},
				"cve_id":      map[string]any{"type": "string", "description": "可选，CVE 编号"},
				"description": map[string]any{"type": "string", "description": "可选，漏洞描述（写入 GUI 漏洞详情页）"},
				"solution":    map[string]any{"type": "string", "description": "可选，修复建议"},
				"references":  map[string]any{"type": "string", "description": "可选，参考链接（多行，逗号或换行分隔）"},
				"vulnForm": map[string]any{"type": "object",
					"description": "yaml 模板（结构化对象，推荐）：Name/Level/RequestConfigs/MatchRules；支持 payload 枚举与耗时基线"},
				"formYaml": map[string]any{"type": "string",
					"description": "yaml 模板文本（与 vulnForm 二选一；从已有模板改写时方便）"},
				"source":     map[string]any{"type": "string", "description": "（Go POC）完整 Go 源码（`package main` + `func main()`；`import \"scan\"`）；与 source_hex/source_b64 互斥（hex/b64 优先）"},
				"source_hex": map[string]any{"type": "string", "description": "（Go POC）source 的十六进制字节编码（推荐用于含复杂引号/换行的 POC，零转义问题）。支持 '0x' 或 'hex:' 前缀；优先级最高"},
				"source_b64": map[string]any{"type": "string", "description": "（Go POC）source 的 base64 编码（中文字符友好）。前缀必须为 'base64:'；优先级低于 source_hex"},
				"allow_hardcoded_target": map[string]any{"type": "boolean",
					"description": "仅当模板里确需硬编码绝对 URL（如 SSRF 的云元数据 169.254.169.254）时置 true；" +
						"默认 false 会被拒绝——全局 POC 会被所有扫描任务选用，写死主机等于让别的任务去请求它"},
			},
			// 不写 required：yaml 形态要 vulnForm/formYaml、Go 形态要 source*，
			// 二选一关系由控制器 aiBuildGeneratedPoc 校验并给出"该给哪个字段"的明确原因。
			"required": []string{},
		},
		Perm:    PermConfirm, //写控制器 POC 库：完全用户确认级，dangerConfirm 开启时需 GUI 人工确认
		Execute: executeGeneratePoc,
	}
}

// executeGeneratePoc generate_poc 工具执行
func executeGeneratePoc(ctx context.Context, args map[string]any, s *Session) ToolResult {
	name := strings.TrimSpace(argsGetString(args, "name"))
	levelRaw := strings.TrimSpace(argsGetString(args, "level"))
	level, ok := goPocLevelAlias[strings.ToLower(levelRaw)]
	if !ok {
		level, ok = goPocLevelAlias[levelRaw]
	}
	formYaml := strings.TrimSpace(argsGetString(args, "formYaml"))
	hasForm := args["vulnForm"] != nil

	// 形态判定：给了 vulnForm/formYaml 走 yaml；否则走 Go 源码（兼容原有调用）。
	if hasForm || formYaml != "" {
		return executeGenerateYamlPoc(s, args, name, level, ok, formYaml)
	}

	if name == "" {
		return ToolResult{Success: false, Output: "缺少 name 参数（漏洞名称）；yaml 模板形态请改用 vulnForm/formYaml 并填 Name"}
	}
	if !ok {
		return ToolResult{Success: false, Output: "level 参数无效（允许 critical/high/medium/low）"}
	}
	// 2026-09-02 v2：source 解析支持三种模式（source_hex > source_b64 > source）
	var source string
	if hexStr := strings.TrimSpace(argsGetString(args, "source_hex")); hexStr != "" {
		decoded, ok := ParseHexOrBase64(hexStr)
		if !ok {
			return ToolResult{Success: false, Output: "错误: source_hex 格式无效（必须以 0x 或 hex: 开头，且为偶数长度十六进制）"}
		}
		source = decoded
	} else if b64Str := strings.TrimSpace(argsGetString(args, "source_b64")); b64Str != "" {
		decoded, ok := ParseHexOrBase64(b64Str)
		if !ok {
			return ToolResult{Success: false, Output: "错误: source_b64 格式无效（必须以 base64: 开头，且为合法 base64 字符串）"}
		}
		source = decoded
	} else {
		source = argsGetString(args, "source")
	}
	if strings.TrimSpace(source) == "" {
		return ToolResult{Success: false, Output: "缺少模板内容：yaml 模板请给 vulnForm（结构化对象）或 formYaml（yaml 文本）；" +
			"Go POC 请给 source（完整 Go 源码，含 package main 与检测逻辑），可改用 source_hex/source_b64"}
	}

	fullSource := aiComposeGoPocSource(source, name, level,
		argsGetString(args, "cve_id"), argsGetString(args, "description"),
		argsGetString(args, "solution"), argsGetString(args, "references"))

	// Go 形态沿用**原有载荷类型 map[string]string**（保持线上格式与既有护栏不变）；
	// yaml 形态因含嵌套对象只能用 map[string]any —— 两条路各自组装完整载荷后共用提交逻辑。
	return submitGeneratedPoc(s, map[string]string{
		"sessionId": s.Task.SessionId,
		"goSource":  fullSource,
	}, level)
}

// executeGenerateYamlPoc yaml 模板形态：把结构/文本透传控制器（校验在控制器统一做）
func executeGenerateYamlPoc(s *Session, args map[string]any, name, level string, levelOK bool, formYaml string) ToolResult {
	payload := map[string]any{}
	if name != "" {
		payload["name"] = name
	}
	if levelOK {
		payload["level"] = level
	}
	for _, k := range []string{"cve_id", "description", "solution", "references"} {
		if v := strings.TrimSpace(argsGetString(args, k)); v != "" {
			payload[k] = v
		}
	}
	if form := args["vulnForm"]; form != nil {
		// 归一化成 map 再下发：AI 传的可能是各种嵌套结构/类型，统一走 JSON 往返
		b, err := json.Marshal(form)
		if err != nil {
			return ToolResult{Success: false, Output: "vulnForm 序列化失败：" + err.Error()}
		}
		var obj map[string]any
		if err := json.Unmarshal(b, &obj); err != nil {
			return ToolResult{Success: false, Output: "vulnForm 规范化失败：" + err.Error()}
		}
		payload["vulnForm"] = obj
	} else {
		payload["formYaml"] = formYaml
	}
	payload["sessionId"] = s.Task.SessionId
	return submitGeneratedPoc(s, payload, level)
}

// submitGeneratedPoc 统一提交控制器并解析应答（两种形态共用）。
// payload 由调用方组装完整（含 sessionId）：Go 形态传 map[string]string、yaml 形态传 map[string]any，
// 泛型入参避免在两种形态间做无谓的类型转换。
func submitGeneratedPoc(s *Session, payload any, level string) ToolResult {
	data, err := oobSendRequest(conf.AiCmdPocGenerate, payload)
	if err != nil {
		return ToolResult{Success: false, Output: "提交 POC 失败: " + err.Error()}
	}
	var resp struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		VulnIde string `json:"vulnIde"`
		PocType string `json:"pocType"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return ToolResult{Success: false, Output: "控制器应答解析失败: " + err.Error()}
	}
	if !resp.Success {
		out := "POC 入库被拒绝: " + resp.Error
		if strings.Contains(resp.Error, "已经存在相同") || strings.Contains(resp.Error, "相同") {
			out += "（同漏洞已存在 POC，无需重复生成，可直接引用现有 POC）"
		}
		return ToolResult{Success: false, Output: out}
	}
	kind := resp.PocType
	if kind == "" {
		kind = "go"
	}
	out := fmt.Sprintf("POC 已提交成功（Ide=%s，类型=%s，等级=%s）。\n%s", resp.VulnIde, kind, level, resp.Message)
	return ToolResult{Success: true, Output: out}
}
