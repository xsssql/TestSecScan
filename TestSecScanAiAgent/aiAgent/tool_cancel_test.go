package aiAgent

import (
	"context"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// TestRunToolWithCtx_Cancel ctx 取消时阻塞工具立即返回
func TestRunToolWithCtx_Cancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	started := make(chan struct{})

	fn := func() ToolResult {
		close(started)
		<-release // 模拟阻塞的 HTTP 调用
		return ToolResult{Success: true, Output: "late result"}
	}

	done := make(chan ToolResult, 1)
	go func() { done <- runToolWithCtx(ctx, fn) }()

	<-started
	cancel() // 工具仍阻塞，取消应立刻返回

	select {
	case r := <-done:
		if r.Success {
			t.Error("取消后不应返回成功")
		}
		if !strings.Contains(r.Output, "已取消") {
			t.Errorf("应提示取消: %s", r.Output)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("取消后未及时返回")
	}
	close(release)
}

// TestRunToolWithCtx_Normal 正常完成路径透传结果
func TestRunToolWithCtx_Normal(t *testing.T) {
	r := runToolWithCtx(context.Background(), func() ToolResult {
		return ToolResult{Success: true, Output: "ok"}
	})
	if !r.Success || r.Output != "ok" {
		t.Errorf("结果透传错误: %+v", r)
	}
}

// TestRunToolWithCtx_Panic 工具 panic 不拖垮调用方
func TestRunToolWithCtx_Panic(t *testing.T) {
	r := runToolWithCtx(context.Background(), func() ToolResult {
		panic("boom")
	})
	if r.Success {
		t.Error("panic 应转为失败结果")
	}
}

// TestTokenBudget 预算取值：配置优先，0 用默认
func TestTokenBudget(t *testing.T) {
	s := &Session{Config: conf.AiConfig{}}
	if got := s.tokenBudget(); got != defaultTokenBudget {
		t.Errorf("默认预算应为 %d, got %d", defaultTokenBudget, got)
	}
	s.Config.Agent.MaxTokensPerTask = 5000
	if got := s.tokenBudget(); got != 5000 {
		t.Errorf("配置预算应为 5000, got %d", got)
	}
}
