package scanFun

// ============================================================================
// StressTask.go —— 压力测试的**节点侧执行引擎**（2026-10-30 新增）
// ============================================================================
// 指令（二级；控制器托管下发，GUI 不直接发节点）：
//   节点 ← 控制器：stressTaskStart / stressTaskPause / stressTaskStop
//   节点 → 控制器：stressTaskMetrics（每秒一帧）/ stressTaskDone（最终帧）
//
// 设计要点：
//   · 闭环 VU worker：每个 VU 发请求 → 读完响应 → 立即下一轮；RPS 模式再叠加令牌桶；
//   · 独立 HTTP 客户端：任务级共享 Transport/连接池，避免每请求新建连接（压测吞吐的关键）；
//   · 连接预热（2026-11-01 用户需求）：统一起压屏障的等待窗口内对目标发轻量 GET 预热
//     连接池（不计指标），消除首波 VU 冷启动建连的首秒延迟尖峰；
//   · 定时长是**硬截止**（有效施压时间，暂停不计时）；到点停止，不自动延长/冲刺；
//   · 间歇（工作/休息）、渐进（RampUpSec）、阶段表（Stages）由 100ms 监控协程切换目标；
//   · 指标全部原子计数，1 秒 ticker 快照；累计值随帧上报，控制器以累计值为最终口径；
//   · 安全护栏：本机 VU/RPS 上限钳制、连续 10 次上报失败自动停止（控制器失联不失控）、
//     panic 不丢结束帧；运行期活跃 VU 计入节点负载，避免同时接新扫描任务。
//
// 与爆破 HttpBrute.go 的区别：压测没有载荷组合规划/响应基线池，除聚合指标外只随帧捎带
// 逐请求结果行（2026-10-31 用户需求：回填 GUI 爆破列表，会话态不落库）；
// 也不做自动降并发（用户显式设定的并发/速率是压测结论的一部分）。

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

const (
	stressDefaultTimeoutMs   = 10000
	stressMinTimeoutMs       = 100
	stressMaxTimeoutMs       = 300000
	stressDefaultSampleMs    = 1000
	stressMinSampleMs        = 500
	stressMaxSampleMs        = 5000
	stressHardMaxVUs         = 50000  // 单节点硬上限（goroutine 内存保护，可被本机配置下调）
	stressHardMaxRPS         = 200000 // 单节点硬上限
	stressMaxKeywordBody     = 2 << 20
	stressPushFailThreshold  = 10 // 连续上报失败次数 → 自动停止
	stressAcceptHeaderSample = "*/*"

	// 逐请求结果行（2026-10-31 用户需求：压测结果回填爆破列表，与爆破同口径的会话态）
	// 行明细采集上限（2026-11-02 百万级全量明细）：单分片默认 200 万行 / 512MB（可按需下调），
	// 超出丢弃并置 RowsTruncated（统计指标不受影响）。行经独立高速通道 stressTaskRows
	// 按 25ms 一批回传控制器内存池，GUI 分页拉取 —— 不再受"每秒一帧 x 每帧几千行"限速。
	stressRowMaxTotal   = 2_000_000 // 单分片累计采集行上限
	stressRowMaxBytes   = 512 << 20 // 单分片行数据字节上限（防 Snippet 大行撑爆节点内存）
	stressRowsFrameMs   = 25        // 行高速通道批次间隔
	stressRowPerFrame   = 2000      // 每批最多行数（余量留到下一批）
	stressRowFinalFrame = 8000      // 收尾每轮允许的行数（分批倒空）
	// 单帧行数据字节预算（2026-11-02）：行含响应体截断文本（≤2KB/行），大帧 JSON 会拖慢
	// GUI 解码/灌表，且同一 TCP 连接上的指标帧（StressTaskPush）被排在大帧之后，
	// 实时 KPI 看上去"不刷新"。按字节切帧，余量留到下一帧。
	stressRowFrameMaxBytes = 256 << 10
	// 响应体截断文本采集：仅小总量任务开启（总发包数 ≤ stressSnippetMaxTotal），
	// 大任务只回传元数据 —— 控制器/GUI 都不做持久化，别让响应体在链路上白流。
	stressSnippetMaxTotal   = 10000
	stressRowSnippetMaxByte = 2048
	// 响应基线上限（2026-11-02，与爆破 HttpBruteDiff 同思路）：同任务内第一条 Snippet 作
	// 基线，后续完全相同只回传引用；不同响应按内容哈希登记新基线，满额后回退独立存储。
	stressSnippetBaseMax      = 64
	stressFinalRowFlushRounds = 20 // 收尾补发行数上限（20×20000 > 10 万行采集上限，必倒空）

	// 连接预热（2026-11-01 用户需求）：Go Transport 的 keep-alive 连接发过请求才入池，
	// 首波 VU 冷启动建连（TCP+TLS 握手 + 服务端 accept 排队）会把首秒延迟拉高数倍，
	// 短任务整轮都被拖慢。利用统一起压屏障的等待窗口预热 idle 池。
	stressWarmMaxConns    = 256 // 预热连接数上限（覆盖默认 VU=100；VU 更多时超出部分仍随首波建连）
	stressWarmConcurrency = 16  // 预热并发
	stressWarmMinWindowMs = 300 // 等待窗口小于此值不预热（来不及）
	stressWarmReserveMs   = 100 // 发起新预热请求的截止相对起压时刻提前的余量
)

// 状态码固定桶（其余归入 other），避免每请求争用 map。
var stressStatusCodeLabels = []string{
	"200", "201", "204", "301", "302", "304", "400", "401",
	"403", "404", "405", "429", "500", "502", "503", "504",
}

// 错误分类固定桶。
var stressErrKindLabels = []string{
	"timeout", "dns", "refused", "tls", "reset", "eof", "assert", "other",
}

var reStressRandVar = regexp.MustCompile(`\$\{rand:(\d+)-(\d+)\}`)

// stressTaskRegistry 在跑的压测任务（按 TaskIde 索引，支持停止/暂停）。
var stressTaskRegistry = struct {
	sync.Mutex
	m map[string]*stressTask
}{m: map[string]*stressTask{}}

// stressTask 单个压测分片的运行状态。
type stressTask struct {
	plan    conf.StressNodePlan
	guiUUID string

	stop     int32
	paused   int32
	finished int32
	quotaEnd int32

	// 请求模板（启动时归一）
	method     string
	header     http.Header
	hostHeader string
	body       []byte
	targets    []string
	hasVars    bool
	hasRand    bool
	// 载荷变量（2026-10-31 用户需求）：§名§ → 载荷值集。压测必须支持 ②Payload 设置里
	// 用户选的载荷源 —— 服务器有缓存时必须替换请求参数。渲染公式见 payloadIdx：
	//   循环 cycle：全局请求号 g 按里程表进制逐位取值（单变量 = g%条数 纯轮转）；
	//   均分 even ：每位 = g*条数/总发包数（载荷集在总量上等距展开）。
	// 有序切片（varNames/varVals）保证行结果的 Vals 与 Conf.Vars 同序；payloadMap 供 token 查找。
	varNames    []string
	varVals     [][]string
	payloadMap  map[string][]string
	payloadMode string // cycle（默认，含空值）/ even
	totalReqs   int64  // Conf.TotalRequests（均分公式需要全局总量）
	snippet     bool   // 是否采集响应体截断文本（仅小总量任务）

	// 断言原料需求（启动时按 SuccessRules 预计算，2026-10-31）：sendOnce 按需保留响应数据，
	// 一条规则都不碰响应体/协议头时零拷贝直弃（压测热路径不做多余分配）
	needBody   bool // 保留响应体：旧 SuccessKeyword 非空，或规则里含 响应包/完整包 域
	needHeader bool // 组装协议头区/完整包文本：规则里含 协议头/完整包 域

	// 负载
	baseVUs    int
	baseRPS    int
	maxWorkers int
	limiter    *stressRateLimiter
	ctx        context.Context
	client     *http.Client
	transport  *http.Transport
	clock      stressClock
	curVUs     int64
	curRPS     int64
	phaseMu    sync.RWMutex
	phase      string

	// 运行计数（增量，每秒 swap）
	sent       int64
	success    int64
	failed     int64
	retried    int64
	bytesIn    int64
	bytesOut   int64
	reserved   int64
	reqSeq     int64
	frameSeq   int64
	monSent    int64 // 熔断/收尾日志用的累计值（sent 每秒会被 swap 清零）
	monSuccess int64
	monFailed  int64
	activeVUs  int64 // 并发闸门占用（含等待限速令牌的 worker）
	inflight   int64 // 真正在途的请求数（指标里的 ActiveVUs）
	latency    [conf.StressLatencyBucketCount]int64
	status     [17]int64
	errKinds   [8]int64

	// 响应基线表（2026-11-02）：同任务内相同 Snippet 只回传引用，行内存 = 基线数 × 2KB
	// 量级。哈希 → 基线下标；比对全文防哈希碰撞（与爆破 HttpBruteDiff 同口径）。
	snippetMu      sync.Mutex
	snippetBases   []string
	snippetBaseIdx map[uint64]int32

	// 第一轮明细边界（2026-11-02）：cycle 持续施压模式下 = 载荷组合总数，只有全局序号
	// 小于它的请求采集明细（列表仅显示第一轮），后续轮次照常施压/计数；0 = 不限制。
	roundSize int64

	// 逐请求结果行（2026-10-31 用户需求）：随指标帧批量捎带，控制器只转发 GUI 不落库。
	rowsMu       sync.Mutex
	rowsBuf      []conf.StressResultRow
	rowsTotal    int64 // 已累计入缓冲的行数（含已刷出的）
	rowsBytes    int64 // 已缓存行的估算字节（上限 rowsMaxBytes）
	rowsDropped  int64 // 超过行数/字节上限后丢弃的行数
	rowsMaxTotal int64 // 单分片行数上限（默认 stressRowMaxTotal，测试可覆盖）
	rowsMaxBytes int64 // 单分片字节上限（默认 stressRowMaxBytes）

	// 累计（仅快照协程访问，snapMu 保护）
	snapMu      sync.Mutex
	cumLatency  [conf.StressLatencyBucketCount]int64
	cumStatus   [17]int64
	cumErr      [8]int64
	cumSent     int64
	cumSuccess  int64
	cumFailed   int64
	cumRetried  int64
	cumBytesIn  int64
	cumBytesOut int64
	lastSnap    time.Time

	pushMu     sync.Mutex
	pushFail   int32
	errMu      sync.Mutex
	finalErr   string
	finishOnce sync.Once
}

