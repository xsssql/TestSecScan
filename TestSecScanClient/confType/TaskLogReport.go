package confType

// TaskLogReport.go —— 扫描节点的**任务日志上报**（2026-09-22 新增）
//
// ============================================================================
// 任务日志与系统日志是两类东西
// ============================================================================
// 系统日志：按天滚动、由控制器**主动收集**、收集后可删（见 confType/NodeLog.go）。
// 任务日志：**每次扫描完成/失败/被停止时由本节点主动上报**，控制器没有"主动收集"这一说。
//   - 本节点任务日志**只保留最新一次扫描**：新一次扫描开始即清空重写（`ResetTaskLog`），
//     否则上一次的内容混在里面会误导排查；
//   - 同一天同一任务可能被发起多次扫描 → 上报时带 `RunKey`（`<端>-<开始时间>`）区分，
//     控制器按每次上报分别留存，绝不互相覆盖；
//   - **失败也要上报**：任务失败时最需要日志，若只在成功时上报，恰恰在最需要排查时没有材料。
//
// ============================================================================
// 元信息（落成 JSON，不落库）
// ============================================================================
// 每次上报带一份 `nodelog.TaskLogMeta`：任务名 / 开始时间 / 结束时间 / 成功失败 / 上报端 / 节点。
// 控制器把它与日志正文一起存成 `log/NodeLog/Task/<日期>/<TaskIde>/<runKey>.json`，
// GUI 列表**直接枚举这些 json**。
//
// **漏洞分级数量不在本端统计**（用户 2026-09-22 明确）：本端只能数"自己发出去多少条"，
// 与控制器实际入库的结果可能有出入（重复上报/去重/等级被 GUI 改过）；而控制器任务列表里的
// 数字是权威的。故这几个字段由**控制器在收到上报时用自己已有的数据填**。

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/TestSecTcpSec/nodelog"
	T "github.com/xsssql/tools/tools"
)

// taskRunStat 一次扫描的运行态（开始时间 + 漏洞分级计数）
type taskRunStat struct {
	TaskName  string
	ScanBatch string
	StartTime time.Time
}

var taskRunStats = struct {
	sync.Mutex
	m map[string]*taskRunStat
}{m: make(map[string]*taskRunStat)}

// TaskRunBegin 记录某任务本轮扫描开始：清空计数、清空**上一次**的任务日志文件。
//
// 必须在新一轮扫描真正开始前调用（见 scanFun.QueueTaskInit）：
// 任务日志"只保留最新一次扫描"，清空动作放在这里才与"本轮日志"语义一致。
func TaskRunBegin(taskIde, taskName, scanBatch string) {
	if taskIde == "" {
		return
	}
	taskRunStats.Lock()
	taskRunStats.m[taskIde] = &taskRunStat{TaskName: taskName, ScanBatch: scanBatch, StartTime: time.Now()}
	taskRunStats.Unlock()

	// 清空上一次扫描留下的任务日志内容（等 owner goroutine 处理完再返回，避免与写入竞争）。
	// 批次号一并登记：任务日志按批次分文件（log/task/<任务号>/scan-task-<任务号>-<批次>.log），
	// 登记必须先于清空哨兵被处理，否则会清错文件（见 ResetTaskLog 注释）。
	ResetTaskLog(taskIde, scanBatch)

	// 审计：本节点开始执行某任务
	Audit(AuditEvent{
		Actor:  GConf.UUID,
		Action: AuditActionTaskStart,
		Target: taskIde,
		Result: AuditResultOK,
		Detail: taskName,
	})
}

