// procman.go —— TSS 组件启动器的进程管理核心（框架无关）。
//
// 从浏览器版 main.go 重构而来：去掉 HTTP/SSE 层，日志与状态变更改为回调注入
// （Wails App 层注入 EventsEmit）。配置文件格式与浏览器版 launcher.json 完全兼容。
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	logRingCap     = 2000            // 每组件日志环形缓冲行数
	autoRestartGap = 3 * time.Second // 崩溃自动重启间隔
	startAllGap    = 800 * time.Millisecond
)

// ============================================================ 配置模型

type Component struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Group       string   `json:"group"`               // 分组名（前端按此折叠分区；空=未分组）
	Shell       string   `json:"shell"`               // 内嵌终端外壳：cmd(默认)/powershell/pwsh
	Kind        string   `json:"kind,omitempty"`      // 编辑弹窗的运行方式：go/node/python/custom（exe+args 才是真正执行的）
	RunKind     string   `json:"runKind,omitempty"`   // go：dir(目录/包) / file(单个 .go 文件) / pkg(导入路径)
	Target      string   `json:"target,omitempty"`    // go：运行目标（包目录/.go 文件）；python：脚本文件
	Script      string   `json:"script,omitempty"`    // node：在项目目录执行的命令
	ExtraArgs   string   `json:"extraArgs,omitempty"` // go/python：附加参数
	Enabled     bool     `json:"enabled"`
	Exe         string   `json:"exe"`         // 程序路径（cmd/npx/go 等命令亦可；cmd 转发必须带 /c）
	Args        string   `json:"args"`        // 参数串（空格分隔；双引号段可含空格）
	WorkDir     string   `json:"workDir"`     // 工作目录
	Env         []string `json:"env"`         // 额外环境变量，KEY=VALUE
	AutoRestart bool     `json:"autoRestart"` // 崩溃后自动重启（手动停止不触发）
}

// McpConfig MCP 服务的设置（随 launcher.json 落盘）。老配置没有 mcp 字段 ⇒ 未启用、无 Key。
type McpConfig struct {
	Enabled bool   `json:"enabled"`          // 总开关：关闭时带 MCP 标记的请求一律 403（见 mcpgate.go）
	ApiKey  string `json:"apiKey,omitempty"` // 访问 Key；为空 = 不校验。只约束 MCP 请求，浏览器界面不受影响
}

type Config struct {
	Port       int          `json:"port"` // 监听端口（设置页可改，重启后生效；命令行 -port 覆盖本次运行）
	Components []*Component `json:"components"`
	Mcp        *McpConfig   `json:"mcp,omitempty"`
}

// ============================================================ 日志环形缓冲

type LogLine struct {
	Ts   string `json:"ts"`
	Text string `json:"text"`
	Seq  int64  `json:"seq"` // 单调递增序号（MCP log_tail 增量拉取用；环形缓冲淘汰旧行不影响单调性）
}

type LogHub struct {
	mu     sync.Mutex
	ring   []LogLine
	seq    int64                 // 最新一行日志的序号
	subs   map[chan LogLine]bool // SSE 订阅者（web 版实时推送）
	closed bool
}

func NewLogHub() *LogHub { return &LogHub{subs: map[chan LogLine]bool{}} }

func (h *LogHub) Push(text string) {
	line := LogLine{Ts: time.Now().Format("15:04:05.000"), Text: strings.TrimRight(text, "\r\n")}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.seq++
	line.Seq = h.seq
	h.ring = append(h.ring, line)
	if len(h.ring) > logRingCap {
		h.ring = h.ring[len(h.ring)-logRingCap:]
	}
	for ch := range h.subs {
		select { // 慢订阅者丢行，绝不阻塞进程日志
		case ch <- line:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *LogHub) Subscribe() chan LogLine {
	ch := make(chan LogLine, 256)
	h.mu.Lock()
	if !h.closed {
		h.subs[ch] = true
	}
	h.mu.Unlock()
	return ch
}

func (h *LogHub) Unsubscribe(ch chan LogLine) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *LogHub) Backlog() []LogLine {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]LogLine, len(h.ring))
	copy(out, h.ring)
	return out
}

// BacklogAfter 返回序号大于 after 的日志行（after=0 等价 Backlog）。
func (h *LogHub) BacklogAfter(after int64) []LogLine {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := 0
	for ; i < len(h.ring); i++ {
		if h.ring[i].Seq > after {
			break
		}
	}
	out := make([]LogLine, len(h.ring)-i)
	copy(out, h.ring[i:])
	return out
}

