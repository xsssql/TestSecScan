package pluginHost

// host.go —— AiAgent 插件宿主（wasm 运行时 + 生命周期），2026-10-13 新增
//
// ============================================================================
// 为什么要有这个包
// ============================================================================
// 此前 AiAgent 的插件是「**只落盘不执行**」：控制器把 Plugin/aiagent/<uuid> 分发下来，
// AiAgent 解压到 AiConfig/plugins/<uuid> 就没了（代码注释原文："挂载执行（session_start 等）
// 为预留：v1 仅落盘"）。于是同一个插件 id 在 AiAgent 端是一份**不会运行的空壳** ——
// 对"给第三方开发者当参考"这件事是硬伤（四端形态不对称）。
//
// 本包补上 AiAgent 侧的插件运行时，**与控制器 wasmPlugin 同构**（订阅式 + stdin/stdout
// 行协议），这样第三方插件作者在控制器端学会的写法，在 AiAgent 端几乎原样可用：
//
//	插件 init 里 Subscribe(command1, command2, commandA) 声明关心的消息
//	→ 宿主把命中的消息以 JSON 写入 stdin、调用模块 → 插件写 stdout 的 [INIT]/[RESP]
//
// ============================================================================
// 目录布局（与控制器 / 扫描节点的口径一致）
// ============================================================================
//
//	AiConfig/plugins/<uuid>/
//	  build/aiagent.wasm     ← 构建产物（优先 aiagent.wasm，否则 build/ 下任意 .wasm）
//	  info.yaml              ← 已随整包落盘（元数据）
//	  sig.json               ← 签名（可选；与控制器同一套 Ed25519 校验格式）
//
// ============================================================================
// 宿主函数（AiAgent 版，前缀 aia_）
// ============================================================================
//
//	aia_log(msg)                            日志
//	aia_read_file(path, out, cap) -> n      读本机文件（走插件目录沙箱，见下）
//	aia_write_file(path, data, len, out, cap) -> n  写本机文件
//	aia_register_fs_entry(json, out, cap) -> n      运行时登记沙箱条目
//	aia_set_timeout(ms)                     单次执行超时
//
// ★ 文件读写走「插件目录沙箱」（与 GUI / 控制器 / 扫描节点同一套注册表，由 aiFun 注入），
// 按「来源端=aiagent + 插件 id + 路径 + 权限位」判定；登记 ≠ 放行。
// ============================================================================

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/linuxMacWin"
)

// ── 依赖注入（避免 aiAgent → aiFun 反向依赖；由 aiFun 在启动时注册）──────────
//
// 与项目既有的 conf.Call.* 注入模式同款：业务包不直接依赖上层。
type FsGate interface {
	// ReadFile 经沙箱判定后读本机文件，返回 (内容, 错误文案)
	ReadFile(plugin, rawPath string) ([]byte, string)
	// WriteFile 经沙箱判定后写本机文件，返回 错误文案（空 = 成功）
	WriteFile(plugin, rawPath string, data []byte) string
	// RegisterEntry 运行时登记沙箱条目（登记 ≠ 放行）
	RegisterEntry(plugin, kind, path, reason string) string
	// CheckCapability 只做门禁判定、**不执行任何读写**。
	// 用于"能力型"操作（如 DNS —— 它不是文件，宿主自己要执行命令）：
	// 先判定放行，通过后再由宿主执行。返回空串 = 放行。
	CheckCapability(plugin, action, capabilityKey string) string
}

var (
	fsGateMu sync.RWMutex
	fsGate   FsGate
)

// SetFsGate 注入文件能力门禁（由 aiFun 在启动时调用）
func SetFsGate(g FsGate) {
	fsGateMu.Lock()
	fsGate = g
	fsGateMu.Unlock()
}

func currentFsGate() FsGate {
	fsGateMu.RLock()
	defer fsGateMu.RUnlock()
	return fsGate
}

// ── 插件模型 ──────────────────────────────────────────────────────────────

// Subscription 一条订阅（空字段=通配）
type Subscription struct {
	Command1 string `json:"command1"`
	Command2 string `json:"command2"`
	CommandA string `json:"commandA"`
}

// Plugin 一个已加载的 AiAgent 插件
type Plugin struct {
	UUID         string
	Name         string
	Dir          string
	WasmPath     string
	Subscribe    []Subscription
	Capabilities []string
	// 运行时
	mu       sync.Mutex // 同一插件串行执行（wasm 非线程安全）
	compiled wazero.CompiledModule
	rt       wazero.Runtime
}

