<template>
  <div class="go-config-content">
    <!-- 工具栏 -->
    <div class="go-config-toolbar">
      <div class="go-config-subtabs">
        <button class="go-subtab" :class="{ 'go-subtab-active': subTab === 'source' }" @click="subTab = 'source'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
          {{ $t('VulnGo.Tab.Source') }}
        </button>
        <button class="go-subtab" :class="{ 'go-subtab-active': subTab === 'meta' }" @click="subTab = 'meta'">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>
          {{ $t('VulnWasm.Field.Metadata') }}
        </button>
      </div>
      <span class="go-config-spacer"></span>
      <label class="go-config-smart-paste-label">
        <input type="checkbox" v-model="autoSyncMeta">
        <span>{{ $t('VulnGo.Label.MetaAutoSync') }}</span>
      </label>
      <button class="go-btn go-btn-info" @click="parseMetaFromCode">{{ $t('VulnGo.Action.ParseMetaFromCode') }}</button>
      <button class="go-btn go-btn-secondary" @click="syncMetaToCode">{{ $t('VulnGo.Action.SyncMetaToCode') }}</button>
      <button class="go-btn go-btn-warning" @click="loadSample">{{ $t('VulnGo.Action.LoadSample') }}</button>
      <button class="go-btn go-btn-success" @click="saveSource">{{ $t('common.save') }}</button>
      <button class="go-btn go-btn-success" @click="saveToVulnDb">{{ $t('VulnWasm.Action.AddSaveVuln') }}</button>
    </div>

    <!-- 内容区：按子标签页切换 -->
    <div class="go-config-main">
      <!-- 子标签页一：Go 源码编辑器（语法高亮 + 全屏） -->
      <div v-show="subTab === 'source'" class="go-config-editor" :class="{ 'go-editor-fullscreen': fullscreen }">
        <div class="go-editor-head">
          <span class="go-config-section-title">{{ $t('VulnGo.Title.HotReloadSource') }}</span>
          <button class="go-btn go-btn-secondary go-btn-xs" @click="toggleFullscreen">
            {{ fullscreen ? $t('Enc.Action.ExitFullscreenEsc') : $t('VulnWasm.Action.FullscreenDot') }}
          </button>
        </div>
        <div class="go-editor-wrap">
          <textarea ref="editorEl" class="go-editor-textarea" spellcheck="false"></textarea>
        </div>
        <div class="go-config-hint">{{ $t('VulnGo.Hint.Yaegi') }}</div>
      </div>

      <!-- 子标签页二：漏洞元数据表单 -->
      <div v-show="subTab === 'meta'" class="go-config-meta">
        <div class="go-config-section-title">{{ $t('VulnWasm.Field.MetadataComment') }}</div>
        <div class="go-meta-grid">
          <label class="go-meta-field"><span>{{ $t('common.vulnName') }}</span>
            <input v-model="metaForm.Name" :placeholder="$t('VulnWasm.Ph.ExampleSql')">
          </label>
          <label class="go-meta-field"><span>{{ $t('common.level') }}</span>
            <select v-model="metaForm.Level">
              <option value="critical">{{ $t('VulnWasm.Level.Critical') }}</option>
              <option value="high">{{ $t('VulnWasm.Level.High') }}</option>
              <option value="medium">{{ $t('VulnWasm.Level.Medium') }}</option>
              <option value="low">{{ $t('VulnWasm.Level.Low') }}</option>
            </select>
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnWasm.Field.Cve') }}</span>
            <input v-model="metaForm.CVEId" placeholder="CVE-2024-0001">
          </label>
          <label class="go-meta-field"><span>{{ $t('common.author') }}</span>
            <input v-model="metaForm.Author" placeholder="admin">
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnWasm.Field.Cwe') }}</span>
            <input v-model="metaForm.CweId" placeholder="CWE-89">
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnWasm.Field.Cvss') }}</span>
            <input v-model="metaForm.CvssScore" placeholder="7.5">
          </label>
          <label class="go-meta-field"><span>{{ $t('common.confidence') }}</span>
            <input type="number" v-model.number="metaForm.Confidence" min="1" max="100">
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnList.Field.VerifyStatus') }}</span>
            <select v-model="metaForm.Verification">
              <option value="unverified">{{ $t('common.unverified') }}</option>
              <option value="verified">{{ $t('common.verified') }}</option>
              <option value="testing">{{ $t('common.testing') }}</option>
            </select>
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnList.Field.Enabled') }}</span>
            <select v-model="metaForm.Enabled">
              <option :value="true">{{ $t('common.yes') }}</option>
              <option :value="false">{{ $t('common.no') }}</option>
            </select>
          </label>
          <label class="go-meta-field"><span>{{ $t('VulnWasm.Field.Fingerprint') }}</span>
            <input v-model="metaForm.Fingerprint" :placeholder="$t('VulnWasm.Ph.ExampleProduct')">
          </label>
          <label class="go-meta-field go-meta-field-full"><span>{{ $t('common.vulnDesc') }}</span>
            <textarea v-model="metaForm.Description" rows="3"></textarea>
          </label>
          <label class="go-meta-field go-meta-field-full"><span>{{ $t('common.fixAdvice') }}</span>
            <textarea v-model="metaForm.Solution" rows="3"></textarea>
          </label>
          <label class="go-meta-field go-meta-field-full"><span>{{ $t('VulnList.Field.ReferenceLink') }}</span>
            <textarea v-model="metaForm.References" rows="2" placeholder="https://example.com/advisory"></textarea>
          </label>
          <label class="go-meta-field go-meta-field-full"><span>{{ $t('VulnWasm.Field.AffectedProduct') }}</span>
            <textarea v-model="metaForm.AffectedProducts" rows="2" :placeholder="$t('VulnGo.Ph.AffectedProducts')"></textarea>
          </label>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, onMounted, onUnmounted, nextTick, watch } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/go/go.js'
