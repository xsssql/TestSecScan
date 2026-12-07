package scanVuln

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 模版引擎 - 支持 nuclei 风格的模版变量渲染
// ============================================================

// templateVarPattern 模版变量匹配正则: {{funcName}} 或 {{funcName:arg1:arg2...}}
var templateVarPattern = regexp.MustCompile(`\{\{([^{}]+?)\}\}`)

// contextVarPattern $varName 变量引用正则
var contextVarPattern = regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)`)

// additionalParamPattern 附加参数变量定义正则: $varName=expression
var additionalParamPattern = regexp.MustCompile(`(?m)^\$([a-zA-Z_][a-zA-Z0-9_]*)\s*=\s*(.+)$`)

// ============================================================
// 函数注册表 - 支持内置函数和运行时扩展
// ============================================================

// TemplateFuncHandler 模版函数处理器类型
//
// rawArgs: 函数名后 ":" 之后的原始参数字符串，例如 {{regexExtract:$body:\d+:0}} 的 rawArgs = "$body:\d+:0"
//
//	函数处理器自行决定如何分割参数，可通过 splitArgsN 或 resolveArg 辅助解析
//
// te: 模版引擎实例（随机数等有状态资源通过 te.randWithLock 访问）
// ctx: 当前渲染上下文（参数中的 $varName 引用通过 resolveArg 解析）
type TemplateFuncHandler func(rawArgs string, te *TemplateEngine, ctx *TemplateContext) (string, error)

// builtinFuncs 内置函数注册表（由 init() 填充）
var builtinFuncs = map[string]TemplateFuncHandler{}

// customFuncs 用户自定义函数注册表
var customFuncs = map[string]TemplateFuncHandler{}

// RegisterTemplateFunc 注册自定义模版函数（线程不安全，请在程序初始化阶段调用）
//
// 自定义函数名与内置函数同名时，自定义函数优先。
// 可用于扩展内置函数表，添加项目专有模版函数，例如：
//
//	pocscanner.RegisterTemplateFunc("myFunc", func(rawArgs string, te *pocscanner.TemplateEngine, ctx *pocscanner.TemplateContext) (string, error) {
//	    ...
//	})
func RegisterTemplateFunc(name string, handler TemplateFuncHandler) {
	customFuncs[name] = handler
}

// ============================================================
// TemplateEngine 模版渲染引擎（线程安全）
// ============================================================

// TemplateEngine 模版渲染引擎
type TemplateEngine struct {
	mu      sync.Mutex
	randSrc *rand.Rand

	// diag 渲染诊断回调（可选）：模版里出现**那种求不了值的语法**时回调一次，
	// 由调用方（扫描器）落成任务日志告警——"按字面量原样发出去"必须留痕，否则用户只能看到
	// 目标没命中，却不知道模版里的哪一段没生效（详见 render 里 2026-10-15 的口径说明）。
	diag func(TemplateDiag)
	// diagSeen 已通报过的诊断去重表（键=出现问题的原文片段）。
	// 一个 POC 会被 payload 枚举 / 目录层级放大成成百上千次请求，同一条片段只报一次，
	// 否则任务日志会被同一个模版缺陷刷满（用户实测一条模版能刷出 10 万行日志）。
	diagSeen map[string]bool
}

// TemplateDiag 一条模版渲染诊断：某个片段没能求值，已按字面量原样发送。
type TemplateDiag struct {
	Tag    string // 出现问题的原文片段（如 `{{password}}`、`base64Decode(String bs)`）
	Reason string // 未求值的原因（如 `未知的模版函数: password`）
}

// newTemplateEngine 创建新的模版渲染引擎实例
func newTemplateEngine() *TemplateEngine {
	//nolint:gosec
	return &TemplateEngine{
		randSrc: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// SetDiagnoseHook 注入渲染诊断回调（线程安全；由扫描器构造时调用，不注入则静默不通报）。
func (te *TemplateEngine) SetDiagnoseHook(fn func(TemplateDiag)) {
	te.mu.Lock()
	te.diag = fn
	te.mu.Unlock()
}

// reportDiag 通报一次"片段未求值"（同一条片段只报一次，见 diagSeen）。
func (te *TemplateEngine) reportDiag(tag, reason string) {
	if tag == "" {
		return
	}
	te.mu.Lock()
	if te.diag == nil {
		te.mu.Unlock()
		return
	}
	if te.diagSeen == nil {
		te.diagSeen = make(map[string]bool, 8)
	}
	if te.diagSeen[tag] {
		te.mu.Unlock()
		return
	}
	te.diagSeen[tag] = true
	fn := te.diag
	te.mu.Unlock()

	fn(TemplateDiag{Tag: tag, Reason: reason})
}

// randWithLock 在持有引擎锁的情况下执行随机数生成
func (te *TemplateEngine) randWithLock(fn func() string) string {
	te.mu.Lock()
	defer te.mu.Unlock()
	return fn()
}

// randIntN 线程安全地生成 [0, n) 范围内的随机整数
func (te *TemplateEngine) randIntN(n int) int {
	te.mu.Lock()
	defer te.mu.Unlock()
	return te.randSrc.Intn(n)
}

// ============================================================
// TemplateContext 模版渲染上下文
// ============================================================

// TemplateContext 存储已渲染的 AdditionalParams 变量及全局会话变量（线程安全）
type TemplateContext struct {
	mu        sync.RWMutex
	vars      map[string]string
	flow      *conf.HttpCapturedFlow    // 可选：被动流量（取值/检测函数用，如 GetBody/GetJson/isJson）
	snapshots []RequestResponseSnapshot // 可选：请求步骤快照（GetRespStatus/Body/Header 用）

	// cookieJar 一次 Run() 趟次内的会话 Cookie（2026-09-20 新增）。
	//
	// 为什么需要：Go/WASM POC 用 http.Client 的 cookiejar 自动维持会话，而 yaml 引擎此前
	// **完全没有会话概念**——每步只带被动流量的 Cookie 与模版里显式写的 Cookie 头，
	// 于是"先登录、再带会话访问受保护接口"这类两步模版（原 200 个 Go 演示 POC 里的 P3 模式）
	// 第二步必然未认证，模版永远不命中（且不报错，属最难排查的静默失效）。
	//
	// 作用域刻意选在**趟次**（TemplateContext 的生命周期）：payload 枚举时每趟都是独立的
	// 一次尝试，会话不该跨趟泄漏——否则上一趟登录成功的会话会让下一趟"凭旧会话命中"，
	// 证据里的 payload 与实际生效的凭据对不上。
	cookieJar map[string]string
}

// newTemplateContext 创建空模版上下文
func newTemplateContext() *TemplateContext {
	return &TemplateContext{vars: make(map[string]string)}
}

// setCookie 记录/更新一个会话 Cookie（空名忽略；同名后写覆盖先写）
func (tc *TemplateContext) setCookie(name, value string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.cookieJar == nil {
		tc.cookieJar = make(map[string]string)
	}
	tc.cookieJar[name] = value
}

// cookiesHeader 返回当前会话 Cookie 的 "k=v; k2=v2" 形式（无会话时返回空串）
func (tc *TemplateContext) cookiesHeader() string {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	if len(tc.cookieJar) == 0 {
		return ""
	}
	names := make([]string, 0, len(tc.cookieJar))
	for k := range tc.cookieJar {
		names = append(names, k)
	}
	sort.Strings(names) // 顺序稳定：同样的会话生成同样的 Cookie 头，便于取证比对
	parts := make([]string, 0, len(names))
	for _, k := range names {
		parts = append(parts, k+"="+tc.cookieJar[k])
	}
	return strings.Join(parts, "; ")
}

// set 设置变量（线程安全）
func (tc *TemplateContext) set(key, value string) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.vars[key] = value
}

// get 获取变量（线程安全）
func (tc *TemplateContext) get(key string) (string, bool) {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	v, ok := tc.vars[key]
	return v, ok
}

// varsSnapshot 返回全部变量的快照拷贝（线程安全；供匹配阶段沿用趟次变量）
func (tc *TemplateContext) varsSnapshot() map[string]string {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	out := make(map[string]string, len(tc.vars))
	for k, v := range tc.vars {
		out[k] = v
	}
	return out
}

// setFlow 设置被动流量引用（线程安全）
func (tc *TemplateContext) setFlow(f *conf.HttpCapturedFlow) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.flow = f
}

// flowRef 获取被动流量引用（线程安全）
func (tc *TemplateContext) flowRef() *conf.HttpCapturedFlow {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	return tc.flow
}

// setSnapshots 设置请求步骤快照（线程安全）
func (tc *TemplateContext) setSnapshots(snaps []RequestResponseSnapshot) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	tc.snapshots = snaps
}

// snapshotsRef 获取请求步骤快照（线程安全）
func (tc *TemplateContext) snapshotsRef() []RequestResponseSnapshot {
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	return tc.snapshots
}

// ============================================================
// 核心渲染逻辑
// ============================================================

// ParseAdditionalParams 解析并渲染 AdditionalParams 字段中定义的变量
//
// 格式:
//
//	$varName=表达式
//
// 示例:
//
//	$token={{randAlphaNum16}}
//	$path=/api/{{randNum4}}
//	$ip={{regexExtract:$_resp_0_body:\d+\.\d+\.\d+\.\d+:0}}
//
// 变量在后续请求中可通过 $varName 引用。
func (te *TemplateEngine) ParseAdditionalParams(raw string, ctx *TemplateContext) error {
	if raw == "" {
		return nil
	}
	matches := additionalParamPattern.FindAllStringSubmatch(raw, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		varName := strings.TrimSpace(m[1])
		expr := strings.TrimSpace(m[2])
		rendered, err := te.Render(expr, ctx)
		if err != nil {
			return fmt.Errorf("渲染附加参数 $%s 失败: %w", varName, err)
		}
		ctx.set(varName, rendered)
	}
	return nil
}

// Render 渲染模版字符串
//
// 渲染顺序（编程语言风格裸函数调用 + 旧 {{...}} 冒号语法并存）:
//  1. 裸函数调用 func(args)：跳过 {{...}} 块；参数中的 $varName 由 resolveArg 解析，
//     支持多层括号嵌套 func(func2(func3(...)))
//  2. 将 {{...}} 块外部的 $varName 替换为上下文变量值
//  3. 将 {{funcName}} / {{funcName:args...}} / {{funcName(args)}} 替换为函数执行结果
//     （函数内部的 $varName 参数由各处理器通过 resolveArg 自行解析，
//     避免多值/含冒号的变量值破坏参数分割）
//
// 「求不了值怎么办」的统一口径（2026-10-15 明确，见 render 第三步）：
//   - **不认识的写法**（nuclei 的 {{变量}} 占位符、载荷正文里的花括号）→ 按字面量原样发出 + 一条告警；
//   - **认识的语法写错了**（{{regexExtract:$body:...}} 的正则编译失败、参数个数不对）→ 照旧报错。
//
// 这条线划在"谁拥有这段文本的语义"上：引擎认识的语法写错是模版缺陷，必须被作者发现；
// 不认识的写法无法与 payload 正文区分，报错只会让整份 POC 失效（用户实测的静默失效来源）。
func (te *TemplateEngine) Render(tpl string, ctx *TemplateContext) (string, error) {
	return te.render(tpl, ctx, false)
}

// RenderPayload 渲染 **payload 文本**（RequestConfig.Payloads 的每一项）。
//
// 与 Render 的两点差别（payload 是**数据**，尽可能少改写）：
//  1. `{{...}}` 里未注册的函数名按字面量保留，**且不通报诊断**——payload 里的花括号本来就是数据
//     （SSTI 的标准探测串 `{{7*7}}`、`{{7*'7'}}`），通报会把任务日志刷满；
//  2. 不做"调用式写法" {{func(args)}} 的求值（见 render 3a）——那会改写攻击载荷本身。
//
// 为什么必须区分：按普通 Render 处理 `{{7*7}}` 会抛"未知的模版函数: 7*7"，
// 导致**整步请求失败**：该模版在所有目标上都静默不命中（实测 `vuln-go-1505` SSTI 模版就是这样被拦下的）。
//
// 同时保留正常能力：payload 里主动写的**已注册**函数（`{{randStr}}`、`{{randInt:1:100}}`）
// 照常求值——那是用户显式使用模板功能的写法；未注册的才当字面量。
// 已知函数的**参数错误**（如 `{{randInt:abc}}`）仍按显式语法缺陷处理：报错并中断该步。
func (te *TemplateEngine) RenderPayload(tpl string, ctx *TemplateContext) (string, error) {
	return te.render(tpl, ctx, true)
}

// render 渲染主体。tolerateUnknownFunc 为 true 时，未注册的 {{函数}} 原样保留（见 RenderPayload）。
func (te *TemplateEngine) render(tpl string, ctx *TemplateContext, tolerateUnknownFunc bool) (string, error) {
	if tpl == "" {
		return tpl, nil
	}

	// 第一步: 裸函数调用 func(args)（编程语言风格，跳过 {{...}} 块与 JSP/PHP 代码块）
	// 裸函数的**返回值同样做哨兵转义**（protectOutput=true）：返回值是数据——
	// 例如 `$tpl=regexExtract(GetRespBody(0), value="([^"]+)", 1)` 提取到的值可能就是 `{{7*7}}`，
	// 不转义的话第三步会把它当模板函数求值 → 报"未知的模版函数" → 整步请求失败。
	// （参数解析路径不转义，见 resolveTemplateArg —— 参数要交给函数处理器原样使用。）
	result, err := te.evalBareCallsInTemplate(tpl, ctx, true)
	if err != nil {
		return "", err
	}

	// 第二步: 仅替换 {{...}} 块外部的 $varName
	// 注意：**只对替换进来的变量值**做哨兵转义（在 replaceContextVarsOutside 内完成）——
	// 变量值是要原样发出去的数据（payload/提取到的 token/响应片段），里面的 `{{...}}` 是内容
	// 而不是模板语法；模版作者自己写在模版里的 `{{...}}` 必须留给第三步求值。
	result = te.replaceContextVarsOutside(result, ctx)

	// 第三步: 替换模版函数 {{...}}（此时只剩模版作者自己写的块）
	//
	// 2026-10-15 口径（用户实测报障）：「**不认识的**花括号写法」不再让整步请求失败，一律按字面量
	// 原样发出并通报一条任务日志告警。原因是模版作者（含 AI 导入的 nuclei/第三方语料转写）常写
	// "变量占位符"风格的花括号，而本引擎没有那种变量语法：
	//
	//	{{password}} / {{cookiepre}} / {{VIEWSTATE}} / {{Cookie}}   → 未注册的函数名（本引擎不认识）
	//	{{base64("../../public/edit/x.jsp")}}                      → 调用式写法（认识 → 见 3a 求值）
	//	{{base64(echo(system("whoami"));)}}                        → 别人的模板语法（参数不是模板值 → 原样发）
	//	{{7*7}}（SSTI 载荷，走 RenderPayload）                      → 载荷正文，本就该原样发
	//
	// 旧行为是抛错 → executeRequest 失败 → 该 POC 在所有目标上**永不命中**（静默失效），
	// 且一次任务能刷出成千上万条失败日志（用户实测单任务 102812 行）。现在的口径：
	// 「认识的语法照常求值（写错了就报错）；不认识的语法原样发出去 + 留一条告警」。
	// 模版库里的这类写法由 builtinCveTemplates_test.go 在 CI 侧把关（运行期宽松、构建期严格）。
	var renderErr error
	// 2026-11-21 新增：模版字段（非 payload）做多趟求值。
	// 转写语料里存在嵌套花括号（{{md5({{num}})}}、{{md5({{randNum4}})}}）：单趟正则只能命中
	// 最内层 {{num}}，外层 {{md5(999999)}} 会原样留在结果里——既不生效也不告警（静默失效）。
	// 多趟逐层求值直到没有片段被替换（未知片段按字面量保留 → 不会死循环；上限兜底）。
	// payload 模式保持单趟：payload 里的 {{...}} 是数据，多趟会在第二趟把外层当函数求值，
	// 改坏攻击载荷本身（SSTI 的 {{7*7}} 就在载荷里，绝不能动）。
	maxPasses := 1
	if !tolerateUnknownFunc {
		maxPasses = maxBraceRenderPasses
	}
	for pass := 0; pass < maxPasses && renderErr == nil; pass++ {
		var replaced int
		result, replaced, renderErr = te.renderBracesOnce(result, ctx, tolerateUnknownFunc)
		if renderErr != nil || replaced == 0 {
			break
		}
	}
	if renderErr != nil {
		return "", renderErr
	}
	return restoreBraces(result), nil
}

