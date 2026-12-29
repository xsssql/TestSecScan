package aiAgent

// ============================================================================
// tool_batch —— 批量请求（batch_request）工具（2026-09-17 新增；2026-09-20 扩展）
// ============================================================================
// 用户诉求（原话要点）："在 AI 渗透代理的内置工具里面增加一个批量请求 Payload：这个批量请求可以支持
// AI 生成一个基准模版请求(请求体)，然后可以替换(正则或文本)基准请求包，每次请求之前使用基准模版替换为
// 指定的 Payload，然后请求完成之后支持在批量请求里面查找关键字(正则或文本)，如果找到则返回基准模版请求
// (原始请求体)替换后的请求体(相当于实际真实发起的请求)和实际返回的数据包——这种方便那种大批量测试
// 某种类型的漏洞，而不用来回的对话；并且更新提示词告诉 AI 如果需要多次不同 payload 请求建议使用这个工具"。
//
// 2026-09-20 扩展（用户第二条诉求，原话要点）："支持另一种模式：AI 给出请求 url
// `127.0.0.1/index.php?a={$val}`，`{$val}` 用一堆 payload 来替换；协议头、请求体也都支持这种变量；
// 一般来说请求包是固定的、只有几处会变，变化的地方直接用变量代替。要支持每次替换一个变量，也要支持
// 一次替换多个变量（一对一替换、以及交叉替换，用参数控制），并且让 AI 给出可能的关键字或
// '延时大于多少毫秒' 作为判据，把命中的请求交给 AI 判断。"
//   - **多变量模板模式**：模板里写 `{$名}`，用 `variables` 给每个变量的取值数组；
//     `combine=zip` 一对一（user=admin 配 pwd=123）、`combine=cross` 交叉（笛卡尔积）；
//   - **耗时判据**：`time_threshold_ms`——响应耗时 ≥ 该值即算命中（时间盲注），
//     与 `match_patterns`（关键字判据）可单用也可同时用；
//   - `include_all`：除命中外把未命中响应也回传（便于 AI 自行比对判定）。
//
// 与 http_request 的关系：同一个网络链路（任务代理/Cookie/自定义协议头 + 目标白名单 + 自签名证书忽略），
// 差别只在"一条一条地发、并且按判定条件过滤后再回传"：
//   - 输入：基准请求模板（burp 原始报文 或 url/method/headers/body）
//     + payload 列表（单占位标记）或 variables（多变量）+ 判定条件（关键字 / 耗时阈值）；
//   - 每条：替换进模板 → 真实发送 → 在**完整响应原文**（状态行+协议头+响应体）里找关键字、并看耗时；
//   - 输出：只回传**命中**的条目（实际发出的请求原文 + 命中原因 + 实际响应），未命中的只给计数——
//     否则几十上百条响应会直接挤爆模型上下文，也就失去了"省对话"的意义。
//
// 安全约束（与 http_request 同口径，另有批量专属限制）：
//   - 每个请求 URL 都过白名单（payload/变量可能改写 URL，故逐条校验，不能只在入口校验一次）；
//   - 单次最多 batchMaxPayloads 条请求，超出直接拒绝（避免误伤目标 / 刷爆日志）；
//   - **不跟随重定向**（批量探测里 302 多为噪声，直接把状态码回传更有信息量）；
//   - 支持 delay_ms 间隔，默认为 0（由调用方按需放慢）。
// ============================================================================

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
)

// batchRequestTool batch_request 工具定义（注册进 buildToolRegistry）
func batchRequestTool() *Tool {
	return &Tool{
		Name:        "batch_request",
		Description: batchRequestToolDescription(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"raw_request":        map[string]any{"type": "string", "description": "基准请求原始报文（burp 风格，建议在要测处写 {{PAYLOAD}} 或 {$变量名}）"},
				"url":                map[string]any{"type": "string", "description": "没有原始报文时的基准 URL（可含 {$变量名}）"},
				"method":             map[string]any{"type": "string", "description": "基准请求方法（默认 GET）"},
				"headers":            map[string]any{"type": "string", "description": "基准请求头，每行 Name: value（可含 {$变量名}）"},
				"body":               map[string]any{"type": "string", "description": "基准请求体（可含 {$变量名}）"},
				"scheme":             map[string]any{"type": "string", "description": "raw_request 无绝对 URL 且需 https 时显式指定 http/https"},
				"payloads":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "模式 A：要逐个替换并发送的 payload 列表（≤200 条）"},
				"replace_pattern":    map[string]any{"type": "string", "description": "模式 A：被替换的文本/正则（省略则要求模板里有 {{PAYLOAD}}/FUZZ）"},
				"replace_mode":       map[string]any{"type": "string", "description": "模式 A：text（默认）/ regex"},
				"replace_in":         map[string]any{"type": "string", "description": "模式 A：all（默认）/ url / body / headers"},
				"variables":          map[string]any{"type": "object", "description": "模式 B：变量名 → 取值数组，与模板里的 {$变量名} 对应"},
				"combine":            map[string]any{"type": "string", "description": "模式 B：zip（默认，一对一）/ cross（交叉组合）"},
				"match_patterns":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "命中关键字/正则（任一命中即回传该条）"},
				"match_mode":         map[string]any{"type": "string", "description": "text（默认）/ regex"},
				"match_pattern":      map[string]any{"type": "string", "description": "单个关键字的简写（等价于 match_patterns 只填一项）"},
				"time_threshold_ms":  map[string]any{"type": "integer", "description": "响应耗时 ≥ 该值(ms) 即算命中（时间盲注；与 delay_ms 间隔无关）"},
				"delay_threshold_ms": map[string]any{"type": "integer", "description": "time_threshold_ms 的别名"},
				"include_all":        map[string]any{"type": "boolean", "description": "true=未命中的响应也回传（最多 20 条），便于自行比对"},
				"delay_ms":           map[string]any{"type": "integer", "description": "每条之间的间隔毫秒（默认 0，上限 2000）"},
				"timeout_seconds":    map[string]any{"type": "integer", "description": "单请求超时秒数（默认 15，上限 60）"},
				"stop_on_match":      map[string]any{"type": "boolean", "description": "true=首条命中即停"},
				"response_bytes":     map[string]any{"type": "integer", "description": "命中条目回传的响应体截断字节（默认 4096）"},
			},
			// 不写 required：模式 A 要 payloads、模式 B 要 variables，判定条件要 match_patterns 或
			// time_threshold_ms —— 都是「二选一」关系，JSON Schema 的 required 表达不了，
			// 放在 executeBatchRequest 里逐条校验并给出**指明缺什么**的中文原因（比裸 schema 报错有用）。
			"required": []string{},
		},
		Danger:  false,
		Execute: executeBatchRequest,
	}
}

