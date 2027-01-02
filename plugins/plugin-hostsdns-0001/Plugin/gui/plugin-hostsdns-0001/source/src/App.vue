<!--
  Hosts/DNS 管理工具（TestSecScan 第三方 GUI 插件，原生 Vue3 + Vite 构建）
  ─────────────────────────────────────────────────────────────────────────────
  三 Tab：Hosts（整文覆盖编辑，铺满）/ DNS（按网卡分别查看与设置）/ 说明。
  目标栏全局共享：GUI 本机 / 控制器 / 各扫描节点·AiAgent 实例（唯一 UUID 区分，
  多实例各占一项）/ 自定义 UUID；切换目标自动读取该节点的 Hosts 与 DNS。
  目标：GUI 本机（宿主主进程 IPC）/ 控制器 / 扫描节点 / AiAgent（控制器 HostsDnsOp 转发）。
  主题：全部样式使用宿主 --tss-* 语义变量（主题中心切白天/夜间零改动跟随）；
  配色采用蓝/青/绿系（刻意避开紫色系）。
  多语言：宿主经 iframe src 的 ?lang=cn|en 注入，文案在 src/i18n.ts；
  长说明文案一律进 TipBubble 气球（2026-09-28：副标题与操作须知不再常驻占版面）。
-->
<template>
  <div class="ahm-root">
    <header class="ahm-hero">
      <div class="ahm-hero-icon">H</div>
      <div class="ahm-hero-text">
        <div class="ahm-hero-title">
          {{ t.title }}
          <TipBubble :content="t.subtitle" />
        </div>
      </div>
      <span class="ahm-spacer"></span>
      <!-- 状态芯片 = **本插件自身**的启用状态（tss.system.getPluginState，与「插件商店」的
           已启用/已停用同源）。2026-10-13 用户要求：此前这里显示控制器 TCP 连接状态
           （已连接/未连接），对第三方插件页属于"宿主的东西混进插件界面"，且与插件状态是两回事。 -->
      <TipBubble :content="t.stateTip">
        <span class="ahm-state" :class="pluginEnabled ? 'on' : 'off'">{{ pluginEnabled ? t.stateOn : t.stateOff }}</span>
      </TipBubble>
      <span class="ahm-lang-chip">{{ locale.toUpperCase() }}</span>
    </header>

    <!-- 目标栏：目标节点下拉（唯一 UUID 区分多实例）+ 自动读取 + 重新读取 -->
    <div class="ahd-card ahm-targetbar">
      <div class="ahm-target-row">
        <label class="ahm-label-row">
          <span class="ahm-label">{{ t.targetLabel }}</span>
          <TipBubble :content="t.targetTip" />
        </label>
        <select v-model="targetValue" class="ahm-input ahm-select">
          <optgroup :label="t.groupCommon">
            <option value="gui">{{ t.targetGui }}</option>
            <option value="controller">{{ t.targetCtl }}</option>
          </optgroup>
          <optgroup v-if="knownScan.length" :label="t.groupScan">
            <option v-for="n in knownScan" :key="'scan:' + n.uuid" :value="'scan:' + n.uuid">
              {{ n.hostname ? fmt(t.targetOptScanHost, { uuid: n.uuid, host: n.hostname }) : fmt(t.targetOptScan, { uuid: n.uuid }) }}
            </option>
          </optgroup>
          <optgroup v-if="knownAi.length" :label="t.groupAi">
            <option v-for="n in knownAi" :key="'aiagent:' + n.uuid" :value="'aiagent:' + n.uuid">
              {{ n.hostname ? fmt(t.targetOptAiHost, { uuid: n.uuid, host: n.hostname }) : fmt(t.targetOptAi, { uuid: n.uuid }) }}
            </option>
          </optgroup>
          <optgroup :label="t.groupCustom">
            <option value="custom">{{ t.targetCustom }}</option>
          </optgroup>
        </select>
        <template v-if="targetValue === 'custom'">
          <label class="ahm-label-row ahm-custom-type">
            <span class="ahm-label">{{ t.customTypeLabel }}</span>
            <select v-model="customType" class="ahm-input ahm-select ahm-select--type">
              <option value="scan">{{ t.customTypeScan }}</option>
              <option value="aiagent">{{ t.customTypeAi }}</option>
            </select>
          </label>
          <input v-model.trim="customUuid" class="ahm-input ahm-custom-uuid" :placeholder="t.customUuidPh" spellcheck="false" />
        </template>
        <button class="ahm-btn ahm-btn-primary" :disabled="loading" @click="load">
          {{ loading ? t.loading : t.loadBtn }}
        </button>
        <TipBubble :content="t.autoLoadTip" />
        <TipBubble :content="t.refreshNodesTip" placement="bottom">
          <button class="ahm-btn" @click="refreshNodes">{{ t.refreshNodesBtn }}</button>
        </TipBubble>
        <TipBubble :content="t.reloadTip" />
      </div>
      <div class="ahm-target-hints">
        <div v-if="msg" class="ahm-msg-inline" :class="{ err: msgErr }">{{ msg }}</div>
        <span v-else-if="manualReadHint" class="ahm-hint ahm-hint-pending">{{ t.manualReadHint }}</span>
        <span v-else class="ahm-hint">{{ nodesHintText }}</span>
      </div>
    </div>

    <nav class="ahm-tabs">
      <button v-for="tab in TABS" :key="tab.key" class="ahm-tab"
              :class="{ active: activeTab === tab.key }" @click="activeTab = tab.key">
        {{ t[tab.label] }}
      </button>
    </nav>

    <main class="ahm-body">
      <HostsTab v-if="activeTab === 'hosts'" :hosts-text="hostsText" :loaded-at="loadedAt" :saving="savingHosts"
                @update:hosts-text="hostsText = $event" @save="saveHosts" />
      <DnsTab v-else-if="activeTab === 'dns'" :adapters="adapters" :global-mode="dnsGlobalMode"
              :global-text="dnsGlobalText" :loaded-at="loadedAt" :saving="savingDns"
              @update:global-text="dnsGlobalText = $event" @save="saveDns" />
      <AboutTab v-else class="ahm-scroll" />
    </main>

    <!-- 操作须知（紧凑一行，全文进气球） -->
    <div class="ahm-warn">
      <b>{{ t.warnTitle }}：</b>
      <span>{{ t.warnShort }}</span>
      <TipBubble :content="t.warnText" />
    </div>

    <!-- 保存确认弹窗（自绘：iframe sandbox 无 allow-modals，window.confirm 被静默拦截） -->
    <ConfirmDialog :open="confirmBox.open" :title="t.confirmTitle" :message="confirmBox.message"
                   :confirm-text="t.btnConfirm" :cancel-text="t.btnCancel"
                   @confirm="settleConfirm(true)" @cancel="settleConfirm(false)" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { sdk } from './tss'
