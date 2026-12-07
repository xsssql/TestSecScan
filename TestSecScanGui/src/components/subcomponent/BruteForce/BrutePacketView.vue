<!--
  文件名: BruteForce/BrutePacketView.vue
  功能: 爆破模块通用的「请求 / 响应」报文查看器（3.507，3.508 对齐「扫描URL」体验）——
        · 按钮风格与「新建Web任务>扫描URL」的 sub-navigation/sub-tab 完全同款（SVG 图标 + 圆角描边）；
        · **左右分屏对比**（分屏切换按钮始终在最右，中间竖向分割条可拖比例）；
        · 每侧 文本 / Hex / 渲染 视图切换（Hex 复用 HexEditor，渲染 = body 无脚本 iframe）；
        · 文本视图（3.526 起）= **useHttpEditor（CodeMirror 只读）**，与 ①数据包页签的报文编辑器、
          「数据包重放」模块完全同款语法高亮 —— 此前是手写 v-html 着色，样式与其它模块不一致（用户反馈）；
        · 关键字命中：父级传 requestMarks/responseMarks（全文字符偏移区段），这里用 cm.markText 打标；
        · 响应文本区可被父级用于「选中即提取」（3.506）：emit resp-select / resp-ctx（选区改从 CodeMirror 读）。
