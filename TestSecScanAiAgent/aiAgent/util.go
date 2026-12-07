package aiAgent

import (
	"regexp"
	"strconv"
	"strings"
)

// ============================================================================
// util —— 引擎公共常量与工具函数
// ============================================================================

const (
	// maxObservationBody 单条观察结果（HTTP 响应体/页面文本）回传模型的最大字节数。
	// 过大会撑爆上下文并浪费 token，模型可用 extract_regex 工具从截断提示中获知需要提取。
	maxObservationBody = 8 * 1024

	// maxScreenshotBytes 截图经 JPEG 压缩后的软上限（超出仅告警不处理，正常 60 质量远小于此值）
	maxScreenshotBytes = 2 * 1024 * 1024

	// confirmTimeoutSec 危险动作等待用户确认的超时秒数（超时视为拒绝，模型会收到拒绝结果）
	confirmTimeoutSec = 120
)

// numericEntityPattern HTML 数字实体（&#78; / &#x4E2D;）匹配
var numericEntityPattern = regexp.MustCompile(`&#(x[0-9a-fA-F]+|\d+);`)

// truncateText 按 rune 截断文本（中文安全），超长追加省略标记
func truncateText(s string, max int) string {
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "\n...(已截断，原文共 " + strconv.Itoa(len(runes)) + " 字符)"
}

// truncateForLog 单行化并截断日志文本（换行替换为空格，避免刷屏破坏日志行结构）
func truncateForLog(s string, max int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	if max > 0 && len(s) > max {
		return s[:max] + "...(截断)"
	}
	return s
}

// defaultUserAgent HTTP 工具默认 UA（模拟常规浏览器，减少被 WAF 直接拦截的概率）
func defaultUserAgent() string {
	return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
}

// HeaderPair 单个协议头（或 Cookie 键值对）
type HeaderPair struct {
	Name  string
	Value string
}

// parseHeaderLines 解析多行协议头文本（每行 "Name: value"），保留原始顺序，非法行/空行跳过
func parseHeaderLines(text string) []HeaderPair {
	pairs := make([]HeaderPair, 0)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if name == "" {
			continue
		}
		pairs = append(pairs, HeaderPair{Name: name, Value: value})
	}
	return pairs
}

// mergeHeaderPairs 合并协议头：base 为底座，override 中同名头覆盖 base 的值（保持 base 顺序），base 没有的追加尾部
func mergeHeaderPairs(base, override []HeaderPair) []HeaderPair {
	result := make([]HeaderPair, len(base))
	copy(result, base)
	for _, o := range override {
		found := false
		for i := range result {
			if strings.EqualFold(result[i].Name, o.Name) {
				result[i].Value = o.Value
				found = true
				break
			}
		}
		if !found {
			result = append(result, o)
		}
	}
	return result
}

// headerPairsToText 转多行文本（T.HttpUrl 的 headersTextGo 参数格式）
func headerPairsToText(pairs []HeaderPair) string {
	lines := make([]string, 0, len(pairs))
	for _, p := range pairs {
		lines = append(lines, p.Name+": "+p.Value)
	}
	return strings.Join(lines, "\n")
}

// parseHeaderLinesToMap 协议头键值对转 map（chromedp.Headers 用；同名后者覆盖）
func parseHeaderLinesToMap(pairs []HeaderPair) map[string]string {
	m := make(map[string]string, len(pairs))
	for _, p := range pairs {
		m[p.Name] = p.Value
	}
	return m
}

// parseCookieString 解析 "k=v; k2=v2" 格式 Cookie 字符串（无等号的片段跳过）
func parseCookieString(text string) []HeaderPair {
	pairs := make([]HeaderPair, 0)
	for _, part := range strings.Split(text, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		idx := strings.Index(part, "=")
		if idx <= 0 {
			continue
		}
		pairs = append(pairs, HeaderPair{Name: strings.TrimSpace(part[:idx]), Value: strings.TrimSpace(part[idx+1:])})
	}
	return pairs
}
