<!--
  文件名: ReplayWebSocket.vue
  功能: WebSocket 连接与消息收发子组件
  说明: 从 ReplayModule.vue 中拆分出来的 WebSocket 相关功能，
        包含 WebSocket 连接管理、握手头配置、心跳设置、定时发送、
        消息列表（支持文本/二进制）、搜索过滤、消息发送区等。
-->
<template>
  <div class="ws-panel">

    <!-- ① 连接配置区：URL输入、忽略证书、连接/断开按钮、状态指示器 -->
    <div class="ws-config-area">
      <div class="ws-conn-bar">
        <!-- 协议徽章（WS/WSS） -->
        <span class="ws-proto-badge" :class="activePacket.wsUrl.startsWith('wss') ? 'proto-wss' : 'proto-ws'">
          {{ activePacket.wsUrl.startsWith('wss') ? 'WSS' : 'WS' }}
        </span>
        <!-- WebSocket URL 输入框 -->
        <input v-model="activePacket.wsUrl"
               class="ws-url-input"
               :placeholder="$t('Replay.Ph.WsUrl')"
               :disabled="wsConnState !== 'disconnected'"
               @blur="saveCurrentPacket" />
        <!-- 忽略 TLS 证书选项 -->
        <label class="ws-option-check" :title="$t('Replay.Field.IgnoreTlsError')">
          <input type="checkbox" v-model="activePacket.wsIgnoreCert" @change="saveCurrentPacket"/>
          {{ $t('common.ignoreCert') }}
        </label>
        <!-- 连接按钮（根据连接状态显示不同按钮） -->
        <button v-if="wsConnState === 'disconnected'"
                class="btn-ws-connect"
                @click="wsConnect">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M5 12h14M12 5l7 7-7 7"/>
          </svg>
          {{ $t('common.connect') }}
        </button>
        <button v-else-if="wsConnState === 'connecting'"
                class="btn-ws-connecting" disabled>
          <span class="conn-dot-anim"></span> {{ $t('common.connectingDots') }}
        </button>
        <button v-else
                class="btn-ws-disconnect"
                @click="wsDisconnect">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
          </svg>
          {{ $t('common.disconnect') }}
        </button>
        <!-- 连接状态指示器 -->
        <span class="ws-status-dot"
              :class="{ 'dot-connected': wsConnState==='connected',
                        'dot-connecting': wsConnState==='connecting',
                        'dot-disconnected': wsConnState==='disconnected' }">
          {{ wsConnState === 'connected' ? $t('common.connected')
                        : wsConnState === 'connecting' ? $t('common.connecting')
                            : $t('common.disconnected') }}
        </span>
      </div>

      <!-- 配置折叠面板 Tab：握手头 / 心跳设置 / 定时发送 -->
      <div class="ws-collapse-tabs">
        <button class="ws-collapse-tab" :class="{ active: wsConfigTab === 'headers' }" @click="wsConfigTab = wsConfigTab === 'headers' ? '' : 'headers'">
          握手头 ({{ activePacket.wsHandshakeHeaders?.length || 0 }})
        </button>
        <button class="ws-collapse-tab"
                :class="{ active: wsConfigTab === 'heartbeat' }"
                @click="wsConfigTab = wsConfigTab === 'heartbeat' ? '' : 'heartbeat'">
          {{ $t('Replay.Section.Heartbeat') }}
        </button>
        <button class="ws-collapse-tab"
                :class="{ active: wsConfigTab === 'auto' }"
                @click="wsConfigTab = wsConfigTab === 'auto' ? '' : 'auto'">
          {{ $t('Replay.Field.ScheduledSend') }}
        </button>
      </div>

      <!-- 握手头 Key-Value 表格 -->
      <!-- 握手头 Key-Value 表格 -->
      <div v-if="wsConfigTab === 'headers'" class="ws-headers-panel">
        <!-- 请求头面板：支持 KV 逐行 + 批量粘贴两种模式 -->

        <!-- ── 折叠控制栏 ── -->
        <div class="ws-headers-collapse-bar" @click="wsHeadersCollapsed = !wsHeadersCollapsed">
          <svg
              class="ws-headers-collapse-arrow"
              :class="{ 'arrow-collapsed': wsHeadersCollapsed }"
              width="12" height="12" viewBox="0 0 24 24"
              fill="none" stroke="currentColor" stroke-width="2.5">
            <polyline points="6 9 12 15 18 9"/>
          </svg>
          <span class="ws-headers-collapse-label">
      {{ wsHeadersCollapsed ? $t('common.expandHeaderEditor') : $t('common.collapseHeaderEditor') }}
    </span>
          <span class="ws-headers-collapse-count">
      {{ (activePacket.wsHandshakeHeaders || []).length }} 条
    </span>
        </div>

        <!-- ── 可折叠内容区（带最大高度 + 美化滚动条） ── -->
        <transition name="ws-headers-slide">
          <div v-show="!wsHeadersCollapsed" class="ws-headers-scrollable">

            <!-- 模式切换按钮 -->
            <div style="display:flex;gap:4px;margin-bottom:8px;align-items:center">
              <button :class="['kv-mode-btn', wsHeadersMode==='kv' ? 'active' : '']"
                      @click="wsHeadersMode='kv'">{{ $t('common.editByLine') }}</button>
              <button :class="['kv-mode-btn', wsHeadersMode==='bulk' ? 'active' : '']"
                      @click="wsHeadersMode='bulk'; wsBulkHeadersText = (activePacket.wsHandshakeHeaders||[]).map(h=>h.key+': '+h.value).join('\n')">
                {{ $t('common.batchPaste') }}
              </button>
              <span style="font-size:11px;color:#94a3b8;margin-left:6px">
          {{ wsHeadersMode==='bulk' ? $t('common.headerFormatHint') : '' }}
        </span>
            </div>

            <!-- KV 逐行模式 -->
            <div v-if="wsHeadersMode === 'kv'" class="kv-table">
              <div class="kv-header-row">
                <span class="kv-th" style="width:30px">{{ $t('common.enabled') }}</span>
                <span class="kv-th">Key</span>
                <span class="kv-th">Value</span>
                <span class="kv-th kv-th-action"></span>
              </div>

              <div v-for="(h, idx) in activePacket.wsHandshakeHeaders"
                   :key="idx" class="kv-row">
                <input v-model="h.key"   class="kv-input" :placeholder="$t('Replay.Field.HeaderName')" @blur="saveCurrentPacket"/>
                <input v-model="h.value" class="kv-input" :placeholder="$t('common.value')"        @blur="saveCurrentPacket"/>
                <button class="kv-del-btn" @click="removeHeader(Number(idx))">✕</button>
              </div>
              <button class="kv-add-btn" @click="addHeader">
                {{ $t('common.addHeader') }}
              </button>
            </div>

            <!-- 批量粘贴模式 -->
            <div v-else>
        <textarea v-model="wsBulkHeadersText"
                  class="ws-body-textarea"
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

      <!-- 心跳设置面板 -->
      <div v-if="wsConfigTab === 'heartbeat'" class="ws-heartbeat-panel">
        <label class="ws-option-check">
          <input type="checkbox" v-model="activePacket.wsHeartbeatEnabled" @change="saveCurrentPacket"/>
          {{ $t('Replay.Field.AutoHeartbeat') }}
        </label>
        <div v-if="activePacket.wsHeartbeatEnabled" class="heartbeat-config">
          <label class="heartbeat-label">
            {{ $t('Replay.Field.IntervalSeconds') }}
            <input type="number" v-model.number="activePacket.wsHeartbeatInterval"
                   class="heartbeat-num-input" min="1" max="3600"
                   @blur="saveCurrentPacket"/>
          </label>
          <label class="heartbeat-label">
            {{ $t('Replay.Field.HeartbeatContent') }}
            <input v-model="activePacket.wsHeartbeatMsg"
                   class="heartbeat-msg-input"
                   placeholder='{"type":"ping"}'
                   @blur="saveCurrentPacket"/>
          </label>
        </div>
      </div>

      <!-- 定时发送面板 -->
      <div v-if="wsConfigTab === 'auto'" class="ws-auto-send-panel">
        <label class="ws-option-check">
          <input type="checkbox" v-model="activePacket.wsAutoSendEnabled" @change="onWsAutoSendToggle"/>
          {{ $t('common.every') }}
        </label>
        <input type="number" v-model.number="activePacket.wsAutoSendInterval"
               class="heartbeat-num-input" min="1" max="3600" style="width:60px"/>
        <span style="font-size:12px;color:#64748b">{{ $t('Replay.Label.SecondsSend') }}</span>
        <input v-model="activePacket.wsAutoSendMsg"
               class="heartbeat-msg-input"
               :placeholder="$t('Replay.Ph.ScheduledContent')"
               style="flex:1"
               @blur="saveCurrentPacket"/>
      </div>
    </div>

    <!-- ② 消息列表区域 -->
    <div class="ws-messages-wrap" ref="wsMsgWrapRef">
      <!-- 工具栏：暂停 + 清空 + JSON解码 + 自动滚动 + 搜索 -->
      <div class="ws-msg-toolbar" style="position: sticky; top: 0; z-index: 10;">
        <button class="ws-toolbar-btn"
                :class="{ active: wsPaused }"
                @click="wsPaused = !wsPaused"
                :title="wsPaused ? $t('Replay.Action.ResumeReceiving') : $t('Replay.Action.PauseReceiving')">
          <svg v-if="!wsPaused" width="11" height="11" viewBox="0 0 24 24" fill="currentColor">
            <rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/>
          </svg>
          <svg v-else width="11" height="11" viewBox="0 0 24 24" fill="currentColor">
            <polygon points="5 3 19 12 5 21 5 3"/>
          </svg>
          {{ wsPaused ? $t('common.continue') : $t('ai.workflow.status.paused') }}
        </button>
        <button class="ws-toolbar-btn" @click="clearWsMessages" :title="$t('Replay.Action.ClearMessages')">
          <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="3 6 5 6 21 6"/>
            <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
          </svg>
          {{ $t('common.clear') }}
        </button>
        <label class="ws-option-check" style="margin-left:8px">
          <input type="checkbox" v-model="wsJsonDecode"/>
          {{ $t('common.jsonAutoBeautify') }}
        </label>
        <label class="ws-option-check">
          <input type="checkbox" v-model="wsAutoScroll"/>
          {{ $t('common.autoScroll') }}
        </label>
        <span class="ws-msg-count">共 {{ activePacket.wsMessages.length }} {{ $t('AiChat.Label.Count') }}</span>
        <!-- 内嵌搜索框 -->
        <div class="ws-inline-search">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input v-model="wsMsgSearch" :placeholder="$t('Replay.Ph.SearchMessages')" class="ws-search-input"/>
          <button v-if="wsMsgSearch" class="ws-search-clear" @click="wsMsgSearch=''">✕</button>
        </div>
      </div>

      <!-- 真实消息列表：默认显示最近 500 条，可继续加载更早；单条完整内容不截断 -->
      <div v-if="hasEarlierWs" class="ws-list-more">
        <button class="ws-load-earlier" @click.stop="wsRenderLimit += WS_PAGE_SIZE">
          {{ $t('Replay.Action.LoadEarlier') }}（{{ filteredWsMessages.length - displayedWsMessages.length }}）
        </button>
      </div>
      <div v-for="msg in displayedWsMessages" :key="msg.id"
           class="ws-msg-row"
           :class="msg.dir === 'send' ? 'ws-msg-send' : 'ws-msg-recv'">
        <div class="ws-msg-meta">
          <span class="ws-msg-dir-badge" :class="msg.dir==='send' ? 'badge-send':'badge-recv'">
            {{ msg.dir === 'send' ? $t('Replay.Label.Sent') : $t('Replay.Label.Received') }}
          </span>
          <span class="ws-msg-type" :class="msg?.dataType==='binary' ? 'type-binary':'type-text'">
            {{ msg?.dataType === 'binary' ? 'Binary' : 'Text' }}
          </span>
          <span class="ws-msg-ts">{{ msg.ts }}</span>
          <span class="ws-msg-size">{{ wsMsgSize(msg) }}</span>
          <!-- 复制按钮 -->
          <button class="ws-msg-copy" @click.stop="copyWsMsg(msg)" :title="$t('AiAgent.Page.CopyContent')">
            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="9" y="9" width="13" height="13" rx="2"/>
              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
            </svg>
          </button>
        </div>
        <!-- 小文本消息：直接高亮显示；大消息默认折叠，点开用虚拟滚动查看完整内容 -->
        <pre v-if="msg?.dataType !== 'binary' && msg?.data != null && isSmallWsMsg(msg)"
             class="ws-msg-content"
             v-html="renderWsMsgContent(msg)"></pre>
        <div v-else-if="msg?.dataType !== 'binary' && msg?.data != null" class="ws-msg-large">
          <div class="ws-msg-large-head">
            <span class="ws-msg-size">{{ wsMsgSize(msg) }}</span>
            <button class="ws-hex-expand-btn" @click.stop="toggleWsFull(msg.id)">
              {{ expandedWsMsgId === msg.id ? $t('common.close') : $t('Legal.ViewFull') }}
            </button>
          </div>
          <!-- 完整内容，不截断：只渲染可视行 -->
          <div v-if="expandedWsMsgId === msg.id" class="ws-msg-fullview">
            <VirtualPacketViewer :text="wsMsgText(msg)" language="text/plain" />
          </div>
        </div>
        <!-- 二进制消息 -->
        <div v-else class="ws-msg-binary">
          <code class="ws-msg-hex-preview">{{ binaryPreview(msg) }}</code>
          <button class="ws-hex-expand-btn" @click="openBinaryModal(msg)">{{ $t('Replay.Action.ViewHex') }}</button>
        </div>
      </div>
    </div>

    <!-- ③ 发送区：文本/二进制切换 + 输入框 + 发送按钮 -->
    <div class="ws-send-area">
      <div class="ws-send-toolbar">
        <label class="ws-send-type-label">
          <input type="radio" v-model="wsSendType" value="text"/> {{ $t('common.contentText') }}
        </label>
        <label class="ws-send-type-label">
          <input type="radio" v-model="wsSendType" value="binary"/> {{ $t('Replay.Label.BinaryHex') }}
        </label>
        <label class="ws-send-type-label" style="margin-left:auto">
          <input type="checkbox" v-model="wsSendSaveHistory"/>
          {{ $t('Replay.Action.SaveToHistory') }}
        </label>
      </div>
      <textarea v-model="wsSendInput"
                class="ws-send-input"
                :class="{ 'ws-send-disabled': wsConnState !== 'connected' }"
                :placeholder="wsSendType === 'text'
                  ? $t('Replay.Ph.Message')
                  : $t('Replay.Ph.HexBytes')"
                @keydown.ctrl.enter.prevent="sendWsMessage"
                spellcheck="false"/>
      <div class="ws-send-footer">
        <span v-if="wsConnState !== 'connected'" class="ws-send-offline-hint">
          {{ $t('Replay.Alert.EstablishFirst') }}
        </span>
        <span v-else class="ws-send-hint-small">{{ $t('ai.chat.shortcutHint') }}</span>
        <button class="btn-send ws-send-btn"
                :disabled="wsConnState !== 'connected'"
                @click="sendWsMessage">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="22" y1="2" x2="11" y2="13"/>
            <polygon points="22 2 15 22 11 13 2 9 22 2"/>
          </svg>
          {{ $t('ai.chat.send') }}
        </button>
      </div>
    </div>

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
/**
 * ReplayWebSocket.vue - WebSocket 连接与消息收发子组件
 *
 * 职责：
 *   - WebSocket 连接管理（连接/断开/状态指示）
 *   - 握手头配置（KV 表格）
 *   - 心跳设置（自动心跳发送）
 *   - 定时发送功能
 *   - 消息列表展示（文本/二进制，JSON美化，搜索过滤）
 *   - 消息发送（文本/Hex二进制）
 *
 * 父组件通过 props 传入共享数据，通过 emit 通知状态变更。
 */
