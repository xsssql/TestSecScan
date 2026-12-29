package confType

import (
	"encoding/json"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TestSecTcpSec/scanfilter"
)

type Config struct {
	MinRandPort        int //生成最新随机端口范围 默认30000
	MaxRandPort        int //生成最大随机端口范围 默认40000
	MaxConcurrency     int //扫描节点总并发数
	CurrentConcurrency int //扫描节点当前并发数
	// WebFingerprintMode 网站指纹过滤模式（2026-10-22，ScanConfig.yaml → scan.WebFingerprintMode）：
	//   off      = 不做画像/不输出统计
	//   dry-run  = 只构建画像并记录“本应跳过”统计，实际仍扫描全部 POC（默认，安全灰度）
	//   on       = 预留：真正按画像跳过；当前版本尚未启用，按 dry-run 处理
	WebFingerprintMode string
	// WebFingerprintActiveProbe 是否允许主动探测（2026-10-22，scan.WebFingerprintActiveProbe，默认 true）：
	// 仅对被动证据不足的域名补 3 个无害 GET（首页/favicon/robots），必须走扫描过滤门禁与任务停止信号。
	WebFingerprintActiveProbe bool
}
type SysConf struct {
	TcpCoonOK           bool
	Language            string //用户选择的界面语言 cn=中文 en=英语 使用L锁
	Conf                Config //扫描节点默认配置信息
	GTcpTemp            []byte //当前TCP连接 接收到的所有数据将叠加到这个变量
	GlobalTcpArray      []TcpReceiveData
	HeartFunIsItRunning bool
	HeartServerData     string //记录最后发送的心跳字符
	HeartbeatNum        int    //记录心跳次数
	AppID               string
	PassiveTraffic      map[string]CapMap //被动流量全局数据HTTP、WebSocket、SSE，索引id为每个被动流量监听端口的任务id
	TcpConn             net.Conn          //当前TCP建立的连接句柄
	YamlFile            string            //程序默认配置文件路径
	TCPKey              string            //TCP通讯Key
	UUID                string            //每个节点对应的UUID值,每个数据包必须带上这个UUID已标记是来自哪个节点
	AESErrNum           int               //记录AES连续解密错误次数,如果大于等于3次则中控器器会主动端口
	AppSecret           string
	TaskRun             map[string]ScanTaskInfo //正在运行中的任务 索引id为任务 TaskIde
	ChanStop            ChanStop                //线程停止信号
	POC                 Poc                     //全部Poc数据
	HookRules           HookRules               `json:"HookRules"` //所有Hook规则 使用LTask锁
	// ScanFilter 全局扫描过滤规则（扫描前门禁，2026-09-21）：由控制器下发并本地缓存，
	// 命中即跳过该请求，防止写操作/文件上传/SQL 类请求被大批量扫描造成数据库脏数据。
	// 结构体与匹配引擎来自共享模块 TestSecTcpSec/scanfilter（与控制器/AiAgent 同一份实现）。锁 LTask
	ScanFilter scanfilter.Config
	// 节点可用性（2026-09-05 引擎节点管理）：false=被控制器停用，TaskCheck 拉取循环停止请求任务，
	// 直到控制器下发恢复（ctrlSetAvailable{Available:true}）。默认 true（见 ConfInit）。
	Available atomic.Bool
}

// ScanTaskInfo 必要的任务信息
type ScanTaskInfo struct {
	Config            NewWebScanTaskConfig //任务配置信息
	ScanCompletedHash map[string]string    //标记已经扫描完成的Hash值,索引键为被动流量数据包的Hash值,使用CalcRequestPackHash 计算
	// SkippedPoc 本任务因网站指纹不适用被跳过的 POC（2026-10-22）：任务完成时随 TaskScanCompleted 上报，
	// 控制器据此从增量扫描历史中剔除，避免站点换技术栈后永不重扫。
	SkippedPoc []string
	// Baselines 任务级 404 基线样本（2026-09-25）：任务启动时 CollectTaskNotFoundBaselines 按域名
	// 采样"不存在页面"的响应写入，供全部漏洞上报路径做相似度误报闸门比对；
	// 运行时内存数据，不入任务配置 JSON；任务完成时随 TaskScanCompleted 上报控制器。
	Baselines *NotFoundBaselineStore
}

type Poc struct {
	YamlPoc            map[string]VulnFormYaml //Yaml yaml格式模版Poc全部数据,索引键为 漏洞唯一标识符 VulnIde 锁LTask
	AllVulnIde         string                  //全部漏洞唯一标识符,包含Yaml和go的模版,中间使用,隔开 锁LTask
	Key                string                  //本地保存是时候默认的Key
	GoPoc              map[string]VulnFormYaml //Yaml go渲染格式模版Poc全部数据,索引键为 漏洞唯一标识符VulnIde 锁LTask
	YamlHashes         map[string]string       //yaml POC 内容指纹（方案A POC 同步 2026-09-07）：索引键为 VulnIde，值为 PocFingerprintOf 结果 锁LTask
	DnsLogPluginConfig DnsLogPluginConfig      //dnsLog扫描Payload配置 锁LTask
}

// PocRequestAll 请求控制器全部Poc结构体
type PocRequestAll struct {
	VulnIdeAll string
	Key        string //对Poc进行加密的密钥
}

// PocHashDetail 单个 yaml POC 的内容指纹（方案A POC 同步，2026-09-07）
type PocHashDetail struct {
	VulnIde string //漏洞唯一标识符
	Hash    string //POC 内容指纹（规范化字段串的 SHA-256，见 confType/PocFingerprint.go）
}

