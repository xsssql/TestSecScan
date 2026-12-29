<!--文件名:VulnListPanel.vue-->
<template>
  <section class="vuln-list-panel-fill">

    <div v-if="isEditingTemplate" class="vuln-tpl-editing-alert-bar" :class="{ 'view-mode-bar': templateModalMode === 'view' }">
      <div class="alert-bar-left">
        <span class="editing-pulse-dot" :class="{ 'view-pulse-dot': templateModalMode === 'view' }"></span>
        <span class="alert-bar-text">
      <template v-if="templateModalMode === 'edit'">
        {{ $t('PathScan.Label.EditingTemplateShort') }}<strong class="highlight-template-name">{{ editingTemplateName || $t('VLP.Default.UnnamedTemplate') }}</strong>
      </template>
      <template v-else-if="templateModalMode === 'view'">
        {{ $t('VulnListPanel.Label.CurrentlyViewing') }}<strong class="highlight-template-name view-highlight">{{ editingTemplateName || $t('VLP.Default.UnnamedTemplate') }}</strong> {{ $t('Tree_Menu.Tree_Menu_vulnerabilityList') }}
      </template>
    </span>
        <button class="alert-bar-close-btn" :title="$t('VLP.Action.ExitTemplateScope')" @click="$emit('close-template-editing')">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
            <line x1="18" y1="6" x2="6" y2="18"></line>
            <line x1="6" y1="6" x2="18" y2="18"></line>
          </svg>
        </button>
      </div>

      <div v-if="templateModalMode === 'edit'" class="alert-bar-right">
        <label class="scope-checkbox-label" :title="$t('VLP.Hint.TemplateScope')">
          <input
              type="checkbox"
              :checked="IsScopeTemplateOnly"
              @change="$emit('update:IsScopeTemplateOnly', ($event.target as HTMLInputElement).checked)"
              class="vuln-list-checkbox style-scope-box"
          >
          <span class="scope-label-text">
        {{ $t('VLP.Label.ScopeWithValue', { scope: IsScopeTemplateOnly ? $t('VLP.Label.CurrentTemplateScope') : $t('VLP.Label.GlobalLibrary') }) }}
      </span>
        </label>
      </div>
    </div>

    <div v-if="activeRuleHistory.length > 0" class="vuln-active-rules-tags">
      <span class="tags-title">{{ $t('VLP.Label.ActiveFilters') }}</span>
      <div class="tags-wrapper">
        <div
            v-for="(snap, index) in activeRuleHistory"
            :key="snap.SearchKey + '_' + index"
            class="rule-tag-item"
        >
      <span class="tag-badge" :class="snap.SelectAll ? 'badge-all' : 'badge-pick'">
        {{ snap.SelectAll ? $t('common.selectAll') : $t('VLP.Label.SingleSelect') }}
      </span>
          <span class="tag-keyword">
        {{ snap.SearchKey === '' ? $t('VLP.Label.GlobalBaseline') : $t('VLP.Label.KeywordQuoted', { kw: snap.SearchKey }) }}
      </span>
          <span class="tag-detail-count">
        ( {{ snap.SelectAll ? layerArrLen(snap.SubVulnArr) + $t('VLP.Label.ItemsExcluded') : layerArrLen(snap.AddVulnArr) + $t('VLP.Label.ItemsAdded') }})
      </span>
          <button
              class="tag-remove-btn"
              :title="$t('VLP.Action.RemoveRule')"
              @click="$emit('remove-rule-layer', snap.SearchKey)"
          >
            &times;
          </button>
        </div>
      </div>
    </div>

    <div class="vuln-list-search-filter-section">
      <div class="vuln-list-search-box">
        <input v-model="localSearch" type="text" class="vuln-list-search-input vuln-list-search-input-full" :placeholder="$t('VLP.Ph.Search')" @keyup.enter="onSearch">
        <button @click="onSearch" class="vuln-list-btn vuln-list-btn-primary">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          {{ $t('common.search') }}
        </button>
        <!-- 扫描类别分段器（2026-10-24）：全部 / Web 漏洞模板 / 主机漏洞模板（控制器侧过滤） -->
        <div class="vuln-list-cat-seg">
          <button v-for="opt in scanCategoryOptions" :key="opt.value"
                  class="vuln-list-cat-btn" :class="{ active: (props.scanCategory ?? '') === opt.value }"
                  @click="$emit('set-scan-category', opt.value)">
            {{ $t(opt.labelKey) }}
          </button>
        </div>
        <div v-if="selectedCount > 0" class="vuln-list-batch-actions">
          <span class="vuln-list-selected-count">{{ $t('common.selectedCountN', { n: selectedCount }) }}</span>
          <button @click="$emit('batch-delete')" class="vuln-list-btn vuln-list-btn-danger">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
            {{ $t('VLP.Action.BatchDelete') }}
          </button>
          <button @click="$emit('batch-toggle-status')" class="vuln-list-btn vuln-list-btn-warning">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
            {{ $t('common.batchToggleStatus') }}
          </button>
          <!-- 批量签名 WASM：仅签名勾选中的 WASM 漏洞，非 WASM 自动跳过（控制器本地签名） -->
          <button @click="$emit('batch-sign-wasm')" class="vuln-list-btn vuln-list-btn-success">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2 3 14l5 2 2 5L22 3Z"/><path d="m8 16 3 3"/></svg>
            {{ $t('common.batchSignWasm') }}
          </button>
          <!-- 分享到 POC 市场（未登录时父组件弹登录框） -->
          <button @click="$emit('share-to-market')" class="vuln-list-btn vuln-list-btn-success">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m2 7 4.41-4.41A2 2 0 0 1 7.83 2h8.34a2 2 0 0 1 1.42.59L22 7"/><path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"/><path d="M15 22v-4a2 2 0 0 0-2-2h-2a2 2 0 0 0-2 2v4"/></svg>
            {{ $t('VulnList.Action.ShareToMarket') }}
          </button>
          <button @click="$emit('refresh-market')" class="vuln-list-btn">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>
            {{ $t('common.refreshMarketCompare') }}
          </button>
        </div>
      </div>
    </div>

    <div class="vuln-list-table-container">
      <table class="vuln-list-data-table" :style="{ width: tableWidth + 'px', minWidth: '100%' }">
        <!-- 列宽统一由 colgroup 控制（2026-12-16，用户需求：支持拖动调整列宽）；所有列（含固定列）均可拖动 -->
        <colgroup>
          <col :style="{ width: colWidthOfKey('check') + 'px' }" />
          <col :style="{ width: colWidthOfKey('id') + 'px' }" />
          <col :style="{ width: colWidthOfKey('type') + 'px' }" />
          <col :style="{ width: colWidthOfKey('vulnId') + 'px' }" />
          <col :style="{ width: colWidthOfKey('sign') + 'px' }" />
          <col :style="{ width: colWidthOfKey('market') + 'px' }" />
          <col v-for="field in selectedFields" :key="'col-' + field.key" :style="{ width: fieldColWidth(field) + 'px' }" />
          <col :style="{ width: colWidthOfKey('actions') + 'px' }" />
        </colgroup>
        <thead class="vuln-list-table-header">
        <tr>
          <th style="text-align: center;" class="draggable-th">
            <input type="checkbox"
                   :checked="isAllSelected"
                   @change="$emit('toggle-select-all')"
                   class="vuln-list-checkbox">
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'check')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <!-- ID：列表行号（控制器分页后由 GUI 按 页码/页大小 现算，仅用于定位，非持久化字段） -->
          <th style="text-align: center;" class="draggable-th">
            {{ $t('VLP.Field.Id') }}
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'id')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <th style="text-align: center;" class="draggable-th">
            {{ $t('VLP.Field.TemplateType') }}
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'type')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <!-- 漏洞ID：POC 真实唯一标识 VulnIde（落盘文件名 / 扫描分发 / 勾选与增删的键） -->
          <th style="text-align: center;" class="draggable-th">
            {{ $t('VLP.Field.VulnIde') }}
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'vulnId')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <th style="text-align: center;" class="draggable-th">
            {{ $t('VLP.Field.SignStatus') }}
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'sign')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <th style="text-align: center;" class="draggable-th">
            {{ $t('VLP.Tab.Market') }}
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'market')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
          <th v-for="field in selectedFields"
              :key="field.key"
              class="draggable-th">
            <div class="th-content">
              {{ field.labelKey ? $t(field.labelKey) : field.label }}
              <span class="resizer" @mousedown.stop.prevent="startResize($event, field)" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
            </div>
          </th>
          <th class="draggable-th">
            <div class="th-content th-content-actions">
              <span>{{ $t('common.actions') }}</span>
              <!-- 列显示配置（2026-11-07，用户需求）：点击勾选需要显示的列（默认全部显示） -->
              <button class="column-gear-btn" :title="$t('VulnList.Filter.GearTip')" @click.stop="$emit('open-filter')">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="3"/>
                  <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"/>
                </svg>
              </button>
            </div>
            <span class="resizer" @mousedown.stop.prevent="startResize($event, 'actions')" :title="$t('VulnList.Filter.DragColumnWidth')"></span>
          </th>
        </tr>
        </thead>
        <tbody class="vuln-list-table-body">
        <tr v-for="vuln in currentPageVulns" :key="vuln.VulnIde"
            class="vuln-list-table-row"
            :class="{ 'vuln-list-row-selected': selectedVuln?.VulnIde === vuln.VulnIde }"
            @click="$emit('select-vuln', vuln)"
            @contextmenu.prevent.stop="$emit('context-menu', $event, vuln)">
          <td @click.stop style="text-align: center;">
            <input type="checkbox"
                   :checked="isVulnSelected(vuln)"
                   @change="$emit('toggle-select-vuln', vuln.VulnIde)"
                   class="vuln-list-checkbox">
          </td>

          <!-- ID：行号（当前页内 1..N，跨页连续） -->
          <td @click.stop style="text-align: center;">
            <span class="vuln-list-row-id">{{ vuln.Id }}</span>
          </td>

          <td @click.stop style="text-align: center;">
            <span class="vuln-poc-type-capsule" :class="'vuln-poc-type-' + (vuln.PocType || 'yaml')">
              {{ (vuln.PocType || 'yaml').toUpperCase() }}
            </span>
          </td>

          <!-- 漏洞ID：真实 VulnIde，可复制（等宽字体 + 悬停提示完整值） -->
          <td @click.stop style="text-align: center;">
            <span class="vuln-list-vuln-ide" :title="vuln.VulnIde || ''">{{ vuln.VulnIde || '—' }}</span>
          </td>

          <td @click.stop style="text-align: center;">
            <span v-if="(vuln.PocType || 'yaml') !== 'wasm'" class="wasm-sign-chip wasm-sign-no_need">{{ $t('VulnWasm.Status.NoSignRequired') }}</span>
            <!-- 签名状态：verified 时按签名来源显示「官方/私有」标签（官方=市场公钥，私有=控制器公钥） -->
            <span v-else class="wasm-sign-chip"
                  :class="'wasm-sign-' + (vuln.SignStatus || 'unsigned') + ' ' + (vuln.SignStatus === 'verified' ? 'wasm-sign-' + (vuln.SignSource || 'private') : '')"
                  :title="signStatusTip(vuln.SignStatus, vuln.SignSource)">
              {{ signStatusText(vuln.SignStatus, vuln.SignSource) }}
            </span>
          </td>

          <!-- 市场状态：已上架/未上架 + VIP 标识 + 本地锁定 -->
          <td @click.stop style="text-align: center;">
            <div class="vuln-market-cell">
              <span v-if="vuln.Vip === 1" class="vip-badge" :title="$t('VLP.Label.VipPoc')">VIP</span>
              <span v-if="vuln.VipLocked" class="vip-lock" :title="$t('VLP.Hint.VipInactive')">&#128274;</span>
              <span class="market-chip" :class="'market-' + (marketStatuses[vuln.VulnIde]?.status || 'unknown')">
                {{ marketStatusText(marketStatuses[vuln.VulnIde]?.status) }}
              </span>
            </div>
          </td>

          <td v-for="field in selectedFields" :key="field.key">
            <!-- 模版分类（2026-10-25）：胶囊区分 主机漏洞模板 / Web 应用模板（原名称列内嵌徽章移到这里）。
                 胶囊文案用短 Badge 键（主机/Web，2026-10-27 用户要求）；Host/Web 完整文案保留给筛选下拉。 -->
            <template v-if="field.key === 'ScanCategory'">
              <span class="vuln-cat-badge"
                    :class="(vuln.ScanCategory || 'web') === 'host' ? 'vuln-cat-host' : 'vuln-cat-web'"
                    :title="(vuln.ScanCategory || 'web') === 'host' ? $t('VLP.Category.HostTip') : $t('VLP.Category.WebTip')">
                {{ (vuln.ScanCategory || 'web') === 'host' ? $t('VLP.Category.HostBadge') : $t('VLP.Category.WebBadge') }}
              </span>
            </template>
            <template v-else-if="field.key === 'Name'">
              <span class="vuln-list-name-text" :title="cellText(vuln, 'Name') || ''">{{ cellText(vuln, 'Name') || '—' }}</span>
            </template>
            <template v-else-if="field.key === 'Level'">
              <span class="vuln-badge-level" :class="'vuln-badge-' + vuln[field.key]">
                {{ getLevelLabel(vuln[field.key]) }}
              </span>
            </template>
            <template v-else-if="field.key === 'Verification'">
              <div class="verify-badge" :class="'verify-' + vuln[field.key]">
                <span class="verify-dot"></span>
                {{ getVerifyLabel(vuln[field.key]) }}
              </div>
            </template>
            <template v-else-if="field.key === 'Enabled'">
              <span :class="vuln.Enabled ? 'status-on' : 'status-off'">{{ vuln.Enabled ? $t('common.enabledState') : $t('common.disabledState') }}</span>
            </template>
            <template v-else-if="field.key === 'PocArray'">
              <span class="vuln-list-poc-count">{{ $t('common.pocCountN', { n: vuln[field.key]?.length || 0 }) }}</span>
            </template>
            <template v-else-if="field.key === 'WasmSourceLang'">
              <!-- 源码编程语言标签：go/rust/c/cpp（yaml 无源码语言，显示 —） -->
              <span v-if="vuln.WasmSourceLang" class="vuln-lang-tag">{{ langTag(vuln.WasmSourceLang) }}</span>
              <span v-else class="text-3">—</span>
            </template>
            <template v-else-if="field.key === 'Applicability'">
              <!-- 适用环境标签（2026-10-22）：Lang + Tech 摘要；两者都空 = 未标注（默认对所有站点生效） -->
              <span v-if="applicabilityUntagged(vuln)" class="vuln-tag-badge vuln-tag-untagged">{{ $t('VulnBasic.TagStatus.Untagged') }}</span>
              <template v-else>
                <span v-for="tag in applicabilityTags(vuln)" :key="tag"
                      class="vuln-tag-badge" :class="{ 'vuln-tag-tech': isTechTag(vuln, tag) }">{{ tag }}</span>
                <span v-if="applicabilityMore(vuln) > 0" class="vuln-tag-badge vuln-tag-more">+{{ applicabilityMore(vuln) }}</span>
              </template>
            </template>
            <template v-else>{{ cellText(vuln, field.key) }}</template>
          </td>
          <td @click.stop>
            <div class="vuln-list-action-buttons">
              <button @click="onEditVuln(vuln)" class="vuln-list-btn-icon vuln-list-btn-edit" :title="$t('common.edit')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
              </button>
              <button @click="$emit('delete-vuln', vuln.VulnIde)" class="vuln-list-btn-icon vuln-list-btn-del" :title="$t('common.delete')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
              </button>
            </div>
          </td>
        </tr>
        </tbody>
      </table>
    </div>

    <div class="vuln-list-pagination">
      <button @click="$emit('prev-page')" :disabled="currentPage <= 1" class="vuln-list-btn">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="15 18 9 12 15 6"/></svg>
        {{ $t('common.prevPage') }}
      </button>
      <span class="vuln-list-page-info">{{ $t('common.pageOfPagesPoc', { page: currentPage, total: totalPages, count: totalVuln }) }}</span>
      <button @click="$emit('next-page')" :disabled="currentPage >= totalPages" class="vuln-list-btn">
        {{ $t('common.nextPage') }}
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
      </button>
      <select :value="pageSize" @change="$emit('update:pageSize', Number(($event.target as HTMLSelectElement).value))" class="vuln-list-form-select">
        <option value="10">10</option>
        <option value="20">20</option>
        <option value="50">50</option>
        <option value="100">100</option>
        <option value="200">200</option>
        <option value="500">500</option>
      </select>
    </div>

    <!-- WASM 签名安全警告 -->
    <div v-if="wasmWarn.show" class="wasm-warn-mask" @click.self="wasmWarn.show = false">
      <div class="wasm-warn-modal" :class="'wasm-warn-' + wasmWarn.type">
        <div class="wasm-warn-icon">
          <svg width="30" height="30" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>
        </div>
        <h3>{{ wasmWarn.title }}</h3>
        <p>{{ wasmWarn.message }}</p>
        <div class="wasm-warn-actions">
          <button class="wasm-warn-btn wasm-warn-btn-cancel" @click="wasmWarn.show = false">{{ $t('common.cancel') }}</button>
          <button class="wasm-warn-btn wasm-warn-btn-proceed" @click="wasmWarnProceed">{{ $t('VLP.Confirm.KeepEditing') }}</button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, watch, computed } from 'vue'
