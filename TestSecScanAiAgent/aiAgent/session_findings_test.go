package aiAgent

import (
	"encoding/json"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestSessionAuditFindingsSnapshotAndUpdate 验证 Session 的 AuditFindings 三个核心方法（2026-08-29）
func TestSessionAuditFindingsSnapshotAndUpdate(t *testing.T) {
	s := &Session{}
	src := []conf.AiAuditFinding{
		{Id: "f-0001", RuleName: "SQL 拼接", RiskLevel: 4, File: "a.go", Line: 10, Status: conf.AiAuditFindingPending, AiNote: "初始备注"},
		{Id: "f-0002", RuleName: "XSS 反射", RiskLevel: 3, File: "b.php", Line: 20, Status: conf.AiAuditFindingPending, AiNote: ""},
	}
	s.setAuditFindings(src)

	// 快照应与原始数据一致（按值复制，互不影响）
	snap := s.auditFindingsSnapshot()
	if len(snap) != 2 {
		t.Fatalf("快照长度错误: %d", len(snap))
	}
	if snap[0].Id != "f-0001" || snap[0].RiskLevel != 4 {
		t.Fatalf("快照内容错误: %+v", snap[0])
	}

	// 修改快照不应影响 Session 内部状态
	snap[0].Status = "modified"
	if again := s.auditFindingsSnapshot(); again[0].Status != conf.AiAuditFindingPending {
		t.Fatalf("快照应按值复制，Session 内部被污染: %s", again[0].Status)
	}

	// updateAuditFinding 改 status 与 note
	if !s.updateAuditFinding("f-0001", "confirmed", "已确认") {
		t.Fatal("updateAuditFinding 应成功")
	}
	if !s.updateAuditFinding("f-0002", "false_positive", "测试代码忽略") {
		t.Fatal("updateAuditFinding f-0002 应成功")
	}
	updated := s.auditFindingsSnapshot()
	if updated[0].Status != "confirmed" || updated[0].AiNote != "已确认" {
		t.Fatalf("update 后状态错误: %+v", updated[0])
	}
	if updated[1].Status != "false_positive" || updated[1].AiNote != "测试代码忽略" {
		t.Fatalf("update f-0002 错误: %+v", updated[1])
	}

	// 未知 id 应返回 false
	if s.updateAuditFinding("f-9999", "confirmed", "") {
		t.Fatal("未知 id 应返回 false")
	}
}

// TestStepTraceExportIncludesAuditFindings 验证 StepsJSON 输出包装对象含 auditFindings 字段（2026-08-29）
func TestStepTraceExportIncludesAuditFindings(t *testing.T) {
	s := &Session{}
	s.setAuditFindings([]conf.AiAuditFinding{
		{Id: "f-0001", RuleName: "SQL 拼接", Status: conf.AiAuditFindingPending},
	})
	s.addStep(map[string]any{"step": "thought", "text": "test"})

	out := s.StepsJSON()
	if out == "" {
		t.Fatal("StepsJSON 输出为空")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("StepsJSON 应为合法 JSON: %v", err)
	}
	// 包装对象格式：{"steps":[...],"httpExchanges":[...],"auditFindings":[...]}
	if _, ok := parsed["steps"]; !ok {
		t.Fatalf("StepsJSON 缺少 steps 字段: %s", out)
	}
	afs, ok := parsed["auditFindings"].([]any)
	if !ok {
		t.Fatalf("StepsJSON 缺少 auditFindings 数组: %s", out)
	}
	if len(afs) != 1 {
		t.Fatalf("auditFindings 数量错误: %d", len(afs))
	}
}

// TestBuildAuditFindingsPromptContent 验证 Prompt 渲染（2026-08-29）
func TestBuildAuditFindingsPromptContent(t *testing.T) {
	findings := []conf.AiAuditFinding{
		{Id: "f-0001", RuleName: "SQL 拼接", RiskLevel: 4, File: "a.go", Line: 10, Status: conf.AiAuditFindingPending, Snippet: "db.query(\"SELECT * FROM u WHERE id=\" + uid)"},
		{Id: "f-0002", RuleName: "XSS", RiskLevel: 2, File: "b.php", Line: 5, Status: conf.AiAuditFindingFalsePositive, Snippet: "echo $_GET['q']"},
	}
	out := buildAuditFindingsPrompt(findings)
	if out == "" {
		t.Fatal("buildAuditFindingsPrompt 输出为空")
	}
	if !strings.Contains(out, "代码审计粗筛发现") {
		t.Fatal("输出缺标题")
	}
	if !strings.Contains(out, "f-0001") || !strings.Contains(out, "f-0002") {
		t.Fatalf("输出缺 finding id: %s", out)
	}
	if !strings.Contains(out, "SQL 拼接") {
		t.Fatalf("输出缺规则名: %s", out)
	}
	if !strings.Contains(out, "a.go:10") {
		t.Fatalf("输出缺文件:行: %s", out)
	}

	// 空 findings 应返回空字符串
	if got := buildAuditFindingsPrompt(nil); got != "" {
		t.Fatalf("空 findings 应返回空，实际 %q", got)
	}
}