import 'codemirror/theme/material.css'


const { t } = useI18n()
const props = defineProps<{ VulnConf?: any }>()
const emit = defineEmits<{ (e: 'save-vuln'): void }>()

const editorEl = ref<HTMLTextAreaElement | null>(null)
let editor: any = null

const subTab = ref<'source' | 'meta'>('source')
const fullscreen = ref(false)
const autoSyncMeta = ref(true)

// 元数据表单（与 VulnConf 双向同步）
const metaForm = reactive<any>({
  Name: '', Level: 'high', CVEId: '', Author: '', CweId: '', CvssScore: '',
  Confidence: 80, Verification: 'unverified', Enabled: true, Fingerprint: '',
  Description: '', Solution: '', References: '', AffectedProducts: '',
  DetectMethod: 'real-poc' // 检测方式（2026-11-01）：@meta 头重写时保留该键，避免编辑保存后丢失
})

function loadMetaFromVulnConf(): void {
  const v = props.VulnConf || {}
  metaForm.Name = v.Name || ''
  metaForm.Level = v.Level || 'high'
  metaForm.CVEId = v.CVEId || ''
  metaForm.Author = v.Author || ''
  metaForm.CweId = v.CweId || ''
  metaForm.CvssScore = v.CvssScore || ''
  metaForm.Confidence = v.Confidence || 80
  metaForm.Verification = v.Verification || 'unverified'
  metaForm.Enabled = v.Enabled !== false
  metaForm.Fingerprint = v.Fingerprint || ''
  metaForm.Description = v.Description || ''
  metaForm.Solution = v.Solution || ''
  metaForm.References = v.References || ''
  metaForm.AffectedProducts = v.AffectedProducts || ''
  metaForm.DetectMethod = v.DetectMethod || 'real-poc'
}

function getEditorValue(): string {
  return editor ? editor.getValue() : ''
}

