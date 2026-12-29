<!-- InterceptTab.vue - 新建Web任务>拦截数据包 tab（Burp Intercept 同款，2026-09-29）
     布局：工具栏（域名:端口(双击改真实目标) + HTTP/HTTPS 切换 + 发送/丢弃/启动拦截/下一个
     + 捕获请求/捕获响应开关，各带气泡提示）→ 请求内容/响应内容/Hex/渲染 子选项卡
     → 报文编辑区（高度铺满、全部可编辑任意字节、底部状态横条：URL/暂停用时/包大小/状态码）
     模型：每个方向一个 FIFO 队列，队头 = 当前显示的包；拦截到的请求包直接进「请求内容」、
     响应包直接进「响应内容」。发送/下一个后 tab 自动跳到对立方向（仅当对立方向也被捕获时）。
     编辑器装载用 latin1 字节透明解码（1 字节=1 字符，所见即所发），Hex/文本两种编辑无损互通。
     通信链路见 confType/MitmIntercept.go 顶部注释（节点端）。
     编辑器右键菜单（2026-09-29）：复制 / 粘贴 / 发送到重放模块 / 在光标处插入文件——
     发送全部走 base64 原始字节（eventBus 内存直达重放模块，二进制不损坏）；
     响应方向发送的是其绑定的请求包（节点推送响应时自带 RawRequest，单独发响应没有意义）；
     插入文件的编码识别与字节拼接见 utils/packetFileInsert.ts。 -->
