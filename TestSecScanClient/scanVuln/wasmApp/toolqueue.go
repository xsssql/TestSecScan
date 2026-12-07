package wasmApp

import (
	"fmt"
	"sync/atomic"
	"time"
)

// ============================================================
// 外部工具执行任务队列
//
// 防止插件一次性并发拉起大量外部工具进程（如 100 个 sqlmap）导致主机卡死：
//   - 全局并发上限（信号量，默认 2）：同时最多执行几个工具进程；
//   - 排队等待：超出并发上限的请求进入等待队列；
//   - 排队深度上限（默认 32）：队列满直接拒绝（避免无界堆积）；
//   - 排队超时（默认 30s）：等待太久返回「队列繁忙」，不阻塞插件执行超时。
// ============================================================

const (
	defaultToolConcurrency = 2                // 同时执行的外部工具进程数
	defaultToolQueueMax    = 32               // 最大排队数（超出直接拒绝）
	defaultToolQueueWait   = 30 * time.Second // 排队等待超时
)

// ToolScheduler 外部工具执行调度器（并发池 + 有界队列）
type ToolScheduler struct {
	sem       chan struct{} // 并发槽（信号量）
	queued    atomic.Int32  // 当前排队/执行中的任务数
	maxQueued int32         // 排队深度上限
	queueWait time.Duration // 排队等待超时
}

// NewToolScheduler 创建调度器（maxConcurrent<=0 用默认 2）
func NewToolScheduler(maxConcurrent int) *ToolScheduler {
	if maxConcurrent <= 0 {
		maxConcurrent = defaultToolConcurrency
	}
	return &ToolScheduler{
		sem:       make(chan struct{}, maxConcurrent),
		maxQueued: defaultToolQueueMax,
		queueWait: defaultToolQueueWait,
	}
}

// run 提交一个工具执行任务到队列：排队获取并发槽后执行 fn，返回执行结果。
// 队列满 → 直接拒绝；排队超时 → 返回队列繁忙错误；并发槽释放后执行。
func (s *ToolScheduler) run(fn func() ExecResult) ExecResult {
	if s == nil {
		return ExecResult{Error: "工具调度器未初始化"}
	}
	if s.queued.Add(1) > s.maxQueued {
		s.queued.Add(-1)
		return ExecResult{Error: fmt.Sprintf("外部工具执行队列已满（上限 %d），拒绝执行", s.maxQueued)}
	}
	defer s.queued.Add(-1)
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
		return fn()
	case <-time.After(s.queueWait):
		return ExecResult{Error: fmt.Sprintf("外部工具执行队列繁忙（并发上限 %d），排队超时", cap(s.sem))}
	}
}
