<!--
  文件名: ReplaySSE.vue
  功能: SSE (Server-Sent Events) 事件流连接与接收子组件
  说明: 从 ReplayModule.vue 中拆分出来的 SSE 相关功能，
        包含 SSE 连接管理（GET/POST）、请求头配置（逐行/批量模式）、
        Body 配置、选项设置、事件流表格展示、原始内容弹窗、主动发送调试等。
-->
<template>
  <div class="sse-panel">

    <!-- ① 连接配置区：方法选择、URL、忽略证书、连接/断开、状态指示器 -->
    <div class="sse-config-area">
      <div class="sse-conn-bar">
        <!-- HTTP 方法选择（GET/POST） -->
        <span class="sse-method-select-wrap">
          <select v-model="activePacket.sseMethod"
                  class="sse-method-select"
                  :disabled="SSEConnState !== 'disconnected'"
                  @change="saveCurrentPacket">
            <option>GET</option>
            <option>POST</option>
          </select>
        </span>
        <!-- SSE URL 输入框 -->
        <input v-model="activePacket.SSEUrl"
               class="sse-url-input"
               placeholder="http://example.com/events"
               :disabled="SSEConnState !== 'disconnected'"
               @blur="saveCurrentPacket"/>
        <!-- 忽略 TLS 证书 -->
        <label class="ws-option-check" :title="$t('Replay.Field.IgnoreTls')">
          <input type="checkbox" v-model="activePacket.sseIgnoreCert" @change="saveCurrentPacket"/>
          {{ $t('common.ignoreCert') }}
        </label>
        <!-- 连接/断开按钮 -->
        <button v-if="SSEConnState === 'disconnected'"
                class="btn-ws-connect btn-sse-connect"
                @click="sseConnect">
          {{ $t('common.connect') }}
        </button>
        <button v-else-if="SSEConnState === 'connecting'"
                class="btn-ws-connecting" disabled>
          <span class="conn-dot-anim"></span> {{ $t('common.connectingDots') }}
        </button>
        <button v-else
                class="btn-ws-disconnect"
                @click="sseDisconnect">
          {{ $t('common.disconnect') }}
        </button>
        <!-- 连接状态指示器 -->
        <span class="ws-status-dot"
              :class="{ 'dot-connected': SSEConnState==='connected',
                        'dot-connecting': SSEConnState==='connecting',
                        'dot-disconnected': SSEConnState==='disconnected' }">
          {{ SSEConnState === 'connected' ? $t('common.connected')
                        : SSEConnState === 'connecting' ? $t('common.connecting') : $t('common.disconnected') }}
        </span>
      </div>

      <!-- 三个配置折叠面板 Tab：请求头 / Body / 选项 -->
      <div class="ws-collapse-tabs">
        <button class="ws-collapse-tab"
                :class="{ active: SSEConfigTab === 'headers' }"
                @click="SSEConfigTab = SSEConfigTab==='headers' ? '' : 'headers'">
          请求头 ({{ activePacket.sseHeaders?.length || 0 }})
        </button>
        <button class="ws-collapse-tab"
                :class="{ active: SSEConfigTab === 'body' }"
                @click="SSEConfigTab = SSEConfigTab==='body' ? '' : 'body'">
          Body{{ activePacket.sseSendText ? ' ●' : '' }}
        </button>
        <button class="ws-collapse-tab"
                :class="{ active: SSEConfigTab === 'options' }"
                @click="SSEConfigTab = SSEConfigTab==='options' ? '' : 'options'">
          {{ $t('Replay.Label.Options') }}
        </button>
      </div>

      <!-- 请求头面板：支持 KV 逐行 + 批量粘贴两种模式 -->
      <!-- 请求头面板：支持 KV 逐行 + 批量粘贴两种模式 -->
      <!-- 请求头面板：支持 KV 逐行 + 批量粘贴两种模式 -->
      <div v-if="SSEConfigTab === 'headers'" class="ws-headers-panel">

        <!-- ── 折叠控制栏（点击展开/收起内容区） ── -->
        <div class="ws-headers-collapse-bar" @click="sseHeadersCollapsed = !sseHeadersCollapsed">
          <svg
              class="ws-headers-collapse-arrow"
              :class="{ 'arrow-collapsed': sseHeadersCollapsed }"
              width="12" height="12" viewBox="0 0 24 24"
              fill="none" stroke="currentColor" stroke-width="2.5">
            <polyline points="6 9 12 15 18 9"/>
          </svg>
          <span class="ws-headers-collapse-label">
      {{ sseHeadersCollapsed ? $t('common.expandHeaderEditor') : $t('common.collapseHeaderEditor') }}
    </span>
          <span class="ws-headers-collapse-count">
      {{ (activePacket.sseHeaders || []).length }} 条
    </span>
          <!-- 关闭整个 Tab 的按钮保留在右侧 -->
          <button class="kv-mode-btn"
                  style="margin-left:8px;flex-shrink:0"
                  @click.stop="SSEConfigTab = ''">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none"
                 stroke="currentColor" stroke-width="2.5">
              <polyline points="18 15 12 9 6 15"/>
            </svg>
            {{ $t('common.close') }}
          </button>
        </div>

        <!-- ── 可折叠内容区（带最大高度 + 美化滚动条） ── -->
        <transition name="ws-headers-slide">
          <div v-show="!sseHeadersCollapsed" class="ws-headers-scroll-body">

            <!-- 模式切换按钮 -->
            <div style="display:flex;gap:4px;margin-bottom:8px;align-items:center">
              <button :class="['kv-mode-btn', sseHeadersMode==='kv' ? 'active' : '']"
                      @click="sseHeadersMode='kv'">{{ $t('common.editByLine') }}</button>
              <button :class="['kv-mode-btn', sseHeadersMode==='bulk' ? 'active' : '']"
                      @click="sseHeadersMode='bulk'; sseBulkHeadersText = (activePacket.sseHeaders||[]).map(h=>h.key+': '+h.value).join('\n')">
                {{ $t('common.batchPaste') }}
              </button>
              <span style="font-size:11px;color:#94a3b8;margin-left:6px">
          {{ sseHeadersMode==='bulk' ? $t('common.headerFormatHint') : '' }}
        </span>
            </div>

            <!-- KV 逐行模式 -->
            <div v-if="sseHeadersMode === 'kv'" class="kv-table">
              <div class="kv-header-row">
                <span class="kv-th" style="width:30px">{{ $t('common.enabled') }}</span>
                <span class="kv-th">Key</span>
                <span class="kv-th">Value</span>
                <span class="kv-th kv-th-action"></span>
              </div>
              <div v-for="(h, idx) in activePacket.sseHeaders" :key="idx" class="kv-row">
                <input type="checkbox" v-model="h.enabled" style="margin:0 6px"/>
                <input v-model="h.key"   class="kv-input" :placeholder="$t('Replay.Ph.HeaderName')"/>
                <input v-model="h.value" class="kv-input" :placeholder="$t('common.value')" @blur="saveCurrentPacket"/>
                <button class="kv-del-btn" @click="activePacket.sseHeaders.splice(idx,1)">✕</button>
              </div>
              <button class="kv-add-btn"
                      @click="activePacket.sseHeaders.push({key:'',value:'',enabled:true})">
                {{ $t('common.addHeader') }}
              </button>
            </div>

            <!-- 批量粘贴模式 -->
            <div v-else>
        <textarea v-model="sseBulkHeadersText"
                  class="sse-body-textarea"
                  style="height:100px;font-family:'JetBrains Mono',monospace;"
                  placeholder="直接粘贴多行请求头，例如：
