<!--
  MdEditorPane.vue —— Markdown 编辑/预览通用组件（2026-09-26 从 MdRenderPanel 封装）
  三个视图模式（右上切换，**默认预览**）：
    - preview：渲染后的富文本（默认；在渲染态直接粘贴图片即可插图）
    - rich：所见即所得编辑（工具栏可调标题大小/加粗/列表/链接/图片，H1-H3/加粗/列表…）
    - source：编辑原文（Markdown 源码）
  图片：组件任意模式**粘贴截图**都会经 `uploadImage` 回调上传并把引用插入光标处/文末；
        `uploadImage(file) => Promise<string>` 由使用方提供（如插件详情：上传到插件包 images/ 返回 tss-plugin:// URL）。
  用法：<MdEditorPane v-model="md" :upload-image="fn" />
-->
<template>
  <div class="mdep">
    <div class="mdep-toolbar">
      <button class="mdep-mode-btn" :class="{ 'mdep-mode-btn--active': mode === 'preview' }" @click="setMode('preview')">{{ $t('Enc.Action.Preview') }}</button>
      <button class="mdep-mode-btn" :class="{ 'mdep-mode-btn--active': mode === 'rich' }" @click="setMode('rich')">{{ $t('common.edit') }}</button>
      <button class="mdep-mode-btn" :class="{ 'mdep-mode-btn--active': mode === 'source' }" @click="setMode('source')">{{ $t('common.source') }}</button>
      <span class="mdep-spacer"></span>
      <button v-if="uploadImage" class="mdep-mode-btn" @click="pickImage">{{ $t('PluginStore.Action.PickImage') }}</button>
      <input ref="imageInputEl" type="file" accept="image/png,image/jpeg,image/gif,image/webp,image/svg+xml" multiple hidden @change="onImagesChosen">
    </div>

    <!-- 富文本工具栏（rich 模式） -->
    <div v-if="mode === 'rich'" class="mdep-rich-toolbar">
      <button class="mdep-tool-btn" :title="$t('Enc.Md.H1')" @mousedown.prevent @click="execFormatBlock('h1')">H1</button>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.H2')" @mousedown.prevent @click="execFormatBlock('h2')">H2</button>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.H3')" @mousedown.prevent @click="execFormatBlock('h3')">H3</button>
      <span class="mdep-tool-sep"></span>
      <button class="mdep-tool-btn mdep-tool-btn--strong" :title="$t('Enc.Md.Bold')" @mousedown.prevent @click="execCommand('bold')">B</button>
      <button class="mdep-tool-btn mdep-tool-btn--em" :title="$t('Enc.Md.Italic')" @mousedown.prevent @click="execCommand('italic')">I</button>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.CodeBlock')" @mousedown.prevent @click="execFormatBlock('pre')">code</button>
      <span class="mdep-tool-sep"></span>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.UnorderedList')" @mousedown.prevent @click="execCommand('insertUnorderedList')">• {{ $t('Enc.Md.BulletExample') }}</button>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.OrderedList')" @mousedown.prevent @click="execCommand('insertOrderedList')">1. {{ $t('Enc.Md.ListExample') }}</button>
      <span class="mdep-tool-sep"></span>
      <button class="mdep-tool-btn" :title="$t('Enc.Md.Link')" @mousedown.prevent @click="execLink">{{ $t('Enc.Md.Link') }}</button>
    </div>

    <div class="mdep-body" @paste="onPaste">
      <!-- 预览（默认） -->
      <div v-if="mode === 'preview'" class="mdep-view mdep-view--preview" v-html="previewHtml"></div>
      <!-- 所见即所得 -->
      <div
          v-else-if="mode === 'rich'"
          ref="richEl"
          class="mdep-view mdep-view--rich"
          contenteditable="true"
          spellcheck="false"
          @input="onRichInput"
          @keydown="onRichKeydown"
      ></div>
      <!-- 编辑原文 -->
      <textarea
          v-else
          v-model="sourceDraft"
          class="mdep-view mdep-view--source"
          :placeholder="placeholder"
          spellcheck="false"
          @input="emitSource"
      ></textarea>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, nextTick, onMounted } from 'vue'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  /** 图片上传回调（粘贴/选择图片时调用），返回图片引用 URL；不传则粘贴插入 base64 dataURL */
  uploadImage?: (file: File) => Promise<string>
  /** 初始视图模式（默认 preview 渲染态） */
  initialMode?: 'preview' | 'rich' | 'source'
}>(), { placeholder: '', initialMode: 'preview' })