import {$alert} from "@/components/js/utils/alert";
import { resolveVulnText } from '@/utils/vulnLang.ts'// 多语言 POC 取值工具（2026-09-27）


const { t, locale } = useI18n()

// 多语言单元格取值（2026-09-27 单文件多语言）：Name/Description/Solution 三个语言相关列
// 按当前界面语言从 Languages 语言块取值（缺失回退基准语言/顶层平面字段），
// 其余列原样展示。语言码经函数内现算 → 切换软件语言后表格即重译。
// 扫描类别分段选项（2026-10-24）：存 labelKey，模板里 $t() 才能跟随语言切换
const scanCategoryOptions = [
  { value: '',     labelKey: 'VLP.Category.All' },
  { value: 'web',  labelKey: 'VLP.Category.Web' },
  { value: 'host', labelKey: 'VLP.Category.Host' },
]

function cellText(vuln: any, key: string): any {
  const langKeys: Record<string, boolean> = { Name: true, Description: true, Solution: true }
  if (!langKeys[key]) return vuln?.[key]
  const resolved = resolveVulnText(vuln, String(locale.value || ''))
  return (resolved as any)[key] ?? vuln?.[key] ?? ''
}
interface Props {
  currentPageVulns: any[]
  isVulnSelected: (vulnIde:string)=>boolean
  selectedCount:number
  selectedVuln: any
  selectedFields: any[]
  isAllSelected: boolean
  currentPage: number
  totalPages: number
  totalVuln: number
  pageSize: number
  searchText: string
  templateModalMode?: string // 'edit' | 'view' | 'add'

