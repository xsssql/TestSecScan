<!--文件名:TaskSettings2Tab.vue-->
<template>
  <section class="newTask-vuln-list-panel-fill">
    <div class="newTask-filter-section">
      <div class="newTask-search-box">
        <input
            v-model="templateSearchText"
            type="text"
            class="newTask-search-input"
            :placeholder="$t('common.searchTemplatePlaceholder')"
            @keyup.enter="searchTemplates"
        >
        <button @click="searchTemplates" class="newTask-btn newTask-btn-primary">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          {{ $t('common.search') }}
        </button>

        <div class="newTask-selection-summary" style="display: inline-flex; align-items: center; gap: 8px;">
          {{ $t('common.currentSelectionLabel') }}
          <span class="newTask-active-name" style="margin-right: 4px;">
            {{ selectedTemplate?.Name || $t('common.notSelectedDefaultFirst') }}
          </span>

          <span
              v-if="selectedTemplate"
              class="newTask-poc-final-badge"
              style="
              display: inline-flex;
              align-items: center;
              gap: 4px;
              background: linear-gradient(135deg, #eff6ff 0%, #dbeafe 100%);
              color: #2563eb;
              border: 1px solid #bfdbfe;
              padding: 2px 8px;
              border-radius: 20px;
              font-size: 11px;
              font-weight: 600;
              font-family: monospace;
              box-shadow: 0 2px 4px rgba(37, 99, 235, 0.04);
              transition: all 0.3s ease;
            "
              :title="$t('common.finalPocCountPrefixN', { n: selectedTemplate?.VulnTotal ?? 0 })"
          >
            <svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1" style="color: #3b82f6;">
              <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>
            </svg>
            <span>{{ $t('common.scanVulnCount', { n: selectedTemplate?.VulnTotal ?? 0 }) }}</span>
          </span>
        </div>

        <div class="newTask-switcher-group">
          <button class="newTask-switch-btn" :class="{ 'newTask-switch-active': currentView === 'card' }" @click="currentView = 'card'" :title="$t('common.cardView')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/></svg>
          </button>
          <button class="newTask-switch-btn" :class="{ 'newTask-switch-active': currentView === 'list' }" @click="currentView = 'list'" :title="$t('common.tableView')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><circle cx="3" cy="6" r="1"/><circle cx="3" cy="12" r="1"/><circle cx="3" cy="18" r="1"/></svg>
          </button>
        </div>
      </div>
    </div>

    <div v-if="currentView === 'card'" class="newTask-card-scroller">
      <div class="newTask-card-grid">
        <div
            v-for="template in filteredTemplates"
            :key="template.TemplateIde"
            class="newTask-card-item"
            :class="['newTask-level-' + template.Level, { 'newTask-card-selected': selectedTemplateId === template.TemplateIde }]"
            @click="selectTemplate(template)"
            @dblclick="openViewVulnModal(template)"
        >
          <div class="newTask-card-selected-mask" v-if="selectedTemplateId === template.TemplateIde">
            <div class="newTask-mask-corner-tag">SELECTED</div>
          </div>

          <div class="newTask-card-header">
            <div class="newTask-card-icon-box" :class="'newTask-icon-' + template.Level">
              <div class="newTask-card-bg-watermark" v-html="getRandomSvgIcon(template.TemplateIde)"></div>
            </div>
            <div class="newTask-card-header-main">
              <div class="newTask-card-title-row">
                <h3 class="newTask-card-title" :title="template.Name">{{ template.Name }}</h3>
              </div>
            </div>
          </div>

          <div class="newTask-card-body">
            <p class="newTask-card-desc" :title="template.Description">
              {{ template.Description || $t('VulnTpl.Empty.NoDescription') }}
            </p>

            <div class="newTask-card-count-capsule-row">
                  <span class="newTask-stat-capsule newTask-cap-critical" :title="$t('common.countCritical')">
                    严重{{ template.CriticalTotal ?? 0 }}
                  </span>
              <span class="newTask-stat-capsule newTask-cap-high" :title="$t('common.countHigh')">
                    高危{{ template.HighTotal ?? 0 }}
                  </span>
              <span class="newTask-stat-capsule newTask-cap-medium" :title="$t('common.countMedium')">
                    中危{{ template.MediumTotal ?? 0 }}
                  </span>
              <span class="newTask-stat-capsule newTask-cap-low" :title="$t('common.countLow')">
                    低危{{ template.LowTotal ?? 0 }}
                  </span>
            </div>

            <div class="newTask-card-meta-row">
              <span class="newTask-type-tag">{{ template.VulnType }}</span>
              <span class="newTask-count-capsule">
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/></svg>
                POC: {{ template.VulnTotal ?? 0 }}
              </span>
              <span class="newTask-badge-level" :class="'newTask-badge-' + template.Level">
                {{ getLevelLabel(template.Level) }}
              </span>
              <span class="newTask-nature-badge" :class="template.IsFixed ? 'newTask-dynamic' : 'newTask-static'">
                 {{ template.IsFixed ? $t('common.fixedTemplate') : $t('common.dynamicTemplate') }}
              </span>
            </div>
          </div>

          <div class="newTask-card-hover-panel">
            <div class="newTask-hover-content">
              <div class="newTask-hover-title" :title="template.Name">{{ template.Name }}</div>
              <div class="newTask-hover-row">
                <span class="newTask-hover-label">{{ $t('common.uniqueIdLabel') }}</span>
                <span class="newTask-hover-val newTask-text-mono" :title="template.TemplateIde">{{ template.TemplateIde }}</span>
              </div>
              <div class="newTask-hover-row">
                <span class="newTask-hover-label">{{ $t('common.authorLabel') }}</span>
                <span class="newTask-hover-val" style="color: #4a80f0; font-weight: 600;">{{ template.Author }} </span>
              </div>
              <div class="newTask-hover-row newTask-hover-desc-row">
                <span class="newTask-hover-label">{{ $t('common.fullDescriptionLabel') }}</span>
                <div class="newTask-hover-desc-text" :title="template.Description">{{ template.Description || $t('common.noDescription') }}</div>
              </div>
            </div>
            <div class="newTask-hover-footer">
              <button @click.stop="openViewVulnModal(template)" class="newTask-hover-btn">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                {{ $t('common.viewInnerVulnRules') }}
              </button>
            </div>

          </div>
        </div>
      </div>
    </div>

    <div v-else-if="currentView === 'list'" class="newTask-table-container">
      <table class="newTask-data-table">
        <thead class="newTask-table-header">
        <tr>
          <th style="width: 60px; text-align: center;">{{ $t('common.checked') }}</th>
          <th style="width: 220px;">{{ $t('common.templateName') }}</th>
          <th style="width: 110px;">{{ $t('common.type') }}</th>
          <th style="width: 90px;">{{ $t('common.level') }}</th>
          <th style="width: 90px;">{{ $t('common.attribute') }}</th>
          <th>{{ $t('common.description') }}</th>
          <th style="width: 110px;">{{ $t('common.vulnCountInside') }}</th>
          <th style="width: 80px; text-align: center;">{{ $t('common.actions') }}</th>
        </tr>
        </thead>
        <tbody class="newTask-table-body">
        <tr
            v-for="template in filteredTemplates"
            :key="template.TemplateIde"
            class="newTask-table-row"
            :class="{ 'newTask-row-active': selectedTemplateId === template.TemplateIde }"
            @click="selectTemplate(template)"
            @dblclick="openViewVulnModal(template)"
        >
          <td style="text-align: center;" @click.stop>
            <label class="newTask-radio-wrapper">
              <input
                  type="radio"
                  name="newTaskRadio"
                  :checked="selectedTemplateId === template.TemplateIde"
                  @change="selectTemplate(template)"
              />
              <span class="newTask-radio-core"></span>
            </label>
          </td>
          <td><span class="newTask-text-bold">{{ template.Name }}</span></td>
          <td><span class="newTask-type-tag">{{ getTypeLabel(template.VulnType) }}</span></td>
          <td>
            <span class="newTask-badge-level" :class="'newTask-badge-' + template.Level">
              {{ getLevelLabel(template.Level) }}
            </span>
          </td>
          <td>
            <span class="newTask-nature-badge" :class="template.IsFixed ? 'newTask-dynamic' : 'newTask-static'">
               {{ template.IsFixed ? $t('common.fixed') : $t('common.dynamic') }}
            </span>
          </td>
          <td><span class="newTask-text-muted newTask-text-ellipsis" :title="template.Description">{{ template.Description || '—' }}</span></td>
          <td><span class="newTask-badge-count">{{ $t('common.probeItemCount', { n: template.VulnTotal ?? 0 }) }}</span></td>
          <td style="text-align: center;" @click.stop>
            <button @click="openViewVulnModal(template)" class="newTask-btn-eye-icon" :title="$t('common.viewInnerVulns')">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
                <circle cx="12" cy="12" r="3"/>
              </svg>
            </button>
          </td>
        </tr>
        </tbody>
      </table>
    </div>

    <div v-if="showVulnModal" class="newTask-modal-overlay">
      <div class="newTask-modal-box" :class="{ 'newTask-modal-maximized': isMaximized }" @click.stop @contextmenu.prevent="showContextMenu($event)">

        <div class="newTask-modal-alert-bar" :class="'newTask-bar-' + previewingTemplate?.Level">
          <div class="newTask-alert-left">
            <svg class="newTask-alert-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>
            <span class="newTask-pulse-dot" :class="'newTask-pulse-' + previewingTemplate?.Level"></span>
            <span class="newTask-alert-text">
              {{ $t('TaskSettings2Tab.Label.ViewingVulnList') }}<strong class="newTask-highlight-name">{{ previewingTemplate?.Name }}</strong>
              <span class="newTask-total-badge">{{ $t('common.modalPageStats', { page: modalVulnsList.length, total: modalTotalItems }) }}</span>
            </span>
          </div>

          <div class="newTask-modal-window-actions">
            <button class="newTask-window-btn" @click="isMaximized = !isMaximized" :title="isMaximized ? $t('common.restoreWindow') : $t('common.maximizeWindow')">
              <svg v-if="!isMaximized" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/></svg>
              <svg v-else width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M4 14h6v6M20 10h-6V4M14 10l7-7M10 14l-7 7"/></svg>
            </button>
            <button class="newTask-alert-close" @click="showVulnModal = false" :title="$t('common.close')">&times;</button>
          </div>
        </div>

        <div class="newTask-modal-body">
          <div class="newTask-history-footprints" style="background: #f1f5f9; border-radius: 6px; padding: 8px 12px; margin-bottom: 10px; display: flex; align-items: center; gap: 8px; flex-wrap: wrap;">
            <span style="font-size: 11px; font-weight: 600; color: #64748b; text-transform: uppercase;">{{ $t('common.searchHistoryLabel') }}</span>

            <div
                v-for="(history, index) in selectionHistory"
                :key="index"
                class="footprint-tag"
                :style="{
                display: 'inline-flex',
                alignItems: 'center',
                background: currentHistoryIndex === index ? '#3b82f6' : '#ffffff',
                color: currentHistoryIndex === index ? '#ffffff' : '#334155',
                border: '1px solid #cbd5e1',
                borderRadius: '4px',
                padding: '2px 8px',
                fontSize: '12px',
                cursor: 'pointer'
              }"
                @click="switchHistoryActive(index)"
            >
              <span>"{{ history.SearchKey || $t('common.notFilteredFull') }}"</span>
              <span :style="{ marginLeft: '6px', opacity: 0.8, fontSize: '10px', background: currentHistoryIndex === index ? '#1d4ed8' : '#e2e8f0', color: currentHistoryIndex === index ? '#ffffff' : '#475569', borderRadius: '8px', padding: '0 4px' }">
                {{ history.SelectAll ? $t('common.selectAll') : $t('common.pick') }} (A:{{ layerArrLen(history.AddVulnArr) }} S:{{ layerArrLen(history.SubVulnArr) }})
              </span>
              <span
                  v-if="selectionHistory.length > 1"
                  @click.stop="removeHistorySnapshot(index)"
                  style="margin-left: 6px; font-weight: bold; cursor: pointer;"
              >&times;</span>
            </div>
          </div>
          <div class="newTask-filter-section" style="margin-bottom: 8px;">
            <div class="newTask-search-box">
              <input
                  v-model="inputSearchKey"
                  type="text"
                  class="newTask-search-input"
                  style="width: 300px;"
                  :placeholder="$t('common.searchStackHint')"
                  @keyup.enter="handleNewSearchTrigger"
              >
              <button @click="handleNewSearchTrigger" class="newTask-btn newTask-btn-primary">{{ $t('common.newSearch') }}</button>

              <div style="margin-left: auto;">
                <span
                    class="newTask-selected-counter"
                    style="font-weight: 600; color: #10b981; background: #ecfdf5; border: 1px solid #a7f3d0; padding: 3px 10px; border-radius: 4px; font-size: 12px;"
                    :title="$t('common.finalPocCountHint')"
                >
                  {{ $t('common.finalPocCalc', { n: previewingTemplate?.VulnTotal ?? 0 }) }}
                </span>
              </div>
            </div>
          </div>

          <div v-if="isRefreshing" :class="isMaximized ? 'newTask-modal-table-max-height' : 'newTask-modal-table-height'" style="display: flex; flex-direction: column; align-items: center; justify-content: center; background: #ffffff; min-height: 200px; color: #64748b; border: 1px solid #e2e8f0; border-radius: 6px;">
            <svg class="animate-spin" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#2563eb" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" style="margin-bottom: 8px;"><line x1="12" y1="2" x2="12" y2="6"/><line x1="12" y1="18" x2="12" y2="22"/><line x1="4.93" y1="4.93" x2="7.76" y2="7.76"/><line x1="16.24" y1="16.24" x2="19.07" y2="19.07"/><line x1="2" y1="12" x2="6" y2="12"/><line x1="18" y1="12" x2="22" y2="12"/><line x1="4.93" y1="19.07" x2="7.76" y2="16.24"/><line x1="16.24" y1="7.76" x2="19.07" y2="4.93"/></svg>
            <span style="font-size: 12px; font-weight: 500; color: #475569;">{{ $t('common.reloadingRules') }}</span>
          </div>

          <div v-else class="newTask-table-container" :class="isMaximized ? 'newTask-modal-table-max-height' : 'newTask-modal-table-height'">
            <table class="newTask-data-table">
              <thead class="newTask-table-header">
              <tr>
                <th style="width: 45px; text-align: center;">{{ $t('common.locked') }}</th>
                <th style="width: 55px; text-align: center;">{{ $t('common.index') }}</th>
                <th v-for="field in modalFields" :key="field.key" :style="{ width: field.width }" class="newTask-drag-th">
                  <div class="newTask-th-box">
                    {{ field.labelKey ? $t(field.labelKey) : field.label }}
                    <div class="newTask-resizer" @mousedown="startResize($event, field)"></div>
                  </div>
                </th>
              </tr>
              </thead>
              <tbody class="newTask-table-body">
              <tr
                  v-for="(vuln, idx) in modalVulnsList"
                  :key="vuln.VulnIde"
                  class="newTask-table-row"
                  :class="{ 'newTask-row-checked': isVulnSelected(vuln.VulnIde) }"
                  @click="toggleSelectVuln(vuln.VulnIde)"
              >
                <td style="text-align: center;" @click.stop>
                  <input
                      type="checkbox"
                      class="newTask-checkbox"
                      :checked="isVulnSelected(vuln)"
                      :disabled="isReadonlyModal"
                      @change="toggleSelectVuln(vuln.VulnIde)"
                  />
                </td>
                <td style="text-align: center; color: #64748b; font-family: monospace;">
                  {{ (modalCurrentPage - 1) * modalPageSize + idx + 1 }}
                </td>
                <td v-for="field in modalFields" :key="field.key">
                  <template v-if="field.key === 'VulnIde'">
                    <code class="newTask-code">{{ vuln.VulnIde }}</code>
                  </template>
                  <template v-else-if="field.key === 'name'">
                    <span class="newTask-text-bold" style="color: #334155;">{{ vuln.Name }}</span>
                  </template>
                  <template v-else-if="field.key === 'verification'">
                    <div class="newTask-verify-badge" :class="'newTask-verify-' + (vuln.verification || 'verified')">
                      <span class="newTask-verify-dot"></span>
                      {{ getVerifyLabel(vuln.verification || 'verified') }}
                    </div>
                  </template>
                  <template v-else-if="field.key === 'level'">
                    <span class="newTask-beautiful-level-badge" :class="'beautiful-level-' + vuln.Level">
                      {{ getLevelLabel(vuln.Level) }}
                    </span>
                  </template>
                  <template v-else-if="field.key === 'Enabled'">
                    <span :class="vuln.Enabled !== false ? 'newTask-status-on' : 'newTask-status-off'">
                      {{ vuln.Enabled !== false ? $t('common.enabledState') : $t('common.disabledState') }}
                    </span>
                  </template>
                  <template v-else-if="field.key === 'pocArray'">
                    <span class="poc-counter">{{ $t('common.pocCountN', { n: vuln.pocArray?.length || 0 }) }}</span>
                  </template>
                </td>
              </tr>
              <tr v-if="modalVulnsList.length === 0">
                <td :colspan="modalFields.length + 2" style="text-align: center; padding: 40px; color: #94a3b8; font-size: 12px;">{{ $t('TaskSettings2Tab.NoMatch') }}</td>
              </tr>
              </tbody>
            </table>
          </div>

          <div class="newTask-pagination" style="display: flex; align-items: center; justify-content: space-between; padding: 10px 4px; background: #f8fafc; border-top: 1px solid #e2e8f0; margin-top: 12px;">

            <div class="pagination-sizes" style="display: flex; align-items: center; gap: 6px; font-size: 12px; color: #475569;">
              <span>{{ $t('common.pageSize') }}</span>
              <select
                  v-model="modalPageSize"
                  @change="handlePageSizeChange"
                  style="padding: 2px 24px 2px 8px; border: 1px solid #cbd5e1; border-radius: 4px; background: #ffffff; cursor: pointer; outline: none; font-weight: 500;"
              >
                <option v-for="size in pageSizeOptions" :key="size" :value="size">{{ size }} {{ $t('AiChat.Label.Count') }}</option>
              </select>
            </div>

            <div class="pagination-controls" style="display: flex; align-items: center; gap: 8px;">
              <button
                  @click="modalPreviousPage"
                  :disabled="modalCurrentPage <= 1"
                  class="newTask-btn"
                  style="padding: 3px 10px; font-size: 12px;"
              >{{ $t('common.prevPage') }}</button>

              <span class="newTask-page-info" style="font-size: 12px; color: #334155; font-weight: 500;">
                {{ $t('common.pageOfPages', { page: modalCurrentPage, total: modalTotalPages }) }}
              </span>

              <button
                  @click="modalNextPage"
                  :disabled="modalCurrentPage >= modalTotalPages"
                  class="newTask-btn"
                  style="padding: 3px 10px; font-size: 12px;"
              >{{ $t('common.nextPage') }}</button>

              <span class="pagination-total-count" style="margin-left: 8px; padding: 2px 8px; background: #e2e8f0; color: #475569; border-radius: 12px; font-size: 11px; font-weight: 600;">
                {{ $t('common.totalRows', { n: modalTotalItems }) }}
              </span>
            </div>

          </div>
        </div>


        <div class="newTask-modal-footer" style="display: flex; justify-content: space-between; align-items: center; padding: 12px 16px; border-top: 1px solid #e2e8f0;">
          <div class="newTask-toolbar-left-actions" style="display: flex; gap: 8px;">
            <button
                v-if="!isRefreshing"
                type="button"
                class="newTask-btn"
                style="padding: 5px 14px; display: flex; align-items: center; gap: 6px; cursor: pointer;"
                @click="handleRefreshList"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21.5 2v6h-6M21.34 15.57a10 10 0 1 1-.57-8.38l5.67-5.67"/>
              </svg>
              <span>{{ $t('common.refreshList') }}</span>
            </button>

            <button
                v-else
                type="button"
                class="newTask-btn"
                disabled
                style="padding: 5px 14px; display: flex; align-items: center; gap: 6px; cursor: not-allowed; opacity: 0.6; background-color: #f1f5f9; color: #94a3b8;"
            >
              <svg class="animate-spin" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
                <line x1="12" y1="2" x2="12" y2="6"/><line x1="12" y1="18" x2="12" y2="22"/><line x1="4.93" y1="4.93" x2="7.76" y2="7.76"/><line x1="16.24" y1="16.24" x2="19.07" y2="19.07"/><line x1="2" y1="12" x2="6" y2="12"/><line x1="18" y1="12" x2="22" y2="12"/><line x1="4.93" y1="19.07" x2="7.76" y2="16.24"/><line x1="16.24" y1="7.76" x2="19.07" y2="4.93"/>
              </svg>
              <span>{{ $t('common.refreshing') }}</span>
            </button>

            <button
                type="button"
                class="newTask-btn"
                style="padding: 5px 14px; color: #ef4444; border-color: #fca5a5; background: #fff5f5; display: flex; align-items: center; gap: 4px;"
                @click="resetToOriginalTemplate"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><line x1="10" y1="11" x2="10" y2="17"/><line x1="14" y1="11" x2="14" y2="17"/></svg>
              {{ $t('common.restoreTemplateDefault') }}
            </button>
          </div>

          <div class="newTask-toolbar-right-actions">
            <button v-if="!isReadonlyModal" @click="saveVulnSelection" class="newTask-btn newTask-btn-primary" style="padding: 5px 18px;">{{ $t('common.confirmScanVuln') }}</button>
            <button @click="showVulnModal = false" class="newTask-btn" style="padding: 5px 18px; margin-left: 8px;">
              {{ isReadonlyModal ? $t('common.closeView') : $t('common.giveUp') }}
            </button>
          </div>

        </div>
      </div>
    </div>

    <div v-if="contextMenu.show" class="newTask-context-menu"
         :style="{ top: contextMenu.y + 'px', left: contextMenu.x + 'px', position: 'fixed', zIndex: 9999 }"
         v-ctx-fit
    >
      <ul style="list-style: none; padding: 4px 0; margin: 0; background: #ffffff; border: 1px solid #cbd5e1; border-radius: 6px; box-shadow: 0 4px 12px rgba(0,0,0,0.15); min-width: 140px;"
          :style="isReadonlyModal ? { opacity: 0.5, cursor: 'not-allowed', pointerEvents: 'none' } : {}">

        <li @click="!isReadonlyModal && triggerGlobalSelect(true)"
            style="padding: 8px 12px; font-size: 12px; color: #334155; cursor: pointer; display: flex; align-items: center; gap: 8px;"
            @onmouseover="!isReadonlyModal ? 'this.style.background=\'#f1f5f9\'' : ''"
            @onmouseout="!isReadonlyModal ? 'this.style.background=\'transparent\'' : ''">
          <span v-if="activeHistory?.SelectAll" style="color: #ef4444;">❌</span>
          <span v-else style="color: #10b981;">✔</span>
          <span>{{ activeHistory?.SelectAll ? $t('common.deselectAllResults') : $t('common.selectAllResults') }}</span>
        </li>

        <li @click="!isReadonlyModal && clearAllSelections()"
            style="padding: 8px 12px; font-size: 12px; color: #64748b; cursor: pointer; border-top: 1px solid #f1f5f9;"
            @onmouseover="!isReadonlyModal ? 'this.style.background=\'#f1f5f9\'' : ''"
            @onmouseout="!isReadonlyModal ? 'this.style.background=\'transparent\'' : ''"
        >
          <span> {{ $t('common.clearAllFilters') }}</span>
        </li>
      </ul>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import tcpBus from "@/components/js/utils/tcpBus";
