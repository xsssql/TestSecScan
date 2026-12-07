package scanFun

// AutoCrawlRun.go —— 自动化爬虫的"执行 + 上报 + 等回执"编排（2026-09-20）
//
// 拆成两个文件的原因：AutoCrawl.go 是**纯爬取引擎**（网络 IO + 解析 + 过滤，可单测），
// 本文件负责与控制器/全局状态打交道（上报、回执等待、本地流量表合并）。
//
// 时序：
//
//	QueueTaskInit（等被动流量数据包到位，拿到勾选 URL 的协议头/Cookie）
//	  └─ RunAutoCrawl           爬取（同源 + 限定扫描范围 + 丢弃写接口）
//	  └─ 上报 autoCrawlResult   把爬到的数据包整体回传控制器
//	  └─ 等 autoCrawlAck        控制器落盘 + 并入 HttpSelectedScanUrlRowIde 后回执
//	  └─ 合并本地流量表          爬到的包就地入本节点内存，本次扫描即可用
//	  └─ 继续 CheckTaskIdeHttpTrafficPack 补齐（幂等，通常无需补）

import (
	"encoding/json"
	"net"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

const (
	// autoCrawlAckWait 等待控制器回执的上限。控制器侧只做"过滤+落盘+写库"，
	// 正常情况下秒级返回；给足余量避免慢磁盘误判超时。
	autoCrawlAckWait = 90 * time.Second
)

var (
	autoCrawlAckLock sync.Mutex
	// autoCrawlAckWaiters 索引键为 TaskIde：同一节点同一时刻只会有一个任务在等爬虫回执
	autoCrawlAckWaiters = make(map[string]chan conf.AutoCrawlAck)
)

// registerAutoCrawlAckWaiter 注册回执等待通道（必须在发送上报**之前**调用）
func registerAutoCrawlAckWaiter(taskIde string) chan conf.AutoCrawlAck {
	ch := make(chan conf.AutoCrawlAck, 1)
	autoCrawlAckLock.Lock()
	autoCrawlAckWaiters[taskIde] = ch
	autoCrawlAckLock.Unlock()
	return ch
}

// unregisterAutoCrawlAckWaiter 注销等待通道（防泄漏：控制器不回执时不会永久留 map 条目）
func unregisterAutoCrawlAckWaiter(taskIde string) {
	autoCrawlAckLock.Lock()
	delete(autoCrawlAckWaiters, taskIde)
	autoCrawlAckLock.Unlock()
}

// AutoCrawlAck 收到控制器的自动化爬虫回执。
//
// 非阻塞投递：等待方可能已超时退出（通道被注销），此时直接丢弃即可，
// 绝不能在这里阻塞 —— 本函数跑在 TCP 工作线程里，阻塞会拖住后续所有指令。
func AutoCrawlAck(conn net.Conn, tcpData conf.TcpDataType) {
	var ack conf.AutoCrawlAck
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &ack); err != nil {
		//自动化爬虫回执解析json错误: %v
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AutoCrawlAck-01"}, "", err)
		return
	}

	autoCrawlAckLock.Lock()
	ch, ok := autoCrawlAckWaiters[ack.TaskIde]
	autoCrawlAckLock.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- ack:
	default: //已有回执在队列里，无需重复投递
	}
}

