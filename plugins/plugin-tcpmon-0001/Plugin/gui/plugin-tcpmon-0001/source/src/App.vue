<!--
  TCP 数据监控器（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
  ─────────────────────────────────────────────────────────────────────────────
  六 Tab：按来源分页的实时捕获（GUI / 扫描节点 / AiAgent / 控制器 四个独立表格，
  2026-09-27 由单页签拆分）+ 指令发送（tss.tcp.send 五段参数 + JSON 格式化校验，
  发送后自动切到「GUI」页并高亮该帧）+ 使用说明。帧缓冲 App 层共享，四页签是
  同一缓冲的四个来源过滤视图（KeepAlive 保留各自过滤状态）。

  ★ 捕获是**显式开关**（2026-09-28 修复）：「开始捕获」才订阅 tss.tcp.monitor，
  「停止捕获」即退订（宿主随之不再构造/推送帧，零开销）；装好插件、重启 GUI 都
  处于**停止捕获**状态，绝不自动开始。根因：宿主的全部插件 iframe 在启动时就已
  挂载（v-show），此前 onMounted 里直接 `tcp.monitor(...)` ⇒ 每次启动 GUI 都在
  后台持续捕获，用户点了「停止捕获」重启后又回来，白占性能。

  主题跟随：全部样式使用宿主下发的 --tss-* 语义变量（SDK ≥1.1.0 在握手与
  theme:changed 时自动注入并应用），主题中心切白天/夜间（含第三方主题）零改动跟随；
  少量布局微调用 html[data-tss-mode="dark"] 段处理。

  多语言：宿主经 iframe src 的 ?lang=cn|en 注入，文案在 src/i18n.ts。
-->
<template>
  <div class="acm-root">
    <header class="acm-hero">
      <div class="acm-hero-icon">T</div>
      <div class="acm-hero-title">{{ t.title }}</div>
      <TipBubble :content="t.subtitle" />
      <span class="acm-spacer"></span>
      <!-- 状态芯片（2026-10-13 用户要求）：① 本插件自身的启用状态（tss.system.getPluginState，
           与「插件商店」的 已启用/已停用 同源）；② 捕获开关状态；③ 仅在控制器断链时出现的
           告警芯片——本页功能就是抓那条链路上的帧，断了要能一眼看出原因。
           此前 ① 的位置显示的是"已连接/未连接"（控制器 TCP 状态），属于把宿主的连接状态
           当成了插件的状态，已按用户要求改为插件启用状态。 -->
      <TipBubble :content="t.stateTip">
        <span class="acm-state" :class="pluginEnabled ? 'on' : 'off'">{{ pluginEnabled ? t.stateOn : t.stateOff }}</span>
      </TipBubble>
      <span class="acm-state" :class="{ on: !store.paused }">{{ store.paused ? t.monOff : t.monOn }}</span>
      <TipBubble v-if="!tcpConnected" :content="t.ctlOffTip">
        <span class="acm-state warn">{{ t.ctlOff }}</span>
      </TipBubble>
      <span class="acm-lang-chip">{{ locale.toUpperCase() }}</span>
    </header>

    <nav class="acm-tabs">
      <button v-for="tab in TABS" :key="tab.key" class="acm-tab"
              :class="{ active: activeTab === tab.key }" @click="activeTab = tab.key">
        {{ t[tab.label] }}
      </button>
      <span class="acm-spacer"></span>
      <span class="acm-lang-chip">{{ locale.toUpperCase() }}</span>
    </nav>

    <div class="acm-panel">
      <KeepAlive>
        <LiveTab v-if="activeTab === 'gui'" key="tab-gui" scope="gui" :store="store" />
        <LiveTab v-else-if="activeTab === 'scan'" key="tab-scan" scope="scan" :store="store" />
        <LiveTab v-else-if="activeTab === 'aiagent'" key="tab-aiagent" scope="aiagent" :store="store" />
        <LiveTab v-else-if="activeTab === 'ctl'" key="tab-ctl" scope="ctl" :store="store" />
        <SendTab v-else-if="activeTab === 'send'" :node-hints="nodeHints" @sent="onSent" />
        <AboutTab v-else />
      </KeepAlive>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { sdk, type TcpMonFrame } from './tss'
