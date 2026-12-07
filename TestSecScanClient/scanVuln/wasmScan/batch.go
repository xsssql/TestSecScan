package wasmScan

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TestSecScanClient/confType"
	"github.com/tetratelabs/wazero"
	T "github.com/xsssql/tools/tools"
)

// BatchRunner WASM POC 批量执行器：
//   - 一次只加载/编译**一个** WASM 插件（几千个 2-3MB 插件不会同时驻留内存）；
//   - 该插件依次处理去重后的全部流量包后再卸载（避免频繁加载/编译）；
//   - 每插件批次默认 30s 超时，插件内可调用 scan_set_timeout(ms) 动态延长。
type BatchRunner struct {
	ctx      context.Context
	cancel   context.CancelFunc
	timer    *time.Timer
	mu       sync.Mutex
	r        wazero.Runtime
	compiled wazero.CompiledModule
	env      *wasmEnv
	poc      *WasmPoc
	opts     RunOpts
}

// NewBatchRunner 创建批量执行器：读取 wasm、创建运行时、编译模块一次。
func NewBatchRunner(poc *WasmPoc, opts RunOpts) (*BatchRunner, error) {
	if poc == nil || poc.WasmPath == "" {
		return nil, fmt.Errorf("wasm POC 无效")
	}
	wasmBytes, err := os.ReadFile(poc.WasmPath)
	if err != nil {
		return nil, fmt.Errorf("读取 wasm 失败: %w", err)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second // 插件未设置超时时默认 30s
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &BatchRunner{
		ctx:    ctx,
		cancel: cancel,
		opts:   opts,
		poc:    poc,
	}
	// 可重置定时器：默认 30s 超时，scan_set_timeout 可动态延长
	b.timer = time.AfterFunc(timeout, func() { cancel() })
	// env：setTimeout 回调 -> 重置批次超时定时器
	b.env, err = newWasmEnv(opts.Proxy, timeout, func(ms int64) {
		b.resetTimeout(time.Duration(ms) * time.Millisecond)
	})
	if err != nil {
		b.timer.Stop()
		cancel()
		return nil, fmt.Errorf("初始化环境失败: %w", err)
	}
	b.env.pluginID = poc.VulnIde
	if cfgData, err := os.ReadFile(filepath.Join(filepath.Dir(poc.WasmPath), "..", "plugin.config.json")); err == nil {
		var cfg map[string]string
		if json.Unmarshal(cfgData, &cfg) == nil {
			b.env.config = cfg
		}
	}
	b.r, err = newRuntime(ctx, b.env)
	if err != nil {
		b.timer.Stop()
		cancel()
		return nil, fmt.Errorf("创建运行时失败: %w", err)
	}
	// 编译一次（内存峰值可控的关键）
	b.compiled, err = b.r.CompileModule(ctx, wasmBytes)
	if err != nil {
		b.timer.Stop()
		cancel()
		_ = b.r.Close(ctx)
		return nil, fmt.Errorf("编译 wasm 模块失败: %w", err)
	}
	return b, nil
}

// resetTimeout 重置批次超时定时器（由 scan_set_timeout 触发）
func (b *BatchRunner) resetTimeout(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d <= 0 {
		d = 30 * time.Second
	}
	b.timer.Reset(d)
}

// RunFlow 执行一个流量包（复用已编译模块；每次新建模块实例以重置 wasm 全局状态）。
func (b *BatchRunner) RunFlow(flow confType.GoFlow) (result RunResult) {
	if b.ctx.Err() != nil {
		result.Error = "插件执行超时（默认 30s，可调用 scan_set_timeout 调整）"
		return result
	}
	b.env.reset()

	// 临时文件：stdin(流量包JSON) / stdout / stderr
	flowJSON, _ := json.Marshal(flow)
	flowFile, _ := os.CreateTemp("", "wasm-flow-*.json")
	defer func() { _ = flowFile.Close(); _ = os.Remove(flowFile.Name()) }()
	_, _ = flowFile.Write(flowJSON)
	_, _ = flowFile.Seek(0, 0)

	stdoutF, _ := os.CreateTemp("", "wasm-out-*.log")
	stderrF, _ := os.CreateTemp("", "wasm-err-*.log")
	defer func() {
		_ = stdoutF.Close()
		_ = stderrF.Close()
		_ = os.Remove(stdoutF.Name())
		_ = os.Remove(stderrF.Name())
	}()

	envMap := flowEnv(flow)
	for k, v := range b.opts.TaskConfig {
		envMap["SCAN_"+strings.ToUpper(k)] = v
	}
	cfg := buildModuleConfig(flowFile, stdoutF, stderrF, []string{"poc"}, envMap)

	// 崩溃保护：wazero 一般返回 error，这里再兜底 recover，防止任何 panic 拖垮扫描进程
	defer func() {
		if r := recover(); r != nil {
			result.Error = "wasm 执行崩溃: " + T.ToStr(r)
			result.Findings = append(result.Findings, b.env.findings...)
			result.Logs = append(result.Logs, b.env.logs...)
			result.HttpCount = b.env.httpCount
		}
	}()

	mod, err := b.r.InstantiateModule(b.ctx, b.compiled, cfg)
	if err != nil {
		result.Error = "实例化 wasm 模块失败: " + err.Error()
		return result
	}
	defer mod.Close(b.ctx)

	startFn := mod.ExportedFunction("_start")
	if startFn == nil {
		result.Error = "wasm 模块缺少 _start 入口"
		return result
	}
	if _, err := startFn.Call(b.ctx); err != nil {
		if b.ctx.Err() != nil {
			result.Error = "插件执行超时（默认 30s，可调用 scan_set_timeout 调整）"
		} else {
			result.Error = "wasm 执行失败: " + err.Error()
		}
	}

	result.Findings = append(result.Findings, b.env.findings...)
	result.Logs = append(result.Logs, b.env.logs...)
	result.HttpCount = b.env.httpCount

	// stdout 协议兜底解析 [LOG]/[FIND]
	_ = stdoutF.Sync()
	_, _ = stdoutF.Seek(0, 0)
	scanner := bufio.NewScanner(stdoutF)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "[FIND]"):
			parseFinding(line, &result)
		case strings.HasPrefix(line, "[LOG]"):
			result.Logs = append(result.Logs, strings.TrimSpace(strings.TrimPrefix(line, "[LOG]")))
		}
	}
	return result
}

// Close 卸载插件：停止超时定时器、取消批次 context、关闭运行时（释放插件内存）
func (b *BatchRunner) Close() error {
	b.mu.Lock()
	b.timer.Stop()
	b.mu.Unlock()
	b.cancel()
	return b.r.Close(b.ctx)
}
