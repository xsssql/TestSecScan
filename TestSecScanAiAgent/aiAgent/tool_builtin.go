package aiAgent

// ============================================================================
// tool_builtin.go —— 扫描节点「内置漏洞检测」工具（2026-09-17 新增）
// ============================================================================
// 用户诉求（原话要点）：
//   "扫描节点本身已经内置了注入、XSS、DNSLog、目录扫描的漏洞，当 AI 在测试这类漏洞的时候
//    直接调用扫描节点使用内置的方法进行测试，并告诉 AI 内置了哪些 Payload，让 AI 来决定
//    针对当前这个漏洞是否要增加 Payload 再扫描验证……扫描节点使用固定的 Payload 测试完成
//    之后直接告诉 AI 使用这个内置的漏洞验证方法是否存在漏洞，存在漏洞的再让 AI 验证。"
//
// 于是两个工具构成一条**固定流程**（描述里已写明，模型照做即可）：
//   1. `builtin_payloads`：先看该类型的内置 payload 清单（还有会注入哪些参数位置、检测原理与局限）；
//   2. `builtin_detect` ：带上请求跑一次内置检测；内置不够用时用 `extra_payloads` 追加；
//   3. 命中 → 用 `http_request` 实测复现（拿真实报文），再 `report_vuln` 上报；
//      未命中 → 结合工具返回的「局限」判断是否换类型（如报错型没命中换布尔/时间盲注）。
//
// 为什么值得优先用：节点那套检测自带按 ScanSeed 分级的 payload 集与按参数位置
// （query/form/json/formjson）自动替换，几十条 payload × 多个参数位置一次跑完；
// AI 手搓同样的覆盖要几十次 http_request，慢且容易漏参数位置。
//
// 任务网络（用户硬性要求）：代理由**控制器按任务配置注入**（AI 无法也不应该指定）——
// 工具描述里已明确告知，避免模型试图传 proxy 参数绕过。

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// builtinDetectTool 对给定请求跑一次扫描节点内置检测
func builtinDetectTool() *Tool {
	return &Tool{
		Name: "builtin_detect",
		Description: `用**扫描节点的内置检测器**对目标跑一次漏洞检测（比逐个手搓 payload 快得多，且自带参数位置枚举）。
适用类型：sqli_error/sqli_bool/sqli_union/sqli_time（SQL 注入四型）、xss_reflected/xss_stored/xss_dom、dnslog（命令注入/SSRF/XXE 等带外）、dir_browse（目录浏览）、dir_scan（目录扫描探测，零配置按内置全量目录字典探测）、file_read（任意文件读取，路径清单来自模板专项规则）、unauthorized（未授权）。
【推荐流程】① 先用 builtin_payloads 看该类型的内置 payload 清单与局限；② 内置够用就直接 builtin_detect；③ 内置不够（如目标有 WAF 需要特殊绕过写法）就把自己的 payload 放进 extra_payloads 一起跑；④ 返回 found=true 时再用 http_request 实测复现拿报文，然后 report_vuln 上报。
【参数】
- vuln_type（必填）：上面的类型 key
- raw_request：burp 风格原始请求报文（请求行+协议头+空行+Body）。**优先用它**——参数注入点从报文里解析，GET/POST/JSON 各参数都会被自动替换测试
- url / method：没有原始报文时用这两个（只能覆盖 query/form 等能从 URL 推出的位置）
- extra_payloads：字符串数组，**临时**追加到内置 payload 之后（去重；只影响本次调用，不改模板）。例：["' AND SLEEP(5)-- -","'/**/OR/**/1=1-- -"]
  对 file_read（任意文件读取）**可临时增删文件路径**：普通项=本次追加（如 "../../../../../../etc/passwd"），
  以减号开头的项=本次排除模板里的某条（如 "-/etc/shadow"）；两种都只对本参数生效、不修改漏洞模板
- scan_seed：1-5，越大 payload 越多越慢（默认 2）。先用默认；没命中再提到 4-5 复测
- wait_seconds：等待节点返回的上限秒数（默认 90，最大 300）。检测较慢时调大，别设为 0
【返回】found（是否命中）、evidence（命中证据摘要）、payloads_used（本次实际用了哪些 payload）、param_hosts（注入了哪些参数位置）、http_count（实际发了几次请求）、rank（命中等级）。found=false 时**不代表一定不存在**——看 builtin_payloads 里的「局限」再决定换类型或加大 scan_seed。
【注意】所有请求自动走本任务的「安全测试代理设置」（无需也不能自行指定代理）。`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"vuln_type":      map[string]any{"type": "string", "description": "内置检测类型 key（见 builtin_payloads）"},
				"raw_request":    map[string]any{"type": "string", "description": "burp 风格原始请求报文（优先于 url）"},
				"url":            map[string]any{"type": "string", "description": "目标 URL（无原始报文时使用）"},
				"method":         map[string]any{"type": "string", "description": "HTTP 方法（默认 GET）"},
				"extra_payloads": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "追加的内置外 payload（内置不够用时）"},
				"scan_seed":      map[string]any{"type": "integer", "description": "扫描深度 1-5（默认 2）"},
				"wait_seconds":   map[string]any{"type": "integer", "description": "等待节点返回的秒数上限（默认 90，最大 300）"},
				"task_ide":       map[string]any{"type": "string", "description": "任务 ID（默认当前会话任务）"},
			},
			"required": []string{"vuln_type"},
		},
		// 只读语义但会向目标发**真实请求**：与 http_request 的 GET 同级（Safe），
		// 由任务的沙盒/权限分级统一约束——检测本身是只读探测，不构成写入。
		Perm:    PermSafe,
		Execute: executeBuiltinDetect,
	}
}