// ───────────────────────── 指令入口 ─────────────────────────

// stressTaskStart 控制器下发压测分片。
func stressTaskStart(conn net.Conn, tcpData conf.TcpDataType) {
	var plan conf.StressNodePlan
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &plan); err != nil ||
		strings.TrimSpace(plan.TaskIde) == "" || len(plan.Targets) == 0 {
		//压测任务参数解析失败: %v
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Stress-01"}, "", err)
		return
	}
	task, err := newStressTask(plan, tcpData.Command4Str)
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Stress-13"}, "", err)
		return
	}
	stressTaskRegistry.Lock()
	if old, ok := stressTaskRegistry.m[plan.TaskIde]; ok {
		atomic.StoreInt32(&old.stop, 1)
	}
	stressTaskRegistry.m[plan.TaskIde] = task
	stressTaskRegistry.Unlock()
	//压测任务 %s 启动（节点 %s，VU=%d，RPS=%d，目标=%d）
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Stress-02"}, "",
		plan.TaskIde, conf.GConf.UUID, task.baseVUs, task.baseRPS, len(task.targets))
	go task.run()
}

// stressTaskStop 停止压测分片。
func stressTaskStop(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.StressTaskControlReq
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || strings.TrimSpace(req.TaskIde) == "" {
		return
	}
	stressTaskRegistry.Lock()
	task := stressTaskRegistry.m[req.TaskIde]
	stressTaskRegistry.Unlock()
	if task != nil {
		atomic.StoreInt32(&task.stop, 1)
	}
	//压测任务 %s 已停止
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Stress-03"}, "", req.TaskIde)
}

// stressTaskPause 暂停/恢复压测分片。
func stressTaskPause(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.StressTaskControlReq
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil || strings.TrimSpace(req.TaskIde) == "" {
		return
	}
	stressTaskRegistry.Lock()
	task := stressTaskRegistry.m[req.TaskIde]
	stressTaskRegistry.Unlock()
	if task == nil {
		return
	}
	task.setPaused(req.Paused)
	//压测任务 %s 暂停/恢复：%v
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Stress-04"}, "", req.TaskIde, req.Paused)
}

// ───────────────────────── 初始化 ─────────────────────────

func newStressTask(plan conf.StressNodePlan, guiUUID string) (*stressTask, error) {
	// 目标归一（控制器已归一，这里兜底节点侧独立调用/旧控制器的场景）
	targets := make([]string, 0, len(plan.Targets))
	for _, t := range plan.Targets {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !strings.Contains(t, "://") {
			t = "http://" + t
		}
		u, err := url.Parse(t)
		if err != nil || u.Host == "" {
			conf.LogWarn(conf.LogOption{LangKey: "scan.Stress-11"}, "", t)
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			conf.LogWarn(conf.LogOption{LangKey: "scan.Stress-11"}, "", t)
			continue
		}
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("没有可用的压测目标")
	}

	cfg := plan.Conf
	method := strings.ToUpper(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = http.MethodGet
	}
	timeoutMs := cfg.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = stressDefaultTimeoutMs
	}
	if timeoutMs < stressMinTimeoutMs {
		timeoutMs = stressMinTimeoutMs
	}
	if timeoutMs > stressMaxTimeoutMs {
		timeoutMs = stressMaxTimeoutMs
	}

	body := []byte(cfg.Body)
	if cfg.BodyBase64 && cfg.Body != "" {
		if b, err := base64.StdEncoding.DecodeString(cfg.Body); err == nil {
			body = b
		}
	}
	header, hostHeader := parseStressHeaders(cfg.Headers)
	// 剥离 Accept-Encoding（2026-11-02 实证修复）：压测 Transport 关闭了自动解压
	//（DisableCompression=true），但用户模板头普遍带 Accept-Encoding: gzip, deflate
	//（浏览器/抓包原样复制）→ 服务端返回压缩体，成功断言（关键字/正则）匹配的是
	// 压缩字节，全部误判为失败（实测 m.xsssql.com 两任务 100% assert 失败、错误率 100%）。
	// 压测不关心压缩，统一让服务端返回明文，断言与统计口径才正确。
	header.Del("Accept-Encoding")
	if header.Get("User-Agent") == "" {
		header.Set("User-Agent", "TestSecScan-Stress/1.0")
	}
	if header.Get("Accept") == "" {
		header.Set("Accept", stressAcceptHeaderSample)
	}

	// 本机容量钳制（节点自保）
	localMaxVUs := stressLocalMaxVUs()
	localMaxRPS := stressLocalMaxRPS()
	baseVUs := plan.VUs
	if baseVUs <= 0 {
		baseVUs = 1
	}
	if baseVUs > localMaxVUs {
		conf.LogWarn(conf.LogOption{LangKey: "scan.Stress-09"}, "", baseVUs, localMaxVUs)
		baseVUs = localMaxVUs
	}
	baseRPS := plan.TargetRPS
	if localMaxRPS > 0 && baseRPS > localMaxRPS {
		conf.LogWarn(conf.LogOption{LangKey: "scan.Stress-10"}, "", baseRPS, localMaxRPS)
		baseRPS = localMaxRPS
	}
	if baseRPS < 0 {
		baseRPS = 0
	}
	maxWorkers := baseVUs
	for _, st := range cfg.Stages {
		if st.VUs > maxWorkers {
			maxWorkers = st.VUs
		}
	}
	if maxWorkers > localMaxVUs {
		maxWorkers = localMaxVUs
	}
	if maxWorkers < 1 {
		maxWorkers = 1
	}
	if method == http.MethodGet || method == http.MethodHead {
		body = nil // GET/HEAD 不带 body，避免服务端/中间件行为差异
	}

	// 代理
	var proxyFn func(*http.Request) (*url.URL, error)
	if p := strings.TrimSpace(cfg.Proxy); p != "" {
		if !strings.Contains(p, "://") {
			p = "http://" + p
		}
		if pu, err := url.Parse(p); err == nil && pu.Host != "" {
			proxyFn = http.ProxyURL(pu)
		}
	}

	transport := &http.Transport{
		Proxy: proxyFn,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          maxWorkers * 2,
		MaxIdleConnsPerHost:   maxWorkers,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true, // 压测不关心压缩；避免 gzip CPU 干扰延迟指标
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: cfg.IgnoreTLS,
			MinVersion:         tls.VersionTLS10,
		},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   time.Duration(timeoutMs) * time.Millisecond,
	}
	if !cfg.FollowRedirect {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	task := &stressTask{
		plan:         plan,
		guiUUID:      guiUUID,
		rowsMaxTotal: stressRowMaxTotal,
		rowsMaxBytes: stressRowMaxBytes,
		method:       method,
		header:       header,
		hostHeader:   hostHeader,
		body:         body,
		targets:      targets,
		baseVUs:      baseVUs,
		baseRPS:      baseRPS,
		maxWorkers:   maxWorkers,
		ctx:          context.Background(),
		client:       client,
		transport:    transport,
		phase:        conf.StressPhaseWork,
	}
	if task.plan.Conf.DurationSec <= 0 {
		task.plan.Conf.DurationSec = 60
	}
	task.hasVars, task.hasRand = stressTemplateHasVars(cfg.Headers, cfg.Body, targets)
	// 载荷变量（2026-10-31 用户需求）：§名§ → 载荷集按请求序号渲染（payloadIdx）。有载荷变量时
	// 强制走变量替换路径（目标/请求头/请求体都要替换 —— 缓存打散的关键）。
	// 保留 Conf.Vars 顺序：行结果的 Vals 与之同序，GUI 按下标渲染载荷列。
	task.varNames = make([]string, 0, len(cfg.Vars))
	task.varVals = make([][]string, 0, len(cfg.Vars))
	task.payloadMap = make(map[string][]string, len(cfg.Vars))
	for _, v := range cfg.Vars {
		name := strings.TrimSpace(v.Name)
		if name == "" || len(v.Payloads) == 0 {
			continue
		}
		task.varNames = append(task.varNames, name)
		task.varVals = append(task.varVals, v.Payloads)
		task.payloadMap[name] = v.Payloads
	}
	if len(task.varVals) > 0 {
		task.hasVars = true
	}
	task.payloadMode = strings.TrimSpace(cfg.PayloadMode)
	if task.payloadMode != conf.StressPayloadEven {
		task.payloadMode = conf.StressPayloadCycle // 缺省/未知值一律循环（旧 GUI 兼容）
	}
	task.totalReqs = cfg.TotalRequests
	task.roundSize = cfg.RoundSize
	// 响应体截断文本：仅小总量任务采集（大任务响应体在链路上白流，GUI 也不持久化）
	task.snippet = cfg.TotalRequests > 0 && cfg.TotalRequests <= stressSnippetMaxTotal
	// 断言原料需求（2026-10-31 SuccessRules）：一次性预计算，sendOnce 按标志决定保留哪些响应数据
	task.needBody = strings.TrimSpace(cfg.SuccessKeyword) != ""
	for i := range cfg.SuccessRules {
		switch cfg.SuccessRules[i].Target {
		case "headers", "full":
			task.needHeader = true
		case "status":
			// 状态码判定只看 resp.StatusCode，不需要任何响应文本
		default:
			task.needBody = true
		}
	}
	if baseRPS > 0 || stressStagesHaveRate(cfg.Stages) {
		task.limiter = newStressRateLimiter(baseRPS)
	}
	return task, nil
}

