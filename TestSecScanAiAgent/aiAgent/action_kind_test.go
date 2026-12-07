package aiAgent

// ============================================================================
// action_kind_test.go —— action 事件的「工具名 / 动作来源」发射契约（2026-09-16）
// ============================================================================
// 由来（用户实测反馈）：某个会话里「调用工具」后面**是空的**（用户描述"一个横线"）。
// 直接读库/事件文件确认：该会话 39 条 action 的 `Tool` 全为空——
// 它们都来自**代码审计自动构建 POC** 路径（aiAgent/audit_auto_poc.go），
// 而该处 SendProgress 的 tool 参数传了 ""（ReAct 侧的 Agent.go 传的是 toolName，正常）。
//
// 修法（用户指定）：
//   - `Tool` 填**真实动词** http_request（它确实用任务网络配置发了一次真实 HTTP 请求，
//     与 ReAct 同名可让图标/命名一致，也避免排查时误判"没发请求"）；
//   - `Kind='audit_poc'` 标出**动作来源**，让 GUI 与模型主动选的工具区分开（渲染「构建 POC」）。
//
// 本文件用**源码级断言**盯住这两点：该分支要构造 verdict 才能跑到，
// 纯行为测试成本高；而"参数传空"正是这里踩过的坑，形态断言足够拦住回归。
// ============================================================================

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestAuditPocActionSendsToolAndKind 审计自动 POC 的 action 必须同时带上真实工具名与来源标记
func TestAuditPocActionSendsToolAndKind(t *testing.T) {
	raw, err := os.ReadFile("audit_auto_poc.go")
	if err != nil {
		t.Fatalf("读取 audit_auto_poc.go: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "conf.AiEventKindAuditPoc") {
		t.Fatal("审计自动 POC 的 action 未标记来源（Kind）—— GUI 无法与普通工具调用区分")
	}
	if !strings.Contains(src, `"http_request"`) {
		t.Fatal(`审计自动 POC 的 action 未填真实工具名（应为 "http_request"）—— ` +
			`界面会显示空胶囊（用户报告的症状）`)
	}
	// 必须走"能设定来源（Kind）"的发射入口，而不是旧 SendProgress 的 7 参数形态。
	// 2026-09-17：入口从 SendProgressKind 升级为 SendProgressRef（额外带 Ref=发现 Id，
	// 供工作流导图把该动作挂到对应漏洞分支）——两者都能设 Kind，故断言二者之一。
	if !strings.Contains(src, "SendProgressRef(") && !strings.Contains(src, "SendProgressKind(") {
		t.Error("应使用能设定 Kind 的发射入口（普通 SendProgress 无法传 Kind）")
	}
}

// TestActionKindConstantsMirror 三端 Kind 取值必须逐字一致。
//
// 不一致的表现：GUI 认不出该来源 → 又变回"调用工具"（且不报错）。
func TestActionKindConstantsMirror(t *testing.T) {
	if conf.AiEventKindAuditPoc != "audit_poc" {
		t.Errorf("AiAgent 侧取值应为 audit_poc，实际 %q", conf.AiEventKindAuditPoc)
	}
	// 跨模块读源码（读不到则跳过，适配不同检出布局）
	paths := map[string]string{
		"控制器": "../../TestSecController/config/AiAgent.go",
		"GUI": "../../TestSecScanGui/src/components/js/utils/aiEventStream.ts",
	}
	for name, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Logf("%s 源码不可读，跳过：%v", name, err)
			continue
		}
		if !strings.Contains(string(b), "audit_poc") {
			t.Errorf("%s 侧未声明 audit_poc 常量 —— 三端镜像断裂，标签会失效", name)
		}
	}
}

// TestSendProgressKindCarriesKind 带 Kind 的发射入口必须真的把 Kind 填进事件
func TestSendProgressKindCarriesKind(t *testing.T) {
	raw, err := os.ReadFile("Session.go")
	if err != nil {
		t.Fatalf("读取 Session.go: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "func (s *Session) SendProgressKind(") {
		t.Fatal("Session 缺少 SendProgressKind 方法")
	}
	if !strings.Contains(src, "Kind:             kind,") {
		t.Error("SendProgressKind 未把 kind 参数写入事件的 Kind 字段 —— 传了也不会生效")
	}
	// 旧的 7 参数入口必须委托给它（保证两条路径行为一致）
	if !strings.Contains(src, `s.SendProgressKind(eventType, content, tool, args, url, screenshot, pendingId, "")`) {
		t.Error("SendProgress 未委托给 SendProgressKind，两条路径行为会分叉")
	}
}