// builtinPayloadsTool 查内置检测类型与 payload 清单
func builtinPayloadsTool() *Tool {
	return &Tool{
		Name: "builtin_payloads",
		Description: `查看**扫描节点内置检测器**的能力与 payload 清单（在 builtin_detect 之前调用，用来判断"内置够不够用"）。
【参数】
- vuln_type：可选。填了就只返回该类型的详情；不填返回全部类型的概览
- scan_seed：可选，1-5（默认 2）——返回的就是该深度下**实际会跑**的 payload 清单
【返回】每个类型的：key（传给 builtin_detect）、name、param_hosts（会注入哪些参数位置：query/form/json/formjson）、payloads（内置 payload 清单）、dynamic_note（动态生成的 payload 说明，如布尔盲注的真假对、时间盲注的方言语句）、description（检测原理与**局限**，据此判断未命中是否可信）。
【怎么用】把返回的 payloads 与自己掌握的知识对比：若目标疑似有 WAF/特殊语法，内置清单不够，就把补充 payload 通过 builtin_detect 的 extra_payloads 传进去一起跑。`,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"vuln_type": map[string]any{"type": "string", "description": "只看某个类型（留空=全部）"},
				"scan_seed": map[string]any{"type": "integer", "description": "扫描深度 1-5（默认 2）"},
			},
		},
		Perm:    PermSafe,
		Execute: executeBuiltinPayloads,
	}
}

// executeBuiltinPayloads 查清单
func executeBuiltinPayloads(_ context.Context, args map[string]any, s *Session) ToolResult {
	params := map[string]any{}
	if v := strings.TrimSpace(argsGetString(args, "vuln_type")); v != "" {
		params["vulnType"] = v
	}
	if v := argsGetInt(args, "scan_seed", 0); v > 0 {
		params["scanSeed"] = v
	}
	params["taskIde"] = taskIdeOf(s)
	// 与控制器侧的等待口径对齐（2026-09-17）：控制器对 AiSysQryBuiltinPayloads 默认等 90s，
	// 此前 AI 侧固定 45s 先超时 → 模型看到"等待控制器应答超时"，其实控制器随后会给出有效清单，
	// 于是把"清单查询"误判为不可用。现显式传 waitSeconds 并让 AI 等待 = 控制器等待 + 20s 余量。
	waitSec := builtinDefaultWaitSec
	if v := argsGetInt(args, "wait_seconds", 0); v > 0 {
		waitSec = v
	}
	if waitSec > builtinMaxWaitSec {
		waitSec = builtinMaxWaitSec
	}
	params["waitSeconds"] = waitSec
	raw, err := systemSendQueryLong(conf.AiSysQryBuiltinPayloads, params, time.Duration(waitSec+20)*time.Second)
	if err != nil {
		return ToolResult{Success: false, Output: "查询内置 payload 清单失败：" + err.Error()}
	}
	return ToolResult{Success: true, Output: renderBuiltinPayloads(raw)}
}

