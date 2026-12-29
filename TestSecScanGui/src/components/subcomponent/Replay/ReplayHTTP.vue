<!--
  文件名: ReplayHTTP.vue
  功能: HTTP 请求重放子组件
  说明: 从 ReplayModule.vue 中拆分出来的 HTTP 请求相关功能，
        包含 HTTP 工具栏、请求类型切换、HTTPS 切换、编辑器区域（请求/响应）、
        Hex 模式、分屏视图、Ctrl+F 搜索、右键菜单（JSON/XML 格式化）等。
  修复记录（继承自 ReplayModule）：
    1. Hex 按钮点击后请求体消失 → toggleHex 前先调用 syncEditorToPacket
    2. 分屏视图两侧 Hex 按钮同步 → toggleBothHex 同时切换 req+res
    3. 左侧选包后请求内容为空 → initEditorForPacket 强制 setValue
    4. 切换包时光标/选区丢失 → saveEditorState/restoreEditorState
    5. Hex 模式无法粘贴 → 右键菜单新增「粘贴插入（Hex）」
    6. HTTPS 切换按钮无效 → toggleHttps 统一管理状态
    7. XML 格式化功能 → 右键菜单新增「格式化 XML（仅 Body）」
    8. JSON 右键格式化可反向还原 → editorCtx.isFormatted 切换显示
-->
<template>
  <div class="replay-http-root" @click="onRootClick">
    <!-- 顶部工具栏：包名输入、请求类型切换、HTTPS切换、目标地址、发送按钮、保存按钮 -->
    <div class="replay-toolbar">
        <div class="select-wrapper">
          <select v-model="props.GConfig.selectedNode" class="custom-select">
            <option value="">{{ $t('ScanSetting.Page.SelectEngineNodePlaceholder') }}</option>
            <option
                v-for="engine in (props.GConfig.ScanNodeArr ?? [])"
                :key="engine?.NodeUUID"
                :value="engine?.NodeUUID"
            >
              {{ engine.NodeName }}—{{ engine.NodeIP }}
            </option>
          </select>
        </div>

      <!-- 数据包名称输入框 -->
<!--      <input v-model="activePacket.name" class="pkt-name-input" placeholder="请求包名称" @click.stop @blur="saveCurrentPacket" />-->

      <!-- 请求类型单选组（Raw/JSON/Form/x-Form/XML）；历史预览期间锁定（2026-10-26） -->
      <div class="toolbar-type-group" :class="{ 'toolbar-locked': isViewingHistory }" v-if="!activePacket || activePacket.packetType === 'http'">
        <label v-for="t in requestTypes" :key="t.value" class="type-radio"
               :class="{ 'type-radio-active': activePacket.requestType === t.value }" :title="t.desc">
          <input type="radio" :value="t.value" v-model="activePacket.requestType" @change="onTypeChange" />
          {{ t.label }}
        </label>
      </div>

      <!--
        BUG-6 修复：HTTPS/HTTP 切换按钮
        仅在 label 上绑定 click 事件，状态由 toggleHttps 函数统一管理。
      -->
      <label class="https-toggle" v-if="!activePacket || activePacket.packetType === 'http'" :class="{ 'https-on': isHttpsActive, 'toolbar-locked': isViewingHistory }" @click.stop.prevent="toggleHttps">
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <rect x="3" y="11" width="18" height="11" rx="2" ry="2"/>
          <path d="M7 11V7a5 5 0 0 1 10 0v4"/>
        </svg>
        {{ isHttpsActive ? 'HTTPS' : 'HTTP' }}
      </label>
      <!-- 2026-10-20：提示代理的配置入口（重放请求统一走「全局出口代理」，2026-11-01 前叫安全测试代理地址） -->
      <TipDot :tip="$t('common.downstreamProxyTip')" />

      <!-- 目标域名标签（2026-10-20）：从当前报文 Host 头解析（绝对 URL 优先）。
           双击就地修改「域名:端口」（同一输入框），回车/失焦确认、Esc 取消 —— 用于主机头篡改验证。 -->
      <div class="toolbar-target" v-if="!activePacket || activePacket.packetType === 'http'">
        <span class="replay-host-tag" :class="{ 'toolbar-locked': isViewingHistory }" :title="$t('Replay.HostTag.Tip')" @dblclick="beginHostEdit">
          <template v-if="!hostEdit">{{ hostTag }}</template>
          <input
              v-else ref="hostInputRef" class="replay-host-input" v-model="hostDraft"
              :title="$t('Replay.HostTag.Tip')"
              @keydown.enter.prevent="commitHostEdit"
              @keydown.esc.prevent="cancelHostEdit"
              @blur="commitHostEdit"
          />
        </span>
      </div>

      <!--
        数组下拉框 / 自动对比 / 录制 / 上一个·下一个（2026-10-28 重构）
        · 下拉框：在「录制包」与「对比包」两个**互相独立**的全局数组之间切换；
          × 清空当前数组（录制包清 recorded 快照，对比包清空序列）。
        · 自动对比：本次请求/响应与上一次发送的差异（金黄胶囊）。
        · 录制：开启后每次发送的实例进入「录制包」数组。
        · 上一个/下一个：沿下拉框选中的数组翻页（装载该实例的快照，只读预览）。
        顺序按用户要求：数组下拉框 → 自动对比 → 录制 → 上一个/下一个 → 发送
      -->
      <div class="replay-record-group" v-if="!activePacket || activePacket.packetType === 'http'">
        <div class="replay-array-picker">
          <button class="array-picker-btn" :class="{ active: arrayMenuVisible }"
                  @click.stop="showArrayMenu($event)" :title="$t('Replay.Array.Title')">
            <span class="array-picker-name">{{ navSourceLabel }}</span>
            <span class="array-picker-count">{{ navEntries.length }}</span>
            <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="6 9 12 15 18 9"/>
            </svg>
          </button>
          <button v-if="navEntries.length" class="array-picker-clear" @click.stop="clearNavArray"
                  :title="$t('Replay.Array.ClearTip')">✕</button>
        </div>

        <button class="toolbar-toggle toolbar-toggle-compare"
                :class="{ active: autoCompare }"
                @click.stop="toggleAutoCompare"
                :title="autoCompare ? $t('Replay.Compare.OnTip') : $t('Replay.Compare.OffTip')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="4" y1="7" x2="16" y2="7"/><polyline points="13 4 16 7 13 10"/>
            <line x1="20" y1="17" x2="8" y2="17"/><polyline points="11 14 8 17 11 20"/>
          </svg>
          <span>{{ $t('Replay.Action.AutoCompare') }}</span>
        </button>

        <button class="toolbar-toggle toolbar-toggle-rec"
                :class="{ active: recordEnabled }"
                @click.stop="toggleRecord"
                :title="recordEnabled ? $t('Replay.Record.StopTip') : $t('Replay.Record.StartTip')">
          <span class="rec-dot"></span>
          <span>{{ recordEnabled ? $t('Replay.Record.On') : $t('Replay.Action.Record') }}</span>
        </button>

        <!-- 数组导航：沿下拉框选中的数组切换（录制包 / 对比包），点击计数回实时 -->
        <div class="replay-hist-nav" v-if="navEntries.length > 0">
          <button class="hist-nav-btn" :disabled="navPrevDisabled"
                  @click.stop="navGoto(-1)" :title="$t('Replay.Array.PrevTip')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="15 18 9 12 15 6"/>
            </svg>
          </button>
          <span class="hist-nav-count" :class="{ viewing: isViewingHistory, clickable: navEntries.length > 0 }"
                @click.stop="onNavCounterClick" :title="navCounterTip">{{ navCounter }}</span>
          <button class="hist-nav-btn" :disabled="navNextDisabled"
                  @click.stop="navGoto(1)" :title="$t('Replay.Array.NextTip')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="9 18 15 12 9 6"/>
            </svg>
          </button>
        </div>

        <span v-if="diffNotice" class="diff-skip-badge" :title="diffNoticeTip">{{ $t('Replay.Diff.Skipped') }}</span>
      </div>

      <!-- 复用连接发送（2026-12-22；2026-12-23 只走节点发送）：左侧右键标记过的多个数据包
           按标记顺序走同一个 TCP 连接发送。没有在线节点 / 未选节点时禁用。
           按钮只在“当前数据包本身已被标记”时出现（2026-12-26 用户要求）：选中未标记的包时
           显示这个按钮会让人误以为当前包也在复用序列里；要发序列请先点任一已标记的包，或右键菜单。 -->
      <button class="toolbar-toggle toolbar-toggle-reuse"
              v-if="reusePackets.length > 0 && activeInReuse"
              :class="{ active: reusePackets.length > 0, 'btn-sending': reuseBusy, 'toolbar-locked': !reuseSendReady }"
              :disabled="reuseBusy || historyLoading || isViewingHistory || !reuseSendReady"
              @click.stop="sendReuseSequence"
              :title="reuseSendTitle">
        <svg v-if="!reuseBusy" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
        </svg>
        <span v-else class="sending-dot"></span>
        <span>{{ reuseBusy ? $t('Replay.Status.Sending') : $t('Replay.Reuse.SendButton', { n: reusePackets.length }) }}</span>
      </button>

      <!-- 发送按钮（带发送中动画） -->
      <button class="btn-send" :class="{ 'btn-sending': activePacket.sending }" v-if="!activePacket || activePacket.packetType === 'http'" @click="sendRequest" :disabled="activePacket.sending || historyLoading || isViewingHistory"
              :title="isViewingHistory ? $t('Replay.History.SendBlocked') : ''">
        <svg v-if="!activePacket.sending" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
        </svg>
        <span v-else class="sending-dot"></span>
        {{ activePacket.sending ? $t('Replay.Status.Sending') : $t('ai.chat.send') }}
      </button>

      <!-- 发送到爆破列表（2026-10-05）：把当前编辑器里的请求包交给「爆破列表」当模板 -->
      <button class="btn-icon-sm" v-if="!activePacket || activePacket.packetType === 'http'"
              @click="sendToBruteForce" :title="$t('Replay.Action.SendToBrute')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M13 2L3 14h7v8l10-12h-7z"/>
        </svg>
      </button>

      <!-- 保存按钮 -->
      <button class="btn-icon-sm" @click="saveCurrentPacket" :title="$t('Replay.Action.SavePacket')">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/>
          <polyline points="17 21 17 13 7 13 7 21"/>
        </svg>
      </button>
    </div>

    <!-- 子导航标签页：请求内容/响应内容/Hex切换/分屏切换 -->
    <nav class="replay-subnav" v-if="!activePacket || activePacket.packetType === 'http'">
      <div class="subnav-tabs">
        <!--
          单 Tab 模式（非分屏）
          BUG-1 修复：Hex 按钮调用 toggleHex，内部先 sync 再切换
        -->
        <template v-if="!isSplitView">
          <button class="subnav-tab" :class="{ active: activeTab==='request' }" @click="setTab('request')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
            </svg>
            {{ $t('common.requestContent') }}
          </button>
          <button class="subnav-tab" :class="{ active: activeTab==='response' }" @click="setTab('response')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="16 16 12 20 8 16"/><line x1="12" y1="4" x2="12" y2="20"/>
            </svg>
            {{ $t('common.responseContent') }}
            <span v-if="activePacket.lastStatus" class="status-badge" :class="statusClass(activePacket.lastStatus)">{{ activePacket.lastStatus }}</span>
          </button>
          <button class="subnav-tab subnav-hex-btn"
                  :class="{ active: activeTab==='request' ? reqHexMode : resHexMode }"
                  @click="toggleHex" :title="$t('common.toggleHex')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="2" y="3" width="20" height="14" rx="2"/>
              <line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>
            </svg>
            Hex
          </button>
          <!-- 放在单Tab模式的 Hex 按钮之后 -->
          <button class="subnav-tab subnav-render-btn"
                  :class="{ active: activeTab==='request' ? reqRenderMode : resRenderMode }"
                  @click="toggleRender" :title="$t('Replay.Title.RenderPreview')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="12" cy="12" r="10"/>
              <line x1="2" y1="12" x2="22" y2="12"/>
              <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>
            </svg>
            {{ $t('common.render') }}
          </button>
        </template>

        <!--
          分屏模式
          BUG-2 修复：两侧 Hex 按钮调用 toggleBothHex，同步切换
          对比包并排模式（3.832）：仅请求/仅响应时 Hex 与渲染按钮隐藏（它们只作用于
          主编辑器），两侧标签改为显示对比序列里的包序号。
        -->
        <template v-else>
          <span class="subnav-split-label">
            {{ cmpPairMode === 'single' ? $t('common.requestContent')
               : $t('Replay.CompareSet.SideLabel', { n: cmpPairPos + 1 }) }}
          </span>
          <button v-if="cmpPairMode === 'single'" class="subnav-tab subnav-hex-btn" :class="{ active: reqHexMode }"
                  @click="toggleBothHex('request')">Hex</button>
          <!-- 请求侧：放在请求 Hex 按钮之后 -->
          <button v-if="cmpPairMode === 'single'" class="subnav-tab subnav-render-btn" :class="{ active: reqRenderMode }"
                  @click="toggleBothRender('request')" :title="$t('common.renderRequestBody')">{{ $t('common.render') }}</button>
          <div style="flex:1"></div>
          <span class="subnav-split-label">
            <template v-if="cmpPairMode === 'single'">
              {{ $t('common.responseContent') }}
              <span v-if="activePacket.lastStatus" class="status-badge" :class="statusClass(activePacket.lastStatus)">{{ activePacket.lastStatus }}</span>
            </template>
            <template v-else>
              {{ $t('Replay.CompareSet.SideLabel', { n: cmpPairPos + 2 }) }}
            </template>
          </span>
          <button v-if="cmpPairMode === 'single'" class="subnav-tab subnav-hex-btn" :class="{ active: resHexMode }"
                  @click="toggleBothHex('response')">Hex</button>
          <!-- 响应侧：放在响应 Hex 按钮之后 -->
          <button v-if="cmpPairMode === 'single'" class="subnav-tab subnav-render-btn" :class="{ active: resRenderMode }"
                  @click="toggleBothRender('response')" :title="$t('common.renderResponseBody')">{{ $t('common.render') }}</button>
        </template>

        <!-- 对比显示模式选择（3.832）：仅请求 / 仅响应 / 单包显示（默认）。
             仅请求：并排显示对比序列里相邻两个包的请求内容（双向差异高亮 + 底部序号 + 上一个/下一个滑动窗口）；
             仅响应：同上显示响应内容；单包显示：分屏默认布局（左侧请求包、右侧响应包）。 -->
        <button class="subnav-tab cmp-mode-btn" :class="{ active: cmpPairMode !== 'single' }"
                @click.stop="showCmpModeMenu($event)" :title="$t('Replay.CompareSet.ModeTitle')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="4" width="18" height="16" rx="2"/>
            <line x1="12" y1="4" x2="12" y2="20"/>
            <!-- 实心圆点标记当前是「仅请求」（左栏）还是「仅响应」（右栏） -->
            <circle v-if="cmpPairMode === 'req'" cx="7.5" cy="12" r="2.2" fill="currentColor" stroke="none"/>
            <circle v-if="cmpPairMode === 'res'" cx="16.5" cy="12" r="2.2" fill="currentColor" stroke="none"/>
          </svg>
        </button>

        <!-- 分屏切换按钮 -->
        <button class="subnav-tab" :class="{ active: isSplitView }" @click="toggleSplitView" :title="$t('Replay.Action.SplitView')" style="margin-left:auto;">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="2" y="3" width="9" height="18" rx="1"/><rect x="13" y="3" width="9" height="18" rx="1"/>
          </svg>
        </button>
      </div>
    </nav>

    <!-- 历史快照浏览提示（2026-10-28：按发送实例预览，可能是录制包或对比包里的实例） -->
    <div v-if="isViewingHistory && previewInst" class="replay-history-banner">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 14"/>
      </svg>
      <span class="history-banner-title">{{ previewSourceLabel }} {{ $t('Replay.History.Viewing', previewCounter) }}</span>
      <span class="history-banner-meta">{{ previewInst.pktName }} · {{ previewInst.ts }}</span>
      <span class="history-banner-status" :class="'hist-' + (previewInst.status || 'success')">{{ previewStatusText }}</span>
      <button class="history-banner-live" @click.stop="gotoLive">{{ $t('Replay.History.BackToLive') }}</button>
    </div>

    <!-- 复用连接附加响应提示（2026-12-26）：同连接多出的响应 = 请求走私证据，点开单独查看 -->
    <div v-if="activeReuseExtras.length > 0 && activeTab === 'response'" class="replay-reuse-extra-banner" @click.stop>
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>
      </svg>
      <span class="reuse-extra-title">{{ $t('Replay.Reuse.ExtraBanner', { n: activeReuseExtras.length, m: activeReuseSeqLen }) }}</span>
      <span class="reuse-extra-list">
        <span v-for="e in activeReuseExtras" :key="e.index" class="reuse-extra-chip">#{{ e.index }} {{ e.statusText || e.statusLine }}</span>
      </span>
      <button class="reuse-extra-view" @click.stop="reuseExtraPanelOpen = true">{{ $t('Replay.Reuse.ExtraView') }}</button>
    </div>
    <!-- 复用连接结果摘要（2026-12-28）：按序列对照「请求行 → 响应状态」。
         只在确认请求走私（同一连接多出响应，后端多处理了请求）时才弹出；
         普通复用连接重放不再显示这张表，避免正常结果区被无关提示占满。 -->
    <div v-if="reuseSmugglingConfirmed && reuseSummaryRows.length > 0 && activeTab === 'response'" class="replay-reuse-summary-banner" @click.stop>
      <span class="reuse-summary-title">{{ $t('Replay.Reuse.SummaryTitle', { n: reuseSummaryRows.length }) }}</span>
      <table class="reuse-summary-table">
        <tr v-for="r in reuseSummaryRows" :key="r.index" :class="{ 'reuse-summary-cur': r.pkt.IdeTraffic === activePacket?.IdeTraffic }">
          <td>#{{ r.index }}</td>
          <td class="reuse-summary-req">{{ r.reqLine }}</td>
          <td>→</td>
          <td class="reuse-summary-status">{{ r.status || '-' }}</td>
          <td v-if="r.connClose" class="reuse-summary-close">{{ $t('Replay.Reuse.SummaryClose') }}</td>
        </tr>
      </table>
    </div>
    <!-- WebSocket 升级（2026-12-27）：握手包重放拿到 101，已自动建立 WebSocket 会话；点按钮回到该会话 -->
    <div v-if="activePacket && activePacket.wsUpgradedUrl && activeTab === 'response'" class="replay-reuse-extra-banner" @click.stop>
      <span class="reuse-extra-title">{{ $t('Replay.Reuse.WsUpgradedBanner', { url: activePacket.wsUpgradedUrl }) }}</span>
      <button class="reuse-extra-view" @click.stop="emit('open-ws-session', activePacket)">{{ $t('Replay.Reuse.WsOpenSession') }}</button>
    </div>
    <div v-if="reuseExtraPanelOpen" class="reuse-extra-mask" @click.stop="reuseExtraPanelOpen = false">
      <div class="reuse-extra-panel" @click.stop @mousedown.stop>
        <div class="reuse-extra-head">
          <span class="reuse-extra-head-title">{{ $t('Replay.Reuse.ExtraTitle') }}</span>
          <span class="reuse-extra-head-meta">{{ activePacket?.name }}</span>
          <button class="reuse-extra-close" @click="reuseExtraPanelOpen = false">✕</button>
        </div>
        <div class="reuse-extra-body">
          <div v-for="e in activeReuseExtras" :key="e.index" class="reuse-extra-item">
            <div class="reuse-extra-item-head">{{ $t('Replay.Reuse.ExtraItem', { i: e.index, k: activeReuseSeqLen + e.index }) }}<span v-if="e.statusLine"> · {{ e.statusLine }}</span></div>
            <pre class="reuse-extra-pre">{{ reuseExtraRawText(e) || $t('Replay.Reuse.ExtraEmpty') }}</pre>
          </div>
        </div>
        <div class="reuse-extra-hint">{{ $t('Replay.Reuse.ExtraHint') }}</div>
      </div>
    </div>

    <!-- Ctrl+F 搜索栏 -->
    <div v-if="searchBar.show" class="editor-search-bar" @click.stop @mousedown.stop>
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
      </svg>
      <input ref="searchInputRef"
             v-model="searchBar.query"
             class="search-bar-input"
             :placeholder="$t('common.Ph.search')"
             @input="doSearch"
             @keyup.enter="searchNext"
             @keyup.escape="closeSearch"
             @click.stop
             @mousedown.stop />
      <span class="search-bar-count" v-if="searchBar.query">
        {{ searchBar.results.length ? searchBar.current+1 : 0 }} / {{ searchBar.results.length }}
      </span>
      <button class="search-bar-btn" @click="searchPrev" :title="$t('common.prev')">
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="18 15 12 9 6 15"/></svg>
      </button>
      <button class="search-bar-btn" @click="searchNext" :title="$t('common.next')">
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="6 9 12 15 18 9"/></svg>
      </button>
      <button class="search-bar-btn search-bar-close" @click="closeSearch">
        <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"> </svg>
      ✕</button>
    </div>

    <!-- 编辑器区域：请求面板 + 分屏拖拽条 + 响应面板。
         每侧顶部各有一条细加载条（2026-10-21）：Worker 解码 / 分块插入期间显示「正在加载中…」，
         不再让用户把空白编辑框误判成程序故障。 -->
    <div class="replay-editors" :class="isSplitView ? 'editors-split' : 'editors-single'"  ref="editorsRef">
      <!-- 请求编辑器面板 -->
      <div class="editor-pane" v-show="isSplitView || activeTab==='request'"   @contextmenu.prevent.stop="showEditorCtxMenu($event, 'request')">
        <div class="editor-inner">
          <PacketLoadingBar :loading="reqLargeLoading" :progress="reqLoadingProgress" />
          <!-- 为每个数据包创建独立的 textarea，通过 v-show 控制显隐 -->
            <textarea ref="singleReqTextarea"></textarea>
          <HexEditor v-if="reqHexMode" :rawText="activePacket?.requestText || ''" @bytes-patch="onReqHexPatch" @bytes-change="onReqHexBytes" @change="onReqHexChange"  style="height:100%;position:absolute;inset:0;" />
          <!-- Hex 编辑器覆盖层 -->
           <!-- 请求编辑器面板内，HexEditor 后面加 -->
            <div v-if="reqRenderMode"
                class="render-overlay"
                @click.stop>
                <button class="render-popout-btn" @click.stop="openRenderInNewWindow('request')">{{ $t('Replay.Action.OpenPreviewWindow') }}</button>
                <div v-if="requestRenderOversized" class="render-oversize-hint">
                  {{ $t('Replay.Hint.RenderTooLarge', { size: (requestRenderHtml.length / 1048576).toFixed(1) }) }}
                </div>
                <iframe v-else ref="reqRenderFrame"
                        class="render-iframe"
                        :src="requestRenderUrl"
                        sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-top-navigation-by-user-activation"
                        :title="$t('Replay.Title.RequestRenderPreview')">
                </iframe>
            </div>
        </div>
      </div>

      <!-- 分屏拖拽分割条 -->
      <div v-show="isSplitView" class="split-bar-v" @mousedown.prevent="startSplitDrag"></div>

      <!-- 响应编辑器面板 -->
      <div class="editor-pane" v-show="isSplitView || activeTab==='response'"  @contextmenu.prevent.stop="showEditorCtxMenu($event, 'response')">
        <div class="editor-inner">
          <PacketLoadingBar :loading="resLargeLoading" :progress="resLoadingProgress" />
            <textarea ref="singleResTextarea"></textarea>
          <!-- Hex 编辑器覆盖层 -->
          <HexEditor v-if="resHexMode" :rawText="activePacket?.responseText || ''" @bytes-patch="onResHexPatch" @bytes-change="onResHexBytes" @change="onResHexChange" style="height:100%;position:absolute;inset:0;" />
                <div v-if="resRenderMode" class="render-overlay" @click.stop>
                          <button class="render-popout-btn" @click.stop="openRenderInNewWindow('response')">{{ $t('Replay.Action.OpenPreviewWindow') }}</button>
                          <div v-if="responseRenderOversized" class="render-oversize-hint">
                            {{ $t('Replay.Hint.RenderTooLarge', { size: (responseRenderHtml.length / 1048576).toFixed(1) }) }}
                          </div>
                          <iframe v-else ref="resRenderFrame"
                                class="render-iframe"
                                :src="responseRenderUrl"
                                sandbox="allow-scripts allow-same-origin allow-forms allow-popups"
                                :title="$t('Replay.Title.ResponseRenderPreview')">
                        </iframe>
                </div>
        </div>
      </div>
      <!--
        对比包并排视图（3.832）：仅请求 / 仅响应 模式下覆盖在两个编辑面板上。
        左右两栏显示对比序列里相邻两个包的同一侧内容（cmpPairPos 起始的滑动窗口），
        双向差异高亮（各自标出自己相对对方的差异，蓝色胶囊 replay-cmp-diff-hl），
        底部居中显示包序号 + 上一个/下一个（窗口左右滑动）。
      -->
      <div v-if="cmpPairMode !== 'single'" class="cmp-pair-overlay">
        <div class="cmp-pair-half">
          <textarea ref="cmpLeftTextarea"></textarea>
        </div>
        <div class="cmp-pair-sep"></div>
        <div class="cmp-pair-half">
          <textarea ref="cmpRightTextarea"></textarea>
        </div>
        <!-- 底部导航条：包的序号 + 上一个/下一个 -->
        <div class="cmp-pair-nav">
          <button class="cmp-nav-btn" :disabled="cmpPairPos <= 0"
                  @click.stop="cmpPairGoto(cmpPairPos - 1)" :title="$t('Replay.CompareSet.PairPrev')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="15 18 9 12 15 6"/></svg>
          </button>
          <span class="cmp-nav-label">{{ cmpPairLabel }}</span>
          <button class="cmp-nav-btn" :disabled="cmpPairPos >= cmpPairMaxPos"
                  @click.stop="cmpPairGoto(cmpPairPos + 1)" :title="$t('Replay.CompareSet.PairNext')">
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><polyline points="9 18 15 12 9 6"/></svg>
          </button>
        </div>
      </div>
      <!-- 放在响应 editor-pane 内 HexEditor 的后面 -->
    </div>

    <!-- 编辑器右键菜单（2026-12-27 按用户指定顺序重排）：
         撤销 │ 剪切·复制·粘贴 │ 全选 ─── 发送到重放模块 · 发送到爆破列表 ─── 格式化Json · 格式化XML（仅Body）
         ─── 在光标处插入文件字节 · 添加到对比包 · 显示对比包差异 · 设置对比包基线 ─── 编码 · 解码
         （编码/解码两行由 attachPacketCodecRows 挂在菜单末尾，自带分割条）
         Hex 视图下编辑器被隐藏：格式化 / 插入文件 / 发送爆破 / 编码解码不显示，保留 发送到重放模块 与 对比包三项。
         ★ 容器必须 `@mousedown.prevent`：否则点菜单会先让 CodeMirror 失焦、选区消失，
           「剪切 / 复制」就作用不到用户刚选的内容（不报错、只"点了没反应"）。 -->
    <div v-if="editorCtx.show" ref="editorCtxMenuEl" class="ctx-menu" :style="{ top:editorCtx.y+'px', left:editorCtx.x+'px' }" @mousedown.prevent @click.stop v-ctx-fit>
      <template v-if="!isCurrentPaneHexMode">
        <template v-for="it in editorCtxEditItems" :key="'ed-' + it.key">
          <div v-if="it.dividerBefore" class="ctx-sep"></div>
          <div class="ctx-item" :class="{ 'is-disabled': it.disabled }" @click="pickCtxEditItem(it)">
            {{ it.label }}
            <span v-if="it.keys" class="ctx-key">{{ it.keys }}</span>
          </div>
        </template>
      </template>

      <div v-if="!isCurrentPaneHexMode" class="ctx-sep"></div>
      <!-- 发送到重放模块（2026-10-26）：复制当前数据包（相当于把当前报文另存为一个新请求包）。
           Hex 视图下也能把当前包复制出来。 -->
      <div class="ctx-item" @click="sendToReplayModule(); editorCtx.show=false">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none"
             stroke="currentColor" stroke-width="2">
          <rect x="9" y="9" width="13" height="13" rx="2"/>
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
        </svg>
        {{ $t('Replay.Action.SendToReplayModule') }}
      </div>

      <template v-if="!isCurrentPaneHexMode">
        <!-- 发送到爆破列表（3.538 接入右键；函数 2026-10-05 已有）：请求/响应两侧都挂，
             发送的永远是**配对请求**（爆破以请求为对象，同拦截页签口径）。 -->
        <div class="ctx-item" @click="sendToBruteForce(); editorCtx.show=false">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none"
               stroke="currentColor" stroke-width="2">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
            <polyline points="17 8 12 3 7 8"/>
            <line x1="12" y1="3" x2="12" y2="15"/>
          </svg>
          {{ $t('common.sendToBrute') }}
        </div>

        <div class="ctx-sep"></div>
        <div class="ctx-item" @click="formatBodyJSON(); editorCtx.show=false">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><rect x="8" y="2" width="8" height="4" rx="1"/></svg>
          {{ editorCtx.isFormatted ? $t('Replay.BodyMode.RestoreJson') : $t('common.formatJson') }}
        </div>
        <div class="ctx-item" @click="formatBodyXML(); editorCtx.show=false">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>
          {{ $t('Replay.Action.FormatXml') }}
        </div>

        <div class="ctx-sep"></div>
        <!-- 在光标处插入文件字节：文件可以是二进制；插入后请求侧编码同步切到「二进制」（1 字节 = 1 字符） -->
        <div class="ctx-item" @click="insertFileAtCursor(); editorCtx.show=false">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none"
               stroke="currentColor" stroke-width="2">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>
            <polyline points="17 8 12 3 7 8"/>
            <line x1="12" y1="3" x2="12" y2="15"/>
          </svg>
          {{ $t('Replay.Action.InsertFileBytes') }}
        </div>

        <div class="ctx-sep"></div>
        <!-- 发送设置（2026-12-28）：与 ReplayModule 列表右键同一组全局开关，
             这里从请求/响应内容区右键也能改；切换经 emit 给 ReplayModule（设置是重放模块全局的）。 -->
        <div class="ctx-item ctx-has-sub">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/>
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>
          </svg>
          {{ $t('Replay.Reuse.Settings') }}
          <div class="ctx-submenu">
            <div class="ctx-item ctx-check-item" @click.stop="emit('toggle-reuse-setting', 'connClose')">
              <svg class="ctx-check-icon" :class="{ 'ctx-check-on': reuseFixConnClose }" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.5"/><path v-if="reuseFixConnClose" d="M6.3 10.2 8.9 12.8 13.7 7.6"/></svg>
              {{ $t('Replay.Reuse.AutoFixConnClose') }}
            </div>
            <div class="ctx-item ctx-check-item" @click.stop="emit('toggle-reuse-setting', 'contentLength')">
              <svg class="ctx-check-icon" :class="{ 'ctx-check-on': reuseAutoContentLen }" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="10" cy="10" r="7.5"/><path v-if="reuseAutoContentLen" d="M6.3 10.2 8.9 12.8 13.7 7.6"/></svg>
              {{ $t('Replay.Reuse.AutoContentLength') }}
            </div>
          </div>
        </div>
      </template>

      <!-- 对比包（2026-10-26；2026-10-29 移到 !isCurrentPaneHexMode 之外）：
           实时包、**录制包快照**、历史预览、Hex 视图都可用。
           是否显示「添加到对比包 / 从对比包中移除」只看当前发送实例 uid 是否在
           compareUids 里，与实例来自实时发送还是录制包无关。
           · 添加/移除：当前实例进出对比序列（加入第二个自动开启差异显示）
           · 显示/退出差异：差异高亮开关
           · 设为/取消基线：序列里所有实例与基线对比；未设基线时按相邻两两对比 -->
      <div class="ctx-sep"></div>
      <div class="ctx-item" :class="{ 'is-disabled': cmpMenuLocked }" @click="ctxToggleCompareMember()">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <rect x="9" y="9" width="13" height="13" rx="2"/>
          <line x1="5" y1="15" x2="13" y2="15"/><line x1="9" y1="11" x2="9" y2="19"/>
        </svg>
        {{ compareMemberMenuLabel }}
      </div>
      <div class="ctx-item" :class="{ 'is-disabled': cmpMenuLocked || !compareDiffToggleReady }" @click="ctxToggleCompareDiff()">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <line x1="4" y1="7" x2="16" y2="7"/><polyline points="13 4 16 7 13 10"/>
          <line x1="20" y1="17" x2="8" y2="17"/><polyline points="11 14 8 17 11 20"/>
        </svg>
        {{ compareDiffOn ? $t('Replay.CompareSet.ExitDiff') : $t('Replay.CompareSet.ShowDiff') }}
      </div>
      <div class="ctx-item" :class="{ 'is-disabled': cmpMenuLocked }" @click="ctxSetCompareBaseline()">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V3s-1 1-4 1-5-2-8-2-4 1-4 1z"/>
          <line x1="4" y1="22" x2="4" y2="15"/>
        </svg>
        {{ baselineMenuLabel }}
      </div>
    </div>

    <!-- 对比显示模式下拉菜单（3.832）：teleport 到 body 避免被 overflow 裁切 -->
    <teleport to="body">
      <div v-if="cmpModeMenuVisible" class="cmp-mode-dropdown" :style="{ top: cmpModeMenuPos.top + 'px', left: cmpModeMenuPos.left + 'px' }" @click.stop>
        <div class="cmp-mode-item" :class="{ 'cmp-mode-item-active': cmpPairMode === 'single' }" @click="setCmpPairMode('single'); cmpModeMenuVisible=false">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="4" width="18" height="16" rx="2"/><line x1="12" y1="4" x2="12" y2="20"/>
          </svg>
          {{ $t('Replay.CompareSet.ModeSingle') }}
        </div>
        <div class="cmp-mode-item" :class="{ 'cmp-mode-item-active': cmpPairMode === 'req', 'is-disabled': !compareDiffToggleReady }"
             @click="pickCmpPairMode('req')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="4" width="18" height="16" rx="2"/><line x1="12" y1="4" x2="12" y2="20"/>
            <circle cx="7.5" cy="12" r="2.2" fill="currentColor" stroke="none"/>
          </svg>
          {{ $t('Replay.CompareSet.ModeReq') }}
        </div>
        <div class="cmp-mode-item" :class="{ 'cmp-mode-item-active': cmpPairMode === 'res', 'is-disabled': !compareDiffToggleReady }"
             @click="pickCmpPairMode('res')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="4" width="18" height="16" rx="2"/><line x1="12" y1="4" x2="12" y2="20"/>
            <circle cx="16.5" cy="12" r="2.2" fill="currentColor" stroke="none"/>
          </svg>
          {{ $t('Replay.CompareSet.ModeRes') }}
        </div>
      </div>
    </teleport>

    <!-- 数组下拉菜单（2026-10-28）：选择「录制包 / 对比包」并列出该数组的全部发送实例。
         点击来源行切换数组；点击条目直接装载该实例的快照；× 在工具栏上清空当前数组。 -->
    <teleport to="body">
      <div v-if="arrayMenuVisible" class="array-dropdown"
           :style="{ top: arrayMenuPos.top + 'px', left: arrayMenuPos.left + 'px' }" @click.stop @mousedown.stop>
        <div class="array-source" :class="{ active: navSource === 'record' }" @click.stop="pickNavSource('record')">
          <span class="rec-dot"></span>
          <span class="array-source-name">{{ $t('Replay.Array.Record') }}</span>
          <span class="array-source-count">{{ recordEntries.length }}</span>
        </div>
        <div class="array-source" :class="{ active: navSource === 'compare' }" @click.stop="pickNavSource('compare')">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="9" y="9" width="13" height="13" rx="2"/>
            <line x1="5" y1="15" x2="13" y2="15"/><line x1="9" y1="11" x2="9" y2="19"/>
          </svg>
          <span class="array-source-name">{{ $t('Replay.Array.Compare') }}</span>
          <span class="array-source-count">{{ compareEntriesAll.length }}</span>
        </div>
        <div class="ctx-sep"></div>
        <div v-if="!navEntries.length" class="array-empty">{{ $t('Replay.Array.Empty') }}</div>
        <div v-for="(e, i) in navEntries" :key="e.uid" class="array-item"
             :class="{ active: e.uid === currentViewedUid }" @click.stop="pickNavEntry(e.uid)"
             :title="`${e.inst.pktName || e.pkt.name} · ${e.inst.ts}`">
          <span class="array-item-idx">{{ i + 1 }}</span>
          <span class="array-item-name">{{ e.inst.pktName || e.pkt.name }}</span>
          <span class="array-item-meta">{{ e.inst.status === 'sending' ? $t('Replay.Status.Sending') : e.inst.ts }}</span>
        </div>
      </div>
    </teleport>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
