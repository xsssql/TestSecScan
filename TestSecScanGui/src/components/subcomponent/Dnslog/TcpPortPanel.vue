<!--
  TcpPortPanel.vue —— GUI 反连平台 · TCP 端口
  生成/续期/注销 TCP 端口监听、一行复制命令（telnet/nc/端口/IPv6）、
  活跃监听列表（管理员注销）、设置（端口范围/IPv6/telnet 地址）、
  记录列表（一键清空 + 2 分钟高亮）
-->
<template>
  <div class="tcp-panel">
    <!-- 最新命中胶囊条 -->
    <div v-if="latestRecent" class="latest-hit-capsule">
      <span class="capsule-dot"></span>
      <span>✦ 最新命中：{{ latestRecent.sourceIp }} → 端口 {{ latestRecent.listenPort }} · {{ latestRecent.createdAt }}</span>
    </div>

    <!-- 当前监听卡片 -->
    <div class="tcp-card">
      <div class="tcp-card-body">
        <div v-if="tcpPort" class="temp-domain-box">
          <TipBubble :content="listenAddr" class="cmd-tip"><code class="mono">{{ listenAddr }}</code></TipBubble>
          <span class="tcp-muted">{{ $t('Dnslog.Label.ExpiresAtWithRemaining', { at: tcpExpiresAt, remaining }) }}</span>
          <span v-if="ipv6On" class="badge-ipv6">IPv4 + IPv6</span>
        </div>
        <div v-else class="tcp-muted">{{ $t('Dnslog.Empty.NoTcpListen') }}</div>

        <!-- 复制命令两行分组：第一行 telnet 系，第二行 nc 系 + 端口 -->
        <div v-if="tcpPort" class="tcp-cmds">
          <div class="tcp-cmd-row">
            <div class="tcp-cmd"><TipBubble :content="cmds.telnetCmd" class="cmd-tip"><code class="mono">{{ cmds.telnetCmd }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.telnetCmd)">{{ $t('common.copy') }}</button></div>
            <div v-if="cmds.telnetV6" class="tcp-cmd"><TipBubble :content="cmds.telnetV6" class="cmd-tip"><code class="mono">{{ cmds.telnetV6 }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.telnetV6)">{{ $t('common.copy') }}</button></div>
          </div>
          <div class="tcp-cmd-row">
            <div class="tcp-cmd"><TipBubble :content="cmds.ncCmd" class="cmd-tip"><code class="mono">{{ cmds.ncCmd }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncCmd)">{{ $t('common.copy') }}</button></div>
            <div v-if="cmds.ncV6" class="tcp-cmd"><TipBubble :content="cmds.ncV6" class="cmd-tip"><code class="mono">{{ cmds.ncV6 }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncV6)">{{ $t('common.copy') }}</button></div>
            <div class="tcp-cmd"><code class="mono">{{ $t('Dnslog.Label.PortColon', { port: cmds.portOnly }) }}</code><button class="btn btn-sm btn-ghost" @click="copy(cmds.portOnly)">{{ $t('common.copy') }}</button></div>
          </div>
        </div>

        <!-- 固定端口与操作按钮同一行，显示不下时用省略号 -->
        <div class="tcp-actions">
          <HintIcon :text="$t('Dnslog.Hint.TcpListen')" :size="13"/>
          <TipBubble v-if="tcpPort" :content="$t('common.fixedPortHint')" class="cell-tip"><span class="clamped">{{ $t('common.fixedPortHint') }}</span></TipBubble>
          <input v-if="tcpPort" v-model.number="fixedPort" class="tcp-input-num" type="number" min="0" max="65535">
          <button class="btn btn-primary" :disabled="busy" @click="create">{{ $t('Dnslog.Action.GenTcpListen') }}</button>
          <button v-if="tcpPort" class="btn btn-ghost" :disabled="busy" @click="renew">{{ $t('common.renew2h') }}</button>
          <button v-if="tcpPort" class="btn btn-danger" :disabled="busy" @click="cancel">{{ $t('common.unregisterListen') }}</button>
          <button class="btn btn-ghost" @click="showSettings = !showSettings">{{ showSettings ? $t('common.collapseSettings') : $t('GuiHtml.Tree.Settings') }}</button>
        </div>

        <!-- 设置折叠区（端口范围 / IPv6 / telnet 地址） -->
        <div v-if="showSettings" class="tcp-settings">
          <div class="tcp-settings-grid">
            <label class="tcp-settings-field">{{ $t('common.listenIp') }}<input v-model="settings.listenIp" class="tcp-input" placeholder="0.0.0.0"></label>
            <label class="tcp-settings-field">{{ $t('Dnslog.Field.TelnetHost') }}<input v-model="settings.telnetAddr" class="tcp-input" :placeholder="$t('Dnslog.Ph.CopyCmdHost')"></label>
            <label class="tcp-settings-field">{{ $t('common.portRangeMin') }}<input v-model.number="settings.portMin" class="tcp-input" type="number" min="1" max="65535"></label>
            <label class="tcp-settings-field">{{ $t('common.portRangeMax') }}<input v-model.number="settings.portMax" class="tcp-input" type="number" min="1" max="65535"></label>
            <label class="tcp-settings-field">{{ $t('Dnslog.Field.Ipv6Telnet') }}<input v-model="settings.ipv6TelnetAddr" class="tcp-input" placeholder="2001:db8::1"></label>
            <label class="tcp-settings-check"><input v-model="settings.enableIpv6" type="checkbox"> {{ $t('Dnslog.Label.SupportsIpv6') }}</label>
          </div>
          <button class="btn btn-primary" :disabled="busy" @click="saveSettings">{{ $t('common.saveSettings') }}</button>
        </div>
      </div>
    </div>

    <!-- 活跃监听列表 -->
    <div class="tcp-card">
      <div class="tcp-table-toolbar">
        <span class="tcp-title">{{ $t('Dnslog.Section.ActiveListeners') }}</span>
        <button class="btn btn-sm btn-ghost" @click="loadListeners">{{ $t('common.refresh') }}</button>
      </div>
      <table class="tcp-table">
        <thead>
          <tr>
            <th>{{ $t('common.attribution') }}</th><th style="width:90px">{{ $t('common.port') }}</th><th style="width:110px">{{ $t('common.listenType') }}</th>
            <th style="width:150px">{{ $t('common.expireTime') }}</th><th>{{ $t('common.copyCommand') }}</th><th style="width:90px">{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="l in listeners" :key="l.ownerRaw || l.ownerId">
            <td class="mono">{{ l.ownerName || l.ownerId }}</td>
            <td class="mono">{{ l.port }}</td>
            <td><span class="badge-ipv6">{{ l.ipv6 ? 'IPv4 + IPv6' : 'IPv4' }}</span></td>
            <td class="tcp-muted">{{ l.expiresAt }}</td>
            <td>
              <div class="tcp-cmds">
                <div class="tcp-cmd-row">
                  <div class="tcp-cmd"><TipBubble :content="l.cmds?.telnetCmd || ''" class="cmd-tip"><code class="mono">{{ l.cmds?.telnetCmd || '' }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(l.cmds?.telnetCmd)">{{ $t('common.copy') }}</button></div>
                  <div class="tcp-cmd"><TipBubble :content="l.cmds?.ncCmd || ''" class="cmd-tip"><code class="mono">{{ l.cmds?.ncCmd || '' }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(l.cmds?.ncCmd)">{{ $t('common.copy') }}</button></div>
                </div>
              </div>
            </td>
            <td><button class="btn btn-sm btn-danger" @click="cancelListener(l)">{{ $t('common.unregister') }}</button></td>
          </tr>
          <tr v-if="!listeners.length"><td colspan="6" class="tcp-empty">{{ $t('Dnslog.Empty.NoActiveListeners') }}</td></tr>
        </tbody>
      </table>
    </div>

    <!-- 记录表 -->
    <div class="tcp-card">
      <div class="tcp-table-toolbar">
        <span class="tcp-muted">{{ $t('common.recentHitsHighlighted') }}</span>
        <button class="btn btn-sm btn-danger" @click="clearRecords">{{ $t('common.clearAllOneClick') }}</button>
      </div>
      <table class="tcp-table">
        <thead>
          <tr>
            <th style="width:70px">ID</th><th style="width:150px">{{ $t('common.time') }}</th><th>{{ $t('common.sourceIp') }}</th>
            <th style="width:110px">{{ $t('common.listenPort') }}</th><th>{{ $t('common.attribution') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in items" :key="r.id" :class="{ 'recent-row': isRecent(r) }">
            <td>{{ r.id }}<span v-if="isRecent(r)" class="new-capsule">NEW</span></td>
            <td>{{ r.createdAt }}</td>
            <td class="mono">{{ r.sourceIp }}</td>
            <td>{{ r.listenPort }}</td>
            <td class="mono">{{ r.ownerName || r.ownerId || '-' }}</td>
          </tr>
          <tr v-if="!items.length"><td colspan="5" class="tcp-empty">{{ $t('Dnslog.Empty.NoTcpRecords') }}</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted } from 'vue'
// 可见性守卫（2026-10-08）：反连平台四个面板共用同一份 Tab 容器（v-show 常驻），
// 未激活时不该继续 5s 轮询 + 1s 时钟（四个面板合计 8 个定时器，占满后台）⇒ 隐藏期间跳过
import { useVisibleGuard } from '@/composables/useVisibleGuard'
// 守卫工厂必须在 setup 同步期创建（watch/异步回调里 getCurrentInstance() 恒为 null）
const guardVisible = useVisibleGuard()
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import { platformError } from '@/components/js/utils/platformError'
import { safeParseMessage } from '@/components/js/tools'
// 长说明 → ⓘ 气球提示；被截断的长文本 → 悬浮气球（Teleport 到 body，不被 overflow 裁掉）
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'


const { t } = useI18n()
const host = ref('')
// 监听地址（主机:端口）：显示与气球共用同一份文本
const listenAddr = computed(() => (host.value ? `${host.value}:${tcpPort.value}` : ''))
const tcpPort = ref(0)
const ipv6On = ref(false)
const tcpExpiresAt = ref('')
const cmds = ref<any>({ telnetCmd: '', ncCmd: '', portOnly: '' })
const fixedPort = ref(0)
const items = ref<any[]>([])
const listeners = ref<any[]>([])
const busy = ref(false)
const showSettings = ref(false)
const settings = ref({ listenIp: '0.0.0.0', telnetAddr: '', portMin: 10000, portMax: 20000, enableIpv6: false, ipv6TelnetAddr: '' })
const nowTick = ref(Date.now())
let unsubscribe: (() => void) | null = null
let unsubscribeAuto: (() => void) | null = null
let pollTimer: number | undefined
let tickTimer: number | undefined

// 订阅控制器广播的反连平台运行时状态（其它 GUI 生成/续期/注销后同步；WS 断开后显示未申请）
const applyAutoTcpState = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: any, data: any): void => {
  if (commStr2 !== 'AutoDnsLogPluginConfig') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg) return
  const d = msg.Data || {}
  const port = Number(d.TcpPort) || 0
  if (port <= 0) {  // 2026-09-10：不再因 ConnectSuccess=false 清空（监听在平台侧仍有效）
    tcpPort.value = 0
    host.value = ''
    tcpExpiresAt.value = ''
    listeners.value = [] // 连接断开/未申请：活跃监听列表同步清空
  } else {
    tcpPort.value = port
    host.value = String(d.TcpHost || '')
  }
}

const remaining = computed(() => {
  if (!tcpExpiresAt.value) return ''
  const diff = new Date(tcpExpiresAt.value.replace(' ', 'T')).getTime() - Date.now()
  if (diff <= 0) return t('common.expired')
  return t('common.durationHm', { h: Math.floor(diff / 3600000), m: Math.floor((diff % 3600000) / 60000) })
})
function isRecent(r: any): boolean {
  const t = new Date(String(r.createdAt).replace(' ', 'T')).getTime()
  return !isNaN(t) && nowTick.value - t <= 2 * 60 * 1000 && nowTick.value >= t
}
const latestRecent = computed(() => {
  const first = items.value[0]
  return first && isRecent(first) ? first : null
})

function send(commandA: string, data: any = {}): void {
  const result = { CommandA: commandA, Data: data }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}
function loadCurrent(): void { send('GetTcpListen') }
function loadRecords(): void {
  if (document.hidden) return
  send('GetTcpRecords', { page: 1, pageSize: 100 })
}
function loadListeners(): void { send('GetTcpListeners') }
function loadSettings(): void { send('GetTcpSettings') }
async function create(): Promise<void> { busy.value = true; send('CreateTcpListen', { port: fixedPort.value || 0 }) }
async function renew(): Promise<void> { busy.value = true; send('RenewTcpListen') }
async function cancel(): Promise<void> { busy.value = true; send('CancelTcpListen') }
async function cancelListener(l: any): Promise<void> {
  const ok = await $alert.confirm(t('common.unregisterListen'), t('Dnslog.Confirm.UnregisterTcp', { owner: l.ownerName || l.ownerId, port: l.port }))
  if (!ok) return
  send('CancelTcpListener', { ownerId: l.ownerRaw || l.ownerId })
}
async function saveSettings(): Promise<void> {
  busy.value = true
  send('SaveTcpSettings', { ...settings.value })
}
function copy(text?: string): void {
  if (!text) return
  navigator.clipboard?.writeText(text)
  $alert.success(t('Dnslog.Title.Tcp'), t('common.copied'), 2500)
}
async function clearRecords(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.ClearTcpRecords'), t('Dnslog.Confirm.ClearTcpRecords'))
  if (!ok) return
  send('ClearTcpRecords')
}

function applyListen(d: any): void {
  host.value = d.host || ''
  tcpPort.value = Number(d.port) || 0
  ipv6On.value = !!d.ipv6
  tcpExpiresAt.value = d.expiresAt || ''
  cmds.value = d.cmds || { telnetCmd: '', ncCmd: '', portOnly: String(tcpPort.value) }
}

function subscribeTcp(): void {
  unsubscribe = tcpBus.on('tcp_port', (c1: any, c2: any, c3: any, c4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder = new TextDecoder('utf-8')
      let strData: string
      if (typeof data === 'string') strData = data
      else if (data instanceof Uint8Array || Array.isArray(data)) strData = decoder.decode(new Uint8Array(data))
      else return
      const msg = safeParseMessage(strData)
      if (!msg) return
      const d = msg.Data || {}
      switch (msg.CommandA) {
        case 'GetTcpListenResult':
        case 'CreateTcpListenResult':
        case 'RenewTcpListenResult': {
          busy.value = false
          if (d.success) {
            applyListen(d)
            if (msg.CommandA === 'CreateTcpListenResult') $alert.success(t('Dnslog.Title.Tcp'), t('Dnslog.Alert.ListenCreated', { host: d.host, port: d.port }), 4000)
            if (msg.CommandA === 'RenewTcpListenResult') $alert.success(t('Dnslog.Title.Tcp'), t('common.renewed2h'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Tcp'), d, t('common.operationFailed'), 5000)
          }
          break
        }
        case 'CancelTcpListenResult': {
          busy.value = false
          if (d.success) {
            tcpPort.value = 0
            tcpExpiresAt.value = ''
            $alert.success(t('Dnslog.Title.Tcp'), t('common.listenUnregistered'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Tcp'), d, t('common.unregisterFailed'), 5000)
          }
          break
        }
        case 'GetTcpRecordsResult': {
          if (d.success) items.value = Array.isArray(d.data) ? d.data : []
          break
        }
        case 'ClearTcpRecordsResult': {
          if (d.success) {
            $alert.success(t('Dnslog.Title.Tcp'), t('common.clearedRecords', { n: d.deleted || 0 }), 4000)
            loadRecords()
          } else {
            platformError(t('Dnslog.Title.Tcp'), d, t('common.clearFailed'), 5000)
          }
          break
        }
        case 'GetTcpListenersResult': {
          if (d.success) listeners.value = Array.isArray(d.data) ? d.data : []
          break
        }
        case 'CancelTcpListenerResult': {
          if (d.success) {
            $alert.success(t('Dnslog.Title.Tcp'), t('common.listenUnregistered'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Tcp'), d, t('common.unregisterFailed'), 5000)
          }
          break
        }
        case 'GetTcpSettingsResult': {
          if (d.success && d.data) settings.value = { ...settings.value, ...d.data }
          break
        }
        case 'SaveTcpSettingsResult': {
          busy.value = false
          if (d.success) {
            $alert.success(t('Dnslog.Title.Tcp'), t('common.settingsSaved'), 3000)
            if (d.data) settings.value = { ...settings.value, ...d.data }
          } else {
            platformError(t('Dnslog.Title.Tcp'), d, t('common.saveFailed'), 5000)
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[TcpPortPanel] 回包处理异常:', err)
    }
  })
}

onMounted(() => {
  subscribeTcp()
  unsubscribeAuto = tcpBus.on('dnslog_auto_config', applyAutoTcpState)
  loadCurrent()
  loadListeners()
  loadRecords()
  loadSettings()
  pollTimer = window.setInterval(guardVisible(loadRecords), 5000)
  tickTimer = window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)
})

onUnmounted(() => {
  if (unsubscribe) unsubscribe()
  if (unsubscribeAuto) unsubscribeAuto()
  if (pollTimer) window.clearInterval(pollTimer)
  if (tickTimer) window.clearInterval(tickTimer)
})
</script>

<style src="@/components/css/Dnslog/DnslogCommon.css" scoped></style>
<style scoped>
.tcp-panel { padding: 8px 10px; max-width: 1180px; }
.tcp-card { background: #fff; border-radius: 8px; box-shadow: 0 1px 3px rgba(15,23,42,.08); margin-bottom: 8px; }
.tcp-card-body { padding: 10px 12px; }
.tcp-muted { color: #94a3b8; font-size: 11.5px; }
.tcp-title { font-size: 12.5px; font-weight: 600; color: #334155; }
.tcp-input, .tcp-input-num { padding: 3px 8px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 12px; outline: none; }
.tcp-input { flex: 1; min-width: 140px; }
.tcp-input-num { width: 110px; }
.tcp-input:focus, .tcp-input-num:focus { border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37,99,235,.12); }
.tcp-actions { display: flex; align-items: center; gap: 6px; margin-top: 8px; flex-wrap: nowrap; overflow: hidden; }
.tcp-actions > * { flex-shrink: 0; }
.tcp-cmds { display: flex; flex-direction: column; gap: 4px; margin-top: 6px; min-width: 0; }
.tcp-cmd-row { display: flex; flex-wrap: nowrap; gap: 5px 10px; min-width: 0; overflow: hidden; }
.tcp-cmd { display: inline-flex; align-items: center; gap: 5px; flex: 1 1 0; min-width: 0; }
.tcp-cmd code { flex: 1 1 0; min-width: 0; overflow: hidden; height:30px; text-overflow: ellipsis; white-space: nowrap; background: #f1f5f9; padding: 6px 8px; border-radius: 5px; font-size: 11.5px; color: #0f766e; }
.tcp-cmd .btn { flex-shrink: 0; }
.tcp-settings { margin-top: 8px; padding: 8px 10px; border: 1px dashed #cbd5e1; border-radius: 6px; background: #f8fafc; }
.tcp-settings-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 6px 10px; margin-bottom: 8px; }
.tcp-settings-field { display: flex; flex-direction: column; gap: 2px; font-size: 11.5px; color: #475569; }
.tcp-settings-check { display: flex; align-items: center; gap: 4px; font-size: 12px; color: #334155; }
.tcp-table-toolbar { display: flex; align-items: center; justify-content: space-between; padding: 4px 10px; border-bottom: 1px solid #e2e8f0; }
.tcp-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.tcp-table th, .tcp-table td { padding: 3px 8px; text-align: left; border-bottom: 1px solid #eef2f7; }
.tcp-table th { background: #f8fafc; color: #475569; font-size: 11.5px; white-space: nowrap; }
.tcp-table tr:hover { background: #eff6ff; }
.tcp-empty { text-align: center; color: #94a3b8; padding: 14px; }
.badge-ipv6 { display: inline-flex; padding: 0 7px; border-radius: 999px; font-size: 10.5px; font-weight: 600; background: #e0f2fe; color: #0284c7; }
/* 最新命中胶囊与行高亮（2 分钟；条件渲染，非常驻）
   2026-10-23 CPU 优化：
   · capsuleFlow 不再动画 background-position（每帧重绘整个胶囊），只保留 transform；
   · capsuleGlow 的 box-shadow 脉冲改为静态描边（每帧重绘阴影在软件渲染下很贵）；
   · recent-row 的常驻呼吸改为一次性淡入（动画跑完即停，不再长期占用合成/重绘）。 */
@keyframes capsuleFlow { 0%,100% { transform: translateX(0); } 50% { transform: translateX(3px); } }
@keyframes rowGlow { from { background: #dbeafe; } to { background: #eff6ff; } }
.latest-hit-capsule { display: inline-flex; align-items: center; gap: 6px; margin-bottom: 8px; padding: 3px 12px; border-radius: 999px; font-size: 12px; font-weight: 600; color: #fff; background: linear-gradient(90deg,#2563eb,#06b6d4,#2563eb); box-shadow: 0 0 0 3px rgba(37,99,235,.12); animation: capsuleFlow 2s ease-in-out infinite; }
.latest-hit-capsule .capsule-dot { width: 6px; height: 6px; border-radius: 50%; background: #fff; opacity: .9; }
.new-capsule { display: inline-flex; align-items: center; margin-left: 6px; padding: 0 7px; border-radius: 999px; font-size: 10px; font-weight: 700; color: #fff; background: linear-gradient(90deg,#dc2626,#f59e0b,#dc2626); box-shadow: 0 0 0 3px rgba(220,38,38,.12); animation: capsuleFlow 1.4s ease-in-out infinite; }
.recent-row { background: #eff6ff; animation: rowGlow 1.6s ease-out 1; }
@media (prefers-reduced-motion: reduce) {
  .latest-hit-capsule, .new-capsule, .recent-row { animation: none !important; }
}
</style>