// TaskRunFinish 结束本轮扫描并**上报任务日志 + 元信息**。
//
// result 传空表示"按任务状态自动判定"（推荐：调用方用 defer 调用，无需关心退出路径）：
//
//	TaskStatus 0=已停止/取消 → stopped；6=扫描异常 → fail；其余 → ok
//
// errMsg 非空时作为失败原因记录（即使 result 判定为 ok 也会带上，便于排查）。
//
// 幂等性：运行态被取出即删除，重复调用不会重复上报。
func TaskRunFinish(taskIde, result, errMsg string) {
	if taskIde == "" {
		return
	}
	taskRunStats.Lock()
	st := taskRunStats.m[taskIde]
	delete(taskRunStats.m, taskIde)
	taskRunStats.Unlock()

	startTime := time.Now()
	taskName := ""
	scanBatch := ""
	status := 0
	if st != nil {
		startTime = st.StartTime
		taskName = st.TaskName
		scanBatch = st.ScanBatch
	}
	LTask.Lock()
	if run, ok := GConf.TaskRun[taskIde]; ok {
		if taskName == "" {
			taskName = run.Config.TaskName
		}
		status = run.Config.TaskStatus
	}
	LTask.Unlock()

	if result == "" {
		switch status {
		case 0, 3: // 已停止 / 暂停扫描（暂停也是用户主动中断本轮，日志结果记 stopped）
			result = nodelog.TaskResultStopped
		case 6: // 扫描异常
			result = nodelog.TaskResultFail
		default:
			result = nodelog.TaskResultOk
		}
	}

	// 关键：先把异步日志队列落盘，任务日志内容才是完整的（否则会少最后几行）
	FlushLogs()
	FlushAuditLog()

	raw, err := nodelog.Snapshot(TaskLogPath(taskIde))
	if err != nil {
		// 没有任务日志（例如任务在真正扫描前就被停止）：只记调试，不上报空日志
		LogDebug(LogOption{LangKey: "scan.TaskLogReport-01"}, "", taskIde, err)
		return
	}

	meta := nodelog.TaskLogMeta{
		TaskIde:   taskIde,
		TaskName:  taskName,
		End:       ComponentTag,
		Node:      GConf.UUID,
		Date:      startTime.Format("2006-01-02"),
		RunKey:    nodelog.TaskRunKey(ComponentTag, startTime.Format("2006-01-02 15:04:05")),
		ScanBatch: scanBatch,
		StartTime: startTime.Format("2006-01-02 15:04:05"),
		EndTime:   time.Now().Format("2006-01-02 15:04:05"),
		Result:    result,
		Error:     errMsg,
		Sha256:    nodelog.HashBytes(raw),
		Size:      int64(len(raw)),
	}
	rep := nodelog.TaskLogReport{Meta: meta, Data: base64.StdEncoding.EncodeToString(raw)}
	if Call.SendTcpDataJson == nil {
		return
	}
	if err := Call.SendTcpDataJson(nil, "scan", nodelog.CmdTaskLogReport, "", "", nodelog.CmdTaskLogReport, rep); err != nil {
		LogWarn(LogOption{LangKey: "scan.TaskLogReport-02"}, "", taskIde, err)
		return
	}
	LogInfo(LogOption{LangKey: "scan.TaskLogReport-03"}, "", taskIde, result, meta.Size)

	// 审计：本轮扫描结束（含失败/停止 —— 失败也要留痕）
	Audit(AuditEvent{
		Actor:  GConf.UUID,
		Action: AuditActionTaskStop,
		Target: taskIde,
		Result: result,
		Detail: fmt.Sprintf("start=%s end=%s size=%d", meta.StartTime, meta.EndTime, meta.Size),
	})
}

