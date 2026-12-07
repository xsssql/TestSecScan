package confType

// EnsurePassiveTrafficLocked 返回任务对应的被动流量表项，必要时初始化全局 map 与该表项。
//
// 调用方必须持有 L（sync.Mutex）；本函数不自行加锁（sync.Mutex 不可重入）。
//
// 为什么需要它：所有 MITM 回调（HTTP 的 Response/RequestError/HTTPConnectError、
// WebSocket、SSE）都会往 `GConf.PassiveTraffic[TaskIde].AllXxxCap` 追加数据。
// 此前只有 newWebTaskStartListen 的 MitmStart 流程会初始化这张 map；一旦走了别的
// 启动路径（例如直接调 InitMITMProxy）或运行期 map 被重置，回调就会 panic
// `assignment to entry in nil map`。panic 被 recoverPanic 吞掉后，响应不再写回浏览器，
// 用户侧表现为请求一直挂起（2026-11-02 实测复现）。
func EnsurePassiveTrafficLocked(taskIde string) CapMap {
	if GConf.PassiveTraffic == nil {
		GConf.PassiveTraffic = make(map[string]CapMap)
	}
	capMap := GConf.PassiveTraffic[taskIde]
	GConf.PassiveTraffic[taskIde] = capMap
	return capMap
}
