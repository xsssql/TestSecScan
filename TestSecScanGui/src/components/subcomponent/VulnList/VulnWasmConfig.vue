<template>
  <div class="wasm-config-content">
    <!-- 工具栏 -->
    <div class="wasm-config-toolbar">
      <div class="wasm-config-subtabs">
        <button class="wasm-subtab" :class="{ 'wasm-subtab-active': subTab === 'source' }" @click="subTab = 'source'">{{ $t('VulnWasm.Field.WasmSource') }}</button>
        <button class="wasm-subtab" :class="{ 'wasm-subtab-active': subTab === 'meta' }" @click="subTab = 'meta'">{{ $t('VulnWasm.Field.Metadata') }}</button>
        <button class="wasm-subtab" :class="{ 'wasm-subtab-active': subTab === 'history' }" @click="subTab = 'history'">{{ $t('VulnWasm.Section.BuildHistory') }}</button>
      </div>
      <span class="wasm-config-spacer"></span>
      <span v-if="signStatus" class="wasm-sign-badge" :class="'wasm-sign-' + signStatus">{{ signStatusText }}</span>
      <!-- 源码语言下拉框：移动到「上传构建并签名(私有)」按钮之前 -->
      <label class="wasm-lang-select"><span>{{ $t('common.sourceLanguage') }}</span>
        <select v-model="buildForm.language" class="wasm-input wasm-lang-select-input">
          <option value="tinygo">TinyGo</option>
          <option value="go">go</option>
          <option value="rust">Rust</option>
          <option value="c">C</option>
          <option value="cpp">C++</option>
        </select>
      </label>
      <button class="wasm-btn wasm-btn-upload" :disabled="building" @click="openBuild(0)">{{ building ? $t('VulnWasm.Status.Building') : $t('VulnWasm.Action.BuildSignPrivate') }}</button>
      <button class="wasm-btn wasm-btn-public" :disabled="building" @click="openBuild(1)">{{ $t('VulnWasm.Action.BuildSignPublic') }}</button>
      <button class="wasm-btn wasm-btn-sign" @click="openSign">{{ $t('VulnWasm.Action.UploadWasmSign') }}</button>
      <button class="wasm-btn wasm-btn-success" @click="saveToVulnDb">{{ $t('VulnWasm.Action.AddSaveVuln') }}</button>
    </div>

    <!-- 当前 WASM 模板 UUID：单独一行，显示在 WASM 模板子标签下方 -->
    <div class="wasm-uuid-row">
      <span class="wasm-uuid-badge mono" :title="'当前 WASM 模板 UUID：' + currentUuid">UUID: {{ currentUuid }}</span>
    </div>

    <!-- 内容区 -->
    <div class="wasm-config-main">
      <!-- 子标签：WASM 源码（文件树 + 编辑器） -->
      <div v-show="subTab === 'source'" class="wasm-config-source">
        <div class="wasm-source-panel">
          <div class="wasm-source-title">
            <span class="wasm-source-title-text">{{ $t('VulnWasm.Field.SourceFiles') }}</span>
            <!-- 已选本地目录名（悬浮显示完整路径），点击「选择目录」可重新选择 -->
            <span v-if="selectedDirName" class="wasm-dir-name mono" :title="selectedDirPath">{{ selectedDirName }}</span>
            <button class="wasm-btn wasm-btn-secondary wasm-btn-xs" @click="pickDirectory">{{ $t('VulnWasm.Action.SelectDir') }}</button>
          </div>
          <div class="wasm-file-tree">
            <div v-if="!fileTree.length" class="wasm-tree-empty">{{ $t('VulnWasm.Empty.NoSourceFiles') }}<br>{{ $t('VulnWasm.Hint.SelectDir') }}</div>
            <WasmFileNode v-for="n in fileTree" :key="n.path" :node="n" :active="activeFile === n.path" :lazy="localMode" @select="selectFile" @expand="expandDir" />
          </div>
        </div>
        <!-- 全屏目标容器：点击「全屏」时对该容器调用浏览器 Fullscreen API -->
        <div ref="editorWrapRef" class="wasm-source-editor">
          <div class="wasm-editor-head">
            <span class="wasm-editor-file">{{ activeFile || $t('VulnWasm.Empty.SelectFileToView') }}</span>
            <span class="wasm-editor-actions">
              <!-- 保存：本地目录模式写回本机文件；控制器模式同步更新控制器源码（Ctrl+S 同效） -->
              <button class="wasm-btn wasm-btn-success wasm-btn-xs" :class="{ 'wasm-btn-dirty': dirty }" :disabled="!activeFile" @click="saveCurrentFile">{{ dirty ? $t('VulnWasm.Action.SaveDot') : $t('common.save') }}</button>
              <button class="wasm-btn wasm-btn-secondary wasm-btn-xs" @click="toggleFullscreen">{{ fullscreen ? $t('common.exitFullscreen') : $t('VulnWasm.Action.FullscreenDot') }}</button>
            </span>
          </div>
          <div class="wasm-editor-wrap">
            <textarea ref="editorEl" class="wasm-editor-textarea" spellcheck="false"></textarea>
          </div>
        </div>
      </div>

      <!-- 子标签：漏洞元数据 -->
      <div v-show="subTab === 'meta'" class="wasm-config-meta">
        <div class="wasm-config-section-title">{{ $t('VulnWasm.Field.MetadataFile') }}</div>
        <div class="wasm-meta-grid">
          <label class="wasm-meta-field"><span>{{ $t('common.vulnName') }}</span><input v-model="metaForm.Name" :placeholder="$t('VulnWasm.Ph.ExampleSql')"></label>
          <label class="wasm-meta-field"><span>{{ $t('common.level') }}</span>
            <select v-model="metaForm.Level">
              <option value="critical">{{ $t('VulnWasm.Level.Critical') }}</option>
              <option value="high">{{ $t('VulnWasm.Level.High') }}</option>
              <option value="medium">{{ $t('VulnWasm.Level.Medium') }}</option>
              <option value="low">{{ $t('VulnWasm.Level.Low') }}</option>
            </select>
          </label>
          <label class="wasm-meta-field"><span>{{ $t('VulnWasm.Field.Cve') }}</span><input v-model="metaForm.CVEId" placeholder="CVE-2024-0001"></label>
          <label class="wasm-meta-field"><span>{{ $t('common.author') }}</span><input v-model="metaForm.Author" placeholder="admin"></label>
          <label class="wasm-meta-field"><span>{{ $t('VulnWasm.Field.Cwe') }}</span><input v-model="metaForm.CweId" placeholder="CWE-89"></label>
          <label class="wasm-meta-field"><span>{{ $t('VulnWasm.Field.Cvss') }}</span><input v-model="metaForm.CvssScore" placeholder="7.5"></label>
          <label class="wasm-meta-field"><span>{{ $t('common.confidence') }}</span><input type="number" v-model.number="metaForm.Confidence" min="1" max="100"></label>
          <label class="wasm-meta-field"><span>{{ $t('VulnList.Field.VerifyStatus') }}</span>
            <select v-model="metaForm.Verification">
              <option value="unverified">{{ $t('common.unverified') }}</option>
              <option value="verified">{{ $t('common.verified') }}</option>
              <option value="testing">{{ $t('common.testing') }}</option>
            </select>
          </label>
          <label class="wasm-meta-field"><span>{{ $t('VulnBasic.Field.Enabled') }}</span>
            <select v-model="metaForm.Enabled">
              <option :value="true">{{ $t('common.yes') }}</option>
              <option :value="false">{{ $t('common.no') }}</option>
            </select>
          </label>
          <label class="wasm-meta-field"><span>{{ $t('VulnBasic.Field.DetectMethod') }}</span>
            <select v-model="metaForm.DetectMethod">
              <option value="real-poc">{{ $t('VulnDetail.DetectMethod.RealPoc') }}</option>
              <option value="version-fingerprint">{{ $t('VulnDetail.DetectMethod.VersionFingerprint') }}</option>
            </select>
          </label>
          <label class="wasm-meta-field"><span>{{ $t('VulnWasm.Field.Fingerprint') }}</span><input v-model="metaForm.Fingerprint" :placeholder="$t('VulnWasm.Ph.ExampleProduct')"></label>
          <label class="wasm-meta-field wasm-meta-field-full"><span>{{ $t('common.vulnDesc') }}</span><textarea v-model="metaForm.Description" rows="3"></textarea></label>
          <label class="wasm-meta-field wasm-meta-field-full"><span>{{ $t('common.fixAdvice') }}</span><textarea v-model="metaForm.Solution" rows="3"></textarea></label>
          <label class="wasm-meta-field wasm-meta-field-full"><span>{{ $t('VulnBasic.Field.ReferenceLink') }}</span><textarea v-model="metaForm.References" rows="2" placeholder="https://example.com/advisory"></textarea></label>
          <label class="wasm-meta-field wasm-meta-field-full"><span>{{ $t('VulnWasm.Field.AffectedProduct') }}</span><textarea v-model="metaForm.AffectedProducts" rows="2"></textarea></label>
        </div>
      </div>

      <!-- 子标签：构建历史（2026-09-26 抽为通用组件 WasmBuildHistory，插件商店源码编辑同款复用） -->
      <div v-show="subTab === 'history'" class="wasm-config-meta">
        <div class="wasm-config-section-title">{{ $t('VulnWasm.Section.BuildSignHistory') }}</div>
        <WasmBuildHistory
          :history-list="historyList"
          variant="vuln"
          mode="query"
          :query-result="historyResult"
          :query-result-err="historyResultErr"
          @query="queryHistory"
          @clear="historyList = []"
          @remove="(i: number) => historyList.splice(i, 1)"
        />
      </div>
    </div>

    <!-- 上传签名弹窗 -->
    <div v-if="showSign" class="wasm-modal-mask" @click.self="showSign = false">
      <div class="wasm-modal">
        <div class="wasm-modal-head"><h3>{{ $t('VulnWasm.Action.UploadSignature') }}</h3><button class="wasm-btn wasm-btn-xs" @click="showSign = false">✕</button></div>
        <div class="wasm-modal-body">
          <div class="wasm-field">
            <label>{{ $t('VulnWasm.Field.Uuid') }}</label>
            <input v-model="signForm.uuid" class="wasm-input mono" placeholder="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" @click="genSignUuidIfEmpty">
          </div>
          <div class="wasm-field">
            <label>{{ $t('VulnWasm.Field.WasmFile') }}</label>
            <label class="wasm-filepicker" :class="{ has: !!signFile }">
              <input type="file" accept=".wasm" class="wasm-filepicker-input" @change="onSignFile">
              <span class="wasm-filepicker-text">{{ signFile ? signFile.name : $t('VulnWasm.Action.SelectWasmFile') }}</span>
            </label>
          </div>
        </div>
        <div class="wasm-modal-foot">
          <span v-if="signMsg" class="wasm-msg" :class="{ err: signErr }">{{ signMsg }}</span>
          <button class="wasm-btn wasm-btn-secondary" @click="showSign = false">{{ $t('common.cancel') }}</button>
          <button class="wasm-btn wasm-btn-sign" :disabled="signing" @click="doSign">{{ signing ? $t('VulnWasm.Status.Signing') : $t('VulnWasm.Action.StartSign') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import CodeMirror from 'codemirror'
import 'codemirror/lib/codemirror.css'
import 'codemirror/mode/go/go.js'
import 'codemirror/mode/javascript/javascript.js'
import 'codemirror/mode/python/python.js'
import 'codemirror/mode/rust/rust.js'
import 'codemirror/mode/clike/clike.js'
import 'codemirror/theme/material.css'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
import YAML from 'yaml'
import WasmFileNode from './WasmFileNode.vue'
import WasmBuildHistory from '@/components/common/WasmBuildHistory.vue'


const { t } = useI18n()
const props = defineProps<{ VulnConf?: any }>()
const emit = defineEmits<{ (e: 'save-vuln'): void }>()

const editorEl = ref<HTMLTextAreaElement | null>(null)
let editor: any = null
const subTab = ref<'source' | 'meta' | 'history'>('source')
const fullscreen = ref(false)
const activeFile = ref('')
const activeNode = ref<any>(null) // 当前选中文件节点（本地模式携带绝对路径 abs）
const dirty = ref(false)          // 编辑器内容是否有未保存修改
let loadingContent = false        // 正在加载文件内容（避免把加载动作标记为脏）
const fileTree = ref<any[]>([])
const editorWrapRef = ref<HTMLElement | null>(null) // 代码编辑器容器（全屏目标）

const metaForm = reactive<any>({ Name: '', Level: 'high', CVEId: '', Author: '', CweId: '', CvssScore: '', Confidence: 80, Verification: 'unverified', Enabled: true, Fingerprint: '', Description: '', Solution: '', References: '', AffectedProducts: '', DetectMethod: 'real-poc' })

const signStatus = computed(() => props.VulnConf?.SignStatus || '')
const signStatusText = computed(() => ({ verified: t('VulnWasm.Status.SignVerified'), verify_failed: t('VulnWasm.Status.SignInvalid'), unsigned: t('VulnWasm.Status.Unsigned'), no_signature: t('VulnWasm.Status.NoSignRequired') } as any)[signStatus.value] || '')

// ===== 本地目录模式（目录上传构建） =====
const currentUuid = ref('')                  // 当前 WASM 模板 UUID（构建/签名共用，工具栏展示）
const selectedDirPath = ref('')              // 已选本地源码目录绝对路径
const selectedDirName = ref('')              // 已选本地源码目录名（展示用）
const localMode = computed(() => !!selectedDirPath.value) // 是否处于本地目录模式（已选择本地目录）
const loadingDirs = ref<Set<string>>(new Set()) // 正在懒加载子目录的节点 path 集合（防止重复加载）

// 初始化当前 UUID：页面已保存的 wasm 漏洞（VulnConf.VulnIde 为 vuln- 前缀 UUID）直接沿用，否则自动生成
function initUuid() {
  const ide = String(props.VulnConf?.VulnIde || '')
  currentUuid.value = /^vuln-[0-9a-fA-F-]{36}$/.test(ide) ? ide.toLowerCase() : genUuid()
}
initUuid()

function buildTree(paths: string[]): any[] {
  const root: any[] = []
  const dirMap: any = {}
  for (const p of paths || []) {
    const parts = p.split('/')
    let level = root
    let cur = ''
    parts.forEach((part, i) => {
      cur = cur ? cur + '/' + part : part
      if (i === parts.length - 1) level.push({ name: part, path: cur, isDir: false })
      else {
        let dir = dirMap[cur]
        // 控制器模式（非懒加载）：目录默认展开（open=true）
        if (!dir) { dir = { name: part, path: cur, isDir: true, open: true, children: [] }; dirMap[cur] = dir; level.push(dir) }
        level = dir.children
      }
    })
  }
  return root
}

watch(() => props.VulnConf?.SourceFiles, (files: string[]) => {
  // 本地目录模式下文件树由本地目录驱动；控制器侧源码列表仅在非本地模式下生效
  if (!localMode.value) fileTree.value = buildTree(files)
}, { immediate: true })
// 记录最近一次已拉取历史的漏洞 ID（避免重复请求）
let lastHistoryVulnIde = ''
// deep watch：VulnList.fillVulnConf 是原地逐字段赋值（引用不变），必须 deep 才能感知变化
watch(() => props.VulnConf, (v: any) => {
  if (v) {
    Object.assign(metaForm, {
      Name: v.Name || '', Level: v.Level || 'high', CVEId: v.CVEId || '', Author: v.Author || '',
      CweId: v.CweId || '', CvssScore: v.CvssScore || '', Confidence: v.Confidence ?? 80,
      Verification: v.Verification || 'unverified', Enabled: v.Enabled ?? true, Fingerprint: v.Fingerprint || '',
      Description: v.Description || '', Solution: v.Solution || '', References: v.References || '', AffectedProducts: v.AffectedProducts || '',
      DetectMethod: v.DetectMethod || 'real-poc', // 检测方式（2026-11-01）：保存时随 Object.assign 回写 VulnConf
    })
    // 编辑已保存的 wasm 漏洞（从控制器拉取的详情）：源码文件在控制器上（远程 VPS 场景），
    // 必须重置本地目录选择并切换为「控制器模式」，文件树展示控制器源码，查看源码也从控制器获取
    if (v.VulnIde && Array.isArray(v.SourceFiles)) {
      selectedDirPath.value = ''
      selectedDirName.value = ''
      fileTree.value = buildTree(v.SourceFiles)
      initUuid()
      // 自动选中第一个文件并从控制器拉取内容展示
      const first = v.SourceFiles.find((s: string) => !s.endsWith('/'))
      if (first && first !== activeFile.value) selectFile({ path: first })
    }
    // 编辑漏洞时从控制器远程拉取该漏洞的构建/签名历史（跟随漏洞，跨会话可查）
    if (v.VulnIde && v.VulnIde !== lastHistoryVulnIde) {
      lastHistoryVulnIde = v.VulnIde
      const result = { CommandA: 'GetWasmBuildHistory', Data: { VulnIde: v.VulnIde } }
      window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
    }
    // 页面切换到其他漏洞时刷新 UUID；但用户已选择本地目录时保留目录决定的 UUID
    if (!localMode.value) initUuid()
  }
}, { immediate: true, deep: true })

async function selectFile(node: any) {
  if (node.isDir) return
  // 未保存修改时切换文件需确认（放弃修改才继续）
  if (dirty.value && activeFile.value && activeFile.value !== node.path) {
    const ok = await $alert.confirm(t('VulnWasm.Label.UnsavedChanges'), `文件「${activeFile.value}」有未保存的修改，切换后修改将丢失，是否继续？`, { type: 'warning', confirmText: t('VulnWasm.Action.DiscardChanges') })
    if (!ok) return
    dirty.value = false
  }
  activeFile.value = node.path
  activeNode.value = node
  if (localMode.value) {
    // 本地目录模式：直接读取本地文件内容在编辑器展示（节点自带绝对路径）
    try {
      const content = (await window.api?.readFile(node.abs)) || ''
      setEditorContent(content, node.path)
    } catch (e: any) {
      $alert.error(t('VulnWasm.Alert.ReadFileFailed'), e?.message || String(e))
    }
    return
  }
  // 控制器模式：通过 TCP 从控制器拉取已保存的源码文件内容
  const result = { CommandA: 'GetWasmSourceFile', Data: { VulnIde: props.VulnConf?.VulnIde, FilePath: node.path } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// 设置编辑器内容并按文件扩展名切换语法高亮（本地目录与控制器模式共用）
function setEditorContent(content: string, name: string) {
  if (!editor) return
  const ext = String(name || '').split('.').pop()?.toLowerCase() || ''
  const mode: any = {
    go: 'go', js: 'javascript', ts: 'javascript', py: 'python',
    rs: 'rust', c: 'text/x-csrc', h: 'text/x-csrc',
    cpp: 'text/x-c++src', hpp: 'text/x-c++src', zig: 'rust',
    json: { name: 'javascript', json: true }
  }
  editor.setOption('mode', mode[ext] || 'text/plain')
  // 加载文件内容时置 loadingContent，避免 change 事件误标脏；加载完成后重置
  loadingContent = true
  editor.setValue(content || '')
  dirty.value = false
  nextTick(() => { loadingContent = false; editor.refresh() })
}

function setupEditor() {
  if (!editorEl.value) return

  // 如果已存在实例，先销毁/不重复初始化
  if (editor) return

  editor = CodeMirror.fromTextArea(editorEl.value, {
    lineNumbers: true,
    mode: 'text/plain',
    theme: 'material',
    lineWrapping: true
  })

  // 内容修改标记「未保存」；Ctrl+S / Cmd+S 触发保存（阻止浏览器默认保存对话框）
  editor.on('change', () => {
    if (loadingContent) return
    dirty.value = true
  })
  editor.on('keydown', (_cm: any, e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')) {
      e.preventDefault()
      saveCurrentFile()
    }
  })

  // 关键：初始化完成后强制刷一遍布局与行号宽度
  nextTick(() => {
    editor.refresh()
  })
}

// 保存当前文件：
//   - 本地目录模式：写回用户本机文件（electronAPI.fs.writeFile 自动备份 .bak）
//   - 控制器模式：同步更新控制器上的源码文件（远程 VPS 场景，经 WasmSaveSourceFile 命令）
async function saveCurrentFile() {
  if (!activeFile.value) { $alert.warning(t('common.tip'), t('VulnWasm.Alert.NeedSelectFile')); return }
  if (!editor) return
  const content = editor.getValue()
  if (localMode.value) {
    // 绝对路径优先取节点携带值，兜底用「所选目录 + 相对路径」拼接（自动选中场景节点可能没有 abs）
    const abs = activeNode.value?.abs || (selectedDirPath.value ? selectedDirPath.value + '/' + activeFile.value : '')
    if (!abs) { $alert.error(t('common.saveFailed'), t('VulnWasm.Alert.LocalPathNotFound')); return }
    try {
      // saveFileWithBackup：主进程写文件并自动备份 .bak，返回结构化结果（不抛异常）
      const res = await window.api?.saveFileWithBackup(abs, content)
      if (!res?.success) { $alert.error(t('common.saveFailed'), res?.error || t('VulnWasm.Alert.WriteFileFailed')); return }
      dirty.value = false
      $alert.success(t('common.saveSuccess'), `已保存到本地：${activeFile.value}`)
    } catch (e: any) {
      $alert.error(t('common.saveFailed'), e?.message || String(e))
    }
    return
  }
  // 控制器模式：同步更新控制器上的源码文件
  const result = { CommandA: 'WasmSaveSourceFile', Data: { VulnIde: props.VulnConf?.VulnIde, FilePath: activeFile.value, Content: content } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// 修改 onMounted
onMounted(() => {
  // 使用 nextTick + setTimeout 确保容器组件渲染、Flex布局展开完成后再初始化编辑器
  nextTick(() => {
    setTimeout(() => {
      setupEditor()
      if (props.VulnConf?.VulnIde && props.VulnConf.SourceFiles?.length) {
        const first = props.VulnConf.SourceFiles.find((s: string) => !s.endsWith('/'))
        if (first) selectFile({ path: first })
      }
    }, 50)
  })
})
// 切换全屏：对代码编辑器容器调用浏览器 Fullscreen API（Electron/Chromium 支持）
function toggleFullscreen() {
  if (document.fullscreenElement) {
    document.exitFullscreen().catch(() => {})
  } else {
    editorWrapRef.value?.requestFullscreen?.().catch(() => {})
  }
}

// 监听全屏状态变化（含用户按 Esc 退出），同步按钮文字并刷新 CodeMirror 布局
function onFullscreenChange() {
  fullscreen.value = !!document.fullscreenElement
  nextTick(() => {
    if (editor) editor.refresh()
  })
}

// ===== 上传构建（公开/私有，直接上传不再弹窗） =====
const building = ref(false)
const buildForm = reactive({ language: 'tinygo' })

// 解析 meta.yaml 文本为扁平键值对：
//   - 优先用 yaml 库完整解析（正确处理双引号内的 \uXXXX 等 YAML 转义）
//   - 解析失败时回退为逐行 "key: value" 解析（兼容非标准/损坏文件）
//   - 对历史脏数据（YAML 裸标量中字面的 \uXXXX，不可逆）做兜底解码为真实字符
function parseMetaText(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  let parsed: any = null
  try {
    parsed = YAML.parse(text || '')
  } catch {
    parsed = null
  }
  if (parsed && typeof parsed === 'object') {
    for (const [k, v] of Object.entries(parsed)) {
      if (v === null || v === undefined) continue
      if (typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') {
        out[k] = decodeUnicodeEscapes(String(v))
      }
    }
    return out
  }
  // 回退：逐行解析（兼容 yaml 库无法解析的损坏文件）
  for (const raw of String(text || '').split(/\r?\n/)) {
    const line = raw.trim()
    if (!line || line.startsWith('#') || line.startsWith('-')) continue
    const idx = line.indexOf(':')
    if (idx <= 0) continue
    const key = line.slice(0, idx).trim()
    let val = line.slice(idx + 1).trim()
    // 去掉字符串两端引号
    if ((val.startsWith('"') && val.endsWith('"')) || (val.startsWith("'") && val.endsWith("'"))) {
      val = val.slice(1, -1)
    }
    // 去掉行尾注释
    const commentIdx = val.indexOf(' #')
    if (commentIdx > -1) val = val.slice(0, commentIdx).trim()
    out[key] = decodeUnicodeEscapes(val)
  }
  return out
}

// 将字面 \uXXXX 转义序列解码为真实字符（兼容 YAML 裸标量中不可逆的 \u 历史脏数据；
// 仅匹配 \u + 4 位十六进制，不会误伤普通路径如 C:\user）
function decodeUnicodeEscapes(s: string): string {
  const str = String(s)
  if (!str.includes('\\u')) return str
  return str.replace(/\\u([0-9a-fA-F]{4})/g, (_m, hex) => String.fromCharCode(parseInt(hex, 16)))
}

// 读取已选目录中的 meta.yaml：
//   - 优先目录根下的 meta.yaml（兼容 meta.yml）
//   - 根目录未命中时，浅层（深度 ≤ 2）子目录兜底查找
// 返回 { uuid: 目录声明的 VulnIde（32 位 hex），meta: 解析出的全部键值 }
async function readMetaFromDir(dirRes: any): Promise<{ uuid: string; meta: Record<string, string> }> {
  const entries = dirRes.entries || dirRes.files || []
  let metaFile = entries.find((f: any) => /^meta\.ya?ml$/i.test(f.rel))
  if (!metaFile) {
    try {
      const walkRes = await window.api?.walkDirectory(dirRes.path || '')
      const candidates = (walkRes?.files || []).filter((f: any) => {
        const parts = f.rel.split('/')
        return parts.length <= 2 && /^meta\.ya?ml$/i.test(parts[parts.length - 1])
      })
      metaFile = candidates.length ? { abs: candidates[0].abs } : null
    } catch {
      metaFile = null
    }
  }
  if (!metaFile) return { uuid: '', meta: {} }
  try {
    const text = (await window.api?.readFile(metaFile.abs)) || ''
    const meta = parseMetaText(text)
    // VulnIde 兼容 VulnIde / vulnIde / Ide 键名（vuln- 前缀 + 标准 UUID）
    const ide = meta['VulnIde'] || meta['vulnIde'] || meta['Ide'] || ''
    const uuid = /^vuln-[0-9a-fA-F-]{36}$/.test(ide) ? ide.toLowerCase() : ''
    return { uuid, meta }
  } catch {
    // meta.yaml 读取/解析失败时不阻断流程，由调用方生成新 UUID
    return { uuid: '', meta: {} }
  }
}

// 将 meta.yaml 解析结果映射到「漏洞元数据」表单（仅覆盖存在值的字段）
function applyMetaToForm(meta: Record<string, string>) {
  const get = (...keys: string[]) => {
    for (const k of keys) {
      const v = meta[k]
      if (v !== undefined && v !== '') return v
    }
    return ''
  }
  const name = get('Name', 'name')
  if (name) metaForm.Name = name
  const level = get('Level', 'level')
  if (level) metaForm.Level = level
  const cve = get('CVEId', 'cveId', 'CVEID')
  if (cve) metaForm.CVEId = cve
  const author = get('Author', 'author')
  if (author) metaForm.Author = author
  const conf = get('Confidence', 'confidence')
  if (conf) {
    const n = parseInt(conf, 10)
    if (!isNaN(n)) metaForm.Confidence = n
  }
  const ver = get('Verification', 'verification')
  if (ver) metaForm.Verification = ver
  const fp = get('Fingerprint', 'fingerprint')
  if (fp) metaForm.Fingerprint = fp
  const desc = get('Description', 'description')
  if (desc) metaForm.Description = desc
  const sol = get('Solution', 'solution')
  if (sol) metaForm.Solution = sol
  const refs = get('References', 'references')
  if (refs) metaForm.References = refs
  const aff = get('AffectedProducts', 'affectedProducts')
  if (aff) metaForm.AffectedProducts = aff
  const cwe = get('CweId', 'cweId', 'CWEID')
  if (cwe) metaForm.CweId = cwe
  const cvss = get('CvssScore', 'cvssScore')
  if (cvss) metaForm.CvssScore = cvss
  const enabled = get('Enabled', 'enabled')
  if (enabled === 'true' || enabled === '1') metaForm.Enabled = true
  else if (enabled === 'false' || enabled === '0') metaForm.Enabled = false
}

// 目录条目 → 树节点：
//   - 目录节点 open=false + children=[]（懒加载：点击时才加载下一层）
//   - 文件节点直接展示（节点携带绝对路径 abs，点开即本地读取）
function toTreeNodes(entries: Array<{ rel: string; abs: string; size: number; isDir: boolean }>): any[] {
  return (entries || []).map((e) => e.isDir
    ? { name: e.rel.split('/').pop(), path: e.rel, isDir: true, abs: e.abs, size: 0, open: false, children: [] }
    : { name: e.rel.split('/').pop(), path: e.rel, isDir: false, abs: e.abs, size: e.size })
}

// 懒加载：点击目录时加载其下一层条目并展开
async function expandDir(node: any) {
  if (loadingDirs.value.has(node.path)) return
  loadingDirs.value.add(node.path)
  try {
    const res = await window.api?.listDirectory(selectedDirPath.value, node.path)
    node.children = toTreeNodes(res?.entries || [])
    node.open = true
  } catch (e: any) {
    $alert.error(t('VulnWasm.Alert.LoadDirFailed'), e?.message || String(e))
  } finally {
    loadingDirs.value.delete(node.path)
  }
}

// 表格空值显示为 "-"（已随构建历史 UI 迁入 WasmBuildHistory 组件）

// 选择本地源码目录：展示根层文件树（懒加载），并按规则更新当前 UUID / 填充漏洞元数据
async function pickDirectory() {
  const res = await window.api?.selectDirectory()
  if (!res || res.canceled) return
  selectedDirPath.value = res.path || ''
  selectedDirName.value = res.name || ''
  // 树形框默认只展示所选目录根层条目，点击目录时才加载子目录
  fileTree.value = toTreeNodes(res.entries || [])
  // 读取 meta.yaml：VulnIde 作为 UUID（合法才沿用，否则重新生成），其余字段自动填充漏洞元数据表单
  const { uuid, meta } = await readMetaFromDir(res)
  currentUuid.value = uuid || genUuid()
  applyMetaToForm(meta)
  /*if (Object.keys(meta).length) {
    $alert.info('解析成功', '已从目录 meta.yaml 解析漏洞元数据并填充')
  }*/
}

async function openBuild(isPublic = 0) {
  if (building.value) return
  // 未选择源码目录：先打开系统目录选择框
  if (!selectedDirPath.value) {
    await pickDirectory()
    return // 选完目录在文件树展示，用户再次点击该按钮即直接构建（不再弹窗）
  }
  if (isPublic) {
    // $alert.confirm 返回 Promise<boolean>，必须 await：否则“取消”也会继续构建（2026-09-26 修）
    const confirmed = await $alert.confirm(t('VulnWasm.Title.PublicUploadTip'), t('VulnWasm.Confirm.PublishToMarket'), {
      type:        'warning',
      confirmText: 'OK',
    })

    if (!confirmed) {
      return
    }
  }
  doBuild(isPublic)
}

// 将「漏洞元数据」表单序列化为 meta.yaml 文本（字段名与控制器 WasmMeta / 服务端一致，
// 用 yaml 库输出真实 UTF-8 中文，避免出现 \uXXXX 转义脏数据）
function buildMetaYaml(): string {
  return YAML.stringify({
    VulnIde: currentUuid.value,
    Name: metaForm.Name,
    CVEId: metaForm.CVEId,
    Level: metaForm.Level,
    TestDepth: metaForm.TestDepth || '',
    Verification: metaForm.Verification,
    Confidence: metaForm.Confidence,
    Author: metaForm.Author,
    CweId: metaForm.CweId,
    CvssScore: metaForm.CvssScore,
    Fingerprint: metaForm.Fingerprint,
    AffectedProducts: metaForm.AffectedProducts,
    Description: metaForm.Description,
    Solution: metaForm.Solution,
    References: metaForm.References,
    Enabled: metaForm.Enabled,
  })
}

async function doBuild(isPublic = 0) {
  if (!selectedDirPath.value) { $alert.warning(t('common.tip'), t('VulnWasm.Alert.NeedSelectDir')); return }
  if (!currentUuid.value) currentUuid.value = genUuid()
  if (!metaForm.Name || !metaForm.Name.trim()) { $alert.warning(t('common.tip'), t('VulnWasm.Alert.NeedVulnName')); return }
  if (!metaForm.Level) { $alert.warning(t('common.tip'), t('VulnWasm.Alert.NeedVulnLevel')); return }
  building.value = true
  $alert.info(t('VulnWasm.Action.UploadBuild'), t('VulnWasm.Alert.PackingUploading'))
  // 1. 生成最新 meta.yaml（用户在当前「漏洞元数据」里更新的内容，上传前固化）
  const metaYaml = buildMetaYaml()
  // 2. 主进程创建临时目录：拷贝源码（保留相对路径）→ 写入/覆盖 meta.yaml → 打包 zip
  const packRes = await window.api?.packSource(selectedDirPath.value, metaYaml)
  if (!packRes?.base64) {
    building.value = false
    $alert.error(t('VulnWasm.Alert.PackSourceFailed'), packRes?.error || t('common.unknownReason'))
    return
  }
  // 3. 上传 zip：控制器解压存源码副本，并携带密钥与漏洞元数据转调构建服务
  const payload = { CommandA: 'UploadWasmBuild', Data: { uuid: currentUuid.value, vulnIde: currentUuid.value, language: buildForm.language, isPublic, source: t('VulnWasm.Label.PocList'), packageBase64: packRes.base64, meta: metaForm } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

// 生成一条构建历史记录：携带漏洞元数据关键字段（供历史表格与详情展示），
// buildOk 标记构建是否成功，signOk 标记签名是否成功（构建记录恒为 null，签名记录才赋值）；
// detail 保存失败的具体原因（成功为空），供点击行查看详情
function buildHistoryItem(data: any, ok: boolean, err: string, size: number) {
  return {
    type: '构建',
    uuid: data.uuid || currentUuid.value || '',
    name: metaForm.Name || '',
    level: metaForm.Level || '',
    cveId: metaForm.CVEId || '',
    author: metaForm.Author || '',
    confidence: metaForm.Confidence ?? '',
    verification: metaForm.Verification || '',
    fingerprint: metaForm.Fingerprint || '',
    description: metaForm.Description || '',
    result: ok ? t('common.success') : err,
    size,
    time: new Date().toLocaleTimeString(),
    detail: ok ? '' : err,
    buildOk: ok,
    signOk: null,
  }
}

function onBuildResult(data: any) {
  building.value = false
  if (data?.success) {
    $alert.success(t('VulnWasm.Status.BuildSuccess'), `wasm ${(data.wasmSize / 1024).toFixed(1)}KB，已签名保存到本地`)
    historyList.value.unshift(buildHistoryItem(data, true, '', data.wasmSize))
  } else {
    const err = (data?.error && String(data.error).trim()) ? String(data.error) : (data?.message || t('common.unknownReason'))
    $alert.error(t('VulnWasm.Status.BuildFailed'), err)
    console.error('[WasmBuild] 构建失败详情:', JSON.stringify(data))
    historyList.value.unshift(buildHistoryItem(data, false, err, 0))
  }
}

// ===== 上传签名 =====
const showSign = ref(false)
const signing = ref(false)
const signMsg = ref('')
const signErr = ref(false)
const signFile = ref<File | null>(null)
const signForm = reactive({ uuid: '' })
// 打开签名弹窗时预填当前 WASM 模板 UUID（与构建同一套逻辑）
function openSign() { signForm.uuid = currentUuid.value || genUuid(); signFile.value = null; signMsg.value = ''; signErr.value = false; showSign.value = true }
// UUID 输入框为空时点击生成，并同步回模板当前 UUID
function genSignUuidIfEmpty() { if (!signForm.uuid) { signForm.uuid = genUuid(); currentUuid.value = signForm.uuid } }
function onSignFile(e: Event) { const input = e.target as HTMLInputElement; signFile.value = input.files?.[0] || null }
async function doSign() {
  if (!signFile.value) { signMsg.value = '请选择 WASM 文件'; signErr.value = true; return }
  if (!signForm.uuid) { signForm.uuid = genUuid(); currentUuid.value = signForm.uuid }
  signing.value = true
  signMsg.value = ''
  const b64 = await fileToBase64(signFile.value)
  // 控制器本地签名：使用控制器自身密钥对（controller_ed25519），不再上传 TestSecVulnService
  // （TestSecVulnService 的 /api/v1/sign 主要留给应用市场发布/官方签名使用）
  const payload = { CommandA: 'WasmLocalSign', Data: { uuid: signForm.uuid, wasmBase64: b64 } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}
function onSignResult(data: any) {
  signing.value = false
  const uuid = data.uuid || signForm.uuid || ''
  // 签名记录不涉及漏洞元数据，关键字段置空（表格显示 "-"），signOk 标记签名是否成功
  if (data?.success) {
    signMsg.value = '签名成功并保存到本地！'
    signErr.value = false
    setTimeout(() => { showSign.value = false }, 1200)
    historyList.value.unshift({ type: '签名', uuid, name: '', level: '', cveId: '', author: '', confidence: '', verification: '', fingerprint: '', description: '', result: '成功', size: 0, time: new Date().toLocaleTimeString(), detail: '', buildOk: null, signOk: true })
  } else {
    const err = (data?.error && String(data.error).trim()) ? String(data.error) : t('VulnWasm.Status.SignFailed')
    signMsg.value = err
    signErr.value = true
    historyList.value.unshift({ type: '签名', uuid, name: '', level: '', cveId: '', author: '', confidence: '', verification: '', fingerprint: '', description: '', result: err, size: 0, time: new Date().toLocaleTimeString(), detail: err, buildOk: null, signOk: false })
  }
}

// ===== 构建结果 / 历史记录 =====
// 历史 UI 已抽为通用组件 WasmBuildHistory（variant="vuln"）；本组件只持有数据与查询动作。
const historyList = ref<any[]>([])
const historyResult = ref('')
// 查询结果错误态：与原内联判断一致（失败/无效字样标红）
const historyResultErr = computed(() => historyResult.value.includes('失败') || historyResult.value.includes('无效'))
function queryHistory(uuid: string) {
  if (!/^(vuln-[0-9a-fA-F-]{36}|[a-fA-F0-9]{32})$/.test(uuid)) { historyResult.value = 'UUID 需为 vuln- 前缀或 32 位十六进制'; return }
  historyResult.value = '查询中...'
  const payload = { CommandA: 'WasmBuildStatus', Data: { uuid } }
  window.api?.TcpSend('MainGui', payload.CommandA, '', '', JSON.stringify(payload))
}

// ===== 保存漏洞 =====
function saveToVulnDb() {
  if (!props.VulnConf) return
  props.VulnConf.PocType = 'wasm'
  Object.assign(props.VulnConf, {
    Name: metaForm.Name, Level: metaForm.Level, CVEId: metaForm.CVEId, Author: metaForm.Author,
    CweId: metaForm.CweId, CvssScore: metaForm.CvssScore, Confidence: metaForm.Confidence,
    Verification: metaForm.Verification, Enabled: metaForm.Enabled, Fingerprint: metaForm.Fingerprint,
    Description: metaForm.Description, Solution: metaForm.Solution, References: metaForm.References, AffectedProducts: metaForm.AffectedProducts,
    DetectMethod: metaForm.DetectMethod || 'real-poc', // 检测方式（2026-11-01）
  })
  emit('save-vuln')
}

// ===== TCP 监听 =====
const subscriptions: Array<{ channel: string; fn: (...a: any[]) => void }> = []
function on(channel: string, fn: (...a: any[]) => void) { tcpBus.on(channel, fn); subscriptions.push({ channel, fn }) }
function decodeData(data: any): string {
  if (data == null) return ''
  if (typeof data === 'string') return data
  if (data instanceof Uint8Array) return new TextDecoder().decode(data)
  if (Array.isArray(data)) return new TextDecoder().decode(new Uint8Array(data))
  if (data instanceof ArrayBuffer) return new TextDecoder().decode(new Uint8Array(data))
  return String(data)
}
function parseMsg<T>(data: any): T | null { try { return JSON.parse(decodeData(data)) } catch { return null } }

on('GetWasmSourceFileResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'GetWasmSourceFileResult')) return
  onReceiveSourceFile(msg.Data || msg)
})
// 控制器保存源码结果（编辑漏洞/远程 VPS 场景）
on('WasmSaveSourceFileResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'WasmSaveSourceFileResult')) return
  const d = msg.Data || msg
  if (d?.success) {
    dirty.value = false
    $alert.success(t('common.saveSuccess'), d.message || t('VulnWasm.Alert.SavedToController'))
  } else {
    $alert.error(t('common.saveFailed'), d?.error || t('common.unknownReason'))
  }
})
on('UploadWasmBuildResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'UploadWasmBuildResult')) return
  onBuildResult(msg.Data || msg)
})
// 控制器本地签名结果
on('WasmLocalSignResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'WasmLocalSignResult')) return
  onSignResult(msg.Data || msg)
})
on('WasmBuildStatusResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'WasmBuildStatusResult')) return
  const d = msg.Data || msg
  historyResult.value = d?.status
    ? `状态: ${d.status}${d.error ? '，错误: ' + d.error : ''}${d.wasmSize ? '，大小: ' + (d.wasmSize / 1024).toFixed(1) + 'KB' : ''}`
    : (d?.error || t('VulnWasm.Alert.QueryFailed'))
})
// 编辑漏洞时收到控制器返回的该漏洞构建/签名历史（跟随漏洞，跨会话/远程可查）
on('GetWasmBuildHistoryResult', (c1: string, c2: string, c3: string, c4: string, src: string, data: any) => {
  const msg = parseMsg(data)
  if (!msg || (msg.CommandA && msg.CommandA !== 'GetWasmBuildHistoryResult')) return
  const d = msg.Data || msg
  if (!d?.success) return
  historyList.value = (d.history || []).map(remoteToHistoryItem)
})

// 控制器端历史记录 → 本地历史表格条目（构建/签名成功状态映射为 buildOk/signOk）
function remoteToHistoryItem(h: any): any {
  const isBuild = h.type === '构建'
  return {
    type: h.type || t('VulnWasm.Action.Build'),
    uuid: h.uuid || '',
    name: h.name || '',
    level: h.level || '',
    cveId: h.cveId || '',
    author: h.author || '',
    confidence: h.confidence ?? '',
    verification: h.verification || '',
    fingerprint: h.fingerprint || '',
    description: h.description || '',
    result: h.result || (h.success ? t('common.success') : t('common.failed')),
    size: h.size || 0,
    time: h.time || '',
    detail: h.detail || '',
    buildOk: isBuild ? !!h.success : null,
    signOk: isBuild ? null : !!h.success,
  }
}

// 生成与控制器 conf.UUID("vuln-") 一致的 VulnIde：vuln- 前缀 + 标准 UUID（36 字符）
function genUuid(): string {
  if (crypto.randomUUID) return 'vuln-' + crypto.randomUUID()
  // 兼容旧环境：手拼 UUID v4 格式
  const arr = new Uint8Array(16)
  crypto.getRandomValues(arr)
  arr[6] = (arr[6] & 0x0f) | 0x40
  arr[8] = (arr[8] & 0x3f) | 0x80
  const hex = Array.from(arr, b => b.toString(16).padStart(2, '0')).join('')
  return 'vuln-' + hex.slice(0, 8) + '-' + hex.slice(8, 12) + '-' + hex.slice(12, 16) + '-' + hex.slice(16, 20) + '-' + hex.slice(20)
}

// 将用户选择的 File 对象（签名弹窗的 wasm 文件）读取为 base64 字符串
function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => { const r = reader.result as string; resolve(r.split(',')[1] || '') }
    reader.onerror = reject
    reader.readAsDataURL(file)
  })
}

