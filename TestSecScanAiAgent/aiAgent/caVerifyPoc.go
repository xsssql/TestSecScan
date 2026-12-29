package aiAgent

// ============================================================================
// caVerifyPoc —— 代码审计发现的「AI 构建 POC + 真实验证 + 报文抓取」（2026-09-13 新增）
// ============================================================================
// 背景：原 caVerify 只做源码级 LLM 判定（confirmed/false_positive），从不发请求，
// 因此发现详情里没有可复现的数据包，验证成功的发现也无法作为漏洞回写扫描结果。
//
// 本文件补上「真实验证」环节（仅对源码判定为 confirmed 的发现执行，控制成本）：
//   1) 让 LLM 依据漏洞上下文与任务目标 URL 产出一个可执行 HTTP POC（url/method/headers/body）；
//   2) 经任务网络配置（代理/Cookie/协议头）+ 目标白名单校验后真实发送一次；
//   3) 抓取原始请求/响应报文；
//   4) 让 LLM 结合响应判定 POC 是否验证成功（PocVerified），结论与报文一并回传控制器。
//
// 安全：POC URL 必须命中任务目标白名单（CheckURLAllowed），越界直接不执行；
//       只发一次、不跟随重定向、响应体截断 8KB；任何失败都记录 PocError，不中断整批验证。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
)

const (
	caPocTimeoutSec = 20
	// caPocMaxResp 喂给 LLM 判定的**响应体截断长度**（提示词用，避免 prompt 过长）。
	// 注意它**不是** HTTP 读取上限——见 caPocMaxReadBytes。
	caPocMaxResp = 8 * 1024
	// caPocMaxReadBytes 单次 POC 请求允许读取的**最大响应体积**（HTTP 层硬上限）。
	//
	// 2026-09-15 根因修复：此前直接把 caPocMaxResp（8KB）当作 T.HttpUrl 的 MaxResponseSize 传入，
	// 而该参数在共享库里的语义是「**超过即报错**」——
	//   limitReader := &io.LimitedReader{R: resp.Body, N: MaxResponseSize + 1}
	//   if limitReader.N <= 0 { return fmt.Errorf("error: response exceeds max size"), nil }
	// 即返回错误且**丢弃响应体**，不是截断。真实网页普遍远大于 8KB
	// （实测目标站首页 27645 字节），于是**每一次 POC 都被判为"请求发送失败"**，
	// 现象即用户看到的「POC 未取得响应：POC 请求发送失败: error: response exceeds max size」，
	// 审计自动验证因此几乎全部"未验证成功"。
	//
	// 正确做法与 http 工具一致（tool_http.go 的 httpToolMaxRespBytes=8MB）：
	// HTTP 层用足够大的读取上限把响应**读回来**，再截断成 caPocMaxResp 交给 LLM 判定。
	caPocMaxReadBytes = 8 * 1024 * 1024
	// caProbeTimeoutSec 目标环境探测的单请求超时（秒）。比 POC 更短：只为取响应头，
	// 拿不到就退化为"无环境提示"，不值得让整批审计等待。
	caProbeTimeoutSec = 10
	// caPocMaxURLs 传给 LLM 的目标候选上限（防 prompt 过长）
	caPocMaxURLs = 20
	// caPocMaxRounds POC 尝试轮数硬上限（防把审计 LLM 调用上限配得过大导致成本失控）
	caPocMaxRounds = 5
	// maxCaCallBudget 单条发现的 LLM 调用次数**内部**上限（2026-09-23）。
	// 注意：这不是"用户配置的 15 次上限"的回归——用户侧 0/负数已经是"不限制"语义，
	// 这里只是 caCallBudget 用一个足够大的数表达 unlimited（避免引入 *int / 额外布尔位）。
	// 真实成本闸门是 AuditPerFindingTurns（硬上限 5 轮 → 11 次调用）与 caPocMaxRounds。
	maxCaCallBudget = 100000
	// caCallBudgetEpsilon isUnlimited 的判定余量（见 isUnlimited）
	caCallBudgetEpsilon = caPocMaxRounds * 2
)

// pocSysPromptFallback 「构建 POC」的系统提示词**兜底常量**（2026-09-16）。
//
// 正常路径下这个提示词由控制器从「AI 渗透代理 → 提示词组配置」的同名组
// （`AI构建POC`）解析后随 CaVerifyTask.PocPrompt 下发，用户可自行编辑。
// 本常量只用于**旧控制器未下发**的情形（灰度/回滚），内容与控制器内置默认一致，
// 保证任何情况下 POC 构造都带着"只读无害 + 载荷匹配平台 + 白名单"这几条硬约束，
// 而不是退化成一句空提示词。
//
// 2026-09-16 协议化：由"HTTP 验证 POC"改为协议中立（http/tcp/udp），并显式点出
// TCP/UDP 下的禁止项（Redis CONFIG SET/SLAVEOF/FLUSHALL 等写操作）——与
// `caPocRaw.go` 的载荷黑名单护栏形成"提示 + 技术"双层约束。
const pocSysPromptFallback = "你是渗透测试专家，负责为代码审计发现构造最小化、无害、可复现的验证 POC。" +
	"先判断目标协议：HTTP(S) 服务用 http POC；Redis/Memcached/MySQL/SMTP/SNMP 等 TCP/UDP 服务用 tcp/udp POC（hex 载荷）。" +
	"优先只读验证（禁止删除/上传/清空数据/改配置/反弹 shell/DoS；SQL 只用 SELECT 类；" +
	"Redis 禁止 CONFIG SET/SLAVEOF/FLUSHALL，Memcached 禁止 flush_all），载荷必须匹配目标平台，" +
	"目标必须在任务白名单内。" +
	"**参数与载荷必须是具体可执行的真实值**（从源码上下文推断出真实参数名与载荷），" +
	"**禁止**使用 `<参数名>`、`<测试值>` 之类占位符——占位符对人工复现毫无价值。" +
	"若该漏洞的利用本身必须写操作（文件上传/写库/改配置等），**照常给出具体请求**并说明危险点：" +
	"系统不会真的发送这类请求，而是标记为「未发送」交人工确认后手动发起。只输出 JSON。"

// pocSysPromptOf 取本次构建 POC 使用的系统提示词：任务携带的（用户配置）优先，否则兜底。
func pocSysPromptOf(vt conf.CaVerifyTask) string {
	if s := strings.TrimSpace(vt.PocPrompt); s != "" {
		return s
	}
	return pocSysPromptFallback
}

