package aiAgent

import (
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestAiComposeGoPocSource 源码组装：build 标签首行 + meta 头 + 正文；AI 自带头被剥离
func TestAiComposeGoPocSource(t *testing.T) {
	body := "//go:build ignore\n\n// @meta:Name=旧名称\npackage main\n\nfunc main() {}\n"
	src := aiComposeGoPocSource(body, "测试漏洞", "high", "CVE-2026-1234", "描述", "修复", "https://a.b\nhttps://c.d")

	lines := strings.Split(src, "\n")
	if lines[0] != "//go:build ignore" {
		t.Errorf("首行应为 build 标签, got %q", lines[0])
	}
	if strings.Count(src, "//go:build") != 1 {
		t.Error("build 标签应只有一条（AI 自写的被剥离）")
	}
	if strings.Count(src, "@meta:Name") != 1 || !strings.Contains(src, "@meta:Name=测试漏洞") {
		t.Errorf("Name 头应恰好一条且为参数值: %s", src)
	}
	if !strings.Contains(src, "@meta:Level=high") || !strings.Contains(src, "@meta:CVEId=CVE-2026-1234") {
		t.Error("Level/CVEId 头缺失")
	}
	if !strings.Contains(src, "@meta:References+=https://c.d") {
		t.Error("多行 References 应使用 += 续行语法")
	}
	if !strings.Contains(src, "package main") {
		t.Error("正文丢失")
	}
}

// TestExecuteGeneratePoc 参数校验 + RPC 闭环
func TestExecuteGeneratePoc(t *testing.T) {
	//缺 name
	r := executeGeneratePoc(t.Context(), map[string]any{"level": "high", "source": "package main"}, &Session{})
	if r.Success {
		t.Error("缺 name 应失败")
	}
	//非法 level
	r = executeGeneratePoc(t.Context(), map[string]any{"name": "x", "level": "banana", "source": "package main"}, &Session{})
	if r.Success {
		t.Error("非法 level 应失败")
	}
	//缺 source
	r = executeGeneratePoc(t.Context(), map[string]any{"name": "x", "level": "high"}, &Session{})
	if r.Success {
		t.Error("缺 source 应失败")
	}

	//RPC 闭环：模拟控制器应答（校验提交的源码 + 返回成功）
	var submittedSrc string
	savedCall := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, command2Str string, command3Str string, _ string, _ string, dataValue any) error {
		if command2Str != conf.AiCmdPocGenerate {
			t.Errorf("指令错误: %s", command2Str)
		}
		m, _ := dataValue.(map[string]string)
		submittedSrc = m["goSource"]
		ResolveOobResponse(command3Str, []byte(`{"success":true,"vulnIde":"vuln-abc","message":"已保存为停用状态"}`))
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = savedCall }()

	s := &Session{Task: conf.AiPentestTask{SessionId: "sess-1"}}
	r = executeGeneratePoc(t.Context(), map[string]any{
		"name": "测试", "level": "严重", "source": "package main\n\nfunc main() {}",
	}, s)
	if !r.Success {
		t.Fatalf("期望成功: %s", r.Output)
	}
	if !strings.Contains(submittedSrc, "@meta:Level=critical") {
		t.Errorf("级别名应归一为 critical: %s", submittedSrc)
	}
	if !strings.Contains(r.Output, "vuln-abc") {
		t.Errorf("应答应包含 VulnIde: %s", r.Output)
	}
}

// TestGeneratePocToolRegistered 工具注册且为完全用户确认级（PermConfirm）
func TestGeneratePocToolRegistered(t *testing.T) {
	tool := getToolByName(buildToolRegistry(), "generate_poc")
	if tool == nil {
		t.Fatal("generate_poc 未注册")
	}
	if classifyToolPerm(tool, map[string]any{}) != PermConfirm {
		t.Error("generate_poc 应为 PermConfirm（完全用户确认级）")
	}
}