const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const mode = ref<'preview' | 'rich' | 'source'>(props.initialMode)
const richEl = ref<HTMLElement | null>(null)
const imageInputEl = ref<HTMLInputElement | null>(null)

// 内部草稿：source 模式编辑用；preview/rich 以 props.modelValue 为准
const sourceDraft = ref(props.modelValue || '')
let lastEmitted = props.modelValue || ''

// ── 渲染（轻量 Markdown，与 MdRenderPanel 同一套口径）──
function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}
function renderInline(s: string): string {
  s = escapeHtml(s)
  s = s.replace(/`([^`]+)`/g, '<code>$1</code>')
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>')
  s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, '<img alt="$1" src="$2">')
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2" target="_blank">$1</a>')
  return s
}
function renderMarkdown(md: string): string {
  const lines = md.replace(/\r\n/g, '\n').split('\n')
  const html: string[] = []
  let inCode = false
  let codeBuf: string[] = []
  const flushCode = (): void => {
    if (codeBuf.length) {
      html.push('<pre><code>' + escapeHtml(codeBuf.join('\n')) + '</code></pre>')
      codeBuf = []
    }
  }
  for (const line of lines) {
    if (line.trim().startsWith('```')) {
      if (inCode) { flushCode(); inCode = false } else inCode = true
      continue
    }
    if (inCode) { codeBuf.push(line); continue }
    const t = line.trim()
    if (!t) { flushCode(); continue }
    const h = t.match(/^(#{1,6})\s+(.*)$/)
    if (h) { html.push(`<h${h[1].length}>${renderInline(h[2])}</h${h[1].length}>`); continue }
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(t)) { html.push('<hr>'); continue }
    if (t.startsWith('>')) { html.push('<blockquote>' + renderInline(t.replace(/^>\s?/, '')) + '</blockquote>'); continue }
    if (/^[-*+]\s+/.test(t)) { html.push('<ul><li>' + renderInline(t.replace(/^[-*+]\s+/, '')) + '</li></ul>'); continue }
    if (/^\d+\.\s+/.test(t)) { html.push('<ol><li>' + renderInline(t.replace(/^\d+\.\s+/, '')) + '</li></ol>'); continue }
    html.push('<p>' + renderInline(line) + '</p>')
  }
  flushCode()
  return html.join('\n')
}

const previewHtml = computed(() => renderMarkdown(props.modelValue || ''))

// ── 模式切换（切换时把内容在 HTML/MD 之间同步）──
function htmlToMarkdown(html: string): string {
  const doc = new DOMParser().parseFromString(html, 'text/html')
  return elementToMarkdown(doc.body).trim()
}
function nodeToMarkdown(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent || ''
  if (node.nodeType === Node.ELEMENT_NODE) return elementToMarkdown(node as Element)
  return ''
}
function elementToMarkdown(el: Element): string {
  const tag = el.tagName.toLowerCase()
  const childText = Array.from(el.childNodes).map(nodeToMarkdown).join('')
  switch (tag) {
    case 'h1': return '# ' + childText.trim() + '\n'
    case 'h2': return '## ' + childText.trim() + '\n'
    case 'h3': return '### ' + childText.trim() + '\n'
    case 'h4': return '#### ' + childText.trim() + '\n'
    case 'h5': return '##### ' + childText.trim() + '\n'
    case 'h6': return '###### ' + childText.trim() + '\n'
    case 'strong': case 'b': return '**' + childText + '**'
    case 'em': case 'i': return '*' + childText + '*'
    case 'code': return '`' + childText + '`'
    case 'pre': {
      const codeEl = el.querySelector('code')
      let inner = childText
      if (codeEl) {
        inner = Array.from(codeEl.childNodes).map((n) => {
          if (n.nodeType === Node.ELEMENT_NODE && (n as Element).tagName.toLowerCase() === 'br') return '\n'
          return nodeToMarkdown(n)
        }).join('')
      }
      return '```\n' + inner.replace(/\n$/, '') + '\n```\n'
    }
    case 'a': return '[' + childText + '](' + (el.getAttribute('href') || '') + ')'
    case 'img': return '![' + (el.getAttribute('alt') || '') + '](' + (el.getAttribute('src') || '') + ')'
    case 'ul': return listItemsToMarkdown(el, false)
    case 'ol': return listItemsToMarkdown(el, true)
    case 'blockquote': return '> ' + childText.replace(/\n/g, '\n> ') + '\n'
    case 'hr': return '---\n'
    case 'br': return '\n'
    case 'p': return childText + '\n\n'
    case 'div': return childText + '\n'
    case 'li': return childText
    default: return childText
  }
}
function listItemsToMarkdown(listEl: Element, ordered: boolean): string {
  const items = Array.from(listEl.children).filter((c) => c.tagName.toLowerCase() === 'li')
  return items.map((li, i) => {
    const content = Array.from(li.childNodes).map(nodeToMarkdown).join('').trim()
    return ordered ? `${i + 1}. ${content}` : `- ${content}`
  }).join('\n') + '\n'
}