<template>
  <div class="intercept-panel">
    <!-- ===== 工具栏：按钮 + 开关 一排（各带气泡提示） ===== -->
    <div class="intercept-toolbar">
      <button class="btn btn-intercept-primary" :disabled="!canOperate" @click="sendCurrent">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
        {{ $t('NewWebTask.InterceptSendBtn') }}
      </button>
      <button class="btn btn-intercept-danger" :disabled="!canOperate" @click="dropCurrent">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        {{ $t('NewWebTask.InterceptDropBtn') }}
      </button>
      <button class="btn" :class="intercepting ? 'btn-intercept-active' : 'btn-intercept-start'" :disabled="!props.isListening" @click="toggleIntercept">
        <svg v-if="!intercepting" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="16"/><line x1="8" y1="12" x2="16" y2="12"/></svg>
        <svg v-else width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="6" y="6" width="12" height="12" rx="1"/></svg>
        {{ intercepting ? $t('NewWebTask.InterceptStopBtn') : $t('NewWebTask.InterceptStartBtn') }}
      </button>
      <TipDot :tip="$t('NewWebTask.InterceptStartTip')" />
      <button class="btn btn-intercept-next" :disabled="!canOperate" @click="skipCurrent">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 18 15 12 9 6"/></svg>
        {{ $t('NewWebTask.InterceptNextBtn') }}
      </button>

      <div class="toolbar-spacer"></div>

      <!-- 实际请求的域名:端口（双击原地变编辑框，改真实目标）+ HTTP/HTTPS 协议切换 -->
      <template v-if="currentRequest">
        <input
            v-if="editingHost"
            ref="hostEditRef"
            v-model="hostInput"
            class="host-edit-input"
            @keyup.enter="commitHostEdit"
            @blur="commitHostEdit"
            @keyup.esc="cancelHostEdit"
        />
        <span
            v-else
            class="host-chip"
            :title="$t('NewWebTask.InterceptHostTip')"
            @dblclick="startHostEdit"
        >{{ hostDisplay }}</span>
        <button
            class="scheme-btn"
            :class="{ 'scheme-https': schemeDisplay === 'HTTPS' }"
            :title="$t('NewWebTask.InterceptSchemeTip')"
            @click="toggleScheme"
        >{{ schemeDisplay }}</button>
      </template>

      <label class="intercept-switch" :title="$t('NewWebTask.InterceptCaptureRequestTip')">
        <input type="checkbox" v-model="capturingRequest" @change="onCaptureSwitchChange" />
        <span class="switch-slider"></span>
        <span class="switch-text">{{ $t('NewWebTask.InterceptCaptureRequest') }}</span>
      </label>
      <TipDot :tip="$t('NewWebTask.InterceptCaptureRequestTip')" />
      <label class="intercept-switch" :title="$t('NewWebTask.InterceptCaptureResponseTip')">
        <input type="checkbox" v-model="capturingResponse" @change="onCaptureSwitchChange" />
        <span class="switch-slider"></span>
        <span class="switch-text">{{ $t('NewWebTask.InterceptCaptureResponse') }}</span>
      </label>
      <TipDot :tip="$t('NewWebTask.InterceptCaptureResponseTip')" />
    </div>

    <!-- ===== 请求内容 / 响应内容 / Hex / 渲染 子选项卡 ===== -->
    <nav class="sub-navigation">
      <div class="sub-tabs">
        <button class="sub-tab" :class="{ active: activeTab === 'request' }" @click="setActiveTab('request')">
          <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
          </svg>
          {{ $t('common.requestContent') }}
          <span v-if="requestQueue.length > 1" class="tab-queue-tag">{{ requestQueue.length }}</span>
        </button>
        <button class="sub-tab" :class="{ active: activeTab === 'response' }" @click="setActiveTab('response')">
          <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/>
          </svg>
          {{ $t('common.responseContent') }}
          <span v-if="responseQueue.length > 1" class="tab-queue-tag">{{ responseQueue.length }}</span>
        </button>

        <!-- Hex 切换按钮（请求内容只需查看/编辑文本与 Hex；渲染仅对响应有意义） -->
        <template v-if="activeTab === 'request'">
          <button class="sub-tab" :class="{ active: requestViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleRequestHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
            Hex
          </button>
        </template>
        <template v-else>
          <button class="sub-tab" :class="{ active: responseViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleResponseHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
            Hex
          </button>
          <button class="sub-tab" :class="{ active: responseViewMode === 'render' }" style="margin-left:4px;font-size:11px;" :title="$t('common.renderResponseBody')" @click="toggleResponseRender">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><polyline points="8 20 12 16 16 20"/><line x1="12" y1="16" x2="12" y2="21"/></svg>
            {{ $t('common.render') }}
          </button>
        </template>

        <!-- 队列状态（右侧） -->
        <div class="sub-status">
          <span class="status-dot" :class="{ on: intercepting }"></span>
          <span v-if="intercepting">{{ $t('NewWebTask.InterceptRunning') }}</span>
          <span v-else>{{ $t('NewWebTask.InterceptIdle') }}</span>
        </div>
      </div>
    </nav>

    <!-- ===== 报文编辑区（高度铺满；请求/响应都可编辑任意字节；底部状态横条） ===== -->
    <div class="content-editor">
      <!-- 请求 pane：被拦截的请求包直接显示在这里 -->
      <div class="editor-pane" :class="{ 'pane-hidden': activeTab !== 'request' }">
        <div class="editor-stack">
          <div class="editor-wrapper">
            <PacketLoadingBar :loading="reqLoading" />
            <textarea ref="editorElement1" :style="{ display: requestViewMode === 'normal' ? 'block' : 'none' }"></textarea>
            <HexEditor v-if="requestViewMode === 'hex'" ref="hexEditor1Ref" :rawBytes="requestBytes" style="height:100%;position:absolute;inset:0;" @change="onHex1Change" />
            <div v-if="!currentRequest" class="editor-empty">{{ $t('NewWebTask.InterceptEmptyRequest') }}</div>
          </div>
          <!-- 底部状态横条：URL / 暂停用时 / 包大小 / 已修改 -->
          <div class="editor-statusbar">
            <template v-if="currentRequest">
              <span class="dir-badge dir-req">{{ $t('NewWebTask.InterceptDirRequest') }}</span>
              <span class="meta-method">{{ currentRequest.Method }}</span>
              <span class="meta-url" :title="currentRequest.URL">{{ currentRequest.URL }}</span>
              <span class="meta-item">{{ $t('NewWebTask.InterceptBarElapsed', { t: pausedFor(currentRequest.QueuedAt) }) }}</span>
              <span class="meta-item">{{ $t('NewWebTask.InterceptBarSizeReq', { s: formatBytes(requestSize) }) }}</span>
              <!-- 请求到达时间（2026-11-28 状态栏统一补「最后请求」） -->
              <span class="meta-item">{{ $t('common.pktBarLastReq') }} {{ formatQueueTime(currentRequest.QueuedAt) }}</span>
              <span class="statusbar-charset">
                {{ $t('common.charsetSideRequest') }}
                <CharsetBadge
                    :charset="currentRequest.detectedCharset"
                    :value="reqCharsetOverride"
                    editable
                    :title="$t('common.charsetTipRequest')"
                    @change="onPickReqCharset"
                />
              </span>
              <span v-if="currentRequest.requestDirty" class="state-badge state-modified">{{ $t('NewWebTask.InterceptStateModified') }}</span>
            </template>
          </div>
        </div>
      </div>
      <!-- 响应 pane：被拦截的响应包直接显示在这里 -->
      <div class="editor-pane" :class="{ 'pane-hidden': activeTab !== 'response' }">
        <div class="editor-stack">
          <div class="editor-wrapper">
            <PacketLoadingBar :loading="resLoading" />
            <textarea ref="editorElement2" :style="{ display: responseViewMode === 'normal' ? 'block' : 'none' }"></textarea>
            <HexEditor v-if="responseViewMode === 'hex'" ref="hexEditor2Ref" :rawBytes="responseBytes" style="height:100%;position:absolute;inset:0;" @change="onHex2Change" />
            <div v-if="responseViewMode === 'render'" class="render-pane-inner">
              <iframe :srcdoc="responseRenderHtml" class="render-pane-iframe" sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation" />
            </div>
            <div v-if="!currentResponse" class="editor-empty">{{ $t('NewWebTask.InterceptEmptyResponse') }}</div>
          </div>
          <!-- 底部状态横条：URL / 暂停用时 / 包大小 / 编码 / 状态码 / 已修改 -->
          <div class="editor-statusbar">
            <template v-if="currentResponse">
              <span class="dir-badge dir-resp">{{ $t('NewWebTask.InterceptDirResponse') }}</span>
              <span class="meta-url" :title="currentResponse.URL">{{ currentResponse.URL }}</span>
              <span class="meta-item">{{ $t('NewWebTask.InterceptBarElapsed', { t: pausedFor(currentResponse.QueuedAt) }) }}</span>
              <span class="meta-item">{{ $t('NewWebTask.InterceptBarSizeResp', { s: formatBytes(responseSize) }) }}</span>
              <!-- 响应包到达时间（2026-11-28 状态栏统一补「最后请求」） -->
              <span class="meta-item">{{ $t('common.pktBarLastReq') }} {{ formatQueueTime(currentResponse.QueuedAt) }}</span>
              <span class="statusbar-charset">
                {{ $t('common.charsetSideResponse') }}
                <CharsetBadge
                    :charset="currentResponse.detectedCharset"
                    :value="resCharsetOverride"
                    editable
                    :title="$t('common.charsetTipResponse')"
                    @change="onPickResCharset"
                />
              </span>
              <span v-if="currentResponse.StatusCode > 0" :class="statusCodeClass(currentResponse.StatusCode)">{{ $t('NewWebTask.InterceptBarStatus', { s: statusText(currentResponse.StatusCode) }) }}</span>
              <span v-if="currentResponse.responseDirty" class="state-badge state-modified">{{ $t('NewWebTask.InterceptStateModified') }}</span>
            </template>
          </div>
        </div>
      </div>
    </div>

    <!-- ===== 编辑器右键菜单（teleport 到 body 防被 overflow 裁切；请求/响应共用，作用于右键所在方向） ===== -->
    <Teleport to="body">
      <div
          v-if="ctxMenu.show"
          ref="editorCtxMenuEl"
          class="intercept-ctx-menu"
          :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px' }"
          @mousedown.prevent.stop
          @contextmenu.prevent.stop
          v-ctx-fit
      >
        <!-- 标准编辑动作（3.567）：撤销 / 剪切 由 `js/utils/httpEditMenu.ts` 统一实现
             （与 Ctrl+Z / Ctrl+X 同一条命令）；复制 / 粘贴沿用本面板已有的定制实现（带专门提示）。 -->
        <div class="intercept-ctx-item" :class="{ 'ctx-disabled': !ctxCanUndo }" @click="ctxUndo">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M9 14L4 9l5-5"/><path d="M4 9h11a5 5 0 0 1 0 10h-3"/></svg>
          {{ $t('common.undo') }}<span class="intercept-ctx-key">Ctrl+Z</span>
        </div>
        <div class="intercept-ctx-item" :class="{ 'ctx-disabled': !ctxHasSel }" @click="ctxCut">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M20 4L8.12 15.88M14.47 14.48L20 20M8.12 8.12L12 12"/></svg>
          {{ $t('common.cut') }}<span class="intercept-ctx-key">Ctrl+X</span>
        </div>
        <div class="intercept-ctx-item" @click="ctxCopy">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
          {{ $t('NewWebTask.InterceptCtxCopy') }}
        </div>
        <div class="intercept-ctx-item" @click="ctxPaste">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1"/></svg>
          {{ $t('NewWebTask.InterceptCtxPaste') }}
        </div>
        <div class="intercept-ctx-item" @click="ctxSelectAll">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 5a2 2 0 0 1 2-2h2"/><path d="M5 19a2 2 0 0 1-2-2v-2"/><path d="M19 3h2a2 2 0 0 1 2 2v2"/><path d="M21 21h-2a2 2 0 0 1-2-2"/><line x1="7" y1="9" x2="17" y2="9"/><line x1="7" y1="13" x2="17" y2="13"/><line x1="7" y1="17" x2="13" y2="17"/></svg>
          {{ $t('common.selectAll') }}<span class="intercept-ctx-key">Ctrl+A</span>
        </div>
        <div class="intercept-ctx-sep"></div>
        <!-- 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供） -->
        <div class="intercept-ctx-item" @click="ctxFormatJson">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1"/></svg>
          {{ $t('common.formatJson') }}
        </div>
        <div class="intercept-ctx-sep"></div>
        <div
            class="intercept-ctx-item"
            :class="{ 'ctx-disabled': !ctxSideRow(ctxMenu.side) }"
            :title="$t('NewWebTask.InterceptCtxSendToReplayTip')"
            @click="ctxSendToReplay"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>
          {{ $t('NewWebTask.InterceptCtxSendToReplay') }}
        </div>
        <div
            class="intercept-ctx-item"
            :class="{ 'ctx-disabled': !ctxSideRow(ctxMenu.side) }"
            :title="$t('NewWebTask.InterceptCtxSendToBruteTip')"
            @click="ctxSendToBrute"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M13 2L3 14h7v8l10-12h-7z"/></svg>
          {{ $t('NewWebTask.InterceptCtxSendToBrute') }}
        </div>
        <div
            class="intercept-ctx-item"
            :class="{ 'ctx-disabled': !ctxSideRow(ctxMenu.side) }"
            @click="ctxInsertFile"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="12" y1="18" x2="12" y2="12"/><line x1="9" y1="15" x2="15" y2="15"/></svg>
          {{ $t('NewWebTask.InterceptCtxInsertFile') }}
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
// 可见性守卫（2026-10-08）：本面板在 NewWebTask 里用 v-show 常驻（启动即挂载），
// 未激活时不该继续 1s 时钟 ⇒ 隐藏期间跳过（切回来下一跳即恢复）
import { useVisibleGuard } from '@/composables/useVisibleGuard'
// 守卫工厂必须在 setup 同步期创建（watch/异步回调里 getCurrentInstance() 恒为 null）
const guardVisible = useVisibleGuard()
import { useHttpEditor, bytesToLatin1, latin1ToBytes } from '@/components/js/useHttpEditor'
// 报文框右键「编码/解码」二级菜单（算法与「编码解码」模块同源；Ctrl+Z 可撤销）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
// 3.567：报文框标准编辑动作（撤销/剪切/全选）的唯一实现
import { editUndo, editCut, editSelectAll, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import TipDot from '@/components/common/TipDot.vue'
import { $alert } from '@/components/js/utils/alert'
import tcpBus from '@/components/js/utils/tcpBus'
import { eventBus } from '@/components/js/utils/eventBus'
import { decodePacketInWorker } from '@/components/js/utils/packetCodecClient.ts'
import { pageEncoding } from '@/components/js/utils/pageEncoding'
import { safeParseMessage, DetectEncoding } from '@/components/js/tools'
import { readFileBytes } from '@/components/js/fileOperations'
import {
  encodePacketFromText,
  textToBytes,
  bytesToText,
  b64ToBytes,
  looksBinary,
  splitHeaderText,
  packetBodyBase64,
} from '@/components/js/utils/packetCharset'
// 2026-12-06：响应「渲染」的图片分支（Content-Type: image/*）统一走 htmlProcessor 的 buildImageRenderHtml
import { buildImageRenderHtml, getHeaderValue, imageMimeTypeOf, packetHeaderText } from '@/components/js/htmlProcessor'
import {
  decodeFileBytes,
  joinBytes,
  FILE_INSERT_MAX_BYTES,
} from '@/components/js/utils/packetFileInsert'
import {
  type InterceptRow,
  packetToRow,
  enqueueInterceptRow,
  dequeueInterceptRow,
  removeInterceptRow,
} from '@/components/js/utils/interceptQueue'
import type { MitmInterceptPacket, MitmInterceptResult, WebTaskConf, GConfigState } from '@/components/type/WebTaskType'

const { t } = useI18n()

// ================================================================
// Props
// ================================================================
const props = defineProps<{
  cn: Record<string, string>
  webTaskConf: WebTaskConf
  GConfig: GConfigState
  isListening: boolean
}>()

// ================================================================
// 拦截状态：每个方向一个 FIFO 队列，队头 = 当前显示在编辑器里的包
// ================================================================
const intercepting      = ref<boolean>(false) // 拦截是否开启（节点已确认）
const capturingRequest  = ref<boolean>(true)  // 捕获请求开关（默认开）
const capturingResponse = ref<boolean>(false) // 捕获响应开关（默认关）

const requestQueue   = ref<InterceptRow[]>([]) // 被拦截的请求包 FIFO
const responseQueue  = ref<InterceptRow[]>([]) // 被拦截的响应包 FIFO
const currentRequest  = computed<InterceptRow | null>(() => requestQueue.value[0] ?? null)
const currentResponse = computed<InterceptRow | null>(() => responseQueue.value[0] ?? null)

const activeTab = ref<'request' | 'response'>('request')
const requestViewMode  = ref<'normal' | 'hex'>('normal')
const responseViewMode = ref<'normal' | 'hex' | 'render'>('normal')

const canOperate = computed<boolean>(() => {
  if (!intercepting.value) return false
  return activeTab.value === 'request' ? !!currentRequest.value : !!currentResponse.value
})

// ================================================================
// 编辑器（useHttpEditor 与扫描URL/重放同款封装；请求/响应都可编辑任意字节）
// 装载/发送走智能编码链：按 协议头 charset → HTML meta → 内容探测 解码显示，
// 发送时按同一探测编码编码回去（pageEncoding=Auto 时由主进程探测，见 encodingTool）；
// Hex 视图编辑则按 latin1 逐字节无损。探测结果按域名缓存（会话级 Map），
// 没有编码声明的页面复用同域名先前探测到的编码。
// ================================================================
const editorElement1 = ref<any>(null)
const editorElement2 = ref<any>(null)
let editor1: any = null
let editor2: any = null
const editorHeight = ref<number>(300)
const editorsReady = ref<boolean>(false)
// 请求/响应各自装载状态（2026-10-21）：Worker 解码/分块插入期间在对应报文框上方显示细进度条
const { loading: reqLoading, begin: beginReqLoad } = usePacketSideLoading()
const { loading: resLoading, begin: beginResLoad } = usePacketSideLoading()

const requestBytes  = computed<Uint8Array>(() => textToBytes(currentRequest.value?.editedRequest ?? ''))
const responseBytes = computed<Uint8Array>(() => textToBytes(currentResponse.value?.editedResponse ?? ''))

function bytesToB64(bytes: Uint8Array): string {
  let binary = ''
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i])
  return btoa(binary)
}

