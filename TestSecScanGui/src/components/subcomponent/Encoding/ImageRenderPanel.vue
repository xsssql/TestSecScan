<!--
  ImageRenderPanel.vue
  WebP / SVG 渲染与轻量标注编辑器

  功能：
    - 拖入 .webp / .svg 文件，用 canvas 渲染
    - 按住 Ctrl + 鼠标滚轮放大缩小
    - 旋转 / 翻转 / 重置
    - 添加文字、矩形、圆形、线条、箭头标注，选择颜色
    - 撤销 / 清空标注
    - 右键另存为 PNG 或 ICO（多尺寸）
-->
<template>
  <div
      class="image-render-panel"
      @dragover.prevent
      @drop.prevent="onDrop"
      @contextmenu.prevent="onContextMenu"
  >
    <!-- 工具栏 -->
    <div v-if="imageUrl" class="image-toolbar">
      <button
          v-for="t in tools"
          :key="t.type"
          class="img-btn"
          :class="{ 'img-btn--active': currentTool === t.type }"
          :title="t.title"
          @click="currentTool = t.type"
      >{{ t.label }}</button>
      <span class="img-tool-sep"></span>
      <label class="img-color">
        {{ $t('Enc.Label.Color') }}
        <input v-model="color" type="color" />
      </label>
      <label class="img-size">
        {{ $t('Enc.Label.LineWidth') }}
        <input v-model.number="strokeWidth" type="range" min="1" max="12" />
        <span>{{ strokeWidth }}</span>
      </label>
      <label class="img-size">
        {{ $t('Enc.Label.FontSize') }}
        <input v-model.number="fontSize" type="range" min="8" max="72" />
        <span>{{ fontSize }}</span>
      </label>
      <button class="img-btn" :title="$t('Enc.Action.UndoAnnotation')" @click="undo">{{ $t('Enc.Action.Undo') }}</button>
      <button class="img-btn" :title="$t('Enc.Action.ClearAnnotations')" @click="clearAnnotations">{{ $t('common.clear') }}</button>
      <span class="img-tool-sep"></span>
      <button class="img-btn" :title="$t('Enc.Action.RotateLeft90')" @click="rotateBy(-90)">{{ $t('Enc.Action.RotateLeft') }}</button>
      <button class="img-btn" :title="$t('Enc.Action.RotateRight90')" @click="rotateBy(90)">{{ $t('Enc.Action.RotateRight') }}</button>
      <button class="img-btn" :title="$t('Enc.Label.FlipH')" @click="flipBy('x')">{{ $t('Enc.Action.FlipH') }}</button>
      <button class="img-btn" :title="$t('Enc.Label.FlipV')" @click="flipBy('y')">{{ $t('Enc.Action.FlipV') }}</button>
      <button class="img-btn" :title="$t('CaResult.Taint.ResetView')" @click="resetView">{{ $t('common.reset') }}</button>
      <span class="img-tool-sep"></span>
      <button class="img-btn" :title="$t('common.zoomOut')" @click="zoomBy(-0.1)">−</button>
      <span class="img-zoom-text">{{ Math.round(scale * 100) }}%</span>
      <button class="img-btn" :title="$t('common.zoomIn')" @click="zoomBy(0.1)">+</button>
      <span class="img-tool-tip">按住 Ctrl + 滚轮缩放 · 右键另存为</span>
    </div>

    <!-- canvas 渲染区 -->
    <div class="image-stage" @wheel="onWheel">
      <canvas
          v-if="imageUrl"
          ref="canvasRef"
          class="image-canvas"
          :style="canvasStyle"
          @mousedown="onMouseDown"
          @mousemove="onMouseMove"
          @mouseup="onMouseUp"
          @mouseleave="onMouseUp"
      ></canvas>
      <div v-else class="image-empty">
        <div class="empty-icon">🖼️</div>
        <div class="empty-title">{{ $t('Enc.Ph.DropImage') }}</div>
        <div class="empty-tip">{{ $t('Enc.Hint.ImageFormats') }}</div>
        <div v-if="error" class="empty-error">{{ error }}</div>
      </div>
    </div>

    <!-- 右键菜单 -->
    <Teleport to="body">
      <div
          v-if="menu.show"
          class="image-context-menu"
          :style="{ left: menu.x + 'px', top: menu.y + 'px' }"
          v-ctx-fit
          @mousedown.stop
      >
        <div class="img-menu-item" @click="saveAsPng">{{ $t('Enc.Action.SaveAsPng') }}</div>
        <div class="img-menu-item" @click="saveAsIco">{{ $t('Enc.Action.SaveAsIco') }}</div>
      </div>
    </Teleport>

    <!-- 内联文字输入框（在图片上就地编辑） -->
    <Teleport to="body">
      <input
          v-if="textInputPos"
          ref="textInputEl"
          v-model="textInputValue"
          class="image-text-inline"
          :style="textInputStyle"
          :placeholder="$t('Enc.Ph.InputText')"
          autofocus
          @keydown.enter="confirmTextInput"
          @keydown.esc="cancelTextInput"
      />
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { eventBus } from '@/components/js/utils/eventBus'
import { writeFileDirect } from '@/components/js/fileOperations'


