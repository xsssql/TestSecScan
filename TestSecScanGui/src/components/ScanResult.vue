<template>
  <div class="scan-result-container" ref="containerRef" @contextmenu.prevent="showPluginCtxMenu($event)">
    <!-- 左侧树形面板 -->
    <div class="left-panel" :style="{ width: leftWidth + 'px', minWidth: leftWidth + 'px', maxWidth: leftWidth + 'px' }">
      <!-- 刷新中的轻量状态条（2026-10-21）：已有结果时刷新（切页签/AI 回写/误报标记）不遮挡树，
           只在顶部提示"仍在加载"，避免用户以为面板卡死。 -->
      <div v-if="resultLoading && !resultInitialLoading && !resultInitialErrorVisible" class="scan-result-refreshing" role="status" aria-live="polite">
        <span class="scan-result-refreshing-spinner" aria-hidden="true"></span>
        <span class="scan-result-refreshing-text">{{ $t('ScanResult.Loading.Refreshing') }}</span>
        <span class="scan-result-refreshing-elapsed">{{ $t('ScanResult.Loading.Elapsed', { seconds: resultLoadingElapsed }) }}</span>
      </div>
      <ScanTreePanel
          :scan-results="scanResults"
          :expanded-nodes="expandedNodes"
          :vulnerability-expanded="vulnerabilityExpanded"
          :selected-url="selectedUrl"
          :selected-vulnerability="selectedVulnerability"
          :selection-kind="selectionKind"
          :active-filters="activeFilters"
          :active-tag-filters="activeTagFilters"
          @update:active-filters="activeFilters = $event"
          @toggle-node="ScanResultTreeFrameOpenShrink"
          @toggle-vuln="toggleExpand"
          @select-vuln="selectVulnerabilityNode"
          @select-url="selectUrl"
          @context-menu="showContextMenu"
          @vuln-context-menu="showVulnContextMenu"
      />
      <!-- 分页加载更多（2026-09-19）：漏洞很多时不再一次性全量拉取，
           首屏只拉一页；此处按 Total 判断是否还有下一页。
           2026-10-21：补超时/错误重试与"已全部加载"状态，避免永远停在"加载中"。 -->
      <div v-if="hasMorePage(nextRawOffset, resultTotal)" class="scan-result-loadmore">
        <button class="loadmore-btn" :class="{ 'loadmore-btn-error': !!resultLoadMoreError }" :disabled="resultLoadingMore" @click="loadMoreScanResult">
          {{ resultLoadingMore
              ? $t('ScanResult.LoadMore.Loading')
              : (resultLoadMoreError
                  ? $t('ScanResult.LoadMore.Retry')
                  : $t('ScanResult.LoadMore.Button', { loaded: nextRawOffset, total: resultTotal })) }}
        </button>
      </div>
      <div v-else-if="loadedVulns.length" class="scan-result-loadmore-done">
        {{ $t('ScanResult.LoadMore.AllLoaded', { loaded: loadedVulns.length }) }}
      </div>
      <!-- 错误提示独立于分页按钮：首屏/增量请求失败时也要能看见，而不是只在"还有下一页"时显示 -->
      <div v-if="resultLoadMoreError" class="loadmore-error loadmore-error-block" :title="resultLoadMoreError">{{ resultLoadMoreError }}</div>

      <!-- 首屏加载态（2026-10-21）：
           漏洞很多（实测 2000+ 条，多为误报）时，控制器首屏要解析全量行做等级统计/域名分组，
           返回前左侧树是空的，用户无法判断"在加载 / 出 bug / 已加载完"。
           这里在**还没有任何可显示结果**时盖一层明确提示：转圈 + 已等待秒数 + 预计漏洞数 + 超时重试。
           已有结果时走上面的细条，不遮挡用户正在看的树。 -->
      <div
          v-if="resultInitialLoading || resultInitialErrorVisible || resultEmptyLoaded"
          class="scan-result-loading-overlay"
          role="status"
          aria-live="polite"
      >
        <div v-if="resultInitialLoading" class="scan-result-loading-card">
          <div class="scan-result-loading-spinner" aria-hidden="true"></div>
          <div class="scan-result-loading-title">{{ $t('ScanResult.Loading.Title') }}</div>
          <div class="scan-result-loading-elapsed">{{ $t('ScanResult.Loading.Elapsed', { seconds: resultLoadingElapsed }) }}</div>
          <div class="scan-result-loading-track" aria-hidden="true"><span class="scan-result-loading-bar"></span></div>
          <div v-if="loadingExpectedTotal > 0" class="scan-result-loading-expected">
            {{ $t('ScanResult.Loading.Expected', { total: loadingExpectedTotal }) }}
          </div>
          <div class="scan-result-loading-hint">
            {{ resultLoadingElapsed >= 10 ? $t('ScanResult.Loading.SlowHint') : $t('ScanResult.Loading.Hint') }}
          </div>
        </div>
        <div v-else-if="resultInitialErrorVisible" class="scan-result-loading-card">
          <div class="scan-result-loading-failed-icon" aria-hidden="true">!</div>
          <div class="scan-result-loading-title">{{ $t('ScanResult.Loading.FailedTitle') }}</div>
          <div class="scan-result-loading-error" :title="resultFirstLoadError">{{ resultFirstLoadError }}</div>
          <button class="scan-result-loading-retry" @click="retryFirstLoad">{{ $t('ScanResult.Loading.Retry') }}</button>
        </div>
        <div v-else class="scan-result-loading-card">
          <div class="scan-result-loading-empty-icon" aria-hidden="true">✓</div>
          <div class="scan-result-loading-title">{{ $t('ScanResult.Loading.Empty') }}</div>
        </div>
      </div>
    </div>

    <!-- 拖拽分割条 -->
    <div class="resize-divider" @mousedown.prevent="startDrag">
      <div class="divider-line"></div>
    </div>

    <!-- 右侧详情面板 -->
    <div class="right-panel">
      <nav class="main-tabs">
        <button class="main-tab-btn" :class="{ active: mainTab === 'task' }" @click="mainTab = 'task'">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="9" y1="21" x2="9" y2="9"/></svg>
          <span>{{ $t('ScanResult.Tab.TaskDetail') }}</span>
        </button>
        <button class="main-tab-btn" :class="{ active: mainTab === 'vuln' }" @click="mainTab = 'vuln'">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
          <span>{{ $t('CaResult.Tab.VulnDetail') }}</span>
        </button>
      </nav>

      <!-- 任务详情（2026-09-24 改真实数据）：
           此前 taskInfo 是一份写死的演示对象（任务名"Web安全扫描-20240101"、时间 2024-01-01、
           引擎 ScanEngine-Pro…），任务发起记录区则是 5243 条 `漏洞模板-N` 假数据 —— 与用户在
           「新建Web任务」里填的内容完全无关。现改为：挂载时按 TaskIde 拉 GetTaskDetails
           （完整任务配置）+ GetTaskLogList（该任务的发起批次），全部展示真实值。 -->
      <TaskDetailPanel
          v-show="mainTab === 'task'"
          :task-info="taskInfo"
          :domains="taskDomains"
          :batches="taskBatches"
          :batch-search="batchSearch"
          :current-page="batchPage"
          :page-size="batchPageSize"
          :total-pages="batchTotalPages"
          :total-vuln-count="totalVulnCount"
          :vuln-stats="vulnStats"
          :filtered-batches="filteredBatches"
          :paginated-batches="paginatedBatches"
          :batch-loading="batchLoading"
          @update:search="batchSearch = $event"
          @prev-page="prevBatchPage"
          @next-page="nextBatchPage"
          @update:page-size="batchPageSize = $event"
          @show-domain="showDomainDetail"
      />

      <!-- 漏洞详情 -->
      <VulnDetailPanel
          v-show="mainTab === 'vuln'"
          :selected-vulnerability="selectedVulnerability"
          :selected-url-data="selectedUrlData"
          :current-request-index="currentRequestIndex"
          :total-requests="totalRequests"
          :can-navigate="canNavigate"
          :is-split-layout="isSplitLayout"
          :is-editing-rank="isEditingRank"
          :rank-select-ref="rankSelectRef"
          :active-tab="activeTab"
          :verify-busy="verifyBusy"
          :retest-busy="retestBusy"
          :task-ide="taskData?.TaskIde"
          :active="mainTab === 'vuln'"
          :can-prev-vuln="canPrevVuln"
          :can-next-vuln="canNextVuln"
          :vuln-index="currentVulnIndex"
          :vuln-total="flatUrlNodes.length"
          @update:active-tab="onDetailTabUpdate"
          @update:is-split-layout="isSplitLayout = $event"
          @toggle-layout="toggleLayout"
          @prev-vuln="prevVulnerability"
          @next-vuln="nextVulnerability"
          @start-edit-rank="startEditRank"
          @rank-change="handleRankChange"
          @show-history="handleShowHistory"
          @verify-vuln="handleVerifyVuln"
          @retest-vuln="handleRetestVuln"
          @retest-history="handleRetestHistory"
          @ai-verify-vuln="aiVerifyFromDetail"
          @reload-detail="reloadVulnDetail"
      />
    <!-- 复测历史（2026-12-20）：每次复测的快照与三值结论 -->
    <div v-if="retestHistory.visible" class="retest-mask" @click.self="retestHistory.visible = false">
      <div class="retest-box">
        <div class="retest-head">
          <span>{{ $t('VulnDetail.Action.RetestHistory') }}</span>
          <span class="retest-sub">{{ retestHistory.vulnName }}</span>
          <button class="retest-close" @click="retestHistory.visible = false">×</button>
        </div>
        <div v-if="retestHistory.loading" class="retest-empty">{{ $t('common.loading') }}</div>
        <div v-else-if="!retestHistory.records.length" class="retest-empty">{{ $t('VulnDetail.Retest.NoHistory') }}</div>
        <table v-else class="retest-table">
          <thead><tr><th>#</th><th>{{ $t('VulnDetail.Retest.StartedAt') }}</th><th>{{ $t('VulnDetail.Retest.Conclusion') }}</th><th>{{ $t('VulnDetail.Retest.RankBefore') }}</th><th>{{ $t('VulnDetail.Retest.Evidence') }}</th></tr></thead>
          <tbody>
            <tr v-for="r in retestHistory.records" :key="r.RetestKey">
              <td>{{ r.Seq }}</td>
              <td>{{ r.StartedAt }}</td>
              <td><span class="retest-tag" :class="'retest-tag--' + retestTagOf(r)">{{ retestTextOf(r) }}</span></td>
              <td>{{ r.RankBefore }}</td>
              <td><pre class="retest-evidence">{{ r.Evidence || r.ErrorMessage || '-' }}</pre></td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    </div>
    <!-- URL 右键菜单 -->
    <ContextMenu
        :visible="contextMenu.visible"
        :x="contextMenu.x"
        :y="contextMenu.y"
        :active-filters="activeFilters"
        :active-tag-filters="activeTagFilters"
        @toggle-rank-filter="toggleRankFilter"
        @toggle-tag-filter="toggleTagFilter"
        @close="hideContextMenu"
        @refresh="onMenuRefresh"
        @change-rank="changeRankFromMenu"
        @edit-template="editVulnTemplate"
        @jump-to-poc-template="jumpToPocTemplate"
        @ai-analyze="aiAnalyzeFromMenu"
        @export-report="onExportReport"
    />

    <!-- 漏洞批量标记右键菜单 -->
    <ContextMenu
        :visible="vulnContextMenu.visible"
        :x="vulnContextMenu.x"
        :y="vulnContextMenu.y"
        mode="vuln"
        :vuln-count="vulnContextMenu.vulnerability?.urls?.length || 0"
        :active-filters="activeFilters"
        :active-tag-filters="activeTagFilters"
        @toggle-rank-filter="toggleRankFilter"
        @toggle-tag-filter="toggleTagFilter"
        @close="hideVulnContextMenu"
        @refresh="onMenuRefresh"
        @change-rank="batchMarkVuln"
        @jump-to-poc-template="jumpToPocTemplate"
        @ai-analyze="aiAnalyzeFromMenu"
        @ai-batch-analyze="aiBatchAnalyzeFromMenu"
        @export-report="onExportReport"
    />

    <!-- 任务级右键菜单（2026-09-24）：扫描结果**空白处**右键弹出，提供整任务「导出报告」。
         漏洞/URL 节点的右键菜单里也有同一入口（见 ContextMenu.vue 的导出子菜单，三模式共用）。 -->
    <ContextMenu
        :visible="taskContextMenu.visible"
        :x="taskContextMenu.x"
        :y="taskContextMenu.y"
        mode="task"
        :active-filters="activeFilters"
        :active-tag-filters="activeTagFilters"
        @toggle-rank-filter="toggleRankFilter"
        @toggle-tag-filter="toggleTagFilter"
        @close="hideTaskContextMenu"
        @export-report="onExportReport"
    />


    <!-- 模态框 -->
    <HistoryModal v-if="showHistoryModal" :rank-history="rankHistory" :cross-task="crossTaskHistory" :current-task-ide="taskData?.TaskIde" :get-rank-class="getRankClass" :get-rank-label="getRankLabel" @close="showHistoryModal = false" @goto-task="gotoCrossTask" />
    <DomainModal v-if="showDomainModal" :domain-info="selectedDomainInfo" @close="showDomainModal = false" />

    <!-- 插件右键菜单扩展点（scanResultList）：扫描结果空白处右键可触发插件菜单 -->
    <PluginContextMenu
        :visible="pluginCtx.visible"
        :x="pluginCtx.x"
        :y="pluginCtx.y"
        target="scanResultList"
        :context="{ taskIde: props.taskData?.TaskIde, taskName: props.taskData?.TaskName }"
        @close="pluginCtx.visible = false"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, shallowRef, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import ScanTreePanel from  '@/components/subcomponent/ScanResult/ScanTreePanel.vue'
import TaskDetailPanel from  '@/components/subcomponent/ScanResult/TaskDetailPanel.vue'
import VulnDetailPanel from  '@/components/subcomponent/ScanResult/VulnDetailPanel.vue'
import ContextMenu from  '@/components/subcomponent/ScanResult/ContextMenu.vue'
import HistoryModal from  '@/components/subcomponent/ScanResult/HistoryModal.vue'
import DomainModal from  '@/components/subcomponent/ScanResult/DomainModal.vue'
import { getRememberedDetailTab, setRememberedDetailTab } from '@/components/subcomponent/ScanResult/vulnDetailTabState'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import { safeParseMessage } from '@/components/js/tools'
import { resolveVulnText } from '@/utils/vulnLang.ts'// 多语言 POC/明细取值工具（2026-09-27）
import PluginContextMenu from '@/plugin/PluginContextMenu.vue'
import { eventBus } from '@/components/js/utils/eventBus'
import { mergeVulnPage, hasMorePage, nextPageOffset, SCAN_RESULT_PAGE_SIZE } from './js/utils/scanResultPage'
// 实时敏感信息（2026-10-09）：扫描节点直推的**临时**命中（任务开关"实时匹配敏感信息"），
// 不入库、GUI 重启即清空；这里只在建树时把它们合并进列表，渲染完全复用既有树/统计/详情
import { realtimeSensitiveOf, onRealtimeSensitive, startRealtimeSensitiveReceiver } from './js/utils/realtimeSensitive'
import { rankStatsForDisplay, statsFromLoaded, totalOfStats, excludedOfStats, type ScanVulnStats } from './js/utils/scanResultStats'
// 「上一个/下一个漏洞」序列（2026-10-21）：按 **URL** 扁平化（同一漏洞名称下多个 URL 算多个切换项）
import { flattenUrlNodes, findUrlNodeIndex, stepVulnIndex } from './js/utils/vulnListNav.ts'
// 左侧树状态过滤索引（2026-10-21）：过滤条件上移到本组件，导航也必须按同一份可见集合取序列
import { buildScanTreeFilterIndex, visibleUrlsOf, TAG_FILTER_KEYS } from './js/utils/scanTreeFilter'
// 导出报告：请求控制器渲染（html/md/docx），pdf 走主进程 Chromium 打印后保存
import { exportScanReport, type ScanReportFormat } from './js/utils/scanReportExport'

// 插件右键菜单扩展点（scanResultList）：悬浮菜单状态与打开逻辑

const { t, locale } = useI18n()
const pluginCtx = reactive({ visible: false, x: 0, y: 0 })
// 任务级右键菜单（2026-09-24）：空白处右键 → 「导出报告」（整任务一份报告，含统计/资产/全部漏洞明细）
const taskContextMenu = reactive({ visible: false, x: 0, y: 0 })
const hideTaskContextMenu = (): void => { taskContextMenu.visible = false }

function showPluginCtxMenu(e: MouseEvent): void {
  pluginCtx.visible = true
  pluginCtx.x = e.clientX
  pluginCtx.y = e.clientY
  // 同一次空白处右键同时提供「导出报告」（本面板自己实现的任务菜单）。
  // 插件菜单挂在 body 上且 z-index 更高（99999 > 10000），两者都出时会把任务菜单盖住，
  // 故给它下移一行菜单高度，保证「导出报告」始终可见可点。
  taskContextMenu.visible = true
  taskContextMenu.x = e.clientX
  taskContextMenu.y = e.clientY
  pluginCtx.y = e.clientY + 38
}

// 组件 props：接收父组件(打开的结果 Tab)传入的任务数据，TaskIde 用于匹配控制器下发的漏洞结果
const props = defineProps<{
  taskData?: any
  /** 该面板是否为当前选中页签（App.vue 是 v-for + v-show 常驻挂载，切页签不会重新挂载） */
  active?: boolean
}>()

// TCP 订阅退订函数（onMounted 时订阅，onUnmounted 时退订）
let unsubscribeTcp: any = null
let unsubscribeVerifyTcp: any = null
let unsubscribeRetestTcp: any[] = [] // 复测结果 + 复测历史（2026-12-20）
let unsubscribeHistoryTcp: any = null
let unsubscribeAiResultTcp: any = null
// 2026-09-25：控制器自动误报标记推送（VulnFalsePositiveUpdated）
let unsubscribeFpTcp: any = null
// 2026-10-15：控制器新增漏洞轻量事件（ScanVulnAdded）
let unsubscribeVulnAddedTcp: any = null
// 单条漏洞明细懒加载回包（2026-10-23）：GetVulnDetail
let unsubscribeVulnDetailTcp: any = null
// 任务详情两路（2026-09-24）：任务完整配置 + 任务发起记录
let unsubscribeTaskConfigTcp: any = null
let unsubscribeTaskBatchTcp: any = null

// 面板宽度 - 使用 px
const containerRef = ref<HTMLElement | null>(null)
const leftWidth = ref<number>(300)
const containerWidth = ref<number>(1200)
const MIN_LEFT = 2
const MAX_LEFT_RATIO = 0.6

// 拖拽状态
let isDraggingSplit = false
let dragStartX = 0
let dragStartWidth = 0

// 标签页
const mainTab = ref<string>('task')
// 2026-09-09：漏洞详情右侧 Tab 记忆——初始值取用户上次选中的 Tab（模块级记忆，跨漏洞/任务切换保留），
// 修复此前每次 selectUrl 都强制重置为 问题描述、用户每看一个漏洞都要重新点一次 请求/响应 的问题
const activeTab = ref<string>(getRememberedDetailTab())