Authorization: Bearer eyJhbGci...
Content-Type: application/json
X-Custom-Header: value"></textarea>
              <button class="kv-add-btn" style="margin-top:6px" @click="applyBulkHeaders">
                {{ $t('common.parseAndApply') }}
              </button>
            </div>

          </div>
        </transition>
      </div>
      <!-- POST Body 面板 -->
      <div v-if="SSEConfigTab === 'body'" class="sse-body-panel">
        <div class="sse-body-format-bar">
          <label v-for="f in ['none','json','form']" :key="f" class="ws-send-type-label">
            <input type="radio" v-model="activePacket.sseBodyFormat" :value="f"
                   @change="saveCurrentPacket"/>
            {{ f === 'none' ? 'Raw' : f.toUpperCase() }}
          </label>
        </div>
        <textarea v-model="activePacket.sseSendText"
                  class="sse-body-textarea"
                  :placeholder="activePacket.sseBodyFormat === 'json'
                    ? '{\n  &quot;key&quot;: &quot;value&quot;\n}'
                    : activePacket.sseBodyFormat === 'form'
                    ? 'key=value&key2=value2'
                    : $t('Replay.Ph.RequestBody')"
                  spellcheck="false"
                  @blur="saveCurrentPacket"/>
        <div class="sse-body-footer">
          <span class="ws-send-hint-small">{{ $t('Replay.Hint.SseBody') }}</span>
        </div>
      </div>

      <!-- 选项面板 -->
      <div v-if="SSEConfigTab === 'options'" class="sse-options-panel">
        <label class="ws-option-check">
          <input type="checkbox" v-model="activePacket.sseAutoReconnect" @change="saveCurrentPacket"/>
          {{ $t('Replay.Label.AutoReconnect') }}
        </label>
        <label class="ws-option-check">
          <input type="checkbox" v-model="activePacket.sseJsonDecode" @change="saveCurrentPacket"/>
          {{ $t('common.jsonAutoBeautify') }}
        </label>
        <label class="ws-option-check">
          <input type="checkbox" v-model="activePacket.sseShowRaw" @change="saveCurrentPacket"/>
          {{ $t('Replay.Field.ShowRawSseFrame') }}
        </label>
      </div>
    </div>

    <!-- ② 事件流：工具栏固定在外层，滚动区单独 -->
    <div class="sse-events-container">
      <!-- 固定工具栏 -->
      <div class="ws-msg-toolbar sse-fixed-toolbar">
        <button class="ws-toolbar-btn"
                :class="{ active: SSEPaused }"
                @click="SSEPaused = !SSEPaused">
          <svg v-if="!SSEPaused" width="11" height="11" viewBox="0 0 24 24" fill="currentColor">
            <rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/>
          </svg>
          <svg v-else width="11" height="11" viewBox="0 0 24 24" fill="currentColor">
            <polygon points="5 3 19 12 5 21 5 3"/>
          </svg>
          {{ SSEPaused ? $t('common.continue') : $t('ai.workflow.status.paused') }}
        </button>
        <button class="ws-toolbar-btn" @click="clearSseEvents">
          <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="3 6 5 6 21 6"/>
            <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
          </svg>
          {{ $t('common.clear') }}
        </button>
        <label class="ws-option-check" style="margin-left:4px">
          <input type="checkbox" v-model="sseAutoScroll"/>
          {{ $t('common.autoScroll') }}
        </label>
        <span class="ws-msg-count">{{ activePacket.sseEvents.length }} 条事件</span>
        <!-- 搜索框 -->
        <div class="ws-inline-search">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input v-model="SSEMsgSearch" :placeholder="$t('Replay.Ph.SearchEvents')" class="ws-search-input"/>
          <button v-if="SSEMsgSearch" class="ws-search-clear" @click="SSEMsgSearch=''">✕</button>
        </div>
      </div>

      <!-- 可滚动事件列表区 -->
      <div class="sse-events-wrap" ref="sseMsgWrapRef">
        <!-- 空状态示例 -->
        <div v-if="activePacket.sseEvents.length === 0" class="ws-demo-hint">

        </div>

        <!-- 真实事件表格 -->
        <table class="sse-table" v-else>
          <thead><tr>
            <th class="sse-th sse-col-idx">#</th>
            <th class="sse-th sse-col-ts">{{ $t('common.time') }}</th>
            <th class="sse-th sse-col-event">event</th>
            <th class="sse-th sse-col-data">data</th>
            <th class="sse-th sse-col-size">{{ $t('ScanLog.Field.Size') }}</th>
          </tr></thead>
          <tbody>
          <tr v-if="hasEarlierSse" class="sse-list-trimmed-row">
            <td colspan="5" class="sse-list-more">
              <button class="ws-load-earlier" @click.stop="sseRenderLimit += SSE_PAGE_SIZE">
                {{ $t('Replay.Action.LoadEarlier') }}（{{ filteredSseEvents.length - displayedSseEvents.length }}）
              </button>
            </td>
          </tr>
          <tr v-for="(ev, idx) in displayedSseEvents"
              :key="ev.id"
              class="sse-tr"
              :class="{
                'sse-tr-binary':   !!ev.rawBase64,
                'sse-tr-selected': sseRawDetailMsg?.id === ev.id,
                'sse-tr-sent':     ev.event === 'sent'
              }"
              @click="sseRawDetailMsg = sseRawDetailMsg?.id === ev.id ? null : ev">
            <td class="sse-td sse-col-idx">{{ Number(idx) + 1 }}</td>
            <td class="sse-td sse-col-ts">{{ ev.ts }}</td>
            <td class="sse-td sse-col-event">
              <span class="sse-event-badge"
                    :style="ev.event==='message' ? {}
                           : ev.event==='error'   ? {background:'#fee2e2',color:'#dc2626'}
                           : ev.event==='sent'    ? {background:'#dbeafe',color:'#1d4ed8'}
                           : ev.event==='sys'     ? {background:'#f1f5f9',color:'#64748b'}
                           : {background:'#dbeafe',color:'#1d4ed8'}">
                {{ ev.event || 'message' }}
              </span>
            </td>
            <td class="sse-td sse-col-data">
              <span v-if="ev.rawBase64" class="sse-binary-hint">
                [Binary {{ base64ByteLen(ev.rawBase64) }} B]
                <button class="ws-hex-expand-btn" @click.stop="openSseBinaryModal(ev)">Hex</button>
              </span>
              <!-- 小事件直接高亮；大事件折叠，展开后用虚拟滚动看完整内容（不截断） -->
              <span v-else-if="isSmallSseEvent(ev)" class="sse-data-text" v-html="renderSseData(ev)"></span>
              <div v-else class="sse-large-data">
                <div class="sse-large-head">
                  <span>{{ ssEventSize(ev) }}</span>
                  <button class="ws-hex-expand-btn" @click.stop="toggleSseFull(ev.id)">
                    {{ expandedSseEventId === ev.id ? $t('common.close') : $t('Legal.ViewFull') }}
                  </button>
                </div>
                <div v-if="expandedSseEventId === ev.id" class="sse-fullview">
                  <VirtualPacketViewer :text="String(ev.data || '')" language="text/plain" />
                </div>
              </div>
            </td>
            <td class="sse-td sse-col-size">{{ ssEventSize(ev) }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ③ 主动发送区（向同一端点 POST 发送调试消息） -->

    <div class="ws-bottom-combined-panel" :style="{ height: bottomPanelHeight + 'px' }">
      <div class="panel-resizer" @mousedown="startResizing"></div>
      <div class="ws-bottom-tabs">
        <button :class="{ active: sseBottomTab === 'send' }" @click="sseBottomTab = 'send'">
          {{ $t('Replay.Action.SendDebug') }}
        </button>
        <button :class="{ active: sseBottomTab === 'detail' }" @click="sseBottomTab = 'detail'">
          {{ $t('Replay.Label.MessageDetail') }}<span v-if="sseRawDetailMsg" class="tab-dot"></span>
        </button>
      </div>

      <div class="ws-bottom-content">
        <div v-show="sseBottomTab === 'send'" class="ws-send-area sse-send-area">
          <div class="ws-send-toolbar">
            <span class="hint">{{ $t('Replay.Hint.SsePost') }}</span>
          </div>
          <textarea v-model="sseSendInput" class="ws-send-input" :placeholder="$t('Replay.Ph.CtrlEnterSend')" />
          <span class="ws-send-hint-small">{{ $t('Replay.Hint.SendWithCurrentHeaders') }}</span>
          <div class="ws-send-footer">
            <button class="btn-send" @click="sseSendMessage">{{ $t('ai.chat.send') }}</button>
          </div>
        </div>

        <div v-show="sseBottomTab === 'detail'" class="sse-detail-view">
          <div v-if="sseRawDetailMsg" class="sse-detail-container">
            <div class="detail-toolbar">
              <span class="detail-info">Event: {{ sseRawDetailMsg.event || 'message' }}</span>
              <button class="btn-icon-sm" @click="copySseEvent(sseRawDetailMsg)" :title="$t('AiAgent.Page.CopyContent')">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
              </button>
            </div>

            <div class="editor-inner" style="flex: 1; position: relative;">
              <textarea ref="detailTextareaRef"></textarea>
            </div>
          </div>

          <div v-else class="sse-empty-state">
            {{ $t('Replay.Empty.ClickMessage') }}
          </div>
        </div>
      </div>
    </div>


  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
/**
 * ReplaySSE.vue - SSE (Server-Sent Events) 事件流子组件
 *
 * 职责：
 *   - SSE 连接管理（fetch + ReadableStream，支持 GET/POST）
 *   - 请求头配置（逐行KV / 批量粘贴）
 *   - POST Body 配置
 *   - 选项设置（自动重连、JSON美化、显示原始帧）
 *   - 事件流表格展示（支持二进制、搜索过滤、原始内容弹窗）
 *   - 主动发送调试消息
 *
 * 父组件通过 props 传入共享数据，通过 emit 通知状态变更。
 */
import { ref, computed, reactive, nextTick, onBeforeUnmount, watch } from 'vue'
// 1. 引入高亮插件
import { useHttpEditor as _useHttpEditor } from '@/components/js/useHttpEditor'
import VirtualPacketViewer from '@/components/common/VirtualPacketViewer.vue'
import { parseBulkHeaders } from '@/components/js/tools'
import { pageEncoding } from '@/components/js/utils/pageEncoding'
// 2. 注册指令 (如果插件返回的是指令配置)
const vHttpEditor = _useHttpEditor

// ============================================================================
// SSE 流式解码（2026-11-11）
// ============================================================================
// 旧实现每个 chunk 都 `new TextDecoder()`（默认 UTF-8）：
//   ① 忽略「设置 > 基础设置 > 页面编码」；
//   ② 多字节字符被 chunk 边界切开时，两半分别解码 → 乱码/替换符。
// 这里按连接 id 持有流式 TextDecoder（stream:true 保留半个字符到下一 chunk），
// 编码取全局 pageEncoding（Auto → UTF-8，SSE 规范默认 UTF-8）。
const sseTextDecoders = new Map<string, TextDecoder>()
function sseDecoderLabel(): string {
  const pe = String(pageEncoding.value || '').trim()
  return (!pe || /^auto$/i.test(pe)) ? 'utf-8' : pe
}
function decodeSseChunk(id: string, bytes: Uint8Array): string {
  let decoder = sseTextDecoders.get(id)
  if (!decoder) {
    try {
      decoder = new TextDecoder(sseDecoderLabel(), { fatal: false })
    } catch {
      decoder = new TextDecoder('utf-8', { fatal: false })
    }
    sseTextDecoders.set(id, decoder)
  }
  return decoder.decode(bytes, { stream: true })
}
watch(pageEncoding, () => sseTextDecoders.clear()) // 下个 chunk 起用新编码
onBeforeUnmount(() => sseTextDecoders.clear())

// ── 组件属性（从父组件 ReplayModule 传入） ──
const props = defineProps({
  /** 当前活动的数据包对象 */
  activePacket:   { type: Object as any, default: null },
  /** 当前活动的数据包 ID */
  activePacketId: { type: String,  default: null },
  /** 全局必要配置信息 */
  GConfig:        { type: Object as any, default: () => ({}) },
})

// ── 组件事件 ──
const emit = defineEmits([
  'save-current-packet',  // 通知父组件保存当前数据包
  'save-all',             // 通知父组件保存所有数据
])

// ── SSE UI 状态 ──
const SSEConfigTab      = ref<string>('')               // 当前展开的配置面板
const SSEPaused         = ref<boolean>(false)            // 是否暂停接收事件
const SSEMsgSearch      = ref<string>('')               // 事件搜索关键字
const SSESelectedEvent  = ref<any>(null)             // 选中的事件（已废弃，保留兼容）
const sseHeadersMode    = ref<string>('kv')             // 请求头输入模式：'kv' | 'bulk'
const sseBulkHeadersText = ref<string>('')              // 批量粘贴的请求头原始文本
const sseSendInput      = ref<string>('')               // SSE 主动发送内容
const sseRawDetailMsg   = ref<any>(null)             // 当前查看原始内容的 SSE 事件
const sseAutoScroll     = ref<boolean>(true)             // SSE 自动滚动开关
const sseMsgWrapRef     = ref<any>(null)             // 事件列表容器引用
const sseHeadersCollapsed = ref<boolean>(false)          // 请求头内容区折叠状态 ← 新增


//sse连接池
const _ssePool = new Map<string, any>()
// 每个 packet 独立维护连接状态
const _sseStateMap = reactive<any>({})   // { [packetId]: 'disconnected'|'connecting'|'connected' }

// ── 内部实例 ──
let _sseAbortCtrl: any = null   // fetch AbortController

// 2. 定义详情与发送区的 Tab 状态
const sseBottomTab = ref<string>('send') // 'send' 为发送区, 'detail' 为详情区

const bottomPanelHeight = ref<number>(200) // 初始高度
const activeBottomTab = ref<string>('send') // 默认显示发送
const bottomHeight = ref<number>(200)       // 默认高度

// 引用 DOM
const detailTextareaRef = ref<any>(null)
// 存储编辑器 API 实例
let detailEditorApi: any = null

// ── 计算属性 ──

/** 过滤 SSE 事件列表（按搜索词匹配 data / event 字段） */
const filteredSseEvents = computed<any>(() => {
  const pkt: any = props.activePacket
  if (!pkt || pkt.packetType !== 'sse') return []
  if (!SSEMsgSearch.value) return pkt.sseEvents
  const q: string = SSEMsgSearch.value.toLowerCase()
  return pkt.sseEvents.filter((ev: any) =>
      (ev.data || '').toLowerCase().includes(q) ||
      (ev.event || '').toLowerCase().includes(q)
  )
})

// 2026-10-21 性能护栏（不截断内容）：默认显示最近 500 条，可继续加载更早；
// 单条 <=64KB 内联高亮，大事件折叠后用 VirtualPacketViewer 只渲染可视行。
const SSE_PAGE_SIZE = 500
const INLINE_RENDER_MAX = 64 * 1024
const sseRenderLimit = ref(SSE_PAGE_SIZE)
const expandedSseEventId = ref<any>(null)
const displayedSseEvents = computed<any[]>(() => {
  const list = filteredSseEvents.value
  return list.length > sseRenderLimit.value ? list.slice(-sseRenderLimit.value) : list
})
const hasEarlierSse = computed<boolean>(() => displayedSseEvents.value.length < filteredSseEvents.value.length)
function isSmallSseEvent(ev: any): boolean {
  return String(ev?.data ?? '').length <= INLINE_RENDER_MAX
}
function toggleSseFull(id: any): void {
  expandedSseEventId.value = expandedSseEventId.value === id ? null : id
}

// ── 保存代理函数 ──
const SSEConnState = computed<any>({
  get() {
    return _sseStateMap[props.activePacketId as any] ?? 'disconnected'
  },
  set(val: any) {
    if (props.activePacketId) {
      _sseStateMap[props.activePacketId as any] = val
    }
  }
})

// ── 工具：生成连接 id ─────────────────────────────────────────
function _newSseId(): string {
  return 'sse-' + Date.now() + '-' + Math.random().toString(36).slice(2)
}
/** 获取指定 packet 的连接状态（响应式读不到，用 Map 存原始值） */
function _getPoolItem(packetId: any) {
  return _ssePool.get(packetId) ?? null
}

/** 判断指定 packet 当前是否有活跃连接 */
function _isPoolConnected(packetId: any) {
  return _ssePool.has(packetId)
}

/**
 * 初始化详情编辑器
 */
async function initDetailEditor() {
  if (!detailTextareaRef.value) return

  // 参考 HTTP 组件的配置：自动换行、只读
  const ed: any = _useHttpEditor(detailTextareaRef, {
    lineWrapping: true,
    readonly: true, // SSE 详情通常是只读的
    mode: 'application/json' // 默认设为 JSON 模式
  })

  await ed.createEditor()
  detailEditorApi = ed
}

/** 通知父组件保存当前数据包 */
function saveCurrentPacket() { emit('save-current-packet') }

//鼠标拖拽逻辑
function startResizing(e: MouseEvent) {
  const startY: number = e.clientY
  const startHeight: number = bottomPanelHeight.value

  const onMouseMove = (moveEvent: MouseEvent) => {
    const delta: number = startY - moveEvent.clientY
    bottomPanelHeight.value = Math.max(100, Math.min(600, startHeight + delta))
  }

  const onMouseUp = () => {
    document.removeEventListener('mousemove', onMouseMove)
    document.removeEventListener('mouseup', onMouseUp)
  }

  document.addEventListener('mousemove', onMouseMove)
  document.addEventListener('mouseup', onMouseUp)
}

// 提供一个格式化函数，确保传给高亮器的是美化后的文本
function formatSseDetail(ev: any) {
  if (!ev || !ev.data) return ''
  let text: string = ev.data
  try {
    // 强制美化 JSON
    const parsed: any = JSON.parse(text)
    return JSON.stringify(parsed, null, 2)
  } catch (e: any) {
    return text // 非 JSON 则原样输出
  }
}

// ══════════════════════════════════════════
// SSE 连接（使用 fetch + ReadableStream，支持自定义 Header 和 POST）
// ══════════════════════════════════════════
/** 建立 SSE 连接（通过主进程，支持代理 + 忽略证书） */
async function sseConnect(): Promise<void> {
  const pkt: any      = props.activePacket
  const packetId: string | null = props.activePacketId
  if (!pkt || !packetId) return
  if (SSEConnState.value !== 'disconnected') return

  SSEConnState.value = 'connecting'
  const id: string = _newSseId()

  // 写入连接池（timer 先占位）
  _ssePool.set(packetId, { connId: id, autoReconnectTimer: null })

  // ── 构造请求头 ────────────────────────────────────────────
  const headers: Record<string, any> = {}
  ;(pkt.sseHeaders || []).filter((h: any) => h.enabled && h.key).forEach((h: any) => {
    headers[h.key] = h.value
  })

  let body: any
  if ((pkt.sseMethod || 'GET') === 'POST' && pkt.sseSendText) {
    body = pkt.sseSendText
    if (pkt.sseBodyFormat === 'json') {
      headers['Content-Type'] = 'application/json'
    } else if (pkt.sseBodyFormat === 'form') {
      headers['Content-Type'] = 'application/x-www-form-urlencoded'
    }
  }

  let buffer: string = ''

  // ── data ─────────────────────────────────────────────────
  window.api?.onSseData(id, (base64Chunk: string) => {
    // 确认连接池里这个 packetId 对应的还是当前 connId（防止重连串台）
    if (_ssePool.get(packetId)?.connId !== id) return
    if (SSEPaused.value && props.activePacketId === packetId) return

    const bytes: Uint8Array = Uint8Array.from(atob(base64Chunk), (c: string) => c.charCodeAt(0))

    const isLikelyBinary: boolean = !bytes.every((b: number) =>
        b === 0x09 || b === 0x0A || b === 0x0D || (b >= 0x20 && b <= 0x7E) || b >= 0x80
    )

    if (isLikelyBinary) {
      pkt.sseEvents.push({
        id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(),
        event: 'binary', data: '', rawBase64: base64Chunk,
      })
      if (props.activePacketId === packetId) _scrollSseToBottom()
      return
    }

    buffer += decodeSseChunk(id, bytes)
    const blocks: string[] = buffer.split(/\n\n/)
    buffer = blocks.pop() ?? ''

    for (const block of blocks) {
      if (!block.trim()) continue
      const ev: any = {
        id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(),
        event: 'message', data: '', rawBase64: '',
      }
      for (const line of block.split('\n')) {
        if      (line.startsWith('event:')) ev.event = line.slice(6).trim()
        else if (line.startsWith('data:'))  ev.data += (ev.data ? '\n' : '') + line.slice(5).trim()
        else if (line.startsWith('id:'))    ev.sseId = line.slice(3).trim()
        else if (line.startsWith(':'))      ev.comment = line.slice(1).trim()
      }
      if (ev.data || ev.rawBase64) {
        pkt.sseEvents.push(ev)
        if (props.activePacketId === packetId) _scrollSseToBottom()
        saveCurrentPacket()
      }
    }
  })

  // ── end ───────────────────────────────────────────────────
  window.api?.onSseEnd(id, () => {
    if (_ssePool.get(packetId)?.connId !== id) return

    _sseStateMap[packetId] = 'disconnected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Status.ConnectionClosed'))
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)

    if (pkt.sseAutoReconnect) {
      _pushSseSysEventTo(pkt, packetId, t('Replay.Status.Reconnecting'))
      const timer: any = setTimeout(() => {
        // 切回去再重连（activePacket 可能已切走，但 pkt 引用还在）
        _ssePool.delete(packetId)   // 清除旧条目，让 sseConnect 可以进入
        _sseStateMap[packetId] = 'disconnected'
        // 只有当前正在查看该 packet 时才自动重连视图；
        // 但无论如何都重建连接
        _sseConnectForPacket(pkt, packetId)
      }, 3000)
      // 暂存 timer（此时 pool 已 delete，重新 set）
      _ssePool.set(packetId, { connId: null, autoReconnectTimer: timer })
    }
  })

  // ── error ─────────────────────────────────────────────────
  window.api?.onSseError(id, (msg: string) => {
    if (_ssePool.get(packetId)?.connId !== id) return
    _pushSseSysEventTo(pkt, packetId, t('Replay.Alert.ConnectionErrorColon') + msg)
    _sseStateMap[packetId] = 'disconnected'
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)
  })

  // ── 发起连接 ──────────────────────────────────────────────
  const result: any = await window.api?.sseConnect({
    id,
    url               : pkt.SSEUrl,
    method            : pkt.sseMethod || 'GET',
    headers,
    body,
    rejectUnauthorized: !pkt.sseIgnoreCert,
    proxyUrl          : props.GConfig.proxyUrl || '',
  })

  if (result.success) {
    _sseStateMap[packetId] = 'connected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Status.SseConnected'))
  } else {
    _sseStateMap[packetId] = 'disconnected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Alert.ConnectionFailedColon') + result.message)
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)
  }
}


