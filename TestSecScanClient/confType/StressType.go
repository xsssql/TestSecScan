package confType

// ============================================================================
// StressType.go —— 压力测试跨端协议结构体（扫描节点侧，2026-10-30 新增）
// ============================================================================
// ⚠ 与 TestSecController/config/StressType.go 逐字镜像（跨端协议结构体）。
//   字段名/JSON 标签/含义必须完全一致；新增字段必须三端同时落地
//   （控制器 config/StressType.go、本文件、GUI utils/stress/stressTypes.ts）。
//
// 节点只关心：控制器下发的 StressNodePlan、每秒回传的 StressMetricsFrame。
// 报告结构体（StressReportData 等）只存在于控制器/GUI，不属于节点协议。

// 压测任务状态（与控制器/GUI 镜像）
const (
	StressTaskPending = 0
	StressTaskRunning = 1
	StressTaskPaused  = 2
	StressTaskDone    = 3
	StressTaskFailed  = 4
	StressTaskStopped = 5
	StressTaskPartial = 6
)

// 施压模式
const (
	StressLoadVU    = "vu"
	StressLoadRPS   = "rps"
	StressLoadTotal = "total"
)

// 节点选择模式
const (
	StressNodeAuto   = "auto"
	StressNodeManual = "manual"
)

// 分片模式
const (
	StressShardAuto   = "auto"
	StressShardTarget = "target"
)

// 采样阶段
const (
	StressPhaseRamp     = "ramp"
	StressPhaseWork     = "work"
	StressPhaseRest     = "rest"
	StressPhasePaused   = "paused"
	StressPhaseStopping = "stopping"
)

// StressLatencyBoundsMs 延迟直方图桶上界（毫秒），最后再加一个溢出桶。
// ⚠ 必须与控制器 config.StressLatencyBoundsMs 完全一致。
var StressLatencyBoundsMs = []float64{
	1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 30000, 60000,
}

// StressLatencyBucketCount 直方图桶数量（含溢出桶）。
const StressLatencyBucketCount = 16

// StressStage 阶段表的一项。
type StressStage struct {
	DurationSec int `json:"DurationSec"`
	VUs         int `json:"VUs"`
	TargetRPS   int `json:"TargetRPS"`
}

// StressSuccessRule 一条成功断言规则（2026-10-31，与 GUI stressTypes.ts StressSuccessRule
// 逐字镜像，改字段必须三端同改）：由 ③返回包处理 > 返回匹配字符里勾了「成功认定标记符」
// 的启用行生成，节点按 OR 语义判定（任一规则命中 = 该请求成功）。
type StressSuccessRule struct {
	Text            string `json:"Text"`                      // 断言文本（Target='status' 时是状态码规格，如 200 / 200-399 / 200,201,204）
	UseRegex        bool   `json:"UseRegex,omitempty"`        // true = 正则匹配（status 域忽略）
	CaseInsensitive bool   `json:"CaseInsensitive,omitempty"` // 不区分大小写（仅文本匹配生效；正则走 (?i) 前缀）
	Target          string `json:"Target,omitempty"`          // 匹配位置：''=响应包（响应体）/'status'=状态行/'headers'=协议头区/'full'=完整包
}

// StressVar 一个压测载荷变量（2026-10-31 用户需求，与 GUI stressTypes.ts StressVar
// 逐字镜像，改字段必须三端同改）：服务器有缓存时必须替换请求参数 —— 模板里的 §Name§
// 会被节点按请求序号渲染成 Payloads 里的值（多节点按分片错开，整体均匀覆盖载荷集）。
type StressVar struct {
	Name     string   `json:"Name"`     // 模板里 §Name§ 的内文（与报文字面一致，节点按字面替换）
	Payloads []string `json:"Payloads"` // 载荷值集（GUI 已按载荷源上限截断；节点按序号取模轮转）
}

// 载荷分配模式（2026-10-31 用户需求，三端镜像）：总发包数与载荷集不一致时如何取值。
const (
	StressPayloadCycle = "cycle" // 循环：按载荷顺序逐个取值，发完一轮从头再轮（里程表进制，多变量精确枚举组合）
	StressPayloadEven  = "even"  // 均分：载荷集在总发包数上等距展开（每条载荷均摊发包数；总数小于条数时等距抽样）
)

