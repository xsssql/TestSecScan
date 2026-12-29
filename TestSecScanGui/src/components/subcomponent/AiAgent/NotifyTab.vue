<!--
  /src/components/subcomponent/AiAgent/NotifyTab.vue
  通知配置 tab（2026-12-20，AI-ARTEX 融合第三轮补缺）。
  第二轮 R8 把通知后端做完了（dispatch/AiNotify.go：webhook / smtp、实时或摘要、关键字与等级过滤），
  但配置只能手改 CtlConfig.yaml 的 ai.notifyJson——填错一个引号就静默失效。这里给出表单、
  单通道「发送测试」与待发队列概况（"配了但发不出去"能在界面上看出来）。
  保存走 saveAiConfigPatch 的 notifyJson 键（按字段增量，不会回滚其它 tab）；控制器写入口有严格校验。
  2026-12-20 界面美化：拨动开关替代原生复选框、分区卡片、统一输入控件与统计卡片。
-->
<template>
  <div class="nt-tab">
    <div class="nt-toolbar">
      <label class="nt-toggle" :class="{ on: cfg.enabled }">
        <input v-model="cfg.enabled" type="checkbox" />
        <span class="nt-toggle-track"><span class="nt-toggle-thumb"></span></span>
        <span class="nt-toggle-title">{{ $t('AiNotify.Enabled') }}</span>
      </label>
      <span class="nt-note">{{ $t('AiNotify.Note') }}</span>
      <button class="nt-btn nt-btn-primary" :disabled="saving" @click="save">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>
        {{ saving ? $t('common.saving') : $t('common.save') }}
      </button>
    </div>
    <div v-if="saveMsg" class="nt-msg" :class="{ 'is-error': !saveOk }">
      <span class="nt-msg-dot"></span>{{ saveMsg }}
    </div>

    <div class="nt-body" :class="{ 'is-off': !cfg.enabled }">
      <!-- 触发与过滤 -->
      <section class="nt-card">
        <div class="nt-card-head">
          <span class="nt-card-icon icon-basic">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-4l-3 9L9 3l-3 9H2"/></svg>
          </span>
          <span class="nt-card-title">{{ $t('AiNotify.Section.Basic') }}</span>
        </div>
        <div class="nt-form">
          <label class="nt-field">
            <span class="nt-flabel">{{ $t('AiNotify.Mode') }}</span>
            <span class="nt-control">
              <select v-model="cfg.mode" class="nt-select">
                <option value="realtime">{{ $t('AiNotify.ModeOpt.realtime') }}</option>
                <option value="digest">{{ $t('AiNotify.ModeOpt.digest') }}</option>
              </select>
            </span>
          </label>
          <label v-if="cfg.mode === 'digest'" class="nt-field">
            <span class="nt-flabel">{{ $t('AiNotify.DigestMinutes') }}</span>
            <span class="nt-control nt-inline">
              <input v-model.number="cfg.digestMinutes" type="number" min="1" max="1440" class="nt-input" />
              <span class="nt-unit">{{ $t('AiNotify.MinutesUnit') }}</span>
            </span>
          </label>
          <label class="nt-field">
            <span class="nt-flabel">{{ $t('AiNotify.MinRank') }}</span>
            <span class="nt-control">
              <select v-model="cfg.minRank" class="nt-select">
                <option v-for="r in ['', 'low', 'medium', 'high', 'critical']" :key="r" :value="r">{{ r ? $t('AiNotify.Rank.' + r) : $t('AiNotify.RankAny') }}</option>
              </select>
            </span>
          </label>
          <label class="nt-field">
            <span class="nt-flabel">{{ $t('AiNotify.MaxQueue') }}</span>
            <span class="nt-control">
              <input v-model.number="cfg.maxQueue" type="number" min="0" class="nt-input" />
            </span>
          </label>
        </div>
        <label class="nt-field nt-field-block">
          <span class="nt-flabel">{{ $t('AiNotify.Filters') }}</span>
          <textarea v-model="filtersText" class="nt-textarea" spellcheck="false" :placeholder="$t('AiNotify.FiltersPlaceholder')"></textarea>
        </label>
      </section>

      <!-- 通知通道 -->
      <section class="nt-card">
        <div class="nt-card-head">
          <span class="nt-card-icon icon-channel">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/><polyline points="22,6 12,13 2,6"/></svg>
          </span>
          <span class="nt-card-title">{{ $t('AiNotify.Section.Channels') }}</span>
          <span class="nt-card-sub">{{ cfg.channels.length }} / 8</span>
          <button class="nt-btn nt-btn-primary nt-btn-sm nt-add" :disabled="cfg.channels.length >= 8" @click="addChannel">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
            {{ $t('AiNotify.AddChannel') }}
          </button>
        </div>
        <div v-if="!cfg.channels.length" class="nt-empty">{{ $t('AiNotify.AddChannel') }}</div>
        <div v-for="(ch, i) in cfg.channels" :key="i" class="nt-channel" :class="{ 'is-off': !ch.enabled }">
          <div class="nt-channel-head">
            <label class="nt-toggle nt-toggle-sm" :class="{ on: ch.enabled }">
              <input v-model="ch.enabled" type="checkbox" />
              <span class="nt-toggle-track"><span class="nt-toggle-thumb"></span></span>
            </label>
            <span class="nt-channel-idx">{{ i + 1 }}</span>
            <input v-model="ch.name" class="nt-input nt-name" :placeholder="$t('AiNotify.Channel.NamePlaceholder')" />
            <span class="nt-control nt-type">
              <select v-model="ch.type" class="nt-select">
                <option value="webhook">webhook</option>
                <option value="smtp">smtp</option>
              </select>
            </span>
            <span class="nt-channel-ops">
              <button class="nt-btn nt-btn-sm" :disabled="testing === i || !channelComplete(ch)" @click="testChannel(i)">
                {{ testing === i ? $t('AiNotify.Testing') : $t('AiNotify.Test') }}
              </button>
              <button class="nt-btn nt-btn-sm nt-btn-ghost-danger" :title="$t('common.delete')" @click="removeChannel(i)">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/></svg>
              </button>
            </span>
          </div>
          <div v-if="testMsg[i]" class="nt-msg nt-msg-inline" :class="{ 'is-error': !testOk[i] }">
            <span class="nt-msg-dot"></span>{{ testMsg[i] }}
          </div>

          <div v-if="ch.type === 'webhook'" class="nt-form">
            <label class="nt-field">
              <span class="nt-flabel">URL</span>
              <span class="nt-control"><input v-model="ch.url" class="nt-input" placeholder="https://..." /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.Token') }}</span>
              <span class="nt-control"><input v-model="ch.token" type="password" class="nt-input" autocomplete="new-password" /></span>
            </label>
          </div>
          <div v-else class="nt-form">
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.SmtpHost') }}</span>
              <span class="nt-control"><input v-model="ch.smtpHost" class="nt-input" placeholder="smtp.example.com:465" /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.MailTo') }}</span>
              <span class="nt-control"><input v-model="ch.mailTo" class="nt-input" placeholder="a@example.com, b@example.com" /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.SmtpUser') }}</span>
              <span class="nt-control"><input v-model="ch.smtpUser" class="nt-input" autocomplete="off" /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.SmtpPass') }}</span>
              <span class="nt-control"><input v-model="ch.smtpPass" type="password" class="nt-input" autocomplete="new-password" /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.MailFrom') }}</span>
              <span class="nt-control"><input v-model="ch.mailFrom" class="nt-input" /></span>
            </label>
          </div>
          <div class="nt-form nt-form-rate">
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.RatePerSec') }}</span>
              <span class="nt-control"><input v-model.number="ch.ratePerSec" type="number" min="0" step="0.1" class="nt-input" /></span>
            </label>
            <label class="nt-field">
              <span class="nt-flabel">{{ $t('AiNotify.Channel.Burst') }}</span>
              <span class="nt-control"><input v-model.number="ch.burst" type="number" min="0" class="nt-input" /></span>
            </label>
          </div>
        </div>
      </section>

      <!-- 待发队列 -->
      <section class="nt-card">
        <div class="nt-card-head">
          <span class="nt-card-icon icon-queue">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
          </span>
          <span class="nt-card-title">{{ $t('AiNotify.Section.Queue') }}</span>
          <span class="nt-card-ops">
            <button class="nt-btn nt-btn-sm" @click="loadQueue">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
              {{ $t('AiNotify.Queue.Refresh') }}
            </button>
            <button class="nt-btn nt-btn-sm nt-btn-primary" :disabled="!queue || !queue.Pending" @click="flushNow">{{ $t('AiNotify.Queue.Flush') }}</button>
          </span>
        </div>
        <div v-if="queue" class="nt-stats">
          <div class="nt-stat" :class="{ 'is-warn': queue.Pending > 0 }">
            <div class="nt-stat-value">{{ queue.Pending }}</div>
            <div class="nt-stat-label">{{ $t('AiNotify.Queue.PendingShort') }}</div>
          </div>
          <div class="nt-stat" :class="{ 'is-error': queue.Failed > 0 }">
            <div class="nt-stat-value">{{ queue.Failed }}</div>
            <div class="nt-stat-label">{{ $t('AiNotify.Queue.FailedShort') }}</div>
          </div>
          <div class="nt-stat nt-stat-wide">
            <div class="nt-stat-value nt-stat-time">{{ queue.OldestAt || '—' }}</div>
            <div class="nt-stat-label">{{ $t('AiNotify.Queue.OldestShort') }}</div>
          </div>
          <div class="nt-stat nt-stat-wide">
            <div class="nt-stat-value nt-stat-time">{{ queue.LastRun || '—' }}</div>
            <div class="nt-stat-label">{{ $t('AiNotify.Queue.LastRunShort') }}</div>
          </div>
        </div>
        <div v-else class="nt-empty">—</div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import { getCachedAiConfig, saveAiConfigPatch } from './aiConfigBus'