// 自动重连时直接传入 pkt / packetId，不依赖当前视图的 props
async function _sseConnectForPacket(pkt: any, packetId: string) {
  // 临时把 activePacketId 的状态写好，再调用 sseConnect 逻辑
  // 最简单的做法：把逻辑内联（sseConnect 本身读 props，重连时 props 可能已变）
  // 所以这里直接重复核心逻辑，packetId / pkt 由参数传入

  if (_ssePool.has(packetId) && _ssePool.get(packetId).connId) return // 已有连接

  _sseStateMap[packetId] = 'connecting'
  const id: string = _newSseId()
  _ssePool.set(packetId, { connId: id, autoReconnectTimer: null })

  const headers: Record<string, any> = {}
  ;(pkt.sseHeaders || []).filter((h: any) => h.enabled && h.key).forEach((h: any) => {
    headers[h.key] = h.value
  })

  let body: any
  if ((pkt.sseMethod || 'GET') === 'POST' && pkt.sseSendText) {
    body = pkt.sseSendText
    if (pkt.sseBodyFormat === 'json')       headers['Content-Type'] = 'application/json'
    else if (pkt.sseBodyFormat === 'form')  headers['Content-Type'] = 'application/x-www-form-urlencoded'
  }

  let buffer: string = ''

  window.api?.onSseData(id, (base64Chunk: string) => {
    if (_ssePool.get(packetId)?.connId !== id) return
    const bytes: Uint8Array = Uint8Array.from(atob(base64Chunk), (c: string) => c.charCodeAt(0))
    const isLikelyBinary: boolean = !bytes.every((b: number) =>
        b === 0x09 || b === 0x0A || b === 0x0D || (b >= 0x20 && b <= 0x7E) || b >= 0x80
    )
    if (isLikelyBinary) {
      pkt.sseEvents.push({ id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(), event: 'binary', data: '', rawBase64: base64Chunk })
      if (props.activePacketId === packetId) _scrollSseToBottom()
      return
    }
    buffer += decodeSseChunk(id, bytes)
    const blocks: string[] = buffer.split(/\n\n/)
    buffer = blocks.pop() ?? ''
    for (const block of blocks) {
      if (!block.trim()) continue
      const ev: any = { id: Date.now() + Math.random(), ts: new Date().toLocaleTimeString(), event: 'message', data: '', rawBase64: '' }
      for (const line of block.split('\n')) {
        if      (line.startsWith('event:')) ev.event = line.slice(6).trim()
        else if (line.startsWith('data:'))  ev.data += (ev.data ? '\n' : '') + line.slice(5).trim()
        else if (line.startsWith('id:'))    ev.sseId = line.slice(3).trim()
        else if (line.startsWith(':'))      ev.comment = line.slice(1).trim()
      }
      if (ev.data || ev.rawBase64) {
        pkt.sseEvents.push(ev)
        if (props.activePacketId === packetId) _scrollSseToBottom()
        saveCurrentPacket()
      }
    }
  })

  window.api?.onSseEnd(id, () => {
    if (_ssePool.get(packetId)?.connId !== id) return
    _sseStateMap[packetId] = 'disconnected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Status.ConnectionClosed'))
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)
    if (pkt.sseAutoReconnect) {
      _pushSseSysEventTo(pkt, packetId, t('Replay.Status.Reconnecting'))
      const timer: any = setTimeout(() => {
        _ssePool.delete(packetId)
        _sseStateMap[packetId] = 'disconnected'
        _sseConnectForPacket(pkt, packetId)
      }, 3000)
      _ssePool.set(packetId, { connId: null, autoReconnectTimer: timer })
    }
  })

  window.api?.onSseError(id, (msg: string) => {
    if (_ssePool.get(packetId)?.connId !== id) return
    _pushSseSysEventTo(pkt, packetId, t('Replay.Alert.ConnectionErrorColon') + msg)
    _sseStateMap[packetId] = 'disconnected'
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)
  })

  const result: any = await window.api?.sseConnect({ id, url: pkt.SSEUrl, method: pkt.sseMethod || 'GET', headers, body, rejectUnauthorized: !pkt.sseIgnoreCert, proxyUrl: pkt.sseProxyUrl || '' })
  if (result.success) {
    _sseStateMap[packetId] = 'connected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Status.SseConnected'))
  } else {
    _sseStateMap[packetId] = 'disconnected'
    _pushSseSysEventTo(pkt, packetId, t('Replay.Alert.ConnectionFailedColon') + result.message)
    window.api?.removeSseListeners(id)
    _ssePool.delete(packetId)
  }
}


