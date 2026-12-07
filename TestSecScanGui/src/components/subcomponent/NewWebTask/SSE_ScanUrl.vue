<!-- SSETab.vue — SSE (Server-Sent Events) 协议子选项卡 -->
<!-- 功能：表格展示 + 可调节高度分割线 + 请求/响应编辑器（含 Hex 功能） -->
<!--
  Go 端 SSETraffic 结构体字段对应：
    IdeTraffic          — 唯一 ID
    StatusType          — 0=建立连接 1=SSE事件 3=关闭连接（无发送）
    Domain / URL        — 连接域名和路径
    Method / Proto      — 请求方法和协议版本
    StatusCode          — HTTP 状态码
    MIME / TLS          — 类型 / TLS标志
    RequestLength       — 请求体长度
    ResponseLength      — 响应体/事件内容长度
    RemoteIp            — 服务器 IP
    ElapsedMs           — 耗时（毫秒）
    RawRequestOriginal  — 原始请求协议头（纯字符串）
    RawResponseOriginal — 原始响应协议头（纯字符串）
    SSEUrl              — SSE 连接 URL
    SSEHeader           — SSE 请求头
    SSEEventType        — 事件类型（event 字段）
    SSEEventID          — 事件 ID（id 字段）
    SSEEventData        — 事件数据（data 字段，纯字符串，非 base64）
    SSERetry            — 重连间隔（ms）

  ⚠️ 核心设计：
    - 所有区域（编辑器/关闭提示/空占位）均绑定 sseInputAreaHeight，
      分割线拖动时高度同步变化。
    - 编辑器 textarea 始终保留在 DOM（v-show 控制），避免 CodeMirror 失效。
    - 搜索通过 sseFilteredData 计算属性过滤，覆盖所有文本字段 + SSEEventData。
    - StatusType=0（建立连接）：显示双 Tab（请求头 / 响应头），含 Hex。
    - StatusType=1（SSE事件）：隐藏 Tab，单编辑框显示事件内容。
    - StatusType=3（关闭连接）：关闭提示面板。
