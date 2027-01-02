package main

// ============================================================
// SqlmapApi 检测插件 —— 扫描节点 wasm 应用插件（Go wasip1）
//
// 这是一个「第三方开发者视角」的验证样例：**只用平台公开的插件接口**
// 实现完整的 sqlmap 注入检测，平台侧没有任何 sqlmap 专用代码。
//
// 用到的平台接口（env 宿主模块）：
//   app_config        读插件配置（plugin.config.json，GUI 插件页保存 → 控制器 → 下发节点）
//   app_spawn_tool    后台拉起本插件自带的 sqlmapapi.py（tools/sqlmap/，随包分发）
//   app_stop_tool     停止自启的 sqlmapapi 进程
//   app_http_request  与 sqlmapapi REST API 交互（仅限本机回环地址）
//   app_read_file     读 data/toollogs/sqlmap.log 提取 admin token
//   app_write_file    data/sqlmap-state.json 跨钩子记账（wasm 无状态，状态外化到沙箱文件）
//   app_send_tcp_json 上报漏洞（SaveScanVuln，与 POC 扫描同一入库通道）
//   app_log           调试日志
//
// 钩子：
//   应用_OnTaskStart  记下任务安全测试代理、拉起 sqlmapapi 并等端口就绪
//   应用_OnTaskPacket 每个扫描原始数据包 → 静态资源过滤 → 提交给 sqlmapapi（顺带收割已完成结果）
//   应用_OnTaskEnd    drain 阶段被宿主循环调用直至排空；close 阶段关进程
//
// 静态资源过滤（2026-10-20）：js/css/图片/字体/音视频/压缩包/Office 文档/html 等 URL
//   根本不存在 SQL 注入点，提交给 sqlmap 只会白烧请求、拖慢扫描并制造误报（用户报障：
//   "sqlmapApi 扫描出来静态资源存在注入"）。判定口径与扫描节点 POC 目标筛选一致
//   （按 URL 路径扩展名，忽略 query/fragment/大小写/矩阵参数），见 isStaticResourceURL。
//   本插件只做 SQL 注入检测，因此资源文件**没有例外**，一律跳过。
//
// 安全测试代理（2026-10-15）：任务配了「安全测试代理设置」时，宿主在应用_OnTaskStart 的
//   请求里带下 secTestProxy，插件把它作为 sqlmap 的 options.proxy 随每个数据包提交
//   ⇒ sqlmap 的注入探测流量与任务扫描走同一个上游代理（burp/代理上可见）。
//   未配置则该字段为空串，sqlmap 直连目标。
//
// 构建（★ 必须 -buildmode=c-shared，否则导出函数运行时报
// "wasmexport function called before runtime initialization / call _start first"）：
//
//	GOWORK=off GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o ../build/plugin-sqlmap.wasm .
//
//tss:buildmode c-shared
//
// ↑ 这行"构建模式自声明"是给**插件商店构建服务 / build-plugins.sh** 读的：扫描节点宿主会
//   清空自动 _start、改调 _initialize 初始化 Go 运行时后再直调 应用_* 导出钩子，故必须
//   c-shared（产物需导出 _initialize）。两种模式都能编过、只有真加载时才炸。
//   2026-10-15 修复：此前本行写的是普通命令模块，产物导出表只有 _start、没有 _initialize，
//   宿主跳过运行时初始化 ⇒ 所有钩子一调用就 "wasm error: unreachable"，插件完全不生效。
// ============================================================

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// ---- 平台宿主接口（env 模块）----

//go:wasmimport env app_log
func hostLog(msg string)

