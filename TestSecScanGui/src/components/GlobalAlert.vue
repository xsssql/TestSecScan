<!-- src/components/GlobalAlert.vue -->
<template>
  <teleport to="body">
    <transition-group name="alert-slide" tag="div" class="alert-container">
      <div
          v-for="item in alerts"
          :key="item.id"
          class="alert-item"
          :class="`alert-${item.type}`"
      >
        <!-- 左侧图标 -->
        <div class="alert-icon">
          <svg v-if="item.type === 'success'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
          <svg v-else-if="item.type === 'error'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          <svg v-else-if="item.type === 'warning'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
        </div>

        <!-- 文字内容 -->
        <div class="alert-body">
          <div class="alert-title">{{ item.title }}</div>
          <div v-if="item.message" class="alert-message">{{ item.message }}</div>
        </div>

        <!-- 关闭按钮 -->
        <button class="alert-close" @click="remove(item.id)">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        </button>

        <!-- 进度条 -->
        <div v-if="!item.sticky" class="alert-progress" :style="{ animationDuration: item.duration + 'ms' }"/>
      </div>
    </transition-group>

    <transition name="fade">
      <div v-if="confirmDialog" class="confirm-overlay" @click.self="handleConfirmAction(false)">
        <div class="confirm-box shadow-lg">
          <div class="confirm-header">
            <div class="confirm-icon" :class="`icon-${confirmDialog.type}`">
              <svg v-if="confirmDialog.type === 'success'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
              <svg v-else-if="confirmDialog.type === 'error'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
              <svg v-else-if="confirmDialog.type === 'warning'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
              <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
              </div>
            <div class="confirm-title">{{ confirmDialog.title }}</div>
          </div>
          <div class="confirm-content">{{ confirmDialog.message }}</div>
          <div class="confirm-actions">
            <button class="btn-cancel" @click="handleConfirmAction(false)">{{ confirmDialog.cancelText }}</button>
            <button class="btn-confirm" :class="`btn-${confirmDialog.type}`" @click="handleConfirmAction(true)">
              {{ confirmDialog.confirmText }}
            </button>
          </div>
        </div>
      </div>
    </transition>
  </teleport>
</template>
<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { eventBus }  from '@/components/js/utils/eventBus';

interface AlertItem {
  id: number
  type: string
  title: string
  message: string
  duration: number
  sticky?: boolean   // 新增：是否永久存在
}

interface ConfirmPayload {
  type?: 'success' | 'error' | 'warning' | 'info'
  title?: string
  message?: string
  confirmText?: string
  cancelText?: string
  resolve: (result: boolean) => void
}

const alerts = ref<AlertItem[]>([])
let idCounter: number = 0
// Confirm 相关逻辑
const confirmDialog = ref<ConfirmPayload | null>(null)

function add({type = 'info', title = '', message = '', duration = 3000}: Partial<AlertItem>) {
  const id = ++idCounter
  const sticky = duration === 0 || duration === Infinity

  alerts.value.push({id, type, title, message, duration, sticky})

  if (!sticky) {
    setTimeout(() => remove(id), duration)
  }
}


function clearAll() {
  alerts.value = []
}

function remove(id: number) {
  const idx = alerts.value.findIndex(a => a.id === id)
  if (idx !== -1) alerts.value.splice(idx, 1)
}

function showConfirm(payload: ConfirmPayload) {
  confirmDialog.value = {
    type: 'info',
    confirmText: 'ok',
    cancelText: 'close',
    ...payload
  }
}

function handleConfirmAction(result: boolean) {
  if (confirmDialog.value) {
    confirmDialog.value.resolve(result) // 返回结果给 Promise
    confirmDialog.value = null
  }
}


//  监听全局事件
onMounted(() => {
  eventBus.on('globalAlert', add)
  eventBus.on('globalConfirm', showConfirm) // 监听确认框事件
  eventBus.on('clearGlobalAlert', clearAll)// 监听确认框事件
})
onUnmounted(() => {
  eventBus.off('globalAlert', add)
  eventBus.off('globalConfirm', showConfirm)
  eventBus.off('clearGlobalAlert', clearAll)
})
</script>

<style scoped>
.alert-container {
  position: fixed;
  top: 20px;
  left: 50%;
  transform: translateX(-50%);  /* ← 水平居中 */
  right: unset;                 /* ← 取消右侧对齐 */
  z-index: 9999;
  display: flex;
  flex-direction: column;
  gap: 10px;
  pointer-events: none;
}

.alert-item {
  pointer-events: all;
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 300px;
  max-width: 420px;
  padding: 14px 16px 18px;
  border-radius: 10px;
  box-shadow: 0 8px 24px rgba(0,0,0,0.12), 0 2px 6px rgba(0,0,0,0.08);
  position: relative;
  overflow: hidden;
  backdrop-filter: blur(8px);
  border: 1px solid transparent;
}

