package wasmApp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// ============================================================
// 应用插件运行时（wazero）
//
// 核心设计：
//   1. **编译一次**：每个插件只编译一次，之后每次钩子调用仅新建模块实例（重置 wasm 全局状态）；
//   2. **能力检测**：编译后枚举导出函数，凡是「应用_」前缀的导出即为该插件实现的能力，
//      宿主只调用已导出的钩子函数，未导出的一律跳过（核心需求：不浪费资源/时间）；
//   3. **stdin/stdout 数据通道**：钩子请求 JSON 写入 stdin，插件处理后把 [LOG]/[RESP] 写到
//      stdout，宿主解析 stdout 行协议（与控制器 wasmPlugin 保持一致）；
//   4. **超时 watchdog**：同一插件串行执行，超时标记 poisoned，下次调用自动重建运行时，
//      保证恶意/卡死插件不会拖垮扫描进程。
// ============================================================

// runtimeHolder 一个插件的运行时（wazero runtime + 已编译模块 + 宿主环境）
type runtimeHolder struct {
	poisoned  atomic.Bool // 上次执行超时被标记，需要重建运行时
	executing atomic.Bool // 该插件当前是否正在执行（防重入/防并发失控：执行中再次触发则跳过）
	mu        sync.Mutex  // 同一插件串行执行锁
	env       *hostEnv
	r         wazero.Runtime
	compiled  wazero.CompiledModule
	caps      map[string]bool // 已检测的「应用_」钩子导出表
}

// newRuntimeHolder 创建并编译插件运行时（编译在带超时的 context 下进行，防恶意 wasm 卡死）
func newRuntimeHolder(p *Plugin, m *PluginManager) (*runtimeHolder, error) {
	wasmBytes, err := os.ReadFile(p.WasmPath)
	if err != nil {
		return nil, fmt.Errorf("读取 wasm 失败: %w", err)
	}
	env := newHostEnv(p, m)
	// 编译也受超时保护：恶意/畸形 wasm 不会让扫描进程卡死
	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	defer cancel()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		_ = r.Close(ctx)
		return nil, err
	}
	if err := registerHostFunctions(ctx, r, env); err != nil {
		_ = r.Close(ctx)
		return nil, err
	}
	compiled, err := r.CompileModule(ctx, wasmBytes)
	if err != nil {
		_ = r.Close(ctx)
		return nil, fmt.Errorf("编译 wasm 模块失败: %w", err)
	}
	// 能力检测：枚举导出函数，收集「应用_」前缀的钩子
	caps := map[string]bool{}
	for name := range compiled.ExportedFunctions() {
		if strings.HasPrefix(name, HookPrefix) {
			caps[name] = true
		}
	}
	return &runtimeHolder{env: env, r: r, compiled: compiled, caps: caps}, nil
}

// close 释放运行时并标记中毒（幂等；卡死 goroutine 无法关闭时由 GC/重建兜底）
func (h *runtimeHolder) close() {
	h.poisoned.Store(true)
	if h.r != nil {
		_ = h.r.Close(context.Background())
	}
}

// pluginOutput 一次钩子执行的输出
type pluginOutput struct {
	handled  bool   // 插件是否声明已处理（消费）本次事件
	errText  string // 插件返回的错误文本
	respJSON []byte // 插件 [RESP] 行返回的完整 JSON（钩子自定义字段）
	logs     []string
	declared []string   // 插件 [INIT] 行声明的能力点（每次执行刷新）
	tools    []ToolDecl // 插件 [INIT] 行声明的外部工具清单（每次执行刷新）
}

