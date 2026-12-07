package wasmApp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 应用插件管理器
//
// 职责：
//   - 扫描 scan-poc/plugin 目录，加载全部扫描目标 WASM 应用插件；
//   - 维护插件运行时（lazy：首次钩子调用时才编译，编译后缓存能力表）；
//   - 对外提供各业务钩子的调用入口（TCP 收发 / 任务启动过滤 / MITM 流量处理）；
//   - 稳定性保障：同一插件串行执行 + 超时 watchdog + poisoned 运行时自动重建。
// ============================================================

// PluginManager 扫描节点应用 WASM 插件管理器
type PluginManager struct {
	mu            sync.RWMutex
	plugins       map[string]*Plugin        // uuid → 插件元数据
	holders       map[string]*runtimeHolder // uuid → 运行时（poisoned 后重建）
	reinjectDepth atomic.Int32              // app_tcp_received_data 重注入深度（防死循环）
	sendHookOn    atomic.Bool               // TcpDataSendHook 防重入（插件内 app_send_tcp 触发时跳过）
	enabled       bool
	dir           string                             // 插件根目录（相对运行目录：poc/plugin）
	timeout       time.Duration                      // 默认执行超时：30 秒
	maxTimeout    time.Duration                      // app_set_timeout 硬上限：5 分钟
	maxPlugins    int                                // 最多加载插件数（防滥用）
	toolAuth      *ToolAuth                          // 外部工具授权表（nil 时懒加载）
	envMu         sync.RWMutex                       // toolEnv 保护锁（TCP 下发/注册上报读 与 插件执行读 并发）
	envLoadOnce   sync.Once                          // pluginToolEnv.json 只从磁盘加载一次（文件缺失时不反复读盘）
	toolEnv       *ToolEnv                           // GUI 下发的 java/python 环境路径（**显式配置**，可为空；生效值见 EffectiveToolEnv）
	toolAuthFile  string                             // 授权文件路径（空=默认 ScanConfig/pluginToolAuth.json）
	fsGrant       *FsGrant                           // 系统文件访问授权表（节点侧副本，权威在控制器）
	toolScheduler *ToolScheduler                     // 外部工具执行任务队列（并发池，防主机卡死）
	procMu        sync.Mutex                         // procs 保护锁（app_spawn_tool 常驻进程表）
	procs         map[string]map[string]*spawnedProc // pluginUUID → tool → 常驻进程（app_spawn_tool）
}

// Manager 全局应用插件管理器
var Manager = &PluginManager{
	plugins:    map[string]*Plugin{},
	holders:    map[string]*runtimeHolder{},
	enabled:    true,
	dir:        "",
	timeout:    30 * time.Second,
	maxTimeout: 5 * time.Minute,
	maxPlugins: 50,
}

// LoadAll 扫描应用插件目录并加载全部插件（元数据级；运行时在首次钩子调用时 lazy 编译）。
// 返回 (已加载, 跳过) 列表。
func (m *PluginManager) LoadAll() (loaded, skipped []string) {
	root := m.rootDir()
	all := scanPluginRoot(root)
	m.mu.Lock()
	// 关闭并清空旧运行时
	for uuid, h := range m.holders {
		h.close()
		delete(m.holders, uuid)
	}
	m.plugins = map[string]*Plugin{}
	// 爬虫接管登记表一并清空（2026-11-06）：重载后由各插件的应用_Init 重新登记，
	// 被删除/未加载的插件不会残留悬挂配置（内置爬虫读不到登记 = 自动回到默认引擎）。
	ResetCrawlerTakeovers()
	m.procMu.Lock()
	staleProcs := m.procs
	m.procs = map[string]map[string]*spawnedProc{}
	m.procMu.Unlock()
	// 重载即回收全部常驻工具进程（插件包更新/配置更新场景；下次任务插件会重新拉起）
	go func() {
		for _, byTool := range staleProcs {
			for _, proc := range byTool {
				m.stopProc(proc)
			}
		}
	}()
	// 文件访问授权表（懒加载一次）：插件加载时按 uuid 注入各自的授权快照，
	// 运行时放行判定只认这张表 —— 缺省即全关，授权从不随插件包来。
	if m.fsGrant == nil {
		m.fsGrant = NewFsGrant(nodeFsGrantPath())
	}
	for _, p := range all {
		if len(m.plugins) >= m.maxPlugins {
			skipped = append(skipped, p.UUID+"(超出 maxPlugins)")
			continue
		}
		if p.SignStatus == SignFailed {
			// 签名校验失败（有 sig.json 但验签不过）禁止加载
			skipped = append(skipped, p.UUID+"("+p.SignStatus+")")
			continue
		}
		m.plugins[p.UUID] = p
		p.FsGrants = m.fsGrant.Snapshot(p.UUID)
		// 插件包自带 fsaccess.json 声明 ⇒ 宿主代为登记进中央注册表
		// （插件代码没主动调 app_register_fs_entry 也能进表；登记≠放行）
		ReportFsAccessDeclarations(p)
		loaded = append(loaded, p.UUID)
	}
	m.mu.Unlock()
	// 初始化工具授权表并请求 GUI 确认（未授权/授权失效的工具）
	m.ensureToolAuth()
	m.loadToolEnvFromFile()
	// 启动探测：对导出「应用_Init」的插件调用一次，收集 [INIT] 的能力点与工具清单，
	// 保证后续钩子调用前的门控（tools.exec 授权检查等）能拿到声明。
	for _, p := range m.pluginsSnapshot() {
		if !m.pluginHasCapability(p, HookInit) {
			continue
		}
		if _, err := m.invoke(p, HookInit, []byte(`{}`)); err != nil {
			pluginLogf("插件[%s] 应用_Init 启动探测失败: %v", p.UUID, err)
		}
	}
	m.requestPendingToolAuth()
	return loaded, skipped
}

