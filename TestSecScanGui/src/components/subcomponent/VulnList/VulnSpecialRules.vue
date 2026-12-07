<template>
  <div class="vsr-root">
    <!-- 顶部标题栏 -->
    <div class="vsr-header">
      <div class="vsr-title">
        <svg class="vsr-title-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/></svg>
        <span>{{ $t('VulnSpecial.Title') }}</span>
      </div>
      <div class="vsr-stats">
        <span class="vsr-stat">{{ $t('VulnSpecial.RuleCount', { n: rows.length }) }}</span>
        <span class="vsr-dot">·</span>
        <span class="vsr-stat">{{ $t('VulnSpecial.ColumnCount', { n: specialColumns.length }) }}</span>
      </div>
    </div>

    <!-- 输入区 -->
    <div class="vsr-input-panel">
      <div class="vsr-input-label">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 7h16M4 12h16M4 17h10"/></svg>
        {{ $t('VulnSpecial.Label.RuleText') }}<code v-pre>{{key}}</code>:<code v-pre>{{value}}</code> {{ $t('VulnSpecial.Label.CommaSeparated') }}
      </div>
      <textarea v-model="specialInput" class="vsr-input" rows="3" spellcheck="false"
                :placeholder="specialPlaceholder" />
      <div class="vsr-input-tips">
        {{ $t('VulnSpecial.Label.ValueEscape') }}<b>\r</b>{{ $t('VulnSpecial.Label.CarriageReturnEq') }} <b>\n</b>{{ $t('VulnSpecial.Label.NewlineEq') }} <b>0x2C</b>{{ $t('VulnSpecial.Label.CommaHexHint') }}
        {{ $t('VulnSpecial.Label.PathScanTplEditable') }}<b>PathScanTplId</b>{{ $t('VulnSpecial.Hint.PathScanTplId') }}
      </div>
    </div>

    <!-- 工具栏 -->
    <div class="vsr-toolbar">
      <button type="button" class="vsr-btn vsr-btn-primary" @click="specialParseInput" :title="$t('VulnSpecial.Action.ParseToTable')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>{{ $t('VulnSpecial.Action.ParseToTable') }}
      </button>
      <button type="button" class="vsr-btn" @click="specialAddRow" :title="$t('VulnSpecial.Action.AppendRow')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>{{ $t('VulnSpecial.Action.AddRow') }}
      </button>
      <button type="button" class="vsr-btn vsr-btn-danger" @click="specialDeleteSelected" :title="$t('VulnSpecial.Action.DeleteSelectedRows')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('common.deleteSelected') }}
      </button>
      <button type="button" class="vsr-btn" @click="specialGenerateInput" :title="$t('VulnSpecial.Action.GenerateFromSelected')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2v6h-6"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M3 22v-6h6"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/></svg>{{ $t('VulnSpecial.Action.GenerateFromSelected') }}
      </button>
      <button type="button" class="vsr-btn" @click="specialClear" :title="$t('VulnSpecial.Action.ClearAllRules')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('common.clear') }}
      </button>
      <div class="vsr-toolbar-hint">{{ $t('VulnSpecial.Hint.DragOrRightClick') }}</div>
    </div>

    <!-- 分页（2026-09-20 移到表格**上方**）：表格要铺满剩余高度，分页在下方会把表格底边顶离容器；
         放在工具栏与表格之间，表格就能一直延伸到面板底部。 -->
    <div v-if="rows.length > specialPageSize" class="vsr-pagination">
      <button type="button" class="vsr-page-btn" :disabled="specialPage <= 0" @click="specialPage--">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="15 18 9 12 15 6"/></svg>
      </button>
      <span class="vsr-page-info">{{ specialPage + 1 }} / {{ specialPageCount }}</span>
      <button type="button" class="vsr-page-btn" :disabled="specialPage >= specialPageCount - 1" @click="specialPage++">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
      </button>
      <span class="vsr-page-total">{{ $t('VulnSpecial.Page.TotalRows', { n: rows.length }) }}</span>
    </div>

    <!-- 表格：铺满剩余高度（flex:1 + min-height:0），列宽由 specialRuleColumns 按内容自动分配 -->
    <div class="vsr-table-wrap" ref="tableWrapEl" @contextmenu.prevent="showContextMenu($event, -1)">
      <table v-if="rows.length > 0" class="vsr-table" :style="{ width: tableWidth + 'px' }">
        <colgroup>
          <col :style="{ width: (colWidths.__check__ || 34) + 'px' }" />
          <col v-for="col in specialColumns" :key="col" :style="{ width: (colWidths[col] || 120) + 'px' }" />
          <col :style="{ width: (colWidths.__action__ || 52) + 'px' }" />
        </colgroup>
        <thead>
          <tr>
            <th class="vsr-th vsr-th-check">
              <input type="checkbox" class="vsr-check" :checked="specialAllSelected" @change="specialToggleAll" />
            </th>
            <th v-for="col in specialColumns" :key="col" class="vsr-th" :class="{ 'vsr-th-keyword': col === 'keyword' }">
              <span class="vsr-th-text">{{ col }}</span>
              <span class="vsr-th-resize" @mousedown.prevent="startResize(col, $event)"></span>
            </th>
            <th class="vsr-th vsr-th-action">{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, ridx) in specialPageRows" :key="ridx"
              class="vsr-tr"
              :class="{ 'vsr-tr-selected': specialSelected.has(specialPage * specialPageSize + Number(ridx)) }"
              @click="specialToggleRow(specialPage * specialPageSize + Number(ridx))"
              @contextmenu.prevent.stop="showContextMenu($event, specialPage * specialPageSize + Number(ridx))">
            <td class="vsr-td vsr-td-check">
              <input type="checkbox" class="vsr-check" :checked="specialSelected.has(specialPage * specialPageSize + Number(ridx))"
                     @click.stop="specialToggleRow(specialPage * specialPageSize + Number(ridx))" />
            </td>
            <td v-for="col in specialColumns" :key="col" class="vsr-td" :title="String(row[col] || '')">
              <!-- 多值规则（关键字/正则按换行分隔）：必须用 textarea 才能显示并保留换行。
                   用 <input> 时浏览器会吞掉 \n，单元格看起来是一串粘连文本，且一旦编辑就把
                   多个关键字合并成一个 —— 导入 106 条敏感信息规则后这类单元格有上百个 -->
              <textarea v-if="isEditableSpecialCol(col, row) && String(row[col] || '').includes('\n')"
                        class="vsr-cell-input vsr-cell-multiline" :value="row[col] || ''" rows="2"
                        :placeholder="col === 'PathScanTplId' ? $t('VulnSpecial.Ph.PathScanTplId') : ''"
                        @click.stop
                        @input="row[col] = ($event.target as HTMLTextAreaElement).value"></textarea>
              <input v-else-if="isEditableSpecialCol(col, row)"
                     class="vsr-cell-input" :value="row[col] || ''"
                     :placeholder="col === 'PathScanTplId' ? $t('VulnSpecial.Ph.PathScanTplId') : ''"
                     :title="col === 'PathScanTplId' ? $t('VulnSpecial.Ph.PathScanTplIdHint') : ''"
                     @click.stop
                     @input="row[col] = ($event.target as HTMLInputElement).value" />
              <span v-else class="vsr-cell-text">{{ row[col] || '' }}</span>
            </td>
            <td class="vsr-td vsr-td-action">
              <button type="button" class="vsr-del-btn" :title="$t('VulnSpecial.Action.DeleteRow')" @click.stop="specialRemoveRow(specialPage * specialPageSize + Number(ridx))">
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <div v-else class="vsr-empty">
        <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#cbd5e1" stroke-width="1.5"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        <p>{{ $t('VulnSpecial.Empty.NoRules') }}</p>
      </div>
    </div>

    <!-- 右键菜单 -->
    <div v-if="ctxMenu.visible" v-ctx-fit class="vsr-ctx" :style="{ left: ctxMenu.x + 'px', top: ctxMenu.y + 'px' }">
      <div class="vsr-ctx-item" @click="ctxAddRow">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>{{ $t('VulnSpecial.Action.AddRow') }}
      </div>
      <div v-if="ctxMenu.rowIdx >= 0" class="vsr-ctx-item" @click="ctxDuplicateRow">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>{{ $t('VulnSpecial.Action.CopyRow') }}
      </div>
      <div v-if="ctxMenu.rowIdx >= 0" class="vsr-ctx-item vsr-ctx-danger" @click="ctxDeleteRow">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('VulnSpecial.Action.DeleteRow') }}
      </div>
      <div v-if="ctxMenu.rowIdx >= 0" class="vsr-ctx-divider"></div>
      <div class="vsr-ctx-item" @click="ctxDeleteSelected">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/></svg>{{ $t('VulnSpecial.Action.DeleteSelectedRows') }}
      </div>
      <div class="vsr-ctx-item" @click="ctxGenerateInput">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 2v6h-6"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M3 22v-6h6"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/></svg>{{ $t('VulnSpecial.Action.GenerateFromSelected') }}
      </div>
      <div class="vsr-ctx-divider"></div>
      <div v-if="ctxMenu.rowIdx >= 0" class="vsr-ctx-item" @click="ctxCopyRowText">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>{{ $t('VulnSpecial.Action.CopyRowText') }}
      </div>
      <div class="vsr-ctx-item" @click="ctxParseInput">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>{{ $t('VulnSpecial.Action.ParseInput') }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import {
  rebalanceColumnWidths,
  totalWidth,
  COL_MIN_WIDTH,
} from '@/components/js/utils/specialRuleColumns'

const { t } = useI18n()
const props = withDefaults(defineProps<{
  VulnConf?: any
  currentIndex?: number
}>(), {
  VulnConf: () => ({ MatchRules: [] }),
  currentIndex: 0
})

// 专项规则挂在当前匹配规则上（无匹配规则时自动创建一条）
const rule = computed<any>(() => {
  const list = props.VulnConf?.MatchRules || []
  if (list.length === 0) {
    const nr = { MatchType: 'text', ResponseIndex: -100, Target: 'body', Condition: 'contains', Content: '', Logic: 'and', SpecialRules: [] }
    props.VulnConf.MatchRules = [nr]
    return nr
  }
  return list[props.currentIndex] || list[0]
})

// 当前规则的专项规则数组
const rows = computed<any[]>(() => rule.value?.SpecialRules || [])

// ============================================================
// 值转义 / 解析 / 序列化（{{key}}:{{value}} 逗号分隔）
// ============================================================
function decodeSpecialValue(v: string): string {
  let out = ''
  for (let i = 0; i < v.length; i++) {
    const ch = v[i]
    if (ch === '\\' && i + 1 < v.length && (v[i + 1] === 'r' || v[i + 1] === 'n')) {
      out += v[i + 1] === 'r' ? '\r' : '\n'
      i++
      continue
    }
    if (ch === '0' && v[i + 1] === 'x') {
      let j = i + 2
      let hex = ''
      while (j < v.length && /[0-9a-fA-F]/.test(v[j])) { hex += v[j]; j++ }
      if (hex.length > 0) {
        for (let k = 0; k + 1 < hex.length; k += 2) {
          out += String.fromCharCode(parseInt(hex.substr(k, 2), 16))
        }
        i = j - 1
        continue
      }
    }
    out += ch
  }
  return out
}

function encodeSpecialValue(v: string): string {
  let out = ''
  for (let i = 0; i < v.length; i++) {
    const code = v.charCodeAt(i)
    if (v[i] === '\r') out += '\\r'
    else if (v[i] === '\n') out += '\\n'
    else if (v[i] === ',') out += '0x2C'
    else if (code < 32 || code > 126) out += '0x' + code.toString(16).padStart(2, '0').toUpperCase()
    else out += v[i]
  }
  return out
}

function parseSpecialLine(line: string): Record<string, string> {
  const row: Record<string, string> = {}
  for (const token of line.split(',')) {
    const m = token.match(/^\{\{([^}]+)\}\}:\{\{(.*)\}\}$/)
    if (m) row[m[1].trim()] = decodeSpecialValue(m[2])
  }
  return row
}
function parseSpecialText(text: string): Record<string, string>[] {
  return text.split(/\r?\n/).filter((l: string) => l.trim() !== '').map(parseSpecialLine)
}
function serializeSpecialRow(row: Record<string, string>): string {
  return Object.entries(row).map(([k, v]) => `{{${k}}}:{{${encodeSpecialValue(v)}}}`).join(',')
}

