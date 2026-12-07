<!-- CharsetBadge.vue - 报文编码胶囊（通用）
     显示当前报文实际使用的解码编码（UTF-8/GBK/AUTO…），二进制模式或未探测到时不显示。

     2026-11-25 起支持「点击胶囊直接改这一侧的编码」：
       用户报障：扫描URL 里 `.xlsx` 下载整屏乱码，去「设置>页面编码」改成 UTF-8/GB2312
       也毫无作用 —— 原因是①二进制判定把它锁死成 latin1 直显（二进制分支从不吃编码），
       ②全局页面编码是唯一开关，改它会波及所有报文。现在「请求内容 / 响应内容」各有一个胶囊，
       点开就是编码选择器（Auto / UTF-8 / GB2312 / GBK / 二进制 …），
       选择只作用于**这一条报文的这一侧**，优先级高于「设置>页面编码」。

     兼容旧用法：只传 `charset` 而不传 `editable` 时，仍是纯展示胶囊（不可点）。

     2026-11-28 起胶囊常驻**底部状态栏**（重放/扫描URL 报文详情），弹层按胶囊下方剩余空间
     自动决定向下还是向上弹出（量真实高度后翻面），状态栏场景不会再被软件底部截断。 -->
<template>
  <!-- 可编辑：点击展开编码选择 -->
  <div v-if="editable" ref="anchorRef" class="pkt-charset-pick" :title="title || $t('common.charsetTip')">
    <button
        type="button"
        class="pkt-charset-badge is-clickable"
        :class="{ 'is-open': pickerOpen, 'is-auto': isAuto, 'is-binary': isBinary }"
        @click.stop="openPicker"
    >
      {{ label }}
      <svg class="pkt-charset-caret" width="8" height="8" viewBox="0 0 24 24" fill="none"
           stroke="currentColor" stroke-width="3.5">
        <polyline points="6 9 12 15 18 9"/>
      </svg>
    </button>
    <Teleport to="body">
      <div v-if="pickerOpen" class="pkt-charset-overlay" @click="pickerOpen = false"></div>
      <div v-if="pickerOpen" ref="popRef" class="pkt-charset-pop" :style="popStyle" @click.stop>
        <div class="pkt-charset-pop-head">{{ $t('common.charsetPickTitle') }}</div>
        <EncodingMenu v-model="pickedModel" :options="encodingOptions" :fixed-position="true" @update:modelValue="onPick" />
        <div class="pkt-charset-pop-hint">{{ $t('common.charsetPickHint') }}</div>
      </div>
    </Teleport>
  </div>

  <!-- 只读：保持旧行为 -->
  <span v-else-if="charset" class="pkt-charset-badge" :class="{ 'is-binary': isBinary, 'is-auto': isAuto }" :title="title">
    {{ charset }}
  </span>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import EncodingMenu from '@/components/subcomponent/Setting/EncodingMenu.vue'

const props = defineProps({
  /** 自动链实际使用的解码编码（'BINARY' / '' = 二进制模式或未探测到） */
  charset: { type: String, default: '' },
  /** 纯展示时的悬停提示 */
  title: { type: String, default: '' },
  /**
   * 本包本侧用户显式选择的编码（'Auto' 表示跟随自动链）。
   * 仅在 `editable` 为真时用于胶囊显示。
   */
  value: { type: String, default: '' },
  /** 是否允许点击修改编码 */
  editable: { type: Boolean, default: false },
  /** 编码选项（{ group, types } 列表；不传时组件自己按主进程 getEncodingType 取一次） */
  options: { type: Array as any, default: () => [] },
})

const emit = defineEmits<{
  (e: 'change', charset: string): void
}>()

const isBinary = computed(() => /^(binary|bin|octet-stream|二进制)$/i.test(String(props.charset || '').trim()))
const isAuto = computed(() => {
  const c = String(props.charset || '').trim()
  return !c || /^auto$/i.test(c)
})

/** 胶囊显示文本：显式选择优先（用户改了就要立刻看到"当前选的是什么"） */
const label = computed(() => {
  const v = String(props.value || '').trim()
  if (v && !/^auto$/i.test(v)) return v
  if (isBinary.value) return 'BINARY'
  const c = String(props.charset || '').trim()
  return c || 'Auto'
})

// ── 编码选项：调用方不给就自己取一次（与「设置>页面编码」同一份主进程配置） ──
const fetchedOptions = ref<any[]>([])
const encodingOptions = computed(() => {
  if (props.options && (props.options as any[]).length) return props.options as any[]
  return fetchedOptions.value
})
let optionsLoading = false
async function loadOptionsOnce(): Promise<void> {
  if (optionsLoading || fetchedOptions.value.length) return
  optionsLoading = true
  try {
    const fn = (window as any)?.api?.getEncodingType
    if (typeof fn !== 'function') return
    // 排除 'Uint8Array'（与设置页同口径）；保留 Auto / None / Hex / UTF-8 / ISO-8859-1(Raw)
    const groups = await fn(['Uint8Array'])
    if (Array.isArray(groups) && groups.length) fetchedOptions.value = groups
  } catch { /* 取不到就只显示当前编码 */ } finally {
    optionsLoading = false
  }
}
void loadOptionsOnce()