// Reload 重载全部应用插件（关闭旧运行时后重新扫描加载）
func (m *PluginManager) Reload() ([]string, []string) { return m.LoadAll() }

// rootDir 返回应用插件根目录
func (m *PluginManager) rootDir() string {
	if m.dir != "" {
		return m.dir
	}
	return appPluginRoot()
}

// Enabled 应用插件功能开关
func (m *PluginManager) Enabled() bool { return m.enabled }

// SetEnabled 设置开关（预留配置项）
func (m *PluginManager) SetEnabled(v bool) { m.enabled = v }

// SetTimeout 设置默认执行超时（供配置/测试调整）
func (m *PluginManager) SetTimeout(d time.Duration) {
	if d > 0 {
		m.timeout = d
	}
}

// SetToolAuthFile 设置授权文件路径（测试/配置用）
func (m *PluginManager) SetToolAuthFile(path string) { m.toolAuthFile = path }

// SetToolEnv 设置 GUI 下发的环境路径（java/python 的**显式配置**，空串表示"该字段未配置"）
func (m *PluginManager) SetToolEnv(env *ToolEnv) {
	m.envMu.Lock()
	defer m.envMu.Unlock()
	if env == nil {
		m.toolEnv = nil
		return
	}
	cp := *env
	m.toolEnv = &cp
}

// ToolEnv 返回当前**显式配置**的工具环境（可能为 nil / 字段为空）
func (m *PluginManager) ToolEnv() *ToolEnv {
	m.envMu.RLock()
	defer m.envMu.RUnlock()
	if m.toolEnv == nil {
		return nil
	}
	cp := *m.toolEnv
	return &cp
}

// EffectiveToolEnv 返回当前**生效**的 java/python 目录：显式配置优先，未配置的字段
// 用本机自动探测值兜底（2026-10-19）。
//
// 语义（与 GUI「外部工具环境」两个输入框一致）：
//   - 用户填了 → 用用户填的（哪怕探测得到别的）；
//   - 用户留空（含清空后保存）→ 用自动探测值，外部工具照样能跑起来，不需要用户手敲路径。
func (m *PluginManager) EffectiveToolEnv() ToolEnv {
	// 先把磁盘上的显式配置补进来（懒加载一次）：注册上报可能发生在插件目录加载之前，
	// 那时若只探测不读盘，会把"用户已保存的路径"误报成探测值。
	m.loadToolEnvFromFile()
	env := DetectedToolEnv()
	explicit := m.ToolEnv()
	if explicit == nil {
		return env
	}
	if v := strings.TrimSpace(explicit.JavaPath); v != "" {
		env.JavaPath = v
	}
	if v := strings.TrimSpace(explicit.PythonPath); v != "" {
		env.PythonPath = v
	}
	return env
}

