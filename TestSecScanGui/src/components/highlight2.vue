<template>
  <div class="http-editor-container">
    <div class="header">
      <h3>{{ $t('common.httpEditorTitle') }}</h3>
    </div>

    <div class="controls">
      <!-- ... 保留你现有的 controls ... -->
    </div>

    <div class="editor-wrapper" :style="{ height: editorHeight + 'px' }">
      <textarea ref="editorElement"></textarea>
    </div>

    <div v-if="message" :class="['message', messageType]">
      {{ message }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, onMounted, onUnmounted, nextTick } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/http/http.js'
import 'codemirror/mode/javascript/javascript.js'
import 'codemirror/mode/xml/xml.js'
import 'codemirror/mode/htmlmixed/htmlmixed.js'
import 'codemirror/theme/monokai.css'
import 'codemirror/theme/material.css'
import 'codemirror/addon/edit/closebrackets.js'
import 'codemirror/addon/edit/matchbrackets.js'
import 'codemirror/addon/dialog/dialog.js'
import 'codemirror/addon/dialog/dialog.css'
import 'codemirror/addon/search/searchcursor.js'
import 'codemirror/addon/search/search.js'
import 'codemirror/addon/fold/foldcode.js'
import 'codemirror/addon/fold/foldgutter.js'
import 'codemirror/addon/fold/foldgutter.css'
import 'codemirror/addon/fold/brace-fold.js'


const { t } = useI18n()
const editorElement = ref<HTMLTextAreaElement | null>(null)
const editorHeight = ref<number>(400)
const selectedTheme = ref<string>('default')
const selectedMode = ref<string>('http')
const isReadonly = ref<boolean>(false)
const message = ref<string>('')
const messageType = ref<string>('success')

let editor: any = null
let markers: any[] = []
let highlightTimer: any = 0

function clearAllMarks(): void {
  if (!markers || markers.length === 0) return
  for (const m of markers) { try { m.clear() } catch (e) {} }
  markers = []
}

function posFromIndex(idx: number): any {
  return editor.posFromIndex(idx)
}

function addMarker(fromIdx: number, toIdx: number, className: string): void {
  try {
    const from = posFromIndex(fromIdx)
    const to = posFromIndex(toIdx)
    const marker = editor.markText(from, to, { className })
    markers.push(marker)
  } catch (e) {}
}

function scheduleHighlight(): void {
  if (highlightTimer) clearTimeout(highlightTimer)
  highlightTimer = setTimeout(() => { applyCustomHighlight() }, 150)
}

async function createEditor(): Promise<void> {
  await nextTick()
  editor = CodeMirror.fromTextArea(editorElement.value, {
    mode: 'http',
    theme: 'default',
    lineNumbers: true,
    lineWrapping: true,
    autoCloseBrackets: true,
    matchBrackets: true,
    foldGutter: true,
    gutters: ['CodeMirror-linenumbers', 'CodeMirror-foldgutter'],
    readOnly: false,
    scrollbarStyle: 'native',
    extraKeys: {
      'Ctrl-Space': 'autocomplete',
      'F11': (cm: any) => cm.setOption('fullScreen', !cm.getOption('fullScreen')),
      'Esc': (cm: any) => { if (cm.getOption('fullScreen')) cm.setOption('fullScreen', false) }
    }
  })
  editor.setSize('100%', editorHeight.value)
  editor.on('change', scheduleHighlight)
  loadSample()
  showMessage(t('common.editorLoaded'), 'success')
}

// 判断数据类型，返回 'json' / 'form' / 'html' / 'url'
function detectContentType(text: string): string {
  const ctMatch = text.match(/^Content-Type:\s*([^\r\n]+)/im)
  if (!ctMatch) return 'url'
  const ct = ctMatch[1].toLowerCase()
  if (ct.includes('json')) return 'json'
  if (ct.includes('x-www-form-urlencoded')) return 'form'
  if (ct.includes('html') || ct.includes('xml')) return 'html'
  return 'url'
}