// batchRequestToolDescription 工具描述（单独抽函数：内容长且含示例，便于测试断言关键词）
func batchRequestToolDescription() string {
	return "**批量请求**：一次发多条请求——把「payload」或「变量取值」套进基准请求模板后逐条真实发送，" +
		"再按**关键字**或**响应耗时**判定命中；**只把命中的那几条**连「实际发出的请求原文」与「实际返回的响应」一起回传。\n" +
		"用于一次测多种 payload / 多组参数取值的场景（注入/穿越/越权/命令注入/文件读取/时间盲注等），" +
		"避免一条 payload 一次对话地来回试。\n" +
		"【何时用】同一请求要试 ≥3 个 payload、或要把固定请求包里的几个位置换不同取值批量跑时**优先用本工具**；" +
		"只发一条请求看响应，用 http_request 更合适。\n" +
		"【基准模板】二选一：\n" +
		"  - raw_request：burp 风格原始报文（请求行+协议头+空行+Body）。**推荐**；\n" +
		"  - url / method / headers / body：没有原始报文时用这几个拼基准请求。\n" +
		"【两种替换模式，二选一】\n" +
		"  A) 单个占位标记 + payloads（简单枚举）：模板里写 `{{PAYLOAD}}`，或用 replace_pattern 指定替换目标；\n" +
		"     - replace_pattern：被替换的文本（默认）或正则；省略时要求模板里有 `{{PAYLOAD}}`/`FUZZ` 占位标记；\n" +
		"     - replace_mode：text（默认）/ regex（正则模式下可用 $1 引用分组）；\n" +
		"     - replace_in：all（默认，URL/协议头/Body 全覆盖）/ url / body / headers。\n" +
		"  B) 多变量模板 + variables（**推荐**——请求包固定、只有几个位置变化时用它）：\n" +
		"     模板里用 `{$变量名}` 占位，URL / 协议头 / 请求体**任意位置都支持**，例如\n" +
		"     `GET /index.php?id={$id}&user={$user} HTTP/1.1` + 头部 `X-Token: {$tok}` + Body `{\"pwd\":\"{$pwd}\"}`；\n" +
		"     - variables：对象，变量名 → 取值数组，如 `{\"user\":[\"admin\",\"root\"],\"pwd\":[\"123\",\"456\"]}`；\n" +
		"     - combine：**配对方式**——`zip`（默认，一对一：user=admin 配 pwd=123、root 配 456）/\n" +
		"       `cross`（交叉：admin×123、admin×456、root×123、root×456）；\n" +
		"     - zip 要求各变量取值个数相同；cross 的请求数 = 各变量取值个数之积；两者合计上限 200 条。\n" +
		"【判定命中（两类判据，可单用也可同时用；命中即回传该条的请求与响应）】\n" +
		"  - match_patterns：字符串数组，**任一命中即算命中**——比如你预计「报错型注入会回显 SQL 语法错误」\n" +
		"    就把这类关键字填进来（`[\"SQL syntax\",\"mysql_fetch\",\"ORA-\"]`）；match_mode：text（默认）/ regex。\n" +
		"    匹配对象是**完整响应原文**（状态行+协议头+响应体，忽略大小写）。\n" +
		"  - time_threshold_ms：**响应耗时阈值**（时间盲注用）——响应耗时 ≥ 该值即算命中。\n" +
		"    建议先用 http_request 取一次正常响应的耗时作基线，再取**明显大于基线**的值\n" +
		"    （如基线 200ms → 设 3000~5000，别用 500 这种贴边值，避免网络抖动误判）。\n" +
		"    填了 time_threshold_ms 时 match_patterns 可以不填；**两者都不填会被拒绝**（否则等于回传全部响应）。\n" +
		"  - include_all：true=除命中外**把未命中的响应也一并回传**（最多 20 条），便于你自己比对判定；默认 false 只回传命中。\n" +
		"【安全与节流】每条请求都过目标白名单（变量/payload 改写 URL 也会逐条校验）；**不跟随重定向**" +
		"（302 多为噪声，状态码直接回传更有信息量）；\n" +
		"  - delay_ms：每条之间的**间隔**毫秒（默认 0，上限 2000；对生产目标建议 100~300）——\n" +
		"    注意它是「发慢点」的节流参数，**不是**判定阈值，别和 time_threshold_ms 混了；\n" +
		"  - timeout_seconds：单请求超时（默认 15，上限 60）——时间盲注要把它设得**大于**阈值\n" +
		"    （如阈值 5000 时超时至少给 10），否则慢响应会先被超时掐断、永远等不到阈值；\n" +
		"  - response_bytes：命中条目回传的响应体截断字节（默认 4096）；\n" +
		"  - stop_on_match：true=第一条命中就停（只关心「能不能」的场景更省请求）。\n" +
		"【返回】统计（共几条/实际发送/命中/请求失败/跳过/耗时）+ 每条命中：**命中原因**（命中关键字 或\n" +
		"响应耗时超过阈值）+ **实际发出的请求原文** + **实际返回的响应**（截断）。未命中的只计数（除非 include_all）。\n" +
		"命中只说明该取值引起了响应差异或耗时异常，**是否成立由你判定**；需要完整报文再用 http_request 单条复现，确认后 report_vuln 上报。\n\n" +
		"【调用示例】\n" +
		"  1) 多变量一对一（zip，推荐）：`{\"url\":\"http://target.com/login\",\"method\":\"POST\"," +
		"\"body\":\"user={$u}&pass={$p}\",\"variables\":{\"u\":[\"admin\",\"root\"],\"p\":[\"123\",\"456\"]}," +
		"\"combine\":\"zip\",\"match_patterns\":[\"登录成功\",\"dashboard\"]}`\n" +
		"  2) 多变量交叉（cross）：把上例 `combine` 改成 `\"cross\"` 即得 4 组（admin×123、admin×456、root×123、root×456）；\n" +
		"  3) SQLi 报错型（模式 A）：`{\"raw_request\":\"GET /item.php?id={{PAYLOAD}} HTTP/1.1\\nHost: target.com\\n\"," +
		"\"payloads\":[\"'\",\"1'\",\"1\\\"\",\"')-- -\"],\"match_patterns\":[\"SQL syntax\",\"mysql_fetch\",\"ORA-\"],\"delay_ms\":100}`\n" +
		"  4) 时间盲注（耗时判据）：`{\"url\":\"http://target.com/api?id={$id}\"," +
		"\"variables\":{\"id\":[\"1' AND SLEEP(5)-- -\",\"1\"]},\"time_threshold_ms\":3000," +
		"\"timeout_seconds\":15,\"include_all\":true}`\n" +
		"  5) 路径穿越（正则替换 + 正则匹配）：`{\"url\":\"http://t.com/download?file=test.txt\"," +
		"\"replace_pattern\":\"file=[^&]*\",\"replace_mode\":\"regex\",\"payloads\":[\"file=../../../../etc/passwd\"]," +
		"\"match_patterns\":[\"root:x:0:0:\"],\"match_mode\":\"regex\"}`"
}

const (
	batchMaxPayloads      = 200             // 单次最多请求条数（硬上限，超出拒绝）
	batchDefaultTimeout   = 15              // 单请求超时（秒）
	batchMaxTimeout       = 60              // 单请求超时上限（秒）
	batchDefaultRespBytes = 4096            // 命中条目回传的响应体截断字节数
	batchMaxShown         = 8               // 最多回传几条命中明细（其余只计数）
	batchIncludeAllMax    = 20              // include_all 时最多展开几条未命中响应（防上下文膨胀）
	batchMaxDelayMs       = 2000            // delay_ms 上限
	batchMaxRespRead      = 8 * 1024 * 1024 // 允许读取的最大响应体积
	batchVarMaxDescLen    = 240             // 变量清单回显的最大字符数
)

// batchTemplate 基准请求模板
type batchTemplate struct {
	Method  string
	URL     string
	Headers string // 多行 "Name: value"
	Body    string
	// Raw 原始报文模板（burp 风格）。**不用于发送**：实际发送靠 URL/Method/Headers/Body，
	// 回传给模型的"实际发出的请求原文"由这些**最终字段**重建，保证回显与实际一致。
	Raw string
}

// batchMatchRule 响应判定规则
//
// 两类判据（任一成立即算命中）：Patterns（关键字/正则命中响应原文）与 ThresholdMs（响应耗时阈值）。
// 二者可单用也可同时用；都不给会在 parseBatchMatchRule 里被拒绝。
type batchMatchRule struct {
	Mode        string // text / regex
	Patterns    []string
	ThresholdMs int // 响应耗时 ≥ 该值(毫秒) 也算命中（时间盲注；0=不使用该判据）
}