// ───────────────────────── 执行主体 ─────────────────────────

func (t *stressTask) run() {
	loadRegistered := false
	defer func() {
		if r := recover(); r != nil {
			conf.LogError(conf.LogOption{LangKey: "scan.Stress-05"}, "", t.plan.TaskIde, r)
			t.setFinalErr("panic")
		}
		if loadRegistered {
			conf.AddStressActiveVUs(-int64(t.maxWorkers))
		}
		t.finish()
		stressTaskRegistry.Lock()
		if stressTaskRegistry.m[t.plan.TaskIde] == t {
			delete(stressTaskRegistry.m, t.plan.TaskIde)
		}
		stressTaskRegistry.Unlock()
	}()

	// 统一起压：控制器给的是「下发瞬间控制器时钟 + 起压时刻」，直接用差值等待，
	// 不依赖节点与控制器时钟同步。等待窗口内并行做连接预热（见 warmUpConns），
	// 到点准点起压，预热做不完的部分随首批请求自然补齐。
	if delayMs := t.plan.StartAtMs - t.plan.ControllerNowMs; delayMs > 0 && delayMs < 30000 {
		t.startWarmUpConns(time.Duration(delayMs-stressWarmReserveMs) * time.Millisecond)
		time.Sleep(time.Duration(delayMs) * time.Millisecond)
	} else if delayMs >= 30000 {
		//压测任务 %s 等待统一起压 %s
		conf.LogInfo(conf.LogOption{LangKey: "scan.Stress-14"}, "", t.plan.TaskIde, time.Duration(delayMs)*time.Millisecond)
		t.startWarmUpConns(time.Duration(delayMs-stressWarmReserveMs) * time.Millisecond)
		time.Sleep(time.Duration(delayMs) * time.Millisecond)
	}

	conf.AddStressActiveVUs(int64(t.maxWorkers))
	loadRegistered = true
	// 起压屏障内用户已点暂停：不要启动计时，等恢复时再开始累计有效施压时间。
	if atomic.LoadInt32(&t.paused) == 1 {
		t.clock.pause()
	} else {
		t.clock.startNow()
	}
	t.lastSnap = time.Now()

	done := make(chan struct{})
	var monitorWG sync.WaitGroup
	monitorWG.Add(3)
	go func() { defer monitorWG.Done(); t.monitor(done) }()
	go func() { defer monitorWG.Done(); t.metricsLoop(done) }()
	// 行明细高速通道（2026-11-02）：与指标帧解耦，约 25ms 一批回传控制器内存池。
	go func() { defer monitorWG.Done(); t.rowsLoop(done) }()

	var wg sync.WaitGroup
	for i := 0; i < t.maxWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t.worker()
		}()
	}
	wg.Wait()
	close(done)
	monitorWG.Wait()
	t.transport.CloseIdleConnections()
	//压测任务 %s 完成：发送 %d，成功 %d，失败 %d，用时 %s
	conf.LogInfo(conf.LogOption{LangKey: "scan.Stress-08"}, "",
		t.plan.TaskIde, atomic.LoadInt64(&t.monSent), atomic.LoadInt64(&t.monSuccess), atomic.LoadInt64(&t.monFailed), t.clock.elapsed())
}

// ───────────────────────── 连接预热 ─────────────────────────

// startWarmUpConns 在统一起压屏障的等待窗口内异步预热连接池（2026-11-01 用户需求）：
// Go Transport 的 keep-alive 连接要发过请求才入 idle 池，首波 VU 全部冷启动建连时
// TCP+TLS 握手与服务端 accept 排队会把首秒延迟拉高数倍（实测短连接高并发下目标服务
// 甚至挂起 15s+），小任务整轮吞吐被拖垮。预热复用任务级 client（同代理/同 TLS 配置），
// 对每个目标发轻量 GET——连接建立即入池，响应直接丢弃，不计入任何指标/结果行。
// 准点起压不被推迟：等待窗口结束只是不再发起新的预热请求，已发起的继续等完整响应。
func (t *stressTask) startWarmUpConns(wait time.Duration) {
	if wait < stressWarmMinWindowMs*time.Millisecond {
		return
	}
	go t.warmUpConns(wait)
}

// warmUpConns 预热语义（2026-11-01 用户要求）：一条连接必须**等到完整响应**（建连 +
// 请求 + 读完整响应体）才算预热完成入池，绝不在半途砍断 —— 否则慢服务（TLS 握手/
// accept 排队）场景下预热请求白白超时，连接一条都没暖到。窗口 deadline 只限制
// 「发起新预热请求」的截止；已发起的请求以 client.Timeout 兜底跑完，完成一条入池一条，
// 起压后 worker 立即复用。失败静默忽略（预热只是尽力而为），未完成的连接随首批请求
// 自然补齐。
func (t *stressTask) warmUpConns(wait time.Duration) {
	deadline := time.Now().Add(wait)
	total := t.maxWorkers
	if total > stressWarmMaxConns {
		total = stressWarmMaxConns
	}
	sem := make(chan struct{}, stressWarmConcurrency)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		if time.Now().After(deadline) {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			defer func() { <-sem }()
			req, err := http.NewRequestWithContext(t.ctx, http.MethodGet, target, nil)
			if err != nil {
				return
			}
			resp, err := t.client.Do(req)
			if err != nil {
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}(t.targets[i%len(t.targets)])
	}
	wg.Wait()
}

// monitor 每 100ms 计算阶段/目标 VU/RPS，并处理截止、配额、错误率熔断。
func (t *stressTask) monitor(done <-chan struct{}) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	limit := t.durationLimit()
	// 起压即生效目标 VU/RPS（2026-11-02）：首个 ticker 在 100ms 后才到，此前 curVUs=0、
	// 所有 worker 空转——超短任务（几百毫秒跑完）白丢近 1/4 施压时间。先同步跑一步再进循环。
	if !t.monitorStep(limit) {
		return
	}
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
		}
		if !t.monitorStep(limit) {
			return
		}
	}
}

