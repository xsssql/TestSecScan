package confType

import "time"

// 新建Web任务结构体

// NewWebScanTaskConfig 新建Web扫描任务主配置结构体
//
// 综合外部调用工具（2026-09-26 起为纯插件）：外部工具配置（进程命令模板/重放代理/
// 结果收集相对路径与渲染方式）保存在控制器插件配置
// （CtlConfig/plugins/plugin-exttools/plugin.config.json），由插件 GUI 页经
// SavePluginConfig 下发、扫描节点 wasm 经 app_config 读取，不再随任务结构体注入。

type NewWebScanTaskConfig struct {
	TaskIde     string    `json:"TaskIde"    yaml:"TaskIde"`         // 任务唯一Id标识符
	JsonText    string    `json:"JsonText"   yaml:"JsonText"`        //保存到数据库的原始文本数据
	IsDelete    bool      `json:"IsDelete"    yaml:"IsDelete"`       //任务是否已删除,已删除 = true
	EditMode    bool      `json:"EditMode"   yaml:"EditMode"`        //是否为编辑模式,true=编辑模式 false=添加任务
	SpecialFlag string    `json:"SpecialFlag"    yaml:"SpecialFlag"` //特殊标记，check=检查 user=用户标记跳过定时任务参数,这个参数用于本身并没有达到定时任务的执行时间,但是用户直接要求马上发起扫描,此时不对定时任务时间进行检查
	Action      string    `json:"_action"    yaml:"action"`          // 操作指令，例如"开始监听"
	CreateTime  time.Time `json:"CreateTime" yaml:"CreateTime"`      // 任务添加时间,时间为本地时间非UTC时间
	TaskType    string    `json:"TaskType" yaml:"TaskType"`          // 任务类型 scheduled=定时扫描 normal=普通扫描
	// ScanCategory 扫描类别（2026-10-24）：web=Web扫描任务 host=主机扫描任务，与 TaskType（定时语义）正交。
	// HostScanConf 非空 = 本任务带主机扫描（ScanCategory=host 纯主机任务；Web 任务带值=混合任务）。
	// ⚠️ 三端逐字镜像：TestSecController/config/taskWebType.go、GUI src/components/type/WebTaskType.ts。
	ScanCategory string        `json:"ScanCategory" yaml:"ScanCategory"`           // 扫描类别 web/host
	HostScanConf *HostScanConf `json:"HostScanConf,omitempty" yaml:"HostScanConf"` // 主机扫描子配置
	ScanSeed     int64         `json:"ScanSeed"  yaml:"ScanSeed"`                  //扫描速度 范围 1-5 ，越大扫描越慢
	SendNodeScan bool          `json:"SendNodeScan" yaml:"SendNodeScan"`           //条件检查,是否已经发送给扫描节点进行扫描,true=已发送,无需再次发送 false=未发送给扫描节点，本次需要发送
	// 任务目标
	HttpSelectedScanUrlRowIde []string `json:"HttpSelectedScanUrlRowIde" yaml:"HttpSelectedScanUrlRowIde"` //用户选中需要扫描的URL 标识
	// HttpAuthzMarks 权限标记（2026-10-16）：数据包标识(IdeTraffic) → "high"（高权限账号）/ "low"（低权限账号）。
	// GUI「新建Web任务 > 扫描URL」表格右键「标记」写入，控制器原样存进任务 JsonText 并随任务下发到节点；
	// 消费方 = 越权检测器（scanVuln/privilegeVulnAuthz.go，vuln-000019）：先用**高权限标记包**的原会话请求一次作基线，
	// 再把**低权限标记包**的 Cookie/Token/Key 等认证头替换进去请求一次，相似度 ≥ 阈值即判"低权限能访问高权限接口"。
	// ⚠️ 三端逐字镜像：TestSecController/config/{taskWebType.go,TaskList.go}、GUI src/components/type/WebTaskType.ts。
	HttpAuthzMarks map[string]string `json:"HttpAuthzMarks" yaml:"HttpAuthzMarks"`
	// HttpRootDomainMarks 根域名标记（2026-10-21）：数据包标识(IdeTraffic) → 站点根路径（如 "/pass/"）。
	// GUI「新建Web任务 > 扫描URL」表格右键「标记为根域名」写入，控制器原样存进任务 JsonText 并随任务下发到节点。
	// 消费方 = 扫描链路（scanVuln/rootDomain.go）：只对 **TestDepth=single-domain（域名扫描）** 的 POC 生效——
	// 目标从 `scheme://host/` 改为 `scheme://host + 该路径`，于是 `http://a.com/pass/` 这类"应用部署在子目录"
	// 的站点也能扫到正确入口；**未标记的 URL 不受影响**，仍按主机根拼接（同一任务可混合两种口径）。
	// ⚠️ 三端逐字镜像：TestSecController/config/{taskWebType.go,TaskList.go}、GUI src/components/type/WebTaskType.ts。
	HttpRootDomainMarks      map[string]string `json:"HttpRootDomainMarks" yaml:"HttpRootDomainMarks"`
	WsSelectedScanUrlRowIde  []string          `json:"WsSelectedScanUrlRowIde" yaml:"WsSelectedScanUrlRowIde"` //用户选中需要扫描的Websocket 标识
	SSESelectedScanUrlRowIde []string          `json:"SSESelectedScanUrlRowIde" yaml:"SSESelectedScanUrlRowIde"`

	ControllerProxyListenPort   string `json:"ControllerProxyListenPort" yaml:"ControllerProxyListenPort"`     //控制器可用端口
	ListenProxyStatus           bool   `json:"ListenProxyStatus" yaml:"ListenProxyStatus"`                     //标记端口是否在监听状态 true=正在监听
	MitmProxyAuthUser           string `json:"MitmProxyAuthUser" yaml:"MitmProxyAuthUser"`                     //Mitm代理认证用户名
	MitmProxyAuthPass           string `json:"MitmProxyAuthPass" yaml:"MitmProxyAuthPass"`                     //Mitm代理认证密码
	ScanNodeUUID                string `json:"ScanNodeUUID" yaml:"ScanNodeUUID"`                               //TCP断开的时候需要发送指令关闭扫描节点对应的端口
	SourceUUID                  string `json:"SourceUUID" yaml:"SourceUUID"`                                   //来源UUID，就是这个配置是那个gui节点传过来的
	TargetUUID                  string `json:"TargetUUID" yaml:"TargetUUID"`                                   //目标UUID 就是这个数据应该给到哪个目标
	ScanNodeTcpProxyPortMapping string `json:"ScanNodeTcpProxyPortMapping" yaml:"ScanNodeTcpProxyPortMapping"` //临时 其实对应的端口为 ScanNodeMitmProxyPort，直接连接扫描节点的mitm进行转发，直接输入端口 8891 不带0.0.0.0
	// 任务目标
	SelectedScanUrlRowIds []string `json:"SelectedScanUrlRowIds" yaml:"selectedScanUrlRowIds"` // 已选择的扫描URL行ID列表
	VulnTemplateId        string   `json:"vulnTemplateId" yaml:"vulnTemplateId"`               //选中的漏洞模版标识符
	SelectedVulNum        int      `json:"SelectedVulNum" yaml:"SelectedVulNum"`               //实际扫描漏洞数量
	SelectedVulnIds       []string `json:"SelectedVulnIds"       yaml:"SelectedVulnIds"`       // 扫描的完整的漏洞列表Pco,实际需要扫描的漏洞Poc
	SelectedVulnIdsAdd    []string `json:"SelectedVulnIdsAdd"       yaml:"SelectedVulnIdsAdd"` // 在当前漏洞模版的基础上需要添加那些模版之外的漏洞
	SelectedVulnIdsSub    []string `json:"SelectedVulnIdsSub"       yaml:"SelectedVulnIdsSub"` //在漏洞模版的基础上减去那些漏洞

	ProxyMode string `json:"ProxyMode"      yaml:"ProxyMode"` // 代理模式: auto=自动检测 local=本地模式 direct=强制直连（控制器→扫描节点，适合DMZ/LAN） shared=共享管道（浏览器只连控制器端口，经 8812 管道送到节点多协议网关）；tunnel（公网部署）已下线，控制器会把历史值归一到 shared
	// 代理设置（任务设置1 - 被动流量代理设置卡片）
	AllowSourceIPs          []string      `json:"AllowSourceIPs"          yaml:"AllowSourceIPs"`          // 来源IP白名单，空=允许所有，支持单IP（192.168.1.1）和CIDR（10.0.0.0/8）
	CaptureDownProxyAddress string        `json:"CaptureDownProxyAddress" yaml:"CaptureDownProxyAddress"` // 被动流量下游代理地址，例如 http://127.0.0.1:8080 或 socks5://127.0.0.1:8080
	SecTestProxyAddress     string        `json:"SecTestProxyAddress"     yaml:"SecTestProxyAddress"`     // 安全测试代理地址，例如 http://127.0.0.1:8080 或 socks5://127.0.0.1:8080
	ScanNodeArr             []ScanNodeArr `json:"ScanNodeArr" yaml:"ScanNodeArr"`                         //扫描引擎
	// 端口监听设置（任务设置1 - 端口监听设置卡片）
	ScanNodeMitmProxyPort string `json:"ScanNodeMitmProxyPort"      yaml:"ScanNodeMitmProxyPort"` // 代理监听端口，默认 8890
	SelectedEngine        string `json:"SelectedEngine" yaml:"selectedEngine"`                    // 扫描引擎 扫描引擎节点唯一标识符
	TunnelPortMin         int    `json:"TunnelPortMin"  yaml:"TunnelPortMin"`                     // 隧道模式专用端口池起始端口，默认 50000
	TunnelPortMax         int    `json:"TunnelPortMax"  yaml:"TunnelPortMax"`                     // 隧道模式专用端口池结束端口，默认 59999

	// 匹配替换规则列表（任务设置1 - 匹配替换规则卡片）
	DefMatchReplacementRules []DefMatchReplacementRules `json:"DefMatchReplacementRules" yaml:"DefMatchReplacementRules"` // HTTP请求匹配替换规则列表

	// 黑白名单域名列表（任务设置1 - 黑白名单域名设置卡片）
	DefDomainListBlackWhite []DefDomainListBlackWhite `json:"DefDomainListBlackWhite" yaml:"DefDomainListBlackWhite"` // 域名黑白名单列表
	//扫描规则模版过滤条件
	VulnTemplateCalc VulnTemplateCalc `json:"VulnTemplateCalc" yaml:"VulnTemplateCalc"` //扫描模版基本信息
	// Hosts与跳过扫描配置（任务设置3）
	HostsContent     string `json:"HostsContent"     yaml:"hostsContent"`     // 自定义Hosts配置内容，格式同系统hosts文件，例如 127.0.0.1 localhost
	ScanningRange    string `json:"ScanningRange"   yaml:"ScanningRange"`     //限定扫描范围
	SkipScanDomainIP string `json:"SkipScanDomainIP" yaml:"SkipScanDomainIP"` // 跳过扫描的域名或IP，每行一个，支持通配符 *.google.com

	// Cookie与协议头配置（高级设置 - Cookie和协议头配置卡片）
	GlobalCookies               string `json:"GlobalCookies"               yaml:"globalCookies"`               // 全局Cookie设置，例如 sessionid=abc123; token=xyz789
	DefaultCustomProtocolHeader string `json:"DefaultCustomProtocolHeader" yaml:"DefaultCustomProtocolHeader"` // 自定义协议头，每行一个，例如 User-Agent: CustomAgent/1.0

	// 扫描参数配置（高级设置 - 扫描配置卡片）
	ScanPriority    string `json:"ScanPriority"    yaml:"scanPriority"`    // 扫描优先级 urgent=紧急 high=高 medium=中 low=低
	ScanConcurrency int    `json:"ScanConcurrency" yaml:"scanConcurrency"` // 任务运行最大并发数，范围 1-100
	// SmartThreadAdjust 智能调节线程（2026-10-21，**与 TestSecController/config/taskWebType.go 逐字镜像**，默认开启）：
	// true=根据目标健康状态自动降低并发，并在目标恢复正常后逐步恢复到 ScanConcurrency；
	// false=任务始终使用 ScanConcurrency 固定并发（不降级、不挂起）。
	// 指针类型兼容旧任务 JsonText 缺省（缺省视为开启）；只存 JsonText，不新增数据库列。
	SmartThreadAdjust *bool `json:"SmartThreadAdjust" yaml:"smartThreadAdjust"`
	// CurrentConcurrency 当前生效并发（控制器运行期字段，节点不消费）：由节点健康监测
	// 通过 ProgressIncrementReport 上报，控制器落 JsonText 供任务列表显示。镜像仅为结构一致。
	CurrentConcurrency int    `json:"CurrentConcurrency" yaml:"CurrentConcurrency"`
	RetryCount         int    `json:"RetryCount"      yaml:"retryCount"`    // 请求失败重试次数，范围 0-10
	Timeout            int    `json:"Timeout"         yaml:"timeout"`       // HTTP请求超时时间，单位秒，范围 1-300
	PageEncoding       string `json:"PageEncoding"    yaml:"PageEncoding"`  // 网站页面编码 auto=自动识别 utf8 gbk unicode iso-8859-1
	RefreshCookie      bool   `json:"RefreshCookie"   yaml:"refreshCookie"` // 是否定时刷新Cookie存活
	// 2026-09-20 扫描配置卡片新增：自动化爬虫（与控制器 config/taskWebType.go 镜像）
	EnableAutoCrawl bool `json:"EnableAutoCrawl" yaml:"enableAutoCrawl"` //启用自动化爬虫
	// HostPortCrawl 主机发现端口启用爬虫（2026-10-29，与控制器 config/taskWebType.go 镜像）：
	// 打开且本任务附带主机扫描（HostScanConf 带值）时，端口阶段发现的 HTTP/HTTPS 端点
	// 作为自动爬虫额外起点并自动加入扫描目标；归属只要求与勾选 URL 同域名/IP（不要求端口），
	// 但「限定扫描范围」写了端口时端口必须一致。
	HostPortCrawl bool `json:"HostPortCrawl" yaml:"hostPortCrawl"`
	// 网站指纹过滤（2026-10-22，与控制器 config/taskWebType.go 镜像）：
	// FingerprintFilterMode=""=跟随节点 ScanConfig.yaml；FingerprintActiveProbe=nil=跟随节点配置。
	FingerprintFilterMode  string `json:"FingerprintFilterMode,omitempty" yaml:"fingerprintFilterMode"`
	FingerprintActiveProbe *bool  `json:"FingerprintActiveProbe,omitempty" yaml:"fingerprintActiveProbe"`
	// EnableCveLibMatch 版本匹配开关（2026-11-22，与控制器 config/taskWebType.go、GUI WebTaskType.ts 逐字镜像）：
	// 消费方在**控制器**（画像/资产上报后的 CVE 库版本匹配闸门），扫描节点不消费该字段，
	// 保留只为三端结构镜像一致（仿 CurrentConcurrency 先例）。nil=开启（兼容旧任务 JsonText 缺省）。
	EnableCveLibMatch *bool `json:"EnableCveLibMatch,omitempty" yaml:"enableCveLibMatch"`
	// SiteLang 网站语言（2026-10-24，与控制器 config/taskWebType.go 镜像）：
	// ""=自动识别；unknown=未知不过滤；php/java/jsp/aspx/asp/dotnet/go/python（节点归一到引擎语言 id）。
	SiteLang string `json:"SiteLang,omitempty" yaml:"siteLang"`
	// RealtimeSensitiveMatch 实时匹配敏感信息（2026-10-09，GUI「高级设置>扫描配置」，默认 false）：
	// 开启后被动流量（HTTP 响应 / WebSocket 帧 / SSE 事件）在**批量推送给 GUI 时**按 vuln-000007
	// 的敏感信息规则匹配，命中即上报漏洞（写进「系统总览>扫描结果」）。
	// ⚠️ 与 TestSecController/config/taskWebType.go、TestSecScanGui 的 WebTaskType.ts 逐字镜像。
	RealtimeSensitiveMatch bool `json:"RealtimeSensitiveMatch" yaml:"realtimeSensitiveMatch"`
	AutoCrawlDepth         int  `json:"AutoCrawlDepth"  yaml:"autoCrawlDepth"` //爬虫深度（1-10，默认3）
	AutoCrawlDone          bool `json:"AutoCrawlDone"   yaml:"autoCrawlDone"`  //任务是否已完成首轮爬取（控制器落库，列优先）
	// 自动化爬虫最近一次结果统计（2026-10-23，控制器落库回写，随任务下发透传；节点只透传不写）。
	// ⚠ 与 TestSecController/config/taskWebType.go、GUI WebTaskType.ts 逐字镜像。
	AutoCrawlVisited  int    `json:"AutoCrawlVisited"  yaml:"autoCrawlVisited"`  //实际抓取成功的页面数
	AutoCrawlAccepted int    `json:"AutoCrawlAccepted" yaml:"autoCrawlAccepted"` //实际接收并加入扫描目标的条数
	AutoCrawlFailed   bool   `json:"AutoCrawlFailed"   yaml:"autoCrawlFailed"`   //本次爬取是否整体失败
	AutoCrawlReason   string `json:"AutoCrawlReason"   yaml:"autoCrawlReason"`   //整体失败原因（仅展示）
	AutoCrawlAt       string `json:"AutoCrawlAt"       yaml:"autoCrawlAt"`       //结果落库时间
	// AutoCrawlRun 控制器下发标记：本次下发是否需要本节点执行爬取（只有本轮第一个拿到任务的节点为 true）
	AutoCrawlRun bool `json:"AutoCrawlRun" yaml:"-"`
	// HostCrawlExtraSeeds 主机扫描发现的 HTTP 服务端点（2026-10-28，**节点运行期字段，yaml:"-"**）：
	// 混合任务（Web+主机扫描）先跑端口扫描阶段，把识别为 http/https 的端点（如 http://10.0.0.5:8080/）
	// 作为自动爬虫的**额外起点**——这样勾选「启用自动爬虫」时，主机扫描发现的 Web 站点也会被爬取
	// 并加入扫描目标（用户需求：发现的 http 端口要自动化爬虫并扫描）。
	// 由 QueueTaskInit 在爬虫前填充，不落库、不回传控制器。
	HostCrawlExtraSeeds []string `json:"-" yaml:"-"`
	// HostCrawlExtraIde 与 HostCrawlExtraSeeds 一一对应的**本地注入流量包标识**（capHost- 前缀）。
	// 注入包只存在于本节点内存（不落控制器库）；自动爬虫回执替换 HttpSelectedScanUrlRowIde 后，
	// QueueTaskInit 需把这些 Ide 追加回列表，保证它们仍参与本轮 POC 扫描。
	HostCrawlExtraIde []string `json:"-" yaml:"-"`
	ISMultiNodeScan   bool     `json:"ISMultiNodeScan"  yaml:"isMultiNodeScan"`     //多节点分布扫描
	IsIncrementalScan bool     `json:"isIncrementalScan"  yaml:"isIncrementalScan"` //是否为增量扫描 true=增量扫描
	// 任务基本信息（高级设置 - 任务控制卡片）
	TaskName string `json:"TaskName"   yaml:"taskName"` // 任务名称
	// ScanBatch 本次扫描批次号（**与控制器 config.NewWebScanTaskConfig.ScanBatch 镜像**，2026-09-22）：
	// 一轮扫描开始时由控制器生成随机值随任务下发；任务日志上报时带回，
	// 控制器据此把"同一次发起"的多端（扫描节点 + AiAgent）日志归并成列表里的一条。
	ScanBatch      string `json:"ScanBatch" yaml:"ScanBatch"`
	TaskRemark     string `json:"TaskRemark" yaml:"taskRemark"`          // 任务备注
	MsgListenError string `json:"MsgListenError"  yaml:"msgListenError"` //控制器是否监听成功,如果监听成功此值会赋值为ok ，否则赋值为具体错误原因,如果为空则说明还没有完成代理启动需要等待几秒
	// 任务级 AI 设置（阶段3，2026-08-29）：控制器 / AiAgent 消费；扫描节点只镜像不直接使用
	AiSettings TaskAiSettings `json:"AiSettings" yaml:"aiSettings"`
	//任务状态
	TaskStatus       int       `json:"TaskStatus"   yaml:"TaskStatus"`           //任务状态 0=已停止 1=等待调度(定时任务) 2=正在扫描 3=暂停扫描 4=扫描完成 5 = 正在排队（立即扫描后后端已接受，等待进入调度队列） 6 = 扫描异常（扫描器崩溃/超时/连接失败等非正常退出） 7 = 已取消（排队中或等待调度时用户主动取消，区别于已停止） 8 = 已挂起（目标连续失败/响应持续超时，节点暂停发包并每 5 分钟探测一次）
	ScanProgress     string    `json:"ScanProgress" yaml:"ScanProgress"`         //扫描进度 最大100%
	ScanStartTime    time.Time `json:"ScanStartTime" yaml:"ScanStartTime"`       //扫描开始时间
	ScanStartEndTime time.Time `json:"ScanStartEndTime" yaml:"ScanStartEndTime"` //扫描结束时间
	// SchedulePausedAt 「执行窗口结束」自动暂停的时刻（2026-10-20，与控制器逐字镜像，见 CLAUDE.md 3.691）。
	// 扫描节点**不消费**该字段（暂停/恢复都由控制器判定并通过 ModifyTaskStatus 通知），
	// 保留在结构体里只为两侧镜像一致、便于联调时看清"这次暂停是窗口到点造成的"。
	SchedulePausedAt time.Time `json:"SchedulePausedAt" yaml:"SchedulePausedAt"`
	// PauseReason 暂停原因（2026-11-02，与控制器逐字镜像）：manual=人工暂停 / schedule=执行时间段到点
	// 自动暂停。扫描节点**不消费**该字段（暂停/恢复都由控制器判定并通过 ModifyTaskStatus 通知），
	// 保留只为两侧镜像一致、便于联调时看清"这次暂停是谁造成的"。
	PauseReason      string                      `json:"PauseReason" yaml:"PauseReason"`
	ScanDomain       string                      `json:"ScanDomain"   yaml:"ScanDomain"`           //扫描域名,同一任务可能存在多个不同的域名需要扫描,多个域名使用英文逗号隔开,入库的时候会把这个值先计算好
	Critical         int                         `json:"Critical"   yaml:"Critical"`               //严重漏洞
	High             int                         `json:"High"   yaml:"High"`                       //高危漏洞
	Medium           int                         `json:"Medium"   yaml:"Medium"`                   //中危漏洞
	Low              int                         `json:"Low"   yaml:"Low"`                         //低危漏洞
	HttpRequest      int                         `json:"HttpRequest"   yaml:"HttpRequest"`         //Http请求数
	ScanError        string                      `json:"ScanError" yaml:"ScanError"`               //扫描错误原因
	ScheduleTask     ScheduleTask                `json:"ScheduleTask"   yaml:"ScheduleTask"`       //定时扫描任务配置信息
	ScanningProgress map[string]ScanningProgress `json:"ScanningProgress" yaml:"ScanningProgress"` //扫描进度,索引键为扫描节点Ide,记录每个扫描节点哪些Poc分配给了哪些节点,完成哪些数据包和Poc扫描
}