const { t } = useI18n()

interface Channel {
  name: string; enabled: boolean; type: string; url: string; token: string
  smtpHost: string; smtpUser: string; smtpPass: string; mailFrom: string; mailTo: string
  ratePerSec: number; burst: number
}
const newChannel = (): Channel => ({ name: '', enabled: true, type: 'webhook', url: '', token: '', smtpHost: '', smtpUser: '', smtpPass: '', mailFrom: '', mailTo: '', ratePerSec: 0, burst: 0 })

const cfg = reactive<{ enabled: boolean; mode: string; digestMinutes: number; minRank: string; maxQueue: number; channels: Channel[] }>({
  enabled: false, mode: 'digest', digestMinutes: 30, minRank: '', maxQueue: 0, channels: []
})
const filtersText = ref('')
const saving = ref(false)
const saveMsg = ref('')
const saveOk = ref(false)
const testing = ref(-1)
const testMsg = reactive<Record<number, string>>({})
const testOk = reactive<Record<number, boolean>>({})
const queue = ref<{ Pending: number; Failed: number; OldestAt: string; LastRun: string } | null>(null)
const unsubs: Array<() => void> = []

const unwrap = (data: any): any => tcpBus.parseData(data)?.Data ?? null

function loadFromCache(): void {
  const n: any = getCachedAiConfig()?.notify
  if (!n || typeof n !== 'object') return
  cfg.enabled = !!n.enabled
  cfg.mode = n.mode === 'realtime' ? 'realtime' : 'digest'
  cfg.digestMinutes = Number(n.digestMinutes) > 0 ? Number(n.digestMinutes) : 30
  cfg.minRank = String(n.minRank || '')
  cfg.maxQueue = Number(n.maxQueue) > 0 ? Number(n.maxQueue) : 0
  filtersText.value = (Array.isArray(n.filters) ? n.filters : []).join('\n')
  cfg.channels = (Array.isArray(n.channels) ? n.channels : []).map((c: any) => ({ ...newChannel(), ...c }))
  for (const k of Object.keys(testMsg)) { delete testMsg[Number(k)]; delete testOk[Number(k)] }
}
loadFromCache()
watch(() => getCachedAiConfig(), loadFromCache)