// monitorStep 一次阶段/目标计算与截止/配额/熔断判定；返回 false 表示任务应停止。
func (t *stressTask) monitorStep(limit time.Duration) bool {
	if t.isStopped() {
		return false
	}
	elapsed := t.clock.elapsed()
	phase, vus, rps := t.phaseAndTargets(elapsed)
	t.setPhase(phase)
	atomic.StoreInt64(&t.curVUs, int64(vus))
	atomic.StoreInt64(&t.curRPS, int64(rps))
	if t.limiter != nil {
		t.limiter.setRate(rps)
	}
	if limit > 0 && elapsed >= limit {
		t.setStop()
		return false
	}
	if t.plan.RequestQuota > 0 && atomic.LoadInt64(&t.reserved) >= t.plan.RequestQuota {
		atomic.StoreInt32(&t.quotaEnd, 1)
		t.setStop()
		return false
	}
	// 错误率熔断（可选）：累计失败率超过阈值即停止，避免把目标站打挂。
	if t.plan.Conf.MaxErrorRate > 0 {
		sent := atomic.LoadInt64(&t.monSent)
		failed := atomic.LoadInt64(&t.monFailed)
		if sent >= 100 && float64(failed)*100/float64(sent) > t.plan.Conf.MaxErrorRate {
			//压测任务 %s 错误率超阈值（%.2f%% > %.2f%%），自动停止
			conf.LogInfo(conf.LogOption{LangKey: "scan.Stress-12"}, "", t.plan.TaskIde,
				float64(failed)*100/float64(sent), t.plan.Conf.MaxErrorRate)
			t.setFinalErr("error_rate_exceeded")
			t.setStop()
			return false
		}
	}
	return true
}

// worker 单个 VU 的闭环循环。
func (t *stressTask) worker() {
	for {
		if t.isStopped() {
			return
		}
		if atomic.LoadInt32(&t.paused) == 1 || t.currentPhase() == conf.StressPhaseRest {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		targetVUs := int(atomic.LoadInt64(&t.curVUs))
		if targetVUs <= 0 {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		// 并发闸门：启动时按最大 VU 建 worker，运行时按当前目标 VU 放行；
		// 超出的 worker 空转，用于渐进/阶段/间歇模式动态调整。
		if atomic.AddInt64(&t.activeVUs, 1) > int64(targetVUs) {
			atomic.AddInt64(&t.activeVUs, -1)
			time.Sleep(5 * time.Millisecond)
			continue
		}
		if t.isStopped() {
			atomic.AddInt64(&t.activeVUs, -1)
			return
		}
		if !t.reserveQuota() {
			atomic.AddInt64(&t.activeVUs, -1)
			return
		}
		if t.limiter != nil && t.limiter.rateValue() > 0 {
			if !t.limiter.wait(func() bool {
				return t.isStopped() || atomic.LoadInt32(&t.paused) == 1
			}) {
				atomic.AddInt64(&t.activeVUs, -1)
				return
			}
		}
		atomic.AddInt64(&t.inflight, 1)
		t.doOne()
		atomic.AddInt64(&t.inflight, -1)
		atomic.AddInt64(&t.activeVUs, -1)
	}
}

// doOne 发一次请求并记账。
func (t *stressTask) doOne() {
	seq := atomic.AddInt64(&t.reqSeq, 1)
	target := t.targets[int(seq)%len(t.targets)]
	atomic.AddInt64(&t.sent, 1)
	atomic.AddInt64(&t.monSent, 1)

	start := time.Now()
	resp, reqBytes, respBytes, err := t.sendOnce(target, seq)
	latMs := float64(time.Since(start).Microseconds()) / 1000.0

	atomic.AddInt64(&t.bytesIn, respBytes)
	atomic.AddInt64(&t.bytesOut, reqBytes)

	// 逐请求结果行（2026-10-31 用户需求）：回填 GUI 爆破列表（会话态）。行聚合成本极低，
	// 全量采集、超上限丢弃；成功/失败口径与指标计数完全一致。
	row := conf.StressResultRow{Seq: seq, Status: 0, Length: respBytes, TimeMs: latMs}
	if len(t.varVals) > 0 {
		vals := make([]int64, len(t.varVals))
		for vi := range t.varVals {
			vals[vi] = int64(t.payloadIdx(vi, seq))
		}
		row.Vals = vals
	}
	if err != nil {
		kind := stressErrKind(err)
		atomic.AddInt64(&t.failed, 1)
		atomic.AddInt64(&t.monFailed, 1)
		atomic.AddInt64(&t.errKinds[stressErrKindIndex(kind)], 1)
		atomic.AddInt64(&t.latency[stressLatencyIndex(latMs)], 1)
		row.ErrKind = kind
		if t.withinFirstRound(seq) {
			t.appendRow(row)
		}
		return
	}
	atomic.AddInt64(&t.status[stressStatusIndex(resp.Status)], 1)
	atomic.AddInt64(&t.latency[stressLatencyIndex(latMs)], 1)
	row.Status = resp.Status
	if t.snippet && len(resp.Body) > 0 {
		body := resp.Body
		if len(body) > stressRowSnippetMaxByte {
			body = body[:stressRowSnippetMaxByte]
		}
		row.Snippet = string(body)
	}
	// 响应基线压缩（2026-11-02，与爆破结果同款）：相同响应只回传 BaseID 引用，
	// 避免逐行重复存 2KB 截断文本；无 Snippet/错误行标 -1。
	t.encodeSnippetBase(&row)
	if t.isSuccess(resp) {
		atomic.AddInt64(&t.success, 1)
		atomic.AddInt64(&t.monSuccess, 1)
		row.Success = true
		if rules := t.plan.Conf.SuccessRules; len(rules) > 0 {
			for i := range rules {
				if stressRuleHit(&rules[i], resp) {
					row.RuleHits = append(row.RuleHits, int32(i))
				}
			}
		}
	} else {
		atomic.AddInt64(&t.failed, 1)
		atomic.AddInt64(&t.monFailed, 1)
		atomic.AddInt64(&t.errKinds[stressErrKindIndex("assert")], 1)
	}
	if t.withinFirstRound(seq) {
		t.appendRow(row)
	}
}

// withinFirstRound 是否属于第一轮明细（2026-11-02，cycle 持续施压模式）：
// 全局请求序号 g = (seq-1)*分片总数 + 分片号（与 payloadIdx 同口径），g < roundSize 才采集；
// roundSize=0（total/even 模式）恒为 true。多轮的行不采集/不回传，控制内存与列表展示。
func (t *stressTask) withinFirstRound(seq int64) bool {
	if t.roundSize <= 0 {
		return true
	}
	shardTotal := t.plan.ShardTotal
	if shardTotal < 1 {
		shardTotal = 1
	}
	g := (seq-1)*int64(shardTotal) + int64(t.plan.ShardIndex)
	return g < t.roundSize
}

// stressAssertResp 单次请求的断言原料（2026-10-31 SuccessRules 按域匹配用）：
// Body=响应体；Header=协议头区文本（状态行+响应头，键排序 "Key: Value"，重建报文非原始字节）；
// Whole=完整包（Header + 空行 + Body）。仅在 t.needBody/needHeader 为真时按需组装，
// 未配置 SuccessRules 且无旧关键字时 Body 之外全为 nil（压测热路径零开销）。
type stressAssertResp struct {
	Status int
	Body   []byte
	Header []byte
	Whole  []byte
}

// sendOnce 构造并发送单个请求；响应体/协议头文本仅在断言需要时保留（t.needBody/t.needHeader，
// 启动时按 SuccessRules 与旧 SuccessKeyword 预计算 —— 压测每秒可能数千请求，不能无条件持有响应）。
func (t *stressTask) sendOnce(target string, seq int64) (out stressAssertResp, reqBytes, respBytes int64, err error) {
	reqURL := target
	body := t.body
	header := t.header
	if t.hasVars {
		reqURL = t.substitute(target, seq)
		body = t.substituteBytes(t.body, seq)
		header = t.headerWithVars(seq)
	} else {
		header = t.header.Clone()
	}
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, rerr := http.NewRequestWithContext(t.ctx, t.method, reqURL, reader)
	if rerr != nil {
		return stressAssertResp{}, 0, 0, rerr
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if t.hostHeader != "" {
		req.Host = t.substitute(t.hostHeader, seq)
	}
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
	}
	reqBytes = int64(len(t.method) + 1 + len(reqURL) + 11 + len(body))
	for k, vs := range header {
		for _, v := range vs {
			reqBytes += int64(len(k) + 2 + len(v) + 2)
		}
	}

	resp, derr := t.client.Do(req)
	if derr != nil {
		return stressAssertResp{}, reqBytes, 0, derr
	}
	defer resp.Body.Close()

	// 响应体保留策略（互斥分支）：
	//   needBody —— 旧关键字断言或规则里含 响应包/完整包 域：限幅 2MB 读全量供断言；
	//   snippet  —— 小总量任务（TotalRequests ≤ stressSnippetMaxTotal）给结果行采集
	//               响应体截断文本（doOne 里再截到 stressRowSnippetMaxByte）；
	//   都不要    —— 零拷贝直弃（压测热路径不做多余分配）。
	switch {
	case t.needBody:
		data, _ := io.ReadAll(io.LimitReader(resp.Body, stressMaxKeywordBody))
		respBytes = int64(len(data))
		rest, _ := io.Copy(io.Discard, resp.Body)
		respBytes += rest
		out.Body = data
	case t.snippet:
		data, _ := io.ReadAll(io.LimitReader(resp.Body, stressRowSnippetMaxByte))
		respBytes = int64(len(data))
		rest, _ := io.Copy(io.Discard, resp.Body)
		respBytes += rest
		out.Body = data
	default:
		respBytes, _ = io.Copy(io.Discard, resp.Body)
	}
	out.Status = resp.StatusCode
	// 协议头区/完整包文本（2026-10-31 SuccessRules）：按 resp.Status + resp.Header 重建
	//（键排序的 "Key: Value" 行，非原始字节 —— 包含/正则匹配够用，压测热路径不缓存原始头）
	if t.needHeader {
		out.Header = stressHeaderText(resp)
		if out.Body != nil {
			whole := make([]byte, 0, len(out.Header)+2+len(out.Body))
			whole = append(whole, out.Header...)
			whole = append(whole, '\r', '\n', '\r', '\n')
			whole = append(whole, out.Body...)
			out.Whole = whole
		} else {
			out.Whole = out.Header
		}
	}
	return out, reqBytes, respBytes, nil
}

// stressHeaderText 从 http.Response 重建协议头区文本（状态行 + 响应头）：
// 与 GUI/爆破侧"空行分隔符之前"的口径对齐（含状态行）；响应头键排序保证同一响应的文本稳定。
func stressHeaderText(resp *http.Response) []byte {
	var b bytes.Buffer
	b.WriteString(resp.Proto)
	b.WriteByte(' ')
	b.WriteString(resp.Status)
	b.WriteString("\r\n")
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range resp.Header[k] {
			b.WriteString(k)
			b.WriteString(": ")
			b.WriteString(v)
			b.WriteString("\r\n")
		}
	}
	return b.Bytes()
}

// ───────────────────────── 指标帧 ─────────────────────────

func (t *stressTask) metricsLoop(done <-chan struct{}) {
	intervalMs := t.plan.Conf.SampleIntervalMs
	if intervalMs < stressMinSampleMs || intervalMs > stressMaxSampleMs {
		intervalMs = stressDefaultSampleMs
	}
	ticker := time.NewTicker(time.Duration(intervalMs) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if atomic.LoadInt32(&t.finished) == 1 {
				return
			}
			frame := t.snapshot(false, false, false)
			t.push(frame, false)
		}
	}
}

