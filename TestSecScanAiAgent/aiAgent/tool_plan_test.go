package aiAgent

import (
	"context"
	"strings"
	"testing"
	"time"
)

// 候选方案清洗：去空标题、推荐的排第一且只认一个推荐、没标推荐时第一个视为推荐
func TestNormalizePlanOptions(t *testing.T) {
	type raw = struct {
		Title       string `json:"title"`
		Detail      string `json:"detail"`
		Risk        string `json:"risk"`
		Recommended bool   `json:"recommended"`
	}
	// 推荐的排在后面 → 应被提到第一位；另一个推荐标记被清掉
	got := normalizePlanOptions([]raw{
		{Title: "A 直接删库"}, {Title: "  ", Recommended: true}, {Title: "B 先备份再改", Recommended: true}, {Title: "C 只读核实", Recommended: true},
	})
	if len(got) != 3 || got[0].Title != "B 先备份再改" || !got[0].Recommended {
		t.Fatalf("推荐方案应排第一：%+v", got)
	}
	if got[1].Recommended || got[2].Recommended || got[1].Title != "A 直接删库" {
		t.Fatalf("推荐标记只保留一个且其余保持原序：%+v", got)
	}
	// 没标推荐 → 第一个视为推荐
	got = normalizePlanOptions([]raw{{Title: "x"}, {Title: "y"}})
	if !got[0].Recommended || got[1].Recommended {
		t.Fatalf("未标推荐时应取第一个：%+v", got)
	}
	// 超过 4 个截断
	got = normalizePlanOptions([]raw{{Title: "1"}, {Title: "2"}, {Title: "3"}, {Title: "4"}, {Title: "5"}})
	if len(got) != 4 {
		t.Fatalf("应截断到 %d 个，实际 %d", planMaxOptions, len(got))
	}
}

func planTestSession(unattended bool) *Session {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	s := &Session{Ctx: ctx, Cancel: cancel}
	s.planners = make(map[string]chan int)
	s.Task.Unattended = unattended
	return s
}

// 变更前确认模式的闸：未选方案 → 拦截；选定后放行有限次数；无人值守一律拒绝
func TestPlanModeGate(t *testing.T) {
	s := planTestSession(false)
	if r := s.planModeGate("http_request", `{}`, ""); r == nil || !strings.Contains(r.Output, "propose_plan") {
		t.Fatalf("未选方案时应拦截并提示先调用 propose_plan：%+v", r)
	}
	s.GrantPlan()
	for i := 0; i < planGrantPerChoice; i++ {
		if r := s.planModeGate("http_request", `{}`, ""); r != nil {
			t.Fatalf("选定方案后第 %d 次变更应放行：%+v", i+1, r)
		}
	}
	if r := s.planModeGate("http_request", `{}`, ""); r == nil {
		t.Fatal("放行额度用完后应再次拦截")
	}
	// 切换模式清空额度
	s.GrantPlan()
	s.ResetPlanGrants()
	if r := s.planModeGate("http_request", `{}`, ""); r == nil {
		t.Fatal("清空额度后应拦截")
	}

	u := planTestSession(true)
	u.GrantPlan()
	if r := u.planModeGate("http_request", `{}`, ""); r == nil || !strings.Contains(r.Output, "无人值守") {
		t.Fatalf("无人值守即使有额度也应拒绝：%+v", r)
	}
}

// 方案选择通道：裁决先于等待到达也不丢；否决返回 -1
func TestAwaitPlanResolve(t *testing.T) {
	s := planTestSession(false)
	ch := s.planWaiter("p1")
	if !s.ResolvePlan("p1", 2) {
		t.Fatal("应找到等待者")
	}
	if idx, ok := s.AwaitPlan("p1", ch); !ok || idx != 2 {
		t.Fatalf("应收到选中下标 2，实际 %d,%v", idx, ok)
	}
	if _, still := s.planners["p1"]; still {
		t.Fatal("等待结束后应清理")
	}
	ch = s.planWaiter("p2")
	s.ResolvePlan("p2", -1)
	if _, ok := s.AwaitPlan("p2", ch); ok {
		t.Fatal("否决应返回 false")
	}
	if s.ResolvePlan("nope", 0) {
		t.Fatal("不存在的等待者应返回 false")
	}
	// 规则只注入一次；ResetPlanGrants 后可再次注入
	s.Messages = nil
	s.Task.SessionId = "s"
	s.injectPlanRuleOnce()
	s.injectPlanRuleOnce()
	if len(s.Messages) != 1 || !strings.Contains(s.Messages[0].Content, "propose_plan") {
		t.Fatalf("规则应只注入一次：%+v", s.Messages)
	}
	s.ResetPlanGrants()
	s.injectPlanRuleOnce()
	if len(s.Messages) != 2 {
		t.Fatal("切换模式后应重新注入规则")
	}
}
