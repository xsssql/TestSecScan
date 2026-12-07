<!--
  DnslogRecordPanel.vue —— GUI 反连平台 · DNSLog 记录
  数据经控制器 TCP 代理（Controller → TestSecVulnService），与 POC 商店同架构：
  临时域名生成/续期、自定义前缀（可带 * 通配，偏好记忆）、记录列表（一键清空、
  最近 2 分钟命中动画胶囊高亮、5 秒轮询）。
-->
<template>
  <div class="dnslog-panel">
    <!-- 最新命中胶囊条（最近 2 分钟内，超时自动隐藏） -->
    <div v-if="latestRecent" class="latest-hit-capsule">
      <span class="capsule-dot"></span>
      <span>✦ 最新命中：{{ latestRecent.qname }} · {{ latestRecent.sourceIp }} · {{ latestRecent.createdAt }}</span>
    </div>

    <div class="dnslog-card">
      <div class="dnslog-card-body">
        <!-- 说明文字（8 小时有效期 / 通配前缀）改为 ⓘ 气球提示：正文只留一行控件，版面更紧凑 -->
        <div class="dnslog-row">
          <label class="dnslog-label">
            {{ $t('common.customPrefixHint') }}
            <HintIcon :text="hintText" :size="13"/>
          </label>
          <input v-model="customPrefix" class="dnslog-input" :placeholder="$t('Dnslog.Ph.ExampleWildcard')" @keyup.enter="createTemp">
        </div>
        <div v-if="tempDomain" class="temp-domain-box">
          <TipBubble :content="tempDomain" class="cmd-tip"><code class="mono">{{ tempDomain }}</code></TipBubble>
          <span class="dnslog-muted">{{ $t('Dnslog.Label.ExpiresAtWithRemaining', { at: expiresAt, remaining }) }}</span>
          <button class="btn btn-sm btn-ghost" @click="copy(tempDomain)" :title="$t('Dnslog.Action.CopyTempDomain')">{{ $t('common.copy') }}</button>
        </div>
        <div v-else class="dnslog-muted">{{ $t('Dnslog.Empty.NoTempDomain') }}</div>
        <div class="dnslog-actions">
          <button class="btn btn-primary" :disabled="busy" @click="createTemp">{{ $t('Dnslog.Action.GenTempDomain') }}</button>
          <button v-if="tempDomain" class="btn btn-ghost" :disabled="busy" @click="renewTemp">{{ $t('Dnslog.Action.Renew8h') }}</button>
          <button v-if="tempDomain" class="btn btn-danger" :disabled="busy" @click="cancelTemp">{{ $t('common.recycleDomain') }}</button>
        </div>
      </div>
    </div>

    <div class="dnslog-card">
      <div class="dnslog-table-toolbar">
        <span class="dnslog-muted">{{ $t('common.recentHitsHighlighted') }}</span>
        <button class="btn btn-sm btn-danger" @click="clearRecords">{{ $t('common.clearAllOneClick') }}</button>
      </div>
      <table class="dnslog-table">
        <thead>
          <tr>
            <th style="width:70px">ID</th>
            <th style="width:150px">{{ $t('common.time') }}</th>
            <th>{{ $t('Dnslog.Field.FullDomain') }}</th>
            <th style="width:130px">{{ $t('Dnslog.Field.PacketEncoding') }}</th>
            <th style="width:130px">{{ $t('common.sourceIp') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in items" :key="r.id" :class="{ 'recent-row': isRecent(r) }">
            <td>{{ r.id }}<span v-if="isRecent(r)" class="new-capsule">NEW</span></td>
            <td>{{ r.createdAt }}</td>
            <!-- 长文本（全域名 / 载荷）按列宽截断，完整内容走气球提示 -->
            <td class="mono"><TipBubble :content="r.qname" class="cell-tip"><span class="clamped">{{ r.qname }}</span></TipBubble></td>
            <td class="mono"><TipBubble :content="r.payload || '-'" class="cell-tip"><span class="clamped">{{ r.payload || '-' }}</span></TipBubble></td>
            <td>{{ r.sourceIp }}</td>
          </tr>
          <tr v-if="!items.length"><td colspan="5" class="dnslog-empty">{{ $t('Dnslog.Empty.NoRecords') }}</td></tr>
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
// 长说明文字 → ⓘ 气球提示；被截断的长文本 → 悬浮气球（公共组件，Teleport 到 body 不会被 overflow 裁掉）
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'

// ===== 状态 =====

const { t } = useI18n()
// 说明文案（原内联段落）：有效期 8 小时 + 前缀支持 * 通配。拼成一句放进气球。
const hintText = computed(() => t('Dnslog.Label.TempDomainValidity')
  + t('Dnslog.Value.EightHours')
  + t('Dnslog.Label.RenewablePrefix')
  + ' * '
  + t('Dnslog.Label.WildcardEg')
  + ' AAAAA*'
  + t('Dnslog.Label.WildcardExplain'))
const tempDomain = ref('')
const expiresAt = ref('')
const customPrefix = ref('')
const items = ref<any[]>([])
const busy = ref(false)
// busy 超时兜底（3.536）：控制器/公共服务不可达时回包永远不来，按钮会永久灰 ——
// 每次进入 busy 起 15s 定时器强制复位（正常回包先行复位，定时器只是兜底）
let busyTimer: number | undefined
function guardBusy(): void {
  if (busyTimer) clearTimeout(busyTimer)
  busyTimer = window.setTimeout(() => { busy.value = false }, 15000)
}
const nowTick = ref(Date.now())
let unsubscribe: (() => void) | null = null
let unsubscribeAuto: (() => void) | null = null
let pollTimer: number | undefined
let tickTimer: number | undefined

// 订阅控制器广播的反连平台运行时状态：
// 其它 GUI（同一用户）生成/续期后，重新查询本用户的临时域名（GetDnslogTemp）。
// 2026-09-11：**不再**直接用广播的 DnsLogUrl 作为本面板的临时域名——该字段是控制器
// 自动申请的"扫描模板"（带 * 通配，供节点做反连替换），用户手动申请的域名不带 *；
// 之前误用它导致"没填自定义前缀却显示带 * 域名"。
// 注意：命中记录也会触发该广播，故仅在自动申请的模板地址真正变化时才重新查询（防请求风暴）。
let lastAutoDnsUrl = ''
const applyAutoDnsLogState = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: any, data: any): void => {
  if (commStr2 !== 'AutoDnsLogPluginConfig') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg) return
  const d = msg.Data || {}
  const autoUrl = String(d.DnsLogUrl || '')
  if (autoUrl === lastAutoDnsUrl) return
  lastAutoDnsUrl = autoUrl
  loadTemp()
}

