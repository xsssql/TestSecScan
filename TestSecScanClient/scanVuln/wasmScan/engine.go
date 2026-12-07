package wasmScan

import (
	"context"
	"os"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// newRuntime 创建 wazero 运行时，注册 WASI 与 scan 主机模块（闭包绑定 env）。
func newRuntime(ctx context.Context, env *wasmEnv) (wazero.Runtime, error) {
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		return nil, err
	}
	if err := registerHostFunctions(ctx, r, env); err != nil {
		return nil, err
	}
	return r, nil
}

// buildModuleConfig 构造 wazero 模块配置：流量包 JSON 写入 stdin，env 变量兜底，stdout/stderr 捕获。
func buildModuleConfig(stdin *os.File, stdout, stderr *os.File, args []string, envMap map[string]string) wazero.ModuleConfig {
	cfg := wazero.NewModuleConfig().
		WithArgs(args...).
		// 真实时钟/睡眠（2026-10-15，见 CLAUDE.md 3.656）：wazero 默认是「假时钟 + Sleep 立即返回」，
		// 不开这三项时**插件/来宾 wasm 里的 time.Sleep 不等待、time.Now() 被冻结**。
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().

		WithStdin(stdin).
		WithStdout(stdout).
		WithStderr(stderr)
	for k, v := range envMap {
		cfg = cfg.WithEnv(k, v)
	}
	return cfg
}
