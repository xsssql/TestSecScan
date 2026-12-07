package scanFun

// ============================================================================
// HostScanRate.go —— 主机扫描发包限速与探测参数（2026-10-28）
//
// 需求（GUI 主机扫描模板配置新增）：最大重试次数（默认 2）、节点最大发包速率
// （默认 8000 包/秒）、任务最大发包速率、探测超时（默认 15 秒）。
//
// 两级令牌桶：
//   · 节点级（hostScanNodeRate）：本节点所有主机扫描任务共享；取活跃任务配置的**最大值**
//     （一个任务配得低，不应把并发跑着的其他任务一起掐死；没有活跃任务时回落默认 8000）；
//   · 任务级（hostScanTaskRates）：仅该任务生效，TaskMaxPPS=0 表示不单独限制。
//
// 取令牌的调用点：SYN 发包、ARP 请求、TCP Connect 每次拨号（三者都按"一次探测=一个包"计）。
// 服务识别/Banner 抓取/弱口令尝试不发包限速（数量取决于开放端口数，不是扫描速率的主因）。
// ============================================================================

import (
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// 探测参数默认值（HostScanConf 字段为 0 时的兜底，与控制器 NormalizeHostScanTask 同口径）
const (
	hostScanDefaultMaxRetries   = 2
	hostScanDefaultNodeMaxPPS   = 8000
	hostScanDefaultProbeTimeout = 15 * time.Second
)

// hostScanPacketOpts 单次主机扫描任务的探测参数（端口阶段与 ARP 探测共享）。
type hostScanPacketOpts struct {
	timeout time.Duration // 单主机探测总窗口（SYN 含重试；ARP 另受 3s 上限约束）
	retries int           // 最大重试次数（0=不重试）
	nodePPS int           // 节点级限速（日志展示用）
	taskPPS int           // 任务级限速（0=不单独限制，日志展示用）
	acquire func() bool   // 发包闸门：取到令牌返回 true；任务停止返回 false
	stopped func() bool   // 任务停止/暂停只读探测（不消耗令牌）
}

// hostScanRateBucket 令牌桶（1 令牌 = 1 次发包；burst 为 20ms 的量，兼顾短突发与限速精度）。
type hostScanRateBucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newHostScanRateBucket(pps int) *hostScanRateBucket {
	b := &hostScanRateBucket{}
	b.setRate(pps)
	return b
}

func (b *hostScanRateBucket) setRate(pps int) {
	if pps <= 0 {
		pps = hostScanDefaultNodeMaxPPS
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rate = float64(pps)
	burst := float64(pps) / 50
	if burst < 1 {
		burst = 1
	}
	if burst > 10000 {
		burst = 10000
	}
	b.burst = burst
	if b.last.IsZero() {
		b.last = time.Now()
		b.tokens = burst
	}
	if b.tokens > burst {
		b.tokens = burst
	}
}

// wait 阻塞直到取到 1 个令牌；stop 返回 true 时立即放弃（任务被停止/暂停）。
func (b *hostScanRateBucket) wait(stop func() bool) bool {
	for {
		if stop != nil && stop() {
			return false
		}
		b.mu.Lock()
		now := time.Now()
		if b.last.IsZero() {
			b.last = now
			b.tokens = b.burst
		}
		if b.rate <= 0 {
			b.mu.Unlock()
			return true
		}
		b.tokens += now.Sub(b.last).Seconds() * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
		b.last = now
		if b.tokens >= 1 {
			b.tokens--
			b.mu.Unlock()
			return true
		}
		need := (1 - b.tokens) / b.rate
		b.mu.Unlock()

		d := time.Duration(need * float64(time.Second))
		if d < time.Millisecond {
			d = time.Millisecond
		}
		// 分段睡：令牌补充后立刻能被其他协程取走，同时及时响应停止信号
		if d > 200*time.Millisecond {
			d = 200 * time.Millisecond
		}
		time.Sleep(d)
	}
}

// hostScanNodeRate 节点级限速：活跃任务配置的 NodeMaxPPS 取最大值作为节点桶速率。
type hostScanNodeRate struct {
	mu     sync.Mutex
	bucket *hostScanRateBucket
	tasks  map[string]int
}

var hostScanNodePPS = &hostScanNodeRate{
	bucket: newHostScanRateBucket(hostScanDefaultNodeMaxPPS),
	tasks:  map[string]int{},
}

// register 任务开始时登记其 NodeMaxPPS（<=0 视为默认 8000）。
func (n *hostScanNodeRate) register(taskIde string, pps int) {
	if pps <= 0 {
		pps = hostScanDefaultNodeMaxPPS
	}
	n.mu.Lock()
	n.tasks[taskIde] = pps
	max := hostScanDefaultNodeMaxPPS
	for _, v := range n.tasks {
		if v > max {
			max = v
		}
	}
	n.bucket.setRate(max)
	n.mu.Unlock()
}

// unregister 任务结束时注销；剩余活跃任务重新计算节点桶速率。
func (n *hostScanNodeRate) unregister(taskIde string) {
	n.mu.Lock()
	delete(n.tasks, taskIde)
	max := hostScanDefaultNodeMaxPPS
	for _, v := range n.tasks {
		if v > max {
			max = v
		}
	}
	n.bucket.setRate(max)
	n.mu.Unlock()
}

func (n *hostScanNodeRate) acquire(stop func() bool) bool {
	return n.bucket.wait(stop)
}

// 任务级令牌桶（TaskMaxPPS>0 才创建）
var hostScanTaskRates = struct {
	mu sync.Mutex
	m  map[string]*hostScanRateBucket
}{m: map[string]*hostScanRateBucket{}}

func hostScanTaskBucket(taskIde string, pps int) *hostScanRateBucket {
	hostScanTaskRates.mu.Lock()
	defer hostScanTaskRates.mu.Unlock()
	b := hostScanTaskRates.m[taskIde]
	if b == nil {
		b = newHostScanRateBucket(pps)
		hostScanTaskRates.m[taskIde] = b
	}
	return b
}

func releaseHostScanTaskBucket(taskIde string) {
	hostScanTaskRates.mu.Lock()
	delete(hostScanTaskRates.m, taskIde)
	hostScanTaskRates.mu.Unlock()
}

// acquireHostScanSend 一次发包前取令牌（先任务级、后节点级）。
func acquireHostScanSend(taskIde string, taskPPS int, stop func() bool) bool {
	if taskPPS > 0 {
		if !hostScanTaskBucket(taskIde, taskPPS).wait(stop) {
			return false
		}
	}
	return hostScanNodePPS.acquire(stop)
}

// newHostScanPacketOpts 由任务配置构造探测参数并登记节点级限速。
func newHostScanPacketOpts(hs *conf.HostScanConf, taskIde string) *hostScanPacketOpts {
	retries := hostScanDefaultMaxRetries
	nodePPS := hostScanDefaultNodeMaxPPS
	taskPPS := 0
	timeout := hostScanDefaultProbeTimeout
	if hs != nil {
		if hs.MaxRetries > 0 {
			retries = hs.MaxRetries
		}
		if hs.NodeMaxPPS > 0 {
			nodePPS = hs.NodeMaxPPS
		}
		if hs.TaskMaxPPS > 0 {
			taskPPS = hs.TaskMaxPPS
		}
		if hs.ProbeTimeout > 0 {
			timeout = time.Duration(hs.ProbeTimeout) * time.Second
		}
	}
	if retries > 10 {
		retries = 10
	}
	if nodePPS > 1000000 {
		nodePPS = 1000000
	}
	hostScanNodePPS.register(taskIde, nodePPS)
	return &hostScanPacketOpts{
		timeout: timeout,
		retries: retries,
		nodePPS: nodePPS,
		taskPPS: taskPPS,
		acquire: func() bool {
			return acquireHostScanSend(taskIde, taskPPS, func() bool { return hostScanStopped(taskIde) })
		},
		stopped: func() bool { return hostScanStopped(taskIde) },
	}
}

// releaseHostScanRate 任务结束清理（节点级登记 + 任务级桶），避免长跑进程里 map 增长。
func releaseHostScanRate(taskIde string) {
	hostScanNodePPS.unregister(taskIde)
	releaseHostScanTaskBucket(taskIde)
}