const { t } = useI18n()
type Tool = 'select' | 'rect' | 'circle' | 'line' | 'arrow' | 'text'

interface Annotation {
  type: 'text' | 'rect' | 'circle' | 'line' | 'arrow'
  x: number
  y: number
  x2?: number
  y2?: number
  text?: string
  color: string
  width: number
}

const tools = computed<Array<{ type: Tool; label: string; title: string }>>(() => ([
  { type: 'select', label: t('Enc.Label.Select'), title: t('Enc.Action.SelectNoDraw') },
  { type: 'rect', label: t('Enc.Label.Rect'), title: t('Enc.Action.DrawRect') },
  { type: 'circle', label: t('Enc.Label.Circle'), title: t('Enc.Action.DrawCircle') },
  { type: 'line', label: t('Enc.Label.Line'), title: t('Enc.Action.DrawLine') },
  { type: 'arrow', label: t('Enc.Label.Arrow'), title: t('Enc.Action.DrawArrow') },
  { type: 'text', label: t('Enc.Label.Text'), title: t('Enc.Hint.ClickToAddText') },
]))

const imageUrl = ref<string>('')
const originalFormat = ref<'webp' | 'svg' | ''>('')
const originalFileName = ref<string>('')
const originalFile = ref<File | null>(null)
const canvasRef = ref<HTMLCanvasElement | null>(null)
const imageEl = ref<HTMLImageElement | null>(null)
const error = ref<string>('')

const currentTool = ref<Tool>('select')
const color = ref<string>('#ef4444')
const strokeWidth = ref<number>(3)
const fontSize = ref<number>(16)
const annotations = ref<Annotation[]>([])
const rotation = ref<number>(0)
const flipX = ref<boolean>(false)
const flipY = ref<boolean>(false)
const scale = ref<number>(1)

const menu = ref<{ show: boolean; x: number; y: number }>({ show: false, x: 0, y: 0 })
const textInputValue = ref<string>('')
const textInputPos = ref<{ x: number; y: number } | null>(null)
const textInputEl = ref<HTMLInputElement | null>(null)
const selectedAnnotation = ref<Annotation | null>(null)
let drawing: Annotation | null = null
let drawingStart: { x: number; y: number } | null = null
let draggingAnnotation = false
let dragOffset = { x: 0, y: 0 }

const canvasStyle = computed(() => ({
  width: canvasW() + 'px',
  height: canvasH() + 'px',
  transform: `scale(${scale.value})`,
}))

function statusTip(text: string): void {
  eventBus.emit('updateTipMsg', { TipsInfo1: text, TipsInfo2: '', level: 0 })
}

function imgW(): number {
  return imageEl.value?.naturalWidth || 0
}

function imgH(): number {
  return imageEl.value?.naturalHeight || 0
}

function canvasW(): number {
  return rotation.value % 180 !== 0 ? imgH() : imgW()
}

function canvasH(): number {
  return rotation.value % 180 !== 0 ? imgW() : imgH()
}