// PocSyncRequest 节点上报本机 yaml POC 指纹（节点→控制器，Command1="other" Command2="PocSync"）
type PocSyncRequest struct {
	Key       string          //节点本地 POC AES 密钥（补发加密用）
	TotalHash string          //本机全部 yaml POC 汇总指纹（明细按 VulnIde 排序拼接后再 SHA-256）
	Details   []PocHashDetail //本机逐份指纹明细
	// AllIdes 节点本地全部类型 POC 标识（yaml + go + wasm，按 VulnIde 排序）。
	// 与控制器 config.PocSyncRequest 逐字镜像（2026-10-23）：
	// yaml 指纹对比覆盖不到 Go/WASM，控制器据此把"节点多出的 POC"（含这两类）一并下发删除。
	AllIdes []string `json:"AllIdes,omitempty"`
}

// PocSyncDelete 控制器下发：需要节点删除的本地 POC 清单（控制器已删除的漏洞）
// 与控制器 config.PocSyncDelete 逐字镜像（字段名 + JSON tag），控制器以对象下发。
type PocSyncDelete struct {
	VulnIdes []string `json:"VulnIdes"`
}

type ChanStop struct {
	CapMapStopChan chan struct{} //流量转发停止信号信令
}

type CapMap struct {
	AllHttpCap      []*HttpCapturedFlow //所有Http被动流量临时存放数组
	AllWebsocketCap []*WebSocketTraffic //所有Websocket被动流量临时存放数组
	AllSSECap       []*SSETraffic       //所有SSE被动流量临时存放数组
	TaskConfig      NewWebScanTaskConfig
	BaseInfo        BaseInfo //保存基本必要信息
}
type BaseInfo struct {
	IsBatchAddUrlFile     bool //向控制器请求批量添加URL文件是否完成 true=完成
	IsHTTPRequestComplete bool //向控制器请求HTTP数据包是否完成
	IsWsRequestComplete   bool //向控制器请求WebSocket数据包是否完成
	IsSSERequestComplete  bool //向控制器请求SSE数据包是否完成
}

// 定义接口：让 funScan 可以调用 confType
type funScanCallback interface {
	SendTcpDataClientFun(conn net.Conn, command1Str string, command2Str string, dataByte []byte) error
}

type ConfClient struct {
	Fun funScanCallback
}

// JsonCommandAndData TCP 解析json数据临时存放
type JsonCommandAndData struct {
	CommandA string          `json:"CommandA"`
	Data     json.RawMessage `json:"Data"` // 保留原始 JSON
}

// JsonCommandAndDataByte TCP 解析json数据临时存放
type JsonCommandAndDataByte struct {
	CommandA string `json:"CommandA"`
	Data     []byte `json:"Data"` // data字段存储的为二进制数据
}

// TcpDataType TCP数据解析结果
type TcpDataType struct {
	UUID               string             //用于区分每个节点的ID值
	Command1Str        string             //一级指令
	Command2Str        string             //二级指令
	Command3Str        string             //三级指令 UUID 最终目标发给谁  填写all则发送给节点，填写空则只发给控制器
	Command4Str        string             //四级指令 UUID 回信应该给谁 如果这个参数填写空则回自动添加当前节点的UUID
	Source             string             //来源 0=GUI  1=控制器  2=扫描节点
	Data               []byte             //实际数据
	TcpNet             net.Conn           //当前连接的TCP对象
	JsonCommandAndData JsonCommandAndData //json 解析后CommandA和Data里面的数据
}

// ClientTask TCP 队列任务结构体
type ClientTask struct {
	Conn net.Conn
	Data []byte
}

// TcpReceiveData 定义一个结构体，用于接收收到的TCP数据
type TcpReceiveData struct {
	IfState  bool   //是否已经处理,假=未处理 真=已处理
	Command1 string //一级指令
	Command2 string //二级指令
	Source   string //来源 MainGui=主程序Gui界面
	TcpData  []byte //实际发送的数据 此处一般是json的数据
}

// GuiConfigUUIDInfo 针对GUI  每个GUI界面的配置,不同的用户可以打造不同的配置
type GuiConfigUUIDInfo struct {
	PageEncoding                string `json:"PageEncoding"`                //页面编码 默认为UTF8
	ScanConcurrency             string `json:"ScanConcurrency"`             //扫描并发量
	GuiFont                     string `json:"GuiFont"`                     //界面字体
	PacketFont                  string `json:"PacketFont"`                  //数据包字体
	CaptureDownProxyAddress     string `json:"CaptureDownProxyAddress"`     //抓包下游代理
	SecTestProxyAddress         string `json:"SecTestProxyAddress"`         //安全测试代理
	SkipScanDomainIP            string `json:"SkipScanDomainIP"`            //跳过扫描的域名
	DefaultCustomProtocolHeader string `json:"DefaultCustomProtocolHeader"` //默认自定义协议头

	SingleModeConfig struct {
		RunMode                  string `json:"RunMode"`                  //运行模式 single=单机模式 distributed=分布式模式  单机模式在启动时会运行集群控制器,分布式模式启动时只会运行Gui
		ControllerConnectionIP   string `json:"ControllerConnectionIP"`   //控制器连接IP 127.0.0.1
		ControllerConnectionPort int    `json:"ControllerConnectionPort"` //控制器连接端口  8812
	} `json:"SingleModeConfig"`

	DeveloperMode            bool                       `json:"DeveloperMode"`            //开发者模式 false=正常模式 true=开发者模式 开发者模式则会打开右侧控制栏
	DefMatchReplacementRules []DefMatchReplacementRules `json:"DefMatchReplacementRules"` //默认匹配规则
	DefDomainListBlackWhite  []DefDomainListBlackWhite  `json:"DefDomainListBlackWhite"`  //默认黑白名单域名列表
	GuiConfig                GuiConfig                  `json:"GuiConfig"`                //每个GUI连接都一样的 通用配置
}

