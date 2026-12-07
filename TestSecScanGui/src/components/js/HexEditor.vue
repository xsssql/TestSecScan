<template>
  <div class="hex-editor-root" @contextmenu.prevent="(e) => onContextMenu(e)">
    <!-- 工具栏 -->
    <div class="hex-toolbar">
      <span class="hex-info">{{ byteArray.length }} bytes &nbsp;|&nbsp; 偏移: {{ selectionStart >= 0 ? '0x' + selectionStart.toString(16).toUpperCase().padStart(8,'0') : '--' }}</span>
      <div class="hex-toolbar-right">
        <button class="hex-btn" @click="copyAllHex" :title="$t('Hex.Action.CopyAllHex')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="9" y="9" width="13" height="13" rx="2"/>
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
          </svg>
          {{ $t('Hex.Action.CopyHex') }}
        </button>
        <button class="hex-btn" @click="copyAllRawText" :title="$t('Hex.Action.CopyAscii')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
            <polyline points="14 2 14 8 20 8"/>
          </svg>
          {{ $t('Hex.Action.CopyText') }}
        </button>
      </div>
    </div>

    <!-- 列标题 -->
    <div class="hex-header">
      <span class="hex-offset-col">Offset(h)</span>
      <span class="hex-bytes-col">
        <template v-for="i in 16" :key="i">
          <span class="hex-header-cell" :class="{ 'hex-header-mid': i === 9 }">{{ (i-1).toString(16).toUpperCase().padStart(2,'0') }}</span>
          <span v-if="i === 8" class="hex-gap-header"> </span>
        </template>
      </span>
      <span class="hex-ascii-col-header">Decoded text</span>
    </div>

    <!-- 主体：虚拟滚动 -->
    <div class="hex-view-wrap" ref="hexWrapRef" @scroll="onScroll" @keydown="onKeydown" tabindex="0">
      <!-- 撑高用的占位 -->
      <div :style="{ height: totalHeight + 'px', position: 'relative' }">
        <!-- 可见行，绝对定位 -->
        <div :style="{ transform: `translateY(${offsetY}px)`, position: 'absolute', width: '100%' }">
          <div
              v-for="row in visibleRows"
              :key="row.rowIndex"
              class="hex-row"
              :class="{ 'hex-row-alt': row.rowIndex % 2 === 1 }"
          >
            <!-- 偏移 -->
            <span class="hex-offset-col hex-offset-text">{{ row.offsetStr }}</span>

            <!-- Hex字节 -->
            <span class="hex-bytes-col">
              <template v-for="(byte, bi) in row.bytes" :key="bi">
           <span
               class="hex-cell"
               @mousedown="onMouseDown(row.offset + bi, $event)"
               @mouseenter="onMouseEnter(row.offset + bi)"
               @contextmenu.stop="onContextMenu($event, row.offset + bi)"
               :class="getCellClass(row.offset + bi)"
               @click.stop="clickCell(row.offset + bi, $event)"
               @dblclick="dblClickCell(row.offset + bi, $event)"
           >{{ byteToHex(byte) }}</span>


                <span v-if="bi === 7" class="hex-gap"> </span>
              </template>
              <!-- 空格补位 -->
              <template v-for="pi in (COLS - row.bytes.length)" :key="'p'+pi">
                <span class="hex-cell hex-cell-pad">  </span>
                <span v-if="(row.bytes.length + pi - 1) === 7" class="hex-gap"> </span>
              </template>
            </span>

            <!-- ASCII（2026-10-31 选区同步）：高亮按选区区间 isOffsetSelected（旧实现只亮
                 selectionStart 一个字符，Hex 区拖选时 Decoded text 不跟踪）；补 mousedown/
                 mouseenter/contextmenu 与 Hex 区同款交互，拖选两列互通；双击可打印字符
                 选中整段连续字符串（如 mysql 版本串/插件名），配合「生成确认/版本正则」 -->
            <span class="hex-ascii-col">
              <span class="hex-ascii-sep">│</span>
              <span
                  v-for="(byte, bi) in row.bytes"
                  :key="'a'+bi"
                  class="hex-ascii-char"
                  :class="{ 'hex-ascii-sel': isOffsetSelected(row.offset + bi), 'hex-ascii-mod': modifiedOffsets.has(row.offset + bi) }"
                  @mousedown="onMouseDown(row.offset + bi, $event)"
                  @mouseenter="onMouseEnter(row.offset + bi)"
                  @contextmenu.stop="onContextMenu($event, row.offset + bi)"
                  @click="clickCell(row.offset + bi, $event)"
                  @dblclick="dblClickAscii(row.offset + bi)"
              >{{ byteToAscii(byte) }}</span>
              <!-- 补位 -->
              <span v-for="pi in (COLS - row.bytes.length)" :key="'ap'+pi" class="hex-ascii-char hex-ascii-pad"> </span>
              <span class="hex-ascii-sep">│</span>
            </span>
          </div>
        </div>
      </div>

      <!-- 浮动编辑输入框 -->
      <input
          v-if="editing.active"
          ref="editInputRef"
          class="hex-edit-input"
          :style="editing.style"
          v-model="editing.val"
          maxlength="2"
          @keydown.stop="onEditKey"
          @blur="commitEdit"
          spellcheck="false"
      />
    </div>

    <div v-if="searchBar.show" class="hex-search-bar">
      <div class="search-input-wrapper">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
        </svg>
        <input
            ref="searchInputRef"
            v-model="searchBar.query"
            :placeholder="$t('Hex.Ph.Search')"
            @keydown.enter="handleSearch"
            @keydown.esc="searchBar.show = false"
        />
      </div>
      <div class="search-info" v-if="searchBar.results.length > 0">
        {{ searchBar.currentIndex + 1 }} / {{ searchBar.results.length }}
      </div>
      <div class="search-btns">
        <button class="search-btn" @click="handleSearch" :title="$t('Hex.Action.FindNext')">Next</button>
        <button class="search-btn" @click="searchBar.show = false">{{ $t('common.close') }}</button>
      </div>
    </div>

    <!-- 右键菜单
         ★ 不用 @mouseleave 关菜单（2026-11-01）：指针滑向菜单扫过边缘会把整单带走；
         外部点击关闭由 handleClickOutside（document click，含菜单内排除）负责。 -->
    <div
        v-if="ctxMenu.show"
        class="hex-ctx-menu"
        :style="{ top: ctxMenu.y+'px', left: ctxMenu.x+'px' }"
        @click.stop
        v-ctx-fit
    >

      <div class="hex-ctx-item" @click="openSearch(); ctxMenu.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        {{ $t('Hex.Action.Search') }}
      </div>

      <div v-if="!readonly" class="hex-ctx-item" @click="insert00Byte">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>
          <rect x="8" y="2" width="8" height="4" rx="1"/>
        </svg>
        {{ $t('Hex.Action.Insert00') }}
      </div>

      <div v-if="!readonly" class="hex-ctx-item" @click="ctxPaste">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>
          <rect x="8" y="2" width="8" height="4" rx="1"/>
        </svg>
        {{ $t('Hex.Action.PasteText') }}
      </div>
      <div v-if="!readonly" class="hex-ctx-item" @click="ctxPasteRaw">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>
          <rect x="8" y="2" width="8" height="4" rx="1"/>
        </svg>
        {{ $t('Hex.Action.PasteRawBytes') }}
      </div>
      <div class="hex-ctx-sep"></div>
      <div class="hex-ctx-item" @click="ctxCopyHex">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <rect x="9" y="9" width="13" height="13" rx="2"/>
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
        </svg>
        {{ $t('Hex.Action.CopySelectedHex') }}
      </div>
      <div class="hex-ctx-item" @click="ctxCopyText">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <rect x="9" y="9" width="13" height="13" rx="2"/>
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
        </svg>
        {{ $t('Hex.Action.CopySelectedText') }}
      </div>

      <div v-if="!readonly" class="hex-ctx-item" @click="onDeleteKey(); ctxMenu.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
        {{ $t('common.deleteSelected') }}
      </div>

      <div class="hex-ctx-item" @click="ctxMenu.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
        </svg>
        {{ $t('common.cancel') }}
      </div>
    </div>

    <!-- 状态栏 -->
    <div class="hex-statusbar">
      <span v-if="selectionStart >= 0">
        选中: 0x{{ selectionStart.toString(16).toUpperCase().padStart(8,'0') }}
        ({{ selectionStart }})
        &nbsp;=&nbsp;
        <b>{{ byteArray[selectionStart] !== undefined ? byteToHex(byteArray[selectionStart]) : '--' }}h</b>
        &nbsp;{{ byteArray[selectionStart] !== undefined ? byteArray[selectionStart] : '--' }}d
        &nbsp;{{ byteArray[selectionStart] >= 0x20 && byteArray[selectionStart] < 0x7f ? String.fromCharCode(byteArray[selectionStart]) : '.' }}
      </span>
      <span v-else class="hex-statusbar-hint">{{ $t('Hex.Hint.EditBytes') }}</span>
      <span class="hex-statusbar-right" v-if="modifiedOffsets.size > 0">已修改 {{ modifiedOffsets.size }} {{ $t('Enc.Label.Bytes') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import {ref, computed, watch, nextTick, onMounted, onBeforeUnmount, triggerRef} from 'vue'
import { isBase64Text } from '@/components/js/utils/base64Text'
import { textToBytesInWorker } from '@/components/js/utils/packetCodecClient.ts'

const { t } = useI18n()
const props = defineProps({
  rawText: { type: String, default: '' },
  rawBytes: { type: Uint8Array as any,  default: null },  // 新增：直接接收字节
  /** 只读（代码审计结果等查看场景）：保留选中/复制/搜索/滚动，屏蔽所有写操作 */
  readonly: { type: Boolean, default: false },
  /** 输入格式显式声明（2026-10-31）：'auto'=嗅探 base64/hex/文本；'hex'=强制按 hex 串解析。
   *  背景：纯 hex 串（0-9a-f）是 base64 字母表的子集，且字节数为偶数时长度必是 4 的倍数，
   *  auto 嗅探会把它误判成 base64 并 atob 成乱码（主机探针实测 78 字节 MySQL 握手包实锤：
   *  "4a0000000a35..." → E1 AD 34 D3 4D 34 ...，Decoded text 里自然找不到 mysql/版本）。
   *  语义为 hex 的调用方必须显式传 format="hex"。 */
  format: { type: String, default: 'auto' },
})
const emit = defineEmits(['change', 'bytes-change', 'bytes-patch', 'selection'])

const COLS: number       = 16
const ROW_HEIGHT: number = 22
const BUFFER: number     = 8

// ——— 数据 ———
const byteArray = ref<Uint8Array>(new Uint8Array(0))
const modifiedOffsets = ref<Set<number>>(new Set())

// ——— 滚动 ———
const hexWrapRef  = ref<HTMLElement | null>(null)
const scrollTop   = ref<number>(0)
const wrapHeight  = ref<number>(400)

// ——— 编辑 ———
const editInputRef = ref<HTMLInputElement | null>(null)
const editing = ref<any>({ active: false, offset: -1, val: '', style: {} })

// ——— 右键菜单 ———
const ctxMenu = ref<any>({ show: false, x: 0, y: 0 })



const searchBar = ref<any>({
  show: false,
  query: '',
  results: [],
  currentIndex: -1
})
// 搜索条状态
const searchInputRef = ref<HTMLInputElement | null>(null);                 // 搜索框引用

const selectionStart = ref<number>(-1); // 改回 ref
const selectionEnd   = ref<number>(-1); // 保持 ref
const searchResults = computed(() => searchBar.value.results)

// 选区对外广播（2026-10-25，主机漏洞模板「选中生成正则」数据源）：任一端为 -1 视为无选区。
// 只读场景同样生效（readonly 保留选中能力），不影响既有使用方（新增事件，纯增量）。
watch([selectionStart, selectionEnd], ([s, e]) => {
  if (s < 0 || e < 0) { emit('selection', -1, -1); return }
  emit('selection', Math.min(s, e), Math.max(s, e))
})

const isDragging = ref<boolean>(false);



// 打开编辑器内搜索栏并聚焦输入框
function openSearch(): void {
  searchBar.value.show = true; // 修正：searchBar 是 ref，要加 .value
  nextTick(() => {
    searchInputRef.value?.focus();
    searchInputRef.value?.select();
  });
}


//Hex模式下插入00空字符
function insert00Byte(): void {
  ctxMenu.value.show = false
  const target: number = selectionStart.value >= 0 ? selectionStart.value : byteArray.value.length
  insertBytesAt(target, [0x00])
}



// ——— 解析 rawText ———
// 2026-10-21：大报文（20MB/40MB hex）不再先 trim/replace 复制整段，全部改单次扫描。
// 同轮修复：旧实现只统计非 '=' 字符并要求 4 的倍数，带补齐的 base64（长度为
// 3n+1/3n+2 的报文）会被判成普通文本，于是 Hex 视图里显示的是 base64 的 ASCII
// 字节而不是真实报文。判定统一走 utils/base64Text.ts（含 '=' 在内按 4 对齐）。
function isBase64Loose(s: string): boolean {
  return isBase64Text(s, { allowSpaces: true, minChars: 4 })
}

/** 允许空白分隔的 hex 串 → 字节；不合法返回 null（不构造去空白副本） */
function parseHexString(s: string): Uint8Array | null {
  let nonWs = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 32 || c === 9 || c === 10 || c === 13) continue
    if (!((c >= 48 && c <= 57) || (c >= 65 && c <= 70) || (c >= 97 && c <= 102))) return null
    nonWs++
  }
  if (nonWs === 0 || nonWs % 2 !== 0) return null
  const arr = new Uint8Array(nonWs / 2)
  let nibble = -1, out = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 32 || c === 9 || c === 10 || c === 13) continue
    const v = c <= 57 ? c - 48 : (c <= 70 ? c - 55 : c - 87)
    if (nibble < 0) nibble = v
    else { arr[out++] = (nibble << 4) | v; nibble = -1 }
  }
  return arr
}