// maxBraceRenderPasses 嵌套花括号的多趟求值上限（模版字段路径）。实际层数不会超过 3~4 层，
// 上限只是防御性兜底——每趟只要没有片段被替换就会提前停。
const maxBraceRenderPasses = 5

// renderBracesOnce 渲染主体（原 render 第三步）：单趟扫描替换所有 {{...}} 片段。
// 返回替换发生的片段数（含求值成功与"按字面量保留"的区分：字面量保留不计入替换数，
// 这样多趟循环在剩余片段全部不可求值时会自然停止）与错误。
func (te *TemplateEngine) renderBracesOnce(result string, ctx *TemplateContext, tolerateUnknownFunc bool) (string, int, error) {
	var renderErr error
	replaced := 0
	result = templateVarPattern.ReplaceAllStringFunc(result, func(match string) string {
		if renderErr != nil {
			return match
		}
		inner := strings.TrimSpace(match[2 : len(match)-2])

		// 3a. 调用式写法 {{func(args)}}：nuclei 风格，等价于本引擎的裸调用 func(args)。
		// 只在**模版字段**（非 payload）里求值：payload 是攻击载荷，里面的 {{...}} 是数据不是语法
		//（SSTI 的 {{7*7}} 就是典型），对载荷做任何"聪明"的替换都可能改坏攻击载荷本身。
		if !tolerateUnknownFunc {
			if val, ok, err := te.evalCallInBraces(inner, ctx); ok {
				if err != nil {
					te.reportDiag(match, err.Error())
					return match
				}
				replaced++
				return protectBraces(val)
			}
		}

		// 3b. 标识符形似的未知名字：先查上下文变量（2026-11-19 新增）。
		// nuclei 语料大量使用 payloads/variables 定义的变量占位符（{{path}}、{{token}}、
		// {{username}}…），转写模版会把它们落成引擎的 PayloadVar / $var= 附加参数 ——
		// 名字对得上就直接取上下文值（数据语义，哨兵转义）；查不到才走 evalFunction 的
		// "未知的模版函数"字面量+告警路径。{{7*7}} 这类非标识符写法不进这里，SSTI 载荷安全。
		if val, ok := te.lookupCtxVar(inner, ctx); ok {
			replaced++
			return protectBraces(val)
		}

		// 3c. 目标侧模板注入语法静默放行（2026-11-22 联调）：
		// 调用式形态但函数未注册、且参数明显不是"模板值"（带嵌套括号/分号/路径反斜杠等
		// 代码形态文本）的片段，是载荷正文里**目标侧模板引擎/命令语法**——按字面量原样发出
		// 本来就是设计语义（如 {{base64(echo(system("whoami"));)}}、{{file(C:\...\4.ser)}}、
		// {{gzip(file(fine10.bin))}}），不再发"模版片段未求值"告警刷任务日志。
		// 未注册函数但参数是规整模板值（引号字面量等，如 {{generate_java_gadget("...","...")}}）
		// 仍保留告警——那是"引擎没实现的 nuclei 函数"，值得让模版作者看见。
		if isTargetSideCallSyntax(inner, te) {
			return match
		}

		val, err := te.evalFunction(inner, ctx)
		if err != nil {
			// 未注册的函数名：payload 场景（tolerateUnknownFunc）本来就按字面量保留，
			// 是其设计语义（{{7*7}}），**不通报**以免刷屏；模版字段则通报一条告警。
			if isUnknownTemplateFunc(err) {
				if !tolerateUnknownFunc {
					te.reportDiag(match, err.Error())
				}
				return match
			}
			renderErr = fmt.Errorf("渲染模版函数 %s 失败: %w", match, err)
			return match
		}
		replaced++
		// 函数返回值是数据不是模板语法（2026-11-21 从裸返回改为保护转义）：
		// 返回值里若带 {{...}}（如 regexExtract 提到的 SSTI 回显），不转义的话多趟渲染的
		// 下一趟会把它当模板函数求值——改坏数据且产生假告警。
		return protectBraces(val)
	})
	return result, replaced, renderErr
}