// hitEnabled 是否配置了至少一类判据
func (r batchMatchRule) hitEnabled() bool {
	return len(r.Patterns) > 0 || r.ThresholdMs > 0
}

// batchVarSpec 变量模板模式：一个变量及其候选取值
type batchVarSpec struct {
	Name   string
	Values []string
}

// batchJob 一条待发请求（payload 模式填 Payload；变量模式填 Vars）
type batchJob struct {
	Label   string            // 展示标签（payload 原文 / "user=admin, pwd=123"）
	Payload string            // 模式 A：本次要替换进去的值
	Vars    map[string]string // 模式 B：变量名 → 本次取值
}

// batchApplyPlan 替换计划：决定每个 batchJob 如何套进基准模板
type batchApplyPlan struct {
	Kind      string // payload / variable
	Pattern   string // 模式 A：被替换文本或正则源码
	Mode      string // 模式 A：text / regex
	Re        *regexp.Regexp
	ReplaceIn string // 模式 A：all / url / body / headers
	VarSpecs  []batchVarSpec
	Combine   string // 模式 B：zip / cross
	Jobs      []batchJob
}

// build 把单个 job 套进模板，返回"实际要发出的请求"
func (p batchApplyPlan) build(tpl batchTemplate, job batchJob) (batchTemplate, error) {
	if p.Kind == "variable" {
		return applyBatchVars(tpl, job.Vars), nil
	}
	return applyBatchPayload(tpl, job.Payload, p.Pattern, p.Mode, p.Re, p.ReplaceIn)
}

// batchHitView 命中明细
type batchHitView struct {
	Label    string // payload 原文 / 变量组合
	Request  string // 实际发出的请求原文
	Reason   string // 命中原因（关键字 / 耗时）
	Keywords []string
	Status   int
	Elapsed  int64
	Headers  string
	Body     string
	BodyLen  int
}

// batchRunResult 一次批量执行的全部结果（字段较多，用结构体避免超长参数列表）
type batchRunResult struct {
	Plan      batchApplyPlan
	Rule      batchMatchRule
	Template  batchTemplate
	Hits      []batchHitView
	Others    []batchHitView // include_all 时的未命中响应
	Sent      int
	Failed    int
	Skipped   int
	Elapsed   time.Duration
	Cancelled bool
}

// executeBatchRequest batch_request 工具执行
func executeBatchRequest(ctx context.Context, args map[string]any, s *Session) ToolResult {
	tpl, err := parseBatchTemplate(args, s)
	if err != nil {
		return batchErr(err)
	}
	plan, err := buildBatchPlan(args, tpl)
	if err != nil {
		return batchErr(err)
	}
	matchRule, err := parseBatchMatchRule(args)
	if err != nil {
		return batchErr(err)
	}

	timeout := argsGetInt(args, "timeout_seconds", batchDefaultTimeout)
	if timeout <= 0 || timeout > batchMaxTimeout {
		timeout = batchDefaultTimeout
	}
	delayMs := argsGetInt(args, "delay_ms", 0)
	if delayMs < 0 {
		delayMs = 0
	}
	if delayMs > batchMaxDelayMs {
		delayMs = batchMaxDelayMs
	}
	stopOnMatch := argsGetBool(args, "stop_on_match", false)
	includeAll := argsGetBool(args, "include_all", false)
	respBytes := argsGetInt(args, "response_bytes", batchDefaultRespBytes)
	if respBytes < 512 {
		respBytes = batchDefaultRespBytes
	}
	if respBytes > 65536 {
		respBytes = 65536
	}

	start := time.Now()
	res := batchRunResult{Plan: plan, Rule: matchRule, Template: tpl}

	// AI 请求 Hook（2026-09-20 补）：`batch_request` 是 payload 枚举工具，会**逐条真实发送**请求，
	// 正属于用户要求"只要是这个任务发起的请求都支持 hook"的范围。报文在这里就是原生的
	// （req.rawText() + 响应），不经过任何文本解析。
	// 规则未命中该工具时 hookOn=false：下面各分支零开销（一次 map 查询放在循环外）。
	hookOn := AiHookEnabled("batch_request")
	hookN := 0
	hookTruncated := false

	for _, job := range plan.Jobs {
		if ctx != nil {
			select {
			case <-ctx.Done():
				// 任务被取消：把手上的结果返回（比直接丢弃有用）
				res.Cancelled = true
				res.Elapsed = time.Since(start)
				return batchResultOutput(res)
			default:
			}
		}

		req, rerr := plan.build(tpl, job)
		if rerr != nil {
			res.Skipped++
			continue
		}
		// 逐条白名单校验（payload/变量可能改写 URL，故每条都要校验，不能只在入口校验一次）
		if err := CheckURLAllowed(req.URL, s.Task.TargetScope); err != nil {
			res.Skipped++
			continue
		}

		t0 := time.Now()
		// 任务级页面编码（2026-10-11）：出站按目标站点编码（恒等时逐字节原样）
		release := s.egressAcquire(req.URL) // R8：出站节流（默认 off，零改动）
		err, resp := T.HttpUrl(httpToolEncodeSemicolons(req.URL), req.Method, s.encodeRequestBody(req.Body), s.Task.TaskCookies, req.Headers,
			false, s.Task.TaskProxy, timeout, batchMaxRespRead, true)
		if release != nil {
			release()
		}
		if resp != nil {
			s.egressObserve(req.URL, resp.StatusCode, resp.Headers)
		}
		elapsed := time.Since(t0).Milliseconds()
		res.Sent++
		if err != nil || resp == nil {
			res.Failed++
			// 失败的请求也是"发出去的请求"：记一条（响应侧写明未取得响应，绝不伪造状态行）
			if hookOn && hookN < aiHookMaxPerCall {
				hookN++
				s.captureAiHook("batch_request", []byte(req.rawText()), aiHookNoResponseNote(err), aiHookMeta{
					Method: req.Method, URL: req.URL, DurationMs: elapsed,
				})
			}
			batchSleep(delayMs)
			continue
		}

		// 捕获成功的这一条：响应报文用与 POC 链路同款组装（保证"Hook 里看到的"与"POC 报文"同形）
		if hookOn {
			if hookN < aiHookMaxPerCall {
				hookN++
				s.captureAiHook("batch_request", []byte(req.rawText()), []byte(buildPocResponseText(resp)), aiHookMeta{
					Method: req.Method, URL: req.URL, StatusCode: resp.StatusCode, DurationMs: elapsed,
				})
			} else if !hookTruncated {
				hookTruncated = true
				conf.LogWarn(conf.LogOption{LangKey: "ai.aiHook-06"}, "", hookN)
			}
		}

		// 判定：① 在完整响应原文（状态行 + 协议头 + 响应体）里找关键字；② 看响应耗时是否越过阈值
		// 任务级页面编码（2026-10-11）：匹配前把响应体解码成 UTF-8，否则 GBK 站点的中文关键字
		// 永远匹配不上；解码后响应文本是合法 UTF-8，也顺带消掉了 matchBatchResponse 头注释里
		// 记录的"非法 UTF-8 + ToLower → 切片越界 panic"那条路径。
		keywords := matchBatchResponse(batchRawResponseTextWith(resp, s.taskCharset()), matchRule)
		slow := matchRule.ThresholdMs > 0 && elapsed >= int64(matchRule.ThresholdMs)
		view := batchHitView{
			Label: job.Label, Request: req.rawText(), Keywords: keywords,
			Status: resp.StatusCode, Elapsed: elapsed,
			Headers: batchHeaderText(resp), Body: truncateUTF8(s.decodedBody(resp), respBytes),
			BodyLen: len(resp.Body),
		}
		view.Reason = batchHitReason(keywords, elapsed, matchRule.ThresholdMs)

		if len(keywords) > 0 || slow {
			res.Hits = append(res.Hits, view)
			// 命中才记录 HTTP 交互快照（供报告重放）——批量全记会让报告膨胀
			if len(res.Hits) <= batchMaxShown {
				s.recordHttpExchange(conf.AiHttpExchange{
					Method: req.Method, URL: req.URL, Host: requestHost(req.URL),
					HeadersText: req.Headers, Body: req.Body,
					StatusCode: resp.StatusCode, TimeMs: elapsed,
				})
			}
			if stopOnMatch {
				res.Elapsed = time.Since(start)
				return batchResultOutput(res)
			}
		} else if includeAll {
			res.Others = append(res.Others, view)
		}
		batchSleep(delayMs)
	}

	// 批量捕获只在**每次调用**留一条 INFO 汇总（逐条用 Debug，见 aiHook.go 的说明）：
	// 200 条 INFO 会把日志刷屏，而"这次批量有没有被 Hook 到、捕了多少条"一句话就够。
	if hookOn && hookN > 0 {
		conf.LogInfo(conf.LogOption{LangKey: "ai.aiHook-07"}, "", hookN, res.Sent)
	}

	res.Elapsed = time.Since(start)
	return batchResultOutput(res)
}

