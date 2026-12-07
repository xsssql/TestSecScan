package confType

// logger.go — 高性能异步日志模块（最终版）
//
// 架构：
//   - 唯一 writerLoop goroutine 负责所有文件 IO，无 mutex 竞争
//   - 调用方只做格式化 + channel 投递，微秒级返回，不阻塞扫描协程
//   - 系统日志  → log/system/scan-system-YYYY-MM-DD.log  （按天滚动）
//   - 任务日志  → log/task/<TaskID>/scan-task-<TaskID>-<批次>.log（2026-09-23 改，见下）
//   - 等级：Debug < Info < Warn < Error < Fatal
//   - 支持多语言：传入 LangKey 时自动通过 LangStr() 翻译，不传则直接打印
//   - 传入 LangKey 和 Args 时支持 fmt.Sprintf 格式化
//
// 任务日志落点（2026-09-23 按用户要求改，与 AiAgent 同构）：
// 旧布局是 log/scan/scan-task-<TaskID>.log——直接堆在 scan/ 下、且同任务多轮执行
// 互相覆盖（只保留最新一次）。用户明确要求：
//   log/task/<任务UUID>/<端>-task-<任务id>-<批次>.log
// 即按任务建子目录、按批次分文件；批次号是控制器在一轮扫描开始时生成的 ScanBatch
// （NewScanBatch，随任务下发，TaskRunBegin 时登记到本模块）。
// 新一轮开始（ResetTaskLog）时清理旧批次文件，"只保留最新一次执行"的语义不变。
// 兼容：批次未登记（旧控制器/异常路径）时退化为 log/task/<TaskID>/scan-task-<TaskID>.log。
//
// 文件名一律带组件标识（2026-09-21）：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个
// 运行目录**下。历史上扫描节点与 AiAgent 的系统日志都是 log/system/system-<日期>.log，
// 同目录时两个进程互相追加到同一个文件，崩溃兜底（fd 2 重定向）也指向同一文件 →
// 日志混杂且无法判断来源。现各自加前缀：ctl（控制器）/ scan（本端）/ aiagent（AiAgent）。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ─────────────────────────────────────────────
// 1. 日志等级
// ─────────────────────────────────────────────

type Level int32

const (
	LevelDebug Level = iota // 0 仅写文件，不输出控制台，不推送 GUI
	LevelInfo               // 1 写文件 + 控制台 + GUI 普通消息区
	LevelWarn               // 2 写文件 + 控制台 + GUI 普通消息区
	LevelError              // 3 写文件 + 控制台 + GUI 提示条高亮
	LevelFatal              // 4 同 Error，额外 os.Exit(1)
)

var levelTag = [...]string{"DEBUG", "INFO ", "WARN ", "ERROR", "FATAL"}

func (l Level) tag() string {
	if l >= 0 && int(l) < len(levelTag) {
		return levelTag[l]
	}
	return "UNKNW"
}

// ─────────────────────────────────────────────
// 2. LogOption — 日志参数结构体
// ─────────────────────────────────────────────

// LogOption 描述一条日志的元信息，所有字段均可选，零值有合理默认行为。
//
// 最简用法（不需要多语言，不指定 GUI 目标）：
//
//	Info(LogOption{}, "开始扫描 %s", ip)
//
// 完整用法：
//
//	Info(LogOption{
//	    TargetUUID: "some-gui-uuid",
//	    LangKey:    "scan.port.open",
//	}, "", port)
type LogOption struct {
	// TargetUUID GUI 推送目标 UUID；空 = 广播给所有已连接 GUI 终端
	TargetUUID string

	// LangKey 语言包 key（支持点分路径，如 "scan.port.open"）。
	// 非空时用 LangStr(LangKey, DefaultVal) 获取本地化文本作为消息 format。
	// 空时直接使用调用方传入的 msg 参数。
	LangKey string
}

// ─────────────────────────────────────────────
// 3. 内部条目
// ─────────────────────────────────────────────

type logEntry struct {
	level  Level
	taskID string // 空 = 系统日志；非空 = 任务日志
	target string // 已解析的 GUI 目标（不会为空）
	msg    string // 已完成格式化的最终消息
	ts     time.Time
	flush  chan struct{} // 非空 = 冲刷哨兵（见 flushSentinel / FlushLogs）
}

