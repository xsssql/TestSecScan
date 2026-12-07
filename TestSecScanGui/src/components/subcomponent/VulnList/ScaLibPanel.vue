<template>
  <section class="scalib-panel">
    <!-- 统计头：库规模 + 同步状态 + 同步入口 -->
    <div class="scalib-stat-bar">
      <div class="scalib-stat-item">
        <span class="scalib-stat-num">{{ status.compCount }}</span>
        <span class="scalib-stat-label">{{ $t('VulnList.Sca.Stat.Components') }}</span>
      </div>
      <div class="scalib-stat-item">
        <span class="scalib-stat-num">{{ status.vulnCount }}</span>
        <span class="scalib-stat-label">{{ $t('VulnList.Sca.Stat.Vulns') }}</span>
      </div>
      <div class="scalib-stat-item scalib-stat-disabled">
        <span class="scalib-stat-num">{{ disabledLocalCount }}</span>
        <span class="scalib-stat-label">{{ $t('VulnList.Sca.Stat.Disabled') }}</span>
      </div>
      <div class="scalib-stat-item scalib-stat-wide">
        <span class="scalib-stat-sync-text" :title="status.lastError || ''">
          <span class="scalib-sync-dot" :class="{ 'is-syncing': status.syncing }"></span>
          {{ lastSyncText }}
        </span>
      </div>
      <div class="scalib-stat-actions">
        <button class="vuln-list-btn vuln-list-btn-primary" :disabled="status.syncing" @click="triggerSync('incr')"
                :title="$t('VulnList.Sca.SyncIncrTip')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/></svg>
          {{ $t('VulnList.Sca.SyncIncr') }}
        </button>
        <button class="vuln-list-btn vuln-list-btn-secondary scalib-btn-full" :disabled="status.syncing" @click="triggerSync('full')"
                :title="$t('VulnList.Sca.SyncFullTip')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/></svg>
          {{ status.syncing && status.syncMode === 'full' ? $t('VulnList.Sca.Syncing') : $t('VulnList.Sca.SyncFull') }}
        </button>
      </div>
    </div>

    <!-- 开关未开启提示：库保留可看可管，但不再每日自动同步 -->
    <div v-if="!status.enabled" class="scalib-off-hint">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
      {{ $t('VulnList.Sca.OffHint') }}
    </div>

    <!-- 工具行：搜索 + 生态/状态过滤 -->
    <div class="scalib-toolbar">
      <input v-model="searchText" type="text" class="scalib-input scalib-input-search"
             :placeholder="$t('VulnList.Sca.SearchPh')" @keyup.enter="onSearch">
      <select v-model="ecoFilter" class="scalib-input scalib-input-select" @change="onFilterChange">
        <option value="">{{ $t('VulnList.Sca.EcoAll') }}</option>
        <option v-for="e in ecosystems" :key="e" :value="e">{{ e }}</option>
      </select>
      <select v-model="statusFilter" class="scalib-input scalib-input-select" @change="onFilterChange">
        <option value="all">{{ $t('VulnList.Sca.StatusAll') }}</option>
        <option value="enabled">{{ $t('common.enabled') }}</option>
        <option value="disabled">{{ $t('common.disabled') }}</option>
        <option value="overridden">{{ $t('VulnList.Sca.StatusOverridden') }}</option>
      </select>
      <button class="vuln-list-btn vuln-list-btn-primary" @click="onSearch">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('common.search') }}
      </button>
    </div>

    <!-- 同步进度条（2026-10-29；2026-10-30 压缩为单行）：进度条 + 百分比 + 已下载/总大小。
         阶段、已用时、心跳等细节收进悬停提示，不占页面高度。 -->
    <div v-if="status.syncing" class="scalib-progress" :class="{ 'is-full': status.syncMode === 'full' }"
         :title="syncHoverTitle">
      <div class="scalib-progress-track">
        <div class="scalib-progress-fill" :class="{ 'is-indeterminate': displayPercent === null }"
             :style="displayPercent === null ? undefined : { width: displayPercent + '%' }"></div>
      </div>
      <span class="scalib-progress-pct">{{ syncPercentText }}</span>
      <span class="scalib-progress-size">{{ syncSizeText }}</span>
    </div>

    <!-- 列表：纵滚，行右键菜单。2026-10-31 列定义驱动：table-layout:fixed + th 右缘拖拽手柄
         调列宽（会话内生效）+ 最右侧齿轮列勾选列显隐 + 全部单元格单行省略号 -->
    <div class="scalib-table-wrap" @contextmenu.prevent="onTableContextMenu">
      <table class="scalib-table">
        <thead>
        <tr>
          <template v-for="(col, ci) in colDefs" :key="col.key">
            <th v-if="colVisible(col.key)" :class="col.cls" :style="{ width: colWidths[ci] + 'px' }">
              <!-- 最右侧齿轮列：点开列显示/隐藏勾选面板 -->
              <button v-if="col.key === 'picker'" class="scalib-col-gear" :title="$t('VulnList.Sca.Col.Picker')"
                      @click.stop="toggleColPicker($event)">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
              </button>
              <template v-else>
                {{ col.labelKey ? $t(col.labelKey) : col.text }}
                <span class="scalib-col-resizer" :title="$t('VulnList.Sca.Col.ResizeTip')"
                      @mousedown.stop.prevent="startColResize(ci, $event)"></span>
              </template>
            </th>
          </template>
        </tr>
        </thead>
        <tbody>
        <tr v-if="rows.length === 0">
          <td :colspan="visibleColCount" class="scalib-empty">{{ emptyText }}</td>
        </tr>
        <tr v-for="row in rows" :key="row.uuid || (row.ecosystem + '|' + row.component + '|' + row.vulnId)"
            class="scalib-row" :class="{ 'is-disabled': row.disabled }"
            @contextmenu.prevent.stop="openRowMenu($event, row)">
          <td v-if="colVisible('status')" class="col-status">
            <span class="scalib-badge" :class="row.disabled ? 'is-disabled-badge' : 'is-enabled-badge'"
                  style="cursor:pointer" :title="$t('VulnList.Sca.ToggleTip')"
                  @click="toggleRowStatus(row)">
              {{ row.disabled ? $t('common.disabled') : $t('common.enabled') }}
            </span>
          </td>
          <td v-if="colVisible('uuid')" class="col-uuid"><span class="scalib-mono" :title="row.uuid">{{ row.uuid || '—' }}</span></td>
          <td v-if="colVisible('eco')" class="col-eco"><span class="scalib-eco-tag">{{ row.ecosystem }}</span></td>
          <td v-if="colVisible('component')"><span class="scalib-comp-text" :title="row.component">{{ row.component }}</span></td>
          <td v-if="colVisible('vulnId')" class="col-id"><span class="scalib-mono" :title="row.vulnId">{{ row.vulnId }}</span></td>
          <td v-if="colVisible('cve')" class="col-cve"><span class="scalib-mono">{{ row.cveId || '—' }}</span></td>
          <td v-if="colVisible('level')" class="col-level">
            <span class="scalib-level" :class="'lv-' + levelKeyOf(row)" :title="rankTipOf(row)">
              {{ levelTextOf(row) }}<span v-if="row.rankOverride > 0" class="scalib-override-star" :title="$t('VulnList.Sca.OverrideMark')">✎</span>
            </span>
          </td>
          <td v-if="colVisible('fixed')" class="col-fixed"><span class="scalib-mono">{{ row.fixed || '—' }}</span></td>
          <td v-if="colVisible('summary')"><span class="scalib-summary" :title="row.summary">{{ row.summary || '—' }}</span></td>
          <td v-if="colVisible('note')" class="col-note"><span class="scalib-summary" :title="row.note">{{ row.note || '—' }}</span></td>
          <td v-if="colVisible('actions')" class="col-actions" @click.stop>
            <div class="scalib-row-actions">
              <button class="scalib-btn-icon" :title="$t('common.edit')" @click="openEdit(row)">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
              </button>
              <button class="scalib-btn-icon" :class="row.disabled ? 'is-enable-btn' : 'is-disable-btn'"
                      :title="row.disabled ? $t('common.enabled') : $t('common.disabled')"
                      @click="toggleRowStatus(row)">
                <svg v-if="row.disabled" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/></svg>
                <svg v-else width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>
              </button>
            </div>
          </td>
          <!-- 齿轮列数据格：占位（列显隐控制只在表头） -->
          <td class="col-picker"></td>
        </tr>
        </tbody>
      </table>
    </div>

    <!-- 分页 -->
    <div class="scalib-pager">
      <span class="scalib-pager-info">{{ $t('VulnList.Sca.PageInfo', { total }) }}</span>
      <button class="scalib-pager-btn" :disabled="page <= 1" @click="goPage(page - 1)">‹</button>
      <span class="scalib-pager-cur">{{ page }}</span>
      <button class="scalib-pager-btn" :disabled="page * pageSize >= total" @click="goPage(page + 1)">›</button>
      <select v-model.number="pageSize" class="scalib-input scalib-input-select scalib-pagesize" @change="reload">
        <option :value="20">20</option>
        <option :value="50">50</option>
        <option :value="100">100</option>
      </select>
    </div>

    <!-- 右键菜单 -->
    <div v-if="ctxMenu.show" v-ctx-fit class="scalib-ctx-menu" :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px' }">
      <div class="scalib-ctx-item" @click="ctxRefresh">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/></svg>
        {{ $t('common.refreshList') }}
      </div>
      <div class="scalib-ctx-item" @click="ctxUpdateLib">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2v6h-6"/><path d="M21 8a9 9 0 1 0 2.2 5"/></svg>
        {{ $t('VulnList.Sca.Ctx.UpdateLib') }}
      </div>
      <div class="scalib-ctx-item" @click="ctxUpdateLibFull">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/></svg>
        {{ $t('VulnList.Sca.Ctx.UpdateFull') }}
      </div>
      <div class="scalib-ctx-divider"></div>
      <div class="scalib-ctx-item" :class="{ 'is-ctx-disabled': !ctxMenu.row || ctxMenu.row.disabled }" @click="ctxSetStatus(false)">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>
        {{ $t('VulnList.Sca.Ctx.Enable') }}
      </div>
      <div class="scalib-ctx-item" :class="{ 'is-ctx-disabled': !ctxMenu.row || !ctxMenu.row.disabled }" @click="ctxSetStatus(true)">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>
        {{ $t('VulnList.Sca.Ctx.Disable') }}
      </div>
      <div class="scalib-ctx-divider"></div>
      <div class="scalib-ctx-item" @click="ctxEdit">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('common.edit') }}
      </div>
    </div>

    <!-- 列显示/隐藏勾选面板（2026-10-31：表头齿轮下拉，fixed 定位防滚动容器裁剪；点外部关闭） -->
    <div v-if="colPicker.show" class="scalib-col-picker"
         :style="{ top: colPicker.y + 'px', left: colPicker.x + 'px' }" @click.stop>
      <div class="scalib-col-picker-item" v-for="col in pickableCols" :key="col.key">
        <label class="scalib-col-picker-label">
          <input type="checkbox" :checked="colVisible(col.key)" @change="toggleCol(col.key)">
          <span>{{ col.labelKey ? $t(col.labelKey) : col.text }}</span>
        </label>
      </div>
    </div>

    <!-- 编辑弹窗：条目全貌（信息网格）+ 原始 OSV 详情 + 等级覆盖/备注（2026-10-26 重设计：
         原弹窗只有等级+备注过于简陋；overrideAt 让"哪条是我调过的、何时调的"可见——
         用户调整绑定漏洞 ID 持久化在 overrides 层，每日同步不覆盖不丢失） -->
    <div v-if="editModal.show" class="scalib-modal-overlay" @click.self="closeEdit">
      <div class="scalib-modal">
        <div class="scalib-modal-header">
          <span class="scalib-modal-title">{{ $t('VulnList.Sca.Edit.Title') }}</span>
          <button class="scalib-modal-close" @click="closeEdit">✕</button>
        </div>
        <div class="scalib-modal-body">
          <div class="scalib-edit-meta">
            <span class="scalib-mono">{{ editModal.row?.uuid }}</span>
            <span class="scalib-mono">{{ editModal.row?.vulnId }}</span>
            <span v-if="editModal.row?.cveId" class="scalib-mono scalib-dim">({{ editModal.row.cveId }})</span>
            <span class="scalib-eco-tag">{{ editModal.row?.ecosystem }}</span>
            <span class="scalib-comp-text">{{ editModal.row?.component }}</span>
          </div>

          <!-- 条目全貌信息网格：等级原文/CVSS/修复版本/OSV 修改时间/我的调整时间 -->
          <div class="scalib-edit-grid">
            <div class="scalib-edit-cell">
              <label>{{ $t('common.level') }}</label>
              <span>{{ editModal.row?.severity || '—' }}<span v-if="editModal.row?.rankOverride > 0" class="scalib-override-star" :title="$t('VulnList.Sca.OverrideMark')">✎</span></span>
            </div>
            <div class="scalib-edit-cell">
              <label>{{ $t('VulnList.Sca.Edit.Cvss') }}</label>
              <span class="scalib-mono">{{ editModal.row?.cvssScore || '—' }}</span>
            </div>
            <div class="scalib-edit-cell">
              <label>{{ $t('VulnList.Sca.Edit.FixedVer') }}</label>
              <span class="scalib-mono">{{ editModal.row?.fixed || '—' }}</span>
            </div>
            <div class="scalib-edit-cell">
              <label>{{ $t('VulnList.Sca.Edit.Modified') }}</label>
              <span class="scalib-mono">{{ fmtTime(editModal.row?.modified) }}</span>
            </div>
            <div v-if="editModal.row?.overrideAt" class="scalib-edit-cell scalib-edit-cell-mine">
              <label>{{ $t('VulnList.Sca.Edit.OverrideAt') }}</label>
              <span class="scalib-mono">{{ fmtTime(editModal.row.overrideAt) }}</span>
            </div>
          </div>

          <div class="scalib-edit-summary" v-if="editModal.row?.summary">{{ editModal.row.summary }}</div>

          <!-- 原始 OSV 详情：按需拉取（64KB 截断保护），等宽滚动展示 -->
          <div class="scalib-edit-raw">
            <button class="vuln-list-btn vuln-list-btn-secondary scalib-raw-toggle" @click="toggleRaw">
              {{ editModal.showRaw ? $t('VulnList.Sca.Edit.HideRaw') : $t('VulnList.Sca.Edit.ViewRaw') }}
            </button>
            <div v-if="editModal.showRaw" class="scalib-raw-body">
              <div v-if="editModal.rawLoading" class="scalib-raw-hint">{{ $t('common.loading') }}</div>
              <div v-else-if="editModal.rawError" class="scalib-raw-hint scalib-raw-err">{{ editModal.rawError }}</div>
              <template v-else>
                <pre class="scalib-raw-pre">{{ editModal.raw }}</pre>
                <div v-if="editModal.rawTruncated" class="scalib-raw-hint">{{ $t('VulnList.Sca.Edit.RawTruncated') }}</div>
              </template>
            </div>
          </div>

          <div class="scalib-edit-field">
            <label class="scalib-edit-label">{{ $t('VulnList.Sca.Edit.Rank') }}</label>
            <select v-model.number="editModal.rank" class="scalib-input scalib-input-select scalib-edit-select">
              <option :value="0">{{ $t('VulnList.Sca.Edit.NoOverride') }}</option>
              <option :value="1">{{ $t('VulnList.Sca.Edit.RankLow') }}</option>
              <option :value="2">{{ $t('VulnList.Sca.Edit.RankMid') }}</option>
              <option :value="3">{{ $t('VulnList.Sca.Edit.RankHigh') }}</option>
              <option :value="4">{{ $t('VulnList.Sca.Edit.RankCritical') }}</option>
            </select>
            <small class="scalib-edit-hint">{{ $t('VulnList.Sca.Edit.RankHint') }}</small>
          </div>
          <div class="scalib-edit-field">
            <label class="scalib-edit-label">{{ $t('common.remark') }}</label>
            <textarea v-model="editModal.note" class="scalib-input scalib-edit-note" rows="3"
                      :placeholder="$t('VulnList.Sca.Edit.NotePh')"></textarea>
          </div>
        </div>
        <div class="scalib-modal-footer">
          <button class="vuln-list-btn vuln-list-btn-primary" @click="saveEdit">{{ $t('common.save') }}</button>
          <button class="vuln-list-btn vuln-list-btn-secondary" @click="closeEdit">{{ $t('common.cancel') }}</button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
