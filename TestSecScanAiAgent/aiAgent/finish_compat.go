package aiAgent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ============================================================================
// finish_compat —— finish 入参的旧格式兼容（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R7）
// ============================================================================
// 预置提示词组（service/AiSeedPrompts*.go）里的 finish 示例仍是旧格式：evidence 是对象、
// 外加 risk_level / impact / poc / remediation，而工具 schema 早已是扁平字符串字段。
// 模型照示例输出时这些内容会被 json.Unmarshal 静默丢掉——结论只剩一句话，证据全没了。
// 这里在**写路径**兜住：旧字段映射到现字段，不推断 risk_confirmed（风险与否只认模型明说）。
// 提示词组示例本身的修正涉及 seed 版本与用户已装配置的合并，另列。
// ============================================================================

// normalizeLegacyFinishArgs 把旧格式字段并入现字段（只补空缺，不覆盖模型按新格式填的值）
func normalizeLegacyFinishArgs(argsJSON string, a *finishToolArgs) {
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(argsJSON), &raw) != nil || len(raw) == 0 {
		return
	}
	str := func(k string) string {
		var v string
		if json.Unmarshal(raw[k], &v) == nil {
			return strings.TrimSpace(v)
		}
		return ""
	}
	// evidence 是对象：压成「键: 值」逐行
	if strings.TrimSpace(a.Evidence) == "" {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw["evidence"], &obj) == nil && len(obj) > 0 {
			keys := make([]string, 0, len(obj))
			for k := range obj {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var lines []string
			for _, k := range keys {
				var v any
				if json.Unmarshal(obj[k], &v) != nil {
					continue
				}
				lines = append(lines, k+": "+strings.Join(strings.Fields(fmt.Sprint(v)), " "))
			}
			a.Evidence = strings.Join(lines, "；")
		}
	}
	// report 缺失时用旧字段拼一份简报
	if strings.TrimSpace(a.Report) == "" {
		var sb strings.Builder
		if v := str("impact"); v != "" {
			sb.WriteString("影响：" + v + "\n")
		}
		if v := str("poc"); v != "" {
			sb.WriteString("复现：" + v + "\n")
		}
		if v := str("remediation"); v != "" {
			sb.WriteString("修复建议：" + v + "\n")
		}
		a.Report = strings.TrimSpace(sb.String())
	}
	// risk_level → verdict 的提示性映射：只在模型既没给 verdict 也没给 risk_confirmed 时用作"推定"
	if a.Verdict == "" && !a.RiskConfirmed {
		switch strings.ToLower(str("risk_level")) {
		case "critical", "high", "medium", "low", "4", "3", "2", "1":
			a.Verdict = verdictPresumed
			a.Poe = poeLive
		}
	}
}

// finishLegacyDrift 提示词组里的 finish 示例若仍用旧字段，返回其中出现的旧字段名（测试 / 诊断用）
func finishLegacyFieldNames(exampleJSON string) []string {
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(exampleJSON), &raw) != nil {
		return nil
	}
	var names []string
	for _, k := range []string{"risk_level", "impact", "poc", "remediation"} {
		if _, ok := raw[k]; ok {
			names = append(names, k)
		}
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw["evidence"], &obj) == nil && len(obj) > 0 {
		names = append(names, "evidence(对象)")
	}
	return names
}
