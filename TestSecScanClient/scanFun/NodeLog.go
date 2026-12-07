package scanFun

// NodeLog.go —— 扫描节点侧的日志收集应答（2026-09-22 新增）
//
// ============================================================================
// 本端要回答控制器的三个问题
// ============================================================================
//  1. `NodeLogList`   —— 你有哪些日志文件？（清单，只 Stat 不算哈希，要轻）
//  2. `NodeLogRead`   —— 把这些天/这些种类的日志内容给我（**当天文件正被本进程占用**，
//     故先 Flush 队列再按需重新打开读全文，见下）
//  3. `NodeLogDelete` —— 这些文件已经收集走了，可以删（**必须带哈希**：只有本机文件当前哈希
//     与控制器收到的哈希一致才删，避免把"收集后又写过""根本不是同一份"的文件误删）
//
// 协议结构体在共享模块 `TestSecTcpSec/nodelog`（四端镜像，改动要同步 GUI 的 nodeLog.ts）。
//
// ============================================================================
// 为什么读之前必须先 FlushLogs
// ============================================================================
// 系统日志是**异步写**的（投递队列由 writerLoop 串行落盘），"文件里现在有什么"不等于"已经产生的
// 日志"。不先冲刷，当天日志的快照会少最后几行（用户拿到的日志缺尾部，且看不出少了）。
// 审计日志是同步直写，无需冲刷（FlushAuditLog 只是把句柄 Sync+Close，保证缓冲区落盘）。

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/nodelog"
	T "github.com/xsssql/tools/tools"
)

// nodeLogDir 本端日志目录（系统日志与审计日志同目录）
func nodeLogDir() string { return conf.GetDIr() + "log" }

// flushLocalLogs 读快照前把异步队列落盘（审计日志为同步直写，这里只做句柄落盘兜底）
func flushLocalLogs() {
	conf.FlushLogs()
	conf.FlushAuditLog()
}

// NodeLogList 控制器要日志清单（Command1="scan" Command2="NodeLogList"）
func NodeLogList(conn net.Conn, tcpData conf.TcpDataType) {
	files := nodelog.ListLocalLogFiles(nodeLogDir())
	res := nodelog.ListResult{End: conf.ComponentTag, Files: files}
	_ = conf.Call.SendTcpDataJson(conn, "scan", nodelog.CmdNodeLogListResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogListResult, res)
	conf.LogDebug(conf.LogOption{LangKey: "scan.NodeLog-01"}, "", len(files))
}

// NodeLogRead 控制器要日志内容（Command1="scan" Command2="NodeLogRead"）
//
// 体积保护：单文件超过 nodelog.MaxFileBytes、或单次总量超过 MaxBatchBytes 的文件不传，
// 文件名记进 Skipped（控制器会记日志说明"少了哪些"，而不是静默缺文件）。
func NodeLogRead(conn net.Conn, tcpData conf.TcpDataType) {
	var req nodelog.ReadRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.NodeLog-02"}, "", err)
		_ = conf.Call.SendTcpDataJson(conn, "scan", nodelog.CmdNodeLogReadResult, "",
			tcpData.Command4Str, nodelog.CmdNodeLogReadResult,
			nodelog.ReadResult{End: conf.ComponentTag})
		return
	}

	// 关键：先把异步日志队列落盘，否则当天日志快照会少最后几行
	flushLocalLogs()

	dir := nodeLogDir()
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
			// 读不到（权限/被独占）也不能中断整批：记进 Skipped，让控制器知道缺了哪个
			res.Skipped = append(res.Skipped, f.Name)
			continue
		}
		f.Sha256 = nodelog.HashBytes(data)
		f.Size = int64(len(data))
		total += f.Size
		res.Files = append(res.Files, nodelog.FileContent{FileInfo: f, Data: base64.StdEncoding.EncodeToString(data)})
	}

	_ = conf.Call.SendTcpDataJson(conn, "scan", nodelog.CmdNodeLogReadResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogReadResult, res)
	conf.LogDebug(conf.LogOption{LangKey: "scan.NodeLog-03"}, "", len(res.Files), len(res.Skipped), total)
}

// NodeLogDelete 控制器通知"这些日志已收走，可删"（Command1="scan" Command2="NodeLogDelete"）
//
// **安全约束（用户明确要求）**：只删"本机文件当前哈希 == 控制器收到的哈希"的那些。
// 因此：
//   - 收集之后又被写过的文件（含**当天日志**）哈希必然不同 → 一律不删；
//   - 文件已被删除/改名的 → 跳过（不报错）；
//   - 删除结果逐项回报（Deleted / Skipped），控制器据此判断"哪台还留着日志"。
func NodeLogDelete(conn net.Conn, tcpData conf.TcpDataType) {
	var req nodelog.DeleteRequest
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.NodeLog-02"}, "", err)
		_ = conf.Call.SendTcpDataJson(conn, "scan", nodelog.CmdNodeLogDeleteResult, "",
			tcpData.Command4Str, nodelog.CmdNodeLogDeleteResult, nodelog.DeleteResult{End: conf.ComponentTag})
		return
	}

	dir := nodeLogDir()
	res := nodelog.DeleteResult{End: conf.ComponentTag}
	for _, item := range req.Items {
		// 允许带一层子目录（system/…，2026-09-25）：系统/崩溃日志落在 log/system/ 下，
		// 清单返回的是相对路径。仍防路径穿越：Clean 后必须是纯相对路径（≤一层子目录），
		// 且只删契约文件。
		// 2026-11-12 修复：校验从 ParseLogFileName（只认裸名）换成 ParseLogRelPath——
		// 带前缀的名字此前过不了校验 ⇒ system/ 下的文件**永远删不掉**（收集→重收死循环）。
		name := filepath.Clean(strings.TrimSpace(item.Name))
		if _, _, _, _, ok := nodelog.ParseLogRelPath(name); !ok {
			continue
		}
		path := filepath.Join(dir, name)
		cur, err := nodelog.HashFile(path)
		if err != nil || cur != item.Sha256 || item.Sha256 == "" {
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
		Target: "node-log-delete",
		Result: conf.AuditResultOK,
		Detail: T.ToStr(len(res.Deleted)) + " deleted, " + T.ToStr(len(res.Skipped)) + " skipped at " + time.Now().Format("2006-01-02 15:04:05"),
	})

	_ = conf.Call.SendTcpDataJson(conn, "scan", nodelog.CmdNodeLogDeleteResult, "",
		tcpData.Command4Str, nodelog.CmdNodeLogDeleteResult, res)
	conf.LogInfo(conf.LogOption{LangKey: "scan.NodeLog-04"}, "", len(res.Deleted), len(res.Skipped))
}
