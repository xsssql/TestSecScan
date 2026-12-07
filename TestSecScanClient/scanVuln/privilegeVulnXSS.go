package scanVuln

import (
	"encoding/json"
	"strings"

	T "github.com/xsssql/tools/tools"
)

// ============================================================
// XSS 跨站脚本检测共享基础设施（2026-09-10 拆分）
// ============================================================
// 原 vuln-000002（XSS综合检测）拆分为三个独立特权漏洞，各自一个文件：
//   - privilegeVulnXSSReflected.go：vuln-000013 XSS跨站脚本-反射型
//   - privilegeVulnXSSStored.go   ：vuln-000014 XSS跨站脚本-存储型
//   - privilegeVulnDOMXSS.go      ：vuln-000015 XSS跨站脚本-DOM型
// 本文件只保留三种检测共用的：payload 分级清单、反射上下文「可执行性」判定。

// xssPayloadsForSeed 按 ScanSeed 返回 XSS 检测 payload 列表（%s 替换为随机标记）
// payload 均为 HTML 标签/属性类，完整反射即可在浏览器中执行。
// 追加用户在 VulnForm.RequestConfigs 中自定义的 payload（渲染模板后，自动去重）。
func (s *Scanner) xssPayloadsForSeed() []string {
	base := xssBuiltinPayloadsForSeed(s.opt.ScanSeed)
	// 追加用户自定义 payload（如用户在 RequestConfigs.Url/PostData 定义的反射检测模板）
	base = append(base, s.userDefinedPayloads()...)
	// 追加调用方（AI 派发内置检测）提供的 payload（2026-09-17）
	base = append(base, s.opt.ExtraPayloads...)
	return dedupeStrings(base)
}

// xssBuiltinPayloadsForSeed XSS 内置 payload（按扫描深度分级）。
// **纯函数**：实际检测与"告诉 AI 内置了哪些 payload"的清单（BuiltinPayloadCatalog）共用同一份。
// 注：payload 里的 `%s` 在运行时会被替换为随机标记（用于在响应里定位反射点）。
func xssBuiltinPayloadsForSeed(seed int64) []string {
	// 基础 payload：最常见的执行点
	base := []string{
		`<script>alert(%s)</script>`,
		`<img src=x onerror=alert(%s)>`,
		`<svg onload=alert(%s)>`,
	}
	if seed >= 3 {
		// 进阶：属性逃逸 + 更多事件处理器
		base = append(base,
			`"><script>alert(%s)</script>`,        // 双引号属性逃逸
			`'><script>alert(%s)</script>`,        // 单引号属性逃逸
			`<body onload=alert(%s)>`,             // body 加载事件
			`<input onfocus=alert(%s) autofocus>`, // 输入框自动聚焦事件
		)
	}
	if seed >= 5 {
		// 穷尽：脚本块逃逸 + 复杂绕过
		base = append(base,
			`</script><script>alert(%s)</script>`,    // 脚本块逃逸
			`<svg/onload=alert(%s)>`,                 // SVG 自闭合
			`<details open ontoggle=alert(%s)>`,      // details 切换事件
			`<a href=javascript:alert(%s)>click</a>`, // javascript 协议
		)
	}
	return base
}