// 通道是否齐全（控制器 aiNotifyChannelOK 同口径）：不齐全的通道既不能测试、保存时也不算启用
function channelComplete(ch: Channel): boolean {
  if (ch.type === 'webhook') return /^https?:\/\//i.test(String(ch.url || '').trim())
  return !!String(ch.smtpHost || '').trim() && !!String(ch.mailTo || '').trim()
}

function payload(): string {
  const channels = cfg.channels.filter(ch => ch.type === 'webhook' || ch.type === 'smtp')
  for (const ch of channels) if (!channelComplete(ch)) ch.enabled = false
  return JSON.stringify({
    enabled: cfg.enabled, mode: cfg.mode, digestMinutes: cfg.digestMinutes, minRank: cfg.minRank, maxQueue: cfg.maxQueue,
    filters: filtersText.value.split('\n').map(s => s.trim()).filter(Boolean),
    channels
  })
}

function save(): void {
  saveMsg.value = ''
  saving.value = true
  saveAiConfigPatch({ notifyJson: payload() }, (ok, msg) => {
    saving.value = false
    saveOk.value = ok
    saveMsg.value = ok ? t('AiNotify.Saved') : (t('AiNotify.SaveFailed') + (msg ? '：' + msg : ''))
    if (ok) loadQueue()
  })
}

