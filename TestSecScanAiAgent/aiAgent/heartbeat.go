package aiAgent

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// heartbeat —— AiAgent 心跳采集与上报（2026-08-29 阶段4 P4-T2）
// ============================================================================
// 数据流：
//   StartHeartbeat（10s 周期）→ sampler.Sample() → 组装 AiHeartbeatReport
//   → sendHeartbeatFn（默认走 conf.Call.SendTcpDataJson，目标 controller）
// 设计要点：
//   - sampler 接口可注入：测试用 mock；运行时按 OS 选 systemSampler；
//   - sendHeartbeatFn 全局可注入：测试时替换捕获；
//   - Manager.Stats() 提供 RunningTasks / TotalTasks 实时计数；
//   - 启动立即发一次（避免 10s 内看不到节点）。
// ============================================================================

// HeartbeatSampler 采样器接口（测试时 mock 注入）
type HeartbeatSampler interface {
	Sample() (cpuPercent, memPercent float64, memUsedMB, memTotalMB int64, err error)
}

// sendHeartbeatFn 全局注入点（测试时替换）；默认实现走 conf.Call.SendTcpDataJson
var sendHeartbeatFn = func(r conf.AiHeartbeatReport) {
	if conf.Call.SendTcpDataJson != nil {
		// 目标为控制器：Command3Str="" 让 TcpClient 走"广播"路由回控制器
		_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdHeartbeat, "controller", "", conf.AiCmdHeartbeat, r)
	}
}

// agentVersion 心跳上报里带的版本号。
//
// 2026-09-25 修正：此前这里是独立硬编码的 "0.1.0-p4"，与注册上报的 "1.0.0" 互相矛盾
// （节点列表显示 1.0.0，心跳里是 0.1.0-p4）—— 自动升级以版本号为判定输入，两个值会让判断失真。
// 现在统一取 conf.Version（唯一来源 + 支持编译期 -ldflags 注入，见 confType/Version.go）。
var agentVersion = conf.Version

// sampler 进程级单例（Windows 走进程时间差分，Linux/Mac 走 /proc 差分）
var (
	samplerOnce   sync.Once
	globalSampler HeartbeatSampler
)

// SetGlobalSampler 注入自定义 sampler（测试用）
func SetGlobalSampler(s HeartbeatSampler) {
	samplerOnce.Do(func() {}) // 标记已初始化
	globalSampler = s
}

func getSampler() HeartbeatSampler {
	samplerOnce.Do(func() {
		globalSampler = newSystemSampler()
	})
	return globalSampler
}

// StartHeartbeat 启动心跳上报循环；返回 stop 函数（可多次调用，幂等）
// interval=10s 推荐；overrideSampler 可选（nil=使用系统采样器）
func StartHeartbeat(nodeUUID, nodeName string, interval time.Duration, overrideSampler ...HeartbeatSampler) (stop func()) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	var sampler HeartbeatSampler
	if len(overrideSampler) > 0 && overrideSampler[0] != nil {
		sampler = overrideSampler[0]
	} else {
		sampler = getSampler()
	}

	var counter atomic.Int64
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		// 启动立即发一次（避免 10s 内看不到节点）
		sendOnce(sampler, nodeUUID, nodeName, &counter)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				sendOnce(sampler, nodeUUID, nodeName, &counter)
			}
		}
	}()
	return cancel
}

// sendOnce 单次心跳：采样 + 拼装 + 发送；任何错误静默忽略（不阻断主流程）
func sendOnce(s HeartbeatSampler, uuid, name string, counter *atomic.Int64) {
	if s == nil {
		return
	}
	cpu, mem, used, totalMem, err := s.Sample()
	if err != nil {
		return // 采样失败不发心跳
	}
	// 拉取 Manager 实际计数
	running, total := getManagerStats()
	counter.Store(int64(running))
	sendHeartbeatFn(conf.AiHeartbeatReport{
		NodeUUID:     uuid,
		NodeName:     name,
		CpuPercent:   cpu,
		MemPercent:   mem,
		MemUsedMB:    used,
		MemTotalMB:   totalMem,
		RunningTasks: running,
		TotalTasks:   total,
		Goroutines:   runtime.NumGoroutine(),
		SentAt:       time.Now().UnixMilli(),
		AgentVersion: agentVersion,
	})
}

// getManagerStats 全局可注入（测试时 mock）
var getManagerStats = func() (running, total int) {
	return Manager.RunningSessions(), Manager.TotalSessions()
}
