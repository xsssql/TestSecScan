package scanFun

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/TestSecScanClient/ScanTask"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/linuxMacWin"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/TestSecTcpSec/nodelog"
	"github.com/TestSecTcpSec/selfpush"
	T "github.com/xsssql/tools/tools"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

func summarizeTCPPayload(data []byte, limit int) string {
	if limit <= 0 {
		limit = 128
	}
	originalLen := len(data)
	if originalLen == 0 {
		return "len=0"
	}
	if len(data) > limit {
		data = data[:limit]
	}
	suffix := ""
	if originalLen > len(data) {
		suffix = "..."
	}
	return fmt.Sprintf("len=%d preview_hex=%x%s", originalLen, data, suffix)
}

// TcpServerReceivedData 注意:收到完整数据包后调用此函数进行处理
func (fun *ScanFunClient) TcpServerReceivedData(conn net.Conn, data []byte) {
	dataTcpSplit := bytes.Split(data, []byte("<!|!>"))

	var tcpData conf.TcpDataType

	if len(dataTcpSplit) >= 7 {
		tcpData.UUID = string(dataTcpSplit[0])
		tcpData.Command1Str = string(dataTcpSplit[1])
		tcpData.Command2Str = string(dataTcpSplit[2])
		tcpData.Command3Str = string(dataTcpSplit[3])
		tcpData.Command4Str = string(dataTcpSplit[4])
		tcpData.Source = string(dataTcpSplit[5])
		tcpData.Data = dataTcpSplit[6]

		CommandA, _ := T.JsonGetByPath(tcpData.Data, "CommandA", false)

		tcpData.JsonCommandAndData.CommandA = T.ToStr(CommandA)
		tcpData.JsonCommandAndData.Data, _ = T.JsonGetByPath(tcpData.Data, "Data", true)

		if trafficLogVerbose() { // 每帧一条，默认关闭（见 TrafficLog.go）
			conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-01"}, "", tcpData.Command1Str, tcpData.UUID, tcpData.Command2Str, tcpData.Source, tcpData.JsonCommandAndData.CommandA, summarizeTCPPayload(tcpData.JsonCommandAndData.Data, 128))
		}

		// ── 应用插件钩子：收到 TCP 数据（解析后、内置分发前）──────────────
		// 插件通过「应用_OnTcpDataReceived」查看/修改/消费 TCP 数据；
		// 只有实现了该钩子的插件才会被调用（未实现不调用，节省资源）。
		consumed, newData, changed := wasmApp.Manager.TcpDataReceivedHook(tcpData)
		if changed {
			// 插件修改了 Data 段：替换后重新解析 CommandA 与 Data，再交给主程序分发
			tcpData.Data = newData
			CommandA, _ := T.JsonGetByPath(tcpData.Data, "CommandA", false)
			tcpData.JsonCommandAndData.CommandA = T.ToStr(CommandA)
			tcpData.JsonCommandAndData.Data, _ = T.JsonGetByPath(tcpData.Data, "Data", true)
		}
		if !consumed {
			// 插件未消费该消息 → 继续走主程序内置分发逻辑
			fun.TcpData(conn, tcpData)
		}

	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-02"}, "", summarizeTCPPayload(data, 128))

	}
}

