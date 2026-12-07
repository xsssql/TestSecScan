<!--
  IcmpRecordPanel.vue —— GUI 反连平台 · ICMP 反连
  ICMP 域名生成（支持自定义前缀）/ ping 命令复制 / 记录列表（一键清空 + 2 分钟高亮）
-->
<template>
  <div class="icmp-panel">
    <!-- 最新命中胶囊条 -->
    <div v-if="latestRecent" class="latest-hit-capsule">
      <span class="capsule-dot"></span>
      <span>✦ 最新命中：{{ latestRecent.sourceIp }} · {{ latestRecent.createdAt }}</span>
    </div>

    <div class="icmp-card">
      <div class="icmp-card-body">
        <!-- 说明文字改为 ⓘ 气球提示：正文只留一行控件 -->
        <div class="icmp-row">
          <label class="icmp-label">
            {{ $t('common.customPrefixHint') }}
            <HintIcon :text="hintText" :size="13"/>
          </label>
          <input v-model="customPrefix" class="icmp-input" :placeholder="$t('Dnslog.Ph.ExampleWildcard')" @keyup.enter="createIcmp">
        </div>
        <div v-if="icmpDomain" class="icmp-lines">
          <!-- 第一行：临时域名 + 设置 Ping 包大小 -->
          <div class="icmp-line">
            <div class="temp-domain-box">
              <TipBubble :content="icmpDomain" class="cmd-tip"><code class="mono">{{ icmpDomain }}</code></TipBubble>
              <span class="icmp-muted">{{ $t('Dnslog.Label.ExpiresAt', { at: icmpExpiresAt }) }}</span>
            </div>
            <div class="icmp-size-row">
              <label class="icmp-label">{{ $t('Dnslog.Field.PingSize') }}</label>
              <input v-model.number="icmpSize" class="icmp-input-num" type="number" min="1" max="65507">
              <button class="btn btn-ghost btn-sm" @click="randomSize">{{ $t('Dnslog.Action.RandomSize') }}</button>
            </div>
          </div>
          <!-- 第二行：Windows / MacOS / Linux / *nix 命令（长命令截断，完整内容走气球提示） -->
          <div class="icmp-line">
            <div class="icmp-cmd">
              <span class="icmp-muted">Windows：</span>
              <TipBubble :content="winCmd" class="cmd-tip"><code class="mono">{{ winCmd }}</code></TipBubble>
              <button class="btn btn-sm btn-ghost" @click="copy(winCmd)">{{ $t('common.copy') }}</button>
            </div>
            <div class="icmp-cmd">
              <span class="icmp-muted">MacOS / Linux / *nix：</span>
              <TipBubble :content="nixCmd" class="cmd-tip"><code class="mono">{{ nixCmd }}</code></TipBubble>
              <button class="btn btn-sm btn-ghost" @click="copy(nixCmd)">{{ $t('common.copy') }}</button>
            </div>
          </div>
        </div>
        <div v-else class="icmp-muted">{{ $t('Dnslog.Empty.NoIcmpDomain') }}</div>
        <div class="icmp-actions">
          <button class="btn btn-primary" :disabled="busy" @click="createIcmp">{{ $t('Dnslog.Action.GenIcmpDomain') }}</button>
          <button v-if="icmpDomain" class="btn btn-danger" :disabled="busy" @click="cancelIcmp">{{ $t('common.recycleDomain') }}</button>
        </div>
      </div>
    </div>

    <div class="icmp-card">
      <div class="icmp-table-toolbar">
        <span class="icmp-muted">{{ $t('common.recentHitsHighlighted') }}</span>
        <button class="btn btn-sm btn-danger" @click="clearRecords">{{ $t('common.clearAllOneClick') }}</button>
      </div>
      <table class="icmp-table">
        <thead>
          <tr>
            <th style="width:70px">ID</th>
            <th style="width:150px">{{ $t('common.time') }}</th>
            <th>{{ $t('common.sourceIp') }}</th>
            <th>{{ $t('common.attribution') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in items" :key="r.id" :class="{ 'recent-row': isRecent(r) }">
            <td>{{ r.id }}<span v-if="isRecent(r)" class="new-capsule">NEW</span></td>
            <td>{{ r.createdAt }}</td>
            <td class="mono">{{ r.sourceIp }}</td>
            <td class="mono">{{ r.ownerName || r.ownerId || '-' }}</td>
          </tr>
          <tr v-if="!items.length"><td colspan="4" class="icmp-empty">{{ $t('Dnslog.Empty.NoIcmpRecords') }}</td></tr>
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
// 长说明文字 → ⓘ 气球提示；被截断的长文本 → 悬浮气球（Teleport 到 body，不被 overflow 裁掉）
import HintIcon from '@/components/other/HintIcon.vue'
import TipBubble from '@/components/other/TipBubble.vue'


const { t } = useI18n()
// 说明文案（原内联段落）+ 两条 ping 命令：都改成计算属性，模板与复制共用同一份文本（不会两处走样）
const hintText = computed(() => 'ICMP Size Logger'
  + t('Dnslog.Label.IcmpHowTo')
  + t('Dnslog.Label.IcmpHowItWorks')
  + ' * '
  + t('Dnslog.Label.WildcardPeriod'))
const winCmd = computed(() => `ping -l ${icmpSize.value} ${icmpDomain.value}`)
const nixCmd = computed(() => `ping -c 4 -s ${icmpSize.value} ${icmpDomain.value}`)
const icmpDomain = ref('')
const icmpExpiresAt = ref('')
const icmpSize = ref(864)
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

// 订阅控制器广播的反连平台运行时状态：其它 GUI（同一用户）生成/续期后重新查询本用户的 ICMP 域名。
// 2026-09-11：**不再**直接用广播的 IcmpUrl——该字段是控制器自动申请的"扫描模板"（带 * 通配），
// 用户手动申请/查看的 ICMP 域名来自 GetIcmpTemp（不带 *）。
// 仅当自动申请模板地址真正变化时才查询（命中记录也会触发该广播，避免请求风暴）。
let lastAutoIcmpUrl = ''
const applyAutoIcmpState = (commStr1: string, commStr2: string, commStr3: string, commStr4: string, source: any, data: any): void => {
  if (commStr2 !== 'AutoDnsLogPluginConfig') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg) return
  const d = msg.Data || {}
  const autoUrl = String(d.IcmpUrl || '')
  if (autoUrl === lastAutoIcmpUrl) return
  lastAutoIcmpUrl = autoUrl
  loadTemp()
}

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
function loadRecords(): void {
  if (document.hidden) return
  send('GetIcmpRecords', { page: 1, pageSize: 100 })
}
function loadTemp(): void {
  send('GetIcmpTemp')
}
function loadPrefixPref(): void {
  send('GetDnslogPrefixPref')
}
async function createIcmp(): Promise<void> {
  busy.value = true
  guardBusy()
  send('CreateIcmpTemp', { prefix: customPrefix.value.trim() })
}
async function cancelIcmp(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.RecycleIcmpDomain'), t('Dnslog.Confirm.RecycleIcmpDomain'))
  if (!ok) return
  busy.value = true
  guardBusy()
  send('CancelIcmpTemp')
}
function randomSize(): void {
  icmpSize.value = 100 + Math.floor(Math.random() * 1101)
}
function copy(text: string): void {
  navigator.clipboard?.writeText(text)
  $alert.success('ICMP', t('Dnslog.Alert.CommandCopied'), 2500)
}
async function clearRecords(): Promise<void> {
  const ok = await $alert.confirm(t('Dnslog.Action.ClearIcmpRecords'), t('Dnslog.Confirm.ClearIcmpRecords'))
  if (!ok) return
  send('ClearIcmpRecords')
}

// parsePingSize 从服务端 pingHint（如 "ping -c 4 -s 1024 xxx"）提取建议包长；
// 服务端按「ICMP 最小包长」设置动态返回，保证复制的命令不会被包长过滤忽略
function parsePingSize(hint: any): number {
  const m = /(?:^|\s)-(?:s|l)\s+(\d{1,5})(?:\s|$)/.exec(String(hint || ''))
  return m ? Number(m[1]) : 0
}

function subscribeTcp(): void {
  unsubscribe = tcpBus.on('icmp_record', (c1: any, c2: any, c3: any, c4: any, source: any, data: any) => {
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
        case 'CreateIcmpTempResult': {
          busy.value = false
          if (d.success) {
            icmpDomain.value = d.tempDomain || ''
            icmpSize.value = parsePingSize(d.pingHint) || 864
            icmpExpiresAt.value = d.expiresAt || ''
            $alert.success('ICMP', t('Dnslog.Alert.IcmpDomainGenerated', { domain: icmpDomain.value }), 4000)
            loadPrefixPref()
          } else {
            platformError('ICMP', d, t('common.generateFailed'), 5000)
          }
          break
        }
        case 'CancelIcmpTempResult': {
          busy.value = false
          if (d.success) {
            icmpDomain.value = ''
            icmpExpiresAt.value = ''
            $alert.success('ICMP', t('Dnslog.Alert.IcmpDomainRecycled'), 3000)
          } else {
            platformError('ICMP', d, t('common.recycleFailed'), 5000)
          }
          break
        }
        case 'GetIcmpTempResult': {
          if (d.success) {
            icmpDomain.value = d.tempDomain || ''
            icmpExpiresAt.value = d.expiresAt || ''
          }
          break
        }
        case 'GetIcmpRecordsResult': {
          if (d.success) {
            items.value = Array.isArray(d.data) ? d.data : []
          }
          break
        }
        case 'ClearIcmpRecordsResult': {
          if (d.success) {
            $alert.success('ICMP', t('common.clearedRecords', { n: d.deleted || 0 }), 4000)
            loadRecords()
          } else {
            platformError('ICMP', d, t('common.clearFailed'), 5000)
          }
          break
        }
        case 'GetDnslogPrefixPrefResult': {
          if (d.success && d.prefix) customPrefix.value = d.prefix
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[IcmpRecordPanel] 回包处理异常:', err)
    }
  })
}

onMounted(() => {
  subscribeTcp()
  unsubscribeAuto = tcpBus.on('dnslog_auto_config', applyAutoIcmpState)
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
.icmp-panel { padding: 8px 10px; max-width: 1100px; }
.icmp-card { background: #fff; border-radius: 8px; box-shadow: 0 1px 3px rgba(15,23,42,.08); margin-bottom: 8px; }
.icmp-card-body { padding: 10px 12px; }
.icmp-row { display: flex; align-items: center; gap: 6px; margin-bottom: 6px; flex-wrap: wrap; }
.icmp-label { font-size: 11.5px; color: #475569; font-weight: 500; }
.icmp-input { flex: 1; min-width: 200px; height:32px; padding: 3px 8px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 12px; outline: none; }
.icmp-input:focus { border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37,99,235,.12); }
.icmp-input-num { width: 90px; padding: 3px 8px; height: 30px; border: 1px solid #e2e8f0; border-radius: 5px; font-size: 12px; outline: none; flex-shrink: 0; }
.icmp-input-num:focus { border-color: #2563eb; box-shadow: 0 0 0 2px rgba(37,99,235,.12); }
.icmp-lines { display: flex; flex-direction: column; gap: 5px; margin-top: 6px; min-width: 0; }
.icmp-line { display: flex; align-items: center; gap: 8px; flex-wrap: nowrap; min-width: 0; overflow: hidden; }
.icmp-size-row { display: flex; align-items: center; gap: 5px; flex: 0 1 auto; min-width: 0; }
.icmp-size-row .icmp-label { flex-shrink: 0; white-space: nowrap; }
.icmp-size-row .btn { flex-shrink: 1; max-width: 150px; overflow: hidden; text-overflow: ellipsis; }
.icmp-cmd { display: inline-flex; align-items: center; gap: 5px; flex: 1 1 0; min-width: 0; }
.icmp-cmd .icmp-muted { flex-shrink: 0; white-space: nowrap; }
.icmp-cmd code { flex: 1 1 0; min-width: 0; height:30px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; background: #f1f5f9; padding: 6px 8px; border-radius: 5px; font-size: 11.5px; color: #0f766e; }
.icmp-cmd .btn { flex-shrink: 0; }
.icmp-muted { color: #94a3b8; font-size: 11.5px; }
.icmp-actions { display: flex; gap: 6px; margin-top: 8px; }
.icmp-table-toolbar { display: flex; align-items: center; justify-content: space-between; padding: 4px 10px; border-bottom: 1px solid #e2e8f0; }
.icmp-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.icmp-table th, .icmp-table td { padding: 3px 8px; text-align: left; border-bottom: 1px solid #eef2f7; }
.icmp-table th { background: #f8fafc; color: #475569; font-size: 11.5px; white-space: nowrap; }
.icmp-table tr:hover { background: #eff6ff; }
.icmp-empty { text-align: center; color: #94a3b8; padding: 14px; }
.temp-domain-box .icmp-muted { flex-shrink: 0; white-space: nowrap; }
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