// ============================================================
// 表格列 / 分页 / 选中
// ============================================================
const specialInput = ref<string>('')
const specialSelected = ref<Set<number>>(new Set())
const specialPage = ref(0)
const specialPageSize = 8
// 输入框占位文本（用 ref 避免 Vue 模板把 {{}} 当插值解析）
const specialPlaceholder = '{{match}}:{{keyword}},{{location}}:{{body}},{{keyword}}:{{pass\\nemail}}'
// requireValue（2026-10-20）：敏感信息规则的"值级闸门"——关键字必须带非占位符取值才算命中。
// 校验/消费都在扫描节点（scanVuln/privilegeVulnSensitive.go），这里只让它按顺序显示、可编辑；
// 表格是通用键值编辑器（整份 map 往返），未知键本来也不会丢，列进顺序表只是别让它排到最后。
const specialKeyOrder = ['match', 'location', 'keyword', 'describe', 'isImportant', 'type', 'isOpen', 'requireValue', 'accuracy', 'PathScanTplId', 'remark']
let specialSuppress = false

// 可直接在表格里改值的列（2026-09-17 扩展）：
//   - keyword：敏感信息关键字（既有）
//   - PathScanTplId：目录扫描探测（vuln-000016）绑定的目录扫描模版编号
//     （对应「目录扫描>模版配置」列表里的 ID；编号跨语言稳定，模版名会随语言变化，故绑编号）
//   - exclude：命中后的排除条件（正则，如邮箱规则排除 .js/.png 结尾），节点侧仅对 regular 命中生效
const SPECIAL_EDITABLE_COLS = ['keyword', 'PathScanTplId', 'exclude']

