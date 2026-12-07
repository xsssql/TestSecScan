package aiAgent

// poc_stream_fix_test.go —— 审计阶段流式打字机 + POC 响应读取上限（2026-09-15 新增）
//
// 用户实测两个现象（会话过程页）：
//  ① "还是没有 AI 实时思考的那种打字的效果"；
//  ② "在调用工具的过程中为什么总是失败：POC 未取得响应：POC 请求发送失败:
//     error: response exceeds max size"。
//
// 根因（两条独立）：
//
//  ① **审计阶段的 LLM 调用没接流式回调**。全工程只有 ReAct 主循环
//     （Agent.go 的 `s.chatLLM(..., s.streamDeltaCB())`）传了 onDelta；
//     审计阶段（源码判定 + 构造 POC + 判定 POC）三处全传 `nil` ——
//     而代码审计任务最耗时的恰恰是这段（实测 50 条候选约 15 分钟），
//     于是"用户盯着看的那段时间"完全没有 thought_delta，自然没有打字机效果。
//
//  ② **把「喂给 LLM 的截断长度」误当成「HTTP 读取上限」**。`caVerifyPoc.go` 把
//     `caPocMaxResp = 8KB` 直接传给 `T.HttpUrl` 的 MaxResponseSize，而该参数在共享库里的语义是
//     **超过即报错并丢弃响应体**（`if limitReader.N <= 0 { return err "response exceeds max size" }`），
//     不是截断。真实网页普遍远大于 8KB（实测目标站首页 27645 字节）→
//     **每一次 POC 都"请求发送失败"**，审计自动验证几乎全部未验证成功。
//
// 本文件同时做**行为断言**与**源码级守卫**：前者证明能力可用，后者防止后人把回调改回 nil
// 或把读取上限改回小值（这类"能跑但静默降级"的回归，单靠一个用例很难覆盖全）。

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ── ① 流式回调的开关语义 ──────────────────────────────────────────────────

// TestStreamDeltaCBGatedByStreamEnabled 流式增量只在 GUI 开启本会话推送时发出。
func TestStreamDeltaCBGatedByStreamEnabled(t *testing.T) {
	events := captureEvents(t)
	s := &Session{Task: conf.AiPentestTask{SessionId: "s-stream", TaskIde: "t-stream"}}
	cb := s.streamDeltaCB()

	// 未开启：即使有增量也不推（省 TCP 带宽，GUI 会主动开）
	cb("未开启时的增量")
	if n := countType(*events, conf.AiEventThoughtDelta); n != 0 {
		t.Fatalf("未开启流式时不应推送 thought_delta，实际 %d 条", n)
	}

	// 开启后：增量逐条推
	s.SetStreamEnabled(true)
	cb("第一段")
	cb("第二段")
	if n := countType(*events, conf.AiEventThoughtDelta); n != 2 {
		t.Fatalf("开启流式后应推送 2 条 thought_delta，实际 %d 条", n)
	}
	if (*events)[0].Content != "第一段" || (*events)[1].Content != "第二段" {
		t.Errorf("增量内容应按顺序透传，实际 %q / %q", (*events)[0].Content, (*events)[1].Content)
	}

	// 空增量不推（心跳/空帧不该产生噪声事件）
	before := len(*events)
	cb("")
	if len(*events) != before {
		t.Error("空增量不应产生事件")
	}

	// 关闭后立即停止
	s.SetStreamEnabled(false)
	cb("关闭后")
	if n := countType(*events, conf.AiEventThoughtDelta); n != 2 {
		t.Errorf("关闭流式后不应再推，实际累计 %d 条", n)
	}
}

// ── ② 源码级守卫：审计阶段必须接上流式回调 ─────────────────────────────────

