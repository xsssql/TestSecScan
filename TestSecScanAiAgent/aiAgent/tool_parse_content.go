package aiAgent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
)

// ============================================================================
// tool_parse_content.go —— Content 文本 Tool Call 兜底解析
// ============================================================================
// 当模型（Ollama / 小模型等）把工具调用写在 content 文本而非结构化 tool_calls 字段时，
// 本文件提供的 parseContentToolCalls 从 content 中提取并构造 llmToolCall。
//
// 支持三种格式：
//   1. 整段十六进制编码：  0x7b226e616d65223a...  （解码后为 {"name":"...","arguments":"..."}）
//   2. 整段 base64 编码：  base64:eyJuYW1lIjoidHlwZV9uYW1lIi4uLn0=
//   3. 自然语言格式：      http_request({"url": "...", "body": "..."})
//
// 括号配对使用深度计数算法，正确处理字符串字面量内的 {}/}（如 body 中的 {\"a\":1}）。
// 解析失败时返回 nil 数组，静默降级走原有 "提示 AI 调用工具" 路径。
// ============================================================================

// extractBraceContent 从 s[startIdx] 开始（startIdx 必须指向开 brace `{`），
// 返回与之配对的 `}` 之前的内容（不含两端花括号）。
// 正确跳过字符串字面量内的 {}/}，避免转义字符干扰。
func extractBraceContent(s string, startIdx int) (string, bool) {
	if startIdx < 0 || startIdx >= len(s) || s[startIdx] != '{' {
		return "", false
	}
	// startIdx 处已是开 brace，深度 1
	// 从 startIdx+1 开始扫描，遇到 { 加 1，遇到 } 减 1
	depth := 1
	inString := false
	escaped := false
	for i := startIdx + 1; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if ch == '{' {
			depth++
			continue
		}
		if ch == '}' {
			depth--
			if depth == 0 {
				return s[startIdx+1 : i], true
			}
			if depth < 0 {
				return "", false
			}
		}
	}
	return "", false
}

// tempToolCallRaw 用于解码整段编码格式（三种变体）的临时结构
type tempToolCallRaw struct {
	Name         string          `json:"name"`          // 标准格式
	FunctionName string          `json:"function_name"` // Hermes/Qwen 变体
	Arguments    string          `json:"arguments"`     // 标准格式：JSON 字符串
	Args         json.RawMessage `json:"args"`          // 变体格式：直接 JSON 对象
}

// parseContentToolCalls 从 content 文本中提取工具调用。
// knownTools 为当前 session 启用的工具名白名单（防止 prompt injection）。
// 返回的 llmToolCall 数组中 ID 已生成为 uuid，Type 固定为 "function"。
// 静默兜底：解析失败或无结果时返回 nil，不报错。
func parseContentToolCalls(content string, knownTools []string) []llmToolCall {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 64*1024 {
		return nil
	}
	if len(knownTools) == 0 {
		return nil
	}

	// 建立工具名集合（用于快速查找）和排序列表（长名优先匹配）
	knownSet := make(map[string]bool, len(knownTools))
	for _, n := range knownTools {
		knownSet[n] = true
	}
	// 按长度降序排列：先匹配 "http_request" 再匹配 "http"
	sortedTools := make([]string, len(knownTools))
	copy(sortedTools, knownTools)
	sort.Slice(sortedTools, func(i, j int) bool {
		return len(sortedTools[i]) > len(sortedTools[j])
	})

	// ── 第一步：尝试整段编码格式（0x... / hex:... / base64:...）──────────
	encodedCalls := parseFullEncodedCalls(content)
	if len(encodedCalls) > 0 {
		var result []llmToolCall
		for _, c := range encodedCalls {
			if knownSet[c.Function.Name] {
				result = append(result, c)
			}
		}
		if len(result) > 0 {
			return result
		}
	}

	// ── 第二步：扫描自然语言 function_name({...}) 格式 ─────────────────
	var calls []llmToolCall
	// 用 content（原始大小写）和 lowerContent（用于搜索）双字符串
	// matchedEnd 记录已匹配区域的最右位置，搜索时跳过
	matchedEnd := 0
	lowerContent := strings.ToLower(content)

	for _, toolName := range sortedTools {
		search := toolName + "("
		// 在 matchedEnd 之后的区域搜索
		searchFrom := 0
		for {
			idx := -1
			// 从 searchFrom 开始找下一个匹配
			for i := searchFrom; i <= len(lowerContent)-len(search); i++ {
				if lowerContent[i:i+len(search)] == search {
					idx = i
					break
				}
			}
			if idx < 0 || idx < matchedEnd {
				break
			}
			// 确认大小写一致
			prefix := content[idx : idx+len(search)]
			if !strings.EqualFold(prefix, search) {
				searchFrom = idx + 1
				continue
			}
			// 跳过前缀中的空白字符
			innerStart := idx + len(search)
			for innerStart < len(content) && (content[innerStart] == ' ' || content[innerStart] == '\t' || content[innerStart] == '\n' || content[innerStart] == '\r') {
				innerStart++
			}
			if innerStart >= len(content) || content[innerStart] != '{' {
				searchFrom = idx + 1
				continue
			}
			inner, ok := extractBraceContent(content, innerStart)
			if !ok {
				searchFrom = idx + 1
				continue
			}
			// 验证 JSON 有效性：extractBraceContent 返回不含外层 { }，需补回
			var args map[string]any
			if err := json.Unmarshal([]byte("{"+inner+"}"), &args); err != nil {
				searchFrom = idx + 1
				continue
			}
			if !knownSet[toolName] {
				// 未知工具：跳过但更新 searchFrom，避免死循环
				searchFrom = idx + 1
				continue
			}
			argsJSON, _ := json.Marshal(args)
			// 记录本工具已匹配（避免同一工具名重复匹配），并记录 matchedEnd
			endPos := innerStart + 1 + len(inner)
			if endPos > matchedEnd {
				matchedEnd = endPos
			}
			// 本工具名只匹配一次
			searchFrom = endPos
			calls = append(calls, llmToolCall{
				ID:   uuid.New().String(),
				Type: "function",
				Function: llmToolFunction{
					Name:      toolName,
					Arguments: string(argsJSON),
				},
			})
			break
		}
	}

	return calls
}