/**
 * ReplayHTTP.vue - HTTP 请求重放子组件
 *
 * 职责：
 *   - HTTP 请求的编辑、发送、响应展示
 *   - 请求类型转换（Raw/JSON/Form/Multipart/XML）
 *   - HTTPS/HTTP 协议切换
 *   - 编辑器 Hex 模式
 *   - 分屏视图
 *   - Ctrl+F 搜索
 *   - 右键菜单（JSON/XML 格式化）
 *
 * 父组件通过 props 传入共享数据，通过 emit 通知状态变更。
 */

import { ref, reactive, computed, watch, nextTick, onMounted, toRaw,onBeforeUnmount,onUnmounted } from 'vue'
import TipDot from '@/components/common/TipDot.vue'
import HexEditor from '@/components/js/HexEditor.vue'
import PacketLoadingBar from '@/components/common/PacketLoadingBar.vue'
import {bytesToLatin1, latin1ToBytes, useHttpEditor as _useHttpEditor} from '@/components/js/useHttpEditor'
// 3.567：报文框标准编辑动作（撤销/剪切/复制/粘贴/全选）的唯一实现
import { buildEditMenuItems, preparePacketContextMenu } from '@/components/js/utils/httpEditMenu.ts'
// 报文框右键「编码/解码」二级菜单（算法与「编码解码」模块同源；Ctrl+Z 可撤销）
import { attachPacketCodecRows, detachPacketCodecRows } from '@/components/js/utils/packetCodecMenu.ts'
import { eventBus }  from '@/components/js/utils/eventBus';
import { $alert } from '@/components/js/utils/alert';
import {
  AutoToDecode,
  AutoToEncode,
  base64ToUtf8, concatBytes,
  decodeResponseBase64, DetectEncoding,
  Log, parseStatusFromBytes, strToUint8
} from "@/components/js/tools";
import { pageEncoding } from '@/components/js/utils/pageEncoding'
// 共享报文编码/二进制链（与「拦截数据包」「扫描URL」同一份，2026-10-09）：
//   二进制包（图片/压缩流等）→ latin1 字节透明（1 字节=1 字符，编辑后逐字节还原）；
//   文本包 → 按全局 设置>页面编码（Auto=自动识别）解码，发送时按同一编码编码回字节（字节闭环）。
// 注：本文件已有同名的本地 latin1 助手 textToBytes/bytesToText（charCode&0xff），二进制分支直接复用它们。
// 2026-11-25：本包本侧显式编码（编码胶囊）覆盖二进制判定与全局页面编码，
// 显示与发送两侧共用 isBinaryCharset / charsetForTextDecode 两个判定。
import { decodePacketToText, isBinaryCharset, charsetForTextDecode, isRawLatin1Charset, CHARSET_BINARY } from '@/components/js/utils/packetCharset'
// 2026-12-27「字节为真」：请求侧编辑器只是 rawBytes 按当前编码解出来的视图；编辑 = 只重编码改动行
import { planViewPatch, latin1Bytes as viewLatin1Bytes, latin1Text as viewLatin1Text, byteOffsetToLatin1Index, cursorToByteOffset, fixReusePacketBytes, normalizeReuseWireCRLF } from '@/components/js/utils/packetByteView.ts'
import { isBase64Text } from '@/components/js/utils/base64Text'
// 自动对比（2026-10-26）：报文差异区间计算（纯函数，按行对齐 + 行内字符收敛）
import { computeDiffRanges, normalizePacketText, DIFF_MAX_CHARS } from '@/components/js/utils/packetDiff'
// 对比包（2026-10-28）：跨发送实例差异对比的配对规则（纯函数；基线 / 相邻两两）。
// 数组元素是「发送实例 uid」，不是 IdeTraffic——重发后的包是全新实例。
import { collectRecordedEntries, findInstanceByUid, resolveInstanceEntries } from '@/components/js/utils/compareSet'
// 后台 Worker 解码：完整报文，不截断；大文本分块插入编辑器
import { decodePacketInWorker, decodeBytesInWorker, renderReplayHtmlFromTextInWorker, renderReplayAutoInWorker } from '@/components/js/utils/packetCodecClient.ts'
// 二进制包的「字节保真重建」（与「爆破列表」共用同一份纯函数）：
//   CodeMirror 编辑器会把整包 CRLF 归一成 LF（文本包无所谓、二进制体里的 0x0D/0x0A 是数据），
//   做法是拿原始字节 + 编辑器文本做**行级**前缀/后缀对齐，只重编码改动的那一段。
import { reconstructPacketBytes, parseRequestTarget, parseHostPort, normalizeConnectHost } from '@/components/js/utils/bruteForce/bruteTemplate.ts'
import {parseRawHttpPacket, uint8ArrayToBase64, sendRequestCC, base64ToUint8Array} from '@/components/js/httpUtils'
import { escapeHtml, joinUrl, buildReplayRenderHtml, getHeaderValue, imageMimeTypeOf, packetHeaderText } from '@/components/js/htmlProcessor'

// ── 组件属性（从父组件 ReplayModule 传入） ──
const props = defineProps({
  /** 当前活动的数据包对象 */
  activePacket:   { type: Object as any, default: null },
  /** 当前活动的数据包 ID (IdeTraffic) */
  activePacketId: { type: String as any,  default: null },
  /** 当前活动分组对象 */
  activeGroup:    { type: Object as any,  default: null },
  /** 所有分组数据（用于 flatMap 查找包） */
  groups:         { type: Array as any,   default: () => [] },
  /** 复用连接标记顺序（IdeTraffic 数组，2026-12-22）：顺序 = 右键标记先后顺序 */
  reuseOrder:     { type: Array as any,   default: () => [] },
  /** 复用连接发送时自动修正 Connection: close → keep-alive（2026-12-28，重放模块全局开关，默认开） */
  reuseFixConnClose:   { type: Boolean as any, default: true },
  /** 复用连接发送时按实际 body 长度重算 Content-Length（2026-12-28，重放模块全局开关，默认开） */
  reuseAutoContentLen: { type: Boolean as any, default: true },
  /** 全局必要配置信息 */
  GConfig:        { type: Object as any, default: () => ({}) },
}) as any


// ── 组件事件 ──
const emit = defineEmits([
  'save-current-packet',  // 通知父组件保存当前数据包
  'save-all',             // 通知父组件保存所有数据
  'close-all-menus',      // 通知父组件关闭所有弹出菜单
  'duplicate-packet',     // 复制当前数据包（右键「发送到重放模块」，2026-10-26）
  'select-packet',        // 切换当前数据包（对比包导航「上一个/下一个包」，2026-10-28）
  'open-ws-session',      // 握手包重放拿到 101：建立/回到 WebSocket 会话（2026-12-27）
  'toggle-reuse-setting', // 编辑器右键「发送设置」切换全局开关（2026-12-28）：payload = 'connClose' | 'contentLength'
]) as any

// ── 请求类型选项列表（对应顶部 Type 单选组） ──
const requestTypes = computed<any[]>(() => ([
  { value: 'raw',       label: 'Raw',    desc: t('Replay.BodyMode.Raw') },
  { value: 'json',      label: 'JSON',   desc: t('Replay.BodyMode.ToJson') },
  { value: 'form',      label: 'Form',   desc: t('Replay.BodyMode.ToUrlEncoded') },
  { value: 'multipart', label: 'x-Form', desc: t('Replay.BodyMode.ToMultipart') },
  { value: 'xml',       label: 'XML',    desc: t('Replay.BodyMode.ToXml') },
]))

// ── UI 与交互状态 ──
const activeTab   = ref<string>('request')   // 编辑器当前显示的标签页 (request/response)
const isSplitView = ref<boolean>(false)       // 是否开启左右分屏视图
const reqHexMode  = ref<boolean>(false)       // 请求编辑器是否处于 Hex 模式
const resHexMode  = ref<boolean>(false)       // 响应编辑器是否处于 Hex 模式
const leftFlex    = ref<string>('1 1 50%')   // 分屏时左侧宽度比例
const rightFlex   = ref<string>('1 1 50%')   // 分屏时右侧宽度比例

// ═══════════════════════════════════════════════════════════════════════
// 录制 / 自动对比 / 发送实例历史（2026-10-26 引入，2026-10-28 改为按 sendUid）
// ───────────────────────────────────────────────────────────────────────
// · 录制：开启后，每次发送的实例（请求 + 响应快照）进入「录制包」全局数组；
//   快照存放在各数据包的 recordings 里，随重放模块数据一起持久化；
// · 对比包：右键「添加到对比包」把**当前发送实例**加入另一个全局数组；
// · 历史浏览：两个数组都按实例 uid 预览，预览期间请求框只读、发送禁用；
// · 自动对比：每次发送后把本次与上一次的请求/响应做差异对比，差异片段用金黄胶囊标出。
//   对比基准保存在 pkt._lastSentRequest / pkt._lastSentResponse（仅运行时，不持久化）。
const RECORD_ENABLED_KEY  = 'replay.record.enabled'
const AUTO_COMPARE_KEY    = 'replay.record.autoCompare'
const RECORD_MAX_PER_PKT  = 50                    // 单包最多保留 50 条快照
const RECORD_MAX_TOTAL    = 8 * 1024 * 1024       // 单包快照内容总量上限（字符），超出丢最旧

const recordEnabled = ref<boolean>(false)   // 录制开关：开启后每次发送的实例进入「录制包」数组
const autoCompare  = ref<boolean>(false)    // 自动对比开关
const previewUid   = ref<string | null>(null) // 正在预览的发送实例 uid；null = 实时
const historyLoading = ref<boolean>(false)    // 历史快照装载中（禁用发送，防半截内容被发出）
const diffNoticeKey = ref<'' | 'large' | 'binary'>('') // 跳过对比的原因（工具栏小徽章）

// ── 轮播数组（2026-10-28）────────────────────────────────────────────
// 「录制包」与「对比包」是两个**互相独立**的全局数组，跨越左侧树的全部分组：
//   · 录制包：recordEnabled 开启时每次发送的实例（recorded=true）；
//   · 对比包：用户右键「添加到对比包」的发送实例（按加入顺序）。
// 下拉框决定后面「上一个/下一个」翻的是哪一个数组；× 只清空当前数组。
type NavSource = 'record' | 'compare'
const navSource = ref<NavSource>('compare')
const arrayMenuVisible = ref<boolean>(false)
const arrayMenuPos = reactive<{ top: number; left: number }>({ top: 0, left: 0 })

/** 对比包数组：发送实例 uid，按加入顺序（会话态；同一数据包重发是新实例） */
const compareUids = ref<string[]>([])

/** 全局「录制包」数组（所有分组共享，按发送时间升序） */
const recordEntries = computed<any[]>(() => collectRecordedEntries(props.groups as any[]))
/** 全局「对比包」数组（按加入顺序，已删除的实例自动剔除） */
const compareEntriesAll = computed<any[]>(() => resolveInstanceEntries(compareUids.value, props.groups as any[]))
/** 当前下拉框选中的数组 */
const navEntries = computed<any[]>(() => (
  navSource.value === 'record' ? recordEntries.value : compareEntriesAll.value
))

/** 当前查看的实例 uid：历史预览时是预览实例，否则是当前包最近一次发送的实例 */
const currentViewedUid = computed<string>(() => previewUid.value || String(props.activePacket?.sendUid || ''))

/** 正在预览的实例对象 */
const previewInst = computed<any | null>(() => {
  if (!previewUid.value) return null
  return findInstanceByUid(props.groups as any[], previewUid.value)?.inst || null
})

/** 是否正在浏览历史（某个发送实例的快照） */
const isViewingHistory = computed<boolean>(() => previewUid.value !== null)

/** 当前预览的快照（横幅 / 复制等沿用这个名称） */
const currentRecord = computed<any>(() => previewInst.value)

const navSourceLabel = computed<string>(() => (
  navSource.value === 'record' ? t('Replay.Array.Record') : t('Replay.Array.Compare')
))

/** 当前查看实例在当前数组里的位置（-1 = 不在该数组） */
const navPos = computed<number>(() => navEntries.value.findIndex((e: any) => e.uid === currentViewedUid.value))
const navCounter = computed<string>(() => {
  const n: number = navEntries.value.length
  if (!n) return '0'
  return navPos.value >= 0 ? `${navPos.value + 1}/${n}` : `–/${n}`
})
const navCounterTip = computed<string>(() => {
  const n: number = navEntries.value.length
  if (!n) return t('Replay.Array.EmptyTip')
  if (navPos.value < 0) return t('Replay.Array.NotInList', { n })
  return t('Replay.Array.ViewingTip', { i: navPos.value + 1, n })
})
const navPrevDisabled = computed<boolean>(() => historyLoading.value || navPos.value <= 0)
const navNextDisabled = computed<boolean>(() => {
  if (historyLoading.value) return true
  const n: number = navEntries.value.length
  if (!n) return true
  if (navPos.value < 0) return false
  return navPos.value >= n - 1
})

const previewStatusText = computed<string>(() => {
  const status: string = String(previewInst.value?.status || '')
  if (status === 'sending') return t('Replay.History.StatusSending')
  if (status === 'error')   return t('Replay.History.StatusError')
  return t('Replay.History.StatusSuccess')
})

/** 正在预览的实例实际属于哪个数组（横幅用；同时在两个数组时按当前下拉框来源） */
const previewArray = computed<any[]>(() => {
  if (!previewUid.value) return []
  return viewedSourceKind() === 'record' ? recordEntries.value : compareEntriesAll.value
})
const previewSourceLabel = computed<string>(() => {
  if (!previewUid.value) return ''
  return viewedSourceKind() === 'record' ? t('Replay.Array.Record') : t('Replay.Array.Compare')
})
/** 预览实例在它自己数组里的序号（横幅用；不在任何数组里时 i 显示 –） */
const previewCounter = computed<{ i: number | string; n: number }>(() => {
  const pos: number = previewArray.value.findIndex((e: any) => e.uid === previewUid.value)
  return { i: pos >= 0 ? pos + 1 : '–', n: previewArray.value.length }
})

const diffNotice = computed<string>(() => (diffNoticeKey.value ? t('Replay.Diff.Skipped') : ''))
const diffNoticeTip = computed<string>(() => (
  diffNoticeKey.value === 'binary' ? t('Replay.Diff.SkippedBinary') : t('Replay.Diff.SkippedLarge')
))

// ── 引用与实例管理 ──
/*const reqEditors: any = {}// 请求 CodeMirror 实例映射（Key: IdeTraffic）
const resEditors: any = {}     // 响应 CodeMirror 实例映射*/
type CM = {
  toTextArea?: () => void
  destroyEditor?: () => void
  [key: string]: any
}

const reqEditors: Record<string, CM> = {}
const resEditors: Record<string, CM> = {}

const reqTextareaEls = ref<any>({})      // 请求 Textarea DOM 引用映射
const resTextareaEls = ref<any>({})      // 响应 Textarea DOM 引用映射
const reqHexEls = ref<any>({})      // 请求 HexEditor 组件引用映射
const resHexEls = ref<any>({})      // 响应 HexEditor 组件引用映射
const editorsRef = ref<any>(null)    // 编辑器主区域容器引用（用于分屏拖拽）
const searchInputRef = ref<any>(null)    // 搜索栏输入框引用

// ── 编辑器光标/滚动状态缓存（Key: IdeTraffic） ──
const editorStateMap: any = {}

// ── 弹出菜单与搜索状态 ──
const editorCtx = reactive<any>({ show:false, x:0, y:0, type:'request', isFormatted:false })

/**
 * 标准编辑动作（撤销 剪切·复制·粘贴 全选，3.567）—— 命令实现全应用唯一一份
 * （`js/utils/httpEditMenu.ts`），本组件只负责按自己的菜单样式渲染。
 * 响应侧是只读编辑器 ⇒ 撤销/剪切/粘贴自动置灰（复制/全选照常可用）。
 */
const editorCtxEditItems = computed<any[]>(() => {
  void editorCtx.show // 每次打开都重算实时选区/撤销栈（否则同一侧再次打开会读到上次缓存）
  const inst: any = editorCtx.type === 'request' ? reqEditorApi : resEditorApi
  const cm: any = inst?.getEditor?.() || null
  let canUndo = false
  try { canUndo = !!cm && cm.historySize().undo > 0 } catch { /* 读不到就当没有 */ }
  // 只读与否**取自编辑器自身**（响应侧 useHttpEditor 传了 readonly ⇒ isReadonly 为真）；
  // 历史预览时请求侧也被锁成只读（2026-10-26）
  const historyReadonly: boolean = editorCtx.type === 'request' && isViewingHistory.value
  return buildEditMenuItems(cm, t, { readonly: !!inst?.isReadonly?.value || historyReadonly, canUndo })
})

/** 点选标准编辑项：先关菜单再执行 */
function pickCtxEditItem(it: any): void {
  if (it.disabled) return
  editorCtx.show = false
  it.run()
}

// ── 编码/解码 二级菜单（2026-10-31）：菜单每次打开重建 DOM ⇒ 开时挂、关时拆。
//    Hex 视图下编辑器被隐藏，转换无从下手 ⇒ 不挂（与标准编辑项同一模板条件）。
const editorCtxMenuEl = ref<any>(null)
watch(() => editorCtx.show, (show: boolean) => {
  if (!show) { detachPacketCodecRows(); return }
  nextTick(() => {
    if (!editorCtxMenuEl.value || isCurrentPaneHexMode.value) return
    attachPacketCodecRows(editorCtxMenuEl.value, {
      getCm: () => (editorCtx.type === 'request' ? reqEditorApi : resEditorApi)?.getEditor?.() || null,
      isEnabled: () => {
        const inst: any = editorCtx.type === 'request' ? reqEditorApi : resEditorApi
        const cm: any = inst?.getEditor?.() || null
        const readonly: boolean = !!inst?.isReadonly?.value ||
          (editorCtx.type === 'request' && isViewingHistory.value)
        return !!cm && !readonly && !!(cm.somethingSelected && cm.somethingSelected())
      },
      onPick: () => { editorCtx.show = false },
    })
  })
})
const searchBar = reactive<any>({ show:false, query:'', results:[], current:0, markers:[] })

// 引用固定的两个 textarea
const singleReqTextarea = ref<any>(null);
const singleResTextarea = ref<any>(null);

// 固定的两个编辑器包装对象
let reqEditorApi: any = null;
let resEditorApi: any = null;

// 记录每个数据包的快照 (内容、光标、滚动条)
const historyStates: Map<any, any> = new Map();

// 记录正在发送中的请求：IdeTraffic → { startTime, pkt }
const pendingRequests: Map<any, any> = new Map()

// 新增：每个请求对应的超时定时器
const pendingTimers: Map<any, any> = new Map()

// ── 复用连接（2026-12-22）：按左侧右键标记顺序在同一 TCP 连接上依次发送 ──
/** 当前数据包是否在复用连接序列里（决定工具栏「复用连接发送」按钮是否出现） */
const activeInReuse = computed<boolean>(() => {
  const cur: any = props.activePacket
  if (!cur || (cur.packetType && cur.packetType !== 'http')) return false
  return reusePackets.value.some((p: any) => p.IdeTraffic === cur.IdeTraffic)
})

// reuseOrder 由父组件维护（点击顺序 = 发送顺序）；这里只按顺序解析出存活且为 HTTP 的数据包。
const reuseSending = ref<boolean>(false)
// 复用连接重放不做自动重试（2026-12-26）：实测目标入口后面有多台前端按时间片轮换，其中一类对任何同时带
// Content-Length/Transfer-Encoding 的请求直接 400（只发第一个包也 400），与换行数、行尾风格、发送间隔都无关。
// 这是服务端行为，通用工具不应因一次 400 就自行重复发包——把结果原样交给用户判断。

// ── 复用连接附加响应（2026-12-26）──
// 请求走私场景：2 个请求 → 同连接 3 个响应。前两个按序回填给两个包；第 3 个（后端多处理的那个请求
// 的响应）节点单独回传，挂在序列最后一个包上，这里在响应区上方提示并可展开查看。
const reuseExtraPanelOpen = ref<boolean>(false)
const activeReuseExtras = computed<any[]>(() => {
  const list: any[] = Array.isArray(props.activePacket?.reuseExtraResponses) ? props.activePacket.reuseExtraResponses : []
  return list
})
const activeReuseSeqLen = computed<number>(() => Number(props.activePacket?.reuseSeqLen) || 0)
// 确认请求走私：同一连接多出响应（N 个请求得到 N+extra 个响应）才视为确认，普通复用重放不显示摘要。
const reuseSmugglingConfirmed = computed<boolean>(() => activeReuseExtras.value.length > 0)

// ── 复用连接结果摘要（2026-12-28）──
// 走私验证时后端多处理的夹带响应会"顶替"下一个包自己的响应（2 个包的响应 = [POST响应, 夹带响应]），
// 而夹带请求常带 Connection: close ⇒ 表现为"这个包的响应是 200/close 而它的请求只是 POST /"。
// 响应区顶部按序列列出「第 k 个：请求行 → 响应状态（close?）」，用户一眼能对照出响应不对应自己的请求。
const reuseSummaryRows = computed<any[]>(() => {
  const cur: any = props.activePacket
  if (!cur || !cur.reuseSeqLen || !cur.reuseReqLine) return []
  const rows: any[] = []
  for (const p of reusePackets.value) {
    if (!p.reuseReqLine) continue
    rows.push({
      index: p.reuseSeqIndex || 0,
      pkt: p,
      reqLine: String(p.reuseReqLine),
      status: String(p.reuseStatusLine || p.lastStatus || ''),
      connClose: !!p.reuseRespConnClose,
    })
  }
  rows.sort((a: any, b: any) => (a.index || 99) - (b.index || 99))
  return rows
})
const reuseExtraRawText = (e: any): string => {
  try {
    const u: Uint8Array = base64ToUint8Array(String(e?.raw || ''))
    if (u.length === 0) return ''
    return bytesToLatin1(u)
  } catch { return '' }
}
const reusePackets = computed<any[]>(() => {
  const ids: string[] = Array.isArray(props.reuseOrder) ? props.reuseOrder : []
  if (!ids.length) return []
  const byId: Map<string, any> = new Map()
  for (const g of (props.groups || [])) {
    for (const p of (g.packets || [])) byId.set(p.IdeTraffic, p)
  }
  const out: any[] = []
  for (const id of ids) {
    const p: any = byId.get(id)
    if (p && (!p.packetType || p.packetType === 'http')) out.push(p)
  }
  return out
})
const reuseBusy = computed<boolean>(() => (
  reuseSending.value || reusePackets.value.some((p: any) => !!p.sending)
))

// 复用连接是否可发送：只走节点发送（2026-12-23）——必须有在线节点且已选中节点。
// 节点列表来自 GetSetConfig.GuiConfig.ScanNodeArr，与「设置 > 引擎节点管理」同源。
const reuseSendReady = computed<boolean>(() => {
  const arr: any[] = Array.isArray(props.GConfig?.ScanNodeArr) ? props.GConfig.ScanNodeArr : []
  const sel: string = String(props.GConfig?.selectedNode || '')
  return arr.length > 0 && !!sel && arr.some((n: any) => n?.NodeUUID === sel)
})
const reuseSendTitle = computed<string>(() => {
  if (!reuseSendReady.value) {
    const arr: any[] = Array.isArray(props.GConfig?.ScanNodeArr) ? props.GConfig.ScanNodeArr : []
    return arr.length === 0 ? t('Replay.Reuse.NoNode') : t('Replay.Reuse.SelectNode')
  }
  return t('Replay.Reuse.SendTip', { n: reusePackets.value.length })
})

// ============================================================
// refs
// ============================================================
const reqRenderFrame = ref<any>(null)   // 请求渲染 iframe
const resRenderFrame = ref<any>(null)   // 响应渲染 iframe

// ============================================================
// 渲染模式状态
// ============================================================
const reqRenderMode = ref<boolean>(false)
const resRenderMode = ref<boolean>(false)

const requestText = ref<string>('')
const requestRenderHtml = ref<string>('')
const responseRenderHtml = ref<string>('')
// 用 Blob URL 交给 iframe 异步导航，避免 20MB 字符串直接赋给 srcdoc 时同步解析卡主线程
const requestRenderUrl = ref<string>('')
const responseRenderUrl = ref<string>('')
const requestRenderOversized = ref(false)
const responseRenderOversized = ref(false)
// 超过该大小的 HTML 不再内联布局（浏览器解析布局无法移出渲染进程），只提示用独立窗口
const MAX_INLINE_RENDER_CHARS = 8 * 1024 * 1024
function syncRenderBlob(html: string, target: { value: string }): void {
  if (target.value) {
    try { URL.revokeObjectURL(target.value) } catch { /* ignore */ }
    target.value = ''
  }
  if (!html || typeof URL === 'undefined' || typeof Blob === 'undefined') return
  try { target.value = URL.createObjectURL(new Blob([html], { type: 'text/html' })) } catch { /* ignore */ }
}
watch(requestRenderHtml, (html) => {
  requestRenderOversized.value = html.length > MAX_INLINE_RENDER_CHARS
  syncRenderBlob(requestRenderOversized.value ? '' : html, requestRenderUrl)
})
watch(responseRenderHtml, (html) => {
  responseRenderOversized.value = html.length > MAX_INLINE_RENDER_CHARS
  syncRenderBlob(responseRenderOversized.value ? '' : html, responseRenderUrl)
})


/** 判断当前是否为 HTTPS 模式 */
const isHttpsActive = computed<boolean>(() => {
  return props.activePacket?.isHttps === true
})

// ── 目标域名标签（2026-10-20；2026-12-03 语义改为「真实连接地址」）──────────────────────────
// 标签显示/双击编辑的是 **TCP 真实连接地址**（host[:port]），专门用于 Host 头篡改类漏洞
// 验证：请求头 Host 与实际连接地址允许不同 —— 报文 Host 头原样发出，连接走标签地址。
// 初始化时机（用户需求）：数据包**首次进入**高亮代码框时解析一次（切包装载、全选后粘贴整包），
// 之后编辑器内容再怎么改（改请求行 URL / 改 Host 头）标签都不联动。
// 连接地址本身仍可双击就地编辑，但只写 pkt.targetHost（发送时按它连），**不写回报文**。
const connHost = ref<string>('')
const hostEdit = ref<boolean>(false)
const hostDraft = ref<string>('')
const hostInputRef = ref<HTMLInputElement | null>(null)

const hostTag = computed<string>(() => {
  return connHost.value || '—'
})

/**
 * 数据包首次进入编辑器时初始化连接地址（只解析一次）：
 * 优先用载荷带来的真实地址（pkt.targetHost —— 扫描URL 等"真实地址 ≠ Host 头"的入口
 * 在发送到重放时都带 Domain，它才准）；没有再按报文解析（绝对 URL 优先，其次 Host 头）。
 */
function initConnHostForPacket(): void {
  const pkt: any = props.activePacket
  const carried: string = normalizeConnectHost(pkt?.targetHost || '')
  if (carried) { connHost.value = carried; return }
  const t = parseRequestTarget(reqEditorApi?.getValue?.() || '', isHttpsActive.value)
  connHost.value = t.host ? (t.explicitPort ? `${t.host}:${t.port}` : t.host) : ''
}

function beginHostEdit(): void {
  if (isViewingHistory.value) return // 历史预览时不允许改 Host（会把快照写回实时包）
  hostDraft.value = hostTag.value === '—' ? '' : hostTag.value
  hostEdit.value = true
  nextTick(() => { hostInputRef.value?.focus(); hostInputRef.value?.select() })
}

function cancelHostEdit(): void {
  hostEdit.value = false
}

/** 确认编辑：只改**真实连接地址**（pkt.targetHost），报文一个字节都不动 ——
 *  Host 头篡改验证的前提就是「请求头 Host」与「连接地址」可以不同且各自独立。 */
function commitHostEdit(): void {
  if (!hostEdit.value) return
  hostEdit.value = false
  const parsed = parseHostPort(hostDraft.value)
  if (!parsed) return
  // 默认端口（80/443）按浏览器惯例不显示也不下发（主进程按 isHttps 推默认端口）
  const defaultPort: number = isHttpsActive.value ? 443 : 80
  connHost.value = parsed.port && parsed.port !== defaultPort
    ? `${parsed.host}:${parsed.port}`
    : parsed.host
  const pkt: any = props.activePacket
  if (pkt) {
    pkt.targetHost = connHost.value
    saveCurrentPacket()
  }
}

/**
 * 判断当前右键菜单所在的编辑器面板是否处于 Hex 模式【BUG-5 辅助计算属性】
 * 用于控制右键菜单中格式化菜单项的显示与隐藏
 */
