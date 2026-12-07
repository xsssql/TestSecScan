package confType

// ============================================================
// FingerType.go —— Web 指纹识别跨端协议结构体（2026-10-23）
// ============================================================
// ⚠ 与 TestSecController/config/FingerType.go 逐字镜像（跨端协议结构体）。
// 匹配规则本体复用 TestSecTcpSec/webfingerprint.MatchRule（两端共用同一共享包）。

// FingerTaskStart 控制器下发的指纹识别任务。
type FingerTaskStart struct {
	TaskIde     string   `json:"TaskIde"`     // 控制器生成（fp- 前缀）
	TaskName    string   `json:"TaskName"`
	Targets     []string `json:"Targets"`     // 目标 URL 列表（http(s)://host[:port]）
	NodeUUID    string   `json:"NodeUUID"`
	Concurrency int      `json:"Concurrency"` // 单目标并发（默认 8）
	Timeout     int      `json:"Timeout"`     // 单请求超时秒（默认 5）
	DeepProbe   bool     `json:"DeepProbe"`   // 深度探测（执行 Path+md5 规则）
	LibHash     string   `json:"LibHash"`     // 控制器当前库 hash（与本地不一致时先拉库）
	// Proxy 安全测试代理（2026-10-24，控制器按发起 GUI 的 SecTestProxyAddress 填充）：
	// 节点所有指纹探测请求经它出网；空=直连。浏览器回退同样经 --proxy-server 走它。
	Proxy string `json:"Proxy"`
}

// FingerTaskStop 停止指纹识别任务。
type FingerTaskStop struct {
	TaskIde string `json:"TaskIde"`
}

// FingerEvidence 一条命中证据摘要（与 webfingerprint.Evidence 字段一一对应）。
type FingerEvidence struct {
	RuleID  string `json:"RuleID"`
	Tech    string `json:"Tech"`
	Dim     string `json:"Dim"`
	Source  string `json:"Source"`
	Matched string `json:"Matched"`
	URL     string `json:"URL"`
	Weight  int    `json:"Weight"`
}

// FingerHit 单个域名单个技术的命中结果。
type FingerHit struct {
	Tech      string           `json:"Tech"`
	Dim       string           `json:"Dim"`
	Score     int              `json:"Score"`
	Confirmed bool             `json:"Confirmed"`
	ImpliedBy string           `json:"ImpliedBy,omitempty"` // 空=规则直发；implied:<tech>=链路推导
	Evidence  []FingerEvidence `json:"Evidence,omitempty"`
}

// FingerPushBatch 节点→控制器 分批回传。
type FingerPushBatch struct {
	TaskIde  string      `json:"TaskIde"`
	NodeUUID string      `json:"NodeUUID"`
	Domain   string      `json:"Domain,omitempty"`
	Hits     []FingerHit `json:"Hits,omitempty"`
	Done     int         `json:"Done"`
	Total    int         `json:"Total"`
	Finished bool        `json:"Finished,omitempty"`
	Err      string      `json:"Err,omitempty"`
}

// FingerLibCheck 节点启动/重连上报本地库 hash（不一致时控制器下发全量库）。
type FingerLibCheck struct {
	Hash    string `json:"Hash"`
	Version string `json:"Version"`
	Key     string `json:"Key"` // 节点本地 AES 密钥（控制器下发加密用）
}

// FingerTaskStatus 任务状态常量（与控制器 conf.FingerTask* 一致）。
const (
	FingerTaskPending = 0
	FingerTaskRunning = 1
	FingerTaskDone    = 2
	FingerTaskStopped = 3
	FingerTaskFailed  = 4
)