// Msg 投递给插件的消息（与控制器 wasmPlugin 的 Msg 同构）
type Msg struct {
	UUID     string `json:"uuid"`
	Source   string `json:"source"`
	Command1 string `json:"command1"`
	Command2 string `json:"command2"`
	Command3 string `json:"command3"`
	Command4 string `json:"command4"`
	CommandA string `json:"commandA"`
	Data     string `json:"data"`
}

// initInfo [INIT] 行的解析结构（与控制器一致）
type initInfo struct {
	Name         string         `json:"name"`
	Version      string         `json:"version"`
	Subscribe    []Subscription `json:"subscribe"`
	Capabilities []string       `json:"capabilities"`
}

// handleResult [RESP] 行的解析结构
type handleResult struct {
	Handled bool   `json:"handled"`
	Error   string `json:"error"`
}

// ── 管理器 ────────────────────────────────────────────────────────────────

// Manager 全局插件管理器
type Manager struct {
	mu      sync.RWMutex
	root    string // AiConfig/plugins
	plugins map[string]*Plugin
	timeout time.Duration
	enabled bool
}

// NewManager 构造管理器（root = 插件根目录，如 <dir>/AiConfig/plugins）
func NewManager(root string) *Manager {
	return &Manager{
		root:    root,
		plugins: map[string]*Plugin{},
		timeout: 60 * time.Second,
		enabled: true,
	}
}

// DefaultRoot AiAgent 插件根目录（AiConfig/plugins）
func DefaultRoot() string { return filepath.Join(conf.GetDIr(), "AiConfig", "plugins") }

// defaultManager 进程级默认管理器（aiFun 启动时通过 SetDefault 设置）
var (
	defMu sync.RWMutex
	defM  *Manager
)

// SetDefault 设置进程级默认管理器（aiFun 启动时调用）
func SetDefault(m *Manager) {
	defMu.Lock()
	defM = m
	defMu.Unlock()
}

// Default 取进程级默认管理器（可能为 nil：未初始化时调用方应跳过）
func Default() *Manager {
	defMu.RLock()
	defer defMu.RUnlock()
	return defM
}

// LoadAll 扫描并加载全部插件（元数据级；运行时在首次投递消息时 lazy 编译）。
func (m *Manager) LoadAll() (loaded, skipped []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 释放旧运行时
	for _, p := range m.plugins {
		if p.rt != nil {
			_ = p.rt.Close(context.Background())
		}
	}
	m.plugins = map[string]*Plugin{}

	entries, err := os.ReadDir(m.root)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		uuid := e.Name()
		dir := filepath.Join(m.root, uuid)
		wasmPath := findWasm(dir)
		if wasmPath == "" {
			skipped = append(skipped, uuid)
			continue
		}
		m.plugins[uuid] = &Plugin{UUID: uuid, Name: uuid, Dir: dir, WasmPath: wasmPath}
		loaded = append(loaded, uuid)
	}
	sort.Strings(loaded)
	sort.Strings(skipped)
	return loaded, skipped
}

// findWasm 定位插件构建产物：优先 build/aiagent.wasm，否则 build/ 下任意 .wasm
func findWasm(dir string) string {
	buildDir := filepath.Join(dir, "build")
	if _, err := os.Stat(filepath.Join(buildDir, "aiagent.wasm")); err == nil {
		return filepath.Join(buildDir, "aiagent.wasm")
	}
	entries, err := os.ReadDir(buildDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".wasm") {
			return filepath.Join(buildDir, e.Name())
		}
	}
	return ""
}

// Plugins 当前插件快照（调试/测试用）
func (m *Manager) Plugins() []*Plugin {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UUID < out[j].UUID })
	return out
}

// SetTimeout 设置默认执行超时
func (m *Manager) SetTimeout(d time.Duration) {
	if d > 0 {
		m.timeout = d
	}
}

// HandleMessage 把一条消息投递给**所有订阅命中的**插件。
// 返回被处理的插件数（0 = 没有插件关心这条消息，调用方可走默认逻辑）。
//
// 投递是**隔离**的：单个插件执行失败/超时只记日志，不影响其它插件与主流程。
func (m *Manager) HandleMessage(msg Msg) int {
	m.mu.RLock()
	if !m.enabled {
		m.mu.RUnlock()
		return 0
	}
	list := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		list = append(list, p)
	}
	m.mu.RUnlock()

	handled := 0
	for _, p := range list {
		if !m.matches(p, msg) {
			continue
		}
		if _, err := m.invoke(p, msg); err != nil {
			conf.LogWarn(conf.LogOption{LangKey: "ai.PluginHost-01"},
				"插件[%s] 处理消息失败（cmd2=%s cmdA=%s）：%v", p.UUID, msg.Command2, msg.CommandA, err)
			continue
		}
		handled++
	}
	return handled
}

