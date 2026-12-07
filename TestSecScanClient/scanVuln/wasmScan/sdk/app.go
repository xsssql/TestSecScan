//go:build wasm

// app —— 应用插件开发 SDK（Go 版本）
//
// 应用插件是**常驻业务插件**：它不扫描单个流量包，而是通过「应用_」前缀的
// 导出函数钩住扫描节点的关键业务点，例如：
//   - 应用_OnTcpDataReceived  收到 TCP 数据（可查看/修改/消费）
//   - 应用_OnTcpDataSend      将要发送 TCP 数据（可查看/修改）
//   - 应用_OnTaskStart        任务启动（可修改过滤字段）
//   - 应用_OnTaskFilterVulns  任务启动前过滤漏洞
//   - 应用_OnTaskFilterFlows  任务启动前过滤流量包（按域名/URL 剔除网站）
//   - 应用_OnMitmHttpRequest  MITM HTTP 请求（可修改/替换）
//   - 应用_OnMitmHttpResponse MITM HTTP 响应（可修改/替换）
//   - 应用_OnMitmWsMessage    MITM WebSocket 消息
//   - 应用_OnMitmSseEvent     MITM SSE 事件
//
// 重要：宿主只调用**你实际导出了**的钩子函数；没有导出的钩子不会被调用，
// 不会产生任何资源/时间开销。因此你只需要实现插件需要的钩子。
//
// 数据通道：宿主把请求 JSON 写入 stdin → 调用「应用_xxx」导出函数 →
// 插件把结果写到 stdout（[LOG]/[RESP] 行协议）。
//
// 构建（wasip1 库模式，宿主需要 _initialize + 导出函数直调）：
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o scan.wasm .
//
// 目录放置：编译产物放到 scan-poc/plugin/<uuid>/build/scan.wasm（由控制器下发）。
package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unsafe"
)

// ============================================================
// 钩子导出名常量（注释参考；导出函数由插件自己声明）
// ============================================================

const (
	HookTcpDataReceived  = "应用_OnTcpDataReceived"  // 收到 TCP 数据
	HookTcpDataSend      = "应用_OnTcpDataSend"      // 发送 TCP 数据
	HookTaskStart        = "应用_OnTaskStart"        // 任务启动
	HookTaskFilterVulns  = "应用_OnTaskFilterVulns"  // 任务启动前过滤漏洞
	HookTaskFilterFlows  = "应用_OnTaskFilterFlows"  // 任务启动前过滤流量包
	HookMitmHttpRequest  = "应用_OnMitmHttpRequest"  // MITM HTTP 请求
	HookMitmHttpResponse = "应用_OnMitmHttpResponse" // MITM HTTP 响应
	HookMitmWsMessage    = "应用_OnMitmWsMessage"    // MITM WebSocket 消息
	HookMitmSseEvent     = "应用_OnMitmSseEvent"     // MITM SSE 事件

	// 新增能力点（[INIT] capabilities 声明）
	CapToolsExec = "tools.exec" // 调用外部工具（app.ExecTool，需 GUI 授权）
	CapFSRead    = "fs.read"    // 读取插件目录内文件（app.ReadFile）
	CapFSWrite   = "fs.write"   // 写入插件目录内文件（app.WriteFile）
)

// ToolDecl 插件声明的外部工具（宿主按 name 在插件目录 tools/<name>/ 下定位）
type ToolDecl struct {
	Name    string `json:"name"`    // 工具名
	Runtime string `json:"runtime"` // python / java / ""（决定 PATH 前缀）
}

// ============================================================
// 请求/响应数据模型（与宿主 hooks.go 完全一致）
// ============================================================

// TcpDataRequest 收到/发送 TCP 数据的请求
type TcpDataRequest struct {
	UUID     string `json:"uuid"`
	Command1 string `json:"command1"`
	Command2 string `json:"command2"`
	Command3 string `json:"command3"`
	Command4 string `json:"command4"`
	Source   string `json:"source"`
	CommandA string `json:"commandA"`
	Data     string `json:"data"`
}