// parseFullEncodedCalls 尝试从 content 中检测并解码整段编码格式。
// 支持三种前缀：0x...、hex:...、base64:...
// 解码后的 JSON 可能是以下三种格式之一：
//
//	a) {"name": "...", "arguments": "..."}
//	b) {"name": "...", "args": {...}}
//	c) {"function_name": "...", "args": {...}}
//
// 返回构造好的 llmToolCall 列表（未做工具名白名单过滤，由调用方负责）。
func parseFullEncodedCalls(content string) []llmToolCall {
	var calls []llmToolCall

	// 按行和行内两种模式检测前缀
	// 模式 1：一行或多行 content 以 0x / hex: / base64: 开头
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 3 {
			continue
		}
		decoded, ok := tryDecodeEncoded(line)
		if !ok {
			continue
		}
		call, ok := decodeToToolCall(decoded)
		if ok {
			calls = append(calls, call)
			// 注意：整段编码通常只有一条 tool_call，匹配到即停止
			return calls
		}
	}

	// 模式 2：content 内嵌编码（AI 在解释文字中间写了编码）
	// 尝试整段 content 本身作为编码
	decoded, ok := tryDecodeEncoded(strings.TrimSpace(content))
	if ok {
		call, ok := decodeToToolCall(decoded)
		if ok {
			calls = append(calls, call)
		}
	}

	return calls
}

// tryDecodeEncoded 尝试解码一行字符串的前缀编码（0x/hex:/base64:）。
// 返回解码后的原始字节内容（UTF-8 字符串）和是否成功。
func tryDecodeEncoded(s string) (string, bool) {
	if len(s) < 3 {
		return "", false
	}
	// 0x 前缀
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		hex := s[2:]
		if len(hex)%2 != 0 {
			return "", false
		}
		bytes, err := parseHex(hex)
		if err != nil {
			return "", false
		}
		return string(bytes), true
	}
	// hex: 前缀
	if strings.HasPrefix(strings.ToLower(s), "hex:") {
		hex := s[4:]
		if len(hex)%2 != 0 {
			return "", false
		}
		bytes, err := parseHex(hex)
		if err != nil {
			return "", false
		}
		return string(bytes), true
	}
	// base64: 前缀
	if strings.HasPrefix(strings.ToLower(s), "base64:") {
		b64 := s[7:]
		dec, err := decodeBase64(b64)
		if err != nil {
			return "", false
		}
		return string(dec), true
	}
	return "", false
}

// decodeBase64 尝试标准 base64，失败则尝试 URL-safe 变体。
func decodeBase64(s string) ([]byte, error) {
	dec, err := decodeBase64Std(s)
	if err == nil {
		return dec, nil
	}
	return decodeBase64URL(s)
}

