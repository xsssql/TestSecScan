package confType

// TaskLogReport.go —— AiAgent 的**任务日志上报**（2026-09-22 新增，与扫描节点 confType/TaskLogReport.go 同构）
//
// ============================================================================
// 任务日志与系统日志是两类东西
// ============================================================================
// 系统日志：按天滚动、由控制器**主动收集**、收集后可删。
// 任务日志：**任务结束/失败时由本端主动上报**，控制器没有"主动收集"这一说。
//   - 本端任务日志**只保留最新一次执行**：新一次开始即清空重写（`ResetTaskLog`）；
//   - 同一天同一任务可能被发起多次 → 上报带 `RunKey`（`<端>-<开始时间>`）区分，控制器分别留存；
//   - **失败也要上报**：任务失败时最需要日志。
//
// ============================================================================
// 漏洞分级数量不在本端统计（用户 2026-09-22 明确）
// ============================================================================
// 本端只能数"自己报了多少条发现"，与控制器实际入库的结果可能有出入；而控制器任务列表里
// 那份统计是权威的。故分级数量（以及任务名）由**控制器在收到上报时用自己的数据填**。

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

// taskRunStat 一次任务执行的运行态（开始时间）
type taskRunStat struct {
	ScanBatch string
	StartTime time.Time
}

var taskRunStats = struct {
	sync.Mutex
	m map[string]*taskRunStat
}{m: make(map[string]*taskRunStat)}

// TaskRunBegin 记录某任务本轮开始：清空**上一次**的任务日志文件。
//
// 必须在新一轮真正开始前调用（见 aiAgent.Manager.RunTask）。
func TaskRunBegin(taskIde, scanBatch string) {
	if taskIde == "" {
		return
	}
	taskRunStats.Lock()
	taskRunStats.m[taskIde] = &taskRunStat{ScanBatch: scanBatch, StartTime: time.Now()}
	taskRunStats.Unlock()

	// 清空上一次执行留下的任务日志（等 owner goroutine 处理完再返回，避免与写入竞争）。
	// 批次号一并登记：任务日志按批次分文件（log/task/<任务号>/aiagent-task-<任务号>-<批次>.log），
	// 登记必须先于清空事件被处理，否则会清错文件（见 ResetTaskLog 注释）。
	ResetTaskLog(taskIde, scanBatch)

	// 审计：本 AiAgent 开始执行某任务
	Audit(AuditEvent{
		Actor:  GConf.UUID,
		Action: AuditActionTaskStart,
		Target: taskIde,
		Result: AuditResultOK,
	})
}

// TaskRunFinish 结束本轮任务并**上报任务日志 + 元信息**。
//
// result 传空表示"按会话状态自动判定"：stopped/fail/ok（调用方用 defer 调用即可，
// 无需关心退出路径）。幂等：运行态取出即删除，重复调用不会重复上报。
func TaskRunFinish(taskIde, result, errMsg string) {
	if taskIde == "" {
		return
	}
	taskRunStats.Lock()
	st := taskRunStats.m[taskIde]
	delete(taskRunStats.m, taskIde)
	taskRunStats.Unlock()

	startTime := time.Now()
	scanBatch := ""
	if st != nil {
		startTime = st.StartTime
		scanBatch = st.ScanBatch
	}
	if result == "" {
		result = nodelog.TaskResultOk
	}

	// 关键：先把异步日志队列落盘，任务日志内容才完整（否则会少最后几行）
	FlushLogFiles()
	FlushAuditLog()

	raw, err := nodelog.Snapshot(taskLogFilePath(taskIde))
	if err != nil {
		LogDebug(LogOption{LangKey: "ai.TaskLogReport-01"}, "", taskIde, err)
		return
	}

	meta := nodelog.TaskLogMeta{
		TaskIde:   taskIde,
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
	if err := Call.SendTcpDataJson(nil, AiChannel, nodelog.CmdTaskLogReport, "", "", nodelog.CmdTaskLogReport, rep); err != nil {
		LogWarn(LogOption{LangKey: "ai.TaskLogReport-02"}, "", taskIde, err)
		return
	}
	LogInfo(LogOption{LangKey: "ai.TaskLogReport-03"}, "", taskIde, result, meta.Size)

	// 审计：本轮任务结束（含失败 —— 失败也要留痕）
	Audit(AuditEvent{
		Actor:  GConf.UUID,
		Action: AuditActionTaskStop,
		Target: taskIde,
		Result: result,
		Detail: fmt.Sprintf("start=%s end=%s size=%d", meta.StartTime, meta.EndTime, meta.Size),
	})
}

// TaskLogPull 控制器**主动拉取**某任务的本地任务日志（Command1=aiagent Command2=TaskLogPull）。
//
// 与 TaskRunFinish 的上报不是一回事：上报只在"本轮结束"时发生，而用户可能在**任务还在跑**的时候
// 就想把日志下下来。本命令是**只读快照**：不改状态、不上报、不写控制器的任务日志库。
//
// 文件占用：本端任务日志的写句柄由 ownerLoop 的 taskFiles 持有（任务结束后不主动关闭，
// 靠 LRU 上限兜底，见 ailogfile.go 注释），所以不能靠"删/移文件"取内容。这里与上报同路：
// 先 `FlushLogFiles()` 把异步队列落盘，再 `nodelog.Snapshot` **重新打开读全文**
// （Go 在 Windows 上以共享模式打开，读一个正在被追加写的文件是安全的），内容 base64 回控制器。
func TaskLogPull(conn net.Conn, tcpData TcpDataType) {
	var req nodelog.TaskLogPullRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		LogError(LogOption{LangKey: "ai.TaskLogPull-01"}, "", err)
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

	FlushLogFiles()
	FlushAuditLog()

	raw, err := nodelog.Snapshot(taskLogFilePath(req.TaskIde))
	if err != nil {
		res.Error = "本端没有该任务的日志: " + err.Error()
		replyTaskLogPull(conn, tcpData, res)
		LogDebug(LogOption{LangKey: "ai.TaskLogPull-02"}, "", req.TaskIde, err)
		return
	}
	res.Size = int64(len(raw))
	res.Sha256 = nodelog.HashBytes(raw)
	res.Data = base64.StdEncoding.EncodeToString(raw)
	replyTaskLogPull(conn, tcpData, res)
	LogInfo(LogOption{LangKey: "ai.TaskLogPull-03"}, "", req.TaskIde, res.Size)
}

// replyTaskLogPull 回拉取应答（Command4 原样带回请求 ID，控制器靠它把应答交回等待方）
func replyTaskLogPull(conn net.Conn, tcpData TcpDataType, res nodelog.TaskLogPullResult) {
	if Call.SendTcpDataJson == nil {
		return
	}
	_ = Call.SendTcpDataJson(conn, AiChannel, nodelog.CmdTaskLogPullResult, "",
		tcpData.Command4Str, nodelog.CmdTaskLogPullResult, res)
}