  isEditingTemplate?: boolean      // 是否正在编辑模板
  editingTemplateName?: string     // 正在编辑的模板名称
  IsScopeTemplateOnly?: boolean    // 漏洞范围过滤开关：true为模板内，false为全局
  activeRuleHistory: any[]  // 接收父组件过滤后、只有 Touched === true 的生效规则队列
  marketStatuses: Record<string, any>  // 本地 POC 与市场对比结果（vulnIde → {status, ...}）
  scanCategory?: string  // 扫描类别过滤（2026-10-24）：''=全部 web/host；由父组件持有并随 GetVulnList 下发
}

const props = withDefaults(defineProps<Props>(), {
  selectedVuln: null,
  isAllSelected: false,
  searchText: '',
  isEditingTemplate: false,
  editingTemplateName: '',
  IsScopeTemplateOnly: true,       // 默认勾选，查模版内
  scanCategory: ''
})

const emit = defineEmits([
  'search', 'select-vuln', 'toggle-select-all', 'toggle-select-vuln', 'set-scan-category',
  'edit-vuln-inline', 'delete-vuln', 'batch-delete', 'batch-toggle-status',
  'batch-sign-wasm',
  'share-to-market', 'refresh-market',
  'open-filter', 'context-menu', 'prev-page', 'next-page', 'update:pageSize',
  'close-template-editing',        //通知父组件关闭编辑状态事件
  'update:IsScopeTemplateOnly',     // 双向绑定范围状态事件
  'remove-rule-layer'// 通知父组件剔除某个特定检索词规则图层的事件
])

