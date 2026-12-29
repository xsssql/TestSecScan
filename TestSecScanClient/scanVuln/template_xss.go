package scanVuln

import (
	"fmt"
	"strings"
)

// ============================================================
// XSS payload 模板函数（2026-12-22 新增）
// ============================================================
//
// 背景：YAML 模板里大量 XSS 检测以前靠「响应体包含随机标记」判定，但服务端把用户输入
// 做 HTML 转义后原样回显时标记同样会出现，导致误报极高。现在由本文件统一生成带唯一
// 随机标记的 XSS payload，并把标记写入模板上下文（$xssMarker），匹配规则选
// MatchType=xss（XSS判断）后由 matcher 做 HTML DOM 可执行上下文判定。
//
// 用法：
//   - 请求 URL / Body 里直接写：{{xss:script}} 或 {{xss:img}} 或 {{xss}}
//   - 裸函数写法：xss("script") / xss("img")
//   - Payloads 枚举：- '{{xss:script}}'
//   - 匹配规则（MatchType=xss, Condition=xss）对比值写：{{xssMarker}}
//
// 每次调用都会生成新的随机标记（前缀 xss + 10 位字母数字，仅含 [a-z0-9]），
// 并覆盖上下文里的 xssMarker / _xss_marker，保证请求与匹配拿到同一个标记。

// xssPayloadTemplates 支持的 XSS payload 类型（%s 替换为唯一随机标记）。
//
// 每类都覆盖一种典型的 HTML 注入上下文：
//   - script       ：HTML 正文直接注入 <script>
//   - img          ：属性/正文中的事件处理器（onerror）
//   - svg          ：SVG 事件处理器（onload）
//   - body         ：<body onload>
//   - input        ：<input autofocus onfocus>
//   - details      ：<details open ontoggle>
//   - attr         ：双引号属性逃逸后再注入 img
//   - attr_single  ：单引号属性逃逸后再注入 img
//   - script_break ：已有 <script> 块内的字符串逃逸
//   - script_close ：闭合已有 <script> 后再注入新的 <script>
//   - jsurl        ：javascript: 协议 URL
//   - iframe       ：iframe srcdoc 内嵌脚本
var xssPayloadTemplates = map[string]string{
	"script":       `<script>alert('%s')</script>`,
	"img":          `<img src=x onerror=alert('%s')>`,
	"svg":          `<svg onload=alert('%s')>`,
	"body":         `<body onload=alert('%s')>`,
	"input":        `<input autofocus onfocus=alert('%s')>`,
	"details":      `<details open ontoggle=alert('%s')>`,
	"attr":         `"><img src=x onerror=alert('%s')>`,
	"attr_single":  `'><img src=x onerror=alert('%s')>`,
	"script_break": `';alert('%s');//`,
	"script_close": `</script><script>alert('%s')</script>`,
	"jsurl":        `javascript:alert('%s')`,
	"iframe":       `<iframe srcdoc="<script>alert('%s')</script>">`,
}

// xssPayloadAliases 函数名 → payload 类型（便于在编辑器补全里按用途直接选）。
// 键用小写注册，同时再注册一份首字母大写的驼峰名（与 randAlphaNum 等既有风格一致）。
var xssPayloadAliases = map[string]string{
	"xssscript":      "script",
	"xssimg":         "img",
	"xsssvg":         "svg",
	"xssbody":        "body",
	"xssinput":       "input",
	"xssdetails":     "details",
	"xssattr":        "attr",
	"xssattrsingle":  "attr_single",
	"xssscriptbreak": "script_break",
	"xssscriptclose": "script_close",
	"xssjsurl":       "jsurl",
	"xssiframe":      "iframe",
}

// xssPayloadTypeList 可选类型清单（错误提示用，顺序稳定）。
var xssPayloadTypeList = []string{
	"script", "img", "svg", "body", "input", "details",
	"attr", "attr_single", "script_break", "script_close", "jsurl", "iframe",
}

// registerXSSFuncs 注册 XSS 相关模板函数（由 template_funcs.go 的 init 调用）。
func registerXSSFuncs() {
	gen := func(kind string) TemplateFuncHandler {
		return func(_ string, te *TemplateEngine, ctx *TemplateContext) (string, error) {
			return renderXSSPayload(kind, te, ctx)
		}
	}

	// 通用入口：{{xss}} / {{xss:script}} / {{xss:img}}；裸函数 xss("script") 也走这里。
	builtinFuncs["xss"] = func(rawArgs string, te *TemplateEngine, ctx *TemplateContext) (string, error) {
		kind := normalizeXSSKind(rawArgs)
		if kind == "" {
			kind = "script"
		}
		return renderXSSPayload(kind, te, ctx)
	}
	builtinFuncs["xssPayload"] = builtinFuncs["xss"]

	// 具名快捷函数：{{xssScript}} / {{xssImg}} / {{xssAttrSingle}} / ...（同时注册小写别名）
	for _, kind := range xssPayloadTypeList {
		h := gen(kind)
		camel := "xss"
		for _, part := range strings.Split(kind, "_") {
			if part == "" {
				continue
			}
			camel += strings.ToUpper(part[:1]) + part[1:]
		}
		builtinFuncs[camel] = h
		builtinFuncs[strings.ToLower(camel)] = h
	}
	// 兼容旧别名写法
	for name, kind := range xssPayloadAliases {
		builtinFuncs[name] = gen(kind)
	}

	// 读取最近一次 xss 函数生成的随机标记（匹配规则对比值写 {{xssMarker}}）。
	markerFn := func(_ string, _ *TemplateEngine, ctx *TemplateContext) (string, error) {
		return xssMarkerFromContext(ctx), nil
	}
	builtinFuncs["xssMarker"] = markerFn
	builtinFuncs["xssmarker"] = markerFn
	builtinFuncs["xsspayload"] = builtinFuncs["xss"]
}

// normalizeXSSKind 规范化类型参数：去空白、去引号、转小写；支持别名。
func normalizeXSSKind(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`)
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	if k, ok := xssPayloadAliases[s]; ok {
		return k
	}
	return s
}

// renderXSSPayload 生成一个带唯一随机标记的 XSS payload，并把标记写入上下文。
func renderXSSPayload(kind string, te *TemplateEngine, ctx *TemplateContext) (string, error) {
	tmpl, ok := xssPayloadTemplates[kind]
	if !ok {
		return "", fmt.Errorf("未知的 xss 类型: %q（可选：%s）", kind, strings.Join(xssPayloadTypeList, "/"))
	}
	marker := te.randWithLock(func() string {
		return "xss" + te.randAlphaNumLocked(10)
	})
	marker = strings.ToLower(marker)
	payload := strings.ReplaceAll(tmpl, "%s", marker)
	if ctx != nil {
		ctx.set("xssMarker", marker)
		ctx.set("_xss_marker", marker)
		ctx.set("xssPayload", payload)
		ctx.set("_xss_payload", payload)
		ctx.set("xssType", kind)
	}
	return payload, nil
}

// xssMarkerFromContext 读取上下文里的 XSS 随机标记。
func xssMarkerFromContext(ctx *TemplateContext) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.get("_xss_marker"); ok && v != "" {
		return v
	}
	if v, ok := ctx.get("xssMarker"); ok && v != "" {
		return v
	}
	return ""
}
