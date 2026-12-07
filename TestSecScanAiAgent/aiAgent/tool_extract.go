package aiAgent

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ============================================================================
// tool_extract —— 文本处理辅助工具（全部为安全/只读操作）
// ============================================================================
// 提供给模型的内容提取与编解码能力：正则提取、Base64/URL/十六进制编解码。
// 这些工具不访问网络、不修改任何状态，永远自动执行不需确认。
// ============================================================================

// extractTools 文本处理工具组
func extractTools() []*Tool {
	return []*Tool{
		{
			Name: "extract_regex",
			Description: "用 Go RE2 语法正则从文本中提取内容，返回所有匹配项与子捕获组。\n" +
				"常用于从 HTTP 响应/页面文本里抠 token、密码哈希、表单字段、报错堆栈、密钥片段等。\n" +
				"返回格式：每条匹配输出一行 `[N] 全匹配` 或 `[N] 组K: 捕获内容`（最长 2000 字符/组）。\n\n" +
				"【正则语法】Go RE2 语法（不支持 lookahead/backreference）。\n" +
				"【常用预设】`token[=:]\\s*[\"']([^\"']+)[\"']` / `password=([^&]+)` / `(eyJ[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+)` (JWT)。\n" +
				"【调用示例】\n" +
				"  抠 token：`{\"text\":\"<html>...token=\\\"abc123xyz\\\"...</html>\",\"pattern\":\"token[=:]\\\\s*[\\\"']([^\\\"']+)[\\\"']\"}`\n" +
				"  抠邮箱：`{\"text\":\"联系我们 admin@x.com 或 test@x.cn\",\"pattern\":\"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\\\.[A-Za-z]{2,}\"}`\n" +
				"  抠链接：`{\"text\":\"<a href='/a/1'>a</a><a href='/a/2'>b</a>\",\"pattern\":\"href=\\\"([^\\\"]+)\\\"\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":    map[string]any{"type": "string", "description": "待提取的文本（直接传上次工具输出的 body 即可）"},
					"pattern": map[string]any{"type": "string", "description": "Go RE2 正则表达式；带子组返回各组，否则返回完整匹配"},
				},
				"required": []string{"text", "pattern"},
			},
			Danger:  false,
			Execute: executeExtractRegex,
		},
		{
			Name: "decode_text",
			Description: "文本编解码转换。\n" +
				"【encoding 取值】base64_encode / base64_decode / url_encode / url_decode / hex_encode / hex_decode / html_escape / html_unescape / to_upper / to_lower。\n" +
				"【用途】构造/还原 payload：URL 编码 SQL 注入字符、HTML 实体绕过 XSS filter、Base64 解码 JWT 三段、十六进制还原二进制字符串等。\n" +
				"【调用示例】\n" +
				"  URL 编码 SQL 注入：`{\"text\":\"' OR 1=1--\",\"encoding\":\"url_encode\"}` → `%27%20OR%201%3D1--`\n" +
				"  Base64 解码 JWT 头：`{\"text\":\"eyJhbGciOiJIUzI1NiJ9\",\"encoding\":\"base64_decode\"}` → `{\"alg\":\"HS256\"}`\n" +
				"  HTML 实体解码：`{\"text\":\"&lt;script&gt;alert(1)&lt;/script&gt;\",\"encoding\":\"html_unescape\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":     map[string]any{"type": "string", "description": "待处理文本"},
					"encoding": map[string]any{"type": "string", "description": "转换方式：base64_encode/base64_decode/url_encode/url_decode/hex_encode/hex_decode/html_escape/html_unescape/to_upper/to_lower"},
				},
				"required": []string{"text", "encoding"},
			},
			Danger:  false,
			Execute: executeDecodeText,
		},
	}
}

// executeExtractRegex 正则提取
func executeExtractRegex(_ context.Context, args map[string]any, _ *Session) ToolResult {
	text := argsGetString(args, "text")
	pattern := argsGetString(args, "pattern")
	if pattern == "" {
		return ToolResult{Success: false, Output: "错误: pattern 参数为空"}
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 正则表达式无效 " + err.Error()}
	}

	// 先找子匹配组，无组则取整体匹配
	matches := re.FindAllStringSubmatch(text, 100)
	if len(matches) == 0 {
		return ToolResult{Success: true, Output: "无匹配结果"}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("共 %d 处匹配:\n", len(matches)))
	for i, m := range matches {
		if len(m) > 1 {
			// 带子匹配组：输出组名/组序号
			for g := 1; g < len(m); g++ {
				sb.WriteString(fmt.Sprintf("[%d] 组%d: %s\n", i+1, g, truncateText(m[g], 2000)))
			}
		} else {
			sb.WriteString(fmt.Sprintf("[%d] %s\n", i+1, truncateText(m[0], 2000)))
		}
	}
	return ToolResult{Success: true, Output: sb.String()}
}

// executeDecodeText 文本编解码
func executeDecodeText(_ context.Context, args map[string]any, _ *Session) ToolResult {
	text := argsGetString(args, "text")
	encoding := strings.ToLower(strings.TrimSpace(argsGetString(args, "encoding")))

	var result string
	var err error
	switch encoding {
	case "base64_encode":
		result = base64.StdEncoding.EncodeToString([]byte(text))
	case "base64_decode":
		decoded, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
		err = decErr
		result = string(decoded)
	case "url_encode":
		result = url.QueryEscape(text)
	case "url_decode":
		result, err = url.QueryUnescape(text)
	case "hex_encode":
		result = hex.EncodeToString([]byte(text))
	case "hex_decode":
		decoded, decErr := hex.DecodeString(strings.TrimSpace(text))
		err = decErr
		result = string(decoded)
	case "html_escape":
		result = htmlEscape(text)
	case "html_unescape":
		result = htmlUnescape(text)
	case "to_upper":
		result = strings.ToUpper(text)
	case "to_lower":
		result = strings.ToLower(text)
	default:
		return ToolResult{Success: false, Output: "错误: 不支持的编码方式 " + encoding}
	}

	if err != nil {
		return ToolResult{Success: false, Output: "错误: 转换失败 " + err.Error()}
	}
	return ToolResult{Success: true, Output: truncateText(result, maxObservationBody)}
}

// htmlEscape HTML 实体转义（只处理最常用的五个字符，与模型预期一致）
func htmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&#34;",
		"'", "&#39;",
	)
	return r.Replace(s)
}

// htmlUnescape HTML 实体还原（含常见命名实体与十/十六进制数字实体）
func htmlUnescape(s string) string {
	r := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&#34;", `"`,
		"&quot;", `"`,
		"&#39;", "'",
		"&#x27;", "'",
	)
	out := r.Replace(s)

	// 数字实体（&#NN; / &#xHH;）逐个解析
	if strings.Contains(out, "&#") {
		out = numericEntityPattern.ReplaceAllStringFunc(out, func(ent string) string {
			var code int
			var err error
			if strings.HasPrefix(strings.ToLower(ent), "&#x") {
				var code64 int64
				code64, err = strconv.ParseInt(ent[3:len(ent)-1], 16, 32)
				code = int(code64)
			} else {
				code, err = strconv.Atoi(ent[2 : len(ent)-1])
			}
			if err != nil || code <= 0 || code > 0x10FFFF {
				return ent
			}
			return string(rune(code))
		})
	}
	return out
}