function parseRaw(text: any, forceHex = false): void {
  if (!text) { byteArray.value = new Uint8Array(0); return }
  let s: string = String(text)
  // 只裁剪首尾空白；大字符串不做 trim() 整段复制
  let start = 0, end = s.length
  while (start < end && s.charCodeAt(start) <= 32) start++
  while (end > start && s.charCodeAt(end - 1) <= 32) end--
  if (start > 0 || end < s.length) s = s.slice(start, end)
  if (!s) { byteArray.value = new Uint8Array(0); return }

  // 0. 显式 hex（2026-10-31）：调用方声明 rawText 是 hex 串时跳过 base64 嗅探——
  //    hex 字符集是 base64 字母表的子集且偶数字节长度必是 4 的倍数，嗅探必然误判。
  //    声明为 hex 却不合法（手输杂文本）：按 latin1 逐字节展示，同样不再走 base64 嗅探。
  if (forceHex) {
    const forced = parseHexString(s)
    if (forced) { byteArray.value = forced; return }
    const latin = new Uint8Array(s.length)
    for (let i = 0; i < s.length; i++) latin[i] = s.charCodeAt(i) & 0xFF
    byteArray.value = latin
    return
  }

  // 1. base64（允许内部换行；atob 自身忽略 ASCII 空白，不再 replace 副本）
  if (isBase64Loose(s)) {
    try {
      const binary: string = atob(s)
      const arr = new Uint8Array(binary.length)
      for (let i = 0; i < binary.length; i++) arr[i] = binary.charCodeAt(i)
      byteArray.value = arr
      return
    } catch {}
  }

  // 2. Hex 字符串
  const hex = parseHexString(s)
  if (hex) { byteArray.value = hex; return }

  // 3. 默认 latin1（外部传来的已经是解码后的字节串，不再走 UTF-8）
  const arr = new Uint8Array(s.length)
  for (let i = 0; i < s.length; i++) arr[i] = s.charCodeAt(i) & 0xFF
  byteArray.value = arr
}


