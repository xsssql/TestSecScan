<!--
  插件编辑面板（内嵌于 PluginStorePanel）—— 2026-09-26 全面重构（现代化设计）
  三个子标签：
    ① 基本信息：表单（插件名称/插件作者/作者官网/插件介绍，按当前语言保存）；
    ② 详情页：**左右分栏**（左 Markdown 编辑、右实时预览），支持粘贴图片/选择图片/
       拖拽 .md 与图片文件（图片上传到插件包 images/ 并自动替换为 tss-plugin:// 引用）；
    ③ 插件配置：Key/Value 行编辑（原样保留）。
  源码编辑见独立面板 PluginSourceEditor（「源码编辑」按钮跳转）。
-->
<template>
  <div class="pde-panel" :class="{ 'pde-panel--embedded': embedded }">
    <!-- 顶部工具栏（embedded 模式下不渲染：工具栏由宿主源码编辑器提供） -->
    <div v-if="!embedded" class="pde-toolbar">
      <button class="pde-btn" @click="emit('back')">← {{ $t('PluginStore.Action.Back') }}</button>
      <button class="pde-btn pde-btn-primary" @click="emit('goto-source')">{{ $t('common.sourceEdit') }}</button>
      <span class="pde-spacer"></span>
      <span class="pde-badge" :class="isDownloaded ? 'pde-badge-on' : 'pde-badge-off'">
        {{ isDownloaded ? $t('common.downloaded') : $t('common.notDownloaded') }}
      </span>
    </div>

    <!-- 子标签（embedded 模式下不渲染：由宿主左侧功能列表切换） -->
    <div v-if="!embedded" class="pde-tabs">
      <button class="pde-tab" :class="{ 'pde-tab-on': subTab === 'info' }" @click="subTab = 'info'">{{ $t('PluginStore.Editor.MetaTab') }}</button>
      <button class="pde-tab" :class="{ 'pde-tab-on': subTab === 'details' }" @click="subTab = 'details'">{{ $t('PluginStore.Editor.DetailsTab') }}</button>
      <button class="pde-tab" :class="{ 'pde-tab-on': subTab === 'config' }" @click="subTab = 'config'">{{ $t('common.pluginConfig') }}</button>
    </div>

    <!-- ① 基本信息：表单 -->
    <div v-if="activeSub === 'info'" class="pde-body">
      <div class="pde-form">
        <div class="pde-form-row">
          <label class="pde-label">{{ $t('PluginStore.Field.PluginName') }}（{{ locale.toUpperCase() }}）</label>
          <input v-model="metaForm.name" class="pde-input" :placeholder="namePlaceholder">
        </div>
        <div class="pde-form-row">
          <label class="pde-label">{{ $t('PluginStore.Field.Author') }}</label>
          <input v-model="metaForm.author" class="pde-input" placeholder="TestSecScan-Official">
        </div>
        <div class="pde-form-row">
          <label class="pde-label">{{ $t('PluginStore.Field.Version') }}</label>
          <input v-model="metaForm.version" class="pde-input" placeholder="1.0.0">
        </div>
        <div class="pde-form-row">
          <label class="pde-label">{{ $t('PluginStore.Field.Website') }}</label>
          <input v-model="metaForm.website" class="pde-input" placeholder="https://…">
        </div>
        <div class="pde-form-row">
          <label class="pde-label">{{ $t('common.pluginIntro') }}（{{ locale.toUpperCase() }}）</label>
          <textarea v-model="metaForm.description" class="pde-input pde-textarea" rows="4"
                    :placeholder="descPlaceholder"></textarea>
        </div>
        <div class="pde-form-actions">
          <button class="pde-btn pde-btn-primary" :disabled="savingMeta" @click="saveMeta">{{ $t('Update.Page.Save') }}</button>
          <span v-if="metaSaved" class="pde-saved">{{ $t('common.saveSuccess') }}</span>
        </div>
        <div class="pde-meta-lines">
          <span>UUID：{{ plugin?.uuid }}</span>
          <span v-if="Number(plugin?.vip) === 1">VIP</span>
          <!-- 安装位置（2026-09-26）：插件在控制器保存的相对路径，直接显示具体 uuid，用户可照此定位目录 -->
          <span class="pde-meta-row">
            {{ $t('PluginStore.Field.InstallPath') }}：
            <code class="pde-meta-path">CtlConfig/plugins/{{ plugin?.uuid }}</code>
          </span>
          <!-- 安装节点（2026-09-26）：固定三枚胶囊，按 info.yaml installTargets 点亮（aiagent 为预留值，兼容 ai） -->
          <span class="pde-meta-row">
            {{ $t('PluginStore.Field.Targets') }}：
            <span v-for="chip in nodeChips" :key="chip.key" class="pde-badge"
                  :class="chip.on ? 'pde-badge-on' : 'pde-badge-off'">{{ chip.label }}</span>
          </span>
        </div>
      </div>
    </div>

    <!-- 详情页（2026-09-26 改版）：MdEditorPane 通用组件——默认渲染态，右上「编辑原文」切源码，
         富文本工具栏可调标题大小；粘贴/选择图片自动上传并插入引用。 -->
    <div v-else-if="activeSub === 'details'" class="pde-body pde-details-body">
      <div class="pde-details-toolbar">
        <span class="pde-hint-inline">{{ $t('PluginStore.Hint.PasteImage') }}</span>
        <span class="pde-spacer"></span>
        <button class="pde-btn pde-btn-primary" :disabled="savingDetails" @click="saveDetails">{{ $t('Update.Page.Save') }}</button>
        <span v-if="detailsSaved" class="pde-saved">{{ $t('common.saveSuccess') }}</span>
      </div>
      <MdEditorPane v-model="detailsDraft" :upload-image="uploadImageFile" />
    </div>

    <!-- ③ 插件配置 -->
    <div v-else class="pde-body">
      <div class="pde-form">
        <div class="pde-config-hint">{{ $t('PluginStore.Editor.ConfigHint') }}</div>
        <div v-for="(row, idx) in configRows" :key="idx" class="pde-config-row">
          <input v-model="row.label" class="pde-input" :placeholder="$t('PluginStore.Ph.ConfigLabel')">
          <input v-model="row.key" class="pde-input" placeholder="Key">
          <input v-model="row.value" class="pde-input" placeholder="Value">
          <button class="pde-btn" @click="configRows.splice(idx, 1)">{{ $t('common.delete') }}</button>
        </div>
        <div class="pde-form-actions">
          <button class="pde-btn" @click="configRows.push({ label: '', key: '', value: '' })">{{ $t('PluginStore.Action.AddConfig') }}</button>
          <button class="pde-btn pde-btn-primary" @click="saveConfig">{{ $t('common.saveConfig') }}</button>
        </div>
        <div class="pde-config-hint">{{ $t('PluginStore.Editor.ConfigSaveHint', { uuid: plugin?.uuid || '' }) }}</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, computed, nextTick, onUnmounted, reactive, watch } from 'vue'
