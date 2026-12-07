<!--ScanLog.vue - 紧凑布局优化版-->

<template>
  <div class="log-container" @click="closeLogMenus">
    <!-- 日志类型选择夹 -->
    <ul class="nav nav-tabs">
      <li class="nav-item">
        <button
            class="btn"
            :class="{ 'btn-primary': ScanLogActiveTab === 'importantLog', 'btn-outline-primary': ScanLogActiveTab !== 'importantLog' }"
            @click="logSelectionFolderSwitching('importantLog')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
          {{ $t('ScanLog.Tab.Messages') }}
        </button>
      </li>
      <li class="nav-item">
        <button
            class="btn"
            :class="{ 'btn-primary': ScanLogActiveTab === 'systemLogDown', 'btn-outline-primary': ScanLogActiveTab !== 'systemLogDown' }"
            @click="logSelectionFolderSwitching('systemLogDown')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
          {{ $t('ScanLog.System_logs') }}
        </button>
      </li>
      <li class="nav-item">
        <button
            class="btn"
            :class="{ 'btn-primary': ScanLogActiveTab === 'scanLogDown', 'btn-outline-primary': ScanLogActiveTab !== 'scanLogDown' }"
            @click="logSelectionFolderSwitching('scanLogDown')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          {{ $t('ScanLog.Tab.Tasks') }}
        </button>
      </li>
    </ul>

    <!-- 主要内容区域 -->
    <main class="main-content">

      <!-- 扫描日志 -->
      <!-- 日志信息（原「重要日志」）：**底部状态栏显示过的信息必须在这里都能看到** -->
      <div v-if="ScanLogActiveTab === 'importantLog'" class="tab-pane">
        <div class="settings-card settings-card-fill">
          <div class="card-header">
            <svg class="header-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>
            <h3 class="card-title">{{ $t('ScanLog.Tab.Messages') }}</h3>
          </div>
          <div class="card-body card-body-fill" style="padding: 0;">
            <!-- 去重条目列表（2026-09-22）：**同一条消息只占一行**，右侧胶囊显示出现次数；
                 最新的那条永远在最前面（重复消息到达时会移到最前并累加次数）。 -->
            <!-- 右键菜单（2026-10-22）：整个列表区（含空列表）都可右键，菜单里「清空内容」 -->
            <div class="log-list" @contextmenu.prevent="openMessageLogMenu($event)">
              <div v-if="!messageLogEntries.length" class="log-empty">
                {{ $t('ScanLog.No_logs_found') }}
              </div>
              <div
                  v-for="e in messageLogEntries"
                  :key="e.key"
                  class="log-item"
                  :title="e.tag + e.text"
              >
                <span class="log-time">{{ e.time }}</span>
                <span v-if="e.tag" class="log-tag">{{ e.tag }}</span>
                <span class="log-text">{{ e.text }}</span>
                <!-- 次数胶囊：**始终显示**（×1 也有）—— 它是"点击复制这条"的按钮，
                     只在 count>1 时出现的话，单次出现的消息就没法一键复制了。
                     count>1 时高亮（蓝），×1 时弱化（灰），既能一眼看出高频项又不喧宾夺主。 -->
                <span
                    class="log-count"
                    :class="{ 'log-count-hot': e.count > 1, 'log-count-done': copiedKey === e.key }"
                    :title="$t('ScanLog.Tip.ClickToCopy')"
                    @click.stop="copyLogEntry(e)"
                >{{ copiedKey === e.key ? $t('ScanLog.Label.Copied') : '×' + e.count }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 系统日志 / 扫描日志下载 -->
      <div v-if="ScanLogActiveTab === 'systemLogDown' || ScanLogActiveTab === 'scanLogDown'" class="tab-pane">
        <!-- 搜索区域 -->
        <div class="search-section">
          <div class="search-bar">
            <!-- 搜索维度按页签给：**系统日志不含任务名**（按天归档，没有任务概念），
                 给一个永远搜不到东西的选项只会让人以为"搜索坏了"。 -->
            <select v-model="searchType" class="search-type-select">
              <option value="date">{{ $t('ScanLog.Field.Date') }}</option>
              <option value="fileName">{{ ScanLogActiveTab === 'systemLogDown' ? $t('ScanLog.Field.Source') : $t('ScanLog.Field.FileName') }}</option>
              <option v-if="ScanLogActiveTab === 'scanLogDown'" value="taskName">{{ $t('ScanLog.Field.TaskName') }}</option>
            </select>
            <input
                v-model="searchText"
                type="text"
                class="search-input"
                :placeholder="`搜索${getSearchPlaceholder()}...`"
                @keyup.enter="handleSearch"
            />
            <button @click="handleSearch" class="search-btn" :title="$t('common.search')">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            </button>
            <button v-if="searchText.trim()" @click="clearSearch" class="clear-btn" :title="$t('common.clear')">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            </button>
          </div>
        </div>

        <!-- 日志表格 -->
        <div class="settings-card table-card table-card-fill">
          <div class="card-header">
            <svg class="header-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <template v-if="ScanLogActiveTab === 'systemLogDown'">
                <rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
              </template>
              <template v-else>
                <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
              </template>
            </svg>
            <h3 class="card-title">{{ ScanLogActiveTab === 'systemLogDown' ? $t('ScanLog.SystemListTitle') : $t('ScanLog.ListTitle') }}</h3>
            <div class="result-count">
              {{ $t('ScanLog.Label.CurrentlyShowing') }}<strong>{{ filteredLogs.length }}</strong> {{ $t('common.recordsUnit') }}
            </div>
            <div class="header-actions">
              <button
                  v-if="ScanLogActiveTab === 'systemLogDown'"
                  class="btn btn-outline-primary btn-sm"
                  :disabled="!selectedDates.length || logDownloading"
                  @click="downloadSelectedLogs">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
                {{ $t('ScanLog.Download_selected') }}（{{ selectedDates.length }}）
              </button>
              <button
                  v-if="ScanLogActiveTab === 'systemLogDown'"
                  class="btn btn-outline-danger btn-sm"
                  :disabled="!selectedDates.length || logDeleting"
                  @click="deleteSelectedLogs">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>
                {{ $t('ScanLog.Delete_selected') }}（{{ selectedDates.length }}）
              </button>
              <button
                  v-if="ScanLogActiveTab === 'scanLogDown'"
                  class="btn btn-outline-secondary btn-sm"
                  :title="$t('ScanLog.Group.Hint')"
                  @click="taskGroupMode = !taskGroupMode">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
                {{ taskGroupMode ? $t('ScanLog.Group.ByBatch') : $t('ScanLog.Group.ByTask') }}
              </button>
              <button
                  v-else
                  class="btn btn-outline-primary btn-sm"
                  :disabled="!selectedTaskKeys.length || logDownloading"
                  @click="downloadSelectedTaskLogs">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
                {{ $t('ScanLog.Download_selected') }}（{{ selectedTaskKeys.length }}）
              </button>
            </div>
          </div>
          <div class="card-body" style="padding: 0;">
            <div class="table-wrapper">
              <table class="data-table-small">
                <thead>
                <tr v-if="ScanLogActiveTab === 'systemLogDown'">
                  <!-- 勾选框必须是**独立的第一列**：原来没有勾选列，用户想批量下载只能一个个点 -->
                  <th width="36px" class="cell-checkbox">
                    <input type="checkbox"
                           :checked="allSelected"
                           :indeterminate.prop="someSelected && !allSelected"
                           @change="toggleSelectAll" />
                  </th>
                  <th width="100px">{{ $t('ScanLog.Field.Date') }}</th>
                  <th width="150px">{{ $t('ScanLog.Field.Source') }}</th>
                  <th width="90px">{{ $t('ScanLog.Field.Size') }}</th>
                  <th width="80px">{{ $t('ScanLog.Field.Level') }}</th>
                  <th width="130px">{{ $t('common.createTime') }}</th>
                  <th>{{ $t('ScanLog.Field.Description') }}</th>
                  <th width="80px">{{ $t('common.actions') }}</th>
                </tr>
                <tr v-else>
                  <!-- 与系统日志同款：勾选框必须是**独立的第一列**（批量下载用） -->
                  <th width="36px" class="cell-checkbox">
                    <input type="checkbox"
                           :checked="allTaskSelected"
                           :indeterminate.prop="someTaskSelected && !allTaskSelected"
                           @change="toggleSelectAllTask" />
                  </th>
                  <th width="100px">{{ $t('ScanLog.Field.Date') }}</th>
                  <th width="180px">{{ $t('ScanLog.Field.TaskName') }}</th>
                  <th width="150px">{{ $t('ScanLog.Field.Range') }}</th>
                  <th width="80px">{{ $t('ScanLog.Field.Result') }}</th>
                  <th width="150px">{{ $t('ScanLog.Field.Vuln') }}</th>
                  <th width="120px">{{ $t('ScanLog.Field.Source') }}</th>
                  <th>{{ $t('ScanLog.Field.Description') }}</th>
                  <th width="80px">{{ $t('common.actions') }}</th>
                </tr>
                </thead>
                <tbody>
                <!-- 系统日志行：按天一条（数据来自控制器 /log/NodeLog/<日期>/，见 dispatch/NodeLogCollect.go） -->
                <template v-if="ScanLogActiveTab === 'systemLogDown'">
                  <tr v-if="!systemLogs.length">
                    <td colspan="8" class="empty-row">{{ $t('ScanLog.No_logs_found') }}</td>
                  </tr>
                  <tr
                      v-for="(log, index) in currentPageLogs"
                      :key="index"
                      :class="getLogRowClass(log.Level)"
                      @contextmenu.prevent="openSystemLogMenu($event, log)">
                    <td class="cell-checkbox">
                      <input type="checkbox"
                             :value="log.Date"
                             v-model="selectedDates" />
                    </td>
                    <td class="cell-fixed">{{ log.Date }}</td>
                    <td class="cell-ellipsis">{{ describeDayEnds(log) }}</td>
                    <td class="file-size cell-fixed">{{ formatLogSize(log.Size) }}</td>
                    <td class="cell-fixed">
                      <span :class="getLevelBadgeClass(log.Level)">{{ log.Level }}</span>
                    </td>
                    <td class="create-time cell-fixed">{{ log.CollectedAt }}</td>
                    <td class="description cell-ellipsis" :title="describeDay(log)">{{ describeDay(log) }}</td>
                    <td class="cell-fixed">
                      <button class="btn btn-outline-primary btn-xs"
                              :disabled="logDownloading"
                              @click="downloadOneDay(log)"
                              :title="$t('common.download')">
                        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
                        {{ $t('common.download') }}
                      </button>
                    </td>
                  </tr>
                </template>

                <!-- 扫描日志下载 -->
                <!-- 任务日志行：数据来自控制器 log/NodeLog/Task/<日期>/<TaskIde>/*.json（枚举元信息） -->
                <template v-if="ScanLogActiveTab === 'scanLogDown'">
                  <tr v-if="!taskLogs.length">
                    <td colspan="9" class="empty-row">{{ $t('ScanLog.No_logs_found') }}</td>
                  </tr>
                  <!-- 注意：v-if 与 v-for **不能写在同一个元素上**（Vue 3 里 v-if 优先级更高，
                       会取不到 v-for 的变量）；故用 template 包裹，行内再分支。 -->
                  <template v-for="(row, index) in currentPageLogs" :key="index">
                  <!-- 分组头（仅"按任务聚合"视图）：一行说明该任务共几次扫描、累计漏洞 -->
                  <tr v-if="row.__group" class="task-group-row">
                    <td colspan="9">
                      <span class="task-group-name">{{ row.TaskName || row.GroupTaskIde }}</span>
                      <span class="task-group-meta">
                        {{ $t('ScanLog.Group.Batches', { n: row.GroupCount }) }} ·
                        {{ $t('ScanLog.Field.Vuln') }} {{ row.GroupVuln }} ·
                        {{ $t('ScanLog.Group.Latest', { time: row.GroupLatest }) }}
                      </span>
                    </td>
                  </tr>
                  <tr
                      v-else
                      :class="[getTaskResultRowClass(row.Result), taskGroupMode ? 'task-group-child' : '']">
                    <td class="cell-checkbox">
                      <input type="checkbox" :value="taskLogKey(row)" v-model="selectedTaskKeys" />
                    </td>
                    <td class="cell-fixed">{{ row.Date }}</td>
                    <td class="cell-ellipsis" :title="row.TaskName">{{ row.TaskName || row.TaskIde }}</td>
                    <td class="create-time cell-fixed">{{ row.StartTime }} ~ {{ row.EndTime }}</td>
                    <td class="cell-fixed">
                      <span :class="getTaskResultBadgeClass(row.Result)">{{ taskResultText(row.Result) }}</span>
                    </td>
                    <td class="cell-fixed">
                      <div class="vuln-summary">
                        <span v-if="row.VulnCritical > 0" class="vuln-badge vuln-high">{{ $t('TaskList.Vuln.Rank.Critical') }}:{{ row.VulnCritical }}</span>
                        <span v-if="row.VulnHigh > 0" class="vuln-badge vuln-high">{{ $t('TaskList.Vuln.Rank.High') }}:{{ row.VulnHigh }}</span>
                        <span v-if="row.VulnMedium > 0" class="vuln-badge vuln-medium">{{ $t('TaskList.Vuln.Rank.Medium') }}:{{ row.VulnMedium }}</span>
                        <span v-if="row.VulnLow > 0" class="vuln-badge vuln-low">{{ $t('TaskList.Vuln.Rank.Low') }}:{{ row.VulnLow }}</span>
                        <span v-if="!taskVulnTotal(row)" class="no-vulns">{{ $t('common.none') }}</span>
                      </div>
                    </td>
                    <td class="cell-ellipsis" :title="describeBatchSource(row)">
                      {{ describeBatchSource(row) }}
                    </td>
                    <td class="description cell-ellipsis" :title="row.Error">
                      {{ row.Error || describeTaskRun(row) }}
                    </td>
                    <td class="cell-fixed">
                      <button class="btn btn-outline-primary btn-xs"
                              :disabled="logDownloading"
                              @click="downloadOneTaskLog(row)"
                              :title="$t('common.download')">
                        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>
                        {{ $t('common.download') }}
                      </button>
                    </td>
                  </tr>
                  </template>
                </template>
                </tbody>
              </table>
              <div v-if="filteredLogs.length === 0" class="text-center text-muted py-2">
                {{ $t('ScanLog.No_logs_found') }}
              </div>
            </div>
          </div>
        </div>

        <!-- 分页控件 -->
        <div class="settings-card pagination-card">
          <div class="card-body">
            <div class="pagination-container">
              <div class="pagination-info">
                显示 {{ ((currentPage - 1) * pageSize) + 1 }}-{{ Math.min(currentPage * pageSize, filteredLogs.length) }} / 共{{ filteredLogs.length }}条
              </div>
              <div class="pagination-controls">
                <div class="page-size-selector">
                  <label>{{ $t('common.pageSizeColon') }}</label>
                  <select v-model="pageSize" @change="currentPage = 1" class="form-select">
                    <option value="10">10</option>
                    <option value="20">20</option>
                    <option value="50">50</option>
                    <option value="100">100</option>
                  </select>
                </div>
                <div class="page-navigation">
                  <button @click="previousPage" :disabled="currentPage <= 1" class="btn btn-sm">
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="15 18 9 12 15 6"/></svg>
                    {{ $t('common.prevPage') }}
                  </button>
                  <span class="page-info">{{ currentPage }}/{{ totalPages }}</span>
                  <button @click="nextPage" :disabled="currentPage >= totalPages" class="btn btn-sm">
                    {{ $t('common.nextPage') }}
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </main>

    <!-- ===== 系统日志右键菜单（2026-10-13）：下载 / 删除 =====
         删除语义（用户明确）：控制器收集的那一天整目录删除 + 各在线节点同源文件按哈希删除
         （离线节点不处理，结果里如实告知跳过了几个端）；当天日志一直在写，删除项置灰。 -->
    <div
        v-if="systemLogMenu.show"
        class="slog-context-menu"
        :style="{ top: systemLogMenu.y + 'px', left: systemLogMenu.x + 'px' }"
        @click.stop
        v-ctx-fit
    >
      <div class="slog-menu-item" @click="ctxDownloadDay">
        <span class="slog-menu-text">{{ $t('ScanLog.Menu.DownloadDay') }}</span>
        <span v-if="menuDates.length > 1" class="slog-menu-badge">{{ menuDates.length }}</span>
      </div>
      <div class="slog-menu-divider"></div>
      <div class="slog-menu-item"
           :class="{ 'slog-menu-item--disabled': menuHasToday }"
           :title="menuHasToday ? $t('ScanLog.Menu.DeleteTodayHint') : ''"
           @click="ctxDeleteDay">
        <span class="slog-menu-text">{{ $t('ScanLog.Menu.DeleteDay') }}</span>
        <span v-if="menuDates.length > 1" class="slog-menu-badge">{{ menuDates.length }}</span>
      </div>
    </div>

    <!-- ===== 日志信息右键菜单（2026-10-22）：清空内容 =====
         只清 GUI 内存里的「日志信息」缓冲，各端磁盘日志文件不受影响；
         清空不可恢复，故先弹确认。列表为空时菜单项置灰。 -->
    <div
        v-if="messageLogMenu.show"
        class="slog-context-menu"
        :style="{ top: messageLogMenu.y + 'px', left: messageLogMenu.x + 'px' }"
        @click.stop
        v-ctx-fit
    >
      <div class="slog-menu-item"
           :class="{ 'slog-menu-item--disabled': !messageLogEntries.length }"
           @click="ctxClearMessageLogs">
        <span class="slog-menu-text">{{ $t('ScanLog.Menu.ClearMessages') }}</span>
        <span v-if="messageLogEntries.length" class="slog-menu-badge">{{ messageLogEntries.length }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed,onMounted, onUnmounted } from 'vue'
// 可见性守卫（2026-10-08）：本面板用 v-show 常驻，切走后仍在后台 30s 轮询日志列表 ⇒ 隐藏期间跳过
import { useVisibleGuard } from '@/composables/useVisibleGuard'
// 守卫工厂必须在 setup 同步期创建（watch/异步回调里 getCurrentInstance() 恒为 null）
const guardVisible = useVisibleGuard()
import { eventBus }  from '@/components/js/utils/eventBus';
import tcpBus from "@/components/js/utils/tcpBus";//tcp事件总线
import { $alert } from '@/components/js/utils/alert';//全局弹窗
// 「日志信息」缓冲区的有界裁剪（超过 256KB 截断到 128KB，保留最新）——纯函数，带单测
import { emptyLogBuffer, pushLogEntry, type LogEntryItem, type LogBufferState } from '@/components/js/utils/logBuffer';

// 保存取消订阅函数，组件销毁时调用

const { t } = useI18n()
let unsubscribeTcp: any = null;

const ScanLogActiveTab = ref<string>('importantLog');
// 日志信息页签的**去重条目**（**所有**经底部状态栏显示过的消息都进这里：控制器 Msg1 /
// 节点 Msg2 / 扫描节点高层事件）。原「扫描日志」页签已删除，它的事件一并接到这里，
// 避免消息只闪在状态栏里、事后完全查不到。
//
// 条目模型（用户要求）：按消息内容去重 → 重复出现不刷屏，右侧胶囊累加次数；
// 重复消息到达时**移到最前面**，保证"最新的那条永远在最前面"。
const messageLogEntries = ref<LogEntryItem[]>([]);

// 行号 DOM 引用


// 搜索相关变量
const searchType = ref<string>('date');
const searchText = ref<string>('');
const currentPage = ref<number>(1);
const pageSize = ref<number>(20);

// ============================================================================
// 系统日志（2026-09-22 重做：数据来自控制器，不再是写死的假数据）
// ============================================================================
//
// 数据源：控制器 `log/NodeLog/<日期>/`（见 dispatch/NodeLogCollect.go）。
// 列表按天由近到远、**包含当天**；当天是"虚拟条目"（`IsToday=true`），
// 点下载时才由控制器去各端临时收集（当天日志还在写，只能临时收、且不允许据此删除）。
//
// 通道：发 `GetNodeLogDays` 拉列表 → 收 `AutoNodeLogDays`；
//       发 `DownloadNodeLog {Dates}` → 收 `AutoNodeLogZip`（base64 zip）→ 让用户选目录落盘。
interface NodeLogDay {
  Date: string
  Size: number
  FileCount: number
  Ends: string[]
  Kinds: string[]
  Level: string
  CollectedAt: string
  IsToday: boolean
}

const systemLogs = ref<NodeLogDay[]>([])
const selectedDates = ref<string[]>([])
const logLoading = ref(false)
const logDownloading = ref(false)
let logDaysTimer: any = null

const allSelected = computed(() => systemLogs.value.length > 0 && selectedDates.value.length === systemLogs.value.length)
const someSelected = computed(() => selectedDates.value.length > 0)

function toggleSelectAll(e: any): void {
  selectedDates.value = e?.target?.checked ? systemLogs.value.map(d => d.Date) : []
}

/** 该天收集到了哪些端 / 哪些种类（人类可读） */
function describeDayEnds(day: NodeLogDay): string {
  if (day.IsToday) return t('ScanLog.Day.TodayHint')
  const ends = (day.Ends || []).join(' / ')
  const kinds = (day.Kinds || []).map(k => k === 'audit' ? t('ScanLog.Kind.Audit') : k === 'crash' ? t('ScanLog.Kind.Crash') : t('ScanLog.Kind.System')).join('+')
  return [ends, kinds].filter(Boolean).join(' · ') || '—'
}

/** 该天的一句话说明 */
function describeDay(day: NodeLogDay): string {
  if (day.IsToday) return t('ScanLog.Day.TodayDesc')
  return t('ScanLog.Day.Desc', { files: day.FileCount, ends: (day.Ends || []).length })
}

/** 字节数 → 人类可读（与后端返回的字节数配套） */
function formatLogSize(bytes: number): string {
  if (!bytes || bytes <= 0) return dayIsTodaySize()
  const units = ['B', 'KB', 'MB', 'GB']
  let v = bytes, i = 0
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}
function dayIsTodaySize(): string { return '—' }

/** 拉取任务日志列表（枚举元信息 JSON；同样挂载即拉、之后定时刷新） */
function requestTaskLogList(): void {
  if (!window.api?.TcpSend) return
  void window.api?.TcpSend('MainGui', 'GetTaskLogList', '', '', JSON.stringify({ CommandA: 'GetTaskLogList', Data: {} }))
}

/** 拉取"可下载的天"列表（面板挂载时拉一次，之后每 30 秒刷新一次以反映新收集） */
function requestLogDays(): void {
  if (!window.api?.TcpSend) return
  logLoading.value = true
  void window.api?.TcpSend('MainGui', 'GetNodeLogDays', '', '', JSON.stringify({ CommandA: 'GetNodeLogDays', Data: {} }))
}

/** 控制器回显"可下载的天" */
function handleNodeLogDays(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'AutoNodeLogDays') return
  const msg = parseBusMessage(data)
  const days: NodeLogDay[] = msg?.Data?.Days || []
  systemLogs.value = days
  // 保留仍然存在的勾选（刷新后不把用户的选择清空）
  const alive = new Set(days.map(d => d.Date))
  selectedDates.value = selectedDates.value.filter(d => alive.has(d))
  logLoading.value = false
}