// batchErr 统一的"入参/模板错误"回包（前缀文案走语言键，细节用 err 的文本）
func batchErr(err error) ToolResult {
	return ToolResult{Success: false, Output: fmt.Sprintf(
		conf.LangStr("ai.tool_batch-39", "错误: %s"), err.Error())}
}

// batchErrf 组装带语言键的入参错误。
//
// 为什么不用 `fmt.Errorf(conf.LangStr(key, "…"))`：语言包文案是**运行期取值**，
// vet 的 printf 检查会判成 "non-constant format string"（`go vet ./...` 直接报错），
// 且文案里混入 `%` 时会被当格式符解析。这里统一 errors.New + Sprintf，
// 判据仍是"文案只写一次、中英各一份"。
func batchErrf(key, def string, args ...any) error {
	return errors.New(fmt.Sprintf(conf.LangStr(key, def), args...))
}

// batchSleep 每条之间的节流间隔（delayMs<=0 不睡）
func batchSleep(delayMs int) {
	if delayMs > 0 {
		time.Sleep(time.Duration(delayMs) * time.Millisecond)
	}
}

// buildBatchPlan 生成替换计划：给了 variables 走多变量模式，否则走 payload 枚举模式。
//
// 两种模式互斥（同时给 variables 与 payloads 时以 variables 为准，并把这一点写进计划回显，
// 避免模型以为两套都生效了）。
func buildBatchPlan(args map[string]any, tpl batchTemplate) (batchApplyPlan, error) {
	if varsArg, ok := args["variables"]; ok && varsArg != nil {
		if vars, err := batchVariablesArg(varsArg); err == nil && len(vars) > 0 {
			return buildVariablePlan(args, tpl, vars)
		} else if err != nil {
			return batchApplyPlan{}, err
		}
		// variables 给了但是空对象 → 落到 payload 模式，由下面的校验给出准确原因
	}

	payloads := argsGetStringList(args, "payloads")
	if len(payloads) == 0 {
		return batchApplyPlan{}, batchErrf("ai.tool_batch-34",
			"需要 payloads（枚举替换值）或 variables（变量模板取值）至少给一个")
	}
	if len(payloads) > batchMaxPayloads {
		return batchApplyPlan{}, batchErrf("ai.tool_batch-18",
			"payloads 过多（%d 条，单次上限 %d 条）——请分批调用，或先用更少的 payload 缩小范围",
			len(payloads), batchMaxPayloads)
	}

	// 替换规则：显式 replace_pattern 优先；否则要求模板里带 {{PAYLOAD}} / FUZZ 这类标记
	pattern := strings.TrimSpace(argsGetString(args, "replace_pattern"))
	mode := strings.ToLower(strings.TrimSpace(argsGetString(args, "replace_mode")))
	if mode == "" {
		mode = "text"
	}
	if mode != "text" && mode != "regex" {
		return batchApplyPlan{}, batchErrf("ai.tool_batch-19",
			"replace_mode 只能是 text 或 regex")
	}
	if pattern == "" {
		pattern = detectPlaceholder(tpl)
		if pattern == "" {
			// 模板里用了 {$名} 却走了 payload 模式：给出**指名道姓**的修法，
			// 否则模型只会看到"没有占位标记"，反复换 payload 而想不到改用 variables。
			if names := detectTemplateVars(tpl); len(names) > 0 {
				return batchApplyPlan{}, batchErrf("ai.tool_batch-33",
					"模板里有变量 %s，请改用 variables 参数提供取值", strings.Join(names, ", "))
			}
			return batchApplyPlan{}, batchErrf("ai.tool_batch-20",
				"未指定 replace_pattern，且基准请求里没有 {{PAYLOAD}}/FUZZ 占位标记——"+
					"请在模板里放占位标记（如 {{PAYLOAD}}），或用 replace_pattern 指定要被替换的文本/正则")
		}
	}
	// 预编译正则：批量里每条都编译一次太浪费，且模式写错要在发请求前就报出来
	var re *regexp.Regexp
	if mode == "regex" {
		compiled, cerr := regexp.Compile(pattern)
		if cerr != nil {
			return batchApplyPlan{}, batchErrf("ai.tool_batch-21",
				"replace_pattern 正则编译失败: %s", cerr.Error())
		}
		re = compiled
	}

	plan := batchApplyPlan{Kind: "payload", Pattern: pattern, Mode: mode, Re: re,
		ReplaceIn: batchReplaceIn(args)}
	// 非法 replace_in 要在**发请求之前**拒绝（否则每条都失败、只看到"跳过 N"而不知原因）
	if plan.ReplaceIn == "__invalid__" {
		return batchApplyPlan{}, batchErrf("ai.tool_batch-22",
			"replace_in 只能是 all/url/body/headers")
	}
	plan.Jobs = batchPayloadJobs(payloads)
	return plan, nil
}

// batchPayloadJobs payload 枚举模式：每条 payload 一个 job
func batchPayloadJobs(payloads []string) []batchJob {
	jobs := make([]batchJob, 0, len(payloads))
	for _, p := range payloads {
		jobs = append(jobs, batchJob{Label: p, Payload: p})
	}
	return jobs
}

// batchReplaceIn 解析模式 A 的替换范围（非法值在此报错，避免每条请求都失败）
func batchReplaceIn(args map[string]any) string {
	v := strings.ToLower(strings.TrimSpace(argsGetString(args, "replace_in")))
	switch v {
	case "", "all":
		return "all"
	case "url", "body", "headers":
		return v
	default:
		return "__invalid__"
	}
}

// batchVariablesArg 解析 variables（变量名 → 取值数组），保持**数组内顺序**。
//
// ⚠️ 不能用 argsGetStringList（它内部会 sort）——取值顺序在 zip（一对一）配对下有语义，
// 排序会把「admin↔123、root↔456」悄悄改成「admin↔123、root↔456」之外的另一组配对。
func batchVariablesArg(v any) (map[string][]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		// 容错：模型有时把对象序列化成字符串传
		if s, isStr := v.(string); isStr && strings.TrimSpace(s) != "" {
			var mm map[string]any
			if err := json.Unmarshal([]byte(s), &mm); err != nil {
				return nil, batchErrf("ai.tool_batch-27",
					`variables 需要是对象（变量名→取值数组），如 {"user":["admin","root"]}`)
			}
			m = mm
		} else {
			return nil, batchErrf("ai.tool_batch-27",
				`variables 需要是对象（变量名→取值数组），如 {"user":["admin","root"]}`)
		}
	}
	out := make(map[string][]string, len(m))
	for name, vals := range m {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		out[name] = toStrList(vals)
	}
	return out, nil
}