function emitValue(v: string): void {
  if (v === lastEmitted) return
  lastEmitted = v
  emit('update:modelValue', v)
}

function setMode(next: 'preview' | 'rich' | 'source'): void {
  if (next === mode.value) return
  // 离开 rich：HTML 同步回 markdown 并对外 emit
  if (mode.value === 'rich' && richEl.value) {
    emitValue(htmlToMarkdown(richEl.value.innerHTML))
  }
  mode.value = next
  if (next === 'source') sourceDraft.value = lastEmitted
  if (next === 'rich') {
    nextTick(() => {
      if (richEl.value) richEl.value.innerHTML = renderMarkdown(lastEmitted)
    })
  }
}

function onRichInput(): void {
  if (richEl.value) emitValue(htmlToMarkdown(richEl.value.innerHTML))
}

/** 代码块（pre）内按回车插入换行而不是拆块 */
function onRichKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Enter') return
  const sel = window.getSelection()
  if (!sel || !sel.rangeCount) return
  const range = sel.getRangeAt(0)
  const node = sel.anchorNode
  const el = node && node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node?.parentElement
  if (!el || !el.closest('pre')) return
  e.preventDefault()
  const br = document.createElement('br')
  range.deleteContents()
  range.insertNode(br)
  range.setStartAfter(br)
  range.collapse(true)
  sel.removeAllRanges()
  sel.addRange(range)
}

function execCommand(cmd: string, value?: string): void {
  richEl.value?.focus()
  document.execCommand(cmd, false, value)
}
function execFormatBlock(tag: string): void {
  richEl.value?.focus()
  document.execCommand('formatBlock', false, tag)
}
async function execLink(): Promise<void> {
  const url = window.prompt(t('Enc.Ph.LinkUrl'), 'https://')
  if (!url) return
  richEl.value?.focus()
  document.execCommand('createLink', false, url)
}

// ── 图片：粘贴/选择 → uploadImage 上传 → 插入引用 ──
function insertMarkdownText(text: string): void {
  if (mode.value === 'source') {
    const el = document.querySelector('.mdep-view--source') as HTMLTextAreaElement | null
    if (el && el.selectionStart != null) {
      const start = el.selectionStart
      sourceDraft.value = sourceDraft.value.slice(0, start) + text + sourceDraft.value.slice(el.selectionEnd ?? start)
      emitValue(sourceDraft.value)
      return
    }
    sourceDraft.value += text
    emitValue(sourceDraft.value)
    return
  }
  if (mode.value === 'rich' && richEl.value) {
    richEl.value.focus()
    document.execCommand('insertImage', false, extractUrl(text))
    emitValue(htmlToMarkdown(richEl.value.innerHTML))
    return
  }
  // preview：追加到文末
  emitValue((props.modelValue || '').replace(/\n+$/, '') + '\n\n' + text + '\n')
}

function extractUrl(mdImageLine: string): string {
  const m = mdImageLine.match(/\(([^)]+)\)/)
  return m ? m[1] : ''
}

let pasteSeq = 0
async function handleImageFile(file: File): Promise<void> {
  let url = ''
  if (props.uploadImage) {
    url = await props.uploadImage(file)
  } else {
    const buf = new Uint8Array(await file.arrayBuffer())
    let bin = ''
    for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000))
    url = 'data:' + file.type + ';base64,' + btoa(bin)
  }
  pasteSeq++
  const alt = 'image-' + pasteSeq
  insertMarkdownText('\n![' + alt + '](' + url + ')\n')
}

function onPaste(e: ClipboardEvent): void {
  const items = e.clipboardData?.items || []
  for (const it of items) {
    if (it.kind === 'file' && it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) {
        e.preventDefault()
        void handleImageFile(new File([f], 'paste-' + Date.now() + '.png', { type: f.type }))
      }
      return
    }
  }
  // 非图片粘贴在 rich 模式由 contenteditable 原生处理
}

function pickImage(): void { imageInputEl.value?.click() }
async function onImagesChosen(e: Event): Promise<void> {
  const input = e.target as HTMLInputElement
  for (const f of Array.from(input.files || [])) {
    await handleImageFile(f)
  }
  input.value = ''
}

