<!--
  科技高级蓝主题插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
  由主题中心插件（plugin-theme-0001，暗夜蓝）复制改造而来——第三方开发者视角：
  - 本插件**携带主题数据**（src/theme.css：科技高级蓝配色 v2，根选择器 html[data-theme='tech-blue']）；
  - 挂载时通过 tss.theme.register 注册到宿主，宿主动态注入 CSS——**不需要修改任何内置程序**；
  - ★ 2026-09-28 修复「重启后主题被本插件顶掉」：**不再自动激活**本主题。
    根因：宿主的全部插件 iframe 在 GUI 启动时就已挂载（v-show），此前 onMounted 里
    `theme.activate(THEME_NAME)`（"后安装优先"）⇒ 每次启动都强切科技高级蓝并覆盖
    localStorage 里的用户选择（用户切了 light/dark/其它主题，重启后又变回来）。
    现在语义 = **用户选中的主题一直有效**：注册只负责"让本主题可选"，
    激活只发生在用户点击（本页卡片或系统总览右上角），且宿主按 localStorage 恢复上次选择。
  - 主题列表来自 tss.theme.list()（含内置 light/dark 与其它插件注册的主题），点击即激活。
-->
<template>
  <div class="thm-root" :class="{ 'thm-dark': current === 'dark' }">
    <!-- 顶部标题栏 -->
    <header class="thm-hero">
      <div class="thm-hero-icon">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z"/></svg>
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

    <!-- 本插件携带的主题色板（科技高级蓝） -->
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
      <br>{{ i18n.autoNote }}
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
    title: '科技高级蓝主题', subtitle: '抬亮 10% 的海军蓝层进底 + 鲜明科技蓝主色 + 电光青点缀 + 渐变光晕质感——与暗夜蓝一眼可辨的科技高级蓝',
    inUse: '使用中',
    builtinDesc: '内置主题', pluginDesc: '来自插件 {plugin}',
    paletteTitle: '「科技高级蓝」主题色板（本插件携带）',
    note: '切换立即对整个 GUI 生效并自动记住；也可以随时在',
    noteShortcut: '的右上角快捷循环切换。',
    autoNote: '本页挂载只负责注册本主题（让它出现在主题列表里），**不会**自动切换：这里选中的主题会被宿主记住，重启 GUI 后仍是同一个主题。',
    devNote: '第三方开发者：复制本插件工程，替换 theme.css 配色与主题名，即可发布更多主题，无需修改任何内置程序；切记不要在挂载时自动 activate，否则会顶掉用户已选择的主题。',
  },
  en: {
    title: 'Tech Blue Theme', subtitle: 'Lifted navy-blue surfaces + vivid tech-blue primary + electric-cyan accents + gradient glow — clearly distinct from Midnight Blue',
    inUse: 'In use',
    builtinDesc: 'Built-in theme', pluginDesc: 'From plugin {plugin}',
    paletteTitle: '"Tech Blue" palette (carried by this plugin)',
    note: 'Changes apply to the whole GUI instantly and are remembered. You can also toggle from',
    noteShortcut: 'top-right corner.',
    autoNote: 'Mounting this page only registers the theme (so it shows up in the theme list); it never switches automatically. The theme you pick here is remembered by the host and stays the same after a GUI restart.',
    devNote: 'Third-party devs: copy this plugin project, replace theme.css colors and the theme name to ship more themes — no built-in code changes needed. Never call activate on mount: that would override the theme the user already chose.',
  },
} as const
const i18n = computed(() => I18N[locale.value === 'en' ? 'en' : 'cn'])

// ── 主题数据 ───────────────────────────────────────────────────
// 本插件携带的主题：科技高级蓝（css 在 src/theme.css，根选择器 html[data-theme='tech-blue']）
const THEME_NAME = 'tech-blue'
const THEME_LABEL = locale.value === 'en' ? 'Tech Blue' : '科技高级蓝'

const themes = ref<Array<{ name: string; label: string; base: string; builtin: boolean; pluginId?: string }>>([])
const current = ref('light')
let sdkRef: TssSdk | null = null
let offTheme: (() => void) | null = null

const currentLabel = computed(() => {
  const t = themes.value.find((x) => x.name === current.value)
  return t ? t.label : current.value
})

// 亮黑科技蓝色板（与 theme.css 关键取值一致；配色参考 TreeComponent_亮黑色 组件）
const palette = [
  { hex: '#0f1c36', nameCn: '页面背景（海军蓝）', nameEn: 'Page background (navy)' },
  { hex: '#132546', nameCn: '面板底色', nameEn: 'Panel' },
  { hex: '#172c51', nameCn: '卡片/浮层', nameEn: 'Card / overlay' },
  { hex: '#273d64', nameCn: '边框（可见蓝）', nameEn: 'Border (visible blue)' },
  { hex: '#e6ebf5', nameCn: '正文文字', nameEn: 'Body text' },
  { hex: '#4284ff', nameCn: '主色（科技蓝）', nameEn: 'Primary (tech blue)' },
  { hex: '#42e6ff', nameCn: '点缀（电光青）', nameEn: 'Accent (electric cyan)' },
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
    console.error('[tech-blue] 切换失败:', e?.message || e)
  }
}

