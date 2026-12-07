<!--
  EncodingEditor.vue
  编码/解码工具的高亮编辑器（基于 CodeMirror 5）

  职责：
    - 输入框/输出框通用（readonly 属性区分）
    - 自动代码高亮：JSON（application/json）/ HTML(htmlmixed) / JavaScript
    - 空态时展示"输入文本，或将文件拖入此处..." + 编码/解码流程图
    - 支持文件拖放（输入框）与右键菜单事件转发（由父组件统一处理）
-->
<template>
  <div class="editor-wrap" :class="{ 'editor-wrap--readonly': readonly, 'editor-wrap--json': isJsonMode }">
    <!-- CodeMirror 挂载点 -->
    <div ref="hostRef" class="cm-host"></div>

    <!-- 空态提示：占位文字下方展示编码/解码流程图（仅输入框、内容为空时显示） -->
    <div v-if="showFlowHint && !readonly && !modelValue" class="input-flow-hint" aria-hidden="true">
      <div class="flow-hint-title">{{ $t('common.Ph.dropTextOrFile') }}</div>
      <div class="flow-section">
        <div class="flow-label">{{ $t('Enc.Label.EncodeFlow') }}</div>
        <div class="flow-row">
          <span class="flow-step">{{ $t('Enc.Label.OriginalText') }}</span>
          <span class="flow-arrow">{{ $t('Enc.Label.InEncodingArrow') }}</span>
          <span class="flow-step">{{ $t('Enc.Label.Bytes') }}</span>
          <span class="flow-arrow">──▶</span>
          <span class="flow-step">{{ $t('Enc.Field.EncodeAlgo') }}</span>
          <span class="flow-arrow">──▶</span>
          <span class="flow-step">{{ $t('Enc.Field.ShowResult') }}</span>
        </div>
      </div>
      <div class="flow-section">
        <div class="flow-label">{{ $t('Enc.Label.DecodeFlow') }}</div>
        <div class="flow-row">
          <span class="flow-step">{{ $t('Enc.Field.EncodedText') }}</span>
          <span class="flow-arrow">{{ $t('Enc.Label.InEncodingArrow') }}</span>
          <span class="flow-step">{{ $t('Enc.Label.Bytes') }}</span>
          <span class="flow-arrow">──▶</span>
          <span class="flow-step">{{ $t('Enc.Field.DecodeAlgo') }}</span>
          <span class="flow-arrow">──▶</span>
          <span class="flow-step">{{ $t('Enc.Label.RestoreBytes') }}</span>
          <span class="flow-arrow">{{ $t('Enc.Label.OutEncodingArrow') }}</span>
          <span class="flow-step">{{ $t('Enc.Field.ShowResult') }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/javascript/javascript'
import 'codemirror/mode/xml/xml'
import 'codemirror/mode/htmlmixed/htmlmixed'
import 'codemirror/mode/css/css'
import 'codemirror/addon/display/placeholder'


const { t } = useI18n()
const props = defineProps<{
  modelValue: string
  readonly?: boolean
  placeholder?: string
  showFlowHint?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'context-menu', payload: { event: MouseEvent; selectedText: string; cursorLine: number; cursorCh: number }): void
  (e: 'file-drop', path: string): void
}>()

const hostRef = ref<HTMLElement | null>(null)
let cm: CodeMirror.Editor | null = null
let resizeObserver: ResizeObserver | null = null

// 当前内容是否为 JSON 模式。仅 JSON 模式启用定制配色，避免影响 JS/HTML 高亮。
const isJsonMode = computed<boolean>(() => detectMode(props.modelValue ?? '') === 'application/json')

/**
 * 根据内容自动选择高亮模式：
 *   { / [ 开头 → JSON；含 HTML 标签 → htmlmixed；其余 → JavaScript
 */
function detectMode(text: string): string {
  const t = text.trim()
  if (!t) return 'javascript'
  if (t.startsWith('{') || t.startsWith('[')) return 'application/json'
  if (/<[a-zA-Z!/][\s\S]*>[\s\S]*<\/[a-zA-Z]/.test(t)) return 'htmlmixed'
  return 'javascript'
}

/** 刷新 CodeMirror 布局（父组件拖动分隔条 / 窗口尺寸变化时调用） */
function refresh(): void {
  cm?.refresh()
}

