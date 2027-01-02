<!--
  LiveTab.vue —— 实时捕获页签（TCP 数据监控器核心；2026-09-27 四端分页：GUI / 扫描节点 /
  AiAgent / 控制器 四个独立表格，同一帧缓冲按 scope 过滤）
    · 数据源 tss.tcp.monitor（宿主 SDK 1.2.0）：GUI↔控制器全部收发帧，App 层统一订阅，
      本组件从 frameStore 消费；
    · 过滤：来源 scope（send→GUI，recv 按 source 0/1/2/3 分流）+ 关键字 chips + 方向 + 节点；
    · 环形缓冲（App 层 5000 帧），开始/停止捕获/清空；捕获是显式开关——默认停止
      （2026-09-28），点「开始捕获」才订阅宿主帧流、点「停止捕获」立即退订；
    · 工具条单行化（2026-09-28 UI 重布局）：关键字输入框 + 「搜索」按钮 + 清空 + All、
      方向/节点下拉、捕获控制全部排在同一行（flex nowrap），长文字提示改走气球（TipBubble）；
    · 虚拟滚动列表（固定行高，只渲染可视区）+ 表格/详情高度可拖拽 + 行详情（格式化 JSON /
      原始 body + 复制）+ 指令发送命中行高亮（acm-row-hit）。
