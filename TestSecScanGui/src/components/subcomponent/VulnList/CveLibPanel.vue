<template>
  <section class="cvelib-panel">
    <!-- 统计头：库规模 + 同步状态（2026-10-29：删除「中文库/英文库」切换，库语言恒跟随
         软件显示语言；同步入口只保留右键菜单，顶部按钮移除） -->
    <div class="cvelib-stat-bar">
      <div class="cvelib-stat-item">
        <span class="cvelib-stat-num">{{ status.recordCount }}</span>
        <span class="cvelib-stat-label">{{ $t('VulnList.Cve.Stat.Records') }}</span>
      </div>
      <div class="cvelib-stat-item">
        <span class="cvelib-stat-num">{{ status.productCount }}</span>
        <span class="cvelib-stat-label">{{ $t('VulnList.Cve.Stat.Products') }}</span>
      </div>
      <div class="cvelib-stat-item cvelib-stat-disabled">
        <span class="cvelib-stat-num">{{ disabledLocalCount }}</span>
        <span class="cvelib-stat-label">{{ $t('VulnList.Cve.Stat.Disabled') }}</span>
      </div>
      <div v-if="isCN" class="cvelib-stat-item cvelib-stat-cn">
        <span class="cvelib-stat-num">{{ status.cnTranslated || 0 }}</span>
        <span class="cvelib-stat-label">{{ $t('VulnList.Cve.Stat.CnTranslated') }}</span>
      </div>
      <div v-if="isCN" class="cvelib-stat-item cvelib-stat-miss">
        <span class="cvelib-stat-num">{{ status.cnMissing || 0 }}</span>
        <span class="cvelib-stat-label">{{ $t('VulnList.Cve.Stat.CnMissing') }}</span>
      </div>
      <div class="cvelib-stat-item cvelib-stat-wide">
        <span class="cvelib-stat-sync-text" :title="status.lastError || ''">
          <span class="cvelib-sync-dot" :class="{ 'is-syncing': status.syncing }"></span>
          {{ lastSyncText }}
        </span>
      </div>
    </div>

    <!-- 云端版本落后提示（本地版本 < 云端版本：等下次定时同步或手动拉取） -->
    <div v-if="cloudBehind" class="cvelib-off-hint">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
      {{ $t('VulnList.Cve.CloudBehind', { local: status.localVersion, cloud: status.cloudVersion }) }}
    </div>

    <!-- 工具行：搜索 + 年份/等级/状态过滤 -->
    <div class="cvelib-toolbar">
      <input v-model="searchText" type="text" class="cvelib-input cvelib-input-search"
             :placeholder="$t('VulnList.Cve.SearchPh')" @keyup.enter="onSearch">
      <select v-model="yearFilter" class="cvelib-input cvelib-input-select" @change="onFilterChange">
        <option value="">{{ $t('VulnList.Cve.YearAll') }}</option>
        <option v-for="y in yearOptions" :key="y" :value="String(y)">{{ y }}</option>
      </select>
      <select v-model="severityFilter" class="cvelib-input cvelib-input-select" @change="onFilterChange">
        <option value="">{{ $t('VulnList.Cve.SevAll') }}</option>
        <option value="critical">{{ $t('VulnList.Cve.RankCritical') }}</option>
        <option value="high">{{ $t('VulnList.Cve.RankHigh') }}</option>
        <option value="medium">{{ $t('VulnList.Cve.RankMid') }}</option>
        <option value="low">{{ $t('VulnList.Cve.RankLow') }}</option>
        <option value="unknown">{{ $t('VulnList.Cve.LevelUnknown') }}</option>
      </select>
      <select v-model="statusFilter" class="cvelib-input cvelib-input-select" @change="onFilterChange">
        <option value="all">{{ $t('VulnList.Cve.StatusAll') }}</option>
        <option value="enabled">{{ $t('common.enabled') }}</option>
        <option value="disabled">{{ $t('common.disabled') }}</option>
        <option value="rejected">{{ $t('VulnList.Cve.StatusRejected') }}</option>
      </select>
      <button class="vuln-list-btn vuln-list-btn-primary" @click="onSearch">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('common.search') }}
      </button>
    </div>

    <!-- 同步进度条（2026-10-29；2026-10-30 压缩为单行）：进度条 + 百分比 + 已下载/总大小。
         阶段、已用时、心跳等细节收进悬停提示，不占页面高度。 -->
    <div v-if="status.syncing" class="cvelib-progress" :class="{ 'is-full': status.syncMode === 'full' }"
         :title="syncHoverTitle">
      <div class="cvelib-progress-track">
        <div class="cvelib-progress-fill" :class="{ 'is-indeterminate': displayPercent === null }"
             :style="displayPercent === null ? undefined : { width: displayPercent + '%' }"></div>
      </div>
      <span class="cvelib-progress-pct">{{ syncPercentText }}</span>
      <span class="cvelib-progress-size">{{ syncSizeText }}</span>
    </div>

    <!-- 列表：纵滚，行右键菜单；2026-10-31 起 table-layout:fixed + 列定义驱动，
         th 右缘拖拽手柄调列宽（会话内生效），全部单元格单行省略号 -->
    <div class="cvelib-table-wrap" @contextmenu.prevent="onTableContextMenu">
      <table class="cvelib-table">
        <thead>
        <tr>
          <th v-for="(col, ci) in colDefs" :key="col.key" :class="col.cls"
              :style="{ width: colWidths[ci] + 'px' }">
            {{ col.labelKey ? $t(col.labelKey) : col.text }}
            <span class="cvelib-col-resizer" :title="$t('VulnList.Cve.Col.ResizeTip')"
                  @mousedown.stop.prevent="startColResize(ci, $event)"></span>
          </th>
        </tr>
        </thead>
        <tbody>
        <tr v-if="rows.length === 0">
          <td colspan="12" class="cvelib-empty">{{ emptyText }}</td>
        </tr>
        <tr v-for="row in rows" :key="row.cveId"
            class="cvelib-row" :class="{ 'is-disabled': row.disabled, 'is-selected': row.cveId === selectedCveId }"
            @click="selectRow(row)"
            @contextmenu.prevent.stop="openRowMenu($event, row)">
          <td class="col-status">
            <span class="cvelib-badge" :class="row.disabled ? 'is-disabled-badge' : 'is-enabled-badge'"
                  style="cursor:pointer" :title="$t('VulnList.Cve.ToggleTip')"
                  @click.stop="toggleRowStatus(row)">
              {{ row.disabled ? $t('common.disabled') : $t('common.enabled') }}
            </span>
          </td>
          <td class="col-id"><span class="cvelib-mono" :title="row.cveId">{{ row.cveId }}</span></td>
          <td class="col-year">{{ row.year || '—' }}</td>
          <td class="col-level">
            <span class="cvelib-level" :class="'lv-' + levelKeyOf(row)" :title="rankTipOf(row)">
              {{ levelTextOf(row) }}<span v-if="row.rankOverride > 0" class="cvelib-override-star" :title="$t('VulnList.Cve.OverrideMark')">✎</span>
            </span>
          </td>
          <td class="col-cvss"><span class="cvelib-mono">{{ row.cvssScore > 0 ? Number(row.cvssScore).toFixed(1) : '—' }}</span></td>
          <td class="col-cwe"><span class="cvelib-mono" :title="row.cwe">{{ row.cwe || '—' }}</span></td>
          <td class="col-products">
            <span class="cvelib-products" :title="productTitleOf(row)">
              {{ row.products?.length ? row.products.join('；') : '—' }}<span v-if="(row.productCount || 0) > 3" class="cvelib-dim"> …({{ row.productCount }})</span>
            </span>
          </td>
          <td><span class="cvelib-summary" :title="row.title">{{ row.title || '—' }}</span></td>
          <td class="col-source">
            <span class="cvelib-source" :class="'src-' + sourceKeyOf(row)" :title="sourceTipOf(row)">{{ sourceTextOf(row) }}</span>
          </td>
          <td class="col-published"><span class="cvelib-mono" :title="row.published">{{ shortDate(row.published) }}</span></td>
          <td class="col-ingested"><span class="cvelib-mono" :title="row.updatedAt">{{ shortDate(row.updatedAt) }}</span></td>
          <td class="col-actions" @click.stop>
            <div class="cvelib-row-actions">
              <button class="cvelib-btn-icon" :title="$t('VulnList.Cve.ActionDetail')" @click="openDetail(row)">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
              </button>
              <button class="cvelib-btn-icon" :title="$t('common.edit')" @click="openEdit(row)">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
              </button>
              <button class="cvelib-btn-icon" :class="row.disabled ? 'is-enable-btn' : 'is-disable-btn'"
                      :title="row.disabled ? $t('common.enabled') : $t('common.disabled')"
                      @click="toggleRowStatus(row)">
                <svg v-if="row.disabled" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/></svg>
                <svg v-else width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>
              </button>
            </div>
          </td>
        </tr>
        </tbody>
      </table>
    </div>

    <!-- 表格与详情之间的高度分隔条（2026-10-30）：上下拖动调整详情面板高度，
         双击恢复默认（CSS 的 max-height 46%）。 -->
    <div v-if="detailShow" class="cvelib-detail-splitter" :title="$t('VulnList.Cve.Detail.ResizeTip')"
         @mousedown.prevent="startDetailResize" @dblclick="resetDetailHeight"></div>

    <!-- 行详情：表格下方内嵌展示（点击行触发；2026-10-28 由弹窗改为内嵌） -->
    <section v-if="detailShow" class="cvelib-detail" :style="detailPaneStyle">
      <header class="cvelib-detail-head">
        <div class="cvelib-detail-title">
          <span class="cvelib-detail-cve">{{ detail.rec?.cveId }}</span>
          <span class="cvelib-level" :class="'lv-' + levelKeyOf(detail.rec)">{{ levelTextOf(detail.rec) }}</span>
          <span v-if="Number(detail.rec?.cvssScore) > 0" class="cvelib-detail-chip">CVSS {{ Number(detail.rec.cvssScore).toFixed(1) }}</span>
          <span v-if="detail.rec?.cwe" class="cvelib-detail-chip">{{ detail.rec.cwe }}</span>
          <span class="cvelib-source" :class="'src-' + sourceKeyOf(detail.rec)">{{ sourceTextOf(detail.rec) }}</span>
          <span v-if="detail.rec?.status === 'REJECTED'" class="cvelib-badge is-disabled-badge">{{ $t('VulnList.Cve.StatusRejected') }}</span>
          <span v-if="detail.userEdited" class="cvelib-badge is-edited-badge" :title="$t('VulnList.Cve.Edit.ContentHint')">{{ $t('VulnList.Cve.Edit.UserEdited') }}</span>
          <span class="cvelib-detail-pub">{{ shortDate(detail.rec?.published) }}</span>
        </div>
        <button class="cvelib-detail-close" :title="$t('VulnList.Cve.Detail.Close')" @click="closeDetail">✕</button>
      </header>

      <div v-if="detail.rec?.cnMissing" class="cvelib-detail-warn">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
        {{ $t('VulnList.Cve.Detail.CnFallback') }}
      </div>
      <div v-else-if="detail.rec?.missingFields?.length" class="cvelib-detail-note">
        {{ $t('VulnList.Cve.Detail.CnPartial', { fields: missingFieldsText }) }}
      </div>

      <div class="cvelib-detail-body">
        <div class="cvelib-detail-main">
          <div class="cvelib-detail-sec">{{ $t('VulnList.Cve.Detail.Desc') }}</div>
          <div class="cvelib-detail-text">{{ detailDesc || $t('VulnList.Cve.Detail.NoDesc') }}</div>
          <div class="cvelib-detail-sec">{{ $t('VulnList.Cve.Detail.Solution') }}</div>
          <div class="cvelib-detail-text">{{ detailSolution || $t('VulnList.Cve.Detail.NoSolution') }}</div>
          <template v-if="detail.rec?.refs?.length">
            <div class="cvelib-detail-sec">{{ $t('VulnList.Cve.Detail.Refs') }}（{{ detail.rec.refs.length }}）</div>
            <div class="cvelib-detail-refs">
              <a v-for="u in detail.rec.refs.slice(0, 20)" :key="u" :href="u" target="_blank" rel="noopener" class="cvelib-ref-link">{{ u }}</a>
            </div>
          </template>
        </div>
        <aside class="cvelib-detail-side">
          <div class="cvelib-detail-sec">{{ $t('VulnList.Cve.Detail.Products') }}（{{ detail.rec?.products?.length || 0 }}）</div>
          <div class="cvelib-detail-products">
            <div v-for="(p, i) in detail.rec?.products || []" :key="i" class="cvelib-detail-product-row">
              <span class="cvelib-mono">{{ p.vendor ? p.vendor + ' / ' : '' }}{{ p.productRaw || p.product }}</span>
              <span class="cvelib-product-range">{{ rangeText(p) }}</span>
            </div>
            <div v-if="!detail.rec?.products?.length" class="cvelib-dim cvelib-detail-product-row">{{ $t('VulnList.Cve.Detail.NoProducts') }}</div>
          </div>
          <div v-if="detail.rec?.productsSource === 'cn'" class="cvelib-detail-note cvelib-detail-note--inline">
            {{ $t('VulnList.Cve.Detail.ProductsFromCN') }}
          </div>
          <div class="cvelib-detail-sec">{{ $t('VulnList.Cve.Detail.Local') }}</div>
          <div class="cvelib-detail-local">
            <div class="cvelib-detail-local-row">
              <span>{{ $t('VulnList.Cve.Edit.Rank') }}</span>
              <b>{{ detail.rec?.rankOverride > 0 ? levelTextOf({ rankOverride: detail.rec.rankOverride }) : $t('VulnList.Cve.Edit.NoOverride') }}</b>
            </div>
            <div class="cvelib-detail-local-row">
              <span>{{ $t('common.remark') }}</span>
              <span class="cvelib-detail-note-text">{{ detail.rec?.note || '—' }}</span>
            </div>
          </div>
          <div class="cvelib-detail-actions">
            <button class="vuln-list-btn vuln-list-btn-secondary" @click="openEdit(detail.rec)">{{ $t('common.edit') }}</button>
            <button class="vuln-list-btn vuln-list-btn-secondary" @click="toggleRowStatus(detail.rec)">
              {{ detail.rec?.disabled ? $t('common.enabled') : $t('common.disabled') }}
            </button>
          </div>
          <div class="cvelib-detail-meta">
            <span>{{ $t('VulnList.Cve.Detail.Published') }}：{{ shortDate(detail.rec?.published) }}</span>
            <span>{{ $t('VulnList.Cve.Detail.Modified') }}：{{ shortDate(detail.rec?.modified) }}</span>
          </div>
        </aside>
      </div>
    </section>

    <!-- 分页 -->
    <div class="cvelib-pager">
      <span class="cvelib-pager-info">{{ $t('VulnList.Cve.PageInfo', { total }) }}</span>
      <button class="cvelib-pager-btn" :disabled="page <= 1" @click="goPage(page - 1)">‹</button>
      <span class="cvelib-pager-cur">{{ page }}</span>
      <button class="cvelib-pager-btn" :disabled="page * pageSize >= total" @click="goPage(page + 1)">›</button>
      <select v-model.number="pageSize" class="cvelib-input cvelib-input-select cvelib-pagesize" @change="reload">
        <option :value="20">20</option>
        <option :value="50">50</option>
        <option :value="100">100</option>
      </select>
    </div>

    <!-- 右键菜单 -->
    <div v-if="ctxMenu.show" v-ctx-fit class="cvelib-ctx-menu" :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px' }">
      <div class="cvelib-ctx-item" @click="ctxRefresh">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.13-3.36L23 10"/><path d="M20.49 15a9 9 0 0 1-14.13 3.36L1 14"/></svg>
        {{ $t('common.refreshList') }}
      </div>
      <div class="cvelib-ctx-item" @click="ctxDetail">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
        {{ $t('VulnList.Cve.ActionDetail') }}
      </div>
      <!-- 不显示漏洞详情开关（2026-10-31）：打开后点击行不再在底部展开详情；
           会话级状态，不写配置文件，重启程序自动恢复关闭 -->
      <div class="cvelib-ctx-item" :class="{ 'is-ctx-on': hideDetailOnSelect }" @click="ctxToggleHideDetail">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><path d="M14.12 14.12a3 3 0 1 1-4.24-4.24"/><line x1="1" y1="1" x2="23" y2="23"/></svg>
        {{ $t('VulnList.Cve.Ctx.HideDetail') }}
        <span v-if="hideDetailOnSelect" class="cvelib-ctx-check">✓</span>
      </div>
      <div class="cvelib-ctx-divider"></div>
      <div class="cvelib-ctx-item" @click="ctxUpdateLib">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2v6h-6"/><path d="M21 8a9 9 0 1 0 2.2 5"/></svg>
        {{ $t('VulnList.Cve.Ctx.UpdateLib') }}
      </div>
      <div class="cvelib-ctx-item" @click="ctxUpdateLibFull">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/></svg>
        {{ $t('VulnList.Cve.Ctx.UpdateFull') }}
      </div>
      <div class="cvelib-ctx-divider"></div>
      <div class="cvelib-ctx-item" :class="{ 'is-ctx-disabled': !ctxMenu.row || ctxMenu.row.disabled }" @click="ctxSetStatus(false)">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>
        {{ $t('common.enabled') }}
      </div>
      <div class="cvelib-ctx-item" :class="{ 'is-ctx-disabled': !ctxMenu.row || !ctxMenu.row.disabled }" @click="ctxSetStatus(true)">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>
        {{ $t('common.disabled') }}
      </div>
      <div class="cvelib-ctx-divider"></div>
      <div class="cvelib-ctx-item" @click="ctxEdit">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
        {{ $t('common.edit') }}
      </div>
    </div>

    <!-- 编辑弹窗（2026-10-31 全字段化）：本地覆盖（等级/备注）+ 内容编辑（标题/等级/CVSS/
         CWE/时间/描述/修复建议/参考链接/产品区间）。内容编辑只写当前库语言并打 user_edited
         标记，云端同步不再覆盖该条。 -->
    <div v-if="editModal.show" class="cvelib-modal-overlay" @click.self="closeEdit">
      <div class="cvelib-modal cvelib-modal-wide">
        <div class="cvelib-modal-header">
          <span class="cvelib-modal-title">{{ $t('VulnList.Cve.Edit.Title') }}</span>
          <button class="cvelib-modal-close" @click="closeEdit">✕</button>
        </div>
        <div class="cvelib-modal-body">
          <div class="cvelib-edit-meta">
            <span class="cvelib-mono">{{ editModal.row?.cveId }}</span>
            <span class="cvelib-summary">{{ editModal.title || editModal.row?.title }}</span>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Edit.Rank') }}</label>
            <select v-model.number="editModal.rank" class="cvelib-input cvelib-input-select cvelib-edit-select">
              <option :value="0">{{ $t('VulnList.Cve.Edit.NoOverride') }}</option>
              <option :value="1">{{ $t('VulnList.Cve.Edit.RankLow') }}</option>
              <option :value="2">{{ $t('VulnList.Cve.Edit.RankMid') }}</option>
              <option :value="3">{{ $t('VulnList.Cve.Edit.RankHigh') }}</option>
              <option :value="4">{{ $t('VulnList.Cve.Edit.RankCritical') }}</option>
            </select>
            <small class="cvelib-edit-hint">{{ $t('VulnList.Cve.Edit.RankHint') }}</small>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">{{ $t('common.remark') }}</label>
            <textarea v-model="editModal.note" class="cvelib-input cvelib-edit-note" rows="2"
                      :placeholder="$t('VulnList.Cve.Edit.NotePh')"></textarea>
          </div>

          <div class="cvelib-edit-sec">{{ $t('VulnList.Cve.Edit.Content') }}</div>
          <small class="cvelib-edit-hint cvelib-edit-hint-sec">{{ $t('VulnList.Cve.Edit.ContentHint') }}</small>
          <div class="cvelib-edit-grid">
            <div class="cvelib-edit-field cvelib-edit-field-wide">
              <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Col.Title') }}</label>
              <input v-model="editModal.title" type="text" class="cvelib-input">
            </div>
            <div class="cvelib-edit-field">
              <label class="cvelib-edit-label">{{ $t('common.level') }}</label>
              <select v-model="editModal.severity" class="cvelib-input cvelib-input-select">
                <option value="">{{ $t('VulnList.Cve.LevelUnknown') }}</option>
                <option value="low">{{ $t('VulnList.Cve.RankLow') }}</option>
                <option value="medium">{{ $t('VulnList.Cve.RankMid') }}</option>
                <option value="high">{{ $t('VulnList.Cve.RankHigh') }}</option>
                <option value="critical">{{ $t('VulnList.Cve.RankCritical') }}</option>
              </select>
            </div>
            <div class="cvelib-edit-field">
              <label class="cvelib-edit-label">CVSS</label>
              <input v-model.number="editModal.cvss" type="number" min="0" max="10" step="0.1" class="cvelib-input">
            </div>
            <div class="cvelib-edit-field cvelib-edit-field-wide">
              <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Edit.CvssVector') }}</label>
              <input v-model="editModal.vector" type="text" class="cvelib-input cvelib-mono">
            </div>
            <div class="cvelib-edit-field">
              <label class="cvelib-edit-label">CWE</label>
              <input v-model="editModal.cwe" type="text" class="cvelib-input cvelib-mono">
            </div>
            <div class="cvelib-edit-field">
              <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Col.Published') }}</label>
              <input v-model="editModal.published" type="text" class="cvelib-input cvelib-mono" placeholder="YYYY-MM-DD">
            </div>
            <div class="cvelib-edit-field">
              <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Detail.Modified') }}</label>
              <input v-model="editModal.modified" type="text" class="cvelib-input cvelib-mono" placeholder="YYYY-MM-DD">
            </div>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Detail.Desc') }}（{{ $t('VulnList.Cve.Detail.DescLang', { lang: libLang.toUpperCase() }) }}）</label>
            <textarea v-model="editModal.desc" class="cvelib-input cvelib-edit-note" rows="5"></textarea>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Detail.Solution') }}（{{ $t('VulnList.Cve.Detail.DescLang', { lang: libLang.toUpperCase() }) }}）</label>
            <textarea v-model="editModal.sol" class="cvelib-input cvelib-edit-note" rows="3"></textarea>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">{{ $t('VulnList.Cve.Detail.Refs') }}</label>
            <textarea v-model="editModal.refsText" class="cvelib-input cvelib-edit-note cvelib-mono" rows="3"></textarea>
          </div>
          <div class="cvelib-edit-field">
            <label class="cvelib-edit-label">
              {{ $t('VulnList.Cve.Detail.Products') }}（{{ editModal.products.length }}）
              <button class="cvelib-edit-add-btn" @click="addEditProduct">{{ $t('VulnList.Cve.Edit.AddProduct') }}</button>
            </label>
            <div class="cvelib-edit-products">
              <div v-for="(p, pi) in editModal.products" :key="pi" class="cvelib-edit-product-row">
                <input v-model="p.vendor" type="text" class="cvelib-input" :placeholder="$t('VulnList.Cve.Edit.FldVendor')">
                <input v-model="p.product" type="text" class="cvelib-input" :placeholder="$t('VulnList.Cve.Edit.FldProduct')">
                <input v-model="p.minVer" type="text" class="cvelib-input" :placeholder="$t('VulnList.Cve.Edit.FldMin')">
                <input v-model="p.maxVer" type="text" class="cvelib-input" :placeholder="$t('VulnList.Cve.Edit.FldMax')">
                <label class="cvelib-edit-incl" :title="$t('VulnList.Cve.Edit.MaxIncl')">
                  <input v-model="p.maxInclusive" type="checkbox">]
                </label>
                <button class="cvelib-edit-del-btn" :title="$t('common.delete')" @click="editModal.products.splice(pi, 1)">✕</button>
              </div>
              <div v-if="!editModal.products.length" class="cvelib-dim">{{ $t('VulnList.Cve.Detail.NoProducts') }}</div>
            </div>
          </div>
        </div>
        <div class="cvelib-modal-footer">
          <button class="vuln-list-btn vuln-list-btn-primary" @click="saveEdit">{{ $t('common.save') }}</button>
          <button class="vuln-list-btn vuln-list-btn-secondary" @click="closeEdit">{{ $t('common.cancel') }}</button>
        </div>
      </div>
    </div>

  </section>