// SetToolScheduler 设置外部工具调度器（测试/配置用；nil 时自动创建默认 2 并发）
func (m *PluginManager) SetToolScheduler(s *ToolScheduler) { m.toolScheduler = s }

// Plugins 返回当前已加载插件快照（测试/调试用）
func (m *PluginManager) Plugins() []*Plugin {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p)
	}
	return out
}

// HasAnyCapability 是否有任意插件实现了指定钩子（快速跳过整类钩子调用）
func (m *PluginManager) HasAnyCapability(exportName string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.plugins {
		// 元数据里已缓存过能力 → 直接命中
		if len(p.Capabilities) > 0 {
			if p.Capabilities[exportName] {
				return true
			}
			continue
		}
		// 尚未编译过 → 无法确定，视为可能具有（交给 pluginHasCapability 精确判断）
		return true
	}
	return false
}

// pluginHasCapability 判断单个插件是否实现指定钩子；未编译过则编译后判断。
func (m *PluginManager) pluginHasCapability(p *Plugin, exportName string) bool {
	m.mu.RLock()
	if len(p.Capabilities) > 0 || len(p.Declared) > 0 {
		// 双通道判定：导出函数自动检测（Capabilities）∪ [INIT] 声明（Declared）。
		// 最终是否真正调用仍由 invoke 内的 h.caps（实际导出）把关。
		ok := p.Capabilities[exportName] || p.Declared[exportName]
		m.mu.RUnlock()
		return ok
	}
	m.mu.RUnlock()
	// lazy 编译 + 能力检测
	h, err := m.holderFor(p)
	if err != nil {
		pluginLogf("插件[%s] 编译失败: %v", p.UUID, err)
		return false
	}
	m.mu.Lock()
	p.Capabilities = h.caps
	ok := p.Capabilities[exportName] || p.Declared[exportName]
	m.mu.Unlock()
	return ok
}

// pluginsSnapshot 返回当前插件切片快照（避免持有锁期间执行 wasm）
func (m *PluginManager) pluginsSnapshot() []*Plugin {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p)
	}
	return out
}

// holderFor 获取插件运行时；poisoned（上次超时）时重建，保证卡死插件不影响后续调用
func (m *PluginManager) holderFor(p *Plugin) (*runtimeHolder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.holders[p.UUID]; ok && !h.poisoned.Load() {
		return h, nil
	}
	h, err := newRuntimeHolder(p, m)
	if err != nil {
		return nil, err
	}
	m.holders[p.UUID] = h
	return h, nil
}

