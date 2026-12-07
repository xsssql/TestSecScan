<!--
  EncodingDecoder.vue（编码/解码工具主组件）

  架构分层（已拆分）：
    UI 控制面板   → subcomponent/Encoding/EncodingToolbar.vue
    高亮编辑器     → subcomponent/Encoding/EncodingEditor.vue（CodeMirror，JSON/HTML/JS 高亮）
    右键菜单       → subcomponent/Encoding/EncodingContextMenu.vue（自含边界校正）
    图片预览弹窗   → subcomponent/Encoding/EncodingImageModal.vue（条码/二维码生成结果）
    编码下拉菜单   → subcomponent/Setting/EncodingMenu.vue
    操作逻辑       → js/encodingOperations.ts / encodingTool.ts / encodingCodec.ts
    本文件只保留：状态编排、编码/解码调度、文件模式、右键动作路由、对话框、布局拖动

  关键设计：
    1. 输入编码（inEncoding）：编码时决定"原文→字节"的字符集；
       解码时决定"编码文本→字节"的字符集（对 Base64/Hex/URL 等 ASCII 格式是恒等变换）
    2. 输出编码（outEncoding）：解码时决定"还原出的字节→文本"的字符集（还原中文的关键，
       编码时用了哪个字符集，解码时输出编码就选哪个）；编码时仅决定结果写入文件的编码格式
    3. 编码流程：原文 → [inEncoding 转字节] → 编码算法 → [displayFormat 格式化] → 输出
    4. 解码流程：编码文本 → [inEncoding 转字节] → 解码算法 → [outEncoding 解释字节]
       → [displayFormat 格式化] → 输出
    5. 条码/二维码：生成 = 文本 → 图片（弹窗预览）；识别 = 输入 Base64 或选择图片文件 → 文本
-->
<template>
  <div class="encoding-tabs-root">
    <!-- 顶部 tab 切换按钮 -->
    <div class="encoding-tabs-bar">
      <button
          class="encoding-tab"
          :class="{ 'encoding-tab--active': activeTab === 'encode' }"
          @click="activeTab = 'encode'"
      >{{ $t('GuiHtml.Tree.EncodeDecode') }}</button>
      <button
          class="encoding-tab"
          :class="{ 'encoding-tab--active': activeTab === 'md' }"
          @click="activeTab = 'md'"
      >{{ $t('Enc.Tab.MdRender') }}</button>
      <button
          class="encoding-tab"
          :class="{ 'encoding-tab--active': activeTab === 'image' }"
          @click="activeTab = 'image'"
      >{{ $t('Enc.Tab.ImageRender') }}</button>
    </div>

    <div v-show="activeTab === 'encode'" class="encoding-decoder" @click="closeContextMenu">

    <!-- 控制面板 -->
    <EncodingToolbar
        :selected-method="selectedMethod"
        :in-encoding="inEncoding"
        :out-encoding="outEncoding"
        :display-format="displayFormat"
        :encoding-groups="encodingGroups"
        :is-file-mode="isFileMode"
        :processing="processing"
        :process-by-line="processByLine"
        :line-mode-disabled="lineModeDisabled"
        :file-path="filePath"
        :file-name="fileName"
        :file-size-text="fileSizeText"
        @update:selected-method="selectedMethod = $event"
        @update:in-encoding="inEncoding = $event"
        @update:out-encoding="outEncoding = $event"
        @update:display-format="displayFormat = $event"
        @encode="handleEncode"
        @decode="handleDecode"
        @toggle-by-line="toggleProcessMode"
        @pick-color="handlePickColor"
        @open-color-panel="colorPanelVisible = true"
        @open-file="handleOpenFile"
        @generate-cert="handleGenerateSelfSignedCert"
        @clear-file-mode="clearFileMode"
    />

    <!-- 输入区域 -->
    <div class="input-section" :style="inputSectionStyle">
      <div class="section-header">
        <span class="section-label">{{ $t('Enc.Field.Appendix') }}</span>
        <input
            v-model="additionalText"
            type="text"
            class="additional-input"
            :placeholder="$t('Enc.Ph.AdvancedOptions')"
        />
      </div>
      <!-- 高亮输入框（CodeMirror） -->
      <EncodingEditor
          v-model="inputText"
          :show-flow-hint="true"
          :placeholder="$t('common.Ph.dropTextOrFile')"
          @context-menu="(p: any) => onEditorContextMenu('input', p)"
          @file-drop="handleFileDrop"
      />
    </div>

    <!-- 可拖动分隔条 -->
    <div
        class="resizer"
        :class="{ 'resizer--dragging': isDragging }"
        @mousedown.prevent="startResize"
        :title="$t('Enc.Hint.DragResize')"
    >
      <span class="resizer-icon">⋮⋮⋮</span>
    </div>

    <!-- 输出区域（只读） -->
    <div class="output-section" :style="outputSectionStyle">
      <!-- 颜色渲染结果：在输出框上方展示实际色块 -->
      <div v-if="colorRenderResults.length" class="color-render-preview">
        <div
            v-for="(c, i) in colorRenderResults"
            :key="i"
            class="color-chip"
            :title="`${c.hex} / ${c.rgb}`"
        >
          <span class="color-chip-swatch" :style="{ background: c.hex }"></span>
          <div class="color-chip-text">
            <span class="color-chip-hex">{{ c.hex }}</span>
            <span class="color-chip-rgb">{{ c.rgb }}</span>
          </div>
        </div>
      </div>
      <EncodingEditor
          v-model="outputText"
          readonly
          :placeholder="$t('Enc.Ph.ConvertResult')"
          @context-menu="(p: any) => onEditorContextMenu('output', p)"
      />
    </div>

    <!-- 右键菜单 -->
    <EncodingContextMenu
        :show="contextMenu.show"
        :x="contextMenu.x"
        :y="contextMenu.y"
        :target="contextMenu.target"
        :selected-text="contextMenu.selectedText"
        :is-file-mode="isFileMode"
        :process-by-line="processByLine"
        @action="handleMenuAction"
        @close="closeContextMenu"
        @toggle-mode="toggleProcessMode"
    />

    <!-- 条码/二维码图片预览 -->
    <EncodingImageModal
        :visible="imageModal.show"
        :title="imageModal.title"
        :data-url="imageModal.dataUrl"
        @close="imageModal.show = false"
        @save="handleSaveImage"
    />

    <!-- 颜色选择拖动面板 -->
    <EncodingColorPanel
        :visible="colorPanelVisible"
        @close="colorPanelVisible = false"
        @pick="handleColorPanelPick"
    />

    <!-- 自定义输入对话框（字段去重等） -->
    <Teleport to="body">
      <div v-if="dialog.show" class="dialog-overlay" @click="closeDialog">
        <div class="dialog-box" @click.stop>
          <div class="dialog-header">
            <span>{{ dialog.title }}</span>
            <button @click="closeDialog" class="dialog-close">✕</button>
          </div>
          <div class="dialog-body">
            <p v-if="dialog.message" class="dialog-message">{{ dialog.message }}</p>
            <input
                v-model="dialog.value"
                type="text"
                class="dialog-input"
                :placeholder="dialog.placeholder"
                @keyup.enter="confirmDialog"
                ref="dialogInputRef"
            />
          </div>
          <div class="dialog-footer">
            <button @click="closeDialog" class="dialog-btn dialog-btn--cancel">{{ $t('common.cancel') }}</button>
            <button @click="confirmDialog" class="dialog-btn dialog-btn--confirm">{{ $t('common.confirm') }}</button>
          </div>
        </div>
      </div>
    </Teleport>

    </div>

    <!-- MD 渲染面板 -->
    <MdRenderPanel v-show="activeTab === 'md'" />

    <!-- WebP/SVG 渲染面板 -->
    <ImageRenderPanel v-show="activeTab === 'image'" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted, onUnmounted, watch, nextTick, type Ref, type ComputedRef } from 'vue'
import EncodingToolbar from '@/components/subcomponent/Encoding/EncodingToolbar.vue'
import EncodingEditor from '@/components/subcomponent/Encoding/EncodingEditor.vue'
import EncodingContextMenu from '@/components/subcomponent/Encoding/EncodingContextMenu.vue'
import EncodingImageModal from '@/components/subcomponent/Encoding/EncodingImageModal.vue'
import EncodingColorPanel from '@/components/subcomponent/Encoding/EncodingColorPanel.vue'
import MdRenderPanel from '@/components/subcomponent/Encoding/MdRenderPanel.vue'
import ImageRenderPanel from '@/components/subcomponent/Encoding/ImageRenderPanel.vue'
import { $alert } from '@/components/js/utils/alert'

// ── 工具函数模块 ──
import {
  AutoToDecode, AutoToEncode, getEncodingType,
  convertDisplayFormat, formatFileSize, formatDateTime, isHashMethod, base64ToBytes, computeHash,
} from '@/components/js/encodingTool'

// ── 编码/解码操作模块 ──
import {
  encodeByLine, encodeWhole, encodeAll, encodeBytesDirect,
  decodeByLine, decodeWhole, decodeAll, decodeToBytes, compressBytes, decompressBytes,
  BYTE_DECODE_METHODS, parseColorList, bitwiseOperation,
} from '@/components/js/encodingOperations'

// ── 文件操作模块 ──
import {
  readFileBytes, writeFileWithBackup, writeFileDirect,
  calculateFileHash, parseFilePath, isFileUrl, getFileName,
} from '@/components/js/fileOperations'

// ── 文本处理操作模块 ──
import {
  applyTextOperation, fieldDeduplicate, parseTable,
} from '@/components/js/textOperations'

// ── 条码/二维码模块 ──
import {
  generateQrDataUrl, generateBarcodeDataUrl, decodeBarcodeImage,
  loadImageData, isImageBase64Text, imageBase64ToBytes,
} from '@/components/js/encodingCodec'

