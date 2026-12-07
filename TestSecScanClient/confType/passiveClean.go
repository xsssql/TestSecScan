package confType

// passiveClean.go —— 扫描节点侧「被动流量超期清理」的状态与判定（2026-10-09）
//
// 背景（用户需求）：MITM 抓到的被动流量在节点上是**只进不出**的 ——
// 抓包时 append 进 `GConf.PassiveTraffic[TaskIde]`，推送（ForTraffic）只把条目标成
// `SendSuss=true` 而**不清除**，于是三类数据会永久驻留本端内存：
//
//	① 在「新建 Web 任务」里抓了包、但任务最终没有创建；
//	② 任务已被删除，但删除那一刻本节点**不在线**（控制器的 DeleteTaskClean 广播丢了）；
//	③ 一次性任务已扫描完成（控制器不再需要本端这份副本）。
//
// ①② 由**本端定时器**按"超期天数"清（控制器的广播只能覆盖在线节点，离线残留只能靠自己）；
// ③ 由控制器在扫描完成时下发 `CleanPassiveTraffic` 即时清（见 TestSecController 的同名常量）。
//
// 天数（`PassiveSaveMaxDays`）由控制器经 `SetPassiveDays` 下发，与 GUI 设置页同源 ——
// 本端**不**自己读配置文件，避免"控制器按 7 天清、节点按别的值清"这种口径分裂。

import (
	"sync"
	"sync/atomic"
	"time"
)

// passiveDefaultDays 未收到控制器下发时的兜底天数（与控制器 readConfig 的默认值一致）
const passiveDefaultDays int64 = 7

var passiveDays atomic.Int64

func init() { passiveDays.Store(passiveDefaultDays) }

// SetPassiveDays 应用控制器下发的"被动流量最大保存天数"（<=0 表示不自动清理）。
func SetPassiveDays(days int64) { passiveDays.Store(days) }

// PassiveDays 当前生效的天数。
func PassiveDays() int64 { return passiveDays.Load() }

var (
	passiveTouchMu sync.Mutex
	// passiveTouch TaskIde → 最后一次"处理过该任务被动流量"的 Unix 秒。
	// 由 ForTraffic（本端唯一的被动流量消费/推送点）刷新——单点挂钩，不必在
	// MitmHTTP/MitmSSE 的若干处 append 点各加一行（漏一处就是"某类流量永远不算活跃"）。
	passiveTouch = make(map[string]int64)
)

// TouchPassiveTraffic 登记该任务刚有被动流量被处理（ForTraffic 每轮对每个任务调一次）。
func TouchPassiveTraffic(taskIde string) {
	if taskIde == "" {
		return
	}
	now := time.Now().Unix()
	passiveTouchMu.Lock()
	passiveTouch[taskIde] = now
	passiveTouchMu.Unlock()
}

// ExpiredPassiveTaskIdes 返回**超期**的 TaskIde 列表（now 往前推 days 天）。
//
// 未登记过时间的任务视为超期：它要么是本端重启后残留的旧数据，要么从未被 ForTraffic 处理过
// ——两种都不该无限期留着。
func ExpiredPassiveTaskIdes(now time.Time) []string {
	days := PassiveDays()
	if days <= 0 {
		return nil //<=0：不自动清理（用户在设置页显式关掉）
	}
	deadline := now.AddDate(0, 0, -int(days)).Unix()

	passiveTouchMu.Lock()
	defer passiveTouchMu.Unlock()
	out := make([]string, 0)
	for taskIde, ts := range passiveTouch {
		if ts < deadline {
			out = append(out, taskIde)
		}
	}
	return out
}

// ForgetPassiveTouch 清掉某任务的时间登记（该任务的被动流量已被整体清理）。
func ForgetPassiveTouch(taskIde string) {
	passiveTouchMu.Lock()
	delete(passiveTouch, taskIde)
	passiveTouchMu.Unlock()
}