// ============================================================================
// ScaLibPanel.vue —— 「SCA 组件库」独立页（2026-10-25 由 POC模板列表页签迁出，
//                    挂左侧树「任务列表」与「POC模板列表」之间，tab 8400）
// ============================================================================
// 数据源：控制器 SCA 组件库（CtlConfig/sca）。控制器从 TestSecVulnService 的独立
// SQLite 库同步（增量 delta / 全量直接下载完整库并导入），每条记录带 sca- 开头 10 位
// 稳定 UUID。本组件自治收发（与 PocStorePanel 同模式）：
//   GetScaLibList        分页列表（组件×漏洞，关键字/生态/状态过滤）
//   SetScaLibVulnStatus  批量禁用/启用（禁用条目在 SCA 匹配时不再回给 AiAgent）
//   EditScaLibVuln       编辑本地覆盖（等级覆盖 1-4 / 备注；与每日同步隔离，不会被覆盖）
//   TriggerScaOfflineSync / GetScaOfflineStatus  一键更新 / 库状态统计
// 覆盖（禁用/等级）由控制器在**出库时**应用，AiAgent 无感生效——无需任何协议改动。
//
// ⚠️ 回执字段一律是控制器 json 标签的**小写驼峰**（total/rows/page/pageSize/status/success/
// message），不要写成 Total/Rows/Success——2026-10-25 真机踩坑：大小写不匹配时守卫
// `typeof d.xxx === 'undefined'` 恒真直接 return，表现为"列表永远为空、按钮永久禁用"。
// ============================================================================
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, reactive, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { $alert } from '@/components/js/utils/alert'
import { scaLibPercent, nextDisplayPercent, formatElapsed, formatBytes, formatCount } from '@/components/js/utils/scaLibProgress'

