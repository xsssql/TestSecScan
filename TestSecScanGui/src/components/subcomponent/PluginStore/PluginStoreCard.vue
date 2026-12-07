<template>
  <!-- 插件卡片（插件商店 / 我的插件 两页签共用，2026-09-26 重构；2026-09-28 配合左右分栏调整）：
       交互约定：**单击 = 在右侧详情面板预览该插件**（不再落勾），**双击 = 编辑（已下载）/ 详情（未下载）**。
       勾选改由左侧自绘勾选框单独承担（点击勾选框触发 toggle-select，@click.stop 不会冒泡成预览），
       这样"多选"与"看详情"两个高频动作互不干扰。 -->
  <div class="ps-card" :class="{ 'ps-card-selected': selected, 'ps-card-active': active }" @click="onCardClick">
    <!-- 头部：勾选框 + 插件图标 + 名称（2026-10-12 用户反馈：图标要在**名称之前**，
         此前图标是吊在名称右侧的水印 ⇒ 一眼看不出哪个图标对应哪个名字）。
         勾选框仍留在最左（全局"多选用左侧勾选框"的约定，商店页与本页一致）。 -->
    <div class="ps-card-head">
      <span class="ps-check" :class="{ 'ps-check-on': selected }" :title="$t('common.selectAll')" @click.stop>
        <input type="checkbox" :checked="selected" :aria-label="title" @change="emit('toggle-select', item)">
        <svg class="ps-check-mark" viewBox="0 0 16 16" width="12" height="12">
          <path d="M3 8.5L6.5 12L13 4.5" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>
        </svg>
      </span>
      <div class="ps-card-watermark" v-html="icon"></div>
      <div class="ps-card-title" :title="title">{{ title }}</div>
    </div>

    <!-- 徽标行（独立一行，绝不遮挡名称）：下载状态 / 签名状态 / 语言 / 安装目标 / VIP / 等级 -->
    <div class="ps-card-badges">
      <span class="ps-badge" :class="downloaded ? 'ps-badge-yes' : 'ps-badge-no'">
        <span class="ps-badge-dot"></span>{{ downloaded ? $t('common.downloaded') : $t('common.notDownloaded') }}
      </span>
      <span v-if="installed" class="ps-badge ps-badge-installed">{{ $t('PluginStore.Status.Installed') }}</span>
      <!-- 启用状态胶囊（2026-09-26）：已安装的插件显示 已启用/已停用 -->
      <span v-if="enabledState" class="ps-badge" :class="enabledState === 'on' ? 'ps-badge-yes' : 'ps-badge-disabled'">
        {{ enabledState === 'on' ? $t('common.enabledState') : $t('common.disabledStateShort') }}
      </span>
      <!-- 签名三态（2026-11-07）：已签名=蓝 / 未签名=琥珀（title 说明安装需先签名）/
           签名错误=红（签名与内容不匹配，必须重签——防止恶意插件被直接加载） -->
      <span v-if="signState === 'ok'" class="ps-badge ps-badge-yes">{{ $t('PluginStore.Status.Signed') }}</span>
      <span v-else-if="signState === 'none'" class="ps-badge ps-badge-warn" :title="$t('PluginStore.Hint.UnsignedTip')">{{ $t('VulnWasm.Status.UnsignedShort') }}</span>
      <span v-else-if="signState === 'mismatch'" class="ps-badge ps-badge-mismatch" :title="$t('PluginStore.Hint.SignMismatchTip')">{{ $t('PluginStore.Status.SignMismatch') }}</span>
      <span v-if="vip" class="ps-badge ps-badge-vip">VIP</span>
      <span v-if="level" class="ps-badge ps-badge-level">{{ level }}</span>
    </div>

    <div class="ps-card-desc" :title="description">{{ description || $t('common.noDescription') }}</div>

    <!-- 操作按钮（常显，小号；双击卡片也可进入） -->
    <div class="ps-card-actions">
      <button class="ps-act-btn" @click.stop="emit('open-detail', item)">{{ $t('PocStore.Action.Detail') }}</button>
      <!-- 2026-11-02：下载成功后此前只有「编辑」入口，安装藏在右键菜单里（用户报"根本没有安装功能"）。
           已下载的插件常显「安装」按钮，一键按 installTargets 分发到 GUI/扫描节点/AiAgent。 -->
      <button v-if="downloaded" class="ps-act-btn ps-act-install" @click.stop="emit('install', item)">{{ $t('PluginStore.Action.InstallToGui') }}</button>
      <button v-if="downloaded" class="ps-act-btn ps-act-edit" @click.stop="emit('edit', item)">{{ $t('common.edit') }}</button>
      <button v-else class="ps-act-btn ps-act-dl" @click.stop="emit('download', item)">{{ $t('common.download') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
// 插件商店卡片：插件商店 / 我的插件 两页签共用同一套 UI。
// 2026-09-26 重构（用户反馈）：① 「已下载」徽标不再盖住名称（移入独立徽标行）；
// ② 勾选框自绘美化（选中态卡片高亮）；③ 单击=切换勾选、双击=编辑/详情。
// 2026-09-28（左右分栏）：单击改为「在右侧详情面板预览」（emit preview），不再落勾；
// 勾选只由勾选框触发。active 表示当前正在右侧面板展示的插件。
import { computed } from 'vue'
import '@/components/subcomponent/PluginStore/PluginStore.css'


const { t, locale } = useI18n()
const props = withDefaults(defineProps<{ item: any; selected: boolean; downloaded: boolean; installed?: boolean; enabledState?: 'on' | 'off' | ''; signState?: string; active?: boolean }>(), {
  installed: false,
  enabledState: '',
  signState: '',
  active: false,
})
const emit = defineEmits<{
  (e: 'toggle-select', item: any): void
  (e: 'open-detail', item: any): void
  (e: 'preview', item: any): void
  (e: 'edit', item: any): void
  (e: 'download', item: any): void
  (e: 'install', item: any): void
}>()

// 多语言名称：优先当前语言，缺失回退 cn 再回退顶层 name/uuid（语言键与 i18n locale 一致：cn/en）
// 2026-09-29：locale 改用 useI18n 的响应式 ref（此前 window.__PS_LOCALE__ 非响应式，切语言后
// computed 缓存不失效、卡片名一直停留在切换前的语言）；语言块走 langBlockOf 兼容旧控制器
// 的字符串值格式（本地独有插件恒显示中文名的根因，见 PluginStorePanel.langBlockOf）
const title = computed(() => {
  const item = props.item || {}
  const langs = langBlockOf(item)
  const pick = langs[String(locale.value || 'cn')] || langs.cn || Object.values(langs)[0] || {}
  return pick.name || item.name || item.uuid || t('common.unnamedPlugin')
})

const description = computed(() => {
  const item = props.item || {}
  const langs = langBlockOf(item)
  const pick = langs[String(locale.value || 'cn')] || langs.cn || Object.values(langs)[0] || {}
  return pick.description || item.description || ''
})

// 语言块归一化（与 PluginStorePanel.langBlockOf 同构；组件间不共享实例，各自持有）
function langBlockOf(item: any): Record<string, any> {
  const langs = safeJson(item?.languages, {})
  const out: Record<string, any> = {}
  for (const [k, v] of Object.entries(langs || {})) {
    const parsed = safeJson(v, v)
    out[k] = parsed && typeof parsed === 'object' ? parsed : {}
  }
  return out
}

const vip = computed(() => Number(props.item?.vip) === 1)
const level = computed(() => props.item?.vulnLevel || props.item?.level || '')
const icon = computed(() => getPluginIcon(props.item?.uuid || ''))

// ── 单击=右侧详情面板预览 / 双击=编辑(已下载)或详情弹窗(未下载) ──
// 双击表现为两次 click + 一次 dblclick；这里用 220ms 定时器合并：
// 第一次 click 延迟执行预览，220ms 内来了第二次 click 则取消预览并直接执行双击动作
// （避免"预览闪一下又跳编辑"）。勾选已改由勾选框单独触发，不再参与单双击合并。
let clickTimer: ReturnType<typeof setTimeout> | null = null
function onCardClick(): void {
  if (clickTimer !== null) {
    clearTimeout(clickTimer)
    clickTimer = null
    if (props.downloaded) emit('edit', props.item)
    else emit('open-detail', props.item)
    return
  }
  const item = props.item
  clickTimer = setTimeout(() => {
    clickTimer = null
    emit('preview', item)
  }, 220)
}

// JSON 安全解析：解析失败返回兜底值
function safeJson(raw: any, fallback: any): any {
  if (!raw) return fallback
  if (typeof raw !== 'string') return raw
  try { return JSON.parse(raw) } catch { return fallback }
}

// 插件图标池：8 个安全主题 SVG 水印，按 uuid 哈希稳定取一个
const iconPool = [
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><circle cx="50" cy="50" r="30" stroke="#38bdf8" stroke-width="2" stroke-dasharray="4 4"/><circle cx="50" cy="50" r="16" stroke="#6366f1" stroke-width="2"/><path d="M50 15v14M50 71v14M15 50h14M71 50h14" stroke="#0ea5e9" stroke-width="2"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M50 20C65 20 75 16 75 16V84C75 84 65 80 50 80C35 80 25 84 25 84V16C25 16 35 20 50 20Z" stroke="#a855f7" stroke-width="2"/><path d="M42 48l6 6 12-12" stroke="#10b981" stroke-width="3" stroke-linecap="round"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><rect x="20" y="30" width="60" height="46" rx="5" fill="#1e293b" stroke="#eab308" stroke-width="2"/><path d="M30 42h40M30 52h40M30 62h24" stroke="#eab308" stroke-width="1.5"/><circle cx="68" cy="64" r="10" stroke="#ef4444" stroke-width="1.5"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M50 15L80 35v30L50 85L20 65V35Z" stroke="#06b6d4" stroke-width="2"/><circle cx="50" cy="50" r="12" stroke="#06b6d4" stroke-width="1.5"/><path d="M38 38l24 24M38 62l24-24" stroke="#06b6d4" opacity=".4"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M25 75L50 25l25 50Z" stroke="#f59e0b" stroke-width="2" stroke-linejoin="round"/><circle cx="50" cy="48" r="6" fill="#f59e0b"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><circle cx="50" cy="50" r="30" stroke="#10b981" stroke-width="2"/><path d="M50 20L38 44h24Z" fill="#10b981"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M30 25h40v50H30z" stroke="#64748b" stroke-width="1.5"/><circle cx="50" cy="42" r="8" stroke="#6366f1" stroke-width="2"/><path d="M38 65c0-6 5-10 12-10s12 4 12 10" stroke="#6366f1" stroke-width="2"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><rect x="22" y="22" width="56" height="56" rx="5" stroke="#ec4899" stroke-width="2"/><path d="M40 22v56M22 45h56" stroke="#ec4899" opacity=".45"/><circle cx="40" cy="45" r="4" fill="#ef4444"/></svg>'
]

// 简单字符串哈希：保证同一 uuid 始终取同一图标，避免渲染抖动
function getPluginIcon(uuid: string): string {
  let h = 0
  for (let i = 0; i < uuid.length; i++) h = (h * 31 + uuid.charCodeAt(i)) >>> 0
  return iconPool[h % iconPool.length]
}
</script>
