package aiAgent

// session_log.go —— 会话级日志（写入 log/aiagent-task-<TaskID>.log，2026-09-15 新增）
//
// 分工（与 confType/ailogfile.go 的设计一致）：
//   - **系统日志** log/system/aiagent-system-<日期>.log：进程全部输出（含控制台镜像），全局视角；
//   - **任务日志** log/aiagent-task-<TaskID>.log：只收**显式任务级**调用，即本文件这几个入口，
//     用于"只看某一个任务发生了什么"。
//
// 为什么不做成"按任务过滤全量输出"：同一任务可有多个并发会话（漏洞级会话共享 TaskIde），
// 靠 sessionId→taskIde 反查再过滤输出，既依赖行内文本格式（脆弱），也会把其它任务的并发输出混进来。
// 显式调用更可靠，也让"哪些日志属于任务"这件事在代码里一眼可见。
//
// 使用约定：**会话上下文里新写日志请优先用 s.LogDebug / s.LogInfo / s.LogWarn / s.LogError**；
// 进程级/无会话的事件（注册、心跳、收指令、连接）继续用 conf.LogDebug / conf.LogInfo 走系统日志。

import (
	conf "github.com/AiAgent/confType"
)

// logOption 把 LangKey 补上会话的任务号 —— 任务号由 Session 负责，调用点不必重复写。
func (s *Session) logOption(opt conf.LogOption) conf.LogOption {
	if s != nil && opt.TaskIde == "" {
		opt.TaskIde = s.Task.TaskIde
	}
	return opt
}

// LogDebug 任务级过程细节（收指令/LLM 往返/工具调用/浏览器等），落任务日志。
func (s *Session) LogDebug(opt conf.LogOption, msg string, args ...any) {
	if s == nil {
		conf.LogDebug(opt, msg, args...)
		return
	}
	conf.LogDebug(s.logOption(opt), msg, args...)
}

// LogInfo 任务级关键节点（会话开始/结束/失败等），落任务日志。
func (s *Session) LogInfo(opt conf.LogOption, msg string, args ...any) {
	if s == nil {
		conf.LogInfo(opt, msg, args...)
		return
	}
	conf.LogInfo(s.logOption(opt), msg, args...)
}

// LogWarn 任务级警告。
func (s *Session) LogWarn(opt conf.LogOption, msg string, args ...any) {
	if s == nil {
		conf.LogWarn(opt, msg, args...)
		return
	}
	conf.LogWarn(s.logOption(opt), msg, args...)
}

// LogError 任务级错误。
func (s *Session) LogError(opt conf.LogOption, msg string, args ...any) error {
	if s == nil {
		return conf.LogError(opt, msg, args...)
	}
	return conf.LogError(s.logOption(opt), msg, args...)
}

// Logf 任务级详细日志（受详细度开关控制）。
// 2026-09-18 起为兼容旧调用点保留；新代码请用 LogDebug + LangKey。
func (s *Session) Logf(format string, args ...any) {
	if s == nil {
		conf.AiLogf(format, args...)
		return
	}
	conf.AiTaskLogf(s.Task.TaskIde, format, args...)
}

// LogKeyf 任务级关键日志：无论详细度开关如何都上控制台，并落任务日志。
// 2026-09-18 起为兼容旧调用点保留；新代码请用 LogInfo + LangKey。
func (s *Session) LogKeyf(format string, args ...any) {
	if s == nil {
		conf.AiLogKeyf(format, args...)
		return
	}
	conf.AiTaskLogKeyf(s.Task.TaskIde, format, args...)
}