/** 控制器回传打包好的日志（base64 zip）→ 让用户选保存位置后落盘 */
async function handleNodeLogZip(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): Promise<void> {
  if (commStr2 !== 'AutoNodeLogZip') return
  const msg = parseBusMessage(data)
  const res = msg?.Data || {}
  logDownloading.value = false
  if (res.Error) {
    $alert.error(t('ScanLog.Alert.DownloadFailed'), res.Error)
    return
  }
  await saveZipFromController(res)
}

/** 公共：把控制器回传的 base64 zip 落盘（弹系统保存对话框 → 写文件） */
async function saveZipFromController(res: any): Promise<void> {
  logDownloading.value = false
  if (!res) return
  if (res.Error) {
    $alert.error(t('ScanLog.Alert.DownloadFailed'), res.Error)
    return
  }
  try {
    const api: any = window.api
    const picked = await api.selectSaveFile(res.FileName || 'NodeLog.zip')
    if (!picked || picked.canceled || !picked.filePath) return
    const bin = Uint8Array.from(atob(res.Data || ''), (c: string) => c.charCodeAt(0))
    // ⚠️ 写盘入口是 window.api.**electronAPI**.fs，**不是** window.api?.fs（2026-09-23 修复）。
    // preload 只在 `electronAPI: { fs: {...} }` 下暴露 fs（见 electron/preload.ts 的
    // `contextBridge.exposeInMainWorld('api', { … electronAPI: { fs: { readFile, writeFile } } })`），
    // 顶层 `window.api` 上**没有** fs。原先写 `api.fs.writeFile` ⇒ `undefined.writeFile` ⇒
    // 用户实测报错 `Cannot read properties of undefined (reading 'writeFile')` —— 日志能打包、
    // 回包也能收到，唯独落盘这一步炸掉（所以现象是"下载失败"而不是"无数据"）。
    // 同类正确写法见 TaskList.vue 的 finishCollectTaskLog（它一开始就写了 electronAPI）。
    const res2: any = await api?.electronAPI?.fs?.writeFile(picked.filePath, bin)
    if (res2 && res2.success === false) {
      throw new Error(res2.error || t('ScanLog.Alert.DownloadFailed'))
    }
    $alert.success(t('common.success'), t('ScanLog.Alert.DownloadSaved', { path: picked.filePath }))
  } catch (e: any) {
    $alert.error(t('ScanLog.Alert.DownloadFailed'), e?.message || String(e))
  }
}