-->
<template>
  <section class="acm-card acm-live">
    <!-- 过滤工具条（2026-09-28 UI 重布局）：关键字 / 方向 / 节点过滤 / 捕获控制 全在一行，
         长文字提示一律走气球（TipBubble），不再有常驻说明占版面。 -->
    <div class="acm-toolbar">
      <div class="acm-kw-block">
        <div class="acm-label-row">
          <span class="acm-label">{{ t.kwLabel }}</span>
          <TipBubble :content="t.kwAllTip" />
        </div>
        <div class="acm-kw-row">
          <input class="acm-input acm-kw-input" v-model.trim="kwInput" :placeholder="t.kwPh" @keyup.enter="addKeyword" />
          <button class="acm-btn acm-btn-primary" @click="addKeyword">{{ t.kwAdd }}</button>
          <button class="acm-btn" :disabled="!keywords.length" @click="keywords = []">{{ t.kwClear }}</button>
          <button class="acm-btn acm-chip" :class="{ 'acm-chip-on': allMode }" @click="setAllMode">{{ t.kwAll }}</button>
        </div>
      </div>

      <!-- 过滤块（2026-09-28 二版）：分成"方向/节点"两组，各自独立可隐藏 ——
           窄窗口下先隐藏节点组、再隐藏整个过滤块（见 App.vue 的 @container acmtb 段）。 -->
      <div class="acm-filter-block">
        <span class="acm-label acm-filter-dir">{{ t.dirAll }}</span>
        <select class="acm-input acm-filter-dir" v-model="dirFilter">
          <option value="all">{{ t.dirAll }}</option>
          <option value="send">{{ t.dirSend }}</option>
          <option value="recv">{{ t.dirRecv }}</option>
        </select>
        <span class="acm-label acm-filter-node">{{ t.nodeLabel }}</span>
        <TipBubble class="acm-filter-node" :content="t.nodeAllTip" />
        <select class="acm-input acm-filter-node" v-model="nodeFilter">
          <option value="">{{ t.nodeAll }}</option>
          <option v-for="n in seenNodes" :key="n" :value="n">{{ n }}</option>
        </select>
      </div>

      <div class="acm-actions-block">
        <button class="acm-btn acm-btn-primary" :disabled="store.starting" @click="togglePause">
          {{ store.starting ? t.starting : (store.paused ? t.resume : t.pause) }}
        </button>
        <button class="acm-btn" @click="clearFrames">{{ t.clear }}</button>
        <span class="acm-stat">{{ fmt(t.framesN, { n: String(store.frames.length), m: String(MAX) }) }}</span>
        <span v-if="store.dropped > 0" class="acm-stat acm-stat-warn">{{ fmt(t.droppedN, { n: String(store.dropped) }) }}</span>
        <!-- 默认停止捕获（2026-09-28）：原先在按钮旁常驻一大段说明文字，占版面且只在停止时才有意义
             —— 2026-09-28 UI 重布局改为气球提示（悬停 ⓘ 看为什么要先点「开始捕获」）。 -->
        <TipBubble v-if="store.paused && !store.starting" :content="t.captureOffTip" />
      </div>
    </div>

    <!-- 已加关键字 chips：单独一行，避免把工具条挤成多行 -->
    <div class="acm-chips" v-if="keywords.length">
      <span v-for="(k, i) in keywords" :key="k + '-' + i" class="acm-chip acm-chip-on">
        {{ k }}
        <button class="acm-chip-x" @click="keywords.splice(i, 1)">×</button>
      </span>
    </div>

    <!-- 帧列表（虚拟滚动）+ 详情；中间分隔条可拖拽调整两者高度（2026-09-27） -->
    <div class="acm-live-body">
      <div class="acm-table-wrap" ref="viewport" @scroll="onScroll">
        <table class="acm-table">
          <thead>
            <tr>
              <th style="width:44px">{{ t.colDir }}</th>
              <th style="width:150px">{{ t.colCmd2 }}</th>
              <th style="width:110px">{{ t.colCmd1 }}</th>
              <th style="width:190px">{{ t.colCmd34 }}</th>
              <th style="width:70px">{{ t.colSize }}</th>
              <th style="width:96px">{{ t.colTime }}</th>
              <th>{{ t.detailTitle }}</th>
            </tr>
          </thead>
          <tbody v-if="filtered.length">
            <tr :style="{ height: (visStart * ROW_H) + 'px' }"><td colspan="7" class="acm-spacer-row"></td></tr>
            <tr v-for="idx in renderIndexes" :key="rowSeq(rowAt(idx))"
                :class="{ 'acm-row-sel': rowAt(idx) && selectedSeq === rowAt(idx)!.seq, 'acm-row-hit': rowAt(idx)!.hit }" @click="selectRow(rowAt(idx))">
              <td><span class="acm-dir" :class="rowAt(idx)!.dir">{{ rowAt(idx)!.dir === 'send' ? '↑' : '↓' }}</span></td>
              <td class="acm-mono acm-strong">{{ rowAt(idx)!.cmd2 || '—' }}</td>
              <td class="acm-mono">{{ rowAt(idx)!.cmd1 }}</td>
              <td class="acm-mono acm-dim" :title="[rowAt(idx)!.cmd3, rowAt(idx)!.cmd4].filter(Boolean).join(' / ')">
                {{ [rowAt(idx)!.cmd3, rowAt(idx)!.cmd4].filter(Boolean).join(' / ') || '—' }}
              </td>
              <td>{{ humanSize(rowAt(idx)!.size) }}</td>
              <td class="acm-mono acm-dim">{{ hhmmss(rowAt(idx)!.ts) }}</td>
              <td class="acm-ellipsis acm-dim">{{ rowSummary(rowAt(idx)!) }}</td>
            </tr>
            <tr :style="{ height: Math.max(0, (filtered.length - visEnd) * ROW_H) + 'px' }"><td colspan="7" class="acm-spacer-row"></td></tr>
          </tbody>
        </table>
        <div v-if="!filtered.length" class="acm-empty">{{ store.paused ? t.pausedEmpty : t.noFrames }}</div>
      </div>

      <!-- 高度拖拽分隔条（选中行出现详情时显示；高度持久化 localStorage） -->
      <div v-if="selected" class="acm-resizer" title="" @mousedown.prevent="startResize"></div>

      <!-- 详情面板 -->
      <div class="acm-detail" v-if="selected" :style="{ height: detailH + 'px' }">
        <div class="acm-detail-head">
          <span class="acm-label">{{ t.detailTitle }}</span>
          <span class="acm-mono acm-dim">{{ selected.dir.toUpperCase() }} · {{ selected.cmd1 }} / {{ selected.cmd2 }}<template v-if="selected.cmd3"> / {{ selected.cmd3 }}</template><template v-if="selected.cmd4"> / {{ selected.cmd4 }}</template></span>
          <span class="acm-spacer"></span>
          <button class="acm-btn acm-btn-sm" :class="{ 'acm-btn-primary': detailMode === 'json' }" @click="detailMode = 'json'">{{ t.detailJson }}</button>
          <button class="acm-btn acm-btn-sm" :class="{ 'acm-btn-primary': detailMode === 'raw' }" @click="detailMode = 'raw'">{{ t.detailRaw }}</button>
          <button class="acm-btn acm-btn-sm" @click="copyDetail">{{ copied ? t.copied : t.copy }}</button>
        </div>
        <pre class="acm-json" v-if="detailMode === 'json' && selected.json !== undefined" v-html="highlightJson"></pre>
        <pre class="acm-json" v-else-if="detailMode === 'json'" >{{ t.emptyJson }}</pre>
        <pre class="acm-json" v-else>{{ selected.body ?? t.binaryFrame }}{{ selected.truncated ? t.truncated : '' }}</pre>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { TcpMonFrame } from '../tss'
