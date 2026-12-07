package aiAgent

// session_stats.go —— 会话统计快照（2026-09-14 新增）
//
// 用途：GUI「AI 渗透代理 → 历史任务」聊天框新增的统计按钮（发送按钮左侧），点击后展示
// 上下文容量占用、工具调用次数、消息条数、发现数量、技能与系统提示占用等进度条。
//
// 数据来源全部是会话内的**真实计数**（不估算数量本身）：
//   - 消息条数/角色分布：`Session.Messages`
//   - 工具调用/工具返回/思考轮数：`Session.StepTrace`（kind=action / tool_result / thought）
//   - 已上报漏洞：`Session.reportedVulnNames`（去重后的漏洞名集合）
//   - 技能与工具：`Session.SkillTools` / `Session.Tools`
//   - 系统提示与对话历史占用：按字符数 + 统一 token 估算系数换算
//
// 唯一"估算"的是 **上下文窗口总量**（ContextLimit）：模型本身不返回窗口大小，
// 这里按模型名匹配内置表（可识别主流模型），未命中回退默认值，并在 ContextLimitSource
// 里标明来源，GUI 会据实标注"按模型/默认估算"，不谎称是精确值。

import (
	"encoding/json"
	"sort"
	"strings"

	conf "github.com/AiAgent/confType"
)

// defaultContextLimit 未识别模型时的上下文窗口默认估算（多数现代模型 >= 128k）
const defaultContextLimit = 128000

// charsPerToken 字符→token 的粗略换算系数。
// 中文约 1 字≈0.6~1 token、英文约 4 字符≈1 token；取 3 作为中英混排的折中，
// 仅用于界面上"占用多少"的估算展示，不参与任何功能判定。
const charsPerToken = 3

// modelContextTable 常见模型的上下文窗口（token）。命中即用；未命中用默认值。
// 键为模型名的小写子串（按长度降序匹配，保证更具体的名字优先）。
var modelContextTable = map[string]int{
	"claude-3":          200000,
	"claude-4":          200000,
	"claude-sonnet":     200000,
	"claude-opus":       200000,
	"claude":            200000,
	"gpt-4o":            128000,
	"gpt-4.1":           1000000,
	"gpt-5":             400000,
	"o1":                200000,
	"o3":                200000,
	"o4":                200000,
	"deepseek-reasoner": 65536,
	"deepseek-chat":     65536,
	"deepseek":          65536,
	"qwen3":             131072,
	"qwen2.5":           131072,
	"qwen-long":         1000000,
	"qwen":              131072,
	"kimi":              131072,
	"moonshot":          131072,
	"glm-4":             131072,
	"glm":               131072,
	"gpt-3.5":           16385,
	"llama3":            131072,
	"llama":             8192,
	"gemini-1.5":        1000000,
	"gemini-2":          1000000,
}

