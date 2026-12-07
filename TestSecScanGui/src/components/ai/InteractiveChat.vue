<!--
  InteractiveChat.vue 交互式聊天组件（2026-09-04 新增）

  职责：允许用户在工作流执行过程中发送提示引导 AI，并查看 AI 的实时输出
  设计：
    - 消息列表展示用户和 AI 的对话记录
    - 输入区域支持文本输入和发送
    - 轮询未读 AI 消息实现实时更新
    - 基于 sessionId 隔离不同任务的会话
-->

<template>
  <div class="interactive-chat">
    <!-- 消息列表 -->
    <div class="chat-messages" ref="messagesContainer">
      <div v-if="messages.length === 0" class="empty-hint">
        <el-empty :description="$t('ai.chat.emptyHistory')" />
      </div>
      <div
        v-for="(msg, index) in messages"
        :key="index"
        :class="['message-item', msg.role]"
      >
        <div class="message-avatar">
          <el-icon v-if="msg.role === 'user'"><User /></el-icon>
          <el-icon v-else><ChatDotRound /></el-icon>
        </div>
        <div class="message-content">
          <div class="message-header">
            <span class="message-role">{{ msg.role === 'user' ? $t('ai.chat.user') : $t('ai.chat.ai') }}</span>
            <span class="message-time">{{ formatTime(msg.timestamp) }}</span>
          </div>
          <div class="message-text">{{ msg.message }}</div>
        </div>
      </div>
    </div>

    <!-- 输入区 -->
    <div class="chat-input-area">
      <el-input
        v-model="inputText"
        type="textarea"
        :rows="2"
        :placeholder="$t('ai.chat.placeholder')"
        :disabled="!sessionId"
        @keydown.enter.ctrl="handleSend"
      />
      <div class="input-actions">
        <span class="shortcut-hint">{{ $t('ai.chat.shortcutHint') }}</span>
        <el-button
          type="primary"
          :disabled="!inputText.trim() || !sessionId"
          :loading="sending"
          @click="handleSend"
        >
          <el-icon><Promotion /></el-icon>
          {{ $t('ai.chat.send') }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { User, ChatDotRound, Promotion } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { sendUserHint, getUnreadAiMessages, getConversationHistory, type ConversationMessage } from '@/api/ai'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  sessionId?: string
}>()

const { t } = useI18n()
const messages = ref<ConversationMessage[]>([])
const inputText = ref('')
const sending = ref(false)
const messagesContainer = ref<HTMLElement>()

// 上下文长度治理（2026-09-04 新增）：最多保留最近 200 条消息，防止 UI 卡死
const MAX_MESSAGES = 200

// 轮询未读消息
let pollTimer: ReturnType<typeof setInterval> | null = null

function startPolling() {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = setInterval(async () => {
    if (!props.sessionId) return
    try {
      const unread = await getUnreadAiMessages(props.sessionId)
      if (unread.length > 0) {
        messages.value.push(...unread)
        trimMessages()
        scrollToBottom()
      }
    } catch {
      // ignore
    }
  }, 3000) // 每 3 秒轮询
}

function stopPolling() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

// 加载历史
async function loadHistory() {
  if (!props.sessionId) return
  try {
    const history = await getConversationHistory(props.sessionId)
    messages.value = history
    trimMessages()
    nextTick(() => scrollToBottom())
  } catch {
    // ignore
  }
}

// 上下文长度治理（2026-09-04 新增）：超过 MAX_MESSAGES 时截断最旧的一半消息
function trimMessages() {
  if (messages.value.length > MAX_MESSAGES) {
    const trimCount = messages.value.length - MAX_MESSAGES
    messages.value.splice(0, trimCount)
  }
}

// 发送消息
async function handleSend() {
  const text = inputText.value.trim()
  if (!text || !props.sessionId || sending.value) return

  sending.value = true
  try {
    // 先本地显示用户消息
    messages.value.push({
      sessionId: props.sessionId,
      role: 'user',
      message: text,
      timestamp: Date.now(),
    })
    trimMessages()
    inputText.value = ''
    scrollToBottom()

    // 发送到后端
    await sendUserHint(props.sessionId, text)
  } catch (err) {
    ElMessage.error(t('ai.chat.sendFailed'))
  } finally {
    sending.value = false
  }
}

// 滚动到底部
function scrollToBottom() {
  if (messagesContainer.value) {
    messagesContainer.value.scrollTop = messagesContainer.value.scrollHeight
  }
}

// 时间格式化
function formatTime(timestamp: number): string {
  const date = new Date(timestamp * 1000)
  return date.toLocaleTimeString()
}

// 监听 sessionId 变化
watch(() => props.sessionId, (newId) => {
  if (newId) {
    loadHistory()
    startPolling()
  } else {
    messages.value = []
    stopPolling()
  }
}, { immediate: true })

onMounted(() => {
  if (props.sessionId) {
    loadHistory()
    startPolling()
  }
})

onUnmounted(() => {
  stopPolling()
})
</script>

<style scoped>
.interactive-chat {
  display: flex;
  flex-direction: column;
  height: 100%;
  padding: 16px;
  gap: 12px;
}

.chat-messages {
  flex: 1;
  overflow-y: auto;
  padding: 8px;
  background: var(--el-fill-color-light);
  border-radius: 8px;
}

.message-item {
  display: flex;
  gap: 10px;
  margin-bottom: 12px;
}

.message-item.user {
  flex-direction: row-reverse;
}

.message-avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--el-color-primary-light-5);
  flex-shrink: 0;
}

.message-item.ai .message-avatar {
  background: var(--el-color-success-light-5);
}

.message-content {
  max-width: 70%;
}

.message-header {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 4px;
  font-size: 12px;
}

.message-role {
  font-weight: 600;
  color: var(--el-text-color-regular);
}

.message-time {
  color: var(--el-text-color-placeholder);
}

.message-text {
  padding: 10px 14px;
  border-radius: 12px;
  line-height: 1.5;
  word-break: break-word;
}

.message-item.user .message-text {
  background: var(--el-color-primary);
  color: white;
  border-bottom-right-radius: 4px;
}

.message-item.ai .message-text {
  background: white;
  border: 1px solid var(--el-border-color);
  border-bottom-left-radius: 4px;
}

.empty-hint {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.chat-input-area {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.input-actions {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.shortcut-hint {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}
</style>
