<template>
  <div class="fcv-root" :class="{ compact }">
    <!-- 主链：应用 › 语言 › 服务器（识别不出时显示占位）。
         2026-11-22 渲染结构修复：箭头改为**预展开的扁平列表**（v-for 内不再有条件元素）——
         旧写法 `<template v-for :key>` 内嵌 `<span v-if>` 箭头在列表更新重渲染时触发
         Vue 3.5 patchBlockChildren 的 el.__vnode on null 崩溃（编辑任务弹窗必崩），见 CLAUDE.md 3.1120。 -->
    <div v-if="main.length" class="fcv-main">
      <span v-for="it in mainItems" :key="it.key" :class="it.cls" :title="it.title">{{ it.text }}</span>
    </div>
    <div v-else class="fcv-empty">{{ emptyText }}</div>
    <!-- 徽章：os/waf/cdn/device -->
    <div v-if="badges.length" class="fcv-badges">
      <span v-for="b in badges" :key="b.dim" class="fcv-badge" :class="'fcv-badge-' + b.dim"
        :title="badgeTitle(b)">
        {{ badgeLabel(b.dim) }}: {{ segNames(b) }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

/**
 * FingerChainView —— 指纹技术栈链路展示（2026-10-24）。
 *
 * 三处复用：指纹识别结果列表 / 新建Web任务编辑态画像卡 / 扫描结果域名详情弹窗。
 * 输入口径：分段数组（dim + 显示名列表），顺序由调用方给
 * （主链 app›lang›server，徽章 os/waf/cdn/device）。
 */
export interface FingerChainSeg {
  dim: string
  names: string[]
}

const props = withDefaults(defineProps<{
  main?: FingerChainSeg[]
  badges?: FingerChainSeg[]
  compact?: boolean
  emptyText?: string
}>(), {
  main: () => [],
  badges: () => [],
  compact: false,
  emptyText: '',
})

const { t, locale } = useI18n()

// 2026-12-16 修复：`Cannot read properties of undefined (reading 'join')`（FingerChainView.vue:66）。
// 调用方（控制器 / 扫描结果画像）可能传 `MainChain: [{Dim, Names: null}]` 这种空 Names，
// 或 names 不是数组（字符串/对象）——旧实现直接 `seg.names.join(' / ')` 在 computed 里抛错，
// 让整个组件渲染中断（并被 Vue 打印 uncaught in promise）。这里统一清洗成字符串数组。
function normalizeNames(v: unknown): string[] {
  if (Array.isArray(v)) {
    return v
      .map((x) => (x === null || x === undefined) ? '' : String(x).trim())
      .filter((s) => s !== '')
  }
  if (typeof v === 'string') {
    const s = v.trim()
    return s ? [s] : []
  }
  return []
}

function segNames(seg: FingerChainSeg | null | undefined): string {
  if (!seg) return ''
  return normalizeNames((seg as any).names).join(' / ')
}

const main = computed(() => (Array.isArray(props.main) ? props.main : []).filter((s) => !!s))
const badges = computed(() => (Array.isArray(props.badges) ? props.badges : []).filter((s) => !!s))

// 主链扁平渲染项：分段与箭头都预展开成普通 span（v-for 内无任何条件渲染，
// 规避 Vue 3.5 template-v-for 内嵌 v-if 的块树错位崩溃）
interface MainItem { key: string; cls: string; text: string; title: string }
const mainItems = computed<MainItem[]>(() => {
  const items: MainItem[] = []
  main.value.forEach((seg, si) => {
    const dim = String((seg as any).dim || '')
    if (si > 0) {
      items.push({ key: 'arrow-' + si, cls: 'fcv-arrow', text: '›', title: '' })
    }
    items.push({
      key: 'seg-' + si + '-' + dim,
      cls: 'fcv-seg fcv-dim-' + dim,
      text: segNames(seg),
      title: '',
    })
  })
  return items
})

const DIM_KEYS: Record<string, string> = {
  app: 'Fingerprint.Dim.App', lang: 'Fingerprint.Dim.Lang', server: 'Fingerprint.Dim.Server',
  os: 'Fingerprint.Dim.Os', waf: 'Fingerprint.Dim.Waf', cdn: 'Fingerprint.Dim.Cdn',
  device: 'Fingerprint.Dim.Device',
}

function badgeLabel(dim: string): string {
  return t(DIM_KEYS[dim] || 'Fingerprint.Dim.App')
}
function badgeTitle(b: FingerChainSeg): string {
  return badgeLabel(b.dim)
}
void locale
</script>

<style scoped>
.fcv-root { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.fcv-main { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; font-weight: 600; font-size: 14px; line-height: 1.4; }
.fcv-root.compact .fcv-main { font-size: 12.5px; font-weight: 600; }
.fcv-arrow { color: var(--tss-fg-dim); font-weight: 700; }
.fcv-seg { padding: 1px 8px; border-radius: 6px; background: var(--fcv-app-bg, #e8f0fe); color: var(--fcv-app-fg, #1a55b0); }
.fcv-seg.fcv-dim-lang { background: var(--fcv-lang-bg, #e8f7ee); color: var(--fcv-lang-fg, #1c7c33); }
.fcv-seg.fcv-dim-server { background: var(--fcv-server-bg, #fdeee0); color: var(--fcv-server-fg, #a05a1a); }
.fcv-empty { font-size: 12.5px; color: var(--tss-fg-dim); }
.fcv-badges { display: flex; flex-wrap: wrap; gap: 4px; }
.fcv-badge { font-size: 11.5px; padding: 1px 8px; border-radius: 10px; background: var(--tss-hover); color: var(--tss-fg-dim); }
.fcv-badge.fcv-badge-os { background: #eaf7ee; color: #1c7c33; }
.fcv-badge.fcv-badge-waf { background: #fdeaea; color: #a93226; }
.fcv-badge.fcv-badge-cdn { background: #e8f4fd; color: #1a5276; }
.fcv-badge.fcv-badge-device { background: #f3ecfb; color: #6c3483; }
.fcv-root.compact .fcv-badge { font-size: 11px; }
</style>