import { i18n, locale } from './i18n'
import LiveTab, { type Frame } from './components/LiveTab.vue'
import SendTab from './components/SendTab.vue'
import AboutTab from './components/AboutTab.vue'
import TipBubble from './components/TipBubble.vue'

const t = i18n.value

// 四端分页（2026-09-27）：GUI / 扫描节点 / AiAgent / 控制器 各一个独立表格 +
// 指令发送独立页签；同一帧缓冲按来源过滤（见 LiveTab.matchScope）。
const TABS = [
  { key: 'gui', label: 'tabGui' },
  { key: 'scan', label: 'tabScan' },
  { key: 'aiagent', label: 'tabAi' },
  { key: 'ctl', label: 'tabCtl' },
  { key: 'send', label: 'tabSend' },
  { key: 'about', label: 'tabAbout' },
] as const
type TabKey = (typeof TABS)[number]['key']
const activeTab = ref<TabKey>('gui')

// ── 帧缓冲（环形，App 层统一订阅 monitor，各页签共享）──
const MAX_FRAMES = 5000
let seq = 0
const store = reactive<{
  frames: Frame[]
  paused: boolean
  starting: boolean
  dropped: number
  togglePause(): void
  clear(): void
  /** 指令发送联动：待匹配的发送参数（LiveTab 命中后置 null 并给该帧打高亮标记） */
  pendingHighlight: { cmd1: string; cmd2: string; cmd3: string; cmd4: string; body: string } | null
}>({
  frames: [],
  // ★ 默认「停止捕获」（2026-09-28）：宿主启动时会挂载全部插件 iframe，若此处默认
  //   false 就等于"安装即捕获、重启即恢复捕获"，持续占用性能。必须由用户点「开始捕获」。
  paused: true,
  starting: false,
  dropped: 0,
  async togglePause() { await toggleCapture() },
  clear() { store.frames = []; store.dropped = 0 },
  pendingHighlight: null,
})

const nodeHints = ref<string[]>([])
let nodeTimer: ReturnType<typeof setInterval> | null = null

/** 本插件自身的启用状态（宿主「插件商店 > 插件管理」，SDK ≥1.9.0；页面可见时通常为已启用） */
const pluginEnabled = ref(true)
let offPluginState: (() => void) | null = null
/** 控制器 TCP 连接状态：不再作为常驻芯片显示，只在断链时提示"帧流已断" */
const tcpConnected = ref(true)
let offStatus: (() => void) | null = null
let offMonitor: (() => void) | null = null
/** 当前是否已订阅宿主帧流（= 真正在捕获） */
let capturing = false

/**
 * 开始捕获：首次调用才向宿主订阅（tcp.monitor）。
 * 订阅失败（宿主 SDK <1.2.0 / 缺 tcp.* 权限）时明确报错并保持停止，绝不静默变成"假捕获"。
 */
async function startCapture(): Promise<void> {
  if (capturing) { store.paused = false; return }
  store.starting = true
  try {
    offMonitor = await sdk().tcp.monitor(pushFrame)
    capturing = true
    store.paused = false
  } catch (e: any) {
    console.error('[tcp-monitor] tcp.monitor 订阅失败（需要宿主 SDK ≥1.2.0 与 tcp.* 权限）:', e?.message || e)
    store.paused = true
  } finally {
    store.starting = false
  }
}

/** 停止捕获：退订宿主帧流（宿主收到 monitorStop 后不再构造/推送帧）。 */
function stopCapture(): void {
  try { offMonitor?.() } catch { /* 忽略 */ }
  offMonitor = null
  capturing = false
  store.paused = true
}