// isEditableSpecialCol 某一行的某列是否可内联编辑
function isEditableSpecialCol(col: string, row: any): boolean {
  if (col === 'keyword') return (row?.match || 'keyword') === 'keyword'
  return SPECIAL_EDITABLE_COLS.includes(col)
}

// 列 = 实际出现的键并集（规范顺序优先，未出现的键不显示）
const specialColumns = computed(() => {
  const present = new Set<string>()
  for (const row of rows.value) for (const k of Object.keys(row)) present.add(k)
  const keys: string[] = []
  const seen = new Set<string>()
  for (const k of specialKeyOrder) if (present.has(k) && !seen.has(k)) { seen.add(k); keys.push(k) }
  for (const row of rows.value) for (const k of Object.keys(row)) if (!seen.has(k)) { seen.add(k); keys.push(k) }
  return keys
})

const specialPageCount = computed(() => Math.max(1, Math.ceil(rows.value.length / specialPageSize)))
const specialPageRows = computed(() => rows.value.slice(specialPage.value * specialPageSize, (specialPage.value + 1) * specialPageSize))
const specialAllSelected = computed(() => rows.value.length > 0 && specialSelected.value.size === rows.value.length)

// ============================================================
// 表格操作
// ============================================================
function specialParseInput() {
  const parsed = parseSpecialText(specialInput.value)
  specialSuppress = true
  rule.value.SpecialRules = parsed
  specialSelected.value = new Set()
  specialPage.value = 0
  specialSuppress = false
  specialInput.value = parsed.map(serializeSpecialRow).join('\n')
}
function specialAddRow() {
  if (!rule.value) return
  if (!rule.value.SpecialRules) rule.value.SpecialRules = []
  rule.value.SpecialRules.push({ match: 'keyword', location: 'body', keyword: '' })
  specialSelected.value = new Set()
  specialPage.value = specialPageCount.value - 1
}
function specialRemoveRow(idx: number) {
  if (!rule.value?.SpecialRules) return
  rule.value.SpecialRules.splice(idx, 1)
  specialSelected.value = new Set()
}
function specialDuplicateRow(idx: number) {
  if (!rule.value?.SpecialRules || idx < 0 || idx >= rows.value.length) return
  const copy = { ...rows.value[idx] }
  rule.value.SpecialRules.splice(idx + 1, 0, copy)
  specialSelected.value = new Set([idx + 1])
}
function specialDeleteSelected() {
  if (!rule.value?.SpecialRules) return
  const s = new Set(specialSelected.value)
  rule.value.SpecialRules = rule.value.SpecialRules.filter((_: any, i: number) => !s.has(i))
  specialSelected.value = new Set()
}
function specialGenerateInput() {
  const list = rows.value.filter((_: any, i: number) => specialSelected.value.has(i))
  const src = list.length > 0 ? list : rows.value
  specialInput.value = src.map(serializeSpecialRow).join('\n')
}
function specialToggleRow(idx: number) {
  const s = new Set(specialSelected.value)
  if (s.has(idx)) s.delete(idx); else s.add(idx)
  specialSelected.value = s
}
function specialToggleAll(e: Event) {
  specialSelected.value = (e.target as HTMLInputElement).checked
    ? new Set(rows.value.map((_: any, i: number) => i))
    : new Set()
}
function specialClear() {
  if (!rule.value) return
  rule.value.SpecialRules = []
  specialInput.value = ''
  specialSelected.value = new Set()
  specialPage.value = 0
}

