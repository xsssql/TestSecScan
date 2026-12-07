<!-- WebSocketTab.vue — WebSocket 协议子选项卡 -->
<!-- 功能：表格展示 + 可调节高度分割线 + 请求/响应编辑器（无 Hex 功能） -->
<!--
  StatusType 含义（来自 Go 后端 WebSocketTraffic.StatusType）：
    0 = 建立连接（握手，有完整请求/响应协议头）
    1 = 发送数据（客户端 → 服务器，只显示消息体）
    2 = 接收数据（服务器 → 客户端，只显示消息体）
    3 = 关闭连接

  ⚠️ 核心设计原则：
    - editor1 / editor2 的 textarea 始终保留在 DOM 中（v-show 控制外层容器显隐）
      而非 v-if，防止 CodeMirror 因条件渲染销毁 DOM 而实例失效，导致编辑器无内容显示。
    - wsEditorMode 计算属性驱动整个下半部分布局切换。
    - 关闭提示面板 / 空占位面板 均绑定 wsInputAreaHeight，保证分割线拖动生效。
    - 搜索通过 wsFilteredData 计算属性过滤，搜索范围覆盖所有可见字段 +
      发送/接收消息 base64 解码后的文本内容。
-->
<template>
  <div class="ws-tab-container">

    <!-- ===== 搜索栏（只有搜索，无添加URL和过滤器） ===== -->
    <div class="form-row">
      <div class="form-group-horizontal">
        <input
            v-model="wsSearchText"
            type="text"
            class="form-input-search"
            :placeholder="$t('common.wsSearchPlaceholder')"
            @input="onWsSearch"
            @keydown.enter="onWsSearch"
        >
        <button class="ws-search-btn" @click="onWsSearch">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          {{ $t('common.search') }}
        </button>
        <!-- 搜索结果计数提示 -->
        <span v-if="wsSearchText" class="ws-search-count">
          {{ wsFilteredData.length }} / {{ props.WebsocketTaskListTableData.length }} 条
        </span>
      </div>
    </div>

    <!-- ===== 进度条 ===== -->
    <div class="progress-container">
      <div class="progress-bar progress-high" style="width:0%"></div>
    </div>

    <!-- ===== 数据表格区域 ===== -->
    <div class="table-section">
      <div
          class="table-container"
          ref="wsTableContainerRef"
          :style="{ height: wsTableHeight + 'px', overflow: 'auto' }"
          @scroll="onWsTableScroll"
          @contextmenu.prevent="showWsContextMenu($event)"
      >
        <table class="data-table" style="table-layout:fixed;">
          <thead class="table-header">
          <tr>
            <!-- checkbox 列 -->
            <th class="checkbox-column" :style="{ width: wsCheckboxColWidth + 'px' }">
              <div class="checkbox-wrapper">
                <!-- 受控全选框（2026-11-07）：视觉由数据驱动，与 HTTP_ScanUrl 同修（原裸 checkbox 视觉自翻+toggle 叠加会反向） -->
                <input type="checkbox" :checked="wsIsAllSelected" :indeterminate="wsIsIndeterminate" @change="wsSelectAll" />
                <span class="column-title">ID</span>
              </div>
              <div class="resize-handle" @mousedown.stop="onWsResizeCheckboxCol" :title="$t('common.dragColumnWidth')"></div>
            </th>

            <th
                v-for="column in wsVisibleColumns"
                :key="column.key"
                :style="{ width: column.width }"
                class="table-column"
            >
              <span style="pointer-events:none; user-select:none;">{{ column.labelKey ? $t(column.labelKey) : column.label }}</span>
              <div
                  class="resize-handle"
                  @mousedown.stop="onWsResizeStart($event, wsTableColumns.indexOf(column))"
                  :title="$t('common.dragColumnWidth')"
              ></div>
            </th>

            <!-- 列设置按钮 -->
            <th class="column-setting-th" style="width:36px; padding:0; text-align:center; position:relative;">
              <button class="column-setting-btn" @click.stop="wsShowColumnMenu = !wsShowColumnMenu" :title="$t('common.columnSettings')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="3"/>
                  <path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/>
                </svg>
              </button>
              <div v-show="wsShowColumnMenu" class="column-setting-menu" @click.stop>
                <div class="column-setting-title">{{ $t('common.showColumns') }}</div>
                <label v-for="col in wsTableColumns" :key="col.key" class="column-setting-item">
                  <input type="checkbox" v-model="col.visible" />
                  <span>{{ col.labelKey ? $t(col.labelKey) : col.label }}</span>
                </label>
              </div>
            </th>
          </tr>
          </thead>

          <tbody class="table-body">
          <!-- 虚拟滚动：顶部撑高 spacer -->
          <tr v-if="wsVirtualInfo.offsetTop > 0" :style="{ height: wsVirtualInfo.offsetTop + 'px' }" aria-hidden="true">
            <td :colspan="wsVisibleColumns.length + 2" style="padding:0; border:none;"></td>
          </tr>

          <!-- 只渲染可见行 -->
          <tr
              v-for="item in wsVirtualRows"
              :key="item.IdeTraffic"
              class="table-row"
              :class="{
                'row-hover':          wsHoverRow === item.IdeTraffic,
                'row-selected':       wsCurrentRow && wsCurrentRow.IdeTraffic === item.IdeTraffic,
                'row-status-connect': item.StatusType === 0,
                'row-status-send':    item.StatusType === 1,
                'row-status-recv':    item.StatusType === 2,
                'row-status-close':   item.StatusType === 3,
              }"
              @mouseover="wsHoverRow = item.IdeTraffic"
              @mouseleave="wsHoverRow = null"
              @click="wsGetSelectRow(item.IdeTraffic)"
              style="cursor:pointer; height:33px;"
              :title="$t('common.clickForDetail')"
          >
            <td class="checkbox-cell" :style="{ width: wsCheckboxColWidth + 'px' }">
              <input type="checkbox" v-model="item.Selected" @click.stop />
              <span class="row-number">{{ wsFilteredData.indexOf(item) + 1 }}</span>
            </td>

            <td v-for="column in wsVisibleColumns" :key="column.key" class="data-cell">

              <!-- StatusType 图标徽章列 -->
              <template v-if="column.key === 'StatusType'">
                  <span :class="['ws-status-badge', wsStatusClass(item.StatusType)]" :title="wsStatusText(item.StatusType)">
                    <!-- 0: 建立连接 — 链接图标（绿色） -->
                    <svg v-if="item.StatusType === 0" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
                      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
                    </svg>
                    <!-- 1: 发送数据 — 向上箭头（橙色） -->
                    <svg v-else-if="item.StatusType === 1" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <line x1="12" y1="19" x2="12" y2="5"/>
                      <polyline points="5 12 12 5 19 12"/>
                    </svg>
                    <!-- 2: 接收数据 — 向下箭头（蓝色） -->
                    <svg v-else-if="item.StatusType === 2" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <line x1="12" y1="5" x2="12" y2="19"/>
                      <polyline points="19 12 12 19 5 12"/>
                    </svg>
                    <!-- 3: 关闭连接 — X圆圈（红色） -->
                    <svg v-else-if="item.StatusType === 3" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <circle cx="12" cy="12" r="10"/>
                      <line x1="15" y1="9" x2="9" y2="15"/>
                      <line x1="9" y1="9" x2="15" y2="15"/>
                    </svg>
                    <span class="ws-status-text">{{ wsStatusText(item.StatusType) }}</span>
                  </span>
              </template>

              <!-- StatusCode 特殊着色 -->
              <span v-else-if="column.key === 'StatusCode'" :class="statusCodeClass(item.StatusCode)">
                  {{ item[column.key] }}
                </span>

              <template v-else>{{ item[column.key] }}</template>
            </td>
            <td style="width:36px;"></td>
          </tr>

          <!-- 底部撑高 spacer -->
          <tr
              :style="{ height: Math.max(0, wsVirtualInfo.totalHeight - wsVirtualInfo.offsetTop - wsVirtualRows.length * WS_ITEM_HEIGHT) + 'px' }"
              aria-hidden="true"
          >
            <td :colspan="wsVisibleColumns.length + 2" style="padding:0; border:none;"></td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ===== 可拖动分割线（调整表格/编辑器高度） ===== -->
    <div class="resize-divider" @mousedown="wsStartDrag">
      <div class="divider-handle"></div>
    </div>

    <!--
      =====================================================================
      编辑区域布局说明：
        ⚠️ 所有区域（编辑器、关闭提示、空占位）均绑定 wsInputAreaHeight，
           保证分割线拖动时高度同步变化。
        ⚠️ editor1 / editor2 始终保留在 DOM 中（v-show 控制整体容器）。
      =====================================================================
    -->

    <!-- 子导航 Tab（仅 handshake 模式显示） -->
    <nav class="sub-navigation" v-show="wsEditorMode === 'handshake'">
      <div class="sub-tabs" style="align-items:center;">
        <template v-if="!wsIsSplitView">
          <!-- 握手请求头 tab -->
          <button class="sub-tab" :class="{ active: wsActiveTab === 'request' }" @click="wsSetActiveTab('request')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="22" y1="2" x2="11" y2="13"/>
              <polygon points="22 2 15 22 11 13 2 9 22 2"/>
            </svg>
            {{ $t('common.wsHandshakeReq') }}
          </button>
          <!-- 握手响应头 tab -->
          <button class="sub-tab" :class="{ active: wsActiveTab === 'response' }" @click="wsSetActiveTab('response')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 16 12 20 8 16"/>
              <line x1="12" y1="4" x2="12" y2="20"/>
            </svg>
            {{ $t('common.wsHandshakeResp') }}
          </button>
        </template>
        <!-- 分屏模式标题 -->
        <template v-else>
          <span class="split-label">{{ $t('common.wsHandshakeReq') }}</span>
          <div style="flex:1;"></div>
          <span class="split-label">{{ $t('common.wsHandshakeResp') }}</span>
        </template>

        <!-- 分屏切换按钮，永远在最右 -->
        <button
            class="sub-tab"
            :class="{ active: wsIsSplitView }"
            @click="wsToggleSplitView"
            :title="$t('common.splitCompare')"
            style="margin-left:auto; padding:6px 10px; flex-shrink:0;"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="9" height="18" rx="1"/>
            <rect x="13" y="3" width="9" height="18" rx="1"/>
          </svg>
        </button>
      </div>
    </nav>

    <!-- 发送数据 标题栏 -->
    <div class="ws-single-header ws-single-header--send" v-show="wsEditorMode === 'send'">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
        <line x1="12" y1="19" x2="12" y2="5"/>
        <polyline points="5 12 12 5 19 12"/>
      </svg>
      <span>{{ $t('common.wsSend') }}</span>
    </div>

    <!-- 接收数据 标题栏 -->
    <div class="ws-single-header ws-single-header--recv" v-show="wsEditorMode === 'recv'">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
        <line x1="12" y1="5" x2="12" y2="19"/>
        <polyline points="19 12 12 19 5 12"/>
      </svg>
      <span>{{ $t('common.wsRecv') }}</span>
    </div>

    <!--
      ⚠️ 关闭连接提示：绑定 wsInputAreaHeight，分割线拖动时高度同步
    -->
    <div
        class="ws-close-tip"
        v-show="wsEditorMode === 'close'"
        :style="{ height: wsInputAreaHeight + 'px' }"
    >
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="#dc3545" stroke-width="2">
        <circle cx="12" cy="12" r="10"/>
        <line x1="15" y1="9" x2="9" y2="15"/>
        <line x1="9" y1="9" x2="15" y2="15"/>
      </svg>
      <span>{{ $t('common.wsClosed') }}</span>
      <span class="ws-close-tip-sub" v-if="wsCurrentRow">{{ wsCurrentRow.Domain }}{{ wsCurrentRow.URL }}</span>
    </div>

    <!--
      ⚠️ 未选中占位提示：绑定 wsInputAreaHeight，分割线拖动时高度同步
    -->
    <div
        class="ws-empty-editor"
        v-show="wsEditorMode === 'empty'"
        :style="{ height: wsInputAreaHeight + 'px' }"
    >
      <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#ced4da" stroke-width="1.5">
        <polyline points="17 1 21 5 17 9"/>
        <path d="M3 11V9a4 4 0 0 1 4-4h14"/>
        <polyline points="7 23 3 19 7 15"/>
        <path d="M21 13v2a4 4 0 0 1-4 4H3"/>
      </svg>
      <span>{{ $t('common.clickRowForMessage') }}</span>
    </div>

    <!--
      ⚠️ 编辑器容器：始终保留在 DOM 中（v-show 控制显隐），绑定 wsInputAreaHeight。
         这样 CodeMirror 实例不会因容器消失而失效，分割线拖动高度也能同步。
    -->
    <div
        class="content-editor"
        :class="wsIsSplitView ? 'content-editor-split' : 'content-editor-single'"
        :style="{ height: wsInputAreaHeight + 'px' }"
        v-show="wsEditorMode === 'handshake' || wsEditorMode === 'send' || wsEditorMode === 'recv'"
    >
      <!-- editor1 pane：handshake请求侧 / send单显 -->
      <div
          class="editor-pane"
          :class="{
          'pane-hidden':
            wsEditorMode === 'recv' ||
            (wsEditorMode === 'handshake' && !wsIsSplitView && wsActiveTab !== 'request')
        }"
          :style="wsIsSplitView ? { flex: wsLeftPaneFlex } : {}"
      >
        <div class="editor-wrapper" style="height:100%; position:relative;">
          <PacketLoadingBar :loading="wsReqLoading" />
          <!-- ⚠️ 始终在 DOM 中，useHttpEditor 挂载后不失效 -->
          <textarea ref="wsEditorElement1"></textarea>
        </div>
      </div>

      <!-- 垂直分割条（仅 handshake 分屏时显示） -->
      <div
          v-show="wsIsSplitView && wsEditorMode === 'handshake'"
          class="split-divider-vertical"
          @mousedown.prevent="wsStartHorizontalDrag"
      ></div>

      <!-- editor2 pane：handshake响应侧 / recv单显 -->
      <div
          class="editor-pane"
          :class="{
          'pane-hidden':
            wsEditorMode === 'send' ||
            (wsEditorMode === 'handshake' && !wsIsSplitView && wsActiveTab !== 'response')
        }"
          :style="wsIsSplitView ? { flex: wsRightPaneFlex } : {}"
      >
        <div class="editor-wrapper" style="height:100%; position:relative;">
          <PacketLoadingBar :loading="wsResLoading" />
          <textarea ref="wsEditorElement2"></textarea>
        </div>
      </div>
    </div>

    <!-- 底部状态栏（2026-11-28 统一组件）：当前握手包 状态/耗时/响应（WebSocketTraffic 无请求时间戳，
         「最后请求」仅在数据带上时自动出现）；statusbar-url = 当前行 URL（end 插槽） -->
    <PacketStatusBar
        v-show="wsEditorMode === 'handshake' || wsEditorMode === 'send' || wsEditorMode === 'recv'"
        boxed
        :status="wsCurrentRow?.StatusCode"
        :elapsed-ms="Number(wsCurrentRow?.ElapsedMs) || null"
        :response-size="Number(wsCurrentRow?.ResponseLength) || null"
    >
      <!-- 本包本侧编码（2026-11-29）：作用于 WebSocket 消息字节解码；握手头为节点原文不适用 -->
      <template #extra>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideRequest') }}
          <CharsetBadge
              :charset="''"
              :value="wsReqCharset"
              editable
              :title="$t('common.charsetTipRequest')"
              @change="onPickWsReqCharset"
          />
        </span>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideResponse') }}
          <CharsetBadge
              :charset="''"
              :value="wsResCharset"
              editable
              :title="$t('common.charsetTipResponse')"
              @change="onPickWsResCharset"
          />
        </span>
      </template>
      <template #end>
        <span v-if="wsCurrentRow" class="statusbar-url" :title="wsCurrentRow.URL || wsCurrentRow.Domain">{{ wsCurrentRow.URL || wsCurrentRow.Domain }}</span>
      </template>
    </PacketStatusBar>

    <!-- ===== WebSocket 右键上下文菜单 ===== -->
    <div
        v-show="wsContextMenuVisible"
        class="context-menu"
        :style="{ top: `${wsMenuY}px`, left: `${wsMenuX}px` }"
        v-ctx-fit
    >
      <ul class="menu-list">
        <!-- 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供） -->
        <li class="menu-item" @click="wsFormatJson">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>
            <rect x="8" y="2" width="8" height="4" rx="1"/>
          </svg>
          {{ $t('common.formatJson') }}
        </li>
        <li class="menu-sep"></li>
        <li class="menu-item" @click="wsSendToReplay">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="17 1 21 5 17 9"/>
            <path d="M3 11V9a4 4 0 0 1 4-4h14"/>
            <polyline points="7 23 3 19 7 15"/>
            <path d="M21 13v2a4 4 0 0 1-4 4H3"/>
          </svg>
          {{ $t('common.sendToReplay') }}
        </li>
        <li class="menu-item" @click="wsSendToBrute">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
            <polyline points="17 8 12 3 7 8"/>
            <line x1="12" y1="3" x2="12" y2="15"/>
          </svg>
          {{ $t('common.sendToBrute') }}
        </li>
        <li v-if="wsCanCloseConnection" class="menu-item" @click="wsCloseConnection">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M18.36 6.64a9 9 0 1 1-12.73 0"/>
            <line x1="12" y1="2" x2="12" y2="12"/>
          </svg>
          {{ $t('common.activeDisconnect') }}
        </li>
        <li class="menu-item danger" @click="wsClearData">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="3 6 5 6 21 6"/>
            <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/>
            <path d="M10 11v6"/><path d="M14 11v6"/>
            <path d="M9 6V4h6v2"/>
          </svg>
          {{ $t('common.clearData') }}
        </li>
      </ul>
    </div>

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import {
  ref,
  reactive,
  computed,
  onMounted,
  onUnmounted,
  onBeforeUnmount,
  nextTick,
  watch,
  type Ref,
  type ComputedRef
} from 'vue'