-->
<template>
  <div class="sse-tab-container">

    <!-- ===== 搜索栏（只有搜索，无添加URL和过滤器） ===== -->
    <div class="form-row">
      <div class="form-group-horizontal">
        <input
            v-model="sseSearchText"
            type="text"
            class="form-input-search"
            :placeholder="$t('common.sseSearchPlaceholder')"
            @input="onSseSearch"
            @keydown.enter="onSseSearch"
        >
        <button class="sse-search-btn" @click="onSseSearch">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          {{ $t('common.search') }}
        </button>
        <!-- 搜索结果计数 -->
        <span v-if="sseSearchText" class="sse-search-count">
          {{ sseFilteredData.length }} / {{ props.SSETaskListTableData?.length }} 条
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
          ref="sseTableContainerRef"
          :style="{ height: sseTableHeight + 'px', overflow: 'auto' }"
          @scroll="onSseTableScroll"
          @contextmenu.prevent="showSseContextMenu($event)"
      >
        <table class="data-table" style="table-layout:fixed;">
          <thead class="table-header">
          <tr>
            <!-- checkbox 列 -->
            <th class="checkbox-column" :style="{ width: sseCheckboxColWidth + 'px' }">
              <div class="checkbox-wrapper">
                <!-- 受控全选框（2026-11-07）：视觉由数据驱动，与 HTTP_ScanUrl 同修（原裸 checkbox 视觉自翻+toggle 叠加会反向） -->
                <input type="checkbox" :checked="sseIsAllSelected" :indeterminate="sseIsIndeterminate" @change="sseSelectAll" />
                <span class="column-title">ID</span>
              </div>
              <div class="resize-handle" @mousedown.stop="onSseResizeCheckboxCol" :title="$t('common.dragColumnWidth')"></div>
            </th>

            <th
                v-for="column in sseVisibleColumns"
                :key="column.key"
                :style="{ width: column.width }"
                class="table-column"
            >
              <span style="pointer-events:none; user-select:none;">{{ column.labelKey ? $t(column.labelKey) : column.label }}</span>
              <div
                  class="resize-handle"
                  @mousedown.stop="onSseResizeStart($event, sseTableColumns.indexOf(column))"
                  :title="$t('common.dragColumnWidth')"
              ></div>
            </th>

            <!-- 列设置按钮 -->
            <th class="column-setting-th" style="width:36px; padding:0; text-align:center; position:relative;">
              <button class="column-setting-btn" @click.stop="sseShowColumnMenu = !sseShowColumnMenu" :title="$t('common.columnSettings')">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="3"/>
                  <path d="M19.07 4.93a10 10 0 0 1 0 14.14M4.93 4.93a10 10 0 0 0 0 14.14M12 2v2M12 20v2M2 12h2M20 12h2"/>
                </svg>
              </button>
              <div v-show="sseShowColumnMenu" class="column-setting-menu" @click.stop>
                <div class="column-setting-title">{{ $t('common.showColumns') }}</div>
                <label v-for="col in sseTableColumns" :key="col.key" class="column-setting-item">
                  <input type="checkbox" v-model="col.visible" />
                  <span>{{ col.labelKey ? $t(col.labelKey) : col.label }}</span>
                </label>
              </div>
            </th>
          </tr>
          </thead>

          <tbody class="table-body">
          <!-- 虚拟滚动：顶部撑高 spacer -->
          <tr v-if="sseVirtualInfo.offsetTop > 0" :style="{ height: sseVirtualInfo.offsetTop + 'px' }" aria-hidden="true">
            <td :colspan="sseVisibleColumns.length + 2" style="padding:0; border:none;"></td>
          </tr>

          <!-- 只渲染可见行 -->
          <tr
              v-for="item in sseVirtualRows"
              :key="item.IdeTraffic"
              class="table-row"
              :class="{
                'row-hover':          sseHoverRow === item.IdeTraffic,
                'row-selected':       sseCurrentRow && sseCurrentRow.IdeTraffic === item.IdeTraffic,
                'row-status-connect': item.StatusType === 0,
                'row-status-event':   item.StatusType === 1,
                'row-status-close':   item.StatusType === 3,
              }"
              @mouseover="sseHoverRow = item.IdeTraffic"
              @mouseleave="sseHoverRow = null"
              @click="sseGetSelectRow(item.IdeTraffic)"
              style="cursor:pointer; height:33px;"
              :title="$t('common.clickForDetail')"
          >
            <td class="checkbox-cell" :style="{ width: sseCheckboxColWidth + 'px' }">
              <input type="checkbox" v-model="item.Selected" @click.stop />
              <span class="row-number">{{ sseFilteredData.indexOf(item) + 1 }}</span>
            </td>

            <td v-for="column in sseVisibleColumns" :key="column.key" class="data-cell">

              <!-- StatusType 图标徽章列 -->
              <template v-if="column.key === 'StatusType'">
                  <span :class="['sse-status-badge', sseStatusClass(item.StatusType)]" :title="sseStatusText(item.StatusType)">
                    <!-- 0: 建立连接 — 链接图标（绿色） -->
                    <svg v-if="item.StatusType === 0" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
                      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
                    </svg>
                    <!-- 1: SSE事件 — 信号/波浪图标（蓝色） -->
                    <svg v-else-if="item.StatusType === 1" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <path d="M22 12h-4l-3 9L9 3l-3 9H2"/>
                    </svg>
                    <!-- 3: 关闭连接 — X圆圈（红色） -->
                    <svg v-else-if="item.StatusType === 3" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                      <circle cx="12" cy="12" r="10"/>
                      <line x1="15" y1="9" x2="9" y2="15"/>
                      <line x1="9" y1="9" x2="15" y2="15"/>
                    </svg>
                    <span class="sse-status-text">{{ sseStatusText(item.StatusType) }}</span>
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
              :style="{ height: Math.max(0, sseVirtualInfo.totalHeight - sseVirtualInfo.offsetTop - sseVirtualRows.length * SSE_ITEM_HEIGHT) + 'px' }"
              aria-hidden="true"
          >
            <td :colspan="sseVisibleColumns.length + 2" style="padding:0; border:none;"></td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ===== 可拖动分割线 ===== -->
    <div class="resize-divider" @mousedown="sseStartDrag">
      <div class="divider-handle"></div>
    </div>

    <!-- 子导航 Tab（仅 handshake 模式显示，含 Hex） -->
    <nav class="sub-navigation" v-show="sseEditorMode === 'handshake'">
      <div class="sub-tabs" style="align-items:center;">
        <template v-if="!sseIsSplitView">
          <!-- 请求头 tab -->
          <button class="sub-tab" :class="{ active: sseActiveTab === 'request' }" @click="sseSetActiveTab('request')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="22" y1="2" x2="11" y2="13"/>
              <polygon points="22 2 15 22 11 13 2 9 22 2"/>
            </svg>
            {{ $t('common.requestContent') }}
          </button>
          <!-- 响应头 tab -->
          <button class="sub-tab" :class="{ active: sseActiveTab === 'response' }" @click="sseSetActiveTab('response')">
            <svg class="tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 16 12 20 8 16"/>
              <line x1="12" y1="4" x2="12" y2="20"/>
            </svg>
            {{ $t('common.responseContent') }}
          </button>
          <!-- 请求 Hex（仅请求 tab 激活时显示） -->
          <button
              v-if="sseActiveTab === 'request'"
              class="sub-tab"
              :class="{ active: sseRequestHexMode }"
              @click="sseToggleRequestHex"
              :title="$t('common.toggleHex')"
              style="margin-left:6px; font-size:11px;"
          >
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/>
              <line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <!-- 响应 Hex（仅响应 tab 激活时显示） -->
          <button
              v-if="sseActiveTab === 'response'"
              class="sub-tab"
              :class="{ active: sseResponseHexMode }"
              @click="sseToggleResponseHex"
              :title="$t('common.toggleHex')"
              style="margin-left:6px; font-size:11px;"
          >
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/>
              <line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
        </template>
        <!-- 分屏标题行 -->
        <template v-else>
          <span class="split-label">{{ $t('common.requestContent') }}</span>
          <button class="sub-tab" :class="{ active: sseRequestHexMode }" @click="sseToggleRequestHex" style="font-size:11px;" :title="$t('common.requestHex')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/>
              <line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <div style="flex:1;"></div>
          <span class="split-label">{{ $t('common.responseContent') }}</span>
          <button class="sub-tab" :class="{ active: sseResponseHexMode }" @click="sseToggleResponseHex" style="font-size:11px;" :title="$t('common.responseHex')">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/>
              <line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
        </template>
        <!-- 分屏切换，永远在最右 -->
        <button
            class="sub-tab"
            :class="{ active: sseIsSplitView }"
            @click="sseToggleSplitView"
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

    <!-- SSE 事件标题栏（StatusType=1 时显示） -->
    <div class="sse-single-header" v-show="sseEditorMode === 'event'">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
        <path d="M22 12h-4l-3 9L9 3l-3 9H2"/>
      </svg>
      <span>{{ $t('common.sseEventContent') }}</span>
      <span v-if="sseCurrentRow && sseCurrentRow.SSEEventType" class="sse-event-type-badge">
        {{ sseCurrentRow.SSEEventType }}
      </span>
      <span v-if="sseCurrentRow && sseCurrentRow.SSEEventID" class="sse-event-id-badge">
        id: {{ sseCurrentRow.SSEEventID }}
      </span>
    </div>

    <!--
      ⚠️ 关闭提示：绑定 sseInputAreaHeight，分割线拖动时高度同步
    -->
    <div
        class="sse-close-tip"
        v-show="sseEditorMode === 'close'"
        :style="{ height: sseInputAreaHeight + 'px' }"
    >
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="#dc3545" stroke-width="2">
        <circle cx="12" cy="12" r="10"/>
        <line x1="15" y1="9" x2="9" y2="15"/>
        <line x1="9" y1="9" x2="15" y2="15"/>
      </svg>
      <span>{{ $t('common.sseClosed') }}</span>
      <span class="sse-close-tip-sub" v-if="sseCurrentRow">{{ sseCurrentRow.Domain }}{{ sseCurrentRow.URL }}</span>
    </div>

    <!--
      ⚠️ 未选中占位：绑定 sseInputAreaHeight，分割线拖动时高度同步
    -->
    <div
        class="sse-empty-editor"
        v-show="sseEditorMode === 'empty'"
        :style="{ height: sseInputAreaHeight + 'px' }"
    >
      <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#ced4da" stroke-width="1.5">
        <path d="M22 12h-4l-3 9L9 3l-3 9H2"/>
      </svg>
      <span>{{ $t('common.clickRowForSse') }}</span>
    </div>

    <!--
      ⚠️ 编辑器容器：始终保留在 DOM（v-show 控制），绑定 sseInputAreaHeight。
         editor1 用于：handshake请求侧 / event单显（SSE 事件数据）。
         editor2 用于：handshake响应侧。
         HexEditor 仅在 handshake 模式下可用。
    -->
    <div
        class="content-editor"
        :class="sseIsSplitView ? 'content-editor-split' : 'content-editor-single'"
        :style="{ height: sseInputAreaHeight + 'px' }"
        v-show="sseEditorMode === 'handshake' || sseEditorMode === 'event'"
    >
      <!-- editor1 pane：handshake请求侧 / event单显 -->
      <div
          class="editor-pane"
          :class="{
          'pane-hidden':
            (sseEditorMode === 'handshake' && !sseIsSplitView && sseActiveTab !== 'request')
        }"
          :style="sseIsSplitView ? { flex: sseLeftPaneFlex } : {}"
      >
        <div class="editor-wrapper" style="height:100%; position:relative;">
          <PacketLoadingBar :loading="sseReqLoading" />
          <!-- CodeMirror（文本模式） -->
          <textarea
              ref="sseEditorElement1"
              :style="{ display: (sseEditorMode === 'handshake' && sseRequestHexMode) ? 'none' : 'block' }"
          ></textarea>
          <!-- HexEditor（仅 handshake 模式请求侧，v-if 懒加载） -->
          <HexEditor
              v-if="sseEditorMode === 'handshake' && sseRequestHexMode"
              ref="sseHexEditor1Ref"
              :rawText="sseRequestText"
              @change="onSseHex1Change"
              style="height:100%; position:absolute; inset:0;"
          />
        </div>
      </div>

      <!-- 垂直分割条（仅 handshake 分屏时显示） -->
      <div
          v-show="sseIsSplitView && sseEditorMode === 'handshake'"
          class="split-divider-vertical"
          @mousedown.prevent="sseStartHorizontalDrag"
      ></div>

      <!-- editor2 pane：handshake响应侧（event 模式隐藏） -->
      <div
          class="editor-pane"
          :class="{
          'pane-hidden':
            sseEditorMode === 'event' ||
            (sseEditorMode === 'handshake' && !sseIsSplitView && sseActiveTab !== 'response')
        }"
          :style="sseIsSplitView ? { flex: sseRightPaneFlex } : {}"
      >
        <div class="editor-wrapper" style="height:100%; position:relative;">
          <PacketLoadingBar :loading="sseResLoading" />
          <!-- CodeMirror（文本模式） -->
          <textarea
              ref="sseEditorElement2"
              :style="{ display: (sseEditorMode === 'handshake' && sseResponseHexMode) ? 'none' : 'block' }"
          ></textarea>
          <!-- HexEditor（仅 handshake 模式响应侧） -->
          <HexEditor
              v-if="sseEditorMode === 'handshake' && sseResponseHexMode"
              ref="sseHexEditor2Ref"
              :rawText="sseResponseText"
              @change="onSseHex2Change"
              style="height:100%; position:absolute; inset:0;"
          />
        </div>
      </div>
    </div>

    <!-- 底部状态栏（2026-11-28 统一组件）：当前包 状态/耗时/响应（SSETraffic 无请求时间戳，
         「最后请求」仅在数据带上时自动出现）；statusbar-url = 当前行 URL（end 插槽） -->
    <PacketStatusBar
        v-show="sseEditorMode === 'handshake' || sseEditorMode === 'event'"
        boxed
        :status="sseCurrentRow?.StatusCode"
        :elapsed-ms="Number(sseCurrentRow?.ElapsedMs) || null"
        :response-size="Number(sseCurrentRow?.ResponseLength) || null"
    >
      <template #end>
        <span v-if="sseCurrentRow" class="statusbar-url" :title="sseCurrentRow.URL || sseCurrentRow.Domain">{{ sseCurrentRow.URL || sseCurrentRow.Domain }}</span>
      </template>
    </PacketStatusBar>

    <!-- ===== SSE 右键上下文菜单 ===== -->
    <div
        v-show="sseContextMenuVisible"
        class="context-menu"
        :style="{ top: `${sseMenuY}px`, left: `${sseMenuX}px` }"
        v-ctx-fit
    >
      <ul class="menu-list">
        <!-- 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供） -->
        <li class="menu-item" @click="sseFormatJson">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>
            <rect x="8" y="2" width="8" height="4" rx="1"/>
          </svg>
          {{ $t('common.formatJson') }}
        </li>
        <li class="menu-sep"></li>
        <li class="menu-item" @click="sseSendToReplay">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="17 1 21 5 17 9"/>
            <path d="M3 11V9a4 4 0 0 1 4-4h14"/>
            <polyline points="7 23 3 19 7 15"/>
            <path d="M21 13v2a4 4 0 0 1-4 4H3"/>
          </svg>
          {{ $t('common.sendToReplay') }}
        </li>
        <li class="menu-item" @click="sseSendToBrute">
          <svg class="menu-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
            <polyline points="17 8 12 3 7 8"/>
            <line x1="12" y1="3" x2="12" y2="15"/>
          </svg>
          {{ $t('common.sendToBrute') }}
        </li>
        <li class="menu-item danger" @click="sseClearData">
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
import { ref, reactive, computed, onMounted, onUnmounted, onBeforeUnmount, nextTick, watch } from 'vue'
import { useHttpEditor } from "@/components/js/useHttpEditor"
// 格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）：与重放模块同口径
import { formatPacketJsonText } from '@/components/js/utils/packetJsonFormat'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import PacketStatusBar from '@/components/common/PacketStatusBar.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import { eventBus }  from '@/components/js/utils/eventBus';
import { sendPacketToBrute, isHttpsFromUrl } from '@/components/js/utils/bruteSend';
import { decodeMaybeBase64Text } from '@/components/js/utils/replayPacketText';
import { $alert } from '@/components/js/utils/alert';
const { t } = useI18n()