// rowsLoop 行明细高速通道（2026-11-02）：每 stressRowsFrameMs 取一批行（≤2000 行/256KB）
// 发 scan/stressTaskRows。任务收尾时 finish 会把剩余行分批倒空；行不入指标帧，
// 控制器只存内存池（GUI 分页拉取），节点侧不再受"每秒一帧"的限速。
func (t *stressTask) rowsLoop(done <-chan struct{}) {
	ticker := time.NewTicker(stressRowsFrameMs * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			rows, truncated := t.drainRows(stressRowPerFrame, stressRowFrameMaxBytes)
			if len(rows) > 0 || truncated {
				t.pushRows(rows, truncated)
			}
		}
	}
}

// pushRows 发送一批行（失败静默：行是辅助明细，不触发任务终止；控制器的连续上报
// 失败保护仍由指标帧负责）。
func (t *stressTask) pushRows(rows []conf.StressResultRow, truncated bool) {
	if len(rows) == 0 && !truncated {
		return
	}
	// 与其它上报路径一致：SendTcpDataJson 未初始化（单测/启动早期）时静默跳过。
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "stressTaskRows", t.guiUUID, "", t.plan.TaskIde,
		conf.StressTaskRowsPush{
			TaskIde: t.plan.TaskIde, NodeUUID: conf.GConf.UUID,
			Rows: rows, RowsTruncated: truncated,
		})
}

// snapshot 把增量计数交换成快照（累计值同步累加）。
func (t *stressTask) snapshot(final, stopped, paused bool) *conf.StressMetricsFrame {
	t.snapMu.Lock()
	defer t.snapMu.Unlock()

	now := time.Now()
	interval := now.Sub(t.lastSnap)
	if interval <= 0 {
		interval = time.Second
	}
	t.lastSnap = now

	f := &conf.StressMetricsFrame{
		TaskIde:    t.plan.TaskIde,
		NodeUUID:   conf.GConf.UUID,
		Seq:        atomic.AddInt64(&t.frameSeq, 1),
		TsMs:       now.UnixMilli(),
		IntervalMs: int(interval / time.Millisecond),
		Phase:      t.currentPhase(),
		ActiveVUs:  int(atomic.LoadInt64(&t.inflight)),
		TargetVUs:  int(atomic.LoadInt64(&t.curVUs)),
		Finished:   final,
		Stopped:    stopped,
		Paused:     paused,
		Err:        t.getFinalErr(),
	}
	if t.plan.RequestQuota > 0 && atomic.LoadInt32(&t.quotaEnd) == 1 {
		f.Stopped = true
	}

	f.Sent = atomic.SwapInt64(&t.sent, 0)
	f.Success = atomic.SwapInt64(&t.success, 0)
	f.Failed = atomic.SwapInt64(&t.failed, 0)
	f.Retried = atomic.SwapInt64(&t.retried, 0)
	f.BytesIn = atomic.SwapInt64(&t.bytesIn, 0)
	f.BytesOut = atomic.SwapInt64(&t.bytesOut, 0)

	t.cumSent += f.Sent
	t.cumSuccess += f.Success
	t.cumFailed += f.Failed
	t.cumRetried += f.Retried
	t.cumBytesIn += f.BytesIn
	t.cumBytesOut += f.BytesOut

	f.LatencyBuckets = make([]int64, conf.StressLatencyBucketCount)
	for i := 0; i < conf.StressLatencyBucketCount; i++ {
		f.LatencyBuckets[i] = atomic.SwapInt64(&t.latency[i], 0)
		t.cumLatency[i] += f.LatencyBuckets[i]
	}
	f.StatusCodes = map[string]int64{}
	for i, label := range stressStatusCodeLabels {
		v := atomic.SwapInt64(&t.status[i], 0)
		t.cumStatus[i] += v
		if v > 0 {
			f.StatusCodes[label] = v
		}
	}
	if v := atomic.SwapInt64(&t.status[len(stressStatusCodeLabels)], 0); v > 0 {
		f.StatusCodes["other"] = v
		t.cumStatus[len(stressStatusCodeLabels)] += v
	}
	f.ErrKinds = map[string]int64{}
	for i, label := range stressErrKindLabels {
		v := atomic.SwapInt64(&t.errKinds[i], 0)
		t.cumErr[i] += v
		if v > 0 {
			f.ErrKinds[label] = v
		}
	}

	f.TotalSent = t.cumSent
	f.TotalSuccess = t.cumSuccess
	f.TotalFailed = t.cumFailed
	f.TotalRetried = t.cumRetried
	f.TotalBytesIn = t.cumBytesIn
	f.TotalBytesOut = t.cumBytesOut

	f.CumLatencyBuckets = make([]int64, conf.StressLatencyBucketCount)
	copy(f.CumLatencyBuckets, t.cumLatency[:])
	f.CumStatusCodes = map[string]int64{}
	for i, label := range stressStatusCodeLabels {
		if t.cumStatus[i] > 0 {
			f.CumStatusCodes[label] = t.cumStatus[i]
		}
	}
	if t.cumStatus[len(stressStatusCodeLabels)] > 0 {
		f.CumStatusCodes["other"] = t.cumStatus[len(stressStatusCodeLabels)]
	}
	f.CumErrKinds = map[string]int64{}
	for i, label := range stressErrKindLabels {
		if t.cumErr[i] > 0 {
			f.CumErrKinds[label] = t.cumErr[i]
		}
	}
	if sec := interval.Seconds(); sec > 0 {
		f.AchievedRPS = float64(f.Sent) / sec
	}
	// 逐请求结果行（2026-11-02 改独立高速通道）：指标帧不再捎带行，行由 rowsLoop 经
	// scan/stressTaskRows 回传（约 25ms 一批），控制器入内存池供 GUI 分页 —— 指标/状态
	// 推送不会被行大帧挤占。
	return f
}

