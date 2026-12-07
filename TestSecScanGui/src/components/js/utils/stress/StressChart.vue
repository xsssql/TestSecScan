<!--
  文件名: StressChart.vue
  功能: 压测实时/报告曲线（纯 SVG，无第三方图表库，复用 Overview 的做法）
  位置: 爆破列表⑤压力测试 报告区（StressReportView 三张曲线图）

  2026-11-01（用户需求）重做渲染与交互：
    · **真实像素渲染**：原实现用 viewBox=900×H + preserveAspectRatio="none" 拉伸，
      容器一窄文字/线条就被压扁（"看不清"的根因之一）。改为 ResizeObserver 量容器
      实际宽高、按像素坐标绘制 —— 任意尺寸下文字清晰、不变形，全屏后细节可见。
    · **单位**：纵轴顶部标注单位（速率=次/秒、延迟=ms、吞吐=Mbps），刻度用
      stressMath.axisTicks 的 1/2/5 步长"好看刻度" + fmtAxisLabel 紧凑标签（1.2k/3.4M）。
    · **可交互**：图例悬停高亮对应曲线（其余压暗）、点击隐藏/显示；曲线上有透明
      加宽命中区，悬停线条同样高亮；绘图区悬停出十字线 + 各曲线数值气泡（含单位）。
    · **全屏**：图例右侧「⛶ 全屏」把整卡 Teleport 到 body 的固定大窗（Esc/按钮退出），
      大窗内绘图区弹性占满，ResizeObserver 自动重排。
-->
<template>
  <Teleport to="body" :disabled="!full">
    <!-- 全屏遮罩：压暗背景 + 点击空白处退出（面板本体在其上，点到面板不会冒泡关闭） -->
    <div v-if="full" class="sc-mask" @click.self="setFull(false)"></div>
    <div ref="hostEl" class="stress-chart" :class="{ 'is-full': full }">
      <!-- 全屏头部：标题 + 纵轴单位 + 退出 -->
      <div v-if="full" class="sc-head">
        <span class="sc-title">{{ title }}</span>
        <span class="sc-head-unit">{{ unitText }}</span>
        <span class="sc-spacer"></span>
        <button class="sc-btn" :title="$t('Brute.Stress.Chart.ExitFull')" @click="setFull(false)">
          ✕ {{ $t('Brute.Stress.Chart.ExitFull') }}
        </button>
      </div>

      <div class="legend">
        <span
          v-for="ln in lines"
          :key="ln.key"
          class="legend-item"
          :class="{ off: hidden.has(ln.key), hot: highlight === ln.key }"
          :title="$t('Brute.Stress.Chart.LegendTip')"
          @mouseenter="highlight = ln.key"
          @mouseleave="clearHighlight(ln.key)"
          @click="toggleLine(ln.key)"
        >
          <i :style="{ background: ln.color }"></i>{{ ln.label }}
        </span>
        <span v-if="!points.length" class="legend-empty">{{ $t('Brute.Stress.Chart.Empty') }}</span>
        <span class="sc-spacer"></span>
        <button v-if="!full" class="sc-btn" :title="$t('Brute.Stress.Chart.TipFull')" @click="setFull(true)">
          ⛶ {{ $t('Brute.Stress.Chart.Fullscreen') }}
        </button>
      </div>

      <div ref="plotEl" class="sc-plot" :style="plotStyle">
        <svg
          v-if="size.w > 40"
          :width="size.w"
          :height="size.h"
          class="svg"
          @mousemove="onMove"
          @mouseleave="onLeave"
        >
          <!-- 横向网格 + 纵轴刻度 -->
          <line v-for="g in yTicks" :key="'g' + g.v" :x1="PAD_L" :y1="g.y" :x2="size.w - PAD_R" :y2="g.y" stroke="#eef2f7" stroke-width="1" />
          <text v-for="g in yTicks" :key="'yl' + g.v" :x="PAD_L - 6" :y="g.y + 3" text-anchor="end" font-size="10" fill="#94a3b8">{{ g.label }}</text>
          <!-- 纵轴单位（纵轴刻度上方） -->
          <text :x="PAD_L - 6" :y="11" text-anchor="end" font-size="10" fill="#64748b">{{ unitText }}</text>
          <!-- 横轴时间刻度 -->
          <text v-for="tx in xTicks" :key="'x' + tx.idx" :x="tx.x" :y="size.h - 8" :text-anchor="tx.anchor" font-size="10" fill="#94a3b8">{{ tx.label }}</text>

          <!-- 曲线（图例点击隐藏的不渲染；悬停高亮时其余压暗） -->
          <polyline
            v-for="ln in builtLines"
            :key="ln.key"
            fill="none"
            :stroke="ln.color"
            :stroke-width="highlight === ln.key ? 3 : 2"
            :opacity="highlight && highlight !== ln.key ? 0.18 : 1"
            :points="ln.points"
          />
          <!-- 透明加宽命中区：让"线条本身"可悬停选中（不挡 mousemove 的取点映射） -->
          <polyline
            v-for="ln in builtLines"
            :key="'hit' + ln.key"
            fill="none"
            stroke="transparent"
            stroke-width="12"
            pointer-events="stroke"
          :points="ln.points"
          @mouseenter="highlight = ln.key"
          @mouseleave="clearHighlight(ln.key)"
        />

          <!-- 悬停十字线 + 各曲线取样点 -->
          <g v-if="hoverIdx !== null">
            <line :x1="hoverX" :y1="PAD_T" :x2="hoverX" :y2="PAD_T + plotH" stroke="#94a3b8" stroke-width="1" stroke-dasharray="3 3" />
            <circle v-for="d in hoverDots" :key="d.key" :cx="hoverX" :cy="d.y" r="3.5" :fill="d.color" stroke="#fff" stroke-width="1" />
          </g>
        </svg>

        <!-- 数值气泡（HTML，跟随十字线；两端夹紧不出绘图区） -->
        <div v-if="hoverIdx !== null && tipRows.length" class="sc-tip" :style="tipStyle">
          <div class="sc-tip-time">{{ points[hoverIdx].RelSec }}s</div>
          <div v-for="r in tipRows" :key="r.key" class="sc-tip-row">
            <i :style="{ background: r.color }"></i>
            <span class="n">{{ r.label }}</span>
            <span class="v">{{ r.text }}</span>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { StressSeriesPoint } from './stressTypes.ts'
