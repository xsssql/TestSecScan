package scanVuln

// taskExecution.go —— 任务执行生命周期计数（2026-10-21）
//
// 用途：控制器暂停/停止任务后，节点必须等**任务执行函数真正退出**再回执
// TaskStatusApplyReport —— 此时扫描协程、在途请求、WASM 插件、收尾钩子、任务日志
// 上报都已完成，不会再产生任何日志。控制器据此才把任务状态落成 3=暂停 / 0=已停止，
// 保证 GUI 状态与日志流严格一致（根治"状态已暂停、日志还在推"）。
//
// 计数范围：QueueTaskInit 从解析成功到函数返回（含预清理、爬虫、扫描、TaskRunFinish）。
// 同一任务若有重复分配并发执行，计数 >1，必须等全部退出。
//
// 与 GlobalTaskManager 的关系：后者管理扫描协程的 cancel 函数（用于发取消信号），
// 本计数器只回答"这次执行是否已经彻底结束"，两者职责不同、互不替代。

import (
	"sync"
	"time"
)

type taskExecutionState struct {
	count int
	done  chan struct{} // count 归零时 close；下次 Begin 重新创建
}

var (
	taskExecMu sync.Mutex
	taskExec   = make(map[string]*taskExecutionState)
)

// BeginTaskExecution 登记一次任务执行，返回结束函数（必须 defer 调用）。
func BeginTaskExecution(taskIde string) func() {
	if taskIde == "" {
		return func() {}
	}
	taskExecMu.Lock()
	st := taskExec[taskIde]
	if st == nil {
		st = &taskExecutionState{}
		taskExec[taskIde] = st
	}
	if st.count == 0 {
		st.done = make(chan struct{})
	}
	st.count++
	taskExecMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			taskExecMu.Lock()
			defer taskExecMu.Unlock()
			st, ok := taskExec[taskIde]
			if !ok || st.count == 0 {
				return
			}
			st.count--
			if st.count == 0 {
				close(st.done)
				delete(taskExec, taskIde)
			}
		})
	}
}

// WaitTaskExecution 等待任务执行彻底结束，最多等 timeout。
// 返回 true=已结束（或从未执行），false=超时仍有执行未退出。
func WaitTaskExecution(taskIde string, timeout time.Duration) bool {
	if taskIde == "" {
		return true
	}
	taskExecMu.Lock()
	st := taskExec[taskIde]
	if st == nil || st.count == 0 {
		taskExecMu.Unlock()
		return true
	}
	done := st.done
	taskExecMu.Unlock()

	if timeout <= 0 {
		<-done
		return true
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// IsTaskExecutionRunning 任务当前是否有执行未退出（用于状态日志/测试）。
func IsTaskExecutionRunning(taskIde string) bool {
	taskExecMu.Lock()
	defer taskExecMu.Unlock()
	st := taskExec[taskIde]
	return st != nil && st.count > 0
}