// buildVariablePlan 多变量模式：校验变量与模板一一对应，再按 combine 生成组合
func buildVariablePlan(args map[string]any, tpl batchTemplate, vars map[string][]string) (batchApplyPlan, error) {
	names := detectTemplateVars(tpl)
	combine, err := batchCombineMode(args)
	if err != nil {
		return batchApplyPlan{}, err
	}

	// 模板与变量定义必须一一对应：任何一侧多出来都说明 AI 写错了位置或名字，
	// 静默忽略会让"请求发出去了但没替换"变成一次没有意义的扫描。
	specs := make([]batchVarSpec, 0, len(names))
	for _, n := range names {
		vals := vars[n]
		if len(vals) == 0 {
			return batchApplyPlan{}, batchErrf("ai.tool_batch-28",
				"变量 %s 的取值列表为空", n)
		}
		specs = append(specs, batchVarSpec{Name: n, Values: vals})
	}
	if len(specs) == 0 || len(specs) != len(vars) {
		return batchApplyPlan{}, batchErrf("ai.tool_batch-29",
			"变量定义与模板不匹配：模板中的变量=[%s]，variables 提供的=[%s]"+
				"（两边必须一一对应；模板里用 {$变量名} 标出要替换的位置）",
			strings.Join(names, ", "), strings.Join(batchSortedNames(vars), ", "))
	}
	for _, sp := range specs {
		if len(sp.Values) == 0 {
			return batchApplyPlan{}, batchErrf("ai.tool_batch-28",
				"变量 %s 的取值列表为空", sp.Name)
		}
		if combine == "zip" && len(sp.Values) != len(specs[0].Values) {
			return batchApplyPlan{}, batchErrf("ai.tool_batch-31",
				"zip（一对一）要求各变量取值个数一致，当前：%s", describeBatchVarSpecs(specs))
		}
	}

	combos, err := buildBatchCombos(specs, combine, batchMaxPayloads)
	if err != nil {
		return batchApplyPlan{}, err
	}
	jobs := make([]batchJob, 0, len(combos))
	for _, c := range combos {
		jobs = append(jobs, batchJob{Label: batchComboLabel(specs, c), Vars: c})
	}
	return batchApplyPlan{Kind: "variable", VarSpecs: specs, Combine: combine, Jobs: jobs}, nil
}

// batchCombineMode 解析 combine（zip=一对一 / cross=交叉），兼容常见别名
func batchCombineMode(args map[string]any) (string, error) {
	switch strings.ToLower(strings.TrimSpace(argsGetString(args, "combine"))) {
	case "", "zip", "pair", "pairs", "one_to_one", "one-to-one":
		return "zip", nil
	case "cross", "product", "cartesian", "combination", "combo":
		return "cross", nil
	default:
		return "", batchErrf("ai.tool_batch-30",
			"combine 只能是 zip（一对一，默认）或 cross（交叉组合）")
	}
}

// buildBatchCombos 按 combine 生成取值组合（顺序稳定：最后一个变量的取值变化最快）
func buildBatchCombos(specs []batchVarSpec, combine string, limit int) ([]map[string]string, error) {
	if len(specs) == 0 {
		return nil, errors.New(conf.LangStr("ai.tool_batch-34",
			"需要 payloads（枚举替换值）或 variables（变量模板取值）至少给一个"))
	}

	total := 1
	for _, sp := range specs {
		if combine == "zip" {
			total = len(specs[0].Values)
			break
		}
		total *= len(sp.Values)
	}
	if total > limit {
		return nil, batchErrf("ai.tool_batch-32",
			"本次将产生 %d 组请求，超过上限 %d——请减少取值个数或改用 combine=zip", total, limit)
	}

	combos := make([]map[string]string, 0, total)
	if combine == "zip" {
		for i := 0; i < total; i++ {
			c := make(map[string]string, len(specs))
			for _, sp := range specs {
				c[sp.Name] = sp.Values[i]
			}
			combos = append(combos, c)
		}
		return combos, nil
	}

	// cross：按"最后一位变化最快"的进位方式展开（与手写嵌套循环的顺序一致）
	idx := make([]int, len(specs))
	for len(combos) < total {
		c := make(map[string]string, len(specs))
		for i, sp := range specs {
			c[sp.Name] = sp.Values[idx[i]]
		}
		combos = append(combos, c)
		// 进位
		for i := len(specs) - 1; i >= 0; i-- {
			idx[i]++
			if idx[i] < len(specs[i].Values) {
				break
			}
			idx[i] = 0
		}
	}
	return combos, nil
}

