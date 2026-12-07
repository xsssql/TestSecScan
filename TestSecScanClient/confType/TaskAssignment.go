package confType

// TaskAssignment.go —— 同任务的**重复下发**去重（2026-10-15）
//
// ============================================================================
// 背景（用户实机报障）
// ============================================================================
// 用户原话：*"gui 的界面上已经显示 扫描完成，而扫描节点还在疯狂的打印日志"*。
// 把控制器日志与节点日志逐条对齐后，链路是：
//
//  1. 扫描节点每约 66 秒向控制器 `RequestTask` 要一次任务（空闲轮询）；
//  2. 控制器在**该节点上报扫描完成之前**，会把**同一份分配**再下发一次 ——
//     它的判据是"这个节点还有没扫完的 POC（`len(nodeScanPoc) > 0`）"，而"正在扫"与"还没扫"
//     在这个判据里是同一件事。实测三次下发（21:01:02 / 21:02:08 / 21:03:14）分配的 POC
//     都是同一批 **3801** 个、数据包也是同一批；
//  3. 节点收到就照常再开一轮完整扫描 ⇒ 本节点上**三份并发扫描**（每份约 1.5 分钟）。
//     第一份扫完（21:03:41）就让控制器判定"任务完成"并推给 GUI（"任务 [测试] 扫描完成"），
//     另外两份仍在跑 ⇒ 用户看到的正是"GUI 说完成、节点还在刷 2.5 分钟日志"。
//
// ============================================================================
// 本模块做什么
// ============================================================================
// 节点侧去重：**同一份分配正在扫 → 忽略重复下发**（记一条 INFO，不报错、不重开扫描）。
//
//   - 判重键 = 任务号 + 批次 + **POC 集合** + **三类数据包集合**，所以：
//   - 真正的补扫（控制器算出"剩余 POC"与上一份不同）⇒ 键不同 ⇒ 照常执行；
//   - 任务再次扫描（新一轮，批次/分配不同）⇒ 键不同 ⇒ 照常执行；
//   - 上一轮已结束（键已清除）⇒ 顺序重跑不受影响。
//
// 为什么不改控制器的调度器：控制器侧要判"在飞"必须区分"已下发未完成"与"节点重启/下线后没人扫"，
// 后者处理不当会让任务永久卡住（`dispatch` 里关于调度语义的注释已提醒过同类风险，且需要多节点实测）。
// 节点侧去重能立刻消除症状，且不改变任何对外语义（被忽略的重复下发本来就只是重复劳动）。
//
// 语言包：被忽略时要落一条 INFO（`scan.QueueTaskInit-10`，三处同改）。

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
)

// taskAssignInFlight 正在扫描的分配（键 = TaskAssignmentKey）。
// 只存"是否在扫"，不存更多状态：本模块的唯一职责就是"同一份分配别并发跑两遍"。
var taskAssignInFlight = struct {
	sync.Mutex
	m map[string]bool
}{m: make(map[string]bool)}

// TaskAssignmentKey 计算一份任务分配的指纹。
//
// 为什么把这些字段都算进去：控制器每次下发都可能带上**不同的 POC 子集/数据包子集**
//（多节点分片、增量扫描、补扫），只有"四元组完全一致"才说明是本节点已经在扫的那一份。
func TaskAssignmentKey(cfg NewWebScanTaskConfig) string {
	var sb strings.Builder
	sb.WriteString(cfg.TaskIde)
	sb.WriteByte('\x01')
	sb.WriteString(cfg.ScanBatch)
	sb.WriteByte('\x01')
	sb.WriteString(strings.Join(cfg.SelectedVulnIds, ","))
	sb.WriteByte('\x01')
	sb.WriteString(strings.Join(cfg.HttpSelectedScanUrlRowIde, ","))
	sb.WriteByte('\x01')
	sb.WriteString(strings.Join(cfg.WsSelectedScanUrlRowIde, ","))
	sb.WriteByte('\x01')
	sb.WriteString(strings.Join(cfg.SSESelectedScanUrlRowIde, ","))
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:16])
}

// MarkTaskAssignmentInFlight 登记"本节点开始扫这份分配"
func MarkTaskAssignmentInFlight(key string) {
	if key == "" {
		return
	}
	taskAssignInFlight.Lock()
	taskAssignInFlight.m[key] = true
	taskAssignInFlight.Unlock()
}

// TaskAssignmentInFlight 这份分配当前是否正在本节点扫描
func TaskAssignmentInFlight(key string) bool {
	if key == "" {
		return false
	}
	taskAssignInFlight.Lock()
	defer taskAssignInFlight.Unlock()
	return taskAssignInFlight.m[key]
}

// ClearTaskAssignmentInFlight 清除登记（任务结束时调用，含 panic/停止路径）。
// 不清除的后果：同一份分配的重跑会被永久忽略。
func ClearTaskAssignmentInFlight(key string) {
	if key == "" {
		return
	}
	taskAssignInFlight.Lock()
	delete(taskAssignInFlight.m, key)
	taskAssignInFlight.Unlock()
}
