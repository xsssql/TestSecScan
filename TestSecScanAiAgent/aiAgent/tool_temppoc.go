package aiAgent

// ============================================================================
// tool_temppoc.go —— 「临时 POC 验证」工具 run_temp_poc（2026-09-20 新增；本轮由 run_yaml_poc 泛化）
// ============================================================================
// 用户诉求（原话要点）：
//   "这种如果复杂的话可以增加一个技能，生成 yaml 模版，直接给出 AI 怎么生成 yaml 来实现批量验证……"
//   "可以考虑让 ai 生成 go 模版来临时验证漏洞；如果是生成通用的模版（yaml、go）则加入 POC 模版列表，
//    如果生成的模版（yaml、go）是临时只针对这个任务有效的则不要加入 POC 模版列表"
//
// 于是本工具与 generate_poc 构成**一对语义相反的入口**（这是本文件存在的全部理由）：
//
//   | 工具 | 产物落点 | 适用 |
//   |---|---|---|
//   | run_temp_poc（本工具） | **只跑一次，什么都不落库** | 临时验证：针对本次任务/单个 URL 的探测 |
//   | generate_poc | 写入**全局 POC 模板库**（GUI「POC模板列表」，入库即停用待复核） | 沉淀成可复用的通用检测能力 |
//
// 为什么临时验证不能走 generate_poc：全局 POC 模板会被**所有扫描任务**选用，
// 把"只对某个目标有效"的脚本写进去，等于让别的任务拿着它去扫自己的目标（轻则全不命中，
// 重则对无关主机发请求）。控制器侧还有硬护栏：模板里硬编码绝对 URL 会被 generate_poc 拒绝。
//
// 两种形态（由 poc_type 选择）：
//   - yaml（默认）：模板交扫描节点 `scanVuln.Scanner` 执行，回传**逐包真实请求/响应**（Exchanges），
//     支持多步骤 / payload 枚举 / 耗时基线；由 AI 依据响应判定。
//   - go：源码交扫描节点 yaegi 解释执行（`gopoc.RunGoPoc`），回传 findings + logs + 请求数。
//     适合需要复杂逻辑/自定义解析的场景（与 generate_poc 的 Go 形态同一套 scan API）。
//
// 与另两个工具的分工（别互相替代）：
//   - builtin_detect：节点**内置**检测器（自带 payload 集 + 参数位置枚举）——有内置检测器的类型优先用它；
//   - run_temp_poc（本工具）：自定义 yaml/go，节点执行 + 取证；
//   - batch_request：AI **自己**发请求（不涉及节点、要节流或 zip/cross 配对）。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// runTempPocTool 临时 POC 验证（yaml 模板 或 go 源码；不落库）
func runTempPocTool() *Tool {
	return &Tool{
		Name: "run_temp_poc",
		Description: "用**你编写的 POC**（yaml 模板 或 go 源码）让扫描节点执行一次，取回结果，**什么都不落库**。" +
			"这是**临时验证**入口：只对本次任务/当前目标有效的东西走这里，不要写进 POC 模板库。\n" +
			"【与 generate_poc 的区别（重要，别用错）】\n" +
			"  - run_temp_poc（本工具）：**只跑不存**。临时验证、针对单个 URL 的探测、一次性验证脚本 —— 用这个；\n" +
			"  - generate_poc：把模板**写进全局 POC 模板库**（GUI「POC模板列表」，入库即停用待人工复核）。\n" +
			"    只有当模板是**通用的、可复用的检测能力**（不含本次任务的目标地址等临时信息）时才用它。\n" +
			"    ⚠️ 模板里硬编码绝对 URL 会被控制器拒绝（全局 POC 会被所有任务选用，写死目标 = 让别的任务去扫它）。\n" +
			"【poc_type 二选一】\n" +
			"  - yaml（默认）：传 vulnForm（结构化对象，推荐）或 formYaml（文本）。模板结构见下。\n" +
			"    节点执行后回传**每一步的真实请求与响应原文**（Exchanges），**由你依据响应判断**漏洞是否成立。\n" +
			"  - go：传 source / source_hex / source_b64（与 generate_poc 的 Go 形态同一套 scan API）。\n" +
			"    节点用 yaegi 解释执行，回传 findings（含 Evidence）+ logs + 请求数。\n" +
			"  - **不支持 wasm**：wasm 模板需**远程构建服务编译**（上传源码 zip → 等 5~120s → 下载产物 → 控制器签名），" +
			"且**必须安装到节点并通过签名校验后才能执行**（节点只从本地已加载的 verified wasm POC 取二进制，" +
			"没有\"跑一段 wasm 源码\"的路径）——即 wasm 天生是**全局制品**、做不了临时验证。需要复杂逻辑请用 go。\n" +
			"【yaml 模板结构】\n" +
			"  Name / Level / RequestConfigs[]（Method、Url、Headers、PostData、AdditionalParams、" +
			"ExecuteCondition、Payloads、PayloadVar、PayloadNoStop、Remark）/ MatchRules[]（MatchType、Target、" +
			"Condition、Content、ResponseIndex、Logic、BaselineIndex、DeltaMs）。\n" +
			"  多语言（可选）：Name/Description/Solution/AffectedProducts 可放进 Languages 语言块" +
			"（如 Languages:{cn:{Name:...},en:{Name:...}} + DefaultLanguage:cn）；临时验证通常单语言即可。\n" +
			"  三个关键能力：\n" +
			"    ① payload 枚举：某一步写 Payloads、模板里用 $payload 引用 —— 按每条 payload 各跑一整趟序列，" +
			"命中即停并记录是哪条（请求数 = payload 条数 × 步骤数，单步上限 200；要跑几百条用 batch_request）；\n" +
			"    ② 耗时基线（时间盲注）：MatchType=time + BaselineIndex + DeltaMs —— 用同一次扫描里未注入请求的" +
			"实测耗时当基线，别写死绝对毫秒；\n" +
			"    ③ 跨步骤引用：{{resp:0:body}} / {{GetRespStatus:0}}==200 可写进判据或 ExecuteCondition。\n" +
			"【参数】vulnForm / formYaml（yaml）；source / source_hex / source_b64（go）；" +
			"url 或 rawRequest（目标：模板的 {{BaseURL}} / go 的 scan.Flow 由它决定）；" +
			"timeout（单请求超时秒，默认 30）、waitSeconds（等节点返回秒，默认 120）。\n" +
			"【返回】yaml：found + hit_payload + **Exchanges 逐包明细**（每步 URL/方法/耗时/原始请求/原始响应）；" +
			"go：found + findings（含 Evidence）+ logs。\n" +
			"【与另两个工具的分工】有内置检测器的漏洞（SQLi/XSS/DNSLog/目录/未授权）优先用 builtin_detect（自带 payload 集）；" +
			"只想自己连发一串请求看响应用 batch_request；需要多步骤/payload 枚举/耗时基线的自定义 POC 才用本工具。\n" +
			"【注意】所有请求自动走本任务的「安全测试代理设置」（无需也不能自行指定代理）；" +
			"本工具只读探测、不写数据、不落库；确认成立后用 report_vuln 上报，需要沉淀模板再用 generate_poc。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"poc_type": map[string]any{"type": "string", "description": "yaml（默认）或 go"},
				"vulnForm": map[string]any{"type": "object",
					"description": "yaml 模板（结构化对象，推荐）：Name/Level/RequestConfigs/MatchRules"},
				"formYaml": map[string]any{"type": "string", "description": "yaml 模板文本（与 vulnForm 二选一）"},
				"source":   map[string]any{"type": "string", "description": "（go）完整 Go 源码（`package main` + `func main()`；`import \"scan\"`）"},
				"source_hex": map[string]any{"type": "string",
					"description": "（go）source 的十六进制字节编码（含复杂引号/换行时推荐，零转义问题）。支持 '0x' 或 'hex:' 前缀；优先级最高"},
				"source_b64": map[string]any{"type": "string",
					"description": "（go）source 的 base64 编码（中文字符友好）。前缀必须为 'base64:'；优先级低于 source_hex"},
				"url":         map[string]any{"type": "string", "description": "目标 URL（yaml 的 {{BaseURL}} / go 的 scan.Flow 由它决定）"},
				"rawRequest":  map[string]any{"type": "string", "description": "burp 风格原始请求报文（与 url 二选一；能解析出 BaseURL/Host）"},
				"timeout":     map[string]any{"type": "integer", "description": "单请求超时秒数（默认 30，上限 120）"},
				"waitSeconds": map[string]any{"type": "integer", "description": "等待节点返回的秒数（默认 120，上限 300）"},
				"maxExchangeBytes": map[string]any{"type": "integer",
					"description": "（yaml）单包回传上限字节（默认 8192）"},
				"task_ide": map[string]any{"type": "string", "description": "任务 ID（默认当前会话任务）"},
			},
		},
		// 会向目标真发请求（由节点执行），但检测本身是只读探测：与 builtin_detect 同级
		Perm:    PermSafe,
		Execute: executeRunTempPoc,
	}
}

