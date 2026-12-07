package confType

// ============================================================
// Go 热加载 POC 共享类型
// ============================================================
// 定义注入给 Go POC 脚本的 API 类型与调试通信结构体。
// 放在 confType 避免 gopoc 包（依赖 confType）与 scanFun/scanVuln 之间的循环依赖。

// GoFlow 注入给 Go POC 的请求流量数据（字符串化，解释执行友好）
type GoFlow struct {
	URL        string            // 完整请求 URL
	Method     string            // 请求方法 GET/POST/PUT...
	Host       string            // 目标主机名
	Scheme     string            // http / https
	Path       string            // 请求路径
	Query      string            // 查询参数（不含 ?）
	Headers    map[string]string // 请求头（key 小写）
	Body       string            // 请求体
	RawHeaders string            // 原始请求头文本（多行）
}

// GoHTTPResponse HTTP 请求响应（scan.HTTP 的返回值）
type GoHTTPResponse struct {
	StatusCode int               // HTTP 状态码（200/302/404...），0 表示请求失败
	Body       string            // 响应体文本
	Headers    map[string]string // 响应头（key 小写），如 resp.Headers["content-type"]
	Cookies    []string          // 响应 Set-Cookie 原始列表
	URL        string            // 最终请求 URL（含重定向后）
	TimeMs     int64             // 请求耗时（毫秒）
	RawHeaders string            // 原始响应头文本（多行）
	Error      string            // 请求失败的错误信息（成功为空）
}

// GoVulnFinding 漏洞发现结果（scan.Report 的参数）
type GoVulnFinding struct {
	Name     string // 漏洞名称
	Detail   string // 漏洞详情
	Evidence string // 命中证据（如响应片段/数据包文本）
	Level    string // 等级 critical/high/medium/low
	URL      string // 命中 URL（留空则用 Flow.URL）
	CVEId    string // 可选：CVE 编号（留空用模板 @meta）
	Request  string // 可选：触发请求报文（文本形式，供展示）
	Response string // 可选：命中响应报文（文本形式，供展示）

	// 敏感信息高亮（vuln-000007 专用，GUI 纯文本查看器按关键字高亮）
	SensitiveText      string   // 原始文本片段（命中内容前后各 200 字符）
	SensitiveKeywords  []string // 实际命中的关键字列表（GUI 高亮用）
	SensitiveMatchRule string   // 实际匹配的公式/规则
}

// GoPocTestRequest GUI 调试运行 Go POC 的请求（GUI→控制器→扫描节点）
type GoPocTestRequest struct {
	VulnIde   string            `json:"VulnIde"`   // 漏洞唯一标识符
	GoSource  string            `json:"GoSource"`  // Go 源码
	TargetURL string            `json:"TargetURL"` // 调试目标 URL（TestFlow 为空时自动构造）
	TestFlow  *HttpCapturedFlow `json:"TestFlow"`  // 调试流量包（可空，自动从 TargetURL 构造）
	Timeout   int               `json:"Timeout"`   // 执行超时（秒，默认 30）
	Proxy     string            `json:"Proxy"`     // 代理地址（可空）
}

// GoPocTestResult Go POC 调试结果（扫描节点→控制器→GUI）
type GoPocTestResult struct {
	VulnIde   string          `json:"VulnIde"`   // 漏洞唯一标识符
	Success   bool            `json:"Success"`   // 是否执行成功（含 POC 逻辑无异常）
	Findings  []GoVulnFinding `json:"Findings"`  // 漏洞发现列表
	Logs      []string        `json:"Logs"`      // 调试日志（scan.Log 输出）
	HttpCount int64           `json:"HttpCount"` // 脚本发起的 HTTP 请求数
	Error     string          `json:"Error"`     // 执行错误信息
}