// matches 判断插件是否订阅了该消息（空字段 = 通配）
func (m *Manager) matches(p *Plugin, msg Msg) bool {
	// 尚未解析过 [INIT]（没订阅信息）：先跑一次 Init 拿声明
	if p.Subscribe == nil && p.compiled == nil {
		_, _ = m.invoke(p, Msg{CommandA: "__init__"})
	}
	for _, s := range p.Subscribe {
		if s.Command1 != "" && s.Command1 != msg.Command1 {
			continue
		}
		if s.Command2 != "" && s.Command2 != msg.Command2 {
			continue
		}
		if s.CommandA != "" && s.CommandA != msg.CommandA {
			continue
		}
		return true
	}
	return false
}

// invoke 编译（lazy）+ 实例化 + 调用插件，返回 [RESP] 行解析结果。
//
// ★ 关键：编译与实例化必须用**同一个 wazero.Runtime**（该 Runtime 上注册了 env 宿主函数）。
// 早先的实现"编译在 p.rt、实例化在新建的 r"⇒ 报
// "source module must be compiled before instantiation"（两个 Runtime 不通用）。
// 采用控制器 wasmPlugin 验证过的形态：**一个插件一个 Runtime**（holder），
// 编译一次、宿主函数绑定在 holder 上、每条消息新建模块实例 —— 兼顾复用与隔离。
func (m *Manager) invoke(p *Plugin, msg Msg) (handleResult, error) {
	var out handleResult
	if err := m.ensureHolder(p); err != nil {
		return out, err
	}

	msgJSON, _ := json.Marshal(msg)
	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	defer cancel()

	p.mu.Lock()
	defer p.mu.Unlock()

	var stdout, stderr bytes.Buffer
	var stdin bytes.Reader
	stdin = *bytes.NewReader(msgJSON)
	// ★ 每次执行 = 实例化 + 调 _start（与控制器 wasmPlugin 同一形态）。
	// 插件把 [INIT] 声明与 [RESP] 结果都写在 stdout，main 正常返回后 proc_exit(0)
	// 会被 wazero 当作错误返回 —— 只要 stdout 里已有 [RESP]，本次执行仍算成功。
	cfg := wazero.NewModuleConfig().
		WithArgs("aiagent-plugin").
		// 真实时钟/睡眠（2026-10-15，见 CLAUDE.md 3.656）：wazero 默认是「假时钟 + Sleep 立即返回」，
		// 不开这三项时**插件/来宾 wasm 里的 time.Sleep 不等待、time.Now() 被冻结**。
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().
		WithStdin(&stdin).
		WithStdout(&stdout).
		WithStderr(&stderr)
	mod, err := p.rt.InstantiateModule(ctx, p.compiled, cfg)
	if err != nil {
		return out, fmt.Errorf("实例化 wasm 失败: %w", err)
	}
	defer func() { _ = mod.Close(context.Background()) }()

	if startFn := mod.ExportedFunction("_start"); startFn != nil {
		if _, err := startFn.Call(ctx); err != nil {
			if ctx.Err() != nil {
				return out, fmt.Errorf("插件执行超时（%s）", m.timeout)
			}
			// proc_exit(0)：Go wasip1 main 正常返回时的既定行为，不算失败
			if !strings.Contains(stdout.String(), "[RESP]") {
				return out, fmt.Errorf("插件执行失败: %w (stdout=%q stderr=%q)", err, stdout.String(), stderr.String())
			}
		}
	} else {
		// WASI 命令模块无 _start 时退回导出调用
		hook := mod.ExportedFunction("plugin_handle")
		if hook == nil {
			return out, fmt.Errorf("插件既无 _start 也未导出 plugin_handle")
		}
		if _, err := hook.Call(ctx); err != nil {
			return out, fmt.Errorf("插件执行失败: %w", err)
		}
	}

	// 解析 stdout：[INIT] 刷新订阅/能力；[RESP] 取 handled
	m.parseStdout(p, stdout.String(), &out)
	return out, nil
}

