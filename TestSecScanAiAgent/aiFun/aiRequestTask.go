package aiFun

import (
	"time"

	"github.com/AiAgent/aiAgent"
	conf "github.com/AiAgent/confType"
)

// ============================================================================
// AiAgentRequestTaskLoop —— 节点空闲时主动向控制器拉取 AI 渗透任务（2026-08-30 新增）
// ============================================================================
// 复用扫描节点 RequestTask 的 pull-based 调度模式：节点空闲（RunningSessions < MaxConcurrency）
// 时每 60 秒主动发一次 RequestAiTask 给控制器，控制器从所有未分析漏洞中按等级降序
// 挑一条下发到本节点（AgentUUID 固定本节点），与 GUI 手动触发和 SaveScanVuln 后即时触发
// （只对 rank=4 严重）共用同一条 startAiTask 路径，HasRunningAiTaskByVuln 去重。
//
// 拉取后不期待响应：控制器无候选会静默不响应（避免日志刷屏）；有候选则异步 startAiTask
// 后通过 AiPentestTask 推回本节点，走现有 handlePentestTask 分支。
// ============================================================================

// aiRequestTaskLogInterval 发送失败时的日志节流间隔（避免断网/控制器重启期间日志刷屏）
const aiRequestTaskLogInterval = 5 * time.Minute

// AiAgentRequestTaskLoop AiAgent 节点空闲轮询协程
// 参数 interval 推荐 60s（AI 任务比扫描重，60s 是合理折中；扫描节点是 ~30s）。
// 进程生命周期内常驻；由 main.go 在启动 TCP 客户端前/后 go 启动。
func AiAgentRequestTaskLoop(client *AiFunClient, interval time.Duration) {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var lastLogAt time.Time
	for range ticker.C {
		// 0. 节点可用性（2026-09-05 引擎节点管理）：被控制器停用时退出运行——
		//    不再主动请求任务扫描，直到控制器下发恢复（ctrlSetAvailable{Available:true}）
		if !conf.GConf.Available.Load() {
			continue
		}

		// 1. 空闲判定：RunningSessions() < MaxConcurrency 才拉取
		running := aiAgent.Manager.RunningSessions()
		maxConc := getMaxConcurrency()
		if running >= maxConc {
			continue // 满载不拉
		}

		// 2. TCP 连接就绪检查（断线期间不发送，由 StartTcp 30s 重连恢复）
		if client.GetTcpConn() == nil {
			continue
		}

		// 3. 发送 RequestAiTask（不期待响应，控制器无候选会静默）
		//    载荷随行本地上报的全局扫描过滤规则指纹（2026-09-21）：控制器比对不一致
		//    会在派发任务前先重传规则，即"每次任务扫描前的 hash 比对门禁"。
		//    字段名 ScanFilterHash 与控制器 common.ScanFilterSyncCheck 逐字镜像。
		conf.LogDebug(conf.LogOption{LangKey: "aiFun.RequestTask-01"}, "", running, maxConc)
		payload := map[string]string{"ScanFilterHash": aiAgent.ScanFilterHash()}
		err := client.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdRequestAiTask, "", "", conf.AiCmdRequestAiTask, payload)
		if err != nil {
			now := time.Now()
			if now.Sub(lastLogAt) > aiRequestTaskLogInterval {
				conf.LogDebug(conf.LogOption{LangKey: "ai.aiRequestTask-01"}, "", err)
				lastLogAt = now
			}
		}
	}
}

// getMaxConcurrency 读取当前 AI 配置中的并发上限（取不到默认 2）
func getMaxConcurrency() int {
	cfg := aiAgent.Manager.GetConfig()
	if cfg.Agent.MaxConcurrency > 0 {
		return cfg.Agent.MaxConcurrency
	}
	return 2
}