// ============================================================
// 表头列宽：按内容自动分配 + 用户拖动覆盖
// ============================================================
// 需求原文：「表列的宽度最好做成可以调整的，然后表格里面的内容有些列的文字很长，但是宽度很窄，
// 这个默认可以自动适应吗，或者取几行数据算百分比所占的宽度」。
//
// 三条口径（估算逻辑在 js/utils/specialRuleColumns.ts，纯函数、有单测）：
//   ① 采样前 SAMPLE_ROWS 行（不是全量：106 条规则全量测量每帧都跑不划算，且列宽对
//      "第 100 行更长"不敏感，用户还能手动拖）；
//   ② 按内容占比把**容器可用宽度**分给各列 → 表格铺满，且长文本列拿更大份额；
//   ③ 夹在 [COL_MIN_WIDTH, COL_MAX_WIDTH] → 超长正则不会把其余列挤到不可读（宁可横向滚动）。
//
// 拖动过的那一列记入 colOverrides，**后续自动重算不会覆盖它**（见 rebalanceColumnWidths）：
// 否则用户拖完再改窗口大小，列宽会自己跳回去。
const FIXED_CHECK_W = 34
const FIXED_ACTION_W = 52

const tableWrapEl = ref<HTMLElement | null>(null)
// 用户拖动过的列宽（显式意图，优先级高于自动分配）
const colOverrides = ref<Record<string, number>>({})
// 表格容器可用宽度（ResizeObserver 维护）
const wrapWidth = ref<number>(0)
let resizing: { col: string; startX: number; startW: number } | null = null

