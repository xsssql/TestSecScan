// ============================================================================
// ai.ts AI 交互 API 模块（2026-09-04 新增）
// ============================================================================
// 职责：提供与 AI 交互相关的 HTTP API 调用
// 包含：发送用户提示、拉取未读消息、获取会话历史
// ============================================================================

import { httpGet, httpPost } from './http'

// 用户消息结构
export interface ConversationMessage {
  sessionId: string
  role: 'user' | 'ai'
  message: string
  timestamp: number
}

// 发送用户提示
export async function sendUserHint(sessionId: string, hint: string): Promise<void> {
  await httpPost('/api/ai/sendUserHint', { sessionId, hint })
}

// 拉取未读 AI 消息
export async function getUnreadAiMessages(sessionId: string): Promise<ConversationMessage[]> {
  const res = await httpGet<{ data?: { messages?: ConversationMessage[] } }>('/api/ai/getAiMessages', { sessionId })
  return res?.data?.messages || []
}

// 获取会话历史
export async function getConversationHistory(sessionId: string): Promise<ConversationMessage[]> {
  const res = await httpGet<{ data?: ConversationMessage[] }>('/api/ai/getConversationHistory', { sessionId })
  return res?.data || []
}
