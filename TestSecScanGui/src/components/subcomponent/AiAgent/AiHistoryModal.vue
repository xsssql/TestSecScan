<!--
  /src/components/subcomponent/AiAgent/AiHistoryModal.vue
  AI 渗透历史模态框（2026-09-01 新增）
  展示某任务的所有 AI 渗透会话：会话列表 + 两个 tab（历史对话 / 工具调用与请求）
  数据源：ListAiHistory（会话列表） + GetAiHistory（单个会话详情）
-->
<template>
  <div class="ai-hm-overlay" @click.self="$emit('close')">
    <div class="ai-hm-modal">
      <!-- 标题栏 -->
      <div class="ai-hm-head">
        <div class="ai-hm-title">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <span>{{ $t('common.aiPentestHistory') }}</span>
          <span class="ai-hm-task-ide" v-if="taskIde">{{ $t('CaResult.Export.MetaTask') }}{{ taskIde }}</span>
        </div>
        <button class="ai-hm-close" @click="$emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
          </svg>
        </button>
      </div>

      <!-- 加载状态 -->
      <div v-if="loading" class="ai-hm-loading">
        <svg class="spin" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10" stroke-dasharray="32" stroke-dashoffset="12"/>
        </svg>
        {{ $t('common.loadingDots') }}
      </div>

      <!-- 主内容 -->
      <div v-else class="ai-hm-body">
        <!-- 左侧会话列表 -->
        <div class="ai-hm-sessions">
          <div class="ai-hm-sessions-head">会话列表 ({{ sessions.length }})</div>
          <div class="ai-hm-session-list">
            <div
              v-for="s in sessions"
              :key="s.sessionId"
              class="ai-hm-session-item"
              :class="{ active: selectedSessionId === s.sessionId }"
              @click="selectSession(s.sessionId)"
            >
              <div class="ai-hm-session-id">{{ shortId(s.sessionId) }}</div>
              <div class="ai-hm-session-meta">
                <span class="ai-hm-status-badge" :class="statusClass(s.status)">{{ s.status || $t('AiHistory.Status.InProgress') }}</span>
                <span v-if="s.tokenUsed > 0" class="ai-hm-token">{{ s.tokenUsed }} token</span>
              </div>
              <div class="ai-hm-session-time">{{ fmtTime(s.finishTime || s.createdAt) }}</div>
              <div v-if="s.eventCount > 0" class="ai-hm-event-count">{{ s.eventCount }} 事件</div>
            </div>
            <div v-if="!sessions.length" class="ai-hm-empty">{{ $t('AiHistory.Empty.NoSessions') }}</div>
          </div>
        </div>

        <!-- 右侧详情 -->
        <div class="ai-hm-detail">
          <template v-if="selectedSessionId">
            <!-- 子 tab -->
            <div class="ai-hm-subtabs">
              <button
                class="ai-hm-subtab"
                :class="{ active: subTab === 'conversation' }"
                @click="subTab = 'conversation'"
              >{{ $t('AiHistory.Title.Conversation') }}</button>
              <button
                class="ai-hm-subtab"
                :class="{ active: subTab === 'tools' }"
                @click="subTab = 'tools'"
              >{{ $t('AiHistory.Section.ToolCalls') }}</button>
            </div>

            <!-- 对话历史 tab -->
            <div v-if="subTab === 'conversation'" class="ai-hm-conv-list">
              <div
                v-for="(ev, idx) in conversationEvents"
                :key="idx"
                class="ai-hm-ev"
                :class="`ai-hm-ev--${ev.type || 'info'}`"
              >
                <div class="ai-hm-ev-icon">
                  <span v-if="ev.type === 'thought'" class="ev-icon thought">💬</span>
                  <span v-else-if="ev.type === 'observation'" class="ev-icon obs">📝</span>
                  <span v-else-if="ev.type === 'action'" class="ev-icon action">⚡</span>
                  <span v-else-if="ev.type === 'finish'" class="ev-icon finish">✅</span>
                  <span v-else class="ev-icon info">ℹ️</span>
                </div>
                <div class="ai-hm-ev-body">
                  <div class="ai-hm-ev-type">{{ evTypeLabel(ev.type) }}</div>
                  <div class="ai-hm-ev-content" v-if="ev.content">{{ ev.content }}</div>
                  <div class="ai-hm-ev-tool" v-if="ev.tool">
                    <span class="tool-name">{{ ev.tool }}</span>
                    <pre class="tool-args" v-if="ev.args">{{ ev.args }}</pre>
                  </div>
                </div>
              </div>
              <div v-if="!conversationEvents.length" class="ai-hm-empty">{{ $t('AiHistory.Empty.NoDialogEvents') }}</div>
            </div>

            <!-- 工具调用 tab -->
            <div v-if="subTab === 'tools'" class="ai-hm-tools-list">
              <div
                v-for="(ev, idx) in toolEvents"
                :key="idx"
                class="ai-hm-tool-ev"
              >
                <div class="tool-ev-head">
                  <span class="tool-ev-icon">⚡</span>
                  <span class="tool-ev-name">{{ ev.tool || ev.Type || 'unknown' }}</span>
                  <span class="tool-ev-seq">#{{ ev.seq || ev.Seq || idx + 1 }}</span>
                </div>
                <div class="tool-ev-body">
                  <div class="tool-ev-args-label">{{ $t('AiHistory.Label.Args') }}</div>
                  <pre class="tool-ev-args">{{ formatArgs(ev.args || ev.Args || '') }}</pre>
                  <div class="tool-ev-result-label">{{ $t('AiHistory.Label.Result') }}</div>
                  <pre class="tool-ev-result">{{ truncateResult(ev.content || ev.Content || '') }}</pre>
                </div>
              </div>
              <div v-if="!toolEvents.length" class="ai-hm-empty">{{ $t('AiHistory.Empty.NoToolCalls') }}</div>

              <!-- 终态报告摘要 -->
              <div v-if="sessionResult" class="ai-hm-result-summary">
                <div class="ai-hm-result-head">
                  <span>{{ $t('AiHistory.Label.FinalReport') }}</span>
                  <span class="ai-hm-result-status">{{ sessionResult.status }}</span>
                </div>
                <div v-if="sessionResult.finishTime" class="ai-hm-result-time">完成时间：{{ sessionResult.finishTime }}</div>
                <div v-if="sessionResult.tokenUsage" class="ai-hm-result-token">Token 消耗：{{ sessionResult.tokenUsage }}</div>
                <div v-if="sessionResult.report" class="ai-hm-result-report">{{ sessionResult.report }}</div>
              </div>
            </div>
          </template>
          <div v-else class="ai-hm-empty">{{ $t('AiHistory.Empty.PickSession') }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'


const { t } = useI18n()
interface SessionMeta {
  sessionId: string
  taskIde: string
  status: string
  finishTime: string
  tokenUsed: number
  eventCount: number
  hasResult: boolean
  createdAt: number
}

interface ProgressEvent {
  seq?: number
  Seq?: number
  type?: string
  Type?: string
  content?: string
  Content?: string
  tool?: string
  Tool?: string
  args?: string
  Args?: string
}

interface TaskResult {
  status: string
  finishTime: string
  tokenUsage: number
  report?: string
}

const props = defineProps<{
  taskIde?: string
}>()

defineEmits(['close'])

// 状态
const loading = ref(true)
const sessions = ref<SessionMeta[]>([])
const selectedSessionId = ref<string | null>(null)
const subTab = ref<'conversation' | 'tools'>('conversation')
const events = ref<ProgressEvent[]>([])
const sessionResult = ref<TaskResult | null>(null)

// tcpBus 订阅
let unsubList: (() => void) | null = null
let unsubDetail: (() => void) | null = null

onMounted(() => {
  // 订阅会话列表回包
  unsubList = tcpBus.on('ListAiHistoryResult', (_c1, _c2, _c3, _c4, _src, data) => {
    const body = tcpBus.parseData(data)
    if (!body) return
    const raw = body?.Data ?? body
    sessions.value = Array.isArray(raw) ? raw : []
    loading.value = false
    // 选第一个
    if (sessions.value.length && !selectedSessionId.value) {
      selectSession(sessions.value[0].sessionId)
    }
  })
  // 订阅详情回包
  unsubDetail = tcpBus.on('GetAiHistoryResult', (_c1, _c2, _c3, _c4, _src, data) => {
    const body = tcpBus.parseData(data)
    if (!body) return
    const raw = body?.Data ?? body
    events.value = Array.isArray(raw?.events) ? raw.events : []
    sessionResult.value = raw?.result ? {
      status: raw.result.Status || raw.result.status || '',
      finishTime: raw.result.FinishTime || raw.result.finishTime || '',
      tokenUsage: raw.result.TokenUsage || raw.result.tokenUsage || 0,
      report: raw.result.Report || raw.result.report || ''
    } : null
  })

  // 请求会话列表
  loadSessions()
})

onUnmounted(() => {
  unsubList?.()
  unsubDetail?.()
})

function loadSessions(): void {
  loading.value = true
  const payload: Record<string, any> = { CommandA: 'ListAiHistory', Data: {} }
  if (props.taskIde) {
    payload.Data.TaskIde = props.taskIde
  }
  window.api?.TcpSend('MainGui', 'ListAiHistory', '', '',
    JSON.stringify(payload))?.catch(() => { loading.value = false })
}

function selectSession(sessionId: string): void {
  selectedSessionId.value = sessionId
  events.value = []
  sessionResult.value = null
  window.api?.TcpSend('MainGui', 'GetAiHistory', '', '',
    JSON.stringify({ CommandA: 'GetAiHistory', Data: { TaskIde: props.taskIde || '', SessionId: sessionId } }))?.catch(() => {})
}

// 对话事件（不含 action）
const conversationEvents = computed(() =>
  events.value.filter(ev => {
    const t = (ev.type || ev.Type || '').toLowerCase()
    return t !== 'action' && t !== 'finish'
  })
)

// 工具调用事件
const toolEvents = computed(() =>
  events.value.filter(ev => {
    const t = (ev.type || ev.Type || '').toLowerCase()
    return t === 'action' || !!ev.tool || !!ev.Tool
  })
)

// 工具函数
function shortId(id: string): string {
  if (!id) return '—'
  return id.length > 12 ? id.slice(0, 12) + '…' : id
}

function fmtTime(v: string | number | undefined): string {
  if (!v) return '—'
  if (typeof v === 'number') {
    return new Date(v * 1000).toLocaleString('zh-CN', { hour12: false })
  }
  // 尝试解析 ISO 字符串
  const d = new Date(v)
  if (!isNaN(d.getTime())) return d.toLocaleString('zh-CN', { hour12: false })
  return String(v)
}

function statusClass(s?: string): string {
  const t = (s || '').toLowerCase()
  if (t === 'done' || t === 'completed' || t === 'success') return 'done'
  if (t === 'failed' || t === 'error') return 'failed'
  if (t === 'running' || t === 'active') return 'running'
  return 'pending'
}

function evTypeLabel(kind?: string): string {
  const m: Record<string, string> = {
    thought: t('AiHistory.Event.Thinking'),
    observation: t('AiHistory.Event.Observation'),
    action: '⚡ 工具调用',
    finish: t('AiHistory.Event.TaskDone'),
    info: t('AiHistory.Event.Info'),
    system: t('AiHistory.Event.System'),
    error: t('AiHistory.Event.Error'),
    start: t('AiHistory.Event.Start'),
  }
  return m[(kind || '').toLowerCase()] || (kind || '信息')
}

function formatArgs(args: string): string {
  if (!args) return t('AiHistory.Label.NoArgs')
  try {
    const obj = typeof args === 'string' ? JSON.parse(args) : args
    return JSON.stringify(obj, null, 2)
  } catch {
    return String(args)
  }
}

function truncateResult(content: string): string {
  if (!content) return t('AiHistory.Label.NoResult')
  const s = typeof content === 'string' ? content : JSON.stringify(content)
  return s.length > 600 ? s.slice(0, 600) + t('AiHistory.Label.Truncated') : s
}
</script>

<style scoped>
.ai-hm-overlay {
  position: fixed; inset: 0; background: rgba(0,0,0,0.45); z-index: 9999;
  display: flex; align-items: center; justify-content: center;
}
.ai-hm-modal {
  background: #fff; border-radius: 8px; width: 960px; max-width: 95vw;
  height: 680px; max-height: 85vh; display: flex; flex-direction: column;
  box-shadow: 0 20px 60px rgba(0,0,0,0.2);
}
.ai-hm-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 12px 16px; border-bottom: 1px solid #e2e8f0; background: #f8fafc;
  border-radius: 8px 8px 0 0; flex-shrink: 0;
}
.ai-hm-title {
  display: flex; align-items: center; gap: 8px;
  font-size: 14px; font-weight: 600; color: #1e293b;
}
.ai-hm-task-ide { font-size: 11px; color: #64748b; font-weight: 400; }
.ai-hm-close {
  background: none; border: none; cursor: pointer; color: #64748b; padding: 4px;
  border-radius: 4px; display: flex; align-items: center;
}
.ai-hm-close:hover { background: #f1f5f9; color: #1e293b; }
.ai-hm-loading {
  display: flex; align-items: center; justify-content: center; gap: 10px;
  flex: 1; color: #64748b; font-size: 13px;
}
.spin { animation: spin 1s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }
.ai-hm-body { flex: 1; display: flex; overflow: hidden; min-height: 0; }
/* 左侧会话列表 */
.ai-hm-sessions {
  width: 240px; border-right: 1px solid #e2e8f0; display: flex; flex-direction: column;
  flex-shrink: 0;
}
.ai-hm-sessions-head {
  padding: 8px 12px; font-size: 12px; color: #64748b; font-weight: 600;
  border-bottom: 1px solid #f1f5f9; flex-shrink: 0;
}
.ai-hm-session-list { flex: 1; overflow-y: auto; }
.ai-hm-session-list::-webkit-scrollbar { width: 4px; }
.ai-hm-session-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 2px; }
.ai-hm-session-item {
  padding: 8px 12px; border-bottom: 1px solid #f8fafc; cursor: pointer;
  transition: background 0.15s;
}
.ai-hm-session-item:hover { background: #f8fafc; }
.ai-hm-session-item.active { background: #4a80f01a; border-left: 3px solid #4a80f0; }
.ai-hm-session-id { font-size: 11px; font-family: ui-monospace, monospace; color: #3730a3; }
.ai-hm-session-meta { display: flex; align-items: center; gap: 6px; margin-top: 3px; }
.ai-hm-status-badge { font-size: 10px; padding: 1px 6px; border-radius: 8px; }
.ai-hm-status-badge.done { background: #dcfce7; color: #15803d; }
.ai-hm-status-badge.failed { background: #fee2e2; color: #b91c1c; }
.ai-hm-status-badge.running { background: #dbeafe; color: #1d4ed8; }
.ai-hm-status-badge.pending { background: #f1f5f9; color: #64748b; }
.ai-hm-token { font-size: 10px; color: #64748b; }
.ai-hm-session-time { font-size: 10px; color: #94a3b8; margin-top: 2px; }
.ai-hm-event-count { font-size: 10px; color: #94a3b8; }
.ai-hm-empty { padding: 30px 16px; text-align: center; color: #94a3b8; font-size: 12px; }
/* 右侧详情 */
.ai-hm-detail { flex: 1; display: flex; flex-direction: column; overflow: hidden; }
.ai-hm-subtabs {
  display: flex; border-bottom: 1px solid #e2e8f0; padding: 0 12px; flex-shrink: 0;
}
.ai-hm-subtab {
  padding: 8px 14px; background: none; border: none; border-bottom: 2px solid transparent;
  cursor: pointer; font-size: 12px; color: #64748b; transition: all 0.15s;
}
.ai-hm-subtab:hover { color: #1e293b; }
.ai-hm-subtab.active { color: #4a80f0; border-bottom-color: #4a80f0; font-weight: 600; }
/* 对话列表 */
.ai-hm-conv-list { flex: 1; overflow-y: auto; padding: 12px; display: flex; flex-direction: column; gap: 8px; }
.ai-hm-conv-list::-webkit-scrollbar { width: 4px; }
.ai-hm-conv-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 2px; }
.ai-hm-ev {
  display: flex; gap: 10px; padding: 8px 10px; border-radius: 6px;
  background: #f8fafc; border: 1px solid #e2e8f0;
}
.ai-hm-ev--thought { background: #eff6ff; border-color: #bfdbfe; }
.ai-hm-ev--observation { background: #f0fdf4; border-color: #bbf7d0; }
.ai-hm-ev--action { background: #fefce8; border-color: #fef08a; }
.ai-hm-ev--finish { background: #f0fdf4; border-color: #86efac; }
.ai-hm-ev-icon { font-size: 14px; flex-shrink: 0; margin-top: 1px; }
.ai-hm-ev-body { flex: 1; min-width: 0; }
.ai-hm-ev-type { font-size: 10px; color: #64748b; margin-bottom: 4px; }
.ai-hm-ev-content { font-size: 12px; color: #1e293b; line-height: 1.6; white-space: pre-wrap; word-break: break-word; }
.ai-hm-ev-tool { margin-top: 6px; }
.tool-name { font-size: 11px; font-weight: 600; color: #7c3aed; font-family: ui-monospace, monospace; }
.tool-args { font-size: 11px; background: #f1f5f9; padding: 4px 8px; border-radius: 3px; margin-top: 3px; color: #475569; overflow-x: auto; white-space: pre; }
/* 工具调用列表 */
.ai-hm-tools-list { flex: 1; overflow-y: auto; padding: 12px; display: flex; flex-direction: column; gap: 8px; }
.ai-hm-tools-list::-webkit-scrollbar { width: 4px; }
.ai-hm-tools-list::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 2px; }
.ai-hm-tool-ev {
  border: 1px solid #e2e8f0; border-radius: 6px; overflow: hidden;
}
.tool-ev-head {
  display: flex; align-items: center; gap: 8px; padding: 6px 10px;
  background: #f8fafc; border-bottom: 1px solid #e2e8f0;
}
.tool-ev-icon { font-size: 12px; }
.tool-ev-name { font-size: 12px; font-weight: 600; color: #7c3aed; font-family: ui-monospace, monospace; }
.tool-ev-seq { font-size: 10px; color: #94a3b8; margin-left: auto; }
.tool-ev-body { padding: 6px 10px; }
.tool-ev-args-label, .tool-ev-result-label { font-size: 10px; color: #64748b; margin-bottom: 2px; }
.tool-ev-args, .tool-ev-result {
  font-size: 11px; color: #1e293b; white-space: pre-wrap; word-break: break-all;
  background: #f8fafc; padding: 4px 6px; border-radius: 3px; overflow-x: auto;
  max-height: 120px; overflow-y: auto;
}
.tool-ev-args { margin-bottom: 6px; }
.tool-ev-result-label { margin-top: 4px; }
.ai-hm-result-summary {
  margin-top: 8px; border: 1px solid #86efac; border-radius: 6px;
  background: #f0fdf4; padding: 8px 12px;
}
.ai-hm-result-head { display: flex; align-items: center; justify-content: space-between; font-size: 12px; font-weight: 600; color: #15803d; }
.ai-hm-result-status { font-size: 10px; background: #dcfce7; color: #15803d; padding: 1px 6px; border-radius: 8px; }
.ai-hm-result-time, .ai-hm-result-token { font-size: 11px; color: #64748b; margin-top: 4px; }
.ai-hm-result-report { font-size: 11px; color: #1e293b; margin-top: 6px; white-space: pre-wrap; }
</style>
