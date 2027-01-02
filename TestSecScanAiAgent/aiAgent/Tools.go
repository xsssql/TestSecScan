package aiAgent

import (
	"context"
	"encoding/json"
)

// ============================================================================
// Tools —— 工具注册表（LLM function calling + 沙盒权限分级）
// ============================================================================
// 每个工具 = OpenAI function 定义（名称/描述/JSON Schema）+ 执行函数 + 权限级别。
// 2026-09-01 权限分三档（PermLevel，替代原两档 Danger 布尔）：
//   PermSafe   （完全访问）  ：只读探测类（GET 请求/截图/读页面/文件读/正则提取），自动执行；
//   PermWarn   （高危提示）  ：有外发副作用但不改目标状态（TCP/UDP 探测发包），
//                              先发 warn 红色高亮事件告知 GUI，随后直接执行不阻塞；
//   PermConfirm（完全用户确认）：会改变目标状态的写操作（POST 注入利用/浏览器点击输入/
//                              执行 JS/写文件/生成 POC），在 dangerConfirm 开启时暂停等待
//                              GUI 人工确认后才执行；无人值守任务按 UnattendedPolicy 处理。
// 权限判定逻辑集中在 classifyToolPerm（SafeGuard.go），修改分级必须同步更新测试。
// ============================================================================

// PermLevel 沙盒权限等级（三档，2026-09-01）
type PermLevel int

const (
	PermSafe    PermLevel = 0 //完全访问：只读探测，自动执行
	PermWarn    PermLevel = 1 //高危提示：执行前发 warn 事件红色高亮提示（不阻塞）
	PermConfirm PermLevel = 2 //完全用户确认：危险写操作，需 GUI 人工确认（无人值守走策略）
)

// Tool 单个工具定义
type Tool struct {
	Name        string                              // 工具名（模型调用时使用，小写下划线风格）
	Description string                              // 工具说明（模型据此决定何时调用）
	Parameters  map[string]any                      // 参数 JSON Schema（type/properties/required）
	Perm        PermLevel                           // 静态权限级别（默认零值=PermSafe）
	DynamicPerm func(args map[string]any) PermLevel // 动态权限判定（如 http_request 按 HTTP 方法判定），优先于 Perm
	// Danger / DynamicDanger 为 2026-09-01 之前的两档遗留字段：保留字段兼容旧注册代码，
	// classifyToolPerm 在工具未显式设置 Perm/DynamicPerm 时按 Danger=true 推导 PermConfirm。
	Danger        bool
	DynamicDanger func(args map[string]any) bool
	// External / ToolDir 标记外部工具（2026-09-19 用户投放的扩展技能）：
	// 外部工具由 externalToolRegistry() 动态注入（只有控制器签名验证通过才在注册表里），
	// 且**不受技能白名单裁剪**——技能库不可能预知用户自建工具的名字，被裁掉等于功能不可见。
	External bool
	ToolDir  string
	Execute  func(ctx context.Context, args map[string]any, s *Session) ToolResult // 执行函数
}

// ToolResult 工具执行结果
type ToolResult struct {
	Success    bool   // 是否执行成功
	Output     string // 观察结果文本（回传给模型，已截断）
	Screenshot string // 截图 Base64（仅浏览器截图类工具）
	URL        string // 涉及的目标 URL（GUI 展示/审计用）
}

// jsonMarshal 内部别名（便于后续统一替换序列化实现）
func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// llmSchema 把工具转为 OpenAI tools 参数格式
func (t *Tool) llmSchema() llmToolDef {
	return llmToolDef{
		Type: "function",
		Function: llmToolSchema{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
		},
	}
}