/** 断开 SSE 连接 */
/** 断开当前视图对应的 SSE 连接 */
function sseDisconnect(): void {
  const packetId: string | null = props.activePacketId
  if (!packetId) return

  const item: any = _ssePool.get(packetId)
  if (item) {
    clearTimeout(item.autoReconnectTimer)
    if (item.connId) {
      window.api?.sseDisconnectMain(item.connId)
      window.api?.removeSseListeners(item.connId)
    }
    _ssePool.delete(packetId)
  }
  _sseStateMap[packetId] = 'disconnected'
}


/** 推送系统事件到事件列表 */
function _pushSseSysEventTo(pkt: any, packetId: string | null, msg: string): void {
  if (!pkt) return
  pkt.sseEvents.push({
    id: Date.now(), ts: new Date().toLocaleTimeString(),
    event: 'sys', data: msg, rawBase64: '',
  })
  // 只有当前正在看这个 packet 才滚动
  if (props.activePacketId === packetId) _scrollSseToBottom()
}

/** 如果启用了自动滚动，将事件列表滚动到底部 */
function _scrollSseToBottom(): void {
  if (!sseAutoScroll.value) return
  nextTick(() => {
    if (sseMsgWrapRef.value) sseMsgWrapRef.value.scrollTop = sseMsgWrapRef.value.scrollHeight
  })
}