/** 控制器回显任务日志列表（枚举元信息 JSON） */
function handleTaskLogList(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'AutoTaskLogList') return
  const msg = parseBusMessage(data)
  const items: TaskLogRow[] = msg?.Data?.Items || []
  taskLogs.value = items
  const alive = new Set(items.map(taskLogKey))
  selectedTaskKeys.value = selectedTaskKeys.value.filter(k => alive.has(k))
  logLoading.value = false
}

/** 控制器回传打包好的任务日志（base64 zip）→ 让用户选保存位置后落盘 */
async function handleTaskLogZip(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): Promise<void> {
  if (commStr2 !== 'AutoTaskLogZip') return
  await saveZipFromController(parseBusMessage(data)?.Data)
}

/** 下载勾选的任务日志 */
function downloadSelectedTaskLogs(): void {
  if (!selectedTaskKeys.value.length) return
  requestTaskLogZip([...selectedTaskKeys.value])
}

/** 下载某一次扫描的任务日志 */
function downloadOneTaskLog(row: TaskLogRow): void {
  if (!row) return
  requestTaskLogZip([taskLogKey(row)])
}

function requestTaskLogZip(keys: string[]): void {
  if (!window.api?.TcpSend) return
  logDownloading.value = true
  void window.api?.TcpSend('MainGui', 'DownloadTaskLogBatch', '', '',
    JSON.stringify({ CommandA: 'DownloadTaskLogBatch', Data: { Keys: keys } }))
}