// SmartThreadAdjustEnabled 任务是否启用「智能调节线程」（2026-10-21，默认开启）。
// 指针为 nil 的旧任务（JsonText 无该字段）按开启处理；关闭时扫描节点使用固定并发。
// ⚠ 与 TestSecController/config/taskWebType.go 同名方法逐字镜像。
func (t *NewWebScanTaskConfig) SmartThreadAdjustEnabled() bool {
	return t.SmartThreadAdjust == nil || *t.SmartThreadAdjust
}

// ScanningProgress 扫描进度,记录哪些Poc分配给哪些扫描进度,哪个节点已扫描了哪些数据包和Poc
type ScanningProgress struct {
	AssignPoc           string `json:"AssignPoc" yaml:"AssignPoc"`                     //分配的Poc,多个Poc使用|分割
	ScanCompletePoC     string `json:"ScanCompletePoC" yaml:"ScanCompletePoC"`         //已完成扫描的Poc,多个Poc使用|分割
	ScanCompletePackAge int    `json:"ScanCompletePackAge" yaml:"ScanCompletePackAge"` //已完成扫描的数据包,多个Poc使用|分割
	// 1. 满分结业包：只要放进这个切片里的 PackHash，代表它已经【100%跑完了当前任务的所有POC】
	// 控制器收到后，直接在后端把这个包和所有 POC 绑定，传输体积：极小！
	FullCompletedPacksHash []string `json:"FullCompletedPacksHash"`

	// 2. 离散未完成包：只有当这个包还没有跑完所有 POC 时，才用这个 Map 汇报它阶段性完成的少数 POC
	// 结构：Map["PackHash"] -> ["PocId1", "PocId2"...]
	IncompletePairs map[string][]string `json:"IncompletePairs"`

	HttpReqPackNum int64 `json:"HttpReqPackNum" yaml:"HttpReqPackNum"` //http请求包总数（累计值）
	// SkippedPoc 因网站指纹不适用被跳过的 POC（2026-10-22；镜像控制器同名字段）
	SkippedPoc string `json:"SkippedPoc" yaml:"SkippedPoc"`
	// CurrentConcurrency 该节点当前生效并发（自适应降并发后的值，2026-10-21；镜像控制器同名字段）
	CurrentConcurrency int `json:"CurrentConcurrency" yaml:"CurrentConcurrency"`
}