const localSearch = ref<string>(props.searchText)
watch(() => props.searchText, (v: string) => { localSearch.value = v })

/**
 * layerArrLen 规则层数组长度的安全带。
 *
 * 为什么不能直接写 `snap.SubVulnArr.length`（2026-10-19，用户报障）：
 *   控制器 `conf.VulnSelectionHistory` 的两个数组字段没有 `omitempty`，内置种子模版历史上
 *   把它们留成 nil 切片 → 下发给 GUI 是 `"SubVulnArr":null`；模板里取 `.length` 会在
 *   **渲染期**抛 TypeError → 「POC模板列表 > 漏洞模版 > 查看」直接报错/面板空白。
 *   控制器侧已修（3.686），这里再兜一层：脏数据不该把界面打成白屏。
 */
function layerArrLen(arr: unknown): number {
  return Array.isArray(arr) ? arr.length : 0;
}

function onSearch() {
  emit('search', localSearch.value)

}

// ===== WASM 签名状态展示 =====
// verified 时按签名来源区分：official=官方（POC 市场公钥 TestSecScanPoc.pub 验证通过）、private=私有（控制器公钥 controller_ed25519.pub 验证通过）
// 文案键在函数体内现取（模板里调用 → 切语言即重译）；返回的是**展示文案**，不参与任何 === 判定。
function signStatusText(status?: string, source?: string): string {
  if (status === 'verified') return source === 'official' ? t('VulnList.Sign.SignOfficial') : t('VulnList.Sign.SignPrivate')
  return ({
    verified: t('VulnWasm.Status.SignVerified'),
    verify_failed: t('VulnWasm.Status.SignInvalid'),
    unsigned: t('VulnWasm.Status.Unsigned'),
    no_signature: t('VulnWasm.Status.NoSignRequired')
  } as any)[status || 'unsigned'] || status || t('VulnWasm.Status.UnsignedShort')
}
// 市场对比状态文案（published=已上架 / none=未上架 / unknown=未比对）
function marketStatusText(status?: string): string {
  return ({ published: t('VulnList.Market.Published'), none: t('VulnList.Market.None'), unknown: t('VulnList.Market.Unknown') } as any)[status || 'unknown'] || t('VulnList.Market.Unknown')
}