func (h *LogHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
}

// pump 把进程 stdout/stderr 泵进 LogHub（行切分；1MB 缓冲兼容超长 JSON 行）。
func (h *LogHub) pump(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		h.Push(decodeConsoleLine(sc.Bytes())) // Windows 控制台 GBK → UTF-8（见 console_win.go）
	}
}

// ============================================================ 进程运行态

type ProcState struct {
	Status   string `json:"status"` // stopped / running / exited / crashed / failed
	PID      int    `json:"pid"`
	ExitInfo string `json:"exitInfo"`
	Restarts int    `json:"restarts"`
}

type StatusRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	ProcState
}

type Proc struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	pid      int
	status   string
	exitInfo string
	userStop bool // 手动停止 ⇒ 不算崩溃、不触发自动重启
	restarts int
}

func NewProc() *Proc { return &Proc{status: "stopped"} }

func (p *Proc) State() ProcState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return ProcState{Status: p.status, PID: p.pid, ExitInfo: p.exitInfo, Restarts: p.restarts}
}

func (p *Proc) Running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status == "running"
}

// ============================================================ 进程管理器

type ProcManager struct {
	mu      sync.Mutex
	cfg     *Config
	procs   map[string]*Proc
	hubs    map[string]*LogHub
	cfgPath string
	exeDir  string

	// 由宿主（Wails App）注入；均可为 nil
	OnLog    func(id string, line LogLine)
	OnStatus func(row StatusRow)
}

func NewProcManager() *ProcManager {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	return &ProcManager{
		procs:   map[string]*Proc{},
		hubs:    map[string]*LogHub{},
		cfgPath: filepath.Join(exeDir, "launcher.json"),
		exeDir:  exeDir,
	}
}

func (pm *ProcManager) CfgPath() string { return pm.cfgPath }

// ExeDir 返回启动器 exe 所在目录（终端默认工作目录兜底）。
func (pm *ProcManager) ExeDir() string { return pm.exeDir }

