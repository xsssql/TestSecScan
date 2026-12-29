<template>
  <div class="hook-traffic-list">
    <div class="hook-search-section">
      <div class="hook-search-input-group">
        <input
            type="text"
            class="hook-search-input"
            :placeholder="$t('Hook.Ph.Search')"
            v-model="searchQuery"
            @keyup.enter="handleEnterSearch"
        />
        <button class="hook-search-button" @click="handleEnterSearch">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
          {{ $t('common.search') }}
        </button>
      </div>
    </div>

    <div class="hook-table-section">
      <div
          ref="tableContainerRef"
          class="hook-table-container"
          :style="{ height: `${tableHeight}px` }"
      >
        <table class="hook-data-table">
          <thead class="hook-table-header">
          <tr>
            <!-- 复选框列（无拖拽） -->
            <th class="hook-checkbox-column" style="width: 50px;">
              <div class="hook-checkbox-header">
                <input type="checkbox" @change="handleSelectAll" :checked="isAllSelected" />
              </div>
            </th>
            <!-- 自增序号（无拖拽） -->
            <th class="hook-seq-column" style="width: 50px;">#</th>
            <!-- 第二列：PackIde（支持拖拽） -->
            <th class="hook-resizable-column" :style="{ width: columnWidths.PackIde + 'px' }">
              PackIde
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'PackIde')"></span>
            </th>
            <!-- 以下字段列均可拖拽调整宽度 -->
            <th class="hook-resizable-column" v-show="columnVisibility.WebsiteTitle" :style="{ width: columnWidths.WebsiteTitle + 'px' }">
              {{ $t('Hook.Field.SiteTitle') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'WebsiteTitle')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.Domain" :style="{ width: columnWidths.Domain + 'px' }">
              {{ $t('Hook.Field.Host') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'Domain')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.RequestUrl" :style="{ width: columnWidths.RequestUrl + 'px' }">
              {{ $t('common.requestUrl') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'RequestUrl')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.RequestMethod" :style="{ width: columnWidths.RequestMethod + 'px' }">
              {{ $t('common.requestMethod') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'RequestMethod')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.HookKeyword" :style="{ width: columnWidths.HookKeyword + 'px' }">
              {{ $t('Hook.Field.Keyword') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'HookKeyword')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.ReqMIME" :style="{ width: columnWidths.ReqMIME + 'px' }">
              reqMIME
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'ReqMIME')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.RequestLength" :style="{ width: columnWidths.RequestLength + 'px' }">
              {{ $t('Hook.Field.RequestLength') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'RequestLength')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.RequestTime" :style="{ width: columnWidths.RequestTime + 'px' }">
              {{ $t('Hook.Field.RequestTime') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'RequestTime')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.RequestDuration" :style="{ width: columnWidths.RequestDuration + 'px' }">
              {{ $t('Hook.Field.RequestDuration') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'RequestDuration')"></span>
            </th>
            <th class="hook-resizable-column" v-show="columnVisibility.StatusCode" :style="{ width: columnWidths.StatusCode + 'px' }">
              {{ $t('Hook.Field.StatusCode') }}
              <span class="resize-handle" @mousedown.stop="startColResize($event, 'StatusCode')"></span>
            </th>

            <!-- 操作列：列显示设置（无拖拽） -->
            <th class="hook-action-column" style="width: 40px;">
              <div class="column-toggle-btn" @click.stop="toggleColumnMenu">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="3"/><path d="M12 1v4M12 19v4M4.22 4.22l2.83 2.83M16.95 16.95l2.83 2.83M1 12h4M19 12h4M4.22 19.78l2.83-2.83M16.95 7.05l2.83-2.83"/></svg>
              </div>
              <div v-if="showColumnMenu" class="column-menu-dropdown" @click.stop>
                <label v-for="col in columnOptions" :key="col.key" class="column-menu-item">
                  <input type="checkbox" v-model="columnVisibility[col.key]" />
                  <span>{{ col.label }}</span>
                </label>
              </div>
            </th>
          </tr>
          </thead>
          <tbody class="hook-table-body">
          <tr
              v-for="(item, index) in currentPageData"
              :key="item.PackIde"
              class="hook-table-row"
              :class="{
                'hook-row-hover': hoverRow === item.PackIde,
                'hook-row-selected': currentRow && currentRow.PackIde === item.PackIde
              }"
              @mouseover="hoverRow = item.PackIde"
              @mouseleave="hoverRow = null"
              @click="selectRow(item)"
          >
            <td class="hook-checkbox-cell">
              <input
                  type="checkbox"
                  :checked="item.selected"
                  @change="toggleRowSelection(item.PackIde)"
                  @click.stop
              />
            </td>
            <td class="hook-seq-cell">{{ (currentPage - 1) * pageSize + index + 1 }}</td>
            <td class="hook-id-cell">{{ item.PackIde }}</td>
            <td v-show="columnVisibility.WebsiteTitle" class="hook-data-cell" :title="item.websiteTitle">{{ item.websiteTitle }}</td>
            <td v-show="columnVisibility.Domain" class="hook-data-cell" :title="item.Domain">{{ item.Domain }}</td>
            <td v-show="columnVisibility.RequestUrl" class="hook-data-cell" :title="item.requestUrl">{{ item.requestUrl }}</td>
            <td v-show="columnVisibility.RequestMethod" class="hook-data-cell">
              <span :class="`hook-method-${item.requestMethod.toLowerCase()}`">{{ item.requestMethod }}</span>
            </td>
            <td v-show="columnVisibility.HookKeyword" class="hook-data-cell hook-keyword-cell" :title="item.hookKeyword">{{ item.hookKeyword }}</td>
            <td v-show="columnVisibility.ReqMIME" class="hook-data-cell">{{ item.reqMIME }}</td>
            <td v-show="columnVisibility.RequestLength" class="hook-data-cell">{{ item.requestLength }}</td>
            <td v-show="columnVisibility.RequestTime" class="hook-data-cell">{{ item.requestTime }}</td>
            <td v-show="columnVisibility.RequestDuration" class="hook-data-cell">{{ item.requestDuration }}</td>
            <td v-show="columnVisibility.StatusCode" class="hook-data-cell" :class="`hook-status-${Math.floor(item.statusCode / 100)}xx`">
              {{ item.statusCode }}
            </td>

            <td class="hook-action-cell"></td>
          </tr>
          <tr v-if="filteredData.length === 0">
            <td :colspan="visibleColCount + 4" style="text-align: center; padding: 20px; color: #909399;">{{ $t('Hook.Empty.NoTraffic') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- 分页等其余部分保持不变 -->
    <div class="hook-pagination">
      <div class="hook-page-size-selector">
        <span>{{ $t('Hook.Label.PerPage') }}</span>
        <select v-model="pageSize" @change="currentPage = 1">
          <option :value="5">{{ $t('Hook.PageSize.5') }}</option>
          <option :value="10">{{ $t('Hook.PageSize.10') }}</option>
          <option :value="20">{{ $t('Hook.PageSize.20') }}</option>
          <option :value="50">{{ $t('Hook.PageSize.50') }}</option>
        </select>
      </div>

      <button :disabled="currentPage === 1" @click="goToPage(1)" class="hook-page-btn">{{ $t('common.firstPage') }}</button>
      <button :disabled="currentPage === 1" @click="goToPage(currentPage - 1)" class="hook-page-btn">{{ $t('common.prevPage') }}</button>

      <span class="hook-page-info">第 {{ currentPage }} / {{ totalPages }} 页 (共 {{ totalRows }} 条)</span>

      <button :disabled="currentPage === totalPages" @click="goToPage(currentPage + 1)" class="hook-page-btn">{{ $t('common.nextPage') }}</button>
      <button :disabled="currentPage === totalPages" @click="goToPage(totalPages)" class="hook-page-btn">{{ $t('common.lastPage') }}</button>
    </div>

    <!-- 下方请求/响应编辑器部分完全保持不变 -->
    <div class="hook-resize-divider" @mousedown="startDrag">
      <div class="hook-divider-handle"></div>
    </div>

    <nav class="hook-sub-navigation">
      <div class="hook-sub-tabs">
        <template v-if="!isSplitView">
          <button class="hook-sub-tab" :class="{ 'hook-active': activeTab === 'request' }" @click="setActiveTab('request')">
            <svg class="hook-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>
            {{ $t('common.requestContent') }}
          </button>
          <button class="hook-sub-tab" :class="{ 'hook-active': activeTab === 'response' }" @click="setActiveTab('response')">
            <svg class="hook-tab-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/></svg>
            {{ $t('common.responseContent') }}
          </button>

          <template v-if="activeTab === 'request'">
            <button class="hook-sub-tab" :class="{ 'hook-active': requestViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleRequestHex">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
              Hex
            </button>
          </template>

          <template v-if="activeTab === 'response'">
            <button class="hook-sub-tab" :class="{ 'hook-active': responseViewMode === 'hex' }" style="margin-left:6px;font-size:11px;" :title="$t('common.toggleHex')" @click="toggleResponseHex">
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
              Hex
            </button>
          </template>
        </template>

        <template v-else>
          <span class="split-pane-label">{{ $t('common.requestContent') }}</span>
          <button class="hook-sub-tab" :class="{ 'hook-active': requestViewMode === 'hex' }" style="font-size:11px;" :title="$t('common.requestHex')" @click="toggleRequestHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
            Hex
          </button>
          <div style="flex:1;"></div>
          <span class="split-pane-label">{{ $t('common.responseContent') }}</span>
          <button class="hook-sub-tab" :class="{ 'hook-active': responseViewMode === 'hex' }" style="font-size:11px;" :title="$t('common.responseHex')" @click="toggleResponseHex">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>
            Hex
          </button>
        </template>

        <button
            class="hook-sub-tab"
            :class="{ 'hook-active': isSplitView }"
            style="margin-left:auto;padding:6px 10px;flex-shrink:0;"
            :title="$t('common.splitCompare')"
            @click="toggleSplitView"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="9" height="18" rx="1"/><rect x="13" y="3" width="9" height="18" rx="1"/>
          </svg>
        </button>
      </div>
    </nav>

    <div
        class="hook-content-editor"
        :class="isSplitView ? 'hook-content-editor-split' : 'hook-content-editor-single'"
        :style="{ height: inputAreaHeight + 'px' }"
    >
      <div
          class="hook-editor-pane"
          :class="{ 'pane-hidden': !isSplitView && activeTab !== 'request' }"
          :style="isSplitView ? { flex: '1 1 50%' } : {}"
      >
        <div class="hook-editor-wrapper">
          <PacketLoadingBar :loading="reqLoading" />
          <div v-show="requestViewMode === 'normal'" class="hook-codemirror-container">
            <textarea ref="editorElement1"></textarea>
          </div>
          <div v-show="requestViewMode === 'hex'" class="hook-hex-container">
            <HexEditor
                ref="hexEditor1Ref"
                :rawBytes="requestBytes"
                style="height:100%;"
                @change="onHex1Change"
            />
          </div>
        </div>
      </div>

      <div v-show="isSplitView" class="hook-split-divider-vertical" @mousedown.prevent="startHorizontalDrag"></div>

      <div
          class="hook-editor-pane"
          :class="{ 'pane-hidden': !isSplitView && activeTab !== 'response' }"
          :style="isSplitView ? { flex: '1 1 50%' } : {}"
      >
        <div class="hook-editor-wrapper">
          <PacketLoadingBar :loading="resLoading" />
          <div v-show="responseViewMode === 'normal'" class="hook-codemirror-container">
            <textarea ref="editorElement2"></textarea>
          </div>
          <div v-show="responseViewMode === 'hex'" class="hook-hex-container">
            <HexEditor
                ref="hexEditor2Ref"
                :rawBytes="responseBytes"
                style="height:100%;"
                @change="onHex2Change"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- 底部状态栏（2026-11-28 统一组件）：状态/耗时/最后请求时间（Hook 行自带 RequestTime/RequestDuration），
         响应大小在报文详情拉取后按 Base64 解码字节计 -->
    <PacketStatusBar
        boxed
        :status="currentRow?.statusCode || null"
        :elapsed-ms="Number(parseInt(currentRow?.requestDuration)) || null"
        :response-size="hookRespBytes > 0 ? hookRespBytes : null"
        :last-request-at="currentRow?.requestTime || ''"
    >
      <!-- 本包本侧编码（2026-11-29）：点击改这一侧解码编码，改完立即重解 -->
      <template #extra>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideRequest') }}
          <CharsetBadge
              :charset="''"
              :value="reqCharsetOverride"
              editable
              :title="$t('common.charsetTipRequest')"
              @change="onPickReqCharset"
          />
        </span>
        <span class="statusbar-charset">
          {{ $t('common.charsetSideResponse') }}
          <CharsetBadge
              :charset="''"
              :value="resCharsetOverride"
              editable
              :title="$t('common.charsetTipResponse')"
              @change="onPickResCharset"
          />
        </span>
      </template>
      <template #end>
        <span v-if="currentRow" class="statusbar-url" :title="currentRow.requestUrl">{{ currentRow.requestUrl }}</span>
      </template>
    </PacketStatusBar>

    <!-- 右键菜单（3.567：标准编辑动作 + 既有领域动作）
         ★ 容器必须 `@mousedown.prevent`：否则点菜单会先让 CodeMirror 失焦、选区消失。
         ★ 不用 @mouseleave 关菜单（2026-11-01）：指针滑向菜单/编解码二级浮层时扫过边缘
           会把整单带走；外部点击关闭由 handleGlobalClick（document click）负责。 -->
    <div v-if="ctxMenu.show" ref="editorCtxMenuEl" class="hook-context-menu" :style="{ top: ctxMenu.y + 'px', left: ctxMenu.x + 'px', zIndex: 9999 }" @mousedown.prevent v-ctx-fit>
      <ul class="hook-menu-list">
        <template v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'">
          <template v-for="it in ctxEditItems" :key="'ed-' + it.key">
            <li v-if="it.dividerBefore" class="hook-menu-divider"></li>
            <li class="hook-menu-item" :class="{ 'hook-menu-item-disabled': it.disabled }" @click="pickCtxEditItem(it)">
              {{ it.label }}<span v-if="it.keys" class="hook-menu-key">{{ it.keys }}</span>
            </li>
          </template>
          <li class="hook-menu-divider"></li>
        </template>
        <li v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'" class="hook-menu-item" @click="ctxSendToReplay">
          {{ $t('common.sendToReplay') }}
        </li>
        <li v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'" class="hook-menu-item" @click="ctxSendToBrute">
          {{ $t('common.sendToBrute') }}
        </li>
        <li v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'" class="hook-menu-item" @click="ctxFormatJson">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1" ry="1"/></svg>
          {{ $t('common.formatJson') }}
        </li>
        <li v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'" class="hook-menu-item" @click="ctxCompressJson">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="2" width="20" height="20" rx="2"/><line x1="8" y1="12" x2="16" y2="12"/></svg>
          {{ $t('Replay.Action.CompressJson') }}
        </li>
        <li class="hook-menu-divider" v-if="ctxMenu.target === 'editor1' || ctxMenu.target === 'editor2'"></li>
        <li class="hook-menu-item" @click="ctxClose">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          {{ $t('common.cancel') }}
        </li>
      </ul>
    </div>

  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onBeforeUnmount, nextTick, watch } from 'vue'
import { useHttpEditor } from '@/components/js/useHttpEditor'
// 3.567：报文框标准编辑动作（撤销/剪切/复制/粘贴/全选）的唯一实现
import { buildEditMenuItems, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（算法与「编码解码」模块同源；Ctrl+Z 可撤销）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import PacketStatusBar from '@/components/common/PacketStatusBar.vue'
import CharsetBadge from '@/components/common/CharsetBadge.vue'
import { usePacketSideLoading } from '@/components/js/utils/packetLoading'
import { $alert } from '@/components/js/utils/alert'
import tcpBus from "@/components/js/utils/tcpBus";
import {safeParseMessage} from "@/components/js/tools";
import { pageEncoding } from '@/components/js/utils/pageEncoding'
import { decodePacketInWorker } from '@/components/js/utils/packetCodecClient.ts'
import { eventBus } from '@/components/js/utils/eventBus'
import { sendPacketToBrute, isHttpsFromUrl } from '@/components/js/utils/bruteSend'

// 2026-09-10：页面编码变更（设置>基础设置，立即生效）→ 重新解码当前 Hook 数据包

const { t } = useI18n()
watch(pageEncoding, () => {
  void updateRequestEditor()
  void updateResponseEditor()
})

// ==================== Props 声明 ====================
const props = defineProps<{
  TaskIde?: string | null
}>()

// ========================= TCP 取消订阅函数 =========================
let unsubscribeTcp: any = null

// ==================== 响应式数据 ====================
const tableHeight = ref(250)
const inputAreaHeight = ref(200)
const hoverRow = ref<string | null>(null)
const currentRow = ref<any>(null)
const tableContainerRef = ref<any>(null)

// 编辑器引用
const editorElement1 = ref<any>(null)
const editorElement2 = ref<any>(null)
const hexEditor1Ref = ref<any>(null)
const hexEditor2Ref = ref<any>(null)

let editor1: any = null
let editor2: any = null

const requestText = ref<string>('')
const responseText = ref<string>('')
// 请求/响应各自装载状态（2026-10-21）：Worker 解码期间在对应报文框上方显示细进度条
const { loading: reqLoading, begin: beginReqLoad } = usePacketSideLoading()
const { loading: resLoading, begin: beginResLoad } = usePacketSideLoading()

const activeTab = ref<'request' | 'response'>('request')
const isSplitView = ref<boolean>(false)
const requestViewMode = ref<'normal' | 'hex'>('normal')
const responseViewMode = ref<'normal' | 'hex'>('normal')

const ctxMenu = reactive<{
  show: boolean
  x: number
  y: number
  target: string | null
}>({
  show: false,
  x: 0,
  y: 0,
  target: null
})

const requestBytes = computed(() => {
  if (!requestText.value) return new Uint8Array(0)
  try {
    const binary = atob(requestText.value)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return bytes
  } catch {
    return new Uint8Array(0)
  }
})

const responseBytes = computed(() => {
  if (!responseText.value) return new Uint8Array(0)
  try {
    const binary = atob(responseText.value)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return bytes
  } catch {
    return new Uint8Array(0)
  }
})

// ==================== 流量列表数据 ====================
const pageSize = ref(10)
const currentPage = ref(1)
const searchQuery = ref('')
const trafficData = ref<any[]>([])
const totalRows = ref(0)

// ==================== 列宽与可见性管理 ====================
const columnWidths = reactive({
  PackIde: 120,
  WebsiteTitle: 140,
  Domain: 120,
  RequestUrl: 220,
  RequestMethod: 70,
  HookKeyword: 120,
  ReqMIME: 80,
  RequestLength: 80,
  RequestTime: 120,
  RequestDuration: 70,
  StatusCode: 70
})

const columnVisibility = reactive({
  WebsiteTitle: true,
  Domain: true,
  RequestUrl: true,
  RequestMethod: true,
  HookKeyword: true,
  ReqMIME: true,
  RequestLength: true,
  RequestTime: true,
  RequestDuration: true,
  StatusCode: true
})

// 2026-09-19：改为 computed —— 原先在 setup 顶层求值，切语言后列名不重译（见 CLAUDE.md 3.193）
const columnOptions = computed(() => [
  { key: 'WebsiteTitle', label: t('Hook.Field.SiteTitle') },
  { key: 'Domain', label: t('Hook.Field.Host') },
  { key: 'RequestUrl', label: t('common.requestUrl') },
  { key: 'RequestMethod', label: t('common.requestMethod') },
  { key: 'HookKeyword', label: t('Hook.Field.Keyword') },
  { key: 'ReqMIME', label: 'reqMIME' },
  { key: 'RequestLength', label: t('Hook.Field.RequestLength') },
  { key: 'RequestTime', label: t('Hook.Field.RequestTime') },
  { key: 'RequestDuration', label: t('Hook.Field.RequestDuration') },
  { key: 'StatusCode', label: t('Hook.Field.StatusCode') }
])

const showColumnMenu = ref(false)

const toggleColumnMenu = () => {
  showColumnMenu.value = !showColumnMenu.value
}

// 关闭菜单的点击外部处理
const handleGlobalClick = (e: MouseEvent) => {
  const menu = document.querySelector('.column-menu-dropdown')
  const btn = document.querySelector('.column-toggle-btn')
  if (
      showColumnMenu.value &&
      menu && !menu.contains(e.target as Node) &&
      btn && !btn.contains(e.target as Node)
  ) {
    showColumnMenu.value = false
  }
  // 原有右键菜单关闭逻辑
  const ctx = document.querySelector('.hook-context-menu')
  if (ctx && !ctx.contains(e.target as Node)) {
    ctxClose()
  }
}

// 可见列数量（用于 colspan 计算）
const visibleColCount = computed(() => {
  return Object.values(columnVisibility).filter(Boolean).length
})

// ==================== 列宽拖拽逻辑 ====================
let colResizing: { key: string; startRight: number; startWidth: number; thElement: HTMLElement } | null = null

const startColResize = (e: MouseEvent, key: string) => {
  e.preventDefault()
  const th = (e.target as HTMLElement).closest('th') as HTMLElement
  if (!th) return
  const rect = th.getBoundingClientRect()
  colResizing = {
    key,
    startRight: rect.right,
    startWidth: rect.width,
    thElement: th
  }
  document.addEventListener('mousemove', onColResize)
  document.addEventListener('mouseup', stopColResize)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'col-resize'
}


const onColResize = (e: MouseEvent) => {
  if (!colResizing) return
  const delta = e.clientX - colResizing.startRight
  const newWidth = Math.max(50, colResizing.startWidth + delta)
  columnWidths[colResizing.key as keyof typeof columnWidths] = newWidth
}

const stopColResize = () => {
  if (colResizing) {
    colResizing = null
    document.removeEventListener('mousemove', onColResize)
    document.removeEventListener('mouseup', stopColResize)
    document.body.style.userSelect = ''
    document.body.style.cursor = ''
  }
}

// ==================== 后端数据请求方法 ====================
async function loadTrafficData(keyword = searchQuery.value) {
  if (!props.TaskIde) return

  // 清空当前表格，避免旧数据残留
  trafficData.value = []
  totalRows.value = 0

  try {
    const result = {
      CommandA: "GetTaskHookTrafficList",
      Data: {
        TaskIde: props.TaskIde,
        Search: keyword,
        CurrentPage: currentPage.value,
        Page: currentPage.value,
        PageSize: pageSize.value
      }
    }
    await window.api?.TcpSend("MainGui", result.CommandA, "", "", JSON.stringify(result))
  } catch (error) {
    console.error("加载 Hook 流量列表失败:", error)
  }
}

// ==================== 获取数据包详情 ====================
async function fetchPacketDetail(item: any) {
  if (!props.TaskIde || !item.PackIde) return

  // AI 请求 Hook 记录（2026-09-20）：报文**随列表内联返回**（HookSource="ai"，
  // 由 AiAgent 侧捕获后一并回传，见 TestSecScanAiAgent/aiAgent/aiHook.go）。
  // 这类记录在扫描节点上没有报文文件（PackIde 是 `aihook-` 前缀，节点从未见过），
  // 若照旧去问节点：① 只会拿到空/错误；② 下面那段"先清空"会把已内联的报文清掉，
  // 用户点开反而看到空白。故有内联报文就直接用，不发请求。
  if (item.hookSource === 'ai' || item.rawRequest || item.rawResponse) return

  // 先清空请求和响应数据，让编辑器显示为空白（等待中）
  const target = trafficData.value.find(i => i.PackIde === item.PackIde)
  if (target) {
    target.rawRequest = ''
    target.rawResponse = ''
  }
  // 如果当前选中的正是这一行，立刻刷新编辑器
  if (currentRow.value?.PackIde === item.PackIde) {
    updateRequestEditor()
    updateResponseEditor()
  }

  try {
    const result = {
      CommandA: "GetHookPacketDetail",
      Data: {
        TaskIde: props.TaskIde,
        PackIde: item.PackIde
      }
    }
    await window.api?.TcpSend("MainGui", result.CommandA, "scan", "", JSON.stringify(result))
  } catch (e) {
    console.error('获取数据包详情失败:', e)
  }
}

// ==================== 计算属性 ====================
// ── 本包本侧显式编码（2026-11-29）：状态栏徽章选择，优先级高于自动链；切行回 Auto ──
const reqCharsetOverride = ref<string>('Auto')
const resCharsetOverride = ref<string>('Auto')
function onPickReqCharset(v: string): void {
  reqCharsetOverride.value = v || 'Auto'
  void updateRequestEditor()
}
function onPickResCharset(v: string): void {
  resCharsetOverride.value = v || 'Auto'
  void updateResponseEditor()
}
watch(() => currentRow.value?.PackIde ?? '', () => {
  reqCharsetOverride.value = 'Auto'
  resCharsetOverride.value = 'Auto'
})
/** 当前选中行的响应字节数（2026-11-28 底部状态栏）：rawResponse 为 Base64，解码后按字节计；未拉取详情时为 0（不显示该项） */
const hookRespBytes = computed<number>(() => {
  const b64 = String(currentRow.value?.rawResponse || '')
  if (!b64) return 0
  try {
    return atob(b64).length
  } catch {
    return 0
  }
})
const filteredData = computed(() => {
  const q = searchQuery.value.toLowerCase()
  if (!q) return trafficData.value
  return trafficData.value.filter(item =>
      item.websiteTitle?.toLowerCase().includes(q) ||
      item.Domain?.toLowerCase().includes(q) ||
      item.requestUrl?.toLowerCase().includes(q) ||
      item.hookKeyword?.toLowerCase().includes(q) ||
      item.statusCode?.toString().includes(q)
  )
})

const totalPages = computed(() => {
  return Math.max(1, Math.ceil(totalRows.value / pageSize.value))
})

const currentPageData = computed(() => {
  return trafficData.value
})

const isAllSelected = computed(() =>
    currentPageData.value.length > 0 && currentPageData.value.every(i => i.selected)
)

// ==================== 分页方法 ====================
function goToPage(page: number) {
  if (page < 1 || page > totalPages.value) return
  currentPage.value = page
}

function handleSearch() {
  currentPage.value = 1
  loadTrafficData()
}

// ==================== 表格交互 ====================
const handleSelectAll = () => {
  const newVal = !isAllSelected.value
  currentPageData.value.forEach(i => (i.selected = newVal))
}

const toggleRowSelection = (packIde: string) => {
  const item = trafficData.value.find(i => i.PackIde === packIde)
  if (item) item.selected = !item.selected
}

const selectRow = (item: any) => {
  currentRow.value = item
  // 发送请求获取详情
  fetchPacketDetail(item)
  // 如果已有详情立即更新（可能为空，等待回调更新）
  updateRequestEditor()
  updateResponseEditor()
}

const handleEnterSearch = () => {
  currentPage.value = 1
  loadTrafficData()
}

// ==================== 右键菜单 ====================
/** 标准编辑动作（撤销 剪切·复制·粘贴 全选，3.567）——命令实现全应用唯一一份 */
const ctxEditItems = computed<any[]>(() => {
  void ctxMenu.show // 每次打开都重算实时选区/撤销栈（否则同一 target 再次打开会读到上次缓存）
  const inst: any = ctxMenu.target === 'editor2' ? editor2 : editor1
  const cm: any = inst?.getEditor?.() || null
  let canUndo = false
  try { canUndo = !!cm && cm.historySize().undo > 0 } catch { /* 读不到就当没有 */ }
  // 只读与否**取自编辑器自身**（useHttpEditor 暴露的 isReadonly），不靠调用方猜
  return buildEditMenuItems(cm, t, { readonly: !!inst?.isReadonly?.value, canUndo })
})

/** 点选标准编辑项：先关菜单再执行 */
function pickCtxEditItem(it: any): void {
  if (it.disabled) return
  ctxMenu.show = false
  it.run()
}

// ── 编码/解码 二级菜单（2026-10-31）：菜单每次打开重建 DOM ⇒ 开时挂、关时拆 ──
const editorCtxMenuEl = ref<HTMLElement | null>(null)
watch(() => ctxMenu.show, (show: boolean) => {
  if (!show) { detachPacketCodecRows(); return }
  nextTick(() => {
    if (!editorCtxMenuEl.value) return
    attachPacketCodecRows(editorCtxMenuEl.value, {
      getCm: () => {
        const inst: any = ctxMenu.target === 'editor2' ? editor2 : editor1
        return inst?.getEditor?.() || null
      },
      isEnabled: () => {
        const inst: any = ctxMenu.target === 'editor2' ? editor2 : editor1
        const cm: any = inst?.getEditor?.() || null
        return !!cm && !inst?.isReadonly?.value && !!(cm.somethingSelected && cm.somethingSelected())
      },
      onPick: () => { ctxMenu.show = false },
    })
  })
})

const setupEditorContextMenu = () => {
  nextTick(() => {
    const wrapper1 = editorElement1.value?.nextElementSibling
    const wrapper2 = editorElement2.value?.nextElementSibling

    if (wrapper1) {
      wrapper1.addEventListener('contextmenu', (e: MouseEvent) => {
        e.preventDefault()
        e.stopPropagation()
        // 2026-12-17：已有选区保留（编码/解码/剪切/复制都作用于它）；无选区才把光标移到右键处
        preparePacketContextMenu(editor1?.getEditor?.(), e)
        ctxMenu.show = true
        ctxMenu.x = e.clientX
        ctxMenu.y = e.clientY
        ctxMenu.target = 'editor1'
      })
    }

    if (wrapper2) {
      wrapper2.addEventListener('contextmenu', (e: MouseEvent) => {
        e.preventDefault()
        e.stopPropagation()
        preparePacketContextMenu(editor2?.getEditor?.(), e)
        ctxMenu.show = true
        ctxMenu.x = e.clientX
        ctxMenu.y = e.clientY
        ctxMenu.target = 'editor2'
      })
    }
  })
}

/** base64 → latin1 文本兜底（decodePacketB64 失败时用；只作 requestText 兜底展示） */
function rawB64ToText(b64: string): string {
  try { return atob(b64) } catch { return '' }
}

/** 编辑器右键「发送到重放模块」（3.538 补齐，此前 Hook 面板没有该入口）：
 *  请求/响应两个编辑器都挂，发送的永远是**配对请求**（重放/爆破都以请求为对象，同拦截页签口径）；
 *  rawBase64 字节口径走 receivePacket 原始路径（与拦截页签同款载荷）。 */
const ctxSendToReplay = async () => {
  ctxMenu.show = false
  const row = currentRow.value
  if (!row?.rawRequest) return
  let decoded = ''
  try { decoded = (await decodePacketInWorker(row.rawRequest, { encoding: pageEncoding.value, host: row.Domain || row.requestUrl, side: 'request' })).text } catch { decoded = '' }
  eventBus.emit('newTask:sendToReplayRaw', {
    Domain: row.Domain || '',
    URL: row.requestUrl || '',
    Method: row.requestMethod || 'GET',
    requestText: decoded || rawB64ToText(row.rawRequest),   // receivePacket 要求非空
    rawBase64: row.rawRequest,                              // 唯一真实数据：原始字节
  })
  window.dispatchEvent(new CustomEvent('ai-goto-replay')) // 切到「数据包重放」页签并选中新包（2026-10-31）
  $alert.success(t('NewWebTask.InterceptReplayTitle'), t('NewWebTask.InterceptReplaySent'), 2500)
}

/** 编辑器右键「发送到爆破列表」（3.538）：请求包交「爆破列表」当模板，落点由 App 仲裁 */
const ctxSendToBrute = async () => {
  ctxMenu.show = false
  const row = currentRow.value
  if (!row?.rawRequest) return
  let decoded = ''
  try { decoded = (await decodePacketInWorker(row.rawRequest, { encoding: pageEncoding.value, host: row.Domain || row.requestUrl, side: 'request' })).text } catch { decoded = '' }
  sendPacketToBrute({
    requestText: decoded || rawB64ToText(row.rawRequest),
    rawBase64: row.rawRequest,
    isHttps: isHttpsFromUrl(row.requestUrl || ''),
    // 真实连接地址（2026-12-03）：与「发送到重放」同源，Host 头 ≠ 连接地址时爆破侧标签/下发按它来
    Domain: row.Domain || '',
  })
  $alert.success(t('NewWebTask.InterceptBruteTitle'), t('NewWebTask.InterceptBruteSent'), 2500)
}

const ctxFormatJson = () => {
  const inst = ctxMenu.target === 'editor1' ? editor1 : editor2
  const text = inst?.getValue?.()
  if (!text) return

  ctxMenu.show = false
  const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
  const parts = text.split(sep)

  if (parts.length < 2) {
    try {
      const formatted = JSON.stringify(JSON.parse(text), null, 2)
      inst?.setValue?.(formatted)
    } catch {
      $alert.warning(t('common.tip'), t('Replay.Alert.InvalidJson'))
    }
    return
  }

  const body = parts.slice(1).join(sep).trim()
  if (!body) return

  try {
    const formatted = JSON.stringify(JSON.parse(body), null, 2)
    inst?.setValue?.(parts[0] + sep + formatted)
  } catch {
    $alert.warning(t('common.tip'), t('Replay.Alert.BodyInvalidJson'))
  }
}

const ctxCompressJson = () => {
  const inst = ctxMenu.target === 'editor1' ? editor1 : editor2
  const text = inst?.getValue?.()
  if (!text) return

  ctxMenu.show = false
  const sep = text.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n'
  const parts = text.split(sep)

  if (parts.length < 2) {
    try {
      const compressed = JSON.stringify(JSON.parse(text))
      inst?.setValue?.(compressed)
    } catch {
      $alert.warning(t('common.tip'), t('Replay.Alert.InvalidJson'))
    }
    return
  }

  const body = parts.slice(1).join(sep).trim()
  if (!body) return

  try {
    const compressed = JSON.stringify(JSON.parse(body))
    inst?.setValue?.(parts[0] + sep + compressed)
  } catch {
    $alert.warning(t('common.tip'), t('Replay.Alert.BodyInvalidJson'))
  }
}

const ctxClose = () => {
  ctxMenu.show = false
  ctxMenu.target = null
}

/** Esc 关闭编辑器右键菜单（2026-11-01）：仅菜单打开时拦截，避免影响 CodeMirror 自身的 Esc 语义 */
const onEditorCtxEsc = (e: KeyboardEvent): void => {
  if (!ctxMenu.show) return
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); ctxClose() }
}

// ==================== 编辑器初始化 ====================
// 完整报文展示（不截断）：超 2MB 分块插入，避免主线程一次性建大文档
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
async function applyEditorText(api: any, text: string): Promise<void> {
  if (!api) return
  const s = String(text || '')
  if (s.length > PROGRESSIVE_MIN_CHARS) await api.setValueProgressive?.(s)
  else api.setValue(s)
}
const initEditors = async () => {
  // 3.567：关掉 useHttpEditor 的内置编辑菜单 —— 本面板有自己的右键菜单（已把标准编辑动作挂进去）
  editor1 = useHttpEditor(editorElement1, { editorHeight: inputAreaHeight.value, editMenu: false })
  // 响应侧只读：避免误编辑 + 大包只放展示前缀（Hex 仍看完整字节）
  editor2 = useHttpEditor(editorElement2, { editorHeight: inputAreaHeight.value, editMenu: false, readonly: true })

  await editor1.createEditor()
  await editor2.createEditor()
  setupEditorContextMenu()

  const defaultRequest = 'GET /api/test HTTP/1.1\nHost: example.com\nUser-Agent: Mozilla/5.0\n'
  const defaultResponse = 'HTTP/1.1 200 OK\nContent-Type: application/json\n\n{"status":"waiting"}'

  requestText.value = btoa(unescape(encodeURIComponent(defaultRequest)))
  responseText.value = btoa(unescape(encodeURIComponent(defaultResponse)))

  editor1.setValue(defaultRequest)
  editor2.setValue(defaultResponse)
}

// ==================== 编辑器更新 ====================
const updateRequestEditor = async () => {
  if (!currentRow.value || !editor1) return
  const raw = currentRow.value.rawRequest || ''
  requestText.value = raw

  if (requestViewMode.value === 'normal') {
    const done = beginReqLoad()
    try {
      // 2026-09-10：按全局页面编码解码（GBK 等站点手动指定后正常显示）
      // 2026-11-29：本包本侧显式编码（状态栏徽章）优先级最高
      const r = await decodePacketInWorker(raw, {
        encoding: pageEncoding.value,
        charset: reqCharsetOverride.value,
        host: currentRow.value.Domain || currentRow.value.requestUrl,
        side: 'request',
      })
      await applyEditorText(editor1, r.text)
    } catch {
      await applyEditorText(editor1, raw)
    } finally {
      done()
    }
  }
}

const updateResponseEditor = async () => {
  if (!currentRow.value || !editor2) return
  const raw = currentRow.value.rawResponse || ''
  responseText.value = raw

  if (responseViewMode.value === 'normal') {
    const done = beginResLoad()
    try {
      const r = await decodePacketInWorker(raw, {
        encoding: pageEncoding.value,
        charset: resCharsetOverride.value,
        host: currentRow.value.Domain || currentRow.value.requestUrl,
        side: 'response',
      })
      await applyEditorText(editor2, r.text)
    } catch {
      await applyEditorText(editor2, raw)
    } finally {
      done()
    }
  }
}

// ==================== 视图切换 ====================
const setActiveTab = (tab: 'request' | 'response') => {
  activeTab.value = tab
  nextTick(() => {
    if (tab === 'request') {
      editor1?.updateHeight()
      updateRequestEditor()
    } else {
      editor2?.updateHeight()
      updateResponseEditor()
    }
  })
}

const toggleRequestHex = () => {
  const newMode = requestViewMode.value === 'hex' ? 'normal' : 'hex'
  requestViewMode.value = newMode
  if (newMode === 'normal') {
    nextTick(() => {
      editor1?.updateHeight()
      updateRequestEditor()
    })
  }
}

const toggleResponseHex = () => {
  const newMode = responseViewMode.value === 'hex' ? 'normal' : 'hex'
  responseViewMode.value = newMode
  if (newMode === 'normal') {
    nextTick(() => {
      editor2?.updateHeight()
      updateResponseEditor()
    })
  }
}

const toggleSplitView = () => {
  isSplitView.value = !isSplitView.value
  nextTick(() => {
    editor1?.updateHeight()
    editor2?.updateHeight()
    if (isSplitView.value) {
      updateRequestEditor()
      updateResponseEditor()
    }
  })
}

// ==================== Hex 编辑器变更 ====================
const onHex1Change = (newBytes: Uint8Array | string) => {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    requestText.value = btoa(binary)
  } else {
    requestText.value = newBytes
  }
}

const onHex2Change = (newBytes: Uint8Array | string) => {
  if (newBytes instanceof Uint8Array) {
    let binary = ''
    for (let i = 0; i < newBytes.length; i++) binary += String.fromCharCode(newBytes[i])
    responseText.value = btoa(binary)
  } else {
    responseText.value = newBytes
  }
}

// ==================== 拖拽逻辑 ====================
let isDragging = false
let dragStartY = 0

const startDrag = (e: MouseEvent) => {
  isDragging = true
  dragStartY = e.clientY
  document.addEventListener('mousemove', onDrag)
  document.addEventListener('mouseup', stopDrag)
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'ns-resize'
}

const onDrag = (e: MouseEvent) => {
  if (!isDragging) return
  const delta = e.clientY - dragStartY
  const min = 100
  let nh = tableHeight.value + delta
  let ne = inputAreaHeight.value - delta
  if (nh < min) { ne -= (min - nh); nh = min }
  if (ne < min) { nh -= (min - ne); ne = min }
  tableHeight.value = nh
  inputAreaHeight.value = ne
  dragStartY = e.clientY
  nextTick(() => {
    editor1?.updateHeight()
    editor2?.updateHeight()
  })
}

const stopDrag = () => {
  isDragging = false
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  document.body.style.userSelect = ''
  document.body.style.cursor = ''
}

const startHorizontalDrag = (e: MouseEvent) => {
  const container = (e.target as HTMLElement).parentElement as HTMLElement
  if (!container) return
  const panes = container.querySelectorAll('.hook-editor-pane')
  const leftPane = panes[0] as HTMLElement
  const rightPane = panes[1] as HTMLElement
  if (!leftPane || !rightPane) return

  const totalW = container.getBoundingClientRect().width - 5
  let lastX = e.clientX

  const onMove = (e: MouseEvent) => {
    const delta = e.clientX - lastX
    lastX = e.clientX
    const newLeftW = Math.max(150, Math.min(totalW - 150, leftPane.getBoundingClientRect().width + delta))
    leftPane.style.flex = `0 0 ${newLeftW}px`
    rightPane.style.flex = `0 0 ${totalW - newLeftW}px`
    editor1?.updateHeight()
    editor2?.updateHeight()
  }

  const onUp = () => {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }

  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ==================== 数据解析与任务校验核心逻辑 ====================
function TcpHookListData(taskIdeFromServer: string, dataObj: any) {
  if (!props.TaskIde || taskIdeFromServer !== props.TaskIde) {
    console.warn(`[TCP接收] 任务不匹配，已拒绝解析。当前页面: ${props.TaskIde}, 收到数据: ${taskIdeFromServer}`);
    return;
  }

  if (!dataObj || !Array.isArray(dataObj.List)) {
    console.warn("[TCP接收] 无效的数据列表格式");
    return;
  }

  trafficData.value = dataObj.List.map((item: any) => {
    return {
      PackIde: item.PackIde || "",
      websiteTitle: item.WebsiteTitle || "",
      Domain: item.Domain || "",
      requestUrl: item.RequestURL || "",
      requestMethod: item.RequestMethod || "GET",
      hookKeyword: item.HookKeyword || "",
      reqMIME: item.ReqMIME || "",
      requestLength: item.RequestLength || "0 B",
      requestTime: item.RequestTime || "",
      requestDuration: item.RequestDuration ? `${item.RequestDuration}ms` : "0ms",
      statusCode: item.StatusCode || 200,
      selected: item.Selected || false,
      // HookSource 来源链路（2026-09-20）：""/"scan"=扫描节点（报文需按 PackIde 向节点拉取）；
      // "ai"=AiAgent 工具链路（报文已内联在下面两个字段里，直接用，不再请求节点）
      hookSource: item.HookSource || "",
      rawRequest: item.RawRequest || "",
      rawResponse: item.RawResponse || ""
    };
  });

  totalRows.value = dataObj.Total || 0;
}

// ===== TCP 接收端监听器 =====
function hook_Traffic_list_TcpOnReceiveGoData(): void {
  unsubscribeTcp = tcpBus.on('hook_Traffic_list', (commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, data: any) => {
    try {
      if (!data) return
      const decoder: TextDecoder = new TextDecoder('utf-8')
      let strData: string
      if (typeof data === 'string') {
        strData = data
      } else if (data instanceof Uint8Array || Array.isArray(data)) {
        strData = decoder.decode(new Uint8Array(data))
      } else {
        return
      }

      const msg = safeParseMessage(strData)
      if (!msg) return

      switch (msg.CommandA) {
        case 'HookTableRulesList': {
          if (!msg.Data) {
            // 不携带原始帧内容（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
            console.warn('[HookTableRulesList] 全局Hook列表 Data 字段缺失')
            break
          }
          const taskIdeFromServer = msg.Data.TaskIde
          TcpHookListData(taskIdeFromServer, msg.Data)
          break
        }
        case 'HookPacketDetail': {//后端发来单个请求和响应数据包
          if (!msg.Data) break

          // 从 Data 内部或消息根级获取 TaskIde（后端可能放在 Data.TaskIde）
          const dataTaskIde = msg.Data.TaskIde || msg.TaskIde
          if (!dataTaskIde || dataTaskIde !== props.TaskIde) {
            console.warn(`[HookPacketDetail] 任务ID不匹配，忽略。当前页面: ${props.TaskIde}, 收到: ${dataTaskIde}`)
            break
          }

          const { PackIde, HttpRequest, HttpResponse } = msg.Data
          if (!PackIde) break

          const target = trafficData.value.find(item => item.PackIde === PackIde)
          if (target) {
            target.rawRequest = HttpRequest || ''
            target.rawResponse = HttpResponse || ''

            // 如果当前选中的就是这一行，刷新编辑器
            if (currentRow.value?.PackIde === PackIde) {
              updateRequestEditor()
              updateResponseEditor()
            }
          }
          break
        }
        case 'PacketDetailResponse': {
          if (!msg.Data) break
          const { PackIde, RawRequest, RawResponse } = msg.Data
          const target = trafficData.value.find(item => item.PackIde === PackIde)
          if (target) {
            target.rawRequest = RawRequest || ''
            target.rawResponse = RawResponse || ''
            // 如果当前选中的正是这一行，刷新编辑器
            if (currentRow.value?.PackIde === PackIde) {
              updateRequestEditor()
              updateResponseEditor()
            }
          }
          break
        }
        default:
          break
      }
    } catch (err: any) {
      console.error('[vuln_list]❌ handleReceivedData 异常:', err.stack)
    }
  })
}

// ==================== 生命周期 ====================
onMounted(async () => {
  const availableHeight = window.innerHeight - 40 - 40 - 40 - 40 - 10 - 64 - 40 - 24  // 末尾 -24 = 底部数据包状态栏（2026-11-28）
  tableHeight.value = Math.floor(availableHeight * 0.55)
  inputAreaHeight.value = Math.floor(availableHeight * 0.45)

  await nextTick()
  await initEditors()
  document.addEventListener('click', handleGlobalClick)
  document.addEventListener('keydown', onEditorCtxEsc, true)

  hook_Traffic_list_TcpOnReceiveGoData()

  if (props.TaskIde) {
    loadTrafficData()
  }

  if (window.api) {
    window.api?.onWindowResize(({ height }: any) => {
      if (!isDragging) {
        const newH = height - 40 - 40 - 40 - 40 - 10 - 64 - 40 - 24  // 末尾 -24 = 底部数据包状态栏（2026-11-28）
        const ratio = tableHeight.value / (tableHeight.value + inputAreaHeight.value)
        tableHeight.value = Math.floor(newH * ratio)
        inputAreaHeight.value = Math.floor(newH * (1 - ratio))
        nextTick(() => {
          editor1?.updateHeight()
          editor2?.updateHeight()
        })
      }
    })
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('mousemove', onDrag)
  document.removeEventListener('mouseup', stopDrag)
  document.removeEventListener('click', handleGlobalClick)
  document.removeEventListener('keydown', onEditorCtxEsc, true)
  editor1?.destroyEditor()
  editor2?.destroyEditor()
})

// ==================== 监听器 ====================
watch([currentPage, pageSize], () => {
  loadTrafficData()
})

watch(isSplitView, (val: boolean) => {
  if (val) {
    nextTick(() => {
      if (requestViewMode.value === 'hex') hexEditor1Ref.value?.setValue(requestText.value)
      if (responseViewMode.value === 'hex') hexEditor2Ref.value?.setValue(responseText.value)
    })
  }
})
</script>

<style src="@/components/css/HlightHttpEditor.css" scoped></style>

<style scoped>
.hook-traffic-list {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 0;
}

/* 搜索 */
.hook-search-section { flex-shrink: 0; }
.hook-search-input-group {
  display: flex;
  border: 1px solid #ced4da;
  border-radius: 4px;
  overflow: hidden;
  background: white;
}
.hook-search-input {
  flex: 1;
  padding: 7px 12px;
  border: none;
  font-size: 13px;
  outline: none;
}
.hook-search-button {
  padding: 7px 16px;
  background: #007bff;
  color: white;
  border: none;
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  white-space: nowrap;
}
.hook-search-button:hover { background: #0056b3; }

/* 表格 */
.hook-table-section { flex-shrink: 0; }
.hook-table-container {
  border: 1px solid #dee2e6;
  border-radius: 4px;
  overflow: auto;
  background: white;
}
.hook-data-table {
  width: max-content;
  min-width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 12px;
}
.hook-table-header {
  position: sticky;
  top: 0;
  z-index: 10;
}
.hook-table-header th {
  padding: 7px 8px;
  text-align: left;
  background: #f1f3f5;
  border-bottom: 2px solid #dee2e6;
  font-weight: 600;
  color: #495057;
  white-space: nowrap;
  position: relative;
  box-sizing: border-box;
  border-right: 1px solid #dee2e6;
}
/* 最后一个表头不需要右边框 */
.hook-table-header th:last-child {
  border-right: none;
}
.hook-table-body td {
  padding: 6px 8px;
  border-bottom: 1px solid #f1f3f4;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* 复选框列与自增序号列 */
.hook-seq-column { text-align: center; }
.hook-seq-cell {
  text-align: center;
  color: #6c757d;
  font-size: 11px;
}
.hook-checkbox-cell { text-align: center; }
.hook-checkbox-cell input[type="checkbox"] {
  width: 14px;
  height: 14px;
  cursor: pointer;
  accent-color: #007bff;
}
.hook-id-cell {
  font-weight: 500;
  color: #495057;
}

/* 行交互 */
.hook-table-row {
  cursor: pointer;
  transition: background 0.15s;
}
.hook-table-row:hover,
.hook-row-hover { background: #f8f9fa; }
.hook-row-selected {
  background: #e3f2fd !important;
  border-left: 3px solid #2196f3;
}
.hook-keyword-cell {
  color: #d9534f;
  font-family: 'JetBrains Mono', monospace;
  font-size: 11px;
}

/* 请求方式颜色 */
.hook-method-get { color: #28a745; font-weight: 600; }
.hook-method-post { color: #007bff; font-weight: 600; }
.hook-method-put { color: #fd7e14; font-weight: 600; }
.hook-method-delete { color: #dc3545; font-weight: 600; }

/* 状态码颜色 */
.hook-status-2xx { color: #28a745; font-weight: bold; }
.hook-status-3xx { color: #ffc107; font-weight: bold; }
.hook-status-4xx { color: #dc3545; font-weight: bold; }
.hook-status-5xx { color: #6f42c1; font-weight: bold; }

/* 分页 */
.hook-pagination {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 6px;
  padding: 4px 0;
  font-size: 12px;
  flex-shrink: 0;
}
.hook-page-btn {
  padding: 3px 10px;
  border: 1px solid #ced4da;
  background: white;
  border-radius: 3px;
  cursor: pointer;
  font-size: 12px;
  color: #495057;
  transition: all 0.2s;
}
.hook-page-btn:hover:not(:disabled) {
  background: #e9ecef;
  border-color: #adb5bd;
}
.hook-page-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.hook-page-info { color: #6c757d; }

/* 分隔条 */
.hook-resize-divider {
  height: 8px;
  background: #e9ecef;
  cursor: ns-resize;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  flex-shrink: 0;
  transition: background 0.2s;
}
.hook-resize-divider:hover { background: #adb5bd; }
.hook-resize-divider::before {
  content: '⋯⋯⋯';
  color: #6c757d;
  font-size: 12px;
  letter-spacing: 2px;
}

/* 请求/响应子导航 */
.hook-sub-navigation {
  background: white;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  padding: 3px;
  flex-shrink: 0;
}
.hook-sub-tabs { display: flex; align-items: center; gap: 4px; }
.hook-sub-tab {
  padding: 5px 14px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  background: white;
  cursor: pointer;
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 5px;
  color: #495057;
  transition: all 0.2s;
  white-space: nowrap;
}
.hook-sub-tab:hover { background: #f1f3f5; }
.hook-sub-tab.hook-active {
  background: #007bff;
  color: white;
  border-color: #007bff;
}
.split-pane-label {
  font-size: 11px;
  color: #6c757d;
  font-weight: 600;
  white-space: nowrap;
}

/* 编辑器区域 */
.hook-content-editor {
  flex: 1;
  min-height: 150px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  overflow: hidden;
  display: flex;
}
.hook-content-editor-single { flex-direction: column; }
.hook-content-editor-split { flex-direction: row; }

.hook-editor-pane {
  position: relative;
  height: 100%;
  overflow: hidden;
}
.hook-content-editor-single .hook-editor-pane { height: 100%; }
.hook-content-editor-split .hook-editor-pane { flex: 1 1 50%; height: 100%; }
.pane-hidden { display: none !important; }
.hook-editor-wrapper {
  height: 100%;
  position: relative;
}
.hook-codemirror-container {
  height: 100%;
  position: absolute;
  inset: 0;
}
.hook-codemirror-container textarea {
  display: none;
}

.hook-hex-container {
  height: 100%;
  position: absolute;
  inset: 0;
}

.hook-editor-wrapper :deep(.CodeMirror-scroll)::-webkit-scrollbar {
  width: 5px;
  height: 0px;
}

.hook-editor-wrapper :deep(.CodeMirror-scroll)::-webkit-scrollbar-track {
  background: #2d2d2d;
}
.hook-editor-wrapper :deep(.CodeMirror-scroll)::-webkit-scrollbar-thumb {
  background: #555;
  border-radius: 3px;
}

/* 竖向分割条 */
.hook-split-divider-vertical {
  width: 5px;
  background: #dee2e6;
  cursor: col-resize;
  flex-shrink: 0;
  transition: background 0.2s;
}
.hook-split-divider-vertical:hover { background: #adb5bd; }

/* 表格滚动条 */
.hook-table-container::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}
.hook-table-container::-webkit-scrollbar-thumb {
  background: #c1c1c1;
  border-radius: 3px;
}

/* 右键菜单 */
.hook-context-menu {
  position: fixed;
  background: #ffffff;
  border: 1px solid #dee2e6;
  border-radius: 6px;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.15);
  min-width: 160px;
  z-index: 9999;
  padding: 4px 0;
}
.hook-menu-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.hook-menu-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  font-size: 12px;
  color: #333;
  cursor: pointer;
  transition: background 0.15s;
}
.hook-menu-item:hover {
  background: #f0f4ff;
  color: #007bff;
}
/* 禁用态（3.567）：只读编辑器里的撤销/剪切/粘贴 */
.hook-menu-item-disabled { opacity: .45; cursor: not-allowed; pointer-events: none; }
/* 行尾快捷键提示（3.567）：是**按键标识**不是自然语言 ⇒ 不进语言包，一律 Windows 口径 */
.hook-menu-key {
  margin-left: auto;
  font-family: Consolas, Monaco, monospace;
  font-size: 11px;
  color: #9aa4b2;
}
.hook-menu-item:hover .hook-menu-key { color: #007bff; opacity: .8; }
.hook-menu-divider {
  height: 1px;
  background: #e9ecef;
  margin: 4px 0;
}
.hook-page-size-selector {
  display: inline-flex;
  align-items: center;
  font-size: 12px;
  color: #495057;
  margin-right: 12px;
  gap: 6px;
}

.hook-page-size-selector select {
  padding: 4px 24px 4px 8px;
  font-size: 12px;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  background-color: white;
  color: #495057;
  cursor: pointer;
  outline: none;
  transition: all 0.2s;
  appearance: none;
  -webkit-appearance: none;
  -moz-appearance: none;
  background-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10' viewBox='0 0 24 24' fill='none' stroke='%23495057' stroke-width='2'><polyline points='6 9 12 15 18 9'/></svg>");
  background-repeat: no-repeat;
  background-position: right 8px center;
}

.hook-page-size-selector select:hover {
  background-color: #e9ecef;
  border-color: #ced4da;
}

.hook-page-size-selector select:focus {
  border-color: #007bff;
  box-shadow: 0 0 0 2px rgba(0, 123, 255, 0.25);
}

/* 列宽调整手柄 */
.resize-handle {
  position: absolute;
  right: 0;
  top: 0;
  bottom: 0;
  width: 5px;
  cursor: col-resize;
  background: transparent;
  z-index: 2;
}
.resize-handle:hover,
.resize-handle:active {
  background: #adb5bd;
}

/* 列设置按钮与下拉 */
.hook-action-column {
  text-align: center;
  position: relative;
}
.column-toggle-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 4px;
  cursor: pointer;
  color: #495057;
  background: transparent;
  transition: background 0.2s;
}
.column-toggle-btn:hover {
  background: #e9ecef;
}
.column-menu-dropdown {
  position: absolute;
  top: 100%;
  right: 0;
  background: white;
  border: 1px solid #dee2e6;
  border-radius: 4px;
  box-shadow: 0 4px 12px rgba(0,0,0,0.15);
  padding: 4px 0;
  min-width: 160px;
  z-index: 100;
}
.column-menu-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 12px;
  font-size: 12px;
  color: #333;
  cursor: pointer;
  white-space: nowrap;
}
.column-menu-item:hover {
  background: #f8f9fa;
}
.column-menu-item input {
  margin: 0;
  accent-color: #007bff;
}
</style>