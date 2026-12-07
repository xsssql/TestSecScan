package scanFun

// TaskLogDirAudit.go —— 扫描节点侧任务日志目录空闲对账（2026-11-12）
//
// 与控制器 dispatch/TaskLogDirAudit.go 是**一对**（控制器的文件头写了完整背景）：
// 任务在 GUI 彻底删除后，本端 `log/task/<TaskIde>/` 的磁盘副本可能因"删除那一刻本节点
// 离线"而永久残留（现场 83 个目录 vs 5 个任务）。本端每天空闲窗口（01:00 起）把目录
// 清单上报，控制器按数据库真值回"该删哪些"，本端照做。
//
// 为什么本端要主动上报（而不是只等控制器广播）：广播只能到达在线节点；本端自扫才兜得住
// 离线错过的场景 —— 与 passiveCleaner.go 同一思路。

import (
	"encoding/json"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

const (
	// taskLogDirAuditInterval 对账间隔（每天一次即可；每小时检查是否到了 01:00 窗口）
	taskLogDirAuditTickInterval = time.Hour
	// taskLogDirAuditHour 每日对账窗口起点（本地时间整点，节点空闲时段）
	taskLogDirAuditHour = 1
)

// StartTaskLogDirAuditor 启动本端空闲对账（进程内只启动一次）：
// 启动后延迟 3 分钟先跑一轮（覆盖"启动即已过 01:00"的场景），此后每小时检查一次，
// 只在本地小时 == taskLogDirAuditHour 时真正上报（当天一次）。
func StartTaskLogDirAuditor() {
	go func() {
		time.Sleep(3 * time.Minute)
		ReportTaskLogDirsOnce()

		ticker := time.NewTicker(taskLogDirAuditTickInterval)
		defer ticker.Stop()
		var lastDay string
		for now := range ticker.C {
			if now.Hour() != taskLogDirAuditHour {
				continue
			}
			day := now.Format("2006-01-02")
			if lastDay == day {
				continue
			}
			lastDay = day
			ReportTaskLogDirsOnce()
		}
	}()
}

// ReportTaskLogDirsOnce 把本端 log/task 下的任务目录清单上报控制器（幂等、失败仅记日志）。
func ReportTaskLogDirsOnce() {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	dirs := conf.TaskLogDirNames()
	if len(dirs) == 0 {
		return // 没有残留就不打扰控制器
	}
	rep := map[string]any{"nodeUuid": conf.GConf.UUID, "dirs": dirs}
	if err := conf.Call.SendTcpDataJson(nil, "scan", "TaskLogDirReport", "", "", "TaskLogDirReport", rep); err != nil {
		conf.LogWarn(conf.LogOption{LangKey: "scan.TaskLogDirAudit-01"}, "", len(dirs), err)
		return
	}
	conf.LogInfo(conf.LogOption{LangKey: "scan.TaskLogDirAudit-02"}, "", len(dirs))
}

// HandleTaskLogDirAudit 处理控制器回包：按 remove 清单删除本端对应任务日志目录。
// 目录不存在=幂等跳过；单个失败不中断其余（记日志）。
func HandleTaskLogDirAudit(tcpData conf.TcpDataType) {
	var req struct {
		Remove []string `json:"remove"`
	}
	if err := json.Unmarshal(T.ToBytes(tcpData.JsonCommandAndData.Data), &req); err != nil {
		return
	}
	if len(req.Remove) == 0 {
		return
	}
	removed := 0
	for _, dir := range req.Remove {
		if err := conf.RemoveTaskLogDir(dir); err != nil {
			conf.LogError(conf.LogOption{LangKey: "scan.TaskLogDirAudit-03"}, "", dir, err)
			continue
		}
		removed++
	}
	conf.LogInfo(conf.LogOption{LangKey: "scan.TaskLogDirAudit-04"}, "", removed, len(req.Remove))
}