// 用户切换详情 Tab 时记录偏好（持久到模块级状态，跨面板实例保留）
const onDetailTabUpdate = (tab: string): void => {
  activeTab.value = tab
  setRememberedDetailTab(tab)
}

// 数据（2026-10-23：改用 shallowRef）
// 漏洞明细里带着每条 URL 的请求/响应原文，大任务（2000+ 条）是几十 MB 的对象树。
// 用 ref 会让 Vue 对整个对象树做深度响应式代理（逐层 Proxy + 依赖收集），刷新时 CPU 飙升；
// 本组件对树只做"整体重建 + 整体赋值"，不依赖深层属性变更通知，故 shallowRef 语义等价且开销小一个量级。
const scanResults = shallowRef<any[]>([])
// 左侧树的状态过滤条件（2026-10-21 从 ScanTreePanel 上移）：
// 树渲染与「上一个/下一个漏洞」导航必须共用同一份过滤结果，否则导航会切到
// 当前过滤条件下左侧树根本看不到的漏洞/URL。
// 默认选中 严重/高危/中危/低危/信息/已修复，默认不显示 误报/已忽略（与旧行为一致）。
// 过滤条件下的持久化（2026-11-12）：用户调好的「等级 + 标签」过滤跨会话记住
// （此前 3.1086 的已知限制①：会话级、重启回默认）。存储键按"模块级"而非任务级——
// 过滤是用户排查习惯，跨任务保持比逐任务记忆更实用。读取失败（隐私模式/脏数据）一律回默认。
const FILTER_LS_KEY = 'tss.scanResult.filters'
// 标签过滤存储版本（2026-12-22）：新增 ai-false 等标签后，旧版本存储里没有该键——
// 旧数据迁移时把「新增的标签键」补为默认勾选，避免升级后新标签默认处于“未勾选=排除”状态。
const FILTER_TAG_VERSION = 2
const LEGACY_TAG_FILTER_KEYS = ['ai-pentest', 'ai-confirmed', 'cvelib', 'web', 'host', 'sca', 'ai-audit']
const DEFAULT_RANK_FILTERS = ['critical', 'high', 'medium', 'low', 'info', 'fixed']
function loadStoredFilters(): { ranks: string[]; tags: string[] } {
  try {
    const raw = JSON.parse(localStorage.getItem(FILTER_LS_KEY) || 'null')
    if (raw && typeof raw === 'object') {
      const ranks = Array.isArray(raw.ranks) ? raw.ranks.filter((x: any) => typeof x === 'string') : null
      let tags = Array.isArray(raw.tags) ? raw.tags.filter((x: any) => TAG_FILTER_KEYS.includes(x)) : null
      if (ranks && tags) {
        if (raw.tagVersion !== FILTER_TAG_VERSION && tags.length > 0) {
          // 旧版存储：保留用户已取消勾选的旧键，只把新增键补为勾选（默认显示）
          const added = TAG_FILTER_KEYS.filter(k => !LEGACY_TAG_FILTER_KEYS.includes(k))
          tags = Array.from(new Set([...tags, ...added]))
        }
        return { ranks, tags }
      }
    }
  } catch { /* 脏数据/隐私模式：回默认 */ }
  return { ranks: [...DEFAULT_RANK_FILTERS], tags: [...TAG_FILTER_KEYS] }
}
const storedFilters = loadStoredFilters()
const activeFilters = ref<string[]>(storedFilters.ranks)
// 标签过滤（2026-11-12，用户需求：树右键「过滤 → 标签过滤」多选）：
// 默认**全部勾选**（= 不过滤，与既有行为完全一致）；取消勾选即隐藏带该标签的条目。
// 与 activeFilters 一样由本组件持有——树的渲染与「上一个/下一个漏洞」导航共用同一份口径。
const activeTagFilters = ref<string[]>(storedFilters.tags)
// 两个过滤集合的勾选切换（右键菜单「过滤」级联调用；数组整体替换保持响应性）
const toggleRankFilter = (key: string): void => {
  activeFilters.value = activeFilters.value.includes(key)
    ? activeFilters.value.filter((f: string) => f !== key)
    : [...activeFilters.value, key]
}
const toggleTagFilter = (key: string): void => {
  activeTagFilters.value = activeTagFilters.value.includes(key)
    ? activeTagFilters.value.filter((f: string) => f !== key)
    : [...activeTagFilters.value, key]
}
// 过滤条件变化即持久化（含 FilterBar 的清除过滤按钮经 update:active-filters 写回的情况）
watch([activeFilters, activeTagFilters], () => {
  try {
    localStorage.setItem(FILTER_LS_KEY, JSON.stringify({
      ranks: activeFilters.value, tags: activeTagFilters.value, tagVersion: FILTER_TAG_VERSION,
    }))
  } catch { /* 隐私模式/配额满：忽略，不影响功能 */ }
}, { deep: true })
const expandedNodes = ref<any>({ ScanRoot: true })
const vulnerabilityExpanded = ref<any>({})
const selectedUrl = ref<any>(null)
const selectedUrlData = ref<any>({})
const selectedVulnerability = ref<any>(null)

// ── 单条漏洞明细懒加载（2026-10-23）──────────────────────────────────────
// 列表（Lite）只回摘要 + Requests 元信息；用户选中某条 URL 时才按 VulnHash 拉完整明细
// （请求/响应原文、判定留痕、AI 报告等）。缓存少量最近查看的明细，避免反复点选重复请求；
// 完整刷新（refreshScanResult）时清空，保证不会长期持有旧报文。
const detailCache = new Map<string, any>()
const detailInFlight = new Set<string>()
const detailTimeouts = new Map<string, ReturnType<typeof setTimeout>>()
const DETAIL_CACHE_MAX = 8
function trimDetailCache(): void {
  while (detailCache.size > DETAIL_CACHE_MAX) {
    const first = detailCache.keys().next().value
    if (first === undefined) break
    detailCache.delete(first)
  }
}
// 左侧树当前高亮的是哪一层（2026-10-21）：'url' = 用户点的是 URL 节点，'vuln' = 点的是漏洞节点。
// 两类高亮互斥：点 URL 不再连带高亮父漏洞，点漏洞也不会把某个 URL 一起点亮。
const selectionKind = ref<'vuln' | 'url'>('url')
const currentRequestIndex = ref<number>(0)
// 是否正在执行漏洞验证（发送验证请求期间置灰"验证漏洞"按钮）
const verifyBusy = ref<boolean>(false)
// 验证超时保险：控制器/节点在异常分支曾只写日志不回包，按钮会永久置灰。
// 60 秒后无条件复位并提示（正常结果到达时会先 clear）。
let verifyTimer: any = null
function clearVerifyTimer(): void {
  if (verifyTimer) { clearTimeout(verifyTimer); verifyTimer = null }
}
const isSplitLayout = ref<boolean>(false)
const isEditingRank = ref<boolean>(false)
const rankSelectRef = ref<any>(null)
const showHistoryModal = ref<boolean>(false)
const showDomainModal = ref<boolean>(false)
const selectedDomainInfo = ref<any>({})

// ── 任务发起记录（原「漏洞模板列表」，2026-09-24 替换）────────────────────────
// 数据源：控制器 `GetTaskLogList` 枚举的任务日志元信息，按 `ScanBatch` 归并后**一行 = 一次发起**。
// 与「日志 > 任务日志」页签同源同口径（同一指令、同一结构 `nodelog.TaskLogBatch`），
// 只是这里只筛当前任务。字段名严格按 Go 结构体的 json tag（PascalCase）。
const taskBatches = ref<any[]>([])
const batchSearch = ref<string>('')
const batchPage = ref<number>(1)
const batchPageSize = ref<number>(10)
const batchLoading = ref<boolean>(false)

// 监听容器变化，当组件变为可见时重新计算宽度
const resizeObserver = ref<ResizeObserver | null>(null)

const handleGlobalClick = (e: MouseEvent) => {
  // 点击菜单外部时关闭所有菜单
  const menus = document.querySelectorAll('.context-menu')
  let clickedInside = false
  menus.forEach(menu => {
    if (menu.contains(e.target as Node)) clickedInside = true
  })
  if (!clickedInside) {
    hideContextMenu()
    hideVulnContextMenu()
  }
}

// 漏洞等级修改历史时间线（从后端数据库读取，本地仅做临时展示）
const rankHistory = ref<any[]>([])
// 跨任务命中历史（2026-11-07，用户需求）：同一 VulnHash（域名+URL去参哈希）在全部任务中的
// 命中记录，HistoryModal 展示并可点击任务名跳转对应任务扫描结果
const crossTaskHistory = ref<any[]>([])
// 记录开始编辑等级时的旧等级（用于生成准确的修改历史）
const editStartRank = ref<string>('')

// ── 任务详情真实数据（2026-09-24 重做）──────────────────────────────────────
//
// 历史实现：`taskInfo` 是一份**写死的演示对象**（任务名"Web安全扫描-20240101"、
// 时间 2024-01-01、引擎 ScanEngine-Pro / 192.168.1.100、域名 example.com…），
// 与用户在「新建Web任务」里填的内容毫无关系 —— 用户实测反馈"任务详情里面这些信息现在
// 都是错误的，和新建Web任务里面的数据完全不一致"。
//
// 现在分两路取真实数据：
//   ① 基本信息 / 扫描参数 / 扫描引擎：挂载时发 `GetTaskDetails`（TaskIde），
//      控制器走 `ApiGetNewWebTaskConfig` 读该任务落库的整份 `NewWebScanTaskConfig`
//      （来源 `webScanTask.JsonText`），经 `NewWebTaskConfig` 通道回来 ——
//      **与「编辑任务」表单同一份数据源**，两边必然一致。
//   ② 扫描域名：优先用扫描结果回包里的 `Domains`（控制器按全量漏洞行算的真实域名分组，
//      带 IP/资产数），无结果时回退任务配置的 `ScanDomain` 逗号串。
//
// `taskConfig` 存原始配置对象，展示字段全部在 `taskInfo` 里现算（时间格式化/时长/
// 文案翻译都依赖当前语言与时区，放 computed 才不会出现"切语言不重译"）。
//
// 兜底：控制器若未能返回配置（任务已删 / 应答丢失），面板不能永远停在"加载中"——
// 任务列表行（`props.taskData`）里本来就有 TaskName/ScanStartTime/TaskStatus/ScanPriority
// 等同名字段（见 `DbService.MapToTaskListData`），用它打底；配置到手后**逐字段覆盖**。
// 配置独有的字段（ScanConcurrency/RetryCount/Timeout/RefreshCookie/SelectedVulNum…）
// 在到达前显示 '—'，不猜值。
const taskConfig = ref<any>(null)

/** 展示用配置 = 任务列表行打底 + 控制器完整配置覆盖 */
const effectiveConfig = computed<any>(() => ({ ...(props.taskData || {}), ...(taskConfig.value || {}) }))

/** 格式化时间为本地字符串；Go 零值时间（0001-01-01）与空值返回 '—' */
const fmtTime = (iso: any): string => {
  if (!iso) return '—'
  const d = new Date(iso)
  if (isNaN(d.getTime()) || d.getFullYear() <= 1) return '—'
  return d.toLocaleString(undefined, {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit'
  })
}

/** 扫描时长：结束 - 开始；任一端缺失/为零值时返回 '—'（不编造时长） */
const fmtDuration = (startIso: any, endIso: any): string => {
  if (!startIso || !endIso) return '—'
  const s = new Date(startIso).getTime()
  const e = new Date(endIso).getTime()
  if (!Number.isFinite(s) || !Number.isFinite(e) || new Date(startIso).getFullYear() <= 1 || new Date(endIso).getFullYear() <= 1) return '—'
  const mins = Math.floor((e - s) / 60000)
  if (mins < 0) return '—'
  return t('common.durationHm', { h: Math.floor(mins / 60), m: mins % 60 })
}

/** 任务状态码 → 文案键（与 TaskList 的 STATUS_TEXT_KEY 同一套键，口径一致） */
const TASK_STATUS_KEY: Record<number, string> = {
  0: 'TaskList.Page.Status.Stopped',
  1: 'TaskList.Page.Status.Waiting',
  2: 'TaskList.Page.Status.Scanning',
  3: 'TaskList.Page.Status.Paused',
  4: 'TaskList.Page.Status.Completed',
  5: 'TaskList.Page.Status.Queuing',
  6: 'TaskList.Page.Status.Error',
  7: 'TaskList.Page.Status.Cancelled',
}

/** 扫描优先级协议值（urgent/high/medium/low）→ 文案键；未知值原样显示，不编造 */
const PRIORITY_KEY: Record<string, string> = {
  urgent: 'common.levelUrgent',
  high: 'common.levelHigh',
  medium: 'common.levelMedium',
  low: 'common.levelLow',
}

const taskInfo = computed<any>(() => {
  const c = effectiveConfig.value
  // 引擎：任务配置里 SelectedEngine 是节点 UUID，ScanNodeArr 是当前在线节点列表
  const engine = (c.ScanNodeArr || []).find((n: any) => n?.NodeUUID && n.NodeUUID === c.SelectedEngine) || null
  return {
    taskIde: c.TaskIde || props.taskData?.TaskIde || '',
    name: c.TaskName || t('common.noData'),
    remark: c.TaskRemark || '',
    taskType: c.TaskType || '',
    status: c.TaskStatus,
    statusText: TASK_STATUS_KEY[Number(c.TaskStatus)] ? t(TASK_STATUS_KEY[Number(c.TaskStatus)]) : '—',
    scanProgress: c.ScanProgress || '',
    createTime: fmtTime(c.CreateTime),
    startTime: fmtTime(c.ScanStartTime),
    endTime: fmtTime(c.ScanStartEndTime),
    duration: fmtDuration(c.ScanStartTime, c.ScanStartEndTime),
    // 定时任务 = 任务类型为 scheduled（NewWebScanTaskConfig.TaskType）
    isScheduled: c.TaskType === 'scheduled',
    // 优先级协议值 + 展示名分开存：CSS 类名按协议值走（切英文不会错位），文案在模板里取
    priority: c.ScanPriority || '',
    priorityText: PRIORITY_KEY[String(c.ScanPriority)] ? t(PRIORITY_KEY[String(c.ScanPriority)]) : (c.ScanPriority || '—'),
    encoding: c.PageEncoding || '—',
    refreshCookie: !!c.RefreshCookie,
    scanHost: c.ScanDomain || '—',
    concurrency: c.ScanConcurrency,
    retryCount: c.RetryCount,
    timeout: c.Timeout,
    selectedVulNum: c.SelectedVulNum,
    httpReqPackNum: c.HttpReqPackNum,
    aiEnabled: !!c.AiSettings?.Enabled,
    engineName: engine?.NodeName || '',
    engineUUID: c.SelectedEngine || '',
    engineIP: engine?.NodeIP || '',
    hostsContent: c.HostsContent || '',
    scanningRange: c.ScanningRange || '',
    skipScanDomainIP: c.SkipScanDomainIP || '',
    globalCookies: c.GlobalCookies || '',
  }
})

/**
 * 扫描域名标签（真实值）。
 *
 * 优先用扫描结果回包里的 `Domains`（控制器按**全量漏洞行** SQL 聚合，
 * 含 AssetCount —— 是"这个任务实际扫到东西的域名"）；没有结果时回退到
 * 任务配置的 `ScanDomain`（新建任务时按用户勾选的扫描目标算好、英文逗号分隔）。
 */
const taskDomains = computed<any[]>(() => {
  const fromResult: any[] = Array.isArray(lastResultMeta.value?.Domains) ? lastResultMeta.value.Domains : []
  if (fromResult.length > 0) {
    return fromResult.map((d: any) => ({
      name: String(d?.DomainName || '').trim() || t('ScanResult.Label.UnknownDomain'),
      ip: String(d?.IPAddress || ''),
      assetCount: Number(d?.AssetCount) || 0,
      profile: d?.Profile || null,
    })).filter((d: any) => d.name)
  }
  const raw = String(effectiveConfig.value?.ScanDomain || '')
  return raw.split(',').map((s: string) => s.trim()).filter(Boolean).map((name: string) => ({ name, ip: '', assetCount: 0 }))
})

const contextMenu = reactive({ visible: false, x: 0, y: 0, urlData: null as any, vulnerability: null as any })

// ── 任务发起记录：筛选 + 分页（纯前端，数据已按 TaskIde 筛过）──────────────
// 与「任务日志」页签的展示口径一致：一行 = 一个批次（一次发起），同批次的多端已由控制器归并。
const filteredBatches = computed(() => {
  const kw = batchSearch.value.trim().toLowerCase()
  if (!kw) return taskBatches.value
  return taskBatches.value.filter((b: any) =>
    [b.ScanBatch, b.StartTime, b.EndTime, b.Result, b.Error, (b.Ends || []).join(' '), (b.Nodes || []).join(' ')]
      .some((v: any) => String(v || '').toLowerCase().includes(kw))
  )
})
const batchTotalPages = computed(() => Math.max(1, Math.ceil(filteredBatches.value.length / batchPageSize.value)))
const paginatedBatches = computed(() => {
  const start = (batchPage.value - 1) * batchPageSize.value
  return filteredBatches.value.slice(start, start + batchPageSize.value)
})

// ── 漏洞统计（2026-09-22 重做）──────────────────────────────────────────────
//
// 口径必须与**任务列表徽章**完全一致（用户 2026-09-22 反馈：任务列表显示 高 538，
// 扫描结果面板却显示 高危 54 —— 两处"完全对不上"）。
//
// 历史实现（已废弃）：面板只按**已加载的当前页**自算 `Σ urls.length`。分页首屏只拉一页，
// 任务列表却是"按 scan_vuln_result 全表 COUNT(*)" ⇒ 行数一多必然对不上。
// 控制器已把按**全量行**算好的 VulnRankStats 一起下发，任务行上也有同一份
// （`ApplyTaskVulnRankCounts`），本组件此前把它存进 lastResultMeta 却从未渲染。
// 现统一走纯模块 utils/scanResultStats.ts（有单测钉住"权威统计优先"这一契约）。
const vulnStats = computed<ScanVulnStats>(() =>
  rankStatsForDisplay(lastResultMeta.value?.VulnRankStats, props.taskData)
  || statsFromLoaded(scanResults.value))

const totalVulnCount = computed(() => totalOfStats(vulnStats.value))
// 首屏加载卡片里的"预计条数"（2026-10-21）：用户报障的 2000+ 条里大量是误报/已忽略，
// 它们虽不计入"有效漏洞总数"，但同样是控制器要读取、解析的行 —— 只显示有效数会明显少报，
// 反而让等待中的用户以为"没多少数据，怎么还这么慢"。故这里用**全部行数**（含误报/忽略/信息级）。
const loadingExpectedTotal = computed(() =>
  totalOfStats(vulnStats.value) + excludedOfStats(vulnStats.value) + (Number(vulnStats.value?.info) || 0))
// 必须是**真正的布尔值**：VulnDetailPanel 的 canNavigate 声明为 boolean，
// 而 `a && b` 在 selectedVulnerability 为空时得到 null → Vue 报
// "Invalid prop: type check failed for prop canNavigate. Expected Boolean, got Null"（真机日志刷屏 26 次）。
const canNavigate = computed(() => !!selectedVulnerability.value && selectedVulnerability.value.urls.length > 1)
const totalRequests = computed(() => selectedVulnerability.value ? selectedVulnerability.value.urls.length : 0)