/** 清空所有 SSE 事件 */
function clearSseEvents(): void {
  const pkt: any = props.activePacket; if (pkt) pkt.sseEvents = []
  SSESelectedEvent.value = null
}

/** 复制 SSE 事件内容到剪贴板 */
function copySseEvent(ev: any): void {
  navigator.clipboard.writeText(ev.data || '')
}

// ── 请求头批量操作 ──

/** 应用批量粘贴的请求头 */
function applyBulkHeaders(): void {
  const pkt: any = props.activePacket; if (!pkt) return
  pkt.sseHeaders = parseBulkHeaders(sseBulkHeadersText.value)
  sseHeadersMode.value = 'kv'
  saveCurrentPacket()
}

// ── 主动发送调试消息 ──

/**
 * SSE 主动发送消息（通过独立 POST 请求调试）
 * SSE 协议本身是服务器→客户端单向推送，
 * 此功能是向同一 URL 发一个单独的 POST，用于触发服务端事件
 */
async function sseSendMessage(): Promise<void> {
  const pkt: any = props.activePacket
  if (!sseSendInput.value.trim()) return

  const headers: Record<string, any> = {}
  ;(pkt.sseHeaders || []).filter((h: any) => h.enabled && h.key).forEach((h: any) => {
    headers[h.key] = h.value
  })
  if (!headers['Content-Type']) headers['Content-Type'] = 'application/json'

  try {
    await fetch(pkt.SSEUrl, {
      method: 'POST',
      headers,
      body: sseSendInput.value.trim(),
    })
    pkt.sseEvents.push({
      id:       Date.now() + Math.random(),
      ts:       new Date().toLocaleTimeString(),
      event:    'sent',
      data:     sseSendInput.value.trim(),
      rawBase64:'',
    })
    sseSendInput.value = ''
    _scrollSseToBottom()
    saveCurrentPacket()
  } catch(e: any) {
    pushSseSysEvent(t('Replay.Alert.SendFailedColon') + e.message)
  }
}

