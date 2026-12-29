package aiAgent

import (
	"strings"
	"testing"
)

// R10：支线提问的消息深拷贝
func TestBuildSideQuestionMessages(t *testing.T) {
	// 一段带工具调用的真实形态历史：system + 多轮（用户 → assistant 调工具 → tool 结果 → assistant 总结）
	hist := make([]chatMessage, 0, 80)
	hist = append(hist, chatMessage{Role: "system", Content: "sys"})
	for i := 0; i < 15; i++ {
		hist = append(hist,
			chatMessage{Role: "user", Content: "step"},
			chatMessage{Role: "assistant", ToolCalls: []llmToolCall{{ID: "c" + strings.Repeat("x", i%3+1), Function: llmToolFunction{Name: "http_request"}}}},
			chatMessage{Role: "tool", ToolCallID: "c1", Content: "resp"},
			chatMessage{Role: "assistant", Content: "done"},
		)
	}
	out := buildSideQuestionMessages(hist, sideQuestionRecentMsg)
	if out[0].Role != "system" {
		t.Fatal("应保留首条")
	}
	// 2026-12-20：不带工具的补全不能带 tool_calls / tool 消息（服务商回 400），调用改写成一句话、
	// 工具结果转成 user 文本，相邻同角色合并——所以条数会少于截取的条数
	for _, m := range out {
		if len(m.ToolCalls) != 0 || m.Role == "tool" {
			t.Fatalf("支线上下文里仍有工具调用形态：%+v", m)
		}
	}
	if len(out) < 2 || len(out) > sideQuestionRecentMsg+1 {
		t.Fatalf("改写后的条数应在 2 与 %d 之间，实际 %d", sideQuestionRecentMsg+1, len(out))
	}
	joined := ""
	for _, m := range out {
		joined += m.Content + "\n"
	}
	if !strings.Contains(joined, "http_request") || !strings.Contains(joined, "【工具返回】") {
		t.Fatalf("工具调用与结果应以文字形式保留：%q", joined)
	}
	// 深拷贝：改副本不影响原历史
	out[1].Content = "changed"
	if hist[1].Content == "changed" || len(hist[2].ToolCalls) != 1 || hist[3].Role != "tool" {
		t.Fatal("副本与原历史共享底层数据")
	}
	if got := buildSideQuestionMessages(nil, 10); len(got) != 0 {
		t.Fatal("空历史应返回空")
	}
	// 纯聊天历史（无工具）不超限时逐条原样
	plain := []chatMessage{{Role: "system", Content: "s"}, {Role: "user", Content: "a"}, {Role: "assistant", Content: "b"}}
	if got := buildSideQuestionMessages(plain, 10); len(got) != 3 || got[1].Content != "a" {
		t.Fatalf("纯聊天历史应原样：%+v", got)
	}
}

// 带工具调用的真实对话改写成无工具形态：无 tool_calls / tool 角色，相邻同角色合并，原历史不变
func TestToToollessConversation(t *testing.T) {
	hist := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "测一下"},
		{Role: "assistant", ToolCalls: []llmToolCall{{ID: "c1", Function: llmToolFunction{Name: "http_request"}}}},
		{Role: "tool", ToolCallID: "c1", Content: strings.Repeat("响应", 2000)},
		{Role: "tool", ToolCallID: "c2", Content: "第二条结果"},
		{Role: "assistant", Content: "", ToolCalls: []llmToolCall{{ID: "c3", Function: llmToolFunction{Name: "finish"}}}},
		{Role: "user", Content: "继续"},
	}
	snapshot := make([]chatMessage, len(hist))
	for i := range hist {
		snapshot[i] = cloneMessage(hist[i])
	}
	out := toToollessConversation(hist)
	roles := make([]string, 0, len(out))
	for _, m := range out {
		roles = append(roles, m.Role)
		if len(m.ToolCalls) != 0 || m.ToolCallID != "" {
			t.Fatalf("仍有工具调用字段：%+v", m)
		}
	}
	if strings.Join(roles, ",") != "system,user,assistant,user,assistant,user" {
		t.Fatalf("角色序列不符：%v", roles)
	}
	if !strings.Contains(out[2].Content, "http_request") || strings.TrimSpace(out[2].Content) == "" {
		t.Fatalf("assistant 应以文字保留调用信息：%q", out[2].Content)
	}
	// 两条 tool 合并成一条 user，且首条被截断
	if !strings.Contains(out[3].Content, "【工具返回】") || !strings.Contains(out[3].Content, "第二条结果") {
		t.Fatalf("工具结果应转成 user 文本并合并：%q", out[3].Content)
	}
	if r := []rune(out[3].Content); len(r) > sideQToolResultMax+200 {
		t.Fatalf("工具结果未截断：%d 字符", len(r))
	}
	if !strings.Contains(out[4].Content, "finish") {
		t.Fatalf("无正文的调用应只剩一句说明：%q", out[4].Content)
	}
	// 原历史不变
	for i := range hist {
		if len(hist[i].ToolCalls) != len(snapshot[i].ToolCalls) || hist[i].Content != snapshot[i].Content || hist[i].Role != snapshot[i].Role {
			t.Fatalf("原历史被改动：第 %d 条", i)
		}
	}
}
