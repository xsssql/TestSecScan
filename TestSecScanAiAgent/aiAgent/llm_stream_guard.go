package aiAgent

// ============================================================================
// llm_stream_guard —— LLM 流式响应空闲保护（2026-09-14 新增）
// ============================================================================
// 背景：用户实测会话 ais-dc5c273a 在「任务开始」后 **14 分钟没有任何事件**——第一次 LLM 调用
// 的 SSE 流建立了连接却长时间不返回数据，代码里没有任何"空闲检测"，于是这次调用一直挂着，
// 直到会话总超时（agent.totalTimeoutSec=3600s）才以
// `LLM 流读取失败: context deadline exceeded` 结束，整条会话报废（RCE 等发现全部丢失）。
//
// 本文件给流式读取加**空闲超时**：idle 时间内没有收到任何数据即主动关闭底层 body，
// 让阻塞中的 Read 立即返回 errStreamIdle；配合 LLM.Chat 的重试，可在几十秒内自愈而不是耗满 15 分钟。
// ============================================================================

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

// streamIdleDefault 流式响应空闲超时（秒）：超过该时长无任何 chunk 到达即判定流已卡死。
const streamIdleDefaultSec = 120

// errStreamIdle 流空闲超时哨兵错误（可被 errors.Is 识别，供 Chat 决定是否重试）
var errStreamIdle = errors.New("LLM 流空闲超时（长时间无数据）")

// idleGuardReader 用"空闲即关闭"包装 SSE 响应体。
//
// 实现要点：用 time.AfterFunc 在空闲到时 Close 底层 body —— http 响应体被关闭会让**阻塞中的
// Read 立刻返回错误**，从而把"卡死的流"转成一次可重试的失败；每读到数据即 Reset 计时器。
type idleGuardReader struct {
	body  io.ReadCloser
	idle  time.Duration
	timer *time.Timer
	fired atomic.Bool
}

// newIdleGuardReader 包装 body；idle<=0 时取默认值。
func newIdleGuardReader(body io.ReadCloser, idle time.Duration) *idleGuardReader {
	if idle <= 0 {
		idle = time.Duration(streamIdleDefaultSec) * time.Second
	}
	g := &idleGuardReader{body: body, idle: idle}
	g.timer = time.AfterFunc(idle, func() {
		g.fired.Store(true)
		_ = g.body.Close() // 唤醒阻塞中的 Read
	})
	return g
}

// Read 读一段数据；有数据到达则重置空闲计时；空闲触发后返回 errStreamIdle。
func (g *idleGuardReader) Read(p []byte) (int, error) {
	n, err := g.body.Read(p)
	if n > 0 {
		g.timer.Reset(g.idle)
		return n, err
	}
	if g.fired.Load() {
		return n, errStreamIdle
	}
	return n, err
}

// Stop 停止空闲计时（流正常结束/放弃读取时调用，避免定时器泄漏）。
func (g *idleGuardReader) Stop() {
	if g.timer != nil {
		g.timer.Stop()
	}
}

// isRetryableStreamErr 判断流式读取错误是否值得重试（网络抖动/流卡死/客户端读超时）。
// 会话上下文被取消/超时（用户终止、总超时）不算——那是会话结束，不再重试。
func isRetryableStreamErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errStreamIdle) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, k := range []string{"unexpected eof", "closed response body", "connection reset", "broken pipe", "timeout"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}