// executeRunTempPoc 组装参数并派发给控制器 → 扫描节点
func executeRunTempPoc(_ context.Context, args map[string]any, s *Session) ToolResult {
	pocType, errOut := tempPocType(args)
	if errOut != "" {
		return ToolResult{Success: false, Output: errOut}
	}

	// 目标：url 或 rawRequest 至少一个
	url := strings.TrimSpace(argsGetString(args, "url"))
	rawReq := argsGetString(args, "rawRequest")
	if url == "" && strings.TrimSpace(rawReq) == "" {
		return ToolResult{Success: false, Output: "需要 url（目标）或 rawRequest（burp 原始报文）"}
	}

	taskIde := taskIdeOf(s)
	if v := strings.TrimSpace(argsGetString(args, "task_ide")); v != "" && v != taskIde {
		return ToolResult{Success: false, Output: "task_ide 只能填本会话的任务 ID（" + taskIde + "）：" +
			"模板执行要按任务配置的代理/Cookie/协议头访问目标，跨任务会用错网络配置。"}
	}

	waitSec := argsGetInt(args, "waitSeconds", 0)
	if waitSec <= 0 {
		waitSec = tempPocDefaultWaitSec
	}
	if waitSec > tempPocMaxWaitSec {
		waitSec = tempPocMaxWaitSec
	}

	params := map[string]any{"taskIde": taskIde, "waitSeconds": waitSec, "pocType": pocType}
	if url != "" {
		params["url"] = url
	}
	if strings.TrimSpace(rawReq) != "" {
		params["rawRequest"] = rawReq
	}
	if v := argsGetInt(args, "timeout", 0); v > 0 {
		params["timeout"] = v
	}
	if v := argsGetInt(args, "maxExchangeBytes", 0); v > 0 {
		params["maxExchangeBytes"] = v
	}

	// 形态相关的模板载荷
	if pocType == "go" {
		src, errMsg := tempPocGoSource(args)
		if errMsg != "" {
			return ToolResult{Success: false, Output: errMsg}
		}
		params["goSource"] = src
	} else {
		form := args["vulnForm"]
		formYaml := strings.TrimSpace(argsGetString(args, "formYaml"))
		if form == nil && formYaml == "" {
			return ToolResult{Success: false, Output: "yaml 形态需要 vulnForm（结构化模板）或 formYaml（yaml 文本）——" +
				"模板必须含 RequestConfigs（请求步骤）与 MatchRules（判定规则）；要跑 go 源码请传 poc_type=go + source"}
		}
		if form != nil {
			b, merr := json.Marshal(form)
			if merr != nil {
				return ToolResult{Success: false, Output: "vulnForm 序列化失败：" + merr.Error()}
			}
			var obj map[string]any
			if uerr := json.Unmarshal(b, &obj); uerr != nil {
				return ToolResult{Success: false, Output: "vulnForm 规范化失败：" + uerr.Error()}
			}
			params["vulnForm"] = obj
		} else {
			params["formYaml"] = formYaml
		}
	}

	// AI 侧等待必须**比控制器/节点更长**：节点跑模板（多步 × 多 payload）可能到分钟级，
	// 若 AI 侧先超时，模型只会看到"等待控制器应答超时"而丢掉节点给出的可读原因。
	raw, err := systemSendQueryLong(conf.AiSysQryRunTempPoc, params, time.Duration(waitSec+30)*time.Second)
	if err != nil {
		return ToolResult{Success: false, Output: "POC 执行失败：" + err.Error()}
	}
	return ToolResult{Success: true, Output: renderTempPoc(raw, pocType), URL: url}
}