import type { DnsAdapter } from './tss'
import type { AdapterEdit, NodeEntry } from './types'
import { fmt, i18n, locale } from './i18n'
import HostsTab from './components/HostsTab.vue'
import DnsTab from './components/DnsTab.vue'
import AboutTab from './components/AboutTab.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import TipBubble from './components/TipBubble.vue'

const t = i18n.value

const TABS = [
  { key: 'hosts', label: 'tabHosts' },
  { key: 'dns', label: 'tabDns' },
  { key: 'about', label: 'tabAbout' },
] as const
type TabKey = (typeof TABS)[number]['key']
/** 初始页签支持 ?tab=hosts|dns|about 深链（默认 Hosts） */
const activeTab = ref<TabKey>((() => {
  try {
    const m = (globalThis.location.search || '').match(/[?&]tab=(hosts|dns|about)/)
    return (m ? m[1] : 'hosts') as TabKey
  } catch { return 'hosts' as TabKey }
})())

/** hosts 逻辑键：跨平台路径由宿主解析（插件不拼平台路径） */
const HOSTS_KEY = 'system.hosts'
/** 全局兜底网卡的展示名（与宿主 DNSAdapter 的约定一致） */
const dnsGlobalName = ref('__global__')

/** 本插件自身的启用状态（宿主「插件商店 > 插件管理」，SDK ≥1.9.0；页面可见时通常为已启用） */
const pluginEnabled = ref(true)
let offPluginState: (() => void) | null = null
let offGetSetConfig: (() => void) | null = null

