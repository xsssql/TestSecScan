<!-- TipDot.vue - 通用悬浮气泡提示（2026-09-10；2026-09-12 图标改内联 SVG）
     用法：<TipDot tip="提示文字" />
     说明：气泡为 Teleport 到 body 的 fixed 全局弹层——纯 CSS ::after 气泡会被
     overflow:hidden 的卡片（如 .settings-card）裁剪且 z-index 无法逃逸，故脱离文档流渲染 -->
<template>
  <span class="tip-dot" @mouseenter="show" @mouseleave="hide">
    <svg width="9" height="9" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round">
      <circle cx="12" cy="12" r="10" />
      <line x1="12" y1="16" x2="12" y2="12" />
      <line x1="12" y1="8" x2="12.01" y2="8" />
    </svg>
  </span>
  <Teleport to="body">
    <div v-if="visible" class="tip-dot-float" :class="{ above: !below }" :style="{ top: pos.y + 'px', left: pos.x + 'px' }">{{ tip }}</div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{ tip: string }>()

const visible = ref(false)
const below = ref(false)
const pos = ref({ x: 0, y: 0 })

const BUBBLE_MAX_W = 280
const MARGIN = 8

const show = (e: MouseEvent): void => {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  // 气泡左缘对齐图标左侧略偏左，按视口宽度钳制右溢出
  let x = rect.left - 10
  if (x + BUBBLE_MAX_W > window.innerWidth - MARGIN) {
    x = window.innerWidth - BUBBLE_MAX_W - MARGIN
  }
  if (x < MARGIN) x = MARGIN
  // 默认弹在图标上方（.above 用 translateY(-100%) 上移自身高度）；视口上方空间不足时翻转到下方
  if (rect.top < 150) {
    below.value = true
    pos.value = { x, y: rect.bottom + 8 }
  } else {
    below.value = false
    pos.value = { x, y: rect.top - 8 }
  }
  visible.value = true
}

const hide = (): void => {
  visible.value = false
}
</script>

<style scoped>
.tip-dot {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  margin-left: 6px;
  border-radius: 50%;
  background: #e2e8f0;
  color: #64748b;
  line-height: 1;
  cursor: help;
  user-select: none;
  vertical-align: middle;
  flex-shrink: 0;
  transition: background 0.15s, color 0.15s;
}

.tip-dot:hover {
  background: #3b82f6;
  color: #fff;
}

.tip-dot-float {
  position: fixed;
  z-index: 9999;
  width: max-content;
  max-width: 280px;
  padding: 8px 10px;
  border-radius: 6px;
  background: #1e293b;
  color: #f1f5f9;
  font-size: 12px;
  font-weight: 400;
  line-height: 1.55;
  text-align: left;
  white-space: normal;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.18);
  pointer-events: none;
}

/* 弹在图标上方：translateY(-100%) 按自身高度上移，与图标留 8px 间距（间距在定位时已算入） */
.tip-dot-float.above {
  transform: translateY(-100%);
}
</style>