// TestAuditPhaseWiresStreamingCallbacks 审计阶段的三处 LLM 调用必须传入流式回调。
// 这是"打字机效果"能否出现在审计期间的关键——回调一旦被改回 nil，
// 功能会静默消失（不报错、不影响结果），只有源码级守卫能拦住。
func TestAuditPhaseWiresStreamingCallbacks(t *testing.T) {
	raw, err := os.ReadFile("audit_auto_poc.go")
	if err != nil {
		t.Fatalf("读取 audit_auto_poc.go 失败: %v", err)
	}
	src := string(raw)

	// ① 源码判定的 chatLLM 必须带回调
	if !strings.Contains(src, "}, nil, s.streamDeltaCB(), s.streamReasoningCB())") {
		t.Error("审计阶段源码判定的 LLM 调用未接入流式回调（onDelta/onReasoning 传了 nil）→ 审计期间没有打字机效果")
	}
	// ② 传递 POC 验证时必须把回调继续往下传（覆盖"构造 POC""判定 POC"两次调用）
	// 注意参数顺序：..., AuditPerFindingTurns, envHint, streamDeltaCB()
	if !strings.Contains(src, "cfg.Agent.AuditPerFindingTurns, envHint, s.streamDeltaCB(), s.streamReasoningCB())") {
		t.Error("verifyFindingWithPoc 未收到流式回调 → 构造/判定 POC 的 AI 推理不可见")
	}

	// ③ caVerifyPoc.go 内部两次调用必须把 onDelta 继续传给 llm.Chat
	pocRaw, err := os.ReadFile("caVerifyPoc.go")
	if err != nil {
		t.Fatalf("读取 caVerifyPoc.go 失败: %v", err)
	}
	pocSrc := string(pocRaw)
	// 2026-09-16 形状变化：本阶段的三次 LLM 调用（构造 POC / 判定 HTTP / 判定 TCP-UDP）改为经
	// `llmCaller.CallNoTools`（与主循环共用重试策略），故不再出现 `llm.Chat(..., nil, onDelta, ...)`
	// 那个 nil（工具位）。断言随之改为"经调用器的无工具调用"+ 回调仍在末尾。
	if n := strings.Count(pocSrc, "caller.CallNoTools(ctx, []chatMessage{"); n < 2 {
		t.Errorf("构造 POC 与判定 POC 的 LLM 调用应经 llmCaller（共用重试），实际匹配 %d 处", n)
	}
	if n := strings.Count(pocSrc, "}, onDelta, onReasoning)"); n < 2 {
		t.Errorf("构造 POC 与判定 POC 两次 LLM 调用都应传 onDelta+onReasoning，实际匹配 %d 处", n)
	}
	if !strings.Contains(pocSrc, "onDelta func(string), onReasoning func(string)") {
		t.Error("verifyFindingWithPoc 应接收 onDelta/onReasoning 参数并向下传递")
	}
}

// ── ③ POC 响应读取上限 ─────────────────────────────────────────────────────

// TestPocReadCapIsLargeAndSeparateFromPromptTruncation 读上限与提示词截断必须是两个量：
// 读上限要足够大（真实网页远超 8KB），提示词截断保持 8KB。
func TestPocReadCapIsLargeAndSeparateFromPromptTruncation(t *testing.T) {
	if caPocMaxReadBytes < 1*1024*1024 {
		t.Errorf("POC 响应读取上限应足够大（≥1MB），实际 %d 字节 —— 过小会让正常网页被判为"+
			"「response exceeds max size」而请求失败", caPocMaxReadBytes)
	}
	// 与 http 工具的读取上限同量级（都取 8MB），避免同类参数各写一份
	if caPocMaxReadBytes != httpToolMaxRespBytes {
		t.Errorf("建议与 httpToolMaxRespBytes 保持一致（%d），实际 %d",
			httpToolMaxRespBytes, caPocMaxReadBytes)
	}
	// 提示词截断仍保持 8KB（不因本次修复而被放大，避免 prompt 过长）
	if caPocMaxResp != 8*1024 {
		t.Errorf("喂给 LLM 的响应截断长度应保持 8KB，实际 %d", caPocMaxResp)
	}
	if caPocMaxReadBytes <= caPocMaxResp {
		t.Error("读取上限必须大于提示词截断长度，否则又退回「读到即失败」的缺陷")
	}
}

// TestPocHttpCallUsesReadCapNotPromptTruncation 源码级守卫：T.HttpUrl 的 MaxResponseSize
// 必须传 caPocMaxReadBytes（大值），不得传 caPocMaxResp（8KB，会导致响应超限即失败）。
func TestPocHttpCallUsesReadCapNotPromptTruncation(t *testing.T) {
	raw, err := os.ReadFile("caVerifyPoc.go")
	if err != nil {
		t.Fatalf("读取 caVerifyPoc.go 失败: %v", err)
	}
	src := string(raw)

	// 找到 T.HttpUrl 调用（**可能跨多行**，故取其后的一段窗口而不是单行）
	idx := strings.Index(src, "T.HttpUrl(")
	if idx < 0 {
		t.Fatal("未找到 T.HttpUrl 调用")
	}
	call := src[idx:]
	if len(call) > 400 {
		call = call[:400]
	}
	if !strings.Contains(call, "caPocMaxReadBytes") {
		t.Errorf("T.HttpUrl 的 MaxResponseSize 应传 caPocMaxReadBytes，实际调用：%s",
			strings.TrimSpace(strings.SplitN(call, "\n\t\tif", 2)[0]))
	}
	if strings.Contains(call, ", caPocMaxResp,") {
		t.Errorf("T.HttpUrl 不得传 caPocMaxResp（8KB 会导致响应超限即报错丢弃），实际调用：%s",
			strings.TrimSpace(strings.SplitN(call, "\n\t\tif", 2)[0]))
	}
}
