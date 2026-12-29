package aiAgent

import (
	"os"
	"strings"
)

// ============================================================================
// llm_usage_estimate —— 服务商不返回用量时的估算计费（2026-12-20）
// ============================================================================
// 真实联调实测：某 OpenAI 兼容服务商的流式响应不带 usage，15 次 LLM 调用、上百次工具调用，
// Session.TokenUsage 只记到 24——而传输层的兜底只是"输出字符数 / 4"，完全没有输入上下文。
// 输入（系统提示词 + 全部历史 + 工具 schema）才是大头，且每一轮都重读一遍。
// 后果：maxTokensPerTask 的预算熔断对这类服务商形同虚设。
//
// 做法（借鉴 ARTEX llmrec：usage 缺失时按请求体估算）：在统一漏斗 chatLLM 里，
// 服务商报的用量低于"本次请求输入估算值的一半"时，视为未如实上报，改按估算计费：
//     输入 = （消息正文 + 工具调用参数 + 工具 schema）/ charsPerToken
//     输出 = （回复正文 + 工具调用参数）/ charsPerToken
// 报量充足（≥ 估算的一半）时仍以服务商数字为准。估算偏保守（宁多勿少），因为熔断的目的是兜住费用。
// 开关：TSS_AI_USAGE_ESTIMATE=0 关闭（默认开）。
// ============================================================================

// usageEstimateEnabled 是否启用估算计费
func usageEstimateEnabled() bool {
	return strings.TrimSpace(os.Getenv("TSS_AI_USAGE_ESTIMATE")) != "0"
}

// estimateInputTokens 本次请求输入的估算 token（只算长度，不记内容）
func estimateInputTokens(messages []chatMessage, tools []llmToolDef) int {
	n := 0
	for i := range messages {
		n += len(messages[i].Content)
		for _, tc := range messages[i].ToolCalls {
			n += len(tc.Function.Arguments)
		}
	}
	if b, err := jsonMarshal(tools); err == nil {
		n += len(b)
	}
	return n / charsPerToken
}

// estimateOutputTokens 本次回复的估算 token
func estimateOutputTokens(msg chatMessage) int {
	n := len(msg.Content)
	for _, tc := range msg.ToolCalls {
		n += len(tc.Function.Arguments)
	}
	return n / charsPerToken
}

// reconcileCallTokens 返回应当计费的 token 数，以及它是否来自估算。
// reported>0 且 ≥ 输入估算的一半 → 原样采用；否则用 估算输入 + 估算输出。
// 调用失败（reported 为 0 且无回复）时只按输入估算计——请求确实发出去了。
func reconcileCallTokens(reported int, messages []chatMessage, tools []llmToolDef, reply chatMessage) (int, bool) {
	if !usageEstimateEnabled() {
		return reported, false
	}
	in := estimateInputTokens(messages, tools)
	if reported > 0 && reported*2 >= in {
		return reported, false
	}
	est := in + estimateOutputTokens(reply)
	if est <= 0 {
		return reported, false
	}
	return est, true
}