function applyCustomHighlight(): void {
  if (!editor) return
  clearAllMarks()
  const text: string = editor.getValue()
  if (!text) return

  const methodRegex = /^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|TRACE|CONNECT)\b/igm
  let m: RegExpExecArray | null

  while ((m = methodRegex.exec(text)) !== null) {
    addMarker(m.index, m.index + m[0].length, 'http-method-highlight')
  }

  if (detectContentType(text) === 'json') {
    const jsonKeyRegex = /"([^"\\]*(\\.[^"\\]*)*)"\s*:/g
    while ((m = jsonKeyRegex.exec(text)) !== null) {
      const innerKeyMatch = /"([^"\\]*(\\.[^"\\]*)*)"/.exec(m[0])
      if (innerKeyMatch) {
        const innerStart = m.index + m[0].indexOf(innerKeyMatch[0])
        const innerEnd = innerStart + innerKeyMatch[0].length
        addMarker(innerStart, innerEnd, 'json-key-highlight')
      }
    }

    const jsonValueRegex = /:\s*"([^"\\]*(\\.[^"\\]*)*)"/g
    while ((m = jsonValueRegex.exec(text)) !== null) {
      const start = m.index + m[0].indexOf('"')
      const end = start + m[1].length + 2
      addMarker(start, end, 'json-value-highlight')
    }

    const jsonOtherValueRegex = /:\s*([-+]?\d+(\.\d+)?([eE][-+]?\d+)?|true|false|null)/g
    while ((m = jsonOtherValueRegex.exec(text)) !== null) {
      const start = m.index + m[0].indexOf(m[1])
      const end = start + m[1].length
      addMarker(start, end, 'json-value-highlight')
    }
  }

  const cookieRegex = /^(?:Cookie|Set-Cookie)\s*:\s*(.*)$/gim
  while ((m = cookieRegex.exec(text)) !== null) {
    const content = m[1]
    let offset = text.indexOf(content, m.index)
    const parts = content.split(';')
    let cursor = offset

    for (let part of parts) {
      const trimmed = part.trim()
      if (!trimmed) { cursor += part.length + 1; continue }

      const eq = trimmed.indexOf('=')
      if (eq > -1) {
        const key = trimmed.substring(0, eq).trim()
        const val = trimmed.substring(eq + 1).trim()

        const keyIdx = text.indexOf(key, cursor)
        if (keyIdx !== -1) addMarker(keyIdx, keyIdx + key.length, 'cookie-param-highlight')

        const eqIdx = keyIdx + key.length
        const valIdx = text.indexOf(val, eqIdx)
        if (valIdx !== -1) addMarker(valIdx, valIdx + val.length, 'cookie-value-highlight')
      }

      cursor += part.length + 1
    }
  }

  if (detectContentType(text) === 'form' || detectContentType(text) === 'url') {
    const kvRegex = /([A-Za-z0-9_\-\.%]+)=([^&\s\r\n;<>]+)/g
    while ((m = kvRegex.exec(text)) !== null) {
      const full = m[0]
      const key = m[1]
      const val = m[2]

      const keyIdx = m.index
      const valIdx = keyIdx + full.indexOf('=') + 1

      addMarker(keyIdx, keyIdx + key.length, 'post-param-highlight')
      addMarker(valIdx, valIdx + val.length, 'post-value-highlight')
    }
  }

  if (detectContentType(text) === 'html') {
    const tagRegex = /<\/?[a-zA-Z0-9\-]+/g
    while ((m = tagRegex.exec(text)) !== null) {
      addMarker(m.index, m.index + m[0].length, 'html-tag-highlight')
    }

    const attrRegex = /\s([a-zA-Z\-]+)=/g
    while ((m = attrRegex.exec(text)) !== null) {
      addMarker(m.index + 1, m.index + 1 + m[1].length, 'html-attr-highlight')
    }

    const attrValRegex = /=\s*"[^"]*"/g
    while ((m = attrValRegex.exec(text)) !== null) {
      const start = m.index + m[0].indexOf('"')
      const end = start + m[0].length - m[0].indexOf('"')
      addMarker(start, end, 'html-attr-value-highlight')
    }
  }
}

function loadSample(): void {
  if (!editor) return
  const sample: string = `POST /api/login HTTP/1.1
Host: api.example.com
Content-Type: application/json
Authorization: Bearer eyJhbGciOi...
Cookie: sessionId=abc123; userToken=xyz789; theme=dark; lang=zh-CN
User-Agent: MyApp/1.0.0

{
  "username": "admin",
  "password": "123456",
  "remember": true,
  "profile": {
    "name": "张三",
    "email": "zhangsan@example.com",
    "age": 30
  }
}

GET /api/users?page=1&limit=10&filter=active HTTP/1.1
Host: api.example.com

POST /api/upload HTTP/1.1
Host: api.example.com
Content-Type: text/html

<div class="container">
  <h1>标题</h1>
  <p>这是一个HTML示例</p>
</div>`
  editor.setValue(sample)
  scheduleHighlight()
  showMessage(t('common.sampleDataLoaded'), 'success')
}

// 其余函数（clearEditor / formatJson / copyContent / changeTheme / toggleReadonly / updateHeight / showMessage）保持原来逻辑
function clearEditor(): void { if (!editor) return; editor.setValue(''); clearAllMarks(); showMessage('编辑器已清空','success') }

function formatJson(): void {
  if (!editor) return
  try {
    const content: string = editor.getValue()
    // 简单按你的逻辑格式化 JSON 块（可复用你原先的）
    const lines: string[] = content.split('\n')
    let result: string[] = []
    let inJson: boolean = false
    let jsonLines: string[] = []
    let braceCount: number = 0

    for (let line of lines) {
      const trimmed: string = line.trim()
      if (trimmed.startsWith('{') && !inJson) {
        inJson = true
        jsonLines = [line]
        braceCount = (line.match(/\{/g) || []).length - (line.match(/\}/g) || []).length
      } else if (inJson) {
        jsonLines.push(line)
        braceCount += (line.match(/\{/g) || []).length
        braceCount -= (line.match(/\}/g) || []).length
        if (braceCount === 0) {
          try {
            const jsonStr: string = jsonLines.join('\n')
            const parsed: any = JSON.parse(jsonStr)
            const formatted: string = JSON.stringify(parsed, null, 2)
            result.push(formatted)
            inJson = false
            jsonLines = []
          } catch (e: any) {
            result.push(...jsonLines)
            inJson = false
            jsonLines = []
          }
        }
      } else {
        result.push(line)
      }
    }
    if (jsonLines.length > 0) result.push(...jsonLines)

    editor.setValue(result.join('\n'))
    scheduleHighlight()
    showMessage(t('common.jsonFormatDone'), 'success')
  } catch (error: any) {
    showMessage(t('common.formatFailedColon') + error.message, 'error')
  }
}

async function copyContent(): Promise<void> { if (!editor) return; try { await navigator.clipboard.writeText(editor.getValue()); showMessage(t('AiAgent.Page.CopiedToClipboard'),'success') } catch(e: any){ showMessage(t('common.copyFailed'),'error') }
}

function changeTheme(): void { if (!editor) return; editor.setOption('theme',selectedTheme.value); scheduleHighlight() }

function toggleReadonly(): void { if (!editor) return; editor.setOption('readOnly',isReadonly.value); showMessage(isReadonly.value?t('common.readOnlyOn'):t('common.readOnlyOff'),'success') }

function updateHeight(): void { if (!editor) return; editor.setSize('100%',editorHeight.value) }

function showMessage(text: string, type: string = 'success'): void { message.value=text; messageType.value=type; setTimeout(()=>{message.value=''},3000) }

onMounted(()=>{ createEditor() })

onUnmounted(()=>{ if(editor) editor.toTextArea() })

defineExpose({
  getValue: (): string => editor? editor.getValue(): '',
    setValue: (value: string): void => { if(editor){ editor.setValue(value); scheduleHighlight() } },
clear: clearEditor,
    format: formatJson,
    focus: (): void => { if(editor) editor.focus() }
})
</script>

<style scoped>
.editor-wrapper { border:1px solid #ddd; border-radius:4px; overflow:hidden }
:deep(.CodeMirror){ height:100% !important }
:deep(.CodeMirror-scroll){ height:100% !important; overflow:auto !important }
:deep(.http-method-highlight){ background:#d73a49 !important;color:white !important;font-weight:bold;padding:1px 4px;border-radius:3px }
:deep(.json-key-highlight){ color:#0066cc !important;font-weight:bold }
:deep(.json-value-highlight){ color:#22863a !important }
:deep(.cookie-param-highlight),:deep(.post-param-highlight){ color:#0066cc !important;font-weight:bold }
:deep(.cookie-value-highlight),:deep(.post-value-highlight){ color:#d73a49 !important }
:deep(.html-tag-highlight){ color:#6f42c1 !important;font-weight:bold }
:deep(.html-attr-highlight){ color:#d73a49 !important;font-weight:bold }
:deep(.html-attr-value-highlight){ color:#22863a !important }
</style>
