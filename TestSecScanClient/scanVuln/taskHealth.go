package scanVuln

// ============================================================
// 任务健康监测与自适应并发（2026-10-20 首版，2026-10-21 重构）
// ============================================================
//
// 用户需求（原文要点）：
//   "如果扫描任务里面的域名比较少的时候，比如说少于 100 个域名的时候，如果同一个域名连续失败 …
//    需要自动调整并发量，比如用户设置的并发量是 10，当同一个域名连续请求错误无法访问超过 15 次则
//    自动降低并发量为原来的一半，然后等待 60 秒；并发量调低以后又出现无法访问的时候又降低并发量 …
//    如果又出现无法访问则将任务挂起，然后每 5 分钟探测一次 …
//    最好可以增加一个智能探测就是定时探测服务响应速度，如果服务响应速度超过基准的 3 倍就应该
//    开始自动降低并发量，避免把目标扫描挂的问题"
//
// 2026-10-21 二次修正（用户明确）：
//   1. 单条 POC 的超时/5xx 不代表目标不可用 —— 失败只统计**传输层错误/429**；
//   2. 降级前必须做**至少 3 轮、每轮间隔 2 秒**的目标存活确认，任一轮成功即不降级；
//   3. 延迟基准**必须是固定的原始请求包**，不能拿 POC 检测请求当基准；
//   4. 原始包要**随机抽取 3-5 个接口**并取中位数，避免抽到一个很慢的接口把任务一直卡在门控里；
//   5. 延迟阈值 = max(3 × 基准, 6 秒)；响应变慢只降并发，**绝不挂起**。
//
// 设计要点：
//  1. **只对域名数 < 100 的任务生效**，且受任务级开关「智能调节线程」控制（2026-10-21）：
//     关闭后不创建健康监测器，任务始终使用用户设置的固定并发（不降级、不挂起）；
//  2. 连续失败按**域名**独立计数；15 次 → 先做多轮原始包存活确认 → 确认失败才降并发；
//     折半 10→5→3→2；2 再触发则挂起，每 5 分钟用原始包探测恢复；
//  3. 延迟监测独立协程：每 10 秒请求同一组原始包，最近一轮中位数超过阈值连续 3 轮
//     （约 30 秒）才降并发；任一轮有响应即说明目标可访问；
//  4. 降并发/挂起/恢复/逐步回升都会上报控制器（TaskThrottleReport），GUI 任务列表显示「并发数」；
//  5. **逐步恢复**（2026-10-21 新增）：降并发后若目标持续正常（连续 3 轮原始包探测都低于阈值，
//     约 30 秒），并发按 max(1, 原始并发/10) 的步长逐级回升，直到用户设置的原始并发为止；
//     任一轮探测变慢/无响应或再次降级都会清零恢复计数，避免在目标抖动时反复冲高。
//
// 并发闸门分两层：
//   - Acquire/Release 围绕"一个 POC 作业"执行，控制同时在跑的作业数（与用户并发量语义一致）；
//   - WaitIfPaused 在每次 HTTP 请求前检查：暂停/挂起期间**连作业内部**也不再发包。

import (
	"context"
	"math"
	"math/rand"
	"net"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	T "github.com/xsssql/tools/tools"
)

const (
	// adaptiveDomainLimit 启用自适应并发的域名数上限（用户口径：少于 100 个域名）。
	adaptiveDomainLimit = 100
	// domainFailureThreshold 同一域名连续失败多少次触发一次目标存活确认（用户口径：15 次）。
	domainFailureThreshold = 15
	// degradeCooldown 每次降并发后的暂停时长（用户口径：60 秒）。
	degradeCooldown = 60 * time.Second
	// suspendProbeInterval 任务挂起后的探测间隔（用户口径：5 分钟）。
	suspendProbeInterval = 5 * time.Minute
	// latencySlowFactor 延迟阈值倍数（3 倍基准）。
	latencySlowFactor = 3.0
	// latencyMinSlowMs 延迟判定阈值的绝对下限（毫秒）。
	//
	// 用户口径（2026-10-21）："3 倍不满足 6 秒的时候按 6 秒计算，如果 3 倍大于 6 秒就按 3 倍计算"
	//   threshold = max(baseline * 3, 6000ms)
	latencyMinSlowMs = 6000.0
	// latencyBreachesToDegrade 连续多少轮原始包探测超阈值才降并发（约 30 秒）。
	latencyBreachesToDegrade = 3
	// latencyProbeInterval 延迟健康探测间隔：每 10 秒请求同一组原始包。
	latencyProbeInterval = 10 * time.Second
	// confirmProbeCooldown 同一域名两次"目标存活确认"的最小间隔。
	// 单条 POC 持续超时会反复凑满 15 次失败，没有冷却会变成探测风暴。
	confirmProbeCooldown = 60 * time.Second
	// confirmProbeRounds 降级前至少连续探测多少轮（用户口径：至少 3-5 轮确认）。
	confirmProbeRounds = 3
	// confirmProbeGap 两轮确认之间的间隔（用户口径：每轮确认要有间隔，避免临时网络波动）。
	confirmProbeGap = 2 * time.Second
	// healthProbeMinCount / healthProbeMaxCount 随机抽取的原始请求包数量范围
	// （用户口径：随机抽取几个原始请求接口作为基准；至少 3 个，最多 5 个）。
	healthProbeMinCount = 3
	healthProbeMaxCount = 5
	// recoveryHealthyRounds 连续多少轮原始包探测正常才回升一级并发（每轮 10 秒，约 30 秒）。
	recoveryHealthyRounds = 3
	// recoveryStepDivisor 回升步长 = max(1, 用户原始并发 / 10)：
	// 并发 10 每次 +1，并发 100 每次 +10（仍然只回到用户设置的上限）。
	recoveryStepDivisor = 10
)