import { axisTicks, fmtAxisLabel, fmtNum } from './stressMath.ts'

const props = withDefaults(
  defineProps<{
    series: StressSeriesPoint[]
    mode?: 'rate' | 'latency' | 'throughput'
    /** 内联模式绘图区高度（全屏模式弹性占满，不用此值） */
    height?: number
    /** 全屏头部标题（调用方传已翻译文案） */
    title?: string
  }>(),
  { mode: 'rate', height: 220, title: '' },
)

const { t } = useI18n()
const PAD_L = 52
const PAD_R = 16
const PAD_T = 22
const PAD_B = 26

const points = computed<StressSeriesPoint[]>(() => (Array.isArray(props.series) ? props.series : []))

interface LineDef {
  key: string
  color: string
  label: string
  value: (p: StressSeriesPoint) => number
}

const lines = computed<LineDef[]>(() => {
  if (props.mode === 'latency') {
    return [
      { key: 'avg', color: '#8b5cf6', label: t('Brute.Stress.Chart.Avg'), value: (p) => Number(p.AvgMs) || 0 },
      { key: 'p95', color: '#ef4444', label: t('Brute.Stress.Chart.P95'), value: (p) => Number(p.P95Ms) || 0 },
    ]
  }
  // 吞吐曲线（2026-11-01 用户需求）：节点到目标的实际收发速率（Mbps，采样口径）
  if (props.mode === 'throughput') {
    return [
      { key: 'in', color: '#0ea5e9', label: t('Brute.Stress.Chart.Rx'), value: (p) => Number(p.InMbps) || 0 },
      { key: 'out', color: '#f97316', label: t('Brute.Stress.Chart.Tx'), value: (p) => Number(p.OutMbps) || 0 },
    ]
  }
  return [
    { key: 'rps', color: '#3b6ef6', label: 'RPS', value: (p) => Number(p.RPS) || 0 },
    { key: 'qps', color: '#10b981', label: 'QPS', value: (p) => Number(p.QPS) || 0 },
    { key: 'tps', color: '#f59e0b', label: 'TPS', value: (p) => Number(p.TPS) || 0 },
  ]
})

/** 纵轴单位：速率=次/秒（需本地化），延迟/吞吐单位语言无关 */
const unitText = computed(() => {
  if (props.mode === 'latency') return 'ms'
  if (props.mode === 'throughput') return 'Mbps'
  return t('Brute.Stress.Chart.Unit.Rate')
})

// ───────────────────── 尺寸（ResizeObserver：真实像素，替代 viewBox 拉伸） ─────────────────────

const hostEl = ref<HTMLElement | null>(null)
const plotEl = ref<HTMLElement | null>(null)
/** 初始给一个合理缺省，首次 observe 回调即替换为真实尺寸 */
const size = ref({ w: 640, h: Math.max(140, Number(props.height) || 220) })
let ro: ResizeObserver | null = null

onMounted(() => {
  ro = new ResizeObserver((entries) => {
    const rect = entries[0]?.contentRect
    // 隐藏页签里量到 0 宽时保持上次尺寸，避免闪一帧窄图；显示后 observer 会再触发
    if (rect && rect.width >= 40) size.value = { w: Math.round(rect.width), h: Math.round(rect.height) }
  })
  if (plotEl.value) ro.observe(plotEl.value)
})