// executeBuiltinDetect 跑检测
func executeBuiltinDetect(_ context.Context, args map[string]any, s *Session) ToolResult {
	vulnType := strings.TrimSpace(argsGetString(args, "vuln_type"))
	if vulnType == "" {
		return ToolResult{Success: false, Output: "vuln_type 必填：先用 builtin_payloads 查看可用类型"}
	}
	rawReq := argsGetString(args, "raw_request")
	url := strings.TrimSpace(argsGetString(args, "url"))
	if strings.TrimSpace(rawReq) == "" && url == "" {
		return ToolResult{Success: false, Output: "raw_request 与 url 至少给一个（raw_request 更全：参数注入点从原始报文解析）"}
	}
	waitSec := builtinDefaultWaitSec
	if v := argsGetInt(args, "wait_seconds", 0); v > 0 {
		waitSec = v
	}
	if waitSec > builtinMaxWaitSec {
		waitSec = builtinMaxWaitSec
	}
	// task_ide 参数（2026-09-17）：schema 里暴露了它，就必须要么生效、要么明确拒绝。
	// 旧实现完全忽略该参数 → 模型以为"可以对指定任务跑检测"，实际用的是当前会话任务的
	// 代理/Cookie/协议头配置（静默用错配置）。这里只接受与本会话一致的值，不一致则报错。
	taskIde := taskIdeOf(s)
	if v := strings.TrimSpace(argsGetString(args, "task_ide")); v != "" && v != taskIde {
		return ToolResult{Success: false, Output: "task_ide 只能填本会话的任务 ID（" + taskIde + "）：内置检测要按任务配置的代理/Cookie/协议头访问目标，" +
			"跨任务检测会用错网络配置。若要测试其它任务，请在那个任务里发起 AI 会话。"}
	}
	params := map[string]any{
		"vulnType":    vulnType,
		"taskIde":     taskIde,
		"waitSeconds": waitSec,
	}
	if strings.TrimSpace(rawReq) != "" {
		params["rawRequest"] = rawReq
	}
	if url != "" {
		params["url"] = url
	}
	if v := strings.TrimSpace(argsGetString(args, "method")); v != "" {
		params["method"] = v
	}
	if v := argsGetInt(args, "scan_seed", 0); v > 0 {
		params["scanSeed"] = v
	}
	if list := argsGetStringList(args, "extra_payloads"); len(list) > 0 {
		params["extraPayloads"] = list
	}

	// AI 侧等待必须**比控制器等待更长**：控制器等不到节点会在 waitSec 秒后回一条"超时"应答，
	// 若 AI 侧先超时，模型看到的是"等待控制器应答超时"（丢掉控制器给出的可读原因）。
	raw, err := systemSendQueryLong(conf.AiSysQryBuiltinDetect, params, time.Duration(waitSec+20)*time.Second)
	if err != nil {
		return ToolResult{Success: false, Output: "内置检测失败：" + err.Error()}
	}
	return ToolResult{Success: true, Output: renderBuiltinDetect(raw)}
}

// ── 以下为工具内部共用 ─────────────────────────────────────────────────────

const (
	// builtinDefaultWaitSec / builtinMaxWaitSec 默认与上限等待秒数（与控制器侧口径一致）
	builtinDefaultWaitSec = 90
	builtinMaxWaitSec     = 300
	// builtinQueryTimeout 清单查询的等待上限（仅一次节点往返，很快）
	builtinQueryTimeout = 45 * time.Second
)

// taskIdeOf 取当前会话的任务 ID（s.Task 是值类型，只需判 s 为空）
func taskIdeOf(s *Session) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(s.Task.TaskIde)
}

// systemSendQueryLong 与 systemSendQuery 相同，但可指定等待时长，返回业务 Result。
//
// 控制器侧用 Success=false + Error 表达"业务失败"（不是传输失败），这里统一转成 Go error，
// 让工具层走同一条"失败即告诉模型原因"的路径。
func systemSendQueryLong(queryType string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	resp, err := systemSendQueryTimeout(queryType, params, timeout)
	if err != nil {
		return nil, err
	}
	if !resp.Success {
		if strings.TrimSpace(resp.Error) == "" {
			return nil, fmt.Errorf("%s 查询被控制器拒绝（未给出原因）", queryType)
		}
		return nil, fmt.Errorf("%s", resp.Error)
	}
	return resp.Result, nil
}