// GuiConfig 针对GUI 通用的配置
type GuiConfig struct {
	TcpKey             string   `json:"TcpKey"`             //通讯密钥 默认 通信密码是 DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4  首次启动的时候会是这个密码，待所有客户端都连接成功后会协商更改密码,更改后再使用默认密码则无法通信
	PassiveSaveMaxDays int64    `json:"PassiveSaveMaxDays"` //被动流量最大保存天数
	DatabaseType       string   `json:"DatabaseType"`       //数据库类型 sqlite、PostSql关键字
	DbConnectionResult struct { //数据库连接结果
		Success bool   `json:"Success"` //连接成功为 true 否则为false
		Message string `json:"Message"` //连接成功或失败提示内容
	} `json:"DbConnectionResult"`
	APITokenPort int `json:"APITokenPort"` //APIToken 端口 默认为8813
}

// DefDomainListBlackWhite 默认域名列表 每个用户配置可能不一样
type DefDomainListBlackWhite struct {
	BlackWhiteIde     string `json:"BlackWhiteIde"`     //标识符
	BlackWhiteDomain  string `json:"BlackWhiteDomain"`  //域名
	IsBlacklist       bool   `json:"isBlacklist"`       //true=黑名单 false=白名单
	BlackWhiteRemarks string `json:"BlackWhiteRemarks"` //备注
	IsEnabled         bool   `json:"isEnabled"`         //true=启用
	Editing           bool   `json:"editing"`
}

// DefMatchReplacementRules 默认匹配替换规则
type DefMatchReplacementRules struct {
	MatchRulesIde    string `json:"MatchRulesIde"`    //匹配规则 标识
	Type             int    `json:"Type"`             //匹配类型  0=请求协议头, 1=请求体, 2=请求参数名, 3=请求参数值, 4=响应头, 5=响应体, 6=第一行请求
	SpecifyUrl       string `json:"SpecifyUrl"`       //指定Url 替换 *代表全部
	MatchRules       string `json:"MatchRules"`       //匹配规则
	ReplaceContent   string `json:"ReplaceContent"`   //替换内容
	MatchRulesStatus bool   `json:"MatchRulesStatus"` //匹配规则 状态 true=启用 false=未启用
	IsRegex          bool   `json:"IsRegex"`          //替换方式 正则或普通替换 true=正则 false=普通替换
}

// 注册扫描节点 结构体
type RegScanInfo struct {
	NodeUUID   string `json:"NodeUUID"`   //UUID
	NodeMem    string `json:"NodeMem"`    //内存信息
	NodeCPU    string `json:"NodeCPU"`    //CPU信息
	CpusAge    string `json:"CpusAge"`    //CPU使用率
	Hostname   string `json:"Hostname"`   //主机名
	NodeStatus string `json:"NodeStatus"` //状态 online=在线 offline=离线 error=错误
	NodeName   string `json:"NodeName"`   //扫描节点名称(用户备注)
	Version    string `json:"Version"`    //节点版本号（2026-09-06 引擎节点管理展示）
	// HostApi wasm 插件宿主能力版本（2026-09-27 新增，值=confType.HostApiVersion）。
	// 控制器据此**强制校验**插件 info.yaml 的 minHostApi：低于要求的节点不下发插件包
	//（插件 wasm 是静态导入宿主导出函数的，老节点收下也加载不了）。见 HostApi.go。
	HostApi int `json:"HostApi"`
	// JavaPath / PythonPath 本机外部工具运行时目录（2026-10-19 新增，值为**自动探测**结果，
	// 即含 java.exe / python.exe 的目录，见 wasmApp.DetectedToolEnv）。上报用途：GUI
	// 「外部工具环境」直接展示探测值，用户不必手敲路径；控制器存进 ScanNodeArr.JavaPath/
	// PythonPath，回显时把"GUI 保存的显式配置"与"节点探测值"分开（后者填 JavaPathDetected）。
	// 空 = 本机没探测到（GUI 显示"未探测到"，运行时回退 PATH 解析）。
	JavaPath   string `json:"JavaPath"`
	PythonPath string `json:"PythonPath"`
	// 压测能力（2026-10-30）：控制器据此判断节点能否参与智能分布式压测，
	// 并按 MaxVU/MaxRPS 加权分片。老节点不上报 = 不参与（Capable=false）。
	StressCapable bool `json:"StressCapable"`
	StressMaxVU   int  `json:"StressMaxVU"`
	StressMaxRPS  int  `json:"StressMaxRPS"`
	// PassiveBatchApi 被动流量「批量补包」协议能力（2026-12-17，与控制器 ScanNodeArr 镜像）：
	// true=本节点能处理 `ctlReRequest*DataBatch` 批量帧（一个帧带多个数据包）。
	// 控制器只在节点上报 true 时才用批量帧，否则回退逐包下发。
	PassiveBatchApi bool `json:"PassiveBatchApi,omitempty"`
}

// TcpJson 定义一个结构体，用于包裹其他动态的 JSON 数据
type TcpJson struct {
	Command1 string `json:"CommandA"` //json 一级指令
	TaskIde  string `json:"TaskIde"`  //任务唯一标识符
	Data     any    `json:"Data"`     //实际发送的数据 此处一般是json的数据
}