// buildPocPrompt 组装"构造 POC"的用户提示词（纯函数，便于单测覆盖 envHint/retryHint 的注入）。
//
// 独立成函数的原因（2026-09-15）：本轮修的两件事（目标平台提示、重试携带上轮结果）都是
// **提示词内容**；此前模板内联在循环里，只能用"源码里有没有这个字符串"来断言——
// 那种检查连"代码被改成死分支"都发现不了。抽成纯函数后可用真实输入断言输出内容。
//
// 2026-09-16 协议化：新增 hostPorts（任务的 host:port 目标池）与输出 schema 的协议字段，
// 使 LLM 能为 Redis/Memcached 等**非 HTTP 服务**构造 tcp/udp POC（此前 schema 里根本没有
// 放 hex 载荷的键，LLM 即便想构造也无处可写）。
func buildPocPrompt(f conf.AiAuditFinding, codeCtx string, targets, hostPorts []string,
	envHint, retryHint, auditContext string) string {
	targetBlock := strings.Join(targets, "\n")
	if len(hostPorts) > 0 {
		targetBlock += "\n\n【任务可用 host:port 目标（非 HTTP 服务用）】\n" + strings.Join(hostPorts, "\n")
	}
	return fmt.Sprintf(
		"【审计发现】规则: %s（%s） 文件: %s 第 %d 行\n命中内容: %s\n\n【源码上下文】\n%s\n\n"+
			"【任务可用目标 URL】\n%s\n%s\n"+
			"请构造一个可在上述目标上真实发送的 POC 来验证该漏洞（如命令注入用无害命令证明回显、SQL 注入用报错/布尔差异、任意文件读取读一个无害系统文件）。\n"+
			"【协议选择】若该漏洞针对的是 **HTTP(S) 服务**（Web 接口/文件/参数），用 protocol=\"http\"，填 url/method/headers/body；\n"+
			"若源码显示目标是 **TCP/UDP 服务**（如 Redis/Memcached/MySQL/SMTP/SNMP 等，或代码中出现 host+port 常量），\n"+
			"用 protocol=\"tcp\" 或 \"udp\"，填 host/port 与 payload（只读探测载荷，如 Redis 用 `PING`、Memcached 用 `stats`）。\n"+
			"注意：**载荷必须匹配目标平台**——路径遍历/文件读取类若目标是 Windows 用 `../Windows/win.ini` 等，Linux 才用 `/etc/passwd`；%s\n"+
			"**参数名与载荷必须是具体可执行的真实值**（从【源码上下文】推断出真实参数名与真实 payload，如 `host=127.0.0.1;id`）："+
			"**禁止**使用 `<参数名>`、`<测试值>` 这类占位符——用户无从知道该填什么，占位符等于没有 POC。\n"+
			"若该漏洞的利用**本身必须写操作**（文件上传/写库/改配置/删除数据等），照常给出**具体**请求并说明危险点："+
			"系统会对这类请求做危险判定并**不发送**（标记「未发送」交人工确认后手动发起），故**不要**因此返回空 url。\n"+
			"只输出 JSON：{\"protocol\":\"http|tcp|udp\",\"url\":\"HTTP 完整 URL（tcp/udp 可写 tcp://host:port）\",\"host\":\"（tcp/udp）\",\"port\":\"（tcp/udp）\",\"method\":\"（http）GET|POST\",\"headers\":\"（http）每行 Name: value（可空）\",\"body\":\"（http）请求体（可空）\",\"payload_hex\":\"（tcp/udp）hex 载荷，如 50494e470d0a\",\"payload_b64\":\"（tcp/udp 备选）base64:…\",\"payload\":\"（tcp/udp 备选）文本，支持 \\\\r\\\\n 转义\",\"success_match\":\"（可选）期望在响应中出现的特征，如 +PONG\",\"reason\":\"为什么这样构造\"}。\n"+
			"注意：优先无害只读验证（读写类会被系统拦下不发送）；仅当**确实无法构造任何可执行 POC** 时，url 才输出空字符串。%s%s",
		f.RuleName, f.CweId, f.File, f.Line, f.MatchText, codeCtx, targetBlock,
		envHint, platformCaution, retryHint, auditCtxHint(auditContext))
}

// caOneLine 把多行文本压成单行并截断（用于把上轮响应要点塞进下一轮提示词，避免提示词过长）。
func caOneLine(s string, max int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
	if max > 0 && len(s) > max {
		s = s[:max] + "…"
	}
	if s == "" {
		return "（空）"
	}
	return s
}

// caTargetEnvHint 轻量探测目标环境（一次只读请求取 Server / X-Powered-By），供 POC 提示词判断目标平台。
//
// 为什么需要（2026-09-15 真机实证的缺陷）：审计阶段运行在爬取/入口收集**之前**，且该阶段的
// LLM 调用**没有任何工具**；POC 提示词的输入只有 规则/文件/行/源码/目标 URL —— 完全没有平台信息。
// 于是 AI 只能盲猜载荷：实测把 Linux 的 `../../../../etc/passwd` 打到 **Windows** 目标上
// （响应头 `Apache/2.4.39 (Win64)`、报错 `P:\...\view.php`、`include_path='.;C:\php\pear'`），
// include 必然失败 → 判"未验证成功"。而这条信息**一次请求即可拿到**（且成本可忽略：
// 审计随后本来就要向同一目标发多条 POC）。
//
// 约束：只探**第一个**目标；失败/无目标一律返回空串（不阻断审计）；走任务代理与 Cookie
// 与 POC 一致，保证拿到的是同一个后端。
func caTargetEnvHint(proxy, cookies, headers string, targets []string) string {
	if len(targets) == 0 {
		return ""
	}
	probe := strings.TrimSpace(targets[0])
	if probe == "" {
		return ""
	}
	txt := strings.TrimSpace(headers)
	if !strings.Contains(strings.ToLower(txt), "user-agent") {
		txt = strings.TrimSpace(txt + "\nUser-Agent: " + defaultUserAgent())
	}
	// 读取上限取大值（同 caPocMaxReadBytes 口径）：HttpUrl 对超限是**报错**而非截断，
	// 用小上限会让探测必然失败（这正是本轮修掉的 8KB 陷阱）。
	err, hr := T.HttpUrl(probe, "GET", nil, strings.TrimSpace(cookies), txt, true,
		strings.TrimSpace(proxy), caProbeTimeoutSec, caPocMaxReadBytes, true)
	if err != nil || hr == nil {
		return ""
	}
	hdrs := hr.RawHeaders
	server := caHeaderValue(hdrs, "Server")
	powered := caHeaderValue(hdrs, "X-Powered-By")
	if server == "" && powered == "" {
		return ""
	}
	platform := caInferPlatform(hdrs)
	parts := make([]string, 0, 3)
	if server != "" {
		parts = append(parts, "Server: "+server)
	}
	if powered != "" {
		parts = append(parts, "X-Powered-By: "+powered)
	}
	parts = append(parts, "平台判定: "+platform)
	hint := "\n【目标环境（系统已实测一次请求得到，请据此选择载荷）】" + strings.Join(parts, "；")
	if platform == caPlatformWindows {
		hint += "。路径遍历/任意文件读取请使用 Windows 路径（如 `../Windows/win.ini`、`..\\..\\windows\\win.ini`），**不要用 /etc/passwd**；命令注入可用 `& whoami`/`& ver` 等。"
	} else if platform == caPlatformUnix {
		hint += "。路径遍历/任意文件读取可用 `/etc/passwd`；命令注入可用 `; id` / `; whoami`。"
	} else {
		hint += "。" + platformCaution
	}
	return hint
}

