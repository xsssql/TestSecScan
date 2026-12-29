<!-- TaskList.vue -->
<template>
  <div class="task-container" @click="closeContextMenu">
    <main class="main-content">
      <section class="task-panel">

        <!-- 搜索 + 过滤工具栏 -->
        <div class="toolbar-section">
          <div class="search-bar">
            <select v-model="SearchType" class="search-type-select">
              <option value="TaskName">{{ $t('TaskList.Page.Filter.SearchType.TaskName') }}</option>
              <option value="ScanDomain">{{ $t('TaskList.Page.Filter.SearchType.ScanDomain') }}</option>
              <option value="fuzzy">{{ $t('TaskList.Page.Filter.SearchType.Fuzzy') }}</option>
              <option value="exact">{{ $t('TaskList.Page.Filter.SearchType.Exact') }}</option>
            </select>
            <input v-model="SearchText" type="text" class="search-input" :placeholder="searchPlaceholder"
                @keyup.enter="handleSearch"
            />
            <button @click="handleSearch" class="search-btn">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            </button>
            <button v-if="SearchText.trim()" @click="clearSearch" class="clear-btn">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            </button>
          </div>

          <div class="filter-row">
            <!-- 任务状态过滤 -->
            <div class="filter-group">
              <span class="filter-label">{{ $t('TaskList.Page.Filter.Status') }}</span>
              <div class="filter-checks">
                <label v-for="s in statusOptions" :key="s.value" class="filter-check-item" :class="`check-status-${s.value}`">
                  <input type="checkbox" :value="s.value" v-model="selectedStatuses" @change="handleSearch" />
                  <span class="check-dot" :style="{ background: s.color }"></span>
                  <span>{{ t(s.labelKey) }}</span>
                </label>
              </div>
            </div>

            <div class="filter-divider"></div>

            <!-- 扫描类别过滤（2026-10-24）：web=Web任务 host=主机任务（控制器侧过滤） -->
            <div class="filter-group">
              <span class="filter-label">{{ $t('TaskList.Page.Filter.Category') }}</span>
              <div class="filter-checks">
                <label v-for="cat in scanCategoryOptions" :key="cat.value" class="filter-check-item">
                  <input type="checkbox" :value="cat.value" v-model="selectedScanCategories" @change="handleSearch" />
                  <span class="check-dot" :style="{ background: cat.color }"></span>
                  <span>{{ t(cat.labelKey) }}</span>
                </label>
              </div>
            </div>

            <div class="filter-divider"></div>

            <!-- 任务类型过滤 -->
            <div class="filter-group">
              <span class="filter-label">{{ $t('TaskList.Page.Filter.Type') }}</span>
              <div class="filter-checks">
                <!-- 循环变量原为 t，会遮蔽 i18n 的 t() 翻译函数，改名 ty -->
                <label v-for="ty in taskTypeOptions" :key="ty.value" class="filter-check-item">
                  <input type="checkbox" :value="ty.value" v-model="selectedTaskTypes" @change="handleSearch" />
                  <span class="check-dot" :style="{ background: ty.color }"></span>
                  <span>{{ t(ty.labelKey) }}</span>
                </label>
                <label class="filter-check-item" :class="{ 'filter-check-item--active': showDeletedTasks }">
                <input type="checkbox" v-model="showDeletedTasks" @change="handleSearch" />
                <span>{{ $t('TaskList.Page.Filter.ShowDeleted') }}</span>
                </label>
              </div>



            <div class="filter-divider"></div>

            <!-- 排序 -->

              <span class="filter-label">{{ $t('TaskList.Page.Filter.Sort') }}</span>
              <select v-model="sortField"  @change="sortFieldOrder" class="sort-select">
                <option value="CreateTime">{{ $t('TaskList.Page.Filter.SortBy.CreateTime') }}</option>
                <option value="ScanStartTime">{{ $t('TaskList.Page.Filter.SortBy.ScanStartTime') }}</option>
                <option value="ScanStartEndTime">{{ $t('TaskList.Page.Filter.SortBy.ScanStartEndTime') }}</option>
              </select>
              <button @click="toggleSortOrder" class="sort-order-btn" :title="t(sortOrder === 'desc' ? 'TaskList.Page.Filter.SortDesc' : 'TaskList.Page.Filter.SortAsc')">
                <svg v-if="sortOrder === 'desc'" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><polyline points="19 12 12 19 5 12"/></svg>
                <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>
              </button>
            </div>
          </div>
        </div>

        <!-- 任务表格区域 -->
        <div class="settings-card table-card">
          <div class="card-header">
            <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
            <h3 class="card-title">{{ $t('TaskList.Page.Title') }}</h3>
            <!-- 已选中条数提示 -->
            <div v-if="selectedTasks.size > 0" class="selected-hint">
              {{ t('TaskList.Page.Selected', { n: selectedTasks.size }) }}
              <button @click="selectedTasks = new Set()" class="clear-select-btn">{{ $t('TaskList.Page.ClearSelection') }}</button>
            </div>
            <div class="result-count">
              {{ t('TaskList.Page.CurrentShown', { n: filteredTasks.length }) }}
            </div>
          </div>
          <div class="card-body" style="padding: 0;">
            <div class="table-wrapper">
              <table class="data-table-small" ref="tableRef">
                <thead>
                <tr>
                  <!-- 全选复选框 -->
                  <th style="width: 60px;">
                    <input
                        type="checkbox"
                        @change="handleSelectAll"
                        :checked="selectedTasks.size > 0 && selectedTasks.size === currentPageTasks.length"
                    />
                    <span style="margin-left: 4px;">ID</span>
                  </th>
                  <!-- 可拖动列头 -->
                  <th
                      v-for="field in selectedFields"
                      :key="field.key"
                      :style="{ width: field.width, position: 'relative' }"
                  >
                    {{ t(field.labelKey) }}
                    <!-- 拖动调整列宽手柄 -->
                    <span
                        class="col-resize-handle"
                        @mousedown.stop="startResize($event, field)"
                        :title="$t('TaskList.Page.DragColumnWidth')"
                    ></span>
                  </th>
                  <!-- 列设置按钮列 -->
                  <th style="width: 36px;">
                    <button @click.stop="openColumnModal" class="column-settings-btn" :title="$t('TaskList.Page.ColumnSettings')">
                      <svg class="tab-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
                    </button>
                  </th>
                </tr>
                </thead>
                <tbody>
                <tr
                    v-for="(task, index) in currentPageTasks"
                    :key="task.TaskIde || index"
                    :class="{ 'row-selected': selectedTasks.has(task.TaskIde) }"
                    @dblclick="handleRowDoubleClick(task)"
                    @contextmenu.prevent="handleContextMenu($event, task)"
                    style="cursor: pointer;"
                    :title="$t('TaskList.Page.RowHint')"
                >
                  <td>
                    <input
                        type="checkbox"
                        :checked="selectedTasks.has(task.TaskIde)"
                        @change="(e) => onTaskSelectChange(e, task.TaskIde)"
                    />
                    <span style="margin-left: 4px; color: #6c757d;">{{ (Number(CurrentPage) - 1) * Number(PageSize) + Number(index) + 1 }}</span>
                  </td>
                  <td
                      v-for="field in selectedFields"
                      :key="field.key"
                      :class="{ 'cell-copyable': isCopyField(field.key) }"
                      :title="cellTitle(task, field.key)"
                      @click.stop="copyField(task, field.key)"
                  >

                    <!-- 任务名称 -->
                    <div v-if="field.key === 'TaskName'" class="task-name cell-ellipsis">{{ task.TaskName }}</div>
                    <!-- 任务备注 -->
                    <div v-if="field.key === 'TaskRemark'" class="task-name cell-ellipsis">{{ task.TaskRemark }}</div>
                    <!-- 扫描域名（点击复制完整内容；>20 个由控制器截断并带说明） -->
                    <span v-else-if="field.key === 'ScanDomain'" class="target-ip cell-ellipsis">{{ task.ScanDomain || '—' }}</span>

                    <!-- 漏洞统计：实体色背景徽章，无歧义图标
                         2026-09-17：四个等级来自控制器对 scan_vuln_result 的按需聚合（此前该列恒为 0
                         导致「扫出很多漏洞仍显示暂无漏洞」）；误报/忽略/已修复为人工排除或已闭环状态，
                         单独用灰色徽章展示、**不计入四级与漏洞总数**（口径与结果面板/总览一致）。
                         分级口径集中在 utils/taskVulnStats.ts（纯模块，node:test 钉住语义）。 -->
                    <div v-else-if="field.key === 'VulnLevel'" class="vuln-stats">
                      <div v-for="b in activeRankBadges(task)" :key="b.key" class="vuln-item">
                        <div class="vuln-level-badge" :class="`vuln-${b.cls}`">{{ b.label }}</div>
                        <div class="vuln-count-badge" :class="`vuln-count-${b.cls}`">{{ b.count }}</div>
                      </div>
                      <!-- 信息级徽章（2026-10-28）：主机扫描端口/指纹等资产信息派生条目，
                           展示口径与等级徽章一致，但**不计入四级与漏洞总数** -->
                      <div v-for="b in infoStateBadges(task)" :key="'info-' + b.key" class="vuln-item">
                        <div class="vuln-level-badge" :class="`vuln-${b.cls}`">{{ b.label }}</div>
                        <div class="vuln-count-badge" :class="`vuln-count-${b.cls}`">{{ b.count }}</div>
                      </div>
                      <!-- 排除项徽章：误报/忽略/已修复（有则显示，让"扫到但被排除"可见，
                           否则用户会以为漏统计了） -->
                      <span v-for="b in excludedStateBadges(task)" :key="b.key"
                            class="vuln-state-badge" :class="`state-${b.cls}`"
                            :title="vulnStateTip(task)">{{ b.label }} {{ b.count }}</span>
                      <!-- 空态：四级/信息级与三类排除项全为 0 才算"暂无漏洞" -->
                      <span v-if="hasNoVulnAtAll(task)" class="no-vulns">{{ $t('TaskList.Page.NoVuln') }}</span>
                    </div>

                    <!-- 漏洞总数 = 危+高+中+低+**已修复**（与总览卡片 TotalVulns 同式，2026-09-17 用户要求"列表也含已修复"）；
                         误报/忽略属人工排除不计入。故本列可能大于左侧四级徽章之和，差额即「已修复」徽章数字。 -->
                    <span v-else-if="field.key === 'VulnTotal'" class="vuln-total-badge"
                          :class="totalVulnCount(task) > 0 ? 'has-vulns' : 'no-vulns-total'"
                          :title="vulnTotalTip(task)">
                      {{ totalVulnCount(task) }}
                    </span>

                    <!-- 扫描模板数量 -->
                    <span v-else-if="field.key === 'SelectedVulNum'" class="template-count cell-ellipsis">{{ task.SelectedVulNum }}</span>

                    <!-- 扫描类型（2026-10-28）：web/host 类别胶囊单列展示（从「任务类型」列拆出）。
                         空值兜底 web（老任务控制器未写 ScanCategory 时与列表过滤同口径）。 -->
                    <span v-else-if="field.key === 'ScanCategory'" class="cell-ellipsis">
                      <span class="task-type-badge" :class="task.ScanCategory === 'host' ? 'task-type-host' : 'task-type-web'">
                        {{ t(task.ScanCategory === 'host' ? 'TaskList.Page.Category.Host' : 'TaskList.Page.Category.Web') }}
                      </span>
                    </span>

                    <!-- 任务类型 -->
                    <span v-else-if="field.key === 'TaskType'" class="cell-ellipsis">
                      <span class="task-type-badge" :class="`task-type-${task.TaskType}`">
                        <svg v-if="task.TaskType !== 'scheduled'" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>
                        <svg v-else width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg>
                        {{ t(task.TaskType === 'scheduled' ? 'TaskList.Page.TaskType.Scheduled' : 'TaskList.Page.TaskType.Normal') }}
                      </span>
                    </span>

                    <!-- 状态：暂停/停止指令已下发但节点尚未真正停下时显示「指令下发中」，
                         等控制器收到节点回执落 3/0 后才显示暂停/已停止（2026-10-21） -->
                    <span v-else-if="field.key === 'TaskStatus'" :class="`status-badge ${statusBadgeClass(task)}`">
                      <!-- 待确认 / 正在排队：旋转动画圆圈 -->
                      <svg v-if="pendingActionOf(task) || task.TaskStatus === 5" class="spin-icon" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>
                      <!-- 正在扫描：脉冲点 -->
                      <span v-else-if="task.TaskStatus === 2" class="pulse-dot"></span>
                      <!-- 扫描异常：感叹号 -->
                      <svg v-else-if="task.TaskStatus === 6" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
                      {{ statusBadgeText(task) }}
                    </span>

                    <!-- 进度 -->
                    <div v-else-if="field.key === 'ScanProgress'" class="progress-container">
                      <div class="progress-bar">
                        <div
                            class="progress-fill"
                            :class="getProgressClass(task.TaskStatus)"
                            :style="{ width: parseProgress(task.ScanProgress) + '%' }"
                        ></div>
                      </div>
                      <span class="progress-text">{{ task.ScanProgress || '0%' }}</span>
                    </div>

                    <!-- AI 状态（2026-09-12 新增：任务级 AI 链路状态，与扫描「进度」列区分两条链路） -->
                    <div v-else-if="field.key === 'AiStatus'" class="ai-status-cell">
                      <span class="ai-status-badge" :class="aiStatusOf(task).cls">{{ aiStatusOf(task).label }}</span>
                    </div>

                    <!-- AI 渗透进度（2026-09-12 二次修正：只显示一条任务级总进度，不再逐会话展示） -->
                    <div v-else-if="field.key === 'AiProgress'" class="ai-progress-container">
                      <template v-if="aiProgressOf(task).length === 0">
                        <span class="ai-progress-empty">—</span>
                      </template>
                      <template v-else>
                        <div class="ai-progress-row">
                          <div class="ai-progress-bar">
                            <div
                              class="ai-progress-fill"
                              :class="'ai-fill-' + aiOverallStatus(task)"
                              :style="{ width: aiOverallPercent(task) + '%' }"
                            ></div>
                          </div>
                          <span class="ai-progress-text">{{ aiOverallPercent(task) }}%</span>
                        </div>
                      </template>
                    </div>

                    <!-- 任务添加时间 -->
                    <span v-else-if="field.key === 'CreateTime'" class="scan-time cell-ellipsis">{{ formatDateTime(task.CreateTime) }}</span>

                    <!-- 扫描开始时间 -->
                    <span v-else-if="field.key === 'ScanStartTime'" class="scan-time cell-ellipsis">
                      {{ isValidTime(task.ScanStartTime) ? formatDateTime(task.ScanStartTime) : '—' }}
                    </span>

                    <!-- 扫描结束时间 -->
                    <span v-else-if="field.key === 'ScanStartEndTime'" class="scan-time cell-ellipsis">
                      {{ isValidTime(task.ScanStartEndTime) ? formatDateTime(task.ScanStartEndTime) : '—' }}
                    </span>

                    <!-- 当前生效并发（2026-10-21）：自适应降并发后显示「当前/配置」并高亮，
                         便于及时发现目标被降级；节点每 2 秒随进度上报。 -->
                    <span v-else-if="field.key === 'CurrentConcurrency'"
                          class="concurrency-cell"
                          :class="{ 'concurrency-degraded': isConcurrencyDegraded(task) }"
                          :title="concurrencyTip(task)">
                      {{ concurrencyText(task) }}
                    </span>

                    <!-- Http请求数 -->
                    <span v-else-if="field.key === 'HttpReqPackNum'" class="scan-time cell-ellipsis">{{ task.HttpReqPackNum }}</span>

                    <!-- 操作提示 -->
                    <span v-else-if="field.key === 'actions'" class="actions-hint">{{ $t('TaskList.Page.RightClickHint') }}</span>

                  </td>
                  <td></td>
                </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <!-- 分页控件 -->
        <div class="settings-card">
          <div class="card-body">
            <div class="pagination-container">
              <div class="pagination-info">
                {{ t('TaskList.Page.PageInfo', { from: ((CurrentPage - 1) * PageSize) + 1, to: Math.min(CurrentPage * PageSize, filteredTasks.length), total: Total }) }}
              </div>
              <div class="pagination-controls">
                <div class="page-size-selector">
                  <label>{{ $t('TaskList.Page.PageSize') }}</label>
                  <select v-model="PageSize" @change="handlePageSizeChange" class="form-select">
                    <option value="2">2</option>
                    <option value="10">10</option>
                    <option value="20">20</option>
                    <option value="50">50</option>
                    <option value="100">100</option>
                    <option value="200">200</option>
                    <option value="500">500</option>
                  </select>
                </div>
                <div class="page-navigation">
                  <button @click="previousPage" :disabled="CurrentPage <= 1" class="btn">{{ $t('TaskList.Page.PrevPage') }}</button>
                  <span class="page-info">{{ CurrentPage }} / {{ TotalPages }} [{{ Total  }}]</span>
                  <button @click="nextPage" :disabled="CurrentPage >= TotalPages" class="btn">{{ $t('TaskList.Page.NextPage') }}</button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>
    </main>

    <!-- ─── 右键菜单 ─────────────────────────────────────────── -->
    <div
        v-if="showContextMenu"
        v-ctx-fit
        class="context-menu"
        :style="{ top: contextMenuY + 'px', left: contextMenuX + 'px' }"
        @click.stop
    >
      <div class="context-menu-item" @click="F5Tasklist">
        <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 2v6h-6"/><path d="M3 12a9 9 0 0 1 15.55-6.36L21 8"/><path d="M3 22v-6h6"/><path d="M21 12a9 9 0 0 1-15.55 6.36L3 16"/></svg>
        <span class="menu-text">{{ $t('TaskList.Page.Menu.Refresh') }}</span>
      </div>

      <template v-if="showDeletedTasks">
        <div class="context-menu-divider"></div>

        <div class="context-menu-item context-menu-item--primary" @click="ctxTaskOp('recover')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Recover') }}</span>
        </div>

        <div class="context-menu-divider"></div>

        <div class="context-menu-item context-menu-item--danger" @click="openDeleteModal">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.DeleteForever') }}</span>
          <span v-if="deleteTargetIds.length > 1" class="menu-badge-danger">{{ t('TaskList.Page.ItemsUnit', { n: deleteTargetIds.length }) }}</span>
        </div>
      </template>

      <template v-else>
        <div class="context-menu-divider"></div>
        <!-- 查看详情（2026-12-16；2026-12-26 按用户要求上移到「查看扫描结果」之上）：
             打开该任务的详情页签（8000+ 动态页签，含 TaskIde 与全部任务配置） -->
        <div class="context-menu-item" @click="handleViewTaskDetail">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/><polyline points="10 9 9 9 8 9"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewTaskDetail') }}</span>
        </div>
        <div class="context-menu-item" @click="handleViewScanResult">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewScanResult') }}</span>
        </div>
        <!-- 查看主机资产（2026-10-24）：仅主机任务显示，打开资产明细 Tab（App.vue 6000+ 序号） -->
        <div v-if="contextMenuTask && contextMenuTask.ScanCategory === 'host'" class="context-menu-item" @click="handleViewHostAssets">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/><circle cx="8.5" cy="10" r="0.5" fill="currentColor"/><circle cx="12" cy="10" r="0.5" fill="currentColor"/><circle cx="15.5" cy="10" r="0.5" fill="currentColor"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewHostAssets') }}</span>
        </div>
        <!-- 导出端口扫描结果（2026-10-28）：纯主机任务 / Web 任务勾选主机扫描均可导出，
             内容为每行 host:port 的纯文本，可直接导入 nmap/httpx 等外部工具 -->
        <div v-if="contextMenuTask && canExportHostPorts(contextMenuTask)" class="context-menu-item" @click="handleExportHostPorts">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ExportHostPorts') }}</span>
        </div>
        <div class="context-menu-item" @click="handleViewCaResult">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewCaResult') }}</span>
        </div>
        <div class="context-menu-divider"></div>
        <div class="context-menu-item" @click="handleViewScanResultTestData">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewScanResultTestData') }}</span>
        </div>
        <div class="context-menu-item" @click="handleViewHookPack">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewHookPackets') }}</span>
        </div>
        <div class="context-menu-item" @click="handleViewAiHistory">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewAiHistory') }}</span>
        </div>
        <!-- 查看 MCP 认领队列（2026-12-28 深链接）：切到 MCP 接口面板「认领队列」页签并按本任务筛选 -->
        <div class="context-menu-item" @click="handleViewMcpQueue">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M3 12h18"/><path d="M3 18h18"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewMcpQueue') }}</span>
        </div>
        <div class="context-menu-divider"></div>
        <div class="context-menu-item" @click="handleEditTask">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.EditTask') }}</span>
        </div>

        <div class="context-menu-item"
             :class="{ 'context-menu-item--disabled': !!downloadingTaskLog }"
             @click="handleDownloadTaskLog">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
          <span class="menu-text">{{ downloadingTaskLog ? $t('TaskList.Page.Menu.DownloadLogZipBusy') : $t('TaskList.Page.Menu.DownloadLogZip') }}</span>
        </div>

        <div class="context-menu-divider"></div>

        <div class="context-menu-item" @click="handleCaScanStart">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.StartCaScan') }}</span>
        </div>
        <div class="context-menu-divider"></div>
        <div v-if="contextMenuTask && [0,1, 4, 6, 7].includes(contextMenuTask.TaskStatus) && !pendingActionOf(contextMenuTask)" class="context-menu-item context-menu-item--primary" @click="ctxTaskOp('start')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="5 3 19 12 5 21 5 3"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Start') }}</span>
        </div>

        <div v-if="contextMenuTask &&  [1, 2, 5, 8].includes(contextMenuTask.TaskStatus) && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('pause')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Pause') }}</span>
        </div>

        <div v-if="contextMenuTask && contextMenuTask.TaskStatus === 3 && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('resume')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="5 3 19 12 5 21 5 3"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Resume') }}</span>
        </div>
        <div v-if="contextMenuTask && contextMenuTask.TaskStatus === 3 && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('ResumeTaskScheduling')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="5 3 19 12 5 21 5 3"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ResumeSchedule') }}</span>
        </div>

        <div v-if="contextMenuTask && [1, 2, 3, 5, 8].includes(contextMenuTask.TaskStatus) && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('stop')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Stop') }}</span>
        </div>

        <div v-if="contextMenuTask && [1, 5].includes(contextMenuTask.TaskStatus) && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('cancelQueue')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.CancelQueue') }}</span>
        </div>

        <div v-if="contextMenuTask && [0, 4, 6, 7].includes(contextMenuTask.TaskStatus) && !pendingActionOf(contextMenuTask)" class="context-menu-item" @click="ctxTaskOp('rescan')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.Rescan') }}</span>
        </div>

        <div v-if="contextMenuTask && contextMenuTask.TaskStatus === 6" class="context-menu-item context-menu-item--warn" @click="ctxTaskOp('viewError')">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/><polyline points="10 9 9 9 8 9"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.ViewErrorLog') }}</span>
        </div>

        <div class="context-menu-divider"></div>

        <div class="context-menu-item context-menu-item--danger" @click="openDeleteModal">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>
          <span class="menu-text">{{ $t('TaskList.Page.Menu.MoveToRecycleBin') }}</span>
          <span v-if="deleteTargetIds.length > 1" class="menu-badge-danger">{{ t('TaskList.Page.ItemsUnit', { n: deleteTargetIds.length }) }}</span>
        </div>
      </template>

      <!-- 插件右键菜单扩展点（taskList）：宿主按 manifest 声明合并渲染，点击后推送 menu:click -->
      <template v-if="pluginItems.length">
        <div class="context-menu-divider"></div>
        <div
            v-for="pi in pluginItems"
            :key="pi.pluginId + ':' + pi.item.id"
            class="context-menu-item"
            @click="onPluginMenuClick(pi)"
        >
          <span class="menu-text">{{ pi.item.label }}</span>
        </div>
      </template>
    </div>

    <!-- ─── 删除确认模态框 ─────────────────────────────────── -->
    <div v-if="showDeleteModal" class="modal-overlay" @click.self="closeDeleteModal">
      <div class="modal-container modal-container--danger" @click.stop>
        <div class="modal-header">
          <h2 class="modal-title modal-title--danger">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
            {{ $t('TaskList.Page.Delete.Title') }}
          </h2>
          <button class="modal-close" @click="closeDeleteModal"><span>&times;</span></button>
        </div>
        <div class="modal-body">
          <p class="delete-confirm-desc">
            {{ t('TaskList.Page.Delete.ConfirmTip', { n: deleteTargetIds.length }) }}
          </p>
          <p class="delete-confirm-hint">
            {{ $t('TaskList.Page.Delete.KeywordTip') }}
          </p>
          <input
              v-model="deleteConfirmInput"
              type="text"
              class="delete-confirm-input"
              :placeholder="$t('TaskList.Page.Delete.KeywordPlaceholder')"
              autocomplete="off"
              spellcheck="false"
              @keyup.enter="confirmDelete"
          />
        </div>
        <div class="modal-footer">
          <button @click="closeDeleteModal" class="btn btn-secondary">{{ $t('TaskList.Page.Delete.Cancel') }}</button>
          <button
              @click="confirmDelete"
              class="btn btn-danger"
              :disabled="deleteConfirmInput !== 'DELETE'"
          >
            {{ $t('TaskList.Page.Delete.Confirm') }}
          </button>
        </div>
      </div>
    </div>

    <!-- ─── 列设置模态框 ──────────────────────────────────────── -->
    <div v-if="showColumnModal" class="modal-overlay" @click.self="showColumnModal = false">
      <div class="modal-container modal-container--compact" @click.stop>
        <div class="modal-header">
          <h2 class="modal-title">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/></svg>
            {{ $t('TaskList.Page.ColumnModal.Title') }}
          </h2>
          <div style="display: flex; gap: 6px; align-items: center;">
            <button @click="selectAllColumns(true)" class="btn btn-xs">{{ $t('TaskList.Page.ColumnModal.SelectAll') }}</button>
            <button @click="selectAllColumns(false)" class="btn btn-xs">{{ $t('TaskList.Page.ColumnModal.SelectNone') }}</button>
            <button class="modal-close" @click="showColumnModal = false"><span>&times;</span></button>
          </div>
        </div>
        <div class="modal-body">
          <div class="column-grid">
            <label
                v-for="field in availableFields"
                :key="field.key"
                class="column-grid-item"
                :class="{ 'column-grid-item--checked': tempSelectedFields.some(f => f.key === field.key) }"
            >
              <input
                  type="checkbox"
                  :checked="tempSelectedFields.some(f => f.key === field.key)"
                  @change="(e) => toggleField(field, (e.target as HTMLInputElement).checked)"
              />
              <span>{{ t(field.labelKey) }}</span>
            </label>
          </div>
        </div>
        <div class="modal-footer">
          <button @click="resetColumnFilter" class="btn btn-warning">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
            {{ $t('TaskList.Page.ColumnModal.Reset') }}
          </button>
          <button @click="showColumnModal = false" class="btn btn-secondary">{{ $t('TaskList.Page.ColumnModal.Cancel') }}</button>
          <button @click="applyColumnFilter" class="btn btn-primary">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
            {{ $t('TaskList.Page.ColumnModal.Apply') }}
          </button>
        </div>
      </div>
    </div>

  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