let parseToken = 0
watch( () => props.rawBytes ?? props.rawText,
    async (v: any) => {
      const token = ++parseToken
      if (v instanceof Uint8Array) {
        // 直接用，不走 parseRaw
        byteArray.value = v.slice()
      } else {
        const text = String(v ?? '')
        if (props.format === 'hex') {
          // 显式 hex 不走 Worker：Worker 的 textToBytes 同样按 base64 优先嗅探会误判；
          // format='hex' 的调用方是主机探针面板（节点单步响应上限 8KB/拼接 16KB），主线程解析无压力
          parseRaw(v, true)
        } else if (text.length > 1024 * 1024) {
          // 大文本（20MB base64/hex）在 Worker 解析，避免主线程长时间扫描
          const bytes = await textToBytesInWorker(text)
          if (token !== parseToken) return
          if (bytes) byteArray.value = bytes
          else parseRaw(v)
        } else {
          parseRaw(v)
        }
      }
      if (token !== parseToken) return

      modifiedOffsets.value = new Set()
      // 注意：这里不能改 selectionStart.value，要改 selectionStart
      selectionStart.value = -1
      selectionEnd.value = -1
      editing.value.active = false
    }, { immediate: true })

watch(() => searchBar.value.query, (newQuery: string) => {
  if (!newQuery) {
    searchBar.value.results = [];
    searchBar.value.currentIndex = -1;
  }
});

// ——— 虚拟滚动计算 ———
// 计算属性：获取当前选中的所有索引


// 计算属性：获取当前选中的所有索引（包含起始和终点）
const selectedIndices = computed<number[]>(() => {
  if (selectionStart.value === -1 || selectionEnd.value === -1) return [];
  const s: number = Math.min(selectionStart.value, selectionEnd.value);
  const e: number = Math.max(selectionStart.value, selectionEnd.value);
  const indices: number[] = [];
  // 限制范围在数组长度内
  const limit: number = byteArray.value.length;
  for (let i = s; i <= e && i < limit; i++) {
    indices.push(i);
  }
  return indices;
});



const totalRows   = computed<number>(() => Math.ceil(byteArray.value.length / COLS) || 1)
const totalHeight = computed<number>(() => totalRows.value * ROW_HEIGHT)

const visibleRows = computed<any[]>(() => {
  const startRow: number = Math.max(0, Math.floor(scrollTop.value / ROW_HEIGHT) - BUFFER)
  const visCount: number = Math.ceil(wrapHeight.value / ROW_HEIGHT) + BUFFER * 2
  const endRow: number   = Math.min(totalRows.value, startRow + visCount)
  const rows: any[] = []
  for (let r = startRow; r < endRow; r++) {
    const off: number = r * COLS
    rows.push({
      rowIndex:  r,
      offset:    off,
      offsetStr: off.toString(16).toUpperCase().padStart(8, '0'),
      bytes:     byteArray.value.slice(off, off + COLS),
    })
  }
  return rows
})

const offsetY = computed<number>(() => {
  const startRow: number = Math.max(0, Math.floor(scrollTop.value / ROW_HEIGHT) - BUFFER)
  return startRow * ROW_HEIGHT
})

function onScroll(e: any): void { scrollTop.value = e.target.scrollTop }

// ——— 工具函数 ———
function byteToHex(b: number): string  { return b.toString(16).padStart(2,'0').toUpperCase() }
function byteToAscii(b: number): string { return (b >= 0x20 && b < 0x7f) ? String.fromCharCode(b) : '.' }