// 平台判定结果（带 Markdown 强调，直接用于提示词展示）
const (
	caPlatformWindows = "**Windows**"
	caPlatformUnix    = "**Linux/Unix**"
	caPlatformUnknown = "未知"
)

// caInferPlatform 由响应头文本推断目标操作系统（纯函数，便于单测）。
// 判定依据：Server / X-Powered-By 里出现的平台标识（Apache 在 Windows 上带 "(Win64)"/"(Win32)"，
// IIS 带 "Microsoft-IIS"，Linux 发行版常在 Server 里带发行版名）。
// 无法判定返回 caPlatformUnknown —— 此时调用方退回通用的"不要默认 Linux"提醒。
func caInferPlatform(rawHeaders string) string {
	lower := strings.ToLower(rawHeaders)
	switch {
	case strings.Contains(lower, "win64") || strings.Contains(lower, "win32") ||
		strings.Contains(lower, "windows") || strings.Contains(lower, "microsoft-iis"):
		return caPlatformWindows
	case strings.Contains(lower, "ubuntu") || strings.Contains(lower, "debian") ||
		strings.Contains(lower, "centos") || strings.Contains(lower, "linux") ||
		strings.Contains(lower, "unix"):
		return caPlatformUnix
	}
	return caPlatformUnknown
}

// caHeaderValue 从原始响应头文本里取某个头的值（大小写不敏感；找不到返回空）
func caHeaderValue(rawHeaders, name string) string {
	want := strings.ToLower(name) + ":"
	for _, line := range strings.Split(strings.ReplaceAll(rawHeaders, "\r", ""), "\n") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), want) {
			return strings.TrimSpace(line[strings.Index(line, ":")+1:])
		}
	}
	return ""
}

// auditCtxHint 把「本次审计全貌（已去重）」拼进 POC 提示词（自动审计链路传入；手动验证传空）
func auditCtxHint(auditContext string) string {
	if auditContext == "" {
		return ""
	}
	return "\n\n【本次代码审计全貌（已去重）】\n" + auditContext
}

// platformCaution 通用的"载荷要匹配目标平台"提醒（envHint 未知时也可用）。
//
// 由来（2026-09-15 真机实证）：一条 `include($_GET['file'])` 的路径遍历发现，
// AI 用了 Linux 的 `../../../../etc/passwd`，而目标是 Windows —— 响应里明确写着
// `Server: Apache/2.4.39 (Win64)`、`include_path='.;C:\php\pear'`、报错路径为 `P:\...`。
// 即"漏洞真实存在，只是载荷打不中平台"。这条提醒 + caTargetEnvHint 的实测结论共同降低该类误判。
const platformCaution = "不确定目标操作系统时，请优先选择跨平台安全的验证方式（如读目标自身的已知文件/触发可辨识的差异化响应），" +
	"或在 reason 中说明你假设的平台；**不要默认目标是 Linux**。"

// caCallBudget 代码审计单条发现的 LLM 调用预算（2026-09-13）。
// 由配置 AiAgentRunConfig.AuditVerifyMaxCalls / AuditPerFindingTurns 初始化；每次调用 LLM 前
// take() 扣减，预算耗尽即停止后续步骤并在结论写明原因——把「最多调用几次」变成可配置项。
type caCallBudget struct {
	remaining int
}

// newCaCallBudget 生成预算：**0/负数 = 不限制**（2026-09-23 语义修正）。
//
// 原先实现是"<=0 回退默认 3，>15 收敛到 15"，有两个问题（用户实测）：
//  1. 用户明确要求"这个不要设置上限"，但 0 会被改写成 3（等于强制设了上限）；
//  2. 15 的上限与「单缺陷分析轮数」的 5 轮硬上限互相打架 —— 要跑满 5 轮需要 11 次调用，
//     而 GUI 保存路径曾 `min(15,…)`、读回路径又对 >15 收敛，导致值在不同路径上不稳定
//     （用户设 11 之后重启变回 3 的现场之一）。
//
// 现在 0/负数统一表达成 unlimited（remaining 用 maxCaCallBudget 表示"足够大"），
// 真正的防失控靠 AuditPerFindingTurns 的 5 轮硬上限 + caPocMaxRounds。
func newCaCallBudget(configured int) *caCallBudget {
	if configured <= 0 {
		return &caCallBudget{remaining: maxCaCallBudget}
	}
	if configured > maxCaCallBudget {
		configured = maxCaCallBudget
	}
	return &caCallBudget{remaining: configured}
}

// take 尝试占用一次调用额度；额度不足返回 false（调用方应停止并说明）
func (b *caCallBudget) take() bool {
	if b == nil || b.remaining <= 0 {
		return false
	}
	b.remaining--
	return true
}

// isUnlimited 该预算是否来自"不限制"配置（用于收尾文案 —— 不要把"不限制"写成"额度用尽"）
func (b *caCallBudget) isUnlimited() bool {
	return b != nil && b.remaining > maxCaCallBudget-caCallBudgetEpsilon
}

// effectiveAuditCallBudget 计算**实际生效**的单条发现 LLM 调用预算（2026-09-23 新增）。
//
// 用户在界面上填的是「单缺陷分析轮数」（AuditPerFindingTurns，默认 2 轮），而引擎侧扣减的是
// **LLM 调用次数**。两者的换算关系固定为：
//
//	1 次源码级判定（所有发现必做） + 2 次/轮（构造 POC + 判定结果） × 轮数
//
// 之所以要显式区分这两者：GUI 早先直接暴露 `auditVerifyMaxCalls`，于是界面上出现
// "3=1 轮 / 5=2 轮" 这种映射，用户完全无法理解（原话："为什么这个地方 3=1 轮，5=2 轮，
// 这个地方直接设置轮数，默认是 2 轮，否则很难理解"）。现在轮数是唯一入口，
// 调用次数由本函数推导 —— 但**显式配置的 AuditVerifyMaxCalls 仍然优先**（兼容手改 yaml
// 的高级用法：用户可以直接写调用次数来精确控制成本，不受轮数换算约束）。
//
// **返回值语义**（注意与 pocRoundLimit 不同，这里 0 表示"不限制"而不是"硬上限"）：
//
//	0  = 不限制（调用方 caCallBudget 会展开成 unlimited）；
//	>0 = 该调用次数上限。
//
// 轮数为 0/负数时按"不限制"处理，且**不叠加 5 轮硬上限**——因为调用次数不限之后，
// 实际能跑几轮由 pocoRoundLimit 在循环里独立控制（那是"轮"的闸门，不是"次数"的闸门）。
// 若这里把 0 折算成 5 轮 → 11 次，就把"不限制"偷偷变成了"11 次"，与用户诉求相反。
func effectiveAuditCallBudget(configuredCalls, perFindingTurns int, hasFreshCallConfig bool) int {
	// 显式配置了调用次数（>0）→ 以它为准（含 GUI 旧版本仍提交该字段的情形）
	if hasFreshCallConfig && configuredCalls > 0 {
		return configuredCalls
	}
	// 轮数 <= 0 → 不限制（仅受 caPocMaxRounds 的 5 轮硬上限约束，由循环自身控制）
	if perFindingTurns <= 0 {
		return 0
	}
	turns := perFindingTurns
	if turns > caPocMaxRounds {
		turns = caPocMaxRounds // 轮数先收敛到硬上限，再换算次数
	}
	// 1 次源码判定 + 每轮 2 次
	return 1 + 2*turns
}

