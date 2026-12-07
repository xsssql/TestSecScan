package aiAgent

// ============================================================================
// tool_cancel —— 工具执行的取消传播（2026-08-29 新增）
// ============================================================================
// 已知限制：T.HttpUrl 等底层调用不支持 context，工具内部阻塞期间任务取消/
// 总超时无法立刻中断（退化为步骤间检查）。本文件提供统一包装：
// 把阻塞工具放到独立 goroutine 执行，ctx 取消时**立刻返回**，
// 后台协程随其自身的 HTTP 超时自然结束（有界泄漏，不阻塞主循环）。
// ============================================================================

import "context"

// runToolWithCtx 包装阻塞工具执行：ctx 取消/超时立即返回取消结果
func runToolWithCtx(ctx context.Context, fn func() ToolResult) ToolResult {
	ch := make(chan ToolResult, 1)
	go func() {
		// fn 内部 panic 不允许拖垮 Agent 循环
		defer func() {
			if r := recover(); r != nil {
				ch <- ToolResult{Success: false, Output: "工具执行异常: panic 已捕获"}
			}
		}()
		ch <- fn()
	}()
	select {
	case r := <-ch:
		return r
	case <-ctx.Done():
		return ToolResult{Success: false, Output: "任务已取消或超时，工具执行被中断（classifyCtxError: " + classifyCtxError(ctx.Err()) + "）"}
	}
}
