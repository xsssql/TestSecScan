package aiAgent

// ============================================================================
// CodeAuditInit —— 代码审计 AST 引擎的资源释放与运行时预热（2026-09-14）
// ============================================================================
// 背景：代码审计改用 tree-sitter（编译为单个 wasm，纯 Go 的 wazero 执行）做真实 AST
// 与跨文件数据流分析。wasm 资源由 tools/build_audit_wasm.py 生成，经 go:embed 打进
// 二进制；本文件在启动时负责：
//   1) 把内置资源释放到 AiConfig/auditwasm/<assetVersion>/（幂等 + sha256 校验，
//      缺失/损坏自动重写，版本升级写新目录）——避免"忘记随包带 wasm 文件"；
//   2) 预热 wazero 运行时（编译 17MB wasm 有一定开销，提前做掉，首次审计不卡顿）。
//
// 资源升级流程见 tools/build_audit_wasm.md。
// ============================================================================

import (
	"context"
	"sync"

	"github.com/AiAgent/aiAgent/codeaudit/wasmassets"
	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
	conf "github.com/AiAgent/confType"
)

var (
	auditRT   *wasmrt.Runtime
	auditRTMu sync.RWMutex
)

// InitCodeAudit 释放 wasm 资源并预热 AST 运行时。幂等；失败只记日志不阻断启动
// （审计执行时会再次尝试；资源异常时 wasmrt 侧回退内置字节）。
func InitCodeAudit() {
	base := conf.GetDIr() + "AiConfig"

	ex, err := wasmassets.EnsureExtracted(base)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-01"}, "", err, "（将回退读内置字节）")
	} else {
		action := "命中缓存"
		if !ex.CacheHit {
			action = "已释放"
		}
		conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-02"}, "", action, ex.Version, ex.Languages, ex.Sha256)
		conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-03"}, "", ex.Dir)
	}

	wasm, src, err := wasmassets.LoadWasm(base)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-04"}, "", err)
		return
	}
	rt, err := wasmrt.New(context.Background(), wasm, 4)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-05"}, "", err)
		return
	}
	auditRTMu.Lock()
	auditRT = rt
	auditRTMu.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "ai.CodeAuditInit-06"}, "",
		rt.RuntimeABI(), rt.LangNames(), src, len(wasm))
}

// AuditRuntime 返回已就绪的 AST 运行时（未初始化时返回 nil）
func AuditRuntime() *wasmrt.Runtime {
	auditRTMu.RLock()
	defer auditRTMu.RUnlock()
	return auditRT
}

// CloseCodeAudit 释放 AST 运行时（退出时调用）
func CloseCodeAudit() {
	auditRTMu.Lock()
	rt := auditRT
	auditRT = nil
	auditRTMu.Unlock()
	if rt != nil {
		_ = rt.Close()
	}
}