//go:wasmimport env app_config
func hostConfig(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_spawn_tool
func hostSpawnTool(tool, runtimeName, argsJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_stop_tool
func hostStopTool(tool string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_http_request
func hostHTTPRequest(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

// app_http_replay：把一条 HTTP 请求**经任务代理**重放给目标站点（与重放模块同一通道）。
//
// 2026-10-15 起支持 captureResponse=true：把响应原文（状态行+协议头+body）与耗时一并回传
// ——本插件用它给"sqlmap 命中的注入"留下**可核对的漏洞证明数据包**（见 CLAUDE.md 3.659）。
//
//go:wasmimport env app_http_replay
func hostHTTPReplay(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_read_file
func hostReadFile(path string, out unsafe.Pointer, outCap uint32) uint32

// app_list_dir：列插件沙箱内目录（收口时枚举各任务状态文件，判断 sqlmapapi 是否还被别的任务用着）
//
//go:wasmimport env app_list_dir
func hostListDir(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_write_file
func hostWriteFile(path string, data unsafe.Pointer, dataLen uint32, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_send_tcp_json
func hostSendTcpJson(cmd1, cmd2, cmd3, cmd4, commandA, dataJSON string)

//go:wasmimport env app_set_timeout
func hostSetTimeout(ms uint32)

// app_node_info：本节点信息（uuid/nodeName/pluginId…）。
// 2026-09-27 补：运行状态上报（PluginStatusReport）必须带 pluginId + nodeUuid——
// 控制器按这两个字段路由/归属，缺了会当成无效上报静默丢弃（表现为 GUI「运行状况」永远空）。
//
//go:wasmimport env app_node_info
func hostNodeInfo(out unsafe.Pointer, outCap uint32) uint32

// app_task_env：任务级环境事实（这里只取 PluginDir —— 插件目录绝对路径）。
// 用途（2026-10-15）：把 sqlmap 的输出目录指到插件沙箱 data/ 下，见 taskPluginDir 说明。
//
//go:wasmimport env app_task_env
func hostTaskEnv(taskIde string, out unsafe.Pointer, outCap uint32) uint32

// taskPluginDir 取本插件目录的绝对路径（失败返回空串）
func taskPluginDir(taskIde string) string {
	raw := callHost(hostTaskEnv, taskIde)
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var env struct {
		PluginDir string `json:"pluginDir"`
	}
	if json.Unmarshal([]byte(raw), &env) != nil {
		return ""
	}
	return strings.TrimSpace(env.PluginDir)
}

// ---- 平台调用辅助 ----

const callBufSize = 256 * 1024

// callHost 调用带 string 出参的宿主函数，返回其写入 out 缓冲的文本
func callHost(fn func(string, unsafe.Pointer, uint32) uint32, in string) string {
	var buf [callBufSize]byte
	n := fn(in, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

// callHost3 调用三个 string 入参 + string 出参的宿主函数
func callHost3(fn func(string, string, string, unsafe.Pointer, uint32) uint32, a, b, c string) string {
	var buf [callBufSize]byte
	n := fn(a, b, c, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

// callHostOut 调用「无入参、只回写」的宿主函数（app_node_info）
func callHostOut(fn func(unsafe.Pointer, uint32) uint32) string {
	var buf [callBufSize]byte
	n := fn(unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

// nodeInfo app_node_info 返回（状态上报要带 pluginId/nodeUuid，否则控制器丢弃）
type nodeInfo struct {
	UUID     string `json:"uuid"`
	NodeName string `json:"nodeName"`
	PluginID string `json:"pluginId"`
}

func fetchNodeInfo() *nodeInfo {
	var info nodeInfo
	if json.Unmarshal([]byte(callHostOut(hostNodeInfo)), &info) != nil {
		return nil
	}
	return &info
}

func cfgStr(key string) string {
	return callHost(hostConfig, key)
}

func cfgInt(key string, def int) int {
	v := strings.TrimSpace(cfgStr(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func cfgBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(cfgStr(key)))
	if v == "" {
		return def
	}
	return v == "true" || v == "1" || v == "yes"
}

// ---- stdin/stdout 行协议（与宿主 invokeHook 约定）----

func readReq(v any) {
	data, _ := io.ReadAll(os.Stdin)
	_ = json.Unmarshal(data, v)
}

func writeResp(resp any) {
	b, _ := json.Marshal(resp)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

func logf(format string, a ...any) {
	hostLog(fmt.Sprintf(format, a...))
}

// ---- 插件配置（plugin.config.json 键）----
// Enabled / Host / Port / Level / Risk / Technique / Threads / TaskTimeout /
// MaxConcurrent / AdminToken / CloseOnTaskEnd

// ---- 跨钩子状态（data/sqlmap-state.json，wasm 无状态所以外化到沙箱文件）----

type inflightTask struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Method  string `json:"method"`
	Started int64  `json:"started"` // unix 秒
	// Data 提交给 sqlmapapi 的 options JSON（2026-10-15 新增）：命中后要按它还原原始请求报文
	// （协议头/Cookie/body）构造"可重放的数据包 + 证据响应"。与 pendingPacket.Data 同源同形。
	Data string `json:"data,omitempty"`
}

type taskBrief struct {
	URL    string `json:"url"`
	Status string `json:"status"` // running / succeeded / failed
	// Task 归属任务（2026-10-15）：面板要回答"这条 URL 是哪个任务的"，跨任务并发时尤其必要。
	Task string `json:"task"`
	// At 该条结果产生时间（unix 秒，2026-10-22）：GUI「最近任务」表格新增时间列。
	// 旧状态文件没有该字段时按 0 处理，面板显示 "-"。
	At int64 `json:"at,omitempty"`
}

// pendingPacket 待提交队列条目（2026-10-15 新增）。
//
// 用户要求：**绝不允许丢包** —— 队列满时扩大队列容量，而不是丢弃数据包。
// 执行位（Tasks）满或 sqlmapapi 暂时不可用时，包先进这里，后续每次钩子按空位补提交。
type pendingPacket struct {
	URL    string `json:"url"`
	Method string `json:"method"`
	Data   string `json:"data"` // /scan/<taskid>/start 的请求体（JSON 文本，延迟提交时原样复用）
	// Attempts 已尝试提交次数（2026-10-15）：用于"硬失败有界重试"，见 drainPending。
	Attempts int `json:"attempts"`
}

type pluginState struct {
	// TaskName 任务名（状态上报里带上，GUI 面板才能回答"这批 URL 属于哪个任务"）
	TaskName      string `json:"taskName"`
	TaskIde       string `json:"taskIde"`
	Host          string `json:"host"`
	Port          int    `json:"port"` // 实际端口（配置 0=随机时，启动后写实际值）
	Token         string `json:"token"`
	Level         int    `json:"level"`
	Risk          int    `json:"risk"`
	Technique     string `json:"technique"`
	Threads       int    `json:"threads"`
	TaskTimeout   int    `json:"taskTimeout"`
	MaxConcurrent int    `json:"maxConcurrent"`
	// BaseMaxConcurrent 插件配置里的"原始并发"（2026-10-20）。
	//
	// 任务自适应降并发（应用_OnTaskThrottle）只允许把它**调低**，恢复冷却后也最多回到
	// 这个值——绝不因为任务侧上报的并发更大而放大插件自己的执行位。
	BaseMaxConcurrent int `json:"baseMaxConcurrent"`
	// ThrottlePaused 任务侧要求暂停提交（降并发后的 60 秒冷却/任务挂起）。
	//
	// 为 true 时 MaxConcurrent 被置 0：新数据包只进待提交队列，不提交给 sqlmapapi；
	// 恢复通知到达后置回 false 并恢复（不超过 BaseMaxConcurrent 的）并发。
	ThrottlePaused bool `json:"throttlePaused"`
	// OutputDir sqlmap 的 --output-dir（绝对路径，指向插件沙箱 data/ 下）。
	// 为什么必须重定向（2026-10-15）：sqlmap 默认把会话/日志写到 **tools/sqlmap/output/**，
	// 那在插件目录内、又不在指纹排除项（根级 data/）里 ⇒ 一次扫描就把目录指纹改掉
	// ⇒ 控制器对账判定"不一致" ⇒ 反复重发整包（并在扫描中途覆盖 tools/）。
	OutputDir string `json:"outputDir"`
	// Proxy 本任务「安全测试代理设置」地址（sqlmap 的 options.proxy；空 = 直连）。
	// 2026-10-15：用户要求 sqlmap 检测与任务扫描走同一个上游代理，否则注入探测流量
	// 不出现在 burp/代理上，无法观察也无法拦截。
	Proxy string `json:"proxy"`
	// CaptureEvidence 命中后是否**回放取证**（2026-10-15 新增，配置键 EvidenceReplay，默认 true）：
	// true = 按原始请求与"按 payload 构造的 POC"各回放一次，把**真实响应原文 + 耗时**作为
	// 漏洞证明写进请求/响应数据包（走任务的安全测试代理，与重放模块同一通道）；
	// false = 只构建报文、不回放（不产生任何额外流量，代价是没有响应证明）。
	CaptureEvidence bool `json:"captureEvidence"`
	// ── 程序运行状态（2026-10-21）：GUI 插件页顶部状态灯 / 错误详情的数据源 ──
	// ProcState: starting=正在拉起 / running=正常 / stopped=已停止 / error=启动或运行失败 / disabled=未启用。
	// ProcError 保存最后一次失败原因（python 缺失、sqlmapapi.py 起不来、就绪超时等），
	// 随 PluginStatusReport 上报；控制器持久化，重启 GUI/控制器后仍能看到最后一次状态。
	ProcState string         `json:"procState"`
	ProcError string         `json:"procError,omitempty"`
	ProcPid   int            `json:"procPid,omitempty"`
	ProcReady bool           `json:"procReady"`
	Tasks     []inflightTask `json:"tasks"`
	// Pending 待提交队列（容量不足/提交失败时入队，**不丢包**）；QueueCap 当前容量，占满即翻倍。
	Pending   []pendingPacket `json:"pending"`
	QueueCap  int             `json:"queueCap"`
	Submitted int             `json:"submitted"` // 累计提交数
	Done      int             `json:"done"`      // 累计完成数
	Abandoned int             `json:"abandoned"` // 超时失联、停止跟踪的任务数（非丢包，仅停止回收结果）
	// SkippedStatic 因静态资源（js/css/图片/文档/压缩包/html…）而**未提交**的包数（2026-10-20）。
	// 不是失败、不是丢包：这类 URL 不存在 SQL 注入点，提交只会白烧请求并产生误报。
	SkippedStatic int `json:"skippedStatic"`
	// Failed / FailReason 提交**硬失败**的包数与原因（2026-10-15）。
	// 硬失败 = 已经重试 SubmitMaxAttempts 次仍失败（如 sqlmapapi 不可达/端口配错/URL 非法）。
	// 这类失败**不再无限重试**：否则 drain 会空转到宿主 30 分钟上限、任务迟迟不收口、
	// 任务日志被刷屏（真机现场）。包不会被静默丢弃 —— 计数与原因都会进日志与状态上报。
	Failed     int         `json:"failed"`
	FailReason string      `json:"failReason"`
	Findings   int         `json:"findings"` // 累计发现注入数
	Recent     []taskBrief `json:"recent"`   // 最近任务（最新在前，截断 20 条）
}

// SubmitMaxAttempts 单个数据包提交的最大尝试次数（超过即计入 Failed/FailReason，不再重试）
const SubmitMaxAttempts = 5

const stateFilePrefix = "data/sqlmap-state-"
const stateFileSuffix = ".json"
const stateDir = "data"
const toolLog = "data/toollogs/sqlmap.log"

// stateFile 本任务的状态文件路径：**按任务隔离**（data/sqlmap-state-<任务号>.json）。
//
// ⚠️ 2026-10-15 修（真机现场）：此前是**节点级单份** `data/sqlmap-state.json`，
// 于是"同一节点上的另一个任务"（或同一任务的上一次重跑）在收口阶段调用 clearState()
// 会把**正在跑的这个任务**的状态清成 `{}` ⇒ 之后每个数据包读到的都是**全零状态**：
// host=""/port=0 ⇒ 提交打到 `http://:0/task/new` 必然失败 ⇒ 全部堆进待提交队列
// ⇒ sqlmapapi 一个任务都没收到（sqlmap.log 只有启动那几行）、burp 上没有任何注入流量、
// 漏洞一个都报不出来，而 drain 又因队列排不空而空转到 30 分钟上限。
// 现场表现就是 GUI「待提交 1 / 检测中 0」+ 任务长时间不收口。
// 与 plugin-exttools 同一口径（那边早有 `data/exttools-state-<taskIde>.json`）。
func stateFile(taskIde string) string {
	return stateFilePrefix + sanitizeSeg(taskIde) + stateFileSuffix
}

// sanitizeSeg 把任务号安全化成文件名片段（防路径穿越；空则用 unknown）
func sanitizeSeg(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// ---- 累计统计（跨任务，不随任务结束归零）----
//
// 用户报障（2026-10-15）："检测完成之后 GUI 的 sqlmapApi 面板里面的统计数据会变成 0，
// 包含已完成都会变为 0"。原因：提交/完成/发现这些计数原本只存在**任务级**状态文件里，
// 而任务收口会 clearState ⇒ 下一个任务开始时上报的就是全 0（面板随之归零）。
// 这里把累计量单独落到 `data/sqlmap-totals.json`（**收口不清**），上报时以它为准，
// 面板的「累计提交/已完成/发现注入」于是跨任务累计、任务结束也不归零。
//
// 计数时机：只在 `应用_OnTaskEnd` 的 close 阶段累加一次（幂等 —— close 前会先载入该任务的
// 状态，清空后再进 close 会因 loadState 返回 nil 而提前返回，不会重复计数）。
const totalsFile = "data/sqlmap-totals.json"

type totalsState struct {
	Submitted int `json:"submitted"` // 累计提交
	Done      int `json:"done"`      // 累计完成
	Findings  int `json:"findings"`  // 累计发现注入
	Failed    int `json:"failed"`    // 累计提交硬失败
	Tasks     int `json:"tasks"`     // 累计收口任务数
}

func loadTotals() *totalsState {
	raw := readSandboxFile(totalsFile)
	if strings.TrimSpace(raw) == "" {
		return &totalsState{}
	}
	var t totalsState
	if json.Unmarshal([]byte(raw), &t) != nil {
		return &totalsState{}
	}
	return &t
}

func saveTotals(t *totalsState) {
	b, _ := json.Marshal(t)
	var buf [callBufSize]byte
	hostWriteFile(totalsFile, unsafe.Pointer(&b[0]), uint32(len(b)), unsafe.Pointer(&buf[0]), uint32(len(buf)))
}

// loadState 载入本任务状态；**没有任务号的状态一律视为"无状态"**。
//
// 为什么必须判 taskIde（2026-10-15，被新增护栏当场抓出来的 bug）：收口阶段 `clearState` 写的是
// `{}`，而 `{}` **能成功 Unmarshal 进 pluginState**（缺失字段被忽略）⇒ 返回的是**非 nil 零值**
// 结构体 ⇒ 所有 `if st == nil` 形式的"没状态就跳过"判断全部失效：重复收口会再累加一次累计统计
// （`totals.Tasks++`，护栏实测 1→2）；零状态下还会继续走提交流程（旧真机现场
// "提交打到 http://:0/task/new" 正是同一个坑的另一种表现）。故把"无任务号"当作无状态。
func loadState(taskIde string) *pluginState {
	raw := readSandboxFile(stateFile(taskIde))
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var st pluginState
	if json.Unmarshal([]byte(raw), &st) != nil {
		return nil
	}
	if strings.TrimSpace(st.TaskIde) == "" {
		return nil // 已清空的 {} / 损坏内容 / 无任务归属：都不是可用状态
	}
	return &st
}

// listStateFiles 枚举 data/ 下全部任务状态文件名（收口时判断还有没有别的任务在用 sqlmapapi）
func listStateFiles() []string {
	raw := callHost(hostListDir, stateDir)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var resp struct {
		OK      bool `json:"ok"`
		Entries []struct {
			Name  string `json:"name"`
			IsDir bool   `json:"isDir"`
		} `json:"entries"`
	}
	if json.Unmarshal([]byte(raw), &resp) != nil || !resp.OK {
		return nil
	}
	out := make([]string, 0, len(resp.Entries))
	for _, e := range resp.Entries {
		if e.IsDir {
			continue
		}
		if strings.HasPrefix(e.Name, "sqlmap-state-") && strings.HasSuffix(e.Name, stateFileSuffix) {
			out = append(out, e.Name)
		}
	}
	return out
}

// otherTasksBusy 除 selfTask 外，是否还有任务的状态文件里留着未完成工作（执行中/待提交）。
// 用途：`CloseOnTaskEnd` 时**不能**盲目停掉 sqlmapapi —— 它是本机共享服务，别的任务
// 可能正在用它（现场：并发/重跑场景下 A 的 close 把 B 正在用的进程停掉）。
func otherTasksBusy(selfTask string) int {
	self := stateFile(selfTask)
	busy := 0
	for _, name := range listStateFiles() {
		if name == self {
			continue
		}
		// 文件名 → 反查任务号：直接读内容里的 taskIde 更稳（文件名可能被安全化）
		raw := readSandboxFile(stateDir + "/" + name)
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var st pluginState
		if json.Unmarshal([]byte(raw), &st) != nil {
			continue
		}
		if st.TaskIde == selfTask {
			continue
		}
		if len(st.Tasks) > 0 || len(st.Pending) > 0 {
			busy++
		}
	}
	return busy
}

// readSandboxFile 读插件沙箱内文件，返回**文件内容**（已 base64 解码）。
//
// ⚠️ 2026-10-15 修（真机端到端验证挖出的第二个 bug）：宿主的 app_read_file 返回的是
// **包装 JSON** `{"ok":true,"size":N,"data":"<base64>"}`，不是文件内容本身。
// 旧实现把它直接 json.Unmarshal 进 pluginState —— 未知字段被忽略，于是**不报错但全是零值**：
// 于是 host/port/token/tasks/pending/proxy 每次钩子都丢失，表现为
//
//	· 提交打到一个空地址（"URL 缺少主机名: http://:0/task/new"）；
//	· 执行位恒为 0（MaxConcurrent=0 ⇒ 并发限制失效）；
//	· 已提交任务永远无法收割、发现数永远 0、代理设置也一并丢失。
//
// 读失败（不存在/超 4MB 上限/越界）返回空串，由调用方按"无状态"处理。
func readSandboxFile(path string) string {
	raw := callHost(hostReadFile, path)
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var resp struct {
		OK   bool   `json:"ok"`
		Data string `json:"data"`
	}
	if json.Unmarshal([]byte(raw), &resp) != nil || !resp.OK || resp.Data == "" {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(resp.Data)
	if err != nil {
		return ""
	}
	return string(b)
}

func saveState(st *pluginState) {
	b, _ := json.Marshal(st)
	var buf [callBufSize]byte
	// 路径由 st.TaskIde 决定（任务隔离，见 stateFile 说明）
	hostWriteFile(stateFile(st.TaskIde), unsafe.Pointer(&b[0]), uint32(len(b)), unsafe.Pointer(&buf[0]), uint32(len(buf)))
}

func clearState(taskIde string) {
	var empty = []byte("{}")
	var buf [callBufSize]byte
	// 只清**本任务**的状态文件（此前是无差别清节点唯一的那份 ⇒ 会清掉并发任务的状态）
	hostWriteFile(stateFile(taskIde), unsafe.Pointer(&empty[0]), uint32(len(empty)), unsafe.Pointer(&buf[0]), uint32(len(buf)))
}

// ---- sqlmapapi REST ----

// httpRequestResult app_http_request 返回
type httpRequestResult struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
	Error  string `json:"error"`
}

// apiRequest 调 sqlmapapi REST。
//
// ⚠️ 鉴权模型（2026-10-15 按自带 sqlmap 源码核对，见 tools/sqlmap/lib/utils/api.py）：
// sqlmapapi 的 `check_authentication` **只在服务端配置了 username/password 时才校验**，且校验的是
// HTTP Basic 的 `用户名:密码`；`DataStore.admin_token`（启动日志里的 "Admin (secret) token"）
// **不是** REST 凭证，只用于 `/admin/<token>/*` 这类管理路由的服务端自动判断。
// 旧实现把 admin token 当 Basic 凭证发（`Authorization: Basic <token>`）——服务端未配用户名密码时
// 无害，一旦配置了就会让**所有**调用 401。这里改成：只有当配置里给的是 `用户:密码` 形态时才带。
func apiRequest(st *pluginState, method, path string, body any) (map[string]any, error) {
	req := map[string]any{
		"method": method,
		"url":    fmt.Sprintf("http://%s:%d%s", st.Host, st.Port, path),
	}
	headers := map[string]string{}
	if body != nil {
		b, _ := json.Marshal(body)
		req["body"] = string(b)
		headers["Content-Type"] = "application/json"
	}
	// 仅当配置的是 `用户名:密码` 时才发 Basic（与 sqlmapapi 的校验口径一致）
	if strings.Contains(st.Token, ":") {
		headers["Authorization"] = "Basic " + st.Token
	}
	if len(headers) > 0 {
		req["headers"] = headers
	}
	reqJSON, _ := json.Marshal(req)
	raw := callHost(hostHTTPRequest, string(reqJSON))
	var resp httpRequestResult
	if json.Unmarshal([]byte(raw), &resp) != nil {
		return nil, fmt.Errorf("解析宿主 HTTP 应答失败")
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("%s", resp.Error)
	}
	if resp.Status >= 300 {
		// 把 sqlmapapi 自己的应答体一并带上：405/404/500 的正文里往往直接写了原因
		//（本次真机就是 405 —— "端点存在但方法不对"，只看状态码很难定位）。
		hint := ""
		if resp.Status == 405 {
			hint = "（端点存在但 HTTP 方法不对：本插件按自带 sqlmap 的路由表调用，" +
				"`/task/new` 是 GET、`/scan/<id>/start` 是 POST）"
		}
		return nil, fmt.Errorf("sqlmapapi %s %s 状态码 %d%s 应答=%s",
			method, path, resp.Status, hint, strings.TrimSpace(resp.Body))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resp.Body), &out); err != nil {
		return nil, fmt.Errorf("解析 sqlmapapi 应答失败: %v", err)
	}
	return out, nil
}

// token 正则（平台原内置引擎口径 + 2026-10-15 按真机日志补齐）
//
// ⚠️ 真实 sqlmapapi 启动日志是：
//
//	[10:46:26] [INFO] Admin (secret) token: 698c174c9372649cf728b032d26be4d2
//
// 旧正则只认 `admin id|token:`（"Admin" 与 "token" 之间**不允许有 ` (secret)`**）
// ⇒ 未在插件页填 AdminToken 时 token 恒为空 ⇒ 复用已运行实例时所有 REST 调用不带鉴权
// ⇒ sqlmapapi 侧 401（现场表现"检测中"永远是 0）。这里补上 `\(secret\)` 这一段。
var (
	tokenJSONRe = regexp.MustCompile(`"admins"\s*:\s*\[\s*"([0-9a-fA-F\-]{16,})"`)
	tokenTextRe = regexp.MustCompile(`(?i)admin\s*(?:\(\s*secret\s*\))?\s*(?:id|token)\s*[:=]\s*([0-9a-fA-F\-]{16,})`)
)

// resolveToken 解析 sqlmapapi 的 admin token：配置优先，其次从工具启动日志提取
func resolveToken() string {
	if t := strings.TrimSpace(cfgStr("AdminToken")); t != "" {
		return t
	}
	// 同样必须走 readSandboxFile：旧实现把宿主包装 JSON 当日志文本喂给正则 ⇒ 永远匹配不上，
	// 于是"没在插件页填 AdminToken 时 token 恒为空"，sqlmapapi 的 REST 调用会 401。
	logHead := readSandboxFile(toolLog)
	if mm := tokenJSONRe.FindStringSubmatch(logHead); mm != nil {
		return mm[1]
	}
	if mm := tokenTextRe.FindStringSubmatch(logHead); mm != nil {
		return mm[1]
	}
	return ""
}

// extractHeader 从原始请求头文本取单个头（不区分大小写）
func extractHeader(rawHeaders, name string) string {
	for _, line := range strings.Split(rawHeaders, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
			return strings.TrimSpace(line[idx+1:])
		}
	}
	return ""
}

// hasScheme 是否以 http:// 或 https:// 开头
func hasScheme(s string) bool {
	ls := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(ls, "http://") || strings.HasPrefix(ls, "https://")
}

// normalizeTargetURL 把"原始请求 URL + 域名"拼成 sqlmap 能用的**绝对 URL**。
//
// ⚠️ 2026-10-15 修（真机现场，任务 t-3c04c730）：节点下发的 `flow.domain` **可能自带协议头**
// （如 `http://10.10.10.192:811`，本次实测就是），旧实现无条件 `"http://" + domain + url`
// ⇒ 拼出 `http://http://10.10.10.192:811/search.php?q=1` —— 主机名被解析成 "http"
// ⇒ sqlmap 连不上目标、注入一个都测不出来（而插件这边看不出任何异常）。
// 现在：URL 已是绝对地址就直接用；相对路径按"域名是否自带协议头"决定前缀；
// 并对已经畸形嵌套的协议头做剥层容错。
func normalizeTargetURL(rawURL, domain string) string {
	u := strings.TrimSpace(rawURL)
	d := strings.TrimSpace(domain)
	if u == "" {
		return ""
	}
	if hasScheme(u) {
		// 容错：剥掉"协议头里又套了一层协议"的畸形串（http://http://host/… → http://host/…）
		for hasScheme(u) {
			i := strings.Index(u, "://")
			rest := u[i+3:]
			if !hasScheme(rest) {
				break
			}
			u = rest
		}
		return u
	}
	if d == "" {
		return "http://" + strings.TrimLeft(u, "/")
	}
	if hasScheme(d) {
		return strings.TrimRight(d, "/") + "/" + strings.TrimLeft(u, "/")
	}
	return "http://" + strings.TrimRight(d, "/") + "/" + strings.TrimLeft(u, "/")
}

// ============================================================
// 静态资源过滤（2026-10-20）
// ============================================================
//
// 用户报障：sqlmapapi 把 js/css/png/文档/压缩包 之类的静态资源也当成注入目标，
// 既产生误报、又让每个资源文件白跑一整套 sqlmap 探测请求（扫描明显变慢）。
// 扫描节点的 POC 目标筛选（`scanVuln/pocStaticTarget.go` 的 pocStaticResourceExts）
// 早已跳过这些 URL，但**插件收包发生在那层过滤之前**（节点按原始数据包广播 task_packet），
// 所以必须在插件侧再拦一次。
//
// 清单口径：以扫描节点那份清单为准，另按用户点名补上 html/htm 等页面类。刻意**不含**
// json/xml/txt：它们可能是接口响应（带查询参数时仍可能有注入），误杀会漏报。
// 本插件只做 SQL 注入检测 ⇒ 没有"目录浏览/S3/敏感信息"这类需要资源文件的例外。
var staticResourceExts = map[string]bool{
	// 脚本与样式
	"js": true, "mjs": true, "cjs": true, "css": true, "map": true,
	// 图片/图标
	"png": true, "jpg": true, "jpeg": true, "gif": true, "bmp": true, "webp": true,
	"avif": true, "svg": true, "ico": true, "cur": true,
	// 字体
	"woff": true, "woff2": true, "ttf": true, "otf": true, "eot": true,
	// 音视频
	"mp3": true, "mp4": true, "webm": true, "avi": true, "mov": true, "wav": true,
	"ogg": true, "m4a": true, "flv": true, "mkv": true, "wmv": true,
	// 压缩包
	"zip": true, "rar": true, "7z": true, "gz": true, "tar": true,
	"bz2": true, "xz": true,
	// 文档（用户点名 xlsx/docx）
	"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true,
	"ppt": true, "pptx": true, "rtf": true, "odt": true, "ods": true, "odp": true,
	// 静态页面（用户点名 html；这类文件不会执行参数化 SQL）
	"html": true, "htm": true, "xhtml": true, "shtml": true,
	// 安装包/可执行/镜像
	"exe": true, "dll": true, "so": true, "bin": true, "iso": true,
	"apk": true, "ipa": true, "dmg": true, "msi": true, "deb": true, "rpm": true,
	// 前端编译产物
	"wasm": true,
}

// isStaticResourceURL 按**路径扩展名**判断是否静态资源。
//
// 只看 URL 路径最后一段：`/static/app.js?v=2` → 资源；`/api/getFile?name=a.js` → 不是资源
// （参数里出现 .js 不代表响应是资源）。忽略 query/fragment/大小写与矩阵参数
// （`app.js;jsessionid=xxx`），与扫描节点 IsStaticResourceURL 同口径。
func isStaticResourceURL(rawURL string) bool {
	path := strings.TrimSpace(rawURL)
	if path == "" {
		return false
	}
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if u, err := url.Parse(path); err == nil && u.Path != "" {
		path = u.Path
	}
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		path = path[i+1:]
	}
	if i := strings.IndexByte(path, ';'); i >= 0 {
		path = path[:i]
	}
	dot := strings.LastIndexByte(path, '.')
	if dot < 0 || dot == len(path)-1 {
		return false
	}
	return staticResourceExts[strings.ToLower(path[dot+1:])]
}

// extraHeaders 除 Cookie/Content-Length/Connection 外的请求头（sqlmap 需要 重放语义）
//
// ★ Host 必须保留（2026-10-21 修）：sqlmap 在 level>=5 时如果 headers 里没有 Host，
// 会用 URL 里的主机**自动补一个** Host（tools/sqlmap/lib/core/common.py:1803-1807）。
// 原始抓包的 Host 可能是域名/虚拟主机，而 flow.URL 可能是 IP:端口 —— 丢掉原始 Host 会让
// sqlmap 测到另一个 vhost，既可能误报（IP Host 的 time-based blind），也可能漏报
// （手工 `sqlmap -r` 用真实 Host 时又测不出来）。保留原始 Host 后两者口径一致。
func extraHeaders(rawHeaders string) string {
	keep := make([]string, 0, 8)
	for _, line := range strings.Split(rawHeaders, "\n") {
		line = strings.TrimRight(line, "\r")
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		switch strings.ToLower(name) {
		case "cookie", "content-length", "connection":
			continue
		}
		keep = append(keep, strings.TrimSpace(line))
	}
	return strings.Join(keep, "\n")
}

// ---- 漏洞上报（SaveScanVuln，与 POC 扫描同一入库通道）----

type requestData struct {
	RequestID    string `json:"RequestID"`
	Index        int    `json:"Index"`
	RequestData  string `json:"RequestData"`
	ResponseData string `json:"ResponseData"`
	SourceTag    string `json:"SourceTag"`
	// TimeMs 该数据包从发起到收到响应的耗时（毫秒，0=未知）。2026-10-15 新增：
	// GUI 数据包信息栏会显示（时间盲注误报观察），取证回放时填真实耗时。
	TimeMs int64 `json:"TimeMs"`
}

// vulnLangText 单一语言下的漏洞文案（与平台 VulnLangText 逐字镜像：JSON 键为大驼峰）
type vulnLangText struct {
	Name        string `json:"Name"`
	Description string `json:"Description"`
	Solution    string `json:"Solution"`
}

type vulnerabilityDetail struct {
	VulnIde           string `json:"VulnIde"`
	TaskIde           string `json:"TaskIde"`
	VulnHash          string `json:"VulnHash"`
	VulnID            string `json:"VulnID"`
	VulnName          string `json:"VulnName"`
	Rank              string `json:"Rank"`
	CurrentRank       string `json:"CurrentRank"`
	URL               string `json:"URL"`
	HttpMethod        string `json:"HttpMethod"`
	IssueDescription  string `json:"IssueDescription"`
	FixRecommendation string `json:"FixRecommendation"`
	// HitPayload 命中的注入 payload 原文（2026-10-15 新增，见 CLAUDE.md 3.659）。
	// 与 POC 扫描的 HitPayload 同字段（TestSecController/config/ScanResult.go:273），
	// GUI 在漏洞详情里单独渲染一行"命中 Payload"，人工据此复现。
	HitPayload string `json:"HitPayload,omitempty"`
	// ── 多语言文本快照（2026-09-27 单文件多语言改造的插件侧对齐）──────────────
	// 平台 2026-09-27 起让漏洞明细携带全语言文本（POC 侧已落地）；插件上报的文案
	// 此前只有一份中文，界面切成英文时漏洞列表里仍是中文名/中文修复建议。
	// 这里把插件写死的文案按语言块一起带上，GUI 按查看者语言渲染（缺语言回退 DefaultLanguage）。
	DefaultLanguage string                  `json:"DefaultLanguage,omitempty"`
	Languages       map[string]vulnLangText `json:"Languages,omitempty"`
	Requests        []requestData           `json:"Requests"`
}

// ============================================================================
// 证据数据包（2026-10-15 新增，见 CLAUDE.md 3.659）
//
// 用户要求（原话）：扫描结果里的请求"只有一个 URL 地址"，要改成能直接重放的数据包格式；
// 响应内容要放到"纯文本"里作为漏洞证明；命中的注入还要把**按 payload 构造好的 POC**
// 也作为一组数据包带上（请求/响应支持多组）。
//
// 做法：提交数据包时记下发给 sqlmap 的 options（url/method/headers/cookie/body），
// 命中后按它还原**原始 HTTP 请求报文**（与 POC 扫描/重放模块同形：
// 请求行 + Host + 协议头 + 空行 + body），再用 `app_http_replay`（走任务的安全测试代理）
// 把该请求**回放一次取证**：拿到真实响应原文与耗时 ⇒ 请求/响应成对入结果，
// 时间盲注还能靠耗时（TimeMs）对照观察（GUI 数据包信息栏会显示）。
// ============================================================================

// replayResponse app_http_replay 应答（captureResponse=true 时带响应原文与耗时）
type replayResponse struct {
	Started     bool   `json:"started"`
	Status      int    `json:"status"`
	Error       string `json:"error"`
	Response    string `json:"response"`
	Cut         bool   `json:"responseCut"`
	TimeMs      int64  `json:"timeMs"`
	RequestLine string `json:"requestLine"`
}

// flowMaterial 原始请求素材（从提交给 sqlmapapi 的 options JSON 还原）
type flowMaterial struct {
	Headers string // 原始协议头块（\n 分隔；Host/Cookie 由生成器按覆盖值或原始值单独还原）
	Cookie  string
	Body    string
}

// headerKV POC 需要覆盖的请求头（Name 保留原大小写；比较时不区分大小写）
type headerKV struct {
	Name  string
	Value string
}

// materialFromOptions 从 options JSON 还原请求素材（与提交给 sqlmap 的完全同源，保证报文可信）
func materialFromOptions(optionsJSON string) flowMaterial {
	var opt struct {
		Headers string `json:"headers"`
		Cookie  string `json:"cookie"`
		Data    string `json:"data"`
	}
	_ = json.Unmarshal([]byte(optionsJSON), &opt)
	return flowMaterial{Headers: opt.Headers, Cookie: opt.Cookie, Body: opt.Data}
}

// headerNameOf 取一行的头部名（小写；"Host: x" → "host"；无冒号返回空）
func headerNameOf(line string) string {
	i := strings.Index(line, ":")
	if i <= 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(line[:i]))
}

// headerValueOf 取一行头部的值（"Host: x" → "x"）
func headerValueOf(line string) string {
	i := strings.Index(line, ":")
	if i <= 0 {
		return ""
	}
	return strings.TrimSpace(line[i+1:])
}

// sanitizeHeaderValue 单行化 header 值：POC payload 里若出现字面 CR/LF，
// 直接写入会伪造出额外请求头/请求体；这里按空格折叠（URL/body 场景不受影响）。
func sanitizeHeaderValue(v string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(v)
}

// buildRawRequest 组原始 HTTP 请求报文（与 POC 扫描 buildRawRequestText 同形）
//
// method/rawURL/body 为**实际要发送**的内容（body 传空串表示无请求体）。
// overrides 用于 POC：命中在 User-Agent/Referer/Host/Cookie/自定义头时，
// 用 sqlmap 的完整 payload 覆盖对应请求头（而不是只在 URL 上加查询串）。
func buildRawRequest(method, rawURL string, mat flowMaterial, body string, overrides ...headerKV) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "GET"
	}
	host, reqURI := "", rawURL
	if u, err := url.Parse(rawURL); err == nil {
		if ru := u.RequestURI(); ru != "" {
			reqURI = ru
		}
		host = u.Host
	}

	// 覆盖表（大小写不敏感）；同时记住 Host/Cookie 是否被显式覆盖。
	ov := make(map[string]headerKV, len(overrides))
	for _, h := range overrides {
		name := strings.TrimSpace(h.Name)
		if name == "" {
			continue
		}
		ov[strings.ToLower(name)] = headerKV{Name: name, Value: h.Value}
	}
	if h, ok := ov["host"]; ok && strings.TrimSpace(h.Value) != "" {
		host = h.Value
	} else {
		// headers 里保留原始 Host（虚拟主机）时优先用它，而不是 URL 的 IP:端口
		for _, line := range strings.Split(mat.Headers, "\n") {
			line = strings.TrimRight(line, "\r")
			if headerNameOf(line) == "host" {
				if v := headerValueOf(line); v != "" {
					host = v
				}
				break
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(method + " " + reqURI + " HTTP/1.1\r\n")
	if host != "" {
		sb.WriteString("Host: " + sanitizeHeaderValue(host) + "\r\n")
	}
	for _, line := range strings.Split(mat.Headers, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		name := headerNameOf(line)
		if _, ok := ov[name]; ok {
			continue // 由 POC 覆盖值替代
		}
		switch name {
		case "host", "cookie", "content-length", "connection":
			continue // 单独还原，避免重复/与实际发送不一致
		}
		sb.WriteString(line + "\r\n")
	}
	// 覆盖头（Host/Cookie/Content-Length/Connection 单独处理）
	for _, h := range overrides {
		switch strings.ToLower(strings.TrimSpace(h.Name)) {
		case "", "host", "cookie", "content-length", "connection":
			continue
		}
		sb.WriteString(strings.TrimSpace(h.Name) + ": " + sanitizeHeaderValue(h.Value) + "\r\n")
	}
	cookie := mat.Cookie
	if h, ok := ov["cookie"]; ok {
		cookie = h.Value
	}
	if cookie != "" {
		sb.WriteString("Cookie: " + sanitizeHeaderValue(cookie) + "\r\n")
	}
	if body != "" {
		sb.WriteString("Content-Length: " + strconv.Itoa(len(body)) + "\r\n")
	}
	sb.WriteString("\r\n")
	if body != "" {
		sb.WriteString(body)
	}
	return sb.String()
}

// payloadTemplateVars sqlmap payload 里的模板占位符 → 可发送的具体值。
//
// 为什么必须替换：sqlmap 存下来的 payload 是**模板**（如 `id=1 AND (SELECT 9909 FROM
// (SELECT(SLEEP([SLEEPTIME])))pbAP)`），直接回放会带着 `[SLEEPTIME]` 这种字面量，
// 既不是可复现的 POC 也测不出时间差。这里给出常用占位符的确定性取值（SLEEP 取 5 秒，
// 与 sqlmap 默认 --time-sec=5 一致，便于人工比对耗时）。未识别的占位符原样保留。
var payloadTemplateVars = map[string]string{
	"[SLEEPTIME]":           "[SLEEPTIME]", // 由 renderPayloadTemplate 特判（用 sleepSecs）
	"[INFERENCE]":           "1",
	"[RANDNUM]":             "9909",
	"[RANDSTR]":             "abcXYZ",
	"[GENERIC_SQL_COMMENT]": "-- -",
	"[DELIMITER_START]":     "",
	"[DELIMITER_STOP]":      "",
}

// sleepSecsForPOC POC 回放用的 SLEEP 秒数（与 sqlmap 默认 --time-sec 对齐）
const sleepSecsForPOC = 5

// renderPayloadTemplate 把 sqlmap 的 payload 模板渲染成**可直接发送**的 payload
func renderPayloadTemplate(payload string) string {
	out := payload
	for k, v := range payloadTemplateVars {
		if k == "[SLEEPTIME]" {
			v = strconv.Itoa(sleepSecsForPOC)
		}
		out = strings.ReplaceAll(out, k, v)
	}
	return out
}

// pocRequest 把 sqlmap 返回的 payload 代入原始请求，得到**可重放的真实 POC**。
//
// 返回 (pocURL, pocBody, headerOverrides, ok)。ok=false 表示该注入位置暂不支持构造。
//
// ★ 各 place 的 payload 形态（2026-10-21 用自带 sqlmap 的 agent.payload 实测）：
//   - GET：完整查询串，如 `id=1 AND (SELECT ...)`；保留历史逻辑，整体替换 RawQuery。
//   - POST / (custom) POST：完整请求体。
//   - URI：**整条 URL**，如 `http://a.com/abc/ccc/1 AND 1=1-- -`
//     （sqlmap 的 URI 注入是把 * 追加到 URL 末尾，payload 经整条 URL 替换得到）。
//     旧实现把它当查询串塞进 RawQuery ⇒ `.../1?http://a.com/...`，是无效 POC。
//   - User-Agent / Referer / Host / Cookie / (custom) HEADER：**完整 header 值**，
//     如 `Mozilla/5.0' AND 1=1-- -`；必须覆盖对应请求头，不能塞 URL/body。
//   - (custom) HEADER 的 parameter 形如 `X-Test #1*`，取第一个 `#` 前的内容作为头名。
func pocRequest(f sqlmapFinding, rawURL string, mat flowMaterial) (string, string, []headerKV, bool) {
	p := renderPayloadTemplate(f.payload)
	if p == "" {
		return "", "", nil, false
	}
	place := strings.ToUpper(strings.TrimSpace(f.place))
	switch place {
	case "GET":
		u, err := url.Parse(rawURL)
		if err != nil {
			return "", "", nil, false
		}
		u.RawQuery = strings.ReplaceAll(p, " ", "%20") // RawQuery 原样拼进请求行
		return u.String(), mat.Body, nil, true
	case "POST", "(CUSTOM) POST":
		return rawURL, p, nil, true
	case "URI":
		return pocURIFromPayload(p, rawURL), mat.Body, nil, true
	case "USER-AGENT", "REFERER", "HOST":
		return rawURL, mat.Body, []headerKV{{Name: placeHeaderName(place), Value: p}}, true
	case "COOKIE":
		return rawURL, mat.Body, []headerKV{{Name: "Cookie", Value: p}}, true
	case "(CUSTOM) HEADER":
		name := customHeaderName(f.param)
		if name == "" {
			return "", "", nil, false
		}
		return rawURL, mat.Body, []headerKV{{Name: name, Value: p}}, true
	}
	return "", "", nil, false
}

// pocURIFromPayload 把 URI 注入 payload 还原成绝对 URL。
//
// 正常形态是完整 URL（sqlmap agent.payload 对 URI 返回整条 URL）；
// 兼容 `/path` 与"仅后缀"两种异常形态，避免直接丢 POC。
func pocURIFromPayload(payload, base string) string {
	p := strings.TrimSpace(payload)
	if hasScheme(p) {
		return p
	}
	if strings.HasPrefix(p, "/") {
		if u, err := url.Parse(base); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host + p
		}
		return p
	}
	return base + p
}

// placeHeaderName sqlmap 的 place → 标准 HTTP 头名
func placeHeaderName(place string) string {
	switch strings.ToUpper(strings.TrimSpace(place)) {
	case "USER-AGENT":
		return "User-Agent"
	case "REFERER":
		return "Referer"
	case "HOST":
		return "Host"
	}
	return strings.TrimSpace(place)
}

// customHeaderName 从 sqlmap 的 custom header parameter（如 `X-Test #1*`）取真实头名
func customHeaderName(param string) string {
	s := strings.TrimSpace(param)
	if i := strings.Index(s, " #"); i > 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "#"); i > 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// setHeaderCI 大小写不敏感地设置请求头（先删同名旧值，避免重复头）
func setHeaderCI(headers map[string]string, name, value string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	for k := range headers {
		if strings.EqualFold(k, name) {
			delete(headers, k)
		}
	}
	headers[name] = value
}

// httpReplayOnce 经任务代理回放一次请求并取回响应原文（取证）。
//
// overrides：POC 需要覆盖的请求头（User-Agent/Referer/Host/Cookie/自定义头）。
// Host 从 headers["Host"] 传给宿主，由 app_http_replay 设置到 http.Request.Host；
// 这样虚拟主机和 Host 注入的 POC 才能回放到"原始目标"而不是 URL 里的 IP。
func httpReplayOnce(st *pluginState, method, rawURL, body string, mat flowMaterial, overrides ...headerKV) (replayResponse, error) {
	headers := map[string]string{}
	for _, line := range strings.Split(mat.Headers, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		name := headerNameOf(line)
		switch name {
		case "", "content-length", "connection":
			continue
		}
		rawName := strings.TrimSpace(line[:strings.Index(line, ":")])
		setHeaderCI(headers, rawName, headerValueOf(line))
	}
	if mat.Cookie != "" {
		setHeaderCI(headers, "Cookie", mat.Cookie)
	}
	for _, h := range overrides {
		setHeaderCI(headers, h.Name, sanitizeHeaderValue(h.Value))
	}
	req := map[string]any{
		"method":          strings.ToUpper(strings.TrimSpace(method)),
		"url":             rawURL,
		"headers":         headers,
		"captureResponse": true,
		"timeoutMs":       evidenceReplayTimeoutMs,
	}
	if body != "" {
		req["body"] = body
	}
	if st.Proxy != "" {
		req["proxy"] = st.Proxy
	}
	reqJSON, _ := json.Marshal(req)
	raw := callHost(hostHTTPReplay, string(reqJSON))
	var resp replayResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return resp, fmt.Errorf("解析重放应答失败: %v", err)
	}
	if resp.Error != "" {
		return resp, fmt.Errorf("%s", resp.Error)
	}
	return resp, nil
}

// evidenceReplayTimeoutMs 取证回放超时：时间盲注要等 SLEEP(5)，留足余量（宿主上限 30s）
const evidenceReplayTimeoutMs = 20000

// buildBaselineEvidence 构造"原始请求"证据包（同一 URL 的多个命中点共用，只回放一次）
func buildBaselineEvidence(st *pluginState, it inflightTask) requestData {
	mat := materialFromOptions(it.Data)
	pkt := requestData{
		RequestID:   "req-" + randomHex8(),
		Index:       0,
		RequestData: buildRawRequest(it.Method, it.URL, mat, mat.Body),
		SourceTag:   "poc",
	}
	if !st.CaptureEvidence {
		return pkt
	}
	resp, err := httpReplayOnce(st, it.Method, it.URL, mat.Body, mat)
	if err != nil {
		logf("证据回放（原始请求）失败: %s %s: %v", it.Method, it.URL, err)
		return pkt
	}
	pkt.ResponseData = resp.Response
	pkt.TimeMs = resp.TimeMs
	return pkt
}

// buildPOCEvidence 构造"按命中 payload 构造的 POC"证据包（占位符已渲染，可直接重放）
//
// 返回 (证据包, 是否构造成功)。payload 为空或注入位置暂不支持时返回 false
// ——此时漏洞仍会上报，只是不带 POC 组（描述里会说明）。
func buildPOCEvidence(st *pluginState, it inflightTask, f sqlmapFinding, index int) (requestData, bool) {
	mat := materialFromOptions(it.Data)
	pocURL, pocBody, overrides, ok := pocRequest(f, it.URL, mat)
	if !ok {
		return requestData{}, false
	}
	pkt := requestData{
		RequestID:   "req-" + randomHex8(),
		Index:       index,
		RequestData: buildRawRequest(it.Method, pocURL, mat, pocBody, overrides...),
		SourceTag:   "poc",
	}
	if !st.CaptureEvidence {
		return pkt, true
	}
	resp, err := httpReplayOnce(st, it.Method, pocURL, pocBody, mat, overrides...)
	if err != nil {
		logf("证据回放（POC payload）失败: %s %s: %v", it.Method, pocURL, err)
		return pkt, true
	}
	pkt.ResponseData = resp.Response
	pkt.TimeMs = resp.TimeMs
	return pkt, true
}

// vulnHashOf 漏洞去重哈希：**必须把注入点参数与命中技术算进去**。
//
// 为什么不能只用 method+url（2026-10-15 修）：`scan_vuln_result` 以 (TaskIde,VulnHash) 为唯一键，
// 且 `GetVulnGlobalState` 还按 VulnHash 做**全局跨任务**去重
// （TestSecController/DBSQL/DbService/ScanVulnResult.go:21-33、:145-148）。
// 旧口径同一 URL 只有一个哈希 ⇒ 同一个 URL 上先报的注入点会被后报的顶掉
// （`data` 里一条 URL 常同时命中 time-based blind / UNION 等多个技术），
// 且不同任务对同一 URL 的发现会被判成"同一条漏洞"。
func vulnHashOf(method, targetURL, param, title string) string {
	sum := sha1.Sum([]byte(strings.ToUpper(method) + " " + targetURL + " " + param + " " + title))
	return "sqlmap-" + hex.EncodeToString(sum[:8])
}

func randomHex8() string {
	return fmt.Sprintf("%08x%08x", time.Now().UnixNano(), time.Now().UnixNano()<<17)
}

// injectionLocationCN 把 sqlmap 的 place/parameter 翻成人能看懂的注入位置（中文）。
// ★ 不再把 URI 的 `#1*` 叫"参数"：它是 URL 路径注入标记，不是查询参数；
//
//	User-Agent/Referer/Host 的 parameter 与 place 相同，也不重复输出两遍。
func injectionLocationCN(f sqlmapFinding) string {
	pl := strings.ToUpper(strings.TrimSpace(f.place))
	switch pl {
	case "URI":
		s := "注入位置: URL 路径（路径本身可注入，不是查询参数）"
		if strings.TrimSpace(f.param) != "" {
			s += "（sqlmap 标记: " + f.param + "）"
		}
		return s
	case "USER-AGENT", "REFERER", "HOST":
		return "注入位置: 请求头 " + placeHeaderName(pl)
	case "(CUSTOM) HEADER":
		return "注入位置: 请求头 " + customHeaderName(f.param)
	case "COOKIE":
		if strings.TrimSpace(f.param) != "" {
			return "注入位置: Cookie 参数: " + f.param
		}
		return "注入位置: Cookie"
	case "GET":
		if strings.TrimSpace(f.param) != "" {
			return "注入位置: GET 参数: " + f.param
		}
		return "注入位置: GET 参数"
	case "POST":
		if strings.TrimSpace(f.param) != "" {
			return "注入位置: POST 参数: " + f.param
		}
		return "注入位置: POST 参数"
	case "(CUSTOM) POST":
		return "注入位置: POST 请求体"
	}
	if strings.TrimSpace(f.place) == "" && strings.TrimSpace(f.param) == "" {
		return ""
	}
	if strings.TrimSpace(f.param) != "" {
		return "注入位置: " + f.place + " 参数: " + f.param
	}
	return "注入位置: " + f.place
}

// injectionLocationEN injectionLocationCN 的英文版（同一口径）
func injectionLocationEN(f sqlmapFinding) string {
	pl := strings.ToUpper(strings.TrimSpace(f.place))
	switch pl {
	case "URI":
		s := "Injection point: URL path (the path itself is injectable, not a query parameter)"
		if strings.TrimSpace(f.param) != "" {
			s += " (sqlmap marker: " + f.param + ")"
		}
		return s
	case "USER-AGENT", "REFERER", "HOST":
		return "Injection point: request header " + placeHeaderName(pl)
	case "(CUSTOM) HEADER":
		return "Injection point: request header " + customHeaderName(f.param)
	case "COOKIE":
		if strings.TrimSpace(f.param) != "" {
			return "Injection point: Cookie parameter: " + f.param
		}
		return "Injection point: Cookie"
	case "GET":
		if strings.TrimSpace(f.param) != "" {
			return "Injection point: GET parameter: " + f.param
		}
		return "Injection point: GET parameter"
	case "POST":
		if strings.TrimSpace(f.param) != "" {
			return "Injection point: POST parameter: " + f.param
		}
		return "Injection point: POST parameter"
	case "(CUSTOM) POST":
		return "Injection point: POST body"
	}
	if strings.TrimSpace(f.place) == "" && strings.TrimSpace(f.param) == "" {
		return ""
	}
	if strings.TrimSpace(f.param) != "" {
		return "Injection point: " + f.place + " parameter: " + f.param
	}
	return "Injection point: " + f.place
}

// reportFinding 一条注入发现 → SaveScanVuln
//
// 多语言（2026-09-27）：插件自己写的文案（漏洞名/修复建议/字段标签）中英各出一份，
// 随明细的 Languages 快照入库；GUI 按查看者界面语言渲染，英文界面不再显示中文漏洞名。
// sqlmap 返回的 title/payload/dbms 是引擎原文（语言无关），两种语言共用。
//
// pkts 证据数据包组（2026-10-15 新增，见 CLAUDE.md 3.659）：第 1 组=原始请求与响应，
// 第 2 组=按命中 payload 构造的 POC 请求与响应（含耗时）。为空时退回"只有 URL 一行"的旧形态。
func reportFinding(taskIde, targetURL, method, title, payload string, f sqlmapFinding, pkts []requestData) {
	rank := "3" // SQL 注入按高危处理
	ts := time.Now().Format("2006-01-02 15:04:05")

	buildDesc := func(locationLine, dbmsLabel, foundLabel string) string {
		d := fmt.Sprintf("[sqlmap] %s", title)
		if locationLine != "" {
			d += "\n" + locationLine
		}
		if f.dbms != "" {
			d += "\n" + dbmsLabel + ": " + f.dbms
		}
		d += "\n" + foundLabel + ": " + ts
		if payload != "" {
			d += "\npayload: " + payload
		}
		return d
	}
	const (
		cnName = "SQL 注入 (sqlmap)"
		enName = "SQL Injection (sqlmap)"
		cnFix  = "使用参数化查询/预编译语句，对用户输入做白名单校验与类型强转。"
		enFix  = "Use parameterized queries / prepared statements, and validate + type-cast user input against an allowlist."
	)
	descCN := buildDesc(injectionLocationCN(f), "数据库", "发现时间")
	descEN := buildDesc(injectionLocationEN(f), "DBMS", "Found at")
	// 证据说明（与数据包组一一对应）：按**实际组数**写，不能只有 1 组还宣称有第 2 组 POC
	switch {
	case len(pkts) >= 2:
		descCN += fmt.Sprintf("\n证据: 请求/响应共 %d 组（第 1 组为原始请求，第 2 组为按 payload 构造的 POC；耗时见数据包信息栏）", len(pkts))
		descEN += fmt.Sprintf("\nEvidence: %d request/response pair(s) (1st = original request, 2nd = POC built from the payload; see the packet footer for timings)", len(pkts))
	case len(pkts) == 1:
		if payload == "" {
			descCN += "\n证据: 仅 1 组原始请求（sqlmap 未返回 payload，无法构造 POC）"
			descEN += "\nEvidence: only 1 original request (sqlmap returned no payload, so no POC could be built)"
		} else {
			descCN += "\n证据: 仅 1 组原始请求（该注入位置暂不支持构造 POC）"
			descEN += "\nEvidence: only 1 original request (POC construction is not supported for this injection point yet)"
		}
	}
	if len(pkts) == 0 {
		pkts = []requestData{{
			RequestID:   "req-" + randomHex8(),
			Index:       0,
			RequestData: fmt.Sprintf("%s %s", method, targetURL),
			SourceTag:   "poc",
		}}
	}

	vuln := vulnerabilityDetail{
		VulnIde:           "vuln-" + randomHex8(),
		TaskIde:           taskIde,
		VulnHash:          vulnHashOf(method, targetURL, f.param, title),
		VulnID:            "sqlmap",
		VulnName:          cnName,
		Rank:              rank,
		CurrentRank:       rank,
		URL:               targetURL,
		HttpMethod:        method,
		IssueDescription:  descCN,
		FixRecommendation: cnFix,
		HitPayload:        payload,
		DefaultLanguage:   "cn",
		Languages: map[string]vulnLangText{
			"cn": {Name: cnName, Description: descCN, Solution: cnFix},
			"en": {Name: enName, Description: descEN, Solution: enFix},
		},
		Requests: pkts,
	}
	b, _ := json.Marshal(vuln)
	hostSendTcpJson("scan", "SaveScanVuln", "", "", "SaveScanVuln", string(b))
}

// sqlmapFinding 从 /scan/<id>/data 解析出的一条注入发现（title/payload/dbms 为引擎原文，语言无关）
type sqlmapFinding struct {
	title   string
	payload string
	place   string
	param   string
	dbms    string
	detail  string // 供日志使用的单语言摘要（中文）
}

// contentTypeTechniques sqlmap 的数据条目类型：注入点数据（tools/sqlmap/lib/core/enums.py 的
// CONTENT_TYPE.TECHNIQUES = 1；TARGET=0、DBMS_FINGERPRINT=2）
const contentTypeTechniques = 1

// extractFindings 从 /scan/<id>/data 应答里解析出全部注入点。
//
// ⚠️ 2026-10-15 第二次修（**联机复现**才拿到铁证，见 CLAUDE.md 3.655）：
// 上一版按"wrapper 的 value 是 JSON 数组"解析，仍然一条都取不到。真机上把 sqlmapapi 拉起来
// 复现同一个 URL、直接查它的 IPC 数据库，**value 的真实内容是这样一个字符串**：
//
//	"[{'place': 'GET', 'parameter': 'id', 'ptype': 1, 'prefix': '', 'suffix': '',
//	  'clause': [1, 2, 3, 8, 9], 'notes': [],
//	  'data': {5: {'title': 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)',
//	               'payload': 'id=1 AND (SELECT 9909 FROM (SELECT(SLEEP([SLEEPTIME])))pbAP)',
//	               'where': 1, 'vector': 'AND (SELECT ...)', 'comment': '',
//	               'templatePayload': None, 'matchRatio': None, 'trueCode': 200, 'falseCode': None}},
//	  'conf': {...}, 'dbms': 'MySQL', 'dbms_version': ['>= 5.0.12'], 'os': None}]"
//
// 即：**value 是字符串，内容是 injections 的 Python repr**（单引号字符串、None/True/False、
// 字典整数键 {5:...}、元组 vector——全都不是合法 JSON）。它来自 sqlmap 的
// `Dump._write` → `jsonize(<已是字符串的 text>)`（lib/core/dump.py:73-86 与
// lib/utils/api.py 的 StdDbOut.write：IN_PROGRESS 那支还会把旧值 str() 后与本次内容拼接）。
// 所以：**按 JSON 解析永远拿不到注入** ⇒ findings 恒 0 ⇒ 漏洞一条都报不出来。
//
// 本函数因此走"双路解析"：JSON 优先（别的版本确实存 JSON），失败退回 Python 字面量；
// 两条都拿不到就交给 extractFindingsFromLog（/scan/<id>/log 的"… appears to be '…' injectable"）。
func extractFindings(resp map[string]any) []sqlmapFinding {
	out := make([]sqlmapFinding, 0, 4)
	seen := make(map[string]bool, 4)
	rawList, _ := resp["data"].([]any)
	for _, entry := range rawList {
		entryMap, _ := entry.(map[string]any)
		if contentTypeOf(entryMap) != contentTypeTechniques {
			continue // 只要注入点数据（TARGET/DBMS 等条目跳过）
		}
		value := decodeSqlmapValue(entryMap["value"])
		collectFindings(value, seen, &out)
	}
	return out
}

// decodeSqlmapValue 把 /scan/<id>/data 的 value 解码成可遍历的结构。
//
// value 可能是：① 已经是列表/字典（JSON 版 sqlmap）；② 字符串，内容是 JSON；③ 字符串，
// 内容是 Python 字面量（本版本实测，见 extractFindings 注释）。②③ 都要能解出东西来。
func decodeSqlmapValue(raw any) any {
	switch v := raw.(type) {
	case []any, map[string]any:
		return v // ①
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		var parsed any
		if json.Unmarshal([]byte(s), &parsed) == nil {
			return parsed // ②
		}
		if parsed, ok := pyLiteral(s); ok {
			return parsed // ③
		}
		return nil
	}
	return nil
}

// collectFindings 从"已解码"的值里挑出注入点。
//
// 兼容两种形态（不同 sqlmap 版本/不同 dump 路径都出现过）：
//   - 现代形态：注入对象带 place/parameter/dbms，`data` 是 **{clause: {title,payload}} 字典**；
//   - 旧形态：`data` 是数组，每项自带 title/payload（旧实现假设的那种）。
//
// 多注入点（同一 URL 命中多种技术）逐条产出；按 place+param+title 去重。
func collectFindings(v any, seen map[string]bool, out *[]sqlmapFinding) {
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			collectFindings(item, seen, out)
		}
	case map[string]any:
		place := strOf(t["place"])
		param := strOf(t["parameter"])
		dbms := strOf(t["dbms"])
		switch dd := t["data"].(type) {
		case map[string]any: // {clause: {title,payload,...}}
			for _, clause := range sortedClauseKeys(dd) {
				pMap, _ := dd[clause].(map[string]any)
				addFinding(pMap, place, param, dbms, seen, out)
			}
		case []any: // [{title,payload,...}, ...]（旧形态）
			for _, item := range dd {
				pMap, _ := item.(map[string]any)
				addFinding(pMap, place, param, dbms, seen, out)
			}
		default:
			// 注入对象自身就带 title（极旧/未来形态）：试一次
			addFinding(t, place, param, dbms, seen, out)
		}
	}
}

// addFinding 从一条 payload 描述里取 title/payload，去重后追加
func addFinding(pMap map[string]any, place, param, dbms string, seen map[string]bool, out *[]sqlmapFinding) {
	if pMap == nil {
		return
	}
	title := strOf(pMap["title"])
	if title == "" {
		return
	}
	key := place + "|" + param + "|" + title
	if seen[key] {
		return // 同一注入点的同一技术只报一次
	}
	seen[key] = true
	detail := fmt.Sprintf("注入点: %s 参数: %s", place, param)
	if dbms != "" {
		detail += " 数据库: " + dbms
	}
	*out = append(*out, sqlmapFinding{
		title: title, payload: strOf(pMap["payload"]), place: place, param: param, dbms: dbms, detail: detail,
	})
}

// strOf 宽松取字符串（number/bool 也转，避免类型抖动导致字段丢失）
func strOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

// ---- `/scan/<id>/log` 兜底 ----
//
// 实测（2026-10-15 联机复现）：sqlmapapi 的 `/scan/<id>/log` 返回**结构化日志**
// `{"success":true,"log":[{"time","level","message"}]}`，其中确认注入那一行是
//
//	GET parameter 'id' appears to be 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)' injectable
//
// 还有一行 `the back-end DBMS is MySQL`。这比 data 里的 repr 稳定得多（是 sqlmap 自己的报告文案），
// 所以当 data 解析不出任何东西时用它兜底 —— 宁可 payload 为空，也不能把注入漏掉。
const (
	logInjectionMarker = "appears to be '"
	logInjectionSuffix = "' injectable"
	logParamMarker     = " parameter '"
	logDBMSMarker      = "the back-end DBMS is "
)

// extractFindingsFromLog 从 /scan/<id>/log 应答里解析注入点（兜底路径）
func extractFindingsFromLog(resp map[string]any) []sqlmapFinding {
	out := make([]sqlmapFinding, 0, 4)
	entries, _ := resp["log"].([]any)
	dbms := ""
	for _, e := range entries {
		eMap, _ := e.(map[string]any)
		msg := strOf(eMap["message"])
		if strings.Contains(msg, logDBMSMarker) {
			// 例：the back-end DBMS is MySQL（也可能是 "the back-end DBMS is MySQL >= 5.0.12"）
			dbms = strings.TrimSpace(msg[strings.Index(msg, logDBMSMarker)+len(logDBMSMarker):])
		}
		if !strings.Contains(msg, logInjectionMarker) || !strings.Contains(msg, logInjectionSuffix) {
			continue
		}
		// 例：GET parameter 'id' appears to be 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)' injectable
		place, param := "", ""
		if i := strings.Index(msg, logParamMarker); i > 0 {
			place = strings.TrimSpace(msg[:i])
			rest := msg[i+len(logParamMarker):]
			if j := strings.Index(rest, "'"); j >= 0 {
				param = rest[:j]
			}
		}
		title := ""
		if i := strings.Index(msg, logInjectionMarker); i >= 0 {
			rest := msg[i+len(logInjectionMarker):]
			if j := strings.Index(rest, logInjectionSuffix); j >= 0 {
				title = rest[:j]
			}
		}
		if title == "" && param == "" {
			continue
		}
		detail := fmt.Sprintf("注入点: %s 参数: %s", place, param)
		if dbms != "" {
			detail += " 数据库: " + dbms
		}
		out = append(out, sqlmapFinding{title: title, place: place, param: param, dbms: dbms, detail: detail})
	}
	return out
}

// contentTypeOf 取数据条目的 content_type（scan_data 把列名 content_type 输出成 `type`）
func contentTypeOf(entry map[string]any) int {
	switch v := entry["type"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return -1
}

// sortedClauseKeys 字典键稳定排序（clause 是 "1"/"5"/"6" 这类数字串；map 遍历顺序随机，
// 不排序会导致同一次扫描上报顺序抖动）
func sortedClauseKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ni, ei := strconv.Atoi(keys[i])
		nj, ej := strconv.Atoi(keys[j])
		if ei == nil && ej == nil {
			return ni < nj
		}
		return keys[i] < keys[j]
	})
	return keys
}

// ============================================================================
// Python 字面量解析（sqlmap 的 /data 返回的是 Python repr，不是 JSON）
// ============================================================================

// pyLiteral 解析一段 Python 字面量文本，返回其值。
//
// 容错（现场数据就是这么脏）：
//   - 允许 `[`/`{` 之前有杂散前缀（sqlmapapi 的 IN_PROGRESS 分支把旧值 str() 后拼接，
//     前缀可能是 `[..]: ` 之类）；
//   - 只要求"第一个完整值"能解析，不要求整串合法；
//   - 元组 `(...)` 当列表处理；字典键统一转字符串（与 JSON 口径一致，`{5: ...}` ⇒ `"5"`）。
func pyLiteral(s string) (any, bool) {
	start := strings.IndexAny(s, "[{")
	if start < 0 {
		return nil, false
	}
	p := &pyParser{src: s, pos: start}
	v, err := p.value()
	if err != nil {
		return nil, false
	}
	return v, true
}

type pyParser struct {
	src string
	pos int
}

func (p *pyParser) skipSpace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t' || p.src[p.pos] == '\n' || p.src[p.pos] == '\r') {
		p.pos++
	}
}

func (p *pyParser) value() (any, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("意外结束")
	}
	switch c := p.src[p.pos]; {
	case c == '[':
		return p.list('[', ']')
	case c == '(':
		return p.list('(', ')') // 元组按列表处理
	case c == '{':
		return p.dict()
	case c == '\'' || c == '"':
		return p.str(c)
	default:
		return p.atom()
	}
}

func (p *pyParser) list(open, close byte) (any, error) {
	p.pos++ // 跳过开符号
	out := make([]any, 0, 4)
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("列表未闭合")
		}
		if p.src[p.pos] == close {
			p.pos++
			return out, nil
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.skipSpace()
		if p.pos < len(p.src) && p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.pos < len(p.src) && p.src[p.pos] == close {
			p.pos++
			return out, nil
		}
		return nil, fmt.Errorf("列表中缺少逗号/结束符")
	}
}

func (p *pyParser) dict() (any, error) {
	p.pos++ // 跳过 {
	out := make(map[string]any, 4)
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("字典未闭合")
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return out, nil
		}
		k, err := p.value() // 键：字符串/整数/元组都可能
		if err != nil {
			return nil, err
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ':' {
			return nil, fmt.Errorf("字典键后缺少冒号")
		}
		p.pos++
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out[keyOf(k)] = v
		p.skipSpace()
		if p.pos < len(p.src) && p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.pos < len(p.src) && p.src[p.pos] == '}' {
			p.pos++
			return out, nil
		}
		return nil, fmt.Errorf("字典中缺少逗号/结束符")
	}
}

// str 解析 '...' / "..."，处理反斜杠转义（\\ \' \" \n \r \t \xNN \uNNNN \UNNNNNNNN）
func (p *pyParser) str(quote byte) (any, error) {
	p.pos++ // 跳过引号
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == '\\' {
			p.pos++
			if p.pos >= len(p.src) {
				break
			}
			switch e := p.src[p.pos]; e {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'x':
				if p.pos+2 < len(p.src) {
					if n, err := strconv.ParseUint(p.src[p.pos+1:p.pos+3], 16, 8); err == nil {
						b.WriteByte(byte(n))
						p.pos += 2
					}
				}
			case 'u', 'U':
				width := 4
				if e == 'U' {
					width = 8
				}
				if p.pos+width < len(p.src) {
					if n, err := strconv.ParseUint(p.src[p.pos+1:p.pos+1+width], 16, 32); err == nil {
						b.WriteRune(rune(n))
						p.pos += width
					}
				}
			default:
				b.WriteByte(e) // \\ \' \" 及未知转义：原样取字符
			}
			p.pos++
			continue
		}
		if c == quote {
			p.pos++
			return b.String(), nil
		}
		b.WriteByte(c)
		p.pos++
	}
	return nil, fmt.Errorf("字符串未闭合")
}

