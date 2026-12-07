package wasmApp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 应用插件钩子（应用_ 前缀导出函数）
//
// 所有钩子函数名统一使用「应用_」前缀。插件**只实现自己需要的钩子**，
// 宿主在编译后检测导出表，没有导出的钩子一律不调用（不浪费资源/时间）。
//
// 数据通道（与控制器 wasmPlugin 一致）：
//   请求 JSON 写入 stdin → 宿主调用「应用_xxx」导出函数 → 插件把结果写到 stdout：
//     [LOG]  <消息>                   调试日志
//     [RESP] <JSON>                   结果（handled/error + 钩子自定义字段）
// ============================================================

const (
	// HookPrefix 应用插件钩子统一前缀
	HookPrefix = "应用_"

	// HookInit 启动初始化钩子（可选）：宿主加载插件后调用一次（reqJSON={}），
	// 插件在此输出 [INIT] 声明能力点与外部工具清单，供后续调用前的门控使用。
	HookInit = "应用_Init"
	// HookTcpDataReceived 收到 TCP 数据（解析后、内置分发前）；可查看/修改/消费
	HookTcpDataReceived = "应用_OnTcpDataReceived"
	// HookTcpDataSend 将要发送 TCP 数据（发送前）；可查看/修改
	HookTcpDataSend = "应用_OnTcpDataSend"
	// HookTaskStart 任务启动（QueueTaskInit 解析任务后）；可修改任务过滤相关字段
	HookTaskStart = "应用_OnTaskStart"
	// HookTaskFilterVulns 任务启动前批量过滤漏洞（返回需要剔除的 vulnIde）
	HookTaskFilterVulns = "应用_OnTaskFilterVulns"
	// HookTaskFilterFlows 任务启动前批量过滤流量包（按域名/URL 剔除）
	HookTaskFilterFlows = "应用_OnTaskFilterFlows"
	// HookMitmHttpRequest MITM 捕获到 HTTP 请求（可修改/替换）
	HookMitmHttpRequest = "应用_OnMitmHttpRequest"
	// HookMitmHttpResponse MITM 捕获到 HTTP 响应（可修改/替换）
	HookMitmHttpResponse = "应用_OnMitmHttpResponse"
	// HookMitmWsMessage MITM 捕获到 WebSocket 消息帧
	HookMitmWsMessage = "应用_OnMitmWsMessage"
	// HookMitmSseEvent MITM 捕获到 SSE 事件
	HookMitmSseEvent = "应用_OnMitmSseEvent"
	// HookPluginCommand 插件自定义指令（2026-10-22 新增，GUI 插件页主动发起）。
	//
	// 与数据面钩子不同，它由 **GUI 主动发起**：控制器把 {pluginId, command, payload} 转发给
	// 扫描节点，节点只调用 uuid 匹配的那个插件。command/payload 的业务语义完全由插件定义
	// （例如 sqlmap 插件的 stop / restart），平台只做透传；插件返回的 [RESP] 对象原样回传
	// 控制器并转发给发起 GUI（通道 PluginCommandResult）。
	HookPluginCommand = "应用_OnPluginCommand"
)

// ============================================================
// TCP 钩子数据模型
// ============================================================

// TcpDataRequest 转发给插件的 TCP 消息快照（不含连接句柄）
type TcpDataRequest struct {
	UUID     string `json:"uuid"`     // 本连接/本节点标识
	Command1 string `json:"command1"` // 一级指令（路由层）
	Command2 string `json:"command2"` // 二级指令（模块/动作）
	Command3 string `json:"command3"` // 三级指令（目标 UUID）
	Command4 string `json:"command4"` // 四级指令（来源 UUID）
	Source   string `json:"source"`   // 来源 0=GUI 1=控制器 2=扫描节点
	CommandA string `json:"commandA"` // 业务动作名（Data 内 CommandA）
	Data     string `json:"data"`     // 原始 Data 段（string([]byte)）
}

// TcpDataResponse 插件对 TCP 钩子的返回
type TcpDataResponse struct {
	Handled bool   `json:"handled"` // true=插件已消费，主程序跳过内置处理
	Error   string `json:"error"`   // 插件处理错误信息（仅记录日志）
	Data    string `json:"data"`    // 非空且与原数据不同 → 主程序用新数据重新解析后再分发
}

// ============================================================
// 任务钩子数据模型
// ============================================================

