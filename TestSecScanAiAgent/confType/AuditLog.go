package confType

// AuditLog.go —— AiAgent 审计日志（2026-09-22 新增，与控制器 common/AuditLog.go 同构）
//
// ============================================================================
// 与系统日志的区别
// ============================================================================
// 系统日志回答"程序发生了什么"（技术视角，量大）；审计日志回答"**谁**在什么时候对**什么**
// 做了**什么**、结果如何"（合规/取证视角，量小、必须可读）。混在一起会让审计记录被系统噪声
// 淹没、也无法单独留存，故独立成文件：
//
//	log/aiagent-audit-<日期>.log
//
// 命名沿用 3.254 的组件标识约定；与系统日志同目录、同收集链路（见 CLAUDE.md 3.258）。
//
// ============================================================================
// 为什么"一行一个 JSON"
// ============================================================================
// 现在以**文件**形式呈现（与系统日志一起收集/下载）；将来若要做"按操作人/动作检索"的专用
// 面板，只需解析这些行入库，**写入侧一行都不用改**。
//
// 写入策略：审计事件量小（一次人工/一次任务一条），走**同步直写 + 互斥锁**——
// 审计记录不允许像系统日志那样"队列满就丢"。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 审计动作（跨端统一取值，便于将来入库检索）
const (
	AuditActionLogin        = "login"
	AuditActionLogout       = "logout"
	AuditActionConfigChange = "config_change"
	AuditActionTaskCreate   = "task_create"
	AuditActionTaskStart    = "task_start"
	AuditActionTaskStop     = "task_stop"
	AuditActionTaskDelete   = "task_delete"
	AuditActionPocChange    = "poc_change"
	AuditActionNodeChange   = "node_change"
	AuditActionKeyChange    = "key_change"
	AuditActionPluginChange = "plugin_change"
	AuditActionLogDownload  = "log_download"
	AuditActionOther        = "other"
)

// 审计结果
const (
	AuditResultOK      = "ok"
	AuditResultFail    = "fail"
	AuditResultDenied  = "denied"
	AuditResultSkipped = "skipped"
)

// AuditEvent 一条审计事件（一行 JSON；字段名与磁盘格式绑定，改名即改格式）
type AuditEvent struct {
	Time   string `json:"Time"`
	End    string `json:"End"`
	Actor  string `json:"Actor"`
	Action string `json:"Action"`
	Target string `json:"Target,omitempty"`
	Result string `json:"Result"`
	IP     string `json:"IP,omitempty"`
	Detail string `json:"Detail,omitempty"`
}

var (
	auditMu   sync.Mutex
	auditFile *os.File
	auditDate string
)

// AuditLogPath 某天的审计日志完整路径（收集侧枚举复用）
func AuditLogPath(date string) string {
	return filepath.Join(GetDIr()+"log", fmt.Sprintf("%s-audit-%s.log", ComponentTag, date))
}

func openAuditLog(date string) *os.File {
	if auditFile != nil && auditDate == date {
		return auditFile
	}
	if auditFile != nil {
		_ = auditFile.Close()
		auditFile = nil
	}
	if err := os.MkdirAll(GetDIr()+"log", 0755); err != nil {
		fmt.Printf("[audit] mkdir failed: %v\n", err)
		return nil
	}
	f, err := os.OpenFile(AuditLogPath(date), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("[audit] open failed: %v\n", err)
		return nil
	}
	auditFile, auditDate = f, date
	return f
}

// Audit 写一条审计事件（同步直写，不丢）。
//
//	Audit(AuditEvent{Actor: agentUUID, Action: AuditActionTaskStart, Target: taskIde, Result: AuditResultOK})
func Audit(ev AuditEvent) {
	if ev.Time == "" {
		ev.Time = time.Now().Format("2006-01-02 15:04:05.000")
	}
	if ev.End == "" {
		ev.End = ComponentTag
	}
	if ev.Result == "" {
		ev.Result = AuditResultOK
	}
	if ev.Action == "" {
		ev.Action = AuditActionOther
	}
	if ev.Actor == "" {
		ev.Actor = "unknown"
	}
	ev.Detail = strings.ReplaceAll(strings.ReplaceAll(ev.Detail, "\r", " "), "\n", " ")

	line, err := json.Marshal(ev)
	if err != nil {
		fmt.Printf("[audit] marshal failed: %v\n", err)
		return
	}

	auditMu.Lock()
	defer auditMu.Unlock()
	f := openAuditLog(time.Now().Format("2006-01-02"))
	if f == nil {
		return
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		fmt.Printf("[audit] write failed: %v\n", err)
	}
}

// FlushAuditLog 关闭审计文件句柄（供"日志快照"先落盘再读；进程退出时也调用）
func FlushAuditLog() {
	auditMu.Lock()
	defer auditMu.Unlock()
	if auditFile != nil {
		_ = auditFile.Sync()
		_ = auditFile.Close()
		auditFile = nil
		auditDate = ""
	}
}