// 报文原文（base64）→ 解码后的展示文本（共享编码链 packetCharset.ts，全 GUI 高亮编辑框统一）：
//   二进制包 → latin1 字节透明直显（无损，可尾部追加）；
//   文本包   → 按探测编码解码（显式页面编码 > 协议头 charset > HTML meta > 域名缓存 > 主进程探测）
async function decodePacketText(row: InterceptRow, side: 'request' | 'response'): Promise<string> {
  const b64 = side === 'request' ? row.RawRequestB64 : row.RawResponseB64
  // 2026-11-29：本包本侧显式编码（状态栏徽章）优先级最高；与扫描URL/重放同口径。
  // host 传入后：本包声明的编码会登记进全局域名表；无声明时按同域名编码兜底。
  const explicit = side === 'request' ? reqCharsetOverride.value : resCharsetOverride.value
  const r = await decodePacketInWorker(b64, {
    encoding: pageEncoding.value,
    charset: explicit,
    host: row.URL || row.Host,
    side,
  })
  row.binaryMode = r.binary
  // detectedCharset 回写显式选择（非 Auto 时）：放行/发送按同一编码编码回去（字节闭环）
  row.detectedCharset = explicit && !/^auto$/i.test(explicit) ? explicit : r.charset
  return r.text
}