// invoke 执行插件钩子一次。
//
// 稳定性设计（防加载/执行卡死拖垮扫描进程）：
//   - 整个执行放在独立 goroutine，watchdog 定时器（默认 30s）超时立即返回错误；
//   - 插件内可调用 app_set_timeout(ms) 重置 watchdog（硬上限 maxTimeout，默认 5 分钟）；
//   - wazero 侧再叠一层 maxTimeout context，避免插件永久占用；
//   - watchdog 超时后把 runtimeHolder 标记 poisoned，下次调用自动重建运行时。
func (m *PluginManager) invoke(p *Plugin, exportName string, reqJSON []byte) (pluginOutput, error) {
	h, err := m.holderFor(p)
	if err != nil {
		return pluginOutput{}, err
	}
	if !h.caps[exportName] {
		// 能力表显示未实现 → 直接跳过（核心需求：不调用未实现的钩子）。
		// 若插件仅在 [INIT] 声明了该能力但未实际导出钩子函数，同样无法调用，记录提示。
		if p.Declared[exportName] {
			pluginLogf("插件[%s] 声明了能力 %s 但未导出对应钩子函数，无法调用（跳过）", p.UUID, exportName)
		}
		return pluginOutput{}, nil
	}
	// 防重入/防并发失控：
	//   插件在执行过程中通过 app_send_tcp / app_tcp_received_data 等主机函数
	//   再次触发本插件的钩子时，若继续等待 h.mu 会造成死锁；
	//   并发钩子事件到达时排队执行也会阻塞调用方（如 MITM 代理）。
	//   因此统一约定：**插件正在执行时，再次触发的钩子调用直接跳过**。
	if h.executing.Swap(true) {
		pluginLogf("插件[%s] 正在执行中，跳过本次 %s 调用（防阻塞/死锁）", p.UUID, exportName)
		return pluginOutput{}, nil
	}
	defer h.executing.Store(false)
	type result struct {
		out pluginOutput
		err error
	}
	done := make(chan result, 1)
	// watchdog 定时器：默认 m.timeout，插件 app_set_timeout 可重置
	timer := time.NewTimer(m.timeout)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: fmt.Errorf("插件崩溃: %v", r)}
			}
		}()
		h.mu.Lock() // 同一插件同时只允许一个执行
		defer h.mu.Unlock()
		env := h.env
		env.mu.Lock()
		env.timeout = m.timeout
		env.mu.Unlock()
		// app_set_timeout 回调：重置 watchdog 定时器（硬上限 maxTimeout）
		env.setTimeout = func(ms int64) {
			d := time.Duration(ms) * time.Millisecond
			if d <= 0 || d > m.maxTimeout {
				d = m.maxTimeout
			}
			timer.Reset(d)
		}
		// wazero 硬上限 context：防止插件永久占用资源
		ctx, cancel := context.WithTimeout(context.Background(), m.maxTimeout)
		defer cancel()
		out, runErr := invokeHook(ctx, h, exportName, reqJSON)
		done <- result{out: out, err: runErr}
	}()
	select {
	case r := <-done:
		if !timer.Stop() {
			select { // 排空定时器通道，避免泄漏
			case <-timer.C:
			default:
			}
		}
		if r.err != nil {
			return pluginOutput{}, r.err
		}
		// 刷新 [INIT] 能力声明（与控制器 wasmPlugin 一致：每次执行后按最新声明更新）
		if len(r.out.declared) > 0 {
			m.refreshDeclared(p, r.out.declared)
		}
		if len(r.out.tools) > 0 {
			m.refreshTools(p, r.out.tools)
		}
		return r.out, nil
	case <-timer.C:
		// 兜底：即使 goroutine 卡死也不阻塞扫描进程，标记运行时中毒供下次重建
		h.poisoned.Store(true)
		return pluginOutput{}, fmt.Errorf("插件执行超时（默认 %s，可调用 app_set_timeout 调整）", m.timeout)
	}
}

// refreshDeclared 把 [INIT] 声明的能力点合并进插件元数据（增量合并，不清空旧声明）
func (m *PluginManager) refreshDeclared(p *Plugin, names []string) {
	if len(names) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.Declared == nil {
		p.Declared = map[string]bool{}
	}
	for _, n := range names {
		if n != "" {
			p.Declared[n] = true
		}
	}
}

// enterReinject / leaveReinject 控制 app_tcp_received_data 重注入深度（防插件死循环转发）
func (m *PluginManager) enterReinject() bool {
	if m.reinjectDepth.Add(1) > 5 {
		m.reinjectDepth.Add(-1)
		return false
	}
	return true
}

func (m *PluginManager) leaveReinject() { m.reinjectDepth.Add(-1) }

// refreshTools 合并 [INIT] 声明的外部工具清单
func (m *PluginManager) refreshTools(p *Plugin, tools []ToolDecl) {
	if len(tools) == 0 {
		return
	}
	m.mu.Lock()
	p.Tools = tools
	m.mu.Unlock()
}

// ============================================================
// 外部工具授权（用户确认流程）
//
// 流程：扫描节点启动 LoadAll 后收集插件声明的工具 → 发 ToolAuthRequest 给 GUI
// 弹窗确认 → GUI 回 ToolAuthConfirm → MarkAllowed/MarkDenied 持久化。
// 信任续用：同 机器指纹 + 工具 hash 下次启动直接跳过弹窗；任一变化重新请求。
// ============================================================

// ToolAuthRequest 单个插件的工具授权请求
type ToolAuthRequest struct {
	PluginUuid string         `json:"pluginUuid"`
	Tools      []ToolAuthItem `json:"tools"`
}

// ToolAuthItem 单个工具授权信息（含 hash，GUI 展示）
type ToolAuthItem struct {
	Name    string `json:"name"`
	Runtime string `json:"runtime"`
	Hash    string `json:"hash"`
	Path    string `json:"path"`
}

// ToolAuthRequestBatch 一次发给 GUI 的全部授权请求
type ToolAuthRequestBatch struct {
	NodeUuid string            `json:"nodeUuid"`
	Requests []ToolAuthRequest `json:"requests"`
}