const { t } = useI18n()

// active 由 App.vue 传入（selectedTab === 8400）：本面板 v-show 常驻挂载，
// 切回本页时重拉一次——专项设置开关 / 后台同步的数据变化要在切回瞬间可见
const props = defineProps<{ active?: boolean }>()

// ===== 库状态（统计头）=====
// syncMode（incr/full）与 syncProgress（进度文案）为 2026-10-25 全量同步新增；
// 2026-10-29 增结构化进度字段（syncPhase/syncEco/syncDone/syncTotal/syncDetail/
// syncStartedAt/syncUpdatedAt）——GUI 进度条据此画确定百分比与已用时/心跳。
// 旧控制器不下发时保持初始值，展示自动退化为原行为。
const status = ref<any>({
  enabled: false, syncing: false, syncMode: '', syncProgress: '',
  syncPhase: '', syncEco: '', syncDone: 0, syncTotal: 0, syncDetail: '',
  syncStartedAt: '', syncUpdatedAt: '',
  compCount: 0, vulnCount: 0, lastSyncAt: '', lastError: '', dir: '',
})

// ===== 列表状态 =====
const rows = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref<number>(50)
const searchText = ref('')
const ecoFilter = ref('')
const statusFilter = ref('all')
const ecosystems = ref<string[]>([])