import { useHttpEditor } from "@/components/js/useHttpEditor"
// 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import PacketStatusBar from '@/components/common/PacketStatusBar.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import { eventBus }  from '@/components/js/utils/eventBus';
import { sendPacketToBrute, isHttpsFromUrl } from '@/components/js/utils/bruteSend';
import { decodeMaybeBase64Text } from '@/components/js/utils/replayPacketText';
import { $alert } from '@/components/js/utils/alert';
import { decodeBytesInWorker } from '@/components/js/utils/packetCodecClient.ts'
import { pageEncoding } from '@/components/js/utils/pageEncoding'
import tcpBus from '@/components/js/utils/tcpBus'

const { t } = useI18n()

// ============================================================
// ===== 类型定义 =============================================
// ============================================================

interface WebSocketTrafficItem {
  IdeTraffic?: string | number

  /** 连接标识（= 节点 go-mitmproxy Flow.Id，同一条连接的所有帧/关闭记录共享）。
   *  「主动断开」按它找到节点上仍在转发的连接。 */
  Id?: string

  StatusType: number

  Domain?: string
  URL?: string
  Method?: string
  RemoteIp?: string
  MIME?: string
  Proto?: string
  Title?: string

  StatusCode?: number | string
  RequestLength?: number | string
  ResponseLength?: number | string

