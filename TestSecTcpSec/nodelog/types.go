// Package nodelog —— 分布式日志收集的**共享协议结构体**与本地日志文件清单原语。
//
// ============================================================================
// 为什么放在共享模块（TestSecTcpSec/nodelog）
// ============================================================================
// 这套东西四端（控制器 / 扫描节点 / AiAgent / GUI）都要用，而协议结构体是**镜像约束**：
// 任何一端改了字段名/JSON tag，其余端必须同步（AGENTS.md 明令写进文档）。放在共享包里只有
// 一份定义，控制器与节点/AiAgent 直接 import，从根上避免"两端结构体各写一份然后漂移"。
// GUI 是 TypeScript，只能手写镜像（见 TestSecScanGui/electron/eleMain/nodeLog.ts）。
//
// ============================================================================
// 整体流程（对应 CLAUDE.md 3.258）
// ============================================================================
//  1. 各端把系统日志与审计日志都落在自己的 `log/` 下，文件名约定
//     `<端>-<种类>-<日期>.log`（如 `scan-system-2026-09-21.log`、`scan-audit-2026-09-21.log`）；
//  2. 控制器定时（每天 01:00）与启动时向各端要"日志清单"，对比本地已有的天数，把**缺失的**
//     那些天收过来，按天存 `log/NodeLog/<日期>/`；
//  3. GUI 点下载时：历史天直接打包；**当天**先临时收集到 `log/NodeLog/temp/`（收集前清空），
//     再打包下发，收集完删临时文件；
//  4. 收集完成后控制器可下发删除指令 —— **必须带哈希**，各端只在"本机文件当前哈希 == 控制器
//     收到的哈希"时才删（避免把收集后又写过、或根本不是同一份的文件误删）。
package nodelog

// ============================================================================
// 常量：端标识与日志种类
// ============================================================================

// 端标识（与 3.254 的组件标识一致：控制器 ctl / 扫描节点 scan / AiAgent aiagent / GUI gui）
const (
	EndCtl     = "ctl"
	EndScan    = "scan"
	EndAiAgent = "aiagent"
	EndGui     = "gui"
)

// 日志种类
const (
	KindSystem = "system" // 系统日志（程序运行全量输出）
	KindAudit  = "audit"  // 审计日志（谁在何时对什么做了什么）
	KindCrash  = "crash"  // 错误崩溃日志（panic 堆栈 + stderr 兜底输出；2026-09-25 新增）
)

// 体积上限（防止一次应答把 TCP 帧撑爆：控制器接收侧有反 DoS 大小上限）
const (
	// MaxFileBytes 单个日志文件超过它就不随应答传回（记入 ReadResult.Skipped）。
	// MaxBatchBytes 单次应答的文件内容总量上限。
	//
	// 2026-09-23 从 8MB/32MB 统一放宽到 200MB（用户明确："8M 完全不够，至少 200mb"）：
	// 真实事故——GUI 当天日志 24.8MB（帧切分 bug 时期的解析失败刷屏所致，源已修），
	// 超 8MB 被 GUI 侧静默跳过，控制器报"有文件未能收齐"，下载的包缺 GUI 日志。
	// 帧层上限 300MB、走 zlib 压缩；200MB 文件 base64 后约 267MB 仍在帧上限内。
	// 四端镜像：scanFun/NodeLog.go、aiFun/NodeLog.go 消费本常量，GUI 侧 nodeLog.ts 的
	// MAX_FILE_BYTES / MAX_BATCH_BYTES 必须同步（跨语言镜像，护栏钉住）。
	MaxFileBytes  = 200 << 20
	MaxBatchBytes = 200 << 20
)

