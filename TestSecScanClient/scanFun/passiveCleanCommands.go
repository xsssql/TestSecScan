package scanFun

// passiveCleanCommands.go —— 被动流量清理相关的控制器指令处理（2026-10-09）
//
// 两条指令（与 TestSecController/common/PassiveTrafficClean.go 的常量逐字一致）：
//
//	SetPassiveDays       控制器 → 扫描节点：同步"被动流量最大保存天数"
//	CleanPassiveTraffic  控制器 → 扫描节点/AiAgent：清掉指定任务的被动流量缓存
//	                     （TaskIde 为空 = 按超期自清）
//
// 载荷统一是 {CommandA, Data:{...}} 二层包裹（与其它节点指令同款）。

import (
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// SetPassiveDaysCommand 应用控制器下发的保留天数。
//
// 为什么节点要跟着控制器这份值（而不是自己读 config）：控制器是按这个天数清它自己的数据的，
// 两边口径必须一致 —— 否则会出现"控制器 1 天就清了、节点还留着 7 天"（或反过来节点先清，
// 控制器还没扫完）这种看起来像"数据随机丢失"的现象。
func SetPassiveDaysCommand(tcpData conf.TcpDataType) {
	days := T.ToInt64(T.JsonGetByPathStr(tcpData.Data, "Data.Days"))
	conf.SetPassiveDays(days)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.PassiveClean-03"}, "", days)
}

// CleanPassiveTrafficCommand 处理控制器的清理指令。
//
//	TaskIde 非空 → 精确清该任务（超期清理的逐个通知 / 一次性任务扫描完成）
//	TaskIde 为空 → 按本端超期自清（控制器不便枚举时的兜底）
func CleanPassiveTrafficCommand(tcpData conf.TcpDataType) {
	taskIde := T.JsonGetByPathStr(tcpData.Data, "Data.TaskIde")
	reason := T.JsonGetByPathStr(tcpData.Data, "Data.Reason")

	if taskIde == "" {
		// 按超期自清：复用与定时器同一条路径（避免两套判定口径）
		expired := SweepPassiveTrafficOnce(time.Now())
		conf.LogDebug(conf.LogOption{LangKey: "scan.PassiveClean-04"}, "", reason, len(expired))
		return
	}

	DropPassiveTrafficByTaskIde(taskIde)
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.PassiveClean-05"}, "", taskIde, reason)
}