// ===== 列定义 / 列宽拖拽 / 列显隐（2026-10-31，同 CveLibPanel 口径）=====
// table-layout:fixed 下按 px 显式定宽；th 右缘手柄拖拽调宽（会话内生效，不落配置）。
// 最右侧 gear 列固定显示，仅承担列显隐入口；其余列都可通过齿轮勾选显示/隐藏。
const colDefs: Array<{ key: string; cls: string; labelKey?: string; text?: string; w: number }> = [
  { key: 'status', cls: 'col-status', labelKey: 'common.status', w: 70 },
  { key: 'uuid', cls: 'col-uuid', labelKey: 'VulnList.Sca.Col.Uuid', w: 104 },
  { key: 'eco', cls: 'col-eco', labelKey: 'VulnList.Sca.Col.Eco', w: 74 },
  { key: 'component', cls: 'col-comp', labelKey: 'VulnList.Sca.Col.Component', w: 180 },
  { key: 'vulnId', cls: 'col-id', labelKey: 'VulnList.Sca.Col.VulnId', w: 160 },
  { key: 'cve', cls: 'col-cve', text: 'CVE', w: 112 },
  { key: 'level', cls: 'col-level', labelKey: 'common.level', w: 78 },
  { key: 'fixed', cls: 'col-fixed', labelKey: 'VulnList.Sca.Col.Fixed', w: 104 },
  { key: 'summary', cls: 'col-summary', labelKey: 'VulnList.Sca.Col.Summary', w: 240 },
  { key: 'note', cls: 'col-note', labelKey: 'common.remark', w: 140 },
  { key: 'actions', cls: 'col-actions', labelKey: 'common.actions', w: 84 },
  { key: 'picker', cls: 'col-picker', w: 44 },
]
const colWidths = ref<number[]>(colDefs.map((c) => c.w))
const colHidden = ref<Record<string, boolean>>({})

function colVisible(key: string): boolean {
  return !colHidden.value[key]
}

// 可勾选列（齿轮列自身不进清单）；空态行的 colspan 按当前可见列数
const pickableCols = colDefs.filter((c) => c.key !== 'picker')
const visibleColCount = computed<number>(() => colDefs.filter((c) => colVisible(c.key)).length)

function toggleCol(key: string): void {
  if (colHidden.value[key]) delete colHidden.value[key]
  else colHidden.value[key] = true
}

// 齿轮下拉：fixed 定位（滚动容器内会被 overflow 裁剪），锚在齿轮按钮下方贴右
const colPicker = reactive<{ show: boolean; x: number; y: number }>({ show: false, x: 0, y: 0 })

function toggleColPicker(e: MouseEvent): void {
  if (colPicker.show) {
    colPicker.show = false
    return
  }
  const btn = (e.currentTarget as HTMLElement | null)?.getBoundingClientRect()
  const w = 180
  colPicker.x = btn ? Math.max(8, btn.right - w) : 8
  colPicker.y = btn ? btn.bottom + 4 : 8
  colPicker.show = true
}

const COL_MIN_W = 40