// push 上报一帧；连续失败达到阈值时自动停止（控制器失联保护）。
func (t *stressTask) push(frame *conf.StressMetricsFrame, final bool) {
	t.pushMu.Lock()
	defer t.pushMu.Unlock()
	if !final && atomic.LoadInt32(&t.finished) == 1 {
		return
	}
	cmd := "stressTaskMetrics"
	if final {
		cmd = "stressTaskDone"
	}
	// 与其它上报路径一致：SendTcpDataJson 未初始化（单测/启动早期）时静默跳过。
	// 旧实现直接调用会在测试环境下异步 finish 晚于全局还原时 nil 解引用崩溃。
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	err := conf.Call.SendTcpDataJson(nil, "scan", cmd, t.guiUUID, "", t.plan.TaskIde, frame)
	if err != nil {
		n := atomic.AddInt32(&t.pushFail, 1)
		conf.LogError(conf.LogOption{LangKey: "scan.Stress-06"}, "", t.plan.TaskIde, err)
		if n >= stressPushFailThreshold && !final {
			//压测任务 %s 连续 %d 次发送失败，自动停止
			conf.LogInfo(conf.LogOption{LangKey: "scan.Stress-07"}, "", t.plan.TaskIde, n)
			t.setFinalErr("controller_lost")
			t.setStop()
		}
		return
	}
	atomic.StoreInt32(&t.pushFail, 0)
}

// finish 发最终帧（仅一次）；最终帧限了行数，剩余结果行按批补发倒空（控制器对多帧 final 幂等）。
func (t *stressTask) finish() {
	t.finishOnce.Do(func() {
		atomic.StoreInt32(&t.finished, 1)
		frame := t.snapshot(true, t.isStopped(), atomic.LoadInt32(&t.paused) == 1)
		t.push(frame, true)
		for i := 0; i < stressFinalRowFlushRounds; i++ {
			rows, truncated := t.drainRows(stressRowFinalFrame, stressRowFrameMaxBytes)
			if len(rows) == 0 {
				break
			}
			t.pushRows(rows, truncated)
		}
	})
}

// ───────────────────────── 阶段 / 时长 / 暂停 ─────────────────────────

// durationLimit 有效施压时长（暂停不计；阶段表/间歇循环取较小值）。
func (t *stressTask) durationLimit() time.Duration {
	cfg := t.plan.Conf
	d := time.Duration(cfg.DurationSec) * time.Second
	if len(cfg.Stages) > 0 {
		sum := 0
		for _, st := range cfg.Stages {
			if st.DurationSec > 0 {
				sum += st.DurationSec
			}
		}
		if sum > 0 && (d <= 0 || time.Duration(sum)*time.Second < d) {
			d = time.Duration(sum) * time.Second
		}
	}
	if cfg.IntervalMode && cfg.Cycles > 0 {
		work := cfg.WorkSec
		if work <= 0 {
			work = 30
		}
		rest := cfg.RestSec
		if rest < 0 {
			rest = 0
		}
		cyc := time.Duration(cfg.Cycles*(work+rest)) * time.Second
		if cyc > 0 && (d <= 0 || cyc < d) {
			d = cyc
		}
	}
	return d
}

// phaseAndTargets 根据有效施压时间计算当前阶段与目标 VU/RPS。
func (t *stressTask) phaseAndTargets(elapsed time.Duration) (string, int, int) {
	cfg := t.plan.Conf
	if atomic.LoadInt32(&t.paused) == 1 {
		return conf.StressPhasePaused, 0, 0
	}
	// 阶段表优先
	if len(cfg.Stages) > 0 {
		acc := 0
		sec := int(elapsed.Seconds())
		for _, st := range cfg.Stages {
			if st.DurationSec <= 0 {
				continue
			}
			if sec < acc+st.DurationSec {
				return conf.StressPhaseWork, t.clampVUs(st.VUs), t.clampRPS(st.TargetRPS)
			}
			acc += st.DurationSec
		}
		return conf.StressPhaseStopping, 0, 0
	}
	// 间歇：工作/休息
	if cfg.IntervalMode {
		work := cfg.WorkSec
		if work <= 0 {
			work = 30
		}
		rest := cfg.RestSec
		if rest <= 0 {
			rest = 10
		}
		if cfg.Cycles > 0 && int(elapsed.Seconds()) >= cfg.Cycles*(work+rest) {
			return conf.StressPhaseStopping, 0, 0
		}
		if int(elapsed.Seconds())%(work+rest) >= work {
			return conf.StressPhaseRest, 0, 0
		}
	}
	// 渐进
	if cfg.RampUpSec > 0 && elapsed < time.Duration(cfg.RampUpSec)*time.Second {
		p := float64(elapsed) / float64(time.Duration(cfg.RampUpSec)*time.Second)
		if p < 0.01 {
			p = 0.01
		}
		vus := int(float64(t.baseVUs) * p)
		if vus < 1 {
			vus = 1
		}
		rps := int(float64(t.baseRPS) * p)
		return conf.StressPhaseRamp, t.clampVUs(vus), t.clampRPS(rps)
	}
	return conf.StressPhaseWork, t.baseVUs, t.baseRPS
}

func (t *stressTask) clampVUs(v int) int {
	if v < 1 {
		v = 1
	}
	max := stressLocalMaxVUs()
	if v > max {
		v = max
	}
	if v > stressHardMaxVUs {
		v = stressHardMaxVUs
	}
	return v
}

func (t *stressTask) clampRPS(v int) int {
	if v < 0 {
		return 0
	}
	max := stressLocalMaxRPS()
	if max > 0 && v > max {
		v = max
	}
	if v > stressHardMaxRPS {
		v = stressHardMaxRPS
	}
	return v
}

func (t *stressTask) isStopped() bool { return atomic.LoadInt32(&t.stop) == 1 }

func (t *stressTask) setStop() { atomic.StoreInt32(&t.stop, 1) }

func (t *stressTask) setPaused(p bool) {
	if p {
		if atomic.CompareAndSwapInt32(&t.paused, 0, 1) {
			t.clock.pause()
		}
		return
	}
	if atomic.CompareAndSwapInt32(&t.paused, 1, 0) {
		t.clock.resume()
	}
}

func (t *stressTask) reserveQuota() bool {
	if t.plan.RequestQuota <= 0 {
		return true
	}
	n := atomic.AddInt64(&t.reserved, 1)
	if n > t.plan.RequestQuota {
		atomic.AddInt64(&t.reserved, -1)
		atomic.StoreInt32(&t.quotaEnd, 1)
		t.setStop()
		return false
	}
	return true
}

func (t *stressTask) setPhase(p string) {
	t.phaseMu.Lock()
	t.phase = p
	t.phaseMu.Unlock()
}

func (t *stressTask) currentPhase() string {
	t.phaseMu.RLock()
	defer t.phaseMu.RUnlock()
	if t.phase == "" {
		return conf.StressPhaseWork
	}
	return t.phase
}

func (t *stressTask) setFinalErr(s string) {
	t.errMu.Lock()
	if t.finalErr == "" {
		t.finalErr = s
	}
	t.errMu.Unlock()
}

func (t *stressTask) getFinalErr() string {
	t.errMu.Lock()
	defer t.errMu.Unlock()
	return t.finalErr
}

// ───────────────────────── 请求构造 ─────────────────────────

func parseStressHeaders(text string) (http.Header, string) {
	h := http.Header{}
	host := ""
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if strings.EqualFold(k, "Host") {
			host = v
			continue
		}
		h.Add(k, v)
	}
	return h, host
}

func stressTemplateHasVars(headers, body string, targets []string) (has, hasRand bool) {
	check := func(s string) {
		if strings.Contains(s, "${seq}") || strings.Contains(s, "${uuid}") || strings.Contains(s, "${ts}") {
			has = true
		}
		if strings.Contains(s, "${rand:") {
			has = true
			hasRand = true
		}
	}
	check(headers)
	check(body)
	for _, t := range targets {
		check(t)
	}
	return
}

