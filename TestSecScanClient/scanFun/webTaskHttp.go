package scanFun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/linuxMacWin"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/TestSecTcpSec/nodelog"
	"github.com/TestSecTcpSec/scanfilter"
	"github.com/TestSecTcpSec/taskcharset"
	T "github.com/xsssql/tools/tools"
	"net"
	"strings"
	"time"
)

// WaitSaveBatchAddUrlFileStatus 等待控制器发送批量添加URL文件是否发送完成,发送完成返回true,发送未完成返回false,注意函数最大等待5分钟,但是如果提前传完则在传送完成后直接返回
// taskIde 任务唯一标识符
func WaitSaveBatchAddUrlFileStatus(taskIde string) bool {
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	conf.L.Unlock()

	//保存任务[%s] 等待批量添加URL文件数据传送完成
	conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.WaitSaveBatchAddUrlFileStatus-01"}, "", taskIde)

	isOk := false
	for i := 0; i < 300; i++ { //最大等待300秒
		time.Sleep(1 * time.Second) //每个数据包等待1秒
		conf.L.Lock()
		taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
		conf.L.Unlock()

		if taskCapPack.BaseInfo.IsBatchAddUrlFile == true { //控制器已经发完所有数据包
			isOk = true
			break
		}

	}
	conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.WaitSaveBatchAddUrlFileStatus-02"}, "", taskIde)

	addUrlFilePath := common.ValidateAndSanitizePath(conf.GetDIr()+"/ScanPack/Http/"+taskIde+"/addUrl.Hash", "")
	if T.IsFileDirExists(addUrlFilePath) {
		addUrlFileByte, err := T.ReadFile(addUrlFilePath)
		if err != nil {
			//任务[%s] 批量添加URL文件数据 读取本地文件数据错误:%v
			_ = conf.TaskError(taskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.WaitSaveBatchAddUrlFileStatus-03"}, "", taskIde, err)
			return false
		}
		//行数据为: Traffic.IdeTraffic + "," + tempUrlAdd.URL
		splitAddUrl := SplitLinesFast(string(addUrlFileByte))
		conf.L.Lock()
		TaskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
		for _, Line := range splitAddUrl {
			row := strings.Split(Line, ",")
			if len(row) >= 2 {
				IdeTraffic := row[0]
				oneUrl := row[1]
				var Traffic conf.HttpCapturedFlow
				Traffic.TaskIde = taskIde
				if oneUrl != "" {
					// 2026-12-15（用户口径修正）：addUrl.Hash 行存的是完整地址，URL 字段取 FormatURL 的
					// uri（纯路径）——旧实现取 fullURL，节点侧 Domain+URL 拼接/去重/目录裂变全部错位。
					Traffic.Domain, Traffic.URL, _ = FormatURL(oneUrl)
					Traffic.IdeTraffic = IdeTraffic //IdeTraffic 开始构建一个扫描的数据包
					Traffic.Method = "GET"
					Traffic.TLS = "HTTP"
					// TLS 判定改看 Domain（URL 已是纯路径，不再含协议）
					if strings.Contains(strings.ToLower(Traffic.Domain), "https://") {
						Traffic.TLS = "HTTPS"
					}
					//补全数据包的时候,扫描节点传过来的是数据包唯一标识符
					//TrafficMapTemp.AllHttpCap 此处不加入全局流量map其实没必要,如果用户导入的URL非常大的时候将消耗巨大的内容,批量URL会在启动任务前同步一份到扫描节点
					TaskCapPack.AllHttpCap = append(TaskCapPack.AllHttpCap, &Traffic)
				}

			}
		}
		//把本地批量添加URL的文件构建为数组添加全局变量
		conf.GConf.PassiveTraffic[taskIde] = TaskCapPack
		conf.L.Unlock()
		//任务[%s] 批量添加URL文件数据 初始化URL文件数据到全局流量列表完成
		conf.TaskInfo(taskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.WaitSaveBatchAddUrlFileStatus-04"}, "", taskIde)
	}

	return isOk
}

// WaitHttpCapRequestStatus 等待控制器发送Http被动流量数据包（2026-09-09 优化）：
//   - 完成条件：选中的数据包全部到达本地，或控制器发来传输完成指令
//     （ctlReRequestHttpDataOK → IsHTTPRequestComplete=true）立即完成等待；
//   - 10 秒内没有任何新数据包到达 → 主动向控制器重新请求一次缺失的数据包（最多重问 3 次）；
//   - 总时长上限 = 数据包数量×1秒 + 60 秒（防死等）。
func WaitHttpCapRequestStatus(taskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}
	if conf.GConf.PassiveTraffic == nil {
		conf.L.Lock()
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
		conf.L.Unlock()
	}

	deadline := time.Now().Add(time.Duration(len(IdeTraffic))*time.Second + 60*time.Second)
	lastCount := httpArrivedCount(taskIde, IdeTraffic)
	lastChange := time.Now()
	reAsked := 0

	for time.Now().Before(deadline) {
		conf.L.Lock()
		taskCapPack := conf.GConf.PassiveTraffic[taskIde]
		complete := taskCapPack.BaseInfo.IsHTTPRequestComplete
		conf.L.Unlock()

		if complete { // 控制器传输完成指令（ctlReRequestHttpDataOK）
			return true
		}

		nowCount := httpArrivedCount(taskIde, IdeTraffic)
		if nowCount >= len(IdeTraffic) { // 选中的数据包全部到达本地
			return true
		}

		if nowCount != lastCount { // 有新数据包到达，刷新计时
			lastCount = nowCount
			lastChange = time.Now()
		} else if time.Since(lastChange) >= 10*time.Second && reAsked < 3 {
			// 10 秒没有任何新数据包到达：主动向控制器重新请求一次缺失的数据包
			reAsked++
			lastChange = time.Now()
			conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-01"}, "",
				taskIde, nowCount, len(IdeTraffic), reAsked)
			CheckTaskIdeHttpTrafficPack(taskIde, IdeTraffic)
		}
		time.Sleep(500 * time.Millisecond)
	}

	// 超时：按最终到达情况返回
	return httpArrivedCount(taskIde, IdeTraffic) >= len(IdeTraffic)
}

// httpArrivedCount 统计选中的 IdeTraffic 中已到达本地内存的数据包数量
func httpArrivedCount(taskIde string, IdeTraffic []string) int {
	conf.L.Lock()
	defer conf.L.Unlock()
	pack := conf.GConf.PassiveTraffic[taskIde]
	arrived := make(map[string]struct{}, len(pack.AllHttpCap))
	for _, capHttp := range pack.AllHttpCap {
		arrived[capHttp.IdeTraffic] = struct{}{}
	}
	n := 0
	for _, ide := range IdeTraffic {
		if _, ok := arrived[ide]; ok {
			n++
		}
	}
	return n
}

// WaitWsCapRequestStatus 等待控制器发送webSocket被动流量是否发送完成,发送完成返回true,发送未完成返回false,注意会根据参数进行延时,每个数据包等待1秒，即使传送完成也是会根据包的数量等待,但是如果提前传完则在传送完成后直接返回
// taskIde 任务唯一标识符
// IdeTraffic 任务里面每个数据包标识符,会根据包的数量来延时,每个数据包最大等待1秒,如果超过所差的数据包时间长度则直接跳过返回
func WaitWsCapRequestStatus(taskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	conf.L.Unlock()
	ok := false
	conf.L.Lock()
	taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
	conf.L.Unlock()

	if len(IdeTraffic) < 1 {
		ok = true
	}

	for _, _ = range IdeTraffic {
		ok = taskCapPack.BaseInfo.IsWsRequestComplete
		if taskCapPack.BaseInfo.IsWsRequestComplete == true { //控制器已经发完所有数据包
			break
		}

		time.Sleep(1 * time.Second) //每个数据包等待1秒
	}

	return ok
}