// ============================================================
// JSON 响应闸门（2026-10-29 新增）
// ============================================================
//
// 反射/存储/DOM 三型 XSS 的判定都以"payload 出现在响应文本里"为前提，但真正的前提是
// **浏览器会把这段响应当作 HTML 渲染**。JSON 接口返回的是纯文本数据：
//   - 浏览器直接访问 application/json 只会展示/下载 JSON 原文，不会把 body 里的
//     <script>/<img onerror> 解析成标签（Chrome/Firefox/Safari 均如此）；
//   - 前端把 JSON 字段写进 innerHTML 才可能成 XSS，但那是**前端代码的 sink 问题**，
//     黑盒扫描只凭这一次响应无法证明，不能拿"JSON 回显"当 XSS 上报。
//
// 因此本闸门命中的响应一律不参与 XSS 判定（反射/存储/DOM 三型共用）。
// 注意这是"排除法"而非"白名单 HTML"：Content-Type 明确为 text/html 的响应不做 JSON
// 判定，即便 body 形似 JSON——畸形站点把 JSON 标成 text/html 时浏览器会按 HTML 解析，
// 其中的 <script> 仍会执行，属于真实风险，不能放过。
//
// 判定口径：
//  1. Content-Type 基类型是 application/json、text/json 或 *+json（RFC 6839 后缀，
//     如 application/problem+json、application/vnd.api+json）→ JSON 响应；
//  2. Content-Type 缺失/不可解析时按 body 形态兜底：去 BOM/空白后以 { 或 [ 开头且
//     json.Valid 通过 → JSON 响应（浏览器 sniff 也不会把这种首字节识别为 HTML 文档）；
//  3. 其余情况（含 Content-Type 明确为 text/html、text/plain 等）不做拦截，保持原有判定。
func xssResponseIsJSON(resp *T.HttpResponse, body string) bool {
	ct := xssContentTypeBase(contentTypeOf(resp))
	if ct != "" {
		return ct == "application/json" || ct == "text/json" || strings.HasSuffix(ct, "+json")
	}
	return xssLooksLikeJSON(body)
}

// xssContentTypeBase Content-Type 的基类型（小写、去参数）：`Application/JSON; charset=utf-8` → `application/json`
func xssContentTypeBase(ct string) string {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.ToLower(strings.TrimSpace(ct))
}

// xssLooksLikeJSON 响应体形态兜底：合法 JSON 对象/数组（仅 Content-Type 缺失时使用）。
// 空 body、以 < 开头的 HTML、以及非法 JSON 都返回 false（不拦截）。
func xssLooksLikeJSON(body string) bool {
	s := strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	if len(s) < 2 || (s[0] != '{' && s[0] != '[') {
		return false
	}
	return json.Valid([]byte(s))
}

// xssReflectionExecutable 在响应体中查找 payload 的「可执行」反射位置（2026-09-10 强化，降误报）
// 反射 ≠ 可执行：payload 必须落在浏览器会解析为标签/脚本的上下文里才构成 XSS。
// 逐个出现位置检查上下文，返回第一个可执行反射的起始下标；全部不可执行返回 -1（误报）。
//
// 典型误报场景（已排除）：
//
//	<input type="text" name="q" value="<script>alert(78550249)</script>">
//	反射点处于双引号属性值内部，浏览器把 <script> 当作属性文本，不会执行；
//	只有 payload 自己先闭合引号并退出标签（如 "><script>...）后才可执行。
func xssReflectionExecutable(body, payload string) int {
	idx := 0
	for {
		i := strings.Index(body[idx:], payload)
		if i < 0 {
			return -1
		}
		pos := idx + i
		if xssReflectionContextExecutable(body, pos, payload) {
			return pos
		}
		idx = pos + 1 // 该位置不可执行，继续找下一次反射
	}
}