// ═══════════════════════════════════════════════════════════════
// 类型定义
// ═══════════════════════════════════════════════════════════════


const { t } = useI18n()
type ContextMenuTarget = 'input' | 'output'

interface ContextMenuState {
  show: boolean
  x: number
  y: number
  target: ContextMenuTarget
  selectedText: string
  cursorLine: number
  cursorCh: number
}

interface DialogState {
  show: boolean
  title: string
  message: string
  placeholder: string
  value: string
  callback: ((value: string) => void) | null
}

// ═══════════════════════════════════════════════════════════════
// 状态定义
// ═══════════════════════════════════════════════════════════════

const selectedMethod = ref<string>('all')               // 当前编码/解码方法
type DisplayFormat = | 'text' | 'bytes' | 'binary' | 'hex'
const displayFormat = ref<DisplayFormat>('text')        // 结果显示格式
const inEncoding = ref<string>('Auto')                  // 输入编码
const outEncoding = ref<string>('UTF-8')                // 输出编码
const processing = ref<boolean>(false)
const processByLine = ref<boolean>(false)

// 哈希算法按行处理时的文件大小上限（10MB）。
// 文件小于等于该阈值时允许逐行读取并输出每行 HASH；
// 文件大于该阈值时禁止选择“按行处理”。
const HASH_LINE_FILE_SIZE_LIMIT = 10 * 1024 * 1024

// 非哈希算法文件按行处理时的确认阈值（50MB）。
// 超过该大小会提示用户可能耗时较长，由用户确认是否继续。
const LARGE_FILE_LINE_CONFIRM_LIMIT = 50 * 1024 * 1024

const inputText = ref<string>('')
const outputText = ref<string>('')
const lastOutputBytes = ref<Uint8Array | null>(null)
const additionalText = ref<string>('')

const filePath = ref<string>('')
const isFileMode = ref<boolean>(false)
const fileSize = ref<number>(0)
const fileCreateTime = ref<string>('')
const fileModifyTime = ref<string>('')
// 当前文件是否已经确认过“大文件按行处理可能耗时较长”。
// 避免用户切换模式时确认一次，点编码/解码时又重复弹窗。
const largeFileLineConfirmed = ref<boolean>(false)

const encodingGroups = ref<any[]>([])

const isDragging = ref<boolean>(false)
// 输入框区域高度使用像素值，而不是百分比。
// 拖拽分隔条时直接根据鼠标位置与输入框顶部计算高度，避免 tab 栏/控制面板导致的分割条偏移。
const inputHeightPx = ref<number>(300)

const contextMenu = ref<ContextMenuState>({
  show: false,
  x: 0, y: 0,
  target: 'input',
  selectedText: '',
  cursorLine: 0,
  cursorCh: 0,
})

// 条码/二维码图片预览弹窗
const imageModal = ref<{ show: boolean; title: string; dataUrl: string }>({
  show: false,
  title: '',
  dataUrl: '',
})

// 颜色渲染结果（「颜色渲染」方法解析出的颜色列表，用于输出框上方渲染色块）
const colorRenderResults = ref<Array<{ r: number; g: number; b: number; hex: string; rgb: string }>>([])

// 颜色选择面板显隐
const colorPanelVisible = ref<boolean>(false)

// 当前选中的 tab：编码解码 / MD 渲染 / WebP-SVG 渲染
const activeTab = ref<'encode' | 'md' | 'image'>('encode')

const dialog = ref<DialogState>({
  show: false,
  title: '',
  message: '',
  placeholder: '',
  value: '',
  callback: null,
})

const dialogInputRef = ref<HTMLInputElement | null>(null)

// 条码/二维码方法名（走独立的图片生成/识别流程，不走文本编码管线）
const BARCODE_METHODS: string[] = ['qr', 'barcode']

// 位运算方法名（结合「附加」输入框作为 XOR/OR 的第二个操作数）
const BITWISE_METHODS: string[] = ['xor', 'or', 'not']

// 压缩方法名（编码=压缩，解码=解压，文件模式下直接读写字节）
const COMPRESS_METHODS: string[] = ['zlib', 'gzip', 'deflate', 'brotli']

// 文本级方法：不依赖输出编码，但“暴力输出编码”仍应支持直接展示解码结果。
const TEXT_BRUTE_METHODS: string[] = [
  'none',
  'html',
  'unicode',
  'ansi_usc2',
  'u_encode_16',
  'u_encode_10',
  'ansi_to_unicode',
  'regex',
]

// ═══════════════════════════════════════════════════════════════
// 计算属性
// ═══════════════════════════════════════════════════════════════

const fileName: ComputedRef<string> = computed((): string => getFileName(filePath.value))
const fileSizeText: ComputedRef<string> = computed((): string => formatFileSize(fileSize.value))

// 当前已知状态下是否应禁用“按行处理”开关。
// 仅用于 UI 展示；真正切换时还会再次通过文件系统校验大小。
const lineModeDisabled: ComputedRef<boolean> = computed<boolean>(() => {
  if (!isFileMode.value) return false
  if (isSha3Method(selectedMethod.value)) return true
  return isHashMethod(selectedMethod.value) && fileSize.value > HASH_LINE_FILE_SIZE_LIMIT
})

const inputSectionStyle: ComputedRef<Record<string, string>> = computed((): Record<string, string> => ({
  flex: `0 0 ${inputHeightPx.value}px`,
  overflow: 'hidden',
}))

const outputSectionStyle: ComputedRef<Record<string, string>> = computed((): Record<string, string> => ({
  flex: '1 1 0',
  minHeight: '0',
  overflow: 'hidden',
}))

// ═══════════════════════════════════════════════════════════════
// 分隔条拖动
// ═══════════════════════════════════════════════════════════════

function startResize(): void {
  isDragging.value = true
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'row-resize'
}

function onMouseMove(e: MouseEvent): void {
  if (!isDragging.value) return
  const container = document.querySelector('.encoding-decoder') as HTMLElement | null
  const inputSection = container?.querySelector('.input-section') as HTMLElement | null
  if (!container || !inputSection) return

  const inputRect = inputSection.getBoundingClientRect()
  const containerRect = container.getBoundingClientRect()

  // 鼠标相对输入框顶部的位置就是期望的输入框高度。
  // 这样计算不再依赖控制面板高度/百分比，分割条会紧跟鼠标。
  const desiredHeight = e.clientY - inputRect.top
  const minHeight = 80
  const maxHeight = Math.max(minHeight, containerRect.height - 80)
  inputHeightPx.value = Math.max(minHeight, Math.min(maxHeight, desiredHeight))
}

function stopResize(): void {
  isDragging.value = false
  document.body.style.userSelect = ''
  document.body.style.cursor = ''
}

// ═══════════════════════════════════════════════════════════════
// 文件模式管理
// ═══════════════════════════════════════════════════════════════

function clearFileMode(): void {
  isFileMode.value = false
  filePath.value = ''
  fileSize.value = 0
  fileCreateTime.value = ''
  fileModifyTime.value = ''
  largeFileLineConfirmed.value = false
  inputText.value = ''
  outputText.value = ''
}

function enterFileMode(path: string): void {
  filePath.value = path
  isFileMode.value = true
  largeFileLineConfirmed.value = false
  // 输入框只放文件内容预览（异步加载），不显示 file:/// 路径
  inputText.value = ''
  inEncoding.value = 'None'
  outEncoding.value = 'None'
  if (selectedMethod.value === 'all') {
    selectedMethod.value = 'base64'
  }
  // 哈希算法进入文件模式时默认按整体处理；用户确认文件大小后可再手动切换按行。
  if (isHashMethod(selectedMethod.value)) {
    processByLine.value = false
  }
  loadFileSize(path)
  loadFilePreview(path)
}

/** 异步读取文件大小（拖入后立即显示，不等编码/解码） */
async function loadFileSize(path: string): Promise<void> {
  try {
    const stat = await window.api?.electronAPI?.fs?.stat?.(parseFilePath(path))
    if (stat?.size) fileSize.value = stat.size
  } catch {
    // 读取失败忽略，后续编码/解码时还会再更新
  }
}

/** 净化预览文本：截断超长行，避免 CodeMirror 渲染超长单行卡死 */
function sanitizePreview(text: string): string {
  if (!text) return ''

  // 截断超长行，避免 CodeMirror lineWrapping 处理超长单行卡死
  const MAX_LINE = 2000
  return text.split('\n').map(l => (l.length > MAX_LINE ? l.substring(0, MAX_LINE) + '…' : l)).join('\n')
}

/** 读取文件前 52KB 作为输入框预览；超大文件（>50MB）直接跳过预览，避免卡死 */
async function loadFilePreview(path: string): Promise<void> {
  try {
    const clean = parseFilePath(path)
    const stat = await window.api?.electronAPI?.fs?.stat?.(clean)
    const size: number = stat?.size ?? 0

    const PREVIEW_BYTES = 52 * 1024
    const previewSize = Math.min(size, PREVIEW_BYTES)
    if (!previewSize) {
      inputText.value = ''
      return
    }
    const buffer = await window.api?.electronAPI?.fs?.readFile?.(clean, { start: 0, end: previewSize })
    let preview = sanitizePreview(new TextDecoder('utf-8').decode(new Uint8Array(buffer)))
    if (size > PREVIEW_BYTES) {
      preview += '\n\n【提示】当前文件大于 52KB，预览数据仅显示前 52KB，但不影响实际功能'
    }
    inputText.value = preview
  } catch {
    inputText.value = ''
  }
}

/**
 * 将文本统一按换行拆分为数组。
 * 兼容 Windows（\r\n）、旧 Mac（\r）和 Unix（\n）换行，避免每行末尾残留 \r。
 *
 * @param {string} text - 原始文本
 * @returns {string[]} 按行拆分后的文本数组
 */