import { fmt, hhmmss, humanSize, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const t = i18n.value
const ROW_H = 26

/** 捕获帧 = 宿主监控帧 + 插件侧序号 seq（环形缓冲内的稳定 key，详情面板按 seq 回查）；
 *  hit = 指令发送页发出后命中标记（App 层按五段参数匹配后打上，行高亮显示） */
export type Frame = TcpMonFrame & { seq: number; hit?: boolean }

/** 页签来源（2026-09-27 四端分页）：gui/scan/aiagent/ctl 四个独立表格 */
export type Scope = 'gui' | 'scan' | 'aiagent' | 'ctl'

const props = defineProps<{
  store: { frames: Frame[]; paused: boolean; starting: boolean; dropped: number; togglePause(): void; clear(): void; pendingHighlight: unknown }
  scope: Scope
}>()
const store = props.store

const MAX = 5000

// ── 过滤 ──
const kwInput = ref('')
const keywords = ref<string[]>([])
const allMode = computed(() => keywords.value.length === 1 && keywords.value[0].toUpperCase() === 'ALL')
const dirFilter = ref<'all' | 'send' | 'recv'>('all')
const nodeFilter = ref('')
const seenNodes = ref<string[]>([])

function matchScope(f: Frame): boolean {
  // 四端页签划分：send = 本 GUI 发出（source 空）→ GUI 页；recv 按 source 分流
  // （0=GUI 1=控制器 2=扫描节点 3=AiAgent，控制器转发时保留原始发送方）；
  // source 空/未知的 recv 帧归「控制器」页（链路对端就是控制器）。
  if (props.scope === 'gui') return f.dir === 'send' || f.source === '0'
  if (f.dir !== 'recv') return false
  if (props.scope === 'scan') return f.source === '2'
  if (props.scope === 'aiagent') return f.source === '3'
  return f.source !== '2' && f.source !== '3' && f.source !== '0'
}

function addKeyword(): void {
  const v = kwInput.value.trim()
  if (!v) return
  if (v.toUpperCase() === 'ALL') { setAllMode(); kwInput.value = ''; return }
  if (!keywords.value.includes(v)) keywords.value.push(v)
  kwInput.value = ''
}

function setAllMode(): void {
  keywords.value = ['All'] // All=捕获全部；等价清空其它关键字
}

function matchKeywords(f: TcpMonFrame): boolean {
  if (allMode.value || keywords.value.length === 0) return true
  const hay = (f.cmd1 + '\n' + f.cmd2 + '\n' + f.cmd3 + '\n' + f.cmd4 + '\n' + f.source + '\n' + (f.body || '')).toLowerCase()
  return keywords.value.some((k) => k.toUpperCase() === 'ALL' || hay.includes(k.toLowerCase()))
}

const filtered = computed<Frame[]>(() => {
  // 最新在前：逆序过滤（帧缓冲大时避免每帧重建大数组——computed 缓存按依赖更新）
  const out: TcpMonFrame[] = []
  const arr = store.frames
  for (let i = arr.length - 1; i >= 0; i--) {
    const f = arr[i]
    if (!matchScope(f)) continue
    if (dirFilter.value !== 'all' && f.dir !== dirFilter.value) continue
    if (nodeFilter.value && f.cmd4 !== nodeFilter.value && f.cmd3 !== nodeFilter.value) continue
    if (!matchKeywords(f)) continue
    out.push(f)
  }
  return out
})

// 节点下拉：从过滤前的缓冲收集 cmd3/cmd4（去重，上限 50）
function refreshNodes(): void {
  const set = new Set<string>(seenNodes.value)
  const arr = store.frames
  for (let i = arr.length - 1; i >= 0 && set.size < 50; i--) {
    for (const k of [arr[i].cmd4, arr[i].cmd3]) {
      if (k && k.length > 3) set.add(k)
    }
  }
  seenNodes.value = Array.from(set).sort()
}

// ── 虚拟滚动 ──
const viewport = ref<HTMLElement | null>(null)
const visStart = ref(0)
const visEnd = ref(0)

const renderIndexes = computed<number[]>(() => {
  const out: number[] = []
  for (let i = visStart.value; i < visEnd.value && i < filtered.value.length; i++) out.push(i)
  return out
})

function recompute(): void {
  const el = viewport.value
  if (!el) return
  const st = el.scrollTop
  const h = el.clientHeight || 360
  visStart.value = Math.max(0, Math.floor(st / ROW_H) - 5)
  visEnd.value = Math.min(filtered.value.length, Math.ceil((st + h) / ROW_H) + 5)
}

function onScroll(): void { recompute() }

function rowAt(idx: number): Frame | undefined { return filtered.value[idx] }
function rowSeq(f?: Frame): string { return f ? String(f.seq) : '' }
function rowSummary(f: Frame): string {
  if (f.body === null) return t.binaryFrame
  const j = f.json
  if (j && typeof j === 'object') {
    const inner = (j as any).Data
    if (inner && typeof inner === 'object') {
      const keys = Object.keys(inner).slice(0, 4).join(',')
      return (String((j as any).CommandA || '') + (keys ? ' · ' + keys : ''))
    }
  }
  const s = f.body.replace(/\s+/g, ' ').trim()
  return s.length > 120 ? s.slice(0, 120) + '…' : s
}

// ── 详情 ──
const selectedSeq = ref<number>(-1)
const detailMode = ref<'json' | 'raw'>('json')
const copied = ref(false)
const selected = computed<Frame | null>(() => {
  if (selectedSeq.value < 0) return null
  return store.frames.find((f) => f.seq === selectedSeq.value) || null
})

function selectRow(f?: Frame): void {
  if (!f) return
  selectedSeq.value = f.seq
}

const highlightJson = computed<string>(() => {
  try {
    const text = JSON.stringify(selected.value?.json, null, 2)
    return jsonHighlight(text)
  } catch { return '' }
})

async function copyDetail(): Promise<void> {
  const s = selected.value
  if (!s) return
  const text = detailMode.value === 'json' && s.json !== undefined
    ? JSON.stringify(s.json, null, 2)
    : (s.body ?? '')
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  } catch { /* 剪贴板不可用时静默 */ }
}

