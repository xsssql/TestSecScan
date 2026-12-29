package aiAgent

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// ============================================================================
// spill —— 工具结果「插入时溢出」+ 按需取回 + token 感知裁剪（2026-12-19 新增）
// ============================================================================
// ARTEX 的上下文遥测给出过一个很硬的数字：工具结果占 worker 输入 token 的 ~46%，且随轮数
// 二次方增长——每一轮都把之前所有工具输出重新读一遍。TestSecScan 这边每条工具输出进
// 上下文时被硬截到 8 KB，一条 40 KB 的响应只剩前 8 KB，尾部丢掉、中间占着 token。
//
// 借鉴 ARTEX 的 spill：**在插入上下文的那一刻**就把大体积输出换成「头 + 尾 + 标记」，
// 完整输出留在观察日志里（ledger_observe.go），模型需要中间内容时用 search_output 按需取回。
// 为什么在插入时做而不是等到压缩时：进入缓存前缀之后再改写历史会打穿提示词缓存。
//
// 取舍（刻意保守）：只有超过 8 KB 的输出才会被溢出——≤8 KB 的行为与此前完全一致；
// 头 4 KB（响应头 + 报文开头）+ 尾 2 KB（报文结尾/错误汇总）通常已覆盖判读所需。
// ============================================================================

const (
	spillThresholdBytes = 8 * 1024 // 超过它才溢出（与旧的硬截断阈值一致 → 小输出零变化）
	spillHeadBytes      = 4 * 1024
	spillTailBytes      = 2 * 1024
	// contextTrimRatio 估算 token 超过上下文窗口的这个比例就裁剪
	contextTrimRatio = 0.75
	// contextTrimKeepRecentMax / Min token 感知裁剪时尾部保留条数的上下界（每步减 4）
	contextTrimKeepRecentMax = 20
	contextTrimKeepRecentMin = 8
)

// spillMarker 溢出标记的起始词（模型据此知道可用 search_output 取回）
const spillMarkerStart = "…[输出过长已省略中间部分"

// spillForContext 把超大工具输出换成「头 + 尾 + 标记」。seq 为该输出在观察日志里的序号。
func spillForContext(seq int64, output string) string {
	if len(output) <= spillThresholdBytes {
		return output
	}
	head := cutBytes(output, spillHeadBytes)
	tail := output[len(output)-spillTailBytes:]
	return fmt.Sprintf("%s\n%s：共 %d 字节，已保留开头与结尾，完整内容在观察日志 seq=%d。"+
		"需要中间内容时调用 search_output（source=%d，pattern=正则）按需检索，不要重复发送同一请求。\n%s",
		head, spillMarkerStart, len(output), seq, seq, tail)
}

// cutBytes 按字节截断并修复边界处被切断的 UTF-8 序列
func cutBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && cut > max-4 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

// searchOutputTool 按需取回工具
func searchOutputTool() *Tool {
	return &Tool{
		Name: "search_output",
		Description: "在**某一次工具调用的完整输出**里按正则检索，返回每处匹配及其前后文。" +
			"当工具结果里出现「" + spillMarkerStart + "」标记时，说明中间内容被省略、但完整输出仍保留在系统的观察日志里，用本工具取回，\n" +
			"不要为了看完整响应而重复发送同一个请求（重复调用会被系统拦截）。\n" +
			"【参数】\n" +
			"  source(必填): 标记里给出的 seq 序号（整数）；不知道序号时可用 list=true 列出最近 20 条观察\n" +
			"  pattern: Go RE2 正则；省略时直接返回该输出的一段切片（配合 offset/length）\n" +
			"  context: 每处匹配前后各带多少字符（默认 300，上限 2000）\n" +
			"  offset / length: 不填 pattern 时，从完整输出的第 offset 字节起读 length 字节（默认 0 / 6000）\n" +
			"【调用示例】\n" +
			"  {\"source\":12,\"pattern\":\"(?i)error|exception|stack\"}\n" +
			"  {\"source\":12,\"offset\":8000,\"length\":4000}\n" +
			"  {\"list\":true}",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source":  map[string]any{"type": "integer", "description": "观察序号 seq（工具结果溢出标记里给出）"},
				"pattern": map[string]any{"type": "string", "description": "Go RE2 正则（可省略，省略则按 offset/length 读切片）"},
				"context": map[string]any{"type": "integer", "description": "每处匹配前后各带多少字符（默认 300）"},
				"offset":  map[string]any{"type": "integer", "description": "切片起始字节（省略 pattern 时生效）"},
				"length":  map[string]any{"type": "integer", "description": "切片长度字节（默认 6000，上限 12000）"},
				"list":    map[string]any{"type": "boolean", "description": "true=列出最近 20 条观察的序号/工具/大小"},
			},
		},
		Perm:    PermSafe,
		Execute: executeSearchOutput,
	}
}