// PocTestResult 测试验证统一结果（扫描节点→控制器→GUI）
type PocTestResult struct {
	VulnIde   string          `json:"VulnIde"`   // 漏洞唯一标识符
	Success   bool            `json:"Success"`   // 是否执行成功
	Found     bool            `json:"Found"`     // 是否命中漏洞
	Findings  []GoVulnFinding `json:"Findings"`  // 漏洞发现列表（go 类型）
	Logs      []string        `json:"Logs"`      // 执行/调试日志
	HttpCount int64           `json:"HttpCount"` // HTTP 请求数
	Error     string          `json:"Error"`     // 错误信息

	// ── 逐包回传（2026-09-20 新增：让 AI 能"自己看响应做判定"）──
	// HitPayload 命中的 payload（payload 枚举模式；单趟模式为空）
	HitPayload string `json:"HitPayload,omitempty"`
	// Exchanges 本次实际发出的每个请求步骤的请求/响应原文（**已脱敏截断**，见 MaxExchangeBytes）。
	// 用途：AI 调 request_vuln_verify 跑 yaml 模板后，需要看到真实请求与响应才能自行判定
	// "是不是漏洞"，而不是只拿到一个 true/false。为空表示调用方未要求回传（省带宽）。
	Exchanges []PocTestExchange `json:"Exchanges,omitempty"`

	// ── 判定过程回传（2026-11-10 新增：GUI「测试验证」运行结果胶囊化，详见 CLAUDE.md 3.1044）──
	// TotalMs 本次测试全流程耗时（毫秒）：创建扫描器 + 发包 + 匹配判定的总用时。
	TotalMs int64 `json:"TotalMs,omitempty"`
	// MatchEvidence 逐条匹配规则判定留痕（yaml 引擎）：每条规则的 匹配类型/部位/条件/期望值/
	// 实际命中值/是否成立/逻辑串接——GUI 运行结果按它渲染"匹配第几组规则是否成功"胶囊。
	// go/wasm 模板没有 yaml 匹配阶段，恒为空。
	MatchEvidence []MatchEvidence `json:"MatchEvidence,omitempty"`
	// HitKeywords 实际命中原文里的可高亮片段（GUI 在返回包里金黄高亮），未命中为空。
	HitKeywords []string `json:"HitKeywords,omitempty"`
}

// PocTestExchange 一次请求步骤的请求/响应原文（供 AI 判定用）
type PocTestExchange struct {
	Index    int    `json:"Index"`    // 请求步骤索引（从 0 起）
	URL      string `json:"URL"`      // 实际请求 URL
	Method   string `json:"Method"`   // 请求方法
	TimeMs   int64  `json:"TimeMs"`   // 请求耗时（毫秒）——时间盲注判定依据
	Request  string `json:"Request"`  // 原始请求报文（截断）
	Response string `json:"Response"` // 原始响应报文（截断）
	// StatusCode HTTP 状态码（0=该步请求最终失败/无响应）。GUI 数据包信息栏展示。
	StatusCode int `json:"StatusCode,omitempty"`
	// ReqBytes / RespBytes 完整请求/响应报文的原始字节数（截断前的长度，信息栏展示用）。
	ReqBytes  int `json:"ReqBytes,omitempty"`
	RespBytes int `json:"RespBytes,omitempty"`
}

// PocTestRequest 测试验证统一请求（GUI→控制器→扫描节点）
type PocTestRequest struct {
	PocType      string        `json:"PocType"`      // yaml / go / wasm（wasm 下一阶段）
	VulnIde      string        `json:"VulnIde"`      // 漏洞唯一标识符
	GoSource     string        `json:"GoSource"`     // GO 类型时的源码
	VulnForm     *VulnFormYaml `json:"VulnForm"`     // yaml 类型时的完整模板
	RequestData  string        `json:"RequestData"`  // 原始请求报文
	RequestIndex int           `json:"RequestIndex"` // 选中的请求步骤索引（POC 多轮请求中的第几个，从 0 起）
	TargetURL    string        `json:"TargetURL"`    // 备用：未填请求包时直接用的目标 URL
	Timeout      int           `json:"Timeout"`      // 执行超时（秒）
	ForceHttps   bool          `json:"ForceHttps"`   // 强制 HTTPS
	EngineNode   string        `json:"EngineNode"`   // 目标扫描节点 UUID
	// WantExchanges true=结果里回传逐包请求/响应原文（AI 派单用；GUI 测试验证不需要，省带宽）
	WantExchanges bool `json:"WantExchanges,omitempty"`
	// MaxExchangeBytes 单个请求/响应报文回传上限（字节，0=用默认 8192）
	MaxExchangeBytes int `json:"MaxExchangeBytes,omitempty"`
	// Proxy / Cookies / Headers 任务级网络配置（控制器注入）。
	// AI 派单时必须带：任务可能是"只有经代理才能访问"的目标，直连会失败且原因难查。
	// GUI 测试验证留空 = 直连（与改造前行为一致，避免 GUI 侧误注入）。
	Proxy   string `json:"Proxy,omitempty"`
	Cookies string `json:"Cookies,omitempty"`
	Headers string `json:"Headers,omitempty"`
	// MaxPayloads 单步 payload 枚举上限（0=节点默认）。AI 派单时由控制器按场景收紧，
	// 防止 AI 生成"5000 条 payload"的模板把目标打爆（请求数 = payload × 步骤数）。
	MaxPayloads int `json:"MaxPayloads,omitempty"`
}