type Msg struct {
	Code      int         `json:"code"`                 // 业务状态码
	Success   bool        `json:"success"`              // 是否成功（前端更方便）
	Message   string      `json:"message"`              // 提示信息
	Data      interface{} `json:"data,omitempty"`       // 返回数据
	Error     string      `json:"error,omitempty"`      // 错误详情（调试用）
	RequestID string      `json:"request_id,omitempty"` // 请求ID（链路追踪）
	Time      int64       `json:"time"`                 // 时间戳

	// SystemProxy 扫描节点本机系统代理探测结果（2026-10-15 引入，2026-10-17 改为"只提示"）。
	// 只在 `newWebTaskStartListenSuccess` 回包里携带；其他指令为 nil（omitempty 不落地）。
	// GUI 据此**提示**用户"下游可能从系统代理出口发出"；节点侧不再自动填入
	// 「被动流量代理设置」（用户 2026-10-17 明确要求取消自动填入）。
	SystemProxy *SystemProxyPayload `json:"SystemProxy,omitempty"`
}

// SystemProxyPayload 扫描节点系统代理探测结果（跨端协议，字段名与 GUI 的 TS 类型逐字一致）。
//
// 2026-10-17：删除 AutoFilled / AppliedAddr —— 扫描节点**不再**把探测到的系统代理自动填入任务的
// 「被动流量代理设置」，这两个字段随之失去含义。旧 GUI 收到本结构时 `AutoFilled` 缺失按 false 处理
// （不填）、`AppliedAddr` 缺失回落 `Address`（仍能提示），不会误填。
type SystemProxyPayload struct {
	Detected   bool   `json:"Detected"`   // 是否探测到系统代理
	Address    string `json:"Address"`    // 规范化后的代理地址，如 http://127.0.0.1:8080
	EnvName    string `json:"EnvName"`    // 命中的环境变量名（HTTP_PROXY 等）；来自注册表时为空
	Source     string `json:"Source"`     // env / windows-registry / ""
	IsSelfMitm bool   `json:"IsSelfMitm"` // 代理端口 == 本任务 MITM 监听端口（用户刻意把系统代理指向本 MITM 抓包）⇒ GUI 不提示
}
type CallFun struct {
	// SendTcpData 发送TCP数据
	//
	// 参数说明：
	//   - conn: Tcp连接句柄，可为nil；为nil时根据 command3Str 选择目标
	//   - command1Str: 一级指令
	//   - command2Str: 二级指令
	//   - command3Str: 目标（UUID / gui / scan / all）
	//   - command4Str: 回信目标UUID，为空则自动填当前UUID
	//   - jsonCommand1: json一级指令
	//   - data json.Data里面存入的数据
	SendTcpDataJson func(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, jsonCommand1 string, data any) error
	// SendTcpData 发送TCP数据
	//
	// 参数说明：
	//   - conn: Tcp连接句柄，可为nil；为nil时根据 command3Str 选择目标
	//   - command1Str: 一级指令
	//   - command2Str: 二级指令
	//   - command3Str: 目标（UUID / gui / scan / all）
	//   - command4Str: 回信目标UUID，为空则自动填当前UUID
	//   - dataByte: 发送的数据内容
	SendTcpData func(conn net.Conn, command1Str string, command2Str string, command3Str string, command4Str string, dataByte []byte) error
	// TcpServerReceivedData 注意:收到完整数据包后调用此函数进行处理
	//
	// 参数说明：
	//   - conn: Tcp连接句柄
	//   - data: 收到的完整数据包,不包含校验码
	TcpServerReceivedData func(conn net.Conn, data []byte)
}

var (
	LogLock  sync.Mutex   //日志专用锁
	L        sync.Mutex   //配置锁、TCP锁
	LTask    sync.Mutex   //任务扫描专用锁
	YamlLock sync.RWMutex //读写Yaml配置文件专用读写锁
	Call     CallFun
	GConf    = SysConf{
		GlobalTcpArray: make([]TcpReceiveData, 0),
		GTcpTemp:       make([]byte, 0),
		TaskRun:        make(map[string]ScanTaskInfo),
	}
)

// MsgOk 通用成功
func MsgOk(data interface{}) Msg {
	return Msg{
		Code:    200,
		Success: true,
		Message: "ok",
		Data:    data,
		Time:    time.Now().Unix(),
	}
}

// MsgFail 通用错误消息返回
func MsgFail(code int, msg string, err error) Msg {
	e := ""
	if err != nil {
		e = err.Error()
	}

	return Msg{
		Code:    code,
		Success: false,
		Message: msg,
		Error:   e,
		Time:    time.Now().Unix(),
	}
}

// HttpReplayReuseItem 复用连接重放中的单个数据包（2026-12-22，与 GUI ReplayHTTP.vue 同键）。
// 多个 item 共用同一个 TCP 连接，按数组顺序原样发送 RequestBytes（不做报文重写），
// 典型场景为 HTTP 请求走私（CL.TE / TE.CL）验证。
type HttpReplayReuseItem struct {
	IdeTraffic   string `json:"IdeTraffic"`
	Name         string `json:"Name"`
	RequestBytes []byte `json:"RequestBytes"` // Base64 字符串
	TargetHost   string `json:"TargetHost,omitempty"`
	IsHttps      bool   `json:"IsHttps"`
}