// WaitSSECapRequestStatus 等待控制器发送SSE被动流量是否发送完成,发送完成返回true,发送未完成返回false,注意会根据参数进行延时,每个数据包等待1秒，即使传送完成也是会根据包的数量等待,但是如果提前传完则在传送完成后直接返回
// taskIde 任务唯一标识符
// IdeTraffic 任务里面每个数据包标识符,会根据包的数量来延时,每个数据包最大等待1秒,如果超过所差的数据包时间长度则直接跳过返回
func WaitSSECapRequestStatus(taskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	conf.L.Unlock()
	ok := false
	conf.L.Lock()
	taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
	conf.L.Unlock()

	if len(IdeTraffic) < 1 {
		ok = true
	}

	for _, _ = range IdeTraffic {
		ok = taskCapPack.BaseInfo.IsSSERequestComplete
		if taskCapPack.BaseInfo.IsSSERequestComplete == true { //控制器已经发完所有数据包
			break
		}

		time.Sleep(1 * time.Second) //每个数据包等待1秒
	}

	return ok
}

// AddHttpCapPackOk 控制器发送HTTP需要访问的被动流量完成
func AddHttpCapPackOk(conn net.Conn, tcpData conf.TcpDataType) {
	taskIde := tcpData.JsonCommandAndData.CommandA
	time.Sleep(2 * time.Second)
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
	taskCapPack.BaseInfo.IsHTTPRequestComplete = true
	conf.GConf.PassiveTraffic[taskIde] = taskCapPack
	conf.L.Unlock()
}