const isCurrentPaneHexMode = computed<boolean>(() => {
  if (editorCtx.type === 'request') return reqHexMode.value
  return resHexMode.value
})
////////////////////////////////////////////////渲染
// 2026-09-10：页面编码变更（设置>基础设置，立即生效）→ 重新解码当前数据包
// ── 本包本侧编码胶囊（2026-11-25 新增；2026-11-28 起胶囊迁移到 ReplayModule 底部状态栏） ──
// 显示：本包本侧显式选择优先，其次自动链结果（requestCharset/responseCharset 是显式选择字段，
// 自动链结果分别记录在 requestCharsetUsed/responseCharsetUsed，供胶囊在 Auto 时显示"实际用了什么"）。
// 这组状态/方法通过 defineExpose 暴露给 ReplayModule 的状态栏挂 CharsetBadge 使用。
const reqCharsetShown = computed<string>(() => {
  const pkt: any = props.activePacket
  if (!pkt) return ''
  const local = String(pkt.requestCharset || 'Auto')
  if (local && !/^auto$/i.test(local)) return ''
  // 2026-12-27：字节透明（二进制）优先于自动链记录的编码 —— 插入文件字节后包已经是二进制，
  // 不能再显示装载时记下的 Latin1/UTF-8（否则用户以为还能按文本编码安全回写）。
  if (pkt.requestBinary) return 'BINARY'
  return pkt.requestCharsetUsed || ''
})
const resCharsetShown = computed<string>(() => {
  const pkt: any = props.activePacket
  if (!pkt) return ''
  const local = String(pkt.responseCharset || 'Auto')
  if (local && !/^auto$/i.test(local)) return ''
  if (pkt.responseBinary) return 'BINARY'
  return pkt.responseCharsetUsed || ''
})

// 编码选项（与「设置>页面编码」同一份主进程配置；不拿就退化为只显示当前编码）
const encodingGroups = ref<any[]>([])
let encodingGroupsLoading = false
async function loadEncodingGroups(): Promise<void> {
  if (encodingGroupsLoading || encodingGroups.value.length) return
  encodingGroupsLoading = true
  try {
    const fn = (window as any)?.api?.getEncodingType
    if (typeof fn === 'function') {
      const g = await fn(['Uint8Array'])
      if (Array.isArray(g) && g.length) encodingGroups.value = g
    }
  } catch { /* 忽略 */ } finally {
    encodingGroupsLoading = false
  }
}
onMounted(() => { void loadEncodingGroups() })

/**
 * 胶囊选择（2026-12-27 改为「字节为真」）：只改包上的视图编码，编辑器内容**从原始字节按新编码重新解码**。
 * 旧实现把 pkt.requestText 原样再 setValue 一遍 —— 编辑过 / Hex 编辑过的包里它是明文，切编码后内容纹丝不动；
 * 发送后是 base64 时又能重解，两条路径行为不一致。
 * 现在内存里始终是字节（请求 pkt.rawBytes / 响应 pkt.rawResponseBytes），编码只是"怎么看这份字节"：
 * 选错了看到乱码，再选回正确编码就还原；**切换编码不产生任何写操作**，字节本身不会被改动。
 */
async function onPickCharset(side: 'request' | 'response', charset: string): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt) return
  const val: string = charset || 'Auto'
  if (side === 'request') {
    pkt.requestCharset = val
    reqDecodeCache = null
    // 历史快照预览：按新编码重新装载快照（只读，不碰实时包的字节）
    if (isViewingHistory.value) { await reloadSideForState('request'); return }
    if (reqHexMode.value) {
      // Hex 视图直接看字节：只更新标记；退出 Hex 时再按新编码渲染
      pkt.requestBinary = isBinaryCharset(val)
      return
    }
    await flushRequestEdits()
    await renderRequestView()
  } else {
    pkt.responseCharset = val
    resDecodeCache = null
    if (isViewingHistory.value) { await reloadSideForState('response'); return }
    if (resHexMode.value) {
      pkt.responseBinary = isBinaryCharset(val)
      return
    }
    await renderResponseView()
  }
}

watch(pageEncoding, async () => {
  if (props.activePacketId) {
    await initEditorForPacket(props.activePacketId)
    // 历史预览中也按新编码重解快照，而不是把实时内容灌回来（2026-10-26）
    await reloadEditorsForState()
  }
  await updateRenderHtml()
})

// 旧数据兼容（2026-10-28）：从磁盘恢复分组后补齐快照的 uid/recorded/pktId 字段，
// 否则 2026-10-28 之前的录制快照无法进入「录制包」数组，也无法按实例预览。
// 注意：这里只做字段补齐。对比序列的惰性剔除（pruneCompareUids）依赖后面声明的
// compareBaselineUid，不能放在 immediate watch 里（setup 早期会踩 TDZ）。
watch(() => props.groups, () => {
  normalizeAllRecordings()
}, { immediate: true })

// 解码后构建渲染 HTML
//
// ★ 2026-10-21 性能修复：此前每次切包都无条件解码请求 + 响应两份报文（响应还要再解一次
//   请求用于 Host），即使「渲染」预览根本没开。二进制/20MB 响应会因此卡死数秒。
//   现在只对**已开启渲染**的一侧解码；两侧都没开时立即返回，切包不再付解码成本。
async function updateRenderHtml(): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt) {
    requestRenderHtml.value  = ''
    responseRenderHtml.value = ''
    return
  }

  if (!reqRenderMode.value) requestRenderHtml.value = ''
  if (!resRenderMode.value) responseRenderHtml.value = ''
  if (!reqRenderMode.value && !resRenderMode.value) return

  // 请求端：解码 + HTML 构建都在 Worker（20MB 也不会占主线程）
  if (reqRenderMode.value && pkt.requestText) {
    try {
      // 2026-11-08：走 base64/明文自动路由（isBase64Text 判别）——本地直发/远程节点/Hex
      // 编辑过的包 responseText/requestText 存**明文**，旧实现一律当 base64 传 Worker，
      // atob 抛异常被 catch 吞掉 → 渲染空白（Go TCP 回包存 base64 才正常，故"经常空白"）
      const r = await renderReplayAutoInWorker({
        side: 'request',
        requestText: pkt.requestText,
        encoding: pageEncoding.value,
        host: pkt.targetHost || pkt.URL,
        isHttps: pkt.isHttps || false,
        emptyBodyHint: t('Replay.Status.EmptyBody'),
        imageLossyHint: t('common.renderImageLossy'),
      })
      requestRenderHtml.value = r.html || renderFailedDoc()
    } catch {
      requestRenderHtml.value = renderFailedDoc()
    }
  }

  // 响应端
  if (resRenderMode.value && pkt.responseText) {
    try {
      // 第二个入参必须是**请求**报文：buildReplayRenderHtml 用它取 Host / 路径拼 baseUrl
      const r = await renderReplayAutoInWorker({
        side: 'response',
        requestText: pkt.requestText || '',
        responseText: pkt.responseText,
        encoding: pageEncoding.value,
        host: pkt.targetHost || pkt.URL,
        isHttps: pkt.isHttps || false,
        emptyBodyHint: t('Replay.Status.EmptyBody'),
        imageLossyHint: t('common.renderImageLossy'),
      })
      responseRenderHtml.value = r.html || renderFailedDoc()
    } catch {
      // 失败不再静默置空：显示占位，让用户知道是渲染失败而不是内容为空
      responseRenderHtml.value = renderFailedDoc()
    }
  }
}

/** 渲染失败占位（iframe 内直显，替代旧的静默空白） */
function renderFailedDoc(): string {
  return `<pre style="margin:0;padding:12px;font-family:monospace;font-size:12.5px;color:#f87171;background:#1e1e1e;">${t('Replay.Status.RenderFailed')}</pre>`
}

// ============================================================
// 注入 iframe 内部滚动条美化样式（亮白风格）
// ============================================================
function getScrollbarStyle(): string {
  return `
    <style>
      ::-webkit-scrollbar {
        width: 6px;
        height: 6px;
      }
      ::-webkit-scrollbar-track {
        background: #f1f1f1;
        border-radius: 3px;
      }
      ::-webkit-scrollbar-thumb {
        background: #c1c1c1;
        border-radius: 3px;
        transition: background 0.2s;
      }
      ::-webkit-scrollbar-thumb:hover {
        background: #a0a0a0;
      }
      ::-webkit-scrollbar-corner {
        background: #f1f1f1;
      }
      * {
        scrollbar-width: thin;
        scrollbar-color: #c1c1c1 #f1f1f1;
      }
    </style>
  `
}
// ============================================================
// 从原始 HTTP 报文中提取 body
// 请求报文：空行之后为 body
// 响应报文：同上，如遇 Transfer-Encoding: chunked 则解析 chunked
// ============================================================
function extractBody(rawText: string, isResponse: boolean = false): string {
  if (!rawText) return ''

  // 统一换行
  const normalized = rawText.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const sepIdx = normalized.indexOf('\n\n')
  if (sepIdx === -1) return normalized  // 无空行，整体作为内容

  const headers = normalized.slice(0, sepIdx).toLowerCase()
  let body = normalized.slice(sepIdx + 2)

  // 处理 chunked 编码（响应常见）
  if (isResponse && headers.includes('transfer-encoding: chunked')) {
    body = decodeChunked(body)
  }

  return body
}

// ============================================================
// chunked 解码（简版，支持常规文本响应）
// ============================================================
function decodeChunked(text: string): string {
  const lines = text.split('\n')
  const result: string[] = []
  let i = 0
  while (i < lines.length) {
    const sizeLine = lines[i].trim()
    if (!sizeLine) { i++; continue }
    const size = parseInt(sizeLine, 16)
    if (isNaN(size) || size === 0) break
    i++
    const chunk = lines.slice(i, i + size).join('\n')
    result.push(chunk)
    i += size + 1
  }
  return result.join('')
}

// ============================================================
// 将内容写入 iframe
// 对 HTML 直接注入，对非 HTML 包裹为纯文本页面展示
// ============================================================
function writeToFrame(frameEl: any, rawText: string, isResponse: boolean = false) {
  if (!frameEl) return

  const body = extractBody(rawText, isResponse)
  const scrollStyle = getScrollbarStyle()

  const looksLikeHtml = /<(!DOCTYPE|html|head|body|div|span|p|table|script|style|meta)/i.test(body)

  let srcdoc: string
  if (looksLikeHtml) {

    //资源路径替换
    srcdoc =  buildReplayRenderHtml(
        rawText  || '',
        (props as any).activePacket?.requestText  || '',  // 请求体渲染，请求本身就是t('Replay.Label.Packet')
        (props as any).activePacket?.isHttps      || false
  )

  } else {
    // 非 HTML（JSON/XML/纯文本）：包裹成带样式的 pre 页面
    const escaped = body
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
    srcdoc = `<!DOCTYPE html><html><head><meta charset="utf-8">${scrollStyle}
      <style>
        body {
          margin: 0;
          padding: 10px 14px;
          font-family: 'Consolas','Menlo','Monaco',monospace;
          font-size: 12.5px;
          line-height: 1.6;
          color: #2c2c2c;
          background: #ffffff;
          word-break: break-all;
          white-space: pre-wrap;
        }
      </style>
      </head><body>${escaped}</body></html>`
  }

  frameEl.srcdoc = srcdoc
}

// ============================================================
// 单 Tab 模式：切换渲染
// ============================================================
// 渲染 HTML 构建（解码 + baseUrl 改写 + 图片/JSON/HTML 分支）全部在 Worker
async function buildRenderHtmlForSide(side: 'request' | 'response'): Promise<string> {
  const pkt: any = props.activePacket
  if (!pkt) return ''
  try {
    // 2026-11-08：改走 base64/明文自动路由（明文包旧实现会被 atob 抛异常 → 空白）
    const r = await renderReplayAutoInWorker({
      side,
      requestText: pkt.requestText || '',
      responseText: pkt.responseText || '',
      encoding: pageEncoding.value,
      host: pkt.targetHost || pkt.URL,
      isHttps: !!pkt.isHttps,
      emptyBodyHint: t('Replay.Status.EmptyBody'),
      imageLossyHint: t('common.renderImageLossy'),
    })
    return r.html || renderFailedDoc()
  } catch {
    return renderFailedDoc()
  }
}

async function applyRenderSide(side: 'request' | 'response'): Promise<void> {
  const html = await buildRenderHtmlForSide(side)
  if (side === 'request') requestRenderHtml.value = html
  else responseRenderHtml.value = html
}

/** 超大 HTML 的内联布局仍会占用渲染进程；提供独立窗口预览（独立 WebContents，不阻塞 GUI） */
function openRenderInNewWindow(side: 'request' | 'response'): void {
  const html = side === 'request' ? requestRenderHtml.value : responseRenderHtml.value
  if (!html || typeof window === 'undefined') return
  try {
    const url = URL.createObjectURL(new Blob([html], { type: 'text/html' }))
    const win = window.open(url, '_blank')
    if (!win) { URL.revokeObjectURL(url); return }
    setTimeout(() => { try { URL.revokeObjectURL(url) } catch { /* ignore */ } }, 60_000)
  } catch { /* ignore */ }
}

async function toggleRender(): Promise<void> {
  // 渲染预览读的是实时 pkt 内容；历史预览中先回到实时，避免"看到的是旧包、渲染是新包"（2026-10-26）
  if (isViewingHistory.value) { await gotoLive(); return }
  const isReq = (activeTab as any).value === 'request'

  if (isReq) {
    // 关闭互斥的 Hex 模式
    if (reqHexMode.value) reqHexMode.value = false
      reqRenderMode.value = !reqRenderMode.value

    if ((reqRenderMode as any).value) await applyRenderSide('request')
  } else {
    if (resHexMode.value) resHexMode.value = false
    resRenderMode.value = !resRenderMode.value
    if ((resRenderMode as any).value) await applyRenderSide('response')
  }

}

// ============================================================
// 分屏模式：分别切换请求侧/响应侧渲染
// ============================================================
async function toggleBothRender(side: any): Promise<void> {
  if (isViewingHistory.value) { await gotoLive(); return }
  if (side === 'request') {
    if (resHexMode.value) resHexMode.value = false
    reqRenderMode.value = !reqRenderMode.value
    if ((reqRenderMode as any).value) await applyRenderSide('request')
  } else {
    if ((resHexMode as any).value) (resHexMode as any).value = false
    resRenderMode.value = !resRenderMode.value
    if ((resRenderMode as any).value) await applyRenderSide('response')
  }
}

// ============================================================
// 切换 Tab 时如果目标侧已开启渲染，刷新一次 iframe
// 建议在你现有的 setTab 函数内末尾调用此方法
// ============================================================
async function refreshRenderOnTabSwitch(tab: any): Promise<void> {
  nextTick(async () => {
    if (tab === 'request' && (reqRenderMode as any).value) {
      await applyRenderSide('request')
    } else if (tab === 'response' && (resRenderMode as any).value) {
      await applyRenderSide('response')
    }
  })
}

// ============================================================
// 切换分屏时，若渲染模式已开启，刷新两侧 iframe
// 建议在你现有的 toggleSplitView 函数末尾调用此方法
// ============================================================
async function refreshRenderOnSplitToggle(): Promise<void> {
  nextTick(async () => {
    if ((reqRenderMode as any).value) await applyRenderSide('request')
    if ((resRenderMode as any).value) await applyRenderSide('response')
  })
}

// ── 保存相关函数（代理到父组件） ──
/*左右分屏*/
function toggleSplitView(): void {
  isSplitView.value = !isSplitView.value

  // 退出分屏时并排对比层随之消失（3.832）：重置回单包显示并释放并排编辑器
  if (!isSplitView.value && cmpPairMode.value !== 'single') {
    cmpPairMode.value = 'single'
    destroyCmpPairEditors()
  }

  nextTick(async () => {
    // 重置为各占一半
    const container: any = editorsRef.value
    if (container) {
      const panes: NodeListOf<HTMLElement> = container.querySelectorAll('.editor-pane')
      panes.forEach((p: HTMLElement) => (p.style.flex = ''))
    }

    if (reqEditorApi) {
      await applyRenderSide('request')
    }

    if (resEditorApi) {
      await applyRenderSide('response')
    }

    setTimeout(() => {
      reqEditorApi?.getEditor()?.refresh()
      resEditorApi?.getEditor()?.refresh()
    }, 100)
  })
  refreshRenderOnSplitToggle()
}

/** 保存当前数据包（先同步编辑器内容再通知父组件保存） */
/**
 * 发送到爆破列表（2026-10-05）：把**编辑器里当前的请求包**交给「爆破列表」（App tab 8100）当模板。
 * 与"发送到重放/拦截"同款链路：eventBus 传报文（带 base64 原始字节，二进制不损坏）+ window 事件切页签。
 */
async function sendToBruteForce(): Promise<void> {
  // 2026-12-27：原始字节以 rawBytes 为准（等异步回写完成）；文本按当前视图取，与字节一致
  await flushRequestEdits()
  const pkt: any = props.activePacket
  let text: string = reqHexMode.value ? viewLatin1Text(pkt?.rawBytes instanceof Uint8Array ? pkt.rawBytes : new Uint8Array(0))
                                      : (reqEditorApi?.getValue() || '')
  // 兜底也必须是明文：pkt.requestText 在发送后是 base64，不能直接当模板发出去
  if (!text.trim()) text = currentRequestPlainText()
  if (!text.trim()) {
    void $alert?.warning?.(t('common.tip'), t('Replay.Alert.NothingToSend'))
    return
  }
  let b64 = ''
  try {
    // 二进制 / 非 UTF-8 视图下按 UTF-8 重编码文本会损坏字节（2026-12-27）：直接用真实字节
    const bytes: Uint8Array = pkt?.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0
        ? pkt.rawBytes
        : new TextEncoder().encode(text)
    b64 = uint8ArrayToBase64(bytes)
  } catch { /* 编码失败则只传文本 */ }
  eventBus.emit('newTask:sendToBrute', {
    requestText: text,
    rawBase64: b64,
    isHttps: !!isHttpsActive.value,
    // 真实连接地址（2026-12-03）：发送到爆破列表必须带上 —— 爆破侧按它初始化步骤的
    // 连接地址标签（真实地址 ≠ 报文 Host 头时它才是准的）
    Domain: connHost.value || props.activePacket?.targetHost || '',
  })
  window.dispatchEvent(new CustomEvent('ai-goto-brute'))
  $alert.success?.(t('Replay.Action.SendToBrute'), t('Replay.Alert.SentToBrute'), 2500)
}

function saveCurrentPacket(): void {
  syncEditorToPacket((props as any).activePacketId)
  emit('save-current-packet')
}

// ═══════════════════════════════════════════════════════════════════════
// 录制 / 自动对比 / 历史快照 —— 实现（2026-10-26）
// ═══════════════════════════════════════════════════════════════════════

function readStoredFlag(key: string): boolean {
  try { return window.localStorage.getItem(key) === '1' } catch { return false }
}
function writeStoredFlag(key: string, value: boolean): void {
  try { window.localStorage.setItem(key, value ? '1' : '0') } catch { /* 隐私模式等忽略 */ }
}

/** 切换录制开关（开启后每次发送追加一条实例快照，并切到「录制包」数组） */
function toggleRecord(): void {
  recordEnabled.value = !recordEnabled.value
  writeStoredFlag(RECORD_ENABLED_KEY, recordEnabled.value)
  // 用户要求：点「录制」后下拉框第一项显示录制包（自动切到该数组）
  if (recordEnabled.value) navSource.value = 'record'
}

/** 切换自动对比开关（关闭时立即清除已有高亮） */
function toggleAutoCompare(): void {
  autoCompare.value = !autoCompare.value
  writeStoredFlag(AUTO_COMPARE_KEY, autoCompare.value)
  if (!autoCompare.value) {
    clearDiffMarks('request')
    clearDiffMarks('response')
    diffNoticeKey.value = ''
  }
}

// ── 发送实例（每次「发送」一条快照；2026-10-28）────────────────────────
//
// 每次点击「发送」都会生成新的 sendUid，并在这里为这次发送落一条快照（请求内容先落，
// 响应到达后由 completeRecording 补全）。快照统一存在 pkt.recordings 里：
//   · recorded = true  → 属于「录制包」全局数组（录制开关打开时发送）；
//   · recorded = false → 只作为对比实例/当前实例的载体（不落盘，见 ReplayModule.saveAllToStorage）。
// 对比包数组、录制包数组、历史预览都按 uid 引用这些快照，因此「重发」不会覆盖旧实例。

function ensureRecordings(pkt: any): any[] {
  if (!pkt) return []
  if (!Array.isArray(pkt.recordings)) pkt.recordings = []
  return pkt.recordings
}

/** 单条快照占用的字符量（粗略：只计四个可能的大字段） */
function recordCost(rec: any): number {
  return (rec?.requestText?.length || 0) + (rec?.responseText?.length || 0)
       + (rec?.requestB64?.length || 0) + (rec?.responseB64?.length || 0)
}

/** 该实例是否正被对比包 / 历史预览引用（修剪时不得丢弃） */
function isInstInUse(uid: string): boolean {
  return !!uid && (compareUids.value.includes(uid) || previewUid.value === uid)
}

/** 限制单包快照数量与总字符量；跳过被引用的实例。返回丢弃的条数 */
function trimRecordings(pkt: any): number {
  const recs: any[] = ensureRecordings(pkt)
  let removed: number = 0
  let i: number = 0
  while (recs.length > RECORD_MAX_PER_PKT && i < recs.length) {
    if (isInstInUse(String(recs[i]?.uid || ''))) { i++; continue }
    recs.splice(i, 1); removed++
  }
  let total: number = 0
  for (const rec of recs) total += recordCost(rec)
  i = 0
  while (recs.length > 1 && total > RECORD_MAX_TOTAL && i < recs.length) {
    if (isInstInUse(String(recs[i]?.uid || ''))) { i++; continue }
    total -= recordCost(recs[i]); recs.splice(i, 1); removed++
  }
  return removed
}

