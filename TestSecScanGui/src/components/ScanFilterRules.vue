<template>
  <div class="sf-page" @click="closeContextMenu">
    <!-- ===== 工具栏：总开关 + 新增 + 保存 ===== -->
    <div class="sf-toolbar">
      <label class="sf-switch" :title="$t('ScanFilter.Hint.MasterSwitch')">
        <input type="checkbox" v-model="configEnabled" />
        <span class="sf-switch-text">{{ $t('ScanFilter.MasterSwitch') }}</span>
      </label>

      <div class="sf-toolbar-spacer"></div>

      <span v-if="selectedIds.size > 0" class="sf-selected-hint">
        {{ $t('ScanFilter.Page.Selected', { n: selectedIds.size }) }}
        <button class="sf-clear-btn" @click.stop="clearSelection">
          {{ $t('ScanFilter.Page.ClearSelection') }}
        </button>
      </span>

      <button class="sf-btn" :disabled="saving" @click.stop="resetToBuiltin">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <polyline points="1 4 1 10 7 10"/>
          <path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/>
        </svg>
        {{ $t('ScanFilter.Action.ResetBuiltin') }}
      </button>

      <button class="sf-btn sf-btn-primary" @click.stop="openAddEditor">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
          <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
        </svg>
        {{ $t('ScanFilter.Action.Add') }}
      </button>

      <button class="sf-btn sf-btn-execute" :disabled="saving" @click.stop="saveRules">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
          <polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/>
        </svg>
        {{ saving ? $t('ScanFilter.Action.Saving') : $t('ScanFilter.Action.Save') }}
      </button>
    </div>

    <!-- ===== 说明条：这是扫描前门禁，命中的请求不会被发出 ===== -->
    <div class="sf-hint-bar">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>
      </svg>
      <span>{{ $t('ScanFilter.Hint.Gate') }}</span>
      <span class="sf-fingerprint">{{ $t('ScanFilter.Label.Fingerprint') }}: {{ rulesHash || '-' }}</span>
    </div>

    <!-- ===== 规则表格 ===== -->
    <div class="sf-table-wrapper">
      <table class="sf-table">
        <thead>
        <tr>
          <th class="sf-col-check">
            <input type="checkbox" :checked="allSelected" @change="handleSelectAll($event)" />
          </th>
          <!-- 列头由 COLUMNS 驱动：宽度可拖动（仅本次会话有效，见 startResize） -->
          <th
              v-for="col in COLUMNS"
              :key="col.key"
              :class="col.cls"
              :style="colStyle(col.key)"
          >
            {{ $t(col.label) }}
            <span
                class="sf-col-resizer"
                :title="$t('ScanFilter.Hint.ResizeColumn')"
                @mousedown.stop.prevent="startResize($event, col.key)"
                @click.stop
            ></span>
          </th>
        </tr>
        </thead>
        <tbody>
        <tr
            v-for="rule in rules"
            :key="rule.Id"
            :class="{ 'sf-row-selected': selectedIds.has(rule.Id), 'sf-row-disabled': !rule.Enabled }"
            @contextmenu.prevent="handleContextMenu($event, rule)"
            @dblclick="openEditEditor(rule)"
        >
          <td class="sf-col-check">
            <input type="checkbox" :checked="selectedIds.has(rule.Id)" @change="toggleRow(rule.Id)" />
          </td>
          <td class="sf-col-status">
            <span
                class="sf-badge"
                :class="rule.Enabled ? 'sf-badge-on' : 'sf-badge-off'"
                :title="$t('ScanFilter.Hint.ToggleStatus')"
                @click.stop="toggleRuleEnabled(rule)"
            >
              {{ rule.Enabled ? $t('ScanFilter.Status.Enabled') : $t('ScanFilter.Status.Disabled') }}
            </span>
          </td>
          <td class="sf-col-name" :title="ruleName(rule)">
            <span>{{ ruleName(rule) }}</span>
            <span v-if="rule.Builtin" class="sf-tag-builtin">{{ $t('ScanFilter.Label.Builtin') }}</span>
          </td>
          <!-- 来源：本地 / 云端 / 本地+云端（后者表示与云端归档完全一致） -->
          <td class="sf-col-source">
            <span
                v-for="b in sourceBadges(rule)"
                :key="b.cls"
                class="sf-src-badge"
                :class="b.cls"
                :title="b.title"
            >{{ b.text }}</span>
          </td>
          <td class="sf-col-category">{{ categoryText(rule.Category) }}</td>
          <td class="sf-col-target">{{ targetText(rule.Target) }}</td>
          <td class="sf-col-match">{{ matchTypeText(rule.MatchType) }}</td>
          <td class="sf-col-pattern" :title="rule.Pattern">
            <code>{{ rule.Pattern || $t('ScanFilter.Match.Multipart') }}</code>
          </td>
          <td class="sf-col-action">
            <span class="sf-badge" :class="rule.Action === 'skip' ? 'sf-badge-skip' : 'sf-badge-log'">
              {{ actionText(rule.Action) }}
            </span>
          </td>
          <td class="sf-col-remark" :title="rule.Remark">{{ rule.Remark }}</td>
        </tr>
        <tr v-if="rules.length === 0">
          <td colspan="10" class="sf-empty">{{ $t('ScanFilter.Empty.NoRules') }}</td>
        </tr>
        </tbody>
      </table>
    </div>

    <!-- ===== 右键菜单：启用 / 禁用 / 编辑 / 新增 / 删除 / 批量勾选 ===== -->
    <div
        v-if="showContextMenu"
        class="sf-context-menu"
        :style="{ top: contextMenuY + 'px', left: contextMenuX + 'px' }"
        @click.stop
        v-ctx-fit
    >
      <div class="sf-menu-item" @click="ctxEnable(true)">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.Enable') }}</span>
        <span v-if="batchCount > 1" class="sf-menu-badge">{{ batchCount }}</span>
      </div>
      <div class="sf-menu-item" @click="ctxEnable(false)">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.Disable') }}</span>
        <span v-if="batchCount > 1" class="sf-menu-badge">{{ batchCount }}</span>
      </div>
      <div class="sf-menu-divider"></div>
      <div class="sf-menu-item" @click="ctxEdit">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.Edit') }}</span>
      </div>
      <div class="sf-menu-item sf-menu-item--primary" @click="openAddEditor">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.Add') }}</span>
      </div>
      <div class="sf-menu-divider"></div>
      <!-- 分享到云端（规则市场）二级菜单 -->
      <div class="sf-menu-item sf-menu-item--submenu">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.ShareToCloud') }}</span>
        <span class="sf-menu-arrow">›</span>
        <div class="sf-submenu">
          <div class="sf-menu-item" @click.stop="ctxShareToCloud(false)">
            <span class="sf-menu-text">{{ $t('ScanFilter.Menu.ShareSelected', { n: selectedIds.size }) }}</span>
          </div>
          <div class="sf-menu-divider"></div>
          <div class="sf-menu-item" @click.stop="ctxShareToCloud(true)">
            <span class="sf-menu-text">{{ $t('ScanFilter.Menu.ShareAll') }}</span>
          </div>
        </div>
      </div>
      <!-- 一键拉取云端规则：强制同步云端归档 → 与本地按语义键合并（只增不删）→ 刷新来源列 -->
      <div
          class="sf-menu-item"
          :class="{ 'sf-menu-item--disabled': pulling }"
          @click="ctxPullCloud"
      >
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.PullCloud') }}</span>
        <span v-if="pulling" class="sf-menu-badge">{{ $t('ScanFilter.Alert.PullingShort') }}</span>
      </div>
      <div class="sf-menu-divider"></div>
      <div class="sf-menu-item" @click="ctxSelectAll">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.SelectAll') }}</span>
      </div>
      <div class="sf-menu-item" @click="ctxSelectNone">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.DeselectAll') }}</span>
      </div>
      <div class="sf-menu-divider"></div>
      <div class="sf-menu-item sf-menu-item--danger" @click="ctxDelete">
        <span class="sf-menu-text">{{ $t('ScanFilter.Menu.Delete') }}</span>
        <span v-if="batchCount > 1" class="sf-menu-badge sf-menu-badge-danger">{{ batchCount }}</span>
      </div>
    </div>

    <!-- ===== 新增/编辑规则弹窗 ===== -->
    <div v-if="editorVisible" class="sf-modal-mask" @click.self="editorVisible = false">
      <div class="sf-modal">
        <div class="sf-modal-header">
          <span>{{ editorMode === 'add' ? $t('ScanFilter.Editor.TitleAdd') : $t('ScanFilter.Editor.TitleEdit') }}</span>
          <!-- 编辑语言（2026-10-11）：清单与「关于 → 软件语言」同源（主进程 i18nList/i18nCurrent），
               默认选中当前软件语言并随其联动。中文=基准语言（存规则 Name）；
               其它语言存规则 I18n JSON（{"name":{"en":"…"}}），列表按当前软件语言显示。 -->
          <label class="sf-edit-lang">
            <span class="sf-edit-lang-label">{{ $t('common.language') }}</span>
            <select v-model="editLang" class="sf-form-select sf-edit-lang-select">
              <option v-for="l in editLangOptions" :key="l.code" :value="l.code">{{ l.label }}</option>
            </select>
          </label>
        </div>
        <div class="sf-modal-body">
          <div class="sf-form-row sf-edit-lang-hint">
            <span class="sf-form-tip">{{ $t('ScanFilter.Editor.LangHint') }}</span>
            <button
                v-if="!isBaseLang"
                class="sf-btn-link"
                :title="$t('ScanFilter.Editor.CopyFromBaseTip')"
                @click="copyNameFromBaseLang"
            >{{ $t('ScanFilter.Editor.CopyFromBase') }}</button>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Name') }}</label>
            <input
                class="sf-form-input"
                v-model="nameModel"
                :placeholder="namePlaceholder"
            />
            <span class="sf-lang-tag">{{ editLangLabel }}</span>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Category') }}</label>
            <!-- 以下四个下拉的选项文案是**字段值**，走 tl() 跟随「编辑语言」；
                 左侧字段标签是**界面文案**，走 $t() 跟随软件语言。两者刻意分开（见 tl 注释）。 -->
            <select class="sf-form-select" v-model="editorForm.Category">
              <option value="create">{{ tl('ScanFilter.Category.Create') }}</option>
              <option value="delete">{{ tl('ScanFilter.Category.Delete') }}</option>
              <option value="clear">{{ tl('ScanFilter.Category.Clear') }}</option>
              <option value="modify">{{ tl('ScanFilter.Category.Modify') }}</option>
              <option value="recycle">{{ tl('ScanFilter.Category.Recycle') }}</option>
              <option value="upload">{{ tl('ScanFilter.Category.Upload') }}</option>
              <option value="sql">{{ tl('ScanFilter.Category.SQL') }}</option>
              <option value="write">{{ tl('ScanFilter.Category.Write') }}</option>
              <option value="custom">{{ tl('ScanFilter.Category.Custom') }}</option>
            </select>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Target') }}</label>
            <select class="sf-form-select" v-model="editorForm.Target">
              <option value="url">{{ tl('ScanFilter.Target.Url') }}</option>
              <option value="body">{{ tl('ScanFilter.Target.Body') }}</option>
              <option value="header">{{ tl('ScanFilter.Target.Header') }}</option>
              <option value="method">{{ tl('ScanFilter.Target.Method') }}</option>
              <option value="response">{{ tl('ScanFilter.Target.Response') }}</option>
              <option value="responseheader">{{ tl('ScanFilter.Target.ResponseHeader') }}</option>
              <option value="any">{{ tl('ScanFilter.Target.Any') }}</option>
            </select>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.MatchType') }}</label>
            <select class="sf-form-select" v-model="editorForm.MatchType">
              <option value="contains">{{ tl('ScanFilter.Match.Contains') }}</option>
              <option value="regex">{{ tl('ScanFilter.Match.Regex') }}</option>
              <option value="prefix">{{ tl('ScanFilter.Match.Prefix') }}</option>
              <option value="suffix">{{ tl('ScanFilter.Match.Suffix') }}</option>
              <option value="equals">{{ tl('ScanFilter.Match.Equals') }}</option>
              <option value="multipart">{{ tl('ScanFilter.Match.Multipart') }}</option>
              <option value="link">{{ tl('ScanFilter.Match.Link') }}</option>
            </select>
          </div>
          <div class="sf-form-row sf-form-row-col">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Pattern') }}</label>
            <textarea
                class="sf-form-textarea"
                rows="4"
                v-model="editorForm.Pattern"
                :disabled="editorForm.MatchType === 'multipart'"
                :placeholder="editorForm.MatchType === 'multipart'
                  ? $t('ScanFilter.Editor.Ph.MultipartNoPattern')
                  : $t('ScanFilter.Editor.Ph.Pattern')"
            ></textarea>
            <span class="sf-form-tip">{{
              editorForm.MatchType === 'link'
                ? $t('ScanFilter.Editor.Tip.Link')
                : $t('ScanFilter.Editor.Tip.Pattern')
            }}</span>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Action') }}</label>
            <select class="sf-form-select" v-model="editorForm.Action">
              <option value="skip">{{ tl('ScanFilter.Action.Skip') }}</option>
              <option value="log">{{ tl('ScanFilter.Action.Log') }}</option>
            </select>
          </div>
          <div class="sf-form-row">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Enabled') }}</label>
            <label class="sf-checkbox-inline">
              <input type="checkbox" v-model="editorForm.Enabled" />
              <span>{{ $t('ScanFilter.Editor.Field.EnabledHint') }}</span>
            </label>
          </div>
          <div class="sf-form-row sf-form-row-col">
            <label class="sf-form-label">{{ $t('ScanFilter.Editor.Field.Remark') }}</label>
            <input class="sf-form-input" v-model="editorForm.Remark" :placeholder="$t('ScanFilter.Editor.Ph.Remark')" />
          </div>
        </div>
        <div class="sf-modal-footer">
          <button class="sf-btn" @click="editorVisible = false">{{ $t('common.cancel') }}</button>
          <button class="sf-btn sf-btn-primary" @click="applyEditor">{{ $t('common.confirm') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * ScanFilterRules.vue —— 全局扫描过滤规则（扫描前门禁）配置面板（2026-09-21 新增）
 *
 * 定位：内置插件配置 > 「全局扫描过滤规则」tab。规则以 JSON 保存在控制器
 * （CtlConfig/scanFilterRules.json），由控制器统一下发到扫描节点与 AiAgent；
 * 命中规则的请求【不会被发出】——这是扫描前的门禁，用于防止写操作/文件上传/SQL 类
 * 请求被大批量扫描，造成目标数据库出现大量测试脏数据。
 *
 * 交互约定（与任务列表 TaskList.vue 一致，用户无需重新学习）：
 *   - 表格 + 表头全选 + 行勾选；
 *   - 行右键菜单：启用/禁用/编辑/新增/删除/全选/取消全选（右键未选中行会自动选中该行）；
 *   - 双击行 = 编辑；
 *   - 状态徽章可直接点击切换启用/禁用。
 */
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { $alert } from '@/components/js/utils/alert'
import { eventBus } from '@/components/js/utils/eventBus'
import tcpBus from '@/components/js/utils/tcpBus'
import { safeParseMessage } from '@/components/js/tools'
import { ttIn } from '@/components/js/utils/i18nText'
// 只为"编辑语言"预载词表（i18nLoad + mergeLocaleMessage）——见 loadEditLanguages 的注释
import { i18n } from '@/i18n'
import {
  SF_BASE_LANG,
  SF_NAME_FIELD,
  filterRuleNameBlock,
  localizedFilterRuleName,
  parseFilterRuleI18n,
  serializeFilterRuleI18n,
  type ScanFilterI18nMap,
} from '@/components/js/utils/scanFilterI18n'

interface ScanFilterRule {
  Id: string
  NameKey: string
  Name: string
  Category: string
  Enabled: boolean
  Target: string
  MatchType: string
  Pattern: string
  Action: string
  Builtin: boolean
  Remark: string
  /** 多语言名称 JSON（`{"name":{"en":"…"}}`）；中文=基准语言存 Name（2026-10-11） */
  I18n: string
  /** 只读：云端归档存在同语义键规则（控制器回显时回填，不落盘） */
  Cloud: boolean
  /** 只读：且内容与云端完全一致（⇒ 来源列同时显示「本地、云端」） */
  CloudSame: boolean
}

const { t, locale } = useI18n()

const configEnabled = ref<boolean>(true)
const rules = ref<ScanFilterRule[]>([])
const rulesHash = ref<string>('')
const saving = ref<boolean>(false)

// ─── 列头与列宽拖动（2026-10-11）───────────────────────────────
// 表头由 COLUMNS 驱动（顺序必须与 tbody 的 <td> 顺序一致）：
// 拖动列分隔线改宽度，**仅本次会话有效**（不落盘，重开面板恢复默认；
// 面板是 v-if 懒挂载，切走页签即卸载 ⇒ 天然符合"不持久化"的约定）。
const COLUMNS: Array<{ key: string; label: string; cls: string }> = [
  { key: 'status', label: 'ScanFilter.Col.Status', cls: 'sf-col-status' },
  { key: 'name', label: 'ScanFilter.Col.Name', cls: 'sf-col-name' },
  { key: 'source', label: 'ScanFilter.Col.Source', cls: 'sf-col-source' },
  { key: 'category', label: 'ScanFilter.Col.Category', cls: 'sf-col-category' },
  { key: 'target', label: 'ScanFilter.Col.Target', cls: 'sf-col-target' },
  { key: 'match', label: 'ScanFilter.Col.MatchType', cls: 'sf-col-match' },
  { key: 'pattern', label: 'ScanFilter.Col.Pattern', cls: 'sf-col-pattern' },
  { key: 'action', label: 'ScanFilter.Col.Action', cls: 'sf-col-action' },
  { key: 'remark', label: 'ScanFilter.Col.Remark', cls: 'sf-col-remark' },
]

/** 用户拖过的列宽（px）。没拖过的列不设 width，沿用 CSS 默认（pattern 列自适应余宽）。 */
const colWidths = ref<Record<string, number>>({})
const MIN_COL_WIDTH = 48

function colStyle(key: string): Record<string, string> {
  const w = colWidths.value[key]
  return w ? { width: w + 'px' } : {}
}

/** 正在进行的拖动清理函数（卸载组件时必须解绑 window 监听，否则会泄漏并"追着鼠标改宽度"） */
let stopResize: (() => void) | null = null

/** 拖动列宽：以 mousedown 时的实际像素宽度为基准加位移，避免"未设 width 的列"跳变。 */
function startResize(ev: MouseEvent, key: string): void {
  const th = (ev.currentTarget as HTMLElement | null)?.closest('th') as HTMLElement | null
  if (!th) return
  stopResize?.() // 极端情况下（上一轮 mouseup 丢失）先收尾
  const startX = ev.clientX
  const startW = th.getBoundingClientRect().width

  const onMove = (e: MouseEvent): void => {
    const next = Math.max(MIN_COL_WIDTH, Math.round(startW + (e.clientX - startX)))
    colWidths.value = { ...colWidths.value, [key]: next }
  }
  const onUp = (): void => {
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    stopResize = null
  }
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none' // 拖动时不选中表头文字
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
  stopResize = onUp
}

// ─── 批量勾选 ──────────────────────────────────────────────
const selectedIds = ref<Set<string>>(new Set())
const allSelected = computed<boolean>(() => rules.value.length > 0 && selectedIds.value.size === rules.value.length)

function toggleRow(id: string): void {
  const next = new Set(selectedIds.value)
  next.has(id) ? next.delete(id) : next.add(id)
  selectedIds.value = next
}

function handleSelectAll(event: any): void {
  selectedIds.value = event.target.checked ? new Set(rules.value.map(r => r.Id)) : new Set()
}

function clearSelection(): void {
  selectedIds.value = new Set()
}

// ─── 右键菜单 ──────────────────────────────────────────────
const showContextMenu = ref<boolean>(false)
const contextMenuX = ref<number>(0)
const contextMenuY = ref<number>(0)
const contextMenuRule = ref<ScanFilterRule | null>(null)

/** 本次右键操作的作用对象数量：已勾选则批量，否则仅右键那一行 */
const batchCount = computed<number>(() => (selectedIds.value.size > 1 ? selectedIds.value.size : 1))

function handleContextMenu(event: MouseEvent, rule: ScanFilterRule): void {
  if (!selectedIds.value.has(rule.Id)) {
    selectedIds.value = new Set([rule.Id]) // 右键未选中行 → 自动只选中该行
  }
  contextMenuRule.value = rule
  contextMenuX.value = event.clientX
  contextMenuY.value = event.clientY
  showContextMenu.value = true
}

function closeContextMenu(): void {
  showContextMenu.value = false
}

/** 右键菜单作用的规则集合（批量优先，其次右键行） */
function targetRules(): ScanFilterRule[] {
  if (selectedIds.value.size > 1) {
    return rules.value.filter(r => selectedIds.value.has(r.Id))
  }
  const one = contextMenuRule.value
  return one ? [one] : []
}

function ctxEnable(enabled: boolean): void {
  const ids = new Set(targetRules().map(r => r.Id))
  rules.value.forEach(r => {
    if (ids.has(r.Id)) r.Enabled = enabled
  })
  closeContextMenu()
}

function ctxEdit(): void {
  const one = contextMenuRule.value
  closeContextMenu()
  if (one) openEditEditor(one)
}

function ctxDelete(): void {
  const ids = new Set(targetRules().map(r => r.Id))
  closeContextMenu()
  if (ids.size === 0) return
  rules.value = rules.value.filter(r => !ids.has(r.Id))
  selectedIds.value = new Set()
}

function ctxSelectAll(): void {
  selectedIds.value = new Set(rules.value.map(r => r.Id))
  closeContextMenu()
}

// ─── 分享到 TestSecVulnService（规则市场）──────────────────
// 说明：控制器侧会先与云端已归档规则按「规则语义键」本地去重（重复的自动过滤），
// 云端提交接口再做一次权威去重。登录态由控制器持有（GUI 只发 TCP）；
// 激活码无效/过期时回包 needLogin，登录后自动重试本次分享。
const pendingScanFilterShare = ref<{ ids: string[]; all: boolean } | null>(null)

function doShareScanFilterRules(ids: string[], all: boolean): void {
  const payload = { CommandA: 'ShareScanFilterRulesToCloud', Data: { RuleIds: ids, All: all } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

function ctxShareToCloud(all: boolean): void {
  const ids = all ? [] : Array.from(selectedIds.value)
  closeContextMenu()
  if (!all && ids.length === 0) {
    $alert.warning(t('ScanFilter.Menu.ShareToCloud'), t('ScanFilter.Alert.SelectRuleToShare'))
    return
  }
  pendingScanFilterShare.value = { ids, all }
  doShareScanFilterRules(ids, all)
  $alert.info(t('ScanFilter.Menu.ShareToCloud'), t('ScanFilter.Alert.RuleSubmitting'), 3000)
}

/** 分享结果回包（单独订阅且不回放历史：避免切 tab 时重复弹旧结果） */
function handleShareScanFilterResult(payload: any): void {
  const d = payload || {}
  const title = t('ScanFilter.Menu.ShareToCloud')
  if (d.needLogin) {
    eventBus.emit('open-user-center')
    $alert.warning(title, t('ScanFilter.Alert.LoginRequired'))
    return
  }
  if (d.success) {
    pendingScanFilterShare.value = null
    if (d.duplicated || (d.submitted || 0) === 0) {
      $alert.info(title, t('ScanFilter.Alert.RuleAllDuplicated', { n: d.skipped || 0 }), 5000)
    } else {
      $alert.success(title, t('ScanFilter.Alert.RuleSubmitted', { n: d.submitted || 0, skip: d.skipped || 0 }), 5000)
    }
    return
  }
  const detail = (d.errors || []).length ? '\n' + (d.errors || []).slice(0, 5).join('\n') : ''
  $alert.error(title, (d.message || d.error || t('ScanFilter.Alert.ShareFailed')) + detail, 6000)
}

/** 用户中心登录成功 → 此前因未登录被拦下的分享自动重试 */
function onUserCenterLoggedIn(): void {
  const pending = pendingScanFilterShare.value
  if (!pending) return
  doShareScanFilterRules(pending.ids, pending.all)
}

// ─── 一键拉取云端规则（2026-10-11）──────────────────────────
// 控制器侧 PullCloudScanFilterRules = 强制同步（忽略版本比对）→ 与本地规则按语义键合并
// （只增不删、不改总开关）→ 有新增时广播各端。GUI 无论有无新增都重拉一次规则：
// 「来源」列标记依赖云端归档缓存，缓存可能在这次拉取里刚被刷新。
const pulling = ref<boolean>(false)
/** 兜底定时器：控制器不可达/未登录时不会回包，避免按钮永久卡在"拉取中" */
let pullTimeout: number | null = null

function clearPullTimeout(): void {
  if (pullTimeout !== null) {
    window.clearTimeout(pullTimeout)
    pullTimeout = null
  }
}

function ctxPullCloud(): void {
  closeContextMenu()
  const title = t('ScanFilter.Menu.PullCloud')
  if (pulling.value) {
    $alert.info(title, t('ScanFilter.Alert.PullBusy'), 2000)
    return
  }
  if (!window.api?.TcpSend) {
    $alert.error(title, t('ScanFilter.Alert.NoApi'))
    return
  }
  pulling.value = true
  const payload = { CommandA: 'PullCloudScanFilterRules', Data: {} }
  // Command3 传空串：与保存/分享一致，控制器自己负责广播，不让 TCP 层把原始载荷中继给节点。
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
  $alert.info(title, t('ScanFilter.Alert.Pulling'), 3000)
  clearPullTimeout()
  pullTimeout = window.setTimeout(() => {
    pulling.value = false
    pullTimeout = null
  }, 30000)
}

/** 拉取结果回包（单独订阅且不回放历史：一次性事件，切 tab 时不该重复弹旧结果） */
function handlePullCloudScanFilterResult(payload: any): void {
  const d = payload || {}
  clearPullTimeout()
  pulling.value = false
  const title = t('ScanFilter.Menu.PullCloud')
  if (d.success) {
    if ((d.added || 0) > 0) {
      $alert.success(title, t('ScanFilter.Alert.PullDone', { n: d.added || 0, total: d.total || 0 }), 5000)
    } else {
      $alert.info(title, t('ScanFilter.Alert.PullNoChange', { total: d.total || 0 }), 5000)
    }
  } else {
    $alert.error(title, d.error || t('ScanFilter.Alert.PullFailed'), 6000)
  }
  // 无论有无新增都重拉一次：来源列标记依赖云端归档缓存
  requestRules()
}

function ctxSelectNone(): void {
  selectedIds.value = new Set()
  closeContextMenu()
}

/** 状态徽章点击：单条切换启用/禁用 */
function toggleRuleEnabled(rule: ScanFilterRule): void {
  rule.Enabled = !rule.Enabled
}

// ─── 新增 / 编辑弹窗 ───────────────────────────────────────
const editorVisible = ref<boolean>(false)
const editorMode = ref<'add' | 'edit'>('add')
const editorForm = ref<ScanFilterRule>(blankRule())

// ─── 编辑语言（2026-10-11，与「代码审计规则」同一交互）──────
// 清单与「关于 → 软件语言」**同源**（主进程 i18nList/i18nCurrent），默认选中当前软件语言
// 并随其切换联动。中文=基准语言 → 直读写规则 Name；其它语言 → 读写规则 I18n JSON。
const editLang = ref<string>(SF_BASE_LANG)
const editLangOptions = ref<Array<{ code: string; label: string }>>([])
/** 编辑期间的 I18n 内存形态（保存时 serializeFilterRuleI18n 回写到 form.I18n） */
const editorI18n = ref<ScanFilterI18nMap>({})
/** 打开编辑器时"规则名称"的**基准语言（中文）有效显示值**（内置规则取语言包中文名）——
 *  修复"双击后名称为空"；也作为"用户没改名"的判定基准（见 applyEditor）。
 *
 *  ★ 必须以**基准语言**取值，不能用 `t()`（软件语言）：中文是基准语言（存规则 Name 列），
 *    软件语言是英文时若用 `t()`，基准语言分支会显示英文名，用户一保存就把英文名固化成中文名。 */
const editorNameDefault = ref<string>('')
/** 打开编辑器时规则原始 Name/NameKey：名称没被改动时原样还原，避免把语言包名固化成 Name */
const editorOriginalName = ref<string>('')
const editorOriginalNameKey = ref<string>('')

async function loadEditLanguages(): Promise<void> {
  let list: Array<{ code: string; label: string }> = []
  let current = ''
  try {
    list = (await window.api?.i18nList?.()) || []
    current = String((await window.api?.i18nCurrent?.()) || '')
  } catch { /* 主进程不可用时用兜底清单 */ }
  if (!Array.isArray(list) || list.length === 0) {
    const ui = current || String(locale.value || '')
    list = [{ code: SF_BASE_LANG, label: '中文' }]
    if (ui && ui !== SF_BASE_LANG) list.push({ code: ui, label: ui.toUpperCase() })
  }
  editLangOptions.value = list
  const ui = current || String(locale.value || '')
  if (ui && list.some(l => l.code === ui)) editLang.value = ui
  else if (!list.some(l => l.code === editLang.value)) editLang.value = SF_BASE_LANG
  void preloadEditLanguagePacks(list)
}

/**
 * 预载各编辑语言的词表（2026-10-11）。
 *
 * 【为什么必须做】"按编辑语言取词"（`tl` → `ttIn` → vue-i18n `t(key, {}, {locale})`）要求运行时
 * 里**存在该语言的 message**；而运行时只会加载**被选为软件语言**的那一个（`applyLanguage`）+ 构建期
 * 打包的 cn/en。于是：语言包里多出第 3 种语言（如 `ja.json`）后，用户在不切软件语言的前提下
 * 把"编辑语言"选成 ja ⇒ 字面量查不到 ⇒ 静默回落中文（用户眼里就是"切了没反应"，且不报错）。
 *
 * 失败一律忽略：读不到就当该语言没有词表，`ttIn` 会按 vue-i18n 的 fallbackLocale（cn）回落。
 */
async function preloadEditLanguagePacks(list: Array<{ code: string }>): Promise<void> {
  const ui = String(locale.value || '')
  for (const l of list) {
    const code = String(l.code || '')
    if (!code || code === ui) continue // 当前软件语言的词表运行时已有
    try {
      const tree = await window.api?.i18nLoad?.(code)
      if (tree && typeof tree === 'object') i18n.global.mergeLocaleMessage(code, tree as any)
    } catch { /* 忽略：tl() 会回落基准语言 */ }
  }
}

// 软件语言切换时编辑语言跟随主程序（「关于 > 软件语言」）；新语言不在清单时保持当前选择
watch(locale, (ui) => {
  const code = String(ui || '')
  if (code && editLangOptions.value.some(l => l.code === code)) editLang.value = code
})

const isBaseLang = computed<boolean>(() => editLang.value === SF_BASE_LANG)
const editLangLabel = computed<string>(() =>
  editLangOptions.value.find(l => l.code === editLang.value)?.label || editLang.value)

/**
 * 按**编辑语言**取界面文案（＝编辑器里"字段值"的渲染口径）。
 *
 * 与 `t()` 的分工（★ 别混用，两套口径服务两个维度）：
 *   · `t()`   —— **界面**文案（字段标签 / 按钮 / 提示 / 表格列），跟随**软件语言**；
 *   · `tl()`  —— **数据值**的渲染（分类 / 匹配目标 / 匹配方式 / 命中动作的下拉选项文案、
 *                内置规则名称的回落值），跟随**编辑语言**。
 *
 * 【为什么需要它】用户实测报告：软件语言是中文时，把编辑语言切成 English，"规则名称/分类/
 * 匹配内容/命中动作"仍是中文 —— 因为这些值原先全走 `t()`。而同一份数据在规则列表里
 * （跟随软件语言）是英文，两个地方自相矛盾。编辑语言是**数据维度**（编辑这条规则的哪一种
 * 语言版本），选 English 就该看到这条规则在 English 下的样子。
 *
 * 与软件语言一致时直接走 `t()`（语义与改动前完全一致，也省一次查表）。
 */
function tl(key: string, lang?: string): string {
  const code = String(lang || editLang.value || SF_BASE_LANG)
  if (code === String(locale.value || '')) return t(key)
  return ttIn(key, code)
}

/** 该规则的内置名在指定语言下的渲染（内置规则=语言包；自定义规则无内置名 → 空串） */
function builtinNameIn(lang: string): string {
  const k = String(editorForm.value.NameKey || '')
  return k ? tl(k, lang) : ''
}

/** 分语言绑定名称：基准语言直读写 form.Name，其它语言读写 I18n JSON 的名称块 */
const nameModel = computed<string>({
  get: () => isBaseLang.value
    ? (editorForm.value.Name || editorNameDefault.value)
    : (filterRuleNameBlock(editorI18n.value, SF_NAME_FIELD)[editLang.value] || ''),
  set: (v: string) => {
    if (isBaseLang.value) editorForm.value.Name = v
    else filterRuleNameBlock(editorI18n.value, SF_NAME_FIELD)[editLang.value] = v
  },
})

/** 非基准语言的名称占位符：显示**该语言下实际会展示的名称**（＝规则列表在该语言下的渲染结果）。
 *
 *  原先回落的是基准语言（中文）名称，用户反馈"切到 English 名称还是中文/空白"就是这么来的 ——
 *  切 English 时应当直接看到内置规则的**英文名**。用户自建规则若没有译文，按列表口径回落
 *  其中文名（列表在英文下显示的也是它，口径一致）。 */
const namePlaceholder = computed<string>(() => {
  if (isBaseLang.value) return t('ScanFilter.Editor.Ph.Name')
  const preview = localizedFilterRuleName(
    editorI18n.value,
    String(editorForm.value.Name || ''),
    builtinNameIn(editLang.value) || String(editorForm.value.Pattern || ''),
    editLang.value,
  )
  return preview || t('ScanFilter.Editor.Ph.Name')
})

/** 从基准语言复制名称：只补当前语言为空时（不覆盖已翻译内容） */
function copyNameFromBaseLang(): void {
  if (isBaseLang.value) return
  const base = String(editorForm.value.Name || editorNameDefault.value || '').trim()
  if (!base) return
  const block = filterRuleNameBlock(editorI18n.value, SF_NAME_FIELD)
  if (!String(block[editLang.value] || '').trim()) block[editLang.value] = base
}

function blankRule(): ScanFilterRule {
  return {
    Id: '', NameKey: '', Name: '', Category: 'custom', Enabled: true,
    Target: 'url', MatchType: 'contains', Pattern: '', Action: 'skip',
    Builtin: false, Remark: '', I18n: '', Cloud: false, CloudSame: false
  }
}

function openAddEditor(): void {
  closeContextMenu()
  editorMode.value = 'add'
  editorForm.value = blankRule()
  editorI18n.value = {}
  editorNameDefault.value = ''
  editorOriginalName.value = ''
  editorOriginalNameKey.value = ''
  editorVisible.value = true
}

function openEditEditor(rule: ScanFilterRule): void {
  editorMode.value = 'edit'
  editorForm.value = { ...rule }
  editorI18n.value = parseFilterRuleI18n(rule.I18n)
  // 名称为空的根因：内置规则只带 NameKey、Name 是空串，编辑器直接读 Name 就是空白。
  // 这里先算出"有效显示名"填进输入框（内置规则 = 语言包渲染结果），用户能看到名字。
  // ★ 取**基准语言（中文）**：它与"保存后的 Name 列"是同一口径（见 editorNameDefault 注释）。
  editorNameDefault.value = rule.Name || (rule.NameKey ? tl(rule.NameKey, SF_BASE_LANG) : '')
  editorOriginalName.value = rule.Name
  editorOriginalNameKey.value = rule.NameKey
  editorVisible.value = true
}

function applyEditor(): void {
  const form = editorForm.value
  if (form.MatchType !== 'multipart' && !String(form.Pattern || '').trim()) {
    $alert.error(t('common.tip'), t('ScanFilter.Alert.NeedPattern'))
    return
  }
  // 名称归一：没改过（含"清空 = 不自定义"）就还原原始 Name/NameKey，
  // 否则内置规则会从"语言包渲染"退化成被固化下来的中文 Name（切英文就显示中文了）。
  // 用户显式改名时清空 NameKey：名称以 Name 为准（否则 NameKey 仍会盖过用户的命名）。
  const typed = String(form.Name || '').trim()
  const unchanged = typed === '' || typed === editorOriginalName.value.trim()
    || typed === editorNameDefault.value.trim()
  if (unchanged) {
    form.Name = editorOriginalName.value
    form.NameKey = editorOriginalNameKey.value
  } else {
    form.NameKey = ''
  }
  form.I18n = serializeFilterRuleI18n(editorI18n.value)
  // 只读来源标记不参与保存（控制器会按云端归档重算）
  form.Cloud = false
  form.CloudSame = false

  if (editorMode.value === 'add') {
    // 规则 Id 由 GUI 生成（控制器对缺 Id 的规则也会补一个稳定 Id，但显式生成更直观）
    form.Id = 'user-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
    rules.value = [...rules.value, { ...form }]
  } else {
    const idx = rules.value.findIndex(r => r.Id === form.Id)
    if (idx >= 0) rules.value[idx] = { ...form }
  }
  editorVisible.value = false
}

// ─── 展示映射（数据值 → 界面文案，键在语言包里）────────────
/** 规则名称：规则自带翻译（按当前软件语言）→ 用户命名 → 内置语言包键 → 匹配内容。
 *
 *  多语言解析走 utils/scanFilterI18n.localizedFilterRuleName（与「代码审计规则」同一套
 *  存储形状：中文=基准语言存 Name，其它语言存 I18n JSON）。 */
function ruleName(rule: ScanFilterRule): string {
  const fallback = rule.NameKey ? t(rule.NameKey) : rule.Pattern
  return localizedFilterRuleName(
    parseFilterRuleI18n(rule.I18n), rule.Name || '', fallback, String(locale.value || SF_BASE_LANG),
  )
}

interface SourceBadge {
  text: string
  cls: string
  title: string
}

/** 来源胶囊：本地恒定；云端存在时追加一个（完全一致=「云端」，有差异=「云端(有差异)」）。
 *
 *  语义见 CLAUDE.md：控制器只在**回显给 GUI** 时按云端归档缓存回填 Cloud/CloudSame，
 *  未同步过云端时两者都是 false ⇒ 只显示「本地」（宁可少标，也不误报"云端没有"）。 */
function sourceBadges(rule: ScanFilterRule): SourceBadge[] {
  const out: SourceBadge[] = [
    { text: t('ScanFilter.Source.Local'), cls: 'sf-src-local', title: t('ScanFilter.Source.LocalTip') },
  ]
  if (rule.Cloud) {
    out.push(rule.CloudSame
      ? { text: t('ScanFilter.Source.Cloud'), cls: 'sf-src-cloud', title: t('ScanFilter.Source.CloudSameTip') }
      : { text: t('ScanFilter.Source.CloudDiff'), cls: 'sf-src-cloud-diff', title: t('ScanFilter.Source.CloudDiffTip') })
  }
  return out
}

function categoryText(v: string): string {
  switch (v) {
    case 'create': return t('ScanFilter.Category.Create')
    case 'delete': return t('ScanFilter.Category.Delete')
    case 'clear': return t('ScanFilter.Category.Clear')
    case 'modify': return t('ScanFilter.Category.Modify')
    case 'recycle': return t('ScanFilter.Category.Recycle')
    case 'upload': return t('ScanFilter.Category.Upload')
    case 'sql': return t('ScanFilter.Category.SQL')
    case 'write': return t('ScanFilter.Category.Write')
    default: return t('ScanFilter.Category.Custom')
  }
}

function targetText(v: string): string {
  switch (v) {
    case 'url': return t('ScanFilter.Target.Url')
    case 'body': return t('ScanFilter.Target.Body')
    case 'header': return t('ScanFilter.Target.Header')
    case 'method': return t('ScanFilter.Target.Method')
    case 'response': return t('ScanFilter.Target.Response')
    case 'responseheader': return t('ScanFilter.Target.ResponseHeader')
    default: return t('ScanFilter.Target.Any')
  }
}

function matchTypeText(v: string): string {
  switch (v) {
    case 'regex': return t('ScanFilter.Match.Regex')
    case 'prefix': return t('ScanFilter.Match.Prefix')
    case 'suffix': return t('ScanFilter.Match.Suffix')
    case 'equals': return t('ScanFilter.Match.Equals')
    case 'multipart': return t('ScanFilter.Match.Multipart')
    case 'link': return t('ScanFilter.Match.Link')
    default: return t('ScanFilter.Match.Contains')
  }
}

function actionText(v: string): string {
  return v === 'log' ? t('ScanFilter.Action.Log') : t('ScanFilter.Action.Skip')
}

// ─── 与控制器交互 ──────────────────────────────────────────
/** 应用控制器推送/回显的规则（GUI 注册时定向回显 + 每次保存后广播） */
function applyRules(d: any): void {
  if (!d) return
  configEnabled.value = d.Enabled !== false
  rules.value = Array.isArray(d.Rules)
    ? d.Rules.map((r: any) => ({
      Id: String(r.Id || ''),
      NameKey: String(r.NameKey || ''),
      Name: String(r.Name || ''),
      Category: String(r.Category || 'custom'),
      Enabled: r.Enabled !== false,
      Target: String(r.Target || 'any'),
      MatchType: String(r.MatchType || 'contains'),
      Pattern: String(r.Pattern || ''),
      Action: String(r.Action || 'skip'),
      Builtin: r.Builtin === true,
      Remark: String(r.Remark || ''),
      I18n: String(r.I18n || ''),
      // 只读来源标记：控制器回显时按云端归档回填（未同步过云端时恒 false）
      Cloud: r.Cloud === true,
      CloudSame: r.CloudSame === true
    }))
    : []
  rulesHash.value = String(d.RulesHash || '')
  // 回显会替换整张表：清空勾选，避免勾选指向已不存在的行
  selectedIds.value = new Set()
}

const handleAutoScanFilterRules = (_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void => {
  if (commStr2 !== 'AutoScanFilterRules') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg) return
  applyRules(msg.Data)
}

let unsubscribeBus: (() => void) | null = null
let unsubscribeShareBus: (() => void) | null = null
let unsubscribePullBus: (() => void) | null = null

/** 分享结果 TCP 帧解析（单独订阅、replayHistory=false：分享结果是一次性事件，不该被回放） */
const handleShareScanFilterTcpData = (_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void => {
  if (commStr2 !== 'ShareScanFilterRulesToCloudResult') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg || msg.CommandA !== 'ShareScanFilterRulesToCloudResult') return
  handleShareScanFilterResult(msg.Data)
}

/** 一键拉取结果 TCP 帧解析（同样单独订阅且不回放历史） */
const handlePullCloudScanFilterTcpData = (_c1: string, commStr2: string, _c3: string, _c4: string, _source: any, data: any): void => {
  if (commStr2 !== 'PullCloudScanFilterRulesResult') return
  let strData: string
  if (typeof data === 'string') strData = data
  else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data))
  else return
  const msg = safeParseMessage(strData)
  if (!msg || msg.CommandA !== 'PullCloudScanFilterRulesResult') return
  handlePullCloudScanFilterResult(msg.Data)
}

/** 挂载时主动向控制器拉一次规则。
 *
 *  为什么必须主动拉（2026-09-21 修复"表格里一条规则也没有"）：
 *  本面板由 `<ScanFilterRules v-if="activeTab === 'scanFilter'" />` **懒挂载**——用户点开 tab 才创建，
 *  而控制器只在 GUI 注册握手时推一次规则，那一刻本组件还没订阅；历史回放又只缓存最近 50 条二级指令，
 *  长时间运行的会话里这份回显早就被挤掉了。于是表格恒为空，用户会误以为规则丢了。
 *  注册推送 + 挂载拉取两条路互补：挂载早于连接时请求会丢，但随后的注册推送能实时收到。 */
function requestRules(): void {
  if (!window.api?.TcpSend) return
  const result = { CommandA: 'GetScanFilterRules', Data: {} }
  // Command3/Command4 传空串：与保存一致，控制器只回显给 GUI，不惊动扫描节点/AiAgent
  void window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

onMounted(() => {
  // replayHistory=true：本面板的"保存"只改状态、不回写，不存在"回放 → 保存 → 再回放"的环，
  // 因此应当接收历史回放（切走 tab 再切回来时能立刻恢复表格内容）。
  unsubscribeBus = tcpBus.on('scan_filter_rules', handleAutoScanFilterRules)
  // 分享结果 / 拉取结果单独订阅且不回放历史（见各自 handler 注释）
  unsubscribeShareBus = tcpBus.on('scan_filter_share_result', handleShareScanFilterTcpData, false)
  unsubscribePullBus = tcpBus.on('scan_filter_pull_result', handlePullCloudScanFilterTcpData, false)
  eventBus.on('user-center-logged-in', onUserCenterLoggedIn)
  // 编辑语言清单与「关于 → 软件语言」同源（主进程 i18nList/i18nCurrent）
  void loadEditLanguages()
  requestRules()
})

onUnmounted(() => {
  if (unsubscribeBus) unsubscribeBus()
  if (unsubscribeShareBus) unsubscribeShareBus()
  if (unsubscribePullBus) unsubscribePullBus()
  eventBus.off('user-center-logged-in', onUserCenterLoggedIn)
  // 拖动中卸载必须解绑 window 监听（否则会一直"追着鼠标改宽度"）
  stopResize?.()
  clearPullTimeout()
})

/** 恢复内置默认规则：控制器用出厂清单重建规则集（含用户自建规则一并丢弃），随后广播回显本面板。
 *
 *  需要二次确认——这是"清空用户全部自定义规则"的破坏性操作，误点代价高。 */
async function resetToBuiltin(): Promise<void> {
  const ok = await $alert.confirm(t('ScanFilter.Reset.Title'), t('ScanFilter.Reset.Message'), {
    confirmText: t('ScanFilter.Action.ResetBuiltin')
  })
  if (!ok) return
  if (!window.api?.TcpSend) {
    $alert.error(t('common.saveFailed'), t('ScanFilter.Alert.NoApi'))
    return
  }
  saving.value = true
  try {
    const result = { CommandA: 'ResetScanFilterRules', Data: {} }
    // Command3 传空串：与保存一致，控制器自己负责广播给扫描节点/AiAgent。
    await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    $alert.success(t('common.saveSuccess'), t('ScanFilter.Reset.Done'))
  } catch (error: any) {
    $alert.error(t('common.saveFailed'), error?.message || t('ScanFilter.Alert.SyncError'))
  } finally {
    saving.value = false
  }
}

async function saveRules(): Promise<void> {
  saving.value = true
  try {
    const result = {
      CommandA: 'SaveScanFilterRules',
      Data: {
        Enabled: configEnabled.value,
        Rules: rules.value
      }
    }
    if (window.api?.TcpSend) {
      // Command3 传空串：控制器自己负责广播给扫描节点/AiAgent，
      // 传 "scan" 会让 TCP 层把 GUI 的原始载荷也中继给节点（缺少指纹字段）。
      await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
      $alert.success(t('common.saveSuccess'), t('ScanFilter.Alert.SyncedToBackend'))
    } else {
      $alert.error(t('common.saveFailed'), t('ScanFilter.Alert.NoApi'))
    }
  } catch (error: any) {
    $alert.error(t('common.saveFailed'), error?.message || t('ScanFilter.Alert.SyncError'))
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.sf-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px;
  box-sizing: border-box;
  background: #f5f6f8;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'Inter', Roboto, sans-serif;
}

/* ===== 工具栏 ===== */
.sf-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  background: #fff;
  border: 1px solid #e2e5e9;
  border-radius: 6px;
  padding: 8px 12px;
  flex-shrink: 0;
}
.sf-toolbar-spacer { flex: 1; }
.sf-switch { display: flex; align-items: center; gap: 6px; font-size: 12px; color: #495057; cursor: pointer; }
.sf-switch input { width: 14px; height: 14px; accent-color: #007bff; }
.sf-selected-hint { font-size: 12px; color: #0d6efd; }
.sf-clear-btn {
  margin-left: 6px; font-size: 12px; color: #6c757d;
  background: none; border: none; cursor: pointer; text-decoration: underline;
}
.sf-btn {
  display: inline-flex; align-items: center; gap: 4px;
  padding: 5px 12px; font-size: 12px; border-radius: 4px;
  border: 1px solid #dee2e6; background: #fff; color: #495057;
  cursor: pointer; transition: all 0.2s;
}
.sf-btn:hover { background: #e9ecef; }
.sf-btn:disabled { opacity: 0.6; cursor: not-allowed; }
.sf-btn-primary { background: #007bff; border-color: #007bff; color: #fff; }
.sf-btn-primary:hover { background: #0069d9; }
.sf-btn-execute { background: #28a745; border-color: #28a745; color: #fff; }
.sf-btn-execute:hover { background: #218838; }

/* ===== 说明条 ===== */
.sf-hint-bar {
  display: flex; align-items: center; gap: 6px;
  font-size: 12px; color: #856404;
  background: #fff8e1; border: 1px solid #ffe08a;
  border-radius: 6px; padding: 6px 12px; flex-shrink: 0;
}
.sf-fingerprint { margin-left: auto; color: #6c757d; font-family: Consolas, Monaco, monospace; }

/* ===== 表格 ===== */
.sf-table-wrapper {
  flex: 1; min-height: 0; overflow: auto;
  background: #fff; border: 1px solid #e2e5e9; border-radius: 6px;
}
.sf-table { width: 100%; border-collapse: collapse; table-layout: fixed; }
.sf-table th, .sf-table td {
  padding: 6px 8px; text-align: left; font-size: 12px;
  border-bottom: 1px solid #f1f3f4; overflow: hidden;
  text-overflow: ellipsis; white-space: nowrap;
}
.sf-table th {
  background: #f8f9fa; font-weight: 600; color: #495057;
  /* sticky 本身就是一个"已定位"元素 ⇒ 右侧的列宽拖动手柄（absolute）以它为准定位，
     所以**不要**再补 position:relative（会覆盖 sticky，表头就不再吸顶了）。 */
  position: sticky; top: 0; z-index: 10; border-bottom: 2px solid #dee2e6;
}
.sf-table tbody tr { cursor: pointer; }
.sf-table tbody tr:hover { background: #f8f9fa; }
.sf-table tbody tr.sf-row-selected { background: #e3f2fd; }
.sf-table tbody tr.sf-row-disabled { color: #adb5bd; }
.sf-col-check { width: 40px; }
.sf-col-status { width: 72px; }
.sf-col-name { width: 190px; }
.sf-col-source { width: 132px; }
.sf-col-category { width: 76px; }
.sf-col-target { width: 76px; }
.sf-col-match { width: 84px; }
.sf-col-action { width: 68px; }
.sf-col-remark { width: 160px; }
.sf-col-pattern code {
  font-family: Consolas, Monaco, monospace; font-size: 11px; color: #c7254e;
  background: #fdf6f6; padding: 1px 4px; border-radius: 3px;
}
.sf-empty { text-align: center; color: #adb5bd; padding: 24px 0; }

/* ===== 列宽拖动（2026-10-11，仅本次会话有效） ===== */
.sf-col-resizer {
  position: absolute; top: 0; right: -3px; width: 7px; height: 100%;
  cursor: col-resize; z-index: 12; user-select: none;
}
.sf-col-resizer:hover { background: rgba(0, 123, 255, 0.35); }

/* ===== 来源胶囊（本地 / 云端）=====
   配色刻意**不用灰色**（用户明确要求）：本地=紫罗兰、云端=蓝、有差异=琥珀。
   与「目录扫描 → 来源胶囊」同一套色值，保持跨面板一致。 */
.sf-src-badge {
  display: inline-block; padding: 1px 6px; margin-right: 4px; border-radius: 10px;
  font-size: 11px; line-height: 16px; border: 1px solid transparent; user-select: none;
  white-space: nowrap;
}
.sf-src-badge:last-child { margin-right: 0; }
.sf-src-local { background: #f0ebfd; color: #6b46c1; border-color: #ddd0fb; }
.sf-src-cloud { background: #e7f1ff; color: #1a73e8; border-color: #c6dafc; }
.sf-src-cloud-diff { background: #fff8e1; color: #a16207; border-color: #f4d98a; }

/* ===== 徽章 ===== */
.sf-badge {
  display: inline-block; padding: 1px 6px; border-radius: 10px;
  font-size: 11px; line-height: 16px; cursor: pointer; user-select: none;
  border: 1px solid transparent;
}
.sf-badge-on { background: #e6f4ea; color: #1e7e34; border-color: #b7e1c3; }
.sf-badge-off { background: #f1f3f4; color: #868e96; border-color: #dee2e6; }
.sf-badge-skip { background: #fdecea; color: #c62828; border-color: #f5c6cb; }
.sf-badge-log { background: #e8f0fe; color: #1a73e8; border-color: #c6dafc; }
.sf-tag-builtin {
  margin-left: 6px; font-size: 10px; color: #6c757d;
  border: 1px solid #dee2e6; border-radius: 3px; padding: 0 3px;
}

/* ===== 右键菜单 ===== */
.sf-context-menu {
  position: fixed; background: #fff; border: 1px solid #dee2e6;
  border-radius: 6px; box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
  padding: 4px 0; min-width: 170px; z-index: 9999;
}
.sf-menu-item {
  display: flex; align-items: center; gap: 8px;
  padding: 7px 16px; font-size: 13px; color: #495057; cursor: pointer;
}
.sf-menu-item:hover { background: #f8f9fa; }
/* 在途禁用（如「一键拉取云端规则」正在执行）：视觉淡化 + 不再吃 hover */
.sf-menu-item--disabled { opacity: 0.55; cursor: not-allowed; }
.sf-menu-item--disabled:hover { background: transparent; }
.sf-menu-text { flex: 1; }
.sf-menu-divider { height: 1px; background: #e9ecef; margin: 4px 0; }
.sf-menu-item--primary { color: #0d6efd; }
.sf-menu-item--danger { color: #dc3545; }
.sf-menu-item--danger:hover { background: #fff5f5; }
.sf-menu-badge {
  font-size: 11px; background: #e9ecef; color: #495057;
  border-radius: 8px; padding: 0 6px;
}
.sf-menu-badge-danger { background: #fdecea; color: #c62828; }

/* ===== 右键「分享到 TestSecVulnService」二级菜单 ===== */
.sf-menu-item--submenu { position: relative; }
.sf-menu-arrow { color: #adb5bd; font-size: 15px; line-height: 1; }
.sf-submenu {
  display: none; position: absolute; left: 100%; top: -5px;
  background: #fff; border: 1px solid #dee2e6; border-radius: 6px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
  padding: 4px 0; min-width: 190px; z-index: 10000;
}
.sf-menu-item--submenu:hover .sf-submenu { display: block; }

/* ===== 弹窗 ===== */
.sf-modal-mask {
  position: fixed; inset: 0; background: rgba(0, 0, 0, 0.35);
  display: flex; align-items: center; justify-content: center; z-index: 10000;
}
.sf-modal {
  width: 560px; max-height: 88vh; overflow: auto;
  background: #fff; border-radius: 8px; box-shadow: 0 8px 28px rgba(0, 0, 0, 0.2);
}
.sf-modal-header {
  padding: 12px 16px; font-size: 14px; font-weight: 600;
  color: #343a40; border-bottom: 1px solid #e9ecef;
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
}
/* ===== 编辑器「编辑语言」切换（2026-10-11）===== */
.sf-edit-lang { display: flex; align-items: center; gap: 6px; font-weight: 400; }
.sf-edit-lang-label { font-size: 12px; color: #6c757d; }
.sf-edit-lang-select { flex: none; width: 130px; }
.sf-edit-lang-hint { justify-content: space-between; }
.sf-lang-tag {
  flex: none; font-size: 11px; color: #6b46c1;
  background: #f0ebfd; border: 1px solid #ddd0fb;
  border-radius: 10px; padding: 1px 8px; line-height: 16px;
}
.sf-btn-link {
  background: none; border: none; color: #0d6efd; font-size: 12px;
  cursor: pointer; padding: 0; text-decoration: underline;
}
.sf-modal-body { padding: 12px 16px; display: flex; flex-direction: column; gap: 10px; }
.sf-form-row { display: flex; align-items: center; gap: 10px; }
.sf-form-row-col { flex-direction: column; align-items: stretch; }
.sf-form-label { width: 96px; flex-shrink: 0; font-size: 12px; color: #495057; }
.sf-form-input, .sf-form-select, .sf-form-textarea {
  flex: 1; padding: 5px 8px; font-size: 12px;
  border: 1px solid #dee2e6; border-radius: 4px; outline: none;
  font-family: inherit; box-sizing: border-box;
}
.sf-form-textarea { font-family: Consolas, Monaco, monospace; resize: vertical; }
.sf-form-input:focus, .sf-form-select:focus, .sf-form-textarea:focus { border-color: #80bdff; }
.sf-form-tip { font-size: 11px; color: #868e96; }
.sf-checkbox-inline { display: flex; align-items: center; gap: 6px; font-size: 12px; color: #495057; }
.sf-modal-footer {
  display: flex; justify-content: flex-end; gap: 8px;
  padding: 10px 16px; border-top: 1px solid #e9ecef;
}
</style>