// tempPocType 解析 poc_type（默认 yaml；只认 yaml/go）
func tempPocType(args map[string]any) (string, string) {
	switch strings.ToLower(strings.TrimSpace(argsGetString(args, "poc_type"))) {
	case "", "yaml":
		return "yaml", ""
	case "go":
		return "go", ""
	default:
		return "", "poc_type 只能是 yaml（默认）或 go"
	}
}

// tempPocGoSource 解析 Go 源码（source_hex > source_b64 > source；与 generate_poc 同口径）
func tempPocGoSource(args map[string]any) (string, string) {
	if hexStr := strings.TrimSpace(argsGetString(args, "source_hex")); hexStr != "" {
		decoded, ok := ParseHexOrBase64(hexStr)
		if !ok {
			return "", "source_hex 格式无效（必须以 0x 或 hex: 开头，且为偶数长度十六进制）"
		}
		return decoded, ""
	}
	if b64Str := strings.TrimSpace(argsGetString(args, "source_b64")); b64Str != "" {
		decoded, ok := ParseHexOrBase64(b64Str)
		if !ok {
			return "", "source_b64 格式无效（必须以 base64: 开头，且为合法 base64 字符串）"
		}
		return decoded, ""
	}
	src := argsGetString(args, "source")
	if strings.TrimSpace(src) == "" {
		return "", "go 形态需要 source（完整 Go 源码，含 package main 与检测逻辑）；可改用 source_hex/source_b64"
	}
	return src, ""
}