// invokeHook 实例化模块、reqJSON 写 stdin、调用「应用_」导出的钩子函数、解析 stdout 行协议。
// 必须在持有 holder 串行锁时调用；ctx 由调用方带超时。
func invokeHook(ctx context.Context, h *runtimeHolder, exportName string, reqJSON []byte) (pluginOutput, error) {
	h.env.reset()
	var out pluginOutput

	// stdin / stdout / stderr 全部使用内存缓冲，避免每次钩子调用都创建临时文件
	stdin := bytes.NewReader(reqJSON)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cfg := wazero.NewModuleConfig().
		// 清空默认的 _start 自动启动：Go wasip1 模块若自动执行 _start，
		// main() 结束后会 proc_exit(0) 关闭模块，导致后续钩子调用失败。
		// 我们改为手动调用 _initialize 初始化运行时，再调用「应用_」钩子导出函数。
		WithStartFunctions().
		// ★ 真实时钟/睡眠（2026-10-15 修，见 CLAUDE.md 3.656）：wazero 的默认实现是
		// 「Walltime/Nanotime 假时钟、Nanosleep 立即返回」（wazero config.go:585/610/635）。
		// 不打开时插件里的 `time.Sleep` **不等待**、`time.Now()` 被冻结在 2026-01-01 之前
		// ——真机事故：sqlmap 插件"拉起 sqlmapapi 后等就绪"的循环瞬间跑完 160 次探测，
		// 直接判定"就绪超时"并放弃整个任务（插件完全不工作、sqlmapapi 进程还被泄漏）。
		// 实测（最小 wasm 探针）：开之前 `Sleep(2s)` 实际耗时 10.9ms、`Now()` 恒为 1640995200000。
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().
		WithArgs("app-plugin").
		WithStdin(stdin).
		WithStdout(&stdout).
		WithStderr(&stderr)
	mod, err := h.r.InstantiateModule(ctx, h.compiled, cfg)
	if err != nil {
		return out, fmt.Errorf("实例化 wasm 模块失败: %w", err)
	}
	defer mod.Close(ctx)

	// Go wasip1 的导出函数必须等运行时初始化后才能调用：
	// 先调用 _initialize（若导出），再调用业务钩子
	if initFn := mod.ExportedFunction("_initialize"); initFn != nil {
		if _, err := initFn.Call(ctx); err != nil {
			return out, fmt.Errorf("wasm 运行时初始化失败: %w", err)
		}
	}
	hookFn := mod.ExportedFunction(exportName)
	if hookFn == nil {
		// 理论上不会走到这里（调用前已做过能力检测），双保险
		return out, fmt.Errorf("wasm 模块未导出钩子函数 %s", exportName)
	}
	if _, err := hookFn.Call(ctx); err != nil {
		if ctx.Err() != nil {
			return out, fmt.Errorf("插件执行超时（默认 %s，可调用 app_set_timeout 调整）", "30s")
		}
		// Go wasip1 的 main 正常返回后会调用 proc_exit(0)，wazero 会把它作为错误返回；
		// 只要 stdout 里已有 [RESP]，本次执行仍视为成功（正常结束）。
		if !bytes.Contains(stdout.Bytes(), []byte("[RESP]")) {
			return out, fmt.Errorf("wasm 执行失败: %w (stderr=%s)", err, strings.TrimSpace(stderr.String()))
		}
	}

	// 解析 stdout 行协议：[LOG] 日志 / [RESP] 结果
	scanner := bufio.NewScanner(&stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "[RESP]"):
			payload := strings.TrimSpace(strings.TrimPrefix(line, "[RESP]"))
			out.respJSON = []byte(payload)
			var common struct {
				Handled bool   `json:"handled"`
				Error   string `json:"error"`
			}
			if jsonUnmarshal(payload, &common) == nil {
				out.handled = common.Handled
				out.errText = common.Error
			}
		case strings.HasPrefix(line, "[LOG]"):
			out.logs = append(out.logs, strings.TrimSpace(strings.TrimPrefix(line, "[LOG]")))
		case strings.HasPrefix(line, "[INIT]"):
			out.declared = parseInitDeclared(line)
			out.tools = parseInitTools(line)
		}
	}
	// 合并 app_log 主机函数收集的日志
	h.env.mu.Lock()
	out.logs = append(out.logs, h.env.logs...)
	h.env.mu.Unlock()
	return out, nil
}

// parseInitDeclared 解析 [INIT] 行中的能力声明列表
func parseInitDeclared(line string) []string {
	var init struct {
		Capabilities []string `json:"capabilities"`
	}
	_ = jsonUnmarshalBytes([]byte(strings.TrimSpace(strings.TrimPrefix(line, "[INIT]"))), &init)
	return init.Capabilities
}

// parseInitTools 解析 [INIT] 行中的外部工具清单
func parseInitTools(line string) []ToolDecl {
	var init struct {
		Tools []ToolDecl `json:"tools"`
	}
	_ = jsonUnmarshalBytes([]byte(strings.TrimSpace(strings.TrimPrefix(line, "[INIT]"))), &init)
	return init.Tools
}

// jsonUnmarshal 便捷 JSON 解析（失败返回 error，用于行协议解析）
func jsonUnmarshal(s string, v any) error {
	if s == "" {
		return fmt.Errorf("空 JSON")
	}
	return jsonUnmarshalBytes([]byte(s), v)
}

// jsonUnmarshalBytes 便捷 JSON 字节解析
func jsonUnmarshalBytes(b []byte, v any) error {
	return json.Unmarshal(b, v)
}