// ── 目标节点 ─────────────────────────────────────────────────────────
/** 在线节点清单（主数据源：tss.system.getOnlineNodes 拉取控制器在线连接表；
 *  GetSetConfig 推送仅作增量兜底），多实例按唯一 UUID 各占一项（类型见 types.ts） */
const knownScan = ref<NodeEntry[]>([])
const knownAi = ref<NodeEntry[]>([])
/** 清单来源：true=控制器在线列表（拉取成功） false=GetSetConfig 推送收集 */
const nodesFromQuery = ref(false)

/** 目标下拉值：gui | controller | scan:<uuid> | aiagent:<uuid> | custom */
const targetValue = ref('controller')
const customType = ref<'scan' | 'aiagent'>('scan')
const customUuid = ref('')

function currentTarget(): string {
  if (targetValue.value === 'custom') {
    return (customType.value === 'scan' ? 'scan:' : 'aiagent:') + customUuid.value.trim()
  }
  return targetValue.value
}

/** 本机目标（host=gui）：走通用文件能力 tss.fs；其余目标走跨节点 tss.hostsdns */
function isLocalTarget(): boolean {
  return targetValue.value === 'gui'
}

/** 确认弹窗与提示里的目标名（人类可读） */
function targetName(): string {
  const v = targetValue.value
  if (v === 'gui') return t.targetNameGui
  if (v === 'controller') return t.targetNameCtl
  let type = ''
  let uuid = ''
  if (v.startsWith('scan:')) { type = 'scan'; uuid = v.slice(5) }
  else if (v.startsWith('aiagent:')) { type = 'aiagent'; uuid = v.slice(8) }
  else if (v === 'custom') { type = customType.value; uuid = customUuid.value.trim() }
  return type === 'scan' ? fmt(t.targetNameScan, { uuid }) : fmt(t.targetNameAi, { uuid })
}

const nodesHintText = computed(() => {
  if (knownScan.value.length || knownAi.value.length) {
    const src = nodesFromQuery.value ? t.nodesSrcQuery : t.nodesSrcPush
    return fmt(t.nodesHint, { scan: String(knownScan.value.length), ai: String(knownAi.value.length), src })
  }
  return t.nodesHintEmpty
})

/** 从控制器拉取当前在线节点清单（全量替换；GetSetConfig 推送仅作增量兜底） */
async function refreshNodes(): Promise<void> {
  try {
    const res = await sdk().system?.getOnlineNodes?.()
    if (res?.ok) {
      const map = (n: any): NodeEntry => ({ uuid: String(n?.uuid || ''), name: String(n?.name || ''), hostname: String(n?.hostname || '') })
      knownScan.value = (res.scanNodes || []).map(map).filter((n) => n.uuid)
      knownAi.value = (res.aiAgents || []).map(map).filter((n) => n.uuid)
      nodesFromQuery.value = true
    }
  } catch { /* 降级：继续用推送收集的清单（老版本宿主 SDK 无此能力） */ }
}

function extractNode(entry: any): NodeEntry | null {
  if (!entry || typeof entry !== 'object') return null
  const uuid = String(entry.NodeUUID || entry.NodeUuid || entry.Uuid || entry.uuid || entry.UUID || '')
  if (!uuid) return null
  return { uuid, name: String(entry.NodeName || entry.nodeName || ''), hostname: String(entry.Hostname || entry.hostname || '') }
}

function mergeNodes(list: NodeEntry[], arr: any[]): NodeEntry[] {
  const map = new Map<string, NodeEntry>()
  list.forEach((n) => map.set(n.uuid, n))
  arr.forEach((e) => { const n = extractNode(e); if (n) map.set(n.uuid, n) })
  return Array.from(map.values())
}