// 编辑态文本 → 发送字节（共享编码链：按装载时的同一编码编码回去，字节闭环；
// Hex 视图与二进制包按 latin1 逐字节还原）
async function encodeSide(side: 'request' | 'response'): Promise<string> {
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  if (!row) return ''
  const dirty = side === 'request' ? row.requestDirty : row.responseDirty
  const rawB64 = side === 'request' ? row.RawRequestB64 : row.RawResponseB64
  if (!dirty) return rawB64
  const text = side === 'request' ? row.editedRequest : row.editedResponse
  const bytes = await encodePacketFromText(text, {
    charset: row.detectedCharset,
    binary: row.binaryMode,
    viaHex: side === 'request' ? row.requestViaHex : row.responseViaHex,
  })
  return bytesToB64(bytes)
}

// ================================================================
// 响应渲染：基于**解码后**的报文文本（与编辑器显示一致，中文不乱码），
// 拆出 body 段并注入 <base href> 修复相对路径；请求内容无渲染（POST 多为 JSON/表单）
// ================================================================
function buildRenderFromText(text: string, baseUrl: string, row?: InterceptRow): string {
  if (!text) return ''
  const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
  const idx = text.indexOf(sep)
  const body = idx >= 0 ? text.slice(idx + sep.length) : text
  if (!body.trim()) return ''
  // 2026-12-06（用户报障同类问题）：图片响应（Content-Type: image/*）渲染成图片，而不是把二进制正文
  // 当页面内容塞进 iframe（旧实现落到下面的 <pre> 分支，满屏乱码）。正文字节优先取**原始响应报文**
  // （未编辑时 RawResponseB64 就是当前显示的这一份）；用户改过正文（responseDirty）则按当前文本还原，
  // 还原不了给明确提示（文案由本组件传入：构建器也会跑在 Worker 里，那边没有翻译器）。
  // 头体分界与 packetHeaderText 同一口径（逐行找首个空行，正文 = 头段之后的全部文本）。
  const contentType = getHeaderValue(packetHeaderText(text), 'Content-Type')
  if (imageMimeTypeOf(contentType)) {
    const headerText = packetHeaderText(text)
    return buildImageRenderHtml(contentType, headerText ? text.slice(headerText.length) : text, {
      bodyBase64: () => (row && !row.responseDirty ? packetBodyBase64(row.RawResponseB64) : ''),
      lossyHint: t('common.renderImageLossy'),
    })
  }
  const baseTag = baseUrl ? `<base href="${escapeAttr(baseUrl)}">` : ''
  if (/<head[^>]*>/i.test(body)) return body.replace(/<head([^>]*)>/i, `<head$1>${baseTag}`)
  if (/<html[^>]*>/i.test(body)) return body.replace(/<html([^>]*)>/i, `<html$1><head>${baseTag}</head>`)
  // 2026-11-08：非 HTML body（JSON/纯文本，拦截 JSON API 响应的常态）不再原文直出——
  // 值里的 <script>/<!-- 会被 iframe 按 HTML 解析"吃掉"整段内容，表现为渲染空白。
  // JSON（{ / [ 开头，含内嵌标签的值）一律转义直显；无任何标签的按纯文本转义进 <pre>。
  const trimmed = body.trimStart()
  if (trimmed.startsWith('{') || trimmed.startsWith('[') || !/<[a-z!/][^>]*>/i.test(body)) {
    return `${baseTag}<pre style="margin:0;padding:10px 14px;white-space:pre-wrap;word-break:break-all;">${escapeHtmlText(body)}</pre>`
  }
  return baseTag + body
}