// HttpReplayData  HTTP 重放
type HttpReplayData struct {
	ID         string `json:"ID"`
	Name       string `json:"Name"`
	IdeTraffic string `json:"IdeTraffic"`
	PacketType string `json:"PacketType"`
	ProxyUrl   string `json:"ProxyUrl"` //代理地址
	IsHttps    bool   `json:"IsHttps"`  //是否为https
	// 真实连接地址（2026-12-03，host[:port]，与 GUI ReplayHTTP.vue 的 TargetHost 字段同键）：
	// 非空 = TCP 连它，报文 Host 头原样发出（Host 头篡改类漏洞验证）；空 = 按报文 Host 头连接（旧行为）。
	// 控制器字节级透传该字段；控制器只权威覆写 ProxyUrl，不碰本字段。
	TargetHost         string `json:"TargetHost,omitempty"`
	RequestBytes       []byte `json:"RequestBytes"` // Base64 字符串
	RequestText        string `json:"RequestText"`
	Status             string `json:"Status"`             //重放状态 success 或 error
	ResponseBody       []byte `json:"ResponseBody"`       //返回的body数据
	StatusLine         string `json:"StatusLine"`         //返回包第一行数据 HTTP/1.1
	ResponseRawHeaders string `json:"ResponseRawHeaders"` //返回的协议头 多行文本，不包含 HTTP/1.1
	ResponseHeaderByte []byte `json:"ResponseHeaderByte"` //返回的数据包含协议头
	// 复用连接重放（2026-12-22）：
	//   ReuseItems  非空 = 批量同连接发送（节点按数组顺序在同一 TCP 连接上原样发出，逐响应回传）
	//   RawResponse 节点按 HTTP 响应分帧得到的**原始响应字节**（含状态行/头/体，原样展示）
	ReuseItems  []HttpReplayReuseItem `json:"ReuseItems,omitempty"`
	RawResponse []byte                `json:"RawResponse,omitempty"`
	// ExtraResponses：复用连接重放时，同一连接上排在正常 N 个响应之后“多出来”的响应
	// （请求走私场景：后端多处理了一个请求）。只随最后一个数据包的成功回包下发，GUI 单独展示。
	ExtraResponses []HttpReplayExtraResponse `json:"ExtraResponses,omitempty"`
	// WebSocket 升级握手重放（2026-12-27，见 scanFun/HttpReplayWs.go）：
	//   IsWebSocket=true 表示服务端已回 101；WsUrl 是给 GUI 建会话用的 ws(s)://host[:port]/path。
	//   此时 RawResponse 只有握手响应头（101 没有响应体）。控制器字节级透传这两个字段。
	IsWebSocket bool   `json:"IsWebSocket,omitempty"`
	WsUrl       string `json:"WsUrl,omitempty"`
}

// HttpReplayExtraResponse 复用连接重放的附加响应（同连接多出的第 N+1、N+2… 个响应）
type HttpReplayExtraResponse struct {
	Index      int    `json:"Index"`      // 第几个附加响应（从 1 起；整体第 N+Index 个响应）
	StatusLine string `json:"StatusLine"` // 状态行 HTTP/1.1 xxx yyy
	StatusText string `json:"StatusText"` // 状态码 + 文案
	Raw        []byte `json:"Raw"`        // 原始响应字节（Base64，含状态行/头/体）
}

// ───────────────────── 爆破列表（httpBrute，2026-10-05）─────────────────────
//
// **与 GUI src/components/js/utils/bruteForce/bruteTypes.ts 的 HttpBrute* 接口逐字镜像**，
// 改字段必须两端同改（见 CLAUDE.md「协议结构体两端/三端镜像」约定）。
// 指令：GUI→节点 httpBrute / httpBrute-stop / httpBrute-dryrun（3.506 链式试跑）；
//       节点→GUI httpBrute-push / httpBrute-err / httpBrute-dryrun-result（3.506）。

// HttpBruteVarData 一个变量的载荷（GUI 已跑完 payload 处理链，这里只传最终值）
type HttpBruteVarData struct {
	Name string `json:"Name"`
	// lines = 载荷用 \n 连接（省掉 JSON 转义开销，字典动辄几十万条）；json = 载荷含换行时的兜底
	Format   string `json:"Format"`
	Payloads string `json:"Payloads"`
	// DNSLog 载荷标记（3.534，与 GUI HttpBruteVarWire.DnslogCheck 逐字镜像）：true = 载荷为
	// DNSLog 域名，节点在每行响应完成后延时 3s 做 v 前缀 oracle 校验（TestSecVulnService
	// buildservice/dnslog.go 的 check 通道：应答 10.10.10.2 = 见过 marker / 127.0.0.1 = 没见过），
	// 命中行打 bruteFlagDnslog 回传。
	DnslogCheck bool `json:"DnslogCheck,omitempty"`
}

// HttpBruteKeywordData 一个关键字的逐行匹配选项（3.519；与 GUI bruteTypes.ts HttpBruteKeywordWire
// 逐字镜像，改字段必须两端同改）。数组与 Keywords 的有效行（滤空行/# 注释行）一一同序对齐；
// Enabled=false 的行仍占下标但不参与匹配（GUI 结果列表列头按同一下标口径展示）。
type HttpBruteKeywordData struct {
	Text            string `json:"Text"` //关键字文本（UseRegex=true 时是正则表达式）
	Enabled         bool   `json:"Enabled"`
	UseRegex        bool   `json:"UseRegex"`
	ExcludeHeaders  bool   `json:"ExcludeHeaders"`
	CaseInsensitive bool   `json:"CaseInsensitive"`
	// 匹配域（2026-10-30，与 GUI HttpBruteKeywordWire.Target 逐字镜像）：
	// '' = 响应体（旧口径，ExcludeHeaders 继续生效）；'status' = 仅状态行；'headers' = 协议头区（含状态行）；
	// 'full' = 完整包（状态行+协议头+响应体整体匹配，2026-10-31）。
	// 指针语义不需要：缺省空串即旧行为，旧 GUI 不带该字段也兼容。
	Target string `json:"Target,omitempty"`
}

// HttpBruteExtractorData 链式步骤的提取器（3.506）：从本步响应里取一个值存成运行期变量，
// 后续步骤在模板里以 §$步号.名字§ 引用（步号 = Steps 数组下标，0 起）。
// 正则按 RE2 兼容子集编写（Go regexp 与 JS RegExp 的公共部分），禁用反向引用/lookbehind。
type HttpBruteExtractorData struct {
	Name  string `json:"Name"`  //提取变量名
	From  string `json:"From"`  //取值来源：body / headers / status
	Regex string `json:"Regex"` //正则（空 = 取整个来源文本）
	Group int    `json:"Group"` //捕获组下标（1 起；0 = 整个匹配）
}

