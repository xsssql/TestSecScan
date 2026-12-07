package aiAgent

// ca_findings_push_test.go 代码审计粗筛发现"增量上报"（2026-09-17）
//
// 用户报障："任务列表 > 查看代码审计结果 根本看不到任何结果，应该是代码审计扫描完成就应该可以看结果"。
// 根因：粗筛在 AiAgent 侧完成、发现却只随会话终态回传，控制器直到那时才写 ca_scan；
// 后续逐条 POC 验证可能再耗几十分钟，会话失败/被停止时更是永远不落库 → 面板一直空着。
// 护栏：① 粗筛完成必须真的发出 AiCaFindingsPush；② 载荷字段齐全（控制器按 SessionId 重放覆盖）；
// ③ 0 条不推（避免与"终态 0 条也要落一轮"混淆）；④ 推送失败不阻断会话。

import (
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func TestPushCaFindingsToControllerSends(t *testing.T) {
	var gotCmd, gotCmdA string
	var gotPayload conf.AiCaFindingsPush
	saved := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, _ string, cmd string, _ string, _ string, cmdA string, data any) error {
		gotCmd, gotCmdA = cmd, cmdA
		if p, ok := data.(conf.AiCaFindingsPush); ok {
			gotPayload = p
		}
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{}
	s.Task.TaskIde = "task-abc"
	s.Task.SessionId = "ais-123"
	findings := []conf.AiAuditFinding{{Id: "f-0001", RuleName: "硬编码口令", RiskLevel: 3}}

	if !pushCaFindingsToController(s, findings, "screen") {
		t.Fatal("粗筛完成时应推送成功")
	}
	if gotCmd != conf.AiCmdCaFindingsPush || gotCmdA != conf.AiCmdCaFindingsPush {
		t.Fatalf("指令名不对: cmd=%q cmdA=%q", gotCmd, gotCmdA)
	}
	if gotPayload.SessionId != "ais-123" || gotPayload.TaskIde != "task-abc" || gotPayload.Phase != "screen" {
		t.Fatalf("载荷字段不齐（控制器按 SessionId 重放覆盖、按 TaskIde 归属）: %+v", gotPayload)
	}
	if len(gotPayload.Findings) != 1 || gotPayload.Findings[0].Id != "f-0001" {
		t.Fatalf("发现未随载荷下发: %+v", gotPayload.Findings)
	}
}

func TestPushCaFindingsSkipsEmpty(t *testing.T) {
	saved := conf.Call.SendTcpDataJson
	called := false
	conf.Call.SendTcpDataJson = func(net.Conn, string, string, string, string, string, any) error {
		called = true
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = saved }()

	s := &Session{}
	s.Task.TaskIde = "task-abc"
	s.Task.SessionId = "ais-123"
	if pushCaFindingsToController(s, nil, "screen") {
		t.Fatal("0 条发现不应推送（空轮次由会话终态路径负责）")
	}
	if called {
		t.Fatal("0 条发现时不应发出任何 TCP 指令")
	}
	// 无任务/会话上下文时也不得推送
	if pushCaFindingsToController(&Session{}, []conf.AiAuditFinding{{Id: "f-1"}}, "screen") {
		t.Fatal("缺少 TaskIde 时不应推送")
	}
}

func TestCaFindingsPushNotice(t *testing.T) {
	msg := caFindingsPushNotice("screen", 12)
	if !strings.Contains(msg, "12") || !strings.Contains(msg, "代码审计结果") {
		t.Fatalf("提示文案应说明条数与去哪看: %s", msg)
	}
	if !strings.Contains(caFindingsPushNotice("final", 3), "会话结束") {
		t.Fatal("终态文案应以「会话结束」开头")
	}
}