/** 解析 tcpBus 传来的负载（可能是字符串 / 字节数组 / 已解析对象） */
function parseBusMessage(data: any): any {
  try {
    if (typeof data === 'string') return JSON.parse(data)
    if (data instanceof Uint8Array || Array.isArray(data)) return JSON.parse(new TextDecoder('utf-8').decode(new Uint8Array(data)))
    if (data && typeof data === 'object') return data
  } catch { /* 解析失败按无数据 */ }
  return null
}

/** 下载勾选的天 */
function downloadSelectedLogs(): void {
  if (!selectedDates.value.length) return
  requestLogZip([...selectedDates.value])
}

/** 下载某一天 */
function downloadOneDay(day: NodeLogDay): void {
  if (!day?.Date) return
  requestLogZip([day.Date])
}

function requestLogZip(dates: string[]): void {
  if (!window.api?.TcpSend) return
  logDownloading.value = true
  void window.api?.TcpSend('MainGui', 'DownloadNodeLog', '', '',
    JSON.stringify({ CommandA: 'DownloadNodeLog', Data: { Dates: dates } }))
}

// ============================================================================
// 系统日志右键菜单：下载 / 删除（2026-10-13）
// ============================================================================
//
// 删除走控制器新指令 `DeleteNodeLogDay`（见 dispatch/NodeLogManage.go）：
//   ① 控制器收集副本该天目录整删；② 各**在线**端同源文件按哈希删（离线端不处理）；
//   ③ 控制器给该天留**墓碑**，之后不再被定时/补收重新收回来；④ 当天不可删（一直在写）。
// 回包 `NodeLogDeleteDayResult` 到达后再弹结果（成功/部分/失败都给明细数字）。
const systemLogMenu = ref<{ show: boolean; x: number; y: number; date: string }>(
  { show: false, x: 0, y: 0, date: '' }
)
const logDeleting = ref(false)

function openSystemLogMenu(e: MouseEvent, day: NodeLogDay): void {
  if (!day?.Date) return
  closeMessageLogMenu()
  // 视口内夹紧：贴右下角右键时菜单不能跑出可视区
  const x = Math.min(e.clientX, window.innerWidth - 160)
  const y = Math.min(e.clientY, window.innerHeight - 90)
  systemLogMenu.value = { show: true, x, y, date: day.Date }
}

/** 菜单作用集合：右键的那一行在**多选**里时，作用于全部勾选（与「下载选中」同一口径） */
const menuDates = computed<string[]>(() => {
  const date = systemLogMenu.value.date
  if (!date) return []
  const sel = selectedDates.value
  return sel.includes(date) && sel.length > 1 ? [...sel] : [date]
})

/** 菜单里要处理的日期里有几天是"当天"（当天不可删） */
const menuHasToday = computed<boolean>(() => menuDates.value.some(d => systemLogs.value.some(x => x.Date === d && x.IsToday)))

function closeSystemLogMenu(): void { systemLogMenu.value.show = false }

/** 点击面板任意处：两个右键菜单一起关（根容器 @click；菜单自身 @click.stop） */
function closeLogMenus(): void {
  closeSystemLogMenu()
  closeMessageLogMenu()
}

function ctxDownloadDay(): void {
  const dates = [...menuDates.value]
  closeSystemLogMenu()
  if (!dates.length) return
  requestLogZip(dates)
}

/** 右键删除：先确认（不可逆），再发指令 */
async function ctxDeleteDay(): Promise<void> {
  const dates = [...menuDates.value]
  const hasToday = menuHasToday.value
  closeSystemLogMenu()
  if (!dates.length) return
  if (hasToday && dates.length === 1) {
    $alert.warning(t('ScanLog.Menu.DeleteDay'), t('ScanLog.Menu.DeleteTodayHint'))
    return
  }
  const ok = await $alert.confirm(
    t('ScanLog.Menu.DeleteDay'),
    dates.length > 1
      ? t('ScanLog.Confirm.DeleteDays', { n: dates.length, dates: dates.join('、') })
      : t('ScanLog.Confirm.DeleteDay', { date: dates[0] }),
    { confirmText: t('common.confirm'), cancelText: t('common.cancel'), type: 'warning' }
  )
  if (!ok) return
  requestDeleteLogDays(dates)
}

/** 删除勾选的多天（「删除选中」按钮入口；当天由控制器拒绝并回原因） */
async function deleteSelectedLogs(): Promise<void> {
  const dates = [...selectedDates.value]
  if (!dates.length) return
  const ok = await $alert.confirm(
    t('ScanLog.Menu.DeleteDay'),
    t('ScanLog.Confirm.DeleteDays', { n: dates.length, dates: dates.join('、') }),
    { confirmText: t('common.confirm'), cancelText: t('common.cancel'), type: 'warning' }
  )
  if (!ok) return
  requestDeleteLogDays(dates)
}

function requestDeleteLogDays(dates: string[]): void {
  if (!window.api?.TcpSend) return
  logDeleting.value = true
  void window.api?.TcpSend('MainGui', 'DeleteNodeLogDay', '', '',
    JSON.stringify({ CommandA: 'DeleteNodeLogDay', Data: { Dates: dates } }))
}

