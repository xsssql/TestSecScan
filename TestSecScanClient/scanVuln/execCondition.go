package scanVuln

import (
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// POC 执行条件求值器（RequestConfig.ExecuteCondition）
// ============================================================
// 在 POC 每个请求步骤执行前判断执行条件，满足才继续执行该步骤，否则终止本 POC。
//
// 语法（编程语言风格裸函数调用 + 布尔表达式，支持多层括号嵌套）：
//   isJson()==true AND GetJson(user)!=null
//   isPost()==true OR GetRespStatus(0)==302
//   matchRegex(GetBody(), "admin")==true AND (isJson()==true OR isForm()==true)
//   (a==true AND b==true) OR c!=true
//
// 兼容旧写法（向后兼容）：
//   {isJson}==true / {GetJson(user)}!=null / {{isPost}}==true / {{GetRespStatus:0}}==302
//
// 支持的函数（返回值：布尔函数返回 true/false，取值函数返回字符串值或 null）：
//   - 内容检测:  isJson / isXml / isForm / isUpload / hasParams
//   - 方法检测:  isPost / isGet / isPut / isDelete
//   - 站点类型:  isPhp / isJsp / isAsp / isAspx / isHtml
//   - 取值:      GetJson(key) / GetHeader(name) / GetCookie(name)
//                GetMethod() / GetUrl() / GetHost() / GetScheme() / GetBody()
//   - 响应引用:  GetRespStatus(idx) / GetRespBody(idx) / GetRespHeader(idx,name) / GetRespTime(idx)
//   - 字符串:    matchRegex(str,pattern) / isIP(str) / contains(str,sub)
//                len(str) / isNotEmpty(str) / startsWith(str,prefix) / endsWith(str,suffix)
//
// 求值流程：归一化 AND/OR → 将裸函数调用（含嵌套）/ {func(args)} / {{func:args}} 求值替换 → EvalExpr 布尔求值。

// ExecConditionCtx POC 执行条件的求值上下文
type ExecConditionCtx struct {
	s         *Scanner                  // 当前扫描器（用于访问被动流量/代理等）
	reqCfg    *conf.RequestConfig       // 当前请求步骤配置
	snapshots []RequestResponseSnapshot // 之前已执行的请求步骤快照（含响应）
}

// condFunc 条件函数：args 为已切分好的参数切片（裸调用逗号分隔 / 旧语法冒号分隔），返回字符串值（布尔函数返回 true/false）
type condFunc func(args []string, ctx *ExecConditionCtx) (string, error)

// condFuncs 条件函数注册表
var condFuncs map[string]condFunc

func init() {
	condFuncs = map[string]condFunc{
		// ========== 内容检测 ==========
		"isJson": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "false", nil
			}
			return boolStr(json.Valid(f.RequestBody)), nil
		},
		"isXml": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "false", nil
			}
			ct := strings.ToLower(ctx.flowHeader("Content-Type"))
			body := strings.TrimSpace(T.ToStr(f.RequestBody))
			return boolStr(strings.Contains(ct, "xml") || strings.HasPrefix(body, "<")), nil
		},
		"isForm": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "false", nil
			}
			ct := strings.ToLower(ctx.flowHeader("Content-Type"))
			body := T.ToStr(f.RequestBody)
			return boolStr(strings.Contains(ct, "x-www-form-urlencoded") ||
				(strings.Contains(body, "=") && !strings.Contains(body, " "))), nil
		},
		"isUpload": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			ct := strings.ToLower(ctx.flowHeader("Content-Type"))
			return boolStr(strings.Contains(ct, "multipart/form-data")), nil
		},
		"hasParams": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "false", nil
			}
			hasQuery := false
			if u, err := url.Parse(f.URL); err == nil && u.RawQuery != "" {
				hasQuery = true
			}
			body := T.ToStr(f.RequestBody)
			hasBody := strings.Contains(body, "=") || strings.TrimSpace(body) != ""
			return boolStr(hasQuery || hasBody), nil
		},

		// ========== 方法检测 ==========
		"isPost":   condMethod("POST"),
		"isGet":    condMethod("GET"),
		"isPut":    condMethod("PUT"),
		"isDelete": condMethod("DELETE"),

		// ========== 站点类型（URL 后缀）==========
		"isPhp":  condExt(".php"),
		"isJsp":  condExt(".jsp"),
		"isAsp":  condExt(".asp"),
		"isAspx": condExt(".aspx"),
		"isHtml": condExt(".html"),

		// ========== 取值 ==========
		"GetJson": func(args []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "", nil
			}
			var data interface{}
			if json.Unmarshal(f.RequestBody, &data) != nil {
				return "", nil
			}
			key := argAt(args, 0)
			if key == "" {
				return "", nil
			}
			cur := data
			for _, p := range strings.Split(key, ".") {
				m, ok := cur.(map[string]interface{})
				if !ok {
					return "", nil
				}
				cur, ok = m[p]
				if !ok {
					return "", nil
				}
			}
			return jsonValueToStr(cur), nil
		},
		"GetHeader": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return ctx.flowHeader(argAt(args, 0)), nil
		},
		"GetCookie": func(args []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "", nil
			}
			raw := ctx.flowHeader("Cookie")
			name := argAt(args, 0)
			for _, part := range strings.Split(raw, ";") {
				kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
				if len(kv) == 2 && strings.TrimSpace(kv[0]) == name {
					return strings.TrimSpace(kv[1]), nil
				}
			}
			return "", nil
		},
		"GetMethod": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "", nil
			}
			return f.Method, nil
		},
		"GetUrl": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "", nil
			}
			return f.URL, nil
		},
		"GetHost": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			if ctx.s != nil {
				return ctx.s.baseHost, nil
			}
			return "", nil
		},
		"GetScheme": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			if ctx.s != nil {
				return ctx.s.baseScheme, nil
			}
			return "", nil
		},
		"GetBody": func(_ []string, ctx *ExecConditionCtx) (string, error) {
			f := ctx.flow()
			if f == nil {
				return "", nil
			}
			return T.ToStr(f.RequestBody), nil
		},

		// ========== 响应引用（前面请求步骤）==========
		"GetRespStatus": func(args []string, ctx *ExecConditionCtx) (string, error) {
			idx, err := strconv.Atoi(argAt(args, 0))
			if err != nil || idx < 0 || idx >= len(ctx.snapshots) || ctx.snapshots[idx].Response == nil {
				return "0", nil
			}
			return strconv.Itoa(ctx.snapshots[idx].Response.StatusCode), nil
		},
		"GetRespBody": func(args []string, ctx *ExecConditionCtx) (string, error) {
			idx, err := strconv.Atoi(argAt(args, 0))
			if err != nil || idx < 0 || idx >= len(ctx.snapshots) || ctx.snapshots[idx].Response == nil {
				return "", nil
			}
			return T.ToStr(ctx.snapshots[idx].Response.Body), nil
		},
		"GetRespHeader": func(args []string, ctx *ExecConditionCtx) (string, error) {
			idx, err := strconv.Atoi(argAt(args, 0))
			if err != nil || idx < 0 || idx >= len(ctx.snapshots) || ctx.snapshots[idx].Response == nil {
				return "", nil
			}
			return responseHeader(ctx.snapshots[idx].Response, argAt(args, 1)), nil
		},
		"GetRespTime": func(_ []string, _ *ExecConditionCtx) (string, error) {
			// 快照没有单独记录耗时，这里返回 0 占位（保留函数便于扩展）
			return "0", nil
		},

		// ========== 字符串函数（纯函数，参数为字面量）==========
		"matchRegex": func(args []string, ctx *ExecConditionCtx) (string, error) {
			re, err := regexp.Compile(argAt(args, 1))
			if err != nil {
				return "false", nil
			}
			return boolStr(re.MatchString(argAt(args, 0))), nil
		},
		"isIP": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return boolStr(net.ParseIP(argAt(args, 0)) != nil), nil
		},
		"contains": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return boolStr(strings.Contains(argAt(args, 0), argAt(args, 1))), nil
		},
		"len": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return strconv.Itoa(len(argAt(args, 0))), nil
		},
		"isNotEmpty": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return boolStr(strings.TrimSpace(argAt(args, 0)) != ""), nil
		},
		"startsWith": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return boolStr(strings.HasPrefix(argAt(args, 0), argAt(args, 1))), nil
		},
		"endsWith": func(args []string, ctx *ExecConditionCtx) (string, error) {
			return boolStr(strings.HasSuffix(argAt(args, 0), argAt(args, 1))), nil
		},
	}
}