// 协议指令名（四端共用同一批字符串，避免各写各的）
const (
	// 控制器 → 各端：要日志清单
	CmdNodeLogList = "NodeLogList"
	// 各端 → 控制器：日志清单应答
	CmdNodeLogListResult = "NodeLogListResult"
	// 控制器 → 各端：读取指定日期/种类的日志内容
	CmdNodeLogRead = "NodeLogRead"
	// 各端 → 控制器：日志内容应答
	CmdNodeLogReadResult = "NodeLogReadResult"
	// 控制器 → 各端：删除已收集且**哈希一致**的日志
	CmdNodeLogDelete = "NodeLogDelete"
	// 各端 → 控制器：删除结果
	CmdNodeLogDeleteResult = "NodeLogDeleteResult"
	// GUI → 控制器：取"可下载的天"列表
	CmdGetNodeLogDays = "GetNodeLogDays"
	// 控制器 → GUI：可下载的天列表
	CmdNodeLogDays = "NodeLogDays"
	// GUI → 控制器：下载勾选的天
	CmdDownloadNodeLog = "DownloadNodeLog"
	// 控制器 → GUI：打包好的日志（base64 zip）
	CmdNodeLogZip = "NodeLogZip"
	// GUI → 控制器：删除系统日志列表里勾选的**某几天**（2026-10-13）——
	// 语义：控制器收集副本整目录删除 + 各在线端同源文件按哈希删除；**离线端不处理**
	// （用户明确："不在线的节点不考虑"）。删过的日期留**墓碑**，不再被定时/补收重新收回来。
	CmdDeleteNodeLogDay = "DeleteNodeLogDay"
	// 控制器 → GUI：删除结果（本地删了多少文件 + 各端删掉几条 + 跳过的离线端数）
	CmdNodeLogDeleteDayResult = "NodeLogDeleteDayResult"

	// 任务日志：节点/AiAgent → 控制器（扫描完成/失败时**主动上报**）
	CmdTaskLogReport = "TaskLogReport"
	// GUI → 控制器：取任务日志列表（枚举元信息 JSON）
	CmdGetTaskLogList = "GetTaskLogList"
	// 控制器 → GUI：任务日志列表
	CmdTaskLogList = "TaskLogList"
	// GUI → 控制器：下载勾选的**任务日志批次**（日志>任务日志页签）。
	// 名字带 Batch 是为了与"任务列表右键下载某个任务的合并日志"（CollectTaskLog，2026-09-22 并发新增）
	// 区分：两者都从 GUI 发、都走 MainGui，若同名会在 MainGui 的 switch 里互相遮蔽。
	CmdDownloadTaskLogBatch = "DownloadTaskLogBatch"
	// 控制器 → GUI：打包好的任务日志（base64 zip）
	CmdTaskLogZip = "TaskLogZip"

	// 任务日志**主动拉取**（2026-09-22 新增，见 CLAUDE.md 3.265）：
	// 控制器 → 各端：把某任务的本地任务日志读出来给我（任务可能**还在扫**，日志还没上报）。
	// 与 CmdTaskLogReport 的区别：那是"本轮结束、永久留档"，本命令是**只读快照**，
	// 内容只进控制器临时目录、打包完即删，不写任务日志库、不出现在「任务日志」列表里。
	CmdTaskLogPull = "TaskLogPull"
	// 各端 → 控制器：任务日志拉取应答（Command4 原样带回请求 ID，见 NodeLogCollect 的等待表）
	CmdTaskLogPullResult = "TaskLogPullResult"
	// GUI → 控制器：任务列表右键「下载任务扫描日志 (ZIP)」——收集该任务全部来源的日志后合并打包
	CmdTaskLogCollect = "CollectTaskLog"
	// 控制器 → GUI：打包好的合并日志（base64 zip，只回给发起请求的那个 GUI）
	CmdTaskLogCollectResult = "CollectTaskLogResult"
)

// ============================================================================
// 协议结构体（四端镜像，改动必须同步 GUI 的 nodeLog.ts）
// ============================================================================

// FileInfo 某个日志文件的元信息（清单里不带内容，读取时带内容与哈希）
type FileInfo struct {
	End    string `json:"End"`              // 来源端：ctl/scan/aiagent/gui
	Kind   string `json:"Kind"`             // system/audit
	Date   string `json:"Date"`             // 2006-01-02
	Name   string `json:"Name"`             // 文件名，如 scan-system-2026-09-21.log
	Size   int64  `json:"Size"`             // 字节数
	Sha256 string `json:"Sha256,omitempty"` // 内容 SHA-256（清单里为空，读取时必带）
	// Node 来源节点 UUID。**只在控制器本地索引里填**（线上协议不带）：
	// 多台扫描节点会产生同名文件（都叫 scan-system-<日期>.log），索引必须能区分是哪个节点来的，
	// 存储也因此按 `<日期>/<节点UUID>/<文件名>` 分层，避免同名互相覆盖。
	Node string `json:"Node,omitempty"`
}

// FileContent 日志文件内容（base64）
type FileContent struct {
	FileInfo
	Data string `json:"Data"` // 文件全文的 base64
}