// HttpBruteStepData 链式步骤（3.506）。Steps 非空 = 按步骤链执行（每个载荷组合串行跑完整条链）；
// Steps 为空 = 旧单包行为（RequestTemplate 生效），完全向后兼容。
type HttpBruteStepData struct {
	Template   string                   `json:"Template"`             //该步报文模板（含 §载荷变量§ / §$N.名字§）
	Once       bool                     `json:"Once"`                 //true = 整轮只执行一次（如先登录拿 token，提取值全组合共享）
	Extractors []HttpBruteExtractorData `json:"Extractors,omitempty"` //本步响应的提取器
	StopIfNot  string                   `json:"StopIfNot,omitempty"`  //本步响应匹配不到该正则 → 中止该组合（不再发后续步骤）
	Judge      bool                     `json:"Judge"`                //该步响应用作关键字判定与结果展示（缺省 = 最后一步）
	// 本步骤是否 HTTPS（3.523，与 GUI bruteTypes.ts HttpBruteStepWire.IsHttps 逐字镜像，改字段两端同改）：
	// 每个步骤请求的域名可能不同，http/https 按步独立；指针为了区分「缺省」（nil = 回退顶层 IsHttps，
	// 旧 GUI 不带该字段）与「显式 false」（明确走 http）
	IsHttps *bool `json:"IsHttps,omitempty"`
	// 二进制步骤（2026-10-09，与 GUI bruteTypes.ts HttpBruteStepWire.TemplateBinary 逐字镜像）：
	// 上传文件等报文含图片/压缩流字节，Template 走 latin1 会被 JSON 的 UTF-8 重编码破坏 →
	// 二进制步骤用 TemplateBase64 承载**原始字节**（§变量§ 标记按 UTF-8 双字节写入），
	// 节点按字节渲染、**不做整包 CRLF 归一化**、**不做请求体字符集编码**。
	TemplateBinary bool   `json:"TemplateBinary,omitempty"`
	TemplateBase64 string `json:"TemplateBase64,omitempty"`
	// 本步「真实连接地址」覆写（2026-12-03，host[:port]，与 GUI bruteTypes.ts HttpBruteStepWire.TargetHost 逐字镜像）：
	// 非空 = TCP 连它，报文 Host 头原样发出（Host 头篡改类漏洞验证：请求头 Host 与实际连接地址允许不同）；
	// 空 = 按模板 Host 头/绝对 URL 解析（旧行为）。旧节点忽略此字段。
	TargetHost string `json:"TargetHost,omitempty"`
}

// StepHTTPS 步骤级 https（3.523）：nil = 回退顶层 IsHttps（旧 GUI 兼容）
func StepHTTPS(s *HttpBruteStepData, fallback bool) bool {
	if s != nil && s.IsHttps != nil {
		return *s.IsHttps
	}
	return fallback
}

// StepTargetHost 步骤级「真实连接地址」覆写（2026-12-03，与 StepHTTPS 同款兜底语义）：
// 步骤 TargetHost 非空用它；否则单包模式回退顶层 TargetHost；都空 = 按模板解析。
func StepTargetHost(s *HttpBruteStepData, fallback string) string {
	if s != nil && strings.TrimSpace(s.TargetHost) != "" {
		return strings.TrimSpace(s.TargetHost)
	}
	return strings.TrimSpace(fallback)
}

// HttpBruteStepStatData 链式结果里每一步的摘要（3.506）。判定步的完整报文仍在 Full/Patch。
// 3.515 起每步同时回传本步完整报文与提取值（GUI 结果页签可逐步翻看该行实际收发的每一步）；
// 均按 MaxPacketChars 截断，体积可控；单包模式 Steps 为空不受影响。
type HttpBruteStepStatData struct {
	Status int32  `json:"Status"`
	Length int32  `json:"Length"`
	TimeMs int32  `json:"TimeMs"`
	Err    string `json:"Err,omitempty"`
	// Judge = 本步是判定步（缺省最后一步）；GUI 标注与 URL 列取本步
	Judge bool `json:"Judge,omitempty"`
	// Req/Resp = 本步实际发送的请求 / 收到的响应（once 步骤在 runOnceSteps 填充）
	Req  string `json:"Req,omitempty"`
	Resp string `json:"Resp,omitempty"`
	// Extracts = 本步提取变量（键 = $步号.名字，与试跑 trace 同口径）
	Extracts map[string]string `json:"Extracts,omitempty"`
}