// ============================================================
// ===== 常量 =================================================
// ============================================================
const SSE_ITEM_HEIGHT = 33  // 每行像素高度，需和 CSS tr 高度一致
const SSE_BUFFER      = 10  // 虚拟滚动上下缓冲行数

// ============================================================
// ===== 类型定义 =============================================
// ============================================================

/**
 * SSE 流量数据项类型
 * StatusType: 0=建立连接 1=SSE事件 3=关闭连接
 * SSEEventData 为纯字符串（Go 端不做 base64），直接显示
 */
interface SSETrafficItem {
  IdeTraffic:          string | number
  StatusType:          0 | 1 | 3
  Domain:              string
  URL:                 string
  Method:              string
  StatusCode:          number
  MIME:                string
  RequestLength:       number
  ResponseLength:      number
  TLS:                 string
  RemoteIp:            string
  ElapsedMs:           number
  SSEEventType:        string
  SSEEventID:          string
  SSEEventData:        string
  SSERetry:            string
  SSEUrl:              string
  SSEHeader:           string
  Proto:               string
  Title:               string
  RawRequestOriginal:  string
  RawResponseOriginal: string
  Selected:            boolean
}

/**
 * 表格列定义类型
 */
interface TableColumn {
  key:     string
  /** 各语言通用的技术列名（Domain/URL/Method…），无需翻译 */
  label:   string
  /** 需要翻译的列名：存**键**而不是译文 —— 本数组是模块级常量，若在此调 t()，
   *  译文会被固定在 setup 那一刻，切语言后列头不重译（真实缺陷：英文模式下仍是「类型」）。
   *  译文由模板的 $t(col.labelKey) 现算。 */
  labelKey?: string
  width:   string
  visible: boolean
}