// ensureHolder 惰性创建插件运行时（Runtime + WASI + env 宿主函数 + 编译模块）。
// 与控制器 pluginHolder 同款：一个插件一个 Runtime，反复投递复用（仅新建模块实例）。
func (m *Manager) ensureHolder(p *Plugin) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.compiled != nil {
		return nil
	}
	wasmBytes, err := os.ReadFile(p.WasmPath)
	if err != nil {
		return fmt.Errorf("读取 wasm 失败: %w", err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		_ = rt.Close(ctx)
		return fmt.Errorf("初始化 WASI 失败: %w", err)
	}
	env := &hostEnv{plugin: p}
	if err := registerHostFunctions(ctx, rt, env); err != nil {
		_ = rt.Close(ctx)
		return fmt.Errorf("注册宿主函数失败: %w", err)
	}
	compiled, err := rt.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = rt.Close(ctx)
		return fmt.Errorf("编译 wasm 失败: %w", err)
	}
	p.rt = rt
	p.compiled = compiled
	return nil
}

// parseStdout 解析插件 stdout：收集 [INIT]（订阅/能力）与 [RESP]（handled）
func (m *Manager) parseStdout(p *Plugin, out string, res *handleResult) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "[INIT] "):
			var ii initInfo
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "[INIT] ")), &ii) == nil {
				if len(ii.Subscribe) > 0 {
					p.Subscribe = ii.Subscribe
				}
				if len(ii.Capabilities) > 0 {
					p.Capabilities = ii.Capabilities
				}
				if ii.Name != "" {
					p.Name = ii.Name
				}
			}
		case strings.HasPrefix(line, "[RESP] "):
			var hr handleResult
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "[RESP] ")), &hr) == nil {
				*res = hr
			}
		}
	}
}

// Close 释放全部运行时（进程退出/重载时调用）
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.plugins {
		if p.rt != nil {
			_ = p.rt.Close(context.Background())
		}
	}
	m.plugins = map[string]*Plugin{}
}

// ── 宿主函数注册 ──────────────────────────────────────────────────────────

type hostEnv struct {
	plugin *Plugin
}

func registerHostFunctions(ctx context.Context, r wazero.Runtime, env *hostEnv) error {
	_, err := r.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(hostLog(env)).Export("aia_log").
		NewFunctionBuilder().WithFunc(hostReadFile(env)).Export("aia_read_file").
		NewFunctionBuilder().WithFunc(hostWriteFile(env)).Export("aia_write_file").
		NewFunctionBuilder().WithFunc(hostRegisterFsEntry(env)).Export("aia_register_fs_entry").
		NewFunctionBuilder().WithFunc(hostSetTimeout(env)).Export("aia_set_timeout").
		// DNS 语义化能力（2026-10-13）：Windows 在注册表、macOS 走 scutil —— 不是文件，
		// 文件接口覆盖不了；跨平台差异留在宿主（linuxMacWin），插件只表达语义。
		NewFunctionBuilder().WithFunc(hostDnsGet(env)).Export("aia_dns_get").
		NewFunctionBuilder().WithFunc(hostDnsSet(env)).Export("aia_dns_set").
		Instantiate(ctx)
	return err
}

func hostLog(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl uint32) {
	return func(ctx context.Context, m api.Module, pp, pl uint32) {
		conf.LogInfo(conf.LogOption{LangKey: "ai.PluginHost-02"}, "插件[%s] %s", env.plugin.UUID, readWasmString(m, pp, pl))
	}
}

// hostReadFile 读本机文件（走插件目录沙箱）。返回 {"ok":bool,"data":<base64>,"size":n,"error":""}
func hostReadFile(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
		raw := readWasmString(m, pp, pl)
		resp := map[string]any{"ok": false, "size": 0}
		g := currentFsGate()
		if g == nil {
			resp["error"] = "插件文件能力未就绪（宿主未注入门禁）"
		} else if data, errMsg := g.ReadFile(env.plugin.UUID, raw); errMsg != "" {
			resp["error"] = errMsg
		} else {
			resp["ok"] = true
			resp["data"] = base64.StdEncoding.EncodeToString(data)
			resp["size"] = len(data)
		}
		return writeJSON(m, op, oc, resp)
	}
}

// hostWriteFile 写本机文件（走插件目录沙箱）。返回 {"ok":bool,"size":n,"error":""}
func hostWriteFile(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl, dp, dl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, pp, pl, dp, dl, op, oc uint32) uint32 {
		raw := readWasmString(m, pp, pl)
		data := readWasmBytes(m, dp, dl)
		resp := map[string]any{"ok": false, "size": 0}
		g := currentFsGate()
		if g == nil {
			resp["error"] = "插件文件能力未就绪（宿主未注入门禁）"
		} else if errMsg := g.WriteFile(env.plugin.UUID, raw, data); errMsg != "" {
			resp["error"] = errMsg
		} else {
			resp["ok"] = true
			resp["size"] = len(data)
		}
		return writeJSON(m, op, oc, resp)
	}
}