import { ref, computed, reactive, nextTick, onBeforeUnmount } from 'vue'
import type { PropType } from 'vue'
import { $alert } from "@/components/js/utils/alert"
import VirtualPacketViewer from '@/components/common/VirtualPacketViewer.vue'
import { parseBulkHeaders } from '@/components/js/tools'

// ── 组件属性（从父组件 ReplayModule 传入） ──
const props = defineProps({
  /** 当前活动的数据包对象 */
  activePacket:   { type: Object as PropType<any>, default: null },
  /** 当前活动的数据包 ID */
  activePacketId: { type: String,  default: null },
  /** 全局必要配置信息 */
  GConfig:        { type: Object as PropType<any>, default: () => ({}) },
})

// ── 组件事件 ──
const emit = defineEmits([
  'save-current-packet',  // 通知父组件保存当前数据包
  'save-all',             // 通知父组件保存所有数据
])

// ── WebSocket UI 状态 ──
const wsConfigTab       = ref<string>('')               // 当前展开的配置面板 Tab
const wsPaused          = ref<boolean>(false)           // 是否暂停接收消息
const wsAutoScroll      = ref<boolean>(true)            // 是否自动滚动到最新消息
const wsJsonDecode      = ref<boolean>(true)            // 是否自动美化 JSON 消息
const wsMsgSearch       = ref<string>('')               // 消息搜索关键字
const wsSendSaveHistory = ref<boolean>(false)           // 发送时是否保存到历史
const wsSendInput       = ref<string>('')               // 发送框输入内容
const wsSendType        = ref<'text' | 'binary'>('text')// 发送类型：'text' | 'binary'
const wsMsgWrapRef      = ref<HTMLElement | null>(null) // 消息列表容器引用
const wsHeadersMode     = ref<'kv' | 'bulk'>('kv')      // 请求头输入模式：'kv' | 'bulk'
const wsBulkHeadersText = ref<string>('')               // 批量粘贴的请求头原始文本
const wsHeadersCollapsed = ref<boolean>(false)          // 握手头面板内容区是否折叠 ← 新增