import tcpBus from '@/components/js/utils/tcpBus'
import { $alert } from '@/components/js/utils/alert'
// ★ 必须显式 import：漏了它 `renderMarkdown` 就是裸标识符 ⇒ computed 里抛 ReferenceError，
//   被外层 `catch { return '' }` 吞掉 ⇒ **详情预览永远空白、且完全无声**（3.550 同款陷阱）。
//   护栏：tests/importIntegrity.test.ts 的 B（裸调用仓库导出名）。
import { renderMarkdown } from '@/components/js/utils/markdown'
import { pluginInstallUuid } from '@/components/js/utils/pluginIdentity'
import MdEditorPane from '@/components/subcomponent/Encoding/MdEditorPane.vue'
import '@/components/subcomponent/PluginStore/PluginStore.css'

const { t } = useI18n()
const props = defineProps<{ plugin: any; locale?: string; embedded?: boolean; subTab?: string }>()
const emit = defineEmits<{ (e: 'back'): void; (e: 'saved'): void; (e: 'goto-source'): void }>()

const subTab = ref<'info' | 'details' | 'config'>('info')
// embedded 模式（2026-09-26）：嵌入源码编辑器左侧时由宿主通过 subTab prop 驱动显示哪个子页
const activeSub = computed<'info' | 'details' | 'config'>(() =>
  props.embedded ? ((props.subTab as any) || 'info') : subTab.value)