// HealthProbeRequest 一条**原始请求包**（来自任务被动流量，不是 POC 构造包），
// 用于延迟基准、降级前存活确认、挂起后恢复探测。
//
// 为什么必须用原始包：POC 请求本身可能包含 `sleep`/畸形 payload，天然慢或天然 5xx，
// 拿它们当"目标响应速度"的基准会把正常网站误判成慢/不可用。
type HealthProbeRequest struct {
	Method string // GET/HEAD（非 GET 原始包会被改成 GET，避免反复提交产生副作用）
	URL    string // 完整绝对 URL（scheme://host/path?query）
	Domain string // healthDomain 归一后的域名（用于按失败域名筛选探测包）
	// Headers 原始请求头（已过滤 Content-Length/Transfer-Encoding 等会与 GET 冲突的头，
	// 保留 Host/Cookie/Authorization/User-Agent 等，保证探测与真实扫描同权限）。
	Headers string
	Body    []byte
	// BaselineMs 抓包时该请求的响应耗时（毫秒），仅在启动基准轮全部失败时作兜底。
	BaselineMs int64
}

// NewHealthProbeRequests 从任务被动流量中**随机抽取 3-5 个原始请求**作为健康探测包。
//
// 选择规则：
//   - 只要完整绝对 URL（相对路径无法独立探测）；
//   - 按 Method+URL 去重；
//   - 优先 GET/HEAD（响应稳定、可重复），非 GET 统一改为 GET 且不带 body（避免重复提交副作用）；
//   - 随机打乱后取最多 5 个；不足 3 个时有多少用多少；
//   - 优先保留多条 GET，再补非 GET 转换来的包。
//
// 2026-10-22 修复：被动流量的 `URL` 字段实际只存**路径+查询**（如 `/index.php`），
// 完整地址在 `Domain`（如 `http://10.10.10.192:811`）。旧实现要求 `URL` 自带 `://`，
// 在真实流量上几乎抽不到探针；个别畸形值（`http` → `http://http`）反而被当成
// "绝对 URL"选中，存活探测永远失败，任务被反复挂起（日志 `域名[http]`）。
// 现统一由 absoluteFlowURL 拼装并严格校验，畸形目标直接跳过。
func NewHealthProbeRequests(packs []conf.HttpCapturedFlow) []*HealthProbeRequest {
	seen := make(map[string]bool)
	// 分组优先级（2026-10-22 用户口径）：直接抽**原始被动流量包**作为探测样本，
	// 不要退化成"域名根路径"——有些站点根路径访问不到、只有具体接口正常。
	// 抽取顺序：GET 且抓包时有响应 → GET 无响应 → 非 GET 有响应 → 非 GET 无响应；
	// 尽量少抽到采集阶段就失败的接口，避免把"根路径/个别坏接口不可达"误判成整站不可用。
	getSuccess := make([]*HealthProbeRequest, 0, 8)
	getFail := make([]*HealthProbeRequest, 0, 8)
	otherSuccess := make([]*HealthProbeRequest, 0, 8)
	otherFail := make([]*HealthProbeRequest, 0, 8)

	for _, p := range packs {
		u := absoluteFlowURL(p)
		if u == "" {
			continue
		}
		method := strings.ToUpper(strings.TrimSpace(p.Method))
		if method == "" {
			method = "GET"
		}
		key := method + "|" + u
		if seen[key] {
			continue
		}
		seen[key] = true

		body := p.RequestBody
		idempotent := method == "GET" || method == "HEAD"
		if !idempotent {
			// 非 GET 原始包：保留 URL 与认证头，但探测时用 GET、不带 body，
			// 避免每 10 秒重复提交登录/下单等有副作用的请求。
			method = "GET"
			body = nil
		}
		req := &HealthProbeRequest{
			Method:     method,
			URL:        u,
			Domain:     healthDomain(u),
			Headers:    buildProbeHeaders(string(p.RequestHeadersRaw)),
			Body:       body,
			BaselineMs: p.ElapsedMs,
		}
		switch {
		case idempotent && p.IsRequestSuccess:
			getSuccess = append(getSuccess, req)
		case idempotent:
			getFail = append(getFail, req)
		case p.IsRequestSuccess:
			otherSuccess = append(otherSuccess, req)
		default:
			otherFail = append(otherFail, req)
		}
	}

	if len(getSuccess)+len(getFail)+len(otherSuccess)+len(otherFail) == 0 {
		return nil
	}
	for _, list := range [][]*HealthProbeRequest{getSuccess, getFail, otherSuccess, otherFail} {
		rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	}

	out := make([]*HealthProbeRequest, 0, healthProbeMaxCount)
	for _, list := range [][]*HealthProbeRequest{getSuccess, getFail, otherSuccess, otherFail} {
		for _, req := range list {
			if len(out) >= healthProbeMaxCount {
				return out
			}
			out = append(out, req)
		}
	}
	return out
}

// absoluteFlowURL 把被动流量包的（Domain, URL）拼成可独立探测的绝对地址（2026-10-22）。
//
// 口径：
//   - `URL` 已是绝对 http(s) 地址 → 校验主机后原样使用；
//   - `URL` 是路径/查询 → 用 `Domain` 拼；`Domain` 只有 host:port 时按 `TLS` 补 scheme；
//   - 任一段畸形（空主机、主机名恰好是 `http`/`https` 等协议词）→ 返回空串，**不参与探测**。
//
// 为什么必须拒绝“主机名是协议词”：控制器/节点的 URL 归一函数对裸值 `http` 会补成
// `http://http`（Host=`http`），旧探测逻辑把它当成合法目标，导致存活探测永远失败。
func absoluteFlowURL(p conf.HttpCapturedFlow) string {
	rawURL := strings.TrimSpace(p.URL)
	if strings.Contains(rawURL, "://") {
		if validProbeURL(rawURL) {
			return rawURL
		}
		return ""
	}

	rawDomain := strings.TrimSpace(p.Domain)
	if rawDomain == "" {
		return ""
	}
	base := rawDomain
	if !strings.Contains(base, "://") {
		scheme := "http"
		switch strings.ToLower(strings.TrimSpace(p.TLS)) {
		case "https", "tls":
			scheme = "https"
		}
		base = scheme + "://" + base
	}
	if !validProbeURL(base) {
		return ""
	}

	path := rawURL
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	full := strings.TrimRight(base, "/") + path
	if !validProbeURL(full) {
		return ""
	}
	return full
}