function collectNodes(payload: any): void {
  try {
    const data = (payload && (payload.Data || payload)) || {}
    const scanArr = data.ScanNodeArr || data.scanNodeArr
    const aiArr = data.AiAgentArr || data.aiAgentArr
    if (Array.isArray(scanArr)) knownScan.value = mergeNodes(knownScan.value, scanArr)
    if (Array.isArray(aiArr)) knownAi.value = mergeNodes(knownAi.value, aiArr)
  } catch { /* 结构变化时静默（UUID 仍可在「其他」里手输） */ }
}

// ── 共享数据（两个页签同一份读取结果） ───────────────────────────────
const hostsText = ref('')
/** 按网卡明细（编辑态：DnsText=每行一个 DNS 的文本框内容，类型见 types.ts） */
const adapters = ref<AdapterEdit[]>([])
/** 后端未返回网卡明细（老版本）时退化为全局统一设置 */
const dnsGlobalMode = ref(false)
const dnsGlobalText = ref('')
const loadedAt = ref('')
const loading = ref(false)
const savingHosts = ref(false)
const savingDns = ref(false)
const msg = ref('')
const msgErr = ref(false)
/** 本次加载跳过了自动读取（提示用户点「重新读取」） */
const manualReadHint = ref(false)

// ── 自动读取策略：只在**首次加载插件页**时读一次 ─────────────────────
// 插件页 iframe 由宿主常驻挂载（v-show），GUI 每次启动/重载都会让本页 onMounted 再跑一遍。
// 若在这里无条件 load()，每次 GUI 重载都会去目标机器读一次 hosts+DNS —— 控制器日志里
// 成串的读取/沙箱拒绝记录就是这么来的（用户实测报障）。改为：
//   首次加载（本机未留标记）→ 读一次；之后加载 → 不读，提示用户手动「重新读取」。
// 标记放 localStorage：iframe 是 tss-plugin://<插件id> 标准安全源（sandbox 含 allow-same-origin），
// 同一插件页永久同源，宿主重启后仍然有效。存储不可用时退化为"每次加载读一次"（不影响功能）。
const AUTO_READ_KEY = 'tss.plugin-hostsdns-0001.auto-read-done'
function hasAutoRead(): boolean {
  try { return globalThis.localStorage?.getItem(AUTO_READ_KEY) === '1' } catch { return false }
}
function markAutoRead(): void {
  try { globalThis.localStorage?.setItem(AUTO_READ_KEY, '1') } catch { /* 存储被禁用：退化为每次加载读一次 */ }
}

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  if (text) setTimeout(() => { if (msg.value === text) msg.value = '' }, 8000)
}

/** 权限类失败（沙箱未放行）时，把"去哪开权限"的指引追加到消息里（宿主文案已含路径，这里补一条完整指引）。 */
function permAwareText(text: string): string {
  if (/未开启|沙箱|sandbox|permission|FS_CAPABILITY_DENIED/i.test(text)) {
    return `${text}  ${t.permHint}`
  }
  return text
}

// ── 自绘确认弹窗（2026-09-28） ───────────────────────────────────────
// 宿主 iframe sandbox 无 allow-modals：window.confirm 被 Chromium 静默拦截返回 false，
// 点击「保存」直接 return 毫无反应——改用插件内自绘弹窗（Promise 语义）。
const confirmBox = ref<{ open: boolean; message: string; resolve: ((v: boolean) => void) | null }>({
  open: false, message: '', resolve: null,
})

function askConfirm(message: string): Promise<boolean> {
  return new Promise((resolve) => {
    confirmBox.value = { open: true, message, resolve }
  })
}

function settleConfirm(v: boolean): void {
  confirmBox.value.resolve?.(v)
  confirmBox.value = { open: false, message: '', resolve: null }
}

/** 保存结果经宿主 ui.notify 全局提示（顶部行内消息 showMsg 之外的双保险，更显眼） */
function notifyHost(text: string): void {
  try { void sdk().ui?.notify?.(text) } catch { /* 宿主不支持时忽略（已有行内消息） */ }
}