// batchVarPattern 模板里的变量占位：`{$名}`（主推）与 `${名}`（容错写法）
var batchVarPattern = regexp.MustCompile(`\{\$([A-Za-z_][A-Za-z0-9_]*)\}|\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// detectTemplateVars 扫描模板里出现的变量名（按首次出现顺序，便于稳定回显与 zip 配对）
func detectTemplateVars(tpl batchTemplate) []string {
	seen := map[string]bool{}
	var out []string
	for _, src := range []string{tpl.URL, tpl.Headers, tpl.Body, tpl.Raw} {
		for _, m := range batchVarPattern.FindAllStringSubmatch(src, -1) {
			name := m[1]
			if name == "" {
				name = m[2]
			}
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// applyBatchVars 变量模式替换：URL / 协议头 / 请求体三处都替换（任意位置都支持 {$名}）
//
// 与 payload 模式一致，替换后 URL 里的空格等字符要编码（否则底层客户端拒收），
// 并用**最终字段**重建 Raw —— 回传的"实际发出的请求"必须与实际发送的一致。
func applyBatchVars(tpl batchTemplate, vars map[string]string) batchTemplate {
	out := tpl
	if len(vars) == 0 {
		return out
	}
	out.URL = encodeURLForSend(batchSubstVars(tpl.URL, vars))
	out.Headers = batchSubstVars(tpl.Headers, vars)
	out.Body = batchSubstVars(tpl.Body, vars)
	out.Raw = requestLineText(out.Method, out.URL, out.Headers, out.Body)
	return out
}

// batchSubstVars 用 ReplaceAllStringFunc 做替换：取值里出现 `$1`、`%s` 这类字符时不会被当成分组引用/格式符
func batchSubstVars(src string, vars map[string]string) string {
	if src == "" || len(vars) == 0 {
		return src
	}
	return batchVarPattern.ReplaceAllStringFunc(src, func(m string) string {
		sub := batchVarPattern.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		name := sub[1]
		if name == "" {
			name = sub[2]
		}
		if v, ok := vars[name]; ok {
			return v
		}
		return m
	})
}

// batchComboLabel 一次组合的展示标签（"user=admin, pwd=123"；过长则截断）
func batchComboLabel(specs []batchVarSpec, combo map[string]string) string {
	parts := make([]string, 0, len(specs))
	for _, sp := range specs {
		parts = append(parts, sp.Name+"="+toStr(combo[sp.Name]))
	}
	return truncateText(strings.Join(parts, ", "), 200)
}

// describeBatchVarSpecs 变量清单的紧凑描述（"user=[admin,root], pwd=[123,456]"），用于回显与报错
func describeBatchVarSpecs(specs []batchVarSpec) string {
	parts := make([]string, 0, len(specs))
	for _, sp := range specs {
		parts = append(parts, sp.Name+"=["+strings.Join(sp.Values, ",")+"]")
	}
	return truncateText(strings.Join(parts, ", "), batchVarMaxDescLen)
}

// batchSortedNames map 的键排序（报错文案要稳定，避免同一问题每次报的变量顺序不同）
func batchSortedNames(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// batchResultOutput 组装回传文本（命中明细 + 统计）
func batchResultOutput(r batchRunResult) ToolResult {
	var sb strings.Builder
	if r.Cancelled {
		sb.WriteString(conf.LangStr("ai.tool_batch-40",
			"⚠ 任务被取消，以下为取消前已完成的部分结果。") + "\n")
	}
	fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-01",
		"批量请求完成：共 %d 条请求，实际发送 %d，命中 %d，请求失败 %d，跳过 %d，耗时 %dms"),
		len(r.Plan.Jobs), r.Sent, len(r.Hits), r.Failed, r.Skipped, r.Elapsed.Milliseconds())

	// 变量模式：把变量取值与配对方式写清楚，便于模型核对"是哪一组触发的"
	if r.Plan.Kind == "variable" {
		fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-08", "\n变量模板：%s；组合方式：%s，共 %d 组请求"),
			describeBatchVarSpecs(r.Plan.VarSpecs), r.Plan.Combine, len(r.Plan.Jobs))
	}

	ruleText := r.Rule.Mode + ":" + strings.Join(r.Rule.Patterns, " | ")
	if r.Rule.ThresholdMs > 0 {
		ruleText += " + " + fmt.Sprintf(conf.LangStr("ai.tool_batch-10", "耗时阈值 %dms"), r.Rule.ThresholdMs)
	}
	fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-02", "\n基准请求：%s %s；判定条件：%s"),
		r.Template.Method, r.Template.URL, ruleText)

	if len(r.Hits) == 0 && len(r.Others) == 0 {
		sb.WriteString(conf.LangStr("ai.tool_batch-13",
			"\n未命中任何判定条件。可考虑：换一组 payload / 增大 time_threshold_ms / 放宽 match_patterns / "+
				"或确认替换点与编码是否正确（如目标对参数做了 URL 编码/二次编码）。"))
		return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody), URL: r.Template.URL}
	}

	shown := r.Hits
	if len(shown) > batchMaxShown {
		shown = shown[:batchMaxShown]
	}
	for i, h := range shown {
		fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-03", "\n=== 命中 %d：%s（HTTP %d，%dms，响应 %d 字节）==="),
			i+1, truncateForLog(h.Label, 200), h.Status, h.Elapsed, h.BodyLen)
		if h.Reason != "" {
			fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-07", "\n命中原因：%s"), truncateForLog(h.Reason, 300))
		}
		sb.WriteString(conf.LangStr("ai.tool_batch-14", "\n--- 实际发出的请求 ---\n"))
		sb.WriteString(h.Request)
		if !strings.HasSuffix(h.Request, "\n") {
			sb.WriteString("\n")
		}
		sb.WriteString(conf.LangStr("ai.tool_batch-15", "--- 实际返回的响应 ---\n"))
		fmt.Fprintf(&sb, "HTTP %d %s\n", h.Status, http.StatusText(h.Status))
		if h.Headers != "" {
			sb.WriteString(h.Headers)
			if !strings.HasSuffix(h.Headers, "\n") {
				sb.WriteString("\n")
			}
		}
		sb.WriteString(h.Body)
		if h.BodyLen > len(h.Body) {
			fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-05", "\n...(响应体已截断，完整 %d 字节)"), h.BodyLen)
		}
		sb.WriteString("\n")
	}
	if len(r.Hits) > len(shown) {
		fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-06",
			"\n（其余 %d 条命中未展开：%s；如需查看请缩小取值范围重跑）"),
			len(r.Hits)-len(shown), truncateForLog(joinBatchLabels(r.Hits[len(shown):]), 300))
	}

	// include_all：把未命中的响应也列出来（便于模型自行比对判定），条数与响应体都有硬上限
	if len(r.Others) > 0 {
		others := r.Others
		if len(others) > batchIncludeAllMax {
			others = others[:batchIncludeAllMax]
		}
		fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-09",
			"\n--- 其余未命中响应（include_all，最多列出 %d 条）---"), len(others))
		for i, h := range others {
			fmt.Fprintf(&sb, conf.LangStr("ai.tool_batch-12", "\n[%d] %s → HTTP %d，%dms，响应体：\n%s"),
				i+1, truncateForLog(h.Label, 120), h.Status, h.Elapsed,
				truncateText(h.Body, 400))
		}
	}

	sb.WriteString(conf.LangStr("ai.tool_batch-16",
		"\n【结论提示】命中说明该取值引起了响应特征差异或耗时异常，**是否成立由你判定**："+
			"需要完整报文可用 http_request 单条复现，确认后 report_vuln 上报。"))
	return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody), URL: r.Template.URL}
}

func joinBatchLabels(hits []batchHitView) string {
	parts := make([]string, 0, len(hits))
	for _, h := range hits {
		parts = append(parts, truncateForLog(h.Label, 60))
	}
	return strings.Join(parts, " , ")
}

// parseBatchTemplate 解析基准请求模板：优先 burp 风格原始报文 raw_request；否则用 url/method/headers/body
func parseBatchTemplate(args map[string]any, s *Session) (batchTemplate, error) {
	if raw := argsGetString(args, "raw_request"); strings.TrimSpace(raw) != "" {
		return parseBurpRawRequest(raw, strings.TrimSpace(argsGetString(args, "scheme")))
	}
	rawURL := strings.TrimSpace(argsGetString(args, "url"))
	if rawURL == "" {
		return batchTemplate{}, batchErrf("ai.tool_batch-35",
			"需要基准请求：raw_request（burp 原始报文）或 url 至少给一个")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "http://" + rawURL
	}
	// 白名单校验注意：模板里可能带 {$变量} / {{PAYLOAD}} 占位，替换后才成最终 URL。
	// 这里对**模板**先校验一次（占位符不影响主机名判定），每条请求替换后还会再逐条校验。
	if err := CheckURLAllowed(stripBatchPlaceholders(rawURL), s.Task.TargetScope); err != nil {
		return batchTemplate{}, err
	}
	method := strings.ToUpper(strings.TrimSpace(argsGetString(args, "method")))
	if method == "" {
		method = http.MethodGet
	}
	headers := strings.TrimSpace(argsGetString(args, "headers"))
	if !strings.Contains(strings.ToLower(headers), "user-agent") {
		headers = strings.TrimSpace(headers + "\nUser-Agent: " + s.taskUserAgent())
	}
	body := unescapeBody(argsGetString(args, "body"))
	return batchTemplate{
		Method: method, URL: rawURL, Headers: headers, Body: body,
		Raw: requestLineText(method, rawURL, headers, body),
	}, nil
}

// stripBatchPlaceholders 去掉占位标记后再做白名单判定。
//
// 为什么需要：`http://t.com/x?a={$id}` 里的 `{$id}` 含 `$`/`{`，若占位符本身被当成主机名的一部分
// （如 `http://{$host}/x`）会让白名单判定失败或误判；把占位符抹成空串后主机名即可正确解析。
func stripBatchPlaceholders(u string) string {
	u = batchVarPattern.ReplaceAllString(u, "")
	for _, m := range []string{"{{PAYLOAD}}", "{{payload}}", "{{FUZZ}}", "§payload§", "FUZZ"} {
		u = strings.ReplaceAll(u, m, "")
	}
	return u
}

// parseBurpRawRequest 解析 burp 风格原始报文（首行请求行 + 协议头 + 空行 + body）
// scheme 未显式给出时：绝对形式 URL 直接取自身 scheme；否则按 Host 端口/协议头推断（默认 http）
func parseBurpRawRequest(raw, scheme string) (batchTemplate, error) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.TrimLeft(text, "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return batchTemplate{}, batchErrf("ai.tool_batch-36", "raw_request 为空")
	}
	parts := strings.Fields(strings.TrimSpace(lines[0]))
	if len(parts) < 2 {
		return batchTemplate{}, batchErrf("ai.tool_batch-37",
			"raw_request 首行不是合法请求行（应形如 GET /path HTTP/1.1）")
	}
	method := strings.ToUpper(parts[0])
	target := parts[1]

	// 协议头与 body 以**第一个空行**为界
	var headerLines []string
	bodyStart := len(lines)
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			bodyStart = i + 1
			break
		}
		headerLines = append(headerLines, strings.TrimRight(lines[i], "\r"))
	}
	body := ""
	if bodyStart < len(lines) {
		body = strings.Join(lines[bodyStart:], "\n")
	}

	host := ""
	for _, h := range headerLines {
		if i := strings.Index(h, ":"); i > 0 {
			if strings.EqualFold(strings.TrimSpace(h[:i]), "Host") {
				host = strings.TrimSpace(h[i+1:])
			}
		}
	}

	var fullURL string
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		fullURL = target
	} else {
		if host == "" {
			return batchTemplate{}, batchErrf("ai.tool_batch-38",
				"raw_request 缺少 Host 头，无法确定目标主机（也可改用 url 参数）")
		}
		sc := strings.ToLower(strings.TrimSpace(scheme))
		if sc != "http" && sc != "https" {
			sc = "http"
			if strings.HasSuffix(host, ":443") {
				sc = "https"
			}
			// 常见反代标记（burp 报文里常见）：优先用它们判定 https
			for _, h := range headerLines {
				lower := strings.ToLower(h)
				if strings.HasPrefix(lower, "x-forwarded-proto:") && strings.Contains(lower, "https") {
					sc = "https"
				}
			}
		}
		fullURL = sc + "://" + host + target
	}

	headers := strings.Join(headerLines, "\n")
	if !strings.Contains(strings.ToLower(headers), "user-agent") {
		headers = strings.TrimSpace(headers + "\nUser-Agent: " + defaultUserAgent())
	}
	return batchTemplate{
		Method: method, URL: fullURL, Headers: headers, Body: body,
		Raw: plainRawText(lines[0], headerLines, body),
	}, nil
}

