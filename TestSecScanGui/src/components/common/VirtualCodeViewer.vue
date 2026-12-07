<template>
  <div ref="scrollEl" class="tss-vcode" @scroll.passive="onScroll">
    <div class="tss-vcode-sizer" :style="{ height: totalHeight + 'px' }">
      <div class="tss-vcode-window" :style="{ transform: `translateY(${offsetY}px)` }">
        <div v-for="row in rows" :key="row.i" :class="[rowClass, lineClass ? lineClass(row.i + 1) : null]">
          <span v-if="showLineNumbers" class="car-lineno">{{ row.i + 1 }}</span>
          <span class="car-linetext" v-html="row.html"></span>
          <slot name="line-extra" :line-no="row.i + 1" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * VirtualCodeViewer —— 只读高亮代码块的虚拟滚动查看器（2026-10-21）
 *
 * 背景：代码审计结果（高亮代码块 / 污点路径代码）此前是 `v-for` 全量渲染所有行，
 * 大文件（几万行）会把主线程占死。本组件与 VirtualPacketViewer 同一套行窗口算法：
 *   · 只渲染视口 ± overscan 行；
 *   · 总高度=行数×行高撑滚动条；
 *   · token 由调用方一次性算好传入（<=400KB），大文件 tokens 为空时按可视行回退通用分词；
 *   · 命中行区间/hit 行样式/污点胶囊通过 props + 插槽保留。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { segmentsToLineHtml, type CharRange, type CodeSeg } from '@/components/js/utils/codeHighlight'
import { visibleLineRange } from '@/components/js/utils/virtualLines'

const props = withDefaults(defineProps<{
  /** 已 split 好的行文本（调用方通常已有 codeLines） */
  lines: string[]
  /** CodeMirror runMode 分词结果；为空时按可视行回退通用分词 */
  tokens?: CodeSeg[][]
  /** 行号(1-based) → 命中字符区间 */
  hitRanges?: Map<number, CharRange[]> | null
  /** 按可视行惰性计算命中区间（大证据片段用，避免预扫全文） */
  hitRangesFn?: ((lineNo: number, line: string) => CharRange[]) | null
  /** 行号(1-based) → 行 class 对象（hit / hit-range / t-src…） */
  lineClass?: ((lineNo: number) => Record<string, boolean>) | null
  /** 行根 class；污点查看器传 car-tp-codeline */
  rowClass?: string
  /** 是否显示行号（证据片段等不需要） */
  showLineNumbers?: boolean
  /** 需要自动滚动到的行（1-based，0=不处理） */
  focusLine?: number
  overscan?: number
  lineHeight?: number
}>(), {
  tokens: () => [],
  hitRanges: null,
  hitRangesFn: null,
  lineClass: null,
  rowClass: 'car-codeline',
  showLineNumbers: true,
  focusLine: 0,
  overscan: 8,
  lineHeight: 20,
})

const emit = defineEmits<{
  (e: 'scroll', top: number): void
}>()

const scrollEl = ref<HTMLElement | null>(null)
const scrollTop = ref(0)
const viewportH = ref(0)
const rowHeight = ref(props.lineHeight)
let raf = 0
let ro: ResizeObserver | null = null

const lineCount = computed<number>(() => props.lines?.length || 0)
const range = computed(() => visibleLineRange(
  lineCount.value,
  scrollTop.value,
  viewportH.value,
  rowHeight.value,
  props.overscan,
))
const totalHeight = computed<number>(() => Math.max(0, lineCount.value * rowHeight.value))
const offsetY = computed<number>(() => range.value.start * rowHeight.value)

interface Row { i: number; html: string }

const rows = computed<Row[]>(() => {
  const out: Row[] = []
  const lines = props.lines || []
  const tokens = props.tokens || []
  for (let i = range.value.start; i < range.value.end; i++) {
    const line = lines[i] || ''
    const ranges = props.hitRanges?.get(i + 1)
      || (props.hitRangesFn ? props.hitRangesFn(i + 1, line) : [])
    // 只合成可视行 HTML：几万行文件不会一次性生成全部高亮 HTML
    out.push({ i, html: segmentsToLineHtml(line, tokens[i] || [], ranges) })
  }
  return out
})

function onScroll(): void {
  if (raf) return
  if (typeof requestAnimationFrame !== 'function') {
    scrollTop.value = scrollEl.value?.scrollTop || 0
    return
  }
  raf = requestAnimationFrame(() => {
    raf = 0
    const el = scrollEl.value
    if (!el) return
    scrollTop.value = el.scrollTop
    emit('scroll', el.scrollTop)
  })
}

function measureViewport(): void {
  const el = scrollEl.value
  if (!el) return
  viewportH.value = el.clientHeight
  const row = el.querySelector<HTMLElement>('[class*="codeline"]')
  if (row) {
    const h = row.getBoundingClientRect().height
    if (h > 0) rowHeight.value = h
  }
}

/** 滚动到指定行（1-based）；虚拟滚动下目标行可能尚未渲染，不能靠 querySelector */
function scrollToLine(lineNo: number): void {
  const n = Math.max(1, Math.min(lineCount.value, Math.floor(lineNo || 1)))
  const top = Math.max(0, (n - 1) * rowHeight.value - Math.max(0, viewportH.value / 2 - rowHeight.value / 2))
  scrollTop.value = top
  if (scrollEl.value) scrollEl.value.scrollTop = top
}

onMounted(async () => {
  await nextTick()
  measureViewport()
  if (typeof ResizeObserver !== 'undefined' && scrollEl.value) {
    ro = new ResizeObserver(() => measureViewport())
    ro.observe(scrollEl.value)
  }
})

onBeforeUnmount(() => {
  if (ro) { ro.disconnect(); ro = null }
  if (raf && typeof cancelAnimationFrame === 'function') cancelAnimationFrame(raf)
})

watch(() => props.lines, async () => {
  scrollTop.value = 0
  if (scrollEl.value) scrollEl.value.scrollTop = 0
  await nextTick()
  measureViewport()
})

watch(lineCount, async () => {
  await nextTick()
  measureViewport()
})

watch(() => props.focusLine, (line) => {
  if (line > 0) nextTick(() => scrollToLine(line))
})

defineExpose({
  el: scrollEl,
  scrollToLine,
})
</script>

<style scoped>
.tss-vcode {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: auto;
  box-sizing: border-box;
}
.tss-vcode-sizer { position: relative; width: 100%; }
.tss-vcode-window { position: absolute; top: 0; left: 0; right: 0; }
/* 行布局兜底；颜色/背景由调用方 :deep 规则提供 */
.tss-vcode :deep(.car-codeline),
.tss-vcode :deep(.car-tp-codeline),
.tss-vcode :deep(.ev-code-line) { display: flex; white-space: pre; }
.tss-vcode :deep(.car-lineno) {
  flex: 0 0 52px;
  text-align: right;
  padding-right: 12px;
  user-select: none;
}
.tss-vcode :deep(.car-linetext) { flex: 1 1 auto; min-width: 0; }
/* 深色滚动条（原先由外层 .car-code 提供，现在滚动容器在组件内） */
.tss-vcode::-webkit-scrollbar { width: 10px; height: 10px; }
.tss-vcode::-webkit-scrollbar-thumb { background: rgba(255,255,255,.16); border-radius: 5px; }
.tss-vcode::-webkit-scrollbar-thumb:hover { background: rgba(255,255,255,.26); }
.tss-vcode::-webkit-scrollbar-track { background: rgba(255,255,255,.04); }
</style>