/**
 * 虚拟滚动计算结果类型
 */
interface VirtualScrollInfo {
  startIdx:    number
  endIdx:      number
  totalHeight: number
  offsetTop:   number
}

/**
 * 发送到 Replay 的数据包类型
 */
interface ReplayPacket {
  name:               string
  wsFlag:             number
  packetType:         string
  StatusType:         0 | 1 | 3
  SSEUrl:             string
  SSEHeader:          string
  SSEEventData:       string
  SSEEventType:       string
  SSEEventID:         string
  SSEResponseMessage: string
  IdeTraffic:         string | number
}

/**
 * 编辑器模式类型
 * 'empty'     - 未选中任何行
 * 'handshake' - 选中建立连接行（StatusType=0）
 * 'event'     - 选中 SSE 事件行（StatusType=1）
 * 'close'     - 选中关闭连接行（StatusType=3）
 */
type EditorMode = 'empty' | 'handshake' | 'event' | 'close'

/**
 * 全局配置类型（含 PageEncoding 等）
 */
interface GConfig {
  PageEncoding?: string
  [key: string]: unknown
}

// ============================================================
// ===== Props ================================================
// ============================================================
const props = defineProps<{
  /** 语言包 */
  cn: Record<string, string>
  /**
   * Go 后端推送的 SSE 流量数组，父组件维护。
   * StatusType: 0=建立连接 1=SSE事件 3=关闭连接
   * SSEEventData 为纯字符串（Go 端不做 base64），直接显示。
   */
  SSETaskListTableData: SSETrafficItem[]
  /** 全局配置（含 PageEncoding 等） */
  GConfig: GConfig
}>()

// ============================================================
// ===== 表格基础状态 =========================================
// ============================================================
const sseSearchText       = ref<string>('')
const sseHoverRow = ref<string | number | null>(null)
const sseCurrentRow       = ref<SSETrafficItem | null>(null)
const sseCheckboxColWidth = ref<number>(80)
const sseShowColumnMenu   = ref<boolean>(false)

// 表格列定义（StatusType 列放最前）
const sseTableColumns = reactive<TableColumn[]>([
  { key: 'StatusType',     label: '',          labelKey: 'common.type', width: '90px',  visible: true  },
  { key: 'Domain',         label: 'Domain',      width: '150px', visible: true  },
  { key: 'URL',            label: 'URL',         width: '250px', visible: true  },
  { key: 'Method',         label: 'Method',      width: '70px',  visible: true  },
  { key: 'StatusCode',     label: 'Status',      width: '70px',  visible: true  },
  { key: 'MIME',           label: 'MIME',        width: '80px',  visible: true  },
  { key: 'RequestLength',  label: 'Req(B)',      width: '70px',  visible: true  },
  { key: 'ResponseLength', label: 'Resp(B)',     width: '70px',  visible: true  },
  { key: 'TLS',            label: 'TLS',         width: '60px',  visible: true  },
  { key: 'RemoteIp',       label: 'RemoteIP',    width: '130px', visible: true  },
  { key: 'ElapsedMs',      label: 'Time(ms)',    width: '90px',  visible: false },
  { key: 'SSEEventType',   label: 'EventType',   width: '100px', visible: true  },
  { key: 'SSEEventID',     label: 'EventID',     width: '80px',  visible: false },
])

/** 过滤出当前可见列 */
const sseVisibleColumns = computed<TableColumn[]>(() =>
    sseTableColumns.filter(c => c.visible)
)

// ============================================================
// ===== 搜索过滤 =============================================
// ============================================================
/**
 * 搜索过滤：覆盖所有文本字段 + SSEEventData（纯字符串，直接检索）。
 * 搜索关键字搜索时如选中行不在过滤结果中则清除选中。
 */
const sseFilteredData = computed<SSETrafficItem[]>(() => {
  const kw = sseSearchText.value.trim().toLowerCase()
  if (!kw) return props.SSETaskListTableData

  return props.SSETaskListTableData.filter((item: SSETrafficItem) => {
    const textFields: (string | number | undefined)[] = [
      item.Domain, item.URL, item.Method, item.RemoteIp,
      item.MIME, item.Proto, item.Title, item.TLS,
      item.SSEEventType, item.SSEEventID, item.SSEEventData,
      sseStatusText(item.StatusType),
      String(item.StatusCode ?? ''),
      String(item.RequestLength ?? ''),
      String(item.ResponseLength ?? ''),
      item.RawRequestOriginal,
      item.RawResponseOriginal,
    ]
    return textFields.some(f => f != null && String(f).toLowerCase().includes(kw))
  })
})

/**
 * 搜索触发回调：sseFilteredData 响应式自动更新，
 * 此处额外处理选中行是否还在结果中，若不在则清空编辑器。
 */
function onSseSearch(): void {
  if (sseCurrentRow.value) {
    const stillVisible = sseFilteredData.value.find(
        (item: SSETrafficItem) => item.IdeTraffic === sseCurrentRow.value!.IdeTraffic
    )
    if (!stillVisible) {
      sseCurrentRow.value = null
      sseEditor1?.setValue('')
      sseEditor2?.setValue('')
    }
  }
}

// ============================================================
// ===== StatusType 辅助 ======================================
// ============================================================