/** 拖入文件 */
function onDrop(e: DragEvent): void {
  const file = e.dataTransfer?.files?.[0]
  if (!file) return
  const name = file.name.toLowerCase()
  if (!name.endsWith('.webp') && !name.endsWith('.svg')) {
    error.value = '仅支持 WebP / SVG 文件'
    return
  }
  error.value = ''
  originalFormat.value = name.endsWith('.svg') ? 'svg' : 'webp'
  originalFileName.value = file.name
  originalFile.value = file
  resetView()
  annotations.value = []
  const url = URL.createObjectURL(file)
  if (imageUrl.value) URL.revokeObjectURL(imageUrl.value)
  imageUrl.value = url

  const img = new Image()
  img.onload = () => {
    imageEl.value = img
    nextTick(render)
  }
  img.src = url
}

/** 画布样式 + 渲染 */
function render(): void {
  const canvas = canvasRef.value
  const img = imageEl.value
  if (!canvas || !img) return
  canvas.width = canvasW()
  canvas.height = canvasH()
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  ctx.clearRect(0, 0, canvas.width, canvas.height)
  ctx.save()
  ctx.translate(canvas.width / 2, canvas.height / 2)
  ctx.rotate((rotation.value * Math.PI) / 180)
  ctx.scale(flipX.value ? -1 : 1, flipY.value ? -1 : 1)
  ctx.drawImage(img, -imgW() / 2, -imgH() / 2, imgW(), imgH())
  for (const ann of annotations.value) drawAnnotation(ctx, ann)
  if (drawing) drawAnnotation(ctx, drawing)
  if (selectedAnnotation.value) drawSelectionBox(ctx, selectedAnnotation.value)
  ctx.restore()
}

/** 绘制选中标注的虚线高亮框 */
function drawSelectionBox(ctx: CanvasRenderingContext2D, ann: Annotation): void {
  const ox = -imgW() / 2
  const oy = -imgH() / 2
  ctx.save()
  ctx.strokeStyle = '#3b82f6'
  ctx.lineWidth = 1.5
  ctx.setLineDash([4, 3])

  if (ann.type === 'text') {
    const w = measureTextWidth(ann.text || '', ann.width)
    const offsetY = (30 - ann.width) / 2
    ctx.strokeRect(ann.x + ox - 4, ann.y + oy + offsetY - 4, w + 8, ann.width + 8)
  } else {
    const x1 = ann.x + ox
    const y1 = ann.y + oy
    const x2 = (ann.x2 ?? ann.x) + ox
    const y2 = (ann.y2 ?? ann.y) + oy
    if (ann.type === 'rect') {
      ctx.strokeRect(Math.min(x1, x2) - 4, Math.min(y1, y2) - 4, Math.abs(x2 - x1) + 8, Math.abs(y2 - y1) + 8)
    } else if (ann.type === 'circle') {
      const r = Math.hypot(x2 - x1, y2 - y1)
      ctx.beginPath()
      ctx.arc(x1, y1, r + 4, 0, Math.PI * 2)
      ctx.stroke()
    } else {
      ctx.strokeRect(x1 - 4, y1 - 4, 8, 8)
      ctx.strokeRect(x2 - 4, y2 - 4, 8, 8)
    }
  }
  ctx.restore()
}