import { eventBus } from '@/components/js/utils/eventBus';
import { safeParseMessage } from "@/components/js/tools";
const { t, locale } = useI18n()


const emit = defineEmits(['updateVulnSelection'])
//控制刷新按钮的加载状态
const isRefreshing = ref(false);
const syncToParent = () => {
  if (!selectedTemplate.value) return
  let finalHistory = []
  if (isEditedMode.value) {
    // 如果用户编辑过当前模板，则永远使用用户保存的最新规则
    finalHistory = editedSelectionHistory.value
  } else {
    // 如果没有编辑过（纯切换），则使用当前模板自带的规则
    finalHistory = selectedTemplate.value.VulnTemplateCalc?.SelectionHistory || []
  }

  emit('updateVulnSelection', {
    SelectionHistory: JSON.parse(JSON.stringify(finalHistory)),
    TemplateIde: selectedTemplateId.value
  })
}


// 严格对应后端时间戳字符串（如 "2026-06-21T15:47:26.6660093+08:00"）
type TimeString = string;
const isEditedMode = ref<boolean>(false) // 标记当前模板是否被用户手动编辑保存过
const editedSelectionHistory = ref<VulnSelectionHistory[]>([]) // 缓存用户在当前模板下编辑保存后的历史足迹

// 任务保存的模板标识（即用户之前扫描所用模板），编辑模式下需默认选中它
// 任务保存的模板标识：优先读取传入配置中的 Calc 结构
const savedTemplateIde = computed<string>(() => {
  return props.webTaskConf?.VulnTemplateCalc?.TemplateIde || props.webTaskConf?.TemplateIde || "";
});
// 任务保存的历史扫描规则（SelectionHistory），已删除模板的规则即来源于此
const savedSelectionHistory = computed<VulnSelectionHistory[]>(() => {

  const h = (props.webTaskConf as any)?.SelectionHistory
  return Array.isArray(h) ? h : []
})

