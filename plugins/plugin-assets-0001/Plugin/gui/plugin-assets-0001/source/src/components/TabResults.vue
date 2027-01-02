<!--
  TabResults.vue —— 采集结果页签（2026-09-27 二版）
    · 批次下拉（元信息含 来源[手动/定时] 与 代理 徽标）+ 删除批次；
    · **分页 + 虚拟滚动**：控制器 GetAssetBatchPage 每页 1000 条按需拉取（滚动就近预加载），
      表格只渲染可视区 ±5 行（spacer 行撑总高）——十万甚至百万条批次不整回、不整绘；
    · 跨页勾选（Set<Url>）、全选（本页已加载行）、清空；
    · 发送到新建Web任务（上限 5 万条，超出提示分批）/ 导出 CSV（所选行）。
-->
<template>
  <section class="acp-card acp-results">
    <div class="acp-card-head">
      <span class="acp-card-title">{{ t.resultTitle }}</span>
      <span class="acp-spacer"></span>
      <TipBubble :content="t.tipVirtual" />
      <select class="acp-input acp-batch" v-model="activeBatchId" @change="loadBatch">
        <option value="">{{ t.phSelectBatch }}</option>
        <option v-for="b in batches" :key="b.Id" :value="b.Id">
          {{ b.Time }} · [{{ b.Engines }}] {{ b.Query }} ({{ b.Total }})
        </option>
      </select>
      <button class="acp-btn" :disabled="!activeBatchId" @click="deleteBatch">{{ t.deleteBatch }}</button>
    </div>
    <div class="acp-card-body">
      <div class="acp-badges" v-if="meta">
        <span v-if="meta.Source === 'schedule'" class="acp-badge">{{ t.srcSchedule }}</span>
        <span v-else class="acp-badge acp-badge--alt">{{ t.srcManual }}</span>
        <span v-if="meta.ProxyUsed" class="acp-badge acp-badge--alt">{{ t.srcProxy }}</span>
      </div>

      <div class="acp-toolbar">
        <label class="acp-check">
          <input type="checkbox" :checked="allPageSelected" @change="toggleAllLoaded" />{{ t.selectAllPage }}
        </label>
        <button class="acp-btn acp-btn-ghost" :disabled="!selected.size" @click="selected.clear()">{{ t.clearSelect }}</button>
        <span class="acp-selected">{{ fmt(t.selectedN, String(selected.size)) }}</span>
        <span class="acp-spacer"></span>
        <span class="acp-pageinfo">{{ fmt(t.pageOf, String(pageNo), String(maxPage), String(total)) }}</span>
        <input class="acp-input acp-goto" type="number" min="1" :max="maxPage" v-model.number="gotoNo" :placeholder="t.gotoPh" @keyup.enter="gotoPage" />
        <button class="acp-btn" :disabled="pageNo >= maxPage" @click="gotoPage">▶</button>
      </div>

      <div class="acp-table-wrap" ref="viewport" @scroll="onScroll">
        <table class="acp-table">
          <thead>
            <tr>
              <th style="width:34px"></th>
              <th>{{ t.colUrl }}</th>
              <th style="width:64px">{{ t.colPort }}</th>
              <th style="width:70px">{{ t.colProtocol }}</th>
              <th>{{ t.colTitle }}</th>
              <th>{{ t.colDomain }}</th>
              <th style="width:100px">{{ t.colLocation }}</th>
              <th style="width:70px">{{ t.colEngine }}</th>
            </tr>
          </thead>
          <tbody v-if="total">
            <tr :style="{ height: (visStart * ROW_H) + 'px' }"><td colspan="8" class="acp-spacer-row"></td></tr>
            <tr v-for="idx in renderIndexes" :key="rowKey(rowAt(idx)) || ('x' + idx)"
                :class="{ 'acp-row-sel': rowAt(idx) && selected.has(rowAt(idx).Url) }" @click="toggleRow(rowAt(idx))">
              <td><input type="checkbox" :checked="rowAt(idx) && selected.has(rowAt(idx).Url)" @click.stop="toggleRow(rowAt(idx))" /></td>
              <td class="acp-mono acp-ellipsis" :title="rowAt(idx)?.Url">{{ rowAt(idx)?.Url }}</td>
              <td>{{ rowAt(idx)?.Port }}</td>
              <td>{{ rowAt(idx)?.Protocol }}</td>
              <td class="acp-ellipsis" :title="rowAt(idx)?.Title">{{ rowAt(idx)?.Title }}</td>
              <td class="acp-ellipsis" :title="rowAt(idx)?.Domain">{{ rowAt(idx)?.Domain }}</td>
              <td>{{ [rowAt(idx)?.Country, rowAt(idx)?.City].filter(Boolean).join(' / ') }}</td>
              <td>{{ rowAt(idx)?.Engine }}</td>
            </tr>
            <tr :style="{ height: Math.max(0, (total - visEnd) * ROW_H) + 'px' }"><td colspan="8" class="acp-spacer-row"></td></tr>
          </tbody>
        </table>
        <div v-if="!total" class="acp-empty">{{ loading ? t.loadingPage : t.noData }}</div>
      </div>

      <div class="acp-actions">
        <button class="acp-btn" :disabled="!selected.size" @click="exportCsv">{{ fmt(t.exportN, String(selected.size)) }}</button>
        <button class="acp-btn" :disabled="!activeBatchId || exporting" @click="exportAllCsv">
          {{ exporting ? fmt(t.exportProgress, { p: exportPct }) : fmt(t.exportAllN, String(total)) }}
        </button>
        <TipBubble :content="t.exportAllTip" />
        <button class="acp-btn acp-btn-primary" :disabled="!selected.size" @click="sendSelected">{{ fmt(t.sendToTaskN, String(selected.size)) }}</button>
        <TipBubble :content="t.tipSendToTask" />
      </div>
      <div v-if="msg" class="acp-msg-inline" :class="{ err: msgErr }">{{ msg }}</div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { sdk } from '../tss'