  WebSocketSendMessage?: string
  WebSocketResponseMessage?: string

      [key: string]: unknown
}

interface GConfigType {
  PageEncoding?: string
      [key: string]: unknown
}

interface TableColumn {
  key: string
  /** 各语言通用的技术列名（Domain/URL/Method…），无需翻译 */
  label: string
  /** 需要翻译的列名：存**键**而不是译文 —— 本数组是模块级常量，若在此调 t()，
   *  译文会被固定在 setup 那一刻，切语言后列头不重译（真实缺陷：英文模式下仍是「类型」）。
   *  译文由模板的 $t(col.labelKey) 现算。 */
  labelKey?: string
  width: string
  visible: boolean
}

// ============================================================
// ===== 常量 =================================================
// ============================================================
const WS_ITEM_HEIGHT = 33  // 每行像素高度，需和 CSS tr 高度一致
const WS_BUFFER      = 10  // 虚拟滚动上下缓冲行数

// ============================================================
// ===== Props ================================================
// ============================================================
const props = defineProps<{
      cn: Record<string, unknown>  // 语言包

    /**
     * Go 后端推送的 WebSocket 流量数组，父组件维护。
     * StatusType: 0=建立连接 1=发送数据 2=接收数据 3=关闭连接
     * WebSocketSendMessage / WebSocketResponseMessage: Go []byte → JSON Base64 字符串
     */
    WebsocketTaskListTableData: WebSocketTrafficItem[]

/** 全局配置（含 PageEncoding 等） */
GConfig: GConfigType

/** 新建/编辑任务配置（TaskIde、SelectedEngine 等）——「主动断开」要带任务与节点 */
webTaskConf: Record<string, unknown>
}>()