// atom 解析 None/True/False/数字/裸标识符
func (p *pyParser) atom() (any, error) {
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '+' || c == '_' ||
			(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			p.pos++
			continue
		}
		break
	}
	tok := p.src[start:p.pos]
	switch tok {
	case "None":
		return nil, nil
	case "True":
		return true, nil
	case "False":
		return false, nil
	case "":
		return nil, fmt.Errorf("空标记")
	}
	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		return float64(n), nil
	}
	if f, err := strconv.ParseFloat(tok, 64); err == nil {
		return f, nil
	}
	return tok, nil // 裸标识符（如 set()/dict() 之类）按字符串收着，不报错
}

// keyOf 字典键统一成字符串（JSON 语义；Python 里 {5: ...} 的 5 与 "5" 等价）
func keyOf(k any) string {
	switch t := k.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "True"
		}
		return "False"
	case nil:
		return "None"
	}
	return fmt.Sprintf("%v", k)
}

// ---- 核心业务 ----

// pushRecent 记录最近任务状态（最新在前，截断 20 条；带归属任务与完成时间）
func pushRecent(st *pluginState, url, status string) {
	st.Recent = append([]taskBrief{{
		URL: url, Status: status, Task: st.TaskIde, At: time.Now().Unix(),
	}}, st.Recent...)
	if len(st.Recent) > 20 {
		st.Recent = st.Recent[:20]
	}
}