const configRows = ref<Array<{ label: string; key: string; value: string }>>([])
const locale = computed(() => props.locale || 'cn')
const isDownloaded = computed(() => !!props.plugin?.downloaded)
// 安装节点胶囊（2026-09-26）：固定三枚，按 info.yaml installTargets 点亮（大小写不敏感；aiagent 为预留值，兼容 ai）
const nodeChips = computed(() => {
  const targets = targetsOf(props.plugin).map((s) => String(s).toLowerCase())
  const has = (k: string) => targets.includes(k)
  return [
    { key: 'gui', label: 'GUI', on: has('gui') },
    { key: 'scan', label: t('ScanSetting.Page.ScanNode'), on: has('scan') },
    { key: 'aiagent', label: 'AiAgent', on: has('aiagent') || has('ai') },
  ]
})

// ── 多语言信息（2026-09-27 二次修复：编辑表单按语言分槽，不再跨语言回落）─────────
// 此前 langInfo 用回落链（langs[loc] → langs.cn → 第一个）装填编辑表单，造成两个真坑：
//   ① 切到 English（该语言还没翻译）时表单回落显示中文内容 → 用户以为"切了没更新"，
//      此时点保存还会把中文文案写进 English 语言块；
//   ② 编辑写到一半切语言，watch(locale) 直接 fillMeta() 覆盖表单 → 未保存编辑丢失。
// 现在：语言相关字段（名称/简介/详情）**分语言草稿槽**——切换语言时未保存编辑先暂存进
// 旧语言槽（切回不丢），再装载新语言**自己的存档值**（没有就是空，占位符显示基准语言
// 内容供翻译参考）；语言无关字段（作者/官网/版本）共用一份。
const metaForm = reactive({ name: '', author: '', website: '', version: '', description: '' })
const metaLangDrafts = reactive<Record<string, { name: string; description: string }>>({})
const metaTouchedLangs = reactive<Record<string, boolean>>({})
const detailsDrafts = reactive<Record<string, string>>({})
const detailsTouchedLangs = reactive<Record<string, boolean>>({})

function metaDraftOf(lang: string): { name: string; description: string } {
  if (!metaLangDrafts[lang]) metaLangDrafts[lang] = { name: '', description: '' }
  return metaLangDrafts[lang]
}

// 2026-09-29 兼容归一化：控制器旧版 pluginLocalItem.Languages 的值是 JSON 字符串——
// 不再 parse 一层的话 `pick.name` 为 undefined，编辑表单装载/保存判断全部失真
//（英文界面本地独有插件恒显示中文名的根因之一）。与 PluginStorePanel.langBlockOf 同构。
function langBlockOf(item: any): Record<string, any> {
  const langs = safeJson(item?.languages, {})
  const out: Record<string, any> = {}
  for (const [k, v] of Object.entries(langs || {})) {
    const parsed = safeJson(v, v)
    out[k] = parsed && typeof parsed === 'object' ? parsed : {}
  }
  return out
}

// 当前语言自己的存档值（**不回落其它语言**——回落会让用户把中文当英文存进去）
function storedMeta(lang: string): { name: string; description: string } {
  const item = props.plugin || {}
  const langs = langBlockOf(item)
  const pick = langs[lang] || {}
  // 基准语言（cn）的名称/简介可回落顶层镜像（info.yaml languages.cn.name 的镜像）；其它语言不回落
  return {
    name: String(pick.name || (lang === 'cn' ? item.name || '' : '')),
    description: String(pick.description || (lang === 'cn' ? item.description || '' : '')),
  }
}

function storedDetails(lang: string): string {
  const details = safeJson((props.plugin || {}).details, {})
  return String(details[lang] || '')
}