// contextLimitForModel 按模型名估算上下文窗口，返回 (容量, 来源)；来源取值 "model"/"default"。
func contextLimitForModel(model string) (int, string) {
	m := strings.ToLower(strings.TrimSpace(model))
	if m != "" {
		// 更长的键优先（避免 "gpt-4" 抢在 "gpt-4o" 前面）
		keys := make([]string, 0, len(modelContextTable))
		for k := range modelContextTable {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
		for _, k := range keys {
			if strings.Contains(m, k) {
				return modelContextTable[k], "model"
			}
		}
	}
	return defaultContextLimit, "default"
}

// AiSessionStats 会话统计快照（Agent → Controller → GUI）。
// 镜像约束：控制器 dispatch 侧仅做透传，GUI TS 侧按同名字段消费。
type AiSessionStats struct {
	SessionId string `json:"SessionId"`
	Model     string `json:"Model"` // 当前生效模型（会话级覆盖优先）

	// 上下文占用（token）
	TokensUsed     int `json:"TokensUsed"`     // 本会话累计消耗（含续聊轮）
	TokensThisTurn int `json:"TokensThisTurn"` // 本轮（人工续聊起点之后）消耗
	ContextLimit   int `json:"ContextLimit"`   // 估算的上下文窗口
	// ContextLimitSource 容量来源：model=按模型名匹配；default=未识别用默认值
	ContextLimitSource string `json:"ContextLimitSource"`

	// 占用构成（按字符估算，用于展示"系统提示/技能定义/对话历史各占多少"）
	SystemPromptChars int `json:"SystemPromptChars"` // 系统提示词字符数
	SkillDefsChars    int `json:"SkillDefsChars"`    // 工具（技能）定义字符数
	HistoryChars      int `json:"HistoryChars"`      // 对话历史字符数
	ManualsChars      int `json:"ManualsChars"`      // 人工提示字符数（用户引导/续聊）

	// 计数
	Messages          int `json:"Messages"`          // 历史消息总条数
	UserMessages      int `json:"UserMessages"`      // user 角色条数
	AssistantMessages int `json:"AssistantMessages"` // assistant 角色条数
	ToolResults       int `json:"ToolResults"`       // tool 角色条数（=工具返回条数）
	Rounds            int `json:"Rounds"`            // LLM 调用轮数（thought 步骤数）
	ToolCalls         int `json:"ToolCalls"`         // 实际执行的工具调用次数（action 步骤数）
	UserHints         int `json:"UserHints"`         // 人工下发提示条数
	ReportedVulns     int `json:"ReportedVulns"`     // 已上报（report_vuln）去重漏洞数
	AuditFindings     int `json:"AuditFindings"`     // 审计粗筛发现条数

	// 技能 / 工具
	Skills    []string `json:"Skills"`    // 本次会话启用的技能工具白名单
	ToolCount int      `json:"ToolCount"` // 实际可用工具数
}

// StatsSnapshot 生成统计快照（并发安全：全程持锁读快照）
func (s *Session) StatsSnapshot() AiSessionStats {
	s.mu.Lock()
	msgs := make([]chatMessage, len(s.Messages))
	copy(msgs, s.Messages)
	steps := make([]map[string]any, len(s.StepTrace))
	copy(steps, s.StepTrace)
	tokens := s.TokenUsage
	base := s.tokenBase
	vulns := len(s.reportedVulnNames)
	s.mu.Unlock()

	st := AiSessionStats{
		SessionId:      s.Task.SessionId,
		Model:          s.EffectiveProvider().Model,
		TokensUsed:     tokens,
		TokensThisTurn: maxInt(0, tokens-base),
		Messages:       len(msgs),
		ReportedVulns:  vulns,
		AuditFindings:  len(s.auditFindingsSnapshot()),
		Skills:         append([]string(nil), s.SkillTools...),
		ToolCount:      len(s.Tools),
	}
	st.ContextLimit, st.ContextLimitSource = contextLimitForModel(st.Model)

	for i := range msgs {
		m := &msgs[i]
		n := len(m.Content)
		for _, tc := range m.ToolCalls {
			n += len(tc.Function.Name) + len(tc.Function.Arguments)
		}
		switch m.Role {
		case "system":
			st.SystemPromptChars += n
		case "user":
			st.UserMessages++
			st.HistoryChars += n
			if strings.Contains(m.Content, userHintMarker) {
				st.ManualsChars += n
				st.UserHints++
			}
		case "assistant":
			st.AssistantMessages++
			st.HistoryChars += n
		case "tool":
			st.ToolResults++
			st.HistoryChars += n
		default:
			st.HistoryChars += n
		}
	}
	for _, sp := range steps {
		switch asString(sp["step"]) {
		case "thought":
			st.Rounds++
		case "action":
			st.ToolCalls++
		}
	}
	// 工具定义（技能）占用：与实际下发给 LLM 的 schema 同源
	if raw, err := json.Marshal(toolDefsOf(s)); err == nil {
		st.SkillDefsChars = len(raw)
	}
	return st
}

// userHintMarker 人工提示在消息文本里的标记（buildUserHintMessage 的固定前缀），
// 用于统计人工提示条数；改动该前缀需同步此处。
const userHintMarker = "【用户人工指令】"

// toolDefsOf 取会话工具定义（与 Agent 循环下发的一致）
func toolDefsOf(s *Session) []llmToolDef {
	defs := make([]llmToolDef, 0, len(s.Tools))
	for _, t := range s.Tools {
		defs = append(defs, t.llmSchema())
	}
	return defs
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// EstimatedTokens 字符数 → 估算 token（供 GUI 展示占用构成）
func EstimatedTokens(chars int) int {
	if chars <= 0 {
		return 0
	}
	return chars / charsPerToken
}

// ── Manager 侧：响应 GUI 的统计请求（含已结束但保留上下文的会话）────────────

// SessionStats 取指定会话的统计快照。
// 活跃会话与 parked（已结束但保留上下文）会话都能取到 —— 这正是"任务结束后仍可查看统计"的前提。
func (m *ManagerStruct) SessionStats(sessionId string) (AiSessionStats, bool) {
	m.mu.Lock()
	s := m.sessions[sessionId]
	if s == nil {
		s = m.parked[sessionId]
	}
	m.mu.Unlock()
	if s == nil {
		return AiSessionStats{}, false
	}
	return s.StatsSnapshot(), true
}

// SendSessionStats 生成统计并回传控制器（控制器再转发给观看该会话的 GUI）
func (m *ManagerStruct) SendSessionStats(sessionId string) {
	st, ok := m.SessionStats(sessionId)
	if !ok {
		st = AiSessionStats{SessionId: sessionId, ContextLimit: defaultContextLimit, ContextLimitSource: "default"}
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdSessionStats,
		"controller", sessionId, conf.AiCmdSessionStats, st)
}
