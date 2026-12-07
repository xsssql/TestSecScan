<!--
  文件路径 ./components/other/TipBubble.vue
  通用「气球提示框」组件 —— 2026-09-27 从 HintIcon.vue 抽出气泡核心（公共能力化）

  ============================================================================
  为什么要有这个组件
  ============================================================================
  程序里长文字提示大量依赖原生 `title` 属性（src 下 400+ 处）：显示慢、单行截断、
  被 overflow:hidden 裁掉。HintIcon.vue（2026-09-19）已实现自绘气泡解决这些问题，
  但它与「ⓘ 图标」耦合，只能服务设置页。本组件把**气泡本体**抽成公共组件：

    · 触发元素由**插槽**给出（任意内容：图标/文字/按钮/徽章……）；
    · 气泡 Teleport 到 body + position:fixed —— 祖先的 overflow:hidden 裁不掉它；
    · 首选方向放不下自动翻到反方向，最后夹紧在视口内；长文案按 max-width 换行；
    · 键盘可达（可 Tab 聚焦，Esc 关闭），aria-label 可覆盖（默认取 content）；
    · 支持 disabled 停用、富文本气泡（#tip 插槽，此时 content 仅作 aria 兜底）；
    · **右键固定**（2026-11-02 用户需求）：在触发元素上按鼠标右键，气泡保持显示并允许
      选中/复制文字；只有左键点击气泡与触发元素之外的区域才关闭。长命令（如注册口令、
      命令行示例）靠它复制，不再需要"手移到气泡上就消失"的抢鼠标行为。

  接口（props / slots / expose）：
    <TipBubble content="长文字提示" placement="top" :max-width="360" :disabled="false"
               aria-label="读屏文本" @show @hide>
      <span>任意触发元素（不传插槽时渲染一个空占位，仅定位用）</span>
      <template #tip>自定义富文本气泡内容（可选）</template>
    </TipBubble>
    expose：show() / hide() —— 供程序化控制（如校验失败时主动弹出提示）。

  HintIcon.vue 内部已改为复用本组件（对外 props/用法不变）。
-->
<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref } from 'vue'

type Placement = 'top' | 'bottom' | 'left' | 'right'

const props = withDefaults(defineProps<{
  /** 气泡内容（调用方传**已翻译**的文案；本组件不碰 i18n） */
  content: string
  /** 气泡相对触发元素的方向 */
  placement?: Placement
  /** 气泡最大宽度（px） */
  maxWidth?: number
  /** 停用（不显示气泡；触发元素也不再抢焦点） */
  disabled?: boolean
  /** 读屏文本（默认取 content） */
  ariaLabel?: string
}>(), {
  placement: 'top',
  maxWidth: 360,
  disabled: false,
  ariaLabel: '',
})

const emit = defineEmits<{
  (e: 'show'): void
  (e: 'hide'): void
}>()

/** 气泡与触发元素之间的间距 */
const GAP = 8
/** 气泡距视口边缘的最小留白 */
const VIEWPORT_PAD = 8

const visible = ref(false)
/**
 * 右键固定（2026-11-02）：固定后不再响应 mouseleave/blur，气泡改为可交互（可选中复制）；
 * 只有左键按下「气泡与触发元素之外」才关闭（见 onDocMouseDown）。
 */
const pinned = ref(false)
const hostEl = ref<HTMLElement | null>(null)
const tipEl = ref<HTMLElement | null>(null)
const tipStyle = ref<Record<string, string>>({})

/** 按当前 placement 计算气泡位置；放不下时翻到反方向，最后夹紧到视口内 */
function place(): void {
  const host = hostEl.value
  const tip = tipEl.value
  if (!host || !tip) return
  const h = host.getBoundingClientRect()
  const t = tip.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight

  // 首选方向空间不足就翻到反方向（真实用例：页面顶部提示图标上方只有几十像素，
  // 翻转到下方才不会盖住整行文字——见 HintIcon 2026-09-19 实测记录）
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
    case 'right':
      top = h.top + h.height / 2 - t.height / 2
      left = h.right + GAP
      break
    case 'left':
      top = h.top + h.height / 2 - t.height / 2
      left = h.left - t.width - GAP
      break
    case 'bottom':
      top = h.bottom + GAP
      left = h.left + h.width / 2 - t.width / 2
      break
    default: // top
      top = h.top - t.height - GAP
      left = h.left + h.width / 2 - t.width / 2
  }
  // 兜底夹紧：靠近右/下边缘时不要把气泡顶出屏幕
  left = Math.max(VIEWPORT_PAD, Math.min(left, vw - t.width - VIEWPORT_PAD))
  top = Math.max(VIEWPORT_PAD, Math.min(top, vh - t.height - VIEWPORT_PAD))
  tipStyle.value = { top: `${Math.round(top)}px`, left: `${Math.round(left)}px` }
}

