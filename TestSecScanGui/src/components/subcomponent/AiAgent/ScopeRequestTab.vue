<!--
  /src/components/subcomponent/AiAgent/ScopeRequestTab.vue
  范围申请 tab（2026-12-20，AI-ARTEX 融合第三轮 T8-①）。
  AiAgent 的 network_access 工具遇到白名单外的主机时，会把"直接拒绝"变成一条显式申请。
  此前这些申请只落文件 + 进会话事件，管理员想批准只能去改任务目标，也没有列表可看。
  本页：拉申请列表 → 逐条批准 / 拒绝。批准后控制器放行该（任务, 主机），并通过"用户引导提示"
  通道通知发起申请的会话继续（模型被告知不要轮询，所以必须主动通知）。
  新申请到达或被处置时控制器扇出 AiScopeRequestChanged（不带数据），这里收到后重拉。
  2026-12-20 界面美化：状态统计卡片、状态筛选、卡片化表格、统一按钮与徽标。
  2026-12-27 顶部「自动批准」开关：缺省开，开启时控制器把越界申请直接记为 approved（auto=true）并放行，
  列表里显示为"自动批准"；无人值守时不会卡在等批准。开关经 SetAiScopeAutoApprove 落盘到控制器。
-->
<template>
  <div class="sr-tab">
    <div class="sr-toolbar">
      <span class="sr-title">
        <span class="sr-title-icon">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
        </span>
        {{ $t('AiScopeRequests.CountInfo', { pending: pendingCount, total: requests.length }) }}
      </span>
      <span class="sr-note">{{ $t('AiScopeRequests.Note') }}</span>
      <button class="sr-btn" :disabled="loading" @click="load">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
        {{ loading ? $t('common.loading') : $t('common.refresh') }}
      </button>
    </div>
    <!-- 自动批准开关（2026-12-27）：扫描器多数时候无人值守，开启时申请直接放行并留痕；缺省开 -->
    <div class="sr-auto">
      <label class="sr-auto-main">
        <span class="sr-switch" :class="{ on: autoApprove }" role="switch" :aria-checked="autoApprove" :aria-disabled="autoSaving" tabindex="0" @click="setAuto(!autoApprove)" @keydown.enter.prevent="setAuto(!autoApprove)" @keydown.space.prevent="setAuto(!autoApprove)">
          <span class="sr-switch-knob"></span>
        </span>
        <span class="sr-auto-title">{{ $t('AiScopeRequests.AutoApprove.Title') }}</span>
        <span class="sr-auto-default">{{ $t('AiScopeRequests.AutoApprove.Default') }}</span>
      </label>
      <div class="sr-auto-desc">{{ $t('AiScopeRequests.AutoApprove.Desc') }}</div>
    </div>
    <transition name="sr-msg">
      <div v-if="message" class="sr-message" :class="{ 'is-error': messageIsError }">
        <span class="sr-msg-dot"></span>{{ message }}
      </div>
    </transition>

    <div class="sr-stats">
      <button v-for="s in statCards" :key="s.key" class="sr-stat" :class="[s.key, { active: filter === s.key }]" @click="filter = filter === s.key ? '' : s.key">
        <div class="sr-stat-value">{{ s.value }}</div>
        <div class="sr-stat-label">{{ s.label }}</div>
      </button>
    </div>

    <div class="sr-body">
      <div v-if="!filtered.length" class="sr-empty">
        <svg width="34" height="34" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z"/><line x1="1" y1="1" x2="23" y2="23"/></svg>
        <div>{{ filter ? $t('AiScopeRequests.EmptyFiltered') : $t('AiScopeRequests.Empty') }}</div>
      </div>
      <table v-else class="sr-table">
        <thead>
          <tr>
            <th>{{ $t('AiScopeRequests.Col.Time') }}</th>
            <th>{{ $t('AiScopeRequests.Col.Host') }}</th>
            <th>{{ $t('AiScopeRequests.Col.Task') }}</th>
            <th>{{ $t('AiScopeRequests.Col.Reason') }}</th>
            <th>{{ $t('AiScopeRequests.Col.Status') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in filtered" :key="`${r.taskIde}|${r.host}|${r.at}|${i}`" :class="{ 'is-pending': r.status === 'pending' }">
            <td class="sr-time">{{ r.at }}</td>
            <td><span class="sr-host" :title="r.host">{{ r.host }}</span></td>
            <td><span class="sr-task" :title="r.taskIde">{{ r.taskIde || '—' }}</span></td>
            <td class="sr-reason" :title="r.reason">{{ r.reason || '—' }}</td>
            <td><span class="sr-status" :class="'st-' + r.status"><span class="sr-status-dot"></span>{{ statusLabel(r) }}</span></td>
            <td class="sr-ops">
              <template v-if="r.status === 'pending'">
                <button class="sr-btn sr-btn-approve" :disabled="busyKey === keyOf(r)" @click="decide(r, true)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
                  {{ $t('AiScopeRequests.Approve') }}
                </button>
                <button class="sr-btn sr-btn-reject" :disabled="busyKey === keyOf(r)" @click="decide(r, false)">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
                  {{ $t('AiScopeRequests.Reject') }}
                </button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'

interface ScopeRequest {
  at: string
  sessionId?: string
  taskIde: string
  host: string
  reason?: string
  status: 'pending' | 'granted' | 'approved' | 'rejected' | string
  decidedAt?: string
  auto?: boolean // 由「自动批准」开关放行（非管理员手动批准）
}

const { t } = useI18n()
const requests = ref<ScopeRequest[]>([])
const loading = ref(false)
const busyKey = ref('')
const message = ref('')
const messageIsError = ref(false)
// 状态筛选：点统计卡片切换，再点取消
const filter = ref('')
// 自动批准开关：控制器缺省开；以列表回包里的 AutoApprove 为准，保存中禁止重复点击
const autoApprove = ref(true)
const autoSaving = ref(false)

const pendingCount = computed(() => requests.value.filter((r) => r.status === 'pending').length)
const filtered = computed(() => filter.value ? requests.value.filter((r) => r.status === filter.value) : requests.value)
const statCards = computed(() => [
  { key: 'pending', value: pendingCount.value, label: t('AiScopeRequests.Status.Pending') },
  { key: 'approved', value: requests.value.filter((r) => r.status === 'approved').length, label: t('AiScopeRequests.Status.Approved') },
  { key: 'granted', value: requests.value.filter((r) => r.status === 'granted').length, label: t('AiScopeRequests.Status.Granted') },
  { key: 'rejected', value: requests.value.filter((r) => r.status === 'rejected').length, label: t('AiScopeRequests.Status.Rejected') },
])

const keyOf = (r: ScopeRequest) => `${r.taskIde}|${r.host}`
const statusLabel = (r: ScopeRequest) => {
  if (r.status === 'approved' && r.auto) return t('AiScopeRequests.Status.AutoApproved')
  switch (r.status) {
    case 'pending': return t('AiScopeRequests.Status.Pending')
    case 'approved': return t('AiScopeRequests.Status.Approved')
    case 'granted': return t('AiScopeRequests.Status.Granted')
    case 'rejected': return t('AiScopeRequests.Status.Rejected')
    default: return r.status
  }
}

function setAuto(v: boolean) {
  if (autoSaving.value) return
  autoSaving.value = true
  message.value = ''
  send('SetAiScopeAutoApprove', { Enabled: v })
}

const send = (commandA: string, data: Record<string, unknown>) =>
  window.api?.TcpSend('MainGui', commandA, '', '', JSON.stringify({ CommandA: commandA, Data: data }))?.catch(() => {})

function load() {
  loading.value = true
  send('GetAiScopeRequests', { Limit: 200 })
}

function decide(r: ScopeRequest, approve: boolean) {
  busyKey.value = keyOf(r)
  message.value = ''
  send('DecideAiScopeRequest', { TaskIde: r.taskIde, Host: r.host, Approve: approve })
}

// 控制器回包是全局扇出：必须按 c2 过滤（否则别的面板回包会串到这里）
const offList = tcpBus.on('GetAiScopeRequests', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  if (c2 !== 'GetAiScopeRequests' || !data) return
  const body = tcpBus.parseData(data)
  const list = body?.Data?.Requests
  if (Array.isArray(list)) requests.value = list as ScopeRequest[]
  if (typeof body?.Data?.AutoApprove === 'boolean') autoApprove.value = body.Data.AutoApprove
  loading.value = false
}, false)
const offAuto = tcpBus.on('SetAiScopeAutoApprove', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  if (c2 !== 'SetAiScopeAutoApprove' || !data) return
  const d = tcpBus.parseData(data)?.Data
  autoSaving.value = false
  messageIsError.value = !(d?.Success && typeof d?.Enabled === 'boolean')
  if (!messageIsError.value) {
    autoApprove.value = d.Enabled
    message.value = d.Enabled ? t('AiScopeRequests.AutoApprove.Done.On') : t('AiScopeRequests.AutoApprove.Done.Off')
  } else {
    message.value = String(d?.Message || t('AiScopeRequests.Done.Failed'))
  }
}, false)
const offDecide = tcpBus.on('DecideAiScopeRequest', (_c1: string, c2: string, _c3: string, _c4: string, _src: string, data: any) => {
  if (c2 !== 'DecideAiScopeRequest' || !data) return
  const d = tcpBus.parseData(data)?.Data
  busyKey.value = ''
  messageIsError.value = !d?.Success
  message.value = d?.Success
    ? (d.Approve ? t('AiScopeRequests.Done.Approved', { host: d.Host }) : t('AiScopeRequests.Done.Rejected', { host: d.Host }))
    : String(d?.Message || t('AiScopeRequests.Done.Failed'))
  load()
}, false)
const offChanged = tcpBus.on('AiScopeRequestChanged', () => { load() }, false)

