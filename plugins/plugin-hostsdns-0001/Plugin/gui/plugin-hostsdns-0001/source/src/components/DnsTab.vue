<!--
  DnsTab.vue —— DNS 页签（2026-09-28 新增，按网卡 DNS）
    · 多网卡各占一张卡片：网卡名 + 该网卡当前 DNS（每行一个，可独立编辑）；
      留空保存 = 该网卡还原为自动获取（DHCP）；
    · __global__ 保留名渲染为本地化"系统全局"条目（Linux/macOS 全局兜底）；
    · 后端未返回网卡明细（老版本）时退化为全局统一设置并提示；
    · 保存只下发 DNS（Hosts 页签独立保存，互不覆盖）。
-->
<template>
  <div class="ahm-dns-scroll">
    <div v-if="globalMode" class="ahm-dns-notice">{{ t.dnsGlobalNotice }}</div>

    <template v-if="!globalMode">
      <div class="ahd-card ahm-dns-card" v-for="(a, i) in adapters" :key="a.Name + '-' + i">
        <div class="ahd-card-head">
          <span class="ahd-adapter-icon">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="7" width="20" height="10" rx="2"/><circle cx="6.5" cy="12" r="1"/><circle cx="10.5" cy="12" r="1"/></svg>
          </span>
          <span class="ahd-card-title">{{ adapterName(a.Name) }}</span>
          <span v-if="a.Index" class="ahm-hint">#{{ a.Index }}</span>
          <span class="ahm-spacer"></span>
          <TipBubble :content="t.dnsAdapterTip" />
        </div>
        <div class="ahd-card-body">
          <textarea class="ahm-textarea" rows="3" :value="a.DnsText" :placeholder="t.dnsPh" spellcheck="false"
                    @input="a.DnsText = ($event.target as HTMLTextAreaElement).value"></textarea>
          <div v-if="!a.DnsText.trim()" class="ahm-hint ahm-auto-hint">{{ t.dnsAdapterAuto }}</div>
        </div>
      </div>
    </template>

    <template v-else>
      <div class="ahd-card ahm-dns-card">
        <div class="ahd-card-head">
          <span class="ahd-card-title">{{ t.dnsTabTitle }}</span>
          <TipBubble :content="t.dnsTip" />
        </div>
        <div class="ahd-card-body">
          <textarea class="ahm-textarea" rows="4" :value="globalText" :placeholder="t.dnsPh" spellcheck="false"
                    @input="$emit('update:globalText', ($event.target as HTMLTextAreaElement).value)"></textarea>
        </div>
      </div>
    </template>

    <div class="ahm-actions">
      <button class="ahm-btn ahm-btn-primary" :disabled="saving" @click="$emit('save')">
        {{ saving ? t.savingDns : t.saveDnsBtn }}
      </button>
      <span v-if="loadedAt" class="ahm-hint">{{ fmt(t.currentHint, { time: loadedAt }) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { fmt, i18n } from '../i18n'
import type { AdapterEdit } from '../types'
import TipBubble from './TipBubble.vue'

const t = i18n.value

defineProps<{
  adapters: AdapterEdit[]
  globalMode: boolean
  globalText: string
  loadedAt: string
  saving: boolean
}>()

defineEmits<{
  (e: 'update:globalText', value: string): void
  (e: 'save'): void
}>()

function adapterName(name: string): string {
  return name === '__global__' ? t.dnsAdapterGlobal : name
}
</script>

<style scoped>
.ahm-dns-scroll { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 10px; padding-bottom: 2px; }
.ahm-dns-card { flex: 0 0 auto; }
.ahd-adapter-icon { display: inline-flex; align-items: center; justify-content: center; width: 22px; height: 22px; border-radius: 6px; background: rgba(13, 148, 136, .1); color: var(--tss-primary, #0d9488); flex: 0 0 auto; }
.ahm-spacer { flex: 1 1 auto; }
.ahm-auto-hint { margin-top: 4px; }
.ahm-dns-notice { padding: 8px 12px; font-size: 12px; line-height: 1.7; color: #92400e; border: 1px solid rgba(217, 119, 6, .35); border-radius: 8px; background: rgba(245, 158, 11, .08); }
.ahm-actions { flex: 0 0 auto; display: flex; align-items: center; gap: 10px; padding: 2px 2px 4px; }
html[data-tss-mode="dark"] .ahm-dns-notice { color: #fbbf24; }
</style>