// 可见性守卫（2026-10-08）：本面板用 v-show 常驻，切走后仍在后台 5s/60s 轮询 ⇒ 隐藏期间跳过
import { useVisibleGuard } from '@/composables/useVisibleGuard'
// 守卫工厂必须在 setup 同步期创建（watch/异步回调里 getCurrentInstance() 恒为 null）
const guardVisible = useVisibleGuard()
import { useI18n } from 'vue-i18n'
import { totalVulnCount, hasNoVulnAtAll, vulnStateTip, vulnTotalTip, activeRankBadges, infoStateBadges, excludedStateBadges } from '@/utils/taskVulnStats'

// 界面文案统一走语言文件（纯 key，组件里不内联中文）：约定与迁移台账见 scripts/i18n-gen.mjs 顶部注释
const { t } = useI18n()
import tcpBus from "@/components/js/utils/tcpBus";
import { eventBus } from '@/components/js/utils/eventBus'
import { safeParseMessage } from "@/components/js/tools";
import { $alert } from "@/components/js/utils/alert";
import {
  aiTaskStatusCell as aiTaskStatusCellOf,
  aiOverallPercent as aiTaskOverallPercent,
  aiOverallStatus as aiTaskOverallStatus,
} from "@/components/js/utils/aiTaskStatus";
import { usePluginContextMenu } from '@/plugin/usePluginContextMenu';
import { exportHostScanPorts } from '@/components/js/utils/hostPortsExport';