// WebFingerprintReport 扫描节点上报的站点技术画像（2026-10-22 第二阶段）。
// ⚠ 与 TestSecController/config/taskWebType.go 逐字镜像（跨端协议结构体）。
type WebFingerprintReport struct {
	TaskIde  string              `json:"TaskIde"`
	NodeUUID string              `json:"NodeUUID"`
	Domains  []DomainFingerprint `json:"Domains"`
}

// DomainFingerprint 单个域名的技术画像（只上报已确认项与证据摘要，不含 Cookie/正文）。
type DomainFingerprint struct {
	Domain    string   `json:"Domain"`
	Lang      []string `json:"Lang,omitempty"`
	Apps      []string `json:"Apps,omitempty"`
	Servers   []string `json:"Servers,omitempty"`
	Oses      []string `json:"Oses,omitempty"` // 2026-10-24 扩容：七维画像（与控制器 config/taskWebType.go 逐字镜像）
	Wafs      []string `json:"Wafs,omitempty"`
	Cdns      []string `json:"Cdns,omitempty"`
	Devices   []string `json:"Devices,omitempty"`
	Evidence  []string `json:"Evidence,omitempty"` // 形如 rule=tech-wordpress-wp-content tech=wordpress source=body
	// VersionEvidences 版本证据明细（2026-11-07，CVE 库 Web 版本匹配配套）：Evidence 里带
	// ver= 的条目逐条展开——版本号是从哪个报文里匹配到的（Requests 为该版本号命中的本任务
	// 抓包，≤100 条，超出节点侧直接截断）。控制器据此给 CVE 库版本匹配漏洞填充
	// VulnerabilityDetail.Requests 与 SensitiveKeywords（GUI 请求/响应高亮）。
	// 旧控制器不识别自动忽略。⚠ 与 TestSecController/config/taskWebType.go 逐字镜像。
	VersionEvidences []VersionEvidence `json:"VersionEvidences,omitempty"`
	Coverage         string            `json:"Coverage,omitempty"`
	UpdatedAt        int64             `json:"UpdatedAt,omitempty"`
}