// ── 多连接状态池 ──
// key: packetId
// value: { heartbeatTimer, autoSendTimer }
const _wsPool = new Map<string, any>()

// 每个 packet 独立的连接状态（响应式，驱动模板）
const _wsStateMap = reactive<Record<string, 'disconnected' | 'connecting' | 'connected'>>({})  // { [packetId]: 'disconnected'|'connecting'|'connected' }



// ── 内部实例（不暴露给模板） ──
let _wsInstance: any = null      // 原生 WebSocket / Electron 代理实例
let _wsHeartbeatTimer: any = null      // 心跳定时器 ID
let _wsAutoSendTimer: any = null      // 定时发送定时器 ID

// ── 计算属性 ──

// ── 当前 packet 的连接状态（computed，模板直接用 wsConnState） ──
const wsConnState = computed<'disconnected' | 'connecting' | 'connected'>({
  get() { return _wsStateMap[props.activePacketId as string] ?? 'disconnected' },
  set(val) { if (props.activePacketId) _wsStateMap[props.activePacketId as string] = val },
})

/** 过滤 WS 消息列表（按搜索词匹配 data 字段） */
/** 过滤 WS 消息列表 */
// 在 ReplayWebSocket.vue 内部
const filteredWsMessages = computed(() => {
  const pkt: any = props.activePacket;
  // 必须判断类型，如果当前包不是 WS，直接返回空数组，中断渲染链路
  if (!pkt || pkt.packetType !== 'websocket') return [];

  return pkt.wsMessages || [];
});