onMounted(load)
onBeforeUnmount(() => { offList?.(); offDecide?.(); offChanged?.(); offAuto?.() })
</script>

<style scoped>
.sr-tab { display: flex; flex-direction: column; height: 100%; background: #f4f6fa; color: #1e293b; }

/* 顶栏 */
.sr-toolbar {
  display: flex; align-items: center; gap: 14px; padding: 10px 16px;
  background: #fff; border-bottom: 1px solid #e5e9f0; flex-shrink: 0;
}
.sr-title { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 600; }
.sr-title-icon {
  display: inline-flex; align-items: center; justify-content: center;
  width: 24px; height: 24px; border-radius: 7px; background: #eef3ff; color: #4a80f0;
}
.sr-note { font-size: 12px; color: #8a94a6; }
.sr-toolbar .sr-btn { margin-left: auto; }

/* 自动批准开关条 */
.sr-auto {
  margin: 12px 16px 0; padding: 10px 14px; flex-shrink: 0;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
}
.sr-auto-main { display: flex; align-items: center; gap: 10px; cursor: pointer; user-select: none; }
.sr-switch {
  position: relative; width: 36px; height: 20px; border-radius: 10px; flex-shrink: 0;
  background: #cbd5e1; transition: background .15s ease;
}
.sr-switch.on { background: #16a34a; }
.sr-switch-knob {
  position: absolute; top: 2px; left: 2px; width: 16px; height: 16px; border-radius: 50%;
  background: #fff; box-shadow: 0 1px 2px rgba(15, 23, 42, .25); transition: transform .15s ease;
}
.sr-switch.on .sr-switch-knob { transform: translateX(16px); }
.sr-switch:focus-visible { outline: none; box-shadow: 0 0 0 3px rgba(74, 128, 240, .3); }
.sr-switch[aria-disabled='true'] { opacity: .6; cursor: wait; }
.sr-auto-title { font-size: 13px; font-weight: 600; color: #0f172a; }
.sr-auto-default { font-size: 11px; padding: 1px 6px; border-radius: 9px; background: #dcfce7; color: #166534; }
.sr-auto-desc { font-size: 12px; color: #64748b; margin-top: 4px; line-height: 1.5; }

/* 提示条 */
.sr-message {
  display: flex; align-items: center; gap: 8px; font-size: 12px; padding: 6px 16px;
  color: #15803d; background: #f0fdf4; border-bottom: 1px solid #e5e9f0;
}
.sr-msg-dot { width: 7px; height: 7px; border-radius: 50%; background: #22c55e; flex-shrink: 0; }
.sr-message.is-error { color: #b91c1c; background: #fef2f2; }
.sr-message.is-error .sr-msg-dot { background: #ef4444; }
.sr-msg-enter-active, .sr-msg-leave-active { transition: opacity .2s ease; }
.sr-msg-enter-from, .sr-msg-leave-to { opacity: 0; }

/* 状态统计卡片（点击筛选） */
.sr-stats {
  display: grid; grid-template-columns: repeat(4, 1fr); gap: 10px;
  padding: 12px 16px 0; flex-shrink: 0;
}
.sr-stat {
  display: block; text-align: left; padding: 10px 14px; cursor: pointer;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
  transition: border-color .15s ease, box-shadow .15s ease, transform .15s ease;
}
.sr-stat:hover { border-color: #c9d4e3; transform: translateY(-1px); }
.sr-stat.active { border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.sr-stat-value { font-size: 22px; font-weight: 700; line-height: 1.1; color: #0f172a; font-variant-numeric: tabular-nums; }
.sr-stat-label { font-size: 12px; color: #64748b; margin-top: 3px; }
.sr-stat.pending .sr-stat-value { color: #d97706; }
.sr-stat.approved .sr-stat-value { color: #16a34a; }
.sr-stat.granted .sr-stat-value { color: #0284c7; }
.sr-stat.rejected .sr-stat-value { color: #64748b; }

/* 列表 */
.sr-body { padding: 12px 16px 20px; overflow: auto; flex: 1; }
.sr-empty {
  display: flex; flex-direction: column; align-items: center; gap: 10px;
  color: #94a3b8; font-size: 13px; padding: 40px 0;
}
.sr-table {
  width: 100%; border-collapse: separate; border-spacing: 0; font-size: 12px;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px; overflow: hidden;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
}
.sr-table th {
  position: sticky; top: 0; z-index: 1;
  text-align: left; color: #64748b; font-weight: 600; font-size: 11px;
  letter-spacing: .02em; padding: 9px 12px; background: #f8fafc; border-bottom: 1px solid #e5e9f0;
  white-space: nowrap;
}
.sr-table td { padding: 9px 12px; border-bottom: 1px solid #f1f5f9; vertical-align: middle; }
.sr-table tbody tr:last-child td { border-bottom: none; }
.sr-table tbody tr { transition: background .12s ease; }
.sr-table tbody tr:hover { background: #f8fafc; }
.sr-table tbody tr.is-pending { background: #fffdf5; }
.sr-table tbody tr.is-pending:hover { background: #fffbeb; }
.sr-time { color: #8a94a6; white-space: nowrap; font-variant-numeric: tabular-nums; }
.sr-host {
  display: inline-block; padding: 2px 8px; border-radius: 6px; white-space: nowrap;
  font-family: ui-monospace, Consolas, "Courier New", monospace; font-weight: 600; color: #0f172a;
  background: #eef2f7; border: 1px solid #e2e8f0;
}
.sr-task {
  display: inline-block; max-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  padding: 2px 8px; border-radius: 6px; color: #4a80f0; background: #eef3ff;
  font-family: ui-monospace, Consolas, "Courier New", monospace; vertical-align: middle;
}
.sr-reason { color: #334155; max-width: 420px; word-break: break-all; line-height: 1.5; }
.sr-ops { white-space: nowrap; text-align: right; }
.sr-ops .sr-btn + .sr-btn { margin-left: 6px; }

/* 状态徽标 */
.sr-status {
  display: inline-flex; align-items: center; gap: 5px;
  font-size: 11px; padding: 2px 9px; border-radius: 10px; white-space: nowrap; font-weight: 500;
}
.sr-status-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.sr-status.st-pending  { background: #fef3c7; color: #b45309; }
.sr-status.st-approved { background: #dcfce7; color: #15803d; }
.sr-status.st-granted  { background: #e0f2fe; color: #0369a1; }
.sr-status.st-rejected { background: #f1f5f9; color: #64748b; }

/* 按钮（统一风格，不依赖父组件的 scoped 样式） */
.sr-btn {
  display: inline-flex; align-items: center; gap: 5px;
  font-size: 12px; line-height: 1; padding: 0 12px; height: 28px; border-radius: 7px;
  border: 1px solid #d6dde8; background: #fff; color: #334155; cursor: pointer;
  transition: background .15s ease, border-color .15s ease, color .15s ease, box-shadow .15s ease;
}
.sr-btn:hover:not(:disabled) { background: #f1f5f9; border-color: #b6c2d4; }
.sr-btn:active:not(:disabled) { transform: translateY(0.5px); }
.sr-btn:disabled { opacity: .5; cursor: not-allowed; }
.sr-btn:focus-visible { outline: none; border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.sr-btn-approve { background: #16a34a; border-color: #16a34a; color: #fff; }
.sr-btn-approve:hover:not(:disabled) { background: #15803d; border-color: #15803d; }
.sr-btn-reject { color: #dc2626; border-color: #f3d4d4; }
.sr-btn-reject:hover:not(:disabled) { background: #fef2f2; border-color: #fca5a5; color: #b91c1c; }

@media (max-width: 720px) {
  .sr-stats { grid-template-columns: 1fr 1fr; }
}
</style>
