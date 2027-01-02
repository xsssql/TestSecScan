<!--
  主题中心插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
  2026-09-27 重构为「真正的主题插件」：
  - 本插件**携带主题数据**（src/theme.css：暗夜蓝配色，根选择器 html[data-theme='midnight-blue']）；
  - 挂载时通过 tss.theme.register 注册到宿主，宿主动态注入 CSS——**不需要修改任何内置程序**；
  - 主题列表来自 tss.theme.list()（含内置 light/dark 与其它插件注册的主题），点击即激活；
  - 第三方开发者做「科技蓝」等新主题：复制本插件工程，替换 theme.css 的配色与主题名即可。
-->
<template>
  <div class="thm-root" :class="{ 'thm-dark': current === 'dark' }">
    <!-- 顶部标题栏 -->
    <header class="thm-hero">
      <div class="thm-hero-icon">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a9 9 0 0 0 9 9 9 9 0 1 1-9-9z"/></svg>
      </div>
      <div>
        <div class="thm-hero-title">{{ i18n.title }}</div>
        <div class="thm-hero-sub">{{ i18n.subtitle }}</div>
      </div>
      <span class="thm-spacer"></span>
      <span class="thm-mode-chip" :class="{ dark: current !== 'light' }">{{ currentLabel }}</span>
    </header>

    <!-- 主题列表（内置 + 全部插件注册的，动态渲染） -->
    <section class="thm-cards">
      <div
          v-for="t in themes"
          :key="t.name"
          class="thm-card"
          :class="{ active: current === t.name, 'thm-card--dark': t.base === 'dark' }"
          @click="apply(t.name)"
      >
        <div class="thm-preview" :class="t.base === 'dark' ? 'thm-preview--dark' : 'thm-preview--light'">
          <div class="tp-side"></div>
          <div class="tp-main">
            <div class="tp-head"></div>
            <div class="tp-stat"></div>
            <div class="tp-stat tp-stat--2"></div>
            <div class="tp-lines"><span></span><span></span><span style="width:55%"></span></div>
          </div>
        </div>
        <div class="thm-card-body">
          <div class="thm-card-title">{{ t.label }}</div>
          <div class="thm-card-desc">
            {{ t.builtin ? i18n.builtinDesc : i18n.pluginDesc.replace('{plugin}', t.pluginId || '') }}
          </div>
        </div>
        <div v-if="current === t.name" class="thm-badge">{{ i18n.inUse }}</div>
      </div>
    </section>

    <!-- 本插件携带的主题色板（暗夜蓝） -->
    <section class="thm-palette">
      <div class="thm-palette-title">{{ i18n.paletteTitle }}</div>
      <div class="thm-swatches">
        <div v-for="c in palette" :key="c.hex" class="thm-swatch">
          <span class="thm-swatch-color" :style="{ background: c.hex }"></span>
          <span class="thm-swatch-name">{{ locale === 'en' ? c.nameEn : c.nameCn }}</span>
          <span class="thm-swatch-hex">{{ c.hex }}</span>
        </div>
      </div>
    </section>

    <!-- 说明 -->
    <section class="thm-note">{{ i18n.note }}
      <code>系统总览 → 右上角</code> {{ i18n.noteShortcut }}
      <br>{{ i18n.devNote }}
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { sdk, type TssSdk } from './tss'
import THEME_CSS from './theme.css?raw'

// ── 多语言（宿主 ?lang= 注入，词典内嵌） ────────────────────────
const locale = ref('cn')
try {
  const m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/)
  if (m) locale.value = m[1]
} catch { /* 默认 cn */ }

const I18N = {
  cn: {
    title: '主题中心', subtitle: '为整个 GUI 切换配色主题——本插件携带「暗夜蓝」，第三方可照此做出更多主题',
    inUse: '使用中',
    builtinDesc: '内置主题', pluginDesc: '来自插件 {plugin}',
    paletteTitle: '「暗夜蓝」主题色板（本插件携带）',
    note: '切换立即对整个 GUI 生效并自动记住；也可以随时在',
    noteShortcut: '的右上角快捷循环切换。',
    devNote: '第三方开发者：复制本插件工程，替换 theme.css 配色与主题名，即可发布「科技蓝」等新主题，无需修改任何内置程序。',
  },
  en: {
    title: 'Theme Center', subtitle: 'Switch GUI color themes — this plugin ships "Midnight Blue"; third parties can ship more',
    inUse: 'In use',
    builtinDesc: 'Built-in theme', pluginDesc: 'From plugin {plugin}',
    paletteTitle: '"Midnight Blue" palette (carried by this plugin)',
    note: 'Changes apply to the whole GUI instantly and are remembered. You can also toggle from',
    noteShortcut: 'top-right corner.',
    devNote: 'Third-party devs: copy this plugin project, replace theme.css colors and the theme name to ship "Tech Blue" etc. — no built-in code changes needed.',
  },
} as const
const i18n = computed(() => I18N[locale.value === 'en' ? 'en' : 'cn'])