/** LiveTab 的按钮入口：停止 ↔ 开始（异步，订阅完成前按钮禁用） */
async function toggleCapture(): Promise<void> {
  if (store.starting) return
  if (store.paused) await startCapture()
  else stopCapture()
}

function pushFrame(frame: TcpMonFrame): void {
  if (store.paused) { store.dropped++; return }
  const f: Frame = { ...frame, seq: ++seq }
  // 指令发送联动（2026-09-27）：按五段参数匹配刚发出的帧，命中即打高亮标记并清除待匹配项
  const h = store.pendingHighlight
  if (h && frame.dir === 'send'
      && frame.cmd1 === h.cmd1 && frame.cmd2 === h.cmd2
      && frame.cmd3 === h.cmd3 && frame.cmd4 === h.cmd4
      && (frame.body ?? '').startsWith(h.body)) {
    f.hit = true
    store.pendingHighlight = null
  }
  store.frames.push(f)
  if (store.frames.length > MAX_FRAMES) {
    // 环形：一次剪掉 10% 摊薄 shift 开销
    store.frames.splice(0, Math.ceil(MAX_FRAMES / 10))
  }
}

// SendTab 发送成功：登记待匹配参数并切到「GUI」页（本机发出的帧都在这一页，可立即看到高亮）
function onSent(payload: { cmd1: string; cmd2: string; cmd3: string; cmd4: string; body: string }): void {
  store.pendingHighlight = payload
  activeTab.value = 'gui'
}

function refreshNodeHints(): void {
  const set = new Set<string>(nodeHints.value)
  const arr = store.frames
  for (let i = arr.length - 1; i >= 0 && set.size < 50; i--) {
    for (const k of [arr[i].cmd4, arr[i].cmd3]) {
      if (k && k.length > 3 && !/^[0-9.:/]+$/.test(k)) set.add(k)
    }
  }
  nodeHints.value = Array.from(set).sort()
}

onMounted(async () => {
  try {
    // 声明左侧「动态插件」分区入口（open 留空 = 打开本插件自身页签）
    void sdk().mounts?.register?.({ mountPoint: 'dynamic_plugins', title: t.title, open: '' })
  } catch { /* 宿主不支持时忽略 */ }
  try {
    // 插件状态芯片的数据源（SDK ≥1.9.0）；老宿主没有该接口时保持默认「已启用」
    const st = await sdk().system?.getPluginState?.()
    if (st && typeof st.enabled === 'boolean') pluginEnabled.value = st.enabled
    offPluginState = sdk().system?.onPluginStateChange?.((s: any) => {
      if (s && typeof s.enabled === 'boolean') pluginEnabled.value = s.enabled
    }) || null
  } catch { /* 宿主不支持时忽略 */ }
  try {
    // 控制器连接状态：仅用于"断链告警芯片"（帧流断了要能一眼看出，见模板注释）
    const st = await sdk().system?.getTcpStatus?.()
    if (st && typeof st.connected === 'boolean') tcpConnected.value = st.connected
    offStatus = sdk().system?.onTcpStatusChange?.((s: any) => { tcpConnected.value = !!s?.connected }) || null
  } catch { /* 宿主不支持时忽略 */ }
  // ★ 2026-09-28：此处**不**订阅 tcp.monitor —— 宿主的全部插件 iframe 在 GUI 启动时
  //   就已挂载，在 onMounted 里订阅等于"开机即在后台抓包"。捕获由用户点「开始捕获」触发
  //   （见 startCapture），关闭页面时退订（见 onUnmounted）。
  nodeTimer = setInterval(refreshNodeHints, 1000)
})

onUnmounted(() => {
  stopCapture() // 页面销毁即退订：宿主随之停止构造/推送帧
  try { offPluginState?.() } catch { /* 忽略 */ }
  try { offStatus?.() } catch { /* 忽略 */ }
  if (nodeTimer) clearInterval(nodeTimer)
})
</script>