// payloadIdx 第 vi 个载荷变量在第 seq 个请求上的取值下标（0 起）。
// 全局请求号 g = (seq-1)*分片总数 + 本分片号（0 基，多分片错开不重不漏）：
//   - 循环 cycle：里程表进制 —— 第 vi 位 = (g / 前面各位数的乘积) % 本变量条数。
//     单变量即 g%条数 纯轮转；多变量按组合顺序精确枚举（总发包数=组合总数时恰好各一次）。
//   - 均分 even ：第 vi 位 = g*本变量条数/总发包数 —— 载荷集在总量上等距展开
//     （每条载荷均摊发包数；总发包数小于条数时等距抽样，首尾必含）。
func (t *stressTask) payloadIdx(vi int, seq int64) int {
	n := len(t.varVals[vi])
	if n <= 0 {
		return 0
	}
	shardTotal := t.plan.ShardTotal
	if shardTotal < 1 {
		shardTotal = 1
	}
	g := (seq-1)*int64(shardTotal) + int64(t.plan.ShardIndex)
	if g < 0 {
		g = 0
	}
	if t.payloadMode == conf.StressPayloadEven && t.totalReqs > 0 {
		idx := g * int64(n) / t.totalReqs
		if idx >= int64(n) {
			idx = int64(n - 1)
		}
		return int(idx)
	}
	stride := int64(1)
	for i := 0; i < vi; i++ {
		m := int64(len(t.varVals[i]))
		if m > 0 && stride > math.MaxInt64/m {
			stride = 0 // 里程数溢出（超大组合）：高位退化按纯轮转取值
			break
		}
		stride *= m
	}
	if stride <= 0 {
		idx := g % int64(n)
		if idx < 0 {
			idx += int64(n)
		}
		return int(idx)
	}
	idx := (g / stride) % int64(n)
	if idx < 0 {
		idx += int64(n)
	}
	return int(idx)
}

// fnv1a64 FNV-1a 64 位哈希（Snippet 基线去重键；比对全文防碰撞）。
func fnv1a64(s string) uint64 {
	const off = 14695981039346656037
	const prime = 1099511628211
	h := uint64(off)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}

// encodeSnippetBase 给一行做「响应基线 + 引用」编码（2026-11-02）：
//   - 无 Snippet（未开启采集/错误行）：BaseID=-1；
//   - 命中已有基线（哈希命中且全文一致）：只回传 BaseID，Snippet 置空；
//   - 新响应且基线未满：登记新基线，Snippet 保留（GUI 先登记再引用）；
//   - 基线已满：BaseID=-1 + Snippet 保留（GUI 按旧语义独立存储，不丢数据）。
func (t *stressTask) encodeSnippetBase(row *conf.StressResultRow) {
	if row.Snippet == "" {
		row.BaseID = -1
		return
	}
	h := fnv1a64(row.Snippet)
	t.snippetMu.Lock()
	if t.snippetBaseIdx == nil {
		t.snippetBaseIdx = make(map[uint64]int32, stressSnippetBaseMax)
	}
	if idx, ok := t.snippetBaseIdx[h]; ok && int(idx) < len(t.snippetBases) && t.snippetBases[idx] == row.Snippet {
		row.BaseID = idx
		row.Snippet = "" // 与基线完全一致：只回传引用
		t.snippetMu.Unlock()
		return
	}
	if len(t.snippetBases) < stressSnippetBaseMax {
		idx := int32(len(t.snippetBases))
		t.snippetBases = append(t.snippetBases, row.Snippet)
		t.snippetBaseIdx[h] = idx
		row.BaseID = idx
		t.snippetMu.Unlock()
		return
	}
	t.snippetMu.Unlock()
	row.BaseID = -1 // 基线满：独立存储（避免哈希表继续膨胀）
}

// appendRow 累计一行逐请求结果（超过单分片上限后丢弃并记数，GUI 侧以 RowsTruncated 提示）。
func (t *stressTask) appendRow(row conf.StressResultRow) {
	size := stressRowSize(&row)
	t.rowsMu.Lock()
	maxTotal, maxBytes := t.rowsMaxTotal, t.rowsMaxBytes
	if maxTotal <= 0 {
		maxTotal = stressRowMaxTotal
	}
	if maxBytes <= 0 {
		maxBytes = stressRowMaxBytes
	}
	if t.rowsTotal >= maxTotal || t.rowsBytes+size > maxBytes {
		t.rowsDropped++
		t.rowsMu.Unlock()
		return
	}
	t.rowsTotal++
	t.rowsBytes += size
	t.rowsBuf = append(t.rowsBuf, row)
	t.rowsMu.Unlock()
}

// drainRows 取出缓冲里的行（最多 max 行，余量留到下一帧）；truncated=本次会话曾丢行。
// stressRowSize 行序列化后的近似字节数（切帧预算用；不要求精确，只要不错量级）。
func stressRowSize(r *conf.StressResultRow) int64 {
	n := int64(len(r.Snippet)+len(r.ErrKind)) + 64
	n += int64(len(r.Vals))*8 + int64(len(r.RuleHits))*4
	return n
}

// drainRows 取出缓冲里的行（同时受 maxRows 与 maxBytes 约束，余量留到下一帧）；
// truncated=本次会话曾丢行。字节预算保证单帧不会被大量响应体截断文本撑爆（2026-11-02）。
func (t *stressTask) drainRows(maxRows int, maxBytes int64) ([]conf.StressResultRow, bool) {
	t.rowsMu.Lock()
	defer t.rowsMu.Unlock()
	truncated := t.rowsDropped > 0
	if len(t.rowsBuf) == 0 {
		return nil, truncated
	}
	n := len(t.rowsBuf)
	if maxRows > 0 && n > maxRows {
		n = maxRows
	}
	if maxBytes > 0 {
		var sum int64
		for i := 0; i < n; i++ {
			sum += stressRowSize(&t.rowsBuf[i])
			if sum > maxBytes && i > 0 { // 至少带 1 行，避免超大字行永远发不出去
				n = i
				break
			}
		}
	}
	if n < len(t.rowsBuf) {
		out := make([]conf.StressResultRow, n)
		copy(out, t.rowsBuf[:n])
		rest := make([]conf.StressResultRow, len(t.rowsBuf)-n)
		copy(rest, t.rowsBuf[n:])
		t.rowsBuf = rest
		return out, truncated
	}
	out := t.rowsBuf
	t.rowsBuf = nil
	return out, truncated
}

func (t *stressTask) substitute(s string, seq int64) string {
	if s == "" {
		return s
	}
	if strings.Contains(s, "${seq}") {
		s = strings.ReplaceAll(s, "${seq}", strconv.FormatInt(seq, 10))
	}
	if strings.Contains(s, "${uuid}") {
		s = strings.ReplaceAll(s, "${uuid}", stressUUID())
	}
	if strings.Contains(s, "${ts}") {
		s = strings.ReplaceAll(s, "${ts}", strconv.FormatInt(time.Now().UnixMilli(), 10))
	}
	if t.hasRand && strings.Contains(s, "${rand:") {
		s = reStressRandVar.ReplaceAllStringFunc(s, func(m string) string {
			sub := reStressRandVar.FindStringSubmatch(m)
			if len(sub) != 3 {
				return m
			}
			lo, _ := strconv.ParseInt(sub[1], 10, 64)
			hi, _ := strconv.ParseInt(sub[2], 10, 64)
			if hi < lo {
				lo, hi = hi, lo
			}
			return strconv.FormatInt(lo+rand.Int64N(hi-lo+1), 10)
		})
	}
	// §载荷变量§（2026-10-31 用户需求）：按下标渲染，取值公式见 payloadIdx
	//（循环=里程表进制逐位取值，均分=等距展开；多分片按 g 错开）。
	for vi, name := range t.varNames {
		token := "§" + name + "§"
		if !strings.Contains(s, token) {
			continue
		}
		s = strings.ReplaceAll(s, token, t.varVals[vi][t.payloadIdx(vi, seq)])
	}
	return s
}

func (t *stressTask) substituteBytes(b []byte, seq int64) []byte {
	if len(b) == 0 {
		return b
	}
	return []byte(t.substitute(string(b), seq))
}

func (t *stressTask) headerWithVars(seq int64) http.Header {
	out := make(http.Header, len(t.header))
	for k, vs := range t.header {
		nv := make([]string, len(vs))
		for i, v := range vs {
			nv[i] = t.substitute(v, seq)
		}
		out[k] = nv
	}
	return out
}