function splitLines(text: string): string[] {
  return text.replace(/\r\n?/g, '\n').split('\n')
}

/**
 * 判断当前方法是否为纯 JS 实现的 SHA3。
 * SHA3 纯 JS 实现速度较慢，文件模式下会一次性/逐行执行大量同步计算，容易卡死界面。
 */
function isSha3Method(method: string): boolean {
  return method === 'sha3_256' || method === 'sha3_512'
}

/**
 * 判断字符集是否可以用浏览器本地 TextEncoder 快速处理。
 * 用于哈希逐行计算等场景，避免每一行都调用一次 Electron IPC。
 */
function isFastLocalTextEncoding(encoding: string): boolean {
  const e = (encoding ?? '').toLowerCase().trim()
  return e === 'none' || e === 'utf-8' || e === 'utf8' || e === 'auto'
}

/**
 * 将单行文本转为字节。
 * 常见编码直接本地处理；其他编码仍走主进程编码服务。
 */
async function lineTextToBytes(text: string, encoding: string): Promise<Uint8Array> {
  if (isFastLocalTextEncoding(encoding)) {
    return new TextEncoder().encode(text)
  }
  return AutoToEncode(text, encoding, '')
}

/**
 * 读取当前文件大小并同步到 fileSize。
 * 读取失败时返回 0，由调用方决定如何处理。
 */
async function refreshCurrentFileSize(): Promise<number> {
  if (!isFileMode.value || !filePath.value) return 0
  const cleanPath: string = parseFilePath(filePath.value)
  const stat = await window.api?.electronAPI?.fs?.stat?.(cleanPath)
  const size: number = stat?.size ?? 0
  fileSize.value = size
  return size
}

/**
 * 校验当前状态下是否允许切换到“按行处理”。
 *
 * 只有哈希算法在文件模式下有大小限制：
 *   - 文件 <= 10MB：允许按行处理；
 *   - 文件 > 10MB：禁止按行处理；
 *   - 非哈希、非文件模式：始终允许。
 *
 * @returns {Promise<{ allowed: boolean; reason: string }>}
 */
async function checkLineModeAllowed(): Promise<{ allowed: boolean; reason: string }> {
  // 非哈希方法不限制按行处理
  if (!isHashMethod(selectedMethod.value)) {
    return { allowed: true, reason: '' }
  }

  // 非文件模式（直接编辑文本）不做 10MB 限制
  if (!isFileMode.value || !filePath.value) {
    return { allowed: true, reason: '' }
  }

  // SHA3 纯 JS 实现不适合文件模式，直接禁止按行处理，避免界面卡死。
  if (isSha3Method(selectedMethod.value)) {
    return { allowed: false, reason: t('Enc.Alert.Sha3NoFileMode') }
  }

  try {
    const size: number = await refreshCurrentFileSize()
    if (size > HASH_LINE_FILE_SIZE_LIMIT) {
      return {
        allowed: false,
        reason: t('Enc.Msg.HashLineLimit', { size: formatFileSize(size) }),
      }
    }
    return { allowed: true, reason: '' }
  } catch (err: any) {
    return { allowed: false, reason: `无法读取文件大小：${err?.message ?? '未知错误'}` }
  }
}

/**
 * 非哈希算法、文件模式、按行处理时的“大文件耗时确认”。
 *
 * - 文件 <= 50MB：直接放行；
 * - 文件 > 50MB：弹出确认框，用户取消则返回 false；
 * - 用户已经确认过当前文件，则不再重复弹窗。
 */
async function ensureLargeFileLineConfirm(): Promise<boolean> {
  if (isHashMethod(selectedMethod.value)) return true
  if (!isFileMode.value || !filePath.value || !processByLine.value) return true

  let size: number
  try {
    size = await refreshCurrentFileSize()
  } catch {
    // 大小读取失败时不在这一步拦截，后续真正读取文件会给出更明确错误。
    return true
  }

  if (size <= LARGE_FILE_LINE_CONFIRM_LIMIT) return true
  if (largeFileLineConfirmed.value) return true

  const ok: boolean = await $alert.confirm(
      t('Enc.Hint.LargeFileByLine'),
      t('Enc.Msg.LargeFileConfirm', { size: formatFileSize(size) }),
      { confirmText: t('common.continue'), cancelText: t('common.cancel'), type: 'warning' }
  )
  if (ok) {
    largeFileLineConfirmed.value = true
  }
  return ok
}

/**
 * 计算单行文本的哈希值。
 *
 * @param {string} line        - 单行文本
 * @param {string} method      - 哈希算法方法名
 * @param {string} inEncoding  - 输入编码
 * @returns {Promise<string>} 大写十六进制 HASH 字符串
 */
async function hashSingleLine(line: string, method: string, inEncoding: string): Promise<string> {
  const bytes: Uint8Array = await lineTextToBytes(line, inEncoding)
  const hashVal: string = await computeHash(method, bytes)
  return hashVal.toUpperCase()
}

/**
 * 对整段文本按行计算 HASH。
 * 空行保留为空行；计算失败的行写入错误占位，保证输出行数与输入一致。
 *
 * @param {string} text        - 原始文本
 * @param {string} method      - 哈希算法方法名
 * @param {string} inEncoding  - 输入编码
 * @returns {Promise<string>} 每行 HASH 按换行连接后的文本
 */
async function computeLineHashes(
    text: string,
    method: string,
    inEncoding: string,
    onProgress?: (done: number, total: number) => void
): Promise<string> {
  const lines: string[] = splitLines(text)
  const results: string[] = []
  const total: number = lines.length

  for (let index = 0; index < lines.length; index++) {
    const line = lines[index]
    // 空行直接输出空行，保持行号对应关系
    if (!line.trim()) {
      results.push('')
      continue
    }

    try {
      results.push(await hashSingleLine(line, method, inEncoding))
    } catch (err: any) {
      results.push(`[HASH计算失败: ${err?.message ?? '未知错误'}]`)
    }

    const processed: number = index + 1
    if (onProgress && (processed % 2000 === 0 || processed === total)) {
      onProgress(processed, total)
    }
    if (processed % 2000 === 0) {
      // 每隔 2000 行让出一次事件循环，保证哈希按行处理时界面仍可响应并刷新进度。
      await new Promise(resolve => setTimeout(resolve, 0))
    }
  }

  // 空行/极少行时兜底通知一次总进度
  if (onProgress) {
    onProgress(total, total)
  }

  return results.join('\n')
}

/**
 * 生成哈希算法“按行处理”的新文件路径。
 * 不覆盖原文件，而是在原文件路径后追加 `.linehash.txt`。
 *
 * @param {string} originalPath - 原文件路径（可能带 file:// 前缀）
 * @returns {string} 新文件绝对路径
 */
function buildLineHashOutputPath(originalPath: string): string {
  const cleanPath: string = parseFilePath(originalPath)
  return `${cleanPath}.linehash.txt`
}

/**
 * 文件模式 + 哈希算法 + 按行处理：
 *   1. 再次确认文件大小不超过 10MB；
 *   2. 读取文件并解码为文本；
 *   3. 逐行计算 HASH；
 *   4. 将每行 HASH 写入新文件（不覆盖原文件）。
 */
async function handleFileHashByLine(): Promise<void> {
  const check = await checkLineModeAllowed()
  if (!check.allowed) {
    processByLine.value = false
    outputText.value = `❌ ${check.reason}`
    return
  }

  outputText.value = '正在按行计算文件 HASH...'
  const { bytes, size, ctime, mtime }: FileReadResult = await readFileBytes(
      filePath.value,
      (pct: number): void => { outputText.value = `读取文件中... ${pct}%` }
  )
  fileSize.value = size
  fileCreateTime.value = ctime
  fileModifyTime.value = mtime

  const text: string = await AutoToDecode(bytes, inEncoding.value, '')
  const totalLines: number = splitLines(text).length
  const lineHashes: string = await computeLineHashes(
      text,
      selectedMethod.value,
      inEncoding.value,
      (done: number, total: number): void => {
        outputText.value = `正在按行计算文件 HASH... ${done}/${total} 行`
      }
  )
  const outputPath: string = buildLineHashOutputPath(filePath.value)
  const outputBytes: Uint8Array = await AutoToEncode(lineHashes, outEncoding.value, '')
  await writeFileDirect(outputPath, outputBytes)

  outputText.value = [
    t('Enc.Alert.HashSavedToNewFile'),
    `原文件: ${filePath.value}`,
    `新文件: ${outputPath}`,
    `哈希算法: ${selectedMethod.value.toUpperCase()}`,
    `文件大小: ${formatFileSize(size)}`,
    t('Enc.Label.ProcessByLine'),
    `输入行数: ${totalLines} 行`,
    `新文件大小: ${formatFileSize(outputBytes.length)}`,
  ].join('\n')
}

/**
 * 文本模式 + 哈希算法 + 按行处理：
 * 对输入框文本逐行计算 HASH 并输出到输出框。
 */
async function handleTextHashByLine(): Promise<void> {
  outputText.value = '正在按行计算 HASH...'
  const lineHashes: string = await computeLineHashes(
      inputText.value,
      selectedMethod.value,
      inEncoding.value,
      (done: number, total: number): void => {
        outputText.value = `正在按行计算 HASH... ${done}/${total} 行`
      }
  )
  outputText.value = convertDisplayFormat(lineHashes, displayFormat.value)
}

/**
 * 哈希算法统一入口。
 * 处理两种模式：
 *   - 整体处理：整个文件/整段文本计算一个 HASH；
 *   - 按行处理：文件模式输出每行 HASH 到新文件，文本模式输出每行 HASH 到输出框。
 */
