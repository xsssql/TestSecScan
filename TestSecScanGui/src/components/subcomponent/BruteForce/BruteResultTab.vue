<!--
  文件名: BruteForce/BruteResultTab.vue
  功能: 爆破列表 ③ 结果 —— 进度条 + **虚表**（百万~千万行）+ 选中行的请求/响应报文

  为什么是虚表：结果可能上百万甚至上千万行，DOM 撑不住。这里只渲染可视窗口的几十行：
    · 行是固定高度的 grid 行，外层滚动容器里放一个"撑高占位"，行按当前 scrollTop 平移渲染；
    · 总高超过浏览器元素高度上限（约 3350 万 px）时**按比例压缩滚动条**（pxPerRow 变小），
      拖到哪儿就从哪儿开始画——千万行也不会出现"拖不动"或空白。

  报文从哪来：
    · 请求包：由模板 + 该行的载荷值**当场重建**（不存储，千万行也不会因此爆内存）；
    · 响应包：点击该行时才做「基线 + 补丁」还原（差异压缩见 utils/bruteForce/bruteDiff.ts）。
-->
<template>
  <div class="bfr-root">
    <!-- ══════════ 进度条 + 统计 + 工具条 ══════════ -->
    <div class="bfr-top">
      <div class="bfr-top-row">
        <div class="bfr-progress">
          <div class="bfr-progress-fill" :class="{ done: !running && progress.done > 0 }" :style="{ width: percent + '%' }"></div>
          <div class="bfr-progress-text">
            {{ roundDone.toLocaleString() }} / {{ progress.total.toLocaleString() }}（{{ percent.toFixed(1) }}%）{{ paused ? ' · ' + $t('Brute.Status.Paused') : '' }}{{ progress.cycleRound ? ' · ' + $t('Brute.Result.CycleRound') : '' }}
          </div>
        </div>
        <span class="bfr-stat ok">{{ $t('Brute.Result.Success') }}<b>{{ progress.success.toLocaleString() }}</b></span>
        <span class="bfr-stat err">{{ $t('Brute.Result.Failed') }}<b>{{ progress.failed.toLocaleString() }}</b></span>
        <span class="bfr-stat">{{ $t('Brute.Result.Retried') }}<b>{{ progress.retried.toLocaleString() }}</b></span>
        <span class="bfr-stat hit">{{ $t('Brute.Result.Hits') }}<b>{{ progress.hits.toLocaleString() }}</b></span>
        <!-- 3.517 多步任务胶囊：链式任务在进度区一眼可见；悬停说明串行执行导致速度较慢的原因 -->
        <span v-if="(stepTotal || 0) > 0" class="bfr-chain-pill" :title="$t('Brute.Result.SlowTip')">
          <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="vertical-align:-1px;">
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
          </svg>
          {{ $t('Brute.Result.ChainPill', { n: stepTotal }) }}
        </span>
      </div>

      <div class="bfr-toolbar">
        <!-- 2026-10-31（用户需求）：按钮统一 TipBubble 悬停气泡，开关统一 HintIcon ⓘ -->
        <TipBubble :content="$t('Brute.Packet.Tip.Stop')">
          <button class="bfr-btn" :disabled="!running" @click="onStop">{{ $t('Brute.Payload.Action.Stop') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Result.PauseTip')">
          <button class="bfr-btn" :disabled="!running" @click="onPauseToggle">
            {{ paused ? $t('Brute.Action.Resume') : $t('Brute.Action.Pause') }}
          </button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Result.Tip.Clear')">
          <button class="bfr-btn danger" :disabled="running || rowCount === 0" @click="onClear">{{ $t('Brute.Result.Clear') }}</button>
        </TipBubble>
        <label class="bf-switch">
          <input type="checkbox" v-model="onlyHits" @change="applyViewAsync" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('Brute.Result.OnlyHits') }}</span>
        </label>
        <HintIcon :text="$t('Brute.Result.OnlyHitsTip')" />
        <label class="bf-switch">
          <input type="checkbox" v-model="onlyErrors" @change="applyViewAsync" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('Brute.Result.OnlyErrors') }}</span>
        </label>
        <HintIcon :text="$t('Brute.Result.OnlyErrorsTip')" />
        <label class="bf-switch">
          <input type="checkbox" v-model="follow" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('Brute.Result.Follow') }}</span>
        </label>
        <HintIcon :text="$t('Brute.Result.Tip.Follow')" />
        <span class="bfr-stat">{{ $t('Brute.Result.Filter') }}</span>
        <HintIcon :text="$t('Brute.Result.Tip.Filter')" />
        <input class="bfr-filter" v-model="filterText" :placeholder="$t('Brute.Ph.Filter')" @keydown.enter="applyViewAsync" @blur="applyViewAsync" />
        <span class="bfr-stat">{{ $t('Brute.Result.Shown') }}<b>{{ viewTotal.toLocaleString() }}</b></span>
        <TipBubble :content="$t('Brute.Result.Tip.ExportCsv')">
          <button class="bfr-btn" :disabled="viewTotal === 0 || running" @click="onExportCsv">{{ $t('Brute.Result.ExportCsv') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Result.ExportJsonlTip')">
          <button class="bfr-btn" :disabled="viewTotal === 0 || running || exporting" @click="onExportJsonl">{{ $t('Brute.Result.ExportJsonl') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Result.ImportTip')">
          <button class="bfr-btn" :disabled="running || exporting" @click="onImport">{{ $t('Brute.Result.Import') }}</button>
        </TipBubble>
        <TipBubble :content="$t('Brute.Result.Tip.Stats')">
          <button class="bfr-btn" :disabled="viewTotal === 0" @click="onToggleStats">{{ stats ? $t('Brute.Result.StatsHide') : $t('Brute.Result.Stats') }}</button>
        </TipBubble>
        <label class="bf-switch">
          <input type="checkbox" v-model="dedupeExport" />
          <span class="bf-switch-track"></span>
          <span class="bf-switch-label">{{ $t('Brute.Result.Dedupe') }}</span>
        </label>
        <HintIcon :text="$t('Brute.Result.DedupeTip')" />
        <span class="bfr-stat warn" v-if="dropped > 0">{{ $t('Brute.Result.Dropped', { n: dropped.toLocaleString() }) }}</span>
        <span class="bfr-stat" v-if="memMb > 0">{{ $t('Brute.Result.Mem', { n: memMb }) }}</span>
      </div>
    </div>

    <!-- ══════════ 统计面板（按需展开；点状态码/形状即可筛选） ══════════ -->
    <div class="bfr-stats" v-if="stats || statsBusy">
      <div v-if="statsBusy" class="bfr-stats-busy">{{ $t('Brute.Result.StatsBusy') }}</div>
      <template v-else-if="stats">
        <div class="bfr-stats-row">
          <span class="bfr-stats-title">{{ $t('Brute.Result.StatsStatus') }}</span>
          <button v-for="b in stats.status" :key="'s' + b.key" class="bfr-chip"
                  :class="{ 'chip-active': statusFilter !== null && String(statusFilter) === b.key }"
                  @click="pickStatus(b.key)">
            {{ b.key === 'ERR' ? $t('Brute.Result.Error') : b.key }}<b>{{ b.count.toLocaleString() }}</b>
          </button>
        </div>
        <div class="bfr-stats-row">
          <span class="bfr-stats-title">{{ $t('Brute.Result.StatsLength') }}</span>
          <button v-for="b in stats.length" :key="'l' + b.key" class="bfr-chip"
                  :class="{ 'chip-active': lengthFilter !== null && String(lengthFilter) === b.key }"
                  @click="pickLength(b.key)">
            {{ b.key }}<b>{{ b.count.toLocaleString() }}</b>
          </button>
        </div>
        <div class="bfr-stats-row">
          <TipBubble :content="$t('Brute.Result.StatsShapeTip')">
            <span class="bfr-stats-title">{{ $t('Brute.Result.StatsShape') }}</span>
          </TipBubble>
          <button v-for="(b, bi) in stats.shape" :key="'p' + b.key" class="bfr-chip"
                  :class="{ 'chip-active': shapeFilter === b.key }"
                  :title="shapeTitle(bi)"
                  @click="pickShape(b.key)">
            #{{ bi + 1 }}<b>{{ b.count.toLocaleString() }}</b>
          </button>
          <span class="bfr-stats-note">{{ $t('Brute.Result.StatsShapeKinds', { n: stats.shapeKinds.toLocaleString() }) }}</span>
        </div>
        <div class="bfr-stats-row">
          <span class="bfr-stats-title">{{ $t('Brute.Result.StatsTime') }}</span>
          <span class="bfr-stats-note">
            {{ $t('Brute.Result.StatsTimeVal', { avg: stats.time.avg, min: stats.time.min, max: stats.time.max }) }}
            · {{ $t('Brute.Result.StatsHits', { n: stats.hitRows.toLocaleString() }) }}
          </span>
          <button class="bfr-btn" v-if="hasExtraFilter" @click="clearExtraFilters">{{ $t('Brute.Result.StatsClearFilter') }}</button>
        </div>
      </template>
    </div>

    <!-- ══════════ 虚表 ══════════ -->
    <div class="bfr-table-wrap">
      <div class="bfr-head" :style="{ gridTemplateColumns: gridCols }">
        <div class="sortable" @click="changeSort('index')">#{{ sortArrow('index') }}</div>
        <div class="sortable" :title="$t('Brute.Result.ThPayload')" @click="changeSort('payload')">{{ $t('Brute.Result.ThPayload') }}{{ sortArrow('payload') }}</div>
        <div :title="$t('Brute.Result.ThUrlTip')">{{ $t('Brute.Result.ThUrl') }}</div>
        <div class="num sortable" @click="changeSort('status')">{{ $t('Brute.Result.ThStatus') }}{{ sortArrow('status') }}</div>
        <!-- 3.507 相似度：该行渲染后请求 与 不带任何载荷的原始请求 的相似度（%） -->
        <div class="num sortable" :title="$t('Brute.Result.ThSimilarityTip')" @click="changeSort('similarity')">{{ $t('Brute.Result.ThSimilarity') }}{{ sortArrow('similarity') }}</div>
        <div class="num sortable" @click="changeSort('length')">{{ $t('Brute.Result.ThLength') }}{{ sortArrow('length') }}</div>
        <div class="num sortable" @click="changeSort('time')">{{ $t('Brute.Result.ThTime') }}{{ sortArrow('time') }}</div>
        <div class="num sortable" @click="changeSort('retries')">{{ $t('Brute.Result.ThRetry') }}{{ sortArrow('retries') }}</div>
        <!-- DNSLog 命中列（3.534）：dnslog 载荷源的行由节点 oracle 校验（v 前缀通道）标记 -->
        <div :title="$t('Brute.Result.ThDnslogTip')">{{ $t('Brute.Result.ThDnslog') }}</div>
        <!-- 3.503：每个匹配字符一列（列头=关键字文本），命中显示勾选框 -->
        <div v-for="(kw, ki) in keywordList" :key="'kwh' + ki" class="bfr-kwcol sortable" :title="kw" @click="changeSort('kw' + ki)">{{ kw }}{{ sortArrow('kw' + ki) }}</div>
      </div>

      <div class="bfr-vscroll" ref="scrollRef" @scroll="onScroll">
        <div class="bfr-vspacer" :style="{ height: spacerHeight + 'px' }"></div>
        <div class="bfr-vrows" :style="{ transform: `translateY(${renderTop}px)` }">
          <div
              v-for="idx in visibleIndices"
              :key="idx"
              class="bfr-vrow"
              :class="{ active: selectedRow === idx, odd: idx % 2 === 1 }"
              :style="{ height: ROW_H + 'px', gridTemplateColumns: gridCols }"
              @click="selectRow(idx)"
          >
            <div class="num">{{ idx + 1 }}</div>
            <div class="payload" :title="payloadText(idx)">{{ payloadText(idx) }}</div>
            <!-- 3.515 URL 列：多步行 = 判定步实际请求的 URL（含提取变量已替换），单步 = 模板重建；
                 多步行加步数徽章（悬停提示链式串行执行、速度较慢的原因） -->
            <div class="bfr-url" :title="rowUrlText(idx)">
              <span v-if="stepCountOf(idx) > 1" class="bfr-step-tag" :title="$t('Brute.Result.SlowTip')">{{ stepCountOf(idx) }}步</span>
              <span class="bfr-url-text">{{ rowUrlText(idx) }}</span>
            </div>
            <div class="num" :class="statusClass(idx)">{{ statusText(idx) }}</div>
            <div class="num" :class="{ dim: similarityOf(idx) < 0 }">{{ similarityText(idx) }}</div>
            <div class="num">{{ store ? store.lengthOf(idx).toLocaleString() : 0 }}</div>
            <div class="num">{{ store ? store.timeOf(idx) : 0 }}</div>
            <div class="num">{{ store ? store.retriesOf(idx) : 0 }}</div>
            <!-- DNSLog 命中列 + 逐关键字命中列（3.503/3.534）：只读标记，统一用开关皮肤展示
                 （.sm 紧凑 + .is-readonly：确保"看得到但点不动"，与工具条上可交互的开关区分） -->
            <div class="bfr-kwcell">
              <label class="bf-switch sm is-readonly">
                <input type="checkbox" disabled :checked="store ? !!(store.flagsOf(idx) & FLAG_DNSLOG) : false" />
                <span class="bf-switch-track"></span>
              </label>
            </div>
            <div v-for="(kw, ki) in keywordList" :key="'kwc' + ki" class="bfr-kwcell">
              <label class="bf-switch sm is-readonly">
                <input type="checkbox" disabled :checked="store ? store.hasHitAt(idx, ki) : false" />
                <span class="bf-switch-track"></span>
              </label>
            </div>
          </div>
        </div>
        <div v-if="viewTotal === 0" class="bfr-empty">
          {{ running ? $t('Brute.Result.Running') : exporting ? $t('Brute.Result.Exporting') : $t('Brute.Result.NoResult') }}
        </div>
      </div>

      <div class="bfr-vfoot">
        <span>{{ $t('Brute.Result.Rows', { n: rowCount.toLocaleString() }) }}</span>
        <span v-if="viewTotal > 0">{{ $t('Brute.Result.AtRow', { n: (firstVisible + 1).toLocaleString() }) }}</span>
        <span v-if="scaled">{{ $t('Brute.Result.Scaled') }}</span>
      </div>
    </div>

    <!-- 表格 ↔ 报文区 的上下分割条（拖动调高度，3.508） -->
    <div class="bfr-divider-h" title="" @mousedown.prevent="startVDrag"></div>

    <!-- ══════════ 请求 / 响应报文（3.507 换 BrutePacketView；3.526 文本视图=CodeMirror 只读，与①/重放同款） ══════════ -->
    <div class="bfr-packets" :style="{ height: packetsHeight + 'px' }">
      <BrutePacketView
          class="bfr-packet-view"
          :request="requestText"
          :response="responseText"
          :request-marks="requestMarks"
          :response-marks="responseMarks"
      >
        <template #request-badge>
          <span v-if="selectedRow >= 0" class="bfr-stat" style="font-weight:400">#{{ selectedRow + 1 }}</span>
          <span v-if="selectedRow >= 0 && store && store.retriesOf(selectedRow)" class="bfr-stat err" style="font-weight:400">
            {{ $t('Brute.Result.RetriedN', { n: store ? store.retriesOf(selectedRow) : 0 }) }}
          </span>
          <span v-if="selectedRow >= 0 && store && (store.flagsOf(selectedRow) & FLAG_REDIRECT)" class="bfr-stat" style="font-weight:400">
            {{ $t('Brute.Result.RedirectedTag') }}
          </span>
        </template>
        <!-- 3.520 多步 Pack 切换：从徽标区移到「渲染」按钮右边（after-request-modes 插槽） -->
        <template #after-request-modes>
          <span v-if="stepCount > 0" class="bfr-stepnav" :title="$t('Brute.Result.StepViewTip', { n: stepCount })">
            <button class="bfr-btn bfr-stepnav-btn" :disabled="viewStep <= -1" :title="$t('Brute.Result.StepPrev')" @click="viewStep--">◀</button>
            <span class="bfr-stepnav-pos">
              {{ viewStep < 0 ? $t('Brute.Result.StepVerdict') : $t('Brute.Result.PackPos', { n: viewStep + 1 }) }}
            </span>
            <button class="bfr-btn bfr-stepnav-btn" :disabled="viewStep >= stepCount - 1" :title="$t('Brute.Result.StepNext')" @click="viewStep++">▶</button>
          </span>
        </template>
        <!-- 3.525 响应侧同样能翻包：看响应内容/Hex/渲染时不用再切回请求内容切换 -->
        <template #after-response-modes>
          <span v-if="stepCount > 0" class="bfr-stepnav" :title="$t('Brute.Result.StepViewTip', { n: stepCount })">
            <button class="bfr-btn bfr-stepnav-btn" :disabled="viewStep <= -1" :title="$t('Brute.Result.StepPrev')" @click="viewStep--">◀</button>
            <span class="bfr-stepnav-pos">
              {{ viewStep < 0 ? $t('Brute.Result.StepVerdict') : $t('Brute.Result.PackPos', { n: viewStep + 1 }) }}
            </span>
            <button class="bfr-btn bfr-stepnav-btn" :disabled="viewStep >= stepCount - 1" :title="$t('Brute.Result.StepNext')" @click="viewStep++">▶</button>
          </span>
        </template>
        <template #response-badge>
          <span v-if="selectedRow >= 0 && store && (store.flagsOf(selectedRow) & FLAG_STEP_ABORT)" class="bfr-stat warn" style="font-weight:600">
            {{ $t('Brute.Result.StepAbortTag') }}
          </span>
          <span v-if="selectedRow >= 0" class="bfr-stat" style="font-weight:400">{{ responseHead }}</span>
          <span v-if="selectedRow >= 0 && store && (store.flagsOf(selectedRow) & FLAG_TRUNCATED)" class="bfr-stat warn" style="font-weight:400">
            {{ $t('Brute.Result.TruncatedTag') }}
          </span>
          <!-- 链式结果的每步摘要（3.506）：3.525 改为可点击的状态徽章——状态码按 2xx/3xx/4xx/5xx
               着色、当前查看步高亮，点击直接跳到该步（与 Pack 切换互补）；判定步完整报文在下方 -->
          <button
              v-for="(st, k) in rowSteps" :key="k"
              class="bfr-step-chip" :class="[statusTone(st.status), { active: viewStep === k, aborted: st.err === 'step-abort', err: !!st.err && st.err !== 'step-abort' }]"
              :title="$t('Brute.Result.StepChipTip', { n: k + 1, s: st.status, l: st.length, t: st.timeMs })"
              @click="viewStep = k"
          >
            <b class="bfr-step-chip-n">S{{ k + 1 }}</b>
            <span class="bfr-step-chip-v">{{ st.status || '—' }}</span>
            <span class="bfr-step-chip-meta">{{ st.length }}B · {{ st.timeMs }}ms</span>
          </button>
        </template>
      </BrutePacketView>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import type { BruteProgress } from '@/components/js/utils/bruteForce/bruteTypes.ts'
import { ROW_FLAG_REDIRECT, ROW_FLAG_TRUNCATED, ROW_FLAG_ERROR, ROW_FLAG_STEP_ABORT, ROW_FLAG_DNSLOG, type BruteResultStore, type StepStatLite } from '@/components/js/utils/bruteForce/bruteStore.ts'
import { splitKeywordLines, toCrlf } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import { similarityToBase, payloadlessTemplate } from '@/components/js/utils/bruteForce/bruteChain.ts'
import { splitByMatches, splitByKeywordItems } from '@/components/js/utils/bruteForce/bruteEngine.ts'
import type { BruteKeywordItem } from '@/components/js/utils/bruteForce/bruteTypes.ts'
import {
  payloadTextOf, requestTextOf, responseTextOf, isErrorRow,
  csvChunks, jsonlChunks, exportFileName, importJsonl, computeStats, dedupeByShape, shapeKeyOf,
  rowUrlOf, judgeStepIdxOf,
  CSV_MAX_ROWS, JSONL_MAX_ROWS, IMPORT_MAX_ROWS, type AttackCtx, type BruteStats,
} from '@/components/js/utils/bruteForce/bruteRowView.ts'
import { writeFileDirect, appendFileDirect } from '@/components/js/fileOperations'
import { $alert } from '@/components/js/utils/alert'
import BrutePacketView from '@/components/subcomponent/BruteForce/BrutePacketView.vue'
// 2026-10-31（用户需求）：全功能气泡提示 —— HintIcon=开关旁 ⓘ，TipBubble=按钮/统计标题悬停气泡
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  /** 是否暂停中（按钮文案与状态显示用） */
  paused: boolean
  store: BruteResultStore | null
  /** 结果版本号：每收到一批结果 +1，用来触发虚表重绘 */
  storeVersion: number
  progress: BruteProgress
  keywords: string
  /** 每关键字逐行选项（3.519）：有值时高亮按各行 useRegex/caseInsensitive 走；缺省回退 keywordUseRegex */
  keywordItems?: BruteKeywordItem[]
  keywordUseRegex: boolean
  running: boolean
  ctx: AttackCtx | null
  /** 步骤链步数（3.517：>0 = 本次是多步链式任务，进度条旁显示胶囊）；单包 = 0 */
  stepTotal?: number
}>()

const { t } = useI18n()

const emit = defineEmits<{
  (e: 'clear'): void
  (e: 'stop'): void
  (e: 'pause-toggle'): void
  /** 导入结果：把重建好的存储 + 上下文交给父组件（父组件负责换掉 store） */
  (e: 'imported', payload: { store: BruteResultStore; ctx: AttackCtx; rows: number; skipped: number; keywords: string }): void
}>()

// 模板里直接写 emit('x') 会被 i18n 护栏误判为裸 t('...') 调用，统一用包装函数转发
function onStop() { emit('stop') }
function onPauseToggle() { emit('pause-toggle') }
function onClear() { emit('clear') }

const FLAG_REDIRECT = ROW_FLAG_REDIRECT
const FLAG_TRUNCATED = ROW_FLAG_TRUNCATED
const FLAG_ERROR = ROW_FLAG_ERROR
const FLAG_STEP_ABORT = ROW_FLAG_STEP_ABORT
const FLAG_DNSLOG = ROW_FLAG_DNSLOG

/** 选中行的链式步骤摘要（单包行为空数组，不渲染摘要条） */
const rowSteps = computed<StepStatLite[]>(() => {
  const st = props.store
  if (!st || selectedRow.value < 0) return []
  return st.stepsOf(selectedRow.value)
})

/** 当前查看的步骤（3.515）：-1 = 结果语义（判定步报文）；0..N-1 = 该行的第 N 步实际报文 */
const viewStep = ref(-1)
const stepCount = computed(() => rowSteps.value.length)

/** URL 列文本（多步行 = 判定步实际请求 URL；单步 = 模板重建） */
function rowUrlText(i: number): string {
  return props.store ? rowUrlOf(props.store, props.ctx, i) : ''
}
/** 该行步骤数（列表徽章用；单包行 0） */
function stepCountOf(i: number): number {
  return props.store ? props.store.stepsOf(i).length : 0
}

// ───────────────────────── 虚表参数 ─────────────────────────

const ROW_H = 22
/** 浏览器元素高度上限约 3350 万 px，留出余量后超过它就压缩滚动条比例 */
const MAX_SCROLL_PX = 8_000_000
const OVERSCAN = 12

const scrollRef = ref<HTMLElement | null>(null)
const scrollTop = ref(0)
const viewportH = ref(400)
const firstVisible = ref(0)

const onlyHits = ref(false)
const onlyErrors = ref(false)
const follow = ref(true)
const filterText = ref('')
const selectedRow = ref(-1)

/**
 * **视图索引**：过滤 + 排序后的行序（null = 无需变换，直接用 0..length-1）。
 * 虚表按它取值渲染，"导出"也按它取行 —— 所以导出顺序与界面所见一致（含排序）。
 */
const viewIdx = ref<Int32Array | null>(null)

/** 排序键（none = 原始顺序=接收顺序）/ 方向（3.503 起命中列改为逐关键字勾选框，不再可排序） */
const sortKey = ref<string>('none')
const sortDir = ref<'asc' | 'desc'>('asc')
/** 正在重排（百万行排序约 1 秒，给个可见提示，避免看起来卡住） */
const sorting = ref(false)

// ── 统计面板：状态码 / 长度 / 响应形状 三维筛选（点胶囊即生效） ──
const stats = ref<BruteStats | null>(null)
const statsBusy = ref(false)
const statusFilter = ref<number | null>(null)     // -1 = ERR
const lengthFilter = ref<number | null>(null)
const shapeFilter = ref<string | null>(null)
/** 导出时"每种响应形状只导一行" */
const dedupeExport = ref(false)

const hasExtraFilter = computed(() =>
  statusFilter.value !== null || lengthFilter.value !== null || shapeFilter.value !== null)

const rowCount = computed(() => {
  void props.storeVersion
  return props.store ? props.store.length : 0
})
const viewTotal = computed(() => (viewIdx.value ? viewIdx.value.length : rowCount.value))
const dropped = computed(() => {
  void props.storeVersion
  return props.store ? props.store.droppedRows : 0
})
const memMb = computed(() => {
  void props.storeVersion
  if (!props.store || props.store.length < 50000) return 0
  return Math.round(props.store.estimateBytes() / 1048576)
})

const scaled = computed(() => rowCount.value * ROW_H > MAX_SCROLL_PX)
const spacerHeight = computed(() => Math.min(rowCount.value * ROW_H, MAX_SCROLL_PX))
const renderTop = computed(() => (scaled.value ? scrollTop.value : firstVisible.value * ROW_H))

const visibleIndices = computed<number[]>(() => {
  void props.storeVersion
  const total = viewTotal.value
  if (total === 0) return []
  const start = Math.min(firstVisible.value, Math.max(0, total - 1))
  const count = Math.min(total - start, Math.ceil(viewportH.value / ROW_H) + OVERSCAN)
  const idx = viewIdx.value
  const out: number[] = new Array(count)
  for (let i = 0; i < count; i++) out[i] = idx ? idx[start + i] : start + i
  return out
})

function onScroll() {
  const el = scrollRef.value
  if (!el) return
  scrollTop.value = el.scrollTop
  const pxPerRow = rowCount.value > 0 ? spacerHeight.value / rowCount.value : ROW_H
  const first = Math.max(0, Math.floor(el.scrollTop / Math.max(1, pxPerRow)))
  if (first !== firstVisible.value) firstVisible.value = first
  // 3.515：用户手动上翻 → 自动暂停"跟随最新"（不再被新结果拽到底部）；
  // 滚回底部 → 爆破进行中自动恢复跟随。勾选框仍是手动开关，程序化跟随滚动本身也落在底部，不会误关。
  const atBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 2
  if (!atBottom && follow.value) follow.value = false
  else if (atBottom && !follow.value && props.running) follow.value = true
}

function measure() {
  const el = scrollRef.value
  if (el) viewportH.value = el.clientHeight || 400
}

let resizeObserver: any = null
onMounted(() => {
  measure()
  if (typeof ResizeObserver !== 'undefined' && scrollRef.value) {
    resizeObserver = new ResizeObserver(() => measure())
    resizeObserver.observe(scrollRef.value)
  }
})
onUnmounted(() => { try { resizeObserver?.disconnect() } catch { /* 忽略 */ } })

// ───────────────────────── 过滤 ─────────────────────────

/** 重建过滤索引（勾选项立即生效；文本过滤在回车/失焦时生效，避免逐字扫描千万行） */
function rebuildView() {
  const st = props.store
  const kw = filterText.value.trim().toLowerCase()
  const needFilter = onlyHits.value || onlyErrors.value || !!kw || hasExtraFilter.value
  const needSort = sortKey.value !== 'none'
  if (!st || (!needFilter && !needSort)) {
    viewIdx.value = null
    return
  }
  const n = st.length
  const out: number[] = []
  for (let i = 0; i < n; i++) {
    if (onlyHits.value && !st.hasHit(i)) continue
    if (onlyErrors.value && !(st.flagsOf(i) & FLAG_ERROR)) continue
    // 统计面板点出来的三维筛选（状态码 / 长度 / 响应形状）
    if (statusFilter.value !== null) {
      const wantErr = statusFilter.value === -1
      if (wantErr !== isErrorRow(st, i)) continue
      if (!wantErr && st.statusOf(i) !== statusFilter.value) continue
    }
    if (lengthFilter.value !== null && st.lengthOf(i) !== lengthFilter.value) continue
    if (shapeFilter.value !== null && shapeKeyOf(st, i) !== shapeFilter.value) continue
    if (kw) {
      const hay = `${i + 1} ${st.statusOf(i)} ${st.retriesOf(i)} ${st.errorOf(i)}`.toLowerCase()
      let matched = hay.includes(kw)
      if (!matched) {
        // 载荷文本与命中关键字也要能搜（代价高些，但只在过滤时走）
        const vals = props.ctx ? payloadText(i) : ''
        matched = vals.toLowerCase().includes(kw)
      }
      if (!matched) continue
    }
    out.push(i)
  }

  if (needSort) {
    const dir = sortDir.value === 'asc' ? 1 : -1
    const key = sortKey.value
    const kwMatch = /^kw(\d+)$/.exec(key)
    if (key === 'payload') {
      // 载荷是字符串键：先物化再比较（changeSort 已限视图行数 ≤ HEAVY_SORT_LIMIT）
      const keys = new Map<number, string>()
      for (const i of out) keys.set(i, props.ctx ? payloadText(i) : '')
      out.sort((a, b) => (keys.get(a) || '').localeCompare(keys.get(b) || '') * dir || a - b)
    } else if (key === 'similarity') {
      // 相似度：排序前批量计算（similarityOf 自带缓存，可见行已算过的直接命中）
      const keys = new Map<number, number>()
      for (const i of out) keys.set(i, similarityOf(i))
      out.sort((a, b) => ((keys.get(a) ?? 0) - (keys.get(b) ?? 0)) * dir || a - b)
    } else {
      const valueOf = (i: number): number => {
        switch (key) {
          case 'status': return isErrorRow(st, i) ? -1 : st.statusOf(i)   // 失败行恒排在最前（升序时）
          case 'length': return st.lengthOf(i)
          case 'time': return st.timeOf(i)
          case 'retries': return st.retriesOf(i)
          default:
            if (kwMatch) return st.hasHitAt(i, Number(kwMatch[1])) ? 1 : 0  // 关键字列：命中 1 / 未命中 0
            return i                                                        // 'index' / 兜底：按序号
        }
      }
      out.sort((a, b) => {
        const va = valueOf(a)
        const vb = valueOf(b)
        if (va === vb) return (a - b) * (key === 'index' ? dir : 1)         // 同值保持接收顺序（index 除外）
        return (va - vb) * dir
      })
    }
  }
  viewIdx.value = Int32Array.from(out)
}

/** 点列头：同列升/降序切换，换列则默认升序 */
function changeSort(key: string) {
  // 载荷/相似度列的排序键要逐行重建文本，视图行数过大时先筛选（否则几秒~几十秒的卡顿）
  if ((key === 'payload' || key === 'similarity') && viewTotal.value > HEAVY_SORT_LIMIT) {
    $alert.warning(t('common.tip'), t('Brute.Result.SortLimit', { n: viewTotal.value.toLocaleString() }))
    return
  }
  if (sortKey.value === key) {
    // 同列三态：升 → 降 → 取消（回到接收顺序）
    if (sortDir.value === 'asc') sortDir.value = 'desc'
    else { sortKey.value = 'none'; sortDir.value = 'asc' }
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
  applyViewAsync()
}

/** 表头的排序指示（▲/▼，未排序列为空） */
function sortArrow(key: string): string {
  if (sortKey.value !== key) return ''
  return sortDir.value === 'asc' ? ' ▲' : ' ▼'
}

/** 重排大结果时先让界面画出"排序中"，再同步排序（百万行约 1 秒） */
function applyViewAsync() {
  sorting.value = true
  setTimeout(() => {
    rebuildView()
    firstVisible.value = 0
    scrollTop.value = 0
    if (scrollRef.value) scrollRef.value.scrollTop = 0
    sorting.value = false
  }, 0)
}

watch(() => [props.storeVersion, props.running], () => {
  // 结果在增长时保持"跟随最新"：滚到最后 & 过滤索引按需重建
  if (viewIdx.value) rebuildView()
  if (follow.value && props.running) {
    nextTick(() => {
      const el = scrollRef.value
      if (!el) return
      el.scrollTop = el.scrollHeight
      onScroll()
    })
  }
})

// ───────────────────────── 行内容 ─────────────────────────

function payloadText(i: number): string {
  return props.store ? payloadTextOf(props.store, props.ctx, i) : ''
}

function statusText(i: number): string {
  const st = props.store
  if (!st) return ''
  return isErrorRow(st, i) ? 'ERR' : String(st.statusOf(i))
}

function statusClass(i: number): string {
  const st = props.store
  if (!st) return ''
  if (isErrorRow(st, i)) return 'err'
  return 'status-' + String(st.statusOf(i)).charAt(0)
}

// ───────────────────────── 匹配字符勾选列（3.503） ─────────────────────────

/** 匹配字符列表（列头与勾选列；splitKeywordLines 与节点命中下标同口径：滤空行/注释行） */
const keywordList = computed(() => splitKeywordLines(props.keywords))

/** 虚表列宽：前 8 列固定（3.515 起含 URL 列，3.534 起含 DNSLog 列），其后每个匹配字符一列（88px） */
const gridCols = computed(() =>
  '66px minmax(140px, 1fr) minmax(150px, 1.2fr) 74px 74px 92px 92px 64px 74px' + keywordList.value.map(() => ' 88px').join(''))

function selectRow(i: number) {
  if (selectedRow.value !== i) viewStep.value = -1
  selectedRow.value = i
  // 3.526：点击行 = 用户要停下来看这行的请求/响应 → 立即停止"跟随最新"，
  // 爆破进行中不再把列表拽到底部（此前只在手动上翻时才关，点行后仍被新结果拽走 —— 用户反馈）；
  // 勾选框同步显示为关，用户仍可手动勾回。
  if (follow.value) follow.value = false
}

// ───────────────────────── 报文渲染 ─────────────────────────

/** 每步摘要徽章的色调（3.525）：状态码分档着色 —— 2xx 绿 / 3xx 蓝 / 4xx 橙 / 5xx 红 / 其它灰 */
function statusTone(status: number): string {
  if (!status) return 'tone-idle'
  if (status < 300) return 'tone-ok'
  if (status < 400) return 'tone-redir'
  if (status < 500) return 'tone-warn'
  return 'tone-err'
}

/**
 * 关键字命中区段（全文字符偏移，含头不含尾）：交给 BrutePacketView 用 cm.markText 打高亮。
 * 3.526 起报文文本视图 = CodeMirror（useHttpEditor），不再手写 v-html 着色 ——
 * 语法高亮/行号由 CodeMirror 的 http mode 负责，这里只算"命中在哪儿"。
 * 分段逻辑复用引擎里的 splitByMatches，避免与节点命中口径走歪；3.519 起有逐行选项时走 splitByKeywordItems。
 */
function collectMarks(text: string): { start: number; end: number }[] {
  const src = String(text || '')
  if (!src) return []
  const kws = splitKeywordLines(props.keywords)
  if (kws.length === 0) return []
  const segs = props.keywordItems?.length
    ? splitByKeywordItems(src, props.keywordItems)
    : splitByMatches(src, kws, props.keywordUseRegex)
  const out: { start: number; end: number }[] = []
  let pos = 0
  for (const seg of segs) {
    if (seg.hit) out.push({ start: pos, end: pos + seg.text.length })
    pos += seg.text.length
  }
  return out
}

/**
 * 请求包（3.515 起按查看步骤取）：判定步视图（viewStep=-1）= 判定步实际请求（节点随行回传，
 * 含提取变量已替换的真实值；取不到时回退主模板重建）；指定步骤视图 = 该步的实际请求。
 */
const requestText = computed(() => {
  const st = props.store
  if (!st || selectedRow.value < 0) return ''
  if (viewStep.value >= 0) {
    const s = st.stepsOf(selectedRow.value)[viewStep.value]
    if (s?.req) return s.req
    return ''
  }
  const j = judgeStepIdxOf(st, selectedRow.value)
  if (j >= 0) {
    const s = st.stepsOf(selectedRow.value)[j]
    if (s?.req) return s.req
  }
  return requestTextOf(st, props.ctx, selectedRow.value)
})

/** 请求关键字命中区段（CodeMirror markText 用；无关键字 = 空数组） */
const requestMarks = computed(() => collectMarks(requestText.value))

/** 响应包（3.515 起按查看步骤取）：判定步视图走「基线+补丁」还原；指定步骤 = 该步实际响应 */
const responseText = computed(() => {
  void props.storeVersion
  const st = props.store
  if (!st || selectedRow.value < 0) return ''
  if (viewStep.value >= 0) {
    const s = st.stepsOf(selectedRow.value)[viewStep.value]
    return (s && s.resp) || s?.err || ''
  }
  const text = st.renderResponse(selectedRow.value)
  if (!text) return st.errorOf(selectedRow.value) || ''
  return text
})

/** 响应关键字命中区段（CodeMirror markText 用；无关键字 = 空数组） */
const responseMarks = computed(() => collectMarks(responseText.value))

// ───────────────────────── 相似度列（3.507） ─────────────────────────

/** 载荷/相似度列排序的视图行数上限（键要逐行重建文本，超过提示先筛选） */
const HEAVY_SORT_LIMIT = 200_000

/** 每行相似度缓存：行内容 append-only 不变，缓存随攻击上下文（新攻击/导入）失效 */
const simCache = new Map<number, number>()
watch(() => props.ctx, () => simCache.clear())

/**
 * 相似度基准（3.507 用户口径）：模板抹空所有 §变量§ 后的"不带任何 payload 的请求"。
 * 导入结果（每行自带请求、没有模板）与链式 perRow 上下文无法定义基准 → null（列显示 '-'）。
 */
const basePacket = computed<string | null>(() => {
  const ctx = props.ctx
  if (!ctx || ctx.perRow || (ctx.requests && ctx.requests.length)) return null
  return toCrlf(payloadlessTemplate(ctx.template))
})

/** 该行相似度（0-100；无法计算 = -1），可见行渲染与排序共用（缓存命中即 O(1)） */
function similarityOf(i: number): number {
  const base = basePacket.value
  const st = props.store
  if (base === null || !st) return -1
  let v = simCache.get(i)
  if (v === undefined) {
    v = similarityToBase(base, requestTextOf(st, props.ctx, i))
    simCache.set(i, v)
  }
  return v
}

function similarityText(i: number): string {
  const v = similarityOf(i)
  return v < 0 ? '-' : v + '%'
}

const responseHead = computed(() => {
  const st = props.store
  if (!st || selectedRow.value < 0) return ''
  const err = st.errorOf(selectedRow.value)
  return err || String(st.statusOf(selectedRow.value))
})

/**
 * 循环压测的"本轮已完成数"（2026-11-02）：cycle 持续施压模式下 done 是累计总数，
 * 进度条跑完一轮（载荷组合数）后从头显示，避免"10 万/1 万 = 1000%"这类越界。
 */
const roundDone = computed(() => {
  if (!props.progress.cycleRound || props.progress.total <= 0) return props.progress.done
  return props.progress.done % props.progress.total
})
const percent = computed(() => (props.progress.total > 0 ? Math.min(100, (roundDone.value / props.progress.total) * 100) : 0))

// ───────────────────────── 表格 ↔ 报文区 的上下分割条（3.508） ─────────────────────────

/** 报文区高度（px）：初始取容器 40%，拖动后存 localStorage 下次沿用 */
const packetsHeight = ref<number>((() => {
  try { const v = Number(localStorage.getItem('brute.packetsH')); if (v >= 120) return v } catch { /* 忽略 */ }
  return 260
})())

function startVDrag(event: MouseEvent): void {
  const startY = event.clientY
  const startH = packetsHeight.value
  const maxH = Math.max(160, window.innerHeight - 300)

  function onMove(e: MouseEvent): void {
    // 向上拖（dy<0）= 报文区变高
    const h = Math.max(120, Math.min(maxH, startH - (e.clientY - startY)))
    packetsHeight.value = h
    try { localStorage.setItem('brute.packetsH', String(h)) } catch { /* 忽略 */ }
  }
  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }
  document.body.style.cursor = 'ns-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ───────────────────────── 导出 ─────────────────────────

/** 当前**筛选后**的行下标（导出与界面看到的完全一致；未筛选时返回 null 表示"全部"） */
function exportRows(): number[] | null {
  const st = props.store
  if (!st) return null
  const base = viewIdx.value ? Array.from(viewIdx.value) : null
  // 「每种响应形状只导一行」：在**当前视图**基础上再做形状去重（顺序保持视图顺序）
  if (dedupeExport.value) return dedupeByShape(st, base)
  return base
}

/** 落盘：选路径 → 写 UTF-8 字节（复用编码解码那套文件 API） */
/** 导出中（按钮置灰 + 文件名提示；百万行导出要几秒，不能让用户重复点） */
const exporting = ref(false)
/** 导出进度文本（百万行要几秒，给个百分比） */
const exportText = ref('')

/**
 * 流式落盘：先写第一块（覆盖），其余块**追加**。
 * 为什么不用"拼成一个大字符串再写"：百万行 CSV ≈ 上亿字符，一次性构造会让渲染进程峰值内存翻倍；
 * 分块追加的峰值只有一块（默认 5 万行）的大小。
 */
async function saveChunks(
  defaultName: string,
  chunks: Generator<{ text: string; rows: number }>,
  titleKey: string,
): Promise<{ rows: number; path: string } | null> {
  const api: any = (window as any).api
  if (!api?.selectSaveFile) {
    $alert.warning(t('common.tip'), t('Brute.Result.ExportNoApi'))
    return null
  }
  let picked: any
  try {
    picked = await api.selectSaveFile(defaultName)
  } catch (e: any) {
    $alert.error(t('common.tip'), t('Brute.Result.ExportFailed', { msg: e?.message || String(e) }))
    return null
  }
  if (!picked || picked.canceled || !picked.filePath) return null

  const path: string = picked.filePath
  exporting.value = true
  try {
    const enc = new TextEncoder()
    let rows = 0
    let first = true
    const expected: number = (exportRows() ? exportRows()!.length : (props.store ? props.store.length : 0))
    for (const chunk of chunks) {
      const bytes = enc.encode(chunk.text)
      if (first) {
        await writeFileDirect(path, bytes)   // 第一块覆盖（同时清掉旧文件）
        first = false
      } else {
        await appendFileDirect(path, bytes)
      }
      rows += chunk.rows
      exportText.value = expected > 0
        ? t('Brute.Result.ExportingPct', { pct: Math.min(100, Math.round((rows / expected) * 100)) })
        : ''
    }
    return { rows, path }
  } catch (e: any) {
    $alert.error(t('common.tip'), t('Brute.Result.ExportFailed', { msg: e?.message || String(e) }))
    return null
  } finally {
    exporting.value = false
    exportText.value = ''
  }
}

/**
 * 导入结果：读取「导出报文 JSONL」文件并重建结果行（经同一套差异编码压缩后再入列式存储）。
 * 导入后仍可筛选、排序、再导出；请求文本按行取文件里的原文（没有模板可重建）。
 */
async function onImport() {
  const api: any = (window as any).api
  if (!api?.selectFile || !api?.readFile) {
    $alert.warning(t('common.tip'), t('Brute.Result.ExportNoApi'))
    return
  }
  let path = ''
  try {
    path = await api.selectFile()
  } catch (e: any) {
    $alert.error(t('common.tip'), t('Brute.Result.ImportFailed', { msg: e?.message || String(e) }))
    return
  }
  if (!path) return
  try {
    const text: string = await api.readFile(path)
    if (typeof text !== 'string' || !text.trim()) {
      $alert.warning(t('common.tip'), t('Brute.Result.ImportEmpty'))
      return
    }
    const st = new BruteResultStore({ varCount: 1, maxRows: IMPORT_MAX_ROWS })
    // 变量数按文件里最长的载荷数组推断；载荷值按"每个变量一列"重排（cols），
    // 于是 payloadTextOf 仍能用 下标 → payloads[列][行] 还原出原值
    const { result, requests, keywords, cols } = importJsonl(text, st)
    if (result.rows === 0) {
      $alert.warning(t('common.tip'), t('Brute.Result.ImportEmpty'))
      return
    }
    const varCount = Math.max(1, result.varCount)
    emit('imported', {
      store: st,
      ctx: {
        varNames: Array.from({ length: varCount }, (_, i) => 'v' + (i + 1)),
        payloads: cols,
        rawPayloads: cols,
        template: '',
        urlEncode: false,
        requests,
        perRow: true,   // 导入结果：载荷按行号取列（没有"变量→载荷表"可查）
      },
      rows: result.rows,
      skipped: result.skipped,
      keywords,
    })
    $alert.success(t('Brute.Result.Import'), t('Brute.Result.ImportOk', {
      rows: result.rows.toLocaleString(),
      skipped: result.skipped.toLocaleString(),
    }))
  } catch (e: any) {
    $alert.error(t('common.tip'), t('Brute.Result.ImportFailed', { msg: e?.message || String(e) }))
  }
}

/** 展开/收起统计；展开时先画"统计中"再同步算（百万行约 1 秒） */
function onToggleStats() {
  if (stats.value) { stats.value = null; return }
  const st = props.store
  if (!st) return
  statsBusy.value = true
  setTimeout(() => {
    try {
      stats.value = computeStats(st, viewIdx.value, 12)
    } finally {
      statsBusy.value = false
    }
  }, 0)
}

function pickStatus(key: string) {
  const v = key === 'ERR' ? -1 : Number(key)
  statusFilter.value = statusFilter.value === v ? null : v
  applyViewAsync()
}

function pickLength(key: string) {
  const v = Number(key)
  lengthFilter.value = lengthFilter.value === v ? null : v
  applyViewAsync()
}

function pickShape(key: string) {
  shapeFilter.value = shapeFilter.value === key ? null : key
  applyViewAsync()
}

function clearExtraFilters() {
  statusFilter.value = null
  lengthFilter.value = null
  shapeFilter.value = null
  applyViewAsync()
}

/** 形状胶囊的悬浮提示：给出该形状的行数与前 3 行的序号（便于对照） */
function shapeTitle(index: number): string {
  const b = stats.value?.shape[index]
  if (!b) return ''
  return t('Brute.Result.StatsShapeTipOne', { n: b.count.toLocaleString() })
}

async function onExportCsv() {
  const st = props.store
  if (!st || exporting.value) return
  const rowsSel = exportRows()
  const total = rowsSel ? rowsSel.length : st.length
  if (total === 0) return
  const r = await saveChunks(
    exportFileName('brute_result', 'csv'),
    csvChunks(st, props.ctx, props.keywords, rowsSel),
    'Brute.Result.ExportCsv',
  )
  if (!r) return
  $alert.success(t('Brute.Result.ExportCsv'), t('Brute.Result.ExportOk', { path: r.path }))
  if (total > CSV_MAX_ROWS) $alert.info(t('common.tip'), t('Brute.Result.ExportTruncated', { n: CSV_MAX_ROWS.toLocaleString() }))
}

async function onExportJsonl() {
  const st = props.store
  if (!st || exporting.value) return
  const rowsSel = exportRows()
  const total = rowsSel ? rowsSel.length : st.length
  if (total === 0) return
  const r = await saveChunks(
    exportFileName('brute_packets', 'jsonl'),
    jsonlChunks(st, props.ctx, props.keywords, rowsSel),
    'Brute.Result.ExportJsonl',
  )
  if (!r) return
  $alert.success(t('Brute.Result.ExportJsonl'), t('Brute.Result.ExportOk', { path: r.path }))
  if (total > JSONL_MAX_ROWS) {
    $alert.info(t('common.tip'), t('Brute.Result.ExportTruncatedTip', { n: JSONL_MAX_ROWS.toLocaleString() }))
  }
}
</script>

<style src="@/components/css/BruteForce/BruteResultTab.css" scoped></style>
<style src="@/components/css/BruteForce/BruteSwitch.css" scoped></style>