// jsonSetTcpKeyConfig 设置TCP通讯Key
func (fun *ScanFunClient) jsonSetTcpKeyConfig(data []byte) {
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-03"}, "")
	tcpKey, err := T.JsonGetByPath(data, "Data.TcpKey", false)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-04"}, "", err)
	}

	_ = conf.SetYaml("scan.TcpKey", T.ToStr(tcpKey))
	// 同步更新内存密钥（2026-08-30 修复：此前只写配置文件不更新内存，控制器换钥后
	// 当前连接的收发仍用旧密钥，须重启节点才能恢复；现在立即生效，无需重启）
	LTcp.Lock()
	conf.GConf.TCPKey = T.ToStr(tcpKey)
	LTcp.Unlock()
	setDNS := T.JsonGetByPathStr(data, "Data.UUIDConf.SetDNS")
	hostsContent := T.JsonGetByPathStr(data, "Data.UUIDConf.HostsContent")
	//设置系统hosts
	if hostsContent != "" {
		err = linuxMacWin.SetHosts(hostsContent)
		if err != nil {
			conf.LogError(conf.LogOption{TargetUUID: "gui", LangKey: "scan.jsonSetTcpKeyConfig-01"}, "", err)
		}
	}

	//设置系统DNS服务器（2026-10-14：留空 = 不改动；填 NULL = 清空/还原为自动获取）
	if err = linuxMacWin.ApplyDNSSetting(setDNS); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: "gui", LangKey: "scan.jsonSetTcpKeyConfig-02"}, "", err)
	}
	//tcpKey, err := JsonGetByPath(data, "Data.TcpKey")
}

// TcpData TCP收到数据 专用收到事件处理
func (fun *ScanFunClient) TcpData(conn net.Conn, tcpData conf.TcpDataType) {
	tcpData.TcpNet = conn
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-05"}, "", string(tcpData.Command1Str), summarizeTCPPayload(tcpData.JsonCommandAndData.Data, 128))
	}

	switch tcpData.Command1Str {
	case "ToGuiVueData":
		fun.handleGuiVueData(conn, tcpData)
	case "ModifyTaskStatus":
		// 兼容旧版控制器（2026-10-21）：它把动作名放在**一级指令**、二级指令留空。
		// 新版控制器统一走 `scan/ModifyTaskStatus`；这里保留一级指令兜底，避免
		// "节点升级、控制器没升级"时暂停/停止再次被静默丢弃（见 CLAUDE.md 3.723）。
		scanVuln.ModifyTaskType(conn, tcpData)
	case "SharedProxyOpen", "sharedProxyOpen", "ProxyOpen":
		fun.handleSharedProxyOpen(tcpData.JsonCommandAndData.Data)
	case "SharedProxyClose", "sharedProxyClose", "ProxyClose":
		fun.handleSharedProxyClose(tcpData.JsonCommandAndData.Data)
	case "ClientRegister":
		fun.handleClientRegister(tcpData)
	case "HeartBeat":
		fun.handleHeartBeat(tcpData)
	default:
		fun.handleCommand2(conn, tcpData)
	}
}

// handleGuiVueData 处理 GUI 配置下发
func (fun *ScanFunClient) handleGuiVueData(conn net.Conn, tcpData conf.TcpDataType) {
	if tcpData.Command2Str == "GetSetConfig" {
		fun.jsonSetTcpKeyConfig(tcpData.Data)
		return
	}
	if tcpData.Command2Str == "HostsDnsOp" { //Hosts/DNS 管理工具：读取/设置本机（2026-09-27）
		fun.handleHostsDnsOp(conn, tcpData)
	}
}