/**
 * StatusType → 中文文本映射
 * @param type - 状态类型（0/1/3）
 * @returns 对应的中文描述字符串
 */
function sseStatusText(type: number): string {
  const map: Record<number, string> = { 0: t('common.establishConnection'), 1: t('common.sseEvent'), 3: t('common.closeConnection') }
  return map[type] ?? t('common.unknown')
}

/**
 * StatusType → 徽章 CSS class 映射
 * @param type - 状态类型（0/1/3）
 * @returns 对应的 CSS class 字符串
 */
function sseStatusClass(type: number): string {
  const map: Record<number, string> = {
    0: 'sse-status--connect',
    1: 'sse-status--event',
    3: 'sse-status--close',
  }
  return map[type] ?? ''
}

// ============================================================
// ===== 编辑器模式 ===========================================
// ============================================================
/**
 * 根据当前选中行的 StatusType 计算编辑器显示模式：
 * - 'empty'     : 未选中任何行
 * - 'handshake' : StatusType=0（建立连接）
 * - 'event'     : StatusType=1（SSE 事件）
 * - 'close'     : StatusType=3（关闭连接）
 */
const sseEditorMode = computed<EditorMode>(() => {
  if (!sseCurrentRow.value) return 'empty'
  switch (sseCurrentRow.value.StatusType) {
    case 0: return 'handshake'
    case 1: return 'event'
    case 3: return 'close'
    default: return 'empty'
  }
})

// ============================================================
// ===== 虚拟滚动 =============================================
// ============================================================
const sseScrollTop         = ref<number>(0)
const sseTableContainerRef = ref<HTMLElement | null>(null)
const sseTableHeight       = ref<number>(200)

/**
 * 虚拟滚动计算：根据当前滚动位置和可视高度，
 * 计算应渲染的起止行索引、总高度和顶部偏移量。
 */
const sseVirtualInfo = computed<VirtualScrollInfo>(() => {
  const total    = sseFilteredData.value.length
  const startIdx = Math.max(0, Math.floor(sseScrollTop.value / SSE_ITEM_HEIGHT) - SSE_BUFFER)
  const cnt      = Math.ceil(sseTableHeight.value / SSE_ITEM_HEIGHT) + SSE_BUFFER * 2
  const endIdx   = Math.min(total, startIdx + cnt)
  return {
    startIdx,
    endIdx,
    totalHeight: total * SSE_ITEM_HEIGHT,
    offsetTop:   startIdx * SSE_ITEM_HEIGHT,
  }
})

/** 当前虚拟滚动窗口内需渲染的行数据 */
const sseVirtualRows = computed<SSETrafficItem[]>(() =>
    sseFilteredData.value.slice(sseVirtualInfo.value.startIdx, sseVirtualInfo.value.endIdx)
)

/**
 * 表格容器滚动事件处理，更新虚拟滚动位置
 * @param e - 滚动事件对象
 */
function onSseTableScroll(e: Event): void {
  sseScrollTop.value = (e.target as HTMLElement).scrollTop
}

// ============================================================
// ===== 编辑器实例 ===========================================
// ============================================================
const sseEditorElement1  = ref<HTMLElement | null>(null)
const sseEditorElement2  = ref<HTMLElement | null>(null)
// 请求/响应各自装载状态（2026-10-21）：大文本分块插入期间在对应报文框上方显示细进度条
const { loading: sseReqLoading, begin: beginSseReqLoad } = usePacketSideLoading()
const { loading: sseResLoading, begin: beginSseResLoad } = usePacketSideLoading()
const sseInputAreaHeight = ref<number>(200)
const sseActiveTab       = ref<string>('request')
const sseIsSplitView     = ref<boolean>(false)
const sseLeftPaneFlex    = ref<string>('1 1 50%')
const sseRightPaneFlex   = ref<string>('1 1 50%')
const sseRequestText     = ref<string>('')
const sseResponseText    = ref<string>('')

// ---- Hex 模式状态（仅 handshake 模式有效） ----
const sseRequestHexMode  = ref<boolean>(false)
const sseResponseHexMode = ref<boolean>(false)
const sseHexEditor1Ref   = ref<InstanceType<typeof HexEditor> | null>(null)
const sseHexEditor2Ref   = ref<InstanceType<typeof HexEditor> | null>(null)

/** 编辑器1实例（请求/SSE事件内容编辑器） */
let sseEditor1: ReturnType<typeof useHttpEditor> | null = null
/** 编辑器2实例（响应头编辑器，仅 handshake 模式使用） */
let sseEditor2: ReturnType<typeof useHttpEditor> | null = null

// ============================================================
// ===== 更新编辑器内容 =======================================
// ============================================================

// 大文本分块插入（完整内容不截断）
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function setSseText(api: any, text: string): Promise<void> {
  if (!api) return
  const s = String(text || '')
  if (s.length > PROGRESSIVE_MIN_CHARS) await api.setValueProgressive?.(s)
  else api.setValue(s)
}

/** 统一装载入口：按侧显示进度条（2026-10-21），Hex 关闭/分屏切换等路径也复用 */
async function applySseSide(side: 'request' | 'response', text: string): Promise<void> {
  const done = side === 'request' ? beginSseReqLoad() : beginSseResLoad()
  try {
    await setSseText(side === 'request' ? sseEditor1 : sseEditor2, String(text || ''))
  } finally {
    done()
  }
}

/**
 * 更新 editor1（请求头 / SSE 事件数据）
 *   StatusType=0：拼接请求行 + RawRequestOriginal
 *   StatusType=1：显示 SSEEventData（纯字符串）+ 元信息
 */
function sseUpdateEditor1(): void {
  if (!sseCurrentRow.value || !sseEditor1) return
  const row  = sseCurrentRow.value
  let   text = ''

  if (row.StatusType === 0) {
    // 建立连接：拼接请求行 + 请求头
    const requestLine = `${row.Method ?? 'GET'} ${row.URL ?? ''} ${row.Proto ?? 'HTTP/1.1'}\r\n`
    text = requestLine + (row.RawRequestOriginal ?? '')
  } else if (row.StatusType === 1) {
    // SSE 事件数据（纯字符串，Go 端不做 base64 编码）
    // 拼接事件元信息 + 数据
    const parts: string[] = []
    if (row.SSEEventType) parts.push(`event: ${row.SSEEventType}`)
    if (row.SSEEventID)   parts.push(`id: ${row.SSEEventID}`)
    if (row.SSERetry)     parts.push(`retry: ${row.SSERetry}`)
    if (row.SSEEventData) parts.push(`data: ${row.SSEEventData}`)
    text = parts.length > 0 ? parts.join('\r\n') : t('common.sseNoEventData')
  }

  sseRequestText.value = text
  // 仅在非 Hex 模式下直接写入编辑器
  if (!sseRequestHexMode.value) {
    void applySseSide('request', text)
  }
}