// 监听子标签切换，切回源码编辑页面时刷新编辑器尺寸
watch(subTab, (newTab) => {
  if (newTab === 'source' && editor) {
    nextTick(() => {
      editor.refresh()
    })
  }
})

// 在获取并设置源码内容后，也顺便刷新一下
function onReceiveSourceFile(data: any) {
  if (!data?.success || !data.name) return
  setEditorContent(data.content || '', data.name)
}

onMounted(() => {
  setupEditor()
  if (props.VulnConf?.VulnIde && props.VulnConf.SourceFiles?.length) {
    const first = props.VulnConf.SourceFiles.find((s: string) => !s.endsWith('/'))
    if (first) selectFile({ path: first })
  }
  document.addEventListener('fullscreenchange', onFullscreenChange)
})
onUnmounted(() => {
  subscriptions.forEach(s => tcpBus.off(s.channel, s.fn))
  document.removeEventListener('fullscreenchange', onFullscreenChange)
})
</script>

<style scoped>
.wasm-config-content { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.wasm-config-toolbar { display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-bottom: 1px solid #e2e8f0; background: #f8fafc; flex-wrap: wrap; }
.wasm-config-subtabs { display: flex; gap: 4px; }
.wasm-subtab { padding: 5px 14px; border-radius: 6px; font-size: 13px; color: #64748b; border: 1px solid #cbd5e1; background: #fff; cursor: pointer; transition: all .15s; }
/* hover 时浅蓝底 + 蓝字（不与激活态同色），激活态 hover 保持白字蓝底 */
.wasm-subtab:hover { border-color: #2563eb; color: #2563eb; background: #eff6ff; }
.wasm-subtab-active, .wasm-subtab-active:hover { background: #2563eb; color: #fff; border-color: #2563eb; }
.wasm-config-spacer { flex: 1; }
.wasm-btn { display: inline-flex; align-items: center; gap: 5px; padding: 6px 12px; border-radius: 6px; font-size: 12px; border: 1px solid #e2e8f0; background: #fff; color: #475569; cursor: pointer; }
.wasm-btn:hover { border-color: #2563eb; color: #2563eb; }
.wasm-btn-xs { padding: 3px 8px; font-size: 11px; }
.wasm-btn-upload { background: #2563eb; color: #fff; border-color: #2563eb; }
.wasm-btn-upload:hover { background: #1d4ed8; color: #fff; }
.wasm-btn-public { background: #16a34a; color: #fff; border-color: #16a34a; }
.wasm-btn-public:hover { background: #15803d; color: #fff; }
.wasm-btn-sign { background: #7c3aed; color: #fff; border-color: #7c3aed; }
.wasm-btn-sign:hover { background: #6d28d9; color: #fff; }
.wasm-btn-success { background: #16a34a; color: #fff; border-color: #16a34a; }
.wasm-btn-success:hover { background: #15803d; color: #fff; }
.wasm-sign-badge { padding: 2px 10px; border-radius: 999px; font-size: 11px; font-weight: 600; }
.wasm-sign-verified { background: #dcfce7; color: #166534; }
.wasm-sign-verify_failed { background: #fee2e2; color: #991b1b; }
.wasm-sign-unsigned { background: #fef3c7; color: #92400e; }
.wasm-sign-no_signature { background: #f1f5f9; color: #64748b; }
/* 当前 WASM 模板 UUID：独立一行，显示在子标签下方 */
.wasm-uuid-row { display: flex; align-items: center; padding: 6px 12px; border-bottom: 1px solid #e2e8f0; background: #fff; }
/* 当前 WASM 模板 UUID 徽标（只读展示） */
.wasm-uuid-badge { padding: 3px 10px; border-radius: 6px; font-size: 11px; color: #1d4ed8; background: #eff6ff; border: 1px solid #bfdbfe; }
/* 工具栏源码语言下拉框（私有构建按钮之前） */
.wasm-lang-select { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: #475569; }
.wasm-lang-select .wasm-lang-select-input { width: auto; padding: 5px 8px; font-size: 12px; }

.wasm-config-main { flex: 1; overflow: hidden; position: relative; min-height: 0; }
.wasm-config-source { display: flex; height: 100%; min-height: 0; }
.wasm-config-meta { min-height: 0; }
.wasm-source-panel { width: 260px; flex-shrink: 0; border-right: 1px solid #e2e8f0; display: flex; flex-direction: column; }
.wasm-source-title { display: flex; align-items: center; gap: 8px; padding: 8px 12px; font-size: 12px; font-weight: 600; color: #334155; border-bottom: 1px solid #e2e8f0; background: #f8fafc; }
.wasm-source-title-text { margin-right: auto; }
.wasm-dir-name { font-weight: 400; color: #64748b; max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.wasm-file-tree { flex: 1; overflow-y: auto; padding: 6px; }
.wasm-tree-empty { padding: 24px 12px; text-align: center; font-size: 12px; color: #94a3b8; line-height: 1.8; }
.wasm-source-editor { flex: 1; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
/* 全屏状态：编辑器容器铺满视口并保持白底（避免浏览器默认黑底） */
.wasm-source-editor:fullscreen { width: 100%; height: 100%; background: #fff; }
.wasm-editor-head { display: flex; align-items: center; justify-content: space-between; padding: 6px 12px; font-size: 12px; color: #64748b; border-bottom: 1px solid #e2e8f0; flex-shrink: 0; }
.wasm-editor-file { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-right: 10px; }
.wasm-editor-actions { display: flex; align-items: center; gap: 6px; flex-shrink: 0; }
/* 有未保存修改时保存按钮显示橙色描边提示 */
.wasm-btn-dirty { border-color: #f59e0b; box-shadow: 0 0 0 1px #f59e0b inset; }
.wasm-editor-wrap { flex: 1; overflow: hidden; min-height: 0; position: relative; }

/* 1. 调大字体与行高 */
.wasm-editor-wrap :deep(.CodeMirror) {
  position: absolute;
  inset: 0;
  height: 100% !important;
  width: 100%;
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 14px !important;  /* 调大字体，原 12px */
  line-height: 1.6 !important; /* 增加行高，提升视觉舒适度 */
}
/* 2. 确保滚动容器撑满 */
.wasm-editor-wrap :deep(.CodeMirror-scroll) {
  height: 100% !important;
  min-height: 100% !important;
  box-sizing: border-box;
}
/* 核心修复：强制让 CodeMirror 的内部滚动容器和高度填满 */
.wasm-editor-wrap {
  flex: 1;
  overflow: hidden;
  min-height: 0;
  position: relative;
}

/* 确保内部容器也能充满 */
.wasm-editor-wrap :deep(.CodeMirror-sizer) {
  min-height: 100% !important;
}
/*规整行号字号与对齐 */
.wasm-editor-wrap :deep(.CodeMirror-gutters) {
  border-right: 1px solid #374151;
  background-color: #263238; /* Material 主题边框底色 */
}
.wasm-editor-wrap :deep(.CodeMirror-linenumber) {
  font-size: 13px !important;
  color: #546e7a;
}
.wasm-editor-textarea { width: 100%; height: 100%; border: none; font-family: Consolas, monospace; font-size: 12px; }

.wasm-config-meta { height: 100%; min-height: 0; padding: 14px; overflow-y: auto; box-sizing: border-box; }
.wasm-config-section-title { font-size: 13px; font-weight: 600; color: #334155; margin-bottom: 12px; }
.wasm-meta-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.wasm-meta-field { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: #475569; }
.wasm-meta-field-full { grid-column: 1 / -1; }
.wasm-meta-field input, .wasm-meta-field select, .wasm-meta-field textarea { padding: 6px 8px; border: 1px solid #e2e8f0; border-radius: 6px; font-size: 12px; }
/* 构建/签名历史（wbh-* / wasm-history-*）样式已随组件迁入 WasmBuildHistory.vue */

.wasm-field { margin-bottom: 12px; }
.wasm-field label { display: block; font-size: 12px; color: #475569; margin-bottom: 5px; }
.wasm-input { width: 100%; padding: 7px 9px; border: 1px solid #e2e8f0; border-radius: 6px; font-size: 12px; }
.wasm-field-hint { font-size: 11px; color: #94a3b8; margin-top: 4px; }
.wasm-files { display: flex; flex-wrap: wrap; gap: 5px; }
.wasm-file-chip { padding: 2px 8px; background: #eff6ff; color: #1d4ed8; border-radius: 4px; font-size: 11px; }
.wasm-filepicker { display: flex; align-items: center; gap: 8px; padding: 10px 12px; border: 1.5px dashed #cbd5e1; border-radius: 6px; background: #f8fafc; cursor: pointer; transition: all .15s; color: #64748b; }
.wasm-filepicker:hover { border-color: #2563eb; color: #2563eb; background: #eff6ff; }
.wasm-filepicker.has { border-style: solid; border-color: #2563eb; color: #1d4ed8; background: #eff6ff; }
.wasm-filepicker-input { display: none; }

.wasm-modal-mask { position: fixed; inset: 0; background: rgba(15,23,42,.5); display: flex; align-items: center; justify-content: center; z-index: 100; }
.wasm-modal { width: 480px; background: #fff; border-radius: 10px; overflow: hidden; }
.wasm-modal-head { display: flex; align-items: center; justify-content: space-between; padding: 12px 16px; border-bottom: 1px solid #e2e8f0; }
.wasm-modal-head h3 { font-size: 14px; }
.wasm-modal-body { padding: 14px 16px; }
.wasm-modal-foot { padding: 12px 16px; border-top: 1px solid #e2e8f0; display: flex; align-items: center; gap: 8px; justify-content: flex-end; }
.wasm-msg { font-size: 12px; color: #16a34a; margin-right: auto; }
.wasm-msg.err { color: #dc2626; }
.mono { font-family: Consolas, monospace; }
</style>
