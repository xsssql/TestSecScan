<!--
  PocStorePanel.vue —— 「POC商店」面板（漏洞管理 → POC商店 tab）

  功能：
  1. 从 TestSecVulnService POC 市场拉取已上架 POC 列表（公开接口，免登录）；
  2. 支持 关键词搜索 / 类型(yaml/go/wasm) / 语言(cn/en) 筛选与分页；
  3. 右键菜单：全选/取消全选、下载选中、下载单个、刷新列表；
  4. 下载：勾选含 VIP 专属 POC 时先弹确认（自动取消勾选 VIP 项），
     然后经控制器授权下载并直接解压到控制器本地 poc/<语言>/ 目录（服务端强校验 VIP）。

  数据链路：GUI --TCP--> 控制器 --HTTP--> TestSecVulnService
-->
<template>
  <section class="poc-store-panel">
    <!-- 工具栏：刷新 / 搜索 / 类型筛选 / 语言筛选 / 全选 / 下载 -->
    <div class="poc-store-toolbar">
      <button class="poc-store-btn" :disabled="loading" @click="load(true)">{{ $t('common.refresh') }}</button>
      <input
          v-model="keyword"
          class="poc-store-search"
          :placeholder="$t('PocStore.Ph.Search')"
          @keyup.enter="load(true)"
      />
      <select v-model="typeFilter" class="poc-store-select" @change="load(true)">
        <option value="">{{ $t('PocStore.Filter.AllTypes') }}</option>
        <option value="yaml">YAML</option>
        <option value="go">GO</option>
        <option value="wasm">WASM</option>
      </select>
      <select v-model="langFilter" class="poc-store-select" @change="load(true)">
        <option value="">{{ $t('PocStore.Filter.AllLanguages') }}</option>
        <option value="cn">{{ $t('common.langChinese') }}</option>
        <option value="en">{{ $t('common.langEnglish') }}</option>
      </select>
      <span class="poc-store-spacer"></span>
      <button class="poc-store-btn" @click="toggleSelectAll">{{ allSelected ? $t('PocStore.Action.DeselectAll') : $t('common.selectAll') }}</button>
      <button class="poc-store-btn" :disabled="downloadingAll" @click="downloadAll">
        {{ downloadingAll ? $t('PocStore.Alert.Downloading') : $t('PocStore.Ctx.DownloadAll') }}
      </button>
      <button class="poc-store-btn poc-store-btn-primary" :disabled="!selectedUuids.length" @click="downloadSelected">
        下载选中（{{ selectedUuids.length }}）
      </button>
    </div>

    <!-- 仅显示未下载 筛选提示条（开启时展示，可一键清除） -->
    <div v-if="onlyUndownloaded" class="poc-store-filter-bar">
      <span>{{ $t('PocStore.Ctx.OnlyUndownloadedOn') }}</span>
      <button class="poc-store-filter-clear" @click="toggleOnlyUndownloaded">{{ $t('PocStore.Filter.Clear') }}</button>
    </div>

    <!-- 市场列表表格 -->
    <div class="poc-store-table-wrap">
      <table class="poc-store-table">
        <thead>
          <tr>
            <th class="poc-store-col-check"><input type="checkbox" :checked="allSelected" @change="toggleSelectAll" /></th>
            <th>{{ $t('common.name') }}</th>
            <th>{{ $t('common.type') }}</th>
            <th>{{ $t('PocStore.Column.Downloaded') }}</th>
            <th>{{ $t('common.language') }}</th>
            <th>{{ $t('common.sourceLanguage') }}</th>
            <th>{{ $t('common.level') }}</th>
            <th>CVE</th>
            <th>{{ $t('common.author') }}</th>
            <th>VIP</th>
            <th>{{ $t('common.hash') }}</th>
            <th>{{ $t('PocStore.Field.PublishTime') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
              v-for="item in storeItems"
              :key="item.uuid"
              class="poc-store-row"
              @contextmenu.prevent="showMenu($event, item)"
          >
            <td><input type="checkbox" v-model="selectedUuids" :value="item.uuid" /></td>
            <td class="poc-store-name" :title="item.name || ''">{{ item.name || '-' }}</td>
            <td>
              <span class="vuln-poc-type-capsule" :class="'vuln-poc-type-' + (item.pocType || 'unknown')">
                {{ typeText(item.pocType) }}
              </span>
            </td>
            <td>
              <span
                  class="poc-store-dl"
                  :class="'poc-store-dl-' + dlState(item).cls"
                  :title="dlState(item).tip"
              >{{ dlState(item).label }}</span>
            </td>
            <td>{{ languagesLabel(item.languages, item.language) }}</td>
            <td><span v-if="item.sourceLanguage" class="poc-store-lang-tag">{{ langTag(item.sourceLanguage) }}</span><span v-else>-</span></td>
            <td>{{ item.level || '-' }}</td>
            <td class="poc-store-cve" :title="item.cveId || ''">{{ item.cveId || '-' }}</td>
            <td>{{ item.author || '-' }}</td>
            <td>
              <span v-if="item.vip === 1" class="poc-store-vip">VIP</span>
              <span v-else>-</span>
            </td>
            <td class="poc-store-hash" :title="item.pocHash || ''">{{ (item.pocHash || '').slice(0, 8) || '-' }}</td>
            <td>{{ formatTime(item.publishedAt) }}</td>
          </tr>
          <tr v-if="!storeItems.length">
            <td colspan="11" class="poc-store-empty">{{ loading ? $t('common.loadingDots') : $t('PocStore.Empty.NoData') }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 分页 -->
    <div class="poc-store-footer">
      <span class="poc-store-total">共 {{ total }} {{ $t('AiChat.Label.Count') }}</span>
      <label class="poc-store-pagesize">
        {{ $t('PocStore.Pager.PerPage') }}
        <select v-model.number="pageSize" class="poc-store-select" @change="onPageSizeChange">
          <option v-for="s in PAGE_SIZES" :key="s" :value="s">{{ $t('PocStore.Pager.PerPageN', { n: s }) }}</option>
        </select>
      </label>
      <button class="poc-store-btn" :disabled="page <= 1" @click="goPage(page - 1)">{{ $t('common.prevPage') }}</button>
      <span class="poc-store-page">{{ page }} / {{ totalPages }}</span>
      <button class="poc-store-btn" :disabled="page >= totalPages" @click="goPage(page + 1)">{{ $t('common.nextPage') }}</button>
    </div>

    <!-- 右键菜单：一键下载全部 / 下载单个 / 仅显示未下载 / 全选 / 刷新 -->
    <div v-if="menu.show" v-ctx-fit class="poc-store-menu" :style="{ top: menu.y + 'px', left: menu.x + 'px' }">
      <div class="poc-store-menu-item" @click="menuDownloadAll">{{ $t('PocStore.Ctx.DownloadAll') }}</div>
      <div class="poc-store-menu-item" @click="menuDownloadOne">{{ $t('common.download') }}</div>
      <div class="poc-store-menu-divider"></div>
      <div
          class="poc-store-menu-item"
          :class="{ 'poc-store-menu-item-active': onlyUndownloaded }"
          @click="toggleOnlyUndownloaded"
      >{{ onlyUndownloaded ? $t('PocStore.Ctx.OnlyUndownloadedOn') : $t('PocStore.Ctx.OnlyUndownloaded') }}</div>
      <div class="poc-store-menu-divider"></div>
      <div class="poc-store-menu-item" @click="menuToggleSelectAll">
        {{ allSelected ? $t('PocStore.Action.DeselectAll') : $t('common.selectAll') }}
      </div>
      <div class="poc-store-menu-divider"></div>
      <div class="poc-store-menu-item" @click="refreshFromMenu">{{ $t('common.refreshList') }}</div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'          // TCP 事件总线（订阅控制器回包）
import { eventBus } from '@/components/js/utils/eventBus'  // 本地事件总线（唤起用户中心登录）
import { $alert } from '@/components/js/utils/alert'        // 全局提示/确认弹窗
import { platformError } from '@/components/js/utils/platformError' // 平台请求失败：内网部署只弹一次
import { safeParseMessage } from '@/components/js/tools'    // TCP JSON 安全解析

// 下载成功事件：通知父组件（VulnList）刷新本地漏洞列表 + 市场对比

const { t } = useI18n()
const emit = defineEmits<{ (e: 'downloaded'): void }>()

// 每页条数档位（与控制器 pocStoreMaxPageSize=500 对齐：20/50/100/500）
const PAGE_SIZES = [20, 50, 100, 500]

// ===== 列表状态 =====
const storeItems = ref<any[]>([])     // 当前页市场 POC 列表
const total = ref(0)                  // 总条数
const page = ref(1)                   // 当前页码
const pageSize = ref(20)              // 每页数量
const keyword = ref('')               // 关键词
const typeFilter = ref('')            // 类型筛选（yaml/go/wasm/空）
const langFilter = ref('')            // 语言筛选（cn/en/空）
const selectedUuids = ref<string[]>([]) // 勾选的 uuid 集合
const loading = ref(false)            // 加载中标记（防重复点击）
const onlyUndownloaded = ref(false)   // 仅显示未下载（由控制器全量过滤后分页，总数/页码正确）
const downloadingAll = ref(false)     // 「一键下载全部」进行中
const pendingDownloadAll = ref(false) // 已点「一键下载全部」，等未下载总数回包后再弹确认

// 本地已下载 POC 索引（vulnIde → { hash, type }）：
// vulnIde 命中 ⇒ 「已下载」；命中且本地 hash ≠ 云端 pocHash ⇒ 「有更新」
const localIndex = ref<Record<string, { hash: string; type: string }>>({})

// 「一键下载全部」批量续跑的回包接收器（串行等待控制器逐批回包）
let allDownloadResolver: ((v: any) => void) | null = null

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
// 当前页是否全选（表格表头复选框状态）
const allSelected = computed(() => storeItems.value.length > 0 && selectedUuids.value.length === storeItems.value.length)

// ===== 右键菜单状态 =====
const menu = ref<{ show: boolean; x: number; y: number; item: any }>({ show: false, x: 0, y: 0, item: null })

let unsubscribeTcp: (() => void) | null = null

// ===== 列表加载：请求控制器代理公开列表接口 =====
function load(resetPage = false): void {
  if (resetPage) page.value = 1
  loading.value = true
  const result = {
    CommandA: 'GetPocMarketList',
    Data: {
      page: page.value,
      pageSize: pageSize.value,
      keyword: keyword.value.trim(),
      type: typeFilter.value,
      language: langFilter.value,
      onlyUndownloaded: onlyUndownloaded.value,
    },
  }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ===== 拉取本地已下载 POC 索引（判定「是否下载」+ Hash 差异提示）=====
function loadLocalIndex(): void {
  window.api?.TcpSend('MainGui', 'GetLocalPocIndex', '', '', JSON.stringify({ CommandA: 'GetLocalPocIndex', Data: {} }))
}

// ===== 翻页 =====
function goPage(p: number): void {
  if (p < 1 || (totalPages.value > 0 && p > totalPages.value)) return
  page.value = p
  load(false)
}

// ===== 每页条数变更：必须回到第 1 页再拉取（否则可能停在越界的空页）=====
function onPageSizeChange(): void {
  page.value = 1
  load(false)
}

// ===== 全选 / 取消全选（当前页） =====
function toggleSelectAll(): void {
  if (allSelected.value) {
    selectedUuids.value = []
  } else {
    selectedUuids.value = storeItems.value.map((i: any) => i.uuid)
  }
}

// ===== 下载选中 =====
// VIP 专属 POC 需要 VIP 权限才能下载（服务端强校验）：先弹确认，确认后自动取消勾选 VIP 项只下载非 VIP。
async function downloadSelected(): Promise<void> {
  const uuids = [...selectedUuids.value]
  if (!uuids.length) {
    $alert.warning(t('PocStore.Action.DownloadPoc'), t('PocStore.Alert.SelectPocToDownload'))
    return
  }
  // 找出勾选中的 VIP 项
  const vipUuids = storeItems.value.filter((i: any) => uuids.includes(i.uuid) && i.vip === 1).map((i: any) => i.uuid)
  let finalUuids = uuids
  if (vipUuids.length) {
    const ok = await $alert.confirm(
        t('PocStore.Action.DownloadPoc'),
        `勾选中有 ${vipUuids.length} 个 VIP 专属 POC，需要 VIP 权限才能下载。是否自动取消勾选 VIP 的 POC？`,
        { confirmText: t('PocStore.Action.DeselectAndDownload'), cancelText: t('PocStore.Action.CancelAll') },
    )
    if (!ok) return
    finalUuids = uuids.filter((u: string) => !vipUuids.includes(u))
    // 同步清掉界面勾选中的 VIP 项
    selectedUuids.value = selectedUuids.value.filter((u: string) => !vipUuids.includes(u))
    if (!finalUuids.length) return
  }
  // language 留空：由控制器按当前语言（GConf.Language）决定解压到 poc/<语言>/
  const result = { CommandA: 'DownloadPocMarket', Data: { uuids: finalUuids, language: '' } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  $alert.info(t('PocStore.Action.DownloadPoc'), `已提交 ${finalUuids.length} 个 POC 下载，控制器将解压到 poc 目录`)
}

// ===== 是否下载 胶囊（判定 + Hash 差异提示）=====
// 三态展示数据（抽成类型别名：内联对象返回类型会让"从源码按括号配平取函数体"的护栏提前闭合）
type PocDlState = { cls: string; label: string; tip: string }

// vulnIde 命中本地索引 ⇒ 已下载；命中但本地 hash ≠ 云端 pocHash ⇒ 有更新（悬停说明）。
function dlState(item: any): PocDlState {
  const ide = String(item?.vulnIde || '')
  const local = ide ? localIndex.value[ide] : undefined
  if (!ide || !local) {
    return { cls: 'off', label: t('PocStore.Status.NotDownloaded'), tip: t('PocStore.Status.NotDownloadedTip') }
  }
  const cloudHash = String(item?.pocHash || '')
  if (cloudHash && local.hash && local.hash !== cloudHash) {
    return { cls: 'up', label: t('PocStore.Status.HasUpdate'), tip: t('PocStore.Status.HasUpdateTip') }
  }
  return { cls: 'on', label: t('PocStore.Status.Downloaded'), tip: t('PocStore.Status.DownloadedTip') }
}

// ===== 一键下载全部（当前筛选条件下、尚未下载的全部 POC，跨页）=====
// 先轻量查询未下载总数（pageSize=1 只要 total）→ 弹确认 → 控制器逐批下载（带 remaining 续跑）。
function downloadAll(): void {
  if (downloadingAll.value) return
  pendingDownloadAll.value = true
  const result = {
    CommandA: 'GetPocMarketList',
    Data: {
      page: 1,
      pageSize: 1,
      keyword: keyword.value.trim(),
      type: typeFilter.value,
      language: langFilter.value,
      onlyUndownloaded: true,
    },
  }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

async function runDownloadAll(): Promise<void> {
  downloadingAll.value = true
  let okTotal = 0, failTotal = 0, vipTotal = 0
  try {
    for (let guard = 0; guard < 200; guard++) {
      const res = await requestDownloadAllBatch()
      if (!res) break                                   // 超时/回包丢失
      if (res.needLogin) {
        $alert.warning(t('PocStore.Action.DownloadPoc'), t('PocStore.Alert.LoginOpening'))
        eventBus.emit('open-user-center')
        break
      }
      if (res.success === false) {
        $alert.error(t('PocStore.Action.DownloadPoc'), res.error || t('common.downloadFailed'), 6000)
        break
      }
      okTotal += Number(res.successCount) || 0
      failTotal += Number(res.failed) || 0
      vipTotal += Number(res.vipBlocked) || 0
      const applied = Number(res.applied) || 0
      const remaining = Number(res.remaining) || 0
      // ★ applied===0 必须停：否则 remaining 不下降会导致死循环
      if (remaining <= 0 || applied === 0) break
    }
  } finally {
    downloadingAll.value = false
  }
  if (okTotal > 0) {
    const extra = (vipTotal ? t('PocStore.Alert.DownloadAllSkipVip', { n: vipTotal }) : '') + (failTotal ? `，失败 ${failTotal} 个` : '')
    $alert.success(t('PocStore.Action.DownloadPoc'), t('PocStore.Alert.DownloadAllDone', { ok: okTotal }) + extra, 6000)
    emit('downloaded')
  } else if (vipTotal > 0) {
    $alert.warning(t('PocStore.Action.DownloadPoc'), t('PocStore.Alert.DownloadAllSkipVip', { n: vipTotal }), 6000)
  } else if (failTotal > 0) {
    $alert.error(t('PocStore.Action.DownloadPoc'), t('common.downloadFailed'), 6000)
  }
  // 刷新列表 + 本地索引，让胶囊立即反映新下载状态
  loadLocalIndex()
  load(false)
}

// 向控制器请求一批「一键下载全部」（单批上限由控制器决定），返回回包 Data
function requestDownloadAllBatch(): Promise<any> {
  return new Promise((resolve) => {
    allDownloadResolver = resolve
    const result = {
      CommandA: 'DownloadPocMarketAll',
      Data: {
        keyword: keyword.value.trim(),
        type: typeFilter.value,
        language: langFilter.value,
      },
    }
    window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    // 超时兜底（避免回包丢失时 Promise 永不 settle）
    setTimeout(() => {
      if (allDownloadResolver === resolve) { allDownloadResolver = null; resolve(null) }
    }, 300000)
  })
}

// 右键：仅显示未下载（开关）—— 由控制器全量过滤后再分页，总数/页码正确
function toggleOnlyUndownloaded(): void {
  hideMenu()
  onlyUndownloaded.value = !onlyUndownloaded.value
  page.value = 1
  load(false)
}

function menuDownloadAll(): void {
  hideMenu()
  downloadAll()
}

// ===== 右键菜单 =====
function showMenu(e: MouseEvent, item: any): void {
  menu.value = { show: true, x: e.clientX, y: e.clientY, item }
}

function hideMenu(): void {
  menu.value.show = false
}

function menuToggleSelectAll(): void {
  hideMenu()
  toggleSelectAll()
}

// 右键「下载」：选中当前行后走统一下载流程（含 VIP 确认）
function menuDownloadOne(): void {
  const item = menu.value.item
  hideMenu()
  if (!item) return
  selectedUuids.value = [item.uuid]
  void downloadSelected()
}

function refreshFromMenu(): void {
  hideMenu()
  load(true)
}

// ===== 展示辅助 =====
function typeText(t?: string): string {
  return ({ yaml: 'YAML', go: 'GO', wasm: 'WASM' } as any)[t || ''] || (t ? String(t).toUpperCase() : '未知')
}

// 源码编程语言标签映射（go/rust/c/cpp → Go/Rust/C/C++）
function langTag(l?: string): string {
  if (!l) return '-'
  const m: Record<string, string> = { go: 'Go', tinygo: 'TinyGo', rust: 'Rust', c: 'C', cpp: 'C++', 'c++': 'C++' }
  return m[String(l).toLowerCase()] || String(l)
}

function languagesLabel(raw?: string, fallback?: string): string {
  if (!raw) return (fallback || '-').toUpperCase()
  try {
    const langs = Object.keys(JSON.parse(raw))
    return langs.length ? langs.join(' / ').toUpperCase() : (fallback || '-').toUpperCase()
  } catch {
    return (fallback || '-').toUpperCase()
  }
}

function formatTime(s?: string): string {
  if (!s) return '-'
  const d = new Date(s)
  return isNaN(d.getTime()) ? '-' : d.toLocaleString()
}

// ===== TCP 回包订阅（与 VulnList 共用 'vuln_list' 通道） =====
function subscribeTcp(): void {
  unsubscribeTcp = tcpBus.on('vuln_list', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder: TextDecoder = new TextDecoder('utf-8')
      let strData: string
      if (typeof data === 'string') {
        strData = data
      } else if (data instanceof Uint8Array || Array.isArray(data)) {
        strData = decoder.decode(new Uint8Array(data))
      } else {
        return
      }
      const msg = safeParseMessage(strData)
      if (!msg) return

      switch (msg.CommandA) {
        case 'GetPocMarketListResult': {
          const d = msg.Data || {}
          // 「一键下载全部」的未下载总数预查询（pageSize=1）：拿到 total 后弹确认，不覆盖当前列表
          if (pendingDownloadAll.value) {
            pendingDownloadAll.value = false
            const n = Number(d.total) || 0
            if (!d.success || n <= 0) {
              $alert.info(t('PocStore.Ctx.DownloadAll'), t('PocStore.Alert.NoUndownloaded'))
              break
            }
            void (async () => {
              const ok = await $alert.confirm(t('PocStore.Ctx.DownloadAll'), t('PocStore.Alert.DownloadAllConfirm', { n }))
              if (ok) void runDownloadAll()
            })()
            break
          }
          // 市场列表回包
          loading.value = false
          if (d.success) {
            storeItems.value = Array.isArray(d.data) ? d.data : []
            total.value = Number(d.total) || 0
            page.value = Number(d.page) || 1
            // 清理已不在当前页的勾选（防止跨页残留）
            const pageIds = new Set(storeItems.value.map((i: any) => i.uuid))
            selectedUuids.value = selectedUuids.value.filter((u: string) => pageIds.has(u))
          } else {
            // 内网部署拦截：第一个提示弹窗，其余模块只写 info 日志（见 platformError.ts）
            platformError(t('VulnList.Tab.PocStore'), d, t('PocStore.Alert.FetchFailed'), 5000)
          }
          break
        }
        case 'GetLocalPocIndexResult': {
          // 本地已下载 POC 索引（vulnIde → hash）：用于「是否下载」胶囊判定
          const d = msg.Data || {}
          if (!d.success) break
          const map: Record<string, { hash: string; type: string }> = {}
          for (const it of (Array.isArray(d.items) ? d.items : [])) {
            if (it && it.vulnIde) map[it.vulnIde] = { hash: String(it.hash || ''), type: String(it.type || '') }
          }
          localIndex.value = map
          break
        }
        case 'DownloadPocMarketAllResult': {
          // 「一键下载全部」单批回包：交给串行续跑逻辑
          const d = msg.Data || {}
          if (allDownloadResolver) { const r = allDownloadResolver; allDownloadResolver = null; r(d) }
          break
        }
        case 'DownloadPocMarketResult': {
          // 下载回包：needLogin 唤起用户中心；否则逐条提示结果
          const d = msg.Data || {}
          if (d.needLogin) {
            $alert.warning(t('PocStore.Action.DownloadPoc'), t('PocStore.Alert.LoginOpening'))
            eventBus.emit('open-user-center')
            break
          }
          const results: any[] = Array.isArray(d.results) ? d.results : []
          const okCount = results.filter((r: any) => r.success).length
          const failCount = results.length - okCount
          // 「本地为准」提示（2026-10-20）：同编号模板本地已改时控制器不覆盖，只回 keptLocal + note。
          // 不提示的话用户会以为"下载成功=已更新"（实际保留了本地版本）。
          // note 文案由控制器语言包给出（随当前语言），这里直接展示，不需要 GUI 侧新文案键。
          const keptLocal = results.filter((r: any) => r.keptLocal)
          if (keptLocal.length > 0) {
            $alert.warning(t('PocStore.Action.DownloadPoc'),
              `${keptLocal[0].vulnIde || keptLocal[0].uuid}: ${keptLocal[0].note || ''}${keptLocal.length > 1 ? ' (+' + (keptLocal.length - 1) + ')' : ''}`, 8000)
          }
          if (okCount > 0) {
            $alert.success(t('PocStore.Action.DownloadPoc'), `成功下载并安装 ${okCount} 个 POC${failCount ? `，失败 ${failCount} 个` : ''}`, 5000)
            loadLocalIndex()   // 刷新本地索引，让「是否下载」胶囊立即更新
            emit('downloaded') // 通知父组件刷新本地漏洞列表 + 市场对比
          } else {
            $alert.error(t('PocStore.Action.DownloadPoc'), results[0]?.error || d.error || t('common.downloadFailed'), 6000)
          }
          if (failCount > 0) {
            const errs = results.filter((r: any) => !r.success).map((r: any) => `${r.uuid}: ${r.error}`).slice(0, 3)
            $alert.error(t('PocStore.Action.DownloadPoc'), errs.join('\n'), 6000)
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[poc_store]❌ handleReceivedData 异常:', err.stack)
    }
  })
}

// 点击页面空白处关闭右键菜单
function onWindowClick(): void {
  if (menu.value.show) hideMenu()
}

// 首屏补拉（2026-10-14，见 CLAUDE.md 3.624）：
// 本面板在 VulnList 里是 v-show 常驻挂载，onMounted 早于 App 注册 IPC 接收器（子先挂载、
// 父后挂载），那一次 load() 的回包可能整条丢掉 ⇒ 面板进来是空的。接收通道就绪后补一次。
function ensureStoreLoaded(): void {
  if (storeItems.value.length === 0) {
    loadLocalIndex()
    load(true)
  }
}

onMounted(() => {
  subscribeTcp()
  window.addEventListener('click', onWindowClick)
  // 进入面板即拉取一次列表 + 本地已下载索引（用于「是否下载」胶囊）
  loadLocalIndex()
  load(true)
  eventBus.on('tcp-listeners-ready', ensureStoreLoaded)
})

onUnmounted(() => {
  if (unsubscribeTcp) unsubscribeTcp()
  eventBus.off('tcp-listeners-ready', ensureStoreLoaded)
  window.removeEventListener('click', onWindowClick)
})
</script>

<style scoped>
/* ===== POC 商店面板布局 ===== */
.poc-store-panel { display: flex; flex-direction: column; height: 100%; padding: 10px 12px; box-sizing: border-box; }
.poc-store-toolbar { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; flex-wrap: wrap; }
.poc-store-spacer { flex: 1; }

/* ===== 按钮/输入 ===== */
.poc-store-btn {
  padding: 6px 12px; font-size: 13px; cursor: pointer;
  background: #fff; border: 1px solid #ced4da; border-radius: 5px; color: #495057;
  transition: all 0.15s ease;
}
.poc-store-btn:hover:not(:disabled) { background: #f0f4ff; border-color: #4a80f0; color: #2f66d0; }
.poc-store-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.poc-store-btn-primary { background: #4a80f0; border-color: #4a80f0; color: #fff; }
.poc-store-btn-primary:hover:not(:disabled) { background: #2f66d0; border-color: #2f66d0; color: #fff; }
.poc-store-search {
  width: 220px; padding: 6px 10px; font-size: 13px;
  border: 1px solid #ced4da; border-radius: 5px; outline: none;
}
.poc-store-search:focus { border-color: #4a80f0; }
.poc-store-select {
  padding: 6px 8px; font-size: 13px; border: 1px solid #ced4da; border-radius: 5px; background: #fff; outline: none;
}

/* ===== 表格 ===== */
.poc-store-table-wrap { flex: 1; overflow: auto; border: 1px solid #dee2e6; border-radius: 6px; background: #fff; }
.poc-store-table { width: 100%; border-collapse: collapse; table-layout: fixed; }
.poc-store-table th {
  padding: 9px 8px; font-size: 12px; font-weight: 600; text-align: left;
  background: #f8f9fa; border-bottom: 2px solid #dee2e6; color: #495057;
  position: sticky; top: 0; z-index: 10; white-space: nowrap;
}
.poc-store-table td { padding: 7px 8px; font-size: 12px; border-bottom: 1px solid #f1f3f4; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.poc-store-row { cursor: pointer; transition: background 0.1s ease; }
.poc-store-row:hover { background: #f0f4ff; }
.poc-store-col-check { width: 36px; }
.poc-store-name { max-width: 220px; }
.poc-store-cve { max-width: 140px; }
.poc-store-hash { color: #868e96; }
.poc-store-empty { text-align: center; color: #adb5bd; padding: 30px 0; }
.poc-store-table input[type="checkbox"] { width: 15px; height: 15px; accent-color: #4a80f0; cursor: pointer; }
.poc-store-lang-tag {
  display: inline-flex; align-items: center; padding: 2px 8px; border-radius: 10px;
  font-size: 11px; font-weight: 600;
  background: #ecfdf5; color: #047857; border: 1px solid #a7f3d0;
}

/* ===== 类型胶囊（与 VulnList 一致） ===== */
.vuln-poc-type-capsule { display: inline-flex; align-items: center; padding: 2px 8px; border-radius: 10px; font-size: 11px; font-weight: 600; }
.vuln-poc-type-yaml { background: #eef2ff; color: #4f46e5; border: 1px solid #c7d2fe; }
.vuln-poc-type-go   { background: #e0f2fe; color: #0369a1; border: 1px solid #bae6fd; }
.vuln-poc-type-wasm { background: #fef3c7; color: #92400e; border: 1px solid #fde68a; }
.vuln-poc-type-unknown, .vuln-poc-type- { background: #f1f5f9; color: #64748b; border: 1px solid #e2e8f0; }

/* ===== VIP 徽标 ===== */
.poc-store-vip {
  display: inline-flex; align-items: center; padding: 1px 7px; border-radius: 9px;
  background: #fde8e8; color: #c0392b; border: 1px solid #f5b7b7; font-size: 11px; font-weight: 600;
}

/* ===== 分页 ===== */
.poc-store-footer { display: flex; align-items: center; gap: 8px; margin-top: 8px; font-size: 13px; color: #495057; }
.poc-store-total { margin-right: auto; color: #6c757d; }
.poc-store-page { min-width: 64px; text-align: center; color: #6c757d; }

/* ===== 右键菜单 ===== */
.poc-store-menu {
  position: fixed; z-index: 9999; min-width: 140px; padding: 4px 0;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0,0,0,0.14);
}
.poc-store-menu-item { padding: 8px 14px; font-size: 13px; color: #343a40; cursor: pointer; transition: background 0.12s ease; }
.poc-store-menu-item:hover { background: #f0f4ff; color: #4a80f0; }
.poc-store-menu-item-active { color: #4a80f0; font-weight: 600; }
.poc-store-menu-divider { height: 1px; background: #e9ecef; margin: 3px 0; }

/* ===== 是否下载 胶囊（三态：已下载 / 未下载 / 有更新） ===== */
.poc-store-dl { display: inline-flex; align-items: center; padding: 2px 8px; border-radius: 10px; font-size: 11px; font-weight: 600; }
.poc-store-dl-on  { background: #ecfdf5; color: #047857; border: 1px solid #a7f3d0; }
.poc-store-dl-off { background: #f1f5f9; color: #64748b; border: 1px solid #e2e8f0; }
.poc-store-dl-up  { background: #fef3c7; color: #92400e; border: 1px solid #fde68a; }

/* ===== 仅显示未下载 提示条 ===== */
.poc-store-filter-bar {
  display: flex; align-items: center; gap: 8px; margin-bottom: 8px; padding: 6px 10px;
  background: #eef2ff; border: 1px solid #c7d2fe; border-radius: 6px; font-size: 12px; color: #4338ca;
}
.poc-store-filter-clear {
  margin-left: auto; padding: 2px 8px; font-size: 12px; cursor: pointer;
  background: #fff; border: 1px solid #c7d2fe; border-radius: 4px; color: #4338ca;
}
.poc-store-filter-clear:hover { background: #e0e7ff; }

/* ===== 每页条数选择 ===== */
.poc-store-pagesize { display: inline-flex; align-items: center; gap: 6px; color: #6c757d; }
.poc-store-pagesize .poc-store-select { padding: 3px 6px; font-size: 12px; }
</style>