const closeSentinel Level = -1 // 关闭任务文件的内部信号
// flushSentinel 冲刷哨兵：writerLoop 处理到它时关闭 entry.flush，通知 FlushLogs 队列已排空
const flushSentinel Level = -2
// resetSentinel 重置哨兵：关闭该任务的文件句柄并把文件清空（新一次扫描开始时用，
// 见 ResetTaskLog —— 任务日志**只保留最新一次扫描**）
const resetSentinel Level = -3

// ─────────────────────────────────────────────
// 4. 全局单例
// ─────────────────────────────────────────────

var gLog = &loggerInst{}

type loggerInst struct {
	minLevel  atomic.Int32
	queue     chan logEntry
	done      chan struct{}
	closeOnce sync.Once

	// 以下字段仅在 writerLoop goroutine 内访问，完全无锁
	sysFile  *os.File
	sysDate  string
	taskPool map[string]*os.File // taskID → 文件句柄
}

// ─────────────────────────────────────────────
// 5. 初始化 / 关闭
// ─────────────────────────────────────────────

// InitLog 初始化日志系统，程序启动时调用一次。
//
//	bufSize:  异步队列深度，0 使用默认值 8192
//	minLevel: 最低输出等级，低于此等级的日志直接丢弃,0=全部写入文件 4=只有 Fatal 能通过，其余全丢弃,如果生产环境想临时屏蔽 Debug 日志减少 IO，运行时调一下就行 SetLevel(LevelInfo)  // 之后 Debug 日志不再写入
func InitLog(bufSize int, minLevel Level) {
	if bufSize <= 0 {
		bufSize = 8192
	}
	base := GetDIr() + "log"
	_ = os.MkdirAll(filepath.Join(base, "system"), 0755)
	// 任务日志按任务建目录（2026-09-23 改）：log/task/<TaskID>/…
	_ = os.MkdirAll(filepath.Join(base, "task"), 0755)

	gLog.minLevel.Store(int32(minLevel))
	gLog.queue = make(chan logEntry, bufSize)
	gLog.done = make(chan struct{})
	gLog.taskPool = make(map[string]*os.File)

	go gLog.writerLoop()
}

// ─────────────────────────────────────────────
// 5.1 组件标识与日志路径（2026-09-21）
// ─────────────────────────────────────────────

// ComponentTag 本组件在共享运行目录里的唯一标识前缀。三端同目录部署时靠它区分同名文件。
const ComponentTag = "scan"

// SysLogPath 当天系统日志的完整路径。日志模块（writeSys）与崩溃兜底
// （CrashLog.SetupCrashLog 的 fd 2 重定向）**共用本函数**：两处各写一份文件名曾是真实隐患
// ——崩溃日志与业务日志会落到不同文件，排查时找不到崩溃现场。
func SysLogPath() string {
	return filepath.Join(GetDIr()+"log", "system",
		fmt.Sprintf("%s-system-%s.log", ComponentTag, time.Now().Format("2006-01-02")))
}

// CrashLogPath 当天错误崩溃日志的完整路径（2026-09-25 新增，与系统日志同目录、种类独立）。
// 崩溃兜底（CrashLog.SetupCrashLog 的 fd 2 重定向）把 stderr 与 panic 堆栈写进这里，
// 与业务系统日志分离——排查崩溃时不用在几十 MB 的系统日志里翻 [CRASH] 标记。
// 文件名遵循日志收集契约 `<端>-<种类>-<日期>.log`（nodelog.KindCrash），收集链路自动识别。
func CrashLogPath() string {
	return filepath.Join(GetDIr()+"log", "system",
		fmt.Sprintf("%s-crash-%s.log", ComponentTag, time.Now().Format("2006-01-02")))
}

// TaskLogPath 某个任务**当前批次**的日志完整路径（2026-09-23 改为按任务建目录、按批次分文件）。
//
// 布局：log/task/<安全化 TaskID>/scan-task-<安全化 TaskID>-<安全化 批次>.log
// 批次来自 TaskRunBegin 登记（控制器一轮扫描开始时生成并随任务下发的 ScanBatch）；
// 未登记时退化为不带批次后缀（兼容旧控制器/异常路径），但仍在 log/task/<TaskID>/ 下。
func TaskLogPath(taskID string) string {
	safe := sanitizeTaskID(taskID)
	name := fmt.Sprintf("%s-task-%s", ComponentTag, safe)
	if b := TaskBatchOf(taskID); b != "" {
		name += "-" + sanitizeTaskID(b)
	}
	return filepath.Join(taskLogDir(taskID), name+".log")
}

