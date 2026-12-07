<script setup lang="ts">
/**
 * 无头浏览器爬虫 —— GUI 配置页（2026-11-06）
 *
 * 职责：编辑插件配置并保存到控制器（SavePluginConfig → 自动下发扫描节点 →
 * 节点侧 wasm 插件经 app_crawler_takeover 登记接管）；展示各在线节点的接管状态。
 * 本页不直接驱动任何浏览器——爬取由扫描节点的内置爬虫引擎执行。
 *
 * 生命周期纪律（plugins/README.md 3.6）：onMounted 只做廉价幂等操作
 * （挂载点注册、读配置、订阅状态）；任何向节点下发指令的动作都由用户显式点击触发。
 */
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { PLUGIN_UUID, sdk } from './tss.ts'

// ── i18n（宿主以 ?lang= 注入当前语言；插件自带双语文案）──
const lang = (() => {
  const v = (new URLSearchParams(window.location.search).get('lang') || 'cn').toLowerCase()
  return v === 'en' ? 'en' : 'cn'
})()
const T = {
  cn: {
    title: '无头浏览器爬虫',
    subtitle: '接管「启用自动化爬虫」：爬虫引擎切换为无头浏览器渲染（HTTP GET 兜底）',
    tabConfig: '配置',
    tabNodes: '节点状态',
    master: '接管自动化爬虫（总开关）',
    masterTip: '开启后，所有勾选「启用自动化爬虫」的 Web 任务都改用无头浏览器引擎爬取；初始安装默认关闭。状态保存在控制器，GUI / 节点重启后自动恢复。',
    on: '已接管',
    off: '未接管',
    browserPath: '浏览器路径',
    browserPathTip: '留空 = 自动探测本机 Chrome/Edge/Chromium（Windows/Linux/macOS 候选清单，也支持环境变量 TSS_AUTO_CRAWL_CHROME）。节点上找不到浏览器时自动回退 HTTP 引擎，任务不会阻塞。',
    browserPathPh: '留空自动探测，例如 C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    mode: '运行模式',
    modeHeadless: '无头（服务器可用）',
    modeHeaded: '有头（需要桌面会话）',
    modeTip: '有头模式用于调试反爬/JS 挑战；节点无桌面会话时启动会失败并自动回退 HTTP 引擎。',
    replayBody: '非 GET 请求体重放',
    replayBodyTip: '勾选 URL 多来自被动流量（MITM）。开启后，非 GET 的勾选 URL 按原方法+请求体经浏览器页内 fetch 重放渲染，登录态/会话语义不丢；重放前会过全局扫描过滤规则门禁，危险写操作一律不重放。关闭则按 GET 渲染（登录态仍由协议头保留）。',
    save: '保存并下发节点',
    saving: '保存中…',
    saved: '已保存并下发扫描节点',
    saveFail: '保存失败：',
    loadFail: '读取配置失败：',
    installedOff: '初始安装默认关闭；打开总开关并保存后生效',
    refresh: '刷新',
    scanning: '查询中…',
    colNode: '节点',
    colAddr: '地址',
    colTakeover: '接管状态',
    colBrowser: '浏览器（探测结果）',
    colMode: '模式',
    colReplay: '请求体重放',
    colTime: '登记时间',
    tActive: '已接管',
    tInactive: '未接管',
    none: '（自动探测）',
    noNodes: '没有在线扫描节点（或插件未安装到节点）',
    errShort: '指令失败：',
    noReply: '节点未回包（插件可能未安装到该节点）',
    stateEnabled: '已启用',
    stateDisabled: '已停用',
    offline: '控制器未连接',
  },
  en: {
    title: 'Headless Browser Crawler',
    subtitle: 'Takes over "Enable Auto Crawl": the crawler engine becomes headless-browser-primary (HTTP GET fallback)',
    tabConfig: 'Configuration',
    tabNodes: 'Node Status',
    master: 'Take over auto crawl (master switch)',
    masterTip: 'When on, every web task with "Enable Auto Crawl" is crawled by the headless-browser engine. Default OFF after install. The state is stored on the controller and restored after GUI / node restarts.',
    on: 'Taken over',
    off: 'Not taken over',
    browserPath: 'Browser path',
    browserPathTip: 'Leave empty to auto-detect Chrome/Edge/Chromium on this node (Windows/Linux/macOS candidate lists, plus env TSS_AUTO_CRAWL_CHROME). With no usable browser the crawl falls back to the HTTP engine and never blocks the task.',
    browserPathPh: 'Empty = auto-detect, e.g. C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    mode: 'Run mode',
    modeHeadless: 'Headless (server-friendly)',
    modeHeaded: 'Headed (needs desktop session)',
    modeTip: 'Headed mode helps debug anti-bot / JS challenges; on desktop-less nodes startup fails and falls back to the HTTP engine.',
    replayBody: 'Replay non-GET bodies',
    replayBodyTip: 'Checked URLs usually come from passive MITM traffic. When on, non-GET seeds are replayed in-page with the original method + body (login state preserved); every replay passes the global scan filter rules gate first. When off, they render as GET (headers still carry the session).',
    save: 'Save & push to nodes',
    saving: 'Saving…',
    saved: 'Saved and pushed to scan nodes',
    saveFail: 'Save failed: ',
    loadFail: 'Failed to load config: ',
    installedOff: 'Default OFF after install; turn on the master switch and save to take effect',
    refresh: 'Refresh',
    scanning: 'Querying…',
    colNode: 'Node',
    colAddr: 'Address',
    colTakeover: 'Takeover',
    colBrowser: 'Browser (detected)',
    colMode: 'Mode',
    colReplay: 'Body replay',
    colTime: 'Registered at',
    tActive: 'Active',
    tInactive: 'Inactive',
    none: '(auto-detect)',
    noNodes: 'No online scan nodes (or the plugin is not installed on nodes)',
    errShort: 'Command failed: ',
    noReply: 'No reply from node (plugin missing on node?)',
    stateEnabled: 'Enabled',
    stateDisabled: 'Disabled',
    offline: 'Controller offline',
  },
}[lang]

