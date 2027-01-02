package aiAgent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// 流量审计开关 + 流水批量推送 + 拦截审批走控制器（2027-01-02，AI-ARTEX 融合第五轮 T 的 GUI 部分）

// captureEvents 接管过程事件发送，收齐后放回 conf.Call（多个用例串行跑，不能互相污染）
func captureTrafficEvents(t *testing.T) (*[]conf.AiProgressEvent, *sync.Mutex) {
	var mu sync.Mutex
	events := &[]conf.AiProgressEvent{}
	prev := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(command string, data any) error {
		mu.Lock()
		defer mu.Unlock()
		if ev, ok := data.(conf.AiProgressEvent); ok {
			*events = append(*events, ev)
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTaskEventToController = prev })
	return events, &mu
}

func waitEvents(t *testing.T, events *[]conf.AiProgressEvent, mu *sync.Mutex, n int) []conf.AiProgressEvent {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		if len(*events) >= n {
			out := append([]conf.AiProgressEvent(nil), (*events)[:n]...)
			mu.Unlock()
			return out
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待 %d 条 traffic 事件超时，实际 %d", n, len(*events))
	return nil
}

func TestTrafficEmitOKFollowsAuditSwitch(t *testing.T) {
	t.Setenv(envTrafficAudit, "0")
	if trafficEmitOK(trafficEntry{Verdict: trafficPassed}) || trafficEmitOK(trafficEntry{Verdict: trafficFailed}) || trafficEmitOK(trafficEntry{Verdict: trafficAllowed}) {
		t.Fatal("审计关：放行 / 失败 / 已获批的流水不应推送")
	}
	for _, v := range []string{"pending", trafficApproved, trafficRejected, trafficBlocked, trafficDenied, trafficJudgeAsk} {
		if !trafficEmitOK(trafficEntry{Verdict: v}) {
			t.Fatalf("审计关：%s 仍应推送", v)
		}
	}
	t.Setenv(envTrafficAudit, "1")
	for _, v := range []string{trafficPassed, trafficFailed, trafficBlocked} {
		if !trafficEmitOK(trafficEntry{Verdict: v}) {
			t.Fatalf("审计开：%s 应推送", v)
		}
	}
}

func TestTrafficBatchEmit(t *testing.T) {
	t.Setenv(envTrafficAudit, "0")
	events, mu := captureTrafficEvents(t)
	s := &Session{Task: conf.AiPentestTask{SessionId: "sess", TaskIde: "task-1"}, Ctx: context.Background()}
	// 审计关：放行的不推，阻断的推；两条阻断攒成一批（延时器触发）
	s.recordTraffic(trafficEntry{Source: "tool", Tool: "http_request", URL: "http://a.test/x", Verdict: trafficPassed})
	s.recordTraffic(trafficEntry{Source: "browser", Method: "GET", URL: "http://a.test/1", Verdict: trafficBlocked, Rule: "r1"})
	s.recordTraffic(trafficEntry{Source: "browser", Method: "GET", URL: "http://a.test/2", Verdict: trafficBlocked, Rule: "r1"})
	got := waitEvents(t, events, mu, 1)
	if got[0].Type != conf.AiEventTraffic || got[0].SessionId != "sess" || got[0].TaskIde != "task-1" || got[0].Seq == 0 {
		t.Fatalf("traffic 事件会话字段不对：%+v", got[0])
	}
	if len(got[0].Traffic) != 2 || got[0].Traffic[0].URL != "http://a.test/1" || got[0].Traffic[0].Seq != 2 || got[0].Traffic[0].Verdict != trafficBlocked {
		t.Fatalf("批次应为 2 条阻断流水：%+v", got[0].Traffic)
	}
	// 同一条 pending 就地改终态后 Seq 不变：两次推送（pending、approved）同 Seq，GUI 据此合成一行
	pe := s.recordTraffic(trafficEntry{Source: "tool", Tool: "http_request", Method: "POST", URL: "http://a.test/del", Verdict: "pending"})
	s.setTrafficVerdict(pe.Seq, trafficApproved, "scope_panel")
	got = waitEvents(t, events, mu, 2)
	last := got[1]
	if len(last.Traffic) != 2 || last.Traffic[0].Verdict != "pending" || last.Traffic[0].Seq != pe.Seq ||
		last.Traffic[1].Seq != pe.Seq || last.Traffic[1].Verdict != trafficApproved || last.Traffic[1].Comment != "scope_panel" {
		t.Fatalf("就地回填应保持 Seq：%+v", last.Traffic)
	}
	// 审计开：放行的也推
	t.Setenv(envTrafficAudit, "1")
	s.recordTraffic(trafficEntry{Source: "tool", Tool: "http_request", URL: "http://a.test/y", Verdict: trafficPassed})
	got = waitEvents(t, events, mu, 3)
	if len(got[2].Traffic) != 1 || got[2].Traffic[0].Verdict != trafficPassed {
		t.Fatalf("审计开应推送放行流水：%+v", got[2].Traffic)
	}
	if rows := s.trafficLogSnapshot("", 0); len(rows) != 5 {
		t.Fatalf("流水应 5 行（pending 就地回填未新增行），实际 %d", len(rows))
	}
}

// mockController 用 SendTcpDataJson 冒充控制器：reply 非 nil 时立即回执，nil 表示不回（模拟没人裁决）。
// 收到的登记载荷追加进 got；Action=cancel 的记入 cancels。
func mockController(t *testing.T, reply map[string]any, got *[]map[string]any, cancels *int) {
	prev := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, reqID, c4, jsonCmd string, data any) error {
		m := map[string]any{}
		b, _ := json.Marshal(data)
		_ = json.Unmarshal(b, &m)
		if m["Action"] == "cancel" {
			*cancels++
			return nil
		}
		*got = append(*got, m)
		if reply != nil {
			go ResolveOobResponse(reqID, mustJSON(reply))
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = prev })
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func TestTrafficAskControllerDecisions(t *testing.T) {
	cases := []struct {
		name   string
		reply  map[string]any
		wantOK bool
		note   string
	}{
		{"管理员批准", map[string]any{"Status": "approved", "Message": "已批准"}, true, "scope_panel"},
		{"自动审批开关放行", map[string]any{"Status": "approved", "Message": "auto"}, true, "scope_panel:auto"},
		{"管理员拒绝", map[string]any{"Status": "rejected"}, false, "scope_panel:rejected"},
		{"元数据永不放行", map[string]any{"Status": "denied", "Message": "云元数据服务"}, false, "云元数据服务"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []map[string]any
			cancels := 0
			mockController(t, c.reply, &got, &cancels)
			s := &Session{Task: conf.AiPentestTask{SessionId: "sess", TaskIde: "task-1"}}
			decided, approved, note := s.trafficAskController("sess-tg-1", "http_request", "POST", "http://a.test/del", "删除类链接", 70, []string{"写操作"})
			if !decided || approved != c.wantOK || note != c.note {
				t.Fatalf("decided=%v approved=%v note=%q（期望 %v %q）", decided, approved, note, c.wantOK, c.note)
			}
			if len(got) != 1 || got[0]["Id"] != "sess-tg-1" || got[0]["Tool"] != "http_request" || got[0]["Method"] != "POST" ||
				got[0]["Url"] != "http://a.test/del" || got[0]["Rule"] != "删除类链接" || got[0]["RiskScore"] != float64(70) || got[0]["SessionId"] != "sess" {
				t.Fatalf("登记载荷不对：%v", got)
			}
			if cancels != 0 {
				t.Fatalf("有裁决时不应撤回，实际撤回 %d 次", cancels)
			}
		})
	}
}