// caPocSpec LLM 产出的 POC 请求规格。
//
// 2026-09-16 协议化扩展：新增 Protocol / Host / Port / PayloadHex / PayloadB64 / Payload /
// SuccessMatch，使 **TCP/UDP 类发现**（Redis/Memcached/SNMP 等非 HTTP 服务）也能构建并真实发送 POC。
// 向后兼容：旧字段（url/method/headers/body）与旧提示词输出**语义不变**；
// 未给 protocol 时按 url scheme 推断，仍无法判定则回落 http（见 normalizePocProtocol）。
type caPocSpec struct {
	URL     string `json:"url"`
	Method  string `json:"method"`
	Headers string `json:"headers"`
	Body    string `json:"body"`
	Reason  string `json:"reason"`

	// ── 原始协议（tcp/udp）专用（2026-09-16）──
	// Protocol http（默认）/ tcp / udp。
	Protocol string `json:"protocol"`
	// Host / Port 目标（当 url 未给或需要显式指定端口时使用；两者都给才生效）
	Host string `json:"host"`
	Port string `json:"port"`
	// 发送载荷三选一（优先级 hex > b64 > 文本），与 tool_net.go 的 payload_* 口径一致：
	//   PayloadHex：`73746174730d0a` 或 `0x7374…`（可含空格/冒号分隔，解析时容错剔除）
	//   PayloadB64：`base64:UElORw0K`
	//   Payload   ：文本，支持 \r \n \t \\ \xHH 转义（如 `PING\r\n`）
	PayloadHex string `json:"payload_hex"`
	PayloadB64 string `json:"payload_b64"`
	Payload    string `json:"payload"`
	// SuccessMatch 期望在响应中出现的特征（如 Redis 的 `+PONG`、Memcached 的 `STAT version`），
	// 供判定阶段参考；为空则完全依赖 LLM 判定。
	SuccessMatch string `json:"success_match"`
}

// caTargetScope 由任务目标 URL 派生白名单 host 列表（含父域，与 AiAgent 其它工具同口径）
func caTargetScope(targets []string) []string {
	scope := make([]string, 0, len(targets)*2)
	seen := map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		host := ""
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			host = u.Hostname()
		} else {
			host = extractHost(raw)
		}
		host = strings.ToLower(strings.Trim(host, "."))
		if host == "" || seen[host] {
			return
		}
		seen[host] = true
		scope = append(scope, host)
		parts := strings.Split(host, ".")
		if len(parts) > 2 && net.ParseIP(host) == nil {
			parent := strings.Join(parts[len(parts)-2:], ".")
			if !seen[parent] {
				seen[parent] = true
				scope = append(scope, parent)
			}
		}
	}
	for _, t := range targets {
		add(t)
	}
	return scope
}

// pocRoundLimit 生效的 POC 尝试轮数上限（纯函数，便于单测）：
// 配置 AuditPerFindingTurns > 0 且小于硬上限时取配置值，否则取硬上限 caPocMaxRounds（0/负数=不限制→硬上限）。
func pocRoundLimit(maxTurns int) int {
	if maxTurns > 0 && maxTurns < caPocMaxRounds {
		return maxTurns
	}
	return caPocMaxRounds
}

