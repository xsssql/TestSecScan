// Package upgradeproto —— 控制器中介式升级的**跨端协议唯一来源**（2026-11-05）。
//
// # 为什么需要这个包
//
// 升级链路从「GUI 直连 TestSecVulnService」改为：
//
//	GUI ──TCP(MainGui)──▶ 控制器 ──HTTPS(可走 wasm.ProxyUrl)──▶ TestSecVulnService
//	                       │
//	                       ├── 缓存安装包
//	                       ├── 分片推给扫描节点 / AiAgent（复用 selfpush.PushSelfPackage）
//	                       └── 分片喂给 GUI（本包新增 GetUpgradePackageChunk）
//
// 控制器与 GUI 必须对命令名、字段名、状态枚举逐字一致；GUI 侧 TS 镜像见
// TestSecScanGui/electron/eleMain/upgradeproto.ts，测试 tests/upgradeProtoMirror.test.ts 兜底。
//
// # 与 selfpush 包的分工
//
// 分片**内容**协议完全复用 TestSecTcpSec/selfpush：
//   - 控制器 → 节点：PushSelfPackage / PushSelfPackageResult（逐片等回执）
//   - 控制器 → GUI ：GetUpgradePackageChunk / Result（GUI 主动按 offset 拉，天然支持续传）
//
// 本包只定义「问控制器要什么、批次状态是什么」，不重复定义分片结构。
package upgradeproto

// 命令名（Command2Str / CommandA 口径，控制器与 GUI 逐字一致）
const (
	CmdGetUpgradeCapability         = "GetUpgradeCapability"
	CmdGetUpgradeCapabilityResult   = "GetUpgradeCapabilityResult"
	CmdGetUpgradeInfo               = "GetUpgradeInfo"
	CmdGetUpgradeInfoResult         = "GetUpgradeInfoResult"
	CmdStartUpgradeBatch            = "StartUpgradeBatch"
	CmdStartUpgradeBatchResult      = "StartUpgradeBatchResult"
	CmdGetUpgradeBatchStatus        = "GetUpgradeBatchStatus"
	CmdGetUpgradeBatchStatusResult  = "GetUpgradeBatchStatusResult"
	CmdGetUpgradePackageChunk       = "GetUpgradePackageChunk"
	CmdGetUpgradePackageChunkResult = "GetUpgradePackageChunkResult"

	// 控制器 → GUI（单向通知）
	CmdUpgradeApplyGui          = "UpgradeApplyGui"
	CmdUpgradeControllerRestart = "UpgradeControllerRestart"
	// 控制器 → GUI：批次失败（2026-11-10）。GUI 收到后立即结束等待并展示失败节点，
	// 不再干等 15 分钟超时；批次失败后不会再发 UpgradeApplyGui。
	CmdUpgradeBatchFailed = "UpgradeBatchFailed"
	// GUI → 控制器（安装版完成三端 selfpush 后通知控制器“可以最后重启了”）
	CmdUpgradeGuiSelfPushDone = "UpgradeGuiSelfPushDone"
)

// 组件键（与 selfpush / 升级服务清单同口径）
const (
	ComponentGui        = "gui"
	ComponentController = "controller"
	ComponentScanner    = "scanner"
	ComponentAiAgent    = "aiagent"
)

// 安装形态（三端 Go 二进制固定 binary）
const (
	FormInstaller = "installer"
	FormPortable  = "portable"
	FormBinary    = "binary"
)

// 批次模式
const (
	ModePortable  = "portable"
	ModeInstaller = "installer"
)

// 批次状态（控制器侧状态机）
const (
	BatchPreparing            = "preparing"
	BatchDownloading          = "downloading"
	BatchPushing              = "pushing"
	BatchRestartingNodes      = "restarting-nodes"
	BatchWaitingGui           = "waiting-gui"
	BatchRestartingController = "restarting-controller"
	BatchDone                 = "done"
	BatchFailed               = "failed"
)

// 单目标状态
const (
	TargetPending        = "pending"
	TargetDownloading    = "downloading"
	TargetDownloaded     = "downloaded"
	TargetPushing        = "pushing"
	TargetPushed         = "pushed"
	TargetRestarting     = "restarting"
	TargetVerifying      = "verifying"
	TargetDone           = "done"
	TargetSkippedOffline = "skipped-offline"
	TargetFailed         = "failed"
)

