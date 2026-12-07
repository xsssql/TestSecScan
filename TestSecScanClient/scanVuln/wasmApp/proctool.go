package wasmApp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tetratelabs/wazero/api"
)

// tlsConfigInsecure 重放经 https 时的 TLS 配置（自签/内网常态；与扫描器口径一致）
var tlsConfigInsecure = &tls.Config{InsecureSkipVerify: true}

// ============================================================
// 常驻工具进程 + 本机 HTTP 宿主能力（2026-09-26 插件化改造）
//
// 背景：app_exec_tool 是「同步执行、收 stdout」的一次性模型，满足不了
// sqlmapapi 这类**常驻 REST 服务**型工具（拉起后要反复 HTTP 调用）。
// 这里给 wasm 插件补两个能力（第三方开发者只靠插件接口就能实现
// 「带本地服务的外部工具检测」类插件，平台不再内置任何引擎）：
//
//   app_spawn_tool  后台拉起插件目录 tools/<tool>/ 下的工具进程（不等待退出），
//                   stdout/stderr 追加写 data/toollogs/<tool>.log（wasm 可 app_read_file 读取，
//                   例如解析 sqlmapapi 启动时打印的 admin token）；
//   app_stop_tool   停止本插件此前拉起的工具进程（tool 空=全部）；
//   app_http_request向 127.0.0.1/localhost/::1 发 HTTP 请求（仅本机回环，
//                   供插件与自启的本地服务交互，如 sqlmapapi REST）。
//
// 安全边界与 app_exec_tool 同源：工具必须在插件目录 tools/<tool>/ 下、
// 终端黑名单、不经 shell、runtime（python/java）由宿主前置 GUI 下发的环境路径；
// HTTP 仅回环地址、请求/响应体积上限。
// ============================================================

const (
	spawnLogBufferSize = 256 * 1024      // 工具 stdout/stderr 单通道内存缓冲上限（超出丢弃，日志文件继续落盘）
	httpBodyLimit      = 8 << 20         // app_http_request 请求/响应体上限 8MB
	replayBodyLimit    = 4 * 1024 * 1024 // app_http_replay 请求体上限 4MB（重放任务流量，响应体丢弃）
	defaultHTTPTimeout = 30 * time.Second
)

// spawnedProc 一个由插件拉起的常驻工具进程
type spawnedProc struct {
	pluginUUID string
	tool       string
	key        string // 进程实例键（同工具多进程 Count>1 场景；空=tool 名）
	cmd        *exec.Cmd
	startedAt  time.Time
	logFile    *os.File
	timer      *time.Timer // TimeoutSec 超时自动 kill（nil=不限时）
}

// spawnRequest app_spawn_tool 请求参数（argsJSON 反序列化）
type spawnRequest struct {
	// Entry 工具入口文件，相对 tools/<tool>/ 的路径（如 "sqlmapapi.py"）。
	// 空=按 toolExecutable 默认规则定位（bin/<tool>、<tool>.exe 等）。
	// 必须仍落在 tools/<tool>/ 目录内（防 .. 越界），cwd 也随之切到入口所在目录
	// （sqlmapapi.py 需要 import 同目录的 lib/ 包）。
	Entry string   `json:"entry"`
	Args  []string `json:"args"`
	// Key 进程实例键（可选）：同工具拉起多个进程（如 nuclei -count 4）时，
	// 默认按 tool 名记账会"后启杀前启"；传入不同 Key（如 nuclei#1/nuclei#2）
	// 即可并存。app_stop_tool/app_tool_status 按「精确 Key 或 tool 前缀」匹配。
	Key string `json:"key"`
	// Dir 工作目录（可选，绝对路径）：必须落在插件目录内（沙箱一致），否则忽略。
	// 外部工具的相对输出都落在这里（典型为任务结果目录）。
	Dir string `json:"dir"`
	// Env 附加环境变量（可选）：KEY=VALUE 形式追加到进程环境（非法键忽略）。
	Env map[string]string `json:"env"`
	// TimeoutSec 进程超时秒数（可选，>0 生效）：超时由宿主自动 kill，防工具失控无限跑。
	TimeoutSec int `json:"timeoutSec"`
}