let unsubscribeTcp: any = null
// TCP 重连刷新（2026-11-07，见 CLAUDE.md 3.996）：断连期间控制器推送全部丢失
// （任务完成/进度更新收不到），重连后若不主动重拉，任务列表会**冻结在断连前的
// 快照**——真机报障：两个已完成的任务在列表里显示"扫描中"一整天。这里与
// UserCenter.ensureInitialProfile 同款：TCP 就绪（重连成功/监听器注册完成）即重拉当前页。
let unsubTcpStatus: any = null
let unsubListenersReady: any = null
let reconnectRefreshGuard: any = null

function refreshAfterTcpReconnect(): void {
  // 单飞去重：重连瞬间 onStatusChange 与 tcp-listeners-ready 可能先后到达，8s 兜底放行
  if (reconnectRefreshGuard) return
  reconnectRefreshGuard = window.setTimeout(() => { reconnectRefreshGuard = null }, 8000)
  GetTaskList(CurrentPage.value)
}

const emit = defineEmits(['editTask', 'viewScanResult','viewScanResultTestData','viewCaResult','viewHookPack','viewAiHistory','viewMcpQueue','viewHostAssets','viewTaskDetail'] as const)

// ─── 右键菜单 ────────────────────────────────────────────────
const showContextMenu = ref<boolean>(false)
const contextMenuX = ref<number>(0)
const contextMenuY = ref<number>(0)
const contextMenuTask = ref<any>(null)
// 搜索框 placeholder：按当前搜索类型拼「搜索<目标>...」
// （原来在模板里内联三元拼中文，切语言不会跟着变）
const searchPlaceholder = computed(() => {
  const typeKey = SearchType.value === 'TaskName' ? 'TaskName'
    : SearchType.value === 'ScanDomain' ? 'ScanDomain'
      : SearchType.value === 'fuzzy' ? 'Fuzzy' : 'Exact'
  return t('TaskList.Page.Filter.SearchPlaceholder', { target: t(`TaskList.Page.Filter.SearchTarget.${typeKey}`) })
})

const showDeletedTasks = ref<boolean>(false) // 默认未选中 已删除任务

// 插件右键菜单扩展点（taskList）：任务/选中集合作为上下文下发给插件
const { pluginItems, onPluginItemClick } = usePluginContextMenu('taskList')
function onPluginMenuClick(pi: any): void {
  onPluginItemClick(pi, {
    taskId: contextMenuTask.value?.TaskIde,
    taskStatus: contextMenuTask.value?.TaskStatus,
    selectedIds: selectedTasks.value ? Array.from(selectedTasks.value) : [],
  })
  closeContextMenu()
}

// ─── 删除确认模态框 ──────────────────────────────────────────
const showDeleteModal = ref<boolean>(false)
const deleteConfirmInput = ref<string>('')
const deleteTargetIds = ref<any[]>([])

// ─── 搜索 ────────────────────────────────────────────────────
const SearchType = ref<string>('TaskName')
const SearchText = ref<string>('')

// ─── 任务状态定义 ────────────────────────────────────────────
// TaskStatus:
//   0 = 已停止    （用户主动停止）
//   1 = 等待调度  （定时任务等待调度）
//   2 = 正在扫描
//   3 = 暂停扫描
//   4 = 扫描完成
//   5 = 正在排队  （立即扫描后后端已接受，等待进入调度队列）
//   6 = 扫描异常  （扫描器崩溃 / 超时 / 连接失败等非正常退出）
//   7 = 已取消    （排队中或等待调度时用户主动取消，区别于已停止）
//   8 = 已挂起    （目标连续失败/响应持续超时，节点暂停发包并每 5 分钟探测一次）
// labelKey 而非 label：这些数组在初始化时就固定，存"已翻译文案"切语言不会更新；
// 存 key、在模板里 t(labelKey) 才能跟随语言切换。
const statusOptions: Array<{ value: number; labelKey: string; color: string }> = [
  { value: 0, labelKey: 'TaskList.Page.Status.Stopped',   color: '#dc3545' },
  { value: 1, labelKey: 'TaskList.Page.Status.Waiting',   color: '#6c757d' },
  { value: 2, labelKey: 'TaskList.Page.Status.Scanning',  color: '#0d6efd' },
  { value: 3, labelKey: 'TaskList.Page.Status.Paused',    color: '#ffc107' },
  { value: 4, labelKey: 'TaskList.Page.Status.Completed', color: '#198754' },
  { value: 5, labelKey: 'TaskList.Page.Status.Queuing',   color: '#fd7e14' },
  { value: 6, labelKey: 'TaskList.Page.Status.Error',     color: '#b02a37' },
  { value: 7, labelKey: 'TaskList.Page.Status.Cancelled', color: '#adb5bd' },
  { value: 8, labelKey: 'TaskList.Page.Status.Suspended', color: '#6f42c1' },
]
const selectedStatuses = ref<number[]>(statusOptions.map(s => s.value))

