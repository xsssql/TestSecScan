package confType

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// ============================================================================
// 详细日志开关（2026-09-12 新增）
// ============================================================================
// AiAgent 运行过程此前只有零星 fmt.Println，用户无法判断它在做什么
// （收到的指令、拉取任务、LLM 调用、工具执行、浏览器启动都无日志）。
// 统一经 AiLogf/AiLogKeyf，按 GConf.AiConfig.Log.Level 控制：
//   - ""/"verbose"（默认）：打印全部详细日志（收指令/拉取/LLM/工具/浏览器/步骤）；
//   - "quiet"/"key"：只打印任务开始/结束/失败等关键日志。
//
// 默认详细：Log.Level 为空即视为 verbose，避免控制器整份配置未带 log 字段时静默降级。
// 可用环境变量 AIAGENT_VERBOSE=0/1 临时覆盖（现场排查无需改配置）。
// ============================================================================

var (
	aiLogMu      sync.Mutex
	aiLogVerbose = true // 默认详细；启动时经 ApplyLogConfig 按配置/环境变量刷新
)

// aiDebugToGui 开发者模式开关（2026-10-09）：为 true 时 Debug 级日志**实时推送** GUI
// 「日志 > 日志信息」。与扫描节点同款语义：只控制"推不推 GUI"，不改变落文件级别。
var aiDebugToGui atomic.Bool

// SetDebugToGui 设置 Debug 级日志是否实时推送 GUI（由控制器 SetLogLevel 指令驱动）。
func SetDebugToGui(on bool) { aiDebugToGui.Store(on) }

// DebugToGuiEnabled 当前是否实时推送 Debug 级日志到 GUI。
func DebugToGuiEnabled() bool { return aiDebugToGui.Load() }

// SetVerbose 强制设置详细/精简模式（开发者模式打开时由 SetLogLevel 调用；
// 注意它会被下一次 ApplyLogConfig 按配置覆盖，这是有意的——配置才是持久事实）。
func SetVerbose(on bool) {
	aiLogMu.Lock()
	aiLogVerbose = on
	aiLogMu.Unlock()
}

// sendDebugToGui 把一条**已最终化**的调试文本交给控制器，由控制器转投 GUI 日志面板。
//
// 为什么绕控制器：AiAgent 在 v2 通道白名单里只能发 `aiagent` 通道，没有直接给 GUI 推帧的能力
// （见 TestSecController/dispatch/AiDebugLogPush）。
func sendDebugToGui(text string) {
	if Call.SendTcpDataJson == nil || text == "" {
		return
	}
	_ = Call.SendTcpDataJson(nil, AiChannel, AiCmdDebugLog, "gui", "", AiCmdDebugLog, text)
}

// aiLogLevelIsQuiet 判断配置的日志级别是否为精简
func aiLogLevelIsQuiet(level string) bool {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "quiet", "key", "error", "silent", "off":
		return true
	}
	return false
}

// ApplyLogConfig 依据当前配置（及环境变量覆盖）刷新日志开关；配置更新时调用。
// 级别来源优先级：环境变量 AIAGENT_VERBOSE > AiConfig.Log.Level（控制器下发）> 本地 yaml ai.LogLevel > 默认详细。
func ApplyLogConfig() {
	level := GConf.AiConfig.Log.Level
	if strings.TrimSpace(level) == "" {
		level = GetYaml("ai.LogLevel", "")
	}
	verbose := !aiLogLevelIsQuiet(level)
	if v, ok := EnvVerboseOverride(); ok {
		verbose = v
	}
	aiLogMu.Lock()
	aiLogVerbose = verbose
	aiLogMu.Unlock()
}

// AiLogf 详细日志（受开关控制）——收指令/拉取/LLM/工具/浏览器等过程日志。
//
// 2026-09-15 起与文件日志联动（见 ailogfile.go）：
//   - 详细模式：写控制台（分流器会同步落**系统日志**）；
//   - 精简模式：控制台安静，但**系统日志仍记录完整细节** —— 否则"为了排查把详细度调低后
//     文件里也没有细节"，这恰恰是新增文件日志要解决的问题本身。
//
// 2026-09-18 起为兼容旧调用点保留；新代码请用 `LogDebug/LogInfo/LogWarn/LogError` + LangKey。
func AiLogf(format string, args ...any) {
	emitLog(LevelDebug, LogOption{}, "", format, args...)
}