// 基准语言（cn）内容：非基准语言的占位符显示它，供翻译参考（与审计规则编辑 3.357 同款交互）
const baseStored = computed(() => ({ name: storedMeta('cn').name, description: storedMeta('cn').description }))
const namePlaceholder = computed(() => baseStored.value.name || t('PluginStore.Ph.PluginName'))
const descPlaceholder = computed(() => baseStored.value.description || t('PluginStore.Ph.Intro'))

// 程序装载标志：装载动作本身会改 metaForm，不能误标为"用户已编辑"
let loadingMeta = false

function fillMeta(): void {
  loadingMeta = true
  const lang = locale.value
  const touched = !!metaTouchedLangs[lang]
  const draft = metaDraftOf(lang)
  const stored = storedMeta(lang)
  metaForm.name = touched ? draft.name : stored.name
  metaForm.description = touched ? draft.description : stored.description
  metaForm.author = String(props.plugin?.author || '')
  metaForm.website = String(props.plugin?.website || '')
  metaForm.version = String(props.plugin?.version || '')
  nextTick(() => { loadingMeta = false })
}

// 用户动过名称/简介 → 标记当前语言已编辑并即时暂存（切语言不丢）
watch(() => [metaForm.name, metaForm.description], () => {
  if (loadingMeta) return
  const lang = locale.value
  metaTouchedLangs[lang] = true
  metaDraftOf(lang).name = metaForm.name
  metaDraftOf(lang).description = metaForm.description
})

const savingMeta = ref(false)
const metaSaved = ref(false)
let metaTimer: ReturnType<typeof setTimeout> | null = null

function saveMeta(): void {
  if (!props.plugin?.uuid) return
  savingMeta.value = true
  const result = { CommandA: 'SavePluginMeta', Data: {
    uuid: props.plugin.uuid, lang: locale.value,
    name: metaForm.name, description: metaForm.description,
    author: metaForm.author, website: metaForm.website, version: metaForm.version,
  } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  setTimeout(() => { savingMeta.value = false }, 600)
}

// ── ② 详情页（Markdown 编辑 + 预览 + 图片）──
const detailsDraft = ref('')
const savingDetails = ref(false)
const detailsSaved = ref(false)
let detailsTimer: ReturnType<typeof setTimeout> | null = null
const detailsEl = ref<HTMLTextAreaElement | null>(null)
const imageInputEl = ref<HTMLInputElement | null>(null)
const mdInputEl = ref<HTMLInputElement | null>(null)

// ── 草稿装载（2026-09-27 二次修复：详情草稿也按语言分槽）──────────────────────
// 此前 detailsDraft 只被重置为 ''、从没从存档装载 → 打开恒为空，一保存还会覆盖已有详情
// （2026-09-27 第一次修复：切插件/切语言/元数据到位时重新装载）。但仍有两个坑：
// 切语言时直接覆盖当前草稿（未保存编辑丢失）；无翻译语言回落 details.cn（会把中文详情
// 存进其它语言块）。现在：分语言草稿槽 + 装载本语言存档（没有=空）。
let loadingDetails = false
function loadDetailsDraft(): void {
  loadingDetails = true
  const lang = locale.value
  detailsDraft.value = detailsTouchedLangs[lang] ? (detailsDrafts[lang] || '') : storedDetails(lang)
  nextTick(() => { loadingDetails = false })
}
// 编辑中即时暂存当前语言草稿（切语言不丢）
watch(detailsDraft, () => {
  if (loadingDetails) return
  detailsTouchedLangs[locale.value] = true
  detailsDrafts[locale.value] = detailsDraft.value
})

const detailsPreview = computed(() => {
  if (!detailsDraft.value) return ''
  try { return renderMarkdown(withUuidRefs(detailsDraft.value)) } catch { return '' }
})

// 文本里的图片引用占位 {uuid} 替换为当前插件的**安装身份**（源 UUID）——
// 商店记录 UUID 只是下载别名，GUI 的 tss-plugin:// 按安装目录取文件。
function withUuidRefs(md: string): string {
  return String(md).replace(/\{uuid\}/g, pluginInstallUuid(props.plugin))
}

function saveDetails(): void {
  if (!props.plugin?.uuid) return
  savingDetails.value = true
  const result = { CommandA: 'SavePluginDetails', Data: { uuid: props.plugin.uuid, lang: locale.value, markdown: detailsDraft.value } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
  setTimeout(() => { savingDetails.value = false }, 600)
}

// 图片上传回调（MdEditorPane 粘贴/选择图片时调用）：上传到插件包 images/ 并返回 tss-plugin 引用
async function uploadImageFile(file: File): Promise<string> {
	const buf = new Uint8Array(await file.arrayBuffer())
	let bin = ''
	for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000))
	const safeName = sanitizeImageName(file.name)
	const result = { CommandA: 'UploadPluginImage', Data: { uuid: props.plugin?.uuid || '', name: safeName, base64: btoa(bin) } }
	await window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
	return 'tss-plugin://' + pluginInstallUuid(props.plugin) + '/images/' + safeName
}