// VersionEvidence 一条带版本号的画像证据及其命中数据包（2026-11-07）。
// Matched/Source 为证据原文与来源（header:server 等），Requests 为请求/响应原文报文
//（节点侧已截断：单包请求 8KB / 响应 16KB）。⚠ 与 TestSecController/config/taskWebType.go 逐字镜像。
type VersionEvidence struct {
	Tech     string        `json:"Tech"`               // 组件/技术名（与 Evidence 行的 tech= 同源）
	Version  string        `json:"Version"`            // 从证据原文提取的版本号（即 ver=）
	Matched  string        `json:"Matched,omitempty"`  // 证据命中原文（如 "Server: nginx/1.18.0"）
	Source   string        `json:"Source,omitempty"`   // 证据来源（header:server / body 等）
	Requests []RequestData `json:"Requests,omitempty"` // 版本号命中的抓包（≤100，原始报文文本）
}

// TaskScanCompleted 上报任务扫描完成
type TaskScanCompleted struct {
	TaskIde             string `json:"TaskIde"    yaml:"TaskIde"`                      // 任务唯一Id标识符
	ScanCompletePackAge int    `json:"ScanCompletePackAge" yaml:"ScanCompletePackAge"` //已完成扫描的数据包,多个Poc使用|分割
	// 1. 满分结业包：只要放进这个切片里的 PackHash，代表它已经【100%跑完了当前任务的所有POC】
	// 控制器收到后，直接在后端把这个包和所有 POC 绑定，传输体积：极小！
	FullCompletedPacksHash []string `json:"FullCompletedPacksHash"`
	HttpReqPackNum         int64    `json:"HttpReqPackNum" yaml:"HttpReqPackNum"` //http请求包总数
	// NotFoundBaselines 404 基线样本（2026-09-25）：任务启动时扫描节点按域名采样"不存在页面"的响应，
	// 任务完成时随本指令上报控制器，供控制器对全部已上报漏洞做全局误报兜底比对。
	// ⚠ 与 TestSecController/config/taskWebType.go 的 TaskScanCompleted **逐字镜像**（跨端协议结构体）。
	NotFoundBaselines []NotFoundBaselineSample `json:"NotFoundBaselines,omitempty"`
	// SkippedPoc 因网站指纹不适用被跳过的 POC（2026-10-22）：任务完成时上报控制器，
	// 控制器从该节点的 AssignPoc 中剔除后再写增量扫描历史。
	SkippedPoc []string `json:"SkippedPoc,omitempty"`
}