//深度契合后端的漏洞模板规则计算内核
interface VulnTemplateCalc {
  TemplateIde: string;
  SearchKey: string;
  CalcVulnResult: string[];         // 固定模板模式下存放的已被确定的 VulnIde 数组
  SelectionHistory: VulnSelectionHistory[]; // 动态模板模式下存放的多维叠加历史足迹
}

// 完美的、与后端 Go 结构体镜像对齐的扫描模板接口
interface ScanTemplate {
  TemplateIde: string;       // 模板唯一标识 (如 "tpl-019ee926-...")
  Name: string;              // 模板名称
  Author: string;            // 创建作者
  Description: string;       // 详细描述
  Remark: string;            // 备注
  Reference: string;         // 参考链接
  CreateTime: TimeString;    // 创建时间
  UpdateTime: TimeString;    // 更新时间
  Level: string;             // 模板综合危险等级 (如 "high", "medium", "critical")
  VulnType: string;          // 模板分类标签 (如 t('common.webAppSec'), t('common.internetEdgeVuln'))
  VulnTotal: number;         // 当前生效的漏洞计数
  CriticalTotal: number;//严重级别漏洞数量
  HighTotal: number;   //高危级别漏洞数量
  MediumTotal: number;    //中危级别漏洞数量
  LowTotal: number;         //低危级别漏洞数量
  IsFixed: boolean;          // 核心切换：true 为固定模板（直读结果集），false 为动态模板（动态跑规则）
  IsDeleted?: boolean;       // 前端标记：该模板已被删除（占位模板），仅可查看历史扫描规则，不可编辑
  VulnTemplateCalc: VulnTemplateCalc; // 🛠️ 纠正：后端这是一个包含历史和结果集的对象，而非漏洞单项数组