function sanitizeImageName(name: string): string {
	const ext = (name.match(/\.(png|jpg|jpeg|gif|webp|svg)$/i) || ['.png'])[0].toLowerCase()
	const base = name.replace(/\.[^.]+$/, '').replace(/[^A-Za-z0-9_-]/g, '_').slice(0, 60) || 'img'
	return base + '-' + Date.now() + ext
}

// ── ③ 插件配置 ──
function saveConfig() {
  if (!props.plugin?.uuid) return
  const result = { CommandA: 'SavePluginConfig', Data: { uuid: props.plugin.uuid, rows: configRows.value } }
  window.api?.TcpSend('MainGui', result.CommandA, '', '', JSON.stringify(result))
}

// ── 工具函数与 TCP 监听 ──
function safeJson(raw: any, fallback: any): any {
  if (!raw) return fallback
  if (typeof raw !== 'string') return raw
  try { return JSON.parse(raw) } catch { return fallback }
}
function targetsOf(item: any): string[] { return safeJson(item?.installTargets, []) }

const subscriptions: Array<{ channel: string; fn: (...a: any[]) => void }> = []
function on(channel: string, fn: (...a: any[]) => void) { tcpBus.on(channel, fn); subscriptions.push({ channel, fn }) }
function decodeData(data: any): string {
  if (data == null) return ''
  if (typeof data === 'string') return data
  if (data instanceof Uint8Array) return new TextDecoder().decode(data)
  if (Array.isArray(data)) return new TextDecoder().decode(new Uint8Array(data))
  return String(data)
}
function parseMsg<T>(data: any): T | null { try { return JSON.parse(decodeData(data)) } catch { return null } }

function onResultCommon(_c1: string, _c2: string, _c3: string, _c4: string, _src: string, data: any): void {
  const msg = parseMsg<any>(data)
  if (!msg) return
  const d = msg.Data || msg
  if (msg.CommandA === 'SavePluginMetaResult') {
    if (d.success) {
      metaSaved.value = true
      if (metaTimer) clearTimeout(metaTimer)
      metaTimer = setTimeout(() => { metaSaved.value = false }, 3000)
    } else $alert.error(t('PluginStore.Editor.MetaTab'), d.error || t('common.unknownReason'))
    return
  }
  if (msg.CommandA === 'SavePluginDetailsResult') {
    if (d.success) {
      detailsSaved.value = true
      if (detailsTimer) clearTimeout(detailsTimer)
      detailsTimer = setTimeout(() => { detailsSaved.value = false }, 3000)
    } else $alert.error(t('PluginStore.Editor.DetailsTab'), d.error || t('common.unknownReason'))
    return
  }
  if (msg.CommandA === 'UploadPluginImageResult' && !d.success) {
    $alert.error(t('PluginStore.Action.PickImage'), d.error || t('common.unknownReason'))
    return
  }
  if (msg.CommandA === 'SavePluginConfigResult') {
    if (d.success) $alert.success(t('common.pluginConfig'), t('PluginStore.State.ConfigSaved'))
    else $alert.error(t('common.pluginConfig'), d.error || t('common.unknownReason'))
  }
}