const addChannel = (): void => { cfg.channels.push(newChannel()) }
const removeChannel = (i: number): void => {
  cfg.channels.splice(i, 1)
  delete testMsg[i]
  delete testOk[i]
}

function testChannel(i: number): void {
  const ch = cfg.channels[i]
  if (!ch || !channelComplete(ch)) return
  testing.value = i
  testMsg[i] = ''
  const off = tcpBus.on('TestAiNotifyChannel', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
    if (c2 !== 'TestAiNotifyChannel' || !data) return
    const d = unwrap(data)
    if (!d) return
    off()
    testing.value = -1
    testOk[i] = !!d.Success
    testMsg[i] = String(d.Message || (d.Success ? 'OK' : ''))
  }, false)
  unsubs.push(off)
  window.api?.TcpSend('MainGui', 'TestAiNotifyChannel', '', '',
    JSON.stringify({ CommandA: 'TestAiNotifyChannel', Data: { ...ch, enabled: true } }))?.catch(() => { off(); testing.value = -1 })
}

function loadQueue(): void {
  window.api?.TcpSend('MainGui', 'GetAiNotifyQueue', '', '',
    JSON.stringify({ CommandA: 'GetAiNotifyQueue', Data: {} }))?.catch(() => {})
}
const handleQueue = (name: string) => (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any): void => {
  if (c2 !== name || !data) return
  const d = unwrap(data)
  if (d && d.Success) queue.value = d
}
// 「立即发送」走独立指令名，回包带发送后的队列概况
const flushNow = (): void => {
  window.api?.TcpSend('MainGui', 'FlushAiNotify', '', '', JSON.stringify({ CommandA: 'FlushAiNotify', Data: {} }))?.catch(() => {})
}

onMounted(() => {
  unsubs.push(tcpBus.on('GetAiNotifyQueue', handleQueue('GetAiNotifyQueue'), false))
  unsubs.push(tcpBus.on('FlushAiNotify', handleQueue('FlushAiNotify'), false))
  loadQueue()
})
onUnmounted(() => { unsubs.forEach(fn => fn()) })
</script>