-->
<template>
  <div class="bpv-root">
    <!-- 选项卡导航（与扫描URL同款：圆角描边容器 + sub-tab 按钮） -->
    <nav class="bpv-subnav">
      <div class="bpv-tabs">
        <template v-if="!split">
          <!-- 请求 tab -->
          <button class="bpv-tab" :class="{ active: activeTab === 'request' }" @click="activeTab = 'request'">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
            </svg>
            {{ $t('common.requestContent') }}
          </button>
          <!-- 响应 tab -->
          <button class="bpv-tab" :class="{ active: activeTab === 'response' }" @click="activeTab = 'response'">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/>
            </svg>
            {{ $t('common.responseContent') }}
          </button>
          <!-- 徽标 + 当前侧视图切换 -->
          <template v-if="activeTab === 'request'">
            <slot name="request-badge" />
            <button class="bpv-tab mode" :class="{ active: reqMode === 'hex' }" :title="$t('common.toggleHex')" @click="setMode('req', 'hex')">
              <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
              </svg>
              Hex
            </button>
            <button class="bpv-tab mode" :class="{ active: reqMode === 'render' }" :title="$t('common.renderRequestBody')" @click="setMode('req', 'render')">
              <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/><polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              {{ $t('common.render') }}
            </button>
            <!-- 3.520：视图切换按钮之后的扩展位（结果表把多步 Pack 切换放这里 = 渲染按钮右边） -->
            <slot name="after-request-modes" />
          </template>
          <template v-else>
            <slot name="response-badge" />
            <button class="bpv-tab mode" :class="{ active: respMode === 'hex' }" :title="$t('common.toggleHex')" @click="setMode('resp', 'hex')">
              <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
              </svg>
              Hex
            </button>
            <button class="bpv-tab mode" :class="{ active: respMode === 'render' }" :title="$t('common.renderResponseBody')" @click="setMode('resp', 'render')">
              <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                <rect x="2" y="3" width="20" height="14" rx="2"/><polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
              </svg>
              {{ $t('common.render') }}
            </button>
            <!-- 3.525：响应侧同样提供 Pack 切换扩展位 —— 看响应/Hex/渲染时不用再切回请求内容翻包 -->
            <slot name="after-response-modes" />
          </template>
        </template>

        <!-- 分屏模式：两侧标题 + 各自的 Hex/渲染 -->
        <template v-else>
          <span class="bpv-pane-label">{{ $t('common.requestContent') }}</span>
          <slot name="request-badge" />
          <button class="bpv-tab mode" :class="{ active: reqMode === 'hex' }" :title="$t('common.toggleHex')" @click="setMode('req', 'hex')">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <button class="bpv-tab mode" :class="{ active: reqMode === 'render' }" :title="$t('common.renderRequestBody')" @click="setMode('req', 'render')">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/><polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
            </svg>
            {{ $t('common.render') }}
          </button>
          <slot name="after-request-modes" />

          <span class="bpv-tab-sp"></span>

          <span class="bpv-pane-label">{{ $t('common.responseContent') }}</span>
          <slot name="response-badge" />
          <button class="bpv-tab mode" :class="{ active: respMode === 'hex' }" :title="$t('common.toggleHex')" @click="setMode('resp', 'hex')">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <button class="bpv-tab mode" :class="{ active: respMode === 'render' }" :title="$t('common.renderResponseBody')" @click="setMode('resp', 'render')">
            <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/><polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/>
            </svg>
            {{ $t('common.render') }}
          </button>
          <slot name="after-response-modes" />
        </template>

        <!-- 分屏切换按钮（始终在最右） -->
        <button
            class="bpv-tab mode split-toggle"
            :class="{ active: split }"
            :title="$t('common.splitCompare')"
            @click="split = !split"
        >
          <svg class="bpv-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="9" height="18" rx="1"/><rect x="13" y="3" width="9" height="18" rx="1"/>
          </svg>
        </button>
      </div>
    </nav>

    <!-- 内容区：单 tab（只显示当前侧）或左右分屏（竖向分割条拖比例） -->
    <div class="bpv-editor" :class="split ? 'bpv-editor-split' : 'bpv-editor-single'">
      <!-- 请求 pane -->
      <div ref="reqPaneRef" class="bpv-pane" :class="{ 'pane-hidden': !split && activeTab !== 'request' }" :style="split ? { flex: leftFlex } : {}">
        <PacketLoadingBar :loading="reqLoading" />
        <!-- 文本视图 = CodeMirror 只读（v-show 保持实例常驻，切换视图不重建） -->
        <div v-show="reqMode === 'text'" class="bpv-cmhost">
          <textarea ref="reqTaRef" spellcheck="false"></textarea>
        </div>
        <HexEditor v-if="reqMode === 'hex'" class="bpv-hexfill" :raw-text="request" />
        <iframe v-else-if="reqMode === 'render'" class="bpv-render" sandbox="" :srcdoc="requestRenderSrcdoc"></iframe>
      </div>

      <!-- 竖向分割条 -->
      <div v-show="split" class="bpv-divider-v" @mousedown.prevent="startHDrag"></div>

      <!-- 响应 pane（文本视图是「选中即提取」的宿主） -->
      <div ref="respPaneRef" class="bpv-pane" :class="{ 'pane-hidden': !split && activeTab !== 'response' }" :style="split ? { flex: rightFlex } : {}">
        <PacketLoadingBar :loading="resLoading" />
        <div v-show="respMode === 'text'" class="bpv-cmhost">
          <textarea ref="respTaRef" spellcheck="false"></textarea>
        </div>
        <HexEditor v-if="respMode === 'hex'" class="bpv-hexfill" :raw-text="response" />
        <iframe v-else-if="respMode === 'render'" class="bpv-render" sandbox="" :srcdoc="responseRenderSrcdoc"></iframe>
      </div>
    </div>

    <!-- 底部状态栏（2026-11-28 统一组件）：状态（解析自响应状态行）/ 响应大小；
         耗时/最后请求时间宿主未提供时不显示；status-extra 插槽供宿主注入编码徽章等 -->
    <PacketStatusBar :status="respStatus || null" :response-size="respBytes > 0 ? respBytes : null">
      <template v-if="$slots['status-extra']" #extra>
        <slot name="status-extra"></slot>
      </template>
    </PacketStatusBar>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import PacketStatusBar from '@/components/common/PacketStatusBar.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import { useHttpEditor } from '@/components/js/useHttpEditor'
import { tt } from '@/components/js/utils/i18nText.ts'
import { ctxIconSvg } from '@/components/js/utils/bruteForce/bruteCtxIcons.ts'
import { responseBodyOf } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
// 2026-12-06：报文「渲染」的图片分支（Content-Type: image/*）统一走 htmlProcessor 的 buildImageRenderHtml
import { buildImageRenderHtml, getHeaderValue, imageMimeTypeOf, packetHeaderText } from '@/components/js/htmlProcessor'
import { cmLineMaps, cmOffsetAt, rawOffsetAt } from '@/components/js/utils/bruteForce/bruteChain.ts'

const props = withDefaults(defineProps<{
  /** 请求报文（原始文本） */
  request: string
  /** 响应报文（完整：状态行+头+body） */
  response: string
  /** 可选：请求关键字命中区段（全文字符偏移，含头不含尾）→ cm.markText 高亮（结果表传） */
  requestMarks?: { start: number; end: number }[]
  /** 可选：响应关键字命中区段 */
  responseMarks?: { start: number; end: number }[]
  /** 响应文本区是否启用"选中即提取"交互（①试跑用） */
  extractable?: boolean
}>(), { extractable: false })