// verifyFindingWithPoc 对一条 confirmed 发现执行「AI 构建 POC → 发送 → 抓包 → 判定」，
// 结果写入 verdict 的 POC 字段。任何失败只填 PocError，不返回 error（不中断整批）。
//
// envHint（2026-09-15 新增）：目标环境提示（由 caTargetEnvHint 实测得到，如
// "Server: Apache/2.4.39 (Win64) → 疑似 Windows"）。为空时不注入。
// 起因：审计阶段跑在爬取/入口收集之前且无工具，POC 提示词原本**完全没有目标平台信息**，
// AI 只能盲猜载荷——真机把 Linux 的 /etc/passwd 打到 Windows 目标上，必然失败。
//
// onDelta：LLM 流式增量回调（GUI 会话过程的打字机效果）。传 nil 即不推。
// 该回调本身已按会话的 streamEnabled 做门控（见 Session.streamDeltaCB），故可安全地无条件传入。
//
// 2026-09-16：`llm *llmClient` + `provider` 合并为 `caller *llmCaller`——本阶段的三次 LLM 调用
// （构造 POC / 判定 HTTP 结果 / 判定 TCP-UDP 结果）改走调用器，与主循环**共用同一套重试**：
// 服务商业务错误会按配置重试（默认 10 次 × 6 秒），期间切换模型与「停止」同样立即生效。
func verifyFindingWithPoc(ctx context.Context, caller *llmCaller,
	f conf.AiAuditFinding, codeCtx string, vt conf.CaVerifyTask, verdict *conf.CaVerifyVerdict,
	budget *caCallBudget, auditContext string, maxTurns int, envHint string,
	onDelta func(string), onReasoning func(string)) {

	// 目标守卫（2026-09-16 放宽）：HTTP POC 用 TargetURLs，TCP/UDP POC 用 TargetHostPorts，
	// 两者都空才无法执行。
	if len(vt.TargetURLs) == 0 && len(vt.TargetHostPorts) == 0 {
		verdict.PocError = "任务无可用目标（URL 与 host:port 均为空），无法执行 POC（仅源码级判定）"
		return
	}
	// 白名单从「URL ∪ host:port」派生：caTargetScope 用 url.Parse 取 Hostname，
	// 对 `tcp://host:port` 与裸 `host:port` 都能正确提取（见 extractHost 兜底）。
	scopeInputs := make([]string, 0, len(vt.TargetURLs)+len(vt.TargetHostPorts))
	scopeInputs = append(scopeInputs, vt.TargetURLs...)
	scopeInputs = append(scopeInputs, vt.TargetHostPorts...)
	scope := caTargetScope(scopeInputs)
	if len(scope) == 0 {
		verdict.PocError = "目标白名单为空，未执行 POC"
		return
	}
	verdict.PocAttempted = true

	// 任务级页面编码（2026-10-11）：POC 链路与 ReAct 工具有**同一套口径** ——
	//   出站：请求体先编成站点字节再发（`cs.Encode`）；
	//   入站：响应体解码成 UTF-8 后再喂给判定 LLM 与重试摘要（`buildPocResponseTextWith`）。
	// 这条链路是用户点名的重点场景："有些 POC 里面可能包含非英文字符，需要转换为网站对应的编码
	// 再进行提交或匹配" —— 对 GBK 站点按 UTF-8 发中文载荷，目标按 GBK 解出来是乱码，POC 必然
	// 不生效；而响应里的中文证据不解码，判定 LLM 看到的也是乱码 ⇒ 双重静默失效。
	//
	// 取法：按 TaskIde 从注册表取（会话建立时已 `registerTaskCharset()` 登记，见 AiTaskCharset.go）。
	// 未登记（老控制器下发的报文 / 非会话路径）一律回到恒等实例 ⇒ 历史行为零改动。
	cs := taskcharset.Get(vt.TaskIde)

	targets := vt.TargetURLs
	if len(targets) > caPocMaxURLs {
		targets = targets[:caPocMaxURLs]
	}

	// POC 尝试轮数：每轮消耗 2 次 LLM 额度（构造 + 判定）；轮数受以下三者共同约束：
	//   ① 配置 AuditPerFindingTurns（0=不限制）；② 配置 AuditVerifyMaxCalls 调用上限；③ 硬上限 caPocMaxRounds。
	// 第一轮失败（未验证成功）且仍有额度时换思路再试，直到验证成功 / 轮数或额度耗尽 / 达硬上限。
	roundLimit := pocRoundLimit(maxTurns)
	// prevAttempts 前几轮尝试的"结果摘要"，逐轮累积并注入下一轮提示词。
	//
	// 2026-09-15 修复：此前 retryHint 只写"请换一种方式重试，不要重复上一轮的做法"，
	// **不带上一轮的任何结果**——AI 无从知道上轮为何失败，第二轮只能盲换载荷。
	// 真机实证：一条路径遍历发现把 Linux 的 `../../../../etc/passwd` 打到了 **Windows** 目标上，
	// 而它收到的响应里明确写着 `Server: Apache/2.4.39 (Win64)` 与
	// `include_path='.;C:\php\pear'` —— 这些线索一旦回灌，第二轮就能改成 Windows 路径。
	var prevAttempts []string
	// dryRunCount 本发现已构建但**未发送**的 POC 组数（危险操作，见 pocHTTPDangerReason）。
	// 收尾时据此决定是否标记 dry-run（供「禁止AI测试项」标签与报告展示）。
	dryRunCount := 0
	for round := 1; round <= roundLimit; round++ {
		// 1) 构造 POC 规格（消耗 1 次额度）
		if !budget.take() {
			if round == 1 {
				verdict.PocError = "配置限制：LLM 调用额度不足（auditVerifyMaxCalls=1），未执行 POC 验证"
			} else {
				verdict.PocError = appendNote(verdict.PocError, "LLM 调用额度已用尽，停止后续 POC 尝试")
			}
			return
		}
		retryHint := ""
		if len(prevAttempts) > 0 {
			retryHint = fmt.Sprintf("\n【前几轮的尝试与结果（请据此调整载荷/参数/编码，不要重复同样做法）】\n%s\n"+
				"（注意：这是第 %d 轮尝试。）", strings.Join(prevAttempts, "\n"), round)
		} else if round > 1 {
			retryHint = fmt.Sprintf("\n（注意：这是第 %d 轮尝试，前几轮的 POC 未能验证成功，请换一种验证方式/载荷/参数重试。）", round)
		}
		pocPrompt := buildPocPrompt(f, codeCtx, targets, vt.TargetHostPorts, envHint, retryHint, auditContext)
		resp, _, err := caller.CallNoTools(ctx, []chatMessage{
			{Role: "system", Content: pocSysPromptOf(vt)},
			{Role: "user", Content: pocPrompt},
		}, onDelta, onReasoning) // nil 工具 + 两条流式回调（正文 / 思考）
		if err != nil {
			verdict.PocError = appendNote(verdict.PocError, "构造 POC 的 LLM 调用失败: "+err.Error())
			return
		}
		spec := parsePocSpec(resp.Content)
		// 协议感知目标归一（2026-09-16）：http 补 scheme 保持原行为；tcp/udp 用 host:port
		// 并**绝不**补 http://（原先的硬编码会给 Redis 6379 生成语义错误的 HTTP URL）。
		proto, rawAddr, pocURL, terr := normalizePocTarget(spec)
		if terr != nil || strings.TrimSpace(pocURL) == "" {
			// 本轮未能构造出可执行 POC：有额度则换思路再试，否则收尾说明
			if budget.remaining < 2 {
				verdict.PocError = appendNote(verdict.PocError, fmt.Sprintf("AI 未给出可执行 POC（已尝试 %d 轮，额度已用尽）", round))
				return
			}
			continue
		}
		if err := CheckURLAllowed(pocURL, scope); err != nil {
			verdict.PocError = "POC 目标不在任务白名单内，已阻止执行: " + err.Error()
			verdict.PocURL = pocURL
			verdict.PocProtocol = proto
			return
		}

		// 2) 真实发送一次（HTTP 走 T.HttpUrl；tcp/udp 走 netSendRaw，与 tcp_request 工具同一原语）
		start := time.Now()
		if proto == "http" {
			method := strings.ToUpper(strings.TrimSpace(spec.Method))
			if method == "" {
				method = "GET"
			}
			// 请求头 = 任务自定义协议头（底座）+ LLM 给出的头（覆盖）（2026-09-17 修复）
			//
			// 此前是"LLM 给了 headers 就整体丢弃 TaskHeaders"——而任务级自定义头往往是
			// **能访问到目标的前提**（内部路由标识、网关鉴权头等，与"安全测试代理"同一类约束）。
			// 一旦 POC 请求不带它们，轻则被网关拒绝、重则打到错误的站点，结论必然失真。
			// 现与 tool_http.go 同口径：任务为底座、模型覆盖。
			headersText := headerPairsToText(mergeHeaderPairs(
				parseHeaderLines(vt.TaskHeaders),
				parseHeaderLines(strings.TrimSpace(spec.Headers)),
			))
			if !strings.Contains(strings.ToLower(headersText), "user-agent") {
				headersText = strings.TrimSpace(headersText + "\nUser-Agent: " + defaultUserAgent())
			}
			body := strings.TrimSpace(spec.Body)

			// ── 危险操作：只构建不发送（2026-09-16，用户诉求）──
			// 背景：代码审计链路对可能造成"数据库脏数据 / 大量文件写入服务器"的 POC
			// **不得真实发送**，否则审计本身就会破坏目标环境。此时应把 AI 构建好的
			// **具体请求**（真实参数与载荷，而非 `<参数名>=<测试值>` 占位符）作为证据留下，
			// 交人工确认后手动发起——这正是「禁止AI测试项」标签的语义。
			if danger := pocHTTPDangerReason(method, pocURL, body); danger != "" {
				reqText := buildPocRequestText(method, pocURL, headersText, body)
				note := buildDryRunPocNote(danger)
				// 单值字段记最后一组（与其他分支口径一致），逐组报文走 PocPackets
				verdict.PocMethod = method
				verdict.PocURL = pocURL
				verdict.PocProtocol = "http"
				verdict.PocStatusCode = 0
				verdict.PocRequest = reqText
				verdict.PocResponse = "" // 未发送 ⇒ 必然无响应（用户明确预期如此）
				verdict.PocDryRun = true
				verdict.PocError = appendNote(verdict.PocError, note)
				appendPocPacket(verdict, conf.CaPocPacket{
					Round: round, Method: method, URL: pocURL, Protocol: "http",
					Request: reqText, DryRun: true, Error: note,
				})
				dryRunCount++
				// 多组变体（用户："可以给出多组 POC 请求来"）：仍有额度且未达上限时，
				// 换一组继续**构造**（不发送，故无判定调用，每轮只花 1 次构造额度）。
				if dryRunCount >= caPocDryRunVariants || budget.remaining < 1 {
					verdict.PocError = appendNote(verdict.PocError,
						fmt.Sprintf("（共构建 %d 组未发送 POC；危险操作不实测，请人工确认后发起）", dryRunCount))
					return
				}
				prevAttempts = append(prevAttempts,
					fmt.Sprintf("- 第 %d 组（未发送）：%s %s —— %s", round, method, pocURL, danger))
				continue
			}

			// 任务级页面编码（2026-10-11）：请求体编成站点字节再发（恒等时逐字节原样）
			err2, hr := T.HttpUrl(httpToolEncodeSemicolons(pocURL), method, cs.Encode(body), strings.TrimSpace(vt.TaskCookies),
				headersText, false, strings.TrimSpace(vt.TaskProxy), caPocTimeoutSec, caPocMaxReadBytes, true)
			if err2 != nil || hr == nil {
				msg := "POC 请求发送失败"
				if err2 != nil {
					msg += ": " + err2.Error()
				}
				verdict.PocError = appendNote(verdict.PocError, msg)
				verdict.PocURL = pocURL
				verdict.PocMethod = method
				verdict.PocProtocol = "http"
				// 发送失败也记一条报文（只有请求、无响应），否则用户看不到"这轮试了什么"。
				// 收敛到 appendPocPacket 里，保证所有分支的累积口径一致。
				appendPocPacket(verdict, conf.CaPocPacket{
					Round: round, Method: method, URL: pocURL, Protocol: "http",
					Request: buildPocRequestText(method, pocURL, headersText, body), Error: msg,
				})
				return
			}
			verdict.PocMethod = method
			verdict.PocURL = pocURL
			verdict.PocProtocol = "http"
			verdict.PocStatusCode = hr.StatusCode
			verdict.PocRequest = buildPocRequestText(method, pocURL, headersText, body)
			verdict.PocResponse = buildPocResponseText(hr)
			// respForJudge 供 **判定 LLM / 重试摘要** 使用的响应文本（体按任务站点编码解码成 UTF-8）。
			// 与落库的 verdict.PocResponse（证据原文，GUI 按页面编码自行解码）**分开**：
			// 证据要字节保真，喂给模型的文本必须可读 —— 两件事，不共用一个字符串。
			respForJudge := buildPocResponseTextWith(hr, cs)
			// 逐轮累积报文（2026-09-16）：PocRequest/PocResponse 是单值字段、每轮互相覆盖，
			// 最终只剩最后一轮；PocPackets 让每轮各成一条，供结果面板 ‹ › 切换查看。
			appendPocPacket(verdict, conf.CaPocPacket{
				Round: round, Method: method, URL: pocURL, Protocol: "http",
				Request: verdict.PocRequest, Response: verdict.PocResponse,
				StatusCode: hr.StatusCode,
			})

			// 3) 让 LLM 结合响应判定是否验证成功（消耗 1 次额度）
			if !budget.take() {
				verdict.PocError = appendNote(verdict.PocError,
					fmt.Sprintf("配置限制：LLM 调用额度用尽，POC 已发送但未做结果判定（HTTP %d）", hr.StatusCode))
				return
			}
			judgePrompt := fmt.Sprintf(
				"【待验证漏洞】%s（%s）\n【POC 请求】\n%s\n【POC 响应（截断）】\n%s\n\n"+
					"请判定该 POC 是否成功验证了漏洞（是否存在真实可利用证据，而非 404/通用错误页）。\n"+
					"只输出 JSON：{\"verified\":true|false,\"note\":\"判定依据（简洁中文，引用响应中的关键证据）\"}。",
				f.RuleName, f.CweId, verdict.PocRequest, truncStr(respForJudge, 6*1024))
			jr, _, jerr := caller.CallNoTools(ctx, []chatMessage{
				{Role: "system", Content: "你是渗透测试专家，根据 POC 请求与响应判定漏洞是否被真实利用。只输出 JSON。"},
				{Role: "user", Content: judgePrompt},
			}, onDelta, onReasoning)
			if jerr != nil {
				verdict.PocError = appendNote(verdict.PocError,
					"POC 已发送但判定 LLM 调用失败: "+jerr.Error()+fmt.Sprintf("（HTTP %d, %dms）", hr.StatusCode, time.Since(start).Milliseconds()))
				return
			}
			verified, note := parsePocJudge(jr.Content)
			verdict.PocVerified = verified
			if note != "" {
				verdict.AiNote = strings.TrimSpace(verdict.AiNote + fmt.Sprintf("\n[POC 验证 第%d轮] ", round) + note)
			}
			if verified {
				// 验证成功 ⇒ 该发现**确实实测过**：清掉此前的 dry-run 标记
				//（可能前几轮构造了危险 POC 未发送，但最终这一轮真的发出去并验证成功了）。
				verdict.PocDryRun = false
				return // 验证成功，结束
			}
			// 未验证成功：把本轮结果记入 prevAttempts（下一轮提示词会带上，供 AI 纠错），
			// 额度不足以再跑一轮（构造+判定）就收尾。
			prevAttempts = append(prevAttempts, fmt.Sprintf("- 第 %d 轮：%s %s → HTTP %d；判定未通过（%s）；响应要点：%s",
				round, method, pocURL, hr.StatusCode, note, caOneLine(respForJudge, 400)))
			if budget.remaining < 2 {
				verdict.PocError = appendNote(verdict.PocError,
					fmt.Sprintf("POC 已发送但未验证成功（已尝试 %d 轮，LLM 调用额度用尽）", round))
				return
			}
			continue
		}

		// ── 原始协议（tcp/udp）分支（2026-09-16）──
		payload, perr := buildRawPocPayload(spec)
		if perr != nil {
			verdict.PocError = appendNote(verdict.PocError, perr.Error())
			verdict.PocURL = pocURL
			verdict.PocProtocol = proto
			if budget.remaining < 2 {
				return
			}
			continue
		}
		// 危险载荷拦截（安全边界）：POC 链路不经过工具层权限判定，TCP/UDP 写操作
		// （Redis CONFIG SET / SLAVEOF / FLUSHALL、Memcached flush_all 等）必须在此拦下。
		if gerr := pocRawPayloadGuard(proto, payload); gerr != nil {
			verdict.PocError = appendNote(verdict.PocError, gerr.Error())
			verdict.PocURL = pocURL
			verdict.PocProtocol = proto
			appendPocPacket(verdict, conf.CaPocPacket{
				Round: round, URL: pocURL, Protocol: proto,
				Request: buildRawPocRequestText(proto, rawAddr, payload, ""), Error: gerr.Error(),
			})
			return
		}

		// 任务"安全测试代理设置"必须透传到原始协议路径（2026-09-17 修复）：
		// 此前这里与 tool_net 一样是裸拨号 → 配了代理的任务里，TCP/UDP POC 会**绕过代理直连**，
		// 目标只有经代理可达时会被误判成"发送失败/不存在"。代理类型无法承载原始协议时
		// netSendRaw 会返回可读错误（而不是静默绕过），由下方 msg 反馈给 AI。
		raw := netSendRaw(ctx, proto, rawAddr, payload, time.Duration(caPocRawTimeoutSec)*time.Second,
			caPocRawMaxReadBytes, vt.TaskProxy)
		reqText := buildRawPocRequestText(proto, rawAddr, raw.Sent, raw.Banner)
		if raw.Err != nil {
			msg := fmt.Sprintf("%s POC 发送失败: %v", strings.ToUpper(proto), raw.Err)
			verdict.PocError = appendNote(verdict.PocError, msg)
			verdict.PocURL = pocURL
			verdict.PocProtocol = proto
			appendPocPacket(verdict, conf.CaPocPacket{
				Round: round, URL: pocURL, Protocol: proto, Request: reqText, Error: msg,
			})
			return
		}
		verdict.PocURL = pocURL
		verdict.PocProtocol = proto
		// TCP/UDP 无 HTTP 状态码：置 0，方法留空（避免 GUI 显示无意义的方法）
		verdict.PocStatusCode = 0
		verdict.PocMethod = ""
		verdict.PocRequest = reqText
		verdict.PocResponse = buildRawPocResponseText(proto, raw.Response)
		appendPocPacket(verdict, conf.CaPocPacket{
			Round: round, URL: pocURL, Protocol: proto,
			Request: verdict.PocRequest, Response: verdict.PocResponse,
		})

		// 判定（与 HTTP 同口径：消耗 1 次额度；提示词注入协议与 hex 说明）
		if !budget.take() {
			verdict.PocError = appendNote(verdict.PocError,
				fmt.Sprintf("配置限制：LLM 调用额度用尽，POC 已发送但未做结果判定（%s）", strings.ToUpper(proto)))
			return
		}
		judgePrompt := buildRawPocJudgePrompt(f, proto, rawAddr, spec, verdict.PocRequest, verdict.PocResponse)
		jr, _, jerr := caller.CallNoTools(ctx, []chatMessage{
			{Role: "system", Content: "你是渗透测试专家，根据原始协议（TCP/UDP）POC 的发送载荷与响应判定漏洞是否被真实利用。只输出 JSON。"},
			{Role: "user", Content: judgePrompt},
		}, onDelta, onReasoning)
		if jerr != nil {
			verdict.PocError = appendNote(verdict.PocError,
				"POC 已发送但判定 LLM 调用失败: "+jerr.Error()+fmt.Sprintf("（%s, %dms）", strings.ToUpper(proto), time.Since(start).Milliseconds()))
			return
		}
		verified, note := parsePocJudge(jr.Content)
		verdict.PocVerified = verified
		if note != "" {
			verdict.AiNote = strings.TrimSpace(verdict.AiNote + fmt.Sprintf("\n[POC 验证 第%d轮] ", round) + note)
		}
		if verified {
			// 同 HTTP 分支：真的发出去并验证成功 ⇒ 清除 dry-run 标记
			verdict.PocDryRun = false
			return
		}
		prevAttempts = append(prevAttempts, fmt.Sprintf("- 第 %d 轮：%s %s（%s）；判定未通过（%s）；响应要点：%s",
			round, strings.ToUpper(proto), rawAddr, caOneLine(string(raw.Sent), 120), note, caOneLine(raw.Response, 400)))
		if budget.remaining < 2 {
			verdict.PocError = appendNote(verdict.PocError,
				fmt.Sprintf("POC 已发送但未验证成功（已尝试 %d 轮，LLM 调用额度用尽）", round))
			return
		}
	}
	// 循环正常跑完（达轮数上限）。纯 dry-run 的情形不能说"未验证成功"——
	// 那些 POC 根本没发送，是"按策略未发送待人工确认"（用户明确预期无响应）。
	if dryRunCount > 0 && !verdict.PocVerified {
		verdict.PocError = appendNote(verdict.PocError,
			fmt.Sprintf("（共构建 %d 组未发送 POC；危险操作不实测，请人工确认后发起）", dryRunCount))
	} else {
		verdict.PocError = appendNote(verdict.PocError,
			fmt.Sprintf("POC 已尝试 %d 轮均未验证成功（达单轮尝试上限）", caPocMaxRounds))
	}
}

