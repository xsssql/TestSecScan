package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 渗透思维链段落 + 会话级提示词安全合入（2026-12-19）单测
// ============================================================================

func TestSystemPromptContainsMethodologyBeforeConstraints(t *testing.T) {
	task := conf.AiPentestTask{TaskLevel: true, TargetScope: []string{"a.com"},
		PromptContent: "===提示词组：默认渗透流程===\n逐步验证"}
	sys := buildSystemMessage(task).Content
	// 思维链在最前（怎么想），硬性约束与防注入紧随（代码拥有），提示词组在其后、安全尾部之前
	order := []string{"## 渗透思维链", "## 硬性约束", "## 防提示词注入", "===提示词组：默认渗透流程===", "## 危险动作确认", "## 本次任务目标白名单"}
	pos := -1
	for _, want := range order {
		i := strings.Index(sys, want)
		if i < 0 {
			t.Fatalf("系统提示词缺少 %q", want)
		}
		if i < pos {
			t.Fatalf("段落顺序错误：%q 应在其后一段之前", want)
		}
		pos = i
	}
	// 目标白名单是最后一段（目标锚点在末尾：任何下发的提示词之后重述边界）
	if !strings.HasSuffix(strings.TrimSpace(sys), "a.com") {
		t.Fatal("目标白名单应为系统提示词的最后一段")
	}
}

func TestMethodologyCoversGatesShippedInCode(t *testing.T) {
	// 提示词与写路径门禁一一对应：门禁上线了，提示词里必须有对应的"为什么"
	for _, want := range []string{"ledger", "scope.untested", "outcome=blocked", "report_vuln",
		"verdict", "poe", "measured_impact", "negative_control", "search_output", "零发现是合法结果",
		"risk_confirmed=true", "逐字"} {
		if !strings.Contains(pentestMethodologyBlock, want) {
			t.Errorf("思维链段落应提及 %q", want)
		}
	}
}

func TestSessionPromptNoLongerReplacesSystemPrompt(t *testing.T) {
	task := conf.AiPentestTask{TaskLevel: true, TargetScope: []string{"a.com"}}
	custom := "## 我的自定义流程\n只测登录接口"
	msg := buildSystemMessageWithSessionPrompt(task, custom)
	if msg.Role != "system" {
		t.Fatal("仍应为 system 消息")
	}
	// 代码拥有的安全段一个都不能少
	for _, want := range []string{"## 硬性约束", "## 防提示词注入", "发现即上报", "## 危险动作确认", "## 本次任务目标白名单", "a.com"} {
		if !strings.Contains(msg.Content, want) {
			t.Errorf("会话级提示词不得挤掉安全段 %q", want)
		}
	}
	if !strings.Contains(msg.Content, custom) {
		t.Error("会话级提示词本身应被保留")
	}
	// 位置：在危险动作确认之前（与 task.PromptContent 同位置）
	if strings.Index(msg.Content, custom) > strings.Index(msg.Content, "## 危险动作确认") {
		t.Error("会话级提示词应位于代码拥有的安全尾部之前")
	}
}

func TestSessionPromptEmptyOrDuplicate(t *testing.T) {
	task := conf.AiPentestTask{TaskLevel: true, PromptContent: "===提示词组：X===\n内容"}
	base := buildSystemMessage(task)
	if got := buildSystemMessageWithSessionPrompt(task, "  "); got.Content != base.Content {
		t.Fatal("空白会话提示词不应改变系统提示词")
	}
	// 与 task.PromptContent 相同内容不重复注入
	dup := buildSystemMessageWithSessionPrompt(task, task.PromptContent)
	if strings.Count(dup.Content, "===提示词组：X===") != 1 {
		t.Fatal("相同内容不应重复注入")
	}
}

func TestAdhocSessionUnaffectedByMethodology(t *testing.T) {
	// 自由对话 / 配置自检会话走专用提示词，不涉及渗透流程
	msg := buildSystemMessage(conf.AiPentestTask{AdhocMode: conf.AdhocModeConfig})
	if strings.Contains(msg.Content, "渗透思维链") {
		t.Fatal("配置自检会话不应带渗透思维链")
	}
}