// 2026-10-21 性能护栏（不截断内容）：
//   · 列表默认显示最近 500 条，可继续"加载更早"，数据不丢；
//   · 单条 <=64KB 内联高亮；更大的消息默认折叠，展开后用 VirtualPacketViewer
//     只渲染可视行，完整内容仍可查看/复制。
const WS_PAGE_SIZE = 500
const INLINE_RENDER_MAX = 64 * 1024
const wsRenderLimit = ref(WS_PAGE_SIZE)
const expandedWsMsgId = ref<any>(null)
const displayedWsMessages = computed<any[]>(() => {
  const list = filteredWsMessages.value
  return list.length > wsRenderLimit.value ? list.slice(-wsRenderLimit.value) : list
})
const hasEarlierWs = computed<boolean>(() => displayedWsMessages.value.length < filteredWsMessages.value.length)
function wsMsgText(msg: any): string { return String(msg?.data ?? '') }
function isSmallWsMsg(msg: any): boolean { return wsMsgText(msg).length <= INLINE_RENDER_MAX }
function toggleWsFull(id: any): void {
  expandedWsMsgId.value = expandedWsMsgId.value === id ? null : id
}

/** 添加一个新的握手头 */
function addHeader(): void {
  const pkt: any = props.activePacket;
  if (!pkt) return;

  // 核心修复：如果数组不存在，先初始化它
  if (!Array.isArray(pkt.wsHandshakeHeaders)) {
    pkt.wsHandshakeHeaders = [];
  }

  pkt.wsHandshakeHeaders.push({
    key: '',
    value: '',
    enabled: true
  });

  saveCurrentPacket();
}