// ============================================================
// ===== 表格基础状态 =========================================
// ============================================================
const wsSearchText: Ref<string>       = ref('')

const wsHoverRow = ref<string | number | null>(null)

const wsCurrentRow: Ref<WebSocketTrafficItem | null> = ref(null)   // 当前选中行

const wsCheckboxColWidth: Ref<number> = ref(80)

const wsShowColumnMenu: Ref<boolean>   = ref(false)

// 表格列定义（StatusType 列放最前，用图标徽章区分状态）
const wsTableColumns: TableColumn[] = reactive([
  { key: 'StatusType',     label: '',            labelKey: 'common.type', width: '90px',  visible: true  },
  { key: 'Domain',         label: 'Domain',    width: '150px', visible: true  },
  { key: 'URL',            label: 'URL',       width: '250px', visible: true  },
  { key: 'Method',         label: 'Method',    width: '70px',  visible: true  },
  { key: 'StatusCode',     label: 'Status',    width: '70px',  visible: true  },
  { key: 'MIME',           label: 'MIME',      width: '80px',  visible: true  },
  { key: 'RequestLength',  label: 'Req(B)',    width: '70px',  visible: true  },
  { key: 'ResponseLength', label: 'Resp(B)',   width: '70px',  visible: true  },
  { key: 'RemoteIp',       label: 'RemoteIP',  width: '130px', visible: true  },
  { key: 'ElapsedMs',      label: 'Time(ms)',  width: '90px',  visible: false },
])

const wsVisibleColumns: ComputedRef<TableColumn[]> = computed(() =>
    wsTableColumns.filter((c: TableColumn) => c.visible)
)

// ============================================================
// ===== 搜索过滤 =============================================
// ============================================================
/**
 * 搜索过滤数据：覆盖所有可见字段 + 发送/接收消息内容（base64 解码后文本）。
 * base64 解码为同步操作（仅做字符串包含检测），不调用 AutoToDecode。
 * 若要支持多编码搜索可在后续版本中改为异步索引。
 */
const wsFilteredData: ComputedRef<WebSocketTrafficItem[]> = computed(() => {
  const kw = wsSearchText.value.trim().toLowerCase()

  if (!kw) {
    return props.WebsocketTaskListTableData
  }

  return props.WebsocketTaskListTableData.filter((item: WebSocketTrafficItem) => {
    // 检查所有文本字段
    const textFields = [
      item.Domain,
      item.URL,
      item.Method,
      item.RemoteIp,
      item.MIME,
      item.Proto,
      item.Title,
      wsStatusText(item.StatusType),
      String(item.StatusCode ?? ''),
      String(item.RequestLength ?? ''),
      String(item.ResponseLength ?? ''),
    ]

    if (
        textFields.some(
            (f: unknown) => f && String(f).toLowerCase().includes(kw)
        )
    ) {
      return true
    }

    // 检查发送消息内容（base64 → 字符串）
    if (item.WebSocketSendMessage) {
      try {
        const decoded = atob(item.WebSocketSendMessage)

        if (decoded.toLowerCase().includes(kw)) {
          return true
        }
      } catch {
        /* 忽略解码错误 */
      }
    }

    // 检查接收消息内容（base64 → 字符串）
    if (item.WebSocketResponseMessage) {
      try {
        const decoded = atob(item.WebSocketResponseMessage)

        if (decoded.toLowerCase().includes(kw)) {
          return true
        }
      } catch {
        /* 忽略解码错误 */
      }
    }

    return false
  })
})

function onWsSearch(): void {
  // wsFilteredData 为响应式计算属性，wsSearchText 变化自动触发更新
  // 搜索时如当前选中行不在过滤结果中则清除选中
  if (wsCurrentRow.value) {
    const stillVisible = wsFilteredData.value.find(
        (item: WebSocketTrafficItem) =>
            item.IdeTraffic === wsCurrentRow.value?.IdeTraffic
    )

    if (!stillVisible) {
      wsCurrentRow.value = null

      wsEditor1?.setValue('')

      wsEditor2?.setValue('')
    }
  }
}

// ============================================================
// ===== StatusType 辅助 ======================================
// ============================================================

/** StatusType → 中文文本 */
function wsStatusText(type: number): string {
  const map: Record<number, string> = {
    0: t('common.establishConnection'),
    1: t('common.wsSendData'),
    2: t('common.wsRecvData'),
    3: t('common.closeConnection')
  }

  return map[type] ?? t('common.unknown')
}

/** StatusType → 徽章 CSS class（控制颜色） */
function wsStatusClass(type: number): string {
  const map: Record<number, string> = {
    0: 'ws-status--connect',
    1: 'ws-status--send',
    2: 'ws-status--recv',
    3: 'ws-status--close',
  }

  return map[type] ?? ''
}

// ============================================================
// ===== 编辑器模式（驱动下半部分布局）========================
// ============================================================
// 'empty' | 'handshake' | 'send' | 'recv' | 'close'
const wsEditorMode: ComputedRef<string> = computed(() => {
  if (!wsCurrentRow.value) {
    return 'empty'
  }

  switch (wsCurrentRow.value.StatusType) {
    case 0:
      return 'handshake'

    case 1:
      return 'send'

    case 2:
      return 'recv'

    case 3:
      return 'close'

    default:
      return 'empty'
  }
})

// ============================================================
// ===== 虚拟滚动 =============================================
// ============================================================
const wsScrollTop: Ref<number>         = ref(0)

const wsTableContainerRef: Ref<HTMLElement | null> = ref(null)

const wsTableHeight: Ref<number>       = ref(200)

const wsVirtualInfo = computed(() => {
  const total    = wsFilteredData.value.length

  const startIdx = Math.max(
      0,
      Math.floor(wsScrollTop.value / WS_ITEM_HEIGHT) - WS_BUFFER
  )

  const cnt      = Math.ceil(
      wsTableHeight.value / WS_ITEM_HEIGHT
  ) + WS_BUFFER * 2

  const endIdx   = Math.min(total, startIdx + cnt)

  return {
    startIdx,
    endIdx,
    totalHeight: total * WS_ITEM_HEIGHT,
    offsetTop:   startIdx * WS_ITEM_HEIGHT,
  }
})

// 虚拟滚动渲染行来自过滤后数据
const wsVirtualRows: ComputedRef<WebSocketTrafficItem[]> = computed(() =>
    wsFilteredData.value.slice(
        wsVirtualInfo.value.startIdx,
        wsVirtualInfo.value.endIdx
    )
)

