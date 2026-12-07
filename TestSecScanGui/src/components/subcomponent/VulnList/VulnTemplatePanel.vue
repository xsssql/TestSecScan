<template>
  <section class="vuln-list-panel-fill">
    <div class="vuln-list-search-filter-section">
      <div class="vuln-list-search-box">
        <input v-model="localSearch" type="text" class="vuln-list-search-input" :placeholder="$t('VulnTpl.Ph.Search')" @keyup.enter="onSearch"  >
        <button @click="onSearch" class="vuln-list-btn vuln-list-btn-primary">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          {{ $t('common.search') }}
        </button>

        <div class="view-switcher-group">
          <button class="view-switch-btn" :class="{ 'view-switch-active': currentView === 'card' }" @click="currentView = 'card'" :title="$t('common.cardView')">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/></svg>
          </button>
          <button class="view-switch-btn" :class="{ 'view-switch-active': currentView === 'list' }" @click="currentView = 'list'" :title="$t('common.tableView')">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><circle cx="3" cy="6" r="1"/><circle cx="3" cy="12" r="1"/><circle cx="3" cy="18" r="1"/></svg>
          </button>
        </div>
      </div>
    </div>

    <div v-if="currentView === 'card'" class="vuln-tpl-card-scroller">
      <div class="vuln-tpl-card-grid">
        <div
            v-for="template in filteredTemplates"
            :key="template.TemplateIde"
            class="vuln-tpl-card-item"
            :class="['card-border-' + (template.Level || 'medium'), { 'card-item-editing': template.Editing }]"
        >