const emit = defineEmits<{
  /** 响应文本区选区变化（mouseup 后仍有选区时） */
  (e: 'resp-select', sel: { start: number; end: number; text: string } | null): void
  /** 右键菜单里点了「设为提取变量」（3.567：菜单由 useHttpEditor 统一渲染，这里只收动作） */
  (e: 'resp-extract', sel: { start: number; end: number; text: string } | null): void
}>()

const activeTab = ref<'request' | 'response'>('response')
const reqMode = ref<'text' | 'hex' | 'render'>('text')
const respMode = ref<'text' | 'hex' | 'render'>('text')
/** 左右分屏对比（与扫描URL同款：按钮在最右） */
const split = ref(false)
const leftFlex = ref('1 1 50%')
const rightFlex = ref('1 1 50%')
// 请求/响应各自装载状态（2026-10-21）：大文本分块插入期间在对应报文框上方显示细进度条
const { loading: reqLoading, begin: beginReqLoad } = usePacketSideLoading()
const { loading: resLoading, begin: beginResLoad } = usePacketSideLoading()

function setMode(side: 'req' | 'resp', m: 'text' | 'hex' | 'render') {
  // 3.525：再次点击已激活的 Hex/渲染 = 切回文本视图（toggle，不必先回到"文本"按钮）
  if (side === 'req') reqMode.value = reqMode.value === m && m !== 'text' ? 'text' : m
  else respMode.value = respMode.value === m && m !== 'text' ? 'text' : m
}

/** 渲染视图：取 body 塞进无脚本 iframe（编码按 UTF-8） */
const responseRenderDoc = computed(() => responseBodyOf(props.response || ''))
const requestRenderDoc = computed(() => props.request || '')

/**
 * 图片报文（Content-Type: image/*）→ 图片页；非图片原样返回 fallback。
 * 2026-12-06（用户报障同类问题）：此前图片响应的二进制正文被直接塞进 iframe，满屏乱码。
 * 爆破 / 试跑的报文是节点按**文本**回传的（Go string 经 JSON）：非法 UTF-8 字节在序列化时已被替换成
 * U+FFFD 的从文本还原不回来，构建器给明确提示而不是拼出破图（文案在本组件取好传进去）。
 */
function renderImageOrText(rawPacket: string, body: string, fallback: string): string {
  const contentType = getHeaderValue(packetHeaderText(rawPacket), 'Content-Type')
  if (!imageMimeTypeOf(contentType)) return fallback
  return buildImageRenderHtml(contentType, body, {
    textEncoding: 'utf8',
    lossyHint: tt('common.renderImageLossy'),
  })
}
/** 实际写进响应渲染 iframe 的文档（图片分流后） */
const responseRenderSrcdoc = computed(() => {
  const raw = props.response || ''
  return renderImageOrText(raw, responseBodyOf(raw), responseRenderDoc.value)
})
/** 实际写进请求渲染 iframe 的文档（图片分流后；正文 = 头段之后的全部文本） */
const requestRenderSrcdoc = computed(() => {
  const raw = props.request || ''
  const headerText = packetHeaderText(raw)
  return renderImageOrText(raw, headerText ? raw.slice(headerText.length) : raw, requestRenderDoc.value)
})

// ── 底部状态栏数据（2026-11-28 统一状态栏） ──
/** 状态 + 原因短语：从响应报文状态行解析（"HTTP/1.1 200 OK" → "200 OK"；解析不出为 '' 不显示） */
const respStatus = computed<string>(() => {
  const m = /^HTTP\/[\d.]+\s+(\d{3})(?:\s+([^\r\n]*))?/i.exec((props.response || '').trimStart())
  if (!m) return ''
  return m[2] && m[2].trim() ? `${m[1]} ${m[2].trim()}` : m[1]
})
/** 响应字节数（按 UTF-8 计；响应较大时 computed 只随 response 变化重算一次） */
const respBytes = computed<number>(() => {
  const s = props.response || ''
  if (!s) return 0
  try { return new TextEncoder().encode(s).length } catch { return s.length }
})

// ───────────────────────── 文本视图：CodeMirror 只读（useHttpEditor，3.526） ─────────────────────────
// 与 ①数据包页签的报文编辑器、「数据包重放」模块同一套封装 —— 样式/高亮/搜索行为完全一致。