function onWsTableScroll(e: Event): void {
  const target = e.target as HTMLElement

  wsScrollTop.value = target.scrollTop
}

// ============================================================
// ===== 编辑器实例 ===========================================
// ============================================================
const wsEditorElement1: Ref<HTMLElement | null>  = ref(null)

const wsEditorElement2: Ref<HTMLElement | null>  = ref(null)

const wsInputAreaHeight: Ref<number> = ref(200)

const wsActiveTab: Ref<string>       = ref('request')  // 仅 handshake 模式有效

const wsIsSplitView: Ref<boolean>     = ref(false)

const wsLeftPaneFlex: Ref<string>    = ref('1 1 50%')

const wsRightPaneFlex: Ref<string>   = ref('1 1 50%')

const wsRequestText: Ref<string>     = ref('')         // editor1 当前内容缓存

const wsResponseText: Ref<string>    = ref('')         // editor2 当前内容缓存

interface HttpEditorInstance {
  createEditor: () => Promise<void>
  destroyEditor: () => void

  setValue: (value: string) => void
  getValue: () => string
  clear: () => void
  updateHeight: () => void

  focus: () => void
}

let wsEditor1: HttpEditorInstance | null = null

let wsEditor2: HttpEditorInstance | null = null

// 请求/响应各自装载状态（2026-10-21）：Worker 解码期间在对应报文框上方显示细进度条
const { loading: wsReqLoading, begin: beginWsReqLoad } = usePacketSideLoading()
const { loading: wsResLoading, begin: beginWsResLoad } = usePacketSideLoading()

// 装载序号（2026-11-28 竞态修复）：快速切行时 decodeBytes 的 Worker 解码可能晚完成，
// 序号不一致的旧装载直接丢弃，避免上一行的内容覆盖当前选中行。
let wsReqLoadSeq = 0
let wsResLoadSeq = 0

// ── 本包本侧显式编码（2026-11-29）：状态栏徽章，作用于 WebSocket 消息字节解码
//    （握手头是节点已解码的原文，无需切换）；切行回 Auto。
const wsReqCharset = ref<string>('Auto')
const wsResCharset = ref<string>('Auto')
function onPickWsReqCharset(v: string): void {
  wsReqCharset.value = v || 'Auto'
  void wsUpdateEditor1()
}
function onPickWsResCharset(v: string): void {
  wsResCharset.value = v || 'Auto'
  void wsUpdateEditor2()
}

// 切行回 Auto（跟随新行自动链）
watch(() => wsCurrentRow.value?.IdeTraffic ?? '', () => {
  wsReqCharset.value = 'Auto'
  wsResCharset.value = 'Auto'
})

// ============================================================
// ===== Base64 安全解码 ======================================
// ============================================================
/**
 * 将 Go []byte 字段（JSON 序列化为 Base64 字符串）解码为 Uint8Array。
 * Go encoding/json 对 []byte 字段自动进行 standard Base64 编码。
 * 若字段为 null / 空字符串 / 非字符串，返回空 Uint8Array。
 */
function base64ToUint8Array(b64: unknown): Uint8Array {
  if (!b64 || typeof b64 !== 'string') {
    return new Uint8Array(0)
  }

  try {
    const binaryStr = atob(b64)

    const bytes = new Uint8Array(binaryStr.length)

    for (let i = 0; i < binaryStr.length; i++) {
      bytes[i] = binaryStr.charCodeAt(i)
    }

    return bytes
  } catch (e) {
    console.warn(
        '[WebSocketTab] base64ToUint8Array 解码失败:',
        e,
        b64?.slice(0, 40)
    )

    return new Uint8Array(0)
  }
}

/**
 * 将 Uint8Array 按编码解码为可读字符串。
 * 优先调用 Electron AutoToDecode（支持 GB2312 等），失败降级 TextDecoder。
 */
async function decodeBytes(
    headerHint: unknown,
    bytes: Uint8Array,
    encoding: string,
    host?: string,
    charset?: string,
): Promise<string> {
  if (!bytes || bytes.length === 0) return ''
  // 完整解码放后台 Worker（不在渲染线程做 20MB 循环）；host 用于全局域名编码兜底
  // 2026-11-29：charset = 本包本侧显式编码（状态栏徽章），优先级最高
  const r = await decodeBytesInWorker(bytes, {
    encoding,
    charset,
    header: (headerHint as string) || '',
    host,
  })
  return r.text
}

const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function setWsText(api: any, text: string): Promise<void> {
  if (!api) return
  const s = String(text || '')
  if (s.length > PROGRESSIVE_MIN_CHARS) await api.setValueProgressive?.(s)
  else api.setValue(s)
}

// ============================================================
// ===== 更新编辑器内容 =======================================
// ============================================================

/**
 * 更新 editor1（握手请求头 / 发送数据）
 *   StatusType=0：拼接请求行 + RawRequestOriginal（纯字符串，无需 base64 解码）
 *   StatusType=1：base64 解码 WebSocketSendMessage → 可读文本
 */
async function wsUpdateEditor1(): Promise<void> {
  if (!wsCurrentRow.value || !wsEditor1) {
    return
  }

  // 2026-10-21：Worker 解码/大文本分块插入期间，请求框上方显示「正在加载中…」
  const done = beginWsReqLoad()
  const seq = ++wsReqLoadSeq
  try {
    const row      = wsCurrentRow.value

    // 2026-11-11：与全局「设置 > 基础设置 > 页面编码」实时同源（GConfig 可能是启动时快照，
// 用户切换编码后不会更新）；GConfig 仅作旧路径兜底。
    const encoding = pageEncoding.value || props.GConfig?.PageEncoding || 'UTF-8'

    let text       = ''

    if (row.StatusType === 0) {
      // 握手请求头：拼接请求行 + 请求协议头（纯字符串）
      const requestLine = `${row.Method ?? 'GET'} ${row.URL ?? ''} ${row.Proto ?? 'HTTP/1.1'}\r\n`

      text = requestLine + (row.RawRequestOriginal ?? '')
    } else if (row.StatusType === 1) {
      // 发送数据：WebSocketSendMessage 是 Go []byte，JSON 后为 Base64
      const bytes = base64ToUint8Array(row.WebSocketSendMessage)

      text = bytes.length > 0
          ? await decodeBytes(
              row.RawRequestOriginal,
              bytes,
              encoding,
              row.Domain || row.URL,
              wsReqCharset.value,
          )
          : t('common.wsNoSendData')
    }

    // Worker 解码期间用户已切到别的行 → 丢弃本次结果
    if (seq !== wsReqLoadSeq) return

    wsRequestText.value = text

    await setWsText(wsEditor1, String(text))
  } finally {
    done()
  }
}