</template>

<script setup lang="ts">
// ============================================================================
// CveLibPanel.vue —— 「CVE漏洞库」独立页（2026-10-25 新增，tab 8500，
//                    位于「SCA库」(8400) 与「POC模板列表」之间）
// ============================================================================
// 数据源：控制器本地 CVE 库（CtlConfig/cvelib/cve-en.db / cve-cn.db，云端 TestSecVulnService 每日
// 自动增量同步、控制器定时比对拉取）。本组件自治收发（与 ScaLibPanel 同模式）：
//   GetCveLibStatus      库状态（本地/云端版本、同步进度）
//   TriggerCveLibSync    一键更新（mode=incr 增量拉取 / full 全量重建，均指控制器←云端）
//   GetCveLibList        分页列表（关键字/年份/等级/状态过滤）
//   GetCveLibDetail      单条详情（多语言描述回退 + 产品区间 + 参考链接）
//   SetCveLibVulnStatus  批量禁用/启用（本地覆盖，禁用记录主机扫描匹配时跳过）
//   EditCveLibVuln       编辑本地覆盖（等级覆盖 1-4 / 备注；与云端同步隔离）
// ⚠️ 回执字段一律是控制器 json 标签的**小写驼峰**，且必须先 tcpBus.parseData 解码
//（同 ScaLibPanel 3.805/3.817 的两次踩坑）。
// ============================================================================
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, reactive, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { $alert } from '@/components/js/utils/alert'
import { scaLibPercent, nextDisplayPercent, formatElapsed, formatBytes, formatCount } from '@/components/js/utils/scaLibProgress'