// spawnResult app_spawn_tool 返回
type spawnResult struct {
	Pid   int    `json:"pid"`
	Key   string `json:"key"` // 实际记账键（空 Key 时等于 tool 名）
	Log   string `json:"log"` // 日志文件相对路径（data/toollogs/<key>.log），wasm 可 app_read_file
	Error string `json:"error"`
}

// httpRequestRequest app_http_request 请求参数
type httpRequestRequest struct {
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	Body      string            `json:"body"`
	TimeoutMs int               `json:"timeoutMs"`
}

// httpRequestResult app_http_request 返回
type httpRequestResult struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
	Error  string `json:"error"`
}

// loopbackOnly 校验目标 URL 仅允许本机回环地址（插件与自启本地服务交互的安全边界）
func loopbackOnly(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("URL 解析失败: %w", err)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("URL 缺少主机名: %s", rawURL)
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]" {
		return nil
	}
	if ips, err := net.LookupIP(host); err == nil {
		for _, ip := range ips {
			if ip.IsLoopback() {
				return nil
			}
		}
	}
	return fmt.Errorf("app_http_request 仅允许本机回环地址（127.0.0.1/localhost），拒绝: %s", host)
}

// procKey 计算进程记账键：req.Key 为空时用 tool 名（向后兼容 sqlmap 单实例用法）。
// 键里不允许出现路径分隔符与 ".."（它同时充当 toollogs 日志文件名）。
func procKey(tool, reqKey string) string {
	key := strings.TrimSpace(reqKey)
	if key == "" {
		key = tool
	}
	return sanitizePathSeg(key)
}

// matchProcKey 进程记账键是否命中 stop/status 的匹配参数：
// arg 空=全部；否则精确等于 arg，或以 arg+"#"/arg+"/" 为前缀（tool 名匹配它的多实例）。
func matchProcKey(key, arg string) bool {
	if strings.TrimSpace(arg) == "" {
		return true
	}
	if key == arg {
		return true
	}
	return strings.HasPrefix(key, arg+"#") || strings.HasPrefix(key, arg+"/")
}

// withinPluginSandbox 校验绝对路径是否落在插件目录内（app_spawn_tool 的 Dir 参数用）
func withinPluginSandbox(root, absPath string) bool {
	absPath = strings.TrimSpace(absPath)
	if absPath == "" {
		return false
	}
	absClean, err := filepath.Abs(absPath)
	if err != nil {
		return false
	}
	rootClean, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootClean, absClean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	return true
}