// buildToolRegistry 组装本工程全部工具（顺序即模型看到的工具顺序）
func buildToolRegistry() []*Tool {
	tools := make([]*Tool, 0)

	// ---------- HTTP 请求工具 ----------
	// 2026-09-01 工具描述改造：每个工具补上「参数表 + 完整调用示例 + 注意事项」，
	// 让 LLM 一次能解析出符合 tool schema 的调用，避免反复试错。
	// 2026-09-02 v2 增强：body 支持 0x/hex:/base64: 前缀编码模式，AI 不再受 JSON 内嵌引号
	// 转义问题困扰（Payload 含 { } " \ 等字符时尤其有效）
	tools = append(tools, &Tool{
		Name: "http_request",
		Description: "向目标发送自定义 HTTP/HTTPS 请求并返回响应。用于验证漏洞（重放原始请求、发送注入 payload、" +
			"访问特定路径、文件下载/上传探测等）。\n\n" +
			"【权限分级】GET/HEAD/OPTIONS = 完全访问(自动执行)；POST/PUT/DELETE/PATCH 等写方法 = 完全用户确认级(开启人工确认时需用户批准)。\n" +
			"【请求头】每行一条 Name: value；Cookie 头会覆盖任务全局 Cookie；自定义 Host 头被忽略。\n" +
			"【请求体 body】支持五种格式（优先级从高到低）：\n" +
			"  1) 特殊前缀编码（推荐用于复杂 payload，零转义问题）：\n" +
			"     - body_hex='0x414243' 或 body_hex='hex:414243' : 十六进制字节（最稳，所有字节零转义）\n" +
			"     - body_b64='base64:SGVsbG8=' : base64 编码（中文字符友好）\n" +
			"  2) 普通文本（含 JSON/XML/表单）：直接写字符串，工具按 UTF-8 发送；\n" +
			"  3) 表单编码 `key=value&k=v`：可直接写，会被原样发送；\n" +
			"  4) 二进制（如 multipart 文件/原始字节）：用 `\\xHH` 转义每个字节，例如上传 PNG 头 = `\\x89PNG\\r\\n\\x1a\\n`，" +
			"连续转义也支持 `\\r\\n\\t\\\\`。\n" +
			"  5) body_hex/body_b64 同时只能用一个；body 与 body_hex/body_b64 同时给则以 hex/b64 优先。\n" +
			"【跟随重定向】最多 3 跳，每跳重新过白名单；302 把请求带离目标域会被拦截。\n" +
			"【超时】单次请求 15 秒；响应体只截断 8KB 回传，超长请用 extract_regex 提取关键内容。\n" +
			"【返回】状态行 + 响应头 + 响应体（UTF-8 截断展示），工具层会记录 HTTP 交互快照随报告上 GUI。\n\n" +
			"【调用示例】\n" +
			"  1) GET 探测：`{\"url\":\"https://target.com/admin\",\"method\":\"GET\"}`\n" +
			"  2) POST 登录(JSON，body 用 hex 编码避免转义)：\n" +
			"     `{\"url\":\"https://target.com/api/login\",\"method\":\"POST\",\"headers\":\"Content-Type: application/json\",\"body_hex\":\"0x7b2275736572223a2261646d696e222c22707764223a2274657374227d\"}`\n" +
			"  3) POST 登录(JSON，body 用 base64 编码)：\n" +
			"     `{\"url\":\"https://target.com/api/login\",\"method\":\"POST\",\"headers\":\"Content-Type: application/json\",\"body_b64\":\"base64:eyJ1c2VyIjoiYWRtaW4iLCJwd2QiOiJ0ZXN0In0=\"}`\n" +
			"  4) 自定义 UA：`{\"url\":\"https://target.com/\",\"headers\":\"User-Agent: Mozilla/5.0 ...\"}`\n" +
			"  5) 上传 multipart 头：`{\"url\":\"https://target.com/upload\",\"method\":\"POST\",\"headers\":\"Content-Type: multipart/form-data; boundary=----X\",\"body\":\"------X\\r\\nContent-Disposition: form-data; name=\\\"f\\\"; filename=\\\"a.txt\\\"\\r\\nContent-Type: text/plain\\r\\n\\r\\nhello\\r\\n------X--\\r\\n\"}`\n" +
			"  6) 发送原始字节（含 NULL）：`{\"url\":\"https://target.com/api?id=1\",\"body\":\"\\x00\\x01\\x02\"}` 或 `{\"url\":\"https://target.com/api?id=1\",\"body_hex\":\"0x000102\"}`" +
			ContentToolCallFallbackHint,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url":      map[string]any{"type": "string", "description": "完整请求 URL（必须以 http:// 或 https:// 开头；省略 scheme 时自动补 http://）"},
				"method":   map[string]any{"type": "string", "description": "HTTP 方法：GET(默认)/POST/PUT/DELETE/HEAD/OPTIONS/PATCH 等；写方法属完全用户确认级"},
				"headers":  map[string]any{"type": "string", "description": "可选，自定义请求头，每行一条 `Name: value`；如 `Content-Type: application/json\\nX-Api-Key: xxx`；Cookie 会覆盖任务全局 Cookie；Host 头被忽略"},
				"body":     map[string]any{"type": "string", "description": "可选，请求体内容。支持纯文本(JSON/XML/表单) 或 `\\xHH` 转义的二进制字节(连续转义 \\r \\n \\t \\\\ \\xHH 全部支持)；UTF-8 文本无需转义"},
				"body_hex": map[string]any{"type": "string", "description": "可选，body 的十六进制字节编码（推荐用于复杂 payload，避免 JSON 转义）。支持两种前缀：'0x' 或 'hex:'，如 '0x414243' = 'ABC'；与 body_b64/body 互斥，优先级最高"},
				"body_b64": map[string]any{"type": "string", "description": "可选，body 的 base64 编码（中文字符友好）。前缀必须为 'base64:'，如 'base64:SGVsbG8=' = 'Hello'；与 body_hex/body 互斥，优先级仅次于 body_hex"},
			},
			"required": []string{"url"},
		},
		DynamicPerm: func(args map[string]any) PermLevel {
			if isDangerousHTTPMethod(argsGetString(args, "method")) {
				return PermConfirm
			}
			return PermSafe
		},
		Execute: executeHTTPRequest,
	})

	// ---------- 浏览器工具 ----------
	tools = append(tools, browserTools()...)

	// ---------- 文本处理工具 ----------
	tools = append(tools, extractTools()...)

	// ---------- 文件工具（2026-09-01 新增） ----------
	// 审计包/沙盒目录内的文件查找/读取/写入，file_write 限制在会话沙盒目录内
	tools = append(tools, fileTools()...)

	// ---------- 网络探测工具（2026-09-01 新增） ----------
	// TCP 连接探测 / UDP 发包（高危提示级：执行前发 warn 事件，不阻塞）
	tools = append(tools, netTools()...)

	// ---------- 代码审计工具（2026-08-29 阶段3） ----------
	// 仅在任务关联了代码审计包（AuditPackageDirs 非空）时才有意义
	// —— 是否对模型可见由 Session 启动时的 Skill 过滤控制
	tools = append(tools, auditTools()...)

	// ---------- 反连平台 OOB 工具（2026-08-29 新增） ----------
	// 盲注类漏洞（SSRF/XXE/无回显 RCE）带外回调确认，全部只读安全工具
	tools = append(tools, oobTools()...)

	// ---------- POC 生成闭环（2026-08-29 新增） ----------
	// AI 确认可复现漏洞后生成 Go POC 提交控制器（入库即停用，人工复核后启用）
	tools = append(tools, generatePocTool())

	// ---------- AI 新发现上报扫描结果（2026-09-12 新增） ----------
	// AI 渗透/审计过程中新发现并验证的漏洞写入本任务扫描结果树（与 POC 模板库区分）
	tools = append(tools, reportVulnTool())

	// ---------- 任务级入口发现：爬取 + 接口枚举（2026-09-12 新增） ----------
	// 任务级 AI 渗透先用 crawl_site 摸清目标接口面，再逐个验证（只发 GET，只读探测）
	tools = append(tools, crawlTool())

	// ---------- 批量请求（2026-09-17 新增） ----------
	// 用户诉求："增加一个批量请求 Payload 工具：给定基准模板 + 一批 payload，逐条替换后真实发送，
	//   并在响应里找关键字，命中就回传"实际发出的请求"与"实际返回的数据包"，
	//   方便大批量测试某种类型的漏洞，而不用来回对话。"
	tools = append(tools, batchRequestTool())

	// ---------- 扫描节点内置漏洞检测（2026-09-17 新增） ----------
	// 用户诉求："AI 遇到注入/XSS/DNSLog/目录扫描这类漏洞时，先构建出正常的 HTTP 请求，
	// 直接调用扫描节点用内置方法验证；内置 payload 不够用再追加自己的 payload 一起扫。"
	// 顺序有讲究：清单在前、检测在后（模型按工具顺序理解流程）。
	tools = append(tools, builtinPayloadsTool(), builtinDetectTool())

	// ---------- 临时 POC 验证（2026-09-20 新增） ----------
	// 用户诉求："让 ai 生成 go/yaml 模版来临时验证漏洞；通用模版才加入 POC 模版列表"。
	// 本工具让 AI 写的 POC（yaml/go）在**扫描节点**上执行并取回取证信息，且**什么都不落库**——
	// 与 generate_poc（写全局模板库）构成一对语义相反的入口。
	tools = append(tools, runTempPocTool())

	// ---------- 推理台账（2026-12-19 新增，借鉴 ARTEX 的事实/假设/覆盖模型）----------
	// 把"模型想过什么、试过什么"变成可校验、裁剪不丢的结构；证据由服务端核验（见 ledger*.go）
	tools = append(tools, ledgerTool())

	// ---------- 观察日志按需取回（2026-12-19 新增）----------
	// 工具结果超过 8 KB 时进上下文前会被溢出（头+尾+标记），完整输出留在观察日志，
	// 用 search_output 按正则检索，避免模型为看完整响应而重复发请求（见 spill.go）
	tools = append(tools, searchOutputTool())

	// ---------- 技能按需加载（2026-12-19 新增，默认关闭，TSS_AI_SKILL_INDEX=1 开启）----------
	// 开启后系统提示词只放技能索引（名称 + 简介），全文用 load_skill 取（见 envelope.go）
	tools = append(tools, loadSkillTool())
	tools = append(tools, networkAccessTool())                              // 范围申请（R4，2026-12-19）
	tools = append(tools, proposePlanTool())                                // 多方案选择（变更前确认模式，2026-12-27）
	tools = append(tools, surfaceTool(), identityDiffTool(), signalsTool()) // 被动流量分析（R3，2026-12-19）
	tools = append(tools, knowledgeLookupTool())                            // 内嵌 CWE/WSTG 查询（第三轮 T4，2026-12-19）：只读不联网

	// ---------- 结束工具 ----------
	tools = append(tools, &Tool{
		Name: "finish",
		Description: "结束任务并提交最终结论。当已获得足够信息判断漏洞真实性与影响（或确认无法利用、达到步数/超时上限）时必须调用本工具结束，" +
			"不要在没有新动作可做时空转。\n\n" +
			"【必填字段】conclusion（结论）/ risk_confirmed（是否确认可利用）/ report（Markdown 报告正文）/ session_title（会话名）。\n" +
			"【报告规范】report 字段须为结构化 Markdown，至少含 4 段：\n" +
			"  ## 漏洞描述 — 漏洞性质、触发点、影响范围；\n" +
			"  ## 验证过程 — 按时间顺序记录关键请求/响应（关键 payload、状态码、关键响应片段），可用代码块；\n" +
			"  ## 风险评估 — 漏洞真实性、可利用性、业务影响；\n" +
			"  ## 修复建议 — 代码层/配置层的具体修复方案。\n\n" +
			"【会话名规范】session_title 为本次任务起一个 8~20 字的简短名称（GUI 历史列表展示用）：\n" +
			"  漏洞验证任务 → 概括验证手段与结论倾向，如「联合注入回显验证」「时间盲注复测确认」「验证为误报-参数未回显」；\n" +
			"  渗透任务 → 概括攻击面与主要突破口，如「登录接口越权探测」「上传绕过getshell尝试」；\n" +
			"  代码审计任务 → 使用命中的审计规则名，如「eval命令执行规则审计」。\n" +
			"【调用示例】\n" +
			"  `{\"conclusion\":\"确认目标 /api/users 存在 SQL 注入，可绕过登录获取管理员权限\",\"risk_confirmed\":true,\"session_title\":\"登录接口联合注入验证\",\"evidence\":\"POST /api/login username=admin' OR '1'='1 返回 200 + admin token\",\"report\":\"## 漏洞描述\\n...\\n## 验证过程\\n...\\n## 风险评估\\n...\\n## 修复建议\\n...\"}`",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"conclusion":       map[string]any{"type": "string", "description": "一句话结论（如：确认 SQL 注入漏洞可获取管理员账号密码）；将作为 GUI 任务列表与报告首行展示"},
				"risk_confirmed":   map[string]any{"type": "boolean", "description": "是否确认漏洞真实且可利用（仅供人工参考，不会自动改漏洞等级）"},
				"session_title":    map[string]any{"type": "string", "description": "会话名（8~20 字，概括本次任务做了什么/结论倾向；漏洞验证概括验证手段，渗透概括攻击面，代码审计用命中规则名）"},
				"evidence":         map[string]any{"type": "string", "description": "关键证据摘要（请求/响应片段、截图说明等），将随报告展示"},
				"report":           map[string]any{"type": "string", "description": "完整分析报告（Markdown 格式，必含 漏洞描述/验证过程/风险评估/修复建议 四段）"},
				"verdict":          map[string]any{"type": "string", "enum": []string{"confirmed", "presumed", "rejected", "unreachable", "inconclusive"}, "description": "结构化结论（推荐填写）：confirmed=已证实（有可复现证据）/ presumed=推定成立（证据指向但未完整复现）/ rejected=已证伪（有否定证据）/ unreachable=受阻未能验证（WAF、权限、网络原因——不等于不存在）/ inconclusive=无法判断"},
				"poe":              map[string]any{"type": "string", "enum": []string{"live", "lab", "static", "none"}, "description": "证据强度：live=目标实测 / lab=实验环境实测 / static=仅静态分析或源码确认 / none=无证据"},
				"measured_impact":  map[string]any{"type": "string", "description": "带分母的实测影响，如「100 个对象中 37 个可越权读取」「延时注入 5 次均延迟约 5 秒（基线 0.2 秒）」"},
				"counterevidence":  map[string]any{"type": "string", "description": "反证与不确定性：哪些现象指向相反结论、哪些条件没验证"},
				"negative_control": map[string]any{"type": "string", "description": "否定对照：不带 payload 的基线请求返回了什么（证明差异确实由 payload 引起）"},
			},
			"required": []string{"conclusion", "risk_confirmed", "session_title", "report"},
		},
		Danger:  false,
		Execute: executeFinish,
	})

	// ---------- 系统融合工具（2026-09-01） ----------
	// 让 AI 直接调用扫描节点/审计规则/漏洞库，跟整套系统打通（不再「裸奔」发 HTTP）
	tools = append(tools, systemTools()...)
	// 流量拦截监控开启时注册只读的流水查看工具（2027-01-01，traffic_guard.go）
	if trafficGuardEnabled() {
		tools = append(tools, trafficLogTool())
	}

	// ---------- 外部工具（2026-09-19 新增） ----------
	// 用户经 GUI 下发、由控制器签名验证通过后才加载的扩展技能。
	// 未签名/被篡改的目录**不在注册表里**（模型看不到，也就不会去调用），
	// 从根上避免"工具在表里但调用必被拒"导致的轮次浪费与模型绕路。
	tools = append(tools, externalToolRegistry()...)

	return tools
}

// getToolByName 按名称查找工具
func getToolByName(tools []*Tool, name string) *Tool {
	for _, t := range tools {
		if t.Name == name {
			return t
		}
	}
	return nil
}