// ToolAuthConfirmBatch GUI 确认结果
type ToolAuthConfirmBatch struct {
	NodeUuid  string             `json:"nodeUuid"`
	GuiUuid   string             `json:"guiUuid"` // 发起确认的 GUI 用户 UUID
	Decisions []ToolAuthDecision `json:"decisions"`
}

// ToolAuthDecision 单个工具确认结果
type ToolAuthDecision struct {
	PluginUuid string `json:"pluginUuid"`
	Tool       string `json:"tool"`
	Hash       string `json:"hash"`
	Allowed    bool   `json:"allowed"`
}

// ensureToolAuth 懒加载授权表
func (m *PluginManager) ensureToolAuth() *ToolAuth {
	if m.toolAuth != nil {
		return m.toolAuth
	}
	path := m.toolAuthFile
	if path == "" {
		path = filepath.Join(confGetDir(), "ScanConfig", "pluginToolAuth.json")
	}
	m.toolAuth = NewToolAuth(path)
	return m.toolAuth
}

// loadToolEnvFromFile 从 ScanConfig/pluginToolEnv.json 加载 GUI 下发的 java/python 环境路径。
// 只生效一次（sync.Once）：磁盘值一定早于任何 TCP 下发，若下发已先到就不要再拿磁盘旧值覆盖；
// 文件不存在也不反复读盘（本函数会被"注册上报/外部工具执行"等高频路径调用）。
func (m *PluginManager) loadToolEnvFromFile() {
	m.envLoadOnce.Do(func() {
		if m.ToolEnv() != nil {
			return
		}
		path := filepath.Join(confGetDir(), "ScanConfig", "pluginToolEnv.json")
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		var env ToolEnv
		if json.Unmarshal(data, &env) != nil {
			return
		}
		m.SetToolEnv(&env)
	})
}

// requestPendingToolAuth 收集所有未授权（含 hash/机器变化）的工具并发 TCP 请求给 GUI 确认。
// 已允许且 hash+机器不变的工具直接信任跳过；用户不确认 → 状态保持未授权，工具不会执行。
func (m *PluginManager) requestPendingToolAuth() {
	auth := m.ensureToolAuth()
	var requests []ToolAuthRequest
	for _, p := range m.pluginsSnapshot() {
		var items []ToolAuthItem
		for _, t := range p.Tools {
			hash := ""
			if exe, err := toolExecutable(p.Dir, t.Name); err == nil {
				hash, _ = sha256File(exe)
			}
			if st := auth.Status(p.UUID, t.Name, hash); st == AuthAllowed {
				continue // 同机器同 hash → 信任续用，跳过弹窗
			}
			items = append(items, ToolAuthItem{
				Name:    t.Name,
				Runtime: t.Runtime,
				Hash:    hash,
				Path:    filepath.Join("tools", t.Name),
			})
		}
		if len(items) > 0 {
			requests = append(requests, ToolAuthRequest{PluginUuid: p.UUID, Tools: items})
		}
	}
	if len(requests) == 0 {
		return
	}
	batch := ToolAuthRequestBatch{NodeUuid: conf.GConf.UUID, Requests: requests}
	if conf.Call.SendTcpDataJson != nil {
		_ = conf.Call.SendTcpDataJson(nil, "relayData", "ToolAuthRequest", "gui", conf.GConf.UUID, "ToolAuthRequest", batch)
	}
	pluginLogf("已向 GUI 发送 %d 个插件的工具授权请求", len(requests))
}

// HandleToolAuthConfirm 处理 GUI 的确认结果（允许/拒绝）
func (m *PluginManager) HandleToolAuthConfirm(data []byte) error {
	var batch ToolAuthConfirmBatch
	if err := jsonUnmarshalBytes(data, &batch); err != nil {
		return err
	}
	if batch.NodeUuid != "" && batch.NodeUuid != conf.GConf.UUID {
		return fmt.Errorf("授权确认节点不匹配: %s", batch.NodeUuid)
	}
	if batch.GuiUuid == "" {
		return fmt.Errorf("授权确认缺少 GUI UUID")
	}
	auth := m.ensureToolAuth()
	for _, d := range batch.Decisions {
		if d.Allowed {
			auth.MarkAllowed(d.PluginUuid, d.Tool, d.Hash, batch.GuiUuid)
			pluginLogf("GUI[%s] 授权插件[%s] 工具 %s", batch.GuiUuid, d.PluginUuid, d.Tool)
		} else {
			auth.MarkDenied(d.PluginUuid, d.Tool, d.Hash, batch.GuiUuid)
			pluginLogf("GUI[%s] 拒绝插件[%s] 工具 %s", batch.GuiUuid, d.PluginUuid, d.Tool)
		}
	}
	return nil
}

