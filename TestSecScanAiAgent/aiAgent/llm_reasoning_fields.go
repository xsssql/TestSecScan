package aiAgent

// ============================================================================
// llm_reasoning_fields.go —— 各厂商「思考过程」字段名的识别（2026-09-16）
// ============================================================================
// 背景：推理模型把思考过程放在独立字段里（与正式回答的 `content` 分开）。
// 但**各家命名不统一**，且同一家的不同接入方式（本家直连 / 兼容层 / 聚合网关）也可能不同：
//
//	reasoning_content  DeepSeek、智谱 GLM、通义千问（DashScope 兼容模式）、Kimi/Moonshot、
//	                   豆包/火山方舟、MiniMax、百川、混元、阶跃星辰、Grok(xAI)、
//	                   SiliconFlow/OpenRouter 等多数网关
//	reasoning          部分网关改名转发
//	reasoning_text     部分网关
//	thinking           Anthropic 兼容层的字段名；部分国内网关沿用
//	thought            Gemini 系网关（把 thought 摘要平铺到 delta）
//	analysis           部分国内厂商
//	cot                chain-of-thought 别名
//	reasoning_details  OpenRouter 的结构化数组（[{type,text}]）
//
// 早期实现只认 `reasoning_content` 一种，换个厂商/网关思考就整段丢失（现象与"打字机没输出"相同）。
// 现改为**别名表 + 通用取值**：
//   - 新增厂商只需往 `reasoningFieldAliases` 加一个名字，不必改结构体；
//   - 取值兼容 字符串 / 对象（取 text|thinking|content）/ 数组（逐项同上），
//     因为结构化字段（如 OpenRouter）不是纯字符串。
//
// 设计取舍：**宁可多认几个别名，也不要漏**。误认的后果是"多显示一段文字"（用户能立刻看出不对），
// 而漏认的后果是"思考整段消失且无法自查"——后者正是本轮要修的用户反馈。
// ============================================================================

import (
	"encoding/json"
	"strings"
)

// reasoningFieldAliases 思考过程字段名（按探测优先级；先命中先取）。
//
// 顺序说明：`reasoning_content` 放最前是因为覆盖面最广（多数厂商/网关）；
// 其余按其出现频率排列。**新增厂商请追加到末尾**，不要插队——
// 插队会改变已工作厂商的取值优先级，属于无谓的行为变更。
var reasoningFieldAliases = []string{
	"reasoning_content",
	"reasoning",
	"reasoning_text",
	"thinking",
	"thought",
	"analysis",
	"cot",
	"reasoning_details",
}

// reasoningTextOf 从一段**未知来源的增量对象**里提取思考文本。
//
// 入参 raw 是 delta 的原始键值（保留原始 map 的原因见 llmStreamDelta 的注释）。
// 返回空串表示"这段增量里没有思考内容"——调用方据此决定是否推送。
func reasoningTextOf(raw map[string]json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	for _, name := range reasoningFieldAliases {
		v, ok := raw[name]
		if !ok || len(v) == 0 {
			continue
		}
		if s := jsonTextish(v); s != "" {
			return s
		}
	}
	return ""
}

// jsonTextish 从 JSON 值里取"文本味道"的内容，兼容三种常见形态：
//
//	字符串              → 原样
//	对象                → 取 text / thinking / content 里第一个非空
//	数组                → 逐项递归，按顺序拼接（OpenRouter 的 reasoning_details 是数组）
//
// 其它类型（数字/布尔/null）一律返回空——思考不会是数字，遇到说明字段名撞车了，宁可不取。
func jsonTextish(v json.RawMessage) string {
	t := strings.TrimSpace(string(v))
	if t == "" || t == "null" {
		return ""
	}
	switch t[0] {
	case '"':
		var s string
		if json.Unmarshal(v, &s) == nil {
			return s
		}
	case '{':
		var m map[string]json.RawMessage
		if json.Unmarshal(v, &m) == nil {
			// 结构化思考对象常见键名（不同厂商/网关）
			for _, k := range []string{"text", "thinking", "content", "summary"} {
				if inner, ok := m[k]; ok {
					if s := jsonTextish(inner); s != "" {
						return s
					}
				}
			}
		}
	case '[':
		var arr []json.RawMessage
		if json.Unmarshal(v, &arr) == nil {
			var b strings.Builder
			for _, it := range arr {
				b.WriteString(jsonTextish(it))
			}
			return b.String()
		}
	}
	return ""
}
