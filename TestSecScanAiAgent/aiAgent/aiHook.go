package aiAgent

// aiHook.go —— AI 请求 Hook：把 AI 工具发出的请求按规则捕获并回传控制器（2026-09-20）
//
// ============================================================================
// 用户诉求（原文要点）
// ============================================================================
// 「全局Hook配置 → Hook管理」此前**只能 Hook 漏洞**（按漏洞标识/关键字匹配扫描节点的流量）。
// 用户要求把 **AI 请求**也纳入同一套 Hook：
//
//	"这个 Hook 可以支持 AI 请求的技能对应的工具吗，特别是网络请求的地方……
//	 比如说提供内置工具的函数名称 http_request() 或浏览器请求那种（这种只要模拟构建请求的
//	 数据包其实就可以了）——只要是这个任务发起的请求都支持 hook，
//	 将数据包和 hook 漏洞那种方式存到磁盘里面。主要下拉提示也需要注入。"
//
// ============================================================================
// 设计（与扫描节点链路并行，不改动其行为）
// ============================================================================
//  1. **规则**：GUI 新增 HookType=`ai`，VulnIde 填 AiAgent 内置工具名（如 http_request）。
//     控制器把已启用的 ai 规则过滤成 `AiHookRules{Tools}` 下发（AiCmdSetHookRules），
//     本文件存到内存（`aiHookTools`）。**不落盘**：规则源头在控制器，节点重启后注册时会重新下发。
//  2. **捕获**：工具执行**之后**自查规则命中即组装记录（本文件 captureAiHook），
//     与工具本身的成败**完全解耦**——捕获失败只记日志，绝不影响工具返回值（Hook 是旁路观测）。
//  3. **回传**：AiCmdHookPush → 控制器既有的 Hook 聚合管线 → 与漏洞 Hook 落**同一份**
//     log/hook/<TaskIde>.json（「Hook管理 → 流量列表」并列可见）。
//
// ============================================================================
// 与扫描节点链路的关键差异：**报文内联**
// ============================================================================
// 漏洞 Hook 的记录只有元数据，报文文件在**扫描节点本地**（/log/HookHttpPack/<TaskIde>/<PackIde>.json），
// GUI 按 PackIde 向节点拉取（GetHookPacketDetail）。
// AI 请求的报文只存在于 AiAgent 侧，节点没有 → 故把 RawRequest/RawResponse **内联进记录**
// 一并回传（[]byte 在 JSON 里自动 base64，GUI 侧 decodePacketB64 直接可渲染），
// 记录里以 HookSource="ai" 标明来源，GUI 据此走"用内联报文"而不是"回节点拉"。
//
// ============================================================================
// 覆盖范围（刻意划清，避免"看起来都能抓"的误解）
// ============================================================================
//   · http_request —— **真实报文**（请求行+头+体 / 状态行+头+体），见 tool_http.go；
//   · browser_navigate —— **模拟构建的 GET 报文**（用户原话："这种只要模拟构建请求的数据包其实
//     就可以了"）：浏览器只回报导航结果，拿不到浏览器内核的真实报文，故按 URL 合成一条 GET；
//   · 其它浏览器动作（click/input/evaluate_js）与 batch_request / tcp_request / udp_send
//     **不在本轮范围**：它们要么发不出可归属的单条请求（一次点击可能触发 N 个子请求），
//     要么不是 HTTP 报文形态（HookTableLogRecord 是 HTTP 语义的结构体）。
//     要覆盖它们需要另定报文模型，属独立改动。
// ============================================================================

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/AiAgent/confType"
)

var (
	aiHookMu    sync.RWMutex
	aiHookTools map[string]bool // 需要捕获的工具名（控制器下发，空 = 不捕获任何工具）
)

/**
 * 单次工具调用最多上报多少条 AI Hook 记录（2026-09-20 补 `batch_request` 时新增）。
 *
 * 为什么需要上限：`batch_request` 是 **payload 枚举**工具（payload 条数 × 步骤数），
 * 一次调用可能发出上千条请求；而 Hook 落盘是"整个任务的数组整体重写"
 * （`common.SaveHookTableLogRecord`），无上限会把 `log/hook/<TaskIde>.json` 撑到几十 MB
 * 且每次刷盘都重写一遍。200 与派单上限同量级，够覆盖常规批量。
 * 超限时**记一条日志**（不是静默截断）—— 静默丢数据是本工程反复踩过的坑。
 */
const aiHookMaxPerCall = 200