/**
 * 更新 editor2（握手响应头 / 接收数据）
 *   StatusType=0：拼接响应行 + RawResponseOriginal（纯字符串）
 *   StatusType=2：base64 解码 WebSocketResponseMessage → 可读文本
 */
async function wsUpdateEditor2(): Promise<void> {
  if (!wsCurrentRow.value || !wsEditor2) {
    return
  }

  // 2026-10-21：同请求侧，响应框上方显示装载进度
  const done = beginWsResLoad()
  const seq = ++wsResLoadSeq
  try {
    const row      = wsCurrentRow.value

    // 同请求侧：页面编码实时取全局 store（GConfig 只作兜底）。
    const encoding = pageEncoding.value || props.GConfig?.PageEncoding || 'UTF-8'

    let text       = ''

    if (row.StatusType === 0) {
      // 握手响应头：拼接响应行 + 响应协议头（纯字符串）
      const statusLine = `${row.Proto ?? 'HTTP/1.1'} ${row.StatusCode ?? 101} Switching Protocols\r\n`

      text = statusLine + (row.RawResponseOriginal ?? '')
    } else if (row.StatusType === 2) {
      // 接收数据：WebSocketResponseMessage 是 Go []byte，JSON 后为 Base64
      const bytes = base64ToUint8Array(row.WebSocketResponseMessage)

      text = bytes.length > 0
          ? await decodeBytes(
              row.RawResponseOriginal,
              bytes,
              encoding,
              row.Domain || row.URL,
              wsResCharset.value,
          )
          : t('common.wsNoRecvData')
    }

    // Worker 解码期间用户已切到别的行 → 丢弃本次结果
    if (seq !== wsResLoadSeq) return

    wsResponseText.value = text

    await setWsText(wsEditor2, String(text))
  } finally {
    done()
  }
}

// ============================================================
// ===== 选中行处理 ===========================================
// ============================================================
/**
 * 点击表格行：更新 wsCurrentRow，根据 StatusType 刷新对应编辑器。
 *   StatusType=3 → 无需刷新编辑器，wsEditorMode 自动切到 'close' 显示提示
 */
async function wsGetSelectRow(
    IdeTraffic: string | number | undefined
): Promise<void> {

  const row = wsFilteredData.value.find(
      (item: WebSocketTrafficItem) =>
          item.IdeTraffic === IdeTraffic
  )

  if (!row) {
    return
  }

  wsCurrentRow.value = row

  // 等待 v-show 切换完成后再刷新内容和高度
  await nextTick()

  if (row.StatusType === 0) {
    wsActiveTab.value   = 'request'

    wsIsSplitView.value = false

    wsEditor1?.clear()

    wsEditor2?.clear()

    await wsUpdateEditor1()

    await wsUpdateEditor2()
  } else if (row.StatusType === 1) {
    wsEditor1?.clear()

    await wsUpdateEditor1()
  } else if (row.StatusType === 2) {
    wsEditor2?.clear()

    await wsUpdateEditor2()
  }

  // StatusType=3：wsEditorMode='close'，面板通过 v-show 自动显示，编辑器容器隐藏

  nextTick(() => {
    wsEditor1?.updateHeight()

    wsEditor2?.updateHeight()
  })
}

// ============================================================
// ===== Tab 切换（仅 handshake 模式有效）=====================
// ============================================================
function wsSetActiveTab(tab: string): void {
  if (wsEditorMode.value !== 'handshake') {
    return
  }

  wsActiveTab.value = tab

  nextTick(() => {
    wsEditor1?.updateHeight()

    wsEditor2?.updateHeight()
  })
}

// ============================================================
// ===== 分屏（仅 handshake 模式有效）=========================
// ============================================================
function wsToggleSplitView(): void {
  if (wsEditorMode.value !== 'handshake') {
    return
  }

  wsIsSplitView.value = !wsIsSplitView.value

  nextTick(() => {
    wsEditor1?.updateHeight()

    wsEditor2?.updateHeight()

    if (wsIsSplitView.value) {
      void setWsText(wsEditor1, wsRequestText.value)
      void setWsText(wsEditor2, wsResponseText.value)
    }
  })
}

// 水平拖拽分割条（调整左右编辑器宽度）
function wsStartHorizontalDrag(event: MouseEvent): void {
  const target = event.target as HTMLElement

  const container = target.parentElement as HTMLElement

  const totalW    = container.getBoundingClientRect().width - 5

  let lastX       = event.clientX

  function onMove(e: MouseEvent): void {
    const delta = e.clientX - lastX

    lastX = e.clientX

    const leftEl = container.querySelector(
        '.editor-pane:first-child'
    ) as HTMLElement | null

    const rightEl = container.querySelector(
        '.editor-pane:last-child'
    ) as HTMLElement | null

    if (!leftEl || !rightEl) {
      return
    }

    const newL = Math.max(
        150,
        Math.min(
            totalW - 150,
            leftEl.getBoundingClientRect().width + delta
        )
    )

    leftEl.style.flex  = `0 0 ${newL}px`

    rightEl.style.flex = `0 0 ${totalW - newL}px`

    wsEditor1?.updateHeight()

    wsEditor2?.updateHeight()
  }

  function onUp(): void {
    document.removeEventListener('mousemove', onMove)

    document.removeEventListener('mouseup', onUp)

    document.body.style.cursor     = ''

    document.body.style.userSelect = ''
  }

  document.body.style.cursor     = 'col-resize'

  document.body.style.userSelect = 'none'

  document.addEventListener('mousemove', onMove)

  document.addEventListener('mouseup', onUp)
}

// ============================================================
// ===== 上下分割线拖动（调整表格 ↔ 编辑器区域高度）==========
// ============================================================
const wsIsDragging: Ref<boolean> = ref(false)

const wsInitialY: Ref<number>   = ref(0)

function wsStartDrag(event: MouseEvent): void {
  wsIsDragging.value = true

  wsInitialY.value   = event.clientY

  document.addEventListener('mousemove', wsOnDrag)

  document.addEventListener('mouseup', wsStopDrag)

  document.body.style.userSelect = 'none'

  document.body.style.cursor     = 'ns-resize'
}
function wsOnDrag(event: MouseEvent): void {
  if (!wsIsDragging.value) {
    return
  }

  const delta = event.clientY - wsInitialY.value

  wsTableHeight.value = Math.max(
      80,
      wsTableHeight.value + delta
  )

  wsInputAreaHeight.value = Math.max(
      80,
      wsInputAreaHeight.value - delta
  )

  wsInitialY.value = event.clientY

  // 实时通知编辑器更新高度（关闭/空面板通过 :style 绑定自动响应，无需额外通知）
  wsEditor1?.updateHeight()

  wsEditor2?.updateHeight()
}

function wsStopDrag(): void {
  wsIsDragging.value = false

  document.removeEventListener('mousemove', wsOnDrag)

  document.removeEventListener('mouseup', wsStopDrag)

  document.body.style.userSelect = ''

  document.body.style.cursor = ''
}