// validProbeURL 探测目标必须是 http(s) 且主机名有效（非空、不是协议关键字）。
func validProbeURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return false
	}
	return !isProtocolKeywordHost(u.Hostname())
}

// isProtocolKeywordHost 主机名恰好是协议关键字 —— URL 归一函数把裸值 `http` 当成主机时的典型畸形。
func isProtocolKeywordHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "http", "https", "ws", "wss", "ftp", "file":
		return true
	}
	return false
}

// buildProbeHeaders 从原始请求头里挑出适合健康探测的头：
//   - 保留 Host / Cookie / Authorization / User-Agent / Referer / Accept 等身份与协商头；
//   - 丢弃 Content-Length / Content-Type / Transfer-Encoding / Connection / Expect 等
//     与"GET 无 body"冲突或会改变连接语义的头；
//   - 没有 User-Agent 时补普通浏览器 UA（避免 WAF 直接拒绝 HealthProbe）。
func buildProbeHeaders(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	kept := make([]string, 0, 12)
	hasUA := false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, _, ok := strings.Cut(line, ":")
		if !ok {
			continue // 请求行 / 非法行
		}
		lower := strings.ToLower(strings.TrimSpace(name))
		switch lower {
		case "content-length", "content-type", "transfer-encoding", "connection",
			"proxy-connection", "expect", "upgrade", "te", "trailer":
			continue
		case "user-agent":
			hasUA = true
		}
		kept = append(kept, line)
	}
	if !hasUA {
		kept = append(kept, "User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	}
	return strings.Join(kept, "\r\n") + "\r\n"
}

// TaskHealthOptions 创建一个任务级健康监测器所需的上下文。
type TaskHealthOptions struct {
	Context       context.Context
	TaskIde       string
	TaskName      string
	TargetUUID    string                // 控制器侧目标（上报路由）
	SourceUUID    string                // 日志归属
	Concurrency   int                   // 用户设置的并发量（初始值）
	DomainCount   int                   // 本任务去重后的域名数
	Timeout       int                   // 任务 HTTP 超时（秒）
	Proxy         string                // 安全测试代理（探测也走它）
	ProbeRequests []*HealthProbeRequest // 随机抽取的原始请求包（延迟基准/存活确认/恢复探测）
	// SmartThreadAdjustDisabled 用户关闭了任务级「智能调节线程」（2026-10-21）：
	// true 时 NewTaskHealth 返回 nil，任务始终使用 ScanConcurrency 固定并发，不降级也不挂起。
	SmartThreadAdjustDisabled bool
	// TaskType / SpecialFlag / ScheduleTask 挂起后的自动恢复必须仍在执行时间段内（2026-10-21）：
	// 只有定时任务（TaskType=="scheduled" 且 SpecialFlag=="check"）才受窗口约束；
	// 全天/起止相同/时间非法视为没有限制（与控制器 common/scanWindowUsable 同口径）。
	TaskType     string
	SpecialFlag  string
	ScheduleTask conf.ScheduleTask
	// probeFn 测试注入：nil 时走真实 HTTP 探测。生产不设置。
	probeFn func(*HealthProbeRequest) (bool, time.Duration)
	// disableLatencyProbe 单测用：true 时不启动原始包延迟探测协程（避免测试里出现真实网络/额外探测计数）。
	disableLatencyProbe bool
	// disableRecovery 单测用：true 时不执行降级后的逐步恢复（让只验证降级阈值的旧用例保持精确）。
	disableRecovery bool
}

// domainHealth 单个域名的连续失败统计。
type domainHealth struct {
	// failStreak 连续失败次数（收到任何 HTTP 响应即清零）。
	failStreak int
	// confirming/lastConfirmAt 目标存活确认的去重与冷却。
	confirming    bool
	lastConfirmAt time.Time
}

// TaskHealth 任务级健康监测器（并发闸门 + 失败判定 + 原始包延迟探测 + 挂起恢复）。
type TaskHealth struct {
	ctx        context.Context
	taskIde    string
	taskName   string
	targetUUID string
	sourceUUID string
	proxy      string
	timeout    int
	probes     []*HealthProbeRequest // 随机抽取的原始请求包（3-5 个）

	mu          sync.Mutex
	cond        *sync.Cond
	baseLimit   int // 用户设置的原始并发（逐步恢复的上限）
	limit       int // 当前有效并发（挂起时保留挂起前的值）
	inFlight    int
	pausedUntil time.Time
	suspended   bool
	stopped     bool
	wakeTimer   *time.Timer

	probeRunning      bool
	domains           map[string]*domainHealth
	latencyBaselineMs float64
	latencyReady      bool
	latencyBreaches   int
	// healthyRounds 连续多少轮原始包探测正常（用于降级后逐步恢复并发，见 checkLatency）。
	healthyRounds int

	// probeFn 测试注入：nil 时走真实 HTTP 探测。返回（是否可访问, 耗时）。
	probeFn func(*HealthProbeRequest) (bool, time.Duration)
	// confirmGap 两轮存活确认之间的间隔；单测可置 0 加速（默认 confirmProbeGap）。
	confirmGap time.Duration
	// recoveryDisabled 单测用：true 时不执行降级后的逐步恢复。
	recoveryDisabled bool
	// taskType / specialFlag / scheduleTask 用于挂起后的自动恢复窗口判定（见 autoResumeAllowed）。
	taskType     string
	specialFlag  string
	scheduleTask conf.ScheduleTask
}

var taskHealthRegistry sync.Map // TaskIde -> *TaskHealth

// NewTaskHealth 创建任务健康监测器；关闭「智能调节线程」、域名数 >= 100、并发 <= 0、
// 或没有可用的原始探测包时返回 nil（不启用，任务使用固定并发）。
func NewTaskHealth(opts TaskHealthOptions) *TaskHealth {
	if opts.SmartThreadAdjustDisabled {
		return nil
	}
	if opts.Context == nil || opts.Concurrency <= 0 || opts.DomainCount <= 0 ||
		opts.DomainCount >= adaptiveDomainLimit || len(opts.ProbeRequests) == 0 {
		return nil
	}
	h := &TaskHealth{
		ctx:              opts.Context,
		taskIde:          opts.TaskIde,
		taskName:         opts.TaskName,
		targetUUID:       opts.TargetUUID,
		sourceUUID:       opts.SourceUUID,
		proxy:            opts.Proxy,
		timeout:          opts.Timeout,
		probes:           opts.ProbeRequests,
		baseLimit:        opts.Concurrency,
		limit:            opts.Concurrency,
		confirmGap:       confirmProbeGap,
		probeFn:          opts.probeFn,
		domains:          make(map[string]*domainHealth),
		recoveryDisabled: opts.disableRecovery,
		taskType:         opts.TaskType,
		specialFlag:      opts.SpecialFlag,
		scheduleTask:     opts.ScheduleTask,
	}
	if h.timeout <= 0 {
		h.timeout = 10
	}
	h.cond = sync.NewCond(&h.mu)
	// 任务被用户停止/暂停时 ctx 会被 cancel：唤醒所有阻塞在闸门上的 worker。
	go func() {
		<-h.ctx.Done()
		h.mu.Lock()
		h.cond.Broadcast()
		h.mu.Unlock()
	}()
	// 原始包延迟探测：先量一轮基准，之后每 10 秒一轮。
	if !opts.disableLatencyProbe {
		go h.latencyLoop()
	}
	return h
}

// RegisterTaskHealth 登记任务级监测器（任务启动时调用）。
func RegisterTaskHealth(h *TaskHealth) {
	if h == nil || h.taskIde == "" {
		return
	}
	taskHealthRegistry.Store(h.taskIde, h)
}

// UnregisterTaskHealth 注销并停止监测器（任务结束时调用）。
func UnregisterTaskHealth(taskIde string) {
	if taskIde == "" {
		return
	}
	if v, ok := taskHealthRegistry.Load(taskIde); ok {
		if h, _ := v.(*TaskHealth); h != nil {
			h.Stop()
		}
		taskHealthRegistry.Delete(taskIde)
	}
}

func currentTaskHealth(taskIde string) *TaskHealth {
	if taskIde == "" {
		return nil
	}
	if v, ok := taskHealthRegistry.Load(taskIde); ok {
		h, _ := v.(*TaskHealth)
		return h
	}
	return nil
}

// taskCurrentConcurrency 当前任务生效并发：健康监测启用时取降级后的 limit，
// 未启用（域名数 >=100/并发<=0/无原始探测包）时回退任务配置并发。
func taskCurrentConcurrency(taskIde string, fallback int) int {
	if h := currentTaskHealth(taskIde); h != nil {
		return h.CurrentLimit()
	}
	return fallback
}

// CurrentLimit 当前生效并发（自适应降并发后的值；线程安全）。
func (h *TaskHealth) CurrentLimit() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.limit
}