const { t, locale } = useI18n()

// active 由 App.vue 传入（selectedTab === 8500）
const props = defineProps<{ active?: boolean }>()

// ===== 库状态（统计头）=====
const status = ref<any>({
  lang: 'en', enabled: false, syncing: false, syncMode: '', syncStage: '',
  syncPhase: '', syncDone: 0, syncTotal: 0, syncDetail: '', syncStartedAt: '', syncUpdatedAt: '',
  localVersion: 0, recordCount: 0, enabledCount: 0, disabledCount: 0, productCount: 0,
  cloudVersion: 0, cloudRecords: 0, cloudProducts: 0, cloudLastSync: '', lastSyncAt: '', lastError: '',
  cnMissing: 0, cnTranslated: 0, cnPending: 0,
})

// ===== 列表状态 =====
const rows = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref<number>(50)
const searchText = ref('')
const yearFilter = ref('')
const severityFilter = ref('')
const statusFilter = ref('all')

// ===== 列定义与列宽拖拽（2026-10-31）=====
// table-layout:fixed 下按 px 显式定宽；拖 th 右缘手柄调整，会话内生效（不落配置）。
// 顺序必须与 tbody 单元格一一对应。
const colDefs: Array<{ key: string; cls: string; labelKey?: string; text?: string; w: number }> = [
  { key: 'status', cls: 'col-status', labelKey: 'common.status', w: 70 },
  { key: 'id', cls: 'col-id', labelKey: 'VulnList.Cve.Col.CveId', w: 128 },
  { key: 'year', cls: 'col-year', labelKey: 'VulnList.Cve.Col.Year', w: 60 },
  { key: 'level', cls: 'col-level', labelKey: 'common.level', w: 78 },
  { key: 'cvss', cls: 'col-cvss', text: 'CVSS', w: 62 },
  { key: 'cwe', cls: 'col-cwe', text: 'CWE', w: 108 },
  { key: 'products', cls: 'col-products', labelKey: 'VulnList.Cve.Col.Products', w: 210 },
  { key: 'title', cls: 'col-title', labelKey: 'VulnList.Cve.Col.Title', w: 260 },
  { key: 'source', cls: 'col-source', labelKey: 'VulnList.Cve.Col.Source', w: 84 },
  { key: 'published', cls: 'col-published', labelKey: 'VulnList.Cve.Col.Published', w: 96 },
  { key: 'ingested', cls: 'col-ingested', labelKey: 'VulnList.Cve.Col.Ingested', w: 96 },
  { key: 'actions', cls: 'col-actions', labelKey: 'common.actions', w: 92 },
]
const colWidths = ref<number[]>(colDefs.map((c) => c.w))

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
// 库语言（2026-10-29）：**跟随软件显示语言**，不再有中文库/英文库的手动切换。
// 控制器按同一规则（CurrentLangCode）选库，所以这里只用于统计头的中文列展示与
// 详情回退链起点；请求里的 lang 仅作旧控制器兼容。
const libLang = computed<'cn' | 'en'>(() =>
  String(locale.value || 'cn').toLowerCase().startsWith('cn') ? 'cn' : 'en')
