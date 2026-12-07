package selfpush

// types.go —— 自推送协议（三端 + GUI 共用的**唯一**结构定义）
//
// 为什么把结构体放在共享模块里：这套协议有 4 个实现方（控制器 / 扫描节点 / AiAgent / GUI 主进程）。
// 字段名一旦各自手抄，必然出现"某端少读一个字段"——而跨端字段漏读**编译通过、日志也不报错**，
// 只是功能静默弱化（本项目 3.289 的 ScanBatch 漏透传就是这么发生的）。
// 故：Go 三端直接 import 本包；TypeScript 侧按同名字段严格镜像（GUI 有源码级护栏逐字段核对）。

// 命令名（GUI → 目标端）。
//
// 两个命令都走 **GUI 的一级通道 `MainGui`**，目标端用 Command3 指定：
//   - Command3 = ""           → 控制器自身（TSCType.go 的既有语义："填写空则只发给控制器"）
//   - Command3 = <节点UUID>   → 该节点（由控制器代转，见 dispatch/GuiRelay.go）
//   - Command3 = "scan"/"aiagent"/"all" → 广播（本项目不用它做推送，避免误推给全部节点）
const (
	// CmdGetSelfHash 查询目标端"自身可执行文件 + 待应用包"的哈希与状态。
	CmdGetSelfHash = "GetSelfFileHash"

	// CmdPushChunk 推送二进制的一片。
	CmdPushChunk = "PushSelfPackage"

	// CmdPushResult 推送回执（逐片回，最后由 GUI 用它确认）。
	CmdPushResult = "PushSelfPackageResult"

	// CmdGetServiceUrls 查询控制器侧的服务地址（当前是 WasmServiceUrl，即 TestSecVulnService 地址）。
	// 由来：GUI 的自动升级要走直连 HTTPS，而"升级服务地址"只有控制器知道
	// （TestSecController/config/TSCType.go 的 WasmServiceUrl）。此前 GUI 没有任何通道拿它，
	// 只能让用户手填；这个命令把该地址下发给 GUI，实现零配置。
	CmdGetServiceUrls = "GetServiceUrls"

	// CmdSelfHashResult / CmdServiceUrlsResult 回包命令名。
	// 回包一律走 `ToGuiVueData` 通道（与控制器其它回包一致），CommandA 用这里的名字，
	// 渲染层与主进程都按 CommandA 过滤（tcpBus 的既有约定）。
	CmdSelfHashResult    = "GetSelfFileHashResult"
	CmdServiceUrlsResult = "GetServiceUrlsResult"
)

// 组件键。与升级服务 `internal/upgrade/platform.go` 的 Components 保持**同一口径**，
// 这样同一份清单/同一套目录约定能同时服务于"自动升级"与"文件一致性核对"两条链路。
const (
	ComponentController = "controller"
	ComponentScanner    = "scanner"
	ComponentAiAgent    = "aiagent"
	ComponentGUI        = "gui"
)

// 执行文件名（Windows）。非 Windows 去掉 .exe。
//
// 为什么名字写死在这里：GUI 侧要用它去本地目录里找包，而"本地包文件名"必须与
// electron/eleMain/update/portable.ts 的 stopProcesses 以及 build-release.bat 的产物名一致
// （三处不一致就会出现"推送的包永远匹配不上"）。
var exeNames = map[string]string{
	ComponentController: "TestSecController",
	ComponentScanner:    "TestSecScanClient",
	ComponentAiAgent:    "TestSecScanAiAgent",
}

// ExeBaseName 组件的可执行文件基名（不含扩展名）；未知组件返回空串。
func ExeBaseName(component string) string { return exeNames[component] }

// KnownComponent 该组件键是否受支持。
func KnownComponent(component string) bool {
	_, ok := exeNames[component]
	return ok
}

// ChunkSize 单片原始字节数。
//
// 取 512KiB 而不是 1MiB：base64 后约 683KiB，**刻意压在 `tcpsec.BulkThreshold`（1MiB）之下**，
// 这样分片走的是普通控制帧而不是"停泊下行流"。下行流虽然为大负载设计，但它需要节点预开流、
// 且失败时的错误路径更难诊断；而 40MB 的二进制按 512KiB 分片是 80 片，
// 在内网控制通道上仍是一两秒的事——用确定性换一点吞吐，值得。
const ChunkSize = 512 * 1024