// taskLogDir 某任务的日志目录：log/task/<安全化 TaskID>
func taskLogDir(taskID string) string {
	return filepath.Join(GetDIr()+"log", "task", sanitizeTaskID(taskID))
}

// RemoveTaskLogDir 删除某任务的端上日志目录（log/task/<安全化 TaskID>）。
// 调用方：控制器「DeleteTaskClean」（任务永久删除，在线节点就地删）与
//「PurgedTasksList」（清理墓碑清单——离线错过删除广播的节点每日对账补删，2026-11-12）。
// 控制器侧已留存每次上报的永久副本（log/NodeLog/Task/...）且该副本随任务删除一并清理，
// 端上删除不丢数据。目录不存在时返回 nil（幂等）。
func RemoveTaskLogDir(taskID string) error {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return nil
	}
	return os.RemoveAll(taskLogDir(id))
}

// ─────────────────────────────────────────────
// 5.2 任务批次登记（2026-09-23 新增，见文件头「任务日志落点」）
// ─────────────────────────────────────────────

// taskBatchCur 记录每个任务"当前批次"（TaskRunBegin → ResetTaskLog 写入）。
// 任务日志文件名按批次分文件，写日志的 150+ 调用点只传 taskID，
// 批次必须在日志模块内部查表——不可能让每个调用点都带上批次号。
// 条目不删除：任务结束后 TaskLogPull/快照仍要按"最后一次执行的批次"找到文件；
// 每任务一条 string 的驻留可以忽略不计。
var taskBatchCur = struct {
	sync.Mutex
	m map[string]string
}{m: make(map[string]string)}

// TaskBatchOf 取某任务当前批次（未登记返回空串 → 文件名不带批次后缀）
func TaskBatchOf(taskID string) string {
	taskBatchCur.Lock()
	defer taskBatchCur.Unlock()
	return taskBatchCur.m[taskID]
}

// registerTaskBatch 登记/覆盖某任务的当前批次。必须在投递 reset 哨兵**之前**调用：
// ownerLoop 处理 reset 时按当前登记值解析路径，晚登记会清错文件。
func registerTaskBatch(taskID, batch string) {
	taskBatchCur.Lock()
	taskBatchCur.m[taskID] = batch
	taskBatchCur.Unlock()
}

// sanitizeTaskID 任务号做文件名安全化（镜像 AiAgent 的 sanitizeTaskIde）：
// 只保留字母/数字/`_`/`-`/`.`，其余替换为 `_`。任务号来自控制器下发，
// 虽非用户输入，仍按"不可信"处理以防路径穿越（`/`、`..`）。
// 旧布局的文件名不做安全化（直接 Sprintf），本函数是随目录化布局一并补上的。
func sanitizeTaskID(taskID string) string {
	var b strings.Builder
	b.Grow(len(taskID))
	for _, r := range taskID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '_', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := b.String()
	// 纯 `..` 之类会指向父目录，兜底成固定名
	if strings.Trim(s, ".") == "" {
		return "unknown"
	}
	return s
}

// RestartChildLogPath 自重启子进程的 stdio 落点（与主进程系统日志分开，避免子进程输出
// 与主进程日志在同一文件里交错）。
func RestartChildLogPath() string {
	return filepath.Join(GetDIr()+"log", ComponentTag+"-restart-child.log")
}

// ShutdownLog 优雅关闭：等待队列全部落盘后返回。
// 建议在 main 退出前或 SIGTERM 信号处理中调用。
func ShutdownLog() {
	gLog.closeOnce.Do(func() {
		close(gLog.queue)
		<-gLog.done
	})
}

// SetLevel 运行时动态调整最低日志等级（线程安全）
func SetLevel(l Level) { gLog.minLevel.Store(int32(l)) }

