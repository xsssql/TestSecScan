package confType

// ============================================================================
// ailogfile.go —— AiAgent 文件日志（2026-09-15 新增，与控制器/扫描节点对齐）
// ============================================================================
// 背景：AiAgent 此前**没有任何文件日志**——`AiLogf`/`AiLogKeyf` 一律 `fmt.Printf` 到 stdout，
// 全工程仅有的落盘文件是自重启子进程的 `AiConfig/restart-child.log`（实测长期为 0 字节）。
// 后果：前台启动时日志只活在控制台窗口里（关窗即失）、服务方式启动则无人接收、
// 崩溃/重启后无法回溯（用户实测提问"日志写到哪儿去了、为什么根目录找不到"）。
//
// 目录布局（与另外两端同构）：
//   - 系统日志 → log/system/aiagent-system-YYYY-MM-DD.log  按天滚动
//   - 任务日志 → log/task/<TaskID>/aiagent-task-<TaskID>-<批次>.log（2026-09-23 改，见下）
//   （对比：扫描节点 log/system/scan-system-<日期>.log + log/task/<任务号>/scan-task-<任务号>-<批次>.log；
//     控制器   log/ctl-system-<日期>.log + log/ctl-scan-<节点UUID>.log）
//
// 任务日志落点（2026-09-23 按用户要求改）：旧布局是 log/aiagent-task-<TaskID>.log——
// 直接堆在 log/ 根下、且同任务多轮执行互相覆盖。用户明确要求
//   log/task/<任务UUID>/<端>-task-<任务id>-<批次>.log
// 即按任务建子目录、按批次分文件；批次号是控制器在一轮扫描开始时生成、随任务下发的
// ScanBatch（TaskRunBegin 时登记进本模块）。新一轮开始（ResetTaskLog）清理旧批次文件，
// "只保留最新一次执行"的语义不变。批次未登记时退化为不带批次后缀（仍在 task/ 子目录下）。
//
// 文件名一律带组件标识（2026-09-21）：控制器 / 扫描节点 / AiAgent 可能被部署在**同一个
// 运行目录**下。历史上 AiAgent 与扫描节点的系统日志都是 log/system/system-<日期>.log，
// 同目录时两个进程互相追加到同一个文件，崩溃兜底（fd 2 重定向）也指向同一文件 →
// 日志混杂且无法判断来源。现各自加前缀：ctl（控制器）/ scan（扫描节点）/ aiagent（本端）。
//
// 两处与"另外两端"的**有意的机制差异**（都是为了不重写 150 个调用点）：
//   1) 系统日志的**采集方式**：控制器/扫描节点靠调用方显式调 logger；AiAgent 有 150 处
//      直接 `fmt.Print*`（远多于 65 处日志函数调用），逐个改写风险大且会改变既有语义。
//      这里改为在启动时把 stdout/stderr 接到一个**管道分流器（tee）**上：
//      仍照原样写真实控制台，同时逐行落系统日志 —— 于是"控制台能看到什么，文件里就有什么"，
//      且零调用点改动。新代码仍建议用 AiLogf/AiTaskLogf（有任务隔离与详细度控制）。
//   2) 任务日志**只收显式任务级调用**（`AiTaskLogf`/`AiTaskLogKeyf` 与 Session 的同名方法），
//      不像系统日志那样把全量输出镜像进去——同一任务的多个会话并发时，全量镜像会让任务文件
//      混入其它任务的内容，反而失去"按任务隔离"的意义。
//
// 精简模式（`ai.LogLevel` 为 quiet/key 或 `AIAGENT_VERBOSE=0`）下的行为：
//   **控制台安静，但系统日志仍记录完整细节** —— 与扫描节点"Debug 级只写文件不上控制台"同一取向，
//   避免"为了排查把日志级别调低后，文件里也没有细节"这一常见困境。
//
// 并发模型（镜像扫描节点 confType/Log.go）：**唯一 owner goroutine 持有全部文件句柄**，
// 调用方只做格式化 + 投递 channel，不做文件锁竞争；每天换文件、任务文件 LRU 上限都在 owner 内完成。
// ============================================================================

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// logQueueSize 异步队列深度（与扫描节点默认一致）
	logQueueSize = 8192
	// maxOpenTaskFiles 同时打开的任务日志文件上限（超出按最久未用关闭）。
	// 同一任务可有多个并发会话（漏洞级会话共享 TaskIde），故**不能**在单个会话结束时关闭任务文件，
	// 否则会写坏同任务的其它会话；改用 LRU 上限兜底，防长跑进程耗尽句柄。
	maxOpenTaskFiles = 32
	// maxTeePending 分流器里"无换行"残留的最大字节数，超出即强制成行，防无换行长输出撑爆内存
	maxTeePending = 1 << 20
	// logDirName / logSystemSubDir 目录名（与另外两端保持同一命名习惯）
	logDirName        = "log"
	logSystemSubDir   = "system"
	logFileTimeLayout = "2006-01-02"
	// componentTag 本组件在共享运行目录里的唯一标识前缀（三端同目录部署时靠它区分同名文件）
	componentTag = "aiagent"
	// ComponentTag 导出别名：审计日志、日志收集（`<端>-<种类>-<日期>.log`）等包外代码要用
	ComponentTag = componentTag
)