const isCN = computed<boolean>(() => libLang.value === 'cn')

// 本地禁用计数（独立轻查询拿 total）
const disabledLocalCount = ref(0)

// 年份下拉：当前年回溯到 1999（CVE 编号起始年）
const yearOptions = computed<number[]>(() => {
  const nowY = new Date().getFullYear()
  const arr: number[] = []
  for (let y = nowY; y >= 1999; y--) arr.push(y)
  return arr
})

// 云端库版本比本地新 → 提示可手动拉取（定时同步 30 分钟内也会自动补）
const cloudBehind = computed<boolean>(() => {
  const st = status.value
  return !st.syncing && Number(st.cloudVersion) > Number(st.localVersion) && Number(st.cloudVersion) > 0
})

// 旧控制器进度串（仅当没有 syncPhase 时兜底展示）
const legacyProgressText = computed<string>(() => {
  const st = status.value
  if (st.syncTotal > 0) return `${st.syncDone}/${st.syncTotal}`
  return String(st.syncStage || '')
})

const lastSyncText = computed<string>(() => {
  const st = status.value
  if (st.syncing) {
    // 新控制器由上方进度条承载细节，这里只说模式；旧控制器把进度串拼在括号里
    const prog = !st.syncPhase && legacyProgressText.value ? `（${legacyProgressText.value}）` : ''
    return (st.syncMode === 'full' ? t('VulnList.Cve.SyncingFull') : t('VulnList.Cve.Syncing')) + prog
  }
  if (String(st.lastError || '')) return t('VulnList.Cve.LastError') + ': ' + st.lastError
  if (!st.lastSyncAt) return t('VulnList.Cve.NeverSynced')
  const d = new Date(st.lastSyncAt)
  const time = isNaN(d.getTime()) ? st.lastSyncAt : d.toLocaleString()
  return t('VulnList.Cve.LastSync', { time })
})

