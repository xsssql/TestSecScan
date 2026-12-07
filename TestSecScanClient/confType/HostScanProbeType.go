package confType

// HostScanProbeType.go —— 主机漏洞模板（组件协议解析 + CVE 版本区间匹配，2026-10-24，节点侧镜像）
//
// ⚠️ 三端镜像：与 TestSecController/config/HostScanProbeType.go、GUI WebTaskType.ts
// 逐字镜像（同名 json tag），改任何字段必须三处同步。

// 探针网络层
const (
	HostProbeNetTCP = "tcp" // TCP（默认）
	HostProbeNetUDP = "udp" // UDP（按模板建议端口直发，不做 UDP 端口扫描）
)

// TLS 使用模式
const (
	HostProbeTLSAuto  = "auto"  // 默认：先 TLS 握手，失败回退明文
	HostProbeTLSTLS   = "tls"   // 强制 TLS（如 rediss 6380）
	HostProbeTLSPlain = "plain" // 强制明文
)

// SSH 认证步预期结果（SSHExpect；2026-11-07 SSH 方言）。
// 空值=不判定（结果照记、继续步骤链）；与预期不符时终止整条链（同 Wait 语义）。
const (
	HostProbeSSHExpectDeny   = "deny"   // 预期认证被拒（如"错密码必须被拒绝"的前置校验步）
	HostProbeSSHExpectAccept = "accept" // 预期认证通过（通过后后续 SSHExec 才可执行）
)

// HostProbeStep 多轮发包步骤链的一步：发送（可空）→ 读 → Wait 续发条件（回包不匹配即终止链）。
// 执行语义见 scanFun/HostScanProbe.go probeHostOnce（2026-10-26 重设计：步前延迟 + 读到静默）。
//
// SSH 方言（2026-11-07）：SSHUser/SSHPassword/SSHRepeat/SSHExpect/SSHExec 任一非空即本步为
// SSH 协议步——引擎对整条 Steps 做 SSH 握手（x/crypto/ssh，KEX 后加密通道内逐次密码认证），
// 并在同一连接上按步骤顺序执行认证脚本 / exec 旁证命令。SSH 步骤链内禁止与 SendHex 混编；
// 认证步用户名全链唯一（SSH 协议单连接单用户），各步结果记为 "SSH-AUTH:accepted/denied/skipped"
// 文本（正则可匹配），exec 步响应为命令输出。检测逻辑全部在模板数据里，节点只内置通用 SSH 协议原语。
type HostProbeStep struct {
	SendHex     string `json:"SendHex" yaml:"SendHex"`
	Wait        string `json:"Wait" yaml:"Wait"`
	ReadTimeout int    `json:"ReadTimeout" yaml:"ReadTimeout"`
	DelayMs     int    `json:"DelayMs" yaml:"DelayMs"` // 发送前延迟毫秒（0=立即；上限 5000；与控制器 config 侧镜像）

	// ── SSH 方言（2026-11-07；与控制器 config 侧镜像，改字段两处同步）──
	SSHUser     string `json:"SSHUser" yaml:"SSHUser"`         // 认证用户（非空=本步是 SSH 认证步；全链必须一致）
	SSHPassword string `json:"SSHPassword" yaml:"SSHPassword"` // 认证密码（配合 SSHRepeat 展开重复）
	SSHRepeat   int    `json:"SSHRepeat" yaml:"SSHRepeat"`     // 密码重复次数（0/1=原样；300="A"×300；上限展开后 4096 字节）
	SSHExpect   string `json:"SSHExpect" yaml:"SSHExpect"`     // 预期认证结果 deny/accept（空=不判定；不符终止链）
	SSHExec     string `json:"SSHExec" yaml:"SSHExec"`         // 认证成功后执行命令（输出=本步响应；仅 SSHExpect=accept 步之后有效）
}

// HostProbe 组件协议解析探针（挂 VulnFormYaml.HostProbe）。
// IdentifyStep/VersionStep（2026-10-25）：正则匹配的响应范围——0/缺省=全部步骤响应
// 按序拼接（原行为）；N=只对第 N 步的响应匹配（如 3 步链只从第 3 步回包提取版本）。
type HostProbe struct {
	ServiceName    string          `json:"ServiceName" yaml:"ServiceName"`
	Network        string          `json:"Network" yaml:"Network"`
	TLSMode        string          `json:"TLSMode" yaml:"TLSMode"`
	Ports          string          `json:"Ports" yaml:"Ports"`
	Steps          []HostProbeStep `json:"Steps" yaml:"Steps"`
	Identify       string          `json:"Identify" yaml:"Identify"`
	IdentifyStep   int             `json:"IdentifyStep" yaml:"IdentifyStep"`
	VersionExtract string          `json:"VersionExtract" yaml:"VersionExtract"`
	VersionStep    int             `json:"VersionStep" yaml:"VersionStep"`
}

// HostVulnRule 组件 CVE 规则（受影响区间 [MinVer, MaxVer)，左闭右开）。
// ⚠️ 与 TestSecController/config/HostScanProbeType.go 逐字镜像（同名 json tag），改字段三端同步。
type HostVulnRule struct {
	CVEId     string `json:"CVEId" yaml:"CVEId"`
	MinVer    string `json:"MinVer" yaml:"MinVer"`
	MaxVer    string `json:"MaxVer" yaml:"MaxVer"`
	Level     string `json:"Level" yaml:"Level"`
	Title     string `json:"Title" yaml:"Title"`
	FixedHint string `json:"FixedHint" yaml:"FixedHint"`

	// Match 产品特征正则（2026-10-26，可选）：非空时对探针全部步骤响应拼接做字节级正则匹配
	// （与 Identify 同引擎），命中才参与该条规则判定——多产品共用一个模板时区分产品用。
	Match string `json:"Match" yaml:"Match"`
}

// HostProbeTestReq 探针实测请求（控制器转发）。
type HostProbeTestReq struct {
	Probe HostProbe      `json:"Probe"`
	Rules []HostVulnRule `json:"Rules"`
	Host  string         `json:"Host"`
	Port  int            `json:"Port"`
}

// HostProbeRuleHit 单条 CVE 规则预演结果。
type HostProbeRuleHit struct {
	CVEId string `json:"CVEId"`
	Hit   bool   `json:"Hit"`
}

// HostProbeStepResp 探针实测的分步响应回显（2026-10-25）：GUI 逐步 Hex 展示 +
// 选中生成正则的数据源。零步退化（只读 banner）也按第 1 步回显。
type HostProbeStepResp struct {
	Index     int    `json:"Index"`     // 步骤序号（1 起）
	Hex       string `json:"Hex"`       // 本步响应（hex 编码，读到静默的完整拼接；单步上限 8KB）
	Text      string `json:"Text"`      // 可打印预览
	ElapsedMs int    `json:"ElapsedMs"` // 本步耗时毫秒（2026-10-26：延迟+发送+读取，GUI 展示辅助调多步时序）
}

// HostProbeTestResult 探针实测结果（回控制器）。
type HostProbeTestResult struct {
	OK         bool                `json:"OK"`
	Network    string              `json:"Network"`
	TLSUsed    bool                `json:"TLSUsed"`
	Identified bool                `json:"Identified"`
	Component  string              `json:"Component"`
	Version    string              `json:"Version"`
	RawHex     string              `json:"RawHex"`
	RawText    string              `json:"RawText"`
	StepResps  []HostProbeStepResp `json:"StepResps"` // 分步响应（2026-10-25；与 RawHex 并行保留）
	RuleHits   []HostProbeRuleHit  `json:"RuleHits"`
	Err        string              `json:"Err"`
}