// buildRawPocJudgePrompt 原始协议 POC 的判定提示词（2026-09-16）。
//
// 为什么单独写：HTTP 判定提示词通篇是"POC 请求/响应"，而 TCP/UDP 的报文是 hex +
// 可打印文本双视图——不交代这一点，LLM 面对 `2b504f4e470d0a` 只会说"无法判断"。
func buildRawPocJudgePrompt(f conf.AiAuditFinding, proto, addr string, spec caPocSpec,
	reqText, respText string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-01", "【待验证漏洞】%s（%s）"), f.RuleName, f.CweId)
	fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-02", "【协议】%s（原始协议 POC，报文以 hex 与可打印文本双视图给出）"), strings.ToUpper(proto))
	fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-03", "【目标】%s"), addr)
	if m := strings.TrimSpace(spec.SuccessMatch); m != "" {
		fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-04", "【构造时期望的响应特征】%s"), m)
	}
	fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-05", "【POC 发送内容与连接横幅】\\n%s"), reqText)
	fmt.Fprintf(&sb, conf.LangStr("ai.caVerifyPoc-06", "【POC 响应（截断）】\\n%s\\n"), truncStr(respText, 6*1024))
	sb.WriteString("判定要点：\n")
	sb.WriteString("1) 响应中是否出现该服务**协议层**的可利用证据（如 Redis `+PONG`/`$` 批量回复、" +
		"Memcached `STAT`/`VALUE`、未认证即可读到数据、SNMP 返回 community 数据等）；\n")
	sb.WriteString("2) 若响应为空或仅超时：**不能**判定为验证成功（端口开放 ≠ 未授权可利用），除非" +
		"构造时期望特征本身就是\"无响应代表成功\"。\n")
	sb.WriteString("3) 不要把\"hex 响应里出现的字节\"当作证据，请先按可打印文本视图理解响应内容。\n\n")
	sb.WriteString("只输出 JSON：{\"verified\":true|false,\"note\":\"判定依据（简洁中文，引用响应中的关键证据）\"}。")
	return sb.String()
}

