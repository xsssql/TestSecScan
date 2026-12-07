package common

import (
	"path/filepath"
	"regexp"
	"strings"
)

// 定义允许的完整路径字符白名单：字母、数字、下划线、中划线、正斜杠、反斜杠、点、冒号
var safePathRegex = regexp.MustCompile(`^[a-zA-Z0-9_\-/\\:\.]+$`)

// ValidateAndSanitizePath 校验并清洗路径
// 如果包含非法字符则替换为空。如果是纯 ABC 这种或合法路径则安全放行。
// 如果最终结果为空或包含路径穿越，则返回 fallback (参数2)。
func ValidateAndSanitizePath(inputPath string, fallback string) string {
	inputPath = strings.TrimSpace(inputPath)
	if inputPath == "" {
		return fallback
	}

	// 1. 如果完全符合安全字符（例如纯 ABC、绝对路径、相对路径），直接进行路径穿越校验后放行
	// 这样可以避免对正常路径进行不必要的暴力替换
	if safePathRegex.MatchString(inputPath) {
		// 统一清理并检查穿越
		cleaned := filepath.Clean(inputPath)
		if strings.Contains(cleaned, "..") {
			return fallback
		}
		return cleaned
	}

	// 2. 如果包含不在白名单内的杂质字符，则将这些非法字符替换为空
	// 回退到你最初的逻辑：仅保留字母、数字、下划线、中划线（如果你需要连同斜杠一起保留，可以把 / \ . : 加进下面的正则）
	// 这里根据你上一轮的需求，保留路径符号以防误杀路径：
	sanitizer := regexp.MustCompile(`[^a-zA-Z0-9_\-/\\:\.]`)
	sanitized := sanitizer.ReplaceAllString(inputPath, "")

	if sanitized == "" {
		return fallback
	}

	// 3. 规范化并进行路径穿越（..）校验
	cleaned := filepath.Clean(sanitized)
	if strings.Contains(cleaned, "..") {
		return fallback
	}

	return cleaned
}

// IsAlphaNumeric 判断字符串是否仅包含大小写字母和数字-_
func IsAlphaNumeric(s string) bool {
	if s == "" {
		return false // 如果允许空字符串，可改为 return true
	}

	for _, c := range s {
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '_' {
			continue
		}
		return false
	}

	return true
}