// 从代码注释头解析 @meta 到表单（支持 Key+=续行 多行追加）
function parseMetaFromCode(): void {
  const src = getEditorValue()
  const re = /\/\/\s*@meta:([A-Za-z]\w*)(\+)?\s*=\s*(.*)$/gm
  const map: any = {}
  let m: RegExpExecArray | null
  while ((m = re.exec(src)) !== null) {
    const key = m[1]
    const val = m[3].trim()
    if (m[2] === '+') {
      map[key] = (map[key] ? map[key] + '\n' : '') + val
    } else {
      map[key] = val
    }
  }
  if (map.Name) metaForm.Name = map.Name
  if (map.Level) metaForm.Level = map.Level
  if (map.CVEId) metaForm.CVEId = map.CVEId
  if (map.Author) metaForm.Author = map.Author
  if (map.CweId) metaForm.CweId = map.CweId
  if (map.CvssScore) metaForm.CvssScore = map.CvssScore
  if (map.Confidence) metaForm.Confidence = Number(map.Confidence) || 80
  if (map.Verification) metaForm.Verification = map.Verification
  if (map.Enabled) metaForm.Enabled = !String(map.Enabled).toLowerCase().startsWith('f')
  if (map.Fingerprint) metaForm.Fingerprint = map.Fingerprint
  if (map.Description) metaForm.Description = map.Description
  if (map.Solution) metaForm.Solution = map.Solution
  if (map.References) metaForm.References = map.References
  if (map.AffectedProducts) metaForm.AffectedProducts = map.AffectedProducts
  if (map.DetectMethod) metaForm.DetectMethod = map.DetectMethod
  syncMetaToVulnConf()
}

// 生成 @meta 注释头（多行文本用 Key=首行 + Key+=续行 表达）
function buildMetaHeader(): string {
  const kv: Array<[string, any]> = [
    ['Name', metaForm.Name], ['Level', metaForm.Level], ['CVEId', metaForm.CVEId],
    ['Author', metaForm.Author], ['CweId', metaForm.CweId], ['CvssScore', metaForm.CvssScore],
    ['Confidence', String(metaForm.Confidence)], ['Verification', metaForm.Verification],
    ['Enabled', metaForm.Enabled ? 'true' : 'false'], ['Fingerprint', metaForm.Fingerprint],
    ['Description', metaForm.Description], ['Solution', metaForm.Solution],
    ['References', metaForm.References], ['AffectedProducts', metaForm.AffectedProducts],
    // 检测方式（2026-11-01）：非缺省 real-poc 才写出 @meta 键（与控制器 BuildGoPocSource 口径一致）
    ['DetectMethod', metaForm.DetectMethod === 'version-fingerprint' ? metaForm.DetectMethod : ''],
  ]
  const lines: string[] = []
  for (const [k, v] of kv) {
    if (v === '' || v === undefined || v === null) continue
    const parts = String(v).split('\n')
    lines.push(`// @meta:${k}=${parts[0]}`)
    for (let i = 1; i < parts.length; i++) lines.push(`// @meta:${k}+=${parts[i]}`)
  }
  return lines.join('\n')
}

// 同步表单元数据到代码（替换顶部 @meta 注释块）
function syncMetaToCode(): void {
  if (!editor) return
  const src = getEditorValue()
  const header = buildMetaHeader()
  const rest = src.replace(/^(\s*\/\/\s*@meta:.*\n)+\s*/m, '')
  editor.setValue((header ? header + '\n\n' : '') + rest)
  syncMetaToVulnConf()
}