const getRankClass = (rank: any) => {
  if (rank === 'ignore') return 'rank-ignore'
  if (rank === 'false') return 'rank-false'
  if (rank === 'fixed') return 'rank-fixed'
  return { 4: 'rank-critical', 3: 'rank-high', 2: 'rank-medium', 1: 'rank-low', 5: 'rank-info' }[rank] || 'rank-low'
}
const getRankLabel = (rank: any) => {
  if (rank === 'ignore') return t('CaResult.Action.Ignore')
  if (rank === 'false') return t('common.statusFalsePositive')
  if (rank === 'fixed') return t('common.statusFixed')
  return { 4: t('common.levelCritical'), 3: t('common.levelHighFull'), 2: t('common.levelMediumFull'), 1: t('common.levelLowFull'), 5: t('common.levelInfo') }[rank] || t('common.levelLowFull')
}

// 方法
const ScanResultTreeFrameOpenShrink = (node: string) => { expandedNodes.value[node] = !expandedNodes.value[node] }
const toggleExpand = (name: string) => { vulnerabilityExpanded.value[name] = !vulnerabilityExpanded.value[name] }
// 选中一个 URL 实例（左侧树点击 / 上一个·下一个漏洞按钮都走这里）。
//
// 2026-10-21 用户口径：**切换漏洞只刷新内容，不自动切换 Tab**。
// 此前这里强制 `mainTab = 'vuln'` + `activeTab = 上次记住的详情页签`，导致：
//   · 用户明明停在顶部「任务详情」，点一个漏洞就被拽回「漏洞详情」；
//   · 顶部/内部页签无法保持用户的选择。
// 现在只更新选中数据；顶部 mainTab 与内部 activeTab 完全由用户点击决定。
const selectUrl = (urlData: any, vulnerability: any) => {
  if (!urlData || !vulnerability) return
  selectionKind.value = 'url' // 点的是 URL 节点：只高亮这一条 URL，不连带父漏洞
  selectedUrl.value = urlData
  selectedUrlData.value = urlData
  selectedVulnerability.value = vulnerability
  currentRequestIndex.value = Math.max(0, vulnerability.urls.indexOf(urlData))
  // 列表是摘要：选中后再按 VulnHash 懒加载完整明细（2026-10-23）
  ensureVulnDetail(urlData, vulnerability)
}

/**
 * 点击左侧树的漏洞节点（2026-10-21）。
 *
 * 高亮只落在**这个漏洞节点**上（selectionKind='vuln'），不点亮它下面的 URL 子节点，也不影响父域名。
 * 右侧详情仍需要一条 URL 可看：若当前选中的 URL 已属于本漏洞则保持不动（并同步按钮索引），
 * 否则选该漏洞下第一条 URL。这样"左侧只亮一个"与"右侧有内容"同时成立。
 */
const selectVulnerabilityNode = (vulnerability: any, visibleUrls?: any[]) => {
  if (!vulnerability) return
  selectionKind.value = 'vuln'
  selectedVulnerability.value = vulnerability
  // 2026-10-21：优先使用左侧树过滤后仍可见的 URL（未传则退回全部）。
  // 目的：关闭「已修复」等过滤后点击漏洞节点，右侧不能选中一条左侧树里已被隐藏的 URL。
  const urls = Array.isArray(visibleUrls)
    ? visibleUrls
    : (Array.isArray(vulnerability.urls) ? vulnerability.urls : [])
  if (!urls.length) return
  const cur = selectedUrl.value
  const keep = urls.find((u: any) =>
      u === cur || (cur?._nodeKey && u?._nodeKey && u._nodeKey === cur._nodeKey))
  const target = keep || urls[0]
  selectedUrl.value = target
  selectedUrlData.value = target
  currentRequestIndex.value = Math.max(0, urls.indexOf(target))
  ensureVulnDetail(target, vulnerability)
}

// 展开左侧树中包含该漏洞的域名/漏洞节点，保证选中项可见（否则用户不知道当前在看哪一条）
const revealVulnerability = (vulnerability: any) => {
  if (!vulnerability) return
  for (const d of (scanResults.value || [])) {
    const hit = (d.vulnerabilities || []).find((x: any) =>
      x === vulnerability ||
      (vulnerability.vulnHash && x.vulnHash === vulnerability.vulnHash) ||
      (!vulnerability.vulnHash && x.name === vulnerability.name))
    if (hit) {
      expandedNodes.value[d.domain] = true
      vulnerabilityExpanded.value[hit.name] = true
      return
    }
  }
}

// 「上一个/下一个漏洞」：按结果树的展示顺序（域名 → 漏洞 → URL）扁平化。
// 2026-10-21：切换粒度是 **URL** —— 同一漏洞名称下有两个 URL 就是两个切换项
// （用户明确："一个漏洞名称里面包含两个漏洞 URL 地址，这个是两个漏洞"）。
// 同时只纳入当前过滤条件下可见的 URL（与左侧树同一份索引），
// 避免关闭「已修复」后仍切到一条树里看不到的已修复 URL。
// 只切 selectedUrl/selectedVulnerability，不动 mainTab / activeTab。
const filterIndex = computed(() =>
  buildScanTreeFilterIndex(scanResults.value, activeFilters.value, activeTagFilters.value),
)
const flatUrlNodes = computed<Array<{ domain: string, vuln: any, url: any }>>(() =>
  flattenUrlNodes(scanResults.value, (v: any) => visibleUrlsOf(filterIndex.value, v)),
)
const currentVulnIndex = computed<number>(() =>
  findUrlNodeIndex(flatUrlNodes.value, selectedUrl.value, selectedVulnerability.value),
)
const canPrevVuln = computed<boolean>(() =>
  stepVulnIndex(currentVulnIndex.value, -1, flatUrlNodes.value.length) >= 0,
)
const canNextVuln = computed<boolean>(() =>
  stepVulnIndex(currentVulnIndex.value, 1, flatUrlNodes.value.length) >= 0,
)
const gotoVulnerabilityAt = (idx: number) => {
  const item = flatUrlNodes.value[idx]
  if (!item) return
  // 直接切到该 URL：左侧树高亮 URL 节点，右侧详情同步刷新。
  selectUrl(item.url, item.vuln)
  // 目标可能在折叠的域名/漏洞节点下：展开它，保证左侧能看到选中项
  revealVulnerability(item.vuln)
}
const prevVulnerability = () => {
  const next = stepVulnIndex(currentVulnIndex.value, -1, flatUrlNodes.value.length)
  if (next >= 0) gotoVulnerabilityAt(next)
}
const nextVulnerability = () => {
  const next = stepVulnIndex(currentVulnIndex.value, 1, flatUrlNodes.value.length)
  if (next >= 0) gotoVulnerabilityAt(next)
}

// 结果树重建（语言切换 / 分页追加 / 刷新）后，把选中的漏洞/URL 重新指向新对象。
// 树用对象身份判断高亮（selectedUrl === urlData），不重绑会导致"右侧还在看，左侧高亮没了"。
const resyncSelection = () => {
  const prevVuln = selectedVulnerability.value
  if (!prevVuln) return
  const prevUrl = selectedUrlData.value
  for (const d of (scanResults.value || [])) {
    const v = (d.vulnerabilities || []).find((x: any) =>
      x === prevVuln ||
      (prevVuln._nodeKey && x._nodeKey && x._nodeKey === prevVuln._nodeKey) ||
      (prevVuln.vulnHash && x.vulnHash === prevVuln.vulnHash) ||
      (!prevVuln.vulnHash && x.name === prevVuln.name))
    if (!v) continue
    selectedVulnerability.value = v
    const urls = (v.urls || []) as any[]
    // 唯一键优先：同 URL 文本的多条实例必须精确回到"用户点的那一条"；
    // 只有旧数据没有 _nodeKey 时才退回 URL 文本匹配（再退回第一条）。
    const u = urls.find((x: any) =>
        x === prevUrl || (prevUrl?._nodeKey && x._nodeKey && x._nodeKey === prevUrl._nodeKey))
        || urls.find((x: any) => x.url === prevUrl?.url)
        || urls[0]
    if (u) {
      selectedUrl.value = u
      selectedUrlData.value = u
      currentRequestIndex.value = Math.max(0, urls.indexOf(u))
      // 树重建后节点是新的摘要对象：若缓存有详情立即回填，否则重新拉一次
      ensureVulnDetail(u, v)
    }
    return
  }
}
const toggleLayout = () => { isSplitLayout.value = !isSplitLayout.value }
const startEditRank = () => {
  // 记录编辑前的旧等级，用于生成准确的修改历史
  editStartRank.value = selectedVulnerability.value?.currentRank || selectedVulnerability.value?.rank || ''
  isEditingRank.value = true
  nextTick(() => rankSelectRef.value?.focus())
}
const handleRankChange = () => {
  const nr = selectedVulnerability.value.currentRank
  const or = editStartRank.value || selectedVulnerability.value?.rank || ''
  // 同步等级修改到后端（全局状态 + 修改历史写入数据库）
  updateVulnRankBackend(selectedVulnerability.value?.vulnHash, nr, or, '手动调整')
  // 本地历史立即反映（最终以数据库为准，打开历史弹窗时会重新拉取）
  rankHistory.value.unshift({ time: new Date().toLocaleString(), user: t('ScanResult.Label.CurrentUser'), oldRank: or, newRank: nr, reason: '手动调整' })
  // 连续修改时以本次新等级作为下一次的旧等级
  editStartRank.value = nr
  isEditingRank.value = false
}
const showContextMenu = (e: MouseEvent, urlData: any, vulnerability: any) => {
  contextMenu.visible = true; contextMenu.x = e.clientX; contextMenu.y = e.clientY
  contextMenu.urlData = urlData; contextMenu.vulnerability = vulnerability
}
const hideContextMenu = () => { contextMenu.visible = false; taskContextMenu.visible = false }
// 右键菜单「刷新」（2026-10-24）：树形框节点右键菜单最顶部的手动刷新——
// 重新向控制器请求当前任务扫描结果并重建左侧树（与切页签自动刷新同一条
// refreshScanResult 链路；其内部会刷新 lastRefreshAt 节流标记，见该函数注释）。
const onMenuRefresh = () => {
  hideContextMenu()
  hideVulnContextMenu()
  refreshScanResult()
}
// ========== 漏洞节点右键菜单（批量标记） ==========
const vulnContextMenu = reactive({
  visible: false,
  x: 0,
  y: 0,
  vulnerability: null as any
})

const showVulnSub = ref(false)

const showVulnContextMenu = (e: MouseEvent, vulnerability: any) => {
  console.log('[ScanResult] showVulnContextMenu 触发:', vulnerability.name)
  vulnContextMenu.visible = true
  vulnContextMenu.x = e.clientX
  vulnContextMenu.y = e.clientY
  vulnContextMenu.vulnerability = vulnerability
}

const hideVulnContextMenu = () => {
  vulnContextMenu.visible = false
  showVulnSub.value = false
  taskContextMenu.visible = false
}

const batchMarkVuln = (targetRank: any) => {
  const vuln = vulnContextMenu.vulnerability
  if (!vuln) return
  const oldRank = vuln.currentRank || vuln.rank
  vuln.rank = targetRank
  vuln.currentRank = targetRank
  vuln.urls.forEach((urlItem: any) => {
    urlItem.rank = targetRank
  })
  // 同步等级修改到后端（全局状态 + 修改历史写入数据库）
  updateVulnRankBackend(vuln.vulnHash, targetRank, oldRank, `批量标记 ${vuln.urls.length} 个URL`)
  // 记录本地历史（最终以数据库为准）
  rankHistory.value.unshift({
    time: new Date().toLocaleString(),
    user: t('ScanResult.Label.CurrentUser'),
    oldRank: oldRank,
    newRank: targetRank,
    reason: `批量标记 ${vuln.urls.length} 个URL`
  })
  hideVulnContextMenu()
}



const changeRankFromMenu = (newRank: any) => {
  const vuln = contextMenu.vulnerability
  if (!vuln) return
  const oldRank = vuln.currentRank || vuln.rank
  vuln.currentRank = newRank
  // 同步等级修改到后端（全局状态 + 修改历史写入数据库）
  updateVulnRankBackend(vuln.vulnHash, newRank, oldRank, '右键修改')
  // 记录本地历史（最终以数据库为准）
  rankHistory.value.unshift({ time: new Date().toLocaleString(), user: t('ScanResult.Label.CurrentUser'), oldRank, newRank, reason: '右键修改' })
  hideContextMenu()
}
// 右键「编辑漏洞模版」（2026-10-16 由「跳转到漏洞列表」改造）：
// 跳到「POC模板列表」并把该模版**打开成编辑态**（用户口径："相当于在 POC 模版列表选中这个漏洞然后编辑"）。
//
// 为什么必须带 `edit: true`：原实现只调了 selectUrl —— 那只是"在当前页就地显示详情"，
// 页面根本没动，用户看到的"跳转到漏洞列表"是个空菜单项。
//
// 类型分流不在这一层做：yaml / go / wasm 走哪个编辑器由 VullList 侧的 row.PocType 决定
// （editVulnInline 已按 PocType 路由：go → Go模板、wasm → WASM模板、其余 → 漏洞配置），
// 这里只把 VulnIde（精确标识）与已知的 pocType 带过去。
const editVulnTemplate = () => {
  const vuln = contextMenu.vulnerability
  hideContextMenu()
  const vulnIde = String(vuln?.vulID || '').trim()
  const vulnName = String(vuln?.name || '').trim()
  const keyword = vulnIde || vulnName
  if (!keyword) {
    $alert.warning(t('ScanResult.Menu.EditTemplate'), t('ScanResult.Alert.MissingVulnIde'))
    return
  }
  // 代码审计规则库来源（VulnID = audit-rule-*）**不是 POC 模版**：跳到 POC 列表必然搜不到，
  // 与其让用户对着空列表发呆，不如直接说清该去哪儿编辑（审计规则在「代码审计规则」里维护）。
  if (vulnIde.startsWith('audit-rule-')) {
    $alert.info(t('ScanResult.Menu.EditTemplate'), t('ScanResult.Alert.AuditRuleNotPoc'))
    return
  }
  eventBus.emit('jump-to-poc-template', {
    vulnIde,
    vulnName,
    keyword,
    // 模板属性 pocType 由控制器实时回填（yaml/go/wasm），带过去可省一次列表往返判断
    pocType: String((contextMenu.urlData as any)?.pocType || ''),
    edit: true,
    taskIde: props.taskData?.TaskIde || ''
  })
}

// 跳转到 POC 模板列表（2026-09-24）：把该漏洞的 **VulnIde** 带过去，在「POC模板列表」页直接用 ID 搜索。
//
// 为什么用 VulnIde 而不是漏洞名：`VulnIde`（如 `vuln-000007`）是 POC 的唯一标识，在控制器侧
// 的漏洞列表搜索里**参与匹配**（`GetGlobalPocPool` 对 `VulnIde` 单独做 contains，
// 见 DBSQL/DbService/VulnListNew.go），且同名漏洞可能对应多个 POC —— 用 ID 才能精确定位。
//
// 走 `eventBus` 而不是 props/emit 链：同一个 Tab 上打开着**多个**扫描结果页（2000+ 动态页签），
// 用全局事件总线让 App.vue 负责切 Tab、VulnList 负责自己接参，
// 与既有 `ai-analyze`（window CustomEvent）/ `open-user-center`（eventBus）的做法同源。
const jumpToPocTemplate = (): void => {
  // 漏洞节点菜单（vulnContextMenu）与 URL 节点菜单（contextMenu）都可能触发：
  // **漏洞节点**的 vulID 才是 POC 的 VulnIde；URL 节点不带该字段，只能回退到漏洞名。
  const vuln = vulnContextMenu.vulnerability || contextMenu.vulnerability
  hideContextMenu()
  hideVulnContextMenu()

  const vulnIde = String(vuln?.vulID || '').trim()
  const vulnName = String(vuln?.name || '').trim()
  const keyword = vulnIde || vulnName

  if (!keyword) {
    $alert.warning(t('ScanResult.Menu.JumpToPocTemplate'), t('ScanResult.Alert.MissingVulnIde'))
    return
  }

  eventBus.emit('jump-to-poc-template', {
    vulnIde,
    vulnName,
    keyword,
    taskIde: props.taskData?.TaskIde || ''
  })
}

// AI 渗透分析：URL 右键 / 漏洞右键都触发，把当前选中的漏洞交由 AiAgentPanel 处理
// 面板订阅 window 事件 'ai-analyze' 自动切换并发起 AiAnalyzeVuln 请求
const aiAnalyzeFromMenu = (): void => {
  hideContextMenu()
  hideVulnContextMenu()
  const vuln = contextMenu.vulnerability || vulnContextMenu.vulnerability
  const taskIde = props.taskData?.TaskIde
  if (!vuln || !vuln.vulnHash || !taskIde) {
    $alert.warning(t('AiAgent.Page.AiAnalyze'), t('ScanResult.Alert.MissingTaskOrHashAnalyze'))
    return
  }
  // 通过全局事件通知 AiAgentPanel：GUI 不直接依赖子组件引用，避免循环
  window.dispatchEvent(new CustomEvent('ai-analyze', {
    detail: { taskIde, vulnHash: vuln.vulnHash, question: '' }
  }))
}

// 发起 AI 验证（2026-11-01，漏洞详情页按钮）：版本指纹类发现（detectMethod=version-fingerprint）
// 由 AI 渗透代理对该目标做真实利用验证。question 自动携带版本指纹上下文，AI 据此优先做实弹验证。
const aiVerifyFromDetail = (): void => {
  const vuln = selectedUrlData.value
  const taskIde = props.taskData?.TaskIde
  if (!vuln || !vuln.vulnHash || !taskIde) {
    $alert.warning(t('VulnDetail.Action.AiVerify'), t('ScanResult.Alert.MissingTaskOrHashAnalyze'))
    return
  }
  window.dispatchEvent(new CustomEvent('ai-analyze', {
    detail: {
      taskIde,
      vulnHash: vuln.vulnHash,
      question: t('VulnDetail.AiVerify.Question')
    }
  }))
}

// AI 批量分析：把当前任务全部已加载漏洞（去重）交给 AiAgentPanel 批量下发。
// 控制器按漏洞等级从高到低组成优先级队列顺序执行（上限 50 个）。
const aiBatchAnalyzeFromMenu = (): void => {
  hideVulnContextMenu()
  const taskIde = props.taskData?.TaskIde
  const hashes: string[] = []
  scanResults.value.forEach((r: any) => r.vulnerabilities.forEach((v: any) => {
    if (v.vulnHash && !hashes.includes(v.vulnHash)) hashes.push(v.vulnHash)
  }))
  if (!taskIde || hashes.length === 0) {
    $alert.warning(t('AiAgent.Page.AiBatchAnalyze'), t('ScanResult.Alert.MissingTaskOrVuln'))
    return
  }
  window.dispatchEvent(new CustomEvent('ai-batch-analyze', {
    detail: { taskIde, vulnHashes: hashes.slice(0, 50) }
  }))
}

