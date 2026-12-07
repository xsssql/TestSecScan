package aiFun

// passiveClean.go —— AiAgent 侧被动流量缓存释放（2026-10-09）
//
// ============================================================================
// 为什么 AiAgent 也要处理这条指令
// ============================================================================
// 控制器在「一次性任务扫描完成」或「被动流量超期」时会向 aiagent 通道广播
// `CleanPassiveTraffic {TaskIde, Reason}`（见 TestSecController/common/PassiveTrafficClean.go）。
//
// 与扫描节点不同，AiAgent **不把 MITM 被动流量落盘**（磁盘上没有 ScanPack/<TaskIde>），
// 但它在「AI 渗透」拉取式工作流里会把控制器下发的被动流量批次**缓存在内存**：
//   - AiTaskReceiver.currentTask.TrafficBatchData（首批 + 后续拉取的全部批次）
//   - AiTaskReceiver.pendingBatch[sessionId]（等待 fetchNextBatch 消费的批次）
// 任务结束后这份缓存再无用途，尤其一次性任务完成后仍占着成百上千条 HTTP 报文，
// 必须按控制器的指令释放 —— 否则「任务已经扫完了，AiAgent 内存里还压着一堆报文」。
//
// 本文件只做内存释放：AiAgent 没有磁盘侧被动流量，所以**没有自己的定时器与保留天数**，
// 天数（`SetPassiveDays`）只对落盘的扫描节点有意义。超期兜底由控制器下发空 TaskIde 触发。
//
// 常量与控制器 common/PassiveTrafficClean.go 逐字一致（协议镜像）。

import (
	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

// ───────────────────────── 协议常量（与控制器逐字一致）─────────────────────────

// CmdSetPassiveDays 控制器 → 扫描节点：同步"被动流量最大保存天数"。
// AiAgent 不落盘、无定时器，收到后仅记录（保持通道对称，便于排障时确认下发到达）。
const CmdSetPassiveDays = "SetPassiveDays"

// CmdCleanPassiveTraffic 控制器 → 扫描节点 / AiAgent：清掉指定任务的被动流量缓存。
// 载荷 {TaskIde, Reason}；TaskIde 为空表示"全部释放"（超期兜底）。
const CmdCleanPassiveTraffic = "CleanPassiveTraffic"

// SetPassiveDaysCommand 控制器下发的保留天数（AiAgent 不落盘，此值仅用于日志确认）。
func SetPassiveDaysCommand(tcpData conf.TcpDataType) {
	days := T.ToInt64(T.JsonGetByPathStr(tcpData.Data, "Data.Days"))
	conf.LogDebug(conf.LogOption{LangKey: "ai.PassiveClean-02"}, "", days)
}

// CleanPassiveTrafficCommand 释放本端内存缓存的被动流量批次。
//
//   - TaskIde 非空 → 精确释放该任务在途会话的缓存（一次性任务扫描完成）
//   - TaskIde 为空 → 全部释放（控制器不便枚举时的超期兜底）
func CleanPassiveTrafficCommand(tcpData conf.TcpDataType) {
	taskIde := T.JsonGetByPathStr(tcpData.Data, "Data.TaskIde")
	reason := T.JsonGetByPathStr(tcpData.Data, "Data.Reason")

	n := DropCachedPassiveTraffic(taskIde)
	conf.LogInfo(conf.LogOption{LangKey: "ai.PassiveClean-01"}, "", taskIde, reason, n)
}

// DropCachedPassiveTraffic 释放本端缓存的被动流量批次，返回释放的报文条数。
//
// TaskIde 为空 = 全部；非空 = 仅该任务在途会话的缓存（currentTask 与 pendingBatch）。
// 幂等：没有缓存时返回 0，不报错。
//
// 加锁顺序说明：先 r.mu（守护 currentTask）后 r.batchMu（守护 pendingBatch），**不嵌套**，
// 与 HandleTrafficBatch 的取锁顺序一致，不会死锁。
func DropCachedPassiveTraffic(taskIde string) int {
	r := taskReceiver
	if r == nil {
		return 0
	}

	cleared := 0
	sessionId := ""

	r.mu.Lock()
	if r.currentTask != nil {
		if taskIde == "" || r.currentTask.TaskIde == taskIde {
			sessionId = r.currentTask.SessionId
			cleared += len(r.currentTask.TrafficBatchData)
			r.currentTask.TrafficBatchData = nil
		}
	}
	r.mu.Unlock()

	r.batchMu.Lock()
	if taskIde == "" {
		for sid, batch := range r.pendingBatch {
			cleared += len(batch)
			delete(r.pendingBatch, sid)
		}
	} else if sessionId != "" {
		if batch, ok := r.pendingBatch[sessionId]; ok {
			cleared += len(batch)
			delete(r.pendingBatch, sessionId)
		}
	}
	r.batchMu.Unlock()

	return cleared
}