/** 读结果 → 拆成 hosts 文本 + 按网卡明细（本机与远端回调都归一化成同一形状） */
function applyReadResult(res: any): void {
  hostsText.value = String(res?.hosts ?? '')
  const list: DnsAdapter[] = Array.isArray(res?.dnsAdapters) ? res.dnsAdapters : []
  adapters.value = list.map((a) => ({
    Name: String(a.Name || ''),
    Index: Number(a.Index) || 0,
    DnsText: (a.Dns || []).join('\n'),
  })).filter((a) => a.Name)
  dnsGlobalMode.value = adapters.value.length === 0
  dnsGlobalText.value = (Array.isArray(res?.dns) ? res.dns : []).join('\n')
}

let loadSeq = 0
async function load(): Promise<void> {
  manualReadHint.value = false
  const seq = ++loadSeq
  const target = currentTarget()
  if (target.endsWith(':')) { showMsg(fmt(t.loadErr, { msg: t.customUuidPh }), true); return }
  loading.value = true
  try {
    let res: any
    if (isLocalTarget()) {
      // ── 本机：通用文件能力（逻辑键 system.hosts）+ DNS 语义化能力 ──
      // 为什么用 tss.fs 而非 tss.hostsdns：宿主对"本机"两套能力都在，但本机读写本机文件
      // 用通用文件能力语义更清晰，且与"插件目录沙箱"按来源端（gui）登记同一套。
      const hres: any = await sdk().fs!.readFile(HOSTS_KEY)
      if (seq !== loadSeq) return
      res = { ok: true, hosts: String(hres?.data ?? ''), dnsAdapters: [] as DnsAdapter[], dns: [] as string[], error: '' }
      // DNS 读失败不阻断 hosts 展示（两者授权独立）
      try {
        const dres: any = await sdk().fs!.dnsGet()
        res.dnsAdapters = Array.isArray(dres?.dnsAdapters) ? dres.dnsAdapters : []
      } catch (e: any) {
        res.error = String(e?.message || e)
      }
    } else {
      // ── 远端：跨节点能力（控制器 HostsDnsOp 转发到 controller/scan/aiagent）──
      res = await sdk().hostsdns!.get(target)
    }
    if (seq !== loadSeq) return // 目标已切换，丢弃过期响应
    if (res?.ok) {
      applyReadResult(res)
      loadedAt.value = new Date().toLocaleTimeString()
      if (res.error) showMsg(permAwareText(String(res.error)), false)
      else msg.value = ''
    } else {
      showMsg(permAwareText(fmt(t.loadErr, { msg: String(res?.error || 'unknown') })), true)
      // 目标节点已下线时自动纠偏节点清单（在线列表里把它移除）
      if (String(res?.error || '').includes('node offline')) void refreshNodes()
    }
  } catch (e: any) {
    if (seq === loadSeq) showMsg(permAwareText(fmt(t.loadErr, { msg: String(e?.message || e) })), true)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

// 切换目标自动读取；自定义 UUID 输入防抖后自动读取（未输入时不触发，避免误报错）
watch(targetValue, () => {
  if (targetValue.value === 'custom' && !customUuid.value.trim()) return
  void load()
})
watch(customType, () => {
  if (targetValue.value === 'custom' && customUuid.value.trim()) void load()
})
let uuidTimer: ReturnType<typeof setTimeout> | null = null
watch(customUuid, () => {
  if (targetValue.value !== 'custom') return
  if (uuidTimer) clearTimeout(uuidTimer)
  const uuid = customUuid.value.trim()
  if (!uuid) return
  uuidTimer = setTimeout(() => { if (customUuid.value.trim() === uuid) void load() }, 600)
})

async function saveHosts(): Promise<void> {
  if (currentTarget().endsWith(':')) { showMsg(fmt(t.savedErr, { msg: t.customUuidPh }), true); return }
  if (!(await askConfirm(fmt(t.saveConfirmHosts, { target: targetName() })))) return
  savingHosts.value = true
  try {
    if (isLocalTarget()) {
      // 整文覆盖本机 hosts（授权走插件目录沙箱 gui 端，未开写权限会被拒且不落盘）
      await sdk().fs!.writeFile(HOSTS_KEY, hostsText.value)
    } else {
      const res = await sdk().hostsdns!.set(currentTarget(), { hosts: hostsText.value })
      if (res && res.ok === false) throw new Error(String(res.error || 'unknown'))
    }
    showMsg(t.savedOk)
    notifyHost(t.savedOk)
    await load() // 保存后回读确认
  } catch (e: any) {
    const m = String(e?.message || e)
    showMsg(permAwareText(fmt(t.savedErr, { msg: m })), true)
    notifyHost(fmt(t.savedErr, { msg: m }))
  } finally {
    savingHosts.value = false
  }
}

async function saveDns(): Promise<void> {
  if (currentTarget().endsWith(':')) { showMsg(fmt(t.savedErr, { msg: t.customUuidPh }), true); return }
  const globalMode = dnsGlobalMode.value
  const confirmText = globalMode
    ? fmt(t.saveConfirmDnsGlobal, { target: targetName() })
    : fmt(t.saveConfirmDns, { target: targetName() })
  if (!(await askConfirm(confirmText))) return
  savingDns.value = true
  try {
    // 按网卡定向：空 Dns = 该网卡还原自动获取（DHCP）
    const splitLines = (s: string): string[] => s.split(/\r?\n/).map((x) => x.trim()).filter(Boolean)
    const list: DnsAdapter[] = globalMode
      ? adapters.value.length
        ? adapters.value.map((a) => ({ Name: a.Name, Index: a.Index, Dns: splitLines(a.DnsText || '') }))
        : [{ Name: dnsGlobalName.value, Index: 0, Dns: splitLines(dnsGlobalText.value) }]
      : adapters.value.map((a) => ({ Name: a.Name, Index: a.Index, Dns: splitLines(a.DnsText) }))
    if (isLocalTarget()) {
      await sdk().fs!.dnsSet(list)
    } else {
      const res = await sdk().hostsdns!.set(currentTarget(), { dnsAdapters: list })
      if (res && res.ok === false) throw new Error(String(res.error || 'unknown'))
    }
    showMsg(t.savedOk)
    notifyHost(t.savedOk)
    await load() // 保存后回读确认
  } catch (e: any) {
    const m = String(e?.message || e)
    showMsg(permAwareText(fmt(t.savedErr, { msg: m })), true)
    notifyHost(fmt(t.savedErr, { msg: m }))
  } finally {
    savingDns.value = false
  }
}

onMounted(async () => {
  try {
    void sdk().mounts?.register?.({ mountPoint: 'dynamic_plugins', title: t.title, open: '' })
  } catch { /* 宿主不支持时忽略 */ }
  try {
    // 插件状态芯片的数据源（SDK ≥1.9.0）。老版本宿主没有该接口时保持默认「已启用」——
    // 能被宿主挂载出来的插件本来就是启用状态，这里只是把**真实来源**接上。
    const st = await sdk().system?.getPluginState?.()
    if (st && typeof st.enabled === 'boolean') pluginEnabled.value = st.enabled
    offPluginState = sdk().system?.onPluginStateChange?.((s: any) => {
      if (s && typeof s.enabled === 'boolean') pluginEnabled.value = s.enabled
    }) || null
  } catch { /* 忽略 */ }
  try {
    // 节点清单：主数据源=直接拉取控制器在线列表；GetSetConfig 推送订阅仅作增量兜底
    // （老版本宿主 SDK 无 getOnlineNodes 时降级为推送收集）
    offGetSetConfig = await sdk().tcp?.subscribe?.('GetSetConfig', (...args: any[]) => {
      collectNodes(args[5] ?? args[4])
    }) || null
  } catch { /* 忽略（节点 UUID 仍可在「其他」里手动输入） */ }
  await refreshNodes()
  // 只在本机第一次加载本插件页时自动读取；之后每次加载都不再读（见 AUTO_READ_KEY 注释），
  // 需要最新内容由用户点「重新读取」——避免 GUI 每次重连/重载都在目标机器上重复读 hosts+DNS。
  if (hasAutoRead()) {
    manualReadHint.value = true
  } else {
    markAutoRead()
    void load() // 首次进入自动读取默认目标
  }
})

onUnmounted(() => {
  try { offPluginState?.() } catch { /* 忽略 */ }
  try { offGetSetConfig?.() } catch { /* 忽略 */ }
})
</script>

<style>
/* 宿主 iframe 内铺满视口；全部使用 --tss-* 语义变量（主题自动跟随）；蓝/青/绿系配色 */
html, body, #app { height: 100%; margin: 0; }
body { overflow: hidden; }

.ahm-root { height: 100%; padding: 10px 14px 8px; box-sizing: border-box; display: flex; flex-direction: column; gap: 8px; font-family: 'Segoe UI', 'Microsoft YaHei', sans-serif; color: var(--tss-fg, #1f2937); }

/* ── 顶部：标题 + 气球提示 + 状态 ── */
.ahm-hero { display: flex; align-items: center; gap: 10px; flex: 0 0 auto; }
.ahm-hero-icon { width: 32px; height: 32px; border-radius: 8px; background: linear-gradient(135deg, #0f766e, #34d399); color: #fff; font-weight: 700; font-size: 15px; display: flex; align-items: center; justify-content: center; }
.ahm-hero-title { font-size: 16px; font-weight: 700; color: var(--tss-fg, #0f172a); display: inline-flex; align-items: center; gap: 4px; }
.ahm-spacer { flex: 1 1 auto; }
.ahm-lang-chip { font-size: 11px; color: var(--tss-fg-dim, #64748b); border: 1px solid var(--tss-border, #e2e8f0); border-radius: 999px; padding: 2px 8px; }
.ahm-state { font-size: 11px; padding: 2px 9px; border-radius: 999px; background: var(--tss-panel, #f1f5f9); color: var(--tss-fg-dim, #64748b); border: 1px solid var(--tss-border, #e2e8f0); }
.ahm-state.on { background: rgba(16, 185, 129, .12); color: #059669; border-color: rgba(16, 185, 129, .35); }
/* 已停用 = 中性灰（不是错误态；红色留给真正的失败提示） */
.ahm-state.off { background: var(--tss-panel, #f1f5f9); color: var(--tss-fg-dim, #64748b); border-color: var(--tss-border, #e2e8f0); }

/* ── 目标栏 ── */
.ahm-targetbar { flex: 0 0 auto; }
.ahm-target-row { display: flex; align-items: center; gap: 8px; padding: 10px 12px 4px; flex-wrap: wrap; }
.ahm-target-hints { padding: 0 12px 8px; min-height: 18px; }
.ahm-label-row { display: inline-flex; align-items: center; gap: 5px; white-space: nowrap; }
.ahm-label { font-size: 12.5px; font-weight: 600; color: var(--tss-fg-dim, #64748b); }
.ahm-hint { font-size: 11.5px; color: var(--tss-fg-dim, #94a3b8); }
.ahm-hint-pending { color: #b45309; }
.ahm-custom-type { margin-left: 4px; }
.ahm-custom-uuid { flex: 1 1 220px; max-width: 420px; }

.ahm-input { height: 34px; padding: 4px 10px; font-size: 13.5px; color: var(--tss-fg, #0f172a); background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #d7dee8); border-radius: 7px; box-sizing: border-box; }
.ahm-input:focus { outline: none; border-color: var(--tss-primary, #0d9488); box-shadow: 0 0 0 2px rgba(13, 148, 136, .14); }
.ahm-select { flex: 1 1 260px; max-width: 460px; min-width: 220px; }
.ahm-select--type { flex: 0 0 auto; max-width: 140px; min-width: 120px; }

.ahm-btn { height: 34px; padding: 4px 14px; font-size: 13px; border-radius: 7px; cursor: pointer; border: 1px solid var(--tss-border, #d7dee8); background: var(--tss-panel, #fff); color: var(--tss-fg, #334155); transition: all .12s; white-space: nowrap; }
.ahm-btn:hover:not(:disabled) { border-color: var(--tss-primary, #0d9488); color: var(--tss-primary, #0d9488); }
.ahm-btn:disabled { opacity: .5; cursor: not-allowed; }
.ahm-btn-primary { background: var(--tss-primary, #0d9488); border-color: var(--tss-primary, #0d9488); color: #fff; }
.ahm-btn-primary:hover:not(:disabled) { background: #0f766e; border-color: #0f766e; color: #fff; }

.ahm-textarea { width: 100%; padding: 8px 10px; font-size: 12.5px; color: var(--tss-fg, #0f172a); background: var(--tss-panel, #fff); border: 1px solid var(--tss-border, #d7dee8); border-radius: 7px; resize: vertical; box-sizing: border-box; font-family: Consolas, Menlo, Monaco, monospace; line-height: 1.6; }
.ahm-textarea:focus { outline: none; border-color: var(--tss-primary, #0d9488); box-shadow: 0 0 0 2px rgba(13, 148, 136, .14); }

/* ── 页签 ── */
.ahm-tabs { display: inline-flex; gap: 4px; padding: 3px; background: var(--tss-panel, #f1f5f9); border-radius: 9px; align-self: flex-start; flex: 0 0 auto; }
.ahm-tab { padding: 6px 18px; font-size: 13px; border: none; border-radius: 7px; background: transparent; color: var(--tss-fg-dim, #64748b); cursor: pointer; transition: all .12s; white-space: nowrap; }
.ahm-tab:hover { color: var(--tss-primary, #0d9488); }
.ahm-tab.active { background: var(--tss-panel, #fff); color: var(--tss-primary, #0f766e); font-weight: 600; box-shadow: 0 1px 4px rgba(15, 23, 42, .12); }

/* ── 内容区：撑满剩余高度，内部滚动 ── */
.ahm-body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
.ahm-scroll { flex: 1 1 auto; min-height: 0; overflow-y: auto; }

.ahd-card { border: 1px solid var(--tss-border, #e3e8ef); border-radius: 10px; background: var(--tss-panel, #fff); overflow: hidden; }
.ahd-card-head { display: flex; align-items: center; gap: 8px; padding: 8px 12px; background: var(--tss-bg, #f8fafc); border-bottom: 1px solid var(--tss-border, #eef2f7); }
.ahd-card-title { font-size: 13.5px; font-weight: 700; color: var(--tss-fg, #334155); }
.ahd-card-body { padding: 10px 12px; }

/* ── 消息 / 警示 ── */
.ahm-msg-inline { padding: 5px 10px; font-size: 12.5px; color: #047857; border: 1px solid rgba(16, 185, 129, .35); border-radius: 6px; background: rgba(16, 185, 129, .08); display: inline-block; }
.ahm-msg-inline.err { color: #b91c1c; border-color: rgba(220, 38, 38, .35); background: rgba(220, 38, 38, .08); }

.ahm-warn { flex: 0 0 auto; display: flex; align-items: center; gap: 6px; padding: 6px 12px; font-size: 12px; line-height: 1.5; color: #92400e; border: 1px solid rgba(217, 119, 6, .35); border-radius: 8px; background: rgba(245, 158, 11, .08); }

.ahm-about { padding: 10px 14px 14px; }
.ahm-about p { font-size: 12.5px; line-height: 1.8; color: var(--tss-fg, #334155); margin: 4px 0 12px; }
.ahm-about h5 { font-size: 13px; color: var(--tss-primary, #0f766e); margin: 10px 0 2px; }
.ahm-dim { color: var(--tss-fg-dim, #94a3b8); }

/* 暗色微调 */
html[data-tss-mode="dark"] .ahm-tab.active { box-shadow: 0 1px 4px rgba(0, 0, 0, .4); }
html[data-tss-mode="dark"] .ahm-warn { color: #fbbf24; }
html[data-tss-mode="dark"] .ahm-hint-pending { color: #fbbf24; }
</style>