// lastReportUnix 上次状态上报时间（节流 3 秒，0=立即）
var lastReportUnix int64

// reportStatus 把运行状态快照上报控制器（通用 PluginStatusReport 接口，GUI 插件页轮询渲染）
func reportStatus(st *pluginState, force bool) {
	if st == nil {
		return
	}
	now := time.Now().Unix()
	if !force && now-lastReportUnix < 3 {
		return
	}
	lastReportUnix = now
	// 正在检测清单（含**归属任务**）：用户要求面板能看到"哪些 URL 正在检测、属于哪个任务"。
	// 任务级状态里 Tasks 就是"已提交、还没收割"的包，逐条带上 url/method/任务 + 已跑时长。
	runningList := make([]map[string]any, 0, len(st.Tasks))
	now2 := time.Now().Unix()
	for _, it := range st.Tasks {
		elapsed := int64(0)
		if it.Started > 0 {
			elapsed = (now2 - it.Started) * 1000 // 毫秒
		}
		runningList = append(runningList, map[string]any{
			"url": it.URL, "method": it.Method, "task": st.TaskIde, "taskName": st.TaskName, "elapsedMs": elapsed,
		})
	}
	totals := loadTotals()
	// 顶层必须是 pluginId/nodeUuid/data 三件套：控制器按 pluginId+nodeUuid 归属与路由，
	// data 是插件自定义状态体（PluginStatus.go 里 len(data)==0 同样静默丢弃）；
	// 缺任一字段该次上报即无效 —— 2026-09-27 修复（此前「运行状况」页恒空）。
	// 与 plugin-exttools 的 reportStatus 同构；业务字段全部收进 data，GUI 插件页按 nd.data.xxx 取。
	pluginID, nodeUUID := "", ""
	if info := fetchNodeInfo(); info != nil {
		pluginID = info.PluginID
		nodeUUID = info.UUID
	}
	if pluginID == "" || nodeUUID == "" {
		return // 拿不到节点身份就跳过：发出去也会被控制器按无效丢弃
	}
	// 最近任务（2026-10-22）：补齐节点与完成时间，GUI 用表格展示（状态/URL/归属任务/节点/时间）。
	// 节点身份来自本次上报的 nodeUUID（同一节点的状态文件都在本机）。
	recentOut := make([]map[string]any, 0, len(st.Recent))
	for _, r := range st.Recent {
		recentOut = append(recentOut, map[string]any{
			"url": r.URL, "status": r.Status, "task": r.Task, "at": r.At, "node": nodeUUID,
		})
	}
	inner, _ := json.Marshal(map[string]any{
		"port": st.Port,
		// 程序运行状态（2026-10-21）：GUI 顶部状态灯与错误详情直接读这几个字段；
		// 控制器会把整条快照持久化，GUI/控制器重启后仍能看到最后一次状态。
		"procState":      st.ProcState,
		"procError":      st.ProcError,
		"procPid":        st.ProcPid,
		"procReady":      st.ProcReady,
		"failReason":     st.FailReason,
		"taskIde":        st.TaskIde,        // 当前任务（面板归属用）
		"taskName":       st.TaskName,       //
		"running":        len(st.Tasks),     // 当前任务：检测中
		"pending":        len(st.Pending),   // 当前任务：待提交（不丢包：满即扩容）
		"abandoned":      st.Abandoned,      // 超时失联停止跟踪数（sqlmapapi 稳定性观测）
		"queueCap":       st.QueueCap,       // 当前队列容量（占满自动翻倍）
		"skippedStatic":  st.SkippedStatic,  // 本次任务：静态资源跳过数（不提交、不是失败）
		"maxConcurrent":  st.MaxConcurrent,  // 当前执行位（自适应降并发后会变小；0=暂停提交）
		"throttlePaused": st.ThrottlePaused, // 任务侧要求暂停提交（降并发冷却/挂起）
		// ↓ 以下四项是**实时累计** = 历史已收口任务（data/sqlmap-totals.json）+ 本任务实时量。
		//   2026-10-21 修（真机报障）：totals 只在任务 close 阶段累加；若顶层只报 totals，任务
		//   运行中「检测中」已有值（tasks），而「累计提交/已完成/发现注入」恒为 0 —— 现场快照
		//   正是 top-level submitted=0/done=0/findings=0 而 task.submitted=63/done=61/findings=9，
		//   与「最近任务」里一排 succeeded 自相矛盾。加上 st.* 后随提交/收割实时跳动。
		//   ⚠️ close 阶段必须**先上报再并入 totals**，否则这里会重复计数（见 应用_OnTaskEnd）。
		"submitted": totals.Submitted + st.Submitted,
		"done":      totals.Done + st.Done,
		"findings":  totals.Findings + st.Findings,
		"failed":    totals.Failed + st.Failed,
		// 历史已收口任务的累计（不含本任务）：面板/诊断需要区分"本次/历史"时可用。
		"totals": map[string]any{
			"submitted": totals.Submitted, "done": totals.Done,
			"findings": totals.Findings, "failed": totals.Failed, "tasks": totals.Tasks,
		},
		// 本次任务自身的量（面板想区分"本次/累计"时用）
		"task": map[string]any{
			"ide": st.TaskIde, "name": st.TaskName,
			"running": len(st.Tasks), "pending": len(st.Pending),
			"submitted": st.Submitted, "done": st.Done, "findings": st.Findings, "failed": st.Failed,
			"skippedStatic": st.SkippedStatic,
		},
		"runningList": runningList,
		"recent":      recentOut,
	})
	data, _ := json.Marshal(map[string]any{
		"pluginId": pluginID,
		"nodeUuid": nodeUUID,
		"data":     json.RawMessage(inner),
	})
	hostSendTcpJson("scan", "PluginStatusReport", "", "", "PluginStatusReport", string(data))
}

