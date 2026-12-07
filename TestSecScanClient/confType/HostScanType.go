package confType

// HostScanType.go —— 主机扫描（2026-10-24）协议结构体（节点侧）
//
// ⚠️ 三端镜像：与 TestSecController/config/HostScanType.go、GUI src/components/type/WebTaskType.ts
// 逐字镜像（同名 json tag），改任何字段必须三处同步。
//
// 结果分层：开放端口/服务/Banner 属"资产"（host_scan_result 表 + HostScanResultPush 上报）；
// 未授权/弱口令等安全问题走既有 SaveScanVuln 漏洞链路，不在此结构体。

// 任务扫描类别（NewWebScanTaskConfig.ScanCategory）：与 TaskType（normal/scheduled 定时语义）正交
const (
	ScanCategoryWeb  = "web"  // Web 扫描任务（默认，存量任务空值兜底为该值）
	ScanCategoryHost = "host" // 主机扫描任务
)

// 端口预设（HostScanConf.PortPreset）
const (
	HostPortPresetTop100  = "top100"  // TOP100 常用端口
	HostPortPresetTop1000 = "top1000" // 常用端口 1000（1-1024 全保留端口 + 高频中间件端口，2026-10-27）
	HostPortPresetCommon  = "common"  // 常用端口（TOP100+中间件，约 200）
	HostPortPresetAll     = "all"     // 全端口 1-65535
	HostPortPresetCustom  = "custom"  // 自定义表达式（Ports 字段：80,443,1000-2000）
)

// 端口扫描方式（HostScanConf.ScanMode）
const (
	HostScanModeTCP = "tcp" // TCP Connect 全连接扫描（无特权要求）
	HostScanModeSYN = "syn" // SYN 半开扫描（需节点环境支持 nmap/Npcap，不可用时自动回退 TCP 并在结果标注）
)

// 内置弱口令尝试的服务标识（HostScanConf.WeakServices 元素；第二批 2026-10-25 新增五个，共十个）
const (
	HostWeakSvcRedis      = "redis"      // 6379（AUTH 尝试）
	HostWeakSvcFtp        = "ftp"        // 21（USER/PASS）
	HostWeakSvcMongoDB    = "mongodb"    // 27017（不做凭据爆破，由内置未授权探测覆盖）
	HostWeakSvcMemcached  = "memcached"  // 11211（不做凭据爆破，同上）
	HostWeakSvcHTTPBasic  = "httpbasic"  // HTTP Basic Auth
	HostWeakSvcSSH        = "ssh"        // 22（x/crypto/ssh 密码认证）
	HostWeakSvcMySQL      = "mysql"      // 3306（握手协议 native/caching-sha2 fast）
	HostWeakSvcPostgreSQL = "postgresql" // 5432（md5 challenge）
	HostWeakSvcTelnet     = "telnet"     // 23（交互式登录脚本）
	HostWeakSvcSNMP       = "snmp"       // 161（v2c 弱团体字，密码字典=community）
)

