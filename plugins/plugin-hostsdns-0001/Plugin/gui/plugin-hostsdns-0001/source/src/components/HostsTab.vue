<!--
  HostsTab.vue —— Hosts 页签（2026-09-28 重构）
    · 编辑区铺满窗口剩余高度/宽度（flex 撑满 + 内部滚动，不随内容增高）；
    · 保存只下发 hosts（DNS 页签独立保存，互不覆盖）；
    · 目标选择/自动读取/消息在 App 层全局共享。
-->
<template>
  <section class="ahd-card ahm-hosts-card">
    <div class="ahd-card-head">
      <span class="ahd-card-title">{{ t.hostsLabel }}</span>
      <TipBubble :content="t.hostsTip" />
      <span class="ahm-hint" v-if="loadedAt">{{ fmt(t.currentHint, { time: loadedAt }) }}</span>
    </div>
    <div class="ahm-hosts-wrap">
      <textarea class="ahm-textarea ahm-hosts" :value="hostsText"
                :placeholder="t.hostsPh" spellcheck="false"
                @input="$emit('update:hostsText', ($event.target as HTMLTextAreaElement).value)"></textarea>
    </div>
    <div class="ahm-actions">
      <button class="ahm-btn ahm-btn-primary" :disabled="saving" @click="$emit('save')">
        {{ saving ? t.saving : t.saveBtn }}
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { fmt, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const t = i18n.value

defineProps<{
  hostsText: string
  loadedAt: string
  saving: boolean
}>()

defineEmits<{
  (e: 'update:hostsText', value: string): void
  (e: 'save'): void
}>()
</script>

<style scoped>
.ahm-hosts-card { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.ahm-hosts-wrap { flex: 1 1 auto; min-height: 0; padding: 10px 12px 6px; display: flex; }
/* 铺满：宽度 100% + flex 撑满剩余高度；编辑区内部滚动 */
.ahm-hosts { flex: 1 1 auto; min-height: 120px; resize: none; }
.ahm-actions { display: flex; align-items: center; gap: 10px; padding: 6px 12px 10px; flex: 0 0 auto; }
</style>
