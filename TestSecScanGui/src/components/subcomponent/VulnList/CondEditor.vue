<template>
  <div class="cond-editor">
    <!-- 高亮层：转义后着色函数名 / 变量 / AND/OR（文字可见，textarea 文字透明只留光标） -->
    <pre class="cond-highlight" :class="inputClass" v-html="highlightHtml" :style="{ minHeight: minHeight + 'px' }"></pre>
    <!-- 真实输入层：文字透明、光标可见，滚动与高亮层同步 -->
    <textarea ref="ta" :value="modelValue" class="cond-textarea" :class="[inputClass, { 'cond-singlerow': rows === 1 }]"
              :rows="rows" spellcheck="false"
              :style="{ minHeight: minHeight + 'px' }" :placeholder="placeholder"
              @input="onInput" @keydown="onKeydown" @scroll="syncScroll"
              @focus="emit('focus')" @blur="hideAuto(); emit('blur')" @click="maybeCheckAuto" />
    <!-- 函数/变量 自动补全下拉 -->
    <div v-if="auto.visible" ref="acEl" class="cond-autocomplete" :class="{ 'cond-ac-all': auto.forceAll }"
         :style="{ top: auto.top + 'px', left: '0px' }">
      <!-- 快捷键打开的全量列表：显示总数与操作提示；继续输入会按前缀过滤 -->
      <div v-if="auto.forceAll" class="cond-ac-head">
        <span>{{ $t('CondFn.AllHeader', { n: auto.list.length }) }}</span>
        <span class="cond-ac-head-keys">{{ $t('CondFn.FooterAll') }}</span>
      </div>
      <div v-for="(item, i) in auto.list" :key="item.kind + item.name"
           class="cond-ac-item" :class="{ 'cond-ac-selected': i === auto.selected }"
           @mousedown.prevent="apply(item)">
        <span class="cond-ac-kind" :class="'cond-ac-kind-' + item.kind">{{ item.kind === 'fn' ? 'ƒ' : '$' }}</span>
        <b>{{ item.name }}</b>
        <span class="cond-ac-sig">{{ item.sig }}</span>
        <span class="cond-ac-ret">{{ item.ret || '—' }}</span>
        <span class="cond-ac-desc" :title="$t(item.descKey)">{{ $t(item.descKey) }}</span>
      </div>
      <div v-if="auto.list.length === 0" class="cond-ac-empty">{{ $t('CondFn.NoMatch') }}</div>
      <div class="cond-ac-footer">
        <span class="cond-ac-footer-esc">{{ $t('CondFn.FooterEsc') }}</span>
        <span class="cond-ac-footer-keys">{{ $t('CondFn.FooterKeys') }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
import { ref, computed, nextTick, onMounted, onUnmounted } from 'vue'
// 补全数据与触发/插入逻辑（纯函数、可单测）：COND_FUNCS/COND_VARS + computeCondCompletion/applyCondCompletion
// 触发形态：`{`=函数语法选择器 / `$`=变量 / **裸标识符（≥2 字符）=函数列表**（2026-10-16 新增）
import {
  COND_FUNCS,
  COND_VARS,
  computeCondCompletion,
  computeCondCompletionAll,
  applyCondCompletion,
  type CondAutoStyle,
  type CondItem,
} from '@/components/js/utils/condFuncs'

const props = withDefaults(defineProps<{
  modelValue?: string
  placeholder?: string
  // minHeight: 输入框最小高度（px），填满页面用
  minHeight?: number
  // mode: 保留用于语义区分（expr=执行条件 / template=模板），输出统一为裸函数调用 func(args)
  mode?: 'expr' | 'template'
  // extraVars: 额外提示的变量（如 AdditionalParams 中用户已定义的 $变量）
  extraVars?: string[]
  // inputClass: 追加到输入层（与高亮层——两者必须同一个盒子才对得齐）的样式类。
  // 请求 URL / 协议头 / POST 数据换成补全编辑器后，沿用它们原来的高度/边框/展开态样式。
  inputClass?: string
  // rows: 可见行数。1 = 单行框（请求 URL 那种）：不换行、不可纵向拉伸、横向滚动。
  rows?: number
}>(), {
  modelValue: '',
  placeholder: '',
  minHeight: 140,
  mode: 'template',
  extraVars: () => [],
  inputClass: '',
  rows: 2
})
// focus / blur 转发给父组件（父面板靠它做「展开中的字段」高亮）；
// paste 刻意不声明：监听器经 attrs 落到根元素，textarea 的原生 paste 冒泡上来即触发（匹配规则面板依赖此行为）。
const emit = defineEmits(['update:modelValue', 'focus', 'blur'])

// ============================================================
// 函数/变量列表（镜像扫描节点 template_funcs.go + execCondition.go）
// ============================================================


const ta = ref<any>(null)
const acEl = ref<HTMLElement | null>(null)
const auto = ref<{ visible: boolean; list: CondItem[]; selected: number; top: number; partial: string; style: CondAutoStyle; forceAll: boolean }>({
  visible: false, list: [], selected: 0, top: 0, partial: '', style: 'single', forceAll: false
})

// 已知函数/变量集合（用于判断是否未知 → 报错高亮）
const knownFnNames = new Set(COND_FUNCS.map((f: any) => f.name))
const knownVarNames = new Set([...COND_VARS, 'BaseURL', 'Host', 'Scheme'])

// 高亮 HTML：转义后着色
//  - 已知函数名 → 靛蓝(cond-fn)；未知函数 → 红色波浪下划线(cond-fn-err 报错)
//  - 已知 $变量 → 青(cond-var)；未知变量 → 红色(cond-var-err)
//  - AND/OR → 红(cond-op)
// 支持裸函数调用 func(...) 与 {{func:...}} / {func(...)} 两种写法
const highlightHtml = computed(() => {
  let text = props.modelValue || ''
  let html = text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  // $变量（已知/未知）
  html = html.replace(/(\$[A-Za-z_]\w*)/g, (m: string, name: string) => {
    const key = name.slice(1)
    const known = knownVarNames.has(key) || props.extraVars.includes(key)
    return '<span class="' + (known ? 'cond-var' : 'cond-var-err') + '">' + name + '</span>'
  })
  // 函数名（花括号前缀 或 裸调用 name( ）：已知靛蓝 / 未知报错红
  html = html.replace(/(\{\{?)([A-Za-z_]\w*)|([A-Za-z_]\w*)(?=\()/g,
    (m: string, pre: string, bname: string, bname2: string) => {
      const name = bname || bname2
      const known = knownFnNames.has(name)
      const cls = known ? 'cond-fn' : 'cond-fn-err'
      return (pre || '') + '<span class="' + cls + '">' + name + '</span>'
    })
  // AND / OR
  html = html.replace(/\b(AND|OR)\b/gi, '<span class="cond-op">$1</span>')
  html += '\n'
  return html
})

function onInput(e: Event) {
  emit('update:modelValue', (e.target as HTMLTextAreaElement).value)
  // 快捷键打开的全量列表：继续输入时按新前缀过滤，不退回"≥2 字符才弹"的自然规则
  if (auto.value.visible && auto.value.forceAll) updateForcedAuto()
  else updateAuto()
}

function onKeydown(e: KeyboardEvent) {
  // 快捷键：显式列出全部内置函数（2026-10-23）。
  // 主键用 Ctrl+Q（用户笔记本没有 Ctrl+Space，且中文输入法常占用它），Alt+/ 作为备用；
  // 用 e.code 判定，避免不同键盘布局 / 输入法下 e.key 取不到 'q' 或 '/'。
  // 不用 metaKey：macOS 的 Cmd+Q 是系统级退出。
  if (e.ctrlKey && (e.code === 'KeyQ' || e.key === 'q' || e.key === 'Q')) {
    e.preventDefault()
    showAllFuncs(false)
    return
  }
  if (e.altKey && (e.code === 'Slash' || e.key === '/')) {
    e.preventDefault()
    showAllFuncs(false)
    return
  }
  // Esc：下拉打开时关闭；关闭后再按可重新触发提示
  if (e.key === 'Escape') {
    e.preventDefault()
    if (auto.value.visible) hideAuto()
    else updateAuto()
    return
  }
  if (!auto.value.visible) return
  if (e.key === 'ArrowDown') { e.preventDefault(); auto.value.selected = (auto.value.selected + 1) % auto.value.list.length; void scrollSelectedIntoView() }
  else if (e.key === 'ArrowUp') { e.preventDefault(); auto.value.selected = (auto.value.selected - 1 + auto.value.list.length) % auto.value.list.length; void scrollSelectedIntoView() }
  else if (e.key === 'Enter' || e.key === 'Tab') { e.preventDefault(); const it = auto.value.list[auto.value.selected]; if (it) apply(it) }
}

// 触发自动补全（判定逻辑在 condFuncs.computeCondCompletion，纯函数、有单测）：
//   - 输入 `{`      → 函数语法选择器
//   - 输入 `$`      → 变量候选
//   - 直接输入关键字（标识符 ≥2 字符）→ 也弹函数列表（含函数说明；2026-10-16 新增）
function updateAuto() {
  const el = ta.value
  if (!el) return
  // 全量列表打开期间（快捷键）继续输入：走全量过滤，不套用自然触发的防噪音规则
  if (auto.value.forceAll) { updateForcedAuto(); return }
  const pos = el.selectionStart
  const res = computeCondCompletion(el.value, pos, props.extraVars)
  if (!res) { hideAuto(); return }
  auto.value = { visible: true, list: res.list, selected: 0, partial: res.partial, style: res.style, top: caretTop(el), forceAll: false }
}

/** 全量列表打开期间输入：按光标前的标识符前缀过滤（空前缀 = 仍显示全部） */
function updateForcedAuto() {
  const el = ta.value
  if (!el) return
  const res = computeCondCompletionAll(el.value, el.selectionStart, true)
  if (res.list.length === 0) { hideAuto(); return }
  auto.value = { ...auto.value, visible: true, list: res.list, selected: 0, partial: res.partial, style: res.style, top: caretTop(el) }
  void scrollSelectedIntoView()
}

/** 快捷键：无条件列出全部函数；filterByPartial=false 用于刚按下快捷键的那一刻 */
function showAllFuncs(filterByPartial: boolean) {
  const el = ta.value
  if (!el) return
  const res = computeCondCompletionAll(el.value, el.selectionStart, filterByPartial)
  if (res.list.length === 0) { hideAuto(); return }
  // 打开前已输入前缀（如 randI）时，默认跳到第一个匹配项：此时直接回车才是用户预期的函数
  const lower = res.partial.toLowerCase()
  const preferred = lower ? res.list.findIndex((it) => it.name.toLowerCase().startsWith(lower)) : -1
  auto.value = {
    visible: true, list: res.list, selected: preferred >= 0 ? preferred : 0,
    partial: res.partial, style: res.style, top: caretTop(el), forceAll: true,
  }
  void scrollSelectedIntoView()
}

/** 下拉定位：按光标所在行算 top（与原实现一致） */
function caretTop(el: HTMLTextAreaElement): number {
  const lineNo = el.value.slice(0, el.selectionStart).split('\n').length - 1
  return lineNo * 18 + 24
}

/** 键盘移动选中项 / 列表刷新后，把选中项滚进下拉可视区（全量列表 80+ 项，不滚动等于看不见） */
async function scrollSelectedIntoView() {
  await nextTick()
  const box = acEl.value
  const item = box?.querySelector('.cond-ac-selected') as HTMLElement | null
  if (!box || !item) return
  const headH = (box.querySelector('.cond-ac-head') as HTMLElement | null)?.offsetHeight || 0
  const top = item.offsetTop
  const bottom = top + item.offsetHeight
  if (top < box.scrollTop + headH) box.scrollTop = Math.max(0, top - headH)
  else if (bottom > box.scrollTop + box.clientHeight) box.scrollTop = bottom - box.clientHeight
}

function maybeCheckAuto() { updateAuto() }
function hideAuto() {
  auto.value.visible = false
  auto.value.forceAll = false
}

// 应用选中的函数/变量（带参数占位）
// 三个字段统一为编程语言风格：插入裸函数调用 funcName(arg1, arg2)，不包裹 {{}}
// 插入与前缀裁剪统一走 condFuncs.applyCondCompletion（三种触发形态的前缀规则只有一份实现）
function apply(item: CondItem) {
  const el = ta.value
  if (!el) return
  const val = props.modelValue || ''
  const pos = el.selectionStart
  const out = applyCondCompletion({ value: val, caret: pos, item, style: auto.value.style })
  emit('update:modelValue', out.value)
  el.value = out.value
  el.focus()
  hideAuto()
  el.setSelectionRange(out.selStart, out.selEnd)
}

function syncScroll(e: Event) {
  const el = e.target as HTMLElement
  const pre = el.previousElementSibling as HTMLElement
  if (pre) { pre.scrollTop = el.scrollTop; pre.scrollLeft = el.scrollLeft }
}

function onClickOutside(e: MouseEvent) {
  if (auto.value.visible && !(e.target as HTMLElement).closest('.cond-editor')) hideAuto()
}

onMounted(() => document.addEventListener('mousedown', onClickOutside))
onUnmounted(() => document.removeEventListener('mousedown', onClickOutside))
</script>

<style scoped>
.cond-editor { position: relative; flex: 1; min-width: 0; display: flex; flex-direction: column; }
.cond-highlight,
.cond-textarea {
  margin: 0;
  box-sizing: border-box;
  width: 100%;
  flex: 1;
  padding: 8px 10px;
  font-family: 'Cascadia Code', 'JetBrains Mono', Consolas, monospace;
  font-size: 12px;
  line-height: 18px;
  white-space: pre-wrap;
  word-break: break-all;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
}
.cond-highlight {
  position: absolute;
  top: 0; left: 0; right: 0;
  overflow: hidden;
  color: #1e293b;                 /* 关键：基础文字颜色可见（之前是透明导致白屏） */
  background: #fff;
  pointer-events: none;
  border-color: transparent;
  resize: none;                    /* 带 inputClass 时全局样式可能带 resize，高亮层不需要拉伸柄 */
}
.cond-textarea {
  position: relative;
  z-index: 1;
  resize: vertical;
  color: transparent;
  caret-color: #1e293b;
  background: transparent;
  overflow: auto;
}
.cond-textarea:focus { outline: none; border-color: #4a80f0; box-shadow: 0 0 0 3px rgba(74,128,240,0.12); }
/* 单行框（请求 URL）：不换行、去掉拉伸柄、只在横向滚动；滚动位置由 syncScroll 同步到高亮层 */
.cond-textarea.cond-singlerow { white-space: pre; overflow-x: auto; overflow-y: hidden; resize: none; }
.cond-highlight.cond-singlerow { white-space: pre; }

/* v-html 注入的高亮 span 必须用 :deep()，scoped 样式默认对注入内容不生效 */
.cond-highlight :deep(.cond-fn)  { color: #4f46e5; font-weight: 600; }
.cond-highlight :deep(.cond-var) { color: #0891b2; font-weight: 600; }
.cond-highlight :deep(.cond-op)  { color: #dc2626; font-weight: 600; }
/* 未知函数/变量 → 报错样式：红色 + 波浪下划线 */
.cond-highlight :deep(.cond-fn-err)  { color: #dc2626; font-weight: 600; text-decoration: underline wavy #f87171; text-underline-offset: 2px; }
.cond-highlight :deep(.cond-var-err) { color: #dc2626; font-weight: 600; text-decoration: underline wavy #f87171; text-underline-offset: 2px; }

/* 自动补全下拉 */
.cond-autocomplete {
  position: absolute;
  z-index: 30;
  min-width: 360px;
  max-width: 480px;
  max-height: 180px;
  overflow-y: auto;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  box-shadow: 0 8px 24px rgba(15,23,42,0.12);
  padding: 4px;
}
/* 快捷键打开的全量列表：候选多，给更高的可视区（普通前缀过滤只有少量候选，维持 180px） */
.cond-autocomplete.cond-ac-all { max-height: 300px; }
/* 全量列表顶部的粘性标题：总数 + 快捷键提示，滚动时始终可见 */
.cond-ac-head {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin: -4px -4px 4px;
  padding: 5px 10px;
  background: #f8fafc;
  border-bottom: 1px solid #eef2f7;
  border-radius: 8px 8px 0 0;
  font-size: 10px;
  color: #475569;
}
.cond-ac-head-keys { color: #94a3b8; white-space: nowrap; }
.cond-ac-item {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 5px 8px;
  border-radius: 5px;
  font-size: 12px;
  color: #334155;
  cursor: pointer;
}
.cond-ac-item:hover, .cond-ac-item.cond-ac-selected { background: #eef2ff; }
.cond-ac-item b { color: #4f46e5; font-family: Consolas, monospace; font-size: 12px; min-width: 90px; }
.cond-ac-sig { color: #94a3b8; font-size: 11px; font-family: Consolas, monospace; white-space: nowrap; }
.cond-ac-ret {
  color: #fff;
  background: #4a80f0;
  border-radius: 3px;
  font-size: 10px;
  padding: 1px 5px;
  flex-shrink: 0;
  font-family: Consolas, monospace;
}
.cond-ac-desc { color: #64748b; font-size: 11px; margin-left: auto; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.cond-ac-kind {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px; height: 16px;
  border-radius: 4px;
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
}
.cond-ac-kind-fn { background: #eef2ff; color: #4f46e5; }
.cond-ac-kind-var { background: #ecfeff; color: #0891b2; }
.cond-ac-empty { padding: 8px; font-size: 12px; color: #94a3b8; text-align: center; }
.cond-ac-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 5px 8px 2px;
  font-size: 10px;
  color: #cbd5e1;
  border-top: 1px solid #f1f5f9;
  margin-top: 2px;
}
.cond-ac-footer-esc { color: #94a3b8; }
.cond-ac-footer-keys { color: #cbd5e1; }

/* 下拉滚动条美化 */
.cond-autocomplete::-webkit-scrollbar { width: 6px; height: 6px; }
.cond-autocomplete::-webkit-scrollbar-track { background: transparent; }
.cond-autocomplete::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 3px; }
.cond-autocomplete::-webkit-scrollbar-thumb:hover { background: #94a3b8; }
.cond-textarea::-webkit-scrollbar { width: 6px; }
.cond-textarea::-webkit-scrollbar-thumb { background: #cbd5e1; border-radius: 3px; }
</style>