// ===== 同步进度条（2026-10-29，与 SCA 组件库同模式）=====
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
    ? t('VulnList.Cve.Prog.TitleFull')
    : t('VulnList.Cve.Prog.TitleIncr')
))

// syncPhase → 本地化阶段文案；旧控制器（只有中文 syncStage）原样展示。
const syncStageText = computed<string>(() => {
  const st = status.value
  const phase = String(st.syncPhase || '')
  switch (phase) {
    case 'prepare': return t('VulnList.Cve.Prog.Phase.Prepare')
    case 'download': return t('VulnList.Cve.Prog.Phase.Download')
    case 'import': return t('VulnList.Cve.Prog.Phase.Import')
    case 'delta': return t('VulnList.Cve.Prog.Phase.Delta')
    default: return String(st.syncStage || '')
  }
})

// 百分比：total 已知才算；download 阶段 total 是压缩包字节数
const syncPercent = computed<number | null>(() => {
  const st = status.value
  if (!st.syncing) return null
  return scaLibPercent(Number(st.syncDone || 0), Number(st.syncTotal || 0))
})

// 显示用百分比：真实值每 1.5s 才刷新一次（一次跳好几 %），这里每 150ms 追一格，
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
// 其余阶段展示条目数。下载刚开始几十 KB 时也要有可见数字。
const syncSizeText = computed<string>(() => {
  const st = status.value
  const done = Number(st.syncDone || 0)
  const total = Number(st.syncTotal || 0)
  if (st.syncPhase === 'download') {
    return total > 0
      ? t('VulnList.Cve.Prog.Bytes', { done: formatBytes(done), total: formatBytes(total) })
      : t('VulnList.Cve.Prog.BytesDone', { done: formatBytes(done) })
  }
  if (st.syncPhase === 'delta' || st.syncPhase === 'import') {
    return total > 0
      ? t('VulnList.Cve.Prog.Entries', { done: formatCount(done), total: formatCount(total) })
      : t('VulnList.Cve.Prog.EntriesDone', { done: formatCount(done) })
  }
  if (total > 0) return t('VulnList.Cve.Prog.Entries', { done: formatCount(done), total: formatCount(total) })
  if (done > 0) return t('VulnList.Cve.Prog.EntriesDone', { done: formatCount(done) })
  return ''
})

// 悬停提示：单行进度条不展示阶段/已用时/心跳，但排障时需要，全部收进 title
const syncHoverTitle = computed<string>(() => {
  const parts = [syncTitleText.value, syncStageText.value, syncElapsedText.value, syncUpdatedText.value]
    .filter((v) => !!v)
  parts.push(t('VulnList.Cve.Prog.Hint'))
  return parts.join(' · ')
})

// 已用时：优先用控制器下发的 startedAt（切走页面再回来仍准确）
const syncElapsedText = computed<string>(() => {
  const started = Date.parse(String(status.value.syncStartedAt || ''))
  if (isNaN(started)) return ''
  const sec = Math.max(0, Math.floor((nowTick.value - started) / 1000))
  return t('VulnList.Cve.Prog.Elapsed', { time: formatElapsed(sec) })
})