function escapeHtmlText(s: string): string {
  return (s || '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function escapeAttr(s: string): string {
  return (s || '').replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;')
}

const responseRenderHtml = computed<string>(() => {
  const row = currentResponse.value
  if (!row || !row.editedResponse) return ''
  return buildRenderFromText(row.editedResponse, row.URL, row)
})

// 报文字节大小（未编辑 = 原始字节数；已编辑 = 文本字符数 1:1 近似）
function sideSize(side: 'request' | 'response'): number {
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  if (!row) return 0
  const dirty = side === 'request' ? row.requestDirty : row.responseDirty
  if (dirty) return (side === 'request' ? row.editedRequest : row.editedResponse).length
  const b64 = side === 'request' ? row.RawRequestB64 : row.RawResponseB64
  if (!b64) return 0
  try { return atob(b64).length } catch { return 0 }
}
const requestSize  = computed(() => sideSize('request'))
const responseSize = computed(() => sideSize('response'))

// ── 本包本侧显式编码（2026-11-29）：状态栏徽章选择，优先级高于自动链；
//    row.detectedCharset 会随之回写，放行/发送按同一编码编码回去（字节闭环）。
const reqCharsetOverride = ref<string>('Auto')
const resCharsetOverride = ref<string>('Auto')
function onPickReqCharset(v: string): void {
  reqCharsetOverride.value = v || 'Auto'
  const row = currentRequest.value
  if (row && !row.requestDirty) row.editedRequest = ''   // 未手动编辑过才重解，避免覆盖用户输入
  void loadSide('request')
}
function onPickResCharset(v: string): void {
  resCharsetOverride.value = v || 'Auto'
  const row = currentResponse.value
  if (row && !row.responseDirty) row.editedResponse = ''
  void loadSide('response')
}

// ================================================================
// 编辑器内容装载：队头变化 / 切 tab 时重载（按探测编码解码显示）
// 直操 CodeMirror 实例（useHttpEditor 包装对象上没有 refresh，误用会 TypeError）
// ================================================================
function cmOf(side: 'request' | 'response'): any {
  const api = side === 'request' ? editor1 : editor2
  return api?.getEditor?.() ?? null
}

async function loadSide(side: 'request' | 'response'): Promise<void> {
  if (!editorsReady.value) return
  const cm = cmOf(side)
  if (!cm) return
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  // 2026-10-21：解码/分块插入期间在对应报文框上方显示「正在加载中…」
  const done = side === 'request' ? beginReqLoad() : beginResLoad()
  try {
    if (!row) {
      cm.setValue('')
      return
    }
    // 队头行初始化编辑态文本（智能解码显示），Hex/渲染/发送共用
    let text = ''
    if (side === 'request') {
      if (!row.requestDirty && !row.editedRequest) row.editedRequest = await decodePacketText(row, 'request')
      text = row.editedRequest || ''
    } else {
      if (!row.responseDirty && !row.editedResponse) row.editedResponse = await decodePacketText(row, 'response')
      text = row.editedResponse || ''
    }
    if (text.length > 2 * 1024 * 1024) {
      // 完整内容分块插入，避免 20MB 一次性建文档
      const api: any = side === 'request' ? editor1 : editor2
      if (api?.setValueProgressive) await api.setValueProgressive(text)
      else cm.setValue(text)
    } else {
      cm.setValue(text)
    }
    nextTick(() => { try { cm.refresh() } catch { /* 布局刷新失败不影响内容 */ } })
  } catch (e) {
    console.error('[拦截数据包] 编辑器装载失败:', e)
  } finally {
    done()
  }
}

// 队头变化（新包弹入/当前包被放行）→ 重载该方向编辑器（编码选择回到 Auto 跟随新包自动链）
watch(() => currentRequest.value?.key ?? '', () => { reqCharsetOverride.value = 'Auto'; void loadSide('request') })
watch(() => currentResponse.value?.key ?? '', () => { resCharsetOverride.value = 'Auto'; void loadSide('response') })

// 2026-11-11：设置 > 基础设置 > 页面编码变更 → 未编辑的队头报文立即按新编码重解。
// 用户已手动编辑过的一侧保持原文本（不覆盖编辑内容）。
watch(pageEncoding, () => {
  const req = currentRequest.value
  if (req && !req.requestDirty) req.editedRequest = ''
  const res = currentResponse.value
  if (res && !res.responseDirty) res.editedResponse = ''
  void loadSide('request')
  void loadSide('response')
})

function setActiveTab(tab: 'request' | 'response'): void {
  activeTab.value = tab
  nextTick(() => {
    editor1?.updateHeight()
    editor2?.updateHeight()
    void loadSide(tab) // 切 tab 时确保队头内容已装载并刷新布局
  })
}

function toggleRequestHex(): void  { requestViewMode.value  = requestViewMode.value === 'hex' ? 'normal' : 'hex' }
function toggleResponseHex(): void { responseViewMode.value = responseViewMode.value === 'hex' ? 'normal' : 'hex' }
function toggleResponseRender(): void { responseViewMode.value = responseViewMode.value === 'render' ? 'normal' : 'render' }

// 编辑器文本变化（normal 模式）→ 写回队头行编辑态
function wireEditorBytes(side: 'request' | 'response'): void {
  const api = side === 'request' ? editor1 : editor2
  if (!api) return
  api.onBytesChange((_newBytes: Uint8Array, newText: string) => {
    const row = side === 'request' ? currentRequest.value : currentResponse.value
    if (!row) return
    if (side === 'request') {
      row.editedRequest = newText
      row.requestDirty = true
      row.requestViaHex = false
    } else {
      row.editedResponse = newText
      row.responseDirty = true
      row.responseViaHex = false
    }
  })
}

function onHex1Change(newBytes: Uint8Array | string): void {
  const row = currentRequest.value
  if (!row) return
  row.editedRequest = newBytes instanceof Uint8Array ? bytesToLatin1(newBytes) : String(newBytes)
  row.requestDirty = true
  row.requestViaHex = true
}

function onHex2Change(newBytes: Uint8Array | string): void {
  const row = currentResponse.value
  if (!row) return
  row.editedResponse = newBytes instanceof Uint8Array ? bytesToLatin1(newBytes) : String(newBytes)
  row.responseDirty = true
  row.responseViaHex = true
}

// ================================================================
// 域名:端口（双击改真实目标）+ HTTP/HTTPS 协议切换（作用于请求槽队头）
// ================================================================
const editingHost = ref<boolean>(false)
const hostInput   = ref<string>('')
const hostEditRef = ref<any>(null)

const hostDisplay = computed<string>(() => currentRequest.value ? (currentRequest.value.hostOverride || currentRequest.value.Host) : '-')
const schemeDisplay = computed<string>(() => currentRequest.value ? (currentRequest.value.schemeOverride || currentRequest.value.TLS) : 'HTTP')

function startHostEdit(): void {
  if (!currentRequest.value) return
  hostInput.value = hostDisplay.value
  editingHost.value = true
  nextTick(() => hostEditRef.value?.focus?.())
}

function commitHostEdit(): void {
  if (!editingHost.value) return
  editingHost.value = false
  const row = currentRequest.value
  if (!row) return
  const val = hostInput.value.trim()
  row.hostOverride = val === row.Host ? '' : val // 与原始相同 = 还原
}

function cancelHostEdit(): void {
  editingHost.value = false
}

function toggleScheme(): void {
  const row = currentRequest.value
  if (!row) return
  const cur = row.schemeOverride || row.TLS
  row.schemeOverride = cur === 'HTTPS' ? 'HTTP' : 'HTTPS'
}

// ================================================================
// 编辑器右键菜单（请求/响应同一套，作用于右键所在方向）：
//   复制 / 粘贴 / 发送到重放模块 / 在光标处插入文件
// 右键时只把光标定位到鼠标位置（无选区时）——CM 默认右键不移动光标，
// 而「粘贴 / 在光标处插入文件」必须插在用户右键的地方。
// ★ 已有选区时绝不能 setCursor：会塌陷选区（2026-12-17 修复，见 preparePacketContextMenu）。
// ================================================================
const ctxMenu = reactive<{ show: boolean; x: number; y: number; side: 'request' | 'response' }>({
  show: false, x: 0, y: 0, side: 'request',
})

// ── 编码/解码 二级菜单（2026-10-31）：菜单每次打开重建 DOM ⇒ 开时挂、关时拆。
//    必须放在 ctxMenu 声明之后 —— watch 的 getter 在 setup 期立即求值（sfcIntegrity TDZ 守卫）。
const editorCtxMenuEl = ref<HTMLElement | null>(null)
watch(() => ctxMenu.show, (show: boolean) => {
  if (!show) { detachPacketCodecRows(); return }
  nextTick(() => {
    if (!editorCtxMenuEl.value) return
    attachPacketCodecRows(editorCtxMenuEl.value, {
      getCm: () => cmOf(ctxMenu.side),
      isEnabled: () => {
        const cm: any = cmOf(ctxMenu.side)
        return !!cm && !!(cm.somethingSelected && cm.somethingSelected())
      },
      onPick: () => { ctxMenu.show = false },
    })
  })
})

function ctxSideRow(side: 'request' | 'response'): InterceptRow | null {
  return side === 'request' ? currentRequest.value : currentResponse.value
}

// 全局关闭（document mousedown / Esc / 窗口失焦）
function closeCtxMenu(): void {
  ctxMenu.show = false
}
function onGlobalKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape') closeCtxMenu()
}

function openCtxMenu(side: 'request' | 'response', e: MouseEvent): void {
  const cm = cmOf(side)
  if (!cm) return
  // 2026-12-17：旧实现无条件 setCursor 把用户选中的一段字符塌陷成光标 ⇒
  // 右键菜单的「编码/解码」置灰、「剪切」失效。统一走共享 helper：有选区保留，无选区才定位光标。
  preparePacketContextMenu(cm, e)
  cm.focus()
  ctxMenu.side = side
  // 视口边缘防溢出（菜单约 230x200px）
  ctxMenu.x = Math.max(0, Math.min(e.clientX, window.innerWidth - 240))
  ctxMenu.y = Math.max(0, Math.min(e.clientY, window.innerHeight - 220))
  ctxMenu.show = true
}

// 编辑器创建后给 CM wrapper 挂右键监听（请求/响应各一）
function bindCtxMenu(side: 'request' | 'response'): void {
  const cm = cmOf(side)
  if (!cm) return
  cm.getWrapperElement().addEventListener('contextmenu', (e: MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    openCtxMenu(side, e)
  })
}