// ─── 任务类型过滤 ────────────────────────────────────────────
const taskTypeOptions: Array<{ value: string; labelKey: string; color: string }> = [
  { value: 'normal',    labelKey: 'TaskList.Page.TaskType.Normal',    color: '#0d6efd' },
  { value: 'scheduled', labelKey: 'TaskList.Page.TaskType.Scheduled', color: '#6f42c1' },
]
const selectedTaskTypes = ref<string[]>(['normal', 'scheduled'])

// ─── 扫描类别过滤（2026-10-24）：web=Web任务 host=主机任务（随请求下发，控制器侧过滤） ───
const scanCategoryOptions: Array<{ value: string; labelKey: string; color: string }> = [
  { value: 'web',  labelKey: 'TaskList.Page.Category.Web',  color: '#0d6efd' },
  { value: 'host', labelKey: 'TaskList.Page.Category.Host', color: '#fd7e14' },
]
const selectedScanCategories = ref<string[]>(['web', 'host'])

// ─── 排序 ────────────────────────────────────────────────────
const sortField = ref<string>('CreateTime')
const sortOrder = ref<string>('desc')
const toggleSortOrder = (): void => {
  sortOrder.value = sortOrder.value === 'desc' ? 'asc' : 'desc'
  CurrentPage.value = 1 // 切换排序通常重置到第一页
  GetTaskList(1)
}

function sortFieldOrder(){
  CurrentPage.value = 1
  GetTaskList(1)
}

// ─── 分页 ────────────────────────────────────────────────────
const CurrentPage = ref<number>(1)
const TotalPages  = ref<number>(1)//总页数
const Total = ref<number>(0)//总条数
const PageSize = ref<number>(20)
const selectedTasks = ref<Set<any>>(new Set())
const showColumnModal = ref<boolean>(false)

// ─── 可用字段 ────────────────────────────────────────────────
const availableFields: Array<{ key: string; labelKey: string; width: string }> = [
  { key: 'TaskName',         labelKey: 'TaskList.Page.Col.TaskName',         width: '180px' },
  { key: 'TaskRemark',       labelKey: 'TaskList.Page.Col.TaskRemark',       width: '180px' },
  { key: 'ScanDomain',       labelKey: 'TaskList.Page.Col.ScanDomain',       width: '140px' },
  // 扫描类型列（2026-10-28）：web/host 胶囊从「任务类型」列拆出单列展示（在任务类型左侧）
  { key: 'ScanCategory',     labelKey: 'TaskList.Page.Col.ScanCategory',     width: '90px'  },
  { key: 'TaskType',         labelKey: 'TaskList.Page.Col.TaskType',         width: '100px' },
  { key: 'VulnLevel',        labelKey: 'TaskList.Page.Col.VulnLevel',        width: '220px' },
  { key: 'VulnTotal',        labelKey: 'TaskList.Page.Col.VulnTotal',        width: '80px'  },
  { key: 'SelectedVulNum',   labelKey: 'TaskList.Page.Col.SelectedVulNum',   width: '90px'  },
  { key: 'TaskStatus',       labelKey: 'TaskList.Page.Col.TaskStatus',       width: '110px' },
  { key: 'ScanProgress',     labelKey: 'TaskList.Page.Col.ScanProgress',     width: '130px' },
  { key: 'CurrentConcurrency', labelKey: 'TaskList.Page.Col.Concurrency',    width: '90px'  },
  { key: 'HttpReqPackNum',   labelKey: 'TaskList.Page.Col.HttpReqPackNum',   width: '100px' },
  { key: 'AiStatus',         labelKey: 'TaskList.Page.Col.AiStatus',         width: '120px' },
  { key: 'AiProgress',       labelKey: 'TaskList.Page.Col.AiProgress',       width: '180px' },
  { key: 'CreateTime',       labelKey: 'TaskList.Page.Col.CreateTime',       width: '150px' },
  { key: 'ScanStartTime',    labelKey: 'TaskList.Page.Col.ScanStartTime',    width: '150px' },
  { key: 'ScanStartEndTime', labelKey: 'TaskList.Page.Col.ScanStartEndTime', width: '150px' },
  { key: 'actions',          labelKey: 'TaskList.Page.Col.Actions',          width: '80px'  },
]

const defaultSelectedFields = availableFields.filter(f =>
    ['TaskName','TaskRemark','ScanDomain','ScanCategory','TaskType','VulnLevel','TaskStatus','ScanProgress','CurrentConcurrency','HttpReqPackNum','AiStatus','AiProgress','CreateTime','actions'].includes(f.key)
)
const selectedFields = ref<any[]>([...defaultSelectedFields])
const tempSelectedFields = ref<any[]>([...defaultSelectedFields])

// ─── 任务列表数据 ────────────────────────────────────────────
const tasks = ref<any[]>([])

// ─── AI 渗透进度（2026-09-04 新增：TaskList 双进度条）─────────
interface AiProgressItem {
  sessionId: string
  vulnHash: string
  vulnName: string
  status: string // running/paused/outside_window/pending/done/failed/stopped/refused
  lastProgress?: { percent?: number; message?: string; type?: string; seq?: number }
  createTime: string
  updateTime: string
}
const aiProgressMap = ref<Map<string, AiProgressItem[]>>(new Map())

// 按 TaskIde 取该任务下的 AI 进度列表（无则空数组）
const aiProgressOf = (task: any): AiProgressItem[] => {
  const tid = task?.TaskIde || ''
  return aiProgressMap.value.get(tid) || []
}

// 单个会话的「完成度」（用于任务级总进度）：终态（完成/失败/终止/拒绝）都算已跑完=100；
// 运行中取其上报进度（无则 50）；排队/等待=10。这样"总进度"表达的是 AI 处理的完成比例。
// 任务级状态/进度聚合逻辑抽到 utils/aiTaskStatus.ts（纯函数，带单测，防回归）。
// 状态单元格优先实时会话聚合；无会话时回退控制器持久化的 task.AiStatus / task.AiEnabled
// （勾了 AI 但会话还没建立 → 显示「待启动」，2026-09-13）。
const aiStatusOf = (task: any): { label: string; cls: string } =>
  aiTaskStatusCellOf(aiProgressOf(task), task?.AiStatus, task?.AiEnabled)
const aiOverallPercent = (task: any): number => aiTaskOverallPercent(aiProgressOf(task))
const aiOverallStatus = (task: any): string => aiTaskOverallStatus(aiProgressOf(task))

// ─── Mock 数据（含全部8种状态，对接后端后可移除） ────────────
const initMockData = (): void => {
  const mockTasks: any[] = []
  const taskTypes = ['normal', 'scheduled']
  // 全部状态值，让每种状态都有机会出现在 mock 数据里
  const allStatuses: number[] = [0, 1, 2, 3, 4, 5, 6, 7, 8]

/*  for (let i: number = 1; i <= 150; i++) {
    const TaskStatus: number = allStatuses[Math.floor(Math.random() * allStatuses.length)]

    // 进度：只有正在扫描(2)和暂停(3)时有中间进度
    let progressNum: number = 0
    if (TaskStatus === 4) {
      progressNum = 100
    } else if (TaskStatus === 2) {
      progressNum = Math.floor(Math.random() * 99) + 1
    } else if (TaskStatus === 3) {
      progressNum = Math.floor(Math.random() * 80) + 1
    } else if (TaskStatus === 6) {
      // 异常：保留异常前的进度
      progressNum = Math.floor(Math.random() * 90) + 5
    }

    const Critical: number = Math.floor(Math.random() * 3)
    const High: number     = Math.floor(Math.random() * 5)
    const Medium: number   = Math.floor(Math.random() * 12)
    const Low: number      = Math.floor(Math.random() * 20)

    const CreateTime: Date       = new Date(Date.now() - Math.random() * 86400000 * 30)
    const ScanStartTime: Date | null    = [2, 3, 4, 6].includes(TaskStatus)
        ? new Date(CreateTime.getTime() + Math.random() * 3600000)
        : null
    const ScanStartEndTime: Date | null = TaskStatus === 4
        ? new Date((ScanStartTime as Date).getTime() + Math.random() * 7200000)
  : null

    mockTasks.push({
      TaskIde:          `task-${i}`,
      TaskName:         `安全扫描任务 ${i.toString().padStart(3, '0')}`,
      TaskRemark:       '',
      TaskType:         taskTypes[Math.floor(Math.random() * taskTypes.length)],
      ScanDomain:       `192.168.${Math.floor(Math.random() * 255)}.${Math.floor(Math.random() * 255)}`,
      SelectedVulNum:   Math.floor(Math.random() * 50) + 10,
      ScanPriority:     'medium',
      ScanConcurrency:  10,
      PageEncoding:     'auto',
      TaskStatus,
      ScanProgress:     progressNum + '%',
      CreateTime:       CreateTime.toISOString(),
      ScanStartTime:    ScanStartTime    ? ScanStartTime.toISOString()    : '0001-01-01T00:00:00Z',
      ScanStartEndTime: ScanStartEndTime ? ScanStartEndTime.toISOString() : '0001-01-01T00:00:00Z',
      Critical, High, Medium, Low,
      HttpReqPackNum: Math.floor(Math.random() * 5000),
    })
  }
  tasks.value = mockTasks*/
}

// ─── 格式化时间 ──────────────────────────────────────────────
const formatDateTime = (iso: any): string => {
  if (!iso) return '—'
  return new Date(iso).toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit'
  })
}

/** 过滤 Go 零值时间 0001-01-01T00:00:00Z */
const isValidTime = (iso: any): boolean => {
  if (!iso) return false
  return new Date(iso).getFullYear() > 1
}

/** 将 ScanProgress 字符串（如 "45%"）解析为数字 */
const parseProgress = (progress: any): number => {
  if (!progress) return 0
  const n: number = parseFloat(progress)
  return isNaN(n) ? 0 : Math.min(100, Math.max(0, n))
}

// ─── 过滤 + 排序 ─────────────────────────────────────────────
const filteredTasks = computed(() => {
  // 不再进行任何 filter、sort，完全信任并展示后端返回的数据
  return tasks.value
})

// ─── 分页 ────────────────────────────────────────────────────

const currentPageTasks = computed(() => {
  return filteredTasks.value
})

const handleSearch = (): void => {
  CurrentPage.value = 1
  GetTaskList(CurrentPage.value)
}
const clearSearch  = (): void => {
  SearchText.value = '';
  CurrentPage.value = 1
  GetTaskList(CurrentPage.value)
}
const previousPage = (): void => {
  if (CurrentPage.value > 1) {
    CurrentPage.value--
  }
  GetTaskList(CurrentPage.value)
}
const nextPage     = (): void => {
  if (CurrentPage.value < TotalPages.value) {
    CurrentPage.value++
  }
  GetTaskList(CurrentPage.value)
}

// ─── 复选框 ──────────────────────────────────────────────────
const handleSelectAll = (event: any): void => {
  selectedTasks.value = event.target.checked
      ? new Set(currentPageTasks.value.map((t: any) => t.TaskIde))
      : new Set()
}
const handleSelectTask = (TaskIde: any, checked: boolean): void => {
  const s: Set<any> = new Set(selectedTasks.value)
  checked ? s.add(TaskIde) : s.delete(TaskIde)
  selectedTasks.value = s
}