const remaining = computed(() => {
  if (!expiresAt.value) return ''
  const diff = new Date(expiresAt.value.replace(' ', 'T')).getTime() - Date.now()
  if (diff <= 0) return t('common.expired')
  return t('common.durationHm', { h: Math.floor(diff / 3600000), m: Math.floor((diff % 3600000) / 60000) })
})

// 最近 2 分钟内的命中判断（行高亮 + NEW 胶囊）
function isRecent(r: any): boolean {
  const t = new Date(String(r.createdAt).replace(' ', 'T')).getTime()
  return !isNaN(t) && nowTick.value - t <= 2 * 60 * 1000 && nowTick.value >= t
}
const latestRecent = computed(() => {
  const first = items.value[0]
  return first && isRecent(first) ? first : null
})

// ===== 发送指令（控制器代理 → TestSecVulnService） =====
function send(commandA: string, data: any = {}): void {
  const result = { CommandA: commandA, Data: data }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

function loadTemp(): void {
  send('GetDnslogTemp')
}
function loadRecords(): void {
  if (document.hidden) return
  send('GetDnslogRecords', { page: 1, pageSize: 100 })
}
function loadPrefixPref(): void {
  send('GetDnslogPrefixPref')
}
async function createTemp(): Promise<void> {
  busy.value = true
  guardBusy()
  send('CreateDnslogTemp', { prefix: customPrefix.value.trim() })
}
async function renewTemp(): Promise<void> {
  busy.value = true
  guardBusy()
  send('RenewDnslogTemp')
}
async function cancelTemp(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.RecycleTempDomain'), t('Dnslog.Confirm.RecycleTempDomain'))
  if (!ok) return
  busy.value = true
  guardBusy()
  send('CancelDnslogTemp')
}
async function clearRecords(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.ClearRecords'), t('Dnslog.Confirm.ClearRecords'))
  if (!ok) return
  send('ClearDnslogRecords')
}

function copy(text: string): void {
  navigator.clipboard?.writeText(text)
  $alert.success('DNSLog', t('Dnslog.Alert.DomainCopied'), 2500)
}

// ===== 回包订阅（tcpBus 广播全部消息，按 CommandA 过滤） =====
function subscribeTcp(): void {
  unsubscribe = tcpBus.on('dnslog_record', (c1: any, c2: any, c3: any, c4: any, source: any, data: any) => {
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
        case 'GetDnslogTempResult': {
          busy.value = false
          if (d.success) {
            tempDomain.value = d.tempDomain || ''
            expiresAt.value = d.expiresAt || ''
          } else {
            platformError('DNSLog', d, t('Dnslog.Alert.GenTempDomainFailed'), 5000)
          }
          break
        }
        case 'CreateDnslogTempResult': {
          busy.value = false
          if (d.success) {
            tempDomain.value = d.tempDomain || ''
            expiresAt.value = d.expiresAt || ''
            $alert.success('DNSLog', t('Dnslog.Alert.TempDomainGenerated', { domain: tempDomain.value }), 4000)
            loadPrefixPref()
          } else {
            platformError('DNSLog', d, t('common.generateFailed'), 5000)
          }
          break
        }
        case 'RenewDnslogTempResult': {
          busy.value = false
          if (d.success) {
            expiresAt.value = d.expiresAt || expiresAt.value
            $alert.success('DNSLog', t('Dnslog.Alert.TempDomainRenewed'), 4000)
          } else {
            platformError('DNSLog', d, t('common.renewFailed'), 5000)
          }
          break
        }
        case 'CancelDnslogTempResult': {
          busy.value = false
          if (d.success) {
            tempDomain.value = ''
            expiresAt.value = ''
            $alert.success('DNSLog', t('Dnslog.Alert.TempDomainRecycled'), 3000)
          } else {
            platformError('DNSLog', d, t('common.recycleFailed'), 5000)
          }
          break
        }
        case 'GetDnslogPrefixPrefResult': {
          if (d.success && d.prefix) customPrefix.value = d.prefix
          break
        }
        case 'GetDnslogRecordsResult': {
          if (d.success) {
            items.value = Array.isArray(d.data) ? d.data : []
          }
          break
        }
        case 'ClearDnslogRecordsResult': {
          if (d.success) {
            $alert.success('DNSLog', t('common.clearedRecords', { n: d.deleted || 0 }), 4000)
            loadRecords()
          } else {
            platformError('DNSLog', d, t('common.clearFailed'), 5000)
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[DnslogRecordPanel] 回包处理异常:', err)
    }
  })
}

onMounted(() => {
  subscribeTcp()
  unsubscribeAuto = tcpBus.on('dnslog_auto_config', applyAutoDnsLogState)
  loadTemp()
  loadPrefixPref()
  loadRecords()
  pollTimer = window.setInterval(guardVisible(loadRecords), 5000)
  tickTimer = window.setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)
})

onUnmounted(() => {
  if (unsubscribe) unsubscribe()
  if (unsubscribeAuto) unsubscribeAuto()
  if (pollTimer) window.clearInterval(pollTimer)
  if (tickTimer) window.clearInterval(tickTimer)
  if (busyTimer) clearTimeout(busyTimer)
})
</script>

<style src="@/components/css/Dnslog/DnslogCommon.css" scoped></style>
<style scoped>
.dnslog-panel { padding: 8px 10px; max-width: 1100px; }
.dnslog-card { background: #fff; border-radius: 8px; box-shadow: 0 1px 3px rgba(15,23,42,.08); margin-bottom: 8px; }
.dnslog-card-body { padding: 10px 12px; }
.dnslog-row { display: flex; align-items: center; gap: 6px; margin-bottom: 6px; flex-wrap: wrap; }
.dnslog-label { display: inline-flex; align-items: center; gap: 4px; font-size: 11.5px; color: #475569; font-weight: 500; }
/* 纵向内边距 6px → 3px（2026-10-19）：四个反连面板里只有这里超出"紧凑口径"（≤4px，
   见 tests/dnslogCompact.test.ts），同族 Icmp/Tcp/Udp 都是 3px —— 统一后整组面板观感一致。 */
.dnslog-input { flex: 1; min-width: 200px; height: 30px; padding: 3px 8px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 12px; outline: none; }
.dnslog-input:focus { border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37,99,235,.12); }
.dnslog-muted { color: #94a3b8; font-size: 11.5px; }
.dnslog-actions { display: flex; gap: 6px; margin-top: 8px; }
.dnslog-table-toolbar { display: flex; align-items: center; justify-content: space-between; padding: 4px 10px; border-bottom: 1px solid #e2e8f0; }
/* table-layout: fixed —— auto 布局下 td 的 max-width 无效、省略号永不生效；
   固定布局让「全域名 / 载荷」按列宽截断（截断部分交给气球提示），行高也统一 */
.dnslog-table { width: 100%; border-collapse: collapse; font-size: 12px; table-layout: fixed; }
.dnslog-table th, .dnslog-table td { padding: 3px 8px; text-align: left; border-bottom: 1px solid #eef2f7; }
.dnslog-table th { background: #f8fafc; color: #475569; font-size: 11.5px; white-space: nowrap; }
.dnslog-table td { overflow: hidden; }
.dnslog-table tr:hover { background: #eff6ff; }
.dnslog-empty { text-align: center; color: #94a3b8; padding: 14px; }
.temp-domain-box .dnslog-muted { flex-shrink: 0;  padding:6px 6px; white-space: nowrap; }
.temp-domain-box .btn { flex-shrink: 0; }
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
