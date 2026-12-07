package confType

// HookRules 单个节点里面对应的多条Hook规则
type HookRules struct {
	Total int        `json:"Total"` //规则条数
	Crc32 string     `json:"Hash"`  //所有规则的crc32 校验值,如果规则变动了则Crc32值也会变,避免平凡的深拷贝规则
	Rules []HookList `json:"Rules"` //对应多条规则

}

// HookTrafficPackDetail 获取某个Hook流量数据包详情
type HookTrafficPackDetail struct {
	TaskIde string `json:"TaskIde"` //获取的任务Ide标识符
	PackIde string `json:"PackIde"` //获取的数据包唯一标识符
}

// HookList 单条hook规则
type HookList struct {
	// HookType all=全部 vuln=漏洞列表 request=请求完整包 response=响应完整包 url=请求URL地址
	//          ai=**AI 请求 Hook**（2026-09-20 新增，控制器 config.HookTypeAi）：按 AiAgent 内置工具名
	//          捕获该工具发出的请求。本节点**不参与** ai 规则的匹配（下方 CheckMatchHookRules 只认
	//          vuln/url/request/response/all），ai 规则由 AiAgent 侧自行捕获后直接回传控制器。
	HookType string `json:"HookType"`
	// VulnIde 漏洞唯一标识符；HookType=ai 时为 AiAgent 内置工具名（如 http_request）
	VulnIde  string `json:"VulnIde"`
	Keyword  string `json:"Keyword"`  //Hook关键字
	Enabled  bool   `json:"Enabled"`  //是否启用  和是否勾选是同步的
	Selected bool   `json:"Selected"` //是否勾选 和是否启用是同步的
}

// SaveHookPack 保存Hook原始请求数据到本地json文件
type SaveHookPack struct {
	PackIde          string `json:"PackIde"    yaml:"PackIde"`                //流量数据包唯一标识符
	TaskIde          string `json:"TaskIde"    yaml:"TaskIde"`                //任务 Ide 唯一标识符
	PackType         string `json:"PackType"   yaml:"PackType"`               //数据包类型 HookHttpPack=http数据包
	HookMatchKeyword string `json:"HookMatchKeyword" yaml:"HookMatchKeyword"` //hook 匹配到的关键字
	HttpRequest      []byte `json:"HttpRequest"    yaml:"HttpRequest"`        //请求数据包
	HttpResponse     []byte `json:"HttpResponse"    yaml:"HttpResponse"`      //响应数据包
}

// HookTableLogRecord 定义前端Hook表格数据结构体
type HookTableLogRecord struct {
	PackIde          string `json:"PackIde" yaml:"PackIde"`                 // 唯一标识 ID
	TaskIde          string `json:"TaskIde"    yaml:"TaskIde"`              //任务 Ide 唯一标识符
	WebsiteTitle     string `json:"WebsiteTitle" yaml:"WebsiteTitle"`       // 网站标题
	Domain           string `json:"Domain" yaml:"Domain"`                   // 目标 Host / IP 带协议和端口
	RequestURL       string `json:"RequestURL" yaml:"RequestURL"`           // 完整的请求 URL
	RequestMethod    string `json:"RequestMethod" yaml:"RequestMethod"`     // 请求方法 (GET/POST等)
	HookMatchKeyword string `json:"HookKeyword" yaml:"HookKeyword"`         // Hook 匹配到的包或漏洞关键字
	ReqMIME          string `json:"ReqMIME" yaml:"ReqMIME"`                 // 请求的 MIME 类型
	RequestLength    string `json:"RequestLength" yaml:"RequestLength"`     // 请求大小描述 (如 1.2KB)
	RequestTime      string `json:"RequestTime" yaml:"RequestTime"`         // 请求发生时间
	RequestDuration  int64  `json:"RequestDuration" yaml:"RequestDuration"` // 请求耗时 (如 125ms)
	StatusCode       int    `json:"StatusCode" yaml:"StatusCode"`           // 状态码 (如 200)
	Selected         bool   `json:"Selected" yaml:"Selected"`               // 前端是否勾选
	// HookSource 来源链路（2026-09-20 新增，控制器 config.HookSourceScan/Ai 镜像）：
	// 本链路**恒为空**（=扫描节点）；"ai" 由 AiAgent 侧填充（AI 请求 Hook）。
	HookSource  string `json:"HookSource" yaml:"HookSource"`
	RawRequest  []byte `json:"RawRequest" yaml:"RawRequest"`   // 原始请求包 (Base64 编码的字节流),默认列表不包含这个数据
	RawResponse []byte `json:"RawResponse" yaml:"RawResponse"` // 原始响应包 (Base64 编码的字节流),默认列表不包含这个数据
}