/** 删除指定索引的握手头 */
function removeHeader(idx: number): void {
  if (props.activePacket?.wsHandshakeHeaders) {
    props.activePacket.wsHandshakeHeaders.splice(idx, 1);
    saveCurrentPacket();
  }
}
// ── 保存代理函数 ──

/** 应用批量粘贴的请求头 */
/** 应用批量粘贴的请求头 (已修正变量名) */
function applyBulkHeaders(): void {
  const pkt: any = props.activePacket;
  if (!pkt) return;

  // 这里之前你写的是 websocketHeaders，会导致逐行编辑列表不刷新
  // 现在统一改为模板里用的 wsHandshakeHeaders
  pkt.wsHandshakeHeaders = parseBulkHeaders(wsBulkHeadersText.value);

  wsHeadersMode.value = 'kv';
  saveCurrentPacket();
}

/** 通知父组件保存当前数据包 */
function saveCurrentPacket(): void { emit('save-current-packet') }

/** 如果启用了自动滚动，将消息列表滚动到底部 */
function _scrollWsToBottom(): void {
  if (!wsAutoScroll.value) return
  nextTick(() => {
    if (wsMsgWrapRef.value)
      wsMsgWrapRef.value.scrollTop = wsMsgWrapRef.value.scrollHeight
  })
}

// 推送系统消息到指定 packet（不依赖 props.activePacket）
function _pushWsSysMsgTo(pkt: any, packetId: string, text: string): void {
  if (!pkt) return
  pkt.wsMessages.push({
    id: Date.now(), dir: 'sys', ts: new Date().toLocaleTimeString(),
    dataType: 'text', data: text, rawBase64: '',
  })
  if (props.activePacketId === packetId) _scrollWsToBottom()
}

// ══════════════════════════════════════════
// WebSocket 连接管理
// ══════════════════════════════════════════

/**
 * 建立 WebSocket 连接
 * 通过 Electron preload 暴露的 window.api?.createExWebSocket 创建代理连接，
 * 支持自定义握手头和忽略 TLS 证书
 */
async function wsConnect(): Promise<void> {
  const pkt: any      = props.activePacket
  const packetId: string = props.activePacketId   // 用 packetId 作为 wsId
  if (!pkt || !packetId) return
  if (wsConnState.value !== 'disconnected') return

  wsConnState.value = 'connecting'
  _pushWsSysMsgTo(pkt, packetId, `正在连接到 ${pkt.wsUrl} ...`)

  try {
    const result = await window.api?.wsConnect({
      id                : packetId,
      url               : pkt.wsUrl,
      headers           : Object.fromEntries(
          (pkt.wsHandshakeHeaders || [] as any[])
        .filter((h: any) => h.key)
        .map((h: any) => [h.key, h.value])
  ),
    proxyUrl          : props.GConfig?.proxyUrl || '',
        rejectUnauthorized: pkt.wsIgnoreCert !== true,
  })

    if (!result.success) throw new Error(result.message || t('Replay.Alert.ConnectFailed'))

    _wsStateMap[packetId] = 'connected'
    // 确保 pool 条目存在
    if (!_wsPool.has(packetId))
      _wsPool.set(packetId, { heartbeatTimer: null, autoSendTimer: null })

    _pushWsSysMsgTo(pkt, packetId, t('Replay.Status.WsConnected'))

    // 启动心跳 / 定时发送
    _startWsHeartbeat(pkt, packetId)
    if (pkt.wsAutoSendEnabled) _startWsAutoSend(pkt, packetId)

    // ── 注册消息回调 ──
    window.api?.onWsMessage(packetId, (data: any, isBinary: boolean) => {
      // 注意：此回调里不要用 props.activePacket，用 pkt 闭包引用
      if (wsPaused.value && props.activePacketId === packetId) return

      let displayData: any = data
      if (!isBinary && (data instanceof Uint8Array || ArrayBuffer.isView(data))) {
        displayData = new TextDecoder().decode(new Uint8Array(data as any))
      }

      pkt.wsMessages.push({
        id       : Date.now() + Math.random(),
        dir      : 'recv',
        ts       : new Date().toLocaleTimeString(),
        dataType : isBinary ? 'binary' : 'text',
        data     : displayData,
        rawBase64: isBinary ? uint8ToBase64(new Uint8Array(data as any)) : '',
    })

      if (props.activePacketId === packetId) _scrollWsToBottom()
      saveCurrentPacket()
    })

    window.api?.onWsError(packetId, (err: any) => {
      _pushWsSysMsgTo(pkt, packetId, t('Replay.Alert.ErrorColon') + (err?.message || err || t('common.unknownError')))
    })

    window.api?.onWsClose(packetId, (code: any, reason: any) => {
      _wsStateMap[packetId] = 'disconnected'
      _stopWsHeartbeat(packetId)
      _stopWsAutoSend(packetId)
      _wsPool.delete(packetId)
      window.api?.removeWsListeners?.(packetId)
      _pushWsSysMsgTo(pkt, packetId,
          `✕ 已断开连接 (代码: ${code}${reason ? ', 原因: ' + reason : ''})`)
    })

  } catch (e: any) {
    _wsStateMap[packetId] = 'disconnected'
    _pushWsSysMsgTo(pkt, packetId, t('Replay.Status.ConnectionFailedColon') + (e as any)?.message)
  }
}






