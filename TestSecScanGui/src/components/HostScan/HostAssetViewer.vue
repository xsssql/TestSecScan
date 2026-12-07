<!-- HostAssetViewer.vue - 主机扫描资产明细查看器（2026-10-24）
     从任务列表右键「查看主机资产」打开（App.vue 以 6000+ 序号多实例管理）；
     分页拉取 MainGui/GetHostScanResult（host_scan_result 表），本地关键字过滤，
     任务扫描中每 10 秒自动刷新当前页。 -->
<template>
  <div class="host-asset-viewer">
    <div class="viewer-toolbar">
      <div class="viewer-title">
        <span class="viewer-task-name">{{ task?.taskName || task?.TaskName || task?.TaskIde }}</span>
        <span class="viewer-count">{{ $t('HostAssets.TotalCount', { n: total }) }}</span>
      </div>
      <div class="viewer-actions">
        <input
            v-model="keyword"
            type="text"
            class="viewer-search"
            :placeholder="$t('HostAssets.SearchPlaceholder')"
        >
        <button class="viewer-btn" :disabled="loading" @click="reload">{{ $t('HostAssets.Refresh') }}</button>
        <div class="viewer-pager">
          <button class="viewer-btn" :disabled="page <= 1 || loading" @click="goPage(page - 1)">‹</button>
          <span class="pager-text">{{ page }} / {{ totalPages }}</span>
          <button class="viewer-btn" :disabled="page >= totalPages || loading" @click="goPage(page + 1)">›</button>
        </div>
      </div>
    </div>

    <div class="viewer-table-wrap">
      <table class="viewer-table">
        <thead>
        <tr>
          <th class="col-host">{{ $t('HostAssets.Col.Host') }}</th>
          <th class="col-ip">{{ $t('HostAssets.Col.IP') }}</th>
          <th class="col-port">{{ $t('HostAssets.Col.Port') }}</th>
          <th class="col-svc">{{ $t('HostAssets.Col.Service') }}</th>
          <th class="col-banner">{{ $t('HostAssets.Col.Banner') }}</th>
          <th class="col-extra">{{ $t('HostAssets.Col.Extra') }}</th>
          <th class="col-time">{{ $t('HostAssets.Col.UpdateTime') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-if="loading && rows.length === 0">
          <td colspan="7" class="empty-cell">{{ $t('HostAssets.Loading') }}</td>
        </tr>
        <tr v-else-if="filteredRows.length === 0">
          <td colspan="7" class="empty-cell">{{ $t('HostAssets.Empty') }}</td>
        </tr>
        <tr v-for="(row, i) in filteredRows" :key="row.Id || i" class="asset-row" :class="{ 'row-alive': row.Port === 0 }">
          <td class="col-host cell-ellipsis" :title="row.Host">{{ row.Host }}</td>
          <td class="col-ip cell-ellipsis" :title="row.IP">{{ row.IP || '-' }}</td>
          <td class="col-port">
            <span v-if="row.Port === 0" class="port-pill port-none">{{ $t('HostAssets.NoOpenPort') }}</span>
            <span v-else class="port-pill">{{ row.Port }}<span class="proto">/{{ row.Protocol || 'tcp' }}</span></span>
          </td>
          <td class="col-svc"><span class="svc-tag" :class="`svc-${row.Service || 'unknown'}`">{{ row.Service || 'unknown' }}</span></td>
          <td class="col-banner cell-ellipsis" :title="row.Banner">{{ shortBanner(row.Banner) }}</td>
          <td class="col-extra cell-ellipsis" :title="row.Extra">{{ shortExtra(row.Extra) }}</td>
          <td class="col-time">{{ row.UpdateTime || '-' }}</td>
        </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import tcpBus from '@/components/js/utils/tcpBus'
import type { HostScanResultRow, TcpMessage } from '@/components/type/WebTaskType'

const { t } = useI18n()

const props = defineProps<{
  task: Record<string, unknown>
}>()

const page = ref<number>(1)
const pageSize = 100
const total = ref<number>(0)
const rows = ref<HostScanResultRow[]>([])
const loading = ref<boolean>(false)
const keyword = ref<string>('')

const totalPages = computed<number>(() => Math.max(1, Math.ceil(total.value / pageSize)))

// 本地关键字过滤（当前页内）：主机/IP/服务/Banner/指纹
const filteredRows = computed<HostScanResultRow[]>(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter(r =>
      (r.Host || '').toLowerCase().includes(kw) ||
      (r.IP || '').toLowerCase().includes(kw) ||
      String(r.Port).includes(kw) ||
      (r.Service || '').toLowerCase().includes(kw) ||
      (r.Banner || '').toLowerCase().includes(kw) ||
      (r.Extra || '').toLowerCase().includes(kw))
})

function shortBanner(s: string): string {
  if (!s) return '-'
  return s.replace(/\s+/g, ' ').trim().slice(0, 80) || '-'
}

function shortExtra(s: string): string {
  if (!s) return '-'
  try {
    const obj = JSON.parse(s)
    if (Array.isArray(obj.fingerprint)) return obj.fingerprint.join(', ')
  } catch { /* 非 JSON 原样截断 */ }
  return s.slice(0, 60)
}

function requestPage(p: number): void {
  const taskIde = (props.task?.TaskIde as string) ?? ''
  if (!taskIde || loading.value) return
  loading.value = true
  window.api?.TcpSend('MainGui', 'GetHostScanResult', '', '', JSON.stringify({
    CommandA: 'GetHostScanResult',
    Data: { TaskIde: taskIde, CurrentPage: p, PageSize: pageSize },
  }))
  // 回执丢失兜底：8 秒后解除 loading（正常回包在 onTcpMessage 解除）
  if (loadTimer) clearTimeout(loadTimer)
  loadTimer = setTimeout(() => { loading.value = false }, 8000)
}

let loadTimer: ReturnType<typeof setTimeout> | null = null

// ⚠️ tcpBus 是 fan-out：回调固定 6 参，data 才是报文原文，须先 parseData 解码
// （曾只声明 1 个参数当消息对象，CommandA 永远是 undefined，结果列表回执匹配不上，
// 2026-10-26 修复）
function onTcpMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: unknown): void {
  const msg = tcpBus.parseData(data) as TcpMessage | null
  if (!msg || typeof msg !== 'object' || msg.CommandA !== 'HostScanResultList') return
  const payload = msg.Data as { TaskIde?: string; List?: HostScanResultRow[]; Total?: number } | undefined
  if (!payload || payload.TaskIde !== ((props.task?.TaskIde as string) ?? '')) return
  loading.value = false
  if (loadTimer) { clearTimeout(loadTimer); loadTimer = null }
  rows.value = Array.isArray(payload.List) ? payload.List : []
  total.value = Number(payload.Total) || rows.value.length
}