// 最后进度更新：控制器只在进度真的变化时刷新 updatedAt（下载每 1MB、导入每 500 条），
// 长时间不动要明说"仍在等待控制器"，而不是让用户以为已经卡死。
const syncSinceUpdateSec = computed<number | null>(() => {
  const upd = Date.parse(String(status.value.syncUpdatedAt || ''))
  if (isNaN(upd)) return null
  return Math.max(0, Math.floor((nowTick.value - upd) / 1000))
})

const syncUpdatedText = computed<string>(() => {
  const sec = syncSinceUpdateSec.value
  if (sec === null) return ''
  if (sec >= 20) return t('VulnList.Cve.Prog.Waiting', { sec: String(sec) })
  if (sec <= 2) return t('VulnList.Cve.Prog.UpdatedNow')
  return t('VulnList.Cve.Prog.Updated', { sec: String(sec) })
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
  if (Number(status.value.recordCount) <= 0) return t('VulnList.Cve.EmptyLib')
  return t('VulnList.Cve.EmptyFilter')
})

// ===== 指令收发 =====
const offs: Array<() => void> = []

function send(cmd: string, data: any): void {
  void window.api?.TcpSend('MainGui', cmd, '', '', JSON.stringify({ CommandA: cmd, Data: data }))
}

function loadStatus(): void {
  send('GetCveLibStatus', { lang: libLang.value })
}

function loadDisabledCount(): void {
  // 独立发一条 disabled 过滤的轻查询，只为拿 total（统计头展示）
  send('GetCveLibList', { lang: libLang.value, page: 1, pageSize: 1, search: '', year: 0, severity: '', status: 'disabled' })
}