// evalCallInBraces 求值"调用式写法" {{func(args)}}（nuclei 风格，本引擎原生语法是 {{func:args}}）。
//
// 返回 (值, 是否按调用式处理, 错误)：
//   - ok=false 表示 inner 不是调用式写法（或不是已注册函数）→ 调用方继续走 {{func:args}} 路径；
//   - ok=true, err!=nil 表示确实是引擎自己的函数调用，但求值失败（如 base64 解码失败）→ 由调用方通报并原样保留。
//
// 为什么要求"参数必须是模板值"（callInBracesArgsAreValues）：
// 载荷里出现 `{{base64(echo(system("whoami"));)}}` 这类**目标侧模板引擎**的注入语法是常态
// （实测 vuln-Tss-2719，心阅系统的命令执行 POC 就长这样）。这种写法必须原样发出去，
// 一旦被我们当成自己的 base64() 求值，载荷就被改坏了 —— 而且改坏之后同样不报错、只表现为不命中。
// 参数是"模板值"（引号字面量 / $变量 / 数字 / 已注册函数嵌套调用）才认定为本引擎的调用式写法。
func (te *TemplateEngine) evalCallInBraces(inner string, ctx *TemplateContext) (string, bool, error) {
	openIdx := strings.IndexByte(inner, '(')
	if openIdx <= 0 {
		return "", false, nil
	}
	name := strings.TrimSpace(inner[:openIdx])
	if !te.isKnownTemplateFunc(name) {
		return "", false, nil
	}
	argsStr, end, ok := parseBalancedParens(inner, openIdx)
	if !ok || strings.TrimSpace(inner[end:]) != "" {
		// 尾随内容（如 `base64(...));`）说明这不是一个完整的函数调用 → 交给调用方原样保留
		return "", false, nil
	}
	if !callInBracesArgsAreValues(argsStr) {
		return "", false, nil
	}
	val, err := te.evalTemplateCall(name, argsStr, ctx)
	if err != nil {
		return "", true, err
	}
	return val, true, nil
}