function syncMetaToVulnConf(): void {
  if (!props.VulnConf) return
  props.VulnConf.Name = metaForm.Name
  props.VulnConf.Level = metaForm.Level
  props.VulnConf.CVEId = metaForm.CVEId
  props.VulnConf.Author = metaForm.Author
  props.VulnConf.CweId = metaForm.CweId
  props.VulnConf.CvssScore = metaForm.CvssScore
  props.VulnConf.Confidence = metaForm.Confidence
  props.VulnConf.Verification = metaForm.Verification
  props.VulnConf.Enabled = metaForm.Enabled
  props.VulnConf.Fingerprint = metaForm.Fingerprint
  props.VulnConf.Description = metaForm.Description
  props.VulnConf.Solution = metaForm.Solution
	props.VulnConf.References = metaForm.References
	props.VulnConf.AffectedProducts = metaForm.AffectedProducts
	props.VulnConf.DetectMethod = metaForm.DetectMethod || 'real-poc'
	props.VulnConf.PocType = 'go'
	props.VulnConf.GoSource = getEditorValue()
}

function saveSource(): void {
  syncMetaToCode()
  syncMetaToVulnConf()
}

// 直接发送 AddVuln/UpdateVuln 到控制器入库（复用父组件 saveVuln 逻辑）
function saveToVulnDb(): void {
  syncMetaToCode()
  syncMetaToVulnConf()
  emit('save-vuln')
}

function toggleFullscreen(): void {
  fullscreen.value = !fullscreen.value
  nextTick(() => { if (editor) editor.refresh() })
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape' && fullscreen.value) {
    fullscreen.value = false
    nextTick(() => { if (editor) editor.refresh() })
  }
}

const SAMPLE_GO = `//go:build ignore

// @meta:Name=SQL 注入错误特征检测
// @meta:Level=high
// @meta:CVEId=CVE-2024-0001
// @meta:Author=admin
// @meta:CweId=CWE-89
// @meta:Confidence=85
// @meta:Verification=unverified
// @meta:Enabled=true
// @meta:Description=检测 SQL 查询错误特征字符串
// @meta:Solution=使用参数化查询/预编译语句

package main

import (
	"scan"
	"strings"
)

func main() {
	// scan.Flow 为当前被动流量（URL/Method/Body/Headers）
	scan.Log("开始检测: " + scan.Flow.URL)

	// 发起请求示例：scan.HTTP(method, url, headers, body)
	resp := scan.HTTP("GET", scan.Flow.URL, nil, "")

	// 特征检测
	signatures := []string{"SQL syntax", "mysql_fetch", "You have an error in your SQL", "ORA-01756"}
	for _, sig := range signatures {
		if strings.Contains(resp.Body, sig) {
			scan.Log("命中特征: " + sig)
			evidence := resp.Body
			if len(evidence) > 200 {
				evidence = evidence[:200]
			}
			scan.Report(scan.VulnFinding{
				Name:     "SQL 注入错误特征",
				Detail:   "响应包含 SQL 错误特征: " + sig,
				Evidence: evidence,
				Level:    "high",
				URL:      scan.Flow.URL,
			})
			break
		}
	}
	scan.Log("检测完成")
}
`

function loadSample(): void {
  if (!editor) return
  editor.setValue(SAMPLE_GO)
  parseMetaFromCode()
}

onMounted(async () => {
  loadMetaFromVulnConf()
  await nextTick()
  editor = CodeMirror.fromTextArea(editorEl.value, {
    mode: 'text/x-go',
    theme: 'material',
    lineNumbers: true,
    lineWrapping: true,
    matchBrackets: true,
    autoCloseBrackets: true,
    indentUnit: 4,
    tabSize: 4,
    gutters: ['CodeMirror-linenumbers'],
    // 保持视口虚拟化：Infinity 会在每次 setValue/refresh 时全量建 DOM，
    // 大源码/大报文会长时间占住主线程（2026-10-21 报文编辑器实测 600KB 卡死）。
    viewportMargin: 10,
  })
  editor.setSize('100%', '100%')
  // GoSource 由父组件从控制器拉取；为空时留空编辑器（不再自动加载示例）
  if (props.VulnConf?.GoSource) {
    editor.setValue(props.VulnConf.GoSource)
  }
  document.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  if (editor) editor.toTextArea()
  document.removeEventListener('keydown', onKeydown)
})

