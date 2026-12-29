package aiAgent

import (
	"context"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// 预算态势块（2026-12-19）：每轮一行、低于 25% 切专注模式、人工续聊只显示时间、关闭开关返回空。
func TestBudgetBriefForStep(t *testing.T) {
	t.Setenv("TSS_AI_BUDGET_BRIEF", "1")
	// 时间窗口与配置总时长同为 600 秒：预算充裕
	s := &Session{TokenUsage: 1234, Config: conf.AiConfig{Agent: conf.AiAgentRunConfig{TotalTimeoutSec: 600}}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	s.Ctx = ctx

	// 充裕预算：有轮数、有时间、无专注语句
	line := s.budgetBriefForStep(2, 20)
	for _, want := range []string{"第 2/20 轮", "18 轮", "累计消耗 1234"} {
		if !strings.Contains(line, want) {
			t.Fatalf("line=%q 缺 %q", line, want)
		}
	}
	if strings.Contains(line, "专注模式") {
		t.Fatalf("预算充裕时不应出现专注语句: %q", line)
	}
	// 步数不足 25% → 专注模式
	if line := s.budgetBriefForStep(16, 20); !strings.Contains(line, "专注模式") {
		t.Fatalf("剩余 20%% 步数应切专注模式: %q", line)
	}
	// 时间不足 25% → 专注模式（步数仍充裕）
	s.Ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if line := s.budgetBriefForStep(2, 20); !strings.Contains(line, "专注模式") {
		t.Fatalf("剩余时间不足 25%% 应切专注模式: %q", line)
	}
}

func TestBudgetBriefRemainderEdges(t *testing.T) {
	t.Setenv("TSS_AI_BUDGET_BRIEF", "1")
	// 人工续聊：轮数不限 → 只显示时间
	s := &Session{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	s.Ctx = ctx
	line := s.budgetBriefForStep(5, unlimitedAgentSteps)
	if !strings.Contains(line, "第 5 轮") || strings.Contains(line, "/") {
		t.Fatalf("轮数不限时应只显示轮次与时间: %q", line)
	}
	// 已超时：剩余时间下限 1 秒，且判专注
	s.Ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	line = s.budgetBriefForStep(1, unlimitedAgentSteps)
	if !strings.Contains(line, "1 秒") || !strings.Contains(line, "专注模式") {
		t.Fatalf("已超时应显示 1 秒并切专注: %q", line)
	}
	// 无 ctx、无轮数上限 → 无内容可展示
	s.Ctx = nil
	if line := s.budgetBriefForStep(1, unlimitedAgentSteps); line != "" {
		t.Fatalf("无可展示内容应返回空: %q", line)
	}
	// 开关关闭
	t.Setenv("TSS_AI_BUDGET_BRIEF", "0")
	if line := (&Session{}).budgetBriefForStep(1, 20); line != "" {
		t.Fatalf("关闭时应返回空: %q", line)
	}
	// 比例纯函数
	if r, ok := budgetRemainder(15, 20, time.Time{}, 0); !ok || r != 0.25 {
		t.Fatalf("步数比例 r=%v ok=%v", r, ok)
	}
	if _, ok := budgetRemainder(1, unlimitedAgentSteps, time.Time{}, 0); ok {
		t.Fatal("步数与时间都未知时不应报告已知比例")
	}
}
