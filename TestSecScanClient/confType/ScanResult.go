package confType

import "time"

// TaskScanResult 任务扫描结果响应结构体（对应整体接口响应）
type TaskScanResult struct {
	TaskIde         string                `json:"TaskIde"`         // 任务唯一标识 ID
	TaskName        string                `json:"TaskName"`        // 任务名称
	StartTime       time.Time             `json:"StartTime"`       // 任务开始时间
	EndTime         time.Time             `json:"EndTime"`         // 任务结束时间
	Priority        int                   `json:"Priority"`        // 任务优先级 (1:低, 2:中, 3:高)
	PageEncoding    string                `json:"PageEncoding"`    // 页面编码 (例如: UTF-8, GBK)
	EngineInfo      string                `json:"EngineInfo"`      // 扫描引擎信息/版本
	VulnRankStats   VulnRankStats         `json:"VulnRankStats"`   // 漏洞风险等级数量统计
	Domains         []DomainInfo          `json:"Domains"`         // 域名基本信息列表
	Vulnerabilities []VulnerabilityDetail `json:"Vulnerabilities"` // 扁平的漏洞明细列表（前端用此数组自动构建 ScanTree）
	// 分页元信息（2026-09-19）：与控制器 config.ScanResult.go 逐字镜像
	Total  int `json:"Total"`
	Offset int `json:"Offset"`
	Limit  int `json:"Limit"`
	// Error 本次请求的失败原因（2026-10-21）：GUI/节点按该字段区分"空结果"与"查询失败"
	Error string `json:"Error,omitempty"`
}

// VulnRankStats 漏洞等级数量统计
type VulnRankStats struct {
	Critical int `json:"Critical"` // 严重漏洞数量 (Rank 4)
	High     int `json:"High"`     // 高危漏洞数量 (Rank 3)
	Medium   int `json:"Medium"`   // 中危漏洞数量 (Rank 2)
	Low      int `json:"Low"`      // 低危漏洞数量 (Rank 1)
	False    int `json:"False"`    // 误报数量
	Ignore   int `json:"Ignore"`   // 已忽略数量
	Fixed    int `json:"Fixed"`    // 已修复数量 (重新扫描后未命中的漏洞)
}

// DomainInfo 域名基本信息
type DomainInfo struct {
	DomainID   string `json:"DomainID"`   // 域名 ID
	DomainName string `json:"DomainName"` // 域名名称 / IP
	IPAddress  string `json:"IPAddress"`  // 对应 IP 地址
	AssetCount int    `json:"AssetCount"` // 资产/URL 数量
}

// VulnVerifyRequest 漏洞验证请求参数（GUI→控制器，控制器再转发给扫描节点）
type VulnVerifyRequest struct {
	TaskIde  string `json:"TaskIde"`  // 任务唯一标识符
	VulnHash string `json:"VulnHash"` // 漏洞去重哈希
}

// VulnVerifyResult 漏洞验证结果（扫描节点→控制器→GUI）
//
// 与控制器 config/ScanResult.go 逐字镜像。ErrorCode 非空表示验证未执行/失败
// （POC 已删除、本地无模板、扫描器异常等），控制器不得按 Found=false 写成"已修复"。
type VulnVerifyResult struct {
	TaskIde      string `json:"TaskIde"`                // 任务唯一标识符
	VulnHash     string `json:"VulnHash"`               // 漏洞去重哈希
	VulnName     string `json:"VulnName"`               // 漏洞名称
	Found        bool   `json:"Found"`                  // true=漏洞仍存在 false=漏洞已修复（仅 ErrorCode 为空时有效）
	Rank         string `json:"Rank"`                   // 验证后的实时等级/状态（存在时为实际等级，不存在时为 fixed）
	ErrorCode    string `json:"ErrorCode,omitempty"`    // 失败码：poc_missing/poc_unavailable/verify_failed（GUI 按码本地化）
	ErrorMessage string `json:"ErrorMessage,omitempty"` // 失败详情（可选）
	// VersionRecheck 版本匹配类漏洞（VulnID=vuln-cvelib）复检的探测结果（2026-11-07）：
	// 组件名 → 本次重新探测识别出的版本号。节点本地没有 CVE 漏洞库（受影响版本区间在
	// 控制器），无法自证结论，只回传观测值；ErrorCode=VerifyErrCveLibRecheck 时由控制器
	// 重跑 MatchHostCve 判定 Found。⚠ 与 TestSecController/config/ScanResult.go 逐字镜像。
	VersionRecheck map[string]string `json:"VersionRecheck,omitempty"`
	// VerifyRequests 验证过程中实际收发的数据包（2026-11-07，用户需求：漏洞详情可切换查看
	// "验证漏洞数据包"）：只保留最新一次验证的结果（控制器覆盖写进漏洞 JsonText 的
	// VulnerabilityDetail.VerifyRequests）；Protocol=tcp/udp 时内容为 hex。HTTP 验证命中时
	// 取 Scanner.LastFoundDetail().Requests。⚠ 与 TestSecController/config/ScanResult.go 逐字镜像。
	VerifyRequests []RequestData `json:"VerifyRequests,omitempty"`
}