// 标准编辑动作（3.567）：撤销 / 剪切 / 全选 —— 命令实现全应用唯一一份
// （`js/utils/httpEditMenu.ts`；撤销/全选走 CodeMirror 自带命令，与 Ctrl+Z / Ctrl+A 同源）。
/** 当前右键方向是否有选区（决定「剪切」可用性） */
const ctxHasSel = computed<boolean>(() => {
  void ctxMenu.show // 每次打开都重算实时选区（否则同侧再次打开会读到上次缓存）
  const cm: any = cmOf(ctxMenu.side)
  try { return !!cm && cm.somethingSelected() } catch { return false }
})
/** 当前右键方向是否可撤销（CodeMirror 撤销栈非空） */
const ctxCanUndo = computed<boolean>(() => {
  void ctxMenu.show
  const cm: any = cmOf(ctxMenu.side)
  try { return !!cm && cm.historySize().undo > 0 } catch { return false }
})

function ctxUndo(): void {
  ctxMenu.show = false
  editUndo(cmOf(ctxMenu.side))
}
async function ctxCut(): Promise<void> {
  ctxMenu.show = false
  if (!(await editCut(cmOf(ctxMenu.side)))) {
    $alert.error(t('common.error'), t('common.copyFailed'))
  }
}
function ctxSelectAll(): void {
  ctxMenu.show = false
  editSelectAll(cmOf(ctxMenu.side))
}

// 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
//（utils/packetJsonFormat.ts）——只处理 Body 部分（Header 原样保留），紧凑↔格式化自动切换；
// 非 JSON 静默忽略（与重放一致），作用于右键所在方向（ctxMenu.side）的编辑器。
function ctxFormatJson(): void {
  ctxMenu.show = false
  const cm: any = cmOf(ctxMenu.side)
  if (!cm) return
  const r = formatPacketJsonText(cm.getValue() || '')
  if (!r) return
  cm.setValue(r.text)
}

// 复制：有选区复制选区，无选区复制整份报文
async function ctxCopy(): Promise<void> {
  const cm = cmOf(ctxMenu.side)
  ctxMenu.show = false
  if (!cm) return
  const text = cm.somethingSelected() ? cm.getSelection() : cm.getValue()
  if (!text) { $alert.warning(t('common.tip'), t('NewWebTask.InterceptCopyEmpty')); return }
  try {
    await navigator.clipboard.writeText(text)
    $alert.success(t('NewWebTask.InterceptCtxCopy'), t('NewWebTask.InterceptCopyOk'), 2000)
  } catch {
    $alert.error(t('common.error'), t('NewWebTask.InterceptCopyFailed'))
  }
}

// 粘贴：剪贴板文本插入光标处（有选区时替换选区；change 回调自动标记 dirty）
async function ctxPaste(): Promise<void> {
  const cm = cmOf(ctxMenu.side)
  ctxMenu.show = false
  if (!cm) return
  let text = ''
  try { text = await navigator.clipboard.readText() } catch {
    $alert.error(t('common.error'), t('NewWebTask.InterceptPasteFailed'))
    return
  }
  if (!text) { $alert.warning(t('common.tip'), t('NewWebTask.InterceptPasteEmpty')); return }
  cm.replaceSelection(text)
}

/**
 * 发送到重放模块：把数据包交给「数据包重放」（App tab 6，常驻挂载始终在监听）。
 * 编码安全：全程只传 **base64 原始字节**（eventBus 是渲染进程内存事件，无编码转换），
 * 重放端 receivePacket 走 rawBase64 → Uint8Array 还原，二进制包逐字节无损。
 * 请求内容 = 当前编辑后的请求包（与「发送」按钮同链：未编辑 = 原始包）；
 * 响应内容 = 该响应对应的请求包（节点推送响应时自带完整请求报文，单独发响应没有意义）。
 */