// renderBuiltinPayloads 把清单应答渲染成给模型看的文本（紧凑、可读，避免塞爆上下文）
func renderBuiltinPayloads(resp map[string]any) string {
	types, _ := resp["Types"].([]any)
	if len(types) == 0 {
		// 兼容 JSON 往返后的形态（[]map[string]any）
		if m, ok := resp["Types"].([]map[string]any); ok {
			for _, it := range m {
				types = append(types, it)
			}
		}
	}
	if len(types) == 0 {
		return "内置检测清单为空（节点未返回任何类型定义）"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("扫描节点内置检测能力（共 %d 类）：\n", len(types)))
	for _, it := range types {
		t, _ := it.(map[string]any)
		if t == nil {
			continue
		}
		sb.WriteString(fmt.Sprintf("\n■ %s（key=%s，模板 %s）\n", toStr(t["Name"]), toStr(t["Key"]), toStr(t["VulnIde"])))
		if hosts := toStrList(t["ParamHosts"]); len(hosts) > 0 {
			sb.WriteString("  注入位置：" + strings.Join(hosts, "/") + "\n")
		}
		if ps := toStrList(t["Payloads"]); len(ps) > 0 {
			// payload 可能较多：全部列出（AI 需要据此判断"够不够用"），但单条截断
			show := make([]string, 0, len(ps))
			for _, p := range ps {
				show = append(show, truncateText(p, 120))
			}
			sb.WriteString(fmt.Sprintf("  内置 payload（%d 条）：%s\n", len(ps), strings.Join(show, " | ")))
		}
		if dn := toStr(t["DynamicNote"]); dn != "" && dn != "无（全部为固定 payload 清单）" {
			sb.WriteString("  动态 payload：" + truncateText(dn, 300) + "\n")
		}
		if d := toStr(t["Description"]); d != "" {
			sb.WriteString("  说明与局限：" + truncateText(d, 400) + "\n")
		}
	}
	sb.WriteString("\n提示：内置 payload 不够用时，用 builtin_detect 的 extra_payloads 追加你自己的写法；命中后再用 http_request 实测复现。")
	return sb.String()
}

// renderBuiltinDetect 把检测结果渲染成给模型看的文本
func renderBuiltinDetect(resp map[string]any) string {
	if e := toStr(resp["Error"]); e != "" {
		// Error 可能是"部分失败"（如个别请求超时）——仍把结论显示出来，不让模型误判
		if !toBool(resp["Found"]) {
			return "内置检测未完成：" + e
		}
	}
	var sb strings.Builder
	name := toStr(resp["Name"])
	vt := toStr(resp["VulnType"])
	sb.WriteString(fmt.Sprintf("内置检测类型：%s（%s）\n", name, vt))
	sb.WriteString(fmt.Sprintf("结论：**%s**\n", map[bool]string{true: "命中（存在漏洞）", false: "未命中"}[toBool(resp["Found"])]))
	if r := toStr(resp["Rank"]); r != "" && r != "none" {
		sb.WriteString("危险等级：" + r + "\n")
	}
	sb.WriteString(fmt.Sprintf("实际发送请求：%d 次；注入位置：%s\n", toInt64(resp["HttpCount"]), strings.Join(toStrList(resp["ParamHosts"]), "/")))
	if used := toStrList(resp["PayloadsUsed"]); len(used) > 0 {
		show := make([]string, 0, len(used))
		for _, p := range used {
			show = append(show, truncateText(p, 100))
		}
		sb.WriteString(fmt.Sprintf("本次使用的 payload（%d 条）：%s\n", len(used), strings.Join(show, " | ")))
	} else {
		sb.WriteString("本次使用的 payload：动态生成（见 builtin_payloads 的 dynamic_note）\n")
	}
	if ev := toStr(resp["Evidence"]); ev != "" {
		sb.WriteString("命中证据：" + truncateText(ev, 1500) + "\n")
	}
	if e := toStr(resp["Error"]); e != "" {
		sb.WriteString("过程提示：" + truncateText(e, 300) + "\n")
	}
	if !toBool(resp["Found"]) {
		sb.WriteString("注意：未命中**不等于不存在**——请对照 builtin_payloads 里该类型的「局限」决定换类型（如报错型→布尔/时间盲注）或加大 scan_seed 复测。\n")
	} else {
		sb.WriteString("下一步：用 http_request 按证据里的请求/响应实测复现（拿到真实报文），确认后用 report_vuln 上报。\n")
	}
	if !toBool(resp["proxyUsed"]) {
		sb.WriteString("（本任务未配置安全测试代理，检测为直连发起）\n")
	}
	return sb.String()
}

// ── 轻量取值/转换助手（事件载荷是 JSON 往返后的 map[string]any）──────────────

func toStr(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func toBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true")
	default:
		return false
	}
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int:
		return int64(t)
	case int64:
		return t
	case string:
		var n int64
		if _, err := fmt.Sscanf(t, "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

func toStrList(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, it := range t {
			if s := toStr(it); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		var arr []string
		if json.Unmarshal([]byte(t), &arr) == nil {
			return arr
		}
		return []string{t}
	default:
		return nil
	}
}

// argsGetStringList 从工具参数里取字符串数组（容忍模型传单字符串）
func argsGetStringList(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	out := toStrList(v)
	sort.Strings(out) // 稳定顺序：便于日志比对（payload 集合本身无序）
	return out
}