// ── 本地编辑态（保存前只在内存；真源在控制器 plugin.config.json）──
const cfg = reactive({
  Enabled: true,
  TakeoverAutoCrawl: false,
  BrowserPath: '',
  Headless: true,
  ReplayBody: true,
})
const activeTab = ref<'config' | 'nodes'>('config')
const saving = ref(false)
const loadingCfg = ref(true)
const msg = ref('')
const msgErr = ref(false)
const pluginEnabled = ref(true)
const connected = ref(true)

interface NodeRow {
  uuid: string
  name: string
  addr: string
  active: boolean
  headless: boolean
  browserPath: string
  detectedBrowser: string
  replayBody: boolean
  updatedAt: string
  error: string
}
const nodeRows = ref<NodeRow[]>([])
const querying = ref(false)

let unsubs: Array<() => void> = []
onBeforeUnmount(() => { unsubs.forEach((f) => { try { f() } catch { /* ignore */ } }) })

function flash(text: string, isErr = false) {
  msg.value = text
  msgErr.value = isErr
  if (text) setTimeout(() => { if (msg.value === text) msg.value = '' }, 4000)
}

// ── 配置读取（控制器 GetPluginConfig，回包通道=命令名，tcp.request 可等）──
function applyConfig(config: Record<string, unknown> | undefined) {
  if (!config) return
  const b = (k: string, def: boolean) => {
    const v = String(config[k] ?? '').toLowerCase()
    return v === '' ? def : (v === 'true' || v === '1' || v === 'yes')
  }
  cfg.Enabled = b('Enabled', true)
  cfg.TakeoverAutoCrawl = b('TakeoverAutoCrawl', false)
  cfg.BrowserPath = String(config.BrowserPath ?? '')
  cfg.Headless = b('Headless', true)
  cfg.ReplayBody = b('ReplayBody', true)
}

