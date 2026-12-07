<!--
  EncodingToolbar.vue
  编码/解码工具的控制面板（方法选择 / 输入输出编码 / 显示格式 / 操作按钮）
  纯展示 + 事件转发，所有业务逻辑由父组件 encodingDecoding.vue 处理
-->
<template>
  <div class="control-panel">

    <!-- 编码/解码方法选择 -->
    <div class="control-group">
      <label class="ctrl-label">{{ $t('Enc.Label.Method') }}</label>
      <select :value="selectedMethod" class="select-input" @change="onMethodChange">
        <option value="all" :disabled="isFileMode">All {{ isFileMode ? $t('Enc.Label.FileModeUnsupported') : '' }}</option>
        <option value="none">{{ $t('Enc.Method.None') }}</option>
        <option value="base64">Base64</option>
        <option value="url">URL</option>
        <option value="url_alphanum">{{ $t('Enc.Method.UrlKeepAlnum') }}</option>
        <option value="html">HTML</option>
        <option value="unicode">Unicode</option>
        <option value="ansi_usc2">ANSI_usc2(%u0031)</option>
        <option value="binary">{{ $t('Enc.Method.Binary') }}</option>
        <option value="decimal">{{ $t('Enc.Method.Decimal') }}</option>
        <option value="hex_0x_continuous">{{ $t('Enc.Method.Hex0xJoined') }}</option>
        <option value="hex_continuous">{{ $t('Enc.Method.HexJoined') }}</option>
        <option value="hex_0x_space">{{ $t('Enc.Method.Hex0xSpaced') }}</option>
        <option value="hex_space">{{ $t('Enc.Method.HexSpaced') }}</option>
        <option value="u_encode_16">{{ $t('Enc.Method.U16') }}</option>
        <option value="u_encode_10">{{ $t('Enc.Method.U10') }}</option>
        <option value="ansi_to_unicode">Ansi→Unicode(&amp;#28003)</option>
        <option value="to_uppercase">{{ $t('Enc.Method.ToUpper') }}</option>
        <option value="to_lowercase">{{ $t('Enc.Method.ToLower') }}</option>
        <option value="to_bytes">{{ $t('Enc.Method.ToByteArray') }}</option>
        <option value="to_timestamp_10">{{ $t('Enc.Method.ToTimestamp10') }}</option>
        <option value="to_timestamp_13">{{ $t('Enc.Method.ToTimestamp13') }}</option>
        <option disabled>{{ $t('Enc.Group.Compress') }}</option>
        <option value="zlib">{{ $t('Enc.Method.Zlib') }}</option>
        <option value="gzip">{{ $t('Enc.Method.Gzip') }}</option>
        <option value="deflate">{{ $t('Enc.Method.Deflate') }}</option>
        <option value="brotli">{{ $t('Enc.Method.Brotli') }}</option>
        <option disabled>{{ $t('Enc.Group.Color') }}</option>
        <option value="rgb_to_hex">{{ $t('Enc.Method.RgbToHex') }}</option>
        <option value="hex_to_rgb">{{ $t('Enc.Method.HexToRgb') }}</option>
        <option value="color_render">{{ $t('Enc.Method.ColorRender') }}</option>
        <option disabled>{{ $t('Enc.Group.Bitwise') }}</option>
        <option value="xor">{{ $t('Enc.Method.Xor') }}</option>
        <option value="or">{{ $t('Enc.Method.Or') }}</option>
        <option value="not">{{ $t('Enc.Method.Not') }}</option>
        <option disabled>{{ $t('Enc.Group.Certificate') }}</option>
        <option value="pem_to_der">{{ $t('Enc.Method.PemToDer') }}</option>
        <option value="der_to_pem">{{ $t('Enc.Method.DerToPem') }}</option>
        <option value="pkcs7_to_x509">{{ $t('Enc.Method.Pkcs7ToX509') }}</option>
        <option disabled>{{ $t('Enc.Group.Barcode') }}</option>
        <option value="qr">{{ $t('Enc.Method.QrCode') }}</option>
        <option value="barcode">{{ $t('Enc.Method.Barcode') }}</option>
        <option disabled>{{ $t('Enc.Group.Hash') }}</option>
        <option value="md5_32">{{ $t('Enc.Method.Md5_32') }}</option>
        <option value="md5_16">{{ $t('Enc.Method.Md5_16') }}</option>
        <option value="sha1">SHA-1</option>
        <option value="sha256">SHA-256</option>
        <option value="sha384">SHA-384</option>
        <option value="sha512">SHA-512</option>
        <option value="sha3_256">SHA3-256</option>
        <option value="sha3_512">SHA3-512</option>
        <option value="crc32">CRC32</option>
        <option disabled>{{ $t('Enc.Group.Format') }}</option>
        <option value="regex">{{ $t('common.regex') }}</option>
        <option value="json_format">{{ $t('Enc.Method.JsonFormat') }}</option>
        <option value="js_format">{{ $t('Enc.Method.JsFormat') }}</option>
      </select>
    </div>

    <!-- 输入编码 -->
    <div class="control-group">
      <label class="ctrl-label" :title="$t('Enc.Hint.InEncoding')">{{ $t('Enc.Field.InEncoding') }}</label>
      <EncodingMenu :model-value="inEncoding" :options="encodingGroups" @update:model-value="emit('update:inEncoding', $event)" />
    </div>

    <!-- 输出编码 -->
    <div class="control-group">
      <label class="ctrl-label" :title="$t('Enc.Hint.OutEncoding')">{{ $t('Enc.Field.OutEncoding') }}</label>
      <EncodingMenu :model-value="outEncoding" :options="encodingGroups" @update:model-value="emit('update:outEncoding', $event)" />
    </div>

    <!-- 显示格式 -->
    <div class="control-group">
      <label class="ctrl-label" :title="$t('Enc.Hint.ShowResultFormat')">{{ $t('Enc.Field.ShowResultColon') }}</label>
      <select :value="displayFormat" class="select-input" @change="emit('update:displayFormat', ($event.target as HTMLSelectElement).value)">
        <option value="text">{{ $t('common.contentText') }}</option>
        <option value="hex">{{ $t('Enc.Method.Hex') }}</option>
        <option value="binary">{{ $t('Enc.Method.Binary') }}</option>
        <option value="bytes">{{ $t('Enc.Method.ByteArray') }}</option>
      </select>
    </div>

    <!-- 文件模式信息条 -->
    <div v-if="isFileMode" class="file-info-bar">
      <svg class="file-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <template v-if="fileIconType(fileName) === 'image'">
          <rect x="3" y="3" width="18" height="18" rx="2"/>
          <circle cx="8.5" cy="8.5" r="1.5"/>
          <path d="M21 15l-5-5L5 21"/>
        </template>
        <template v-else-if="fileIconType(fileName) === 'code'">
          <path d="M16 18l6-6-6-6M8 6l-6 6 6 6"/>
        </template>
        <template v-else-if="fileIconType(fileName) === 'archive'">
          <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z"/>
          <path d="M14 2v6h6M12 12v6M9 15h6"/>
        </template>
        <template v-else>
          <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z"/>
          <path d="M14 2v6h6"/>
          <path v-if="fileIconType(fileName) !== 'pdf'" d="M8 13h8M8 17h5"/>
        </template>
      </svg>
      <span class="file-name" :title="filePath">{{ fileName }}</span>
      <span class="file-size">{{ fileSizeText }}</span>
      <button @click="emit('clear-file-mode')" class="file-close-btn" :title="$t('Enc.Action.ExitFileMode')">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M18 6L6 18M6 6l12 12"/>
        </svg>
      </button>
    </div>

    <!-- 操作按钮 -->
    <div class="action-buttons">
      <button class="btn btn-open-file" :disabled="processing" @click="emit('open-file')" :title="$t('Enc.Action.SelectFile')">
        <svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M22 19a2 2 0 01-2 2H4a2 2 0 01-2-2V5a2 2 0 012-2h5l2 3h9a2 2 0 012 2z"/>
        </svg>
        <span class="btn-label">{{ $t('Enc.Action.OpenFile') }}</span>
      </button>
      <button class="btn btn-encode" :disabled="processing" @click="emit('encode')">
        <span class="btn-label">{{ processing ? $t('Enc.Status.Processing') : $t('Enc.Action.Encode') }}</span>
      </button>
      <button class="btn btn-decode" :disabled="processing" @click="emit('decode')">
        <span class="btn-label">{{ processing ? $t('Enc.Status.Processing') : $t('Enc.Action.Decode') }}</span>
      </button>
      <!-- 处理模式指示（点击切换） -->
      <label class="switch-mode" :title="lineModeDisabled ? $t('Enc.Hint.HashLineLimit') : $t('Enc.Hint.ToggleProcessMode')">
        <input type="checkbox" :checked="processByLine" @change="emit('toggle-by-line')" />
        <span class="switch-slider"></span>
        <span class="switch-text">{{ processByLine ? $t('common.text.byLine') : $t('common.text.whole') }}</span>
      </label>
      <!-- 屏幕取色器 -->
      <button
          class="btn btn-color-picker"
          :disabled="processing"
          @click="emit('pick-color')"
          :title="$t('Enc.Hint.PickColor')"
      >
        <svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M19.4 4.6a2 2 0 0 0-2.8 0L7 14.2V19h4.8l9.6-9.6a2 2 0 0 0 0-2.8z"/>
          <path d="M9 16l-5 5"/>
        </svg>
        <span class="btn-label">{{ $t('Enc.Method.PickColor') }}</span>
      </button>
      <!-- 颜色选择拖动面板 -->
      <button
          class="btn btn-color-panel"
          :disabled="processing"
          @click="emit('open-color-panel')"
          :title="$t('Enc.Hint.OpenColorPicker')"
      >
        <svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10"/>
          <circle cx="12" cy="12" r="4"/>
          <circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none"/>
        </svg>
        <span class="btn-label">{{ $t('Enc.Method.ColorPanel') }}</span>
      </button>
      <!-- 生成自签域名证书 -->
      <button
          class="btn btn-cert-gen"
          :disabled="processing"
          @click="emit('generate-cert')"
          :title="$t('Enc.Hint.SelfSignedCert')"
      >
        <svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
          <path d="M9 12l2 2 4-4"/>
        </svg>
        <span class="btn-label">{{ $t('Enc.Method.GenSelfSigned') }}</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EncodingMenu from '@/components/subcomponent/Setting/EncodingMenu.vue'


const { t } = useI18n()
defineProps<{
  selectedMethod: string
  inEncoding: string
  outEncoding: string
  displayFormat: string
  encodingGroups: any[]
  isFileMode: boolean
  processing: boolean
  processByLine: boolean
  lineModeDisabled: boolean
  filePath: string
  fileName: string
  fileSizeText: string
}>()

const emit = defineEmits<{
  (e: 'update:selectedMethod', value: string): void
  (e: 'update:inEncoding', value: string): void
  (e: 'update:outEncoding', value: string): void
  (e: 'update:displayFormat', value: string): void
  (e: 'encode'): void
  (e: 'decode'): void
  (e: 'toggle-by-line'): void
  (e: 'pick-color'): void
  (e: 'open-color-panel'): void
  (e: 'open-file'): void
  (e: 'generate-cert'): void
  (e: 'clear-file-mode'): void
}>()

/** 方法下拉变化 */
function onMethodChange(event: Event): void {
  emit('update:selectedMethod', (event.target as HTMLSelectElement).value)
}

/** 根据文件名后缀返回图标类型 */
function fileIconType(name: string): string {
  const n = name.toLowerCase()
  if (/\.(png|jpe?g|gif|bmp|webp|svg|ico|avif)$/.test(n)) return 'image'
  if (/\.(js|ts|jsx|tsx|vue|py|go|java|c|cpp|cs|php|rb|rs|sh|bat|ps1|html?|css)$/.test(n)) return 'code'
  if (/\.(json|xml|ya?ml|ini|conf|config|properties)$/.test(n)) return 'json'
  if (/\.(txt|md|log|text)$/.test(n)) return 'text'
  if (/\.(zip|rar|7z|tar|gz|bz2|xz)$/.test(n)) return 'archive'
  if (/\.pdf$/i.test(n)) return 'pdf'
  return 'file'
}
</script>

<style scoped>
/* ========================================
   控制面板
======================================== */
.control-panel {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
  padding: 10px 14px;
  background: #ffffff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  margin: 8px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
}

.control-group {
  display: flex;
  align-items: center;
  gap: 6px;
}

.ctrl-label {
  font-size: 12px;
  color: #6b7280;
  white-space: nowrap;
}

.select-input {
  height: 32px;
  min-width: 220px;
  padding: 0 32px 0 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background-color: #fff;
  color: #374151;
  font-size: 13px;
  outline: none;
  appearance: none;
  -webkit-appearance: none;
  -moz-appearance: none;
  background-image: url("data:image/svg+xml;utf8,\
<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24'>\
<path fill='%236b7280' d='M7 10l5 5 5-5z'/>\
</svg>");
  background-repeat: no-repeat;
  background-position: right 8px center;
  background-size: 14px;
  transition: all .15s ease;
}

.select-input:hover {
  border-color: #9ca3af;
}

.select-input:focus {
  border-color: #3b82f6;
  box-shadow: 0 0 0 2px rgba(59, 130, 246, .15);
}

.select-input:disabled {
  background: #f3f4f6;
  color: #9ca3af;
  cursor: not-allowed;
}

select::-webkit-scrollbar {
  width: 8px;
}

select::-webkit-scrollbar-thumb {
  background: #d1d5db;
  border-radius: 6px;
}

select::-webkit-scrollbar-thumb:hover {
  background: #9ca3af;
}

select::-webkit-scrollbar-track {
  background: transparent;
}

/* ========================================
   文件信息条
======================================== */
.file-info-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  background: #f1f5f9;
  border-radius: 6px;
}

