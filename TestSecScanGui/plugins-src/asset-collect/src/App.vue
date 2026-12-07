<!--
  资产收集插件（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
  - 引擎配置：FOFA / 钟馗之眼 / Shodan 用**下拉框**切换编辑（避免三个引擎并排占用大量空间），
    保存时仍是三引擎全量（GetAssetCollectConfig / SaveAssetCollectConfig 控制器命令不变）；
  - 采集：多选引擎 + 数量 + 语法，AssetCollectQuery 走控制器并发查询；
  - 采集后的资产可**自动**或**手动**发送到「新建Web任务」扫描URL列表（tss.webTask.sendUrls）；
  - 按钮 全部小号（padding 3px 10px / 12px 字号）。
  多语言：宿主经 iframe src 的 ?lang=cn|en 注入，文案全部在 I18N 词典，模板不做硬编码。
-->
<template>
  <div class="acp-root" :class="{ dark: isDark }">
    <!-- 顶部标题栏 -->
    <header class="acp-hero">
      <div class="acp-hero-icon">A</div>
      <div>
        <div class="acp-hero-title">{{ i18n.title }}</div>
        <div class="acp-hero-sub">{{ i18n.subtitle }}</div>
      </div>
      <span class="acp-spacer"></span>
      <span class="acp-lang-chip">{{ locale.toUpperCase() }}</span>
    </header>

    <!-- ① 引擎配置（下拉切换引擎，一次只编辑一个） -->
    <section class="acp-card">
      <div class="acp-card-head">
        <span class="acp-card-title">{{ i18n.cfgTitle }}</span>
        <span class="acp-card-desc">{{ i18n.cfgDesc }}</span>
        <span class="acp-spacer"></span>
        <button class="acp-btn" :disabled="loadingCfg" @click="reloadConfig">{{ i18n.refresh }}</button>
      </div>
      <div class="acp-card-body">
        <div class="acp-grid">
          <div class="acp-field">
            <label>{{ i18n.cfgEngine }}</label>
            <select v-model="cfgEngineKey" class="acp-input">
              <option v-for="k in engineKeys" :key="k" :value="k">{{ engineLabel(k) }}</option>
            </select>
          </div>
          <div class="acp-field">
            <label>{{ i18n.cfgEnabled }}</label>
            <label class="acp-switch">
              <input type="checkbox" v-model="curEngine.Enabled" />
              <span class="acp-state" :class="{ on: curEngine.Enabled }">{{ curEngine.Enabled ? i18n.enabledOn : i18n.enabledOff }}</span>
            </label>
          </div>
          <div class="acp-field" v-if="cfgEngineKey === 'Fofa'">
            <label>{{ i18n.cfgEmail }}</label>
            <input class="acp-input" v-model.trim="curEngine.Email" :placeholder="i18n.phEmail" />
          </div>
          <div class="acp-field">
            <label>{{ i18n.cfgKey }}</label>
            <input class="acp-input" type="password" v-model.trim="curEngine.Key" :placeholder="keyPlaceholder" />
          </div>
          <div class="acp-field acp-field--grow">
            <label>{{ i18n.cfgApiBase }}</label>
            <input class="acp-input" v-model.trim="curEngine.ApiBase" :placeholder="curEngine.defApi" />
          </div>
        </div>
        <div class="acp-actions">
          <button class="acp-btn acp-btn-primary" :disabled="savingCfg" @click="saveConfig">{{ i18n.save }}</button>
          <span v-if="cfgSaved" class="acp-saved">{{ i18n.saved }}</span>
          <span class="acp-hint">{{ i18n.hintKeyKeep }}</span>
        </div>
      </div>
    </section>

    <!-- ② 采集 -->
    <section class="acp-card">
      <div class="acp-card-head">
        <span class="acp-card-title">{{ i18n.queryTitle }}</span>
      </div>
      <div class="acp-card-body">
        <div class="acp-grid">
          <div class="acp-field acp-field--grow">
            <label>{{ i18n.qEngines }}</label>
            <span class="acp-checks">
              <label v-for="k in engineKeys" :key="'q-' + k" class="acp-check">
                <input type="checkbox" v-model="engines[k].queryOn" />{{ engineLabel(k) }}
              </label>
            </span>
          </div>
          <div class="acp-field">
            <label>{{ i18n.qSize }}</label>
            <input class="acp-input acp-num" type="number" min="1" max="10000" v-model.number="querySize" />
          </div>
        </div>
        <div class="acp-grid">
          <div class="acp-field acp-field--grow">
            <label>{{ i18n.qQuery }}</label>
            <input class="acp-input" v-model.trim="queryString" :placeholder="i18n.phQuery" @keyup.enter="collect" />
          </div>
          <div class="acp-field">
            <label>&nbsp;</label>
            <button class="acp-btn acp-btn-primary" :disabled="collecting" @click="collect">
              {{ collecting ? i18n.collecting : i18n.collect }}
            </button>
          </div>
        </div>
        <label class="acp-check acp-auto">
          <input type="checkbox" v-model="autoSend" />
          {{ i18n.autoSend }}
        </label>
        <div class="acp-hint">{{ i18n.hintSyntax }}</div>
        <div v-if="queryErrors.length" class="acp-err">
          <div v-for="(e, i) in queryErrors" :key="i">⚠ {{ e.engine }}: {{ e.error }}</div>
        </div>
      </div>
    </section>

    <!-- ③ 结果 -->
    <section class="acp-card">
      <div class="acp-card-head">
        <span class="acp-card-title">{{ i18n.resultTitle }}</span>
        <span class="acp-spacer"></span>
        <select class="acp-input acp-batch" v-model="activeBatchId" @change="loadBatch">
          <option value="">{{ i18n.phSelectBatch }}</option>
          <option v-for="b in batches" :key="b.Id" :value="b.Id">
            {{ b.Time }} · [{{ b.Engines }}] {{ b.Query }} ({{ b.Total }})
          </option>
        </select>
        <button class="acp-btn" :disabled="!activeBatchId" @click="deleteBatch">{{ i18n.deleteBatch }}</button>
      </div>
      <div class="acp-card-body">
        <div class="acp-toolbar">
          <label class="acp-check">
            <input type="checkbox" :checked="allSelected" @change="toggleAll" />{{ i18n.selectAll }}
          </label>
          <span class="acp-selected">{{ i18n.selectedN.replace('{n}', String(selectedUrls.length)) }}</span>
          <span class="acp-spacer"></span>
          <button class="acp-btn" :disabled="!selectedUrls.length" @click="exportCsv">{{ i18n.exportN.replace('{n}', String(selectedUrls.length)) }}</button>
          <button class="acp-btn acp-btn-primary" :disabled="!selectedUrls.length" @click="sendSelectedToTask">
            {{ i18n.sendToTaskN.replace('{n}', String(selectedUrls.length)) }}
          </button>
        </div>
        <div class="acp-hint">{{ i18n.hintSendToTask }}</div>
        <div class="acp-table-wrap">
          <table class="acp-table">
            <thead>
              <tr>
                <th style="width:34px"></th>
                <th>URL</th>
                <th style="width:64px">Port</th>
                <th style="width:70px">{{ i18n.colProtocol }}</th>
                <th>{{ i18n.colTitle }}</th>
                <th>{{ i18n.colDomain }}</th>
                <th style="width:100px">{{ i18n.colLocation }}</th>
                <th style="width:70px">{{ i18n.colEngine }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in assets" :key="a.Host + ':' + a.Port"
                  :class="{ 'acp-row-sel': selectedKeys.has(selKey(a)) }" @click="toggleRow(a)">
                <td><input type="checkbox" :checked="selectedKeys.has(selKey(a))" @click.stop="toggleRow(a)" /></td>
                <td class="acp-mono">{{ a.Url }}</td>
                <td>{{ a.Port }}</td>
                <td>{{ a.Protocol }}</td>
                <td class="acp-ellipsis" :title="a.Title">{{ a.Title }}</td>
                <td class="acp-ellipsis" :title="a.Domain">{{ a.Domain }}</td>
                <td>{{ [a.Country, a.City].filter(Boolean).join(' / ') }}</td>
                <td>{{ a.Engine }}</td>
              </tr>
              <tr v-if="!assets.length">
                <td colspan="8" class="acp-empty">{{ i18n.noData }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- 消息条 -->
    <div v-if="msg" class="acp-msg" :class="{ err: msgErr }">{{ msg }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { sdk } from './tss'

// ── 多语言（宿主 ?lang= 注入，词典内嵌） ────────────────────────
const lang = (() => {
  try {
    const m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/)
    return m ? m[1] : 'cn'
  } catch { return 'cn' }
})()
const locale = ref(lang)

const I18N = {
  cn: {
    title: '资产收集', subtitle: '对接 FOFA / 钟馗之眼 / Shodan 空间搜索引擎，批量采集资产并一键导入扫描任务',
    refresh: '刷新', save: '保存配置', saved: '已保存',
    cfgTitle: '引擎配置', cfgDesc: 'API Key 留空 = 保持不变', cfgEngine: '引擎', cfgEnabled: '启用',
    enabledOn: '已启用', enabledOff: '已停用', cfgEmail: 'Email', cfgKey: 'API Key', cfgApiBase: 'API 地址',
    phEmail: 'FOFA 登录邮箱', phKey: '留空 = 保持不变',
    queryTitle: '采集', qEngines: '采集引擎', qSize: '数量', qQuery: '查询语法',
    phQuery: '如 domain="example.com"（各引擎语法略有差异）',
    collect: '采集', collecting: '采集中…',
    autoSend: '采集完成后自动发送到 新建Web任务 扫描URL列表',
    resultTitle: '采集结果', phSelectBatch: '选择批次', deleteBatch: '删除批次',
    selectAll: '全选', selectedN: '已选 {n} 条', exportN: '导出 CSV（{n}）',
    sendToTaskN: '发送到新建Web任务（{n}）',
    hintSyntax: '查询语法以各引擎官方文档为准；未启用的引擎不会参与采集',
    hintKeyKeep: 'API Key 只增不改：留空保存不会清掉控制器上已配置的 Key',
    hintSendToTask: '发送后宿主会切到「新建Web任务」，保存任务后 URL 自动注入扫描URL列表',
    colProtocol: '协议', colTitle: '标题', colDomain: '域名', colLocation: '位置', colEngine: '引擎',
    noData: '暂无数据，先在上方采集一次',
    okConfigSaved: '引擎配置已保存', okCollected: '采集完成，共 {n} 条资产',
    okSent: '已发送 {n} 条 URL 到新建Web任务', errSent: '发送失败',
    warnNoEngine: '请先在引擎配置里启用至少一个引擎', warnNoQuery: '请输入查询语法',
    errDelete: '删除批次失败',
  },
  en: {
    title: 'Asset Collect', subtitle: 'Query FOFA / ZoomEye / Shodan, batch collect assets and push them into a scan task',
    refresh: 'Refresh', save: 'Save', saved: 'Saved',
    cfgTitle: 'Engine Config', cfgDesc: 'Empty API Key = keep unchanged', cfgEngine: 'Engine', cfgEnabled: 'Enabled',
    enabledOn: 'On', enabledOff: 'Off', cfgEmail: 'Email', cfgKey: 'API Key', cfgApiBase: 'API Base',
    phEmail: 'FOFA account email', phKey: 'Empty = keep unchanged',
    queryTitle: 'Collect', qEngines: 'Engines', qSize: 'Size', qQuery: 'Query',
    phQuery: 'e.g. domain="example.com" (syntax varies by engine)',
    collect: 'Collect', collecting: 'Collecting…',
    autoSend: 'Auto send collected assets to New Web Task URL list',
    resultTitle: 'Results', phSelectBatch: 'Select a batch', deleteBatch: 'Delete',
    selectAll: 'All', selectedN: '{n} selected', exportN: 'Export CSV ({n})',
    sendToTaskN: 'Send to New Web Task ({n})',
    hintSyntax: 'Follow each engine’s official syntax; disabled engines are skipped',
    hintKeyKeep: 'API keys are add-only: saving with an empty key keeps the stored one',
    hintSendToTask: 'The host switches to New Web Task; URLs are injected after the task is saved',
    colProtocol: 'Proto', colTitle: 'Title', colDomain: 'Domain', colLocation: 'Location', colEngine: 'Engine',
    noData: 'No data yet — run a collect above',
    okConfigSaved: 'Engine config saved', okCollected: 'Collected {n} assets',
    okSent: 'Sent {n} URLs to New Web Task', errSent: 'Send failed',
    warnNoEngine: 'Enable at least one engine first', warnNoQuery: 'Enter a query first',
    errDelete: 'Failed to delete batch',
  },
} as const
const i18n = computed(() => I18N[locale.value === 'en' ? 'en' : 'cn'])

// ── 引擎配置（三引擎全量保存，下拉只切换当前编辑对象） ──────────
const engineKeys = ['Fofa', 'Zoomeye', 'Shodan'] as const
type EngineKey = (typeof engineKeys)[number]
interface EngineConf { Enabled: boolean; Email: string; Key: string; ApiBase: string; HasKey?: boolean; queryOn: boolean; defApi: string }

const engines = reactive<Record<EngineKey, EngineConf>>({
  Fofa:    { Enabled: false, Email: '', Key: '', ApiBase: '', queryOn: true, defApi: 'https://fofa.info/api/v1/search/all' },
  Zoomeye: { Enabled: false, Email: '', Key: '', ApiBase: '', queryOn: true, defApi: 'https://api.zoomeye.hk/host/search' },
  Shodan:  { Enabled: false, Email: '', Key: '', ApiBase: '', queryOn: true, defApi: 'https://api.shodan.io/shodan/host/search' },
})
const cfgEngineKey = ref<EngineKey>('Fofa')
const curEngine = computed<EngineConf>(() => engines[cfgEngineKey.value])

function engineLabel(k: string): string {
  const names: Record<string, string> = { Fofa: 'FOFA', Zoomeye: locale.value === 'en' ? 'ZoomEye' : '钟馗之眼', Shodan: 'Shodan' }
  return names[k] || k
}
const keyPlaceholder = computed(() => {
  if (curEngine.value.HasKey) return locale.value === 'en' ? 'Configured (empty = keep)' : '已配置（留空 = 保持不变）'
  return i18n.value.phKey
})

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 5000)
}
const msg = ref('')
const msgErr = ref(false)