// 保留一个便捷版供模板里其他地方调用（如 clearSseEvents 附近不需要改）
function pushSseSysEvent(msg: string): void {
  _pushSseSysEventTo(props.activePacket, props.activePacketId, msg)
}

// ── 事件渲染与工具函数 ──

/** 渲染 SSE 事件数据（JSON美化 + 搜索高亮；本函数只处理 <=64KB 内联事件） */
function renderSseData(ev: any, fullFormat: boolean = false): string {
  if (ev.event === 'sys') return `<span style="color:#94a3b8;font-style:italic">${escapeHtml(ev.data)}</span>`
  let text: string = ev.data || ''
  const useJson = props.activePacket?.sseJsonDecode
  if (useJson || fullFormat) {
    try {
      const parsed: any = JSON.parse(text)
      text = JSON.stringify(parsed, fullFormat ? null : undefined, fullFormat ? 2 : undefined)
    } catch {}
  }
  return highlightSearchInText(text, SSEMsgSearch.value)
}

/** SSE 事件大小计算 */
function ssEventSize(ev: any): string {
  if (ev.rawBase64) return base64ByteLen(ev.rawBase64) + ' B'
  const s: string = String(ev.data ?? '')
  const bytes = s.length > INLINE_RENDER_MAX ? s.length : new TextEncoder().encode(s).length
  return bytes + ' B'
}