function newRecordId(): string {
  return `rec-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

/** 旧数据兼容：补 uid / recorded / pktId / pktName（2026-10-28 之前的快照都按录制产物处理） */
function normalizeRecordingEntry(pkt: any, rec: any): void {
  if (!rec || typeof rec !== 'object') return
  if (!rec.uid) rec.uid = rec.id ? `legacy-${rec.id}` : newSendUid()
  if (rec.recorded === undefined) rec.recorded = true
  if (!rec.pktId) rec.pktId = pkt.IdeTraffic
  if (!rec.pktName) rec.pktName = pkt.name || ''
  if (!rec.time) rec.time = Date.now()
  if (!rec.ts) rec.ts = new Date(rec.time).toLocaleString()
}

function normalizeAllRecordings(): void {
  for (const g of (props.groups as any[]) || []) {
    for (const p of (g?.packets || [])) {
      const recs: any[] = Array.isArray(p?.recordings) ? p.recordings : []
      for (const r of recs) normalizeRecordingEntry(p, r)
    }
  }
}

/** 新建一条发送实例快照并挂到 pkt.recordings（同 uid 已存在时原样返回） */
function createSendInstance(pkt: any, opts: {
  uid?: string
  requestText?: string
  requestB64?: string
  responseText?: string
  responseB64?: string
  status?: string
  recorded?: boolean
  elapsed?: number | null
} = {}): any {
  const uid: string = String(opts.uid || pkt.sendUid || newSendUid())
  const existing: any = findInstanceByUid(props.groups as any[], uid)
  if (existing) return existing.inst
  const rec: any = {
    id: newRecordId(),
    uid,
    pktId: pkt.IdeTraffic,
    pktName: pkt.name || '',
    sendNo: Number(pkt.sendNo) || 0,
    ts: new Date().toLocaleString(),
    time: Date.now(),
    status: opts.status || 'sending',
    recorded: opts.recorded === true,
    requestText: normalizePacketText(String(opts.requestText || '')),
    requestB64: String(opts.requestB64 || ''),
    responseText: normalizePacketText(String(opts.responseText || '')),
    responseB64: String(opts.responseB64 || ''),
    elapsed: opts.elapsed ?? null,
  }
  ensureRecordings(pkt).push(rec)
  trimRecordings(pkt)
  return rec
}

/**
 * 发送开始时落请求快照（响应到达后补全）。
 * 每次发送都落快照（录制开关只决定它是否进入「录制包」数组）；同 uid 的草稿实例会被覆盖。
 */
function beginRecording(pkt: any, requestText: string, requestB64: string): any {
  if (!pkt) return null
  const uid: string = String(pkt.sendUid || newSendUid())
  const patch: any = {
    uid,
    pktId: pkt.IdeTraffic,
    pktName: pkt.name || '',
    sendNo: Number(pkt.sendNo) || 0,
    ts: new Date().toLocaleString(),
    time: Date.now(),
    status: 'sending',
    recorded: recordEnabled.value,
    requestText: normalizePacketText(requestText),
    requestB64: requestB64 || '',
    responseText: '',
    responseB64: '',
    elapsed: null,
  }
  const hit: any = findInstanceByUid(props.groups as any[], uid)
  if (hit) {
    Object.assign(hit.inst, patch)
    trimRecordings(pkt)
    return hit.inst
  }
  const rec: any = { id: newRecordId(), ...patch }
  ensureRecordings(pkt).push(rec)
  trimRecordings(pkt)
  return rec
}

/** 补全快照的响应部分 / 最终状态 */
function completeRecording(pkt: any, rec: any, patch: any): void {
  if (!rec) return
  Object.assign(rec, patch)
  trimRecordings(pkt)
  // 容量上限可能丢掉正在预览的实例 → 回到实时
  if (previewUid.value && !findInstanceByUid(props.groups as any[], previewUid.value)) void gotoLive()
}

/**
 * 右键操作的对象：预览中取**预览的那个实例**；实时取最近一次发送实例（没有则建草稿）。
 * 这样在浏览录制包/对比包快照时右键「添加到对比包 / 设为基线」作用的是眼前这个实例，
 * 而不是数据包的实时内容（2026-10-28）。
 */
function currentOperationInstance(): any | null {
  const uid: string = currentViewedUid.value
  if (uid) {
    const hit: any = findInstanceByUid(props.groups as any[], uid)
    if (hit) return hit
  }
  return ensureCurrentInstance()
}

/**
 * 保证当前正在编辑的内容有一个可引用的发送实例（供「添加到对比包 / 设为基线」使用）：
 *   · 已发送过 → 取最近一次发送的快照；
 *   · 从未发送 → 生成 uid，并按编辑器里的内容建一条草稿快照（不至于无法加入对比包）。
 */
function ensureCurrentInstance(): any | null {
  const pkt: any = props.activePacket
  if (!pkt) return null
  let uid: string = String(pkt.sendUid || '')
  if (!uid) {
    uid = newSendUid()
    pkt.sendUid = uid
  }
  const hit: any = findInstanceByUid(props.groups as any[], uid)
  if (hit) return hit
  const inst: any = createSendInstance(pkt, {
    uid,
    requestText: currentRequestPlainText(),
    status: pkt.sending ? 'sending' : 'draft',
  })
  return { uid, inst, pkt }
}

// ── 历史快照浏览（按发送实例 uid，2026-10-28）────────────────────────

/** 请求编辑器只读开关（历史预览期间禁止编辑，避免污染实时报文） */
function setReqReadOnly(value: boolean): void {
  try { reqEditorApi?.getEditor()?.setOption('readOnly', value) } catch { /* 编辑器未就绪 */ }
}

/** 按当前状态（实时 / 历史快照）重新装载指定一侧编辑器 */
async function reloadSideForState(side: 'request' | 'response'): Promise<void> {
  const rec: any = previewInst.value
  if (side === 'request') {
    if (rec) {
      await setReqEditor(rec.requestB64 || rec.requestText || '', { preview: true })
      setReqReadOnly(true)
    } else {
      await setReqEditor(props.activePacket?.requestText || '')
      setReqReadOnly(false)
    }
  } else if (rec) {
    await setResEditor(rec.responseB64 || rec.responseText || '', { preview: true })
  } else {
    await setResEditor(props.activePacket?.responseText || '')
  }
}

/** 按当前状态重载两侧（编码切换 / 模块重新可见时用） */
async function reloadEditorsForState(): Promise<void> {
  await reloadSideForState('request')
  await reloadSideForState('response')
}

/**
 * 跨包切换时暂存待预览实例：select-packet 交回父组件后，activePacketId watch
 * 先装载该包的实时内容，再据此进入快照预览（避免两边抢着 setValue）。
 */
let pendingPreviewUid = ''

/**
 * 打开某个发送实例的快照（只读预览）。
 * 实例属于别的数据包 → 先切包，由切包 watch 装载完实时内容后再进预览。
 */
async function gotoInstance(uid: string): Promise<void> {
  const found: any = findInstanceByUid(props.groups as any[], uid)
  if (!found) return
  if (found.pkt.IdeTraffic !== props.activePacketId) {
    pendingPreviewUid = uid
    emit('select-packet', found.pkt.IdeTraffic)
    return
  }
  await applyInstancePreview(uid)
}

/** 把实例快照装载到两侧编辑器（只读） */
async function applyInstancePreview(uid: string): Promise<void> {
  const found: any = findInstanceByUid(props.groups as any[], uid)
  if (!found || found.pkt.IdeTraffic !== props.activePacketId) return
  // 进入预览前把实时编辑内容同步回 pkt，避免切回来丢失未保存修改
  if (previewUid.value === null) syncEditorToPacket(props.activePacketId)
  historyLoading.value = true
  try {
    previewUid.value = uid
    clearDiffMarks('request')
    clearDiffMarks('response')
    diffNoticeKey.value = ''
    clearCmpMarks() // 预览重建编辑器内容，旧对比包高亮先清掉
    await reloadEditorsForState()
    await nextTick()
    reqEditorApi?.getEditor()?.refresh()
    resEditorApi?.getEditor()?.refresh()
    // 对比包：快照内容装载完成后按当前对比实例重算高亮
    void applyCompareDiff()
  } finally {
    historyLoading.value = false
  }
}

/** 回到实时内容（退出历史预览） */
async function gotoLive(): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt || previewUid.value === null) return
  historyLoading.value = true
  try {
    previewUid.value = null
    pendingPreviewUid = ''
    clearDiffMarks('request')
    clearDiffMarks('response')
    diffNoticeKey.value = ''
    clearCmpMarks()
    await reloadEditorsForState()
    await nextTick()
    reqEditorApi?.getEditor()?.refresh()
    resEditorApi?.getEditor()?.refresh()
    // 回到实时后同样重算对比包高亮
    void applyCompareDiff()
  } finally {
    historyLoading.value = false
  }
}

// ── 自动对比（金黄胶囊高亮）────────────────────────────────────────────

const diffMarks: Record<'request' | 'response', any[]> = { request: [], response: [] }

function clearDiffMarks(side?: 'request' | 'response'): void {
  const sides: Array<'request' | 'response'> = side ? [side] : ['request', 'response']
  for (const s of sides) {
    const list: any[] = diffMarks[s]
    diffMarks[s] = []
    if (!list.length) continue
    // 批量摘除：逐条 clear 会各自触发一次重绘（大报文上很可观）
    const api: any = s === 'request' ? reqEditorApi : resEditorApi
    const cm: any = api?.getEditor?.()
    const run = (): void => { for (const mark of list) { try { mark.clear() } catch { /* ignore */ } } }
    try {
      if (cm && typeof cm.operation === 'function') cm.operation(run)
      else run()
    } catch { run() }
  }
}

/** 在指定侧编辑器中标记 newText 相对 oldText 的差异片段 */
function runDiff(side: 'request' | 'response', newText: string, oldText: string): void {
  clearDiffMarks(side)
  const newNorm: string = normalizePacketText(newText)
  const oldNorm: string = normalizePacketText(oldText)
  if (!newNorm || !oldNorm || newNorm === oldNorm) return
  if (newNorm.length > DIFF_MAX_CHARS || oldNorm.length > DIFF_MAX_CHARS) {
    diffNoticeKey.value = 'large'
    return
  }
  const api: any = side === 'request' ? reqEditorApi : resEditorApi
  const cm: any = api?.getEditor?.()
  if (!cm) return
  const ranges: Array<{ start: number; end: number }> = computeDiffRanges(oldNorm, newNorm)
  // ★ 所有 markText 必须在同一个 CodeMirror operation 内提交：逐个 markText 各触发一次
  //   重绘，几百个标记就会让大报文编辑器明显卡顿（与 useHttpEditor.applyCustomHighlight 同因）。
  const created: any[] = []
  const run = (): void => {
    for (const range of ranges) {
      try {
        created.push(cm.markText(
          cm.posFromIndex(range.start), cm.posFromIndex(range.end),
          { className: 'replay-diff-hl' },
        ))
      } catch { /* 编辑器正在重载/内容已变，忽略这一条 */ }
    }
  }
  try {
    if (typeof cm.operation === 'function') cm.operation(run)
    else run()
  } catch { run() }
  diffMarks[side] = created
  if (ranges.length) {
    try {
      const from: any = cm.posFromIndex(ranges[0].start)
      const to: any = cm.posFromIndex(ranges[0].end)
      cm.scrollIntoView({ from, to }, 80)
    } catch { /* ignore */ }
  }
}

/**
 * 请求侧自动对比：与「上一次发送的请求内容」比较。
 * 对比基准记在 pkt._lastSentRequest（运行时字段，不参与持久化）。
 */
function applyAutoCompareRequest(pkt: any, currentText: string): void {
  if (!pkt) return
  const prev: string = typeof pkt._lastSentRequest === 'string' ? pkt._lastSentRequest : ''
  pkt._lastSentRequest = normalizePacketText(currentText)
  if (props.activePacketId !== pkt.IdeTraffic) return // 高亮只属于当前正在看的包
  if (compareOwnsHighlight(pkt)) return // 对比包差异显示中：高亮让位给对比包（基准仍已更新）
  clearDiffMarks('request')
  diffNoticeKey.value = ''
  if (!autoCompare.value || !prev) return
  if (pkt.requestBinary) { diffNoticeKey.value = 'binary'; return }
  runDiff('request', currentText, prev)
}

/**
 * 响应侧自动对比：与「上一次收到的响应内容」比较。
 * 对比基准记在 pkt._lastSentResponse（运行时字段，不参与持久化）。
 * 注意：非当前包的迟到响应只更新基准，不碰当前编辑器的高亮。
 */
function applyAutoCompareResponse(pkt: any, displayText: string): void {
  if (!pkt) return
  const norm: string = normalizePacketText(displayText)
  const prev: string = typeof pkt._lastSentResponse === 'string' ? pkt._lastSentResponse : ''
  pkt._lastSentResponse = norm
  if (props.activePacketId !== pkt.IdeTraffic) return // 高亮只属于当前正在看的包
  if (isViewingHistory.value) return // 历史预览中编辑器不是实时内容，不能按实时报文算偏移
  if (compareOwnsHighlight(pkt)) return // 对比包差异显示中：高亮让位给对比包（基准仍已更新）
  clearDiffMarks('response')
  diffNoticeKey.value = ''
  if (!autoCompare.value || !prev || !norm) return
  if (pkt.responseBinary) { diffNoticeKey.value = 'binary'; return }
  runDiff('response', norm, prev)
}

/**
 * 取响应的「可显示明文」：
 *   · 当前正在看这个包且不在历史预览 → 直接读响应编辑器（与用户所见完全一致）；
 *   · 否则从 pkt.responseText 解（可能是 base64 统一口径）。
 */
async function resolveResponseDisplayText(pkt: any, rawOverride?: string): Promise<string> {
  if (!pkt) return ''
  if (props.activePacketId === pkt.IdeTraffic && !isViewingHistory.value) {
    const live: string = resEditorApi?.getValue?.() || ''
    if (live) return live
  }
  const raw: string = String(rawOverride ?? pkt.responseText ?? '')
  if (!raw) return ''
  if (looksLikeB64(raw)) {
    try {
      const decoded: any = await decodePacketToText(raw, { host: pkt?.targetHost || '' })
      return decoded?.text || ''
    } catch { return '' }
  }
  return raw
}

// ── 对比包（跨发送实例差异高亮；2026-10-26 引入，2026-10-28 改为按 sendUid 绑定）──
//
// 与「自动对比」（同一实例前后两次发送的差异）互补：这里把**多个发送实例**加进一个
// 有序的「对比包」序列，查看其中任何一个实例时，把它的请求/响应与对比目标做差异高亮：
//   · 设了基线（只能有一个）→ 序列里所有实例都和基线比；
//   · 没设基线 → 按加入顺序相邻两两比（第1↔第2、第2↔第3…）。
// 数组存的是发送实例 uid（compareUids 在状态区声明）：同一个数据包重发多次 = 多个实例，
// 旧实例仍留在数组里、右键菜单也回到「添加到对比包」。
// 加入第二个实例 / 设基线时自动开启差异显示；右键「显示/退出对比包差异」可随时开关。
// 高亮与「自动对比」共用金黄胶囊样式（replay-diff-hl），两者互斥显示：对比包差异
// 生效期间自动对比不再叠加自己的高亮（对比基准 _lastSent* 仍照常更新）。
// 对比序列是会话态（不持久化）；实例/包被删除后由 pruneCompareUids 惰性剔除。

const compareBaselineUid = ref<string>('')   // 对比包基线实例 uid（空 = 未设置）
const recordBaselineUid  = ref<string>('')   // 录制包基线实例 uid（空 = 未设置，按相邻两两比）
const compareDiffOn     = ref<boolean>(false) // 对比包差异显示开关
const cmpMarks: Record<'request' | 'response', any[]> = { request: [], response: [] }
let cmpApplySeq = 0

/** 生成发送实例唯一标识（每次点击「发送」都重新生成；对比基线以它精确绑定到设置当时的那一次发送实例） */
function newSendUid(): string {
  let s: string = ''
  for (let i: number = 0; i < 24; i++) s += Math.floor(Math.random() * 16).toString(16)
  return `send-${s}`
}

function clearCmpMarks(side?: 'request' | 'response'): void {
  const sides: Array<'request' | 'response'> = side ? [side] : ['request', 'response']
  for (const s of sides) {
    const list: any[] = cmpMarks[s]
    cmpMarks[s] = []
    if (!list.length) continue
    // 批量摘除：与 clearDiffMarks 同因，逐条 clear 会在大报文上放大重绘次数
    const api: any = s === 'request' ? reqEditorApi : resEditorApi
    const cm: any = api?.getEditor?.()
    const run = (): void => { for (const mark of list) { try { mark.clear() } catch { /* ignore */ } } }
    try {
      if (cm && typeof cm.operation === 'function') cm.operation(run)
      else run()
    } catch { run() }
  }
}

/** 当前查看的实例是否在对比序列里（右键菜单文案切换用；按发送实例 uid，不按 IdeTraffic） */
const activeInCompareSet = computed<boolean>(() => {
  const uid: string = currentViewedUid.value
  return !!uid && compareUids.value.includes(uid)
})

/**
 * 对比包右键文案：**只按当前发送实例 uid 是否在 compareUids 判断**。
 * 实时包、录制包快照、历史预览一视同仁——录制包实例没入数组就显示「添加到对比包」，
 * 已在数组里就显示「从对比包中移除」（2026-10-29 用户明确要求）。
 */
const compareMemberMenuLabel = computed<string>(() => (
  activeInCompareSet.value ? t('Replay.CompareSet.Remove') : t('Replay.CompareSet.Add')
))

/** 当前查看的实例所属的数组（录制包 / 对比包；用于决定基线与高亮颜色） */
function viewedSourceKind(): 'record' | 'compare' {
  const uid: string = currentViewedUid.value
  const inRecord: boolean = !!uid && recordEntries.value.some((e: any) => e.uid === uid)
  const inCompare: boolean = !!uid && compareUids.value.includes(uid)
  if (inRecord && inCompare) return navSource.value // 同时在两个数组：按当前下拉框选中的那个算
  if (inRecord) return 'record'
  if (inCompare) return 'compare'
  return 'compare' // 未入数组（例如从未发送/录制关闭）：按对比包处理，设基线时自动加入
}

/** 当前查看的实例是否就是所属数组的基线 */
const activeIsBaseline = computed<boolean>(() => {
  const uid: string = currentViewedUid.value
  if (!uid) return false
  if (viewedSourceKind() === 'record') {
    return recordBaselineUid.value === uid && recordEntries.value.some((e: any) => e.uid === uid)
  }
  return compareBaselineUid.value === uid && compareUids.value.includes(uid)
})

/** 右键菜单里的基线文案（录制包基线 / 对比包基线） */
const baselineMenuLabel = computed<string>(() => {
  if (viewedSourceKind() === 'record') {
    return activeIsBaseline.value
      ? t('Replay.Array.UnsetRecordBaseline')
      : t('Replay.Array.SetRecordBaseline')
  }
  return activeIsBaseline.value
    ? t('Replay.CompareSet.UnsetBaseline')
    : t('Replay.CompareSet.SetBaseline')
})

/**
 * 预览中也允许对比包/基线操作（2026-10-28 之后操作对象是明确的发送实例，
 * 不再存在「把预览内容当成实时包」的歧义）。
 */
const cmpMenuLocked = computed<boolean>(() => false)

/** 序列里至少有两个存活实例才有差异可比 */
const compareDiffToggleReady = computed<boolean>(() => compareEntriesAll.value.length >= 2)

/** 视图差异是否接管高亮（「自动对比」让位的判断依据）：录制包相邻对比或对比包差异 */
function compareOwnsHighlight(pkt?: any): boolean {
  const p: any = pkt || props.activePacket
  if (!p) return false
  const ctx: any = viewedDiffContext()
  if (!ctx || !ctx.target) return false
  if (ctx.source === 'compare' && !compareDiffOn.value) return false
  return true
}

/** 剔除已删除/已淘汰的实例与失效基线（只在事件链路调用） */
function pruneCompareUids(): void {
  const alive: string[] = []
  for (const uid of compareUids.value) {
    if (findInstanceByUid(props.groups as any[], uid)) alive.push(uid)
  }
  if (alive.length !== compareUids.value.length) compareUids.value = alive
  if (compareBaselineUid.value && !alive.includes(compareBaselineUid.value)) {
    compareBaselineUid.value = ''
  }
  if (recordBaselineUid.value && !findInstanceByUid(props.groups as any[], recordBaselineUid.value)) {
    recordBaselineUid.value = ''
  }
}

/**
 * 当前查看实例的差异上下文。
 *
 * 规则（2026-10-28 用户要求）：
 *   · 录制包实例：优先与「录制包基线」比；未设基线时与数组里相邻的上一个比
 *     （第一个没有上一个 → 与下一个比），高亮用金黄胶囊（replay-diff-hl）；
 *   · 对比包实例：优先与「对比包基线」比；未设基线时相邻两两比，
 *     高亮用蓝色胶囊（replay-cmp-diff-hl）；
 *   · 同时在两个数组里的实例：按当前下拉框选中的数组算（颜色随之切换）。
 * 返回 null = 当前实例不属于任何数组，没有视图差异可比。
 */
function viewedDiffContext(): { source: 'record' | 'compare'; target: any; entries: any[]; idx: number } | null {
  const uid: string = currentViewedUid.value
  if (!uid) return null
  const source: 'record' | 'compare' = viewedSourceKind()
  const entries: any[] = source === 'record' ? recordEntries.value : compareEntriesAll.value
  const idx: number = entries.findIndex((e: any) => e.uid === uid)
  if (idx < 0) return null
  if (source === 'compare') {
    pruneCompareUids()
  }
  const baseline: string = source === 'record' ? recordBaselineUid.value : compareBaselineUid.value
  let target: any = null
  if (baseline && baseline !== uid) {
    target = entries.find((e: any) => e.uid === baseline) || null
  }
  if (!target) {
    // 相邻两两：优先与上一个比；第一个与下一个比（保证每个实例都能看到差异）
    target = idx > 0
      ? entries[idx - 1]
      : (entries.length > 1 ? entries[idx + 1] : null)
  }
  if (target && target.uid === uid) target = null
  return { source, target, entries, idx }
}

/** 取当前查看实例的差异目标条目（录制包 / 对比包各自的基线或相邻规则） */
function getCompareTargetEntry(): any | null {
  pruneCompareUids()
  return viewedDiffContext()?.target || null
}

/**
 * 条目某一侧的明文快照。
 * 新快照存的都是明文；旧数据（2026-10-28 之前）可能把 base64 口径写进 requestText/responseText，
 * 这里兜底解一次，避免对比时把 base64 当报文。
 */
async function entrySideText(entry: any, side: 'request' | 'response'): Promise<string> {
  const inst: any = entry?.inst
  if (!inst) return ''
  const raw: string = String((side === 'request' ? inst.requestText : inst.responseText) || '')
  if (!raw) return ''
  return decodeMaybeB64(raw, entry.pkt)
}

/** base64 统一口径 → 明文；已是明文原样返回（与装载编辑器的解码链一致） */
async function decodeMaybeB64(raw: string, pkt: any): Promise<string> {
  if (!looksLikeB64(raw)) return raw
  try {
    const decoded: any = await decodePacketToText(raw, { host: pkt?.targetHost || '' })
    return decoded?.text || ''
  } catch { return '' }
}

/**
 * 在指定侧编辑器上标记「当前实例 vs 差异目标」的片段（以编辑器内容为偏移基准）。
 * 录制包用金黄胶囊（replay-diff-hl，与「自动对比」同色系），
 * 对比包用蓝色胶囊（replay-cmp-diff-hl）——用户要求两种来源颜色可区分（2026-10-28）。
 */
function markCompareSide(side: 'request' | 'response', targetText: string, source: 'record' | 'compare'): void {
  const api: any = side === 'request' ? reqEditorApi : resEditorApi
  const cm: any = api?.getEditor?.()
  if (!cm) return
  // 偏移基准必须是编辑器此刻的内容（标记前重读，防止解码等待期间内容被改动）
  const newText: string = normalizePacketText(cm.getValue() || '')
  const oldText: string = normalizePacketText(targetText)
  if (!newText || !oldText || newText === oldText) return
  if (newText.length > DIFF_MAX_CHARS || oldText.length > DIFF_MAX_CHARS) {
    diffNoticeKey.value = 'large'
    return
  }
  const ranges: Array<{ start: number; end: number }> = computeDiffRanges(oldText, newText)
  if (!ranges.length) return
  const cls: string = source === 'record' ? 'replay-diff-hl' : 'replay-cmp-diff-hl'
  const created: any[] = []
  const run = (): void => {
    for (const range of ranges) {
      try {
        created.push(cm.markText(
          cm.posFromIndex(range.start), cm.posFromIndex(range.end),
          { className: cls },
        ))
      } catch { /* 编辑器正在重载/内容已变，忽略这一条 */ }
    }
  }
  try {
    if (typeof cm.operation === 'function') cm.operation(run)
    else run()
  } catch { run() }
  cmpMarks[side] = created
  try {
    cm.scrollIntoView({ from: cm.posFromIndex(ranges[0].start), to: cm.posFromIndex(ranges[0].end) }, 80)
  } catch { /* ignore */ }
}

/**
 * 应用视图差异高亮（清旧高亮 → 取差异目标快照 → 重标）。两种来源：
 *   · 录制包：与录制基线或相邻上一个录制实例比（金黄）；
 *   · 对比包：与对比基线或相邻上一个对比实例比（蓝青）。
 * 调用点：切包、页签/Hex 重载、历史预览切换、响应到达、右键操作、数组切换。
 */
async function applyCompareDiff(forPkt?: any): Promise<void> {
  const pkt: any = forPkt || props.activePacket
  if (!pkt || pkt.IdeTraffic !== props.activePacketId) return // 后台包不抢当前编辑器
  const seq: number = ++cmpApplySeq
  clearCmpMarks()
  clearDiffMarks() // 与「自动对比」高亮互斥：进入视图差异视角时清掉对方的高亮
  if (reqHexMode.value || resHexMode.value) return // Hex 视图下编辑器不是报文明文
  const ctx: any = viewedDiffContext()
  if (!ctx || !ctx.target) return
  if (ctx.source === 'compare' && !compareDiffOn.value) return
  const target: any = ctx.target
  const [tgtReq, tgtRes]: string[] = await Promise.all([
    entrySideText(target, 'request'),
    entrySideText(target, 'response'),
  ])
  // 解码期间用户可能已切包 / 再次触发应用 → 过期结果直接丢弃
  if (seq !== cmpApplySeq || props.activePacketId !== pkt.IdeTraffic) return
  markCompareSide('request', tgtReq, ctx.source)
  markCompareSide('response', tgtRes, ctx.source)
}

// ── 对比包右键操作（按发送实例 uid 绑定，2026-10-28）──

/** 加入对比包（加入的是**当前查看的发送实例**；重发后是新实例，需重新添加） */
function addToCompareSet(): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  const cur: any = currentOperationInstance()
  if (!cur) return
  if (!compareUids.value.includes(cur.uid)) {
    compareUids.value = [...compareUids.value, cur.uid]
  }
  navSource.value = 'compare' // 用户要求：点「添加到对比包」后下拉框切到对比包数组
  if (compareEntriesAll.value.length >= 2) compareDiffOn.value = true
  void applyCompareDiff(pkt)
  syncCmpPairAvailability()
  emit('save-all')
}

/** 移出对比包（只移除**当前查看的这个发送实例**；它是基线则一并取消基线） */
function removeFromCompareSet(): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  const uid: string = currentViewedUid.value
  if (!uid) return
  compareUids.value = compareUids.value.filter((u: string) => u !== uid)
  if (compareBaselineUid.value === uid) compareBaselineUid.value = ''
  void applyCompareDiff(pkt)
  syncCmpPairAvailability()
  emit('save-all')
}

/** 开/关对比包差异显示 */
function toggleCompareDiff(): void {
  compareDiffOn.value = !compareDiffOn.value
  void applyCompareDiff(props.activePacket)
}

/**
 * 设为 / 取消当前数组的基线（录制包与对比包各一个基线，重复设置即替换）。
 * · 录制包实例：只设置 recordBaselineUid，**不**把实例塞进对比包数组；
 * · 对比包实例（或尚未入数组的实时实例）：设基线时自动加入对比包数组。
 * 基线绑定的是**当前这次发送实例**：重发后的新实例不受影响，旧实例仍是基线（2026-10-28）。
 */
function setCompareBaseline(): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  const cur: any = currentOperationInstance()
  if (!cur) return
  if (viewedSourceKind() === 'record') {
    recordBaselineUid.value = activeIsBaseline.value ? '' : cur.uid
  } else if (activeIsBaseline.value) {
    compareBaselineUid.value = ''   // 取消基线 → 退回相邻两两对比
  } else {
    if (!compareUids.value.includes(cur.uid)) {
      compareUids.value = [...compareUids.value, cur.uid]
    }
    compareBaselineUid.value = cur.uid
    if (compareEntriesAll.value.length >= 2) compareDiffOn.value = true
  }
  void applyCompareDiff(pkt)
  syncCmpPairAvailability()
  emit('save-all')
}

/** 右键菜单：添加到对比包 / 从对比包移除 */
function ctxToggleCompareMember(): void {
  if (cmpMenuLocked.value) return
  editorCtx.show = false
  if (activeInCompareSet.value) removeFromCompareSet()
  else addToCompareSet()
}

/** 右键菜单：显示对比包差异 / 退出对比包差异 */
function ctxToggleCompareDiff(): void {
  if (cmpMenuLocked.value || !compareDiffToggleReady.value) return
  editorCtx.show = false
  toggleCompareDiff()
}

/** 右键菜单：设为对比包基线 / 取消对比包基线 */
function ctxSetCompareBaseline(): void {
  if (cmpMenuLocked.value) return
  editorCtx.show = false
  setCompareBaseline()
}

// ── 并排对比模式（仅请求 / 仅响应，3.832）────────────────────────────
//
// 覆盖在两个编辑面板上：左右两栏分别显示对比序列里 cmpPairPos / cmpPairPos+1
// 两个包的同一侧内容（请求或响应），各自标出自己相对对方的差异（双向高亮）。
// 底部导航条显示包序号，「上一个 / 下一个」把窗口沿序列左右滑动：
// 点下一个后左栏显示原来的右栏包、右栏显示序列里的下一个包。
// 单包显示（默认）= 分屏默认布局（左侧请求包、右侧响应包），并排层不渲染。

const cmpPairMode       = ref<'single' | 'req' | 'res'>('single')
const cmpPairPos        = ref<number>(0) // 滑动窗口起始下标（左栏 = 序列第 pos+1 个包）
const cmpModeMenuVisible = ref<boolean>(false)
const cmpModeMenuPos    = reactive<{ top: number; left: number }>({ top: 0, left: 0 })

const cmpLeftTextarea  = ref<any>(null)
const cmpRightTextarea = ref<any>(null)
let cmpLeftApi: any = null   // 并排左栏 CodeMirror（只读）
let cmpRightApi: any = null  // 并排右栏 CodeMirror（只读）
let cmpPairSeq = 0           // 过期装载丢弃

/** 当前对比序列（存活实例）；并排导航/序号都以它为准 */
const cmpPairEntries = computed<any[]>(() => compareEntriesAll.value)

/** 滑动窗口右边界：左栏最大起始下标（序列 <2 个实例时没有可比窗口） */
const cmpPairMaxPos = computed<number>(() => Math.max(0, cmpPairEntries.value.length - 2))

/** 底部导航条的序号文案：包 a ↔ 包 b · 共 n 个 */
const cmpPairLabel = computed<string>(() => {
  const n: number = cmpPairEntries.value.length
  return t('Replay.CompareSet.PairLabel', { a: cmpPairPos.value + 1, b: cmpPairPos.value + 2, n })
})

// ── 顶部「数组下拉框 + 上一个/下一个」（2026-10-28）──────────────────
// 下拉框选择要翻的全局数组（录制包 / 对比包），后面的导航沿该数组切换；
// 切换条目 = 选中实例所属数据包 + 以只读方式装载该实例的请求/响应快照。

/** 显示数组下拉菜单（teleport 到 body 避免被工具栏裁切） */
function showArrayMenu(e: any): void {
  const rect: DOMRect = e.currentTarget.getBoundingClientRect()
  arrayMenuPos.top = rect.bottom + 5
  arrayMenuPos.left = rect.left
  arrayMenuVisible.value = !arrayMenuVisible.value
}

/** 切换要浏览的数组（录制包 / 对比包）；同时按新来源重算高亮颜色 */
function pickNavSource(src: NavSource): void {
  navSource.value = src
  void applyCompareDiff(props.activePacket)
}

/** 从下拉列表里点选一个发送实例 */
function pickNavEntry(uid: string): void {
  arrayMenuVisible.value = false
  void gotoInstance(uid)
}

/** 清空当前数组（× 按钮）：录制包清 recorded 快照，对比包清空序列 */
function clearNavArray(): void {
  // 预览中的实例如果属于被清空的数组，清完直接回实时（避免横幅停在 –/0）
  const previewWasInTarget: boolean = navSource.value === 'record'
    ? previewUid.value !== null && previewInst.value?.recorded !== false
    : !!previewUid.value && compareUids.value.includes(previewUid.value)
  if (navSource.value === 'record') {
    for (const g of (props.groups as any[]) || []) {
      for (const p of (g?.packets || [])) {
        if (!Array.isArray(p.recordings)) continue
        p.recordings = p.recordings.filter((r: any) => r.recorded === false)
      }
    }
    recordBaselineUid.value = ''
    emit('save-all')
  } else {
    compareUids.value = []
    compareBaselineUid.value = ''
    compareDiffOn.value = false
    syncCmpPairAvailability()
  }
  arrayMenuVisible.value = false
  if (previewWasInTarget) { void gotoLive(); return }
  // 实例因容量淘汰/包被删而不存在时也回实时
  if (previewUid.value && !findInstanceByUid(props.groups as any[], previewUid.value)) { void gotoLive(); return }
  void applyCompareDiff(props.activePacket)
}

/** 导航：pos≥0 时相邻移动；当前实例不在数组里时「下一个」→ 第一个、「上一个」→ 最后一个 */
function navGoto(dir: 1 | -1): void {
  const entries: any[] = navEntries.value
  if (!entries.length) return
  let target: number = navPos.value + dir
  if (navPos.value < 0) target = dir > 0 ? 0 : entries.length - 1
  target = Math.max(0, Math.min(entries.length - 1, target))
  const uid: string = String(entries[target]?.uid || '')
  if (uid && uid !== currentViewedUid.value) void gotoInstance(uid)
}

/** 点计数：预览中 → 回实时；实时 → 看当前数组最后一个实例 */
function onNavCounterClick(): void {
  if (isViewingHistory.value) { void gotoLive(); return }
  const entries: any[] = navEntries.value
  if (entries.length) void gotoInstance(String(entries[entries.length - 1].uid))
}

/** 根点击：收起编辑器右键菜单、对比显示模式下拉与数组下拉 */
function onRootClick(): void {
  editorCtx.show = false
  cmpModeMenuVisible.value = false
  arrayMenuVisible.value = false
}

/** 显示对比显示模式下拉菜单（分屏切换按钮左侧的图标按钮） */
function showCmpModeMenu(e: any): void {
  const rect: DOMRect = e.currentTarget.getBoundingClientRect()
  cmpModeMenuPos.top = rect.bottom + 5
  cmpModeMenuPos.left = rect.left
  cmpModeMenuVisible.value = !cmpModeMenuVisible.value
}

/** 选中并排项：对比序列不足两个包时置灰不响应；否则切模式（必要时自动进入分屏） */
function pickCmpPairMode(mode: 'req' | 'res'): void {
  if (!compareDiffToggleReady.value) return
  cmpModeMenuVisible.value = false
  setCmpPairMode(mode)
}

/** 设置对比显示模式 */
function setCmpPairMode(mode: 'single' | 'req' | 'res'): void {
  if (cmpPairMode.value === mode) return
  cmpPairMode.value = mode
  if (mode === 'single') {
    destroyCmpPairEditors()
    return
  }
  // 并排模式必须建立在分屏布局上（未分屏时自动进入分屏）
  if (!isSplitView.value) toggleSplitView()
  cmpPairPos.value = 0
  void applyCmpPair()
}

/** 对比序列不足两个包时自动退出并排模式（删包/清空后调用） */
function syncCmpPairAvailability(): void {
  if (cmpPairMode.value !== 'single' && cmpPairEntries.value.length < 2) {
    cmpPairMode.value = 'single'
    destroyCmpPairEditors()
  }
}

/** 首次进入并排模式时创建两个只读 CodeMirror（v-if DOM 就绪后） */
async function ensureCmpPairEditors(): Promise<void> {
  if (cmpLeftApi && cmpRightApi) return
  await nextTick()
  if (!cmpLeftTextarea.value || !cmpRightTextarea.value) return
  if (!cmpLeftApi) {
    cmpLeftApi = _useHttpEditor(cmpLeftTextarea, { lineWrapping: true, readonly: true, editMenu: false })
    await cmpLeftApi.createEditor()
  }
  if (!cmpRightApi) {
    cmpRightApi = _useHttpEditor(cmpRightTextarea, { lineWrapping: true, readonly: true, editMenu: false })
    await cmpRightApi.createEditor()
  }
}

/** 退出并排模式时销毁两个并排编辑器（v-if 已移除 DOM，实例必须一并释放） */
function destroyCmpPairEditors(): void {
  try { cmpLeftApi?.destroyEditor?.() } catch { /* ignore */ }
  try { cmpRightApi?.destroyEditor?.() } catch { /* ignore */ }
  cmpLeftApi = null
  cmpRightApi = null
}

/** 滑动窗口导航：上一个 / 下一个（越界自动收敛到有效范围） */
function cmpPairGoto(pos: number): void {
  const target: number = Math.max(0, Math.min(cmpPairMaxPos.value, pos))
  if (target === cmpPairPos.value) return
  cmpPairPos.value = target
  void applyCmpPair()
}

/**
 * 装载并排两栏：取序列 [pos, pos+1] 两个包同一侧的明文，
 * 双向差异高亮（左栏标「左相对右」的差异，右栏标「右相对左」的差异）。
 */
async function applyCmpPair(): Promise<void> {
  if (cmpPairMode.value === 'single') return
  const entries: any[] = cmpPairEntries.value
  if (entries.length < 2) { syncCmpPairAvailability(); return }
  const seq: number = ++cmpPairSeq
  await ensureCmpPairEditors()
  if (seq !== cmpPairSeq) return
  const pos: number = Math.min(cmpPairPos.value, cmpPairMaxPos.value)
  const side: 'request' | 'response' = cmpPairMode.value === 'req' ? 'request' : 'response'
  // 并排显示的是**发送实例的快照**（同一数据包重发多次也各占一格，2026-10-28）
  const [leftText, rightText]: string[] = await Promise.all([
    entrySideText(entries[pos], side),
    entrySideText(entries[pos + 1], side),
  ])
  if (seq !== cmpPairSeq || cmpPairMode.value === 'single') return
  cmpLeftApi?.setValue(leftText || '')
  cmpRightApi?.setValue(rightText || '')
  await nextTick()
  if (seq !== cmpPairSeq || cmpPairMode.value === 'single') return
  markPairSide(cmpLeftApi, rightText, leftText)
  markPairSide(cmpRightApi, leftText, rightText)
  cmpLeftApi?.getEditor()?.refresh()
  cmpRightApi?.getEditor()?.refresh()
}

/** 并排单栏标记：myText 是该栏编辑器内容，otherText 是对面栏内容（互相为对比基准） */
function markPairSide(api: any, myText: string, otherText: string): void {
  const cm: any = api?.getEditor?.()
  if (!cm) return
  const marks: any[] = []
  const myNorm: string = normalizePacketText(myText || '')
  const otherNorm: string = normalizePacketText(otherText || '')
  if (!myNorm || !otherNorm || myNorm === otherNorm) return
  if (myNorm.length > DIFF_MAX_CHARS || otherNorm.length > DIFF_MAX_CHARS) return
  const ranges: Array<{ start: number; end: number }> = computeDiffRanges(otherNorm, myNorm)
  const run = (): void => {
    for (const range of ranges) {
      try {
        marks.push(cm.markText(
          cm.posFromIndex(range.start), cm.posFromIndex(range.end),
          { className: 'replay-cmp-diff-hl' },
        ))
      } catch { /* ignore */ }
    }
  }
  try {
    if (typeof cm.operation === 'function') cm.operation(run)
    else run()
  } catch { run() }
}

/** 右键「发送到重放模块」：复制当前数据包（父组件完成真正的复制与选中） */
function sendToReplayModule(): void {
  // 历史预览中复制的是**当前看到的那条快照**；实时状态复制编辑器里的最新内容（2026-10-26）
  if (isViewingHistory.value) {
    const rec: any = currentRecord.value
    const pkt: any = props.activePacket
    emit('duplicate-packet', {
      name: `${pkt?.name || t('Replay.New.Request')} ${t('Replay.Label.Copy')}`,
      packetType: 'http',
      requestText: rec?.requestB64 || rec?.requestText || '',
      responseText: rec?.responseB64 || rec?.responseText || '',
      targetHost: pkt?.targetHost || '',
      isHttps: !!pkt?.isHttps,
      method: pkt?.method || 'GET',
    })
    return
  }
  // 实时状态：先把编辑器里的未保存修改同步回 pkt，副本才是"眼睛看到的"内容
  syncEditorToPacket(props.activePacketId)
  emit('duplicate-packet')
}


// ── 编辑器初始化与同步 ──

/**
 * 初始化指定包的 CodeMirror 编辑器实例
 * BUG-3 修复关键点：
 *   - 无论是否首次创建，都必须强制调用 setValue 写入最新文本。
 *   - 原因：首次渲染时 textarea 处于 v-show=false 隐藏状态，
 *     CodeMirror 初始化时读不到内容，导致切换后编辑器显示空白。
 */
async function initEditorForPacket(IdeTraffic: string | number): Promise<void> {
  const pkt: any = props.activePacket;
  if (!pkt || pkt.IdeTraffic !== IdeTraffic) return;

  // 请求编辑器初始化
  const reqTa: any = reqTextareaEls.value[IdeTraffic];
  if (reqTa) {
    if (!reqEditors[IdeTraffic]) {
      // 传入当前的 textarea 引用
      const ed: any = _useHttpEditor(ref(reqTa), { lineWrapping: true, editMenu: false });
      await ed.createEditor();
      reqEditors[IdeTraffic] = ed;
    }
  }

  // 响应编辑器初始化
  const resTa: any = resTextareaEls.value[IdeTraffic];
  if (resTa) {
    if (!resEditors[IdeTraffic]) {
      const ed: any = _useHttpEditor(ref(resTa), { lineWrapping: true, readonly: true, editMenu: false });
      await ed.createEditor();
      resEditors[IdeTraffic] = ed;
    }
  }
}

// 用户选择文件后，读取为 Uint8Array 插入到光标位置
async function insertFileAtCursor(): Promise<void> {
  if (isViewingHistory.value) return // 历史预览只读
  const input: HTMLInputElement = document.createElement('input')
  input.type = 'file'
  input.onchange = async (e: any) => {
    const file: File = e.target.files[0]
    if (!file) return

    const buffer: ArrayBuffer = await file.arrayBuffer()
    const insertBytes: Uint8Array = new Uint8Array(buffer)

    await insertBytesAtCursor((props as any).activePacket, insertBytes)
  }
  input.click()
}

// 1. 文本转字节（保留原始二进制，不做 UTF 编码）
function textToBytes(text: string): Uint8Array {
  const arr: Uint8Array = new Uint8Array(text.length)
  for (let i: number = 0; i < text.length; i++) {
    arr[i] = text.charCodeAt(i) & 0xff  // 只取低8位，保留二进制
  }
  return arr
}

// 2. 字节转文本（用于编辑器展示）
function bytesToText(bytes: Uint8Array): string {
  return Array.from(bytes).map((b: number) => String.fromCharCode(b)).join('')
}

/**
 * 在光标处插入一段原始字节（2026-12-27 改为直接操作真实字节）。
 * 旧实现把编辑器文本 `charCodeAt & 0xff` 成字节再拼接：当前视图若是 UTF-8/GBK（字符 > 0xFF），
 * 没被文件碰到的中文也会被改坏；且只把包标成二进制，底部编码胶囊仍显示装载时记下的 Latin1/UTF-8。
 * 现在：字节 = rawBytes[:光标字节偏移] + 文件字节 + rawBytes[光标字节偏移:]，
 * 视图编码同步切到「二进制」（1 字节 = 1 字符，任意字节无损），编辑器按新编码重新渲染。
 */
async function insertBytesAtCursor(pkt: any, insertBytes: Uint8Array): Promise<void> {
  const cm: any = reqEditorApi?.getEditor()
  if (!cm || !pkt) return
  await flushRequestEdits()

  // 当前真实字节（没有就按当前视图编码把编辑器内容编成字节）
  let bytes: Uint8Array = pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0
      ? pkt.rawBytes
      : await encodeWholeRequestText(pkt, cm.getValue() || '')
  // 光标 → 字节偏移：编辑器行号 = 字节行号，行内前缀按当前视图编码后的长度即行内偏移
  const cursor: any = cm.getCursor()
  const editorLines: string[] = (cm.getValue() || '').split('\n')
  const line: number = Math.min(Math.max(0, cursor.line), editorLines.length - 1)
  const enc = encodeReqViewLines(pkt, [editorLines[line].slice(0, Math.max(0, cursor.ch))])
  const prefixBytes: (Uint8Array | null)[] = enc instanceof Promise ? await enc : enc
  const byteOffset: number = cursorToByteOffset(bytes, line, cursor.ch, editorLines[line], () => prefixBytes[0] || new Uint8Array(0))
  const off: number = byteOffset >= 0 ? byteOffset : bytes.length

  const newBytes: Uint8Array = new Uint8Array(bytes.length + insertBytes.length)
  newBytes.set(bytes.subarray(0, off), 0)
  newBytes.set(insertBytes, off)
  newBytes.set(bytes.subarray(off), off + insertBytes.length)
  pkt.rawBytes = newBytes

  // 插入的是原始文件字节 ⇒ 之后整包按字节透明（latin1）显示与回写；胶囊同步显示「二进制」
  pkt.requestCharset = CHARSET_BINARY
  pkt.requestBinary = true
  pkt.requestCharsetUsed = ''
  pkt.requestHexBytes = null
  reqDecodeCache = null
  reqEditorDirty.set(pkt, false)
  reqViewTextOf.set(pkt, viewLatin1Text(newBytes))

  if (!reqHexMode.value) {
    reqEditorApi.setValue(viewLatin1Text(newBytes))
    // 光标落到插入内容之后（latin1 视图：字符索引 = 字节偏移 - 之前被归一掉的 CR 个数）
    try { cm.setCursor(cm.posFromIndex(byteOffsetToLatin1Index(newBytes, off + insertBytes.length))) } catch { /* 定位失败保持原光标 */ }
    reqEditorApi.getEditor()?.focus()
  }
  // 历史实例/对比用的明文口径：视图文本（latin1）
  pkt.requestText = viewLatin1Text(newBytes)
}

/** 将编辑器当前内容同步回内存中的 packet 对象（保存前必须调用） */
function syncEditorToPacket(IdeTraffic: string | number): void {
  // 历史预览中编辑器里是**快照内容**，绝不能回写实时包（否则预览会覆盖正在编辑的报文）
  if (isViewingHistory.value) return
  // 关键：优先从映射表里取对应的编辑器，而不是只靠全局变量
  const ed: any = reqEditors[IdeTraffic] || reqEditorApi;
  const pkt: any = props.activePacket;

  if (!pkt || !ed) return;

  // Hex 编辑只立即回写了 bytes；切包/保存时才做一次 latin1 文本回写
  if (pkt.responseHexBytes) {
    pkt.responseText = bytesToLatin1(pkt.responseHexBytes)
    pkt.responseHexBytes = null
  }
  if (pkt.requestHexBytes) {
    pkt.rawBytes = pkt.requestHexBytes
    pkt.requestText = bytesToLatin1(pkt.requestHexBytes)
    pkt.requestHexBytes = null
    reqEditorDirty.set(pkt, false)
    normalizeStoredRequestText(pkt)
    return
  }

  // 2026-12-27「字节为真」：活动编辑器的每次改动都在 change 回调里即时回写了 rawBytes
  // （见 onRequestEditorChange），这里不必再 getValue() 重建 20MB 字节。
  // 只有需要主进程编码的视图（GBK 等）仍在异步回写中时才标记为脏：等它自己写完，发送前会 flush。
  if (ed === reqEditorApi) {
    normalizeStoredRequestText(pkt)
    return
  }

  const currentText: string = ed.getValue();
  pkt.requestText = currentText || '';
  // 补偿字节（二进制包走字节保真重建：编辑器文本是 latin1 透明口径，不能按 UTF-8 编码）
  pkt.rawBytes = pkt.requestBinary
    ? reconstructPacketBytes(pkt.rawBytes || new Uint8Array(0), pkt.requestText)
    : new TextEncoder().encode(pkt.requestText);
  reqEditorDirty.set(pkt, false)
  normalizeStoredRequestText(pkt)
}

/**
 * 把 requestText 归一到可安全落盘的口径（2026-12-27）。
 * 内存里 requestText 有两种形态：字节 base64（发送后 / 装载后）或 当前视图明文（编辑后）。
 * 二进制包、或视图里有替换符（按错误编码查看过的有损视图）的明文一旦落盘，重启后没有 rawBytes，
 * 会被当成 UTF-8 文本重新编码 ⇒ 字节损坏。这两种情况统一改存字节 base64（与发送后的口径一致）。
 */
function normalizeStoredRequestText(pkt: any): void {
  const bytes: any = pkt?.rawBytes
  if (!(bytes instanceof Uint8Array) || bytes.length === 0) return
  const cur: string = String(pkt.requestText || '')
  if (looksLikeB64(cur)) return
  if (pkt.requestBinary || cur.includes('\uFFFD')) pkt.requestText = uint8ArrayToBase64(bytes)
}

/**
 * 保存编辑器光标位置和滚动偏移到缓存【BUG-4修复】
 * @param {string} id - 数据包 IdeTraffic
 */
function saveEditorState(id: string | number): void {
  const req: any = reqEditors[id]?.getEditor?.()
  const res: any = resEditors[id]?.getEditor?.()
  editorStateMap[id] = {
    req: req ? { cursor: req.getCursor(), scroll: req.getScrollInfo() } : null,
    res: res ? { cursor: res.getCursor(), scroll: res.getScrollInfo() } : null
  }
}

/**
 * 从缓存恢复编辑器光标位置和滚动偏移【BUG-4修复】
 * @param {string} id - 数据包 IdeTraffic
 */
function restoreEditorState(id: string | number): void {
  const state: any = editorStateMap[id]
  if (!state) return
  nextTick(() => {
    const req: any = reqEditors[id]?.getEditor?.()
    if (req && state.req) { req.setCursor(state.req.cursor); req.scrollTo(state.req.scroll.left, state.req.scroll.top) }
    const res: any = resEditors[id]?.getEditor?.()
    if (res && state.res) { res.setCursor(state.res.cursor); res.scrollTo(state.res.scroll.left, state.res.scroll.top) }
  })
}

// ── 标签页跳转与 Hex 模式切换 ──

/** 切换 request/response 标签页，切换后强制刷入编辑器内容并刷新布局 */
function setTab(tab: string): void {
  activeTab.value = tab
  if (props.activePacket) {
    nextTick(async () => {
      if (tab === 'request' && !reqHexMode.value) {
        // 历史预览必须重载快照；实时模式下编辑器已持有当前报文时不要再 setValue，
        // 否则会把自动对比的 TextMarker 一起清掉（2026-10-26）。
        if (isViewingHistory.value || !(reqEditorApi?.getValue?.() || '')) {
          await reloadSideForState('request')
          void applyCompareDiff() // 重载会清掉 TextMarker，对比包高亮按当前对比对象重算
        }
        reqEditorApi?.getEditor()?.refresh()
      } else if (tab === 'response' && !resHexMode.value) {
        if (isViewingHistory.value || !(resEditorApi?.getValue?.() || '')) {
          await reloadSideForState('response')
          void applyCompareDiff() // 同上：重载后重算对比包高亮
        }
        resEditorApi?.getEditor()?.refresh()
        setTimeout(() => resEditorApi?.getEditor()?.refresh(), 50)
      }
    })
  }
  refreshRenderOnTabSwitch(tab)
}

/**
 * 单 Tab 模式下切换 Hex 模式【BUG-1修复】
 * 修复原因：原来切换前未同步编辑器内容，导致 requestText 未更新
 * 2026-12-27：进入 Hex 前 requestText 统一成「字节 base64」—— HexEditor 以 requestText 为数据源
 * （base64 > hex > latin1 嗅探），直接喂字节 base64 才能保证非 ASCII 的文本包 / 有损视图也能看到真实字节
 * （旧实现喂的是视图明文，中文字符被 `charCodeAt & 0xff` 后 Hex 里显示的是错的）。
 */
async function toggleHex(): Promise<void> {
  if (isViewingHistory.value) { void gotoLive(); return }
  // 关键：切换前先将编辑器最新内容保存到 packet 内存对象
  await flushRequestEdits()
  syncEditorToPacket((props as any).activePacketId)
  await prepareRequestBytesForHex()
  if ((activeTab as any).value === 'request') {
    (reqHexMode as any).value = !(reqHexMode as any).value
    syncHexOff('request')
  } else {
    (resHexMode as any).value = !(resHexMode as any).value
    syncHexOff('response')
  }
  // 开启 Hex 时关闭同侧渲染
  if ((activeTab as any).value === 'request') (reqRenderMode as any).value = false
  else (resRenderMode as any).value = false
}

/** 进入 Hex 视图前：保证 rawBytes 存在，并把 requestText 换成字节 base64（HexEditor 的数据源） */
async function prepareRequestBytesForHex(): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt) return
  if (!(pkt.rawBytes instanceof Uint8Array) || pkt.rawBytes.length === 0) {
    pkt.rawBytes = await encodeWholeRequestText(pkt, reqEditorApi?.getValue?.() || '')
  }
  if (reqHexMode.value) return // 正在退出 Hex：requestText 由 HexEditor 回写的 latin1 明文为准
  pkt.requestHexBytes = null
  pkt.requestText = uint8ArrayToBase64(pkt.rawBytes)
}

/**
 * 分屏模式下同时切换两侧 Hex 模式【BUG-2修复】
 * @param {string} side - 触发方向：'request' 或 'response'
 */
async function toggleBothHex(side: string): Promise<void> {
  if (isViewingHistory.value) { void gotoLive(); return }
  await flushRequestEdits()
  syncEditorToPacket((props as any).activePacketId)
  await prepareRequestBytesForHex()
  const newState: boolean = side === 'request' ? !(reqHexMode as any).value : !(resHexMode as any).value
  reqHexMode.value = newState
  resHexMode.value = newState
  if (!newState) {
    syncHexOff('request')
    syncHexOff('response')
  }
  if (side === 'request') (reqRenderMode as any).value = false
  else (resRenderMode as any).value = false
}

/**
 * 退出 Hex 模式时，将 HexEditor 的内容同步回对应的 CodeMirror 编辑器。
 * 2026-12-27：请求侧不再拿 requestText（HexEditor 回写的 latin1 明文）去 setReqEditor ——
 * 那会被当成"新传入的明文"按当前视图编码整体编码。现在直接以 rawBytes 为准按当前编码渲染。
 */
async function syncHexOff(type: string): Promise<void> {
  if (type === 'request' && !(reqHexMode as any).value && (props as any).activePacket) {
    const pkt: any = props.activePacket
    pkt.requestHexBytes = null
    await renderRequestView()
    reqEditorApi?.updateHeight?.()
    void applyCompareDiff() // 退出 Hex 会重灌编辑器内容，对比包高亮需重算
  }
  if (type === 'response' && !(resHexMode as any).value && (props as any).activePacket) {
    const pkt: any = props.activePacket
    if (pkt.responseHexBytes) {
      pkt.responseText = bytesToLatin1(pkt.responseHexBytes)
      pkt.responseHexBytes = null
    }
    nextTick(async () => {
      await setResEditor(pkt.responseText || '')
      resEditorApi?.updateHeight?.()
      void applyCompareDiff() // 同上
    })
  }
}

/**
 * 单字节 Hex 修改：只改对应字节，不再复制 20MB 数组。
 * 没有完整 rawBytes 时（例如响应侧未缓存）忽略 patch，250ms 后的 text change 会兜底。
 */
function onReqHexPatch(patch: { offset: number; value: number }): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  const bytes = pkt.rawBytes
  if (bytes && patch.offset >= 0 && patch.offset < bytes.length) {
    bytes[patch.offset] = patch.value
    pkt.requestBinary = true
    pkt.requestHexBytes = bytes
    reqEditorDirty.set(pkt, true)
  }
}
function onResHexPatch(patch: { offset: number; value: number }): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  const bytes = pkt.rawResponseBytes
  if (bytes && patch.offset >= 0 && patch.offset < bytes.length) {
    bytes[patch.offset] = patch.value
    pkt.responseBinary = true
    pkt.responseHexBytes = bytes
  }
}

/**
 * HexEditor 请求内容变更回调，同步更新内存对象。
 * bytes-change：立即拿到完整字节（发送/字节闭环），不做 20MB 文本转换；
 * change：250ms 防抖后的文本，供保存/切回普通视图。
 */
function onReqHexBytes(bytes: Uint8Array): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  pkt.rawBytes = bytes
  pkt.requestBinary = true
  pkt.requestHexBytes = bytes
  reqEditorDirty.set(pkt, true)
}
function onResHexBytes(bytes: Uint8Array): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  pkt.rawResponseBytes = bytes
  pkt.responseBinary = true
  pkt.responseHexBytes = bytes
}

function onReqHexChange(v: string): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  pkt.requestText = v
  pkt.requestBinary = true
  pkt.requestHexBytes = null
  // rawBytes 已由 bytes-change 立即写入；这里不要再用 20MB 文本重复转换
}
/** HexEditor 响应内容变更回调，同步更新内存对象（同上：标记字节透明） */
function onResHexChange(v: string): void {
  const pkt: any = props.activePacket
  if (!pkt) return
  pkt.responseText = v
  pkt.responseBinary = true
  pkt.responseHexBytes = null
}

// ── 请求类型转换逻辑 ──

/**
 * 递归构建 XML 字符串，支持嵌套对象和数组
 * @param {Object} obj - 源数据对象
 * @param {string} rootName - XML 根标签名
 */
function buildXML(obj: any, rootName: string = 'root'): string {
  const xml: string = '<?xml version="1.0" encoding="UTF-8"?>\n'
  function serialize(data: any, tagName: string): string {
    if (Array.isArray(data)) return data.map((item: any) => serialize(item, tagName)).join('')
    if (typeof data === 'object' && data !== null) {
      let children: string = ''
      for (let key in data) children += serialize(data[key], key)
      return `<${tagName}>${children}</${tagName}>`
    }
    const safe: string = String(data).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;')
    return `<${tagName}>${safe}</${tagName}>`
  }
  let content: string = ''
  for (let key in obj) content += serialize(obj[key], key)
  return xml + `<${rootName}>\n  ${content}\n</${rootName}>`
}

/**
 * 智能 Body 解析器：自动识别 XML / JSON / Multipart / URLEncoded 格式并转为 JS 对象
 * 用于请求类型切换时跨格式解析原始 Body 内容
 */
function _smartParseBody(body: string): any {
  const t: string = body.trim()
  if (!t) return {}

  // 1. XML 嗅探（含嵌套 JSON 二次解析）
  if (t.startsWith('<?xml') || t.startsWith('<root')) {
    try {
      const parser: DOMParser = new DOMParser()
      const xmlDoc: Document = parser.parseFromString(t, 'text/xml')
      function xmlToObj(node: any): any {
        if (node.nodeType === 3) return node.nodeValue
        let obj: any = {}
        if (node.hasChildNodes()) {
          for (let i: number = 0; i < node.childNodes.length; i++) {
            const child: any = node.childNodes[i]
            if (child.nodeType === 3 && child.nodeValue.trim() === '') continue
            const res: any = xmlToObj(child)
            if (obj[child.nodeName]) {
              if (!Array.isArray(obj[child.nodeName])) obj[child.nodeName] = [obj[child.nodeName]]
              obj[child.nodeName].push(res)
            } else { obj[child.nodeName] = res }
          }
        }
        return Object.keys(obj).length === 1 && obj['#text'] !== undefined ? obj['#text'] : obj
      }
      const root: any   = xmlDoc.getElementsByTagName('root')[0] || xmlDoc.documentElement
      const result: any = xmlToObj(root)
      for (let k in result) {
        if (typeof result[k] === 'string' && (result[k].startsWith('{') || result[k].startsWith('['))) {
          try { result[k] = JSON.parse(result[k]) } catch(e) {}
        }
      }
      return result
    } catch (e: any) { console.error('XML Parse Error', e) }
  }

  // 2. JSON 嗅探
  if ((t.startsWith('{') && t.endsWith('}')) || (t.startsWith('[') && t.endsWith(']'))) {
    try { return JSON.parse(t) } catch (e: any) {}
  }

  // 3. Multipart 解析
  if (t.includes('------WebKitFormBoundary')) {
    const obj: any       = {}
    const firstLine: string = t.split('\n')[0].trim()
    const boundary: string  = firstLine.startsWith('--') ? firstLine.substring(2) : firstLine
    if (boundary) {
      t.split('--' + boundary).forEach((part: string) => {
        const nameMatch: RegExpMatchArray | null = part.match(/name="([^"]+)"/i)
        if (nameMatch) {
          const name: string         = nameMatch[1]
          const contentParts: string[] = part.split(/\r?\n\r?\n/)
          if (contentParts.length > 1) {
            let val: string = contentParts.slice(1).join('\r\n').trim().replace(/--$/, '').trim()
            if ((val.startsWith('{') && val.endsWith('}')) || (val.startsWith('[') && val.endsWith(']'))) {
              try { obj[name] = JSON.parse(val) } catch (e: any) { obj[name] = val }
            } else { obj[name] = val }
          }
        }
      })
      if (Object.keys(obj).length > 0) return obj
    }
  }

  // 4. URL 编码表单嗅探（最后兜底）
  if (t.includes('=') && !t.startsWith('<')) {
    const obj: any = {}
    new URLSearchParams(t).forEach((v: string, k: string) => {
      if ((v.startsWith('{') && v.endsWith('}')) || (v.startsWith('[') && v.endsWith(']'))) {
        try { obj[k] = JSON.parse(v) } catch (e: any) { obj[k] = v }
      } else { obj[k] = v }
    })
    return obj
  }

  // 无法识别格式，原样返回
  return { raw: t }
}

/**
 * 请求类型切换核心转换函数
 * 当用户选择不同的 requestType 时调用，将 Body 转为目标格式，并更新 Content-Type / Content-Length
 */
async function onTypeChange(): Promise<void> {
  const pkt: any = props.activePacket; if (!pkt) return

  const editorId: any = props.activePacketId

  // 编辑器里才是**解码后的明文**；pkt.requestText 在发送后是 base64（内存统一口径）。
  // 旧实现直接拿 pkt.requestText 做 Body 解析，会把 base64 当成报文再写回编辑器。
  const text: string              = currentRequestPlainText()
  pkt.requestText = text
  let { header, body, sep }: any = splitRequest(text)

  // Raw 模式不做格式转换，直接返回
  if (pkt.requestType === 'raw') {
    const res: string = header + sep + body
    pkt.requestText = res
    await nextTick()
    reqEditors[editorId]?.setValue(res)
    return
  }

  const data: any       = _smartParseBody(body)
  const isFallback: boolean = Object.keys(data).length === 1 && data.raw !== undefined

  let newBody: string = ''
  let newCT: string   = ''

  switch (pkt.requestType) {
    case 'json':
      newCT   = 'application/json'
      newBody = isFallback ? data.raw : JSON.stringify(data, null, 2)
      break
    case 'form':
      newCT = 'application/x-www-form-urlencoded'
      if (isFallback) {
        newBody = data.raw
      } else {
        newBody = Object.entries(data).map(([k, v]: any) => {
          const val: any = (typeof v === 'object' && v !== null) ? JSON.stringify(v) : v
          return `${encodeURIComponent(k)}=${encodeURIComponent(val)}`
        }).join('&')
      }
      break
    case 'xml':
      newCT   = 'application/xml'
      newBody = isFallback ? data.raw : buildXML(data)
      break
    case 'multipart': {
      const boundary: string = '----WebKitFormBoundary' + Math.random().toString(36).slice(2, 12)
      newCT          = `multipart/form-data; boundary=${boundary}`
      const parts: any = isFallback ? [['data', data.raw]] : Object.entries(data)
      newBody = parts.map(([k, v]: any) => {
        const val: any = (typeof v === 'object' && v !== null) ? JSON.stringify(v) : v
        return `--${boundary}\r\nContent-Disposition: form-data; name="${k}"\r\n\r\n${val}`
      }).join('\r\n') + `\r\n--${boundary}--`
      break
    }
  }

  // 更新 Content-Type Header
  header = updateHeader(header, newCT)
  // 更新 Content-Length（按 UTF-8 字节数计算）
  const len: number = new TextEncoder().encode(newBody).length
  if (header.match(/Content-Length:\s*\d+/i)) {
    header = header.replace(/Content-Length:\s*\d+/i, `Content-Length: ${len}`)
  } else {
    header = header.trim() + `\r\nContent-Length: ${len}\r\n`
  }

  const finalResult: string = header + sep + newBody

  await nextTick()
  //刷新请求页面内容（2026-12-27：走 writeRequestViewText —— 先把差异回写成真实字节，再写编辑器）
  const ed: any = reqEditors[editorId]
  if (ed) { ed.setValue(finalResult); setTimeout(() => ed.refresh?.(), 50) }

  writeRequestViewText(finalResult)
  nextTick(() => {
    reqEditorApi?.getEditor()?.refresh()
  })

  //刷新响应内容页面（responseText 可能是 base64，必须走 setResEditor 解码）
  if (!resHexMode.value) await setResEditor((props as any).activePacket.responseText || '')
  nextTick(() => {
    resEditorApi?.getEditor()?.refresh()
    // 双重保险：部分情况下单次 refresh 不够
    setTimeout(() => {
      resEditorApi?.getEditor()?.refresh()
    }, 50)
  })
}


/** 替换或追加 Header 中的 Content-Type 行 */
function updateHeader(header: string, contentType: string): string {
  let lines: string[] = header.split(/\r?\n/)
  lines = lines.filter((l: string) => !l.toLowerCase().startsWith('content-type'))
  lines.push(`Content-Type: ${contentType}`)
  return lines.join('\r\n')
}

/** 将 HTTP 原始文本按双空行分割为 header 和 body 两部分 */
function splitRequest(text: string): any {
  const sep: string | null = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null)
  if (!sep) return { header: '', body: text, sep: '\r\n\r\n' }
  const idx: number = text.indexOf(sep)
  return { header: text.slice(0, idx), body: text.slice(idx + sep.length), sep }
}

/**
 * 切换 HTTPS / HTTP 协议【BUG-6修复】
 * 状态由此函数统一翻转管理
 */
function toggleHttps(): void {
  const pkt: any = props.activePacket
  if (!pkt) return

  pkt.isHttps = !pkt.isHttps

  // 1. 处理 targetHost
  let host: string = pkt.targetHost || ''
  const match: RegExpMatchArray | null = host.match(/^([^:]+)(?::(\d+))?$/)
  if (match) {
    const hostname: string = match[1]
    const port: string = match[2]
    if (!port || port === '80' || port === '443') {
      pkt.targetHost = `${hostname}:${pkt.isHttps ? 443 : 80}`
      // 2026-12-28：活跃包的连接地址标签（connHost）是 resolvePacketTarget 的第一优先级来源，
      // 必须跟着按钮状态同步 —— 否则按钮把 isHttps 翻成 false（默认 80）后，connHost 仍带着
      // 旧的 443 端口，复用连接会算出 hostKey "host:443:http" 与另一个包不一致，或连到 443 发 http。
      if (connHost.value) {
        const hp = parseHostPort(connHost.value)
        if (hp && (!hp.port || hp.port === 80 || hp.port === 443)) {
          connHost.value = `${hp.host}:${pkt.isHttps ? 443 : 80}`
        }
      }
    }
  }

  // 2. 处理 requestText 中的绝对 URL
  //    不能直接读 pkt.requestText：发送后它是 base64，正则匹配不到实际请求行，
  //    随后还会把 base64 写回编辑器（见 currentRequestPlainText 注释）。
  const plain: string = currentRequestPlainText()
  if (plain) {
    const text: string = plain.replace(
        /^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(https?):\/\//i,
        (_: any, method: string) => `${method} ${pkt.isHttps ? 'https' : 'http'}://`
    )
    // 2026-12-27：差异（scheme 改写）回写成真实字节后再写编辑器（只重编码改动的请求行）
    if (text !== plain) writeRequestViewText(text)
  }

  saveCurrentPacket()
}