// appendNote 追加说明（空串时直接返回新增内容），避免重复首尾换行
func appendNote(existing, add string) string {
	if strings.TrimSpace(existing) == "" {
		return add
	}
	return strings.TrimSpace(existing) + "\n" + add
}

// caPocMaxPackets 逐轮报文最多保留条数（与硬上限 caPocMaxRounds=5 同量级，
// 留一点余量以防将来放宽轮数；纯内存护栏，报文单条可达 8KB 量级）。
const caPocMaxPackets = 8

// appendPocPacket 累积一轮 POC 报文（2026-09-16）。
//
// 抽成函数的原因：**所有 return 分支都要走同一条累积路径**——发送失败分支也要记一条
// （只有请求、无响应），否则用户看不到"这轮到底试了什么"。内联在各分支里极易漏一处，
// 漏了的表现是"报文条数比轮次少"，很难从界面上发现。
//
// 上限护栏：正常最多 caPocMaxRounds（5）轮，超出上限时**丢最早的**（保留最近几轮，
// 因为最近几轮最可能是用户想看的"最后怎么试成的/怎么失败的"）。
func appendPocPacket(v *conf.CaVerifyVerdict, p conf.CaPocPacket) {
	if v == nil {
		return
	}
	v.PocPackets = append(v.PocPackets, p)
	if len(v.PocPackets) > caPocMaxPackets {
		v.PocPackets = v.PocPackets[len(v.PocPackets)-caPocMaxPackets:]
	}
}