// 漏洞验证失败码（与控制器约定；GUI 按码显示本地化提示）
const (
	VerifyErrPocMissing     = "poc_missing"     // 控制器/节点本地都没有该 POC（例如已被删除）
	VerifyErrPocUnavailable = "poc_unavailable" // POC 存在但不可执行（缺请求配置/签名异常等）
	VerifyErrFailed         = "verify_failed"   // 扫描器创建失败/执行异常，未得出"是否仍存在"的结论
	// VerifyErrInconclusive 插件重验证已触发但窗口内未再命中（2026-11-07，插件检测异步且
	// 耗时不可控）——**未得出"是否仍存在"的结论**，控制器跳过状态更新，GUI 提示保持不变
	VerifyErrInconclusive = "verify_inconclusive"
	// VerifyErrCveLibRecheck 版本匹配类漏洞（vuln-cvelib）复检中间态（2026-11-07）：
	// 节点已完成重新探测、VersionRecheck 携带组件→版本观测值，最终结论（仍在/已修复/
	// 无法确认）由**控制器**按本地 CVE 库重跑版本区间匹配得出，不会原样透传到 GUI。
	VerifyErrCveLibRecheck = "cve_lib_recheck"
)

// CveLibVulnIde 本地 CVE 漏洞库版本匹配命中的伪模板标识（控制器 dispatch/CveLibHostMatch.go
// 的 hostCveVulnIde 同值镜像，2026-11-07）：漏洞验证按它路由到"重新探测版本"路径。
const CveLibVulnIde = "vuln-cvelib"

// ResultVulnTemplate 漏洞模板信息（对应 TemplateModal / TaskDetailPanel 中的列表）
type ResultVulnTemplate struct {
	VulnIde           string `json:"VulnIde"`           // 模板 ID 唯一标识符
	Name              string `json:"Name"`              // 漏洞模板名称
	Type              string `json:"Type"`              // 漏洞类型
	Rank              string `json:"Rank"`              // 默认风险等级 (4,3,2,1)
	Status            string `json:"Status"`            // 启用状态 (enabled/disabled)
	CveID             string `json:"CveID"`             // CVE 编号
	IssueDescription  string `json:"IssueDescription"`  // 漏洞描述
	FixRecommendation string `json:"FixRecommendation"` // 修复建议
}

// ==================== 核心：扁平化的漏洞明细结构体 ====================

// ScaComponent SCA 依赖漏洞的组件身份三元组（2026-11-08）。
// 镜像约束（**两端逐字一致**）：控制器 `config/ScanResult.go` ↔ 扫描节点 `confType/ScanResult.go`
// ↔ AiAgent `confType/AiType.go`（VulnerabilityDetail.ScaComponent 的承载类型）。
type ScaComponent struct {
	Ecosystem string `json:"ecosystem,omitempty"` // 依赖生态（npm/go/pypi/maven…）
	Name      string `json:"name,omitempty"`      // 组件名
	Version   string `json:"version,omitempty"`   // 清单中的精确版本
}