// MaxPackageSize 允许接收的整包上限（防御性上限，避免被大文件打爆内存/磁盘）。
//
// 取 512MiB：三端里 AiAgent 因内嵌 WASM 资源最大，实测量级在几十 MB；
// 超过这个量级基本可以断定不是本产品产物，直接拒绝比"慢慢写满磁盘"好。
const MaxPackageSize = 512 * 1024 * 1024

// HashRequest 查询自身哈希的请求体。
type HashRequest struct {
	Component string `json:"Component"`
}

// HashReply 自身状态回执（GUI 用它做"要不要推"与"推完是否一致"的判断）。
//
// 字段都刻意用 "Exe*" / "Pending*" 前缀：一个端上同时存在"正在跑的旧文件"与"待应用的新文件"，
// 不带前缀的 Hash 会让读代码的人分不清在比哪一个 —— 这正是本功能最容易搞错的地方。
type HashReply struct {
	Component string `json:"Component"`
	Version   string `json:"Version"`
	// GOOS / GOARCH 本端运行平台（runtime.GOOS/GOARCH）。
	//
	// 为什么必须有（2026-10-05 真机实测）：自推送按**组件名**匹配，GUI 的"本地包"是它自己那个
	// 平台的二进制（Windows GUI 找的是 `TestSecScanClient.exe`），而被推送的节点可能在别的系统上。
	// 没有这两个字段时，Windows GUI 会把 **28MB 的 Windows 版扫描节点**推给 Linux 节点：推送"成功"
	// （只校验 size+sha256），节点下次启动换包 spawn 失败 → 隔离成 `.new.bad` 回滚旧文件（不会变砖），
	// 但 GUI 已经报了"已推送、下次启动生效"（假成功），且下一轮核对看不到 pending → **每轮重推 28MB**。
	// 有了平台字段，GUI 可以在推送前拒绝跨平台推送并说明原因。
	GOOS   string `json:"GOOS"`
	GOARCH string `json:"GOARCH"`
	// Exe* 当前正在运行的可执行文件
	ExePath   string `json:"ExePath"`
	ExeSize   int64  `json:"ExeSize"`
	ExeSHA256 string `json:"ExeSHA256"`
	// Pending* 待应用的新包（不存在时 Hash 为空）
	PendingPath    string `json:"PendingPath"`
	PendingSize    int64  `json:"PendingSize"`
	PendingSHA256  string `json:"PendingSHA256"`
	PendingVersion string `json:"PendingVersion"`
	PendingAt      string `json:"PendingAt"`
	// AppliedAt 上次成功替换的时间（排障用；有值但 ExeSHA256 没变即说明替换没生效）
	AppliedAt string `json:"AppliedAt"`
	// Enabled 该端是否允许接收推送（配置开关）
	Enabled bool `json:"Enabled"`
	// Error 最近一次失败原因（GUI 必须能显示出来，否则用户只看到"没生效"）
	Error string `json:"Error"`
}

// ChunkPush 一片推送数据。
type ChunkPush struct {
	Component string `json:"Component"`
	Version   string `json:"Version"`
	// SHA256 / Size 是**整包**的（不是本片的），用于最后一片提交时校验。
	SHA256 string `json:"SHA256"`
	Size   int64  `json:"Size"`
	// Offset 本片在整包中的起始偏移；Base64 是本片原始字节。
	Offset int64  `json:"Offset"`
	Base64 string `json:"Base64"`
	// Last 是否最后一片（收齐后校验 sha256 并提交为待应用包）。
	Last bool `json:"Last"`
}

// ChunkResult 一片的回执。
type ChunkResult struct {
	Component string `json:"Component"`
	Offset    int64  `json:"Offset"`
	// Written 累计已落盘字节
	Written int64 `json:"Written"`
	Total   int64 `json:"Total"`
	// Done 已提交为待应用包（仅最后一片且校验通过时为 true）
	Done          bool   `json:"Done"`
	PendingPath   string `json:"PendingPath"`
	PendingSHA256 string `json:"PendingSHA256"`
	Error         string `json:"Error"`
}

// ServiceUrlsReply 服务地址回执（第二个需求：GUI 向控制器索取升级服务地址）。
type ServiceUrlsReply struct {
	// VulnServiceUrl TestSecVulnService 地址（升级清单/下载的基址），如 https://scan.example.com:9443
	VulnServiceUrl string `json:"VulnServiceUrl"`
	// ControllerUuid 控制器为自己声明的 UUID（GUI 推送控制器自身时可用它当目标）
	ControllerUuid string `json:"ControllerUuid"`
	// ControllerVersion 控制器产品版本（GUI 展示与核对用）
	ControllerVersion string `json:"ControllerVersion"`
}