// Comp 按 ID 取组件配置（供 OpenTerminal 等使用）。
func (pm *ProcManager) Comp(id string) *Component {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	c := pm.compLocked(id)
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

// Hub 取某配置的运行日志 Hub（WebSocket 日志流用）。
func (pm *ProcManager) Hub(id string) *LogHub {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.hubs[id]
}

// Comps 返回全部组件配置的副本列表（UI 表格用）。
func (pm *ProcManager) Comps() []*Component {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	out := make([]*Component, 0, len(pm.cfg.Components))
	for _, c := range pm.cfg.Components {
		cp := *c
		out = append(out, &cp)
	}
	return out
}

// States 返回全部配置的运行状态快照（UI 表格用）。
func (pm *ProcManager) States() map[string]ProcState {
	m := make(map[string]ProcState, len(pm.procs))
	for id, p := range pm.collect() {
		m[id] = p
	}
	return m
}

// collect 收集全部运行状态；对标记为 running 的进程做存活探活，发现进程已被外部强杀
// （任务管理器 / taskkill /F 等）时，把内存状态修正为 exited，并记一条日志。
// ★这是"界面还显示停止按钮但进程其实已结束"的兜底修复：waitProc 靠 cmd.Wait() 感知退出，
//
//	但进程被外部强杀时未必及时/可靠触发，靠每次状态查询主动探活才能让前端按钮翻回来。
func (pm *ProcManager) collect() map[string]ProcState {
	pm.mu.Lock()
	type kv struct {
		id   string
		proc *Proc
	}
	items := make([]kv, 0, len(pm.procs))
	for id, p := range pm.procs {
		items = append(items, kv{id, p})
	}
	pm.mu.Unlock()

	out := make(map[string]ProcState, len(items))
	for _, it := range items {
		st := it.proc.State()
		if st.Status == "running" && !isProcessAlive(st.PID) {
			// 进程没了但内存还标记 running ⇒ 修正为 exited（进程被外部强杀）
			it.proc.mu.Lock()
			if it.proc.status == "running" && !it.proc.userStop {
				it.proc.status = "exited"
				it.proc.pid = 0
				it.proc.exitInfo = fmt.Sprintf("进程已被外部结束 %s", time.Now().Format("15:04:05"))
				it.proc.mu.Unlock()
				st = ProcState{Status: "exited", ExitInfo: it.proc.exitInfo}
				pm.mu.Lock()
				if h := pm.hubs[it.id]; h != nil {
					h.Push("■ 进程已结束（可能被外部强制结束）")
				}
				pm.mu.Unlock()
			} else {
				it.proc.mu.Unlock()
				st = it.proc.State()
			}
		}
		out[it.id] = st
	}
	return out
}

// UpsertComp 新增或替换配置并落盘（walk 编辑对话框保存）。
func (pm *ProcManager) UpsertComp(c *Component) error {
	if c == nil || strings.TrimSpace(c.Name) == "" {
		return errors.New("名称不能为空")
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	replaced := false
	for i, x := range pm.cfg.Components {
		if x.ID == c.ID {
			pm.cfg.Components[i] = c
			replaced = true
			break
		}
	}
	if !replaced {
		pm.cfg.Components = append(pm.cfg.Components, c)
	}
	pm.syncRuntimeLocked(pm.cfg)
	return pm.saveConfigFile(pm.cfg)
}

// RemoveComp 删除配置并落盘；若在运行先停掉。
func (pm *ProcManager) RemoveComp(id string) {
	pm.mu.Lock()
	var kept []*Component
	var proc *Proc
	for _, c := range pm.cfg.Components {
		if c.ID == id {
			proc = pm.procs[id]
			continue
		}
		kept = append(kept, c)
	}
	pm.cfg.Components = kept
	pm.syncRuntimeLocked(pm.cfg)
	_ = pm.saveConfigFile(pm.cfg)
	pm.mu.Unlock()
	if proc != nil && proc.Running() {
		// syncRuntimeLocked 已标记 userStop 并杀树，这里等收尾即可
		_ = proc.State()
	}
}

// Init 启动期调用：读取（首跑生成）配置并注册运行态 map。
// ★首启必须走这里：否则 procs/hubs 为空，Start 会报"组件不存在"（浏览器版踩过）。
func (pm *ProcManager) Init() {
	pm.mu.Lock()
	pm.cfg = pm.loadConfig()
	pm.syncRuntimeLocked(pm.cfg)
	pm.normalizeLocked() // 老配置补默认端口 / 空 MCP 设置
	pm.mu.Unlock()
}

func (pm *ProcManager) Config() *Config {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.cfg
}

// ============================================================ 设置（端口 / MCP）

// normalizeLocked 补齐老配置缺省的字段（调用方必须已持 pm.mu）：端口非法则回默认，mcp 缺失则视为未启用。
func (pm *ProcManager) normalizeLocked() {
	if pm.cfg.Port < 1 || pm.cfg.Port > 65535 {
		pm.cfg.Port = 18799
	}
	if pm.cfg.Mcp == nil {
		pm.cfg.Mcp = &McpConfig{}
	}
}

// Settings 设置的只读快照。
type Settings struct {
	Port        int       `json:"port"`        // 配置里的监听端口（重启后生效）
	CurrentPort int       `json:"currentPort"` // 本次运行实际监听的端口
	Mcp         McpConfig `json:"mcp"`         // MCP 服务设置
	RestartNeed bool      `json:"restartNeed"` // 端口已改但尚未重启
}

func (pm *ProcManager) GetSettings(currentPort int) Settings {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.normalizeLocked()
	return Settings{Port: pm.cfg.Port, CurrentPort: currentPort,
		Mcp: *pm.cfg.Mcp, RestartNeed: pm.cfg.Port != currentPort}
}

// SetSettings 保存端口与 MCP 设置并落盘。端口在 1..65535；Key 只允许可见 ASCII（不含空白），最长 128。
func (pm *ProcManager) SetSettings(port int, mcp McpConfig) error {
	if port < 1 || port > 65535 {
		return errors.New("端口必须在 1..65535 之间")
	}
	for _, c := range mcp.ApiKey {
		if c <= 32 || c > 126 {
			return errors.New("API Key 只能包含可见 ASCII 字符（不含空格）")
		}
	}
	if len(mcp.ApiKey) > 128 {
		return errors.New("API Key 最长 128 个字符")
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.normalizeLocked()
	pm.cfg.Port = port
	pm.cfg.Mcp = &McpConfig{Enabled: mcp.Enabled, ApiKey: mcp.ApiKey}
	return pm.saveConfigFile(pm.cfg)
}

// loadConfig 读 launcher.json；首跑生成预设。
// ★GUI 组件：pnpm run dev 这类命令必须经 cmd /c 转发（pnpm 是 .cmd shim；
// 直接 exec pnpm 在 CreateProcess 下不稳定）。注意 "$null" 是 PowerShell 语法。
func (pm *ProcManager) loadConfig() *Config {
	data, err := os.ReadFile(pm.cfgPath)
	if err == nil {
		var cfg Config
		if json.Unmarshal(data, &cfg) == nil && len(cfg.Components) > 0 {
			return &cfg
		}
		log.Printf("launcher.json 解析失败或为空，改用默认预设: %v", err)
	}
	cfg := pm.defaultConfig()
	if err := pm.saveConfigFile(cfg); err != nil {
		log.Printf("首跑写默认配置失败: %v", err)
	}
	return cfg
}

// defaultConfig 首跑预设：定位是「开发调试运行配置管理器」（GoLand 式 run config），
// 预设全部为源码 dev 命令（go run / pnpm dev），不是 release 产物。
// ★cmd 转发必须带 /c（pnpm/go 都是 .cmd shim 或需要参数透传）；"$null" 是 PowerShell 语法。
func (pm *ProcManager) defaultConfig() *Config {
	relDir := func(parts ...string) string {
		p := filepath.Join(pm.exeDir, filepath.Join(parts...))
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		return "" // 目录不存在就留空，用户自己填
	}
	return &Config{
		Port: 18799, // 仅兼容旧配置格式
		Components: []*Component{
			{ID: "controller", Name: "控制器 (go run)", Group: "核心服务", Enabled: true,
				Kind: "go", Target: "./cmd/TestSecController",
				Exe: "cmd", Args: "/c go run ./cmd/TestSecController", WorkDir: relDir("..", "TestSecController")},
			{ID: "scanner", Name: "扫描节点 (go run)", Group: "核心服务", Enabled: true,
				Kind: "go", Target: "./cmd",
				Exe: "cmd", Args: "/c go run ./cmd", WorkDir: relDir("..", "TestSecScanClient")},
			{ID: "aiagent", Name: "AiAgent (go run)", Group: "核心服务", Enabled: true,
				Kind: "go", Target: "./cmd",
				Exe: "cmd", Args: "/c go run ./cmd", WorkDir: relDir("..", "TestSecScanAiAgent")},
			{ID: "gui", Name: "GUI (vite dev)", Group: "前端", Enabled: false,
				Kind: "node", Script: "pnpm run dev",
				Exe: "cmd", Args: "/c pnpm run dev", WorkDir: relDir("..", "TestSecScanGui"),
				Env: []string{"ELECTRON_RUN_AS_NODE="}},
			{ID: "custom-1", Name: "自定义运行配置", Group: "自定义", Enabled: false},
		},
	}
}

func (pm *ProcManager) saveConfigFile(cfg *Config) error {
	data, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := pm.cfgPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, pm.cfgPath) // 原子替换
}

// SaveCfg 整体替换配置并落盘；被删掉的组件若在运行先停掉。
func (pm *ProcManager) SaveCfg(cfg *Config) error {
	if cfg == nil || len(cfg.Components) == 0 {
		return errors.New("组件列表不能为空")
	}
	seen := map[string]bool{}
	for _, c := range cfg.Components {
		c.ID = strings.TrimSpace(c.ID)
		if c.ID == "" || seen[c.ID] {
			c.ID = fmt.Sprintf("comp-%d", time.Now().UnixNano())
		}
		seen[c.ID] = true
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.cfg = cfg
	pm.syncRuntimeLocked(cfg)
	pm.normalizeLocked()
	return pm.saveConfigFile(cfg)
}

// syncRuntimeLocked 运行态与配置对齐（调用方必须已持 pm.mu）。
func (pm *ProcManager) syncRuntimeLocked(cfg *Config) {
	alive := map[string]bool{}
	for _, c := range cfg.Components {
		alive[c.ID] = true
		if _, ok := pm.procs[c.ID]; !ok {
			pm.procs[c.ID] = NewProc()
			pm.hubs[c.ID] = NewLogHub()
		}
	}
	for id := range pm.procs {
		if !alive[id] {
			proc := pm.procs[id]
			proc.mu.Lock()
			pid := proc.pid
			proc.userStop = true
			proc.mu.Unlock()
			if pid > 0 {
				killTree(pid)
			}
			delete(pm.procs, id)
			if h, ok := pm.hubs[id]; ok {
				h.Close()
				delete(pm.hubs, id)
			}
		}
	}
}

func (pm *ProcManager) notifyStatus(id string) {
	if pm.OnStatus == nil {
		return
	}
	pm.mu.Lock()
	var row StatusRow
	row.ID = id
	if c := pm.compLocked(id); c != nil {
		row.Name = c.Name
	}
	if p, ok := pm.procs[id]; ok {
		row.ProcState = p.State()
	} else {
		row.ProcState = ProcState{Status: "stopped"}
	}
	pm.mu.Unlock()
	pm.OnStatus(row)
}

func (pm *ProcManager) compLocked(id string) *Component {
	for _, c := range pm.cfg.Components {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// ============================================================ 启动 / 停止

func (pm *ProcManager) Start(id string) (string, error) {
	pm.mu.Lock()
	comp := pm.compLocked(id)
	proc, hub := pm.procs[id], pm.hubs[id]
	pm.mu.Unlock()

	if comp == nil || proc == nil || hub == nil {
		return "", fmt.Errorf("组件 %q 不存在", id)
	}
	if strings.TrimSpace(comp.Exe) == "" {
		return "", errors.New("程序路径为空，请先在配置里填写")
	}

	proc.mu.Lock()
	if proc.status == "running" {
		proc.mu.Unlock()
		return "", errors.New("已在运行中")
	}
	proc.userStop = false
	proc.exitInfo = ""
	proc.status = "running"
	proc.mu.Unlock()
	pm.notifyStatus(id)

	hub.Push(fmt.Sprintf("▶ 启动: %s %s  (工作目录: %s)", comp.Exe, comp.Args, comp.WorkDir))

	cmd := exec.Command(comp.Exe, splitArgs(comp.Args)...)
	if comp.WorkDir != "" {
		cmd.Dir = comp.WorkDir
	}
	cmd.Env = mergeEnv(os.Environ(), comp.Env) // 同名替换；"KEY=" 表示删除该变量（见 envutil.go）
	setSysProcAttr(cmd)                        // Windows 下刻意为空实现：加 HideWindow/CREATE_NO_WINDOW 会被杀软拦截（见 procs_windows.go）

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		proc.mu.Lock()
		proc.status = "failed"
		proc.exitInfo = err.Error()
		proc.mu.Unlock()
		pm.notifyStatus(id)
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		proc.mu.Lock()
		proc.status = "failed"
		proc.exitInfo = err.Error()
		proc.mu.Unlock()
		pm.notifyStatus(id)
		return "", err
	}
	if err := cmd.Start(); err != nil {
		proc.mu.Lock()
		proc.status = "failed"
		proc.exitInfo = err.Error()
		proc.mu.Unlock()
		pm.notifyStatus(id)
		hub.Push("✗ 启动失败: " + err.Error())
		return "", err
	}
	proc.mu.Lock()
	proc.cmd = cmd
	proc.pid = cmd.Process.Pid
	proc.mu.Unlock()
	pm.notifyStatus(id)
	hub.Push(fmt.Sprintf("✓ 进程已拉起 (pid=%d)", cmd.Process.Pid))

	go hub.pump(stdout) // stdout/stderr 各自独立泵：串行会让 stderr 被 stdout 阻塞到进程退出
	go hub.pump(stderr)
	go pm.waitProc(comp, proc, hub, cmd)

	return fmt.Sprintf("已启动 pid=%d", cmd.Process.Pid), nil
}

func (pm *ProcManager) waitProc(comp *Component, proc *Proc, hub *LogHub, cmd *exec.Cmd) {
	err := cmd.Wait()
	exitCode := 0
	if ee, ok := err.(*exec.ExitError); ok {
		exitCode = ee.ExitCode()
	}

	proc.mu.Lock()
	proc.pid = 0
	if proc.userStop {
		proc.status = "stopped"
		proc.exitInfo = fmt.Sprintf("手动停止 (退出码 %d)", exitCode)
		proc.mu.Unlock()
		pm.notifyStatus(comp.ID)
		hub.Push(fmt.Sprintf("■ 已停止 (退出码 %d)", exitCode))
		return
	}
	if err == nil {
		proc.status = "exited"
		proc.exitInfo = fmt.Sprintf("正常退出 (退出码 0) %s", time.Now().Format("15:04:05"))
		proc.mu.Unlock()
		pm.notifyStatus(comp.ID)
		hub.Push("■ 进程正常退出 (退出码 0)")
		return
	}
	proc.status = "crashed"
	proc.exitInfo = fmt.Sprintf("异常退出 (退出码 %d) %s", exitCode, time.Now().Format("15:04:05"))
	proc.mu.Unlock()
	pm.notifyStatus(comp.ID)
	hub.Push(fmt.Sprintf("✗ 进程异常退出 (退出码 %d)", exitCode))

	if !comp.AutoRestart {
		return
	}
	proc.mu.Lock()
	canRestart := proc.status == "crashed"
	proc.mu.Unlock()
	if !canRestart {
		return
	}
	proc.restarts++
	hub.Push(fmt.Sprintf("⟳ %.0f 秒后自动重启 (第 %d 次)...", autoRestartGap.Seconds(), proc.restarts))
	time.Sleep(autoRestartGap)
	proc.mu.Lock()
	if proc.userStop {
		proc.mu.Unlock()
		return
	}
	proc.mu.Unlock()
	if _, err := pm.Start(comp.ID); err != nil {
		hub.Push("⟳ 自动重启失败: " + err.Error())
	}
}

func (pm *ProcManager) Stop(id string) (string, error) {
	pm.mu.Lock()
	proc, hub := pm.procs[id], pm.hubs[id]
	pm.mu.Unlock()
	if proc == nil {
		return "", fmt.Errorf("组件 %q 不存在", id)
	}
	proc.mu.Lock()
	if proc.status != "running" {
		proc.mu.Unlock()
		return "未在运行", nil
	}
	pid := proc.pid
	proc.userStop = true
	proc.mu.Unlock()
	// 先记日志再杀：杀树后 waitProc 几乎立刻推"已停止"，原先顺序反了会在日志里排到它后面
	if hub != nil {
		hub.Push(fmt.Sprintf("⏹ 发送停止指令 (pid=%d, 进程树)", pid))
	}
	if pid > 0 {
		killTree(pid)
	}
	return "停止指令已发送", nil
}

func (pm *ProcManager) Restart(id string) (string, error) {
	if _, err := pm.Stop(id); err != nil {
		return "", err
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		pm.mu.Lock()
		proc := pm.procs[id]
		pm.mu.Unlock()
		if proc == nil || !proc.Running() {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return pm.Start(id)
}

func (pm *ProcManager) StartAll() string {
	pm.mu.Lock()
	comps := make([]*Component, len(pm.cfg.Components))
	copy(comps, pm.cfg.Components)
	pm.mu.Unlock()
	var msgs []string
	for _, c := range comps {
		if !c.Enabled {
			continue
		}
		if _, err := pm.Start(c.ID); err != nil {
			msgs = append(msgs, c.Name+": "+err.Error())
		} else {
			msgs = append(msgs, c.Name+": ✓")
		}
		time.Sleep(startAllGap)
	}
	if len(msgs) == 0 {
		return "没有已启用的组件"
	}
	return strings.Join(msgs, "; ")
}

func (pm *ProcManager) StopAll() string {
	pm.mu.Lock()
	ids := make([]string, 0, len(pm.procs))
	for id := range pm.procs {
		ids = append(ids, id)
	}
	pm.mu.Unlock()
	for _, id := range ids {
		_, _ = pm.Stop(id)
	}
	return "全部停止指令已发送"
}

func (pm *ProcManager) Status() []StatusRow {
	// collect 会探活并修正被外部强杀的进程状态；这里复用其结果，再按配置顺序组行。
	st := pm.collect()
	pm.mu.Lock()
	comps := make([]*Component, 0, len(pm.cfg.Components))
	for _, c := range pm.cfg.Components {
		cp := *c
		comps = append(comps, &cp)
	}
	pm.mu.Unlock()
	rows := make([]StatusRow, 0, len(comps))
	for _, c := range comps {
		row := StatusRow{ID: c.ID, Name: c.Name, ProcState: ProcState{Status: "stopped"}}
		if s, ok := st[c.ID]; ok {
			row.ProcState = s
		}
		rows = append(rows, row)
	}
	return rows
}

func (pm *ProcManager) LogBacklog(id string) []LogLine {
	pm.mu.Lock()
	hub := pm.hubs[id]
	pm.mu.Unlock()
	if hub == nil {
		return []LogLine{}
	}
	return hub.Backlog()
}

// ============================================================ 工具函数

// splitArgs：按空格切参数，双引号包裹的段保留空格（Windows 常规习惯）。
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