// 自动列宽：可用宽度 = 容器宽 - 复选框列 - 操作列 - 边框余量
// 拖动过的列取用户值，其余列用**剩下的宽度**重新按内容比例分配（rebalanceColumnWidths）——
// 这样"把一列拖窄"会让空间真的让给邻列，而不是被 table-layout:fixed 按比例摊回来。
const colWidths = computed<Record<string, number>>(() => {
  const avail = wrapWidth.value > 0
    ? wrapWidth.value - FIXED_CHECK_W - FIXED_ACTION_W - 2
    : 0
  return {
    __check__: FIXED_CHECK_W,
    __action__: FIXED_ACTION_W,
    ...rebalanceColumnWidths(rows.value, specialColumns.value, avail, colOverrides.value),
  }
})

// 表格实际渲染宽度：不足容器宽时补足到容器宽（表格铺满，右侧不留白）；
// 各列之和超过容器宽时用真实和（横向滚动，不压缩任何列）
const tableWidth = computed<number>(() => {
  const sum = totalWidth(colWidths.value, [...specialColumns.value, '__check__', '__action__'])
  return wrapWidth.value > 0 ? Math.max(sum, wrapWidth.value) : sum
})

// 容器尺寸变化时重算自动列宽（面板拖拽分栏、窗口缩放、切 tab 都会触发）
function measureWrap(): void {
  const el = tableWrapEl.value
  if (!el) return
  const w = el.clientWidth
  if (w > 0 && w !== wrapWidth.value) wrapWidth.value = w
}
let wrapObs: ResizeObserver | null = null