// VulnConf 切换（编辑不同漏洞）时刷新元数据与编辑器
watch(() => props.VulnConf, () => {
  loadMetaFromVulnConf()
  if (editor && props.VulnConf?.GoSource) {
    editor.setValue(props.VulnConf.GoSource)
  }
}, { deep: true })
</script>

<style scoped>
.go-config-content { display: flex; flex-direction: column; gap: 8px; height: 100%; min-height: 0; }
.go-config-toolbar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.go-config-spacer { flex: 1; }

/* 子标签页 */
.go-config-subtabs { display: flex; gap: 4px; }
.go-subtab {
  display: inline-flex; align-items: center; gap: 5px;
  border: 1px solid #e2e8f0; background: #fff; color: #475569;
  border-radius: 5px; padding: 5px 12px; font-size: 12px; cursor: pointer;
  transition: all .15s;
}
.go-subtab:hover { background: #eef2ff; color: #4f46e5; border-color: #c7d2fe; }
.go-subtab-active { background: #4a80f0 !important; color: #fff !important; border-color: #4a80f0 !important; }

.go-config-main { flex: 1; min-height: 0; display: flex; }
.go-config-editor, .go-config-meta { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.go-config-section-title { font-size: 12px; font-weight: 600; color: #334155; margin-bottom: 6px; }
.go-editor-head { display: flex; align-items: center; justify-content: space-between; }
.go-btn-xs { padding: 3px 8px; font-size: 11px; }
.go-editor-wrap { flex: 1; min-height: 0; position: relative; }
.go-editor-textarea { display: none; }
.go-config-hint { font-size: 11px; color: #94a3b8; margin-top: 4px; }

/* 编辑器（含全屏） */
.go-editor-fullscreen {
  position: fixed; inset: 0; z-index: 9999; background: #1e1e1e;
  padding: 14px; box-sizing: border-box;
}
.go-editor-fullscreen .go-config-section-title { color: #cbd5e1; }
.go-editor-fullscreen .go-config-hint { color: #64748b; }

/* CodeMirror 尺寸 + 滚动条美化 */
:deep(.CodeMirror) {
  height: 100%; border: 1px solid #334155; border-radius: 6px;
  font-size: 13px; font-family: 'Cascadia Code', 'JetBrains Mono', Consolas, monospace;
}
:deep(.CodeMirror-scroll) { height: 100%; }
:deep(.CodeMirror-scroll::-webkit-scrollbar) { width: 10px; height: 10px; }
:deep(.CodeMirror-scroll::-webkit-scrollbar-track) { background: #1e1e1e; }
:deep(.CodeMirror-scroll::-webkit-scrollbar-thumb) { background: #3f3f46; border-radius: 5px; border: 2px solid #1e1e1e; }
:deep(.CodeMirror-scroll::-webkit-scrollbar-thumb:hover) { background: #52525b; }
:deep(.CodeMirror-scrollbar-filler) { background: #1e1e1e; }

.go-meta-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; overflow-y: auto; }
.go-meta-field { display: flex; flex-direction: column; gap: 3px; font-size: 11px; color: #64748b; }
.go-meta-field-full { grid-column: 1 / -1; }
.go-meta-field input, .go-meta-field select, .go-meta-field textarea {
  border: 1px solid #e2e8f0; border-radius: 4px; padding: 4px 6px; font-size: 12px; width: 100%; box-sizing: border-box;
  color: #334155; background: #fff;
}
.go-meta-field textarea { resize: vertical; }

.go-btn { border: 1px solid transparent; border-radius: 4px; padding: 5px 12px; font-size: 12px; cursor: pointer; color: #fff; }
.go-btn-primary { background: #4a80f0; }
.go-btn-success { background: #28a745; }
.go-btn-warning { background: #d48800; }
.go-btn-info { background: #17a2b8; }
.go-btn-secondary { background: #6c757d; }
.go-config-smart-paste-label { display: flex; align-items: center; gap: 4px; font-size: 12px; color: #666; cursor: pointer; user-select: none; }
</style>