/**
 * 更新 editor2（响应头，仅 StatusType=0 时使用）
 * 建立连接行：拼接响应状态行 + RawResponseOriginal
 */
function sseUpdateEditor2(): void {
  if (!sseCurrentRow.value || !sseEditor2) return
  const row  = sseCurrentRow.value
  let   text = ''

  if (row.StatusType === 0) {
    // 建立连接：拼接响应行 + 响应头
    const statusLine = `${row.Proto ?? 'HTTP/1.1'} ${row.StatusCode ?? 200} OK\r\n`
    text = statusLine + (row.RawResponseOriginal ?? '')
  }

  sseResponseText.value = text
  // 仅在非 Hex 模式下直接写入编辑器
  if (!sseResponseHexMode.value) {
    void applySseSide('response', text)
  }
}

// ============================================================
// ===== 选中行处理 ===========================================
// ============================================================
/**
 * 选中表格行，更新编辑器内容
 * @param IdeTraffic - 流量唯一标识符
 */
async function sseGetSelectRow(IdeTraffic: string | number): Promise<void> {
  const row = sseFilteredData.value.find(
      (item: SSETrafficItem) => item.IdeTraffic === IdeTraffic
  )
  if (!row) return
  sseCurrentRow.value = row

  await nextTick()

  if (row.StatusType === 0) {
    // 建立连接：初始显示请求 Tab，非分屏模式，清空并更新两个编辑器
    sseActiveTab.value   = 'request'
    sseIsSplitView.value = false
    sseEditor1?.clear()
    sseEditor2?.clear()
    sseUpdateEditor1()
    sseUpdateEditor2()
  } else if (row.StatusType === 1) {
    // SSE 事件：清除 Hex 模式，使用 editor1 显示事件内容
    sseRequestHexMode.value = false
    sseEditor1?.clear()
    sseUpdateEditor1()
  }
  // StatusType=3（关闭连接）：关闭提示面板，无需操作编辑器

  nextTick(() => {
    sseEditor1?.updateHeight()
    sseEditor2?.updateHeight()
  })
}

// ============================================================
// ===== Tab 切换（仅 handshake 模式有效）=====================
// ============================================================
/**
 * 切换请求/响应 Tab（仅在 handshake 编辑器模式下生效）
 * @param tab - 目标 Tab 名称（'request' | 'response'）
 */
function sseSetActiveTab(tab: string): void {
  if (sseEditorMode.value !== 'handshake') return
  sseActiveTab.value = tab
  nextTick(() => {
    sseEditor1?.updateHeight()
    sseEditor2?.updateHeight()
  })
}

// ============================================================
// ===== Hex 切换（仅 handshake 模式有效）=====================
// ============================================================
/**
 * 切换请求编辑器的 Hex 模式（仅在 handshake 编辑器模式下生效）
 * 关闭 Hex 模式时将文本内容回写到编辑器
 */
function sseToggleRequestHex(): void {
  if (sseEditorMode.value !== 'handshake') return
  sseRequestHexMode.value = !sseRequestHexMode.value
  if (!sseRequestHexMode.value) {
    nextTick(() => { void applySseSide('request', sseRequestText.value || '') })
  }
}

/**
 * 切换响应编辑器的 Hex 模式（仅在 handshake 编辑器模式下生效）
 * 关闭 Hex 模式时将文本内容回写到编辑器
 */
function sseToggleResponseHex(): void {
  if (sseEditorMode.value !== 'handshake') return
  sseResponseHexMode.value = !sseResponseHexMode.value
  if (!sseResponseHexMode.value) {
    nextTick(() => { void applySseSide('response', sseResponseText.value || '') })
  }
}

/**
 * Hex 编辑器1内容变化回调，同步到 sseRequestText
 * @param newText - 新的文本内容
 */
function onSseHex1Change(newText: string): void {
  sseRequestText.value = newText
}

/**
 * Hex 编辑器2内容变化回调，同步到 sseResponseText
 * @param newText - 新的文本内容
 */
function onSseHex2Change(newText: string): void {
  sseResponseText.value = newText
}

// ============================================================
// ===== 分屏（仅 handshake 模式有效）=========================
// ============================================================
/**
 * 切换左右分屏模式（仅在 handshake 编辑器模式下生效）
 * 开启分屏后同步刷新两个编辑器的内容和高度
 */
function sseToggleSplitView(): void {
  if (sseEditorMode.value !== 'handshake') return
  sseIsSplitView.value = !sseIsSplitView.value
  nextTick(() => {
    sseEditor1?.updateHeight()
    sseEditor2?.updateHeight()
    if (sseIsSplitView.value) {
      void applySseSide('request', sseRequestText.value)
      void applySseSide('response', sseResponseText.value)
    }
  })
}

/**
 * 水平拖拽分割条，动态调整左右编辑器面板宽度
 * @param event - 鼠标按下事件
 */
function sseStartHorizontalDrag(event: MouseEvent): void {
  const container = (event.target as HTMLElement).parentElement
  if (!container) return
  const totalW = container.getBoundingClientRect().width - 5
  let   lastX  = event.clientX

  function onMove(e: MouseEvent): void {
    const delta  = e.clientX - lastX
    lastX        = e.clientX
    const leftEl  = container.querySelector<HTMLElement>('.editor-pane:first-child')
    const rightEl = container.querySelector<HTMLElement>('.editor-pane:last-child')
    if (!leftEl || !rightEl) return
    const newL          = Math.max(150, Math.min(totalW - 150, leftEl.getBoundingClientRect().width + delta))
    leftEl.style.flex   = `0 0 ${newL}px`
    rightEl.style.flex  = `0 0 ${totalW - newL}px`
    sseEditor1?.updateHeight()
    sseEditor2?.updateHeight()
  }

  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup',   onUp)
    document.body.style.cursor     = ''
    document.body.style.userSelect = ''
  }

  document.body.style.cursor     = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup',   onUp)
}