function startColResize(ci: number, e: MouseEvent): void {
  const startX = e.clientX
  const startW = colWidths.value[ci]
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'col-resize'
  const onMove = (ev: MouseEvent): void => {
    colWidths.value[ci] = Math.round(Math.max(COL_MIN_W, startW + (ev.clientX - startX)))
  }
  const onUp = (): void => {
    document.body.style.userSelect = ''
    document.body.style.cursor = ''
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
}

// 本地禁用计数（从当前可见行推不出全量，用状态过滤查询 disabled 的 total）
const disabledLocalCount = ref(0)

const lastSyncText = computed<string>(() => {
  const st = status.value
  if (st.syncing) {
    // 新控制器由上方进度条承载细节，统计头只说模式；旧控制器没有 syncPhase，
    // 仍把 syncProgress 拼在括号里（否则老版本上一点进度都看不到）。
    const prog = !st.syncPhase && st.syncProgress ? `（${st.syncProgress}）` : ''
    return st.syncMode === 'full'
      ? t('VulnList.Sca.SyncingFull') + prog
      : t('VulnList.Sca.Syncing') + prog
  }
  // 上次同步失败：错误明文展示（2026-10-28）——原来只挂在 title 悬停里，
  // "用户中心不可达"这类真因肉眼看不到，用户只能看到按钮不恢复。
  if (st.lastError) return t('VulnList.Sca.LastFailed', { error: st.lastError })
  if (!st.lastSyncAt) return t('VulnList.Sca.NeverSynced')
  const d = new Date(st.lastSyncAt)
  const time = isNaN(d.getTime()) ? st.lastSyncAt : d.toLocaleString()
  return t('VulnList.Sca.LastSync', { time })
})

// ===== 同步进度条（2026-10-29）=====
// nowTick 只驱动"已用时/最后更新"这类时间展示，每秒走一次；不发请求。
const nowTick = ref<number>(Date.now())
let tickTimer: ReturnType<typeof setInterval> | null = null

function startTick(): void {
  if (tickTimer) return
  nowTick.value = Date.now()
  tickTimer = setInterval(() => { nowTick.value = Date.now() }, 1000)
}

function stopTick(): void {
  if (tickTimer) { clearInterval(tickTimer); tickTimer = null }
}

const syncTitleText = computed<string>(() => (
  status.value.syncMode === 'full'
    ? t('VulnList.Sca.Prog.TitleFull')
    : t('VulnList.Sca.Prog.TitleIncr')
))

// syncPhase → 本地化阶段文案；旧控制器（无 syncPhase）退回 syncProgress 直拼串。
const syncStageText = computed<string>(() => {
  const st = status.value
  const phase = String(st.syncPhase || '')
  const eco = String(st.syncEco || '')
  switch (phase) {
    case 'prepare': return t('VulnList.Sca.Prog.Phase.Prepare')
    case 'delta': return t('VulnList.Sca.Prog.Phase.Delta')
    case 'download':
      return eco
        ? t('VulnList.Sca.Prog.Phase.DownloadEco', { eco })
        : t('VulnList.Sca.Prog.Phase.Download')
    case 'import': return t('VulnList.Sca.Prog.Phase.Import')
    case 'eco': return eco ? t('VulnList.Sca.Prog.Phase.Eco', { eco }) : t('VulnList.Sca.Prog.Phase.EcoNoName')
    case 'query': return t('VulnList.Sca.Prog.Phase.Query')
    case 'fetch': return t('VulnList.Sca.Prog.Phase.Fetch')
    default: return String(st.syncProgress || '')
  }
})

// 百分比：总量已知才算（done 可能因服务端序号空洞略大于 total，钳到 100）。
const syncPercent = computed<number | null>(() => {
  const st = status.value
  if (!st.syncing) return null
  // 导入是 SQL 级批量写，没有中间进度：画流动条，避免"0% 不动"被当成卡死
  if (st.syncPhase === 'import') return null
  return scaLibPercent(Number(st.syncDone || 0), Number(st.syncTotal || 0))
})

// 显示用百分比：真实值每 2s 才刷新一次（一次跳好几 %），这里每 150ms 追一格，
// 让进度条"一点点走"；只向前追、不越过真实值，卡住时停在目标位置。
const displayPercent = ref<number | null>(null)
let smoothTimer: ReturnType<typeof setInterval> | null = null

function stopSmooth(): void {
  if (smoothTimer) { clearInterval(smoothTimer); smoothTimer = null }
}

function stepSmooth(): void {
  const target = syncPercent.value
  if (target === null) {
    displayPercent.value = null
    stopSmooth()
    return
  }
  displayPercent.value = nextDisplayPercent(displayPercent.value, target)
  if (displayPercent.value === target) stopSmooth()
}

function startSmooth(): void {
  stepSmooth()
  if (smoothTimer || syncPercent.value === null || displayPercent.value === syncPercent.value) return
  smoothTimer = setInterval(stepSmooth, 150)
}

watch(syncPercent, () => { startSmooth() })

// 百分比文本：总量未知（流动条）显示 --，已知显示 0-100%
const syncPercentText = computed<string>(() =>
  displayPercent.value === null ? '--' : displayPercent.value + '%')

// 进度数值：download 阶段展示"已下载 / 总大小"（B/KB/MB/GB，1 位小数），
// 其余阶段展示条目数。下载刚开始几十 KB 时也要有可见数字（不能一律取整 MB）。
const syncSizeText = computed<string>(() => {
  const st = status.value
  const done = Number(st.syncDone || 0)
  const total = Number(st.syncTotal || 0)
  if (st.syncPhase === 'download') {
    return total > 0
      ? t('VulnList.Sca.Prog.Bytes', { done: formatBytes(done), total: formatBytes(total) })
      : t('VulnList.Sca.Prog.BytesDone', { done: formatBytes(done) })
  }
  if (st.syncPhase === 'delta' || st.syncPhase === 'query' || st.syncPhase === 'fetch' || st.syncPhase === 'import') {
    return total > 0
      ? t('VulnList.Sca.Prog.Entries', { done: formatCount(done), total: formatCount(total) })
      : t('VulnList.Sca.Prog.EntriesDone', { done: formatCount(done) })
  }
  // eco/未知阶段：有 total 才显示条目数，避免 prepare 阶段挂一个突兀的 0 条
  if (total > 0) return t('VulnList.Sca.Prog.Entries', { done: formatCount(done), total: formatCount(total) })
  if (done > 0) return t('VulnList.Sca.Prog.EntriesDone', { done: formatCount(done) })
  return ''
})

// 悬停提示：单行进度条不展示阶段/已用时/心跳，但排障时需要，全部收进 title
const syncHoverTitle = computed<string>(() => {
  const parts = [syncTitleText.value, syncStageText.value, syncElapsedText.value, syncUpdatedText.value]
    .filter((v) => !!v)
  parts.push(t('VulnList.Sca.Prog.Hint'))
  return parts.join(' · ')
})

// 已用时：优先用控制器下发的 startedAt（切走页面再回来仍准确）。
const syncElapsedText = computed<string>(() => {
  const started = Date.parse(String(status.value.syncStartedAt || ''))
  if (isNaN(started)) return ''
  const sec = Math.max(0, Math.floor((nowTick.value - started) / 1000))
  return t('VulnList.Sca.Prog.Elapsed', { time: formatElapsed(sec) })
})

// 最后进度更新：控制器只在进度真的变化时刷新 updatedAt——大文件下载每 256KB
// 一次、导入阶段则只有进入时一次，因此长时间不动要明说"仍在等待控制器"，
// 而不是让用户以为已经卡死。
const syncSinceUpdateSec = computed<number | null>(() => {
  const upd = Date.parse(String(status.value.syncUpdatedAt || ''))
  if (isNaN(upd)) return null
  return Math.max(0, Math.floor((nowTick.value - upd) / 1000))
})

const syncUpdatedText = computed<string>(() => {
  const sec = syncSinceUpdateSec.value
  if (sec === null) return ''
  if (sec >= 20) return t('VulnList.Sca.Prog.Waiting', { sec: String(sec) })
  if (sec <= 2) return t('VulnList.Sca.Prog.UpdatedNow')
  return t('VulnList.Sca.Prog.Updated', { sec: String(sec) })
})

watch(() => status.value.syncing, (on: boolean) => {
  if (on) {
    startTick()
    startSmooth()
  } else {
    stopTick()
    stopSmooth()
    displayPercent.value = null
  }
})

const emptyText = computed<string>(() => {
  if (status.value.vulnCount <= 0) return t('VulnList.Sca.EmptyLib')
  return t('VulnList.Sca.EmptyFilter')
})

// ===== 指令收发 =====
const offs: Array<() => void> = []

function send(cmd: string, data: any): void {
  void window.api?.TcpSend('MainGui', cmd, '', '', JSON.stringify({ CommandA: cmd, Data: data }))
}

// ===== 状态查询超时兜底（2026-10-28）=====
// 轮询期间控制器无回执（断链/重启/命令线程被占）：连续 2 次 10s 超时即判定失联，
// 本地复位 syncing 并提示——否则 status 永远停在上一次的 syncing=true，按钮永不恢复。
// （控制器侧另有 StatusScaOfflineLib 免锁快照，正常路径不会走到这里。）
let statusPollTimer: ReturnType<typeof setTimeout> | null = null
let statusFailStreak = 0

function clearStatusPollTimer(): void {
  if (statusPollTimer) { clearTimeout(statusPollTimer); statusPollTimer = null }
}

function loadStatus(): void {
  clearStatusPollTimer()
  statusPollTimer = setTimeout(() => {
    statusPollTimer = null
    if (!status.value.syncing) return // 期间已由其它回执复位，无需兜底
    statusFailStreak++
    if (statusFailStreak < 2) {
      // 单次超时可能只是控制器忙（大库导入），再探一次；连续两次才判定失联。
      // 注意必须在这里主动重探：正常轮询链由"收到回执且 syncing"驱动，
      // 回执完全中断时链就断了，不重探的话计数永远到不了 2。
      loadStatus()
      return
    }
    status.value = { ...status.value, syncing: false }
    $alert.error(t('VulnList.Sca.OpFailed'), t('VulnList.Sca.CtlNoResp'))
  }, 10000)
  send('GetScaOfflineStatus', {})
}

function loadDisabledCount(): void {
  // 独立发一条 disabled 过滤的轻查询，只为拿 total（统计头展示）
  send('GetScaLibList', { page: 1, pageSize: 1, search: '', ecosystem: '', status: 'disabled' })
}

function loadList(): void {
  send('GetScaLibList', {
    page: page.value, pageSize: pageSize.value,
    search: searchText.value.trim(), ecosystem: ecoFilter.value, status: statusFilter.value,
  })
}

function reload(): void {
  page.value = 1
  loadList()
  loadStatus()
  loadDisabledCount()
}

function goPage(p: number): void {
  page.value = p
  loadList()
}

function onSearch(): void { reload() }
function onFilterChange(): void { reload() }

// ===== 同步 =====
// triggerSync 增量（incr）/全量（full）两种模式（2026-10-25）：
//   incr：对库内沉淀组件做 querybatch 增量 diff（轻量，日常用）；
//   full：从 OSV 官方全量导出（每生态 all.zip）重建全生态库，下载量大（GB 级）需确认。
async function triggerSync(mode: 'incr' | 'full'): Promise<void> {
  if (status.value.syncing) return
  if (mode === 'full') {
    const ok = await $alert.confirm(t('VulnList.Sca.FullConfirmTitle'), t('VulnList.Sca.FullConfirmMsg'))
    if (!ok) return
  }
  // 乐观置位：点下去立刻出现进度条（控制器受理 + 拉 meta 可能耗时数秒，
  // 若等第一次状态回执再显示，用户会觉得"点了没反应"）。
  const nowIso = new Date().toISOString()
  status.value = {
    ...status.value,
    syncing: true, syncMode: mode, syncPhase: 'prepare', syncEco: '',
    syncDone: 0, syncTotal: 0, syncDetail: '', syncProgress: '',
    syncStartedAt: nowIso, syncUpdatedAt: nowIso,
  }
  startTick()
  send('TriggerScaOfflineSync', { mode })
  if (mode === 'full') {
    $alert.info(t('VulnList.Sca.FullTriggered'), t('VulnList.Sca.FullTriggeredMsg'), 4000)
  } else {
    $alert.info(t('VulnList.Sca.Ctx.UpdateLib'), t('VulnList.Sca.SyncTriggered'), 3000)
  }
  // 先把真实阶段拉回来（受理失败/已在同步中时回执里也带 status，会覆盖乐观值）
  setTimeout(loadStatus, 800)
  setTimeout(() => { loadStatus(); loadList() }, 3000)
}

// ===== 行操作 =====
function toggleRowStatus(row: any): void {
  send('SetScaLibVulnStatus', { vulnIds: [row.vulnId], disabled: !row.disabled })
  // 乐观更新：行内立即翻转，回执到达后 reload 校正
  row.disabled = !row.disabled
}

// ===== 编辑弹窗 =====
// raw*（2026-10-26）：原始 OSV 详情按需拉取（GetScaLibVulnDetail）——64KB 截断保护，
// 等宽滚动展示；showRaw 折叠态避免一进弹窗就拖大窗体
const editModal = reactive<{
  show: boolean; row: any; rank: number; note: string;
  showRaw: boolean; raw: string; rawLoading: boolean; rawError: string; rawTruncated: boolean;
}>({
  show: false, row: null, rank: 0, note: '',
  showRaw: false, raw: '', rawLoading: false, rawError: '', rawTruncated: false,
})

function openEdit(row: any): void {
  editModal.row = row
  editModal.rank = Number(row.rankOverride || 0)
  editModal.note = String(row.note || '')
  editModal.showRaw = false
  editModal.raw = ''
  editModal.rawError = ''
  editModal.rawTruncated = false
  editModal.show = true
  closeCtxMenu()
}

function closeEdit(): void { editModal.show = false }

// toggleRaw 展开/收起原始详情：首次展开拉取，之后缓存于弹窗状态内（切行重置见 openEdit）
function toggleRaw(): void {
  if (editModal.showRaw) {
    editModal.showRaw = false
    return
  }
  editModal.showRaw = true
  if (!editModal.raw && !editModal.rawLoading && !editModal.rawError && editModal.row?.vulnId) {
    editModal.rawLoading = true
    send('GetScaLibVulnDetail', { vulnId: editModal.row.vulnId })
  }
}

// fmtTime RFC3339 → 本地可读时间（解析失败原样返回）
function fmtTime(v: any): string {
  const s = String(v || '')
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString()
}

function saveEdit(): void {
  send('EditScaLibVuln', { vulnId: editModal.row.vulnId, rankOverride: editModal.rank, note: editModal.note })
  // 乐观更新 + 回执校正
  editModal.row.rankOverride = editModal.rank
  editModal.row.note = editModal.note
  editModal.show = false
}

// ===== 右键菜单 =====
const ctxMenu = reactive<{ show: boolean; x: number; y: number; row: any }>({ show: false, x: 0, y: 0, row: null })

function openRowMenu(e: MouseEvent, row: any): void {
  ctxMenu.show = true
  ctxMenu.row = row
  ctxMenu.x = e.clientX
  ctxMenu.y = e.clientY
}

// 表头/空白处右键：只保留全局项（刷新/一键更新）
function onTableContextMenu(e: MouseEvent): void {
  ctxMenu.show = true
  ctxMenu.row = null
  ctxMenu.x = e.clientX
  ctxMenu.y = e.clientY
}

function closeCtxMenu(): void { ctxMenu.show = false }

function ctxRefresh(): void { closeCtxMenu(); reload() }

function ctxUpdateLib(): void {
  closeCtxMenu()
  void triggerSync('incr')
}

function ctxUpdateLibFull(): void {
  closeCtxMenu()
  void triggerSync('full')
}

function ctxSetStatus(disabled: boolean): void {
  const row = ctxMenu.row
  closeCtxMenu()
  if (!row || row.disabled === disabled) return
  toggleRowStatus(row)
}

function ctxEdit(): void {
  const row = ctxMenu.row
  if (!row) { closeCtxMenu(); return }
  openEdit(row)
}

// ===== 展示辅助 =====
function levelKeyOf(row: any): string {
  const s = String(row.severity || 'UNKNOWN').toUpperCase()
  if (row.rankOverride > 0) return ['low', 'medium', 'high', 'critical'][row.rankOverride - 1]
  if (s === 'CRITICAL') return 'critical'
  if (s === 'HIGH') return 'high'
  if (s === 'MODERATE' || s === 'MEDIUM') return 'medium'
  if (s === 'LOW') return 'low'
  return 'unknown'
}

function levelTextOf(row: any): string {
  const key = levelKeyOf(row)
  return {
    critical: t('VulnList.Sca.Edit.RankCritical'),
    high: t('VulnList.Sca.Edit.RankHigh'),
    medium: t('VulnList.Sca.Edit.RankMid'),
    low: t('VulnList.Sca.Edit.RankLow'),
    unknown: t('VulnList.Sca.LevelUnknown'),
  }[key] || row.severity || '—'
}

function rankTipOf(row: any): string {
  if (row.rankOverride > 0) {
    return t('VulnList.Sca.OverrideTip', { origin: row.severity || '—' })
  }
  return row.severity || ''
}

// ===== 生命周期与订阅 =====
onMounted(() => {
  // ⚠️ 2026-10-25 二次根修：tcpBus 回调最后一个参数是 TCP body 的原始字节
  // （Uint8Array），**必须先 tcpBus.parseData 解码**再取业务字段——此前直接
  // `data?.Data ?? data`，字节对象上一切字段都是 undefined，守卫静默 return，
  // 表现为「列表恒空 + 状态永远停在初始值（off-hint 常显、同步按钮可用但统计为 0）」。
  // （3.805 修的"大小写"只是旁因，真正的根因是缺 parseData。）
  const unwrap = (data: any): any => {
    const body = tcpBus.parseData(data)
    return body?.Data ?? body ?? null
  }

  offs.push(tcpBus.on('GetScaLibListResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetScaLibListResult' || !data) return
    const d = unwrap(data)
    if (!d) return
    const totalNum = d?.total ?? d?.Total
    if (typeof totalNum === 'undefined') return
    // 跳过禁用计数探测回执（pageSize===1，见 loadDisabledCount）：它只有 Total 有意义，
    // 不能用它覆盖可见列表（否则每次 reload 列表都会被压成 1 行）
    if (Number(d?.pageSize ?? d?.PageSize) === 1) return
    rows.value = d.rows || d.Rows || []
    // ⚠️ 不要把局部变量命名为 total：会遮蔽组件里的 total ref，
    // `total.value = ...` 变成给 number 赋属性（2026-10-27 真机报错 Cannot create property 'value'）。
    total.value = Number(totalNum || 0)
    page.value = Number(d.page ?? d.Page ?? 1)
    if (d.status) status.value = d.status
    // 生态下拉数据源：从行数据累积（控制器未单独下发生态清单）
    for (const r of rows.value) {
      const e = String(r.ecosystem || '')
      if (e && !ecosystems.value.includes(e)) ecosystems.value.push(e)
    }
  }, false))

  // disabled 计数：pageSize===1 且 status=disabled 的回执只取 total（统计头展示）
  offs.push(tcpBus.on('GetScaLibListResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetScaLibListResult' || !data) return
    const d = unwrap(data)
    if (Number(d?.pageSize ?? d?.PageSize) === 1 && typeof (d?.total ?? d?.Total) !== 'undefined') {
      disabledLocalCount.value = Number(d.total ?? d.Total ?? 0)
    }
  }, false))

  offs.push(tcpBus.on('SetScaLibVulnStatusResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'SetScaLibVulnStatusResult' || !data) return
    const d = unwrap(data)
    if (d?.status) status.value = d.status
    if (d?.success ?? d?.Success) { loadList(); loadDisabledCount() }
    else $alert.error(t('VulnList.Sca.OpFailed'), String((d?.message ?? d?.Message) || ''))
  }, false))

  offs.push(tcpBus.on('EditScaLibVulnResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'EditScaLibVulnResult' || !data) return
    const d = unwrap(data)
    if (d?.success ?? d?.Success) { $alert.success(t('VulnList.Sca.Saved'), t('VulnList.Sca.SavedTip'), 2500); loadList() }
    else $alert.error(t('VulnList.Sca.OpFailed'), String((d?.message ?? d?.Message) || ''))
  }, false))

  // 原始 OSV 详情回执（编辑弹窗「查看原始详情」，2026-10-26）
  offs.push(tcpBus.on('GetScaLibVulnDetailResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetScaLibVulnDetailResult' || !data) return
    const d = unwrap(data)
    editModal.rawLoading = false
    if (!d) return
    if (d?.success ?? d?.Success) {
      editModal.raw = String(d.raw || '')
      editModal.rawTruncated = !!d.truncated
      editModal.rawError = ''
    } else {
      editModal.rawError = String((d?.message ?? d?.Message) || t('VulnList.Sca.OpFailed'))
    }
  }, false))

  offs.push(tcpBus.on('TriggerScaOfflineSyncResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'TriggerScaOfflineSyncResult' || !data) return
    const d = unwrap(data)
    // 受理失败（已在同步中/参数错误）：控制器 2026-10-28 起会明确回 Success=false，
    // 这里必须让用户看见，否则又是"点了没反应"。
    const ok = d?.success ?? d?.Success
    if (ok === false) {
      $alert.error(t('VulnList.Sca.OpFailed'), String((d?.message ?? d?.Message) || ''))
    }
    if (d?.status) status.value = d.status
  }, false))

  offs.push(tcpBus.on('GetScaOfflineStatusResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetScaOfflineStatusResult' || !data) return
    clearStatusPollTimer()
    statusFailStreak = 0
    const d = unwrap(data)
    if (typeof d?.compCount === 'undefined') return
    const wasSyncing = !!status.value.syncing
    status.value = d
    // 同步进行中：2s 跟轮进度（下载/解析阶段进度每几百毫秒就变，5s 太钝）；
    // 刚结束：刷新列表与禁用计数
    if (d.syncing) {
      setTimeout(() => { if (status.value.syncing) loadStatus() }, 1500)
    } else if (wasSyncing) {
      loadList()
      loadDisabledCount()
    }
  }, false))

  reload()
})