// plainRawText 还原 burp 风格原文（保留原始请求行，便于把"替换后的原文"当作实际请求回传）
func plainRawText(requestLine string, headerLines []string, body string) string {
	var sb strings.Builder
	sb.WriteString(requestLine + "\n")
	for _, h := range headerLines {
		sb.WriteString(h + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString(body)
	return sb.String()
}

// requestLineText 由字段拼出 burp 风格原文（无 raw_request 时用；替换后重建"实际发出的请求"也用它）
func requestLineText(method, fullURL, headers, body string) string {
	u, err := url.Parse(fullURL)
	path := "/"
	if err == nil && u.Path != "" {
		path = u.Path
		if u.RawQuery != "" {
			path += "?" + u.RawQuery
		}
	}
	host := ""
	if err == nil {
		host = u.Host
	}
	var sb strings.Builder
	sb.WriteString(method + " " + path + " HTTP/1.1\n")
	if host != "" && !strings.Contains(strings.ToLower(headers), "\nhost:") && !strings.HasPrefix(strings.ToLower(headers), "host:") {
		sb.WriteString("Host: " + host + "\n")
	}
	sb.WriteString(headers + "\n\n")
	sb.WriteString(body)
	return sb.String()
}

// detectPlaceholder 模板里自带的占位标记（AI 忘传 replace_pattern 时兜底）
func detectPlaceholder(tpl batchTemplate) string {
	for _, m := range []string{"{{PAYLOAD}}", "{{payload}}", "{{FUZZ}}", "FUZZ", "§payload§"} {
		if strings.Contains(tpl.Raw, m) || strings.Contains(tpl.URL, m) || strings.Contains(tpl.Headers, m) || strings.Contains(tpl.Body, m) {
			return m
		}
	}
	return ""
}

// applyBatchPayload 把 payload 替换进模板，返回"实际要发出的请求"
//   - mode=regex 用预编译正则 re 替换（$1 等分组引用可用）；
//   - replaceIn 限定替换范围：all（默认，整段原文）/ url / body / headers。
func applyBatchPayload(tpl batchTemplate, payload, pattern, mode string, re *regexp.Regexp, replaceIn string) (batchTemplate, error) {
	if replaceIn == "__invalid__" {
		return tpl, batchErrf("ai.tool_batch-22",
			"replace_in 只能是 all/url/body/headers")
	}
	replace := func(src string) string {
		if mode == "regex" {
			return re.ReplaceAllString(src, payload)
		}
		return strings.ReplaceAll(src, pattern, payload)
	}

	out := tpl
	switch replaceIn {
	case "url":
		out.URL = encodeURLForSend(replace(tpl.URL))
	case "body":
		out.Body = replace(tpl.Body)
	case "headers":
		out.Headers = replace(tpl.Headers)
	case "all", "":
		// 整段替换：URL / 协议头 / body 三处都替换（最贴近"替换基准请求包"的直觉）。
		// 刻意**不**用"替换后重新解析整段原文"的做法：payload 里带空格/换行时（如 `1'-- -`），
		// 请求行会被拆成多余字段而丢字符（实测踩到）；该 payload 在 body 里完全合法。
		out.URL = replace(tpl.URL)
		out.Headers = replace(tpl.Headers)
		out.Body = replace(tpl.Body)
		out.URL = encodeURLForSend(out.URL)
	default:
		return tpl, batchErrf("ai.tool_batch-22",
			"replace_in 只能是 all/url/body/headers")
	}
	if out.URL == "" {
		return tpl, batchErrf("ai.tool_batch-23", "替换后 URL 为空")
	}
	// Raw **始终**按最终字段重建：Raw 不参与发送，回传给模型的"实际发出的请求"必须与实际一致。
	// （旧实现只在 replace_in=all 时重建，body/headers 模式下回显的是**未替换**的旧原文——
	//  模型据此复现会对不上，是最难自查的一类错。）
	out.Raw = requestLineText(out.Method, out.URL, out.Headers, out.Body)
	return out, nil
}

// encodeURLForSend 把 URL 里会破坏请求（或被底层客户端当语法处理）的字符编码后再发送。
//
// 为什么必须做：
//   - **空格**：Go 的 http.NewRequest 会直接拒绝含空格的 URL，整条 payload 会被当成"请求失败"；
//   - **`#`**：会被当作 fragment 截断——而 `#` 是 SQL 注入里最常见的注释符，
//     不编码就会出现"发出去的 payload 与回传的请求不一致"的静默错发（比报错更危险）。
//
// 其余字符保持原样（`'`/`"`/`<` 等原样透传，与手工用 burp 发包一致）。
func encodeURLForSend(u string) string {
	return strings.NewReplacer(
		" ", "%20",
		"#", "%23",
		"\r", "%0D",
		"\n", "%0A",
		"\t", "%09",
	).Replace(u)
}

// rawText 实际发出的请求原文（回传给模型的就是它：即"基准模版替换后的请求包"）
func (t batchTemplate) rawText() string {
	if t.Raw != "" {
		return t.Raw
	}
	return requestLineText(t.Method, t.URL, t.Headers, t.Body)
}

// parseBatchMatchRule 解析判定规则：match_patterns（关键字/正则）与 time_threshold_ms（耗时阈值）
// 至少给一个；兼容单值写法 match_pattern 与别名 delay_threshold_ms。
func parseBatchMatchRule(args map[string]any) (batchMatchRule, error) {
	patterns := argsGetStringList(args, "match_patterns")
	if len(patterns) == 0 {
		if one := strings.TrimSpace(argsGetString(args, "match_pattern")); one != "" {
			patterns = []string{one}
		}
	}
	threshold := batchTimeThresholdMs(args)
	if len(patterns) == 0 && threshold <= 0 {
		return batchMatchRule{}, batchErrf("ai.tool_batch-24",
			"需要 match_patterns（判定关键字/正则）或 time_threshold_ms（响应耗时阈值）至少给一个；"+
				"如确实想看全部响应，请改用 http_request 逐条请求（或本工具的 include_all）")
	}
	mode := strings.ToLower(strings.TrimSpace(argsGetString(args, "match_mode")))
	if mode == "" {
		mode = "text"
	}
	if mode != "text" && mode != "regex" {
		return batchMatchRule{}, batchErrf("ai.tool_batch-25",
			"match_mode 只能是 text 或 regex")
	}
	if mode == "regex" {
		for _, p := range patterns {
			if _, err := regexp.Compile(p); err != nil {
				return batchMatchRule{}, batchErrf("ai.tool_batch-26",
					"match_patterns 正则编译失败(%s): %v", p, err)
			}
		}
	}
	return batchMatchRule{Mode: mode, Patterns: patterns, ThresholdMs: threshold}, nil
}

// batchTimeThresholdMs 响应耗时阈值（毫秒）；time_threshold_ms 为主名，delay_threshold_ms 为别名
func batchTimeThresholdMs(args map[string]any) int {
	v := argsGetInt(args, "time_threshold_ms", 0)
	if v <= 0 {
		v = argsGetInt(args, "delay_threshold_ms", 0)
	}
	if v < 0 {
		v = 0
	}
	return v
}

// batchHitReason 命中原因的可读描述（关键字判据 / 耗时判据，可能同时成立）
func batchHitReason(keywords []string, elapsed int64, thresholdMs int) string {
	var parts []string
	if len(keywords) > 0 {
		parts = append(parts, fmt.Sprintf(conf.LangStr("ai.tool_batch-04", "命中关键字：%s"),
			truncateForLog(strings.Join(keywords, " | "), 300)))
	}
	if thresholdMs > 0 && elapsed >= int64(thresholdMs) {
		parts = append(parts, fmt.Sprintf(conf.LangStr("ai.tool_batch-11", "响应耗时 %dms 超过阈值"), elapsed))
	}
	return strings.Join(parts, "；")
}

// matchBatchResponse 在响应原文里找关键字，返回命中的片段（用于回显）。
//
// ⚠️ 大小写不敏感匹配必须用**正则**（`(?i)` + QuoteMeta）而不是 `strings.Index(strings.ToLower(raw), …)`：
// `strings.ToLower` 遇到**非法 UTF-8**（中文 GBK 响应体、二进制、图片字节等）会把每个非法字节替换成
// U+FFFD（3 字节），于是 ToLower 的结果比原文**更长**，用它的下标去切原文就会**切片越界 panic**
// （2026-09-20 用户实测：中文目标上 batch_request 必 panic，输出只有"工具执行异常: panic 已捕获"）。
// 正则的 FindStringIndex 返回的始终是**原串的字节下标**，切出来的位置必然合法。
func matchBatchResponse(raw string, rule batchMatchRule) []string {
	if raw == "" || len(rule.Patterns) == 0 {
		return nil
	}
	var hits []string
	if rule.Mode == "regex" {
		for _, p := range rule.Patterns {
			re, err := regexp.Compile("(?i)" + p)
			if err != nil {
				continue
			}
			if loc := re.FindStringIndex(raw); loc != nil {
				hits = append(hits, batchSafeSlice(raw, loc[0], loc[1]))
			}
		}
		return dedupeNonEmpty(hits)
	}
	for _, p := range rule.Patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(p))
		if err != nil {
			continue
		}
		if loc := re.FindStringIndex(raw); loc != nil {
			hits = append(hits, batchSafeSlice(raw, loc[0], loc[1]))
		}
	}
	return dedupeNonEmpty(hits)
}