function reload(): void { requestPage(page.value) }
function goPage(p: number): void {
  if (p < 1 || p > totalPages.value) return
  page.value = p
  requestPage(p)
}

let unsubscribeTcp: (() => void) | null = null
let autoRefreshTimer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  unsubscribeTcp = tcpBus.on('*', onTcpMessage)
  requestPage(1)
  // 扫描中的任务自动刷新当前页（任务完成/停止后依旧低频无害，面板关闭即清理）
  autoRefreshTimer = setInterval(() => {
    if (!loading.value && !document.hidden) requestPage(page.value)
  }, 10000)
})

onUnmounted(() => {
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
  if (autoRefreshTimer) { clearInterval(autoRefreshTimer); autoRefreshTimer = null }
  if (loadTimer) { clearTimeout(loadTimer); loadTimer = null }
})
</script>

<style scoped>
.host-asset-viewer {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 10px 12px;
  box-sizing: border-box;
}
.viewer-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
  flex-wrap: wrap;
}
.viewer-title {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.viewer-task-name {
  font-size: 14px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 320px;
}
.viewer-count {
  font-size: 12px;
  opacity: 0.7;
}
.viewer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.viewer-search {
  width: 200px;
  padding: 4px 8px;
  border: 1px solid var(--border-color, #d0d7de);
  border-radius: 4px;
  font-size: 12px;
  background: transparent;
  color: inherit;
}
.viewer-btn {
  padding: 4px 10px;
  border: 1px solid var(--border-color, #d0d7de);
  border-radius: 4px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: 12px;
}
.viewer-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.viewer-pager {
  display: flex;
  align-items: center;
  gap: 6px;
}
.pager-text {
  font-size: 12px;
  opacity: 0.8;
  min-width: 56px;
  text-align: center;
}
.viewer-table-wrap {
  flex: 1;
  overflow: auto;
  border: 1px solid var(--border-color, #d0d7de);
  border-radius: 6px;
}
.viewer-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.viewer-table th {
  position: sticky;
  top: 0;
  background: var(--bg-header, rgba(125, 125, 125, 0.12));
  text-align: left;
  padding: 6px 8px;
  font-weight: 600;
  white-space: nowrap;
  z-index: 1;
}
.viewer-table td {
  padding: 5px 8px;
  border-top: 1px solid var(--border-color, rgba(125, 125, 125, 0.18));
  vertical-align: top;
}
.asset-row:hover {
  background: rgba(125, 125, 125, 0.08);
}
.col-host { width: 160px; }
.col-ip { width: 120px; }
.col-port { width: 90px; }
.col-svc { width: 100px; }
.col-banner { min-width: 200px; }
.col-extra { min-width: 140px; }
.col-time { width: 150px; white-space: nowrap; }
.cell-ellipsis {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 320px;
}
.empty-cell {
  text-align: center;
  padding: 32px 0;
  opacity: 0.6;
}
.port-pill {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 10px;
  background: rgba(13, 110, 253, 0.12);
  color: #0d6efd;
  font-weight: 600;
  white-space: nowrap;
}
.port-pill .proto {
  font-weight: 400;
  opacity: 0.75;
}
.port-none {
  background: rgba(108, 117, 125, 0.12);
  color: #6c757d;
}
.svc-tag {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 4px;
  background: rgba(25, 135, 84, 0.1);
  color: #198754;
  white-space: nowrap;
}
.svc-unknown {
  background: rgba(108, 117, 125, 0.1);
  color: #6c757d;
}
.svc-no-open-port {
  background: rgba(108, 117, 125, 0.1);
  color: #6c757d;
}
.row-alive td {
  opacity: 0.75;
}
</style>