// ========== 导出报告（2026-09-24 新增） ==========
// 流程：本面板只负责「发请求 + 提示」，报告由控制器渲染（数据都在控制器侧，GUI 只加载了首屏分页），
// PDF 由 Electron 主进程用 Chromium 打印控制器产出的同一份 HTML（见 js/utils/scanReportExport.ts）。
// 导出语言跟随**当前界面语言**：中文界面出中文报告、英文界面出英文报告。
// 并发保护：一次只允许一个导出在跑（同一窗口连点两次会弹两次保存框、且大报告很吃内存）。
let reportExporting = false

const onExportReport = async (format: string): Promise<void> => {
  hideContextMenu()
  hideVulnContextMenu()
  hideTaskContextMenu()
  const taskIde = props.taskData?.TaskIde
  if (!taskIde) {
    $alert.warning(t('ScanResult.Export.Title'), t('ScanResult.Export.ErrNoTask'))
    return
  }
  if (reportExporting) return
  reportExporting = true
  $alert.info(t('ScanResult.Export.Title'), t('ScanResult.Export.Busy'))
  try {
    const res = await exportScanReport(taskIde, format as ScanReportFormat, { lang: String(locale.value || '') })
    if (res.ok) {
      $alert.success(t('ScanResult.Export.Ok'), t('ScanResult.Export.SavedTo', { path: res.filePath || '' }))
    } else if (!res.canceled) {
      $alert.error(t('ScanResult.Export.Failed'), res.error || t('common.unknownError'))
    }
  } finally {
    reportExporting = false
  }
}

// updateVulnRankBackend 把用户对漏洞等级的修改同步到后端数据库
// 后端会更新漏洞的全局用户状态（跨任务共享）+ 追加一条等级修改历史 + 同步当前任务记录。
// 数据必须按 {CommandA, Data} 包裹，控制器才能正确解析。
const updateVulnRankBackend = (vulnHash: string, newRank: any, oldRank: any, remark: string): void => {
  const taskIde = props.taskData?.TaskIde
  if (!vulnHash || !taskIde) return
  try {
    const payload = JSON.stringify({
      CommandA: 'UpdateVulnRank',
      Data: {
        TaskIde: taskIde,
        VulnHash: vulnHash,
        NewRank: String(newRank),
        OldRank: String(oldRank || ''),
        Remark: remark
      }
    })
    window.api?.TcpSend('MainGui', 'UpdateVulnRank', '', '', payload)
      .catch((err: any) => console.error('[ScanResult] 修改漏洞等级同步后端失败:', err))
  } catch (err) {
    console.error('[ScanResult] 修改漏洞等级同步后端异常:', err)
  }
}

// handleShowHistory 打开等级修改历史弹窗，并从后端数据库拉取该漏洞的历史时间线
const handleShowHistory = (): void => {
  showHistoryModal.value = true
  const vulnHash = selectedVulnerability.value?.vulnHash
  if (!vulnHash) return
  // 清空旧数据，等待后端返回
  rankHistory.value = []
  crossTaskHistory.value = []
  try {
    const payload = JSON.stringify({
      CommandA: 'GetVulnHistories',
      Data: { VulnHash: vulnHash }
    })
    window.api?.TcpSend('MainGui', 'GetVulnHistories', '', '', payload)
      .catch((err: any) => console.error('[ScanResult] 请求漏洞历史失败:', err))
  } catch (err) {
    console.error('[ScanResult] 请求漏洞历史异常:', err)
  }
}

// handleVulnHistoriesTcp 接收控制器返回的漏洞等级修改历史（GetVulnHistories 通道）
// 将后端 RankHistory 映射为前端时间线展示格式 {time, user, oldRank, newRank, reason}
const handleVulnHistoriesTcp = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  // 通道守卫：只处理真正的历史数据通道消息（tcpBus 历史回放会重放所有缓存消息）
  if (commStr2 !== 'GetVulnHistories') return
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
    if (!msg || !msg.Data) return
    // 校验漏洞哈希与当前选中的漏洞一致，避免多结果 Tab 串数据
    if (msg.Data.VulnHash !== selectedVulnerability.value?.vulnHash) return
    const histories = (msg.Data.Histories || []).map((h: any) => ({
      time: h.ChangeTime ? new Date(h.ChangeTime).toLocaleString() : '',
      user: h.Operator || t('common.unknown'),
      oldRank: h.OldRank,
      newRank: h.NewRank,
      reason: h.Remark || ''
    }))
    rankHistory.value = histories
    // 跨任务命中历史（同通道返回）：按最后命中时间倒序展示
    crossTaskHistory.value = Array.isArray(msg.Data.CrossTask) ? msg.Data.CrossTask : []
  } catch (err) {
    console.error('[ScanResult] 处理漏洞历史数据失败:', err)
  }
}

// gotoCrossTask 跳转到历史命中所在任务的扫描结果（2026-11-07）：
// 经 window 事件通知 App.vue 复用 handleViewScanResult（打开或切换到该任务结果 Tab）
const gotoCrossTask = (hit: any): void => {
  if (!hit?.TaskIde) return
  showHistoryModal.value = false
  window.dispatchEvent(new CustomEvent('goto-task-result', {
    detail: {
      TaskIde: hit.TaskIde,
      TaskName: hit.TaskName || hit.TaskIde,
      ScanDomain: hit.ScanDomain || '',
    },
  }))
}
// 域名详情（2026-09-24）：domain 参数可以是标签字符串，也可以是 taskDomains 里的对象。
// 对象形态时把控制器算出的 IP/资产数一起带上，不再固定返回一份假的 HTTP 响应。
const showDomainDetail = (domain: any) => {
  if (domain && typeof domain === 'object') {
    selectedDomainInfo.value = {
      domain: domain.name,
      ip: domain.ip || '',
      assetCount: domain.assetCount || 0,
      profile: domain.profile || null,
      headers: '',
      response: '',
    }
  } else {
    const hit = taskDomains.value.find((d: any) => d.name === domain)
    selectedDomainInfo.value = {
      domain: String(domain || ''),
      ip: hit?.ip || '',
      assetCount: hit?.assetCount || 0,
      profile: hit?.profile || null,
      headers: '',
      response: '',
    }
  }
  showDomainModal.value = true
}
const prevBatchPage = () => { if (batchPage.value > 1) batchPage.value-- }
const nextBatchPage = () => { if (batchPage.value < batchTotalPages.value) batchPage.value++ }
// 搜索词变化后回到第一页，否则会停在一个已不存在的页码上显示空白
watch(batchSearch, () => { batchPage.value = 1 })

// 切换界面语言后重建结果树（2026-09-27 单文件多语言）：buildScanResultTree 是幂等的
// 整体重建，多语言文本按新语言重新解析，历史漏洞明细的名称/描述即随界面语言翻译
watch(locale, () => {
  if (loadedVulns.value.length > 0) {
    buildScanResultTree({ ...(lastResultMeta.value || {}), Vulnerabilities: loadedVulns.value })
  }
})
const previousRequest = () => {
  if (currentRequestIndex.value > 0) {
    currentRequestIndex.value--
    selectedUrlData.value = selectedVulnerability.value.urls[currentRequestIndex.value]
    selectedUrl.value = selectedUrlData.value
    ensureVulnDetail(selectedUrlData.value, selectedVulnerability.value)
  }
}
const nextRequest = () => {
  if (currentRequestIndex.value < totalRequests.value - 1) {
    currentRequestIndex.value++
    selectedUrlData.value = selectedVulnerability.value.urls[currentRequestIndex.value]
    selectedUrl.value = selectedUrlData.value
    ensureVulnDetail(selectedUrlData.value, selectedVulnerability.value)
  }
}

// ========== 分割条拖拽（修复版） ==========
const startDrag = (e: MouseEvent) => {
  isDraggingSplit = true
  dragStartX = e.clientX
  dragStartWidth = leftWidth.value
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onDrag)
  document.addEventListener('mouseup', stopDrag)
}

const onDrag = (e: MouseEvent) => {
  if (!isDraggingSplit) return
  const delta = e.clientX - dragStartX
  let newWidth = dragStartWidth + delta

  // 限制最小宽度
  if (newWidth < MIN_LEFT) newWidth = MIN_LEFT
  // 限制最大宽度（不超过容器60%）
  const maxWidth = containerRef.value ? containerRef.value.offsetWidth * MAX_LEFT_RATIO : 800
  if (newWidth > maxWidth) newWidth = maxWidth

  leftWidth.value = newWidth
}

const stopDrag = () => {
  isDraggingSplit = false
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
}

// ============================================================
// 漏洞结果数据处理
// ============================================================

// 域名节点归一（2026-09-13，按用户要求保留端口）：扫描节点上报的 DomainName 可能是完整 URL
// （带 http:// 与端口），而 AI/代码审计上报的是裸主机——不归一会在扫描结果树上分裂成两个域名节点
// （实际同一域名，用户实测："敏感备份/源码文件可下载" 的域名节点与 POC 扫描的域名节点是两个）。
// 规则：去协议、去路径/查询，**保留 主机:端口**（不同端口视为不同服务，不合并）。
const normDomainNode = (raw: string): string => {
  let s = String(raw || '').trim()
  if (!s) return t('ScanResult.Label.UnknownDomain')
  const i = s.indexOf('://')
  if (i >= 0) s = s.slice(i + 3)
  s = s.split('/')[0].split('?')[0].split('#')[0]
  return s || t('ScanResult.Label.UnknownDomain')
}

// buildScanResultTree 将控制器返回的扁平漏洞数组（TaskScanResult.Vulnerabilities）
// 计算为树形结构，树形显示在用户界面计算：
//   域名(DomainName) → 漏洞(VulnName) → URL(单条漏洞实例)
// taskResult: 控制器返回的 conf.TaskScanResult 结构体
// ── 分页状态（2026-09-19）────────────────────────────────────────────
// 控制器按页返回漏洞明细（Limit<=0 为不分页），这里逐页累积后**整体重建树**——
// buildScanResultTree 是幂等的整体重建，所以累积渲染不会出现增量错乱。
// 注意：VulnRankStats/Domains 由控制器按**全量行**计算，前端不需要自己累计统计。
// shallowRef（2026-10-23）：分页累积只做整体赋值（mergeVulnPage 返回新数组），不做原地修改；
// 用 ref 会把每页的请求/响应原文全部转成响应式代理，纯属浪费（详见 scanResults 处说明）。
const loadedVulns = shallowRef<any[]>([])
const resultTotal = ref<number>(0)
const resultLoadingMore = ref<boolean>(false)
const lastResultMeta = ref<any>(null)
// 下一页 Offset 必须按**控制器原始行号**推进：控制器把 Offset 施加在原始行下标上
// （见 dispatch/ScanVulnResult.go 的 idx），而 loadedVulns 是 mergeVulnPage **按 VulnHash 去重**后的列表。
// 用去重后的长度当 Offset，一旦有行被去重就错位 —— "加载更多"会反复取到同一段、永远到不了尾。
const nextRawOffset = ref<number>(0)
// 「加载更多」错误/超时（2026-10-21）：控制器出错时可能直接 return 不回包，
// GUI 必须有超时兜底，否则按钮永远停在"加载中…"。
const resultLoadMoreError = ref<string>('')
// 控制器分页查询的 DB context 是 30s；GUI 留 5s 余量。超时后解除 loading 并显示"点击重试"。
const LOAD_MORE_TIMEOUT_MS = 35000
let resultLoadMoreTimer: ReturnType<typeof setTimeout> | null = null
const clearLoadMoreTimer = (): void => {
  if (resultLoadMoreTimer) {
    clearTimeout(resultLoadMoreTimer)
    resultLoadMoreTimer = null
  }
}

// ── 首屏/刷新加载态（2026-10-21）────────────────────────────────────────
// 报障（用户）：任务漏洞很多（误报多，实测 2000+ 条）时，右键「查看扫描结果」后整个面板
// **没有任何结果**，也看不出是"正在加载 / 出 bug / 已经加载完"。
//
// 原因：控制器首屏要解析该任务**全量行**算 VulnRankStats/Domains（分页只限制数据包加载），
// 返回前 GUI 左侧树就是空的；而此前只有「加载更多」有 loading，首屏/切页签刷新**没有任何状态**。
//
// 现在：首屏请求期间盖一层加载卡片（转圈 + 已等待秒数 + 预计总漏洞数），
// 超时给出错误与重试；有历史结果时只显示顶部细条，不遮挡用户正在看的树。
const resultLoading = ref<boolean>(false)
// 已等待秒数（每秒 +1）：长时间等待时让用户看到"它还在动"，而不是盯着空白猜有没有卡死
const resultLoadingElapsed = ref<number>(0)
// 首屏加载失败/超时的原因（卡片里展示 + 重试按钮）
const resultFirstLoadError = ref<string>('')
// 是否至少成功拿到过一次首屏回包（区分"加载中"与"加载完成但确实 0 条"）
const resultLoadedOnce = ref<boolean>(false)
// 控制器首屏查询的 DB context 是 30s，但大任务还要解析全量 JSON / 查全量全局状态 / 读模板文本，
// 故给 90s 上限；超时后允许用户手动重试（迟到的回包仍会被正常渲染并清掉错误）。
const FIRST_LOAD_TIMEOUT_MS = 90000
let resultLoadingTickTimer: ReturnType<typeof setInterval> | null = null
let resultLoadingTimeoutTimer: ReturnType<typeof setTimeout> | null = null
// 请求序号：刷新会重置序号，旧请求的定时器回调据此自动失效（避免连点/多次刷新互相覆盖状态）
let resultLoadingSeq = 0

/** 清掉加载态的计时器（每秒计时 + 超时定时器） */
const clearResultLoadingTimers = (): void => {
  if (resultLoadingTickTimer) {
    clearInterval(resultLoadingTickTimer)
    resultLoadingTickTimer = null
  }
  if (resultLoadingTimeoutTimer) {
    clearTimeout(resultLoadingTimeoutTimer)
    resultLoadingTimeoutTimer = null
  }
}

/** 开始一次首屏/刷新加载：重置计时并要求 UI 给出可见反馈 */
const beginResultLoading = (): void => {
  if (!props.taskData?.TaskIde) return // 静态占位实例（无任务）不进入加载态
  resultLoadingSeq++
  const seq = resultLoadingSeq
  resultLoading.value = true
  resultLoadingElapsed.value = 0
  resultFirstLoadError.value = ''
  // 上一次失败留在底部的错误行同步清掉：本次重试还在进行中，不应同时显示旧错误
  resultLoadMoreError.value = ''
  clearResultLoadingTimers()
  resultLoadingTickTimer = setInterval(() => {
    if (seq !== resultLoadingSeq || !resultLoading.value) return
    resultLoadingElapsed.value++
  }, 1000)
  resultLoadingTimeoutTimer = setTimeout(() => {
    if (seq !== resultLoadingSeq || !resultLoading.value) return
    failResultLoading(t('ScanResult.Loading.Timeout', { seconds: resultLoadingElapsed.value }))
  }, FIRST_LOAD_TIMEOUT_MS)
}

/** 加载成功（收到本任务的首屏回包）：清计时器、清错误，并记住"已经加载过一次" */
const finishResultLoading = (): void => {
  resultLoadingSeq++
  resultLoading.value = false
  resultLoadingElapsed.value = 0
  resultFirstLoadError.value = ''
  resultLoadedOnce.value = true
  clearResultLoadingTimers()
}

/** 首屏加载失败/超时：解除 loading，把原因留在卡片与底部错误行（可重试） */
const failResultLoading = (msg: string): void => {
  resultLoadingSeq++
  resultLoading.value = false
  resultFirstLoadError.value = msg
  resultLoadMoreError.value = msg
  clearResultLoadingTimers()
}

/** 还没有任何可显示结果时的"全屏"加载态（首屏 / 切页签刷新首屏） */
const resultInitialLoading = computed<boolean>(() =>
  resultLoading.value && !scanResults.value.length && !loadedVulns.value.length
)

/** 首屏失败且没有任何可显示结果：卡片停留在错误+重试，而不是退回空白树 */
const resultInitialErrorVisible = computed<boolean>(() =>
  !resultLoading.value && !!resultFirstLoadError.value && !scanResults.value.length && !loadedVulns.value.length
)

/** 加载完成且确实没有漏洞：明确告诉用户"加载完了，是 0 条"，避免误以为还在加载 */
const resultEmptyLoaded = computed<boolean>(() =>
  resultLoadedOnce.value && !resultLoading.value && !resultFirstLoadError.value
  && !scanResults.value.length && !loadedVulns.value.length
)

/** 错误卡片里的「重新加载」 */
const retryFirstLoad = (): void => {
  refreshScanResult()
}

// resolveDetailText 漏洞明细多语言取值（2026-09-27 单文件多语言）：
// Languages 快照按当前界面语言解析（缺失回退基准语言/平面字段），命中 payload 以
// 独立字段携带、此处按界面语言拼接证据行（节点不再把证据拼进描述文本）。
function resolveDetailText(v: any, lang: string) {
  const r = resolveVulnText({
    Languages: v.Languages,
    DefaultLanguage: v.DefaultLanguage,
    Name: v.VulnName,
    Description: v.IssueDescription,
    Solution: v.FixRecommendation,
    AffectedProducts: v.AffectedProduct
  }, lang)
  let desc = r.Description || ''
  const payload = String(v.HitPayload || '').trim()
  if (payload) {
    // 证据行标签按来源区分（2026-09-27）：审计推送的发现带的是"命中位置+内容"，
    // POC 扫描带的是命中 payload——标签文案各自准确
    const label = v.SourceTag === 'ai-audit' ? t('ScanResult.Label.CaHitEvidence') : t('ScanResult.Label.HitPayload')
    desc = (desc ? desc + '\n\n' : '') + label + payload
  }
  return { VulnName: r.Name, IssueDescription: desc, FixRecommendation: r.Solution, AffectedProducts: r.AffectedProducts }
}

/**
 * 把 GetVulnDetail 返回的完整明细回填到 URL 树节点（2026-10-23）。
 *
 * 只覆盖详情字段，不碰树结构字段（_nodeKey/url/rank/sourceTag 等）；多语言文本用
 * resolveDetailText 按**当前界面语言**重新解析（不能用 detail 的平面字段，否则切语言失效）。
 * updateSelection=true 时同步刷新 selectedUrlData（新对象引用 → VulnDetailPanel 的 watch 重建包序列）。
 */