// SaveBatchAddUrlFile 控制器发送任务批量添加Url数据完成,需要将数据保存到本地,已添加L锁
func (fun *ScanFunClient) SaveBatchAddUrlFile(conn net.Conn, tcpData conf.TcpDataType) {
	var batchUrlFile conf.CheckBatchUrlFile
	// 2026-09-09 修复：原解析 tcpData.Data（外层帧 JSON，其 TaskIde 为空）——导致完成标志
	// IsBatchAddUrlFile 设置到空键 PassiveTraffic[""] 下，WaitSaveBatchAddUrlFileStatus
	// 对无批量URL的任务空等 300 秒（5 分钟）才继续扫描。改为解析内层 Data（与 AddHttpCapPack 一致）。
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &batchUrlFile)
	if err != nil {
		//保存任务批量添加URL文件数据 json解析错误: %v 数据: %s
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-01"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	//标记为已经收到控制器发送后的批量URL文件数据
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	taskCapPack := conf.GConf.PassiveTraffic[batchUrlFile.TaskIde]
	taskCapPack.BaseInfo.IsBatchAddUrlFile = true
	conf.GConf.PassiveTraffic[batchUrlFile.TaskIde] = taskCapPack
	conf.L.Unlock()

	if batchUrlFile.Hash != "" && len(batchUrlFile.FileData) != 0 && batchUrlFile.TaskIde != "" {
		//定义输出的目录
		addUrlFileDir := common.ValidateAndSanitizePath(conf.GetDIr()+"/ScanPack/Http/"+batchUrlFile.TaskIde, "") // +"/addUrl.Hash"
		if addUrlFileDir != "" {
			err = T.CreateDir(addUrlFileDir)
			if err != nil {
				//保存任务[%s]批量添加URL文件数据，写出文件失败,创建目录[%s]错误: %v
				_ = conf.TaskError(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-02"}, "", batchUrlFile.TaskIde, addUrlFileDir, err)
				return
			}

			addUrlFilePath := common.ValidateAndSanitizePath(addUrlFileDir+"/addUrl.Hash", "")
			if addUrlFilePath != "" {
				err = T.WriteToFile(addUrlFilePath, batchUrlFile.FileData, 0)
				if err != nil {
					//保存任务[%s]批量添加URL文件数据，写出文件[%s]错误 %v
					_ = conf.TaskError(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-05"}, "", batchUrlFile.TaskIde, addUrlFilePath, err)
					return
				}
				//保存任务[%s]批量添加URL文件数据，写出文件[%s]成功
				conf.TaskInfo(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-06"}, "", batchUrlFile.TaskIde, addUrlFilePath)
				return

			} else {
				//保存任务[%s]批量添加URL文件数据，写出文件失败,异常的文件路径[%s]
				_ = conf.TaskError(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-04"}, "", batchUrlFile.TaskIde, addUrlFileDir+"/addUrl.Hash")
				return
			}

		} else {
			//保存任务[%s]批量添加URL文件数据，写出文件失败,异常的目录[%s]
			_ = conf.TaskError(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-03"}, "", batchUrlFile.TaskIde, conf.GetDIr()+"/ScanPack/Http/"+batchUrlFile.TaskIde)
			return
		}
	}

	//保存任务[%s]批量添加URL文件数据，本次跳过自动更新,原因可能是该任务不存在手工添加的URL或手工添加的URL地址与当前扫描节点完全一致
	conf.TaskInfo(batchUrlFile.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SaveBatchAddUrlFile-07"}, "", batchUrlFile.TaskIde)
}

// AddWsCapPackOk 控制器发送Websocket需要访问的被动流量完成
func AddWsCapPackOk(conn net.Conn, tcpData conf.TcpDataType) {
	taskIde := tcpData.JsonCommandAndData.CommandA
	time.Sleep(2 * time.Second)
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
	taskCapPack.BaseInfo.IsWsRequestComplete = true
	conf.GConf.PassiveTraffic[taskIde] = taskCapPack
	conf.L.Unlock()
}

// AddSSECapPackOk 控制器发送Websocket需要访问的被动流量完成
func AddSSECapPackOk(conn net.Conn, tcpData conf.TcpDataType) {
	taskIde := tcpData.JsonCommandAndData.CommandA
	time.Sleep(2 * time.Second)
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[taskIde] //获取这个任务的所有数据包
	taskCapPack.BaseInfo.IsSSERequestComplete = true
	conf.GConf.PassiveTraffic[taskIde] = taskCapPack
	conf.L.Unlock()
}

// AddHttpCapPack 添加Http被动流量扫描数据包
func AddHttpCapPack(conn net.Conn, tcpData conf.TcpDataType) {
	var httpCap conf.HttpCapturedFlow
	taskIde := tcpData.JsonCommandAndData.CommandA
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &httpCap)
	if err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddHttpCapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}

	//将这个数据包添加到全局Http被动流量数组
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	httpCap.SendSuss = true //无需将这个数据包发送给Gui节点
	allCap.AllHttpCap = append(allCap.AllHttpCap, &httpCap)
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// AddHttpCapPackBatch 批量添加 Http 被动流量数据包（2026-12-17，批量补包协议）。
// 与逐包 AddHttpCapPack 共用同一份内存表写入逻辑（SendSuss=true、按 TaskIde append）。
func AddHttpCapPackBatch(conn net.Conn, tcpData conf.TcpDataType) {
	var batch conf.ReRequestHttpBatchData
	taskIde := tcpData.JsonCommandAndData.CommandA
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &batch); err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddHttpCapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}
	if batch.TaskIde != "" {
		taskIde = batch.TaskIde
	}
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	for _, httpCap := range batch.Items {
		if httpCap == nil {
			continue
		}
		httpCap.SendSuss = true //无需将这个数据包发送给Gui节点
		allCap.AllHttpCap = append(allCap.AllHttpCap, httpCap)
	}
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// AddWsCapPack 添加Ws被动流量扫描数据包
func AddWsCapPack(conn net.Conn, tcpData conf.TcpDataType) {
	var wsCap conf.WebSocketTraffic
	taskIde := tcpData.JsonCommandAndData.CommandA
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &wsCap)
	if err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddWsCapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}

	//将这个数据包添加到全局Http被动流量数组
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	wsCap.SendSuss = true //无需将这个数据包发送给Gui节点
	allCap.AllWebsocketCap = append(allCap.AllWebsocketCap, &wsCap)
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// AddWsCapPackBatch 批量添加 WebSocket 被动流量数据包（2026-12-17）。
func AddWsCapPackBatch(conn net.Conn, tcpData conf.TcpDataType) {
	var batch conf.ReRequestWsBatchData
	taskIde := tcpData.JsonCommandAndData.CommandA
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &batch); err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddWsCapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}
	if batch.TaskIde != "" {
		taskIde = batch.TaskIde
	}
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	for _, wsCap := range batch.Items {
		if wsCap == nil {
			continue
		}
		wsCap.SendSuss = true
		allCap.AllWebsocketCap = append(allCap.AllWebsocketCap, wsCap)
	}
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// AddSSECapPackBatch 批量添加 SSE 被动流量数据包（2026-12-17）。
func AddSSECapPackBatch(conn net.Conn, tcpData conf.TcpDataType) {
	var batch conf.ReRequestSseBatchData
	taskIde := tcpData.JsonCommandAndData.CommandA
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &batch); err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddSSECapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}
	if batch.TaskIde != "" {
		taskIde = batch.TaskIde
	}
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	for _, sseCap := range batch.Items {
		if sseCap == nil {
			continue
		}
		sseCap.SendSuss = true
		allCap.AllSSECap = append(allCap.AllSSECap, sseCap)
	}
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// AddSSECapPack 添加Ws被动流量扫描数据包
func AddSSECapPack(conn net.Conn, tcpData conf.TcpDataType) {
	var sseCap conf.SSETraffic
	taskIde := tcpData.JsonCommandAndData.CommandA
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &sseCap)
	if err != nil {
		conf.TaskError(taskIde, conf.LogOption{TargetUUID: tcpData.UUID, LangKey: "scan.AddSSECapPack-01"}, "", taskIde, T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}

	//将这个数据包添加到全局Http被动流量数组
	conf.L.Lock()
	allCap := conf.GConf.PassiveTraffic[taskIde]
	sseCap.SendSuss = true //无需将这个数据包发送给Gui节点
	allCap.AllSSECap = append(allCap.AllSSECap, &sseCap)
	conf.GConf.PassiveTraffic[taskIde] = allCap
	conf.L.Unlock()
}

// QueueTaskInit 收到控制器发来需要扫描的任务
func QueueTaskInit(conn net.Conn, tcpData conf.TcpDataType) {
	var newTaskWebConf conf.NewWebScanTaskConfig
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &newTaskWebConf)
	if err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.QueueTaskInit-01"}, "", T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}

	// ── 任务执行生命周期（2026-10-21）────────────────────────────────────
	// 从解析成功开始计数，函数返回（含预清理/爬虫/扫描/日志上报）才算退出。
	// 暂停/停止的节点回执 TaskStatusApplyReport 等的就是它 —— 计数归零时节点
	// 不可能再产生该任务的新日志，控制器才把状态落成 3/0。
	endExec := scanVuln.BeginTaskExecution(newTaskWebConf.TaskIde)
	defer endExec()

	// ── 重复下发去重（2026-10-15，见 confType/TaskAssignment.go）────────────────────
	// 控制器在"该节点上报扫描完成之前"会把**同一份分配**再次下发（节点每 ~66 秒主动
	// RequestTask 要任务，而"正在扫"与"还没扫"在控制器判据里是同一件事）。实测一次任务被
	// 连发 3 遍（同一批 3801 个 POC），节点三份并发扫描，第一份扫完控制器就把任务标成"完成"
	// 推给 GUI，另外两份还要再刷 2.5 分钟日志 —— 用户看到的就是"GUI 说完成、节点还在疯狂打印"。
	//
	// 这里只忽略**同一份分配**（任务+批次+POC 集合+数据包集合全同）：补扫（剩余 POC 不同）、
	// 任务再次扫描（新一轮分配不同）、上一轮已结束后的重跑都不会被吞掉。
	assignKey := conf.TaskAssignmentKey(newTaskWebConf)
	if conf.TaskAssignmentInFlight(assignKey) {
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-10"}, "",
			newTaskWebConf.TaskName, len(newTaskWebConf.SelectedVulnIds), len(newTaskWebConf.HttpSelectedScanUrlRowIde))
		return
	}

	// 任务重新下发 = 新一轮执行：清掉上一轮可能残留的"已停止/已暂停"标记。
	// 位置必须在去重门之后（重复分配不能把刚收到的停止信号清掉），且早于爬虫/扫描检查。
	scanVuln.ClearTaskStopped(newTaskWebConf.TaskIde)

	// ── 任务日志（2026-09-22）：开始记录 + **无论成功/失败/停止都上报一次** ──────────────
	// 任务日志与系统日志不同：它**只保留最新一次扫描**（TaskRunBegin 会清空上一次的内容），
	// 且**完成即上报**（没有"控制器主动收集"这一说）。
	// 用 defer 覆盖全部退出路径：正常完成、panic（扫描异常）、被停止 —— 用户明确"失败也要上报"，
	// 因为任务失败时最需要日志，只在成功时上报恰恰在最需要排查时没有材料。
	conf.TaskRunBegin(newTaskWebConf.TaskIde, newTaskWebConf.TaskName, newTaskWebConf.ScanBatch)
	conf.MarkTaskAssignmentInFlight(assignKey)
	defer func() {
		conf.ClearTaskAssignmentInFlight(assignKey)
		if r := recover(); r != nil {
			conf.TaskRunFinish(newTaskWebConf.TaskIde, nodelog.TaskResultFail, fmt.Sprintf("扫描 panic: %v", r))
			panic(r) // 保留原有 panic 语义（外层 safeGo 还会隔离并记录）
		}
		conf.TaskRunFinish(newTaskWebConf.TaskIde, "", "") // 空 result = 按任务状态自动判定
		// 任务级页面编码：任务结束必须注销。
		// 不注销的后果不是"多占一点内存"——扫描器遍布 `taskcharset.Get(taskIde)`，
		// 残留条目会让**同名 taskIde 的下一次任务**继承上一次探测到的编码，
		// 表现为"新任务编码莫名其妙按上次站点的来"，极难定位。
		taskcharset.Unregister(newTaskWebConf.TaskIde)
	}()

	// ── 任务级页面编码（2026-10-11）───────────────────────────────────────
	// 位置：解析成功后**立刻**注册，必须早于下面任何一次发包 ——
	// 包括自动化爬虫、404 基线采样、特权漏洞探测，它们都要按同一个编码出站/入站。
	// 口径见 TestSecTcpSec/taskcharset 包注释（Auto = 探测一次后本任务内固定，兜底 UTF-8）。
	cs := taskcharset.RegisterSpec(newTaskWebConf.TaskIde, newTaskWebConf.PageEncoding)
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.TaskCharset-01"},
		"", cs.Spec(), cs.ResolvedName())

	// ── 应用插件任务钩子：任务启动（解析后）──────────────────────────────
	// 插件通过「应用_OnTaskStart」查看/修改任务过滤相关字段
	// （如 SelectedVulnIds、流量选择、hosts、跳过域名等），实现任务启动前预处理。
	wasmApp.Manager.TaskStartHook(&newTaskWebConf)

	//当前运行的任务需要添加上最大的并发数
	conf.LTask.Lock()
	conf.GConf.Conf.CurrentConcurrency = conf.GConf.Conf.CurrentConcurrency + newTaskWebConf.ScanConcurrency //任务最大并发数
	tempTaskInfo := conf.GConf.TaskRun[newTaskWebConf.TaskIde]
	tempTaskInfo.Config = newTaskWebConf
	if newTaskWebConf.TaskIde != "" {
		conf.GConf.TaskRun[newTaskWebConf.TaskIde] = tempTaskInfo //把任务配置添加到全局运行的任务map里面
	}

	conf.LTask.Unlock()

	// 并发计数的扣减统一放在本函数出口（2026-10-21）：
	// 暂停/停止的提前 return 遍布准备阶段与 StartScanPoc 开头，若仍由 StartScanPoc 尾部
	// 扣减，任何一次提前退出都会让 CurrentConcurrency 永久虚高（后续任务被误判"已达上限"）。
	defer func() {
		conf.LTask.Lock()
		conf.GConf.Conf.CurrentConcurrency = conf.GConf.Conf.CurrentConcurrency - newTaskWebConf.ScanConcurrency
		conf.LTask.Unlock()
	}()

	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-05"}, "", newTaskWebConf.TaskName, newTaskWebConf.TaskIde, newTaskWebConf.SelectedVulnIds, conf.GConf.Conf.CurrentConcurrency, newTaskWebConf)
	//方案A POC 指纹同步（2026-09-07）：收到任务时再同步一次 POC（异步，不阻塞任务启动）——
	//控制器侧漏洞库在两次连接之间发生过增删改时，节点本地 POC 会在任务开始前被纠正到一致
	safeGo("sync-poc-once", func() { SyncPocOnce(conn) })
	//先请求批量添加URL文件到扫描节点
	CheckBatchAddUrlFile(newTaskWebConf.TaskIde)
	//等待扫描节点传送完批量添加URL的文件,并在传送完成后将批量URL文件读取到内存被动流量变量表  conf.GConf.PassiveTraffic[TaskIde]
	WaitSaveBatchAddUrlFileStatus(newTaskWebConf.TaskIde)

	//流量必须是全局传送,poc分配的时候如果任务选择的是多节点分布扫描，则给不同的节点分配不同的poc数量进行测试
	//检查本地map是否已经包含所有要http请求的URL地址了,如果有些被动流量包不存在的请求需要让控制器重传数据包过来
	conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-02"}, "", newTaskWebConf.TaskName, "newTaskWebConf.HttpSelectedScanUrlRowIde>", newTaskWebConf.HttpSelectedScanUrlRowIde)
	CheckTaskIdeHttpTrafficPack(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde)
	WaitHttpCapRequestStatus(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde) //检查Http数据包是否重新传送完成,此处内部会进行等待，最大等待时间为所差数据包的数量*1秒

	conf.LTask.Lock()
	scanPackLen := len(conf.GConf.PassiveTraffic[newTaskWebConf.TaskIde].AllHttpCap)
	conf.LTask.Unlock()

	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-02"}, "", scanPackLen)

	// ── 混合任务阶段一：主机扫描端口先行（2026-10-28）──────────────────────
	// Web 任务附带主机扫描（ScanCategory=web + HostScanConf）时，先跑端口扫描 + 服务识别
	// （含 HTTP 首页探测，资产已在这一步上报控制器 → 任务列表"信息"徽章即可见），
	// 把发现的 HTTP 端点注入本节点内存流量表与爬虫起点——必须在自动爬虫**之前**完成。
	// 阶段二（弱口令/UDP/CVE 收尾）在 Web POC 扫描之后执行，见下方 attachHostScan 分支。
	attachHostScan := newTaskWebConf.ScanCategory == conf.ScanCategoryWeb && newTaskWebConf.HostScanConf != nil
	var hostPhase *hostScanPhaseResult
	if attachHostScan && !scanVuln.IsTaskStopped(newTaskWebConf.TaskIde) {
		//任务[%s] 混合任务：开始主机扫描端口阶段（Web 扫描前），目标 %d 个
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-14"}, "",
			newTaskWebConf.TaskName, len(newTaskWebConf.HostScanConf.Targets))
		hostPhase = RunHostScanPortPhase(newTaskWebConf)
		if hostPhase != nil {
			// HTTP 端点 → 注入内存流量表（capHost- 前缀）+ 爬虫额外起点 + 扫描目标
			injectHostScanHttpFlows(&newTaskWebConf, hostPhase.httpEndpoints)
			if len(newTaskWebConf.HostCrawlExtraIde) > 0 {
				newTaskWebConf.HttpSelectedScanUrlRowIde = appendUniqueIdes(newTaskWebConf.HttpSelectedScanUrlRowIde, newTaskWebConf.HostCrawlExtraIde)
			}
		}
	}

	// ── 自动化爬虫（2026-09-20）─────────────────────────────────────────
	// 位置很关键：必须**在 HTTP 数据包补齐之后**——爬虫要复用勾选数据包自带的协议头
	// （Cookie 等，被动流量大多带会话），数据包没到就没有协议头可用。
	// 只在 AutoCrawlRun=true 时执行（控制器只给本轮第一个拿到任务的节点置位，
	// 且任务完成首轮爬取后 AutoCrawlDone=true 不再置位 → 每个任务只爬一次）。
	//
	// 2026-10-21：进爬虫前先看停止标记。用户可能在"等待数据包补齐"期间就点了暂停/停止，
	// 此时扫描协程还没注册、GlobalTaskManager 取消不到任何东西，只有这个标记能拦住爬虫。
	if scanVuln.IsTaskStopped(newTaskWebConf.TaskIde) {
		//任务[%s]在数据包准备阶段收到停止/暂停信号，跳过自动化爬虫与扫描
		conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-11"}, "",
			newTaskWebConf.TaskName)
		return
	}
	if newTaskWebConf.AutoCrawlRun {
		// 2026-10-29：仅勾选「主机发现端口启用爬虫」（未开「启用自动化爬虫」）且本轮端口阶段
		// 没有发现可爬的 HTTP 端点时，没有爬取起点 —— 直接跳过，不置 AutoCrawlDone，
		// 定时任务下一轮仍会重新尝试。
		if !newTaskWebConf.EnableAutoCrawl && len(newTaskWebConf.HostCrawlExtraSeeds) == 0 {
			//任务 %s 仅启用「主机发现端口启用爬虫」，本轮未发现可爬取的 HTTP 端点，跳过爬虫
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.HostCrawl-05"},
				"", newTaskWebConf.TaskIde)
		} else {
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-08"},
				"", newTaskWebConf.TaskIde, newTaskWebConf.AutoCrawlDepth)
			if updatedIdes := RunAutoCrawlAndReport(&newTaskWebConf); len(updatedIdes) > 0 {
				//用控制器落库后的完整选中列表替换本地列表（含爬取到的数据包，即"默认勾选"）
				newTaskWebConf.HttpSelectedScanUrlRowIde = updatedIdes
				//主机端点注入包的 Ide 只在本地内存（未上报控制器），回执列表里没有它们——
				//追加回去，保证这些端口仍参与本轮 POC 扫描（2026-10-28）
				if len(newTaskWebConf.HostCrawlExtraIde) > 0 {
					newTaskWebConf.HttpSelectedScanUrlRowIde = appendUniqueIdes(newTaskWebConf.HttpSelectedScanUrlRowIde, newTaskWebConf.HostCrawlExtraIde)
				}
				//爬到的包已就地入本节点内存，这里再走一次补齐逻辑拉取任何仍然缺失的包（幂等）
				CheckTaskIdeHttpTrafficPack(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde)
				WaitHttpCapRequestStatus(newTaskWebConf.TaskIde, newTaskWebConf.HttpSelectedScanUrlRowIde)

				conf.LTask.Lock()
				scanPackLen = len(conf.GConf.PassiveTraffic[newTaskWebConf.TaskIde].AllHttpCap)
				conf.LTask.Unlock()
				conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-09"},
					"", newTaskWebConf.TaskIde, len(newTaskWebConf.HttpSelectedScanUrlRowIde), scanPackLen)
			}
		}
	}

	CheckTaskIdeWsTrafficPack(newTaskWebConf.TaskIde, newTaskWebConf.WsSelectedScanUrlRowIde)
	WaitWsCapRequestStatus(newTaskWebConf.TaskIde, newTaskWebConf.WsSelectedScanUrlRowIde) //检查Ws数据包是否重新传送完成,此处内部会进行等待，最大等待时间为所差数据包的数量*1秒

	conf.LTask.Lock()
	scanPackLen = len(conf.GConf.PassiveTraffic[newTaskWebConf.TaskIde].AllWebsocketCap)
	conf.LTask.Unlock()
	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-03"}, "", scanPackLen)

	CheckTaskIdeSSETrafficPack(newTaskWebConf.TaskIde, newTaskWebConf.SSESelectedScanUrlRowIde)
	WaitSSECapRequestStatus(newTaskWebConf.TaskIde, newTaskWebConf.SSESelectedScanUrlRowIde) //检查SSE数据包是否重新传送完成,此处内部会进行等待，最大等待时间为所差数据包的数量*1秒

	conf.LTask.Lock()
	scanPackLen = len(conf.GConf.PassiveTraffic[newTaskWebConf.TaskIde].AllSSECap)
	conf.LTask.Unlock()

	conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-04"}, "", scanPackLen)

	// ── 应用插件任务过滤钩子 ─────────────────────────────────────────────
	// 1. 应用_OnTaskFilterVulns：剔除插件指定的漏洞（按 vulnIde）；
	// 2. 应用_OnTaskFilterFlows：剔除插件指定的流量包（按域名/URL，如过滤某些网站）。
	// 只有实现了对应钩子的插件才会被调用；未实现则全部保留，零开销。
	filterTaskVulnsAndFlows(&newTaskWebConf)

	// ── 全局扫描过滤规则：任务级过滤（2026-09-21）────────────────────────
	// 位置：数据包补齐 + 爬虫跑完 + 插件过滤之后，StartScanPoc 之前。
	// 直接把命中的数据包从三个「选中扫描」列表与内存被动流量表里剔除——这些地址
	// 根本不会进入本轮扫描目标。为什么不只靠"发包前逐个拦"（scanVuln 里的门禁）：
	// 有些 POC 天生是写操作（如 PUT 上传测试），单个包可控，但上传点一旦留在目标里，
	// XSS/SQLi 等每个 POC 都会往它上传一遍，一次任务可能上传几千个文件。
	// 详见 scanfilter.FilterFlows 的文件头注释。
	filterTaskFlowsByScanFilter(&newTaskWebConf)

	//启动Poc扫描测试
	if newTaskWebConf.TaskIde != "" {
		// 2026-10-21：爬虫/数据包准备期间可能已收到暂停/停止（GlobalTaskManager 里还
		// 没有可取消的扫描协程），这里再拦一次，避免"已点暂停却整轮照扫"。
		if scanVuln.IsTaskStopped(newTaskWebConf.TaskIde) {
			//任务[%s]在扫描启动前收到停止/暂停信号，不进入 POC 扫描
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-12"}, "",
				newTaskWebConf.TaskName)
			return
		}
		// ── 主机扫描任务分流（2026-10-24）──
		// ScanCategory=host 的任务没有被动流量包与 POC，上面数据包补齐/爬虫/过滤对它全部空转
		// （生命周期与并发计数保持统一），在这里分流到主机扫描执行器；完成后 RunHostScan 内部
		// 调 TaskScanEnd 上报完成，控制器收尾任务状态。
		if newTaskWebConf.ScanCategory == conf.ScanCategoryHost && newTaskWebConf.HostScanConf != nil {
			RunHostScan(newTaskWebConf)
			return
		}
		// ── 混合任务：Web 任务附带主机扫描（2026-10-25，见 CLAUDE.md 3.813）──
		// ScanCategory=web 且带 HostScanConf（GUI「高级设置→主机扫描」开关勾选，配置用
		// 主机扫描默认模板展开、目标从勾选 URL 的主机提取）：Web POC 扫描完成后串行执行
		// 主机扫描**阶段二**（弱口令 + UDP 组件探测 + 收尾）。Web 阶段不上报完成
		// （StartScanPoc reportTaskEnd=false），由阶段二的 finishHostScan 统一收尾上报一次。
		// 2026-10-28：端口扫描/服务识别/资产上报已提前到爬虫之前（阶段一，见上方
		// attachHostScan 块），这里只补跑耗时且不影响爬虫的部分。
		scanVuln.StartScanPoc(newTaskWebConf, !attachHostScan)
		if attachHostScan && !scanVuln.IsTaskStopped(newTaskWebConf.TaskIde) {
			//任务[%s] Web 扫描完成，开始附带主机扫描阶段二（弱口令/UDP）：目标 %d 个
			conf.TaskInfo(newTaskWebConf.TaskIde, conf.LogOption{TargetUUID: newTaskWebConf.SourceUUID, LangKey: "scan.QueueTaskInit-13"}, "",
				newTaskWebConf.TaskName, len(newTaskWebConf.HostScanConf.Targets))
			RunHostScanDeepPhase(newTaskWebConf, hostPhase)
		}
	}

}