async function handleHashMethod(): Promise<void> {
  if (processByLine.value) {
    if (isFileMode.value && filePath.value) {
      await handleFileHashByLine()
    } else {
      await handleTextHashByLine()
    }
    return
  }

  if (isFileMode.value && filePath.value) {
    if (isSha3Method(selectedMethod.value)) {
      processByLine.value = false
      outputText.value = '❌ SHA3 不支持文件模式，请使用 SHA256 / SHA512'
      return
    }

    outputText.value = '正在计算文件哈希...'
    const stat = await window.api?.electronAPI?.fs?.stat?.(parseFilePath(filePath.value))
    const size = stat?.size ?? 0
    fileSize.value = size
    const hashVal: string = await calculateFileHash(
        filePath.value,
        selectedMethod.value,
        size,
        (pct: number, label: string): void => { outputText.value = label }
    )
    outputText.value = buildFileHashResult(hashVal)
    return
  }

  outputText.value = '正在计算 HASH...'
  const bytes: Uint8Array = await AutoToEncode(inputText.value, inEncoding.value)
  const hashVal: string = await computeHash(selectedMethod.value, bytes)
  const display: string = displayFormat.value !== 'text'
      ? convertDisplayFormat(hashVal.toUpperCase(), displayFormat.value)
      : hashVal.toUpperCase()
  outputText.value = `${selectedMethod.value.toUpperCase()}: ${display}`
}

// ═══════════════════════════════════════════════════════════════
// 核心处理：编码
// ═══════════════════════════════════════════════════════════════

/**
 * 执行编码操作。
 * 流程：
 *   1. 条码/二维码：直接生成图片（弹窗预览）
 *   2. 文件模式：读取文件字节 → 执行字节级哈希（如需）→ 编码
 *   3. ALL 模式：遍历所有方法
 *   4. 普通模式：按行 or 整体编码 → displayFormat 格式化 → 输出
 */
async function handleEncode(): Promise<void> {
  if (!inputText.value.trim() && !filePath.value) {
    outputText.value = '请输入要编码的内容，或将文件拖入输入框'
    return
  }

  processing.value = true
  try {

    // ── 哈希算法：统一走 hash 处理（支持整体/按行） ──
    if (isHashMethod(selectedMethod.value)) {
      await handleHashMethod()
      return
    }

    // ── 条码/二维码生成（图片显示在弹窗） ──
    if (BARCODE_METHODS.includes(selectedMethod.value)) {
      const dataUrl: string = selectedMethod.value === 'qr'
          ? await generateQrDataUrl(inputText.value)
          : await generateBarcodeDataUrl(inputText.value)
      imageModal.value = {
        show: true,
        title: selectedMethod.value === 'qr' ? '二维码生成结果' : t('Enc.Label.BarcodeResult'),
        dataUrl,
      }
      outputText.value = '✅ 已生成图片（弹窗中预览，可点击"保存图片"保存到本地）'
      return
    }

    // ── 位运算（XOR/OR/NOT）：结合「附加」输入框作为第二个操作数 ──
    if (BITWISE_METHODS.includes(selectedMethod.value)) {
      if (isFileMode.value && filePath.value) {
        outputText.value = t('Enc.Alert.BitwiseFileMode')
        return
      }
      await handleBitwiseOperation(selectedMethod.value as 'xor' | 'or' | 'not', false)
      return
    }

    // ── 文件模式 ──
    if (isFileMode.value && filePath.value) {
      if (selectedMethod.value === 'all') {
        outputText.value = '文件模式不支持 ALL 模式，请选择具体的编码方法'
        return
      }

      // 非哈希大文件：真正开始按行处理前再确认一次，避免读取完整文件后才弹提示。
      if (processByLine.value && !(await ensureLargeFileLineConfirm())) {
        processByLine.value = false
        outputText.value = t('Enc.Msg.CancelByLine')
        return
      }

      outputText.value = '正在读取文件...'
      const { bytes, size, ctime, mtime }: FileReadResult = await readFileBytes(
          filePath.value,
          (pct: number): void => { outputText.value = `读取文件中... ${pct}%` }
      )
      fileSize.value = size
      fileCreateTime.value = ctime
      fileModifyTime.value = mtime

      // 按行处理：先把文件按输入编码还原为文本，再逐行编码，最后保存回原文件。
      // 这里覆盖 Base64/Hex/URL 等字节类方法，确保“按行读取 -> 编码 -> 按行输出”生效。
      if (processByLine.value) {
        outputText.value = '正在按行编码...'
        const text: string = await AutoToDecode(bytes, inEncoding.value, '')
        const encoded: string = await encodeByLine(splitLines(text), selectedMethod.value, inEncoding.value)
        await saveResultToFile(encoded)
        return
      }

      // 字节类编码方法：直接用文件原始字节编码，避免字节→文本→字节往返导致二进制膨胀
      if (BYTE_DECODE_METHODS.includes(selectedMethod.value)) {
        if (COMPRESS_METHODS.includes(selectedMethod.value)) {
          // 压缩：直接把文件字节压缩并写回原文件（生成压缩包）
          const compressed = await compressBytes(bytes, selectedMethod.value)
          const { backupPath } = await writeFileWithBackup(filePath.value, compressed)
          outputText.value = [
            t('Enc.Alert.CompressedSaved'),
            `原文件: ${filePath.value}`,
            `备份: ${backupPath}`,
            `压缩格式: ${selectedMethod.value}`,
            `原大小: ${formatFileSize(bytes.length)}（${bytes.length} 字节）`,
            `压缩后: ${formatFileSize(compressed.length)}（${compressed.length} 字节）`,
          ].join('\n')
          return
        }
        const encoded: string = await encodeBytesDirect(bytes, selectedMethod.value)
        await saveResultToFile(encoded)
        return
      }

      const text: string = await AutoToDecode(bytes, inEncoding.value, '')
      // 走到这里说明是整体处理（按行处理已在前面提前返回）
      const encoded: string = await encodeWhole(text, selectedMethod.value, inEncoding.value)
      await saveResultToFile(encoded)
      return
    }

    // ── ALL 模式 ──
    if (selectedMethod.value === 'all') {
      outputText.value = '正在尝试所有编码方法...'
      outputText.value = await encodeAll(inputText.value, processByLine.value, inEncoding.value)
      return
    }

    // ── 普通模式 ──
    if (processByLine.value) outputText.value = '正在按行编码...'
    const raw: string = processByLine.value
        ? await encodeByLine(splitLines(inputText.value), selectedMethod.value, inEncoding.value)
        : await encodeWhole(inputText.value, selectedMethod.value, inEncoding.value)
    outputText.value = convertDisplayFormat(raw, displayFormat.value)

    // 压缩编码：记录压缩字节，供「保存到文件」直接写压缩包
    if (!processByLine.value && COMPRESS_METHODS.includes(selectedMethod.value)) {
      const inputBytes: Uint8Array = await AutoToEncode(inputText.value, inEncoding.value)
      lastOutputBytes.value = await compressBytes(inputBytes, selectedMethod.value)
    } else {
      lastOutputBytes.value = null
    }

  } catch (err: any) {
    console.error('[Encode] 编码失败:', err)
    outputText.value = t('Enc.Msg.EncodeFailedFw', { msg: err.message })
  } finally {
    processing.value = false
  }
}

// ═══════════════════════════════════════════════════════════════
// 核心处理：解码
// ═══════════════════════════════════════════════════════════════

/**
 * 执行解码操作。
 * 流程：
 *   1. 条码/二维码：输入为图片 Base64 则直接识别；否则弹出"打开文件"对话框选择图片识别
 *   2. 文件模式：读取文件 → 以 UTF-8 解释文本 → 解码 → 按 outEncoding 保存
 *   3. ALL 模式：遍历所有方法
 *   4. 普通模式：按行 or 整体解码 → displayFormat 格式化 → 输出
 */