// ============================================================
// ===== 上下分割线拖动（表格 ↔ 编辑器高度）==================
// ============================================================
/** 是否正在拖动上下分割线 */
const sseIsDragging = ref<boolean>(false)
/** 拖动开始时的鼠标 Y 坐标 */
const sseInitialY   = ref<number>(0)

/**
 * 开始拖动上下分割线
 * @param event - 鼠标按下事件
 */
function sseStartDrag(event: MouseEvent): void {
  sseIsDragging.value = true
  sseInitialY.value   = event.clientY
  document.addEventListener('mousemove', sseOnDrag)
  document.addEventListener('mouseup',   sseStopDrag)
  document.body.style.userSelect = 'none'
  document.body.style.cursor     = 'ns-resize'
}

/**
 * 拖动中：动态调整表格高度和编辑器高度
 * @param event - 鼠标移动事件
 */
function sseOnDrag(event: MouseEvent): void {
  if (!sseIsDragging.value) return
  const delta              = event.clientY - sseInitialY.value
  sseTableHeight.value     = Math.max(80, sseTableHeight.value     + delta)
  sseInputAreaHeight.value = Math.max(80, sseInputAreaHeight.value - delta)
  sseInitialY.value        = event.clientY
  // 关闭/空面板通过 :style 绑定自动响应高度；编辑器需手动通知
  sseEditor1?.updateHeight()
  sseEditor2?.updateHeight()
}

/** 停止拖动上下分割线，移除事件监听 */
function sseStopDrag(): void {
  sseIsDragging.value = false
  document.removeEventListener('mousemove', sseOnDrag)
  document.removeEventListener('mouseup',   sseStopDrag)
  document.body.style.userSelect = ''
  document.body.style.cursor     = ''
}

// ============================================================
// ===== 列宽调整 =============================================
// ============================================================
/** 是否正在调整列宽 */
const sseIsResizing          = ref<boolean>(false)
/** 当前正在调整的列索引 */
const sseResizingColumnIndex = ref<number>(-1)
/** 调整列宽时鼠标起始 X 坐标 */
const sseStartX              = ref<number>(0)
/** 调整列宽时列的初始宽度（像素数值） */
const sseStartWidth          = ref<number>(0)

/**
 * 拖动调整复选框列宽
 * @param event - 鼠标按下事件
 */
function onSseResizeCheckboxCol(event: MouseEvent): void {
  event.preventDefault()
  event.stopPropagation()
  const initX = event.clientX
  const initW = sseCheckboxColWidth.value

  function onMove(e: MouseEvent): void {
    sseCheckboxColWidth.value      = Math.max(40, initW + (e.clientX - initX))
    document.body.style.cursor     = 'col-resize'
  }

  function onUp(): void {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup',   onUp)
    document.body.style.cursor     = ''
    document.body.style.userSelect = ''
  }

  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup',   onUp)
}

/**
 * 开始拖动调整指定列宽
 * @param event       - 鼠标按下事件
 * @param columnIndex - 列在 sseTableColumns 中的索引
 */
function onSseResizeStart(event: MouseEvent, columnIndex: number): void {
  event.preventDefault()
  event.stopPropagation()
  if (columnIndex < 0 || columnIndex >= sseTableColumns.length) return
  sseIsResizing.value          = true
  sseResizingColumnIndex.value = columnIndex
  sseStartX.value              = event.clientX
  sseStartWidth.value          = parseInt(sseTableColumns[columnIndex].width) || 120
  document.addEventListener('mousemove', onSseColumnResize)
  document.addEventListener('mouseup',   onSseResizeEnd)
  document.body.style.userSelect = 'none'
  document.body.style.cursor     = 'col-resize'
}

/**
 * 拖动中：实时更新正在调整的列宽，最小宽度 50px
 * @param event - 鼠标移动事件
 */
function onSseColumnResize(event: MouseEvent): void {
  if (!sseIsResizing.value || sseResizingColumnIndex.value === -1) return
  sseTableColumns[sseResizingColumnIndex.value].width =
      Math.max(50, sseStartWidth.value + (event.clientX - sseStartX.value)) + 'px'
}

/** 停止列宽调整，重置状态并移除事件监听 */
function onSseResizeEnd(): void {
  sseIsResizing.value          = false
  sseResizingColumnIndex.value = -1
  document.removeEventListener('mousemove', onSseColumnResize)
  document.removeEventListener('mouseup',   onSseResizeEnd)
  document.body.style.userSelect = ''
  document.body.style.cursor     = ''
}

// ============================================================
// ===== 右键菜单 =============================================
// ============================================================
/** 右键上下文菜单是否可见 */
const sseContextMenuVisible = ref<boolean>(false)
/** 右键菜单 X 坐标（屏幕像素） */
const sseMenuX              = ref<number>(0)
/** 右键菜单 Y 坐标（屏幕像素） */
const sseMenuY              = ref<number>(0)

/**
 * 显示右键上下文菜单
 * @param event - 鼠标右键事件
 */
function showSseContextMenu(event: MouseEvent): void {
  sseContextMenuVisible.value = true
  sseMenuX.value              = event.clientX
  sseMenuY.value              = event.clientY
  event.preventDefault()
}

/**
 * 右键菜单：格式化 JSON（2026-11-07，用户需求：报文框右键统一提供）。
 * 与重放模块同口径（utils/packetJsonFormat.ts）——只处理 Body 部分（Header 原样保留），
 * 紧凑↔格式化自动切换；非 JSON 静默忽略。菜单不分侧 ⇒ 作用于请求侧报文框 sseEditor1。
 */
function sseFormatJson(): void {
  sseContextMenuVisible.value = false
  const inst = sseEditor1
  if (!inst) return
  const r = formatPacketJsonText(inst.getValue() || '')
  if (!r) return
  inst.setValue(r.text)
}

/**
 * 右键菜单：将当前选中行的 SSE 数据发送到 Replay 模块
 * 构造 packetData 后通过 eventBus 发出 'newTask:sendToReplaySSE' 事件
 */