const reqTaRef = ref<HTMLTextAreaElement | null>(null)
const respTaRef = ref<HTMLTextAreaElement | null>(null)
const reqPaneRef = ref<HTMLElement | null>(null)
const respPaneRef = ref<HTMLElement | null>(null)

type EditorApi = ReturnType<typeof useHttpEditor>
let reqApi: EditorApi | null = null
let respApi: EditorApi | null = null
/** 关键字命中的 markText 句柄（自管；不走 useHttpEditor 内部数组，避免被它的自定义高亮重算清掉） */
let reqMarkHandles: any[] = []
let respMarkHandles: any[] = []

/**
 * 把命中区段打到 CodeMirror 上（越界等异常逐条忽略）。
 * 区段是**原文偏移**（HTTP 报文 CRLF，\r 计入），而 CodeMirror 把 \r\n 折叠成 \n
 * ——必须换算成 CM index 再 markText，否则关键字高亮在 CRLF 报文上逐行错位（3.528）。
 */
function applyMarks(api: EditorApi | null, list: { start: number; end: number }[] | undefined, raw: string): any[] {
  const cm = api?.getEditor()
  if (!cm) return []
  const maps = cmLineMaps(raw)
  const out: any[] = []
  for (const m of list || []) {
    try {
      out.push(cm.markText(cm.posFromIndex(cmOffsetAt(maps, m.start)), cm.posFromIndex(cmOffsetAt(maps, m.end)), {
        className: 'bpv-mark',
        inclusiveLeft: false, inclusiveRight: false, clearWhenEmpty: false,
      }))
    } catch { /* 忽略 */ }
  }
  return out
}

function clearHandles(handles: any[]) {
  for (const h of handles) { try { h.clear() } catch { /* 忽略 */ } }
}

// 只读文本视图：完整内容不截断；超 2MB 分块插入，避免主线程一次性建大文档
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function applyDisplayText(api: any, text: string, side: 'req' | 'resp'): Promise<void> {
  if (!api) return
  const s = String(text || '')
  if (s.length <= PROGRESSIVE_MIN_CHARS) { api.setValue(s); return }
  const done = (side === 'req' ? beginReqLoad : beginResLoad)()
  try { await api.setValueProgressive?.(s) } finally { done() }
}

watch(() => props.request, (v) => {
  if (!reqApi) return
  const text = v || ''
  void applyDisplayText(reqApi, text, 'req')
  clearHandles(reqMarkHandles)
  reqMarkHandles = applyMarks(reqApi, props.requestMarks, text)
})
watch(() => props.requestMarks, () => {
  if (!reqApi) return
  clearHandles(reqMarkHandles)
  reqMarkHandles = applyMarks(reqApi, props.requestMarks, props.request || '')
})
watch(() => props.response, (v) => {
  if (!respApi) return
  const text = v || ''
  void applyDisplayText(respApi, text, 'resp')
  clearHandles(respMarkHandles)
  respMarkHandles = applyMarks(respApi, props.responseMarks, text)
})
watch(() => props.responseMarks, () => {
  if (!respApi) return
  clearHandles(respMarkHandles)
  respMarkHandles = applyMarks(respApi, props.responseMarks, props.response || '')
})

/** pane 显示/尺寸变化（切 tab、切视图、分屏拖动、模块整体从 v-show 隐藏变为可见）→ 重排版。
 *  CodeMirror 在 display:none 容器里量不到尺寸，恢复可见后必须 refresh。 */
let paneRO: ResizeObserver | null = null

