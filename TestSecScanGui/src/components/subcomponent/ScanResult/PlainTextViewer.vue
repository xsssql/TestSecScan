<!--文件名:PlainTextViewer.vue-->
<template>
  <div class="plain-text-viewer">
    <div v-if="selectedVulnerability && selectedUrlData" class="plain-text-content">
      <!-- 顶部证据区（命中内容高亮 → 判定规则）：与「问题描述」页同一组件、同一顺序，
           保证两个页签看到的"凭什么判定"完全一致（见 VulnEvidencePanel.vue 头部说明）。 -->
      <VulnEvidencePanel :selected-vulnerability="selectedVulnerability" :selected-url-data="selectedUrlData" />
      <!-- 整份报告文本（漏洞信息） -->
      <div class="plain-section">
        <div class="plain-section-title">{{ $t('VulnDetail.Plain.VulnInfo') }}</div>
        <pre class="plain-code">{{ plainTextInfo }}</pre>
      </div>
    </div>
    <div v-else class="empty-state">
      <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="#94a3b8" stroke-width="1.2"><rect x="2" y="2" width="20" height="20" rx="2"/><line x1="8" y1="12" x2="16" y2="12"/></svg>
      <p>{{ $t('common.noDataYet') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import VulnEvidencePanel from './VulnEvidencePanel.vue'

const { t } = useI18n()
const props = defineProps<{
  selectedVulnerability: any
  selectedUrlData: any
}>()

// 整份报告取**一个键 + 具名插值**：不要写成 `${标签}: ${值}` 的拼接 —— 那种"内联文案 + 半截"
// 台账与 i18n:check 都发现不了，英文模式下会露出中文标签（见 CLAUDE.md 3.169/3.170）。
const plainTextInfo = computed(() => {
  if (!props.selectedVulnerability) return ''
  const v = props.selectedVulnerability
  const d = props.selectedUrlData
  return t('common.plainVulnReport', {
    name: v.name,
    cve: d.cveId || 'N/A',
    cvss: d.cvssScore || 'N/A',
    product: d.affectedProduct || t('common.noneYet'),
    issue: d.issueDescription || t('common.noneYet'),
    fix: d.fixRecommendation || t('common.noneYet'),
  })
})
</script>

<style scoped>
.plain-text-viewer {
  flex: 1;
  overflow-y: auto;
  padding: 14px;
}
.plain-section { margin-bottom: 16px; }
.plain-section-title {
  font-size: 12px; font-weight: 600; color: #475569;
  padding: 8px 12px; background: #f8fafc; border: 1px solid #f1f5f9;
  border-radius: 6px 6px 0 0; border-bottom: none;
}
.plain-code {
  padding: 12px; background: #1e293b; border: 1px solid #334155;
  border-radius: 0 0 6px 6px; color: #e2e8f0;
  font-family: 'JetBrains Mono', monospace; font-size: 12px;
  line-height: 1.7; white-space: pre-wrap; word-break: break-all; margin: 0;
}
.empty-state { display: flex; flex-direction: column; align-items: center; justify-content: center; height: 100%; color: #94a3b8; }
.empty-state p { margin-top: 10px; font-size: 13px; }
</style>