/** 断开 WebSocket 连接 */
function wsDisconnect(): void {
  const packetId: string = props.activePacketId
  if (!packetId) return

  _stopWsHeartbeat(packetId)
  _stopWsAutoSend(packetId)
  window.api?.wsClose?.(packetId)
  window.api?.removeWsListeners?.(packetId)
  _wsPool.delete(packetId)

  if (_wsStateMap[packetId] !== 'disconnected') {
    _wsStateMap[packetId] = 'disconnected'
    pushWsSysMsg(t('Replay.Status.DisconnectedByUser'))
  }
}

/** 推送系统消息到消息列表（连接/断开/错误提示等） */
// 当前 packet 的快捷版
function pushWsSysMsg(text: string): void {
  _pushWsSysMsgTo(props.activePacket, props.activePacketId, text)
}




// ── 心跳功能 ──

/** 启动自动心跳定时器 */
function _startWsHeartbeat(pkt: any, packetId: string): void {
  _stopWsHeartbeat(packetId)
  if (!pkt?.wsHeartbeatEnabled || !pkt.wsHeartbeatMsg) return

  const timer = setInterval(() => {
    if (_wsStateMap[packetId] === 'connected') {
      window.api?.wsSend(packetId, pkt.wsHeartbeatMsg, false)
      _pushWsSysMsgTo(pkt, packetId, `♡ 心跳已发送: ${pkt.wsHeartbeatMsg}`)
    }
  }, (pkt.wsHeartbeatInterval || 30) * 1000)

  const item = _wsPool.get(packetId)
  if (item) item.heartbeatTimer = timer
  else _wsPool.set(packetId, { heartbeatTimer: timer, autoSendTimer: null })
}

/** 停止自动心跳定时器 */
function _stopWsHeartbeat(packetId: string): void {
  const item = _wsPool.get(packetId)
  if (item?.heartbeatTimer) {
    clearInterval(item.heartbeatTimer)
    item.heartbeatTimer = null
  }
}

// ── 定时发送功能 ──

/** 定时发送开关切换时的回调 */
function onWsAutoSendToggle(): void {
  const pkt: any      = props.activePacket
  const packetId: string = props.activePacketId
  if (pkt?.wsAutoSendEnabled && _wsStateMap[packetId] === 'connected') {
    _startWsAutoSend(pkt, packetId)
  } else {
    _stopWsAutoSend(packetId)
  }
  saveCurrentPacket()
}


/** 启动定时发送定时器 */
function _startWsAutoSend(pkt: any, packetId: string): void {
  _stopWsAutoSend(packetId)
  if (!pkt?.wsAutoSendEnabled || !pkt.wsAutoSendMsg) return

  const timer = setInterval(() => {
    if (_wsStateMap[packetId] === 'connected') {
      window.api?.wsSend(packetId, pkt.wsAutoSendMsg, false)
      pkt.wsMessages.push({
        id: Date.now(), dir: 'send', ts: new Date().toLocaleTimeString(),
        dataType: 'text', data: pkt.wsAutoSendMsg, rawBase64: '',
      })
      if (props.activePacketId === packetId) _scrollWsToBottom()
    }
  }, (pkt.wsAutoSendInterval || 5) * 1000)

  const item = _wsPool.get(packetId)
  if (item) item.autoSendTimer = timer
  else _wsPool.set(packetId, { heartbeatTimer: null, autoSendTimer: timer })
}


/** 停止定时发送定时器 */
function _stopWsAutoSend(packetId: string): void {
  const item = _wsPool.get(packetId)
  if (item?.autoSendTimer) {
    clearInterval(item.autoSendTimer)
    item.autoSendTimer = null
  }
}
// ── 消息发送 ──

/** 将 Uint8Array 转换为 Base64 字符串 */
function uint8ToBase64(uint8: Uint8Array): string {
  let binary = ''
  const len = uint8.byteLength
  for (let i = 0; i < len; i++) {
    binary += String.fromCharCode(uint8[i])
  }
  return window.btoa(binary)
}

