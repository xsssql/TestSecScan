package scanFun

// MitmSelfHeal.go —— 被动代理实例的健康检查与按需自愈（2026-12-14）
//
// 背景（用户报障，内网复现多次）：
//  1. 「偶发 502」：点「启动」后浏览器有时候一段时间打不开站点，反复「停止 → 启动」几次又正常；
//  2. 「跨夜失真」：点完启动离开，第二天回来面板仍显示「停止监听」按钮（=正在监听），
//     但浏览器把代理指过来实际不可用。
//
// 两条现象的共同根因是**节点的监听实例与"面板显示的状态"之间没有任何一致性校验**：
//   · 启动流程里有固定 `time.Sleep(1s)` 就当就绪（已改为等待 Start() 真正返回，见 createMITMInstance）；
//   · 节点实例在机器休眠/网络重置/内部代理中止后可能"注册表里还在、端口已经不可达"，
//     而没有任何东西会去发现并修好它。
//
// 本文件提供：
//   - HandleMitmHealthCheck：控制器/GUI 主动询问某任务实例是否真的可用；
//   - 不可用则按任务配置**原地重建**（自愈），重建结果原样回执；
//   - 重建时沿用原网关端口，浏览器上的代理设置不需要用户改。
//
// 协议（TCP 二级指令 mitmHealthCheck，与 newWebTaskStartListen 同链路）：
//   请求 Data：NewWebScanTaskConfig（至少含 TaskIde / ScanNodeMitmProxyPort）
//   回执 Command2：mitmHealthCheckResult
//        { TaskIde, Healthy, Repaired, GatewayPort, Alive, Message }

import (
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// mitmHealthRepairCooldown 同一任务两次"按需重建"之间的最小间隔。
//
// 为什么要冷却：GUI 轮询状态 / 用户连点启动都会触发健康检查。若实例因端口被外部程序占用
// 而必然起不来，没有冷却就会变成"每 30 秒重建一次、每 30 秒失败一次"的日志风暴。
// 冷却期内只回报健康状态（Healthy=false），不再尝试重建。
const mitmHealthRepairCooldown = 30 * time.Second

var (
	lastMitmRepairAt = make(map[string]time.Time)
	// mitmRepairMu 保护 lastMitmRepairAt：健康检查可能被多个 GUI 并发触发
	mitmRepairMu sync.Mutex
)

// mitmHealthResult 健康检查回执
type mitmHealthResult struct {
	TaskIde     string `json:"TaskIde"`
	Healthy     bool   `json:"Healthy"`     // 检查结束时实例是否可用（自愈成功也算 true）
	Repaired    bool   `json:"Repaired"`    // 本次是否执行了重建
	GatewayPort int    `json:"GatewayPort"` // 实例当前对外的网关端口（0=无实例）
	Alive       bool   `json:"Alive"`       // 检查前是否存活（便于区分"本来就好的"与"修好的"）
	Message     string `json:"Message"`
}

// HandleMitmHealthCheck 处理 mitmHealthCheck 指令：检查并在必要时自愈，然后回执发起方。
func (fun *ScanFunClient) HandleMitmHealthCheck(conn net.Conn, tcpData conf.TcpDataType) {
	var task conf.NewWebScanTaskConfig
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &task); err != nil || task.TaskIde == "" {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmHealth-05"}, "",
			string(tcpData.JsonCommandAndData.Data), err)
		replyMitmHealth(tcpData, mitmHealthResult{Message: "invalid mitmHealthCheck payload"})
		return
	}

	res := checkAndHealMitmInstance(fun, task)

	// 回执走 SendTcpDataJson（{CommandA,Data} 两层包裹，见 AGENTS.md）：与开关类指令同口径，
	// 控制器 relayData 通道按 Command3 原样转给发起 GUI。
	if err := fun.SendTcpDataJson(conn, "relayData", "mitmHealthCheckResult", tcpData.Command4Str, "", "mitmHealthCheckResult", res); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmHealth-06"}, "", task.TaskIde, err)
	}
}

