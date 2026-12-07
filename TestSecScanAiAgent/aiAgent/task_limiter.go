package aiAgent

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ============================================================================
// TaskLimiter —— 任务级并发限流（2026-08-29 阶段4 P4-T3）
// ============================================================================
// 与全局 Manager.sem 的关系：
//   Manager.sem   限制节点总并发（来自 cfg.Agent.MaxConcurrency）
//   TaskLimiter   限制单任务并发（来自 task.AiThreads，缺省 2）
//   任务在全局闸通过后再走任务级闸，两层串行。
//
// 设计要点：
//   - 按 TaskIde 维护独立的 channel 集合（map 索引）；
//   - 容量变更时只增不减（避免运行中协程卡死）；
//   - 提供 Acquire / AcquireTimeout 两种 API（Acquire 默认 2h 排队，AcquireTimeout 可注入测试超时）；
//   - Stats() 返回各任务当前 inUse，供监控/调试使用。
// ============================================================================

// taskEntry 单任务的闸状态
type taskEntry struct {
	sem   chan struct{} // 容量 = cap
	cap   int           // 当前容量（只增不减）
	inUse int           // 当前占用数
}

type TaskLimiter struct {
	mu    sync.Mutex
	tasks map[string]*taskEntry
}

// NewTaskLimiter 构造任务级闸
func NewTaskLimiter() *TaskLimiter {
	return &TaskLimiter{tasks: make(map[string]*taskEntry)}
}

// getEntry 读取/创建 task 入口；threads > 当前容量时扩容
// 扩容时迁移当前 inUse 个已占用的槽位到新信号量（不超额）
func (tl *TaskLimiter) getEntry(taskIde string, threads int) *taskEntry {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	e, ok := tl.tasks[taskIde]
	if !ok {
		if threads < 1 {
			threads = 2
		}
		e = &taskEntry{sem: make(chan struct{}, threads), cap: threads}
		tl.tasks[taskIde] = e
		return e
	}
	if threads > e.cap {
		// 扩容：迁移当前实际占用数（inUse）个槽位到新信号量
		// 旧信号量仍被已发出 release 引用的旧 release 函数持有，会被 GC
		newSem := make(chan struct{}, threads)
		held := e.inUse
		if held > threads {
			held = threads // 防御：极端情况下 inUse 超过新容量
		}
		for i := 0; i < held; i++ {
			newSem <- struct{}{}
		}
		e.sem = newSem
		e.cap = threads
	}
	return e
}

// Acquire 获取任务级槽位；默认排队超时 2 小时
func (tl *TaskLimiter) Acquire(taskIde string, threads int) (func(), error) {
	return tl.AcquireTimeout(taskIde, threads, 2*time.Hour)
}

// AcquireTimeout 获取任务级槽位；timeout=0 等同于 Acquire（2h 默认）
func (tl *TaskLimiter) AcquireTimeout(taskIde string, threads int, timeout time.Duration) (func(), error) {
	if timeout <= 0 {
		timeout = 2 * time.Hour
	}
	e := tl.getEntry(taskIde, threads)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	select {
	case e.sem <- struct{}{}:
		tl.mu.Lock()
		e.inUse++
		tl.mu.Unlock()
		return func() {
			tl.mu.Lock()
			e.inUse--
			tl.mu.Unlock()
			<-e.sem
		}, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("任务级并发获取超时: %s", taskIde)
	}
}

// Stats 返回各任务当前 inUse 计数（用于监控/调试，不参与调度）
func (tl *TaskLimiter) Stats() map[string]int {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	out := make(map[string]int, len(tl.tasks))
	for k, e := range tl.tasks {
		out[k] = e.inUse
	}
	return out
}

// InUse 单任务的当前占用数（0 表示未注册）
func (tl *TaskLimiter) InUse(taskIde string) int {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if e, ok := tl.tasks[taskIde]; ok {
		return e.inUse
	}
	return 0
}

// Cap 单任务的当前容量
func (tl *TaskLimiter) Cap(taskIde string) int {
	tl.mu.Lock()
	defer tl.mu.Unlock()
	if e, ok := tl.tasks[taskIde]; ok {
		return e.cap
	}
	return 0
}

// globalTaskLimiter Manager 内置单例（暴露给心跳 Stats 与外部测试）
var globalTaskLimiter = NewTaskLimiter()

// GlobalTaskLimiter 暴露给心跳/调度使用
func GlobalTaskLimiter() *TaskLimiter {
	return globalTaskLimiter
}