// hostRegisterFsEntry 运行时登记沙箱条目。返回 {"ok":bool,"id":"","error":""}
func hostRegisterFsEntry(env *hostEnv) func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
		reqJSON := readWasmString(m, rp, rl)
		resp := map[string]any{"ok": false}
		var req struct {
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Path   string `json:"path"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
			resp["error"] = "登记请求解析失败: " + err.Error()
			return writeJSON(m, op, oc, resp)
		}
		g := currentFsGate()
		if g == nil {
			resp["error"] = "插件文件能力未就绪（宿主未注入门禁）"
			return writeJSON(m, op, oc, resp)
		}
		id := g.RegisterEntry(env.plugin.UUID, req.Kind, req.Path, req.Reason)
		resp["ok"] = true
		resp["id"] = id
		return writeJSON(m, op, oc, resp)
	}
}

func hostSetTimeout(env *hostEnv) func(ctx context.Context, m api.Module, ms uint32) {
	return func(ctx context.Context, m api.Module, ms uint32) {
		// AiAgent 侧超时由 Manager 统一控制，这里只作能力占位（记录意图）
		if ms > 0 {
			conf.LogDebug(conf.LogOption{LangKey: "ai.PluginHost-03"},
				"插件[%s] 请求执行超时 %dms（宿主按 Manager 默认超时执行）", env.plugin.UUID, ms)
		}
	}
}

// ── wasm 内存与输出辅助 ───────────────────────────────────────────────────

func readWasmString(m api.Module, ptr, length uint32) string {
	if length == 0 {
		return ""
	}
	data, ok := m.Memory().Read(ptr, length)
	if !ok {
		return ""
	}
	return string(data)
}

func readWasmBytes(m api.Module, ptr, length uint32) []byte {
	if length == 0 {
		return nil
	}
	data, ok := m.Memory().Read(ptr, length)
	if !ok {
		return nil
	}
	out := make([]byte, len(data))
	copy(out, data)
	return out
}

func writeJSON(m api.Module, ptr, cap uint32, v any) uint32 {
	out, _ := json.Marshal(v)
	if uint32(len(out)) > cap {
		out = out[:cap]
	}
	if len(out) > 0 {
		_ = m.Memory().Write(ptr, out)
	}
	return uint32(len(out))
}

// ---- aia_dns_get：读本机 DNS（走插件目录沙箱能力键 system.dns）----
// 返回 JSON {"ok":bool,"dnsAdapters":[{"Name","Index","Dns":[]}],"error":""}
func hostDnsGet(env *hostEnv) func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
		resp := map[string]any{"ok": false}
		g := currentFsGate()
		if g == nil {
			resp["error"] = "插件文件能力未就绪（宿主未注入门禁）"
		} else if errMsg := g.CheckCapability(env.plugin.UUID, "get", "system.dns"); errMsg != "" {
			resp["error"] = errMsg
		} else if adapters, err := linuxMacWin.GetDNSAdapters(); err != nil {
			resp["error"] = err.Error()
		} else {
			resp["ok"] = true
			resp["dnsAdapters"] = adapters
		}
		return writeJSON(m, op, oc, resp)
	}
}

// ---- aia_dns_set：设置本机 DNS（按网卡定向；空 Dns = 该网卡还原自动获取）----
// 入参 [{"Name":..,"Index":..,"Dns":[..]}]。返回 {"ok":bool,"error":""}
func hostDnsSet(env *hostEnv) func(ctx context.Context, m api.Module, dp, dl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, dp, dl, op, oc uint32) uint32 {
		resp := map[string]any{"ok": false}
		g := currentFsGate()
		if g == nil {
			resp["error"] = "插件文件能力未就绪（宿主未注入门禁）"
		} else if errMsg := g.CheckCapability(env.plugin.UUID, "set", "system.dns"); errMsg != "" {
			resp["error"] = errMsg
		} else {
			raw := readWasmString(m, dp, dl)
			var list []linuxMacWin.DNSAdapter
			if err := json.Unmarshal([]byte(raw), &list); err != nil {
				resp["error"] = "DnsAdapters 解析失败: " + err.Error()
			} else if len(list) == 0 {
				resp["error"] = "DnsAdapters 为空"
			} else {
				var firstErr error
				for _, a := range list {
					if err := linuxMacWin.SetDNSAdapter(a, a.Dns); err != nil && firstErr == nil {
						firstErr = err
					}
				}
				if firstErr != nil {
					resp["error"] = firstErr.Error()
				} else {
					resp["ok"] = true
				}
			}
		}
		return writeJSON(m, op, oc, resp)
	}
}