// taskHealthAcquire 作业级并发闸门；未启用时直接放行。
func taskHealthAcquire(taskIde string, ctx context.Context) bool {
	if h := currentTaskHealth(taskIde); h != nil {
		return h.Acquire(ctx)
	}
	return true
}

// taskHealthRelease 释放作业级并发位。
func taskHealthRelease(taskIde string) {
	if h := currentTaskHealth(taskIde); h != nil {
		h.Release()
	}
}

// taskHealthWait 请求前等待：暂停/挂起期间阻塞（返回 false 表示任务已取消）。
func taskHealthWait(taskIde string, ctx context.Context) bool {
	if h := currentTaskHealth(taskIde); h != nil {
		return h.WaitIfPaused(ctx)
	}
	return true
}

// taskHealthObserve 记录一次 POC 请求结果（只做失败计数；**不参与延迟基准**）。
func taskHealthObserve(taskIde, rawURL string, reqErr error, status int, elapsed time.Duration) {
	if h := currentTaskHealth(taskIde); h != nil {
		h.Observe(rawURL, reqErr, status, elapsed)
	}
}

// Acquire 获取一个作业槽位；limit=0/暂停/挂起时阻塞，ctx 取消时返回 false。
func (h *TaskHealth) Acquire(ctx context.Context) bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for {
		if ctx.Err() != nil || h.stopped {
			return false
		}
		if !h.suspended && !time.Now().Before(h.pausedUntil) && h.inFlight < h.limit {
			h.inFlight++
			return true
		}
		h.cond.Wait()
	}
}

// Release 释放一个作业槽位。
func (h *TaskHealth) Release() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.inFlight > 0 {
		h.inFlight--
	}
	h.cond.Broadcast()
	h.mu.Unlock()
}

// WaitIfPaused 在每次 HTTP 请求前调用：暂停/挂起期间阻塞，恢复后返回 true。
func (h *TaskHealth) WaitIfPaused(ctx context.Context) bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for {
		if ctx.Err() != nil || h.stopped {
			return false
		}
		if !h.suspended && !time.Now().Before(h.pausedUntil) {
			return true
		}
		h.cond.Wait()
	}
}

// Stop 停止监测器（任务结束）。
func (h *TaskHealth) Stop() {
	h.mu.Lock()
	h.stopped = true
	if h.wakeTimer != nil {
		h.wakeTimer.Stop()
	}
	h.cond.Broadcast()
	h.mu.Unlock()
}