// AiLogKeyf 关键日志（始终打印）——任务开始/结束/失败/退出等必须可见的节点。
// 控制台照旧；分流器会同步落到系统日志，这里不重复写文件。
//
// 2026-09-18 起为兼容旧调用点保留；新代码请用 `LogInfo/LogWarn/LogError` + LangKey。
func AiLogKeyf(format string, args ...any) {
	emitLog(LevelInfo, LogOption{}, "", format, args...)
}

// ============================================================================
// 语言键感知的日志入口（2026-09-18 新增，形态对齐扫描节点 confType/Log.go）
// ============================================================================
//
// 为什么要这层：AiAgent 的日志文案此前是**内联中文字面量**，切英文界面时日志仍是中文，
// 且文案散落在 ~20 个文件里无法统一维护。现改为"调用点只给 LangKey"，
// 文案统一放 `AiConfig/<code>-ai.json`（中文默认值登记在 SetDefaultLang.go）。
//
// 路由（保持 AiAgent 既有的**系统日志 / 任务日志**两级结构，见 ailogfile.go）：
//   - 系统日志：由 stdout 分流器 tee 采集（"控制台能看到什么，文件里就有什么"）；
//   - 任务日志（扫描日志）：`LogOption.TaskIde` 非空时**额外**写 log/task-<TaskIde>.log。
//
// 级别语义（与扫描节点一致）：
//   - `LogDebug`：过程细节。详细模式上控制台；精简模式**只落系统日志**（排查时仍查得到）；
//   - `LogInfo/Warn/Error/Fatal`：关键节点，始终上控制台（并随 tee 落系统日志）。

// LogLevel 日志级别
type LogLevel int32