// applyPocPacketsToFinding 把逐轮报文落到发现上（供控制器写 ca_finding.PocPackets 列）。
// 两端镜像（控制器 config.AiAuditFinding.PocPackets ↔ AiAgent confType.AiAuditFinding.PocPackets）。
func applyPocPacketsToFinding(f *conf.AiAuditFinding, v *conf.CaVerifyVerdict) {
	if f == nil || v == nil || len(v.PocPackets) == 0 {
		return
	}
	f.PocPackets = v.PocPackets
}

// parsePocSpec 解析 LLM 输出的 POC 规格 JSON（容忍 ```json 包裹/前后杂文本）
func parsePocSpec(text string) caPocSpec {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return caPocSpec{}
	}
	var out caPocSpec
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return caPocSpec{}
	}
	return out
}

// parsePocJudge 解析 POC 判定 JSON
func parsePocJudge(text string) (verified bool, note string) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return false, ""
	}
	var out struct {
		Verified bool   `json:"verified"`
		Note     string `json:"note"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return false, ""
	}
	return out.Verified, strings.TrimSpace(out.Note)
}

// buildPocRequestText 组装可展示/可重放的原始请求报文。
//
// 换行符（2026-09-16 与响应侧一并统一）：**请求头区块用线格式 CRLF，请求体原样保留**——
// 与本系统既有约定一致（真机扫描节点落盘的 `req_0.txt`：请求行/头为 CRLF、body 保留应用原样）。
// 此前整份用 LF，与响应报文的 CRLF 头部区块不一致，同一条发现里两种风格并存。
func buildPocRequestText(method, rawURL, headers, body string) string {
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
	sb.WriteString(fmt.Sprintf("%s %s HTTP/1.1\r\n", strings.ToUpper(method), path))
	if host != "" && !strings.Contains(strings.ToLower(headers), "host:") {
		sb.WriteString("Host: " + host + "\r\n")
	}
	if h := strings.TrimRight(strings.TrimSpace(headers), "\r\n"); h != "" {
		sb.WriteString(strings.ReplaceAll(h, "\r\n", "\n") + "\r\n") // 先归一再加 CRLF，避免出现 CRLF+LF
	}
	sb.WriteString("\r\n") // 头体分隔
	if body != "" {
		sb.WriteString(body)
	}
	return sb.String()
}

// buildPocResponseText 组装可展示的原始响应报文（状态行 + 头 + 体，体截断）
//
// 保留旧签名（多处调用依赖它）：等价于"不带任务编码视角"，即恒等 UTF-8 —— 证据原文。
func buildPocResponseText(hr *T.HttpResponse) string {
	return buildPocResponseTextWith(hr, nil)
}

// buildPocResponseTextWith 同 buildPocResponseText，但响应体按**任务站点编码**解码成 UTF-8 后拼入。
//
// 用途是"给 LLM 看的报文"（POC 判定提示词、重试摘要）—— GBK 站点的中文证据不解码，
// 判定 LLM 看到的就是乱码，等于把"响应里明明有可利用证据"判成"未验证成功"。
// 落库/展示的证据原文仍走 `buildPocResponseText`（字节保真，GUI 按页面编码自行解码）。
//
// cs 为 nil / 恒等（UTF-8 站点、未登记、Auto 尚未探明）⇒ 与 buildPocResponseText 逐字节一致。
func buildPocResponseTextWith(hr *T.HttpResponse, cs *taskcharset.Set) string {
	var sb strings.Builder
	// 首行必须是**真实状态行**（`HTTP/1.1 200 OK`）。
	//
	// 2026-09-16 修正（用户实测）：此前写成合成串 `HTTP 200` —— 这不是合法的 HTTP 报文首行，
	// 用户把报文复制去重放/与真实抓包对比时会失真。底层 `T.HttpResponse` 本来就返回
	// `StatusLine`（工具库按 `resp.Proto + " " + resp.Status` 构造），此前没被用上。
	//
	// 换行符统一为 CRLF：工具返回的 `RawHeaders` 本就是 CRLF（线格式），
	// 而我们此前追加的状态行/分隔空行用 LF → 同一份报文里混用两种换行。
	// 头部区块（状态行 + 响应头 + 空行）统一按线格式 CRLF，响应体原样保留
	//（体是应用内容，其内部换行应保持服务器原样）。
	sb.WriteString(caStatusLine(hr))
	if hdrs := strings.TrimRight(hr.RawHeaders, "\r\n"); hdrs != "" {
		sb.WriteString(hdrs + "\r\n")
	}
	sb.WriteString("\r\n")
	body := string(hr.Body)
	// ★ `!cs.Passthrough()` 单独判断**不够**：Auto 尚未探明时它也为 true，
	//   会把探测整个短路掉。必须配 `NeedsDetect()`（见 taskcharset.Passthrough 的注释）。
	if cs != nil && (!cs.Passthrough() || cs.NeedsDetect()) {
		// 任务级页面编码（2026-10-11）：Auto 时按响应头 / meta 探测并**固定**到本任务
		body = cs.DecodeDetect(respContentType(hr), hr.Body)
	}
	if len(body) > caPocMaxResp {
		body = truncStr(body, caPocMaxResp) + "\n...(响应体过长已截断)"
	}
	sb.WriteString(body)
	return sb.String()
}

// caStatusLine 取/组装响应报文首行（CRLF 结尾，与线格式一致）。
// 优先用底层返回的真实 `StatusLine`，逐级兜底，最后才退回合成串（保底不返回空行）。
func caStatusLine(hr *T.HttpResponse) string {
	if hr == nil {
		return "\r\n"
	}
	if s := strings.TrimSpace(hr.StatusLine); s != "" {
		return s + "\r\n" // 真实首行，如 `HTTP/1.1 200 OK`
	}
	if proto, status := strings.TrimSpace(hr.Proto), strings.TrimSpace(hr.Status); proto != "" && status != "" {
		return proto + " " + status + "\r\n"
	}
	if status := strings.TrimSpace(hr.Status); status != "" {
		return "HTTP " + status + "\r\n" // 有状态文本（如 "200 OK"）但无协议版本
	}
	return fmt.Sprintf("HTTP %d\r\n", hr.StatusCode)
}