// Observe 记录一次 POC 请求结果。
//
// 判定口径（2026-10-21 修正）：
//   - **失败** = 传输层错误（dial/连接重置/超时）或 429 限流；
//   - **HTTP 5xx 不算失败**：扫描器会故意发送畸形 payload，PHP/网关对单条请求返回 500
//     很常见，这不代表主机不可用；收到任何 HTTP 响应都清零失败计数（网络可达）；
//   - **延迟不在这里采样**：延迟基准/慢判定由固定原始包探测协程负责（见 latencyLoop），
//     POC 请求的 `sleep`/畸形 payload 不再影响目标健康判定。
//   - 连续失败达到阈值后先做多轮原始包存活确认（confirmAndDegrade），确认失败才降级。
func (h *TaskHealth) Observe(rawURL string, reqErr error, status int, elapsed time.Duration) {
	if h == nil {
		return
	}
	_ = elapsed // POC 耗时不再参与健康判定（见函数头）
	domain := healthDomain(rawURL)
	if domain == "" {
		// 2026-10-22：畸形目标地址（如 `http` 被归一成 `http://http`、相对路径）
		// 不计入任何域名的连续失败 —— 这类请求永远不可能成功，把它算进去会让
		// 健康监测误判"目标不可达"，把整个任务挂起（用户日志：域名[http]）。
		return
	}
	// 任务停止/暂停导致的 context 取消不是"目标不可用"，不得计入失败。
	if h.ctx.Err() != nil {
		return
	}
	failed := reqErr != nil || status == 429 || (reqErr == nil && status == 0)

	h.mu.Lock()
	// 暂停/挂起期间只可能是"暂停前已发出的请求"在收尾，不参与下一轮判定。
	if h.stopped || h.suspended || time.Now().Before(h.pausedUntil) {
		h.mu.Unlock()
		return
	}
	d := h.domains[domain]
	if d == nil {
		d = &domainHealth{}
		h.domains[domain] = d
	}
	if failed {
		d.failStreak++
		if d.failStreak >= domainFailureThreshold {
			count := d.failStreak
			d.failStreak = 0
			h.mu.Unlock()
			h.confirmAndDegrade(domain, count)
			return
		}
		h.mu.Unlock()
		return
	}
	// 收到 HTTP 响应（含 5xx）：网络层可达 → 清零连续失败。
	d.failStreak = 0
	h.mu.Unlock()
}

// latencyLoop 原始包延迟探测：先建立基准，之后每 10 秒测一轮。
func (h *TaskHealth) latencyLoop() {
	h.measureLatencyBaseline()
	ticker := time.NewTicker(latencyProbeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
			h.checkLatency()
		}
	}
}

// measureLatencyBaseline 启动时量一轮原始包响应耗时，中位数作为基准。
// 全部失败时退回抓包耗时（BaselineMs）的中位数；仍没有则等下一次 checkLatency 再建基准。
func (h *TaskHealth) measureLatencyBaseline() {
	_, samples := h.probeRound(h.probes, 0)
	if len(samples) > 0 {
		h.mu.Lock()
		h.latencyBaselineMs = medianFloat(samples)
		h.latencyReady = true
		h.mu.Unlock()
		return
	}
	var captured []float64
	for _, p := range h.probes {
		if p != nil && p.BaselineMs > 0 {
			captured = append(captured, float64(p.BaselineMs))
		}
	}
	if len(captured) > 0 {
		h.mu.Lock()
		h.latencyBaselineMs = medianFloat(captured)
		h.latencyReady = true
		h.mu.Unlock()
	}
}