// ApplyAiHookRulesSync 控制器→AiAgent：AI 请求 Hook 规则同步（AiCmdSetHookRules 载荷）。
//
// 与 ApplyCaRulesSync 的差异：**没有哈希短路**。规则体积极小（几十个工具名），
// 每次下发直接覆盖即可；而"关掉某条规则必须立刻停止捕获"是用户可见语义，
// 任何"看起来没变化就跳过"的优化都可能让关闭动作延迟生效。
func ApplyAiHookRulesSync(data []byte) {
	var rules conf.AiHookRules
	if err := json.Unmarshal(data, &rules); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.aiHook-01"}, "", err)
		return
	}
	set := make(map[string]bool, len(rules.Tools))
	for _, t := range rules.Tools {
		if name := strings.TrimSpace(t); name != "" {
			set[name] = true
		}
	}
	aiHookMu.Lock()
	aiHookTools = set
	aiHookMu.Unlock()
	conf.LogInfo(conf.LogOption{LangKey: "ai.aiHook-02"}, "", len(set), strings.Join(rules.Tools, ","))
}

// AiHookEnabled 该工具名是否命中已启用的 AI 请求 Hook 规则。
func AiHookEnabled(tool string) bool {
	if strings.TrimSpace(tool) == "" {
		return false
	}
	aiHookMu.RLock()
	defer aiHookMu.RUnlock()
	return aiHookTools[tool]
}

// aiHookSnapshot 当前规则（供单测与状态查询，避免测试直接读全局变量）
func aiHookSnapshot() []string {
	aiHookMu.RLock()
	defer aiHookMu.RUnlock()
	out := make([]string, 0, len(aiHookTools))
	for name := range aiHookTools {
		out = append(out, name)
	}
	return out
}

// aiHookMeta 捕获时由各工具提供的元信息（报文以外的字段）
type aiHookMeta struct {
	Method     string
	URL        string
	StatusCode int
	DurationMs int64
	MIME       string
	// Note 记录到日志的补充说明（如"浏览器导航为模拟构建的 GET 报文"），进日志不进记录
	Note string
}

// captureAiHook 按规则捕获一次 AI 工具请求并上报控制器（best-effort，永不 panic/阻断工具）。
//
// 调用方约定：**工具执行完成后**调用，传真实请求/响应报文；未命中规则时零开销（一次 map 查询）。
func (s *Session) captureAiHook(toolName string, req, res []byte, meta aiHookMeta) {
	if s == nil || !AiHookEnabled(toolName) {
		return
	}
	if s.Task.TaskIde == "" {
		// 没有任务标识就无处归属（控制器按 TaskIde 聚合），记一条便于排查而不是静默丢弃
		conf.LogDebug(conf.LogOption{LangKey: "ai.aiHook-03"}, "", toolName)
		return
	}

	rec := conf.HookTableLogRecord{
		PackIde:          "aihook-" + newAiHookPackSuffix(),
		TaskIde:          s.Task.TaskIde,
		Domain:           requestHost(meta.URL),
		RequestURL:       meta.URL,
		RequestMethod:    strings.ToUpper(strings.TrimSpace(meta.Method)),
		HookMatchKeyword: toolName, // 与规则里的 VulnIde 同值：控制器列表按它过滤回本规则
		ReqMIME:          strings.TrimSpace(meta.MIME),
		RequestLength:    fmt.Sprintf("%d 字节", len(req)),
		RequestTime:      time.Now().Format("2006-01-02 15:04:05"),
		RequestDuration:  meta.DurationMs,
		StatusCode:       meta.StatusCode,
		Selected:         true,
		HookSource:       conf.HookSourceAi,
		RawRequest:       req,
		RawResponse:      res,
	}
	if err := s.pushAiHookRecord(rec); err != nil {
		// 上报失败不影响工具结果，但要留下痕迹（Hook 是旁路观测，不能反噬主流程）
		conf.LogDebug(conf.LogOption{LangKey: "ai.aiHook-04"}, "", toolName, err)
		return
	}
	// 逐条日志用 **Debug**（2026-09-20 调整）：`batch_request` 一次调用最多捕获 200 条，
	// 每条都打 INFO 会把 AiAgent 日志刷成 200 行/次（payload 枚举时尤其明显）。
	// 权威记录在「Hook管理 → 流量列表」，日志只在排障时需要；批量调用另有一条 INFO 汇总。
	conf.LogDebug(conf.LogOption{LangKey: "ai.aiHook-05"}, "", toolName, meta.Method, meta.URL, len(req), len(res))
}

