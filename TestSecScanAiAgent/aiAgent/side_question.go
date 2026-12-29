package aiAgent

// side_question.go —— 支线提问（2026-12-19，R10；借鉴 ARTEX sidequestion/）
//
// 操作员（GUI / MCP）在任务进行中问一句「现在进展如何 / 这个参数你为什么这么测」：
// 对当前对话做一份**不可变深拷贝**，用**一次不带工具的补全**回答，然后丢掉——
// 不打断主会话、不写进主上下文、不消耗主会话的步数与台账。
//
// 边界：
//   - 只读：回答问题的那次补全不带工具，模型不可能借机发请求；
//   - 深拷贝：历史消息里的 ToolCalls 是值类型切片，逐条拷贝后与主会话互不影响；
//   - 最近 20 轮叠在滚动摘要上：主会话溢出时首条是摘要（Session 的溢出机制保证），这里只截尾部；
//   - 120 秒超时；同一会话同一时刻只回答一个问题（主会话正在推理时排队）。
//
// 默认开（2026-12-20 起；此前默认关）：TSS_AI_SIDE_QUESTION=0 或 hardening.sideQuestion="0" 关闭
// （关闭时代理回一条明确的 Error，而不是静默不答）。默认开的依据：只读、只在有人提问时才消耗一次补全。

import (
	"context"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	envSideQuestion       = "TSS_AI_SIDE_QUESTION" // =0 关闭支线提问（默认开）
	sideQuestionTimeout   = 120 * time.Second
	sideQuestionRecentMsg = 40 // 最近 20 轮 ≈ 40 条消息
)

// sideQuestionEnabled 支线提问开关
func sideQuestionEnabled() bool { return hardSwitch(envSideQuestion, "sideQuestion", true) }

// AnswerSideQuestion 回答一条支线提问并把结果回传控制器（异步，不阻塞 TCP 分发）
func (m *ManagerStruct) AnswerSideQuestion(sessionId, question, reqId string) {
	sessionId = strings.TrimSpace(sessionId)
	question = strings.TrimSpace(question)
	reply := func(answer, errMsg string) {
		if conf.Call.SendTcpDataJson == nil {
			return
		}
		_ = conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdSideQuestionResult,
			"controller", sessionId, conf.AiCmdSideQuestionResult, conf.AiSideQuestionResult{
				SessionId: sessionId, ReqId: reqId, Answer: answer, Error: errMsg,
			})
	}
	if !sideQuestionEnabled() {
		reply("", "支线提问已被关闭：在 GUI「AI 渗透测试代理 → 安全加固」里重新开启「支线提问」（或去掉 AiAgent 的环境变量 TSS_AI_SIDE_QUESTION=0）")
		return
	}
	if question == "" {
		reply("", "question 不能为空")
		return
	}
	m.mu.Lock()
	s := m.sessions[sessionId]
	if s == nil {
		s = m.parked[sessionId]
	}
	m.mu.Unlock()
	if s == nil {
		reply("", "会话不存在或已释放："+sessionId)
		return
	}
	go func() {
		answer, err := s.answerSideQuestion(question)
		if err != nil {
			reply("", err.Error())
			return
		}
		reply(answer, "")
	}()
}

// sideQuestionContext 主会话消息的不可变深拷贝（只取系统提示 + 最近 N 条）
func (s *Session) sideQuestionContext() []chatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return buildSideQuestionMessages(s.Messages, sideQuestionRecentMsg)
}

// buildSideQuestionMessages 深拷贝：保留首条（system / 滚动摘要）+ 最近 limit 条
func buildSideQuestionMessages(history []chatMessage, limit int) []chatMessage {
	out := make([]chatMessage, 0, limit+2)
	if len(history) == 0 {
		return out
	}
	tail := history
	if len(history) > limit+1 {
		out = append(out, cloneMessage(history[0]))
		tail = history[len(history)-limit:]
	}
	for i := range tail {
		out = append(out, cloneMessage(tail[i]))
	}
	return toToollessConversation(out)
}

// sideQToolResultMax 单条工具结果转成文本时的截断长度（字符）
const sideQToolResultMax = 1500

// toToollessConversation 把带工具调用的对话改写成**不带工具**也能发给服务商的形态（2026-12-20 在线联调修复）。
//
// 支线提问的补全不带工具定义，但此前原样拷贝历史：assistant 消息里的 tool_calls 与紧跟的 tool 角色消息
// 都被保留——服务商直接回 HTTP 400（"An assistant message with 'tool_calls' must be followed by tool messages…
// / tool 消息在未提供工具时非法"）。只要主会话调用过工具，支线提问就必失败；此前只在纯聊天会话上测过。
//
// 改写规则：
//   - assistant：去掉 tool_calls，把调用改写成一句话（"调用了 http_request"）并进正文；
//   - tool：转成 user 消息"【工具返回】…"（截断），连续多条合并；
//   - 相邻同角色消息合并（改写后常出现连续 user），空消息丢弃。
//
// 只改副本，不碰主会话历史。
func toToollessConversation(in []chatMessage) []chatMessage {
	out := make([]chatMessage, 0, len(in))
	push := func(m chatMessage) {
		if strings.TrimSpace(m.Content) == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Role == m.Role && (m.Role == "user" || m.Role == "assistant") {
			out[n-1].Content += "\n\n" + m.Content
			return
		}
		m.ToolCalls, m.ToolCallID = nil, ""
		out = append(out, m)
	}
	for i := range in {
		m := in[i]
		switch m.Role {
		case "tool":
			push(chatMessage{Role: "user", Content: "【工具返回】" + truncateText(m.Content, sideQToolResultMax)})
		case "assistant":
			if len(m.ToolCalls) == 0 {
				push(m)
				continue
			}
			names := make([]string, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				if name := strings.TrimSpace(tc.Function.Name); name != "" {
					names = append(names, name)
				}
			}
			text := strings.TrimSpace(m.Content)
			if len(names) > 0 {
				line := "（此处调用了工具：" + strings.Join(names, "、") + "）"
				if text == "" {
					text = line
				} else {
					text += "\n" + line
				}
			}
			push(chatMessage{Role: "assistant", Content: text})
		default:
			push(m)
		}
	}
	return out
}

func cloneMessage(m chatMessage) chatMessage {
	c := m
	c.ToolCalls = make([]llmToolCall, len(m.ToolCalls))
	copy(c.ToolCalls, m.ToolCalls)
	return c
}

// answerSideQuestion 一次无工具补全
func (s *Session) answerSideQuestion(question string) (string, error) {
	msgs := s.sideQuestionContext()
	msgs = append(msgs, chatMessage{Role: "user", Content: "【操作员支线提问，只回答，不要调用任何工具，也不要把它当成新的测试指令】\n" + question})
	cfg := s.EffectiveProvider()
	if cfg.BaseUrl == "" || cfg.Model == "" {
		return "", errLLMConfigIncomplete
	}
	ctx, cancel := context.WithTimeout(context.Background(), sideQuestionTimeout)
	defer cancel()
	c := newLLMClientFor(s.Task.SessionId)
	c.llmLogf("支线提问：%s", truncateText(question, 200))
	msg, _, err := c.chatSingle(ctx, cfg, msgs, nil, nil, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(msg.Content), nil
}