  // ==================== 💡 前端业务层扩展辅助字段 ====================
  vulns?: any[];             // 用于保留前端局部表格里渲染出的单页漏洞缓存列表
}

// 深度契合后端多维快照历史项的数据解构
interface VulnSelectionHistory {
  SearchKey: string;
  SelectAll: boolean;
  IsScopeTemplateOnly: boolean;
  AddVulnArr: string[];
  SubVulnArr: string[];
  AddVulnMap?: Record<string, any>;
  SubVulnMap?: Record<string, any>;
  IsGlobalAdjustment?: boolean;
}

const modalVulnsList = ref<any[]>([])  // 如果有具体漏洞的 Type，可以把 any[] 换成你的漏洞接口
// 全局最终消费的判定原子（Key 为 VulnIde，Value 为完整的漏洞对象拷贝）
const globalCheckedMap = ref<Map<string, any>>(new Map())
const selectionHistory = ref<VulnSelectionHistory[]>([])
const currentHistoryIndex = ref<number>(0)
const inputSearchKey = ref<string>('') // 解耦输入框变量
// 动态拿到当前聚焦处于哪一层检索词的快照上

// 核心引入：仅记录用户“手动点击”的覆盖动作 (Key: VulnIde, Value: boolean)
// true 代表用户在某一页强行勾选了它；false 代表用户强行取消了它
const userOverrideMap = ref<Map<string, boolean>>(new Map())
const activeHistory = computed(() => {
  if (selectionHistory.value.length === 0) {
    initDefaultSnapshot()
  }
  return selectionHistory.value[currentHistoryIndex.value]
})

let unsubscribeTcp: any = null

const localTemplates     = ref<ScanTemplate[]>([])
const templateSearchText = ref<string>('')
const currentView        = ref<'card' | 'list'>('card')
const selectedTemplateId = ref<string>('')
const showVulnModal      = ref<boolean>(false)
const isMaximized        = ref<boolean>(false)
const previewingTemplate = ref<ScanTemplate | null>(null)
const searchText         = ref<string>('')
const props = defineProps<{
  webTaskConf: any
}>()

// 分页与条数控制
const modalCurrentPage   = ref<number>(1)
const modalPageSize      = ref<number>(20)// 默认每页20条
const modalTotalItems  = ref<number>(0)
const modalTotalPages  = ref<number>(1)  // 换成标准的 ref 承载

// 专门用来在当前 Task 生命周里维护 模板 -> 规则足迹 的映射表
// 键名格式: `${TaskIde || 'default'}_${TemplateIde}`
const taskTemplateHistoryMap = ref<Map<string, VulnSelectionHistory[]>>(new Map());
const templateOriginalHistoryMap = ref<Map<string, VulnSelectionHistory[]>>(new Map())
// 记录当前任务的 TaskIde，可以从 props 的 webTaskConf 中取，或者由后端包下发更新
const currentTaskIde = computed(() => props.webTaskConf?.TaskIde || "");

// 弹窗只读标记：查看已删除模板的内部漏洞规则时，禁止任何勾选/编辑
const isReadonlyModal = ref<boolean>(false)
// 用户是否已手动切换过模板：一旦手动切换，不再自动强制选中"任务保存的模板"
const userManuallySelected = ref<boolean>(false)
// 记录最近一次已请求过模板列表的 TaskIde，避免重复拉取
let lastRequestedTaskIde = ''

// 可选的每页显示条数
const pageSizeOptions = [10, 20, 50, 100, 200, 500]
// 保存当前正在查看的模板固有的历史足迹与结果集
const currentTemplateCalcData = ref<{
  SelectionHistory: VulnSelectionHistory[];
  CalcVulnResult: string[];
  TemplateIde: string;
  SearchKey: string;
}>({
  SelectionHistory: [],
  CalcVulnResult: [],
  TemplateIde: '',
  SearchKey: '',
})

// ⚠️ 存 labelKey 而不是译文：这里若直接 t()，会在 setup 那一刻把译文固定住，切语言后
// 「漏洞唯一标识 / 漏洞名称 / …」列头不重译（真实缺陷：英文模式下仍是中文）。
// 译文由模板的 $t(field.labelKey) 现算；startResize 会改 field.width，故仍保持普通 ref。
const modalFields = ref([
  { key: 'VulnIde', labelKey: 'common.vulnUniqueId', width: '120px' },
  { key: 'name', labelKey: 'common.vulnName', width: '250px' },
  { key: 'verification', labelKey: 'VulnList.Field.VerifyStatus', width: '90px' },
  { key: 'Level', labelKey: 'VulnList.Field.VulnLevel', width: '95px' },
  { key: 'Enabled', labelKey: 'common.status', width: '75px' },
  { key: 'pocArray', labelKey: 'common.pocRuleCount', width: '85px' }
])

const contextMenu        = ref({ show: false, x: 0, y: 0 })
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

// 绝对安全的刷新函数：利用纯状态控制，不堵塞 TCP 时序
async function handleRefreshList() {
  if (isRefreshing.value) return;

  // 1. 瞬间激活刷新状态（由于 HTML 上加了 v-if，此时老表格会啪的一下瞬间消失！）
  isRefreshing.value = true;
  try {
    // 2. 正常触发你的 TCP 或者本地拉取逻辑
    await LoadVulnList(
        modalCurrentPage.value,
        inputSearchKey.value,
        previewingTemplate.value?.TemplateIde
    );
  } catch (error) {
    console.error("刷新失败:", error);
  }

  // 3. 强行留出 350 毫秒的空白视觉洗牌期，随后关闭状态，让新表格带着新数据啪地一下弹出来
  setTimeout(() => {
    isRefreshing.value = false;
  }, 300);
}

function initDefaultSnapshot() {
  selectionHistory.value = [{
    SelectAll: false,
    AddVulnArr: [],
    SubVulnArr: [],
    SearchKey: '',
    IsScopeTemplateOnly: true // 锁定当前模板
  }]
  currentHistoryIndex.value = 0
  inputSearchKey.value = ''
}
// 用户点击已存在的历史过滤足迹，进行视角切换
function switchHistoryActive(index: number) {
  currentHistoryIndex.value = index
  inputSearchKey.value = selectionHistory.value[index].SearchKey
  // 触发一次后端查询，拉回当个过滤词下的那一页数据
  if (previewingTemplate.value) {
    LoadVulnList(1, inputSearchKey.value, previewingTemplate.value.TemplateIde)
  }
}

//  发起新的检索处理
function handleNewSearchTrigger() {
  const targetKey = inputSearchKey.value.trim();
  if (!previewingTemplate.value) return;

  //搜索时，我们直接去后端拉取数据，绝不往历史规则链里 push 空气袋！
  // 这样用户的 selectionHistory 就会非常干净
  LoadVulnList(1, targetKey, previewingTemplate.value.TemplateIde);

  // 联动视图：让当前历史索引指向一个虚拟的、或者保留当前的展示（取决于你的标签页渲染）
  // 如果你的标签页是基于 selectionHistory 渲染的，建议看下方的方案
}