// handleCommand2 处理以 Command2 为路由的指令
func (fun *ScanFunClient) handleCommand2(conn net.Conn, tcpData conf.TcpDataType) {
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-06"}, "", tcpData.Command2Str)

	switch tcpData.Command2Str {
	case selfpush.CmdGetSelfHash, selfpush.CmdPushChunk: //自推送（2026-09-25）：上报自身哈希 / 接收 GUI 推送的更新包
		if fun.HandleSelfPushCommand(conn, tcpData) {
			return
		}
	case "ctrlPrepareV2Upgrade": //控制器要求升级到 v2：写入令牌与开关，重连时自动切换
		var up struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &up)
		if err := HandlePrepareV2Upgrade(up.Token); err != nil {
			conf.LogError(conf.LogOption{LangKey: "TcpSec.Client-20"}, "", err)
		}
	case "excCommand":
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-07"}, "", string(tcpData.Data))
		typeStr, _ := T.JsonGetByPath(tcpData.Data, "Data.type", false)
		ipUrl, _ := T.JsonGetByPath(tcpData.Data, "Data.ipUrl", false)
		cmdType := strings.ToLower(T.ToStr(typeStr))
		cmdArgs := T.ToStr(ipUrl)
		// 2026-09-06：常用功能执行详细日志（含回传 GUI 的指令），便于排查结果丢失
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-08"}, "", cmdType, cmdArgs, tcpData.Command4Str)
		cmdStart := time.Now()
		result := CheckNetwork(cmdType, cmdArgs)
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-09"}, "", cmdType, time.Since(cmdStart).Round(time.Millisecond), result)
		err := fun.SendTcpDataJson(conn, "relayData", "excCommand", tcpData.Command4Str, "", "excCommand", result)
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-10"}, "", tcpData.Command4Str, err)
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.handleCommand2-03"}, "", string(tcpData.Data), result, err)
			return
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-11"}, "", tcpData.Command4Str)

	case "newWebTaskStartListen":
		safeGo("cmd-MitmStart", func() { fun.MitmStart(conn, tcpData) })

	case "newWebTaskStopListen":
		safeGo("cmd-MitmStop", func() { fun.MitmStop(conn, tcpData) })

	case "mitmHealthCheck": //询问被动代理实例是否真的可用，不可用则按需重建（2026-12-14，见 MitmSelfHeal.go）
		safeGo("cmd-MitmHealthCheck", func() { fun.HandleMitmHealthCheck(conn, tcpData) })

	case "SaveMitmRootCert": //控制器下发 MITM 根证书（2026-09-23）：所有节点必须用同一张，否则多节点抓包"时好时坏"
		if err := SaveMitmRootCert(tcpData.JsonCommandAndData.Data, tcpData.Command4Str); err != nil {
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmCert-19"}, "", err)
		}
	case cmdSaveMitmGMRootCert: //控制器下发国密 MITM 根证书（2026-11-03）：普通/国密两套并存
		if err := SaveMitmGMRootCert(tcpData.JsonCommandAndData.Data, tcpData.Command4Str); err != nil {
			conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmCert-30"}, "", err)
		}
	case cmdMitmCertNeedUpload: //控制器没有根证书：上传本机那份，控制器采纳第一份后广播全网（2026-10-21）
		safeGo("cmd-MitmCertNeedUpload", func() {
			UploadMitmRootCert(fun, tcpData.Command4Str)
		})
	case "InstallMitmRootCert": //GUI 点「自动安装根证书」→ 控制器下发 → 节点装进本机系统信任库（2026-09-23）
		safeGo("cmd-InstallMitmRootCert", func() {
			InstallMitmRootCert(fun, tcpData.JsonCommandAndData.Data, tcpData.Command4Str)
		})
	case "newWebTaskStopListenTcpDis": //停止被动代理
		safeGo("cmd-StopMITMByTaskIde", func() {
			err := StopMITMByTaskIde(tcpData.Command1Str)
			if err != nil {
				_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.handleCommand2-01"}, "", tcpData.Command1Str, err)
			}
		})
	case "newWebTaskCloseAllStopListen": //停止Mitm服务
		safeGo("cmd-StopMITMAll", func() {
			err := StopMITMByTaskIde("all")
			if err != nil {
				_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.handleCommand2-02"}, "", tcpData.Command1Str, err)
			}
		})
	case "httpReplay": //http重放
		safeGo("cmd-httpReplay", func() { httpReplay(conn, tcpData) })
	case "fingerTaskStart": //独立指纹识别任务：开始（GUI→控制器→节点，2026-10-23）
		fingerTaskStart(conn, tcpData)
	case "fingerTaskStop": //独立指纹识别任务：停止
		fingerTaskStop(conn, tcpData)
	case "stressTaskStart": //压力测试：控制器下发分片（2026-10-30）
		safeGo("cmd-stressTaskStart", func() { stressTaskStart(conn, tcpData) })
	case "stressTaskStop": //压力测试：停止分片
		safeGo("cmd-stressTaskStop", func() { stressTaskStop(conn, tcpData) })
	case "stressTaskPause": //压力测试：暂停/恢复分片
		safeGo("cmd-stressTaskPause", func() { stressTaskPause(conn, tcpData) })
	case "stressBwProbeStart": //压力测试：起压前带宽探测开始（上行发流+配合下行计数，2026-11-01）
		safeGo("cmd-stressBwProbeStart", func() { stressBwProbeStart(conn, tcpData) })
	case "stressBwDownData": //压力测试：带宽探测下行数据帧（计数）
		stressBwDownData(conn, tcpData)
	case "stressBwDownEnd": //压力测试：带宽探测下行结束
		stressBwDownEnd(conn, tcpData)
	case "fingerLibSync": //控制器下发全量指纹库（hash 校验不一致时）
		fingerLibSync(conn, tcpData)
	case "httpBrute": //爆破列表：开始（200 万级请求由节点协程池跑，结果分批回传，2026-10-05）
		safeGo("cmd-httpBrute", func() { httpBrute(conn, tcpData) })
	case "httpBrute-stop": //爆破列表：停止
		safeGo("cmd-httpBruteStop", func() { httpBruteStop(conn, tcpData) })
	case "httpBrute-pause": //爆破列表：暂停/继续（Paused=true/false）
		safeGo("cmd-httpBrutePause", func() { httpBrutePause(conn, tcpData) })
	case "httpBrute-dryrun": //爆破列表：链式试跑（3.506，样例值串行跑一遍步骤链并逐步回传）
		safeGo("cmd-httpBruteDryRun", func() { httpBruteDryRun(conn, tcpData) })
	case "mitmInterceptEnable": //GUI 开启/关闭 MITM 拦截（拦截数据包 tab，2026-09-29）
		safeGo("cmd-mitmInterceptEnable", func() { HandleMitmInterceptEnable(conn, tcpData) })
	case "mitmInterceptAction": //GUI 对被拦截数据包的放行/丢弃动作（2026-09-29）
		safeGo("cmd-mitmInterceptAction", func() { HandleMitmInterceptAction(conn, tcpData) })
	case "wsCloseConnection": //GUI 扫描URL>WebSocket 右键「主动断开」（2026-11-03）
		safeGo("cmd-wsCloseConnection", func() { HandleWsCloseConnection(conn, tcpData) })
	case "ReRequest": //重新请求URL
		safeGo("cmd-ReRequest", func() { ReRequest(conn, tcpData) })
	case "ctlReRequestHttpData": //收到控制器申请添加数据包到扫描节点里面
		AddHttpCapPack(conn, tcpData) //添加Http数据包到全局被动流量数组
	case "ctlReRequestHttpDataBatch": //收到控制器批量补包（2026-12-17，批量协议）
		AddHttpCapPackBatch(conn, tcpData)
	case "ctlReRequestWsData": //收到控制器申请添加websocket数据包到扫描节点里面
		AddWsCapPack(conn, tcpData) //添加websocket数据包到全局被动流量数组
	case "ctlReRequestWsDataBatch": //收到控制器批量补包（2026-12-17，批量协议）
		AddWsCapPackBatch(conn, tcpData)
	case "ctlReRequestSSEData": //收到控制器申请添加SSE数据包到扫描节点里面
		AddSSECapPack(conn, tcpData) //添加SSE数据包到全局被动流量数组
	case "ctlReRequestSSEDataBatch": //收到控制器批量补包（2026-12-17，批量协议）
		AddSSECapPackBatch(conn, tcpData)
	case "QueueTask": //收到一个扫描任务
		QueueTaskInit(conn, tcpData) //准备开始启动扫描任务
	case "SaveBatchAddUrlFile": //控制器发送远程批量添加URL文件数据完成
		fun.SaveBatchAddUrlFile(conn, tcpData)
	case "ctlReRequestHttpDataOK": //控制器发送远程HTTP被动流量数据完成
		safeGo("cmd-AddHttpCapPackOk", func() { AddHttpCapPackOk(conn, tcpData) })
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-12"}, "")
	case "autoCrawlAck": //控制器回执自动化爬虫结果（2026-09-20）
		AutoCrawlAck(conn, tcpData)
	case "GetTimeReconfirmVulnsResult": //控制器返回任务仍待复验的耗时对比漏洞（2026-10-22）
		scanVuln.HandleTimeReconfirmQueryResult(conn, tcpData)
	case "ctlReRequestWsDataOK": //控制器发送远程Ws被动流量数据完成
		safeGo("cmd-AddWsCapPackOk", func() { AddWsCapPackOk(conn, tcpData) })
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-13"}, "")
	case "ctlReRequestSSEDataOK": //控制器发送远程Ws被动流量数据完成
		safeGo("cmd-AddSSECapPackOk", func() { AddSSECapPackOk(conn, tcpData) })
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-12"}, "")
	case "modifyNode":
		nodeNameStr, _ := T.JsonGetByPath(tcpData.Data, "Data.nodeName", false)
		_ = conf.SetYaml("scan.NodeName", T.ToStr(nodeNameStr))
		fun.GetClientInfo()
	case "ctrlSetAvailable": //控制器停用/恢复节点（2026-09-05 引擎节点管理）
		var req struct {
			Available bool `json:"Available"`
		}
		_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &req)
		conf.GConf.Available.Store(req.Available)
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-14"}, "", req.Available)
	case "DeleteTaskClean": //控制器永久删除任务：清理节点内存与**磁盘任务日志**（2026-09-10；磁盘部分 2026-11-12 补）
		var cleanReq struct {
			TaskIde string `json:"TaskIde"`
		}
		_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &cleanReq)
		if cleanReq.TaskIde != "" {
			StopMitmInterceptByTaskIde(cleanReq.TaskIde) //放行并清理该任务挂起中的拦截包（2026-09-29）

			conf.L.Lock() //被动流量内存（HTTP/Websocket/SSE）
			if conf.GConf.PassiveTraffic != nil {
				delete(conf.GConf.PassiveTraffic, cleanReq.TaskIde)
			}
			conf.L.Unlock()

			conf.LTask.Lock() //运行中的任务配置与扫描进度
			delete(conf.GConf.TaskRun, cleanReq.TaskIde)
			conf.LTask.Unlock()

			// 磁盘任务日志：log/task/<TaskIde>/（2026-11-12 用户需求——任务彻底删除时端上
			// 日志一并删除；控制器侧收集副本 log/NodeLog/Task/... 同批清理，删除不丢数据）
			if err := conf.RemoveTaskLogDir(cleanReq.TaskIde); err != nil {
				conf.LogError(conf.LogOption{LangKey: "scan.TCPData-37", TargetUUID: tcpData.UUID}, "", cleanReq.TaskIde, err)
			}

			conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-15"}, "", cleanReq.TaskIde)
		}
	case "TaskLogDirAudit": //任务日志目录空闲对账回包（2026-11-12）：按控制器真值删残留目录
		HandleTaskLogDirAudit(tcpData)
	case "PurgedTasksList": //任务清理墓碑清单（2026-11-12）：删除本地 log/task/<TaskIde> 残留
		var listReq struct {
			Tasks []struct {
				TaskIde string `json:"TaskIde"`
			} `json:"Tasks"`
		}
		_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &listReq)
		removed := 0
		for _, t := range listReq.Tasks {
			if err := conf.RemoveTaskLogDir(t.TaskIde); err != nil {
				conf.LogError(conf.LogOption{LangKey: "scan.TCPData-37", TargetUUID: tcpData.UUID}, "", t.TaskIde, err)
				continue
			}
			removed++
		}
		if removed > 0 {
			conf.LogInfo(conf.LogOption{LangKey: "scan.TCPData-38", TargetUUID: tcpData.UUID}, "", removed, len(listReq.Tasks))
		}
	case "ctrlRestartNode": //控制器重启（2026-09-05 软重启，2026-09-06 改真进程重启）：spawn 新进程后退出自身
		fun.handleCtrlRestartNode()
	case "ctrlExitNode": //控制器退出进程（2026-09-06 引擎节点管理右键「退出进程」）：进程直接退出，需手动重启
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-16"}, "")
		os.Exit(0)
	case nodelog.CmdNodeLogList: //日志收集：控制器要本机日志清单（2026-09-22）
		NodeLogList(conn, tcpData)
	case nodelog.CmdNodeLogRead: //日志收集：控制器要日志内容（当天文件占用中也能读）
		NodeLogRead(conn, tcpData)
	case nodelog.CmdNodeLogDelete: //日志收集：控制器通知删除已收走的日志（**哈希一致才删**）
		NodeLogDelete(conn, tcpData)
	case nodelog.CmdTaskLogPull: //任务日志主动拉取（任务可能还在扫）：读出内容回控制器临时存储（2026-09-22）
		conf.TaskLogPull(conn, tcpData)
	case "AddVuln": //添加单个漏洞,编辑的漏洞也是直接进行覆盖
		fun.AddVuln(conn, tcpData)
	case "AddVulnZip": //添加POC多个漏洞,使用zip压缩,poc直接加密后再发送过来
		fun.AddZipVuln(conn, tcpData)
		ScanTask.GetAllVulnYaml() //获取全部Yaml漏洞
	case "PocSyncDelete": //方案A POC 同步（2026-09-07）：删除控制器已下线的本地 POC 并重载内存库
		fun.DeleteVulns(conn, tcpData)
	case "AddPluginPackage": //控制器下发插件包，扫描节点保存到 poc/plugin/<uuid>
		fun.AddPluginPackage(conn, tcpData)
	case "DeletePluginPackage": //控制器删除插件（本地删除广播 / 指纹对账补删）：删除 poc/plugin/<uuid> 并重载
		fun.DeletePluginPackage(conn, tcpData)
	case "AddPluginConfig": //控制器下发插件配置，扫描节点保存到 poc/plugin/<uuid>/plugin.config.json
		fun.AddPluginConfig(conn, tcpData)
	case "PluginCommand": //GUI 插件页 → 插件自定义指令（2026-10-22）：调用插件的 应用_OnPluginCommand
		fun.PluginCommand(conn, tcpData)
	case "QueryPluginHash": //控制器请求插件指纹对账（2026-09-26）：回报本地插件目录内容 hash
		fun.QueryPluginHash(conn, tcpData)
	case "ToolAuthConfirm": //GUI 确认插件外部工具授权结果（允许/拒绝）
		raw := string(tcpData.Data)
		if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
			raw = inner
		}
		if err := wasmApp.Manager.HandleToolAuthConfirm([]byte(raw)); err != nil {
			conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: ""}, "处理工具授权确认失败: %v", err)
		}
	case "PluginFsSandbox": //控制器下发「插件目录沙箱」注册表（全局白名单，管理员在 GUI 逐条授权）
		rawFs := string(tcpData.Data)
		if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
			rawFs = inner
		}
		if err := wasmApp.Manager.ApplyFsSandboxConfigJSON([]byte(rawFs)); err != nil {
			conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: ""}, "应用插件目录沙箱注册表失败: %v", err)
		}
	case "QueryToolAuthRequests": //GUI 接入后查询待授权工具清单（防启动消息过期丢失）
		wasmApp.Manager.RequestToolAuthToGUI()
	case "SetToolEnv": //GUI 下发 java/python 环境路径（外部工具执行用）
		fun.SetToolEnv(conn, tcpData)
	case "ModifyTaskStatus": //修改正在运行中的任务状态
		scanVuln.ModifyTaskType(conn, tcpData)
	case "ChangeLanguage": //用户修改界面语言
		ScanTask.ChangeLanguage(conn, tcpData)
	case "SetLogLevel": //控制器下发日志级别（开发者模式：debug 级日志实时推送 GUI，2026-10-09）
		ScanTask.SetLogLevel(tcpData)
	case "SetPassiveDays": //控制器下发"被动流量最大保存天数"（2026-10-09，被动流量超期清理）
		SetPassiveDaysCommand(tcpData)
	case "CleanPassiveTraffic": //控制器要求清掉某任务的被动流量缓存（超期 / 一次性任务扫描完成）
		CleanPassiveTrafficCommand(tcpData)
	case "LanguageInfo": //控制器回报当前语言：与本端保存的不一致就对齐（2026-09-22，见 CLAUDE.md 3.266）
		ScanTask.ApplyControllerLanguage(conn, tcpData)
	case "DelPathScanTemplate": //批量删除路径扫描模版
		DelPathScanTemplate(conn, tcpData)
	case "PathScanAllTpl": //收到一个完整的扫描默认模版
		PathScanAllTpl(conn, tcpData)
	case "DelPathScanDir": //删除默认模版目录
		DelPathScanDir()
	case "SaveDnsLogPluginConfig": //用户设置DNSLog配置
		_ = SaveDnsLogPluginConfig(tcpData.JsonCommandAndData.Data, tcpData.Command4Str)
	case "SaveScanFilterRules": //全局扫描过滤规则（扫描前门禁，2026-09-21）
		_ = SaveScanFilterRules(tcpData.JsonCommandAndData.Data, tcpData.Command4Str)
	case "SendHookRulesScanNodeList": //所有Hook规则
		HookRulesScanNodeList(tcpData.JsonCommandAndData.Data, tcpData.Command4Str)
	case "GetHookPacketDetail": //gui界面请求扫描节点发送某个Hook流量数据包
		GetHookPacketDetail(tcpData.JsonCommandAndData.Data, tcpData.Command4Str)
	case "VerifyVuln": //控制器下发漏洞验证请求，重新执行POC判断漏洞是否仍存在
		safeGo("cmd-VerifyVuln", func() { VerifyVuln(conn, tcpData) })
	case "RunGoPocTest": //GUI 调试运行 Go 热加载 POC（Go模板标签页）
		safeGo("cmd-RunGoPocTest", func() { RunGoPocTest(conn, tcpData) })
	case "TestHostProbe": //主机组件模板：探针实测（GUI「协议解析>测试」，2026-10-24）
		safeGo("cmd-TestHostProbe", func() { hostProbeTestCmd(conn, tcpData) })
	case "RunPocTest": //测试验证标签页统一运行（yaml/go）
		safeGo("cmd-RunPocTest", func() { RunPocTest(conn, tcpData) })
	case "AiBuiltinPayloads": //AI 派发：查询内置检测类型与 payload 清单（2026-09-17）
		safeGo("cmd-AiBuiltinPayloads", func() { AiBuiltinPayloads(conn, tcpData) })
	case "AiBuiltinDetect": //AI 派发：对给定请求跑一次内置检测（2026-09-17）
		safeGo("cmd-AiBuiltinDetect", func() { AiBuiltinDetect(conn, tcpData) })
	}
}