// filterTaskVulnsAndFlows 应用插件任务过滤：
//   - 漏洞过滤：插件返回需要剔除的 vulnIde，从 SelectedVulnIds / SelectedVulnIdsAdd 中移除；
//   - 流量过滤：插件返回需要剔除的流量包标识（IdeTraffic），从三类流量选择数组与
//     全局被动流量数组中移除（同时过滤域名/URL 网站级目标）。
func filterTaskVulnsAndFlows(task *conf.NewWebScanTaskConfig) {
	if task == nil {
		return
	}

	// ── 1. 漏洞过滤 ──────────────────────────────────────────────────────
	if wasmApp.Manager.HasAnyCapability(wasmApp.HookTaskFilterVulns) {
		briefs := make([]wasmApp.TaskVulnBrief, 0, len(task.SelectedVulnIds)+len(task.SelectedVulnIdsAdd))
		conf.LTask.Lock()
		for _, ide := range task.SelectedVulnIds {
			if f, ok := conf.GConf.POC.GoPoc[ide]; ok {
				briefs = append(briefs, wasmApp.TaskVulnBrief{
					VulnIde: f.VulnIde, Name: f.Name, Level: f.Level, PocType: f.PocType,
				})
			} else {
				briefs = append(briefs, wasmApp.TaskVulnBrief{VulnIde: ide})
			}
		}
		conf.LTask.Unlock()

		filter := wasmApp.Manager.TaskFilterVulnsHook(task.TaskIde, briefs)
		if len(filter) > 0 {
			// 插件过滤后同步更新漏洞列表（实际扫描的漏洞以过滤后的为准）
			task.SelectedVulnIds = filterIdeList(task.SelectedVulnIds, filter)
			task.SelectedVulnIdsAdd = filterIdeList(task.SelectedVulnIdsAdd, filter)
			conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.QueueTaskInit-06"},
				"", task.TaskIde, len(filter), len(task.SelectedVulnIds))
		}
	}

	// ── 2. 流量过滤（按域名/URL 剔除网站级目标）──────────────────────────
	if wasmApp.Manager.HasAnyCapability(wasmApp.HookTaskFilterFlows) {
		briefs := make([]wasmApp.TaskFlowBrief, 0)
		conf.L.Lock()
		capMap := conf.GConf.PassiveTraffic[task.TaskIde]
		for _, f := range capMap.AllHttpCap {
			briefs = append(briefs, wasmApp.TaskFlowBrief{Ide: f.IdeTraffic, Type: "http", Method: f.Method, URL: f.URL, Domain: f.Domain, TLS: f.TLS})
		}
		for _, f := range capMap.AllWebsocketCap {
			briefs = append(briefs, wasmApp.TaskFlowBrief{Ide: f.IdeTraffic, Type: "websocket", Method: f.Method, URL: f.URL, Domain: f.Domain})
		}
		for _, f := range capMap.AllSSECap {
			briefs = append(briefs, wasmApp.TaskFlowBrief{Ide: f.IdeTraffic, Type: "sse", Method: f.Method, URL: f.URL, Domain: f.Domain})
		}
		conf.L.Unlock()

		filter := wasmApp.Manager.TaskFilterFlowsHook(task.TaskIde, briefs)
		if len(filter) > 0 {
			dropTaskFlows(task, filter)
			conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.QueueTaskInit-07"},
				"", task.TaskIde, len(filter))
		}
	}
}

