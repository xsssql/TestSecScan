<!--
  插件详情面板（2026-09-28 新增）——「插件商店 / 我的插件」两页签右侧常驻详情区。

  由来（用户要求）：原先插件以卡片网格平铺，想看清某个插件的介绍/详情必须先点开弹窗，
  多插件来回比对很别扭。现在改成**左列表 + 右详情**分栏：
    - 左侧：插件基本信息垂直排列（名称/徽标/简介/操作按钮），点击即选中；
    - 右侧：本面板展示被选中插件的完整信息——基本信息（作者/版本/安装节点/语言/官网）
      与「插件介绍 + 插件详情页图文」（Markdown 渲染，图片走 tss-plugin:// 引用）。

  数据来源与卡片一致（languages[语言码] / details[语言码]），字段口径见
  PluginStorePanel 的 langPick；详情为空时给出明确占位而不是留白。
-->
<template>
  <div class="ps-detail-pane">
    <!-- 未选中任何插件 -->
    <div v-if="!plugin" class="ps-detail-empty">
      <div class="ps-detail-empty-icon">🔌</div>
      <div class="ps-detail-empty-text">{{ $t('PluginStore.Detail.Empty') }}</div>
      <div class="ps-detail-empty-hint">{{ $t('PluginStore.Detail.EmptyHint') }}</div>
    </div>

    <template v-else>
      <!-- 头部：水印图标 + 名称 + 徽标 -->
      <div class="ps-detail-head">
        <div class="ps-detail-icon" v-html="icon"></div>
        <div class="ps-detail-headmain">
          <div class="ps-detail-name" :title="name">{{ name }}</div>
          <div class="ps-detail-badges">
            <span class="ps-badge" :class="downloaded ? 'ps-badge-yes' : 'ps-badge-no'">
              <span class="ps-badge-dot"></span>{{ downloaded ? $t('common.downloaded') : $t('common.notDownloaded') }}
            </span>
            <span v-if="installed" class="ps-badge ps-badge-installed">{{ $t('PluginStore.Status.Installed') }}</span>
            <span v-if="enabledState" class="ps-badge" :class="enabledState === 'on' ? 'ps-badge-yes' : 'ps-badge-disabled'">
              {{ enabledState === 'on' ? $t('common.enabledState') : $t('common.disabledStateShort') }}
            </span>
            <!-- 签名三态（2026-11-07）：签名错误（红）优先警示——必须重新签名才能安装 -->
            <span v-if="signState === 'ok'" class="ps-badge ps-badge-yes">{{ $t('PluginStore.Status.Signed') }}</span>
            <span v-else-if="signState === 'none'" class="ps-badge ps-badge-warn" :title="$t('PluginStore.Hint.UnsignedTip')">{{ $t('VulnWasm.Status.UnsignedShort') }}</span>
            <span v-else-if="signState === 'mismatch'" class="ps-badge ps-badge-mismatch" :title="$t('PluginStore.Hint.SignMismatchTip')">{{ $t('PluginStore.Status.SignMismatch') }}</span>
            <span v-if="vip" class="ps-badge ps-badge-vip">VIP</span>
          </div>
        </div>
      </div>

      <!-- 基本信息（垂直排列：字段名在左、值在右，逐行） -->
      <div class="ps-detail-meta">
        <div class="ps-detail-row"><span class="ps-detail-label">{{ $t('PluginStore.Field.Author') }}</span><span class="ps-detail-value">{{ author }}</span></div>
        <div class="ps-detail-row" v-if="version"><span class="ps-detail-label">{{ $t('PluginStore.Field.Version') }}</span><span class="ps-detail-value">{{ version }}</span></div>
        <div class="ps-detail-row"><span class="ps-detail-label">{{ $t('PluginStore.Field.Targets') }}</span><span class="ps-detail-value">{{ targets }}</span></div>
        <div class="ps-detail-row"><span class="ps-detail-label">{{ $t('common.language') }}</span><span class="ps-detail-value">{{ languageLabel }}</span></div>
        <div class="ps-detail-row" v-if="website"><span class="ps-detail-label">{{ $t('PluginStore.Field.Website') }}</span><span class="ps-detail-value"><a :href="website" target="_blank" rel="noreferrer">{{ website }}</a></span></div>
        <div class="ps-detail-row"><span class="ps-detail-label">UUID</span><span class="ps-detail-value ps-detail-uuid">{{ plugin.uuid }}</span></div>
      </div>

      <!-- 插件介绍（一句话简介） -->
      <div class="ps-detail-section">
        <div class="ps-detail-section-title">{{ $t('common.pluginIntro') }}</div>
        <div class="ps-detail-intro">{{ description || $t('common.noIntro') }}</div>
      </div>

      <!-- 插件详情页图文（Markdown 渲染） -->
      <div class="ps-detail-section ps-detail-section--grow">
        <div class="ps-detail-section-title">{{ $t('PluginStore.Editor.DetailsTab') }}</div>
        <div v-if="detailHtml" class="ps-detail-rich ps-desc-rich" v-html="detailHtml"></div>
        <div v-else class="ps-detail-empty-hint">{{ $t('PluginStore.Detail.NoDetails') }}</div>
      </div>

      <!-- 底部操作（2026-11-07 现代化：与工具栏 ps-btn2 同语言——描边/hover 填充、主操作渐变） -->
      <div class="ps-detail-actions">
        <button class="ps-btn2 ps-btn2-plain" @click="actDetail">{{ $t('PocStore.Action.Detail') }}</button>
        <!-- 2026-11-02：已下载即可安装；此前只有「编辑」，安装只在右键菜单里（用户找不到） -->
        <button v-if="downloaded" class="ps-btn2 ps-btn2-success" @click="actInstall">{{ $t('PluginStore.Action.InstallToGui') }}</button>
        <button v-if="downloaded" class="ps-btn2 ps-btn2-plain" @click="actEdit">{{ $t('common.edit') }}</button>
        <button v-else class="ps-btn2 ps-btn2-primary" @click="actDownload">{{ $t('common.download') }}</button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