const loadingCfg = ref(false)
const savingCfg = ref(false)
const cfgSaved = ref(false)

async function reloadConfig(): Promise<void> {
  loadingCfg.value = true
  try {
    const res = await sdk().tcpRequest.request('GetAssetCollectConfig', {}, 15000)
    const body = (res as any)?.Data ?? res
    if (body?.config) {
      for (const [k, v] of Object.entries(body.config as Record<string, any>)) {
        const e = (engines as any)[k]
        if (!e || !v) continue
        e.Enabled = !!v.Enabled
        e.Email = String(v.Email || '')
        e.ApiBase = String(v.ApiBase || '')
        e.Key = ''           // Key 脱敏不下发：留空 = 保持不变
        e.HasKey = !!v.HasKey
      }
    }
  } catch (e: any) {
    showMsg(i18n.value.refresh + ': ' + (e?.message || e), true)
  } finally {
    loadingCfg.value = false
  }
}

async function saveConfig(): Promise<void> {
  savingCfg.value = true
  try {
    const data: any = {}
    for (const [k, e] of Object.entries(engines)) {
      data[k] = { Enabled: !!e.Enabled, Email: String(e.Email || '').trim(), Key: String(e.Key || '').trim(), ApiBase: String(e.ApiBase || '').trim() }
    }
    await sdk().tcpRequest.request('SaveAssetCollectConfig', data, 15000)
    cfgSaved.value = true
    setTimeout(() => { cfgSaved.value = false }, 3000)
    showMsg(i18n.value.okConfigSaved)
  } catch (e: any) {
    showMsg(i18n.value.save + ': ' + (e?.message || e), true)
  } finally {
    savingCfg.value = false
  }
}