function loadList(): void {
  send('GetCveLibList', {
    lang: libLang.value, page: page.value, pageSize: pageSize.value,
    search: searchText.value.trim(), year: Number(yearFilter.value || 0),
    severity: severityFilter.value, status: statusFilter.value,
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

// ===== 同步（incr=从云端拉增量 / full=从云端全量重建）=====
async function triggerSync(mode: 'incr' | 'full'): Promise<void> {
  if (status.value.syncing) return
  if (mode === 'full') {
    const ok = await $alert.confirm(t('VulnList.Cve.FullConfirmTitle'), t('VulnList.Cve.FullConfirmMsg'))
    if (!ok) return
  }
  // 乐观置位：右键点下去立刻出现进度条（控制器受理 + 拉 meta 可能耗时数秒）
  const nowIso = new Date().toISOString()
  status.value = {
    ...status.value,
    syncing: true, syncMode: mode, syncStage: 'prepare', syncPhase: 'prepare',
    syncDone: 0, syncTotal: 0, syncDetail: '',
    syncStartedAt: nowIso, syncUpdatedAt: nowIso,
  }
  startTick()
  send('TriggerCveLibSync', { mode, lang: libLang.value })
  $alert.info(t('VulnList.Cve.SyncTriggeredTitle'), t('VulnList.Cve.SyncTriggered'), 3000)
  // 先拉真实阶段（受理失败/已在同步中时回执里的 status 会覆盖乐观值）
  setTimeout(loadStatus, 800)
  setTimeout(() => { loadStatus(); loadList() }, 3000)
}

// ===== 行操作 =====
function toggleRowStatus(row: any): void {
  send('SetCveLibVulnStatus', { lang: libLang.value, cveIds: [row.cveId], disabled: !row.disabled })
  // 乐观更新：行内立即翻转，回执到达后 reload 校正
  row.disabled = !row.disabled
}

// ===== 编辑弹窗（2026-10-31 全字段化）=====
// 本地覆盖：等级覆盖 + 备注（对 en/cn 两库同改，控制器原语义）。
// 内容编辑：标题/等级/CVSS/CWE/时间/当前库语言描述与修复建议/参考链接/产品区间 ——
// 只写当前库语言，打 user_edited 标记后云端同步不再覆盖该条。
const editModal = reactive<{
  show: boolean; row: any; rank: number; note: string
  title: string; severity: string; cvss: number; vector: string; cwe: string
  published: string; modified: string; desc: string; sol: string; refsText: string
  products: Array<{ vendor: string; product: string; minVer: string; maxVer: string; maxInclusive: boolean }>
}>({
  show: false, row: null, rank: 0, note: '',
  title: '', severity: '', cvss: 0, vector: '', cwe: '',
  published: '', modified: '', desc: '', sol: '', refsText: '', products: [],
})

function openEdit(row: any): void {
  editModal.row = row
  editModal.rank = Number(row.rankOverride || 0)
  editModal.note = String(row.note || '')
  // 行数据打底（列表行没有 descs/sols/refs/products），详情回包到达后覆盖为全量
  editModal.title = String(row.title || '')
  editModal.severity = String(row.severity || '')
  editModal.cvss = Number(row.cvssScore || 0)
  editModal.vector = String(row.cvssVector || '')
  editModal.cwe = String(row.cwe || '')
  editModal.published = String(row.published || '')
  editModal.modified = String(row.modified || '')
  editModal.desc = ''
  editModal.sol = ''
  editModal.refsText = ''
  editModal.products = []
  editModal.show = true
  closeCtxMenu()
  send('GetCveLibDetail', { cveId: row.cveId, lang: libLang.value })
}

// 详情回包 → 编辑弹窗内容字段（仅当弹窗打开且同一条记录）
function fillEditModalFromRecord(rec: any, rankOverride: number, note: string): void {
  editModal.rank = Number(rankOverride || 0)
  editModal.note = String(note || '')
  editModal.title = String(rec.title || '')
  editModal.severity = String(rec.severity || '')
  editModal.cvss = Number(rec.cvssScore || 0)
  editModal.vector = String(rec.cvssVector || '')
  editModal.cwe = String(rec.cwe || '')
  editModal.published = String(rec.published || '')
  editModal.modified = String(rec.modified || '')
  // 描述/修复建议按详情同一条回退链取当前库语言可见文本
  const pick = (m: any): string => {
    const map = m || {}
    const viewer = String(locale.value || 'cn').split('-')[0]
    return map[libLang.value] || map[viewer] || map['cn'] || map['en']
      || Object.values(map).find((v) => !!v) as string || ''
  }
  editModal.desc = String(pick(rec.descs) || '')
  editModal.sol = String(pick(rec.sols) || '')
  editModal.refsText = (rec.refs || []).join('\n')
  editModal.products = (rec.products || []).map((p: any) => ({
    vendor: String(p.vendor || ''),
    product: String(p.productRaw || p.product || ''),
    minVer: String(p.minVer || ''),
    maxVer: String(p.maxVer || ''),
    maxInclusive: !!p.maxInclusive,
  }))
}

function addEditProduct(): void {
  editModal.products.push({ vendor: '', product: '', minVer: '', maxVer: '', maxInclusive: false })
}

function closeEdit(): void { editModal.show = false }

function saveEdit(): void {
  const refs = editModal.refsText.split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  const products = editModal.products
    .map((p) => ({
      vendor: p.vendor.trim(),
      product: p.product.trim(),
      productRaw: p.product.trim(),
      minVer: p.minVer.trim(),
      maxVer: p.maxVer.trim(),
      maxInclusive: !!p.maxInclusive,
    }))
    .filter((p) => p.product !== '')
  send('EditCveLibVuln', {
    lang: libLang.value,
    cveId: editModal.row.cveId,
    rankOverride: editModal.rank,
    note: editModal.note,
    content: {
      title: editModal.title.trim(),
      severity: editModal.severity,
      cvssScore: Number(editModal.cvss) || 0,
      cvssVector: editModal.vector.trim(),
      cwe: editModal.cwe.trim(),
      published: editModal.published.trim(),
      modified: editModal.modified.trim(),
      desc: editModal.desc,
      sol: editModal.sol,
      refs,
      products,
    },
  })
  editModal.show = false
}

// ===== 行详情（内嵌在表格下方；2026-10-28 由弹窗改为内嵌）=====
const detailShow = ref(false)
const selectedCveId = ref('')
const detail = reactive<{ rec: any; userEdited: boolean }>({ rec: null, userEdited: false })

// 「不显示漏洞详情」开关（2026-10-31）：打开后点击行只高亮、不在底部展开详情。
// 会话级状态，刻意不写 localStorage/配置文件——重启程序自动恢复为关闭（用户要求）。
const hideDetailOnSelect = ref(false)

function ctxToggleHideDetail(): void {
  hideDetailOnSelect.value = !hideDetailOnSelect.value
  closeCtxMenu()
  if (hideDetailOnSelect.value) closeDetail()
}

function selectRow(row: any): void {
  if (!row) return
  closeCtxMenu()
  selectedCveId.value = row.cveId
  if (hideDetailOnSelect.value) return
  detail.rec = { ...row }
  detail.userEdited = !!row.userEdited
  detailShow.value = true
  send('GetCveLibDetail', { cveId: row.cveId, lang: libLang.value })
}
// 表格内「详情」按钮与右键菜单复用同一入口
const openDetail = selectRow

function closeDetail(): void {
  detailShow.value = false
  selectedCveId.value = ''
  detail.rec = null
  detail.userEdited = false
}

// ===== 详情面板高度调整（2026-10-30）=====
// 拖动表格与详情之间的分隔条改变详情高度；0 = 跟随 CSS 默认（max-height 46%）。
const detailHeight = ref(0)
const detailPaneStyle = computed<Record<string, string> | undefined>(() => (
  detailHeight.value > 0
    ? { height: detailHeight.value + 'px', maxHeight: detailHeight.value + 'px' }
    : undefined
))

// 高度边界：详情至少 170px（与 CSS min-height 一致）；上限按拖拽开始时的
// 表格高度实时算（详情 + 表格 - 160），保证表格不会被压没。
const DETAIL_MIN_H = 170
const DETAIL_TABLE_MIN_H = 160

function startDetailResize(e: MouseEvent): void {
  const el = document.querySelector('.cvelib-detail') as HTMLElement | null
  const tableEl = document.querySelector('.cvelib-table-wrap') as HTMLElement | null
  const startY = e.clientY
  const startH = el ? el.getBoundingClientRect().height : 260
  const maxH = Math.max(DETAIL_MIN_H,
    startH + (tableEl ? tableEl.getBoundingClientRect().height : 240) - DETAIL_TABLE_MIN_H)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'row-resize'
  const onMove = (ev: MouseEvent): void => {
    // 分隔条在详情上方：向下拖 = 详情变矮
    const next = startH - (ev.clientY - startY)
    detailHeight.value = Math.round(Math.min(maxH, Math.max(DETAIL_MIN_H, next)))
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

// 双击恢复默认高度（跟随 CSS 46% 上限）
function resetDetailHeight(): void {
  detailHeight.value = 0
}

// 描述回退链：当前库语言 → 查看者语言 → 中文 → 英文 → 任意非空
const detailDesc = computed<string>(() => {
  const descs = detail.rec?.descs || {}
  const viewer = String(locale.value || 'cn').split('-')[0]
  return descs[libLang.value] || descs[viewer] || descs['cn'] || descs['en']
    || Object.values(descs).find((v: any) => !!v) || ''
})

// 修复建议回退链（同上）
const detailSolution = computed<string>(() => {
  const sols = detail.rec?.sols || {}
  const viewer = String(locale.value || 'cn').split('-')[0]
  return sols[libLang.value] || sols[viewer] || sols['cn'] || sols['en']
    || Object.values(sols).find((v: any) => !!v) || ''
})

// 中文缺失字段（由英文补齐或本身缺失），GUI 用短标签提示
const missingFieldsText = computed<string>(() => (detail.rec?.missingFields || []).join(', '))

// 来源标记：中文数据 / 英文回退 / 官方英文
function sourceKeyOf(row: any): string {
  if (row?.source === 'cn') return 'cn'
  if (row?.source === 'en-fallback') return 'fallback'
  return 'official'
}
function sourceTextOf(row: any): string {
  const key = sourceKeyOf(row)
  if (key === 'cn') return t('VulnList.Cve.Source.CN')
  if (key === 'fallback') return t('VulnList.Cve.Source.Fallback')
  return t('VulnList.Cve.Source.Official')
}
function sourceTipOf(row: any): string {
  const key = sourceKeyOf(row)
  if (key === 'cn') return t('VulnList.Cve.Source.CNTip')
  if (key === 'fallback') return t('VulnList.Cve.Source.FallbackTip')
  return t('VulnList.Cve.Source.OfficialTip')
}

// 软件语言切换 → 库语言随之变化（2026-10-29）：清空旧语言库的列表与详情再重拉。
// 时序安全：主进程先发 ChangeLanguage 给控制器、再切渲染层 locale，故此处请求
// 一定排在控制器切语言之后，拿到的是新语言库（未同步过 → 空列表）。
watch(locale, () => {
  closeDetail()
  rows.value = []
  total.value = 0
  disabledLocalCount.value = 0
  status.value = {
    ...status.value, lang: libLang.value, syncing: false,
    syncPhase: '', syncStage: '', syncDone: 0, syncTotal: 0, syncDetail: '',
    syncStartedAt: '', syncUpdatedAt: '',
    recordCount: 0, enabledCount: 0, disabledCount: 0, productCount: 0,
    cnMissing: 0, cnTranslated: 0,
  }
  page.value = 1
  reload()
})

function rangeText(p: any): string {
  if (!p.minVer && !p.maxVer) return t('VulnList.Cve.Detail.RangeAll')
  if (p.minVer === p.maxVer) return '@' + p.minVer
  return '[' + (p.minVer || '*') + ',' + p.maxVer + (p.maxInclusive ? ']' : ')')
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

function ctxDetail(): void {
  const row = ctxMenu.row
  if (!row) { closeCtxMenu(); return }
  openDetail(row)
}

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
  if (row && row.rankOverride > 0) return ['low', 'medium', 'high', 'critical'][row.rankOverride - 1]
  if (row && Number(row.rank) > 0) return ['low', 'medium', 'high', 'critical'][Number(row.rank) - 1]
  const s = String(row?.severity || '').toLowerCase()
  if (s === 'critical') return 'critical'
  if (s === 'high') return 'high'
  if (s === 'medium' || s === 'moderate') return 'medium'
  if (s === 'low') return 'low'
  return 'unknown'
}

function levelTextOf(row: any): string {
  const key = levelKeyOf(row)
  return {
    critical: t('VulnList.Cve.Edit.RankCritical'),
    high: t('VulnList.Cve.Edit.RankHigh'),
    medium: t('VulnList.Cve.RankMid'),
    low: t('VulnList.Cve.RankLow'),
    unknown: t('VulnList.Cve.LevelUnknown'),
  }[key] || row?.severity || '—'
}

function rankTipOf(row: any): string {
  if (row.rankOverride > 0) {
    return t('VulnList.Cve.OverrideTip', { origin: row.severity || '—' })
  }
  return row.severity || ''
}

function productTitleOf(row: any): string { return (row.products || []).join('\n') }

function shortDate(s?: string): string { return s ? String(s).slice(0, 10) : '—' }

// ===== 生命周期与订阅 =====
// ⚠️ 回执 data 必须先 tcpBus.parseData 解码（见 ScaLibPanel 3.817 根修说明）。
function unwrap(data: any): any {
  const body = tcpBus.parseData(data)
  return body?.Data ?? body ?? null
}

onMounted(() => {
  offs.push(tcpBus.on('GetCveLibListResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetCveLibListResult' || !data) return
    const d = unwrap(data)
    if (!d) return
    const totalV = d?.total ?? d?.Total
    if (typeof totalV === 'undefined') return
    // 跳过禁用计数探测回执（pageSize===1，见 loadDisabledCount）
    if (Number(d?.pageSize ?? d?.PageSize) === 1) return
    rows.value = d.rows || d.Rows || []
    total.value = Number(totalV || 0)
    page.value = Number(d.page ?? d.Page ?? 1)
    if (d.status) status.value = d.status
  }, false))

  // disabled 计数：pageSize===1 且 status=disabled 的回执只取 total
  offs.push(tcpBus.on('GetCveLibListResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetCveLibListResult' || !data) return
    const d = unwrap(data)
    if (Number(d?.pageSize ?? d?.PageSize) === 1 && typeof (d?.total ?? d?.Total) !== 'undefined') {
      disabledLocalCount.value = Number(d.total ?? d.Total ?? 0)
    }
  }, false))

  offs.push(tcpBus.on('SetCveLibVulnStatusResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'SetCveLibVulnStatusResult' || !data) return
    const d = unwrap(data)
    if (d?.status) status.value = d.status
    if (d?.success ?? d?.Success) { loadList(); loadDisabledCount() }
    else $alert.error(t('VulnList.Cve.OpFailed'), String((d?.message ?? d?.Message) || ''))
  }, false))

  offs.push(tcpBus.on('EditCveLibVulnResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'EditCveLibVulnResult' || !data) return
    const d = unwrap(data)
    if (d?.success ?? d?.Success) {
      $alert.success(t('VulnList.Cve.Saved'), t('VulnList.Cve.SavedTip'), 2500)
      loadList()
      // 详情面板开着同一条：内容编辑后重拉详情（含 userEdited 徽标）
      if (detailShow.value && selectedCveId.value) {
        send('GetCveLibDetail', { cveId: selectedCveId.value, lang: libLang.value })
      }
    } else $alert.error(t('VulnList.Cve.OpFailed'), String((d?.message ?? d?.Message) || ''))
  }, false))

  offs.push(tcpBus.on('TriggerCveLibSyncResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'TriggerCveLibSyncResult' || !data) return
    const d = unwrap(data)
    if (d?.status) status.value = d.status
    if (!(d?.success ?? d?.Success)) {
      $alert.error(t('VulnList.Cve.OpFailed'), String((d?.message ?? d?.Message) || ''))
    }
  }, false))

  offs.push(tcpBus.on('GetCveLibStatusResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetCveLibStatusResult' || !data) return
    const d = unwrap(data)
    if (typeof d?.recordCount === 'undefined') return
    const wasSyncing = !!status.value.syncing
    status.value = d
    // 同步进行中：2s 跟轮进度（下载/导入阶段每几秒都在变）；刚结束：刷新列表与禁用计数
    if (d.syncing) {
      setTimeout(() => { if (status.value.syncing) loadStatus() }, 1500)
    } else if (wasSyncing) {
      loadList()
      loadDisabledCount()
    }
  }, false))

  offs.push(tcpBus.on('GetCveLibDetailResult', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'GetCveLibDetailResult' || !data) return
    const d = unwrap(data)
    if (!d || !(d?.success ?? d?.Success)) return
    // 编辑弹窗打开中：详情回包用于填充全字段编辑表单
    if (editModal.show && editModal.row && d.record?.cveId === editModal.row.cveId) {
      fillEditModalFromRecord(d.record, d.rankOverride, d.note)
    }
    if (!detailShow.value) return
    if (d.record && d.record.cveId === detail.rec?.cveId) {
      // 云端投影覆盖 + 本地覆盖字段合并保留
      detail.rec = { ...d.record, disabled: d.disabled, note: d.note, rankOverride: d.rankOverride }
      detail.userEdited = !!d.userEdited
    }
  }, false))

  reload()
})

onUnmounted(() => {
  stopTick()
  stopSmooth()
  for (const off of offs) { try { off() } catch { /* 忽略 */ } }
})

// ===== 首屏补拉与可见刷新（同 ScaLibPanel 的机制）=====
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
  unsubTcpStatus = tcpBus.onStatusChange((st: any) => {
    if (st?.connected) ensureFirstScreenData()
  })
})
onUnmounted(() => {
  eventBus.off('tcp-listeners-ready', ensureFirstScreenData)
  try { unsubTcpStatus?.() } catch { /* 忽略 */ }
})

// 点击其他区域关闭右键菜单
if (typeof window !== 'undefined') {
  window.addEventListener('click', closeCtxMenu)
}
onUnmounted(() => { window.removeEventListener('click', closeCtxMenu) })

// 显式暴露 reload：父容器在用户切回本页签时调用
defineExpose({ reload })
</script>

<style src="@/components/css/VulnList/CveLibPanel.css" scoped></style>