// checkLatency 请求同一组原始包，取本轮成功样本的中位数与基准比较。
//
// 多包取中位数的目的（用户口径）：随机抽到的某个接口本身很慢时，
// 不会因为这一个慢接口把整个任务一直卡在降级门控里。
//
// 2026-10-21 新增回升：目标连续正常（每轮都有响应且中位数低于阈值）达到
// recoveryHealthyRounds 轮时，按 max(1, 原始并发/10) 的步长把并发抬高一级，
// 直到回到用户设置的原始并发；任一「慢/无响应」轮次都会清零恢复计数。
func (h *TaskHealth) checkLatency() {
	h.mu.Lock()
	if h.stopped || h.suspended || time.Now().Before(h.pausedUntil) {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()

	_, samples := h.probeRound(h.probes, 0)
	if len(samples) == 0 {
		// 本轮没有任何正常响应：目标未恢复，清零恢复计数（交给失败门控判定是否降级/挂起）
		h.mu.Lock()
		h.healthyRounds = 0
		h.mu.Unlock()
		return
	}
	candidate := medianFloat(samples)

	h.mu.Lock()
	if !h.latencyReady {
		h.latencyBaselineMs = candidate
		h.latencyReady = true
		h.mu.Unlock()
		return
	}
	base := h.latencyBaselineMs
	if base < 1 {
		base = 1
	}
	threshold := base * latencySlowFactor
	if threshold < latencyMinSlowMs {
		threshold = latencyMinSlowMs
	}
	if candidate > threshold {
		h.healthyRounds = 0
		h.latencyBreaches++
		if h.latencyBreaches >= latencyBreachesToDegrade {
			h.latencyBreaches = 0
			h.mu.Unlock()
			h.degrade("响应耗时超过基准", h.probeDomainLabel(), 0, candidate, base, false)
			return
		}
	} else {
		h.latencyBreaches = 0
		if h.recoveryDisabled || h.limit >= h.baseLimit {
			h.healthyRounds = 0
		} else {
			h.healthyRounds++
			if h.healthyRounds >= recoveryHealthyRounds {
				h.healthyRounds = 0
				step := h.baseLimit / recoveryStepDivisor
				if step < 1 {
					step = 1
				}
				next := h.limit + step
				if next > h.baseLimit {
					next = h.baseLimit
				}
				old := h.limit
				h.limit = next
				h.mu.Unlock()
				h.recoverConcurrency(old, next)
				return
			}
		}
	}
	h.mu.Unlock()
}

// recoverConcurrency 目标恢复正常后把并发抬高一档：唤醒等待中的 worker，
// 记录日志并同步控制器与插件（任务列表「并发数」实时可见）。
func (h *TaskHealth) recoverConcurrency(old, next int) {
	h.cond.Broadcast()
	//任务[%s]目标响应恢复正常，并发由[%d]逐步恢复至[%d]（上限为用户设置[%d]）
	conf.TaskInfo(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-06"}, "",
		h.taskName, old, next, h.baseLimit)
	h.report(2, next, "目标响应恢复正常，逐步恢复并发", "", time.Time{})
	h.notifyPlugin(next, false, false, "目标响应恢复正常")
}

// probeDomainLabel 延迟日志用：取第一个原始探测包的域名（不是 POC 接口）。
func (h *TaskHealth) probeDomainLabel() string {
	for _, p := range h.probes {
		if p != nil && p.Domain != "" {
			return p.Domain
		}
	}
	return ""
}

// probeRound 并发请求一组原始包，返回（是否有任一个可访问, 成功响应耗时样本）。
func (h *TaskHealth) probeRound(probes []*HealthProbeRequest, timeoutSec int) (bool, []float64) {
	if len(probes) == 0 {
		return false, nil
	}
	type result struct {
		ok bool
		ms float64
	}
	ch := make(chan result, len(probes))
	var wg sync.WaitGroup
	for _, p := range probes {
		if p == nil {
			continue
		}
		wg.Add(1)
		go func(p *HealthProbeRequest) {
			defer wg.Done()
			ok, elapsed := h.sendProbe(p, timeoutSec)
			ch <- result{ok: ok, ms: float64(elapsed.Milliseconds())}
		}(p)
	}
	wg.Wait()
	close(ch)

	anyOK := false
	samples := make([]float64, 0, len(probes))
	for r := range ch {
		if !r.ok {
			continue
		}
		anyOK = true
		if r.ms > 0 {
			samples = append(samples, r.ms)
		}
	}
	return anyOK, samples
}

// sendProbe 发送一条原始包探测请求；返回（是否可访问, 耗时）。
// 可访问 = 无传输错误且状态码 <500 且 !=429（403/404 也说明目标网络可达）。
func (h *TaskHealth) sendProbe(p *HealthProbeRequest, timeoutSec int) (bool, time.Duration) {
	if p == nil {
		return false, 0
	}
	if h.probeFn != nil {
		return h.probeFn(p)
	}
	timeout := timeoutSec
	if timeout <= 0 {
		timeout = h.timeout // 延迟测量用任务超时
	}
	if timeout < 2 {
		timeout = 2
	}
	if timeout > 15 {
		timeout = 15
	}
	req := T.ToHttpRequest(p.URL, p.Method, p.Body, "", p.Headers, true, h.proxy, timeout, 4096, true)
	if req == nil {
		return false, 0
	}
	start := time.Now()
	reqErr, r := T.HttpUrlStruct(req)
	elapsed := time.Since(start)
	if reqErr != nil || r == nil {
		return false, elapsed
	}
	return r.StatusCode < 500 && r.StatusCode != 429, elapsed
}

// confirmAndDegrade 连续失败达到阈值后的"先确认、再降级"。
//
// 确认使用**原始请求包**（不是 POC 包），至少 3 轮、每轮间隔 2 秒：
// 任一轮有任一个原始包可访问 → 目标仍正常，清零失败、不降并发；
// 全部轮次都失败才真正降级/挂起。
func (h *TaskHealth) confirmAndDegrade(domain string, observed int) {
	h.mu.Lock()
	if h.stopped || h.suspended || time.Now().Before(h.pausedUntil) {
		h.mu.Unlock()
		return
	}
	d := h.domains[domain]
	if d != nil {
		if d.confirming || (!d.lastConfirmAt.IsZero() && time.Since(d.lastConfirmAt) < confirmProbeCooldown) {
			// 已有确认在跑 / 刚确认过：本轮不再探测，也不降级（避免坏 URL 触发探测风暴）
			d.failStreak = 0
			h.mu.Unlock()
			return
		}
		d.confirming = true
		d.lastConfirmAt = time.Now()
	}
	// 确认使用**全部随机原始包**（用户口径：可以不是失败的那个接口）：
	// 只要任一个原始接口能响应，就说明目标网络可达，不因单个慢/坏接口误降级。
	probes := h.probes
	h.mu.Unlock()

	alive := false
	gap := h.confirmGap
	if gap < 0 {
		gap = 0
	}
	for round := 0; round < confirmProbeRounds && !alive; round++ {
		// 任务已停止/暂停：不再确认，也不降级（用户操作优先）。
		if h.ctx.Err() != nil {
			h.mu.Lock()
			if d := h.domains[domain]; d != nil {
				d.confirming = false
			}
			h.mu.Unlock()
			return
		}
		alive, _ = h.probeRound(probes, 5) // 确认探测 5 秒超时：慢接口不无限拖住 worker
		if alive {
			break
		}
		if round < confirmProbeRounds-1 && gap > 0 {
			time.Sleep(gap)
		}
	}

	h.mu.Lock()
	if d := h.domains[domain]; d != nil {
		d.confirming = false
		if alive {
			d.failStreak = 0
		}
	}
	h.mu.Unlock()

	if alive {
		probeLabel := ""
		if len(probes) > 0 && probes[0] != nil {
			probeLabel = probes[0].URL
		}
		//任务[%s]域名[%s]连续失败[%d]次，但目标[%s]仍可访问，判定为单条请求超时/错误，不降并发
		conf.TaskInfo(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-05"}, "",
			h.taskName, domain, observed, probeLabel)
		return
	}
	h.degrade("连续请求失败", domain, observed, 0, 0, true)
}

// degrade 执行一次"降并发"或"挂起"。
//
// observed 为触发时的连续失败次数（耗时触发为 0）；avgMs/baseMs 为耗时触发时的实测值。
// allowSuspend=false 时即使并发已降到 2 也只降并发+冷却，不挂起（用于"响应变慢"触发）。
func (h *TaskHealth) degrade(reason, domain string, observed int, avgMs, baseMs float64, allowSuspend bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.stopped || h.suspended || time.Now().Before(h.pausedUntil) {
		h.mu.Unlock()
		return
	}
	old := h.limit
	// 再折半会低于 2（即 2 → 1）时改为挂起：用户口径"并发降到 2 后再次无法访问则挂起"。
	next, suspend := nextConcurrency(old)
	if suspend && !allowSuspend {
		// 延迟变慢不是"无法访问"：保持当前低并发并冷却，绝不挂起。
		next = old
		suspend = false
	}
	if suspend {
		h.suspended = true
		h.pausedUntil = time.Time{}
		h.resetStreaksLocked()
		h.mu.Unlock()
		conf.TaskWarn(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-02"}, "",
			h.taskName, domain, observed, old, int(suspendProbeInterval.Minutes()))
		h.report(8, old, reason, domain, time.Time{})
		h.notifyPlugin(0, true, true, reason)
		h.startProbe()
		return
	}
	pausedUntil := time.Now().Add(degradeCooldown)
	h.limit = next
	h.pausedUntil = pausedUntil
	h.resetStreaksLocked()
	h.mu.Unlock()
	h.wakeAfter(degradeCooldown)

	if avgMs > 0 {
		threshold := baseMs * latencySlowFactor
		if threshold < latencyMinSlowMs {
			threshold = latencyMinSlowMs
		}
		conf.TaskWarn(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-04"}, "",
			h.taskName, domain, avgMs, threshold, baseMs, old, next)
	} else {
		conf.TaskWarn(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-01"}, "",
			h.taskName, domain, observed, old, next, int(degradeCooldown.Seconds()))
	}
	h.report(2, next, reason, domain, pausedUntil)
	// 冷却 60 秒：插件侧同样暂停提交；wakeAfter 在冷却结束时再发一次"恢复提交"。
	h.notifyPlugin(next, true, false, reason)
}

// resetStreaksLocked 重置所有域名的连续失败计数、延迟超限计数与回升计数（保留延迟基准）。
func (h *TaskHealth) resetStreaksLocked() {
	for _, d := range h.domains {
		d.failStreak = 0
	}
	h.latencyBreaches = 0
	h.healthyRounds = 0
}

// wakeAfter 在暂停结束时唤醒阻塞的 worker，并通知插件恢复提交。
func (h *TaskHealth) wakeAfter(d time.Duration) {
	h.mu.Lock()
	if h.wakeTimer != nil {
		h.wakeTimer.Stop()
	}
	h.wakeTimer = time.AfterFunc(d, func() {
		h.mu.Lock()
		stopped, suspended, limit := h.stopped, h.suspended, h.limit
		h.mu.Unlock()
		if !stopped && !suspended {
			h.notifyPlugin(limit, false, false, "冷却结束")
		}
		h.mu.Lock()
		h.cond.Broadcast()
		h.mu.Unlock()
	})
	h.mu.Unlock()
}

// startProbe 挂起后启动恢复探测循环（只启动一次）。
func (h *TaskHealth) startProbe() {
	h.mu.Lock()
	if h.probeRunning || h.stopped || len(h.probes) == 0 {
		h.mu.Unlock()
		return
	}
	h.probeRunning = true
	h.mu.Unlock()
	go h.probeLoop()
}

// probeLoop 挂起后每 5 分钟用原始包探测一次；任一个可访问即恢复（沿用降级后的低并发）。
func (h *TaskHealth) probeLoop() {
	defer func() {
		h.mu.Lock()
		h.probeRunning = false
		h.mu.Unlock()
	}()
	ticker := time.NewTicker(suspendProbeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
			h.mu.Lock()
			stopped := h.stopped
			h.mu.Unlock()
			if stopped {
				return
			}
			if ok, _ := h.probeRound(h.probes, 5); ok {
				// 2026-10-21：目标虽恢复，但定时任务已越过执行时间段时不允许扫描。
				// 保持挂起（不 resume、不唤醒 worker），继续每 5 分钟探测；控制器会在窗口结束后
				// 把任务转为 3=暂停扫描，下个执行时间段再重新下发。用户「立即扫描」起的任务
				//（SpecialFlag=="user"）与普通任务不受窗口限制。
				if !h.autoResumeAllowed(time.Now()) {
					continue
				}
				h.resume()
				return
			}
			// 2026-10-22：目标仍不可访问 → 每个探测周期补报一次 8=已挂起。
			// 节点原先只在"刚进入挂起"时上报一次，控制器若此后重启（BootRestore 把 8 当
			// 未完成态重排为 5）或状态被调度旧快照覆盖，界面会一直显示「正在扫描」，
			// 而且永远等不到第二次挂起上报。周期补报让状态在 ≤5 分钟内自愈。
			h.reportSuspendedHeartbeat()
		}
	}
}