<!--          <div class="card-status-badge-container">
            <span v-if="template.Editing" class="status-pill pill-editing">编辑中</span>
            <span v-else-if="props.activeViewingIde === template.TemplateIde" class="status-pill pill-viewing">查看中</span>
          </div>-->
          <div class="card-item-header">
            <div class="card-bg-watermark" v-html="getRandomSvgIcon(template.TemplateIde)"></div>
            <div v-if="template.Editing || props.activeViewingIde === template.TemplateIde" class="card-status-mask">
              <span v-if="template.Editing" class="status-pill pill-editing">{{ $t('VulnTpl.Status.Editing') }}</span>
              <span v-else-if="props.activeViewingIde === template.TemplateIde" class="status-pill pill-viewing">{{ $t('VulnTpl.Status.Viewing') }}</span>
            </div>
            <div class="card-header-main">
              <h3 class="card-title-text" :title="template.Name">{{ template.Name }}</h3>
            </div>
          </div>

          <!-- 💡 修复核心：移除了原有的 v-if 编辑区，并且去掉了下方的 v-else，使其永远正常展示内容 -->
          <div class="card-item-body">
            <p class="card-desc-paragraph" :title="template.Description">{{ template.Description || $t('VulnTpl.Empty.NoDescription') }}</p>
            <div class="card-count-capsule-row">
              <!-- 卡片右上角绝对定位的状态芯片 -->

              <span class="stat-capsule cap-critical" :title="$t('common.countCritical')">{{ $t('common.levelCritical') }}{{ template.CriticalTotal ?? 0 }}</span>
              <span class="stat-capsule cap-high" :title="$t('common.countHigh')">{{ $t('common.levelHighFull') }}{{ template.HighTotal ?? 0 }}</span>
              <span class="stat-capsule cap-medium" :title="$t('common.countMedium')">{{ $t('common.levelMediumFull') }}{{ template.MediumTotal ?? 0 }}</span>
              <span class="stat-capsule cap-low" :title="$t('common.countLow')">{{ $t('common.levelLowFull') }}{{ template.LowTotal ?? 0 }}</span>
            </div>

            <div class="card-meta-tags-row">
              <span class="type-tag">{{ getTypeLabel(template.VulnType) }}</span>
              <span class="meta-capsule count-capsule">
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/></svg>
                POC: {{ template.VulnTotal ?? 0 }}
              </span>
              <span class="vuln-badge-level" :class="'vuln-badge-' + (template.Level || 'medium')">
                {{ getLevelLabel(template.Level) }}
              </span>
              <span class="meta-capsule" :class="template.IsFixed ? 'fixed-capsule' : 'dynamic-capsule'">
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                  <circle cx="12" cy="12" r="10" v-if="template.IsFixed"/>
                  <path d="M21.5 2v6h-6M21.34 15.57a10 10 0 1 1-.57-8.38l5.67-5.67" v-else/>
                </svg>
                {{ template.IsFixed ? $t('common.fixedTemplate') : $t('common.dynamicTemplate') }}
              </span>
            </div>
          </div>

          <!-- 悬浮遮罩层保留，任何状态下都可以悬浮触发操作（或根据业务需要保持原样） -->
          <div v-if="!template.Editing" class="card-hover-overlay-panel">
            <div class="overlay-details-content">
              <div class="overlay-info-item">
                <span class="overlay-label">{{ $t('VulnTpl.Field.Owner') }}</span>
                <span class="overlay-value text-bold">{{ template.Author || $t('common.system') }}</span>
              </div>
              <div class="overlay-info-item">
                <span class="overlay-label">{{ $t('common.uniqueIdLabel') }}</span>
                <span class="overlay-value text-mono text-ellipsis" :title="template.TemplateIde">{{ template.TemplateIde }}</span>
              </div>
              <div class="overlay-info-item" v-if="template.Reference">
                <span class="overlay-label">{{ $t('VulnTpl.Field.ReferenceLink') }}</span>
                <span class="overlay-value text-ellipsis" :title="template.Reference">{{ template.Reference }}</span>
              </div>
              <div class="overlay-info-item" v-if="template.Remark">
                <span class="overlay-label">{{ $t('VulnTpl.Field.InternalNote') }}</span>
                <span class="overlay-value text-ellipsis" :title="template.Remark">{{ template.Remark }}</span>
              </div>
            </div>

            <div class="overlay-action-footer">
              <button @click="$emit('edit-template', template)" class="overlay-action-btn btn-action-edit" :title="$t('VulnTpl.Action.EditTemplate')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg> {{ $t('common.edit') }}
              </button>
              <button @click="$emit('view-template', template)" class="overlay-action-btn btn-action-view" :title="$t('VulnTpl.Label.ConditionDetail')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg> {{ $t('common.view') }}
              </button>
              <button @click="$emit('delete-template', template.TemplateIde, template.Name)" class="overlay-action-btn btn-action-delete" :title="$t('common.delete')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg> {{ $t('common.delete') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 表格展示模式保持原样，允许行内编辑下拉框 -->
    <div v-else-if="currentView === 'list'" class="vuln-list-table-container">
      <table class="vuln-list-data-table">
        <thead class="vuln-list-table-header">
        <tr>
          <th style="width: 85px; text-align: center;">{{ $t('VulnTpl.Field.CurrentStatus') }}</th>
          <th v-for="col in columns" :key="col.key" :style="{ width: col.width }" class="draggable-th">
            <div class="th-content">
              {{ $t(col.labelKey) }}
              <div class="resizer" @mousedown="startResize($event, col)"></div>
            </div>
          </th>
          <th style="width: 130px;">{{ $t('common.actions') }}</th>
        </tr>
        </thead>
        <tbody class="vuln-list-table-body">
        <tr v-for="template in filteredTemplates" :key="template.TemplateIde" class="vuln-list-table-row" :class="{ 'row-editing': template.Editing }">
          <td style="text-align: center;">
            <span v-if="template.Editing" class="status-pill pill-editing">
              <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg> {{ $t('VulnTpl.Status.Editing') }}
            </span>
            <span v-else-if="props.activeViewingIde === template.TemplateIde" class="status-pill pill-viewing">
              <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg> {{ $t('VulnTpl.Status.Viewing') }}
            </span>
            <span v-else class="status-pill pill-idle">{{ $t('VulnTpl.Status.Ready') }}</span>
          </td>

          <td>
            <span class="text-bold">{{  template.Name }}</span>

          </td>
          <td>
            <span class="type-tag">{{ getTypeLabel(template.VulnType) }}</span>

          </td>
          <td>
            <span class="vuln-badge-level" :class="'vuln-badge-' + template.Level">{{ getLevelLabel(template.Level) }}</span>
          </td>
          <td>
           <span class="tpl-author-badge" :class="{ 'is-system': !template.Author }">
            <!-- 加一个小图标提升精致感，不需要可以删掉 -->
            <svg class="author-icon" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path>
              <circle cx="12" cy="7" r="4"></circle>
            </svg>
            <span class="author-text">{{ template.Author || $t('common.system') }}</span>
          </span>
          </td>
          <td>
            <span class="text-muted">{{  template.Description }}</span>

          </td>
          <td>
            <span>{{ template.VulnTotal ?? 0 }} 个漏洞</span>
          </td>
          <td @click.stop>
            <div class="vuln-list-action-buttons">

                <button @click="$emit('edit-template', template)" class="vuln-list-btn-icon vuln-list-btn-edit" :title="$t('common.edit')"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg></button>
                <button @click="$emit('view-template', template)" class="vuln-list-btn-icon vuln-list-btn-view" :title="$t('common.view')"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg></button>
                <button @click="$emit('delete-template', template.TemplateIde)" class="vuln-list-btn-icon vuln-list-btn-del" :title="$t('common.delete')"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg></button>

            </div>
          </td>
        </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, reactive, watch } from 'vue'