// MinLevel 当前最低日志等级（供测试与排障确认；业务逻辑不要拿它做条件判断 ——
// 那是 SetLevel 的职责，读出来再分支会让"当前级别"变成两处事实）。
func MinLevel() Level { return Level(gLog.minLevel.Load()) }

// ─────────────────────────────────────────────
// 5.3 开发者模式：Debug 级日志实时推送 GUI（2026-10-09）
// ─────────────────────────────────────────────

// debugToGui 开发者模式开关：为 true 时 Debug 级日志**实时推送** GUI「日志 > 日志信息」。
//
// 与 minLevel 的分工（重要）：minLevel 管"这条日志要不要落文件/进队列"，本开关只管
// "要不要推给 GUI"。两者**互相独立**——本端 InitLog 用的 minLevel 是 LevelDebug
// （见 scanFun.Init.go，全部级别都落文件），所以开/关开发者模式**不需要**动 minLevel：
// 若关闭时把 minLevel 抬到 LevelInfo，反而会把文件里的 debug 行一起抹掉，
// 那是"关掉实时推送"，不是"降低日志级别"。
var debugToGui atomic.Bool

// SetDebugToGui 设置 Debug 级日志是否实时推送 GUI（由控制器 SetLogLevel 指令驱动）。
func SetDebugToGui(on bool) { debugToGui.Store(on) }

// DebugToGuiEnabled 当前是否实时推送 Debug 级日志到 GUI。
func DebugToGuiEnabled() bool { return debugToGui.Load() }

// ─────────────────────────────────────────────
// 6. 系统日志 API
// ─────────────────────────────────────────────
//
// opt  — 元信息（可传 LogOption{} 零值，全部使用默认行为）
// msg  — 消息主体；LangKey 非空时此参数忽略，以翻译结果为准
// args — 格式化参数，支持 fmt.Sprintf 占位符

// LogDebug 仅写文件，不输出控制台，不推送 GUI
func LogDebug(opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelDebug, "", opt, msg, args...)
}

// LogInfo 普通信息：写文件 + 控制台 + GUI 普通消息区
func LogInfo(opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelInfo, "", opt, msg, args...)
}

// LogWarn 警告：写文件 + 控制台 + GUI 普通消息区
func LogWarn(opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelWarn, "", opt, msg, args...)
}

// LogError 错误：写文件 + 控制台 + GUI 提示条高亮
func LogError(opt LogOption, msg string, args ...interface{}) error {
	return gLog.submit(LevelError, "", opt, msg, args...)
}

// LogFatal 致命：记录后调用 os.Exit(1)
func LogFatal(opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelFatal, "", opt, msg, args...)
	ShutdownLog()
	os.Exit(1)
}

// ─────────────────────────────────────────────
// 7. 任务日志 API
// ─────────────────────────────────────────────
//
// taskID 非空，日志写入 log/scan/scan-task-<taskID>.log，与系统日志完全隔离。
// 同一 taskID 的所有日志追加写入同一文件，文件句柄在 taskPool 中复用。

// TaskDebug 任务维度 Debug
func TaskDebug(taskID string, opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelDebug, taskID, opt, msg, args...)
}

// TaskInfo 任务维度 Info
func TaskInfo(taskID string, opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelInfo, taskID, opt, msg, args...)
}

// TaskWarn 任务维度 Warn
func TaskWarn(taskID string, opt LogOption, msg string, args ...interface{}) {
	_ = gLog.submit(LevelWarn, taskID, opt, msg, args...)
}

// TaskError 任务维度 Error
func TaskError(taskID string, opt LogOption, msg string, args ...interface{}) error {
	return gLog.submit(LevelError, taskID, opt, msg, args...)
}

// FlushLogs 等待异步队列里的日志全部落盘（日志收集在读文件快照前必须先调用，见控制器同名函数）
func FlushLogs() {
	done := make(chan struct{})
	select {
	case gLog.queue <- logEntry{level: flushSentinel, flush: done}:
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	default:
		// 队列已满：直接返回，不阻塞调用方
	}
}

