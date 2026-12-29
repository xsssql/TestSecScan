package aiAgent

import (
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// 用量台账数据源（2026-12-20）：每次调用一行、攒批上报、缓冲有上限
func TestLLMUsageLedger(t *testing.T) {
	var mu sync.Mutex
	var batches [][]conf.AiLlmUsageRow
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cmd string, data any) error {
		if rows, ok := data.([]conf.AiLlmUsageRow); ok {
			mu.Lock()
			batches = append(batches, rows)
			mu.Unlock()
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })
	FlushLLMUsage() // 缓冲是全局的：其它用例的真实 LLM 调用可能留有行，先清空

	noteLLMUsageRow("", "t", "m", "", 10, false, time.Second, nil)
	if llmLedgerPending() != 0 {
		t.Fatal("无会话 ID 的调用不应入账")
	}
	noteLLMUsageRow("s1", "t1", "", "审计验证", 120, true, 1500*time.Millisecond, nil)
	noteLLMUsageRow("s1", "t1", "m2", "", 0, false, 2*time.Second, errors.New("http 429"))
	if llmLedgerPending() != 2 {
		t.Fatalf("缓冲行数不符：%d", llmLedgerPending())
	}
	if n := FlushLLMUsage(); n != 2 {
		t.Fatalf("应上报 2 行，实际 %d", n)
	}
	if FlushLLMUsage() != 0 || llmLedgerPending() != 0 {
		t.Fatal("重复 flush 不应重复上报")
	}
	mu.Lock()
	// 只看本用话的行（开头清空缓冲的那一批也会被记到 batches 里）
	var mine []conf.AiLlmUsageRow
	for _, rows := range batches {
		for _, r := range rows {
			if r.SessionId == "s1" {
				mine = append(mine, r)
			}
		}
	}
	if len(mine) != 2 {
		t.Fatalf("本会话应上报 2 行，实际 %d", len(mine))
	}
	ok, bad := mine[0], mine[1]
	if ok.Model != "(unknown)" || !ok.Success || !ok.Estimated || ok.Tokens != 120 || ok.Phase != "审计验证" || ok.LatencyMs != 1500 || ok.ErrorText != "" {
		t.Fatalf("成功行不符：%+v", ok)
	}
	if bad.Success || bad.Estimated || bad.ErrorText != "http 429" || bad.Model != "m2" || bad.LatencyMs != 2000 {
		t.Fatalf("失败行不符：%+v", bad)
	}
	// 失败原因截断（只看长度：截断后的行直接进缓冲，不经网络）
	mu.Unlock() // 后面的上报会再次进回调加这把锁，必须先解开
	noteLLMUsageRow("s1", "t1", "m", "", 0, false, time.Second, errors.New(strings.Repeat("x", llmLedgerErrMax*3)))
	llmLedgerMu.Lock()
	last := llmLedgerBuf[len(llmLedgerBuf)-1]
	llmLedgerBuf = nil
	llmLedgerMu.Unlock()
	// truncateText 的尾部标记带原文长度（"…(已截断，原文共 N 字符)"），远小于原文即可
	if l := len(last.ErrorText); l < llmLedgerErrMax || l > llmLedgerErrMax+80 {
		t.Fatalf("失败原因应被截断到略多于 %d，实际长度 %d", llmLedgerErrMax, l)
	}
	FlushLLMUsage() // 不把本用例的行留给后面的用例
}

// 攒够一批自动上报
func TestLLMUsageLedgerAutoFlush(t *testing.T) {
	n := 0
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cmd string, data any) error {
		if rows, ok := data.([]conf.AiLlmUsageRow); ok {
			n += len(rows)
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })
	FlushLLMUsage()
	for i := 0; i < llmLedgerFlushAt; i++ {
		noteLLMUsageRow("s-auto", "t", "m", "", 1, false, time.Millisecond, nil)
	}
	if n != llmLedgerFlushAt || llmLedgerPending() != 0 {
		t.Fatalf("攒够一批应自动上报：上报 %d 行，缓冲 %d", n, llmLedgerPending())
	}
}