async function handleDecode(): Promise<void> {
  if (!inputText.value.trim() && !filePath.value) {
    outputText.value = '请输入要解码的内容，或将文件拖入输入框'
    return
  }

  processing.value = true
  try {

    // 哈希方法单向：无论点编码还是解码，都执行哈希计算
    if (isHashMethod(selectedMethod.value)) {
      await handleHashMethod()
      return
    }

    // ── 条码/二维码识别 ──
    if (BARCODE_METHODS.includes(selectedMethod.value)) {
      let bytes: Uint8Array
      if (inputText.value.trim() && isImageBase64Text(inputText.value)) {
        // 输入框是图片 Base64（dataURL 或纯 Base64）→ 直接识别
        bytes = imageBase64ToBytes(inputText.value)
      } else {
        // 输入框不是 Base64（可能是文本/空）→ 弹出"打开文件"对话框选择图片
        outputText.value = '正在选择要识别的图片文件...'
        const filePath: string | null = await window.api?.selectFile?.()
        if (!filePath) {
          outputText.value = '已取消选择文件'
          return
        }
        const r: { bytes: Uint8Array } = await readFileBytes(
            filePath,
            (pct: number): void => { outputText.value = `读取图片中... ${pct}%` }
        )
        bytes = r.bytes
      }

      outputText.value = '正在识别条码/二维码...'
      const imageData: ImageData = await loadImageData(bytes)
      const text: string = await decodeBarcodeImage(imageData)
      outputText.value = `✅ 识别结果：\n${text}`
      return
    }

    // ── 颜色渲染：解析输入中的 RGB/HEX 颜色并在输出框上方渲染色块 ──
    if (selectedMethod.value === 'color_render') {
      if (isFileMode.value && filePath.value) {
        outputText.value = '颜色渲染不支持文件模式，请退出文件模式后使用'
        return
      }
      await handleColorRender()
      return
    }

    // ── 位运算（XOR/OR/NOT）：结合「附加」输入框作为第二个操作数 ──
    if (BITWISE_METHODS.includes(selectedMethod.value)) {
      if (isFileMode.value && filePath.value) {
        outputText.value = t('Enc.Alert.BitwiseFileMode')
        return
      }
      await handleBitwiseOperation(selectedMethod.value as 'xor' | 'or' | 'not', true)
      return
    }

    // ── 文件模式 ──
    if (isFileMode.value && filePath.value) {
      if (selectedMethod.value === 'all') {
        outputText.value = '文件模式不支持 ALL 模式，请选择具体的解码方法'
        return
      }

      // 非哈希大文件：真正开始按行处理前再确认一次，避免读取完整文件后才弹提示。
      if (processByLine.value && !(await ensureLargeFileLineConfirm())) {
        processByLine.value = false
        outputText.value = t('Enc.Msg.CancelByLine')
        return
      }

      outputText.value = '正在读取文件...'
      const { bytes, size, ctime, mtime }: FileReadResult = await readFileBytes(
          filePath.value,
          (pct: number): void => { outputText.value = `读取文件中... ${pct}%` }
      )
      fileSize.value = size
      fileCreateTime.value = ctime
      fileModifyTime.value = mtime

      // 按行处理：按输入编码还原文本后逐行解码，并保存回原文件。
      if (processByLine.value) {
        outputText.value = '正在按行解码...'
        const text: string = await AutoToDecode(bytes, inEncoding.value, '')
        const decoded: string = await decodeByLine(
            splitLines(text),
            selectedMethod.value,
            inEncoding.value,
            outEncoding.value
        )
        await saveResultToFile(decoded)
        return
      }

      // 压缩方法：直接解压文件原始字节（支持其他程序生成的压缩包）
      if (COMPRESS_METHODS.includes(selectedMethod.value)) {
        const decompressed = await decompressBytes(bytes, selectedMethod.value)
        const { backupPath } = await writeFileWithBackup(filePath.value, decompressed)
        outputText.value = [
          t('Enc.Alert.DecompressedSaved'),
          `原文件: ${filePath.value}`,
          `备份: ${backupPath}`,
          `压缩格式: ${selectedMethod.value}`,
          `原大小: ${formatFileSize(bytes.length)}（${bytes.length} 字节）`,
          `解压后: ${formatFileSize(decompressed.length)}（${decompressed.length} 字节）`,
        ].join('\n')
        return
      }

      const text: string = await AutoToDecode(bytes, inEncoding.value, '')
      // 走到这里说明是整体处理（按行处理已在前面提前返回）
      const decoded: string = await decodeWhole(text, selectedMethod.value, inEncoding.value, outEncoding.value)
      await saveResultToFile(decoded)
      return
    }

    // ── ALL 模式 ──
    if (selectedMethod.value === 'all') {
      outputText.value = '正在尝试所有解码方法...'
      outputText.value = await decodeAll(inputText.value, processByLine.value, inEncoding.value, outEncoding.value)
      return
    }

    // ── 普通模式 ──
    if (processByLine.value) outputText.value = '正在按行解码...'
    const raw: string = processByLine.value
        ? await decodeByLine(splitLines(inputText.value), selectedMethod.value, inEncoding.value, outEncoding.value)
        : await decodeWhole(inputText.value, selectedMethod.value, inEncoding.value, outEncoding.value)
    outputText.value = convertDisplayFormat(raw, displayFormat.value)

    // 压缩解码：记录解压字节，供「保存到文件」直接写原始数据
    if (!processByLine.value && COMPRESS_METHODS.includes(selectedMethod.value)) {
      lastOutputBytes.value = await decodeToBytes(inputText.value, selectedMethod.value, inEncoding.value)
    } else {
      lastOutputBytes.value = null
    }

  } catch (err: any) {
    console.error('[Decode] 解码失败:', err)
    outputText.value = t('Enc.Msg.DecodeFailedFw', { msg: err.message })
  } finally {
    processing.value = false
  }
}

/**
 * 颜色渲染：解析输入框中的 RGB / HEX 颜色，并在输出框上方渲染色块，
 * 同时把每个颜色的 HEX / RGB 文本写入输出框，便于用户查看与复制。
 */
async function handleColorRender(): Promise<void> {
  const colors = parseColorList(inputText.value)
  if (!colors.length) {
    colorRenderResults.value = []
    outputText.value = '❌ 未识别到颜色，请输入 RGB(223,0,223) 或 #DF00DF 等格式'
    return
  }

  colorRenderResults.value = colors
  outputText.value = [
    t('Enc.Label.ColorRenderResult'),
    `共识别到 ${colors.length} 个颜色：`,
    '',
    ...colors.map((c: { r: number; g: number; b: number; hex: string; rgb: string }, i: number) =>
        `${i + 1}. HEX: ${c.hex}    RGB: ${c.rgb}`),
  ].join('\n')
}

/**
 * 位运算执行（XOR / OR / NOT）。
 * XOR / OR 需要「附加」输入框提供第二个操作数（密钥 / 掩码），
 * 缺失时在输出框提示使用方法；NOT 只需要输入框内容。
 *
 * 2026-11-15 修复（见 CLAUDE.md 3.1112）：
 *  1. 解码（isDecode=true）与编码区分语义——OR 解码执行反向按位清除并提示不可逆；
 *  2. 输入按 HEX 自动嗅探（编码输出的 HEX 拷回输入框解码可还原，与操作数同口径）；
 *  3. 尊重「显示结果」格式：文本可还原时优先展示 文本，HEX 始终附带供复制回填。
 *
 * @param {'xor'|'or'|'not'} op - 运算类型
 * @param {boolean} isDecode - 是否解码方向（编码=false / 解码=true）
 */
async function handleBitwiseOperation(op: 'xor' | 'or' | 'not', isDecode: boolean): Promise<void> {
  const labels: Record<'xor' | 'or' | 'not', string> = {
    xor: t('Enc.Label.Xor'),
    or: t('Enc.Label.Or'),
    not: t('Enc.Label.Not'),
  }

  // 输入框为空提示
  if (!inputText.value.trim()) {
    outputText.value = [
      `=== ${labels[op]} ===`,
      t('Enc.Alert.InputEmpty'),
    ].join('\n')
    return
  }

  // XOR / OR 需要附加框提供第二个操作数，缺失时给出使用说明
  if ((op === 'xor' || op === 'or') && !additionalText.value.trim()) {
    outputText.value = [
      `=== ${labels[op]} ===`,
      t('Enc.Alert.MissingOperand'),
      '',
      t('Enc.Label.Usage'),
      t('Enc.Hint.Step1'),
      t('Enc.Hint.Step2'),
      t('Enc.Hint.AppendixFormat'),
      t('Enc.Hint.Step3'),
      '',
      t('Enc.Hint.HexOutput'),
    ].join('\n')
    return
  }

  processing.value = true
  try {
    const { bytes: outBytes, inputHexParsed, orReverse } = await bitwiseOperation(
        inputText.value,
        additionalText.value,
        op,
        inEncoding.value,
        isDecode,
    )
    const hexText: string = Array.from(outBytes)
        .map((b: number) => b.toString(16).padStart(2, '0').toUpperCase())
        .join('')

    // 按「显示结果」格式准备主展示内容：text 时尝试按输出编码还原文本，
    // 还原出乱码（替换符/控制字符占比过高）则回退 HEX。
    let textOut: string | null = null
    if (outBytes.length > 0) {
      const decoded: string = await AutoToDecode(outBytes, outEncoding.value, '')
      const replacementChars: number = (decoded.match(/\uFFFD/g) || []).length
      let controlChars: number = 0
      for (let i: number = 0; i < decoded.length; i++) {
        const c: number = decoded.charCodeAt(i)
        if ((c < 0x20 && c !== 0x0A && c !== 0x0D && c !== 0x09) || c === 0x7F) controlChars++
      }
      if (replacementChars === 0 && decoded.length > 0
          && controlChars / Math.max(decoded.length, 1) < 0.3) {
        textOut = decoded
      }
    }

    const lines: string[] = [
      `=== ${labels[op]} ${isDecode ? t('Enc.Action.Decode') + ' ' : ''}${t('Enc.Label.ResultSuffix')} ===`,
    ]
    if (orReverse) lines.push(t('Enc.Hint.OrIrreversible'))
    if (displayFormat.value === 'text' && textOut !== null) {
      lines.push(`${t('Enc.Label.ResultText')}: ${textOut || '(空)'}`)
    }
    lines.push(`${t('Enc.Label.ResultHex')}: ${hexText || '(空)'}`)
    lines.push(`${t('Enc.Label.ByteCount')}: ${outBytes.length}`)
    lines.push('')

    const inputNote: string = inputHexParsed
        ? t('Enc.Hint.InputParsedHex')
        : t('Enc.Hint.InputParsedText')
    lines.push(`${t('Enc.Label.InputLabel')}(${inEncoding.value}): ${inputText.value}（${inputNote}）`)
    if (op !== 'not') lines.push(`${t('Enc.Label.Operand')}: ${additionalText.value}`)
    if (displayFormat.value !== 'text' && textOut !== null) {
      lines.push(`${t('Enc.Label.ResultText')}: ${textOut}`)
    }
    outputText.value = lines.filter(l => l !== '').join('\n')
  } catch (err: any) {
    outputText.value = `❌ ${labels[op]} 运算失败：${err.message}`
  } finally {
    processing.value = false
  }
}

// ═══════════════════════════════════════════════════════════════
// 取色 / 自签证书
// ═══════════════════════════════════════════════════════════════

/**
 * 打开屏幕取色器：拾取屏幕上任意位置（含程序窗口外）的颜色。
 * 成功后将「RGB(r,g,b)」与「#RRGGBB」两种结果追加到输入框，
 * 并在输出框给出 HEX / RGB 反馈。
 */