async function ctxCopyHex(): Promise<void> {
  ctxMenu.value.show = false;
  // 直接重用刚才写好的 copyHex 函数（假设它已经支持多选）
  await copyHex();
}

function ctxCopyText(): void {
  ctxMenu.value.show = false
  const start: number = Math.min(selectionStart.value, selectionEnd.value)
  const end: number = Math.max(selectionStart.value, selectionEnd.value)
  if (start === -1) return

  const targets = byteArray.value.slice(start, end + 1)
  const text: string = Array.from(targets).map((b: number) => byteToAscii(b)).join('')
  navigator.clipboard.writeText(text)
}


// 在 <script setup> 中添加
// 执行搜索逻辑
function handleSearch(): void {
  const q: string = searchBar.value.query.trim();
  if (!q) {
    searchBar.value.results = [];
    searchBar.value.currentIndex = -1;
    return;
  }

  // 1. 构造搜索用的字节数组 (Pattern)
  let pattern: number[] = [];

  // 检查是否看起来像 Hex (例如: "48 65" 或 "4865")
  const isHexLike: boolean = /^[0-9a-fA-F\s]+$/.test(q);

  if (isHexLike) {
    // 尝试按 Hex 解析
    const hexTokens: string[] = q.includes(' ') ? q.split(/\s+/) : q.match(/.{1,2}/g) || [];
    pattern = hexTokens.map((h: string) => parseInt(h, 16)).filter((n: number) => !isNaN(n));
  }

  // 如果 Hex 解析失败，或者用户输入的不是 Hex，则视为纯文本
  if (pattern.length === 0) {
    // 使用 TextEncoder 将字符串转为字节数组 (支持 UTF-8)
    pattern = Array.from(new TextEncoder().encode(q));
  }

  if (pattern.length === 0) return;

  // 2. 在 byteArray 中执行字节匹配
  const results: number[] = [];
  for (let i: number = 0; i <= byteArray.value.length - pattern.length; i++) {
    let match: boolean = true;
    for (let j: number = 0; j < pattern.length; j++) {
      if (byteArray.value[i + j] !== pattern[j]) {
        match = false;
        break;
      }
    }
    if (match) results.push(i);
  }

  searchBar.value.results = results;

  // 3. 处理跳转和选中
  if (results.length > 0) {
    // 每次点击 Enter 切换到下一个
    searchBar.value.currentIndex = (searchBar.value.currentIndex + 1) % results.length;
    const target: number = results[searchBar.value.currentIndex];

    // 滚动并选中
    scrollToOffset(target);
    selectionStart.value = target;
    selectionEnd.value = target + pattern.length - 1;

    // 聚焦编辑器，方便用户直接看到选中效果
    hexWrapRef.value?.focus();
  } else {
    searchBar.value.currentIndex = -1;
    // 这里可以加个小提示，比如 "未找到匹配项"
    console.log("No matches found for:", q);
  }
}




function getCellClass(offset: number): Record<string, boolean> {
  const b: number = byteArray.value[offset];
  const start: number = Math.min(selectionStart.value, selectionEnd.value);
  const end: number = Math.max(selectionStart.value, selectionEnd.value);

  // 判断是否在选区内
  const isSelected: boolean = (start !== -1 && offset >= start && offset <= end);
  const isSearchHit: boolean = searchBar.value?.results?.includes(offset);

  return {
    'hex-cell-sel': isSelected || selectionStart.value === offset, // 只要选中或在选区内就高亮
    'hex-cell-mod': modifiedOffsets.value.has(offset),
    'hex-cell-null': b === 0x00,
    'hex-cell-printable': b >= 0x20 && b < 0x7f,
    'hex-cell-ctrl':     b !== undefined && b < 0x20,
    'hex-cell-high':     b !== undefined && b >= 0x80,
    'hex-cell-search-hit': isSearchHit, // 如果你在 CSS 里定义了搜索高亮类
  }
}

function onMouseDown(offset: number, event: MouseEvent | null): void {
  // 增加安全检查
  if (!event) return;

  // event.button === 2 表示鼠标右键
  if (event.button === 2) {
    const start: number = Math.min(selectionStart.value, selectionEnd.value);
    const end: number = Math.max(selectionStart.value, selectionEnd.value);

    // 如果右键点击的位置已经在选区内，直接返回，保护现有选区
    if (selectionStart.value !== -1 && offset >= start && offset <= end) {
      return;
    }
  }

  // 正常左键点击或不在选区内的右键点击：重置起始点
  isDragging.value = true;
  selectionStart.value = offset;
  selectionEnd.value = offset;

  if (editing.value.active && editing.value.offset !== offset) commitEdit();
}



function onMouseEnter(offset: number): void {
  if (isDragging.value) {
    selectionEnd.value = offset;
  }
}

// ——— 选区区间判断（2026-10-31）：Hex 区与 Decoded text 列共用 ———
// 任一端为 -1 视为无选区（两端必须同置，防御半初始化状态把全表高亮）
function isOffsetSelected(offset: number): boolean {
  if (selectionStart.value < 0 || selectionEnd.value < 0) return false
  const start: number = Math.min(selectionStart.value, selectionEnd.value)
  const end: number = Math.max(selectionStart.value, selectionEnd.value)
  return offset >= start && offset <= end
}

// ——— ASCII 列双击选词（2026-10-31）———
// 双击可打印字符 → 选中前后连续可打印段（0x20-0x7e）。解决"不知道版本串从哪选到哪"：
// 在 Decoded text 里直接双击 5.7.26 / mysql_native_password 即整段选中，配合
// 主机模板面板的「生成确认/版本正则」按选区出正则。readonly 下同样可用（只改选区）。
function dblClickAscii(offset: number): void {
  if (offset < 0 || offset >= byteArray.value.length) return
  const printable = (v: number): boolean => v >= 0x20 && v < 0x7f
  if (!printable(byteArray.value[offset])) return
  let s = offset, e = offset
  while (s > 0 && printable(byteArray.value[s - 1])) s--
  while (e + 1 < byteArray.value.length && printable(byteArray.value[e + 1])) e++
  selectionStart.value = s
  selectionEnd.value = e
}

// ——— 点击选中 ———
function clickCell(offset: number, event?: MouseEvent | null): void{
  // 如果是右键点击触发的 click 事件，直接拦截
  if (event && event.button === 2) return;

  if (offset >= byteArray.value.length) return;

  selectionStart.value = offset;
  selectionEnd.value = offset;

  if (editing.value.active && editing.value.offset !== offset) commitEdit();
  hexWrapRef.value?.focus();
}