<style scoped>
.nt-tab { display: flex; flex-direction: column; height: 100%; background: #f4f6fa; color: #1e293b; }

/* 顶栏 */
.nt-toolbar {
  display: flex; align-items: center; gap: 14px; padding: 10px 16px;
  background: #fff; border-bottom: 1px solid #e5e9f0; flex-shrink: 0;
}
.nt-toolbar .nt-btn-primary { margin-left: auto; }
.nt-note { font-size: 12px; color: #8a94a6; }

/* 拨动开关（替代原生复选框） */
.nt-toggle { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; user-select: none; }
.nt-toggle input { position: absolute; opacity: 0; width: 0; height: 0; }
.nt-toggle-track {
  position: relative; width: 38px; height: 20px; border-radius: 10px; background: #d3dae5;
  transition: background .18s ease; flex-shrink: 0;
}
.nt-toggle-thumb {
  position: absolute; top: 2px; left: 2px; width: 16px; height: 16px; border-radius: 50%;
  background: #fff; box-shadow: 0 1px 3px rgba(15, 23, 42, .28); transition: transform .18s ease;
}
.nt-toggle.on .nt-toggle-track { background: #4a80f0; }
.nt-toggle.on .nt-toggle-thumb { transform: translateX(18px); }
.nt-toggle-sm .nt-toggle-track { width: 32px; height: 17px; }
.nt-toggle-sm .nt-toggle-thumb { width: 13px; height: 13px; }
.nt-toggle-sm.on .nt-toggle-thumb { transform: translateX(15px); }
.nt-toggle-title { font-size: 13px; font-weight: 600; }

/* 提示条 */
.nt-msg {
  display: flex; align-items: center; gap: 8px; font-size: 12px; padding: 6px 16px;
  color: #15803d; background: #f0fdf4; border-bottom: 1px solid #e5e9f0;
}
.nt-msg-dot { width: 7px; height: 7px; border-radius: 50%; background: #22c55e; flex-shrink: 0; }
.nt-msg.is-error { color: #b91c1c; background: #fef2f2; }
.nt-msg.is-error .nt-msg-dot { background: #ef4444; }
.nt-msg-inline { padding: 5px 10px; border-radius: 6px; border: none; margin-bottom: 8px; }

/* 主体：分区卡片 */
.nt-body { padding: 12px 16px 20px; overflow: auto; flex: 1; transition: opacity .2s ease; }
.nt-body.is-off { opacity: .62; }
.nt-card {
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px;
  padding: 12px 14px 14px; margin-bottom: 12px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
}
.nt-card-head { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.nt-card-icon {
  display: inline-flex; align-items: center; justify-content: center;
  width: 24px; height: 24px; border-radius: 7px; flex-shrink: 0;
}
.nt-card-icon.icon-basic { background: #eef3ff; color: #4a80f0; }
.nt-card-icon.icon-channel { background: #fdf2f8; color: #db2777; }
.nt-card-icon.icon-queue { background: #ecfeff; color: #0891b2; }
.nt-card-title { font-size: 13px; font-weight: 600; }
.nt-card-sub { font-size: 11px; color: #94a3b8; font-variant-numeric: tabular-nums; }
.nt-card-ops { margin-left: auto; display: flex; gap: 6px; }
.nt-add { margin-left: auto; }

/* 表单 */
.nt-form { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 8px 14px; }
.nt-form-rate { grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); }
.nt-field { display: flex; align-items: center; gap: 8px; min-width: 0; font-size: 12px; }
.nt-field-block { display: block; margin-top: 10px; }
.nt-field-block .nt-flabel { margin-bottom: 5px; }
.nt-flabel { color: #64748b; min-width: 76px; text-align: right; flex-shrink: 0; }
.nt-control { position: relative; display: flex; align-items: center; flex: 1; min-width: 0; }
.nt-inline { flex: 0 0 200px; }
.nt-unit { margin-left: 8px; color: #94a3b8; white-space: nowrap; }

.nt-input, .nt-select, .nt-textarea {
  width: 100%; box-sizing: border-box; font-size: 12px; color: #1e293b; background: #fff;
  border: 1px solid #d6dde8; border-radius: 7px;
  transition: border-color .15s ease, box-shadow .15s ease;
}
.nt-input, .nt-select { height: 30px; padding: 0 10px; }
.nt-input:hover, .nt-select:hover, .nt-textarea:hover { border-color: #b6c2d4; }
.nt-input:focus, .nt-select:focus, .nt-textarea:focus {
  outline: none; border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16);
}
.nt-input::placeholder, .nt-textarea::placeholder { color: #a8b2c2; }
/* 下拉框：自绘箭头，去掉原生外观 */
.nt-select {
  appearance: none; -webkit-appearance: none; padding-right: 28px; cursor: pointer;
  background-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='10' height='6' viewBox='0 0 10 6'><path d='M1 1l4 4 4-4' fill='none' stroke='%2364748b' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'/></svg>");
  background-repeat: no-repeat; background-position: right 10px center;
}
.nt-type { flex: 0 0 110px; }
.nt-name { flex: 1; max-width: 260px; font-weight: 600; }
.nt-textarea {
  min-height: 64px; padding: 8px 10px; resize: vertical; line-height: 1.5;
  font-family: ui-monospace, Consolas, "Courier New", monospace;
}

/* 通道卡片 */
.nt-channel {
  padding: 10px 12px; border: 1px solid #e9edf3; border-radius: 8px; margin-bottom: 8px;
  background: #fafbfd; transition: opacity .2s ease, border-color .15s ease;
}
.nt-channel:hover { border-color: #c9d4e3; }
.nt-channel.is-off { opacity: .66; }
.nt-channel-head { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; }
.nt-channel-idx {
  display: inline-flex; align-items: center; justify-content: center;
  min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px;
  background: #eef2f7; color: #64748b; font-size: 11px; font-weight: 600;
}
.nt-channel-ops { margin-left: auto; display: flex; gap: 6px; }
.nt-empty {
  font-size: 12px; color: #94a3b8; text-align: center; padding: 16px 0;
  border: 1px dashed #dbe2ec; border-radius: 8px;
}

/* 统计卡片 */
.nt-stats { display: grid; grid-template-columns: 1fr 1fr 1.6fr 1.6fr; gap: 10px; }
.nt-stat {
  padding: 10px 12px; border-radius: 8px; background: #f7f9fc; border: 1px solid #e9edf3;
}
.nt-stat.is-warn { background: #fffbeb; border-color: #fde68a; }
.nt-stat.is-error { background: #fef2f2; border-color: #fecaca; }
.nt-stat-value { font-size: 22px; font-weight: 700; line-height: 1.1; color: #0f172a; font-variant-numeric: tabular-nums; }
.nt-stat.is-warn .nt-stat-value { color: #b45309; }
.nt-stat.is-error .nt-stat-value { color: #dc2626; }
.nt-stat-time { font-size: 13px; padding-top: 5px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.nt-stat-label { font-size: 11px; color: #8a94a6; margin-top: 3px; }

/* 按钮（统一风格，不依赖父组件的 scoped 样式） */
.nt-btn {
  display: inline-flex; align-items: center; gap: 5px;
  font-size: 12px; line-height: 1; padding: 0 12px; height: 30px; border-radius: 7px;
  border: 1px solid #d6dde8; background: #fff; color: #334155; cursor: pointer;
  transition: background .15s ease, border-color .15s ease, color .15s ease, box-shadow .15s ease;
}
.nt-btn:hover:not(:disabled) { background: #f1f5f9; border-color: #b6c2d4; }
.nt-btn:active:not(:disabled) { transform: translateY(0.5px); }
.nt-btn:disabled { opacity: .5; cursor: not-allowed; }
.nt-btn:focus-visible { outline: none; border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.nt-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.nt-btn-primary:hover:not(:disabled) { background: #3a6fd8; border-color: #3a6fd8; }
.nt-btn-sm { height: 26px; padding: 0 10px; font-size: 11px; border-radius: 6px; }
.nt-btn-ghost-danger { border-color: transparent; background: transparent; color: #dc2626; padding: 0 6px; }
.nt-btn-ghost-danger:hover:not(:disabled) { background: #fef2f2; border-color: #fecaca; color: #b91c1c; }

@media (max-width: 720px) {
  .nt-stats { grid-template-columns: 1fr 1fr; }
  .nt-flabel { min-width: 64px; }
}
</style>