// ScanVulnFalsePositiveMark 扫描节点请求把某条已入库漏洞标记为误报（2026-10-22）。
//
// 场景：耗时对比（MatchType=time）命中时先正常入库（进程被杀也不丢），任务结束复验
// 命中那一趟；干净地未命中时由节点发本指令，控制器把 (TaskIde, VulnHash) 标记为
// CurrentRank="false"（与人工/自动误报同一状态）。
// ⚠ 与 TestSecController/config/taskWebType.go 的 ScanVulnFalsePositiveMark **逐字镜像**。
type ScanVulnFalsePositiveMark struct {
	TaskIde  string `json:"TaskIde"`
	VulnHash string `json:"VulnHash"`
	VulnName string `json:"VulnName,omitempty"`
	OldRank  string `json:"OldRank,omitempty"`
	Reason   string `json:"Reason,omitempty"`
}

// TimeReconfirmQuery 节点请求控制器返回该任务"重启后仍待复验"的耗时对比漏洞（2026-10-22）。
// 任务续扫结束（上报 TaskScanCompleted 之前）才查询，不在进程启动时立即复验。
type TimeReconfirmQuery struct {
	TaskIde string `json:"TaskIde"`
}

// TimeReconfirmTaskVuln 控制器返回的单条待复验漏洞（仅复验所需字段，不含完整报文）。
// ⚠ 与 TestSecController/config/taskWebType.go 的 TimeReconfirmTaskVuln **逐字镜像**。
type TimeReconfirmTaskVuln struct {
	VulnIde     string `json:"VulnIde"`
	VulnHash    string `json:"VulnHash"`
	VulnName    string `json:"VulnName,omitempty"`
	URL         string `json:"URL,omitempty"`
	OldRank     string `json:"OldRank,omitempty"`
	HitAt       int64  `json:"HitAt,omitempty"`       // 首次命中时间（Unix 毫秒）
	Step        int    `json:"Step"`                  // payload 步骤索引（-1=无 payload）
	Payload     string `json:"Payload,omitempty"`     // 命中 payload
	PayloadVar  string `json:"PayloadVar,omitempty"`  // payload 变量名
	Dir         string `json:"Dir,omitempty"`         // 命中目录前缀
	FlowURL     string `json:"FlowURL,omitempty"`     // 复验目标 URL
	FlowMethod  string `json:"FlowMethod,omitempty"`  // 复验请求方法
	FlowDomain  string `json:"FlowDomain,omitempty"`  // 复验域名
	FlowTLS     string `json:"FlowTLS,omitempty"`     // 复验协议
	FlowHeaders string `json:"FlowHeaders,omitempty"` // 复验请求头
	FlowBody    []byte `json:"FlowBody,omitempty"`    // 复验请求 Body
}

// TimeReconfirmQueryResult 控制器→节点：待复验漏洞清单。
type TimeReconfirmQueryResult struct {
	TaskIde string                  `json:"TaskIde"`
	Vuls    []TimeReconfirmTaskVuln `json:"Vuls,omitempty"`
}

// ScanVulnTimeReconfirmState 节点回报单条耗时对比漏洞的复验状态（2026-10-22）。
// 只上报 passed / kept；failed（标记误报）走 MarkScanVulnFalsePositive。
type ScanVulnTimeReconfirmState struct {
	TaskIde  string `json:"TaskIde"`
	VulnHash string `json:"VulnHash"`
	State    string `json:"State"` // passed=仍命中 / kept=结果不可信保留
}