// ListResult 日志清单应答（各端 → 控制器）
type ListResult struct {
	End   string     `json:"End"`
	Files []FileInfo `json:"Files"`
}

// ReadRequest 读取请求（控制器 → 各端）。Dates/Kinds 为空表示"全部"。
type ReadRequest struct {
	Dates []string `json:"Dates"`
	Kinds []string `json:"Kinds"`
}

// ReadResult 读取应答（各端 → 控制器）
//
// Skipped：因超过体积上限而未随本次应答传回的文件名（控制器据此在日志里说明"少了哪些"，
// 而不是静默缺文件）。TCP 帧有反 DoS 上限，故控制器**按天**请求、单次应答还有总上限。
type ReadResult struct {
	End     string        `json:"End"`
	Files   []FileContent `json:"Files"`
	Skipped []string      `json:"Skipped,omitempty"`
}

// DeleteItem 待删除的一项：**必须带控制器收到的哈希**
type DeleteItem struct {
	Name   string `json:"Name"`
	Sha256 string `json:"Sha256"`
}

// DeleteRequest 删除请求（控制器 → 各端）
type DeleteRequest struct {
	Items []DeleteItem `json:"Items"`
}

// DeleteResult 删除结果（各端 → 控制器）
type DeleteResult struct {
	End     string   `json:"End"`
	Deleted []string `json:"Deleted"` // 哈希一致、已删除
	Skipped []string `json:"Skipped"` // 哈希不一致 / 文件不存在 / 仍在写入 → 一律不删
}

// DayInfo 控制器本地某天的收集情况（供 GUI 列表）
type DayInfo struct {
	Date        string   `json:"Date"`        // 2006-01-02
	Size        int64    `json:"Size"`        // 该天已收集文件总字节
	FileCount   int      `json:"FileCount"`   // 文件数
	Ends        []string `json:"Ends"`        // 该天收集到了哪些端
	Kinds       []string `json:"Kinds"`       // 该天收集到了哪些种类
	Level       string   `json:"Level"`       // 该天日志里出现过的最严重级别（ERROR/WARN/INFO/DEBUG/EMPTY）
	CollectedAt string   `json:"CollectedAt"` // 最近一次收集时间
	IsToday     bool     `json:"IsToday"`     // 当天：尚未落盘，点下载时才临时收集
}

// DaysResult 可下载的天列表（控制器 → GUI）
type DaysResult struct {
	Days []DayInfo `json:"Days"`
}

// DownloadRequest 下载请求（GUI → 控制器）
type DownloadRequest struct {
	Dates []string `json:"Dates"`
}

// ZipResult 打包结果（控制器 → GUI，base64 zip）
type ZipResult struct {
	FileName string   `json:"FileName"`
	Data     string   `json:"Data"`
	Dates    []string `json:"Dates"`
	Error    string   `json:"Error,omitempty"`
}

// DeleteDayRequest 删除某几天的系统日志（GUI → 控制器，2026-10-13）。
type DeleteDayRequest struct {
	Dates []string `json:"Dates"`
}

// DeleteDayResult 删除结果（控制器 → GUI）。
//
//	Files       控制器侧删掉的文件数（收集副本整目录）
//	NodeDeleted 各在线端按哈希删掉的条目数
//	NodeSkipped 各在线端拒绝删除的条目数（哈希不符/文件不存在/仍在写入）
//	OfflineEnds 被跳过的离线端数（用户明确：离线端不考虑，但结果里如实告诉用户）
type DeleteDayResult struct {
	Success     bool     `json:"Success"`
	Dates       []string `json:"Dates"`
	Files       int      `json:"Files"`
	NodeDeleted int      `json:"NodeDeleted"`
	NodeSkipped int      `json:"NodeSkipped"`
	OfflineEnds int      `json:"OfflineEnds"`
	Error       string   `json:"Error,omitempty"`
}

// ============================================================================
// 任务日志（与系统日志**完全不同**的一类，2026-09-22 新增）
// ============================================================================
//
// 系统日志：按天滚动、可"主动收集"（控制器定时/启动补收）、收集后可删。
// 任务日志：**每次扫描完成/失败时由节点主动上报**，没有"主动收集"这一说 ——
//   - 节点侧任务日志**只保留最新一次扫描**（新一次扫描开始即清空重写）；
//   - 同一天同一任务可能被发起多次扫描 → 控制器按"每次上报"分别留存，互不覆盖；
//   - 失败也要上报（否则"任务失败了但没有任何日志"最需要排查时反而没有）。
//
// 存储：`log/NodeLog/Task/<日期>/<TaskIde>/<runKey>.log` + 同名 `.json`（元信息）。
// 列表就是**枚举这些 json**（用户明确：不入库也可以），故不需要额外的索引文件。

