package confType

// MitmIntercept MITM 拦截（Burp Intercept 同款，2026-09-29）
//
// 三端镜像协议结构体（**跨端字段必须逐字一致，改动需三端同改**）：
//   - 扫描节点：TestSecScanClient/confType/MitmIntercept.go（本文件）
//   - GUI：TestSecScanGui/src/components/type/WebTaskType.ts（MitmInterceptPacket / MitmInterceptAction）
//   - 控制器：不解析这两个结构体（只按 GuiRelay 白名单原样转发、按 ProcessedTraffic 通用转发）
//
// 指令走向：
//   GUI →(MainGui/mitmInterceptEnable|mitmInterceptAction)→ 控制器 →(relayData/同名)→ 扫描节点
//   扫描节点 →(ProcessedTraffic/mitmInterceptData)→ 控制器 →(通用转发)→ GUI
//   扫描节点 →(relayData/mitmInterceptResult)→ 控制器 →(relayData 通用转发)→ GUI

// MitmInterceptDirRequest 拦截方向：请求（已走完规则/插件钩子、尚未发往远端服务器）
const MitmInterceptDirRequest = "request"

// MitmInterceptDirResponse 拦截方向：响应（已走完规则/插件钩子、尚未回给浏览器）
const MitmInterceptDirResponse = "response"

// MitmInterceptActForward 放行：应用 GUI 修改后的报文（RawRequest/RawResponse 为空 = 原样放行，即「下一个」）
const MitmInterceptActForward = "forward"

// MitmInterceptActDrop 丢弃：请求方向=不连远端、回浏览器占位响应；响应方向=浏览器收到占位响应
const MitmInterceptActDrop = "drop"

// MitmInterceptConfig GUI 下发的拦截开关配置（指令 mitmInterceptEnable 的 Data）
type MitmInterceptConfig struct {
	TaskIde         string `json:"TaskIde"`         // 任务唯一Id（拦截状态按任务隔离）
	Enable          bool   `json:"Enable"`          // true=启动拦截 false=停止拦截（停止时会放行所有挂起中的包）
	CaptureRequest  bool   `json:"CaptureRequest"`  // 捕获请求开关
	CaptureResponse bool   `json:"CaptureResponse"` // 捕获响应开关
}

// MitmInterceptPacket 节点推给 GUI 的待拦截数据包（指令 mitmInterceptData 的 Data）
// RawRequest/RawResponse 为 []byte，JSON 序列化后自动 base64（与 HttpCapturedFlow 的 Raw* 字段一致，GUI 端 atob 解码）
type MitmInterceptPacket struct {
	TaskIde     string `json:"TaskIde"`               // 任务唯一Id
	FlowId      string `json:"FlowId"`                // go-mitmproxy flow uuid（放行动作的回执键）
	Direction   string `json:"Direction"`             // request=请求方向 response=响应方向（MitmInterceptDir*）
	Method      string `json:"Method"`                // 请求方法
	URL         string `json:"URL"`                   // 完整请求 URL
	Host        string `json:"Host"`                  // 请求主机
	StatusCode  int    `json:"StatusCode"`            // 响应状态码（仅响应方向 > 0）
	TLS         string `json:"TLS"`                   // HTTP / HTTPS
	RawRequest  []byte `json:"RawRequest"`            // 当前生效的完整请求报文（请求行+头+空行+体）
	RawResponse []byte `json:"RawResponse,omitempty"` // 当前生效的完整响应报文（仅响应方向）
	QueuedAt    int64  `json:"QueuedAt"`              // 进入拦截队列的时间（Unix 毫秒）
}

// MitmInterceptAction GUI 下发的放行动作（指令 mitmInterceptAction 的 Data）
type MitmInterceptAction struct {
	TaskIde     string `json:"TaskIde"`               // 任务唯一Id
	FlowId      string `json:"FlowId"`                // 要放行的 flow uuid
	Direction   string `json:"Direction"`             // request / response
	Action      string `json:"Action"`                // forward / drop（MitmInterceptAct*）
	RawRequest  []byte `json:"RawRequest,omitempty"`  // forward 时用户修改后的请求报文（空=不修改）
	RawResponse []byte `json:"RawResponse,omitempty"` // forward 时用户修改后的响应报文（空=不修改）
	// GUI 工具栏「域名:端口(双击编辑)」与「HTTP/HTTPS 切换」的覆盖值（2026-09-29）：
	// 仅请求方向生效，在 RawRequest 写回之后应用——改的是真实发往远端的目标
	NewHost   string `json:"NewHost,omitempty"`   // 实际请求的域名:端口（空=不覆盖）
	NewScheme string `json:"NewScheme,omitempty"` // 实际请求的协议 HTTP/HTTPS（大小写不敏感，空=不覆盖）
}

// MitmInterceptResult 节点回执（指令 mitmInterceptResult 的 Data）：
//   - 开关指令回执：FlowId 为空，OK=开关已生效
//   - 动作找不到对应挂起包（已超时放行/已停止拦截）：OK=false，GUI 据此把该行从队列移除
type MitmInterceptResult struct {
	TaskIde   string `json:"TaskIde"`
	OK        bool   `json:"OK"`
	Enable    bool   `json:"Enable,omitempty"`    // 仅开关回执携带
	FlowId    string `json:"FlowId,omitempty"`    // 仅动作失败回执携带
	Direction string `json:"Direction,omitempty"` // 仅动作失败回执携带（GUI 定位行：FlowId|Direction）
	Message   string `json:"Message,omitempty"`
}