async function handlePickColor(): Promise<void> {
  try {
    const res: { canceled: boolean; hex?: string; rgb?: string } | undefined = await window.api?.startColorPicker?.()
    if (!res || res.canceled || !res.hex) return

    // 左键取色成功后，把 RGB 与 HEX 两种格式都回填到输入文本框（各占一行）
    const picked: string[] = []
    if (res.rgb) picked.push(res.rgb)
    picked.push(res.hex)
    const pickedText: string = picked.join('\n')

    inputText.value = inputText.value
        ? inputText.value.replace(/\s+$/, '') + '\n' + pickedText
        : pickedText

    outputText.value = [
      t('Enc.Label.PickColorResult'),
      `HEX: ${res.hex}`,
      `RGB: ${res.rgb ?? ''}`,
      t('Enc.Alert.ColorAppended'),
    ].join('\n')
  } catch (err: any) {
    outputText.value = `❌ 取色失败: ${err.message}`
  }
}

/**
 * 颜色选择面板「确定」回调：把选中的 RGB + HEX 写入输入框。
 * @param {{ r: number; g: number; b: number; hex: string; rgb: string }} color
 */
function handleColorPanelPick(color: { r: number; g: number; b: number; hex: string; rgb: string }): void {
  if (!color || !color.hex) return

  const pickedText: string = [color.rgb, color.hex].join('\n')
  inputText.value = inputText.value
      ? inputText.value.replace(/\s+$/, '') + '\n' + pickedText
      : pickedText

  outputText.value = [
    t('Enc.Label.ColorPanelResult'),
    `HEX: ${color.hex}`,
    `RGB: ${color.rgb}`,
    t('Enc.Alert.Appended'),
  ].join('\n')
}

