package aiAgent

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// unescapeBody 将 body 中的标准 C 转义序列还原为原始字节。
// 支持：\r \n \t \\ \" \xHH（十六进制任意字节）。
// 无转义符时返回原字符串（零拷贝）。
func unescapeBody(body string) string {
	if !containsEscape(body) {
		return body
	}
	// Go strconv.Unquote 识别反引号字符串中的所有标准转义（含 \xHH），
	// 且对普通字符（无反斜杠）直接透传，效率高且实现简洁可靠。
	s := "`" + body + "`"
	result, err := strconv.Unquote(s)
	if err != nil {
		// 非法转义（如 \xZZ）返回原文字符串（静默降级，不阻断请求）
		return body
	}
	return result
}

// containsEscape 快速检测是否含转义符（避免不必要的 Unquote 调用）
func containsEscape(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			return true
		}
	}
	return false
}

// ParseHexOrBase64 检测并解码特殊编码的字符串 payload。
// 支持格式：
//   - 0xHEXSTR : 十六进制字符串（字母大小写均可），如 "0x414243" → "ABC"
//   - hex:HEXSTR : 同上，如 "hex:414243" → "ABC"
//   - base64:BASE64STR : base64 编码，如 "base64:SGVsbG8=" → "Hello"
//
// 优先级：先检测 0x/hex: 前缀，再检测 base64: 前缀。
// 返回 (解码结果, 是否为特殊编码格式)。
// 无法解码时返回 (原字符串, false)，静默降级不报错。
func ParseHexOrBase64(s string) (string, bool) {
	if s == "" {
		return s, false
	}
	// 优先检测 0x / hex: 十六进制前缀
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		hex := s[2:]
		if len(hex)%2 != 0 {
			// 奇数长度 hex 静默降级
			return s, false
		}
		bytes, err := parseHex(hex)
		if err != nil {
			return s, false
		}
		return string(bytes), true
	}
	if strings.HasPrefix(strings.ToLower(s), "hex:") {
		hex := s[4:]
		if len(hex)%2 != 0 {
			return s, false
		}
		bytes, err := parseHex(hex)
		if err != nil {
			return s, false
		}
		return string(bytes), true
	}
	// 检测 base64: 前缀
	if strings.HasPrefix(strings.ToLower(s), "base64:") {
		b64 := s[7:]
		dec, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			// 非标准 base64 尝试 URL-safe 编码
			dec, err = base64.URLEncoding.DecodeString(b64)
			if err != nil {
				return s, false
			}
		}
		return string(dec), true
	}
	return s, false
}

// parseHex 解析偶数长度十六进制字符串为字节数组
func parseHex(hex string) ([]byte, error) {
	result := make([]byte, len(hex)/2)
	for i := 0; i < len(hex); i += 2 {
		b, err := strconv.ParseUint(hex[i:i+2], 16, 8)
		if err != nil {
			return nil, err
		}
		result[i/2] = byte(b)
	}
	return result, nil
}