.file-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  color: #6b7280;
}

.file-name {
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-size {
  color: #6b7280;
}

.file-close-btn {
  margin-left: auto;
  width: 22px;
  height: 22px;
  border: none;
  background: transparent;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #6b7280;
}

.file-close-btn:hover {
  color: #ef4444;
}

.file-close-btn svg {
  width: 18px;
  height: 18px;
}

/* ========================================
   操作按钮
======================================== */
.action-buttons {
  display: flex;
  align-items: center;
  gap: 8px;
}

.btn {
  height: 28px;
  padding: 0 12px;
  border-radius: 6px;
  border: 1px solid #d1d5db;
  background: #ffffff;
  cursor: pointer;
  transition: all 0.15s;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  flex-shrink: 1;
}

.btn:hover {
  background: #f3f4f6;
}

.btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.btn-encode {
  border-color: #3b82f6;
  color: #3b82f6;
}

.btn-open-file {
  border-color: #64748b;
  color: #64748b;
}

.btn-decode {
  border-color: #10b981;
  color: #10b981;
}

.btn-color-picker {
  border-color: #8b5cf6;
  color: #8b5cf6;
}

.btn-color-picker:hover {
  background: #f5f3ff;
}

.btn-color-panel {
  border-color: #0ea5e9;
  color: #0ea5e9;
}

.btn-color-panel:hover {
  background: #f0f9ff;
}

.btn-cert-gen {
  border-color: #f59e0b;
  color: #b45309;
}

.btn-cert-gen:hover {
  background: #fffbeb;
}

.btn-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

/* 按钮文字过长时用省略号代替 */
.btn-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 按行/整体切换 */
.switch-mode {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
}

.switch-mode input {
  display: none;
}

.switch-slider {
  position: relative;
  width: 40px;
  height: 22px;
  background: #d1d5db;
  border-radius: 999px;
  transition: .2s;
}

.switch-slider::before {
  content: "";
  position: absolute;
  left: 2px;
  top: 2px;
  width: 18px;
  height: 18px;
  background: white;
  border-radius: 50%;
  transition: .2s;
}

.switch-mode input:checked + .switch-slider {
  background: #3b82f6;
}

.switch-mode input:checked + .switch-slider::before {
  transform: translateX(18px);
}

.switch-text {
  font-size: 13px;
  color: #6b7280;
}
</style>
