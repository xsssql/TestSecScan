package scanFun

//扫描节点-扫描引擎
import (
	conf "github.com/TestSecScanClient/confType"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// MITMProxyEngine MITM代理引擎
type MITMProxyEngine struct {
	proxy           *proxy.Proxy
	client          *http.Client
	scanClient      *ScanFunClient
	isRunning       bool                      // 是否正在运行
	stopChan        chan bool                 // 停止信号通道
	startAt         time.Time                 // 启动时间
	controllerPort  string                    // 对应的控制器端口
	mitmListenPort  int                       // MITM内部监听端口（仅回环，不对外）
	gatewayPort     int                       // 对外的多协议网关端口（用户填的"扫描节点代理端口"）
	downstreamProxy string                    // 下游代理地址
	taskIde         string                    // 绑定的任务ID（注册表键）
	gatewayListener net.Listener              // 网关的TCP监听器，用于关闭
	gatewayDialAddr string                    // 网关的本机回环地址，shared 模式由节点自己回连多协议网关
	taskConfig      conf.NewWebScanTaskConfig //随任务配置进行更新
	taskConfigMu    sync.RWMutex              // 保护并发读写
}

// currentTaskConfig 取本实例"启动时随任务下发"的配置（拷贝返回，调用方随便改）。
//
// 为什么按实例取而不是按控制器端口全局查表（2026-10-20 修复）：同一台节点上多个任务
// 共用同一个控制器端口（GUI 默认 8899，且 auto/local 模式下该填写框根本不显示）时，
// 全局表项会被**后启动的任务覆盖**；先前那个仍在跑的实例抓到包就会带上**别的任务**的
// TaskIde，GUI 按 TaskIde 过滤（NewWebTask.vue：不匹配整条丢弃）⇒「扫描URL」恒空。
func (e *MITMProxyEngine) currentTaskConfig() conf.NewWebScanTaskConfig {
	if e == nil {
		return conf.NewWebScanTaskConfig{}
	}
	e.taskConfigMu.RLock()
	defer e.taskConfigMu.RUnlock()
	return e.taskConfig
}

// setTaskConfig 更新本实例的任务配置（重启/下发新配置时调用）
func (e *MITMProxyEngine) setTaskConfig(cfg conf.NewWebScanTaskConfig) {
	if e == nil {
		return
	}
	e.taskConfigMu.Lock()
	e.taskConfig = cfg
	e.taskConfigMu.Unlock()
}

// 多MITM实例管理器：**TaskIde -> MITM引擎实例**（2026-10-20 起）。
//
// 历史（≤2026-10-19）：键是"控制器代理端口"。两个后果都被真机踩到：
//  1. 同一节点上第二个任务启动时直接 `map[key] = engine` **覆盖**表项，前一个实例成了
//     野实例 —— 既不进表（任何停止指令都找不到它），它的两个监听端口也永远被占着；
//  2. 野实例/新实例共用同一个键 ⇒ 抓包归属的任务随机漂移。
//
// 现在键=TaskIde：一个任务一个实例（重复启动同任务走"重启"语义，见 MitmStart），
// 端口冲突一律显式报错，不覆盖、不遗留。
var (
	mitmEngines     = make(map[string]*MITMProxyEngine)
	mitmEnginesLock sync.RWMutex
)

// ==================== 专用隧道模式（Solution B）====================

// GetNewWebScanTaskConfig 按控制器端口查任务配置（兼容旧调用路径）。
//
// ⚠️ 已不用于 addon 回调（改走 MitmAddon.currentTaskConfig，见该函数说明）：
// 这里查表命中的是"最后启动的那个实例"，多任务共用控制器端口时会串号。
// 缺键时返回零值而不是 panic —— 旧实现在键不存在时 `engineMap.taskConfig` 空指针崩溃，
// 而 addon 回调被 recoverPanic 兜住后表现为"抓包静默消失"，很难排查。
func GetNewWebScanTaskConfig(controllerPort string) conf.NewWebScanTaskConfig {
	engine := mitmEngineByControllerPort(controllerPort)
	if engine == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmEngine-01"}, "", controllerPort)
		return conf.NewWebScanTaskConfig{}
	}
	return engine.currentTaskConfig()
}

// mitmEngineByTaskIde 按任务取实例（不存在返回 nil）
func mitmEngineByTaskIde(taskIde string) *MITMProxyEngine {
	if taskIde == "" {
		return nil
	}
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	return mitmEngines[taskIde]
}

// mitmEngineByControllerPort 按控制器端口取实例（精确匹配，其次按端口后缀匹配）
func mitmEngineByControllerPort(controllerPort string) *MITMProxyEngine {
	if controllerPort == "" {
		return nil
	}
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()

	for _, engine := range mitmEngines {
		if engine != nil && engine.controllerPort == controllerPort {
			return engine
		}
	}
	// 历史行为：controllerPort 可能是 "8899"，而引擎存的是 "0.0.0.0:8899"
	portSuffix := ":" + controllerPort
	for _, engine := range mitmEngines {
		if engine != nil && strings.HasSuffix(engine.controllerPort, portSuffix) {
			return engine
		}
	}
	return nil
}

// mitmPortOwner 判断端口是否被本节点自己的实例占着：
// 返回 (占用者任务, 端口角色)，role 为 "gateway"（对外网关）或 "internal"（内部代理）；
// 没有占用者时返回 ("", "")。
func mitmPortOwner(port int) (string, string) {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	for _, engine := range mitmEngines {
		if engine == nil {
			continue
		}
		if engine.gatewayPort == port {
			return engine.taskIde, "gateway"
		}
		if engine.mitmListenPort == port {
			return engine.taskIde, "internal"
		}
	}
	return "", ""
}

// mitmBusyPorts 收集本节点所有实例正在用的端口（网关 + 内部），用于挑内部端口时避让
func mitmBusyPorts() map[int]bool {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	busy := make(map[int]bool, len(mitmEngines)*2)
	for _, engine := range mitmEngines {
		if engine == nil {
			continue
		}
		if engine.gatewayPort > 0 {
			busy[engine.gatewayPort] = true
		}
		if engine.mitmListenPort > 0 {
			busy[engine.mitmListenPort] = true
		}
	}
	return busy
}

// ==================== WebSocket ====================

// ==================== 工具函数 ====================

func isPrintableBytes(data []byte) bool {
	for _, b := range data {
		if b < 32 && b != 9 && b != 10 && b != 13 {
			return false
		}
	}
	return true
}

// ==================== 旧隧道模式（兼容）====================