/** 发送 WebSocket 消息（支持文本和二进制/Hex） */
// ✅ 修改后的 sendWsMessage
async function sendWsMessage(): Promise<void> {
  const packetId: string = props.activePacketId
  if (_wsStateMap[packetId] !== 'connected') return

  const pkt: any = props.activePacket
  if (!wsSendInput.value.trim()) return

  let rawBase64 = ''
  const dataType: 'text' | 'binary' = wsSendType.value

  try {
    if (dataType === 'binary') {
      const hexParts: string[]  = wsSendInput.value.trim().split(/\s+/)
      const uint8: Uint8Array   = new Uint8Array(hexParts.map(h => parseInt(h, 16)))
      rawBase64                 = uint8ToBase64(uint8)
      await window.api?.wsSend(packetId, uint8, true)
    } else {
      await window.api?.wsSend(packetId, wsSendInput.value.trim(), false)
    }

    pkt.wsMessages.push({
      id: Date.now() + Math.random(), dir: 'send',
      ts: new Date().toLocaleTimeString(), dataType,
      data    : dataType === 'text' ? wsSendInput.value.trim() : '',
      rawBase64,
    })
    wsSendInput.value = ''
    _scrollWsToBottom()
    saveCurrentPacket()
  } catch (e: any) {
    $alert.error(t('ai.chat.sendFailed'), e?.message || String(e))
  }
}

/** 清空所有 WebSocket 消息 */
function clearWsMessages(): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  pkt.wsMessages = []
  nextTick(() => {
    console.log('消息已清空')
  })
}

/** 复制 WebSocket 消息内容到剪贴板 */
function copyWsMsg(msg: any): void {
  const text = msg?.dataType === 'binary'
      ? binaryPreview(msg)
      : msg.data
  navigator.clipboard.writeText(text)
}

// ── 消息渲染与工具函数 ──



/** WS 消息内容渲染（JSON 美化 + 搜索高亮） */
/** WS 消息内容渲染（JSON 美化 + 搜索高亮） */
/** WebSocket 消息内容渲染 */
/** WebSocket 消息内容渲染 */
function renderWsMsgContent(msg: any): string {
  // 1. 极其严格的空值检查
  if (!msg) return '';

  // 2. 确保 data 存在且为字符串，哪怕它是 null/undefined/数字/对象，都转为空串或字串
  // 这一步解决了 trim() 报错的问题
  let text: string = '';
  if (msg.data !== undefined && msg.data !== null) {
    text = String(msg.data);
  }

  // 3. 处理系统消息
  if (msg.dir === 'sys') {
    return `<span style="color:#94a3b8;font-style:italic">${escapeHtml(text)}</span>`;
  }

  // 4. 安全执行 trim
  const trimmedText: string = text.trim();
  if (!trimmedText) return '';

  // 5. JSON 美化逻辑（本函数只处理 <=64KB 的内联消息；大消息走虚拟滚动查看器）
  if (wsJsonDecode.value && (trimmedText.startsWith('{') || trimmedText.startsWith('['))) {
    try {
      const parsed = JSON.parse(trimmedText);
      text = JSON.stringify(parsed, null, 2);
    } catch (e) {
      // 解析失败不处理
    }
  }

  // 6. 转义与搜索高亮
  let escaped: string = escapeHtml(text);
  if (wsMsgSearch.value) {
    const q = wsMsgSearch.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    const reg = new RegExp(`(${q})`, 'gi');
    escaped = escaped.replace(reg, '<mark class="search-hl">$1</mark>');
  }

  return escaped;
}

/** WS 消息大小计算（支持二进制 Uint8Array 和文本） */
function wsMsgSize(msg: any): string {
  if (msg?.dataType === 'binary' && msg.rawBase64) {
    return base64ByteLen(msg.rawBase64) + ' B'
  }
  const s: string = String(msg?.data ?? '')
  // 超长消息不再为“显示一个大小”去 TextEncoder 整段（10MB 每帧编码一次会很卡）
  const bytes = s.length > INLINE_RENDER_MAX ? s.length : new TextEncoder().encode(s).length
  return bytes + ' B'
}

