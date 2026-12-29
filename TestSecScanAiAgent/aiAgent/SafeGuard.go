package aiAgent

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ============================================================================
// SafeGuard —— 安全护栏：目标白名单强制校验
// ============================================================================
// AI 的所有对外请求（HTTP 工具/浏览器导航）在执行前必须通过本文件的白名单校验，
// 防止模型"跑偏"去请求无关资产（内网地址/第三方网站）。
// 白名单来自控制器下发的 AiPentestTask.TargetScope（由控制器从漏洞 URL/域名提取，
// 已含父域扩展：api.example.com → example.com）。
// ============================================================================

// IsURLAllowed 校验目标 URL 的 host 是否在白名单范围内
// 匹配规则（不区分大小写）：
//  1. host 与白名单项完全相等；
//  2. host 以 "."+白名单项 结尾（子域匹配，如 api.example.com 命中 example.com）；
//  3. 白名单为空 = 不限制（自动触发兜底，正常流程控制器一定下发非空白名单）。
func IsURLAllowed(rawURL string, scope []string) bool {
	// 硬拒绝（2026-12-19，见 safeguard_hardening.go）：云元数据 / 链路本地地址一律不放行，
	// 除非任务白名单逐字列出——必须在"空白名单=不限制"的兜底**之前**判定。
	if reason := deniedHostReason(extractHost(rawURL), scope); reason != "" {
		return false
	}

	if len(scope) == 0 {
		return true // 空白名单不拦截（防御性兜底；正常任务控制器必下发）
	}

	host := extractHost(rawURL)
	if host == "" {
		return false // 无法解析 host 的 URL 一律拒绝
	}

	host = strings.ToLower(host)
	for _, item := range scope {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		if host == item || strings.HasSuffix(host, "."+item) {
			return true
		}
	}
	return false
}

// CheckURLAllowed 带错误信息的白名单校验（工具执行层调用，错误信息回传给模型）
func CheckURLAllowed(rawURL string, scope []string) error {
	if IsURLAllowed(rawURL, scope) {
		return nil
	}
	// 元数据地址被拒时给专门的指引（而不是笼统的"不在白名单"）
	if reason := deniedHostReason(extractHost(rawURL), scope); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	return fmt.Errorf("目标 %s 不在授权范围内（白名单: %v），禁止请求。只能访问任务目标相关的域名/IP",
		truncateText(rawURL, 120), scope)
}

// extractHost 从任意输入中提取 host（支持完整 URL / 裸域名:端口 / IP）
func extractHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	// 完整 URL（带协议）走标准解析
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil {
			return u.Hostname()
		}
		return ""
	}

	// 裸域名/IP：去掉路径与端口
	host := raw
	if idx := strings.Index(host, "/"); idx >= 0 {
		host = host[:idx]
	}
	if idx := strings.LastIndex(host, ":"); idx >= 0 && !strings.Contains(host, "]") {
		// IPv6 字面量（含多个冒号）不裁剪端口
		if !strings.Contains(host, "::") && len(strings.Split(host, ":")) == 2 {
			host = host[:idx]
		}
	}
	return strings.Trim(host, ".")
}

// isDangerousHTTPMethod 判断 HTTP 方法是否属于"危险动作"（会改变目标状态）
// GET/HEAD/OPTIONS 是只读探测，视为安全；POST/PUT/DELETE/PATCH 及自定义方法视为危险，
// 在 dangerConfirm 开启时需要 GUI 人工确认后才会真正执行。
func isDangerousHTTPMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "", "GET", "HEAD", "OPTIONS":
		return false
	default:
		return true
	}
}

// classifyToolPerm 返回工具的最终权限级别（静态声明 + 动态参数综合判定，2026-09-01）
// 判定优先级：DynamicPerm > Perm > DynamicDanger/Danger（旧两档兼容推导）。
// 集中在一处便于测试与审计。
func classifyToolPerm(tool *Tool, args map[string]any) PermLevel {
	if tool == nil {
		return PermConfirm // 未知工具按完全确认处理（最保守）
	}
	// 动态权限判定优先（如 http_request 按 HTTP 方法判定 safe/confirm）
	if tool.DynamicPerm != nil {
		return tool.DynamicPerm(args)
	}
	// 显式设置了 Perm（非零值）直接使用
	if tool.Perm != 0 {
		return tool.Perm
	}
	// 旧两档兼容：未显式设置 Perm 时按 Danger 布尔推导
	if tool.DynamicDanger != nil {
		if tool.DynamicDanger(args) {
			return PermConfirm
		}
		return PermSafe
	}
	if tool.Danger {
		return PermConfirm
	}
	return PermSafe
}

// classifyToolDanger 返回工具的最终危险级别（旧两档接口，兼容既有测试）
// 2026-09-01 起内部实现改为 classifyToolPerm 的包装：confirm 级=危险。
func classifyToolDanger(tool *Tool, args map[string]any) bool {
	return classifyToolPerm(tool, args) == PermConfirm
}

// argsToString 安全地把工具参数转为字符串（用于日志/展示）
func argsToString(args map[string]any) string {
	if len(args) == 0 {
		return "{}"
	}
	jsonBytes, err := jsonMarshal(args)
	if err != nil {
		return fmt.Sprintf("%v", args)
	}
	return string(jsonBytes)
}

// argsGetInt 从参数中取整型（缺失/类型不符返回默认值）
func argsGetInt(args map[string]any, key string, defVal int) int {
	v, ok := args[key]
	if !ok {
		return defVal
	}
	switch n := v.(type) {
	case float64: // JSON 数字反序列化默认 float64
		return int(n)
	case string:
		if i, err := strconv.Atoi(n); err == nil {
			return i
		}
	case int:
		return n
	}
	return defVal
}

// argsGetString 从参数中取字符串
func argsGetString(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// argsGetBool 从参数中取布尔值（JSON bool 反序列化为 Go bool；缺失返回默认值）
func argsGetBool(args map[string]any, key string, defVal bool) bool {
	v, ok := args[key]
	if !ok {
		return defVal
	}
	switch b := v.(type) {
	case bool:
		return b
	case string: // 容错：模型可能传 "true"/"false" 字符串
		if parsed, err := strconv.ParseBool(strings.TrimSpace(b)); err == nil {
			return parsed
		}
	case float64: // 容错：模型可能传 1/0 数字
		return b != 0
	}
	return defVal
}