// dropTaskFlows 把指定流量包从任务的三个「选中扫描」列表与内存被动流量表里剔除。
//
// 两个调用方共用：插件流量过滤（应用_OnTaskFilterFlows）与全局扫描过滤规则的任务级过滤。
// 必须两边都删——只删选中列表，数据包仍会占着内存并被后续补包逻辑当成"已存在"。
func dropTaskFlows(task *conf.NewWebScanTaskConfig, drop map[string]bool) {
	if task == nil || len(drop) == 0 {
		return
	}
	task.HttpSelectedScanUrlRowIde = filterIdeList(task.HttpSelectedScanUrlRowIde, drop)
	task.WsSelectedScanUrlRowIde = filterIdeList(task.WsSelectedScanUrlRowIde, drop)
	task.SSESelectedScanUrlRowIde = filterIdeList(task.SSESelectedScanUrlRowIde, drop)

	conf.L.Lock()
	capMap := conf.GConf.PassiveTraffic[task.TaskIde]
	httpOut := capMap.AllHttpCap[:0]
	for _, f := range capMap.AllHttpCap {
		if !drop[f.IdeTraffic] {
			httpOut = append(httpOut, f)
		}
	}
	capMap.AllHttpCap = httpOut
	wsOut := capMap.AllWebsocketCap[:0]
	for _, f := range capMap.AllWebsocketCap {
		if !drop[f.IdeTraffic] {
			wsOut = append(wsOut, f)
		}
	}
	capMap.AllWebsocketCap = wsOut
	sseOut := capMap.AllSSECap[:0]
	for _, f := range capMap.AllSSECap {
		if !drop[f.IdeTraffic] {
			sseOut = append(sseOut, f)
		}
	}
	capMap.AllSSECap = sseOut
	conf.GConf.PassiveTraffic[task.TaskIde] = capMap
	conf.L.Unlock()
}