// ── 初始化：注册本插件主题 + 订阅变化（**不自动激活**，2026-09-28）──
onMounted(async () => {
  sdkRef = sdk()
  try {
    // 携带的主题注册到宿主（幂等；宿主注入 CSS，激活即全局生效）。
    // 注册本身不改变当前主题：宿主只在「用户上次选的就是本主题」时才自动激活
    // （themeManager.registerPluginTheme 的启动恢复分支），用户选过 light/dark/别的主题
    // 就保持不动——重启 GUI 也必须保持用户的选择。
    await sdkRef.theme.register({ name: THEME_NAME, label: THEME_LABEL, base: 'dark', css: THEME_CSS })
  } catch (e: any) {
    console.error('[tech-blue] 主题注册失败:', e?.message || e)
  }
  await refreshList()
  try {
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
  background: linear-gradient(135deg, #4284ff, #2a67d4); box-shadow: 0 4px 16px rgba(66, 132, 255, .40); }
.thm-hero-title { font-size: 17px; font-weight: 700; color: #0f172a; }
.thm-hero-sub { font-size: 12.5px; color: #94a3b8; }
.thm-spacer { flex: 1 1 auto; }
.thm-mode-chip { font-size: 12px; font-weight: 600; padding: 4px 12px; border-radius: 999px;
  background: #f1f5f9; color: #475569; border: 1px solid #e2e8f0; }
.thm-mode-chip.dark { background: #1e293b; color: #8ab4fb; border-color: #2f4570; }

/* 模式选择卡：迷你 UI 缩略图预览 */
.thm-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px; margin-bottom: 16px; }
.thm-card { position: relative; border: 2px solid #e2e8f0; border-radius: 14px; overflow: hidden;
  cursor: pointer; transition: all .18s; background: #fff; }
.thm-card:hover { transform: translateY(-2px); box-shadow: 0 8px 22px rgba(15, 23, 42, .12); }
.thm-card.active { border-color: #4284ff; box-shadow: 0 8px 26px rgba(66, 132, 255, .32); }

/* 缩略预览：白天 */
.thm-preview { height: 120px; display: flex; overflow: hidden; }
.thm-preview--light { background: #f1f5f9; }
.thm-preview--light .tp-side { background: #ffffff; border-right: 1px solid #e2e8f0; }
.thm-preview--light .tp-head { background: linear-gradient(135deg, #0b3d6b, #31b8c9); }
.thm-preview--light .tp-stat { background: #ffffff; border: 1px solid #e2e8f0; }
.thm-preview--light .tp-lines span { background: #e2e8f0; }

/* 缩略预览：亮黑科技蓝（#1a1d29→#2d3748 渐变取自参考组件） */
.thm-preview--dark { background: #0f1c36; }
.thm-preview--dark .tp-side { background: linear-gradient(180deg, #1b3560 0%, #101f3c 100%); border-right: 1px solid #273e65; }
.thm-preview--dark .tp-head { background: linear-gradient(135deg, #2a67d4, #42e6ff); }
.thm-preview--dark .tp-stat { background: linear-gradient(145deg, #172c51 0%, #1b325d 100%); border: 1px solid #273d64; }
.thm-preview--dark .tp-lines span { background: #2e497b; }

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
  padding: 2px 10px; border-radius: 999px; background: linear-gradient(135deg, #4284ff, #2a67d4); color: #fff; box-shadow: 0 3px 12px rgba(66, 132, 255, .45); }

/* 色板 */
.thm-palette { border: 1px solid #e2e8f0; border-radius: 12px; padding: 12px 14px; background: #fff; margin-bottom: 14px; }
.thm-palette-title { font-size: 13px; font-weight: 700; color: #334155; margin-bottom: 10px; }
.thm-swatches { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 10px; }
.thm-swatch { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border: 1px solid #eef2f7; border-radius: 8px; }
.thm-swatch-color { width: 26px; height: 26px; border-radius: 6px; border: 1px solid rgba(0,0,0,.08); flex-shrink: 0; }
.thm-swatch-name { font-size: 11.5px; color: #475569; }
.thm-swatch-hex { font-size: 10.5px; color: #94a3b8; font-family: Consolas, Menlo, monospace; }

.thm-note { font-size: 12.5px; color: #64748b; line-height: 1.8; }
.thm-note code { font-size: 11.5px; background: #f1f5f9; border: 1px solid #e2e8f0; border-radius: 5px; padding: 1px 6px; color: #2a67d4; }

/* ── 夜间模式自适配（html[data-tss-mode] 由宿主 SDK 维护）── */
html[data-tss-mode="dark"] .thm-root { background: var(--tss-bg, #0f1c36); color: #e6ebf5; }
html[data-tss-mode="dark"] .thm-hero-title { color: #e6ebf5; }
html[data-tss-mode="dark"] .thm-hero-sub { color: #b3bed0; }
html[data-tss-mode="dark"] .thm-mode-chip { background: #172c51; color: #99b5eb; border-color: #273d64; }
html[data-tss-mode="dark"] .thm-mode-chip.dark { background: #1b325d; color: #85afff; border-color: #2a67d4; }
html[data-tss-mode="dark"] .thm-card { background: #172c51; border-color: #273d64; }
html[data-tss-mode="dark"] .thm-card:hover { box-shadow: 0 8px 22px rgba(0, 0, 0, .45); }
html[data-tss-mode="dark"] .thm-card.active { border-color: #4284ff; }
html[data-tss-mode="dark"] .thm-card-title { color: #dceafd; }
html[data-tss-mode="dark"] .thm-card-desc { color: #85a0c8; }
html[data-tss-mode="dark"] .thm-palette { background: #132546; border-color: #273d64; }
html[data-tss-mode="dark"] .thm-palette-title { color: #d8e6fa; }
html[data-tss-mode="dark"] .thm-swatch { border-color: #273d64; }
html[data-tss-mode="dark"] .thm-swatch-name { color: #99b5eb; }
html[data-tss-mode="dark"] .thm-swatch-hex { color: #85a0c8; }
html[data-tss-mode="dark"] .thm-note { color: #b3bed0; }
html[data-tss-mode="dark"] .thm-note code { background: #172c51; border-color: #273d64; color: #85afff; }
</style>