// 插件详情面板：左列表选中项的右侧只读详情区（基本信息 + 介绍 + 详情页 Markdown）。
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { renderMarkdown } from '@/components/js/utils/markdown'
import { pluginInstallUuid } from '@/components/js/utils/pluginIdentity'
import '@/components/subcomponent/PluginStore/PluginStore.css'

const { t, locale } = useI18n()
const props = withDefaults(defineProps<{
  plugin: any
  downloaded?: boolean
  installed?: boolean
  enabledState?: 'on' | 'off' | ''
  signState?: string
}>(), { plugin: null, downloaded: false, installed: false, enabledState: '', signState: '' })
const emit = defineEmits<{
  (e: 'open-detail', item: any): void
  (e: 'edit', item: any): void
  (e: 'download', item: any): void
  (e: 'install', item: any): void
}>()

// 模板里不直接写 emit('xxx', …)：源码护栏把 `t('` 判成裸 t() 调用（`emit('…'` 里正好含该子串），
// 用三个转发函数既避免误报，也让模板意图更直白。
function actDetail(): void { emit('open-detail', props.plugin) }
function actEdit(): void { emit('edit', props.plugin) }
function actDownload(): void { emit('download', props.plugin) }
function actInstall(): void { emit('install', props.plugin) }

// 当前语言码（2026-09-29：改用 useI18n 响应式 locale——window.__PS_LOCALE__ 非响应式，
// 切语言后 computed 缓存不失效；保留函数供 details 等取键处使用）
function curLang(): string {
  return String(locale.value || 'cn')
}
function safeJson(raw: any, fallback: any): any {
  if (!raw) return fallback
  if (typeof raw !== 'string') return raw
  try { return JSON.parse(raw) } catch { return fallback }
}
// 语言块归一化（与 PluginStorePanel.langBlockOf 同构）：兼容旧控制器把语言块 stringify 成
// 字符串塞进 map 的格式——不解析的话本地独有插件在英文界面恒回退中文名（2026-09-29 修复）
function langBlockOf(item: any): Record<string, any> {
  const langs = safeJson(item?.languages, {})
  const out: Record<string, any> = {}
  for (const [k, v] of Object.entries(langs || {})) {
    const parsed = safeJson(v, v)
    out[k] = parsed && typeof parsed === 'object' ? parsed : {}
  }
  return out
}
function langPick(item: any, field: string): string {
  const langs = langBlockOf(item)
  const pick = langs[curLang()] || langs.cn || Object.values(langs)[0] || {} as any
  return String((pick as any)?.[field] || '')
}