// isTargetSideCallSyntax 判断一个 {{...}} 内的表达式是否为"目标侧语法"的调用形态
// （2026-11-22 联调新增，见 renderBracesOnce 3c）：
//   - 函数名未注册，且
//   - 参数里出现代码形态文本（嵌套括号调用 echo(system(...))、分号结尾、路径反斜杠、
//     未闭合括号等）——即 callInBracesArgsAreValues 判否或括号不配平/带尾随内容。
//
// 这类写法是 nuclei/第三方语料在**载荷正文**里留下的目标侧模板引擎语法或不可移植的
// 本地文件引用，按字面量原样发出是既有设计语义（evalCallInBraces 的"参数必须是模板值"
// 护栏），不应再产生"模版片段未求值"告警。返回 false 时调用方走原告警路径。
func isTargetSideCallSyntax(inner string, te *TemplateEngine) bool {
	colonIdx := strings.IndexByte(inner, ':')
	parenIdx := strings.IndexByte(inner, '(')
	// 冒号式是本引擎原生语法（{{funcName:args}}）：函数名在第一个冒号前。
	// 已注册函数（含正则参数带括号的 {{regexExtract:$b0:([a-z0-9]+):1}} 形态）绝不是
	// 目标侧语法——冒号先于括号出现且名字已注册时必须放行走原求值/告警路径
	//（2026-11-22 联调修正：否则正则里的括号会被误判成"调用形态"导致片段静默不替换）。
	if colonIdx >= 0 && (parenIdx < 0 || colonIdx < parenIdx) {
		return false // 冒号式（已注册或未注册）都走原路径
	}
	if parenIdx <= 0 {
		return false // 非调用形态（纯标识符/普通表达式），走原路径
	}
	name := strings.TrimSpace(inner[:parenIdx])
	// 调用式形态判定（已注册与未注册名共用）：凡 evalCallInBraces 的护栏会拒绝的形态
	// （括号不配平 / 尾随内容 / 参数不是模板值），就是目标侧/第三方语法——按字面量原样
	// 发出本来就是设计语义，静默放行不再告警。只有"参数是规整模板值"的未注册名
	// （引擎没实现的 nuclei 函数，如 generate_java_gadget("...","...")）保留告警。
	argsStr, end, ok := parseBalancedParens(inner, parenIdx)
	if !ok {
		return true // 括号不配平：模板注入语法常态（如嵌套的目标侧表达式）
	}
	if strings.TrimSpace(inner[end:]) != "" {
		return true // 尾随内容（如 `...);`）：echo(system("whoami")); 形态
	}
	if te.isKnownTemplateFunc(name) {
		// 已注册名 + 护栏拒绝（参数非模板值）→ 目标侧语法（如 {{base64(echo(system("whoami"));)}}），
		// 静默放行；参数是规整模板值时 evalCallInBraces 已经求值成功，根本不会走到这里。
		return !callInBracesArgsAreValues(argsStr)
	}
	return !callInBracesArgsAreValues(argsStr)
}