// StressResultRow 压测单请求结果行（2026-10-31 用户需求，与控制器 config/StressType.go、
// GUI stressTypes.ts 逐字镜像，改字段必须三端同改）：节点随指标帧批量回传 GUI，
// 控制器只转发不落库（爆破列表的压测结果与会话态、不持久化 —— 与爆破结果同口径）。
type StressResultRow struct {
	Seq      int64   `json:"Seq"`                // 全局请求序号（1 起；多分片按 (本分片seq-1)*分片总数+分片号 错开）
	Vals     []int64 `json:"Vals,omitempty"`     // 各载荷变量取值下标（与 Conf.Vars 同序；GUI 按下标从载荷集渲染）
	Status   int     `json:"Status"`             // HTTP 状态码；0 = 网络层错误（没拿到响应）
	Length   int64   `json:"Length"`             // 响应字节数
	TimeMs   float64 `json:"TimeMs"`             // 单请求耗时（毫秒）
	Success  bool    `json:"Success"`            // 成功断言结果（SuccessRules OR 语义）
	RuleHits []int32 `json:"RuleHits,omitempty"` // 命中的成功规则下标（SuccessRules 数组下标）
	ErrKind  string  `json:"ErrKind,omitempty"`  // 网络错误分类（timeout/dns/refused/tls/reset/eof/other；断言失败留空）
	Snippet  string  `json:"Snippet,omitempty"`  // 响应体截断文本（仅小总量任务采集，见 stressRowSnippetMaxBytes）
	// BaseID 响应基线引用（2026-11-02，与爆破结果同款「基线 + 引用」压缩）：
	//   >=0 = 引用节点侧基线表的第 BaseID 条（Snippet 为空表示"与基线完全一致"，
	//         非空表示本行携带该基线全文，GUI 用它登记后再引用）；
	//   -1  = 本行没有可用的响应文本（无 Snippet 任务/错误行/基线已满）。
	// 旧节点不输出该字段（JSON 缺省），GUI 按旧语义（每行独立基线）兼容。
	BaseID int32 `json:"BaseID"`
}

// StressTaskRowsPush 行明细批次（2026-11-02 高速行通道，与控制器 config/StressType.go 镜像）：
// 节点 → 控制器 scan/stressTaskRows，约 25ms 一批；控制器只入内存池（GUI 分页拉取），
// 不再实时转发（百万级明细按页重建，不再受单帧带宽限制）。
type StressTaskRowsPush struct {
	TaskIde       string            `json:"TaskIde"`
	NodeUUID      string            `json:"NodeUUID"`
	Rows          []StressResultRow `json:"Rows"`
	RowsTruncated bool              `json:"RowsTruncated,omitempty"`
}