// scanOutcome 判定 /scan/<id>/status 的应答：引擎是否已结束、是否算失败、失败原因。
//
// ⚠️ 2026-10-15 修（真机"一个漏洞都没报出来 + 任务迟迟不收口"的根因之一）：
// 自带 sqlmap 的 `/scan/<id>/status` **只返回 running / terminated / not running**
// （tools/sqlmap/lib/utils/api.py:557-577），成功与否要看同应答里的 `returncode`（0=成功）。
// 旧实现只认 "succeeded"/"failed" —— 这两个值 sqlmapapi **从不返回** ⇒ 每个包都被判成
// "仍在跑"、永远不收割：真机实测 664 次 status 轮询、**0 次** data 拉取，
// `已完成`/`发现注入` 恒为 0；而已结束的任务不离开执行队列 ⇒ drain 永远排不空、
// 执行位永远占满（后续数据包再也提交不上去）、任务迟迟不收口（宿主每 2 秒一轮、上限 30 分钟）。
//
// 返回：(是否已结束, 是否失败, 失败原因)。结束与否**不再依赖未知状态**：terminated /
// not running / 应答里没有 status 都算结束，按 data 里有什么算什么（sqlmap 边扫边落库，
// 部分结果同样应当上报）。
func scanOutcome(resp map[string]any) (bool, bool, string) {
	if ok, isBool := resp["success"].(bool); isBool && !ok {
		// 任务 id 在 sqlmapapi 里已不存在：多半是实例被重启过（IPC 数据库随之重建）。
		// 结果回收不回来，但包确实提交过 —— 判"失败"让它照常离开执行队列、并在任务日志里
		// 留下原因，而不是永远占着执行位（旧实现"永远运行中"就是这么来的）。
		msg, _ := resp["message"].(string)
		if strings.TrimSpace(msg) == "" {
			msg = "任务不在 sqlmapapi 中"
		}
		return true, true, "任务已失联: " + msg
	}
	status, _ := resp["status"].(string)
	if strings.EqualFold(strings.TrimSpace(status), "running") {
		return false, false, "" // 仍在跑
	}
	if rc, ok := returncodeOf(resp); ok && rc != 0 {
		return true, true, fmt.Sprintf("sqlmap 退出码 %d（引擎状态 %s）", rc, status)
	}
	return true, false, ""
}

