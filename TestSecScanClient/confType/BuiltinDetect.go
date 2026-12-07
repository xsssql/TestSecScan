package confType

// ============================================================================
// BuiltinDetect.go —— 「AI 派发内置漏洞检测」协议结构体（2026-09-17 新增）
// ============================================================================
// 背景（用户诉求）：
//   "扫描节点本身已经内置了注入、XSS、DNSLog、目录扫描的漏洞，当 AI 在测试这类漏洞的时候
//    直接调用扫描节点使用内置的方法进行测试，并告诉 AI 内置了哪些 Payload，
//    让 AI 来决定针对当前这个漏洞是否要增加 Payload 再扫描验证……
//    扫描节点使用固定的 Payload 测试完成之后直接告诉 AI 使用这个内置的漏洞验证方法
//    是否存在漏洞，存在漏洞的再让 AI 验证。"
//
// 为什么由节点执行：内置检测器（SQLi 四型 / XSS 三型 / DNSLog / 目录浏览 / 未授权）
// 就在节点侧，且自带"按 ScanSeed 分级的 payload 集 + 按参数位置(query/form/json/formjson)
// 自动替换"的成熟机制，速度与覆盖面都优于 AI 逐个手搓请求。
//
// 镜像约束（**两端镜像**）：控制器 `config/AiAgent.go` 的同名结构体必须逐字一致
// （AiAgent 侧不感知这两个结构体——它只经 AiSystemQuery 传参数，由控制器组装）。
//
// 任务网络约束（用户明确要求）：`Proxy` 必须由控制器按任务的安全测试代理设置注入，
// 节点**不得**在 Proxy 为空时"顺手直连"——那正是"必须经代理才能访问"的目标会失败的原因。

// BuiltinDetectRequest AI 派发一次内置检测（控制器 → 扫描节点，Command2="AiBuiltinDetect"）
type BuiltinDetectRequest struct {
	// ReqId 关联 id：控制器生成、节点原样回传，用于把异步结果对回发起方
	// （不复用 TCP 层的 Command4 回信 UUID——它为空时会被自动填成控制器自身 UUID，
	//  导致结果被静默丢弃，见 VerifyVuln 的既有缺陷）
	ReqId string `json:"ReqId"`
	// TaskIde 任务 ID：节点据此取任务级网络配置（代理/Cookie/头）做兜底
	TaskIde string `json:"TaskIde"`
	// VulnType 内置检测类型 key（见 scanVuln.BuiltinVulnCatalog，如 sqli_error / xss_reflected / dnslog / dir_browse）
	VulnType string `json:"VulnType"`
	// RawRequest burp 风格原始请求报文（请求行 + 协议头 + 空行 + Body）。
	// 为空时用 URL/Method 构造一个最简请求（GET）。
	RawRequest string `json:"RawRequest"`
	// URL / Method 目标（RawRequest 为空或解析不出时使用）
	URL    string `json:"URL"`
	Method string `json:"Method"`
	// ExtraPayloads AI 追加的 payload（与内置 payload 合并去重；AI 认为内置不够用时使用）
	ExtraPayloads []string `json:"ExtraPayloads"`
	// ScanSeed 扫描深度 1-5（决定内置 payload 条数；0 用默认 2）
	ScanSeed int64 `json:"ScanSeed"`
	// Timeout 单请求超时秒数（0 = 15）
	Timeout int `json:"Timeout"`
	// Proxy 任务"安全测试代理设置"（控制器注入；空串表示该任务未配置代理）
	Proxy string `json:"Proxy"`
	// Cookies / Headers 任务级 Cookie 与自定义协议头（控制器注入，节点按"任务为底座"合并）
	Cookies string `json:"Cookies"`
	Headers string `json:"Headers"`
}

// BuiltinDetectResult 内置检测结果（扫描节点 → 控制器，Command2="AiBuiltinDetectResult"）
type BuiltinDetectResult struct {
	ReqId string `json:"ReqId"`
	// VulnType / VulnIde / Name 本次检测的类型回显（AI 据此确认"跑的是哪一类"）
	VulnType string `json:"VulnType"`
	VulnIde  string `json:"VulnIde"`
	Name     string `json:"Name"`
	// Success 检测流程本身是否跑完（false 时看 Error；与"是否命中漏洞"无关）
	Success bool `json:"Success"`
	// Found 内置检测是否判定存在漏洞（用户要求：跑完先告诉 AI "是否存在"，再让 AI 去实测验证）
	Found bool `json:"Found"`
	// Rank 命中时的危险等级（未命中为 "none"）
	Rank string `json:"Rank"`
	// Evidence 命中证据摘要（命中参数 / payload / 响应片段），未命中为空
	Evidence string `json:"Evidence"`
	// PayloadsUsed 本次实际使用的 payload（内置 + AI 追加，去重后）
	PayloadsUsed []string `json:"PayloadsUsed"`
	// ParamHosts 可注入的参数位置类型（query/form/json/formjson）——AI 据此知道扫描覆盖了哪些位置
	ParamHosts []string `json:"ParamHosts"`
	// HttpCount 本次检测实际发出的 HTTP 请求数（AI 据此判断"扫得多深"）
	HttpCount int64 `json:"HttpCount"`
	// Error 流程错误（Success=false 时）
	Error string `json:"Error"`
}

// BuiltinPayloadsRequest 查询内置 payload 清单（控制器 → 扫描节点，Command2="AiBuiltinPayloads"）
type BuiltinPayloadsRequest struct {
	ReqId    string `json:"ReqId"`
	TaskIde  string `json:"TaskIde"`
	VulnType string `json:"VulnType"` // 空 = 返回全部类型的清单
	ScanSeed int64  `json:"ScanSeed"` // 0 = 用默认 2
}

// BuiltinPayloadsResult 内置 payload 清单（扫描节点 → 控制器，Command2="AiBuiltinPayloadsResult"）
type BuiltinPayloadsResult struct {
	ReqId string                `json:"ReqId"`
	Types []BuiltinVulnTypeInfo `json:"Types"`
	Error string                `json:"Error"`
}

// BuiltinVulnTypeInfo 单个内置检测类型的能力说明（**给 AI 看的**，故字段都是可读文案/清单）
type BuiltinVulnTypeInfo struct {
	Key     string `json:"Key"`     // 传给 AiBuiltinDetect 的 VulnType
	Name    string `json:"Name"`    // 中文名（如 "SQL 注入（报错型）"）
	VulnIde string `json:"VulnIde"` // 节点内部模板 id（vuln-000009）
	// ParamHosts 会被自动替换 payload 的参数位置（query/form/json/formjson）
	ParamHosts []string `json:"ParamHosts"`
	// Payloads 该类型在当前 ScanSeed 下的内置 payload（AI 据此判断"够不够用"）
	Payloads []string `json:"Payloads"`
	// DynamicNote 动态生成的 payload 说明（布尔/联合/时间盲注等不是固定清单）
	DynamicNote string `json:"DynamicNote"`
	// Description 一句话说明检测原理与局限（避免 AI 误以为"没命中就一定不存在"）
	Description string `json:"Description"`
}