function drawAnnotation(ctx: CanvasRenderingContext2D, ann: Annotation): void {
  // 标注坐标是图片原始坐标，而渲染时图片是用 (-w/2, -h/2) 作为绘制起点，
  // 因此标注也必须统一减去半个图片尺寸，否则会整体向右下偏移 (w/2, h/2)。
  const ox = -imgW() / 2
  const oy = -imgH() / 2
  ctx.strokeStyle = ann.color
  ctx.fillStyle = ann.color
  ctx.lineWidth = ann.width

  if (ann.type === 'text') {
    ctx.font = `${ann.width}px sans-serif`
    ctx.textBaseline = 'top'
    // 输入框高度 30px，文字在输入框内垂直居中；画布上补偿同样的居中偏移，
    // 让确认后的文字和输入时看到的位置一致。
    const offsetY = (30 - ann.width) / 2
    ctx.fillText(ann.text || '', ann.x + ox, ann.y + oy + offsetY)
    return
  }

  const x1 = ann.x + ox
  const y1 = ann.y + oy
  const x2 = (ann.x2 ?? ann.x) + ox
  const y2 = (ann.y2 ?? ann.y) + oy

  if (ann.type === 'rect') {
    ctx.strokeRect(Math.min(x1, x2), Math.min(y1, y2), Math.abs(x2 - x1), Math.abs(y2 - y1))
  } else if (ann.type === 'circle') {
    const r = Math.hypot(x2 - x1, y2 - y1)
    ctx.beginPath()
    ctx.arc(x1, y1, r, 0, Math.PI * 2)
    ctx.stroke()
  } else if (ann.type === 'line') {
    ctx.beginPath()
    ctx.moveTo(x1, y1)
    ctx.lineTo(x2, y2)
    ctx.stroke()
  } else if (ann.type === 'arrow') {
    const angle = Math.atan2(y2 - y1, x2 - x1)
    const head = 10
    ctx.beginPath()
    ctx.moveTo(x1, y1)
    ctx.lineTo(x2, y2)
    ctx.stroke()
    ctx.beginPath()
    ctx.moveTo(x2, y2)
    ctx.lineTo(x2 - head * Math.cos(angle - Math.PI / 6), y2 - head * Math.sin(angle - Math.PI / 6))
    ctx.moveTo(x2, y2)
    ctx.lineTo(x2 - head * Math.cos(angle + Math.PI / 6), y2 - head * Math.sin(angle + Math.PI / 6))
    ctx.stroke()
  }
}

/** 画布 CSS 坐标 → 图片原始坐标（含缩放、旋转、翻转的逆变换） */
function screenToImage(clientX: number, clientY: number): { x: number; y: number } {
  const canvas = canvasRef.value
  if (!canvas) return { x: 0, y: 0 }
  const rect = canvas.getBoundingClientRect()
  // 用「实际渲染尺寸 / 内部像素尺寸」得到真实缩放比例，
  // 这样不依赖 CSS transform 的 origin，也不受 flex 压缩影响，任何缩放都能正确映射。
  const sx = rect.width / canvas.width
  const sy = rect.height / canvas.height
  const cx = (clientX - rect.left) / sx
  const cy = (clientY - rect.top) / sy

  const dx = cx - canvas.width / 2
  const dy = cy - canvas.height / 2
  const rad = (-rotation.value * Math.PI) / 180
  const rx = dx * Math.cos(rad) - dy * Math.sin(rad)
  const ry = dx * Math.sin(rad) + dy * Math.cos(rad)
  const fx = flipX.value ? -rx : rx
  const fy = flipY.value ? -ry : ry
  return { x: fx + imgW() / 2, y: fy + imgH() / 2 }
}

/** 图片原始坐标 → 画布在 viewport 上的显示坐标（内联文字输入框定位用） */
function imageToScreen(ix: number, iy: number): { x: number; y: number } {
  const canvas = canvasRef.value
  if (!canvas) return { x: 0, y: 0 }
  const rect = canvas.getBoundingClientRect()
  const sx = rect.width / canvas.width
  const sy = rect.height / canvas.height

  const dx = ix - imgW() / 2
  const dy = iy - imgH() / 2
  const fx = flipX.value ? -dx : dx
  const fy = flipY.value ? -dy : dy
  const rad = (rotation.value * Math.PI) / 180
  const rx = fx * Math.cos(rad) - fy * Math.sin(rad)
  const ry = fx * Math.sin(rad) + fy * Math.cos(rad)
  const cx = canvas.width / 2 + rx
  const cy = canvas.height / 2 + ry
  return { x: rect.left + cx * sx, y: rect.top + cy * sy }
}

const textInputStyle = computed(() => {
  if (!textInputPos.value) return { display: 'none' }
  const s = imageToScreen(textInputPos.value.x, textInputPos.value.y)
  return { left: s.x + 'px', top: s.y + 'px', display: 'block', color: color.value }
})

