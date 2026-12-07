<template>
  <div class="tss-packet-editor">
    <textarea ref="taRef" :placeholder="placeholder"></textarea>
    <!-- Hex 视图 / 渲染 iframe / 其它覆盖层由使用方放进插槽，铺满编辑器 -->
    <slot />
  </div>
</template>

<script setup lang="ts">
/**
 * PacketEditor —— 请求/响应报文编辑框的通用组件封装（2026-10-21）
 *
 * 背景：GUI 里「扫描结果 / 测试验证 / 爆破列表 / 全局 Hook / 扫描URL / 拦截 / 重放」
 * 等 10+ 处都有请求、响应高亮报文框。此前每处各自写 textarea + useHttpEditor + 样式，
 * 容易出现两套细节（比如测试验证把 CodeMirror 字号改成 12px，看起来和重放不一样），
 * 新模块也无从复用。
 *
 * 本组件把「报文框」收敛为一层：
 *   · 内部只有 useHttpEditor（视口虚拟化、大报文降级、批量高亮、右键编辑菜单都在这）；
 *   · 统一引入 HlightHttpEditor.css，所有报文框的字体/行号/高亮颜色一致；
 *   · 暴露与 useHttpEditor 同名的 API（getValue/setValue/updateHeight/getEditor…），
 *     老代码迁移时只需把创建代码换成模板 + ref；
 *   · Hex / 渲染预览等覆盖层走默认插槽，不侵入编辑器核心。
 *
 * 用法（与重放同款外观）：
 *   <PacketEditor ref="reqEd" :auto-create="false" :edit-menu="false"
 *                 @bytes-change="onReqBytes" />
 *   await reqEd.value.createEditor()
 *   reqEd.value.setValue(text)
 */
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useHttpEditor } from '@/components/js/useHttpEditor'

const props = withDefaults(defineProps<{
  /** v-model 文本；不绑定也可以直接用暴露的 setValue/getValue */
  modelValue?: string
  readonly?: boolean
  theme?: string
  lineWrapping?: boolean
  /** true=使用 useHttpEditor 内置右键编辑菜单；已有领域菜单的模块传 false */
  editMenu?: boolean
  placeholder?: string
  /** true=组件挂载后自动创建；需要先拿 ref 再显式创建时传 false */
  autoCreate?: boolean
}>(), {
  readonly: false,
  theme: 'default',
  lineWrapping: true,
  editMenu: true,
  placeholder: '',
  autoCreate: true,
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'bytes-change', bytes: Uint8Array, text: string): void
  (e: 'ready'): void
}>()

const taRef = ref<HTMLTextAreaElement | null>(null)
const api = useHttpEditor(taRef, {
  theme: props.theme,
  readonly: props.readonly,
  lineWrapping: props.lineWrapping,
  editMenu: props.editMenu,
})

let created = false
let resolveReady: (() => void) | null = null
let readyPromise: Promise<void> = Promise.resolve()

function resetReady(): void {
  readyPromise = new Promise<void>((resolve) => { resolveReady = resolve })
}
resetReady()

async function createEditor(): Promise<void> {
  if (created) return readyPromise
  created = true
  await api.createEditor()
  // 初始值在编辑器创建后灌入；创建前调用 setValue 会被 useHttpEditor 静默丢弃
  if (typeof props.modelValue === 'string') api.setValue(props.modelValue)
  if (resolveReady) { resolveReady(); resolveReady = null }
  emit('ready')
  return readyPromise
}

function destroyEditor(): void {
  api.destroyEditor()
  if (created) {
    created = false
    resetReady()
  }
}

// 用户编辑 → v-model / bytes-change；setValue 触发的 change（origin=setValue）不会到这里
api.onBytesChange((bytes: Uint8Array, text: string) => {
  emit('bytes-change', bytes, text)
  emit('update:modelValue', text)
})

watch(() => props.modelValue, (value) => {
  if (typeof value === 'string') api.setValue(value)
})

watch(() => props.readonly, (value) => {
  api.isReadonly.value = value
  // 不走 toggleReadonly()：那会弹「已开启/关闭只读模式」提示
  api.getEditor()?.setOption('readOnly', value)
})

watch(() => props.theme, (value) => {
  api.selectedTheme.value = value
  api.changeTheme()
})

onMounted(async () => {
  if (!props.autoCreate) return
  await nextTick()
  await createEditor()
})

onBeforeUnmount(() => {
  destroyEditor()
})

defineExpose({
  createEditor,
  destroyEditor,
  whenReady: () => readyPromise,
  getEditor: () => api.getEditor(),
  setValue: (value: string) => api.setValue(value),
  setValueProgressive: (value: string, opts?: { onProgress?: (p: number) => void }) => api.setValueProgressive(value, opts),
  getValue: () => api.getValue(),
  clear: () => api.clear(),
  focus: () => api.focus(),
  updateHeight: () => api.updateHeight(),
  refresh: () => api.getEditor()?.refresh(),
  toggleSearch: (show: boolean) => api.toggleSearch(show),
  changeTheme: () => api.changeTheme(),
  getReadonly: () => api.isReadonly.value,
  onBytesChange: (cb: (bytes: Uint8Array, text: string) => void) => api.onBytesChange(cb),
})
</script>

<style src="@/components/css/HlightHttpEditor.css" scoped></style>
<style scoped>
.tss-packet-editor {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
}
.tss-packet-editor textarea {
  display: none !important;
}
.tss-packet-editor :deep(.CodeMirror) {
  height: 100% !important;
}
</style>