onMounted(async () => {
  if (reqTaRef.value) {
    reqApi = useHttpEditor(reqTaRef as any, { theme: 'default', readonly: true })
    await reqApi.createEditor()
    if (props.request) await applyDisplayText(reqApi, props.request, 'req')
    reqMarkHandles = applyMarks(reqApi, props.requestMarks, props.request || '')
  }
  if (respTaRef.value) {
    respApi = useHttpEditor(respTaRef as any, {
      theme: 'default',
      readonly: true,
      // 3.567：响应区**不再自己画右键菜单** —— 交给 useHttpEditor 的标准编辑菜单
      // （撤销/剪切/复制/粘贴/全选，只读 ⇒ 除复制/全选外自动置灰），
      // 领域动作「设为提取变量」通过 extras 追加在同一张菜单里（3.506 的能力不变）。
      editMenu: {
        extras: () => {
          if (!props.extractable) return []
          // ★ 在**菜单打开的那一刻**把选区定格：不能等到点击时才读 —— 右键期间若发生
          //   mouseup/光标变动，读到 null 会让"看着可用、点了没反应"。
          const sel = cmReadSel()
          return [{
            key: 'brute-extract',
            label: tt('Brute.Extract.FromSel'),
            disabled: !sel,
            iconSvg: ctxIconSvg('setvar'),
            action: () => {
              emit('resp-select', sel)
              emit('resp-extract', sel)
            },
          }]
        },
      },
    })
    await respApi.createEditor()
    if (props.response) await applyDisplayText(respApi, props.response, 'resp')
    respMarkHandles = applyMarks(respApi, props.responseMarks, props.response || '')

    // 「选中即提取」：鼠标抬起时把选区（响应全文字符偏移）上报给父级
    const wrap = respApi.getEditor()?.getWrapperElement()
    if (wrap && props.extractable) {
      wrap.addEventListener('mouseup', onTextSelect)
    }
  }
  if (typeof ResizeObserver !== 'undefined') {
    paneRO = new ResizeObserver(() => {
      reqApi?.updateHeight()
      respApi?.updateHeight()
    })
    if (reqPaneRef.value) paneRO.observe(reqPaneRef.value)
    if (respPaneRef.value) paneRO.observe(respPaneRef.value)
  }
})

onUnmounted(() => {
  try { paneRO?.disconnect() } catch { /* 忽略 */ }
  try { reqApi?.destroyEditor() } catch { /* 忽略 */ }
  try { respApi?.destroyEditor() } catch { /* 忽略 */ }
  reqApi = respApi = null
})

// ───────────────────────── 分屏比例拖动（与扫描URL startHorizontalDrag 同款） ─────────────────────────

function startHDrag(event: MouseEvent): void {
  const container = (event.target as HTMLElement).parentElement as HTMLElement
  if (!container) return
  const totalW = container.getBoundingClientRect().width - 5
  let lastX = event.clientX

  function onMove(e: MouseEvent): void {
    const delta = e.clientX - lastX
    lastX = e.clientX
    const leftEl = container.querySelector('.bpv-pane:first-child') as HTMLElement | null
    const rightEl = container.querySelector('.bpv-pane:last-child') as HTMLElement | null
    if (!leftEl || !rightEl) return
    const newLeftW = Math.max(150, Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta))
    leftEl.style.flex = `0 0 ${newLeftW}px`
    rightEl.style.flex = `0 0 ${totalW - newLeftW}px`
  }

  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }

  document.body.style.cursor = 'ew-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ───────────────────────── 响应文本区选中（选中即提取用，3.526 改从 CodeMirror 读） ─────────────────────────

/**
 * CodeMirror 当前非空选区 → **原文坐标**（含 `\r`）。
 * CodeMirror 把 \r\n 折叠成 \n，其 index 比原文偏移小（每个前置换行差 1）；
 * 父级拿 start/end 在 props.response 原文上切上下文生成锚定正则，必须映射回去（3.528）。
 */
function cmReadSel(): { start: number; end: number; text: string } | null {
  const cm = respApi?.getEditor()
  if (!cm || !cm.somethingSelected()) return null
  const raw = props.response || ''
  const maps = cmLineMaps(raw)
  const from = cm.getCursor('from')
  const to = cm.getCursor('to')
  const start = rawOffsetAt(maps, from.line, from.ch)
  const end = rawOffsetAt(maps, to.line, to.ch)
  if (end <= start) return null
  return { start, end, text: raw.slice(start, end) }
}

function onTextSelect() {
  if (!props.extractable) return
  emit('resp-select', cmReadSel())
}
</script>

<!-- 3.527：useHttpEditor 的 markText 语法高亮类（GET/POST 红底、JSON key 蓝、HTML 标签紫、
     Cookie/POST 参数…）颜色都在 HlightHttpEditor.css，重放/扫描URL 等组件均以 scoped+:deep() 引入；
     本组件换成 CodeMirror 后同样引入，报文高亮观感与「数据包重放」完全一致（缺它则类名打了没颜色） -->
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
<style src="@/components/css/BruteForce/BrutePacketView.css" scoped></style>
<style>
/* 关键字命中高亮（cm.markText 输出的 span 不带 scoped data 属性，必须非 scoped 才能命中） */
.bpv-mark { background: #ffe58f; color: #613400; border-radius: 2px; }
</style>