// resume 目标恢复：解除挂起，沿用挂起前的低并发。
func (h *TaskHealth) resume() {
	h.mu.Lock()
	if h.stopped || !h.suspended {
		h.mu.Unlock()
		return
	}
	h.suspended = false
	h.pausedUntil = time.Time{}
	h.resetStreaksLocked()
	limit := h.limit
	h.mu.Unlock()
	h.cond.Broadcast()

	conf.TaskInfo(h.taskIde, conf.LogOption{TargetUUID: h.sourceUUID, LangKey: "scan.TaskHealth-03"}, "",
		h.taskName, limit)
	h.report(2, limit, "目标恢复响应", "", time.Time{})
	h.notifyPlugin(limit, false, false, "目标恢复响应")
}

// reportSuspendedHeartbeat 挂起期间每个探测周期补报一次 8=已挂起（2026-10-22）。
//
// 为什么需要补报：health 原先只在"刚进入挂起"时 report(8) 一次。控制器一旦在此期间重启
// （BootRestoreStatus 会把 8 当未完成态重排为 5=正在排队）或状态被 RequestTask 的旧快照
// 覆盖回 2，界面就会一直显示「正在扫描」且永远等不到第二次上报——任务明明已停止发包、
// 进度停在 99%，用户只能看到"正在扫描"。周期补报让控制器在 ≤5 分钟内自愈；
// 控制器在用户暂停/停止待确认期间会忽略该上报，不会干扰用户操作。
func (h *TaskHealth) reportSuspendedHeartbeat() {
	if h == nil {
		return
	}
	h.report(8, h.CurrentLimit(), "目标仍不可访问，保持挂起", "", time.Time{})
}

// report 上报任务并发/挂起状态给控制器（控制器据此把任务列表状态改为 8=已挂起 / 2=正在扫描）。
func (h *TaskHealth) report(status, concurrency int, reason, domain string, pausedUntil time.Time) {
	report := conf.TaskThrottleReport{
		TaskIde:       h.taskIde,
		TaskStatus:    status,
		Concurrency:   concurrency,
		Domain:        domain,
		Reason:        reason,
		PausedUntilMs: pausedUntil.UnixMilli(),
		Timestamp:     time.Now().UnixMilli(),
	}
	if conf.Call.SendTcpDataJson == nil {
		return // 未建立控制器连接（单测/独立运行）：状态只留在本地日志
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "TaskThrottleReport", h.targetUUID, "", "TaskThrottleReport", report)
}