onMounted(() => {
  if (!hostRef.value) return

  cm = CodeMirror(hostRef.value, {
    value: props.modelValue ?? '',
    mode: detectMode(props.modelValue ?? ''),
    lineNumbers: true,
    lineWrapping: true,
    readOnly: props.readonly ? true : false,
    // 输入框开启空态流程图时，占位文字由 input-flow-hint 展示，
    // 这里不再交给 CodeMirror placeholder，避免两层相同文字叠加产生重影。
    placeholder: props.showFlowHint ? '' : (props.placeholder ?? ''),
    styleActiveLine: false,
    autoCloseBrackets: false,
    dragDrop: false, // 禁用 CodeMirror 默认拖放，避免拖入大文件时其内部 FileReader 读取整个文件卡死
  })

  // 内容变化 → 通知父组件（避免死循环：仅当外部值不同时才回写）
  cm.on('change', () => {
    if (cm && cm.getValue() !== props.modelValue) {
      emit('update:modelValue', cm.getValue())
    }
  })

  // 右键菜单：把事件 + 选中文本交给父组件处理
  cm.getWrapperElement().addEventListener('contextmenu', (e: MouseEvent) => {
    e.preventDefault()
    const from = cm?.getCursor('from')
    emit('context-menu', {
      event: e,
      selectedText: cm?.getSelection() ?? '',
      cursorLine: from?.line ?? 0,
      cursorCh: from?.ch ?? 0,
    })
  })

  // 文件拖放：只取 Electron 的 File.path（不读内容），交给主进程按需读取
  cm.getWrapperElement().addEventListener('drop', (e: DragEvent) => {
    e.preventDefault()
    e.stopPropagation()
    try {
      const file = e.dataTransfer?.files?.[0]
      const path = (file as any)?.path
      if (path) emit('file-drop', path)
    } catch (err) {
      console.error('文件拖放处理失败:', err)
    }
  })
  cm.getWrapperElement().addEventListener('dragover', (e: DragEvent) => {
    e.preventDefault()
    e.stopPropagation()
  })

  // 布局变化时刷新（分隔条拖动 / 窗口缩放）
  resizeObserver = new ResizeObserver(() => refresh())
  resizeObserver.observe(hostRef.value)
})

// 外部值变化 → 回写编辑器（光标位置尽量保持）
watch(() => props.modelValue, (val: string) => {
  if (cm && cm.getValue() !== (val ?? '')) {
    cm.setValue(val ?? '')
  }
})

// 内容变化 → 更新高亮模式（JSON/HTML/JS 自动切换）
watch(() => props.modelValue, (val: string) => {
  cm?.setOption('mode', detectMode(val ?? ''))
})

// 只读切换
watch(() => props.readonly, (val: boolean | undefined) => {
  cm?.setOption('readOnly', val ? 'nocursor' : false)
})

// 占位符切换
watch(() => props.placeholder, (val: string | undefined) => {
  cm?.setOption('placeholder', props.showFlowHint ? '' : (val ?? ''))
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  cm?.getWrapperElement().remove()
  cm = null
})
</script>

<style scoped>
/* ========================================
   编辑器容器
======================================== */
.editor-wrap {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
}

.cm-host {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  border: 1px solid #d1d5db;
  border-radius: 8px;
  background: #ffffff;
}

.cm-host:focus-within {
  border-color: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59, 130, 246, .15);
}

/* CodeMirror 内部撑满容器 */
:deep(.CodeMirror) {
  height: 100%;
  font-family: Consolas, Menlo, monospace;
  font-size: 13px;
  line-height: 1.55;
  color: #374151;
}

:deep(.CodeMirror-scroll) {
  overflow: auto;
  scrollbar-width: thin;
  scrollbar-color: #cbd5e1 #f8fafc;
}

/* CodeMirror 5 实际显示的原生滚动条位于 vscrollbar/hscrollbar 上；
   这里单独覆盖，避免只美化内层 .CodeMirror-scroll 导致仍显示系统默认滚动条。 */
:deep(.CodeMirror-vscrollbar),
:deep(.CodeMirror-hscrollbar) {
  scrollbar-width: thin;
  scrollbar-color: #cbd5e1 #f8fafc;
}