function onMouseDown(e: MouseEvent): void {
  const p = screenToImage(e.clientX, e.clientY)

  if (currentTool.value === 'text') {
    // 已有输入框在显示时，本次点击视为「确认当前文字」，不再新开输入框
    if (textInputPos.value) {
      confirmTextInput()
      return
    }
    // 文字工具：在图片上就地显示输入框，不再弹模态框
    textInputPos.value = p
    textInputValue.value = ''
    selectedAnnotation.value = null
    // 阻止事件冒泡到 window 的全局 mousedown，避免刚打开的输入框被立即关闭
    e.stopPropagation()
    nextTick(() => textInputEl.value?.focus())
    return
  }

  if (currentTool.value === 'select') {
    // 选择工具：命中标注后开始拖动，否则取消选中
    const hit = hitTest(p.x, p.y)
    selectedAnnotation.value = hit
    if (hit) {
      draggingAnnotation = true
      dragOffset = { x: p.x - hit.x, y: p.y - hit.y }
    }
    render()
    return
  }

  drawingStart = p
  drawing = { type: currentTool.value as Annotation['type'], x: p.x, y: p.y, color: color.value, width: strokeWidth.value }
}

function onMouseMove(e: MouseEvent): void {
  const p = screenToImage(e.clientX, e.clientY)
  if (drawing && drawingStart) {
    drawing.x2 = p.x
    drawing.y2 = p.y
    render()
    return
  }
  if (draggingAnnotation && selectedAnnotation.value) {
    const ann = selectedAnnotation.value
    const newX = p.x - dragOffset.x
    const newY = p.y - dragOffset.y
    const dx = newX - ann.x
    const dy = newY - ann.y
    ann.x = newX
    ann.y = newY
    if (ann.x2 !== undefined) ann.x2 += dx
    if (ann.y2 !== undefined) ann.y2 += dy
    render()
  }
}

function onMouseUp(): void {
  if (drawing) {
    if (drawing.x2 !== undefined && drawing.y2 !== undefined) {
      annotations.value.push(drawing)
    }
    drawing = null
    drawingStart = null
    render()
    return
  }
  draggingAnnotation = false
}

/** 点到线段的距离（用于线条/箭头命中检测） */
function distanceToSegment(px: number, py: number, x1: number, y1: number, x2: number, y2: number): number {
  const dx = x2 - x1
  const dy = y2 - y1
  const lenSq = dx * dx + dy * dy
  if (lenSq === 0) return Math.hypot(px - x1, py - y1)
  const t = Math.max(0, Math.min(1, ((px - x1) * dx + (py - y1) * dy) / lenSq))
  return Math.hypot(px - (x1 + t * dx), py - (y1 + t * dy))
}

/** 用 canvas 精确测量文字渲染宽度 */
function measureTextWidth(text: string, fontSize: number): number {
  const ctx = canvasRef.value?.getContext('2d')
  if (!ctx) return text.length * fontSize
  ctx.font = `${fontSize}px sans-serif`
  return ctx.measureText(text).width
}

/** 命中检测：点击位置是否落在某个标注上（供选择工具拖动） */
function hitTest(x: number, y: number): Annotation | null {
  const list = annotations.value
  for (let i = list.length - 1; i >= 0; i--) {
    const ann = list[i]
    if (ann.type === 'text') {
      const offsetY = (30 - ann.width) / 2
      const w = measureTextWidth(ann.text || '', ann.width)
      if (x >= ann.x - 6 && x <= ann.x + w + 6 && y >= ann.y + offsetY - 6 && y <= ann.y + offsetY + ann.width + 6) return ann
    } else if (ann.type === 'rect') {
      const x1 = Math.min(ann.x, ann.x2 ?? ann.x)
      const y1 = Math.min(ann.y, ann.y2 ?? ann.y)
      const x2 = Math.max(ann.x, ann.x2 ?? ann.x)
      const y2 = Math.max(ann.y, ann.y2 ?? ann.y)
      if (x >= x1 - 6 && x <= x2 + 6 && y >= y1 - 6 && y <= y2 + 6) return ann
    } else if (ann.type === 'circle') {
      const r = Math.hypot((ann.x2 ?? ann.x) - ann.x, (ann.y2 ?? ann.y) - ann.y)
      if (Math.abs(Math.hypot(x - ann.x, y - ann.y) - r) < 8) return ann
    } else {
      const ex = ann.x2 ?? ann.x
      const ey = ann.y2 ?? ann.y
      if (distanceToSegment(x, y, ann.x, ann.y, ex, ey) < 8) return ann
    }
  }
  return null
}