// ——— 双击编辑 ———
function dblClickCell(offset: number, event: MouseEvent): void {
  if (props.readonly) return
  if (offset >= byteArray.value.length) return
  selectionStart.value = offset
  const cellEl: any = event.currentTarget
  const wrapEl: any = hexWrapRef.value
  if (!cellEl || !wrapEl) return
  const cellRect: DOMRect = cellEl.getBoundingClientRect()
  const wrapRect: DOMRect = wrapEl.getBoundingClientRect()
  editing.value = {
    active: true,
    offset,
    val: byteToHex(byteArray.value[offset]),
    style: {
      top:  (cellRect.top  - wrapRect.top  + wrapEl.scrollTop - 1) + 'px',
      left: (cellRect.left - wrapRect.left - 1) + 'px',
      width: (cellRect.width + 2) + 'px',
      height: (cellRect.height + 2) + 'px',
    }
  }
  nextTick((): void => {
    editInputRef.value?.focus()
    editInputRef.value?.select()
  })
}

function commitEdit(): void {
  if (props.readonly) return
  if (!editing.value.active) return
  const v: string = editing.value.val.trim()
  const num: number = parseInt(v, 16)
  if (!isNaN(num) && num >= 0 && num <= 0xff) {
    const offset = editing.value.offset
    // 原地改一个字节：不再 slice 整包；triggerRef 强制通知依赖（Vue 不追踪 Uint8Array 索引）
    byteArray.value[offset] = num
    triggerRef(byteArray)
    modifiedOffsets.value = new Set([...modifiedOffsets.value, offset])
    emitChange({ offset, value: num })
  }
  editing.value.active = false
}

function onEditKey(e: KeyboardEvent): void {
  if (e.key === 'Enter')  { commitEdit(); advance(1)  }
  if (e.key === 'Escape') { editing.value.active = false }
  if (e.key === 'Tab')    { e.preventDefault(); commitEdit(); advance(e.shiftKey ? -1 : 1) }
}

function advance(delta: number): void {
  // 这里的计算基于 selectionStart
  const next: number = Math.max(0, Math.min(byteArray.value.length - 1, selectionStart.value + delta))
  selectionStart.value = next;
  selectionEnd.value = next;
  scrollToOffset(next)
}

function scrollToOffset(offset: number): void {
  if (!hexWrapRef.value) return
  const row: number = Math.floor(offset / COLS)
  const rowTop: number = row * ROW_HEIGHT
  const st: number = hexWrapRef.value.scrollTop
  const clientHeight: number = hexWrapRef.value.clientHeight
  if (rowTop < st) hexWrapRef.value.scrollTop = rowTop
  else if (rowTop + ROW_HEIGHT > st + clientHeight) hexWrapRef.value.scrollTop = rowTop + ROW_HEIGHT - clientHeight
}

// ——— 键盘导航 ———
function onKeydownA(e: KeyboardEvent): void {
  if (editing.value.active) return
  if (selectionStart.value < 0) return
  const map: Record<string, number> = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: COLS, ArrowUp: -COLS }
  if (map[e.key] !== undefined) {
    e.preventDefault()
    advance(map[e.key])
  }
  // 直接键入hex字符立即开始编辑
  if (/^[0-9a-fA-F]$/.test(e.key)) {
    if (props.readonly) return
    const offset: number = selectionStart.value
    if (offset < 0 || offset >= byteArray.value.length) return
    // 找到当前可见行中的对应cell
    const row: any = visibleRows.value.find((r: any) => offset >= r.offset && offset < r.offset + COLS)
    if (!row) return
    const bi: number = offset - row.offset
    // 模拟找到DOM节点并定位编辑框
    startEditByOffset(offset, e.key)
  }
}
// 监听键盘事件增加 Del 和 Ctrl+V
function onKeydown(e: KeyboardEvent): void {
  if (editing.value.active) return;


// 拦截 Ctrl + C
  if (e.ctrlKey && e.key === 'c') {
    e.preventDefault(); // 阻止浏览器默认的文本复制行为（防止抓到文本区）
    e.stopPropagation();

    const start: number = Math.min(selectionStart.value, selectionEnd.value);
    const end: number = Math.max(selectionStart.value, selectionEnd.value);

    if (start >= 0 && end < byteArray.value.length) {
      // 核心：只从内存中的 byteArray 拿数据，这样永远不会复制到 UI 上的杂质
      const selectedData: Uint8Array = byteArray.value.slice(start, end + 1);

      // 格式化为 Hex 字符串: "AA BB CC"
      const hexString: string = Array.from(selectedData)
          .map((b: number) => b.toString(16).toUpperCase().padStart(2, '0'))
          .join(' ');

      navigator.clipboard.writeText(hexString).then(() => {
        // 可选：给个成功反馈
        console.log(`已复制 ${selectedData.length} 字节的 Hex 数据`);
      });
    }
    return;
  }

  // Ctrl + V 粘贴
  if (e.ctrlKey && e.key === 'v') {
    if (props.readonly) return
    e.preventDefault();
    ctxPaste();
    return;
  }

  // 拦截 Ctrl + F 搜索
  if (e.ctrlKey && e.key === 'f') {
    e.preventDefault();
    openSearch();
    return;
  }

  // Delete 删除
  if (e.key === 'Delete') {
    if (props.readonly) return
    e.preventDefault();
    onDeleteKey();
    return;
  }

  const map: Record<string, number> = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: COLS, ArrowUp: -COLS };
  if (map[e.key] !== undefined) {
    e.preventDefault();
    advance(map[e.key]);
  }

}



function startEditByOffset(offset: number, initChar: string): void {
  if (props.readonly) return
  // 计算编辑框位置：基于行偏移和列计算
  const rowIndex: number = Math.floor(offset / COLS)
  const col: number      = offset % COLS
  const rowTop: number   = (rowIndex - Math.floor(scrollTop.value / ROW_HEIGHT) + BUFFER) * ROW_HEIGHT
  // 每个cell宽度约22px，gap在第8列后+10px
  const colLeft: number  = 80 + 12 + col * 22 + (col >= 8 ? 10 : 0)

  editing.value = {
    active: true,
    offset,
    val: initChar,
    style: {
      top:  (rowTop + offsetY.value - scrollTop.value) + 'px',
      left: colLeft + 'px',
      width: '24px',
      height: ROW_HEIGHT + 'px',
    }
  }
  nextTick((): void => {
    editInputRef.value?.focus()
  })
}

// ——— 同步变化到父组件 ———
let changeTimer: ReturnType<typeof setTimeout> | null = null