// 剔除某一次的搜索历史
function removeHistorySnapshot(index: number) {
  selectionHistory.value.splice(index, 1);
  //核心熔断：如果删完之后，剩下的历史链全部沦为了“四空”空气袋，或者直接空了
  selectionHistory.value = cleanSelectionHistory(selectionHistory.value);
  if (selectionHistory.value.length === 0) {
    initDefaultSnapshot(); // 强行回滚到标准的干净全选初始快照
  }

  if (currentHistoryIndex.value >= selectionHistory.value.length) {
    currentHistoryIndex.value = selectionHistory.value.length - 1;
  }

  inputSearchKey.value = activeHistory.value.SearchKey;
  if (previewingTemplate.value) {
    LoadVulnList(1, activeHistory.value.SearchKey, previewingTemplate.value.TemplateIde);
  }
}

//增加统一判断函数
// 核心业务函数：极简判定。完全信任后端单条下发的 Checked + 本地用户即时微调覆盖
function isVulnSelected(vuln: any): boolean {
  if (!vuln) return false;
  const vulnIde = typeof vuln === 'object' ? vuln.VulnIde : vuln;
  if (!vulnIde) return false;

  // 这样能确保用户点击 Checkbox 时，UI 能够瞬间、稳定地呈现勾选或取消状态
  if (userOverrideMap.value.has(vulnIde)) {
    return userOverrideMap.value.get(vulnIde) === true;
  }

  // 如果后端返回过全选计算结果集（固定模板等兜底场景）
  if (currentTemplateCalcData.value?.CalcVulnResult && currentTemplateCalcData.value.CalcVulnResult.length > 0) {
    return currentTemplateCalcData.value.CalcVulnResult.includes(vulnIde);
  }

  // 真理来源。直接读取后端随分页列表 NewWebTaskGetVulnList 物理下发的 Checked 状态
  if (typeof vuln === 'object' && vuln.originalChecked !== undefined) {
    return vuln.originalChecked;
  }

  return false;
}

/**
 * layerArrLen 规则层数组长度的安全带。
 *
 * 为什么不能直接写 `history.AddVulnArr.length`（2026-10-19，用户报障）：
 *   控制器侧 `conf.VulnSelectionHistory` 的 AddVulnArr/SubVulnArr 没有 `omitempty`，
 *   内置种子模版历史上把这两个字段留成 nil 切片 → 落库/下发是 `"AddVulnArr":null`；
 *   模板里对它取 `.length` 会在**渲染期**抛 TypeError，整个面板直接白屏
 *   （表现：打开「查看内部漏洞规则」白屏，之后整块「任务设置2」也一直空白）。
 *   控制器侧已修（3.686：写入侧给空切片 + 读取侧规范 nil），这里再兜一层：
 *   任何来源的脏数据都不该把界面打成白屏。
 */
function layerArrLen(arr: unknown): number {
  return Array.isArray(arr) ? arr.length : 0;
}

/**
 *  核心规则清洗器：剔除前端交互中产生的无意义“空气袋”规则组
 */
function cleanSelectionHistory(historyList: VulnSelectionHistory[]): VulnSelectionHistory[] {
  if (!Array.isArray(historyList)) return [];

  return historyList.filter(layer => {
    const hasSearchKey = !!layer.SearchKey?.trim();
    const hasAdd = layer.AddVulnArr && layer.AddVulnArr.length > 0;
    const hasSub = layer.SubVulnArr && layer.SubVulnArr.length > 0;

    //  如果：没有搜索词、没有开启全选、且黑白名单全部为空
    if (!hasSearchKey && !layer.SelectAll && !hasAdd && !hasSub) {
      console.warn("⚠️ 拦截并清洗掉无意义的空气袋规则图层:", JSON.stringify(layer));
      return false; // 坚决剔除
    }
    return true; // 有效规则，保留
  });
}

//  鼠标点击 Checkbox 或整行：真正的单选、反选切换
async function toggleSelectVuln(vuln: any): Promise<void> {
  if (isReadonlyModal.value) return;
  if (!vuln || !previewingTemplate.value) return;

  const item = typeof vuln === 'object' ? vuln : modalVulnsList.value.find(v => v.VulnIde === vuln);
  if (!item || !item.VulnIde) return;

  const currentlyChecked = isVulnSelected(item);
  const nextChecked = !currentlyChecked;
  userOverrideMap.value.set(item.VulnIde, nextChecked);
  item.Checked = nextChecked;
  const id = item.VulnIde;
  const currentSearchKey = inputSearchKey.value.trim(); // 拿到当前用户眼前的检索词

  //  关键修复：去历史链里找，有没有完全匹配当前搜索词、且属于用户操作的规则层
  let layer = selectionHistory.value.find(h => h.SearchKey === currentSearchKey && h.IsGlobalAdjustment === true);

  if (!layer) {
    console.log(`发现用户在检索词 [${currentSearchKey}] 下首次引发状态变更，正式建立规则图层`);

    layer = {
      SelectAll: false,          // 默认为 false，走白名单 Add 逻辑；如果右键全选则为 true
      AddVulnArr: [],
      SubVulnArr: [],
      SearchKey: currentSearchKey,
      IsScopeTemplateOnly: true,
      IsGlobalAdjustment: true
    };

    selectionHistory.value.push(layer);
    currentHistoryIndex.value = selectionHistory.value.length - 1;
  }

  // 此时的 layer 已经是属于当前搜索词的实质规则层了
  if (layer.SelectAll) {
    if (nextChecked) {
      layer.SubVulnArr = layer.SubVulnArr.filter(x => x !== id);
    } else {
      if (!layer.SubVulnArr.includes(id)) layer.SubVulnArr.push(id);
    }
  } else {
    if (nextChecked) {
      if (!layer.AddVulnArr.includes(id)) layer.AddVulnArr.push(id);
    } else {
      layer.AddVulnArr = layer.AddVulnArr.filter(x => x !== id);
    }
  }

  // 状态写回、实时计算数量
  isEditedMode.value = true;
  if (previewingTemplate.value.VulnTemplateCalc) {
    previewingTemplate.value.VulnTemplateCalc.SelectionHistory = cleanSelectionHistory(selectionHistory.value);
  }

  await calcVulnCount(currentSearchKey);
}

//计算漏洞数量
async function calcVulnCount(SearchKey:string){
  // 清洗空气袋后上报实时计算
  const cleanedHistory = cleanSelectionHistory(selectionHistory.value);
  const payload = {
    CommandA: "calcWebScanVuln",
    TaskIde: currentTaskIde.value,
    Data: {
      TemplateIde: previewingTemplate.value.TemplateIde,
      SelectionHistory: cleanedHistory,
      FinalSelectedIds: [],
      SearchKey: SearchKey || '' // 传递当前用户操作层真正的干净 SearchKey
    }
  };

  if (window.api?.TcpSend) {
    try {
      await window.api?.TcpSend("MainGui", "calcWebScanVuln", "", "", JSON.stringify(payload));
    } catch (error) {
      console.error("实时级联计算上报失败:", error);
    }
  }
}

//重置清空所有关键字
function clearAllSelections() {
  initDefaultSnapshot();
  userOverrideMap.value.clear(); // 清空用户覆盖操作
  if (previewingTemplate.value) {
    LoadVulnList(1, '', previewingTemplate.value.TemplateIde);
  }
  closeContextMenu();
}

// 修改打开模板的函数，打上“首载”标记
function openViewVulnModal(template: any) {
  previewingTemplate.value = template;
  // 已删除模板：仅可查看历史扫描漏洞规则，禁止任何勾选/编辑
  isReadonlyModal.value = template.IsDeleted === true;
  isMaximized.value = false;

    console.log("已删除模版操作:", isReadonlyModal.value,template.IsDeleted)
  //  核心防御：打死也不能继承上个模版的搜索状态！
  inputSearchKey.value = "";
  if (typeof searchText !== 'undefined') searchText.value = ""; // 界面双向绑定的临时检索值一起清空！

  const taskIde = currentTaskIde.value || "default";
  const cacheKey = `${taskIde}_${template.TemplateIde}`;

  let savedHistory: VulnSelectionHistory[] = [];
  if (taskTemplateHistoryMap.value.has(cacheKey)) {
    savedHistory = JSON.parse(JSON.stringify(taskTemplateHistoryMap.value.get(cacheKey)));
  } else if (template.VulnTemplateCalc?.SelectionHistory?.length > 0) {
    savedHistory = JSON.parse(JSON.stringify(template.VulnTemplateCalc.SelectionHistory));
  }

  if (savedHistory.length > 0) {
    selectionHistory.value = savedHistory;
    currentHistoryIndex.value = selectionHistory.value.length - 1;
  } else {
    // 基础干净无污染模版底层 (IsGlobalAdjustment: false)
    selectionHistory.value = [{
      SelectAll: true,
      AddVulnArr: [],
      SubVulnArr: [],
      SearchKey: '',
      IsScopeTemplateOnly: true,
      IsGlobalAdjustment: false
    }];
    currentHistoryIndex.value = 0;
  }

  userOverrideMap.value.clear();
  modalCurrentPage.value = 1;
  modalPageSize.value = 20;
  modalVulnsList.value = [];
  showVulnModal.value = true;

  LoadVulnList(1, "", template.TemplateIde);
}