function startResize(col: string, e: MouseEvent) {
  resizing = { col, startX: e.clientX, startW: colWidths.value[col] || COL_MIN_WIDTH }
  document.addEventListener('mousemove', onResize)
  document.addEventListener('mouseup', endResize)
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  e.stopPropagation()
}
function onResize(e: MouseEvent) {
  if (!resizing) return
  const delta = e.clientX - resizing.startX
  const w = Math.max(COL_MIN_WIDTH, Math.round(resizing.startW + delta))
  // 只记进 colOverrides（colWidths 是 computed，由它推导）：
  // 这样拖动值不会被后续自动重算算回去，其余列也会自动用"剩下的宽度"重新分配
  colOverrides.value = { ...colOverrides.value, [resizing.col]: w }
}
function endResize() {
  resizing = null
  document.removeEventListener('mousemove', onResize)
  document.removeEventListener('mouseup', endResize)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
}

// ============================================================
// 右键菜单
// ============================================================
const ctxMenu = ref({ visible: false, x: 0, y: 0, rowIdx: -1 })

function showContextMenu(e: MouseEvent, rowIdx: number) {
  // 右键某行时若未选中则选中该行
  if (rowIdx >= 0 && !specialSelected.value.has(rowIdx)) {
    specialSelected.value = new Set([rowIdx])
  }
  ctxMenu.value = { visible: true, x: e.clientX, y: e.clientY, rowIdx }
}
function hideCtx() { ctxMenu.value.visible = false }

const ctxAddRow = () => { specialAddRow(); hideCtx() }
const ctxDuplicateRow = () => { specialDuplicateRow(ctxMenu.value.rowIdx); hideCtx() }
const ctxDeleteRow = () => { if (ctxMenu.value.rowIdx >= 0) specialRemoveRow(ctxMenu.value.rowIdx); hideCtx() }
const ctxDeleteSelected = () => { specialDeleteSelected(); hideCtx() }
const ctxGenerateInput = () => { specialGenerateInput(); hideCtx() }
const ctxParseInput = () => { specialParseInput(); hideCtx() }
function ctxCopyRowText() {
  const row = rows.value[ctxMenu.value.rowIdx]
  if (row) {
    const text = serializeSpecialRow(row)
    navigator.clipboard?.writeText(text).catch(() => {})
  }
  hideCtx()
}

// 切换规则时从 SpecialRules 初始化输入框；点击外部关闭右键菜单
watch(rule, (r: any) => {
  if (specialSuppress) return
  specialInput.value = (r?.SpecialRules || []).map(serializeSpecialRow).join('\n')
  specialSelected.value = new Set()
  specialPage.value = 0
  // 换了规则就丢弃上一份规则的拖动列宽：列集合可能完全不同，留着会让新表格
  // 用上"同名但语义不同"的旧宽度（如两条规则都有 keyword 列，但内容长度差很多）
  colOverrides.value = {}
}, { immediate: true })