/* 四种类型颜色 */
.alert-success { background: #f0fdf4; border-color: #bbf7d0; color: #15803d; }
.alert-error   { background: #fef2f2; border-color: #fecaca; color: #b91c1c; }
.alert-warning { background: #fffbeb; border-color: #fde68a; color: #b45309; }
.alert-info    { background: #eff6ff; border-color: #bfdbfe; color: #1d4ed8; }

.alert-icon {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  margin-top: 1px;
}
.alert-icon svg { width: 100%; height: 100%; }

.alert-body { flex: 1; min-width: 0; }

.alert-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
}

.alert-message {
  font-size: 12px;
  margin-top: 3px;
  opacity: 0.75;
  line-height: 1.5;
  white-space: pre-wrap;      /* 保留换行符并允许自动换行 */
  word-break: break-all;      /* 防止超长连续字符（如Hex）撑破布局 */
}

.alert-close {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  background: none;
  border: none;
  cursor: pointer;
  padding: 0;
  opacity: 0.5;
  color: inherit;
  transition: opacity 0.15s;
}
.alert-close:hover { opacity: 1; }
.alert-close svg { width: 100%; height: 100%; }

/* 底部进度条 */
.alert-progress {
  position: absolute;
  bottom: 0;
  left: 0;
  height: 3px;
  width: 100%;
  animation: progress-shrink linear forwards;
  border-radius: 0 0 10px 10px;
}
.alert-success .alert-progress { background: #22c55e; }
.alert-error   .alert-progress { background: #ef4444; }
.alert-warning .alert-progress { background: #f59e0b; }
.alert-info    .alert-progress { background: #3b82f6; }

@keyframes progress-shrink {
  from { transform: scaleX(1); transform-origin: left; }
  to   { transform: scaleX(0); transform-origin: left; }
}

/* 进入/离开动画 */
.alert-slide-enter-active { transition: all 0.3s cubic-bezier(0.34, 1.56, 0.64, 1); }
.alert-slide-leave-active { transition: all 0.2s ease-in; }
.alert-slide-enter-from  { opacity: 0; transform: translateX(60px); }
.alert-slide-leave-to    { opacity: 0; transform: translateX(60px); }

/* Confirm 样式 */
.confirm-overlay {
  position: fixed;
  top: 0; left: 0; width: 100vw; height: 100vh;
  background: rgba(0, 0, 0, 0.4);
  backdrop-filter: blur(4px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 10000;
}

.confirm-box {
  background: white;
  width: 360px;
  border-radius: 12px;
  padding: 24px;
  animation: pop-in 0.2s cubic-bezier(0.175, 0.885, 0.32, 1.275);
}

.confirm-header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}

.confirm-icon { width: 24px; height: 24px; }
.icon-warning { color: #f59e0b; }
.icon-error { color: #ef4444; }
.icon-success { background: #f0fdf4; border-color: #bbf7d0; color: #15803d; }
.icon-info {  background: #eff6ff; border-color: #bfdbfe; color: #1d4ed8; }




.confirm-title { font-size: 16px; font-weight: 600; color: #1f2937; }
/* white-space: pre-line（2026-09-16）：让确认框支持多行文案（\n 换行）。
   单个提示塞进一行会很长难读——例如「一键AI构建POC」的二次确认要同时说明条数、
   上限截断与 LLM 调用成本。既有单行文案不受影响（无 \n 时与默认行为一致）。
   消息以 {{ }} 纯文本插值渲染，故文案里**不要写 markdown 标记**（会原样显示）。 */
.confirm-content { font-size: 14px; color: #6b7280; line-height: 1.6; margin-bottom: 24px; padding-left: 36px; white-space: pre-line;}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

.confirm-actions button {
  padding: 8px 18px;
  border-radius: 6px;
  font-size: 14px;
  cursor: pointer;
  border: none;
  transition: all 0.2s;
}

.btn-cancel { background: #f3f4f6; color: #4b5563; }
.btn-cancel:hover { background: #e5e7eb; }

.btn-confirm { color: white; }
.btn-warning { background: #f59e0b; }
.btn-warning:hover { background: #d97706; }
.btn-error { background: #ef4444; }
.btn-error:hover { background: #dc2626; }

.btn-success { background: #15803d; }
.btn-success:hover { background: #47c172; }
.btn-info { background: #1d4ed8; }
.btn-info:hover { background: #4795FAFF; }



@keyframes pop-in {
  from { opacity: 0; transform: scale(0.9); }
  to { opacity: 1; transform: scale(1); }
}

.fade-enter-active, .fade-leave-active { transition: opacity 0.2s; }
.fade-enter-from, .fade-leave-to { opacity: 0; }
</style>