function applyVulnDetailFields(urlNode: any, detail: any, updateSelection = true): void {
  if (!urlNode || !detail) return
  const vText = resolveDetailText(detail, String(locale.value || ''))
  const reqList: string[] = (detail.Requests || []).map((r: any) => String(r?.RequestData || ''))
  const resList: string[] = (detail.Requests || []).map((r: any) => String(r?.ResponseData || ''))
  Object.assign(urlNode, {
    requestDataList: reqList,
    responseDataList: resList,
    // 单包时保留合并字段（旧数据/插件兜底）；多包由详情面板按下标读取
    requestData: reqList.length === 1 ? reqList[0] : '',
    responseData: resList.length === 1 ? resList[0] : '',
    packetTimeList: (detail.Requests || []).map((r: any) => r.TimeMs || 0),
    protocolList: (detail.Requests || []).map((r: any) => String(r?.Protocol || '').toLowerCase()),
    domainId: detail.DomainID || urlNode.domainId || '',
    aiVerifyTag: detail.AiVerifyTag || urlNode.aiVerifyTag || '',
    aiVerifySessionId: detail.AiVerifySessionId || urlNode.aiVerifySessionId || '',
    aiVerifyReport: detail.AiVerifyReport || '',
    aiTestTag: detail.AiTestTag || urlNode.aiTestTag || '',
    aiTestTagReason: detail.AiTestTagReason || urlNode.aiTestTagReason || '',
    affectedProduct: vText.AffectedProducts || '',
    issueDescription: vText.IssueDescription || '',
    renderMode: String(detail.RenderMode || ''),
    fixRecommendation: vText.FixRecommendation || '',
    cveId: detail.CveID || '',
    cvssScore: detail.CvssScore || '',
    sensitiveText: detail.SensitiveText || '',
    sensitiveKeywords: Array.isArray(detail.SensitiveKeywords) ? detail.SensitiveKeywords : [],
    sensitiveMatchRule: detail.SensitiveMatchRule || '',
    matchEvidence: Array.isArray(detail.MatchEvidence) ? detail.MatchEvidence : [],
    // POC 判定提示（2026-12-16）：模板声明的判定原理/关键片段**渲染值**随明细下发，
    // 证据面板「POC判定提示」区块展示；三者全空时面板按 hitPayload 自动兜底组装
    payloadJudgeKind: String(detail.PayloadJudgeKind || ''),
    payloadJudgeItem: String(detail.PayloadJudgeItem || ''),
    payloadJudgeHint: String(detail.PayloadJudgeHint || ''),
    hitPayload: String(detail.HitPayload || '').trim(),
    testDepth: detail.TestDepth || '',
    // 验证漏洞数据包（2026-11-07，用户需求）：最新一次「验证漏洞」实际收发的请求/响应
    //（控制器 UpdateVulnVerifyResult 覆盖写入，只保留最新一次）；详情页下拉切换展示
    verifyRequests: Array.isArray(detail.VerifyRequests) ? detail.VerifyRequests : [],
    privilegeVuln: Number(detail.PrivilegeVuln || 0),
    fingerprint: detail.Fingerprint || '',
    pocType: String(detail.PocType || urlNode.pocType || ''),
    confidence: Number(detail.Confidence) > 0 ? Number(detail.Confidence) : null,
    detectMethod: String(detail.DetectMethod || urlNode.detectMethod || ''),
    _detailLoadedAt: Date.now(),
  })
  const cacheKey = String(urlNode.vulnHash || '')
  if (cacheKey) {
    // 先删再插：Map 的 set 不会把已存在的键移到尾部，删后重插才是真正的 LRU 顺序
    detailCache.delete(cacheKey)
    detailCache.set(cacheKey, detail)
    trimDetailCache()
  }
  if (updateSelection && selectedUrl.value && selectedUrl.value._nodeKey === urlNode._nodeKey) {
    selectedUrlData.value = { ...urlNode }
  }
}

/**
 * 强制重拉当前漏洞明细（2026-11-07）：请求报文编辑保存成功后由 VulnDetailPanel 触发——
 * 清缓存与已加载标记后重新走 ensureVulnDetail，编辑后的报文立即反映到详情面板。
 */
function reloadVulnDetail(): void {
  const urlNode = selectedUrlData.value
  const hash = String(urlNode?.vulnHash || '')
  if (!hash) return
  detailCache.delete(hash)
  detailInFlight.delete(hash)
  if (urlNode._detailLoadedAt) urlNode._detailLoadedAt = 0
  ensureVulnDetail(urlNode)
}

/**
 * 确保某条 URL 的完整明细已加载（缓存命中直接回填；否则发 GetVulnDetail）。
 * 实时敏感信息条目不入库，跳过；无 VulnHash 的旧数据也跳过（列表摘要就是它全部内容）。
 */
function ensureVulnDetail(urlNode: any, vulnerability?: any): void {  if (!urlNode) return
  // 测试数据（TestData=true）是控制器硬编码的示例，不落库，没有单条明细可拉；
  // 列表本身已带完整报文，直接跳过懒加载（否则会收到 not found）。
  if (props.taskData?.testData) return
  const hash = String(urlNode.vulnHash || '')
  if (!hash) return
  if (urlNode.realtime || vulnerability?.realtime) return
  if (urlNode._detailLoadedAt) return
  const cached = detailCache.get(hash)
  if (cached) {
    applyVulnDetailFields(urlNode, cached, true)
    return
  }
  const taskIde = props.taskData?.TaskIde
  if (!taskIde || detailInFlight.has(hash)) return
  detailInFlight.add(hash)
  const timeout = setTimeout(() => {
    detailInFlight.delete(hash)
    detailTimeouts.delete(hash)
    console.warn('[ScanResult] 获取漏洞明细超时:', hash)
  }, 10000)
  detailTimeouts.set(hash, timeout)
  try {
    const payload = JSON.stringify({
      CommandA: 'GetVulnDetail',
      Data: { TaskIde: taskIde, VulnHash: hash },
    })
    const p = window.api?.TcpSend('MainGui', 'GetVulnDetail', '', '', payload) as any
    p?.catch?.((err: any) => {
      detailInFlight.delete(hash)
      const t = detailTimeouts.get(hash)
      if (t) { clearTimeout(t); detailTimeouts.delete(hash) }
      console.warn('[ScanResult] 获取漏洞明细失败:', err)
    })
  } catch (err) {
    detailInFlight.delete(hash)
    const t = detailTimeouts.get(hash)
    if (t) { clearTimeout(t); detailTimeouts.delete(hash) }
    console.warn('[ScanResult] 获取漏洞明细异常:', err)
  }
}

// ──────── 主机扫描漏洞按组件归组（2026-10-31，见 CLAUDE.md 3.909）────────
// 主机扫描（控制器 CVE 库匹配 VulnID=vuln-cvelib / 主机组件模板 vuln-host-comp-*）的漏洞
// URL 是 tcp://host:port、AffectedProduct 携带组件名。同一个组件（如 mysql）的几十条 CVE
// 在树上各占一个二级节点，用户看不出它们属于同一个服务——归组为「组件节点」：
// 域名 → 组件（当前版本 + 推荐版本）→ 每条 CVE（标题下移到 URL 级展示）→ 详情。

/** 主机组件展示名映射（常见组件；未命中回退首字母大写） */
const hostCompPrettyNames: Record<string, string> = {
  mysql: 'MySQL', mariadb: 'MariaDB', postgresql: 'PostgreSQL', pgsql: 'PostgreSQL',
  mongodb: 'MongoDB', memcached: 'Memcached', redis: 'Redis', openssh: 'OpenSSH',
  openssl: 'OpenSSL', nginx: 'Nginx', apache: 'Apache', httpd: 'Apache httpd',
  tomcat: 'Tomcat', weblogic: 'WebLogic', jenkins: 'Jenkins', grafana: 'Grafana',
  kibana: 'Kibana', elasticsearch: 'Elasticsearch', opensearch: 'OpenSearch',
  rabbitmq: 'RabbitMQ', kafka: 'Kafka', zookeeper: 'ZooKeeper', nacos: 'Nacos',
  minio: 'MinIO', consul: 'Consul', etcd: 'etcd', docker: 'Docker',
  kubernetes: 'Kubernetes', ftp: 'FTP', smtp: 'SMTP', imap: 'IMAP', pop3: 'POP3',
  ldap: 'LDAP', rdp: 'RDP', smb: 'SMB', ssh: 'SSH', telnet: 'Telnet', vnc: 'VNC',
  ntp: 'NTP', dns: 'DNS', snmp: 'SNMP', http: 'HTTP', rsync: 'Rsync',
}

function prettyHostComponent(key: string): string {
  return hostCompPrettyNames[key] || (key.charAt(0).toUpperCase() + key.slice(1))
}

/**
 * 判断一条漏洞是否来自主机扫描（2026-10-31 协议口径升级）：
 * ① HttpMethod=HOST-SCAN——节点组件模板探测、弱口令（redis/ftp/ssh/mysql/pg/telnet/httpbasic）、
 *    资产信息条目与控制器 CVE 库匹配的统一标记，与底层协议无关；
 * ② URL 带非 http/https 的协议 scheme——tcp://（FTP/SMB/Redis/SSH 等 TCP 族）、udp://
 *    （SNMP/DNS/NTP）及未来任何主机协议自动覆盖，**不枚举协议名**；裸域名（AI 发现无 scheme）
 *    归 Web扫描，不会误伤。
 */
function isHostScanEntry(v: any): boolean {
  if (String(v.HttpMethod || '').toUpperCase() === 'HOST-SCAN') return true
  const u = String(v.URL || '').trim().toLowerCase()
  if (!u.includes('://') || u.startsWith('http://') || u.startsWith('https://')) return false
  // 代码审计/SCA 伪协议（2026-11-08 修复）：控制器审计/SCA 推送的漏洞 URL 是
  // 代码审计://清单文件:行——此前被当成非 http scheme 误判为主机扫描，进"组件归组"
  // 分支后以规则号为名生成伪组件节点（显示异常）。这类漏洞回到常规 域名→漏洞→URL 树形。
  if (u.startsWith('代码审计://')) return false
  return true
}

/**
 * 判定一条漏洞是否为"主机扫描漏洞"并返回归组键（组件名小写）；非主机漏洞返回 ''。
 * 口径：isHostScanEntry（协议/HttpMethod 任意命中）；组件名取 AffectedProduct
 * （模板命中=VulnIde，去 vuln-host-comp- 前缀；CVE 库命中=组件名本身）。
 */
function hostComponentKeyOf(v: any): string {
  if (!isHostScanEntry(v)) return ''
  const raw = String(v.AffectedProduct || v.VulnID || '').trim()
  const key = raw.replace(/^vuln-host-comp-/, '').trim().toLowerCase()
  if (!key || key === 'vuln-cvelib') return '' // 无组件信息的旧数据 / CVE 库伪模板 ID：不归组
  return key
}

/** ">=X"/">X" 推荐版本字符串的数值段比较（逐段，短者补 0） */
function compareFixVersion(a: string, b: string): number {
  const parse = (s: string): number[] => {
    const m = String(s).match(/(\d+(?:\.\d+)*)/)
    return m ? m[1].split('.').map(Number) : []
  }
  const pa = parse(a)
  const pb = parse(b)
  const n = Math.max(pa.length, pb.length)
  for (let i = 0; i < n; i++) {
    const x = pa[i] || 0
    const y = pb[i] || 0
    if (x !== y) return x < y ? -1 : 1
  }
  return 0
}

/**
 * 组件级推荐版本合并（2026-10-31 运维口径）：同组件全部漏洞的修复版本取**最大**——
 * "升级到最高那个修复版本，这一批漏洞全部消除，一次升级即可"，而不是每条 CVE 各升一次。
 * 语义合并：">=X"（右开区间，X 本身已修复）与 ">X"（闭区间，需高于 X）；
 * 版本相同并存时取更严格的 ">"（其中一条 CVE 要求高于该版本，合取后仍需高于）。
 */
function mergeFixVersion(cur: string, incoming: string): string {
  incoming = String(incoming || '').trim()
  if (!incoming) return cur
  if (!cur) return incoming
  const c = compareFixVersion(cur, incoming)
  if (c > 0) return cur
  if (c < 0) return incoming
  return cur.startsWith('>') && !cur.startsWith('>=') ? cur : incoming
}

