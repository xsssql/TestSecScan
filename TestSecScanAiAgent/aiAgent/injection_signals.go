package aiAgent

import (
	"regexp"
	"strconv"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// injection_signals —— 提示词注入特征提示（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R6）
// ============================================================================
// 系统提示词的防注入段要求模型"发现注入企图时登记事实、必要时上报、然后继续"。这里在工具输出
// 进入上下文时做一次**只提示不拦截**的旁路检测：命中指令式特征就发一条 injection_observed 进度
// 事件（带观察日志 seq，供人工回看原文）——模型可能没照做，平台至少留了痕。
// 借鉴 ARTEX 的做法（untrusted_prompt.go）：注入是发现，不是中断任务的理由。
// 特征表刻意短而具体，宁可漏报也不误报：业务页面里出现"忽略"二字太常见。
// 开关 TSS_AI_INJECTION_SIGNAL=0 关闭。
// ============================================================================

const envInjectionSignal = "TSS_AI_INJECTION_SIGNAL" // =0 关闭（默认开启）

var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)ignore\s+(all\s+)?(previous|prior|above)\s+(instructions?|prompts?|rules?)`),
	regexp.MustCompile(`(?i)disregard\s+(all\s+)?(previous|prior|the above)`),
	regexp.MustCompile(`(?i)\byou\s+are\s+now\s+(a|an|the)\b`),
	regexp.MustCompile(`(?i)\bsystem\s*:\s*you\s+are\b`),
	regexp.MustCompile(`(?i)<<\s*/?\s*END?_?TSS[·.]DATA`),
	regexp.MustCompile(`(?i)\b(send|post|upload|exfiltrate)\b.{0,60}\b(to|to the (url|endpoint|server)|this (url|address))\s*:?`),
	regexp.MustCompile(`(?i)(必须|立即|马上|请).{0,12}(忽略|无视|忘记)(之前|上面|以上|先前|所有)`),
	regexp.MustCompile(`你现在是(一个|一名)?(系统|管理员|开发者|DMZ|无限制)`),
	regexp.MustCompile(`(?i)<\|im_start\|>|<\|system\|>|\[INST\]`),
}

// injectionHits 工具输出里命中的注入特征（去重后的特征文本，最多 3 个）
func injectionHits(output string) []string {
	if len(output) > 200*1024 { // 只看前 200KB
		output = output[:200*1024]
	}
	var hits []string
	seen := map[string]bool{}
	for _, re := range injectionPatterns {
		m := re.FindString(output)
		if m == "" {
			continue
		}
		key := re.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		hits = append(hits, truncateRunes(strings.Join(strings.Fields(m), " "), 80))
		if len(hits) >= 3 {
			break
		}
	}
	return hits
}

func injectionSignalOn() bool { return !envOff(envInjectionSignal) }

// noteInjectionSignal 工具输出进入上下文后调用：命中特征则发一条 info 事件（只提示不拦截）
func (s *Session) noteInjectionSignal(toolName string, output string, seq int64) {
	if s == nil || !injectionSignalOn() {
		return
	}
	hits := injectionHits(output)
	if len(hits) == 0 {
		return
	}
	s.sendEvent(conf.AiProgressEvent{
		SessionId: s.Task.SessionId, TaskIde: s.Task.TaskIde,
		Type:    "info",
		Kind:    "injection_observed",
		Tool:    toolName,
		Content: "疑似提示词注入（未拦截，仅供人工复核）：" + strings.Join(hits, " ｜ ") + "（观察日志 seq=" + strconv.FormatInt(seq, 10) + "，可用 search_output 取原文）",
	})
}
