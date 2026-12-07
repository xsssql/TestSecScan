package aiFun

// NodeLog.go —— AiAgent 侧的日志收集应答（2026-09-22 新增，与扫描节点 scanFun/NodeLog.go 同构）
//
// ============================================================================
// 本端要回答控制器的三个问题
// ============================================================================
//  1. `NodeLogList`   —— 你有哪些日志文件？（清单，只 Stat 不算哈希，要轻）
//  2. `NodeLogRead`   —— 把这些天/这些种类的日志内容给我（**当天文件正被本进程占用**：
//     AiAgent 的系统日志是 stdout/stderr 分流后异步落盘的，故先 FlushLogFiles 再读快照）
//  3. `NodeLogDelete` —— 这些文件已收走，可删（**必须带哈希**：本机文件当前哈希与控制器收到的
//     哈希一致才删，避免把"收集后又写过""根本不是同一份"的文件误删）
//
// 协议结构体在共享模块 `TestSecTcpSec/nodelog`（四端镜像）。
//
// ============================================================================
// AiAgent 的日志文件是哪些
// ============================================================================
// 只认 `<端>-<种类>-<日期>.log`（`aiagent-system-*.log` 与 `aiagent-audit-*.log`）——
// 任务日志 `aiagent-task-<TaskID>.log` **不在收集范围**（它是按任务隔离的排查材料，
// 与"按天归档的系统/审计日志"不是一类，混进来会让按天目录变成大杂烩）。

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/nodelog"
	T "github.com/xsssql/tools/tools"
)

// aiLogDir 本端日志目录（系统日志、审计日志、任务日志同目录，靠文件名区分）
func aiLogDir() string { return conf.GetDIr() + "log" }

// flushLocalLogs 读快照前把异步日志队列落盘（否则当天日志会少最后几行）
func flushLocalLogs() {
	conf.FlushLogFiles()
	conf.FlushAuditLog()
}

// NodeLogList 控制器要日志清单
func NodeLogList(conn net.Conn, tcpData conf.TcpDataType) {
	files := nodelog.ListLocalLogFiles(aiLogDir())
	res := nodelog.ListResult{End: conf.ComponentTag, Files: files}
	_ = conf.Call.SendTcpDataJson(conn, conf.AiChannel, nodelog.CmdNodeLogListResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogListResult, res)
	conf.LogDebug(conf.LogOption{LangKey: "ai.NodeLog-01"}, "", len(files))
}

// NodeLogRead 控制器要日志内容
//
// 体积保护：单文件超过 nodelog.MaxFileBytes、或单次总量超过 MaxBatchBytes 的文件不传，
// 文件名记进 Skipped（控制器据此说明"少了哪些"，而不是静默缺文件）。
func NodeLogRead(conn net.Conn, tcpData conf.TcpDataType) {
	var req nodelog.ReadRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		_ = conf.LogError(conf.LogOption{LangKey: "ai.NodeLog-02"}, "", err)
		_ = conf.Call.SendTcpDataJson(conn, conf.AiChannel, nodelog.CmdNodeLogReadResult, "",
			tcpData.Command4Str, nodelog.CmdNodeLogReadResult, nodelog.ReadResult{End: conf.ComponentTag})
		return
	}

	// 关键：先把异步日志队列落盘（AiAgent 的系统日志走 stdout/stderr 分流 + 队列）
	flushLocalLogs()

	dir := aiLogDir()
	targets := nodelog.FilterFiles(nodelog.ListLocalLogFiles(dir), req.Dates, req.Kinds)
	res := nodelog.ReadResult{End: conf.ComponentTag, Files: make([]nodelog.FileContent, 0, len(targets))}
	var total int64
	for _, f := range targets {
		path := filepath.Join(dir, f.Name)
		if fi, err := os.Stat(path); err == nil {
			f.Size = fi.Size()
		}
		if f.Size > nodelog.MaxFileBytes || total+f.Size > nodelog.MaxBatchBytes {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		data, err := nodelog.Snapshot(path)
		if err != nil {
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		f.Sha256 = nodelog.HashBytes(data)
		f.Size = int64(len(data))
		total += f.Size
		res.Files = append(res.Files, nodelog.FileContent{FileInfo: f, Data: base64.StdEncoding.EncodeToString(data)})
	}

	_ = conf.Call.SendTcpDataJson(conn, conf.AiChannel, nodelog.CmdNodeLogReadResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogReadResult, res)
	conf.LogDebug(conf.LogOption{LangKey: "ai.NodeLog-03"}, "", len(res.Files), len(res.Skipped), total)
}

// NodeLogDelete 控制器通知"这些日志已收走，可删"
//
// **安全约束（用户明确要求）**：只删"本机文件当前哈希 == 控制器收到的哈希"的那些 ——
// 收集之后又被写过的文件（含**当天日志**）哈希必然不同，一律不删。
func NodeLogDelete(conn net.Conn, tcpData conf.TcpDataType) {
	var req nodelog.DeleteRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		_ = conf.LogError(conf.LogOption{LangKey: "ai.NodeLog-02"}, "", err)
		_ = conf.Call.SendTcpDataJson(conn, conf.AiChannel, nodelog.CmdNodeLogDeleteResult, "",
			tcpData.Command4Str, nodelog.CmdNodeLogDeleteResult, nodelog.DeleteResult{End: conf.ComponentTag})
		return
	}

	dir := aiLogDir()
	res := nodelog.DeleteResult{End: conf.ComponentTag}
	for _, item := range req.Items {
		// 允许带一层子目录（system/…，2026-09-25）：系统/崩溃日志落在 log/system/ 下。
		// 仍防路径穿越：Clean 后必须是纯相对路径，且只删契约文件。
		name := filepath.Clean(strings.TrimSpace(item.Name))
		if name == "" || name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) || item.Sha256 == "" {
			continue
		}
		if _, _, _, ok := nodelog.ParseLogFileName(name); !ok {
			continue
		}
		path := filepath.Join(dir, name)
		cur, err := nodelog.HashFile(path)
		if err != nil || cur != item.Sha256 {
			res.Skipped = append(res.Skipped, name) // 哈希不一致/不存在 → 不删
			continue
		}
		if err := os.Remove(path); err != nil {
			res.Skipped = append(res.Skipped, name)
			continue
		}
		res.Deleted = append(res.Deleted, name)
	}

	// 审计：删除本机日志（不可逆操作，必须留痕）
	conf.Audit(conf.AuditEvent{
		Actor:  conf.GConf.UUID,
		Action: conf.AuditActionLogDownload,
		Target: "aiagent-log-delete",
		Result: conf.AuditResultOK,
		Detail: T.ToStr(len(res.Deleted)) + " deleted, " + T.ToStr(len(res.Skipped)) + " skipped at " + time.Now().Format("2006-01-02 15:04:05"),
	})

	_ = conf.Call.SendTcpDataJson(conn, conf.AiChannel, nodelog.CmdNodeLogDeleteResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogDeleteResult, res)
	conf.LogInfo(conf.LogOption{LangKey: "ai.NodeLog-04"}, "", len(res.Deleted), len(res.Skipped))
}