// condMethod 生成方法检测函数
func condMethod(m string) condFunc {
	return func(_ []string, ctx *ExecConditionCtx) (string, error) {
		f := ctx.flow()
		if f == nil {
			return "false", nil
		}
		return boolStr(strings.EqualFold(f.Method, m)), nil
	}
}

// condExt 生成 URL 后缀检测函数
func condExt(ext string) condFunc {
	return func(_ []string, ctx *ExecConditionCtx) (string, error) {
		f := ctx.flow()
		if f == nil {
			return "false", nil
		}
		u, err := url.Parse(f.URL)
		if err != nil {
			return "false", nil
		}
		return boolStr(strings.HasSuffix(strings.ToLower(u.Path), ext)), nil
	}
}

// flow 获取被动流量
func (ctx *ExecConditionCtx) flow() *conf.HttpCapturedFlow {
	if ctx.s != nil {
		return ctx.s.opt.Flow
	}
	return nil
}

// flowHeader 从被动流量请求头中取值（大小写不敏感）
func (ctx *ExecConditionCtx) flowHeader(name string) string {
	f := ctx.flow()
	if f == nil {
		return ""
	}
	for _, line := range strings.Split(T.ToStr(f.RequestHeadersRaw), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

// responseHeader 从响应头中取值（大小写不敏感）
func responseHeader(resp *T.HttpResponse, name string) string {
	if resp == nil {
		return ""
	}
	// 优先从原始头文本解析（保证大小写不敏感）
	for _, line := range strings.Split(resp.RawHeaders, "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	// 兜底从 map 取
	for k, v := range resp.Headers {
		if strings.EqualFold(k, name) && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

// jsonValueToStr 将 JSON 值转为字符串
func jsonValueToStr(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		return boolStr(val)
	case nil:
		return ""
	default:
		if b, err := json.Marshal(val); err == nil {
			return T.ToStr(b)
		}
		return ""
	}
}

// EvalExecCondition 求值 POC 执行条件（供 scanner.go 调用）
func (s *Scanner) EvalExecCondition(cond string, reqCfg *conf.RequestConfig) bool {
	if strings.TrimSpace(cond) == "" {
		return true
	}
	// 1. 归一化 AND/OR
	expr := normalizeAndOr(cond)
	// 2. 将裸函数调用（含嵌套）/ {func(args)} / {{func:args}} 求值替换为实际值
	ctx := &ExecConditionCtx{s: s, reqCfg: reqCfg, snapshots: s.lastSnapshots}
	expr = evalConditionCalls(expr, ctx)
	// 3. 布尔表达式求值
	return EvalExpr(expr)
}

// normalizeAndOr 将独立的 AND / OR（不区分大小写）替换为 && / ||
func normalizeAndOr(expr string) string {
	re := regexp.MustCompile(`(?i)\b(AND|OR)\b`)
	return re.ReplaceAllStringFunc(expr, func(m string) string {
		if strings.EqualFold(m, "AND") {
			return "&&"
		}
		return "||"
	})
}

// ============================================================
// 裸函数调用解析（递归下降，支持多层括号嵌套）
// ============================================================

// evalConditionCalls 扫描表达式中的函数调用并求值替换
// 支持三种写法：裸调用 func(args)（含嵌套）/ {func(args)} / {{func:args}} / {func}
// 多层括号嵌套由 EvalExpr 处理（如 (a==true AND b==true) OR c!=true）
func evalConditionCalls(cond string, ctx *ExecConditionCtx) string {
	var sb strings.Builder
	i := 0
	for i < len(cond) {
		if cond[i] == '{' {
			if name, args, end, ok := parseCondCall(cond, i); ok {
				resolved := resolveCondArgs(args, ctx)
				sb.WriteString(quoteCondValue(evalCondFuncArgs(name, resolved, ctx)))
				i = end
				continue
			}
		}
		sb.WriteByte(cond[i])
		i++
	}
	// 花括号语法处理完后，再处理裸函数调用 func(args)
	return evalBareCalls(sb.String(), ctx)
}

// evalBareCalls 扫描表达式中的裸函数调用并求值替换（结果带引号，供布尔表达式比较）
func evalBareCalls(cond string, ctx *ExecConditionCtx) string {
	return evalBareCallsImpl(cond, ctx, true)
}

// evalBareCallsImpl 递归扫描裸函数调用 func(args)，按需替换为：
//   - quoteResults=true  → 替换为表达式可用值（quoteCondValue 引号包裹）
//   - quoteResults=false → 替换为普通值（作为外层函数参数，不加引号）
func evalBareCallsImpl(cond string, ctx *ExecConditionCtx, quoteResults bool) string {
	var sb strings.Builder
	i := 0
	for i < len(cond) {
		if isIdentStart(cond[i]) {
			j := i + 1
			for j < len(cond) && isIdentPart(cond[j]) {
				j++
			}
			name := cond[i:j]
			if j < len(cond) && cond[j] == '(' && isCondIdent(name) {
				argsStr, end, ok := parseBalancedParens(cond, j)
				if ok {
					val := evalCondCall(name, argsStr, ctx)
					if quoteResults {
						sb.WriteString(quoteCondValue(val))
					} else {
						sb.WriteString(val)
					}
					i = end
					continue
				}
			}
		}
		sb.WriteByte(cond[i])
		i++
	}
	return sb.String()
}

// evalCondCall 求值一个裸函数调用 name(args)：按顶层逗号切分参数 → 逐个解析（引号去壳 + 嵌套调用求值）→ 派发
func evalCondCall(name, argsStr string, ctx *ExecConditionCtx) string {
	rawArgs := splitTopArgs(argsStr, ",")
	resolved := resolveCondArgs(rawArgs, ctx)
	return evalCondFuncArgs(name, resolved, ctx)
}

// resolveCondArgs 解析参数切片（引号去壳 + 递归求值嵌套函数调用）
func resolveCondArgs(args []string, ctx *ExecConditionCtx) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = resolveCondArg(a, ctx)
	}
	return out
}

// resolveCondArg 解析单个参数：
//   - 引号字符串字面量 → 去引号
//   - 含函数调用 → 递归求值，返回普通值（不加引号）
//   - 其他字面量（数字/布尔/文本）→ 原样
func resolveCondArg(arg string, ctx *ExecConditionCtx) string {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return ""
	}
	if isQuotedLiteral(arg) {
		if inner, ok := unquoteArg(arg); ok {
			return inner
		}
	}
	return evalBareCallsImpl(arg, ctx, false)
}

// parseCondCall 从 start（'{' 位置）解析一个花括号函数调用，返回 (名称, 参数切片, 结束位置, 是否成功)
// 支持：{name} / {name(args)} / {{name:args}} / {{name}}
func parseCondCall(s string, start int) (string, []string, int, bool) {
	depth := 0
	i := start
	for i < len(s) {
		if s[i] == '{' {
			depth++
		} else if s[i] == '}' {
			depth--
			if depth == 0 {
				inner := s[start+1 : i]
				if strings.HasPrefix(inner, "{") {
					inner = inner[1:] // 双花括号 {{...}} 去掉一层
				}
				inner = strings.TrimSpace(inner)
				// {name(args)}
				if idx := strings.IndexByte(inner, '('); idx > 0 && strings.HasSuffix(inner, ")") {
					name := strings.TrimSpace(inner[:idx])
					argsStr := strings.TrimSpace(inner[idx+1 : len(inner)-1])
					if isCondIdent(name) {
						return name, splitTopArgs(argsStr, ","), i + 1, true
					}
					return "", nil, i + 1, false
				}
				// {{name:args}}
				if idx := strings.IndexByte(inner, ':'); idx > 0 {
					name := strings.TrimSpace(inner[:idx])
					argsStr := strings.TrimSpace(inner[idx+1:])
					if isCondIdent(name) {
						return name, splitTopArgs(argsStr, ":"), i + 1, true
					}
					return "", nil, i + 1, false
				}
				// {name}
				if isCondIdent(inner) {
					return inner, nil, i + 1, true
				}
				return "", nil, i + 1, false
			}
		}
		i++
	}
	return "", nil, -1, false
}

// evalCondFuncArgs 调用条件函数并返回普通值（不加引号；是否加引号由调用方决定）
func evalCondFuncArgs(name string, args []string, ctx *ExecConditionCtx) string {
	fn, ok := condFuncs[name]
	if !ok {
		return "null" // 未知函数按空值处理
	}
	val, err := fn(args, ctx)
	if err != nil {
		return "null"
	}
	return val
}

// quoteCondValue 将函数返回值转为表达式可用的值：
//   - 空值 → null
//   - true/false → 原样（布尔）
//   - 其他 → "..." 带引号字符串（供比较运算）
func quoteCondValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "null"
	}
	if v == "true" || v == "false" {
		return v
	}
	return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
}