// notifyPlugin 通知工具型插件（实现 应用_OnTaskThrottle 的，如 sqlmap）同步并发/暂停状态。
func (h *TaskHealth) notifyPlugin(limit int, paused, suspended bool, reason string) {
	wasmApp.Manager.TaskThrottleHook(h.taskIde, limit, paused, suspended, reason)
}

// nextConcurrency 计算下一次降并发后的并发量（四舍五入折半）。
//
//	10 → 5、5 → 3（2.5 四舍五入）、3 → 2（1.5 四舍五入）、2 → 挂起（再降为 1 已无意义）。
func nextConcurrency(old int) (next int, suspend bool) {
	if old <= 2 {
		return old, true
	}
	next = int(math.Round(float64(old) / 2))
	if next < 2 {
		next = 2
	}
	return next, false
}

// ── 辅助函数 ──────────────────────────────────────────────────────────

// medianFloat 取中位数（不修改入参切片顺序）。
func medianFloat(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	cp := append([]float64(nil), v...)
	sort.Float64s(cp)
	return cp[len(cp)/2]
}

// ── 挂起自动恢复的执行时间段判定（2026-10-21）──────────────────────────

// scheduleTimeLayout 执行时间段的 HH:MM 格式（与控制器 common/scheduler.go 同口径）。
const scheduleTimeLayout = "15:04"

// autoResumeAllowed 挂起后的自动恢复是否被允许：定时任务必须仍在执行时间段内（2026-10-21）。
//
// 用户口径：例如扫描时间 18:00~06:00，任务挂起后即使探测到网站恢复，超过 06:00 也不得自动
// 继续扫描；控制器侧会在这时把状态 8→3（暂停），节点侧再兜一道，避免"探测成功→resume"与
// 控制器暂停指令到达之间的短暂窗口内发出扫描请求。
//
// 与控制器 common.HasScanWindow / ShouldAutoPauseAtWindowEnd 同口径：
//   - 只约束定时任务（TaskType=="scheduled"）且 SpecialFlag=="check"；
//   - 全天窗口（00:00~23:59）、起止相同、时间格式非法 = 没有窗口限制，始终允许；
//   - 跨午夜窗口（start > end）按 now >= start || now <= end 判定。
func (h *TaskHealth) autoResumeAllowed(now time.Time) bool {
	if h == nil || h.taskType != "scheduled" || h.specialFlag != "check" {
		return true
	}
	if !scheduleWindowUsable(h.scheduleTask) {
		return true
	}
	return inScheduleTimeRange(h.scheduleTask.StartTime, h.scheduleTask.EndTime, now)
}

// scheduleWindowUsable 执行时间段是否值得参与判定（与控制器 common/scanWindowUsable 同义）：
// 起止时间必须都能按 HH:MM 解析；全天窗口与起止相同视为"没有限制"。
func scheduleWindowUsable(t conf.ScheduleTask) bool {
	startStr := strings.TrimSpace(t.StartTime)
	endStr := strings.TrimSpace(t.EndTime)
	start, err1 := time.Parse(scheduleTimeLayout, startStr)
	end, err2 := time.Parse(scheduleTimeLayout, endStr)
	if err1 != nil || err2 != nil {
		return false
	}
	if startStr == "00:00" && endStr == "23:59" {
		return false
	}
	return !(start.Hour() == end.Hour() && start.Minute() == end.Minute())
}

// inScheduleTimeRange 当前时刻是否在 [start, end] 内（含端点；跨午夜时取并集）。
// 解析失败时返回 true（不额外限制）——不可用窗口在 autoResumeAllowed 已提前放行。
func inScheduleTimeRange(startHHMM, endHHMM string, now time.Time) bool {
	start, err1 := time.Parse(scheduleTimeLayout, strings.TrimSpace(startHHMM))
	end, err2 := time.Parse(scheduleTimeLayout, strings.TrimSpace(endHHMM))
	if err1 != nil || err2 != nil {
		return true
	}
	nowMins := now.Hour()*60 + now.Minute()
	startMins := start.Hour()*60 + start.Minute()
	endMins := end.Hour()*60 + end.Minute()
	if startMins <= endMins {
		return nowMins >= startMins && nowMins <= endMins
	}
	return nowMins >= startMins || nowMins <= endMins
}

// healthDomain 从 URL / host:port / host 中取小写主机名（不含端口）。
//
// 2026-10-22：只接受可独立访问的 HTTP(S)/WS 目标。以下畸形输入一律返回空串：
//   - 相对路径 / 查询 / 片段（"/index.php"、"?"、"#" 开头）；
//   - 只有 scheme 词的值（"http"、"https"）以及主机名恰好是协议词（"http://http"）。
//
// 旧实现对任意字符串都返回小写原文，导致 `http` 被当成域名，日志出现
// `域名[http]` 并让健康监测对不存在的目标累计失败、把任务反复挂起。
func healthDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return ""
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "ws", "wss":
		default:
			return ""
		}
		host := strings.ToLower(u.Hostname())
		if isProtocolKeywordHost(host) {
			return ""
		}
		return host
	}
	// 相对路径 / 查询 / 片段不是可独立探测的目标（不能当成域名）。
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "?") || strings.HasPrefix(s, "#") {
		return ""
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		h = strings.ToLower(strings.Trim(h, "[]"))
		if h == "" || isProtocolKeywordHost(h) {
			return ""
		}
		return h
	}
	host := strings.ToLower(s)
	if isProtocolKeywordHost(host) {
		return ""
	}
	return host
}

// countDistinctDomains 统计任务去重后的域名数。
func countDistinctDomains(packs []conf.HttpCapturedFlow) int {
	set := make(map[string]bool, len(packs))
	for _, p := range packs {
		if d := flowDomainKey(p); d != "" {
			set[d] = true
		}
	}
	return len(set)
}

func flowDomainKey(p conf.HttpCapturedFlow) string {
	if d := strings.TrimSpace(p.Domain); d != "" {
		return healthDomain(d)
	}
	// Domain 为空时只用**绝对 URL** 提取主机；相对路径不能当成域名（否则会把路径计入域名数）。
	if u := strings.TrimSpace(p.URL); strings.Contains(u, "://") {
		return healthDomain(u)
	}
	return ""
}