// TaskStartRequest 任务启动钩子请求（只传与过滤/路由相关的字段，避免超大配置体）
type TaskStartRequest struct {
	TaskIde    string `json:"taskIde"`    // 任务唯一标识
	TaskName   string `json:"taskName"`   // 任务名称
	ProxyMode  string `json:"proxyMode"`  // 代理模式 auto/direct/tunnel
	SourceUUID string `json:"sourceUUID"` // 任务来源（GUI）UUID
	TargetUUID string `json:"targetUUID"` // 任务下发目标 UUID

	// SecTestProxy 本任务「安全测试代理设置」地址（http/https/socks5://host:port，未配置为空）。
	//
	// 2026-10-15 新增（用户要求：sqlmap 检测若任务配了安全测试代理，必须经 sqlmapapi 的
	// options.proxy 走同一个上游代理，否则 burp/代理上看不到任何注入探测流量）。
	// **为什么放在本钩子而不是让插件调 app_task_env**：`conf.GConf.TaskRun[taskIde]` 是在
	// QueueTaskInit 里 **TaskStartHook 之后**才写入的（webTaskHttp.go），此钩子触发时
	// app_task_env 还取不到 SecTestProxyAddress（会静默拿到空串）；而这里宿主手上就有
	// 完整的 task 配置，直接带下去既无时序风险，也省一次 IPC 与 taskEnvInfo 的写盘副作用。
	SecTestProxy string `json:"secTestProxy"`

	SelectedVulnIds           []string `json:"selectedVulnIds"`           // 实际需要扫描的漏洞 POC 列表
	SelectedVulnIdsAdd        []string `json:"selectedVulnIdsAdd"`        // 模板之外额外添加的漏洞
	HttpSelectedScanUrlRowIde []string `json:"httpSelectedScanUrlRowIde"` // 选中扫描的 HTTP 数据包标识
	WsSelectedScanUrlRowIde   []string `json:"wsSelectedScanUrlRowIde"`   // 选中扫描的 WebSocket 数据包标识
	SSESelectedScanUrlRowIde  []string `json:"sseSelectedScanUrlRowIde"`  // 选中扫描的 SSE 数据包标识
	HostsContent              string   `json:"hostsContent"`              // hosts 映射内容
	ScanningRange             string   `json:"scanningRange"`             // 限定扫描范围
	SkipScanDomainIP          string   `json:"skipScanDomainIP"`          // 跳过扫描的域名或 IP
}

// TaskStartModify 插件对任务启动钩子可修改的字段（nil=不修改）
type TaskStartModify struct {
	SelectedVulnIds           []string `json:"selectedVulnIds,omitempty"`           // 替换漏洞列表
	SelectedVulnIdsAdd        []string `json:"selectedVulnIdsAdd,omitempty"`        // 替换附加漏洞列表
	HttpSelectedScanUrlRowIde []string `json:"httpSelectedScanUrlRowIde,omitempty"` // 替换 HTTP 数据包选择
	WsSelectedScanUrlRowIde   []string `json:"wsSelectedScanUrlRowIde,omitempty"`   // 替换 WS 数据包选择
	SSESelectedScanUrlRowIde  []string `json:"sseSelectedScanUrlRowIde,omitempty"`  // 替换 SSE 数据包选择
	HostsContent              string   `json:"hostsContent,omitempty"`              // 替换 hosts 内容
}

// TaskStartResponse 插件对任务启动钩子的返回
type TaskStartResponse struct {
	Handled bool            `json:"handled"` // true=插件已处理该任务启动
	Error   string          `json:"error"`
	Task    TaskStartModify `json:"task"` // 需要应用的任务修改
}

// TaskVulnBrief 任务漏洞摘要（过滤用）
type TaskVulnBrief struct {
	VulnIde string `json:"vulnIde"` // 漏洞唯一标识
	Name    string `json:"name"`    // 漏洞名称
	Level   string `json:"level"`   // 等级 4/3/2/1
	PocType string `json:"pocType"` // yaml / go / wasm
}

// TaskFilterVulnsRequest 漏洞过滤钩子请求
type TaskFilterVulnsRequest struct {
	TaskIde string          `json:"taskIde"`
	Vulns   []TaskVulnBrief `json:"vulns"` // 当前任务选中的全部漏洞摘要
}

// TaskFlowBrief 任务流量包摘要（过滤用；按域名/URL 过滤的核心数据）
type TaskFlowBrief struct {
	Ide    string `json:"ide"`    // 数据包唯一标识（IdeTraffic）
	Type   string `json:"type"`   // http / websocket / sse
	Method string `json:"method"` // 请求方法
	URL    string `json:"url"`    // 请求 URL
	Domain string `json:"domain"` // 域名
	TLS    string `json:"tls"`    // HTTP / HTTPS / WSS
}

