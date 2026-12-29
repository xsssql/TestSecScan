package aiAgent

import (
	"fmt"
	"strings"
	"sync"
)

// ============================================================================
// ledger_observe —— 观察日志（2026-12-19 新增，借鉴 ARTEX 的服务端事实溯源）
// ============================================================================
// 模型声称的"证据"此前无人核对：report_vuln 的 evidence / finish 的 evidence 都是自由文本，
// 改写、概括甚至编造都发现不了。ARTEX 最有效的反编造机制是：证据行必须在本意图**已记录的
// 工具输出**里逐字出现，否则把置信度降级为 inferred；模型自己写进工具输入的文本（回显）
// 不算观察。
//
// 本文件在会话内维护一份工具输出环形日志（模型不可写），作为证据校验的唯一事实来源。
// 只在内存，不落盘；单条输出上限 observationMaxBytes。
// ============================================================================

const (
	observationMaxCount = 400      // 最多保留多少条观察
	observationMaxBytes = 64 << 10 // 单条输出保留上限（进上下文前的裁剪不影响这里）
	observationArgsMax  = 8 << 10  // 入参摘要上限
)

// observation 一次工具调用的完整输出记录
type observation struct {
	Seq     int64  `json:"seq"`
	Step    int    `json:"step"`
	Tool    string `json:"tool"`
	Args    string `json:"args"`
	Output  string `json:"output"`
	URL     string `json:"url,omitempty"`
	Success bool   `json:"success"`
}

type observationLog struct {
	mu  sync.Mutex
	seq int64
	log []observation
}

func newObservationLog() *observationLog {
	return &observationLog{log: make([]observation, 0, 64)}
}

// record 追加一条观察（输出超长截尾保留），返回序号
func (o *observationLog) record(tool, args, output, url string, success bool, step int) int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.seq++
	if len(output) > observationMaxBytes {
		output = output[:observationMaxBytes] + "\n...(输出超长已截断)"
	}
	o.log = append(o.log, observation{
		Seq: o.seq, Step: step, Tool: tool,
		Args:   truncateText(args, observationArgsMax),
		Output: output, URL: url, Success: success,
	})
	if len(o.log) > observationMaxCount {
		o.log = o.log[len(o.log)-observationMaxCount:]
	}
	return o.seq
}

// search 按序号取回完整输出（供上下文溢出后的取回，阶段 3 使用）
func (o *observationLog) get(seq int64) (observation, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := len(o.log) - 1; i >= 0; i-- {
		if o.log[i].Seq == seq {
			return o.log[i], true
		}
	}
	return observation{}, false
}

// last 最近一条观察
func (o *observationLog) last() (observation, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.log) == 0 {
		return observation{}, false
	}
	return o.log[len(o.log)-1], true
}

// verify 证据校验：每行都要在某条观察的**输出**里找到。
// 只在模型写入的**入参**里出现 → 回显（不算观察）；都没有 → 未找到。
func (o *observationLog) verify(lines []string) (bool, string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	var notFound, echoOnly []string
	for _, line := range lines {
		n := normForMatch(line)
		if n == "" {
			continue
		}
		inOutput, inInput := false, false
		for i := len(o.log) - 1; i >= 0 && !(inOutput && inInput); i-- {
			if !inOutput && strings.Contains(normForMatch(o.log[i].Output), n) {
				inOutput = true
			}
			if !inInput && strings.Contains(normForMatch(o.log[i].Args), n) {
				inInput = true
			}
		}
		switch {
		case inOutput:
		case inInput:
			echoOnly = append(echoOnly, line)
		default:
			notFound = append(notFound, line)
		}
	}

	if len(notFound) == 0 && len(echoOnly) == 0 {
		return true, ""
	}
	var parts []string
	if len(notFound) > 0 {
		parts = append(parts, fmt.Sprintf("以下 %d 行在本会话的工具输出里找不到（请逐字复制工具返回的原文，不要改写或概括）：%s",
			len(notFound), ledgerQuoteList(notFound)))
	}
	if len(echoOnly) > 0 {
		parts = append(parts, fmt.Sprintf("以下 %d 行只出现在你自己写入工具参数的文本里，属于回显而不是观察到的结果：%s",
			len(echoOnly), ledgerQuoteList(echoOnly)))
	}
	return false, strings.Join(parts, "；")
}

// verifyRequestSent 报文溯源（阶段 4 report_vuln 用）：给出的请求片段是否真的发送过。
// 逐行检查，全部命中才算。
func (o *observationLog) verifyRequestSent(lines []string) (bool, []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var missing []string
	for _, line := range lines {
		n := normForMatch(line)
		if n == "" {
			continue
		}
		hit := false
		for i := len(o.log) - 1; i >= 0 && !hit; i-- {
			if strings.Contains(normForMatch(o.log[i].Args), n) || strings.Contains(normForMatch(o.log[i].Output), n) {
				hit = true
			}
		}
		if !hit {
			missing = append(missing, line)
		}
	}
	return len(missing) == 0, missing
}

// ledgerQuoteList 证据行截断展示（每行最多 60 字符，最多 5 行）
func ledgerQuoteList(lines []string) string {
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if i >= 5 {
			out = append(out, fmt.Sprintf("…等 %d 行", len(lines)-5))
			break
		}
		out = append(out, "「"+truncateRunes(l, 60)+"」")
	}
	return strings.Join(out, "")
}

// normForMatch 匹配归一：小写 + 空白折叠（容忍模型改动大小写与空白，但不容忍改写内容）
func normForMatch(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// truncateRunes 按 rune 截断（不加省略标记以外的内容）
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// ---------------------------------------------------------------------------
// Session 接入
// ---------------------------------------------------------------------------

// getObservations 懒加载观察日志
func (s *Session) getObservations() *observationLog {
	s.mu.Lock()
	if s.observations == nil {
		s.observations = newObservationLog()
	}
	o := s.observations
	s.mu.Unlock()
	return o
}

// setCurrentStep 刷新当前轮次（主循环每轮调用）
func (s *Session) setCurrentStep(n int) {
	s.mu.Lock()
	s.curStep = n
	s.mu.Unlock()
}

// appendUserMessage 以 user 角色追加一条系统生成的消息（持锁）
func (s *Session) appendUserMessage(content string) {
	s.mu.Lock()
	s.Messages = append(s.Messages, chatMessage{Role: "user", Content: content})
	s.mu.Unlock()
}

// currentStep 当前轮次（主循环每轮刷新 curStep；未经主循环的调用按轨迹长度估算）
func (s *Session) currentStep() int {
	s.mu.Lock()
	n := s.curStep
	if n <= 0 {
		n = len(s.StepTrace)/2 + 1
	}
	s.mu.Unlock()
	return n
}

// observeToolCall 记录一次工具调用的输出（在 executeToolCall 返回前调用）
func (s *Session) observeToolCall(toolName string, args map[string]any, result ToolResult) int64 {
	if s.ledgerMode() == "off" {
		return 0
	}
	seq := s.getObservations().record(toolName, argsToString(args), result.Output, result.URL, result.Success, s.currentStep())
	s.noteInjectionSignal(toolName, result.Output, seq) // 注入特征提示（R6）：只提示不拦截
	return seq
}

// ledgerVerifier 台账证据校验回调（生产实现）
func (s *Session) ledgerVerifier() evidenceVerifier {
	if s.ledgerMode() == "off" {
		return nil
	}
	return s.getObservations().verify
}

// all 全量拷贝（被动流量分析等只读用途）
func (o *observationLog) all() []observation {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]observation(nil), o.log...)
}