//  还原到模板的原始状态（清除用户的所有手动勾选/取消覆盖，并同步刷新内外层数量）
async function resetToOriginalTemplate() {
  if (!previewingTemplate.value) return
  const cacheKey = `${currentTaskIde.value || "default"}_${previewingTemplate.value.TemplateIde}`
  const originalBackup = JSON.parse(JSON.stringify(templateOriginalHistoryMap.value.get(cacheKey) || []))
  selectionHistory.value = originalBackup
  currentHistoryIndex.value = 0
  userOverrideMap.value.clear()
  isEditedMode.value = false
  editedSelectionHistory.value = []
  previewingTemplate.value.VulnTemplateCalc.SelectionHistory = JSON.parse(JSON.stringify(originalBackup))

  syncToParent()
  await calcVulnCount("")
  await LoadVulnList(1, "", previewingTemplate.value.TemplateIde)
}


// 保存同步
async function saveVulnSelection() {
  if (!previewingTemplate.value) return;
  const taskIde = currentTaskIde.value || "default";
  const templateIde = previewingTemplate.value.TemplateIde;
  const cacheKey = `${taskIde}_${templateIde}`;
  //清洗步骤：过滤掉没用的空气图层
  const cleanedHistory = cleanSelectionHistory(selectionHistory.value);
  // 如果洗完发现连一个底座规则都没了，原地补一个标准的基础全选模版底层
  if (cleanedHistory.length === 0) {
    cleanedHistory.push({
      SelectAll: true,
      AddVulnArr: [],
      SubVulnArr: [],
      SearchKey: '',
      IsScopeTemplateOnly: true,
      IsGlobalAdjustment: false
    });
  }

  // 重新把干净的历史写回内存与外层对象
  selectionHistory.value = cleanedHistory;
  taskTemplateHistoryMap.value.set(cacheKey, cleanedHistory);
  if (previewingTemplate.value.VulnTemplateCalc) {
    previewingTemplate.value.VulnTemplateCalc.SelectionHistory = cleanedHistory;
  }

  const finalSelectedIds = Array.from(globalCheckedMap.value.keys());
  const payload = {
    CommandA: "calcWebScanVuln",
    TaskIde: currentTaskIde.value,
    Data: {
      TemplateIde: templateIde,
      SelectionHistory: cleanedHistory, // 🚀 发送给后端的绝对是干净的规则
      FinalSelectedIds: finalSelectedIds,
      SearchKey: activeHistory.value?.SearchKey || ''
    }
  };

  isEditedMode.value = true;
  editedSelectionHistory.value = cleanedHistory;
  syncToParent();
  showVulnModal.value = false;
  if (window.api?.TcpSend) {
    await window.api?.TcpSend("MainGui", "calcWebScanVuln", "", "", JSON.stringify(payload));
  }
}

watch(localTemplates, (newVal) => {
  if (newVal && newVal.length > 0) {
    //如果用户已经手动切换过了，坚决不重置用户的选择
    if (userManuallySelected.value) return;
    const targetIde = savedTemplateIde.value;
    if (targetIde) {
      // 1. 如果配置中指定了 TemplateIde，尝试进行注入（预防已被删除情况）并选中
      ensureDeletedTemplate();
      const exists = newVal.some(t => t.TemplateIde === targetIde);
      if (exists) {
        selectedTemplateId.value = targetIde;
        isEditedMode.value = false;
        editedSelectionHistory.value = [];
        syncToParent();
      }
    } else {
      // 2. 如果配置中 TemplateIde 是空值，则无条件默认选中第一个
      selectedTemplateId.value = newVal[0].TemplateIde;
      isEditedMode.value = false;
      syncToParent();
    }
  }
}, { immediate: true });
// 监听 ID 变更确保驱动
watch(selectedTemplateId, () => {
  syncToParent()
})

// 任务保存的模板标识到达后（NewWebTaskConfig 推送），若用户尚未手动切换，则默认选中它
watch(savedTemplateIde, (newIde) => {
  if (newIde) applySavedTemplateSelection()
})

// 任务切换/加载时：重置手动切换标记，并主动拉取最新模板列表，以便检测到已被删除的模板
watch(currentTaskIde, (newIde) => {
  userManuallySelected.value = false
  if (newIde && newIde !== lastRequestedTaskIde) {
    lastRequestedTaskIde = newIde
    requestVulnTemplateList()
  }
})

// 切语言后重新拉取模板列表（2026-10-14）：内置「全量漏洞模版」的名称/描述由控制器
// 按当前语言下发（见 CLAUDE.md 3.621），不重拉会停留在旧语言。
// 时序安全：主进程先发 ChangeLanguage 给控制器、再切渲染层 locale，故本请求必排在它之后。
watch(locale, () => { void requestVulnTemplateList() })

// 向后端获取分页数据
// 向后端获取分页数据：每次获取列表，都把前端最新的多维规则链条打包传过去
async function LoadVulnList(page: number, keyword: string, TemplateId: string) {
  modalCurrentPage.value = page;
console.log("props.webTaskConf 数据值:",props.webTaskConf)
  const result = {
    CommandA: "NewWebTaskGetVulnList",
    TaskIde: currentTaskIde.value,
    Data: {
      Page: page,
      PageSize: modalPageSize.value,
      Search: keyword ?? "",
      TemplateId: TemplateId,
      // `?.` 不可省（2026-10-19）：任务配置里没有 VulnTemplateCalc 时（老任务/异常配置），
      // 原来这一行会抛 TypeError —— 「查看内部漏洞规则」点下去就白屏的直接触发点之一。
      CalcVulnResult: props.webTaskConf?.VulnTemplateCalc?.CalcVulnResult || [],
      SelectionHistory: selectionHistory.value || [], // 发送真正干净的规则链
      UserOverrideMap: Object.fromEntries(userOverrideMap.value) // 实时覆盖映射
    }
  };

  if (window.api?.TcpSend) {
    await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result));
  }
}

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

const selectedTemplate = computed(() => localTemplates.value.find((t) => t.TemplateIde === selectedTemplateId.value) || null)
const filteredTemplates = computed(() => {
  const list = localTemplates.value || []
  if (!templateSearchText.value.trim()) return list
  const q = templateSearchText.value.toLowerCase()
  return list.filter((t) => t.Name?.toLowerCase().includes(q) || t.TemplateIde?.toLowerCase().includes(q))
})

function selectTemplate(template: any) {
  if (selectedTemplateId.value === template.TemplateIde) return
  // 用户主动切换模板，标记后不再自动强制选中"任务保存的模板"
  userManuallySelected.value = true
  selectedTemplateId.value = template.TemplateIde

  // 核心：换了新模板，立刻重置编辑锁，以新模板的默认规则为最新
  isEditedMode.value = false
  editedSelectionHistory.value = []
  // 立即同步给父组件
  syncToParent()
}

// ==================== 已删除模板占位与编辑模式默认选中（实现） ====================
// 主动向后端请求最新漏洞模板列表，确保能检测到"已被删除"的模板
async function requestVulnTemplateList() {
  const result = {
    CommandA: 'newWebTaskGetVulnTemplateList',
    Data: {
      Search: templateSearchText.value,
      TaskIde: props.webTaskConf.TaskIde
    }
  }
  if (window.api?.TcpSend) {
    try {
      await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    } catch (e) {
      console.error('请求漏洞模板列表失败:', e)
    }
  }
}

// 将函数定位变更为：针对已删除模板的内存影子同步与备份
function ensureDeletedTemplate(): ScanTemplate | null {
  const savedIde = savedTemplateIde.value
  if (!savedIde) return null

  //直接从后端下发的 localTemplates 中寻找对应的模板对象（不管是正常的还是已被删除的）
  const matchedTpl = localTemplates.value.find(t => t.TemplateIde === savedIde)
  if (!matchedTpl) return null

  //：如果后端标记了这个模板是已被删除的占位模板，前端接管它的历史足迹备份
  if (matchedTpl.IsDeleted === true) {
    const taskIde = currentTaskIde.value || 'default'
    const cacheKey = `${taskIde}_${savedIde}`

    // 优先取后端随模板发过来的 SelectionHistory，若没有则退化读取任务配置里的快照
    const history = JSON.parse(
        JSON.stringify(matchedTpl.VulnTemplateCalc?.SelectionHistory || savedSelectionHistory.value || [])
    ) as VulnSelectionHistory[]

    // 3. 稳固塞入前端的运行期缓存 Map，保证点击“查看内部漏洞规则”弹窗能立刻逆向解析规则
    if (!taskTemplateHistoryMap.value.has(cacheKey)) {
      taskTemplateHistoryMap.value.set(cacheKey, JSON.parse(JSON.stringify(history)))
    }
    if (!templateOriginalHistoryMap.value.has(cacheKey)) {
      templateOriginalHistoryMap.value.set(cacheKey, JSON.parse(JSON.stringify(history)))
    }
  }

  return matchedTpl
}