// ── 编辑器右键菜单 ──

/**
 * 显示编辑器右键菜单
 * BUG-8 修复：打开时检测当前 Body 是否为已格式化的 JSON
 */
function showEditorCtxMenu(e: MouseEvent, type: string): void {
  emit('close-all-menus')
  const ed: any = type === 'request' ? reqEditorApi : resEditorApi
  // 2026-12-17：已有选区保留（编码/解码/剪切/复制都作用于它）；无选区才把光标移到右键处
  preparePacketContextMenu(ed?.getEditor?.(), e)
  let isFormatted: boolean = false
  if (ed) {
    const { body }: any = splitRequest(ed.getValue() || '')
    try {
      JSON.parse(body.trim())
      isFormatted = body.trim().includes('\n')
    } catch {}
  }
  Object.assign(editorCtx, { show: true, x: (e as MouseEvent).clientX, y: (e as MouseEvent).clientY, type, isFormatted })
}

/**
 * 格式化或还原 JSON Body【BUG-8修复】
 */
function formatBodyJSON(): void {
  if (isViewingHistory.value) return // 历史预览只读，不回写实时报文（2026-10-26）
  const pkt: any = props.activePacket; if (!pkt) return
  const isReq: boolean = editorCtx.type === 'request'
  const ed: any = isReq ? reqEditorApi : resEditorApi  // ← 改这里
  if (!ed) { console.warn('[Replay] 编辑器实例未找到'); return }


  const text: string   = ed.getValue() || ''
  if (!text.trim()) return
  const sepStr: string | null = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null)

  if (!sepStr) {
    // 无分隔符：尝试对整体进行格式化/压缩
    try {
      const parsed: any = JSON.parse(text)
      const result: string = editorCtx.isFormatted ? JSON.stringify(parsed) : JSON.stringify(parsed, null, 2)
      writeFormattedText(isReq, ed, result)
      editorCtx.isFormatted = !editorCtx.isFormatted
    } catch { console.warn('[Replay] 不是有效 JSON') }
    return
  }

  // 有分隔符：只处理 Body 部分
  const firstSep: number = text.indexOf(sepStr)
  const header: string   = text.slice(0, firstSep)
  const body: string     = text.slice(firstSep + sepStr.length).trim()
  if (!body) { console.warn('[Replay] Body 为空，无需格式化'); return }

  try {
    const parsed: any    = JSON.parse(body)
    const formatted: string = editorCtx.isFormatted ? JSON.stringify(parsed) : JSON.stringify(parsed, null, 2)
    const newText: string   = header + sepStr + formatted
    writeFormattedText(isReq, ed, newText)
    editorCtx.isFormatted = !editorCtx.isFormatted
  } catch (e: any) { console.warn('[Replay] Body 不是有效 JSON:', e.message) }
}

/**
 * 格式化类操作（JSON / XML）把结果写回编辑器。
 * 2026-12-27：请求侧必须走 writeRequestViewText（差异回写成真实字节），响应侧是只读展示、直接写。
 */
function writeFormattedText(isReq: boolean, ed: any, text: string): void {
  if (isReq) { writeRequestViewText(text); return }
  ed.setValue(text)
  const pkt: any = props.activePacket
  if (pkt) pkt.responseText = text
}

/**
 * 格式化 XML Body【BUG-7新增】
 */
function formatBodyXML(): void {
  if (isViewingHistory.value) return // 同 JSON 格式化：历史预览不写回实时报文
  const pkt: any = props.activePacket; if (!pkt) return
  const isReq: boolean = editorCtx.type === 'request'
  const ed: any = isReq ? reqEditorApi : resEditorApi  // ← 改这里
  if (!ed) return

  const text: string = ed.getValue() || ''
  if (!text.trim()) return

  const sepStr: string | null   = text.includes('\r\n\r\n') ? '\r\n\r\n' : (text.includes('\n\n') ? '\n\n' : null)
  const firstSep: number = sepStr ? text.indexOf(sepStr) : -1
  const header: string   = firstSep >= 0 ? text.slice(0, firstSep) : ''
  const body: string     = firstSep >= 0 ? text.slice(firstSep + (sepStr?.length || 0)).trim() : text.trim()
  if (!body) return

  try {
    const parser: DOMParser     = new DOMParser()
    const xmlDoc: Document      = parser.parseFromString(body, 'text/xml')
    if (xmlDoc.querySelector('parseerror')) { console.warn('[Replay] 无效 XML'); return }

    // 递归按缩进层级序列化 DOM 节点
    function serializeNode(node: any, indent: number): string {
      const pad: string = '  '.repeat(indent)
      if (node.nodeType === Node.TEXT_NODE) {
        const t: string = node.textContent.trim(); return t ? pad + t : ''
      }
      if (node.nodeType !== Node.ELEMENT_NODE) return ''
      const tag: string      = node.tagName
      const attrs: string    = Array.from(node.attributes).map((a: any) => ` ${a.name}="${a.value}"`).join('')
      const children: string[] = Array.from(node.childNodes).map((c: any) => serializeNode(c, indent + 1)).filter(Boolean)
      if (children.length === 0) return `${pad}<${tag}${attrs}/>`
      if (children.length === 1 && !children[0].includes('\n')) return `${pad}<${tag}${attrs}>${children[0].trim()}</${tag}>`
      return `${pad}<${tag}${attrs}>\n${children.join('\n')}\n${pad}</${tag}>`
    }

    const formatted: string = `<?xml version="1.0" encoding="UTF-8"?>\n` + serializeNode(xmlDoc.documentElement, 0)
    const newText: string   = firstSep >= 0 ? header + sepStr + formatted : formatted
    writeFormattedText(isReq, ed, newText)
  } catch (e: any) { console.warn('[Replay] XML 格式化失败:', e.message) }
}

// ── Ctrl+F 内容搜索 ──

/** 关闭搜索栏并清除所有高亮标记 */
function closeSearch(): void {
  searchBar.show = false; searchBar.query = ''; searchBar.results = []; searchBar.current = 0
  clearSearchMarkers()
}

/** 清除 CodeMirror 中所有搜索高亮 TextMarker */
function clearSearchMarkers(): void {
  searchBar.markers.forEach((m: any) => { try { m.clear() } catch {} })
  searchBar.markers = []
}

/** 获取当前激活的 CodeMirror 编辑器实例 */
function getActiveEditor(): any {
  return activeTab.value === 'request' ? reqEditors[props.activePacketId] : resEditors[props.activePacketId]
}

/** 在编辑器中执行文本搜索，高亮所有匹配项 */
function doSearch(): void {
  clearSearchMarkers()
  const q: string = searchBar.query; if (!q) { searchBar.results = []; return }
  const ed: any = getActiveEditor(); const cm: any = ed?.getEditor?.(); if (!cm) return
  const text: string = cm.getValue(); const lq: string = q.toLowerCase(); const lt: string = text.toLowerCase()
  const results: number[] = []; let pos: number = 0
  while (true) { const f: number = lt.indexOf(lq, pos); if (f === -1) break; results.push(f); pos = f + 1 }
  searchBar.results = results; searchBar.current = 0
  results.forEach((si: number, i: number) => {
    const from: any = cm.posFromIndex(si); const to: any = cm.posFromIndex(si + q.length)
    searchBar.markers.push(cm.markText(from, to, { className: i === 0 ? 'search-match-current' : 'search-match' }))
  })
  if (results.length) {
    const from: any = cm.posFromIndex(results[0]); const to: any = cm.posFromIndex(results[0] + q.length)
    cm.setSelection(from, to); cm.scrollIntoView({ from, to }, 100)
  }
}

/** 跳转到下一个搜索结果（循环） */
function searchNext(): void {
  if (!searchBar.results.length) return
  searchBar.current = (searchBar.current + 1) % searchBar.results.length; jumpTo(searchBar.current)
}

/** 跳转到上一个搜索结果（循环） */
function searchPrev(): void {
  if (!searchBar.results.length) return
  searchBar.current = (searchBar.current - 1 + searchBar.results.length) % searchBar.results.length; jumpTo(searchBar.current)
}

/** 跳转到指定索引的搜索结果，更新高亮并滚动到视图中 */
function jumpTo(idx: number): void {
  const ed: any = getActiveEditor(); const cm: any = ed?.getEditor?.(); if (!cm) return
  clearSearchMarkers()
  const q: string = searchBar.query
  searchBar.results.forEach((si: number, i: number) => {
    const from: any = cm.posFromIndex(si); const to: any = cm.posFromIndex(si + q.length)
    searchBar.markers.push(cm.markText(from, to, { className: i === idx ? 'search-match-current' : 'search-match' }))
  })
  if (searchBar.results[idx] !== undefined) {
    const si: number = searchBar.results[idx]
    const from: any = cm.posFromIndex(si); const to: any = cm.posFromIndex(si + q.length)
    cm.setSelection(from, to); cm.scrollIntoView({ from, to }, 100)
  }
  const p: any = cm.posFromIndex(searchBar.results[idx]); cm.scrollIntoView(p, 80); cm.setCursor(p)
}

