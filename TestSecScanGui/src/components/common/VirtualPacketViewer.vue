<template>
  <div ref="scrollEl" class="tss-vpkt" @scroll.passive="onScroll">
    <div class="tss-vpkt-sizer" :style="{ height: totalHeight + 'px' }">
      <div class="tss-vpkt-window" :style="{ transform: `translateY(${offsetY}px)` }">
        <div v-for="row in rows" :key="row.i" class="car-pkt-line">
          <span class="car-pkt-no">{{ row.i + 1 }}</span>
          <span class="car-pkt-text" v-html="row.html"></span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * VirtualPacketViewer —— 只读报文逐行查看器（虚拟滚动，2026-10-21）
 *
 * 背景：代码审计结果里的请求/响应报文此前是 `v-for` 全量逐行 div + v-html 渲染，
 * 600KB 响应会一次性建上万行 DOM，主线程直接卡死。本组件只渲染视口附近的行
 * （上下各 overscan 行缓冲），滚动时用 translateY 平移窗口：
 *   · 行文本按需 slice，不提前 split 出整篇行数组；
 *   · 分词只做可视行（HTTP 报文的行状态互相独立，单行 runMode 与整篇一致）；
 *   · 总高度由「行数 × 行高」撑起，滚动条长度/位置与全量渲染一致。
 *
 * 用法（保留调用方自己的暗色容器/右键菜单）：
 *   <div class="car-pkt-body" @contextmenu...>
 *     <VirtualPacketViewer :text="packetText" language="message/http" />
 *   </div>
 *
 * ★ 只读视图：不支持编辑；全选/复制应由调用方按完整报文处理（DOM 里只有可视行）。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { segmentsToLineHtml, escHtml } from '@/components/js/utils/codeHighlight'
import { tokenizeCodeToLines } from '@/components/js/utils/codeTokenize'
import {
  buildLineStarts,
  getVirtualLine,
  visibleLineRange,
} from '@/components/js/utils/virtualLines'

const props = withDefaults(defineProps<{
  text: string
  /** CodeMirror 模式对应的语言标识；报文固定 message/http */
  language?: string
  /** 上下各多渲染的行数，减少快速滚动白屏 */
  overscan?: number
  /** 初始行高（挂载后会按真实 DOM 测量并自动校正） */
  lineHeight?: number
}>(), {
  language: 'message/http',
  overscan: 8,
  lineHeight: 20.625,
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

const lineStarts = computed<number[]>(() => buildLineStarts(props.text))
const lineCount = computed<number>(() => lineStarts.value.length)
// 整篇分词（<= TOKENIZE_MAX_CHARS，400KB）由 codeTokenize 一次完成，保留 HTTP 头的
// 跨行状态（请求行/头/正文）；超过上限返回空数组，可视行回退到内置通用分词。
// 关键收益是**不再为每一行建 DOM**：分词是一次性的，渲染只做视口附近的行。
const tokens = computed(() => tokenizeCodeToLines(props.text, props.language))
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

/** 超长单行不做分词/合成（压缩后的 JSON、二进制正文）：宁可纯文本，也别让单行正则跑几十毫秒 */
const MAX_HIGHLIGHT_LINE_CHARS = 16 * 1024

const rows = computed<Row[]>(() => {
  const out: Row[] = []
  const text = props.text
  const starts = lineStarts.value
  const segsByLine = tokens.value
  for (let i = range.value.start; i < range.value.end; i++) {
    const line = getVirtualLine(text, starts, i)
    // 只合成可视行的 HTML：600KB 报文不会一次性生成上万行 HTML
    const html = line.length > MAX_HIGHLIGHT_LINE_CHARS
      ? escHtml(line)
      : segmentsToLineHtml(line, segsByLine[i] || [], [])
    out.push({ i, html })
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

/** 读取视口高度与真实行高（行高受父级字体/line-height 影响，不能写死） */
function measureViewport(): void {
  const el = scrollEl.value
  if (!el) return
  viewportH.value = el.clientHeight
  const row = el.querySelector<HTMLElement>('.car-pkt-line')
  if (row) {
    const h = row.getBoundingClientRect().height
    if (h > 0) rowHeight.value = h
  }
}

function scrollToTop(): void {
  scrollTop.value = 0
  if (scrollEl.value) scrollEl.value.scrollTop = 0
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

watch(() => props.text, async () => {
  scrollToTop()
  await nextTick()
  measureViewport()
})

watch(lineCount, async () => {
  await nextTick()
  measureViewport()
})

defineExpose({
  el: scrollEl,
  scrollToTop,
})
</script>

<style scoped>
.tss-vpkt {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: auto;
  box-sizing: border-box;
}
.tss-vpkt-sizer {
  position: relative;
  width: 100%;
}
.tss-vpkt-window {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
}
/* 行布局兜底：调用方的配色/字体仍由外层容器提供；这里只保证行号与文本列对齐 */
.tss-vpkt :deep(.car-pkt-line) { display: flex; white-space: pre; }
.tss-vpkt :deep(.car-pkt-no) {
  flex: 0 0 40px;
  text-align: right;
  padding-right: 10px;
  user-select: none;
}
.tss-vpkt :deep(.car-pkt-text) { flex: 1 1 auto; min-width: 0; }
</style>