// 源码编程语言标签映射（go/rust/c/cpp → Go/Rust/C/C++）
function langTag(l?: string): string {
  if (!l) return '—'
  const m: Record<string, string> = { go: 'Go', tinygo: 'TinyGo', rust: 'Rust', c: 'C', cpp: 'C++', 'c++': 'C++' }
  return m[String(l).toLowerCase()] || String(l)
}
function signStatusTip(status?: string, source?: string): string {
  const tips: any = {
    verified: source === 'official'
      ? t('VulnList.Sign.TipOfficial')
      : t('VulnList.Sign.TipPrivate'),
    verify_failed: t('VulnList.Sign.TipVerifyFailed'),
    unsigned: t('VulnList.Sign.TipUnsigned'),
    no_signature: t('VulnList.Sign.TipNotRequired'),
  }
  return tips[status || 'unsigned'] || ''
}

// ===== WASM 安全警告（防恶意文件） =====
const wasmWarn = ref<{ show: boolean; type: 'danger' | 'warn'; title: string; message: string; vuln: any }>({ show: false, type: 'warn', title: '', message: '', vuln: null })

function onEditVuln(vuln: any): void {
  if ((vuln.PocType || 'yaml') !== 'wasm') {
    emit('edit-vuln-inline', vuln)
    return
  }
  const status = vuln.SignStatus || 'unsigned'
  if (status === 'verify_failed') {
    wasmWarn.value = {
      show: true, type: 'danger', vuln,
      title: t('VLP.Warn.SignInvalid'),
      message: t('VulnList.Warn.SignInvalidDetail', { name: vuln.Name || vuln.VulnIde }),
    }
  } else if (status === 'unsigned') {
    wasmWarn.value = {
      show: true, type: 'warn', vuln,
      title: t('VLP.Warn.MissingSignature'),
      message: t('VulnList.Warn.MissingSignDetail', { name: vuln.Name || vuln.VulnIde }),
    }
  } else {
    emit('edit-vuln-inline', vuln)
  }
}