// spawnTool 后台拉起插件工具进程；stdout/stderr 追加写 data/toollogs/<key>.log
func (m *PluginManager) spawnTool(p *Plugin, tool, runtimeName string, req spawnRequest) spawnResult {
	if err := m.canExecTool(p, tool, runtimeName); err != nil {
		return spawnResult{Error: err.Error()}
	}
	toolDir := filepath.Join(p.Dir, "tools", tool)
	artifact, err := toolExecutable(p.Dir, tool)
	if err != nil {
		if req.Entry == "" {
			return spawnResult{Error: err.Error()}
		}
		// 默认定位失败时允许插件显式指定入口文件（必须仍在 tools/<tool>/ 目录内）
		clean := filepath.Clean(filepath.Join(toolDir, req.Entry))
		if !strings.HasPrefix(clean, filepath.Clean(toolDir)+string(os.PathSeparator)) {
			return spawnResult{Error: "entry 越出工具目录: " + req.Entry}
		}
		if info, serr := os.Stat(clean); serr != nil || info.IsDir() {
			return spawnResult{Error: "入口文件不存在: " + req.Entry}
		}
		artifact = clean
	}
	workDir := p.Dir
	if req.Entry != "" {
		// 入口文件的所在目录作为 cwd（sqlmapapi.py 需要 import 同目录的 lib/ 等）
		workDir = filepath.Dir(artifact)
	}
	// 插件显式指定工作目录（绝对路径、必须仍在插件沙箱内——相对输出落到任务结果目录等场景）
	if withinPluginSandbox(p.Dir, req.Dir) {
		if absDir, aerr := filepath.Abs(req.Dir); aerr == nil {
			workDir = absDir
		}
	}
	key := procKey(tool, req.Key)

	logRel := filepath.Join("data", "toollogs", key+".log")
	logPath := filepath.Join(p.Dir, logRel)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return spawnResult{Error: "创建工具日志目录失败: " + err.Error()}
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return spawnResult{Error: "打开工具日志失败: " + err.Error()}
	}

	sysPath := os.Getenv("PATH")
	// 生效值（显式配置 ∪ 自动探测，2026-10-19）：用户没手填路径时也用探测到的目录前置 PATH
	env := m.EffectiveToolEnv()
	var cmd *exec.Cmd
	switch runtimeName {
	case "python":
		cmd = exec.Command("python", artifact)
		cmd.Env = append(os.Environ(), "PATH="+buildExecPath("python", &env, sysPath))
	case "java":
		cmd = exec.Command("java", "-jar", artifact)
		cmd.Env = append(os.Environ(), "PATH="+buildExecPath("java", &env, sysPath))
	default:
		cmd = exec.Command(artifact)
		cmd.Env = os.Environ()
	}
	// 附加环境变量（KEY 非法/含 = 的条目忽略；值原样透传）
	for k, v := range req.Env {
		name := strings.TrimSpace(k)
		if name == "" || strings.ContainsAny(name, "=\x00") {
			continue
		}
		cmd.Env = append(cmd.Env, name+"="+v)
	}
	cmd.Args = append(cmd.Args, req.Args...)
	cmd.Dir = workDir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return spawnResult{Error: "启动工具进程失败: " + err.Error()}
	}

	proc := &spawnedProc{pluginUUID: p.UUID, tool: tool, key: key, cmd: cmd, startedAt: time.Now(), logFile: logFile}
	// 超时自动回收（防失控工具无限占用；TimeoutSec<=0 不限时）
	if req.TimeoutSec > 0 {
		d := time.Duration(req.TimeoutSec) * time.Second
		proc.timer = time.AfterFunc(d, func() { m.stopProc(proc) })
	}
	m.procMu.Lock()
	if m.procs == nil {
		m.procs = make(map[string]map[string]*spawnedProc)
	}
	if m.procs[p.UUID] == nil {
		m.procs[p.UUID] = make(map[string]*spawnedProc)
	}
	// 同键重复拉起：先停旧进程（同工具多实例应传不同 Key；复用语义由插件先用 app_http_request 探测决定）
	if old := m.procs[p.UUID][key]; old != nil {
		m.procMu.Unlock()
		m.stopProc(old)
		m.procMu.Lock()
	}
	m.procs[p.UUID][key] = proc
	m.procMu.Unlock()

	// 回收退出进程（wait 释放资源、关日志句柄、停掉超时定时器）
	go func() {
		_ = proc.cmd.Wait()
		if proc.timer != nil {
			proc.timer.Stop()
		}
		_ = proc.logFile.Close()
	}()
	return spawnResult{Pid: cmd.Process.Pid, Key: key, Log: filepath.ToSlash(logRel)}
}

// stopProc 停止单个工具进程
func (m *PluginManager) stopProc(proc *spawnedProc) {
	if proc == nil {
		return
	}
	if proc.timer != nil {
		proc.timer.Stop()
	}
	if proc.cmd == nil || proc.cmd.Process == nil {
		return
	}
	_ = proc.cmd.Process.Kill()
}

// toolProcSnapshot 本插件进程状态快照（arg 空=全部；按 matchProcKey 匹配）
func (m *PluginManager) toolProcSnapshot(pluginUUID, arg string) []*spawnedProc {
	m.procMu.Lock()
	defer m.procMu.Unlock()
	byKey, ok := m.procs[pluginUUID]
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		if matchProcKey(k, arg) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]*spawnedProc, 0, len(keys))
	for _, k := range keys {
		out = append(out, byKey[k])
	}
	return out
}

// toolStatus app_tool_status 返回：本插件进程的存活状态（drain 阶段判断"还有没有进程没退"用）
func (m *PluginManager) toolStatus(pluginUUID, arg string) toolStatusResult {
	out := toolStatusResult{List: []toolProcStatus{}}
	for _, proc := range m.toolProcSnapshot(pluginUUID, arg) {
		running := proc.cmd != nil && proc.cmd.Process != nil && proc.cmd.ProcessState == nil
		st := toolProcStatus{
			Key:       proc.key,
			Tool:      proc.tool,
			Pid:       0,
			Running:   running,
			StartedAt: proc.startedAt.Unix(),
		}
		if proc.cmd != nil && proc.cmd.Process != nil {
			st.Pid = proc.cmd.Process.Pid
		}
		if running {
			out.Running++
		} else {
			out.Exited++
		}
		out.List = append(out.List, st)
	}
	return out
}