on('SavePluginMetaResult', onResultCommon)
on('SavePluginDetailsResult', onResultCommon)
on('UploadPluginImageResult', onResultCommon)
on('SavePluginConfigResult', onResultCommon)

// 插件切换：清空所有语言的草稿与编辑标记，重新装载
watch(() => props.plugin?.uuid, () => {
  subTab.value = 'info'
  configRows.value = []
  for (const k of Object.keys(metaLangDrafts)) delete metaLangDrafts[k]
  for (const k of Object.keys(metaTouchedLangs)) delete metaTouchedLangs[k]
  for (const k of Object.keys(detailsDrafts)) delete detailsDrafts[k]
  for (const k of Object.keys(detailsTouchedLangs)) delete detailsTouchedLangs[k]
  detailsDraft.value = ''
  fillMeta()
  loadDetailsDraft()
}, { immediate: true })
// 编辑语言切换（源码编辑器工具栏的「语言:」下拉，2026-09-27）：装载目标语言的内容。
// 未保存编辑已在输入时即时暂存进对应语言的草稿槽（watch metaForm/detailsDraft）——
// 切走再切回来内容还在；目标语言没有翻译时表单为空、占位符显示基准语言内容供参考
// （不再回落中文，避免"切了没反应"的错觉与把中文存进其它语言块的覆盖事故）。
watch(() => props.locale, () => {
  fillMeta()
  loadDetailsDraft()
})
// 元数据异步到位（父组件先渲染、languages/details 后到）：用户没动过当前语言就跟着装最新值
// （deep：languages/details 可能是原地更新的对象，引用不变内容变）
watch(() => props.plugin?.languages, () => { if (!metaTouchedLangs[locale.value]) fillMeta() }, { deep: true })
watch(() => props.plugin?.details, () => { if (!detailsTouchedLangs[locale.value]) loadDetailsDraft() }, { deep: true })

onUnmounted(() => {
  subscriptions.forEach(s => tcpBus.off(s.channel, s.fn))
  if (metaTimer) clearTimeout(metaTimer)
  if (detailsTimer) clearTimeout(detailsTimer)
})
</script>

<style scoped>
/* ── 现代化编辑面板（2026-09-26 重构）── */
.pde-panel { width: 100%; height: 100%; display: flex; flex-direction: column; padding: 10px 12px; box-sizing: border-box; gap: 10px; overflow: hidden; }
/* embedded 模式（嵌在源码编辑器右侧内容区）：去掉自带内边距与工具栏，铺满宿主 */
.pde-panel--embedded { padding: 0; gap: 0; }