const buildScanResultTree = (taskResult: any): void => {
  // 实时敏感信息（2026-10-09）：把节点直推的**临时**命中拼在控制器数据之前 —— 它们与常规结果
  // 同构（同一份 VulnerabilityDetail），所以树/统计/详情全都不用改；GUI 重启后 store 为空
  // （纯内存、不落盘），即达成"无需入库、仅临时显示"。
  const base: any[] = taskResult?.Vulnerabilities || []
  const list: any[] = realtimeSensitiveOf(String(props.taskData?.TaskIde || '')).concat(base)
  const results: any[] = []
  // URL 节点唯一键的出现序号（同 URL 文本的多条实例靠它区分；v-for key 与选中态都读 `_nodeKey`）
  const urlNodeSeq = new Map<string, number>()

  list.forEach((v: any) => {
    // ---------- 一级节点：域名（归一到主机名，避免协议/端口差异导致同一域名分裂） ----------
    // 域名缺失兜底（2026-11-07）：sqlmap 等插件上报的漏洞 DomainName 为空，但 URL 里
    // 有完整地址（右侧问题描述面板显示的就是它）——树里却落成"未知域名"。这里用
    // normDomainNode(URL) 兜底（去协议/路径，保留 host:端口），与右侧面板口径一致。
    const domain = normDomainNode(v.DomainName || v.URL)
    let domainNode = results.find((r: any) => r.domain === domain)
    if (!domainNode) {
      domainNode = { domain, vulnerabilities: [] }
      results.push(domainNode)
    }

    // ---------- 二级节点：漏洞名称 ----------
    // 多语言取值（2026-09-27）：名称/描述/修复建议/受影响产品按当前界面语言解析
    const vText = resolveDetailText(v, String(locale.value || ''))
    const vulnName = vText.VulnName || t('AiAgent.Result.UnknownVuln')

    // ── 扫描来源标签（2026-10-31）：主机扫描 / Web扫描 + CVE库版本匹配 ──
    // 判定口径见 isHostScanEntry：HttpMethod=HOST-SCAN 或 URL 带非 http(s) 协议 scheme
    // （tcp:// ftp:// udp:// 等任意主机协议，新建Web任务勾选主机扫描的混合任务按条区分）；
    // 其余 → Web扫描。VulnID=vuln-cvelib 为 CVE漏洞库版本匹配命中，在主机扫描标签之上叠加。
    const isHostVuln = isHostScanEntry(v)
    const scanKind: 'host' | 'web' = isHostVuln ? 'host' : 'web'
    const isCveLibMatch = String(v.VulnID || '') === 'vuln-cvelib'

    // ── 主机扫描漏洞：按组件归组（2026-10-31）──
    // 二级节点=组件（MySQL 组件（当前版本 5.7.26）），等级/推荐版本取子项最大；
    // 每条 CVE 下移为 URL 级条目（label=漏洞标题，vulnHash 保留 → 详情懒加载照常）。
    const hostCompKey = hostComponentKeyOf(v)
    let vulnNode: any
    let vulnNodeKey: string
    let cveLabel = ''
    if (hostCompKey) {
      const pretty = prettyHostComponent(hostCompKey)
      const compVersion = String(v.HitPayload || '').trim()
      vulnNodeKey = [domain, 'hostcomp', hostCompKey].join('|')
      vulnNode = domainNode.vulnerabilities.find((x: any) => x._nodeKey === vulnNodeKey)
      if (!vulnNode) {
        vulnNode = {
          _nodeKey: vulnNodeKey, isComponent: true, scanKind: 'host',
          name: compVersion
            ? t('ScanResult.Component.Group', { name: pretty, version: compVersion })
            : t('ScanResult.Component.GroupNoVer', { name: pretty }),
          rank: v.Rank, currentRank: v.CurrentRank || v.Rank,
          vulID: v.VulnID, vulnHash: '', preVulnIde: '', textsLive: false, realtime: false,
          // 组件级推荐版本（2026-10-31 运维口径）：同组件全部漏洞修复版本取最大，一次升级全消
          fixVersion: String(v.FixVersion || ''),
          cveLibCount: isCveLibMatch ? 1 : 0,
          urls: [],
        }
        domainNode.vulnerabilities.push(vulnNode)
      } else {
        // 聚合：等级/实时等级取数值最大（'false'/'ignore' 等非数值态忽略）；
        // 推荐版本按运维口径合并（版本取最大、同版本偏爱更严格的 >，见 mergeFixVersion）；
        // 组件版本留首个非空（同任务同组件版本恒定）
        const numRank = (r: any): number => (Number.isFinite(Number(r)) ? Number(r) : 0)
        if (numRank(v.Rank) > numRank(vulnNode.rank)) vulnNode.rank = v.Rank
        if (numRank(v.CurrentRank || v.Rank) > numRank(vulnNode.currentRank)) vulnNode.currentRank = v.CurrentRank || v.Rank
        vulnNode.fixVersion = mergeFixVersion(String(vulnNode.fixVersion || ''), String(v.FixVersion || ''))
        if (isCveLibMatch) vulnNode.cveLibCount = (vulnNode.cveLibCount || 0) + 1
      }
      cveLabel = vulnName
    } else {
      // 常规漏洞节点：按漏洞名称聚合
      // 漏洞节点唯一键（2026-10-21）：带域名，避免"同名漏洞跨域名"被当成同一个节点高亮。
      // 优先用 VulnHash/VulnIde 等语言无关字段，切换语言重建树时仍能对上。
      vulnNodeKey = [domain, String(v.VulnHash || v.VulnIde || v.VulnID || vulnName)].join('|')
      vulnNode = domainNode.vulnerabilities.find((x: any) => x.name === vulnName)
      if (!vulnNode) {
        // vulnHash 用于"验证漏洞"时定位到数据库中的具体漏洞记录；preVulnIde 记录前置漏洞（敏感信息/应用错误顺带发现时）
        // aiVerifyTag 为 AI 验证标签（2026-09-11：AI验证误报/AI验证成功/AI验证失败，随漏洞 JsonText 下发）
        // textsLive（2026-09-27）：TextsSource="template" = 文本来自 POC 模板/审计规则库，
        // 展示时控制器已实时回库取最新 → 树/详情打"模板实时"标签
        // sourceTag（2026-11-08）：漏洞级来源（poc/ai-audit/sca…），树上漏洞节点直接显示来源胶囊
        vulnNode = { _nodeKey: vulnNodeKey, name: vulnName, scanKind, cveLibMatch: isCveLibMatch, rank: v.Rank, currentRank: v.CurrentRank || v.Rank, vulID: v.VulnID, vulnHash: v.VulnHash, preVulnIde: v.PreVulnIde || '', aiVerifyTag: v.AiVerifyTag || '', aiVerifySessionId: v.AiVerifySessionId || '', aiVerifyReport: v.AiVerifyReport || '', textsLive: String(v.TextsSource || '') === 'template', realtime: v._Realtime === true, sourceTag: v.SourceTag || '', urls: [] }
        domainNode.vulnerabilities.push(vulnNode)
      } else if (v.AiVerifyTag && !vulnNode.aiVerifyTag) {
        // 同名漏洞多实例：任一实例带 AI 验证标签即显示（标签在实例维度回写，树节点按漏洞名聚合）
        vulnNode.aiVerifyTag = v.AiVerifyTag
        vulnNode.aiVerifySessionId = v.AiVerifySessionId || ''
      }
      // 每漏洞专属的 AI 验证报告（2026-09-16）：同名漏洞多实例时取**首个非空**的，
      // 供「AI验证详情」页签直接渲染（不再依赖共用会话）。
      if (!vulnNode.aiVerifyReport && v.AiVerifyReport) {
        vulnNode.aiVerifyReport = v.AiVerifyReport
      }
    }

    // ---------- 三级节点：URL（每个漏洞明细实例对应一个 URL 条目） ----------
    // 还原该漏洞关联的请求/响应原始数据包文本（一个漏洞可能包含多个请求步骤）
    // 2026-10-21：**不要 filter(Boolean)** —— requestDataList/responseDataList 与
    // packetTimeList/protocolList 按同一下标对应（buildPacketSlots 用 responses[i] 配对）；
    // 某组响应为空时过滤会把后面的响应前移，POC 包会显示成上一组的响应。
    // 空值保留占位，拼接展示用的 requestData/responseData 再单独过滤空串。
    const requestDataList: string[] = (v.Requests || []).map((r: any) => String(r?.RequestData || ''))
    const responseDataList: string[] = (v.Requests || []).map((r: any) => String(r?.ResponseData || ''))
    // 2026-10-23：不再 join 出第二份完整报文。详情面板优先按 requestDataList/responseDataList
    // 下标取包；只有"单包"数据才回填 requestData/responseData 作为旧数据/插件数据的兜底。
    // 原实现把每条漏洞的请求+响应全文各复制一遍（filter+join），大任务刷新时是纯 CPU/内存浪费。
    const requestData = requestDataList.length === 1 ? requestDataList[0] : ''
    const responseData = responseDataList.length === 1 ? responseDataList[0] : ''

    // 2026-09-11 URL 级发现来源：取该实例数据包携带的 SourceTag（节点上报=扫描节点POC；
    // AI 入库链路=AI自动渗透/AI代码审计POC），同一 URL 多来源时保留全部并去重（AI 优先展示）
    // 2026-09-13 修复：代码审计/AI 发现**可能没有数据包**（未构建 POC），此时数据包上没有来源标签，
    // 若只看 Requests 会退回默认「扫描节点 POC 检测发现」——AI 发现被误标成 POC 扫描。
    // 故优先用漏洞详情上的 SourceTag（detail 级），再回退到数据包级。
    const sourceSet = new Set<string>()
    if (v.SourceTag) sourceSet.add(v.SourceTag)
    for (const r of (v.Requests || [])) {
      if (r?.SourceTag) sourceSet.add(r.SourceTag)
    }
    const urlSource = Array.from(sourceSet).sort((a, b) => (a.startsWith('AI') ? -1 : 1) - (b.startsWith('AI') ? -1 : 1))[0] || ''

    // URL 节点唯一键（2026-10-21）：同漏洞下同 URL 文本的多条实例必须能区分，
    // 否则点击一条会把所有同名 URL 一起点亮，且 v-for 的 :key 重复。
    const urlBase = [vulnNodeKey, String(v.URL || ''), String(v.DomainID || ''), String(v.VulnIde || '')].join('|')
    const urlSeq = urlNodeSeq.get(urlBase) || 0
    urlNodeSeq.set(urlBase, urlSeq + 1)

    vulnNode.urls.push({
      _nodeKey: `${urlBase}|${urlSeq}`,
      url: v.URL,
      // 主机扫描组件归组（2026-10-31）：URL 级条目展示漏洞标题（tcp://host:port 对同组件全部
      // CVE 相同，原样展示会全是重复地址）；label 为空时回退展示 URL 原文。
      // 组件级推荐版本挂在组件节点上（运维一次升级口径），单条 CVE 不再各挂推荐版本徽标。
      label: cveLabel,
      cveLibMatch: isCveLibMatch, // CVE 库版本匹配命中（URL 级「版本匹配」徽标，2026-10-31）
      rank: v.Rank,
      currentRank: v.CurrentRank || v.Rank,
      // 懒加载用（2026-10-23）：任务内唯一键是 (TaskIde,VulnHash)；实时敏感信息条目不入库，
      // realtime=true 时跳过懒加载（列表摘要里已带它的敏感信息原文）。
      vulnHash: v.VulnHash || '',
      realtime: v._Realtime === true,
      requestData,
      responseData,
      // 2026-09-09：数据包列表（查看器内默认单个显示 + 上一个/下一个切换，不再用分隔线拼接展示）
      // 2026-10-21：保留空槽位，保证与 responseDataList/packetTimeList/protocolList 下标对齐
      requestDataList,
      responseDataList,
      // 2026-09-10：原始被动流量包标识（漏洞详情「原始」切换视图用，按此从控制器取最初抓包）
      domainId: v.DomainID || '',
      // 2026-09-09：各数据包请求耗时（毫秒，与 requestDataList 按索引对应，0=未知），
      // 供漏洞详情底部数据包信息栏展示（时间盲注误报观察）
      packetTimeList: (v.Requests || []).map((r: any) => r.TimeMs || 0),
      // 2026-09-16：各数据包协议（空=HTTP 兼容旧数据；tcp/udp 表示报文为 hex 原始协议 POC 数据）。
      // 与 requestDataList/responseDataList 按索引对应，供漏洞详情判断是否展示「TCP/UDP 对应 POC 数据（Hex）」提示。
      protocolList: (v.Requests || []).map((r: any) => String(r?.Protocol || '').toLowerCase()),
      // 2026-09-11：URL 级发现来源标签（扫描节点POC/AI自动渗透/AI代码审计POC，树 URL 节点胶囊）
      sourceTag: urlSource,
      // 2026-09-11：URL 级 AI 验证标签（AI验证成功/误报/失败，随实例回写；
      // 与来源标签并列显示在 URL 节点下方——一个 URL 可同时有「POC扫描」+「AI验证失败」多标签）
      aiVerifyTag: v.AiVerifyTag || '',
      aiVerifySessionId: v.AiVerifySessionId || '',
      // 每漏洞专属 AI 验证报告（Markdown，2026-09-16）：随漏洞详情下发
      aiVerifyReport: v.AiVerifyReport || '',
      // 2026-09-13：AI 测试策略标签（禁止AI测试项）——AI 受禁止技能/无害化策略限制未实测但已构建 POC 上报
      aiTestTag: v.AiTestTag || '',
      aiTestTagReason: v.AiTestTagReason || '',
      affectedProduct: vText.AffectedProducts,
      issueDescription: vText.IssueDescription,
      renderMode: (v as any).RenderMode || '',
      fixRecommendation: vText.FixRecommendation,
      cveId: v.CveID,
      cvssScore: v.CvssScore,
      // 敏感信息高亮（vuln-000007）：原文片段 + 命中关键字 + 匹配公式
      sensitiveText: v.SensitiveText || '',
      sensitiveKeywords: Array.isArray(v.SensitiveKeywords) ? v.SensitiveKeywords : [],
      sensitiveMatchRule: v.SensitiveMatchRule || '',
      // 判定规则留痕（2026-10-16）：POC 匹配阶段逐条采集的"规则定义 + 是否成立 + 实际命中内容"，
      // 供「纯文本」页「判定规则」区块展示（规整与文案映射见 js/utils/vulnJudge.ts）
      matchEvidence: Array.isArray(v.MatchEvidence) ? v.MatchEvidence : [],
      // POC 判定提示（2026-12-16）：详情加载前的树节点先透传，证据面板可即时兜底展示
      payloadJudgeKind: String(v.PayloadJudgeKind || ''),
      payloadJudgeItem: String(v.PayloadJudgeItem || ''),
      payloadJudgeHint: String(v.PayloadJudgeHint || ''),
      hitPayload: String(v.HitPayload || '').trim(),
      // 模板属性（2026-10-16）：控制器读取结果时按 VulnID 实时回查模板库回填（不在 JsonText 里），
      // 供「问题描述」页元信息展示（模板类型/测试深度/特权漏洞/匹配指纹）
      testDepth: v.TestDepth || '',
      privilegeVuln: Number(v.PrivilegeVuln || 0),
      fingerprint: v.Fingerprint || '',
      // 模板类型（yaml/go/wasm/Plugin）：元信息展示 + 右键「编辑漏洞模版」按类型跳到对应编辑器
      pocType: String(v.PocType || ''),
      // 置信度（2026-10-16 修复"恒 N/A"）：映射**此前整条缺失** —— 详情面板读 selectedUrlData.confidence，
      // 而这里从来没写过该字段，于是无论后端有没有值都显示 N/A（实测 yaml 模板 100% 填了 Confidence）。
      // 0 归一为 null（后端语义 0=未知，如 Go/WASM 模板未填），避免显示"0%"这种误导值。
      confidence: Number(v.Confidence) > 0 ? Number(v.Confidence) : null,
      // 检测方式（2026-11-01）：real-poc/version-fingerprint，随 JsonText 持久化（空=real-poc）；
      // 详情页元信息展示 + 版本指纹类提供「发起 AI 验证」入口
      detectMethod: String(v.DetectMethod || ''),
    })

    // 渲染后默认展开域名与漏洞节点，便于用户直接看到漏洞明细
    // （2026-10-31 组件归组：主机漏洞按组件节点名作展开键）
    vulnerabilityExpanded.value[vulnNode.name] = true
    expandedNodes.value[domain] = true
  })

  scanResults.value = results
  // 树重建后把选中项重绑到新对象（否则左侧 .url-node.active 的身份比较会失效）
  resyncSelection()
}

// handleScanResultTcp 接收控制器返回的任务扫描结果（GetTaskScanResult 通道）
// 只有返回结果的 TaskIde 与当前组件显示的任务一致时才会渲染，避免多结果 Tab 互相串数据
const handleScanResultTcp = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  try {
    // 通道守卫：只处理真正的扫描结果通道消息（tcpBus 历史回放会重放所有缓存消息，必须按 commStr2 过滤）
    if (commStr2 !== 'GetTaskScanResult') return
    if (!data) return
    // 将 TCP 字节数据解码为文本
    const decoder: TextDecoder = new TextDecoder('utf-8')
    let strData: string
    if (typeof data === 'string') {
      strData = data
    } else if (data instanceof Uint8Array || Array.isArray(data)) {
      strData = decoder.decode(new Uint8Array(data))
    } else {
      return
    }

    // 解析为 JSON：{ CommandA: 'GetTaskScanResult', TaskIde, Data: TaskScanResult }
    const msg = safeParseMessage(strData)
    if (!msg) return

    // 校验返回的任务与当前组件显示的任务一致
    const resultTaskIde: string = msg.Data?.TaskIde || msg.TaskIde || ''
    if (!resultTaskIde || resultTaskIde !== props.taskData?.TaskIde) return

    // 变量名不能叫 data：本函数第 6 个形参已叫 data，块级 `const data` 会在整个 try 块内
    // 遮蔽它并进入 TDZ —— 上面 `if (!data) return` 会直接抛
    // `ReferenceError: Cannot access 'data' before initialization`，
    // 于是**控制器返回的数据再完整也渲染不出来**（实测"任务列表显示 1 高危 1 中危，
    // 查看扫描结果却是空的"）。形参是 TCP 原始字节，这里是解析后的结果对象，本就不该同名。
    if (!msg.Data || typeof msg.Data !== 'object') {
      // 畸形/空回包：不能走下面的"清空列表"分支，否则会把已加载的树清掉
      clearLoadMoreTimer()
      resultLoadingMore.value = false
      const msgText = t('ScanResult.LoadMore.Failed', { msg: 'empty response' })
      // 首屏请求期间收到畸形回包：让加载卡片转成"失败 + 重试"，而不是一直转圈到超时
      if (resultLoading.value) failResultLoading(msgText)
      else resultLoadMoreError.value = msgText
      if (deltaBusy.value || deltaPending) {
        deltaBusy.value = false
        if (deltaPending) { deltaPending = false; loadScanResultDelta() }
      }
      return
    }
    const resultData: any = msg.Data || {}
    // 控制器错误回包（2026-10-21）：以前 DB 出错直接 return 不回包 ⇒ GUI 永远"加载中"。
    // 现在控制器会带 Error 回来；这里解除 loading 并显示可重试提示。
    if (resultData.Error) {
      clearLoadMoreTimer()
      resultLoadingMore.value = false
      const msgText = String(resultData.Error)
      if (resultLoading.value) failResultLoading(msgText)
      else resultLoadMoreError.value = msgText
      if (deltaBusy.value || deltaPending) {
        deltaBusy.value = false
        if (deltaPending) { deltaPending = false; loadScanResultDelta() }
      }
      return
    }
    const items: any[] = Array.isArray(resultData.Vulnerabilities) ? resultData.Vulnerabilities : []
    const paged: boolean = Number(resultData.Limit) > 0
    const pageOffset: number = Number(resultData.Offset) || 0
    if (paged) {
      // 分页模式：累积（按 VulnHash 去重、已有项位置不变），再用**累积后的完整列表**重建树
      clearLoadMoreTimer()
      resultLoadingMore.value = false
      resultLoadMoreError.value = ''
      loadedVulns.value = mergeVulnPage(loadedVulns.value, items)
      resultTotal.value = Number(resultData.Total) || loadedVulns.value.length
      // 已消费的**原始行数**：按 Offset+Limit 推进（不是 items.length——控制器会跳过坏行）
      nextRawOffset.value = nextPageOffset(
        pageOffset,
        Number(resultData.Limit) || SCAN_RESULT_PAGE_SIZE,
        Number(resultData.Total) || 0,
      )
      // 统计/域名只由首屏回包提供；翻页回包不带它们，不能覆盖首屏元信息
      if (pageOffset === 0 || !lastResultMeta.value) {
        lastResultMeta.value = resultData
      }
      // 首屏回包到达：解除加载卡片（迟到的回包同样会走到这里，顺带清掉超时错误）
      if (pageOffset === 0) finishResultLoading()
      buildScanResultTree({ ...resultData, Vulnerabilities: loadedVulns.value })
    } else {
      // 不分页（旧行为）：直接整体渲染
      clearLoadMoreTimer()
      resultLoadingMore.value = false
      resultLoadMoreError.value = ''
      loadedVulns.value = items
      resultTotal.value = Number(resultData.Total) || items.length
      nextRawOffset.value = nextPageOffset(0, items.length, resultTotal.value)
      lastResultMeta.value = resultData
      finishResultLoading()
      buildScanResultTree(resultData)
    }
    // 增量拉取收尾（2026-10-15）：任何一次结果回包都代表"拉取已结束"，据此放开 deltaBusy；
    // 期间若有事件到达（deltaPending）再补拉一次，保证末尾的漏洞不会被吞掉。
    if (deltaBusy.value || deltaPending) {
      deltaBusy.value = false
      if (deltaPending) { deltaPending = false; loadScanResultDelta() }
    }
  } catch (err) {
    console.error('[ScanResult] 处理扫描结果数据失败:', err)
  }
}

// handleVulnDetailTcp 单条漏洞明细懒加载回包（2026-10-23，ToGuiVueData/GetVulnDetail）。
// 校验 TaskIde 防多结果 Tab 串数据；按 VulnHash 找回对应 URL 节点后回填详情字段。
const handleVulnDetailTcp = (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any): void => {
  try {
    if (commStr2 !== 'GetVulnDetail') return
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
    const payload: any = msg.Data || {}
    const taskIde: string = String(payload.TaskIde || msg.TaskIde || '')
    if (!taskIde || taskIde !== props.taskData?.TaskIde) return
    const hash: string = String(payload.VulnHash || '')
    if (!hash) return
    // 本次请求已结束：清 in-flight 与超时定时器（无论成功失败）
    detailInFlight.delete(hash)
    const t = detailTimeouts.get(hash)
    if (t) { clearTimeout(t); detailTimeouts.delete(hash) }
    if (!payload.Success || !payload.Detail) {
      console.warn('[ScanResult] 漏洞明细不可用:', payload.Error || 'unknown')
      return
    }
    const detail: any = payload.Detail
    detailCache.set(hash, detail)
    trimDetailCache()
    // 找到当前树里对应的 URL 节点（(TaskIde,VulnHash) 唯一，至多一条）
    let node: any = null
    for (const d of (scanResults.value || [])) {
      for (const v of (d.vulnerabilities || [])) {
        for (const u of (v.urls || [])) {
          if (String(u.vulnHash || '') === hash) { node = u; break }
        }
        if (node) break
      }
      if (node) break
    }
    if (node) {
      applyVulnDetailFields(node, detail, true)
    } else if (String(selectedUrlData.value?.vulnHash || '') === hash) {
      // 树正在重建/节点暂时不在树里：直接回填当前选中项，避免用户看到空包
      applyVulnDetailFields(selectedUrlData.value, detail, true)
    }
  } catch (err) {
    console.error('[ScanResult] 处理漏洞明细回包失败:', err)
  }
}

// 面板可见性变化时重新取数（2026-10-15 修复「漏洞详情请求/响应数据包为空」）：
// 面板在 App.vue 里是 v-for + v-show **常驻挂载**，而结果只在"首次新建该结果 Tab"时请求过一次
// （App.vue handleViewScanResult 的 else 分支）——`onMounted` 也不会再拉。于是：
//   · 任务还在扫描时就打开过结果页 → 首屏拉到的是一份（可能为空的）快照；
//   · 之后漏洞陆续入库（控制器对普通 POC 命中**没有**推送刷新），面板不会自己更新；
//   · 右键「查看扫描结果」再次打开时，因结果 Tab 已存在只做"切页签"、**不重新请求**
//     ⇒ 用户点开漏洞详情看到的请求/响应数据包一直是空的（用户报障）。
// 现按「可见性变化」主动刷新：切到本页签（含从任务列表再次打开）就重新拉第一页。
// 与 CodeAuditResultPanel 同款处理（那边早有 `watch(() => props.active, v => { if (v) reload() })`）。
// 切换页签的自动刷新节流（2026-10-23）：大任务一次首屏要控制器全量统计 + 分页加载数据包，
// 来回点页签会在几秒内重复触发整页重拉，CPU/带宽都白烧。3 秒内重复激活直接复用现有数据；
// 期间真正的新漏洞由 ScanVulnAdded 增量链路补齐，不会漏。
let lastRefreshAt = 0
watch(() => props.active, (v) => {
  if (!v) return
  if (Date.now() - lastRefreshAt < 3000) return
  refreshScanResult()
})

// loadTestData 请求后端返回"查看扫描结果测试数据"
// 控制器收到 TestData=true 后会返回硬编码的示例漏洞数据（覆盖不同等级/状态/域名），
// 便于开发阶段观察界面是否满足要求。
// refreshScanResult 重新向控制器请求当前任务的扫描结果（AI 验证标签回写后刷新树）
const refreshScanResult = (): void => {
  const taskIde = props.taskData?.TaskIde
  if (!taskIde) return
  lastRefreshAt = Date.now()
  // 整页刷新会重建树：旧明细缓存可能已过期（AI 标签/判定留痕可能已回写），一并清掉
  detailCache.clear()
  // 首屏/刷新都要有可见的加载状态（2026-10-21）：大任务（2000+ 条）控制器返回前
  // 左侧树是空的，此前用户无法区分"在加载 / 出 bug / 已加载完"。
  beginResultLoading()
  try {
    // 刷新 = 从第一页重新拉（清空累积，避免旧数据残留）
    clearLoadMoreTimer()
    resultLoadingMore.value = false
    resultLoadMoreError.value = ''
    loadedVulns.value = []
    resultTotal.value = 0
    nextRawOffset.value = 0
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      Data: { TaskIde: taskIde, TestData: false, Offset: 0, Limit: SCAN_RESULT_PAGE_SIZE, Lite: true }
    })
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload)
      .catch((err: any) => {
        console.error('[ScanResult] 刷新扫描结果失败:', err)
        // 发送失败不会再有回包：立刻转成"失败 + 重试"，别让用户等到 60s 超时。
        // 只在仍处于本次加载态时处理（避免回包已先到、随后 promise 才 reject 的竞态覆盖成功状态）。
        if (resultLoading.value) {
          failResultLoading(t('ScanResult.LoadMore.Failed', { msg: String(err?.message || err || '') }))
        }
      })
  } catch (err) {
    console.error('[ScanResult] 刷新扫描结果异常:', err)
    if (resultLoading.value) {
      failResultLoading(t('ScanResult.LoadMore.Failed', { msg: String((err as any)?.message || err || '') }))
    }
  }
}