// RequestToolAuthToGUI 重新把待授权工具清单推送给 GUI（GUI 接入后查询补发，防消息过期）
func (m *PluginManager) RequestToolAuthToGUI() {
	m.requestPendingToolAuth()
}

// canExecTool 检查插件能否执行外部工具（能力声明 + 授权状态）
func (m *PluginManager) canExecTool(p *Plugin, tool, runtime string) error {
	if p == nil {
		return fmt.Errorf("插件为空")
	}
	if !p.Declared[CapToolsExec] {
		return fmt.Errorf("插件未声明 tools.exec 能力，禁止调用外部工具")
	}
	hash := ""
	if exe, err := toolExecutable(p.Dir, tool); err == nil {
		hash, _ = sha256File(exe)
	}
	auth := m.ensureToolAuth()
	switch auth.Status(p.UUID, tool, hash) {
	case AuthAllowed:
		return nil
	case AuthDenied:
		return fmt.Errorf("工具 %s 已被用户拒绝授权", tool)
	default:
		return fmt.Errorf("工具 %s 未获用户授权（请在 GUI 确认后重试）", tool)
	}
}

// execToolScheduled 通过全局任务队列执行外部工具（并发上限 + 排队 + 拒绝机制）。
func (m *PluginManager) execToolScheduled(p *Plugin, tool, runtime string, args []string) ExecResult {
	if m.toolScheduler == nil {
		m.toolScheduler = NewToolScheduler(defaultToolConcurrency)
	}
	return m.toolScheduler.run(func() ExecResult {
		// 用**生效值**（显式配置 ∪ 自动探测）：用户没手填路径时也能直接跑 python/jar
		env := m.EffectiveToolEnv()
		return execTool(p.Dir, tool, runtime, args, &env, defaultToolTimeout)
	})
}

// pluginLogf 应用插件调试日志（走 confType 日志；空 LangKey 时直接使用格式化文本）
//
// 落点是**系统日志**（log/system/scan-system-*.log），用于无任务上下文的钩子
// （MITM 请求/响应、TCP 收发）以及插件加载期日志。
func pluginLogf(format string, args ...any) {
	conf.LogDebug(conf.LogOption{}, format, args...)
}

// pluginTaskLogf 应用插件**任务维度**日志：写入 log/task/<taskIde>/ 任务日志。
//
// 用户要求（2026-10-15）："任务相关的日志必须放到 log/task/<task>/ 任务日志里"。
// 插件的三个任务钩子（应用_OnTaskStart/OnTaskPacket/OnTaskEnd）做的都是**任务上下文**里的
// 动作——拉外部工具进程、逐包提交检测、上报漏洞——排查"这个任务的插件到底干了什么"时
// 必须能在该任务的任务日志里按任务读到。此前它们统一走 pluginLogf（系统日志、不带任务归属），
// 于是任务日志里一行插件记录都没有，用户按任务排查时只能看到"插件毫无动静"。
//
// taskIde 为空（无任务归属）时退回系统日志，保证不丢日志。
func pluginTaskLogf(taskIde, format string, args ...any) {
	if strings.TrimSpace(taskIde) == "" {
		pluginLogf(format, args...)
		return
	}
	// 用 Info 级：任务日志文件在 LevelDebug 下各级都落盘（见 conf.InitLog），
	// 取 Info 同时让这些行进控制台与 GUI 日志信息区，便于实时观察。
	conf.TaskInfo(taskIde, conf.LogOption{}, format, args...)
}

// pluginTaskLogs 把插件本次执行采集到的 [LOG] 行逐条落到任务日志（见 pluginTaskLogf 说明）。
// 逐条而非整片打印：任务日志是给人按任务读的，Go 切片格式（[a b c]）会把换行也挤成一行。
func pluginTaskLogs(taskIde, uuid string, logs []string) {
	for _, l := range logs {
		if strings.TrimSpace(l) == "" {
			continue
		}
		pluginTaskLogf(taskIde, "插件[%s] %s", uuid, l)
	}
}