// isCondIdent 判断是否为合法的函数名（字母/下划线开头，字母数字下划线）
func isCondIdent(s string) bool {
	if s == "" {
		return false
	}
	re := regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	return re.MatchString(s)
}

// argAt 取第 idx 个参数（越界或为空返回空字符串）
func argAt(args []string, idx int) string {
	if idx >= len(args) {
		return ""
	}
	return strings.TrimSpace(args[idx])
}

// ============================================================
// 通用解析辅助
// ============================================================

// isIdentStart 判断字符是否为标识符起始（字母/下划线）
func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isIdentPart 判断字符是否为标识符组成部分（字母/数字/下划线）
func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// literalQuoteSpan 判断 s[i]（引号）是否开启一个"字符串字面量"，是则返回与之配对的**结束引号下标**。
//
// 两个条件缺一不可：
//
//	① 值起始位置：引号前面（跳过空白）是**参数分隔符/开括号/串首**，否则一律普通字符；
//	② 确有配对结束引号：从左往右第一个"后面（跳过空白）是分隔符/闭括号/串尾"的同种引号。
//
// 为什么需要 ①（2026-09-20 修正）：正则里带引号是常态——`value="([^"]+)"`（3 个引号，奇数）、
// `name="token" value="(\w+)"`。旧逻辑"见引号就配对"会让正则内部的引号开启一个**永不闭合的**
// 字符串，把后续的 `)` 与 `,` 全吞掉：括号匹配提前结束、参数被切碎，
// 于是 `regexExtract(GetRespBody(0), value="([^"]+)")` 拿到半个正则并报"正则编译失败"，
// 整条规则静默不命中（实测就是迁移 SSTI/CSRF 类模版时踩到的）。
//
//	contains($b, "a)b")      → 引号前是 ','，按字面量分组（括号不参与匹配）✔
//	regexExtract($b, value="([^"]+)")  → 引号前是 '='，普通字符 ✔
//
// 为什么还需要 ②（2026-10-15 修正，真实事故）：POC 作者常用"引号把正则包起来"的写法让正则
// **自带引号**（要匹配 `dt:'xxx'` / `access_token":"xxx"` 这类带引号的协议串），而正则内部又会用
// 同种引号做字符类（`[^']`、`[^"]`）。只按 ① 判定的旧逻辑会在**正则内部那个引号**上就认为字面量已闭合，
// 于是括号计数错位、`regexExtract` 拿到半个正则：
//
//	regexExtract(GetRespBody(0), dt:'([^']+)', 1)          → 旧：参数被截断成 `dt:'([^']+` → 正则编译失败
//	regexExtract(GetRespBody(0), access_token":"([^"]+), 1) → 旧：同样截断
//
// 加上 ② 之后：`'([^']+)'` 里第一个 `'` 后面是 `]`（不是分隔符）→ 不算闭合，继续找，
// 直到 `+` 之后那个 `'`（后面是 `)`）才算闭合 ⇒ 整个 `'([^']+)'` 作为一个字面量整体跳过，
// 括号计数不再错位，正则原样交给 regexExtract（实测这两份 CVE 模版因此从"必然失败"变为可用）。
//
// 副产品：不闭合的引号（`$x=foo("abc`）不再把后续整段文本都吞进字面量——判定失败即按普通字符处理。
func literalQuoteSpan(s string, i int) (int, bool) {
	if i >= len(s) || (s[i] != '\'' && s[i] != '"') {
		return 0, false
	}
	// 条件 ①：值起始位置
	j := i - 1
	for j >= 0 && (s[j] == ' ' || s[j] == '\t') {
		j--
	}
	if j >= 0 {
		switch s[j] {
		case '(', ',', ':', '[', '{', 0x01:
		default:
			return 0, false
		}
	}

	// 条件 ②：找配对结束引号（前面有 \ 转义的引号跳过）
	q := s[i]
	for k := i + 1; k < len(s); k++ {
		c := s[k]
		if c == '\\' {
			k++
			continue
		}
		if c != q {
			continue
		}
		m := k + 1
		for m < len(s) && (s[m] == ' ' || s[m] == '\t') {
			m++
		}
		if m >= len(s) {
			return k, true
		}
		// 结束引号后面必须是"参数分隔符/闭括号/模板块结束"才算真的闭合。
		//
		// ⚠️ 这里**不能**收 `]`（2026-10-15 实测踩到）：正则字符类 `[^']` / `[^"]` 里的引号紧跟
		// 一个 `]`，把 `]` 当定界符会让"引号包住的正则"在字符类处就被判成闭合 —— 正是本函数要修的截断。
		// `}` 要收：模板块 `{{func:"a,b"}}` 里末尾参数的结束引号后面就是 `}}`。
		switch s[m] {
		case ',', ')', ':', '}':
			return k, true
		}
	}
	return 0, false
}

