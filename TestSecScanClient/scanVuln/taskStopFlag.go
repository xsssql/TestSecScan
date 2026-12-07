package scanVuln

// taskStopFlag.go —— 任务「已停止/暂停」标记（2026-09-20）
//
// ============================================================================
// 为什么需要这个独立标记
// ============================================================================
// 自动化爬虫在 `QueueTaskInit` 阶段执行 —— 此时扫描还没开始，
// `GlobalTaskManager` 里还没有这个任务的取消函数，用户点"停止"取消不到任何东西；
// 唯一的信号是 `ModifyTaskType` 写进 `conf.GConf.TaskRun[TaskIde].Config.TaskStatus`
// 的 0/3。而 `ModifyTaskType` 在 **5 秒后会把整个 TaskRun 条目删除**，
// 爬虫（每抓完一页才检查一次）可能刚好错过这个窗口，于是用户已经点了停止、
// 爬虫却还在对着目标站发请求。
//
// 这里用一个**独立、有明确清理时机**的标记把信号留住：
//   - `ModifyTaskType` 收到 0（已停止）/ 3（暂停扫描）时 `MarkTaskStopped`；
//   - 任务重新下发（`QueueTaskInit`）时 `ClearTaskStopped`。
//
// 只服务爬虫的提前退出，不参与扫描链路（扫描链路仍走 GlobalTaskManager）。

import "sync"

var stoppedTaskFlags sync.Map //索引键为 TaskIde，值恒为 true

// MarkTaskStopped 标记任务已被用户停止/暂停
func MarkTaskStopped(taskIde string) {
	if taskIde != "" {
		stoppedTaskFlags.Store(taskIde, true)
	}
}

// ClearTaskStopped 清除标记（任务重新下发时调用，避免上一轮的停止信号误杀本次爬取）
func ClearTaskStopped(taskIde string) {
	if taskIde != "" {
		stoppedTaskFlags.Delete(taskIde)
	}
}

// IsTaskStopped 任务是否已被用户停止/暂停
func IsTaskStopped(taskIde string) bool {
	if taskIde == "" {
		return false
	}
	_, ok := stoppedTaskFlags.Load(taskIde)
	return ok
}