function emitChange(patch?: { offset: number; value: number }, nextBytes?: Uint8Array): void {
  const src = byteArray.value
  // 单字节修改只回传 patch（O(1)）；插入/删除回传新数组本身，不再 slice 复制一份
  if (patch) emit('bytes-patch', patch)
  else emit('bytes-change', nextBytes || src.slice())
  // 文本回写防抖：20MB 只在编辑停下后转一次，而不是每敲一个字节转一次
  if (changeTimer) clearTimeout(changeTimer)
  changeTimer = setTimeout(() => {
    changeTimer = null
    const CHUNK = 8192
    const parts: string[] = []
    for (let i = 0; i < src.length; i += CHUNK) {
      const sub = src.subarray(i, Math.min(i + CHUNK, src.length))
      parts.push(String.fromCharCode.apply(null, sub as unknown as number[]))
    }
    emit('change', parts.join(''))
  }, 250)
}

// ——— 右键菜单 ———
// ——— 右键菜单状态声明 ———


// 2026-10-31 定位修复：菜单是 position:fixed（坐标基准是视口），防溢出也必须和视口比。
// 旧实现拿 .hex-editor-root 的 rect.width/height 当视口用——分步响应里的 Hex 框只有
// 170px 高，而 clientY 是几百 px 的视口坐标，`y + 220 > rect.height` 几乎恒成立，
// 菜单被固定上跳 220px（用户实测：右键菜单位置整体往上偏 ~180px）。
const CTX_MENU_W = 190  // .hex-ctx-menu min-width 180px + 阴影余量
const CTX_MENU_H = 240  // 9 个菜单项 + 分隔线的估算高度（可编辑态全开）
function onContextMenu(e: MouseEvent, offset?: number): void {
  e.preventDefault()

  // 选区保护：右键点在选区外时，以光标处建立新的单字节选区
  const start: number = Math.min(selectionStart.value, selectionEnd.value)
  const end: number = Math.max(selectionStart.value, selectionEnd.value)
  if (offset !== undefined && (offset < start || offset > end)) {
    selectionStart.value = offset
    selectionEnd.value = offset
  }

  ctxMenu.value = {
    show: true,
    x: Math.max(0, Math.min(e.clientX, window.innerWidth - CTX_MENU_W)),
    y: Math.max(0, Math.min(e.clientY, window.innerHeight - CTX_MENU_H)),
  }
}


// 优化后的粘贴插入逻辑：确保在选中位置前插入
async function ctxPaste(): Promise<void> {
  ctxMenu.value.show = false;
  try {
    const text: string = await navigator.clipboard.readText();
    if (!text) return;
    // 将文本转为字节数组
    const bytes: number[] = Array.from(new TextEncoder().encode(text));
    // 如果没有选中，默认在末尾；如果有选中，在选中位置插入
    const targetOffset: number = selectionStart.value >= 0 ? selectionStart.value : byteArray.value.length;
    insertBytesAt(targetOffset, bytes);
  } catch (err: unknown) {
    console.error("粘贴失败", err);
  }
}


async function ctxPasteRaw(): Promise<void> {
  ctxMenu.value.show = false
  try {
    const text: string = await navigator.clipboard.readText()
    // 尝试解析 "XX XX XX" 格式
    const hexTokens: string[] = text.trim().split(/\s+/)
    const bytes: number[] = hexTokens.map((t: string) => parseInt(t, 16)).filter((n: number) => !isNaN(n) && n >= 0 && n <= 0xff)
    if (bytes.length) insertBytesAt(selectionStart.value >= 0 ? selectionStart.value : byteArray.value.length, bytes)
    else await ctxPaste()
  } catch {}
}



// 统一的插入方法，供外部或右键菜单调用
function insertBytesAt(offset: number, bytes: number[] | Uint8Array): void {
  if (props.readonly) return
  const src: Uint8Array = byteArray.value
  const ins: Uint8Array = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes)
  const next: Uint8Array = new Uint8Array(src.length + ins.length)
  next.set(src.subarray(0, offset), 0)          // 前段
  next.set(ins, offset)                          // 插入内容
  next.set(src.subarray(offset), offset + ins.length) // 后段
  byteArray.value = next
  modifiedOffsets.value.clear()
  emitChange(undefined, next)
}


// 响应 Del 键删除选中数据
function onDeleteKey(): void {
  if (props.readonly) return
  const start: number = Math.min(selectionStart.value, selectionEnd.value)
  const end: number   = Math.max(selectionStart.value, selectionEnd.value)
  if (start === -1) return

  const src: Uint8Array  = byteArray.value
  const next: Uint8Array = new Uint8Array(src.length - (end - start + 1))
  next.set(src.subarray(0, start), 0)
  next.set(src.subarray(end + 1), start)
  byteArray.value = next

  const nextPos: number = Math.max(0, Math.min(start, next.length - 1))
  selectionStart.value = nextPos
  selectionEnd.value   = nextPos
  emitChange(undefined, next)
}




function searchHex(patternBytes: number[]): number[] {
  let results: number[] = []

  for (let i = 0; i < byteArray.value.length; i++) {
    let match: boolean = true
    for (let j: number = 0; j < patternBytes.length; j++) {
      if (byteArray.value[i + j] !== patternBytes[j]){
        match = false
        break
      }
    }
    if (match) results.push(i)
  }

  return results
}

// ——— 工具栏 ———
// 复制全部 Hex 字符串 (例如: "48 65 6C 6C 6F...")
async function copyAllHex(): Promise<void> {
  if (byteArray.value.length === 0) return;

  // 将所有字节转为十六进制并用空格连接
  const hexString: string = Array.from(byteArray.value).map((b: number) => b.toString(16).toUpperCase().padStart(2, '0')).join(' ')

  try {
    await navigator.clipboard.writeText(hexString);
    console.log(`成功复制全部 ${byteArray.value.length} 字节的 Hex 数据`);
  } catch (err: unknown) {
    console.error("复制失败:", err);
  }
}

// 复制全部文本 (处理不可见字符为 '.')
async function copyAllText(): Promise<void> {
  if (byteArray.value.length === 0) return;

  // 逻辑：如果是可打印字符则保留，否则转为 '.'
  const text: string = Array.from(byteArray.value)
      .map((b: number) =>
          (b >= 0x20 && b < 0x7f)
              ? String.fromCharCode(b)
              : '.'
      )
      .join('');

  try {
    await navigator.clipboard.writeText(text);
    console.log("成功复制全部解析后的文本");
  } catch (err: unknown) {
    console.error("复制失败:", err);
  }
}

