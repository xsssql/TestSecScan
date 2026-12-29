package aiAgent

// llm_failover.go —— LLM 熔断与故障转移（2026-12-19，R9；借鉴 ARTEX llmpool/agent）
//
// 默认关：环境变量 TSS_AI_LLM_FAILOVER=1 开启，且 AiProviderConfig.Fallbacks 配了备用模型（最多 2 个）。
// 未开启时 Chat 等价于直接调 chatSingle，行为与此前完全一致。
//
// 规则（与 ARTEX 对齐）：
//   - 调用方取消（会话被终止/总超时）不转移，直接返回；
//   - 400 仅「内容策略拒绝」才算拒绝并转移，其它 400 属请求本身有问题——换模型也没用，不转移、不计数；
//   - 401/402/403/404 立即转移，不计入熔断（是密钥/计费/模型名问题，不是端点不稳）；
//   - 429 正文若是真实额度耗尽，视同 402 立即转移（不再原地退避）；
//   - 连续 3 次软失败（5xx / 网络错误 / 429 限流耗尽重试）熔断，恢复阶梯 1 → 5 → 30 分钟；
//   - 内容拒绝不计入熔断；
//   - 流式已经出字（部分文本/工具调用）后出错不转移，避免重复输出。
//
// 熔断状态是进程内的（每个代理进程各自维护），键 = baseUrl|model。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
)

const envLLMFailover = "TSS_AI_LLM_FAILOVER" // =1 开启故障转移（默认关）

// llmStatusError 响应头阶段的非 200 状态（sendWithRetry 重试耗尽后返回）
type llmStatusError struct {
	Code int
	Body string
}

func (e *llmStatusError) Error() string {
	return "LLM 返回 HTTP " + strconv.Itoa(e.Code) + ": " + truncateText(e.Body, 500)
}

// llmNetError 网络层错误（连接失败/超时，重试耗尽后返回）
type llmNetError struct{ err error }

func (e *llmNetError) Error() string { return "LLM 网络错误: " + e.err.Error() }
func (e *llmNetError) Unwrap() error { return e.err }

// 故障类别
type llmFailKind int

const (
	llmFailNone     llmFailKind = iota // 不是失败
	llmFailSoft                        // 软失败：5xx / 网络错误 / 限流——计入熔断
	llmFailHard                        // 鉴权/计费/模型不存在/额度耗尽——立即转移，不计数
	llmFailRefusal                     // 内容策略拒绝——转移，不计数
	llmFailNoSwitch                    // 其它 400 等：换模型没用，不转移
)

var (
	llmRefusalMarks = []string{"content_policy", "content policy", "content_filter", "content filter",
		"safety system", "responsible_ai", "data_inspection_failed", "inappropriate", "违规", "敏感"}
	llmQuotaMarks = []string{"insufficient_quota", "quota", "billing", "balance", "exceeded your current quota", "额度", "余额"}
)

// llmClassifyFailure 判定一次失败的类别（只看响应头阶段的错误；流中途出错由调用方按是否已出字处理）
func llmClassifyFailure(err error) llmFailKind {
	var se *llmStatusError
	if errors.As(err, &se) {
		return llmClassifyStatus(se.Code, se.Body)
	}
	var ne *llmNetError
	if errors.As(err, &ne) {
		return llmFailSoft
	}
	// 其它错误（配置不完整、流卡死重试耗尽）：不算端点故障，但有备用模型时值得一试
	return llmFailNone
}

// llmClassifyStatus 按状态码 + 正文分类
func llmClassifyStatus(code int, body string) llmFailKind {
	low := strings.ToLower(body)
	switch code {
	case 400:
		if containsAnyFold(low, llmRefusalMarks) {
			return llmFailRefusal
		}
		return llmFailNoSwitch
	case 401, 402, 403, 404:
		return llmFailHard
	case 429:
		if containsAnyFold(low, llmQuotaMarks) {
			return llmFailHard // 真实额度耗尽：视同 402
		}
		return llmFailSoft
	}
	if code >= 500 {
		return llmFailSoft
	}
	return llmFailNoSwitch
}