/** 页面滚动/窗口变化：未固定时收起（避免气泡与触发元素脱节）；固定时只重算位置，保持可复制 */
function onViewportChange(): void {
  if (!visible.value) return
  if (pinned.value) {
    place()
    return
  }
  hide()
}

function addViewportListeners(): void {
  window.addEventListener('scroll', onViewportChange, true)
  window.addEventListener('resize', onViewportChange)
}

function removeViewportListeners(): void {
  window.removeEventListener('scroll', onViewportChange, true)
  window.removeEventListener('resize', onViewportChange)
}

/**
 * 固定状态下的"点击外部关闭"：只认鼠标左键（button===0）。
 * 气泡内部与触发元素本身不算"外部"——气泡内是用户在选中/复制文字，不能一碰就关；
 * 触发元素保留是为了避免"左键点击图标 → mousedown 关闭 → focus 又 show"的闪烁。
 */
function onDocMouseDown(e: MouseEvent): void {
  if (e.button !== 0) return
  const target = e.target as Node | null
  if (!target) return
  if (tipEl.value?.contains(target)) return
  if (hostEl.value?.contains(target)) return
  hide()
}

async function show(): Promise<void> {
  if (props.disabled) return
  if (visible.value) {
    addViewportListeners()
    if (pinned.value) document.addEventListener('mousedown', onDocMouseDown, true)
    return
  }
  visible.value = true
  emit('show')
  await nextTick() // 等气泡渲染出来才能量到宽高
  // 等待期间可能已被 hide（鼠标快速划过）：不能再对已隐藏的气泡定位/挂监听
  if (!visible.value) return
  place()
  addViewportListeners()
  // 右键固定期间，任何重新 show（如 focus）都要保证外部点击监听在位（同函数 addEventListener 会自动去重）
  if (pinned.value) document.addEventListener('mousedown', onDocMouseDown, true)
}

/**
 * pin 右键固定气泡：保持显示，且气泡设为 pointer-events:auto 以便选中/复制。
 * 右键菜单本身被 @contextmenu.prevent 抑制——用户要的是"钉住"，不是浏览器菜单。
 */
async function pin(): Promise<void> {
  if (props.disabled) return
  pinned.value = true
  await show()
}

/** 鼠标移出/失焦：固定状态不关闭（用户正在把鼠标移进气泡复制文字） */
function onHoverEnd(): void {
  if (!pinned.value) hide()
}

function hide(): void {
  pinned.value = false
  document.removeEventListener('mousedown', onDocMouseDown, true)
  removeViewportListeners()
  if (!visible.value) return
  visible.value = false
  emit('hide')
}

defineExpose({ show, hide, pin })

onBeforeUnmount(hide)
</script>

<template>
  <span
      ref="hostEl"
      class="tip-bubble-trigger"
      :class="{ 'tip-bubble-trigger--bare': !$slots.default }"
      :tabindex="disabled ? -1 : 0"
      role="img"
      :aria-label="ariaLabel || content"
      @mouseenter="show"
      @mouseleave="onHoverEnd"
      @focus="show"
      @blur="onHoverEnd"
      @keydown.esc="hide"
      @contextmenu.prevent="pin"
  >
    <!-- 不传触发内容时渲染零尺寸占位（纯程序化 show()/hide() 场景） -->
    <slot><i class="tip-bubble-placeholder"></i></slot>
    <Teleport to="body">
      <div
          v-if="visible"
          ref="tipEl"
          class="tip-bubble"
          :class="{ 'tip-bubble--pinned': pinned }"
          :style="{ ...tipStyle, maxWidth: maxWidth + 'px' }"
          role="tooltip">
        <slot name="tip">{{ content }}</slot>
      </div>
    </Teleport>
  </span>
</template>

<style scoped>
/* 触发元素：只负责定位与鼠标样式，外观完全由插槽内容决定 */
.tip-bubble-trigger {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
  cursor: help;
  outline: none;
}

.tip-bubble-trigger--bare {
  display: inline-block;
  width: 0;
  height: 0;
}

.tip-bubble-placeholder {
  display: none;
}

/* 气泡本体：Teleport 到 body，因此这里必须是 fixed 定位（祖先的 overflow:hidden 影响不到它） */
.tip-bubble {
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
  white-space: normal; /* 触发元素常处于 nowrap 父级，这里必须显式覆盖 */
  word-break: break-word;
  box-shadow: 0 6px 20px rgba(0, 0, 0, .28);
  pointer-events: none; /* 气泡不抢 hover，避免闪烁 */
}

/* 右键固定后：气泡可交互（选中/复制文字），直到左键点击气泡与触发元素之外 */
.tip-bubble--pinned {
  pointer-events: auto;
  user-select: text;
  -webkit-user-select: text;
  cursor: auto;
}
</style>