<style>
/* 尺寸链（2026-09-28 UI 重布局）：插件运行在宿主 iframe 内（独立文档），宿主 .app-content-panel
   高度 = 100vh − 标题栏 40 − 状态栏 54 − 24。iframe 内 html/body/#app 默认无高度，
   因此必须显式建立 100% 高度链，根容器才能铺满整屏、内部滚动条落在内容区而不是整页。 */
html, body { height: 100%; margin: 0; padding: 0; overflow: hidden; }
#app { height: 100%; }

/* 全部使用宿主 --tss-* 语义变量（主题中心切白天/夜间/第三方主题自动跟随） */
.acm-root { height: 100%; padding: 10px 12px; box-sizing: border-box; display: flex; flex-direction: column; gap: 8px; overflow: hidden; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; color: var(--tss-fg, #1f2937); }
/* 内容区（页签容器）：占满剩余高度，交给内部 .acm-card 做局部滚动 */
.acm-panel { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.acm-panel > * { flex: 1 1 auto; min-height: 0; }

.acm-hero { display: flex; align-items: center; gap: 8px; flex-shrink: 0; min-width: 0; }
.acm-hero-icon { width: 30px; height: 30px; border-radius: 8px; background: linear-gradient(135deg, #7c3aed, #22d3ee); color: #fff; font-weight: 700; display: flex; align-items: center; justify-content: center; flex-shrink: 0; }
/* 标题/胶囊：窄窗口用 … 省略，绝不撑破或压到相邻元素 */
.acm-hero-title { font-size: 15px; font-weight: 700; color: var(--tss-fg, #0f172a); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; flex: 0 1 auto; }
.acm-lang-chip { font-size: 11px; color: var(--tss-fg-dim, #64748b); border: 1px solid var(--tss-border, #e2e8f0); border-radius: 999px; padding: 2px 8px; flex: 0 0 auto; }
.acm-spacer { flex: 1 1 auto; min-width: 0; }
.acm-state { font-size: 11px; padding: 2px 9px; border-radius: 999px; background: var(--tss-panel, #f1f5f9); color: var(--tss-fg-dim, #64748b); border: 1px solid var(--tss-border, #e2e8f0); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex: 0 1 auto; min-width: 0; }
.acm-state.on { background: rgba(22, 163, 74, .12); color: #16a34a; border-color: rgba(22, 163, 74, .35); }
/* 已停用 = 中性灰（不是错误态）；红色只留给真正的问题（如断链告警 .warn） */
.acm-state.off { background: var(--tss-panel, #f1f5f9); color: var(--tss-fg-dim, #64748b); border-color: var(--tss-border, #e2e8f0); }
.acm-state.warn { background: rgba(220, 38, 38, .1); color: #dc2626; border-color: rgba(220, 38, 38, .3); }

/* 页签条：窄窗口下**可横向滚动**（次要页签用 … 省略），绝不与右侧语言 chip 重叠 */
.acm-tabs { display: flex; align-items: center; gap: 4px; padding: 3px; background: var(--tss-panel, #f1f5f9); border-radius: 9px; flex-shrink: 0; min-width: 0; overflow-x: auto; scrollbar-width: thin; }
.acm-tab { padding: 4px 14px; font-size: 12.5px; border: none; border-radius: 7px; background: transparent; color: var(--tss-fg-dim, #64748b); cursor: pointer; transition: all .12s; white-space: nowrap; flex: 0 0 auto; }
.acm-tab:hover { color: var(--tss-primary, #2563eb); }
.acm-tab.active { background: var(--tss-panel, #fff); color: var(--tss-primary, #1d4ed8); font-weight: 600; box-shadow: 0 1px 4px rgba(15, 23, 42, .12); }
.acm-tabs .acm-spacer { flex: 1 0 8px; }
.acm-tabs .acm-lang-chip { flex: 0 0 auto; }

.acm-card { border: 1px solid var(--tss-border, #e3e8ef); border-radius: 10px; background: var(--tss-panel, #fff); overflow: hidden; display: flex; flex-direction: column; min-height: 0; }
.acm-card-head { display: flex; align-items: center; gap: 10px; padding: 7px 12px; background: var(--tss-bg, #f8fafc); border-bottom: 1px solid var(--tss-border, #eef2f7); flex-shrink: 0; }
.acm-card-title { font-size: 13.5px; font-weight: 700; color: var(--tss-fg, #334155); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
.acm-card-body { padding: 10px 12px; flex: 1 1 auto; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
/* 捕获/说明页签的内容区自己管滚动（card-body 不滚，表格区滚） */
.acm-card-body--flush { overflow: hidden; }

/* 工具条（2026-09-28 UI 重布局）：关键字 + 方向/节点过滤 + 捕获控制排在同一行；
   窄窗口处理（2026-09-28 二版）：**先折行兜底（不重叠、不丢控件）**，再在极窄时按容器宽度
   隐藏次要项 —— 见文末 @container 段。禁止再出现"nowrap + 子项不可收缩"导致的重叠。 */
.acm-toolbar { display: flex; gap: 10px; padding: 8px 12px; border-bottom: 1px solid var(--tss-border, #eef2f7); flex-wrap: wrap; row-gap: 8px; align-items: center; flex-shrink: 0; container-type: inline-size; container-name: acmtb; }
.acm-kw-block { flex: 1 1 320px; min-width: 0; display: flex; align-items: center; gap: 8px; }
/* 过滤/操作块：默认可收缩（窄了让位给关键字块），且内部不撑破容器 */
.acm-filter-block { display: flex; align-items: center; gap: 6px; flex: 0 1 auto; min-width: 0; }
.acm-actions-block { display: flex; align-items: center; gap: 6px; flex: 0 1 auto; min-width: 0; }
.acm-label-row { display: inline-flex; align-items: center; gap: 5px; min-width: 0; flex: 0 1 auto; }
/* 标签：窄到极限用 … 代替，绝不撑破或压到相邻控件 */
.acm-label { font-size: 12px; font-weight: 600; color: var(--tss-fg-dim, #64748b); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
.acm-kw-row { display: flex; align-items: center; gap: 6px; flex: 1 1 auto; min-width: 0; }
/* 输入框可一路收缩（下限交给容器），按钮**永不收缩**（压扁就认不出，且是主操作） */
.acm-kw-input { flex: 1 1 auto; min-width: 0; }
.acm-kw-row .acm-btn { flex: 0 0 auto; }
/* 过滤下拉：允许收缩，去掉顶格固有宽度（132px 只能当"够宽时的目标值"） */
.acm-filter-block .acm-input { width: 132px; min-width: 0; flex: 0 1 auto; }
.acm-chips { display: flex; flex-wrap: wrap; gap: 6px; padding: 0 12px 8px; flex-shrink: 0; }
.acm-chip { display: inline-flex; align-items: center; gap: 4px; font-size: 11.5px; color: var(--tss-primary, #1e40af); background: rgba(37, 99, 235, .1); border: 1px solid rgba(37, 99, 235, .3); border-radius: 999px; padding: 2px 4px 2px 9px; }
.acm-chip-on { font-weight: 600; }
.acm-chip-x { border: none; background: transparent; color: var(--tss-primary, #60a5fa); font-size: 13px; line-height: 1; cursor: pointer; padding: 0 4px; border-radius: 50%; }
.acm-chip-x:hover { color: #dc2626; background: rgba(220, 38, 38, .12); }

.acm-input { height: 28px; padding: 3px 8px; font-size: 12.5px; color: var(--tss-fg, #0f172a); background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #d7dee8); border-radius: 6px; box-sizing: border-box; }
.acm-input:focus { outline: none; border-color: var(--tss-primary, #2563eb); box-shadow: 0 0 0 2px rgba(37, 99, 235, .14); }
.acm-textarea { width: 100%; padding: 8px 10px; font-size: 12px; color: var(--tss-fg, #0f172a); background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #d7dee8); border-radius: 6px; resize: vertical; box-sizing: border-box; font-family: 'JetBrains Mono', Consolas, monospace; }
.acm-textarea:focus { outline: none; border-color: var(--tss-primary, #2563eb); box-shadow: 0 0 0 2px rgba(37, 99, 235, .14); }
/* 字段：够宽时均分（flex:1 1 0），窄到放不下就折行；`flex-basis:130px` 给它一个"保底宽度"，
   避免被压到看不见 —— 配合 .acm-grid 的 wrap，放不下的字段整体换行而不是互相重叠。 */
.acm-field { display: flex; flex-direction: column; gap: 4px; min-width: 0; flex: 1 1 130px; }
.acm-field--grow { flex: 1 1 130px; }
.acm-field--full { flex: 1 1 100%; min-height: 0; margin-bottom: 8px; }
.acm-field-sub { margin-top: 4px; }
/* 指令发送表单（2026-09-28 UI 重布局）：够宽时一行铺满（flex 均分）；
   窄窗口处理（二版）：**允许折行**（row-gap 兜底）—— 铺得下就单行，铺不下自动折成 2~3 行，
   每格给 `flex-basis` 保底宽度，绝不挤成重叠。 */
.acm-grid { display: flex; flex-wrap: wrap; gap: 8px 10px; margin-bottom: 8px; flex-shrink: 0; container-type: inline-size; container-name: acmgrid; }
.acm-grid .acm-field { min-width: 0; }
.acm-btn { padding: 3px 10px; font-size: 12px; border-radius: 6px; cursor: pointer; border: 1px solid var(--tss-border, #d7dee8); background: var(--tss-panel, #fff); color: var(--tss-fg, #334155); transition: all .12s; white-space: nowrap; flex: 0 0 auto; }
.acm-btn:hover:not(:disabled) { border-color: var(--tss-primary, #2563eb); color: var(--tss-primary, #2563eb); }
.acm-btn:disabled { opacity: .5; cursor: not-allowed; }
.acm-btn-primary { background: var(--tss-primary, #2563eb); border-color: var(--tss-primary, #2563eb); color: #fff; }
.acm-btn-primary:hover:not(:disabled) { background: var(--tss-primary, #1d4ed8); border-color: var(--tss-primary, #1d4ed8); color: #fff; }
.acm-btn-sm { padding: 2px 8px; font-size: 11.5px; }
.acm-send { padding: 4px 24px; }

/* 三级指令自绘下拉（2026-09-27）：替代原生 datalist（Electron 里位置错乱、鼠标一靠近就消失） */
.acm-combo { position: relative; flex: 1 1 auto; }
.acm-combo .acm-input { width: 100%; }
.acm-combo-list { position: absolute; top: calc(100% + 2px); left: 0; right: 0; z-index: 300; max-height: 220px; overflow: auto; background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #d7dee8); border-radius: 6px; box-shadow: 0 6px 18px rgba(15, 23, 42, .16); }
.acm-combo-item { padding: 5px 9px; font-size: 12px; font-family: Consolas, Menlo, Monaco, monospace; color: var(--tss-fg, #1e293b); cursor: pointer; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.acm-combo-item:hover { background: rgba(37, 99, 235, .12); }

.acm-stat { font-size: 11.5px; color: var(--tss-fg-dim, #94a3b8); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
.acm-stat-warn { color: #d97706; }

/* 帧列表 + 详情（2026-09-28 UI 重布局）：原先用 `calc(100vh - 固定值)` 定高（与宿主面板高度公式
   脱节，会溢出或留白），现改为纯 flex 填满 .acm-card 剩余高度；详情高度由 detailH 内联样式控制。 */
.acm-live-body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.acm-table-wrap { flex: 1 1 auto; min-height: 160px; overflow: auto; border-bottom: 1px solid var(--tss-border, #eef2f7); }
.acm-table { width: 100%; border-collapse: collapse; font-size: 12px; table-layout: fixed; }
.acm-table th { position: sticky; top: 0; z-index: 1; padding: 5px 8px; text-align: left; font-weight: 600; color: var(--tss-fg-dim, #475569); background: var(--tss-bg, #f8fafc); border-bottom: 1px solid var(--tss-border, #e2e8f0); }
.acm-table td { padding: 3px 8px; color: var(--tss-fg, #1e293b); border-bottom: 1px solid var(--tss-border, #f1f5f9); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.acm-table tbody tr { cursor: pointer; }
.acm-table tbody tr:hover { background: var(--tss-bg, #f8fafc); }
.acm-row-sel { background: rgba(37, 99, 235, .1) !important; }
/* 指令发送命中行（2026-09-27）：发出的指令在表格里高亮，绿色系与「发出」方向色一致 */
.acm-row-hit { background: rgba(22, 163, 74, .16) !important; box-shadow: inset 3px 0 0 #16a34a; }
.acm-spacer-row { padding: 0; border: none; }
.acm-mono { font-family: Consolas, Menlo, Monaco, monospace; font-size: 11.5px; }
.acm-strong { font-weight: 600; }
.acm-dim { color: var(--tss-fg-dim, #94a3b8); }
.acm-ellipsis { overflow: hidden; text-overflow: ellipsis; }
.acm-empty { text-align: center; color: var(--tss-fg-dim, #94a3b8); padding: 24px 0; }
.acm-dir { display: inline-block; font-weight: 700; }
.acm-dir.send { color: #d97706; }
.acm-dir.recv { color: #16a34a; }

.acm-detail { flex-shrink: 0; display: flex; flex-direction: column; min-height: 0; }
/* 表格/详情高度拖拽分隔条（2026-09-27）：悬停加粗提示可拖 */
.acm-resizer { flex-shrink: 0; height: 6px; cursor: row-resize; background: transparent; border-top: 1px solid var(--tss-border, #eef2f7); transition: background .12s; }
.acm-resizer:hover { background: rgba(37, 99, 235, .18); }
/* 详情头：窄窗口可折行（原本已 wrap），标题/路径用 … 省略，窄时优先保证按钮可见 */
.acm-detail-head { display: flex; align-items: center; gap: 8px; padding: 6px 12px; background: var(--tss-bg, #f8fafc); border-bottom: 1px solid var(--tss-border, #eef2f7); flex-wrap: wrap; row-gap: 6px; }
.acm-detail-head .acm-mono { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acm-json { flex: 1 1 auto; margin: 0; padding: 8px 12px; overflow: auto; font-family: Consolas, Menlo, Monaco, monospace; font-size: 11.5px; line-height: 1.6; color: var(--tss-fg, #1e293b); background: var(--tss-panel, #fcfdff); white-space: pre-wrap; word-break: break-all; }
.acm-j-key { color: #7c3aed; }
.acm-j-str { color: #0e7490; }
.acm-j-num { color: #b45309; }
.acm-j-bool { color: #dc2626; }
.acm-j-null { color: #94a3b8; }

.acm-actions { display: flex; align-items: center; gap: 8px; margin-top: 4px; flex-shrink: 0; flex-wrap: wrap; row-gap: 6px; }
.acm-msg-inline { padding: 6px 10px; font-size: 12px; color: #047857; border: 1px solid rgba(22, 163, 74, .35); border-radius: 6px; background: rgba(22, 163, 74, .08); margin-top: 8px; flex-shrink: 0; }
.acm-msg-inline.err { color: #b91c1c; border-color: rgba(220, 38, 38, .35); background: rgba(220, 38, 38, .08); }
/* 说明条（2026-09-28 UI 重布局）：只保留"当前选择有后果"的提示（跨端转发/控制器本地处理），
   常态说明改为 TipBubble 气球；单行省略 + 悬停看全文，不占多行版面。 */
.acm-note-inline { margin-bottom: 8px; padding: 5px 9px; font-size: 12px; line-height: 1.5; color: var(--tss-fg-dim, #475569); border: 1px solid var(--tss-border, #dbe3ee); border-radius: 6px; background: var(--tss-bg, #f8fafc); flex-shrink: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.acm-note-inline.err { color: #b45309; border-color: rgba(217, 119, 6, .4); background: rgba(217, 119, 6, .08); }
.acm-json-state { font-size: 11.5px; font-weight: 600; }
.acm-json-state.ok { color: #16a34a; }
.acm-json-state.err { color: #dc2626; }
/* 「JSON 数据」域吃满剩余高度（用户要求：控件尽量铺满窗口的高度与宽度） */
.acm-send-body { overflow: hidden; }
.acm-payload { flex: 1 1 auto; min-height: 120px; resize: none; }

.acm-about { overflow: auto; }
.acm-about p { font-size: 12.5px; line-height: 1.8; color: var(--tss-fg, #334155); margin: 4px 0 12px; }
.acm-about h5 { font-size: 13px; color: var(--tss-primary, #2563eb); margin: 10px 0 2px; }
.acm-frame-fmt { padding: 8px 10px; border-radius: 6px; background: var(--tss-bg, #f8fafc); border: 1px solid var(--tss-border, #e2e8f0); font-size: 11px; overflow-x: auto; }

/* ── 窄窗口降级（2026-09-28 二版，修"标签与按钮/输入框重叠"）─────────────────────────────
   策略分两档，优先保"不重叠、不丢主操作"：
     一档（折行）：靠上面的 flex-wrap 兜底，所有控件都还在，只是不再强求单行；
     二档（隐藏次要项）：容器再窄到放不下时，把**次要**的过滤/统计项隐藏，避免硬挤。
   用 @container 而非 @media —— 插件在 iframe 里，媒体查询看的是 iframe 视口宽度，
   而这里真正要判断的是**工具条自身的可用宽度**（宿主侧栏展开/收起都会影响它）。 */
@container acmtb (max-width: 760px) {
  /* 次要：节点过滤（关键字 + 方向过滤已能覆盖绝大多数检索场景） */
  .acm-filter-node { display: none; }
}
@container acmtb (max-width: 600px) {
  /* 更窄：方向过滤整块收起，只留关键字检索 + 开始/停止捕获 */
  .acm-filter-block { display: none; }
  .acm-actions-block .acm-stat { display: none; }
}
@container acmtb (max-width: 440px) {
  /* 极窄：连「清空列表」与气泡也收起（保留 开始/停止 + 关键字输入 + 搜索/清空关键字） */
  .acm-actions-block { display: none; }
}
/* 发送页：极窄时隐藏次要的「常用示例」整列（其余字段靠 wrap 折行仍可读） */
@container acmgrid (max-width: 560px) {
  .acm-field--preset { display: none; }
}

/* 暗色微调：变量覆盖不到的对比度细节（SDK 已自动切 data-tss-mode） */
html[data-tss-mode="dark"] .acm-tab.active { box-shadow: 0 1px 4px rgba(0, 0, 0, .4); }
html[data-tss-mode="dark"] .acm-j-key { color: #c4b5fd; }
html[data-tss-mode="dark"] .acm-j-str { color: #67e8f9; }
html[data-tss-mode="dark"] .acm-j-num { color: #fcd34d; }
html[data-tss-mode="dark"] .acm-dir.send { color: #fbbf24; }
html[data-tss-mode="dark"] .acm-dir.recv { color: #4ade80; }
html[data-tss-mode="dark"] .acm-row-hit { background: rgba(22, 163, 74, .22) !important; }
</style>
