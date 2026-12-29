<!--文件名:ContextMenu.vue-->
<template>
  <!-- ★ 不用 @mouseleave 关菜单（2026-11-01）：指针滑向菜单/子菜单时扫过边缘会把整单带走；
       外部点击关闭由 ScanResult.vue 的 handleGlobalClick（document click）负责 -->
  <div v-if="visible" v-ctx-fit class="context-menu" :style="{ left: x + 'px', top: y + 'px' }">
    <!-- 漏洞批量标记模式 -->
    <template v-if="mode === 'vuln'">
      <!-- 手动刷新（2026-10-24）：树形框右键菜单最顶部，重新向控制器拉取扫描结果并重建树 -->
      <div class="menu-item" @click="$emit('refresh')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
        <span>{{ $t('ScanResult.Menu.Refresh') }}</span>
      </div>
      <div class="menu-divider"></div>
      <div class="menu-item" @click="$emit('ai-analyze')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
        <span>{{ $t('common.aiPentest') }}</span>
      </div>
      <div class="menu-item" @click="$emit('ai-batch-analyze')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z"/></svg>
        <span>{{ $t('ScanResult.Menu.AiBatchAnalyzeAll') }}</span>
      </div>
      <div class="menu-divider"></div>
      <div class="menu-item menu-parent" @mouseenter="showSub = true" @mouseleave="showSub = false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/></svg>
        <span>{{ $t('ScanResult.Menu.BatchMark', { count: vulnCount }) }}</span>
        <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        <div v-if="showSub" class="submenu">
          <div class="menu-item" @click="$emit('change-rank', 4)"><span class="rank-dot critical"></span>{{ $t('common.levelCritical') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 3)"><span class="rank-dot high"></span>{{ $t('common.levelHighFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 2)"><span class="rank-dot medium"></span>{{ $t('common.levelMediumFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 1)"><span class="rank-dot low"></span>{{ $t('common.levelLowFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 5)"><span class="rank-dot info"></span>{{ $t('common.levelInfo') }}</div>
          <div class="menu-divider"></div>
          <div class="menu-item" @click="$emit('change-rank', 'fixed')"><span class="rank-dot fixed"></span>{{ $t('common.statusFixed') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 'false')"><span class="rank-dot false"></span>{{ $t('common.statusFalsePositive') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 'ignore')"><span class="rank-dot ignore"></span>{{ $t('VulnDetail.Action.IgnoreForever') }}</div>
        </div>
      </div>
      <div class="menu-divider"></div>
      <!-- 跳转到 POC 模板列表（2026-09-24）：带出该漏洞的 VulnIde，到「POC模板列表」页直接用 ID 搜索 -->
      <div class="menu-item" @click="$emit('jump-to-poc-template')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/><line x1="11" y1="8" x2="11" y2="14"/><line x1="8" y1="11" x2="14" y2="11"/></svg>
        <span>{{ $t('ScanResult.Menu.JumpToPocTemplate') }}</span>
      </div>
    </template>

    <!-- URL 右键模式（默认） -->
    <template v-else-if="mode !== 'task'">
      <!-- 手动刷新（2026-10-24）：树形框右键菜单最顶部，重新向控制器拉取扫描结果并重建树 -->
      <div class="menu-item" @click="$emit('refresh')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
        <span>{{ $t('ScanResult.Menu.Refresh') }}</span>
      </div>
      <div class="menu-divider"></div>
      <div class="menu-item" @click="$emit('ai-analyze')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
        <span>{{ $t('common.aiPentest') }}</span>
      </div>
      <div class="menu-divider"></div>
      <div class="menu-item menu-parent" @mouseenter="showSub = true" @mouseleave="showSub = false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><line x1="7" y1="7" x2="7.01" y2="7"/></svg>
        <span>{{ $t('ScanResult.Menu.Mark') }}</span>
        <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        <div v-if="showSub" class="submenu">
          <div class="menu-item" @click="$emit('change-rank', 4)"><span class="rank-dot critical"></span>{{ $t('common.levelCritical') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 3)"><span class="rank-dot high"></span>{{ $t('common.levelHighFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 2)"><span class="rank-dot medium"></span>{{ $t('common.levelMediumFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 1)"><span class="rank-dot low"></span>{{ $t('common.levelLowFull') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 5)"><span class="rank-dot info"></span>{{ $t('common.levelInfo') }}</div>
          <div class="menu-divider"></div>
          <div class="menu-item" @click="$emit('change-rank', 'fixed')"><span class="rank-dot fixed"></span>{{ $t('common.statusFixed') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 'false')"><span class="rank-dot false"></span>{{ $t('common.statusFalsePositive') }}</div>
          <div class="menu-item" @click="$emit('change-rank', 'ignore')"><span class="rank-dot ignore"></span>{{ $t('VulnDetail.Action.IgnoreForever') }}</div>
        </div>
      </div>
      <div class="menu-divider"></div>
      <div class="menu-item" @click="$emit('edit-template')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        <span>{{ $t('ScanResult.Menu.EditTemplate') }}</span>
      </div>
      <div class="menu-item" @click="$emit('jump-to-poc-template')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/><line x1="11" y1="8" x2="11" y2="14"/><line x1="8" y1="11" x2="14" y2="11"/></svg>
        <span>{{ $t('ScanResult.Menu.JumpToPocTemplate') }}</span>
      </div>
    </template>

    <!-- 过滤级联（2026-11-12，用户需求）：三种模式共用——等级过滤 + 标签过滤两组多选。
         勾选动作只 emit toggle（**不关菜单**），连续勾选无需重开；外部点击关闭由父组件负责。
         勾选状态由父组件的 activeFilters / activeTagFilters 驱动（与 FilterBar/树过滤同一份状态）。 -->
    <div class="menu-divider"></div>
    <div class="menu-item menu-parent" @mouseenter="showFilterSub = true" @mouseleave="showFilterSub = false">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/>
      </svg>
      <span>{{ $t('ScanResult.Filter.Menu') }}</span>
      <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
      <div v-if="showFilterSub" class="submenu filter-submenu">
        <!-- 等级过滤（与「批量标记」同款配色点；勾选 = 显示该等级） -->
        <div class="menu-item menu-parent" @mouseenter="showRankSub = true" @mouseleave="showRankSub = false">
          <span>{{ $t('ScanResult.Filter.Rank') }}</span>
          <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
          <div v-if="showRankSub" class="submenu">
            <div v-for="r in rankFilterItems" :key="r.key" class="menu-item" @click.stop="$emit('toggle-rank-filter', r.key)">
              <span class="filter-check" :class="{ on: (activeFilters || []).includes(r.key) }">✓</span>
              <span class="rank-dot" :class="r.dot"></span>
              <span>{{ $t(r.key2) }}</span>
            </div>
          </div>
        </div>
        <!-- 标签过滤（与树上的来源胶囊/AI验证标签同一套文案；勾选 = 显示带该标签的条目） -->
        <div class="menu-item menu-parent" @mouseenter="showTagSub = true" @mouseleave="showTagSub = false">
          <span>{{ $t('ScanResult.Filter.Tag') }}</span>
          <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
          <div v-if="showTagSub" class="submenu">
            <div v-for="tg in tagFilterItems" :key="tg.key" class="menu-item" @click.stop="$emit('toggle-tag-filter', tg.key)">
              <span class="filter-check" :class="{ on: (activeTagFilters || []).includes(tg.key) }">✓</span>
              <span>{{ $t(tg.key2) }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 导出报告子菜单：2026-09-24 新增，三种模式**共用**（写在模式模板之外，只此一份）。
         点选任一格式即向父组件抛出 export-report 事件（携带格式），由 ScanResult.vue 统一走
         「请求控制器生成 → （PDF 由主进程 Chromium 打印）→ 保存」流程，
         见 components/js/utils/scanReportExport.ts。 -->
    <div v-if="mode !== 'task'" class="menu-divider"></div>
    <div class="menu-item menu-parent" @mouseenter="showExportSub = true" @mouseleave="showExportSub = false">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>
      </svg>
      <span>{{ $t('ScanResult.Export.Menu') }}</span>
      <svg class="arrow" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
      <div v-if="showExportSub" class="submenu export-submenu">
        <div
            v-for="f in exportFormats"
            :key="f.format"
            class="menu-item"
            @click="$emit('export-report', f.format)"
        >{{ $t(f.key) }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'

const { t } = useI18n()
const props = defineProps<{
  visible: boolean;
  x: number;
  y: number;
  mode?: string;      // 'vuln' | 'task'（任务级：只有导出报告+过滤） | 默认(url)
  vulnCount?: number;  // 批量标记时的URL数量
  // 过滤级联（2026-11-12）：勾选状态由父组件持有（与 FilterBar/树过滤/上一条下一条导航同一份）
  activeFilters?: string[];
  activeTagFilters?: string[];
}>()

defineEmits(['close', 'change-rank', 'edit-template', 'jump-to-poc-template', 'ai-analyze', 'ai-batch-analyze', 'export-report', 'refresh',
  'toggle-rank-filter', 'toggle-tag-filter'])

const showSub = ref(false)
const showExportSub = ref(false)
const showFilterSub = ref(false)
const showRankSub = ref(false)
const showTagSub = ref(false)

// 等级过滤条目（顺序按用户口径：严重→高危→中危→低危→信息→已修复→误报→已忽略；
// key = activeFilters 的 FilterBar value，label 复用「标记为」子菜单同款词条）
const rankFilterItems = [
  { key: 'critical', key2: 'common.levelCritical', dot: 'critical' },
  { key: 'high', key2: 'common.levelHighFull', dot: 'high' },
  { key: 'medium', key2: 'common.levelMediumFull', dot: 'medium' },
  { key: 'low', key2: 'common.levelLowFull', dot: 'low' },
  { key: 'info', key2: 'common.levelInfo', dot: 'info' },
  { key: 'fixed', key2: 'common.statusFixed', dot: 'fixed' },
  { key: 'false', key2: 'common.statusFalsePositive', dot: 'false' },
  { key: 'ignore', key2: 'VulnDetail.Action.IgnoreForever', dot: 'ignore' },
] as const

// 标签过滤条目（key = scanTreeFilter TAG_FILTER_KEYS；label 复用树上来源胶囊同款词条）
const tagFilterItems = [
  { key: 'ai-pentest', key2: 'WebScanResult.SrcTagAiPentest' },
  { key: 'ai-confirmed', key2: 'ScanResult.Filter.TagAiConfirmed' },
  { key: 'ai-false', key2: 'ScanResult.Filter.TagAiFalse' },
  { key: 'cvelib', key2: 'ScanResult.Tag.CveLibMatch' },
  { key: 'web', key2: 'ScanResult.Tag.WebScan' },
  { key: 'host', key2: 'ScanResult.Tag.HostScan' },
  { key: 'sca', key2: 'WebScanResult.SrcTagSca' },
  { key: 'ai-audit', key2: 'WebScanResult.SrcTagAiAudit' },
] as const

// 模板用的响应式别名（父组件可能整体替换数组，必须走 computed 保持跟随）
const activeFilters = computed(() => props.activeFilters || [])
const activeTagFilters = computed(() => props.activeTagFilters || [])

// 导出格式清单：加格式只改这里 + 语言包（键英文与 FormatDocx 等一一对应）
const exportFormats = [
  { format: 'html', key: 'ScanResult.Export.FormatHtml' },
  { format: 'md', key: 'ScanResult.Export.FormatMd' },
  { format: 'docx', key: 'ScanResult.Export.FormatDocx' },
  { format: 'pdf', key: 'ScanResult.Export.FormatPdf' },
] as const
</script>

<style scoped>
.context-menu {
  position: fixed;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  box-shadow: 0 8px 30px rgba(0,0,0,0.12);
  padding: 4px;
  min-width: 170px;
  z-index: 10000;
}
.menu-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  font-size: 12px;
  color: #334155;
  cursor: pointer;
  border-radius: 5px;
  transition: background 0.1s;
  position: relative;
}
.menu-item:hover { background: #f1f5f9; }
.menu-parent { justify-content: space-between; }
.arrow { margin-left: auto; color: #94a3b8; }
.menu-divider { height: 1px; background: #f1f5f9; margin: 3px 0; }
.submenu {
  position: absolute;
  /* 行内二级浮层：左缘与宿主行搭接 2px（不留悬空缝隙）——否则指针从行滑向浮层
     横穿缝隙的瞬间会触发行的 @mouseleave 把子菜单收掉（与 .tss-codec-sub 同一手法） */
  left: calc(100% - 2px);
  top: 0;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  box-shadow: 0 8px 30px rgba(0,0,0,0.12);
  padding: 4px;
  min-width: 130px;
}
.export-submenu { min-width: 176px; }
/* 过滤级联：三级浮层（过滤 → 等级/标签 → 勾选项）；嵌套 submenu 复用同一套定位 */
.filter-submenu { min-width: 140px; }
.filter-check {
  width: 14px; height: 14px; line-height: 14px; text-align: center; flex-shrink: 0;
  border: 1px solid #cbd5e1; border-radius: 3px; font-size: 10px; color: transparent;
  background: #fff;
}
.filter-check.on { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.rank-dot { width: 10px; height: 10px; border-radius: 50%; flex-shrink: 0; }
.rank-dot.critical { background: #c0392b; }
.rank-dot.high { background: #ef5176; }
.rank-dot.medium { background: #f39c12; }
.rank-dot.low { background: #27ae60; }
.rank-dot.info { background: #0dcaf0; }
.rank-dot.fixed { background: #10b981; }
.rank-dot.false { background: #3b82f6; }
.rank-dot.ignore { background: #94a3b8; }
</style>