// 如果你需要“原始”文本（包含换行等，不转成点）
async function copyAllRawText(): Promise<void> {
  if (byteArray.value.length === 0) return;

  try {
    // 1. 直接将 Array 包装成 Uint8Array (这是二进制数据的标准视图)
    const uint8: Uint8Array = new Uint8Array(byteArray.value);

    // 2. 使用 TextDecoder 整体解码
    const decoder: TextDecoder = new TextDecoder('utf-8', { fatal: false, ignoreBOM: true });
    const fullText: string = decoder.decode(uint8);

    // 3. 写入剪切板
    await navigator.clipboard.writeText(fullText);

    // 可选：给用户一个简单的提示
    console.log("文本已成功解码并复制到剪切板");
  } catch (err: unknown) {
    console.error("整体解码失败:", err);
    // 万一失败，回退到最基础的单字节转换（虽然会有乱码，但保证有东西输出）
    const fallback: string = Array.from(byteArray.value).map((b: number) => b.toString(16).toUpperCase().padStart(2, '0')).join(' ');
    await navigator.clipboard.writeText(fallback);
  }
}


// 复制十六进制字符串 (例如: "48 45 4C 4C 4F")
async function copyHex(): Promise<void> {
  const start: number = Math.min(selectionStart.value, selectionEnd.value);
  const end: number = Math.max(selectionStart.value, selectionEnd.value);
  if (start === -1) return;

  const targets: Uint8Array = byteArray.value.slice(start, end + 1);
  const hexString: string = Array.from(targets).map((b: number) => byteToHex(b)).join(' ');
  await navigator.clipboard.writeText(hexString);
}


// 复制原始文本 (例如: "HELLO")
async function copyRawText(): Promise<void> {
  const indices: number[] = selectedIndices.value;
  if (indices.length === 0) return;

  // 将字节数组转为字符串
  const bytes: Uint8Array = new Uint8Array(indices.map((idx: number) => byteArray.value[idx]));
  const text: string = new TextDecoder().decode(bytes);

  await navigator.clipboard.writeText(text);
}
function copyHexA(): void {
  // 仅复制选中的那一个，或者如果有选区则复制选区（当前代码仅支持单选）
  if (selectionStart.value >= 0) {
    const hex: string = byteToHex(byteArray.value[selectionStart.value]);
    navigator.clipboard.writeText(hex);
  } else {
    // 复制全部则不带多余换行
    const hex: string = Array.from(byteArray.value).map(byteToHex).join(' ');
    navigator.clipboard.writeText(hex);
  }
}

// HexEditor.vue
// 提供给父组件调用的“插入一个空字节”
function insertNullByte(): void {
  const target: number = selectionStart.value >= 0 ? selectionStart.value : byteArray.value.length;
  insertBytesAt(target, [0x00]);
}

function copyAscii(): void {
  const text: string = Array.from(byteArray.value)
      .map(byteToAscii)
      .join('');
  navigator.clipboard.writeText(text).catch(() => {})
}

// ——— 暴露给父组件 ———
defineExpose({
  getValue: (): string => {
    const src = byteArray.value
    const CHUNK = 8192
    const parts: string[] = []
    for (let i = 0; i < src.length; i += CHUNK) {
      const sub = src.subarray(i, Math.min(i + CHUNK, src.length))
      parts.push(String.fromCharCode.apply(null, sub as unknown as number[]))
    }
    return parts.join('')
  },
    getBytes: (): Uint8Array => byteArray.value.slice(),   // 新增：直接拿 Uint8Array
    insertText: (text: string): void => {
  const bytes: Uint8Array = new TextEncoder().encode(text)  // 直接得到 Uint8Array
  insertBytesAt(selectionStart.value >= 0 ? selectionStart.value : byteArray.value.length, bytes)
},
copyHex,       // 暴露给父组件：复制 Hex
    copyRawText,   // 暴露给父组件：复制文本
    onDeleteKey,   // 暴露给父组件：执行删除
    insertNullByte,
    setValue: (v: string): void => {
  parseRaw(v)
  modifiedOffsets.value = new Set()
  selectionStart.value  = -1
  editing.value.active  = false
},
})

// ——— 容器高度监听 ———
let ro: ResizeObserver | null = null
onMounted(() => {
  if (hexWrapRef.value) {
    wrapHeight.value = hexWrapRef.value.clientHeight || 400
    ro = new ResizeObserver((entries: ResizeObserverEntry[]) => {
      wrapHeight.value = entries[0].contentRect.height || 400
    })
    ro.observe(hexWrapRef.value)
  }

  const handleClickOutside = (e: any): void => {
    // 1. 如果点击的是右键菜单内部，直接返回，不做任何操作
    if (e.target.closest('.hex-ctx-menu')) return;

    // 2. 隐藏菜单
    ctxMenu.value.show = false;

    // 3. 只有点击的不是 hex-view 容器内部时，才考虑清除选区
    // 这样右键点击菜单项时，selectionStart 就不会被重置
    if (!e.target.closest('.hex-view-wrap')) {
      // 如果你想点击空白处清空选中，可以在这里写
      // selectionStart.value = -1;
    }
  };

  document.addEventListener('click', handleClickOutside);
  // 增加对右键菜单点击的拦截，防止它触发下面的 click 事件
  window.addEventListener('mouseup', () => { isDragging.value = false; });

  // 点击外部关闭右键菜单
  /* document.addEventListener('click', (e) => {
     // 如果点击的不是菜单内部，才隐藏菜单
     if (!e.target.closest('.hex-ctx-menu')) {
       ctxMenu.value.show = false
     }
   })*/


})
onBeforeUnmount(() => {
  ro?.disconnect()
  if (changeTimer) { clearTimeout(changeTimer); changeTimer = null }
})
</script>

<style scoped>
.hex-editor-root {
  position: relative;
  display: flex;
  user-select: none;
  flex-direction: column;
  height: 100%;
  background: #0d1117;
  color: #c9d1d9;
  font-family: 'JetBrains Mono', 'Cascadia Code', 'Fira Code', 'Consolas', monospace;
  font-size: 12px;
  border-radius: 4px;
  overflow: hidden;
}

/* 工具栏 */
.hex-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 10px;
  background: #161b22;
  border-bottom: 1px solid #30363d;
  flex-shrink: 0;
  user-select: none;
}
/* 正确的选中样式 */
.hex-cell.selected {
  background-color: #264f78 !important; /* 确保感叹号前有空格 */
  color: #fff;
}