// logEvent 投递给 owner goroutine 的一条日志事件
type logEvent struct {
	taskIde string // 空 = 系统日志；非空 = 任务日志
	text    string // **已完成格式化**的最终文本（禁止再当格式串使用，见控制器 3.90 教训）
	ts      time.Time
	flush   chan struct{} // 非空 = 冲刷哨兵（见 FlushLogFiles）
	// resetTask 非空 = 重置该任务的任务日志文件（关闭句柄 + 清空），
	// 用于"任务日志只保留最新一次扫描"（见 ResetTaskLog）
	resetTask string
}

type logFileInst struct {
	queue chan logEvent
	done  chan struct{} // ownerLoop 退出时关闭（供优雅关闭等待落盘）
	once  sync.Once

	// 以下字段仅 owner goroutine 访问，无需加锁
	sysFile   *os.File
	sysDate   string
	taskFiles map[string]*os.File
	taskOrder []string // LRU：最近使用的排在末尾
	dropped   uint64   // 队列满而丢弃的条数（写日志不得阻塞业务）
}

var (
	gLogFile = &logFileInst{}
	// logFileReady 文件日志是否已就绪（未 Init 时所有写入都是 no-op，便于单测直接构造）
	logFileReady atomic.Bool
	// teeInstalled 分流器是否已接管 stdout/stderr（幂等，防重复接管）
	teeInstalled atomic.Bool
	// realStdout/realStderr 接管前的真实控制台句柄（分流器回写用）
	realStdout *os.File
	realStderr *os.File
)

// logBaseDir 日志根目录（运行目录下的 log/）。
// 独立成变量便于单测改写为临时目录——否则测试会把日志写进包目录。
var logBaseDir = func() string { return GetDIr() + logDirName }

// stdStreamTeeEnabled 是否接管 stdout/stderr（默认接管）。
// 单测置 false：否则会替换**整个测试进程**的标准输出，污染 go test 的输出与其它用例。
var stdStreamTeeEnabled = true

// InitLogFiles 初始化文件日志：建目录、接管 stdout/stderr、启动 owner goroutine。
// 幂等；任何一步失败都只降级（不阻断启动）——日志不可用绝不能拖垮 AiAgent。
func InitLogFiles() {
	gLogFile.once.Do(func() {
		base := logBaseDir()
		if err := os.MkdirAll(filepath.Join(base, logSystemSubDir), 0755); err != nil {
			fmt.Println("[AiAgent] 警告: 日志目录创建失败，文件日志不可用:", err)
			return
		}
		gLogFile.queue = make(chan logEvent, logQueueSize)
		gLogFile.done = make(chan struct{})
		gLogFile.taskFiles = make(map[string]*os.File)
		gLogFile.taskOrder = nil
		logFileReady.Store(true)
		go gLogFile.ownerLoop()
		if stdStreamTeeEnabled {
			installStdStreamTee()
		}
	})
}

