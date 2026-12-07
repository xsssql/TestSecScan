package confType

// ============================================================================
// AiHook —— AI 请求 Hook 协议（2026-09-20 新增）
// ============================================================================
// 背景（用户诉求）：「全局Hook配置 → Hook管理」此前只能 Hook **漏洞**（按漏洞标识/关键字匹配
// 扫描节点的流量）。用户要求把 **AI 请求**也纳入同一套 Hook：
//   "这个 Hook 可以支持 AI 请求的技能对应的工具吗，特别是网络请求的地方……
//    只要是这个任务发起的请求都支持 hook，将数据包和 hook 漏洞那种方式存到磁盘里面。"
//
// 设计（与扫描节点链路**并行**，不改变其行为）：
//   - 规则侧：GUI 新增 HookType=`ai`，VulnIde 填 **AiAgent 内置工具名**（如 http_request）；
//     控制器把已启用的 ai 规则过滤成 `AiHookRules{Tools}` 下发给 AiAgent。
//   - 捕获侧：AiAgent 在工具执行后自查规则，命中则把**该次真实请求/响应报文**组装成
//     HookTableLogRecord（HookSource="ai"、报文内联在 RawRequest/RawResponse）回传控制器；
//   - 落盘侧：控制器收到后走与扫描节点**同一条聚合管线**，落到同一份 log/hook/<TaskIde>.json，
//     于是「Hook管理 → 流量列表」里 AI 请求与漏洞 Hook 记录并列可见。
//
// 镜像约束（**必须逐字一致**）：控制器 `config/HookConfig.go` 的
// `AiHookRules` / `HookTableLogRecord` / `HookSourceAi` / `HookTypeAi`。
// ============================================================================

// HookTypeAi 规则类型：AI 请求 Hook（控制器 config.HookTypeAi 镜像）
const HookTypeAi = "ai"

// HookSourceAi 记录来源：AiAgent 工具链路（控制器 config.HookSourceAi 镜像）
const HookSourceAi = "ai"

// AiHookRules 控制器→AiAgent AI 请求 Hook 规则（AiCmdSetHookRules 载荷）。
//
// 只传"要捕获哪些工具"：AiAgent 侧不需要 HookType/Enabled/Selected 等展示态语义，
// 控制器已按 type=ai 且 Enabled 过滤去重。
type AiHookRules struct {
	Tools []string `json:"Tools"` //需要捕获的工具名（如 ["http_request","browser_navigate"]）
}

// HookTableLogRecord AI 请求 Hook 记录（控制器 config.HookTableLogRecord 镜像的**子集**）。
//
// 为什么是子集：AiAgent 只负责"填自己知道的字段"，其余字段（WebsiteTitle/ReqMIME 等）
// 由控制器侧既有结构体承载；两端 json 标签一致即可互相解析，缺字段反序列化为零值。
// 报文内联在 RawRequest/RawResponse（[]byte → JSON 自动 base64），GUI 直接用它渲染
// 「请求报文/响应报文」，不必再向节点拉取（AI 请求的报文文件在 AiAgent 上，节点没有）。
type HookTableLogRecord struct {
	PackIde          string `json:"PackIde"`         //数据包唯一标识（AI 链路用 `aihook-` 前缀）
	TaskIde          string `json:"TaskIde"`         //任务标识
	WebsiteTitle     string `json:"WebsiteTitle"`    //网站标题（AI 链路留空，控制器侧展示为空）
	Domain           string `json:"Domain"`          //目标 Host（含端口）
	RequestURL       string `json:"RequestURL"`      //完整请求 URL
	RequestMethod    string `json:"RequestMethod"`   //请求方法
	HookMatchKeyword string `json:"HookKeyword"`     //命中的规则关键字（AI 链路 = 工具名）
	ReqMIME          string `json:"ReqMIME"`         //请求 MIME
	RequestLength    string `json:"RequestLength"`   //请求大小描述
	RequestTime      string `json:"RequestTime"`     //请求发生时间
	RequestDuration  int64  `json:"RequestDuration"` //请求耗时（毫秒）
	StatusCode       int    `json:"StatusCode"`      //响应状态码
	Selected         bool   `json:"Selected"`        //前端勾选态（AI 链路恒 true）
	HookSource       string `json:"HookSource"`      //来源链路：本链路恒 "ai"
	RawRequest       []byte `json:"RawRequest"`      //原始请求报文（JSON 自动 base64）
	RawResponse      []byte `json:"RawResponse"`     //原始响应报文（JSON 自动 base64）
}