// ─── 右键菜单 ────────────────────────────────────────────────
function handleContextMenu(event: any, task: any): void {
  if (!selectedTasks.value.has(task.TaskIde)) {
    selectedTasks.value = new Set([task.TaskIde])
  }
  contextMenuTask.value = task
  contextMenuX.value = event.clientX
  contextMenuY.value = event.clientY
  showContextMenu.value = true
}

function onTaskSelectChange(e: Event, taskId: string) {
  const target = e.target as HTMLInputElement
  handleSelectTask(taskId, target.checked)
}

function closeContextMenu(): void {
  showContextMenu.value = false
  contextMenuTask.value = null
}

// 代码审计扫描（第二期闭环）：右键任务 → 下发 CaScanStart，AiAgent 粗筛完成后自动落库
function handleCaScanStart(): void {
  const task = contextMenuTask.value
  if (!task) return
  window.api?.TcpSend('MainGui', 'CaScanStart', '', '',
    JSON.stringify({ CommandA: 'CaScanStart', Data: { TaskIde: task.TaskIde } }))
  void $alert.info(t('TaskList.Page.Alert.CaScanTitle'), t('TaskList.Page.Alert.CaScanBody'), 6000)
  closeContextMenu()
}

function handleViewScanResult(): void {
  if (contextMenuTask.value) emit('viewScanResult', contextMenuTask.value)
  closeContextMenu()
}