// UpgradeCapabilityReply 控制器能力探测回执（2026-11-05）。
// 旧控制器不认识本指令 → GUI 2.5s 超时后直接回退直连，不必等完整清单请求超时。
type UpgradeCapabilityReply struct {
	Success   bool   `json:"Success"`
	Supported bool   `json:"Supported"`
	Version   string `json:"Version,omitempty"`
	Error     string `json:"Error,omitempty"`
}

// SelfInfo 本机身份（GUI 发起批次时上报；控制器也用它描述自身目标）
type SelfInfo struct {
	Component string `json:"Component"`
	Version   string `json:"Version"`
	OS        string `json:"OS"`
	Arch      string `json:"Arch"`
	Form      string `json:"Form"`
}

// Package 清单内的单个包体（字段与服务端 model.ManifestPackage 一致）
type Package struct {
	ID             int64    `json:"id"`
	Component      string   `json:"component"`
	OS             string   `json:"os"`
	Arch           string   `json:"arch"`
	Form           string   `json:"form"`
	Version        string   `json:"version"`
	Channel        string   `json:"channel"`
	FileName       string   `json:"fileName"`
	Size           int64    `json:"size"`
	SHA256         string   `json:"sha256"`
	URL            string   `json:"url"`
	URLs           []string `json:"urls,omitempty"`
	Mandatory      bool     `json:"mandatory"`
	MinFromVersion string   `json:"minFromVersion,omitempty"`
	ReleasedAt     string   `json:"releasedAt"`
	Notes          string   `json:"notes,omitempty"`
	NotesURL       string   `json:"notesUrl,omitempty"`
}

// ManifestComponent 单个组件的目标版本
type ManifestComponent struct {
	Latest    string `json:"latest"`
	Mandatory bool   `json:"mandatory"`
}

// Manifest 升级清单（schema=1）
type Manifest struct {
	Schema      int                          `json:"schema"`
	Product     string                       `json:"product"`
	Channel     string                       `json:"channel"`
	GeneratedAt string                       `json:"generatedAt"`
	Revision    int64                        `json:"revision"`
	Components  map[string]ManifestComponent `json:"components"`
	Packages    []Package                    `json:"packages"`
}

// ComponentInfo 单个组件的可用版本/缓存情况（GetUpgradeInfo 回包）
//
// 字段语义（2026-11-14 定版）：
//   - LatestVersion 严格跟随四元组精确匹配：匹配不到时**保持为空**，不得用其它形态的版本回填；
//   - NearMissVersion/NearMissForm 是**独立的诊断字段**：仅在精确匹配失败时，回填
//     「同组件+系统+架构、其它形态」的最高版本与形态，专用于把「云端有新版但形态标错/不匹配」
//     （实测报障：setup.exe 被标成 portable，安装版检查显示"已是最新版本"）与「真没有新版」
//     区分开。GUI 绝不能把 NearMiss 当升级包使用。
type ComponentInfo struct {
	Component       string   `json:"Component"`
	CurrentVersion  string   `json:"CurrentVersion"`
	LatestVersion   string   `json:"LatestVersion"`
	NearMissVersion string   `json:"NearMissVersion,omitempty"`
	NearMissForm    string   `json:"NearMissForm,omitempty"`
	Mandatory       bool     `json:"Mandatory"`
	Package         *Package `json:"Package,omitempty"`
	Cached          bool     `json:"Cached"`
	CacheSize       int64    `json:"CacheSize"`
}

// GetUpgradeInfoRequest GUI → 控制器：查询可用升级
type GetUpgradeInfoRequest struct {
	Channel string   `json:"Channel"`
	Self    SelfInfo `json:"Self"`
	// AutoDownload GUI 是否开启自动下载；为 true 时控制器才在后台预热缓存，避免白下几百 MB
	AutoDownload bool `json:"AutoDownload"`
}

// GetUpgradeInfoReply 控制器 → GUI
type GetUpgradeInfoReply struct {
	Success    bool            `json:"Success"`
	Error      string          `json:"Error,omitempty"`
	ServerUrl  string          `json:"ServerUrl,omitempty"`
	ProxyUsed  bool            `json:"ProxyUsed"`
	CheckedAt  string          `json:"CheckedAt,omitempty"`
	GUI        *ComponentInfo  `json:"GUI,omitempty"`
	Components []ComponentInfo `json:"Components,omitempty"`
	Batch      *BatchSnapshot  `json:"Batch,omitempty"`
}