// callInBracesArgsAreValues 判断调用式写法的每个参数是否都是"模板值"：
// 引号字符串字面量、$变量、数字、已注册函数的嵌套调用、裸标识符（上下文变量或字面量文本）、
// 以及以上任意组合的顶层 + 拼接表达式（nuclei 语料：{{base64(username + ':' + password)}}）。
// 只要出现一个裸文本参数（如 JSP/PHP 代码片段 `echo(system("whoami"));`——带括号/分号
// 的复合文本），就判定"这不是模板语法"。
func callInBracesArgsAreValues(argsStr string) bool {
	args := splitTopArgs(argsStr, ",")
	if len(args) == 0 {
		return true // 无参调用 {{func()}}
	}
	for _, a := range args {
		if !isTemplateValueExpr(strings.TrimSpace(a)) {
			return false
		}
	}
	return true
}

// isTemplateValueExpr 判断单个参数是否为"模板值"表达式
// （引号字面量 / $变量 / 数字 / 裸标识符 / 已注册函数嵌套调用 / 它们的顶层 + 拼接）。
func isTemplateValueExpr(a string) bool {
	switch {
	case a == "":
		return false
	case isQuotedLiteral(a):
		return true
	case strings.HasPrefix(a, "$"):
		return true
	case isNumericLiteral(a):
		return true
	case isIdentOnly(a):
		// 裸标识符：定义过的上下文变量（取值）或未定义的字面量文本（按字面量处理）都算模板值。
		// 目标侧模板引擎的注入语法（echo(system("whoami")) 等）带括号/运算符，进不了这条。
		return true
	case isRegisteredNestedCall(a):
		return true
	}
	// 顶层 + 拼接：每段都必须是模板值
	if parts, ok := splitTopConcat(a); ok {
		for _, p := range parts {
			if !isTemplateValueExpr(p) {
				return false
			}
		}
		return true
	}
	return false
}

// isNumericLiteral 判断是否纯数字字面量（允许负号与小数点）
func isNumericLiteral(s string) bool {
	if s == "" {
		return false
	}
	dot := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] >= '0' && s[i] <= '9':
		case s[i] == '-' && i == 0:
		case s[i] == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return true
}

// isRegisteredNestedCall 判断参数是否为"已注册函数的完整嵌套调用"（如 GetRespBody(0)）
func isRegisteredNestedCall(s string) bool {
	openIdx := strings.IndexByte(s, '(')
	if openIdx <= 0 {
		return false
	}
	name := strings.TrimSpace(s[:openIdx])
	if !isIdentOnly(name) {
		return false
	}
	if _, ok := customFuncs[name]; ok {
		return true
	}
	if _, ok := builtinFuncs[name]; ok {
		return true
	}
	return false
}

// isIdentOnly 判断字符串是否为纯标识符（字母/数字/下划线，首字符非数字）
func isIdentOnly(s string) bool {
	if s == "" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}

// 转义编码（2026-11-07 重设计，替代旧"裸哨兵"方案）：
//
// 旧方案把 `{{`/`}}` 换成裸 \x01\x02 哨兵、渲染结束整串替换还原——隐含假设"payload/URL/
// 响应体里出现 \x01\x02 的概率可忽略"，对二进制载荷不成立：gzip 输出几乎必含 0x01/0x02，
// 实测 Barracuda ESG CVE-2026-116606 模版（hexDecode 渲染 tar 报文）被改坏且不报任何错。
//
// 新方案 = 转义编码：受保护值经 protectBraces 把 0x01 / 0x02 / '{' / '}' 换成 \x01 前导的
// 两字节转义序列——编码结果**不含任何花括号**（模板函数正则不可能命中受保护值），且 0x01
// 只作为转义前导出现；渲染结束后 restoreBraces 统一解码，任意二进制逐字节无损。
//
// 正确性依据：YAML 规范禁止标量含原始控制字符（本仓 yamlBinaryBody_test.go 同口径记录），
// 模板/载荷**作者文本**不可能出现 \x01~\x05——渲染结果里的 \x01 只能来自引擎插入的受保护值，
// 全局解码安全。未配对的 \x01 前导按原字节保留（兜底，理论不可达）。
const (
	braceEscapeLead   = "\x01" // 转义前导
	braceEscapeRaw01  = "\x02" // 前导 + 本字节 = 原始 0x01
	braceEscapeRaw02  = "\x03" // 前导 + 本字节 = 原始 0x02
	braceEscapeLBrace = "\x04" // 前导 + 本字节 = 原始 '{'
	braceEscapeRBrace = "\x05" // 前导 + 本字节 = 原始 '}'
)

// protectBraces 把受保护值（变量值 / 模板函数返回值）转成"渲染安全"编码：
// 值内的 0x01 / 0x02 / '{' / '}' 全部换成 \x01 前导转义序列，渲染结束由 restoreBraces 解码。
func protectBraces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case 0x01:
			b.WriteString(braceEscapeLead + braceEscapeRaw01)
		case 0x02:
			b.WriteString(braceEscapeLead + braceEscapeRaw02)
		case '{':
			b.WriteString(braceEscapeLead + braceEscapeLBrace)
		case '}':
			b.WriteString(braceEscapeLead + braceEscapeRBrace)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// restoreBraces 解码渲染结果中的全部转义序列（渲染结束后调用）。