// RunAutoCrawlAndReport 执行一轮爬取并上报控制器，返回**控制器落库后的**完整选中列表。
//
// 返回值语义：
//   - 非空 → 调用方用它替换本地的 HttpSelectedScanUrlRowIde；
//   - nil   → 爬取失败/控制器未回执，调用方保持原有列表继续扫描（爬虫是增强，不阻塞任务）。
//
// 无论成败，爬到的数据包都会并入本节点内存流量表，保证"这次扫描就能用上"。
//
// 分批回传（2026-10-24，3.797）：取消总量上限后，几万页的产出无法装进单帧
// （控制器 60MB AntiDoS）。爬取过程中每满 autoCrawlMaxTotalBytes（24MB）就地
// 发一帧（Final=false，控制器只累计不回执），爬取结束后发末帧（Final=true，
// 控制器累计落库并回执一次）。回执等待必须在爬取**开始前**注册——批次帧是
// 爬取途中发出的。
func RunAutoCrawlAndReport(task *conf.NewWebScanTaskConfig) []string {
	if task == nil || task.TaskIde == "" {
		return nil
	}

	waiter := registerAutoCrawlAckWaiter(task.TaskIde)
	defer unregisterAutoCrawlAckWaiter(task.TaskIde)

	// 主机扫描发现端点的起点（2026-10-29）：随每帧上报，控制器据此放行这些来源的爬虫结果。
	// 只在 HostPortCrawl 打开时由注入阶段填充；普通爬虫不受影响。
	hostCrawlOrigins := append([]string{}, task.HostCrawlExtraSeeds...)

	batchIndex := 0
	batchFailed := false
	sink := func(flows []conf.HttpCapturedFlow) {
		//爬取途中先并入本节点内存流量表：即便控制器不回执，本次扫描也能用上
		mergeAutoCrawlFlowsToLocal(task.TaskIde, flows)
		batch := conf.AutoCrawlReport{TaskIde: task.TaskIde, Flows: flows,
			BatchIndex: batchIndex, Final: false, HostCrawlOrigins: hostCrawlOrigins}
		batchIndex++
		if err := conf.Call.SendTcpDataJson(nil, "scan", "autoCrawlResult", "", "", "autoCrawlResult", batch); err != nil {
			batchFailed = true
			//任务 %s 自动化爬虫批次 %d 上报控制器失败（数据包 %d 条）: %v
			_ = conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-06"}, "", task.TaskIde, batchIndex, len(flows), err)
			return
		}
		//任务 %s 自动化爬虫批次 %d 已上报（数据包 %d 条），继续爬取
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-07"},
			"", task.TaskIde, batchIndex, len(flows))
	}

	flows, visited, err := runAutoCrawl(task, sink)
	report := conf.AutoCrawlReport{TaskIde: task.TaskIde, Visited: visited, HostCrawlOrigins: hostCrawlOrigins}
	if err != nil {
		report.Failed = true
		report.Reason = err.Error()
		//任务 %s 自动化爬虫未产出结果，本次按原扫描目标继续: %v
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-01"}, "", task.TaskIde, err)
	}

	//末帧：剩余产出（或失败标记）+ Final=true，控制器收到才累计落库并回执
	report.Flows = flows
	report.BatchIndex = batchIndex
	report.Final = true
	mergeAutoCrawlFlowsToLocal(task.TaskIde, flows)

	if sendErr := conf.Call.SendTcpDataJson(nil, "scan", "autoCrawlResult", "", "", "autoCrawlResult", report); sendErr != nil {
		//任务 %s 自动化爬虫结果上报控制器失败: %v
		_ = conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-02"}, "", task.TaskIde, sendErr)
		return nil
	}

	//任务 %s 自动化爬虫结果已上报控制器（末帧数据包 %d 条，共 %d 帧），等待落库回执
	//（全程产出总数以 scan.AutoCrawl-02 完成日志为准——批次帧已在发送时逐条输出）
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-03"},
		"", task.TaskIde, len(flows), batchIndex+1)
	_ = batchFailed //批次失败只记日志：末帧仍会发送，控制器按收到的批次落库

	select {
	case ack := <-waiter:
		//任务 %s 自动化爬虫回执：控制器接收 %d 条，已标记完成爬取=%v，扫描目标 %d 个
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-04"},
			"", task.TaskIde, ack.Accepted, ack.Done, len(ack.HttpSelectedScanUrlRowIde))
		return ack.HttpSelectedScanUrlRowIde
	case <-time.After(autoCrawlAckWait):
		//任务 %s 等待自动化爬虫回执超时（%s），本次按原扫描目标继续
		_ = conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.AutoCrawlRun-05"}, "", task.TaskIde, autoCrawlAckWait)
		return nil
	}
}

// mergeAutoCrawlFlowsToLocal 把爬到的数据包并入本节点内存被动流量表。
//
// 与 AddHttpCapPack 的行为一致（SendSuss=true：无需再推给 GUI 重复显示），
// 标识符重复时跳过（同一任务重跑/重连不会重复入表）。
func mergeAutoCrawlFlowsToLocal(taskIde string, flows []conf.HttpCapturedFlow) {
	if taskIde == "" || len(flows) == 0 {
		return
	}
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	capMap := conf.GConf.PassiveTraffic[taskIde]
	exist := make(map[string]bool, len(capMap.AllHttpCap))
	for _, one := range capMap.AllHttpCap {
		if one != nil {
			exist[one.IdeTraffic] = true
		}
	}
	for i := range flows {
		if flows[i].IdeTraffic == "" || exist[flows[i].IdeTraffic] {
			continue
		}
		saved := flows[i]
		saved.SendSuss = true
		capMap.AllHttpCap = append(capMap.AllHttpCap, &saved)
		exist[saved.IdeTraffic] = true
	}
	conf.GConf.PassiveTraffic[taskIde] = capMap
	conf.L.Unlock()
}

// AutoCrawlTaskSummary 便于日志/测试读取的单行摘要
func AutoCrawlTaskSummary(task *conf.NewWebScanTaskConfig) string {
	if task == nil {
		return ""
	}
	return "autoCrawl enabled=" + T.ToStr(task.EnableAutoCrawl) +
		" run=" + T.ToStr(task.AutoCrawlRun) +
		" done=" + T.ToStr(task.AutoCrawlDone) +
		" depth=" + T.ToStr(task.AutoCrawlDepth)
}
