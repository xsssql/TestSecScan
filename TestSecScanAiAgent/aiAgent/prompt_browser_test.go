package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestSystemPromptBrowserControl 浏览器操控模式的提示词约束（2026-09-13）。
//
// 背景：用户勾选「优先使用浏览器操控请求」后，AiAgent 确实拉起了浏览器，但 AI 全程仍走 http_request、
// 浏览器只停在首页。根因是提示词约束力不足——提示词组（管理员专属提示词）是长文本且以 http_request
// 流程为主，把浏览器要求写在它前面会被淹没。修复：① 强化模式条款；② 在系统提示词**末尾**追加
// 「与上文冲突时以本条为准」的锁定条款（必须在管理员提示词之后）；③ 开局再注入一条 user 强调指令。
func TestSystemPromptBrowserControl(t *testing.T) {
	off := conf.AiPentestTask{TaskLevel: true, PreferBrowserControl: false}
	on := conf.AiPentestTask{
		TaskLevel: true, PreferBrowserControl: true,
		// 模拟控制器下发的提示词组：明确让 AI 用 http_request，制造"冲突场景"
		PromptContent: "## 默认渗透流程\n请用 http_request 逐个接口发送请求验证。",
	}

	offMsg := buildSystemMessage(off).Content
	if strings.Contains(offMsg, "浏览器操控模式") {
		t.Error("未勾选「优先使用浏览器操控请求」时不应出现浏览器操控要求")
	}

	onMsg := buildSystemMessage(on).Content
	for _, want := range []string{
		"浏览器操控模式",
		"browser_navigate",
		"browser_new_tab",
		"与上文冲突时以本条为准",  // 锁定条款
		"http_request", // 限制说明仍在
	} {
		if !strings.Contains(onMsg, want) {
			t.Errorf("勾选后系统提示词应包含 %q", want)
		}
	}

	// 关键顺序约束：锁定条款必须出现在「管理员专属提示词」之后（末尾优先级更高）
	idxAdmin := strings.Index(onMsg, "管理员专属提示词")
	idxLock := strings.Index(onMsg, "与上文冲突时以本条为准")
	if idxAdmin < 0 || idxLock < 0 {
		t.Fatalf("未找到管理员提示词(%d)或锁定条款(%d)", idxAdmin, idxLock)
	}
	if idxLock < idxAdmin {
		t.Errorf("锁定条款应位于管理员专属提示词之后（admin=%d lock=%d），否则会被提示词组淹没", idxAdmin, idxLock)
	}

	// 开局 user 强化指令
	directive := buildBrowserControlDirective()
	for _, want := range []string{"browser_navigate", "browser_new_tab", "http_request", "只读请求"} {
		if !strings.Contains(directive, want) {
			t.Errorf("开局强化指令应包含 %q", want)
		}
	}
}