// ── 采集 ───────────────────────────────────────────────────────
const queryString = ref('')
const querySize = ref(100)
const collecting = ref(false)
const queryErrors = ref<Array<{ engine: string; error: string }>>([])
const autoSend = ref(true)

async function collect(): Promise<void> {
  const sel = engineKeys.filter((k) => engines[k].queryOn && engines[k].Enabled)
  if (!sel.length) { showMsg(i18n.value.warnNoEngine, true); return }
  if (!queryString.value.trim()) { showMsg(i18n.value.warnNoQuery, true); return }
  collecting.value = true
  queryErrors.value = []
  try {
    const res = await sdk().tcpRequest.request('AssetCollectQuery', {
      Engines: sel,
      Query: queryString.value.trim(),
      Size: Math.min(10000, Math.max(1, Number(querySize.value) || 100)),
    }, 120000)
    const body = (res as any)?.Data ?? res
    if (body?.success) {
      queryErrors.value = Array.isArray(body.errors) ? body.errors : []
      await loadBatchList()
      if (body.batch?.Id) {
        activeBatchId.value = body.batch.Id
        await loadBatch()
        // 采集后自动发送（用户勾选时）：把本批全部资产 URL 送进新建Web任务
        if (autoSend.value && assets.value.length) {
          await sendToTask(assets.value.map((a) => a.Url))
        }
      }
      showMsg(i18n.value.okCollected.replace('{n}', String(body.batch?.Total ?? 0)))
    } else {
      showMsg(String(body?.error || 'query failed'), true)
    }
  } catch (e: any) {
    collecting.value = false
    showMsg(String(e?.message || e), true)
  } finally {
    collecting.value = false
  }
}