/** 确认内联文字输入 */
function confirmTextInput(): void {
  const v = textInputValue.value.trim()
  if (v && textInputPos.value) {
    annotations.value.push({ type: 'text', x: textInputPos.value.x, y: textInputPos.value.y, text: v, color: color.value, width: fontSize.value })
    render()
  }
  textInputPos.value = null
  textInputValue.value = ''
}

function cancelTextInput(): void {
  textInputPos.value = null
  textInputValue.value = ''
}

/** 全局 mousedown：关闭右键菜单 / 确认内联文字输入 */
function onGlobalMouseDown(e: MouseEvent): void {
  const target = e.target as HTMLElement | null
  if (menu.value.show && !(target && target.closest('.image-context-menu'))) {
    menu.value.show = false
  }
  if (textInputPos.value && !(target && target.closest('.image-text-inline'))) {
    confirmTextInput()
  }
}

/** 全局键盘：Delete 删除选中的标注 */
function onGlobalKeydown(e: KeyboardEvent): void {
  const target = e.target as HTMLElement | null
  if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) return

  // Ctrl+S / Cmd+S：保存为 PNG
  if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')) {
    e.preventDefault()
    if (imageUrl.value) saveCurrent()
    return
  }

  if (e.key === 'Delete' || e.key === 'Backspace') {
    if (selectedAnnotation.value) {
      const idx = annotations.value.indexOf(selectedAnnotation.value)
      if (idx >= 0) annotations.value.splice(idx, 1)
      selectedAnnotation.value = null
      render()
    }
  }
}

function undo(): void {
  annotations.value.pop()
  render()
}

function clearAnnotations(): void {
  annotations.value = []
  render()
}

function onWheel(e: WheelEvent): void {
  if (!e.ctrlKey) return
  e.preventDefault()
  zoomBy(e.deltaY < 0 ? 0.1 : -0.1)
}

function zoomBy(delta: number): void {
  scale.value = Math.max(0.1, Math.min(10, scale.value + delta))
}

function rotateBy(deg: number): void {
  rotation.value = (rotation.value + deg + 360) % 360
  nextTick(render)
}

function flipBy(axis: 'x' | 'y'): void {
  if (axis === 'x') flipX.value = !flipX.value
  else flipY.value = !flipY.value
  nextTick(render)
}

function resetView(): void {
  rotation.value = 0
  flipX.value = false
  flipY.value = false
  scale.value = 1
  nextTick(render)
}

// 选中标注时，调整线宽/字号立即应用到该标注
watch(strokeWidth, (v: number) => {
  if (selectedAnnotation.value && selectedAnnotation.value.type !== 'text') {
    selectedAnnotation.value.width = v
    render()
  }
})

watch(fontSize, (v: number) => {
  if (selectedAnnotation.value && selectedAnnotation.value.type === 'text') {
    selectedAnnotation.value.width = v
    render()
  }
})

// 文字输入框出现后自动聚焦
watch(textInputPos, (pos) => {
  if (pos) setTimeout(() => textInputEl.value?.focus(), 0)
})

function onContextMenu(e: MouseEvent): void {
  if (!imageUrl.value) return
  menu.value = { show: true, x: e.clientX, y: e.clientY }
}

/** 当前画布内容导出为指定格式的 blob */
function canvasToBlob(type: string, quality?: number): Promise<Blob> {
  return new Promise((resolve, reject) => {
    const canvas = canvasRef.value
    if (!canvas) return reject(new Error(t('Enc.Alert.NothingToExport')))
    canvas.toBlob((blob) => {
      if (blob) resolve(blob)
      else reject(new Error(t('AiAgent.Page.ExportFailed')))
    }, type, quality)
  })
}