// requestHeaderBlock 从完整原始请求报文里截出"协议头"部分（首个空行之前）。
//
// 被动流量只留了完整原始包（RawRequestModified），而规则的 header 目标语义是"只看协议头"——
// 不截断的话，请求体里的同名文本也会命中 header 规则（如 body 里出现
// "X-HTTP-Method-Override: DELETE" 这种字面量）。截到首个空行即可，multipart 的
// Content-Type 判定也仍然成立（它在头部）。
func requestHeaderBlock(raw string) string {
	if raw == "" {
		return ""
	}
	if i := strings.Index(raw, "\r\n\r\n"); i >= 0 {
		return raw[:i]
	}
	if i := strings.Index(raw, "\n\n"); i >= 0 {
		return raw[:i]
	}
	return raw
}

// charsetHintOfHeaderBlock 把一段原始协议头块里的 charset 声明转成 `DecodeDetect` 认得的
// Content-Type 形态（`text/html; charset=gbk`）；没有声明则返回空串（退到 BOM / meta 探测）。
//
// ★ 为什么不能只把 charset 名（`gbk`）直接传进去：`taskcharset.Sniff` 内部走
// `mime.ParseMediaType`，裸的 `gbk` 会被解析成"媒体类型 = gbk、无 charset 参数"，
// 声明就此被丢掉，只能退到 meta/BOM —— 而被动流量里的 JSON/图片响应往往既无 meta 也无 BOM，
// 于是"响应头明明声明了 charset=gbk 却不生效"。这是本轮最容易写错的一处。
//
// 复用 brute 模块那个已经从原始头里抠 charset 的助手（同包，同一套解析口径）。
func charsetHintOfHeaderBlock(block string) string {
	if name := bruteCharsetFromHeaders(block); name != "" {
		return "text/html; charset=" + name
	}
	return ""
}