async function loadConfig() {
  loadingCfg.value = true
  try {
    const r = await sdk().tcpRequest.request<any>('GetPluginConfig', { uuid: PLUGIN_UUID }, 10000)
    const d = (r && (r.Data || r)) || {}
    if (d.success === false) {
      flash(T.loadFail + (d.error || ''), true)
      return
    }
    applyConfig(d.config)
  } catch (e: any) {
    // 控制器离线等场景：保留默认值（初始安装语义 = 总开关关闭）
    flash(T.loadFail + (e?.message || e), true)
  } finally {
    loadingCfg.value = false
  }
}

// ── 保存（SavePluginConfig → 控制器落盘 → AddPluginConfig 下发节点 → 节点 Reload 生效）──
async function save() {
  if (saving.value) return
  saving.value = true
  try {
    const rows = [
      { label: 'Enabled', key: 'Enabled', value: cfg.Enabled ? 'true' : 'false' },
      { label: 'TakeoverAutoCrawl', key: 'TakeoverAutoCrawl', value: cfg.TakeoverAutoCrawl ? 'true' : 'false' },
      { label: 'BrowserPath', key: 'BrowserPath', value: String(cfg.BrowserPath || '').trim() },
      { label: 'Headless', key: 'Headless', value: cfg.Headless ? 'true' : 'false' },
      { label: 'ReplayBody', key: 'ReplayBody', value: cfg.ReplayBody ? 'true' : 'false' },
    ]
    await sdk().tcp.send('MainGui', 'SavePluginConfig', '', '', JSON.stringify({ CommandA: 'SavePluginConfig', Data: { uuid: PLUGIN_UUID, rows } }))
    // 回包通道与请求名不同（无法 tcp.request 等待）：1.5s 后回读确认，再刷新节点状态
    setTimeout(() => {
      saving.value = false
      loadConfig().then(refreshStatus)
      flash(T.saved, false)
    }, 1500)
  } catch (e: any) {
    saving.value = false
    flash(T.saveFail + (e?.message || e), true)
  }
}

// ── 节点状态（在线清单 + tss.plugin.command get-status 按 uuid 合并）──
async function refreshStatus() {
  if (querying.value) return
  querying.value = true
  try {
    // 先拿在线节点清单（名称/地址展示用），指令回包只带 nodeUuid
    let nodes: Array<{ uuid: string; name: string; addr: string }> = []
    try {
      const online = await sdk().system.getOnlineNodes()
      nodes = (online?.scanNodes || []).map((n: any) => ({
        uuid: String(n.uuid || ''),
        name: String(n.name || ''),
        addr: String(n.ip || n.hostname || ''),
      }))
    } catch { /* 控制器离线时退化为纯指令结果 */ }
    const byUuid = new Map(nodes.map((n) => [n.uuid, n]))

    const r = await sdk().plugin.command({ command: 'get-status', pluginId: PLUGIN_UUID, timeoutMs: 20000 })
    const list: NodeRow[] = []
    for (const res of r.results || []) {
      const uuid = String(res.nodeUuid || '')
      const meta = byUuid.get(uuid)
      const t = (res && res.takeover) || {}
      list.push({
        uuid,
        name: meta?.name || uuid,
        addr: meta?.addr || '',
        active: !!(t.active ?? res.success),
        headless: t.headless !== false,
        browserPath: String(t.browserPath || ''),
        detectedBrowser: String(res.detectedBrowser || t.detectedBrowser || ''),
        replayBody: t.replayBody !== false,
        updatedAt: String(t.updatedAt || ''),
        error: String(res.error || ''),
      })
    }
    // 有节点在线但插件未安装/未回包：也列出来（active=false + 原因），避免"空表=正常"的误读
    for (const n of nodes) {
      if (!list.some((x) => x.uuid === n.uuid)) {
        list.push({
          uuid: n.uuid, name: n.name || n.uuid, addr: n.addr, active: false,
          headless: true, browserPath: '', detectedBrowser: '', replayBody: true,
          updatedAt: '', error: T.noReply,
        })
      }
    }
    nodeRows.value = list
  } catch (e: any) {
    flash(T.errShort + (e?.message || e), true)
  } finally {
    querying.value = false
  }
}

const masterLabel = computed(() => (cfg.TakeoverAutoCrawl ? T.on : T.off))