// xssReflectionContextExecutable 判断 body 中 reflIdx 处的 payload 反射是否可执行
// 判定维度（三者任一不满足即为误报）：
//  1. HTML 注释内（<!-- -->）不执行；
//  2. 纯文本容器内（textarea/title/style/script 的文本内容）不执行；
//  3. 标签属性值内不执行——用状态机模拟 HTML 解析：从反射起点逐字符推进 payload，
//     找 payload 中第一个标签起始 '<' 的位置，该处若仍处于标签内（无论属性值是否加引号，
//     <input value="<script>"> 与 <input value=<script>> 中的标签都不执行），则判定为误报；
//     payload 自带引号+>逃逸（如 "><script>）会把状态推回标签外，此时第一个 '<' 可执行。
func xssReflectionContextExecutable(body string, reflIdx int, payload string) bool {
	before := body[:reflIdx]

	// 1. HTML 注释内的反射（<!-- ... --> 内容不解析标签）
	if strings.Contains(before, "<!--") && !strings.Contains(before, "-->") {
		return false
	}
	// 2. <textarea>/<title>/<style>/<script> 文本内容中的反射（这些标签内不解析 HTML 标签）
	for _, tag := range []string{"<textarea", "<title", "<style", "<script"} {
		lastOpen := strings.LastIndex(before, tag)
		lastClose := strings.LastIndex(before, "</"+tag[1:]+">")
		if lastOpen > lastClose {
			return false
		}
	}

	// 3. 属性值上下文状态机：先解析反射起点之前的状态，再推进 payload 自身
	inTag, inQuote := xssTagState(before)
	for i := 0; i < len(payload); i++ {
		c := payload[i]
		switch {
		case inQuote != 0:
			// 引号属性值内：仅同引号字符闭合
			if c == inQuote {
				inQuote = 0
			}
		case inTag:
			// 标签内：引号开启属性值；> 结束标签
			if c == '"' || c == '\'' {
				inQuote = c
			} else if c == '>' {
				inTag = false
			}
		}
		if c == '<' {
			// payload 第一个标签起始处：仍处于标签内（引号属性值或未加引号属性值）→ 标签不执行
			return !inTag
		}
	}
	return false // payload 中没有标签（不会发生，防御返回）
}

// xssTagState 扫描 HTML 文本，返回扫描结束点的解析状态：
//   - inTag   ：是否处于某个标签内部（< 与 > 之间）
//   - inQuote ：标签内属性值的引号字符（0=不在引号内）
//
// 引号优先于标签判断：引号属性值内的 < > 不改变标签状态（value="a>b" 场景）。
func xssTagState(before string) (inTag bool, inQuote byte) {
	for i := 0; i < len(before); i++ {
		c := before[i]
		switch {
		case inQuote != 0:
			if c == inQuote {
				inQuote = 0
			}
		case inTag:
			if c == '"' || c == '\'' {
				inQuote = c
			} else if c == '>' {
				inTag = false
			}
		default:
			if c == '<' {
				inTag = true
			}
		}
	}
	return inTag, inQuote
}

// extractInlineScripts 提取响应体中全部内联 <script> 文本块（DOM 型 XSS 静态分析用）
func extractInlineScripts(body string) []string {
	scripts := make([]string, 0, 4)
	lower := strings.ToLower(body)
	idx := 0
	for {
		start := strings.Index(lower[idx:], "<script")
		if start < 0 {
			break
		}
		start += idx
		// 跳过 <script ...> 开标签
		openEnd := strings.Index(lower[start:], ">")
		if openEnd < 0 {
			break
		}
		contentStart := start + openEnd + 1
		closeIdx := strings.Index(lower[contentStart:], "</script>")
		if closeIdx < 0 {
			break
		}
		// 跳过外链脚本（<script src=...></script> 内容为空），只保留内联脚本块
		if content := body[contentStart : contentStart+closeIdx]; strings.TrimSpace(content) != "" {
			scripts = append(scripts, content)
		}
		idx = contentStart + closeIdx + len("</script>")
	}
	return scripts
}

// xssDOMSinkKeywords DOM 型 XSS 危险 sink（脚本块内出现即认为存在执行点）
// 统一小写存储：匹配时先把脚本块转小写再包含比较
var xssDOMSinkKeywords = []string{
	"eval(", "document.write", "document.writeln", "innerhtml", "outerhtml",
	"insertadjacenthtml", "location.href=", "location.replace(", "settimeout(\"",
	"setinterval(\"", "function(",
}

// xssHasDOMSink 判断脚本块内是否包含危险 sink（大小写不敏感）
func xssHasDOMSink(script string) bool {
	lower := strings.ToLower(script)
	for _, kw := range xssDOMSinkKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