.hex-info { font-size: 11px; color: #8b949e; }
.hex-toolbar-right { display: flex; gap: 4px; }
.hex-btn {
  display: inline-flex; align-items: center; gap: 4px;
  padding: 2px 8px; border: 1px solid #30363d;
  border-radius: 4px; background: transparent; color: #8b949e;
  font-size: 11px; font-family: inherit; cursor: pointer;
  transition: all 0.15s;
}
.hex-btn:hover { background: #21262d; color: #c9d1d9; border-color: #8b949e; }

/* 列标题 */
.hex-header {
  display: flex;
  align-items: center;
  padding: 3px 8px;
  background: #161b22;
  border-bottom: 1px solid #30363d;
  flex-shrink: 0;
  user-select: none;
}
.hex-header-cell {
  display: inline-block;
  width: 22px;
  text-align: center;
  color: #388bfd;
  font-size: 11px;
}
.hex-header-mid { margin-left: 10px; }
.hex-gap-header { display: inline-block; width: 10px; }

/* 主滚动区 */
.hex-view-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
  position: relative;
  outline: none;
  background: #0d1117;
}
.hex-view-wrap:focus { outline: none; }

/* 每行 */
.hex-row {
  display: flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  white-space: nowrap;
}
.hex-row:hover { background: #161b22; }
.hex-row-alt { background: rgba(255,255,255,0.015); }
.hex-row-alt:hover { background: #161b22; }

/* 偏移列 */
.hex-offset-col {
  min-width: 80px;
  flex-shrink: 0;
  color: #6e7681;
  font-size: 11px;
  padding-right: 12px;
  letter-spacing: 0.5px;
  user-select: none;
}
.hex-offset-text { color: #58a6ff; }
.hex-cell-search-hit {
  background-color: rgba(255, 255, 0, 0.3); /* 淡淡的黄色背景 */
  border: 1px solid #e3b341;
  box-sizing: border-box;
}

/* hex字节列 */
.hex-bytes-col {
  display: flex;
  align-items: center;
  min-width: 396px;
  flex-shrink: 0;
}
.hex-gap { display: inline-block; width: 10px; flex-shrink: 0; }

/* 单个字节格 */
.hex-cell {
  display: inline-block;
  width: 22px;
  text-align: center;
  cursor: pointer;
  border-radius: 2px;
  color: #c9d1d9;
  transition: background 0.1s;
  flex-shrink: 0;
}
.hex-cell:hover             { background: #21262d; }
.hex-cell-sel               {
  background-color: #388bfd !important;
  color: #ffffff !important;
}
.hex-cell-mod               { color: #f97316 !important; }
.hex-cell-null              { color: #3d444d; }
.hex-cell-printable         { color: #7ee787; }
.hex-cell-ctrl              { color: #f85149; }
.hex-cell-high              { color: #d2a8ff; }
.hex-cell-pad               { color: transparent; cursor: default; }

/* ASCII列 */
.hex-ascii-col {
  display: flex;
  align-items: center;
  padding-left: 12px;
  flex-shrink: 0;
}
.hex-ascii-col-header { padding-left: 12px; color: #388bfd; font-size: 11px; }
.hex-ascii-sep   { color: #30363d; user-select: none; }
.hex-ascii-char  { display: inline-block; width: 9px; text-align: center; cursor: pointer; color: #8b949e; }
.hex-ascii-char:hover { background: #21262d; border-radius: 2px; color: #c9d1d9; }
.hex-ascii-sel   {
  background-color: #388bfd;
  color: #fff;
}
.hex-ascii-mod   { color: #f97316; }
.hex-ascii-pad   { cursor: default; color: transparent; }

/* 浮动编辑框 */
.hex-edit-input {
  position: absolute;
  z-index: 200;
  user-select: text;
  background: #1f6feb;
  border: 2px solid #58a6ff;
  border-radius: 3px;
  color: #ffffff;
  font-family: inherit;
  font-size: 12px;
  font-weight: bold;
  text-align: center;
  text-transform: uppercase;
  outline: none;
  padding: 0;
  letter-spacing: 1px;
  box-shadow: 0 0 8px rgba(56, 139, 253, 0.6);
}

/* 右键菜单 */
.hex-ctx-menu {
  position: fixed;
  z-index: 1000;
  background: #161b22;
  border: 1px solid #30363d;
  border-radius: 6px;
  padding: 4px 0;
  min-width: 180px;
  box-shadow: 0 8px 24px rgba(0,0,0,0.5);
}
.hex-ctx-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 14px;
  cursor: pointer;
  font-size: 12px;
  color: #c9d1d9;
  transition: background 0.1s;
}
.hex-ctx-item:hover { background: #21262d; }
.hex-ctx-sep { height: 1px; background: #30363d; margin: 3px 0; }

/* 状态栏 */
.hex-statusbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 10px;
  background: #161b22;
  border-top: 1px solid #30363d;
  font-size: 11px;
  color: #8b949e;
  flex-shrink: 0;
  user-select: none;
  min-height: 20px;
}

.hex-search-bar {
  position: absolute;
  top: 40px; /* 在工具栏下方 */
  right: 20px;
  z-index: 500;
  background: #161b22;
  border: 1px solid #30363d;
  border-radius: 6px;
  padding: 6px 10px;
  display: flex;
  align-items: center;
  gap: 10px;
  box-shadow: 0 4px 12px rgba(0,0,0,0.5);
  animation: slideIn 0.2s ease-out;
}

@keyframes slideIn {
  from { transform: translateY(-10px); opacity: 0; }
  to { transform: translateY(0); opacity: 1; }
}

.search-input-wrapper {
  display: flex;
  align-items: center;
  background: #0d1117;
  border: 1px solid #30363d;
  border-radius: 4px;
  padding: 2px 6px;
  color: #8b949e;
}

.search-input-wrapper input {
  background: transparent;
  border: none;
  color: #c9d1d9;
  font-family: inherit;
  font-size: 12px;
  outline: none;
  margin-left: 6px;
  width: 180px;
}

.search-btn {
  background: #21262d;
  border: 1px solid #30363d;
  color: #c9d1d9;
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 4px;
  cursor: pointer;
}

.search-btn:hover {
  background: #30363d;
}

.search-info {
  font-size: 11px;
  color: #58a6ff;
  min-width: 40px;
}

.hex-statusbar b { color: #58a6ff; }
.hex-statusbar-hint { color: #3d444d; }
.hex-statusbar-right { color: #f97316; }

/* 滚动条样式 */
.hex-view-wrap::-webkit-scrollbar { width: 8px; height: 8px; }
.hex-view-wrap::-webkit-scrollbar-track { background: #0d1117; }
.hex-view-wrap::-webkit-scrollbar-thumb { background: #30363d; border-radius: 4px; }
.hex-view-wrap::-webkit-scrollbar-thumb:hover { background: #484f58; }
</style>