async function saveAsPng(): Promise<void> {
  menu.value.show = false
  try {
    const blob = await canvasToBlob('image/png')
    const res = await window.api?.selectSaveFile?.('image.png')
    if (!res || res.canceled || !res.filePath) return
    await writeFileDirect(res.filePath, new Uint8Array(await blob.arrayBuffer()))
    statusTip(t('common.savedColon') + res.filePath)
  } catch (err: any) {
    statusTip(t('common.saveFailedColon') + (err.message ?? t('common.unknownError')))
  }
}

function readFileText(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(new Error(t('VulnWasm.Alert.ReadFileFailed')))
    reader.readAsText(file)
  })
}

/** 按原格式保存（Ctrl+S）：SVG→SVG，WebP→WebP */
async function saveCurrent(): Promise<void> {
  if (!imageUrl.value) return
  try {
    // SVG 且没有标注、旋转、翻转：直接保存原始 SVG（无损）
    if (originalFormat.value === 'svg' && annotations.value.length === 0 && rotation.value === 0 && !flipX.value && !flipY.value) {
      const content = originalFile.value ? await readFileText(originalFile.value) : ''
      if (!content) throw new Error(t('Enc.Alert.CannotReadSvg'))
      const res = await window.api?.selectSaveFile?.(originalFileName.value || 'image.svg')
      if (!res || res.canceled || !res.filePath) return
      await writeFileDirect(res.filePath, new TextEncoder().encode(content))
      statusTip(t('common.savedColon') + res.filePath)
      return
    }

    // WebP：canvas 按原格式导出
    if (originalFormat.value === 'webp') {
      const blob = await canvasToBlob('image/webp', 0.92)
      const res = await window.api?.selectSaveFile?.(originalFileName.value || 'image.webp')
      if (!res || res.canceled || !res.filePath) return
      await writeFileDirect(res.filePath, new Uint8Array(await blob.arrayBuffer()))
      statusTip(t('common.savedColon') + res.filePath)
      return
    }

    // SVG 有标注或变换：无法无损导出 SVG，降级为 PNG
    statusTip(t('Enc.Alert.SvgSavedAsPng'))
    await saveAsPng()
  } catch (err: any) {
    statusTip(t('common.saveFailedColon') + (err.message ?? t('common.unknownError')))
  }
}

/** 把画布缩放为指定尺寸，返回 PNG 字节 */
async function scaleToPng(size: number): Promise<Uint8Array> {
  const src = canvasRef.value
  if (!src) throw new Error(t('Enc.Alert.NothingToExport'))
  const c = document.createElement('canvas')
  c.width = size
  c.height = size
  const ctx = c.getContext('2d')!
  ctx.drawImage(src, 0, 0, size, size)
  const blob = await new Promise<Blob>((resolve, reject) => {
    c.toBlob((b) => (b ? resolve(b) : reject(new Error(t('AiAgent.Page.ExportFailed')))), 'image/png')
  })
  return new Uint8Array(await blob.arrayBuffer())
}

/** 把多个尺寸的 PNG 组装成 ICO 文件 */
function buildIco(images: Array<{ size: number; data: Uint8Array }>): Uint8Array {
  const count = images.length
  const header = new Uint8Array(6)
  const hv = new DataView(header.buffer)
  hv.setUint16(0, 0, true)
  hv.setUint16(2, 1, true)
  hv.setUint16(4, count, true)

  const entries = new Uint8Array(count * 16)
  let offset = 6 + entries.length
  const chunks: Uint8Array[] = []
  images.forEach((img, i) => {
    const ev = new DataView(entries.buffer)
    const base = i * 16
    ev.setUint8(base, img.size === 256 ? 0 : img.size)
    ev.setUint8(base + 1, img.size === 256 ? 0 : img.size)
    ev.setUint8(base + 2, 0)
    ev.setUint8(base + 3, 0)
    ev.setUint16(base + 4, 1, true)
    ev.setUint16(base + 6, 32, true)
    ev.setUint32(base + 8, img.data.length, true)
    ev.setUint32(base + 12, offset, true)
    offset += img.data.length
    chunks.push(img.data)
  })

  const total = new Uint8Array(offset)
  total.set(header, 0)
  total.set(entries, 6)
  let pos = 6 + entries.length
  for (const chunk of chunks) {
    total.set(chunk, pos)
    pos += chunk.length
  }
  return total
}