func TestTrafficAskControllerTimeoutCancelsAndChannelFallsBack(t *testing.T) {
	prev := trafficControllerWait
	trafficControllerWait = func(*Session) time.Duration { return 150 * time.Millisecond }
	t.Cleanup(func() { trafficControllerWait = prev })

	// 没人裁决：超时 → 已裁决（拒绝）+ 通知控制器撤回
	var got []map[string]any
	cancels := 0
	mockController(t, nil, &got, &cancels)
	s := &Session{Task: conf.AiPentestTask{SessionId: "sess"}}
	decided, approved, note := s.trafficAskController("sess-tg-2", "http_request", "GET", "http://a.test/x", "r", 0, nil)
	if !decided || approved || note == "" {
		t.Fatalf("超时应为 decided 且拒绝，实际 decided=%v approved=%v note=%q", decided, approved, note)
	}
	if cancels != 1 || len(got) != 1 {
		t.Fatalf("应撤回 1 次（登记 1 次），实际 cancels=%d got=%d", cancels, len(got))
	}

	// 通道不可用（发送即报错）：decided=false，调用方退回弹窗
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jsonCmd string, data any) error {
		return errors.New("down")
	}
	decided, _, _ = s.trafficAskController("sess-tg-3", "http_request", "GET", "http://a.test/x", "r", 0, nil)
	if decided {
		t.Fatal("通道不可用不应视为已裁决")
	}
	// 回执无法解析同样退回弹窗
	mockController(t, map[string]any{"Foo": "bar"}, &got, &cancels)
	decided, _, _ = s.trafficAskController("sess-tg-4", "http_request", "GET", "http://a.test/x", "r", 0, nil)
	if decided {
		t.Fatal("回执缺 Status 不应视为已裁决")
	}
}

func TestTrafficApproveUnattendedBypassesController(t *testing.T) {
	t.Setenv(envTrafficGuard, "1")
	applyTestScanRule(t)
	var got []map[string]any
	cancels := 0
	mockController(t, map[string]any{"Status": "approved"}, &got, &cancels)
	s := &Session{Task: conf.AiPentestTask{SessionId: "sess", Unattended: true}, Ctx: context.Background()}
	res, pre, handled := s.trafficGate("http_request", map[string]any{"url": "http://a.test/admin/delete?id=1", "method": "POST"}, `{}`, "c1")
	if !handled || pre || res == nil || res.Success {
		t.Fatalf("无人值守默认策略 deny：应拒绝并直接回结果，实际 handled=%v pre=%v res=%+v", handled, pre, res)
	}
	if len(got) != 0 {
		t.Fatalf("无人值守不应向控制器登记，实际 %v", got)
	}
	if !hasStep(s, "traffic_unattended_deny") {
		t.Fatalf("应有 traffic_unattended_deny 步骤，实际 %v", stepNames(s))
	}
}