/** 控制器回显删除结果：按结果给「成功 / 部分成功 / 失败」三档提示 */
function handleNodeLogDeleteDay(_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void {
  if (commStr2 !== 'NodeLogDeleteDayResult') return
  const res = parseBusMessage(data)?.Data || {}
  logDeleting.value = false
  if (res.Error) {
    // 控制器明确拒绝（例如"当天日志仍在写入"）：错误文案里已写清原因
    $alert.error(t('ScanLog.Menu.DeleteDay'), res.Error)
    requestLogDays()
    return
  }
  $alert.success(t('common.success'), t('ScanLog.Alert.DeleteDone', {
    dates: (res.Dates || []).join('、') || '-',
    files: res.Files || 0,
    nodes: res.NodeDeleted || 0,
    skipped: res.NodeSkipped || 0,
    offline: res.OfflineEnds || 0,
  }))
  // 控制器随后会补推一份最新列表；这里也主动拉一次，界面不等到 30s 轮询
  requestLogDays()
}

// 扫描日志数据
// ============================================================================
// 任务日志（2026-09-22 重做：数据来自控制器，不再是写死的假数据）
// ============================================================================
//
// 与系统日志**完全不同**的一类：任务日志由扫描节点/AiAgent 在"扫描完成/失败/被停止"时
// **主动上报**（没有"控制器主动收集"），控制器按 `log/NodeLog/Task/<日期>/<TaskIde>/<runKey>.json`
// 存元信息；**列表就是枚举这些 json**。
//
// 同一天同一任务可能被发起多次扫描 → 每次上报各有 `RunKey`，列表按开始时间由近到远逐行展示，
// 互不覆盖。漏洞分级数量与任务名由控制器用自己已有的权威数据（任务列表同一口径）填。
// 列表里的一行 = **一次扫描（一个批次）**：同批次的多端（扫描节点 + AiAgent）由控制器
// 归并成一条（见 3.261），故这里不再有"端/节点"单值字段，而是数组。
interface TaskLogRow {
  TaskIde: string
  TaskName: string
  ScanBatch: string
  BatchKey: string // 列表唯一标识 `<日期>/<TaskIde>/<批次号>`，下载时原样传回
  Date: string
  StartTime: string
  EndTime: string
  Result: string
  Error?: string
  VulnCritical: number
  VulnHigh: number
  VulnMedium: number
  VulnLow: number
  Ends: string[]
  Nodes: string[]
  RunCount: number
  FileNames: string[]
  Size: number
  ReportedAt: string
}

// 分组/批次行的类型与构建逻辑抽到 utils/taskLogGroup.ts（纯函数，便于单测）
import { buildTaskLogRows, taskLogKey as batchKeyOf, taskVulnTotal as vulnTotalOf,
         type TaskLogBatchRow, type TaskLogRenderRow } from '@/components/js/utils/taskLogGroup'

type TaskRenderRow = TaskLogRenderRow

const taskLogs = ref<TaskLogRow[]>([])
const selectedTaskKeys = ref<string[]>([])
/** 是否"按任务聚合"分组显示（用户要求增加该视图） */
const taskGroupMode = ref<boolean>(false)

const allTaskSelected = computed(() => taskLogs.value.length > 0 && selectedTaskKeys.value.length === taskLogs.value.length)
const someTaskSelected = computed(() => selectedTaskKeys.value.length > 0)

/** 列表里每行的唯一标识：`<日期>/<TaskIde>/<runKey>`（下载时按它取文件） */
function taskLogKey(row: TaskLogRow): string {
  return batchKeyOf(row as TaskLogBatchRow)
}

function toggleSelectAllTask(e: any): void {
  selectedTaskKeys.value = e?.target?.checked ? taskLogs.value.map(taskLogKey) : []
}

function taskVulnTotal(row: TaskLogRow): number {
  return vulnTotalOf(row as TaskLogBatchRow)
}

/** 结果 → 文案（跨语言；后端只给 ok/fail/stopped 三个短代码） */
function taskResultText(result: string): string {
  return { ok: t('ScanLog.Result.Ok'), fail: t('ScanLog.Result.Fail'), stopped: t('ScanLog.Result.Stopped') }[result]
      || result || '—'
}
function getTaskResultBadgeClass(result: string): string {
  return {
    ok: 'log-badge log-bg-success',
    fail: 'log-badge log-bg-danger',
    stopped: 'log-badge log-bg-warning',
  }[result] || 'log-badge log-bg-secondary'
}
function getTaskResultRowClass(result: string): string {
  return result === 'fail' ? 'log-table-danger' : result === 'stopped' ? 'log-table-warning' : ''
}
/** 批次来源：该次扫描有哪些端/节点报了日志（同批次多端汇总成一条） */
function describeBatchSource(row: TaskLogRow): string {
  const ends = (row.Ends || []).join(' + ')
  const nodes = (row.Nodes || []).map(shortNode).join(', ')
  if (!ends) return '—'
  return nodes ? `${ends} · ${nodes}` : ends
}

/** 节点 UUID 太长，列表里只显示尾段便于区分 */
function shortNode(uuid: string): string {
  const s = String(uuid || '')
  return s.length > 12 ? '…' + s.slice(-10) : s
}
/** 该行没有失败原因时的补充说明（耗时/文件大小） */
function describeTaskRun(row: TaskLogRow): string {
  return t('ScanLog.Day.TaskDesc', { size: formatLogSize(row.Size) })
}

function logSelectionFolderSwitching(tab: any) {
  ScanLogActiveTab.value = tab;
  currentPage.value = 1;
  // 切到系统日志时，若当前搜索维度是"任务名称"（系统日志没有这个维度）则归位到日期，
  // 否则搜索恒为空、用户会以为列表坏了
  if (tab === 'systemLogDown' && searchType.value === 'taskName') {
    searchType.value = 'date';
  }
}

const currentLogs = computed<any[]>(() => {
  return ScanLogActiveTab.value === 'systemLogDown' ? systemLogs.value : taskLogs.value;
});

/** 任务日志：过滤后的**批次**列表（分组视图也在它之上构建） */
const filteredTaskBatches = computed<TaskLogRow[]>(() => {
  const kw = searchText.value.toLowerCase().trim();
  if (!kw) return taskLogs.value;
  return taskLogs.value.filter((r) => {
    if (searchType.value === 'date') return String(r.Date || '').includes(kw);
    return [r.TaskName, r.TaskIde, r.Result, (r.Ends || []).join(','), (r.Nodes || []).join(',')]
        .join(' ').toLowerCase().includes(kw);
  });
});

/** 任务日志的渲染行：分组模式 → 插入任务分组头；普通模式 → 批次行本身 */
const taskRenderRows = computed<TaskRenderRow[]>(() =>
    buildTaskLogRows(filteredTaskBatches.value as TaskLogBatchRow[], taskGroupMode.value));

const filteredLogs = computed<any[]>(() => {
  if (ScanLogActiveTab.value === 'scanLogDown') return taskRenderRows.value;
  if (!searchText.value.trim()) return currentLogs.value;
  const searchValue = searchText.value.toLowerCase().trim();
  // 走到这里只可能是**系统日志**页签（任务日志在上面单独分支，因为它还要叠分组渲染行）。
  // 字段都是后端返回的**首字母大写**形式：Date/Ends/Kinds/Level。
  const dateOf = (r: any): string => String(r.Date || '');
  const textOf = (r: any): string => [dateOf(r), (r.Ends || []).join(','), (r.Kinds || []).join(','), String(r.Level || '')].join(' ');
  return currentLogs.value.filter((log: any) => {
    switch (searchType.value) {
      case 'date':     return dateOf(log).includes(searchValue);
      case 'fileName': return textOf(log).toLowerCase().includes(searchValue);
      case 'taskName': return textOf(log).toLowerCase().includes(searchValue);
      default:         return textOf(log).toLowerCase().includes(searchValue);
    }
  });
});

const totalPages = computed<number>(() => Math.ceil(filteredLogs.value.length / pageSize.value));

const currentPageLogs = computed<any[]>(() => {
  const start = (currentPage.value - 1) * pageSize.value;
  const end = start + pageSize.value;
  return filteredLogs.value.slice(start, end);
});

function getSearchPlaceholder(): string {
  return { 'date': t('ScanLog.Field.Date'), 'fileName': t('ScanLog.Field.FileName'), 'taskName': t('ScanLog.Ph.TaskName') }[searchType.value] || t('common.search');
}

function handleSearch(): void { currentPage.value = 1; }
function clearSearch(): void { searchText.value = ''; currentPage.value = 1; }
function previousPage(): void { if (currentPage.value > 1) currentPage.value--; }
function nextPage(): void { if (currentPage.value < totalPages.value) currentPage.value++; }

// 系统日志的单条/批量下载已改为真实实现（downloadOneDay / downloadSelectedLogs）。
// 旧的假实现（只 console.log）已删除 —— 那正是"点了没反应"的原因。

function getLevelBadgeClass(level: string): string {
  return {
    'ERROR': 'log-badge log-bg-danger',
    'WARN': 'log-badge log-bg-warning',
    'INFO': 'log-badge log-bg-info',
    'DEBUG': 'log-badge log-bg-secondary',
    'EMPTY': 'log-badge log-bg-secondary',
    'UNKNOWN': 'log-badge log-bg-secondary',
  }[level] || 'log-badge log-bg-secondary';
}
function getScanTypeBadgeClass(scanType: string): string {
  return { 'Web扫描': 'log-badge log-bg-primary', '端口扫描': 'log-badge log-bg-info', '综合扫描': 'log-badge log-bg-success', 'SSL扫描': 'log-badge log-bg-warning', '数据库扫描': 'log-badge log-bg-danger' }[scanType] || 'log-badge log-bg-secondary';
}
function getLogRowClass(level: string): string {
  return level === 'ERROR' ? 'log-table-danger' : level === 'WARN' ? 'log-table-warning' : '';
}

/** 订阅控制器回显（列表 + 打包结果），并在挂载时先拉一次 */
let unsubscribeLogBus: (() => void) | null = null;
function subscribeNodeLogBus(): void {
  unsubscribeLogBus = tcpBus.on('node_log_bus', (c1: string, c2: string, c3: string, c4: string, src: any, data: any) => {
    void handleNodeLogDays(c1, c2, c3, c4, src, data);
    void handleNodeLogZip(c1, c2, c3, c4, src, data);
    void handleNodeLogDeleteDay(c1, c2, c3, c4, src, data);
    void handleTaskLogList(c1, c2, c3, c4, src, data);
    void handleTaskLogZip(c1, c2, c3, c4, src, data);
  });
  requestLogDays();
  requestTaskLogList();
  // 每 30 秒刷新一次：控制器定时收集/补收后，列表能自动反映新增的天
  logDaysTimer = setInterval(guardVisible(() => { requestLogDays(); requestTaskLogList(); }), 30000);
}
function getScanRowClass(scanType: string): string {
  return scanType === '综合扫描' ? 'log-table-info' : '';
}

// ===== 日志写入函数 =====
//
// 三个事件都写进同一个「日志信息」缓冲区：
//   - addLogText      ：控制器 Msg1（底部状态栏 level 1）
//   - addLogText2     ：扫描节点 Msg2（底部状态栏 level 2）
//   - addScanLogText  ：扫描节点高层事件（任务调度/POC扫描/代码审计/AI渗透）
// **状态栏显示过什么，这里就必须有什么** —— 状态栏是一闪而过的，事后只能靠这个页签回溯。
// 缓冲区**有界**（用户要求）：超过 256KB 就截断到 128KB，只保留最新的那半（新消息在头部）。
// 控制器侧会把 Warn/Error 广播给所有 GUI，不设上限时长时间运行会一直涨（纯内存态）。
let messageLogBytes = 0;

// 缓冲区**有界**（用户要求）：条目总字节超过 256KB 就从最旧的一端丢到 128KB。
// 控制器侧会把 Warn/Error 广播给所有 GUI，不设上限时长时间运行会一直涨（纯内存态）。
const messageLogState = ref<LogBufferState>(emptyLogBuffer());

function appendMessageLog(msg: string, tag = ''): void {
  if (!msg) return;
  const d = new Date();
  const pad = (n: number, w = 2): string => String(n).padStart(w, '0');
  const currentTime = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
      `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  const before = messageLogState.value.bytes;
  const next = pushLogEntry(messageLogState.value, msg, tag, currentTime, t('ScanLog.Alert.BufferTrimmed'));
  messageLogState.value = next;
  messageLogEntries.value = next.entries;
  if (next.bytes < before) {
    // 截断是"丢历史"，必须留痕（否则用户会以为日志本来就只有这些）
    console.warn('[ScanLog] 日志信息超过上限，已丢弃较早的条目');
  }
}

// ============================================================================
// 日志信息右键菜单（2026-10-22）：清空内容
// ============================================================================
//
// 只清 GUI **内存**里的去重缓冲（`messageLogState`），各端磁盘日志文件不受影响；
// 缓冲本来就不落盘，清空后不可恢复，故先弹确认。清空后新消息照常继续进入。
const messageLogMenu = ref<{ show: boolean; x: number; y: number }>({ show: false, x: 0, y: 0 })

function openMessageLogMenu(e: MouseEvent): void {
  closeSystemLogMenu()
  // 视口内夹紧：贴右下角右键时菜单不能跑出可视区
  const x = Math.min(e.clientX, window.innerWidth - 160)
  const y = Math.min(e.clientY, window.innerHeight - 50)
  messageLogMenu.value = { show: true, x, y }
}

function closeMessageLogMenu(): void { messageLogMenu.value.show = false }

/** 右键「清空内容」：确认后把缓冲归零（条目/时间/标记/次数全部丢弃） */
async function ctxClearMessageLogs(): Promise<void> {
  const count = messageLogEntries.value.length
  closeMessageLogMenu()
  if (!count) return
  const ok = await $alert.confirm(
    t('ScanLog.Menu.ClearMessages'),
    t('ScanLog.Confirm.ClearMessages', { n: count }),
    { confirmText: t('common.confirm'), cancelText: t('common.cancel'), type: 'warning' }
  )
  if (!ok) return
  messageLogState.value = emptyLogBuffer()
  messageLogEntries.value = []
  messageLogBytes = 0
  if (copiedTimer) { clearTimeout(copiedTimer); copiedTimer = null }
  copiedKey.value = ''
  // 清空是"用户主动丢历史"：界面保持为空（不插提示条目），只在控制台留一条痕迹便于排障
  console.info('[ScanLog] 日志信息已按用户操作清空')
}

/** 刚复制过的那条（用于给胶囊一个"已复制"反馈，1.2 秒后复位） */
const copiedKey = ref<string>('');
let copiedTimer: any = null;

/** 点击胶囊：把**该行内容**（时间 + 标记 + 正文）复制到剪贴板。
 *
 *  为什么要这个入口：日志条目是 div 渲染的（不是 textarea），用户想复制某条时只能手工拖选，
 *  长消息还容易选不全。点胶囊即复制整行，最省事。 */
async function copyLogEntry(e: LogEntryItem): Promise<void> {
  const text = `[${e.time}] ${e.tag}${e.text}`;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      // 兜底（打包后 file:// 场景可能没有 clipboard API）：临时 textarea + execCommand
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      document.body.removeChild(ta);
    }
    copiedKey.value = e.key;
    if (copiedTimer) clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => { copiedKey.value = ''; }, 1200);
  } catch (err: any) {
    $alert.error(t('common.copyFailed'), err?.message || String(err));
  }
}

function LogText(msg: string): void { appendMessageLog(msg); }
function LogText2(msg: string): void { appendMessageLog(msg, '[SPECIAL] '); }
// 开发者模式（2026-10-09）：控制器 / 扫描节点 / AiAgent 的 debug 级日志（MsgDebug 通道）。
// 加 [DEBUG] 前缀是为了和 Info 级消息一眼区分——同一个「日志信息」缓冲里混着两个级别，
// 没有前缀就只能靠读内容猜。来源（ctl/scan/aiagent）由各端自己写进正文前缀。
function LogDebugText(msg: string): void { appendMessageLog(msg, '[DEBUG] '); }
function LogScanEvent(msg: string): void { appendMessageLog(msg); }
function changeTip(): void {
  eventBus.emit('updateTipMsg', {
    msg: '',
    title: t('ScanLog.Action.Print'),
    type: 0
  });

  eventBus.emit('updateTipMsg', {
    msg: '',
    title: t('ScanLog.Action.PrintImportant'),
    type: 1
  });
}

function scan_log_TcpOnReceiveGoData(): void {
  console.log('[path_scan] 监听TCP任务数据初始化');
  // 改为订阅总线，不再直接调用 window.api?.onReceiveGoData
  unsubscribeTcp = tcpBus.on('path_scan', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      const uint8 = new Uint8Array(data);
      const decoder = new TextDecoder('utf-8');
      /*  if (commStr2 === "Msg2"){
          LogText2(uint8);
        }*/

      // console.log('[debug_go_tcp]收到 Go 数据:', strData);
      //serverResponse.value = decoder.decode(uint8);
    } catch (err: any) {
      console.error('❌ [path_scan]handleReceivedData 异常:', err.stack); // 堆栈完整
    }
  });
}

onMounted(() => {
  scan_log_TcpOnReceiveGoData();
  subscribeNodeLogBus();
  eventBus.on('addLogText', LogText);
  eventBus.on('addLogText2', LogText2);
  // 2026-10-09：开发者模式下的 debug 级日志（三端 MsgDebug 通道 → StatusBar 转发）
  eventBus.on('addDebugLogText', LogDebugText);
  // 2026-09-01：扫描节点高层事件（任务调度/POC扫描/代码审计/AI渗透等）
  // 简化版只记录关键节点，不写原始流量
  eventBus.on('addScanLogText', LogScanEvent);
});

onUnmounted(() => {
  if (unsubscribeLogBus) { unsubscribeLogBus(); unsubscribeLogBus = null; }
  if (logDaysTimer) { clearInterval(logDaysTimer); logDaysTimer = null; }
  eventBus.off('addLogText', LogText);
  eventBus.off('addLogText2', LogText2);
  eventBus.off('addDebugLogText', LogDebugText);
  eventBus.off('addScanLogText', LogScanEvent);
  if (unsubscribeTcp) {
    unsubscribeTcp();
    unsubscribeTcp = null;
  }
});
</script>

<style scoped>
/* ===== 基础容器 ===== */
.log-container {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #f8f9fa;
  font-family: 'Inter', -apple-system, BlinkMacSystemFont, sans-serif;
  overflow: hidden;
}

/* ===== 系统日志右键菜单（2026-10-13）=====
   固定定位 + 视口夹紧（见 openSystemLogMenu）；点击页面任意处关闭（根容器 @click）。 */
.slog-context-menu {
  position: fixed;
  z-index: 3000;
  min-width: 132px;
  padding: 4px;
  background: #fff;
  border: 1px solid #dee2e6;
  border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .14);
  font-size: 12px;
  color: #343a40;
}
.slog-menu-item {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-radius: 4px;
  cursor: pointer;
  white-space: nowrap;
}
.slog-menu-item:hover { background: #f1f3f5; }
.slog-menu-item--disabled { color: #adb5bd; cursor: not-allowed; }
.slog-menu-item--disabled:hover { background: transparent; }
.slog-menu-text { flex: 1 1 auto; }
/* 批量作用条数（右键的行在多选里时，动作作用于全部勾选，见 menuDates） */
.slog-menu-badge {
  flex: 0 0 auto;
  min-width: 16px;
  padding: 0 5px;
  border-radius: 8px;
  background: #e7f1ff;
  color: #0d6efd;
  font-size: 10px;
  text-align: center;
}
.slog-menu-divider { height: 1px; margin: 4px 6px; background: #e9ecef; }

/* ===== 标签页导航 ===== */
.nav.nav-tabs {
  display: flex;
  gap: 4px;
  padding: 6px 8px;
  margin: 0;
  list-style: none;
  background: #fff;
  border-bottom: 1px solid #dee2e6;
  flex-shrink: 0;
}

.nav-item {
  margin: 0 !important;
}

.nav-item .btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 12px;
  font-size: 12px;
  border-radius: 5px;
  border: 1.5px solid #dee2e6;
  background: transparent;
  color: #495057;
  cursor: pointer;
  transition: all 0.18s ease;
  font-weight: 500;
}

.nav-item .btn:hover {
  border-color: #4a80f0;
  color: #4a80f0;
  background: #f0f4ff;
}

.nav-item .btn.btn-primary {
  background: #4a80f0;
  color: white;
  border-color: #4a80f0;
}

.nav-item .btn.btn-outline-primary {
  background: transparent;
  color: #4a80f0;
  border-color: #4a80f0;
}

/* ===== 主内容区 ===== */
.main-content {
  flex: 1;
  min-height: 0;          /* 关键：允许 flex 子项收缩 */
  overflow: hidden;
  padding: 8px;
  display: flex;
  flex-direction: column;
}

/* ===== tab-pane：撑满 main-content ===== */
.tab-pane {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow: hidden;
}

/* ===== 卡片 ===== */
/* 表格卡片：铺满 tab 剩余高度（表格更高、可滚动，不再只占一小条） */
.table-card-fill {
  flex: 1 1 auto !important;
  min-height: 0 !important;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.table-card-fill .card-body {
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
}

.settings-card {
  background: #ffffff;
  border: 1px solid #dee2e6;
  border-radius: 6px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.07);
  overflow: hidden;
  flex-shrink: 0;          /* 默认不拉伸 */
}

/* 铺满剩余高度的卡片（日志textarea卡片） */
.settings-card-fill {
  flex: 1 !important;
  min-height: 0 !important;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 12px;
  background: #f8f9fa;
  border-bottom: 1px solid #dee2e6;
  flex-shrink: 0;
}

.header-icon {
  color: #4a80f0;
  flex-shrink: 0;
}

.card-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: #343a40;
  flex: 1;
}

.result-count {
  font-size: 12px;
  color: #6c757d;
}

.header-actions {
  display: flex;
  gap: 6px;
}

.card-body {
  padding: 8px;
}

/* 铺满的 card-body */
.card-body-fill {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* ===== textarea 容器 ===== */
.textarea-container {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;        /* 不让容器自身滚动，子元素各自滚动 */
}

/* 行号区域 */
.line-numbers {
  width: 48px;
  background: #f1f3f5;
  border-right: 1px solid #dee2e6;
  overflow: hidden;        /* 隐藏自身滚动条，由 JS 同步位置 */
  flex-shrink: 0;
  padding: 8px 0;
  box-sizing: border-box;
}

.line-num {
  height: 18px;            /* 与 textarea line-height 保持一致 */
  line-height: 18px;
  text-align: right;
  padding-right: 6px;
  font-family: 'Consolas', 'JetBrains Mono', monospace;
  font-size: 11px;
  color: #adb5bd;
  user-select: none;
  box-sizing: border-box;
}

/* 日志文本域 */
.log-textarea {
  flex: 1;
  border: none;
  resize: none;
  padding: 8px 10px;
  font-family: 'Consolas', 'JetBrains Mono', monospace;
  font-size: 12px;
  line-height: 18px;       /* 与 .line-num height 保持一致 */
  outline: none;
  background: #ffffff;
  color: #212529;
  overflow-y: auto;
  box-sizing: border-box;
}

.log-textarea::placeholder {
  color: #ced4da;
}

/* ===== 搜索区域 ===== */
.search-section {
  flex-shrink: 0;
  margin-bottom: 6px;
}

.search-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  background: #ffffff;
  border: 1px solid #dee2e6;
  border-radius: 5px;
  padding: 5px 8px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.05);
}

.search-type-select,
.search-input {
  padding: 4px 8px;
  border: 1.5px solid #dee2e6;
  border-radius: 4px;
  font-size: 12px;
  background: #ffffff;
  color: #495057;
  transition: border-color 0.15s ease;
}

.search-type-select { min-width: 80px; cursor: pointer; }
.search-input { flex: 1; min-width: 120px; }

.search-type-select:focus,
.search-input:focus {
  outline: none;
  border-color: #4a80f0;
}

.search-btn,
.clear-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 1.5px solid #dee2e6;
  border-radius: 4px;
  background: transparent;
  color: #6c757d;
  cursor: pointer;
  transition: all 0.15s ease;
  flex-shrink: 0;
}

.search-btn:hover { border-color: #4a80f0; color: #4a80f0; background: #f0f4ff; }
.clear-btn:hover  { border-color: #dc3545; color: #dc3545; background: #fff0f1; }

/* ===== 表格卡片（撑满） ===== */
.table-card {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.table-card .card-body {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  padding: 0;
}

.table-wrapper {
  background: #ffffff;
  overflow: auto;
  height: 100%;
}

/* 表头：窗口窄时**用省略号**，不要竖排成多行把表头撑高。
   为什么必须显式写：th 默认会按字符换行（中文尤其容易一字一行），
   表头一高整个表格的可用高度就少一截，而且看起来像坏了。 */
.data-table-small th {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 单元格同理：显示不下就省略号，不要撑高行 */
.data-table-small td {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 勾选列（系统日志的批量下载用）：居中且不参与文本省略 */
.cell-checkbox {
  text-align: center;
  vertical-align: middle;
}
.cell-checkbox input {
  cursor: pointer;
}
/* 日志信息：去重条目列表（最新在最上面，重复次数用胶囊标记） */
.log-list {
  height: 100%;
  overflow: auto;
  padding: 6px 10px;
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12px;
  line-height: 1.7;
}
.log-item {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 1px 0;
  border-bottom: 1px dashed #f0f2f5;
}
.log-time {
  flex: 0 0 auto;
  color: #909399;
}
.log-tag {
  flex: 0 0 auto;
  color: #e6a23c;
}
.log-text {
  flex: 1 1 auto;
  min-width: 0;
  color: #303133;
  /* 单条消息过长时省略，避免把行撑爆；完整内容看 title 悬浮提示 */
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 出现次数胶囊：同一消息重复出现时不刷屏，这里累加次数；点击即复制该行 */
.log-count {
  cursor: pointer;
  user-select: none;
  transition: filter .15s;
  flex: 0 0 auto;
  min-width: 34px;
  text-align: center;
  padding: 0 7px;
  border-radius: 999px;
  background: #ecf5ff;
  border: 1px solid #b3d8ff;
  color: #409eff;
  font-weight: 600;
  font-size: 11px;
  line-height: 16px;
}
.log-count:hover {
  filter: brightness(0.95);
}
/* ×1：弱化（不喧宾夺主） */
.log-count:not(.log-count-hot) {
  background: #f4f4f5;
  border-color: #e9e9eb;
  color: #909399;
}
/* ×N（N>1）：高亮，一眼看出高频项 */
.log-count-hot {
  background: #ecf5ff;
  border-color: #b3d8ff;
  color: #409eff;
}
/* 刚复制过：绿色反馈 */
.log-count-done {
  background: #f0f9eb !important;
  border-color: #c2e7b0 !important;
  color: #67c23a !important;
}
.log-empty {
  color: #909399;
  padding: 16px 0;
  text-align: center;
}

/* 任务日志"按任务聚合"视图：分组头 + 子行缩进 */
.task-group-row > td {
  background: #f5f7fa;
  font-weight: 600;
  color: #303133;
}
.task-group-name {
  margin-right: 10px;
}
.task-group-meta {
  font-weight: 400;
  color: #909399;
  font-size: 12px;
}
.task-group-child > td:first-child {
  padding-left: 18px;
}

/* 空数据提示行 */
.empty-row {
  text-align: center;
  color: #909399;
  padding: 24px 0;
}

/* ===== 表格样式 ===== */
.data-table-small {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}

.data-table-small th,
.data-table-small td {
  padding: 6px 8px;
  text-align: left;
  border-bottom: 1px solid #f1f3f4;
  font-size: 11px;
  height: 32px;
  line-height: 20px;
  vertical-align: middle;
}

.data-table-small th {
  background: #f8f9fa;
  font-weight: 600;
  color: #495057;
  position: sticky;
  top: 0;
  z-index: 10;
  border-bottom: 2px solid #dee2e6;
  height: 36px;
}

.data-table-small tbody tr { transition: background-color 0.12s ease; }
.data-table-small tbody tr:hover { background: #f0f4ff; }

.cell-fixed { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.cell-ellipsis { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 0; }

.file-name {
  display: flex;
  align-items: center;
  gap: 4px;
  font-weight: 500;
  color: #495057;
  white-space: nowrap;
  overflow: hidden;
}

.file-icon { color: #6c757d; flex-shrink: 0; }
.file-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.file-size  { font-family: 'Consolas', monospace; color: #6c757d; font-size: 10px; }
.create-time { font-size: 10px; color: #6c757d; }
.description { color: #6c757d; line-height: 1.3; }
.task-count { font-weight: 500; color: #495057; text-align: center; }

/* 漏洞统计 */
.vuln-summary { display: flex; gap: 3px; flex-wrap: nowrap; align-items: center; }

.vuln-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 5px;
  border-radius: 8px;
  font-size: 9px;
  font-weight: 500;
  white-space: nowrap;
}

.vuln-high   { background: #dc3545; color: white; }
.vuln-medium { background: #fd7e14; color: white; }
.vuln-low    { background: #28a745; color: white; }
.no-vulns    { font-size: 10px; color: #6c757d; }

/* 徽章 */
.log-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 10px;
  font-size: 10px;
  font-weight: 500;
  white-space: nowrap;
}

.log-bg-info      { background: #cfe2ff; color: #0d6efd; }
.log-bg-warning   { background: #fff3cd; color: #664d03; }
.log-bg-danger    { background: #f8d7da; color: #721c24; }
.log-bg-secondary { background: #e2e3e5; color: #41464b; }
.log-bg-primary   { background: #cfe2ff; color: #0d6efd; }
.log-bg-success   { background: #d1e7dd; color: #198754; }

/* 行背景色 */
.log-table-danger  { background-color: #f8d7da !important; }
.log-table-warning { background-color: #fff3cd !important; }
.log-table-info    { background-color: #d1ecf1 !important; }

/* ===== 按钮 ===== */
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 6px 14px;
  border: 1.5px solid #dee2e6;
  border-radius: 5px;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.18s ease;
  background: transparent;
  color: #495057;
  white-space: nowrap;
}

.btn:hover { background: #f8f9fa; border-color: #adb5bd; }
.btn:disabled { opacity: 0.5; cursor: not-allowed; }

.btn-sm  { padding: 4px 10px; font-size: 11px; }
.btn-xs  { padding: 2px 7px;  font-size: 10px; }

.btn-outline-primary { color: #4a80f0; border-color: #4a80f0; background: transparent; }
.btn-outline-primary:hover { background: #4a80f0; color: white; }

/* ===== 分页 ===== */
.pagination-card { flex-shrink: 0; }
.pagination-card .card-body { padding: 6px 12px; }

.pagination-container {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.pagination-info { font-size: 11px; color: #6c757d; }

.pagination-controls { display: flex; gap: 8px; align-items: center; }

.page-size-selector {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
}

.page-size-selector label { margin: 0; color: #6c757d; }

.page-size-selector .form-select {
  padding: 2px 6px;
  font-size: 11px;
  border: 1.5px solid #dee2e6;
  border-radius: 4px;
  cursor: pointer;
  appearance: none;
  -webkit-appearance: none;
}

.page-navigation { display: flex; align-items: center; gap: 6px; }

.page-info {
  font-size: 11px;
  color: #495057;
  min-width: 50px;
  text-align: center;
}

/* ===== 空状态 ===== */
.text-center { text-align: center; }
.text-muted  { color: #6c757d; }
.py-2        { padding: 8px 0; }

/* ===== 滚动条 ===== */
::-webkit-scrollbar { width: 5px; height: 5px; }
::-webkit-scrollbar-track { background: #f1f3f4; }
::-webkit-scrollbar-thumb { background: #ced4da; border-radius: 3px; }
::-webkit-scrollbar-thumb:hover { background: #adb5bd; }

/* ===== 响应式 ===== */
@media (max-width: 1200px) {
  .data-table-small th,
  .data-table-small td { padding: 4px 6px; font-size: 10px; }
}
</style>