.pde-toolbar { display: flex; align-items: center; gap: 8px; }
.pde-spacer { flex: 1 1 auto; }
.pde-btn { padding: 6px 14px; border-radius: 7px; font-size: 12.5px; cursor: pointer; border: 1px solid #d7dee8; background: #fff; color: #334155; transition: all .12s; }
.pde-btn:hover { border-color: #2563eb; color: #2563eb; }
.pde-btn-primary { background: #2563eb; border-color: #2563eb; color: #fff; }
.pde-btn-primary:hover { background: #1d4ed8; border-color: #1d4ed8; color: #fff; }
.pde-btn:disabled { opacity: .55; cursor: not-allowed; }
.pde-badge { padding: 2px 10px; border-radius: 999px; font-size: 11.5px; font-weight: 600; }
.pde-badge-on { background: #eff6ff; color: #1d4ed8; border: 1px solid #bfdbfe; }
.pde-badge-off { background: #f8fafc; color: #64748b; border: 1px solid #e2e8f0; }

.pde-tabs { display: flex; gap: 4px; border-bottom: 1px solid #e2e8f0; }
.pde-tab { padding: 8px 16px; font-size: 13px; cursor: pointer; border: none; background: none; color: #64748b; border-bottom: 2px solid transparent; transition: all .12s; }
.pde-tab:hover { color: #2563eb; }
.pde-tab-on { color: #2563eb; font-weight: 600; border-bottom-color: #2563eb; }

.pde-body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
.pde-form { overflow-y: auto; padding: 4px 2px; }
.pde-form-row { display: flex; flex-direction: column; gap: 5px; margin-bottom: 14px; }
.pde-label { font-size: 12.5px; font-weight: 600; color: #475569; }
.pde-input { width: 100%; box-sizing: border-box; height: 34px; padding: 6px 10px; font-size: 13px; color: #0f172a; background: #fff; border: 1px solid #d7dee8; border-radius: 8px; transition: border-color .12s, box-shadow .12s; }
.pde-input:focus { outline: none; border-color: #2563eb; box-shadow: 0 0 0 3px rgba(37, 99, 235, .15); }
.pde-textarea { height: auto; min-height: 90px; resize: vertical; line-height: 1.6; }
.pde-form-actions { display: flex; align-items: center; gap: 10px; margin-top: 4px; }
.pde-saved { font-size: 12px; color: #16a34a; }
.pde-meta-lines { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 14px; font-size: 11.5px; color: #94a3b8; }
/* 安装位置路径（等宽可复制）与安装节点胶囊行（2026-09-26） */
.pde-meta-row { display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.pde-meta-path { font-family: Consolas, Menlo, Monaco, monospace; font-size: 11px; color: #334155; background: #f8fafc; border: 1px solid #e2e8f0; border-radius: 5px; padding: 1px 6px; }

/* 分栏：左编辑右预览，铺满 */
.pde-split-body { gap: 0; }
.pde-split-toolbar { display: flex; align-items: center; gap: 8px; padding: 0 0 8px; flex-wrap: wrap; }
.pde-split-label { font-size: 12.5px; font-weight: 600; color: #475569; }
.pde-hint-inline { font-size: 11.5px; color: #94a3b8; }
.pde-split { flex: 1 1 auto; min-height: 0; display: flex; gap: 10px; }
.pde-pane { flex: 1 1 50%; min-width: 0; display: flex; flex-direction: column; border: 1px solid #e2e8f0; border-radius: 10px; overflow: hidden; background: #fff; }
.pde-pane-title { padding: 6px 12px; font-size: 12px; font-weight: 600; color: #64748b; background: #f8fafc; border-bottom: 1px solid #eef2f7; }
.pde-md-editor { flex: 1 1 auto; width: 100%; box-sizing: border-box; padding: 10px 12px; border: none; resize: none; font-family: Consolas, Menlo, Monaco, monospace; font-size: 12.5px; line-height: 1.7; color: #1e293b; background: #fcfdff; }
.pde-md-editor:focus { outline: none; background: #fff; }
.pde-md-preview { flex: 1 1 auto; padding: 10px 14px; overflow: auto; font-size: 13px; color: #1e293b; line-height: 1.75; }
.pde-md-preview :deep(img) { max-width: 100%; border-radius: 6px; }
.pde-md-preview :deep(pre) { overflow-x: auto; background: #f8fafc; padding: 8px 10px; border-radius: 6px; }
.pde-md-preview :deep(code) { background: #f1f5f9; padding: 1px 4px; border-radius: 3px; font-size: 12px; }
.pde-md-preview :deep(table) { border-collapse: collapse; }
.pde-md-preview :deep(table td), .pde-md-preview :deep(table th) { border: 1px solid #e2e8f0; padding: 3px 8px; }

/* 配置 */
.pde-config-hint { font-size: 12px; color: #94a3b8; margin-bottom: 10px; }
.pde-config-row { display: flex; gap: 8px; margin-bottom: 8px; }
.pde-config-row .pde-input { flex: 1 1 auto; }

.pde-rich :deep(table) { border-collapse: collapse; }
.pde-rich :deep(table td), .pde-rich :deep(table th) { border: 1px solid #e2e8f0; padding: 2px 6px; }
.pde-rich :deep(pre) { overflow-x: auto; background: #f8fafc; padding: 6px 8px; border-radius: 4px; }
.pde-rich :deep(img) { max-width: 100%; }
</style>