// ─── 新增漏洞「增量拉取」（2026-10-15，配合控制器 ScanVulnAdded 轻量事件）───────────
// 控制器在**新插入**一条漏洞时广播 {TaskIde, VulnHash, VulnName, Rank}（约 150 字节，不含报文）。
// 本面板据此只拉**增量**：从 nextRawOffset（已消费的原始行数）往后取一页。
//
// 为什么增量是安全的：控制器漏洞行 `ORDER BY Id ASC`（插入序），新增一定排在已加载区间之后，
// 所以已加载的分页与滚动位置都不受影响 —— 这也是**不能**用 refreshScanResult() 的原因
// （它会清空重拉第一页，用户已展开的分页会退回去）。
const deltaBusy = ref(false)
let deltaPending = false
let vulnAddedTimer: ReturnType<typeof setTimeout> | null = null

const loadScanResultDelta = (): void => {
  const taskIde = props.taskData?.TaskIde
  if (!taskIde) return
  if (deltaBusy.value) { deltaPending = true; return } // 正在拉：记一笔，回来后再补一次
  deltaBusy.value = true
  try {
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      Data: { TaskIde: taskIde, TestData: false, Offset: nextRawOffset.value, Limit: SCAN_RESULT_PAGE_SIZE, Lite: true }
    })
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload)
      .catch((err: any) => {
        deltaBusy.value = false
        console.error('[ScanResult] 增量拉取失败:', err)
      })
  } catch (err) {
    deltaBusy.value = false
    console.error('[ScanResult] 增量拉取异常:', err)
  }
}

// 扫描期间漏洞可能成串上报（一次命中一批 URL）→ 合并成一次增量拉取
const scheduleScanResultDelta = (): void => {
  if (vulnAddedTimer) return
  vulnAddedTimer = setTimeout(() => {
    vulnAddedTimer = null
    loadScanResultDelta()
  }, 800)
}

// handleScanVulnAddedTcp 控制器新增漏洞轻量事件：命中本任务且面板在前台 → 增量刷新
// （面板不在前台时什么都不做：切回来时 active watcher 会整页刷新，见 CLAUDE.md 3.642）
const handleScanVulnAddedTcp = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  if (commStr2 !== 'ScanVulnAdded') return
  const decoder = new TextDecoder('utf-8')
  let text = ''
  if (typeof data === 'string') {
    text = data
  } else if (data instanceof Uint8Array || Array.isArray(data)) {
    text = decoder.decode(new Uint8Array(data as ArrayBuffer))
  } else {
    return
  }
  const msg = safeParseMessage(text)
  if (!msg) return
  const taskIde: string = msg.Data?.TaskIde || msg.TaskIde || ''
  if (!taskIde || taskIde !== props.taskData?.TaskIde) return // 只关心本任务
  if (!props.active) return
  scheduleScanResultDelta()
}

// loadMoreScanResult 加载下一页漏洞明细（"加载更多"按钮）
// Offset 用 `nextRawOffset`（控制器原始行号）而不是去重后的列表长度；
// 下一页推进用 nextPageOffset(Offset, Limit, Total)，避免控制器跳过坏行时重复取同一段。
const loadMoreScanResult = (): void => {
  const taskIde = props.taskData?.TaskIde
  if (!taskIde || resultLoadingMore.value) return
  if (!hasMorePage(nextRawOffset.value, resultTotal.value)) return
  clearLoadMoreTimer()
  resultLoadMoreError.value = ''
  resultLoadingMore.value = true
  // 控制器可能因 DB 超时/异常直接 return（历史行为），GUI 必须自己解除 loading
  resultLoadMoreTimer = setTimeout(() => {
    resultLoadMoreTimer = null
    if (!resultLoadingMore.value) return
    resultLoadingMore.value = false
    resultLoadMoreError.value = t('ScanResult.LoadMore.Timeout')
  }, LOAD_MORE_TIMEOUT_MS)
  try {
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      Data: {
        TaskIde: taskIde,
        TestData: false,
        Offset: nextRawOffset.value,
        Limit: SCAN_RESULT_PAGE_SIZE,
        Lite: true,
      }
    })
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload)
      .catch((err: any) => {
        clearLoadMoreTimer()
        resultLoadingMore.value = false
        resultLoadMoreError.value = t('ScanResult.LoadMore.Failed', { msg: String(err?.message || err || '') })
        console.error('[ScanResult] 加载更多失败:', err)
      })
  } catch (err) {
    clearLoadMoreTimer()
    resultLoadingMore.value = false
    resultLoadMoreError.value = t('ScanResult.LoadMore.Failed', { msg: String((err as any)?.message || err || '') })
    console.error('[ScanResult] 加载更多异常:', err)
  }
}

// handleAiResultTcp AI 会话终态（AiAgentResult）时：若属于当前任务，自动重新拉取扫描结果。
// 2026-09-12：AI 验证标签（AI验证成功/误报/失败）在会话终态回写漏洞 JsonText，
// 此前必须重新打开任务才可见——用户实测"AI 给出误报结论但扫描结果没打标签"。
// 控制器回写是异步的，延迟 1s 再刷新，确保标签已落库。
const handleAiResultTcp = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  try {
    if (commStr2 !== 'AiAgentResult') return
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
    const resultTaskIde: string = msg.Data?.TaskIde || msg.TaskIde || ''
    if (!resultTaskIde || resultTaskIde !== props.taskData?.TaskIde) return
    setTimeout(refreshScanResult, 1000)
  } catch (err) {
    console.error('[ScanResult] 处理 AI 结果刷新失败:', err)
  }
}

// handleVulnFpUpdated 控制器自动误报标记推送（VulnFalsePositiveUpdated）：
// 2026-09-25 任务漏洞全部上报完成后，控制器对比全部已上报漏洞的返回页面
// （与任务 404 基线比对 + 同域名相似簇聚类），把高度相似的漏洞自动标记为误报(CurrentRank=false)。
// 收到推送且属于当前任务时：提示用户并重新拉取扫描结果，树形里的漏洞节点即显示误报徽章
// （与人工标记同一状态渲染，rank-false / common.statusFalsePositive，无需新增渲染逻辑）。
const handleVulnFpUpdated = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  try {
    if (commStr2 !== 'VulnFalsePositiveUpdated') return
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
    const fpData = msg.Data || {}
    const resultTaskIde: string = fpData.TaskIde || msg.TaskIde || ''
    if (!resultTaskIde || resultTaskIde !== props.taskData?.TaskIde) return
    const markedCount: number = Number(fpData.MarkedCount) || 0
    if (markedCount > 0) {
      // 提示用户本次自动误报标记的条数（文案走语言包）
      $alert.info(t('ScanResult.FpUpdated.Title'), t('ScanResult.FpUpdated.Msg').replace('%v', String(markedCount)), 5000)
    }
    setTimeout(refreshScanResult, 1000)
  } catch (err) {
    console.error('[ScanResult] 处理自动误报标记推送失败:', err)
  }
}

const loadTestData = (): void => {
  try {
    const taskIde = props.taskData?.TaskIde || 'task-test'
    // 数据必须按 {CommandA, Data} 包裹，控制器才会正确解析
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      Data: { TaskIde: taskIde, TestData: true, Lite: true }
    })
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload)
      .catch((err: any) => console.error('[ScanResult] 请求测试数据失败:', err))
  } catch (err) {
    console.error('[ScanResult] 请求测试数据异常:', err)
  }
}

// ══════════════════════════════════════════════════════════════════════════
// 任务详情数据拉取（2026-09-24 新增）
// ══════════════════════════════════════════════════════════════════════════
//
// 与「编辑任务」共用同一条通路：GUI 发 `GetTaskDetails`，控制器 `ApiGetNewWebTaskConfig`
// 读该任务落库的整份配置，经 commStr2=`NewWebTaskConfig` 回来（`{CommandA,Data}` 包裹）。
// 之所以不自己新造指令：这样"任务详情"与"编辑任务表单"永远是同一份数据，不会两边打架——
// 本次要修的就是"详情面板显示的内容跟新建任务填的完全不一致"。

/** 请求该任务的完整配置（基本信息 / 扫描参数 / 引擎都从这里来） */
const requestTaskConfig = (): void => {
  const taskIde = props.taskData?.TaskIde
  if (!taskIde) return
  try {
    const payload = JSON.stringify({ CommandA: 'GetTaskDetails', TaskIde: taskIde, Data: {} })
    window.api?.TcpSend('MainGui', 'GetTaskDetails', '', '', payload)
      .catch((err: any) => console.error('[ScanResult] 请求任务详情失败:', err))
  } catch (err) {
    console.error('[ScanResult] 请求任务详情异常:', err)
  }
}

/**
 * 请求任务发起记录（该任务的历史批次）。
 *
 * 复用「日志 > 任务日志」的同一指令 `GetTaskLogList`：控制器枚举磁盘上各端上报的任务日志
 * 元信息并按 `ScanBatch` 归并（**一行 = 一次发起**），经 commStr2=`AutoTaskLogList` 全量回给
 * 所有 GUI。回包不带 TaskIde 过滤参数，故这里收到后**自己按当前 TaskIde 筛**。
 */
let batchLoadingTimer: any = null
const requestTaskBatches = (): void => {
  try {
    batchLoading.value = true
    // 回包超时兜底：控制器未连/未响应时不能让表格永远停在"加载中…"
    // （tcpBus 的历史回放是异步的，正常路径由 handleTaskBatchTcp 清掉这个标记）
    if (batchLoadingTimer) clearTimeout(batchLoadingTimer)
    batchLoadingTimer = setTimeout(() => { batchLoading.value = false; batchLoadingTimer = null }, 10000)
    const payload = JSON.stringify({ CommandA: 'GetTaskLogList', Data: {} })
    window.api?.TcpSend('MainGui', 'GetTaskLogList', '', '', payload)
      .catch((err: any) => { batchLoading.value = false; console.error('[ScanResult] 请求任务发起记录失败:', err) })
  } catch (err) {
    batchLoading.value = false
    console.error('[ScanResult] 请求任务发起记录异常:', err)
  }
}

/** 控制器回包：任务配置（通道 NewWebTaskConfig） */
const handleTaskConfigTcp = (_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void => {
  if (commStr2 !== 'NewWebTaskConfig') return
  try {
    const msg = safeParseMessage(typeof data === 'string' ? data
      : (data instanceof Uint8Array || Array.isArray(data)) ? new TextDecoder('utf-8').decode(new Uint8Array(data)) : '')
    if (!msg?.Data) return
    // 同一通道也会被「新建/编辑任务」页签消费，必须按 TaskIde 严格认领自己的那一份：
    // 只接受 **非空且等于本任务** 的回包。空 TaskIde 是"新建任务"的初始推送（那里面是
    // 新建默认值，不是任何已存在任务的配置），认领会把新建表单的默认值显示到任务详情里。
    const incoming = String(msg.Data.TaskIde || msg.TaskIde || '')
    const mine = String(props.taskData?.TaskIde || '')
    if (!incoming || incoming !== mine) return
    taskConfig.value = msg.Data
  } catch (err) {
    console.error('[ScanResult] 处理任务详情失败:', err)
  }
}

/** 控制器回包：任务日志批次列表（通道 AutoTaskLogList）→ 只留当前任务的行 */
const handleTaskBatchTcp = (_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void => {
  if (commStr2 !== 'AutoTaskLogList') return
  try {
    const msg = safeParseMessage(typeof data === 'string' ? data
      : (data instanceof Uint8Array || Array.isArray(data)) ? new TextDecoder('utf-8').decode(new Uint8Array(data)) : '')
    const items: any[] = Array.isArray(msg?.Data?.Items) ? msg.Data.Items : []
    const taskIde = String(props.taskData?.TaskIde || '')
    taskBatches.value = items
      .filter((b: any) => String(b?.TaskIde || '') === taskIde)
      .sort((a: any, b: any) => String(b?.StartTime || '').localeCompare(String(a?.StartTime || '')))
    if (batchLoadingTimer) { clearTimeout(batchLoadingTimer); batchLoadingTimer = null }
    batchLoading.value = false
    // 批次变少后页码可能越界（例如从第 3 页切到一个只有 1 页的任务）
    if (batchPage.value > batchTotalPages.value) batchPage.value = batchTotalPages.value
  } catch (err) {
    batchLoading.value = false
    console.error('[ScanResult] 处理任务发起记录失败:', err)
  }
}

// ── 复测闭环（2026-12-20）──
// 与「验证漏洞」走同一条下发链路（VerifyVuln + Mode=retest），但控制器只落复测记录、不改漏洞状态；
// 结果从独立通道 RetestVulnResult 回来，这里只提示并刷新历史。
const retestBusy = ref(false)
let retestTimer: any = null
const clearRetestTimer = () => { if (retestTimer) { clearTimeout(retestTimer); retestTimer = null } }
const retestHistory = ref<{ visible: boolean; loading: boolean; vulnName: string; records: any[] }>(
  { visible: false, loading: false, vulnName: '', records: [] })

// 复测结论 → 标签档位与文案（status=busy 是同一漏洞已有复测在途时的即时回执）
const retestTagOf = (r: any): string => (r.Status === 'busy' ? 'unknown' : String(r.Conclusion || 'unknown'))
const retestTextOf = (r: any): string => {
  if (r.Status === 'busy') return t('VulnDetail.Retest.Busy')
  const map: Record<string, string> = { reproduced: 'VulnDetail.Retest.Reproduced', fixed: 'VulnDetail.Retest.Fixed', unknown: 'VulnDetail.Retest.Unknown' }
  return map[String(r.Conclusion)] ? t(map[String(r.Conclusion)]) : String(r.Conclusion || '-')
}

const currentVulnHashForRetest = (): string => {
  const vuln = selectedVulnerability.value
  return String(selectedUrlData.value?.vulnHash || vuln?.vulnHash || '')
}

// handleRetestVuln 点击「复测」：发起一次只观测的复测
const handleRetestVuln = (): void => {
  const vuln = selectedVulnerability.value
  const taskIde = props.taskData?.TaskIde
  const vulnHash = currentVulnHashForRetest()
  if (!vuln || !vulnHash || !taskIde) {
    $alert.warning(t('VulnDetail.Action.Retest'), t('ScanResult.Alert.MissingTaskOrHashVerify'))
    return
  }
  retestBusy.value = true
  clearRetestTimer()
  retestTimer = setTimeout(() => {
    retestTimer = null
    if (!retestBusy.value) return
    retestBusy.value = false
    $alert.warning(t('VulnDetail.Action.Retest'), t('ScanResult.Alert.RetestTimeout'), 6000)
  }, 60000)
  const payload = JSON.stringify({ CommandA: 'VerifyVuln', Data: { TaskIde: taskIde, VulnHash: vulnHash, Mode: 'retest' } })
  window.api?.TcpSend('MainGui', 'VerifyVuln', '', '', payload)
    ?.catch(() => { retestBusy.value = false })
    ?.finally?.(() => {})
}

// handleRetestResult 接收控制器转发的复测记录（RetestVulnResult 通道）
const handleRetestResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'RetestVulnResult' || !data) return
  const body: any = tcpBus.parseData(data)
  const r = body?.Data
  if (!r || !r.RetestKey) return
  if (r.TaskIde && props.taskData?.TaskIde && r.TaskIde !== props.taskData.TaskIde) return
  retestBusy.value = false
  clearRetestTimer()
  const title = t('VulnDetail.Action.Retest')
  const detail = `${r.VulnName || ''} #${r.Seq || ''}`
  if (r.Conclusion === 'reproduced') $alert.success(title, `${detail}：${t('VulnDetail.Retest.Reproduced')}`, 6000)
  else if (r.Conclusion === 'fixed') $alert.success(title, `${detail}：${t('VulnDetail.Retest.Fixed')}`, 6000)
  else if (r.Status === 'busy') $alert.warning(title, `${detail}：${t('VulnDetail.Retest.Busy')}`, 6000)
  else $alert.warning(title, `${detail}：${t('VulnDetail.Retest.Unknown')}${r.ErrorCode ? `（${r.ErrorCode}）` : ''}`, 6000)
  if (retestHistory.value.visible) loadRetestHistory()
}

// handleRetestHistory 打开复测历史并拉取
const loadRetestHistory = (): void => {
  const taskIde = props.taskData?.TaskIde
  const vulnHash = currentVulnHashForRetest()
  if (!taskIde || !vulnHash) return
  retestHistory.value.loading = true
  window.api?.TcpSend('MainGui', 'GetVulnRetestHistory', '', '',
    JSON.stringify({ CommandA: 'GetVulnRetestHistory', Data: { TaskIde: taskIde, VulnHash: vulnHash } }))
    ?.catch(() => { retestHistory.value.loading = false })
}
const handleRetestHistory = (): void => {
  retestHistory.value.visible = true
  retestHistory.value.vulnName = String(selectedVulnerability.value?.vulnName || '')
  retestHistory.value.records = []
  loadRetestHistory()
}
const handleRetestHistoryResult = (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== 'GetVulnRetestHistory' || !data) return
  const body: any = tcpBus.parseData(data)
  const d = body?.Data
  if (!d || !d.Success) return
  if (d.VulnHash && d.VulnHash !== currentVulnHashForRetest()) return
  retestHistory.value.loading = false
  retestHistory.value.records = Array.isArray(d.Records) ? d.Records : []
}