// ResetTaskLog 登记新一轮批次并清空该任务的任务日志（新一次扫描开始时调用）。
//
// scanBatch 是控制器本轮下发的批次号：**必须先登记再投递清空哨兵**——
// ownerLoop 处理哨兵时按"当前登记的批次"解析文件路径，顺序反了会清错文件。
// 清空动作交给 owner goroutine 串行执行，避免与正在排队的写入竞争
// （本函数等到处理完成才返回）。
//
// 为什么需要：任务日志**只保留最新一次扫描**（用户明确）—— 同一任务再次扫描时，
// 上一次的内容混在里面会误导排查。按批次分文件后，语义细化为
// "只保留最新一次执行的那一个批次文件"，旧批次文件一并清理。
func ResetTaskLog(taskID, scanBatch string) {
	if taskID == "" || gLog.queue == nil {
		return
	}
	registerTaskBatch(taskID, scanBatch)
	done := make(chan struct{})
	select {
	case gLog.queue <- logEntry{level: resetSentinel, taskID: taskID, flush: done}:
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	default:
		// 队列已满：不阻塞调用方（本次清空失败，下次扫描仍会尝试）
	}
}

// CloseTaskLog 任务结束后主动释放文件句柄（可选）。
// 不调用也安全，ShutdownLog 会统一关闭全部句柄。
func CloseTaskLog(taskID string) {
	gLog.queue <- logEntry{level: closeSentinel, taskID: taskID}
}

// ─────────────────────────────────────────────
// 8. 核心：submit + writerLoop
// ─────────────────────────────────────────────

// MsgAlert 给gui节点发送alert消息提示框
//
//	TargetUUID 目标节点
//
// typeMsg 消息类型 0=info 1=error 2=warning 3=success
//
// duration 弹窗显示时间,默认为5秒
//
// title 弹窗提示标题,如果不从LangKey获取,可将要提示的
//
// # LangKey 默认语言包Key,填写空则直接提示msg的消息
//
// msg 提示的消息
//
// msg 提示的消息
func MsgAlert(TargetUUID string, typeMsg int, duration int, title string, LangKey string, msg string, args ...interface{}) string {
	// 决定最终显示文本：有 LangKey 则走语言包，否则直接格式化 msg
	var text string
	if duration < 0 {
		duration = 5000
	}

	if LangKey != "" {
		text = fmt.Sprintf(LangStr(LangKey, LangKey), args...)
	} else {
		text = fmt.Sprintf(msg, args...)
	}

	if typeMsg == 0 || typeMsg == 3 {
		LogInfo(LogOption{TargetUUID: TargetUUID, LangKey: LangKey}, msg, args...)
	}
	if typeMsg == 1 {
		_ = LogError(LogOption{TargetUUID: TargetUUID, LangKey: LangKey}, msg, args...)
	}

	if typeMsg == 2 {
		LogWarn(LogOption{TargetUUID: TargetUUID, LangKey: LangKey}, msg, args...)
	}

	var alert MsgAlertType
	alert.Msg = text
	alert.Duration = duration
	alert.TypeMsg = typeMsg
	alert.Title = "title"

	if TargetUUID != "" {
		_ = Call.SendTcpDataJson(nil, "relayData", "MsgAlert", TargetUUID, "", "MsgAlert", alert)
	}

	return text
}

// submit 在调用方 goroutine 完成格式化，再投入异步队列。
// 格式化放在调用方：writerLoop 是串行的，把重活留在那里会降低吞吐。
func (l *loggerInst) submit(level Level, taskID string, opt LogOption, msg string, args ...interface{}) error {

	finalMsg := resolveMsg(opt, msg, args...)
	finalMsg = "[Node-" + GConf.UUID + "] " + finalMsg

	target := opt.TargetUUID
	if target == "" {
		target = "gui"
	}

	entry := logEntry{
		level:  level,
		taskID: taskID,
		target: target,
		msg:    finalMsg,
		ts:     time.Now(),
	}

	fmt.Printf("[%s] %s\n", level.tag(), finalMsg)

	if Level(l.minLevel.Load()) > level {
		return fmt.Errorf("%s", finalMsg)
	}

	// 非阻塞投递；队列满时退化为同步控制台打印，绝不阻塞扫描协程
	select {
	case l.queue <- entry:
	default:
		fmt.Printf("[LOG QUEUE FULL] [%s] %s\n", level.tag(), finalMsg)
	}

	return fmt.Errorf("%s", finalMsg)
}