// 查看详情（2026-12-16）：打开任务详情页签（App.vue 以 8000+ 序号多实例管理，含 TaskIde 与全部任务配置）
function handleViewTaskDetail(): void {
  if (contextMenuTask.value) emit('viewTaskDetail', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// 查看主机资产（2026-10-24）：仅主机任务，打开资产明细 Tab（App.vue 以 6000+ 序号多实例管理）
function handleViewHostAssets(): void {
  if (contextMenuTask.value) emit('viewHostAssets', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// 是否展示「导出端口扫描结果」：纯主机任务，或 Web 任务勾选主机扫描（已有信息级条目）。
// 控制器对无端口记录的任务会回 empty，GUI 给出明确提示，不会导出空文件。
function canExportHostPorts(task: any): boolean {
  if (!task) return false
  if (task.ScanCategory === 'host') return true
  return Number(task.Info || 0) > 0
}

// 导出端口扫描结果（2026-10-28）：如同 nmap 的 host:port 清单，便于导入外部工具
async function handleExportHostPorts(): Promise<void> {
  const task = contextMenuTask.value
  if (!task) return
  const taskIde = task.TaskIde
  closeContextMenu()
  const res = await exportHostScanPorts(taskIde)
  if (res.ok) {
    void $alert.success(
      t('TaskList.Page.Alert.ExportPortsOkTitle'),
      t('TaskList.Page.Alert.ExportPortsOkBody', { ports: res.ports ?? 0, path: res.filePath || '' }),
      4000,
    )
  } else if (!res.canceled) {
    void $alert.error(t('TaskList.Page.Alert.ExportPortsFailTitle'), res.error || '', 5000)
  }
}

// 查看代码审计结果：打开该任务的审计结果 Tab（App.vue 以 4000+ 序号多实例管理，可同时打开多个）
function handleViewCaResult(): void {
  if (contextMenuTask.value) emit('viewCaResult', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// 查看扫描结果测试数据：打开结果 Tab，并让后端返回模拟的漏洞数据，便于观察界面效果
function handleViewScanResultTestData(): void {
  if (contextMenuTask.value) emit('viewScanResultTestData', contextMenuTask.value)
  closeContextMenu()
}

function handleEditTask(): void {
  if (contextMenuTask.value) emit('editTask', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

//查看Hook数据包
function handleViewHookPack(): void {
  if (contextMenuTask.value) emit('viewHookPack', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// 查看 AI 渗透历史（2026-09-23 改）：不再弹 AiHistoryModal 模态框，改 emit 给 App.vue 开
// 7000+ 动态并行页签（页签里是 AiAgentPanel 的任务聚焦副本）—— 模态框是只读历史，页签里
// 能继续对话/看实时流，且左侧树上有 [AI] 胶囊节点可辨识、可并行开多个任务。
function handleViewAiHistory(): void {
  if (contextMenuTask.value) emit('viewAiHistory', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// 查看 MCP 认领队列（2026-12-28 深链接）：emit 给 App.vue 切 tab 9000 并调用面板 openQueueForTask
function handleViewMcpQueue(): void {
  if (contextMenuTask.value) emit('viewMcpQueue', JSON.parse(JSON.stringify(contextMenuTask.value)))
  closeContextMenu()
}

// ─── 下载任务扫描日志（ZIP，2026-09-22 重做，见 CLAUDE.md 3.265）────────────────
//
// 流程（用户明确要求）：
//   1. 点右键菜单 → **先弹系统保存对话框**（取消就什么都不做，不发请求）；
//   2. 确认后 → 底部状态栏提示「正在收集扫描日志」→ 请控制器收集该任务的全部日志来源
//      （已上报的直接取本地副本；仍在扫的由控制器向各扫描节点/AiAgent 主动拉取）；
//   3. 下载未完成期间，右键菜单项**置灰**并显示「下载任务扫描日志(下载中)」；
//   4. 收到 zip → 写入第 1 步选定的路径 → 提示成功。
const downloadingTaskLog = ref<string>('')   // 正在下载的任务 ID（非空=菜单项置灰）
let downloadLogSavePath = ''                 // 用户选定的保存路径（先弹框、后收集）
let downloadLogTimer: ReturnType<typeof setTimeout> | null = null

// 回包超时兜底：老控制器不认识 CollectTaskLog（只会记一条"命令未找到"）或收集卡住时，
// 不能把菜单项永久卡在「下载中」——超时后恢复可点并给出提示。
//
// 为什么是 180s（2026-09-23 从 90s 上调）：控制器侧对**每个**端点的拉取等待上限是 25s，
// 且各端是**并发**拉取；再加上合并 2.6MB 文本、打包、base64（约 256KB → 340KB）与单帧传输，
// 一次真实任务的收集在慢盘/多节点场景下可能逼近分钟级。90s 会在控制器**已经成功**的情况下
// 提前把 GUI 侧超时点燃，表现为"一直下载中，过一会儿超时"而控制器日志里其实是成功的。
// 独立于传输层的客户端超时另有一道（见 preload/TcpClient 的写超时），这里只兜业务回包。
const TASK_LOG_DOWNLOAD_TIMEOUT_MS = 180 * 1000

async function handleDownloadTaskLog(): Promise<void> {
  // 置灰期间再点也不重复发起
  if (downloadingTaskLog.value) return
  const task = contextMenuTask.value
  if (!task) { closeContextMenu(); return }
  const taskIde = String(task.TaskIde || '')
  const taskName = String(task.TaskName || taskIde)
  closeContextMenu()
  if (!taskIde) return

  // ① 先弹保存对话框（用户要求：先选保存位置，再去收集）
  const defaultName = `TaskLog-${taskIde}.zip`
  let picked: any = null
  try {
    picked = await window.api?.selectSaveFile?.(defaultName)
  } catch (err: any) {
    console.error('[任务列表] 打开保存对话框失败:', err)
    $alert.error(t('TaskList.Page.Alert.DownloadFailTitle'), err?.message || String(err), 5000)
    return
  }
  if (!picked || picked.canceled || !picked.filePath) return // 用户取消：不发请求、不提示

  // ② 记录状态 → 菜单项置灰 + 状态栏提示
  downloadLogSavePath = String(picked.filePath)
  downloadingTaskLog.value = taskIde
  tcpBus.emitMsgTips('', t('TaskList.Page.Alert.CollectLogTip', { task: taskName }), 1)
  if (downloadLogTimer) clearTimeout(downloadLogTimer)
  downloadLogTimer = setTimeout(() => {
    if (downloadingTaskLog.value === taskIde) {
      finishDownloadTaskLog(taskIde, false, '', t('TaskList.Page.Alert.CollectLogTimeout'))
    }
  }, TASK_LOG_DOWNLOAD_TIMEOUT_MS)

  // ③ 请控制器收集 + 合并 + 打包（走 MainGui 通道；ScanLog 那条 ProcessedTraffic 被 v2 白名单拦掉）
  try {
    const payload = JSON.stringify({ CommandA: 'CollectTaskLog', Data: { TaskIde: taskIde } })
    // 落一条日志：本轮排查"一直下载中、控制器却显示成功"时，GUI 侧完全没有请求/回包痕迹，
    // 只能靠控制器日志反推。请求与回包各记一条，下次可直接对齐时间线。
    console.log(`[任务列表] 请求收集任务日志: task=${taskIde} save=${downloadLogSavePath}`)
    await window.api?.TcpSend('MainGui', 'CollectTaskLog', '', '', payload)
  } catch (err: any) {
    console.error('[任务列表] 请求收集任务日志失败:', err)
    finishDownloadTaskLog(taskIde, false, '', err?.message || String(err))
  }
}

/**
 * 收尾：清置灰状态 + 提示结果。
 * 无论成功失败都必须调用 —— 否则菜单项会永久卡在「下载中」。
 */
function finishDownloadTaskLog(taskIde: string, ok: boolean, savePath: string, errMsg: string): void {
  if (downloadLogTimer) { clearTimeout(downloadLogTimer); downloadLogTimer = null }
  if (downloadingTaskLog.value === taskIde) downloadingTaskLog.value = ''
  downloadLogSavePath = ''
  if (ok) {
    $alert.success(t('TaskList.Page.Alert.DownloadOkTitle'),
        t('TaskList.Page.Alert.DownloadOkBody', { taskIde, fileName: savePath }), 4000)
    tcpBus.emitMsgTips('', t('TaskList.Page.Alert.CollectLogDone', { task: taskIde }), 1)
  } else {
    $alert.error(t('TaskList.Page.Alert.DownloadFailTitle'), errMsg || t('TaskList.Page.Alert.DownloadFailBody'), 5000)
  }
}

// finishCollectTaskLog 处理控制器回包 CollectTaskLogResult
// （Go 侧结构体 `nodelog.TaskLogCollectResult` 的 JSON tag：success / TaskIde / FileName / Data / Sources / error）
//
// ⚠️ 排查记录（2026-09-23，用户报「一直显示在下载中」）：
// 这里原先读的是 `data?.taskIde` / `data?.data` / `data?.fileName`（**全小写开头**），
// 而 Go 侧的 JSON tag 是 `TaskIde` / `Data` / `FileName`（**大写开头**，与同文件
// `TaskLogPullResult` 等结构体一致）。tcpBus.parseData 只做 JSON.parse、不改键名，
// 故 `taskIde` 恒为空串 → 下面的守卫 `taskIde !== downloadingTaskLog.value` 恒成立 →
// **回包每次都被当成"错配"丢弃** → finishDownloadTaskLog 永不调用 → 菜单项永久置灰
// "下载中"。控制台那句「忽略任务日志回包: 回包 task= 当前下载中=t-xxx」就是本 bug 的指纹。
//
// 教训：跨端字段名以**Go 结构体的 json tag 为准**，不要按"看起来该是小写"猜；
// 同族的可用路径 `ScanLog.vue/saveZipFromController` 用的就是 `res.Error/FileName/Data`（PascalCase）。
// 护栏见 tests/taskLogCollectFields.test.ts（钉住两侧字段名一致）。
async function finishCollectTaskLog(data: any): Promise<void> {
  // 兼容两种大小写：Go 侧当前是 PascalCase（权威）；保留小写回退以防将来序列化形态变化，
  // 避免同一个"字段名对不上"的问题再以相反方向复发。
  const taskIde = String(data?.TaskIde ?? data?.taskIde ?? '')
  const success = !!(data?.success ?? data?.Success)
  const b64 = String(data?.Data ?? data?.data ?? '')
  const errMsg = String(data?.error ?? data?.Error ?? '')
  // 只接受"本次正在下载的那个任务"的回包（另一个 GUI 的下载不会发到这里，这里防的是迟到回包）
  if (!downloadingTaskLog.value || taskIde !== downloadingTaskLog.value) {
    // 记一条：迟到/错配的回包也是排障信号（例如 GUI 超时后回包才到）
    console.warn(`[任务列表] 忽略任务日志回包: 回包 task=${taskIde || '(空)'} 当前下载中=${downloadingTaskLog.value || '无'}`)
    return
  }
  console.log(`[任务列表] 收到任务日志回包: task=${taskIde} success=${success} bytes=${b64.length}`)

  const savePath = downloadLogSavePath
  if (!success) {
    finishDownloadTaskLog(taskIde, false, '', errMsg)
    return
  }
  try {
    const bin = Uint8Array.from(atob(b64), (c: string) => c.charCodeAt(0))
    // 注意：写盘入口是 window.api?.electronAPI.fs（顶层没有 window.api?.fs，见 ScanLog 的历史写法）
    const res: any = await (window.api as any)?.electronAPI?.fs?.writeFile(savePath, bin)
    if (res && res.success === false) {
      throw new Error(res.error || t('TaskList.Page.Alert.SaveFileFailBody'))
    }
    finishDownloadTaskLog(taskIde, true, savePath, '')
  } catch (err: any) {
    console.error('[任务列表] 保存任务日志失败:', err)
    finishDownloadTaskLog(taskIde, false, '', err?.message || String(err))
  }
}


/**
 * 右键菜单任务操作
 * @param operation 英文动作标识符:
 * 'recover' | 'start' | 'pause' | 'resume' | 'stop' | 'cancelQueue' | 'rescan' | 'viewError'
 */
function ctxTaskOp(operation: string): void {
  if (!contextMenuTask.value) {
    closeContextMenu()
    return
  }
  const task: any = contextMenuTask.value
  console.log(`[Task Operation] ${operation} - TaskIde: ${task.TaskIde}`)

  const targetIds: string[] = selectedTasks.value.size > 1 ? Array.from(selectedTasks.value) : [task.TaskIde]

  switch (operation) {
    case 'recover': {
      const result = {
        CommandA: 'RecoverTasks',//恢复任务
        Data: {
          TaskIdes: targetIds
        }
      }
      try {
        if (window.api?.TcpSend) {
          window.api?.TcpSend('MainGui', 'RecoverTasks', '', '', JSON.stringify(result))
        }

        // 前端乐观更新
        tasks.value = tasks.value.filter((t: any) => !targetIds.includes(t.TaskIde))

        // 清空勾选状态
        const s = new Set(selectedTasks.value)
        targetIds.forEach(id => s.delete(id))
        selectedTasks.value = s

        console.log(`[Recover] Successfully recovered ${targetIds.length} tasks.`)
      } catch (err) {
        console.error('Recover tasks failed:', err)
      }
      break
    }
    case 'start'://启动任务扫描
      TaskStatusChange("start",targetIds)
      break
    case 'pause'://暂停任务扫描
      // TODO: 调用暂停接口
      TaskStatusChange("pause",targetIds)
      break
    case 'resume'://继续任务扫描
      // TODO: 调用继续接口
      TaskStatusChange("resume",targetIds)
      break
    case 'stop'://停止任务扫描
      // TODO: 调用停止接口
      TaskStatusChange("stop",targetIds)
      break
    case 'cancelQueue':
      // TODO: 调用取消排队接口
      TaskStatusChange("cancelQueue",targetIds)
      break
    case 'rescan':
      // TODO: 调用重新扫描接口
      TaskStatusChange("rescan",targetIds)
      break
    case 'viewError':
      // TODO: 打开错误日志面板
      TaskStatusChange("viewError",targetIds)
      break
    default:
      break
  }
  closeContextMenu()
}

//TaskStatusChange 任务状态变更
async function TaskStatusChange(OperationType: string,targetIds: string[]){
  if(targetIds.length < 1) {
    $alert.error("Error", t('TaskList.Page.Alert.ChangeStatusNoSelection'), 3000)
    return
  }

  if(OperationType ==""){
    $alert.error("Error", t('TaskList.Page.Alert.ChangeStatusNoCommand'), 3000)
    return
  }

  const result: any = {
    CommandA:    'ChangeTaskStatus',
    Data:{
      OperationType: OperationType || '',
      TaskIdes: targetIds,
    }

  }
  // 暂停/停止：先立刻显示「指令下发中」，等控制器收到节点回执落 3/0 再切终态。
  // （2026-10-21：此前控制器写库即改状态，节点实际还在扫并推日志，界面与日志对不上）
  if (OperationType === 'pause' || OperationType === 'stop') {
    markLocalPending(targetIds, OperationType)
  }
  try {
    await window.api?.TcpSend('MainGui', 'ChangeTaskStatus', '', '', JSON.stringify(result))
  } catch (err) {
    // 发送失败：撤销本地乐观标记，避免一直停在「指令下发中」
    targetIds.forEach(id => clearLocalPending(id))
    console.error('Change task status failed:', err)
    return
  }
  // 300ms 先拉一次（尽快由服务端确认待确认态），2 秒后再拉一次兜底；
  // 若仍在待确认，ensurePendingPoll 的 1 秒短轮询会持续到回执到达。
  setTimeout(() => { void GetTaskList(CurrentPage.value).catch(() => {}) }, 300)
  await new Promise(resolve => setTimeout(resolve, 2000))
  await GetTaskList(CurrentPage.value)

}

function handleRowDoubleClick(task: any): void {
  // 如果当前是已删除视图，禁止双击编辑
  if (showDeletedTasks.value) return

  emit('editTask', JSON.parse(JSON.stringify(task)))
}

// ─── 单元格点击复制（2026-09-11：文字过长省略号后点击复制完整内容）─────────
// 复制成功给一次性提示（含截断说明原文，便于用户确认拿到了什么）；失败静默。
function copyCell(text: any, label?: string): void {
  const s = String(text ?? '')
  if (!s || s === '—') return
  navigator.clipboard?.writeText(s).then(() => {
    $alert.success(t('TaskList.Page.Alert.Copied'), (label ? label + '：' : '') + (s.length > 60 ? s.slice(0, 60) + '…' : s), 1800)
  }).catch(() => {})
}

// 可复制的列（文本类列；进度条/徽章/操作列不复制）
const COPY_FIELDS = new Set([
  'TaskName', 'TaskRemark', 'ScanDomain', 'ScanCategory', 'TaskType', 'TaskStatus',
  'VulnLevel', 'VulnTotal', 'SelectedVulNum', 'HttpReqPackNum', 'CurrentConcurrency',
  'CreateTime', 'ScanStartTime', 'ScanStartEndTime',
])
const isCopyField = (key: string): boolean => COPY_FIELDS.has(key)

// 取该列用于复制/悬浮提示的纯文本值（模板 `:title="cellTitle(task, field.key)"` 依赖它）
// 注：2026-09-17 该函数曾被误删（删除"漏洞统计口径"临时块时一起切掉），
// 后果是**有任务数据时任务列表渲染抛 TypeError、面板整块变空白**——恢复并加测试护栏。
function cellTitle(task: any, key: string): string {
  if (!isCopyField(key)) return ''
  return copyFieldText(task, key)
}

function copyFieldText(task: any, key: string): string {
  switch (key) {
    case 'TaskName': return task.TaskName || ''
    case 'TaskRemark': return task.TaskRemark || ''
    case 'ScanDomain': return task.ScanDomain || ''
    // 扫描类型列复制/悬浮：显示 Web任务/主机 文案（空值兜底 Web，与单元格渲染同口径）
    case 'ScanCategory': return t(task.ScanCategory === 'host' ? 'TaskList.Page.Category.Host' : 'TaskList.Page.Category.Web')
    case 'TaskType': return t(task.TaskType === 'scheduled' ? 'TaskList.Page.TaskType.Scheduled' : 'TaskList.Page.TaskType.Normal')
    case 'TaskStatus': return statusBadgeText(task)
    case 'VulnTotal': return String(totalVulnCount(task))
    case 'VulnLevel': return vulnStateTip(task)
    case 'SelectedVulNum': return String(task.SelectedVulNum ?? '')
    case 'HttpReqPackNum': return String(task.HttpReqPackNum ?? '')
    case 'CurrentConcurrency': return concurrencyText(task)
    case 'CreateTime': return isValidTime(task.CreateTime) ? formatDateTime(task.CreateTime) : ''
    case 'ScanStartTime': return isValidTime(task.ScanStartTime) ? formatDateTime(task.ScanStartTime) : ''
    case 'ScanStartEndTime': return isValidTime(task.ScanStartEndTime) ? formatDateTime(task.ScanStartEndTime) : ''
    default: return ''
  }
}
function copyField(task: any, key: string): void {
  const text = copyFieldText(task, key)
  if (text) copyCell(text, FIELD_LABELS.value[key])
}
const FIELD_LABELS = computed<Record<string, string>>(() => ({
  TaskName: t('TaskList.Page.Col.TaskName'), TaskRemark: t('TaskList.Page.Col.TaskRemark'),
  ScanDomain: t('TaskList.Page.Col.ScanDomain'), ScanCategory: t('TaskList.Page.Col.ScanCategory'),
  TaskType: t('TaskList.Page.Col.TaskType'),
  TaskStatus: t('TaskList.Page.Col.TaskStatus'), VulnTotal: t('TaskList.Page.Col.VulnTotal'),
  SelectedVulNum: t('TaskList.Page.Col.SelectedVulNum'), HttpReqPackNum: t('TaskList.Page.Col.HttpReqPackNum'),
  CurrentConcurrency: t('TaskList.Page.Col.Concurrency'),
  CreateTime: t('TaskList.Page.Col.CreateTime'), ScanStartTime: t('TaskList.Page.Col.ScanStartTime'),
  ScanStartEndTime: t('TaskList.Page.Col.ScanStartEndTime'),
}))



// ─── 修改后的删除入口 ──────────────────────────────────────────────
function openDeleteModal(): void {
  // 1. 获取当前要操作的 IDs
  if (selectedTasks.value.size > 1) {
    deleteTargetIds.value = Array.from(selectedTasks.value)
  } else if (contextMenuTask.value) {
    deleteTargetIds.value = [contextMenuTask.value.TaskIde]
  } else {
    deleteTargetIds.value = []
  }

  if (deleteTargetIds.value.length === 0) return

  // 2. 判断当前处于什么视图
  if (showDeletedTasks.value) {
    // 情况 A：在【已删除任务】视图下，属于永久删除，必须弹窗输入 DELETE
    deleteConfirmInput.value = ''
    showDeleteModal.value = true
    closeContextMenu()
  } else {
    // 情况 B：正常视图下，属于“移入回收站”，不需要弹窗输入，直接静默触发后端软删除
    closeContextMenu()
    executeSoftDelete() // 调用软删除方法
    // 2026-09-10：不再 3 秒后重拉——行已在前端同步移除，60 秒轮询定时同步会自然对齐
  }
}

// ─── 新增：执行软删除（仅修改状态） ──────────────────────────────────
async function executeSoftDelete(): Promise<void> {
  console.log('执行软删除(移入回收站):', deleteTargetIds.value)

  const result = {
    CommandA: 'SoftDeleteTasks', // 告诉后端这是软删除
    Data: {
      TaskIdes: deleteTargetIds.value
    }
  }

  try {
    // 1. 发送 TCP 指令给后端更新 IsDelete = true
    if (window.api?.TcpSend) {
      await window.api?.TcpSend('MainGui', 'SoftDeleteTasks', '', '', JSON.stringify(result))
    }

    // 2. 前端同步删除：直接从当前表格移除这些行（2026-09-10——原仅标记 IsDelete 但表格
    //    完全信任后端数据不过滤，行会一直显示到 60 秒轮询；改为立即移除，轮询再对齐分页总数）
    tasks.value = tasks.value.filter((t: any) => !deleteTargetIds.value.includes(t.TaskIde))

    // 3. 清空勾选
    clearSelectionAfterDelete()
  } catch (err) {
    console.error('软删除失败:', err)
  }
}

// ─── 修改：执行硬删除（彻底粉碎） ──────────────────────────────────
async function confirmDelete(): Promise<void> {
  // 严格校验
  if (deleteConfirmInput.value !== 'DELETE') return
  console.log('执行硬删除(永久物理删除):', deleteTargetIds.value)

  const result = {
    CommandA: 'DeleteTasks', // 告诉后端这是永久删除 (Hard Delete)
    Data: {
      TaskIdes: deleteTargetIds.value
    }
  }

  try {
    // 1. 发送 TCP 指令
    if (window.api?.TcpSend) {
      await window.api?.TcpSend('MainGui', 'DeleteTasks', '', '', JSON.stringify(result))
    }

    // 2. 前端彻底从内存中滤除
    tasks.value = tasks.value.filter((t: any) => !deleteTargetIds.value.includes(t.TaskIde))

    // 3. 清空勾选
    clearSelectionAfterDelete()
  } catch (err) {
    console.error('永久删除失败:', err)
  } finally {
    closeDeleteModal()
  }
}

// 提取的公共清空勾选辅助函数
function clearSelectionAfterDelete() {
  const s: Set<any> = new Set(selectedTasks.value)
  deleteTargetIds.value.forEach((id: any) => s.delete(id))
  selectedTasks.value = s
  deleteTargetIds.value = []
}

function closeDeleteModal(): void {
  showDeleteModal.value = false
  deleteConfirmInput.value = ''
  deleteTargetIds.value = []
}



// ─── 列设置 ──────────────────────────────────────────────────
function openColumnModal(): void {
  tempSelectedFields.value = [...selectedFields.value]
  showColumnModal.value = true
}

const toggleField = (field: any, checked: boolean): void => {
  if (checked) {
    tempSelectedFields.value.push(field)
  } else {
    tempSelectedFields.value = tempSelectedFields.value.filter((f: any) => f.key !== field.key)
  }
}

const selectAllColumns = (all: boolean): void => {
  tempSelectedFields.value = all ? [...availableFields] : []
}

const applyColumnFilter = (): void => {
  selectedFields.value = [...tempSelectedFields.value]
  showColumnModal.value = false
}

const resetColumnFilter = (): void => {
  tempSelectedFields.value = [...defaultSelectedFields]
  selectedFields.value = [...defaultSelectedFields]
  showColumnModal.value = false
}

// ─── 列宽拖动 ────────────────────────────────────────────────
let resizingField: any = null
let resizeStartX: number = 0
let resizeStartW: number = 0

function startResize(event: any, field: any): void {
  resizingField = field
  resizeStartX  = event.clientX
  resizeStartW  = parseInt(field.width) || 120
  document.addEventListener('mousemove', onResizeMove)
  document.addEventListener('mouseup',   onResizeUp)
}

function onResizeMove(event: any): void {
  if (!resizingField) return
  const delta: number    = event.clientX - resizeStartX
  const newWidth: number = Math.max(60, resizeStartW + delta)
  resizingField.width = newWidth + 'px'
}

function onResizeUp(): void {
  resizingField = null
  document.removeEventListener('mousemove', onResizeMove)
  document.removeEventListener('mouseup',   onResizeUp)
}

// ─── 状态映射 ────────────────────────────────────────────────
// 状态 → 文案键（存 key 不存文案：切语言时 getStatusText 会重新翻译）
const STATUS_TEXT_KEY: Record<number, string> = {
  0: 'TaskList.Page.Status.Stopped',
  1: 'TaskList.Page.Status.Waiting',
  2: 'TaskList.Page.Status.Scanning',
  3: 'TaskList.Page.Status.Paused',
  4: 'TaskList.Page.Status.Completed',
  5: 'TaskList.Page.Status.Queuing',
  6: 'TaskList.Page.Status.Error',
  7: 'TaskList.Page.Status.Cancelled',
  8: 'TaskList.Page.Status.Suspended',
}

const STATUS_CLASS: Record<number, string> = {
  0: 'status-stopped',
  1: 'status-waiting',
  2: 'status-scanning',
  3: 'status-paused',
  4: 'status-completed',
  5: 'status-queuing',
  6: 'status-error',
  7: 'status-cancelled',
  8: 'status-suspended',
}

const PROGRESS_CLASS: Record<number, string> = {
  0: 'progress-stopped',
  1: 'progress-waiting',
  2: 'progress-scanning',
  3: 'progress-paused',
  4: 'progress-completed',
  5: 'progress-queuing',
  6: 'progress-error',
  7: 'progress-cancelled',
  8: 'progress-suspended',
}

const getStatusText  = (s: number) => t(STATUS_TEXT_KEY[s] ?? 'TaskList.Page.Status.Unknown')
const getStatusClass = (s: number) => STATUS_CLASS[s]  ?? 'status-stopped'
const getProgressClass = (s: number) => PROGRESS_CLASS[s] ?? 'progress-stopped'

// ─── 当前生效并发（2026-10-21）──────────────────────────────
// 任务列表显示扫描节点自适应降并发后的实际值；被降级时显示「当前 / 配置」并高亮。
const configuredConcurrencyOf = (task: any): number => {
  const n = Number(task?.ScanConcurrency)
  return Number.isFinite(n) && n > 0 ? n : 0
}
const currentConcurrencyOf = (task: any): number => {
  const cur = Number(task?.CurrentConcurrency)
  if (Number.isFinite(cur) && cur > 0) return cur
  // 节点尚未上报（刚创建/旧节点）：回退配置并发，避免显示 0
  return configuredConcurrencyOf(task)
}
const isConcurrencyDegraded = (task: any): boolean => {
  const cur = Number(task?.CurrentConcurrency)
  const cfg = configuredConcurrencyOf(task)
  return Number.isFinite(cur) && cur > 0 && cfg > 0 && cur < cfg
}
const concurrencyText = (task: any): string => {
  const cur = currentConcurrencyOf(task)
  if (cur <= 0) return '—'
  return isConcurrencyDegraded(task) ? `${cur} / ${configuredConcurrencyOf(task)}` : String(cur)
}
const concurrencyTip = (task: any): string => {
  const cfg = configuredConcurrencyOf(task)
  const cur = currentConcurrencyOf(task)
  if (cur <= 0 || cfg <= 0) return ''
  return isConcurrencyDegraded(task)
    ? t('TaskList.Page.Concurrency.Degraded', { configured: cfg, current: cur })
    : t('TaskList.Page.Concurrency.Tip', { configured: cfg, current: cur })
}

// ─── 暂停/停止「指令下发中」过渡态（2026-10-21）──────────────────────
// 背景：控制器原先写库瞬间就把状态改成暂停/已停止，而扫描节点要过一会儿才真正停下，
// 期间日志还在推，用户无法判断到底停没停。现在控制器在等待节点回执期间回包 PendingAction，
// 状态列显示「暂停/停止指令下发中」，收到回执落 3/0 后才切成终态。
//
// localPendingActions：点击后立即生效的本地乐观标记（服务端 push/轮询回来前的即时反馈）。
const localPendingActions = ref<Map<string, string>>(new Map())
const PENDING_TEXT_KEY: Record<string, string> = {
  pause: 'TaskList.Page.Status.Pausing',
  stop: 'TaskList.Page.Status.Stopping',
}

function pendingActionOf(task: any): string {
  const ide = task?.TaskIde || ''
  if (!ide) return ''
  return localPendingActions.value.get(ide) || String(task?.PendingAction || '')
}

function statusBadgeText(task: any): string {
  const action = pendingActionOf(task)
  if (action) return t(PENDING_TEXT_KEY[action] ?? 'TaskList.Page.Status.Unknown')
  // 状态 3 按暂停原因区分（2026-11-02）：manual=人工暂停（只能手动继续）/ schedule=系统暂停
  // （执行时间段到点自动暂停，下个执行时间段自动续扫）。旧任务无 PauseReason 时保持原「暂停扫描」。
  if (Number(task?.TaskStatus) === 3) {
    const reason = String(task?.PauseReason || '')
    if (reason === 'schedule') return t('TaskList.Page.Status.PausedSystem')
    if (reason === 'manual') return t('TaskList.Page.Status.PausedManual')
  }
  return getStatusText(task?.TaskStatus)
}

function statusBadgeClass(task: any): string {
  const action = pendingActionOf(task)
  if (action === 'pause') return 'status-pending-pause'
  if (action === 'stop') return 'status-pending-stop'
  // 系统暂停用独立配色，和人工暂停一眼可分（文案同时不同）
  if (Number(task?.TaskStatus) === 3 && String(task?.PauseReason || '') === 'schedule') {
    return 'status-paused-system'
  }
  return getStatusClass(task?.TaskStatus)
}

function markLocalPending(ids: string[], action: string): void {
  if (!ids?.length) return
  const m = new Map(localPendingActions.value)
  ids.forEach(id => { if (id) m.set(id, action) })
  localPendingActions.value = m
  ensurePendingPoll()
}

function clearLocalPending(taskIde: string): void {
  if (!taskIde || !localPendingActions.value.has(taskIde)) return
  const m = new Map(localPendingActions.value)
  m.delete(taskIde)
  localPendingActions.value = m
}

// 列表回包后校正本地乐观标记：
//   - 行已不在当前页 / 服务端已给出 PendingAction → 以服务端为准；
//   - 服务端已落目标终态（暂停=3、停止=0）或其它终态（4/6/7）→ 清除本地标记；
//   - 仍是 2/8 且服务端尚未登记待确认 → 保留（最多 65 秒，见 ensurePendingPoll）。
function reconcileLocalPending(): void {
  if (localPendingActions.value.size === 0) return
  const m = new Map(localPendingActions.value)
  for (const [ide, action] of m) {
    const row = tasks.value.find((t: any) => t.TaskIde === ide)
    if (!row) { m.delete(ide); continue }
    const serverPending = String(row.PendingAction || '')
    if (serverPending) {
      // 服务端已确认同一操作 → 本地标记可以退场；若服务端还是旧操作（如本地刚点停止、
      // 服务端仍在暂停中），保留本地较新的意图，避免文案短暂回退。
      if (serverPending === action) m.delete(ide)
      continue
    }
    const status = Number(row.TaskStatus)
    const target = action === 'stop' ? 0 : 3
    if (status === target || ![1, 2, 5, 8].includes(status)) {
      m.delete(ide)
    }
  }
  localPendingActions.value = m
}

// 待确认期间的短轮询：本地乐观标记存活时每 1 秒拉一次当前页，直到服务端确认/超时。
let pendingPollTimer: any = null
let pendingPollDeadline = 0
function ensurePendingPoll(): void {
  if (localPendingActions.value.size === 0) return
  pendingPollDeadline = Date.now() + 65000
  if (pendingPollTimer) return
  pendingPollTimer = setInterval(guardVisible(() => {
    if (localPendingActions.value.size === 0 || Date.now() > pendingPollDeadline) {
      localPendingActions.value = new Map()
      stopPendingPoll()
      return
    }
    void GetTaskList(CurrentPage.value).catch(() => {})
  }), 1000)
}
function stopPendingPoll(): void {
  if (pendingPollTimer) {
    clearInterval(pendingPollTimer)
    pendingPollTimer = null
  }
}


function TaskListPageData(msg:any){
  if (!Array.isArray(msg.TaskListData)) {
    console.warn('[msg.TaskListData] Data 不是数组:', msg.Data)
    return
  }
  tasks.value = msg.TaskListData
  CurrentPage.value = msg.CurrentPage
  TotalPages.value = msg.TotalPages
  Total.value = msg.Total
  // 服务端已回包：用真实的 PendingAction / TaskStatus 校正本地乐观标记
  reconcileLocalPending()
  console.log(`[TaskListData] 已加载 ${tasks.value.length} 条任务`)
}

// ─── TCP 数据订阅与解析 ──────────────────────────────────────
function task_list_TcpOnReceiveGoData(): void {
  // 'NewWebTask' 是模块名不是 commStr2，改用通配 '*'
  unsubscribeTcp = tcpBus.on('*', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder: TextDecoder = new TextDecoder('utf-8')
      let strData: string
      if (typeof data === 'string') {
        strData = data
      } else if (data instanceof Uint8Array || Array.isArray(data)) {
        strData = decoder.decode(new Uint8Array(data))
      } else {
        return
      }

      const msg = safeParseMessage(strData)
      if (!msg) return

      switch (msg.CommandA) {
          /**
           * TaskListData —— 全量任务列表
           * msg.Data: TaskListData[]
           */
        case 'TaskListData': {
          TaskListPageData(msg.Data)
          break
        }

          /**
           * OneTaskListData —— 单条任务增量推送（新增或状态变更均走此通道）
           * msg.Data: TaskListData (单个对象)
           */
        case 'OneTaskListData': {
          if (!msg.Data || typeof msg.Data !== 'object') {
            console.warn('[OneTaskListData] Data 不是有效对象:', msg.Data)
            break
          }

          // 2026-10-21：控制器在每次进度上报落库后会推**增量补丁**（_patch=true）。
          // 只合并当前页已有的行；任务不在当前页时静默忽略 —— 绝不能触发 fetchCurrentPage，
          // 否则 N 个任务每 2 秒各推一次就会形成刷新风暴。
          const isPatch: boolean = msg.Data._patch === true
          const patch: any = { ...msg.Data }
          delete patch._patch

          // 1. 先在当前页的 tasks 中寻找这条任务
          const idx: number = tasks.value.findIndex((t: any) => t.TaskIde === patch.TaskIde)

          if (idx >= 0) {
            // 【核心情况】如果任务就在当前页，直接原地更新它（比如进度从 12% 变 13%）
            // 这样只会触发 Vue 的局部渲染，绝对不会闪烁，性能极高
            tasks.value[idx] = { ...tasks.value[idx], ...patch }
            if (!isPatch) {
              console.log(`[OneTaskListData] 成功局部更新当前页任务: ${patch.TaskIde}`)
            }
          } else {
            // 【边缘情况】如果当前页找不到这个 ID（说明它可能是新创建的任务，或者在其他页）
            // 增量补丁不触发重拉；只有真正的"新任务推送"才刷新。
            if (!isPatch && !showDeletedTasks.value && !msg.Data.IsDelete) {
              fetchCurrentPage()
            }
          }
          break
        }

        case 'CollectTaskLogResult': {
          // 任务列表右键「下载任务扫描日志」回包（2026-09-22，见 CLAUDE.md 3.265）
          void finishCollectTaskLog(msg.Data)
          break
        }

        case 'TaskStatusPending': {
          // 暂停/停止待确认态广播（2026-10-21）：控制器登记/结束待确认时推送。
          // Data = { TaskIde, PendingAction: 'pause'|'stop'|'', TaskStatus? }（结束态带真实状态）
          const n = msg.Data || {}
          const ide = n.TaskIde || ''
          if (!ide) break
          const idx: number = tasks.value.findIndex((t: any) => t.TaskIde === ide)
          if (idx >= 0) {
            const patch: any = { PendingAction: n.PendingAction || '' }
            if (typeof n.TaskStatus === 'number') patch.TaskStatus = n.TaskStatus
            tasks.value[idx] = { ...tasks.value[idx], ...patch }
          }
          if (!n.PendingAction) clearLocalPending(ide)
          break
        }

        case 'GetTaskAiProgress': {
          // AI 渗透进度回包（2026-09-04 新增）：msg.Data = { code, message, items, count }
          // 前端发送时把 taskIde 放在 Command4（commStr4），回包原样回传，用于关联到任务
          const taskIde = commStr4 || ''
          if (!taskIde) break
          const items = msg.Data?.items
          if (Array.isArray(items)) {
            const m = new Map(aiProgressMap.value)
            m.set(taskIde, items as AiProgressItem[])
            aiProgressMap.value = m
          }
          break
        }

        default:
          break
      }
    } catch (err: any) {
      console.error('[任务列表] 消息处理异常:', err)
    }
  })
}



//切换每页条数
function handlePageSizeChange(){
  CurrentPage.value = 1
  GetTaskList(CurrentPage.value)
}

function F5Tasklist(){
  GetTaskList(CurrentPage.value)
  closeContextMenu()
}

//从后端请求获取任务列表
//要显示的页面
async function GetTaskList(page: number = CurrentPage.value){
  const result: any = {
    CommandA:    'GetTaskList',
    Data: {
      PageSize:  Number(PageSize.value),//每页显示多少条数据 Number(PageSize.value)
      CurrentPage: page,
      IsDelete: showDeletedTasks.value || false,
      SearchType: SearchType.value || '',
      SearchText: SearchText.value,
      SortField: sortField.value || 'CreateTime',
      SortOrder: sortOrder.value || "desc",
      SelectedStatuses: selectedStatuses.value,
      ScanCategories: selectedScanCategories.value
    }
  }
  await window.api?.TcpSend('MainGui', 'GetTaskList', '', '', JSON.stringify(result))

}

// 轮询时只获取当前页，不拉全量
const fetchCurrentPage = async (): Promise<void> => {
  await GetTaskList(CurrentPage.value)
}

// 当前页是否存在「进度会变化」的任务：正在扫描(2) / 正在排队(5) / 已挂起(8)，
// 或有暂停/停止指令待确认（PendingAction）。只有这些任务值得短周期轮询。
const ACTIVE_TASK_STATUS = new Set([2, 5, 8])
const hasActiveTaskOnPage = (): boolean =>
    currentPageTasks.value.some((t: any) =>
        ACTIVE_TASK_STATUS.has(Number(t.TaskStatus)) || !!t.PendingAction)

// 活动任务进度短轮询（2026-10-21）：原先只有 60 秒全量轮询，进度要等下一分钟才更新；
// 用户报障"必须点搜索才更新"。控制器现在也会主动推 OneTaskListData 增量补丁，
// 本定时器是兜底（补丁丢包 / 旧控制器），只在当前页有活动任务时才真正发请求。
const pollActiveTaskProgress = (): void => {
  if (!hasActiveTaskOnPage()) return
  void GetTaskList(CurrentPage.value).catch(() => {})
}

// 轮询当前页任务的 AI 渗透进度（2026-09-04 新增，2 秒一次，与 DualProgressBar 同步）
// 关键：把 taskIde 放在 Command4（第 4 参数），后端回包原样回传，用于关联回包到任务行
const pollAiProgress = (): void => {
  if (!currentPageTasks.value.length) return
  currentPageTasks.value.forEach((t: any) => {
    if (!t?.TaskIde) return
    window.api?.TcpSend('MainGui', 'GetTaskAiProgress', '', t.TaskIde,
      JSON.stringify({ CommandA: 'GetTaskAiProgress', Data: { taskIde: t.TaskIde } }))
  })
}

// 15秒轮询
let pollTimer: any = null
// 活动任务进度短轮询（5 秒；当前页无活动任务时回调直接返回，不发请求）
let progressTimer: any = null
// AI 进度轮询定时器（2 秒）
let aiProgressTimer: any = null


onMounted(async () => {
  task_list_TcpOnReceiveGoData()// TCP 数据订阅与解析
  // TCP 就绪/重连成功 → 重拉当前页（单飞去重，见 refreshAfterTcpReconnect 说明）
  unsubTcpStatus = tcpBus.onStatusChange((status: any) => {
    if (status?.connected) refreshAfterTcpReconnect()
  })
  unsubListenersReady = eventBus.on('tcp-listeners-ready', refreshAfterTcpReconnect)
  initMockData()
  await fetchCurrentPage()

  pollTimer = setInterval(guardVisible(fetchCurrentPage), 60000)
  // 活动任务进度短轮询：只在当前页有扫描中/排队/挂起任务时才真正发请求（5 秒）
  progressTimer = setInterval(guardVisible(pollActiveTaskProgress), 5000)
  // 2026-09-12：AI 进度轮询 60s→5s（AI 会话状态变化快，60s 太久导致「AI 进度」列长时间显示滞后）
  aiProgressTimer = setInterval(guardVisible(pollAiProgress), 5000)
  pollAiProgress() // 立即拉一次
  await GetTaskList(1)
})

onUnmounted(() => {
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
  if (unsubTcpStatus) { unsubTcpStatus(); unsubTcpStatus = null }
  if (unsubListenersReady) { unsubListenersReady(); unsubListenersReady = null }
  if (reconnectRefreshGuard) { window.clearTimeout(reconnectRefreshGuard); reconnectRefreshGuard = null }
  clearInterval(pollTimer)
  clearInterval(progressTimer)
  clearInterval(aiProgressTimer)
  stopPendingPoll()
  if (downloadLogTimer) { clearTimeout(downloadLogTimer); downloadLogTimer = null }
  document.removeEventListener('mousemove', onResizeMove as any)
  document.removeEventListener('mouseup',   onResizeUp as any)
})
</script>

<style src="@/components/css/TaskList.css" scoped></style>