// HostScanConf 主机扫描子配置（挂在 NewWebScanTaskConfig.HostScanConf）。
// ScanCategory=host 时必须有值；Web 任务带非空 HostScanConf 即"混合任务"（预留）。
// 线程/超时/代理复用外层 NewWebScanTaskConfig 的 ScanConcurrency / Timeout / SecTestProxyAddress。
type HostScanConf struct {
	Targets        []string `json:"Targets" yaml:"Targets"`               // 扫描目标：IP / 域名 / CIDR 网段 / URL（取主机部分），多行逐条
	ExcludeTargets []string `json:"ExcludeTargets" yaml:"ExcludeTargets"` // 排除目标：IP / 域名 / CIDR 网段
	TemplateIde    string   `json:"TemplateIde" yaml:"TemplateIde"`       // 选中主机扫描模板 id（host_scan_template.id 字符串；空=仅用下方内联配置）

	// —— 模板展开后的生效配置（GUI 保存时按选中模板填充，用户可在 Tab2 微调；节点只读本层）——
	PortPreset      string   `json:"PortPreset" yaml:"PortPreset"`           // top100/common/all/custom
	Ports           string   `json:"Ports" yaml:"Ports"`                     // PortPreset=custom 时的端口表达式：80,443,1000-2000
	ExcludePorts    string   `json:"ExcludePorts" yaml:"ExcludePorts"`       // 排除端口表达式（2026-10-28）：80,81,88-91；从最终端口清单中剔除，对任何预设都生效
	ScanMode        string   `json:"ScanMode" yaml:"ScanMode"`               // tcp / syn
	PingBeforeScan  bool     `json:"PingBeforeScan" yaml:"PingBeforeScan"`   // 端口扫描前先做存活探测，不通的主机跳过
	ARPDetect       bool     `json:"ARPDetect" yaml:"ARPDetect"`             // ARP 存活探测（2026-10-28）：ICMP 被禁时以广播 ARP 请求判定同网段主机存活
	MaxRetries      int      `json:"MaxRetries" yaml:"MaxRetries"`           // 单端口最大重试次数（默认 2；SYN 重发/ARP 重试/TCP 超时重连）
	NodeMaxPPS      int      `json:"NodeMaxPPS" yaml:"NodeMaxPPS"`           // 节点最大发包速率（包/秒，默认 8000；所有主机扫描任务共享）
	TaskMaxPPS      int      `json:"TaskMaxPPS" yaml:"TaskMaxPPS"`           // 任务最大发包速率（包/秒，0=不单独限制，仅受节点上限约束）
	ProbeTimeout    int      `json:"ProbeTimeout" yaml:"ProbeTimeout"`       // 探测超时秒（默认 15；SYN 收包窗口/ARP 等待，TCP Connect 仍用 PortTimeout）
	ServiceDetect   bool     `json:"ServiceDetect" yaml:"ServiceDetect"`     // 对开放端口做 Banner 抓取与服务识别
	WebFingerprint  bool     `json:"WebFingerprint" yaml:"WebFingerprint"`   // 对 HTTP 开放端口做 Web 指纹识别（结论写资产 Extra）
	WeakBrute       bool     `json:"WeakBrute" yaml:"WeakBrute"`             // 开启弱口令尝试
	WeakServices    []string `json:"WeakServices" yaml:"WeakServices"`       // 参与弱口令尝试的服务（redis/ftp/mongodb/memcached/httpbasic）
	WeakUserDict    []string `json:"WeakUserDict" yaml:"WeakUserDict"`       // 自定义弱口令用户名字典（每行一条；空=节点内置精简字典）
	WeakPassDict    []string `json:"WeakPassDict" yaml:"WeakPassDict"`       // 自定义弱口令密码字典（每行一条；空=节点内置精简字典）
	WeakConcurrency int      `json:"WeakConcurrency" yaml:"WeakConcurrency"` // 弱口令尝试并发（0=节点默认 20）
	WeakTimeout     int      `json:"WeakTimeout" yaml:"WeakTimeout"`         // 弱口令单次尝试超时秒（0=节点默认 3）
	PortWorkers     int      `json:"PortWorkers" yaml:"PortWorkers"`         // 端口扫描并发（0=节点默认 500）
	PortTimeout     int      `json:"PortTimeout" yaml:"PortTimeout"`         // 单端口连接超时秒（0=节点默认 2）
	UdpProbe        bool     `json:"UdpProbe" yaml:"UdpProbe"`               // UDP 组件探测（2026-10-24）：开启后按启用的 UDP 组件模板建议端口直发探测（不做 UDP 端口扫描）
}

// HostScanResultRow 主机扫描资产明细（host_scan_result 表行；唯一键 TaskIde+Host+Port）
type HostScanResultRow struct {
	Id         int    `json:"Id"`
	TaskIde    string `json:"TaskIde"`
	Host       string `json:"Host"`     // 用户输入形态的目标（IP/域名）
	IP         string `json:"IP"`       // 解析出的 IP
	Port       int    `json:"Port"`     // 开放端口，0=存活但无开放端口的主机行
	Protocol   string `json:"Protocol"` // tcp / udp（第一版仅 tcp）
	Service    string `json:"Service"`  // 识别出的服务名（http/ssh/redis/unknown...）
	Banner     string `json:"Banner"`   // Banner 原文（截断存储）
	Extra      string `json:"Extra"`    // 扩展 JSON（Web 指纹结论等）
	UpdateTime string `json:"UpdateTime"`
}

// HostScanResultPush 节点 → 控制器 资产结果分批上报（scan/HostScanResultPush）
type HostScanResultPush struct {
	TaskIde       string              `json:"TaskIde"`       // 主机扫描任务标识
	Rows          []HostScanResultRow `json:"Rows"`          // 本批资产行
	ProgressDone  int                 `json:"ProgressDone"`  // 已完成目标数（累计）
	ProgressTotal int                 `json:"ProgressTotal"` // 目标总数
	Finished      bool                `json:"Finished"`      // 该节点侧主机扫描是否全部完成
}

// HostScanResultListReq GUI → 控制器 任务资产明细分页查询（节点侧镜像，仅协议完整性）
type HostScanResultListReq struct {
	TaskIde     string `json:"TaskIde"`
	CurrentPage int    `json:"CurrentPage"`
	PageSize    int    `json:"PageSize"`
}