// ── 批次与资产 ─────────────────────────────────────────────────
interface AssetItem { Host: string; Ip: string; Port: number; Protocol: string; Title: string; Domain: string; Country: string; City: string; Url: string; Engine: string }
const batches = ref<any[]>([])
const activeBatchId = ref('')
const assets = ref<AssetItem[]>([])
const selectedKeys = ref<Set<string>>(new Set())

const selKey = (a: AssetItem): string => a.Host + ':' + a.Port
const selectedUrls = computed(() => assets.value.filter((a) => selectedKeys.value.has(selKey(a))).map((a) => a.Url))
const allSelected = computed(() => assets.value.length > 0 && assets.value.every((a) => selectedKeys.value.has(selKey(a))))

function toggleAll(): void {
  selectedKeys.value = allSelected.value ? new Set() : new Set(assets.value.map(selKey))
}
function toggleRow(a: AssetItem): void {
  const s = new Set(selectedKeys.value)
  if (s.has(selKey(a))) s.delete(selKey(a))
  else s.add(selKey(a))
  selectedKeys.value = s
}

async function loadBatchList(): Promise<void> {
  try {
    const res = await sdk().tcpRequest.request('GetAssetBatchList', {}, 15000)
    const body = (res as any)?.Data ?? res
    if (body?.success) batches.value = Array.isArray(body.batches) ? body.batches : []
  } catch { /* 超时静默，下轮再拉 */ }
}