// TcpDataResponse TCP 钩子返回
type TcpDataResponse struct {
	Handled bool   `json:"handled"` // true=插件已消费，主程序跳过内置处理
	Error   string `json:"error"`
	Data    string `json:"data"` // 非空且与原数据不同 → 主程序用新数据重新解析后再分发
}

// TaskStartRequest 任务启动钩子请求（只传与过滤/路由相关的字段）
type TaskStartRequest struct {
	TaskIde    string `json:"taskIde"`
	TaskName   string `json:"taskName"`
	ProxyMode  string `json:"proxyMode"`
	SourceUUID string `json:"sourceUUID"`
	TargetUUID string `json:"targetUUID"`

	SelectedVulnIds           []string `json:"selectedVulnIds"`
	SelectedVulnIdsAdd        []string `json:"selectedVulnIdsAdd"`
	HttpSelectedScanUrlRowIde []string `json:"httpSelectedScanUrlRowIde"`
	WsSelectedScanUrlRowIde   []string `json:"wsSelectedScanUrlRowIde"`
	SSESelectedScanUrlRowIde  []string `json:"sseSelectedScanUrlRowIde"`
	HostsContent              string   `json:"hostsContent"`
	ScanningRange             string   `json:"scanningRange"`
	SkipScanDomainIP          string   `json:"skipScanDomainIP"`
}

// TaskStartModify 插件可修改的任务字段（nil/空 = 不修改）
type TaskStartModify struct {
	SelectedVulnIds           []string `json:"selectedVulnIds,omitempty"`
	SelectedVulnIdsAdd        []string `json:"selectedVulnIdsAdd,omitempty"`
	HttpSelectedScanUrlRowIde []string `json:"httpSelectedScanUrlRowIde,omitempty"`
	WsSelectedScanUrlRowIde   []string `json:"wsSelectedScanUrlRowIde,omitempty"`
	SSESelectedScanUrlRowIde  []string `json:"sseSelectedScanUrlRowIde,omitempty"`
	HostsContent              string   `json:"hostsContent,omitempty"`
}

// TaskStartResponse 任务启动钩子返回
type TaskStartResponse struct {
	Handled bool            `json:"handled"`
	Error   string          `json:"error"`
	Task    TaskStartModify `json:"task"`
}

// TaskVulnBrief 漏洞摘要（过滤用）
type TaskVulnBrief struct {
	VulnIde string `json:"vulnIde"`
	Name    string `json:"name"`
	Level   string `json:"level"`
	PocType string `json:"pocType"`
}

// TaskFlowBrief 流量包摘要（过滤用，可按域名/URL 剔除）
type TaskFlowBrief struct {
	Ide    string `json:"ide"`
	Type   string `json:"type"` // http / websocket / sse
	Method string `json:"method"`
	URL    string `json:"url"`
	Domain string `json:"domain"`
	TLS    string `json:"tls"`
}

// TaskFilterResponse 过滤钩子统一返回
type TaskFilterResponse struct {
	Handled   bool     `json:"handled"`
	Error     string   `json:"error"`
	FilterIds []string `json:"filterIds"` // 需要剔除的标识
}

// MitmHttpRequest MITM HTTP 请求快照
type MitmHttpRequest struct {
	TaskIde  string              `json:"taskIde"`
	Method   string              `json:"method"`
	URL      string              `json:"url"`
	Proto    string              `json:"proto"`
	Host     string              `json:"host"`
	Headers  map[string][]string `json:"headers"`
	Body     string              `json:"body"`
	RemoteIP string              `json:"remoteIp"`
	TLS      string              `json:"tls"`
}

