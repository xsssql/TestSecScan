package scanVuln

import (
	"regexp"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"golang.org/x/net/html"
)

// ============================================================
// XSS 判断（MatchType=xss / Condition=xss，2026-12-22 新增）
// ============================================================
//
// 判定口径：把响应体按浏览器的方式解析成 HTML DOM，只有当「XSS 随机标记」出现在
// **可执行上下文**里才算命中：
//   - <script> 元素文本内（type 为空 / javascript / ecmascript / module）
//   - 事件处理器属性内（on*，如 onerror/onload/onfocus/onmousemove/ontoggle）
//   - javascript: 协议的 URL 属性内（href/src/action/formaction/xlink:href/data）
//   - <iframe srcdoc> 内包含标记且带标签/事件处理器
//
// 以下情况**不命中**（旧版「响应包含标记即命中」的主要误报来源）：
//   - 标记出现在普通文本节点（服务端把 <script> 转义成 &lt;script&gt; 后回显）
//   - 标记出现在普通属性值里（value="&lt;script&gt;..." / title="..."）
//   - 标记出现在 HTML 注释、<textarea>、<title>、<style> 等惰性容器
//   - 响应是 JSON（浏览器不会把 JSON 当 HTML 渲染）
//
// 对比值（Content）可以是：
//   - xss 模板函数生成的随机标记（{{xssMarker}}）
//   - 手写的 alert 表达式（如 alert(document.domain) / alert(1)）
//   - 多行标记（任意一行出现在可执行上下文即命中）
// 对比值为空时自动回落到请求阶段 xss 函数写入上下文的标记（_xss_marker）。

// matchXSSRule 执行 XSS 判断并返回匹配结果（含判定留痕）。
func (s *Scanner) matchXSSRule(rule conf.MatchRule, content string, resp *T.HttpResponse, body string) ruleMatchResult {
	if resp != nil && xssResponseIsJSON(resp, body) {
		return ruleMatchResult{HitResponseIndex: -1}
	}
	markers := xssMarkersFromContent(content)
	if len(markers) == 0 {
		return ruleMatchResult{HitResponseIndex: -1}
	}
	hit, evidence := xssExecutableContext(body, markers)
	if !hit {
		return ruleMatchResult{HitResponseIndex: -1}
	}
	keywords := make([]string, 0, len(markers))
	for _, m := range markers {
		if xssContainsFold(evidence, m) {
			keywords = appendUniqueStr(keywords, m)
		}
	}
	if len(keywords) == 0 {
		keywords = append(keywords, markers[0])
	}
	return ruleMatchResult{Hit: true, Evidence: evidence, Keywords: keywords}
}

// xssMarkersFromContent 从匹配规则对比值里提取要查找的 XSS 标记。
//
// 兼容存量模板的两种写法：
//   - 随机标记：tss2701q / xssabc123
//   - 完整 payload 或片段：</script><script>alert(document.domain)</script>
//     此时提取其中的 alert(...) 表达式作为标记（转义后响应里只会是普通文本，不会命中）。
func xssMarkersFromContent(content string) []string {
	out := make([]string, 0, 2)
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		line = strings.Trim(line, `"'`)
		if line == "" {
			continue
		}
		alerts := extractAlertExprs(line)
		if len(alerts) > 0 {
			for _, a := range alerts {
				out = appendUniqueStr(out, a)
			}
			continue
		}
		// 纯标记（不含标签/空格）：如 tss2701q / xssabc123
		if !strings.ContainsAny(line, "<> \t") {
			out = appendUniqueStr(out, line)
		}
	}
	return out
}

// extractAlertExprs 从文本中提取 alert(...) 表达式（括号配平，忽略引号内的括号）。
func extractAlertExprs(s string) []string {
	lower := strings.ToLower(s)
	var out []string
	searchFrom := 0
	for {
		rel := strings.Index(lower[searchFrom:], "alert")
		if rel < 0 {
			break
		}
		start := searchFrom + rel
		// alert 必须是独立标识符：前一个字符不能是字母/数字/下划线
		if start > 0 && isIdentByte(s[start-1]) {
			searchFrom = start + len("alert")
			continue
		}
		i := start + len("alert")
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) || s[i] != '(' {
			searchFrom = start + len("alert")
			continue
		}
		end := matchBalancedParen(s, i)
		if end < 0 {
			searchFrom = start + len("alert")
			continue
		}
		out = append(out, s[start:end+1])
		searchFrom = end + 1
	}
	return out
}

func isIdentByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// matchBalancedParen 返回与 s[open] 处 '(' 配对的 ')' 下标（跳过引号内内容）；找不到返回 -1。
func matchBalancedParen(s string, open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// xssExecutableContext 解析 HTML DOM，检查任一标记是否处于可执行上下文。
// 返回是否命中 + 判定留痕（命中处的上下文片段）。
func xssExecutableContext(body string, markers []string) (bool, string) {
	if len(markers) == 0 || strings.TrimSpace(body) == "" {
		return false, ""
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return false, ""
	}
	var hit bool
	var evidence string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if hit || n == nil {
			return
		}
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			// <template>/<noscript> 内的内容浏览器不会执行
			if tag == "template" || tag == "noscript" {
				return
			}
			if tag == "script" {
				typ := strings.ToLower(strings.TrimSpace(xssAttrValue(n, "type")))
				if typ == "" || strings.Contains(typ, "javascript") || strings.Contains(typ, "ecmascript") || typ == "module" {
					text := xssNodeText(n)
					if marker, pos, ok := xssFindMarker(text, markers); ok {
						hit = true
						evidence = xssSnippetAround(text, pos, len(marker), 120)
						return
					}
				}
			}
			for _, attr := range n.Attr {
				key := strings.ToLower(attr.Key)
				val := attr.Val
				switch {
				case strings.HasPrefix(key, "on") && len(key) > 2:
					if marker, pos, ok := xssFindMarker(val, markers); ok {
						hit = true
						evidence = key + "=" + xssSnippetAround(val, pos, len(marker), 120)
						return
					}
				case key == "href" || key == "src" || key == "action" || key == "formaction" ||
					key == "xlink:href" || key == "data" || key == "poster":
					if xssIsJavascriptURL(val) {
						if marker, pos, ok := xssFindMarker(val, markers); ok {
							hit = true
							evidence = key + "=" + xssSnippetAround(val, pos, len(marker), 120)
							return
						}
					}
				case key == "srcdoc":
					if marker, pos, ok := xssFindMarker(val, markers); ok && xssLooksExecutableMarkup(val) {
						hit = true
						evidence = "srcdoc=" + xssSnippetAround(val, pos, len(marker), 120)
						return
					}
				case key == "content" && tag == "meta":
					if xssIsJavascriptURL(strings.ToLower(val)) {
						if marker, pos, ok := xssFindMarker(val, markers); ok {
							hit = true
							evidence = "meta refresh=" + xssSnippetAround(val, pos, len(marker), 120)
							return
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil && !hit; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return hit, evidence
}

// xssAttrValue 取元素属性值（大小写不敏感；不存在返回空串）。
func xssAttrValue(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

// xssNodeText 拼接元素下的文本节点（<script> 的正文就是文本节点）。
func xssNodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x == nil {
			return
		}
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// xssFindMarker 在文本里查找任一标记（大小写不敏感），返回命中的标记与下标。
func xssFindMarker(s string, markers []string) (string, int, bool) {
	lower := strings.ToLower(s)
	for _, m := range markers {
		if m == "" {
			continue
		}
		if i := strings.Index(lower, strings.ToLower(m)); i >= 0 {
			return m, i, true
		}
	}
	return "", -1, false
}

func xssContainsFold(s, sub string) bool {
	if sub == "" {
		return false
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

// xssIsJavascriptURL 判断属性值是否是 javascript: 协议（容忍前导空白/控制字符）。
func xssIsJavascriptURL(v string) bool {
	s := strings.TrimLeft(v, " \t\r\n\x00\x0b\x0c")
	// 浏览器解析 URL 时会忽略协议中间的制表符/换行，这里做一次宽松归一
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\t' || s[i] == '\r' || s[i] == '\n' {
			continue
		}
		b.WriteByte(s[i])
	}
	return strings.HasPrefix(strings.ToLower(b.String()), "javascript:")
}

// xssLooksExecutableMarkup srcdoc 属性值里是否包含可执行的标签/事件处理器。
func xssLooksExecutableMarkup(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(low, "<script") || strings.Contains(low, "<svg") || strings.Contains(low, "<img") {
		return true
	}
	return regexpOnAttr.MatchString(low)
}

var regexpOnAttr = regexp.MustCompile(`\bon[a-z]+\s*=`)