// ============================================================
// ===== 列宽调整 =============================================
// ============================================================
const wsIsResizing: Ref<boolean>          = ref(false)

const wsResizingColumnIndex: Ref<number> = ref(-1)

const wsStartX: Ref<number>              = ref(0)

const wsStartWidth: Ref<number>          = ref(0)

function onWsResizeCheckboxCol(event: MouseEvent): void {
  event.preventDefault()

  event.stopPropagation()

  const initX = event.clientX

  const initW = wsCheckboxColWidth.value

  function onMove(e: MouseEvent): void {
    wsCheckboxColWidth.value = Math.max(
        40,
        initW + (e.clientX - initX)
    )

    document.body.style.cursor = 'col-resize'
  }

  function onUp(): void {
    document.removeEventListener('mousemove', onMove)

    document.removeEventListener('mouseup', onUp)

    document.body.style.cursor = ''

    document.body.style.userSelect = ''
  }

  document.body.style.userSelect = 'none'

  document.addEventListener('mousemove', onMove)

  document.addEventListener('mouseup', onUp)
}

function onWsResizeStart(
    event: MouseEvent,
    columnIndex: number
): void {

  event.preventDefault()

  event.stopPropagation()

  if (columnIndex < 0 || columnIndex >= wsTableColumns.length) {
    return
  }

  wsIsResizing.value          = true

  wsResizingColumnIndex.value = columnIndex

  wsStartX.value              = event.clientX

  wsStartWidth.value          =
      parseInt(wsTableColumns[columnIndex].width) || 120

  document.addEventListener('mousemove', onWsColumnResize)

  document.addEventListener('mouseup', onWsResizeEnd)

  document.body.style.userSelect = 'none'

  document.body.style.cursor     = 'col-resize'
}

function onWsColumnResize(event: MouseEvent): void {
  if (
      !wsIsResizing.value ||
      wsResizingColumnIndex.value === -1
  ) {
    return
  }

  wsTableColumns[wsResizingColumnIndex.value].width =
      Math.max(
          50,
          wsStartWidth.value + (event.clientX - wsStartX.value)
      ) + 'px'
}

function onWsResizeEnd(): void {
  wsIsResizing.value          = false

  wsResizingColumnIndex.value = -1

  document.removeEventListener('mousemove', onWsColumnResize)

  document.removeEventListener('mouseup', onWsResizeEnd)

  document.body.style.userSelect = ''

  document.body.style.cursor = ''
}

// ============================================================
// ===== 右键菜单 =============================================
// ============================================================
const wsContextMenuVisible: Ref<boolean> = ref(false)

const wsMenuX: Ref<number>              = ref(0)

const wsMenuY: Ref<number>              = ref(0)

function showWsContextMenu(event: MouseEvent): void {
  wsContextMenuVisible.value = true

  wsMenuX.value = event.clientX

  wsMenuY.value = event.clientY

  event.preventDefault()
}

/**
 * 右键菜单：格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）。
 * 与重放模块同口径（utils/packetJsonFormat.ts）——只处理 Body 部分（Header 原样保留），
 * 紧凑↔格式化自动切换；非 JSON 静默忽略。菜单不分侧 ⇒ 作用于请求侧报文框 wsEditor1。
 */
function wsFormatJson(): void {
  wsContextMenuVisible.value = false
  const inst = wsEditor1
  if (!inst) return
  const r = formatPacketJsonText(inst.getValue() || '')
  if (!r) return
  inst.setValue(r.text)
}