const (
	// tempPocDefaultWaitSec / tempPocMaxWaitSec 等待节点返回的秒数（与控制器侧口径一致）
	tempPocDefaultWaitSec = 120
	tempPocMaxWaitSec     = 300
	// tempPocMaxExchangeShown 最多展开几个步骤的报文（防上下文被多步 × 大响应刷爆）
	tempPocMaxExchangeShown = 6
	// tempPocExchangeClip 单包正文在**渲染层**再截断一次（节点已按 maxExchangeBytes 截断，这里是兜底：
	// AI 上下文比 TCP 载荷更宝贵）
	tempPocExchangeClip = 3000
)

// renderTempPoc 把回执渲染成给模型看的文本（结论 + 取证）
func renderTempPoc(resp map[string]any, pocType string) string {
	var sb strings.Builder
	found := toBool(resp["Found"])
	success := toBool(resp["Success"])

	if e := toStr(resp["Error"]); e != "" && !found {
		// Success=false 或跑完但有错误：把原因如实给出（别让模型把"节点报错"当"不存在漏洞"）
		sb.WriteString("POC 执行未成功：" + truncateText(e, 500) + "\n")
		if !success {
			return sb.String()
		}
	}

	fmt.Fprintf(&sb, "临时 POC（%s）执行结论：**%s**\n", pocType,
		map[bool]string{true: "命中（判定规则成立）", false: "未命中"}[found])
	fmt.Fprintf(&sb, "实际发送请求：%d 次\n", toInt64(resp["HttpCount"]))
	if p := toStr(resp["HitPayload"]); p != "" {
		fmt.Fprintf(&sb, "命中的 payload：%s\n", truncateForLog(p, 300))
	}
	if findings := renderTempPocFindings(resp["Findings"]); findings != "" {
		sb.WriteString(findings)
	}
	if logs := toStrList(resp["Logs"]); len(logs) > 0 {
		sb.WriteString("POC 日志：\n")
		for i, l := range logs {
			if i >= 10 {
				break
			}
			sb.WriteString("  " + truncateForLog(l, 300) + "\n")
		}
	}

	exs := tempPocExchanges(resp["Exchanges"])
	if len(exs) == 0 {
		if pocType == "yaml" {
			sb.WriteString("\n（本次未回传逐包报文：节点可能未启用逐包回传，或请求全部失败）\n")
		}
	} else {
		shown := exs
		if len(shown) > tempPocMaxExchangeShown {
			shown = shown[:tempPocMaxExchangeShown]
		}
		fmt.Fprintf(&sb, "\n--- 逐包明细（共 %d 步，展开前 %d 步）---\n", len(exs), len(shown))
		for _, ex := range shown {
			fmt.Fprintf(&sb, "\n=== 第 %d 步：%s %s（耗时 %dms）===\n",
				ex.Index+1, ex.Method, ex.URL, ex.TimeMs)
			sb.WriteString("--- 实际发出的请求 ---\n")
			sb.WriteString(truncateText(ex.Request, tempPocExchangeClip))
			if !strings.HasSuffix(ex.Request, "\n") {
				sb.WriteString("\n")
			}
			sb.WriteString("--- 实际返回的响应 ---\n")
			if strings.TrimSpace(ex.Response) == "" {
				sb.WriteString("(无响应：请求失败或超时)\n")
			} else {
				sb.WriteString(truncateText(ex.Response, tempPocExchangeClip))
				sb.WriteString("\n")
			}
		}
		if len(exs) > len(shown) {
			fmt.Fprintf(&sb, "\n（其余 %d 步未展开，如需查看请缩小模板步骤数或单步 payload 数重跑）\n", len(exs)-len(shown))
		}
	}

	sb.WriteString("\n【结论提示】请**依据上面的真实请求/响应**判断漏洞是否成立：" +
		"成立则用 report_vuln 上报；若这条 POC 是**通用的、可复用的检测能力**，再用 generate_poc 沉淀到" +
		"POC 模板库（**临时/只对本次任务有效就不要沉淀**）；未命中不代表一定不存在——可调整 payload、" +
		"放宽 MatchRules，或用 builtin_detect 对照内置检测器结果。\n")
	return truncateText(sb.String(), maxObservationBody)
}

// renderTempPocFindings 渲染 Findings（go 形态回传；yaml 命中时节点也会给摘要）
func renderTempPocFindings(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var list []map[string]any
	if err := json.Unmarshal(b, &list); err != nil || len(list) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("命中摘要：\n")
	for i, f := range list {
		if i >= 3 {
			break
		}
		fmt.Fprintf(&sb, "  - %s（%s）%s\n", toStr(f["Name"]), toStr(f["Level"]),
			truncateForLog(toStr(f["Detail"]), 300))
		if ev := toStr(f["Evidence"]); ev != "" {
			sb.WriteString("    证据：" + truncateForLog(ev, 500) + "\n")
		}
	}
	return sb.String()
}

// tempPocExchanges 解析 Exchanges（节点回执里的逐包明细）
func tempPocExchanges(v any) []conf.PocTestExchange {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []conf.PocTestExchange
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}