async function saveAsIco(): Promise<void> {
  menu.value.show = false
  try {
    const sizes = [16, 32, 48, 64, 128, 256]
    const images: Array<{ size: number; data: Uint8Array }> = []
    for (const s of sizes) images.push({ size: s, data: await scaleToPng(s) })
    const ico = buildIco(images)
    const res = await window.api?.selectSaveFile?.('favicon.ico')
    if (!res || res.canceled || !res.filePath) return
    await writeFileDirect(res.filePath, ico)
    statusTip(t('common.savedColon') + res.filePath)
  } catch (err: any) {
    statusTip(t('common.saveFailedColon') + (err.message ?? t('common.unknownError')))
  }
}

onMounted(() => {
  window.addEventListener('mousedown', onGlobalMouseDown)
  window.addEventListener('keydown', onGlobalKeydown)
})

onBeforeUnmount(() => {
  if (imageUrl.value) URL.revokeObjectURL(imageUrl.value)
  window.removeEventListener('mousedown', onGlobalMouseDown)
  window.removeEventListener('keydown', onGlobalKeydown)
})
</script>

<style scoped>
.image-render-panel {
  flex: 1;
  min-height: 0;
  margin: 8px;
  display: flex;
  flex-direction: column;
  background: #f8fafc;
  border: 2px dashed #d1d5db;
  border-radius: 8px;
  overflow: hidden;
}

.image-toolbar {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 10px;
  border-bottom: 1px solid #e5e7eb;
  background: #ffffff;
  flex-wrap: wrap;
  flex-shrink: 0;
}

.img-btn {
  height: 28px;
  padding: 0 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background: #ffffff;
  color: #374151;
  cursor: pointer;
  font-size: 12px;
}

.img-btn:hover { background: #f3f4f6; }
.img-btn--active { border-color: #3b82f6; color: #3b82f6; background: #eff6ff; }

.img-tool-sep {
  width: 1px;
  height: 18px;
  background: #e5e7eb;
  margin: 0 4px;
}

.img-color {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #6b7280;
}

.img-color input {
  width: 26px;
  height: 24px;
  border: 1px solid #d1d5db;
  border-radius: 4px;
  padding: 0;
  cursor: pointer;
}

.img-size {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #6b7280;
}

.img-size input {
  width: 60px;
  cursor: pointer;
}

.img-size span {
  min-width: 18px;
  text-align: center;
  color: #374151;
}

.img-zoom-text {
  min-width: 48px;
  text-align: center;
  font-size: 12px;
  color: #6b7280;
}

.img-tool-tip {
  margin-left: auto;
  font-size: 11px;
  color: #9ca3af;
}

.image-stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: auto;
  padding: 12px;
}

.image-canvas {
  transform-origin: center center;
  transition: transform .12s ease;
  cursor: crosshair;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.15);
  background: #ffffff;
  flex-shrink: 0;
}

.image-empty {
  text-align: center;
  color: #9ca3af;
}

.empty-icon { font-size: 42px; margin-bottom: 12px; }
.empty-title { font-size: 15px; color: #6b7280; }
.empty-tip { margin-top: 8px; font-size: 12px; }
.empty-error { margin-top: 12px; color: #ef4444; font-size: 13px; }

.image-context-menu {
  position: fixed;
  z-index: 99999;
  min-width: 170px;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.12);
  padding: 4px;
}

.img-menu-item {
  padding: 7px 12px;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  color: #374151;
}

.img-menu-item:hover { background: #f3f4f6; }

/* 内联文字输入框 */
.image-text-inline {
  position: fixed;
  z-index: 100000;
  min-width: 80px;
  height: 30px;
  padding: 0 4px;
  border: 1px dashed #3b82f6;
  border-radius: 2px;
  outline: none;
  font-size: 16px;
  background: transparent;
  box-sizing: border-box;
}
</style>