// ScaCveItem SCA 依赖漏洞的逐 CVE 明细（2026-11-08，镜像控制器 config/AiAgent.go）：
// CveId 为空时前端展示 VulnId（漏洞库主 ID）。扫描节点不产出，仅协议镜像字段。
type ScaCveItem struct {
	VulnId       string   `json:"vulnId"`
	CveId        string   `json:"cveId,omitempty"`
	Aliases      []string `json:"aliases,omitempty"`
	Severity     string   `json:"severity,omitempty"`
	Cvss         float64  `json:"cvss,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	Fixed        string   `json:"fixed,omitempty"`
	LastAffected string   `json:"lastAffected,omitempty"`
	Ref          string   `json:"ref,omitempty"`
}

// VulnerabilityDetail 单条漏洞完整明细（数据库入库&接口返回的核心实体）
type VulnerabilityDetail struct {
	// --- 1. 分组与归属字段（前端用于分组建树的关键依据） ---
	VulnIde      string `json:"VulnIde"`                // 漏洞详情唯一标识符
	TaskIde      string `json:"TaskIde"`                // 漏洞归属的任务唯一标识符（扫描节点上报时填充，控制器按此字段按任务存储/拉取）
	ScanNodeUUID string `json:"ScanNodeUUID,omitempty"` // 上报该结果的扫描节点 UUID（重启续扫时只复验本节点上报的耗时对比条目）
	VulnHash     string `json:"VulnHash"`               // 漏洞去重哈希（由任务ID+漏洞模板ID+域名+URL计算，同一任务下同一接口同一漏洞重复扫描时哈希一致，用于更新而非重复入库）
	DomainID     string `json:"DomainID"`               // 归属域名 ID
	DomainName   string `json:"DomainName"`             // 归属域名/主机名 (例如: example.com)
	VulnID       string `json:"VulnID"`                 // 漏洞模板/类型 ID
	VulnName     string `json:"VulnName"`               // 漏洞名称 (例如: SQL Injection)

	// --- 2. 状态与等级控制 ---
	Rank        string `json:"Rank"`        // 原始漏洞等级 (4:严重, 3:高危, 2:中危, 1:低危)
	CurrentRank string `json:"CurrentRank"` // 实时漏洞状态/等级 (4, 3, 2, 1, false:误报, ignore:忽略)
	PreVulnIde  string `json:"PreVulnIde"`  // 前置漏洞 Ide 标识符：该漏洞是在扫描某个 POC 时顺带发现的（如敏感信息/应用错误检测），记录前置 POC 的 VulnIde；用于漏洞复测时"先跑前置 POC 再检测"
	Confidence  int    `json:"Confidence"`
	RenderMode  string `json:"RenderMode"` // 结果渲染方式（2026-09-25，外部工具插件上报时携带）：html/md/text，空=纯文本  // 置信度/可信度 (1-100)，离线 DNSlog 仅延时命中时上报 30

	// --- 3. 受影响目标详情 ---
	URL               string `json:"URL"`               // 受影响的具体目标 URL
	HttpMethod        string `json:"HttpMethod"`        // HTTP 请求方法 (GET, POST 等)
	CveID             string `json:"CveID"`             // CVE 编号
	CvssScore         string `json:"CvssScore"`         // CVSS 评分
	AffectedProduct   string `json:"AffectedProduct"`   // 受影响的产品/组件
	IssueDescription  string `json:"IssueDescription"`  // 漏洞详细描述
	FixRecommendation string `json:"FixRecommendation"` // 漏洞修复建议

	// --- 3.1 多语言文本快照（2026-09-27 单文件多语言改造）---
	// 命中时把 POC 的全语言文本块随明细快照上报/入库（scan_vuln_result.JsonText），
	// GUI 按查看者界面语言渲染（缺失语言回退 DefaultLanguage）——切换界面语言后历史漏洞
	// 明细也能跟着翻译。VulnName/IssueDescription/FixRecommendation 平面字段保留为命中时
	// 解析的基准语言文本（日志/旧数据兜底），GUI 优先读 Languages。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	DefaultLanguage string                  `json:"DefaultLanguage,omitempty"` // 命中 POC 的基准语言（空=cn）
	Languages       map[string]VulnLangText `json:"Languages,omitempty"`       // 命中时 POC 的全语言文本快照（键=语言码）
	HitPayload      string                  `json:"HitPayload,omitempty"`      // 命中的 payload 原文（语言无关；GUI 按界面语言拼接证据行，不再拼进描述文本）
	// ── POC 判定提示（2026-12-16，取命中步骤 RequestConfig.PayloadJudge* 的**渲染值**）──
	// PayloadJudgeKind 判定原理：rce/traversal/xss/ssrf/sqli/file-read/upload/dnslog/oob/deserialize/redirect/custom；
	// PayloadJudgeItem 判定关键片段渲染值（与命中请求 URL 同一渲染上下文，变量替换口径一致）；
	// PayloadJudgeHint 自定义判定原理名称渲染值（仅 Kind=custom 生效）。
	// 三者全空 = 模板未声明，GUI 按 HitPayload 自动兜底组装提示。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	PayloadJudgeKind string `json:"PayloadJudgeKind,omitempty"`
	PayloadJudgeItem string `json:"PayloadJudgeItem,omitempty"`
	PayloadJudgeHint string `json:"PayloadJudgeHint,omitempty"`
	// DetectMethod 检测方式（2026-11-01）：real-poc=真实 POC 探测 / version-fingerprint=版本指纹检测。
	// 取命中模板的 VulnFormYaml.DetectMethod；空值 GUI 按 real-poc 展示。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	DetectMethod string `json:"DetectMethod,omitempty"`
	// IsRequestModified 请求报文被用户手工编辑过（2026-11-07，见 CLAUDE.md 3.1001）：
	// 用户在「漏洞详情 > 请求」修改第一个数据包报文（如过期 Cookie/Token 换新）后保存置 true；
	// 「验证漏洞」重建目标流量包读取 Requests[0]，自动使用修改后的报文。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanClient/confType/ScanResult.go、
	//    TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	IsRequestModified bool `json:"IsRequestModified,omitempty"`
	// FixVersion 推荐修复版本（2026-10-31 主机扫描误报根修配套，见 CLAUDE.md 3.910）：
	//   主机模板命中 = 规则 MaxVer（">=X"=升级到 X 及以上）。普通 Web POC 命中不填。
	//   随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	FixVersion string `json:"FixVersion,omitempty"`
	// ScaComponent SCA 依赖漏洞的组件身份（2026-11-08，镜像控制器 config.ScanResult.go）：
	// 控制器「验证漏洞」本地复检的定位键；扫描节点不产出，仅协议镜像字段。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	ScaComponent ScaComponent `json:"ScaComponent,omitempty"`
	// ScaCves SCA 依赖漏洞的逐 CVE 明细（2026-11-08，镜像控制器）：GUI 详情卡片渲染用；
	// 扫描节点不产出，仅协议镜像字段。随 JsonText 持久化，非表列。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	ScaCves []ScaCveItem `json:"ScaCves,omitempty"`
	// TextsSource 文本来源标记（2026-09-27）：POC 模板命中填 "template"（展示时控制器实时回库
	// 取最新模板文本，用户改模板后历史结果自动更新）；POC 代码覆盖名称/详情后清空（回退平面字段）
	TextsSource string `json:"TextsSource,omitempty"`
	// VerifyRequests 最新一次「验证漏洞」实际收发的数据包（2026-11-07，用户需求）：
	// 控制器在 UpdateVulnVerifyResult 时覆盖写入（只保留最新一次），随 JsonText 持久化；
	// GUI 漏洞详情用下拉在「漏洞扫描原始包 / 验证漏洞数据包」间切换展示。
	// ⚠ 与 TestSecController/config/ScanResult.go 逐字镜像（跨端协议结构体）。
	VerifyRequests []RequestData `json:"VerifyRequests,omitempty"`

	// --- 4. 关联的数据包与历史记录 ---
	Requests  []RequestData      `json:"Requests"`  // 关联的多组 HTTP 请求/响应数据包列表（文本形式，供界面展示）
	Flows     []HttpCapturedFlow `json:"Flows"`     // 关联的完整 HTTP 流量包列表（HttpCapturedFlow 结构，保存/还原完整请求响应，写入文件）
	Histories []RankHistory      `json:"Histories"` // 漏洞等级/状态修改历史列表

	// --- 5. 敏感信息高亮（vuln-000007 专用，GUI 纯文本查看器按关键字高亮） ---
	SensitiveText      string   `json:"SensitiveText"`      // 原始文本片段（命中内容前后各 200 字符，含全部命中，供 GUI 展示）
	SensitiveKeywords  []string `json:"SensitiveKeywords"`  // 实际命中的关键字列表（GUI 高亮用；regular 模式为命中的正则子串）
	SensitiveMatchRule string   `json:"SensitiveMatchRule"` // 实际匹配的公式/规则（describe + match + keyword）

	// --- 5.1 判定规则留痕（2026-10-16 新增）---
	// 每条 POC 匹配规则的求值留痕：规则定义（匹配类型/部位/条件/期望内容/逻辑串接）+ 该条是否成立
	// + 实际命中/观测到的内容。GUI 漏洞详情「判定规则」区块据此回答"扫描器依据哪条规则、
	// 匹配到什么内容，判定该漏洞存在"。
	// 为什么随明细携带而不是展示时回查模板库：只有命中那一刻才知道"实际匹配到了什么"；
	// 且留痕是事实（历史结果不随模板后续修改而变）。随 VulnerabilityDetail 序列化进
	// scan_vuln_result.JsonText，**不是表列、无需迁移**。
	// ⚠️ 与 TestSecController/config/ScanResult.go 逐字镜像（跨端协议结构体）。
	MatchEvidence []MatchEvidence `json:"MatchEvidence,omitempty"`

	// --- 5.1.1 耗时对比复验元数据（2026-10-22）---
	// 命中依赖 MatchType=time 的规则时置 true：结果**先正常入库**，任务结束（含进程重启后续扫）
	// 再按本块数据重跑命中那一趟；仍命中保留，干净未命中标记误报。
	// 随 VulnerabilityDetail 序列化进 scan_vuln_result.JsonText（**不是表列、无需迁移**），
	// 控制器按 TimeReconfirmState=pending 查出"重启后仍需复验"的条目。
	// ⚠️ 与 TestSecController/config/ScanResult.go、TestSecScanAiAgent/confType/AiType.go 逐字镜像。
	TimeReconfirm           bool   `json:"TimeReconfirm,omitempty"`           // 是否依赖耗时对比规则
	TimeReconfirmState      string `json:"TimeReconfirmState,omitempty"`      // pending=待复验 / passed=仍命中 / failed=已标记误报 / kept=结果不可信保留
	TimeReconfirmHitAt      int64  `json:"TimeReconfirmHitAt,omitempty"`      // 首次命中时间（Unix 毫秒），用于 30 秒冷却（重启后仍从原始命中时刻算）
	TimeReconfirmStep       int    `json:"TimeReconfirmStep,omitempty"`       // 命中 payload 所在请求步骤索引（-1=本趟无 payload）
	TimeReconfirmPayload    string `json:"TimeReconfirmPayload,omitempty"`    // 命中 payload 原文
	TimeReconfirmPayloadVar string `json:"TimeReconfirmPayloadVar,omitempty"` // payload 绑定变量名
	TimeReconfirmDir        string `json:"TimeReconfirmDir,omitempty"`        // 命中目录前缀（single-dir 多趟时使用）
	// 复验用的目标流量（命中趟第一步的实际请求；重启后节点据此重建 Scanner 的 Flow）
	TimeReconfirmURL     string `json:"TimeReconfirmURL,omitempty"`
	TimeReconfirmMethod  string `json:"TimeReconfirmMethod,omitempty"`
	TimeReconfirmDomain  string `json:"TimeReconfirmDomain,omitempty"`
	TimeReconfirmTLS     string `json:"TimeReconfirmTLS,omitempty"`
	TimeReconfirmHeaders string `json:"TimeReconfirmHeaders,omitempty"`
	TimeReconfirmBody    []byte `json:"TimeReconfirmBody,omitempty"`
}

// MatchEvidence 单条 POC 匹配规则的求值留痕（判定依据）
//
// 字段与 confType.VulnListType.go 的 MatchRule 一一对应：MatchType/Target/Condition/Content/
// Logic/ResponseIndex 是"这条规则怎么写"，Hit/Evidence 是"这次匹配的结果"。
// ⚠️ 与 TestSecController/config/ScanResult.go 逐字镜像（跨端协议结构体）。
type MatchEvidence struct {
	Index         int    `json:"Index"`         // 规则序号（从 1 开始，与模板 MatchRules 顺序一致）
	MatchType     string `json:"MatchType"`     // 匹配类型（text/regex/hex/status/expr/time/oob/similarity/xss）
	Target        string `json:"Target"`        // 匹配部位（body/header/status/req_url/all/cookie/title/raw_resp）
	Condition     string `json:"Condition"`     // 判定条件（contains/equals/not_contains/length_gt/...）
	Content       string `json:"Content"`       // 期望内容（渲染后的 Content；超长按 rune 截断）
	Logic         string `json:"Logic"`         // 与前一规则的逻辑串接（and/or；第一条为空）
	ResponseIndex int    `json:"ResponseIndex"` // 目标数据包索引（-100=所有响应包/-1=最后一个/0..n=指定）
	// HitResponseIndex 实际命中的响应包索引（0 基；-1=未命中/无响应包/expr·time·oob 等不依赖响应文本的判据（similarity 命中时为目标包索引））。
	// ResponseIndex 只说明"规则配置成匹配哪些包"，本字段才说明"这次到底是哪个包让它成立的"——
	// GUI 漏洞详情用它给"判定包"打胶囊（-100 时尤其需要）。
	HitResponseIndex int    `json:"HitResponseIndex"`
	Hit              bool   `json:"Hit"`      // 该条规则本次是否成立
	Evidence         string `json:"Evidence"` // 实际命中到的内容原文（未命中为空；time/oob 等无原文的给观测值）
}

// RequestData 单个 HTTP 请求与响应数据包组（支持包含多个数据包）
type RequestData struct {
	RequestID    string `json:"RequestID"`    // 数据包记录唯一 ID
	Index        int    `json:"Index"`        // 数据包序号/索引 (从 0 开始)
	RequestData  string `json:"RequestData"`  // 原始 HTTP 请求报文 (Base64 编码字符串或原始文本)
	ResponseData string `json:"ResponseData"` // 原始 HTTP 响应报文 (Base64 编码字符串或原始文本)
	TimeMs       int64  `json:"TimeMs"`       // 该数据包从发起请求到收到响应的耗时（毫秒，0=未知），GUI 数据包详情底部信息栏展示（时间盲注误报观察）
	// SourceTag URL 级发现来源短代码（2026-09-11，与控制器 config/ScanResult.go 镜像，语言无关）：
	// 扫描节点上报恒为 "poc"；"ai-pentest"（AI自动渗透）/"ai-audit"（AI代码审计POC）由后续 AI 入库链路填写。
	// 短代码设计：多语言切换时旧数据不产生未知文案（GUI 按短代码经语言包渲染）
	SourceTag string `json:"SourceTag,omitempty"`
	// Protocol 报文协议（2026-11-07，主机扫描探针数据配套；与控制器 config/ScanResult.go 逐字镜像）：
	// ""/"http" = HTTP 报文（默认，兼容历史数据）；"tcp"/"udp" = 原始协议数据，
	// 此时 RequestData/ResponseData 为 **hex 字符串**，GUI 走 Hex 查看器展示（主机扫描探针收发数据）。
	Protocol string `json:"Protocol,omitempty"`
}

// RankHistory 漏洞等级与状态修改历史记录（对应 HistoryModal.vue）
type RankHistory struct {
	HistoryID  string    `json:"HistoryID"`  // 历史记录 ID
	Operator   string    `json:"Operator"`   // 操作人/修改人
	OldRank    string    `json:"OldRank"`    // 原等级/状态
	NewRank    string    `json:"NewRank"`    // 修改后的新等级/状态
	Remark     string    `json:"Remark"`     // 修改备注/原因
	ChangeTime time.Time `json:"ChangeTime"` // 修改时间
}