import { fmt, i18n } from '../i18n'
import TipBubble from './TipBubble.vue'

const t = i18n.value

interface AssetItem { Host: string; Ip: string; Port: number; Protocol: string; Title: string; Domain: string; Country: string; City: string; Url: string; Engine: string }
interface BatchMeta { Id: string; Time: string; Engines: string; Queries?: string[]; Query?: string; Source?: string; ProxyUsed?: boolean; Total: number }

const PAGE_SIZE = 1000
const ROW_H = 26
const SEND_MAX = 50000 // 发送到任务上限：超出提示分批（避免把宿主任务 URL 列表撑爆）

const batches = ref<BatchMeta[]>([])
const activeBatchId = ref('')
const meta = ref<BatchMeta | null>(null)
const pages = reactive(new Map<number, AssetItem[]>())
const loadingPages = reactive(new Set<number>())
const total = ref(0)
const maxPage = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)))

const viewport = ref<HTMLElement | null>(null)
const visStart = ref(0)
const visEnd = ref(0)
const loading = ref(false)

const pageNo = computed(() => Math.min(maxPage.value, Math.floor(visStart.value / PAGE_SIZE) + 1))
const gotoNo = ref(1)

const selected = reactive(new Set<string>())
const msg = ref('')
const msgErr = ref(false)

function showMsg(text: string, isErr = false): void {
  msg.value = text
  msgErr.value = isErr
  setTimeout(() => { msg.value = '' }, 6000)
}

// ── 批次列表 ──
async function loadBatchList(): Promise<void> {
  try {
    const res = await sdk().tcpRequest.request('GetAssetBatchList', {}, 15000)
    const body = (res as any)?.Data ?? res
    if (body?.success) batches.value = Array.isArray(body.batches) ? body.batches : []
  } catch { /* 静默，下轮再拉 */ }
}

async function deleteBatch(): Promise<void> {
  if (!activeBatchId.value) return
  try {
    await sdk().tcpRequest.request('DeleteAssetBatch', { Id: activeBatchId.value }, 15000)
    activeBatchId.value = ''
    msg.value = ''
    await loadBatchList()
    resetView()
    showMsg(t.okDeleted)
  } catch (e: any) {
    showMsg(t.errDelete + ': ' + (e?.message || e), true)
  }
}

// ── 分页拉取 + 虚拟滚动 ──
function resetView(): void {
  pages.clear()
  loadingPages.clear()
  total.value = 0
  meta.value = null
  selected.clear()
  visStart.value = 0
  visEnd.value = 0
  if (viewport.value) viewport.value.scrollTop = 0
}

async function loadBatch(): Promise<void> {
  resetView()
  if (!activeBatchId.value) return
  loading.value = true
  await ensurePage(1)
  loading.value = false
  recompute()
}

async function ensurePage(p: number): Promise<void> {
  if (p < 1 || p > maxPage.value || pages.has(p) || loadingPages.has(p)) return
  loadingPages.add(p)
  try {
    const res = await sdk().tcpRequest.request('GetAssetBatchPage', { Id: activeBatchId.value, Page: p, PageSize: PAGE_SIZE }, 60000)
    const body = (res as any)?.Data ?? res
    if (body?.success) {
      pages.set(p, Array.isArray(body.assets) ? body.assets : [])
      total.value = Number(body.total) || 0
      if (body.meta) meta.value = body.meta
    }
  } catch { /* 单页失败留白，滚动可重试 */ }
  finally { loadingPages.delete(p) }
}

function rowAt(idx: number): AssetItem | undefined {
  if (idx < 0 || idx >= total.value) return undefined
  const p = Math.floor(idx / PAGE_SIZE) + 1
  const arr = pages.get(p)
  return arr ? arr[idx - (p - 1) * PAGE_SIZE] : undefined
}

function rowKey(a?: AssetItem): string {
  return a ? (a.Url || a.Host + ':' + a.Port) : ''
}

const renderIndexes = computed<number[]>(() => {
  const out: number[] = []
  for (let i = visStart.value; i < visEnd.value; i++) out.push(i)
  return out
})