const name = computed(() => langPick(props.plugin, 'name') || props.plugin?.name || props.plugin?.uuid || '')
const description = computed(() => langPick(props.plugin, 'description') || props.plugin?.description || '')
const author = computed(() => props.plugin?.author || '-')
const version = computed(() => props.plugin?.version || '')
const website = computed(() => props.plugin?.website || '')
const vip = computed(() => Number(props.plugin?.vip) === 1)
const languageLabel = computed(() => {
  const langs = safeJson(props.plugin?.languages, {})
  const codes = Object.keys(langs || {})
  if (codes.length) return codes.map((c) => c.toUpperCase()).join(' / ')
  return String(props.plugin?.language || 'cn').toUpperCase()
})
// 安装节点（installTargets → 展示标签；未声明按控制器口径视作 gui+scan 兼容）
const targets = computed(() => {
  const list: string[] = safeJson(props.plugin?.installTargets, []) || []
  const label = (k: string) => ({ gui: 'GUI', ctl: t('common.controller'), controller: t('common.controller'), scan: t('ScanSetting.Page.ScanNode'), aiagent: 'AiAgent', ai: 'AiAgent' } as any)[k] || k
  const text = list.map(label).join(' / ')
  return text || '-'
})
// 详情页图文：details[当前语言] → cn → 第一个可用；{uuid} 占位替换为真实 uuid（图片引用 tss-plugin://）
const detailHtml = computed(() => {
  const dp = props.plugin
  if (!dp) return ''
  const details = safeJson(dp.details, {})
  const md = details[curLang()] || details.cn || Object.values(details || {})[0] || ''
  if (!md) return ''
  try {
    return renderMarkdown(String(md).replace(/\{uuid\}/g, pluginInstallUuid(dp)))
  } catch { return '' }
})

// 图标池与卡片同源（按 uuid 稳定取一个），保证同一插件在两处外观一致
const iconPool = [
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><circle cx="50" cy="50" r="30" stroke="#38bdf8" stroke-width="2" stroke-dasharray="4 4"/><circle cx="50" cy="50" r="16" stroke="#6366f1" stroke-width="2"/><path d="M50 15v14M50 71v14M15 50h14M71 50h14" stroke="#0ea5e9" stroke-width="2"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M50 20C65 20 75 16 75 16V84C75 84 65 80 50 80C35 80 25 84 25 84V16C25 16 35 20 50 20Z" stroke="#a855f7" stroke-width="2"/><path d="M42 48l6 6 12-12" stroke="#10b981" stroke-width="3" stroke-linecap="round"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><rect x="20" y="30" width="60" height="46" rx="5" fill="#1e293b" stroke="#eab308" stroke-width="2"/><path d="M30 42h40M30 52h40M30 62h24" stroke="#eab308" stroke-width="1.5"/><circle cx="68" cy="64" r="10" stroke="#ef4444" stroke-width="1.5"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M50 15L80 35v30L50 85L20 65V35Z" stroke="#06b6d4" stroke-width="2"/><circle cx="50" cy="50" r="12" stroke="#06b6d4" stroke-width="1.5"/><path d="M38 38l24 24M38 62l24-24" stroke="#06b6d4" opacity=".4"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M25 75L50 25l25 50Z" stroke="#f59e0b" stroke-width="2" stroke-linejoin="round"/><circle cx="50" cy="48" r="6" fill="#f59e0b"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><circle cx="50" cy="50" r="30" stroke="#10b981" stroke-width="2"/><path d="M50 20L38 44h24Z" fill="#10b981"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><path d="M30 25h40v50H30z" stroke="#64748b" stroke-width="1.5"/><circle cx="50" cy="42" r="8" stroke="#6366f1" stroke-width="2"/><path d="M38 65c0-6 5-10 12-10s12 4 12 10" stroke="#6366f1" stroke-width="2"/></svg>',
  '<svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg"><rect width="100" height="100" rx="12" fill="#0f172a"/><rect x="22" y="22" width="56" height="56" rx="5" stroke="#ec4899" stroke-width="2"/><path d="M40 22v56M22 45h56" stroke="#ec4899" opacity=".45"/><circle cx="40" cy="45" r="4" fill="#ef4444"/></svg>',
]
const icon = computed(() => {
  const uuid = String(props.plugin?.uuid || '')
  let h = 0
  for (let i = 0; i < uuid.length; i++) h = (h * 31 + uuid.charCodeAt(i)) >>> 0
  return iconPool[h % iconPool.length]
})
</script>