function sseSendToReplay(): void {
  sseContextMenuVisible.value = false
  const row = sseCurrentRow.value
  if (!row) return

  const packetData: ReplayPacket = {
    name:               `SSE ${row.URL || ''}`,
    wsFlag:             2,
    packetType:         'sse',
    StatusType:         row.StatusType, // 0=建立连接 1=SSE事件 3=关闭连接（无发送）
    SSEUrl:             row.SSEUrl || row.URL || '',
    SSEHeader:          row.SSEHeader || row.RawRequestOriginal || '',
    SSEEventData:       row.SSEEventData || '',
    SSEEventType:       row.SSEEventType || '',
    SSEEventID:         row.SSEEventID || '',
    SSEResponseMessage: row.RawResponseOriginal || '',
    IdeTraffic:         row.IdeTraffic,
  }

  nextTick(() => {
    eventBus.emit('newTask:sendToReplaySSE', JSON.parse(JSON.stringify(packetData)))
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
}

/** 行右键「发送到爆破列表」（3.538）：仅握手行（StatusType=0）有完整 HTTP 请求可当模板；
 *  SSE/WS 消息帧不是 HTTP 报文，发到爆破没有意义。落点由 App 仲裁（空实例吸收/新建动态页签）。 */
function sseSendToBrute(): void {
  sseContextMenuVisible.value = false
  const row = sseCurrentRow.value
  if (!row) return
  // RawRequestOriginal 可能是 base64（控制器 []byte 口径）也可能是纯文本，统一还原
  const req = decodeMaybeBase64Text(row.RawRequestOriginal || row.SSEHeader || '')
  if (Number(row.StatusType) !== 0 || !req.trim()) {
    $alert.warning(t('common.tip'), t('NewWebTask.BruteHandshakeOnly'))
    return
  }
  sendPacketToBrute({
    requestText: req,
    isHttps: isHttpsFromUrl(row.SSEUrl || row.URL || ''),
  })
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

/**
 * 右键菜单：清除当前选中行及编辑器内容
 */
function sseClearData(): void {
  sseContextMenuVisible.value = false
  sseCurrentRow.value         = null
  sseRequestText.value        = ''
  sseResponseText.value       = ''
  sseEditor1?.setValue('')
  sseEditor2?.setValue('')
}

// ============================================================
// ===== 全选 =================================================
// ============================================================
/**
 * 切换全选/反全选：目标态由 sseIsAllSelected 决定（幂等，与 :checked 视觉一致）
 */
/** 表头全选的视觉状态（2026-11-07）：由数据驱动，空列表不得显示"全选"（every 空数组恒 true） */
const sseIsAllSelected = computed(() =>
    sseFilteredData.value.length > 0 && sseFilteredData.value.every((item: SSETrafficItem) => item.Selected)
)
const sseIsIndeterminate = computed(() => {
    const n = sseFilteredData.value.filter((item: SSETrafficItem) => item.Selected).length
    return n > 0 && n < sseFilteredData.value.length
})
function sseSelectAll(): void {
  const target = !sseIsAllSelected.value
  sseFilteredData.value.forEach((item: SSETrafficItem) => { item.Selected = target })
}

// ============================================================
// ===== 状态码着色 ===========================================
// ============================================================
/**
 * 根据 HTTP 状态码返回对应的 CSS class
 * @param code - HTTP 状态码
 * @returns CSS class 字符串（'status-2xx' | 'status-3xx' | 'status-4xx' | 'status-5xx' | ''）
 */
function statusCodeClass(code: number): string {
  if (!code) return ''
  if (code >= 200 && code < 300) return 'status-2xx'
  if (code >= 300 && code < 400) return 'status-3xx'
  if (code >= 400 && code < 500) return 'status-4xx'
  if (code >= 500)               return 'status-5xx'
  return ''
}

// ============================================================
// ===== 点击外部关闭菜单 =====================================
// ============================================================
/**
 * 全局点击事件处理：点击右键菜单或列设置菜单外部区域时自动关闭对应菜单
 * @param event - 鼠标点击事件
 */
function handleSseClickOutside(event: MouseEvent): void {
  if (sseContextMenuVisible.value) {
    const menu = document.querySelector<HTMLElement>('.context-menu')
    if (menu && !menu.contains(event.target as Node)) sseContextMenuVisible.value = false
  }
  if (sseShowColumnMenu.value) {
    const colMenu = document.querySelector<HTMLElement>('.column-setting-menu')
    if (colMenu && !colMenu.contains(event.target as Node)) sseShowColumnMenu.value = false
  }
}

/** 本地缓存数据（备用，当前逻辑使用 props.SSETaskListTableData） */
const localData = reactive<SSETrafficItem[]>([])

// ============================================================
// ===== 监听数据更新 =========================================
// ============================================================
/**
 * 监听 SSETaskListTableData 变化：若当前选中行数据有更新，
 * 同步刷新 sseCurrentRow 引用以触发编辑器内容更新
 */
watch(
    () => props.SSETaskListTableData,
    () => {
      if (!sseCurrentRow.value) return
      const updated = props.SSETaskListTableData.find(
          (item: SSETrafficItem) => item.IdeTraffic === sseCurrentRow.value!.IdeTraffic
      )
      if (updated) {
        sseCurrentRow.value = updated
      }
    },
    { deep: true }
)

// ============================================================
// ===== 生命周期 =============================================
// ============================================================
onMounted(async () => {
  await nextTick()

  // 初始化两个 HTTP 编辑器实例
  sseEditor1 = useHttpEditor(sseEditorElement1, { editorHeight: sseInputAreaHeight.value })
  sseEditor2 = useHttpEditor(sseEditorElement2, { editorHeight: sseInputAreaHeight.value })
  await sseEditor1.createEditor()
  await sseEditor2.createEditor()

  // 注册全局点击监听，用于关闭右键菜单和列设置菜单
  document.addEventListener('click', handleSseClickOutside)

  // 初始高度：表格占 60%，编辑器占 40%
  const h                  = window.innerHeight - 112   // 90 + 底部状态栏约 22px（2026-11-28）
  sseTableHeight.value     = Math.floor(h * 0.6)
  sseInputAreaHeight.value = Math.floor(h * 0.4)
})

onUnmounted(() => {
  // 销毁编辑器实例，防止内存泄漏
  sseEditor1?.destroyEditor()
  sseEditor2?.destroyEditor()
  document.removeEventListener('click', handleSseClickOutside)
})

onBeforeUnmount(() => {
  // 移除可能残留的鼠标事件监听，防止组件销毁后仍响应事件
  document.removeEventListener('mousemove', sseOnDrag)
  document.removeEventListener('mouseup',   sseStopDrag)
  document.removeEventListener('mousemove', onSseColumnResize)
  document.removeEventListener('mouseup',   onSseResizeEnd)
})
</script>

<style src="@/components/css/NewWebTask/SSE_ScanUrl.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