// 任务日志的扫描结果
const (
	TaskResultOk      = "ok"      // 扫描完成
	TaskResultFail    = "fail"    // 扫描失败（含构建/执行异常）
	TaskResultStopped = "stopped" // 被用户/控制器停止
)

// TaskLogMeta 一次任务扫描的元信息（**一行一个 JSON**，GUI 列表直接枚举）
type TaskLogMeta struct {
	TaskIde  string `json:"TaskIde"`
	TaskName string `json:"TaskName"`
	End      string `json:"End"`  // 上报端：scan / aiagent
	Node     string `json:"Node"` // 上报节点 UUID（同一任务可能被多节点/多端执行）
	Date     string `json:"Date"` // 归属日期 = 扫描开始时间的日期
	// RunKey 同一天同一任务的**第几次扫描**的唯一键（= `<端>-<开始时间>`）。
	// 没有它，同一天同一任务扫两次就会互相覆盖 —— 这正是用户点名要考虑的场景。
	RunKey string `json:"RunKey"`
	// ScanBatch 本次扫描的批次号（控制器在一轮扫描开始时生成、随任务下发）。
	// 同一次发起的多个端（扫描节点 + AiAgent）批次号相同 → 控制器据此把它们**归并成列表里的一条**；
	// 人工/定时的下一次发起是新批次 → 列表里另起一行。
	ScanBatch string `json:"ScanBatch,omitempty"`
	StartTime string `json:"StartTime"` // 2006-01-02 15:04:05
	EndTime   string `json:"EndTime"`
	Result    string `json:"Result"`          // ok/fail/stopped
	Error     string `json:"Error,omitempty"` // 失败原因（Result != ok 时）
	// 漏洞数量（按等级）—— 由上报端统计它**本次实际发现并上报**的漏洞
	VulnCritical int    `json:"VulnCritical"`
	VulnHigh     int    `json:"VulnHigh"`
	VulnMedium   int    `json:"VulnMedium"`
	VulnLow      int    `json:"VulnLow"`
	FileName     string `json:"FileName"` // 控制器侧保存的日志文件名（<runKey>.log）
	Sha256       string `json:"Sha256"`
	Size         int64  `json:"Size"`
	ReportedAt   string `json:"ReportedAt"`
}

// TaskLogReport 任务日志上报负载（节点/AiAgent → 控制器）
type TaskLogReport struct {
	Meta TaskLogMeta `json:"Meta"`
	Data string      `json:"Data"` // 日志全文的 base64
}

// TaskLogBatch **一次扫描**在列表里的一行：同批次（同一次发起）的多端日志归并成一条。
//
// 为什么要有这一层：同一次扫描会有多个端产生日志（扫描节点 + AiAgent），它们的上报时间可能
// 相差很久（节点先扫、AiAgent 后跑）。若按"每次上报"平铺，同一次扫描会出现两行；
// 按 `ScanBatch` 归并后**一行 = 一次发起**，人工/定时的下一次发起是新批次，自然另起一行。
type TaskLogBatch struct {
	TaskIde  string `json:"TaskIde"`
	TaskName string `json:"TaskName"`
	// ScanBatch 批次号（控制器一轮扫描开始时生成）；旧记录没有批次号时退化为该次的 runKey
	ScanBatch string `json:"ScanBatch"`
	// BatchKey 该行在列表里的唯一标识 = `<日期>/<TaskIde>/<批次号>`（下载时原样传回）
	BatchKey  string `json:"BatchKey"`
	Date      string `json:"Date"`
	StartTime string `json:"StartTime"` // 本批次最早一次上报的开始时间
	EndTime   string `json:"EndTime"`   // 本批次最晚一次上报的结束时间
	// Result 本批次**最差**的结果：fail > stopped > ok
	// （一次扫描里只要有一端失败，这一行就该显示失败 —— 否则失败会被成功的那端盖住）
	Result string `json:"Result"`
	Error  string `json:"Error,omitempty"`
	// 漏洞分级数量（控制器用自己已有的权威数据填，见 3.260）
	VulnCritical int `json:"VulnCritical"`
	VulnHigh     int `json:"VulnHigh"`
	VulnMedium   int `json:"VulnMedium"`
	VulnLow      int `json:"VulnLow"`
	// Ends/Nodes 本批次有哪些端/节点报了日志（列表里展示"来源"）
	Ends       []string `json:"Ends"`
	Nodes      []string `json:"Nodes"`
	RunCount   int      `json:"RunCount"`  // 本批次收到几份日志（端数）
	FileNames  []string `json:"FileNames"` // 该批次包含的日志文件名
	Size       int64    `json:"Size"`      // 本批次日志总字节
	ReportedAt string   `json:"ReportedAt"`
}