// handleVerifyVuln 点击"验证漏洞"按钮：向控制器发起验证请求
// 控制器会把请求转发给在线扫描节点，重新执行POC判断漏洞是否仍存在。
const handleVerifyVuln = (): void => {
  const vuln = selectedVulnerability.value
  const taskIde = props.taskData?.TaskIde
  // 优先用**当前选中 URL** 的 VulnHash（2026-10-23）：同一漏洞名下多个 URL 是不同行，
  // 用漏洞节点的 hash 会验错实例；旧数据没有 URL 级 hash 时才回退到漏洞节点。
  const vulnHash = String(selectedUrlData.value?.vulnHash || vuln?.vulnHash || '')
  if (!vuln || !vulnHash || !taskIde) {
    $alert.warning(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.MissingTaskOrHashVerify'))
    return
  }
  verifyBusy.value = true
  clearVerifyTimer()
  verifyTimer = setTimeout(() => {
    verifyTimer = null
    if (!verifyBusy.value) return
    verifyBusy.value = false
    $alert.warning(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.VerifyTimeout'), 6000)
  }, 60000)
  try {
    // 数据必须按 {CommandA, Data} 包裹，控制器才会正确解析
    const payload = JSON.stringify({
      CommandA: 'VerifyVuln',
      Data: { TaskIde: taskIde, VulnHash: vulnHash }
    })
    window.api?.TcpSend('MainGui', 'VerifyVuln', '', '', payload)
      .catch((err: any) => {
        console.error('[ScanResult] 请求漏洞验证失败:', err)
        verifyBusy.value = false
        clearVerifyTimer()
        $alert.error(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.VerifyErrorFailed'), 6000)
      })
  } catch (err) {
    console.error('[ScanResult] 请求漏洞验证异常:', err)
    verifyBusy.value = false
    clearVerifyTimer()
    $alert.error(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.VerifyErrorFailed'), 6000)
  }
}

// handleVerifyVulnResult 接收控制器转发的漏洞验证结果（VerifyVulnResult 通道）
// 根据结果更新树形中对应漏洞的状态（命中恢复等级 / 未命中标记已修复），并提示用户。
const handleVerifyVulnResult = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: string, data: any): void => {
  try {
    // 通道守卫：只处理真正的验证结果通道消息（tcpBus 历史回放会重放所有缓存消息，
    // 若把 GetTaskScanResult 等其他消息误当成验证结果，会导致疯狂弹出"未再命中"提示）
    if (commStr2 !== 'VerifyVulnResult') return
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
    if (!msg || !msg.Data) return

    const result = msg.Data
    // 只处理属于当前任务的结果，避免多个结果 Tab 互相干扰
    if (result.TaskIde && props.taskData?.TaskIde && result.TaskIde !== props.taskData.TaskIde) return

    // 确认是本任务真正的验证结果后，才恢复按钮并取消超时保险。
    // （tcpBus 是 fan-out：任何 TCP 帧都会进本回调，提前复位会把超时保护冲掉）
    verifyBusy.value = false
    clearVerifyTimer()

    // 失败/未执行（2026-10-23）：ErrorCode 非空表示这次验证根本没得出结论
    //（POC 已被删除、无在线节点、记录不存在、扫描器异常…）。此时**不能**改漏洞状态，
    // 也不能显示"已修复"——只给用户明确的失败提示。
    if (result.ErrorCode) {
      const errKeyMap: Record<string, string> = {
        poc_missing: 'ScanResult.Alert.VerifyErrorPocMissing',
        poc_unavailable: 'ScanResult.Alert.VerifyErrorPocUnavailable',
        vuln_not_found: 'ScanResult.Alert.VerifyErrorVulnNotFound',
        no_online_node: 'ScanResult.Alert.VerifyErrorNoNode',
        bad_request: 'ScanResult.Alert.VerifyErrorBadRequest',
        verify_failed: 'ScanResult.Alert.VerifyErrorFailed'
      }
      const key = errKeyMap[String(result.ErrorCode)]
      $alert.error(
        t('VulnDetail.Action.VerifyVuln'),
        key ? t(key) : (result.ErrorMessage || t('ScanResult.Alert.VerifyErrorFailed')),
        6000
      )
      return
    }

    // 在树形中定位该漏洞节点并更新状态
    const vulnHash = result.VulnHash
    let updated = false
    scanResults.value.forEach((r: any) => r.vulnerabilities.forEach((v: any) => {
      if (v.vulnHash && v.vulnHash === vulnHash) {
        v.rank = result.Rank
        v.currentRank = result.Rank
        // 同步更新该漏洞下所有 URL 条目的等级
        v.urls.forEach((u: any) => { u.rank = result.Rank; u.currentRank = result.Rank })
        updated = true
      }
    }))

    // 提示用户验证结果（文案必须走语言包，禁止硬编码中文）
    // 弹窗颜色按结论分色（2026-11-07 用户要求）：漏洞仍存在=红色 error（需要处置的坏消息），
    // 已修复=绿色 success（好消息）——两种结论此前都用 success，用户无法一眼区分。
    if (result.Found) {
      $alert.error(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.VerifyHit', {
        name: result.VulnName || '',
        rank: getRankLabel(result.Rank)
      }), 6000)
    } else {
      $alert.success(t('VulnDetail.Action.VerifyVuln'), t('ScanResult.Alert.VerifyFixed', {
        name: result.VulnName || ''
      }), 4000)
    }
    if (!updated) console.warn('[ScanResult] 未在树形中找到对应漏洞节点，VulnHash:', vulnHash)
  } catch (err) {
    console.error('[ScanResult] 处理漏洞验证结果失败:', err)
  }
}

onMounted(() => {
  // 首屏加载态（2026-10-21）：新建结果页签时 App.vue 已发出 GetTaskScanResult 请求，
  // 这里负责立刻给出"正在加载"的可见反馈；若回包早于挂载到达，tcpBus 的订阅回放会
  // 走 handleScanResultTcp → finishResultLoading 结束加载态。
  // 静态占位实例（没有 taskData）由 beginResultLoading 内部跳过，不会出现无主的超时提示。
  beginResultLoading()
  // 实时敏感信息（2026-10-09）：启动接收器（模块级只注册一次）+ 命中到达后重新拉一次结果树
  //（复用既有刷新链路；临时条目由 realtimeSensitiveOf 在建树时合并）
  startRealtimeSensitiveReceiver()
  const unsubRealtime = onRealtimeSensitive(() => {
    const taskIde = props.taskData?.TaskIde
    if (!taskIde) return
    const payload = JSON.stringify({
      CommandA: 'GetTaskScanResult',
      Data: { TaskIde: taskIde, TestData: false, Offset: 0, Limit: SCAN_RESULT_PAGE_SIZE, Lite: true }
    })
    window.api?.TcpSend('MainGui', 'GetTaskScanResult', '', '', payload).catch(() => {})
  })
  onUnmounted(() => {
    if (unsubRealtime) unsubRealtime()
  })
  // 订阅控制器返回的任务扫描结果通道（GetTaskScanResult）
  // tcpBus 自带历史缓存回放：若结果先于本组件挂载到达，也会在订阅时重放，保证数据不丢失
  unsubscribeTcp = tcpBus.on('GetTaskScanResult', handleScanResultTcp)
  // 订阅漏洞验证结果通道（VerifyVulnResult），更新漏洞状态并提示
  // replayHistory=false：验证结果只在用户点击"验证漏洞"后实时到达才有意义，
  // 历史缓存回放会把之前的验证结果重新弹窗提示，造成弹窗刷屏
  unsubscribeVerifyTcp = tcpBus.on('VerifyVulnResult', handleVerifyVulnResult, false)
  // 复测闭环（2026-12-20）：结果与历史都只在用户操作后实时到达，不回放缓存
  unsubscribeRetestTcp = [tcpBus.on('RetestVulnResult', handleRetestResult, false),
    tcpBus.on('GetVulnRetestHistory', handleRetestHistoryResult, false)]
  // 订阅漏洞等级修改历史通道（GetVulnHistories），打开历史弹窗时从数据库拉取时间线
  // replayHistory=false：历史只在用户点击"历史"按钮后实时请求，无需回放旧数据
  unsubscribeHistoryTcp = tcpBus.on('GetVulnHistories', handleVulnHistoriesTcp, false)
  // 订阅 AI 会话终态通道（AiAgentResult）：AI 验证标签回写后自动刷新本任务扫描结果树
  // replayHistory=false：只对实时到达的终态刷新，历史回放会无意义重复请求
  unsubscribeAiResultTcp = tcpBus.on('AiAgentResult', handleAiResultTcp, false)
  // 订阅控制器自动误报标记推送（VulnFalsePositiveUpdated）：收到后刷新本任务扫描结果树
  // replayHistory=false：标记推送只对实时到达的消息处理，历史回放会无意义重复请求
  unsubscribeFpTcp = tcpBus.on('VulnFalsePositiveUpdated', handleVulnFpUpdated, false)
  // 订阅控制器"新增漏洞"轻量事件（ScanVulnAdded，2026-10-15）：命中本任务 + 面板在前台时**只拉增量**，
  // 让正在看扫描结果的用户不用切页签就能看到新漏洞（此前控制器对普通 POC 命中完全不推事件）。
  // replayHistory=false：历史回放会把订阅前的事件当成"刚刚新增"，无意义地多拉一次。
  unsubscribeVulnAddedTcp = tcpBus.on('ScanVulnAdded', handleScanVulnAddedTcp, false)
  // 订阅单条漏洞明细懒加载回包（2026-10-23）。replayHistory=false：只处理选中后实时请求的回包，
  // 历史回放会把之前看过的明细重新回填到当前树（可能已切任务/已刷新）。
  unsubscribeVulnDetailTcp = tcpBus.on('GetVulnDetail', handleVulnDetailTcp, false)

  // 任务详情两路数据（2026-09-24）：
  //   · NewWebTaskConfig —— 该任务的完整配置（与「编辑任务」表单同源）
  //   · AutoTaskLogList  —— 任务发起记录（同批次多端已由控制器归并）
  // 两个都开历史回放：控制器对同一任务可能在本组件挂载前就已推过（例如先开过编辑页签），
  // 回放能让面板立刻有数据，不必等一次额外往返。
  unsubscribeTaskConfigTcp = tcpBus.on('NewWebTaskConfig', handleTaskConfigTcp)
  unsubscribeTaskBatchTcp = tcpBus.on('AutoTaskLogList', handleTaskBatchTcp)
  requestTaskConfig()
  requestTaskBatches()

  // 若本结果 Tab 是通过 TaskList 右键"查看扫描结果测试数据"打开的，
  // 挂载后自动向控制器请求模拟漏洞数据，便于观察界面效果
  if (props.taskData?.testData) {
    setTimeout(() => loadTestData(), 100)
  }

  document.addEventListener('click', handleGlobalClick)
  nextTick(() => {
    if (containerRef.value) {
      const w = containerRef.value.offsetWidth
      leftWidth.value = w > 0 ? Math.floor(w * 0.28) : 300
    }
  })

  // 监听容器尺寸变化
  if (containerRef.value) {
    resizeObserver.value = new ResizeObserver(() => {
      if (containerRef.value && containerRef.value.offsetWidth > 0 && leftWidth.value === 0) {
        leftWidth.value = Math.floor(containerRef.value.offsetWidth * 0.28)
      }
    })
    resizeObserver.value.observe(containerRef.value)
  }
})

onUnmounted(() => {
  clearLoadMoreTimer()
  clearResultLoadingTimers()
  clearVerifyTimer()
  unsubscribeTcp?.()
  unsubscribeVerifyTcp?.()
  clearRetestTimer()
  unsubscribeRetestTcp?.forEach((fn: any) => fn())
  unsubscribeHistoryTcp?.()
  unsubscribeAiResultTcp?.()
  unsubscribeFpTcp?.()
  unsubscribeVulnAddedTcp?.()
  unsubscribeVulnDetailTcp?.()
  for (const t of detailTimeouts.values()) clearTimeout(t)
  detailTimeouts.clear()
  detailInFlight.clear()
  detailCache.clear()
  if (vulnAddedTimer) { clearTimeout(vulnAddedTimer); vulnAddedTimer = null }
  unsubscribeTaskConfigTcp?.()
  unsubscribeTaskBatchTcp?.()
  if (batchLoadingTimer) clearTimeout(batchLoadingTimer)
  document.removeEventListener('click', handleGlobalClick)
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  resizeObserver.value?.disconnect()
})
</script>

<style scoped>
/* 复测历史弹窗（2026-12-20） */
.retest-mask { position: fixed; inset: 0; background: rgba(15, 23, 42, 0.45); display: flex; align-items: center; justify-content: center; z-index: 3000; }
.retest-box { background: #fff; border-radius: 8px; width: 760px; max-width: 92vw; max-height: 80vh; display: flex; flex-direction: column; box-shadow: 0 20px 50px rgba(0,0,0,.25); }
.retest-head { display: flex; align-items: center; gap: 10px; padding: 12px 16px; border-bottom: 1px solid #e2e8f0; font-size: 14px; font-weight: 600; color: #0f172a; }
.retest-sub { font-size: 12px; font-weight: 400; color: #64748b; }
.retest-close { margin-left: auto; border: none; background: none; font-size: 20px; cursor: pointer; color: #64748b; }
.retest-empty { padding: 32px; text-align: center; color: #94a3b8; font-size: 12px; }
.retest-table { width: 100%; border-collapse: collapse; font-size: 12px; overflow: auto; }
.retest-table th, .retest-table td { padding: 6px 10px; border-bottom: 1px solid #f1f5f9; text-align: left; vertical-align: top; }
.retest-table th { background: #f8fafc; color: #475569; font-weight: 600; position: sticky; top: 0; }
.retest-evidence { margin: 0; max-width: 360px; max-height: 72px; overflow: auto; white-space: pre-wrap; word-break: break-all; font-size: 11px; color: #475569; background: #f8fafc; padding: 4px 6px; border-radius: 4px; }
.retest-tag { font-size: 11px; padding: 1px 8px; border-radius: 9px; font-weight: 600; background: #e2e8f0; color: #334155; white-space: nowrap; }
.retest-tag--reproduced { background: #fee2e2; color: #b91c1c; }
.retest-tag--fixed { background: #dcfce7; color: #166534; }
.retest-tag--unknown { background: #fef3c7; color: #92400e; }
.scan-result-container {
  display: flex;
  height: 100%;
  background: #f1f5f9;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'Inter', Roboto, sans-serif;
  overflow: hidden;
}

/* 左侧面板 */
.left-panel {
  height: 100%;
  background: #fff;
  border-right: 1px solid #e2e8f0;
  flex-shrink: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  width: 300px;           /* 默认宽度，防止内联样式为 0 时塌陷 */
  position: relative;     /* 首屏加载遮罩（2026-10-21）的定位基准 */
  min-height: 0;
}

/* 分割条 */
.resize-divider {
  width: 5px;
  height: 100%;
  background: #e2e8f0;
  cursor: col-resize;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: background 0.2s;
  position: relative;
}
.resize-divider:hover {
  background: #6366f1;
}
.resize-divider:active {
  background: #4f46e5;
}
.divider-line {
  width: 2px;
  height: 32px;
  background: #94a3b8;
  border-radius: 1px;
  transition: all 0.2s;
}
.resize-divider:hover .divider-line {
  background: #fff;
  height: 48px;
}

/* 右侧面板 */
.right-panel {
  flex: 1;
  display: flex;
  flex-direction: column;
  background: #fff;
  min-width: 0;
  overflow: hidden;
}

.main-tabs {
  display: flex;
  gap: 2px;
  padding: 10px 14px;
  background: #f8fafc;
  border-bottom: 1px solid #e2e8f0;
  flex-shrink: 0;
}
.main-tab-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 16px;
  border: 1px solid transparent;
  border-radius: 7px;
  background: transparent;
  font-size: 12px;
  font-weight: 600;
  color: #64748b;
  cursor: pointer;
  transition: all 0.2s;
}
.main-tab-btn:hover { background: #f1f5f9; color: #475569; }
.main-tab-btn.active {
  background: #fff;
  color: #6366f1;
  border-color: #c7d2fe;
  box-shadow: 0 1px 3px rgba(99, 102, 241, 0.1);
}

/* 分页「加载更多」按钮（2026-09-19）：漏洞很多时首屏只拉一页，避免一次性传输与渲染卡死 */
.scan-result-loadmore {
  padding: 8px 12px;
  text-align: center;
}
.scan-result-loadmore .loadmore-btn {
  width: 100%;
  padding: 6px 10px;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid var(--border-color, #3a3a3a);
  border-radius: 4px;
  background: var(--btn-bg, #2a2a2a);
  color: var(--text-color, #ddd);
}
.scan-result-loadmore .loadmore-btn:disabled {
  cursor: default;
  opacity: 0.6;
}
/* 加载更多失败/超时（2026-10-21）：按钮转"点击重试"，下方给一行可悬停查看的错误原因 */
.scan-result-loadmore .loadmore-btn.loadmore-btn-error {
  border-color: #f59e0b;
  color: #b45309;
}
.loadmore-error {
  margin-top: 4px;
  font-size: 11px;
  color: #b45309;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.loadmore-error-block { padding: 0 12px 8px; margin-top: 0; }
/* 全部加载完成：替代按钮的终态提示，让用户明确知道左侧树已经完整 */
.scan-result-loadmore-done {
  padding: 8px 12px;
  text-align: center;
  font-size: 11px;
  color: #94a3b8;
}

/* ── 首屏/刷新加载态（2026-10-21）────────────────────────────────────── */
/* 已有结果时刷新：顶部细条，不遮挡树 */
.scan-result-refreshing {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
  padding: 5px 10px;
  font-size: 11px;
  color: #4f46e5;
  background: #eef2ff;
  border-bottom: 1px solid #e0e7ff;
}
.scan-result-refreshing-spinner {
  width: 11px;
  height: 11px;
  flex: 0 0 auto;
  border: 2px solid #c7d2fe;
  border-top-color: #4f46e5;
  border-radius: 50%;
  animation: scan-result-spin 0.9s linear infinite;
}
.scan-result-refreshing-text { font-weight: 600; }
.scan-result-refreshing-elapsed { color: #6366f1; }

/* 没有任何可显示结果时：整块左侧面板盖一层加载/失败/空结果提示 */
.scan-result-loading-overlay {
  position: absolute;
  inset: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 18px;
  /* 2026-10-23：去掉 backdrop-filter blur(1px)。
     94% 不透明的白底上这层模糊几乎不可见，却要每帧对整个遮罩区域做一次背景采样+模糊；
     遮罩里还有旋转/滑动的加载动画，软件渲染（UOS 等无 GPU 加速环境）下开销会被放大。
     改用纯色半透明背景，视觉无可见差异。 */
  background: rgba(255, 255, 255, 0.94);
}
.scan-result-loading-card {
  width: 100%;
  max-width: 240px;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 8px;
}
.scan-result-loading-spinner {
  width: 30px;
  height: 30px;
  margin-bottom: 2px;
  border: 3px solid #e2e8f0;
  border-top-color: #6366f1;
  border-radius: 50%;
  animation: scan-result-spin 0.9s linear infinite;
}
.scan-result-loading-title {
  font-size: 13px;
  font-weight: 700;
  color: #1e293b;
  line-height: 1.45;
}
.scan-result-loading-elapsed {
  font-size: 12px;
  font-weight: 600;
  color: #6366f1;
  font-variant-numeric: tabular-nums;
}
.scan-result-loading-track {
  position: relative;
  width: 170px;
  height: 4px;
  border-radius: 2px;
  background: #eef2f7;
  overflow: hidden;
}
.scan-result-loading-bar {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 45%;
  border-radius: 2px;
  background: linear-gradient(90deg, #a5b4fc, #6366f1);
  animation: scan-result-loading-slide 1.2s ease-in-out infinite;
}
.scan-result-loading-expected {
  font-size: 11px;
  color: #475569;
  line-height: 1.45;
}
.scan-result-loading-hint {
  font-size: 11px;
  color: #94a3b8;
  line-height: 1.5;
}
.scan-result-loading-failed-icon {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  font-weight: 800;
  color: #b45309;
  background: #fef3c7;
  border: 1px solid #fde68a;
}
.scan-result-loading-error {
  max-width: 100%;
  font-size: 11px;
  color: #b45309;
  line-height: 1.5;
  word-break: break-all;
  display: -webkit-box;
  -webkit-line-clamp: 4;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.scan-result-loading-retry {
  margin-top: 2px;
  padding: 5px 16px;
  font-size: 12px;
  color: #fff;
  background: #6366f1;
  border: none;
  border-radius: 5px;
  cursor: pointer;
}
.scan-result-loading-retry:hover { background: #4f46e5; }
.scan-result-loading-empty-icon {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 16px;
  font-weight: 700;
  color: #15803d;
  background: #dcfce7;
  border: 1px solid #bbf7d0;
}
@keyframes scan-result-spin {
  to { transform: rotate(360deg); }
}
@keyframes scan-result-loading-slide {
  0%   { transform: translateX(-110%); }
  100% { transform: translateX(340%); }
}
</style>