// filterTaskFlowsByScanFilter 全局扫描过滤规则的任务级过滤（2026-09-21）。
//
// 在 QueueTaskInit 里、StartScanPoc 之前调用一次：把整个任务的被动流量（HTTP/WS/SSE）
// 交给 scanfilter.FilterFlows 判定——它同时看**请求包与返回包**，并做写链接枚举与
// 相似链接扩散；命中的包直接从扫描目标里剔除，本轮根本不会对它发任何 POC 请求。
//
// 与 scanVuln 里逐请求门禁的关系：两者共用同一份规则。逐请求门禁是最后一道保险
// （POC 运行期拼出来的 URL 也要过），这里是"开扫前先瘦身"，省掉成千上万次无意义判定，
// 并且覆盖"POC 自身就是写操作（如 PUT 上传测试）"这类逐包拦截代价过高的场景。
func filterTaskFlowsByScanFilter(task *conf.NewWebScanTaskConfig) {
	if task == nil || task.TaskIde == "" {
		return
	}
	cfg := conf.GetScanFilter()
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return // 无规则即放行，与"未配置该功能"的历史行为一致
	}

	// 任务级页面编码（2026-10-11）：规则关键字是 UTF-8 存储的，而被抓到的报文是**站点字节**。
	// 不先解码的话，GBK 站点上"含中文的请求/响应体"永远匹配不上规则 ⇒ 任务级过滤静默失效
	// （本该被剔除的写操作地址会照常进扫描队列）。
	//
	// ★ 用 `DecodeDetect` 而不是 `Decode`：Auto 尚未探明时必须**由这里驱动一次探测** ——
	//   只调 `Decode` 会把站点字节原样返回，Auto 下含中文的规则永远匹配不上（静默失效）。
	//   被动流量里有大量**真实响应头**，是本任务最早的探测来源（远早于第一条 POC 的响应）；
	//   探明后整个任务（含后面的 POC 出站/入站）都按同一个编码统一处理。
	//   恒等（UTF-8 站点 / 未启用）时逐字节原样返回，行为零改动。
	cs := taskcharset.Get(task.TaskIde)
	dec := func(body []byte, headerBlock string) string {
		return cs.DecodeDetect(charsetHintOfHeaderBlock(headerBlock), body)
	}

	conf.L.Lock()
	capMap := conf.GConf.PassiveTraffic[task.TaskIde]
	flows := make([]scanfilter.FlowInput, 0,
		len(capMap.AllHttpCap)+len(capMap.AllWebsocketCap)+len(capMap.AllSSECap))
	for _, f := range capMap.AllHttpCap {
		if f == nil {
			continue
		}
		reqBlock := requestHeaderBlock(string(f.RawRequestModified))
		flows = append(flows, scanfilter.FlowInput{
			Ide: f.IdeTraffic, Kind: "http", URL: f.URL, Method: f.Method,
			RequestHeaders: reqBlock, RequestBody: dec(f.RequestBody, reqBlock),
			ResponseHeaders: f.ResponseHeadersRaw, ResponseBody: dec(f.ResponseBody, f.ResponseHeadersRaw),
		})
	}
	for _, f := range capMap.AllWebsocketCap {
		if f == nil {
			continue
		}
		flows = append(flows, scanfilter.FlowInput{
			Ide: f.IdeTraffic, Kind: "websocket", URL: f.URL, Method: f.Method,
			RequestHeaders: f.RawRequestOriginal, RequestBody: dec(f.WebSocketSendMessage, f.RawRequestOriginal),
			ResponseHeaders: f.RawResponseOriginal, ResponseBody: dec(f.WebSocketResponseMessage, f.RawResponseOriginal),
		})
	}
	for _, f := range capMap.AllSSECap {
		if f == nil {
			continue
		}
		flows = append(flows, scanfilter.FlowInput{
			Ide: f.IdeTraffic, Kind: "sse", URL: f.URL, Method: f.Method,
			RequestHeaders: f.RawRequestOriginal, ResponseHeaders: f.RawResponseOriginal,
			ResponseBody: dec([]byte(f.SSEEventData), f.RawResponseOriginal),
		})
	}
	conf.L.Unlock()

	if len(flows) == 0 {
		return
	}
	res := scanfilter.FilterFlows(cfg, flows)
	if !res.Dropped() {
		return
	}

	drop := make(map[string]bool, len(res.Drop))
	for ide := range res.Drop {
		drop[ide] = true
	}
	dropTaskFlows(task, drop)

	//任务[%s]全局扫描过滤规则剔除数据包 %d 个(总 %d 个),枚举写链接 %d 条
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.ScanFilter-06"},
		"", task.TaskIde, len(drop), len(flows), len(res.Links))
	//逐条落 Debug（命中原因含规则 Id 与危险链接，排查"为什么这个地址没被扫"时要用）
	for ide, why := range res.Drop {
		conf.TaskDebug(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.ScanFilter-07"},
			"", task.TaskIde, ide, why)
	}
	for _, l := range res.Links {
		conf.TaskDebug(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.ScanFilter-08"},
			"", task.TaskIde, l.URL, l.Text, l.Rule)
	}
}

// filterIdeList 按过滤集合剔除标识（返回新切片，不修改原数组）
func filterIdeList(ides []string, filter map[string]bool) []string {
	if len(filter) == 0 {
		return ides
	}
	out := make([]string, 0, len(ides))
	for _, id := range ides {
		if !filter[id] {
			out = append(out, id)
		}
	}
	return out
}

// CheckBatchAddUrlFile 检查批量添加URL文件是否存在,并向控制器请求该文件,由控制器发送回来,已添加L锁
// TaskIde 任务标识符
func CheckBatchAddUrlFile(TaskIde string) bool {
	var batchHash conf.CheckBatchUrlFile
	addUrlFilePath := common.ValidateAndSanitizePath(conf.GetDIr()+"/ScanPack/Http/"+TaskIde+"/addUrl.Hash", "")
	batchHash.Hash = ""
	batchHash.TaskIde = TaskIde
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}
	taskCapPack := conf.GConf.PassiveTraffic[TaskIde] //获取这个任务的所有数据包
	taskCapPack.BaseInfo.IsBatchAddUrlFile = false
	conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
	conf.L.Unlock()

	if T.IsFileDirExists(addUrlFilePath) {
		batchHash.Hash, _ = T.HashCalc(addUrlFilePath, 2, 7) //选择CRC32校验
	}

	_ = conf.Call.SendTcpDataJson(nil, "scan", "reqBatchAddUrlFile", TaskIde, "", "reqBatchAddUrlFile", batchHash)
	return false
}

// CheckTaskIdeHttpTrafficPack 检查任务标识符 Http数据包是否已经缓存到对应的map里面了,然后请求本地没有的数据包由控制器发送回来
// TaskIde 任务标识符
//
// IdeTraffic 这个任务完整的数据包Ide标识数组,对比全局本地少了哪些数据包
func CheckTaskIdeHttpTrafficPack(TaskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}
	allHttpCap := make(map[string]conf.HttpCapturedFlow)
	//拷贝全局Http map

	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[TaskIde] //获取这个任务的所有数据包
	for _, capHttp := range taskCapPack.AllHttpCap {
		allHttpCap[capHttp.IdeTraffic] = *capHttp
	}

	taskCapPack.BaseInfo.IsHTTPRequestComplete = false
	conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
	conf.L.Unlock()
	var httpPacketToComplete conf.ReRequestHttpData //需要补全的HTTP数据包
	httpPacketToComplete.TaskIde = TaskIde
	for _, Ide := range IdeTraffic {
		tempHttpCap := allHttpCap[Ide]
		if tempHttpCap.Domain == "" {
			httpPacketToComplete.IdeTraffic = append(httpPacketToComplete.IdeTraffic, Ide) //添加需要补全的HTTP数据包
		}
	}

	if len(httpPacketToComplete.IdeTraffic) == 0 {
		conf.L.Lock()
		taskCapPack.BaseInfo.IsHTTPRequestComplete = true
		conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
		conf.L.Unlock()

		return true
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-03"}, "", httpPacketToComplete)
	_ = conf.Call.SendTcpDataJson(nil, "scan", "httpPacketToComplete", TaskIde, "", "httpPacketToComplete", httpPacketToComplete)
	return false
}

// CheckTaskIdeWsTrafficPack 检查任务标识符 websocket数据包是否已经缓存到对应的map里面了
// TaskIde 任务标识符
func CheckTaskIdeWsTrafficPack(TaskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}

	allWsCap := make(map[string]conf.WebSocketTraffic)
	//拷贝全局Http map

	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[TaskIde] //获取这个任务的所有数据包
	for _, capWs := range taskCapPack.AllWebsocketCap {
		allWsCap[capWs.IdeTraffic] = *capWs
	}

	taskCapPack.BaseInfo.IsWsRequestComplete = false
	conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
	conf.L.Unlock()
	var WsPacketToComplete conf.ReRequestHttpData //需要补全的HTTP数据包
	WsPacketToComplete.TaskIde = TaskIde
	for _, Ide := range IdeTraffic {
		tempHttpCap := allWsCap[Ide]
		if tempHttpCap.Domain == "" {
			WsPacketToComplete.IdeTraffic = append(WsPacketToComplete.IdeTraffic, Ide) //添加需要补全的HTTP数据包
		}
	}

	if len(WsPacketToComplete.IdeTraffic) == 0 {
		conf.L.Lock()
		taskCapPack.BaseInfo.IsWsRequestComplete = true
		conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
		conf.L.Unlock()

		return true
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-04"}, "", WsPacketToComplete)
	_ = conf.Call.SendTcpDataJson(nil, "scan", "wsPacketToComplete", TaskIde, "", "wsPacketToComplete", WsPacketToComplete)
	return false
}