/** 校验单个域名/IP（支持 *.example.com 通配、IPv4、IPv6） */
function isValidCertDomain(d: string): boolean {
  if (/^(\d{1,3}\.){3}\d{1,3}$/.test(d)) {
    return d.split('.').every((p: string) => Number(p) >= 0 && Number(p) <= 255)
  }
  if (d.includes(':') && /^[0-9a-fA-F:]+$/.test(d)) return true
  return /^(\*\.)?[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$/.test(d)
}

/**
 * 生成自签域名证书：在"附加"框填写域名或 IP（多个用逗号分隔），
 * 同时生成根证书（Root CA）+ 域名证书（含 SAN），结果以 PEM 文本输出。
 */
async function handleGenerateSelfSignedCert(): Promise<void> {
  const raw: string = additionalText.value.trim()
  if (!raw) {
    outputText.value = t('Enc.Msg.NeedDomainForCert')
    return
  }
  const domains: string[] = raw.split(/[,，\s]+/).map((s: string) => s.trim()).filter(Boolean)
  if (!domains.length) {
    outputText.value = t('Enc.Msg.NoValidDomain')
    return
  }
  const bad: string[] = domains.filter((d: string) => !isValidCertDomain(d))
  if (bad.length) {
    outputText.value = t('Enc.Msg.InvalidDomain', { list: bad.join(', ') })
    return
  }

  processing.value = true
  try {
    const res: any = await window.api?.generateSelfSignedCert?.(domains)
    if (!res) {
      outputText.value = '❌ 证书生成服务不可用'
      return
    }
    if (!res.ok || res.error) {
      outputText.value = t('Enc.Msg.GenerateFailed', { msg: res.error || t('common.unknownError') })
      return
    }
    outputText.value = [
      t('Enc.Cert.SelfSignedResult'),
      t('Enc.Msg.DomainIp', { list: domains.join(', ') }),
      '',
      t('Enc.Cert.RootCa'),
      res.caCert,
      t('Enc.Cert.RootCaKey'),
      res.caKey,
      t('Enc.Cert.DomainCert'),
      res.leafCert,
      t('Enc.Cert.DomainCertKey'),
      res.leafKey,
      '',
      t('Enc.Hint.RootCaInstall'),
      t('Enc.Msg.CertUsage'),
    ].join('\n')
  } catch (err: any) {
    outputText.value = t('Enc.Msg.GenerateFailed', { msg: err.message })
  } finally {
    processing.value = false
  }
}

// ═══════════════════════════════════════════════════════════════
// 文件保存辅助
// ═══════════════════════════════════════════════════════════════

/** 将编码/解码结果保存回原文件（文件模式），写入前使用 outEncoding 转字节 */
async function saveResultToFile(result: string): Promise<void> {
  try {
    const bytes: Uint8Array = await AutoToEncode(result, outEncoding.value, '')
    const { backupPath } = await writeFileWithBackup(filePath.value, bytes)
    const preview: string = result.length > 1000
        ? result.substring(0, 1000) + t('Enc.Label.ContentTooLong')
        : result
    outputText.value = [
      t('Enc.Alert.SavedOriginal'),
      `原文件: ${filePath.value}`,
      `备份: ${backupPath}`,
      `输出编码: ${outEncoding.value}`,
      `文件大小: ${formatFileSize(bytes.length)}`,
      processByLine.value ? t('Enc.Label.ProcessByLine') : t('Enc.Label.ProcessWhole'),
      '',
      preview,
    ].join('\n')
  } catch (err: any) {
    outputText.value = `编码/解码结果:\n${result}\n\n❌ 写入文件失败: ${err.message}`
  }
}

/** 构造文件哈希结果的展示文本 */
function buildFileHashResult(hashVal: string): string {
  const display: string = displayFormat.value !== 'text'
      ? convertDisplayFormat(hashVal.toUpperCase(), displayFormat.value)
      : hashVal.toUpperCase()
  return [
    `文件: ${fileName.value}`,
    `大小: ${fileSizeText.value}`,
    `创建时间: ${formatDateTime(fileCreateTime.value)}`,
    `修改时间: ${formatDateTime(fileModifyTime.value)}`,
    `${selectedMethod.value.toUpperCase()}: ${display}`,
  ].join('\n')
}

/**
 * 保存条码/二维码生成图片（弹窗"保存图片"按钮）：
 * dataURL → 字节 → 系统保存对话框 → 直接写盘。
 */
async function handleSaveImage(): Promise<void> {
  const dataUrl: string = imageModal.value.dataUrl
  if (!dataUrl) return
  try {
    const res: { canceled: boolean; filePath?: string } | undefined = await window.api?.selectSaveFile?.()
    if (!res || res.canceled || !res.filePath) return
    const bytes: Uint8Array = imageBase64ToBytes(dataUrl)
    await writeFileDirect(res.filePath, bytes)
    outputText.value = `✅ 图片已保存：${res.filePath}`
  } catch (err: any) {
    outputText.value = `❌ 图片保存失败：${err.message}`
  }
}

// ═══════════════════════════════════════════════════════════════
// 文件拖放 / 右键菜单
// ═══════════════════════════════════════════════════════════════

/** 拖入文件：只接收路径，进入文件模式（主进程按需读取） */
function handleFileDrop(path: string): void {
  if (!path) return
  enterFileMode(`file:///${path}`)
}

/** 通过文件选择对话框打开文件 */
async function handleOpenFile(): Promise<void> {
  try {
    const p: string | null = await window.api?.selectFile?.()
    if (!p) return
    enterFileMode(`file:///${p}`)
  } catch (err: any) {
    outputText.value = `❌ 打开文件失败: ${err.message}`
  }
}

/**
 * 高亮编辑器右键事件 → 打开自定义右键菜单。
 * 菜单的窗口边界校正由 EncodingContextMenu 子组件内部完成。
 */
function onEditorContextMenu(
    target: ContextMenuTarget,
    payload: { event: MouseEvent; selectedText: string; cursorLine: number; cursorCh: number }
): void {
  contextMenu.value = {
    show: true,
    x: payload.event.clientX,
    y: payload.event.clientY,
    target,
    selectedText: payload.selectedText,
    cursorLine: payload.cursorLine,
    cursorCh: payload.cursorCh,
  }
}

function closeContextMenu(): void {
  contextMenu.value.show = false
}

/**
 * 切换处理模式（按行 / 整体）。
 *
 * 哈希算法在文件模式下有大小限制：
 *   - 切到“整体处理”始终允许；
 *   - 切到“按行处理”时，文件 > 10MB 会拒绝切换。
 */
async function toggleProcessMode(): Promise<void> {
  const targetMode: boolean = !processByLine.value

  if (targetMode) {
    const check = await checkLineModeAllowed()
    if (!check.allowed) {
      processByLine.value = false
      outputText.value = `❌ ${check.reason}`
      closeContextMenu()
      return
    }

    // 非哈希大文件：切换按行处理前确认是否接受较长耗时。
    if (!isHashMethod(selectedMethod.value)) {
      const confirmed: boolean = await ensureLargeFileLineConfirm()
      if (!confirmed) {
        outputText.value = t('Enc.Msg.CancelSwitchByLine')
        closeContextMenu()
        return
      }
    }
  }

  processByLine.value = targetMode
  outputText.value = t('Enc.Msg.ModeSwitched', { mode: processByLine.value ? t('Enc.Msg.ModeByLine') : t('Enc.Msg.ModeWhole') })
  closeContextMenu()
}

/** 结果预览：最多显示 256KB，超出时提示到原文件查看 */
function buildResultPreview(result: string): string {
  const MAX = 256 * 1024
  if (result.length <= MAX) return result
  return result.substring(0, MAX) + t('Enc.Label.ResultTooLong')
}

/**
 * 处理右键菜单操作，统一入口。
 * 所有文本操作结果统一输出到输出框；文件模式先备份再写回原文件，输出框只显示 256KB 预览。
 */
async function handleMenuAction(action: string): Promise<void> {
  const target: ContextMenuTarget = contextMenu.value.target
  let targetText: string = target === 'input' ? inputText.value : outputText.value
  const cursorLine = contextMenu.value.cursorLine
  const cursorCh = contextMenu.value.cursorCh
  const isFileOp = target === 'input' && isFileMode.value && filePath.value
  closeContextMenu()

  // 文件模式：操作前读取完整文件内容（输入框里只是预览片段）
  if (isFileOp) {
    try {
      const { bytes } = await readFileBytes(filePath.value)
      targetText = await AutoToDecode(bytes, inEncoding.value, '')
    } catch (err: any) {
      outputText.value = `❌ 读取文件失败: ${err.message}`
      return
    }
  }

  if (action === 'copy_to_input') {
    inputText.value = outputText.value
    return
  }
  if (action === 'save_to_file') {
    await handleSaveToFile(targetText, target)
    return
  }
  if (action === 'bruteforce_output_encoding') {
    await handleBruteforceOutputEncoding(targetText)
    return
  }
  if (action === 'field_deduplicate') {
    await handleFieldDeduplicate(targetText, target)
    return
  }

  const selectionActions = [
    'get_left_of_selection', 'get_left_of_selection_right',
    'get_right_of_selection', 'get_right_of_selection_left',
  ]
  const isSelectionAction = selectionActions.includes(action)

  try {
    const { result }: { result: string } = applyTextOperation(targetText, action, {
      keyword: contextMenu.value.selectedText,
      additional: additionalText.value,
      cursorLine: isFileOp ? -1 : cursorLine,
      cursorCh: isFileOp ? -1 : cursorCh,
      byLine: processByLine.value,
    })

    const tip = isSelectionAction
        ? t('Enc.Hint.NthChar')
        : ''

    if (isFileOp) {
      // 文件模式：先备份，再写回原文件，输出框只显示 256KB 预览
      const bytes: Uint8Array = await AutoToEncode(result, outEncoding.value, '')
      const { backupPath } = await writeFileWithBackup(filePath.value, bytes)
      const prefix = tip ? tip + '\n\n' : ''
      outputText.value = prefix + `✅ 已写回原文件（备份: ${backupPath}）\n\n` + buildResultPreview(result)
    } else {
      const prefix = tip ? tip + '\n\n' : ''
      outputText.value = prefix + result
    }
  } catch (err: any) {
    outputText.value = `❌ ${err.message}`
  }
}

/**
 * 处理"保存到文件"操作。
 * 文件模式直接覆盖原文件（带备份）；否则系统保存对话框选择位置。
 * 保存编码结果（输出框）时：字节类方法 + 文本显示 → 先解码还原字节再以二进制落盘。
 */
async function handleSaveToFile(content: string, source: ContextMenuTarget): Promise<void> {
  if (isFileMode.value && filePath.value) {
    await saveResultToFile(content)
    return
  }

  let savePath: string = ''
  try {
    const res: { canceled: boolean; filePath?: string } | undefined = await window.api?.selectSaveFile?.()
    if (!res) {
      outputText.value = '❌ 保存对话框 API 不可用'
      return
    }
    if (res.canceled || !res.filePath) {
      outputText.value = '已取消保存'
      return
    }
    savePath = res.filePath
  } catch (err: any) {
    outputText.value = `❌ 打开保存对话框失败: ${err.message}`
    return
  }

  try {
    // 压缩方法：直接保存压缩/解压结果字节（输出框里是 Base64/文本，字节已缓存）
    if (source === 'output' && COMPRESS_METHODS.includes(selectedMethod.value) && lastOutputBytes.value) {
      await writeFileDirect(savePath, lastOutputBytes.value)
      outputText.value = [
        `✅ 已保存 ${selectedMethod.value} 结果`,
        `路径: ${savePath}`,
        `大小: ${formatFileSize(lastOutputBytes.value.length)}（${lastOutputBytes.value.length} 字节）`,
      ].join('\n')
      return
    }

    // 字节类解码方法：保存输出结果时，直接用「输入框内容」重新走一遍解码流程，
    // 得到原始字节（[]byte）后写文件，避免用输出框里已被文本化而损坏的二进制。
    if (source === 'output' && BYTE_DECODE_METHODS.includes(selectedMethod.value)) {
      const rawBytes: Uint8Array = await decodeToBytes(inputText.value, selectedMethod.value, inEncoding.value)
      if (!rawBytes.length) throw new Error(t('Enc.Alert.DecodeEmpty'))
      await writeFileDirect(savePath, rawBytes)
      outputText.value = [
        t('Enc.Alert.SavedAsDecodedBinary'),
        t('Enc.Label.SavePath', { path: savePath }),
        t('Enc.Label.EncodedTextWithInEnc', { method: selectedMethod.value, enc: inEncoding.value }),
        t('Enc.Label.SizeWithBytes', { size: formatFileSize(rawBytes.length), bytes: rawBytes.length }),
      ].join('\n')
      return
    }

    const bytes: Uint8Array = await AutoToEncode(content, outEncoding.value, '')
    await writeFileDirect(savePath, bytes)
    outputText.value = [
      t('Enc.Alert.FileSaved'),
      `路径: ${savePath}`,
      `编码: ${outEncoding.value}`,
      `大小: ${formatFileSize(bytes.length)}`,
      `行数: ${content.split('\n').length} 行`,
    ].join('\n')
  } catch (err: any) {
    $alert.error(t('common.saveFailed'), err.message)
  }
}

/**
 * 暴力输出编码：按当前方法 + 输入编码解码，遍历所有输出编码并逐个打印结果。
 */
async function handleBruteforceOutputEncoding(text: string): Promise<void> {
  if (!text.trim()) {
    outputText.value = t('Enc.Msg.NeedTextForBrute')
    return
  }

  const method: string = selectedMethod.value
  const isByteMethod = BYTE_DECODE_METHODS.includes(method)
  const isTextMethod = TEXT_BRUTE_METHODS.includes(method)

  if (!isByteMethod && !isTextMethod) {
    outputText.value = '❌ 暴力输出编码仅支持字节类方法，以及 None / HTML / Unicode / U编码 / ANSI_usc2 / ANSI→Unicode / 正则等文本方法'
    return
  }

  processing.value = true
  try {
    // ── 文本级方法先还原为基准文本，再参与同样的 49 种输出编码枚举 ──
    let baseText: string = text

    if (isTextMethod) {
      if (method === 'regex') {
        if (!additionalText.value.trim()) {
          outputText.value = '❌ 正则方法需要先在“附加”框中输入正则表达式'
          return
        }
        try {
          const reg = new RegExp(additionalText.value, 'g')
          const matches = text.match(reg)
          baseText = matches ? matches.join('\n') : ''
        } catch (err: any) {
          outputText.value = `❌ 正则表达式错误: ${err.message}`
          return
        }
      } else {
        baseText = await decodeWhole(text, method, inEncoding.value, outEncoding.value)
      }
    }

    const encodings: string[] = encodingGroups.value.flatMap((g: any) => (g.types ?? []) as string[])
    if (!encodings.length) {
      outputText.value = '❌ 编码列表为空，请稍后重试'
      return
    }

    const rows: string[] = []
    let readableCount: number = 0
    for (const enc of encodings) {
      try {
        let decoded: string
        let encodedSize = 0

        if (isByteMethod) {
          decoded = await decodeWhole(text, method, inEncoding.value, enc)
        } else {
          // 文本级方法：先按当前输出编码编码成字节，再按同一编码还原文本。
          // 这样也能真正枚举 49 种输出编码，并展示不同编码的字节长度。
          const bytes: Uint8Array = await AutoToEncode(baseText, enc, '')
          encodedSize = bytes.length
          decoded = await AutoToDecode(bytes, enc, '')
        }

        const readable: boolean = !!decoded
            && !decoded.includes('\uFFFD')
            && /[\u4e00-\u9fffA-Za-z0-9]/.test(decoded)
        if (readable) readableCount++
        const preview: string = decoded.length > 300
            ? decoded.substring(0, 300) + t('Enc.Label.CharsCount', { n: decoded.length })
            : decoded
        const sizeText: string = isTextMethod ? t('Enc.Label.EncodedBytes', { n: encodedSize }) : ''
        rows.push(`【${enc}】${readable ? t('Enc.Label.ReadableMark') : ''}${sizeText}\n${preview || t('Enc.Label.EmptyParen')}`)
      } catch (e: any) {
        rows.push(`【${enc}】\n${t('Enc.Msg.DecodeFailed', { msg: e.message })}`)
      }
    }
    const header: string = [
      t('Enc.Label.BruteResult'),
      t('Enc.Label.MethodLine', { method }),
      t('Enc.Label.InEncodingLine', { enc: inEncoding.value }),
      t('Enc.Label.OutEncodingEnum', { n: encodings.length }),
      t('Enc.Label.ReadableResults', { n: readableCount }),
      '━━━━━━━━━━━━━━━━━━━━',
    ].join('\n')
    outputText.value = header + '\n\n' + rows.join('\n\n')
  } catch (err: any) {
    outputText.value = t('Enc.Msg.BruteFailed', { msg: err.message })
  } finally {
    processing.value = false
  }
}

/** 处理"字段去重"操作（分割符优先选中的字符，否则附加框内容） */
async function handleFieldDeduplicate(text: string, target: ContextMenuTarget): Promise<void> {
  // 分割符：优先用户选中的字符，其次附加输入框内容
  const delimiter: string = contextMenu.value.selectedText || additionalText.value
  if (!delimiter) {
    outputText.value = '❌ 请先选中分割字符，或在附加框输入列分隔符（如逗号、制表符等）'
    return
  }

  const { headers }: { headers: string[] } = parseTable(text, delimiter)
  showDialog(
      t('common.dedupeFields'),
      `分割符：${delimiter}\n当前表头：${headers.join(', ')}\n\n请输入要去重的字段名称（多个字段用英文逗号分隔）：`,
      t('Enc.Ph.ExampleFields'),
      async (fieldInput: string) => {
        if (!fieldInput) {
          outputText.value = '已取消字段去重'
          return
        }
        try {
          const fieldNames: string[] = fieldInput.split(',').map((s: string) => s.trim()).filter(Boolean)
          const { result, stats }: {
            result: string
            stats: { fields: string; total: number; after: number; removed: number }
          } = fieldDeduplicate(text, delimiter, fieldNames)

          // 注释（只显示在结果框，不写入文件）
          const summary: string = [
            t('Enc.Label.DedupeDone'),
            `/* 使用字段：${stats.fields} */`,
            `/* 原始行数：${stats.total} 行 */`,
            `/* 去重后：${stats.after} 行 */`,
            `/* 删除重复：${stats.removed} 行 */`,
          ].join('\n')

          if (isFileMode.value && filePath.value) {
            // 文件模式：写回原文件（不含注释），结果框显示注释 + 256KB 预览
            const bytes: Uint8Array = await AutoToEncode(result, outEncoding.value, '')
            const { backupPath } = await writeFileWithBackup(filePath.value, bytes)
            outputText.value = summary + '\n\n' + `✅ 已写回原文件（备份: ${backupPath}）\n\n` + buildResultPreview(result)
          } else {
            // 非文件模式：结果输出到结果框，注释在最前面
            outputText.value = summary + '\n\n' + result
          }
        } catch (err: any) {
          outputText.value = `❌ 字段去重失败: ${err.message}`
        }
      }
  )
}

/** 将处理结果写回对应文本框（文件模式下同步保存到原文件） */
async function applyResult(result: string, target: ContextMenuTarget): Promise<void> {
  if (target === 'input' && isFileMode.value && filePath.value) {
    try {
      const bytes: Uint8Array = await AutoToEncode(result, outEncoding.value, '')
      const { backupPath } = await writeFileWithBackup(filePath.value, bytes)
      outputText.value = [
        t('Enc.Alert.DoneSavedOriginal'),
        `备份: ${backupPath}`,
        `大小: ${formatFileSize(bytes.length)}`,
        `行数: ${result.split('\n').length} 行`,
        '',
        result.substring(0, 1000) + (result.length > 1000 ? t('Enc.Label.ContentTooLong') : ''),
      ].join('\n')
    } catch (err: any) {
      outputText.value = `❌ 写入文件失败: ${err.message}\n\n处理结果:\n${result.substring(0, 1000)}`
    }
  } else {
    if (target === 'input') inputText.value = result
    else outputText.value = result
  }
}

// ═══════════════════════════════════════════════════════════════
// 对话框（字段去重等）
// ═══════════════════════════════════════════════════════════════

function showDialog(
    title: string,
    message: string,
    placeholder: string,
    callback: ((value: string) => void | Promise<void>) | null
): void {
  dialog.value = { show: true, title, message, placeholder, value: '', callback }
  nextTick(() => dialogInputRef.value?.focus())
}

function closeDialog(): void {
  dialog.value = { show: false, title: '', message: '', placeholder: '', value: '', callback: null }
}

function confirmDialog(): void {
  dialog.value.callback?.(dialog.value.value)
  closeDialog()
}

// ═══════════════════════════════════════════════════════════════
// 监听器 / 生命周期
// ═══════════════════════════════════════════════════════════════

// 切换到非「颜色渲染」方法时清空色块预览，避免上次渲染结果残留
watch(selectedMethod, (m: string) => {
  if (m !== 'color_render') colorRenderResults.value = []
  // 选中哈希算法时默认切换为整体处理（哈希通常针对整体，按行可手动切回）
  if (isHashMethod(m)) {
    processByLine.value = false
  }
})

// 自动检测输入是否为 file:// URL（进入文件模式）
watch(inputText, (val: string) => {
  if (isFileUrl(val)) {
    enterFileMode(val)
  }
})

onMounted(async (): Promise<void> => {
  document.addEventListener('mousemove', onMouseMove)
  document.addEventListener('mouseup', stopResize)
  try {
    const groups: any[] = await getEncodingType(['Auto'])
    if (groups?.length) encodingGroups.value = groups
  } catch (err: any) {
    console.error('[EncodingDecoder] 加载编码列表失败:', err)
  }
})

onUnmounted((): void => {
  document.removeEventListener('mousemove', onMouseMove)
  document.removeEventListener('mouseup', stopResize)
})

// 类型（供 readFileBytes 返回使用）
interface FileReadResult {
  bytes: Uint8Array
  size: number
  ctime: string
  mtime: string
}
</script>

<style scoped>
/* ========================================
   tab 容器与按钮
======================================== */
.encoding-tabs-root {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
}

.encoding-tabs-bar {
  display: flex;
  gap: 8px;
  padding: 8px;
  flex-shrink: 0;
}

.encoding-tab {
  padding: 7px 18px;
  border: 1px solid #d1d5db;
  border-radius: 8px;
  background: #ffffff;
  color: #6b7280;
  cursor: pointer;
  font-size: 13px;
  transition: all .15s ease;
}

.encoding-tab:hover {
  background: #e5e7eb;
}

.encoding-tab--active {
  background: #3b82f6;
  color: #ffffff;
  border-color: #3b82f6;
}

/* ========================================
   全局容器
======================================== */
.encoding-decoder {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
}

/* ========================================
   输入/输出区域
======================================== */
.input-section,
.output-section {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  padding: 8px;
  margin: 0 8px 8px 8px;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
}

.section-header {
  display: flex;
  align-items: center;
  margin-bottom: 6px;
}

.section-label {
  font-size: 12px;
  color: #6b7280;
  margin-right: 6px;
}

.additional-input {
  flex: 1;
  height: 34px;
  padding: 0 12px;
  border: 1px solid #d1d5db;
  border-radius: 8px;
  background: #fff;
  transition:
      border-color .15s ease,
      box-shadow .15s ease;
}

.additional-input:hover {
  border-color: #9ca3af;
}

.additional-input:focus {
  outline: none;
  border-color: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59, 130, 246, .15);
}