// writerLoop 唯一 IO goroutine，所有文件操作集中于此
func (l *loggerInst) writerLoop() {
	defer func() {
		if l.sysFile != nil {
			_ = l.sysFile.Close()
		}
		for _, f := range l.taskPool {
			_ = f.Close()
		}
		close(l.done)
	}()

	for entry := range l.queue {
		// 冲刷哨兵：队列里它之前的记录都已写盘，通知等待方
		if entry.level == flushSentinel {
			if entry.flush != nil {
				close(entry.flush)
			}
			continue
		}

		// 重置任务文件：关闭句柄 → 建目录 → 清空**当前批次**文件 → 清理旧批次/旧布局残留
		// （任务日志**只保留最新一次执行**，见 ResetTaskLog）
		if entry.level == resetSentinel {
			if f, ok := l.taskPool[entry.taskID]; ok {
				_ = f.Close()
				delete(l.taskPool, entry.taskID)
			}
			cur := TaskLogPath(entry.taskID)
			_ = os.MkdirAll(filepath.Dir(cur), 0755)
			if err := os.Truncate(cur, 0); err != nil && !os.IsNotExist(err) {
				fmt.Printf("[LOGGER] 清空任务日志失败 taskID=%s: %v\n", entry.taskID, err)
			}
			cleanupTaskLogFiles(entry.taskID)
			if entry.flush != nil {
				close(entry.flush)
			}
			continue
		}

		// 关闭任务文件信号
		if entry.level == closeSentinel {
			if f, ok := l.taskPool[entry.taskID]; ok {
				_ = f.Close()
				delete(l.taskPool, entry.taskID)
			}
			continue
		}

		line := fmt.Sprintf("[%s] [%s] %s\n",
			entry.ts.Format("2006-01-02 15:04:05.000"),
			entry.level.tag(),
			entry.msg,
		)

		// 写文件
		if entry.taskID == "" {
			l.writeSys(entry.ts, line)
		} else {
			l.writeTask(entry.taskID, line)
		}

		// 控制台（Debug 不打印）
		if entry.level >= LevelInfo {
			fmt.Print(line)
		}

		// GUI 推送
		l.pushGUI(entry)
	}
}

// writeSys 写系统日志，按天自动滚动文件
func (l *loggerInst) writeSys(now time.Time, line string) {
	date := now.Format("2006-01-02")
	if l.sysFile == nil || l.sysDate != date {
		if l.sysFile != nil {
			_ = l.sysFile.Close()
		}
		path := SysLogPath()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			fmt.Printf("[LOGGER] 打开系统日志失败: %v\n", err)
			return
		}
		l.sysFile = f
		l.sysDate = date
	}
	rawWrite(l.sysFile, line)
}

// writeTask 写任务日志，同一 taskID 的句柄在 pool 中复用
func (l *loggerInst) writeTask(taskID, line string) {
	f, ok := l.taskPool[taskID]
	if !ok {
		path := TaskLogPath(taskID)
		// 按任务分目录后目录不一定存在（2026-09-23 改）：打开前兜底建目录，
		// 失败按"打不开任务日志"降级（不阻断扫描）
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			fmt.Printf("[LOGGER] 创建任务日志目录失败 taskID=%s: %v\n", taskID, err)
			return
		}
		var err error
		f, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			fmt.Printf("[LOGGER] 打开任务日志失败 taskID=%s: %v\n", taskID, err)
			return
		}
		l.taskPool[taskID] = f
	}
	rawWrite(f, line)
}

// cleanupTaskLogFiles 清掉某任务**非当前批次**的日志文件与旧布局残留（owner goroutine 内调用）。
//
// 依据"任务日志只保留最新一次执行"（用户明确）：新一轮开始后旧批次文件既无价值又占空间；
// 控制器侧已留存每次上报的永久副本（log/NodeLog/Task/...），端上清理不丢数据。
// 旧布局残留 = 2026-09-23 之前落在 log/scan/scan-task-<任务号>.log 的那批文件
// （当时文件名未做安全化，这里用安全化后的任务号拼一遍，正常任务号两者一致）。
func cleanupTaskLogFiles(taskID string) {
	keep := filepath.Base(TaskLogPath(taskID))
	dir := taskLogDir(taskID)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") || e.Name() == keep {
				continue
			}
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(filepath.Join(GetDIr()+"log", "scan",
		fmt.Sprintf("%s-task-%s.log", ComponentTag, sanitizeTaskID(taskID))))
}

