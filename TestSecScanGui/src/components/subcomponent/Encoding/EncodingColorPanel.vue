<!--
  EncodingColorPanel.vue
  颜色选择拖动面板（HSV 色板 + 色相条）

  功能：
    - 主色板：横轴 = 饱和度(S)，纵轴 = 明度(V)，色相(H) 固定
    - 色相条：横轴 = 色相(H)
    - 支持鼠标拖动选择颜色，实时预览 HEX / RGB
    - 点击「确定」返回 { r, g, b, hex, rgb }
-->
<template>
  <Teleport to="body">
    <div v-if="visible" class="color-panel-overlay" @mousedown.self="emit('close')">
      <div class="color-panel" @mousedown.stop>
        <div class="color-panel-header">
          <span>{{ $t('Enc.Label.ColorPicker') }}</span>
          <button class="color-panel-close" :title="$t('common.close')" @click="emit('close')">✕</button>
        </div>

        <div class="color-panel-body">
          <!-- 饱和度 / 明度色板 -->
          <div class="sv-board-wrap">
            <canvas
                ref="svCanvasRef"
                class="sv-board"
                @mousedown="onSvMouseDown"
            ></canvas>
            <div class="sv-thumb" :style="svThumbStyle"></div>
          </div>

          <!-- 色相条 -->
          <div class="hue-wrap">
            <canvas
                ref="hueCanvasRef"
                class="hue-bar"
                @mousedown="onHueMouseDown"
            ></canvas>
            <div class="hue-thumb" :style="hueThumbStyle"></div>
          </div>

          <!-- 当前颜色预览 -->
          <div class="color-preview">
            <div class="color-preview-swatch" :style="{ background: hex }"></div>
            <div class="color-preview-text">
              <div class="color-preview-hex">{{ hex }}</div>
              <div class="color-preview-rgb">{{ rgb }}</div>
            </div>
          </div>
        </div>

        <div class="color-panel-footer">
          <button class="color-panel-btn color-panel-btn-cancel" @click="emit('close')">{{ $t('common.cancel') }}</button>
          <button class="color-panel-btn color-panel-btn-confirm" @click="confirm">{{ $t('common.confirm') }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'


const { t } = useI18n()
const props = defineProps<{ visible: boolean }>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'pick', color: { r: number; g: number; b: number; hex: string; rgb: string }): void
}>()

// 当前 HSV 值（H: 0-360，S/V: 0-1）
const hue = ref<number>(0)
const sat = ref<number>(1)
const val = ref<number>(1)

const svCanvasRef = ref<HTMLCanvasElement | null>(null)
const hueCanvasRef = ref<HTMLCanvasElement | null>(null)

let draggingSv = false
let draggingHue = false

/**
 * HSV → RGB（标准算法）。
 * @param {number} h - 色相 0-360
 * @param {number} s - 饱和度 0-1
 * @param {number} v - 明度 0-1
 */
function hsvToRgb(h: number, s: number, v: number): { r: number; g: number; b: number } {
  const c: number = v * s
  const x: number = c * (1 - Math.abs(((h / 60) % 2) - 1))
  const m: number = v - c
  let r = 0, g = 0, b = 0
  if (h < 60) { r = c; g = x; b = 0 }
  else if (h < 120) { r = x; g = c; b = 0 }
  else if (h < 180) { r = 0; g = c; b = x }
  else if (h < 240) { r = 0; g = x; b = c }
  else if (h < 300) { r = x; g = 0; b = c }
  else { r = c; g = 0; b = x }
  return {
    r: Math.round((r + m) * 255),
    g: Math.round((g + m) * 255),
    b: Math.round((b + m) * 255),
  }
}

/** RGB 分量 → 大写 #RRGGBB */
function toHex(r: number, g: number, b: number): string {
  return '#' + [r, g, b].map((n: number) => n.toString(16).padStart(2, '0').toUpperCase()).join('')
}

const currentRgb = computed(() => hsvToRgb(hue.value, sat.value, val.value))
const hex = computed(() => toHex(currentRgb.value.r, currentRgb.value.g, currentRgb.value.b))
const rgb = computed(() => `RGB(${currentRgb.value.r},${currentRgb.value.g},${currentRgb.value.b})`)

// 主色板指示点：横轴=饱和度，纵轴=明度（上为亮，下为暗）
const svThumbStyle = computed(() => ({
  left: `${sat.value * 100}%`,
  top: `${(1 - val.value) * 100}%`,
}))

// 色相条指示点
const hueThumbStyle = computed(() => ({
  left: `${(hue.value / 360) * 100}%`,
}))

/** 绘制饱和度/明度色板（固定当前色相） */
function drawSvBoard(): void {
  const canvas = svCanvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  const w: number = canvas.width
  const h: number = canvas.height
  const img: ImageData = ctx.createImageData(w, h)
  const data: Uint8ClampedArray = img.data
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const s: number = x / (w - 1)
      const v: number = 1 - y / (h - 1)
      const c = hsvToRgb(hue.value, s, v)
      const idx: number = (y * w + x) * 4
      data[idx] = c.r
      data[idx + 1] = c.g
      data[idx + 2] = c.b
      data[idx + 3] = 255
    }
  }
  ctx.putImageData(img, 0, 0)
}

/** 绘制色相渐变条 */
function drawHueBar(): void {
  const canvas = hueCanvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  const w: number = canvas.width
  const h: number = canvas.height
  const grad: CanvasGradient = ctx.createLinearGradient(0, 0, w, 0)
  for (let i = 0; i <= 6; i++) {
    const hh: number = i * 60
    const c = hsvToRgb(hh, 1, 1)
    grad.addColorStop(i / 6, `rgb(${c.r},${c.g},${c.b})`)
  }
  ctx.fillStyle = grad
  ctx.fillRect(0, 0, w, h)
}