// TaskLogPull 控制器**主动拉取**某任务的本地任务日志（Command1="scan" Command2="TaskLogPull"）。
//
// ============================================================================
// 为什么需要它（与 TaskRunFinish 的上报不是一回事）
// ============================================================================
// 上报只在"本轮扫描结束"时发生，而用户很可能在**任务还在扫**的时候就想把日志下下来
// （任务卡住、进度不动、想看看到底在干什么）。此时日志只在各端本地，控制器手里没有副本，
// 只能向本端要。本命令是**只读快照**：不改状态、不上报、不写控制器的任务日志库。
//
// ============================================================================
// 文件占用：为什么是"读出内容再发"，而不是让控制器来取文件
// ============================================================================
// 本端任务日志的写句柄在任务结束后**仍然被 writerLoop 的 taskPool 持有**（不随任务结束关闭，
// 只有下一轮 ResetTaskLog 或进程退出才关），所以"删/移文件"或"独占打开"都会失败。
// 这里与上报走同一条路：
//  1. 先 `FlushLogs()` 把异步队列落盘（否则快照会少最后几行）；
//  2. 再 `nodelog.Snapshot` **重新打开读全文** —— Go 在 Windows 上以共享模式打开文件，
//     读一个正在被追加写的文件是安全的（见 nodelog/inventory.go 的 Snapshot 注释）；
//  3. 把内容 base64 回给控制器**临时存储**，由控制器汇总打包。
func TaskLogPull(conn net.Conn, tcpData TcpDataType) {
	var req nodelog.TaskLogPullRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		LogError(LogOption{LangKey: "scan.TaskLogPull-01"}, "", err)
		replyTaskLogPull(conn, tcpData, nodelog.TaskLogPullResult{Node: GConf.UUID, End: ComponentTag, Error: err.Error()})
		return
	}

	res := nodelog.TaskLogPullResult{
		TaskIde: req.TaskIde,
		Node:    GConf.UUID,
		End:     ComponentTag,
	}
	if req.TaskIde == "" {
		res.Error = "taskIde 为空"
		replyTaskLogPull(conn, tcpData, res)
		return
	}

	// 本轮扫描的运行态（拿到就说明任务**还在扫**）：开始时间 + 批次
	taskRunStats.Lock()
	st := taskRunStats.m[req.TaskIde]
	taskRunStats.Unlock()
	startTime := time.Now()
	if st != nil {
		startTime = st.StartTime
		res.ScanBatch = st.ScanBatch // 与主动上报路径同源，控制器按它归并"同一时间窗口"
	}
	res.Date = startTime.Format("2006-01-02")
	res.StartTime = startTime.Format("2006-01-02 15:04:05")
	res.EndTime = time.Now().Format("2006-01-02 15:04:05")
	res.RunKey = nodelog.TaskRunKey(ComponentTag, res.StartTime)
	// Result 留空 = "任务仍在进行中"（不在 taskRunStats 里说明本轮已结束但可能还没上报完，
	// 本端无法断定最终结果）→ 由控制器在合并文件里按"—"标注。

	// 关键：先冲刷异步队列，再按需重新打开读全文（文件可能仍被本进程写句柄持有）
	FlushLogs()
	FlushAuditLog()

	raw, err := nodelog.Snapshot(TaskLogPath(req.TaskIde))
	if err != nil {
		// 没有该任务的日志（没扫过 / 还没写过任何一行）：不是错误，如实回空
		res.Error = "本端没有该任务的日志: " + err.Error()
		replyTaskLogPull(conn, tcpData, res)
		LogDebug(LogOption{LangKey: "scan.TaskLogPull-02"}, "", req.TaskIde, err)
		return
	}
	res.Size = int64(len(raw))
	res.Sha256 = nodelog.HashBytes(raw)
	res.Data = base64.StdEncoding.EncodeToString(raw)
	replyTaskLogPull(conn, tcpData, res)
	LogInfo(LogOption{LangKey: "scan.TaskLogPull-03"}, "", req.TaskIde, res.Size)
}

// replyTaskLogPull 回任务日志拉取应答（Command4 原样带回请求 ID，控制器靠它把应答交回等待方）
func replyTaskLogPull(conn net.Conn, tcpData TcpDataType, res nodelog.TaskLogPullResult) {
	if Call.SendTcpDataJson == nil {
		return
	}
	_ = Call.SendTcpDataJson(conn, "scan", nodelog.CmdTaskLogPullResult, "",
		tcpData.Command4Str, nodelog.CmdTaskLogPullResult, res)
}