async function loadBatch(): Promise<void> {
  assets.value = []
  selectedKeys.value = new Set()
  if (!activeBatchId.value) return
  try {
    const res = await sdk().tcpRequest.request('GetAssetBatchData', { Id: activeBatchId.value }, 20000)
    const body = (res as any)?.Data ?? res
    if (body?.success && body.batch) assets.value = Array.isArray(body.batch.Assets) ? body.batch.Assets : []
  } catch { /* 静默 */ }
}

async function deleteBatch(): Promise<void> {
  if (!activeBatchId.value) return
  try {
    await sdk().tcpRequest.request('DeleteAssetBatch', { Id: activeBatchId.value }, 15000)
    activeBatchId.value = ''
    assets.value = []
    await loadBatchList()
  } catch (e: any) {
    showMsg(i18n.value.errDelete + ': ' + (e?.message || e), true)
  }
}

// ── 发送到新建Web任务（手动按钮 / 采集后自动） ──────────────────
async function sendToTask(urls: string[]): Promise<void> {
  const clean = (Array.isArray(urls) ? urls : [urls]).map((u) => String(u || '').trim()).filter(Boolean)
  if (!clean.length) return
  try {
    await sdk().webTask.sendUrls(clean)
    showMsg(i18n.value.okSent.replace('{n}', String(clean.length)))
  } catch (e: any) {
    showMsg(i18n.value.errSent + ': ' + (e?.message || e), true)
  }
}
function sendSelectedToTask(): void { void sendToTask(selectedUrls.value) }