// CheckTaskIdeSSETrafficPack 检查任务标识符 websocket数据包是否已经缓存到对应的map里面了
// TaskIde 任务标识符
func CheckTaskIdeSSETrafficPack(TaskIde string, IdeTraffic []string) bool {
	if len(IdeTraffic) == 0 {
		return true
	}
	allSSECap := make(map[string]conf.SSETraffic)
	//拷贝全局Http map

	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskCapPack := conf.GConf.PassiveTraffic[TaskIde] //获取这个任务的所有数据包
	for _, capSSE := range taskCapPack.AllSSECap {
		allSSECap[capSSE.IdeTraffic] = *capSSE
	}

	taskCapPack.BaseInfo.IsSSERequestComplete = false
	conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
	conf.L.Unlock()
	var ssePacketToComplete conf.ReRequestHttpData //需要补全的HTTP数据包
	ssePacketToComplete.TaskIde = TaskIde
	for _, Ide := range IdeTraffic {
		tempSSECap := allSSECap[Ide]
		if tempSSECap.Domain == "" {
			ssePacketToComplete.IdeTraffic = append(ssePacketToComplete.IdeTraffic, Ide) //添加需要补全的HTTP数据包
		}
	}

	if len(ssePacketToComplete.IdeTraffic) == 0 {
		conf.L.Lock()
		taskCapPack.BaseInfo.IsSSERequestComplete = true
		conf.GConf.PassiveTraffic[TaskIde] = taskCapPack
		conf.L.Unlock()

		return true
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-04"}, "", ssePacketToComplete)
	_ = conf.Call.SendTcpDataJson(nil, "scan", "SSEPacketToComplete", TaskIde, "", "SSEPacketToComplete", ssePacketToComplete)
	return false
}

// ReRequest 重新请求选中的URL地址
//
// TemporaryHostsContent（2026-10-27，定时刷新Cookie 专用）：任务 Hosts 只在本次刷新期间
// 生效——刷新前备份用户 hosts、把任务条目写到最顶部（冲突域名临时覆盖），刷新结束后原样
// 还原。GUI「重新请求URL」下发的 HostsContent 不带该字段，保持原有"合并写久"语义不变。
func ReRequest(conn net.Conn, tcpData conf.TcpDataType) {
	var ReRequestData conf.ReRequestHttpData
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &ReRequestData); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ReRequest-03"}, "", T.ToStr(tcpData.JsonCommandAndData.Data), err)
		return
	}

	if ReRequestData.HostsContent != "" { //设置HOSTS（既有语义：合并写久）
		if err := linuxMacWin.SetHosts(ReRequestData.HostsContent); err != nil {
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ReRequest-01"}, "", T.ToStr(ReRequestData.HostsContent), err)
		}
	}

	if ReRequestData.TemporaryHostsContent != "" {
		// 定时刷新Cookie：整个重访窗口内临时叠加任务 Hosts，结束后（含失败/panic）还原。
		// 叠层失败时内部不会执行刷新，避免带着错误域名映射发出请求。快照发生在 SetHosts
		// 之后，所以还原结果是"本轮回合之前的状态 + 既有 HostsContent 的合并结果"。
		err := linuxMacWin.WithTemporaryHosts(ReRequestData.TemporaryHostsContent, func() {
			reRequestExecute(tcpData, ReRequestData)
		})
		if err != nil {
			var restoreErr *linuxMacWin.HostsRestoreError
			if errors.As(err, &restoreErr) {
				//还原用户Hosts失败(任务Hosts可能残留,请检查系统hosts文件): %v
				conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.TempHosts-02"}, "", ReRequestData.TaskIde, err)
			} else {
				//临时应用任务Hosts失败,已跳过本轮Cookie刷新: %v
				conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.TempHosts-01"}, "", ReRequestData.TaskIde, err)
			}
		}
		return
	}

	reRequestExecute(tcpData, ReRequestData)
}

// reRequestExecute 执行重访：缺包补拉 → 等待 → 线程池并发重放原始请求。
// 与 Hosts 的"应用/还原"解耦，便于定时刷新在临时 Hosts 窗口内复用同一套逻辑。
func reRequestExecute(tcpData conf.TcpDataType, ReRequestData conf.ReRequestHttpData) {
	//检查本地map是否已经包含所有要请求的URL地址了,如果有些被动流量包不存在的请求需要让控制器重传数据包过来
	CheckTaskIdeHttpTrafficPack(ReRequestData.TaskIde, ReRequestData.IdeTraffic)
	WaitHttpCapRequestStatus(ReRequestData.TaskIde, ReRequestData.IdeTraffic)                    //检查数据包是否重新传送完成,此处内部会进行等待，最大等待时间为所差数据包的数量*1秒
	allHttpCap := common.CopyHttpCapPack(ReRequestData.TaskIde, ReRequestData.IdeTraffic, false) //拷贝要重新请求的数据包

	// 创建一个处理 string 结果的 Pool
	pool := T.NewPool[string](T.Options{
		Workers:     3,                      // 初始启动 3 个 Worker goroutine
		MaxWorkers:  8,                      // 最多自动扩容到 8 个
		TaskTimeout: 30 * time.Second,       // 每个任务最多运行 5 秒
		MaxRetries:  2,                      // 失败后最多重试 2 次（共执行 3 次）
		RetryDelay:  200 * time.Millisecond, // 首次重试等 200ms，后续翻倍
		RateLimit:   50,                     // 每秒最多启动 10 个任务（间隔 200ms）
	})
	defer pool.StopGraceful()

	tasks := make([]T.Task[string], 0)
	num := 0
	for _, capOne := range allHttpCap {
		num = num + 1
		httpIde := &HttpNewRequest{
			Id:         fmt.Sprintf("t%d", num),
			IdeTraffic: capOne.IdeTraffic,
			HttpCap:    capOne,
			ProxyUrl:   ReRequestData.ProxyUrl,
			TaskIde:    ReRequestData.TaskIde,
		}

		tasks = append(tasks, httpIde)
	}

	results := pool.SubmitAndCollect(tasks)
	/*	for _, r := range results {
		if r.Err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-05"}, "", r.TaskID, r.Err)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-06"}, "", ReRequestData.ProxyUrl, r.TaskID, r.Value)
		}
	}*/

	conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.ReRequest-02"}, "", T.ToStr(len(results)))
}

// HttpNewRequest 重新请求Http
type HttpNewRequest struct {
	Id         string // 任务唯一标识
	TaskIde    string //任务唯一标识
	ProxyUrl   string //请求的代理地址
	IdeTraffic string // 每个任务唯一的标识符
	HttpCap    conf.HttpCapturedFlow
}

func (capHttp *HttpNewRequest) TaskID() string { return capHttp.IdeTraffic }

// Run 模拟 HTTP 请求，随机等待 0~200ms 模拟网络延迟。
// ctx 用于快速中断。
func (capHttp *HttpNewRequest) Run(ctx context.Context) (string, error) {
	capRequest := capHttp.HttpCap

	err, _ := T.HttpUrl(common.NormalizeWSScheme(capRequest.Domain)+capRequest.URL, capRequest.Method, capRequest.RequestBody, "", string(capRequest.RequestHeadersRaw), true, capHttp.ProxyUrl, 30, 0, true)
	conf.LogDebug(conf.LogOption{LangKey: "scan.webTaskHttp-07"}, ""+capRequest.Domain+capRequest.URL, capRequest.Method)

	return fmt.Sprintf("%s%s", capRequest.Domain, capRequest.URL), err
}
