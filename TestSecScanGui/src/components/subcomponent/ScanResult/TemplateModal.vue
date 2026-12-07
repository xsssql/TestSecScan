<!--文件名:TemplateModal.vue-->
<template>
  <div class="modal-overlay" @click.self="$emit('close')">
    <div class="modal-content">
      <div class="modal-header">
        <h3>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/></svg>
          {{ template.name }}
        </h3>
        <button class="close-btn" @click="$emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        </button>
      </div>
      <div class="modal-body">
        <div class="meta-grid">
          <div class="meta-item"><span class="meta-label">{{ $t('common.type') }}</span><span class="meta-value">{{ template.type }}</span></div>
          <div class="meta-item"><span class="meta-label">{{ $t('common.level') }}</span><span class="rank-badge" :class="'rank-' + template.rank">{{ getRankLabel(template.rank) }}</span></div>
          <div class="meta-item"><span class="meta-label">{{ $t('common.status') }}</span><span class="status-text">{{ template.enabled ? $t('common.enabledState') : $t('common.disabledState') }}</span></div>
          <div class="meta-item"><span class="meta-label">{{ $t('VulnWasm.Field.Cve') }}</span><span class="meta-value">{{ template.cve || 'N/A' }}</span></div>
        </div>
        <div class="section">
          <h4>{{ $t('common.vulnDesc') }}</h4>
          <div class="text-box">{{ template.description }}</div>
        </div>
        <div class="section">
          <h4>{{ $t('common.fixAdvice') }}</h4>
          <div class="text-box">{{ template.fix }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
defineProps<{
  template: any
  getRankClass: (rank: any) => string
  getRankLabel: (rank: any) => string
}>()
defineEmits(['close'])
</script>

<style scoped>
.modal-overlay { position: fixed; inset: 0; background: rgba(0,0,0,0.4); display: flex; align-items: center; justify-content: center; z-index: 1000; }
.modal-content { background: #fff; border-radius: 10px; width: 90%; max-width: 600px; max-height: 75vh; display: flex; flex-direction: column; box-shadow: 0 12px 40px rgba(0,0,0,0.2); }
.modal-header { display: flex; align-items: center; justify-content: space-between; padding: 14px 18px; border-bottom: 1px solid #f1f5f9; }
.modal-header h3 { display: flex; align-items: center; gap: 8px; font-size: 14px; color: #1e293b; }
.close-btn { padding: 4px; border: none; background: none; cursor: pointer; color: #94a3b8; border-radius: 4px; transition: all 0.15s; }
.close-btn:hover { background: #f1f5f9; color: #475569; }
.modal-body { flex: 1; overflow-y: auto; padding: 18px; }
.meta-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px; padding: 12px; background: #f8fafc; border-radius: 6px; margin-bottom: 16px; }
.meta-item { display: flex; align-items: center; gap: 8px; font-size: 12px; }
.meta-label { color: #94a3b8; font-weight: 500; }
.meta-value { color: #334155; font-weight: 600; }
.status-text { color: #334155; font-weight: 600; }
.rank-badge { padding: 2px 8px; border-radius: 4px; font-size: 10px; font-weight: 700; color: #fff; }
.rank-badge.rank-3 { background: #ef4444; }
.rank-badge.rank-2 { background: #f97316; }
.rank-badge.rank-1 { background: #eab308; color: #1e293b; }
.section { margin-bottom: 14px; }
.section h4 { font-size: 12px; font-weight: 600; color: #64748b; margin-bottom: 6px; }
.text-box { padding: 12px; background: #f8fafc; border: 1px solid #f1f5f9; border-radius: 6px; font-size: 12px; line-height: 1.7; color: #334155; white-space: pre-wrap; min-height: 80px; }
</style>