:deep(.CodeMirror-gutters) {
  background: #f8fafc;
  border-right: 1px solid #e5e7eb;
}

:deep(.CodeMirror-linenumber) {
  color: #9ca3af;
}

:deep(.CodeMirror-placeholder) {
  color: #9ca3af !important;
}

/* ========================================
   JSON 定制配色（参考 ReplayHTTP.vue）
======================================== */
.editor-wrap--json :deep(.cm-property) {
  color: #0066cc !important;
  font-weight: bold;
}

.editor-wrap--json :deep(.cm-string) {
  color: #3c881b !important;
}

.editor-wrap--json :deep(.cm-number) {
  color: #ff2525 !important;
}

.editor-wrap--json :deep(.cm-atom) {
  color: #0222fd !important;
  font-weight: 500;
}

.editor-wrap--json :deep(.cm-null) {
  color: #569cd6 !important;
}

/* 确保 JSON key 即使同时带有 cm-string 也保持亮蓝色 */
.editor-wrap--json :deep(.cm-property) {
  color: #0066cc !important;
  font-weight: bold;
}

/* ========================================
   编辑器滚动条美化（CodeMirror 原生滚动容器）
======================================== */
:deep(.CodeMirror-scroll::-webkit-scrollbar) {
  width: 10px;
  height: 10px;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar) {
  width: 10px;
  height: 10px;
}

:deep(.CodeMirror-scroll::-webkit-scrollbar-track) {
  background: #f8fafc;
  border-radius: 999px;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar-track),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar-track) {
  background: #f8fafc;
  border-radius: 999px;
}

:deep(.CodeMirror-scroll::-webkit-scrollbar-thumb) {
  background: linear-gradient(180deg, #cbd5e1 0%, #94a3b8 100%);
  border: 2px solid #f8fafc;
  border-radius: 999px;
  background-clip: padding-box;
  transition: background .2s ease, box-shadow .2s ease;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar-thumb),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar-thumb) {
  background: linear-gradient(180deg, #cbd5e1 0%, #94a3b8 100%);
  border: 2px solid #f8fafc;
  border-radius: 999px;
  background-clip: padding-box;
  transition: background .2s ease, box-shadow .2s ease;
}

:deep(.CodeMirror-scroll::-webkit-scrollbar-thumb:hover) {
  background: linear-gradient(180deg, #60a5fa 0%, #3b82f6 100%);
  background-clip: padding-box;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar-thumb:hover),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar-thumb:hover) {
  background: linear-gradient(180deg, #60a5fa 0%, #3b82f6 100%);
  background-clip: padding-box;
}

:deep(.CodeMirror-scroll::-webkit-scrollbar-thumb:active) {
  background: #2563eb;
  background-clip: padding-box;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar-thumb:active),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar-thumb:active) {
  background: #2563eb;
  background-clip: padding-box;
}

:deep(.CodeMirror-scroll::-webkit-scrollbar-corner) {
  background: transparent;
}

:deep(.CodeMirror-vscrollbar::-webkit-scrollbar-corner),
:deep(.CodeMirror-hscrollbar::-webkit-scrollbar-corner) {
  background: transparent;
}

:deep(.CodeMirror-scrollbar-filler) {
  background: #f8fafc;
}

/* ========================================
   空态流程图提示
======================================== */
.input-flow-hint {
  position: absolute;
  top: 10px;
  /* 左侧偏移需避开 CodeMirror 行号 gutter（默认约 30px），
     否则「编码流程/原文/解码流程/编码文本」会与行号重叠 */
  left: 44px;
  right: 12px;
  z-index: 2;
  pointer-events: none;
  user-select: none;
}

.flow-hint-title {
  font-size: 13px;
  color: #9ca3af;
  margin-bottom: 14px;
}

.flow-section {
  margin-bottom: 12px;
}

.flow-label {
  font-size: 12px;
  font-weight: 600;
  color: #6b7280;
  margin-bottom: 6px;
}

.flow-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.flow-step {
  border: 1px solid #d1d5db;
  background: #f8fafc;
  color: #374151;
  border-radius: 6px;
  padding: 3px 8px;
  font-size: 12px;
  white-space: nowrap;
}

.flow-arrow {
  color: #3b82f6;
  font-size: 12px;
  white-space: nowrap;
}
</style>