onUnmounted(() => {
  ro?.disconnect()
  ro = null
  // 全屏态卸载：直接还原全局副作用（此时 watcher 可能已被停，不能依赖 setFull 触发）
  document.body.style.overflow = ''
  window.removeEventListener('keydown', onEsc)
})

// ───────────────────── 图例交互（点击隐藏/显示 + 悬停高亮） ─────────────────────

/** 被图例点击隐藏的曲线 key 集合（整体替换触发响应式） */
const hidden = ref(new Set<string>())
const highlight = ref('')

function toggleLine(key: string): void {
  const next = new Set(hidden.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  hidden.value = next
}

/** 悬停离开时只清掉自己点亮的高亮（避免清掉图例/另一条线刚点亮的状态） */
function clearHighlight(key: string): void {
  if (highlight.value === key) highlight.value = ''
}

const visibleLines = computed(() => lines.value.filter((ln) => !hidden.value.has(ln.key)))

// ───────────────────── 比例尺与刻度 ─────────────────────

const plotW = computed(() => Math.max(10, size.value.w - PAD_L - PAD_R))
const plotH = computed(() => Math.max(10, size.value.h - PAD_T - PAD_B))

const maxValue = computed(() => {
  let max = 0
  for (const p of points.value) {
    for (const ln of visibleLines.value) max = Math.max(max, ln.value(p))
  }
  return max
})

/** 纵轴"好看"刻度（stressMath.axisTicks：1/2/2.5/5 步长，顶部 ≥ 数据最大值） */
const yTicks = computed(() => {
  const vs = axisTicks(maxValue.value, 4)
  const top = vs[vs.length - 1] || 1
  return vs.map((v) => ({ v, label: fmtAxisLabel(v), y: PAD_T + plotH.value * (1 - v / top) }))
})
const yTop = computed(() => {
  const vs = axisTicks(maxValue.value, 4)
  return vs[vs.length - 1] || 1
})

/** 横轴时间刻度：均分 5 个（首尾锚边防溢出；点太少时去重） */
const xTicks = computed(() => {
  const n = points.value.length
  if (n < 2) {
    return n === 1 ? [{ idx: 0, x: PAD_L + plotW.value / 2, label: `${points.value[0].RelSec}s`, anchor: 'middle' as const }] : []
  }
  const out: Array<{ idx: number; x: number; label: string; anchor: 'start' | 'middle' | 'end' }> = []
  for (let i = 0; i <= 4; i++) {
    const idx = Math.round((i * (n - 1)) / 4)
    out.push({
      idx,
      x: xOf(idx, n),
      label: `${points.value[idx].RelSec}s`,
      anchor: i === 0 ? 'start' : i === 4 ? 'end' : 'middle',
    })
  }
  return out
})

function xOf(idx: number, n: number): number {
  return n > 1 ? PAD_L + (plotW.value * idx) / (n - 1) : PAD_L + plotW.value / 2
}

const builtLines = computed(() => {
  const n = points.value.length
  return visibleLines.value.map((ln) => {
    const pts: string[] = []
    for (let i = 0; i < n; i++) {
      const x = xOf(i, n)
      const y = PAD_T + plotH.value * (1 - ln.value(points.value[i]) / yTop.value)
      pts.push(`${x.toFixed(1)},${y.toFixed(1)}`)
    }
    return { key: ln.key, color: ln.color, points: pts.join(' ') }
  })
})

// ───────────────────── 悬停取点 + 数值气泡 ─────────────────────

const hoverIdx = ref<number | null>(null)
const hoverX = ref(0)
/** 气泡锚点（跟随鼠标，两端夹紧） */
const tipLeft = ref(0)

function onMove(e: MouseEvent): void {
  const n = points.value.length
  if (!n) return
  const rect = (e.currentTarget as SVGElement).getBoundingClientRect()
  const rel = e.clientX - rect.left - PAD_L
  const idx = Math.max(0, Math.min(n - 1, Math.round((rel / plotW.value) * (n - 1))))
  hoverIdx.value = idx
  hoverX.value = xOf(idx, n)
  tipLeft.value = e.clientX - rect.left
}

function onLeave(): void {
  hoverIdx.value = null
}

const hoverDots = computed(() => {
  if (hoverIdx.value === null) return []
  const p = points.value[hoverIdx.value]
  return visibleLines.value.map((ln) => ({
    key: ln.key,
    color: ln.color,
    y: PAD_T + plotH.value * (1 - ln.value(p) / yTop.value),
  }))
})

const tipRows = computed(() => {
  if (hoverIdx.value === null) return []
  const p = points.value[hoverIdx.value]
  const unit = unitText.value
  return visibleLines.value.map((ln) => {
    const v = ln.value(p)
    return { key: ln.key, color: ln.color, label: ln.label, text: `${fmtNum(v, Math.abs(v) >= 100 ? 1 : 2)} ${unit}` }
  })
})

const tipStyle = computed(() => {
  const left = Math.max(8, Math.min(tipLeft.value + 14, size.value.w - 190))
  return { left: `${left}px`, top: '10px' }
})

// ───────────────────── 全屏（Teleport 到 body 的大窗） ─────────────────────

const full = ref(false)

const plotStyle = computed(() => (full.value ? {} : { height: `${Math.max(140, Number(props.height) || 220)}px` }))

function setFull(v: boolean): void {
  if (full.value === v) return
  full.value = v
  hoverIdx.value = null
}

// 全屏时锁背景滚动 + Esc 退出（监听器随开关挂卸）
watch(full, (on) => {
  if (on) {
    document.body.style.overflow = 'hidden'
    window.addEventListener('keydown', onEsc)
  } else {
    document.body.style.overflow = ''
    window.removeEventListener('keydown', onEsc)
  }
})
function onEsc(e: KeyboardEvent): void {
  if (e.key === 'Escape') setFull(false)
}
</script>

<style scoped>
.stress-chart {
  width: 100%;
}
.legend {
  display: flex;
  gap: 14px;
  align-items: center;
  font-size: 12px;
  color: var(--muted, #64748b);
  margin-bottom: 6px;
  flex-wrap: wrap;
}
.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  user-select: none;
  border-radius: 4px;
  padding: 1px 4px;
}
.legend-item:hover { background: var(--tss-hover, #f1f5f9); }
.legend-item i {
  display: inline-block;
  width: 14px;
  height: 3px;
  border-radius: 2px;
}
/* 点击隐藏：整项压暗 + 删除线；悬停高亮：加重 */
.legend-item.off { opacity: 0.4; text-decoration: line-through; }
.legend-item.hot { color: var(--tss-fg, #1e293b); font-weight: 600; }
.legend-empty { opacity: 0.75; }
.sc-spacer { flex: 1; }
.sc-btn {
  border: 1px solid var(--tss-border, #d7dee9);
  background: var(--tss-panel, #fff);
  color: var(--tss-fg, #1e293b);
  border-radius: 6px;
  padding: 2px 8px;
  font-size: 11.5px;
  cursor: pointer;
  white-space: nowrap;
}
.sc-btn:hover { border-color: var(--tss-primary, #3b6ef6); color: var(--tss-primary, #1d4ed8); }
.sc-plot {
  position: relative;
  min-height: 120px;
}
.svg {
  display: block;
  width: 100%;
  height: 100%;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
}
/* 数值气泡：跟随十字线的小卡 */
.sc-tip {
  position: absolute;
  z-index: 5;
  min-width: 132px;
  padding: 6px 9px;
  background: #1f2430;
  color: #eef1f6;
  border-radius: 6px;
  font-size: 11.5px;
  line-height: 1.55;
  pointer-events: none;
  box-shadow: 0 6px 18px rgba(0, 0, 0, .22);
}
.sc-tip-time { opacity: .75; font-size: 10.5px; margin-bottom: 2px; }
.sc-tip-row { display: flex; align-items: center; gap: 6px; white-space: nowrap; }
.sc-tip-row i { display: inline-block; width: 10px; height: 3px; border-radius: 2px; }
.sc-tip-row .n { opacity: .85; }
.sc-tip-row .v { margin-left: auto; font-family: Consolas, Menlo, monospace; }

/* ══════════ 全屏大窗（Teleport 到 body，fixed 覆盖视口） ══════════ */
/* 遮罩在面板之下（4100 < 4200），TipBubble(4000) 之下但全屏内只用原生 title，无冲突 */
.sc-mask {
  position: fixed;
  inset: 0;
  z-index: 4100;
  background: rgba(15, 23, 42, .45);
}
.stress-chart.is-full {
  position: fixed;
  inset: 28px;
  z-index: 4200;
  display: flex;
  flex-direction: column;
  background: var(--tss-panel, #fff);
  border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 12px;
  box-shadow: 0 18px 60px rgba(15, 23, 42, .35);
  padding: 12px 16px 14px;
}
.is-full .sc-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 6px;
  font-size: 14px;
  color: var(--tss-fg, #1e293b);
}
.is-full .sc-title { font-weight: 700; }
.is-full .sc-head-unit { font-size: 11.5px; color: #64748b; }
.is-full .legend { margin-bottom: 8px; }
/* 大窗内绘图区吃掉剩余高度（ResizeObserver 自动按新尺寸重绘） */
.is-full .sc-plot {
  flex: 1;
  min-height: 0;
  height: auto !important;
}
</style>