// 编辑模式：精准应用保存的模板，若无保存则自动退化至首项
function applySavedTemplateSelection() {
  if (userManuallySelected.value) return;

  const savedIde = savedTemplateIde.value;

  if (savedIde) {
    ensureDeletedTemplate();
    const found = localTemplates.value.some(t => t.TemplateIde === savedIde);
    if (found && selectedTemplateId.value !== savedIde) {
      selectedTemplateId.value = savedIde;
      isEditedMode.value = false;
      editedSelectionHistory.value = [];
      syncToParent();
    }
  } else if (localTemplates.value.length > 0 && !selectedTemplateId.value) {
    // 兜底：无保存配置且当前未选任何模版，强行锁死第一个
    selectedTemplateId.value = localTemplates.value[0].TemplateIde;
    isEditedMode.value = false;
    syncToParent();
  }
}

function searchTemplates() {
  //modalCurrentPage.value = 1
  requestVulnTemplateList()
}
const startResize = (event: MouseEvent, field: any) => {
  const startX = event.pageX, startWidth = parseInt(field.width);
  const onMouseMove = (e: MouseEvent) => { field.width = `${Math.max(60, startWidth + (e.pageX - startX))}px` }
  const onMouseUp = () => { document.removeEventListener('mousemove', onMouseMove); document.removeEventListener('mouseup', onMouseUp) }
  document.addEventListener('mousemove', onMouseMove); document.addEventListener('mouseup', onMouseUp)
};
// 3. 右键菜单：全选当前搜索结果
// 修改右键菜单处理函数：支持全选与取消全选的自由切换
// 右键菜单：全选当前搜索结果 / 反全选
function triggerGlobalSelect(status: boolean) {
  if (!activeHistory.value || !previewingTemplate.value) return;

  let layer = activeHistory.value;

  // 如果右键尝试操作的是模板固有的规则层，同样需要熔断派生出用户的专属 IsGlobalAdjustment 层，避免直接篡改底色
  if (layer.IsGlobalAdjustment === false) {
    const newUserLayer: VulnSelectionHistory = {
      SelectAll: true,
      AddVulnArr: [],
      SubVulnArr: [],
      SearchKey: layer.SearchKey, // 继承当前搜索视图关键字
      IsScopeTemplateOnly: true,
      IsGlobalAdjustment: true
    };
    selectionHistory.value.push(newUserLayer);
    currentHistoryIndex.value = selectionHistory.value.length - 1;
    layer = selectionHistory.value[currentHistoryIndex.value];
  }

  if (layer.SelectAll && status === true) {
    // 触发反选转换：全选 -> 变取消全选
    layer.SelectAll = false;
    layer.AddVulnArr = [];
    layer.SubVulnArr = [];

    modalVulnsList.value.forEach(v => {
      userOverrideMap.value.set(v.VulnIde, false);
      v.Checked = false;
    });
    console.log("右键菜单：已触发【取消全选】，清空当前层勾选状态");
  } else {
    // 正常设定全选/清空
    layer.SelectAll = status;
    layer.AddVulnArr = [];
    layer.SubVulnArr = [];

    modalVulnsList.value.forEach(v => {
      userOverrideMap.value.set(v.VulnIde, status);
      v.Checked = status;
    });
    console.log(status ? "右键菜单：已触发【全选当前结果】" : "右键菜单：已触发【清空当前结果】");
  }

  //  核心补齐：在全选/取消全选状态发生实质改变时，立马去后端重新计算级联漏洞数量并刷新视图
  calcVulnCount(layer.SearchKey);

  // 关闭右键菜单
  closeContextMenu();
}

function triggerGlobalSelectA(status: boolean) {
  if (!activeHistory.value) return;

  //  核心改动：如果当前已经是全选状态，并且用户再次点击了“全选”（或者传入 status 为 false）
  // 那么我们就认为用户的真实意图是【取消全选】，将其彻底反转！
  if (activeHistory.value.SelectAll && status === true) {
    // 变成【取消全选】状态
    activeHistory.value.SelectAll = false;
    activeHistory.value.AddVulnArr = [];
    activeHistory.value.SubVulnArr = [];

    // 1. 同步清空当前页面的所有用户手动覆盖标记
    modalVulnsList.value.forEach(v => {
      userOverrideMap.value.set(v.VulnIde, false); // 强行打成未选中状态
      v.Checked = false;
    });

    console.log("右键菜单：已触发【取消全选】，清空当前层勾选状态");
  } else {
    // 变成【全选】状态
    activeHistory.value.SelectAll = status;
    activeHistory.value.AddVulnArr = [];
    activeHistory.value.SubVulnArr = [];

    // 2. 将当前页面上属于当前检索范围的所有漏洞，全部强行在用户覆盖区激活
    modalVulnsList.value.forEach(v => {
      if (status) {
        userOverrideMap.value.set(v.VulnIde, true);  // 强行勾选
        v.Checked = true;
      } else {
        userOverrideMap.value.set(v.VulnIde, false); // 强行取消
        v.Checked = false;
      }
    });

    console.log(status ? "右键菜单：已触发【全选当前结果】" : "右键菜单：已触发【清空当前结果】");
  }



  // 关闭右键菜单
  closeContextMenu();
}

function showContextMenu(e: MouseEvent) { contextMenu.value = { show: true, x: e.clientX, y: e.clientY } }
function closeContextMenu() { contextMenu.value.show = false }
async function modalPreviousPage() {
  if (modalCurrentPage.value > 1) {
    modalCurrentPage.value--
    await syncLoadCurrentPageData()
  }
}

// 下一页
async function modalNextPage() {
  if (modalCurrentPage.value < modalTotalPages.value) {
    modalCurrentPage.value++
    await syncLoadCurrentPageData()
  }
}

// 动态切换每页显示条数（10/20/50...）
async function handlePageSizeChange() {
  modalCurrentPage.value = 1 // 切换条数后，强制打回第 1 页
  await syncLoadCurrentPageData()
}

// 内部封装：联动当前检索词去拉取
async function syncLoadCurrentPageData() {
  if (!previewingTemplate.value) return
  // 必须读取当前 activeHistory 里的检索词，保证分页不丢失搜索状态
  const currentKey = activeHistory.value?.SearchKey || ''
  await LoadVulnList(modalCurrentPage.value, currentKey, previewingTemplate.value.TemplateIde)
}


function getTypeLabel(type: string): string { return { web: t('common.webApp'), system: t('common.systemVuln'), network: t('common.networkVuln'), mobile: t('common.platformMobile') }[type] || t('common.genericType') }
function getLevelLabel(Level: string): string { return { low: t('common.levelLowFull'), medium: t('common.levelMediumFull'), high: t('common.levelHighFull'), critical: t('common.levelCritical') }[Level] || Level }
function getVerifyLabel(val: string) { return { 'verified': t('common.verified'), 'unverified': t('common.unverified'), 'testing': t('common.testing') }[val] || t('common.verified') }

//获取漏洞列表
// 5. 获取并装载漏洞列表
// 核心接收函数：完美计算并保留默认全选与后期修改
function GetVulnList(msgData: any) {
  modalCurrentPage.value = msgData.Page || msgData.page || 1;
  modalPageSize.value    = msgData.PageSize || msgData.pageSize || 20;
  modalTotalItems.value  = msgData.Total || msgData.total || 0;
  modalTotalPages.value  = msgData.TotalPage || msgData.totalPage || 1;

  const rawData = msgData.data || msgData.Data || [];

  modalVulnsList.value = rawData.map((item: any, index: number) => {
    const cleanItem = {
      VulnIde: item.VulnIde || '',
      name:    item.Name || item.name || t('common.unknownRuleItem'),
      Level:   item.Level || item.level || 'low',
      verification: item.Verification || item.verification || 'unverified',
      Enabled: item.Enabled ?? true,
      pocArray: item.RequestConfigs || item.requestConfigs || [],
      Name: item.Name,
      Description: item.Description,
      CVEId: item.CVEId,
      Checked: item.Checked,
      // 悄悄保存一份后端送过来的初始 Checked 状态
      originalChecked: item.Checked
    };

    return {
      ...cleanItem,
      Id: (modalCurrentPage.value - 1) * modalPageSize.value + index + 1,

    };
  });
}