// handleCtrlRestartNode 处理控制器重启指令（2026-09-06 改真进程重启，与 AiAgent 3.9.26 对齐）
// 真进程重启：spawn 新进程（自身可执行文件 + 原参数）后退出旧进程——程序真正重启；
// spawn 失败回退为软重启（断开 TCP，由 StartTcp 自动重连重注册）。
func (fun *ScanFunClient) handleCtrlRestartNode() {
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-17"}, "")
	if restartSelfProcess() {
		return // 新进程已启动，旧进程即将退出
	}
	// 软重启回退
	restartRequested.Store(true)
	if conn := fun.GetTcpConn(); conn != nil {
		_ = conn.Close()
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-18"}, "")
}

// restartSelfProcess 启动自身可执行文件的新进程（成功后旧进程立即退出）
// 2026-09-06 加固：Windows 下子进程脱离父进程控制台与作业对象，stdio 重定向到日志文件——
// 父进程退出后（GoLand 等启动器结束运行会话/回收控制台管道）子进程不再受影响。
// 2026-09-07 再加固（多级降级）：GoLand 等启动器的作业对象可能不允许脱离
// （CREATE_BREAKAWAY_FROM_JOB 被拒 → Start 失败 → 之前直接回退软重启导致 PID 不变），
// 因此依次尝试：① 脱离作业对象 spawn；② 不脱离作业对象 spawn（DETACHED+新进程组）；
// ③ 换可执行文件候选路径重试；全部失败才回退软重启。启动失败返回 false 供调用方回退。
func restartSelfProcess() bool {
	// 候选可执行文件路径：GoLand 临时构建目录被重建后 os.Executable() 可能已失效
	exeCandidates := make([]string, 0, 2)
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeCandidates = append(exeCandidates, exe)
	}
	if len(os.Args) > 0 && os.Args[0] != "" {
		exeCandidates = append(exeCandidates, os.Args[0])
	}

	// 子进程标准流重定向到文件：脱离父进程控制台管道，重启后可在日志中查看新进程输出。
	// 文件名带 scan- 组件标识，与控制器/AiAgent 同目录时不会互相覆盖（见 confType.RestartChildLogPath）
	childLog := conf.RestartChildLogPath()
	_ = os.MkdirAll(conf.GetDIr()+"log", 0755)

	var lastErr error
	for _, exe := range exeCandidates {
		// 先尝试脱离作业对象（最干净）；作业不允许脱离时降级为不脱离重试
		for _, detachJob := range []bool{true, false} {
			cmd := buildRestartCmd(exe, childLog, detachJob)
			err := cmd.Start()
			if err == nil {
				conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-35"}, "", cmd.Process.Pid, childLog)
				os.Exit(0)
				return true
			}
			lastErr = err
		}
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-36"}, "", lastErr, exeCandidates)
	return false
}

// buildRestartCmd 组装重启子进程命令：stdio 重定向到 childLog（打开失败则不设置，子进程
// 输出进 null 设备），detachJob=true 时尝试脱离父进程作业对象（见 configDetachedProcess）。
func buildRestartCmd(exe, childLog string, detachJob bool) *exec.Cmd {
	cmd := exec.Command(exe, os.Args[1:]...)
	if detachJob {
		configDetachedProcess(cmd)
	} else {
		configDetachedNoJob(cmd)
	}
	if outFile, err := os.OpenFile(childLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644); err == nil {
		cmd.Stdout = outFile
		cmd.Stderr = outFile
	}
	cmd.Stdin = nil
	return cmd
}

// handleClientRegister 处理注册结果
func (fun *ScanFunClient) handleClientRegister(tcpData conf.TcpDataType) {
	if tcpData.Command2Str == "Success" {
		conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.handleClientRegister-01"}, "", "")
		LTcp.Lock()
		conf.GConf.TcpCoonOK = true
		LTcp.Unlock()

		// 注册成功后上报本机 MITM 根证书指纹（2026-09-23）：控制器据此核对
		// "本节点收到的根证书与控制器手上的是不是同一张"（多节点不一致是抓包时好时坏的根因）。
		safeGo("report-mitm-cert", func() { fun.ReportMitmCertStatus() })
	}
}

// handleHeartBeat 处理心跳响应
func (fun *ScanFunClient) handleHeartBeat(tcpData conf.TcpDataType) {
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-23"}, "")
	LTcp.Lock()
	conf.GConf.HeartServerData = string(tcpData.Data)
	LTcp.Unlock()
}