const { t, locale } = useI18n()
const props = defineProps({
  templates: { type: Array as () => any[], required: true },
  activeViewingIde: { type: String, default: '' }
})

const emit = defineEmits([
   'edit-template',
  'delete-template', 'view-template'
])

const localSearch = ref<string>('')
const currentView = ref<'card' | 'list'>('card')
const currentViewingIde = ref<string>('')

watch(() => props.templates?.length, (newCount) => {
  currentView.value = (newCount && newCount >= 30) ? 'list' : 'card'
}, { immediate: true })

// ⚠️ 存 labelKey 而不是译文：reactive 数组在 setup 时求值一次，若在此调 t()，
// 切语言后表头不重译（真实缺陷：英文模式下列头仍是中文）。译文由模板 $t(col.labelKey) 现算。
const columns = reactive<Array<{ key: string; labelKey: string; width: string }>>([
  { key: 'Name', labelKey: 'common.templateName', width: '220px' },
  { key: 'VulnType', labelKey: 'common.type', width: '110px' },
  { key: 'Level', labelKey: 'common.level', width: '90px' },
  { key: 'Author', labelKey: 'VulnTpl.Field.Creator', width: '100px' },
  { key: 'Description', labelKey: 'common.description', width: 'auto' },
  { key: 'VulnTotal', labelKey: 'VulnTpl.Field.LinkedVulnCount', width: '120px' }
])