/** 根据鼠标在色板内的相对位置更新饱和度/明度 */
function pickSv(e: MouseEvent): void {
  const canvas = svCanvasRef.value
  if (!canvas) return
  const rect: DOMRect = canvas.getBoundingClientRect()
  const x: number = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width))
  const y: number = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height))
  sat.value = x
  val.value = 1 - y
}

/** 根据鼠标在色相条内的相对位置更新色相 */
function pickHue(e: MouseEvent): void {
  const canvas = hueCanvasRef.value
  if (!canvas) return
  const rect: DOMRect = canvas.getBoundingClientRect()
  const x: number = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width))
  hue.value = Math.round(x * 360)
}

function onSvMouseDown(e: MouseEvent): void {
  draggingSv = true
  pickSv(e)
}

function onHueMouseDown(e: MouseEvent): void {
  draggingHue = true
  pickHue(e)
}

function onWindowMouseMove(e: MouseEvent): void {
  if (draggingSv) pickSv(e)
  if (draggingHue) pickHue(e)
}

function onWindowMouseUp(): void {
  draggingSv = false
  draggingHue = false
}

/** 确定选择，返回当前颜色 */
function confirm(): void {
  emit('pick', {
    r: currentRgb.value.r,
    g: currentRgb.value.g,
    b: currentRgb.value.b,
    hex: hex.value,
    rgb: rgb.value,
  })
  emit('close')
}

/** 初始化 canvas 尺寸并绘制 */
function initCanvas(): void {
  const sv = svCanvasRef.value
  const hueBar = hueCanvasRef.value
  if (sv) { sv.width = 220; sv.height = 220 }
  if (hueBar) { hueBar.width = 220; hueBar.height = 16 }
  drawSvBoard()
  drawHueBar()
}

// 色相变化时重绘主色板（色板颜色随色相变化）
watch(hue, () => drawSvBoard())

// 面板打开时初始化并绘制
watch(() => props.visible, (v: boolean) => {
  if (v) nextTick(() => initCanvas())
})

onMounted(() => {
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
})

onBeforeUnmount(() => {
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
})
</script>

<style scoped>
.color-panel-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.28);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 99998;
}

.color-panel {
  width: 260px;
  background: #ffffff;
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.2);
  overflow: hidden;
}

.color-panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-bottom: 1px solid #e5e7eb;
  font-size: 14px;
  color: #111827;
  user-select: none;
}

.color-panel-close {
  border: none;
  background: none;
  cursor: pointer;
  width: 20px;
  height: 20px;
  position: relative;
}

.color-panel-close::before,
.color-panel-close::after {
  content: "";
  position: absolute;
  top: 9px;
  left: 3px;
  width: 14px;
  height: 1.5px;
  background: #6b7280;
}

.color-panel-close::before { transform: rotate(45deg); }
.color-panel-close::after { transform: rotate(-45deg); }

.color-panel-body {
  padding: 14px;
}

/* 主色板 */
.sv-board-wrap {
  position: relative;
  width: 220px;
  height: 220px;
  margin: 0 auto;
  border-radius: 8px;
  overflow: hidden;
  border: 1px solid #e5e7eb;
  cursor: crosshair;
  user-select: none;
}

.sv-board {
  display: block;
  width: 220px;
  height: 220px;
}

.sv-thumb {
  position: absolute;
  width: 14px;
  height: 14px;
  border: 2px solid #ffffff;
  border-radius: 50%;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.3), 0 1px 4px rgba(0, 0, 0, 0.4);
  transform: translate(-50%, -50%);
  pointer-events: none;
}

/* 色相条 */
.hue-wrap {
  position: relative;
  width: 220px;
  height: 16px;
  margin: 14px auto 0;
  border-radius: 999px;
  overflow: hidden;
  border: 1px solid #e5e7eb;
  cursor: pointer;
  user-select: none;
}

.hue-bar {
  display: block;
  width: 220px;
  height: 16px;
}

.hue-thumb {
  position: absolute;
  top: 50%;
  width: 14px;
  height: 14px;
  border: 2px solid #ffffff;
  border-radius: 50%;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.3);
  transform: translate(-50%, -50%);
  pointer-events: none;
}

/* 预览 */
.color-preview {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 14px;
  padding: 8px 10px;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  background: #f9fafb;
}

.color-preview-swatch {
  width: 36px;
  height: 36px;
  border-radius: 6px;
  border: 1px solid rgba(0, 0, 0, 0.12);
  flex-shrink: 0;
}

.color-preview-text {
  font-family: Consolas, Menlo, monospace;
  font-size: 13px;
  line-height: 1.5;
}

.color-preview-hex {
  color: #111827;
  font-weight: 600;
}

.color-preview-rgb {
  color: #6b7280;
}

.color-panel-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 10px 14px;
  border-top: 1px solid #e5e7eb;
}

.color-panel-btn {
  height: 30px;
  padding: 0 14px;
  border-radius: 6px;
  border: 1px solid #d1d5db;
  background: #ffffff;
  cursor: pointer;
  font-size: 13px;
}

.color-panel-btn:hover {
  background: #f3f4f6;
}

.color-panel-btn-confirm {
  border-color: #3b82f6;
  color: #3b82f6;
}

.color-panel-btn-confirm:hover {
  background: #eff6ff;
}
</style>