func decodeBase64Std(s string) ([]byte, error) {
	return decodeBase64WithEncoding(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/")
}

func decodeBase64URL(s string) ([]byte, error) {
	return decodeBase64WithEncoding(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_")
}

func decodeBase64WithEncoding(s string, chars string) ([]byte, error) {
	// 简单的 base64 解码实现（无第三方依赖）
	lookup := make(map[byte]int, 256)
	for i := 0; i < len(chars); i++ {
		lookup[chars[i]] = i
	}
	// 移除末尾 padding
	s = strings.TrimRight(s, "=")
	if len(s) == 0 {
		return []byte{}, nil
	}
	result := make([]byte, 0, len(s)*6/8)
	// 每 4 个字符解码为 3 个字节
	for i := 0; i+4 <= len(s); i += 4 {
		var val uint32
		for j := 0; j < 4; j++ {
			v, ok := lookup[s[i+j]]
			if !ok {
				return nil, fmt.Errorf("invalid base64 char")
			}
			val = val<<6 | uint32(v)
		}
		result = append(result, byte(val>>16), byte(val>>8), byte(val))
	}
	// 处理末尾余数（2 或 3 字符）
	remain := len(s) % 4
	if remain == 2 {
		var val uint32
		for j := 0; j < 2; j++ {
			v, ok := lookup[s[len(s)-2+j]]
			if !ok {
				return nil, fmt.Errorf("invalid base64 char")
			}
			val = val<<6 | uint32(v)
		}
		result = append(result, byte(val>>4))
	} else if remain == 3 {
		var val uint32
		for j := 0; j < 3; j++ {
			v, ok := lookup[s[len(s)-3+j]]
			if !ok {
				return nil, fmt.Errorf("invalid base64 char")
			}
			val = val<<6 | uint32(v)
		}
		result = append(result, byte(val>>10), byte(val>>2))
	}
	return result, nil
}

// decodeToToolCall 将解码后的 JSON 文本解析为 llmToolCall。
// 支持三种 JSON 格式，见 parseFullEncodedCalls 注释。
func decodeToToolCall(decoded string) (llmToolCall, bool) {
	decoded = strings.TrimSpace(decoded)
	if decoded == "" {
		return llmToolCall{}, false
	}

	var raw tempToolCallRaw
	if err := json.Unmarshal([]byte(decoded), &raw); err != nil {
		return llmToolCall{}, false
	}

	var name string
	var argsJSON string

	if raw.Name != "" {
		// 格式 a 或 b
		name = raw.Name
		if raw.Arguments != "" {
			// 格式 a: arguments 已是 JSON 字符串
			argsJSON = raw.Arguments
		} else if len(raw.Args) > 0 {
			// 格式 b: args 是 JSON 对象，转为字符串
			argsJSON = string(raw.Args)
		} else {
			return llmToolCall{}, false
		}
	} else if raw.FunctionName != "" {
		// 格式 c: Hermes/Qwen 变体
		name = raw.FunctionName
		if len(raw.Args) > 0 {
			argsJSON = string(raw.Args)
		} else {
			return llmToolCall{}, false
		}
	} else {
		return llmToolCall{}, false
	}

	// 验证 name 非空、argsJSON 为合法 JSON
	if name == "" || argsJSON == "" {
		return llmToolCall{}, false
	}
	var argsCheck map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &argsCheck); err != nil {
		return llmToolCall{}, false
	}

	return llmToolCall{
		ID:   uuid.New().String(),
		Type: "function",
		Function: llmToolFunction{
			Name:      name,
			Arguments: argsJSON,
		},
	}, true
}

// ContentToolCallFallbackHint 文本兜底调用格式说明（2026-09-02 新增）
// 当模型（Ollama / 小模型）把工具调用写在 content 文本而非结构化 tool_calls 时，
// 可用以下两种格式把整个工具调用编码后写在 content 中，程序自动识别并执行。
// 用于 http_request / tcp_request / udp_send / file_write / generate_poc 这 5 个
// payload 易含特殊字符（嵌套 JSON、{、}、引号、NULL 字节等）的工具。
const ContentToolCallFallbackHint = "\n【文本兜底调用（备用，复杂 payload 推荐）】\n" +
	"当模型（Ollama / 部分小模型）无法可靠生成结构化 tool_calls 时，可将整个工具调用写入 content 文本，程序自动识别并执行。\n" +
	"格式一（推荐，零转义）：将完整调用 JSON 转为十六进制或 base64 写在一行，程序自动解码\n" +
	"  0x7b226e616d65223a22687474705f7265717565737422...\n" +
	"  或 base64:eyJuYW1lIjoiaHR0cF9yZXF1ZXN0IiwiYXJndW1lbnRzIjoie1...\n" +
	"格式二：直接写 function_name({...})，程序用 {}/{} 平衡算法解析（不是正则匹配最后一个 )），正确处理嵌套 JSON\n" +
	"  http_request({\"url\":\"https://target.com/api\",\"method\":\"POST\",\"body\":\"{\\\"user\\\":\\\"admin\\\"}\"})\n" +
	"  tcp_request({\"host\":\"target.com\",\"port\":6379,\"payload_hex\":\"0x494e464f0d0a\"})\n" +
	"  finish({\"conclusion\":\"漏洞已确认\",\"risk_confirmed\":true,\"report\":\"## 漏洞描述\\n...\"})\n" +
	"两种格式均触发与 tool_calls 完全一致的执行流程（白名单校验、权限分级、事件上报等）。\n"