// TaskThrottleReport 自适应并发/任务挂起状态上报（2026-10-20）。
//
// 节点侧任务健康监测器在"降并发 / 挂起 / 目标恢复"时上报：
//   - TaskStatus=8：任务挂起（目标连续失败，节点每 5 分钟探测一次）；
//   - TaskStatus=2：恢复扫描（并发可能已降低，见 Concurrency）。
//
// 控制器只在当前状态是 2（正在扫描）或 8（已挂起）时接受该上报，
// 绝不覆盖用户主动的停止(0)/暂停(3)/取消(7)。
// ⚠ 与 TestSecController/config/taskWebType.go 的 TaskThrottleReport **逐字镜像**（跨端协议结构体）。
type TaskThrottleReport struct {
	TaskIde       string `json:"TaskIde"`
	TaskStatus    int    `json:"TaskStatus"`    // 2=正在扫描 8=已挂起
	Concurrency   int    `json:"Concurrency"`   // 当前有效并发（挂起时为挂起前的值）
	Domain        string `json:"Domain"`        // 触发降级的域名
	Reason        string `json:"Reason"`        // 触发原因（连续请求失败 / 响应耗时超过基准 / 目标恢复响应）
	PausedUntilMs int64  `json:"PausedUntilMs"` // 降并发后的暂停截止时间（毫秒时间戳，0=未暂停）
	Timestamp     int64  `json:"Timestamp"`
}

// ============================================================
// 404 基线样本（2026-09-25 误报抑制升级：任务启动主动采样）
// ============================================================
// 采样规则（用户口径）：
//  1. 域名级：每个域名随机抽一条被动流量取其协议头，对"域名+随机串"地址访问 2 次——
//     一次带 Cookie/Token/Basic 认证等原始协议头，一次去除认证头；
//  2. 数据包级：每个域名随机抽 3 个被动流量包，按其 URL 末层结构生成 3 个随机 URL
//     （同目录无后缀 / 同目录带后缀 / 上级目录带后缀，扩展名跟随原 URL：.php→.php、.aspx→.aspx，
//     原 URL 无扩展名则生成的随机 URL 也不带），使用原包 Method/协议头/POST Body
//     各带认证 + 去认证访问一遍。
//     这类页面通常是 404 页面，作为任务级误报比对基线：任何漏洞上报前先与其比对相似度。
//
// ⚠ 与 TestSecController/config/taskWebType.go 的 NotFoundBaselineSample **逐字镜像**（跨端协议结构体）。
type NotFoundBaselineSample struct {
	Domain     string `json:"Domain"`     // 归属域名（与 HttpCapturedFlow.Domain 同格式，如 http://host:port）
	URL        string `json:"URL"`        // 实际请求的随机 URL
	Method     string `json:"Method"`     // 请求方法
	Kind       string `json:"Kind"`       // 采样类型：NotFoundBaselineKindDomain / NotFoundBaselineKindPacket
	WithAuth   bool   `json:"WithAuth"`   // true=带 Cookie/Token 等认证头访问 false=已去除认证头访问
	StatusCode int    `json:"StatusCode"` // 响应状态码
	Body       []byte `json:"Body"`       // 响应体（采集时已截断至 NotFoundBaselineBodyCap 字节）
}

// 404 基线采样类型常量（语言无关短代码，跨端传输值）
const (
	NotFoundBaselineKindDomain = "domain" // 域名级采样：域名 + 随机串（协议头来自随机抽取的被动流量）
	NotFoundBaselineKindPacket = "packet" // 数据包级采样：按抽取数据包的 URL 结构生成随机 URL
)

// NotFoundBaselineBodyCap 单条基线样本响应体的最大保留字节数。
// 相似度比对（长度比 + 4-gram Jaccard）截断到该长度已足够，同时防止内存与跨端传输膨胀。
const NotFoundBaselineBodyCap = 8 * 1024

// NotFoundBaselineStore 任务级 404 基线样本集合（运行时内存，不入任务配置 JSON）
type NotFoundBaselineStore struct {
	Samples []NotFoundBaselineSample
}

// VulnTemplateCalc 计算漏洞模版必要结构体
type VulnTemplateCalc struct {
	TemplateIde      string                 `json:"TemplateIde"`      //漏洞模版唯一标识符,基于那个漏洞模版来进行筛选
	CalcVulnResult   []string               `json:"CalcVulnResult"`   //漏洞计算结果,固定漏洞会将这个结果直接入库,存放漏洞唯一标识符
	SelectionHistory []VulnSelectionHistory `json:"SelectionHistory"` //多关键字选择
	SearchKey        string                 `json:"SearchKey"`        //最后搜索的一个关键字
}

type VulnSelectionHistory struct {
	SelectAll           bool              `json:"SelectAll"`           //用户是否勾选全选
	AddVulnArr          []string          `json:"AddVulnArr"`          //添加的漏洞,存放漏洞唯一标识符
	AddVulnMap          map[string]string `json:"AddVulnMap"`          //添加的漏洞,存放漏洞唯一标识符Map,不入数据库,用于快速查询漏洞标识是否存在
	SubVulnArr          []string          `json:"SubVulnArr"`          //减少的漏洞,存放漏洞唯一标识符
	SubVulnMap          map[string]string `json:"SubVulnMap"`          //减少的漏洞,存放漏洞唯一标识符,不入数据库,用于快速查询漏洞标识是否存在
	SearchKey           string            `json:"SearchKey"`           //搜索关键字
	IsScopeTemplateOnly bool              `json:"IsScopeTemplateOnly"` //漏洞范围,只有在编辑模版模式的时候才有用 选中=当前漏洞模版范围,未选中=全局漏洞库
	IsGlobalAdjustment  bool              `json:"IsGlobalAdjustment"`  // 统一新增：标记是否为用户在弹窗全量视图下的单点手动覆盖/调整层

}

// ModifyTaskStatusScanNode 通知扫描节点修改任务状态
type ModifyTaskStatusScanNode struct {
	TaskIde string `json:"TaskIde"    yaml:"TaskIde"`
	//任务状态
	TaskStatus int `json:"TaskStatus"   yaml:"TaskStatus"` //任务状态 0=已停止 1=等待调度 2=正在扫描 3=暂停扫描 4=扫描完成 5=正在排队 6=扫描异常 7=已取消 8=已挂起
	// RequestId 本次状态变更请求的唯一标识（2026-10-21）：节点真正停下后原样回传，
	// 控制器据此忽略被新操作取代的旧请求回执。
	RequestId string `json:"RequestId"   yaml:"RequestId"`
}