// returncodeOf 取 returncode（sqlmapapi 输出的是 JSON 数字；字符串/缺失都不算数）
func returncodeOf(resp map[string]any) (int, bool) {
	switch v := resp["returncode"].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n, true
		}
	}
	return 0, false
}

// harvestOnce 收割已完成（或超时）的 sqlmap 任务，返回本轮收割条数
func harvestOnce(st *pluginState, max int) int {
	collected := 0
	remaining := st.Tasks[:0]
	for _, it := range st.Tasks {
		if collected >= max {
			remaining = append(remaining, it)
			continue
		}
		stResp, err := apiRequest(st, "GET", "/scan/"+it.ID+"/status", nil)
		if err != nil {
			// 连接失败等网络抖动：保留待下轮（但超过 taskTimeout 的直接放弃）
			if time.Now().Unix()-it.Started > int64(st.TaskTimeout+120) {
				_, _ = apiRequest(st, "GET", "/task/"+it.ID+"/delete", nil)
				// 用词说明（2026-10-15）：这是"sqlmapapi 失联/超时，停止跟踪这一个已提交的任务"，
				// **不是丢弃数据包**（包早已提交给 sqlmap）；单独计数便于观测 sqlmapapi 稳定性。
				st.Abandoned++
				logf("sqlmap 任务超时失联，停止跟踪（该包已提交过，无法回收结果）: %s %s", it.Method, it.URL)
				collected++
				continue
			}
			remaining = append(remaining, it)
			continue
		}
		finished, failed, why := scanOutcome(stResp)
		if !finished {
			remaining = append(remaining, it) // 仍在跑
			continue
		}
		collected++
		st.Done++ // 引擎已结束（成功或失败）都算这个包的检测做完了：面板「已完成」据此计数
		if failed {
			pushRecent(st, it.URL, "failed")
			logf("sqlmap 检测失败: %s %s（%s）", it.Method, it.URL, why)
			_, _ = apiRequest(st, "GET", "/task/"+it.ID+"/delete", nil)
			continue
		}
		pushRecent(st, it.URL, "succeeded")
		data, err := apiRequest(st, "GET", "/scan/"+it.ID+"/data", nil)
		if err != nil {
			_, _ = apiRequest(st, "GET", "/task/"+it.ID+"/delete", nil)
			logf("拉取 sqlmap 结果失败: %s: %v", it.URL, err)
			continue
		}
		findings := extractFindings(data)
		if len(findings) == 0 {
			// 兜底（2026-10-15，见 CLAUDE.md 3.655）：`/data` 里存的是 sqlmap 写的 Python repr
			// （双路解析已尽力），万一格式再变，用 `/log` 的结构化日志兜住 ——
			// sqlmap 确认注入时一定会打 "X parameter 'Y' appears to be 'TITLE' injectable"。
			if logResp, lerr := apiRequest(st, "GET", "/scan/"+it.ID+"/log", nil); lerr == nil {
				findings = extractFindingsFromLog(logResp)
				if len(findings) > 0 {
					logf("sqlmap 结果按 /log 兜底解析出 %d 处注入（/data 未能解析）: %s", len(findings), it.URL)
				}
			} else {
				logf("拉取 sqlmap 日志失败（兜底解析不可用）: %s: %v", it.URL, lerr)
			}
		}
		_, _ = apiRequest(st, "GET", "/task/"+it.ID+"/delete", nil)
		st.Findings += len(findings)
		if len(findings) > 0 {
			// 证据数据包（2026-10-15，见 CLAUDE.md 3.659）：第 1 组=原始请求（同一 URL 只回放一次），
			// 第 2 组起=各命中点按 payload 构造的 POC。回放走任务的安全测试代理，取回真实响应与耗时。
			baseline := buildBaselineEvidence(st, it)
			for _, f := range findings {
				pkts := []requestData{baseline}
				if poc, ok := buildPOCEvidence(st, it, f, len(pkts)); ok {
					pkts = append(pkts, poc)
				}
				reportFinding(st.TaskIde, it.URL, it.Method, f.title, f.payload, f, pkts)
				logf("sqlmap 发现注入: %s [%s] %s 参数=%s payload=%s 证据包=%d 组",
					it.URL, f.title, f.place, f.param, f.payload, len(pkts))
			}
			logf("sqlmap 发现注入 %d 处: %s", len(findings), it.URL)
		}
	}
	st.Tasks = remaining
	return collected
}

// ensureQueueCap 队列容量自适应（2026-10-15 用户要求）。
//
// 语义：容量（初始 = 配置 MaxConcurrent）被"执行中 + 待提交"占满时**翻倍扩容**，
// 绝不因此丢弃数据包；容量每次扩容都写日志，便于确认"确实在扩容而不是丢包"。
func ensureQueueCap(st *pluginState) {
	if st.QueueCap < 1 {
		st.QueueCap = st.MaxConcurrent
		if st.QueueCap < 1 {
			st.QueueCap = 8
		}
	}
	for len(st.Tasks)+len(st.Pending) >= st.QueueCap {
		old := st.QueueCap
		st.QueueCap *= 2
		logf("检测队列已满（%d），容量扩容至 %d（不丢包）", old, st.QueueCap)
	}
}

// submitPacket 把一个待提交包送进 sqlmapapi（GET /task/new + POST /scan/<id>/start），成功则计入执行中。
//
// ⚠️ 2026-10-15 修（真机 405）：`/task/new` 在自带 sqlmap 的路由表里是 **@get**
// （tools/sqlmap/lib/utils/api.py:375），旧实现用 POST ⇒ bottle 返回 **405 Method Not Allowed**
// ⇒ 每个包都提交失败、全进待提交队列、sqlmapapi 一个任务都收不到。此处方法必须与路由表逐字对应。
func submitPacket(st *pluginState, pkt pendingPacket) error {
	newTask, err := apiRequest(st, "GET", "/task/new", nil)
	if err != nil {
		return fmt.Errorf("task/new 失败: %w", err)
	}
	taskID, _ := newTask["taskid"].(string)
	if taskID == "" {
		return fmt.Errorf("task/new 未返回 taskid")
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(pkt.Data), &data); err != nil {
		return fmt.Errorf("待提交数据解析失败: %w", err)
	}
	if _, err := apiRequest(st, "POST", "/scan/"+taskID+"/start", data); err != nil {
		_, _ = apiRequest(st, "GET", "/task/"+taskID+"/delete", nil)
		return fmt.Errorf("scan/start 失败: %w", err)
	}
	st.Tasks = append(st.Tasks, inflightTask{ID: taskID, URL: pkt.URL, Method: pkt.Method, Started: time.Now().Unix(), Data: pkt.Data})
	st.Submitted++
	// 能成功提交说明 sqlmapapi 可用：清掉上次的启动错误，状态回到「正常」。
	st.ProcState = "running"
	st.ProcReady = true
	st.ProcError = ""
	return nil
}

// drainPending 按空位把待提交队列里的包逐个补提交；sqlmapapi 仍不可用则**保留在队列里**
// 等下一轮（绝不丢包）。提交失败只是停下本轮，不删除条目。
func drainPending(st *pluginState) {
	for len(st.Pending) > 0 {
		// MaxConcurrent<=0 表示任务侧要求暂停（降并发冷却/挂起）：一个都不提交。
		if st.MaxConcurrent <= 0 || len(st.Tasks) >= st.MaxConcurrent {
			return // 执行位已满/已暂停：剩下的下次再补
		}
		pkt := st.Pending[0]
		if err := submitPacket(st, pkt); err != nil {
			pkt.Attempts++
			st.Pending[0] = pkt
			// 硬失败判定（2026-10-15）：同一包连续失败 SubmitMaxAttempts 次 ⇒ 认定
			// sqlmapapi 这条链路暂时不可用（进程没了/端口配错/URL 非法），**停止重试**。
			// 为什么必须有界：drain 阶段由宿主每 2 秒调一轮、上限 30 分钟，无限重试会导致
			//   ① 任务迟迟不收口（真机现场：GUI 上任务一直不结束、任务日志被同一行刷屏）；
			//   ② 用户看不到"为什么没扫"，只看到队列卡在 1。
			// 包不是"悄悄丢了"：计入 Failed 并记录 FailReason，日志与状态上报都会体现。
			if pkt.Attempts >= SubmitMaxAttempts {
				st.Pending = st.Pending[1:]
				st.Failed++
				st.FailReason = err.Error()
				// 连续提交失败通常意味着 sqlmapapi 进程没了/端口不通：把程序状态置为错误，
				// GUI 顶部状态灯与错误详情直接可见（仍保留计数与日志）。
				st.ProcState = "error"
				st.ProcReady = false
				st.ProcError = err.Error()
				logf("放弃提交（已重试 %d 次）: %s: %v —— 该包未做注入检测，原因见上（请检查 sqlmapapi 是否在 %s:%d、python 环境与工具授权）",
					pkt.Attempts, pkt.URL, err, st.Host, st.Port)
				continue
			}
			logf("补提交失败（第 %d/%d 次），留在队列中待下轮重试（不丢包）: %s: %v",
				pkt.Attempts, SubmitMaxAttempts, pkt.URL, err)
			break // 本轮不再继续补提交（同一个后端故障，继续只会重复失败）
		}
		st.Pending = st.Pending[1:]
	}
}

// ---- 钩子实现 ----

//go:wasmexport 应用_Init
func OnInit() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTaskStart","应用_OnTaskPacket","应用_OnTaskEnd","应用_OnTaskThrottle","应用_OnPluginCommand","tools.exec","fs.read","fs.write","tcp.send_json"],"tools":[{"name":"sqlmap","runtime":"python"}]}` + "\n")
	writeResp(map[string]any{"handled": false})
}