// 30个硬核安全图标池
const svgPool = [
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g1)"/><circle cx="50" cy="50" r="32" stroke="#10b981" stroke-width="1.5" stroke-dasharray="3 3"/><circle cx="50" cy="50" r="20" stroke="#0ea5e9" stroke-width="2"/><circle cx="50" cy="50" r="4" fill="#6366f1"/><path d="M50 12v15M50 73v15M12 50h15M73 50h15" stroke="#0ea5e9" stroke-width="2"/><defs><linearGradient id="g1" x1="0" y1="0" x2="100" y2="100"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#1e293b"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g2)"/><path d="M50 20C65 20 75 16 75 16C75 45 65 68 50 84C35 68 25 45 25 16C25 16 35 20 50 20Z" fill="url(#sb)" stroke="#6366f1" stroke-width="2"/><path d="M42 48l6 6 12-12" stroke="#10b981" stroke-width="3" stroke-linecap="round"/><defs><linearGradient id="g2"><stop offset="0%" stop-color="#020617"/><stop offset="100%" stop-color="#0f172a"/></linearGradient><linearGradient id="sb" x1="50" y1="16" x2="50" y2="84"><stop offset="0%" stop-color="#6366f1" stop-opacity="0.3"/><stop offset="100%" stop-color="#6366f1" stop-opacity="0"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g3)"/><line x1="50" y1="15" x2="50" y2="85" stroke="#0ea5e9" opacity="0.3"/><line x1="15" y1="50" x2="85" y2="50" stroke="#0ea5e9" opacity="0.3"/><circle cx="50" cy="25" r="5" fill="#ef4444"/><circle cx="25" cy="50" r="5" fill="#0ea5e9"/><circle cx="75" cy="50" r="5" fill="#0ea5e9"/><circle cx="50" cy="75" r="5" fill="#10b981"/><path d="M25 50 L50 25 L75 50 L50 75 Z" stroke="#334155" stroke-width="1.5"/><defs><linearGradient id="g3"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#1c1917"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g4)"/><rect x="18" y="22" width="64" height="56" rx="6" fill="#000" fill-opacity="0.4" stroke="#475569" stroke-width="1.5"/><path d="M28 38 L36 45 L28 52" stroke="#10b981" stroke-width="2.5" stroke-linecap="round"/><line x1="40" y1="52" x2="56" y2="52" stroke="#10b981" stroke-width="2.5"/><defs><linearGradient id="g4"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#030712"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g5)"/><path d="M25 45 A30 30 0 0 1 75 45" stroke="#f59e0b" stroke-width="2" opacity="0.4"/><path d="M35 55 A18 18 0 0 1 65 55" stroke="#f59e0b" stroke-width="2.5" opacity="0.7"/><circle cx="50" cy="68" r="4" fill="#f59e0b"/><defs><linearGradient id="g5"><stop offset="0%" stop-color="#111827"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g6)"/><rect x="30" y="42" width="40" height="32" rx="4" fill="#1e293b" stroke="#eab308" stroke-width="2"/><path d="M38 42V30a12 12 0 1 1 24 0v12" stroke="#eab308" stroke-width="2"/><circle cx="50" cy="55" r="3" fill="#eab308"/><defs><linearGradient id="g6"><stop offset="0%" stop-color="#1c1917"/><stop offset="100%" stop-color="#0c0a09"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g7)"/><path d="M25 30h50v45H25z" stroke="#38bdf8" stroke-width="2"/><path d="M35 42h30M35 52h20M35 62h15" stroke="#38bdf8" stroke-width="1.5"/><circle cx="70" cy="60" r="12" fill="#ef4444" fill-opacity="0.2" stroke="#ef4444" stroke-width="1.5"/><defs><linearGradient id="g7"><stop offset="0%" stop-color="#030712"/><stop offset="100%" stop-color="#111827"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g8)"/><path d="M50 15L80 35v30L50 85L20 65V35Z" stroke="#a855f7" stroke-width="2"/><circle cx="50" cy="50" r="10" stroke="#a855f7" stroke-width="1.5"/><defs><linearGradient id="g8"><stop offset="0%" stop-color="#1e1b4b"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g9)"/><path d="M20 50h60M50 20v60" stroke="#475569" stroke-width="1.5"/><circle cx="50" cy="50" r="28" stroke="#ec4899" stroke-width="2"/><path d="M35 35l30 30M65 35l-30 30" stroke="#ec4899" stroke-width="1.5" opacity="0.5"/><defs><linearGradient id="g9"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#18181b"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g10)"/><path d="M25 75L50 25l25 50Z" stroke="#06b6d4" stroke-width="2" stroke-linejoin="round"/><circle cx="50" cy="45" r="5" fill="#06b6d4"/><defs><linearGradient id="g10"><stop offset="0%" stop-color="#022c22"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g11)"/><path d="M20 30 L40 70 L60 40 L80 65" stroke="#10b981" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="40" cy="70" r="4" fill="#fff"/><defs><linearGradient id="g11"><stop offset="0%" stop-color="#052e16"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g12)"/><path d="M30 25h40v50H30z" stroke="#64748b" stroke-width="1.5"/><circle cx="50" cy="42" r="8" stroke="#6366f1" stroke-width="2"/><path d="M38 65c0-6 5-10 12-10s12 4 12 10" stroke="#6366f1" stroke-width="2"/><defs><linearGradient id="g12"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#1e1b4b"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g13)"/><path d="M20 25h60v12H20z" fill="#334155"/><circle cx="30" cy="31" r="2" fill="#ef4444"/><circle cx="38" cy="31" r="2" fill="#f59e0b"/><path d="M25 48h50M25 60h35M25 72h45" stroke="#3b82f6" stroke-width="2" stroke-linecap="round"/><defs><linearGradient id="g13"><stop offset="0%" stop-color="#090514"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g14)"/><circle cx="50" cy="50" r="30" stroke="#ef4444" stroke-width="2"/><path d="M30 30l40 40M30 70l40-40" stroke="#ef4444" stroke-width="2.5"/><defs><linearGradient id="g14"><stop offset="0%" stop-color="#2a0f12"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g15)"/><path d="M20 50c15-20 45-20 60 0c-15 20-45 20-60 0Z" stroke="#0ea5e9" stroke-width="2"/><circle cx="50" cy="50" r="10" fill="#0ea5e9" fill-opacity="0.3" stroke="#0ea5e9" stroke-width="1.5"/><defs><linearGradient id="g15"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#021431"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g16)"/><path d="M40 35a12 12 0 0 1 23 4a10 10 0 0 1 12 10a10 10 0 0 1-10 10H35a10 10 0 0 1-2-20a12 12 0 0 1 7-4Z" fill="#1e293b" stroke="#38bdf8" stroke-width="2"/><path d="M50 42v12M45 47l5-5 5 5" stroke="#10b981" stroke-width="2"/><defs><linearGradient id="g16"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#172554"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g17)"/><path d="M20 35h15v45H20zM65 35h15v45H65zM42 20h16v30H42z" stroke="#4b5563" stroke-width="1.5"/><path d="M35 45h7M58 35h7" stroke="#3b82f6" stroke-width="2"/><defs><linearGradient id="g17"><stop offset="0%" stop-color="#111827"/><stop offset="100%" stop-color="#030712"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g18)"/><path d="M20 40h60M20 52h60M20 64h60M35 40v12M65 40v12M50 52v12M25 64v12M55 64v12" stroke="#ef4444" stroke-width="2"/><defs><linearGradient id="g18"><stop offset="0%" stop-color="#1e1b4b"/><stop offset="100%" stop-color="#450a0a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g19)"/><circle cx="50" cy="50" r="30" stroke="#f59e0b" stroke-width="2" stroke-dasharray="6 4"/><path d="M50 35v15l10 5" stroke="#f59e0b" stroke-width="2"/><defs><linearGradient id="g19"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#2d1500"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g20)"/><path d="M25 25C40 25 50 15 50 15C50 15 60 25 75 25C75 55 50 85 50 85C50 85 25 55 25 25Z" stroke="#10b981" stroke-width="2"/><circle cx="50" cy="45" r="8" stroke="#10b981" stroke-width="2"/><defs><linearGradient id="g20"><stop offset="0%" stop-color="#062f4f"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g21)"/><path d="M35 30h30v25H35z" stroke="#ec4899" stroke-width="2"/><path d="M25 42h10M65 42h10M25 55h10M65 55h10M42 30l-4-10M58 30l4-10" stroke="#ec4899" stroke-width="2"/><defs><linearGradient id="g21"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#3b0764"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g22)"/><circle cx="50" cy="50" r="25" stroke="#14b8a6" stroke-width="2"/><path d="M50 25v50M25 50h50" stroke="#14b8a6" opacity="0.4"/><path d="M32 32l36 36M32 68l36-36" stroke="#14b8a6" opacity="0.4"/><defs><linearGradient id="g22"><stop offset="0%" stop-color="#042f2e"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g23)"/><rect x="25" y="25" width="50" height="50" rx="8" stroke="#6366f1" stroke-width="2"/><circle cx="50" cy="50" r="12" stroke="#6366f1" stroke-dasharray="2 2"/><defs><linearGradient id="g23"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#1e1b4b"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g24)"/><path d="M30 40l20-15 20 15v25L50 80 30 65Z" stroke="#84cc16" stroke-width="2"/><path d="M42 50l6 5 10-10" stroke="#84cc16" stroke-width="2"/><defs><linearGradient id="g24"><stop offset="0%" stop-color="#14532d"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g25)"/><path d="M20 70V30l30-10 30 10v40L50 80Z" stroke="#0ea5e9" stroke-width="1.5"/><path d="M50 20v60M20 30l30 20 30-20M20 70l30-20 30 20" stroke="#0ea5e9" stroke-width="1.5" opacity="0.5"/><defs><linearGradient id="g25"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#0c4a6e"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g26)"/><path d="M30 50a20 20 0 1 1 40 0a20 20 0 1 1-40 0" stroke="#a855f7" stroke-width="2.5"/><path d="M62 42l8 8-8 8" stroke="#a855f7" stroke-width="2.5" stroke-linecap="round"/><defs><linearGradient id="g26"><stop offset="0%" stop-color="#2e1065"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g27)"/><path d="M50 20L25 65h50Z" stroke="#f43f5e" stroke-width="2"/><line x1="35" y1="48" x2="65" y2="48" stroke="#f43f5e" stroke-width="1.5"/><line x1="42" y1="35" x2="58" y2="35" stroke="#f43f5e" stroke-width="1.5"/><defs><linearGradient id="g27"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#4c0519"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g28)"/><rect x="22" y="22" width="56" height="56" rx="4" stroke="#06b6d4" stroke-width="2"/><path d="M40 22v56M22 45h56" stroke="#06b6d4" opacity="0.5"/><circle cx="40" cy="45" r="4" fill="#ef4444"/><defs><linearGradient id="g28"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#083344"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g29)"/><path d="M25 25h50v50H25z" stroke="#eab308" stroke-width="1.5"/><rect x="37" y="37" width="26" height="26" fill="#eab308" fill-opacity="0.2" stroke="#eab308" stroke-width="2"/><defs><linearGradient id="g29"><stop offset="0%" stop-color="#422006"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs></svg>`,
  `<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="url(#g30)"/><circle cx="50" cy="50" r="30" stroke="#10b981" stroke-width="2"/><path d="M50 20L40 38h20Z" fill="#10b981"/><defs><linearGradient id="g30"><stop offset="0%" stop-color="#0f172a"/><stop offset="100%" stop-color="#022c22"/></linearGradient></defs></svg>`
]