// ── 主题数据 ───────────────────────────────────────────────────
// 本插件携带的主题：暗夜蓝（css 在 src/theme.css，根选择器 html[data-theme='midnight-blue']）
const THEME_NAME = 'midnight-blue'
const THEME_LABEL = locale.value === 'en' ? 'Midnight Blue' : '暗夜蓝'

const themes = ref<Array<{ name: string; label: string; base: string; builtin: boolean; pluginId?: string }>>([])
const current = ref('light')
let sdkRef: TssSdk | null = null
let offTheme: (() => void) | null = null

const currentLabel = computed(() => {
  const t = themes.value.find((x) => x.name === current.value)
  return t ? t.label : current.value
})

// 暗夜蓝色板（与 theme.css 关键取值一致）
const palette = [
  { hex: '#05070d', nameCn: '页面背景', nameEn: 'Page background' },
  { hex: '#0a0f1a', nameCn: '面板底色', nameEn: 'Panel' },
  { hex: '#101828', nameCn: '卡片/浮层', nameEn: 'Card / overlay' },
  { hex: '#1b2436', nameCn: '边框', nameEn: 'Border' },
  { hex: '#d9e2ef', nameCn: '正文文字', nameEn: 'Body text' },
  { hex: '#0ea5e9', nameCn: '主色（青蓝）', nameEn: 'Primary (cyan-blue)' },
]

async function refreshList(): Promise<void> {
  try {
    themes.value = await sdkRef!.theme.list()
  } catch { /* 忽略 */ }
}

async function apply(name: string): Promise<void> {
  try {
    const r = await sdkRef!.theme.activate(name)
    current.value = r.name
  } catch (e: any) {
    console.error('[theme-dark] 切换失败:', e?.message || e)
  }
}

// ── 初始化：注册本插件主题 + 订阅变化 ──────────────────────────
onMounted(async () => {
  sdkRef = sdk()
  try {
    // 携带的主题注册到宿主（幂等；宿主注入 CSS，激活即全局生效）
    await sdkRef.theme.register({ name: THEME_NAME, label: THEME_LABEL, base: 'dark', css: THEME_CSS })
  } catch (e: any) {
    console.error('[theme-dark] 主题注册失败:', e?.message || e)
  }
  await refreshList()
  try {
    // 当前主题名（2026-09-27 起 getMode 返回真实明暗模式，主题名改走 getCurrent）
    current.value = ((await sdkRef.theme.getCurrent() as any).name) || 'light'
  } catch { /* 默认 */ }
  // 宿主任意位置切换时本页实时同步
  offTheme = sdkRef.theme.onChange(() => {
    refreshList()
    sdkRef.theme.getCurrent().then((r: any) => { current.value = r.name }).catch(() => {})
  })
})
onUnmounted(() => { if (offTheme) offTheme() })
</script>

<style scoped>
.thm-root { min-height: 100%; padding: 16px 18px; box-sizing: border-box; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; }