const (
	LevelDebug LogLevel = iota
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

// tag 级别标签（写在行内，便于 grep 与日志平台分级）
func (l LogLevel) tag() string {
	switch l {
	case LevelDebug:
		return "[DEBUG]"
	case LevelInfo:
		return "[INFO]"
	case LevelWarn:
		return "[WARN]"
	case LevelError:
		return "[ERROR]"
	case LevelFatal:
		return "[FATAL]"
	default:
		return "[INFO]"
	}
}

// LogOption 日志选项。
// LangKey 非空 → 经 LangStr 取文案（缺键回落键本身，见 resolveLogText）；
// LangKey 为空 → msg 即格式串（兼容旧写法）。
type LogOption struct {
	LangKey    string // 语言键，如 "ai.ToolCall-01"
	TaskIde    string // 任务号；非空 → 同时落任务日志（扫描日志）
	TargetUUID string // 目标 UUID（预留，与扫描节点 LogOption 对齐）
}

// LogDebug 过程细节日志（收指令/拉取/LLM/工具/浏览器等）。
func LogDebug(opt LogOption, msg string, args ...any) {
	emitLog(LevelDebug, opt, opt.TaskIde, msg, args...)
}

// LogInfo 关键节点日志（任务开始/结束等）。
func LogInfo(opt LogOption, msg string, args ...any) {
	emitLog(LevelInfo, opt, opt.TaskIde, msg, args...)
}

// LogWarn 警告日志。
func LogWarn(opt LogOption, msg string, args ...any) {
	emitLog(LevelWarn, opt, opt.TaskIde, msg, args...)
}

// LogError 错误日志（返回 error 便于 `return LogError(...)` 链式使用，与扫描节点一致）。
func LogError(opt LogOption, msg string, args ...any) error {
	emitLog(LevelError, opt, opt.TaskIde, msg, args...)
	return nil
}

// LogFatal 致命错误（仅打日志，不退出进程；退出由调用方决定）。
func LogFatal(opt LogOption, msg string, args ...any) {
	emitLog(LevelFatal, opt, opt.TaskIde, msg, args...)
}

// TaskDebug 任务级（扫描日志）过程细节。
func TaskDebug(taskIde string, opt LogOption, msg string, args ...any) {
	emitLog(LevelDebug, opt, taskIde, msg, args...)
}

// TaskInfo 任务级关键节点。
func TaskInfo(taskIde string, opt LogOption, msg string, args ...any) {
	emitLog(LevelInfo, opt, taskIde, msg, args...)
}

// TaskWarn 任务级警告。
func TaskWarn(taskIde string, opt LogOption, msg string, args ...any) {
	emitLog(LevelWarn, opt, taskIde, msg, args...)
}

// TaskError 任务级错误。
func TaskError(taskIde string, opt LogOption, msg string, args ...any) error {
	emitLog(LevelError, opt, taskIde, msg, args...)
	return nil
}

// resolveLogText 解析最终文案：LangKey 优先，其次 msg；**只格式化一次**。
//
// 缺键回落"键本身"是刻意与控制器/扫描节点保持一致的：键是稳定可 grep 的标识，
// 比空白行有用得多；且正常情况下所有键都由 `GetDefaultLang()` 登记，不会走到这条路径
// （`...CoversCodeKeys` 护栏会挡住"代码用了但没登记"的键）。
func resolveLogText(opt LogOption, msg string, args ...any) string {
	format := msg
	if opt.LangKey != "" {
		format = LangStr(opt.LangKey, opt.LangKey)
	}
	return formatOnce(format, args...)
}

// emitLog 唯一的日志落地实现：级别 → 控制台/系统日志 + 可选任务日志。
func emitLog(level LogLevel, opt LogOption, taskIde string, msg string, args ...any) {
	// 这里必须是 `args...`：漏掉 `...` 会把整个切片当成**单个**参数传下去，
	// 于是任何带格式动词的日志都会被打成 `[a b] ... %!s(MISSING)`
	//（2026-09-19 修复：新增外部工具日志时发现，此前所有多参数日志都受此影响）。
	text := level.tag() + " " + resolveLogText(opt, msg, args...)
	line := "[AiAgent] " + text + "\n"

	// 详细模式：上控制台（分流器同步落系统日志）；精简模式：LogDebug 只落系统日志
	if level == LevelDebug {
		if aiVerboseEnabled() {
			writeConsole(line)
		} else {
			sysLogText(line)
		}
	} else {
		writeConsole(line)
	}

	// 任务日志（扫描日志）：显式任务级调用才写，不做全量镜像
	// （同一任务可有多个并发会话，全量镜像会把其它任务输出混进来，见 ailogfile.go 注释）
	if taskIde != "" {
		taskLogText(taskIde, line)
	}

	// 开发者模式（2026-10-09）：Debug 级日志**实时推送** GUI「日志 > 日志信息」。
	// 推 text（不带换行）而不是 line：GUI 日志面板按行渲染，自带换行会多出一个空行。
	if level == LevelDebug && aiDebugToGui.Load() {
		sendDebugToGui(text)
	}
}

// SetLogLevel 应用控制器下发的日志级别（`SetLogLevel` 指令，2026-10-09 开发者模式）。
//
//	debug → 详细模式 + Debug 级日志实时推送 GUI
//	其它  → 关掉 GUI 推送（**不动详细度**：详细度归 AiConfig.Log.Level 管，那是配置的职责，
//	        在这里顺手改掉会让"用户配置"与"开关状态"两个来源互相打架）
func SetLogLevel(level string) {
	on := strings.ToLower(strings.TrimSpace(level)) == "debug"
	aiDebugToGui.Store(on)
	if on {
		SetVerbose(true)
	}
}

// aiVerboseEnabled 当前是否详细模式（供包内多个日志入口共用）
func aiVerboseEnabled() bool {
	aiLogMu.Lock()
	defer aiLogMu.Unlock()
	return aiLogVerbose
}

// writeConsole 写控制台。InitLogFiles 后 os.Stdout 已被分流器接管，
// 故这一行会同时出现在真实控制台与系统日志里，**无需**在这里重复写文件。
// 未 Init 时 os.Stdout 仍是原始句柄，行为与改造前完全一致。
func writeConsole(line string) {
	aiLogMu.Lock()
	defer aiLogMu.Unlock()
	fmt.Print(line)
}

// formatOnce 对**最终格式串**做一次格式化。
// 约定：返回值即"已最终化文本"，下游（文件/事件推送）不得再当格式串使用。
func formatOnce(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// AiLogEnabled 当前是否详细日志（供调用方在拼接昂贵字符串前短路）。
func AiLogEnabled() bool {
	return aiVerboseEnabled()
}

// EnvVerboseOverride 允许用环境变量强制打开/关闭详细日志。
// AIAGENT_VERBOSE=0 关闭，非 0 打开；未设置返回 (false,false) 表示不覆盖。
func EnvVerboseOverride() (bool, bool) {
	v, ok := os.LookupEnv("AIAGENT_VERBOSE")
	if !ok {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "false", "off", "no":
		return false, true
	default:
		return true, true
	}
}