// TaskStatusApplyReport 扫描节点「暂停/停止已真正生效」回执（2026-10-21，控制器镜像）。
//
// 节点侧要等到**任务执行函数全部退出**（QueueTaskInit 返回：扫描协程、收尾钩子、
// 任务日志上报都结束，不会再产生日志）才回本帧；控制器收到后才落 3/0 并刷新 GUI。
type TaskStatusApplyReport struct {
	TaskIde    string `json:"TaskIde"    yaml:"TaskIde"`
	RequestId  string `json:"RequestId"  yaml:"RequestId"`
	NodeUUID   string `json:"NodeUUID"   yaml:"NodeUUID"`
	TaskStatus int    `json:"TaskStatus" yaml:"TaskStatus"` // 目标状态 0=已停止 3=暂停扫描
	Applied    bool   `json:"Applied"    yaml:"Applied"`    // 节点侧执行已退出、目标状态已生效
	Timeout    bool   `json:"Timeout"    yaml:"Timeout"`    // 等待扫描协程退出超时（控制器兜底落终态）
	Error      string `json:"Error"      yaml:"Error"`      // 失败原因
}

// ScheduleTask 定时扫描任务结构体
type ScheduleTask struct {
	Type          string `json:"Type"   yaml:"Type"`                   //任务类型 每天=daily 一次=once 每周=weekly 每月=monthly 间隔性任务=interval
	StartDate     string `json:"StartDate"   yaml:"StartDate"`         // 开始日期
	EndDate       string `json:"EndDate"   yaml:"EndDate"`             // 结束日期
	StartTime     string `json:"StartTime"   yaml:"StartTime"`         // 开始执行时间 00:00
	EndTime       string `json:"EndTime"   yaml:"EndTime"`             // 结束执行时间 23:59
	Weekdays      []int  `json:"Weekdays"   yaml:"Weekdays"`           // 周(星期)选择 [1,2,3...]
	MonthDays     []int  `json:"MonthDays"   yaml:"MonthDays"`         // 月日期选择 [1,5,10,31...]
	IntervalValue int    `json:"IntervalValue"   yaml:"IntervalValue"` //间隔周期 3 代表3天或3月或3周后执行
	IntervalUnit  string `json:"IntervalUnit"   yaml:"IntervalUnit"`   //间隔任务时间单位 days=天
}

// ScanNodeArr 扫描节点
type ScanNodeArr struct {
	NodeIPPort  string `json:"NodeIP"`     //扫描节点 ip地址:端口，不参与json解析
	NodeUUID    string `json:"NodeUUID"`   //扫描节点 UUID
	NodeName    string `json:"NodeName"`   //扫描节点 名称
	NodeStatus  string `json:"NodeStatus"` //扫描节点 状态，不参与json解析
	NodeCPU     string `json:"NodeCPU"`    //扫描节点 CPU 核心数
	NodeCpusAge string `json:"CpusAge"`    //CPU使用率
	NodeMem     string `json:"NodeMem"`    //扫描节点 内存
	Hostname    string `json:"Hostname"`   //扫描节点 主机名
}

// HttpCapturedFlow 完整的请求/响应数据包，记录修改前后的对比信息
type HttpCapturedFlow struct {
	// ========== 基本请求信息 ==========
	//是否选中
	Selected bool `json:"Selected"`
	//被动流量唯一标识符 cap- 开头
	IdeTraffic string `json:"IdeTraffic"`
	//网页标题
	Title string `json:"Title"`
	// 请求方式：GET / POST / PUT / DELETE 等
	Method string `json:"Method"`
	//请求的MIME类型
	ReqMIME string `json:"ReqMIME"`
	//响应的MIME类型
	ResMIME string `json:"ResMIME"`
	//远程IP地址
	RemoteIp string `json:"RemoteIp"`
	//请求的域名
	Domain string `json:"Domain"`
	// 完整请求 URL，例如 https://example.com/login.php?a=1
	URL string `json:"URL"`
	// RootPath 站点根路径（2026-10-21）：测试深度=single-domain 的 POC 要拼接到这个路径之后。
	// 由任务配置 HttpRootDomainMarks（GUI「标记为根域名」）按 IdeTraffic 回填，形如 "/pass/"；空串 = 主机根。
	// 只影响 single-domain（域名扫描）的重写目标，pack/single-dir 仍按各自规则使用原始 URL。
	RootPath string `json:"RootPath"`
	//请求是否成功
	IsRequestSuccess bool `json:"IsRequestSuccess"`
	// 请求协议版本，例如 HTTP/1.1 / HTTP/2.0
	Proto string `json:"Proto"`
	//请求协议HTTP或HTTPS
	TLS string `json:"TLS"`
	//请求包长度  单位Kb
	RequestLength int `json:"RequestLength"`
	//返回包长度 单位Kb
	ResponseLength int `json:"ResponseLength"`
	// 请求协议头，key 为头名称，value 为头值列表
	// 例如 {"Content-Type": ["application/json"], "Cookie": ["a=1; b=2"]}
	RequestHeadersRaw []byte `json:"RequestHeadersRaw"`

	// 请求体原始字节，GET 请求通常为空
	RequestBody []byte `json:"RequestBody"`

	// ========== 基本响应信息 ==========

	// 响应状态码，例如 200 / 302 / 404
	StatusCode int `json:"StatusCode"`

	// 响应协议头，key 为头名称，value 为头值列表
	ResponseHeadersRaw string `json:"ResponseHeadersRaw"`

	// 响应体原始字节
	ResponseBody []byte `json:"ResponseBody"`

	// RespTruncated 响应体为**截断前缀**（2026-11-12，见 CLAUDE.md 3.1080）：响应超过
	// 捕获上限（1MB）时转流式实时转发给浏览器，被动流量只保留前 1MB 供预览；
	// 真实完整字节已直接回给浏览器（不经过本记录）。GUI 详情页据此显示"已流式转发"提示。
	RespTruncated bool `json:"RespTruncated"`

	// RawRelayed 畸形 / 走私类请求原样透传（2026-12-27，见 scanFun/rawRelay.go）：
	// 内层 net/http 解析器会拒绝（400/501，抓不到）或规范化重新序列化（走私特征被拆掉）
	// 的请求，网关按原始字节隧道转发并整段录制。匹配替换 / 自定义头 / 拦截面板不作用于它；
	// RawRelayReason 是触发原因（cl-te / transfer-encoding / content-length / bare-lf /
	// obs-fold / header / request-line）。与控制器 config.HttpCapturedFlow 逐字镜像。
	RawRelayed     bool   `json:"RawRelayed"`
	RawRelayReason string `json:"RawRelayReason"`

	// ========== 完整原始数据包（修改前）==========

	// 未修改前的完整请求数据包（纯文本格式，含请求行+请求头+空行+请求体）
	// 例如：
	//   POST /login.php HTTP/1.1\r\n
	//   Host: example.com\r\n
	//   Content-Type: application/x-www-form-urlencoded\r\n
	//   \r\n
	//   user=admin&pass=123
	RawRequestOriginal []byte `json:"RawRequestOriginal"`

	// 未修改前的完整响应数据包（纯文本格式，含状态行+响应头+空行+响应体）
	// 例如：
	//   HTTP/1.1 200 OK\r\n
	//   Content-Type: application/json\r\n
	//   \r\n
	//   {"code":0}
	RawResponseOriginal []byte `json:"RawResponseOriginal"`

	// ========== 完整修改后数据包 ==========

	// 修改后的完整请求数据包，格式同 RawRequestOriginal
	// 如果未修改则与 RawRequestOriginal 相同
	RawRequestModified []byte `json:"RawRequestModified"`

	// 修改后的完整响应数据包，格式同 RawResponseOriginal
	// 如果未修改则与 RawResponseOriginal 相同
	RawResponseModified []byte `json:"RawResponseModified"`

	// ========== 修改标记 ==========

	// 是否对请求包进行了修改（匹配替换规则或自定义头命中时为 true）
	IsRequestModified bool `json:"IsRequestModified"`

	// 是否对响应包进行了修改（匹配替换规则命中时为 true）
	IsResponseModified bool `json:"IsResponseModified"`

	// ========== 元信息 ==========

	// 流量唯一标识，用于前端关联请求和响应
	FlowID string `json:"FlowId"`

	// 所属任务 ID
	TaskIde string `json:"TaskIde"`

	// 请求发起时间（Unix 毫秒时间戳）
	RequestAt int64 `json:"RequestAt"`

	// 响应到达时间（Unix 毫秒时间戳），未收到响应时为 0
	ResponseAt int64 `json:"ResponseAt"`

	// 响应耗时（毫秒），= ResponseAt - RequestAt
	ElapsedMs int64 `json:"ElapsedMs"`
	//用来标记是否已经发送给gui界面 true=已发送
	SendSuss bool `json:"SendOK"`
	//数据包对应的Hash值
	Hash string `json:"Hash"`
}