// 用一个 Map 记录已经分配过图标的 TemplateIde
const iconAssignmentMap = new Map<string, number>()
let iconCounter = 0

function getRandomSvgIcon(ide: string): string {
  if (!ide) return svgPool[0]

  // 如果这个 ID 之前已经分配过图标了，直接返回，保证同一个卡片图标不随渲染改变
  if (iconAssignmentMap.has(ide)) {
    return svgPool[iconAssignmentMap.get(ide)!]
  }

  // 否则，按顺序分配下一个图标
  const currentIndex = iconCounter % svgPool.length
  iconAssignmentMap.set(ide, currentIndex)
  iconCounter++

  return svgPool[currentIndex]
}

const startResize = (event: any, col: { width: string }) => {
  const startX = event.pageX;
  const startWidth = parseInt(col.width) || event.target.parentElement.offsetWidth;
  const onMouseMove = (e: any) => { col.width = `${Math.max(80, startWidth + (e.pageX - startX))}px`; };
  const onMouseUp = () => {
    document.removeEventListener('mousemove', onMouseMove);
    document.removeEventListener('mouseup', onMouseUp);
  };
  document.addEventListener('mousemove', onMouseMove);
  document.addEventListener('mouseup', onMouseUp);
};

// ==========================================================================
// 计算属性只负责展示控制，严禁在内部写网络请求
// ==========================================================================
const filteredTemplates = computed<any[]>(() => {
  // 如果输入框没有内容，或者后端已经根据关键字返回了最新的 props.templates，我们直接返回它
  if (!localSearch.value) return props.templates || []

  // 如果后端是一次性返回所有数据，需要前端做二次模糊过滤，则启用下方逻辑；
  // 如果后端已经做好了分页/过滤，这里直接返回 props.templates 即可。
  const q = localSearch.value.toLowerCase()
  return (props.templates || []).filter((t: any) =>
      (t.Name && t.Name.toLowerCase().includes(q)) ||
      (t.Description && t.Description.toLowerCase().includes(q)) ||
      (t.Author && t.Author.toLowerCase().includes(q))
  )
})


