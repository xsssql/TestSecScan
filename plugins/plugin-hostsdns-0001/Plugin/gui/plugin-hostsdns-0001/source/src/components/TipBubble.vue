<!--
  TipBubble.vue —— 资产收集插件内自带的「气球提示框」组件（2026-09-27 二版）
  插件是独立 Vue 应用（不经宿主构建、不能 import 宿主组件），故自带一份与宿主
  TipBubble.vue（components/other/TipBubble.vue，同日抽出）同源的气泡实现：
    · 气泡 Teleport 到 body + position:fixed —— 插件页 overflow:hidden 裁不掉；
    · 首选方向放不下自动翻面，最后夹紧视口；长文案按 max-width 换行；
    · 无默认插槽内容时渲染内置 ⓘ 图标（长文案提示的统一形态，替代原生 title）；
    · Esc 关闭、滚动/缩放即收起、aria-label 可达。
  本插件所有长文字提示一律用本组件（不再用原生 title / 常驻 hint 文案占版面）。
-->
<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useSlots } from 'vue'

type Placement = 'top' | 'bottom' | 'left' | 'right'

const props = withDefaults(defineProps<{
  /** 气泡内容（调用方传已翻译文案） */
  content: string
  /** 气泡相对触发元素的方向 */
  placement?: Placement
  /** 气泡最大宽度（px） */
  maxWidth?: number
}>(), {
  placement: 'top',
  maxWidth: 340,
})

const emit = defineEmits<{ (e: 'show'): void; (e: 'hide'): void }>()

const GAP = 8
const VIEWPORT_PAD = 6

const visible = ref(false)
const hostEl = ref<HTMLElement | null>(null)
const tipEl = ref<HTMLElement | null>(null)
const tipStyle = ref<Record<string, string>>({})
const slots = useSlots()

function place(): void {
  const host = hostEl.value
  const tip = tipEl.value
  if (!host || !tip) return
  const h = host.getBoundingClientRect()
  const t = tip.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  let placement: Placement = props.placement
  const roomTop = h.top - t.height - GAP >= VIEWPORT_PAD
  const roomBottom = h.bottom + t.height + GAP <= vh - VIEWPORT_PAD
  const roomLeft = h.left - t.width - GAP >= VIEWPORT_PAD
  const roomRight = h.right + t.width + GAP <= vw - VIEWPORT_PAD
  if (placement === 'top' && !roomTop && roomBottom) placement = 'bottom'
  else if (placement === 'bottom' && !roomBottom && roomTop) placement = 'top'
  else if (placement === 'right' && !roomRight && roomLeft) placement = 'left'
  else if (placement === 'left' && !roomLeft && roomRight) placement = 'right'
  let top = 0
  let left = 0
  switch (placement) {
    case 'right': top = h.top + h.height / 2 - t.height / 2; left = h.right + GAP; break
    case 'left': top = h.top + h.height / 2 - t.height / 2; left = h.left - t.width - GAP; break
    case 'bottom': top = h.bottom + GAP; left = h.left + h.width / 2 - t.width / 2; break
    default: top = h.top - t.height - GAP; left = h.left + h.width / 2 - t.width / 2
  }
  left = Math.max(VIEWPORT_PAD, Math.min(left, vw - t.width - VIEWPORT_PAD))
  top = Math.max(VIEWPORT_PAD, Math.min(top, vh - t.height - VIEWPORT_PAD))
  tipStyle.value = { top: `${Math.round(top)}px`, left: `${Math.round(left)}px` }
}

async function show(): Promise<void> {
  if (!props.content || visible.value) return
  visible.value = true
  emit('show')
  await nextTick()
  place()
  window.addEventListener('scroll', hide, true)
  window.addEventListener('resize', hide)
}

function hide(): void {
  if (!visible.value) return
  visible.value = false
  emit('hide')
  window.removeEventListener('scroll', hide, true)
  window.removeEventListener('resize', hide)
}

defineExpose({ show, hide })
onBeforeUnmount(hide)
</script>

<template>
  <span
      ref="hostEl"
      class="acp-tip-trigger"
      :class="{ 'acp-tip-trigger--icon': !slots.default }"
      tabindex="0"
      role="img"
      :aria-label="content"
      @mouseenter="show"
      @mouseleave="hide"
      @focus="show"
      @blur="hide"
      @keydown.esc="hide"
  >
    <!-- 无插槽内容时渲染内置 ⓘ（长文案提示的统一触发形态） -->
    <slot>
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>
    </slot>
    <Teleport to="body">
      <div v-if="visible" ref="tipEl" class="acp-tip" :style="{ ...tipStyle, maxWidth: maxWidth + 'px' }" role="tooltip">
        {{ content }}
      </div>
    </Teleport>
  </span>
</template>

<style scoped>
.acp-tip-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  cursor: help;
  outline: none;
  color: #9aa3ad;
  border-radius: 50%;
  transition: color .15s ease, background-color .15s ease;
}
.acp-tip-trigger:hover,
.acp-tip-trigger:focus-visible {
  color: #2563eb;
  background: #2563eb1a;
}
.acp-tip {
  position: fixed;
  z-index: 4000;
  padding: 8px 10px;
  border-radius: 6px;
  background: #1f2430;
  color: #eef1f6;
  font-size: 12px;
  font-weight: 400;
  line-height: 1.6;
  text-align: left;
  white-space: normal;
  word-break: break-word;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .28);
  pointer-events: none;
}
</style>