// toolProcStatus 单个进程状态
type toolProcStatus struct {
	Key       string `json:"key"`
	Tool      string `json:"tool"`
	Pid       int    `json:"pid"`
	Running   bool   `json:"running"`
	StartedAt int64  `json:"startedAt"`
}

// toolStatusResult app_tool_status 返回
type toolStatusResult struct {
	Running int              `json:"running"`
	Exited  int              `json:"exited"`
	List    []toolProcStatus `json:"list"`
}

// StopPluginProcs 停止指定插件拉起的全部工具进程（tool 空=全部；插件重载/节点退出时兜底调用）。
// tool 参数按 matchProcKey 匹配：精确 Key、tool 名（含其全部 #n 实例）。
func (m *PluginManager) StopPluginProcs(pluginUUID, tool string) int {
	m.procMu.Lock()
	byKey, ok := m.procs[pluginUUID]
	if !ok {
		m.procMu.Unlock()
		return 0
	}
	victims := make([]*spawnedProc, 0, len(byKey))
	for key, proc := range byKey {
		if matchProcKey(key, tool) {
			victims = append(victims, proc)
			delete(byKey, key)
		}
	}
	if len(byKey) == 0 {
		delete(m.procs, pluginUUID)
	}
	m.procMu.Unlock()
	for _, proc := range victims {
		m.stopProc(proc)
	}
	return len(victims)
}

// StopAllProcs 节点退出时停止全部插件进程
func (m *PluginManager) StopAllProcs() {
	m.procMu.Lock()
	uuids := make([]string, 0, len(m.procs))
	for u := range m.procs {
		uuids = append(uuids, u)
	}
	m.procMu.Unlock()
	for _, u := range uuids {
		m.StopPluginProcs(u, "")
	}
}