func restoreBraces(s string) string {
	if !strings.Contains(s, braceEscapeLead) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == braceEscapeLead[0] && i+1 < len(s) {
			switch s[i+1] {
			case braceEscapeRaw01[0]:
				b.WriteByte(0x01)
				i++
				continue
			case braceEscapeRaw02[0]:
				b.WriteByte(0x02)
				i++
				continue
			case braceEscapeLBrace[0]:
				b.WriteByte('{')
				i++
				continue
			case braceEscapeRBrace[0]:
				b.WriteByte('}')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// unknownTemplateFuncPrefix evalFunction 对未注册函数返回的错误前缀（见 evalFunction 实现）
const unknownTemplateFuncPrefix = "未知的模版函数"

// isUnknownTemplateFunc 判断渲染错误是否属于"函数名未注册"
func isUnknownTemplateFunc(err error) bool {
	return err != nil && strings.HasPrefix(err.Error(), unknownTemplateFuncPrefix)
}

// lookupCtxVar 尝试把一个"标识符形似的未知 {{名字}}"解析成上下文变量（见 render 3b）。
// 仅当名字是纯标识符、不是已注册函数、且 ctx 里真的存在同名变量时才算解析成功——
// 三者缺一都返回 ok=false，交回"字面量+告警"路径（不能把没定义的变量偷偷变成空串）。
func (te *TemplateEngine) lookupCtxVar(inner string, ctx *TemplateContext) (string, bool) {
	name := strings.TrimSpace(inner)
	if ctx == nil || !isIdentOnly(name) || te.isKnownTemplateFunc(name) {
		return "", false
	}
	val, ok := ctx.get(name)
	if !ok {
		return "", false
	}
	return val, true
}

// replaceContextVarsOutside 仅替换 {{...}} 块外部的 $varName 引用
// {{...}} 块内部的 $varName 由函数处理器自行解析（防止含冒号的变量值破坏参数分割）
//
// 替换进来的**变量值**会先做哨兵转义（protectBraces）：变量值是要原样发出去的数据
// （payload、提取到的 token、响应片段），里面的 `{{...}}` 是内容而不是模板语法。
// 不转义的话，紧随其后的"替换 {{函数}}"步骤会把 SSTI 的 `{{7*7}}` 当模板函数求值 →
// 报"未知的模版函数"→ 整步请求失败（模版静默不命中）。模版作者**自己写的** `{{...}}`
// 不受影响（它们不在变量值里），照常求值。
func (te *TemplateEngine) replaceContextVarsOutside(s string, ctx *TemplateContext) string {
	if ctx == nil {
		return s
	}

	// 变量值替换：命中即哨兵转义后写入（渲染结束由 restoreBraces 还原）
	replaceVars := func(seg string) string {
		return contextVarPattern.ReplaceAllStringFunc(seg, func(m string) string {
			if val, ok := ctx.get(m[1:]); ok {
				return protectBraces(val)
			}
			return m
		})
	}

	locs := templateVarPattern.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return replaceVars(s)
	}

	var result strings.Builder
	lastEnd := 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		result.WriteString(replaceVars(s[lastEnd:start]))
		result.WriteString(s[start:end]) // 保留 {{...}} 块原样
		lastEnd = end
	}
	if lastEnd < len(s) {
		result.WriteString(replaceVars(s[lastEnd:]))
	}
	return result.String()
}

// evalFunction 派发单个模版函数到对应处理器
// expr: {{...}} 内的完整表达式，如 "regexExtract:$body:\d+:0"
func (te *TemplateEngine) evalFunction(expr string, ctx *TemplateContext) (string, error) {
	colonIdx := strings.IndexByte(expr, ':')
	var funcName, rawArgs string
	if colonIdx < 0 {
		funcName = strings.TrimSpace(expr)
		rawArgs = ""
	} else {
		funcName = strings.TrimSpace(expr[:colonIdx])
		rawArgs = expr[colonIdx+1:]
	}
	return te.evalFunctionRaw(funcName, rawArgs, ctx)
}

// evalFunctionRaw 按函数名 + 原始参数派发到对应处理器（用户自定义函数优先）
func (te *TemplateEngine) evalFunctionRaw(funcName, rawArgs string, ctx *TemplateContext) (string, error) {
	if handler, ok := customFuncs[funcName]; ok {
		return handler(rawArgs, te, ctx)
	}
	if handler, ok := builtinFuncs[funcName]; ok {
		return handler(rawArgs, te, ctx)
	}
	return "", fmt.Errorf("未知的模版函数: %s", funcName)
}

// ============================================================
// 参数解析辅助函数（供函数处理器使用）
// ============================================================

// resolveArg 解析单个函数参数
// 若 arg 以 "$" 开头则从上下文取值，否则返回原始字符串
func resolveArg(arg string, ctx *TemplateContext) string {
	arg = strings.TrimSpace(arg)
	if ctx != nil && strings.HasPrefix(arg, "$") {
		if val, ok := ctx.get(arg[1:]); ok {
			return val
		}
	}
	return arg
}

// splitArgsN 将 rawArgs 切分为参数：
//   - 裸函数调用路径（rawArgs 含 \x01，由 evalTemplateCall 重组）：按 \x01 切分，
//     避免解析后的参数值含逗号/冒号导致的歧义
//   - 旧冒号/逗号语法：按顶层 ":" 或 "," 切分（尊重引号与括号嵌套）
//
// n<=0 时不限制分割次数；n>0 时最多分割 n-1 次（最后一段保留剩余内容含分隔符）
func splitArgsN(rawArgs string, n int) []string {
	if rawArgs == "" {
		return nil
	}
	if strings.ContainsRune(rawArgs, 0x01) {
		if n <= 0 {
			return strings.Split(rawArgs, "\x01")
		}
		return strings.SplitN(rawArgs, "\x01", n)
	}
	if n <= 0 {
		return splitTopArgs(rawArgs, ":,")
	}
	return splitTopArgsN(rawArgs, ":,", n)
}

// ============================================================
// 裸函数调用解析（编程语言风格 func(args)，支持多层括号嵌套）
// ============================================================

// isKnownTemplateFunc 判断函数名是否已注册（内置或自定义）
func (te *TemplateEngine) isKnownTemplateFunc(name string) bool {
	if _, ok := customFuncs[name]; ok {
		return true
	}
	_, ok := builtinFuncs[name]
	return ok
}

// evalBareCallsInTemplate 扫描文本中的裸函数调用 func(args) 并求值替换
// 仅处理已注册的函数名（避免误解析普通文本/URL/正则中的括号）
// 跳过 {{...}} 模板块（由后续阶段处理）与 JSP/PHP 代码块（见下）
// 参数中的 $varName 通过 resolveArg 解析，支持嵌套函数调用 func2(func3(...))
//
// 【2026-09-20 修复】不再把"成员方法调用"当成模板函数：函数名前面是 '.' 时一律跳过。
// 真实事故（写 Struts2 S2-045 模版时踩到）：OGNL payload 里的
// "@java.lang.System@getProperty('os.name').toLowerCase().contains('win')" 中的
// ".contains(" 与内置模板函数 contains 同名，被求值替换成 "false"，
// payload 被静默改坏（目标收到的是非法 OGNL，漏洞永远打不出来，且没有任何报错）。
// 判据：模板函数的调用形式是 func(...)，前面是空白/引号/行首等分隔符；
// 前面是 '.'（或标识符字符）说明这是 obj.method(...) —— 属于 payload 正文，必须原样保留。
//
// 【2026-10-15 补强一】JSP/PHP 代码块（`<%…%>`、`<?php…?>`）整体原样保留，块内一律不求值。
// 真实事故：`vuln-Tss-0951`（JSP 木马上传）的载荷正文是 Java 源码，
// 里面有 `md5(pass+xc)`、`base64Decode(String bs)` 这类**与内置函数同名**的普通方法调用：
// 前者被求值替换成一段 md5 值、后者 base64 解码失败 —— 两条路都把 JSP 源码改坏，
// 而"改坏"不会报错，只表现为该 POC 永不命中。代码块边界是此刻唯一可靠的判据。
//
// 【2026-10-15 边界：显式调用写错仍然报错】代码块**之外**的裸调用求值失败依旧中断该步
// （返回 error，由 executeRequest 报 TaskError）——那是模版作者显式写的引擎调用写错了，
// 必须被发现。既有的两条护栏都依赖这一点：`hexDecode(504b030)` 奇数长度必须报错
// （静默发半个字节会让整个请求体错位，见 yamlBinaryBody_test.go）、
// `{{randInt:abc}}` 这类参数错误同理。**代码块护栏与"字面量兜底"是两条不同的判据**：
// 前者是"这段文本不是模版语法"（不求值），后者是"这段文本是模版语法但写错了"（必须报错）。
//
// protectOutput 为 true 时，函数**返回值**里的 {{/}} 会做哨兵转义（见 render 的说明）：
// 返回值是数据而不是模板语法。参数解析路径（resolveTemplateArg）传 false。
func (te *TemplateEngine) evalBareCallsInTemplate(s string, ctx *TemplateContext, protectOutput bool) (string, error) {
	var sb strings.Builder
	var evalErr error
	i := 0
	for i < len(s) {
		// 跳过 JSP/PHP 代码块（原样保留，块内不识别任何模版语法）
		if end, ok := codeBlockEnd(s, i); ok {
			sb.WriteString(s[i:end])
			i = end
			continue
		}
		// 跳过 {{...}} 模板块（原样保留，稍后由 {{}} 阶段处理）
		if s[i] == '{' && i+1 < len(s) && s[i+1] == '{' {
			if end := strings.Index(s[i+2:], "}}"); end >= 0 {
				sb.WriteString(s[i : i+2+end+2])
				i = i + 2 + end + 2
				continue
			}
		}
		if isIdentStart(s[i]) && !isMemberAccessAt(s, i) {
			j := i + 1
			for j < len(s) && isIdentPart(s[j]) {
				j++
			}
			name := s[i:j]
			// 目标侧代码同名函数（base64_decode/base64_encode…）在裸文本里一律当正文：
			// 这些名字是 PHP/Java 载荷正文的高频函数名，裸写的 base64_decode($_GET['cmd'])
			// 必须原样保留（2026-11-19 实测结论）；{{}} 内的调用式写法不受此限——
			// 由 evalCallInBraces 的"参数必须是模板值"护栏单独区分。
			if _, blocked := targetCodeFuncNames[name]; !blocked {
				if j < len(s) && s[j] == '(' && te.isKnownTemplateFunc(name) {
					argsStr, end, ok := parseBalancedParens(s, j)
					if ok {
						val, err := te.evalTemplateCall(name, argsStr, ctx)
						if err != nil {
							if evalErr == nil {
								evalErr = fmt.Errorf("渲染裸函数调用 %s(%s) 失败: %w", name, argsStr, err)
							}
							sb.WriteString(s[i:end]) // 保留原文，继续扫描
							i = end
							continue
						}
						if protectOutput {
							val = protectBraces(val)
						}
						sb.WriteString(val)
						i = end
						continue
					}
				}
			}
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String(), evalErr
}

// codeBlockEnd 判断 s[i:] 起始处是否为 JSP/PHP 代码块的开标记，是则返回该代码块的结束位置
// （含结束标记），否则 ok=false。未闭合（找不到 `%>` / `?>`）时按"不是代码块"处理——
// 宁可继续按普通文本处理，也不要把后面整段文本一并吞掉。
func codeBlockEnd(s string, i int) (int, bool) {
	if i+1 >= len(s) || s[i] != '<' {
		return 0, false
	}
	var closeTag string
	switch {
	case s[i+1] == '%': // JSP：<% ... %> / <%= ... %>
		closeTag = "%>"
	case strings.HasPrefix(s[i:], "<?"): // PHP：<?php ... ?> / <?= ... ?> / 短标记 <? ... ?>
		closeTag = "?>"
	default:
		return 0, false
	}
	if rel := strings.Index(s[i:], closeTag); rel >= 0 {
		return i + rel + len(closeTag), true
	}
	return 0, false
}

// isMemberAccessAt 判断位置 i 的标识符是否属于成员访问（obj.method）或命名空间访问
// （@java.lang.System@...），这类标识符是 payload 正文而不是模板函数调用。
func isMemberAccessAt(s string, i int) bool {
	if i <= 0 {
		return false
	}
	switch s[i-1] {
	case '.', '@', ':', '$':
		return true
	}
	// 前一个字符是标识符字符：说明当前标识符只是更长标识符的后半段
	// （如 "myContains(" 中的 "contains"），也不是模板调用
	return isIdentPart(s[i-1])
}

// evalTemplateCall 求值一个裸函数调用 name(args)：
//  1. 按顶层逗号切分参数
//  2. 逐个解析（引号去壳 + $var 解析 + 递归求值嵌套调用）
//  3. 以 \x01 连接后交给处理器（splitArgsN 按 \x01 切分，避免解析后的参数值含逗号/冒号导致歧义）
func (te *TemplateEngine) evalTemplateCall(name, argsStr string, ctx *TemplateContext) (string, error) {
	rawArgs := splitTopArgs(argsStr, ",")
	resolved := make([]string, len(rawArgs))
	for i, a := range rawArgs {
		resolved[i] = resolveTemplateArg(a, te, ctx)
	}
	return te.evalFunctionRaw(name, strings.Join(resolved, "\x01"), ctx)
}

// resolveTemplateArg 解析裸函数调用的单个参数：
//   - 内嵌 {{...}} → 先按模版语义展开内层再交给当前调用（md5({{num}}) 的作者意图是
//     md5(999999)，不先展开会把字面量 "{{num}}" 哈希掉——2026-11-21 在线联调实测踩中：
//     请求里注入 md5("{{num}}") 的哈希、匹配侧却算 md5("999999")，永不对齐）
//   - 引号字符串字面量 → 去引号
//   - $varName → 从上下文取值
//   - 顶层 + 拼接表达式 → 逐段解析后拼接（nuclei 语料：base64(username + ':' + password)）
//   - 裸标识符 → 上下文里定义过就取值（PayloadVar / $var= 附加参数）；
//     没定义按字面量文本处理（与裸调用路径的既有行为一致：md5(tsconv4) 的 tsconv4
//     不是定义过的变量时按字符串 "tsconv4" 哈希）——好过把 {{md5(num)}} 原样发给目标
//   - 含嵌套函数调用 → 递归求值（返回普通值）
//   - 其他字面量（数字/文本）→ 原样
func resolveTemplateArg(arg string, te *TemplateEngine, ctx *TemplateContext) string {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return ""
	}
	// 内嵌 {{...}} 块先展开（仅模版字段路径会走到这里；payload 的 {{...}} 块在
	// evalBareCallsInTemplate 里被整体跳过，进不了本函数，SSTI 载荷不受影响）。
	if strings.Contains(arg, "{{") {
		if rendered, err := te.render(arg, ctx, false); err == nil {
			arg = rendered
		}
	}
	if isQuotedLiteral(arg) {
		if inner, ok := unquoteArg(arg); ok {
			return inner
		}
	}
	if strings.HasPrefix(arg, "$") {
		return resolveArg(arg, ctx)
	}
	// nuclei 风格的字符串拼接（2026-11-21 新增）：username + ':' + password。
	// 语料里授权头/注入载荷大量使用这种写法（{{base64(username + ':' + password)}}），
	// 此前整段参数不满足"模板值"判定 → 调用式求值被跳过 → 函数名被当成未知 → 原样发送。
	//
	// ⚠️ 必须先校验每个操作数都是模板值形态，否则会把"参数文本里恰好含 +"的普通内容
	// 误当拼接切碎——实测踩中两例：正则参数 `dt:'([^']+)'` / `value="([^"]+)"` 的
	// 字符类里带 +（引号配对歧义导致误切），`unquote(\d+\w)` 的转义串带 +。
	// 校验失败就走老路径原样解析，不吞任何既有语义。
	if parts, ok := splitTopConcat(arg); ok {
		concatOK := true
		for _, p := range parts {
			if !isTemplateValueExpr(p) {
				concatOK = false
				break
			}
		}
		if concatOK {
			var sb strings.Builder
			for _, p := range parts {
				sb.WriteString(resolveTemplateArg(p, te, ctx))
			}
			return sb.String()
		}
	}
	// 裸标识符：上下文变量优先，未定义按字面量文本（见函数头注释）
	if isIdentOnly(arg) {
		if ctx != nil {
			if v, ok := ctx.get(arg); ok {
				return v
			}
		}
		return arg
	}
	if v, err := te.evalBareCallsInTemplate(arg, ctx, false); err == nil {
		return v
	}
	return arg
}

// splitTopConcat 把参数按顶层 + 号切成拼接段（引号内与括号内的 + 不切分）。
// 只在"至少出现一个顶层 +"且每段非空时返回 ok=true——单个操作数、一元/连续 +
// （如 `a++b`、`+a`）都不算拼接表达式，交回其它解析路径。
func splitTopConcat(s string) ([]string, bool) {
	if !strings.Contains(s, "+") {
		return nil, false
	}
	var parts []string
	depth := 0
	inQuote := byte(0)
	last := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote != 0:
			if c == '\\' && i+1 < len(s) {
				i++ // 转义符连同下一个字节一起跳过
			} else if c == inQuote {
				inQuote = 0
			}
		case c == '"' || c == '\'':
			inQuote = c
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth > 0 {
				depth--
			}
		case c == '+' && depth == 0:
			left := strings.TrimSpace(s[last:i])
			if left == "" {
				return nil, false
			}
			parts = append(parts, left)
			last = i + 1
		}
	}
	right := strings.TrimSpace(s[last:])
	if right == "" || len(parts) == 0 {
		return nil, false
	}
	parts = append(parts, right)
	return parts, true
}

// ============================================================
// 随机字符串内部工具（调用时已持有锁）
// ============================================================

const (
	charDigits   = "0123456789"
	charAlpha    = "abcdefghijklmnopqrstuvwxyz"
	charAlphaNum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

func (te *TemplateEngine) randDigitsLocked(n int) string { return te.randStringLocked(charDigits, n) }
func (te *TemplateEngine) randAlphaLocked(n int) string  { return te.randStringLocked(charAlpha, n) }
func (te *TemplateEngine) randAlphaNumLocked(n int) string {
	return te.randStringLocked(charAlphaNum, n)
}

func (te *TemplateEngine) randStringLocked(charset string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[te.randSrc.Intn(len(charset))]
	}
	return string(b)
}

// genUUIDLocked 生成 v4 风格 UUID（调用方已持有锁）
func (te *TemplateEngine) genUUIDLocked() string {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(te.randSrc.Intn(256))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// isASCIIPrintable 判断字节串是否全为可打印 ASCII 字符
func isASCIIPrintable(b []byte) bool {
	for _, c := range b {
		if c > unicode.MaxASCII || !unicode.IsPrint(rune(c)) {
			return false
		}
	}
	return true
}