function wasmWarnProceed(): void {
  const v = wasmWarn.value.vuln
  wasmWarn.value.show = false
  if (v) emit('edit-vuln-inline', v)
}

const getVerifyLabel = (val: string) => {
  const map: any = { 'verified': t('common.verified'), 'unverified': t('common.unverified'), 'testing': t('common.testing') }
  return map[val] || t('common.unknown')
}

// ── 列宽拖动（2026-12-16，用户需求）──────────────────────────────
// 所有列（固定列 + selectedFields 动态列 + 操作列）都通过 colgroup 显式宽度控制，
// 拖动时更新 colWidths 响应式表并落 localStorage（key 按列稳定标识，字段清单变更不串列）。
const COL_WIDTH_PREF_KEY = 'vulnList.colWidths'
const DEFAULT_COL_WIDTHS: Record<string, number> = {
  check: 50, id: 56, type: 84, vulnId: 150, sign: 110, market: 150, actions: 110,
}
const MIN_COL_WIDTH = 40
const MAX_COL_WIDTH = 2000
function loadColWidths(): Record<string, number> {
  const base: Record<string, number> = { ...DEFAULT_COL_WIDTHS }
  try {
    const raw = localStorage.getItem(COL_WIDTH_PREF_KEY)
    if (raw) {
      const saved = JSON.parse(raw)
      if (saved && typeof saved === 'object') {
        for (const k of Object.keys(saved)) {
          const n = Number((saved as any)[k])
          if (Number.isFinite(n) && n >= MIN_COL_WIDTH && n <= MAX_COL_WIDTH) base[k] = Math.round(n)
        }
      }
    }
  } catch { /* 存储不可用/脏数据忽略 */ }
  return base
}
const colWidths = ref<Record<string, number>>(loadColWidths())
function saveColWidths(): void {
  try { localStorage.setItem(COL_WIDTH_PREF_KEY, JSON.stringify(colWidths.value)) } catch { /* ignore */ }
}
function colWidthOfKey(key: string): number {
  const w = Number(colWidths.value[key])
  if (Number.isFinite(w) && w > 0) return w
  return DEFAULT_COL_WIDTHS[key] ?? 100
}
function fieldColWidth(field: any): number {
  const key = String(field?.key ?? '')
  if (key) {
    const w = Number(colWidths.value[key])
    if (Number.isFinite(w) && w > 0) return w
  }
  const fw = parseInt(field?.width, 10)
  return Number.isFinite(fw) && fw > 0 ? fw : 120
}
const tableWidth = computed<number>(() => {
  let total = colWidthOfKey('check') + colWidthOfKey('id') + colWidthOfKey('type') + colWidthOfKey('vulnId')
      + colWidthOfKey('sign') + colWidthOfKey('market') + colWidthOfKey('actions')
  for (const f of props.selectedFields || []) total += fieldColWidth(f)
  return total
})