// TaskFilterFlowsRequest 流量包过滤钩子请求
type TaskFilterFlowsRequest struct {
	TaskIde string          `json:"taskIde"`
	Flows   []TaskFlowBrief `json:"flows"` // 当前任务选中的全部流量包摘要
}

// TaskFilterResponse 过滤钩子统一返回（filterIds=需要剔除的标识）
type TaskFilterResponse struct {
	Handled   bool     `json:"handled"`
	Error     string   `json:"error"`
	FilterIds []string `json:"filterIds"`
}

// ============================================================
// MITM 钩子数据模型
// ============================================================

// MitmHttpRequest MITM 捕获的 HTTP 请求快照
type MitmHttpRequest struct {
	TaskIde  string              `json:"taskIde"`
	Method   string              `json:"method"`
	URL      string              `json:"url"`
	Proto    string              `json:"proto"`
	Host     string              `json:"host"`
	Headers  map[string][]string `json:"headers"`
	Body     string              `json:"body"`     // 已解压的请求体
	RemoteIP string              `json:"remoteIp"` // 远端服务器 IP
	TLS      string              `json:"tls"`      // HTTP / HTTPS
}

// MitmHttpModify 插件对 HTTP 请求/响应可修改的字段（omitempty：空字段不覆盖）
type MitmHttpModify struct {
	Method     string              `json:"method,omitempty"`
	URL        string              `json:"url,omitempty"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       string              `json:"body,omitempty"`
	StatusCode int                 `json:"statusCode,omitempty"` // 仅响应使用
}

// MitmHttpResponse MITM 捕获的 HTTP 响应快照
type MitmHttpResponse struct {
	TaskIde    string              `json:"taskIde"`
	URL        string              `json:"url"`
	Method     string              `json:"method"`
	StatusCode int                 `json:"statusCode"`
	Headers    map[string][]string `json:"headers"`
	Body       string              `json:"body"` // 已解压的响应体
	RemoteIP   string              `json:"remoteIp"`
	TLS        string              `json:"tls"`
}

// MitmWsMessage MITM 捕获的 WebSocket 消息帧
type MitmWsMessage struct {
	TaskIde    string `json:"taskIde"`
	URL        string `json:"url"`
	Domain     string `json:"domain"`
	FromClient bool   `json:"fromClient"` // true=客户端→服务器 false=服务器→客户端
	StatusType int    `json:"statusType"` // 1=发送 2=接收
	Content    string `json:"content"`    // 消息内容
}

// MitmWsModify 插件对 WebSocket 消息可修改的字段
type MitmWsModify struct {
	Content string `json:"content,omitempty"`
}

// MitmSseEvent MITM 捕获的 SSE 事件
type MitmSseEvent struct {
	TaskIde string `json:"taskIde"`
	URL     string `json:"url"`
	Event   string `json:"event"` // event: 字段（默认 message）
	ID      string `json:"id"`    // id: 字段
	Data    string `json:"data"`  // data: 字段
	Retry   int    `json:"retry"` // retry: 字段（毫秒）
}

// MitmSseModify 插件对 SSE 事件可修改的字段
type MitmSseModify struct {
	Data string `json:"data,omitempty"`
}

// ============================================================
// 管理器钩子调用入口（供 scanFun 业务代码调用）
// ============================================================

// TcpDataReceivedHook 收到 TCP 数据钩子：解析后、内置分发前调用。
// 返回 (consumed 是否被插件消费, newData 插件修改后的 Data, changed 数据是否被修改)。
func (m *PluginManager) TcpDataReceivedHook(tcpData conf.TcpDataType) (consumed bool, newData []byte, changed bool) {
	// 重注入的消息（插件内 app_tcp_received_data 触发）不再回调插件钩子，
	// 防止插件在自身执行期间再次进入本插件造成死锁/死循环
	if m.reinjectDepth.Load() > 0 {
		return false, nil, false
	}
	if !m.enabled || !m.HasAnyCapability(HookTcpDataReceived) {
		return false, nil, false
	}
	req := TcpDataRequest{
		UUID:     tcpData.UUID,
		Command1: tcpData.Command1Str,
		Command2: tcpData.Command2Str,
		Command3: tcpData.Command3Str,
		Command4: tcpData.Command4Str,
		Source:   tcpData.Source,
		CommandA: tcpData.JsonCommandAndData.CommandA,
		Data:     string(tcpData.Data),
	}
	// 依次调用所有实现了该钩子的插件；后一个插件看到前一个插件修改后的数据
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTcpDataReceived) {
			continue
		}
		reqJSON, _ := json.Marshal(req)
		out, err := m.invoke(p, HookTcpDataReceived, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookTcpDataReceived, err)
			continue
		}
		var resp TcpDataResponse
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil {
			if resp.Handled {
				consumed = true
			}
			if resp.Data != "" && resp.Data != req.Data {
				req.Data = resp.Data
				changed = true
			}
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	if !changed {
		return consumed, nil, false
	}
	return consumed, []byte(req.Data), true
}

// TcpDataSendHook 发送 TCP 数据钩子：发送前调用，返回插件修改后的数据（未修改则原样返回）。
func (m *PluginManager) TcpDataSendHook(command1Str, command2Str, command3Str, command4Str string, dataByte []byte) []byte {
	if !m.enabled || !m.HasAnyCapability(HookTcpDataSend) {
		return dataByte
	}
	// 防重入：插件在发送钩子内调用 app_send_tcp 时会再次进入本函数，直接跳过
	if m.sendHookOn.Swap(true) {
		return dataByte
	}
	defer m.sendHookOn.Store(false)
	req := TcpDataRequest{
		UUID:     conf.GConf.UUID,
		Command1: command1Str,
		Command2: command2Str,
		Command3: command3Str,
		Command4: command4Str,
		Data:     string(dataByte),
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTcpDataSend) {
			continue
		}
		reqJSON, _ := json.Marshal(req)
		out, err := m.invoke(p, HookTcpDataSend, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookTcpDataSend, err)
			continue
		}
		var resp TcpDataResponse
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil && resp.Data != "" && resp.Data != req.Data {
			req.Data = resp.Data // 后一个插件看到前一个插件的修改
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	if req.Data == string(dataByte) {
		return dataByte
	}
	return []byte(req.Data)
}

// TaskStartHook 任务启动钩子：QueueTaskInit 解析任务后调用，可修改任务过滤相关字段。
func (m *PluginManager) TaskStartHook(task *conf.NewWebScanTaskConfig) {
	if task == nil || !m.enabled || !m.HasAnyCapability(HookTaskStart) {
		return
	}
	req := TaskStartRequest{
		TaskIde:                   task.TaskIde,
		TaskName:                  task.TaskName,
		ProxyMode:                 task.ProxyMode,
		SourceUUID:                task.SourceUUID,
		TargetUUID:                task.TargetUUID,
		SecTestProxy:              strings.TrimSpace(task.SecTestProxyAddress),
		SelectedVulnIds:           task.SelectedVulnIds,
		SelectedVulnIdsAdd:        task.SelectedVulnIdsAdd,
		HttpSelectedScanUrlRowIde: task.HttpSelectedScanUrlRowIde,
		WsSelectedScanUrlRowIde:   task.WsSelectedScanUrlRowIde,
		SSESelectedScanUrlRowIde:  task.SSESelectedScanUrlRowIde,
		HostsContent:              task.HostsContent,
		ScanningRange:             task.ScanningRange,
		SkipScanDomainIP:          task.SkipScanDomainIP,
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTaskStart) {
			continue
		}
		reqJSON, _ := json.Marshal(req)
		out, err := m.invoke(p, HookTaskStart, reqJSON)
		if err != nil {
			pluginTaskLogf(task.TaskIde, "插件[%s] %s 执行失败: %v", p.UUID, HookTaskStart, err)
			continue
		}
		var resp TaskStartResponse
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil {
			applyTaskModify(task, resp.Task)
		}
		pluginTaskLogs(task.TaskIde, p.UUID, out.logs)
	}
}

// TaskFilterVulnsHook 任务启动前漏洞过滤钩子：返回需要剔除的 vulnIde 集合。
func (m *PluginManager) TaskFilterVulnsHook(taskIde string, vulns []TaskVulnBrief) map[string]bool {
	filter := map[string]bool{}
	if !m.enabled || !m.HasAnyCapability(HookTaskFilterVulns) || len(vulns) == 0 {
		return filter
	}
	req := TaskFilterVulnsRequest{TaskIde: taskIde, Vulns: vulns}
	m.runFilterHooks(HookTaskFilterVulns, req, filter)
	return filter
}

// TaskFilterFlowsHook 任务启动前流量包过滤钩子：返回需要剔除的流量包标识集合（可过滤域名/URL）。
func (m *PluginManager) TaskFilterFlowsHook(taskIde string, flows []TaskFlowBrief) map[string]bool {
	filter := map[string]bool{}
	if !m.enabled || !m.HasAnyCapability(HookTaskFilterFlows) || len(flows) == 0 {
		return filter
	}
	req := TaskFilterFlowsRequest{TaskIde: taskIde, Flows: flows}
	m.runFilterHooks(HookTaskFilterFlows, req, filter)
	return filter
}

// MitmHttpRequestHook MITM HTTP 请求钩子：返回所有插件的合并修改（后写覆盖先写）。
func (m *PluginManager) MitmHttpRequestHook(req *MitmHttpRequest) *MitmHttpModify {
	modify := &MitmHttpModify{}
	if req == nil || !m.enabled || !m.HasAnyCapability(HookMitmHttpRequest) {
		return modify
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookMitmHttpRequest) {
			continue
		}
		// 前一个插件修改后的请求继续传给下一个插件
		applyHttpModify(req, modify)
		reqJSON, _ := json.Marshal(req)
		out, err := m.invoke(p, HookMitmHttpRequest, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookMitmHttpRequest, err)
			continue
		}
		var resp struct {
			Handled bool           `json:"handled"`
			Error   string         `json:"error"`
			Request MitmHttpModify `json:"request"`
		}
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil {
			modify = mergeHttpModify(*modify, resp.Request)
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	applyHttpModify(req, modify)
	return modify
}

// MitmHttpResponseHook MITM HTTP 响应钩子：返回所有插件的合并修改。
func (m *PluginManager) MitmHttpResponseHook(resp *MitmHttpResponse) *MitmHttpModify {
	modify := &MitmHttpModify{}
	if resp == nil || !m.enabled || !m.HasAnyCapability(HookMitmHttpResponse) {
		return modify
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookMitmHttpResponse) {
			continue
		}
		applyRespModify(resp, modify)
		reqJSON, _ := json.Marshal(resp)
		out, err := m.invoke(p, HookMitmHttpResponse, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookMitmHttpResponse, err)
			continue
		}
		var r struct {
			Handled  bool           `json:"handled"`
			Error    string         `json:"error"`
			Response MitmHttpModify `json:"response"`
		}
		if jsonUnmarshalBytes(out.respJSON, &r) == nil {
			modify = mergeHttpModify(*modify, r.Response)
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	applyRespModify(resp, modify)
	return modify
}

// MitmWsMessageHook MITM WebSocket 消息钩子：返回合并修改（替换消息内容）。
func (m *PluginManager) MitmWsMessageHook(msg *MitmWsMessage) *MitmWsModify {
	modify := &MitmWsModify{}
	if msg == nil || !m.enabled || !m.HasAnyCapability(HookMitmWsMessage) {
		return modify
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookMitmWsMessage) {
			continue
		}
		if modify.Content != "" {
			msg.Content = modify.Content // 后一个插件看到前一个插件的修改
		}
		reqJSON, _ := json.Marshal(msg)
		out, err := m.invoke(p, HookMitmWsMessage, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookMitmWsMessage, err)
			continue
		}
		var resp struct {
			Handled bool         `json:"handled"`
			Error   string       `json:"error"`
			Message MitmWsModify `json:"message"`
		}
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil && resp.Message.Content != "" {
			modify.Content = resp.Message.Content
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	return modify
}

// MitmSseEventHook MITM SSE 事件钩子：返回合并修改（替换事件数据）。
func (m *PluginManager) MitmSseEventHook(evt *MitmSseEvent) *MitmSseModify {
	modify := &MitmSseModify{}
	if evt == nil || !m.enabled || !m.HasAnyCapability(HookMitmSseEvent) {
		return modify
	}
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookMitmSseEvent) {
			continue
		}
		if modify.Data != "" {
			evt.Data = modify.Data
		}
		reqJSON, _ := json.Marshal(evt)
		out, err := m.invoke(p, HookMitmSseEvent, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, HookMitmSseEvent, err)
			continue
		}
		var resp struct {
			Handled bool          `json:"handled"`
			Error   string        `json:"error"`
			Event   MitmSseModify `json:"event"`
		}
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil && resp.Event.Data != "" {
			modify.Data = resp.Event.Data
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
	return modify
}

// runFilterHooks 通用过滤钩子执行（合并所有插件的 filterIds 为集合）
func (m *PluginManager) runFilterHooks(exportName string, req any, filter map[string]bool) {
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, exportName) {
			continue
		}
		reqJSON, _ := json.Marshal(req)
		out, err := m.invoke(p, exportName, reqJSON)
		if err != nil {
			pluginLogf("插件[%s] %s 执行失败: %v", p.UUID, exportName, err)
			continue
		}
		var resp TaskFilterResponse
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil {
			for _, id := range resp.FilterIds {
				if id != "" {
					filter[id] = true
				}
			}
		}
		pluginLogf("插件[%s] 日志: %v", p.UUID, out.logs)
	}
}

// applyTaskModify 把插件返回的任务修改应用到任务配置（nil 字段不覆盖）
func applyTaskModify(task *conf.NewWebScanTaskConfig, mod TaskStartModify) {
	if mod.SelectedVulnIds != nil {
		task.SelectedVulnIds = mod.SelectedVulnIds
	}
	if mod.SelectedVulnIdsAdd != nil {
		task.SelectedVulnIdsAdd = mod.SelectedVulnIdsAdd
	}
	if mod.HttpSelectedScanUrlRowIde != nil {
		task.HttpSelectedScanUrlRowIde = mod.HttpSelectedScanUrlRowIde
	}
	if mod.WsSelectedScanUrlRowIde != nil {
		task.WsSelectedScanUrlRowIde = mod.WsSelectedScanUrlRowIde
	}
	if mod.SSESelectedScanUrlRowIde != nil {
		task.SSESelectedScanUrlRowIde = mod.SSESelectedScanUrlRowIde
	}
	if mod.HostsContent != "" {
		task.HostsContent = mod.HostsContent
	}
}

// applyHttpModify 把修改应用到请求快照（供下一个插件使用）
func applyHttpModify(req *MitmHttpRequest, mod *MitmHttpModify) {
	if mod == nil {
		return
	}
	if mod.Method != "" {
		req.Method = mod.Method
	}
	if mod.URL != "" {
		req.URL = mod.URL
	}
	if len(mod.Headers) > 0 {
		req.Headers = mod.Headers
	}
	if mod.Body != "" {
		req.Body = mod.Body
	}
}

// applyRespModify 把修改应用到响应快照（供下一个插件使用）
func applyRespModify(resp *MitmHttpResponse, mod *MitmHttpModify) {
	if mod == nil {
		return
	}
	if mod.StatusCode > 0 {
		resp.StatusCode = mod.StatusCode
	}
	if len(mod.Headers) > 0 {
		resp.Headers = mod.Headers
	}
	if mod.Body != "" {
		resp.Body = mod.Body
	}
}

// mergeHttpModify 合并两个修改（后写覆盖先写，omitempty 字段不覆盖）
func mergeHttpModify(a, b MitmHttpModify) *MitmHttpModify {
	out := &MitmHttpModify{}
	*out = a
	if b.Method != "" {
		out.Method = b.Method
	}
	if b.URL != "" {
		out.URL = b.URL
	}
	if len(b.Headers) > 0 {
		out.Headers = b.Headers
	}
	if b.Body != "" {
		out.Body = b.Body
	}
	if b.StatusCode > 0 {
		out.StatusCode = b.StatusCode
	}
	return out
}

// ============================================================
// 任务流量包 / 任务结束钩子（2026-09-26 插件化改造新增）
//
// 由来：sqlmap 类「工具型检测插件」需要拿到扫描器的每个原始数据包并在
// 任务收口前排空自启服务的队列。此前这套逻辑硬编码在 sqlmapApp 内置引擎，
// 第三方开发者无法实现同类插件。现公开两个钩子：
//
//   应用_OnTaskPacket  任务扫描的每个原始数据包（精简请求侧字段）；
//   应用_OnTaskEnd     任务收口：drain 阶段循环调用直到插件报 done 或超时，
//                      close 阶段一次性调用做最终清理（关进程等）。
// ============================================================

// HookTaskPacket 任务扫描的每个原始数据包（通知型；插件自决定消费方式）
const HookTaskPacket = "应用_OnTaskPacket"

// HookTaskEnd 任务收口（drain 循环 + close 清理）
const HookTaskEnd = "应用_OnTaskEnd"

// HookTaskThrottle 任务自适应并发/挂起状态变化（2026-10-20；通知型）。
//
// 工具型插件（如 sqlmap）据此同步降低自己的提交并发、暂停/恢复提交：
// 任务因目标连续失败或响应持续变慢而降并发/挂起时，插件不应继续按原并发轰目标。
const HookTaskThrottle = "应用_OnTaskThrottle"

// TaskThrottleRequest 应用_OnTaskThrottle 请求。
//
// Concurrency：节点当前有效并发（Paused/Suspended 时为 0 或挂起前的低值）；
// Paused：降并发后的 60 秒冷却期；Suspended：任务已挂起（每 5 分钟探测目标）。
type TaskThrottleRequest struct {
	TaskIde     string `json:"taskIde"`
	Concurrency int    `json:"concurrency"`
	Paused      bool   `json:"paused"`
	Suspended   bool   `json:"suspended"`
	Reason      string `json:"reason"`
}

// TaskPacketFlow 任务流量包钩子的请求侧精简字段
// （完整 HttpCapturedFlow 太大且响应侧与注入检测无关，只传必要字段；
// []byte 以 base64 随 JSON 编码，插件端自行解码）
type TaskPacketFlow struct {
	Method     string `json:"method"`
	URL        string `json:"url"`
	Domain     string `json:"domain"`
	ReqHeaders string `json:"reqHeaders"` // 原始请求头文本
	ReqBody    string `json:"reqBody"`    // 请求体文本
}

// TaskPacketRequest 应用_OnTaskPacket 请求
type TaskPacketRequest struct {
	TaskIde string         `json:"taskIde"`
	Flow    TaskPacketFlow `json:"flow"`
}

// TaskEndRequest 应用_OnTaskEnd 请求
type TaskEndRequest struct {
	TaskIde   string `json:"taskIde"`
	Cancelled bool   `json:"cancelled"` // 用户停止/取消（收口窗口应缩短）
	Phase     string `json:"phase"`     // drain=收割一轮（可能仍有剩余）/ close=最终清理
}

// TaskEndResponse 应用_OnTaskEnd 响应
type TaskEndResponse struct {
	Handled bool `json:"handled"`
	Done    bool `json:"done"` // drain 阶段：true=已无剩余待收割任务
}

// TaskPacketHook 任务流量包钩子：扫描分发循环里每个原始数据包调用一次。
// 插件内部应快进快出（提交给本地服务/记账），重活交给 OnTaskEnd 排空。
func (m *PluginManager) TaskPacketHook(taskIde string, method, url, domain, reqHeaders, reqBody string) {
	if !m.enabled || !m.HasAnyCapability(HookTaskPacket) {
		return
	}
	req := TaskPacketRequest{
		TaskIde: taskIde,
		Flow: TaskPacketFlow{
			Method:     method,
			URL:        url,
			Domain:     domain,
			ReqHeaders: reqHeaders,
			ReqBody:    reqBody,
		},
	}
	reqJSON, _ := json.Marshal(req)
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTaskPacket) {
			continue
		}
		out, err := m.invoke(p, HookTaskPacket, reqJSON)
		if err != nil {
			pluginTaskLogf(taskIde, "插件[%s] %s 执行失败: %v", p.UUID, HookTaskPacket, err)
			continue
		}
		// 通知型钩子：日志已随 invoke 采集，无需解析响应
		pluginTaskLogs(taskIde, p.UUID, out.logs)
	}
}

// TaskThrottleHook 任务自适应并发/挂起状态变化钩子（2026-10-20）。
//
// 节点侧任务健康监测器在每次"降并发 / 挂起 / 恢复"后调用一次。
// 未实现该钩子的插件零开销跳过；实现方（如 sqlmap）应把自己的提交并发调到不高于 Concurrency，
// 并在 Paused/Suspended 期间停止提交新任务。
func (m *PluginManager) TaskThrottleHook(taskIde string, concurrency int, paused, suspended bool, reason string) {
	if !m.enabled || !m.HasAnyCapability(HookTaskThrottle) {
		return
	}
	reqJSON, _ := json.Marshal(TaskThrottleRequest{
		TaskIde:     taskIde,
		Concurrency: concurrency,
		Paused:      paused,
		Suspended:   suspended,
		Reason:      reason,
	})
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTaskThrottle) {
			continue
		}
		out, err := m.invoke(p, HookTaskThrottle, reqJSON)
		if err != nil {
			pluginTaskLogf(taskIde, "插件[%s] %s 执行失败: %v", p.UUID, HookTaskThrottle, err)
			continue
		}
		pluginTaskLogs(taskIde, p.UUID, out.logs)
	}
}

// TaskEndHook 任务收口钩子：
//
//	drain 阶段循环调用（每轮间隔 2s），直到插件报 done 或超过 drainLimit；
//	插件单轮内可用 app_set_timeout 放大执行窗口（宿主硬上限 5 分钟）；
//	最后发一次 close 阶段让插件做最终清理（关进程等）。
func (m *PluginManager) TaskEndHook(taskIde string, cancelled bool, drainLimit time.Duration) {
	if !m.enabled || !m.HasAnyCapability(HookTaskEnd) {
		return
	}
	deadline := time.Now().Add(drainLimit)
	for {
		if m.taskEndOnce(taskIde, cancelled, "drain") {
			break
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(2 * time.Second)
	}
	_ = m.taskEndOnce(taskIde, cancelled, "close")
}

// taskEndOnce 对全部实现了 OnTaskEnd 的插件执行一轮；返回 true=所有插件都报 done
func (m *PluginManager) taskEndOnce(taskIde string, cancelled bool, phase string) bool {
	reqJSON, _ := json.Marshal(TaskEndRequest{TaskIde: taskIde, Cancelled: cancelled, Phase: phase})
	allDone := true
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookTaskEnd) {
			continue
		}
		out, err := m.invoke(p, HookTaskEnd, reqJSON)
		if err != nil {
			pluginTaskLogf(taskIde, "插件[%s] %s 执行失败: %v", p.UUID, HookTaskEnd, err)
			continue
		}
		var resp TaskEndResponse
		if jsonUnmarshalBytes(out.respJSON, &resp) == nil && !resp.Done {
			allDone = false
		}
		pluginTaskLogs(taskIde, p.UUID, out.logs)
	}
	return allDone
}

// ============================================================
// 插件自定义指令（应用_OnPluginCommand，2026-10-22 新增）
// ============================================================

// PluginCommandRequest 插件指令请求（GUI 插件页发起，控制器转发到节点）。
//
// 平台只定义"指令名 + 任意 JSON 载荷"这一层；command 的取值与 payload 的结构
// 由插件自己约定（例如 sqlmap 插件用 stop/restart，另一个插件可以用 reload-config）。
type PluginCommandRequest struct {
	Command string          `json:"command"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// PluginCommandHook 调用指定插件的自定义指令钩子（uuid 精确匹配，只调用一个插件）。
//
// 返回：
//   - (resp, nil)  插件执行完成（resp 为插件 [RESP] 的完整 JSON 对象，平台不解释字段）；
//   - (nil, nil)   插件当前正忙（正在执行其它钩子）或没有返回结果，调用方可稍后重试；
//   - (nil, err)   插件未加载/未实现指令钩子/执行失败。
//
// 设计说明：插件指令是**低频主动操作**，不与数据面钩子广播；GUI 明确知道要操作哪个插件，
// 因此按 pluginId 精确路由，避免"点一次操作把所有插件都执行一遍"。
func (m *PluginManager) PluginCommandHook(pluginUUID, command string, payload json.RawMessage) (map[string]any, error) {
	pluginUUID = strings.TrimSpace(pluginUUID)
	command = strings.TrimSpace(command)
	if pluginUUID == "" {
		return nil, fmt.Errorf("pluginId 不能为空")
	}
	if command == "" {
		return nil, fmt.Errorf("command 不能为空")
	}
	m.mu.RLock()
	p := m.plugins[pluginUUID]
	m.mu.RUnlock()
	if p == nil {
		return nil, fmt.Errorf("插件未加载或不存在: %s", pluginUUID)
	}
	if !m.pluginHasCapability(p, HookPluginCommand) {
		return nil, fmt.Errorf("插件 %s 未实现指令钩子 %s（版本过旧或该插件不支持被指令调用）", pluginUUID, HookPluginCommand)
	}
	reqJSON, err := json.Marshal(PluginCommandRequest{Command: command, Payload: payload})
	if err != nil {
		return nil, fmt.Errorf("序列化插件指令失败: %w", err)
	}
	out, err := m.invoke(p, HookPluginCommand, reqJSON)
	if err != nil {
		return nil, err
	}
	for _, line := range out.logs {
		pluginLogf("插件[%s] %s", p.UUID, line)
	}
	if len(out.respJSON) == 0 {
		if strings.TrimSpace(out.errText) != "" {
			return nil, fmt.Errorf("%s", out.errText)
		}
		// 插件正在执行其它钩子（invoke 的防重入直接跳过）或未输出 [RESP]：
		// 不当作硬失败，交由调用方短暂重试。
		return nil, nil
	}
	var resp map[string]any
	if err := json.Unmarshal(out.respJSON, &resp); err != nil {
		return nil, fmt.Errorf("解析插件指令结果失败: %w", err)
	}
	if len(resp) == 0 {
		return nil, fmt.Errorf("插件 %s 返回了空的指令结果", pluginUUID)
	}
	return resp, nil
}