// ShutdownLogFiles 优雅关闭：排空队列、关闭全部文件句柄。退出前调用。
// 幂等（用 Swap 判定，避免重复 close channel）；最多等待 2s，不因日志收尾卡住进程退出。
func ShutdownLogFiles() {
	if !logFileReady.Swap(false) {
		return
	}
	if gLogFile.queue != nil {
		close(gLogFile.queue)
	}
	if gLogFile.done != nil {
		select {
		case <-gLogFile.done:
		case <-time.After(2 * time.Second):
		}
	}
}

// FlushLogFiles 等待异步队列里的日志全部落盘。
//
// 日志写入是异步的（投递队列由 owner goroutine 串行写），"文件里现在有什么"不等于"已经产生的
// 日志"；日志收集在读文件快照**之前**必须调用本函数，否则当天日志会少最后几行。
// 队列满时不阻塞（宁可少几行也不能卡住业务）；最多等 2 秒。
func FlushLogFiles() {
	if !logFileReady.Load() || gLogFile.queue == nil {
		return
	}
	done := make(chan struct{})
	select {
	case gLogFile.queue <- logEvent{flush: done, ts: time.Now()}:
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
// scanBatch 是控制器本轮下发的批次号：**必须先登记再投递清空事件**——
// ownerLoop 处理事件时按"当前登记的批次"解析文件路径，顺序反了会清错文件。
//
// 为什么需要：任务日志**只保留最新一次扫描**（用户明确）—— 同一任务再次执行时，
// 上一次的内容混在里面会误导排查。清空交给 owner goroutine 串行执行，避免与排队中的写入竞争。
func ResetTaskLog(taskIde, scanBatch string) {
	if taskIde == "" || !logFileReady.Load() || gLogFile.queue == nil {
		return
	}
	registerTaskBatch(taskIde, scanBatch)
	done := make(chan struct{})
	select {
	case gLogFile.queue <- logEvent{resetTask: taskIde, flush: done, ts: time.Now()}:
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	default:
		// 队列已满：不阻塞调用方（本次清空失败，下次任务仍会尝试）
	}
}

// resetLogFilesForTest 仅供包内单测：复位文件日志状态，使同一测试进程能以不同临时目录
// **重复初始化**（否则 sync.Once 会让第二次 Init 变成 no-op，测试互相污染）。
// 生产代码不调用。
func resetLogFilesForTest() {
	ShutdownLogFiles()
	gLogFile = &logFileInst{}
	teeInstalled.Store(false)
	realStdout, realStderr = nil, nil
}

// installStdStreamTee 把 stdout/stderr 接到管道分流器：
// 原样回写真实控制台（用户仍能看到实时输出），同时逐行投递给系统日志。
// 必须**先**把真实句柄存下来再替换，否则会自己写给自己的管道造成死循环。
func installStdStreamTee() {
	if teeInstalled.Swap(true) {
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		fmt.Println("[AiAgent] 警告: 日志分流管道创建失败，文件日志仅记录显式日志:", err)
		return
	}
	realStdout, realStderr = os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w

	go func() {
		defer r.Close()
		buf := make([]byte, 32*1024)
		pending := make([]byte, 0, 4096)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				pending = append(pending, buf[:n]...)
				// 按换行切分；最后一段不足一行则留在 pending 里等后续字节
				for {
					i := bytes.IndexByte(pending, '\n')
					if i < 0 {
						break
					}
					line := string(pending[:i+1])
					pending = pending[i+1:]
					writeRealConsole(line)
					gLogFile.enqueue(logEvent{text: line, ts: time.Now()})
				}
				// 无换行的超长输出（如单行巨大 JSON）强制成行，避免无限增长
				if len(pending) >= maxTeePending {
					line := string(pending)
					pending = pending[:0]
					writeRealConsole(line + "\n")
					gLogFile.enqueue(logEvent{text: line + "\n", ts: time.Now()})
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
}

// writeRealConsole 回写真实控制台（stdout/stderr 各写各的句柄会丢输出，这里统一走 stdout）
func writeRealConsole(s string) {
	if realStdout != nil {
		_, _ = realStdout.WriteString(s)
	}
}

// enqueue 投递事件（队列满则丢弃计数，绝不阻塞业务协程——写日志不能拖慢 AI 任务）
func (l *logFileInst) enqueue(ev logEvent) {
	if l.queue == nil {
		return
	}
	select {
	case l.queue <- ev:
	default:
		atomic.AddUint64(&l.dropped, 1)
	}
}

// ownerLoop 唯一的文件写入方：按天滚动系统日志、维护任务文件 LRU。
func (l *logFileInst) ownerLoop() {
	defer func() {
		if l.sysFile != nil {
			_ = l.sysFile.Close()
			l.sysFile = nil
		}
		for _, f := range l.taskFiles {
			_ = f.Close()
		}
		l.taskFiles = map[string]*os.File{}
	}()
	for ev := range l.queue {
		// 冲刷哨兵：队列里它之前的记录都已写盘，通知等待方
		if ev.flush != nil && ev.resetTask == "" {
			close(ev.flush)
			continue
		}
		// 重置任务日志：关闭句柄 → 建目录 → 清空**当前批次**文件 → 清理旧批次/旧布局残留
		// （任务日志**只保留最新一次扫描**，见 ResetTaskLog）
		if ev.resetTask != "" {
			if f, ok := l.taskFiles[ev.resetTask]; ok {
				_ = f.Close()
				delete(l.taskFiles, ev.resetTask)
			}
			cur := taskLogFilePath(ev.resetTask)
			_ = os.MkdirAll(filepath.Dir(cur), 0755)
			if err := os.Truncate(cur, 0); err != nil && !os.IsNotExist(err) {
				fmt.Printf("[AiAgent] 清空任务日志失败 taskIde=%s: %v\n", ev.resetTask, err)
			}
			cleanupAiTaskLogFiles(ev.resetTask)
			if ev.flush != nil {
				close(ev.flush)
			}
			continue
		}
		if ev.taskIde == "" {
			l.writeSystem(ev)
		} else {
			l.writeTask(ev)
		}
		if n := atomic.SwapUint64(&l.dropped, 0); n > 0 {
			// 丢日志必须可见（但只记在文件里，避免再触发一次拥塞）
			l.writeSystem(logEvent{text: fmt.Sprintf("[AiAgent] 警告: 日志队列拥塞，已丢弃 %d 行（磁盘过慢或日志量过大）\n", n), ts: time.Now()})
		}
	}
	if l.done != nil {
		close(l.done) // 通知 ShutdownLogFiles 已完成排空
	}
}

// sysLogFilePath 指定日期（2006-01-02）的系统日志完整路径。
// writeSystem 与 SystemLogPath **共用本函数**：两处各写一份文件名会漂移，而 SystemLogPath
// 还被崩溃兜底（CrashLog 的 fd 2 重定向）与自重启子进程复用——漂移会导致崩溃现场落到别的文件。
func sysLogFilePath(date string) string {
	return filepath.Join(logBaseDir(), logSystemSubDir,
		fmt.Sprintf("%s-system-%s.log", componentTag, date))
}

// writeSystem 写系统日志（按天滚动）
func (l *logFileInst) writeSystem(ev logEvent) {
	date := ev.ts.Format(logFileTimeLayout)
	if l.sysFile == nil || l.sysDate != date {
		if l.sysFile != nil {
			_ = l.sysFile.Close()
			l.sysFile = nil
		}
		path := sysLogFilePath(date)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return // 打不开就丢弃该行（不阻断、不递归报错）
		}
		l.sysFile, l.sysDate = f, date
	}
	_, _ = l.sysFile.WriteString(formatLogLine(ev))
}

// writeTask 写任务日志（按 TaskID 独立文件，LRU 上限）
func (l *logFileInst) writeTask(ev logEvent) {
	f := l.openTaskFile(ev.taskIde)
	if f == nil {
		return
	}
	_, _ = f.WriteString(formatLogLine(ev))
}

// taskLogFilePath 某个任务**当前批次**的日志完整路径（2026-09-23 改为按任务建目录、按批次分文件）。
//
// 布局：<log>/task/<安全化 TaskID>/<aiagent-task-<安全化 TaskID>-<安全化 批次>.log>
// 批次来自 TaskRunBegin 登记（控制器一轮扫描开始时生成并随任务下发的 ScanBatch）；
// 未登记时退化为不带批次后缀（兼容旧控制器/异常路径），但仍在 task/<TaskID>/ 下。
// 任务号做文件名安全化：来自控制器下发，仍按不可信处理以防路径穿越。
func taskLogFilePath(taskIde string) string {
	safe := sanitizeTaskIde(taskIde)
	name := fmt.Sprintf("%s-task-%s", componentTag, safe)
	if b := TaskBatchOf(taskIde); b != "" {
		name += "-" + sanitizeTaskIde(b)
	}
	return filepath.Join(taskLogDir(taskIde), name+".log")
}

// taskLogDir 某任务的日志目录：<log>/task/<安全化 TaskID>
func taskLogDir(taskIde string) string {
	return filepath.Join(logBaseDir(), "task", sanitizeTaskIde(taskIde))
}

// taskBatchCur 记录每个任务"当前批次"（TaskRunBegin → ResetTaskLog 写入）。
// 任务日志文件名按批次分文件，而写日志的 150 处调用点（AiTaskLogf 等）只传 taskIde，
// 批次必须在日志模块内部查表——不可能让每个调用点都带上批次号。
// 条目不删除：任务结束后 TaskLogPull/快照仍要按"最后一次执行的批次"找到文件；
// 每任务一条 string 的驻留可以忽略不计。
var taskBatchCur = struct {
	sync.Mutex
	m map[string]string
}{m: make(map[string]string)}

// TaskBatchOf 取某任务当前批次（未登记返回空串 → 文件名不带批次后缀）
func TaskBatchOf(taskIde string) string {
	taskBatchCur.Lock()
	defer taskBatchCur.Unlock()
	return taskBatchCur.m[taskIde]
}

// registerTaskBatch 登记/覆盖某任务的当前批次。必须在投递 reset 事件**之前**调用：
// ownerLoop 处理 reset 时按当前登记值解析路径，晚登记会清错文件。
func registerTaskBatch(taskIde, batch string) {
	taskBatchCur.Lock()
	taskBatchCur.m[taskIde] = batch
	taskBatchCur.Unlock()
}

// openTaskFile 取任务文件句柄（不存在则打开并按 LRU 淘汰）
func (l *logFileInst) openTaskFile(taskIde string) *os.File {
	if f, ok := l.taskFiles[taskIde]; ok {
		l.touchTask(taskIde)
		return f
	}
	path := taskLogFilePath(taskIde)
	// 按任务分目录后目录不一定存在（2026-09-23 改）：打开前兜底建目录，
	// 失败返回 nil（写日志降级丢弃，不阻断 AI 任务）
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil
	}
	l.taskFiles[taskIde] = f
	l.taskOrder = append(l.taskOrder, taskIde)
	for len(l.taskOrder) > maxOpenTaskFiles {
		old := l.taskOrder[0]
		l.taskOrder = l.taskOrder[1:]
		if of, ok := l.taskFiles[old]; ok {
			_ = of.Close()
			delete(l.taskFiles, old)
		}
	}
	return f
}

// cleanupAiTaskLogFiles 清掉某任务**非当前批次**的日志文件与旧布局残留（owner goroutine 内调用）。
//
// 依据"任务日志只保留最新一次执行"（用户明确）：新一轮开始后旧批次文件既无价值又占空间；
// 控制器侧已留存每次上报的永久副本（log/NodeLog/Task/...），端上清理不丢数据。
// 旧布局残留 = 2026-09-23 之前直接落在 log/aiagent-task-<任务号>.log 的那批文件。
func cleanupAiTaskLogFiles(taskIde string) {
	keep := filepath.Base(taskLogFilePath(taskIde))
	dir := taskLogDir(taskIde)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") || e.Name() == keep {
				continue
			}
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(filepath.Join(logBaseDir(),
		fmt.Sprintf("%s-task-%s.log", componentTag, sanitizeTaskIde(taskIde))))
}

// touchTask 把最近使用的任务移到队尾
func (l *logFileInst) touchTask(taskIde string) {
	for i, id := range l.taskOrder {
		if id == taskIde {
			l.taskOrder = append(l.taskOrder[:i], l.taskOrder[i+1:]...)
			break
		}
	}
	l.taskOrder = append(l.taskOrder, taskIde)
}

// formatLogLine 统一行格式：`[2006-01-02 15:04:05.000] <文本>`（文本已格式化，这里不再 Sprintf）
func formatLogLine(ev logEvent) string {
	text := ev.text
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return "[" + ev.ts.Format("2006-01-02 15:04:05.000") + "] " + text
}

// sanitizeTaskIde 任务号做文件名安全化：只保留字母/数字/`_`/`-`/`.`，其余替换为 `_`。
// 任务号来自控制器下发，虽非用户输入，仍按"不可信"处理以防路径穿越（`/`、`..`）。
func sanitizeTaskIde(taskIde string) string {
	var b strings.Builder
	b.Grow(len(taskIde))
	for _, r := range taskIde {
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

// ============================================================================
// 对外写入入口
// ============================================================================

// sysLogText 写系统日志（text 必须是**已完成格式化**的最终文本，禁止把格式化结果再当格式串）。
// 未 Init 时为 no-op，保证单测与早启动路径安全。
func sysLogText(text string) string {
	if !logFileReady.Load() {
		return text
	}
	gLogFile.enqueue(logEvent{text: text, ts: time.Now()})
	return text
}

// taskLogText 写任务日志（text 同样必须是已格式化文本）
func taskLogText(taskIde, text string) {
	if taskIde == "" {
		sysLogText(text) // 无任务号时退化为系统日志，避免丢内容
		return
	}
	if !logFileReady.Load() {
		return
	}
	gLogFile.enqueue(logEvent{taskIde: taskIde, text: text, ts: time.Now()})
}

// AiTaskLogf 任务级详细日志（受详细度开关控制）：写**任务日志**并照常上控制台。
// 与 AiLogf 的区别只在文件落点与"精简模式下仍写文件"——两者都会打控制台（若开关允许）。
func AiTaskLogf(taskIde, format string, args ...any) {
	line := formatOnce("[AiAgent] "+format+"\n", args...)
	if aiVerboseEnabled() {
		writeConsole(line)
	} else {
		taskLogText(taskIde, line) // 精简模式：控制台安静，但任务日志仍留档
		return
	}
	taskLogText(taskIde, line)
}

// AiTaskLogKeyf 任务级关键日志：无论详细度开关如何都写控制台，并落任务日志。
func AiTaskLogKeyf(taskIde, format string, args ...any) {
	line := formatOnce("[AiAgent] "+format+"\n", args...)
	writeConsole(line)
	taskLogText(taskIde, line)
}

// LogDir 返回日志根目录（供启动日志与排查提示展示）
func LogDir() string { return logBaseDir() }

// SystemLogPath 返回"当前应写入的系统日志文件"完整路径（供启动提示/自重启子进程重定向）
func SystemLogPath() string {
	return sysLogFilePath(time.Now().Format(logFileTimeLayout))
}

// CrashLogPath 返回"当天应写入的错误崩溃日志"完整路径（2026-09-25 新增，与系统日志同目录、
// 种类独立）。崩溃兜底（CrashLog.SetupCrashLog 的 fd 2 重定向）把 stderr 与 panic 堆栈写进
// 这里，与业务系统日志分离；文件名遵循日志收集契约 `<端>-crash-<日期>.log`（nodelog.KindCrash）。
func CrashLogPath() string {
	return filepath.Join(logBaseDir(), logSystemSubDir,
		fmt.Sprintf("%s-crash-%s.log", componentTag, time.Now().Format(logFileTimeLayout)))
}