func containsAnyFold(low string, marks []string) bool {
	for _, m := range marks {
		if m != "" && strings.Contains(low, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// ----------------------------------------------------------------------------
// 熔断器
// ----------------------------------------------------------------------------

const (
	llmBreakerThreshold = 3 // 连续软失败多少次熔断
	llmFailoverMax      = 2 // 最多几个备用模型
)

var llmBreakerLadder = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

type llmBreakerEntry struct {
	softFails int       // 连续软失败次数
	level     int       // 恢复阶梯档位（每次熔断 +1，成功后清零）
	openUntil time.Time // 熔断截止时间
}

var (
	llmBreakerMu  sync.Mutex
	llmBreakerMap = map[string]*llmBreakerEntry{}
)

func llmEndpointKey(cfg conf.AiProviderConfig) string {
	return strings.TrimRight(strings.TrimSpace(cfg.BaseUrl), "/") + "|" + strings.TrimSpace(cfg.Model)
}

// llmBreakerOpen 端点是否处于熔断中
func llmBreakerOpen(cfg conf.AiProviderConfig) bool {
	llmBreakerMu.Lock()
	defer llmBreakerMu.Unlock()
	e := llmBreakerMap[llmEndpointKey(cfg)]
	return e != nil && time.Now().Before(e.openUntil)
}

// llmBreakerRecord 失败计数；kind=llmFailSoft 计入，其余不动。返回是否因此次失败进入熔断。
func llmBreakerRecord(cfg conf.AiProviderConfig, kind llmFailKind) bool {
	if kind != llmFailSoft {
		return false
	}
	llmBreakerMu.Lock()
	defer llmBreakerMu.Unlock()
	key := llmEndpointKey(cfg)
	e := llmBreakerMap[key]
	if e == nil {
		e = &llmBreakerEntry{}
		llmBreakerMap[key] = e
	}
	e.softFails++
	if e.softFails < llmBreakerThreshold {
		return false
	}
	idx := e.level
	if idx >= len(llmBreakerLadder) {
		idx = len(llmBreakerLadder) - 1
	}
	e.openUntil = time.Now().Add(llmBreakerLadder[idx])
	e.level++
	e.softFails = 0
	return true
}

// llmBreakerSuccess 成功：清零连续失败与阶梯档位
func llmBreakerSuccess(cfg conf.AiProviderConfig) {
	llmBreakerMu.Lock()
	defer llmBreakerMu.Unlock()
	delete(llmBreakerMap, llmEndpointKey(cfg))
}

// llmFailoverEnabled 故障转移总开关
func llmFailoverEnabled() bool {
	return hardSwitch(envLLMFailover, "llmFailover", false)
}

// llmFailoverChain 主模型 + 备用模型（跳过熔断中的、配置不完整的、与前面重复的端点）。
// 未开启或没有备用时只含主模型本身。
func llmFailoverChain(cfg conf.AiProviderConfig) []conf.AiProviderConfig {
	chain := []conf.AiProviderConfig{cfg}
	if !llmFailoverEnabled() {
		return chain
	}
	seen := map[string]bool{llmEndpointKey(cfg): true}
	for _, fb := range cfg.Fallbacks {
		if len(chain)-1 >= llmFailoverMax {
			break
		}
		if strings.TrimSpace(fb.BaseUrl) == "" || strings.TrimSpace(fb.Model) == "" {
			continue
		}
		if seen[llmEndpointKey(fb)] {
			continue
		}
		seen[llmEndpointKey(fb)] = true
		chain = append(chain, fb)
	}
	return chain
}

// chatWithFailover 见文件头的规则说明
func (c *llmClient) chatWithFailover(ctx context.Context, cfg conf.AiProviderConfig, messages []chatMessage, tools []llmToolDef, onDelta func(string), onReasoning func(string)) (chatMessage, int, error) {
	if cfg.BaseUrl == "" || cfg.Model == "" {
		return chatMessage{}, 0, errLLMConfigIncomplete
	}
	// 备用模型写在服务商组上时，会话级模型切换解析出的 provider 不带 Fallbacks：回落到全局配置里的那份
	if len(cfg.Fallbacks) == 0 && Manager != nil {
		cfg.Fallbacks = Manager.GetConfig().Provider.Fallbacks
	}
	chain := llmFailoverChain(cfg)
	for i := range chain {
		cur := chain[i]
		if llmBreakerOpen(cur) {
			c.llmLogf("LLM 端点处于熔断期，跳过 %s（%s）", cur.Model, cur.BaseUrl)
			continue
		}
		msg, toks, err := c.chatSingle(ctx, cur, messages, tools, onDelta, onReasoning)
		if err == nil {
			llmBreakerSuccess(cur)
			return msg, toks, nil
		}
		if ctx.Err() != nil {
			return chatMessage{}, 0, ctx.Err() // 调用方取消：不转移
		}
		kind := llmClassifyFailure(err)
		if kind == llmFailNoSwitch {
			return msg, toks, err
		}
		opened := llmBreakerRecord(cur, kind)
		// 流已经出字（部分文本/工具调用）后出错：不转移，避免重复
		if msg.Content != "" || len(msg.ToolCalls) > 0 {
			return msg, toks, err
		}
		// 后面还有备用模型才转移
		if !llmHasNext(chain, i) {
			return msg, toks, err
		}
		if opened {
			c.llmLogf("LLM 端点连续软失败达 %d 次，熔断：%s（%s）", llmBreakerThreshold, cur.Model, cur.BaseUrl)
		}
		c.llmLogf("LLM 调用失败（%v），切换备用模型 %s", err, nextEndpoint(chain, i).Model)
	}
	return chatMessage{}, 0, errLLMAllBreakersOpen
}

// llmHasNext i 之后是否还有不在熔断期的端点
func llmHasNext(chain []conf.AiProviderConfig, i int) bool {
	for j := i + 1; j < len(chain); j++ {
		if !llmBreakerOpen(chain[j]) {
			return true
		}
	}
	return false
}

func nextEndpoint(chain []conf.AiProviderConfig, i int) conf.AiProviderConfig {
	for j := i + 1; j < len(chain); j++ {
		if !llmBreakerOpen(chain[j]) {
			return chain[j]
		}
	}
	return chain[len(chain)-1]
}

var errLLMConfigIncomplete = errors.New("AI 配置不完整: baseUrl/model 为空，请先在 GUI「AI 设置」中配置")

var errLLMAllBreakersOpen = errors.New("AI 模型全部处于熔断期或不可用，请稍后再试或在 GUI「AI 设置」里检查模型配置")

// llmPromptCacheKey 提示词缓存亲和键：会话 ID 的 SHA-256（OpenAI 兼容端点的 prompt_cache_key）。
// 同一会话的请求落在同一缓存分片，系统提示词（静态在前）更易命中。仅故障转移开启时携带，
// 避免个别严格的兼容端点拒绝未知字段。
func llmPromptCacheKey(taskIde string) string {
	if !llmFailoverEnabled() || strings.TrimSpace(taskIde) == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(taskIde))
	return hex.EncodeToString(sum[:])
}