/** Base64 字节长度估算（不 replace 整段，避免大消息额外复制） */
function base64ByteLen(b64: string): number {
  if (!b64) return 0
  // 常见消息 base64 无换行：长度公式 O(1)，避免大消息每帧逐字符扫描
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

/** 二进制消息 Hex 预览（取前 32 字节） */
function binaryPreview(msg: any): string {
  if (!msg.rawBase64) return ''
  try {
    const bin = atob(msg.rawBase64)
    const preview = Array.from(bin.slice(0, 32))
        .map(c => c.charCodeAt(0).toString(16).padStart(2, '0').toUpperCase())
        .join(' ')
    return bin.length > 32 ? preview + ' ...' : preview
  } catch { return '[invalid binary]' }
}

/**
 * 将 Base64 转换为 Hex 预览 + 文本预览
 * 示例输出: E5 B7 A5 ... | 工地施工
 */
function formatToHexDump(b64: string): string {
  if (!b64) return t('common.noData');
  try {
    const binString = atob(b64);
    const bytes = new Uint8Array(binString.length);
    for (let i = 0; i < binString.length; i++) {
      bytes[i] = binString.charCodeAt(i);
    }
    const hexPart = Array.from(bytes)
        .map(b => b.toString(16).padStart(2, '0').toUpperCase())
        .join(' ');
    const decoder = new TextDecoder('utf-8', { fatal: false });
    const textPart = decoder.decode(bytes);
    return `[Text]: ${textPart}\n\n[Hex]: ${hexPart}`;
  } catch (e: any) {
    return t('Replay.Alert.ParseFailedColon') + (e?.message || String(e))
  }
}

/**
 * 打开二进制 Hex 查看框
 * @param {Object} msg - 消息对象，包含 rawBase64 字段
 */
function openBinaryModal(msg: any): void {
  if (!msg.rawBase64) {
    console.warn('该消息没有二进制数据');
    return
  }
  const title = `消息详情 — ${msg.dir === 'send' ? '发送' : '接收'} (${wsMsgSize(msg)})`
  $alert.info(title, formatToHexDump(msg.rawBase64), 60000)
}

// ── 通用工具函数 ──

/** HTML 转义（防止 XSS） */
function escapeHtml(str: string): string {
  return (str || '')
      .replace(/&/g,'&amp;').replace(/</g,'&lt;')
      .replace(/>/g,'&gt;').replace(/"/g,'&quot;')
}

/** 支持自定义搜索词的高亮函数 */
function highlightSearchInText(text: string, query: string): string {
  const escaped = escapeHtml(text)
  if (!query) return escaped
  const q = query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return escaped.replace(new RegExp(q, 'gi'), m => `<mark class="search-hl">${m}</mark>`)
}
/**
 * 从父组件批量设置当前 packet 的配置
 *
 * @param {Object}  config
 * @param {string}  [config.wsUrl]             - WebSocket 地址
 * @param {boolean} [config.ignoreCert]         - 是否忽略 TLS 证书
 * @param {string}  [config.headers]            - 多行握手头文本，格式 "Key: Value\nKey2: Value2"
 * @param {string}  [config.heartbeatMsg]       - 心跳消息内容
 * @param {number}  [config.heartbeatInterval]  - 心跳间隔（秒）
 * @param {boolean} [config.heartbeatEnabled]   - 是否启用心跳
 * @param {string}  [config.sendInput]          - 发送框的文本内容
 */
/**
 * @param {Object} config      - 配置项
 * @param {Object} [targetPkt] - 明确指定要写入的 packet，不传则用当前 activePacket
 */
function applyConfig(config: any = {}, targetPkt: any = null): void {
  const pkt: any = targetPkt ?? props.activePacket
  if (!pkt) return

  if (config.wsUrl !== undefined)
    pkt.wsUrl = config.wsUrl

  if (config.ignoreCert !== undefined)
    pkt.wsIgnoreCert = config.ignoreCert

  if (config.headers !== undefined) {
    if (!Array.isArray(pkt.wsHandshakeHeaders)) {
      pkt.wsHandshakeHeaders = []
    }
    const parsed = parseBulkHeaders(config.headers)
    pkt.wsHandshakeHeaders.splice(0, pkt.wsHandshakeHeaders.length, ...parsed)
    wsHeadersMode.value = 'kv'
    wsBulkHeadersText.value = config.headers
  }

  if (config.heartbeatMsg !== undefined)
    pkt.wsHeartbeatMsg = config.heartbeatMsg

  if (config.heartbeatInterval !== undefined)
    pkt.wsHeartbeatInterval = config.heartbeatInterval

  if (config.heartbeatEnabled !== undefined)
    pkt.wsHeartbeatEnabled = config.heartbeatEnabled

  if (config.sendInput !== undefined)
    wsSendInput.value = config.sendInput

  saveCurrentPacket()
}

// ── 生命周期：组件卸载前断开连接并清理定时器 ──
onBeforeUnmount((): void => {
  for (const [packetId] of _wsPool) {
    _stopWsHeartbeat(packetId as string)
    _stopWsAutoSend(packetId as string)
    window.api?.wsClose?.(packetId as string)
    window.api?.removeWsListeners?.(packetId as string)
  }
  _wsPool.clear()
})

// ── 暴露给父组件调用的方法 ──
defineExpose({
  wsDisconnect,
  wsConnect,     // 握手包重放拿到 101 后由父模块直接建会话（2026-12-27）
  wsConnState,   // 现在是 computed，父组件读到的是当前 packet 的状态
  applyConfig,//父组件设置当前选择页面输入框内容
  disconnectAll: (): void => {
  for (const [packetId] of _wsPool) {
    _stopWsHeartbeat(packetId as string)
    _stopWsAutoSend(packetId as string)
    window.api?.wsClose?.(packetId as string)
    window.api?.removeWsListeners?.(packetId as string)
  }
  _wsPool.clear()
}
})
</script>

<style src="@/components/css/ReplayWebSocket.css" scoped></style>
