<!--
  ConfirmDialog.vue —— 自绘确认弹窗（2026-09-28）：
  宿主插件 iframe 的 sandbox="allow-same-origin allow-scripts allow-downloads" **没有
  allow-modals**，Chromium 会把 window.confirm()/alert() 静默拦截（confirm 直接返回
  false、无任何 UI）——此前「保存 Hosts/DNS」点击后毫无反应正是这个原因。
  本组件不依赖宿主权限：Promise 语义由父组件的 askConfirm() 包装（resolve(true/false)）。
  样式沿用宿主 --tss-* 语义变量（主题跟随）。
-->
<template>
  <div v-if="open" class="ahm-cd-mask" @click.self="$emit('cancel')">
    <div class="ahm-cd-box" role="dialog" aria-modal="true">
      <div class="ahm-cd-title">{{ title }}</div>
      <div class="ahm-cd-msg">{{ message }}</div>
      <div class="ahm-cd-actions">
        <button class="ahm-btn" @click="$emit('cancel')">{{ cancelText }}</button>
        <button class="ahm-btn ahm-btn-primary" @click="$emit('confirm')">{{ confirmText }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  open: boolean
  title: string
  message: string
  confirmText: string
  cancelText: string
}>()

defineEmits<{
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()
</script>

<style scoped>
.ahm-cd-mask { position: fixed; inset: 0; background: rgba(15, 23, 42, .45); z-index: 9999; display: flex; align-items: center; justify-content: center; padding: 20px; }
.ahm-cd-box { width: 100%; max-width: 420px; background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #e3e8ef); border-radius: 12px; box-shadow: 0 12px 40px rgba(15, 23, 42, .25); padding: 16px 18px 14px; box-sizing: border-box; }
.ahm-cd-title { font-size: 14.5px; font-weight: 700; color: var(--tss-fg, #0f172a); margin-bottom: 8px; }
.ahm-cd-msg { font-size: 12.5px; line-height: 1.8; color: var(--tss-fg, #334155); white-space: pre-wrap; word-break: break-word; max-height: 40vh; overflow-y: auto; }
.ahm-cd-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }

.ahm-btn { height: 32px; padding: 4px 14px; font-size: 13px; border-radius: 7px; cursor: pointer; border: 1px solid var(--tss-border, #d7dee8); background: var(--tss-panel, #fff); color: var(--tss-fg, #334155); transition: all .12s; }
.ahm-btn:hover { border-color: var(--tss-primary, #0d9488); color: var(--tss-primary, #0d9488); }
.ahm-btn-primary { background: var(--tss-primary, #0d9488); border-color: var(--tss-primary, #0d9488); color: #fff; }
.ahm-btn-primary:hover { background: #0f766e; border-color: #0f766e; color: #fff; }
</style>
