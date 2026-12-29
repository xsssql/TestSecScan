package aiAgent

// llm_usage_ledger.go —— LLM 用量台账的数据源（2026-12-20，AI-ARTEX 融合第三轮补缺；借鉴 ARTEX db/llm_usage.go）
//
// 此前的用量只有会话累计（Session.TokenUsage）和结果卡里按模型的汇总（telemetry.go），
// 会话一结束就只剩一个总数：看不出"哪一步花的、哪个模型花的、失败调用占了多少"。
// 这里在统一漏斗 chatLLM 里给每次调用记一行，攒够一批就上报控制器落 ai_llm_usage 表
// （控制器侧见 dispatch/AiLlmUsage.go）。
//
// 边界：
//   - 台账是**旁路**：缓冲在内存里，上报失败只丢这一批，绝不影响会话；
//   - 失败调用也记（Tokens 为服务商未计费的 0，LatencyMs 含全部重试耗时）；
//   - 缓冲有上限：极端情况下（长时间断连）丢最旧的，不无限涨。

import (
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	llmLedgerFlushAt   = 20  // 攒够多少行上报一批
	llmLedgerMaxBuffer = 500 // 缓冲上限（超出丢最旧）
	llmLedgerErrMax    = 200 // 失败原因截断
)

var llmLedgerMu sync.Mutex
var llmLedgerBuf []conf.AiLlmUsageRow

// noteLLMUsageRow 一次调用结束记一行（chatLLM 调用；estimated=true 表示按估算计费）
func noteLLMUsageRow(sessionId, taskIde, model, phase string, tokens int, estimated bool, latency time.Duration, err error) {
	if strings.TrimSpace(sessionId) == "" {
		return
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "(unknown)"
	}
	row := conf.AiLlmUsageRow{
		SessionId: sessionId, TaskIde: taskIde, Model: model, Phase: strings.TrimSpace(phase),
		Tokens: tokens, Estimated: estimated && tokens > 0, LatencyMs: latency.Milliseconds(), At: time.Now().Format("2006-01-02 15:04:05"),
	}
	if err != nil {
		row.ErrorText = truncateText(err.Error(), llmLedgerErrMax)
	} else {
		row.Success = true
	}
	llmLedgerMu.Lock()
	llmLedgerBuf = append(llmLedgerBuf, row)
	if len(llmLedgerBuf) > llmLedgerMaxBuffer {
		llmLedgerBuf = llmLedgerBuf[len(llmLedgerBuf)-llmLedgerMaxBuffer:]
	}
	full := len(llmLedgerBuf) >= llmLedgerFlushAt
	llmLedgerMu.Unlock()
	if full {
		FlushLLMUsage()
	}
}

// FlushLLMUsage 把缓冲里的行上报控制器（会话收尾时也调一次，保证不足一批的尾巴不丢）
func FlushLLMUsage() int {
	llmLedgerMu.Lock()
	if len(llmLedgerBuf) == 0 {
		llmLedgerMu.Unlock()
		return 0
	}
	batch := append([]conf.AiLlmUsageRow(nil), llmLedgerBuf...)
	llmLedgerBuf = nil
	llmLedgerMu.Unlock()
	if conf.Call.SendTcpDataJson != nil {
		_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdLlmUsage, "controller", "", conf.AiCmdLlmUsage, batch)
	}
	return len(batch)
}

// llmLedgerPending 测试用：当前缓冲行数
func llmLedgerPending() int {
	llmLedgerMu.Lock()
	defer llmLedgerMu.Unlock()
	return len(llmLedgerBuf)
}