// batchSafeSlice 按字节区间安全截取（越界时退回整个原串，绝不 panic）
func batchSafeSlice(s string, from, to int) string {
	if from < 0 {
		from = 0
	}
	if to > len(s) {
		to = len(s)
	}
	if from >= to {
		return ""
	}
	return s[from:to]
}

func dedupeNonEmpty(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// batchRawResponseText 完整响应原文（状态行 + 协议头 + 响应体）：匹配关键字要在协议头里也能命中
//
// 保留旧签名（既有单测依赖它）：等价于"不带任务编码视角"，即恒等 UTF-8。
func batchRawResponseText(resp *T.HttpResponse) string {
	return batchRawResponseTextWith(resp, nil)
}

// batchRawResponseTextWith 同 batchRawResponseText，但响应体按**任务站点编码**解码成 UTF-8 后拼入。
//
// cs 为 nil / 恒等（UTF-8、未登记、Auto 尚未探明）⇒ 与 batchRawResponseText **逐字节一致**，
// 绝大多数站点（UTF-8）行为零变化。
//
// ★ 这里**只解码、不回编码**：本函数的产物是"给人/给匹配看的文本"（关键字查找、命中视图展示），
// 不是要发出去的字节。回编码只在出站路径（`s.encodeRequestBody`）做，两处职责不重叠。
//
// ★ 顺带消掉一条既有 panic 路径：`matchBatchResponse` 头注释记录的
// "非法 UTF-8（GBK 响应体）+ `strings.ToLower` 变长 ⇒ 用其下标切原串切片越界"。
// 解码之后响应体文本是**合法 UTF-8**，ToLower 不再改变长度。
func batchRawResponseTextWith(resp *T.HttpResponse, cs *taskcharset.Set) string {
	if resp == nil {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "HTTP %d %s\n", resp.StatusCode, http.StatusText(resp.StatusCode))
	sb.WriteString(batchHeaderText(resp))
	sb.WriteString("\n")
	if cs == nil || (cs.Passthrough() && !cs.NeedsDetect()) {
		// 恒等（UTF-8 站点 / 未启用 / Auto 已探明）⇒ 与 batchRawResponseText 逐字节一致。
		// ★ 必须配 `NeedsDetect()`：只判 `Passthrough()` 会短路掉 Auto 的探测（见其注释）。
		sb.Write(resp.Body)
	} else {
		sb.WriteString(cs.DecodeDetect(respContentType(resp), resp.Body))
	}
	return sb.String()
}

// batchHeaderText 响应头文本（优先原始报文）
func batchHeaderText(resp *T.HttpResponse) string {
	if resp == nil {
		return ""
	}
	if resp.RawHeaders != "" {
		return resp.RawHeaders
	}
	var sb strings.Builder
	for k, v := range resp.Headers {
		sb.WriteString(k + ": " + strings.Join(v, "; ") + "\n")
	}
	return sb.String()
}

// truncateUTF8 按字节截断并回退到合法 UTF-8 边界
func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := []byte(s)[:maxBytes]
	for len(cut) > 0 && !utf8.Valid(cut) {
		cut = cut[:len(cut)-1]
	}
	return string(cut)
}
