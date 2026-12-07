package aiAgent

// ============================================================================
// llm_reasoning_fields_test.go —— 各厂商思考字段名识别（2026-09-16）
// ============================================================================
// 用户要求："推理字段名是按各家惯例硬编码，这个推理要求支持现在各种主流的厂商"。
//
// 现状是各家字段名不统一（reasoning_content / reasoning / thinking / thought / analysis /
// cot / reasoning_details…），只认一种就会在换厂商/换网关时**整段思考静默丢失**
// （现象与"打字机没输出"一样，极难自查）。本文件逐个厂商名验证识别。
// ============================================================================

import (
	"encoding/json"
	"strings"
	"testing"
)

// deltaOf 用真实 JSON 构造 llmStreamDelta（走自定义 UnmarshalJSON，覆盖生产路径）
func deltaOf(t *testing.T, content string, extra map[string]any) *llmStreamDelta {
	t.Helper()
	d := map[string]any{}
	if content != "" {
		d["content"] = content
	}
	for k, v := range extra {
		d[k] = v
	}
	b, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": d}}})
	if err != nil {
		t.Fatalf("构造 JSON: %v", err)
	}
	var chunk llmStreamChunk
	if err := json.Unmarshal(b, &chunk); err != nil {
		t.Fatalf("解析 chunk: %v", err)
	}
	if len(chunk.Choices) == 0 {
		t.Fatal("choices 解析为空")
	}
	return &chunk.Choices[0].Delta
}

// TestReasoningFieldAliasesCoverVendors 覆盖各主流厂商/网关的思考字段名
func TestReasoningFieldAliasesCoverVendors(t *testing.T) {
	cases := []struct {
		field   string
		vendors string
	}{
		{"reasoning_content", "DeepSeek / 智谱GLM / 通义千问 / Kimi / 豆包 / MiniMax / 百川 / 混元 / Grok / 多数网关"},
		{"reasoning", "部分网关改名转发"},
		{"reasoning_text", "部分网关"},
		{"thinking", "Anthropic 兼容层 / 部分国内网关"},
		{"thought", "Gemini 系网关"},
		{"analysis", "部分国内厂商"},
		{"cot", "chain-of-thought 别名"},
	}
	for _, c := range cases {
		d := deltaOf(t, "", map[string]any{c.field: "思考内容"})
		if got := d.reasoningText(); got != "思考内容" {
			t.Errorf("字段 %s（%s）未识别：got %q —— 该厂商的思考会整段丢失", c.field, c.vendors, got)
		}
	}
}

// TestReasoningDetailsArray OpenRouter 的结构化数组形态（[{type,text}]）
func TestReasoningDetailsArray(t *testing.T) {
	d := deltaOf(t, "", map[string]any{
		"reasoning_details": []map[string]any{
			{"type": "reasoning.text", "text": "第一段"},
			{"type": "reasoning.text", "text": "第二段"},
		},
	})
	if got := d.reasoningText(); got != "第一段第二段" {
		t.Errorf("结构化数组应逐项拼接，got %q", got)
	}
}

// TestReasoningObjectForm 对象形态（取 text/thinking/content）
func TestReasoningObjectForm(t *testing.T) {
	for _, key := range []string{"text", "thinking", "content"} {
		d := deltaOf(t, "", map[string]any{"reasoning": map[string]any{key: "嵌套思考"}})
		if got := d.reasoningText(); got != "嵌套思考" {
			t.Errorf("对象形态 %s 未识别：got %q", key, got)
		}
	}
}

// TestReasoningNotConfusedWithContent 正文与思考互不串道
func TestReasoningNotConfusedWithContent(t *testing.T) {
	d := deltaOf(t, "正式回答", map[string]any{"reasoning_content": "思考过程"})
	if d.Content != "正式回答" {
		t.Errorf("content 被污染：%q", d.Content)
	}
	if got := d.reasoningText(); got != "思考过程" {
		t.Errorf("思考未正确取出：%q", got)
	}
}

// TestReasoningAbsentReturnsEmpty 无思考字段时返回空串（调用方据此不推送）
func TestReasoningAbsentReturnsEmpty(t *testing.T) {
	d := deltaOf(t, "只有正文", nil)
	if got := d.reasoningText(); got != "" {
		t.Errorf("无思考字段应为空串，got %q", got)
	}
}

// TestReasoningIgnoresNonTextTypes 字段名撞车时宁可不取（数字/布尔/null 不是思考）
func TestReasoningIgnoresNonTextTypes(t *testing.T) {
	for _, v := range []any{123, true, nil, []any{}} {
		d := deltaOf(t, "", map[string]any{"reasoning": v})
		if got := d.reasoningText(); got != "" {
			t.Errorf("值 %v 不应被当作思考文本，got %q", v, got)
		}
	}
}

// TestReasoningAliasPriority 多个别名同时出现时按表内顺序取（先命中先取）
func TestReasoningAliasPriority(t *testing.T) {
	d := deltaOf(t, "", map[string]any{
		"reasoning_content": "首选",
		"thinking":          "次选",
	})
	if got := d.reasoningText(); got != "首选" {
		t.Errorf("应按别名表顺序取 reasoning_content，got %q", got)
	}
}

// TestReasoningFieldAliasesNonEmpty 别名表不得为空（护栏自证）
func TestReasoningFieldAliasesNonEmpty(t *testing.T) {
	if len(reasoningFieldAliases) < 5 {
		t.Fatalf("别名表只有 %d 项，覆盖不足", len(reasoningFieldAliases))
	}
	// 必须都非空且无重复（重复项会让优先级歧义）
	seen := map[string]bool{}
	for _, a := range reasoningFieldAliases {
		if strings.TrimSpace(a) == "" {
			t.Error("别名表含空项")
		}
		if seen[a] {
			t.Errorf("别名表重复项: %s", a)
		}
		seen[a] = true
	}
}