// HttpBruteData 开始爆破（GUI → 扫描节点）
type HttpBruteData struct {
	ID              string `json:"ID"`              //本次爆破标识（回包匹配 + 停止用）
	RequestTemplate string `json:"RequestTemplate"` //含 §变量§ 的原始报文（CRLF）；链式时 = 第一个非 once 步骤模板（兼容旧节点）
	IsHttps         bool   `json:"IsHttps"`
	// 代理地址（2026-10-20，与 GUI bruteTypes.ts HttpBruteWire.ProxyUrl 逐字镜像）：
	// GUI 取自「设置 > 基础设置 > 安全测试代理地址」；空 = 直连。
	ProxyUrl string `json:"ProxyUrl,omitempty"`
	// 单包（非链式）「真实连接地址」覆写（2026-12-03，与 GUI bruteTypes.ts HttpBruteWire.TargetHost 逐字镜像）：
	// 取主请求步骤的 targetHost；链式模式不用此字段（各步骤走 Steps[i].TargetHost）。
	// 非空 = TCP 连它，报文 Host 头原样发出（Host 头篡改类漏洞验证）；空 = 按模板解析（旧行为）。
	TargetHost string              `json:"TargetHost,omitempty"`
	Vars       []HttpBruteVarData  `json:"Vars"`            //顺序即组合展开顺序
	AttackMode string              `json:"AttackMode"`      //clusterBomb / pitchfork
	Steps      []HttpBruteStepData `json:"Steps,omitempty"` //链式步骤（3.506；非空 = 链式）
	// 单包（非链式）二进制步骤（2026-10-09）：与 HttpBruteStepData 的同名字段同义，
	// 用于"单包模板就是二进制上传报文"的场景（链式则用 Steps 里的字段）
	TemplateBinary        bool   `json:"TemplateBinary,omitempty"`
	RequestTemplateBase64 string `json:"RequestTemplateBase64,omitempty"`

	Threads          int  `json:"Threads"`
	RetryCount       int  `json:"RetryCount"`
	RetryPauseMs     int  `json:"RetryPauseMs"`
	DelayMs          int  `json:"DelayMs"`
	FollowRedirect   bool `json:"FollowRedirect"`
	UrlEncodePayload bool `json:"UrlEncodePayload"`

	RetryStatusCodes  string `json:"RetryStatusCodes"`  //命中即重新请求（| 分隔，支持 4xx）
	RetryBodyKeywords string `json:"RetryBodyKeywords"` //响应含这些字符即重新请求（| 分隔）

	Keywords               string `json:"Keywords"` //返回字符关键字列表（每行一个）
	KeywordUseRegex        bool   `json:"KeywordUseRegex"`
	KeywordExcludeHeaders  bool   `json:"KeywordExcludeHeaders"`
	KeywordCaseInsensitive bool   `json:"KeywordCaseInsensitive"` //关键字匹配忽略大小写（与 GUI bruteTypes.ts HttpBruteWire 逐字镜像，3.503）
	// 每个关键字一行独立选项（3.519，与 GUI bruteTypes.ts HttpBruteKeywordWire 逐字镜像，改字段必须两端同改）：
	// 与 Keywords 的有效行（滤空行/# 注释行）一一同序对齐；Enabled=false 的行仍占下标但不参与匹配。
	// 非空时优先按行选项匹配；空/缺省 = 回退旧全局三布尔（旧 GUI 兼容）
	KeywordItems []HttpBruteKeywordData `json:"KeywordItems,omitempty"`
	// 关键字匹配范围（3.518，与 GUI bruteTypes.ts HttpBruteWire 逐字镜像）：
	// 参与匹配的步骤下标逗号串（"0,2"，0 起）；空 = 仅判定步响应（缺省，兼容旧行为/旧配置）
	MatchSteps string `json:"MatchSteps,omitempty"`

	// 目标站点的报文编码（空 = 原样/UTF-8）：请求体按它编码、响应体按它（或响应头 charset）解码，
	// 中文站点（GBK/GB18030/Big5）才不会变成乱码。见 scanFun/HttpBruteCharset.go
	BodyCharset string `json:"BodyCharset"`

	// 自动计算 Content-Length（2026-12-29，与 GUI bruteTypes.ts HttpBruteWire.AutoContentLength 逐字镜像）：
	// 载荷替换完成后按最终报文的实际 body 长度重算 Content-Length（默认开；旧 GUI 不发该字段 = 关，兼容旧行为）。
	// 二进制步骤（TemplateBinary）不做此修正（改头会破坏原始字节）。
	AutoContentLength bool `json:"AutoContentLength,omitempty"`

	TimeoutSec     int `json:"TimeoutSec"`     //单次请求超时（秒）
	MaxPacketChars int `json:"MaxPacketChars"` //结果里单条报文的保留上限（字符；超出截断）
	MaxResults     int `json:"MaxResults"`     //结果条数上限

	// 仅错误路径使用（沿用 HttpReplayData 的字段名，GUI 侧同一套解析）
	IdeTraffic   string `json:"IdeTraffic"`
	Status       string `json:"Status"`
	ResponseBody []byte `json:"ResponseBody"`

	// AutoRecord 自动报告（2026-11-07，MCP 触发场景）：true 时任务结束后由**节点**把
	// 汇总计数 + 命中行上报控制器（BruteRecordSaveNode 指令）落压测/爆破报告库——
	// MCP 客户端没有 GUI 接收 httpBrute-push 帧，不自动上报结果就无从查询。
	// GUI 触发恒为 false（报告仍由 GUI 结束后 BruteRecordSave 上报，行为不变）。
	// RecordTaskName 自动报告的任务名（空 = "MCP爆破 <目标>"）。
	// ⚠ 控制器 config/StressType.go 的 BruteRecordNodeSave 消费此语义（跨端协议，改字段两端同步）。
	AutoRecord     bool   `json:"AutoRecord,omitempty"`
	RecordTaskName string `json:"RecordTaskName,omitempty"`
}

// HttpBruteItemData 一条爆破结果（节点 → GUI）
type HttpBruteItemData struct {
	Idx     int32   `json:"Idx"`  //组合序号（0 起）
	Vals    []int32 `json:"Vals"` //各变量载荷下标（值是 GUI 已有的数组，不重复回传）
	Status  int32   `json:"Status"`
	Length  int32   `json:"Length"`
	TimeMs  int32   `json:"TimeMs"`
	Retries int32   `json:"Retries"`
	Flags   int32   `json:"Flags"` //bit0 跟随过重定向 bit1 截断 bit2 命中重试条件 bit3 步骤链中止（3.506）
	Hits    []int32 `json:"Hits"`  //命中的关键字下标
	Err     string  `json:"Err,omitempty"`
	// 链式结果每步摘要（3.506；单包模式为空）
	Steps []HttpBruteStepStatData `json:"Steps,omitempty"`
	// -1 = Full 是本条自带的整包；>=0 = Patch 是相对该基线的补丁（Full 非空表示本条同时携带该基线的全文）
	BaseID int32  `json:"BaseID"`
	Full   string `json:"Full,omitempty"`
	Patch  string `json:"Patch,omitempty"`
}

