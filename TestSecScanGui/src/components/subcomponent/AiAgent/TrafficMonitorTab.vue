<!--
  /src/components/subcomponent/AiAgent/TrafficMonitorTab.vue
  流量监控 tab（2027-01-02 新增，AI-ARTEX 融合第五轮 T 的 GUI 部分）。
  AiAgent 把本会话发出的**全部**请求（工具级 + 浏览器页面自己发起的 XHR / 子资源 / 重定向）记成流水，
  以 Type=traffic 的过程事件批量推上来；AiAgentPanel.handleProgress 收到后交给 aiTrafficBus，
  本页只读总线：统计卡片 → 判定 / 来源 / 会话筛选 + 搜索 → 列表 → 点行看详情。
  流水不落盘（控制器只转发），所以这里是实时数据：GUI 重启后为空，直到有新的流量。

  顶部「流量审计」开关 = 加固配置 hardening.trafficAudit（**默认关**，与「安全加固」tab 里是同一个开关）：
  关 = 只显示拦截 / 审批相关的条目（pending / approved / rejected / blocked / denied / asked）；
  开 = 放行的（passed / failed / allowed）也实时显示。保存走 saveAiConfigPatch，不会回滚其它 tab 的改动。
-->
<template>
  <div class="tm-tab">
    <div class="tm-toolbar">
      <span class="tm-title">
        <span class="tm-title-icon">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/></svg>
        </span>
        {{ $t('AiTraffic.Title') }}
      </span>
      <span class="tm-live" :class="{ on: live }"><span class="tm-live-dot"></span>{{ live ? $t('AiTraffic.Live') : $t('AiTraffic.Idle') }}</span>
      <select v-model="sessionFilter" class="tm-select" :title="$t('AiTraffic.Session.Select')">
        <option value="">{{ $t('AiTraffic.Session.All', { n: sessionList.length }) }}</option>
        <option v-for="s in sessionList" :key="s.sessionId" :value="s.sessionId">
          {{ s.taskIde ? s.taskIde + ' · ' : '' }}{{ s.sessionId.slice(0, 12) }} ({{ s.rows.length }})
        </option>
      </select>
      <input v-model="search" class="tm-search" type="search" :placeholder="$t('AiTraffic.Search')" />
      <div class="tm-toolbar-right">
        <label class="tm-audit" :class="{ on: auditOn }" :title="$t('AiTraffic.Audit.Desc')">
          <span class="tm-switch" :class="{ on: auditOn }" role="switch" :aria-checked="auditOn" :aria-disabled="auditSaving" tabindex="0"
                @click="setAudit(!auditOn)" @keydown.enter.prevent="setAudit(!auditOn)" @keydown.space.prevent="setAudit(!auditOn)">
            <span class="tm-switch-knob"></span>
          </span>
          <span class="tm-audit-text">
            <span class="tm-audit-title">{{ $t('AiTraffic.Audit.Title') }}<em class="tm-audit-default">{{ $t('AiTraffic.Audit.Default') }}</em></span>
          </span>
        </label>
        <button class="tm-btn" :disabled="!totalRows" @click="clearRows">{{ $t('AiTraffic.Actions.Clear') }}</button>
      </div>
    </div>

    <transition name="tm-msg">
      <div v-if="message" class="tm-message" :class="{ 'is-error': messageIsError }">{{ message }}</div>
    </transition>

    <div class="tm-stats">
      <button v-for="c in statCards" :key="c.key" class="tm-stat" :class="[c.key, { active: verdictFilter === c.key }]" @click="verdictFilter = verdictFilter === c.key ? '' : c.key">
        <div class="tm-stat-value">{{ c.value }}</div>
        <div class="tm-stat-label">{{ c.label }}</div>
      </button>
    </div>

    <div class="tm-filters">
      <div class="tm-chips">
        <button v-for="v in verdictChips" :key="v" class="tm-chip" :class="['v-' + v, { active: verdictFilter === v }]" @click="verdictFilter = verdictFilter === v ? '' : v">
          <span class="tm-chip-dot"></span>{{ verdictLabel(v) }}<span class="tm-chip-n">{{ counts[v] || 0 }}</span>
        </button>
      </div>
      <div class="tm-seg">
        <button class="tm-seg-btn" :class="{ active: sourceFilter === '' }" @click="sourceFilter = ''">{{ $t('AiTraffic.Source.All') }}</button>
        <button class="tm-seg-btn" :class="{ active: sourceFilter === 'tool' }" @click="sourceFilter = 'tool'">{{ $t('AiTraffic.Source.Tool') }}</button>
        <button class="tm-seg-btn" :class="{ active: sourceFilter === 'browser' }" @click="sourceFilter = 'browser'">{{ $t('AiTraffic.Source.Browser') }}</button>
      </div>
      <label class="tm-check"><input v-model="autoScroll" type="checkbox" />{{ $t('AiTraffic.Actions.AutoScroll') }}</label>
    </div>

    <div class="tm-body" ref="bodyRef" @scroll="onScroll">
      <div v-if="!visibleRows.length" class="tm-empty">
        <svg width="36" height="36" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/></svg>
        <div class="tm-empty-title">{{ emptyTitle }}</div>
        <div class="tm-empty-desc">{{ emptyDesc }}</div>
        <button v-if="!auditOn" class="tm-btn tm-btn-primary" :disabled="auditSaving" @click="setAudit(true)">{{ $t('AiTraffic.Audit.Enable') }}</button>
      </div>
      <table v-else class="tm-table">
        <thead>
          <tr>
            <th class="tm-col-time">{{ $t('AiTraffic.Col.Time') }}</th>
            <th class="tm-col-verdict">{{ $t('AiTraffic.Col.Verdict') }}</th>
            <th class="tm-col-method">{{ $t('AiTraffic.Col.Method') }}</th>
            <th>{{ $t('AiTraffic.Col.Url') }}</th>
            <th class="tm-col-status">{{ $t('AiTraffic.Col.Status') }}</th>
            <th class="tm-col-size">{{ $t('AiTraffic.Col.Size') }}</th>
            <th class="tm-col-source">{{ $t('AiTraffic.Col.Source') }}</th>
            <th class="tm-col-rule">{{ $t('AiTraffic.Col.Rule') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in visibleRows" :key="r.key" :class="['is-' + r.verdict, { selected: selected?.key === r.key }]" @click="selected = r">
            <td class="tm-time">{{ r.time }}</td>
            <td><span class="tm-badge" :class="'v-' + r.verdict"><span class="tm-badge-dot"></span>{{ verdictLabel(r.verdict) }}</span></td>
            <td><span class="tm-method" :class="'m-' + r.method.toUpperCase()">{{ r.method || '—' }}</span></td>
            <td class="tm-url" :title="r.url">{{ r.url }}</td>
            <td class="tm-status" :class="{ 'is-error-status': isErrorStatus(r.status) }">{{ r.status || '—' }}</td>
            <td class="tm-size">{{ r.bytes ? formatBytes(r.bytes) : '—' }}</td>
            <td class="tm-source"><span class="tm-src" :class="'s-' + r.source">{{ r.source === 'browser' ? $t('AiTraffic.Source.Browser') : (r.tool || $t('AiTraffic.Source.Tool')) }}</span></td>
            <td class="tm-rule" :title="r.rule">{{ r.rule || '—' }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <transition name="tm-drawer">
      <div v-if="selected" class="tm-drawer" @click.self="selected = null">
        <div class="tm-drawer-card">
          <div class="tm-drawer-head">
            <span class="tm-badge" :class="'v-' + selected.verdict"><span class="tm-badge-dot"></span>{{ verdictLabel(selected.verdict) }}</span>
            <button class="tm-btn tm-btn-icon" @click="selected = null" :title="$t('common.close')">
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
            </button>
          </div>
          <dl class="tm-dl">
            <dt>{{ $t('AiTraffic.Col.Url') }}</dt><dd class="tm-mono tm-wrap">{{ selected.url }}</dd>
            <dt>{{ $t('AiTraffic.Col.Method') }}</dt><dd class="tm-mono">{{ selected.method || '—' }}</dd>
            <dt>{{ $t('AiTraffic.Col.Status') }}</dt><dd class="tm-mono">{{ selected.status || '—' }}</dd>
            <dt>{{ $t('AiTraffic.Col.Size') }}</dt><dd class="tm-mono">{{ selected.bytes ? formatBytes(selected.bytes) : '—' }}</dd>
            <dt>{{ $t('AiTraffic.Col.Source') }}</dt><dd class="tm-mono">{{ selected.source }}<template v-if="selected.tool"> · {{ selected.tool }}</template></dd>
            <dt>{{ $t('AiTraffic.Col.Rule') }}</dt><dd class="tm-wrap">{{ selected.rule || '—' }}</dd>
            <dt>{{ $t('AiTraffic.Detail.Comment') }}</dt><dd class="tm-wrap">{{ selected.comment || '—' }}</dd>
            <dt>{{ $t('AiTraffic.Detail.Session') }}</dt><dd class="tm-mono tm-wrap">{{ selected.sessionId }}</dd>
            <dt>{{ $t('AiTraffic.Detail.Task') }}</dt><dd class="tm-mono tm-wrap">{{ selected.taskIde || '—' }}</dd>
            <dt>{{ $t('AiTraffic.Detail.Seq') }}</dt><dd class="tm-mono">#{{ selected.seq }}</dd>
          </dl>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getCachedAiConfig, saveAiConfigPatch } from './aiConfigBus'
import { clearTraffic, pushTraffic, trafficAuditOn, trafficLastAt, trafficSessionList, trafficSessions, trafficVerdictCounts, type TrafficRow, type TrafficVerdict } from './aiTrafficBus'

const { t } = useI18n()

const sessionFilter = ref('')
const verdictFilter = ref('')
const sourceFilter = ref('')
const search = ref('')
const autoScroll = ref(true)
const selected = ref<TrafficRow | null>(null)
const bodyRef = ref<HTMLElement | null>(null)
const message = ref('')
const messageIsError = ref(false)
const auditSaving = ref(false)
// 与 HardeningTab 同口径：配置里 '' / 缺省 = 默认值（关），'1' 开，'0' 关
const auditOn = computed({
  get: () => trafficAuditOn.value,
  set: (v: boolean) => { trafficAuditOn.value = v },
})

const VERDICTS: TrafficVerdict[] = ['passed', 'allowed', 'approved', 'rejected', 'blocked', 'denied', 'asked', 'failed', 'pending']

const sessionList = computed(() => trafficSessionList())
const allRows = computed<TrafficRow[]>(() => {
  const sid = sessionFilter.value
  const list = sid ? (trafficSessions.get(sid)?.rows || []) : sessionList.value.flatMap((s) => s.rows)
  // 新的在前
  return [...list].sort((a, b) => b.at - a.at || b.seq - a.seq)
})
const totalRows = computed(() => allRows.value.length)
const counts = computed(() => trafficVerdictCounts(allRows.value))

const visibleRows = computed(() => {
  const q = search.value.trim().toLowerCase()
  const v = verdictFilter.value
  const src = sourceFilter.value
  if (!q && !v && !src) return allRows.value
  return allRows.value.filter((r) => {
    if (v && r.verdict !== v) return false
    if (src && r.source !== src) return false
    if (q && !(r.url.toLowerCase().includes(q) || r.method.toLowerCase().includes(q) || r.tool.toLowerCase().includes(q) || r.rule.toLowerCase().includes(q) || r.status.includes(q))) return false
    return true
  })
})

const statCards = computed(() => [
  { key: '', value: totalRows.value, label: t('AiTraffic.Stat.Total') },
  { key: 'passed', value: (counts.value.passed || 0) + (counts.value.allowed || 0), label: t('AiTraffic.Stat.Passed') },
  { key: 'blocked', value: counts.value.blocked || 0, label: t('AiTraffic.Stat.Blocked') },
  { key: 'pending', value: (counts.value.pending || 0) + (counts.value.approved || 0) + (counts.value.rejected || 0), label: t('AiTraffic.Stat.Attention') },
  { key: 'denied', value: (counts.value.denied || 0) + (counts.value.asked || 0) + (counts.value.failed || 0), label: t('AiTraffic.Stat.Denied') },
])
const verdictChips = computed(() => VERDICTS)

const verdictLabel = (v: string) => {
  const k = `AiTraffic.Verdict.${v}`
  const s = t(k)
  return s === k ? v : s
}

const live = ref(false)
let liveTimer: any = null

const emptyTitle = computed(() => (!trafficLastAt.value && !auditOn.value) ? t('AiTraffic.Empty.AuditOffTitle') : t('AiTraffic.Empty.Title'))
const emptyDesc = computed(() => (!trafficLastAt.value && !auditOn.value) ? t('AiTraffic.Empty.AuditOffDesc') : t('AiTraffic.Empty.Desc'))

const formatBytes = (n: number) => (n < 1024 ? `${n} B` : n < 1024 * 1024 ? `${(n / 1024).toFixed(1)} KB` : `${(n / 1024 / 1024).toFixed(2)} MB`)
const isErrorStatus = (s: string) => /^\d+$/.test(s) ? Number(s) >= 400 : false

// 列表新的在前：贴顶 = 实时跟随。用户往下滚看历史时（离顶 > 40px）关掉跟随，不再把视图拽回顶部
const onScroll = () => {
  const el = bodyRef.value
  if (!el) return
  autoScroll.value = el.scrollTop < 40
}
watch(() => trafficLastAt.value, async () => {
  live.value = true
  if (liveTimer) clearTimeout(liveTimer)
  liveTimer = setTimeout(() => { live.value = false }, 2500)
  await nextTick()
  const el = bodyRef.value
  if (el && autoScroll.value) el.scrollTop = 0
})
watch([sessionFilter, verdictFilter, sourceFilter, search], () => { selected.value = null })

function setAudit(v: boolean) {
  if (auditSaving.value) return
  auditSaving.value = true
  message.value = ''
  saveAiConfigPatch({ 'agent.hardening.trafficAudit': v ? '1' : '0' }, (ok, msg) => {
    auditSaving.value = false
    messageIsError.value = !ok
    if (ok) {
      trafficAuditOn.value = v
      message.value = v ? t('AiTraffic.Audit.Done.On') : t('AiTraffic.Audit.Done.Off')
    } else {
      message.value = msg || t('AiTraffic.Audit.Done.Failed')
    }
    setTimeout(() => { if (!messageIsError.value) message.value = '' }, 4000)
  })
}

function clearRows() {
  clearTraffic(sessionFilter.value || undefined)
  selected.value = null
}

// 审计开关初值来自缓存的 AI 配置（与 HardeningTab 读同一字段）
function loadAuditFromCache() {
  const h: any = getCachedAiConfig()?.agent?.hardening || {}
  const s = String(h.trafficAudit ?? '').trim().toLowerCase()
  trafficAuditOn.value = s !== '' && !(s === '0' || s === 'false' || s === 'off')
}
loadAuditFromCache()

// 调试用：把一批流水并入总线（面板 handleProgress 调用；这里导出给测试 / 外部直接喂数）
defineExpose({ push: (sid: string, taskIde: string, entries: any[]) => pushTraffic(sid, taskIde, entries) })

onMounted(() => { loadAuditFromCache() })
onBeforeUnmount(() => { if (liveTimer) clearTimeout(liveTimer) })
</script>

<style scoped>
.tm-tab { display: flex; flex-direction: column; height: 100%; background: #f4f6fa; color: #1e293b; position: relative; }

/* 顶栏 */
.tm-toolbar {
  display: flex; align-items: center; gap: 10px; padding: 10px 16px;
  background: #fff; border-bottom: 1px solid #e5e9f0; flex-shrink: 0; flex-wrap: wrap;
}
.tm-title { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 600; }
.tm-title-icon {
  display: inline-flex; align-items: center; justify-content: center;
  width: 24px; height: 24px; border-radius: 7px; background: #eef3ff; color: #4a80f0;
}
.tm-live {
  display: inline-flex; align-items: center; gap: 6px; font-size: 11px; padding: 2px 8px; border-radius: 10px;
  background: #f1f5f9; color: #94a3b8; white-space: nowrap;
}
.tm-live.on { background: #ecfdf5; color: #047857; }
.tm-live-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.tm-live.on .tm-live-dot { animation: tm-pulse 1.2s ease-in-out infinite; }
@keyframes tm-pulse { 0%, 100% { opacity: 1; } 50% { opacity: .3; } }
.tm-select, .tm-search {
  height: 28px; font-size: 12px; padding: 0 8px; border: 1px solid #d6dde8; border-radius: 7px;
  background: #fff; color: #334155; outline: none; box-sizing: border-box;
}
.tm-select { max-width: 240px; }
.tm-search { width: 200px; }
.tm-select:focus, .tm-search:focus { border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.tm-toolbar-right { margin-left: auto; display: inline-flex; align-items: center; gap: 10px; }

/* 审计开关 */
.tm-audit { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; user-select: none; }
.tm-switch {
  position: relative; width: 36px; height: 20px; border-radius: 10px; flex-shrink: 0;
  background: #cbd5e1; transition: background .15s ease;
}
.tm-switch.on { background: #4a80f0; }
.tm-switch-knob {
  position: absolute; top: 2px; left: 2px; width: 16px; height: 16px; border-radius: 50%;
  background: #fff; box-shadow: 0 1px 2px rgba(15, 23, 42, .25); transition: transform .15s ease;
}
.tm-switch.on .tm-switch-knob { transform: translateX(16px); }
.tm-switch:focus-visible { outline: none; box-shadow: 0 0 0 3px rgba(74, 128, 240, .3); }
.tm-switch[aria-disabled='true'] { opacity: .6; cursor: wait; }
.tm-audit-text { display: inline-flex; align-items: center; gap: 6px; }
.tm-audit-title { font-size: 12px; font-weight: 600; color: #0f172a; white-space: nowrap; }
.tm-audit-default { font-style: normal; font-size: 11px; padding: 1px 6px; border-radius: 9px; background: #f1f5f9; color: #64748b; }

/* 提示条 */
.tm-message {
  font-size: 12px; padding: 6px 16px; color: #1d4ed8; background: #eff6ff; border-bottom: 1px solid #e5e9f0;
}
.tm-message.is-error { color: #b91c1c; background: #fef2f2; }
.tm-msg-enter-active, .tm-msg-leave-active { transition: opacity .2s ease; }
.tm-msg-enter-from, .tm-msg-leave-to { opacity: 0; }

/* 统计卡片 */
.tm-stats { display: grid; grid-template-columns: repeat(5, 1fr); gap: 10px; padding: 12px 16px 0; flex-shrink: 0; }
.tm-stat {
  display: block; text-align: left; padding: 10px 14px; cursor: pointer;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
  transition: border-color .15s ease, box-shadow .15s ease, transform .15s ease;
}
.tm-stat:hover { border-color: #c9d4e3; transform: translateY(-1px); }
.tm-stat.active { border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.tm-stat-value { font-size: 22px; font-weight: 700; line-height: 1.1; color: #0f172a; font-variant-numeric: tabular-nums; }
.tm-stat-label { font-size: 12px; color: #64748b; margin-top: 3px; }
.tm-stat.passed .tm-stat-value { color: #16a34a; }
.tm-stat.blocked .tm-stat-value { color: #dc2626; }
.tm-stat.pending .tm-stat-value { color: #d97706; }
.tm-stat.denied .tm-stat-value { color: #7c3aed; }

/* 筛选条 */
.tm-filters { display: flex; align-items: center; gap: 12px; padding: 10px 16px 0; flex-shrink: 0; flex-wrap: wrap; }
.tm-chips { display: inline-flex; gap: 6px; flex-wrap: wrap; }
.tm-chip {
  display: inline-flex; align-items: center; gap: 5px; font-size: 11px; height: 24px; padding: 0 9px; border-radius: 12px;
  border: 1px solid #e2e8f0; background: #fff; color: #475569; cursor: pointer; transition: all .12s ease;
}
.tm-chip:hover { border-color: #c9d4e3; }
.tm-chip.active { border-color: #4a80f0; color: #1d4ed8; background: #eef3ff; }
.tm-chip-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--tm-c, #94a3b8); }
.tm-chip.v-passed { --tm-c: #16a34a; } .tm-chip.v-allowed { --tm-c: #22c55e; } .tm-chip.v-approved { --tm-c: #0ea5e9; }
.tm-chip.v-pending { --tm-c: #f59e0b; } .tm-chip.v-rejected { --tm-c: #64748b; } .tm-chip.v-blocked { --tm-c: #dc2626; }
.tm-chip.v-denied { --tm-c: #7c3aed; } .tm-chip.v-asked { --tm-c: #a855f7; } .tm-chip.v-failed { --tm-c: #94a3b8; }
.tm-chip-n { font-variant-numeric: tabular-nums; color: #94a3b8; }
.tm-seg { display: inline-flex; border: 1px solid #d6dde8; border-radius: 7px; overflow: hidden; background: #fff; }
.tm-seg-btn { font-size: 12px; height: 26px; padding: 0 10px; border: none; background: transparent; color: #475569; cursor: pointer; }
.tm-seg-btn + .tm-seg-btn { border-left: 1px solid #e2e8f0; }
.tm-seg-btn.active { background: #eef3ff; color: #1d4ed8; font-weight: 600; }
.tm-check { font-size: 12px; color: #64748b; display: inline-flex; align-items: center; gap: 5px; margin-left: auto; cursor: pointer; }

/* 列表 */
.tm-body { padding: 12px 16px 20px; overflow: auto; flex: 1; }
.tm-empty {
  display: flex; flex-direction: column; align-items: center; gap: 8px;
  color: #94a3b8; font-size: 13px; padding: 48px 0; text-align: center;
}
.tm-empty-title { font-size: 14px; font-weight: 600; color: #475569; }
.tm-empty-desc { font-size: 12px; max-width: 420px; line-height: 1.6; }
.tm-empty .tm-btn { margin-top: 8px; }
.tm-table {
  width: 100%; border-collapse: separate; border-spacing: 0; font-size: 12px;
  background: #fff; border: 1px solid #e5e9f0; border-radius: 10px; overflow: hidden;
  box-shadow: 0 1px 2px rgba(15, 23, 42, .04);
}
.tm-table th {
  position: sticky; top: 0; z-index: 1;
  text-align: left; color: #64748b; font-weight: 600; font-size: 11px;
  letter-spacing: .02em; padding: 9px 10px; background: #f8fafc; border-bottom: 1px solid #e5e9f0;
  white-space: nowrap;
}
.tm-table td { padding: 8px 10px; border-bottom: 1px solid #f1f5f9; vertical-align: middle; }
.tm-table tbody tr { cursor: pointer; transition: background .12s ease; }
.tm-table tbody tr:hover { background: #f8fafc; }
.tm-table tbody tr.selected { background: #eef3ff; }
.tm-table tbody tr:last-child td { border-bottom: none; }
.tm-col-time { width: 70px; } .tm-col-verdict { width: 96px; } .tm-col-method { width: 64px; }
.tm-col-status { width: 60px; } .tm-col-size { width: 70px; } .tm-col-source { width: 120px; } .tm-col-rule { width: 220px; }
.tm-time { color: #8a94a6; white-space: nowrap; font-variant-numeric: tabular-nums; }
.tm-url {
  font-family: ui-monospace, Consolas, "Courier New", monospace; color: #0f172a;
  max-width: 0; width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.tm-table td.tm-url { max-width: 0; }
.tm-table { table-layout: fixed; }
.tm-status { font-variant-numeric: tabular-nums; color: #475569; white-space: nowrap; }
.tm-status.is-error-status { color: #dc2626; font-weight: 600; }
.tm-size { color: #64748b; font-variant-numeric: tabular-nums; white-space: nowrap; }
.tm-rule { color: #64748b; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tm-table tr.is-blocked .tm-url, .tm-table tr.is-denied .tm-url { text-decoration: line-through; text-decoration-color: #fca5a5; }

/* 判定徽标 */
.tm-badge {
  display: inline-flex; align-items: center; gap: 5px;
  font-size: 11px; padding: 2px 8px; border-radius: 10px; white-space: nowrap; font-weight: 500;
}
.tm-badge-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.tm-badge.v-passed  { background: #dcfce7; color: #15803d; }
.tm-badge.v-allowed { background: #f0fdf4; color: #16a34a; }
.tm-badge.v-approved{ background: #e0f2fe; color: #0369a1; }
.tm-badge.v-pending { background: #fef3c7; color: #b45309; }
.tm-badge.v-pending .tm-badge-dot { animation: tm-pulse 1.2s ease-in-out infinite; }
.tm-badge.v-rejected{ background: #f1f5f9; color: #64748b; }
.tm-badge.v-blocked { background: #fee2e2; color: #b91c1c; }
.tm-badge.v-denied  { background: #ede9fe; color: #6d28d9; }
.tm-badge.v-asked   { background: #faf5ff; color: #9333ea; }
.tm-badge.v-failed  { background: #f8fafc; color: #64748b; }

/* 方法 / 来源 */
.tm-method {
  display: inline-block; font-family: ui-monospace, Consolas, monospace; font-size: 11px; font-weight: 700;
  padding: 1px 6px; border-radius: 5px; background: #f1f5f9; color: #475569;
}
.tm-method.m-GET { background: #ecfdf5; color: #047857; }
.tm-method.m-POST { background: #fff7ed; color: #c2410c; }
.tm-method.m-PUT, .tm-method.m-PATCH { background: #fffbeb; color: #b45309; }
.tm-method.m-DELETE { background: #fef2f2; color: #b91c1c; }
.tm-src {
  display: inline-block; padding: 2px 8px; border-radius: 6px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 120px;
  font-family: ui-monospace, Consolas, "Courier New", monospace; font-size: 11px; color: #4a80f0; background: #eef3ff;
}
.tm-src.s-browser { color: #7c3aed; background: #f5f3ff; }

/* 按钮 */
.tm-btn {
  display: inline-flex; align-items: center; gap: 5px;
  font-size: 12px; line-height: 1; padding: 0 12px; height: 28px; border-radius: 7px;
  border: 1px solid #d6dde8; background: #fff; color: #334155; cursor: pointer;
  transition: background .15s ease, border-color .15s ease, color .15s ease, box-shadow .15s ease;
}
.tm-btn:hover:not(:disabled) { background: #f1f5f9; border-color: #b6c2d4; }
.tm-btn:disabled { opacity: .5; cursor: not-allowed; }
.tm-btn:focus-visible { outline: none; border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74, 128, 240, .16); }
.tm-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.tm-btn-primary:hover:not(:disabled) { background: #3b6fd9; border-color: #3b6fd9; }
.tm-btn-icon { width: 28px; padding: 0; justify-content: center; }

/* 详情抽屉 */
.tm-drawer {
  position: absolute; inset: 0; z-index: 5; background: rgba(15, 23, 42, .28);
  display: flex; justify-content: flex-end; backdrop-filter: blur(1px);
}
.tm-drawer-card {
  width: 420px; max-width: 90%; background: #fff; border-left: 1px solid #e5e9f0;
  box-shadow: -8px 0 24px rgba(15, 23, 42, .12); padding: 14px 16px; overflow: auto;
}
.tm-drawer-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; }
.tm-dl { display: grid; grid-template-columns: 84px 1fr; gap: 8px 12px; margin: 0; font-size: 12px; }
.tm-dl dt { color: #64748b; }
.tm-dl dd { margin: 0; color: #0f172a; }
.tm-mono { font-family: ui-monospace, Consolas, "Courier New", monospace; }
.tm-wrap { word-break: break-all; line-height: 1.5; }
.tm-drawer-enter-active, .tm-drawer-leave-active { transition: opacity .18s ease; }
.tm-drawer-enter-from, .tm-drawer-leave-to { opacity: 0; }

@media (max-width: 920px) {
  .tm-stats { grid-template-columns: repeat(3, 1fr); }
  .tm-search { width: 140px; }
}
</style>