// httpRequest 本机回环 HTTP 请求（插件与自启本地服务交互）
func (m *PluginManager) httpRequest(req httpRequestRequest) httpRequestResult {
	if err := loopbackOnly(req.URL); err != nil {
		return httpRequestResult{Error: err.Error()}
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	timeout := defaultHTTPTimeout
	if req.TimeoutMs > 0 {
		timeout = time.Duration(req.TimeoutMs) * time.Millisecond
		if timeout > 10*time.Minute {
			timeout = 10 * time.Minute
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var rd *bytes.Reader
	if req.Body != "" {
		rd = bytes.NewReader([]byte(req.Body))
	} else {
		rd = bytes.NewReader(nil)
	}
	hreq, err := http.NewRequestWithContext(ctx, method, req.URL, rd)
	if err != nil {
		return httpRequestResult{Error: err.Error()}
	}
	for k, v := range req.Headers {
		hreq.Header.Set(k, v)
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(hreq)
	if err != nil {
		return httpRequestResult{Error: err.Error()}
	}
	defer resp.Body.Close()
	raw := make([]byte, 0, 4096)
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if len(raw)+n > httpBodyLimit {
				raw = append(raw, buf[:httpBodyLimit-len(raw)]...)
				break
			}
			raw = append(raw, buf[:n]...)
		}
		if rerr != nil {
			break
		}
	}
	return httpRequestResult{Status: resp.StatusCode, Body: string(raw)}
}

// ── wasm 宿主函数 wrapper（host.go registerHostFunctions 注册）──────────────

// hostSpawnTool app_spawn_tool(tool, runtime, argsJSON) → spawnResult JSON：
// 后台拉起插件 tools/<tool>/ 下的工具进程（不等待退出），stdout/stderr 落
// data/toollogs/<tool>.log。授权/路径/黑名单校验复用 app_exec_tool 同一套。
func hostSpawnTool(env *hostEnv) func(ctx context.Context, m api.Module, tp, tl, rp, rl, ap, al, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, tp, tl, rp, rl, ap, al, op, oc uint32) uint32 {
		tool := readWasmString(m, tp, tl)
		runtimeName := readWasmString(m, rp, rl)
		argsJSON := readWasmString(m, ap, al)
		var req spawnRequest
		_ = json.Unmarshal([]byte(argsJSON), &req)
		out, _ := json.Marshal(env.manager.spawnTool(env.plugin, tool, runtimeName, req))
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// hostStopTool app_stop_tool(tool) → {"stopped":n}：停止本插件拉起的工具进程（tool 空=全部）。
func hostStopTool(env *hostEnv) func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
		tool := readWasmString(m, tp, tl)
		n := env.manager.StopPluginProcs(env.plugin.UUID, tool)
		out, _ := json.Marshal(map[string]int{"stopped": n})
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// hostHTTPRequest app_http_request(reqJSON) → httpRequestResult JSON：仅限本机回环地址。
func hostHTTPRequest(env *hostEnv) func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
		reqJSON := readWasmString(m, rp, rl)
		var req httpRequestRequest
		_ = json.Unmarshal([]byte(reqJSON), &req)
		out, _ := json.Marshal(env.manager.httpRequest(req))
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ============================================================
// app_http_replay —— 经代理重放 HTTP 请求（2026-09-26 插件化改造新增，通用能力）
//
// 与 app_http_request 的区别：app_http_request 是"插件与自启本地服务交互"
// （仅限回环、保留响应体）；app_http_replay 是"把任务流量重放给外部检测工具"
// （例：xray 监听 7777，重放代理指向它，任务数据包全部喂给 xray 被动分析）——
// 目标是**被扫描的站点**（不限回环）、经显式代理发送、响应体直接丢弃
// （重放只关心请求送达，不关心响应）、HTTPS 忽略证书错误（内网/自签常态）。
// async=true 时宿主 goroutine 发送并立即返回（OnTaskPacket 钩子要求快进快出）。
// ============================================================

// replayRequest app_http_replay 请求参数
type replayRequest struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	// Headers 还原的请求头。Host 会被写入 http.Request.Host（支持虚拟主机 / Host 注入 POC 回放）；
	// Content-Length/Connection 仍由 HTTP 库接管。
	Headers   map[string]string `json:"headers"`
	Body      string            `json:"body"`
	Proxy     string            `json:"proxy"`     // 重放代理（如 http://127.0.0.1:7777）；空=直连
	TimeoutMs int               `json:"timeoutMs"` // 默认/上限 30s
	Async     bool              `json:"async"`     // true=后台发送立即返回（不回传 status）
	// CaptureResponse 把响应原文（状态行+协议头+body，限长）与耗时一并回传（2026-10-15 新增）。
	// 用途：插件要把"请求/响应数据包"作为**漏洞证明**写进扫描结果（如 sqlmap 插件按命中 payload
	// 构造 POC 报文回放取证）；默认 false 保持原语义（响应体丢弃，只回 status）。
	CaptureResponse bool `json:"captureResponse"`
}

// replayResult app_http_replay 返回
type replayResult struct {
	Started bool   `json:"started"` // async=true 时表示已转后台发送
	Status  int    `json:"status"`  // 响应状态码（async=false 时有效；失败=0）
	Error   string `json:"error"`
	// 以下字段仅在 CaptureResponse=true 时填充
	Response      string `json:"response,omitempty"`      // 原始响应报文（状态行+协议头+空行+body）
	ResponseBytes int    `json:"responseBytes,omitempty"` // 响应体实际大小（未截断时等于 body 长度）
	ResponseCut   bool   `json:"responseCut,omitempty"`   // 响应体是否被截断（超上限）
	TimeMs        int64  `json:"timeMs,omitempty"`        // 请求耗时毫秒（时间盲注证明的关键观察量）
	RequestLine   string `json:"requestLine,omitempty"`   // 实际发出的请求行（方法 + URI）
}

// replayMaxTimeoutMs 单次重放超时上限
const replayMaxTimeoutMs = 30 * 1000

// replayCaptureBodyLimit 回传响应体上限（插件侧读取缓冲 256KB，留足余量给协议头与 JSON 包装）
const replayCaptureBodyLimit = 64 * 1024

// replayViaProxy 经代理发送一次重放请求（默认丢弃响应体；CaptureResponse=true 时回传响应原文与耗时）
func replayViaProxy(req replayRequest) replayResult {
	target := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
		return replayResult{Error: "URL 缺少 http/https 协议: " + target}
	}
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return replayResult{Error: "URL 解析失败: " + target}
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	timeout := defaultHTTPTimeout
	if req.TimeoutMs > 0 {
		timeout = time.Duration(req.TimeoutMs) * time.Millisecond
		if timeout > replayMaxTimeoutMs*time.Millisecond {
			timeout = replayMaxTimeoutMs * time.Millisecond
		}
	}
	if len(req.Body) > replayBodyLimit {
		return replayResult{Error: "请求体超出上限（4MB）"}
	}
	transport := &http.Transport{
		TLSClientConfig: tlsConfigInsecure,
	}
	if proxy := strings.TrimSpace(req.Proxy); proxy != "" {
		proxyURL, perr := url.Parse(proxy)
		if perr != nil || proxyURL.Host == "" {
			return replayResult{Error: "代理地址解析失败: " + proxy}
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // 重放语义：不跟随跳转
		},
	}
	var bodyReader *bytes.Reader
	if req.Body != "" {
		bodyReader = bytes.NewReader([]byte(req.Body))
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	hreq, err := http.NewRequest(method, target, bodyReader)
	if err != nil {
		return replayResult{Error: err.Error()}
	}
	if req.Body != "" {
		hreq.ContentLength = int64(len(req.Body))
	}
	for k, v := range req.Headers {
		name := strings.TrimSpace(k)
		switch strings.ToLower(name) {
		case "host":
			// Host 用 http.Request.Host 设置，不能塞进 Header 再被 HTTP 库覆盖：
			// sqlmap 插件的 Host 注入 POC / 虚拟主机证据依赖它回放到原始 vhost。
			if v != "" {
				hreq.Host = v
			}
			continue
		case "content-length", "connection":
			continue // 由 HTTP 库接管
		}
		if name != "" && v != "" {
			hreq.Header.Set(name, v)
		}
	}
	startedAt := time.Now()
	resp, err := client.Do(hreq)
	if err != nil {
		return replayResult{Error: err.Error()} // 代理未就绪/目标不可达都是常态，插件侧静默
	}
	elapsed := time.Since(startedAt).Milliseconds()
	if !req.CaptureResponse {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		return replayResult{Status: resp.StatusCode}
	}
	defer resp.Body.Close()
	// 取证路径：抓响应体（限长）→ 组装与 POC 扫描同形的原始响应报文
	raw := make([]byte, 0, 8192)
	buf := make([]byte, 32*1024)
	cut := false
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if len(raw)+n > replayCaptureBodyLimit {
				raw = append(raw, buf[:replayCaptureBodyLimit-len(raw)]...)
				cut = true
				break
			}
			raw = append(raw, buf[:n]...)
		}
		if rerr != nil {
			break
		}
	}
	var sb strings.Builder
	statusLine := strings.TrimSpace(resp.Proto + " " + resp.Status)
	if statusLine == "" {
		statusLine = fmt.Sprintf("HTTP/1.1 %d", resp.StatusCode)
	}
	sb.WriteString(statusLine + "\r\n")
	names := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		for _, v := range resp.Header[k] {
			sb.WriteString(k + ": " + v + "\r\n")
		}
	}
	sb.WriteString("\r\n")
	sb.Write(raw)
	return replayResult{
		Status:        resp.StatusCode,
		Response:      sb.String(),
		ResponseBytes: len(raw),
		ResponseCut:   cut,
		TimeMs:        elapsed,
		RequestLine:   method + " " + u.RequestURI(),
	}
}

// hostHTTPReplay app_http_replay(reqJSON) → replayResult JSON
func hostHTTPReplay(env *hostEnv) func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
		reqJSON := readWasmString(m, rp, rl)
		var req replayRequest
		_ = json.Unmarshal([]byte(reqJSON), &req)
		res := replayResult{Started: req.Async}
		if req.Async {
			// 后台发送：钩子快进快出（每个数据包都进钩子，同步等待会把分发循环拖死）
			go replayViaProxy(req)
		} else {
			res = replayViaProxy(req)
			res.Started = false
		}
		out, _ := json.Marshal(res)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// hostToolStatus app_tool_status(tool) → toolStatusResult JSON：本插件进程存活状态。
// tool 空=全部；tool 名匹配其全部实例（key 前缀），精确 key 只匹配单实例。
func hostToolStatus(env *hostEnv) func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, tp, tl, op, oc uint32) uint32 {
		tool := readWasmString(m, tp, tl)
		out, _ := json.Marshal(env.manager.toolStatus(env.plugin.UUID, tool))
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}