onUnmounted(() => {
  clearStatusPollTimer()
  stopTick()
  stopSmooth()
  for (const off of offs) { try { off() } catch { /* 忽略 */ } }
})

// ===== 首屏补拉与可见刷新（同 VulnList 的 3.624 机制）=====
// 本面板在 App 里 v-show 常驻挂载，onMounted 早于 App 注册 IPC 接收器，首屏请求的
// 回包会在接收器注册前被丢弃。三个时机幂等补拉：
//   1) `tcp-listeners-ready` —— App 注册完所有 IPC 接收器之后广播；
//   2) TCP 连接建立—— 覆盖 GUI 先起、控制器后起；
//   3) 切回本页（watch active）—— 后台同步/专项设置开关的变化在切回瞬间可见。
function ensureFirstScreenData(): void {
  if (rows.value.length === 0 && !searchText.value) {
    reload()
  }
}

watch(() => props.active, (on: boolean | undefined) => {
  if (on) reload()
})

let unsubTcpStatus: (() => void) | null = null
onMounted(() => {
  eventBus.on('tcp-listeners-ready', ensureFirstScreenData)
  unsubTcpStatus = tcpBus.onStatusChange((status: any) => {
    if (status?.connected) ensureFirstScreenData()
  })
})
onUnmounted(() => {
  eventBus.off('tcp-listeners-ready', ensureFirstScreenData)
  try { unsubTcpStatus?.() } catch { /* 忽略 */ }
})

// 点击其他区域关闭右键菜单与列显隐面板（齿轮/面板内部已 @click.stop，不会误关）
function closeFloatMenus(): void {
  closeCtxMenu()
  colPicker.show = false
}
if (typeof window !== 'undefined') {
  window.addEventListener('click', closeFloatMenus)
}
onUnmounted(() => { window.removeEventListener('click', closeFloatMenus) })

// 显式暴露 reload：父容器（VulnList.vue）在用户切回本页签时调用，
// 让"专项设置刚改过开关/后台刚同步完"的数据变化在切回瞬间可见（面板是 v-show 常驻的）。
defineExpose({ reload })
</script>

<style src="@/components/css/VulnList/ScaLibPanel.css" scoped></style>