// 外部 modelValue 变化（如导入 md）→ 同步内部视图
watch(() => props.modelValue, (v) => {
  if (v !== lastEmitted) {
    lastEmitted = v || ''
    sourceDraft.value = v || ''
    if (mode.value === 'rich' && richEl.value) richEl.value.innerHTML = renderMarkdown(lastEmitted)
  }
})

onMounted(() => {
  if (mode.value === 'rich' && richEl.value) richEl.value.innerHTML = renderMarkdown(lastEmitted)
})
</script>

<style scoped>
.mdep { display: flex; flex-direction: column; width: 100%; height: 100%; min-height: 0; overflow: hidden; border: 1px solid #e2e8f0; border-radius: 10px; background: #fff; }
.mdep-toolbar { display: flex; align-items: center; gap: 4px; padding: 6px 10px; border-bottom: 1px solid #eef2f7; background: #f8fafc; }
.mdep-mode-btn { padding: 4px 12px; border: 1px solid transparent; border-radius: 6px; background: transparent; color: #64748b; cursor: pointer; font-size: 12px; }
.mdep-mode-btn:hover { background: #eef2f7; color: #1e293b; }
.mdep-mode-btn--active { background: #eff6ff; border-color: #bfdbfe; color: #1d4ed8; font-weight: 600; }
.mdep-spacer { flex: 1 1 auto; }

.mdep-rich-toolbar { display: flex; align-items: center; gap: 2px; padding: 5px 10px; border-bottom: 1px solid #eef2f7; background: #fafbfc; flex-wrap: wrap; }
.mdep-tool-btn { height: 26px; padding: 0 8px; border: 1px solid transparent; border-radius: 5px; background: transparent; color: #4b5563; cursor: pointer; font-size: 12px; }
.mdep-tool-btn:hover { background: #eef2f7; }
.mdep-tool-btn--strong { font-weight: 700; }
.mdep-tool-btn--em { font-style: italic; }
.mdep-tool-sep { width: 1px; height: 18px; background: #e5e7eb; margin: 0 4px; }

.mdep-body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
.mdep-view { flex: 1 1 auto; min-height: 0; overflow: auto; }
.mdep-view--preview { padding: 12px 16px; line-height: 1.75; color: #1e293b; font-size: 13.5px; }
.mdep-view--preview :deep(h1), .mdep-view--preview :deep(h2), .mdep-view--preview :deep(h3) { margin: 14px 0 8px; color: #0f172a; }
.mdep-view--preview :deep(h1) { font-size: 22px; }
.mdep-view--preview :deep(h2) { font-size: 18px; }
.mdep-view--preview :deep(h3) { font-size: 16px; }
.mdep-view--preview :deep(pre) { background: #f3f4f6; border-radius: 6px; padding: 10px; overflow: auto; }
.mdep-view--preview :deep(code) { background: #f3f4f6; border-radius: 4px; padding: 1px 4px; font-family: Consolas, Menlo, monospace; font-size: 12.5px; }
.mdep-view--preview :deep(blockquote) { border-left: 3px solid #d1d5db; padding-left: 12px; color: #6b7280; margin: 8px 0; }
.mdep-view--preview :deep(img) { max-width: 100%; border-radius: 6px; }
.mdep-view--preview :deep(table) { border-collapse: collapse; }
.mdep-view--preview :deep(table td), .mdep-view--preview :deep(table th) { border: 1px solid #e2e8f0; padding: 3px 8px; }

.mdep-view--rich { padding: 12px 16px; line-height: 1.7; color: #1e293b; font-size: 13.5px; outline: none; }
.mdep-view--rich:focus { box-shadow: inset 0 0 0 2px rgba(59, 130, 246, .12); }
.mdep-view--rich :deep(h1), .mdep-view--rich :deep(h2), .mdep-view--rich :deep(h3) { margin: 14px 0 8px; }
.mdep-view--rich :deep(h1) { font-size: 22px; }
.mdep-view--rich :deep(h2) { font-size: 18px; }
.mdep-view--rich :deep(h3) { font-size: 16px; }
.mdep-view--rich :deep(pre) { background: #f3f4f6; border-radius: 6px; padding: 10px; }
.mdep-view--rich :deep(img) { max-width: 100%; }

.mdep-view--source { border: none; outline: none; resize: none; padding: 12px 14px; font-family: Consolas, Menlo, monospace; font-size: 12.5px; line-height: 1.7; color: #111827; background: #fafbfc; box-sizing: border-box; }
</style>