onMounted(async () => {
  // 廉价幂等注册：动态插件树挂载点 + 插件启停状态 + 配置回读（只读）
  try { await sdk().mounts?.register({ mountPoint: 'dynamic_plugins', title: T.title, open: `plugin:${PLUGIN_UUID}` }) } catch { /* 旧宿主无此能力 */ }
  try {
    const st = await sdk().system.getPluginState()
    pluginEnabled.value = !!st?.enabled
    unsubs.push(sdk().system.onPluginStateChange((s) => { pluginEnabled.value = !!s?.enabled }))
  } catch { /* ignore */ }
  loadConfig()
})
</script>

<template>
  <div class="plugin-root">
    <header class="head">
      <div class="head-main">
        <h1>{{ T.title }}</h1>
        <span class="subtitle">{{ T.subtitle }}</span>
      </div>
      <span class="chip" :class="pluginEnabled ? 'ok' : 'dim'" :title="pluginEnabled ? T.stateEnabled : T.stateDisabled">
        {{ pluginEnabled ? T.stateEnabled : T.stateDisabled }}
      </span>
      <span v-if="!connected" class="chip warn">{{ T.offline }}</span>
    </header>

    <nav class="tabs">
      <button class="tab" :class="{ on: activeTab === 'config' }" @click="activeTab = 'config'">{{ T.tabConfig }}</button>
      <button class="tab" :class="{ on: activeTab === 'nodes' }" @click="activeTab = 'nodes'; refreshStatus()">{{ T.tabNodes }}</button>
    </nav>

    <main class="body">
      <!-- ── 配置页 ─────────────────────────────────────────────── -->
      <section v-show="activeTab === 'config'" class="pane">
        <div class="card master-card">
          <div class="master-row">
            <div class="master-text">
              <div class="master-title">{{ T.master }}</div>
              <div class="tip" :title="T.masterTip">{{ T.masterTip }}</div>
            </div>
            <label class="switch" :title="masterLabel">
              <input v-model="cfg.TakeoverAutoCrawl" type="checkbox" />
              <span class="slider"></span>
            </label>
            <span class="state" :class="cfg.TakeoverAutoCrawl ? 'on' : 'off'">{{ masterLabel }}</span>
          </div>
          <div v-if="!loadingCfg && !cfg.TakeoverAutoCrawl" class="hint">{{ T.installedOff }}</div>
        </div>

        <div class="card">
          <div class="form-row">
            <label class="field field-wide">
              <span class="label" :title="T.browserPathTip">{{ T.browserPath }}</span>
              <input v-model="cfg.BrowserPath" type="text" :placeholder="T.browserPathPh" spellcheck="false" />
            </label>
          </div>
          <div class="form-row">
            <span class="label" :title="T.modeTip">{{ T.mode }}</span>
            <label class="radio"><input v-model="cfg.Headless" type="radio" :value="true" /> {{ T.modeHeadless }}</label>
            <label class="radio"><input v-model="cfg.Headless" type="radio" :value="false" /> {{ T.modeHeaded }}</label>
          </div>
          <div class="form-row">
            <span class="label" :title="T.replayBodyTip">{{ T.replayBody }}</span>
            <label class="switch sm">
              <input v-model="cfg.ReplayBody" type="checkbox" />
              <span class="slider"></span>
            </label>
            <span class="state" :class="cfg.ReplayBody ? 'on' : 'off'">{{ cfg.ReplayBody ? T.on : T.off }}</span>
          </div>
          <div class="form-row actions-row">
            <button class="btn primary" :disabled="saving || loadingCfg" @click="save">{{ saving ? T.saving : T.save }}</button>
            <span v-if="msg" class="msg" :class="{ err: msgErr }">{{ msg }}</span>
          </div>
        </div>
      </section>

      <!-- ── 节点状态页 ─────────────────────────────────────────── -->
      <section v-show="activeTab === 'nodes'" class="pane">
        <div class="card grow">
          <div class="toolbar">
            <button class="btn" :disabled="querying" @click="refreshStatus">{{ querying ? T.scanning : T.refresh }}</button>
          </div>
          <div class="table-wrap">
            <table v-if="nodeRows.length">
              <thead>
                <tr>
                  <th>{{ T.colNode }}</th>
                  <th>{{ T.colAddr }}</th>
                  <th>{{ T.colTakeover }}</th>
                  <th>{{ T.colBrowser }}</th>
                  <th>{{ T.colMode }}</th>
                  <th>{{ T.colReplay }}</th>
                  <th>{{ T.colTime }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in nodeRows" :key="row.uuid">
                  <td class="ellip" :title="row.uuid">{{ row.name || row.uuid }}</td>
                  <td class="ellip" :title="row.addr">{{ row.addr || '-' }}</td>
                  <td>
                    <span class="pill" :class="row.active ? 'ok' : 'dim'">{{ row.active ? T.tActive : T.tInactive }}</span>
                    <span v-if="row.error" class="err-text" :title="row.error">!</span>
                  </td>
                  <td class="ellip" :title="row.browserPath || row.detectedBrowser">
                    {{ row.browserPath || row.detectedBrowser || T.none }}
                  </td>
                  <td>{{ row.headless ? T.modeHeadless : T.modeHeaded }}</td>
                  <td>{{ row.replayBody ? T.on : T.off }}</td>
                  <td class="ellip">{{ row.updatedAt || '-' }}</td>
                </tr>
              </tbody>
            </table>
            <div v-else class="empty">{{ querying ? T.scanning : T.noNodes }}</div>
          </div>
        </div>
      </section>
    </main>
  </div>
</template>

<style>
/* iframe 内文档先建高度参照（README 3.8）：100vh 即宿主面板内部高度 */
html, body { height: 100%; margin: 0; padding: 0; overflow: hidden; }
#app { height: 100%; }
</style>

<style scoped>
.plugin-root {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  box-sizing: border-box;
  background: var(--tss-bg, #f6f8fb);
  color: var(--tss-fg, #1f2937);
  font: 13px/1.5 system-ui, 'Segoe UI', 'Microsoft YaHei', sans-serif;
}

.head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.head-main { flex: 1 1 auto; min-width: 0; display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; }
h1 { font-size: 16px; margin: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.subtitle { color: var(--tss-fg-dim, #64748b); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.chip {
  flex: 0 0 auto; font-size: 12px; padding: 2px 10px; border-radius: 999px;
  border: 1px solid var(--tss-border, #e2e8f0); color: var(--tss-fg-dim, #64748b);
}
.chip.ok { color: #15803d; border-color: #86efac; background: #f0fdf4; }
.chip.dim { color: var(--tss-fg-dim, #64748b); }
.chip.warn { color: #b45309; border-color: #fcd34d; background: #fffbeb; }
html[data-tss-mode='dark'] .chip.ok { color: #34d399; border-color: #14532d; background: #062018; }
html[data-tss-mode='dark'] .chip.warn { color: #fbbf24; border-color: #78350f; background: #1f1503; }

.tabs { display: flex; gap: 4px; flex: 0 0 auto; overflow-x: auto; }
.tab {
  flex: 0 0 auto; border: 1px solid transparent; background: transparent; color: var(--tss-fg-dim, #64748b);
  padding: 5px 14px; border-radius: 8px 8px 0 0; cursor: pointer; font-size: 13px;
}
.tab.on {
  color: var(--tss-primary, #2563eb); background: var(--tss-panel, #fff);
  border-color: var(--tss-border, #e2e8f0); border-bottom-color: transparent; font-weight: 600;
}

.body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.pane { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; gap: 8px; overflow: auto; }

.card {
  flex: 0 0 auto; background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #e2e8f0);
  border-radius: 10px; padding: 12px 14px; display: flex; flex-direction: column; gap: 10px;
}
.card.grow { flex: 1 1 auto; min-height: 0; }
.master-card { border-left: 4px solid var(--tss-primary, #2563eb); }

.master-row { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.master-text { flex: 1 1 260px; min-width: 0; }
.master-title { font-weight: 600; font-size: 14px; }
.tip { color: var(--tss-fg-dim, #64748b); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.state { flex: 0 0 auto; font-size: 12px; font-weight: 600; }
.state.on { color: #15803d; }
.state.off { color: var(--tss-fg-dim, #64748b); }
html[data-tss-mode='dark'] .state.on { color: #34d399; }
.hint { color: #b45309; font-size: 12px; }
html[data-tss-mode='dark'] .hint { color: #fbbf24; }

.form-row { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; }
.form-row .field { flex: 1 1 130px; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
.field-wide { flex: 1 1 320px; }
.label { font-size: 12px; color: var(--tss-fg-dim, #64748b); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
input[type='text'] {
  width: 100%; box-sizing: border-box; padding: 6px 9px; border-radius: 8px; font-size: 13px;
  border: 1px solid var(--tss-border, #e2e8f0); background: var(--tss-card, #fff); color: var(--tss-fg, #1f2937);
}
input[type='radio'] { accent-color: var(--tss-primary, #2563eb); }
.radio { display: inline-flex; align-items: center; gap: 4px; flex: 0 1 auto; min-width: 0; }

.switch { position: relative; display: inline-block; width: 42px; height: 22px; flex: 0 0 auto; }
.switch.sm { width: 34px; height: 18px; }
.switch input { opacity: 0; width: 0; height: 0; }
.slider {
  position: absolute; inset: 0; border-radius: 999px; cursor: pointer; transition: background 0.15s;
  background: var(--tss-border, #cbd5e1);
}
.slider::before {
  content: ''; position: absolute; width: 18px; height: 18px; left: 2px; top: 2px; border-radius: 50%;
  background: #fff; transition: transform 0.15s; box-shadow: 0 1px 2px rgba(0, 0, 0, 0.25);
}
.switch.sm .slider::before { width: 14px; height: 14px; }
.switch input:checked + .slider { background: var(--tss-primary, #2563eb); }
.switch.sm input:checked + .slider::before { transform: translateX(16px); }
.switch input:checked + .slider::before { transform: translateX(20px); }
.switch.sm input:checked + .slider::before { transform: translateX(16px); }

.actions-row { margin-top: 2px; }
.btn {
  flex: 0 0 auto; padding: 6px 16px; border-radius: 8px; font-size: 13px; cursor: pointer;
  border: 1px solid var(--tss-border, #e2e8f0); background: var(--tss-card, #fff); color: var(--tss-fg, #1f2937);
}
.btn.primary { background: var(--tss-primary, #2563eb); border-color: var(--tss-primary, #2563eb); color: #fff; font-weight: 600; }
.btn:disabled { opacity: 0.55; cursor: not-allowed; }
.msg { font-size: 12px; color: #15803d; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.msg.err { color: #dc2626; }
html[data-tss-mode='dark'] .msg { color: #34d399; }
html[data-tss-mode='dark'] .msg.err { color: #f87171; }

.toolbar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.table-wrap { flex: 1 1 auto; min-height: 120px; overflow: auto; }
table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
th, td { text-align: left; padding: 6px 8px; border-bottom: 1px solid var(--tss-border, #e2e8f0); white-space: nowrap; }
th { color: var(--tss-fg-dim, #64748b); font-weight: 600; position: sticky; top: 0; background: var(--tss-panel, #fff); }
td.ellip, .ellip { max-width: 220px; overflow: hidden; text-overflow: ellipsis; }
.pill { font-size: 11.5px; padding: 1px 8px; border-radius: 999px; border: 1px solid var(--tss-border, #e2e8f0); }
.pill.ok { color: #15803d; border-color: #86efac; background: #f0fdf4; }
.pill.dim { color: var(--tss-fg-dim, #64748b); }
html[data-tss-mode='dark'] .pill.ok { color: #34d399; border-color: #14532d; background: #062018; }
.err-text { color: #dc2626; font-weight: 700; margin-left: 4px; cursor: help; }
html[data-tss-mode='dark'] .err-text { color: #f87171; }
.empty { color: var(--tss-fg-dim, #64748b); text-align: center; padding: 28px 0; }
</style>