.thm-hero { display: flex; align-items: center; gap: 12px; margin-bottom: 18px; }
.thm-hero-icon { width: 40px; height: 40px; border-radius: 10px; display: flex; align-items: center; justify-content: center;
  background: linear-gradient(135deg, #0ea5e9, #0369a1); box-shadow: 0 4px 14px rgba(14, 165, 233, .3); }
.thm-hero-title { font-size: 17px; font-weight: 700; color: #0f172a; }
.thm-hero-sub { font-size: 12.5px; color: #94a3b8; }
.thm-spacer { flex: 1 1 auto; }
.thm-mode-chip { font-size: 12px; font-weight: 600; padding: 4px 12px; border-radius: 999px;
  background: #f1f5f9; color: #475569; border: 1px solid #e2e8f0; }
.thm-mode-chip.dark { background: #1e293b; color: #7dd3fc; border-color: #334155; }

/* 模式选择卡：迷你 UI 缩略图预览 */
.thm-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px; margin-bottom: 16px; }
.thm-card { position: relative; border: 2px solid #e2e8f0; border-radius: 14px; overflow: hidden;
  cursor: pointer; transition: all .18s; background: #fff; }
.thm-card:hover { transform: translateY(-2px); box-shadow: 0 8px 22px rgba(15, 23, 42, .12); }
.thm-card.active { border-color: #0ea5e9; box-shadow: 0 8px 24px rgba(14, 165, 233, .25); }

/* 缩略预览：白天 */
.thm-preview { height: 120px; display: flex; overflow: hidden; }
.thm-preview--light { background: #f1f5f9; }
.thm-preview--light .tp-side { background: #ffffff; border-right: 1px solid #e2e8f0; }
.thm-preview--light .tp-head { background: linear-gradient(135deg, #0b3d6b, #17a2b8); }
.thm-preview--light .tp-stat { background: #ffffff; border: 1px solid #e2e8f0; }
.thm-preview--light .tp-lines span { background: #e2e8f0; }

/* 缩略预览：黑夜 */
.thm-preview--dark { background: #05070d; }
.thm-preview--dark .tp-side { background: #070b14; border-right: 1px solid #1b2436; }
.thm-preview--dark .tp-head { background: linear-gradient(135deg, #060b16, #082033); }
.thm-preview--dark .tp-stat { background: #101828; border: 1px solid #1b2436; }
.thm-preview--dark .tp-lines span { background: #1b2436; }

.tp-side { width: 34px; flex-shrink: 0; }
.tp-main { flex: 1; padding: 8px; display: flex; flex-direction: column; gap: 6px; }
.tp-head { height: 16px; border-radius: 4px; }
.tp-stat { height: 26px; border-radius: 5px; }
.tp-stat--2 { width: 70%; }
.tp-lines { display: flex; flex-direction: column; gap: 4px; }
.tp-lines span { height: 5px; border-radius: 3px; display: block; }

.thm-card-body { padding: 10px 14px 12px; }
.thm-card-title { font-size: 14px; font-weight: 700; color: #0f172a; }
.thm-card-desc { font-size: 12px; color: #94a3b8; margin-top: 3px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.thm-badge { position: absolute; top: 10px; right: 10px; font-size: 11px; font-weight: 600;
  padding: 2px 10px; border-radius: 999px; background: #0ea5e9; color: #fff; box-shadow: 0 2px 8px rgba(14, 165, 233, .4); }

/* 色板 */
.thm-palette { border: 1px solid #e2e8f0; border-radius: 12px; padding: 12px 14px; background: #fff; margin-bottom: 14px; }
.thm-palette-title { font-size: 13px; font-weight: 700; color: #334155; margin-bottom: 10px; }
.thm-swatches { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 10px; }
.thm-swatch { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border: 1px solid #eef2f7; border-radius: 8px; }
.thm-swatch-color { width: 26px; height: 26px; border-radius: 6px; border: 1px solid rgba(0,0,0,.08); flex-shrink: 0; }
.thm-swatch-name { font-size: 11.5px; color: #475569; }
.thm-swatch-hex { font-size: 10.5px; color: #94a3b8; font-family: Consolas, Menlo, monospace; }

.thm-note { font-size: 12.5px; color: #64748b; line-height: 1.8; }
.thm-note code { font-size: 11.5px; background: #f1f5f9; border: 1px solid #e2e8f0; border-radius: 5px; padding: 1px 6px; color: #1d4ed8; }

/* ── 夜间模式自适配（2026-09-27）──────────────────────────────
   html[data-tss-mode] 由宿主 SDK 维护（当前主题 base=dark 时为 dark，
   含内置 dark 与「暗夜蓝」等插件暗色主题）。原来只有 .thm-dark 绑定
   却没有任何对应样式，且内置 dark 之外的暗色主题也判不到 → 夜间整页白底。 */
html[data-tss-mode="dark"] .thm-root { background: var(--tss-bg, #05070d); color: #d9e2ef; }
html[data-tss-mode="dark"] .thm-hero-title { color: #e2e8f0; }
html[data-tss-mode="dark"] .thm-hero-sub { color: #8fa0b8; }
html[data-tss-mode="dark"] .thm-mode-chip { background: #16203a; color: #a9b8cf; border-color: #2a3854; }
html[data-tss-mode="dark"] .thm-mode-chip.dark { background: #0c2233; color: #7dd3fc; border-color: #155e75; }
html[data-tss-mode="dark"] .thm-card { background: #101828; border-color: #1b2436; }
html[data-tss-mode="dark"] .thm-card:hover { box-shadow: 0 8px 22px rgba(0, 0, 0, .45); }
html[data-tss-mode="dark"] .thm-card.active { border-color: #0ea5e9; }
html[data-tss-mode="dark"] .thm-card-title { color: #e0f2fe; }
html[data-tss-mode="dark"] .thm-card-desc { color: #7189a8; }
html[data-tss-mode="dark"] .thm-palette { background: #0a0f1a; border-color: #1b2436; }
html[data-tss-mode="dark"] .thm-palette-title { color: #c9d6e8; }
html[data-tss-mode="dark"] .thm-swatch { border-color: #16203a; }
html[data-tss-mode="dark"] .thm-swatch-name { color: #a9b8cf; }
html[data-tss-mode="dark"] .thm-swatch-hex { color: #5b6b8c; }
html[data-tss-mode="dark"] .thm-note { color: #8fa0b8; }
html[data-tss-mode="dark"] .thm-note code { background: #16203a; border-color: #2a3854; color: #7dd3fc; }
</style>