function onSearch(): void {
  LoadVulnTemplateList(localSearch.value)
}

// 在组件内部拦截查看事件（如果你是通过父组件处理的，也可以让父组件传回一个 activeIde）
// 这里我们在 template 里可以直接绑定：
function handleViewClick(template: any) {
  currentViewingIde.value = template.TemplateIde
  emit('view-template', template)
}

function getTypeLabel(VulnType: string): string { return { web: t('common.webApp'), system: t('common.system'), network: t('common.platformNetwork'), mobile: t('common.platformMobile') }[VulnType] || VulnType }
function getLevelLabel(Level: string): string { return { low: t('common.levelLowFull'), medium: t('common.levelMediumFull'), high: t('common.levelHighFull'), critical: t('common.levelCritical') }[Level] || Level }

async function LoadVulnTemplateList(keyword = localSearch.value) {
  const result = { CommandA: "GetVulnTemplateList", Data: { Search: keyword } }
  await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
}

onMounted(async () => {
  await LoadVulnTemplateList("")
})

// 切语言后重新拉取模板列表（2026-10-14）：
// 内置「全量漏洞模版」的名称/描述由**控制器按当前语言**下发（DB 存中文 canonical，
// 读取时用语言键重解析，见 CLAUDE.md 3.621），渲染层不重拉就会停留在旧语言。
// 时序安全：主进程切语言时先发 ChangeLanguage 给控制器、之后才切渲染层 locale，
// 故此处发出的重拉请求一定排在 ChangeLanguage 之后，控制器已切好语言。
watch(locale, () => { void LoadVulnTemplateList(localSearch.value) })

// 核心：必须显式暴露，父组件才能调用
defineExpose({
  LoadVulnTemplateList
})
</script>
<style src="@/components/css/VulnList/VulnTemplatePanel.css" scoped></style>