/** 发送当前行到重放模块 */
function wsSendToReplay(): void {
  wsContextMenuVisible.value = false

  const row = wsCurrentRow.value

  if (!row) {
    return
  }

  const packetData = {
    name:                    row.name,
    IdeTraffic:              row.IdeTraffic,
    wsUrl:                   row.URL || '',
    wsHandshakeHeader:       row.RawRequestOriginal || '',
    WebSocketSendMessage:    row.WebSocketSendMessage || '',
    WebSocketResponseMessage: row.WebSocketResponseMessage || '',
    wsIgnoreCert:            row.wsIgnoreCert ?? false,
    wsHeartbeatEnabled:      row.wsHeartbeatEnabled ?? false,
    wsHeartbeatInterval:     row.wsHeartbeatInterval ?? 30,
    wsHeartbeatMsg:          row.wsHeartbeatMsg ?? '{"type":"ping"}',
    wsAutoSendEnabled:       row.wsAutoSendEnabled ?? false,
    wsAutoSendInterval:      row.wsAutoSendInterval ?? 5,
    wsAutoSendMsg:           row.wsAutoSendMsg || '',

    StatusType: row.StatusType,//状态类型 0 = 建立连接（握手，有完整请求/响应协议头）     1 = 发送数据（客户端 → 服务器，只显示消息体）    2 = 接收数据（服务器 → 客户端，只显示消息体）     3 = 关闭连接

    packetType: 'websocket',
  }

  nextTick(() => {
    eventBus.emit(
        'newTask:sendToReplayWebsocket',
        JSON.parse(JSON.stringify(packetData))
    )
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
}

/** 行右键「发送到爆破列表」（3.538）：仅握手行（StatusType=0）有完整 HTTP 请求可当模板；
 *  WS 消息帧不是 HTTP 报文，发到爆破没有意义。落点由 App 仲裁（空实例吸收/新建动态页签）。 */
function wsSendToBrute(): void {
  wsContextMenuVisible.value = false
  const row = wsCurrentRow.value
  if (!row) return
  // RawRequestOriginal 可能是 base64（控制器 []byte 口径）也可能是纯文本，统一还原
  const req = decodeMaybeBase64Text(row.RawRequestOriginal || row.wsHandshakeHeader || '')
  if (Number(row.StatusType) !== 0 || !req.trim()) {
    $alert.warning(t('common.tip'), t('NewWebTask.BruteHandshakeOnly'))
    return
  }
  sendPacketToBrute({
    requestText: req,
    isHttps: isHttpsFromUrl(row.URL || ''),
  })
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

/**
 * 当前行是否可主动断开：有连接标识（Id = 节点 Flow.Id），且不是已关闭记录。
 * 消息帧与握手行共享同一个 Id，任一行右键都能断开同一条连接。
 */
const wsCanCloseConnection: ComputedRef<boolean> = computed(() => {
  const row = wsCurrentRow.value
  if (!row) return false
  return !!row.Id && Number(row.StatusType) !== 3
})

/** 主动断开：通知扫描节点关闭该行对应的在用 WebSocket 连接（2026-11-03）。 */
function wsCloseConnection(): void {
  wsContextMenuVisible.value = false
  const row = wsCurrentRow.value
  const engine = String(props.webTaskConf?.SelectedEngine ?? '')
  const taskIde = String(props.webTaskConf?.TaskIde ?? '')
  if (!row?.Id) {
    void $alert.warning(t('common.tip'), t('NewWebTask.WsCloseNoFlow'))
    return
  }
  if (!engine || !taskIde) {
    void $alert.warning(t('common.tip'), t('NewWebTask.WsCloseNoTask'))
    return
  }
  void window.api?.TcpSend('MainGui', 'wsCloseConnection', engine, '', JSON.stringify({
    CommandA: 'wsCloseConnection',
    Data: { TaskIde: taskIde, FlowId: row.Id },
  }))
}

// 节点回执 wsCloseConnectionResult（relayData → 控制器 → GUI）：成功/失败提示。
let unsubscribeWsClose: (() => void) | null = null

function onWsCloseResultMessage(_c1: string, _c2: string, _c3: string, _c4: string, _source: string, data: unknown): void {
  try {
    if (!data) return
    let strData: string
    if (typeof data === 'string') strData = data
    else if (data instanceof Uint8Array || Array.isArray(data)) strData = new TextDecoder('utf-8').decode(new Uint8Array(data as ArrayBuffer))
    else return
    const msg = JSON.parse(strData) as {
      CommandA?: string
      Data?: { TaskIde?: string; FlowId?: string; OK?: boolean }
    }
    if (msg.CommandA !== 'wsCloseConnectionResult' || !msg.Data) return
    const taskIde = String(props.webTaskConf?.TaskIde ?? '')
    if (msg.Data.TaskIde && taskIde && msg.Data.TaskIde !== taskIde) return
    if (msg.Data.OK) {
      void $alert.success(t('common.success'), t('NewWebTask.WsCloseSuccess'), 2500)
    } else {
      void $alert.error(t('common.error'), t('NewWebTask.WsCloseFailed'))
    }
  } catch (err) {
    console.error('[WebSocket 主动断开] 回执解析失败:', err)
  }
}

onMounted(() => {
  // replayHistory=false：只关心本次点击后的回执，避免挂载时回放历史结果弹出假提示。
  unsubscribeWsClose = tcpBus.on('*', onWsCloseResultMessage, false)
})

onUnmounted(() => {
  if (unsubscribeWsClose) {
    unsubscribeWsClose()
    unsubscribeWsClose = null
  }
})

/**
 * 清空编辑器显示（数据由父组件维护，此处仅清空选中和显示内容）
 */
function wsClearData(): void {
  wsContextMenuVisible.value = false

  wsCurrentRow.value         = null

  wsRequestText.value        = ''

  wsResponseText.value       = ''

  wsEditor1?.setValue('')

  wsEditor2?.setValue('')
}

// ============================================================
// ===== 全选 =================================================
// ============================================================
/** 表头全选的视觉状态（2026-11-07）：由数据驱动，空列表不得显示"全选"（every 空数组恒 true） */
const wsIsAllSelected = computed(() =>
    wsFilteredData.value.length > 0 &&
    wsFilteredData.value.every((item: WebSocketTrafficItem & { Selected?: boolean }) => item.Selected)
)
const wsIsIndeterminate = computed(() => {
    const n = wsFilteredData.value.filter((item: WebSocketTrafficItem & { Selected?: boolean }) => item.Selected).length
    return n > 0 && n < wsFilteredData.value.length
})

/** 表头全选/全不选（幂等语义：目标态由 wsIsAllSelected 决定，与 :checked 视觉一致） */
function wsSelectAll(): void {
  const target = !wsIsAllSelected.value

  wsFilteredData.value.forEach(
      (item: WebSocketTrafficItem & { Selected?: boolean }) => {
        item.Selected = target
      }
  )
}

// ============================================================
// ===== 状态码着色 ===========================================
// ============================================================
function statusCodeClass(
    code: number | string | undefined
): string {

  if (!code) {
    return ''
  }

  const numCode = Number(code)

  if (numCode >= 200 && numCode < 300) {
    return 'status-2xx'
  }

  if (numCode >= 300 && numCode < 400) {
    return 'status-3xx'
  }

  if (numCode >= 400 && numCode < 500) {
    return 'status-4xx'
  }

  if (numCode >= 500) {
    return 'status-5xx'
  }

  return ''
}

// ============================================================
// ===== 点击外部关闭菜单 =====================================
// ============================================================
function handleWsClickOutside(event: MouseEvent): void {
  if (wsContextMenuVisible.value) {
    const menu = document.querySelector(
        '.context-menu'
    ) as HTMLElement | null

    if (
        menu &&
        !menu.contains(event.target as Node)
  ) {
      wsContextMenuVisible.value = false
    }
  }

  if (wsShowColumnMenu.value) {
    const colMenu = document.querySelector(
        '.column-setting-menu'
    ) as HTMLElement | null

    if (
        colMenu &&
        !colMenu.contains(event.target as Node)
  ) {
      wsShowColumnMenu.value = false
    }
  }
}

// 2026-11-11：设置 > 基础设置 > 页面编码变更 → 当前 WS 行按新编码重解数据帧。
watch(pageEncoding, () => {
  if (!wsCurrentRow.value) return
  void wsUpdateEditor1()
  void wsUpdateEditor2()
})

// ============================================================
// ===== 监听数据更新（选中行有新数据时自动刷新编辑器）========
// ============================================================
watch(
    () => props.WebsocketTaskListTableData.length,

    () => {
      if (!wsCurrentRow.value) {
        return
      }

      const updated = props.WebsocketTaskListTableData.find(
          (item: WebSocketTrafficItem) =>
              item.IdeTraffic === wsCurrentRow.value?.IdeTraffic
      )

      if (
          updated &&
          updated !== wsCurrentRow.value
      ) {
        wsCurrentRow.value = updated
      }
    }
)

// ============================================================
// ===== 生命周期 =============================================
// ============================================================
onMounted(async (): Promise<void> => {
  await nextTick()

  // 初始化两个 CodeMirror 编辑器实例
  wsEditor1 = useHttpEditor(
      wsEditorElement1,
      {
        editorHeight: wsInputAreaHeight.value
      }
  )

  wsEditor2 = useHttpEditor(wsEditorElement2,
      {
        editorHeight: wsInputAreaHeight.value
      }
  )

  await wsEditor1.createEditor()
  await wsEditor2.createEditor()
  document.addEventListener('click', handleWsClickOutside)

  // 初始高度：表格 60%，编辑器 40%（2026-11-28：底部新增状态栏，预留 90 → 112）
  const h = window.innerHeight - 112

  wsTableHeight.value = Math.floor(h * 0.6)

  wsInputAreaHeight.value = Math.floor(h * 0.4)
})

onUnmounted((): void => {
  wsEditor1?.destroyEditor()
  wsEditor2?.destroyEditor()
  document.removeEventListener('click', handleWsClickOutside)
})

onBeforeUnmount((): void => {
  document.removeEventListener('mousemove', wsOnDrag)
  document.removeEventListener('mouseup', wsStopDrag)
  document.removeEventListener('mousemove', onWsColumnResize)
  document.removeEventListener('mouseup', onWsResizeEnd)
})
</script>

<style src="@/components/css/NewWebTask/WS_ScanUrl.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