//go:wasmexport 应用_OnTaskStart
func OnTaskStart() {
	hostSetTimeout(120000) // 等待 sqlmapapi 就绪最多 2 分钟
	var req struct {
		TaskIde  string `json:"taskIde"`
		TaskName string `json:"taskName"`
		// SecTestProxy 本任务「安全测试代理设置」地址（未配置为空）。
		// 由宿主在任务启动钩子里下发（见 wasmApp.TaskStartRequest.SecTestProxy 说明：
		// 该字段不能改由 app_task_env 取——那个时点 TaskRun 尚未写入，会静默拿到空串）。
		SecTestProxy string `json:"secTestProxy"`
	}
	readReq(&req)

	if !cfgBool("Enabled", false) {
		writeResp(map[string]any{"handled": false})
		return
	}
	// sqlmap 输出目录 → 插件沙箱 data/ 下（见 pluginState.OutputDir 说明：不重定向会把
	// 插件目录指纹弄脏，导致控制器对账判定不一致而无限重发整包）
	outputDir := ""
	if dir := taskPluginDir(req.TaskIde); dir != "" {
		outputDir = dir + "/data/sqlmap-output"
		logf("sqlmap 输出目录：%s（放在插件沙箱内，不污染插件指纹）", outputDir)
	}
	// 安全测试代理：**先记日志再拉进程**——即使 sqlmapapi 起不来（未授权/python 未配），
	// 用户也应在任务日志里看到"本任务配的代理有没有被采纳"，而不是只能猜。
	proxy := strings.TrimSpace(req.SecTestProxy)
	if proxy != "" {
		logf("本任务配置了安全测试代理 %s，sqlmap 的全部检测请求将经该代理发出", proxy)
	} else {
		logf("本任务未配置安全测试代理，sqlmap 直连目标")
	}
	host := strings.TrimSpace(cfgStr("Host"))
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfgInt("Port", 8775)
	if port <= 0 {
		// 0 = 自动选择：随机空闲段端口（sqlmapapi 失败会在就绪探测处报错，重试任务即可换端口）
		port = 30000 + rand.Intn(30000)
		logf("监听端口配置为 0，自动选择端口 %d", port)
	}

	// ── 先把任务状态建立/落盘并上报「启动中」────────────────────────────
	// 2026-10-21：用户要求 GUI 顶部能看到 sqlmapapi 程序状态/错误。此前 spawn 失败时
	// 直接 return，状态文件还没建立、也没有 PluginStatusReport ⇒ GUI 只能显示空白，
	// 错误只进了节点日志。现在把状态建立/落盘/上报提前到 spawn 之前，失败原因随状态上报。
	prev := loadState(req.TaskIde)
	st := &pluginState{
		TaskIde:           req.TaskIde,
		TaskName:          req.TaskName,
		Host:              host,
		Port:              port,
		Token:             resolveToken(),
		Level:             cfgInt("Level", 1),
		Risk:              cfgInt("Risk", 1),
		Technique:         strings.TrimSpace(cfgStr("Technique")),
		Threads:           cfgInt("Threads", 1),
		TaskTimeout:       cfgInt("TaskTimeout", 600),
		MaxConcurrent:     cfgInt("MaxConcurrent", 8),
		BaseMaxConcurrent: cfgInt("MaxConcurrent", 8),
		OutputDir:         outputDir,
		Proxy:             proxy,
		// 证据回放开关（配置键 EvidenceReplay，默认 true）：命中后回放"原始请求 + POC"取证，
		// 把真实响应原文与耗时写进请求/响应数据包（见 buildBaselineEvidence 说明）。
		CaptureEvidence: cfgBool("EvidenceReplay", true),
		ProcState:       "starting",
		ProcReady:       false,
		Tasks:           []inflightTask{},
		Pending:         []pendingPacket{},
		QueueCap:        cfgInt("MaxConcurrent", 8), // 初始队列容量；占满即翻倍（不丢包）
		Recent:          []taskBrief{},
	}
	var prevTasks []inflightTask
	if prev != nil {
		st.Submitted = prev.Submitted
		st.Done = prev.Done
		st.Findings = prev.Findings
		st.Failed = prev.Failed
		st.Abandoned = prev.Abandoned
		st.FailReason = prev.FailReason
		st.Recent = prev.Recent
		st.Pending = prev.Pending // 待提交队列原样接管（不丢包）
		prevTasks = prev.Tasks
		if prev.QueueCap > st.QueueCap {
			st.QueueCap = prev.QueueCap
		}
		logf("本任务再次启动：沿用累计计数 提交=%d 完成=%d 发现=%d", st.Submitted, st.Done, st.Findings)
	}
	if st.QueueCap < 1 {
		st.QueueCap = 8
	}
	saveState(st)
	reportStatus(st, true)

	// 已有实例在跑（上一次任务遗留/外部手动启动）则复用
	reused := probeSqlmap(host, port)
	spawnPid := 0
	if reused {
		logf("复用已运行的 sqlmapapi（%s:%d）", host, port)
	} else {
		pid, detail := spawnSqlmap(host, port)
		if detail != "" {
			errMsg := "启动 sqlmapapi 失败: " + detail
			logf("%s", errMsg)
			st.ProcState = "error"
			st.ProcError = errMsg
			st.ProcReady = false
			saveState(st)
			reportStatus(st, true)
			writeResp(map[string]any{"handled": false, "error": errMsg})
			return
		}
		spawnPid = pid
		st.ProcPid = spawnPid
		logf("sqlmapapi 已拉起（pid=%d，%s:%d），等待就绪…", spawnPid, host, port)
	}

	if len(prevTasks) > 0 {
		if reused {
			st.Tasks = prevTasks // 同一实例：在途任务仍可收割
		} else {
			st.Abandoned += len(prevTasks)
			logf("sqlmapapi 已重新拉起，%d 个在途任务的结果无法回收（计数保留，不重复计数）", len(prevTasks))
		}
	}
	if reused {
		st.ProcState = "running"
		st.ProcReady = true
		st.ProcPid = 0
		saveState(st)
	}

	if !reused {
		ready, probes, elapsed := waitSqlmapReady(host, port)
		if !ready {
			// 不放弃任务：状态已落盘，数据包仍会进待提交队列并由后续钩子/收口继续补提交
			// （sqlmapapi 只是慢，不代表这一轮不能检测）；收口阶段也终于能关掉我们拉起的进程。
			errMsg := fmt.Sprintf("sqlmapapi 未在预期时间内就绪（%s:%d，pid=%d）：请检查 python 环境与 sqlmap 安装", host, port, spawnPid)
			logf("等待 sqlmapapi 就绪超时（探测 %d 次、实际耗时 %v，pid=%d，%s:%d）："+
				"请检查 python 环境与 sqlmap 安装（日志见插件 data/toollogs/sqlmap.log）；"+
				"本任务的数据包会先入待提交队列，实例可用后自动补提交",
				probes, elapsed, spawnPid, host, port)
			st.ProcState = "error"
			st.ProcError = errMsg
			st.ProcReady = false
			saveState(st)
			reportStatus(st, true)
			writeResp(map[string]any{"handled": false, "error": "sqlmapapi 未在预期时间内就绪，数据包将排队重试"})
			return
		}
		logf("sqlmapapi 就绪（探测 %d 次，耗时 %v）", probes, elapsed)
	}
	st.ProcState = "running"
	st.ProcReady = true
	st.ProcPid = spawnPid
	st.ProcError = ""
	saveState(st)
	logf("sqlmap 检测就绪（token=%v）", st.Token != "")
	reportStatus(st, true)
	writeResp(map[string]any{"handled": true})
}

// ---- sqlmapapi 拉起/就绪探测（OnTaskStart 与「重启」控制共用）----

// probeSqlmap 探测 host:port 是否有 sqlmapapi 在应答。
// 连接成功即视为就绪（无论 401/404）：自带 sqlmapapi 的根路由返回 404 也说明进程在监听。
// 依赖宿主提供**真实**的 time.Sleep / 时钟（wazero 默认是假时钟，宿主已开启
// WithSysWalltime/WithSysNanotime/WithSysNanosleep，见 CLAUDE.md 3.656）。
func probeSqlmap(host string, port int) bool {
	r, _ := json.Marshal(map[string]any{
		"method": "GET", "url": fmt.Sprintf("http://%s:%d/", host, port), "timeoutMs": 1500,
	})
	raw := callHost(hostHTTPRequest, string(r))
	var pr httpRequestResult
	if json.Unmarshal([]byte(raw), &pr) != nil {
		return false
	}
	return pr.Status > 0
}