// WebSocketTraffic MITM流量数据
type WebSocketTraffic struct {
	Id                       string `json:"Id"`
	Selected                 string `json:"Selected"`
	TaskIde                  string `json:"TaskIde"`    //任务唯一Id标识
	IdeTraffic               string `json:"IdeTraffic"` // 被动流量包唯一ID (f.Id)
	SendSuss                 bool   //是否已经发送到Gui界面
	StatusType               int    `json:"StatusType"`               //0=建立连接 1=发送数据 2=接收数据 3=关闭连接
	Proto                    string `json:"Proto"`                    //协议 HTTP/1.1
	Domain                   string `json:"Domain"`                   // 域名
	URL                      string `json:"URL"`                      // 完整URL
	Method                   string `json:"Method"`                   // 方法 (GET)
	Title                    string `json:"Title"`                    // 标题 (可选)
	StatusCode               int    `json:"StatusCode"`               // 状态码 (101)
	MIME                     string `json:"MIME"`                     // 固定的 "websocket"
	RequestLength            int64  `json:"RequestLength"`            // 请求头长度
	ResponseLength           int64  `json:"ResponseLength"`           // 响应/消息长度
	RemoteIp                 string `json:"RemoteIp"`                 // 远程IP
	ElapsedMs                int64  `json:"ElapsedMs"`                // 耗时
	RawRequestOriginal       string `json:"RawRequestOriginal"`       // 原始握手 请求头 字符串
	WebSocketSendMessage     []byte `json:"WebSocketSendMessage"`     // 最新发送消息
	RawResponseOriginal      string `json:"RawResponseOriginal"`      // 原始握手响应头字符串
	WebSocketResponseMessage []byte `json:"WebSocketResponseMessage"` // 最新接收消息
	Hash                     string `json:"Hash"`                     //数据包对应的Hash值
}

// SSETraffic MITM流量数据
type SSETraffic struct {
	Selected            string `json:"Selected"`
	Id                  string `json:"Id"`
	TaskIde             string `json:"TaskIde"`    //任务唯一Id标识
	IdeTraffic          string `json:"IdeTraffic"` // 唯一ID
	SendSuss            bool   // 是否已推送给前端
	StatusType          int    `json:"StatusType"`          // 0=建立连接 1=SSE事件 3=关闭连接
	Domain              string `json:"Domain"`              // 域名
	URL                 string `json:"URL"`                 // 完整 URL
	Method              string `json:"Method"`              // 请求方法 (GET)
	Proto               string `json:"Proto"`               // HTTP/1.1
	Title               string `json:"Title"`               // 页面标题（可选）
	StatusCode          int    `json:"StatusCode"`          // HTTP 状态码
	MIME                string `json:"MIME"`                // "text/event-stream"
	TLS                 string `json:"TLS"`                 // TLS 版本
	RequestLength       int64  `json:"RequestLength"`       // 请求体长度
	ResponseLength      int64  `json:"ResponseLength"`      // 事件数据长度
	RemoteIp            string `json:"RemoteIp"`            // 服务器 IP
	ElapsedMs           int64  `json:"ElapsedMs"`           // 耗时（毫秒）
	RawRequestOriginal  string `json:"RawRequestOriginal"`  // 原始请求协议头
	RawResponseOriginal string `json:"RawResponseOriginal"` // 原始响应协议头
	SSEUrl              string `json:"SSEUrl"`              // SSE 连接 URL
	SSEHeader           string `json:"SSEHeader"`           // 请求头（同 RawRequestOriginal）
	SSEEventType        string `json:"SSEEventType"`        // event 字段（事件类型）
	SSEEventID          string `json:"SSEEventID"`          // id 字段
	SSEEventData        string `json:"SSEEventData"`        // data 字段（纯字符串，前端直接显示）
	SSERetry            int64  `json:"SSERetry"`            // retry 字段（毫秒）
	Hash                string `json:"Hash"`                //数据包对应的Hash值
}

// CheckBatchUrlFile 检查批量添加URL文件数据必要结构体
type CheckBatchUrlFile struct {
	Hash             string `json:"Hash"`
	TaskIde          string `json:"TaskIde"`
	FileData         []byte `json:"FileData"`         //文件数据
	IsFileConsistent bool   `json:"IsFileConsistent"` //文件是否一致 用于对比控制器和扫描节点文件hash是否一致
}

// TaskAiSettings 任务级 AI 渗透设置（阶段3，2026-08-29）—— 镜像控制器
type TaskAiSettings struct {
	Enabled    bool            `json:"Enabled"    yaml:"enabled"`
	Threads    int             `json:"Threads"    yaml:"threads"`
	AuditFiles []TaskAuditFile `json:"AuditFiles" yaml:"auditFiles"`
}

// TaskAuditFile 单个代码审计包文件元数据
type TaskAuditFile struct {
	Name         string `json:"Name"         yaml:"name"`
	SizeMB       int    `json:"SizeMB"       yaml:"sizeMB"`
	Hash         string `json:"Hash"         yaml:"hash"`
	RelativePath string `json:"RelativePath" yaml:"relativePath"` // 存储相对路径（2026-09-09，与控制器镜像）
	Location     string `json:"Location"     yaml:"location"`     // 文件所在位置：controller=已上传控制器（2026-09-10，与控制器镜像）
}