// HttpBrutePushData 分批推送 / 结束帧（节点 → GUI）
type HttpBrutePushData struct {
	ID       string              `json:"ID"`
	Items    []HttpBruteItemData `json:"Items,omitempty"`
	Total    int32               `json:"Total"`
	Done     int32               `json:"Done"`
	Success  int32               `json:"Success"`
	Failed   int32               `json:"Failed"`
	Retried  int32               `json:"Retried"`
	Hits     int32               `json:"Hits"`
	Finished bool                `json:"Finished"` //结束帧
	Stopped  bool                `json:"Stopped"`  //结束原因：是否被用户停止
	Paused   bool                `json:"Paused"`   //当前是否处于暂停（不再发起新请求，在途的等其返回）
	Error    string              `json:"Error,omitempty"`
}

// HttpBruteDryRunData 链式试跑（GUI → 扫描节点，3.506）。
// 用第一个载荷组合（或用户手填的样例值）把整条步骤链串行跑一遍，每步的请求/响应/提取结果
// 一次性回传 —— 用户据此决定提取什么、条件怎么写（节点上执行，与正式爆破同一套编解码/重定向逻辑）。
type HttpBruteDryRunData struct {
	ID               string              `json:"ID"` //试跑标识（回包匹配）
	IsHttps          bool                `json:"IsHttps"`
	Steps            []HttpBruteStepData `json:"Steps"`   //完整步骤链（含 once）
	Samples          map[string]string   `json:"Samples"` //载荷变量 → 样例值（试跑时每个变量取一个值）
	FollowRedirect   bool                `json:"FollowRedirect"`
	UrlEncodePayload bool                `json:"UrlEncodePayload"`
	TimeoutSec       int                 `json:"TimeoutSec"`
	BodyCharset      string              `json:"BodyCharset"`
	// 试跑代理（2026-10-20，与 GUI HttpBruteDryRunWire.ProxyUrl 逐字镜像）：与正式爆破同源，空 = 直连
	ProxyUrl string `json:"ProxyUrl,omitempty"`
	// 自动计算 Content-Length（2026-12-29，试跑与正式爆破同口径；与 HttpBruteData.AutoContentLength 同义）
	AutoContentLength bool `json:"AutoContentLength,omitempty"`
	// 仅错误路径使用（GUI 侧同一套解析）
	Status       string `json:"Status"`
	ResponseBody []byte `json:"ResponseBody"`
}

// HttpBruteDryRunStepData 试跑的单步记录（节点 → GUI，3.506）
type HttpBruteDryRunStepData struct {
	Index    int               `json:"Index"`    //步骤下标（Steps 数组下标，0 起）
	Once     bool              `json:"Once"`     //是否 once 步骤
	Request  string            `json:"Request"`  //实际发送的请求报文（已渲染）
	Response string            `json:"Response"` //完整响应报文
	Status   int32             `json:"Status"`
	Extracts map[string]string `json:"Extracts,omitempty"` //本步提取结果（键 = $N.名字）
	Stopped  bool              `json:"Stopped"`            //StopIfNot 未命中而中止
	Err      string            `json:"Err,omitempty"`
}

// HttpBruteDryRunResultData 试跑整体回包（节点 → GUI，3.506，relayData 转发）
type HttpBruteDryRunResultData struct {
	ID    string                    `json:"ID"`
	Steps []HttpBruteDryRunStepData `json:"Steps,omitempty"`
	Error string                    `json:"Error,omitempty"`
}

// ReRequestHttpData 重新请求结构体
type ReRequestHttpData struct {
	TaskIde      string `json:"TaskIde"`
	ProxyUrl     string `json:"ProxyUrl"`
	HostsContent string `json:"HostsContent"`
	// TemporaryHostsContent（2026-10-27，与控制器 config.ReRequestHttpData 字段镜像）：
	// 非空 = 任务 Hosts 仅在本次重访期间临时叠加（备份→置顶→重访→原样还原），定时刷新
	// Cookie 使用；为空 = 既有语义（HostsContent 走 SetHosts 合并写久）。独立字段保证老
	// 节点忽略它时不会把任务 Hosts 永久写进用户 hosts。
	TemporaryHostsContent string   `json:"TemporaryHostsContent,omitempty"`
	IdeTraffic            []string `json:"IdeTraffic"` //重新请求的数据包唯一标识符
}

// ReRequestHttpBatchData 被动流量「批量补包」帧载荷（2026-12-17，与控制器 config 逐字镜像）。
// 一个帧携带多个数据包，替代逐包一帧的下发；仅在节点上报 PassiveBatchApi=true 时由控制器使用。
type ReRequestHttpBatchData struct {
	TaskIde string              `json:"TaskIde"`
	Items   []*HttpCapturedFlow `json:"Items"`
}

type ReRequestWsBatchData struct {
	TaskIde string              `json:"TaskIde"`
	Items   []*WebSocketTraffic `json:"Items"`
}

type ReRequestSseBatchData struct {
	TaskIde string        `json:"TaskIde"`
	Items   []*SSETraffic `json:"Items"`
}

type MsgAlertType struct {
	Msg      string `json:"Msg"`
	Title    string `json:"Title"`
	TypeMsg  int    `json:"TypeMsg"`
	Duration int    `json:"Duration"`
}
