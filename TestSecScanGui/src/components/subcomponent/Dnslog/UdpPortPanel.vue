<!--
  UdpPortPanel.vue —— GUI 反连平台 · UDP 端口
  与 TCP 端口一致，仅协议不同（收到任意 UDP 数据报即记录）；复制命令为
  nc -u / ncat -u / nmap -sU / 纯端口（含 IPv6 变体）；设置独立（端口范围/IPv6）。
-->
<template>
  <div class="udp-panel">
    <!-- 最新命中胶囊条 -->
    <div v-if="latestRecent" class="latest-hit-capsule">
      <span class="capsule-dot"></span>
      <span>✦ 最新命中：{{ latestRecent.sourceIp }} → 端口 {{ latestRecent.listenPort }} · {{ latestRecent.createdAt }}</span>
    </div>

    <!-- 当前监听卡片 -->
    <div class="udp-card">
      <div class="udp-card-body">
        <div v-if="udpPort" class="temp-domain-box">
          <TipBubble :content="listenAddr" class="cmd-tip"><code class="mono">{{ listenAddr }}</code></TipBubble>
          <span class="udp-muted">{{ $t('Dnslog.Label.ExpiresAtWithRemaining', { at: udpExpiresAt, remaining }) }}</span>
          <span v-if="ipv6On" class="badge-ipv6">IPv4 + IPv6</span>
        </div>
        <div v-else class="udp-muted">{{ $t('Dnslog.Empty.NoUdpListen') }}</div>

        <!-- 复制命令两行分组：第一行 nc 系，第二行 ncat / nmap 系 + 端口 -->
        <div v-if="udpPort" class="udp-cmds">
          <div class="udp-cmd-row">
            <div class="udp-cmd"><TipBubble :content="cmds.ncCmd" class="cmd-tip"><code class="mono">{{ cmds.ncCmd }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncCmd)">{{ $t('common.copy') }}</button></div>
            <div v-if="cmds.ncV6" class="udp-cmd"><TipBubble :content="cmds.ncV6" class="cmd-tip"><code class="mono">{{ cmds.ncV6 }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncV6)">{{ $t('common.copy') }}</button></div>
          </div>
          <div class="udp-cmd-row">
            <div class="udp-cmd"><TipBubble :content="cmds.ncatCmd" class="cmd-tip"><code class="mono">{{ cmds.ncatCmd }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncatCmd)">{{ $t('common.copy') }}</button></div>
            <div v-if="cmds.ncatV6" class="udp-cmd"><TipBubble :content="cmds.ncatV6" class="cmd-tip"><code class="mono">{{ cmds.ncatV6 }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.ncatV6)">{{ $t('common.copy') }}</button></div>
            <div class="udp-cmd"><TipBubble :content="cmds.nmapCmd" class="cmd-tip"><code class="mono">{{ cmds.nmapCmd }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.nmapCmd)">{{ $t('common.copy') }}</button></div>
            <div v-if="cmds.nmapV6" class="udp-cmd"><TipBubble :content="cmds.nmapV6" class="cmd-tip"><code class="mono">{{ cmds.nmapV6 }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(cmds.nmapV6)">{{ $t('common.copy') }}</button></div>
            <div class="udp-cmd"><code class="mono">{{ $t('Dnslog.Label.PortColon', { port: cmds.portOnly }) }}</code><button class="btn btn-sm btn-ghost" @click="copy(cmds.portOnly)">{{ $t('common.copy') }}</button></div>
          </div>
        </div>

        <!-- 固定端口与操作按钮同一行，显示不下时用省略号 -->
        <div class="udp-actions">
          <HintIcon :text="$t('Dnslog.Hint.UdpListen')" :size="13"/>
          <TipBubble v-if="udpPort" :content="$t('common.fixedPortHint')" class="cell-tip"><span class="clamped">{{ $t('common.fixedPortHint') }}</span></TipBubble>
          <input v-if="udpPort" v-model.number="fixedPort" class="udp-input-num" type="number" min="0" max="65535">
          <button class="btn btn-primary" :disabled="busy" @click="create">{{ $t('Dnslog.Action.GenUdpListen') }}</button>
          <button v-if="udpPort" class="btn btn-ghost" :disabled="busy" @click="renew">{{ $t('common.renew2h') }}</button>
          <button v-if="udpPort" class="btn btn-danger" :disabled="busy" @click="cancel">{{ $t('common.unregisterListen') }}</button>
          <button class="btn btn-ghost" @click="showSettings = !showSettings">{{ showSettings ? $t('common.collapseSettings') : $t('GuiHtml.Tree.Settings') }}</button>
        </div>

        <!-- 设置折叠区（UDP 独立配置） -->
        <div v-if="showSettings" class="udp-settings">
          <div class="udp-settings-grid">
            <label class="udp-settings-field">{{ $t('common.listenIp') }}<input v-model="settings.listenIp" class="udp-input" placeholder="0.0.0.0"></label>
            <label class="udp-settings-field">{{ $t('Dnslog.Field.CopyCmdHost') }}<input v-model="settings.host" class="udp-input" :placeholder="$t('Dnslog.Ph.ListenIpFallback')"></label>
            <label class="udp-settings-field">{{ $t('common.portRangeMin') }}<input v-model.number="settings.portMin" class="udp-input" type="number" min="1" max="65535"></label>
            <label class="udp-settings-field">{{ $t('common.portRangeMax') }}<input v-model.number="settings.portMax" class="udp-input" type="number" min="1" max="65535"></label>
            <label class="udp-settings-check"><input v-model="settings.enableIpv6" type="checkbox"> {{ $t('Dnslog.Label.SupportsIpv6Tcp') }}</label>
          </div>
          <button class="btn btn-primary" :disabled="busy" @click="saveSettings">{{ $t('common.saveSettings') }}</button>
        </div>
      </div>
    </div>

    <!-- 活跃监听列表 -->
    <div class="udp-card">
      <div class="udp-table-toolbar">
        <span class="udp-title">{{ $t('Dnslog.Section.ActiveUdpListeners') }}</span>
        <button class="btn btn-sm btn-ghost" @click="loadListeners">{{ $t('common.refresh') }}</button>
      </div>
      <table class="udp-table">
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
            <td class="udp-muted">{{ l.expiresAt }}</td>
            <td>
              <div class="udp-cmds">
                <div class="udp-cmd-row">
                  <div class="udp-cmd"><TipBubble :content="l.cmds?.ncCmd || ''" class="cmd-tip"><code class="mono">{{ l.cmds?.ncCmd || '' }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(l.cmds?.ncCmd)">{{ $t('common.copy') }}</button></div>
                  <div class="udp-cmd"><TipBubble :content="l.cmds?.nmapCmd || ''" class="cmd-tip"><code class="mono">{{ l.cmds?.nmapCmd || '' }}</code></TipBubble><button class="btn btn-sm btn-ghost" @click="copy(l.cmds?.nmapCmd)">{{ $t('common.copy') }}</button></div>
                </div>
              </div>
            </td>
            <td><button class="btn btn-sm btn-danger" @click="cancelListener(l)">{{ $t('common.unregister') }}</button></td>
          </tr>
          <tr v-if="!listeners.length"><td colspan="6" class="udp-empty">{{ $t('Dnslog.Empty.NoActiveUdpListeners') }}</td></tr>
        </tbody>
      </table>
    </div>

    <!-- 记录表 -->
    <div class="udp-card">
      <div class="udp-table-toolbar">
        <span class="udp-muted">{{ $t('common.recentHitsHighlighted') }}</span>
        <button class="btn btn-sm btn-danger" @click="clearRecords">{{ $t('common.clearAllOneClick') }}</button>
      </div>
      <table class="udp-table">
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
          <tr v-if="!items.length"><td colspan="5" class="udp-empty">{{ $t('Dnslog.Empty.NoUdpRecords') }}</td></tr>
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
const listenAddr = computed(() => (host.value ? `${host.value}:${udpPort.value}` : ''))
const udpPort = ref(0)
const ipv6On = ref(false)
const udpExpiresAt = ref('')
const cmds = ref<any>({ ncCmd: '', ncatCmd: '', nmapCmd: '', portOnly: '' })
const fixedPort = ref(0)
const items = ref<any[]>([])
const listeners = ref<any[]>([])
const busy = ref(false)
const showSettings = ref(false)
const settings = ref({ listenIp: '0.0.0.0', host: '', portMin: 10000, portMax: 20000, enableIpv6: false })
const nowTick = ref(Date.now())
let unsubscribe: (() => void) | null = null
let unsubscribeAuto: (() => void) | null = null
let pollTimer: number | undefined
let tickTimer: number | undefined

// 订阅控制器广播的反连平台运行时状态（其它 GUI 生成/续期/注销后同步；WS 断开后显示未申请）
const applyAutoUdpState = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: any, data: any): void => {
  if (commStr2 !== 'AutoDnsLogPluginConfig') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg) return
  const d = msg.Data || {}
  const port = Number(d.UdpPort) || 0
  if (port <= 0) {  // 2026-09-10：不再因 ConnectSuccess=false 清空（监听在平台侧仍有效）
    udpPort.value = 0
    host.value = ''
    udpExpiresAt.value = ''
    listeners.value = [] // 连接断开/未申请：活跃监听列表同步清空
  } else {
    udpPort.value = port
    host.value = String(d.UdpHost || '')
  }
}