// pushAiHookRecord 把记录发给控制器（AiCmdHookPush）。
//
// Command3 用 SessionId：与 ca_findings_push 同口径，控制器侧日志/排障能按会话串起来。
func (s *Session) pushAiHookRecord(rec conf.HookTableLogRecord) error {
	if conf.Call.SendTcpDataJson == nil {
		return fmt.Errorf("TCP 通道未初始化")
	}
	return conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdHookPush,
		s.Task.SessionId, "", conf.AiCmdHookPush, rec)
}

/**
 * newAiHookPackSuffix 生成包标识后缀（**进程内单调递增**，保证唯一）。
 *
 * 2026-09-20 修正：最初只用"秒 + 微秒"时间戳，实测在同一微秒内连发时**会重复**——
 * `batch_request` 正是紧循环逐条发请求的工具，一次调用就能造出多条同 PackIde 的记录，
 * 而 GUI 的列表/详情定位、去重都按 PackIde 走（撞了就会串行/丢行）。
 * 现改为"秒 + 全局原子计数"，既唯一又大致按时间有序（展示时间另有 RequestTime 字段）。
 */
func newAiHookPackSuffix() string {
	return fmt.Sprintf("%d-%08d", time.Now().Unix(), atomic.AddUint64(&aiHookPackSeq, 1))
}

// aiHookPackSeq 包标识序号（进程内单调递增；见 newAiHookPackSuffix 注释）
var aiHookPackSeq uint64

// buildBrowserNavigateRequest 为「浏览器导航」合成一条 GET 请求报文。
//
// 为什么是合成而非真实抓包：浏览器导航由内核发起（可能带内核自己的头、重定向链），
// AiAgent 拿不到其原始报文；而用户在诉求里明确接受这种近似——"浏览器请求那种
// （这种只要模拟构建请求的数据包其实就可以了）"。合成报文保留了**可复现的最小要素**
// （方法 + 绝对 URL + Host 头），足以在重放模块里复现同一次导航。
//
// 与 http_request 的真实报文在记录里无法区分真假，故在请求头里留一行注释说明来源。
func buildBrowserNavigateRequest(rawURL string) []byte {
	u, err := url.Parse(rawURL)
	path := rawURL
	host := ""
	if err == nil {
		path = u.RequestURI()
		host = u.Host
		if path == "" {
			path = "/"
		}
	}
	var sb strings.Builder
	sb.WriteString("GET " + path + " HTTP/1.1\r\n")
	if host != "" {
		sb.WriteString("Host: " + host + "\r\n")
	}
	sb.WriteString("User-Agent: " + defaultUserAgent() + "\r\n")
	sb.WriteString("Accept: */*\r\n")
	sb.WriteString("X-Hook-Note: 浏览器导航，报文为 AiAgent 模拟构建（非内核原始报文）\r\n")
	sb.WriteString("\r\n")
	return []byte(sb.String())
}

// buildBrowserNavigateResponse 为「浏览器导航」合成响应报文（只有可得的要素）。
//
// 浏览器工具回报的是"是否导航成功 + 标题/正文摘要"，没有状态行与响应头；
// 这里只写一行可读结果，避免伪造 `HTTP/1.1 200 OK` 这类不存在的事实。
func buildBrowserNavigateResponse(ok bool, detail string) []byte {
	status := "导航失败"
	if ok {
		status = "导航成功"
	}
	body := strings.TrimSpace(detail)
	if body == "" {
		body = "（浏览器未回报正文）"
	}
	return []byte(fmt.Sprintf("# %s（浏览器导航，无原始响应报文）\n# %s\n", status, body))
}

/**
 * aiHookNoResponseNote 请求发出去但**没有拿到响应**时的响应侧占位（2026-09-20）。
 *
 * 为什么不留空：`HookTableLogRecord` 没有"错误"字段，留空与"报文没被捕获"在界面上完全一样，
 * 用户无法判断是目标没响应还是 Hook 漏了。故按既有约定（浏览器记录同款）写一行 `#` 注释，
 * **绝不伪造状态行**。
 */
func aiHookNoResponseNote(err error) []byte {
	reason := "目标无响应"
	if err != nil {
		reason = strings.Join(strings.Fields(err.Error()), " ")
	}
	if len(reason) > 300 {
		reason = reason[:300] + "…"
	}
	return []byte("# 请求已发出但未取得响应报文（无状态行，非抓包缺失）\n# 原因：" + reason + "\n")
}