// ── 下拉定位 ──
const pickerOpen = ref(false)
const anchorRef = ref<HTMLElement | null>(null)
const popRef = ref<HTMLElement | null>(null)
const popStyle = ref<Record<string, string>>({})
const pickedModel = ref('')

function openPicker(): void {
  pickedModel.value = props.value && !/^auto$/i.test(props.value) ? props.value : label.value
  const r = anchorRef.value?.getBoundingClientRect()
  if (r) {
    // 胶囊通常在工具栏靠右：弹层按固定宽度左对齐，再做一次视口收口。
    // 2026-11-28 迁入底部状态栏后胶囊贴近窗口底边：先按向下定位并以 visibility:hidden
    // 渲染一帧，等真实高度量出来后再决定向下还是**向上弹**，避免弹层被窗口底部截断。
    const width = 340
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8))
    popStyle.value = { left: `${left}px`, top: `${r.bottom + 4}px`, width: `${width}px`, visibility: 'hidden' }
  }
  pickerOpen.value = true
  void nextTick(() => {
    if (!pickerOpen.value) return
    const pop = popRef.value
    const r = anchorRef.value?.getBoundingClientRect()
    if (!pop || !r) {
      // 拿不到参照时退回原位直接显示
      if (popStyle.value.visibility) popStyle.value = { ...popStyle.value, visibility: '' }
      return
    }
    const GAP = 4      // 弹层与胶囊的间距
    const MARGIN = 8   // 距窗口边缘的安全距离
    const h = pop.offsetHeight
    const spaceBelow = window.innerHeight - r.bottom - GAP
    const spaceAbove = r.top - GAP
    let top: number
    if (spaceBelow >= h + MARGIN) {
      top = r.bottom + GAP                                   // 下方放得下：照旧向下
    } else if (spaceAbove >= h + MARGIN) {
      top = r.top - h - GAP                                  // 下方不够、上方够：上浮（状态栏场景）
    } else if (spaceAbove >= spaceBelow) {
      top = Math.max(MARGIN, r.top - h - GAP)                // 两边都不够：取空间大的一侧并收口
    } else {
      top = Math.min(r.bottom + GAP, window.innerHeight - h - MARGIN)
    }
    popStyle.value = { left: popStyle.value.left, top: `${top}px`, width: popStyle.value.width }
  })
}

function onPick(val: string): void {
  pickerOpen.value = false
  emit('change', val)
}

// Esc 关闭
function onKey(e: KeyboardEvent): void {
  if (e.key === 'Escape' && pickerOpen.value) {
    e.preventDefault()
    e.stopPropagation()
    pickerOpen.value = false
  }
}
if (typeof document !== 'undefined') document.addEventListener('keydown', onKey, true)
onBeforeUnmount(() => {
  if (typeof document !== 'undefined') document.removeEventListener('keydown', onKey, true)
})
</script>

<style scoped>
.pkt-charset-badge {
    display: inline-block;
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 8px;
    line-height: 14px;
    color: #6f42c1;
    border: 1px solid #d3c4ef;
    background: #f5f1fc;
    flex-shrink: 0;
    font-family: Consolas, Monaco, monospace;
    white-space: nowrap;
}

/* 二进制：换个颜色，一眼能看出"这一侧是按字节直显的" */
.pkt-charset-badge.is-binary {
    color: #b45309;
    border-color: #f3d5a5;
    background: #fdf6e7;
}

/* Auto：弱化，表示"没有显式选择，按协议头/探测走" */
.pkt-charset-badge.is-auto {
    color: #7c8798;
    border-color: #dde3ea;
    background: #f6f8fa;
}

.pkt-charset-pick {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
}

.pkt-charset-badge.is-clickable {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    cursor: pointer;
    user-select: none;
    transition: background .12s, border-color .12s;
}

.pkt-charset-badge.is-clickable:hover,
.pkt-charset-badge.is-open {
    border-color: #b79ee0;
    background: #ece3fb;
}

.pkt-charset-caret {
    opacity: .65;
}

.pkt-charset-overlay {
    position: fixed;
    inset: 0;
    z-index: 10009;
}

.pkt-charset-pop {
    position: fixed;
    z-index: 10010;
    box-sizing: border-box;
    padding: 8px 10px 6px;
    background: var(--tss-panel, #fff);
    color: var(--tss-fg, #1f2937);
    border: 1px solid var(--tss-border, #d8dee9);
    border-radius: 6px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, .18);
    font-size: 12px;
}

.pkt-charset-pop-head {
    font-size: 12px;
    font-weight: 600;
    margin-bottom: 6px;
}

.pkt-charset-pop-hint {
    margin-top: 6px;
    font-size: 11px;
    line-height: 1.5;
    color: var(--tss-fg-dim, #8b95a5);
}
</style>
