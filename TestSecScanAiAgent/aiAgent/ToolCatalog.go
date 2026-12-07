package aiAgent

import (
	conf "github.com/AiAgent/confType"
)

// ============================================================================
// ToolCatalog —— 内置工具目录上报（2026-09-01）
// ============================================================================
// 注册成功后把工具注册表（buildToolRegistry）的 名称/描述/权限等级 汇总上报控制器，
// 控制器缓存后经 GetAiAgentConfigResult.AgentTools 透传 GUI，技能库配置页的
// 「AiAgent 内置工具」区块据此展示——用户无需翻源码即可知道 AiAgent 实际有哪些技能工具。
// 权限等级说明（PermLevel）：0=完全访问(自动执行) 1=高危提示(留痕放行) 2=完全用户确认。
// ============================================================================

// ToolCatalog 汇总内置工具目录（动态权限工具按默认参数口径上报其兜底级别）
// 2026-09-29：条目按工具名合并控制器下发的多语言增强（ToolCatalogStore——示例入参
// ExampleArgs 与各语言描述块 Languages）；未拿到下发/未命中的条目保持原样
// （描述=源码内嵌中文，GUI 回退显示），外部工具条目不受影响。
func ToolCatalog() []conf.AiToolInfo {
	tools := buildToolRegistry()
	out := make([]conf.AiToolInfo, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		// 动态权限工具（如 http_request 按方法判定）用空参数取默认级别：
		// http_request 空 method 视为 GET → PermSafe，与其最常见用法一致
		info := conf.AiToolInfo{
			Name:        t.Name,
			Description: t.Description,
			Perm:        int(classifyToolPerm(t, nil)),
			External:    t.External,
			ToolDir:     t.ToolDir,
			SignStatus:  conf.ExtToolSignVerified, //能进注册表的必已验签通过
		}
		// 合并控制器下发的多语言描述/示例入参（键=工具名；外部工具名不会命中，天然隔离）
		if ex, langs, ok := toolCatalogExtrasFor(t.Name); ok {
			info.ExampleArgs = ex
			info.Languages = langs
		}
		out = append(out, info)
	}
	// 2026-09-19：并入**磁盘实况**清单（含未签名/验签失败项）。
	// 注册表里只有验签通过的工具，但 GUI 必须看到未签名项才能提示"这些可能是恶意工具"，
	// 故把 ExternalToolCatalog() 的条目补进来（按工具名去重，注册表条目优先）。
	seen := make(map[string]struct{}, len(out))
	for _, t := range out {
		if t.External {
			seen[t.Name] = struct{}{}
		}
	}
	for _, it := range ExternalToolCatalog() {
		if _, dup := seen[it.Name]; dup {
			continue
		}
		out = append(out, it)
	}
	return out
}