// MitmHttpModify MITM HTTP 可修改字段
type MitmHttpModify struct {
	Method     string              `json:"method,omitempty"`
	URL        string              `json:"url,omitempty"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       string              `json:"body,omitempty"`
	StatusCode int                 `json:"statusCode,omitempty"`
}

// MitmHttpResponse MITM HTTP 响应快照
type MitmHttpResponse struct {
	TaskIde    string              `json:"taskIde"`
	URL        string              `json:"url"`
	Method     string              `json:"method"`
	StatusCode int                 `json:"statusCode"`
	Headers    map[string][]string `json:"headers"`
	Body       string              `json:"body"`
	RemoteIP   string              `json:"remoteIp"`
	TLS        string              `json:"tls"`
}

// MitmWsMessage MITM WebSocket 消息
type MitmWsMessage struct {
	TaskIde    string `json:"taskIde"`
	URL        string `json:"url"`
	Domain     string `json:"domain"`
	FromClient bool   `json:"fromClient"`
	StatusType int    `json:"statusType"`
	Content    string `json:"content"`
}

// MitmWsModify WebSocket 消息可修改字段
type MitmWsModify struct {
	Content string `json:"content,omitempty"`
}

// MitmSseEvent MITM SSE 事件
type MitmSseEvent struct {
	TaskIde string `json:"taskIde"`
	URL     string `json:"url"`
	Event   string `json:"event"`
	ID      string `json:"id"`
	Data    string `json:"data"`
	Retry   int    `json:"retry"`
}

// MitmSseModify SSE 事件可修改字段
type MitmSseModify struct {
	Data string `json:"data,omitempty"`
}

// NodeInfo 当前扫描节点信息
type NodeInfo struct {
	UUID     string `json:"uuid"`
	NodeName string `json:"nodeName"`
	Language string `json:"language"`
	AppID    string `json:"appId"`
}

// ============================================================
// 宿主主机函数（env 命名空间，由扫描节点实现）
// ============================================================

//go:wasmimport env app_log
func hostLog(msg string)

//go:wasmimport env app_send_tcp
func hostSendTcp(cmd1, cmd2, cmd3, cmd4, data string)

//go:wasmimport env app_send_tcp_json
func hostSendTcpJson(cmd1, cmd2, cmd3, cmd4, commandA, data string)

//go:wasmimport env app_tcp_received_data
func hostTcpReceivedData(tcpDataJSON string)

//go:wasmimport env app_call
func hostCall(funcID uint32, args string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_t
func hostT(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_config
func hostConfig(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_node_info
func hostNodeInfo(out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_set_timeout
func hostSetTimeout(ms uint32)

//go:wasmimport env app_exec_tool
func hostExecTool(tool, runtime, argsJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_read_file
func hostReadFile(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_write_file
func hostWriteFile(path string, data unsafe.Pointer, dataLen uint32, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_register_fs_entry
func hostRegisterFsEntry(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

// ============================================================
// 请求/响应辅助
// ============================================================

// ============================================================
// [INIT] 能力声明（与控制器 wasmPlugin 完全一致的机制）
//
// 插件用 Capability/Capabilities 声明自己实现的能力点，然后在任意钩子函数
// 开头调用一次 Declare() 输出 [INIT] 行；宿主每次钩子执行后解析并刷新。
// 注意：扫描节点的钩子必须**实际导出**对应函数才能被调用（宿主以导出为准，
// 声明只作为与控制器一致的元数据/一致性通道）。
// ============================================================

var (
	capabilities []string
	toolDecls    []ToolDecl
)

// Capability 声明插件实现的能力点（钩子能力名，如 app.HookTcpDataReceived）。
func Capability(name string) {
	if name == "" {
		return
	}
	for _, c := range capabilities {
		if c == name {
			return
		}
	}
	capabilities = append(capabilities, name)
}

// Capabilities 批量声明多个能力点
func Capabilities(names ...string) {
	for _, n := range names {
		Capability(n)
	}
}

// DeclareTool 声明插件要调用的外部工具（工具必须放在插件目录 tools/<name>/ 下）。
// runtime：python / java / ""（空=原生可执行文件）。
func DeclareTool(name, runtime string) {
	if name == "" {
		return
	}
	for _, t := range toolDecls {
		if t.Name == name {
			return
		}
	}
	toolDecls = append(toolDecls, ToolDecl{Name: name, Runtime: runtime})
}

// DeclareTools 批量声明工具，格式 "name=runtime"（如 "sqlmap=python"、"xray=java"、"nuclei"）
func DeclareTools(pairs ...string) {
	for _, p := range pairs {
		name, runtime := p, ""
		if i := indexByte(p, '='); i >= 0 {
			name, runtime = p[:i], p[i+1:]
		}
		DeclareTool(name, runtime)
	}
}

// Declare 输出 [INIT] 能力声明行（在任意钩子函数开头调用一次即可，宿主每次执行后刷新）。
func Declare() {
	initData, _ := json.Marshal(map[string]any{
		"capabilities": capabilities,
		"tools":        toolDecls,
	})
	os.Stdout.WriteString("[INIT] " + string(initData) + "\n")
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// LoadRequest 从 stdin 读取宿主注入的请求 JSON 并解析到 v（每个钩子执行时调用一次）
func LoadRequest(v any) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// WriteResp 把响应 JSON 以 [RESP] 行协议写到 stdout（宿主解析）
func WriteResp(v any) {
	b, _ := json.Marshal(v)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

// WriteHandled 声明插件已消费本次事件（主程序跳过内置处理）
func WriteHandled() { WriteResp(map[string]any{"handled": true}) }

// WriteError 返回错误信息（仅记录日志，不影响主程序流程）
func WriteError(err error) { WriteResp(map[string]any{"error": err.Error()}) }

// ============================================================
// 宿主 API 封装
// ============================================================

// Log 输出调试日志（宿主收集，随任务/GUI 调试可见）
func Log(msg string) { hostLog(msg) }

// Logf 格式化日志
func Logf(format string, args ...any) { Log(fmt.Sprintf(format, args...)) }

// SetTimeout 设置本插件单次钩子执行超时（毫秒）；不调用默认 30s
func SetTimeout(ms int64) { hostSetTimeout(uint32(ms)) }

// ExecTool 调用插件目录内外部工具（需先 DeclareTool + GUI 授权 + 全局任务队列调度）。
// 返回宿主 JSON：{exitCode, stdout, stderr, error}。
func ExecTool(tool, runtime string, args ...string) string {
	argsJSON, _ := json.Marshal(args)
	var out [65536]byte
	n := hostExecTool(tool, runtime, string(argsJSON), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// ReadFile 读取插件目录内文件，返回宿主 JSON：{ok, data(base64), size, error}
func ReadFile(path string) string {
	var out [65536]byte
	n := hostReadFile(path, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// WriteFile 写入插件目录内文件，返回宿主 JSON：{ok, size, error}
func WriteFile(path string, data []byte) string {
	var out [65536]byte
	n := hostWriteFile(path, unsafe.Pointer(&data[0]), uint32(len(data)), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// FsEntry 沙箱条目声明（插件自动登记用）。
//
// 一条 = 一个路径 + 一组适用平台：**不同平台路径不同时登记多条**（例如 hosts 文件在
// linux 是 /etc/hosts、windows 是 C:\Windows\System32\drivers\etc\hosts），
// 而不是把它们塞进一张平台→路径的表里 —— 后者在界面上要横着对三列，读起来很累。
//
// Path 里的分隔符怎么写都行（`\` `\` `/` `//`），宿主会统一归一后再匹配。
// Platforms 留空时由宿主按路径形态推断（盘符/UNC/反斜杠 ⇒ windows；`/` 开头 ⇒ linux+darwin）。
type FsEntry struct {
	Name      string   `json:"name"`             // 条目名（与插件 uuid、路径一起派生唯一 id）
	Kind      string   `json:"kind"`             // file | dir
	Path      string   `json:"path"`             // 路径（单字段）
	Platforms []string `json:"platforms,omitempty"` // 适用平台：windows / linux / darwin（留空=自动推断）
	Reason    string   `json:"reason,omitempty"` // 用途说明（展示给管理员看）
}

// RegisterFsEntry 插件运行时自动登记一条沙箱条目（"我要访问这些外部路径"）。
//
// 语义要点：**登记 ≠ 放行**。条目进入控制器「插件目录沙箱」后，权限位按管理员设置的总开关
// 初始化，仍需管理员在 GUI「插件商店 > 设置 > 插件目录沙箱」逐条开启才会真正放行。
//
// 返回宿主 JSON：{ok, id, error}。ok=true 只表示"已登记"（或已存在），不代表已授权。
//
// 用法建议：在 Init/启动钩子里登记一次即可（重复登记同一路径会命中同一 id，不会堆积）。
//
//	app.RegisterFsEntries(
//	    app.FsEntry{Name: "系统 hosts", Kind: "file", Path: `C:\Windows\System32\drivers\etc\hosts`,
//	        Platforms: []string{"windows"}, Reason: "读取本机 hosts 做内网域名解析"},
//	    app.FsEntry{Name: "系统 hosts", Kind: "file", Path: "/etc/hosts",
//	        Platforms: []string{"linux", "darwin"}, Reason: "读取本机 hosts 做内网域名解析"},
//	)
func RegisterFsEntry(e FsEntry) string {
	b, _ := json.Marshal(e)
	var out [4096]byte
	n := hostRegisterFsEntry(string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// RegisterFsEntries 批量登记多条沙箱条目
func RegisterFsEntries(entries ...FsEntry) {
	for _, e := range entries {
		RegisterFsEntry(e)
	}
}

// SendTcpData 向控制器/GUI/其他节点发送 TCP 数据（对应 conf.Call.SendTcpData）
// cmd1 一级指令 / cmd2 二级指令 / cmd3 目标（gui/scan/all/节点 UUID）/ cmd4 回信 UUID（空自动填本节点）
func SendTcpData(cmd1, cmd2, cmd3, cmd4, data string) { hostSendTcp(cmd1, cmd2, cmd3, cmd4, data) }

// SendTcpDataJson 发送 TCP JSON 数据（对应 conf.Call.SendTcpDataJson），data 为任意 JSON 值
func SendTcpDataJson(cmd1, cmd2, cmd3, cmd4, commandA string, data any) {
	b, _ := json.Marshal(data)
	hostSendTcpJson(cmd1, cmd2, cmd3, cmd4, commandA, string(b))
}

// ReinjectTcpData 把一条 TcpDataRequest 重新注入宿主收包流程（宿主走正常解析与分发）。
// 注意：宿主有重注入深度限制（默认 5 层），防止插件之间无限循环转发。
func ReinjectTcpData(td TcpDataRequest) {
	b, _ := json.Marshal(td)
	hostTcpReceivedData(string(b))
}

// ConfigGet 读取插件配置（plugin.config.json 中的 Key/Value）
func ConfigGet(key string) string {
	var out [4096]byte
	n := hostConfig(key, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// T 读取语言包文本（键空间 <当前语言>.<插件UUID>.<key>）
func T(key string) string {
	var out [4096]byte
	n := hostT(key, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// NodeInfo 获取当前扫描节点信息
func GetNodeInfo() NodeInfo {
	var out [4096]byte
	n := hostNodeInfo(unsafe.Pointer(&out[0]), uint32(len(out)))
	var info NodeInfo
	_ = json.Unmarshal(out[:n], &info)
	return info
}

// ============================================================
// 内置工具函数（app_call 统一入口封装，复用宿主安全函数表）
// ============================================================

// CallBuiltin 调用宿主内置工具函数（funcID 见 scan_sdk 内置函数表），返回 JSON 字符串
func CallBuiltin(funcID uint32, args ...any) (string, bool) {
	b, _ := json.Marshal(args)
	var out [65536]byte
	n := hostCall(funcID, string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
	if n == 0 {
		return "", false
	}
	return string(out[:n]), true
}

// Base64Encode Base64 编码
func Base64Encode(data string) string { s, _ := CallBuiltin(10, data); return s }

// Base64Decode Base64 解码
func Base64Decode(data string) string { s, _ := CallBuiltin(11, data); return s }

// MD5 MD5 哈希（十六进制小写）
func MD5(data string) string { s, _ := CallBuiltin(20, data); return s }

// SHA1 SHA1 哈希
func SHA1(data string) string { s, _ := CallBuiltin(21, data); return s }

// SHA256 SHA256 哈希
func SHA256(data string) string { s, _ := CallBuiltin(23, data); return s }

// JSONGet 按路径读取 JSON 值（路径如 "a.b[0].c"）
func JSONGet(data []byte, path string) string {
	s, _ := CallBuiltin(50, string(data), path)
	return s
}