const remaining = computed(() => {
  if (!udpExpiresAt.value) return ''
  const diff = new Date(udpExpiresAt.value.replace(' ', 'T')).getTime() - Date.now()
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
function loadCurrent(): void { send('GetUdpListen') }
function loadRecords(): void {
  if (document.hidden) return
  send('GetUdpRecords', { page: 1, pageSize: 100 })
}
function loadListeners(): void { send('GetUdpListeners') }
function loadSettings(): void { send('GetUdpSettings') }
async function create(): Promise<void> { busy.value = true; send('CreateUdpListen', { port: fixedPort.value || 0 }) }
async function renew(): Promise<void> { busy.value = true; send('RenewUdpListen') }
async function cancel(): Promise<void> { busy.value = true; send('CancelUdpListen') }
async function cancelListener(l: any): Promise<void> {
  const ok = await $alert.confirm(t('common.unregisterListen'), t('Dnslog.Confirm.UnregisterUdp', { owner: l.ownerName || l.ownerId, port: l.port }))
  if (!ok) return
  send('CancelUdpListener', { ownerId: l.ownerRaw || l.ownerId })
}
async function saveSettings(): Promise<void> {
  busy.value = true
  send('SaveUdpSettings', { ...settings.value })
}
function copy(text?: string): void {
  if (!text) return
  navigator.clipboard?.writeText(text)
  $alert.success(t('Dnslog.Title.Udp'), t('common.copied'), 2500)
}
async function clearRecords(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.ClearUdpRecords'), t('Dnslog.Confirm.ClearUdpRecords'))
  if (!ok) return
  send('ClearUdpRecords')
}

function applyListen(d: any): void {
  host.value = d.host || ''
  udpPort.value = Number(d.port) || 0
  ipv6On.value = !!d.ipv6
  udpExpiresAt.value = d.expiresAt || ''
  cmds.value = d.cmds || { ncCmd: '', ncatCmd: '', nmapCmd: '', portOnly: String(udpPort.value) }
}

function subscribeTcp(): void {
  unsubscribe = tcpBus.on('udp_port', (c1: any, c2: any, c3: any, c4: any, source: any, data: any) => {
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
        case 'GetUdpListenResult':
        case 'CreateUdpListenResult':
        case 'RenewUdpListenResult': {
          busy.value = false
          if (d.success) {
            applyListen(d)
            if (msg.CommandA === 'CreateUdpListenResult') $alert.success(t('Dnslog.Title.Udp'), t('Dnslog.Alert.ListenCreated', { host: d.host, port: d.port }), 4000)
            if (msg.CommandA === 'RenewUdpListenResult') $alert.success(t('Dnslog.Title.Udp'), t('common.renewed2h'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Udp'), d, t('common.operationFailed'), 5000)
          }
          break
        }
        case 'CancelUdpListenResult': {
          busy.value = false
          if (d.success) {
            udpPort.value = 0
            udpExpiresAt.value = ''
            $alert.success(t('Dnslog.Title.Udp'), t('common.listenUnregistered'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Udp'), d, t('common.unregisterFailed'), 5000)
          }
          break
        }
        case 'GetUdpRecordsResult': {
          if (d.success) items.value = Array.isArray(d.data) ? d.data : []
          break
        }
        case 'ClearUdpRecordsResult': {
          if (d.success) {
            $alert.success(t('Dnslog.Title.Udp'), t('common.clearedRecords', { n: d.deleted || 0 }), 4000)
            loadRecords()
          } else {
            platformError(t('Dnslog.Title.Udp'), d, t('common.clearFailed'), 5000)
          }
          break
        }
        case 'GetUdpListenersResult': {
          if (d.success) listeners.value = Array.isArray(d.data) ? d.data : []
          break
        }
        case 'CancelUdpListenerResult': {
          if (d.success) {
            $alert.success(t('Dnslog.Title.Udp'), t('common.listenUnregistered'), 3000)
            loadListeners()
          } else {
            platformError(t('Dnslog.Title.Udp'), d, t('common.unregisterFailed'), 5000)
          }
          break
        }
        case 'GetUdpSettingsResult': {
          if (d.success && d.data) settings.value = { ...settings.value, ...d.data }
          break
        }
        case 'SaveUdpSettingsResult': {
          busy.value = false
          if (d.success) {
            $alert.success(t('Dnslog.Title.Udp'), t('common.settingsSaved'), 3000)
            if (d.data) settings.value = { ...settings.value, ...d.data }
          } else {
            platformError(t('Dnslog.Title.Udp'), d, t('common.saveFailed'), 5000)
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[UdpPortPanel] 回包处理异常:', err)
    }
  })
}

onMounted(() => {
  subscribeTcp()
  unsubscribeAuto = tcpBus.on('dnslog_auto_config', applyAutoUdpState)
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
.udp-panel { padding: 8px 10px; max-width: 1180px; }
.udp-card { background: #fff; border-radius: 8px; box-shadow: 0 1px 3px rgba(15,23,42,.08); margin-bottom: 8px; }
.udp-card-body { padding: 10px 12px; }
.udp-muted { color: #94a3b8; padding:4px 4px; font-size: 11.5px; }
.udp-title { font-size: 12.5px; font-weight: 600; color: #334155; }
.udp-input, .udp-input-num { padding: 3px 8px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 12px; outline: none; }
.udp-input { flex: 1; min-width: 140px; }
.udp-input-num { width: 110px; }
.udp-input:focus, .udp-input-num:focus { border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37,99,235,.12); }
.udp-actions { display: flex; align-items: center; gap: 6px; margin-top: 8px; flex-wrap: nowrap; overflow: hidden; }
.udp-actions > * { flex-shrink: 0; }
.udp-cmds { display: flex; flex-direction: column; gap: 4px; margin-top: 6px; min-width: 0; }
.udp-cmd-row { display: flex; flex-wrap: nowrap; gap: 5px 10px; min-width: 0; overflow: hidden; }
.udp-cmd { display: inline-flex; align-items: center; gap: 5px; flex: 1 1 0; min-width: 0; }
.udp-cmd code { flex: 1 1 0; min-width: 0; height:30 px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: #f1f5f9; padding: 6px 8px; border-radius: 5px; font-size: 11.5px; color: #0f766e; }
.udp-cmd .btn { flex-shrink: 0; }
.udp-settings { margin-top: 8px; padding: 8px 10px; border: 1px dashed #cbd5e1; border-radius: 6px; background: #f8fafc; }
.udp-settings-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 6px 10px; margin-bottom: 8px; }
.udp-settings-field { display: flex; flex-direction: column; gap: 2px; font-size: 11.5px; color: #475569; }
.udp-settings-check { display: flex; align-items: center; gap: 4px; font-size: 12px; color: #334155; }
.udp-table-toolbar { display: flex; align-items: center; justify-content: space-between; padding: 4px 10px; border-bottom: 1px solid #e2e8f0; }
.udp-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.udp-table th, .udp-table td { padding: 3px 8px; text-align: left; border-bottom: 1px solid #eef2f7; }
.udp-table th { background: #f8fafc; color: #475569; font-size: 11.5px; white-space: nowrap; }
.udp-table tr:hover { background: #eff6ff; }
.udp-empty { text-align: center; color: #94a3b8; padding: 14px; }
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