// pushGUI 按等级分通道推送
//
//	Error / Fatal → 提示条高亮（Important 通道）
//	Info  / Warn  → 普通消息区（Msg2 通道）
//	Debug         → 默认不推送；**开发者模式**下推送（MsgDebug 通道，2026-10-09）
func (l *loggerInst) pushGUI(entry logEntry) {
	if Call.SendTcpDataJson == nil {
		return
	}
	// 开发者模式：Debug 级实时推送 GUI「日志 > 日志信息」。
	//
	// 走 MsgDebug 而**不是** Msg2/Msg1：后者会让 GUI 把它写进底部状态栏，而 debug 日志
	// 每秒可能几十条，刷起来会把真正重要的提示冲掉。MsgDebug 在 GUI 端只进日志面板。
	if entry.level == LevelDebug {
		if debugToGui.Load() {
			_ = Call.SendTcpDataJson(nil, "relayData", "MsgDebug", entry.target, "", "MsgDebug", entry.msg)
		}
		return
	}
	if entry.level < LevelInfo {
		return
	}
	if entry.level >= LevelError {
		_ = Call.SendTcpDataJson(nil, "relayData", "Important", entry.target, "", "Msg1", entry.msg)
	} else {
		_ = Call.SendTcpDataJson(nil, "relayData", "Msg2", entry.target, "", "Msg1", entry.msg)
	}
}

// ─────────────────────────────────────────────
// 9. 消息解析
// ─────────────────────────────────────────────

// resolveMsg 解析最终消息文本，处理多语言 + 格式化两个维度：
//
//	① LangKey 非空 → format = LangStr(LangKey, DefaultVal)
//	② LangKey 为空 → format = msg（直接打印）
//	③ format 含 '%' 且 args 非空 → fmt.Sprintf(format, args...)
//	④ format 不含 '%' 且 args 非空 → format + " " + fmt.Sprint(args...)
//	   （防止 args 里的 % 触发 Sprintf 报错）
func resolveMsg(opt LogOption, msg string, args ...interface{}) string {
	format := msg
	if opt.LangKey != "" {
		format = LangStr(opt.LangKey, opt.LangKey)
	}

	if len(args) == 0 {
		return "Func[" + opt.LangKey + "]-" + format
	}

	if strings.ContainsRune(format, '%') {
		return "Func[" + opt.LangKey + "]-" + fmt.Sprintf(format, args...)
	}

	return "Func[" + opt.LangKey + "]-" + format + " " + fmt.Sprint(args...)
}

// ─────────────────────────────────────────────
// 10. 工具
// ─────────────────────────────────────────────

func rawWrite(f *os.File, line string) {
	if f == nil {
		return
	}
	if _, err := f.WriteString(line); err != nil {
		fmt.Printf("[LOGGER] 写入失败: %v\n", err)
	}
}

// ── 任务日志目录清单与空闲对账（2026-11-12）──────────────────────────────
//
// 背景（用户报障）：任务在 GUI 彻底删除后，扫描节点 `log/task/<TaskIde>` 的磁盘副本
// 仍会累积（控制器删除广播只能到达**在线**节点；离线节点永久错过）。
// 兜底语义（与 passiveCleaner 同款思路，本端定时自扫）：
//  1. 本端每天空闲窗口（01:00 起）把 `log/task/` 下的任务目录清单上报控制器；
//  2. 控制器按**数据库真值**判定「任务已不存在」的 TaskIde，回包清单一并下发；
//  3. 本端按回包删除对应目录（不存在=幂等跳过）。
// 删除是安全的：控制器侧每次上报的永久副本（log/NodeLog/Task/…）与任务同批清理，
// 端上日志本就是"上报后可清"的中间产物。

// TaskLogDirNames 列出本端 `log/task/` 下的一级任务目录名（仅目录，升序）。
func TaskLogDirNames() []string {
	root := filepath.Join(GetDIr(), "log", "task")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		// 只认"看起来像任务标识"的目录名（sanitizeTaskID 归一后的形态，长度受限），
		// 防把用户手放的无关目录上报/误删
		if len(name) < 4 || len(name) > 128 {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