onMounted(() => {
  document.addEventListener('click', hideCtx)
  // 首帧量一次容器宽（此时 ref 已挂载），之后交给 ResizeObserver 跟踪
  nextTick(measureWrap)
  if (typeof ResizeObserver !== 'undefined') {
    wrapObs = new ResizeObserver(() => measureWrap())
    if (tableWrapEl.value) wrapObs.observe(tableWrapEl.value)
  }
})
onUnmounted(() => {
  document.removeEventListener('click', hideCtx)
  document.removeEventListener('mousemove', onResize)
  document.removeEventListener('mouseup', endResize)
  wrapObs?.disconnect()
  wrapObs = null
})
</script>

<style scoped>
/* ============ 专项漏洞规则 - 现代风格 ============ */
.vsr-root {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 4px 2px;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'Inter', Roboto, sans-serif;
  /* 铺满父容器剩余高度：表格区（flex:1）才能一直延伸到面板底部 */
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

/* 标题栏 */
.vsr-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 2px 8px;
  border-bottom: 1px solid #eef2f7;
  flex-shrink: 0;
}
.vsr-title {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 14px;
  font-weight: 600;
  color: #1e293b;
}
.vsr-title-icon { color: #4a80f0; }
.vsr-stats { display: flex; align-items: center; gap: 6px; }
.vsr-stat { font-size: 11px; color: #94a3b8; }
.vsr-dot { color: #cbd5e1; }

/* 输入区 */
.vsr-input-panel {
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex-shrink: 0;
}
.vsr-input-label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #475569;
  font-weight: 500;
}
.vsr-input-label code {
  background: #eef2ff;
  color: #4f46e5;
  padding: 1px 4px;
  border-radius: 4px;
  font-size: 11px;
}
.vsr-input {
  width: 100%;
  box-sizing: border-box;
  min-height: 58px;
  resize: vertical;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  padding: 8px 10px;
  font-size: 12px;
  font-family: 'Cascadia Code', 'JetBrains Mono', Consolas, monospace;
  color: #1e293b;
  background: #fff;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.vsr-input:focus {
  outline: none;
  border-color: #4a80f0;
  box-shadow: 0 0 0 3px rgba(74, 128, 240, 0.12);
}
.vsr-input-tips { font-size: 11px; color: #94a3b8; }
.vsr-input-tips b {
  color: #64748b;
  background: #f1f5f9;
  padding: 0 3px;
  border-radius: 3px;
  font-weight: 600;
}

/* 工具栏 */
.vsr-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  flex-shrink: 0;
}
.vsr-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  background: #fff;
  color: #475569;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.15s;
}
.vsr-btn:hover { border-color: #4a80f0; color: #4a80f0; background: #f5f8ff; }
.vsr-btn-primary { color: #fff; background: #4a80f0; border-color: #4a80f0; }
.vsr-btn-primary:hover { background: #3b6fe0; border-color: #3b6fe0; color: #fff; }
.vsr-btn-danger { color: #dc3545; border-color: #f5b5b5; }
.vsr-btn-danger:hover { background: #dc3545; border-color: #dc3545; color: #fff; }
.vsr-toolbar-hint { margin-left: auto; font-size: 11px; color: #cbd5e1; }

/* 表格：铺满剩余高度
   （原先写死 max-height: 280px，表格只占面板上半部分、下面留一大片空白；
    改成 flex:1 + min-height:0 后由父容器高度决定，表头 sticky 依然生效，
    行数不足时也保持整块高度，不会因为内容少而塌缩。） */
.vsr-table-wrap {
  flex: 1;
  min-height: 120px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
  overflow: auto;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.04);
}
/* table-layout: fixed 保留（列宽由 colgroup 精确控制）；
   width 由 JS 按"内容占比 + 容器宽"算好后内联，故这里不再写 width:100%
   —— 100% 会让 colgroup 的 px 宽度被拉伸/压缩，拖动结果与自动结果都会失真。 */
.vsr-table { border-collapse: separate; border-spacing: 0; table-layout: fixed; }
.vsr-th {
  position: sticky;
  top: 0;
  z-index: 2;
  background: #f8fafc;
  border-bottom: 1px solid #e2e8f0;
  padding: 0;
  font-size: 11px;
  font-weight: 600;
  color: #475569;
  text-align: left;
  user-select: none;
}
.vsr-th-check { width: 34px; text-align: center; padding: 8px 0; }
.vsr-th-action { width: 52px; text-align: center; padding: 8px 0; }
.vsr-th-text {
  display: block;
  padding: 8px 10px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.vsr-th-keyword .vsr-th-text { color: #4f46e5; }
.vsr-th-resize {
  position: absolute;
  top: 0;
  right: 0;
  width: 5px;
  height: 100%;
  cursor: col-resize;
  z-index: 3;
}
.vsr-th-resize:hover { background: #4a80f0; opacity: 0.5; }
.vsr-tr { transition: background 0.1s; }
.vsr-tr:nth-child(even) { background: #fafbfc; }
.vsr-tr:hover { background: #f1f5ff; }
.vsr-tr-selected { background: #e8f0fe !important; }
.vsr-td {
  border-bottom: 1px solid #f1f5f9;
  padding: 4px 8px;
  font-size: 12px;
  color: #334155;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}
.vsr-td-check { text-align: center; }
.vsr-td-action { text-align: center; }
.vsr-check { cursor: pointer; accent-color: #4a80f0; }
.vsr-cell-input {
  width: calc(100% - 6px);
  box-sizing: border-box;
  border: 1px solid #e2e8f0;
  border-radius: 4px;
  padding: 2px 6px;
  font-size: 12px;
  font-family: Consolas, monospace;
  background: #fff;
}
.vsr-cell-input:focus { outline: none; border-color: #4a80f0; }
/* 多值单元格（关键字/正则按换行分隔）：保留换行、可纵向拖动，避免编辑时把多值合并 */
.vsr-cell-multiline {
  resize: vertical;
  line-height: 1.35;
  white-space: pre;
  overflow: auto;
  min-height: 34px;
}
.vsr-cell-text {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: middle;
}
.vsr-del-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: none;
  background: transparent;
  border-radius: 4px;
  color: #cbd5e1;
  cursor: pointer;
  transition: all 0.12s;
}
.vsr-del-btn:hover { background: #fef2f2; color: #dc3545; }

/* 空态：铺满表格区（表格区现在有整块高度，空态居中显示才不显得"内容塌了"） */
.vsr-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 28px 12px;
  min-height: 100%;
  box-sizing: border-box;
  color: #94a3b8;
}
.vsr-empty p { font-size: 12px; margin: 0; }

/* 分页（位于表格上方） */
.vsr-pagination {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  flex-shrink: 0;
}
.vsr-page-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  background: #fff;
  color: #64748b;
  cursor: pointer;
  transition: all 0.12s;
}
.vsr-page-btn:hover:not(:disabled) { border-color: #4a80f0; color: #4a80f0; }
.vsr-page-btn:disabled { opacity: 0.4; cursor: not-allowed; }
.vsr-page-info { font-size: 12px; color: #64748b; min-width: 48px; text-align: center; }
.vsr-page-total { font-size: 11px; color: #94a3b8; margin-left: 2px; }

/* 右键菜单 */
.vsr-ctx {
  position: fixed;
  z-index: 1000;
  min-width: 150px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.12);
  padding: 5px;
  animation: vsr-ctx-in 0.12s ease;
}
@keyframes vsr-ctx-in {
  from { opacity: 0; transform: translateY(-3px); }
  to { opacity: 1; transform: translateY(0); }
}
.vsr-ctx-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  font-size: 12px;
  color: #334155;
  border-radius: 5px;
  cursor: pointer;
  transition: background 0.1s;
}
.vsr-ctx-item:hover { background: #f1f5ff; color: #4a80f0; }
.vsr-ctx-item.vsr-ctx-danger { color: #dc3545; }
.vsr-ctx-item.vsr-ctx-danger:hover { background: #fef2f2; }
.vsr-ctx-divider { height: 1px; background: #f1f5f9; margin: 4px 6px; }
</style>