// checkAndHealMitmInstance 检查任务实例；不可用时按配置重建（带冷却）。
func checkAndHealMitmInstance(fun *ScanFunClient, task conf.NewWebScanTaskConfig) mitmHealthResult {
	res := mitmHealthResult{TaskIde: task.TaskIde}

	engine := mitmEngineByTaskIde(task.TaskIde)
	if engine != nil {
		res.GatewayPort = engine.gatewayPort
	}
	// 存活判定：网关 listener 在 + isRunning + 端口可拨通（见 mitmEngineAlive）
	if engine != nil && mitmEngineAlive(engine) {
		res.Healthy = true
		res.Alive = true
		res.Message = "alive"
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHealth-01"}, "", task.TaskIde, engine.gatewayPort)
		return res
	}

	// 走到这里：没有实例，或者实例"注册表里还在、实际端口已死"。
	// 后者的旧实现会让之后每一次「启动」都走"同任务重复启动 = 重启"，但重启前把旧实例
	// 关掉再起，仍有很长的不可用窗口；这里直接把僵尸实例摘掉再重建，链路更短。
	if engine != nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmHealth-02"}, "", task.TaskIde, engine.gatewayPort)
		if err := stopMitmEngine(engine); err != nil {
			conf.LogError(conf.LogOption{LangKey: "scan.MitmHealth-07"}, "", task.TaskIde, err)
		}
	}

	if !mitmRepairAllowed(task.TaskIde) {
		res.Message = "repair cooling down"
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHealth-04"}, "", task.TaskIde)
		return res
	}
	markMitmRepair(task.TaskIde)

	// 重建：按任务配置重启。网关端口优先沿用"当前配置"，配置里没有时退回原实例端口，
	// 保证浏览器上配置的代理地址在自愈前后不变。
	cfg := task
	if cfg.ScanNodeMitmProxyPort == "" && res.GatewayPort > 0 {
		cfg.ScanNodeMitmProxyPort = fmt.Sprintf("%d", res.GatewayPort)
	}
	if cfg.TaskIde == "" {
		res.Message = "empty TaskIde"
		return res
	}

	res.Repaired = true
	if err := fun.InitMITMProxy(cfg); err != nil {
		res.Message = err.Error()
		conf.LogError(conf.LogOption{LangKey: "scan.MitmHealth-03"}, "", task.TaskIde, cfg.ScanNodeMitmProxyPort, err)
		return res
	}
	// 重建成功后转发协程可能已被停掉（stopForwardTrafficIfIdle 在无实例时会关闭），补起来
	startForwardTrafficIfNeeded(cfg)

	if rebuilt := mitmEngineByTaskIde(task.TaskIde); rebuilt != nil {
		res.GatewayPort = rebuilt.gatewayPort
		res.Healthy = mitmEngineAlive(rebuilt)
	}
	res.Message = "repaired"
	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmHealth-08"}, "", task.TaskIde, res.GatewayPort, res.Healthy)
	return res
}

// mitmRepairAllowed 冷却判定：只有"因失活而重建"才进冷却。
// 正常启动（createMITMInstance）不写这张表，所以刚起的实例不会挡住后续真正的自愈。
func mitmRepairAllowed(taskIde string) bool {
	mitmRepairMu.Lock()
	defer mitmRepairMu.Unlock()
	last, ok := lastMitmRepairAt[taskIde]
	if !ok {
		return true
	}
	return time.Since(last) >= mitmHealthRepairCooldown
}

func markMitmRepair(taskIde string) {
	mitmRepairMu.Lock()
	lastMitmRepairAt[taskIde] = time.Now()
	mitmRepairMu.Unlock()
}

// startForwardTrafficIfNeeded 确保被动流量转发协程在跑（StartForwardTraffic 自身幂等）
func startForwardTrafficIfNeeded(task conf.NewWebScanTaskConfig) {
	if conf.GConf.ChanStop.CapMapStopChan != nil {
		return
	}
	safeGo("forward-traffic-heal", func() { StartForwardTraffic(task) })
}

// replyMitmHealth 组装并发送健康检查回执（payload 非法时的兜底）
func replyMitmHealth(tcpData conf.TcpDataType, res mitmHealthResult) {
	_ = conf.Call.SendTcpDataJson(nil, "relayData", "mitmHealthCheckResult", tcpData.Command4Str, "", "mitmHealthCheckResult", res)
}