func executeSearchOutput(_ context.Context, args map[string]any, s *Session) ToolResult {
	if s == nil {
		return ToolResult{Success: false, Output: "会话不可用"}
	}
	log := s.getObservations()
	if argsGetBool(args, "list", false) {
		return ToolResult{Success: true, Output: log.listRecent()}
	}
	seq := int64(argsGetInt(args, "source", 0))
	if seq <= 0 {
		return ToolResult{Success: false, Output: "需要 source（观察序号）。不知道序号时用 list=true 查看。"}
	}
	obs, ok := log.get(seq)
	if !ok {
		return ToolResult{Success: false, Output: fmt.Sprintf("观察 seq=%d 不存在或已滚出日志（日志只保留最近 %d 条）。", seq, observationMaxCount)}
	}
	pattern := strings.TrimSpace(argsGetString(args, "pattern"))
	if pattern == "" {
		off, length := argsGetInt(args, "offset", 0), argsGetInt(args, "length", 6000)
		if off < 0 || off >= len(obs.Output) {
			return ToolResult{Success: false, Output: fmt.Sprintf("offset=%d 超出范围（该输出共 %d 字节）。", off, len(obs.Output))}
		}
		if length <= 0 {
			length = 6000
		}
		if length > 12000 {
			length = 12000
		}
		end := off + length
		if end > len(obs.Output) {
			end = len(obs.Output)
		}
		return ToolResult{Success: true, Output: fmt.Sprintf("[seq=%d %s 字节 %d~%d / %d]\n%s", seq, obs.Tool, off, end, len(obs.Output), obs.Output[off:end])}
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 正则表达式无效 " + err.Error()}
	}
	ctx := argsGetInt(args, "context", 300)
	if ctx <= 0 {
		ctx = 300
	}
	if ctx > 2000 {
		ctx = 2000
	}
	locs := re.FindAllStringIndex(obs.Output, 20)
	if len(locs) == 0 {
		return ToolResult{Success: true, Output: fmt.Sprintf("seq=%d（%s，%d 字节）里没有匹配。", seq, obs.Tool, len(obs.Output))}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "seq=%d（%s）共 %d 处匹配：\n", seq, obs.Tool, len(locs))
	for i, loc := range locs {
		a, b := fixRuneBounds(obs.Output, loc[0]-ctx, loc[1]+ctx)
		fmt.Fprintf(&sb, "[%d] …%s>>>%s<<<%s…\n", i+1, obs.Output[a:loc[0]], obs.Output[loc[0]:loc[1]], obs.Output[loc[1]:b])
	}
	return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody)}
}

// fixRuneBounds 把字节边界夹到 [0,len] 并挪到完整的 UTF-8 序列上
func fixRuneBounds(s string, a, b int) (int, int) {
	if a < 0 {
		a = 0
	}
	if b > len(s) {
		b = len(s)
	}
	for a > 0 && a < len(s) && !utf8RuneStart(s[a]) {
		a--
	}
	for b > a && b < len(s) && !utf8RuneStart(s[b]) {
		b--
	}
	return a, b
}

// listRecent 最近观察的清单（模型不知道序号时用）
func (o *observationLog) listRecent() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := len(o.log)
	if n == 0 {
		return "观察日志为空。"
	}
	start := n - 20
	if start < 0 {
		start = 0
	}
	var sb strings.Builder
	for i := n - 1; i >= start; i-- {
		ob := o.log[i]
		fmt.Fprintf(&sb, "seq=%d  tool=%s  %d 字节  ok=%v  url=%s\n", ob.Seq, ob.Tool, len(ob.Output), ob.Success, ob.URL)
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// token 感知裁剪
// ---------------------------------------------------------------------------

// estimatedContextTokens 估算当前上下文 token（字符数 / charsPerToken，另加工具 schema）
func (s *Session) estimatedContextTokens(schemaBytes int) int {
	s.mu.Lock()
	n := 0
	for i := range s.Messages {
		n += len(s.Messages[i].Content)
		for _, tc := range s.Messages[i].ToolCalls {
			n += len(tc.Function.Arguments)
		}
	}
	s.mu.Unlock()
	return (n + schemaBytes) / charsPerToken
}

// contextTokenLimit 按当前模型估算的裁剪阈值（窗口 × contextTrimRatio）
func (s *Session) contextTokenLimit() int {
	limit, _ := contextLimitForModel(s.EffectiveProvider().Model)
	return int(float64(limit) * contextTrimRatio)
}

// TrimMessagesForTokens token 感知裁剪：估算占用超过 limit 时逐步收缩尾部保留条数。
// 与按条数的 TrimMessages 并存：条数阈值管"消息很多但都不长"，token 阈值管"消息不多但很长"。
func (s *Session) TrimMessagesForTokens(limit, schemaBytes int) {
	if limit <= 0 {
		return
	}
	if s.estimatedContextTokens(schemaBytes) <= limit {
		return
	}
	for keep := contextTrimKeepRecentMax; keep >= contextTrimKeepRecentMin; keep -= 4 {
		s.trimMessagesKeeping(keep)
		if s.estimatedContextTokens(schemaBytes) <= limit {
			return
		}
	}
}

// recordContextUsage 上下文用量遥测（只记长度与计数，不记内容）——单独存放、随 StepsJson 的
// contextUsage 键导出。**不写进步骤轨迹**：轨迹被用作"本会话做过事没有"的判据（失败报告补写等），
// 混入遥测会让纯空转会话被误判为有工作。
// 供事后分析"token 花在哪"（ARTEX context-telemetry 的同构物）。
func (s *Session) recordContextUsage(stepNo, estTokens, msgCount, schemaBytes, tokens int) {
	s.mu.Lock()
	// 分段字节（R5，2026-12-19）：系统提示 / 管理员提示词 / 工具结果 / 助手 / 用户，事后可看输入花在哪
	c := contextSectionsOf(s.Messages)
	s.ctxUsage = append(s.ctxUsage, map[string]any{
		"round": stepNo, "est_tokens": estTokens,
		"messages": msgCount, "schema_bytes": schemaBytes, "llm_tokens": tokens,
		"system_bytes": c.System, "prompt_bytes": len(s.PromptContent) + len(s.Task.PromptContent),
		"tool_result_bytes": c.ToolResult, "assistant_bytes": c.Assistant, "user_bytes": c.User,
		"time": ledgerNow(),
	})
	s.mu.Unlock()
}