// spawnSqlmap 拉起自带的 sqlmapapi.py（不等待就绪）；返回 pid 与错误文本。
func spawnSqlmap(host string, port int) (int, string) {
	args := map[string]any{
		"entry": "sqlmapapi.py",
		"args":  []string{"-s", "-H", host, "-p", strconv.Itoa(port)},
		// 关键：**禁止 Python 写字节码缓存**。否则 sqlmap 一运行就在 tools/sqlmap/lib/**
		// 下生成 __pycache__/ *.pyc —— 它们落在插件指纹的统计范围内 ⇒ 控制器每轮对账都判
		// "内容不一致" ⇒ 每 5 分钟重发一次整包（还可能在扫描中途覆盖正在使用的 tools/）。
		// 口径：插件目录指纹必须只反映"分发内容"，运行时产物一律不进指纹。
		"env": map[string]string{"PYTHONDONTWRITEBYTECODE": "1"},
	}
	argsJSON, _ := json.Marshal(args)
	spawnRaw := callHost3(hostSpawnTool, "sqlmap", "python", string(argsJSON))
	var spawnResp struct {
		Pid   int    `json:"pid"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(spawnRaw), &spawnResp) != nil || spawnResp.Error != "" {
		if spawnResp.Error != "" {
			return 0, spawnResp.Error
		}
		return 0, "请检查「设置 > 高级设置 > 外部工具环境」里的 python 是否配置、插件工具是否已授权"
	}
	return spawnResp.Pid, ""
}

// waitSqlmapReady 轮询等待 sqlmapapi 就绪（750ms × 160 ≈ 2 分钟）。
// 返回 (是否就绪, 探测次数, 实际耗时)。
func waitSqlmapReady(host string, port int) (bool, int, time.Duration) {
	started := time.Now()
	for i := 0; i < 160; i++ {
		time.Sleep(750 * time.Millisecond)
		if probeSqlmap(host, port) {
			return true, i + 1, time.Since(started)
		}
	}
	return false, 160, time.Since(started)
}

// configuredHostPort 取配置里的监听地址/端口**原值**（端口 0 保持 0，不随机）。
func configuredHostPort() (string, int) {
	host := strings.TrimSpace(cfgStr("Host"))
	if host == "" {
		host = "127.0.0.1"
	}
	return host, cfgInt("Port", 8775)
}

// configHostPort 取配置里的监听地址/端口（端口 0 = 自动选择随机空闲段）。
func configHostPort() (string, int) {
	host, port := configuredHostPort()
	if port <= 0 {
		port = 30000 + rand.Intn(30000)
		logf("监听端口配置为 0，自动选择端口 %d", port)
	}
	return host, port
}

// loadAllTaskStates 读取 data/ 下全部任务状态（跳过空/损坏/无任务归属的文件）。
//
// 用途：「停止/重启」是节点级动作，必须覆盖当前节点上所有在跑任务的状态文件，
// 否则未被覆盖的任务会继续拿旧 host/port 提交（重启后必然失败），或状态灯仍显示正常。
func loadAllTaskStates() []*pluginState {
	var out []*pluginState
	for _, name := range listStateFiles() {
		raw := readSandboxFile(stateDir + "/" + name)
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var st pluginState
		if json.Unmarshal([]byte(raw), &st) != nil {
			continue
		}
		if strings.TrimSpace(st.TaskIde) == "" {
			continue // clearState() 写的 {} / 损坏内容：不是可用任务状态
		}
		out = append(out, &st)
	}
	return out
}

// reportControlStatus 上报一条**不依赖任务状态文件**的程序状态。
//
// 为什么需要：没有任务运行时（状态文件已在收口时清空）也要让面板看到
// 「停止/重启」的结果，否则顶部状态灯会一直停在旧快照（用户以为按钮没生效）。
func reportControlStatus(procState, procError, host string, port, pid int) {
	st := &pluginState{
		Host: host, Port: port, ProcState: procState, ProcError: procError,
		ProcPid: pid, ProcReady: procState == "running",
		Tasks: []inflightTask{}, Pending: []pendingPacket{},
	}
	reportStatus(st, true)
}

// controlStop 停止 sqlmapapi（GUI「停止」按钮）。
//
// 语义：
//   - 杀掉本插件拉起的全部 sqlmap 工具进程（app_stop_tool 空 tool = 全部）；
//   - 所有任务状态文件标记为 stopped，**在途任务计入 Abandoned**（进程没了，结果无法回收）；
//   - 待提交队列**保留**在状态文件里：用户随后点「重启」可继续提交（不丢包）。
func controlStop() map[string]any {
	states := loadAllTaskStates()
	running, pending := 0, 0
	for _, st := range states {
		running += len(st.Tasks)
		pending += len(st.Pending)
		if len(st.Tasks) > 0 {
			st.Abandoned += len(st.Tasks)
			st.Tasks = []inflightTask{} // 置空切片而不是 nil：状态文件里保持 []，GUI/诊断不会把 null 当异常
		}
	}
	var buf [callBufSize]byte
	hostStopTool("sqlmap", unsafe.Pointer(&buf[0]), uint32(len(buf)))

	for _, st := range states {
		st.ProcState = "stopped"
		st.ProcReady = false
		st.ProcPid = 0
		st.ProcError = ""
		saveState(st)
		reportStatus(st, true)
	}
	if len(states) == 0 {
		host, port := configuredHostPort()
		reportControlStatus("stopped", "", host, port, 0)
	}
	logf("收到停止指令：sqlmapapi 已停止（中断检测中 %d 个，待提交 %d 个保留在队列中）", running, pending)
	msg := fmt.Sprintf("sqlmapapi 已停止（中断检测中 %d 个，待提交 %d 个保留在队列中）", running, pending)
	return map[string]any{
		"handled": true, "success": true, "message": msg,
		"procState": "stopped", "running": running, "pending": pending,
	}
}

// controlRestart 重启 sqlmapapi（GUI「重启」按钮）：停旧进程 → 重新拉起 → 等到就绪 → 回写所有任务状态。
//
// 与「任务启动时拉起」的差异：
//   - 复用**已有任务状态**的 host/port（配置 Port=0 时各任务端口可能不同，以第一个任务为准），
//     并把所有任务状态重定向到新实例；
//   - 在途任务计入 Abandoned（进程被重启，sqlmapapi 的任务 id 已失效）；
//   - 待提交队列保留，重启成功后后续钩子会把队列补提交到新实例。
func controlRestart() map[string]any {
	if !cfgBool("Enabled", false) {
		return map[string]any{
			"handled": true, "success": false,
			"error": "插件已停用：请先在上方勾选「启用 sqlmap 注入检测」并保存配置后再重启",
		}
	}
	states := loadAllTaskStates()
	host, port := configuredHostPort()
	// 以已有任务状态为准：任务运行中用户点重启，必须拉起在**该任务正在用的端口**上，
	// 否则状态文件里的 port 与新实例不一致，后续提交会全部失败。
	for _, st := range states {
		if strings.TrimSpace(st.Host) != "" && st.Port > 0 {
			host, port = st.Host, st.Port
			break
		}
	}
	if len(states) == 0 && port <= 0 {
		// 没有任务状态 + 端口 0（每任务随机）：此时拉起一个随机端口实例，下个任务不会复用它，
		// 只会留下一个无人使用的常驻进程。直接说明"无需手动重启"。
		return map[string]any{
			"handled": true, "success": false,
			"error": "当前没有运行中的任务，且监听端口配置为 0（每个任务自动选择端口）：无需手动重启，下次任务启动时会自动拉起 sqlmapapi",
		}
	}

	running, pending := 0, 0
	for _, st := range states {
		running += len(st.Tasks)
		pending += len(st.Pending)
		if len(st.Tasks) > 0 {
			st.Abandoned += len(st.Tasks)
			st.Tasks = []inflightTask{} // 置空切片而不是 nil：状态文件里保持 []，GUI/诊断不会把 null 当异常
		}
		st.Host, st.Port = host, port
		st.ProcState = "starting"
		st.ProcReady = false
		st.ProcPid = 0
		st.ProcError = ""
		saveState(st)
		reportStatus(st, true)
	}
	if len(states) == 0 {
		reportControlStatus("starting", "", host, port, 0)
	}
	logf("收到重启指令：正在重启 sqlmapapi（%s:%d，涉及 %d 个任务状态）", host, port, len(states))

	// 先停旧进程：app_stop_tool 只停本插件拉起的进程；外部手工启动的实例不会被误杀，
	// 若它占着端口，下面的 spawn 会失败并在就绪阶段报错（用户可改端口或先手工停掉）。
	var buf [callBufSize]byte
	hostStopTool("sqlmap", unsafe.Pointer(&buf[0]), uint32(len(buf)))

	pid, detail := 0, ""
	if probeSqlmap(host, port) {
		// 端口上仍有实例：多半是外部手工启动的（app_stop_tool 只停本插件拉起的进程）。
		// 此时无法真正"重启"它，直接复用比再拉一个（必然端口冲突）更符合预期。
		logf("端口 %d 上已有 sqlmapapi 实例（外部启动），重启改为复用该实例", port)
	} else {
		pid, detail = spawnSqlmap(host, port)
	}
	errMsg := ""
	if detail != "" {
		errMsg = "启动 sqlmapapi 失败: " + detail
	} else {
		var ready bool
		var probes int
		var elapsed time.Duration
		ready, probes, elapsed = waitSqlmapReady(host, port)
		if !ready {
			errMsg = fmt.Sprintf("sqlmapapi 未在预期时间内就绪（%s:%d，pid=%d）：请检查 python 环境与 sqlmap 安装", host, port, pid)
		} else if pid > 0 {
			logf("sqlmapapi 重启就绪（探测 %d 次，耗时 %v，pid=%d，%s:%d）", probes, elapsed, pid, host, port)
		} else {
			logf("sqlmapapi 外部实例就绪（探测 %d 次，耗时 %v，%s:%d）", probes, elapsed, host, port)
		}
	}
	if errMsg != "" {
		for _, st := range states {
			st.ProcState = "error"
			st.ProcError = errMsg
			st.ProcReady = false
			st.ProcPid = pid
			saveState(st)
			reportStatus(st, true)
		}
		if len(states) == 0 {
			reportControlStatus("error", errMsg, host, port, pid)
		}
		logf("sqlmapapi 重启失败：%s", errMsg)
		return map[string]any{
			"handled": true, "success": false, "error": errMsg,
			"procState": "error", "running": running, "pending": pending,
		}
	}

	for _, st := range states {
		st.Token = resolveToken()
		st.ProcState = "running"
		st.ProcReady = true
		st.ProcPid = pid
		st.ProcError = ""
		saveState(st)
		reportStatus(st, true)
	}
	if len(states) == 0 {
		reportControlStatus("running", "", host, port, pid)
	}
	msg := fmt.Sprintf("sqlmapapi 已重启（%s:%d，pid=%d）", host, port, pid)
	if pid <= 0 {
		msg = fmt.Sprintf("sqlmapapi 已就绪（复用端口 %d 上的外部实例）", port)
	}
	return map[string]any{
		"handled": true, "success": true, "message": msg,
		"procState": "running", "running": running, "pending": pending, "pid": pid,
	}
}

//go:wasmexport 应用_OnPluginCommand
func OnPluginCommand() {
	hostSetTimeout(130000) // 重启要等就绪（最长 2 分钟），留一点余量
	var req struct {
		Command string          `json:"command"`
		Payload json.RawMessage `json:"payload"`
	}
	readReq(&req)
	// 命令名是**本插件自己的业务约定**（平台只透传，不做白名单）：
	// stop = 停止 sqlmapapi；restart = 重新拉起。后续可扩展 status/cleanup 等。
	switch strings.ToLower(strings.TrimSpace(req.Command)) {
	case "stop":
		writeResp(controlStop())
	case "restart":
		writeResp(controlRestart())
	default:
		writeResp(map[string]any{
			"handled": false, "success": false,
			"error": "不支持的指令: " + strings.TrimSpace(req.Command) + "（本插件支持：stop / restart）",
		})
	}
}

//go:wasmexport 应用_OnTaskPacket
func OnTaskPacket() {
	hostSetTimeout(60000) // 本钩子允许 1 分钟（提交 + 少量收割）
	var req struct {
		TaskIde string `json:"taskIde"`
		Flow    struct {
			Method     string `json:"method"`
			URL        string `json:"url"`
			Domain     string `json:"domain"`
			ReqHeaders string `json:"reqHeaders"`
			ReqBody    string `json:"reqBody"`
		} `json:"flow"`
	}
	readReq(&req)

	st := loadState(req.TaskIde)
	if st == nil || strings.TrimSpace(req.Flow.URL) == "" {
		writeResp(map[string]any{"handled": false})
		return
	}

	url := normalizeTargetURL(req.Flow.URL, req.Flow.Domain)
	if url == "" {
		writeResp(map[string]any{"handled": false})
		return
	}
	// 静态资源闸门（2026-10-20，见 isStaticResourceURL）：js/css/图片/文档/压缩包/html 等
	// 不存在 SQL 注入点，不提交给 sqlmap。只记一次日志，避免大量资源文件把任务日志刷爆；
	// 计数进状态上报，面板可看到"本次跳过了多少资源包"。
	if isStaticResourceURL(url) {
		if st.SkippedStatic == 0 {
			logf("开始跳过静态资源（js/css/图片/文档/压缩包/html 等，后续同类不再逐条打印）: %s", url)
		}
		st.SkippedStatic++
		saveState(st)
		reportStatus(st, false)
		writeResp(map[string]any{"handled": false, "skipped": "static-resource"})
		return
	}
	data := map[string]any{
		"url":     url,
		"method":  strings.ToUpper(strings.TrimSpace(req.Flow.Method)),
		"timeout": st.TaskTimeout,
	}
	if body := strings.TrimSpace(req.Flow.ReqBody); body != "" {
		data["data"] = body
	}
	if cookie := extractHeader(req.Flow.ReqHeaders, "Cookie"); cookie != "" {
		data["cookie"] = cookie
	}
	if hdrs := extraHeaders(req.Flow.ReqHeaders); hdrs != "" {
		data["headers"] = hdrs
	}
	data["level"] = st.Level
	data["risk"] = st.Risk
	if st.Technique != "" {
		data["technique"] = st.Technique
	}
	if st.Threads > 0 {
		data["threads"] = st.Threads
	}
	// 安全测试代理（2026-10-15）：任务配了「安全测试代理设置」就让 sqlmap 走同一个上游代理。
	// sqlmapapi 的 /scan/<id>/start 请求体就是 sqlmap 的 options 字典，`proxy` 对应
	// sqlmap 的 --proxy；支持 http/https/socks5://host:port 三种写法。
	// 不做"仅在某个开关开启时才走"的加工：代理是否启用由任务侧配置决定（未配置则为空串，
	// 此时 sqlmap 直连目标，与用户预期一致）。
	if st.Proxy != "" {
		data["proxy"] = st.Proxy
	}
	if st.OutputDir != "" {
		// sqlmap 的 --output-dir：会话/日志落到插件沙箱 data/（指纹排除项）内
		data["outputDir"] = st.OutputDir
	}

	// 队列容量自适应 + 补提交在队包（2026-10-15：**绝不丢包**，满就扩容，而不是丢弃）。
	ensureQueueCap(st)
	drainPending(st)

	dataJSON, _ := json.Marshal(data)
	pkt := pendingPacket{URL: url, Method: strings.ToUpper(strings.TrimSpace(req.Flow.Method)), Data: string(dataJSON)}
	if st.MaxConcurrent <= 0 || len(st.Tasks) >= st.MaxConcurrent {
		// 执行位已满 / 任务侧要求暂停：入"待提交队列"等空位（旧实现在这里直接丢弃数据包，用户明确不允许）
		// 执行位已满：入"待提交队列"等空位（旧实现在这里直接丢弃数据包，用户明确不允许）
		st.Pending = append(st.Pending, pkt)
	} else if err := submitPacket(st, pkt); err != nil {
		// 提交失败同样入队重试，不丢包
		logf("提交失败，转入待提交队列（不丢包）: %s: %v", url, err)
		st.Pending = append(st.Pending, pkt)
	}

	// 顺带收割少量已完成结果（流量包频率高，等效实时轮询），节流上报运行状态
	harvestOnce(st, 2)
	saveState(st)
	reportStatus(st, false)
	writeResp(map[string]any{"handled": true})
}

//go:wasmexport 应用_OnTaskThrottle
func OnTaskThrottle() {
	// 任务侧自适应并发通知（2026-10-20）：节点在同一域名连续失败/响应持续变慢时会降并发、
	// 暂停 60 秒、最终挂起任务。插件必须同步：
	//   - 降并发：MaxConcurrent 调到不高于节点给的 Concurrency（且不超过插件自身配置）；
	//   - 暂停（Paused/Suspended）：MaxConcurrent=0，新包只进待提交队列，不再提交给 sqlmapapi；
	//   - 恢复：MaxConcurrent 恢复到节点给的并发（仍不超过插件配置）。
	// 已在执行的 sqlmap 任务允许自然结束（挂起时最多 2 个，见 taskHealth.go 的降级顺序），
	// 不做 kill —— 中途杀掉会丢已有结果。
	var req struct {
		TaskIde     string `json:"taskIde"`
		Concurrency int    `json:"concurrency"`
		Paused      bool   `json:"paused"`
		Suspended   bool   `json:"suspended"`
		Reason      string `json:"reason"`
	}
	readReq(&req)
	st := loadState(req.TaskIde)
	if st == nil {
		writeResp(map[string]any{"handled": false})
		return
	}
	base := st.BaseMaxConcurrent
	if base <= 0 {
		base = cfgInt("MaxConcurrent", 8)
	}
	if base < 1 {
		base = 1
	}
	if req.Suspended || req.Paused {
		st.ThrottlePaused = true
		st.MaxConcurrent = 0
	} else {
		st.ThrottlePaused = false
		limit := req.Concurrency
		if limit <= 0 || limit > base {
			limit = base
		}
		if limit < 1 {
			limit = 1
		}
		st.MaxConcurrent = limit
	}
	// 恢复提交时立刻把冷却期间积压的待提交队列补上去（否则要等下一个数据包/收口才提交）。
	if !st.ThrottlePaused {
		drainPending(st)
	}
	saveState(st)
	logf("自适应并发同步：任务 %s 并发=%d 暂停=%v 挂起=%v（原因：%s）",
		req.TaskIde, st.MaxConcurrent, st.ThrottlePaused, req.Suspended, req.Reason)
	reportStatus(st, true)
	writeResp(map[string]any{"handled": true})
}

//go:wasmexport 应用_OnTaskEnd
func OnTaskEnd() {
	hostSetTimeout(290000) // 接近宿主硬上限（5 分钟），尽量在一轮内排空
	var req struct {
		TaskIde   string `json:"taskIde"`
		Cancelled bool   `json:"cancelled"`
		Phase     string `json:"phase"`
	}
	readReq(&req)

	st := loadState(req.TaskIde)
	if st == nil {
		writeResp(map[string]any{"handled": true, "done": true})
		return
	}

	switch req.Phase {
	case "drain":
		// 用户停止/暂停（cancelled）：不再补提交待提交队列。
		// 尤其是任务处于自适应挂起（MaxConcurrent=0）时，若仍走正常 drain，队列永远排不空，
		// 宿主会空转到 30 分钟上限才收口（用户看到"任务一直不结束"）。
		if req.Cancelled {
			st.ThrottlePaused = false
			st.Pending = nil
			harvestOnce(st, 1<<30)
			done := len(st.Tasks) == 0
			saveState(st)
			reportStatus(st, true)
			writeResp(map[string]any{"handled": true, "done": done})
			return
		}
		// 收口顺序（2026-10-15）：先把**待提交队列**送进 sqlmapapi，再收割结果 ——
		// 队列里的包一个都不能丢（用户明确要求），全部提交完且收割干净才算 done。
		drainPending(st)
		harvestOnce(st, 1<<30) // 一轮内收割全部
		done := len(st.Tasks) == 0 && len(st.Pending) == 0
		saveState(st)
		reportStatus(st, true)
		if !done {
			logf("仍有 %d 个任务执行中、%d 个待提交，等待宿主下一轮…", len(st.Tasks), len(st.Pending))
		}
		writeResp(map[string]any{"handled": true, "done": done})
	case "close":
		// sqlmapapi 是**本机共享服务**（同一节点上的多个任务共用一个实例）。
		// 只有"确认没有别的任务还在用它"才停 —— 否则并发/重跑场景下 A 的收口会把
		// B 正在使用的进程停掉（真机现场：A 收口后 B 的提交全部失败、堆进待提交队列）。
		if busy := otherTasksBusy(req.TaskIde); busy > 0 {
			logf("还有 %d 个任务仍在使用 sqlmapapi，本任务收口不停进程（待其收口时再停）", busy)
			st.ProcState = "running"
			st.ProcReady = true
		} else if cfgBool("CloseOnTaskEnd", true) {
			var buf [callBufSize]byte
			hostStopTool("sqlmap", unsafe.Pointer(&buf[0]), uint32(len(buf)))
			logf("sqlmapapi 进程已关闭")
			st.ProcState = "stopped"
			st.ProcReady = false
			st.ProcPid = 0
			st.ProcError = ""
		}
		// 先把最终程序状态落盘，再上报（随后 clearState 会删除本任务状态文件；
		// 控制器侧的 PluginStatusReport 已持久化，GUI 重启后仍能看到 stopped/error）。
		saveState(st)
		if st.Failed > 0 {
			logf("本任务共 %d 个数据包因提交失败未做注入检测（原因: %s）", st.Failed, st.FailReason)
		}
		// 累计统计（2026-10-15）：把本任务的量并进 totals，任务结束也不归零（用户报障：完成后变 0）。
		// 上报顺序（2026-10-21）：**必须先上报、再并入 totals** —— reportStatus 的「累计」
		// = 旧 totals + 本任务实时量，先报得到的正好是并入后的值；若先并入再报，本任务的量会被
		// 重复加一次（面板数字翻倍）。
		// 幂等：close 只在状态仍在时执行一次；状态已清 → 上面的 loadState 返回 nil 会提前 return。
		reportStatus(st, true)
		tt := loadTotals()
		tt.Submitted += st.Submitted
		tt.Done += st.Done
		tt.Findings += st.Findings
		tt.Failed += st.Failed
		tt.Tasks++
		saveTotals(tt)
		clearState(req.TaskIde) // 只清本任务的状态文件（任务隔离）；totals 文件**不清**
		writeResp(map[string]any{"handled": true, "done": true})
	default:
		writeResp(map[string]any{"handled": false, "done": true})
	}
}

func main() {}