/** 打开搜索栏 */
function openSearch(): void {
  searchBar.show = true
  nextTick(() => {
    searchInputRef.value?.focus()
  })
}

// ── 发送请求 ──
/**
 * buildNetErrorReport 组装「请求失败」报告头（2026-11-01）：
 * 标题 + 当前使用的出口代理（全局出口代理，未配置则注明直连）+ 切换 HTTP/HTTPS 建议。
 * withRaw=true 时在尾部附「错误原文」标题行，原文由调用方拼在其后
 * （节点错误场景原文在 respBytes 里，超时/断线场景为 reason 文本）。
 * 用于数据包重放的错误响应区与超时提示，让用户不用猜"为什么没响应、走没走代理"。
 */
/** 复用连接重放失败报告（节点语义：同一 TCP 连接上第 index/total 个包未收到完整响应） */
function buildReuseErrorReport(pkt: any, seq: { index: number; total: number }, errRaw: string): string {
  return [
    `===== ${t('Replay.Reuse.FailTitle')} =====`,
    t('Replay.Reuse.FailIndex', { name: pkt?.name || pkt?.IdeTraffic || '', i: seq.index, n: seq.total }),
    `${t('Replay.Reuse.FailReason')}: ${errRaw || t('Replay.Alert.UnknownError')}`,
    t('Replay.Reuse.FailHint'),
    `──── ${t('Replay.Reuse.FailRaw')} ────`,
    '',
  ].join('\n')
}

function buildNetErrorReport(withRaw: boolean): string {
  const lines: string[] = [
    `===== ${t('common.NetErr.Title')} =====`,
    props.GConfig.proxyUrl
        ? t('common.NetErr.Proxy', { proxy: props.GConfig.proxyUrl })
        : t('common.NetErr.ProxyDirect'),
    t('common.NetErr.Suggest'),
  ]
  if (withRaw) lines.push(t('common.NetErr.RawBelow'))
  return lines.join('\n')
}

/**
 * 清理指定请求的 pending 状态
 * 超时、节点下线、手动取消时调用
 */
function _clearPendingRequest(ideTraffic: string, reason: string = '请求超时'): void {
  // 清除定时器
  const timer: any = pendingTimers.get(ideTraffic)
  if (timer) {
    clearTimeout(timer)
    pendingTimers.delete(ideTraffic)
  }

  // 取出 pending 包
  const pending: any = pendingRequests.get(ideTraffic)
  if (!pending) return
  pendingRequests.delete(ideTraffic)

  const { pkt, record }: any = pending
  const errorText = `${buildNetErrorReport(true)}\n${reason}`
  pkt.lastStatus   = 'Error'
  pkt.responseText = errorText
  pkt.lastResponseSize = errorText.length
  pkt.lastSentAt   = new Date().toLocaleString()
  pkt.status       = 'error'
  pkt.sending      = false

  // 录制：超时/节点下线也要留下一条失败快照（2026-10-26）
  completeRecording(pkt, record, {
    status: 'error',
    responseText: normalizePacketText(errorText),
    elapsed: pkt.lastElapsed || null,
  })

  // 如果是当前正在看的包，刷新编辑器（历史预览中编辑器里是快照，不能覆盖）
  if (props.activePacketId === ideTraffic && !isViewingHistory.value) {
    _refreshResponseEditor(errorText , 0)
  }
  applyAutoCompareResponse(pkt, reason)
  void applyCompareDiff(pkt) // 对比包：响应内容变了，按当前对比对象重算高亮
  void applyCmpPair() // 并排对比视图（仅请求/仅响应）同样刷新两栏

  emit('save-all')
}

// 统一的编辑器填值函数
//
// 2026-10-09：改走共享报文编码链（与「拦截数据包」一致）——
//   · 输入是 base64 原始字节 → decodePacketToText 智能解码：
//       二进制包 → latin1 字节透明直显（图片/压缩流体可逐字节还原，尾部追加文本不损坏）；
//       文本包   → 按 设置>页面编码（Auto=自动识别）解码，中文不再乱码；
//     同时把「是否二进制 / 实际编码」记在包上，发送时按同一口径编码回字节（字节闭环）。
//   · 输入已经是编辑器文本（Hex 编辑后回写、或本地构造）→ 原样显示，不再二次解码。
// 2026-10-21：旧实现先 `s.replace(/[\r\n]/g,'')` 再正则。20MB 报文会先复制一份
// 20MB 字符串再逐字符扫描，切包时纯属浪费；这里改成一次 charCode 扫描、零额外分配。
function looksLikeB64(s: string): boolean {
  // 2026-10-21 修复：旧实现只统计非 '=' 字符并要求 4 的倍数，带补齐（报文长度
  // 不是 3 的倍数，绝大多数情况）的 base64 会被判成明文 —— 重放里「发送」后
  // requestText/responseText 存的是 base64，重新装载时就会把 base64 原样显示。
  // 统一走 utils/base64Text.ts（含 '=' 在内按 4 对齐）。
  return isBase64Text(s, { minChars: 8 })
}

/**
 * 取「当前请求报文」的明文文本（格式转换 / 切换 HTTPS / 发送到爆破等内存加工用）。
 *
 * 内存里的 `pkt.requestText` 在发送后是 base64（统一口径，便于渲染/字节闭环）；
 * 对它做字符串处理（切 Body、替换 URL scheme）会把 base64 当成报文，再经
 * setValue 写进编辑器就表现为「报文框变成 base64」。编辑器内容才是解码后的明文。
 */
function currentRequestPlainText(): string {
  const pkt: any = props.activePacket
  if (!pkt) return ''
  // Hex 模式：pkt.requestText 是 Hex 编辑后的 latin1 明文；编辑器里是隐藏的旧值
  if (reqHexMode.value || pkt.requestHexBytes) return String(pkt.requestText || '')
  const fromEditor: string = reqEditorApi?.getValue?.() || ''
  if (fromEditor) return fromEditor
  const mem: string = String(pkt.requestText || '')
  return looksLikeB64(mem) ? '' : mem
}

// 同包同报文解码缓存（2026-10-21）
//
// 「请求内容 / 响应内容」每次点击都会重新进 setReqEditor/setResEditor。旧实现
// 每次都 base64 → 字节 → decodePacketToText；文本包还可能 await 主进程
// DetectEncoding。600KB 包来回切时会反复付这笔钱（弱机上很可观）。
// 只缓存"当前包当前报文"这一条：切到别的包/报文一变就自然失效，不会驻留大量文本。
interface DecodedPacketCache {
  pkt: any
  src: string
  /** 解码时使用的显式编码（本包本侧 > 全局）：改了胶囊/全局编码必须让缓存失效（2026-11-25） */
  enc: string
  text: string
  binary: boolean
  charset: string
  totalBytes?: number
  /** 解码时的原始字节（Worker 回传；缓存命中时 rawBytes 丢了可直接复用，2026-12-27） */
  bytes?: Uint8Array
}
let reqDecodeCache: DecodedPacketCache | null = null
let resDecodeCache: DecodedPacketCache | null = null

// 大报文后台解码/分块装载状态（2026-10-21）：不截断，完整内容在 Worker 解码后
// 分块插入 CodeMirror；界面顶部显示细进度条。
const LARGE_LOADING_B64_CHARS = 300_000   // ≈220KB 原始字节起显示加载条
const PROGRESSIVE_MIN_CHARS = 2 * 1024 * 1024
const reqLargeLoading = ref(false)
const resLargeLoading = ref(false)
const reqLoadingProgress = ref(0)
const resLoadingProgress = ref(0)
let reqLoadingKey = ''
let resLoadingKey = ''
// 切包/清空竞态：旧的 Worker 解码结果不得覆盖当前选中的包
let reqLoadSeq = 0
let resLoadSeq = 0

/**
 * 请求编辑器是否有用户改动（2026-10-21）。
 * 切包时 syncEditorToPacket 会 getValue() + 重建 rawBytes；20MB 二进制包每次切包都做
 * 一次纯属浪费。只有用户真正编辑过（change 事件 origin != setValue）才需要回写。
 */
const reqEditorDirty = new WeakMap<object, boolean>()

function decodedCacheHit(cache: DecodedPacketCache | null, pkt: any, src: string, enc: string): DecodedPacketCache | null {
  return cache && cache.pkt === pkt && cache.src === src && cache.enc === enc ? cache : null
}

/** 大文本分块插入；小文本直接 setValue */
async function applyEditorText(api: any, text: string, big: boolean, progress: { value: number }): Promise<void> {
  if (!api) return
  if (big || text.length > PROGRESSIVE_MIN_CHARS) {
    progress.value = 0
    await api.setValueProgressive?.(text, {
      onProgress: (p: number) => { progress.value = Math.round(p * 100) },
    })
    progress.value = 100
  } else {
    api.setValue(text)
  }
}

// ═══════════════════════════════════════════════════════════════════════
// 请求侧「字节为真」（2026-12-27）
// ─────────────────────────────────────────────────────────────────────
//   pkt.rawBytes              请求的真实字节 —— 唯一事实
//   reqViewTextOf.get(pkt)    编辑器当前文本对应的视图文本（保留原文换行），补丁对齐的基准
//   pkt.requestCharset        视图编码（'Auto' 走自动链；'二进制' / Latin1 族 = 字节透明）
//   pkt.requestBinary / requestCharsetUsed  最近一次渲染得到的派生标记（胶囊显示 / 发送分支用）
// 读：视图 = decode(rawBytes, 视图编码)，在 Worker 里完成
// 写：编辑器文本变化 ⇒ planViewPatch 只重编码改动行，未改动行保留原字节切片
//     （utils/packetByteView.ts 文件头有完整口径）
// 切换编码只是换一种解码方式重新读一遍字节，**不产生任何写操作**：选错了看到乱码，
// 再选回正确编码就还原，字节从未被改动。
const reqViewTextOf = new WeakMap<object, string>()

/** 当前视图的「回写编码」：改动的行按它编回字节。latin1 / utf8 可同步完成，其余走主进程 iconv */
function reqViewEncoderKind(pkt: any): string {
    const explicit: string = String(pkt?.requestCharset || 'Auto')
    if (isBinaryCharset(explicit) || isRawLatin1Charset(explicit) || pkt?.requestBinary) return 'latin1'
    const used: string = String(pkt?.requestCharsetUsed || '')
    // 自动链没探测到时 Worker 实际是按 Windows-1252 解的（charset 报 'AUTO'）
    const name: string = charsetForTextDecode(explicit) || (/^auto$/i.test(used) ? 'Windows-1252' : used)
    if (!name || /^utf-?8$/i.test(name)) return 'utf8'
    if (isRawLatin1Charset(name)) return 'latin1'
    return name
}

/** 把若干行文本按当前视图编码编成字节（同步返回，或主进程编码的 Promise） */
function encodeReqViewLines(pkt: any, lines: string[]): Uint8Array[] | Promise<(Uint8Array | null)[]> {
    const kind: string = reqViewEncoderKind(pkt)
    if (kind === 'latin1') return lines.map(viewLatin1Bytes)
    if (kind === 'utf8') {
        const enc: TextEncoder = new TextEncoder()
        return lines.map((l: string) => enc.encode(l))
    }
    // 其余编码（GBK / Windows-1252 / Big5 …）交给主进程 iconv；改动的行通常只有 1~2 行
    return Promise.all(lines.map(async (l: string) => {
        try {
            const b: any = await AutoToEncode(l, kind, '')
            const u: Uint8Array = b instanceof Uint8Array ? b : new Uint8Array(b)
            return u.length > 0 || l === '' ? u : null
        } catch { return null }
    }))
}

interface RequestViewPatch { bytes: Uint8Array; viewText: string }

/** 编辑器文本 → 新的真实字节（只重编码改动行）。同步编码器直接返回，异步编码器返回 Promise */
function computeRequestPatch(pkt: any, editText: string): RequestViewPatch | Promise<RequestViewPatch> {
    const bytes: Uint8Array = pkt?.rawBytes instanceof Uint8Array ? pkt.rawBytes : new Uint8Array(0)
    const plan = planViewPatch(bytes, reqViewTextOf.get(pkt) || '', editText)
    if (plan.changedIdx.length === 0) return plan.build([])
    const enc = encodeReqViewLines(pkt, plan.changedIdx.map((i: number) => plan.lines[i]))
    if (enc instanceof Promise) return enc.then((encoded) => plan.build(encoded))
    return plan.build(enc)
}

/** 把补丁结果落到包上：字节、视图文本、明文口径同步更新 */
function commitRequestView(pkt: any, r: RequestViewPatch): void {
    pkt.rawBytes = r.bytes
    pkt.requestText = r.viewText
    pkt.requestHexBytes = null
    reqViewTextOf.set(pkt, r.viewText)
    reqEditorDirty.set(pkt, false)
}

// 需要主进程编码的视图（GBK 等）回写是异步的：串行排队、只处理最新一条，发送/保存前 flush
let reqEditInFlight: boolean = false
let reqEditDone: Promise<void> = Promise.resolve()
let reqPendingEdit: { pkt: any; text: string } | null = null

/** 等待进行中的异步回写完成（发送 / 切编码 / 插入文件 / 保存前调用） */
function flushRequestEdits(): Promise<void> {
    return reqEditInFlight ? reqEditDone : Promise.resolve()
}

/** 编辑器文本变化 ⇒ 回写真实字节（只重编码改动行） */
function onRequestEditorChange(newText: string): void {
    const pkt = props.activePacket
    if (!pkt || isViewingHistory.value) return
    const r = computeRequestPatch(pkt, newText)
    if (!(r instanceof Promise)) {
        try { commitRequestView(pkt, r) } catch { reqEditorDirty.set(pkt, true) /* 对齐失败：保留旧字节 */ }
        return
    }
    reqPendingEdit = { pkt, text: newText }
    reqEditorDirty.set(pkt, true)
    if (reqEditInFlight) return
    reqEditInFlight = true
    reqEditDone = (async () => {
        try {
            while (reqPendingEdit) {
                const job = reqPendingEdit
                reqPendingEdit = null
                try { commitRequestView(job.pkt, await computeRequestPatch(job.pkt, job.text)) } catch { /* 编码失败：保留旧字节 */ }
            }
        } finally { reqEditInFlight = false }
    })()
}

/**
 * 程序化改写请求文本（类型转换 / HTTPS 切换 / JSON·XML 格式化）：
 * 先按「当前视图文本 → 新文本」的差异回写字节，再写编辑器 —— 与用户敲键盘走同一条回写链路。
 */
function writeRequestViewText(newText: string): void {
    const pkt = props.activePacket
    if (!pkt || isViewingHistory.value) return
    const text: string = String(newText ?? '')
    if (reqHexMode.value) {
        // Hex 视图（编辑器隐藏）：差异直接落到字节，HexEditor 以新的字节 base64 刷新
        const refreshHex = (): void => {
            pkt.requestHexBytes = null
            pkt.requestText = uint8ArrayToBase64(pkt.rawBytes instanceof Uint8Array ? pkt.rawBytes : new Uint8Array(0))
        }
        const r = computeRequestPatch(pkt, text)
        if (r instanceof Promise) {
            void r.then((res) => { if (pkt !== props.activePacket) return; commitRequestView(pkt, res); refreshHex() }).catch(() => { /* 保留旧字节 */ })
            return
        }
        commitRequestView(pkt, r)
        refreshHex()
        return
    }
    reqEditorApi.setValue(text)
    onRequestEditorChange(text)
}

/** 整段文本按当前视图编码编成字节（没有字节的包：新建模板 / 磁盘恢复 / 外部传入的明文） */
async function encodeWholeRequestText(pkt: any, text: string): Promise<Uint8Array> {
    const src: string = String(text ?? '')
    const enc = encodeReqViewLines(pkt, [src])
    const arr: (Uint8Array | null)[] = enc instanceof Promise ? await enc : enc
    return arr[0] && arr[0].length ? arr[0] : viewLatin1Bytes(src)
}

/**
 * 以 rawBytes 为准，按当前视图编码渲染请求编辑器。
 * @param opts.preview 历史快照预览：只显示，不写回包上的标记
 * @param opts.bytes   指定要解码的字节（默认 pkt.rawBytes）
 */
async function renderRequestView(opts: { preview?: boolean; bytes?: Uint8Array } = {}): Promise<void> {
    const pkt: any = props.activePacket
    const preview: boolean = opts.preview === true
    const bytes: Uint8Array | null = opts.bytes instanceof Uint8Array
        ? opts.bytes
        : (pkt?.rawBytes instanceof Uint8Array ? pkt.rawBytes : null)
    const seq: number = ++reqLoadSeq
    if (!bytes || bytes.length === 0) {
        reqEditorApi?.setValue('')
        if (pkt) reqViewTextOf.set(pkt, '')
        reqLargeLoading.value = false
        return
    }
    const big: boolean = bytes.length > 220_000
    const key: string = `${pkt?.IdeTraffic || ''}|${bytes.length}`
    if (big && reqLoadingKey === key && reqLargeLoading.value) return
    reqLoadingKey = key
    reqLargeLoading.value = true
    reqLoadingProgress.value = 0
    try {
        const r = await decodeBytesInWorker(bytes, {
            encoding: pageEncoding.value,
            charset: pkt?.requestCharset || 'Auto',
            host: pkt?.targetHost || pkt?.URL,
        })
        if (!preview && pkt) {
            pkt.requestBinary = r.binary
            pkt.requestCharsetUsed = r.charset
        }
        if (seq !== reqLoadSeq) return
        await applyRequestViewText(pkt, r.text, preview, big)
    } catch {
        // Worker 异常：latin1 直显兜底（1 字节 = 1 字符，至少不空白、不丢字节）
        if (!preview && pkt) {
            pkt.requestBinary = true
            pkt.requestCharsetUsed = ''
        }
        if (seq !== reqLoadSeq) return
        await applyRequestViewText(pkt, viewLatin1Text(bytes), preview, big)
    } finally {
        if (seq === reqLoadSeq && reqLoadingKey === key) {
            reqLargeLoading.value = false
            reqLoadingKey = ''
        }
    }
}

/** 视图文本写进编辑器；非预览且 requestText 本来就是明文（编辑过）时同步更新明文口径 */
async function applyRequestViewText(pkt: any, text: string, preview: boolean, big: boolean): Promise<void> {
    if (pkt) reqViewTextOf.set(pkt, text)
    if (pkt && !preview && !reqHexMode.value) {
        // requestText 的两种形态：字节 base64（发送后/装载后，保持不变）/ 视图明文（编辑过，跟随视图）
        const cur: string = String(pkt.requestText || '')
        if (cur && !looksLikeB64(cur)) pkt.requestText = text
        reqEditorDirty.set(pkt, false)
    }
    await applyEditorText(reqEditorApi, text, big, reqLoadingProgress)
}

/**
 * 装载请求编辑器。
 * @param opts.preview 历史快照预览模式（2026-10-26）：只把文本显示出来，
 *   不把解码结果写回 pkt（否则预览旧报文会覆盖实时包的 rawBytes/编码标记）。
 *
 * 来源有三种（2026-12-27 起统一落到「字节为真」）：
 *   · base64（Go TCP 回包 / 发送后 / Hex 前）：解码得到字节与视图；
 *   · 与当前视图相同的明文：字节没变，按当前编码重渲染（切编码 / 页面编码变更）；
 *   · 其它明文（编辑过 / Hex 编辑过 / 磁盘恢复 / 外部传入）：没有可用字节时按当前视图编码编成字节。
 */
async function setReqEditor(src: string, opts: { preview?: boolean } = {}): Promise<void> {
  const preview: boolean = opts.preview === true
  const pkt: any = props.activePacket
  if (!src) { ++reqLoadSeq; reqEditorApi?.setValue(''); connHost.value = ''; if (pkt) reqViewTextOf.set(pkt, ''); return }
  const seq: number = ++reqLoadSeq

  if (looksLikeB64(src)) {
    // 缓存命中优先：缓存项只可能来自 base64 解码，命中时不必再扫 20MB 判断 IS_B64
    const reqEncKey: string = `${pkt?.requestCharset || 'Auto'}|${pageEncoding.value || 'Auto'}`
    const cached = decodedCacheHit(reqDecodeCache, pkt, src, reqEncKey)
    if (cached) {
      if (pkt && !preview) {
        pkt.requestBinary = cached.binary
        pkt.requestCharsetUsed = cached.charset
        if (cached.bytes && cached.bytes.length > 0 && !(pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0)) pkt.rawBytes = cached.bytes
        reqEditorDirty.set(pkt, false)
      }
      reqLargeLoading.value = false
      const big = src.length > LARGE_LOADING_B64_CHARS
      if (big) { reqLargeLoading.value = true; reqLoadingProgress.value = 0 }
      try {
        if (pkt) reqViewTextOf.set(pkt, cached.text)
        await applyEditorText(reqEditorApi, cached.text, big, reqLoadingProgress)
      } finally {
        if (seq === reqLoadSeq) reqLargeLoading.value = false
      }
      return
    }

    const big = src.length > LARGE_LOADING_B64_CHARS
    const key = `${pkt?.IdeTraffic || ''}|${src.length}`
    if (big && reqLoadingKey === key && reqLargeLoading.value) return
    reqLoadingKey = key
    // 2026-10-21：Worker 解码本身就是异步的（小报文也可能等主进程/Worker），
    // 一律显示加载条；big 只决定是否分块插入与进度条是否有百分比。
    reqLargeLoading.value = true
    reqLoadingProgress.value = 0
    try {
      // 完整解码放到 Worker：主线程只负责分块插入；请求可编辑但加载中暂锁只读
      const r = await decodePacketInWorker(src, {
        encoding: pageEncoding.value,
        // 本包本侧显式编码（胶囊上选的）优先于全局页面编码，优先级见 packetCharset
        charset: pkt?.requestCharset || 'Auto',
        host: pkt?.targetHost || pkt?.URL,
        side: 'request',
      })
      if (!preview) {
        reqDecodeCache = {
          pkt, src, enc: reqEncKey, text: r.text, binary: r.binary, charset: r.charset,
          totalBytes: r.totalBytes, bytes: r.bytes,
        }
      }
      if (pkt && !preview) {
        pkt.requestBinary = r.binary
        pkt.requestCharsetUsed = r.charset
        // 原始完整字节（Worker transferable 回传），发送/Hex 直接复用
        if (r.bytes.length > 0) pkt.rawBytes = r.bytes
        reqEditorDirty.set(pkt, false)
      }
      if (seq !== reqLoadSeq) return
      await applyRequestViewText(pkt, r.text, preview, big)
    } catch (e) {
      // Worker 异常兜底：主线程完整解码（不截断）
      const r = await decodePacketToText(src, { host: pkt?.targetHost || '', charset: pkt?.requestCharset || '' })
      const fallbackBytes: Uint8Array = base64ToUint8Array(src)
      if (!preview) {
        reqDecodeCache = {
          pkt, src, enc: reqEncKey, text: r.text, binary: r.binary, charset: r.charset, totalBytes: r.totalBytes,
          bytes: fallbackBytes,
        }
      }
      if (pkt && !preview) {
        pkt.requestBinary = r.binary
        pkt.requestCharsetUsed = r.charset
        if (!(pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0)) pkt.rawBytes = fallbackBytes
        reqEditorDirty.set(pkt, false)
      }
      if (seq !== reqLoadSeq) return
      await applyRequestViewText(pkt, r.text, preview, big)
    } finally {
      if (seq === reqLoadSeq && reqLoadingKey === key) {
        reqLargeLoading.value = false
        reqLoadingKey = ''
      }
    }
    return
  }

  // ── 明文来源 ──
  let bytes: Uint8Array | null = null
  const sameView: boolean = !!pkt && pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0 && src === (reqViewTextOf.get(pkt) || '')
  if (!preview && pkt) {
    if (pkt.requestHexBytes instanceof Uint8Array && pkt.requestHexBytes.length > 0) {
      bytes = pkt.requestHexBytes                       // Hex 编辑结果：字节以 HexEditor 回写的为准
      pkt.rawBytes = bytes
    } else if (sameView) {
      bytes = pkt.rawBytes                               // 同一份视图文本：字节没变，按当前编码重渲染
    } else {
      bytes = await encodeWholeRequestText(pkt, src)     // 没有字节可用 ⇒ 这段文本就是内容，按当前视图编码编成字节
      if (seq !== reqLoadSeq) return
      pkt.rawBytes = bytes
    }
  } else if (sameView) {
    bytes = pkt.rawBytes
  }
  if (bytes) {
    await renderRequestView({ preview, bytes })
    return
  }
  // 预览快照的明文（没有字节可解）：原样显示（只读）
  if (pkt) reqViewTextOf.set(pkt, src)
  await applyEditorText(reqEditorApi, src, src.length > PROGRESSIVE_MIN_CHARS, reqLoadingProgress)
}

/** 装载响应编辑器；opts.preview 语义同 setReqEditor（历史快照预览不写回 pkt） */
async function setResEditor(b64: string, opts: { preview?: boolean } = {}): Promise<void> {
  const preview: boolean = opts.preview === true
  const pkt: any = props.activePacket
  if (!b64) { ++resLoadSeq; resEditorApi?.setValue(''); resLargeLoading.value = false; return }
  const seq = ++resLoadSeq

  const resEncKey: string = `${pkt?.responseCharset || 'Auto'}|${pageEncoding.value || 'Auto'}`
  const cached = decodedCacheHit(resDecodeCache, pkt, b64, resEncKey)
  if (cached) {
    if (pkt && !preview) {
      pkt.responseBinary = cached.binary
      pkt.responseCharsetUsed = cached.charset
    }
    resLargeLoading.value = false
    const big = b64.length > LARGE_LOADING_B64_CHARS
    if (big) { resLargeLoading.value = true; resLoadingProgress.value = 0 }
    try {
      await applyEditorText(resEditorApi, cached.text, big, resLoadingProgress)
    } finally {
      if (seq === resLoadSeq) resLargeLoading.value = false
    }
    return
  }

  if (looksLikeB64(b64)) {
    const big = b64.length > LARGE_LOADING_B64_CHARS
    const key = `${pkt?.IdeTraffic || ''}|${b64.length}`
    if (big && resLoadingKey === key && resLargeLoading.value) return
    resLoadingKey = key
    // 同请求侧：Worker 解码一律显示加载条
    resLargeLoading.value = true
    resLoadingProgress.value = 0
    try {
      // 完整文本 + 完整字节都在 Worker 里解出；响应只读，检查/复制拿到的仍是全文
      const r = await decodePacketInWorker(b64, {
        encoding: pageEncoding.value,
        charset: pkt?.responseCharset || 'Auto',
        host: pkt?.targetHost || pkt?.URL,
        side: 'response',
      })
      if (!preview) {
        resDecodeCache = {
          pkt, src: b64, enc: resEncKey, text: r.text, binary: r.binary, charset: r.charset,
          totalBytes: r.totalBytes,
        }
      }
      if (pkt && !preview) {
        pkt.responseBinary = r.binary
        pkt.responseCharsetUsed = r.charset
        pkt.responseTotalBytes = r.totalBytes
        // 原始字节留给「切编码重解码」（2026-12-27）：响应侧的编码胶囊从此只读这份字节
        if (r.bytes.length > 0) pkt.rawResponseBytes = r.bytes
      }
      if (seq !== resLoadSeq) return
      await applyEditorText(resEditorApi, r.text, big, resLoadingProgress)
    } catch (e) {
      const r = await decodePacketToText(b64, { host: pkt?.targetHost || '', charset: pkt?.responseCharset || '' })
      if (!preview) {
        resDecodeCache = {
          pkt, src: b64, enc: resEncKey, text: r.text, binary: r.binary, charset: r.charset, totalBytes: r.totalBytes,
        }
      }
      if (pkt && !preview) {
        pkt.responseBinary = r.binary
        pkt.responseCharsetUsed = r.charset
      }
      if (seq !== resLoadSeq) return
      await applyEditorText(resEditorApi, r.text, big, resLoadingProgress)
    } finally {
      if (seq === resLoadSeq && resLoadingKey === key) {
        resLargeLoading.value = false
        resLoadingKey = ''
      }
    }
  } else {
    // 明文响应（本地直发 / 旧数据）：没有原始字节时以文本的 UTF-8 字节为准，
    // 这样之后的「切编码重解码」至少有一份字节可读（2026-12-27）
    if (pkt && !preview && !(pkt.rawResponseBytes instanceof Uint8Array)) pkt.rawResponseBytes = new TextEncoder().encode(b64)
    const big = b64.length > PROGRESSIVE_MIN_CHARS
    if (big) { resLargeLoading.value = true; resLoadingProgress.value = 0 }
    try {
      await applyEditorText(resEditorApi, b64, big, resLoadingProgress)
    } finally {
      if (seq === resLoadSeq) resLargeLoading.value = false
    }
  }
}

/**
 * 以 rawResponseBytes 为准，按当前视图编码渲染响应编辑器（2026-12-27，编码胶囊切换时调用）。
 * 响应只读，不需要回写链路；没有原始字节（旧数据 / 本地明文响应）时退回 setResEditor 的解码链。
 */
async function renderResponseView(): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt) return
  const bytes: Uint8Array | null = pkt.responseHexBytes instanceof Uint8Array && pkt.responseHexBytes.length > 0
    ? pkt.responseHexBytes
    : (pkt.rawResponseBytes instanceof Uint8Array && pkt.rawResponseBytes.length > 0 ? pkt.rawResponseBytes : null)
  if (!bytes) { await setResEditor(String(pkt.responseText || '')); return }
  const seq: number = ++resLoadSeq
  resLargeLoading.value = true
  resLoadingProgress.value = 0
  try {
    const r = await decodeBytesInWorker(bytes, {
      encoding: pageEncoding.value,
      charset: pkt.responseCharset || 'Auto',
      host: pkt.targetHost || pkt.URL,
    })
    if (seq !== resLoadSeq) return
    pkt.responseBinary = r.binary
    pkt.responseCharsetUsed = r.charset
    await applyEditorText(resEditorApi, r.text, bytes.length > PROGRESSIVE_MIN_CHARS, resLoadingProgress)
  } catch {
    if (seq !== resLoadSeq) return
    pkt.responseBinary = true
    pkt.responseCharsetUsed = ''
    await applyEditorText(resEditorApi, viewLatin1Text(bytes), bytes.length > PROGRESSIVE_MIN_CHARS, resLoadingProgress)
  } finally {
    if (seq === resLoadSeq) resLargeLoading.value = false
  }
}