// StressConf 压测配置（控制器校验后原样下发）。
type StressConf struct {
	// GUI ②负载模型「启用压力测试」总开关（2026-10-31，三端镜像字段）：
	// false 时 GUI 侧已回落默认参数下发；控制器/节点仅透传记录，不据此分支。
	Enabled bool `json:"Enabled"`

	Targets    []string `json:"Targets"`
	Method     string   `json:"Method"`
	Headers    string   `json:"Headers"`
	Body       string   `json:"Body"`
	BodyBase64 bool     `json:"BodyBase64"`

	LoadMode      string        `json:"LoadMode"`
	VUs           int           `json:"VUs"`
	TargetRPS     int           `json:"TargetRPS"`
	TotalRequests int64         `json:"TotalRequests"`
	// RoundSize 第一轮请求数（2026-11-02，cycle 持续施压模式）：载荷组合总数。
	// 节点只采集「全局序号 < RoundSize」的明细（列表仅显示第一轮），后续轮次照常施压/计数；
	// 0 = 不限制（total/even 模式）。
	RoundSize int64 `json:"RoundSize,omitempty"`
	DurationSec   int           `json:"DurationSec"`
	RampUpSec     int           `json:"RampUpSec"`
	IntervalMode  bool          `json:"IntervalMode"`
	WorkSec       int           `json:"WorkSec"`
	RestSec       int           `json:"RestSec"`
	Cycles        int           `json:"Cycles"`
	Stages        []StressStage `json:"Stages"`

	TimeoutMs      int    `json:"TimeoutMs"`
	FollowRedirect bool   `json:"FollowRedirect"`
	IgnoreTLS      bool   `json:"IgnoreTLS"`
	Proxy          string `json:"Proxy"`

	SuccessStatusCodes string `json:"SuccessStatusCodes"`
	SuccessKeyword     string `json:"SuccessKeyword"`
	// 成功断言规则（2026-10-31，与 GUI stressTypes.ts StressSuccessRule 逐字镜像）：
	// ③返回包处理勾「成功认定标记符」的启用行逐行生成，非空时按 OR 语义判定并忽略上面
	// 两个旧字段（旧字段仅作旧节点兼容回落）；空 = 旧字段 AND 语义（旧 GUI 兼容）。
	SuccessRules []StressSuccessRule `json:"SuccessRules,omitempty"`
	// 载荷变量（2026-10-31，三端镜像）：模板 §Name§ 按请求序号渲染 Payloads；
	// 空 = 模板不含载荷变量（§token 会原样保留 —— 旧 GUI 兼容口径）。
	Vars []StressVar `json:"Vars,omitempty"`
	// 载荷分配模式（2026-10-31，三端镜像）：cycle=循环（默认，空值同）/ even=均分。
	PayloadMode  string  `json:"PayloadMode,omitempty"`
	MaxErrorRate float64 `json:"MaxErrorRate"`

	NodeMode    string         `json:"NodeMode"`
	NodeUUIDs   []string       `json:"NodeUUIDs"`
	NodeWeights map[string]int `json:"NodeWeights"`
	MaxNodes    int            `json:"MaxNodes"`
	ShardMode   string         `json:"ShardMode"`

	SampleIntervalMs int     `json:"SampleIntervalMs"`
	GoalTolerancePct float64 `json:"GoalTolerancePct"`
	// 探测带宽（2026-11-01 用户需求，三端镜像字段）：起压前控制器对选中节点串行探测
	// 节点↔控制器链路容量；节点只按 stressBwProbeStart 指令配合，不据此分支。
	ProbeBandwidth bool `json:"ProbeBandwidth"`
}

// ============================================================================
// 带宽探测协议（2026-11-01 用户需求；与控制器 config/StressType.go 逐字镜像，GUI 不感知）：
//   控制器 → 节点 stressBwProbeStart（携带随机块）→ 节点先上行发流（stressBwUpData × N
//   + stressBwUpEnd），控制器按收到的解码字节数/到达间隔测上行；随后控制器下行发流
//  （stressBwDownData × N + stressBwDownEnd），节点测下行并 stressBwProbeResult 回报。
//   随机块让帧层 zlib 无法压缩，收方按 base64 解码字节数计数 ≈ 实际线速。
// ============================================================================

// StressBwProbeStart 控制器 → 节点：开始带宽探测。
type StressBwProbeStart struct {
	TaskIde string `json:"TaskIde"`
	Ms      int    `json:"Ms"`    // 单向探测时长（毫秒）
	Block   []byte `json:"Block"` // 随机字节块（512KB，JSON 传输即 base64；探测数据帧原样复用）
}

// StressBwDataFrame 探测数据帧（上行/下行共用；Data 为随机块原样字节）。
type StressBwDataFrame struct {
	TaskIde string `json:"TaskIde"`
	Data    []byte `json:"Data"`
}

// StressBwProbeMark 探测相位结束标记（上行结束 / 下行结束共用）。
type StressBwProbeMark struct {
	TaskIde string `json:"TaskIde"`
}

// StressBwProbeResult 节点 → 控制器：下行相位测量结果（或 busy/发送失败等错误）。
type StressBwProbeResult struct {
	TaskIde   string `json:"TaskIde"`
	Bytes     int64  `json:"Bytes"`     // 收到的解码字节数（下行相位）
	ElapsedMs int64  `json:"ElapsedMs"` // 首帧→末帧到达间隔（毫秒）
	Err       string `json:"Err,omitempty"`
}

// StressNodePlan 控制器分配给本节点的分片计划。
type StressNodePlan struct {
	TaskIde         string     `json:"TaskIde"`
	NodeUUID        string     `json:"NodeUUID"`
	ShardIndex      int        `json:"ShardIndex"`
	ShardTotal      int        `json:"ShardTotal"`
	Targets         []string   `json:"Targets"`
	VUs             int        `json:"VUs"`
	TargetRPS       int        `json:"TargetRPS"`
	RequestQuota    int64      `json:"RequestQuota"`
	StartAtMs       int64      `json:"StartAtMs"`
	ControllerNowMs int64      `json:"ControllerNowMs"`
	Seed            int64      `json:"Seed"`
	PlanVersion     int        `json:"PlanVersion"`
	Conf            StressConf `json:"Conf"`
}