let resizingKey = ''
let resizeStartX = 0
let resizeStartWidth = 0
const onResizeMove = (e: MouseEvent) => {
  if (!resizingKey) return
  const raw = resizeStartWidth + (e.clientX - resizeStartX)
  const w = Math.max(MIN_COL_WIDTH, Math.min(MAX_COL_WIDTH, raw))
  colWidths.value[resizingKey] = Math.round(w)
}
const onResizeUp = () => {
  if (!resizingKey) return
  resizingKey = ''
  document.removeEventListener('mousemove', onResizeMove)
  document.removeEventListener('mouseup', onResizeUp)
  document.body.style.cursor = ''
  saveColWidths()
}
function startResize(event: MouseEvent, fieldOrKey: any): void {
  const key = typeof fieldOrKey === 'string' ? fieldOrKey : String(fieldOrKey?.key ?? '')
  if (!key) return
  resizingKey = key
  resizeStartX = event.clientX
  resizeStartWidth = typeof fieldOrKey === 'string'
      ? colWidthOfKey(fieldOrKey)
      : fieldColWidth(fieldOrKey)
  document.addEventListener('mousemove', onResizeMove)
  document.addEventListener('mouseup', onResizeUp)
  document.body.style.cursor = 'col-resize'
}

function getLevelLabel(level: string) {
  return { low: t('common.levelLowFull'), medium: t('common.levelMediumFull'), high: t('common.levelHighFull'), critical: t('common.levelCritical') }[level] || level
}

// ── 适用环境列（2026-10-22）────────────────────────────────────────
function applicabilityUntagged(vuln: any): boolean {
  return !(Array.isArray(vuln?.Lang) && vuln.Lang.length) && !(Array.isArray(vuln?.Tech) && vuln.Tech.length)
}
function applicabilityTags(vuln: any): string[] {
  const langs = Array.isArray(vuln?.Lang) ? vuln.Lang.map((x: any) => String(x)) : []
  const techs = Array.isArray(vuln?.Tech) ? vuln.Tech.map((x: any) => String(x)) : []
  return [...langs, ...techs].filter(Boolean).slice(0, 3)
}
function applicabilityMore(vuln: any): number {
  const total = (Array.isArray(vuln?.Lang) ? vuln.Lang.length : 0) + (Array.isArray(vuln?.Tech) ? vuln.Tech.length : 0)
  return Math.max(0, total - 3)
}
function isTechTag(vuln: any, tag: string): boolean {
  return Array.isArray(vuln?.Tech) && vuln.Tech.includes(tag)
}
</script>

<style src="@/components/css/VulnList/VulnListPanel.css" scoped></style>