// ── 工具：JSON 语法着色（先转义 HTML，再做正则包 span）──
function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}
function jsonHighlight(text: string): string {
  const escaped = escapeHtml(text)
  return escaped.replace(
    /("(\\u[a-zA-Z0-9]{4}|\\[^u]|[^\\"])*"(\s*:)?|\b(true|false)\b|\bnull\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
    (m: string) => {
      let cls = 'acm-j-num'
      if (m.startsWith('"')) cls = m.endsWith(':') ? 'acm-j-key' : 'acm-j-str'
      else if (m === 'true' || m === 'false') cls = 'acm-j-bool'
      else if (m === 'null') cls = 'acm-j-null'
      return `<span class="${cls}">${m}</span>`
    }
  )
}

function togglePause(): void { store.togglePause() }

// ── 表格/详情高度拖拽（2026-09-27）：分隔条上下拖，详情高度持久化 localStorage ──
const detailH = ref<number>((() => {
  try { const v = Number(localStorage.getItem('acmDetailH')); if (v >= 90 && v <= 800) return v } catch { /* 忽略 */ }
  return 220
})())

function startResize(e: MouseEvent): void {
  const startY = e.clientY
  const startH = detailH.value
  const bodyEl = viewport.value?.closest('.acm-live-body') as HTMLElement | null
  const maxH = bodyEl ? Math.max(120, bodyEl.clientHeight - 140) : 480
  const move = (ev: MouseEvent): void => {
    detailH.value = Math.max(90, Math.min(maxH, startH + (startY - ev.clientY)))
  }
  const up = (): void => {
    document.removeEventListener('mousemove', move)
    document.removeEventListener('mouseup', up)
    try { localStorage.setItem('acmDetailH', String(detailH.value)) } catch { /* 忽略 */ }
  }
  document.addEventListener('mousemove', move)
  document.addEventListener('mouseup', up)
}

function clearFrames(): void {
  store.clear()
  selectedSeq.value = -1
  seenNodes.value = []
  visStart.value = 0
  visEnd.value = 0
  if (viewport.value) viewport.value.scrollTop = 0
}

// 帧到达不需要逐帧重绘（虚拟窗口按滚动位置计算），500ms 级联刷新节点下拉与可视窗口即可
let refreshTimer: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  recompute()
  refreshTimer = setInterval(() => {
    refreshNodes()
    recompute()
  }, 500)
})
onUnmounted(() => {
  if (refreshTimer) clearInterval(refreshTimer)
  refreshTimer = null
})
</script>