// StressTaskControlReq 控制器下发的暂停/恢复/停止请求。
type StressTaskControlReq struct {
	TaskIde string `json:"TaskIde"`
	Paused  bool   `json:"Paused,omitempty"`
}

// StressMetricsFrame 节点每秒上报的指标帧；Finished=true 为最终帧。
type StressMetricsFrame struct {
	TaskIde    string `json:"TaskIde"`
	NodeUUID   string `json:"NodeUUID"`
	Seq        int64  `json:"Seq"`
	TsMs       int64  `json:"TsMs"`
	IntervalMs int    `json:"IntervalMs"`
	Phase      string `json:"Phase"`
	ActiveVUs  int    `json:"ActiveVUs"`
	TargetVUs  int    `json:"TargetVUs"`

	Sent           int64            `json:"Sent"`
	Success        int64            `json:"Success"`
	Failed         int64            `json:"Failed"`
	Retried        int64            `json:"Retried"`
	BytesIn        int64            `json:"BytesIn"`
	BytesOut       int64            `json:"BytesOut"`
	LatencyBuckets []int64          `json:"LatencyBuckets"`
	StatusCodes    map[string]int64 `json:"StatusCodes"`
	ErrKinds       map[string]int64 `json:"ErrKinds"`

	TotalSent         int64            `json:"TotalSent"`
	TotalSuccess      int64            `json:"TotalSuccess"`
	TotalFailed       int64            `json:"TotalFailed"`
	TotalRetried      int64            `json:"TotalRetried"`
	TotalBytesIn      int64            `json:"TotalBytesIn"`
	TotalBytesOut     int64            `json:"TotalBytesOut"`
	CumLatencyBuckets []int64          `json:"CumLatencyBuckets"`
	CumStatusCodes    map[string]int64 `json:"CumStatusCodes"`
	CumErrKinds       map[string]int64 `json:"CumErrKinds"`
	AchievedRPS       float64          `json:"AchievedRPS"`

	// 逐请求结果行（2026-10-31 用户需求，三端镜像）：节点随帧批量捎带给控制器，
	// 控制器只转发 GUI（ToGuiVueData/StressTaskRows）不落库；行数超上限后 RowsTruncated=true。
	Rows          []StressResultRow `json:"Rows,omitempty"`
	RowsTruncated bool              `json:"RowsTruncated,omitempty"`

	Finished bool   `json:"Finished,omitempty"`
	Stopped  bool   `json:"Stopped,omitempty"`
	Paused   bool   `json:"Paused,omitempty"`
	Err      string `json:"Err,omitempty"`
}

// BruteRecordNodeSave 扫描节点 → 控制器 BruteRecordSaveNode 精简报告（2026-11-07）。
// 背景：MCP 触发的爆破（httpBrute.AutoRecord=true）没有 GUI 接收 httpBrute-push 帧，
// 节点在任务结束时自行把汇总计数+命中行上报本指令落库（GUI 触发的路径不变，仍由 GUI
// 结束后 BruteRecordSave 上报）。精简口径：无逐秒采样/直方图/状态码分布（节点侧不采集），
// 只有汇总计数与命中行——报告页曲线为空但 KPI/命中完整。
// ⚠ 与 TestSecController/config/StressType.go 的 BruteRecordNodeSave 逐字镜像（跨端协议）。
type BruteRecordNodeSave struct {
	BruteID    string   `json:"BruteID"`
	TaskName   string   `json:"TaskName"`
	NodeUUID   string   `json:"NodeUUID"`
	Target     string   `json:"Target"`
	Method     string   `json:"Method"`
	IsHttps    bool     `json:"IsHttps"`
	Threads    int      `json:"Threads"`
	AttackMode string   `json:"AttackMode"`
	StartedAt  string   `json:"StartedAt"`
	FinishedAt string   `json:"FinishedAt"`
	Total      int64    `json:"Total"`
	Done       int64    `json:"Done"`
	Success    int64    `json:"Success"`
	Failed     int64    `json:"Failed"`
	Retried    int64    `json:"Retried"`
	Hits       int64    `json:"Hits"`
	ElapsedMs  int64    `json:"ElapsedMs"`
	Stopped    bool     `json:"Stopped"`
	HitRows    []string `json:"HitRows"`
}