// 收到后端发来的模版
function GetVulnTemplateList(msgData: any) {
  const rawList = Array.isArray(msgData?.data ) ? msgData.data  : [];
  const TaskIde = msgData?.TaskIde;
  if (TaskIde) {
    if (TaskIde !== props.webTaskConf?.TaskIde) {
      console.warn(`拦截到错位数据：当前组件任务为 ${props.webTaskConf?.TaskIde}，但收到了任务 ${TaskIde} 的模板数据。`);
      return; // 坚决拦截
    }
  }

  const taskIde = currentTaskIde.value || "default";

  localTemplates.value = rawList.map((tpl: any, index: number): ScanTemplate => {
    const calc = tpl.VulnTemplateCalc || { TemplateIde: '', SearchKey: '', CalcVulnResult: [], SelectionHistory: [] };

    if (Array.isArray(calc.SelectionHistory)) {
      calc.SelectionHistory.forEach((h: any) => {
        h.IsGlobalAdjustment = false; // 确认为模版自带固有规则
      });
    }

    const cleanedTemplate: ScanTemplate = {
      TemplateIde: tpl.TemplateIde || `tpl-fallback-${index}`,
      Name:        tpl.Name || t('VLP.Default.UnnamedTemplate'),
      Author:      tpl.Author || t('common.unknownAuthor'),
      Description: tpl.Description || t('common.noDescription'),
      Remark:      tpl.Remark || '',
      Reference:   tpl.Reference || '',
      CreateTime:  tpl.CreateTime || '',
      UpdateTime:  tpl.UpdateTime || '',
      Level:       tpl.Level || 'low',
      VulnType:    tpl.VulnType || '通用安全',   // 协议值：漏洞模板类型名，控制器按此匹配，切语言也不得翻译（勿当漏翻补 t()）
      VulnTotal:   tpl.VulnTotal ?? 0,
      CriticalTotal:tpl.CriticalTotal ?? 0,
      HighTotal:    tpl.HighTotal ?? 0,
      MediumTotal:  tpl.MediumTotal ?? 0,
      LowTotal:     tpl.LowTotal ?? 0,
      IsFixed:     tpl.IsFixed ?? false,
      IsDeleted:  tpl.IsDeleted ?? false,
      VulnTemplateCalc: calc,
      vulns: tpl.vulns || []
    };

    // 收到全量模版的第一时间，立马将原始规则备份至 map，其他任何微调逻辑都不准去污染这个 Map
    // 此时的 TaskIde 绝对安全且等于当前组件所需的 TaskIde
    const validTaskIde = TaskIde || currentTaskIde.value || "default";
    // 下面所有用到 cacheKey 的地方都用这个稳定的 validTaskIde 驱动
    const cacheKey = `${validTaskIde}_${cleanedTemplate.TemplateIde}`;


    if (!taskTemplateHistoryMap.value.has(cacheKey)) {
      taskTemplateHistoryMap.value.set(cacheKey, JSON.parse(JSON.stringify(calc.SelectionHistory || [])));
    }

    return cleanedTemplate;
  });


  for (const tpl of msgData.data || []) {
    // 此时的 TaskIde 绝对安全且等于当前组件所需的 TaskIde
    const cacheKey = `${taskIde}_${tpl.TemplateIde}`;

    if (!templateOriginalHistoryMap.value.has(cacheKey)) {
      templateOriginalHistoryMap.value.set(
          cacheKey,
          JSON.parse(
              JSON.stringify(
                  tpl.VulnTemplateCalc?.SelectionHistory || []
              )
          )
      );

      console.log(" 创建模板黄金备份:", cacheKey);
    }
  }

  // 模板列表刷新后，重新评估编辑模式默认选中（含已删除模板占位注入）
  applySavedTemplateSelection()
}

function GetVulnTemplateListA(msgData: any) {
  const rawList = Array.isArray(msgData?.data) ? msgData.data : [];

  localTemplates.value = rawList.map((tpl: any, index: number): ScanTemplate => {
    //  精准提取后端带过来的规则计算数据
    const calc = tpl.VulnTemplateCalc || { TemplateIde: '', SearchKey: '', CalcVulnResult: [], SelectionHistory: [] };

    //  核心同步：如果后端带了固有规则，强制将固有的规则全部标记为 false
    if (Array.isArray(calc.SelectionHistory)) {
      calc.SelectionHistory.forEach((h: any) => {
        h.IsGlobalAdjustment = false; // 确认为模版自带固有规则
      });
    }

    return {
      TemplateIde: tpl.TemplateIde || `tpl-fallback-${index}`,
      Name:        tpl.Name || t('VLP.Default.UnnamedTemplate'),
      Author:      tpl.Author || t('common.unknownAuthor'),
      Description: tpl.Description || t('common.noDescription'),
      Remark:      tpl.Remark || '',
      Reference:   tpl.Reference || '',
      CreateTime:  tpl.CreateTime || '',
      UpdateTime:  tpl.UpdateTime || '',
      Level:       tpl.Level || 'low',
      VulnType:    tpl.VulnType || '通用安全',   // 协议值：漏洞模板类型名，控制器按此匹配，切语言也不得翻译（勿当漏翻补 t()）
      VulnTotal:   tpl.VulnTotal ?? 0,
      IsFixed:     tpl.IsFixed ?? false,
      VulnTemplateCalc: calc,
      vulns:       []
    } as any;
  });
}

// TCP 接收引擎：精确同步总条数 vulnTotal
function vuln_list_TcpOnReceiveGoData(): void {
  unsubscribeTcp = tcpBus.on('vuln_list', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      let strData = typeof data === 'string' ? data : new TextDecoder('utf-8').decode(new Uint8Array(data))
      const msg = safeParseMessage(strData)

      if (msg?.CommandA === 'newWebTaskGetVulnTemplateList' && Array.isArray(msg.Data?.data)) {
        GetVulnTemplateList(msg.Data)
      }

      if (msg?.CommandA === 'NewWebTaskVulnListData' && msg.Data) {
        GetVulnList(msg.Data)
        console.log("漏洞列表成功装载数据：", modalVulnsList.value.length, "条")

      }

      if (msg?.CommandA === 'CalcTaskVulnTemplateCount' && msg.Data) {
        // 不打印原始统计数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）

        const targetTemplateId = msg.Data.TemplateId;
        const newTotal = msg.Data.total ?? 0;

        // 在外层渲染列表（filteredTemplates 或原始列表）中精准揪出该模板，同步更新
        // 如果你有一个原始数据源比如 templatesList.value，最好也顺便遍历更新它
        if (Array.isArray(filteredTemplates.value)) {
          const matchedTpl = filteredTemplates.value.find(t => t.TemplateIde === targetTemplateId);
          if (matchedTpl) {
            matchedTpl.VulnTotal = newTotal;
            console.log(`成功同步外层卡片/列表 [${matchedTpl.Name}] 的 POC 数量为: ${newTotal}`);
          }
        }

        // 如果用户当前正开着这个模板的弹窗，原地把弹窗里的统计指标也刷新了
        if (previewingTemplate.value && previewingTemplate.value.TemplateIde === targetTemplateId) {
          previewingTemplate.value.VulnTotal = newTotal;

          // 同时联动更新弹窗分页或顶部提示栏绑定到的总条数变量（如 modalTotalItems）
          // 这样弹窗内的 "( 级联总消费: X 条 )" 也会瞬间同步变化！
          if (typeof modalTotalItems !== 'undefined') {
            modalTotalItems.value = newTotal;
          }
        }
      }


    } catch (err: any) {
      console.error("解析TCP漏洞列表数据失败:", err)
    }
  })
}


// 首屏补拉（2026-10-14，见 CLAUDE.md 3.624）：
// 本面板是 v-show 常驻挂载，onMounted 早于 App 注册 IPC 接收器；且原来只在
// 「任务切换（currentTaskIde 变化）」时才请求模版列表 —— **新建任务**（TaskIde 为空）
// 根本不会触发，模版下拉一直是空的，新用户连「全量漏洞模版」都选不到。
// 故：挂载即请求一次；IPC 接收器就绪后若仍是空列表再补一次（空列表才补，避免打断用户选择）。
function ensureTemplateListLoaded(): void {
  if (localTemplates.value.length === 0) {
    void requestVulnTemplateList()
  }
}

onMounted(() => {
  window.addEventListener('click', closeContextMenu, true);
  vuln_list_TcpOnReceiveGoData()
  syncToParent()
  eventBus.on('tcp-listeners-ready', ensureTemplateListLoaded)
  void requestVulnTemplateList()
})
onUnmounted(() => {
  window.removeEventListener('click', closeContextMenu, true);
  eventBus.off('tcp-listeners-ready', ensureTemplateListLoaded)
  if (unsubscribeTcp) unsubscribeTcp()
})

// TaskSettings2Tab.vue 的 <script setup> 中
defineExpose({ selectedTemplateId })

</script>

<style src="@/components/css/NewWebTask/TaskSettings2Tab.css" scoped></style>