/** vue3里面调用主进程http请求 */
/** 通过 EventBus 将请求转发到后端处理，并更新响应状态 */
/** vue3里面调用主进程http请求 */
async function sendRequest(): Promise<void> {
  const pkt: any = props.activePacket
  if (!pkt || pkt.sending) return
  // 历史预览/装载中不允许发送：编辑器里是旧快照，发出去会造成"看着历史和实际不符"（2026-10-26）
  if (isViewingHistory.value || historyLoading.value) return
  // 1. 强制从编辑器获取最新文本（不依赖内存中的 pkt.requestText）
  const currentText: string = reqEditorApi?.getValue() || "";
  if (!currentText) {
    console.error("编辑器内容为空");
    return;
  }

  // 1.5 每次点击「发送」都是一个新的发送实例（2026-10-28）：
  //     sendNo 递增（左侧列表徽章 #N），sendUid 重新生成。
  //     对比包 / 基线 / 录制数组都按 sendUid 绑定实例——重发后的新实例不继承旧实例的
  //     数组归属（右键菜单回到「添加到对比包」），旧实例仍留在数组里可继续对比。
  pkt.sendUid = newSendUid()
  pkt.sendNo = (Number(pkt.sendNo) || 0) + 1

  // 2. 解析头部，用于编码转换
  const sepIdx: number = currentText.indexOf('\r\n\r\n') !== -1
      ? currentText.indexOf('\r\n\r\n')
      : currentText.indexOf('\n\n')
  const headerText: string = sepIdx !== -1 ? currentText.slice(0, sepIdx) : currentText

  // 3. 真实字节（2026-12-27「字节为真」）：编辑器的每次改动都已回写到 pkt.rawBytes，发送直接用它，
  //    不再从文本重新编码。旧实现按「文本 → AutoToEncode(探测/显式编码)」整体重编：非 UTF-8 文本包编辑后
  //    rawBytes 实际已是文本的 UTF-8，探测结果与显示编码不一致时发出去的字节和看到的不一样；
  //    二进制 / 按错误编码查看过的包更会在这一步被改写。现在看到什么字节就发什么字节。
  await flushRequestEdits()
  let finalBytes: Uint8Array
  if (pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0) {
    finalBytes = pkt.rawBytes
  } else {
    // 理论上装载后必有字节；没有就按当前视图编码把编辑器内容编成字节
    finalBytes = await encodeWholeRequestText(pkt, currentText)
    pkt.rawBytes = finalBytes
  }
  pkt.charset = pkt.requestBinary
    ? 'BINARY'
    : String(charsetForTextDecode(pkt.requestCharset) || pkt.requestCharsetUsed || 'UTF-8').toUpperCase()

  // 4. 同步回 pkt（字节 → base64 存储）
  let binary: string = ''
  for (let i: number = 0; i < finalBytes.length; i++) binary += String.fromCharCode(finalBytes[i])
  pkt.requestText = btoa(binary)  // 存回 base64，保持和其他地方一致

  // 5. 生成发送用的 base64
  // 2026-12-28：普通发送也按重放模块全局开关「自动修正 Content-Length」处理（默认开）：
  // 用户改了 body 忘改 CL 时，网关按 CL 截断/等待会错位。只改发送用字节，不改编辑器/保存的报文。
  const sendBytes: Uint8Array = fixReusePacketBytes(finalBytes, {
    connClose: false, // Connection: close 修正只用于复用连接（普通发送要尊重用户原样）
    contentLength: !!props.reuseAutoContentLen,
  })
  const rawBase64: string = uint8ArrayToBase64(sendBytes)
  const req: any = parseRawHttpPacket(rawBase64, pkt.isHttps)

  console.log("【发送前终检】", {
    textLen: currentText.length,
    bytesLen: finalBytes.length,
    b64Len: rawBase64.length
  });

  if (!rawBase64) {
    console.error("Base64 生成失败");
    return;
  }

  // ── 录制 + 自动对比（2026-10-26）──
  // 先清掉上一次响应侧的高亮（响应即将被清空重发），再对比请求侧，
  // 最后按录制开关决定是否追加一条快照。快照在响应回来后再补全响应内容。
  // Hex 模式下隐藏的 CodeMirror 里是旧文本，真正的报文在 HexEditor 的字节里
  // ⇒ 对比/录制优先用 Hex 编辑后的字节（latin1 明文）；未编辑时回退到隐藏编辑器的明文，
  //   避免把上一次发送后 pkt.requestText 里的 base64 当报文去对比。
  let compareText: string = currentText
  if (reqHexMode.value) {
    const hexBytes: any = pkt.requestHexBytes
    if (hexBytes instanceof Uint8Array && hexBytes.length > 0) {
      compareText = bytesToText(hexBytes)
    } else if (pkt.requestText && !looksLikeB64(String(pkt.requestText))) {
      compareText = String(pkt.requestText)
    }
  }
  clearDiffMarks('response')
  applyAutoCompareRequest(pkt, compareText)
  // 每次发送都落一条实例快照；recordEnabled=true 时它同时进入「录制包」全局数组
  const inst: any = beginRecording(pkt, compareText, rawBase64)
  emit('save-all') // 请求内容先落盘；响应到达后再触发一次

  pkt.responseText = ""
  // 发送之前先更新一遍 UI 编辑器
  // 情况A：收到的包就是用户当前正在看的包
  // → 直接刷新响应编辑器，用户能立即看到结果
  _refreshResponseEditor(pkt.responseText,0)

  //  设置状态为发送中
  pkt.sending = true
  pkt.status = 'sending'
  const startTime: number = Date.now()




  // ── 远程节点模式 ──
  if (props.GConfig.selectedNode) {
    pendingRequests.set(pkt.IdeTraffic, { pkt, startTime, record: inst })
    const timer: any = setTimeout(() => {
      _clearPendingRequest(pkt.IdeTraffic, t('Replay.Alert.Timeout'))
    }, props.GConfig.timeoutMs || 30000)

    pendingTimers.set(pkt.IdeTraffic, timer)

      const TcpSend: any = {
      CommandA: 'httpReplay',
      Data: {
        ID: pkt.IdeTraffic,
        Name: pkt.name,
        IdeTraffic: pkt.IdeTraffic,
        PacketType: pkt.packetType,
        ProxyUrl: props.GConfig.proxyUrl || '',
        // 真实连接地址（2026-12-03）：非空 = 节点 TCP 连它，报文 Host 头原样发出
        // （Host 头篡改验证；控制器字节级透传，节点侧 conf.HttpReplayData.TargetHost 消费）。
        TargetHost: connHost.value || '',
        IsHttps: pkt.isHttps,
        RequestBytes: rawBase64,
        Status: '',
        ResponseByte: null,
      }
    }
    await window.api?.TcpSend('MainGui', 'httpReplay', props.GConfig.selectedNode, '', JSON.stringify(TcpSend))
    return // 远程模式不需要走下方的本地逻辑
  }

  // ── 本地 Electron 请求模式 ──
  try {
    console.log("pkt.rawBytes:",pkt.rawBytes)
    console.log("rawBase64:",rawBase64)

    console.log("主机名:",pkt.targetHost," req.host", req.host)

    // 本地发送的超时：主进程侧已有 timeoutMs（且现在**覆盖建连阶段**），这里再兜一层 ——
    // 目的是保证"无论主进程发生什么（IPC 不返回、主进程卡住），这个 await 一定会在有限时间内结束"。
    // 否则 `pkt.sending` 会一直是 true ⇒ 发送按钮恒为禁用态，用户看到的就是"点了没有任何反应"
    // （2026-09-20 用户反馈；根因在主进程的建连超时，这里是不让界面被拖死的第二道保险）。
    const LOCAL_TIMEOUT_MS = 30000

    // 连接目标 = 「真实连接地址」标签（connHost，双击可改）**优先**（2026-12-03）：
    // 标签专门用于 Host 头篡改类漏洞验证 —— 报文 Host 头与实际 TCP 连接地址允许不同，
    // 连接必须走标签地址，报文 Host 原样发出（主进程把 targetHost 与报文 Host 当独立信息）。
    // 标签为空（空包/未初始化）才回退报文 Host 头解析。
    // 连接目标**必须带端口**：`req.host` 只是 Host 头里的主机名，端口在 `req.port`
    // （报文没显式写端口时，parseRawHttpPacket 已按 isHttps 推成 80/443）。
    // 此前只传 `req.host`，主进程拿不到端口就默认 80 —— 811 端口的报文被发到 80 上，
    // 于是"连上了但零响应"，白等到超时（2026-09-22 用户实测定位）。
    const connectHost: string = connHost.value
      ? connHost.value
      : (req.host
          ? `${req.host}:${Number.isFinite(req.port) ? req.port : (pkt.isHttps ? 443 : 80)}`
          : (pkt.targetHost || ''))
    console.log('[本地直发] 连接目标:', connectHost, ' 报文 Host:', req.host, ' 端口:', req.port)

    const result: any = await Promise.race([
      window.api?.httpRequest({
        rawBase64: rawBase64,
        targetHost: connectHost,
        isHttps: pkt.isHttps,
        proxyUrl: props.GConfig.proxyUrl || '',
        timeoutMs: LOCAL_TIMEOUT_MS,
        ignoreCertErrors: true,
      }),
      new Promise((resolve) => setTimeout(
        () => resolve({ success: false, error: t('Replay.Alert.Timeout') }),
        LOCAL_TIMEOUT_MS + 3000,
      )),
    ])


    if (result.success) {
      // 1. 获取原始字节流 (这是 DetectEncoding 的输入)
      // 根据你提供的 JSON，字段名是 bodyBase64
      const b64Body: string = result.bodyBase64 || result.BodyBase64 || '';
      const rawBytes: Uint8Array = base64ToUint8Array(b64Body);

      let finalBodyText: string = '';

      console.log("请求返回结果数据result.Headers:",result.rawHeaders)
      if (rawBytes && rawBytes.length > 0) {
        try {
          // --- 触发你的核心逻辑 A: 自动编码识别 ---
          // 2026-11-11：实时取全局页面编码 store（GConfig 是启动快照，切换设置后不会更新）
          let encoding: any = pageEncoding.value || props.GConfig.PageEncoding;
          if (!encoding || encoding === 'Auto') {

            // 确保 DetectEncoding 接收的是 Uint8Array；DetectEncoding 是 async，必须 await
            // （旧实现漏了 await：encoding 变成 Promise，AutoToDecode 拿不到编码 → 响应乱码）
            encoding = await DetectEncoding(result.rawHeaders, rawBytes)
           // encoding = await DetectEncoding(result.rawHeaders,req.headersText,rawBytes).catch(() => 'UTF-8');
            console.log(`[编码调试] 自动识别结果: ${encoding}`);
          }

          // --- 触发你的核心逻辑 B: 自动编码转换 ---
          // 只有 text/json/html 等才转换，图片等二进制跳过
          const contentType: string = (result.headersMap?.['content-type'] || '').toLowerCase();
          const isText: boolean = !/image|zip|audio|video|octet-stream/.test(contentType) || contentType.includes('text');

          if (isText) {
            finalBodyText=  await AutoToDecode({rawBytes, encoding, header: result.rawHeaders})
          } else {
            // 二进制里的原始字符
            finalBodyText= await AutoToDecode({rawBytes, encoding: 'latin1', header: result.rawHeaders});
          }


        } catch (decodeErr: any) {
          console.error('[编码调试] AutoToDecode 出错:', decodeErr);
          // 出错时保底方案：直接用后端传来的 bodyText (如果有)
          finalBodyText = result.bodyText || '[Decode Error]';
        }
      }

      // 2. 拼接完整的 HTTP 报文显示在编辑器
      const statusLine: string = result.statusLine || result.StatusLine || 'HTTP/1.1 200 OK';
      const rawHeaders: string = result.rawHeaders || result.RawHeaders || '';

      pkt.responseText = `${statusLine}\r\n${rawHeaders}\r\n\r\n${finalBodyText}`;

      // 3. 更新包状态
      pkt.lastStatus = result.status || (result.statusCode ? String(result.statusCode) : '200 OK');
      pkt.status = 'success';
      pkt.lastResponseSize = pkt.responseText.length;
      pkt.lastSentAt = new Date().toLocaleString();

    } else {
      console.warn('本地模式Http请求结果 Error:', result.error)
      pkt.lastStatus = 'Error'
      pkt.responseText = result.error || t('common.requestFailed')
      pkt.status = 'error'
    }

  } catch (err: any) {
    console.error("sendRequest 异常:", err)
    pkt.lastStatus = 'Error'
    pkt.responseText = err.message || t('Replay.Alert.UnknownError')
    pkt.status = 'error'
  } finally {
    // 关键：无论成功还是报错，都要恢复按钮状态
    pkt.sending = false
    pkt.lastElapsed = Date.now() - startTime
    // 录制：请求 + 响应 + 最终状态一次性补全（本地模式响应在此刻已确定）
    if (inst) {
      completeRecording(pkt, inst, {
        status: pkt.status === 'success' ? 'success' : 'error',
        responseText: normalizePacketText(pkt.responseText),
        elapsed: pkt.lastElapsed,
      })
    }
    emit('save-all')
  }

  console.warn('本地模式更新响应编辑器')
  // 更新 UI 编辑器（历史预览中编辑器里是快照，不能覆盖）
  if (!isViewingHistory.value) {
    resEditorApi?.setValue(pkt.responseText)
    nextTick(() => {
      resEditorApi?.getEditor()?.refresh()
    })
  }
  // 自动对比：响应编辑器已经是本次响应明文，与上一次响应做差异高亮（2026-10-26）
  applyAutoCompareResponse(pkt, normalizePacketText(pkt.responseText))
  void applyCompareDiff(pkt) // 对比包：响应内容变了，按当前对比对象重算高亮
  void applyCmpPair() // 并排对比视图（仅请求/仅响应）同样刷新两栏
}


// ═══════════════════════════════════════════════════════════════════════
// 复用连接发送（2026-12-22）
// 用户右键「标记为复用连接」多个数据包后，按标记顺序在同一个 TCP 连接上依次发送原始字节，
// 每个响应按各自 IdeTraffic 回填到对应数据包。典型场景：HTTP 请求走私（CL.TE / TE.CL）验证，
// 因此本地与节点两侧都必须**原样发送**用户编辑好的字节（不改行尾、不重算 CL、不加 Connection）。
// ═══════════════════════════════════════════════════════════════════════

/**
 * 请求行绝对形式 → 路径形式（对齐 Burp，2026-12-26）。
 * 代理抓到的包常见 `GET http://10.10.10.192:811/search.php HTTP/1.1`；源站一般不认绝对形式，
 * Burp 的做法是绝对 URL 的主机与 Host 头一致时剔除 scheme://host:port 只留路径，不一致保持原样。
 * 单包重放在节点侧由 replayURLForTarget 做同样处理；这里管复用连接（节点原样发字节，不改写）。
 */
function normalizeReplayAbsoluteURL(text: string): string {
  const eolIdx: number = text.search(/\r?\n/)
  const firstLine: string = eolIdx === -1 ? text : text.slice(0, eolIdx)
  const m: RegExpMatchArray | null = firstLine.match(/^([A-Za-z]+)\s+(\S+)(\s+HTTP\/[\d.]+)?\s*$/)
  if (!m) return text
  const u: URL | null = /^https?:\/\//i.test(m[2]) ? new URL(m[2]) : null
  if (!u) return text
  let host: string = ''
  const hm: RegExpMatchArray | null = text.slice(eolIdx + 1).match(/^host:[ \t]*(.+)$/im)
  if (hm) host = hm[1].trim()
  const urlHost: string = u.host.toLowerCase()
  if (!host || host.toLowerCase() !== urlHost) return text
  const path: string = (u.pathname || '/') + u.search
  const rest: string = text.slice(firstLine.length)
  return `${m[1]} ${path}${m[3] ? m[3] : ''}${rest}`
}

/**
 * 补全请求末尾缺失的终止空行（仅复用连接发送用，2026-12-26）。
 * HTTP 报文必须以空行结尾；编辑器里末尾空行很容易在粘贴/导入时丢掉，同一连接上连续发送时
 * 后一个包的首行会直接拼到前一个包最后一行上。只补“确定安全”的两种情形，其余保持原样：
 *   · 首个头块没有 Content-Length / Transfer-Encoding（无 body，末尾空行就是报文结尾）；
 *   · chunked 且终止块 0 之后紧跟另一个请求行（走私前缀），前缀头块需要自己的终止空行。
 */
function ensureReplayRequestTerminated(text: string): string {
  if (!text || /(\r?\n)\r?\n$/.test(text)) return text
  const nl: string = text.includes('\r\n') ? '\r\n' : '\n'
  const sepIdx: number = text.indexOf(nl + nl)
  const header: string = sepIdx !== -1 ? text.slice(0, sepIdx) : text
  const hasBodyFraming: boolean = /^(content-length|transfer-encoding)\s*:/im.test(header)
  if (!hasBodyFraming) return text + nl + nl
  const esc: string = nl.replace(/\n/g, '\\n').replace(/\r/g, '\\r')
  const smuggleTail: RegExp = new RegExp('0' + esc + esc + '[A-Z]+ \\S+ HTTP/', 'i')
  if (/^transfer-encoding\s*:[^\n]*chunked/im.test(header) && smuggleTail.test(text)) return text + nl + nl
  return text
}

/** 取指定数据包的请求明文（活跃包读编辑器；其它包从 requestText/rawBytes 还原） */
async function resolveRequestPlainTextForPacket(pkt: any): Promise<string> {
  const isActive: boolean = props.activePacketId === pkt.IdeTraffic && !isViewingHistory.value
  if (isActive && reqHexMode.value && pkt.requestHexBytes instanceof Uint8Array && pkt.requestHexBytes.length > 0) {
    return bytesToText(pkt.requestHexBytes)
  }
  if (isActive) {
    const fromEditor: string = reqEditorApi?.getValue?.() || ''
    if (fromEditor) return fromEditor
  }
  if (pkt.requestHexBytes instanceof Uint8Array && pkt.requestHexBytes.length > 0) {
    return bytesToText(pkt.requestHexBytes)
  }
  const mem: string = String(pkt.requestText || '')
  if (!mem) return ''
  if (looksLikeB64(mem)) {
    try {
      const d: any = await decodePacketToText(mem, { host: pkt.targetHost || '', charset: pkt.requestCharset || 'Auto' })
      return d?.text || ''
    } catch { return '' }
  }
  return mem
}

/**
 * 为指定数据包生成发送用原始字节（支持非活跃包；复用连接序列 / 节点发送用）。
 * 返回 rawBase64 供远端节点 / 本地 IPC 使用；compareText 用于录制与自动对比。
 *
 * 2026-12-27「字节为真」：字节以 rawBytes 为准（活跃包先等编辑器回写完成），不再从文本整体重编码。
 * 文本层面的规整（绝对 URL 归一 / 补全请求终止空行）若改动了文本，按「视图文本 → 规整后文本」的差异
 * 只重编码改动的行（通常就是请求行 / 末尾一行，均为 ASCII），其余字节原样保留。
 */
async function buildRequestBytesForPacket(pkt: any): Promise<{ bytes: Uint8Array; rawBase64: string; compareText: string }> {
  const isActive: boolean = props.activePacketId === pkt.IdeTraffic && !isViewingHistory.value
  if (isActive) await flushRequestEdits()

  // 字节：Hex 编辑结果 > rawBytes > 从 requestText(base64) 还原；都没有再按视图编码整段编码
  let bytes: Uint8Array | null = null
  if (pkt.requestHexBytes instanceof Uint8Array && pkt.requestHexBytes.length > 0) bytes = pkt.requestHexBytes
  else if (pkt.rawBytes instanceof Uint8Array && pkt.rawBytes.length > 0) bytes = pkt.rawBytes
  else if (looksLikeB64(String(pkt.requestText || ''))) bytes = base64ToUint8Array(String(pkt.requestText))

  // 视图文本（与 bytes 对应）：活跃包取编辑器对应的视图文本，非活跃包按解码链取
  const currentText: string = await resolveRequestPlainTextForPacket(pkt)
  if (!currentText && !bytes) return { bytes: new Uint8Array(0), rawBase64: '', compareText: '' }
  if (!bytes) bytes = await encodeWholeRequestText(pkt, currentText)

  // 2026-12-26 在线联调：走私包从别处导入/粘贴后末尾空行丢失，原样发出会与下一个包的首行拼在一起
  // （“X-Smuggled: 1GET /quote/victim… HTTP/1.1”），目标直接 400。补全缺失的请求终止空行。
  const sendText: string = ensureReplayRequestTerminated(normalizeReplayAbsoluteURL(currentText))
  // 视图基准：活跃包且未经 Hex 编辑时才有与 rawBytes 对应的视图文本；否则 currentText 本身就是（latin1 / 解码链）
  const fromHex: boolean = pkt.requestHexBytes instanceof Uint8Array && pkt.requestHexBytes.length > 0
  const baseView: string = isActive && !fromHex ? (reqViewTextOf.get(pkt) || currentText) : currentText
  let finalBytes: Uint8Array = bytes
  if (sendText !== currentText) {
    try {
      const plan = planViewPatch(bytes, baseView, sendText)
      if (plan.changedIdx.length > 0) {
        const enc = encodeReqViewLines(pkt, plan.changedIdx.map((i: number) => plan.lines[i]))
        const encoded: (Uint8Array | null)[] = enc instanceof Promise ? await enc : enc
        finalBytes = plan.build(encoded).bytes
      }
    } catch { /* 规整失败：按原字节发送 */ }
  }
  pkt.charset = pkt.requestBinary ? 'BINARY' : String(charsetForTextDecode(pkt.requestCharset) || pkt.requestCharsetUsed || 'UTF-8').toUpperCase()

  // 与 sendRequest 一致：内存统一存 base64（切包回来仍按统一解码链显示）。
  // 活跃包不把"规整后"的字节写回 rawBytes：编辑器里仍是规整前的文本，用户再编辑时补丁以编辑器为准，
  // 写回会让字节行数与视图行数错位。非活跃包不显示、不会被编辑，直接写回。
  if (!isActive) pkt.rawBytes = finalBytes
  pkt.requestText = uint8ArrayToBase64(finalBytes)

  return {
    bytes: finalBytes,
    rawBase64: uint8ArrayToBase64(finalBytes),
    compareText: currentText,
  }
}

/** 解析数据包的真实连接目标（活跃包优先 connHost 标签，其它包用 targetHost 或报文 Host 头） */
function resolvePacketTarget(pkt: any, plainText: string): { host: string; port: number; isHttps: boolean; hostKey: string } | null {
  const isHttps: boolean = !!pkt.isHttps
  let connectHost: string = ''
  if (props.activePacketId === pkt.IdeTraffic && connHost.value) connectHost = connHost.value
  if (!connectHost) connectHost = normalizeConnectHost(pkt.targetHost || '')
  if (!connectHost) {
    const t: any = parseRequestTarget(plainText || '', isHttps)
    if (t?.host) connectHost = t.explicitPort ? `${t.host}:${t.port}` : t.host
  }
  if (!connectHost) return null
  const hp = parseHostPort(connectHost)
  if (!hp) return null
  const port: number = hp.port || (isHttps ? 443 : 80)
  // host 统一小写（2026-12-28）：hostKey 比较与传给节点的 TargetHost 同口径，
  // 避免两包仅 Host 大小写不同（Bas.X.com / bas.x.com）被节点判"目标不一致"。
  const host: string = hp.host.toLowerCase()
  return {
    host,
    port,
    isHttps,
    hostKey: `${host}:${port}:${isHttps ? 'https' : 'http'}`,
  }
}

/** 复用连接发送：按 reuseOrder 顺序收集标记包 → 预构建全部请求字节 → 同一连接依次发送 */
async function sendReuseSequence(): Promise<void> {
  if (reuseSending.value) return
  if (isViewingHistory.value || historyLoading.value) {
    $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.SendBlocked'), 3000)
    return
  }
  if (props.activePacketId && (!props.activePacket?.packetType || props.activePacket.packetType === 'http')) {
    syncEditorToPacket(props.activePacketId)
  }

  const pkts: any[] = reusePackets.value
  if (!pkts.length) {
    $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.Empty'), 3000)
    return
  }
  if (pkts.some((p: any) => !!p.sending)) return

  // 2026-12-23 用户要求：复用连接**只走扫描节点发送**（去掉本地直发，避免两种语言处理差异），
  // 没有节点 / 未选节点时不能发送。节点列表与「设置 > 基础设置 > 引擎节点管理」同源。
  const onlineNodes: any[] = Array.isArray(props.GConfig?.ScanNodeArr) ? props.GConfig.ScanNodeArr : []
  if (onlineNodes.length === 0) {
    $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.NoNode'), 4000)
    return
  }
  if (!props.GConfig?.selectedNode) {
    $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.SelectNode'), 4000)
    return
  }

  // 1. 先全部构建/校验完再动状态：任何一包失败都不应该把其它包置成发送中
  const prepared: any[] = []
  for (const pkt of pkts) {
    const built: any = await buildRequestBytesForPacket(pkt)
    if (!built.rawBase64) {
      $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.EmptyPacket', { name: pkt.name || pkt.IdeTraffic }), 3000)
      return
    }
    const target: any = resolvePacketTarget(pkt, built.compareText)
    if (!target) {
      $alert.warning(t('Replay.Reuse.Title'), t('Replay.Reuse.TargetMissing', { name: pkt.name || pkt.IdeTraffic }), 3000)
      return
    }
    // 请求行（方法 + 路径）：复用连接摘要横幅按序列展示「发了什么 → 收到什么」，用户能对照出
    // 响应是否对得上自己的请求（得到 200 首页的包其请求可能只是 POST /，说明那是夹带响应）。
    const reqLine: string = String(built.compareText || '').split(/\r?\n/)[0].trim()
    // 复用连接发送前自动修正（2026-12-28，重放模块全局开关，默认开）：
    //   Connection: close → keep-alive（否则同连接后续包/附加响应收不到）
    //   按 header 后实际 body 长度重算 Content-Length（用户改了 body 忘改 CL 时会错位）
    // 只修「发送用字节」，不改用户编辑器/保存的报文；修正结果重新算 rawBase64。
    let fixedBytes: Uint8Array = built.bytes
    if (fixedBytes instanceof Uint8Array && fixedBytes.length > 0) {
      // 行尾归一（2026-12-29）：粘贴/文本创建的包字节可能是 LF，HTTP 线上格式要求 CRLF，
      // LF-only 的 chunked 块帧会被严格后端（nginx/网关）拒绝或乱解析 —— 走私复现不出来。
      // 二进制报文不动；先归一再做 Connection/Content-Length 修正（长度按归一后的字节算）。
      if (!pkt.requestBinary) {
        const crlf: any = normalizeReuseWireCRLF(fixedBytes)
        if (crlf.changed) fixedBytes = crlf.bytes
      }
      fixedBytes = fixReusePacketBytes(fixedBytes, {
        connClose: !!props.reuseFixConnClose,
        contentLength: !!props.reuseAutoContentLen,
      })
    }
    const fixedRawBase64: string = fixedBytes !== built.bytes ? uint8ArrayToBase64(fixedBytes) : built.rawBase64
    prepared.push({ pkt, ...built, bytes: fixedBytes, rawBase64: fixedRawBase64, target, reqLine })
  }

  // 2. 同一个 TCP 连接要求所有包连接目标（host:port + 协议）一致
  // 提示里带上协议（HTTP/HTTPS 按钮状态）：两个包 host:port 相同但一个点了 HTTP 按钮、另一个点了
  // HTTPS 时，光看 host:port 看不出差异，用户会以为"明明一致"——必须把 scheme 显式写出来。
  const baseTarget: any = prepared[0].target
  const targetLabel = (tg: any): string => `${tg.isHttps ? 'https' : 'http'}://${tg.host}:${tg.port}`
  for (const it of prepared.slice(1)) {
    if (it.target.hostKey !== baseTarget.hostKey) {
      $alert.warning(
        t('Replay.Reuse.Title'),
        t('Replay.Reuse.TargetMismatch', {
          a: targetLabel(baseTarget),
          b: targetLabel(it.target),
        }),
        5000,
        true, // force：绕过 3 秒去重 —— 用户连点按钮时每次都弹窗（否则第 2 次起只打 console，用户以为没反应）
      )
      return
    }
  }

  const timeoutMs: number = Math.max(1000, Number(props.GConfig?.timeoutMs) || 30000)
  const batchTimeout: number = timeoutMs * prepared.length + 5000

  // ── 下发（标记状态 → 注册 pending → 经节点同一 TCP 连接按序发送）──
  const startTime: number = Date.now()
  let remoteDispatched: boolean = false
  try {
    // 3. 初始化每个包的发送态、发送序号、录制实例
    for (const it of prepared) {
      const pkt: any = it.pkt
      pkt.sendUid = newSendUid()
      pkt.sendNo = (Number(pkt.sendNo) || 0) + 1
      applyAutoCompareRequest(pkt, it.compareText)
      it.record = beginRecording(pkt, it.compareText, it.rawBase64)
      pkt.responseText = ''
      pkt.reuseExtraResponses = [] // 上一轮的附加响应清掉，避免和新一轮混淆
      pkt.reuseReqLine = it.reqLine // 复用连接摘要：本次序列里这个包发出的请求行（方法 + 路径）
      pkt.reuseSeqIndex = prepared.indexOf(it) + 1
      pkt.reuseRespConnClose = false // 响应是否带 Connection: close（夹带请求常用 close，是走私的典型信号）
      pkt.sending = true
      pkt.status = 'sending'
    }
    if (props.activePacketId && prepared.some((it: any) => it.pkt.IdeTraffic === props.activePacketId)) {
      clearDiffMarks('response')
      ++resLoadSeq // 作废还在途的响应装载，避免旧的异步解码把已清空的响应区又写回来
      resEditorApi?.setValue('')
    }
    emit('save-all')

    // 4. 注册 pending（节点回包 httpReplay-suss/httpReplay-err 异步走 ReplayTcpOnReceive 收尾）
    for (const it of prepared) {
      const pkt: any = it.pkt
      pendingRequests.set(pkt.IdeTraffic, {
        pkt, startTime, record: it.record,
        reuse: { index: prepared.indexOf(it) + 1, total: prepared.length }, // 复用连接序列位置（错误报告/附加响应展示用）
      })
      const timer: any = setTimeout(() => {
        _clearPendingRequest(pkt.IdeTraffic, t('Replay.Alert.Timeout'))
      }, batchTimeout)
      pendingTimers.set(pkt.IdeTraffic, timer)
    }

    const first: any = prepared[0]
    const connectTarget: string = `${first.target.host}:${first.target.port}`

    // ── 节点模式：复用现有 httpReplay 指令，控制器会权威注入全局出口代理 ──
    const TcpSend: any = {
      CommandA: 'httpReplay',
      Data: {
        ID: first.pkt.IdeTraffic,
        Name: first.pkt.name,
        IdeTraffic: first.pkt.IdeTraffic,
        PacketType: 'http',
        ProxyUrl: props.GConfig.proxyUrl || '',
        TargetHost: connectTarget,
        IsHttps: first.target.isHttps,
        RequestBytes: first.rawBase64,
        // 批量复用连接项：节点按数组顺序在同一 TCP 连接上依次发送原始字节
        ReuseItems: prepared.map((it: any) => ({
          IdeTraffic: it.pkt.IdeTraffic,
          Name: it.pkt.name,
          RequestBytes: it.rawBase64,
          TargetHost: `${it.target.host}:${it.target.port}`,
          IsHttps: it.target.isHttps,
        })),
        Status: '',
        ResponseByte: null,
      },
    }
    try {
      await window.api?.TcpSend('MainGui', 'httpReplay', props.GConfig.selectedNode, '', JSON.stringify(TcpSend))
      // 已受理：pending 留给后续 httpReplay-suss / httpReplay-err 回包收尾
      remoteDispatched = true
    } catch (e: any) {
      const reason: string = e?.message || String(e)
      for (const it of prepared) _clearPendingRequest(it.pkt.IdeTraffic, reason)
    }
  } finally {
    // 兜底：异常时任何没走完收尾的 pending 都清掉，避免按钮永久禁用；
    // 已成功发出批量指令时 pending 由回包消息异步收尾，这里不能提前清。
    if (!remoteDispatched) {
      for (const it of prepared) {
        if (pendingRequests.has(it.pkt.IdeTraffic)) {
          _clearPendingRequest(it.pkt.IdeTraffic, t('Replay.Alert.UnknownError'))
        }
      }
    }
    reuseSending.value = false
  }
}