/** Base64 字节长度估算（不 replace 整段，避免大事件额外复制） */
function base64ByteLen(b64: string): number {
  if (!b64) return 0
  if (b64.length > 65536 && b64.indexOf('\n') === -1 && b64.indexOf('\r') === -1) {
    const pad = b64.endsWith('==') ? 2 : (b64.endsWith('=') ? 1 : 0)
    return Math.max(0, Math.floor(b64.length * 3 / 4) - pad)
  }
  let chars = 0, pad = 0
  for (let i = 0; i < b64.length; i++) {
    const c = b64.charCodeAt(i)
    if (c === 10 || c === 13 || c === 32 || c === 9) continue
    if (c === 61) pad++
    chars++
  }
  return Math.max(0, Math.floor(chars * 3 / 4) - pad)
}

/** 打开二进制 Hex 查看弹窗（SSE） */
function openSseBinaryModal(ev: any): void {
  // 直接在弹窗中展示原始内容
  sseRawDetailMsg.value = ev
}

// ── 通用工具函数 ──

/** HTML 转义 */
function escapeHtml(str: string): string {
  return (str || '')
      .replace(/&/g,'&amp;').replace(/</g,'&lt;')
      .replace(/>/g,'&gt;').replace(/"/g,'&quot;')
}

/** 支持自定义搜索词的高亮函数 */
function highlightSearchInText(text: string, query: string): string {
  const escaped: string = escapeHtml(text)
  if (!query) return escaped
  const q: string = query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return escaped.replace(new RegExp(q, 'gi'), m => `<mark class="search-hl">${m}</mark>`)
}

/**
 * 从父组件批量设置当前 packet 的配置
 *
 * @param {Object}  config
 * @param {string}  [config.SSEUrl]            - SSE 请求地址
 * @param {string}  [config.sseMethod]         - 请求方法 'GET' | 'POST'
 * @param {string}  [config.headers]           - 多行请求头文本，格式 "Key: Value\nKey2: Value2"
 * @param {string}  [config.sseSendText]       - POST Body 内容
 * @param {string}  [config.sseBodyFormat]     - Body 格式 'none' | 'json' | 'form'
 * @param {string}  [config.sendInput]         - 发送调试区的文本内容
 * @param {boolean} [config.sseAutoScroll]     - 是否自动滚动
 * @param {boolean} [config.sseAutoReconnect]  - 断线自动重连
 * @param {boolean} [config.sseJsonDecode]     - JSON 自动美化
 * @param {boolean} [config.sseShowRaw]        - 显示原始 SSE 帧
 * @param {boolean} [config.sseIgnoreCert]     - 忽略 TLS 证书
 * @param {Object}  [targetPkt]                - 明确指定要写入的 packet，不传则用当前 activePacket
 */
function applyConfig(config: any = {}, targetPkt: any = null): void {
  const pkt: any = targetPkt ?? props.activePacket
  if (!pkt) return

  if (config.SSEUrl !== undefined)
    pkt.SSEUrl = config.SSEUrl

  if (config.sseMethod !== undefined)
    pkt.sseMethod = config.sseMethod

  if (config.sseIgnoreCert !== undefined)
    pkt.sseIgnoreCert = config.sseIgnoreCert

  if (config.headers !== undefined) {
    if (!Array.isArray(pkt.sseHeaders)) pkt.sseHeaders = []
    const parsed: any = parseBulkHeaders(config.headers)
    pkt.sseHeaders.splice(0, pkt.sseHeaders.length, ...parsed)
    sseBulkHeadersText.value = config.headers   // 同步批量文本框
    sseHeadersMode.value = 'kv'
  }

  if (config.sseSendText !== undefined)
    pkt.sseSendText = config.sseSendText

  if (config.sseBodyFormat !== undefined)
    pkt.sseBodyFormat = config.sseBodyFormat

  if (config.sendInput !== undefined)
    sseSendInput.value = config.sendInput

  if (config.sseAutoScroll !== undefined)
    sseAutoScroll.value = config.sseAutoScroll

  if (config.sseAutoReconnect !== undefined)
    pkt.sseAutoReconnect = config.sseAutoReconnect

  if (config.sseJsonDecode !== undefined)
    pkt.sseJsonDecode = config.sseJsonDecode

  if (config.sseShowRaw !== undefined)
    pkt.sseShowRaw = config.sseShowRaw

  saveCurrentPacket()
}

// 4. 获取高亮组件内容 (假设 _useHttpEditor 是一个返回组件或指令的工具)
// 如果它是指令，在模板中使用 v-highlight；如果是组件，确保已注册。
// 这里我们处理渲染逻辑：
function getHighlitContent(ev: any): string {
  if (!ev) return ''
  let text: string = ev.data || ''
  try {
    // 尝试格式化 JSON
    const parsed: any = JSON.parse(text)
    text = JSON.stringify(parsed, null, 2)
  } catch (e: any) {}
  return text
}

// 高度拉伸逻辑
function initResize(e: MouseEvent): void {
  const startY: number = e.clientY
  const startHeight: number = bottomHeight.value

  const onMouseMove = (moveEvent: MouseEvent) => {
    // 向上拖拽增加高度
    const delta: number = startY - moveEvent.clientY
    const newHeight: number = startHeight + delta
    // 限制高度范围 100px - 600px
    if (newHeight > 100 && newHeight < 600) {
      bottomHeight.value = newHeight
    }
  }

  const onMouseUp = () => {
    document.removeEventListener('mousemove', onMouseMove)
    document.removeEventListener('mouseup', onMouseUp)
  }

  document.addEventListener('mousemove', onMouseMove)
  document.addEventListener('mouseup', onMouseUp)
}

// 监听消息选中：点击列表消息时，自动切换到“详情”Tab
/**
 * 监听选中消息的变化
 */
watch(() => sseRawDetailMsg.value, async (newMsg: any) => {
  if (!newMsg) return

  // 1. 切换到详情 Tab
  sseBottomTab.value = 'detail'

  // 2. 等待 DOM 渲染（如果是第一次点击，v-if 刚转为 true）
  await nextTick()

  // 3. 如果实例不存在则初始化
  if (!detailEditorApi) {
    await initDetailEditor()
  }

  // 4. 格式化并填充完整内容（不截断；超 2MB 分块插入，避免主线程卡死）
  if (detailEditorApi) {
    const content: string = formatSseDetail(newMsg)
    if (content.length > 2 * 1024 * 1024) void detailEditorApi.setValueProgressive?.(content)
    else detailEditorApi.setValue(content)

    // 5. 自动识别并设置高亮模式 (如果是 JSON 则高亮)
    const cm: any = detailEditorApi.getEditor?.()
    if (cm) {
      try {
        JSON.parse(newMsg.data)
        cm.setOption('mode', 'application/json')
      } catch (e: any) {
        cm.setOption('mode', 'text/plain')
      }
      // 强制刷新布局，防止样式错位
      setTimeout(() => cm.refresh(), 10)
    }
  }
})

// ── 生命周期：组件卸载前断开连接并清理定时器 ──
onBeforeUnmount(() => {
  // 断开连接池里所有活跃连接
  for (const [, item] of _ssePool) {
    clearTimeout(item.autoReconnectTimer)
    if (item.connId) {
      window.api?.sseDisconnectMain(item.connId)
      window.api?.removeSseListeners(item.connId)
    }
  }
  _ssePool.clear()

  if (detailEditorApi?.destroyEditor) detailEditorApi.destroyEditor()
})


// ── 暴露给父组件调用的方法 ──
defineExpose({
  sseDisconnect,
  SSEConnState,       // 现在是 computed，父组件读到的是当前 packet 的状态
  applyConfig,
  disconnectAll: (): void => {  // 供父组件在需要时调用
  for (const [, item] of _ssePool) {
    clearTimeout(item.autoReconnectTimer)
    if (item.connId) {
      window.api?.sseDisconnectMain(item.connId)
      window.api?.removeSseListeners(item.connId)
    }
  }
  _ssePool.clear()
}
})
</script>

<style src="@/components/css/ReplaySSE.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>