// TaskLogListResult 任务日志列表（控制器 → GUI）：**按批次聚合后**的行
type TaskLogListResult struct {
	Items []TaskLogBatch `json:"Items"`
}

// TaskLogDownloadRequest 下载勾选的任务日志（GUI → 控制器）
// Keys 形如 `<日期>/<TaskIde>/<runKey>`（列表里每行的唯一标识）
type TaskLogDownloadRequest struct {
	Keys []string `json:"Keys"`
}

// TaskLogPullRequest 主动拉取某任务的本地任务日志（控制器 → 扫描节点 / AiAgent）。
//
// 请求 ID 走 TCP 的 Command4（与 NodeLogList/Read/Delete 同一套等待表），故这里没有 ReqId 字段。
type TaskLogPullRequest struct {
	TaskIde string `json:"TaskIde"`
}

// TaskLogPullResult 拉取应答（扫描节点 / AiAgent → 控制器）。
//
// Data 为空 + Error 非空 = 本端没有该任务的日志（没扫过 / 日志文件还没建）。
// Result 为空表示"任务仍在进行中"（本端还不知道最终结果），控制器据此在合并文件里标注。
type TaskLogPullResult struct {
	TaskIde   string `json:"TaskIde"`
	Node      string `json:"Node"` // 来源端 UUID（多节点分布扫描时用来区分是谁的日志）
	End       string `json:"End"`  // 来源端类型：scan / aiagent
	Date      string `json:"Date"`
	RunKey    string `json:"RunKey"`
	StartTime string `json:"StartTime"`
	EndTime   string `json:"EndTime"`
	Result    string `json:"Result"` // ok/fail/stopped；空=仍在进行中
	// ScanBatch 本轮扫描的批次号（2026-09-23 补）。**与主动上报路径同源**，
	// 让控制器能把"主动拉到的"和"已上报的"按同一批次归并 —— 合并时靠它区分
	// "同一时间窗口的多节点"与"先后两次发起"（见 MergeTaskLogSources 的分组口径）。
	// 端上拿不到运行态时为空，控制器按 runKey 兜底归组。
	ScanBatch string `json:"ScanBatch,omitempty"`
	Sha256    string `json:"Sha256"`
	Size      int64  `json:"Size"`
	Data      string `json:"Data"` // 日志全文的 base64
	Error     string `json:"Error,omitempty"`
}

// TaskLogCollectRequest 任务列表右键「下载任务扫描日志 (ZIP)」请求（GUI → 控制器）。
//
// TaskIde 是**当前右键选中的任务**；控制器据此收集该任务的日志（已上报的直接取本地副本，
// 仍在扫的主动向各端拉取）后合并、打包回传。
type TaskLogCollectRequest struct {
	TaskIde string `json:"TaskIde"`
}

// TaskLogCollectResult 打包结果（控制器 → **发起请求的那个 GUI**，base64 zip）
type TaskLogCollectResult struct {
	Success  bool   `json:"success"`
	TaskIde  string `json:"TaskIde"`
	FileName string `json:"FileName"`
	Data     string `json:"Data"` // base64 zip
	// Sources 本次合并了哪些来源（"scan@scan-xxxx" / "aiagent@ai-xxxx"），供日志与排查
	Sources []string `json:"Sources,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// IndexFile 控制器某天目录下的索引（`log/NodeLog/<日期>/index.json`）
//
// 为什么要索引：GUI 列表要显示"大小 / 文件数 / 级别 / 收集时间"，若每次列表都去读当天
// 所有日志文件全文来算级别，代价太高；收集时顺手算好写进索引即可。
type IndexFile struct {
	Date        string     `json:"Date"`
	CollectedAt string     `json:"CollectedAt"`
	Level       string     `json:"Level"` // 该天所有文件里最严重的级别
	Files       []FileInfo `json:"Files"`
}