/* ========================================
   颜色渲染预览
======================================== */
.color-render-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 8px;
  max-height: 120px;
  overflow-y: auto;
  flex-shrink: 0;
  padding-right: 4px;
}

.color-render-preview::-webkit-scrollbar {
  width: 8px;
}

.color-render-preview::-webkit-scrollbar-thumb {
  background: #d1d5db;
  border-radius: 6px;
}

.color-render-preview::-webkit-scrollbar-thumb:hover {
  background: #9ca3af;
}

.color-render-preview::-webkit-scrollbar-track {
  background: transparent;
}

.color-chip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  background: #f9fafb;
}

.color-chip-swatch {
  width: 34px;
  height: 34px;
  border-radius: 6px;
  border: 1px solid rgba(0, 0, 0, .12);
  flex-shrink: 0;
}

.color-chip-text {
  display: flex;
  flex-direction: column;
  line-height: 1.35;
  font-size: 12px;
}

.color-chip-hex {
  color: #374151;
  font-family: Consolas, Menlo, monospace;
  font-weight: 600;
}

.color-chip-rgb {
  color: #6b7280;
  font-family: Consolas, Menlo, monospace;
}

/* ========================================
   拖动条
======================================== */
.resizer {
  position: relative;
  height: 10px;
  margin: 0 12px;
  cursor: row-resize;
  display: flex;
  align-items: center;
  justify-content: center;
}

.resizer::before {
  content: "";
  width: 100%;
  height: 1px;
  background: #d1d5db;
}

.resizer-icon {
  position: absolute;
  width: 42px;
  height: 10px;
  border-radius: 999px;
  background: #ffffff;
  border: 1px solid #d1d5db;
  box-shadow: 0 1px 2px rgba(0, 0, 0, .08);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #9ca3af;
  font-size: 12px;
  transition: all .15s ease;
}

.resizer:hover .resizer-icon {
  border-color: #3b82f6;
  color: #3b82f6;
}

.resizer--dragging .resizer-icon {
  border-color: #3b82f6;
  box-shadow: 0 0 0 3px rgba(59, 130, 246, .15);
}

.resizer--dragging {
  background: #dbeafe;
}

/* ========================================
   自定义对话框（字段去重等）
======================================== */
.dialog-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.25);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 99999;
}

.dialog-box {
  width: 320px;
  background: #ffffff;
  border-radius: 10px;
  overflow: hidden;
}

.dialog-header {
  display: flex;
  justify-content: space-between;
  padding: 10px;
  border-bottom: 1px solid #e5e7eb;
}

.dialog-close {
  border: none;
  background: none;
  cursor: pointer;
  position: relative;
  width: 16px;
  height: 16px;
}

.dialog-close::before,
.dialog-close::after {
  content: "";
  position: absolute;
  width: 14px;
  height: 1.5px;
  background: #6b7280;
  top: 7px;
  left: 1px;
}

.dialog-close::before {
  transform: rotate(45deg);
}

.dialog-close::after {
  transform: rotate(-45deg);
}

.dialog-body {
  padding: 12px;
}

.dialog-message {
  margin: 0 0 8px 0;
  white-space: pre-wrap;
  font-size: 13px;
  color: #374151;
}

.dialog-input {
  width: 100%;
  height: 28px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  padding: 0 8px;
}

.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px;
}

.dialog-btn {
  height: 28px;
  padding: 0 12px;
  border-radius: 6px;
  border: 1px solid #d1d5db;
  background: #ffffff;
  cursor: pointer;
}

.dialog-btn--confirm {
  border-color: #3b82f6;
  color: #3b82f6;
}
</style>