// parseBalancedParens 从 openIdx（'(' 位置）解析到匹配的 ')'，返回括号内部内容与结束位置（不含 ')' 的后一位）
// 支持多层括号嵌套；字符串字面量整体跳过（里面的括号不参与匹配，判定见 literalQuoteSpan）
func parseBalancedParens(s string, openIdx int) (string, int, bool) {
	if openIdx >= len(s) || s[openIdx] != '(' {
		return "", -1, false
	}
	depth := 0
	i := openIdx
	for i < len(s) {
		c := s[i]
		if c == '\'' || c == '"' {
			if end, ok := literalQuoteSpan(s, i); ok {
				i = end + 1 // 字面量整体跳过：内部括号/分隔符都不是语法符号
				continue
			}
		} else {
			switch c {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return s[openIdx+1 : i], i + 1, true
				}
			}
		}
		i++
	}
	return "", -1, false
}

// splitTopArgs 按顶层分隔符切分参数（尊重单/双引号与括号嵌套；带引号部分整体保留）
func splitTopArgs(s string, seps string) []string {
	return splitTopArgsN(s, seps, 0)
}

// splitTopArgsN 按顶层分隔符切分参数，最多切分 n-1 次（最后一段保留剩余内容含分隔符）
// n<=0 时不限制分割次数
//
// 引号处理（2026-09-20 修正 + 2026-10-15 补强，见 literalQuoteSpan）：
//   - 只有**参数开头的**引号才当"字符串字面量"的分组符号，参数中间出现的引号一律按普通字符处理；
//   - 而且这个"参数开头的引号"必须**真的能配到**一个后面跟分隔符/闭括号的同种引号，否则也按普通字符。
//
// 为什么必须这样：正则里带引号是常态（`name="token" value="(\w+)"`、`dt:'([^']+)'`），
// 而引号个数常为**奇数**（如 `value="([^"]+)"` 有 3 个）。旧的"见引号就配对"逻辑会让一个引号
// 开启**永不闭合**的字符串、把后面的分隔符全吞掉；只判"开头位置"的中间版本又会在正则内部的
// `[^']` / `[^"]` 处误判闭合 —— 两种错法都是"参数被切错 → regexExtract 拿到半个正则并报
// 正则编译失败 → 整条规则静默不命中"。参数**开头**的引号（`"a,b"`）仍然照常分组，
// 所以冒号语法里用引号包住含 `:`/`,` 的值这个既有用法不受影响。
func splitTopArgsN(s string, seps string, n int) []string {
	var parts []string
	var cur strings.Builder
	depth := 0
	i := 0
	for i < len(s) {
		c := s[i]
		if c == '\'' || c == '"' {
			if end, ok := literalQuoteSpan(s, i); ok {
				cur.WriteString(s[i : end+1])
				i = end + 1
				continue
			}
		}
		if c == '(' || c == '[' || c == '{' {
			depth++
			cur.WriteByte(c)
			i++
			continue
		}
		if c == ')' || c == ']' || c == '}' {
			if depth > 0 {
				depth--
			}
			cur.WriteByte(c)
			i++
			continue
		}
		if depth == 0 && strings.IndexByte(seps, c) >= 0 {
			if n > 0 && len(parts) >= n-1 {
				parts = append(parts, cur.String()+s[i:])
				cur.Reset()
				return parts
			}
			parts = append(parts, cur.String())
			cur.Reset()
			i++
			continue
		}
		cur.WriteByte(c)
		i++
	}
	parts = append(parts, cur.String())
	return parts
}

// isQuotedLiteral 判断字符串是否为完整的引号字符串字面量
func isQuotedLiteral(s string) bool {
	if len(s) < 2 {
		return false
	}
	q := s[0]
	if q != '"' && q != '\'' {
		return false
	}
	return s[len(s)-1] == q
}

// unquoteArg 去除字符串字面量首尾引号（支持 \ 转义），失败返回 ok=false
func unquoteArg(s string) (string, bool) {
	if !isQuotedLiteral(s) {
		return "", false
	}
	q := s[0]
	inner := s[1 : len(s)-1]
	// 反转义 \" 和 \'
	inner = strings.ReplaceAll(inner, `\`+string(q), string(q))
	return inner, true
}