async function ctxSendToReplay(): Promise<void> {
  const side = ctxMenu.side
  ctxMenu.show = false
  const row = ctxSideRow(side)
  if (!row) return
  let b64 = ''
  if (side === 'request') {
    b64 = await encodeSide('request')
  } else {
    b64 = row.RawRequestB64
    if (!b64) {
      $alert.warning(t('common.tip'), t('NewWebTask.InterceptReplayNoReq'))
      return
    }
  }
  const bytes = b64ToBytes(b64)
  if (!bytes || bytes.length === 0) {
    $alert.warning(t('common.tip'), t('NewWebTask.InterceptReplayNoReq'))
    return
  }
  eventBus.emit('newTask:sendToReplayRaw', {
    Domain: row.Host,
    URL: row.URL,
    Method: row.Method || 'GET',
    Proto: row.TLS || 'HTTP',
    requestText: bytesToText(bytes), // latin1 兜底文本（receivePacket 非空校验用，最终按 rawBase64 重算）
    rawBase64: b64,                  // ← 唯一真实数据：base64 原始字节，跨组件传递不损坏
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签（App.vue tab 6）
  $alert.success(t('NewWebTask.InterceptReplayTitle'), t('NewWebTask.InterceptReplaySent'), 2500)
}

/**
 * 发送到爆破列表（2026-10-05）：把当前请求包交给「爆破列表」（App tab 8100）当模板。
 * 只发**请求**（爆破是对请求做变量替换，响应没有意义）；带 base64 原始字节，
 * 由爆破模块按字节透明还原（与编辑器显示口径一致）。
 * 与「发送到重放模块」的分工一致：本组件只 emit + 切页签，报文由目标模块自己在 eventBus 上收。
 */
async function ctxSendToBrute(): Promise<void> {
  const side = ctxMenu.side
  ctxMenu.show = false
  const row = ctxSideRow(side)
  if (!row) return
  let b64 = ''
  if (side === 'request') {
    b64 = await encodeSide('request')
  } else {
    b64 = row.RawRequestB64
    if (!b64) {
      $alert.warning(t('common.tip'), t('NewWebTask.InterceptReplayNoReq'))
      return
    }
  }
  const bytes = b64ToBytes(b64)
  if (!bytes || bytes.length === 0) {
    $alert.warning(t('common.tip'), t('NewWebTask.InterceptReplayNoReq'))
    return
  }
  eventBus.emit('newTask:sendToBrute', {
    Domain: row.Host,
    URL: row.URL,
    Method: row.Method || 'GET',
    Proto: row.TLS || 'HTTP',
    requestText: bytesToText(bytes),   // 兜底文本（模块非空校验用）
    rawBase64: b64,                    // 唯一真实数据：base64 原始字节
    isHttps: /https/i.test(String(row.TLS || '')),
  })
  window.dispatchEvent(new CustomEvent('ai-goto-brute'))   // 切到「爆破列表」页签（App.vue tab 8100）
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

/**
 * 在光标处插入文件：selectFile → 读字节 → 识别文件编码 → 插入光标处。
 * 编码闭环（与 packetCharset 的装载/发送链一致）：
 *   二进制包（编辑器=latin1 字节透明）或二进制文件 → latin1 逐字节插入/整包重载，发送逐字节还原；
 *   文本包 + 文本文件 → 文件按识别编码解码为字符插入，发送时随包同一编码编码回字节；
 *   文本包 + 二进制文件 → 光标前后文本按包编码编码回字节后拼接文件原始字节，
 *     整包切 latin1 字节透明装载（binaryMode+viaHex，发送 100% 无损，文本部分等同 Hex 视图直显）。
 */
async function ctxInsertFile(): Promise<void> {
  const side = ctxMenu.side
  ctxMenu.show = false
  const row = ctxSideRow(side)
  const cm = cmOf(side)
  if (!row || !cm) return
  const filePath: string | null = await window.api?.replay?.selectFile()
  if (!filePath) return
  let bytes = new Uint8Array()
  try {
    bytes = (await readFileBytes(filePath)).bytes
  } catch (e: any) {
    $alert.error(t('NewWebTask.InterceptInsertFileTitle'), `${t('NewWebTask.InterceptInsertFileFailed')}${e?.message ? ': ' + e.message : ''}`)
    return
  }
  if (bytes.length === 0) {
    $alert.warning(t('NewWebTask.InterceptInsertFileTitle'), t('NewWebTask.InterceptInsertFileEmpty'))
    return
  }
  if (bytes.length > FILE_INSERT_MAX_BYTES) {
    $alert.warning(t('NewWebTask.InterceptInsertFileTitle'), t('NewWebTask.InterceptInsertFileTooLarge'))
    return
  }

  // 文件编码识别：BOM → UTF-8 严格校验 → 主进程探测 → UTF-8 兜底（decodeFileBytes 内部顺序）
  let probed = ''
  try { probed = await DetectEncoding('', bytes.subarray(0, 40960)) } catch { /* 探测失败走兜底 */ }
  const fileBinary = looksBinary(bytes, '')
  const dec = decodeFileBytes(bytes, probed, fileBinary)

  if (row.binaryMode) {
    // 二进制包：编辑器文本就是原始字节（latin1 透明），文件字节按 latin1 文本原位插入
    cm.replaceSelection(dec.text)
    return
  }
  if (!fileBinary) {
    // 文本包 + 文本文件：插入解码后的字符文本，发送时随包同一编码编码回字节（文本语义）
    cm.replaceSelection(dec.text)
    return
  }
  // 文本包 + 二进制文件：字节级插入 + 整包切 latin1 字节透明
  const cursorIdx = cm.indexFromPos(cm.getCursor())
  const fullText = cm.getValue()
  const packHeader = splitHeaderText(fullText)
  const head = await encodePacketFromText(fullText.slice(0, cursorIdx), { charset: row.detectedCharset, headerText: packHeader })
  const tail = await encodePacketFromText(fullText.slice(cursorIdx), { charset: row.detectedCharset, headerText: packHeader })
  const mergedText = bytesToText(joinBytes(head, bytes, tail))
  if (side === 'request') {
    row.editedRequest = mergedText
    row.requestDirty = true
    row.requestViaHex = true
  } else {
    row.editedResponse = mergedText
    row.responseDirty = true
    row.responseViaHex = true
  }
  row.binaryMode = true
  row.detectedCharset = ''
  cm.setValue(mergedText) // origin=setValue 不会触发 change 回调，dirty 已手动标记
}

// ================================================================
// 动作：发送 / 丢弃 / 下一个（作用于当前 tab 方向的队头包）
// ================================================================
async function sendCurrent(): Promise<void> {
  const side = activeTab.value
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  if (!row) return
  const data: Record<string, unknown> = {
    TaskIde: props.webTaskConf.TaskIde,
    FlowId: row.FlowId,
    Direction: side,
    Action: 'forward',
  }
  if (side === 'request') {
    data.RawRequest = await encodeSide('request')
    // 域名端口/协议覆盖：与原始不同才下发（节点在报文写回后应用到真实目标）
    if (row.hostOverride && row.hostOverride !== row.Host) data.NewHost = row.hostOverride
    if (row.schemeOverride && row.schemeOverride !== row.TLS) data.NewScheme = row.schemeOverride
  } else {
    data.RawResponse = await encodeSide('response')
  }
  sendAction(data)
  dequeueSide(side)
  autoSwitchTab(side)
}

function skipCurrent(): void {
  const side = activeTab.value
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  if (!row) return
  // 「下一个」= 不带修改原样放行，跳到下一个抓到的数据包
  sendAction({ TaskIde: props.webTaskConf.TaskIde, FlowId: row.FlowId, Direction: side, Action: 'forward' })
  dequeueSide(side)
  autoSwitchTab(side)
}

function dropCurrent(): void {
  const side = activeTab.value
  const row = side === 'request' ? currentRequest.value : currentResponse.value
  if (!row) return
  sendAction({ TaskIde: props.webTaskConf.TaskIde, FlowId: row.FlowId, Direction: side, Action: 'drop' })
  dequeueSide(side)
  // 丢弃不跳转：同方向的下一个包自动弹入编辑器
}

function dequeueSide(side: 'request' | 'response'): void {
  if (side === 'request') requestQueue.value = dequeueInterceptRow(requestQueue.value)
  else responseQueue.value = dequeueInterceptRow(responseQueue.value)
}

// 发送/下一个后 tab 自动跳转：当前方向放行后，对立方向即将有包被拦截
// （请求放行 → 它的响应会进入「响应内容」；响应放行 → 浏览器的下一个请求进入「请求内容」）。
// 对立方向未开启捕获时保持当前 tab（下一个包仍在同方向）。
function autoSwitchTab(actionSide: 'request' | 'response'): void {
  const other = actionSide === 'request' ? 'response' : 'request'
  const otherCapturing = other === 'request' ? capturingRequest.value : capturingResponse.value
  if (otherCapturing) activeTab.value = other
}

function sendAction(data: Record<string, unknown>): void {
  const engineUUID = props.webTaskConf.SelectedEngine
  if (!engineUUID) {
    $alert.warning(t('NewWebTask.SelectEngineFirst'), t('NewWebTask.SelectNodeFirst'))
    return
  }
  void window.api?.TcpSend('MainGui', 'mitmInterceptAction', engineUUID, '', JSON.stringify({
    CommandA: 'mitmInterceptAction',
    Data: data,
  }))
}

// ================================================================
// 开关 / 启动拦截 / 停止拦截
// ================================================================
function onCaptureSwitchChange(): void {
  // 拦截进行中：开关即时下发热更新；未开启时仅本地记忆，启动时一并下发
  if (intercepting.value) sendEnable(true)
}

function toggleIntercept(): void {
  if (!props.isListening) {
    $alert.warning(t('NewWebTask.InterceptNeedListenTitle'), t('NewWebTask.InterceptNeedListen'))
    return
  }
  if (!props.webTaskConf.SelectedEngine) {
    $alert.warning(t('NewWebTask.SelectEngineFirst'), t('NewWebTask.SelectNodeFirst'))
    return
  }
  const next = !intercepting.value
  if (next) {
    // 开启前清空旧队列（旧包已被节点放行，避免误导）
    requestQueue.value = []
    responseQueue.value = []
  }
  sendEnable(next)
  intercepting.value = next
}

function sendEnable(enable: boolean): void {
  const engineUUID = props.webTaskConf.SelectedEngine
  if (!engineUUID) return
  void window.api?.TcpSend('MainGui', 'mitmInterceptEnable', engineUUID, '', JSON.stringify({
    CommandA: 'mitmInterceptEnable',
    Data: {
      TaskIde: props.webTaskConf.TaskIde,
      Enable: enable,
      CaptureRequest: capturingRequest.value,
      CaptureResponse: capturingResponse.value,
    },
  }))
}

// ================================================================
// TCP 订阅：mitmInterceptData（待拦截包）/ mitmInterceptResult（回执）
// ================================================================
let unsubscribeTcp: (() => void) | null = null

function onTcpMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: unknown): void {
  try {
    if (!data) return
    let strData: string
    const decoder = new TextDecoder('utf-8')
    if (typeof data === 'string') strData = data
    else if (data instanceof Uint8Array || Array.isArray(data)) strData = decoder.decode(new Uint8Array(data as ArrayBuffer))
    else return

    const msg = safeParseMessage(strData)
    if (!msg) return

    if (msg.CommandA === 'mitmInterceptData') {
      const pkt = msg.Data as MitmInterceptPacket | undefined
      if (!pkt || !pkt.FlowId) return
      if (pkt.TaskIde !== props.webTaskConf.TaskIde) return
      const row = packetToRow(pkt)
      // 请求包直接进「请求内容」、响应包直接进「响应内容」（FIFO，队头显示）
      if (pkt.Direction === 'response') responseQueue.value = enqueueInterceptRow(responseQueue.value, row)
      else requestQueue.value = enqueueInterceptRow(requestQueue.value, row)
    } else if (msg.CommandA === 'mitmInterceptResult') {
      const res = msg.Data as MitmInterceptResult | undefined
      if (!res) return
      if (res.TaskIde && res.TaskIde !== props.webTaskConf.TaskIde) return
      if (res.FlowId) {
        // 节点已没有这个挂起包（超时放行/停止拦截）：直接出队
        const key = `${res.FlowId}|${res.Direction || ''}`
        requestQueue.value = removeInterceptRow(requestQueue.value, key)
        responseQueue.value = removeInterceptRow(responseQueue.value, key)
        return
      }
      // 开关回执：以节点确认的为准（防指令丢失按钮错位）
      if (res.OK && res.Enable !== undefined) intercepting.value = res.Enable
      if (!res.OK && res.Enable !== undefined) {
        intercepting.value = false
        $alert.error(t('common.error'), res.Message || t('NewWebTask.InterceptEnableFailed'))
      }
    }
  } catch (err) {
    console.error('[拦截数据包] 消息处理异常:', err)
  }
}

// ================================================================
// 状态横条辅助：暂停用时（节点暂停时刻至今，1s 刷新）/ 包大小 / 状态码短语
// ================================================================
const nowTick = ref<number>(Date.now())
let tickTimer: ReturnType<typeof setInterval> | null = null

function pausedFor(queuedAt: number): string {
  if (!queuedAt) return '-'
  const sec = Math.max(0, Math.floor((nowTick.value - queuedAt) / 1000))
  if (sec < 60) return `${sec}s`
  return `${Math.floor(sec / 60)}m${sec % 60}s`
}

/** 包到达时间（2026-11-28 状态栏统一展示「最后请求」）：Unix 毫秒 → 本地时间串 */
function formatQueueTime(queuedAt: number): string {
  if (!queuedAt) return '-'
  try {
    return new Date(queuedAt).toLocaleString()
  } catch {
    return String(queuedAt)
  }
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

const STATUS_TEXT: Record<number, string> = {
  100: 'Continue', 101: 'Switching Protocols', 200: 'OK', 201: 'Created', 202: 'Accepted',
  204: 'No Content', 206: 'Partial Content', 301: 'Moved Permanently', 302: 'Found', 303: 'See Other',
  304: 'Not Modified', 307: 'Temporary Redirect', 308: 'Permanent Redirect', 400: 'Bad Request',
  401: 'Unauthorized', 403: 'Forbidden', 404: 'Not Found', 405: 'Method Not Allowed',
  408: 'Request Timeout', 413: 'Payload Too Large', 429: 'Too Many Requests',
  500: 'Internal Server Error', 501: 'Not Implemented', 502: 'Bad Gateway',
  503: 'Service Unavailable', 504: 'Gateway Timeout',
}

function statusText(code: number): string {
  const phrase = STATUS_TEXT[code] || ''
  return phrase ? `${code} ${phrase}` : `${code}`
}

function statusCodeClass(code: number): string {
  if (!code) return ''
  if (code >= 200 && code < 300) return 'status-2xx'
  if (code >= 300 && code < 400) return 'status-3xx'
  if (code >= 400 && code < 500) return 'status-4xx'
  if (code >= 500) return 'status-5xx'
  return ''
}

// ================================================================
// 生命周期
// ================================================================
onMounted(async (): Promise<void> => {
  // 3.567：关掉 useHttpEditor 的内置编辑菜单 —— 本页签有自己的右键菜单（已把标准编辑动作挂进去）
  editor1 = useHttpEditor(editorElement1, { editorHeight, readonly: false, editMenu: false })
  editor2 = useHttpEditor(editorElement2, { editorHeight, readonly: false, editMenu: false })
  // 创建带重试：面板初始处于 v-show 隐藏/时序抖动时 fromTextArea 可能拿不到 textarea
  const createWithRetry = async (api: any, label: string): Promise<boolean> => {
    for (let i = 0; i < 3; i++) {
      await api.createEditor()
      if (api.getEditor()) return true
      await nextTick()
    }
    console.error(`[拦截数据包] ${label}编辑器创建失败`)
    return false
  }
  await createWithRetry(editor1, '请求')
  await createWithRetry(editor2, '响应')
  wireEditorBytes('request')
  wireEditorBytes('response')
  bindCtxMenu('request')
  bindCtxMenu('response')
  editorsReady.value = true
  // 兜底：包可能在编辑器创建前已到达
  loadSide('request')
  loadSide('response')

  unsubscribeTcp = tcpBus.on('*', onTcpMessage)

  // 右键菜单全局关闭（冒泡阶段监听：菜单容器 @mousedown.stop 阻断，编辑器内点击可正常关闭）
  document.addEventListener('mousedown', closeCtxMenu)
  window.addEventListener('keydown', onGlobalKeydown)
  window.addEventListener('blur', closeCtxMenu)

  tickTimer = setInterval(guardVisible(() => { nowTick.value = Date.now() }), 1000)
})

onUnmounted((): void => {
  if (unsubscribeTcp) { unsubscribeTcp(); unsubscribeTcp = null }
  if (tickTimer) { clearInterval(tickTimer); tickTimer = null }
  document.removeEventListener('mousedown', closeCtxMenu)
  window.removeEventListener('keydown', onGlobalKeydown)
  window.removeEventListener('blur', closeCtxMenu)
  editor1?.destroyEditor()
  editor2?.destroyEditor()
})

// 父组件切到本 tab 时刷新编辑器布局并重载队头（v-show 隐藏期间 CodeMirror 需要 refresh）
async function refresh(): Promise<void> {
  await nextTick()
  editor1?.updateHeight()
  editor2?.updateHeight()
  loadSide('request')
  loadSide('response')
}

defineExpose({ refresh })
</script>

<style src="@/components/css/NewWebTask/InterceptTab.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