//收到go语言回复Tcp数据
async function ReplayTcpOnReceive(commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, msg: any) {
  // ================= 错误响应 =================
  if (msg.CommandA === 'httpReplay-err') {
    const ideTraffic: any = msg.Data?.IdeTraffic
    const pending: any = pendingRequests.get(ideTraffic)
    if (!pending) return

    pendingRequests.delete(ideTraffic)
    clearTimeout(pendingTimers.get(ideTraffic))
    pendingTimers.delete(ideTraffic)

    const { pkt, record, startTime }: any = pending

    const respBytes: any = base64ToUint8Array(msg.Data?.ResponseBody || '')
    const headerBytes: any = base64ToUint8Array(msg.Data?.RequestHeaders || '')

    //  错误时也统一 byte；响应区前置「请求失败」报告（出口代理 + 切换 HTTP/HTTPS 建议，2026-11-01）
    //  复用连接（2026-12-26）：节点只回错误原文，没有请求头；且报错语义是“同一连接上的第 i 个包没拿到
    //  完整响应”，直连/切 HTTPS 的建议是误导 —— 改用专门的复用连接失败报告，写明序列位置与原因。
    const isReuse: boolean = !!pending.reuse
    const errRaw: string = bytesToLatin1(respBytes)
    // 复用连接（2026-12-28）：节点报「连接目标不一致」时，只写进响应区用户很难注意到；
    // 补一个 $alert 弹窗说明原因（与发送前 GUI 侧拦截同一口径），避免用户以为点发送没反应。
    if (isReuse && /连接目标不一致|target.*mismatch/i.test(errRaw)) {
      $alert.warning(t('Replay.Reuse.Title'), errRaw, 5000, true)
    }
    const fullPacket: any = isReuse
      ? concatBytes(strToUint8(buildReuseErrorReport(pkt, pending.reuse, errRaw)), respBytes)
      : concatBytes(strToUint8(buildNetErrorReport(true) + '\n'), headerBytes, strToUint8('\r\n'), respBytes)

    pkt.responseBytes = fullPacket
    // 统一口径：responseText 存 base64 完整报文，切包回来仍能显示错误报告（2026-12-22 复用连接错误也走这里）
    let errBinary: string = ''
    for (let i: number = 0; i < fullPacket.length; i++) errBinary += String.fromCharCode(fullPacket[i])
    pkt.responseText = btoa(errBinary)
    pkt.lastStatus = msg.Data?.Status || 'Error'
    pkt.lastResponseSize = fullPacket.length
    pkt.lastElapsed = startTime ? Date.now() - startTime : pkt.lastElapsed
    pkt.lastSentAt = new Date().toLocaleString()
    pkt.status = 'error'
    pkt.sending = false

    if (props.activePacketId === ideTraffic && !isViewingHistory.value) {
      await _refreshResponseEditor(fullPacket, 0) // ⚠️ 现在传 byte
    }

    // 录制 + 自动对比（2026-10-26）：错误响应同样保留快照，便于回看当时返回了什么
    const errB64: string = uint8ArrayToBase64(fullPacket)
    const errDisplay: string = await resolveResponseDisplayText(pkt, errB64)
    completeRecording(pkt, record, {
      status: 'error',
      responseText: normalizePacketText(errDisplay),
      responseB64: errB64,
      elapsed: pkt.lastElapsed || null,
    })
    applyAutoCompareResponse(pkt, errDisplay)
    void applyCompareDiff(pkt) // 对比包：响应内容变了，按当前对比对象重算高亮
    void applyCmpPair() // 并排对比视图（仅请求/仅响应）同样刷新两栏

    emit('save-all')
    return
  }

  // ================= 成功响应 =================
  if (msg.CommandA === 'httpReplay-suss') {
    const ideTraffic: any = msg.Data?.IdeTraffic
    const pending: any = pendingRequests.get(ideTraffic)
    if (!pending) return

    pendingRequests.delete(ideTraffic)
    const timer: any = pendingTimers.get(ideTraffic)
    if (timer) { clearTimeout(timer); pendingTimers.delete(ideTraffic) }

    const { pkt, startTime, record }: any = pending

    // 1. 拿到各段字节
    // 2026-12-22 复用连接：节点按 HTTP 响应分帧拿到的是**原始响应字节流**（RawResponse，base64），
    // 走私/分帧错位时响应可能不规范，必须原样展示，不能再用「状态行+头+体」重拼。
    const rawRespField: any = msg.Data?.RawResponse
    const respBytes: any = base64ToUint8Array(msg.Data?.ResponseBody || '')
    const statusLine: any = msg.Data?.StatusLine || 'HTTP/1.1 200 OK'
    const rawHeaders: any = msg.Data?.ResponseRawHeaders || ''

    // 2. 拼完整报文字节
    //
    // ⚠️ 头部与正文之间必须有**一个空行**（HTTP 标准：头部块以 `\r\n\r\n` 结束）。
    // 这里原来把分隔行注释掉了，于是报文变成「最后一行响应头紧跟正文」——粘贴出去、
    // 或丢给别的工具解析时都会被认为是坏报文（用户 2026-09-22 反馈）。
    //
    // 拼装必须**两侧都归一化**再统一补分隔，原因是两个字段的换行约定并不一致：
    //   · `StatusLine` 由 Go 侧 tools 库生成，形如 `"HTTP/1.1 200 OK\r\n"` —— **自带结尾 CRLF**；
    //   · `ResponseRawHeaders` 每行以 CRLF 结尾、**末尾没有空行**。
    // 直接 `${statusLine}\r\n${headers}` 会多出一个空行（用户 2026-09-22 反馈的"状态行下多一行"），
    // 而 `${statusLine}${headers}` 又会少了头与正文之间的空行。
    // 所以：先把两侧结尾/开头的换行都去掉，再统一按 `状态行 CRLF 头部 CRLFCRLF` 组装 ——
    // 无论上游给的是哪种形态，结果都恰好规范。
    let fullBytes: any
    if (rawRespField) {
      fullBytes = base64ToUint8Array(rawRespField)
    } else {
      const statusNorm: string = String(statusLine || '').replace(/(\r?\n)+$/, '')
      const headersNorm: string = String(rawHeaders || '')
          .replace(/^(\r?\n)+/, '').replace(/(\r?\n)+$/, '')
      const headText: string = `${statusNorm}\r\n${headersNorm}\r\n\r\n`
      const headBytes: any = new TextEncoder().encode(headText)

      fullBytes = new Uint8Array(headBytes.length + respBytes.length)
      fullBytes.set(headBytes, 0)
      fullBytes.set(respBytes, headBytes.length)
    }

    // 3. 完整报文字节存为 base64（内存统一格式）
    let binary: string = ''
    for (let i: number = 0; i < fullBytes.length; i++) binary += String.fromCharCode(fullBytes[i])
    pkt.responseText = btoa(binary)

    pkt.lastStatus = msg.Data?.Status || '200 OK'
    pkt.lastResponseSize = fullBytes.length
    pkt.lastElapsed = Date.now() - startTime
    pkt.lastSentAt = new Date().toLocaleString()
    pkt.status = 'success'
    pkt.sending = false
    // 复用连接（2026-12-26）：同连接上排在正常响应之后“多出来”的响应（请求走私证据），
    // 节点只随最后一个包回传；单独保存并在响应区上方提示，不混进本包响应内容。
    const extras: any[] = Array.isArray(msg.Data?.ExtraResponses) ? msg.Data.ExtraResponses : []
    pkt.reuseExtraResponses = extras.map((e: any, i: number) => ({
      index: Number(e?.Index) || i + 1,
      statusLine: String(e?.StatusLine || ''),
      statusText: String(e?.StatusText || ''),
      raw: String(e?.Raw || ''),
    }))
    pkt.reuseSeqLen = pending.reuse?.total || pkt.reuseSeqLen || 0
    // 复用连接摘要（2026-12-28）：记录本包响应的状态行与是否带 Connection: close。
    // 走私场景下夹带请求常写 Connection: close（脚本 gf178 的夹带 GET 就是 close），
    // 该响应落到"下一个包"身上时，用户看到的就是「请求 POST /、响应 200 首页 + close」
    // —— 在响应区顶部按序列展示「请求行 → 响应状态（是否 close）」，用户才发现这不是自己的响应。
    if (pending.reuse) {
      pkt.reuseStatusLine = String(msg.Data?.StatusLine || '').trim()
      const respHeadText: string = new TextDecoder('latin1').decode(fullBytes.subarray(0, Math.min(fullBytes.length, 4096)))
      pkt.reuseRespConnClose = /^connection:\s*close$/im.test(respHeadText)
    }

    // 4. 如果当前正在看这个包，解码后刷新编辑器
    if (props.activePacketId === ideTraffic && !isViewingHistory.value) {
      // 直接传字节数组，_refreshResponseEditor 里走 AutoToDecode
      await _refreshResponseEditor(fullBytes, 0)
    }

    // 5. 录制 + 自动对比（2026-10-26）
    const respB64: string = uint8ArrayToBase64(fullBytes)
    const respDisplay: string = await resolveResponseDisplayText(pkt, pkt.responseText)
    completeRecording(pkt, record, {
      status: 'success',
      responseText: normalizePacketText(respDisplay),
      responseB64: respB64,
      elapsed: pkt.lastElapsed,
    })
    applyAutoCompareResponse(pkt, respDisplay)
    void applyCompareDiff(pkt) // 对比包：响应内容变了，按当前对比对象重算高亮
    void applyCmpPair() // 并排对比视图（仅请求/仅响应）同样刷新两栏

    // WebSocket 升级握手（2026-12-27）：服务端回 101 ⇒ 交给父模块建立 WebSocket 会话
    pkt.wsUpgradedUrl = msg.Data?.IsWebSocket ? String(msg.Data?.WsUrl || '') : ''
    if (pkt.wsUpgradedUrl) emit('open-ws-session', pkt)

    emit('save-all')
  }
}

async function ReplayTcpOnReceiveA(commStr1: any, commStr2: any, commStr3: any, commStr4: any, source: any, msg: any) {
  // ── 错误响应 ──
  if (msg.CommandA === 'httpReplay-err') {
    const ideTraffic: any = msg.Data?.IdeTraffic
    const pending: any = pendingRequests.get(ideTraffic)
    if (!pending) return

    //清除超时定时器
    pendingRequests.delete(ideTraffic)
    clearTimeout(pendingTimers.get(ideTraffic))
    pendingTimers.delete(ideTraffic)

    // 直接操作那个包的引用，精确更新，不影响其他包
    const { pkt }: any = pending
    const respBytes: any = base64ToUint8Array(msg.Data?.ResponseBody || '')
    const headerBytes: any = base64ToUint8Array(msg.Data?.RequestHeaders || '')

    // 响应区前置「请求失败」报告（出口代理 + 切换 HTTP/HTTPS 建议，2026-11-01），原始错误保留在后
    const reportBytes: any = strToUint8(buildNetErrorReport(true) + '\n')
    const fullBytes: any = new Uint8Array(reportBytes.length + headerBytes.length + respBytes.length)
    fullBytes.set(reportBytes, 0)
    fullBytes.set(headerBytes, reportBytes.length)
    fullBytes.set(respBytes, reportBytes.length + headerBytes.length)

    pkt.lastStatus = msg.Data?.Status || 'Error'
    pkt.lastSentAt = new Date().toLocaleString()
    pkt.status = 'error'
    pkt.sending = false

    let binary: string = ''
    for (let i: number = 0; i < fullBytes.length; i++) binary += String.fromCharCode(fullBytes[i])
    pkt.responseText = btoa(binary)  // 存 base64

    if (props.activePacketId === ideTraffic) {
      await _refreshResponseEditor(fullBytes, 0)  // 传字节
    }

    emit('save-all')
    return
  }

  // ── 成功响应 ──
  if (msg.CommandA === 'httpReplay-suss') {
    const ideTraffic: any = msg.Data?.IdeTraffic;
    const pending: any = pendingRequests.get(ideTraffic);
    if (!pending) return;

    pendingRequests.delete(ideTraffic)
    //清除超时定时器
    const timer: any = pendingTimers.get(ideTraffic)
    if (timer) { clearTimeout(timer); pendingTimers.delete(ideTraffic) }
    // pkt 是发送时保存的那个包的引用（不是当前活跃包）
    // startTime 是发送时记录的时间戳，用来算耗时
    const { pkt, startTime }: any = pending

    // 不打印原始响应数据（2026-09-23 用户明确：控制器 TCP 原始数据不得打进日志/控制台）
    // ── 解码响应字节 ──
    // go 返回的字段名是 ResponseByte

    let responseText: any = ''
    const respBase64: any = msg.Data?.ResponseBody ||  ''
    const RequestHeaders: any = msg.Data?.RequestHeaders || ''

    if (respBase64) {
      try {
        // 1. base64 → Uint8Array
        const rawBytes: any = base64ToUint8Array(respBase64);
        // 2. 判断是否二进制
        const headers: any = msg.Data?.HeadersMap || {};
        const contentType: any = (headers['content-type'] || headers['Content-Type'] || '').toLowerCase();

        // 放宽文本判定，或者由 DetectEncoding 结果决定
        // 只要不是明显的二进制流，就尝试解码
        const isBinary: any = /image|zip|gzip|rar|audio|video|octet-stream/.test(contentType);
        const isText: any = !isBinary || contentType.includes('text') || contentType.includes('json') || contentType.includes('javascript');

        // 同本地发送路径：实时取全局页面编码 store（GConfig 仅兜底）
        let encoding: any = pageEncoding.value || props.GConfig.PageEncoding;
        if (!encoding || encoding === 'Auto') {
          // 编码自动识别
          encoding = await DetectEncoding(RequestHeaders ,rawBytes).catch(() => 'UTF-8');
          console.log(`[远程节点调试] 自动识别编码: ${encoding}`);
        }

        let bodyText: any = '';
        if (isText && rawBytes.length > 0) {
          // 编码自动转换 AutoToDecode
          bodyText= await  await AutoToDecode({rawBytes, encoding, header: RequestHeaders});
        } else if (rawBytes.length > 0) {
          bodyText = '[Binary Data]';
        }

        // 拼接报文时处理空值
        // 注意：状态行后、头部块后各需一个 CRLF（HTTP 标准），否则头与正文粘在一起；
        // 且 `StatusLine` 自带结尾 CRLF，必须先归一化再补，否则会多一个空行（同 ReplayTcpOnReceive）。
        const statusLine: any = msg.Data?.StatusLine || msg.Data?.statusLine || 'HTTP/1.1 200 OK';
        const statusNormA: string = String(statusLine || '').replace(/(\r?\n)+$/, '');
        const headersNormA: string = String(RequestHeaders || '')
            .replace(/^(\r?\n)+/, '').replace(/(\r?\n)+$/, '');
        responseText = `${statusNormA}\r\n${headersNormA}\r\n\r\n${bodyText}`;

      } catch (e: any) {
        console.error('[Replay] 远程响应解码失败:', e);
        responseText = '[Decode Error]';
      }

    } else {
      // 兜底：直接用文本字段（2026-11-08：base64ToUint8Array 返回 Uint8Array，赋给字符串字段
      // 会变成 "[object Uint8Array]"；转 latin1 明文，与上方拼接分支口径一致）
      const ResponseHeaderBase64: any = msg.Data?.ResponseHeaderByte || '';
      responseText = bytesToLatin1(base64ToUint8Array(ResponseHeaderBase64));
    }

    // ── 更新对应包的数据（精确更新，不影响其他包）──
    pkt.responseText = responseText;
    pkt.lastStatus =  parseStatusFromResponse(responseText) || msg.Data?.Status || '200 OK' // ── 解析状态码（从响应文本第一行提取）──
    pkt.lastResponseSize = responseText.length
    pkt.lastElapsed = Date.now() - startTime
    pkt.lastSentAt = new Date().toLocaleString()
    pkt.status = 'success'
    pkt.sending = false

    // ── 判断是否需要刷新编辑器 ──
    if (props.activePacketId === ideTraffic) {
      // 情况A：收到的包就是用户当前正在看的包
      // → 直接刷新响应编辑器，用户能立即看到结果
      _refreshResponseEditor(responseText,0)
    }
    // 情况B：用户已切换到其他包
    // → 静默更新 pkt 内存数据即可
    // → 当用户切回这个包时，watch(activePacketId) 会自动把 responseText 填入编辑器

    emit('save-all')
  }
}



/**
 * 从原始 HTTP 响应文本中解析状态行
 * 例如 "HTTP/1.1 200 OK\r\n..." → "200 OK"
 */
function parseStatusFromResponse(responseText: any): string {
  if (!responseText) return 'Error'
  const firstLine: string = responseText.split(/\r?\n/)[0] || ''
  const match: RegExpMatchArray | null = firstLine.match(/HTTP\/[\d.]+\s+(\d+[^\r\n]*)/)
  return match ? match[1].trim() : firstLine.trim() || 'Unknown'
}

/**
 * 刷新响应编辑器内容并确保渲染正确
 * 抽成独立函数避免重复代码
 */
async function _refreshResponseEditor(responseData: any, source: number) {
  if (activeTab.value !== 'response' && !isSplitView.value) {
    activeTab.value = 'response'
  }

  if (source === 1) {
    ++resLoadSeq
    resLargeLoading.value = false
    resEditorApi?.setValue('')
    return
  }
  const seq = ++resLoadSeq

  let displayText: string = ''
  let big: boolean = false
  try {
    if (responseData instanceof Uint8Array && responseData.length > 0) {
      // 原始字节：完整解码放到 Worker（不截断），主线程只分块插入
      big = responseData.length > (LARGE_LOADING_B64_CHARS * 3 / 4)
      if (big) { resLargeLoading.value = true; resLoadingProgress.value = 0 }
      // 本包本侧显式编码（响应胶囊）优先于全局页面编码（2026-11-25）；GConfig 只是启动快照，取 store 实时值
      const r = await decodeBytesInWorker(responseData, {
        encoding: pageEncoding.value || props.GConfig?.PageEncoding || 'Auto',
        charset: String(props.activePacket?.responseCharset || ''),
      })
      if (seq !== resLoadSeq) return
      displayText = r.text
      const pkt: any = props.activePacket
      if (pkt) {
        pkt.responseBinary = r.binary
        pkt.responseCharsetUsed = r.charset
        pkt.responseTotalBytes = r.totalBytes
      }
      await applyEditorText(resEditorApi, displayText, big, resLoadingProgress)
    } else if (typeof responseData === 'string' && responseData) {
      if (looksLikeB64(responseData)) {
        // 走统一的 Worker/缓存路径；渲染预览由 updateRenderHtml 处理
        await setResEditor(responseData)
        if (resRenderMode.value) void updateRenderHtml()
        await nextTick()
        resEditorApi?.getEditor()?.refresh()
        setTimeout(() => resEditorApi?.getEditor()?.refresh(), 50)
        return
      }
      displayText = responseData
      big = displayText.length > PROGRESSIVE_MIN_CHARS
      if (big) { resLargeLoading.value = true; resLoadingProgress.value = 0 }
      if (seq !== resLoadSeq) return
      await applyEditorText(resEditorApi, displayText, big, resLoadingProgress)
    }

    if (seq !== resLoadSeq) return
    if (resRenderMode.value && displayText) {
      try {
        // 2026-12-06（用户报障同类问题：图片响应渲染成乱码 / 破图）：图片响应把**原始响应字节**一并交给
        // Worker，正文 base64 由它从字节里切——displayText 是编码链解出来的文本，图片字节此时可能已被按
        // 字符集解成替换符，从文本还原不回来。非图片响应不带（省一次大包 base64 转换）。
        const respB64ForImage = responseData instanceof Uint8Array
          && imageMimeTypeOf(getHeaderValue(packetHeaderText(displayText), 'Content-Type'))
          ? uint8ArrayToBase64(responseData)
          : ''
        const r = await renderReplayHtmlFromTextInWorker({
          side: 'response',
          rawRequest: reqEditorApi?.getValue() || '',
          rawResponse: displayText,
          responseB64: respB64ForImage,
          isHttps: !!props.activePacket?.isHttps,
          emptyBodyHint: t('Replay.Status.EmptyBody'),
          imageLossyHint: t('common.renderImageLossy'),
        })
        responseRenderHtml.value = r.html
      } catch { /* 渲染失败不影响报文展示 */ }
    }
  } finally {
    if (big && seq === resLoadSeq) resLargeLoading.value = false
  }

  await nextTick()
  resEditorApi?.getEditor()?.refresh()
  setTimeout(() => resEditorApi?.getEditor()?.refresh(), 50)
}


/** 处理来自后端的异步响应回调（EventBus 推送模式） */
async function handleResponse(data: any) {
  const pkt: any = props.groups.flatMap(g => g.packets).find(p => p.IdeTraffic === data.IdeTraffic)
  if (!pkt) return
  pkt.responseText = data.responseText || ''; pkt.lastStatus = data.statusCode || null
  pkt.lastElapsed  = data.elapsed || null; pkt.lastResponseSize = data.responseText?.length || 0
  pkt.sending      = false
  // responseText 可能是 base64（远端节点统一口径），不能直接 setValue 到编辑器
  if (props.activePacketId === pkt.IdeTraffic && !isViewingHistory.value) await _refreshResponseEditor(pkt.responseText, 0)

  // 录制 + 自动对比（2026-10-26）：EventBus 推送路径也补全快照
  const pending: any = pendingRequests.get(pkt.IdeTraffic)
  if (pending) {
    pendingRequests.delete(pkt.IdeTraffic)
    const timer: any = pendingTimers.get(pkt.IdeTraffic)
    if (timer) { clearTimeout(timer); pendingTimers.delete(pkt.IdeTraffic) }
  }
  const displayText: string = await resolveResponseDisplayText(pkt)
  completeRecording(pkt, pending?.record, {
    status: pkt.lastStatus && String(pkt.lastStatus).startsWith('2') ? 'success' : 'error',
    responseText: normalizePacketText(displayText),
    elapsed: pkt.lastElapsed || null,
  })
  applyAutoCompareResponse(pkt, displayText)
  void applyCompareDiff(pkt) // 对比包：响应内容变了，按当前对比对象重算高亮
  void applyCmpPair() // 并排对比视图（仅请求/仅响应）同样刷新两栏

  emit('save-all')
}

// ── 拖拽逻辑 ──

/**
 * 编辑器内左右分屏宽度拖拽
 * 基于容器宽度计算，不受外部布局影响
 */
function startSplitDrag(e: MouseEvent) {
  const container: HTMLElement | null = editorsRef.value
  if (!container) return

  const panes: NodeListOf<HTMLElement> = container.querySelectorAll('.editor-pane')
  if (panes.length < 2) return

  const leftPane: HTMLElement = panes[0]
  const rightPane: HTMLElement = panes[1]
  let lastX: number = e.clientX

  const onMove = (ev: MouseEvent) => {
    const delta: number = ev.clientX - lastX
    lastX = ev.clientX

    const totalWidth: number = container.getBoundingClientRect().width - 5 // 减去分割条宽度
    const currentLeft: number = leftPane.getBoundingClientRect().width
    const newLeft: number = Math.max(150, Math.min(totalWidth - 150, currentLeft + delta))

    leftPane.style.flex  = `0 0 ${newLeft}px`
    rightPane.style.flex = `0 0 ${totalWidth - newLeft}px`

    // 拖拽时刷新编辑器布局
    reqEditorApi?.getEditor()?.refresh()
    resEditorApi?.getEditor()?.refresh()
  }

  const onUp = () => {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor    = ''
    document.body.style.userSelect = ''

    // 松手后再刷新一次确保渲染正确
    nextTick(() => {
      reqEditorApi?.getEditor()?.refresh()
      resEditorApi?.getEditor()?.refresh()
    })
  }

  document.body.style.cursor    = 'col-resize'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

// ── 工具函数 ──

/** 根据 HTTP 状态码数值返回对应 CSS 样式类名 */
function statusClass(s: any): string {
  if (!s) return ''
  const code: number = parseInt(s)
  if (code >= 200 && code < 300) return 'status-success'
  if (code >= 400) return 'status-error'
  return 'status-warn'
}

//初始化时默认选中第一个节点
// 只需要保留这个极简的 watch 来处理“默认选中”的交互逻辑
watch(
    () => props.GConfig?.ScanNodeArr,
    (newList: any) => {
      // 只有当有数据 且 当前没选节点时，才做自动选中
      if (newList?.length > 0 && !props.GConfig.selectedNode) {
        props.GConfig.selectedNode = newList[0].NodeUUID;
      }
    },
    { immediate: true } // 无需 deep，因为我们只关心数组引用的整体变化或长度
);


// ── 监听活动包 ID 变化，延迟刷新编辑器布局 ──
// 监听当前激活包的变化
// 2. 监听 activePacketId 的变化
// 4. 核心：监听 activePacketId 切换
watch(() => props.activePacketId, async (newId: string | undefined, oldId: string | undefined) => {
  // 跨包预览的待办实例（由 gotoInstance 设置）：先按实时内容装载，装载完再切快照
  const wantedPreview: string = pendingPreviewUid
  pendingPreviewUid = ''
  // 切包即退出历史预览并清掉上一包的对比高亮（2026-10-26）
  previewUid.value = null
  historyLoading.value = false
  diffNoticeKey.value = ''
  clearDiffMarks()
  clearCmpMarks() // 对比包高亮同样不属于新包，装载完成后由 applyCompareDiff 重算
  setReqReadOnly(false)
  // 切走前：旧包的二进制 / 有损视图明文归一成字节 base64（落盘安全，见 normalizeStoredRequestText）。
  // 进行中的异步回写按包对象提交，不受切包影响；它写完后由保存路径（syncEditorToPacket）再归一。
  if (oldId) {
    const oldPkt: any = (props.groups || []).flatMap((g: any) => g?.packets || []).find((p: any) => p?.IdeTraffic === oldId)
    if (oldPkt && !(reqEditInFlight && reqPendingEdit?.pkt === oldPkt)) normalizeStoredRequestText(oldPkt)
  }
  // 如果编辑器还没创建好，直接返回，交给 onMounted 最后的初始化逻辑
  if (oldId) saveEditorState(oldId); // 切换前保存旧包状态
  updateRenderHtml()

  if (newId) {
    await nextTick();
    if (!reqEditorApi) {
      // 如果还没初始化，则初始化
      reqEditorApi = _useHttpEditor(singleReqTextarea as any, { theme: 'default', editMenu: false });//深色主题把 default修改为monokai即可
      resEditorApi = _useHttpEditor(singleResTextarea as any, { theme: 'default', readonly: true, editMenu: false });
      await Promise.all([reqEditorApi.createEditor(), resEditorApi.createEditor()]);
    }

    // 写入新数据
    await setReqEditor(props.activePacket.requestText || '')
    await setResEditor(props.activePacket.responseText || '');
    // 数据包首次进入高亮代码框：连接地址标签初始化**只解析这一次**（2026-12-03 用户需求），
    // 之后编辑器内容再改（请求行 URL / Host 头）标签都不联动 —— 它是「真实连接地址」。
    initConnHostForPacket()


    restoreEditorState(newId);
  }

  if (!newId || !reqEditorApi || !reqEditorApi.getEditor()) return;

  const rCm = reqEditorApi.getEditor();
  const sCm = resEditorApi.getEditor();

  // 1. 保存旧包状态 (Map)
  if (oldId) {
    historyStates.set(oldId, {
      reqCursor: rCm.getCursor(),
      reqScroll: rCm.getScrollInfo(),
      resCursor: sCm.getCursor(),
      resScroll: sCm.getScrollInfo()
    });
  }

  // 2. 内容已在上面的 setReqEditor/setResEditor 写入（同一轮只写一次；
  //    重复调用会多做一次 looksLikeB64/解码，20MB 包代价很高）
  await nextTick(); // 确保 DOM 更新
  rCm.refresh();
  sCm.refresh();

  const state = historyStates.get(newId);
  if (state) {
    rCm.setCursor(state.reqCursor as any);
    rCm.scrollTo(state.reqScroll.left, state.reqScroll.top);
    sCm.setCursor(state.resCursor as any);
    sCm.scrollTo(state.resScroll.left, state.resScroll.top);
  } else {
    rCm.setCursor({line: 0, ch: 0});
    rCm.scrollTo(0, 0);
  }

  // 从数组导航跨包点选：实时内容装载完成后进入该实例的只读预览
  if (wantedPreview) {
    await applyInstancePreview(wantedPreview)
    return
  }
  // 对比包：切包后按「基线 / 相邻实例」重算差异高亮（装载会清掉旧 TextMarker）
  void applyCompareDiff()
}, { immediate: true });

// 标志位：setValue 时跳过 onBytesChange，避免死循环
let _suppressBytesChange: boolean = false
/** 全选后粘贴整包的待处理标志（handlePaste 记下，onBytesChange 消费 → 连接地址重新初始化） */
let pendingFullPaste: boolean = false

/** 全选粘贴整包 → 连接地址按新报文重新初始化（等同新包首次进入编辑器） */
function reinitConnHostFromText(text: string, pkt: any): void {
  const t = parseRequestTarget(text || '', isHttpsActive.value)
  connHost.value = t.host ? (t.explicitPort ? `${t.host}:${t.port}` : t.host) : ''
  if (connHost.value) pkt.targetHost = connHost.value
}

/**
 * 请求编辑器的粘贴事件（2026-12-27 简化）：只记下"是否全选后整包粘贴"（⇒ 连接地址按新报文重新初始化）。
 * 字节回写不再在这里手工拼接：粘贴走 CodeMirror 默认行为，change 事件里统一按
 * onRequestEditorChange 做"只重编码改动行"的字节补丁。
 * （旧的 UTF-8 字节偏移拼接依赖"字符索引 = UTF-8 字节偏移"，编辑器 LF 归一后与 CRLF 字节差 #CR 个偏移，
 *   非 UTF-8 视图下更是整体错位 —— 粘贴一次就可能把别处的字节改坏。）
 * @param {CodeMirror} cm     编辑器实例
 * @param {ClipboardEvent} event
 * @param {string} paneType  'request' | 'response'
 */
function handlePaste(cm: any, event: ClipboardEvent, paneType: string) {
  if (paneType !== 'request') return
  if (!props.activePacket) return
  const fromCharIdx: number = cm.indexFromPos(cm.getCursor('from'))
  const toCharIdx: number = cm.indexFromPos(cm.getCursor('to'))
  pendingFullPaste = fromCharIdx === 0 && toCharIdx >= cm.getValue().length
}


// 初始化：只在挂载时运行一次
onMounted(async () => {
  // 录制 / 自动对比开关按用户上次选择恢复（2026-10-26；UI 偏好存 localStorage，不进数据包）
  recordEnabled.value = readStoredFlag(RECORD_ENABLED_KEY)
  autoCompare.value = readStoredFlag(AUTO_COMPARE_KEY)
  // 1. 检查 DOM 是否存在，且 API 是否尚未初始化
  if (singleReqTextarea.value && !reqEditorApi) {

    // 2. 创建 Hook 实例（把所有配置项合并在这里）
    reqEditorApi = _useHttpEditor(singleReqTextarea as any, {
      theme: 'default',
      lineWrapping: true,
      editMenu: false
    });//深色主题把 default 修改为monokai即可
    resEditorApi = _useHttpEditor(singleResTextarea as any, {
      theme: 'default',
      lineWrapping: true,
      readonly: true,
      editMenu: false
    });//深色主题把 default 修改为monokai即可

    await Promise.all([
      reqEditorApi.createEditor(),
      resEditorApi.createEditor()
    ]);


    // 新增：注册字节变化回调
    // 无论用户键盘输入、粘贴、删除、撤销，都会触发这里
    reqEditorApi.onBytesChange((_newBytes: Uint8Array, newText: string) => {
      if (_suppressBytesChange) return   // setValue 时跳过
      const pkt = props.activePacket
      // 全选后粘贴 = 新报文首次进入编辑器 → 连接地址按新报文重新初始化（2026-12-03 用户需求）
      if (pendingFullPaste) {
        pendingFullPaste = false
        if (pkt) reinitConnHostFromText(newText, pkt)
      }
      // 注意：标签**不再**跟随编辑器内容实时解析（2026-12-03）：它只在包首次进入时初始化
      if (!pkt) return
      // 2026-12-27「字节为真」：只重编码改动行、未改动行保留原字节（二进制 / 非 UTF-8 视图都走这一条）
      onRequestEditorChange(newText)
    })

    // 拦截请求编辑器的粘贴事件（只记"是否整包粘贴"，见 handlePaste）
    reqEditorApi.getEditor()?.on('paste', (cm: any, event: ClipboardEvent) => {
      handlePaste(cm, event, 'request')
    })

    // 4.  关键：如果已经有活动数据包，立即填入数据
    if (props.activePacket) {
      await setReqEditor(props.activePacket.requestText || '')
      await setResEditor(props.activePacket.responseText || '')
      // 首个数据包首次进入编辑器：连接地址标签初始化一次（与切包 watch 同口径）
      initConnHostForPacket()


      // 这里的 refresh 很重要，解决分屏或初始化时的白屏
      nextTick(() => {
        reqEditorApi!.getEditor()?.refresh();
        resEditorApi!.getEditor()?.refresh();
      });
    }


    // 5. 额外的延迟刷新，确保 CSS 布局完全计算完成
    setTimeout(() => {
      reqEditorApi!.getEditor()?.refresh();
      resEditorApi!.getEditor()?.refresh();
    }, 200);
  }
});

/**
 * 节点下线时调用，清理该节点所有 pending 请求
 * 父组件在检测到扫描节点断开连接时调用此方法
 * @param {string} nodeId  下线的节点 UUID，为空则清理所有
 */
function onNodeOffline(nodeId: string | undefined) {
  const ideTrafficList = [...pendingRequests.keys()]
  for (const ideTraffic of ideTrafficList) {
    _clearPendingRequest(
        ideTraffic,
        `节点已断开连接${nodeId ? `（${nodeId}）` : ''}，请求已取消`
    )
  }
}

// ── 生命周期：组件卸载前销毁所有编辑器实例 ──
onBeforeUnmount(() => {
  if (requestRenderUrl.value) { try { URL.revokeObjectURL(requestRenderUrl.value) } catch { /* ignore */ } }
  if (responseRenderUrl.value) { try { URL.revokeObjectURL(responseRenderUrl.value) } catch { /* ignore */ } }
  pendingTimers.forEach(timer => clearTimeout(timer))
  pendingTimers.clear()

  pendingRequests.forEach(({ pkt }) => {
    pkt.sending = false
    pkt.status  = 'error'
  })

  pendingRequests.clear();


  Object.values(reqEditors).forEach(ed => ed?.destroyEditor?.())
  Object.values(resEditors).forEach(ed => ed?.destroyEditor?.())



/*  (Object.values(resEditors) as any[]).forEach(ed => ed?.destroyEditor?.())*/
  reqEditorApi?.destroyEditor?.()
  resEditorApi?.destroyEditor?.()
  destroyCmpPairEditors() // 并排对比编辑器（3.832）
  reqHexEls.value = {}
  resHexEls.value = {}
})


/**
 * 模块重新可见时刷新编辑器（2026-10-20）。
 *
 * 从其它模块右键「发送到重放模块」时，重放页签往往处于 v-show=false：CodeMirror
 * 在隐藏容器里创建/赋值量不到尺寸，切回来只显示空白 —— 原先后点一次「响应内容」
 * 再点「请求内容」（setTab 内部 refresh）才正常。父组件 active 变 true 时调用本函数，
 * 重新灌一次当前包内容并 refresh 两个编辑器。
 */
function refreshEditors(): void {
  nextTick(() => {
    // 历史预览时保持快照内容，不要把实时内容覆盖回来（2026-10-26）
    void reloadEditorsForState()
    reqEditorApi?.getEditor()?.refresh()
    resEditorApi?.getEditor()?.refresh()
    reqEditorApi?.updateHeight?.()
    resEditorApi?.updateHeight?.()
  })
}

// ── 暴露给父组件调用的方法 ──
defineExpose({
  handleResponse,
  syncEditorToPacket,
  openSearch,
  reqHexMode,
  resHexMode,
  editorCtx,
  ReplayTcpOnReceive,
  onNodeOffline,
  _refreshResponseEditor,
  refreshEditors,
  // 编码胶囊（挂在 ReplayModule 底部状态栏）：显示值 + 选项 + 选择处理
  reqCharsetShown,
  resCharsetShown,
  encodingGroups,
  onPickCharset,
})
</script>

<style src="@/components/css/ReplayHTTP.css" scoped></style>
<style src="@/components/css/HlightHttpEditor.css" scoped></style>