function recompute(): void {
  const el = viewport.value
  if (!el) return
  const st = el.scrollTop
  const h = el.clientHeight || 480
  visStart.value = Math.max(0, Math.floor(st / ROW_H) - 5)
  visEnd.value = Math.min(total.value, Math.ceil((st + h) / ROW_H) + 5)
  // 就近预加载：可视区之后 2 页
  const need = Math.min(maxPage.value, Math.ceil(visEnd.value / PAGE_SIZE) + 2)
  for (let p = 1; p <= need; p++) void ensurePage(p)
}

function onScroll(): void { recompute() }

function gotoPage(): void {
  const p = Math.min(maxPage.value, Math.max(1, Number(gotoNo.value) || 1))
  const el = viewport.value
  if (el) {
    el.scrollTop = (p - 1) * PAGE_SIZE * ROW_H
    recompute()
  }
}

// ── 选择 / 发送 / 导出 ──
const loadedRows = computed<AssetItem[]>(() => {
  const out: AssetItem[] = []
  for (let p = 1; p <= maxPage.value; p++) {
    const arr = pages.get(p)
    if (arr) out.push(...arr)
  }
  return out
})

const allPageSelected = computed(() => loadedRows.value.length > 0 && loadedRows.value.every((a) => selected.has(rowKey(a))))

function toggleRow(a?: AssetItem): void {
  if (!a) return
  const k = rowKey(a)
  if (selected.has(k)) selected.delete(k)
  else selected.add(k)
}

function toggleAllLoaded(): void {
  if (allPageSelected.value) selected.clear()
  else loadedRows.value.forEach((a) => selected.add(rowKey(a)))
}

const selectedUrls = computed(() => loadedRows.value.filter((a) => selected.has(rowKey(a))).map((a) => a.Url))

async function sendSelected(): Promise<void> {
  const urls = selectedUrls.value
  if (!urls.length) return
  if (urls.length > SEND_MAX) { showMsg(fmt(t.tipAutoSendLimit, String(SEND_MAX)), true); return }
  try {
    await sdk().webTask.sendUrls(urls)
    showMsg(fmt(t.okSent, String(urls.length)))
  } catch (e: any) {
    showMsg(t.errSent + ': ' + (e?.message || e), true)
  }
}

// ── 全量导出（控制器流式，2026-09-27 补齐 3.365 遗留限制）────────────────
// ExportAssetBatchCsv：控制器流式生成整批 CSV 落盘（内存 O(1)）；
// ExportAssetBatchCsvChunk：按字节分块回传（base64，1MB/块），前端只拼 Blob。
const CHUNK = 1 << 20
const exporting = ref(false)
const exportPct = ref('0')

async function exportAllCsv(): Promise<void> {
  if (!activeBatchId.value || exporting.value) return
  exporting.value = true
  exportPct.value = '0'
  try {
    const gen = await sdk().tcpRequest.request('ExportAssetBatchCsv', { Id: activeBatchId.value }, 60000)
    const genBody = (gen as any)?.Data ?? gen
    if (!genBody?.success) { showMsg(fmt(t.exportFail, { msg: String(genBody?.error || 'unknown') }), true); return }
    const file = String(genBody.file)
    const size = Number(genBody.size) || 0
    const parts: BlobPart[] = []
    let offset = 0
    while (true) {
      const r = await sdk().tcpRequest.request('ExportAssetBatchCsvChunk', { File: file, Offset: offset, Length: CHUNK }, 60000)
      const body = (r as any)?.Data ?? r
      if (!body?.success) { throw new Error(String(body?.error || 'chunk failed')) }
      if (body.data) {
        const bin = atob(String(body.data))
        const bytes = new Uint8Array(bin.length)
        for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
        parts.push(bytes)
      }
      offset = Number(body.next ?? offset)
      if (size > 0) exportPct.value = String(Math.min(100, Math.round((offset / size) * 100)))
      if (body.done) break
    }
    const blob = new Blob(parts, { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = file
    a.click()
    URL.revokeObjectURL(a.href)
    showMsg(fmt(t.exportDone, { n: String(genBody.rows ?? '') }))
  } catch (e: any) {
    showMsg(fmt(t.exportFail, { msg: String(e?.message || e) }), true)
  } finally {
    exporting.value = false
  }
}

async function exportCsv(): Promise<void> {
  const rows: string[][] = [['Url', 'Host', 'Ip', 'Port', 'Protocol', 'Title', 'Domain', 'Country', 'City', 'Engine']]
  for (const a of loadedRows.value) {
    if (!selected.has(rowKey(a))) continue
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

// 批次被采集页刷新后主动重载列表
watch(() => activeBatchId.value, () => { void ensurePage(1) })

defineExpose({ reloadBatchList: loadBatchList, openBatch: async (id: string) => { activeBatchId.value = id; await loadBatch() } })

onMounted(async () => {
  await loadBatchList()
  recompute()
})
</script>