// ── 导出 CSV ───────────────────────────────────────────────────
async function exportCsv(): Promise<void> {
  const rows = [['Url', 'Host', 'Ip', 'Port', 'Protocol', 'Title', 'Domain', 'Country', 'City', 'Engine']]
  for (const a of assets.value) {
    if (!selectedKeys.value.has(selKey(a))) continue
    rows.push([a.Url, a.Host, a.Ip, String(a.Port), a.Protocol, a.Title, a.Domain, a.Country, a.City, a.Engine])
  }
  const csv = '\uFEFF' + rows.map((r) => r.map((c) => '"' + String(c || '').replace(/"/g, '""') + '"').join(',')).join('\r\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'assets-' + Date.now() + '.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}

// ── 主题跟随（2026-09-27）：消费宿主下发的真实模式（theme:changed payload.mode）──
// 2026-09-26 版用 theme.getMode()（旧宿主返回的是主题名），激活「暗夜蓝」等插件
// 暗色主题时会误判为白天；现以 payload.mode（base=dark → 'dark'）为准，暗色样式
// 由 CSS 的 html[data-tss-mode="dark"] 覆盖段承担（SDK 把当前模式写到 <html> 上）。
const isDark = ref(false)
let offTheme: (() => void) | null = null

// ── 初始化：注册挂载入口 + 拉配置 + 拉批次 ─────────────────────
onMounted(async () => {
  try {
    // 声明左侧「动态插件」分区入口（open 留空 = 打开本插件自身页签）
    void sdk().mounts?.register?.({ mountPoint: 'dynamic_plugins', title: i18n.value.title, open: '' })
  } catch { /* 宿主不支持时忽略 */ }
  // 跟随宿主主题（theme:changed payload.mode：'light'|'dark'，SDK 也会同步到 data-tss-mode）
  try {
    offTheme = sdk().theme.onChange((payload: any) => {
      isDark.value = (payload?.mode || 'light') === 'dark'
    })
  } catch { /* 宿主不支持时忽略 */ }
  await reloadConfig()
  await loadBatchList()
})
</script>

<style scoped>
.acp-root { min-height: 100%; padding: 12px 14px; box-sizing: border-box; display: flex; flex-direction: column; gap: 12px; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; }

.acp-hero { display: flex; align-items: center; gap: 10px; }
.acp-hero-icon { width: 34px; height: 34px; border-radius: 8px; background: linear-gradient(135deg, #0284c7, #22d3ee); color: #fff; font-weight: 700; display: flex; align-items: center; justify-content: center; }
.acp-hero-title { font-size: 16px; font-weight: 700; color: #0f172a; }
.acp-hero-sub { font-size: 12px; color: #94a3b8; }
.acp-lang-chip { font-size: 11px; color: #64748b; border: 1px solid #e2e8f0; border-radius: 999px; padding: 2px 8px; }
.acp-spacer { flex: 1 1 auto; }

.acp-card { border: 1px solid #e3e8ef; border-radius: 10px; background: #fff; overflow: hidden; }
.acp-card-head { display: flex; align-items: center; gap: 10px; padding: 8px 12px; background: #f8fafc; border-bottom: 1px solid #eef2f7; }
.acp-card-title { font-size: 13.5px; font-weight: 700; color: #334155; }
.acp-card-desc { font-size: 12px; color: #94a3b8; }
.acp-card-body { padding: 10px 12px; }

.acp-grid { display: flex; flex-wrap: wrap; gap: 10px 14px; margin-bottom: 10px; }
.acp-field { display: flex; flex-direction: column; gap: 4px; min-width: 130px; }
.acp-field--grow { flex: 1 1 240px; }
.acp-field > label { font-size: 12px; font-weight: 600; color: #64748b; }

.acp-input {
  height: 28px; padding: 3px 8px; font-size: 12.5px; color: #0f172a;
  background: #fff; border: 1px solid #d7dee8; border-radius: 6px; box-sizing: border-box;
}
.acp-input:focus { outline: none; border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37, 99, 235, .14); }
.acp-num { width: 100px; }
.acp-batch { max-width: 320px; }

.acp-switch { display: inline-flex; align-items: center; gap: 6px; cursor: pointer; }
.acp-switch input { accent-color: #2563eb; }
.acp-state { font-size: 11.5px; padding: 1px 8px; border-radius: 999px; background: #f1f5f9; color: #64748b; }
.acp-state.on { background: #eff6ff; color: #1d4ed8; }

.acp-checks { display: inline-flex; gap: 12px; flex-wrap: wrap; }
.acp-check { display: inline-flex; align-items: center; gap: 4px; font-size: 12.5px; color: #475569; cursor: pointer; }
.acp-check input { accent-color: #2563eb; }
.acp-auto { display: inline-flex; margin: 2px 0 6px; font-size: 12.5px; color: #1d4ed8; }

/* 小号按钮：全局统一（用户反馈原按钮过大） */
.acp-btn {
  padding: 3px 10px; font-size: 12px; border-radius: 6px; cursor: pointer;
  border: 1px solid #d7dee8; background: #fff; color: #334155; transition: all .12s;
  white-space: nowrap;
}
.acp-btn:hover:not(:disabled) { border-color: #2563eb; color: #2563eb; }
.acp-btn:disabled { opacity: .5; cursor: not-allowed; }
.acp-btn-primary { background: #2563eb; border-color: #2563eb; color: #fff; }
.acp-btn-primary:hover:not(:disabled) { background: #1d4ed8; border-color: #1d4ed8; color: #fff; }

.acp-actions { display: flex; align-items: center; gap: 10px; }
.acp-saved { font-size: 12px; color: #16a34a; }
.acp-hint { font-size: 11.5px; color: #94a3b8; }

.acp-err { padding: 6px 10px; font-size: 12px; color: #b45309; border: 1px solid #fcd34d; border-radius: 6px; background: #fffbeb; margin-bottom: 8px; }

.acp-toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; flex-wrap: wrap; }
.acp-selected { font-size: 12px; color: #64748b; }

.acp-table-wrap { max-height: 420px; overflow: auto; border: 1px solid #eef2f7; border-radius: 8px; }
.acp-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.acp-table th { position: sticky; top: 0; padding: 5px 8px; text-align: left; font-weight: 600; color: #475569; background: #f8fafc; border-bottom: 1px solid #e2e8f0; }
.acp-table td { padding: 4px 8px; color: #1e293b; border-bottom: 1px solid #f1f5f9; }
.acp-table tbody tr { cursor: pointer; }
.acp-table tbody tr:hover { background: #f8fafc; }
.acp-row-sel { background: #eff6ff; }
.acp-mono { font-family: Consolas, Menlo, Monaco, monospace; font-size: 11.5px; }
.acp-ellipsis { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acp-empty { text-align: center; color: #94a3b8; padding: 18px 0; }

.acp-msg { position: fixed; right: 16px; bottom: 16px; padding: 8px 14px; border-radius: 8px; background: #ecfdf5; color: #047857; border: 1px solid #a7f3d0; font-size: 12.5px; z-index: 99; box-shadow: 0 4px 14px rgba(0,0,0,.12); }
.acp-msg.err { background: #fef2f2; color: #b91c1c; border-color: #fecaca; }
</style>

<style scoped>
/* 暗色主题（宿主 theme:changed 跟随，2026-09-26） */
html[data-tss-mode="dark"] .acp-root { background: #0a0f1a; color: #d9e2ef; }
html[data-tss-mode="dark"] .acp-root .acp-hero-title { color: #e2e8f0; }
html[data-tss-mode="dark"] .acp-root .acp-card { background: #101828; border-color: #1b2436; }
html[data-tss-mode="dark"] .acp-root .acp-card-head { background: #0c1220; border-bottom-color: #1b2436; }
html[data-tss-mode="dark"] .acp-root .acp-card-title { color: #cbd5e1; }
html[data-tss-mode="dark"] .acp-root .acp-input { background: #0a101d; border-color: #1c2942; color: #d9e2ef; }
html[data-tss-mode="dark"] .acp-root .acp-input:focus { border-color: #0ea5e9; box-shadow: 0 0 0 2px rgba(14, 165, 233, .2); }
html[data-tss-mode="dark"] .acp-root .acp-btn { background: #0f1728; border-color: #1c2942; color: #c9d6e8; }
html[data-tss-mode="dark"] .acp-root .acp-btn:hover:not(:disabled) { border-color: #0ea5e9; color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-root .acp-btn-primary { background: #0284c7; border-color: #0284c7; color: #fff; }
html[data-tss-mode="dark"] .acp-root .acp-btn-primary:hover:not(:disabled) { background: #0ea5e9; }
html[data-tss-mode="dark"] .acp-root .acp-check { color: #a9b8cf; }
html[data-tss-mode="dark"] .acp-root .acp-auto { color: #7dd3fc; }
html[data-tss-mode="dark"] .acp-root .acp-hint { color: #5b6b8c; }
html[data-tss-mode="dark"] .acp-root .acp-state { background: #16203a; color: #8fa0b8; }
html[data-tss-mode="dark"] .acp-root .acp-state.on { background: #06202c; color: #22d3ee; }
html[data-tss-mode="dark"] .acp-root .acp-table-wrap { border-color: #1b2436; }
html[data-tss-mode="dark"] .acp-root .acp-table th { background: #0c1220; color: #b3c2d9; border-bottom-color: #1b2436; }
html[data-tss-mode="dark"] .acp-root .acp-table td { color: #c9d6e8; border-bottom-color: #131c30; }
html[data-tss-mode="dark"] .acp-root .acp-table tbody tr:hover { background: #0f1a2e; }
html[data-tss-mode="dark"] .acp-root .acp-row-sel { background: #0c2233; }
html[data-tss-mode="dark"] .acp-root .acp-empty { color: #5b6b8c; }
html[data-tss-mode="dark"] .acp-root .acp-err { background: #260f10; color: #f87171; border-color: #7f1d1d; }
</style>
