package clilang

// lang.go —— 命令行语言解析（2026-11-04 新增）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 四端（控制器 / 扫描节点 / AiAgent / GUI）都已经支持多语言，但命令行一直是
// 固定中文或中英双语并排：英文用户看不懂，中文用户嫌冗长。本包提供：
//
//  1. 系统语言探测（Windows / Linux / macOS 各自实现，见 detect_*.go）；
//  2. 只读读取节点配置里的 Language 键（不触发任何写盘/建目录）；
//  3. 统一的语言优先级：TSS_CLI_LANG 环境变量 > 配置文件 > 系统语言 > en。
//
// **必须在配置/语言包初始化之前可用**：`--help` 要在配置损坏、端口被占、
// 数据库连不上时也能看，所以这里只依赖标准库 + yaml.v3，不 import 各端业务包。

import (
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnvLang 命令行语言强制覆盖（例如 TSS_CLI_LANG=cn / en）。
// 存在它主要是两个用途：自动化脚本固定输出语言；跨平台手工验证时不必改系统设置。
const EnvLang = "TSS_CLI_LANG"

// Normalize 把各种 locale 写法收敛成语言代码。
//
//	zh / zh-CN / zh_CN.UTF-8 / zh-Hans-CN / cn      → cn
//	zh-TW / zh-HK / zh-Hant                          → cn（当前只有简体中文包，
//	                                                    对中文用户显示简体比英文更可用）
//	en / en-US / en_GB.UTF-8                         → en
//	ja / ja-JP                                       → ja（扫描节点已有日文包）
//	C / POSIX / 空                                   → ""（未知，由调用方兜底）
//	fr / de / ...                                    → 基础语言码（用户自加语言包时可用）
func Normalize(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "\"'")
	// 去掉 .UTF-8 / @euro 等修饰；zh_CN.UTF-8 → zh_CN
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	if s == "" || s == "c" || s == "posix" {
		return ""
	}
	base := s
	if i := strings.IndexByte(s, '-'); i > 0 {
		base = s[:i]
	}
	switch base {
	case "zh", "cn":
		return "cn"
	case "en":
		return "en"
	default:
		return base
	}
}

// Resolve 解析命令行最终使用的语言代码。
//
// 优先级：TSS_CLI_LANG > configured（配置文件里的 Language）> 系统语言 > "en"。
// 返回的一定是合法语言代码（不会为空）。
func Resolve(configured string) string {
	if v := Normalize(os.Getenv(EnvLang)); v != "" {
		return v
	}
	if v := Normalize(configured); v != "" {
		return v
	}
	return DetectOS()
}

// Detect 探测命令行应使用的语言：先看 TSS_CLI_LANG（便于测试/临时强制覆盖），
// 再走操作系统的平台实现；无法识别时回落 en。
func Detect() string {
	if v := Normalize(os.Getenv(EnvLang)); v != "" {
		return v
	}
	return DetectOS()
}

// DetectOS 只按操作系统语言探测，**忽略 TSS_CLI_LANG**。
//
// 用途：控制器首次生成 CtlConfig.yaml 时写默认 Language。若这里也用 Detect()，
// 用户为某一次命令临时设的 TSS_CLI_LANG 会被持久化进配置，之后所有日志都变了语言。
func DetectOS() string {
	if v := Normalize(detectSystemLocale()); v != "" {
		return v
	}
	return "en"
}

// HelpLang 把语言代码收敛成共享 CLI 帮助实际提供的语言。
//
// 共享帮助目前只有中文/英文两套（扫描节点的日文包没有 CLI 文案）；
// 中文代码 → cn，其余一律 → en。这样 ja/fr 用户至少能看懂英文，不会看到乱码式混合文本。
func HelpLang(code string) string {
	if Normalize(code) == "cn" {
		return "cn"
	}
	return "en"
}

// ReadLanguage 只读解析配置文件里的 Language 键；文件不存在/解析失败返回 ""。
//
// 必须**绝不能**调用各端的 GetYaml：那些函数在键缺失时会把默认值写盘，而 CLI
// 阶段配置路径可能还没初始化（历史 bug：在 CWD 下凭空建出 CtlConfig.yaml）。
//
// 兼容三种历史形态：
//  1. 顶层 Language: cn                          （当前控制器/扫描节点/AiAgent 样例）
//  2. 嵌套 ai:
//     Language: cn
//  3. 扁平 ai.Language: cn                        （AiAgent SetYaml 的追加形态）
func ReadLanguage(configPath string) string {
	if strings.TrimSpace(configPath) == "" {
		return ""
	}
	raw, err := os.ReadFile(configPath)
	if err != nil || len(raw) == 0 {
		return ""
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	for _, key := range []string{"Language", "language", "ai.Language"} {
		if v := nodeScalar(&doc, key); v != "" {
			return v
		}
	}
	if v := nodeScalar(&doc, "ai", "Language"); v != "" {
		return v
	}
	if v := nodeScalar(&doc, "ai", "language"); v != "" {
		return v
	}
	return ""
}

// nodeScalar 按点分/多段路径取标量值；不是 mapping 或不存在时返回 ""。
func nodeScalar(n *yaml.Node, path ...string) string {
	cur := n
	if cur.Kind == yaml.DocumentNode {
		if len(cur.Content) == 0 {
			return ""
		}
		cur = cur.Content[0]
	}
	for _, key := range path {
		if cur.Kind != yaml.MappingNode {
			return ""
		}
		found := false
		for i := 0; i+1 < len(cur.Content); i += 2 {
			if cur.Content[i].Value == key {
				cur = cur.Content[i+1]
				found = true
				break
			}
		}
		if !found {
			return ""
		}
	}
	if cur.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(cur.Value)
}

// firstEnvLocale 返回第一个可识别的 locale 环境变量（跳过空值/C/POSIX）。
func firstEnvLocale() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.TrimSpace(os.Getenv(name))
		if Normalize(v) != "" {
			return v
		}
	}
	return ""
}