// Target 批次中的单个升级目标
type Target struct {
	Kind           string `json:"Kind"` // gui/controller/scanner/aiagent
	UUID           string `json:"UUID,omitempty"`
	Name           string `json:"Name,omitempty"`
	Component      string `json:"Component"`
	CurrentVersion string `json:"CurrentVersion"`
	TargetVersion  string `json:"TargetVersion"`
	OS             string `json:"OS"`
	Arch           string `json:"Arch"`
	Form           string `json:"Form"`
	State          string `json:"State"`
	Error          string `json:"Error,omitempty"`
	Progress       int    `json:"Progress"`
	UpdatedAt      string `json:"UpdatedAt,omitempty"`
}

// BatchSnapshot 批次状态快照（GUI 展示与轮询）
type BatchSnapshot struct {
	ID        string   `json:"ID"`
	Mode      string   `json:"Mode"`
	Channel   string   `json:"Channel"`
	State     string   `json:"State"`
	Error     string   `json:"Error,omitempty"`
	StartedAt string   `json:"StartedAt,omitempty"`
	UpdatedAt string   `json:"UpdatedAt,omitempty"`
	Targets   []Target `json:"Targets"`
}

// StartUpgradeBatchRequest GUI → 控制器：启动一次升级批次
type StartUpgradeBatchRequest struct {
	Channel string   `json:"Channel"`
	Self    SelfInfo `json:"Self"`
}

// StartUpgradeBatchReply
type StartUpgradeBatchReply struct {
	Success bool           `json:"Success"`
	Error   string         `json:"Error,omitempty"`
	Batch   *BatchSnapshot `json:"Batch,omitempty"`
}

// GetUpgradeBatchStatusRequest
type GetUpgradeBatchStatusRequest struct {
	BatchID string `json:"BatchID,omitempty"` // 空 = 当前批次
}

// GetUpgradeBatchStatusReply
type GetUpgradeBatchStatusReply struct {
	Success bool           `json:"Success"`
	Error   string         `json:"Error,omitempty"`
	Batch   *BatchSnapshot `json:"Batch,omitempty"`
}

// GetUpgradePackageChunkRequest GUI → 控制器：按 offset 取缓存包分片
//
// SHA256 是**云端清单里的整包 hash**：控制器先比对缓存 hash，不一致直接返回错误，
// GUI 收到错误后删除本地 part 从 0 重来（同名同版本换包的场景）。
type GetUpgradePackageChunkRequest struct {
	Component string `json:"Component"`
	Version   string `json:"Version"`
	OS        string `json:"OS"`
	Arch      string `json:"Arch"`
	Form      string `json:"Form"`
	SHA256    string `json:"SHA256"`
	Offset    int64  `json:"Offset"`
	Size      int64  `json:"Size,omitempty"` // 期望单片大小；0=控制器默认
}

// GetUpgradePackageChunkReply
type GetUpgradePackageChunkReply struct {
	Success   bool   `json:"Success"`
	Error     string `json:"Error,omitempty"`
	Component string `json:"Component"`
	Version   string `json:"Version"`
	OS        string `json:"OS"`
	Arch      string `json:"Arch"`
	Form      string `json:"Form"`
	SHA256    string `json:"SHA256"`
	Offset    int64  `json:"Offset"`
	Total     int64  `json:"Total"`
	Base64    string `json:"Base64,omitempty"`
	Last      bool   `json:"Last"`
}

// UpgradeApplyGuiPayload 控制器 → GUI：可以开始应用（节点已全部就绪）
type UpgradeApplyGuiPayload struct {
	BatchID string `json:"BatchID"`
	Mode    string `json:"Mode"`
}

// UpgradeControllerRestartPayload 控制器 → GUI：准备最后重启控制器
type UpgradeControllerRestartPayload struct {
	BatchID string `json:"BatchID"`
}

// UpgradeBatchFailedPayload 控制器 → GUI：批次失败（2026-11-10）。
//
// Batch 带完整快照（含每个目标的 State/Error），GUI 据此列出失败节点；
// Error 是批次级原因（可能是“推送节点 X 失败”，节点级细节在 Targets 里）。
type UpgradeBatchFailedPayload struct {
	BatchID string         `json:"BatchID"`
	Error   string         `json:"Error,omitempty"`
	Batch   *BatchSnapshot `json:"Batch,omitempty"`
}

// UpgradeGuiSelfPushDonePayload GUI → 控制器：安装版 GUI 已完成三端 selfpush
type UpgradeGuiSelfPushDonePayload struct {
	BatchID string `json:"BatchID"`
	Version string `json:"Version"`
	Error   string `json:"Error,omitempty"`
}
