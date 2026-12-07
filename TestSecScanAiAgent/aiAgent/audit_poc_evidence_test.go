package aiAgent

// 会话内 AI 自行实测的 POC 证据回填（2026-09-20）
//
// 背景（用户实测反馈）：结果面板里大量条目树上标「漏洞」、右侧写「AI判定为漏洞」，
// 但「请求报文/响应报文」两页签全空、「POC 验证结论」写「未构建 POC」。
// 真实库核对（会话 ais-69d3bd71，177 条发现）：20 条 confirmed 中 8 条 PocAttempted=0 且无报文，
// 而 AiNote 却写着"已实测验证"——AI 是用自己的 http_request 实测的，但 audit_findings update
// 当时**只收 status+note**，没有把那次请求/响应落到 finding 上的通道。
// 本文件钉住新增的回填通道与它的三条不变式。

import (
	"context"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func evidenceSession(t *testing.T) *Session {
	t.Helper()
	s := &Session{}
	s.setAuditFindings([]conf.AiAuditFinding{
		{Id: "f-0001", RuleName: "PHP SQL 注入", RiskLevel: 4, File: "p.php", Line: 9, Status: conf.AiAuditFindingPending},
		{Id: "f-0002", RuleName: "PHP 命令注入", RiskLevel: 4, File: "ping.php", Line: 7, Status: conf.AiAuditFindingPending},
	})
	return s
}

// TestApplyAuditPocEvidenceHTTP 回填 HTTP 证据：Poc* 字段齐备 + 逐轮报文数组 + 协议归一
func TestApplyAuditPocEvidenceHTTP(t *testing.T) {
	f := conf.AiAuditFinding{Id: "f-0001"}
	applyAuditPocEvidence(&f, auditPocEvidence{
		Method: "get", URL: "http://t/p.php?id=1 AND 1=1",
		Request:  "GET /p.php?id=1 AND 1=1 HTTP/1.1\nHost: t\n\n",
		Response: "HTTP/1.1 200 OK\n\n...",
		Status:   200, Verified: true,
	})

	if f.PocAttempted != 1 {
		t.Errorf("回填证据必须置 PocAttempted=1（否则面板仍显示「未构建 POC」），实际 %d", f.PocAttempted)
	}
	if f.PocVerified != 1 {
		t.Errorf("实测成功应置 PocVerified=1，实际 %d", f.PocVerified)
	}
	if f.PocMethod != "GET" {
		t.Errorf("方法应归一为大写 GET，实际 %q", f.PocMethod)
	}
	if f.PocUrl == "" || !strings.Contains(f.PocRequest, "AND 1=1") || f.PocResponse == "" {
		t.Errorf("请求/响应/URL 应逐字保留：%+v", f)
	}
	if f.PocStatusCode != 200 {
		t.Errorf("状态码应为 200，实际 %d", f.PocStatusCode)
	}
	if f.PocProtocol != "http" {
		t.Errorf("HTTP 目标的协议应归一为 http，实际 %q", f.PocProtocol)
	}
	// 逐轮报文数组：面板的 ‹ › 切换器与「响应报文」页签都读它
	if len(f.PocPackets) != 1 || f.PocPackets[0].Round != 1 {
		t.Fatalf("应累积 1 条报文且轮次为 1，实际 %+v", f.PocPackets)
	}
	if f.PocPackets[0].Request != f.PocRequest || f.PocPackets[0].StatusCode != 200 {
		t.Errorf("报文数组应与单值字段同源，实际 %+v", f.PocPackets[0])
	}

	// 同一发现再次回填 → 追加为第 2 轮，不覆盖第 1 轮
	applyAuditPocEvidence(&f, auditPocEvidence{URL: "http://t/p.php?id=2", Request: "GET /p.php?id=2 HTTP/1.1\n", Status: 200})
	if len(f.PocPackets) != 2 || f.PocPackets[1].Round != 2 {
		t.Fatalf("第二次回填应追加为第 2 轮，实际 %+v", f.PocPackets)
	}
	if f.PocVerified != 0 {
		t.Errorf("本次未确证可利用 → PocVerified 必须回落 0（不得粘住上一次的成功），实际 %d", f.PocVerified)
	}
}

// TestApplyAuditPocEvidenceVerifiedNeedsRequest 护栏：声称 verified 但没给请求报文 → 不记成功。
//
// 理由：那会落出"标签写 POC 成功、报文却空"的自相矛盾，正是本轮要消灭的形态。
func TestApplyAuditPocEvidenceVerifiedNeedsRequest(t *testing.T) {
	f := conf.AiAuditFinding{Id: "f-0001"}
	applyAuditPocEvidence(&f, auditPocEvidence{URL: "http://t/p.php", Status: 200, Verified: true})
	if f.PocVerified != 0 {
		t.Errorf("无请求报文时不得记验证成功，实际 %d", f.PocVerified)
	}
	if f.PocAttempted != 1 {
		t.Errorf("给了 URL/状态码即视为实测过，实际 %d", f.PocAttempted)
	}
	// 只有 poc_verified、什么证据都没给 → 不构成证据，不落任何字段
	g := conf.AiAuditFinding{Id: "f-0002"}
	applyAuditPocEvidence(&g, auditPocEvidence{Verified: true})
	if g.PocAttempted != 0 || len(g.PocPackets) != 0 {
		t.Errorf("无任何证据字段时不应改写发现，实际 %+v", g)
	}
	if (auditPocEvidence{Verified: true}).given() {
		t.Error("given() 不应把单纯的 poc_verified 当作证据")
	}
}

// TestApplyAuditPocEvidenceTCP 非 HTTP 协议：协议按伪协议 URL 推断，且不设 HTTP 方法
func TestApplyAuditPocEvidenceTCP(t *testing.T) {
	f := conf.AiAuditFinding{Id: "f-0002"}
	applyAuditPocEvidence(&f, auditPocEvidence{
		Method: "GET", URL: "tcp://10.0.0.1:6379",
		Request: "# 协议: TCP\n# 载荷(hex): 50494e47\n", Response: "+PONG\r\n",
	})
	if f.PocProtocol != "tcp" {
		t.Errorf("tcp:// URL 应归一为 tcp，实际 %q", f.PocProtocol)
	}
	if f.PocMethod != "" {
		t.Errorf("TCP 无 HTTP 方法语义，方法应清空，实际 %q", f.PocMethod)
	}
	if len(f.PocPackets) != 1 || f.PocPackets[0].Protocol != "tcp" {
		t.Errorf("报文数组应带上协议，实际 %+v", f.PocPackets)
	}
}

// TestSessionSetAuditFindingEvidence Session 侧写入：未知 id 返回 false，空证据不动数据
func TestSessionSetAuditFindingEvidence(t *testing.T) {
	s := evidenceSession(t)
	if !s.setAuditFindingEvidence("f-0001", auditPocEvidence{URL: "http://t/a", Request: "GET /a HTTP/1.1\n"}) {
		t.Fatal("已知 id 应写入成功")
	}
	if s.setAuditFindingEvidence("f-9999", auditPocEvidence{URL: "http://t/a"}) {
		t.Error("未知 id 应返回 false")
	}
	if s.setAuditFindingEvidence("f-0002", auditPocEvidence{}) {
		t.Error("空证据应返回 false（不产生「已回填」的假象）")
	}
	got := s.auditFindingsSnapshot()
	if got[0].PocAttempted != 1 || got[0].PocRequest == "" {
		t.Errorf("证据未落到会话发现上：%+v", got[0])
	}
	if got[1].PocAttempted != 0 {
		t.Errorf("未回填的发现不应被改动：%+v", got[1])
	}
}

// TestExecuteAuditFindingsUpdateWithEvidence 工具入口：poc_* 参数被解析并写入发现
func TestExecuteAuditFindingsUpdateWithEvidence(t *testing.T) {
	s := evidenceSession(t)
	res := executeAuditFindings(context.Background(), map[string]any{
		"action": "update", "id": "f-0001", "status": "confirmed",
		"note":         "id 参数可注入，布尔盲注确认",
		"poc_url":      "http://t/p.php?id=1 AND 1=1",
		"poc_method":   "GET",
		"poc_request":  "GET /p.php?id=1 AND 1=1 HTTP/1.1\nHost: t\n\n",
		"poc_response": "HTTP/1.1 200 OK\n\nuid=33(www-data)",
		"poc_status":   float64(200), // JSON 数字反序列化默认 float64
		"poc_verified": true,
	}, s)
	if !res.Success {
		t.Fatalf("update 应成功: %s", res.Output)
	}
	if !strings.Contains(res.Output, "已回填实测报文") {
		t.Errorf("回执应说明报文已回填（模型据此知道后续不必重复实测）：%s", res.Output)
	}
	f, _ := s.findAuditFinding("f-0001")
	if f.PocAttempted != 1 || f.PocVerified != 1 || f.PocStatusCode != 200 {
		t.Errorf("工具参数未完整落到发现：%+v", f)
	}
	if f.Status != "confirmed" || f.AiNote == "" {
		t.Errorf("结论字段应照常写入：%+v", f)
	}
}

// TestExecuteAuditFindingsConfirmedWithoutEvidence 仅源码判定（无证据）的回执必须点明后果。
//
// 用户看到的正是这条结论：含糊的"暂不入扫描结果"会被读成"系统漏了报文"。
func TestExecuteAuditFindingsConfirmedWithoutEvidence(t *testing.T) {
	s := evidenceSession(t)
	res := executeAuditFindings(context.Background(), map[string]any{
		"action": "update", "id": "f-0001", "status": "confirmed",
		"note": "仅源码判定，未实测：参数直达 sink",
	}, s)
	if !res.Success {
		t.Fatalf("update 应成功: %s", res.Output)
	}
	if !strings.Contains(res.Output, "仅源码判定，无实测报文") {
		t.Errorf("无报文的 confirmed 必须说明是「仅源码判定」：%s", res.Output)
	}
	if !strings.Contains(res.Output, "poc_request") {
		t.Errorf("回执应给出补齐办法（带 poc_request 重新 update）：%s", res.Output)
	}
	f, _ := s.findAuditFinding("f-0001")
	if f.PocAttempted != 0 || f.PocVerified != 0 {
		t.Errorf("未提供证据时不得伪造 POC 字段：%+v", f)
	}
}

// TestBuildAuditFindingsPromptRequiresEvidence 提示词：不得再承诺"标 confirmed 即上报"，且要求回填报文
func TestBuildAuditFindingsPromptRequiresEvidence(t *testing.T) {
	out := buildAuditFindingsPrompt([]conf.AiAuditFinding{
		{Id: "f-0001", RuleName: "SQL 拼接", RiskLevel: 4, File: "a.php", Line: 10, Status: conf.AiAuditFindingPending},
	})
	if strings.Contains(out, "标 confirmed 的同一轮系统会立即上报扫描结果") {
		t.Error("过期承诺必须删除：confirmed 不再自动进扫描结果（门槛是有真实报文，2026-09-16 起）")
	}
	for _, want := range []string{"必须回填实测报文", "poc_request", "标 confirmed **不会**自动进扫描结果"} {
		if !strings.Contains(out, want) {
			t.Errorf("提示词应包含 %q，实际：%s", want, out)
		}
	}
}