func stressUUID() string {
	return fmt.Sprintf("%016x%016x", rand.Uint64(), uint64(time.Now().UnixNano()))
}

// isSuccess 单请求成功判定（2026-10-31 双路径）：
//   - SuccessRules 非空（新 GUI）：勾「成功认定标记符」的行逐条 OR —— 任一规则命中即成功，
//     旧字段忽略（GUI 会同时填旧字段仅作旧节点兼容）；
//   - SuccessRules 空（旧 GUI）：旧口径 AND —— 状态码在 SuccessStatusCodes 内 且
//     SuccessKeyword 任一行命中（关键字空 = 仅看状态码）。
func (t *stressTask) isSuccess(r stressAssertResp) bool {
	if rules := t.plan.Conf.SuccessRules; len(rules) > 0 {
		for i := range rules {
			if stressRuleHit(&rules[i], r) {
				return true
			}
		}
		return false
	}
	if !stressStatusAllowed(r.Status, t.plan.Conf.SuccessStatusCodes) {
		return false
	}
	kw := strings.TrimSpace(t.plan.Conf.SuccessKeyword)
	if kw == "" {
		return true
	}
	// 多行 = 任一命中即成功（2026-10-30 压测并入爆破列表：GUI 把③返回包处理里
	// 勾了「成功」的关键字逐行拼进 SuccessKeyword；旧 GUI 单行关键词行为不变）
	for _, line := range strings.Split(strings.ReplaceAll(kw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if bytes.Contains(r.Body, []byte(line)) {
			return true
		}
	}
	return false
}

// stressRuleHit 单条成功断言规则（2026-10-31，与 GUI ③返回匹配字符「匹配位置」同口径）：
// 'status'=状态码规格解析；”=响应包（响应体）；'headers'=协议头区；'full'=完整包；
// 未知取值按响应包兜底（与爆破关键字 Target 的 default 分支同策略）。
func stressRuleHit(rule *conf.StressSuccessRule, r stressAssertResp) bool {
	switch rule.Target {
	case "status":
		return stressStatusAllowed(r.Status, rule.Text)
	case "headers":
		return stressMatchRuleText(rule, r.Header)
	case "full":
		return stressMatchRuleText(rule, r.Whole)
	default:
		return stressMatchRuleText(rule, r.Body)
	}
}

// stressMatchRuleText 文本/正则匹配一段响应文本（与爆破侧 bruteMatchKeywordItems 的
// 匹配降级策略同口径：非法正则回退文本包含；大小写不敏感 = 字节串小写比对）。
func stressMatchRuleText(rule *conf.StressSuccessRule, hay []byte) bool {
	if len(hay) == 0 {
		return false
	}
	kw := strings.TrimSpace(rule.Text)
	if kw == "" {
		return false
	}
	if rule.UseRegex {
		pattern := kw
		if rule.CaseInsensitive {
			pattern = "(?i)" + kw
		}
		if re, err := regexp.Compile(pattern); err == nil {
			return re.Match(hay)
		}
		// 非法正则降级为文本包含（继续往下走）
	}
	if rule.CaseInsensitive {
		return bytes.Contains(bytes.ToLower(hay), bytes.ToLower([]byte(kw)))
	}
	return bytes.Contains(hay, []byte(kw))
}

func stressStatusAllowed(status int, spec string) bool {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return status >= 200 && status < 400
	}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.Index(part, "-"); i > 0 {
			lo, err1 := strconv.Atoi(strings.TrimSpace(part[:i]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(part[i+1:]))
			if err1 == nil && err2 == nil && status >= lo && status <= hi {
				return true
			}
			continue
		}
		if v, err := strconv.Atoi(part); err == nil && status == v {
			return true
		}
	}
	return false
}

func stressStatusIndex(status int) int {
	for i, label := range stressStatusCodeLabels {
		if v, _ := strconv.Atoi(label); v == status {
			return i
		}
	}
	return len(stressStatusCodeLabels)
}

func stressErrKindIndex(kind string) int {
	for i, label := range stressErrKindLabels {
		if label == kind {
			return i
		}
	}
	return len(stressErrKindLabels) - 1
}

func stressLatencyIndex(ms float64) int {
	for i, bound := range conf.StressLatencyBoundsMs {
		if ms <= bound {
			return i
		}
	}
	return conf.StressLatencyBucketCount - 1
}

func stressErrKind(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return "refused"
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return "reset"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "eof"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host") || strings.Contains(msg, "server misbehaving"):
		return "dns"
	case strings.Contains(msg, "connection refused"):
		return "refused"
	case strings.Contains(msg, "tls") || strings.Contains(msg, "certificate") || strings.Contains(msg, "x509"):
		return "tls"
	case strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe"):
		return "reset"
	case strings.Contains(msg, "eof"):
		return "eof"
	}
	return "other"
}

// ───────────────────────── 容量与限速 ─────────────────────────

// stressLocalMaxVUs 本机压测 VU 上限：scan.StressMaxVU（0=按 CPU 推导，默认 CPU×100，至少 200）。
func stressLocalMaxVUs() int {
	v := T.ToInt(conf.GetYaml("scan.StressMaxVU", 0))
	if v <= 0 {
		v = runtime.NumCPU() * 100
		if v < 200 {
			v = 200
		}
	}
	if v > stressHardMaxVUs {
		v = stressHardMaxVUs
	}
	return v
}

// stressLocalMaxRPS 本机压测速率上限：scan.StressMaxRPS（0=不限制）。
func stressLocalMaxRPS() int {
	v := T.ToInt(conf.GetYaml("scan.StressMaxRPS", 0))
	if v < 0 {
		v = 0
	}
	if v > stressHardMaxRPS {
		v = stressHardMaxRPS
	}
	return v
}

func stressStagesHaveRate(stages []conf.StressStage) bool {
	for _, st := range stages {
		if st.TargetRPS > 0 {
			return true
		}
	}
	return false
}

// stressRateLimiter 可动态调速的令牌桶（rate<=0 = 不限速）。
type stressRateLimiter struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newStressRateLimiter(rps int) *stressRateLimiter {
	l := &stressRateLimiter{}
	l.setRate(rps)
	return l
}

func (l *stressRateLimiter) setRate(rps int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rps <= 0 {
		l.rate = 0
		l.tokens = 0
		l.last = time.Now()
		return
	}
	l.rate = float64(rps)
	burst := float64(rps) / 50 // 20ms 的量：兼顾短突发与限速精度
	if burst < 1 {
		burst = 1
	}
	if burst > 20000 {
		burst = 20000
	}
	l.burst = burst
	if l.last.IsZero() {
		l.last = time.Now()
		l.tokens = burst
	}
	if l.tokens > l.burst {
		l.tokens = l.burst
	}
}

func (l *stressRateLimiter) rateValue() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rate
}

// wait 取一个令牌；stop 返回 true 时放弃。
func (l *stressRateLimiter) wait(stop func() bool) bool {
	for {
		if stop != nil && stop() {
			return false
		}
		l.mu.Lock()
		now := time.Now()
		if l.rate <= 0 {
			l.mu.Unlock()
			return true
		}
		if l.last.IsZero() {
			l.last = now
			l.tokens = l.burst
		}
		l.tokens += now.Sub(l.last).Seconds() * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return true
		}
		need := (1 - l.tokens) / l.rate
		l.mu.Unlock()
		d := time.Duration(need * float64(time.Second))
		if d < time.Millisecond {
			d = time.Millisecond
		}
		if d > 200*time.Millisecond {
			d = 200 * time.Millisecond
		}
		time.Sleep(d)
	}
}

// ───────────────────────── 有效施压时钟 ─────────────────────────

// stressClock 只统计"未暂停"的施压时间：截止判断与阶段切换都用它。
type stressClock struct {
	mu    sync.Mutex
	accum time.Duration
	start time.Time
}

func (c *stressClock) startNow() {
	c.mu.Lock()
	c.start = time.Now()
	c.mu.Unlock()
}

func (c *stressClock) pause() {
	c.mu.Lock()
	if !c.start.IsZero() {
		c.accum += time.Since(c.start)
		c.start = time.Time{}
	}
	c.mu.Unlock()
}

func (c *stressClock) resume() {
	c.mu.Lock()
	if c.start.IsZero() {
		c.start = time.Now()
	}
	c.mu.Unlock()
}

func (c *stressClock) elapsed() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.start.IsZero() {
		return c.accum
	}
	return c.accum + time.Since(c.start)
}
